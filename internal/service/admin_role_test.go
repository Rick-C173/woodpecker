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

func TestTenantAdminCannotManageSysAdmin(t *testing.T) {
	env := testutil.NewTestEnv(t, nil)
	ctx := context.Background()
	sys := env.SeedUser(t, "sys", "password8", true)
	sys.AdminRole = model.UserRoleSysAdmin
	require.NoError(t, env.Users.Save(ctx, sys))
	tenant := env.SeedUser(t, "tenant", "password8", true)
	tenant.AdminRole = model.UserRoleTenantAdmin
	require.NoError(t, env.Users.Save(ctx, tenant))

	err := env.AdminSvc.SetStatus(ctx, tenant.ID, sys.ID, true, "ip")
	assert.Equal(t, service.CodeForbidden, svcErr(t, err).Code)

	err = env.AdminSvc.SetAdmin(ctx, tenant.ID, sys.ID, false, "ip")
	assert.Equal(t, service.CodeForbidden, svcErr(t, err).Code)

	_, err = env.AdminSvc.ResetPassword(ctx, tenant.ID, sys.ID, "ip")
	assert.Equal(t, service.CodeForbidden, svcErr(t, err).Code)
}
