package service_test

// 个人资料服务测试：昵称 / 手机号 / 邮箱改绑验证码 / 头像处理。
// 存储用 testutil.FakeUserRepo + FakeAvatarRepo，邮件用可断言的假发送器。
// （testutil 依赖 service 组装 TestEnv，故本文件为外部测试包，避免 import 环。）

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/httpx"
	"woodpecker/internal/model"
	"woodpecker/internal/service"
	"woodpecker/internal/testutil"
)

// profileEnv 个人资料测试环境（复用 TestEnv 的用户/审计替身与 invite_test 的邮件替身）。
type profileEnv struct {
	svc    *service.ProfileService
	env    *testutil.TestEnv
	avatar *testutil.FakeAvatarRepo
	mail   *fakeMailSender
}

func newProfileEnv(t *testing.T) *profileEnv {
	t.Helper()
	env := testutil.NewTestEnv(t, nil)
	avatars := testutil.NewFakeAvatars()
	mailer := &fakeMailSender{}
	svc := service.NewProfileService(env.Users, avatars, mailer, env.AuditSvc)
	return &profileEnv{svc: svc, env: env, avatar: avatars, mail: mailer}
}

func (e *profileEnv) seed(t *testing.T, name string) int64 {
	t.Helper()
	return e.env.SeedUser(t, name, "password8", false).ID
}

func errCode(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	var se *service.ServiceError
	require.ErrorAs(t, err, &se)
	return se.Code
}

func statusOf(t *testing.T, err error) int {
	t.Helper()
	return httpx.StatusOf(errCode(t, err))
}

// extractCode 从验证码邮件正文提取 6 位数字。
func extractCode(t *testing.T, body string) string {
	t.Helper()
	m := regexp.MustCompile(`验证码：(\d{6})`).FindStringSubmatch(body)
	require.NotNil(t, m, "邮件正文应包含验证码")
	return m[1]
}

// pngBytes 生成 w×h 的合法 PNG。
func pngBytes(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 128, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// jpegBytes 生成 w×h 的合法 JPEG。
func jpegBytes(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80})
	return buf.Bytes()
}

func TestUpdateDisplayName(t *testing.T) {
	env := newProfileEnv(t)
	uid := env.seed(t, "alice")

	// 设置（两端空白去除）
	item, err := env.svc.UpdateDisplayName(context.Background(), uid, "  张三 Zed  ", "ip")
	require.NoError(t, err)
	assert.Equal(t, "张三 Zed", item.DisplayName)

	// 超长（33 个字符）→ 422
	_, err = env.svc.UpdateDisplayName(context.Background(), uid, strings.Repeat("名", 33), "ip")
	assert.Equal(t, "VALIDATION_FAILED", errCode(t, err))
	assert.Equal(t, 422, statusOf(t, err))

	// 换行 → 422
	_, err = env.svc.UpdateDisplayName(context.Background(), uid, "张\n三", "ip")
	assert.Equal(t, "VALIDATION_FAILED", errCode(t, err))

	// 清除（留空）→ 回退显示登录名
	item, err = env.svc.UpdateDisplayName(context.Background(), uid, "   ", "ip")
	require.NoError(t, err)
	assert.Empty(t, item.DisplayName)
}

func TestSetPhone(t *testing.T) {
	env := newProfileEnv(t)
	uid := env.seed(t, "alice")
	other := env.seed(t, "bob")

	// 成功：+86 前缀与分隔符被规范化
	item, err := env.svc.SetPhone(context.Background(), uid, "+86 138-0013-8000", "password8", "ip")
	require.NoError(t, err)
	require.NotNil(t, item.Phone)
	assert.Equal(t, "13800138000", *item.Phone)

	// 手机号作为登录身份可达（fake 与真实现同语义的按手机号查询）
	found, err := env.env.Users.GetByPhone(context.Background(), "13800138000")
	require.NoError(t, err)
	assert.Equal(t, uid, found.ID)

	// 格式非法 → VALIDATION_FAILED
	_, err = env.svc.SetPhone(context.Background(), uid, "12345", "password8", "ip")
	assert.Equal(t, "VALIDATION_FAILED", errCode(t, err))

	// 当前密码错误 → 422 AUTH_013（不能是 401，否则前端全局登出）
	_, err = env.svc.SetPhone(context.Background(), uid, "13900139000", "wrong-pass", "ip")
	assert.Equal(t, "AUTH_013", errCode(t, err))
	assert.Equal(t, 422, statusOf(t, err))

	// 被他人占用 → 409 USER_004
	_, err = env.svc.SetPhone(context.Background(), other, "13800138000", "password8", "ip")
	assert.Equal(t, "USER_004", errCode(t, err))
	assert.Equal(t, 409, statusOf(t, err))

	// 与现有登录名相同 → VALIDATION_FAILED（否则那个人无法用登录名登录）
	_, err = env.svc.SetPhone(context.Background(), uid, "bob", "password8", "ip")
	assert.Equal(t, "VALIDATION_FAILED", errCode(t, err))

	// SSO 账号免密确认（无本地密码，身份由 IdP 保证）
	env.env.Users.MutateByID(uid, func(u *model.User) { u.AuthSource = model.AuthSourceOIDC })
	_, err = env.svc.SetPhone(context.Background(), uid, "13700137000", "", "ip")
	assert.NoError(t, err)
}

func TestClearPhone(t *testing.T) {
	env := newProfileEnv(t)
	uid := env.seed(t, "alice")
	_, err := env.svc.SetPhone(context.Background(), uid, "13800138000", "password8", "ip")
	require.NoError(t, err)
	item, err := env.svc.ClearPhone(context.Background(), uid, "ip")
	require.NoError(t, err)
	assert.Nil(t, item.Phone)
	// 清除后该手机号可被他人绑定
	other := env.seed(t, "bob")
	_, err = env.svc.SetPhone(context.Background(), other, "13800138000", "password8", "ip")
	assert.NoError(t, err)
}

func TestEmailChangeFlow(t *testing.T) {
	env := newProfileEnv(t)
	uid := env.seed(t, "alice")

	// SMTP 未配置 → 422 EMAIL_001
	env.mail.notConfigured = true
	_, err := env.svc.RequestEmailChange(context.Background(), uid, "new@corp.com", "ip")
	assert.Equal(t, "EMAIL_001", errCode(t, err))
	env.mail.notConfigured = false

	// 发送：邮件含 6 位验证码，响应返回待验证邮箱（大小写归一）
	item, err := env.svc.RequestEmailChange(context.Background(), uid, " New@Corp.com ", "ip")
	require.NoError(t, err)
	require.NotNil(t, item.PendingEmail)
	assert.Equal(t, "new@corp.com", *item.PendingEmail)
	require.NotEmpty(t, env.mail.sent)
	assert.Equal(t, "new@corp.com", env.mail.sent[0].to)
	code := extractCode(t, env.mail.sent[0].body)
	assert.Len(t, code, 6)

	// 冷却：60 秒内的第二次请求 → 429
	_, err = env.svc.RequestEmailChange(context.Background(), uid, "new2@corp.com", "ip")
	assert.Equal(t, "RATE_LIMITED", errCode(t, err))
	assert.Equal(t, 429, statusOf(t, err))

	// 验证码错误 5 次后锁定（第 6 次连正确码也被拒，需重新获取）
	for i := 0; i < 5; i++ {
		_, err = env.svc.ConfirmEmailChange(context.Background(), uid, "000000", "ip")
		assert.Equal(t, "AUTH_011", errCode(t, err))
	}
	_, err = env.svc.ConfirmEmailChange(context.Background(), uid, code, "ip")
	assert.Equal(t, "AUTH_011", errCode(t, err))

	// 时钟推进过冷却期 → 重新获取 → 正确验证码 → 邮箱生效、流程字段清空
	env.svc.SetClock(func() time.Time { return time.Now().Add(2 * time.Minute) })
	_, err = env.svc.RequestEmailChange(context.Background(), uid, "new@corp.com", "ip")
	require.NoError(t, err)
	code = extractCode(t, env.mail.sent[len(env.mail.sent)-1].body)
	item, err = env.svc.ConfirmEmailChange(context.Background(), uid, code, "ip")
	require.NoError(t, err)
	require.NotNil(t, item.Email)
	assert.Equal(t, "new@corp.com", *item.Email)
	assert.Nil(t, item.PendingEmail)

	// 改绑后可用新邮箱登录（fake 同步语义）
	found, err := env.env.Users.GetByEmail(context.Background(), "new@corp.com")
	require.NoError(t, err)
	assert.Equal(t, uid, found.ID)

	// 并发占用：确认时目标邮箱已被另一账号持有 → 409 USER_005
	other := env.seed(t, "bob")
	_, err = env.svc.RequestEmailChange(context.Background(), other, "taken@corp.com", "ip")
	require.NoError(t, err)
	code = extractCode(t, env.mail.sent[len(env.mail.sent)-1].body)
	// 模拟另一账号在冷却窗口内先绑定了该邮箱
	bob := env.seed(t, "carol")
	env.env.Users.MutateByID(bob, func(u *model.User) { u.Email = strPtr("taken@corp.com") })
	_, err = env.svc.ConfirmEmailChange(context.Background(), other, code, "ip")
	assert.Equal(t, "USER_005", errCode(t, err))
}

func TestEmailChangeGuards(t *testing.T) {
	env := newProfileEnv(t)
	uid := env.seed(t, "alice")
	other := env.seed(t, "bob")

	// 未申请直接确认 → 410
	_, err := env.svc.ConfirmEmailChange(context.Background(), uid, "123456", "ip")
	assert.Equal(t, "AUTH_012", errCode(t, err))
	assert.Equal(t, 410, statusOf(t, err))

	// 邮箱等于现有登录名 → VALIDATION_FAILED
	_, err = env.svc.RequestEmailChange(context.Background(), uid, "bob", "ip")
	assert.Equal(t, "VALIDATION_FAILED", errCode(t, err))

	// 与当前邮箱相同 → VALIDATION_FAILED
	env.env.Users.MutateByID(uid, func(u *model.User) { u.Email = strPtr("same@corp.com") })
	_, err = env.svc.RequestEmailChange(context.Background(), uid, "same@corp.com", "ip")
	assert.Equal(t, "VALIDATION_FAILED", errCode(t, err))

	// 被他人占用 → 409 USER_005（请求阶段预检）
	env.env.Users.MutateByID(other, func(u *model.User) { u.Email = strPtr("held@corp.com") })
	_, err = env.svc.RequestEmailChange(context.Background(), uid, "held@corp.com", "ip")
	assert.Equal(t, "USER_005", errCode(t, err))

	// SSO 账号 → 422 拒绝
	env.env.Users.MutateByID(uid, func(u *model.User) { u.AuthSource = model.AuthSourceOIDC })
	_, err = env.svc.RequestEmailChange(context.Background(), uid, "sso@corp.com", "ip")
	assert.Equal(t, "VALIDATION_FAILED", errCode(t, err))

	// 放弃改绑：待验证状态清空
	env.env.Users.MutateByID(uid, func(u *model.User) { u.AuthSource = model.AuthSourceLocal })
	_, err = env.svc.RequestEmailChange(context.Background(), uid, "cancel@corp.com", "ip")
	require.NoError(t, err)
	require.NoError(t, env.svc.CancelEmailChange(context.Background(), uid, "ip"))
	item, err := env.svc.Get(context.Background(), uid)
	require.NoError(t, err)
	assert.Nil(t, item.PendingEmail)
}

func TestEmailChangeSendFailureRestoresPreviousFlow(t *testing.T) {
	env := newProfileEnv(t)
	uid := env.seed(t, "alice")

	_, err := env.svc.RequestEmailChange(context.Background(), uid, "first@corp.com", "ip")
	require.NoError(t, err)
	before, err := env.env.Users.GetByID(context.Background(), uid)
	require.NoError(t, err)
	oldCode := *before.EmailCodeHash

	env.mail.sendErr = errors.New("smtp down")
	_, err = env.svc.RequestEmailChange(context.Background(), uid, "second@corp.com", "ip")
	assert.Equal(t, service.CodeRateLimited, errCode(t, err), "旧冷却仍有效，第二次应先被冷却拦截")

	// 越过冷却后发送失败：新码已先持久化，失败后恢复旧码、旧待验证邮箱和旧冷却。
	env.svc.SetClock(func() time.Time { return time.Now().Add(2 * time.Minute) })
	before, _ = env.env.Users.GetByID(context.Background(), uid)
	oldCode = *before.EmailCodeHash
	_, err = env.svc.RequestEmailChange(context.Background(), uid, "second@corp.com", "ip")
	assert.Equal(t, service.CodeEmailSendFail, errCode(t, err))
	after, gerr := env.env.Users.GetByID(context.Background(), uid)
	require.NoError(t, gerr)
	require.NotNil(t, after.EmailCodeHash)
	assert.Equal(t, oldCode, *after.EmailCodeHash)
	require.NotNil(t, after.PendingEmail)
	assert.Equal(t, "first@corp.com", *after.PendingEmail)
}

func TestProcessAvatar(t *testing.T) {
	// 合法 PNG → 256×256 PNG
	out, err := service.ProcessAvatar(pngBytes(300, 500))
	require.NoError(t, err)
	cfg, format, err := image.DecodeConfig(bytes.NewReader(out))
	require.NoError(t, err)
	assert.Equal(t, "png", format)
	assert.Equal(t, 256, cfg.Width)
	assert.Equal(t, 256, cfg.Height)

	// JPEG 同样可处理（标准库解码器）
	out, err = service.ProcessAvatar(jpegBytes(400, 200))
	require.NoError(t, err)
	cfg, _, err = image.DecodeConfig(bytes.NewReader(out))
	require.NoError(t, err)
	assert.Equal(t, 256, cfg.Width)

	// 非图片 → ErrAvatarNotImage
	_, err = service.ProcessAvatar([]byte("not an image at all"))
	require.ErrorIs(t, err, service.ErrAvatarNotImage)

	// 解码尺寸超限 → ErrAvatarTooLarge
	_, err = service.ProcessAvatar(pngBytes(5000, 100))
	require.ErrorIs(t, err, service.ErrAvatarTooLarge)
}

func TestAvatarLifecycle(t *testing.T) {
	env := newProfileEnv(t)
	uid := env.seed(t, "alice")

	item, err := env.svc.UploadAvatar(context.Background(), uid, pngBytes(500, 500), "ip")
	require.NoError(t, err)
	assert.True(t, item.HasAvatar)

	// 失败的上传不改变既有头像（服务返回 nil item 与错误）
	item, err = env.svc.UploadAvatar(context.Background(), uid, []byte("not-image"), "ip")
	assert.Equal(t, "VALIDATION_FAILED", errCode(t, err))
	assert.Nil(t, item)
	data, _, err := env.svc.GetAvatar(context.Background(), uid)
	require.NoError(t, err)
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	require.NoError(t, err)
	assert.Equal(t, 256, cfg.Width)

	item, err = env.svc.RemoveAvatar(context.Background(), uid, "ip")
	require.NoError(t, err)
	assert.False(t, item.HasAvatar)
	_, _, err = env.svc.GetAvatar(context.Background(), uid)
	assert.Equal(t, "NOT_FOUND", errCode(t, err))

	// 服务层兜底：超过 2MB → 422 DOC_001（handler 会先拦 413）
	_, err = env.svc.UploadAvatar(context.Background(), uid, make([]byte, service.AvatarMaxBytes+1), "ip")
	assert.Equal(t, "DOC_001", errCode(t, err))
}
