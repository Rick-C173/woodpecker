package service_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
	"woodpecker/internal/service"
	"woodpecker/internal/testutil"
)

func newBootstrapEnv(t *testing.T, cfg service.BootstrapConfig) (*testutil.FakeUserRepo, *service.BootstrapService) {
	t.Helper()
	env := testutil.NewTestEnv(t, nil)
	svc := service.NewBootstrapService(env.Users, env.AuditSvc, cfg)
	return env.Users, svc
}

func TestBootstrapEnvCreatesTwoAdmins(t *testing.T) {
	users, svc := newBootstrapEnv(t, service.BootstrapConfig{
		Mode: "env",
		SysAdmin: service.BootstrapAccount{
			Username: "ops", Email: "ops@example.com", Password: "password8",
		},
		TenantAdmin: service.BootstrapAccount{
			Username: "tenant", Email: "tenant@example.com", Password: "password8",
		},
		ForcePasswordChange: true,
	})
	st, err := svc.Status(context.Background())
	require.NoError(t, err)
	assert.True(t, st.NeedsSetup)

	require.NoError(t, svc.EnsureFromEnv(context.Background()))
	ops := users.Snapshot("ops")
	tenant := users.Snapshot("tenant")
	require.NotNil(t, ops)
	require.NotNil(t, tenant)
	assert.Equal(t, model.UserRoleSysAdmin, ops.AdminRole)
	assert.Equal(t, model.UserRoleTenantAdmin, tenant.AdminRole)
	assert.True(t, ops.MustChangePassword)
	assert.True(t, tenant.MustChangePassword)

	st, err = svc.Status(context.Background())
	require.NoError(t, err)
	assert.False(t, st.NeedsSetup)
	assert.Equal(t, int64(1), st.SysAdminCount)
	assert.Equal(t, int64(1), st.TenantAdminCount)

	// 幂等：再次执行不覆盖/不重复
	require.NoError(t, svc.EnsureFromEnv(context.Background()))
	n, err := users.Count(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(2), n)
}

// TestBootstrapRejectsPlaceholderPassword 生产模板的占位密码（CHANGE_ME_*）不能用来创建管理员：
// env 与 web 两条创建路径都拒绝，且不落库。
func TestBootstrapRejectsPlaceholderPassword(t *testing.T) {
	ctx := context.Background()
	const placeholder = "CHANGE_ME_strong_sysadmin_password"

	// env 模式
	users, svc := newBootstrapEnv(t, service.BootstrapConfig{
		Mode: "env",
		SysAdmin: service.BootstrapAccount{
			Username: "ops", Email: "ops@example.com", Password: placeholder,
		},
		TenantAdmin: service.BootstrapAccount{
			Username: "tenant", Email: "tenant@example.com", Password: "password8",
		},
	})
	err := svc.EnsureFromEnv(ctx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "CHANGE_ME")
	assert.Nil(t, users.Snapshot("ops"), "占位密码不得创建后台管理员")
	assert.Nil(t, users.Snapshot("tenant"), "同批账号整体不落库")

	// web 模式
	users, svc = newBootstrapEnv(t, service.BootstrapConfig{Mode: "web", Token: "setup-token-0123456789"})
	err = svc.BootstrapWeb(ctx, "setup-token-0123456789",
		service.BootstrapAccount{Username: "ops", Password: "change_me_strong_sysadmin_password"},
		service.BootstrapAccount{Username: "tenant", Password: "password8"}, "ip")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "CHANGE_ME")
	assert.Nil(t, users.Snapshot("ops"))
	assert.Nil(t, users.Snapshot("tenant"))
}

func TestBootstrapEnvCreatesMissingRoleOnly(t *testing.T) {
	users, svc := newBootstrapEnv(t, service.BootstrapConfig{
		Mode: "env",
		SysAdmin: service.BootstrapAccount{
			Username: "ops2", Email: "ops2@example.com", Password: "password8",
		},
		TenantAdmin: service.BootstrapAccount{
			Username: "tenant2", Email: "tenant2@example.com", Password: "password8",
		},
	})
	require.NoError(t, users.Create(context.Background(), &model.User{
		Username: "existing", PasswordHash: "x", AdminRole: model.UserRoleSysAdmin,
		IsAdmin: true, Status: model.UserStatusActive,
	}))
	require.NoError(t, svc.EnsureFromEnv(context.Background()))
	assert.NotNil(t, users.Snapshot("tenant2"))
	assert.Nil(t, users.Snapshot("ops2"), "已有 sysadmin 时不重复创建")
}

func TestBootstrapEnvEmptyDatabaseRequiresBothAccounts(t *testing.T) {
	cases := []struct {
		name string
		cfg  service.BootstrapConfig
		want string
	}{
		{
			name: "全部未配置",
			cfg:  service.BootstrapConfig{Mode: "env"},
			want: "BOOTSTRAP_SYSADMIN_USERNAME/PASSWORD",
		},
		{
			name: "只配置后台管理员",
			cfg: service.BootstrapConfig{
				Mode:     "env",
				SysAdmin: service.BootstrapAccount{Username: "ops", Password: "password8"},
			},
			want: "BOOTSTRAP_TENANT_ADMIN_USERNAME/PASSWORD",
		},
		{
			name: "账号只填一半",
			cfg: service.BootstrapConfig{
				Mode:        "env",
				SysAdmin:    service.BootstrapAccount{Username: "ops"},
				TenantAdmin: service.BootstrapAccount{Username: "tenant", Password: "password8"},
			},
			want: "配置不完整",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			users, svc := newBootstrapEnv(t, tc.cfg)
			err := svc.EnsureFromEnv(context.Background())
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
			n, countErr := users.Count(context.Background())
			require.NoError(t, countErr)
			assert.Zero(t, n, "校验失败不得创建部分管理员")
		})
	}
}

func TestBootstrapEnvExistingUsersWithoutMissingAccountSkips(t *testing.T) {
	users, svc := newBootstrapEnv(t, service.BootstrapConfig{Mode: "env"})
	require.NoError(t, users.Create(context.Background(), &model.User{
		Username: "existing", PasswordHash: "x", AdminRole: model.UserRoleSysAdmin,
		IsAdmin: true, Status: model.UserStatusActive,
	}))

	// 已有用户、缺少 tenant_admin，但完全未配置引导账号：告警跳过，不阻断升级启动。
	require.NoError(t, svc.EnsureFromEnv(context.Background()))
	n, err := users.Count(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
}

func TestBootstrapWeb(t *testing.T) {
	users, svc := newBootstrapEnv(t, service.BootstrapConfig{
		Mode:  "web",
		Token: "bootstrap-token-123456",
	})
	ctx := context.Background()

	sys := service.BootstrapAccount{Username: "ops", Password: "password8"}
	tenant := service.BootstrapAccount{Username: "tenant", Password: "password8"}

	// token 错误 → 403
	err := svc.BootstrapWeb(ctx, "wrong-token", sys, tenant, "ip")
	assert.Equal(t, service.CodeForbidden, svcErr(t, err).Code)

	// 正确 token → 两账号创建
	require.NoError(t, svc.BootstrapWeb(ctx, "bootstrap-token-123456", sys, tenant, "ip"))
	assert.Equal(t, model.UserRoleSysAdmin, users.Snapshot("ops").AdminRole)
	assert.Equal(t, model.UserRoleTenantAdmin, users.Snapshot("tenant").AdminRole)

	// 已初始化后再调用 → 403
	err = svc.BootstrapWeb(ctx, "bootstrap-token-123456",
		service.BootstrapAccount{Username: "ops2", Password: "password8"},
		service.BootstrapAccount{Username: "tenant2", Password: "password8"}, "ip")
	assert.Equal(t, service.CodeForbidden, svcErr(t, err).Code)
}

func TestBootstrapWebDisabledAndSameUsername(t *testing.T) {
	_, envSvc := newBootstrapEnv(t, service.BootstrapConfig{Mode: "env"})
	err := envSvc.BootstrapWeb(context.Background(), "x",
		service.BootstrapAccount{Username: "a", Password: "password8"},
		service.BootstrapAccount{Username: "b", Password: "password8"}, "ip")
	assert.Equal(t, service.CodeForbidden, svcErr(t, err).Code)

	_, webSvc := newBootstrapEnv(t, service.BootstrapConfig{Mode: "web", Token: "bootstrap-token-123456"})
	err = webSvc.BootstrapWeb(context.Background(), "bootstrap-token-123456",
		service.BootstrapAccount{Username: "same", Password: "password8"},
		service.BootstrapAccount{Username: "same", Password: "password8"}, "ip")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
}
