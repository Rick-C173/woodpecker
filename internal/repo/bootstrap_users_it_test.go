//go:build integration

package repo

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
)

// 真库验证 CreateUsersIfEmpty：并发多批不同账号只有一个批次能写入；库非空后不再写入。
// 本地 SQLite 与 CI PostgreSQL（advisory lock 串行）都会执行本测试。
func TestCreateUsersIfEmptyAtomicIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	r := NewUserRepo(itDB)

	const n = 10
	start := make(chan struct{})
	var okCount atomic.Int32
	var errCount atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			pair := []*model.User{
				{Username: fmt.Sprintf("bsys%d", i), PasswordHash: "x", Status: model.UserStatusActive},
				{Username: fmt.Sprintf("btenant%d", i), PasswordHash: "x", Status: model.UserStatusActive},
			}
			created, err := r.CreateUsersIfEmpty(ctx, pair)
			if err != nil {
				errCount.Add(1)
				return
			}
			if created {
				okCount.Add(1)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	assert.EqualValues(t, 1, okCount.Load(), "恰好一个并发批次成功创建")
	assert.Zero(t, errCount.Load(), "非获胜批次应正常返回 created=false 而不是报错")
	total, err := r.Count(ctx)
	require.NoError(t, err)
	assert.EqualValues(t, 2, total, "库中最终只有获胜批次的两个账号")

	// 库非空时再次调用直接拒绝
	created, err := r.CreateUsersIfEmpty(ctx, []*model.User{
		{Username: "late_user", PasswordHash: "x", Status: model.UserStatusActive},
	})
	require.NoError(t, err)
	assert.False(t, created)
}
