package worker

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func realDefaultQueueNotFoundErr(t *testing.T) error {
	t.Helper()
	mr := miniredis.RunT(t)
	inspector := asynq.NewInspector(asynq.RedisClientOpt{Addr: mr.Addr()})
	t.Cleanup(func() { _ = inspector.Close() })
	_, err := inspector.GetQueueInfo("default")
	require.Error(t, err, "全新 miniredis 未建队列时 GetQueueInfo 应报错")
	require.Equal(t, "NOT_FOUND: queue \"default\" does not exist", err.Error())
	return err
}

func TestIsQueueNotFoundErrClassification(t *testing.T) {
	realNF := realDefaultQueueNotFoundErr(t)
	assert.True(t, isQueueNotFoundErr(realNF), "真实 asynq GetQueueInfo 的 NOT_FOUND 必须识别")
	assert.True(t, isQueueNotFoundErr(fmt.Errorf("wrap: %w", realNF)), "fmt.Errorf 包装链仍应识别内层 NOT_FOUND")
	assert.True(t, isQueueNotFoundErr(asynq.ErrQueueNotFound), "公开哨兵 ErrQueueNotFound 兼容识别")
	assert.True(t, isQueueNotFoundErr(fmt.Errorf("wrapped: %w", asynq.ErrQueueNotFound)), "包装后的公开哨兵识别")

	notQueueNotFound := []error{
		nil,
		errors.New(`UNKNOWN: dial tcp 127.0.0.1:6379: connect: connection refused`),
		errors.New("UNKNOWN: i/o timeout"),
		context.DeadlineExceeded,
		context.Canceled,
		errors.New(`NOT_FOUND: cannot find task with id=123 in queue "default"`), // 任务不存在而非队列不存在
		errors.New(`UNKNOWN: queue "default" does not exist`),                    // 缺少 NOT_FOUND 码前缀
		errors.New(`NOT_FOUND: table does not exist`),                            // 非队列语义
		errors.New(`NOT_FOUND: queue "default" is invalid`),                      // 非 does not exist 结尾
		&net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")},
	}
	for _, e := range notQueueNotFound {
		assert.False(t, isQueueNotFoundErr(e), "不得把真实错误/其它 NOT_FOUND 误判为空队列: %v", e)
	}
}

func TestCollectQueueOnceEmptyRedisFirstRoundSucceeds(t *testing.T) {
	mr := miniredis.RunT(t) // 完全空的 Redis：没有任何 asynq key、default 队列从未创建
	inspector := asynq.NewInspector(asynq.RedisClientOpt{Addr: mr.Addr()})
	t.Cleanup(func() { _ = inspector.Close() })

	now := time.Unix(1799000000, 0)
	collectQueueOnce(context.Background(), inspector, func() time.Time { return now })

	assert.InDelta(t, now.Unix(), queueTS(t), 0, "空 Redis NOT_FOUND 首轮采集成功，新鲜度时间戳刷新为当前 Unix 时间戳（非 0）")
	for _, st := range []string{"pending", "active", "scheduled", "retry", "archived"} {
		assert.InDelta(t, 0, queueGauge(t, st), 0, "空队列 state=%s 必须为 0", st)
	}
	assert.InDelta(t, 0, readGaugeMetric(t, "woodpecker_workers_online"), 0, "无在线 server 时 workers_online=0")

	// 持续空闲但健康时，新鲜度时间戳随周期成功采集持续推进（time() - ts > 60 不成立，告警不误报）。
	var cur atomic.Int64
	cur.Store(now.Unix())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		runQueueMetricsLoop(ctx, inspector, 10*time.Millisecond, func() time.Time {
			return time.Unix(cur.Load(), 0)
		})
	}()
	targetTS := now.Add(90 * time.Second).Unix()
	cur.Store(targetTS)
	require.Eventually(t, func() bool {
		return queueTS(t) == float64(targetTS)
	}, 2*time.Second, 5*time.Millisecond, "持续空闲 90s 时新鲜度时间戳仍随成功采集推进")
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("loop 未随 ctx 退出")
	}
	assert.InDelta(t, 0, queueGauge(t, "pending"), 0, "全程 pending 保持 0")
}

func queueTS(t *testing.T) float64 {
	return readGaugeMetric(t, "woodpecker_queue_metrics_last_success_timestamp_seconds")
}

func TestCollectQueueOnceRealFailuresDoNotRefreshTimestamp(t *testing.T) {
	notFoundErr := realDefaultQueueNotFoundErr(t)
	t0 := time.Unix(1799100000, 0)

	// 先建立一轮非零基准快照（pending=5, workers_online=2, ts=t0）。
	insp := &fakeQMetricsInspector{}
	insp.set(&asynq.QueueInfo{Pending: 5, Active: 1}, nil, []*asynq.ServerInfo{{ID: "w1"}, {ID: "w2"}}, nil)
	collectQueueOnce(context.Background(), insp, func() time.Time { return t0 })
	require.InDelta(t, t0.Unix(), queueTS(t), 0)
	require.InDelta(t, 5, queueGauge(t, "pending"), 0)

	t1 := t0.Add(10 * time.Minute)
	cases := []struct {
		name   string
		info   *asynq.QueueInfo
		infoEr error
		srvs   []*asynq.ServerInfo
		srvErr error
	}{
		{
			name:   "real_connection_refused",
			infoEr: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connect: connection refused")},
		},
		{
			name:   "asynq_unknown_prefix_wrap_error",
			infoEr: errors.New("UNKNOWN: dial tcp 127.0.0.1:6379: i/o timeout"),
		},
		{
			name:   "ctx_deadline_timeout",
			infoEr: context.DeadlineExceeded,
		},
		{
			name:   "task_not_found_is_not_queue_not_found",
			infoEr: errors.New(`NOT_FOUND: cannot find task with id=abc in queue "default"`),
		},
		{
			name:   "not_found_queue_but_servers_query_fails",
			infoEr: notFoundErr, // GetQueueInfo 空队列不算失败，但同周期 Servers() 真实失败必须整轮判失败
			srvErr: errors.New("redis read timeout"),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			insp.set(tc.info, tc.infoEr, tc.srvs, tc.srvErr)
			collectQueueOnce(context.Background(), insp, func() time.Time { return t1 })
			assert.InDelta(t, t0.Unix(), queueTS(t), 0, "故障期间新鲜度时间戳必须严格保持失败前的 t0 不前进")
			assert.InDelta(t, 5, queueGauge(t, "pending"), 0, "故障期间队列 gauge 保留旧值不置 0")
			assert.InDelta(t, 2, readGaugeMetric(t, "woodpecker_workers_online"), 0, "故障期间 workers_online 保持旧值")
		})
	}
}

func TestCollectQueueOnceNotFoundFailureThenRecoveryRefreshes(t *testing.T) {
	mr1 := miniredis.RunT(t)
	opt := asynq.RedisClientOpt{Addr: mr1.Addr()}
	cli1 := asynq.NewClient(opt)
	t.Cleanup(func() { _ = cli1.Close() })
	inspector := asynq.NewInspector(opt)
	t.Cleanup(func() { _ = inspector.Close() })
	ctx := context.Background()

	// 初始入队 2 个任务使 default 队列存在且非空。
	for i := 0; i < 2; i++ {
		_, err := cli1.EnqueueContext(ctx, asynq.NewTask("noop", []byte(`{}`)))
		require.NoError(t, err)
	}
	t1 := time.Unix(1799200000, 0)
	collectQueueOnce(ctx, inspector, func() time.Time { return t1 })
	require.InDelta(t, 2, queueGauge(t, "pending"), 0)
	require.InDelta(t, t1.Unix(), queueTS(t), 0)

	// 1) 真实 Redis 故障（关闭 Redis 监听）：时间戳与旧 gauge 保持 t1。
	addr := mr1.Addr()
	mr1.Close()
	t2 := t1.Add(2 * time.Minute)
	collectQueueOnce(ctx, inspector, func() time.Time { return t2 })
	assert.InDelta(t, t1.Unix(), queueTS(t), 0, "真实 Redis 故障期间不刷新时间戳")
	assert.InDelta(t, 2, queueGauge(t, "pending"), 0, "真实 Redis 故障期间不把旧 pending 置 0")

	// 2) 在同一端口重启一个全新空的 Redis（模拟重启后丢数据、default 队列未创建的恢复窗口）。
	mr2 := miniredis.NewMiniRedis()
	require.NoError(t, mr2.StartAddr(addr))
	t.Cleanup(mr2.Close)

	t3 := t1.Add(3 * time.Minute)
	collectQueueOnce(ctx, inspector, func() time.Time { return t3 })
	assert.InDelta(t, t3.Unix(), queueTS(t), 0, "恢复后空队列（NOT_FOUND）下一轮成功采集刷新新鲜度时间戳")
	for _, st := range []string{"pending", "active", "scheduled", "retry", "archived"} {
		assert.InDelta(t, 0, queueGauge(t, st), 0, "恢复后空队列五状态归零: %s", st)
	}

	// 3) 恢复后队列再次出现任务，正常非零采集不受影响（使用新 client 避免旧连接池状态）。
	cli2 := asynq.NewClient(asynq.RedisClientOpt{Addr: addr})
	defer func() { _ = cli2.Close() }()
	_, err := cli2.EnqueueContext(ctx, asynq.NewTask("noop", []byte(`{}`)))
	require.NoError(t, err)
	t4 := t1.Add(4 * time.Minute)
	collectQueueOnce(ctx, inspector, func() time.Time { return t4 })
	assert.InDelta(t, 1, queueGauge(t, "pending"), 0)
	assert.InDelta(t, t4.Unix(), queueTS(t), 0)
}
