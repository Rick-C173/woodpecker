// Package blobstore 上传暂存抽象（md/核心架构与痛点.md §7 阶段三-8）：
// api 侧 SaveDoc/DeleteDoc 负责上传内容的整体提交与清理，worker 侧 EnsureLocal
// 保证内容在本地目录可用（Local 直读、S3 拉到临时目录）。
// 后端由 BLOB_BACKEND 选择：local（默认，UPLOAD_DIR 本地目录）或 s3（minio 兼容对象存储）。
package blobstore

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"woodpecker/internal/config"
)

// File 单个上传文件。Name 为相对路径（可含 / 表示子目录，如 S3 对象键一样保留斜杠）。
type File struct {
	Name    string
	Content []byte
}

// Store 上传暂存抽象：api 侧 SaveDoc/DeleteDoc，worker 侧 EnsureLocal。
type Store interface {
	// SaveDoc 整体提交一个文档的上传内容，实现负责原子性：
	//   Local = {root}/{kbID}/.staging-* 逐文件写 → os.Rename 到 {root}/{kbID}/{docID}
	//     （Windows 目标残留先 RemoveAll 清除、失败清理暂存）；
	//   S3 = 逐对象 Put 到 uploads/{kbID}/{docID}/<name>，任一失败回滚已 Put 对象。
	SaveDoc(ctx context.Context, kbID, docID int64, files []File) error
	// DeleteDoc 删除文档前缀下全部内容（幂等；不存在时 no-op）。
	DeleteDoc(ctx context.Context, kbID, docID int64) error
	// EnsureLocal 保证内容在本地目录可用，返回本地根目录与清理函数：
	//   Local = {root}/{kbID}/{docID}，cleanup 为 no-op；
	//   S3 = 前缀列出对象 → 逐个写入临时目录（保持相对路径），cleanup = RemoveAll(临时目录)。
	EnsureLocal(ctx context.Context, kbID, docID int64) (localPath string, cleanup func(), err error)
}

// docPrefix S3 对象键前缀：uploads/{kbID}/{docID}/。
func docPrefix(kbID, docID int64) string {
	return fmt.Sprintf("uploads/%d/%d/", kbID, docID)
}

// ---- LocalStore ----

// LocalStore 本地目录存储：{root}/{kbID}/{docID}。
type LocalStore struct {
	root string
}

// NewLocalStore 构造本地存储（root 与 UPLOAD_DIR 同源）。
func NewLocalStore(root string) *LocalStore { return &LocalStore{root: root} }

// SaveDoc 逐文件写入 {root}/{kbID}/.staging-* 暂存目录，全部写完后整体改名到
// {root}/{kbID}/{docID}（同盘目录改名，原子）。与旧 createOneUpload 语义一致：
// Windows 下目标目录残留（os.Rename 会报 Access is denied）先 RemoveAll 清除，
// 任一步失败清理暂存目录，不留半个文件。
func (s *LocalStore) SaveDoc(_ context.Context, kbID, docID int64, files []File) error {
	kbDir := filepath.Join(s.root, strconv.FormatInt(kbID, 10))
	if err := os.MkdirAll(kbDir, 0o750); err != nil {
		return fmt.Errorf("创建上传目录: %w", err)
	}
	staging, err := os.MkdirTemp(kbDir, ".staging-")
	if err != nil {
		return fmt.Errorf("创建上传暂存目录: %w", err)
	}
	// 失败路径清理暂存目录；改名成功后该路径已不存在，RemoveAll 为无害空操作。
	defer func() { _ = os.RemoveAll(staging) }()
	for _, f := range files {
		target := filepath.Join(staging, filepath.FromSlash(f.Name))
		if dir := filepath.Dir(target); dir != staging {
			if err := os.MkdirAll(dir, 0o750); err != nil {
				return fmt.Errorf("创建上传文件目录: %w", err)
			}
		}
		if err := os.WriteFile(target, f.Content, 0o600); err != nil {
			return fmt.Errorf("写入上传文件: %w", err)
		}
	}
	final := filepath.Join(kbDir, strconv.FormatInt(docID, 10))
	// docID 为本次新建文档 ID，该路径不可能有合法内容；路径不存在时 RemoveAll 返回 nil，无害。
	if err := os.RemoveAll(final); err != nil {
		return fmt.Errorf("清除上传落地目录残留: path=%s: %w", final, err)
	}
	if err := os.Rename(staging, final); err != nil {
		return fmt.Errorf("落地上传文件: dst=%s src=%s: %w", final, staging, err)
	}
	return nil
}

// DeleteDoc 删除 {root}/{kbID}/{docID} 目录（幂等，不存在时 no-op）。
func (s *LocalStore) DeleteDoc(_ context.Context, kbID, docID int64) error {
	return os.RemoveAll(filepath.Join(s.root, strconv.FormatInt(kbID, 10), strconv.FormatInt(docID, 10)))
}

// EnsureLocal 内容即本地目录 {root}/{kbID}/{docID}；清理函数为空操作。
func (s *LocalStore) EnsureLocal(_ context.Context, kbID, docID int64) (localPath string, cleanup func(), err error) {
	local := filepath.Join(s.root, strconv.FormatInt(kbID, 10), strconv.FormatInt(docID, 10))
	return local, func() {}, nil
}

// ---- S3Store ----

// s3Client S3 客户端最小操作集（SaveDoc/EnsureLocal/DeleteDoc 所需）。
// 生产由 minioAdapter 适配 minio.Client；测试注入 fake。
type s3Client interface {
	Put(ctx context.Context, bucket, key string, data []byte) error
	Get(ctx context.Context, bucket, key string) ([]byte, error)
	List(ctx context.Context, bucket, prefix string) ([]string, error)
	Remove(ctx context.Context, bucket, key string) error
}

// S3Store 对象存储（minio 兼容）实现。
type S3Store struct {
	bucket string
	cli    s3Client
}

// NewS3Store 构造 S3 存储（endpoint 形如 host:port，不含 scheme）。
func NewS3Store(endpoint, bucket, accessKey, secretKey string, useSSL bool) (*S3Store, error) {
	cli, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("初始化 S3 客户端: %w", err)
	}
	return newS3Store(bucket, &minioAdapter{cli: cli}), nil
}

// newS3Store 底层构造（cli 为 s3Client 抽象；测试注入 fake）。
func newS3Store(bucket string, cli s3Client) *S3Store {
	return &S3Store{bucket: bucket, cli: cli}
}

// minioAdapter minio.Client → s3Client 适配。
type minioAdapter struct {
	cli *minio.Client
}

func (a *minioAdapter) Put(ctx context.Context, bucket, key string, data []byte) error {
	_, err := a.cli.PutObject(ctx, bucket, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: "application/octet-stream"})
	return err
}

func (a *minioAdapter) Get(ctx context.Context, bucket, key string) ([]byte, error) {
	obj, err := a.cli.GetObject(ctx, bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = obj.Close() }()
	return io.ReadAll(obj)
}

func (a *minioAdapter) List(ctx context.Context, bucket, prefix string) ([]string, error) {
	var keys []string
	for obj := range a.cli.ListObjects(ctx, bucket, minio.ListObjectsOptions{Prefix: prefix, Recursive: true}) {
		if obj.Err != nil {
			return nil, obj.Err
		}
		keys = append(keys, obj.Key)
	}
	return keys, nil
}

func (a *minioAdapter) Remove(ctx context.Context, bucket, key string) error {
	return a.cli.RemoveObject(ctx, bucket, key, minio.RemoveObjectOptions{})
}

// SaveDoc 逐对象 Put 到 uploads/{kbID}/{docID}/<name>；任一失败回滚已 Put 对象。
func (s *S3Store) SaveDoc(ctx context.Context, kbID, docID int64, files []File) error {
	prefix := docPrefix(kbID, docID)
	put := make([]string, 0, len(files)) // 已 Put 的对象键，失败时回滚
	for _, f := range files {
		key := prefix + f.Name
		if err := s.cli.Put(ctx, s.bucket, key, f.Content); err != nil {
			s.rollback(ctx, put)
			return fmt.Errorf("上传对象 %s: %w", key, err)
		}
		put = append(put, key)
	}
	return nil
}

// rollback 回滚已 Put 对象（尽力而为，失败不阻断调用方拿到的原始错误）。
func (s *S3Store) rollback(ctx context.Context, keys []string) {
	for _, key := range keys {
		_ = s.cli.Remove(ctx, s.bucket, key)
	}
}

// DeleteDoc 删除前缀 uploads/{kbID}/{docID}/ 下全部对象（幂等，无对象时 no-op）。
func (s *S3Store) DeleteDoc(ctx context.Context, kbID, docID int64) error {
	keys, err := s.cli.List(ctx, s.bucket, docPrefix(kbID, docID))
	if err != nil {
		return fmt.Errorf("列出上传对象: %w", err)
	}
	for _, key := range keys {
		if err := s.cli.Remove(ctx, s.bucket, key); err != nil {
			return fmt.Errorf("删除对象 %s: %w", key, err)
		}
	}
	return nil
}

// EnsureLocal 把前缀下对象拉到临时目录（保持相对路径），返回临时目录与 RemoveAll 清理函数。
func (s *S3Store) EnsureLocal(ctx context.Context, kbID, docID int64) (localPath string, cleanup func(), err error) {
	prefix := docPrefix(kbID, docID)
	keys, err := s.cli.List(ctx, s.bucket, prefix)
	if err != nil {
		return "", nil, fmt.Errorf("列出上传对象: %w", err)
	}
	tmp, err := os.MkdirTemp("", "wp-blob-")
	if err != nil {
		return "", nil, fmt.Errorf("创建上传临时目录: %w", err)
	}
	cleanup = func() { _ = os.RemoveAll(tmp) }
	for _, key := range keys {
		data, err := s.cli.Get(ctx, s.bucket, key)
		if err != nil {
			cleanup()
			return "", nil, fmt.Errorf("下载对象 %s: %w", key, err)
		}
		// 相对路径 = 键去掉文档前缀；对象键固定用 /，落盘时转为本地分隔符
		rel := strings.TrimPrefix(strings.TrimPrefix(key, prefix), "/")
		if rel == "" {
			continue
		}
		target := filepath.Join(tmp, filepath.FromSlash(rel))
		if dir := filepath.Dir(target); dir != tmp {
			if err := os.MkdirAll(dir, 0o750); err != nil {
				cleanup()
				return "", nil, fmt.Errorf("创建临时目录: %w", err)
			}
		}
		if err := os.WriteFile(target, data, 0o600); err != nil {
			cleanup()
			return "", nil, fmt.Errorf("写入临时文件 %s: %w", target, err)
		}
	}
	return tmp, cleanup, nil
}

// ---- FromConfig ----

// FromConfig 按 BLOB_BACKEND 构造存储：local（默认，大小写不敏感/空值均 local）→
// NewLocalStore(UPLOAD_DIR)；s3 → NewS3Store（BLOB_S3_* 配置）。
func FromConfig(cfg *config.Config) (Store, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.BlobBackend)) {
	case "", "local":
		return NewLocalStore(cfg.UploadDir), nil
	case "s3":
		return NewS3Store(cfg.BlobS3Endpoint, cfg.BlobS3Bucket,
			cfg.BlobS3AccessKey, cfg.BlobS3SecretKey, cfg.BlobS3UseSSL)
	default:
		return nil, fmt.Errorf("BLOB_BACKEND 非法: %q（支持 local | s3）", cfg.BlobBackend)
	}
}
