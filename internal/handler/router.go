package handler

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"woodpecker/internal/config"
	"woodpecker/internal/httpx"
	"woodpecker/internal/jwt"
	"woodpecker/internal/metrics"
	"woodpecker/internal/middleware"
	"woodpecker/internal/model"
)

// UserLookupRepo Auth 中间件所需的用户状态查询（*repo.UserRepo 满足该接口）。
type UserLookupRepo interface {
	GetByID(ctx context.Context, id int64) (*model.User, error)
}

// Deps 组合根注入：main.go 构造 repos/services 后传入（技术选型 §5 分层）。
type Deps struct {
	Cfg   *config.Config
	DB    *gorm.DB
	Auth  *AuthHandler
	Admin *AdminUsersHandler
	KB    *KBHandler
	// KBIcon 知识库自定义图标（方案 C）；nil=不注册路由（最小组装兼容）
	KBIcon   *KBIconHandler
	UserRepo UserLookupRepo
	Issuer   *jwt.Issuer

	// M3：模型服务配置（FR-12）
	ModelCfg *ModelCfgHandler

	// M4：文档与摄取（FR-03/04/05/11）
	Document *DocumentHandler

	// M5：混合检索（FR-10）
	Search *SearchHandler

	// M6：会话与问答（FR-07/08/09/14）
	Chat *ChatHandler

	// M7：系统设置与审计/反馈查询（FR-13 / FR-14 / FR-15）
	AdminSettings *AdminSettingsHandler

	// M10：邮箱邀请制注册（FR-16）
	Invite *InviteHandler

	// M12：用户组与组授权（FR-18）
	Groups *GroupHandler

	// M13：企业单点登录 SSO / OIDC（FR-19）
	OIDC *OIDCHandler

	// M15：个人 API Token（FR-20）；nil=不注册路由（最小组装兼容）
	Tokens *APITokenHandler

	// 个人资料（昵称/手机号/邮箱改绑/头像）；nil=不注册路由（最小组装兼容）
	Profile *ProfileHandler

	// 首次启动引导（env/web）；nil=不注册 setup 端点
	Setup *SetupHandler

	// 功能开关（P1）：nil=不注册路由，入口校验一律放行（最小组装/测试兼容）
	FeatureFlags *FeatureFlagHandler
	// 运维概览（P1，后台管理员）；nil=不注册路由
	Ops *OpsHandler
	// 平台首页概览（P1，平台管理员）；nil=不注册路由
	PlatformOverview *PlatformOverviewHandler
	// 全局搜索（P2，登录用户）；nil=不注册路由
	GlobalSearch *GlobalSearchHandler
	// 站内通知（P3，登录用户）；nil=不注册路由
	Notifications *NotificationHandler

	KBLookup middleware.KBLookup
	// OnAdminKBAccess 管理员以非成员身份访问库时回调（审计）
	OnAdminKBAccess func(ctx context.Context, userID, kbID int64, method, path, ip string)

	Pinger Pinger // 可选：测试注入探针；为空时由 DB 派生
	// RedisPinger 可选：Redis（asynq 队列/默认配置缓存）探针；为空时探针视为未配置该依赖（P2-27）
	RedisPinger Pinger
	// RateLimiter 可选：登录态全局限流器（阶段三：nil=进程内 memory 缺省；生产组合根
	// 按 RATE_LIMIT_BACKEND 注入 memory/Redis 分布式后端）。头像上传等路由级限流
	// 仍为 memory（防刷盘维度，单实例内语义足够，分布式由全局限流器承担）。
	RateLimiter middleware.Limiter

	// PublicRateLimiter 可选：公开认证端点 IP 限流器（P1-A：登录/注册/邀请校验/OIDC）。
	// nil=按 PUBLIC_RATE_LIMIT_PER_MIN 进程内缺省；生产组合根按 RATE_LIMIT_BACKEND
	// 注入 Redis 后端，使多副本共享计数。
	PublicRateLimiter middleware.Limiter

	// NoRoute 可选：非 API 路径兜底处理器——单二进制部署时内嵌前端 SPA
	// （internal/web.Handler()，见 scripts/deploy 裸机方案）；为空保持 gin 默认 404。
	NoRoute gin.HandlerFunc
}

// NewRouter 装配全局中间件与 /api/v1 路由（阶段四-12：路由注册按域拆至 router_routes.go）。
// 全部 HTTP 端点（含探针与 MCP）统一挂在 /api/v1 下，根路径不注册任何路由——
// 未匹配路径交给 NoRoute（内嵌前端 SPA 或 gin 默认 404）；TestAllRoutesUnderAPIPrefix 守卫。
func NewRouter(d Deps) *gin.Engine {
	cfg := d.Cfg
	if cfg.LogLevel != "debug" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	// 可信代理（TRUSTED_PROXIES）：只有清单内的反代带来的 X-Forwarded-For / X-Real-IP 才被采信，
	// 其余请求的客户端 IP 取 TCP 对端地址。gin 默认信任所有来源，等于任何人都能伪造请求头
	// 绕过按 IP 的限流、污染审计记录；这里显式收敛为"默认不信任任何代理"。
	if err := r.SetTrustedProxies(trustedProxyList(cfg.TrustedProxies)); err != nil {
		panic(fmt.Errorf("TRUSTED_PROXIES 无效: %w", err)) // config.Validate 已在启动期拦截
	}
	r.Use(
		middleware.RequestID(),
		middleware.Logger(),
		// 指标中间件必须在 Recovery 外层：panic 路径才能以 500 计入（阶段一可观测性）
		metrics.Middleware(),
		middleware.CORS(cfg.CORSOrigins),
		gin.Recovery(),
	)

	var pinger Pinger
	if d.Pinger != nil {
		pinger = d.Pinger
	} else {
		sqlDB, err := d.DB.DB()
		if err != nil {
			panic(err)
		}
		pinger = func(ctx context.Context) error { return sqlDB.PingContext(ctx) }
	}

	v1 := r.Group("/api/v1")
	v1.GET("/healthz", Health()) // liveness：仅进程存活，不探测依赖（根路径不再提供副本）
	v1.GET("/readyz", Readyz(pinger, d.RedisPinger))
	// Prometheus 指标（阶段一可观测性）：仅聚合统计；公网部署时配置
	// METRICS_ALLOW_CIDRS 做来源 IP 白名单（P1-C），为空保持旧行为（不限制）。
	v1.GET("/metrics", middleware.IPAllowlist(cfg.MetricsAllowCIDRs), Metrics())

	// 登录态全局限流（API 设计 §1，阈值可配 RATE_LIMIT_PER_MIN，<=0 关闭）：
	// 后端按组合根注入（阶段三：memory / Redis 分布式，nil 回退 memory）
	limiter := d.RateLimiter
	if limiter == nil {
		limiter = middleware.NewRateLimiter(cfg.RateLimitPerMin, time.Minute)
	}
	publicLimiter := d.PublicRateLimiter
	if publicLimiter == nil {
		publicLimiter = middleware.NewRateLimiter(cfg.PublicRateLimitPerMin, time.Minute)
	}

	// 接口文档仅开发环境可见；生产环境不注册 /api/v1/docs 路由。
	registerAPIDocs(v1, cfg.Env)

	// 各业务域（注册顺序与拆分前逐行等价）
	registerAuth(v1, d, publicLimiter)
	mustChangeOK := registerUserScope(v1, d, limiter)
	registerKB(v1, mustChangeOK, d)
	registerConversations(mustChangeOK, d)
	registerAdmin(v1, d, limiter)
	registerMCP(v1, d)

	registerNoRoute(r, d)
	return r
}

// trustedProxyList 把 TRUSTED_PROXIES（逗号分隔的 IP/CIDR）转成 gin.SetTrustedProxies 需要的切片。
func trustedProxyList(raw string) []string {
	var list []string
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			list = append(list, part)
		}
	}
	return list
}

func registerNoRoute(r *gin.Engine, d Deps) {
	r.NoRoute(func(c *gin.Context) {
		// 未知 API（含生产环境关闭的 /docs、已下线的旧 admin 路径）必须返回 JSON 404，
		// 不能交给 SPA 回退成 index.html 造成“页面存在”的假象。
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			httpx.FailWith(c, http.StatusNotFound, httpx.CodeNotFound, "接口不存在")
			return
		}
		if d.NoRoute != nil {
			d.NoRoute(c)
			return
		}
		c.Status(http.StatusNotFound)
	})
}

// userLookup Auth 中间件的用户状态查询：一次回查同时提供 token_version 比对、
// 禁用校验与首登强制改密标记（审计 P1-4，避免每请求多一次查库）。
func userLookup(users UserLookupRepo) middleware.UserLookup {
	return func(c *gin.Context, userID int64) (middleware.UserState, error) {
		u, err := users.GetByID(c.Request.Context(), userID)
		if err != nil {
			return middleware.UserState{}, err
		}
		return middleware.UserState{
			Status:             u.Status,
			TokenVersion:       u.TokenVersion,
			MustChangePassword: u.MustChangePassword,
			AdminRole:          u.EffectiveAdminRole(),
			IsAdmin:            model.IsManagementAdmin(u.EffectiveAdminRole()),
		}, nil
	}
}

// apiTokenLookup Auth 中间件的 API Token 校验闭包（M15 / FR-20）：
// 明文 wpk_ 串 → service 校验（无效/吊销/过期统一 TOK_002）→ 返回所属用户 ID 与 scope。
// 用户状态（禁用即时失效 / CtxIsAdmin）由 Auth 内既有 lookup 回查覆盖。
// handler 为 nil 时返回 nil（Auth 跳过 token 分流，最小组装兼容）。
func apiTokenLookup(h *APITokenHandler) middleware.TokenLookup {
	if h == nil {
		return nil
	}
	return func(c *gin.Context, bearer string) (int64, string, error) {
		info, err := h.svc.ValidateToken(c.Request.Context(), bearer)
		if err != nil {
			return 0, "", err
		}
		return info.UserID, info.Scope, nil
	}
}

// chatAccess 会话端点不做路径级拦截：成员资格与所属用户校验在 service.canAccess 统一处理
// （非成员与他人的会话统一 404，不泄露存在性）；该函数仅为分组占位（保持路由组结构清晰）。
func chatAccess(_ *ChatHandler, _ middleware.KBLookup) gin.HandlerFunc {
	return func(c *gin.Context) { c.Next() }
}
