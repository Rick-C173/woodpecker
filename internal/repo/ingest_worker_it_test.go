//go:build integration

// 摄取任务 worker 归属真库集成测试。
package repo

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
)

// TestIngestTaskWorkerScopeIT：重启恢复只清理本 worker 的残留，不得杀掉其它实例的任务。
func TestIngestTaskWorkerScopeIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	r, _, docs := itSeedDocKB(t, "a.md", "b.md")
	docA, docB := docs[0], docs[1]

	wa, wb := "worker-a", "worker-b"
	taskA := &model.IngestTask{DocumentID: docA.ID, Type: model.TaskTypeFull,
		Status: model.TaskStatusRunning, WorkerID: &wa}
	taskB := &model.IngestTask{DocumentID: docB.ID, Type: model.TaskTypeFull,
		Status: model.TaskStatusRunning, WorkerID: &wb}
	require.NoError(t, r.CreateTask(ctx, taskA))
	require.NoError(t, r.CreateTask(ctx, taskB))

	// A 启动恢复：只清理自己的
	n, docIDs, err := r.FailZombieTasks(ctx, wa, 5)
	require.NoError(t, err)
	assert.Equal(t, int64(1), n, "只清理 A 自己的运行中任务")
	assert.Equal(t, []int64{docA.ID}, docIDs)

	// P2-12：FailZombieTasks 已在单事务内同步终结 A 的文档，无需二次补偿。
	gotDocA, err := r.GetDocumentByID(ctx, docA.ID)
	require.NoError(t, err)
	assert.Equal(t, model.DocStatusFailed, gotDocA.Status, "A 的文档已在清扫事务内同步置失败")
	docsFailed, err := r.FailProcessingDocs(ctx, docIDs)
	require.NoError(t, err)
	assert.Zero(t, docsFailed, "幂等兜底不再重复命中已失败文档")

	gotA, err := r.GetTaskByID(ctx, taskA.ID)
	require.NoError(t, err)
	assert.Equal(t, model.TaskStatusFailed, gotA.Status)
	require.NotNil(t, gotA.Error)
	assert.Contains(t, *gotA.Error, "服务重启")

	gotB, err := r.GetTaskByID(ctx, taskB.ID)
	require.NoError(t, err)
	assert.Equal(t, model.TaskStatusRunning, gotB.Status, "B 的运行中任务不得被 A 清理")
	require.NotNil(t, gotB.WorkerID)
	assert.Equal(t, wb, *gotB.WorkerID, "worker_id 已落库")
	gotDocB, err := r.GetDocumentByID(ctx, docB.ID)
	require.NoError(t, err)
	assert.Equal(t, model.DocStatusProcessing, gotDocB.Status, "B 的文档仍在处理中")
}

// TestIngestTaskLegacyNullWorkerIT：无归属（worker_id IS NULL）时只清理**运行中**的僵尸；
// 排队中（status=1）的任务不动——asynq 队列持久化，重启后会重投，DB 先置失败会造成库/队列不一致。
func TestIngestTaskLegacyNullWorkerIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	r, _, docs := itSeedDocKB(t, "legacy-running.md", "legacy-queued.md")
	docRunning, docQueued := docs[0], docs[1]

	// 排队中文档：服务层入队时文档是 pending（对齐 CreateUpload 的真实状态）
	docQueued.Status = model.DocStatusPending
	require.NoError(t, r.SaveDocument(ctx, docQueued))

	// 运行中僵尸：10 分钟前开始且无心跳 → 时间兜底命中（实际崩溃场景的时间特征）
	stale := time.Now().Add(-10 * time.Minute)
	running := &model.IngestTask{DocumentID: docRunning.ID, Type: model.TaskTypeFull,
		Status: model.TaskStatusRunning, StartedAt: &stale}
	queued := &model.IngestTask{DocumentID: docQueued.ID, Type: model.TaskTypeFull,
		Status: model.TaskStatusQueued}
	require.NoError(t, r.CreateTask(ctx, running))
	require.NoError(t, r.CreateTask(ctx, queued))
	assert.Equal(t, int64(2), itCount(t, "SELECT COUNT(*) FROM ingest_tasks WHERE worker_id IS NULL"))

	n, docIDs, err := r.FailZombieTasks(ctx, "worker-any", 5)
	require.NoError(t, err)
	assert.Equal(t, int64(1), n, "只清理无归属的运行中僵尸")
	assert.Equal(t, []int64{docRunning.ID}, docIDs)

	docsFailed, err := r.FailProcessingDocs(ctx, docIDs)
	require.NoError(t, err)
	assert.Zero(t, docsFailed, "文档已在 FailZombieTasks 同一事务内置失败（P2-12）")
	gotDocRunning, err := r.GetDocumentByID(ctx, docRunning.ID)
	require.NoError(t, err)
	assert.Equal(t, model.DocStatusFailed, gotDocRunning.Status, "运行中僵尸文档已同事务置失败")

	gotQueued, err := r.GetTaskByID(ctx, queued.ID)
	require.NoError(t, err)
	assert.Equal(t, model.TaskStatusQueued, gotQueued.Status, "排队中且无归属的任务必须保持 queued")
	assert.Nil(t, gotQueued.Error, "不得写入重启中断的错误摘要")
	assert.Nil(t, gotQueued.FinishedAt)
	gotDocQueued, err := r.GetDocumentByID(ctx, docQueued.ID)
	require.NoError(t, err)
	assert.Equal(t, model.DocStatusPending, gotDocQueued.Status, "排队中文档不得被置失败")

	gotRunning, err := r.GetTaskByID(ctx, running.ID)
	require.NoError(t, err)
	assert.Equal(t, model.TaskStatusFailed, gotRunning.Status, "运行中僵尸应置失败")
}

// TestFailStaleQueuedTasksIT 排队超时只终结陈旧 queued 任务及其文档；
// 运行中与未超时的排队任务、以及它们的文档状态均不受影响。
func TestFailStaleQueuedTasksIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	r, _, docs := itSeedDocKB(t, "stale-queued.md", "now-running.md", "fresh-queued.md")
	staleDoc, activeDoc, freshDoc := docs[0], docs[1], docs[2]
	stale := time.Now().Add(-3 * time.Hour)
	now := time.Now()

	for _, d := range []*model.Document{staleDoc, freshDoc} {
		d.Status = model.DocStatusPending
		require.NoError(t, r.SaveDocument(ctx, d))
	}

	staleTask := &model.IngestTask{DocumentID: staleDoc.ID, Type: model.TaskTypeFull,
		Status: model.TaskStatusQueued, QueuedAt: &stale}
	runningTask := &model.IngestTask{DocumentID: activeDoc.ID, Type: model.TaskTypeFull,
		Status: model.TaskStatusRunning, StartedAt: &now, HeartbeatAt: &now}
	freshTask := &model.IngestTask{DocumentID: freshDoc.ID, Type: model.TaskTypeFull,
		Status: model.TaskStatusQueued, QueuedAt: &now}
	for _, task := range []*model.IngestTask{staleTask, runningTask, freshTask} {
		require.NoError(t, r.CreateTask(ctx, task))
	}

	n, _, err := r.FailStaleQueuedTasks(ctx, 120)
	require.NoError(t, err)
	assert.Equal(t, int64(1), n, "陈旧 queued 任务置失败；running/fresh 不命中")

	gotStale, err := r.GetDocumentByID(ctx, staleDoc.ID)
	require.NoError(t, err)
	assert.Equal(t, model.DocStatusFailed, gotStale.Status)
	require.NotNil(t, gotStale.Error)
	assert.Contains(t, *gotStale.Error, "排队超时")

	gotActive, err := r.GetDocumentByID(ctx, activeDoc.ID)
	require.NoError(t, err)
	assert.Equal(t, model.DocStatusProcessing, gotActive.Status, "已有 running 任务的文档不得被排队清扫误杀")

	gotFresh, err := r.GetDocumentByID(ctx, freshDoc.ID)
	require.NoError(t, err)
	assert.Equal(t, model.DocStatusPending, gotFresh.Status)
	gotFreshTask, err := r.GetTaskByID(ctx, freshTask.ID)
	require.NoError(t, err)
	assert.Equal(t, model.TaskStatusQueued, gotFreshTask.Status)

	gotRunning, err := r.GetTaskByID(ctx, runningTask.ID)
	require.NoError(t, err)
	assert.Equal(t, model.TaskStatusRunning, gotRunning.Status)

	// <=0 关闭：不再产生任何变更
	n, _, err = r.FailStaleQueuedTasks(ctx, 0)
	require.NoError(t, err)
	assert.Zero(t, n)
}

// TestFailStaleQueuedTasksProtectsRunningDocIT 覆盖清扫的 SELECT/UPDATE 竞态：
// docIDs 在批量更新前取出；若任务更新后、文档更新前同一文档已有 running 任务，
// 文档更新必须被 NOT EXISTS running 条件排除。用 AFTER UPDATE 触发器在该时点插入
// 新的 running 任务，精确复现并发接管（部分唯一索引不允许两个未结束任务并存）。
func TestFailStaleQueuedTasksProtectsRunningDocIT(t *testing.T) {
	if isSQLiteDB(itDB) {
		t.Skip("触发器按 PostgreSQL 语法构造；SQLite 由 fake 单测覆盖同口径")
	}
	itTruncate(t)
	ctx := context.Background()
	r, _, docs := itSeedDocKB(t, "raced.md")
	doc := docs[0]
	stale := time.Now().Add(-3 * time.Hour)
	queued := &model.IngestTask{DocumentID: doc.ID, Type: model.TaskTypeFull,
		Status: model.TaskStatusQueued, QueuedAt: &stale}
	require.NoError(t, r.CreateTask(ctx, queued))

	const (
		fn      = "wp_test_spawn_running_after_fail"
		trigger = "trg_wp_test_spawn_running"
	)
	require.NoError(t, itDB.Exec(`CREATE OR REPLACE FUNCTION `+fn+`() RETURNS trigger AS $$
		BEGIN
			INSERT INTO ingest_tasks (document_id, type, status, created_at)
			VALUES (NEW.document_id, NEW.type, 2, now());
			RETURN NULL;
		END;
		$$ LANGUAGE plpgsql`).Error)
	require.NoError(t, itDB.Exec(`CREATE TRIGGER `+trigger+` AFTER UPDATE ON ingest_tasks
		FOR EACH ROW WHEN (OLD.status = 1 AND NEW.status = 4) EXECUTE FUNCTION `+fn+`()`).Error)
	t.Cleanup(func() {
		_ = itDB.Exec(`DROP TRIGGER IF EXISTS ` + trigger + ` ON ingest_tasks`).Error
		_ = itDB.Exec(`DROP FUNCTION IF EXISTS ` + fn + `()`).Error
	})

	n, _, err := r.FailStaleQueuedTasks(ctx, 120)
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
	got, err := r.GetDocumentByID(ctx, doc.ID)
	require.NoError(t, err)
	assert.Equal(t, model.DocStatusProcessing, got.Status, "running 任务所在文档不得被置失败")
	assert.Equal(t, int64(1), itCount(t,
		"SELECT count(*) FROM ingest_tasks WHERE document_id = "+strconv.FormatInt(doc.ID, 10)+" AND status = 2"))
}

// TestIngestTaskCrossWorkerStaleIT 验收回归 8-1（原本会永久卡死的场景）：
// 上一实例 pod-aaa 处理中崩溃，任务停在 running 且归属 pod-aaa；新实例 pod-bbb 启动时按归属
// 两段都不命中（旧实现的缺陷），必须靠心跳时间兜底回收，并把文档从处理中转为失败。
func TestIngestTaskCrossWorkerStaleIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	r, _, docs := itSeedDocKB(t, "stuck.md")
	doc := docs[0]

	// 崩溃发生在 10 分钟前：最后一次心跳与开始时间都早于 5 分钟阈值
	stale := time.Now().Add(-10 * time.Minute)
	task := &model.IngestTask{DocumentID: doc.ID, Type: model.TaskTypeFull,
		Status: model.TaskStatusRunning, WorkerID: itStr("pod-aaa"),
		StartedAt: &stale, HeartbeatAt: &stale}
	require.NoError(t, r.CreateTask(ctx, task))

	// 新实例（pod-bbb）启动恢复
	n, docIDs, err := r.FailZombieTasks(ctx, "pod-bbb", 5)
	require.NoError(t, err)
	assert.Equal(t, int64(1), n, "跨实例陈旧运行中任务必须被时间兜底回收")
	assert.Equal(t, []int64{doc.ID}, docIDs)

	docsFailed, err := r.FailProcessingDocs(ctx, docIDs)
	require.NoError(t, err)
	assert.Zero(t, docsFailed, "文档已在 FailZombieTasks 同一事务内置失败（P2-12）")

	got, err := r.GetTaskByID(ctx, task.ID)
	require.NoError(t, err)
	assert.Equal(t, model.TaskStatusFailed, got.Status, "任务必须置失败（不再是永远 running）")
	require.NotNil(t, got.Error)
	assert.Contains(t, *got.Error, "服务重启")

	gotDoc, err := r.GetDocumentByID(ctx, doc.ID)
	require.NoError(t, err)
	assert.Equal(t, model.DocStatusFailed, gotDoc.Status, "文档必须从处理中转为失败，用户才能重试")

	running, err := r.HasRunningTask(ctx, doc.ID)
	require.NoError(t, err)
	assert.False(t, running, "僵尸任务置失败后不得再有运行中任务挡住 retry/reindex")
}

// TestIngestTaskFreshHeartbeatKeptIT 有心跳的活任务（另一实例正在处理）不得被时间兜底误杀。
func TestIngestTaskFreshHeartbeatKeptIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	r, _, docs := itSeedDocKB(t, "live.md")
	doc := docs[0]

	now := time.Now()
	task := &model.IngestTask{DocumentID: doc.ID, Type: model.TaskTypeFull,
		Status: model.TaskStatusRunning, WorkerID: itStr("pod-live"),
		StartedAt: &now, HeartbeatAt: &now}
	require.NoError(t, r.CreateTask(ctx, task))

	n, docIDs, err := r.FailZombieTasks(ctx, "pod-bbb", 5)
	require.NoError(t, err)
	assert.Zero(t, n, "有心跳的活任务不得被清理（否则多实例互杀，P1-8 回归）")
	assert.Empty(t, docIDs)

	got, err := r.GetTaskByID(ctx, task.ID)
	require.NoError(t, err)
	assert.Equal(t, model.TaskStatusRunning, got.Status)
	gotDoc, err := r.GetDocumentByID(ctx, doc.ID)
	require.NoError(t, err)
	assert.Equal(t, model.DocStatusProcessing, gotDoc.Status)
}

// TestIngestTaskQueuedNeverReclaimedIT 红线回归：排队态（status=1）无论归属如何都不清理。
// 入队时 worker_id 为空、重排时保留旧归属；asynq 队列持久化会重投，DB 先置失败会造成库/队列不一致。
func TestIngestTaskQueuedNeverReclaimedIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	r, _, docs := itSeedDocKB(t, "queued-null.md", "queued-self.md")

	old := time.Now().Add(-24 * time.Hour)
	unassigned := &model.IngestTask{DocumentID: docs[0].ID, Type: model.TaskTypeFull,
		Status: model.TaskStatusQueued, CreatedAt: old}
	selfAssigned := &model.IngestTask{DocumentID: docs[1].ID, Type: model.TaskTypeFull,
		Status: model.TaskStatusQueued, WorkerID: itStr("pod-bbb"), CreatedAt: old}
	require.NoError(t, r.CreateTask(ctx, unassigned))
	require.NoError(t, r.CreateTask(ctx, selfAssigned))

	n, docIDs, err := r.FailZombieTasks(ctx, "pod-bbb", 5)
	require.NoError(t, err)
	assert.Zero(t, n, "排队任务无论归属如何都不得被重启恢复清理")
	assert.Empty(t, docIDs)

	for _, id := range []int64{unassigned.ID, selfAssigned.ID} {
		got, gerr := r.GetTaskByID(ctx, id)
		require.NoError(t, gerr)
		assert.Equal(t, model.TaskStatusQueued, got.Status, "任务 %d 必须保持 queued", id)
		assert.Nil(t, got.Error, "不得写入重启中断的错误摘要")
		assert.Nil(t, got.FinishedAt)
	}
}

// TestHeartbeatTaskPersistsIT 心跳必须真正落库，且状态收尾的 SaveTask 不得把它覆盖回 NULL。
// （Process/fail/finishTask 用的都是从启动时读到的任务快照，其 heartbeat_at 恒为 nil。）
func TestHeartbeatTaskPersistsIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	r, _, docs := itSeedDocKB(t, "hb.md")
	doc := docs[0]

	worker := "pod-aaa"
	task := &model.IngestTask{DocumentID: doc.ID, Type: model.TaskTypeFull,
		Status: model.TaskStatusRunning, WorkerID: &worker}
	require.NoError(t, r.CreateTask(ctx, task))
	require.Nil(t, task.HeartbeatAt, "新建任务尚无心跳")

	require.NoError(t, r.HeartbeatTask(ctx, task.ID))
	got, err := r.GetTaskByID(ctx, task.ID)
	require.NoError(t, err)
	require.NotNil(t, got.HeartbeatAt, "心跳必须落库")
	assert.WithinDuration(t, time.Now(), *got.HeartbeatAt, time.Minute)

	// 模拟 Process 收尾：拿「心跳之前读到的快照」再 SaveTask，不得把心跳清掉
	snapshot := *task
	snapshot.Status = model.TaskStatusFailed
	require.NoError(t, r.SaveTask(ctx, &snapshot))
	after, err := r.GetTaskByID(ctx, task.ID)
	require.NoError(t, err)
	assert.NotNil(t, after.HeartbeatAt, "SaveTask 不得把 heartbeat_at 覆盖回 NULL")
	assert.Equal(t, model.TaskStatusFailed, after.Status, "状态等其他字段仍要落库")
}

// TestFailStaleTasksSparesLiveTaskIT 周期性 sweeper（FailStaleTasks）不得清理有心跳的活任务——
// 即便它属于「正在执行 sweeper 的实例」：本方法条件里**没有 worker_id 段**，
// 否则周期跑会把自己正在处理的任务杀掉（真库验证）。
func TestFailStaleTasksSparesLiveTaskIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	r, _, docs := itSeedDocKB(t, "live-own.md")
	doc := docs[0]

	now := time.Now()
	task := &model.IngestTask{DocumentID: doc.ID, Type: model.TaskTypeFull,
		Status: model.TaskStatusRunning, WorkerID: itStr("pod-live"),
		StartedAt: &now, HeartbeatAt: &now}
	require.NoError(t, r.CreateTask(ctx, task))

	n, docIDs, err := r.FailStaleTasks(ctx, 5)
	require.NoError(t, err)
	got, err := r.GetTaskByID(ctx, task.ID)
	require.NoError(t, err)
	gotDoc, err := r.GetDocumentByID(ctx, doc.ID)
	require.NoError(t, err)
	t.Logf("sweeper 扫描后：回收任务数=%d docIDs=%v；活任务 status=%d（running=2）文档 status=%d（processing=2）",
		n, docIDs, got.Status, gotDoc.Status)
	assert.Zero(t, n, "有心跳的活任务不得被周期性 sweeper 清理")
	assert.Empty(t, docIDs)
	assert.Equal(t, model.TaskStatusRunning, got.Status)
	assert.Equal(t, model.DocStatusProcessing, gotDoc.Status)
}

// TestFailStaleTasksReclaimsStaleTaskIT 心跳超时的运行中任务被 sweeper 回收，文档转失败。
// 覆盖「Pod 秒级重建」：崩溃后新 Pod 起来时心跳没过期（启动恢复看不到），过期后由 sweeper 回收。
func TestFailStaleTasksReclaimsStaleTaskIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	r, _, docs := itSeedDocKB(t, "stale-sweep.md")
	doc := docs[0]

	stale := time.Now().Add(-10 * time.Minute)
	task := &model.IngestTask{DocumentID: doc.ID, Type: model.TaskTypeFull,
		Status: model.TaskStatusRunning, WorkerID: itStr("pod-aaa"),
		StartedAt: &stale, HeartbeatAt: &stale}
	require.NoError(t, r.CreateTask(ctx, task))

	n, docIDs, err := r.FailStaleTasks(ctx, 5)
	require.NoError(t, err)
	t.Logf("sweeper 扫描后：回收任务数=%d docIDs=%v（期望 1 个任务、文档 %d）", n, docIDs, doc.ID)
	assert.Equal(t, int64(1), n, "心跳超时的运行中任务必须被回收")
	assert.Equal(t, []int64{doc.ID}, docIDs)

	// P2-12：FailStaleTasks 已在单事务内同步终结文档，无需事后二次补偿。
	docsFailed, err := r.FailProcessingDocs(ctx, docIDs)
	require.NoError(t, err)
	assert.Zero(t, docsFailed, "文档已在清扫事务内终结，兜底更新不应再命中")

	got, err := r.GetTaskByID(ctx, task.ID)
	require.NoError(t, err)
	assert.Equal(t, model.TaskStatusFailed, got.Status)
	gotDoc, err := r.GetDocumentByID(ctx, doc.ID)
	require.NoError(t, err)
	assert.Equal(t, model.DocStatusFailed, gotDoc.Status, "文档必须在清扫同一事务内转为失败")

	running, err := r.HasRunningTask(ctx, doc.ID)
	require.NoError(t, err)
	assert.False(t, running, "回收后不应再有运行中任务挡住 retry")
}

// TestTransitionTaskIfRunningGuardIT 回归：任务被 sweeper 回收（failed）后，
// 原 worker 的迟到收尾（finishTask 的 CAS 流转）必须被守卫拦下，不得把 failed 覆写回
// success/queued——否则窗口期用户 retry 会与原 worker 双跑同一文档。
func TestTransitionTaskIfRunningGuardIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	r, _, docs := itSeedDocKB(t, "guard.md")
	doc := docs[0]

	stale := time.Now().Add(-10 * time.Minute)
	task := &model.IngestTask{DocumentID: doc.ID, Type: model.TaskTypeFull,
		Status: model.TaskStatusRunning, WorkerID: itStr("pod-aaa"),
		StartedAt: &stale, HeartbeatAt: &stale}
	require.NoError(t, r.CreateTask(ctx, task))

	// 1) sweeper 回收心跳超时任务 → failed
	_, _, err := r.FailStaleTasks(ctx, 5)
	require.NoError(t, err)

	// 2) 原 worker 完成处理后的收尾（success）：守卫必须拒绝
	ok, err := r.TransitionTaskIfRunning(ctx, task.ID, map[string]any{
		"status": model.TaskStatusSuccess, "finished_at": time.Now()})
	require.NoError(t, err)
	assert.False(t, ok, "已回收任务的收尾必须被守卫拒绝")
	got, err := r.GetTaskByID(ctx, task.ID)
	require.NoError(t, err)
	assert.Equal(t, model.TaskStatusFailed, got.Status, "不得覆写 sweeper 的失败判定")

	// 3) 重试重排路径（queued）同样被拦
	ok, err = r.TransitionTaskIfRunning(ctx, task.ID, map[string]any{
		"status": model.TaskStatusQueued, "retries": 1})
	require.NoError(t, err)
	assert.False(t, ok, "已回收任务的重排必须被守卫拒绝")

	// 4) running 任务正常流转放行，且带错误摘要收尾
	worker := "pod-bbb"
	live := &model.IngestTask{DocumentID: doc.ID, Type: model.TaskTypeSync,
		Status: model.TaskStatusRunning, WorkerID: &worker, StartedAt: &stale}
	require.NoError(t, r.CreateTask(ctx, live))
	ok, err = r.TransitionTaskIfRunning(ctx, live.ID, map[string]any{
		"status": model.TaskStatusFailed, "finished_at": time.Now(), "error": "boom"})
	require.NoError(t, err)
	assert.True(t, ok, "running 任务的正常收尾必须放行")
	got, err = r.GetTaskByID(ctx, live.ID)
	require.NoError(t, err)
	assert.Equal(t, model.TaskStatusFailed, got.Status)
	require.NotNil(t, got.Error)
	assert.Equal(t, "boom", *got.Error)
	require.NotNil(t, got.FinishedAt)

	// 5) 任务不存在（已随文档级联删除）→ (false, nil)，不视为错误
	ok, err = r.TransitionTaskIfRunning(ctx, 999999, map[string]any{"status": model.TaskStatusSuccess})
	require.NoError(t, err)
	assert.False(t, ok)
}
