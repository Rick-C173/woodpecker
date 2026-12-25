// 本文件由 document.go 拆分（阶段四-11）：任务编排（新建/入队/回滚/重试/重建/定时同步/置顶）主题。
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// newDocAndTask 创建文档 + 排队任务并入队；返回文档 ID。
//
// 顺序（审计 P1-9）：CreateDocument + CreateTask **同一事务** → beforeEnqueue（可选，上传场景
// 用它把已落盘的文件改名到 {docID} 目录）→ Enqueue。
// 任一步失败**整条回滚**：删除刚建的文档（ingest_tasks 由外键 ON DELETE CASCADE 一并删除），
// 不留下「status=待处理」的僵尸文档——Retry 只接受 failed 态，僵尸文档用户既看不到失败也重试不了。
// 回滚后用户可直接重新提交，故不采用「置 failed 允许 Retry」的第二方案（省一次人工重试）。
func (s *DocumentService) newDocAndTask(ctx context.Context, d *model.Document, taskType int16, ip string,
	beforeEnqueue func(docID int64) error) (int64, error) {
	now := s.now()
	d.CreatedAt, d.UpdatedAt = now, now
	d.Status = model.DocStatusPending
	t := &model.IngestTask{Type: taskType, Status: model.TaskStatusQueued, CreatedAt: now, QueuedAt: &now}
	if err := s.docs.CreateDocumentWithTask(ctx, d, t); err != nil {
		return 0, err
	}
	if beforeEnqueue != nil {
		if err := beforeEnqueue(d.ID); err != nil {
			s.rollbackNewDoc(ctx, d.ID)
			return 0, err
		}
	}
	if err := s.queue.EnqueueIngest(ctx, t.ID); err != nil {
		s.rollbackNewDoc(ctx, d.ID)
		return 0, fmt.Errorf("任务入队: %w", err)
	}
	s.audit.Record(ctx, &d.CreatedBy, "document.create", "document", &d.ID,
		map[string]any{"type": d.Type, "name": d.Name}, ip)
	return d.ID, nil
}

// rollbackNewDoc 补偿回滚：删除刚创建的文档（任务随外键级联删除）。
// 用 WithoutCancel：请求已断连/超时也必须完成补偿，否则照样留僵尸文档；
// 回滚失败只记日志，不覆盖调用方已拿到的原始错误。
func (s *DocumentService) rollbackNewDoc(ctx context.Context, docID int64) {
	if docID <= 0 {
		return
	}
	if err := s.docs.DeleteDocument(context.WithoutCancel(ctx), docID); err != nil {
		slog.Error("回滚新建文档失败", "doc_id", docID, "err", err)
	}
}

// Retry 重试失败文档（编辑者+，R3：产生全新任务，不续用旧任务）。
func (s *DocumentService) Retry(ctx context.Context, actorID, kbID, docID int64, ip string) error {
	d, err := s.getOwned(ctx, kbID, docID)
	if err != nil {
		return err
	}
	if d.Status != model.DocStatusFailed {
		return NewServiceError(CodeValidation, "仅失败状态的文档可重试")
	}
	return s.enqueueNewTask(ctx, &actorID, d, model.TaskTypeFull, ip)
}

// Reindex 重建索引（管理者+）：仅已就绪态。
func (s *DocumentService) Reindex(ctx context.Context, actorID, kbID, docID int64, ip string) error {
	d, err := s.getOwned(ctx, kbID, docID)
	if err != nil {
		return err
	}
	if d.Status != model.DocStatusReady {
		return NewServiceError(CodeValidation, "仅已就绪的文档可重建索引")
	}
	return s.enqueueNewTask(ctx, &actorID, d, model.TaskTypeFull, ip)
}

// ReindexAll 全库重建索引（管理员；三期切换向量模型后使用）。
// 仅对已就绪文档入队全量重建；已有运行中任务的文档跳过。返回入队数量。
func (s *DocumentService) ReindexAll(ctx context.Context, actorID, kbID int64, ip string) (int, error) {
	ids, err := s.docs.ListReadyIDsByKB(ctx, kbID)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		d, derr := s.docs.GetDocumentByID(ctx, id)
		if derr != nil {
			return n, derr
		}
		running, rerr := s.docs.HasRunningTask(ctx, id)
		if rerr != nil {
			return n, rerr
		}
		if running {
			continue
		}
		if eerr := s.enqueueNewTask(ctx, &actorID, d, model.TaskTypeFull, ip); eerr != nil {
			return n, eerr
		}
		n++
	}
	s.audit.Record(ctx, &actorID, "kb.reindex_all", "kb", &kbID,
		map[string]any{"enqueued": n}, ip)
	return n, nil
}

// SetAutoSync 开关定时同步（编辑者+，仅 git 类型）：true=worker 按
// GIT_AUTO_SYNC_MINUTES 周期扫描并入队增量 sync（文档内容以 last_commit diff 判定）。
func (s *DocumentService) SetAutoSync(ctx context.Context, actorID, kbID, docID int64, enabled bool, ip string) error {
	d, err := s.getOwned(ctx, kbID, docID)
	if err != nil {
		return err
	}
	if d.Type != model.DocTypeGit {
		return NewServiceError(CodeValidation, "仅 Git 类型文档支持定时同步")
	}
	if d.AutoSync == enabled {
		return nil // 幂等
	}
	if err := s.docs.UpdateDocumentColumns(ctx, d.ID, map[string]any{
		"auto_sync": enabled, "updated_at": s.now(),
	}); err != nil {
		return err
	}
	s.audit.Record(ctx, &actorID, "document.auto_sync_update", "document", &d.ID,
		map[string]any{"enabled": enabled}, ip)
	return nil
}

// SetPinned 置顶/取消置顶（G1 入门清单，管理者+）：列表 pinned 优先；幂等；
// 记审计 document.pin。置顶与内容摄取互不影响（删除文档时置顶随行级联消失）。
func (s *DocumentService) SetPinned(ctx context.Context, actorID, kbID, docID int64, pinned bool, ip string) error {
	d, err := s.getOwned(ctx, kbID, docID)
	if err != nil {
		return err
	}
	if d.Pinned == pinned {
		return nil // 幂等
	}
	if err := s.docs.UpdateDocumentColumns(ctx, d.ID, map[string]any{
		"pinned": pinned, "updated_at": s.now(),
	}); err != nil {
		return err
	}
	s.audit.Record(ctx, &actorID, "document.pin", "document", &d.ID,
		map[string]any{"pinned": pinned}, ip)
	return nil
}

// enqueueNewTask 幂等入队：存在运行中任务 → 409 DOC_TASK_RUNNING（API设计.md §7）。
// HasRunningTask 的「先查后写」只是快速失败路径；并发下由 DB 约束
// uq_ingest_tasks_running（迁移 000006）兜底，冲突经 repo.ErrTaskRunning 映射为同一业务错误（审计 P1-10）。
func (s *DocumentService) enqueueNewTask(ctx context.Context, actorID *int64, d *model.Document, taskType int16, ip string) error {
	running, err := s.docs.HasRunningTask(ctx, d.ID)
	if err != nil {
		return err
	}
	if running {
		return NewServiceError(CodeDocTaskRunning, "该文档已有运行中的摄取任务")
	}
	statusBefore := d.Status
	now := s.now()
	t := &model.IngestTask{DocumentID: d.ID, Type: taskType, Status: model.TaskStatusQueued, CreatedAt: now, QueuedAt: &now}
	// 建任务与文档状态回写在同一事务内完成（P2-11）：文档更新失败则任务一并回滚，不留孤儿 queued；
	// 只局部更新 status/stage/error/updated_at，绝不整行 Save 覆盖并发 SetPinned/SetAutoSync 等修改。
	docUpdates := map[string]any{
		"status": model.DocStatusPending, "stage": nil, "error": nil, "updated_at": now,
	}
	if err := s.docs.CreateTaskAndResetDoc(ctx, t, docUpdates); err != nil {
		if errors.Is(err, repo.ErrTaskRunning) {
			return NewServiceError(CodeDocTaskRunning, "该文档已有运行中的摄取任务")
		}
		return err
	}
	if err := s.queue.EnqueueIngest(ctx, t.ID); err != nil {
		// 补偿：否则 queued 任务会一直占用唯一索引，用户重试/同步全部 409。
		// 任务与文档在同一事务内回到失败态；补偿失败也保留原始入队错误并记日志，
		// 由独立的排队超时清扫（WORKER_QUEUED_TIMEOUT_MINUTES）兜底。
		reason := "任务入队失败：" + err.Error()
		if _, cerr := s.docs.FinishTaskIfQueued(context.WithoutCancel(ctx), t.ID, d.ID,
			map[string]any{"status": model.TaskStatusFailed, "error": reason, "finished_at": s.now()},
			map[string]any{"status": model.DocStatusFailed, "stage": nil, "error": reason, "updated_at": s.now()}); cerr != nil {
			slog.Error("入队失败补偿回滚任务失败", "task_id", t.ID, "doc_id", d.ID, "err", cerr)
		}
		return fmt.Errorf("任务入队: %w", err)
	}
	action := "document.retry"
	switch taskType {
	case model.TaskTypeSync:
		action = "document.sync"
	case model.TaskTypeFull:
		if statusBefore == model.DocStatusReady {
			action = "document.reindex"
		}
	}
	s.audit.Record(ctx, actorID, action, "document", &d.ID,
		map[string]any{"task_id": t.ID, "task_type": taskType}, ip)
	return nil
}

// getOwned 校验文档属于该知识库（非本库文档 404 不泄露）。
func (s *DocumentService) getOwned(ctx context.Context, kbID, docID int64) (*model.Document, error) {
	d, err := s.docs.GetDocumentByID(ctx, docID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "文档不存在")
		}
		return nil, err
	}
	if d.KBID != kbID {
		return nil, NewServiceError(CodeNotFound, "文档不存在")
	}
	return d, nil
}
