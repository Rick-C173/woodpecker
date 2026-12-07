package handler

import (
	"context"

	"github.com/gin-gonic/gin"

	"woodpecker/internal/httpx"
	"woodpecker/internal/middleware"
	"woodpecker/internal/service"
)

// FeatureFlagHandler 功能开关（P1，后台管理员）。
type FeatureFlagHandler struct {
	svc *service.FeatureFlagService
}

func NewFeatureFlagHandler(svc *service.FeatureFlagService) *FeatureFlagHandler {
	return &FeatureFlagHandler{svc: svc}
}

// Enabled 功能开关判定（路由级门槛使用；nil handler 一律放行）。
func (h *FeatureFlagHandler) Enabled(ctx context.Context, key string) bool {
	if h == nil || h.svc == nil {
		return true
	}
	return h.svc.Enabled(ctx, key)
}

// Effective GET /api/v1/features
//
//	@Summary	当前登录用户可用的功能开关
//	@Description	返回全部已知开关的有效布尔值（DB 覆盖 + 内置默认），用于前端隐藏入口；写操作仍由后端独立强制校验。
//	@Tags		feature-flags
//	@Produce	json
//	@Success	200	{object}	object{flags=map[string]bool}
//	@Failure	401	{object}	httpx.ErrorBody	"未登录 / token 失效"
//	@Router		/api/v1/features [get]
//	@Security	BearerAuth
func (h *FeatureFlagHandler) Effective(c *gin.Context) {
	httpx.OK(c, gin.H{"flags": h.svc.EnabledMap(c.Request.Context())})
}

// PublicEffective GET /api/v1/auth/features
//
//	@Summary	公开功能开关（登录/注册页）
//	@Description	目前仅返回 self_register，用于登录页与注册页；不暴露其他内部能力配置。
//	@Tags		feature-flags
//	@Produce	json
//	@Success	200	{object}	object{self_register=bool}
//	@Router		/api/v1/auth/features [get]
func (h *FeatureFlagHandler) PublicEffective(c *gin.Context) {
	flags := h.svc.EnabledMap(c.Request.Context())
	httpx.OK(c, gin.H{"self_register": flags[service.FeatureSelfRegister]})
}

// List GET /api/v1/admin/system/feature-flags
//
//	@Summary	功能开关列表
//	@Description	平台级运行时开关（self_register/file_preview/model_selection/auto_sync/mcp/global_search/feedback）。
//	@Description	后台管理员专属；开关状态以数据库为准，缺省回退内置默认。
//	@Tags		admin
//	@Produce	json
//	@Success	200	{object}	object{items=[]service.FeatureFlagItem}
//	@Failure	403	{object}	httpx.ErrorBody	"非后台管理员"
//	@Router		/api/v1/admin/system/feature-flags [get]
//	@Security	BearerAuth
func (h *FeatureFlagHandler) List(c *gin.Context) {
	items, err := h.svc.List(c.Request.Context())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"items": items})
}

// featureFlagsPatchRequest 批量更新请求（key → enabled）。
type featureFlagsPatchRequest struct {
	Flags map[string]bool `json:"flags" binding:"required"`
}

// Patch PATCH /api/v1/admin/system/feature-flags
//
//	@Summary	更新功能开关（记审计）
//	@Description	批量更新；仅允许已知 key，逐项记审计 feature_flag.update。
//	@Tags		admin
//	@Accept		json
//	@Produce	json
//	@Param		body	body	featureFlagsPatchRequest	true	"开关集合"
//	@Success	200	{object}	object{message=string}
//	@Failure	422	{object}	httpx.ErrorBody	"未知开关或空集合"
//	@Router		/api/v1/admin/system/feature-flags [patch]
//	@Security	BearerAuth
func (h *FeatureFlagHandler) Patch(c *gin.Context) {
	var req featureFlagsPatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "flags 不能为空")
		return
	}
	if err := h.svc.Update(c.Request.Context(), middleware.UserID(c), req.Flags, c.ClientIP()); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"message": "功能开关已更新"})
}
