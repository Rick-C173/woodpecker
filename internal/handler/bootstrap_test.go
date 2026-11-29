package handler_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBootstrapStatus 首管理员引导状态端点（P0-3，md/P0修复方案.md §3）：
// 公开访问、零用户 true、首个注册后 false。
func TestBootstrapStatus(t *testing.T) {
	h := setup(t)

	// 零用户：needs_bootstrap=true；公开端点无需 token
	sc, body := get(t, h.ts, "/api/v1/auth/bootstrap", "")
	require.Equal(t, 200, sc, body)
	assert.Equal(t, true, body["needs_bootstrap"])

	// 首个注册（自动管理员）后：false
	sc, body = post(t, h.ts, "/api/v1/auth/register", "", map[string]any{
		"username": "root", "password": "password8",
	})
	require.Equal(t, 201, sc, body)

	sc, body = get(t, h.ts, "/api/v1/auth/bootstrap", "")
	require.Equal(t, 200, sc, body)
	assert.Equal(t, false, body["needs_bootstrap"])
}
