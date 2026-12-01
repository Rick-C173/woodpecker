package worker_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/blobstore"
	"woodpecker/internal/model"
	"woodpecker/internal/testutil"
	"woodpecker/internal/worker"
)

// fakeBlobStore blobstore.Store 替身：内存对象 + EnsureLocal 物化到临时目录（阶段三-8）。
type fakeBlobStore struct {
	mu        sync.Mutex
	files     map[string][]byte // key: {kbID}/{docID}/{name}
	dir       string            // EnsureLocal 物化目录
	ensureIDs []string          // EnsureLocal 收到的 (kbID, docID)
	cleanups  int               // cleanup 调用次数
}

func newFakeBlobStore(t *testing.T) *fakeBlobStore {
	t.Helper()
	return &fakeBlobStore{files: map[string][]byte{}, dir: t.TempDir()}
}

func (f *fakeBlobStore) SaveDoc(_ context.Context, kbID, docID int64, files []blobstore.File) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, fl := range files {
		f.files[fmt.Sprintf("%d/%d/%s", kbID, docID, fl.Name)] = fl.Content
	}
	return nil
}

func (f *fakeBlobStore) DeleteDoc(_ context.Context, kbID, docID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	prefix := fmt.Sprintf("%d/%d/", kbID, docID)
	for k := range f.files {
		if strings.HasPrefix(k, prefix) {
			delete(f.files, k)
		}
	}
	return nil
}

func (f *fakeBlobStore) EnsureLocal(_ context.Context, kbID, docID int64) (string, func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ensureIDs = append(f.ensureIDs, fmt.Sprintf("%d/%d", kbID, docID))
	prefix := fmt.Sprintf("%d/%d/", kbID, docID)
	for k, data := range f.files {
		if !strings.HasPrefix(k, prefix) {
			continue
		}
		target := filepath.Join(f.dir, filepath.FromSlash(strings.TrimPrefix(k, prefix)))
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return "", nil, err
		}
		if err := os.WriteFile(target, data, 0o600); err != nil {
			return "", nil, err
		}
	}
	return f.dir, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.cleanups++
	}, nil
}

// TestPipelineUploadViaBlobStore blobs 非 nil 时 upload 文档走 EnsureLocal：
// 内容取自 Store（而非 uploadDir 本地目录），fetch 结束后调用 cleanup。
func TestPipelineUploadViaBlobStore(t *testing.T) {
	docs := testutil.NewFakeDocs()
	p := worker.NewPipeline(docs, &testutil.FakeSettingRepo{}, &testutil.FakeCipher{}, &fakeResolver{}, &fakeEmbedder{}, &fakeQueue{})
	blob := newFakeBlobStore(t)
	p.SetBlobStore(blob)

	d := docs.SeedDoc(10, model.DocTypeUpload, model.DocStatusPending)
	blob.files[fmt.Sprintf("10/%d/README.md", d.ID)] = []byte("# 指南\n\n正文")

	task := docs.SeedTask(d.ID, model.TaskTypeFull)
	require.NoError(t, p.Process(context.Background(), task.ID))

	doc := docs.DocByID(d.ID)
	assert.Equal(t, model.DocStatusReady, doc.Status, "内容应从 Store 物化后正常摄取")
	require.NotNil(t, doc.FileCount)
	assert.Equal(t, 1, *doc.FileCount)
	assert.Equal(t, []string{fmt.Sprintf("10/%d", d.ID)}, blob.ensureIDs, "upload 文档应走 EnsureLocal")
	assert.Equal(t, 1, blob.cleanups, "fetch 返回后应调用 cleanup")
}
