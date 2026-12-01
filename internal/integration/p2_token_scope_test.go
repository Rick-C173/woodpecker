//go:build integration

// P2-B 集成测试：只读 API Token 的 scope 在真实中间件链上生效。
package integration_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestP2TokenScopeIT(t *testing.T) {
	e := setup(t)

	// 首管理员（JWT）
	sc, sb := e.call(t, "POST", "/api/v1/auth/register", "", map[string]any{"username": "root", "password": "password8"})
	require.Equal(t, http.StatusCreated, sc, sb)
	rootJWT, _ := sb["token"].(string)
	require.NotEmpty(t, rootJWT)

	// 创建只读 token
	sc, sb = e.call(t, "POST", "/api/v1/tokens", rootJWT, map[string]any{"name": "ro-ci", "scope": "read"})
	require.Equal(t, http.StatusCreated, sc, sb)
	readToken, _ := sb["token"].(string)
	require.NotEmpty(t, readToken)
	item, _ := sb["item"].(map[string]any)
	assert.Equal(t, "read", item["scope"])

	// 读接口放行
	sc, sb = e.call(t, "GET", "/api/v1/kbs", readToken, nil)
	assert.Equal(t, http.StatusOK, sc, sb)

	// 写接口拒绝 TOK_003
	sc, sb = e.call(t, "POST", "/api/v1/kbs", readToken, map[string]any{"name": "ro-should-fail"})
	assert.Equal(t, http.StatusForbidden, sc, sb)
	assert.Equal(t, "TOK_003", code(t, sb))

	// 只读 token 也不能再签发 token
	sc, sb = e.call(t, "POST", "/api/v1/tokens", readToken, map[string]any{"name": "nested"})
	assert.Equal(t, http.StatusForbidden, sc, sb)
	assert.Equal(t, "TOK_003", code(t, sb))

	// 完整权限 token 仍可写
	sc, sb = e.call(t, "POST", "/api/v1/tokens", rootJWT, map[string]any{"name": "full"})
	require.Equal(t, http.StatusCreated, sc, sb)
	fullToken, _ := sb["token"].(string)
	sc, sb = e.call(t, "POST", "/api/v1/kbs", fullToken, map[string]any{"name": "full-write-ok"})
	assert.Equal(t, http.StatusCreated, sc, sb)
}
