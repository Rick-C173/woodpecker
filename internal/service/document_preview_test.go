package service_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
	"woodpecker/internal/service"
)

// newPreviewFile 建文档 + 文件清单，返回文件 ID。
func newPreviewFile(t *testing.T, e *docEnv, docType int16, path string) (int64, int64) {
	t.Helper()
	d := &model.Document{KBID: 1, Type: docType, Name: path, CreatedBy: 1}
	require.NoError(t, e.docs.CreateDocument(context.Background(), d))
	status := model.FileStatusIndexed
	lang := "Markdown"
	f := &model.DocumentFile{DocumentID: d.ID, Path: path, Status: status, Language: &lang}
	require.NoError(t, e.docs.UpsertFile(context.Background(), f))
	return d.ID, f.ID
}

func TestPreviewFileUploadRaw(t *testing.T) {
	e := newDocEnv(t)
	docID, fileID := newPreviewFile(t, e, model.DocTypeUpload, "README.md")

	dir := filepath.Join(e.upload, "1", strconv.FormatInt(docID, 10))
	require.NoError(t, os.MkdirAll(dir, 0o755))
	content := "# 标题\n\n正文内容\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte(content), 0o644))

	out, err := e.svc.PreviewFile(context.Background(), 1, docID, fileID)
	require.NoError(t, err)
	assert.Equal(t, "raw", out.Source)
	assert.Equal(t, content, out.Content)
	assert.False(t, out.Truncated)
	assert.Equal(t, "README.md", out.Path)
	assert.Equal(t, "Markdown", out.Language)
}

func TestPreviewFileIndexedChunksDedupOverlap(t *testing.T) {
	e := newDocEnv(t)
	docID, fileID := newPreviewFile(t, e, model.DocTypeGit, "src/main.go")

	common := strings.Repeat("重叠片段", 6) // 24 rune，超过最小去重阈值
	line1, line2 := 1, 3
	chunks := []model.Chunk{
		{DocumentID: docID, KBID: 1, FileID: &fileID, ChunkIndex: 0, Content: "开头" + common, LineStart: &line1, LineEnd: &line2},
		{DocumentID: docID, KBID: 1, FileID: &fileID, ChunkIndex: 1, Content: common + "下一段", LineStart: &line2, LineEnd: &line2},
	}
	require.NoError(t, e.docs.ReplaceDocumentChunks(context.Background(), docID, chunks))

	out, err := e.svc.PreviewFile(context.Background(), 1, docID, fileID)
	require.NoError(t, err)
	assert.Equal(t, "indexed", out.Source)
	assert.Equal(t, 1, strings.Count(out.Content, common), "重叠片段只保留一次")
	assert.Contains(t, out.Content, "开头")
	assert.Contains(t, out.Content, "下一段")
	assert.False(t, out.Truncated)
}

func TestPreviewFilePermissionsAndValidation(t *testing.T) {
	e := newDocEnv(t)
	docID, fileID := newPreviewFile(t, e, model.DocTypeGit, "a.txt")

	// 文件不属于该文档 → NOT_FOUND
	other := &model.Document{KBID: 1, Type: model.DocTypeGit, Name: "other", CreatedBy: 1}
	require.NoError(t, e.docs.CreateDocument(context.Background(), other))
	_, err := e.svc.PreviewFile(context.Background(), 1, other.ID, fileID)
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)

	// 无分块 → NOT_FOUND（暂无可预览内容）
	_, err = e.svc.PreviewFile(context.Background(), 1, docID, fileID)
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)

	// 已排除文件 → VALIDATION_FAILED
	excluded := &model.DocumentFile{DocumentID: docID, Path: "skip.txt", Status: model.FileStatusExcluded}
	require.NoError(t, e.docs.UpsertFile(context.Background(), excluded))
	_, err = e.svc.PreviewFile(context.Background(), 1, docID, excluded.ID)
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
}

func TestPreviewFileTruncated(t *testing.T) {
	e := newDocEnv(t)
	docID, fileID := newPreviewFile(t, e, model.DocTypeGit, "big.txt")
	line := 1
	chunks := []model.Chunk{
		{DocumentID: docID, KBID: 1, FileID: &fileID, ChunkIndex: 0, Content: strings.Repeat("x", 600<<10), LineStart: &line, LineEnd: &line},
	}
	require.NoError(t, e.docs.ReplaceDocumentChunks(context.Background(), docID, chunks))

	out, err := e.svc.PreviewFile(context.Background(), 1, docID, fileID)
	require.NoError(t, err)
	assert.True(t, out.Truncated)
	assert.LessOrEqual(t, len(out.Content), 512<<10)
}
