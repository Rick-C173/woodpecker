package netguard

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBlockedIP(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1",
		"169.254.169.254", "100.64.0.1", "::1", "0.0.0.0",
	}
	for _, raw := range blocked {
		ip := net.ParseIP(raw)
		require.NotNil(t, ip, raw)
		assert.True(t, BlockedIP(ip), "%s 应被拦截", raw)
	}
	allowed := []string{"8.8.8.8", "1.1.1.1", "2001:4860:4860::8888"}
	for _, raw := range allowed {
		ip := net.ParseIP(raw)
		require.NotNil(t, ip, raw)
		assert.False(t, BlockedIP(ip), "%s 不应被拦截", raw)
	}
}

func TestValidatePublicBaseURL(t *testing.T) {
	bad := []string{
		"http://8.8.8.8/v1", // 强制 https
		"https://localhost/v1",
		"https://127.0.0.1/v1",
		"https://10.0.0.1/v1",
		"https://169.254.169.254/latest/meta-data",
		"https://[::1]/v1",
		"ftp://8.8.8.8/v1",
	}
	for _, raw := range bad {
		require.Error(t, ValidatePublicBaseURL(raw), "%s 应被拒绝", raw)
	}
	require.NoError(t, ValidatePublicBaseURL("https://8.8.8.8/v1"))
}
