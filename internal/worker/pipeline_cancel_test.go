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

	"woodpecker/internal/llm"
	"woodpecker/internal/model"
	"woodpecker/internal/testutil"
	"woodpecker/internal/worker"
)

type cancelingEmbedder struct {
	cancel context.CancelFunc
}

func (e *cancelingEmbedder) Embed(_ context.Context, _ llm.ResolvedConfig, _ []string) ([][]float32, error) {
	e.cancel()
	return nil, errors.New("context canceled")
}

// TestProcessContextCanceledRequeuesWithoutRetryPenalty 停机/asynq 超时导致任务 ctx 取消时，
// 本次取消不是业务处理失败：必须恢复 queued 延迟重投，不得消耗 retries 配额或在达到配额时把任务/文档置 failed。
func TestProcessContextCanceledRequeuesWithoutRetryPenalty(t *testing.T) {
	base := testutil.NewFakeDocs()
	q := &fakeQueue{}
	ctx, cancel := context.WithCancel(context.Background())
	p := worker.NewPipeline(base, &testutil.FakeSettingRepo{}, &testutil.FakeCipher{},
		&fakeResolver{}, &cancelingEmbedder{cancel: cancel}, q)
	dir := t.TempDir()
	p.SetUploadDir(dir)

	d := base.SeedDoc(10, model.DocTypeUpload, model.DocStatusProcessing)
	docDir := filepath.Join(dir, strconv.Itoa(int(d.KBID)), strconv.Itoa(int(d.ID)))
	require.NoError(t, os.MkdirAll(docDir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(docDir, "a.md"), []byte("# title\n\ncontent"), 0o600))

	task := base.SeedTask(d.ID, model.TaskTypeFull)
	task.Retries = 2 // 已重试 2 次，仅剩最后 1 次业务重试预算

	err := p.Process(ctx, task.ID)
	require.NoError(t, err, "任务已恢复 queued 并重新投递后应返回 nil 消费当前 asynq 消息")
	got := base.TaskByID(task.ID)
	assert.Equal(t, model.TaskStatusQueued, got.Status, "停机取消必须恢复 queued 而非终态失败")
	assert.Equal(t, 2, got.Retries, "外部停机取消不得扣减业务重试次数 retries")
	assert.Equal(t, model.DocStatusProcessing, base.DocByID(d.ID).Status, "停机取消不得把文档标记为业务失败")
	assert.Len(t, q.tasks, 1, "应投递一条延迟重试消息")
}

// TestPipelineWaitInflight 验证 WaitInflight 阻塞到在途 Process 完整收尾后才返回，防止关闭 DB 池后仍有协程写库。
func TestPipelineWaitInflight(t *testing.T) {
	base := testutil.NewFakeDocs()
	emb := &blockingEmbedderInPackage{entered: make(chan struct{}), release: make(chan struct{})}
	p := worker.NewPipeline(base, &testutil.FakeSettingRepo{}, &testutil.FakeCipher{},
		&fakeResolver{}, emb, &fakeQueue{})
	dir := t.TempDir()
	p.SetUploadDir(dir)

	d := base.SeedDoc(10, model.DocTypeUpload, model.DocStatusPending)
	docDir := filepath.Join(dir, strconv.Itoa(int(d.KBID)), strconv.Itoa(int(d.ID)))
	require.NoError(t, os.MkdirAll(docDir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(docDir, "a.md"), []byte("# title\n\ncontent"), 0o600))
	task := base.SeedTask(d.ID, model.TaskTypeFull)

	processDone := make(chan struct{})
	go func() {
		defer close(processDone)
		_ = p.Process(context.Background(), task.ID)
	}()

	select {
	case <-emb.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("Process 未进入向量化")
	}

	waitDone := make(chan struct{})
	go func() {
		p.WaitInflight()
		close(waitDone)
	}()
	select {
	case <-waitDone:
		t.Fatal("Process 仍在运行时 WaitInflight 不得提前返回")
	case <-time.After(100 * time.Millisecond):
	}

	close(emb.release)
	select {
	case <-waitDone:
	case <-time.After(3 * time.Second):
		t.Fatal("Process 结束后 WaitInflight 必须返回")
	}
	<-processDone
	assert.Equal(t, model.TaskStatusSuccess, base.TaskByID(task.ID).Status)
}

type blockingEmbedderInPackage struct {
	entered chan struct{}
	release chan struct{}
}

func (b *blockingEmbedderInPackage) Embed(_ context.Context, _ llm.ResolvedConfig, texts []string) ([][]float32, error) {
	select {
	case <-b.entered:
	default:
		close(b.entered)
	}
	<-b.release
	out := make([][]float32, len(texts))
	for i := range out {
		out[i] = []float32{0.1, 0.2}
	}
	return out, nil
}
