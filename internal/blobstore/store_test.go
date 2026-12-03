package blobstore

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/config"
)

// ---- LocalStore ----

// TestLocalSaveAndEnsureRoundtrip SaveDoc 落盘 + EnsureLocal 直读同一目录：
// 嵌套相对路径（含 /）保持；暂存目录无残留；cleanup 为 no-op。
func TestLocalSaveAndEnsureRoundtrip(t *testing.T) {
	root := t.TempDir()
	store := NewLocalStore(root)
	ctx := context.Background()

	files := []File{
		{Name: "README.md", Content: []byte("# 说明")},
		{Name: "sub/dir/note.md", Content: []byte("嵌套")},
	}
	require.NoError(t, store.SaveDoc(ctx, 10, 20, files))

	final := filepath.Join(root, "10", "20")
	data, err := os.ReadFile(filepath.Join(final, "README.md"))
	require.NoError(t, err)
	assert.Equal(t, "# 说明", string(data))
	data, err = os.ReadFile(filepath.Join(final, "sub", "dir", "note.md"))
	require.NoError(t, err)
	assert.Equal(t, "嵌套", string(data))

	entries, err := os.ReadDir(filepath.Join(root, "10"))
	require.NoError(t, err)
	for _, ent := range entries {
		assert.False(t, strings.HasPrefix(ent.Name(), ".staging-"), "成功后不应残留暂存目录")
	}

	local, cleanup, err := store.EnsureLocal(ctx, 10, 20)
	require.NoError(t, err)
	assert.Equal(t, final, local, "Local 的本地路径即落地目录")
	require.NotNil(t, cleanup)
	cleanup() // no-op，可安全调用
	assert.DirExists(t, final, "Local cleanup 不删除落地目录")
}

// TestLocalSaveReplacesLeftover Windows 目标目录残留（上次异常落下）先 RemoveAll 清除再改名。
func TestLocalSaveReplacesLeftover(t *testing.T) {
	root := t.TempDir()
	store := NewLocalStore(root)
	leftover := filepath.Join(root, "10", "20")
	require.NoError(t, os.MkdirAll(leftover, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(leftover, "old.txt"), []byte("旧"), 0o600))

	require.NoError(t, store.SaveDoc(context.Background(), 10, 20,
		[]File{{Name: "a.md", Content: []byte("新")}}))

	_, err := os.Stat(filepath.Join(leftover, "old.txt"))
	assert.True(t, os.IsNotExist(err), "残留内容应被替换")
	data, err := os.ReadFile(filepath.Join(leftover, "a.md"))
	require.NoError(t, err)
	assert.Equal(t, "新", string(data))
}

// TestLocalSaveFailureKeepsNothing root 为普通文件时无法建目录：报错且不产生任何落地内容。
func TestLocalSaveFailureKeepsNothing(t *testing.T) {
	root := t.TempDir()
	blocked := filepath.Join(root, "blocked")
	require.NoError(t, os.WriteFile(blocked, []byte("x"), 0o600))
	store := NewLocalStore(blocked)

	err := store.SaveDoc(context.Background(), 10, 20, []File{{Name: "a.md", Content: []byte("x")}})
	require.Error(t, err)
	_, statErr := os.Stat(filepath.Join(blocked, "10", "20"))
	// Linux 下父路径是文件时返回 ENOTDIR（非 ENOENT），统一断言「不可访问」即可。
	assert.Error(t, statErr, "失败不得产生落地目录")
}

// TestLocalDeleteDocIdempotent 删除幂等：存在时删除，不存在时 no-op。
func TestLocalDeleteDocIdempotent(t *testing.T) {
	root := t.TempDir()
	store := NewLocalStore(root)
	require.NoError(t, store.SaveDoc(context.Background(), 3, 7,
		[]File{{Name: "a.md", Content: []byte("x")}}))

	require.NoError(t, store.DeleteDoc(context.Background(), 3, 7))
	_, err := os.Stat(filepath.Join(root, "3", "7"))
	assert.True(t, os.IsNotExist(err))
	require.NoError(t, store.DeleteDoc(context.Background(), 3, 7), "不存在时删除为 no-op")
}

// ---- S3Store（fake client） ----

// fakeS3 s3Client 替身：内存对象存储 + 故障注入。
type fakeS3 struct {
	mu       sync.Mutex
	objects  map[string][]byte
	failPut  map[string]bool // Put 必失败的键
	failGet  map[string]bool // Get 必失败的键
	failList bool
}

func (f *fakeS3) Put(_ context.Context, _, key string, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failPut[key] {
		return errors.New("put failed: " + key)
	}
	f.objects[key] = data
	return nil
}

func (f *fakeS3) Get(_ context.Context, _, key string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failGet[key] {
		return nil, errors.New("get failed: " + key)
	}
	data, ok := f.objects[key]
	if !ok {
		return nil, errors.New("object not found: " + key)
	}
	return data, nil
}

func (f *fakeS3) List(_ context.Context, _, prefix string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failList {
		return nil, errors.New("list failed")
	}
	var keys []string
	for k := range f.objects {
		if strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys, nil
}

func (f *fakeS3) Remove(_ context.Context, _, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.objects, key)
	return nil
}

// TestS3SaveDocKeyLayout 键规范：uploads/{kbID}/{docID}/<name>，name 内 / 保留；
// 单对象提交（整体成功）。
func TestS3SaveDocKeyLayout(t *testing.T) {
	fc := &fakeS3{objects: map[string][]byte{}}
	store := newS3Store("wp-uploads", fc)

	err := store.SaveDoc(context.Background(), 10, 20, []File{
		{Name: "a.md", Content: []byte("A")},
		{Name: "sub/b.md", Content: []byte("B")},
	})
	require.NoError(t, err)
	assert.Equal(t, []byte("A"), fc.objects["uploads/10/20/a.md"])
	assert.Equal(t, []byte("B"), fc.objects["uploads/10/20/sub/b.md"])
}

// TestS3SaveDocRollbackOnFailure 任一 Put 失败 → 回滚已 Put 对象，返回错误。
func TestS3SaveDocRollbackOnFailure(t *testing.T) {
	fc := &fakeS3{
		objects: map[string][]byte{},
		failPut: map[string]bool{"uploads/10/20/b.md": true},
	}
	store := newS3Store("wp-uploads", fc)

	err := store.SaveDoc(context.Background(), 10, 20, []File{
		{Name: "a.md", Content: []byte("A")},
		{Name: "b.md", Content: []byte("B")},
	})
	require.Error(t, err)
	assert.Empty(t, fc.objects, "失败应回滚已 Put 的对象，不留半份内容")
}

// TestS3EnsureLocal 临时目录布局与相对路径还原；cleanup 删除临时目录；不影响其他文档前缀。
func TestS3EnsureLocal(t *testing.T) {
	fc := &fakeS3{objects: map[string][]byte{
		"uploads/10/20/README.md": []byte("# 说明"),
		"uploads/10/20/sub/b.md":  []byte("B"),
		"uploads/10/21/other.md":  []byte("别的文档"),
	}}
	store := newS3Store("wp-uploads", fc)

	local, cleanup, err := store.EnsureLocal(context.Background(), 10, 20)
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(local, "README.md"))
	require.NoError(t, err)
	assert.Equal(t, "# 说明", string(data))
	data, err = os.ReadFile(filepath.Join(local, "sub", "b.md"))
	require.NoError(t, err)
	assert.Equal(t, "B", string(data), "嵌套相对路径应还原")
	_, err = os.Stat(filepath.Join(local, "other.md"))
	assert.True(t, os.IsNotExist(err), "其他文档前缀不得出现在临时目录")

	cleanup()
	_, err = os.Stat(local)
	assert.True(t, os.IsNotExist(err), "cleanup 应删除临时目录")
}

// TestS3EnsureLocalListError List 失败 → 报错（此时尚未创建临时目录，无 cleanup 责任）。
func TestS3EnsureLocalListError(t *testing.T) {
	fc := &fakeS3{failList: true}
	store := newS3Store("wp-uploads", fc)
	_, _, err := store.EnsureLocal(context.Background(), 10, 20)
	require.Error(t, err)
}

// TestS3DeleteDocIdempotent 删除只作用于文档前缀且幂等。
func TestS3DeleteDocIdempotent(t *testing.T) {
	fc := &fakeS3{objects: map[string][]byte{
		"uploads/10/20/a.md":    []byte("A"),
		"uploads/10/20/x/b.md":  []byte("B"),
		"uploads/10/21/keep.md": []byte("K"),
	}}
	store := newS3Store("wp-uploads", fc)

	require.NoError(t, store.DeleteDoc(context.Background(), 10, 20))
	assert.Len(t, fc.objects, 1, "只删文档前缀下对象")
	assert.Equal(t, []byte("K"), fc.objects["uploads/10/21/keep.md"])
	require.NoError(t, store.DeleteDoc(context.Background(), 10, 20), "不存在时删除为 no-op")
	assert.Len(t, fc.objects, 1)
}

// ---- FromConfig ----

func TestFromConfigLocal(t *testing.T) {
	for _, backend := range []string{"", "local", "LOCAL", " Local "} {
		cfg := &config.Config{BlobBackend: backend, UploadDir: "u"}
		s, err := FromConfig(cfg)
		require.NoError(t, err)
		ls, ok := s.(*LocalStore)
		require.True(t, ok, "backend=%q 应构造 LocalStore", backend)
		assert.Equal(t, "u", ls.root)
	}
}

func TestFromConfigS3(t *testing.T) {
	cfg := &config.Config{
		BlobBackend: "S3", BlobS3Endpoint: "minio.internal:9000", BlobS3Bucket: "b",
		BlobS3AccessKey: "ak", BlobS3SecretKey: "sk",
	}
	s, err := FromConfig(cfg)
	require.NoError(t, err)
	assert.IsType(t, &S3Store{}, s)
}

func TestFromConfigInvalidBackend(t *testing.T) {
	cfg := &config.Config{BlobBackend: "gcs"}
	_, err := FromConfig(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "BLOB_BACKEND")
}
