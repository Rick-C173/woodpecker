package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"woodpecker/internal/httpx"
	"woodpecker/internal/middleware"
	"woodpecker/internal/service"
)

// NotificationHandler 站内通知（P3，登录用户）。
type NotificationHandler struct {
	svc *service.NotificationService
}

func NewNotificationHandler(svc *service.NotificationService) *NotificationHandler {
	return &NotificationHandler{svc: svc}
}

// List GET /api/v1/notifications
//
//	@Summary	我的通知列表
//	@Description	按用户隔离，新→旧；返回未读数。unread=1 仅返回未读。
//	@Tags		notifications
//	@Produce	json
//	@Param		limit	query	int		false	"条数，默认 20，最大 100"
//	@Param		unread	query	int		false	"1=仅未读"
//	@Success	200	{object}	service.NotificationList
//	@Failure	401	{object}	httpx.ErrorBody	"未登录 / token 失效"
//	@Router		/api/v1/notifications [get]
//	@Security	BearerAuth
func (h *NotificationHandler) List(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	unread := c.Query("unread") == "1" || c.Query("unread") == "true"
	list, err := h.svc.List(c.Request.Context(), middleware.UserID(c), limit, unread)
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, list)
}

// Read POST /api/v1/notifications/{id}/read
//
//	@Summary	标记单条通知已读
//	@Tags		notifications
//	@Produce	json
//	@Param		id	path	int	true	"通知 ID"
//	@Success	200	{object}	object{message=string}
//	@Failure	422	{object}	httpx.ErrorBody	"通知 ID 非法"
//	@Router		/api/v1/notifications/{id}/read [post]
//	@Security	BearerAuth
func (h *NotificationHandler) Read(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := h.svc.MarkRead(c.Request.Context(), middleware.UserID(c), id); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"message": "已读"})
}

// ReadAll POST /api/v1/notifications/read-all
//
//	@Summary	全部通知标记已读
//	@Tags		notifications
//	@Produce	json
//	@Success	200	{object}	object{message=string}
//	@Router		/api/v1/notifications/read-all [post]
//	@Security	BearerAuth
func (h *NotificationHandler) ReadAll(c *gin.Context) {
	if err := h.svc.MarkAllRead(c.Request.Context(), middleware.UserID(c)); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"message": "全部已读"})
}
