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
	seedAdmin(t, h, "opsviewer", "password8", model.UserRoleOpsViewer)

	_, body := post(t, h.ts, "/api/v1/auth/login", "", map[string]any{"username": "sysadmin", "password": "password8"})
	sysToken, _ := body["token"].(string)
	_, body = post(t, h.ts, "/api/v1/auth/login", "", map[string]any{"username": "tenantadmin", "password": "password8"})
	tenantToken, _ := body["token"].(string)
	_, body = post(t, h.ts, "/api/v1/auth/login", "", map[string]any{"username": "opsviewer", "password": "password8"})
	opsToken, _ := body["token"].(string)
	assert.InDelta(t, float64(model.UserRoleOpsViewer), body["role"], 0, "登录响应携带运维员工角色")
	require.NotEmpty(t, sysToken)
	require.NotEmpty(t, tenantToken)
	require.NotEmpty(t, opsToken)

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

	// P3 运维员工只读：后台读接口 200，写接口 403；平台/业务管理 403
	sc, _ = get(t, h.ts, "/api/v1/admin/system/settings", opsToken)
	assert.Equal(t, 200, sc)
	sc, _ = get(t, h.ts, "/api/v1/admin/system/feature-flags", opsToken)
	assert.Equal(t, 200, sc)
	sc, _ = patch(t, h.ts, "/api/v1/admin/system/feature-flags", opsToken, map[string]any{
		"flags": map[string]bool{"file_preview": false},
	})
	assert.Equal(t, 403, sc)
	sc, _ = get(t, h.ts, "/api/v1/admin/platform/users", opsToken)
	assert.Equal(t, 403, sc)
	sc, _ = get(t, h.ts, "/api/v1/admin/users", opsToken)
	assert.Equal(t, 403, sc, "旧管理接口不向运维员工开放")

	// P0 权限矩阵：旧 /admin/* 兼容路径不得跨角色越权。
	sc, _ = get(t, h.ts, "/api/v1/admin/users", sysToken)
	assert.Equal(t, 403, sc, "后台管理员不得通过旧路径管理平台用户")
	sc, _ = get(t, h.ts, "/api/v1/admin/model-services", sysToken)
	assert.Equal(t, 403, sc, "后台管理员不得通过旧路径管理模型服务")
	sc, _ = get(t, h.ts, "/api/v1/admin/feedbacks", sysToken)
	assert.Equal(t, 403, sc, "后台管理员不得通过旧路径读取反馈正文")
	sc, _ = get(t, h.ts, "/api/v1/admin/audit-logs", tenantToken)
	assert.Equal(t, 403, sc, "平台管理员不得通过旧路径读取全量系统审计")
	sc, _ = get(t, h.ts, "/api/v1/admin/settings", tenantToken)
	assert.Equal(t, 403, sc, "平台管理员不得通过旧路径修改/读取系统设置")
	sc, _ = get(t, h.ts, "/api/v1/admin/users", tenantToken)
	assert.Equal(t, 200, sc, "平台管理员可继续使用旧用户管理路径")
}
