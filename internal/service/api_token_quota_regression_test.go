package service_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
	"woodpecker/internal/service"
	"woodpecker/internal/testutil"
)

type countBarrierTokenRepo struct {
	service.APITokenRepo
	countFn func(ctx context.Context, userID int64) (int64, error)
}

func (w *countBarrierTokenRepo) CountByUser(ctx context.Context, userID int64) (int64, error) {
	if w.countFn != nil {
		return w.countFn(ctx, userID)
	}
	return w.APITokenRepo.CountByUser(ctx, userID)
}

// TestAPITokenExpiredTokensDoNotConsumeQuota 已过期未手动吊销的 token 不能再认证，也不应永久占用 20 个有效配额。
func TestAPITokenExpiredTokensDoNotConsumeQuota(t *testing.T) {
	svc, _, _ := newTokenSvc(t)
	ctx := context.Background()
	base := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	now := base
	svc.SetClock(func() time.Time { return now })
	days := 1
	for i := 0; i < 20; i++ {
		_, err := svc.CreateWithScope(ctx, 1, "short-lived", model.TokenScopeFull, &days, "")
		require.NoError(t, err)
	}

	now = base.Add(48 * time.Hour) // 全部已过期
	_, createErr := svc.CreateWithScope(ctx, 1, "after-expiry", model.TokenScopeFull, nil, "")
	require.NoError(t, createErr, "20 个 token 全部过期后必须能立即创建新 token，无需手动逐个吊销过期记录")
}

// TestAPITokenQuotaConcurrentCreateRespectsLimit 并发创建即使都先读到未超限计数，最终有效 token 数也不得超过 20。
func TestAPITokenQuotaConcurrentCreateRespectsLimit(t *testing.T) {
	tokens := testutil.NewFakeAPITokens()
	wrapper := &countBarrierTokenRepo{APITokenRepo: tokens}
	auditSvc := service.NewAuditService(&testutil.FakeAuditRepo{})
	ctx := context.Background()
	svc := service.NewAPITokenService(wrapper, auditSvc)

	const n = 30
	arrived := &atomic.Int32{}
	release := make(chan struct{})
	wrapper.countFn = func(ctx context.Context, userID int64) (int64, error) {
		cnt, err := tokens.CountByUser(ctx, userID)
		if arrived.Add(1) == n {
			close(release)
		}
		select {
		case <-release:
		case <-time.After(300 * time.Millisecond):
		}
		return cnt, err
	}

	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, errs[idx] = svc.CreateWithScope(ctx, 7, "tok", model.TokenScopeFull, nil, "")
		}(i)
	}
	wg.Wait()

	success := 0
	limitErrs := 0
	for _, err := range errs {
		if err == nil {
			success++
			continue
		}
		var se *service.ServiceError
		require.ErrorAs(t, err, &se)
		assert.Equal(t, service.CodeTokenLimit, se.Code)
		limitErrs++
	}
	assert.Equal(t, service.MaxTokensPerUser, success, "30 路并发创建只能成功 20 个")
	assert.Equal(t, n-service.MaxTokensPerUser, limitErrs, "超出的请求必须返回 TOK_001 而非成功")

	items, err := svc.List(ctx, 7)
	require.NoError(t, err)
	assert.Len(t, items, service.MaxTokensPerUser)
}
