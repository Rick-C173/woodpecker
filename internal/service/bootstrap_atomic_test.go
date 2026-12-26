package service_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/httpx"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
	"woodpecker/internal/service"
	"woodpecker/internal/testutil"
)

// 并发携带合法 token 的不同账号请求：只能有一个成功，其余必须返回 403 而非穿透创建出 4+ 个管理员。
func TestBootstrapWebConcurrentOnlyOneSucceeds(t *testing.T) {
	users, svc := newBootstrapEnv(t, service.BootstrapConfig{
		Mode: "web", Token: "setup-token-0123456789",
	})
	ctx := context.Background()

	const n = 16
	start := make(chan struct{})
	results := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			err := svc.BootstrapWeb(ctx, "setup-token-0123456789",
				service.BootstrapAccount{Username: fmt.Sprintf("sys%d", i), Password: "password8"},
				service.BootstrapAccount{Username: fmt.Sprintf("tenant%d", i), Password: "password8"},
				"127.0.0.1",
			)
			results <- err
		}(i)
	}
	close(start)
	wg.Wait()
	close(results)

	succeeded := 0
	for err := range results {
		if err == nil {
			succeeded++
			continue
		}
		var se *httpx.ServiceError
		require.ErrorAs(t, err, &se, "并发失败必须返回业务错误而非未映射的内部错误")
		assert.Equal(t, service.CodeForbidden, se.Code)
		assert.Equal(t, 403, httpx.StatusOf(se.Code))
	}
	assert.Equal(t, 1, succeeded, "一次性引导只能有一个请求成功")
	count, err := users.Count(ctx)
	require.NoError(t, err)
	assert.EqualValues(t, 2, count, "库里最终只能有两个管理员")

	st, err := svc.Status(ctx)
	require.NoError(t, err)
	assert.False(t, st.WebSetupAvailable)
	assert.False(t, st.NeedsSetup)
}

// 同一批次两个账号使用相同邮箱（含大小写差异）：事务前明确报 422，不撞 uq_users_email 唯一键。
func TestBootstrapWebRejectsDuplicateBatchEmail(t *testing.T) {
	users, svc := newBootstrapEnv(t, service.BootstrapConfig{
		Mode: "web", Token: "setup-token-0123456789",
	})
	err := svc.BootstrapWeb(context.Background(), "setup-token-0123456789",
		service.BootstrapAccount{Username: "ops", Email: "Admin@Example.com", Password: "password8"},
		service.BootstrapAccount{Username: "tenant", Email: "admin@example.com", Password: "password8"},
		"127.0.0.1",
	)
	require.Error(t, err)
	var se *httpx.ServiceError
	require.ErrorAs(t, err, &se)
	assert.Equal(t, service.CodeValidation, se.Code)
	assert.Equal(t, 422, httpx.StatusOf(se.Code))
	n, cErr := users.Count(context.Background())
	require.NoError(t, cErr)
	assert.Zero(t, n, "参数非法时不得写入任何账号")
}

// createIfEmptyErrRepo 包装 FakeUserRepo，仅覆写 CreateUsersIfEmpty 注入并发唯一冲突。
type createIfEmptyErrRepo struct {
	*testutil.FakeUserRepo
	err error
}

func (r createIfEmptyErrRepo) CreateUsersIfEmpty(context.Context, []*model.User) (bool, error) {
	return false, r.err
}

// 并发下插入撞唯一索引（如用户名被并发请求占用）：映射为 409 业务码，不再裸抛 UniqueConflictError 触发 500。
func TestBootstrapWebMapsUniqueConflictToServiceError(t *testing.T) {
	base := testutil.NewTestEnv(t, nil)
	svc := service.NewBootstrapService(
		createIfEmptyErrRepo{FakeUserRepo: base.Users, err: &repo.UniqueConflictError{Constraint: repo.UniqueUsername}},
		base.AuditSvc,
		service.BootstrapConfig{Mode: "web", Token: "setup-token-0123456789"},
	)
	err := svc.BootstrapWeb(context.Background(), "setup-token-0123456789",
		service.BootstrapAccount{Username: "ops", Password: "password8"},
		service.BootstrapAccount{Username: "tenant", Password: "password8"},
		"127.0.0.1",
	)
	require.Error(t, err)
	var se *httpx.ServiceError
	require.ErrorAs(t, err, &se)
	assert.Equal(t, service.CodeUserExists, se.Code)
	assert.Equal(t, 409, httpx.StatusOf(se.Code))
}
