// 本文件由 document.go 拆分（阶段四-11）：上传接入（FR-04）主题。
package service

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"woodpecker/internal/blobstore"
	"woodpecker/internal/httpx"
	"woodpecker/internal/model"
	"woodpecker/internal/rag"
)

// UploadFile 上传的单个文件（handler 解析 multipart 后传入）。
type UploadFile struct {
	Filename string
	Content  []byte
}

// CreateUpload 上传文件（编辑者+，FR-04）：每文件一个文档；不支持格式逐个报 DOC_002。
//
// 单文件处理顺序（审计 P1-9：先落盘 → 后入库 → 再入队）：
//  1. 校验（文件名/格式/大小/路径穿越）
//  2. CreateDocument + CreateTask 同一事务
//  3. 事务回调内 blobs.SaveDoc 落盘：Local 为暂存目录 os.Rename 到 {uploadDir}/{kbID}/{docID}
//     （同盘改名，原子；写完即完整落盘，不会出现半个文件），失败即回滚文档
//  4. Enqueue
//
// 关键点：**入队在文件就位之后**——worker 并发 4，先入队会出现「任务已取到、文件还不存在」的拉取失败。
// 任一步失败整条回滚（删文档 + blobs.DeleteDoc 清内容），库中不留 status=待处理 的僵尸文档。
func (s *DocumentService) CreateUpload(ctx context.Context, actorID, kbID int64, files []UploadFile, ip string) ([]*DocumentItem, []ServiceError, error) {
	if len(files) == 0 {
		return nil, nil, NewServiceError(CodeValidation, "至少上传一个文件")
	}
	if len(files) > maxUploadFiles {
		return nil, nil, NewServiceError(CodeDocRepoTooLarge, fmt.Sprintf("单次上传不超过 %d 个文件", maxUploadFiles))
	}
	if err := s.checkKBCapacity(ctx, kbID); err != nil {
		return nil, nil, err
	}
	var items []*DocumentItem
	var rejected []ServiceError
	for _, f := range files {
		name := filepath.ToSlash(filepath.Base(f.Filename))
		if name == "" || name == "." || strings.Contains(name, "..") {
			rejected = append(rejected, *NewServiceError(CodeValidation, "文件名非法"))
			continue
		}
		if !rag.IsSupportedExt(name) {
			rejected = append(rejected, *NewServiceError(httpx.CodeDocFormatNoSupport, fmt.Sprintf("%s：格式不支持", name)))
			continue
		}
		if len(f.Content) > maxUploadFileBytes {
			rejected = append(rejected, *NewServiceError(CodeDocRepoTooLarge, fmt.Sprintf("%s：超过单文件 5MB 上限", name)))
			continue
		}
		item, err := s.createOneUpload(ctx, actorID, kbID, name, f.Content, ip)
		if err != nil {
			return nil, rejected, err
		}
		items = append(items, item)
	}
	return items, rejected, nil
}

// createOneUpload 单个上传文件的「落盘 → 入库 → 入队」，失败整条回滚。
// 落盘由 blobs.SaveDoc 在入库事务的回调内完成：Local 为 {uploadDir}/{kbID}/.staging-*
// 暂存目录 → 原子改名到 {docID}（同盘目录改名，不会留半个文件）；S3 为逐对象提交。
// 关键不变量（审计 P1-9）：回调在入队之前执行——**入队在文件就位之后**，
// worker（并发 4）取到任务时文件必定已就位。
func (s *DocumentService) createOneUpload(ctx context.Context, actorID, kbID int64, name string, content []byte, ip string) (*DocumentItem, error) {
	d := &model.Document{KBID: kbID, Type: model.DocTypeUpload, Name: name, CreatedBy: actorID}
	files := []blobstore.File{{Name: name, Content: content}}
	id, err := s.newDocAndTask(ctx, d, model.TaskTypeFull, ip, func(docID int64) error {
		return s.blobs.SaveDoc(ctx, kbID, docID, files)
	})
	if err != nil {
		// 文档行已被回滚（rollbackNewDoc）；已落地的上传内容一并清掉（不留孤儿目录）。
		// d.ID > 0 表示文档行曾成功创建（落盘/入队阶段失败）；0 表示建文档本身失败，
		// 内容从未落地，无需清理。WithoutCancel：请求断连/超时也要完成补偿（与回滚同理由）。
		if d.ID > 0 {
			if derr := s.blobs.DeleteDoc(context.WithoutCancel(ctx), kbID, d.ID); derr != nil {
				slog.Warn("回滚上传文件失败", "kb_id", kbID, "doc_id", d.ID, "err", derr)
			}
		}
		return nil, err
	}
	return s.itemOf(d, id, model.KBRoleEditor), nil
}
