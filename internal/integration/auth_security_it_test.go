//go:build integration

package integration_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestConcurrentChangePasswordRealDB 真实 DB + HTTP 路由并发改密：只有 1 个请求成功，其余返回 401，且只有胜出 token 可用。
func TestConcurrentChangePasswordRealDB(t *testing.T) {
	e := setup(t)
	tok := e.registerAdmin(t, "alice", "oldpass1234", tenantAdminRole)

	const n = 12
	type result struct {
		status int
		body   map[string]any
		err    error
	}
	results := make([]result, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			b, _ := json.Marshal(map[string]any{
				"old_password": "oldpass1234",
				"new_password": fmt.Sprintf("newpass-%02d-xyz", idx),
			})
			req, err := http.NewRequest(http.MethodPost, e.ts.URL+"/api/v1/auth/password", bytes.NewReader(b))
			if err != nil {
				results[idx].err = err
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+tok)
			resp, err := e.ts.Client().Do(req)
			if err != nil {
				results[idx].err = err
				return
			}
			defer resp.Body.Close()
			raw, _ := io.ReadAll(resp.Body)
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			results[idx] = result{status: resp.StatusCode, body: m}
		}(i)
	}
	close(start)
	wg.Wait()

	okCount := 0
	var issuedTokens []string
	for _, r := range results {
		require.NoError(t, r.err)
		if r.status == http.StatusOK {
			okCount++
			tk, _ := r.body["token"].(string)
			issuedTokens = append(issuedTokens, tk)
			continue
		}
		assert.Equal(t, http.StatusUnauthorized, r.status, "并发失败方应返回 401 凭证失效而非 500：%v", r.body)
	}
	assert.Equal(t, 1, okCount, "12 个并发改密请求只能有 1 个 HTTP 200")

	validTokens := 0
	for _, tk := range issuedTokens {
		sc, _ := e.call(t, "GET", "/api/v1/auth/me", tk, nil)
		if sc == http.StatusOK {
			validTokens++
		}
	}
	assert.Equal(t, 1, validTokens, "除最终胜出 token 外，其余并发签发的 JWT 都必须失效（不能同为 version+1 全部有效）")
}

func TestMustChangePasswordCodeContractIT(t *testing.T) {
	e := setup(t)
	rootToken := e.registerAdmin(t, "root", "password8", tenantAdminRole)

	sc, sb := e.call(t, "POST", "/api/v1/admin/platform/users", rootToken, map[string]any{
		"username": "inituser", "password": "initpass123",
	})
	require.Equal(t, 201, sc, sb)
	require.NoError(t, e.db.Exec("UPDATE users SET must_change_password = ? WHERE username = ?", true, "inituser").Error)

	sc, lb := e.call(t, "POST", "/api/v1/auth/login", "", map[string]any{
		"username": "inituser", "password": "initpass123",
	})
	require.Equal(t, 200, sc, lb)
	utok, _ := lb["token"].(string)
	require.NotEmpty(t, utok)

	sc, body := e.call(t, "GET", "/api/v1/kbs", utok, nil)
	assert.Equal(t, http.StatusForbidden, sc)
	assert.Equal(t, "AUTH_007", body["code"], "强制改密业务码契约是 AUTH_007")
}

func TestOIDCUserInfoSubjectMismatchRejectedIT(t *testing.T) {
	e := setup(t)
	idp := newMockIdP(t)
	rootToken := e.registerAdmin(t, "root", "password8", sysAdminRole)

	sc, sb := e.call(t, "PATCH", "/api/v1/admin/system/oidc-settings", rootToken, map[string]any{
		"enabled": true, "issuer": idp.ts.URL, "client_id": "wp-client", "client_secret": "wp-secret",
		"redirect_uri": e.ts.URL + "/api/v1/auth/oidc/callback", "frontend_uri": "http://wp.test",
		"allow_missing_email_verified": true,
	})
	require.Equal(t, 200, sc, sb)

	// id_token 的 sub 固定为 user-sub-1（见 mockIdP /token），userinfo 却给出另一主体。
	sc, body, oneTime := e.oidcLogin(t, map[string]any{
		"sub": "attacker-sub-999", "email": "victim@corp.com", "email_verified": true,
	}, idp)
	assert.Equal(t, http.StatusFound, sc)
	assert.Contains(t, body, "oidc_error", "id_token.sub 与 userinfo.sub 不一致必须拒绝登录，不能按 userinfo email 签发会话")
	assert.Empty(t, oneTime)

	// 控制组：主体一致时正常签发一次性 code 并换得 JWT。
	scOK, bodyOK, oneTimeOK := e.oidcLogin(t, map[string]any{
		"sub": "user-sub-1", "email": "victim@corp.com", "email_verified": true,
	}, idp)
	require.Equal(t, http.StatusFound, scOK, bodyOK)
	assert.NotEmpty(t, oneTimeOK)
	assert.Equal(t, http.StatusOK, scOK)
	assert.NotEmpty(t, bodyOK["token"])
}
