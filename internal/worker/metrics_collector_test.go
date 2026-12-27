package worker

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/glebarez/sqlite"
	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"woodpecker/internal/model"
)

func readGaugeMetric(t *testing.T, family string, labels ...string) float64 {
	t.Helper()
	fams, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	want := map[string]string{}
	for i := 0; i+1 < len(labels); i += 2 {
		want[labels[i]] = labels[i+1]
	}
	for _, f := range fams {
		if f.GetName() != family {
			continue
		}
		for _, m := range f.GetMetric() {
			got := map[string]string{}
			for _, l := range m.GetLabel() {
				got[l.GetName()] = l.GetValue()
			}
			match := len(got) == len(want)
			for k, v := range want {
				if got[k] != v {
					match = false
					break
				}
			}
			if match {
				if m.Gauge != nil {
					return m.GetGauge().GetValue()
				}
				return m.GetCounter().GetValue()
			}
		}
	}
	return 0
}

func queueGauge(t *testing.T, state string) float64 {
	t.Helper()
	return readGaugeMetric(t, "woodpecker_asynq_queue_tasks", "queue", "default", "state", state)
}

type fakeQMetricsInspector struct {
	mu      sync.Mutex
	info    *asynq.QueueInfo
	infoErr error
	srvs    []*asynq.ServerInfo
	srvErr  error
}

func (f *fakeQMetricsInspector) GetQueueInfo(string) (*asynq.QueueInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.info, f.infoErr
}

func (f *fakeQMetricsInspector) Servers() ([]*asynq.ServerInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.srvs, f.srvErr
}

func (f *fakeQMetricsInspector) set(info *asynq.QueueInfo, infoErr error, srvs []*asynq.ServerInfo, srvErr error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.info, f.infoErr, f.srvs, f.srvErr = info, infoErr, srvs, srvErr
}

func TestQueueCollectorFreshnessAtomicityAndWorkersOnline(t *testing.T) {
	t0 := time.Unix(1750000000, 0)
	var mu sync.Mutex
	cur := t0
	nowFn := func() time.Time { mu.Lock(); defer mu.Unlock(); return cur }
	setNow := func(v time.Time) { mu.Lock(); cur = v; mu.Unlock() }

	insp := &fakeQMetricsInspector{}
	insp.set(&asynq.QueueInfo{Pending: 7, Active: 2, Scheduled: 3, Retry: 1, Archived: 4}, nil,
		[]*asynq.ServerInfo{{ID: "w1"}, {ID: "w2"}}, nil)

	collectQueueOnce(context.Background(), insp, nowFn)
	assert.InDelta(t, 7, queueGauge(t, "pending"), 0)
	assert.InDelta(t, 2, queueGauge(t, "active"), 0)
	assert.InDelta(t, 3, queueGauge(t, "scheduled"), 0)
	assert.InDelta(t, 1, queueGauge(t, "retry"), 0)
	assert.InDelta(t, 4, queueGauge(t, "archived"), 0)
	assert.InDelta(t, 2, readGaugeMetric(t, "woodpecker_workers_online"), 0)
	assert.InDelta(t, t0.Unix(), readGaugeMetric(t, "woodpecker_queue_metrics_last_success_timestamp_seconds"), 0)

	// 1) GetQueueInfo 失败：时间戳严格不变（即使时间前进 5 分钟），队列 gauge 不伪造成 0。
	setNow(t0.Add(5 * time.Minute))
	insp.set(&asynq.QueueInfo{Pending: 999}, errors.New("redis connection refused"), nil, nil)
	collectQueueOnce(context.Background(), insp, nowFn)
	assert.InDelta(t, t0.Unix(), readGaugeMetric(t, "woodpecker_queue_metrics_last_success_timestamp_seconds"), 0, "失败时 last_success 时间戳严格停滞")
	assert.InDelta(t, 7, queueGauge(t, "pending"), 0, "失败时队列 gauge 保留旧值不置 0")

	// 2) 仅 Servers() 失败：整轮视为失败，连已成功的队列深度也不部分更新，workers_online 不刷新。
	setNow(t0.Add(6 * time.Minute))
	insp.set(&asynq.QueueInfo{Pending: 888, Active: 99}, nil, []*asynq.ServerInfo{{ID: "w1"}}, errors.New("servers timeout"))
	collectQueueOnce(context.Background(), insp, nowFn)
	assert.InDelta(t, t0.Unix(), readGaugeMetric(t, "woodpecker_queue_metrics_last_success_timestamp_seconds"), 0)
	assert.InDelta(t, 7, queueGauge(t, "pending"), 0, "同周期 Servers 失败时队列 gauge 也不部分刷新")
	assert.InDelta(t, 2, readGaugeMetric(t, "woodpecker_workers_online"), 0)

	// 3) 恢复成功：下一次采集时间戳前进到接近当前时间，数值更新。
	setNow(t0.Add(7 * time.Minute))
	insp.set(&asynq.QueueInfo{Pending: 3, Active: 1}, nil, []*asynq.ServerInfo{{ID: "w1"}}, nil)
	collectQueueOnce(context.Background(), insp, nowFn)
	assert.InDelta(t, t0.Add(7*time.Minute).Unix(), readGaugeMetric(t, "woodpecker_queue_metrics_last_success_timestamp_seconds"), 0)
	assert.InDelta(t, 3, queueGauge(t, "pending"), 0)
	assert.InDelta(t, 1, readGaugeMetric(t, "woodpecker_workers_online"), 0)
}

func TestQueueCollectorLoopExitsOnContextCancel(t *testing.T) {
	insp := &fakeQMetricsInspector{}
	insp.set(&asynq.QueueInfo{Pending: 1}, nil, []*asynq.ServerInfo{{ID: "w1"}}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		runQueueMetricsLoop(ctx, insp, 10*time.Millisecond, time.Now)
	}()
	require.Eventually(t, func() bool {
		return readGaugeMetric(t, "woodpecker_workers_online") == 1
	}, time.Second, 5*time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("runQueueMetricsLoop 未随 ctx 取消退出")
	}
}

func TestQueueCollectorRealAsynqInspectorMiniredisFaultAndRecovery(t *testing.T) {
	mr := miniredis.RunT(t)
	opt := asynq.RedisClientOpt{Addr: mr.Addr()}
	client := asynq.NewClient(opt)
	t.Cleanup(func() { _ = client.Close() })

	ctx := context.Background()
	for i := 0; i < 3; i++ {
		_, err := client.EnqueueContext(ctx, asynq.NewTask("ingest", []byte(`{"task_id":1}`)))
		require.NoError(t, err)
	}
	_, err := client.EnqueueContext(ctx, asynq.NewTask("ingest", []byte(`{"task_id":2}`)), asynq.ProcessIn(time.Hour))
	require.NoError(t, err)

	inspector := asynq.NewInspector(opt)
	t.Cleanup(func() { _ = inspector.Close() })

	// 启动一个真实 asynq.Server 让 Servers() 返回 1 个在线 Worker（无需 Docker）。
	srv := asynq.NewServer(opt, asynq.Config{Concurrency: 1, Queues: map[string]int{"test_empty_q": 1}})
	mux := asynq.NewServeMux()
	require.NoError(t, srv.Start(mux))
	t.Cleanup(func() { srv.Shutdown() })

	now := time.Unix(1751000000, 0)
	var nmu sync.Mutex
	curNow := now
	nowFn := func() time.Time { nmu.Lock(); defer nmu.Unlock(); return curNow }

	// 等待 Servers() 注册完成后采集，与 inspector 真值逐项对比。
	require.Eventually(t, func() bool {
		collectQueueOnce(ctx, inspector, nowFn)
		return readGaugeMetric(t, "woodpecker_workers_online") == 1
	}, 5*time.Second, 50*time.Millisecond, "真实 asynq.Server 注册后 workers_online 应反映 Servers() 数=1")

	info, err := inspector.GetQueueInfo("default")
	require.NoError(t, err)
	assert.InDelta(t, info.Pending, queueGauge(t, "pending"), 0)
	assert.InDelta(t, info.Active, queueGauge(t, "active"), 0)
	assert.InDelta(t, info.Scheduled, queueGauge(t, "scheduled"), 0)
	assert.InDelta(t, info.Retry, queueGauge(t, "retry"), 0)
	assert.InDelta(t, info.Archived, queueGauge(t, "archived"), 0)
	assert.InDelta(t, 3, queueGauge(t, "pending"), 0, "制造的 3 个 pending 与真值一致")
	assert.InDelta(t, 1, queueGauge(t, "scheduled"), 0, "制造的 1 个 scheduled 与真值一致")
	assert.InDelta(t, now.Unix(), readGaugeMetric(t, "woodpecker_queue_metrics_last_success_timestamp_seconds"), 0)

	// 停止被测 Redis（miniredis Close 关闭监听）→ 采集连续失败：时间戳停滞、旧队列 gauge 不归零。
	mr.Close()
	nmu.Lock()
	curNow = now.Add(2 * time.Minute)
	nmu.Unlock()
	collectQueueOnce(ctx, inspector, nowFn)
	collectQueueOnce(ctx, inspector, nowFn)
	assert.InDelta(t, now.Unix(), readGaugeMetric(t, "woodpecker_queue_metrics_last_success_timestamp_seconds"), 0, "Redis 中断期间新鲜度时间戳严格保持失败前值")
	assert.InDelta(t, 3, queueGauge(t, "pending"), 0, "Redis 中断期间队列 gauge 不伪造成 0")

	// 恢复 Redis → 下次采集时间戳推进，新鲜度恢复。
	require.NoError(t, mr.Restart())
	nmu.Lock()
	curNow = now.Add(3 * time.Minute)
	nmu.Unlock()
	require.Eventually(t, func() bool {
		collectQueueOnce(ctx, inspector, nowFn)
		return readGaugeMetric(t, "woodpecker_queue_metrics_last_success_timestamp_seconds") == float64(curNow.Unix())
	}, 5*time.Second, 50*time.Millisecond, "Redis 恢复后下次成功采集应更新时间戳")

	// 优雅停机 asynq.Server（asynq 注销 server 注册）后，Servers() 数下降会如实反映到 workers_online。
	srv.Shutdown()
	require.Eventually(t, func() bool {
		collectQueueOnce(ctx, inspector, nowFn)
		return readGaugeMetric(t, "woodpecker_workers_online") == 0
	}, 5*time.Second, 50*time.Millisecond, "Worker 下线后 workers_online 随 Servers() 同步降为 0")
}

func newSQLiteIngestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+filepath.ToSlash(filepath.Join(t.TempDir(), "ingest_test.db"))), &gorm.Config{
		Logger: logger.Discard,
	})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&model.IngestTask{}))
	return db
}

func timePtr(t time.Time) *time.Time { return &t }

func seedAC07IngestRows(t *testing.T, db *gorm.DB, now time.Time) {
	t.Helper()
	docID := int64(50000)
	mk := func(status int16) *model.IngestTask {
		docID++
		return &model.IngestTask{DocumentID: docID, Type: model.TaskTypeFull, Status: status, CreatedAt: now.Add(-time.Hour)}
	}
	for i := 0; i < 5; i++ {
		m := mk(model.TaskStatusSuccess)
		m.FinishedAt = timePtr(now)
		require.NoError(t, db.Create(m).Error)
	}
	for i := 0; i < 4; i++ {
		m := mk(model.TaskStatusFailed)
		m.FinishedAt = timePtr(now)
		require.NoError(t, db.Create(m).Error)
	}
	// 1 条 running 且 heartbeat_at 早于僵尸阈值（5m）
	stale := mk(model.TaskStatusRunning)
	stale.HeartbeatAt = timePtr(now.Add(-10 * time.Minute))
	stale.StartedAt = timePtr(now.Add(-11 * time.Minute))
	require.NoError(t, db.Create(stale).Error)
	// 2 条 queued（其中一条 queued_at 为 20 分钟前；两条 document_id 不同以兼容唯一部分索引）
	q1 := mk(model.TaskStatusQueued)
	q1.QueuedAt = timePtr(now.Add(-20 * time.Minute))
	require.NoError(t, db.Create(q1).Error)
	q2 := mk(model.TaskStatusQueued)
	q2.QueuedAt = timePtr(now.Add(-2 * time.Minute))
	require.NoError(t, db.Create(q2).Error)
}

func TestIngestCollectorAC07SnapshotAndFreshness(t *testing.T) {
	db := newSQLiteIngestDB(t)
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	seedAC07IngestRows(t, db, now)

	c := NewIngestMetricsCollector(db, 5)
	assert.Equal(t, 30*time.Second, c.interval, "默认采集周期 30s")
	assert.Equal(t, 3*time.Second, c.queryTimeout, "单次 DB 查询超时上限 3s")
	c.now = func() time.Time { return now }

	// 从未采集成功时新鲜度为 0（初始指标未污染）。
	require.NoError(t, c.CollectOnce(context.Background()))
	assert.InDelta(t, 5, readGaugeMetric(t, "woodpecker_ingest_finished_tasks_window", "window", "15m", "result", "success"), 0)
	assert.InDelta(t, 4, readGaugeMetric(t, "woodpecker_ingest_finished_tasks_window", "window", "15m", "result", "failed"), 0)
	assert.InDelta(t, 1, readGaugeMetric(t, "woodpecker_ingest_stale_running_tasks"), 0)
	assert.InDelta(t, 1200, readGaugeMetric(t, "woodpecker_ingest_backlog_age_seconds"), 1, "queued_at 20 分钟前 → 年龄约 1200s")
	assert.InDelta(t, now.Unix(), readGaugeMetric(t, "woodpecker_ingest_metrics_last_success_timestamp_seconds"), 0)

	// 所有 queued 完成后，backlog_age 归 0（不残留旧年龄）。
	require.NoError(t, db.Model(&model.IngestTask{}).Where("status = ?", model.TaskStatusQueued).
		Updates(map[string]any{"status": model.TaskStatusSuccess, "finished_at": now}).Error)
	require.NoError(t, c.CollectOnce(context.Background()))
	assert.InDelta(t, 0, readGaugeMetric(t, "woodpecker_ingest_backlog_age_seconds"), 0, "无 queued 任务时 backlog_age 必须为 0")
}

func TestIngestCollectorCOALESCEAndWindowBoundaries(t *testing.T) {
	db := newSQLiteIngestDB(t)
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	rows := []*model.IngestTask{
		// queued_at NULL → 回退 created_at（30 分钟前），成为最老（1800s）
		{DocumentID: 1, Type: 1, Status: model.TaskStatusQueued, CreatedAt: now.Add(-30 * time.Minute)},
		{DocumentID: 2, Type: 1, Status: model.TaskStatusQueued, CreatedAt: now.Add(-time.Hour), QueuedAt: timePtr(now.Add(-25 * time.Minute))},
		// stale running：heartbeat NULL → started_at（20m 前，< 5m 阈值）
		{DocumentID: 3, Type: 1, Status: model.TaskStatusRunning, CreatedAt: now.Add(-40 * time.Minute), StartedAt: timePtr(now.Add(-20 * time.Minute))},
		// stale running：heartbeat NULL 且 started_at NULL → created_at（30m 前）
		{DocumentID: 4, Type: 1, Status: model.TaskStatusRunning, CreatedAt: now.Add(-30 * time.Minute)},
		// 活 running：heartbeat 1m 前（优先于 30m 前 started_at）→ 不算 stale
		{DocumentID: 5, Type: 1, Status: model.TaskStatusRunning, CreatedAt: now.Add(-40 * time.Minute), StartedAt: timePtr(now.Add(-35 * time.Minute)), HeartbeatAt: timePtr(now.Add(-time.Minute))},
		// 窗口边界：恰好 now-15m 计入（闭区间）；now-15m-1s 不计入；finished_at NULL 不计入
		{DocumentID: 6, Type: 1, Status: model.TaskStatusSuccess, CreatedAt: now.Add(-time.Hour), FinishedAt: timePtr(now.Add(-15 * time.Minute))},
		{DocumentID: 7, Type: 1, Status: model.TaskStatusSuccess, CreatedAt: now.Add(-time.Hour), FinishedAt: timePtr(now.Add(-15*time.Minute - time.Second))},
		{DocumentID: 8, Type: 1, Status: model.TaskStatusSuccess, CreatedAt: now.Add(-time.Hour), FinishedAt: nil},
	}
	for _, r := range rows {
		require.NoError(t, db.Create(r).Error)
	}
	c := NewIngestMetricsCollector(db, 5)
	c.now = func() time.Time { return now }
	require.NoError(t, c.CollectOnce(context.Background()))

	assert.InDelta(t, 1800, readGaugeMetric(t, "woodpecker_ingest_backlog_age_seconds"), 0.001, "COALESCE(queued_at, created_at) 取 30m 前最早时刻")
	assert.InDelta(t, 2, readGaugeMetric(t, "woodpecker_ingest_stale_running_tasks"), 0, "COALESCE(heartbeat_at, started_at, created_at) 回退顺序准确")
	assert.InDelta(t, 1, readGaugeMetric(t, "woodpecker_ingest_finished_tasks_window", "window", "15m", "result", "success"), 0, "闭区间窗口边界准确")
	assert.InDelta(t, 0, readGaugeMetric(t, "woodpecker_ingest_finished_tasks_window", "window", "15m", "result", "failed"), 0)
}

func TestIngestCollectorFailureFreezesAllGaugesAndTimestamp(t *testing.T) {
	db := newSQLiteIngestDB(t)
	t0 := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	seedAC07IngestRows(t, db, t0)

	c := NewIngestMetricsCollector(db, 5)
	curNow := t0
	c.now = func() time.Time { return curNow }
	require.NoError(t, c.CollectOnce(context.Background()))

	// 记录第 1 轮成功快照。
	snap := func() [5]float64 {
		return [5]float64{
			readGaugeMetric(t, "woodpecker_ingest_finished_tasks_window", "window", "15m", "result", "success"),
			readGaugeMetric(t, "woodpecker_ingest_finished_tasks_window", "window", "15m", "result", "failed"),
			readGaugeMetric(t, "woodpecker_ingest_stale_running_tasks"),
			readGaugeMetric(t, "woodpecker_ingest_backlog_age_seconds"),
			readGaugeMetric(t, "woodpecker_ingest_metrics_last_success_timestamp_seconds"),
		}
	}
	before := snap()
	require.InDelta(t, 5, before[0], 0)

	// 修改底层 DB 数据（若部分更新则会改变 gauge），随后分别在第 1/2/3/4 条查询注入失败。
	for i := 0; i < 10; i++ {
		m := &model.IngestTask{DocumentID: int64(70000 + i), Type: 1, Status: model.TaskStatusFailed, FinishedAt: timePtr(t0), CreatedAt: t0}
		require.NoError(t, db.Create(m).Error)
	}
	curNow = t0.Add(2 * time.Minute) // 时间前进 2 分钟（新鲜度若误刷会超过阈值）

	cbName := "nb4_test_ingest_fail_nth"
	t.Cleanup(func() { _ = db.Callback().Query().Remove(cbName) })

	for failAt := 1; failAt <= 4; failAt++ {
		_ = db.Callback().Query().Remove(cbName)
		seq := 0
		err := db.Callback().Query().Before("gorm:query").Register(cbName, func(tx *gorm.DB) {
			seq++
			if seq == failAt {
				tx.AddError(errors.New("injected db failure at query"))
			}
		})
		require.NoError(t, err)
		err = c.CollectOnce(context.Background())
		require.Error(t, err, "failAt=%d 应返回采集错误", failAt)
		assert.Equal(t, before, snap(), "failAt=%d 失败时本轮任何 DB gauge 与新鲜度时间戳都不得更新（原子快照）", failAt)
	}
}

func TestIngestCollectorQueryTimeoutAndLoopExit(t *testing.T) {
	db := newSQLiteIngestDB(t)
	now := time.Now()
	seedAC07IngestRows(t, db, now)
	c := NewIngestMetricsCollector(db, 5)
	require.NoError(t, c.CollectOnce(context.Background()))
	tsBefore := readGaugeMetric(t, "woodpecker_ingest_metrics_last_success_timestamp_seconds")
	assert.Greater(t, tsBefore, 0.0)

	c.queryTimeout = 30 * time.Millisecond
	cbName := "nb4_test_ingest_slow_query"
	t.Cleanup(func() { _ = db.Callback().Query().Remove(cbName) })
	called := 0
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register(cbName, func(tx *gorm.DB) {
		called++
		if called == 2 { // 第 2 条查询模拟慢 SQL 阻塞
			select {
			case <-time.After(500 * time.Millisecond):
			case <-tx.Statement.Context.Done():
			}
			tx.AddError(tx.Statement.Context.Err())
		}
	}))
	err := c.CollectOnce(context.Background())
	require.Error(t, err)
	assert.InDelta(t, tsBefore, readGaugeMetric(t, "woodpecker_ingest_metrics_last_success_timestamp_seconds"), 0, "查询超时失败不刷新新鲜度")
	_ = db.Callback().Query().Remove(cbName)

	// 周期循环跟随 ctx 退出，并在周期内自动恢复成功采集。
	c.interval = 15 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); c.Run(ctx) }()
	time.Sleep(60 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("IngestMetricsCollector.Run 未随 ctx 取消退出")
	}
}

func TestIngestCollectorMultiAPISnapshotNotSummed(t *testing.T) {
	db := newSQLiteIngestDB(t)
	now := time.Now().UTC()
	seedAC07IngestRows(t, db, now)

	// 模拟两个 API 副本各自启动周期采集器查询同一个共享 DB：结果必须一致且不重复累加。
	c1 := NewIngestMetricsCollector(db, 5)
	c2 := NewIngestMetricsCollector(db, 5)
	for _, c := range []*IngestMetricsCollector{c1, c2} {
		c.now = func() time.Time { return now }
		c.interval = 10 * time.Millisecond
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{}, 2)
	go func() { c1.Run(ctx); done <- struct{}{} }()
	go func() { c2.Run(ctx); done <- struct{}{} }()
	time.Sleep(100 * time.Millisecond)
	cancel()
	<-done
	<-done

	assert.InDelta(t, 5, readGaugeMetric(t, "woodpecker_ingest_finished_tasks_window", "window", "15m", "result", "success"), 0, "多 API 副本共享 DB 时窗口 gauge 不累加为 2 倍")
	assert.InDelta(t, 4, readGaugeMetric(t, "woodpecker_ingest_finished_tasks_window", "window", "15m", "result", "failed"), 0)
	assert.InDelta(t, 1200, readGaugeMetric(t, "woodpecker_ingest_backlog_age_seconds"), 1)
}
