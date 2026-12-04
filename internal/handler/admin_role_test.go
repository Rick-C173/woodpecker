package handler_test

// P0 双管理员路由守卫：/admin/system/* 仅后台管理员，/admin/platform/* 仅平台管理员。

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/crypto"
	"woodpecker/internal/model"
)

func seedAdmin(t *testing.T, h *hEnv, username, password string, role int16) {
	t.Helper()
	hash, err := crypto.HashPassword(password)
	require.NoError(t, err)
	require.NoError(t, h.env.Users.Create(context.Background(), &model.User{
		Username:     username,
		PasswordHash: hash,
		IsAdmin:      true,
		AdminRole:    role,
		Status:       model.UserStatusActive,
	}))
}

func TestAdminScopeRouteGuards(t *testing.T) {
	h := setup(t)
	seedAdmin(t, h, "sysadmin", "password8", model.UserRoleSysAdmin)
	seedAdmin(t, h, "tenantadmin", "password8", model.UserRoleTenantAdmin)

	_, body := post(t, h.ts, "/api/v1/auth/login", "", map[string]any{"username": "sysadmin", "password": "password8"})
	sysToken, _ := body["token"].(string)
	_, body = post(t, h.ts, "/api/v1/auth/login", "", map[string]any{"username": "tenantadmin", "password": "password8"})
	tenantToken, _ := body["token"].(string)
	require.NotEmpty(t, sysToken)
	require.NotEmpty(t, tenantToken)

	// 后台管理员：系统设置可读，平台用户管理 403
	sc, _ := get(t, h.ts, "/api/v1/admin/system/settings", sysToken)
	assert.Equal(t, 200, sc)
	sc, _ = get(t, h.ts, "/api/v1/admin/platform/users", sysToken)
	assert.Equal(t, 403, sc)

	// 平台管理员：用户管理可读，系统设置 403
	sc, _ = get(t, h.ts, "/api/v1/admin/platform/users", tenantToken)
	assert.Equal(t, 200, sc)
	sc, _ = get(t, h.ts, "/api/v1/admin/system/settings", tenantToken)
	assert.Equal(t, 403, sc)

	// P1：功能开关仅后台管理员；业务审计仅平台管理员
	sc, _ = get(t, h.ts, "/api/v1/admin/system/feature-flags", sysToken)
	assert.Equal(t, 200, sc)
	sc, _ = get(t, h.ts, "/api/v1/admin/system/feature-flags", tenantToken)
	assert.Equal(t, 403, sc)
	sc, _ = get(t, h.ts, "/api/v1/admin/platform/audit-logs", tenantToken)
	assert.Equal(t, 200, sc)
	sc, _ = get(t, h.ts, "/api/v1/admin/platform/audit-logs", sysToken)
	assert.Equal(t, 403, sc)
}
