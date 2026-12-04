package service

// 文件预览（一期）：按 document_file_id 返回单文件文本内容。
//
// 数据来源：
//   - upload 类型：原始文件仍在上传目录，经 blobstore.EnsureLocal 读取原文（source=raw）；
//   - git / url 类型：原始内容未持久化，按 chunk_index 拼接已入库分块（source=indexed）。
//
// 安全：upload 路径做目录穿越校验；二进制（含 NUL / 非法 UTF-8）不预览；
// 内容截断到 512KB（HTML 预览由前端 sandbox iframe 承担，服务端不做内联渲染）。

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

const (
	// previewMaxBytes 单文件预览内容上限（超出截断并标记 truncated）。
	previewMaxBytes = 512 << 10
	// previewOverlapMaxRunes 重叠去重窗口上限（切块 overlapRunes=100，留足余量）。
	previewOverlapMaxRunes = 400
	// previewOverlapMinRunes 小于该长度的公共前后缀视为噪声，不做去重。
	previewOverlapMinRunes = 20
)

// FilePreview 单文件预览内容。
type FilePreview struct {
	// 仓库内相对路径 / 上传文件名 / 网页标题
	Path string `json:"path"`
	// 语言（代码文件按扩展名推断，可能为空）
	Language string `json:"language,omitempty"`
	// 文本内容（已截断到 512KB）
	Content string `json:"content"`
	// 来源：raw=原始文件，indexed=入库索引快照（git/url 或原文不可用）
	Source string `json:"source"`
	// 是否因体积上限被截断
	Truncated bool `json:"truncated"`
}

var errPreviewBinary = errors.New("二进制文件不支持预览")

// PreviewFile 预览文档内单个文件（成员可读）：upload 优先原文，其余拼接索引快照。
func (s *DocumentService) PreviewFile(ctx context.Context, kbID, docID, fileID int64) (*FilePreview, error) {
	d, err := s.getOwned(ctx, kbID, docID)
	if err != nil {
		return nil, err
	}
	file, err := s.docs.GetFileByID(ctx, fileID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "文件不存在")
		}
		return nil, err
	}
	if file.DocumentID != docID {
		return nil, NewServiceError(CodeNotFound, "文件不存在")
	}
	if file.Status != model.FileStatusIndexed {
		return nil, NewServiceError(CodeValidation, "仅已索引文件可预览")
	}
	out := &FilePreview{Path: file.Path, Source: "indexed"}
	if file.Language != nil {
		out.Language = *file.Language
	}

	if d.Type == model.DocTypeUpload {
		content, truncated, rerr := s.readUploadPreview(ctx, d, file.Path)
		if rerr == nil {
			out.Content = content
			out.Truncated = truncated
			out.Source = "raw"
			return out, nil
		}
		if errors.Is(rerr, errPreviewBinary) {
			return nil, NewServiceError(CodeValidation, "二进制文件暂不支持预览")
		}
		// 原文不可用（S3 未物化 / 文件缺失）→ 回退索引快照
	}

	chunks, err := s.docs.ListChunksByFile(ctx, docID, fileID)
	if err != nil {
		return nil, err
	}
	if len(chunks) == 0 {
		return nil, NewServiceError(CodeNotFound, "该文件暂无可预览内容")
	}
	out.Content, out.Truncated = stitchChunks(chunks)
	return out, nil
}

// readUploadPreview 读取上传原文（≤512KB，UTF-8 文本）。
func (s *DocumentService) readUploadPreview(ctx context.Context, d *model.Document, relPath string) (content string, truncated bool, err error) {
	local, cleanup, err := s.blobs.EnsureLocal(ctx, d.KBID, d.ID)
	if err != nil {
		return "", false, err
	}
	defer cleanup()

	rel := filepath.FromSlash(relPath)
	if rel == "" || filepath.IsAbs(rel) {
		return "", false, os.ErrInvalid
	}
	full := filepath.Join(local, rel)
	within, rerr := filepath.Rel(local, full)
	if rerr != nil || within == ".." || strings.HasPrefix(within, ".."+string(os.PathSeparator)) {
		return "", false, os.ErrInvalid
	}

	f, err := os.Open(full)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, previewMaxBytes+1))
	if err != nil {
		return "", false, err
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return "", false, errPreviewBinary
	}
	if len(data) > previewMaxBytes {
		return trimToValidUTF8(string(data[:previewMaxBytes])), true, nil
	}
	return string(data), false, nil
}

// stitchChunks 按 chunk_index 顺序拼接分块：相邻切分块去重叠，独立段落补空行。
func stitchChunks(chunks []model.Chunk) (string, bool) {
	var b strings.Builder
	prevEnd := 0
	for i, c := range chunks {
		piece := c.Content
		if i > 0 {
			if n := overlapSuffixPrefix(b.String(), piece); n > 0 {
				piece = piece[n:]
			} else if c.LineStart != nil && *c.LineStart > 0 && prevEnd > 0 && *c.LineStart <= prevEnd+1 {
				piece = "\n" + piece
			} else {
				piece = "\n\n" + piece
			}
		}
		if b.Len()+len(piece) > previewMaxBytes {
			remain := previewMaxBytes - b.Len()
			if remain > 0 {
				b.WriteString(trimToValidUTF8(piece[:remain]))
			}
			return b.String(), true
		}
		b.WriteString(piece)
		if c.LineEnd != nil && *c.LineEnd > 0 {
			prevEnd = *c.LineEnd
		} else if c.LineStart != nil {
			prevEnd = *c.LineStart + strings.Count(c.Content, "\n")
		}
	}
	return b.String(), false
}

// overlapSuffixPrefix 返回 prev 后缀与 next 前缀的最长公共长度（字节）；不足阈值返回 0。
func overlapSuffixPrefix(prev, next string) int {
	p := []rune(prev)
	if len(p) > previewOverlapMaxRunes {
		p = p[len(p)-previewOverlapMaxRunes:]
	}
	n := []rune(next)
	if len(n) > previewOverlapMaxRunes {
		n = n[:previewOverlapMaxRunes]
	}
	limit := len(p)
	if len(n) < limit {
		limit = len(n)
	}
	for l := limit; l >= previewOverlapMinRunes; l-- {
		match := string(p[len(p)-l:])
		if match == string(n[:l]) {
			return len(match)
		}
	}
	return 0
}

// trimToValidUTF8 截断到合法 UTF-8 边界（避免切坏多字节字符）。
func trimToValidUTF8(s string) string {
	for s != "" && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
