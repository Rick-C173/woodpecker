package handler_test

// 个人资料端点测试：鉴权、强制改密拦截、昵称/手机号/邮箱/头像的 HTTP 行为。

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// deleteReq JSON DELETE 请求（复用 do）。
func deleteReq(t *testing.T, ts *httptest.Server, path, token string) (int, map[string]any) {
	t.Helper()
	return do(t, ts, http.MethodDelete, path, token, nil)
}

// postMultipartFile 上传单文件 multipart（字段名可指定；与 handlers_test 的 postMultipart 区分字段）。
func postMultipartFile(t *testing.T, ts *httptest.Server, path, token, field, filename string, content []byte) (int, map[string]any) {
	t.Helper()
	buf := &bytes.Buffer{}
	boundary := "wp-avatar-boundary"
	buf.WriteString("--" + boundary + "\r\n")
	buf.WriteString(`Content-Disposition: form-data; name="` + field + `"; filename="` + filename + `"` + "\r\n")
	buf.WriteString("Content-Type: application/octet-stream\r\n\r\n")
	buf.Write(content)
	buf.WriteString("\r\n--" + boundary + "--\r\n")
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPut, ts.URL+path, buf)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := ts.Client().Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func avatarPNGBytes(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 64, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// TestProfileAuthRequired 资料接口全部要求登录。
func TestProfileAuthRequired(t *testing.T) {
	h := setup(t)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/auth/me"},
		{http.MethodPatch, "/api/v1/auth/me"},
		{http.MethodPut, "/api/v1/auth/me/phone"},
		{http.MethodPost, "/api/v1/auth/email/change-requests"},
		{http.MethodPut, "/api/v1/auth/me/avatar"},
		{http.MethodGet, "/api/v1/users/1/avatar"},
	} {
		sc, _ := do(t, h.ts, tc.method, tc.path, "", nil)
		assert.Equal(t, 401, sc, "%s %s 未登录应 401", tc.method, tc.path)
	}
}

// TestProfileFlow 昵称 / 资料 / 手机号 / 三方式登录 / 头像的完整 HTTP 流。
func TestProfileFlow(t *testing.T) {
	h := setup(t)
	sc, body := post(t, h.ts, "/api/v1/auth/register", "", map[string]any{"username": "root", "password": "password8"})
	require.Equal(t, 201, sc)
	token := body["token"].(string)

	// GET /me：新账号昵称为空、无头像
	sc, body = get(t, h.ts, "/api/v1/auth/me", token)
	require.Equal(t, 200, sc)
	assert.Equal(t, "root", body["username"])
	assert.Empty(t, body["display_name"])
	assert.Equal(t, false, body["has_avatar"])

	// 改昵称（两端空白去除）
	sc, body = patch(t, h.ts, "/api/v1/auth/me", token, map[string]any{"display_name": "  管理员甲 "})
	require.Equal(t, 200, sc)
	assert.Equal(t, "管理员甲", body["display_name"])

	// 超长 → 422
	sc, _ = patch(t, h.ts, "/api/v1/auth/me", token, map[string]any{"display_name": strings.Repeat("名", 33)})
	assert.Equal(t, 422, sc)

	// 手机号：密码错误 → 422 AUTH_013（不能 401，否则前端全局登出）
	sc, body = do(t, h.ts, http.MethodPut, "/api/v1/auth/me/phone", token, map[string]any{"phone": "13800138000", "password": "wrong-pass"})
	require.Equal(t, 422, sc)
	assert.Equal(t, "AUTH_013", body["code"])

	// 手机号：正确密码 → 200
	sc, body = do(t, h.ts, http.MethodPut, "/api/v1/auth/me/phone", token, map[string]any{"phone": "+86 138-0013-8000", "password": "password8"})
	require.Equal(t, 200, sc)
	assert.Equal(t, "13800138000", body["phone"])

	// 手机号登录 → 200
	sc, _ = post(t, h.ts, "/api/v1/auth/login", "", map[string]any{"username": "13800138000", "password": "password8"})
	require.Equal(t, 200, sc)

	// 手机号被占用 → 409 USER_004：建第二个账号（管理员创建 → 首登未改密 → loginReady 后可用）
	sc, _ = post(t, h.ts, "/api/v1/admin/users", token, map[string]any{"username": "u2", "password": "u2-pass-8"})
	require.Equal(t, 201, sc)
	u2token := loginReadyToken(t, h.ts, "u2", "u2-pass-8", "u2-new-pass")
	sc, body = do(t, h.ts, http.MethodPut, "/api/v1/auth/me/phone", u2token, map[string]any{"phone": "13800138000", "password": "u2-new-pass"})
	require.Equal(t, 409, sc)
	assert.Equal(t, "USER_004", body["code"])

	// 清除手机号 → 该号可被他人绑定
	sc, _ = deleteReq(t, h.ts, "/api/v1/auth/me/phone", token)
	require.Equal(t, 200, sc)
	sc, _ = do(t, h.ts, http.MethodPut, "/api/v1/auth/me/phone", u2token, map[string]any{"phone": "13800138000", "password": "u2-new-pass"})
	require.Equal(t, 200, sc)

	// 头像：上传 → has_avatar；GET 200；ETag 304；非图片 422；删除 → 404
	pngData := avatarPNGBytes(300, 500)
	sc, body = postMultipartFile(t, h.ts, "/api/v1/auth/me/avatar", token, "file", "a.png", pngData)
	require.Equal(t, 200, sc)
	assert.Equal(t, true, body["has_avatar"])

	uid := int64(body["user_id"].(float64))
	avatarPath := "/api/v1/users/" + i64(uid) + "/avatar"
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, h.ts.URL+avatarPath, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := h.ts.Client().Do(req)
	require.NoError(t, err)
	etag := resp.Header.Get("ETag")
	assert.Equal(t, 200, resp.StatusCode)
	assert.Equal(t, "image/png", resp.Header.Get("Content-Type"))
	assert.NotEmpty(t, etag)
	require.NoError(t, resp.Body.Close())

	// 条件请求 → 304
	req2, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, h.ts.URL+avatarPath, nil)
	req2.Header.Set("Authorization", "Bearer "+token)
	req2.Header.Set("If-None-Match", etag)
	resp2, err := h.ts.Client().Do(req2)
	require.NoError(t, err)
	assert.Equal(t, 304, resp2.StatusCode)
	require.NoError(t, resp2.Body.Close())

	// 非图片 → 422
	sc, _ = postMultipartFile(t, h.ts, "/api/v1/auth/me/avatar", token, "file", "a.png", []byte("not-an-image"))
	assert.Equal(t, 422, sc)

	// 超过 2MB → 413
	sc, _ = postMultipartFile(t, h.ts, "/api/v1/auth/me/avatar", token, "file", "a.png", make([]byte, 2<<20+1))
	assert.Equal(t, 413, sc)

	// 未上传头像的用户 → 显式 404 JSON（不能落到 SPA 回退返回 200 HTML）
	otherAvatar := "/api/v1/users/" + i64(uid+100) + "/avatar"
	sc, body = get(t, h.ts, otherAvatar, token)
	require.Equal(t, 404, sc)
	assert.Equal(t, "NOT_FOUND", body["code"])

	// 删除头像 → 404
	sc, _ = deleteReq(t, h.ts, "/api/v1/auth/me/avatar", token)
	require.Equal(t, 200, sc)
	sc, _ = get(t, h.ts, avatarPath, token)
	assert.Equal(t, 404, sc)
}

// TestProfileEmailChangeNotConfigured 邮件服务未配置 → 422 EMAIL_001（setup 的 sender 为 nil）。
func TestProfileEmailChangeNotConfigured(t *testing.T) {
	h := setup(t)
	_, body := post(t, h.ts, "/api/v1/auth/register", "", map[string]any{"username": "root", "password": "password8"})
	token := body["token"].(string)

	sc, body := post(t, h.ts, "/api/v1/auth/email/change-requests", token,
		map[string]any{"email": "new@corp.com"})
	require.Equal(t, 422, sc)
	assert.Equal(t, "EMAIL_001", body["code"])

	// 未申请时确认 → 410
	sc, body = post(t, h.ts, "/api/v1/auth/email/confirm", token, map[string]any{"code": "123456"})
	require.Equal(t, 410, sc)
	assert.Equal(t, "AUTH_012", body["code"])

	// 放弃改绑 → 200（幂等）
	sc, _ = deleteReq(t, h.ts, "/api/v1/auth/email/change-requests", token)
	assert.Equal(t, 200, sc)
}

// TestProfileMustChangePasswordGate 首登未改密：资料读取放行（白名单），修改被拦（AUTH_07）。
func TestProfileMustChangePasswordGate(t *testing.T) {
	h := setup(t)
	_, body := post(t, h.ts, "/api/v1/auth/register", "", map[string]any{"username": "root", "password": "password8"})
	rootToken := body["token"].(string)

	sc, _ := post(t, h.ts, "/api/v1/admin/users", rootToken, map[string]any{"username": "newbie", "password": "nb-pass-8"})
	require.Equal(t, 201, sc)
	sc, body = post(t, h.ts, "/api/v1/auth/login", "", map[string]any{"username": "newbie", "password": "nb-pass-8"})
	require.Equal(t, 200, sc)
	newbieToken := body["token"].(string)

	// 读取放行（GET /auth/me 在 passwordChangeAllowlist）
	sc, _ = get(t, h.ts, "/api/v1/auth/me", newbieToken)
	assert.Equal(t, 200, sc)

	// 修改拦截 → 403 AUTH_07
	sc, body = patch(t, h.ts, "/api/v1/auth/me", newbieToken, map[string]any{"display_name": "甲"})
	require.Equal(t, 403, sc)
	assert.Equal(t, "AUTH_07", body["code"])
}
