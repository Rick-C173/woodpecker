package handler

// 可信代理（TRUSTED_PROXIES）回归测试：gin 缺省信任所有来源，任何客户端都能伪造
// X-Forwarded-For 绕过按 IP 的限流并污染审计记录；这里守住「缺省不信任」的语义。

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/config"
)

// clientIPOf 用给定配置装配引擎，返回一次请求里 ClientIP() 看到的值。
func clientIPOf(t *testing.T, trustedProxies, remoteAddr, xff string) string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	require.NoError(t, applyTrustedProxies(r, &config.Config{TrustedProxies: trustedProxies}))

	var got string
	r.GET("/ip", func(c *gin.Context) { got = c.ClientIP() })

	req := httptest.NewRequest(http.MethodGet, "/ip", nil)
	req.RemoteAddr = remoteAddr
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	r.ServeHTTP(httptest.NewRecorder(), req)
	return got
}

func TestTrustedProxiesDefaultsToNoTrust(t *testing.T) {
	// 缺省（未配置 TRUSTED_PROXIES）：伪造的转发头必须被忽略，客户端 IP 取 TCP 对端。
	assert.Equal(t, "203.0.113.7", clientIPOf(t, "", "203.0.113.7:1234", "1.2.3.4"))
}

func TestTrustedProxiesHonorsConfiguredProxy(t *testing.T) {
	// 反代地址在清单内：采信它带来的 X-Forwarded-For（多级代理取最右非可信一跳，这里单跳）。
	got := clientIPOf(t, "203.0.113.0/24", "203.0.113.7:1234", "198.51.100.9")
	assert.Equal(t, "198.51.100.9", got)
	// 精确 IP 写法同样生效。
	assert.Equal(t, "198.51.100.9", clientIPOf(t, "203.0.113.7", "203.0.113.7:1234", "198.51.100.9"))
}

func TestTrustedProxiesIgnoresHeaderFromUntrustedPeer(t *testing.T) {
	// 对端不在清单内：即使配置了别的反代，转发头也不得采信。
	assert.Equal(t, "198.51.100.1", clientIPOf(t, "203.0.113.0/24", "198.51.100.1:1234", "1.2.3.4"))
}

func TestTrustedProxyListParsing(t *testing.T) {
	assert.Nil(t, trustedProxyList(""), "空配置必须返回 nil（gin 语义：不信任任何代理）")
	assert.Nil(t, trustedProxyList("  ,  "), "全空白同样视为未配置")
	assert.Equal(t, []string{"10.0.0.1", "172.16.0.0/12"},
		trustedProxyList(" 10.0.0.1 , 172.16.0.0/12 "))
}
