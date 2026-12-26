package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/httpx"
	"woodpecker/internal/jwt"
	"woodpecker/internal/model"
)

// TestJWTAuthUsesDBRoleFromLookup 用户状态回查每请求已执行：角色必须以 lookup 返回的 DB 实时角色为准，
// 不能在版本号碰撞时继续信任 JWT claims 里的旧管理员角色。
func TestJWTAuthUsesDBRoleFromLookup(t *testing.T) {
	gin.SetMode(gin.TestMode)
	issuer := jwt.NewIssuer("role-secret", time.Hour)

	// DB 中已被降级为普通用户（role=0, version=1），但旧 claims 仍是平台管理员（role=2, version=1）。
	lookup := func(_ *gin.Context, _ int64) (UserState, error) {
		return UserState{Status: model.UserStatusActive, TokenVersion: 1, AdminRole: model.UserRoleUser, IsAdmin: false}, nil
	}
	tok, err := issuer.Issue(&model.User{ID: 1, AdminRole: model.UserRoleTenantAdmin, IsAdmin: true, TokenVersion: 1})
	require.NoError(t, err)

	r := gin.New()
	r.GET("/admin-only", Auth(issuer, lookup, nil), RequireTenantAdmin(), func(c *gin.Context) { c.Status(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "/admin-only", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusForbidden, w.Code, "DB 已非平台管理员时不得凭 JWT 旧 role 放行管理接口")
}

func TestTokenLookupInfraErrorNot401(t *testing.T) {
	gin.SetMode(gin.TestMode)
	issuer := jwt.NewIssuer("tok-secret", time.Hour)
	lookup := func(_ *gin.Context, _ int64) (UserState, error) {
		return UserState{Status: model.UserStatusActive, TokenVersion: 0}, nil
	}

	t.Run("Auth token lookup DB error returns 5xx not TOK_002", func(t *testing.T) {
		tokens := func(_ *gin.Context, _ string) (int64, string, error) {
			return 0, "", errors.New("db connection refused")
		}
		r := gin.New()
		r.GET("/p", Auth(issuer, lookup, tokens), func(c *gin.Context) { c.Status(http.StatusOK) })
		req := httptest.NewRequest(http.MethodGet, "/p", nil)
		req.Header.Set("Authorization", "Bearer wpk_something")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.GreaterOrEqual(t, w.Code, 500, "存储故障不能返回 401 凭证无效误导客户端")
		assert.NotContains(t, w.Body.String(), httpx.CodeTokenInvalid)
	})

	t.Run("Auth token lookup business ServiceError keeps TOK_002", func(t *testing.T) {
		tokens := func(_ *gin.Context, _ string) (int64, string, error) {
			return 0, "", httpx.NewServiceError(httpx.CodeTokenInvalid, "API Token 已吊销")
		}
		r := gin.New()
		r.GET("/p", Auth(issuer, lookup, tokens), func(c *gin.Context) { c.Status(http.StatusOK) })
		req := httptest.NewRequest(http.MethodGet, "/p", nil)
		req.Header.Set("Authorization", "Bearer wpk_revoked")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		assert.Contains(t, w.Body.String(), httpx.CodeTokenInvalid)
	})

	t.Run("MCPAuth token lookup DB error returns 5xx", func(t *testing.T) {
		tokens := func(_ *gin.Context, _ string) (int64, string, error) {
			return 0, "", errors.New("db timeout")
		}
		r := gin.New()
		r.POST("/mcp", MCPAuth(tokens), func(c *gin.Context) { c.Status(http.StatusOK) })
		req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		req.Header.Set("Authorization", "Bearer wpk_something")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.GreaterOrEqual(t, w.Code, 500)
	})
}
