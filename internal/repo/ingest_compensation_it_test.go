//go:build integration

package repo

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
)

func strPtrForIT(s string) *string { return &s }
func int64PtrForIT(n int64) *int64 { return &n }

func loadFileByPath(t *testing.T, docID int64, path string) model.DocumentFile {
	t.Helper()
	var f model.DocumentFile
	require.NoError(t, itDB.Where("document_id = ? AND path = ?", docID, path).First(&f).Error)
	return f
}

// TestFinishTaskIfQueuedResolvesDocumentFromTaskIT 调用方尚未读到任务/文档（如 GetTaskByID 临时故障后补偿，
// 传入 documentID=0）时，FinishTaskIfQueued 也必须按任务行自身的 document_id 同步终结所属文档。
func TestFinishTaskIfQueuedResolvesDocumentFromTaskIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	r, _, docs := itSeedDocKB(t, "comp.md")
	doc := docs[0]

	task := &model.IngestTask{DocumentID: doc.ID, Type: model.TaskTypeFull, Status: model.TaskStatusQueued}
	require.NoError(t, r.CreateTask(ctx, task))

	applied, err := r.FinishTaskIfQueued(ctx, task.ID, 0,
		map[string]any{"status": model.TaskStatusFailed, "finished_at": time.Now(), "error": "infra enqueue failed"},
		map[string]any{"status": model.DocStatusFailed, "error": "infra enqueue failed"})
	require.NoError(t, err)
	require.True(t, applied)

	gotTask, err := r.GetTaskByID(ctx, task.ID)
	require.NoError(t, err)
	assert.Equal(t, model.TaskStatusFailed, gotTask.Status)
	gotDoc, err := r.GetDocumentByID(ctx, doc.ID)
	require.NoError(t, err)
	assert.Equal(t, model.DocStatusFailed, gotDoc.Status, "补偿不能只改任务而把文档留在 pending/processing（否则 Retry 永远 422）")
}

// TestUpsertFileClearsNilFieldsIT GORM Assign(struct) 会跳过 nil 指针，必须用显式 map 才能把 Error/ContentHash 清成 NULL。
func TestUpsertFileClearsNilFieldsIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	r, _, docs := itSeedDocKB(t, "clear.md")
	doc := docs[0]

	require.NoError(t, r.UpsertFile(ctx, &model.DocumentFile{
		DocumentID: doc.ID, Path: "clear.md", Status: model.FileStatusFailed,
		Size: int64PtrForIT(6 << 20), Error: strPtrForIT("超过单文件 5MB 上限"),
	}))
	require.NotNil(t, loadFileByPath(t, doc.ID, "clear.md").Error)

	// 文件恢复正常后 Error=nil 必须落库清除。
	require.NoError(t, r.UpsertFile(ctx, &model.DocumentFile{
		DocumentID: doc.ID, Path: "clear.md", Status: model.FileStatusIndexed,
		Size: int64PtrForIT(100), ContentHash: strPtrForIT("hash-1"),
	}))
	got := loadFileByPath(t, doc.ID, "clear.md")
	assert.Equal(t, model.FileStatusIndexed, got.Status)
	assert.Nil(t, got.Error, "文件已恢复索引，历史 error 不得残留")

	// 全量排除标记 ContentHash=nil 必须清掉旧 hash，否则取消排除后增量同步按旧 hash 误判未变更永久跳过。
	task := &model.IngestTask{DocumentID: doc.ID, Type: model.TaskTypeFull, Status: model.TaskStatusQueued}
	require.NoError(t, r.CreateTask(ctx, task))
	require.NoError(t, itDB.Model(&model.Document{}).Where("id = ?", doc.ID).Update("status", model.DocStatusProcessing).Error)
	require.NoError(t, itDB.Model(&model.IngestTask{}).Where("id = ?", task.ID).Update("status", model.TaskStatusRunning).Error)
	ok, err := r.MaintainFilesIfTaskRunning(ctx, task.ID, doc.ID, nil, []*model.DocumentFile{{
		DocumentID: doc.ID, Path: "clear.md", Status: model.FileStatusExcluded,
	}})
	require.NoError(t, err)
	require.True(t, ok)
	got = loadFileByPath(t, doc.ID, "clear.md")
	assert.Equal(t, model.FileStatusExcluded, got.Status)
	assert.Nil(t, got.ContentHash, "排除标记不得保留旧 content_hash 导致取消排除后同步跳过")

	// UpsertFile 入口同样要清理 nil ContentHash（先恢复 hash 再走 UpsertFile 写 nil）。
	require.NoError(t, r.UpsertFile(ctx, &model.DocumentFile{
		DocumentID: doc.ID, Path: "clear.md", Status: model.FileStatusIndexed, ContentHash: strPtrForIT("hash-2"),
	}))
	require.NoError(t, r.UpsertFile(ctx, &model.DocumentFile{
		DocumentID: doc.ID, Path: "clear.md", Status: model.FileStatusExcluded,
	}))
	assert.Nil(t, loadFileByPath(t, doc.ID, "clear.md").ContentHash, "UpsertFile 的 ContentHash=nil 也必须写入 NULL")
}

// TestFailStaleQueuedTasksKeepsRequeuedDocIT Stmt1 收集候选 docIDs 后、Stmt2 更新前，某文档的 queued 任务已被 worker
// 取走又因失败重新排队（任务重新为 queued、queued_at 已刷新）：清扫不得把任务仍为 queued 的文档误置 failed。
func TestFailStaleQueuedTasksKeepsRequeuedDocIT(t *testing.T) {
	if isSQLiteDB(itDB) {
		t.Skip("PG 触发器对齐 UPDATE 语句内行间时序测试")
	}
	itTruncate(t)
	ctx := context.Background()

	// 文档 B 先建、任务 B 先插（物理扫描顺序在前，Stmt2 先命中 B 的触发器睡眠；随后才轮到 A）。
	r, _, docs := itSeedDocKB(t, "docB.md", "docA.md")
	docB, docA := docs[0], docs[1]
	require.NoError(t, itDB.Model(&model.Document{}).Where("id IN ?", []int64{docA.ID, docB.ID}).Update("status", model.DocStatusProcessing).Error)

	stale := time.Now().Add(-180 * time.Minute)
	taskB := &model.IngestTask{DocumentID: docB.ID, Type: model.TaskTypeFull, Status: model.TaskStatusQueued, QueuedAt: &stale}
	taskA := &model.IngestTask{DocumentID: docA.ID, Type: model.TaskTypeFull, Status: model.TaskStatusQueued, QueuedAt: &stale}
	require.NoError(t, itDB.Create(taskB).Error)
	require.NoError(t, itDB.Create(taskA).Error)

	const fnName = "test_stale_queued_hook_fn"
	const trigName = "test_stale_queued_hook_trg"
	cleanupTrigger := func() {
		_ = itDB.Exec("DROP TRIGGER IF EXISTS " + trigName + " ON ingest_tasks").Error
		_ = itDB.Exec("DROP FUNCTION IF EXISTS " + fnName + "()").Error
	}
	cleanupTrigger()
	t.Cleanup(cleanupTrigger)

	// Stmt2 UPDATE 到 B 行时睡眠 1.5s：A 行尚未被 Stmt2 加锁，并发 worker 可在窗口内完成 A 的重新排队提交，
	// Stmt2 随后处理到 A 时经 EvalPlanQual 复核发现 queued_at 已刷新而跳过 A。
	require.NoError(t, itDB.Exec(fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger AS $$
BEGIN
	PERFORM pg_sleep(1.5);
	RETURN NEW;
END;
$$ LANGUAGE plpgsql`, fnName)).Error)
	require.NoError(t, itDB.Exec(fmt.Sprintf(`CREATE TRIGGER %s BEFORE UPDATE ON ingest_tasks
FOR EACH ROW WHEN (OLD.id = %d AND NEW.status = 4) EXECUTE FUNCTION %s()`, trigName, taskB.ID, fnName)).Error)

	requeueDone := make(chan error, 1)
	go func() {
		// 给主协程进入清扫事务并执行到 Stmt2 触发器留出余量；失败时轮询等待。
		time.Sleep(300 * time.Millisecond)
		cctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		claimed, err := r.ClaimQueuedTask(cctx, taskA.ID, "worker-race", time.Now())
		if err != nil || !claimed {
			requeueDone <- fmt.Errorf("claim failed: claimed=%v err=%v", claimed, err)
			return
		}
		_, err = r.TransitionTaskIfRunning(cctx, taskA.ID, map[string]any{
			"status": model.TaskStatusQueued, "queued_at": time.Now(), "retries": 1,
		})
		requeueDone <- err
	}()

	_, _, err := r.FailStaleQueuedTasks(ctx, 120)
	require.NoError(t, err)
	require.NoError(t, <-requeueDone, "并发重新排队必须在触发器窗口内完成")

	gotA, err := r.GetTaskByID(ctx, taskA.ID)
	require.NoError(t, err)
	assert.Equal(t, model.TaskStatusQueued, gotA.Status, "A 已重新排队，清扫不应终结 A")
	gotDocA, err := r.GetDocumentByID(ctx, docA.ID)
	require.NoError(t, err)
	assert.NotEqual(t, model.DocStatusFailed, gotDocA.Status, "文档下仍有 queued 活跃任务时不得把文档置为 failed")
}

// TestWorkerFencingVsDeleteNoDeadlockIT 生产默认 deadlock_timeout=1s 下，worker fencing 事务与 DeleteDocument
// 并发执行不得出现 40P01 死锁（统一 documents → ingest_tasks 加锁顺序）。
func TestWorkerFencingVsDeleteNoDeadlockIT(t *testing.T) {
	if isSQLiteDB(itDB) {
		t.Skip("PostgreSQL 锁序并发测试")
	}
	itTruncate(t)
	ctx := context.Background()

	kbs := NewKBRepo(itDB)
	owner := itSeedUser(t, NewUserRepo(itDB), "deadlockowner", true)
	kb := &model.KnowledgeBase{Name: "锁序测试库", CreatedBy: owner.ID}
	require.NoError(t, kbs.Create(ctx, kb))

	r := NewDocumentRepo(itDB)
	const rounds = 24
	deadlocks := 0
	var otherErrs []string
	var mu sync.Mutex

	for i := 0; i < rounds; i++ {
		doc := &model.Document{KBID: kb.ID, Type: model.DocTypeUpload, Name: fmt.Sprintf("race-%d.md", i),
			Status: model.DocStatusProcessing, CreatedBy: owner.ID}
		require.NoError(t, r.CreateDocument(ctx, doc))
		task := &model.IngestTask{DocumentID: doc.ID, Type: model.TaskTypeFull, Status: model.TaskStatusQueued}
		require.NoError(t, r.CreateTask(ctx, task))
		require.NoError(t, itDB.Exec("UPDATE ingest_tasks SET status = 2, worker_id = ? WHERE id = ?", "w-lock", task.ID).Error)

		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		go func(round int) {
			defer wg.Done()
			<-start
			var err error
			if round%2 == 0 {
				_, err = r.FinishTaskIfRunning(ctx, task.ID, doc.ID,
					map[string]any{"status": model.TaskStatusSuccess, "finished_at": time.Now()},
					map[string]any{"status": model.DocStatusReady})
			} else {
				_, err = r.UpdateDocumentIfTaskRunning(ctx, task.ID, doc.ID, map[string]any{"stage": model.DocStageEmbed})
			}
			mu.Lock()
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "40P01" {
				deadlocks++
			} else if err != nil {
				otherErrs = append(otherErrs, err.Error())
			}
			mu.Unlock()
		}(i)
		go func() {
			defer wg.Done()
			<-start
			err := r.DeleteDocument(ctx, doc.ID)
			mu.Lock()
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "40P01" {
				deadlocks++
			} else if err != nil {
				otherErrs = append(otherErrs, err.Error())
			}
			mu.Unlock()
		}()
		close(start)
		wg.Wait()
	}

	assert.Empty(t, otherErrs, "除死锁外不应出现其他 SQL 错误")
	assert.Zero(t, deadlocks, "默认 deadlock_timeout 下 %d 轮并发出现 %d 次 40P01 死锁（期望 0）", rounds, deadlocks)
}
