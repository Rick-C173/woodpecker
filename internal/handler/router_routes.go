package handler

// 路由注册（阶段四工程减负-12）：按业务域拆分注册函数，NewRouter 只做引擎装配与
// 串联（md/核心架构与痛点.md §7 痛点 A1——单一巨型注册函数收敛）。
// 各域函数保持与拆分前逐行等价的注册顺序与中间件链；可选 handler 的 nil 判断
// （最小组装兼容，测试依赖）原样保留，统一只出现在各域函数内部。

import (
	"time"

	"github.com/gin-gonic/gin"

	"woodpecker/internal/mcpserver"
	"woodpecker/internal/middleware"
	"woodpecker/internal/service"
)

// featureGate 功能开关路由门槛（P1）：d.FeatureFlags 为 nil 时一律放行。
func featureGate(d Deps, key string) gin.HandlerFunc {
	return middleware.FeatureGate(d.FeatureFlags.Enabled, key)
}

// registerAuth 认证公开端点：账密/自助注册/首管理员引导（P0-3）、邀请校验与持邀注册
// （FR-16）、SSO / OIDC 全流程（FR-19；未启用时 login 404、前端按钮隐藏）。
// P1-A：全部公开端点按来源 IP 限流（无登录态可用的用户维度；Redis 后端时多副本共享）。
func registerAuth(v1 *gin.RouterGroup, d Deps, limiter middleware.Limiter) {
	pub := v1.Group("", limiter.Handler(middleware.IPKey))
	pub.POST("/auth/login", d.Auth.Login)
	pub.POST("/auth/register", d.Auth.Register)
	// 首管理员引导（P0-3）：公开端点，前端登录页据此显隐「初始化管理员」表单
	pub.GET("/auth/bootstrap", d.Auth.BootstrapStatus)
	// 双管理员首次引导（env/web）：仅 web 模式且无管理员时可用，token 校验在 service 层
	if d.Setup != nil {
		pub.GET("/setup/status", d.Setup.Status)
		pub.POST("/setup/bootstrap", d.Setup.Bootstrap)
	}
	// M10：邮箱邀请制（FR-16）公开端点
	if d.Invite != nil {
		pub.GET("/auth/invitations/:token", d.Invite.ValidateInvitation)
		pub.POST("/auth/register/invited", d.Invite.RegisterInvited)
	}

	// M13：SSO / OIDC（FR-19，公开）
	if d.OIDC != nil {
		pub.GET("/auth/oidc/status", d.OIDC.Status)
		pub.GET("/auth/oidc/login", d.OIDC.Login)
		pub.GET("/auth/oidc/callback", d.OIDC.Callback)
		pub.POST("/auth/oidc/token", d.OIDC.TokenExchange)
	}
	if d.FeatureFlags != nil {
		pub.GET("/auth/features", d.FeatureFlags.PublicEffective)
	}
}

// registerUserScope 登录态端点：全局限流 → Auth → 改密/资料读取（改密白名单）→
// 首登强制改密拦截（PRD FR-01 / 审计 P1-4）→ 资料修改与个人 API Token。
// 返回 mustChangeOK 组（与 authed 权限一致，仅多一层状态拦截）供后续域继续挂载。
func registerUserScope(v1 *gin.RouterGroup, d Deps, limiter middleware.Limiter) *gin.RouterGroup {
	authed := v1.Group("", middleware.Auth(d.Issuer, userLookup(d.UserRepo), apiTokenLookup(d.Tokens)), limiter.Handler(middleware.UserKey), middleware.RequireTokenWrite())
	// 改密接口本身（含首登强制改密）不受强制改密拦截；成功后 token_version+1 需重新登录。
	authed.POST("/auth/password", d.Auth.ChangePassword)
	// 个人资料读取（昵称/邮箱/手机号/头像标记）：与改密同列强制改密白名单——
	// 首登未改密时允许查看资料（middleware.passwordChangeAllowlist 已预留 GET /api/v1/auth/me）。
	if d.Profile != nil {
		authed.GET("/auth/me", d.Profile.Me)
	}
	// 任意登录用户可看他人头像（未上传 404，前端回退首字母）。
	if d.Profile != nil {
		authed.GET("/users/:id/avatar", d.Profile.GetAvatar)
	}

	// 首登强制改密（PRD FR-01 / 审计 P1-4）：除改密白名单外，带 must_change_password 的会话一律 403 AUTH_07。
	// mustChangeOK 与 authed 权限完全一致，只是多一层状态拦截。
	mustChangeOK := authed.Group("", middleware.RequirePasswordChanged())

	// 个人资料修改（昵称 / 手机号 / 邮箱改绑 / 头像）：登录名不可改；改资料不让登录态失效。
	// 头像上传单路由限流 10 req/min（与问答限流同档，防刷盘）。
	if d.Profile != nil {
		mustChangeOK.PATCH("/auth/me", d.Profile.UpdateMe)
		mustChangeOK.PUT("/auth/me/phone", d.Profile.SetPhone)
		mustChangeOK.DELETE("/auth/me/phone", d.Profile.ClearPhone)
		mustChangeOK.POST("/auth/email/change-requests", d.Profile.RequestEmailChange)
		mustChangeOK.POST("/auth/email/confirm", d.Profile.ConfirmEmailChange)
		mustChangeOK.DELETE("/auth/email/change-requests", d.Profile.CancelEmailChange)
		avatarLimiter := middleware.NewRateLimiter(10, time.Minute)
		mustChangeOK.PUT("/auth/me/avatar", avatarLimiter.Handler(middleware.UserKey), d.Profile.UploadAvatar)
		mustChangeOK.DELETE("/auth/me/avatar", d.Profile.RemoveAvatar)
	}

	// 个人 API Token（M15 / FR-20）：仅本人管理；首登未改密的 JWT 会话不可创建
	// （机器凭证路径 must_change_password 恒为 false，不受此拦截）。
	if d.Tokens != nil {
		mustChangeOK.GET("/tokens", d.Tokens.List)
		mustChangeOK.POST("/tokens", d.Tokens.Create)
		mustChangeOK.DELETE("/tokens/:id", d.Tokens.Revoke)
	}

	// 当前登录用户的有效功能开关：首登未改密也允许读取，避免改密页/布局因 403 异常。
	if d.FeatureFlags != nil {
		authed.GET("/features", d.FeatureFlags.Effective)
	}

	// 对话模型选择（一期）：系统 + 我的模型。目录只读；我的模型增删改与测试仅本人。
	// 关闭 model_selection 后，目录与私有模型管理接口均返回 403；问答服务同时回退系统默认。
	if d.ModelCfg != nil {
		modelSelection := featureGate(d, service.FeatureModelSelect)
		mustChangeOK.GET("/chat-models", modelSelection, d.ModelCfg.ListChatModels)
		my := mustChangeOK.Group("/me/chat-models", modelSelection)
		my.GET("", d.ModelCfg.ListMyChatModels)
		my.POST("", d.ModelCfg.CreateMyChatModel)
		my.PATCH("/:id", d.ModelCfg.UpdateMyChatModel)
		my.DELETE("/:id", d.ModelCfg.DeleteMyChatModel)
		testLimiter := middleware.NewRateLimiter(10, time.Minute)
		my.POST("/:id/test", testLimiter.Handler(middleware.UserKey), d.ModelCfg.TestMyChatModel)
	}

	// 全局搜索（P2）：知识库/文档名称 + 我的会话标题，按权限过滤。
	if d.GlobalSearch != nil {
		mustChangeOK.GET("/search", featureGate(d, service.FeatureGlobalSearch), d.GlobalSearch.Get)
	}

	// 站内通知（P3）：列表/单人已读/全部已读，仅本人。
	if d.Notifications != nil {
		mustChangeOK.GET("/notifications", d.Notifications.List)
		mustChangeOK.POST("/notifications/:id/read", d.Notifications.Read)
		mustChangeOK.POST("/notifications/read-all", d.Notifications.ReadAll)
	}
	return mustChangeOK
}

// registerKB 知识库域（FR-02 / FR-17 / FR-18 / FR-10 / FR-03~05 / FR-11）：
// 建改删与成员授权仅管理员；库内读取需成员资格（R6 不可见原则）；文档读写按 R6 角色分级。
func registerKB(v1, mustChangeOK *gin.RouterGroup, d Deps) {
	// 管理员以非成员身份访问库时回调审计（kb.admin_access）
	var adminBypass func(*gin.Context, int64, int64)
	if d.OnAdminKBAccess != nil {
		adminBypass = func(c *gin.Context, userID, kbID int64) {
			d.OnAdminKBAccess(c.Request.Context(), userID, kbID,
				c.Request.Method, c.Request.URL.Path, c.ClientIP())
		}
	}
	kbs := mustChangeOK.Group("/kbs")
	kbs.GET("", d.KB.List)
	kbs.POST("", middleware.Admin(), d.KB.Create)
	kb := kbs.Group("/:kb", middleware.KBAccess(d.KBLookup, adminBypass))
	kb.GET("", d.KB.Get)
	kb.PATCH("", middleware.Admin(), d.KB.Update)
	kb.DELETE("", middleware.Admin(), d.KB.Delete)
	// 知识库自定义图标：成员可读；上传/内置选择/移除需管理员或库内管理者（owner）
	if d.KBIcon != nil {
		kb.GET("/icon", d.KBIcon.Get)
		iconWrite := middleware.RequireKBOwner()
		kb.PUT("/icon", iconWrite, d.KBIcon.Upload)
		kb.PUT("/icon/builtin", iconWrite, d.KBIcon.SetBuiltin)
		kb.DELETE("/icon", iconWrite, d.KBIcon.Remove)
	}
	// 成员管理（R6）：管理员或库内管理者（owner 可授权，FR-02 扩展）
	members := kb.Group("/members", middleware.KBMemberManager())
	members.GET("", d.KB.ListMembers)
	members.POST("", d.KB.AddMember)
	members.PATCH("/:user", d.KB.UpdateMemberRole)
	members.DELETE("/:user", d.KB.RemoveMember)

	// 组授权（FR-18）：管理员或库内管理者
	if d.Groups != nil {
		gr := kb.Group("/group-roles", middleware.KBMemberManager())
		gr.GET("", d.Groups.ListGrants)
		gr.POST("", d.Groups.Grant)
		gr.PATCH("/:group", d.Groups.UpdateGrant)
		gr.DELETE("/:group", d.Groups.RevokeGrant)
	}

	// 检索（FR-10，API设计.md §3.7）：成员可用（KBAccess 已拦截）
	if d.Search != nil {
		kb.GET("/search", d.Search.Search)
	}

	// 知识库级模型配置（二期重排 / 三期向量）：仅管理员
	if d.ModelCfg != nil {
		kb.GET("/model-config", middleware.Admin(), d.ModelCfg.GetKBRerankConfig)
		kb.PATCH("/model-config", middleware.Admin(), d.ModelCfg.UpdateKBRerankConfig)
		kb.GET("/embedding-config", middleware.Admin(), d.ModelCfg.GetKBEmbeddingConfig)
		kb.PATCH("/embedding-config", middleware.Admin(), d.ModelCfg.UpdateKBEmbeddingConfig)
	}
	// 三期：切换向量模型后全库重建索引（管理员）
	if d.Document != nil {
		kb.POST("/reindex", middleware.Admin(), d.Document.ReindexAll)
	}

	// 会话（FR-09，API设计.md §3.7）：库内建/列（成员），详情/问答在顶层 /conversations 组
	if d.Chat != nil {
		kb.GET("/conversations", d.Chat.ListConversations)
		kb.POST("/conversations", d.Chat.CreateConversation)
	}

	// 文档与摄取（FR-03/04/05/11，API设计.md §3.6）
	// 读取=成员（KBAccess 已拦截）；接入/重试/同步=编辑者+；删除/重建索引=管理者+（R6）
	if d.Document != nil {
		docs := kb.Group("/documents")
		docs.GET("", d.Document.List)
		docs.GET("/:doc", d.Document.Get)
		docs.GET("/:doc/files", d.Document.ListFiles)
		docs.GET("/:doc/files/:file/content", featureGate(d, service.FeatureFilePreview), d.Document.PreviewFile)
		docs.POST("/git", middleware.RequireKBEditor(), d.Document.CreateGit)
		docs.POST("/upload", middleware.RequireKBEditor(), d.Document.CreateUpload)
		docs.POST("/url", middleware.RequireKBEditor(), d.Document.CreateURL)
		docs.POST("/:doc/retry", middleware.RequireKBEditor(), d.Document.Retry)
		docs.POST("/:doc/sync", middleware.RequireKBEditor(), d.Document.Sync)
		docs.DELETE("/:doc", middleware.RequireKBOwner(), d.Document.Delete)
		docs.POST("/:doc/reindex", middleware.RequireKBOwner(), d.Document.Reindex)
		// G1 入门清单：置顶/取消「必读」（管理者+，与删除/重建同档；审计 document.pin）
		docs.PATCH("/:doc/pinned", middleware.RequireKBOwner(), d.Document.SetPinned)
		// M14 Git 自动同步：定时拉取开关 + webhook 验签 token（编辑者+）
		docs.PATCH("/:doc/auto-sync", featureGate(d, service.FeatureAutoSync), middleware.RequireKBEditor(), d.Document.SetAutoSync)
		docs.POST("/:doc/webhook-secret", middleware.RequireKBEditor(), d.Document.RotateWebhookSecret)
		// M14 webhook 回调：公开路由（Git 平台调用，X-Woodpecker-Token 校验替代用户认证）
		v1.POST("/kbs/:kb/documents/:doc/webhook", d.Document.Webhook)
	}
}

// registerConversations 会话与问答（FR-07/09，API设计.md §3.7）：访问规则在 service 层
// （先校验库成员资格再校验所属用户，非成员/他人会话统一 404）；提问挂问答限流 10 req/min。
func registerConversations(mustChangeOK *gin.RouterGroup, d Deps) {
	if d.Chat == nil {
		return
	}
	convs := mustChangeOK.Group("/conversations", chatAccess(d.Chat, d.KBLookup))
	convs.GET("", d.Chat.ListRecent)
	convs.GET("/:c", d.Chat.GetConversation)
	convs.PATCH("/:c", d.Chat.RenameConversation)
	convs.DELETE("/:c", d.Chat.DeleteConversation)
	convs.POST("/:c/messages", middleware.NewRateLimiter(10, time.Minute).Handler(middleware.UserKey), d.Chat.Ask)
	mustChangeOK.POST("/messages/:m/regenerate", d.Chat.Regenerate)
	// P2-A 继续生成：与重新生成同档限流（SSE 生成类端点）
	mustChangeOK.POST("/messages/:m/continue", middleware.NewRateLimiter(10, time.Minute).Handler(middleware.UserKey), d.Chat.Continue)
	mustChangeOK.POST("/messages/:m/feedback", featureGate(d, service.FeatureFeedback), d.Chat.Feedback)
	mustChangeOK.DELETE("/messages/:m/feedback", featureGate(d, service.FeatureFeedback), d.Chat.DeleteFeedback)
}

// registerAdmin 管理员域：用户/邀请/邮件配置/用户组/OIDC 配置/模型服务/系统设置与审计反馈。
// 中间件顺序：Auth → 限流 → 强制改密（限流必须在 Auth 之后才能取到 user key，P2-30）；
// 组级不再统一要求管理类管理员：/admin/system 读接口允许运维员工（P3），
// /admin/platform 与旧 /admin/* 分别按角色收紧。
func registerAdmin(v1 *gin.RouterGroup, d Deps, limiter middleware.Limiter) {
	admin := v1.Group("/admin",
		middleware.Auth(d.Issuer, userLookup(d.UserRepo), apiTokenLookup(d.Tokens)),
		limiter.Handler(middleware.UserKey),
		middleware.RequireTokenWrite(),
	)
	{
		au := d.Admin
		// 旧路径兼容期：先通过管理类管理员门槛（普通用户得到 FORBIDDEN，而非 AUTH_07），
		// 再执行强制改密与具体角色校验；业务接口仅平台管理员，系统/安全接口仅后台管理员。
		legacy := admin.Group("", middleware.Admin(), middleware.RequirePasswordChanged())
		requireSys := middleware.RequireSysAdmin()
		requireTenant := middleware.RequireTenantAdmin()
		legacy.GET("/users", requireTenant, au.List)
		legacy.POST("/users", requireTenant, au.Create)
		legacy.PATCH("/users/:id", requireTenant, au.Patch)
		legacy.POST("/users/:id/reset-password", requireTenant, au.ResetPassword)
		// M10：邮箱邀请制（FR-16）
		if d.Invite != nil {
			legacy.POST("/invitations", requireTenant, d.Invite.CreateInvitations)
			legacy.GET("/invitations", requireTenant, d.Invite.ListInvitations)
			legacy.POST("/invitations/:id/resend", requireTenant, d.Invite.ResendInvitation)
			legacy.DELETE("/invitations/:id", requireTenant, d.Invite.RevokeInvitation)
			legacy.GET("/email-settings", requireTenant, d.Invite.GetEmailSettings)
			legacy.PATCH("/email-settings", requireTenant, d.Invite.UpdateEmailSettings)
			legacy.POST("/email-settings/test", requireTenant, d.Invite.TestEmail)
		}

		// M12：用户组（FR-18，管理员）
		if d.Groups != nil {
			gp := d.Groups
			legacy.GET("/groups", requireTenant, gp.List)
			legacy.POST("/groups", requireTenant, gp.Create)
			legacy.PATCH("/groups/:id", requireTenant, gp.Update)
			legacy.DELETE("/groups/:id", requireTenant, gp.Delete)
			legacy.GET("/groups/:id/members", requireTenant, gp.ListMembers)
			legacy.POST("/groups/:id/members", requireTenant, gp.AddMember)
			legacy.DELETE("/groups/:id/members/:user", requireTenant, gp.RemoveMember)
		}

		// M13：OIDC 配置（FR-19，后台管理员）
		if d.OIDC != nil {
			legacy.GET("/oidc-settings", requireSys, d.OIDC.GetOidcSettings)
			legacy.PATCH("/oidc-settings", requireSys, d.OIDC.PatchOidcSettings)
			legacy.POST("/oidc-settings/test", requireSys, d.OIDC.TestOidcSettings)
		}

		// 模型服务配置（FR-12，平台管理员）
		mc := d.ModelCfg
		legacy.GET("/model-services", requireTenant, mc.ListServices)
		legacy.POST("/model-services", requireTenant, mc.CreateService)
		legacy.PATCH("/model-services/:id", requireTenant, mc.UpdateService)
		legacy.DELETE("/model-services/:id", requireTenant, mc.DeleteService)
		legacy.POST("/model-services/:id/test", requireTenant, mc.TestConnection)
		legacy.GET("/model-entries", requireTenant, mc.ListEntries)
		legacy.POST("/model-entries", requireTenant, mc.CreateEntry)
		legacy.PATCH("/model-entries/:id", requireTenant, mc.UpdateEntry)
		legacy.DELETE("/model-entries/:id", requireTenant, mc.DeleteEntry)

		// 系统设置与审计/反馈查询（FR-13 / FR-14 / FR-15，API设计.md §3.4）
		if d.AdminSettings != nil {
			as := d.AdminSettings
			legacy.GET("/settings", requireSys, as.Get)
			legacy.PATCH("/settings", requireSys, as.Update)
			legacy.GET("/audit-logs", requireSys, as.ListAuditLogs)
			legacy.GET("/feedbacks", requireTenant, as.ListFeedbacks)
			// G5 反馈统计：总量/近 7/30 天 + 原因分布 + 按库 Top-10
			legacy.GET("/feedbacks/stats", requireTenant, as.FeedbackStats)
		}

		// 后台分壳（P1/P3）：/admin/system 读接口允许后台管理员与运维员工（只读）；
		// 写接口仍仅后台管理员（sysadmin）。平台管理员一律不可见。
		systemRead := admin.Group("/system", middleware.RequireBackofficeRead(), middleware.RequirePasswordChanged())
		systemWrite := admin.Group("/system", middleware.RequireSysAdmin(), middleware.RequirePasswordChanged())
		if d.AdminSettings != nil {
			systemRead.GET("/settings", d.AdminSettings.Get)
			systemWrite.PATCH("/settings", d.AdminSettings.Update)
			systemRead.GET("/audit-logs", d.AdminSettings.ListAuditLogs)
		}
		if d.OIDC != nil {
			systemRead.GET("/oidc-settings", d.OIDC.GetOidcSettings)
			systemWrite.PATCH("/oidc-settings", d.OIDC.PatchOidcSettings)
			systemWrite.POST("/oidc-settings/test", d.OIDC.TestOidcSettings)
		}
		// P1：运维概览、功能开关、邮件健康、反馈聚合（后台管理员只读统计，不看正文）
		if d.Ops != nil {
			systemRead.GET("/ops/overview", d.Ops.Overview)
		}
		if d.FeatureFlags != nil {
			systemRead.GET("/feature-flags", d.FeatureFlags.List)
			systemWrite.PATCH("/feature-flags", d.FeatureFlags.Patch)
		}
		if d.Invite != nil {
			systemRead.GET("/email-health", d.Invite.EmailHealth)
		}
		if d.AdminSettings != nil {
			systemRead.GET("/feedback-stats", d.AdminSettings.SystemFeedbackStats)
		}

		platform := admin.Group("/platform", middleware.RequireTenantAdmin(), middleware.RequirePasswordChanged())
		// P1：平台首页（业务计数 + 引导清单 + 最近反馈）
		if d.PlatformOverview != nil {
			platform.GET("/overview", d.PlatformOverview.Get)
		}
		platform.GET("/users", au.List)
		platform.POST("/users", au.Create)
		platform.PATCH("/users/:id", au.Patch)
		platform.POST("/users/:id/reset-password", au.ResetPassword)
		if d.Invite != nil {
			// 邀请创建限流 10 req/min（防批量刷邀请/邮件）
			platform.POST("/invitations", middleware.NewRateLimiter(10, time.Minute).Handler(middleware.UserKey), d.Invite.CreateInvitations)
			platform.GET("/invitations", d.Invite.ListInvitations)
			platform.POST("/invitations/:id/resend", d.Invite.ResendInvitation)
			platform.DELETE("/invitations/:id", d.Invite.RevokeInvitation)
			platform.GET("/email-settings", d.Invite.GetEmailSettings)
			platform.PATCH("/email-settings", d.Invite.UpdateEmailSettings)
			platform.POST("/email-settings/test", d.Invite.TestEmail)
		}
		if d.AdminSettings != nil {
			platform.GET("/settings", d.AdminSettings.GetPlatformSettings)
			platform.PATCH("/settings", d.AdminSettings.UpdatePlatformSettings)
			platform.GET("/audit-logs", d.AdminSettings.ListPlatformAuditLogs)
		}
		if d.Groups != nil {
			platform.GET("/groups", d.Groups.List)
			platform.POST("/groups", d.Groups.Create)
			platform.PATCH("/groups/:id", d.Groups.Update)
			platform.DELETE("/groups/:id", d.Groups.Delete)
			platform.GET("/groups/:id/members", d.Groups.ListMembers)
			platform.POST("/groups/:id/members", d.Groups.AddMember)
			platform.DELETE("/groups/:id/members/:user", d.Groups.RemoveMember)
		}
		platform.GET("/model-services", mc.ListServices)
		platform.POST("/model-services", mc.CreateService)
		platform.PATCH("/model-services/:id", mc.UpdateService)
		platform.DELETE("/model-services/:id", mc.DeleteService)
		platform.POST("/model-services/:id/test", mc.TestConnection)
		platform.GET("/model-entries", mc.ListEntries)
		platform.POST("/model-entries", mc.CreateEntry)
		platform.PATCH("/model-entries/:id", mc.UpdateEntry)
		platform.DELETE("/model-entries/:id", mc.DeleteEntry)
		if d.AdminSettings != nil {
			platform.GET("/feedbacks", d.AdminSettings.ListFeedbacks)
			platform.GET("/feedbacks/stats", d.AdminSettings.FeedbackStats)
		}
	}
}

// registerMCP M17：Streamable HTTP MCP 端点（团队共享部署，免安装 stdio exe）。
// 工具层（internal/mcpserver）回环调用本进程 /api/v1，权限 = 调用者 token 所属用户。
// 与其余端点一样挂在 /api/v1 下：反代只需放行 /api/，无需为 MCP 单独配置 location。
// v1 组本身不挂组级中间件（鉴权在各子组），故本端点只经 MCPAuth——
// 若日后给 v1 组加全局中间件，注意会一并作用于 MCP。
func registerMCP(v1 *gin.RouterGroup, d Deps) {
	// v1.Any 覆盖 POST/GET/DELETE——GET/DELETE 由 SDK 的 stateless 模式回 405。
	if d.Tokens != nil {
		v1.Any("/mcp", featureGate(d, service.FeatureMCP),
			middleware.MCPAuth(apiTokenLookup(d.Tokens)),
			gin.WrapH(mcpserver.NewHTTPHandler(d.Cfg.MCPSelfURL, d.Cfg.MCPDisableLocalhostProtection)))
	}
}
