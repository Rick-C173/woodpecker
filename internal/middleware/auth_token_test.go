package middleware

import (
	"errors"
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

// /：API Token 双凭证分流测试。
func TestAuthTokenPathRouting(t *testing.T) {
	gin.SetMode(gin.TestMode)
	issuer := jwt.NewIssuer("test-secret", time.Hour)

	lookup := func(_ *gin.Context, id int64) (UserState, error) {
		states := map[int64]UserState{
			1: {Status: model.UserStatusActive, TokenVersion: 7, IsAdmin: false},
			2: {Status: model.UserStatusActive, TokenVersion: 7, IsAdmin: true},
			3: {Status: model.UserStatusDisabled, TokenVersion: 7},
		}
		st, ok := states[id]
		if !ok {
			return UserState{}, errors.New("nf")
		}
		return st, nil
	}

	newRouter := func(tokens TokenLookup) *gin.Engine {
		r := gin.New()
		r.GET("/p", Auth(issuer, lookup, tokens), func(c *gin.Context) {
			mcp, _ := c.Get(CtxMustChangePassword)
			c.JSON(200, gin.H{"uid": UserID(c), "adm": IsAdmin(c), "mcp": mcp, "scope": TokenScope(c)})
		})
		return r
	}

	validTokens := func(_ *gin.Context, bearer string) (int64, string, error) {
		switch bearer {
		case "wpk_good":
			return 1, model.TokenScopeFull, nil
		case "wpk_admin":
			return 2, model.TokenScopeFull, nil
		case "wpk_read":
			return 1, model.TokenScopeRead, nil
		}
		return 0, "", httpx.NewServiceError(httpx.CodeTokenInvalid, "API Token 无效或已吊销/过期")
	}
	call := func(r *gin.Engine, tk string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/p", nil)
		if tk != "" {
			req.Header.Set("Authorization", "Bearer "+tk)
		}
		r.ServeHTTP(w, req)
		return w
	}

	// 1. tokens=nil 时 wpk_ 串回落 JWT 路径 → 解析失败 AUTH_004
	r := newRouter(nil)
	w := call(r, "wpk_good")
	assert.Equal(t, 401, w.Code)
	assert.Contains(t, w.Body.String(), "AUTH_004")

	// 2. 有效 token → uid 注入；is_admin 取 DB 实时值（lookup），非 claims
	r = newRouter(validTokens)
	w = call(r, "wpk_good")
	require.Equal(t, 200, w.Code)
	assert.JSONEq(t, `{"uid":1,"adm":false,"mcp":false,"scope":"full"}`, w.Body.String())

	// 3. 管理员 token：CtxIsAdmin 来自 state.IsAdmin
	w = call(r, "wpk_admin")
	require.Equal(t, 200, w.Code)
	assert.JSONEq(t, `{"uid":2,"adm":true,"mcp":false,"scope":"full"}`, w.Body.String())

	// 3b. 只读 token → scope=read 注入
	w = call(r, "wpk_read")
	require.Equal(t, 200, w.Code)
	assert.JSONEq(t, `{"uid":1,"adm":false,"mcp":false,"scope":"read"}`, w.Body.String())

	// 4. 无效/吊销 token → TOK_002
	w = call(r, "wpk_bad")
	assert.Equal(t, 401, w.Code)
	assert.Contains(t, w.Body.String(), "TOK_002")

	// 5. token 属于被禁用用户 → AUTH_003（禁用即时失效）
	disabledTokens := func(_ *gin.Context, _ string) (int64, string, error) {
		return 3, model.TokenScopeFull, nil
	}
	r = newRouter(disabledTokens)
	w = call(r, "wpk_disabled")
	assert.Equal(t, 401, w.Code)
	assert.Contains(t, w.Body.String(), "AUTH_003")

	// 6. JWT 路径不受影响（带第三参后回归；换回有效 tokens 的路由）
	r = newRouter(validTokens)
	jwtTok, err := issuer.Issue(&model.User{ID: 1, TokenVersion: 7})
	require.NoError(t, err)
	w = call(r, jwtTok)
	require.Equal(t, 200, w.Code, "body=%s", w.Body.String())
	assert.JSONEq(t, `{"uid":1,"adm":false,"mcp":false,"scope":"full"}`, w.Body.String())

	// 7. 无 header → AUTH_004
	w = call(r, "")
	assert.Equal(t, 401, w.Code)
	assert.Contains(t, w.Body.String(), "AUTH_004")
}

// P2-B：只读 token 的写方法拦截（GET 放行，POST 403 TOK_003）。
func TestRequireTokenWrite(t *testing.T) {
	gin.SetMode(gin.TestMode)
	build := func(scope string) *gin.Engine {
		r := gin.New()
		r.Use(func(c *gin.Context) { c.Set(CtxTokenScope, scope) })
		r.GET("/x", RequireTokenWrite(), func(c *gin.Context) { c.Status(200) })
		r.POST("/x", RequireTokenWrite(), func(c *gin.Context) { c.Status(200) })
		return r
	}
	call := func(r *gin.Engine, method string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, "/x", nil))
		return w
	}

	read := build(model.TokenScopeRead)
	assert.Equal(t, 200, call(read, "GET").Code)
	w := call(read, "POST")
	assert.Equal(t, 403, w.Code)
	assert.Contains(t, w.Body.String(), "TOK_003")

	full := build(model.TokenScopeFull)
	assert.Equal(t, 200, call(full, "POST").Code)
}
