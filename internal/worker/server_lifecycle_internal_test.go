package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
	"woodpecker/internal/model"
	"woodpecker/internal/testutil"
)

type waitCtxEmbedder struct {
	entered chan struct{}
}

func (e *waitCtxEmbedder) Embed(ctx context.Context, _ llm.ResolvedConfig, _ []string) ([][]float32, error) {
	close(e.entered)
	<-ctx.Done()
	return nil, ctx.Err()
}

type shutdownRecordQueue struct {
	mu    sync.Mutex
	count int
}

func (q *shutdownRecordQueue) EnqueueContext(_ context.Context, _ *asynq.Task, _ ...asynq.Option) (*asynq.TaskInfo, error) {
	q.mu.Lock()
	q.count++
	q.mu.Unlock()
	return &asynq.TaskInfo{ID: "t"}, nil
}

func (q *shutdownRecordQueue) n() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.count
}

// TestHandleIngestPropagatesServerShutdownToTaskCtx 停机取消 Server.Run 的 ctx 时，
// asynq handler 内的在途任务 ctx 必须立即被取消并触发 requeue（不等 asynq ShutdownTimeout 或自然跑完）。
func TestHandleIngestPropagatesServerShutdownToTaskCtx(t *testing.T) {
	docs := testutil.NewFakeDocs()
	q := &shutdownRecordQueue{}
	emb := &waitCtxEmbedder{entered: make(chan struct{})}
	p := NewPipeline(docs, nil, nil, constResolver{}, emb, q)
	dir := t.TempDir()
	p.SetUploadDir(dir)

	d := docs.SeedDoc(10, model.DocTypeUpload, model.DocStatusProcessing)
	docDir := filepath.Join(dir, fmt.Sprint(d.KBID), fmt.Sprint(d.ID))
	require.NoError(t, os.MkdirAll(docDir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(docDir, "note.md"), []byte("# title\n\n正文内容"), 0o600))

	task := docs.SeedTask(d.ID, model.TaskTypeFull)
	payload, err := json.Marshal(IngestPayload{TaskID: task.ID})
	require.NoError(t, err)

	runCtx, runCancel := context.WithCancel(context.Background())
	s := &Server{pipeline: p, runCtx: runCtx}

	handlerDone := make(chan error, 1)
	go func() {
		handlerDone <- s.handleIngest(context.Background(), asynq.NewTask(TypeIngest, payload))
	}()

	select {
	case <-emb.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("任务未进入 Embed")
	}

	runCancel()
	select {
	case err := <-handlerDone:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("停机取消后 handleIngest 必须及时通过 requeue 返回，不能阻塞在任务上")
	}

	got := docs.TaskByID(task.ID)
	assert.Equal(t, model.TaskStatusQueued, got.Status)
	assert.Equal(t, 0, got.Retries, "停机取消不得扣业务重试次数")
	assert.Equal(t, 1, q.n(), "恢复 queued 后应补投延迟任务供其它实例接手")
}
