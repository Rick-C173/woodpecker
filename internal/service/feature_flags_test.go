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

// fakeFeatureFlagStore 功能开关内存存储。
type fakeFeatureFlagStore struct {
	rows map[string]model.FeatureFlag
}

func newFakeFeatureFlagStore() *fakeFeatureFlagStore {
	return &fakeFeatureFlagStore{rows: map[string]model.FeatureFlag{}}
}

func (f *fakeFeatureFlagStore) List(_ context.Context) ([]model.FeatureFlag, error) {
	out := make([]model.FeatureFlag, 0, len(f.rows))
	for _, r := range f.rows {
		out = append(out, r)
	}
	return out, nil
}

func (f *fakeFeatureFlagStore) Upsert(_ context.Context, key string, enabled bool, updatedBy int64) error {
	f.rows[key] = model.FeatureFlag{Key: key, Enabled: enabled, UpdatedBy: &updatedBy}
	return nil
}

func TestFeatureFlagDefaultsAndUpdate(t *testing.T) {
	env := testutil.NewTestEnv(t, nil)
	store := newFakeFeatureFlagStore()
	svc := service.NewFeatureFlagService(store, env.AuditSvc)
	ctx := context.Background()

	// 缺省回退内置默认：自助注册默认关闭、文件预览默认开启
	assert.False(t, svc.Enabled(ctx, service.FeatureSelfRegister))
	assert.True(t, svc.Enabled(ctx, service.FeatureFilePreview))

	items, err := svc.List(ctx)
	require.NoError(t, err)
	require.Len(t, items, 7, "全部内置开关都返回")

	// 未知 key 拒绝
	err = svc.Update(ctx, 1, map[string]bool{"not_a_flag": true}, "ip")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)

	// 开启自助注册：写入 + 读回 + 审计
	require.NoError(t, svc.Update(ctx, 1, map[string]bool{service.FeatureSelfRegister: true}, "ip"))
	assert.True(t, svc.Enabled(ctx, service.FeatureSelfRegister))
	assert.Equal(t, 1, env.Audit.CountAction("feature_flag.update"))
}
