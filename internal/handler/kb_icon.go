package handler

// 知识库自定义图标端点（方案 C：上传图片）。
// 读取：库成员（含全员可见 org 访客，由 KBAccess 拦截）；写入/删除：暂仅管理员。

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"woodpecker/internal/httpx"
	"woodpecker/internal/middleware"
	"woodpecker/internal/service"
)

// KBIconHandler 知识库图标端点。
type KBIconHandler struct {
	svc *service.KBIconService
}

func NewKBIconHandler(svc *service.KBIconService) *KBIconHandler {
	return &KBIconHandler{svc: svc}
}

// Get GET /api/v1/kbs/{kb}/icon：取知识库图标 PNG。
//
//	@Summary	获取知识库图标
//	@Description	返回 256×256 PNG；未设置返回 404（前端回退名称首字母）。
//	@Description	带 ETag 与 Cache-Control: private，浏览器重复加载走 304。
//	@Description
//	@Description	权限：库成员（含全员可见库的登录访客；非成员按 KBAccess 规则 404）。
//	@Tags		kbs
//	@Produce	png
//	@Param		kb	path	integer	true	"知识库 ID"
//	@Success	200	{string}	string	"image/png"
//	@Failure	404	{object}	httpx.ErrorBody	"知识库不存在或未设置图标"
//	@Router		/api/v1/kbs/{kb}/icon [get]
//	@Security	BearerAuth
func (h *KBIconHandler) Get(c *gin.Context) {
	icon, err := h.svc.Get(c.Request.Context(), middleware.KBID(c))
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	if len(icon.Data) == 0 {
		httpx.FailWith(c, http.StatusNotFound, httpx.CodeNotFound, "未上传图标")
		return
	}
	data, updatedAt := icon.Data, icon.UpdatedAt
	sum := sha256.Sum256(data)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`
	c.Header("ETag", etag)
	c.Header("Last-Modified", updatedAt.UTC().Format(http.TimeFormat))
	c.Header("Cache-Control", "private, max-age=86400")
	c.Header("X-Content-Type-Options", "nosniff")
	if match := c.GetHeader("If-None-Match"); match != "" && match == etag {
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, "image/png", data)
}

// Upload PUT /api/v1/kbs/{kb}/icon：上传知识库图标（管理员或库内管理者）。
//
//	@Summary	上传知识库图标（管理员/库管理者）
//	@Description	multipart 字段 file；服务端居中裁剪并缩放为 256×256 PNG 入库。原图 ≤1MB，支持 PNG/JPEG/GIF/WebP。
//	@Description
//	@Description	权限：管理员或库内管理者（owner）。
//	@Tags		kbs
//	@Accept		multipart/form-data
//	@Produce	json
//	@Param		kb		path	integer	true	"知识库 ID"
//	@Param		file	formData	file	true	"图标图片"
//	@Success	200		{object}	object{has_icon=bool}
//	@Failure	404		{object}	httpx.ErrorBody	"知识库不存在"
//	@Failure	413		{object}	httpx.ErrorBody	"图片超过 1MB"
//	@Failure	422		{object}	httpx.ErrorBody	"VALIDATION_FAILED 非图片或尺寸超限"
//	@Router		/api/v1/kbs/{kb}/icon [put]
//	@Security	BearerAuth
func (h *KBIconHandler) Upload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.KBIconBodyLimit)
	fh, err := c.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			httpx.FailWith(c, http.StatusRequestEntityTooLarge, httpx.CodeDocRepoTooLarge, "图标图片超过 1MB")
			return
		}
		httpx.Fail(c, httpx.CodeValidation, "需要 multipart/form-data 与 file 字段")
		return
	}
	f, err := fh.Open()
	if err != nil {
		httpx.Fail(c, httpx.CodeValidation, "读取图标失败")
		return
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, service.KBIconMaxBytes+1))
	if err != nil {
		httpx.Fail(c, httpx.CodeValidation, "读取图标失败")
		return
	}
	if len(raw) > service.KBIconMaxBytes {
		httpx.FailWith(c, http.StatusRequestEntityTooLarge, httpx.CodeDocRepoTooLarge, "图标不能超过 1MB")
		return
	}
	if err := h.svc.Upload(c.Request.Context(), middleware.UserID(c), middleware.KBID(c), raw, c.ClientIP()); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"has_icon": true})
}

// SetBuiltin PUT /api/v1/kbs/{kb}/icon/builtin：设置内置图标（管理员或库内管理者）。
//
//	@Summary	设置内置图标（管理员/库管理者）
//	@Description	从内置图标库选择（key 白名单）并指定颜色（#RRGGBB）；服务端只存 key/color，由前端渲染。
//	@Description
//	@Description	权限：管理员或库内管理者（owner）。
//	@Tags		kbs
//	@Accept		json
//	@Produce	json
//	@Param		kb		path	integer						true	"知识库 ID"
//	@Param		body	body	object{key=string,color=string}	true	"内置图标 key 与颜色"
//	@Success	200		{object}	object{icon=service.KBIconInfo}
//	@Failure	404		{object}	httpx.ErrorBody	"知识库不存在"
//	@Failure	422		{object}	httpx.ErrorBody	"key 或颜色非法"
//	@Router		/api/v1/kbs/{kb}/icon/builtin [put]
//	@Security	BearerAuth
func (h *KBIconHandler) SetBuiltin(c *gin.Context) {
	var req struct {
		Key   string `json:"key" binding:"required"`
		Color string `json:"color" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "key 与 color 不能为空")
		return
	}
	if err := h.svc.SetBuiltin(c.Request.Context(), middleware.UserID(c), middleware.KBID(c), req.Key, req.Color, c.ClientIP()); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"icon": service.KBIconInfo{Kind: "builtin", Key: req.Key, Color: req.Color}})
}

// Remove DELETE /api/v1/kbs/{kb}/icon：移除知识库图标（管理员或库内管理者）。
//
//	@Summary	移除知识库图标（管理员/库管理者）
//	@Description	移除后前端回退名称首字母；未设置时删除为幂等成功。
//	@Description
//	@Description	权限：管理员或库内管理者（owner）。
//	@Tags		kbs
//	@Produce	json
//	@Param		kb	path	integer	true	"知识库 ID"
//	@Success	200	{object}	object{has_icon=bool}
//	@Failure	404	{object}	httpx.ErrorBody	"知识库不存在"
//	@Router		/api/v1/kbs/{kb}/icon [delete]
//	@Security	BearerAuth
func (h *KBIconHandler) Remove(c *gin.Context) {
	if err := h.svc.Remove(c.Request.Context(), middleware.UserID(c), middleware.KBID(c), c.ClientIP()); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"has_icon": false})
}
