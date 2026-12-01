package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"woodpecker/internal/middleware"
	"woodpecker/internal/testutil"
)

// P1-A：公开认证端点按 IP 限流——同 IP 超限 429 + Retry-After，不同 IP 独立计数。
func TestPublicAuthIPRateLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	env := testutil.NewTestEnv(t, nil)
	d := Deps{Auth: NewAuthHandler(env.AuthSvc)}
	limiter := middleware.NewRateLimiter(1, time.Minute)

	r := gin.New()
	v1 := r.Group("/api/v1")
	registerAuth(v1, d, limiter)

	do := func(ip string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/bootstrap", nil)
		req.RemoteAddr = ip + ":12345"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	first := do("192.0.2.10")
	assert.Equal(t, http.StatusOK, first.Code)

	second := do("192.0.2.10")
	assert.Equal(t, http.StatusTooManyRequests, second.Code)
	assert.Contains(t, second.Body.String(), "RATE_LIMITED")
	assert.NotEmpty(t, second.Header().Get("Retry-After"))

	other := do("192.0.2.11")
	assert.Equal(t, http.StatusOK, other.Code, "不同 IP 不应共享计数桶")
}
