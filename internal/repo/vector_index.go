package repo

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"gorm.io/gorm"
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

// vectorIndexKey 进程内缓存键（本进程已确认存在的 (kb, entry, dim) HNSW 索引）。
type vectorIndexKey struct {
	kbID, entryID int64
	dim           int
}

var (
	// hnswKnown 已确认索引存在的缓存：查询热路径只做 O(1) 内存 Load，不抢互斥锁、不查 pg_indexes。
	// 部分索引建在 chunks 表上（谓词 kb_id=? AND embedding_dim=?），不随知识库删除而删除，故缓存长期有效。
	hnswKnown sync.Map
	// hnswInflight 按 key 单飞：同一索引同一时刻最多一个后台检查/创建任务。
	hnswInflight sync.Map
	// hnswRetryAfter 失败退避：创建失败后 10 分钟内不重复尝试，避免热查询持续触发后台 DDL 风暴。
	hnswRetryAfter sync.Map
)

const vectorIndexRetryBackoff = 10 * time.Minute

func vectorIndexName(kbID, entryID int64, dim int) string {
	return fmt.Sprintf("idx_chunks_hnsw_kb_%d_e_%d_d_%d", kbID, entryID, dim)
}

// ensureVectorIndexAsync 非阻塞地确保 HNSW 部分索引存在（P2-15）：
//   - 查询热路径只做一次无锁内存缓存查询，绝不阻塞等待锁、绝不在请求 ctx 内同步建索引；
//   - 未命中缓存时异步启动后台任务：先查一次 pg_indexes，不存在则用 CREATE INDEX CONCURRENTLY IF NOT EXISTS
//     在非事务连接上后台建索引（CONCURRENTLY 不能在事务块内执行），不阻塞读写与摄取；
//   - 后台任务不随用户请求断连而中止，失败只记日志并退避重试，查询立即走精确扫描（结果正确性不受影响）。
func (r *SearchRepo) ensureVectorIndexAsync(kbID, entryID int64, dim int) {
	db := r.db

	if db == nil || kbID <= 0 || dim <= 0 || dim > maxHNSWVectorDims || isSQLiteDB(db) {
		return
	}
	key := vectorIndexKey{kbID: kbID, entryID: entryID, dim: dim}
	if _, ok := hnswKnown.Load(key); ok {
		return
	}
	if until, ok := hnswRetryAfter.Load(key); ok {
		if t, ok2 := until.(time.Time); ok2 && time.Now().Before(t) {
			return
		}
	}
	if _, loaded := hnswInflight.LoadOrStore(key, struct{}{}); loaded {
		return
	}
	go runEnsureHNSWIndex(db, key)
}

func runEnsureHNSWIndex(db *gorm.DB, key vectorIndexKey) {
	defer hnswInflight.Delete(key)
	name := vectorIndexName(key.kbID, key.entryID, key.dim)
	bg, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	catCtx, catCancel := context.WithTimeout(bg, 10*time.Second)
	var exists bool
	err := db.WithContext(catCtx).Raw(
		"SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE schemaname = current_schema() AND indexname = ?)", name,
	).Scan(&exists).Error
	catCancel()
	if err != nil {
		slog.Warn("后台检查向量 HNSW 索引失败，本次检索继续使用精确扫描", "index", name, "error", err)
		hnswRetryAfter.Store(key, time.Now().Add(vectorIndexRetryBackoff))
		return
	}
	if exists {
		hnswKnown.Store(key, struct{}{})
		return
	}

	entryPredicate := ""
	if key.entryID > 0 {
		entryPredicate = fmt.Sprintf(" AND embedding_entry_id = %d", key.entryID)
	}
	// CONCURRENTLY 不能与事务共存：这里直接在 *gorm.DB（非 tx）上以 autocommit 执行。
	ddl := fmt.Sprintf(`CREATE INDEX CONCURRENTLY IF NOT EXISTS %s ON chunks
		USING hnsw ((embedding::vector(%d)) vector_cosine_ops)
		WITH (m = 16, ef_construction = 64)
		WHERE kb_id = %d%s AND embedding_dim = %d`, name, key.dim, key.kbID, entryPredicate, key.dim)
	if err := db.WithContext(bg).Exec(ddl).Error; err != nil {
		slog.Warn("后台创建向量 HNSW 索引失败，降级为精确扫描并稍后重试",
			"index", name, "kb_id", key.kbID, "entry_id", key.entryID, "dim", key.dim, "error", err)
		hnswRetryAfter.Store(key, time.Now().Add(vectorIndexRetryBackoff))
		return
	}
	hnswKnown.Store(key, struct{}{})
	slog.Info("已在后台并发创建向量 HNSW 部分索引", "index", name, "kb_id", key.kbID, "entry_id", key.entryID, "dim", key.dim)
}
