package handler

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

// P2-3：oidc_flow Cookie 必须显式 SameSite=Lax + HttpOnly，并在以下场景启用 Secure：
//   - 直连 TLS 或 COOKIE_SECURE=true；
//   - 对端属于 TRUSTED_PROXIES 且 X-Forwarded-Proto=https（Nginx 终结 TLS 反代场景）。
//
// 非受信来源伪造 X-Forwarded-Proto 不得影响 Secure 判定。
func TestOIDCFlowCookieSecureAndSameSite(t *testing.T) {
	gin.SetMode(gin.TestMode)

	run := func(force bool, trustedRaw, remoteAddr string, tls bool, xfp string) (bool, string) {
		h := &OIDCHandler{}
		h.configureCookiePolicy(force, trustedRaw)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodGet, "http://example.com/api/v1/auth/oidc/login", nil)
		req.RemoteAddr = remoteAddr
		if tls {
			req.TLS = &tlsConnectionStatePlaceholder
		}
		if xfp != "" {
			req.Header.Set("X-Forwarded-Proto", xfp)
		}
		c.Request = req
		h.writeFlowCookie(c, "abc", 600)
		sc := w.Header().Get("Set-Cookie")
		return strings.Contains(strings.ToLower(sc), "secure"), sc
	}

	secure, cookie := run(false, "", "203.0.113.10:5555", false, "")
	assert.False(t, secure, "普通本地 HTTP 不强制 Secure")
	assert.Contains(t, cookie, "SameSite=Lax")
	assert.Contains(t, cookie, "HttpOnly")

	secure, _ = run(false, "127.0.0.1/32", "127.0.0.1:5555", false, "https")
	assert.True(t, secure, "受信 Nginx 反代 X-Forwarded-Proto=https 时必须带 Secure")

	secure, _ = run(false, "127.0.0.1/32", "127.0.0.1:5555", false, "http")
	assert.False(t, secure, "受信代理但 XFP=http 时不带 Secure")

	secure, _ = run(false, "127.0.0.1/32", "198.51.100.7:5555", false, "https")
	assert.False(t, secure, "非受信代理伪造 XFP=https 不得被采信")

	secure, _ = run(true, "", "198.51.100.7:5555", false, "")
	assert.True(t, secure, "COOKIE_SECURE=true 强制带 Secure")

	secure, _ = run(false, "", "198.51.100.7:5555", true, "")
	assert.True(t, secure, "直连 TLS 带 Secure")
}

// tlsConnectionStatePlaceholder 零值 ConnectionState 即可标识非 nil TLS。
var tlsConnectionStatePlaceholder = tls.ConnectionState{}
