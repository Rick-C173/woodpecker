package handler

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"woodpecker/internal/httpx"
	"woodpecker/internal/middleware"
	"woodpecker/internal/netguard"
	"woodpecker/internal/oidc"
	"woodpecker/internal/service"
)

// oidcFlowCookie 登录流中间态 cookie（state/nonce/PKCE verifier，10 分钟）。
const oidcFlowCookie = "oidc_flow"

type oidcFlowState struct {
	State    string `json:"state"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
}

func randomToken64() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// OIDCHandler 企业单点登录：公开登录流 + 管理端配置。
type OIDCHandler struct {
	svc *service.OIDCService
	// cookieSecure 强制 Secure（COOKIE_SECURE=true）；trustedProxies 为采信 X-Forwarded-Proto 的对端网段。
	cookieSecure   bool
	trustedProxies []*net.IPNet
}

func NewOIDCHandler(svc *service.OIDCService) *OIDCHandler {
	return &OIDCHandler{svc: svc}
}

// configureCookiePolicy 由 NewRouter 注入 Cookie 安全策略（与 SetTrustedProxies 同源配置）。
func (h *OIDCHandler) configureCookiePolicy(forceSecure bool, trustedProxiesRaw string) {
	h.cookieSecure = forceSecure
	nets, err := netguard.ParseCIDRList(trustedProxiesRaw)
	if err != nil {
		nets = nil // config.Validate 已拦截非法网段；兜底不信任任何代理
	}
	h.trustedProxies = nets
}

// secureCookie HTTPS 部署下启用 Secure：直连 TLS、显式 COOKIE_SECURE=true，
// 或对端属于受信代理且其 X-Forwarded-Proto=https 时启用（P2-3）。
func (h *OIDCHandler) secureCookie(c *gin.Context) bool {
	if h.cookieSecure || c.Request.TLS != nil {
		return true
	}
	if len(h.trustedProxies) == 0 {
		return false
	}
	xfProto := strings.TrimSpace(strings.Split(c.GetHeader("X-Forwarded-Proto"), ",")[0])
	if !strings.EqualFold(xfProto, "https") {
		return false
	}
	ip := net.ParseIP(c.RemoteIP())
	if ip == nil {
		return false
	}
	for _, n := range h.trustedProxies {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// writeFlowCookie 写入或清除 oidc_flow Cookie，显式设置 SameSite=Lax（OAuth 顶层 GET 跳转可携带，
// 跨站 POST 不携带）与 HttpOnly，并按部署协议设置 Secure。
func (h *OIDCHandler) writeFlowCookie(c *gin.Context, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     oidcFlowCookie,
		Value:    value,
		Path:     "/api/v1/auth/oidc",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.secureCookie(c),
		SameSite: http.SameSiteLaxMode,
	})
}

// Status GET /api/v1/auth/oidc/status（公开）。
//
//	@Summary	SSO 状态（公开）
//	@Description	`{enabled}`，登录页据此显隐「企业账号登录」。
//	@Tags auth
//	@Produce	json
//	@Success	200	{object}	object{enabled=bool}
//	@Router		/api/v1/auth/oidc/status [get]
func (h *OIDCHandler) Status(c *gin.Context) {
	enabled, err := h.svc.Status(c.Request.Context())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"enabled": enabled})
}

// Login GET /api/v1/auth/oidc/login（公开）：302 至 IdP 授权端点。
//
//	@Summary	发起 SSO（公开）
//	@Description	state+nonce+PKCE verifier 存 HttpOnly cookie（10 分钟）；未启用 404。
//	@Tags auth
//	@Success	302	{string}	string	"Location: IdP 授权端点"
//	@Failure	404	{object}	httpx.ErrorBody
//	@Router		/api/v1/auth/oidc/login [get]
func (h *OIDCHandler) Login(c *gin.Context) {
	state := randomToken64()
	nonce := randomToken64()
	verifier := randomToken64()
	authURL, err := h.svc.AuthorizeURL(c.Request.Context(), state, nonce, verifier)
	if err != nil {
		if errors.Is(err, oidc.ErrNotConfigured) {
			httpx.FailWith(c, http.StatusNotFound, httpx.CodeNotFound, "SSO 未启用")
			return
		}
		httpx.FailServiceError(c, err)
		return
	}
	raw, _ := json.Marshal(oidcFlowState{State: state, Nonce: nonce, Verifier: verifier})
	h.writeFlowCookie(c, base64.RawURLEncoding.EncodeToString(raw), 600)
	c.Redirect(http.StatusFound, authURL)
}

// Callback GET /api/v1/auth/oidc/callback（公开）。
//
//	@Summary	IdP 回调（公开）
//	@Description	校验 state/cookie → 换 token、JIT 建号、组同步 → 302 前端 `/?oidc=<一次性code>`；失败 302 `/?oidc_error=<原因>`。
//	@Tags auth
//	@Success	302	{string}	string	"Location: 前端地址"
//	@Router		/api/v1/auth/oidc/callback [get]
func (h *OIDCHandler) Callback(c *gin.Context) {
	frontend := h.frontendURI(c)
	fail := func(msg string) {
		c.Redirect(http.StatusFound, frontend+"/?oidc_error="+url.QueryEscape(msg))
	}

	raw, err := c.Cookie(oidcFlowCookie)
	if err != nil {
		fail("登录会话丢失，请重新发起登录")
		return
	}
	var flow oidcFlowState
	if b, derr := base64.RawURLEncoding.DecodeString(raw); derr != nil || json.Unmarshal(b, &flow) != nil {
		fail("登录会话损坏，请重新发起登录")
		return
	}
	if c.Query("state") != flow.State {
		fail("state 校验失败，请重新发起登录")
		return
	}
	code := c.Query("code")
	if code == "" {
		fail("IdP 未返回授权码：" + c.Query("error_description"))
		return
	}
	oneTime, err := h.svc.HandleCallback(c.Request.Context(), code, flow.Verifier, flow.Nonce, c.ClientIP())
	if err != nil {
		fail(err.Error())
		return
	}
	// 清理流程 cookie
	h.writeFlowCookie(c, "", -1)
	c.Redirect(http.StatusFound, frontend+"/?oidc="+url.QueryEscape(oneTime))
}

// frontendURI 从配置读取前端地址；配置异常时兜底同源。
func (h *OIDCHandler) frontendURI(c *gin.Context) string {
	uri, err := h.svc.FrontendURI(c.Request.Context())
	if err != nil || uri == "" {
		scheme := "http"
		if c.Request.TLS != nil {
			scheme = "https"
		}
		return scheme + "://" + c.Request.Host
	}
	return uri
}

// TokenExchange POST /api/v1/auth/oidc/token（公开）：一次性 code 换系统 JWT。
//
//	@Summary	SSO 登录兑换（公开）
//	@Description	`{code}` 一次性 60s；响应与密码登录同构 AuthResult。
//	@Tags auth
//	@Accept json
//	@Produce	json
//	@Param		body	body		object{code=string}	true	"一次性 code"
//	@Success	200		{object}	service.AuthResult
//	@Failure	401		{object}	httpx.ErrorBody	"AUTH_010 登录已过期"
//	@Router		/api/v1/auth/oidc/token [post]
func (h *OIDCHandler) TokenExchange(c *gin.Context) {
	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "code 不能为空")
		return
	}
	result, err := h.svc.ExchangeToken(c.Request.Context(), req.Code)
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, result)
}

// ---- 管理端配置（管理员）----

type oidcSettingsRequest struct {
	Enabled                   bool     `json:"enabled"`
	Issuer                    string   `json:"issuer"`
	ClientID                  string   `json:"client_id"`
	ClientSecret              string   `json:"client_secret"` // 明文仅传入；空=不修改
	RedirectURI               string   `json:"redirect_uri"`
	FrontendURI               string   `json:"frontend_uri"`
	Scopes                    []string `json:"scopes"`
	GroupsClaim               string   `json:"groups_claim"`
	AdminClaim                string   `json:"admin_claim"`
	AdminClaimValue           string   `json:"admin_claim_value"`
	AllowMissingEmailVerified bool     `json:"allow_missing_email_verified"`
}

// GetOidcSettings GET /api/v1/admin/system/oidc-settings（管理员）：密码不回显。
//
//	@Summary	读取 OIDC 配置（管理员）
//	@Tags oidc
//	@Produce	json
//	@Success	200	{object}	object{enabled=bool,issuer=string,client_id=string,redirect_uri=string,frontend_uri=string,scopes=[]string,groups_claim=string,admin_claim=string,admin_claim_value=string,allow_missing_email_verified=bool,configured=bool}
//	@Router		/api/v1/admin/system/oidc-settings [get]
//	@Security	BearerAuth
func (h *OIDCHandler) GetOidcSettings(c *gin.Context) {
	cfg, err := h.svc.LoadConfig(c.Request.Context())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	if cfg == nil {
		httpx.OK(c, gin.H{"configured": false})
		return
	}
	cfg.ClientSecretEnc = "" // 不回显
	httpx.OK(c, cfg)
}

// PatchOidcSettings PATCH /api/v1/admin/system/oidc-settings（管理员）。
//
//	@Summary	保存 OIDC 配置（管理员）
//	@Description	client_secret 空=不修改；保存记审计。
//	@Tags oidc
//	@Accept json
//	@Produce	json
//	@Param		body	body	oidcSettingsRequest	true	"OIDC 配置"
//	@Success	200		{object}	object{message=string}
//	@Router		/api/v1/admin/system/oidc-settings [patch]
//	@Security	BearerAuth
func (h *OIDCHandler) PatchOidcSettings(c *gin.Context) {
	var req oidcSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "OIDC 配置格式错误")
		return
	}
	if err := h.svc.SaveConfig(c.Request.Context(), middleware.UserID(c), &service.OIDCConfigInput{
		Enabled:                   req.Enabled,
		Issuer:                    req.Issuer,
		ClientID:                  req.ClientID,
		RedirectURI:               req.RedirectURI,
		FrontendURI:               req.FrontendURI,
		Scopes:                    req.Scopes,
		GroupsClaim:               req.GroupsClaim,
		AdminClaim:                req.AdminClaim,
		AdminClaimValue:           req.AdminClaimValue,
		AllowMissingEmailVerified: req.AllowMissingEmailVerified,
		NewSecret:                 req.ClientSecret,
	}); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"message": "OIDC 配置已保存"})
}

// TestOidcSettings POST /api/v1/admin/system/oidc-settings/test（管理员）。
//
//	@Summary	OIDC 连接测试（管理员）
//	@Description	拉取 IdP 发现文档并报告可达性与关键端点。
//	@Tags oidc
//	@Produce	json
//	@Success	200	{object}	object{issuer=string,authorization_endpoint=string,token_endpoint=string,userinfo_endpoint=string}
//	@Failure	422	{object}	httpx.ErrorBody
//	@Router		/api/v1/admin/system/oidc-settings/test [post]
//	@Security	BearerAuth
func (h *OIDCHandler) TestOidcSettings(c *gin.Context) {
	result, err := h.svc.TestConnection(c.Request.Context())
	if err != nil {
		httpx.Fail(c, httpx.CodeValidation, "连接失败: "+err.Error())
		return
	}
	httpx.OK(c, result)
}
