package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/config"
	"woodpecker/internal/testutil"
)

// newProxyRouter 配置了可信代理清单的 router；Auth 用真实服务以便打公开认证端点。
func newProxyRouter(t *testing.T, trustedProxies string, publicPerMin int) (*gin.Engine, *testutil.FakeAuditRepo) {
	t.Helper()
	env := testutil.NewTestEnv(t, nil)
	r := NewRouter(Deps{
		Cfg:    &config.Config{LogLevel: "debug", TrustedProxies: trustedProxies, PublicRateLimitPerMin: publicPerMin},
		Auth:   NewAuthHandler(env.AuthSvc),
		Pinger: func(context.Context) error { return nil },
	})
	return r, env.Audit
}

// TestClientIPTrustedProxies 客户端 IP 的取值：只有可信代理清单内的对端带来的转发头才被采信。
// gin 默认信任所有来源，伪造的 X-Forwarded-For 既能绕过按 IP 的限流，也会写进审计记录。
func TestClientIPTrustedProxies(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name, trusted, remote, xff, realIP, want string
	}{
		{"默认不信任任何代理：伪造 X-Forwarded-For 被忽略", "", "192.0.2.10:1234", "203.0.113.99", "", "192.0.2.10"},
		{"默认不信任任何代理：伪造 X-Real-IP 被忽略", "", "192.0.2.10:1234", "", "203.0.113.99", "192.0.2.10"},
		{"受信代理带来的客户端地址被采信", "127.0.0.0/8,10.0.0.0/8", "10.0.0.7:1234", "203.0.113.99", "", "203.0.113.99"},
		{"来源不在清单内：清单里有别的网段也不采信", "10.0.0.0/8", "192.0.2.10:1234", "203.0.113.99", "", "192.0.2.10"},
		{"多级代理：取链上第一个非受信地址", "127.0.0.0/8,10.0.0.0/8", "10.0.0.7:1234", "203.0.113.99, 10.0.0.9", "", "203.0.113.99"},
		{"链上全是受信地址：取最左侧地址（gin 语义）", "10.0.0.0/8", "10.0.0.7:1234", "10.0.0.9", "", "10.0.0.9"},
		{"转发头不是合法地址：回落到对端地址", "10.0.0.0/8", "10.0.0.7:1234", "garbage", "", "10.0.0.7"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := newProxyRouter(t, tc.trusted, 0)
			r.GET("/probe-ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })

			req := httptest.NewRequest(http.MethodGet, "/probe-ip", nil)
			req.RemoteAddr = tc.remote
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			if tc.realIP != "" {
				req.Header.Set("X-Real-IP", tc.realIP)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			require.Equal(t, http.StatusOK, w.Code)
			assert.Equal(t, tc.want, w.Body.String())
		})
	}
}

// TestPublicRateLimitIgnoresForgedForwardedFor 公开认证端点的 IP 限流不能被伪造的 X-Forwarded-For 绕过：
// 默认不信任任何代理时，每次换一个假地址也落在同一个 TCP 对端的计数桶里，超限即 429。
func TestPublicRateLimitIgnoresForgedForwardedFor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// httptest.NewRequest 的对端地址固定为 192.0.2.1
	const peer = "192.0.2.1"
	hit := func(r *gin.Engine, i int) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(
			fmt.Sprintf(`{"username":"nobody-%d","password":"wrong-pass-1"}`, i)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("203.0.113.%d", i)) // 每次换一个伪造地址
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	strict, audit := newProxyRouter(t, "", 3)
	for i := 0; i < 3; i++ {
		assert.Equal(t, http.StatusUnauthorized, hit(strict, i).Code)
	}
	fourth := hit(strict, 99)
	assert.Equal(t, http.StatusTooManyRequests, fourth.Code, "伪造请求头不能换到新的计数桶")
	assert.Contains(t, fourth.Body.String(), "RATE_LIMITED")

	// 审计记录的来源 IP 是 TCP 对端地址，不是伪造值
	var logged []string
	for _, e := range audit.Entries {
		if e.Action == "auth.login_failed" {
			logged = append(logged, e.IP)
		}
	}
	require.NotEmpty(t, logged)
	assert.NotContains(t, logged, "203.0.113.0", "伪造的地址不得写进审计")
	for _, ip := range logged {
		assert.Equal(t, peer, ip)
	}

	// 把对端列为可信代理后才采信请求头：不同地址各自计数（反代部署的正确配置）
	trusting, _ := newProxyRouter(t, peer+"/32", 3)
	for i := 0; i < 6; i++ {
		assert.Equal(t, http.StatusUnauthorized, hit(trusting, i).Code, "受信代理传来的不同客户端地址互不影响")
	}
}
