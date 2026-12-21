package repo

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
)

// pgvector 的 HNSW 索引要求显式维度，且 vector/halfvec 类型的上限不同。
// 这里按“知识库 + 模型条目 + 维度”创建部分表达式索引：
//
//	(embedding::vector(N)) vector_cosine_ops
//	WHERE kb_id = kbID AND embedding_entry_id = entryID AND embedding_dim = N
//
// 查询中的表达式和条件必须与索引完全一致，PostgreSQL 才可能选中该部分索引。
// entryID=0 的兼容路径省略模型条件，对应“知识库 + 维度”索引。
// 超过 2000 维或创建失败时不建索引，仍可精确扫描。
const maxHNSWVectorDims = 2000

var vectorIndexMu sync.Mutex

func vectorIndexName(kbID, entryID int64, dim int) string {
	return fmt.Sprintf("idx_chunks_hnsw_kb_%d_e_%d_d_%d", kbID, entryID, dim)
}

// ensureVectorIndex 在首次检索某知识库/模型/维度时幂等创建 HNSW 索引。
// 不能把它放进启动迁移：新知识库、模型条目和实际维度可能在启动后才产生。
// 创建失败只降级为顺序扫描，不影响检索正确性；告警便于运维发现高维/权限问题。
func (r *SearchRepo) ensureVectorIndex(ctx context.Context, kbID, entryID int64, dim int) {
	if kbID <= 0 || dim <= 0 || dim > maxHNSWVectorDims || isSQLiteDB(r.db) {
		return
	}
	name := vectorIndexName(kbID, entryID, dim)
	vectorIndexMu.Lock()
	defer vectorIndexMu.Unlock()

	var exists bool
	if err := r.db.WithContext(ctx).Raw(
		"SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE schemaname = current_schema() AND indexname = ?)", name,
	).Scan(&exists).Error; err != nil {
		slog.Warn("检查向量 HNSW 索引失败，本次使用精确扫描", "index", name, "error", err)
		return
	}
	if exists {
		return
	}
	entryPredicate := ""
	if entryID > 0 {
		entryPredicate = fmt.Sprintf(" AND embedding_entry_id = %d", entryID)
	}
	sql := fmt.Sprintf(`CREATE INDEX IF NOT EXISTS %s ON chunks
		USING hnsw ((embedding::vector(%d)) vector_cosine_ops)
		WITH (m = 16, ef_construction = 64)
		WHERE kb_id = %d%s AND embedding_dim = %d`, name, dim, kbID, entryPredicate, dim)
	if err := r.db.WithContext(ctx).Exec(sql).Error; err != nil {
		// 并发创建/权限不足/pgvector 版本不支持表达式索引都不应让问答失败。
		slog.Warn("创建向量 HNSW 部分索引失败，降级为精确扫描", "index", name, "kb_id", kbID, "entry_id", entryID, "dim", dim, "error", err)
		return
	}
	slog.Info("已创建向量 HNSW 部分索引", "index", name, "kb_id", kbID, "entry_id", entryID, "dim", dim)
}
