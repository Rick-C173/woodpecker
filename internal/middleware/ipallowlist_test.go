package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestIPAllowlist(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name   string
		raw    string
		ip     string
		xff    string
		status int
	}{
		{"空配置不限制", "", "203.0.113.9", "", http.StatusOK},
		{"星号显式不限制", "*", "203.0.113.9", "", http.StatusOK},
		{"CIDR 命中", "192.0.2.0/24", "192.0.2.10", "", http.StatusOK},
		{"CIDR 未命中", "192.0.2.0/24", "198.51.100.1", "", http.StatusForbidden},
		{"精确 IP 命中", "192.0.2.10", "192.0.2.10", "", http.StatusOK},
		{"精确 IP 未命中", "192.0.2.10", "192.0.2.11", "", http.StatusForbidden},
		{"多条目", "10.0.0.0/8, 192.0.2.10", "192.0.2.10", "", http.StatusOK},
		{"非法配置 fail-closed", "not-an-ip", "192.0.2.10", "", http.StatusForbidden},
		{"伪造 X-Forwarded-For 不能绕过", "192.0.2.0/24", "198.51.100.1", "192.0.2.10", http.StatusForbidden},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.GET("/metrics", IPAllowlist(tc.raw), func(c *gin.Context) { c.Status(http.StatusOK) })

			req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
			req.RemoteAddr = tc.ip + ":12345"
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			assert.Equal(t, tc.status, w.Code)
			if tc.status == http.StatusForbidden {
				assert.Contains(t, w.Body.String(), "FORBIDDEN")
			}
		})
	}
}
