package handler

// 个人资料端点（昵称 / 手机号 / 邮箱改绑 / 头像）。
// 登录名不可修改：本文件不存在任何更新 username 的路径。
// 输入错误一律返回非 401 业务码（AUTH_011~013 / VALIDATION_FAILED）——
// 前端对非公开接口的 401 全局登出，资料页填错不应踢人下线。

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"woodpecker/internal/httpx"
	"woodpecker/internal/middleware"
	"woodpecker/internal/service"
)

// ProfileHandler 个人资料端点。
type ProfileHandler struct {
	svc *service.ProfileService
}

func NewProfileHandler(svc *service.ProfileService) *ProfileHandler {
	return &ProfileHandler{svc: svc}
}

// Me GET /api/v1/auth/me：当前用户资料。
//
//	@Summary	当前用户资料
//	@Description	昵称 / 邮箱（含改绑进行中的待验证邮箱）/ 手机号 / 头像标记等。
//	@Description
//	@Description	权限：登录（首登未改密期间亦可访问）。
//	@Tags		auth
//	@Produce	json
//	@Security	BearerAuth
//	@Success	200	{object}	service.ProfileItem
//	@Failure	401	{object}	httpx.ErrorBody
//	@Router		/api/v1/auth/me [get]
func (h *ProfileHandler) Me(c *gin.Context) {
	item, err := h.svc.Get(c.Request.Context(), middleware.UserID(c))
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, item)
}

type updateDisplayNameReq struct {
	DisplayName string `json:"display_name"`
}

// UpdateMe PATCH /api/v1/auth/me：修改昵称（留空清除）。
//
//	@Summary	修改昵称
//	@Description	1~32 个字符，允许重名；传空串清除（回退显示登录名）。登录名不可修改。
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		body	body	updateDisplayNameReq	true	"昵称"
//	@Success	200	{object}	service.ProfileItem
//	@Failure	422	{object}	httpx.ErrorBody	"VALIDATION_FAILED 超长或含换行"
//	@Router		/api/v1/auth/me [patch]
func (h *ProfileHandler) UpdateMe(c *gin.Context) {
	var req updateDisplayNameReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "请求体非法")
		return
	}
	item, err := h.svc.UpdateDisplayName(c.Request.Context(), middleware.UserID(c), req.DisplayName, c.ClientIP())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, item)
}

type setPhoneReq struct {
	Phone    string `json:"phone"    binding:"required"`
	Password string `json:"password" binding:"required"`
}

// SetPhone PUT /api/v1/auth/me/phone：设置/更换手机号（需当前密码）。
//
//	@Summary	设置手机号
//	@Description	中国大陆 11 位手机号（可带 +86 前缀、空格或横线分隔），全局唯一；手机号可作为登录身份。
//	@Description	本地密码账号必须携带当前密码（AUTH_013）；SSO 账号免密确认。
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		body	body	setPhoneReq	true	"手机号 + 当前密码"
//	@Success	200	{object}	service.ProfileItem
//	@Failure	409	{object}	httpx.ErrorBody	"USER_004 手机号已被占用"
//	@Failure	422	{object}	httpx.ErrorBody	"AUTH_013 当前密码错误 / VALIDATION_FAILED 格式非法或与现有登录名相同"
//	@Router		/api/v1/auth/me/phone [put]
func (h *ProfileHandler) SetPhone(c *gin.Context) {
	var req setPhoneReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "请填写手机号与当前密码")
		return
	}
	item, err := h.svc.SetPhone(c.Request.Context(), middleware.UserID(c), req.Phone, req.Password, c.ClientIP())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, item)
}

// ClearPhone DELETE /api/v1/auth/me/phone：清除手机号。
//
//	@Summary	清除手机号
//	@Description	清除后手机号不再作为登录身份。
//	@Tags		auth
//	@Produce	json
//	@Security	BearerAuth
//	@Success	200	{object}	service.ProfileItem
//	@Router		/api/v1/auth/me/phone [delete]
func (h *ProfileHandler) ClearPhone(c *gin.Context) {
	item, err := h.svc.ClearPhone(c.Request.Context(), middleware.UserID(c), c.ClientIP())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, item)
}

type requestEmailChangeReq struct {
	Email string `json:"email" binding:"required"`
}

// RequestEmailChange POST /api/v1/auth/email/change-requests：向新邮箱发送验证码。
//
//	@Summary	发起邮箱改绑（发送验证码）
//	@Description	向新邮箱发送 6 位验证码（10 分钟有效、60 秒冷却、最多试 5 次）。验证通过前旧邮箱照常可用。
//	@Description	SSO 账号由身份提供商管理邮箱，返回 422；邮件服务未配置返回 422 EMAIL_001。
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		body	body	requestEmailChangeReq	true	"新邮箱"
//	@Success	200	{object}	service.ProfileItem
//	@Failure	409	{object}	httpx.ErrorBody	"USER_005 邮箱已被占用"
//	@Failure	422	{object}	httpx.ErrorBody	"VALIDATION_FAILED / EMAIL_001"
//	@Failure	429	{object}	httpx.ErrorBody	"RATE_LIMITED 发送冷却中"
//	@Router		/api/v1/auth/email/change-requests [post]
func (h *ProfileHandler) RequestEmailChange(c *gin.Context) {
	var req requestEmailChangeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "请填写新邮箱")
		return
	}
	item, err := h.svc.RequestEmailChange(c.Request.Context(), middleware.UserID(c), req.Email, c.ClientIP())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, item)
}

type confirmEmailChangeReq struct {
	Code string `json:"code" binding:"required"`
}

// ConfirmEmailChange POST /api/v1/auth/email/confirm：校验验证码并生效。
//
//	@Summary	确认邮箱改绑
//	@Description	验证码正确即把待验证邮箱设为生效邮箱。错误 5 次后需重新获取（AUTH_011）。
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		body	body	confirmEmailChangeReq	true	"验证码"
//	@Success	200	{object}	service.ProfileItem
//	@Failure	409	{object}	httpx.ErrorBody	"USER_005 邮箱已被并发占用"
//	@Failure	410	{object}	httpx.ErrorBody	"AUTH_012 验证码已过期或未申请"
//	@Failure	422	{object}	httpx.ErrorBody	"AUTH_011 验证码错误"
//	@Router		/api/v1/auth/email/confirm [post]
func (h *ProfileHandler) ConfirmEmailChange(c *gin.Context) {
	var req confirmEmailChangeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "请填写验证码")
		return
	}
	item, err := h.svc.ConfirmEmailChange(c.Request.Context(), middleware.UserID(c), req.Code, c.ClientIP())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, item)
}

// CancelEmailChange DELETE /api/v1/auth/email/change-requests：放弃改绑。
//
//	@Summary	放弃邮箱改绑
//	@Tags		auth
//	@Produce	json
//	@Security	BearerAuth
//	@Success	200	{object}	object{cancelled=bool}
//	@Router		/api/v1/auth/email/change-requests [delete]
func (h *ProfileHandler) CancelEmailChange(c *gin.Context) {
	if err := h.svc.CancelEmailChange(c.Request.Context(), middleware.UserID(c), c.ClientIP()); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"cancelled": true})
}

// UploadAvatar PUT /api/v1/auth/me/avatar：上传头像（JPEG/PNG/GIF/WebP，≤2MB）。
//
//	@Summary	上传头像
//	@Description	multipart 字段 file；服务端居中裁剪并缩放为 256×256 PNG 入库。仅登录用户可读。
//	@Tags		auth
//	@Accept		multipart/form-data
//	@Produce	json
//	@Security	BearerAuth
//	@Param		file	formData	file	true	"头像图片"
//	@Success	200	{object}	service.ProfileItem
//	@Failure	413	{object}	httpx.ErrorBody	"图片超过 2MB"
//	@Failure	422	{object}	httpx.ErrorBody	"VALIDATION_FAILED 非图片或尺寸超限"
//	@Router		/api/v1/auth/me/avatar [put]
func (h *ProfileHandler) UploadAvatar(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.AvatarBodyLimit)
	fh, err := c.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			httpx.FailWith(c, http.StatusRequestEntityTooLarge, httpx.CodeDocRepoTooLarge, "头像图片超过 2MB")
			return
		}
		httpx.Fail(c, httpx.CodeValidation, "需要 multipart/form-data 与 file 字段")
		return
	}
	f, err := fh.Open()
	if err != nil {
		httpx.Fail(c, httpx.CodeValidation, "读取头像失败")
		return
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, service.AvatarMaxBytes+1))
	if err != nil {
		httpx.Fail(c, httpx.CodeValidation, "读取头像失败")
		return
	}
	if len(raw) > service.AvatarMaxBytes {
		httpx.FailWith(c, http.StatusRequestEntityTooLarge, httpx.CodeDocRepoTooLarge, "头像不能超过 2MB")
		return
	}
	item, err := h.svc.UploadAvatar(c.Request.Context(), middleware.UserID(c), raw, c.ClientIP())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, item)
}

// RemoveAvatar DELETE /api/v1/auth/me/avatar：恢复默认（首字母）头像。
//
//	@Summary	移除头像
//	@Tags		auth
//	@Produce	json
//	@Security	BearerAuth
//	@Success	200	{object}	service.ProfileItem
//	@Router		/api/v1/auth/me/avatar [delete]
func (h *ProfileHandler) RemoveAvatar(c *gin.Context) {
	item, err := h.svc.RemoveAvatar(c.Request.Context(), middleware.UserID(c), c.ClientIP())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, item)
}

// GetAvatar GET /api/v1/users/{id}/avatar：取用户头像 PNG。
//
//	@Summary	获取用户头像
//	@Description	返回 256×256 PNG；未上传返回 404（前端回退首字母头像）。
//	@Description	带 ETag 与 Cache-Control: private，浏览器重复加载走 304。
//	@Tags		users
//	@Produce	png
//	@Security	BearerAuth
//	@Param		id	path	integer	true	"用户 ID"
//	@Success	200	{string}	string	"image/png"
//	@Failure	404	{object}	httpx.ErrorBody	"未上传头像"
//	@Router		/api/v1/users/{id}/avatar [get]
func (h *ProfileHandler) GetAvatar(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.FailWith(c, http.StatusNotFound, httpx.CodeNotFound, "未上传头像")
		return
	}
	data, updatedAt, err := h.svc.GetAvatar(c.Request.Context(), id)
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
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
