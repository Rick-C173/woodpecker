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
const (
	maxHNSWVectorDims = 2000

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
	// hnswBuildSem 限制单进程同时执行的 HNSW DDL 并发为 1：CREATE INDEX CONCURRENTLY 可能运行很久，
	// 若多个 (kb, entry, dim) 同时并发建索引，每个 goroutine 都会长时间占用一条连接池连接并互等表锁。
	hnswBuildSem = make(chan struct{}, 1)
)

const vectorIndexRetryBackoff = 10 * time.Minute

func vectorIndexName(kbID, entryID int64, dim int) string {
	return fmt.Sprintf("idx_chunks_hnsw_kb_%d_e_%d_d_%d", kbID, entryID, dim)
}

// hnswIndexStateSQL 查询同名索引总数与 indisvalid 数（不能用 pg_indexes 判断，因为 CIC 失败/取消留下的
// invalid 索引也会出现在 pg_indexes 中，且 IF NOT EXISTS 会因此跳过重建、规划器也永远不会使用它）。
const hnswIndexStateSQL = `SELECT COUNT(*), COALESCE(SUM(CASE WHEN i.indisvalid THEN 1 ELSE 0 END), 0)
	FROM pg_class c
	JOIN pg_index i ON i.indexrelid = c.oid
	JOIN pg_namespace n ON n.oid = c.relnamespace
	WHERE n.nspname = current_schema() AND c.relname = `

// ensureVectorIndexAsync 非阻塞地确保 HNSW 部分索引存在（P2-15）：
//   - 查询热路径只做一次无锁内存缓存查询，绝不阻塞等待锁、绝不在请求 ctx 内同步建索引；
//   - 未命中缓存时异步启动后台任务：先查 pg_index.indisvalid，存在且有效才写缓存；失效索引先 DROP CONCURRENTLY 再建；
//   - DDL 在进程内单并发执行，并持有 PostgreSQL 会话级非阻塞 advisory lock 避免多实例同时 CIC；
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

	// 快路径：大多数已建索引的场景只需一次轻量 catalog 查询，不占建索引信号量与专用连接。
	catCtx, catCancel := context.WithTimeout(bg, 10*time.Second)
	total, valid := 0, 0
	err := db.WithContext(catCtx).Raw(hnswIndexStateSQL+"?", name).Row().Scan(&total, &valid)
	catCancel()
	if err != nil {
		slog.Warn("后台检查向量 HNSW 索引失败，本次检索继续使用精确扫描", "index", name, "error", err)
		hnswRetryAfter.Store(key, time.Now().Add(vectorIndexRetryBackoff))
		return
	}
	if valid > 0 {
		hnswKnown.Store(key, struct{}{})
		return
	}

	// 进程内串行执行 DROP/CREATE CONCURRENTLY，避免多个 key 同时长时间占用连接池连接。
	select {
	case hnswBuildSem <- struct{}{}:
		defer func() { <-hnswBuildSem }()
	case <-bg.Done():
		return
	}

	sqlDB, err := db.DB()
	if err != nil {
		hnswRetryAfter.Store(key, time.Now().Add(vectorIndexRetryBackoff))
		return
	}
	conn, err := sqlDB.Conn(bg)
	if err != nil {
		slog.Warn("后台获取建索引专用连接失败", "index", name, "error", err)
		hnswRetryAfter.Store(key, time.Now().Add(vectorIndexRetryBackoff))
		return
	}
	defer func() { _ = conn.Close() }()

	// 会话级非阻塞 advisory lock 协调多个 API/Worker 副本：拿不到锁说明另一实例正在建同名索引，
	// 本次直接退避，不占用连接干等。锁与会话绑定，必须在同一 *sql.Conn 上加锁、解锁（先解锁再还池）。
	var locked bool
	if err := conn.QueryRowContext(bg, "SELECT pg_try_advisory_lock(hashtextextended($1, 0))", name).Scan(&locked); err != nil {
		slog.Warn("后台获取 HNSW 建索引 advisory lock 失败", "index", name, "error", err)
		hnswRetryAfter.Store(key, time.Now().Add(vectorIndexRetryBackoff))
		return
	}
	if !locked {
		hnswRetryAfter.Store(key, time.Now().Add(2*time.Minute))
		return
	}
	defer func() {
		uctx, ucancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer ucancel()
		if _, uerr := conn.ExecContext(uctx, "SELECT pg_advisory_unlock(hashtextextended($1, 0))", name); uerr != nil {
			slog.Warn("释放 HNSW 建索引 advisory lock 失败", "index", name, "error", uerr)
		}
	}()

	// 加锁后重新确认索引状态（等待锁/信号量期间另一实例可能已完成创建）。
	total, valid = 0, 0
	if err := conn.QueryRowContext(bg, hnswIndexStateSQL+"$1", name).Scan(&total, &valid); err != nil {
		slog.Warn("加锁后复查 HNSW 索引状态失败", "index", name, "error", err)
		hnswRetryAfter.Store(key, time.Now().Add(vectorIndexRetryBackoff))
		return
	}
	if valid > 0 {
		hnswKnown.Store(key, struct{}{})
		return
	}
	if total > 0 {
		// 上次 CIC 中断留下的 invalid 索引：先并发删除（不能在事务内），再重建。
		if _, err := conn.ExecContext(bg, fmt.Sprintf("DROP INDEX CONCURRENTLY IF EXISTS %s", name)); err != nil {
			slog.Warn("清理失效的 HNSW 索引失败，降级精确扫描并稍后重试", "index", name, "error", err)
			hnswRetryAfter.Store(key, time.Now().Add(vectorIndexRetryBackoff))
			return
		}
	}

	entryPredicate := ""
	if key.entryID > 0 {
		entryPredicate = fmt.Sprintf(" AND embedding_entry_id = %d", key.entryID)
	}
	// CONCURRENTLY 不能与事务共存：在 autocommit 的专用连接上执行。
	ddl := fmt.Sprintf(`CREATE INDEX CONCURRENTLY IF NOT EXISTS %s ON chunks
		USING hnsw ((embedding::vector(%d)) vector_cosine_ops)
		WITH (m = 16, ef_construction = 64)
		WHERE kb_id = %d%s AND embedding_dim = %d`, name, key.dim, key.kbID, entryPredicate, key.dim)
	if _, err := conn.ExecContext(bg, ddl); err != nil {
		slog.Warn("后台创建向量 HNSW 索引失败，降级为精确扫描并稍后重试",
			"index", name, "kb_id", key.kbID, "entry_id", key.entryID, "dim", key.dim, "error", err)
		hnswRetryAfter.Store(key, time.Now().Add(vectorIndexRetryBackoff))
		return
	}
	hnswKnown.Store(key, struct{}{})
	slog.Info("已在后台并发创建向量 HNSW 部分索引", "index", name, "kb_id", key.kbID, "entry_id", key.entryID, "dim", key.dim)
}
