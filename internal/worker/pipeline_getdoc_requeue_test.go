package worker_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
	"woodpecker/internal/testutil"
	"woodpecker/internal/worker"
)

type transientGetDocStore struct {
	*testutil.FakeDocRepo
}

func (s *transientGetDocStore) GetDocumentByID(_ context.Context, _ int64) (*model.Document, error) {
	// 与 repo.DocumentRepo.GetDocumentByID 一致：非 ErrNotFound 的临时 DB 故障返回 (nil, err)。
	return nil, errors.New("db connection reset")
}

// TestProcessGetDocumentInfraErrorRequeuesWithoutPanic 任务领取后读取文档遭遇临时 DB 故障时，
// GetDocumentByID 返回 nil 文档指针；Process 必须走 requeueInfra 恢复 queued 并重投（或 Redis 也故障时补偿置失败），
// 不能解引用 nil 文档触发 panic，导致 asynq 按 MaxRetry(0) 直接归档且 DB 任务滞留 running 到心跳超时。
func TestProcessGetDocumentInfraErrorRequeuesWithoutPanic(t *testing.T) {
	t.Run("redis available requeues queued task", func(t *testing.T) {
		base := testutil.NewFakeDocs()
		store := &transientGetDocStore{FakeDocRepo: base}
		q := &fakeQueue{}
		p := worker.NewPipeline(store, &testutil.FakeSettingRepo{}, &testutil.FakeCipher{},
			&fakeResolver{}, &fakeEmbedder{}, q)

		d := base.SeedDoc(10, model.DocTypeUpload, model.DocStatusPending)
		task := base.SeedTask(d.ID, model.TaskTypeFull)

		var err error
		require.NotPanics(t, func() { err = p.Process(context.Background(), task.ID) },
			"临时读取故障不得因 nil 文档解引用 panic")
		require.NoError(t, err, "已成功延迟重投时应返回 nil 消费当前投递")
		assert.Equal(t, model.TaskStatusQueued, base.TaskByID(task.ID).Status, "任务必须恢复 queued 而非滞留 running")
		assert.Len(t, q.tasks, 1, "必须向队列补投 1 条延迟重试消息")
	})

	t.Run("redis also down compensates task and document failed", func(t *testing.T) {
		base := testutil.NewFakeDocs()
		store := &transientGetDocStore{FakeDocRepo: base}
		q := &fakeQueue{err: errors.New("redis down")}
		p := worker.NewPipeline(store, &testutil.FakeSettingRepo{}, &testutil.FakeCipher{},
			&fakeResolver{}, &fakeEmbedder{}, q)

		d := base.SeedDoc(10, model.DocTypeUpload, model.DocStatusPending)
		task := base.SeedTask(d.ID, model.TaskTypeFull)

		var err error
		require.NotPanics(t, func() { err = p.Process(context.Background(), task.ID) })
		require.NoError(t, err, "补偿落 failed 后应返回 nil，避免 asynq 重复归档")
		assert.Equal(t, model.TaskStatusFailed, base.TaskByID(task.ID).Status)
		assert.Equal(t, model.DocStatusFailed, base.DocByID(d.ID).Status, "补偿置失败必须使用真实 documentID 更新文档")
	})
}
