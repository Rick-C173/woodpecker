// 本文件由 pipeline.go 拆分（阶段四-11）：切块/批量向量化/事务写入（fencing 阶段函数）主题。
package worker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"unicode/utf8"

	"woodpecker/internal/llm"
	"woodpecker/internal/model"
	"woodpecker/internal/rag"
)

// embedBatchSize 向量化批大小（技术选型：batch ≈32）。
const embedBatchSize = 32

// ErrTaskFenced 任务已被僵尸回收/终结，本次写入必须放弃（由接管的新任务负责）。
// 不视为失败：asynq 不应重投——重投只会再次被 fencing 拒绝。
var ErrTaskFenced = errors.New("任务已被先行终结，放弃写入")

type chunkGroup struct {
	filePath string
	// meta 文件清单元数据（含 content_hash），必须与 chunks 在同一事务内落库（审查 #1 补强）。
	// 不能在切块阶段单独 UpsertFile：hash 先落库会让新任务跳过该文件，而它的 chunks 可能没写，
	// 文档会永久缺块。
	meta   *model.DocumentFile
	chunks []model.Chunk
}

// buildChunks 切块并维护文件清单；返回按文件分组、待向量化的分块。
// isSync=true 时做文件级增量：hash 未变的文件跳过切块与向量化；远端已删除的清理分块与清单。
// 注意：本函数**不删除**变更文件的旧分块——旧块要等新块向量化成功后才删（见 embedAndStore）。
// 受支持文件的清单元数据**不在此处落库**：必须与 chunks 在同一事务内写入（fencing，审查 #1 补强）。
func (p *Pipeline) buildChunks(ctx context.Context, taskID int64, d *model.Document, res *rag.FetchResult, isSync bool) (groups []chunkGroup, fileCount int, totalSize int64, keepPaths []string, err error) {
	// 快速失败：任务已被回收时不必再做切块（严格并发保护由写入事务内的行锁提供）。
	if ok, err := p.docs.IsTaskRunning(ctx, taskID); err != nil {
		return nil, 0, 0, nil, err
	} else if !ok {
		return nil, 0, 0, nil, ErrTaskFenced
	}
	existing := map[string]model.DocumentFile{}
	if isSync {
		files, err := p.docs.ListFiles(ctx, d.ID)
		if err != nil {
			return nil, 0, 0, nil, err
		}
		for _, f := range files {
			existing[f.Path] = f
		}
	}

	// 远端已删除：清分块 + 清清单（内容已不存在，无需等向量化）
	var removed []string
	if isSync {
		for fp := range existing {
			if _, ok := fetchPath(res, fp); !ok {
				removed = append(removed, fp)
			}
		}
	}

	groups = nil
	fileCount = len(res.Files) + len(res.Excluded) + len(res.Oversized)
	totalSize = 0

	// 排除文件 → "已排除"标记
	marks := make([]*model.DocumentFile, 0, len(res.Excluded)+len(res.Oversized))
	for _, fp := range res.Excluded {
		marks = append(marks, &model.DocumentFile{
			DocumentID: d.ID, Path: fp, Status: model.FileStatusExcluded, UpdatedAt: p.now(),
		})
	}
	// 超大文件 → "失败"标记
	for _, fp := range res.Oversized {
		msg := "超过单文件 5MB 上限"
		marks = append(marks, &model.DocumentFile{
			DocumentID: d.ID, Path: fp, Status: model.FileStatusFailed, Error: &msg, UpdatedAt: p.now(),
		})
	}
	// 删除与标记必须与分块写入同样受 fencing 保护（审查 #5）：
	// 否则被回收的僵尸 worker 仍能删掉新任务刚写入的文件与分块。
	if len(removed) > 0 || len(marks) > 0 {
		applied, err := p.docs.MaintainFilesIfTaskRunning(ctx, taskID, d.ID, removed, marks)
		if err != nil {
			return nil, 0, 0, nil, err
		}
		if !applied {
			return nil, 0, 0, nil, ErrTaskFenced
		}
	}

	// 受支持文件：切块（清单元数据随分块在写入事务内落库，避免 hash 先行导致新任务跳过该文件）
	for _, sf := range res.Files {
		// 统一清洗为合法 UTF-8 文本（GBK/UTF-16/非法字节/NUL），避免切块后写 PG TEXT 报 22021/22001 系列错误。
		sf.Content = []byte(rag.ToUTF8Text(sf.Content))
		totalSize += int64(len(sf.Content))
		hash := contentHash(sf.Content)
		if old, ok := existing[sf.Path]; ok && old.ContentHash != nil && *old.ContentHash == hash {
			// 未变更：跳过切块与向量化（同步只处理变更文件；其既有分块保持不动）
			continue
		}
		g := chunkGroup{
			filePath: sf.Path,
			meta: &model.DocumentFile{
				DocumentID: d.ID, Path: sf.Path, Status: model.FileStatusIndexed,
				Language: langPtr(sf.Path), Size: sizePtr(int64(len(sf.Content))),
				ContentHash: &hash, UpdatedAt: p.now(),
			},
		}
		for i, b := range rag.Chunk(rag.ContentKind(sf.Path), string(sf.Content)) {
			// chunk_index 为**文件内序号**（唯一键 UNIQUE(document_id, file_path, chunk_index)）；
			// file_id 由写入事务 upsert 后回填（切块阶段还没有文件 ID）
			g.chunks = append(g.chunks, makeChunk(d, 0, sf.Path, b, i))
		}
		groups = append(groups, g)
	}
	// 全量替换的完整保留集合：受支持文件 + 排除/超大标记。
	// 未变更文件在全量模式下也会生成 meta（existing 仅 sync 读取），因此可直接使用。
	keepPaths = make([]string, 0, len(res.Files)+len(marks))
	for _, sf := range res.Files {
		keepPaths = append(keepPaths, sf.Path)
	}
	for _, f := range marks {
		keepPaths = append(keepPaths, f.Path)
	}
	return groups, fileCount, totalSize, keepPaths, nil
}

// makeChunk 组装单块（标题路径前缀进内容，增强检索上下文）。
// index 为**文件内序号**（与迁移 000003 的 UNIQUE(document_id, file_path, chunk_index) 对应）。
func makeChunk(d *model.Document, fileID int64, filePath string, b rag.ChunkBlock, index int) model.Chunk {
	content := b.Content
	hp := b.HeadingPath
	if hp != "" {
		content = hp + "\n" + content
	} else {
		hp = ""
	}
	tc := utf8.RuneCountInString(content)
	ls, le := b.LineStart, b.LineEnd
	c := model.Chunk{
		DocumentID: d.ID, KBID: d.KBID,
		Content: content, ChunkIndex: index,
		TokenCount: &tc, FilePath: &filePath,
		LineStart: &ls, LineEnd: &le,
	}
	if fileID > 0 {
		c.FileID = &fileID
	}
	if hp != "" {
		c.HeadingPath = &hp
	}
	return c
}

// embedAndStore 批量向量化后入库。
//   - 全量摄取：整篇替换（ReplaceDocumentChunks，事务内先删后插，重建期间读请求只看旧快照）。
//   - 增量同步：逐文件「先 embed 成功 → 再删旧块 → 插新块」，未变更文件的分块完全不动（P0-1）；
//     顺序很关键：embedding 失败时必须保留旧块，否则「同步期间问答使用旧内容不受影响」不成立。
//   - 增量同步且本轮无任何待向量化块：只要有变更文件（groups 非空）就仍按其路径删旧块
//     （变更后切不出块的文件必须清空旧块），groups 为空才是「本轮无变更文件」。
func (p *Pipeline) embedAndStore(ctx context.Context, taskID int64, d *model.Document, groups []chunkGroup, isSync bool, keepPaths []string) error {
	// flat 指向各组底层的元素，向量回填无需二次拷贝
	var flat []*model.Chunk
	for gi := range groups {
		for ci := range groups[gi].chunks {
			flat = append(flat, &groups[gi].chunks[ci])
		}
	}
	// 两条写入路径都带 fencing（审查 #1 补强）：事务内校验任务仍 running，
	// 文件元数据与分块同事务落库；任务已被回收时 applied=false，立即中止交给接管者。
	writeSync := func() error {
		for _, g := range groups {
			applied, err := p.docs.ReplaceFileChunksIfTaskRunning(ctx, taskID, d.ID, g.filePath, g.meta, g.chunks)
			if err != nil {
				return err
			}
			if !applied {
				return ErrTaskFenced
			}
		}
		return nil
	}
	writeFull := func(chunks []model.Chunk) error {
		files := make([]*model.DocumentFile, 0, len(groups))
		for _, g := range groups {
			if g.meta != nil {
				files = append(files, g.meta)
			}
		}
		applied, err := p.docs.ReplaceDocumentChunksIfTaskRunning(ctx, taskID, d.ID, files, chunks, keepPaths)
		if err != nil {
			return err
		}
		if !applied {
			return ErrTaskFenced
		}
		return nil
	}
	if len(flat) == 0 {
		if isSync {
			// 本轮没有需要向量化的块，但 groups 非空说明有「变更后切不出块」的文件（典型：内容被清空）。
			// 必须在该文件的事务里同步更新 hash 并删旧块，否则已删除的内容永久可被检索命中（8-2）。
			return writeSync()
		}
		return writeFull(nil)
	}
	var cfg llm.ResolvedConfig
	var err error
	if r, ok := p.resolver.(kbEmbeddingResolver); ok {
		cfg, err = r.ResolveEmbedding(ctx, d.KBID)
	} else {
		cfg, err = p.resolver.GetDefault(ctx, model.ModelPurposeEmbedding)
	}
	if err != nil {
		return fmt.Errorf("获取向量化模型: %w", err)
	}
	// 记录每块所用向量模型：切换库级模型后，旧向量不再参与向量检索（三期）
	var embeddingEntryID *int64
	if cfg.EntryID > 0 {
		id := cfg.EntryID
		embeddingEntryID = &id
	}
	for start := 0; start < len(flat); start += embedBatchSize {
		end := start + embedBatchSize
		if end > len(flat) {
			end = len(flat)
		}
		texts := make([]string, 0, end-start)
		for _, c := range flat[start:end] {
			texts = append(texts, c.Content)
		}
		vecs, err := p.embedder.Embed(ctx, cfg, texts)
		if err != nil {
			return fmt.Errorf("向量化: %w", err)
		}
		if len(vecs) != len(texts) {
			return fmt.Errorf("向量化返回数量不符: 期望 %d 实际 %d", len(texts), len(vecs))
		}
		for i, v := range vecs {
			flat[start+i].Embedding = v
			flat[start+i].EmbeddingEntryID = embeddingEntryID
		}
	}
	if isSync {
		return writeSync()
	}
	all := make([]model.Chunk, 0, len(flat))
	for _, g := range groups {
		all = append(all, g.chunks...)
	}
	return writeFull(all)
}

// markStage 带 fencing 的阶段推进（审查 #5）。
// 返回错误交调用方分流：ErrTaskFenced 中止本次处理；其它临时 DB 错误必须向上返回走重投，
// 不得吞错继续跑（否则任务已 running 而文档仍 pending，僵尸回收后会漏收，P2-12）。
func (p *Pipeline) markStage(ctx context.Context, t *model.IngestTask, d *model.Document, stage int16) error {
	return p.setStage(ctx, t.ID, d, stage)
}

// setStage 更新处理阶段（事务内校验任务仍 running）。
// 不这样做的话，sweeper 已把文档置 failed 后，僵尸 worker 仍会把它覆盖回 processing，
// 随后被写入 fencing 拒绝并放弃，文档将永久停在 processing 且无法 retry（审查 #5）。
func (p *Pipeline) setStage(ctx context.Context, taskID int64, d *model.Document, stage int16) error {
	now := p.now()
	applied, err := p.docs.UpdateDocumentIfTaskRunning(ctx, taskID, d.ID, map[string]any{
		"status": model.DocStatusProcessing, "stage": stage, "updated_at": now,
	})
	if err != nil {
		return err
	}
	if !applied {
		return ErrTaskFenced
	}
	d.Status = model.DocStatusProcessing
	d.Stage = &stage
	d.UpdatedAt = now
	return nil
}

func contentHash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func langPtr(p string) *string {
	l := rag.DetectLanguage(p)
	return &l
}

func sizePtr(s int64) *int64 { return &s }

// fetchPath 查找拉取结果中的路径。
func fetchPath(res *rag.FetchResult, path string) (rag.SourceFile, bool) {
	for _, f := range res.Files {
		if f.Path == path {
			return f, true
		}
	}
	return rag.SourceFile{}, false
}
