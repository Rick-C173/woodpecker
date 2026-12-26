package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"woodpecker/internal/httpx"
	"woodpecker/internal/jwt"
	"woodpecker/internal/model"
)

// 双凭证：JWT 服务交互式会话；个人 API Token（wpk_ 前缀）服务机器客户端
// （脚本/CI/CLI，MCP Server 前置）。管理页随前端整体重构落地（方向待办-3）。
const (
	CtxUserID    = "user_id"
	CtxIsAdmin   = "is_admin"   // 兼容：管理类管理员（role=1/2），运维员工只读为 false
	CtxAdminRole = "admin_role" // 0=user 1=sysadmin 2=tenant_admin 3=ops_viewer
	// CtxMustChangePassword 当前会话是否被标记「首次登录必须修改初始密码」。
	CtxMustChangePassword = "must_change_password"
	// CtxTokenScope API Token 的权限范围（P2-B；JWT 会话固定 full）。
	CtxTokenScope = "token_scope"
)

// UserState Auth 中间件所需的用户状态快照。
// status/token_version/must_change_password/admin_role 由**一次**查库取全，
// 避免每个请求额外多一次查询（审计 P1-4 要求复用 userLookup 的既有回查）。
type UserState struct {
	Status             int16
	TokenVersion       int
	MustChangePassword bool
	AdminRole          int16
	IsAdmin            bool // 兼容：AdminRole != 0
}

// UserLookup 按 user_id 取用户状态；找不到/出错视为登录状态失效。
type UserLookup func(c *gin.Context, userID int64) (UserState, error)

// TokenLookup 校验 API Token 明文（wpk_ 前缀），返回所属用户 ID 与 scope；
// 无效/吊销/过期由实现返回 *service.ServiceError（TOK_002）。
type TokenLookup func(c *gin.Context, bearer string) (int64, string, error)

// Auth 双凭证鉴权（API设计.md）：
// - Bearer 串带 wpk_ 前缀 → API Token 路径：token 校验（TOK_002）→ 用户状态回查
// （禁用即 AUTH_003）；跳过 token_version 比对——改密/权限变更不使机器凭证失效，
// 用户禁用仍即时失效（每请求查 Status）；CtxMustChangePassword 固定 false（机器凭证
// 不受首登改密约束）；CtxIsAdmin 取 DB 实时值
// - 否则走 JWT：解析失败/过期/版本号不符 → 401 AUTH_004
//
// JWT 路径同样每请求执行 userLookup 回查，角色与状态直接取 DB 实时快照（不额外增加 SQL），
// token_version 比对负责吊销旧会话，DB 角色负责兜底任何版本碰撞下的越权残留。
func Auth(issuer *jwt.Issuer, lookup UserLookup, tokens TokenLookup) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenStr, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok || tokenStr == "" {
			httpx.AbortFailWith(c, http.StatusUnauthorized, httpx.CodeAuthStaleToken, "未登录或凭证无效")
			return
		}
		if strings.HasPrefix(tokenStr, httpx.TokenPrefix) && tokens != nil {
			userID, scope, err := tokens(c, tokenStr)
			if err != nil {
				// 无效/吊销/过期由 service 返回 *httpx.ServiceError(TOK_002)，存储故障返回 SYS_001 或普通 error；
				// 统一走 FailServiceError，避免把 DB 故障伪装成 401 TOK_002。
				httpx.FailServiceError(c, err)
				c.Abort()
				return
			}
			state, err := lookup(c, userID)
			if err != nil {
				httpx.AbortFailWith(c, http.StatusUnauthorized, httpx.CodeTokenInvalid, "API Token 无效")
				return
			}
			if state.Status != 1 {
				httpx.AbortFailWith(c, http.StatusUnauthorized, httpx.CodeAuthDisabled, "账号已被禁用，请联系管理员")
				return
			}
			role := roleFromUserState(state)
			c.Set(CtxUserID, userID)
			c.Set(CtxAdminRole, role)
			c.Set(CtxIsAdmin, model.IsManagementAdmin(role))
			c.Set(CtxMustChangePassword, false)
			c.Set(CtxTokenScope, scope)
			c.Next()
			return
		}
		claims, err := issuer.Parse(tokenStr)
		if err != nil {
			httpx.AbortFailWith(c, http.StatusUnauthorized, httpx.CodeAuthStaleToken, "登录状态已失效，请重新登录")
			return
		}
		state, err := lookup(c, claims.UserID)
		if err != nil {
			httpx.AbortFailWith(c, http.StatusUnauthorized, httpx.CodeAuthStaleToken, "登录状态已失效，请重新登录")
			return
		}
		if state.Status != 1 {
			httpx.AbortFailWith(c, http.StatusUnauthorized, httpx.CodeAuthDisabled, "账号已被禁用，请联系管理员")
			return
		}
		if state.TokenVersion != claims.TokenVersion {
			httpx.AbortFailWith(c, http.StatusUnauthorized, httpx.CodeAuthStaleToken, "登录状态已失效，请重新登录")
			return
		}
		role := roleFromUserState(state)
		c.Set(CtxUserID, claims.UserID)
		c.Set(CtxAdminRole, role)
		c.Set(CtxIsAdmin, model.IsManagementAdmin(role))
		c.Set(CtxMustChangePassword, state.MustChangePassword)
		c.Set(CtxTokenScope, model.TokenScopeFull)
		c.Next()
	}
}

// roleFromUserState 从每请求回查到的用户状态取有效角色（兼容仅提供 IsAdmin 的旧测试夹具）。
func roleFromUserState(state UserState) int16 {
	role := state.AdminRole
	if role == 0 && state.IsAdmin {
		role = model.UserRoleSysAdmin
	}
	return role
}

// passwordChangeAllowlist 强制改密期间仍可访问的端点（"METHOD 完整路径"）。
//
// 改密接口的正式路径是 POST /api/v1/auth/password（API设计.md）；
// /auth/change-password、auth/logout、auth/me 为契约预留路径（当前路由未实现），
// 一并列入白名单，后续新增这些路由时无需再改中间件。
var passwordChangeAllowlist = map[string]struct{}{
	"POST /api/v1/auth/password":        {},
	"POST /api/v1/auth/change-password": {},
	"POST /api/v1/auth/logout":          {},
	"GET /api/v1/auth/me":               {},
	"GET /api/v1/healthz":               {},
}

// RequirePasswordChanged 「首次登录强制修改初始密码」的服务端强制。
// 必须挂在 Auth 之后；标记为 true 的会话只放行 passwordChangeAllowlist，其余一律 403 AUTH_007。
// 改密成功后 service 把 must_change_password 置 false 并 bump token_version（service/auth.go
// ChangePassword），下一次请求从 DB 读到的最新值即为 false，放行自然恢复。
func RequirePasswordChanged() gin.HandlerFunc {
	return func(c *gin.Context) {
		v, ok := c.Get(CtxMustChangePassword)
		if !ok || v != true {
			c.Next()
			return
		}
		if _, allowed := passwordChangeAllowlist[c.Request.Method+" "+c.Request.URL.Path]; allowed {
			c.Next()
			return
		}
		httpx.AbortFailWith(c, http.StatusForbidden, httpx.CodeAuthMustChangePassword, "需先修改初始密码")
	}
}

// Admin 管理类管理员门槛（后台/平台管理员，运维员工只读角色不通过），须挂在 Auth 之后。
func Admin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !model.IsManagementAdmin(AdminRole(c)) {
			httpx.AbortFailWith(c, http.StatusForbidden, httpx.CodeForbidden, "无权限执行该操作")
			return
		}
		c.Next()
	}
}

// RequireBackofficeRead 后台只读门槛：后台管理员(sysadmin)或运维员工(ops_viewer)。
// 仅用于 GET/只读查询端点；写操作仍须 RequireSysAdmin。
func RequireBackofficeRead() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !model.IsBackofficeRole(AdminRole(c)) {
			httpx.AbortFailWith(c, http.StatusForbidden, httpx.CodeForbidden, "无权限查看后台数据")
			return
		}
		c.Next()
	}
}

// RequireSysAdmin 后台管理员门槛（运维/平台配置）。
func RequireSysAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if AdminRole(c) != model.UserRoleSysAdmin {
			httpx.AbortFailWith(c, http.StatusForbidden, httpx.CodeForbidden, "无权限执行该操作（需后台管理员）")
			return
		}
		c.Next()
	}
}

// RequireTenantAdmin 平台管理员门槛（业务管理）。
func RequireTenantAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if AdminRole(c) != model.UserRoleTenantAdmin {
			httpx.AbortFailWith(c, http.StatusForbidden, httpx.CodeForbidden, "无权限执行该操作（需平台管理员）")
			return
		}
		c.Next()
	}
}

// AdminRole 当前登录用户的管理员角色：0=普通用户 1=后台管理员 2=平台管理员 3=运维员工（只读）。
func AdminRole(c *gin.Context) int16 {
	if v, ok := c.Get(CtxAdminRole); ok {
		if r, ok := v.(int16); ok {
			return r
		}
	}
	// 兼容仅设置 CtxIsAdmin 的旧测试/中间件
	if IsAdmin(c) {
		return model.UserRoleSysAdmin
	}
	return model.UserRoleUser
}

// IsSysAdmin / IsTenantAdmin / IsOpsViewer 角色判定（服务层用于管理员豁免/权限分支）。
func IsSysAdmin(c *gin.Context) bool    { return AdminRole(c) == model.UserRoleSysAdmin }
func IsTenantAdmin(c *gin.Context) bool { return AdminRole(c) == model.UserRoleTenantAdmin }
func IsOpsViewer(c *gin.Context) bool   { return AdminRole(c) == model.UserRoleOpsViewer }
func IsManagementAdmin(c *gin.Context) bool {
	return model.IsManagementAdmin(AdminRole(c))
}

// UserID 从 ctx 取当前登录用户 ID（handler 层使用）。
func UserID(c *gin.Context) int64 {
	if v, ok := c.Get(CtxUserID); ok {
		if id, ok := v.(int64); ok {
			return id
		}
	}
	return 0
}

// IsAdmin 当前登录用户是否管理员。
func IsAdmin(c *gin.Context) bool {
	v, ok := c.Get(CtxIsAdmin)
	return ok && v == true
}

// TokenScope 当前凭证的 API Token scope；JWT 会话返回 full。
func TokenScope(c *gin.Context) string {
	v, ok := c.Get(CtxTokenScope)
	if !ok {
		return model.TokenScopeFull
	}
	if s, ok := v.(string); ok && s != "" {
		return s
	}
	return model.TokenScopeFull
}

// RequireTokenWrite API Token 只读 scope 的写方法拦截（P2-B）：read token 仅允许
// GET/HEAD/OPTIONS，其余方法返回 403 TOK_003。必须挂在 Auth 之后。
func RequireTokenWrite() gin.HandlerFunc {
	return func(c *gin.Context) {
		if TokenScope(c) == model.TokenScopeRead {
			switch c.Request.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
			default:
				httpx.AbortFailWith(c, http.StatusForbidden, httpx.CodeTokenScope, "API Token 为只读权限，不可执行写操作")
				return
			}
		}
		c.Next()
	}
}
