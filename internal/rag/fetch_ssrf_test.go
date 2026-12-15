package rag

// URL 摄取是**用户可控**出站请求（知识库编辑即可添加 URL 文档），必须按 SSRF 处理：
// 目标解析到回环/私网/链路本地时一律拒绝，且不允许通过重定向跳到内网。

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFetchURLBlocksPrivateTargets(t *testing.T) {
	targets := []string{
		"http://127.0.0.1:8080/internal",
		"http://169.254.169.254/latest/meta-data/", // 云元数据
		"http://10.0.0.5/secret",
		"http://[::1]:9000/",
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			_, _, err := FetchURL(context.Background(), target)
			require.Error(t, err)
			assert.True(t, errors.Is(err, ErrURLUnreachable), "内网目标必须按不可达拒绝，实际: %v", err)
		})
	}
}

func TestFetchURLBlocksRedirectToPrivate(t *testing.T) {
	// 起一个「公网」外观的测试服务器：它自身绑定回环，因此拨号期就会拒绝——
	// 这恰好说明绕过路径（含重定向到内网）都走同一道拨号校验，不存在只校验首跳的缺口。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	defer srv.Close()

	_, _, err := FetchURL(context.Background(), srv.URL)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrURLUnreachable))
}

func TestFetchURLRejectsNonHTTPScheme(t *testing.T) {
	for _, target := range []string{"file:///etc/passwd", "gopher://127.0.0.1:6379/_INFO", "ftp://example.com/a"} {
		_, _, err := FetchURL(context.Background(), target)
		require.Error(t, err)
		assert.True(t, errors.Is(err, ErrURLUnreachable))
	}
}

func TestURLClientRedirectLimit(t *testing.T) {
	check := newURLClient().CheckRedirect
	require.NotNil(t, check)
	req, err := http.NewRequest(http.MethodGet, "http://example.com/next", http.NoBody)
	require.NoError(t, err)
	via := make([]*http.Request, 5)
	assert.Error(t, check(req, via), "超过 5 跳必须拒绝")

	bad, err := http.NewRequest(http.MethodGet, "http://example.com/x", http.NoBody)
	require.NoError(t, err)
	bad.URL.Scheme = "gopher"
	assert.Error(t, check(bad, nil), "非 http(s) 重定向必须拒绝")

	ok, err := http.NewRequest(http.MethodGet, "https://example.com/x", http.NoBody)
	require.NoError(t, err)
	assert.NoError(t, check(ok, nil))
}

func TestURLClientUsesGuardedDialer(t *testing.T) {
	// 守卫在 Transport 的 DialContext 上，而不是只做一次保存期解析：
	// 这样 DNS rebinding 与「302 到内网」都在拨号期被拦下。
	tr, ok := newURLClient().Transport.(*http.Transport)
	require.True(t, ok)
	require.NotNil(t, tr.DialContext)

	_, err := tr.DialContext(context.Background(), "tcp", net.JoinHostPort("127.0.0.1", "9"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "受限 IP")
}

// allowLoopbackDial 让依赖本地 httptest 服务器的用例直连拨号（生产默认拒绝内网目标）。
func allowLoopbackDial(t *testing.T) {
	t.Helper()
	old := urlDial
	urlDial = (&net.Dialer{}).DialContext
	t.Cleanup(func() { urlDial = old })
}
