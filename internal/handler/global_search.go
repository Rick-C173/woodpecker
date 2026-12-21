package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"woodpecker/internal/httpx"
	"woodpecker/internal/middleware"
	"woodpecker/internal/service"
)

// GlobalSearchHandler 全局搜索（P2，登录用户）：知识库名称、文档名称、我的会话标题。
type GlobalSearchHandler struct {
	svc *service.GlobalSearchService
}

func NewGlobalSearchHandler(svc *service.GlobalSearchService) *GlobalSearchHandler {
	return &GlobalSearchHandler{svc: svc}
}

// Get GET /api/v1/search
//
//	@Summary	全局搜索（名称/标题）
//	@Description	按权限过滤：知识库=直接成员 ∪ 组授权 ∪ 全员可见库（管理员全部）；文档=可见库内名称匹配；
//	@Description	会话=本人的标题匹配。一期仅名称/标题包含匹配，每类最多 limit 条。
//	@Tags		search
//	@Produce	json
//	@Param		q		query	string	true	"关键词"
//	@Param		limit	query	int		false	"每类条数，默认 5，最大 20"
//	@Success	200	{object}	service.GlobalSearchResult
//	@Failure	401	{object}	httpx.ErrorBody	"未登录 / token 失效"
//	@Router		/api/v1/search [get]
//	@Security	BearerAuth
func (h *GlobalSearchHandler) Get(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "5"))
	isAdmin := middleware.IsManagementAdmin(c)
	res, err := h.svc.Search(c.Request.Context(), middleware.UserID(c), isAdmin, c.Query("q"), limit)
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, res)
}
