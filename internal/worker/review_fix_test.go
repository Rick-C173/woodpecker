package worker_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
	"woodpecker/internal/testutil"
	"woodpecker/internal/worker"
)

// P2-13 位置 A：自动重试先把任务从 running 改为 queued，若随后投递 Redis 失败，
// 补偿必须走 FinishTaskIfQueued 把 queued 任务与文档同事务置失败，而不是调只匹配 running 的 FinishTaskIfRunning。
func TestReviewRequeueEnqueueFailureCompensatesQueuedTask(t *testing.T) {
	base := testutil.NewFakeDocs()
	q := &fakeQueue{}
	p := worker.NewPipeline(base, &testutil.FakeSettingRepo{}, &testutil.FakeCipher{},
		&fakeResolver{}, &fakeEmbedder{err: errors.New("embed timeout")}, q)
	dir := t.TempDir()
	p.SetUploadDir(dir)
	p.SetQueuedTimeoutMinutes(120)

	d := base.SeedDoc(10, model.DocTypeUpload, model.DocStatusProcessing)
	docDir := filepath.Join(dir, strconv.Itoa(int(d.KBID)), strconv.Itoa(int(d.ID)))
	require.NoError(t, os.MkdirAll(docDir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(docDir, "README.md"), []byte("# 标题\n内容"), 0o600))

	task := base.SeedTask(d.ID, model.TaskTypeFull)
	ctx := context.Background()

	// 第 1 次失败：重排成功（任务 queued, retries=1）
	require.NoError(t, p.Process(ctx, task.ID))
	t1 := base.TaskByID(task.ID)
	require.Equal(t, model.TaskStatusQueued, t1.Status)
	require.Equal(t, 1, t1.Retries)

	// 第 2 次失败：Redis 投递故障 → 任务已是 queued，必须按 queued 补偿置失败，不能卡在 queued/processing
	q.err = errors.New("redis down")
	require.NoError(t, p.Process(ctx, task.ID))
	assert.Equal(t, model.TaskStatusFailed, base.TaskByID(task.ID).Status,
		"重排投递失败后任务必须落 failed 而非滞留 queued（P2-13）")
	assert.Equal(t, model.DocStatusFailed, base.DocByID(d.ID).Status,
		"重排投递失败后文档必须落 failed 而非滞留 processing（P2-13）")
	assert.Len(t, q.tasks, 1, "q.tasks 中仅第 1 次成功重投的 1 条记录，Redis 故障期间不得新增投递")
}

// P2-13 位置 B / P2-12：阶段推进遇到临时 DB 错误不得吞错继续跑，也不得直接 return err 让 asynq(MaxRetry=0) 归档；
// 应恢复 queued 并延迟重投。
type transientStageStore struct {
	*testutil.FakeDocRepo
	fired bool
}

func (s *transientStageStore) UpdateDocumentIfTaskRunning(ctx context.Context, taskID, docID int64, updates map[string]any) (bool, error) {
	if !s.fired {
		s.fired = true
		return false, errors.New("db connection reset")
	}
	return s.FakeDocRepo.UpdateDocumentIfTaskRunning(ctx, taskID, docID, updates)
}

func TestReviewMarkStageDBErrorRequeuesInsteadOfArchiving(t *testing.T) {
	base := testutil.NewFakeDocs()
	store := &transientStageStore{FakeDocRepo: base}
	q := &fakeQueue{}
	p := worker.NewPipeline(store, &testutil.FakeSettingRepo{}, &testutil.FakeCipher{},
		&fakeResolver{}, &fakeEmbedder{}, q)

	d := base.SeedDoc(10, model.DocTypeUpload, model.DocStatusPending)
	task := base.SeedTask(d.ID, model.TaskTypeFull)

	err := p.Process(context.Background(), task.ID)
	require.NoError(t, err, "已延迟重投成功时不应向 asynq 返回错误导致 MaxRetry=0 归档")
	assert.Equal(t, model.TaskStatusQueued, base.TaskByID(task.ID).Status, "临时 DB 错误恢复后任务回到 queued 等待重投")
	assert.Len(t, q.tasks, 1, "已向队列补投一条延迟任务")
}

// P2-12：任务已领取 running 但文档仍 pending（markStage 前崩溃）时，僵尸清扫也必须把 pending 文档置失败。
func TestReviewSweepReclaimsPendingDocWithZombieTask(t *testing.T) {
	base := testutil.NewFakeDocs()
	p := worker.NewPipeline(base, &testutil.FakeSettingRepo{}, &testutil.FakeCipher{},
		&fakeResolver{}, &fakeEmbedder{}, &fakeQueue{})

	doc := base.SeedDoc(10, model.DocTypeUpload, model.DocStatusPending)
	task := base.SeedTaskWithWorker(doc.ID, model.TaskTypeFull, model.TaskStatusRunning, "dead-pod")
	base.BackdateTask(task.ID, 10*time.Minute)

	n, err := p.SweepZombies(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
	assert.Equal(t, model.TaskStatusFailed, base.TaskByID(task.ID).Status)
	assert.Equal(t, model.DocStatusFailed, base.DocByID(doc.ID).Status,
		"文档仍为 pending 的僵尸任务清扫也必须把文档置失败（P2-12）")
}

// requeueInfra 恢复 queued 后若写 Redis 队列也失败，消息并不在队列中：必须立即原子补偿任务与文档为 failed，
// 不能把任务留在 queued 空挂到排队超时（默认 120 分钟），期间 HasRunningTask/唯一索引会让手动重试一直 409。
func TestReviewInfraRequeueEnqueueFailureMarksFailed(t *testing.T) {
	base := testutil.NewFakeDocs()
	store := &transientStageStore{FakeDocRepo: base}
	q := &fakeQueue{err: errors.New("redis down")}
	p := worker.NewPipeline(store, &testutil.FakeSettingRepo{}, &testutil.FakeCipher{},
		&fakeResolver{}, &fakeEmbedder{}, q)

	d := base.SeedDoc(10, model.DocTypeUpload, model.DocStatusPending)
	task := base.SeedTask(d.ID, model.TaskTypeFull)

	require.NoError(t, p.Process(context.Background(), task.ID),
		"已落 failed 终态后向 asynq 返回 nil，避免 MaxRetry(0) 再归档一份")
	assert.Equal(t, model.TaskStatusFailed, base.TaskByID(task.ID).Status)
	assert.Equal(t, model.DocStatusFailed, base.DocByID(d.ID).Status)
	assert.Empty(t, q.tasks)
}
