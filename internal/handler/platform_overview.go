package handler

import (
	"github.com/gin-gonic/gin"

	"woodpecker/internal/httpx"
	"woodpecker/internal/service"
)

// PlatformOverviewHandler 平台首页（P1，平台管理员）。
type PlatformOverviewHandler struct {
	svc *service.PlatformOverviewService
}

func NewPlatformOverviewHandler(svc *service.PlatformOverviewService) *PlatformOverviewHandler {
	return &PlatformOverviewHandler{svc: svc}
}

// Get GET /api/v1/admin/platform/overview
//
//	@Summary	平台首页概览
//	@Description	用户/知识库/文档/会话/反馈计数 + 新手引导检查清单 + 最近 5 条反馈（仅平台管理员）。
//	@Tags		admin
//	@Produce	json
//	@Success	200	{object}	service.PlatformOverview
//	@Failure	403	{object}	httpx.ErrorBody	"非平台管理员"
//	@Router		/api/v1/admin/platform/overview [get]
//	@Security	BearerAuth
func (h *PlatformOverviewHandler) Get(c *gin.Context) {
	v, err := h.svc.Get(c.Request.Context())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, v)
}
