package service_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/httpx"
	"woodpecker/internal/model"
	"woodpecker/internal/service"
	"woodpecker/internal/testutil"
)

type hookUserRepo struct {
	service.UserRepo
	getByID       func(ctx context.Context, id int64) (*model.User, error)
	getByUsername func(ctx context.Context, name string) (*model.User, error)
}

func (w *hookUserRepo) GetByID(ctx context.Context, id int64) (*model.User, error) {
	if w.getByID != nil {
		return w.getByID(ctx, id)
	}
	return w.UserRepo.GetByID(ctx, id)
}

func (w *hookUserRepo) GetByUsername(ctx context.Context, name string) (*model.User, error) {
	if w.getByUsername != nil {
		return w.getByUsername(ctx, name)
	}
	return w.UserRepo.GetByUsername(ctx, name)
}

// TestChangePasswordLosesToConcurrentAdminReset 改密读快照后、写回前管理员已重置密码：
// 旧快照改密不得覆盖新初始密码，也不得签发带同版本号的有效 JWT。
func TestChangePasswordLosesToConcurrentAdminReset(t *testing.T) {
	env := testutil.NewTestEnv(t, nil)
	ctx := context.Background()
	admin := env.SeedUser(t, "root", "rootpass99", true)
	alice := env.SeedUser(t, "alice", "oldpass99", false)

	adminSvc := service.NewUserAdminService(env.Users, env.AuditSvc)
	var resetPw string
	fired := &atomic.Bool{}
	w := &hookUserRepo{UserRepo: env.Users, getByID: func(ctx context.Context, id int64) (*model.User, error) {
		u, err := env.Users.GetByID(ctx, id)
		if err == nil && id == alice.ID && fired.CompareAndSwap(false, true) {
			pw, rerr := adminSvc.ResetPassword(ctx, admin.ID, alice.ID, "ip")
			if rerr != nil {
				return nil, rerr
			}
			resetPw = pw
		}
		return u, err
	}}
	authSvc := service.NewAuthService(w, env.Settings, env.AuditSvc, env.Issuer)

	res, changeErr := authSvc.ChangePassword(ctx, alice.ID, "oldpass99", "AttackerChosen999", "ip")
	require.Error(t, changeErr, "管理员重置已先落库时，并发旧改密必须失败")
	var se *service.ServiceError
	require.ErrorAs(t, changeErr, &se)
	assert.Equal(t, service.CodeAuthStaleToken, se.Code)
	assert.Nil(t, res)

	require.NotEmpty(t, resetPw, "管理员重置应已执行")
	_, loginResetErr := authSvc.Login(ctx, "alice", resetPw, "ip")
	require.NoError(t, loginResetErr, "管理员刚下发的重置密码必须能登录，不能被旧快照覆盖")
	_, loginAttackErr := authSvc.Login(ctx, "alice", "AttackerChosen999", "ip")
	require.Error(t, loginAttackErr, "攻击者并发提交的密码不得生效")

	got, err := env.Users.GetByID(ctx, alice.ID)
	require.NoError(t, err)
	assert.True(t, got.MustChangePassword, "管理员重置后的强制改密标记不得被覆盖为 false")
}

// TestResetPasswordDoesNotRevertConcurrentDisable ResetPassword 不得整行 Save 旧快照把并发禁用改回启用。
func TestResetPasswordDoesNotRevertConcurrentDisable(t *testing.T) {
	env := testutil.NewTestEnv(t, nil)
	ctx := context.Background()
	adminA := env.SeedUser(t, "rootA", "rootpass99", true)
	adminB := env.SeedUser(t, "rootB", "rootpass99", true)
	alice := env.SeedUser(t, "alice", "oldpass99", false)

	otherAdminSvc := service.NewUserAdminService(env.Users, env.AuditSvc)
	fired := &atomic.Bool{}
	w := &hookUserRepo{UserRepo: env.Users, getByID: func(ctx context.Context, id int64) (*model.User, error) {
		u, err := env.Users.GetByID(ctx, id)
		if err == nil && id == alice.ID && fired.CompareAndSwap(false, true) {
			if serr := otherAdminSvc.SetStatus(ctx, adminB.ID, alice.ID, true, "ip"); serr != nil {
				return nil, serr
			}
		}
		return u, err
	}}
	resetSvc := service.NewUserAdminService(w, env.AuditSvc)
	_, resetErr := resetSvc.ResetPassword(ctx, adminA.ID, alice.ID, "ip")
	require.Error(t, resetErr, "重置期间账号已被禁用并 bump 版本，条件写应拒绝覆盖")

	got, err := env.Users.GetByID(ctx, alice.ID)
	require.NoError(t, err)
	assert.Equal(t, model.UserStatusDisabled, got.Status, "ResetPassword 不得把并发提交的禁用状态回滚为启用")
}

// TestConcurrentChangePasswordSingleWinner 同一旧密码并发改密：CAS 下只能有一个请求成功并签发对应版本 JWT。
func TestConcurrentChangePasswordSingleWinner(t *testing.T) {
	env := testutil.NewTestEnv(t, nil)
	ctx := context.Background()
	alice := env.SeedUser(t, "alice", "password8", false)

	const n = 8
	arrived := &atomic.Int32{}
	release := make(chan struct{})
	w := &hookUserRepo{UserRepo: env.Users, getByID: func(ctx context.Context, id int64) (*model.User, error) {
		u, err := env.Users.GetByID(ctx, id)
		if err == nil && id == alice.ID {
			if arrived.Add(1) == n {
				close(release)
			}
			select {
			case <-release:
			case <-time.After(2 * time.Second):
			}
		}
		return u, err
	}}
	authSvc := service.NewAuthService(w, env.Settings, env.AuditSvc, env.Issuer)

	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, errs[idx] = authSvc.ChangePassword(ctx, alice.ID, "password8", "newpass999", "ip")
		}(i)
	}
	wg.Wait()

	okCount := 0
	for i := 0; i < n; i++ {
		if errs[i] == nil {
			okCount++
		} else {
			var se *service.ServiceError
			require.ErrorAs(t, errs[i], &se)
			assert.Equal(t, service.CodeAuthStaleToken, se.Code)
		}
	}
	assert.Equal(t, 1, okCount, "并发改密只能有一个 CAS 成功者，其余必须因凭证版本变化失败")

	got, err := env.Users.GetByID(ctx, alice.ID)
	require.NoError(t, err)
	assert.Equal(t, alice.TokenVersion+1, got.TokenVersion)
}

// TestConcurrentLoginFailuresCountedAtomically 并发错误密码不得在慢哈希窗口内互相覆盖计数导致绕过锁定。
func TestConcurrentLoginFailuresCountedAtomically(t *testing.T) {
	env := testutil.NewTestEnv(t, nil)
	ctx := context.Background()
	alice := env.SeedUser(t, "alice", "password8", false)

	const n = 20
	arrived := &atomic.Int32{}
	release := make(chan struct{})
	w := &hookUserRepo{UserRepo: env.Users, getByUsername: func(ctx context.Context, name string) (*model.User, error) {
		u, err := env.Users.GetByUsername(ctx, name)
		if err == nil && u != nil && u.ID == alice.ID {
			if arrived.Add(1) == n {
				close(release)
			}
			select {
			case <-release:
			case <-time.After(2 * time.Second):
			}
		}
		return u, err
	}}
	authSvc := service.NewAuthService(w, env.Settings, env.AuditSvc, env.Issuer)

	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = authSvc.Login(ctx, "alice", "wrong-password", "ip")
		}()
	}
	wg.Wait()

	got, err := env.Users.GetByID(ctx, alice.ID)
	require.NoError(t, err)
	assert.Equal(t, n, got.FailedAttempts, "20 次并发密码错误必须累计为 20，不能丢计数停在 1")
	require.NotNil(t, got.LockedUntil, "失败次数远超阈值 5 后必须处于锁定状态")
}

func TestSetAdminDemoteAlreadyDisabledAdminAllowed(t *testing.T) {
	env := testutil.NewTestEnv(t, nil)
	ctx := context.Background()
	actor := env.SeedUser(t, "root", "rootpass99", true)
	_, bUser, err := env.AdminSvc.Create(ctx, actor.ID, "tenantB", "password8", true, "ip")
	require.NoError(t, err)
	// 与 actor 同属可计入保护集合的角色：禁用 B 后仍剩 1 名活跃管理员，可正常禁用；随后撤 B 的角色也不影响 A。
	bUser.AdminRole = model.UserRoleSysAdmin
	bUser.IsAdmin = true
	require.NoError(t, env.Users.Save(ctx, bUser))
	require.NoError(t, env.AdminSvc.SetStatus(ctx, actor.ID, bUser.ID, true, "ip"))

	require.NoError(t, env.AdminSvc.SetAdmin(ctx, actor.ID, bUser.ID, false, "ip"),
		"已禁用账号不再计入活跃管理员，撤销其管理员角色不应触发最后一名活跃管理员保护")
	got, err := env.Users.GetByID(ctx, bUser.ID)
	require.NoError(t, err)
	assert.Equal(t, model.UserRoleUser, got.EffectiveAdminRole())
	assert.Equal(t, model.UserStatusDisabled, got.Status)
}

func TestLocalUserAuthSourceDefaultOne(t *testing.T) {
	env := testutil.NewTestEnv(t, nil)
	ctx := context.Background()

	_, err := env.AuthSvc.Register(ctx, "reguser", "password8", "ip")
	require.NoError(t, err)
	u, err := env.Users.GetByID(ctx, env.Users.Snapshot("reguser").ID)
	require.NoError(t, err)
	assert.Equal(t, model.AuthSourceLocal, u.AuthSource, "自助注册本地账号 auth_source 应为 1 而非 0")

	_, adminUserModel, err := env.AdminSvc.Create(ctx, u.ID, "adminmade", "password8", false, "ip")
	require.NoError(t, err)
	assert.Equal(t, model.AuthSourceLocal, adminUserModel.AuthSource, "管理员创建本地账号 auth_source 应为 1 而非 0")
}

type tokenHashErrRepo struct {
	service.APITokenRepo
	err error
}

func (w *tokenHashErrRepo) GetByHash(context.Context, string) (*model.APIToken, error) {
	return nil, w.err
}

func TestStoreErrorsAreNot401CredentialErrors(t *testing.T) {
	env := testutil.NewTestEnv(t, nil)
	ctx := context.Background()

	w := &hookUserRepo{UserRepo: env.Users, getByUsername: func(context.Context, string) (*model.User, error) {
		return nil, errors.New("postgres connection refused")
	}}
	authSvc := service.NewAuthService(w, env.Settings, env.AuditSvc, env.Issuer)
	_, err := authSvc.Login(ctx, "someone", "password8", "ip")
	var se *service.ServiceError
	require.ErrorAs(t, err, &se)
	assert.Equal(t, httpx.CodeDBUnreachable, se.Code, "DB 故障不得伪装成 AUTH_001 密码错误")
	assert.Zero(t, env.Audit.CountAction("auth.login_failed"), "存储故障不得误记为 unknown_user 撞库审计")

	tokens := &tokenHashErrRepo{APITokenRepo: testutil.NewFakeAPITokens(), err: errors.New("query timeout")}
	tokenSvc := service.NewAPITokenService(tokens, env.AuditSvc)
	_, tokErr := tokenSvc.ValidateToken(ctx, "wpk_valid_looking")
	require.ErrorAs(t, tokErr, &se)
	assert.Equal(t, httpx.CodeDBUnreachable, se.Code, "DB 故障不得伪装成 TOK_002 token 已吊销/过期")
}
