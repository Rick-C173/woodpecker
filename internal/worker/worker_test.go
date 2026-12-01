package worker_test

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/worker"
)

// TestClientRedisAuthAndDB REDIS_PASSWORD / REDIS_DB 透传到 asynq 客户端：密码须与服务端一致，
// 任务写入指定逻辑库——API 侧入队与 worker 侧消费必须同库，否则任务永远不被消费。
func TestClientRedisAuthAndDB(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	mr := miniredis.RunT(t)
	mr.RequireAuth("s3cret")

	authed := worker.NewClient(mr.Addr(), "s3cret", 2)
	t.Cleanup(func() { _ = authed.Close() })
	require.NoError(t, authed.EnqueueIngest(ctx, 42))
	assert.NotEmpty(t, mr.DB(2).Keys(), "任务应写入 REDIS_DB 指定的库")
	assert.Empty(t, mr.Keys(), "缺省库 0 不应出现任务")

	// 密码不匹配（漏配或配错）：入队即失败，不会静默写到别处
	noauth := worker.NewClient(mr.Addr(), "", 2)
	t.Cleanup(func() { _ = noauth.Close() })
	assert.Error(t, noauth.EnqueueIngest(ctx, 43))
}
