package handler

// 首次启动引导端点（公开但受一次性 token 保护）：
//   GET  /api/v1/setup/status    是否需要引导（不泄露账号/token）
//   POST /api/v1/setup/bootstrap 同时创建后台管理员与平台管理员
//
// 仅在 BOOTSTRAP_MODE=web 且系统零用户（空库）时可用；创建成功后入口自动失效。

import (
	"github.com/gin-gonic/gin"

	"woodpecker/internal/httpx"
	"woodpecker/internal/service"
)

type SetupHandler struct {
	svc *service.BootstrapService
}

func NewSetupHandler(svc *service.BootstrapService) *SetupHandler {
	return &SetupHandler{svc: svc}
}

// Status GET /api/v1/setup/status
//
//	@Summary	首次引导状态
//	@Description	返回部署的引导模式与是否仍需初始化；不返回 token 或账号信息。
//	@Tags		setup
//	@Produce	json
//	@Success	200	{object}	service.BootstrapStatus
//	@Router		/api/v1/setup/status [get]
func (h *SetupHandler) Status(c *gin.Context) {
	status, err := h.svc.Status(c.Request.Context())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, status)
}

type bootstrapAccountReq struct {
	Username string `json:"username" binding:"required"`
	Email    string `json:"email"`
	Password string `json:"password" binding:"required"`
}

type bootstrapReq struct {
	Token       string              `json:"token" binding:"required"`
	Sysadmin    bootstrapAccountReq `json:"sysadmin" binding:"required"`
	TenantAdmin bootstrapAccountReq `json:"tenant_admin" binding:"required"`
}

// Bootstrap POST /api/v1/setup/bootstrap
//
//	@Summary	创建后台管理员与平台管理员（一次性）
//	@Description	仅 BOOTSTRAP_MODE=web 且系统零用户（空库）时可用；必须携带一次性 token。
//	@Description	两个账号在同一事务内创建，任一步失败全部回滚；成功后入口关闭。
//	@Tags		setup
//	@Accept		json
//	@Produce	json
//	@Param		body	body		bootstrapReq	true	"引导 token 与两个管理员账号"
//	@Success	201		{object}	object{message=string}
//	@Failure	403		{object}	httpx.ErrorBody	"未启用引导 / token 无效 / 系统已初始化"
//	@Failure	409		{object}	httpx.ErrorBody	"并发初始化冲突导致用户名或邮箱已被占用"
//	@Failure	422		{object}	httpx.ErrorBody	"账号密码或邮箱格式非法 / 两账号登录名或邮箱重复"
//	@Router		/api/v1/setup/bootstrap [post]
func (h *SetupHandler) Bootstrap(c *gin.Context) {
	var req bootstrapReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "token、管理员账号与密码不能为空")
		return
	}
	err := h.svc.BootstrapWeb(c.Request.Context(), req.Token,
		service.BootstrapAccount{Username: req.Sysadmin.Username, Email: req.Sysadmin.Email, Password: req.Sysadmin.Password},
		service.BootstrapAccount{Username: req.TenantAdmin.Username, Email: req.TenantAdmin.Email, Password: req.TenantAdmin.Password},
		c.ClientIP(),
	)
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.Created(c, gin.H{"message": "初始化完成，请登录"})
}
