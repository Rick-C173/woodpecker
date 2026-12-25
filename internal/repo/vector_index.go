package repo

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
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

	// vectorIndexCacheTTL 已确认/已创建索引的正向缓存时长：期间检索不查库、不抢锁。
	// 保留有限 TTL 而非永久缓存：运维外部 DROP/重建索引后进程可在下一个 TTL 自愈。
	vectorIndexCacheTTL = 10 * time.Minute
	// vectorIndexFailCooldown 建索引/检查失败后的冷却时长：冷却期内直接降级精确扫描，
	// 避免每次检索都在请求路径重试昂贵且注定失败的 DDL。
	vectorIndexFailCooldown = 5 * time.Minute
)

// vectorIndexEntry 单个索引名的并发状态：各索引独立互斥，慢建索引不会阻塞其它库的检索。
type vectorIndexEntry struct {
	mu        sync.Mutex
	nextTryAt atomic.Int64 // unix nano：此前无需再查库或重试（正向缓存与失败冷却共用）
}

// vectorIndexCache 按索引名缓存 HNSW 索引就绪状态（生产挂在进程级 SearchRepo 实例上共享）。
type vectorIndexCache struct {
	entries  sync.Map // map[string]*vectorIndexEntry
	now      func() time.Time
	cacheTTL time.Duration
	cooldown time.Duration
	existsFn func(ctx context.Context, name string) (bool, error)
	createFn func(ctx context.Context, ddl string) error
}

func newVectorIndexCache(db *gorm.DB) *vectorIndexCache {
	return &vectorIndexCache{
		now:      time.Now,
		cacheTTL: vectorIndexCacheTTL,
		cooldown: vectorIndexFailCooldown,
		existsFn: func(ctx context.Context, name string) (bool, error) {
			// 不查 pg_indexes：它不过滤 pg_index.indisvalid，CREATE INDEX CONCURRENTLY 中断后残留的
			// INVALID 索引也会出现在 pg_indexes 中，导致误判已存在而永久退化为顺序扫描。
			var exists bool
			err := db.WithContext(ctx).Raw(`SELECT EXISTS (
				SELECT 1 FROM pg_index i
				JOIN pg_class c ON c.oid = i.indexrelid
				JOIN pg_namespace n ON n.oid = c.relnamespace
				WHERE n.nspname = current_schema() AND c.relname = ?
				  AND i.indisvalid AND i.indisready
			)`, name).Scan(&exists).Error
			return exists, err
		},
		createFn: func(ctx context.Context, ddl string) error {
			// CONCURRENTLY 不能在事务块内执行；此处直接走非事务的 db.Exec（GORM Exec 默认不开事务）。
			return db.WithContext(ctx).Exec(ddl).Error
		},
	}
}

func (c *vectorIndexCache) ensure(ctx context.Context, name, ddl string, logAttrs ...any) {
	v, _ := c.entries.LoadOrStore(name, &vectorIndexEntry{})
	e := v.(*vectorIndexEntry)

	// 快速路径：无锁、无 SQL。
	if c.now().UnixNano() < e.nextTryAt.Load() {
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	// 双检：等待本索引锁期间可能已有并发请求建好（或刚失败进入冷却）。
	if c.now().UnixNano() < e.nextTryAt.Load() {
		return
	}

	exists, err := c.existsFn(ctx, name)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("检查向量 HNSW 索引失败，本次使用精确扫描", append([]any{"index", name, "error", err}, logAttrs...)...)
		}
		e.nextTryAt.Store(c.now().Add(c.cooldown).UnixNano())
		return
	}
	if exists {
		e.nextTryAt.Store(c.now().Add(c.cacheTTL).UnixNano())
		return
	}

	if err := c.createFn(ctx, ddl); err != nil {
		// 多实例部署时可能由另一实例抢先创建：复查一次，若已存在则直接按成功缓存，不必进冷却。
		if ok, checkErr := c.existsFn(ctx, name); checkErr == nil && ok {
			e.nextTryAt.Store(c.now().Add(c.cacheTTL).UnixNano())
			return
		}
		if ctx.Err() == nil {
			slog.Warn("创建向量 HNSW 部分索引失败，本次降级精确扫描并进入冷却", append([]any{"index", name, "error", err}, logAttrs...)...)
		}
		e.nextTryAt.Store(c.now().Add(c.cooldown).UnixNano())
		return
	}
	slog.Info("已创建向量 HNSW 部分索引", append([]any{"index", name}, logAttrs...)...)
	e.nextTryAt.Store(c.now().Add(c.cacheTTL).UnixNano())
}

func vectorIndexName(kbID, entryID int64, dim int) string {
	return fmt.Sprintf("idx_chunks_hnsw_kb_%d_e_%d_d_%d", kbID, entryID, dim)
}

// ensureVectorIndex 在首次检索某知识库/模型/维度时幂等确保 HNSW 索引存在（进程内缓存去重）。
// 不能把它放进启动迁移：新知识库、模型条目和实际维度可能在启动后才产生。
// 建索引用 CONCURRENTLY 避免长时间持有阻塞 chunks 写入的 SHARE 锁；创建失败只降级为顺序扫描
// 并进入冷却，不影响检索正确性；告警便于运维发现高维/权限问题。
func (r *SearchRepo) ensureVectorIndex(ctx context.Context, kbID, entryID int64, dim int) {
	if kbID <= 0 || dim <= 0 || dim > maxHNSWVectorDims || isSQLiteDB(r.db) {
		return
	}
	name := vectorIndexName(kbID, entryID, dim)
	entryPredicate := ""
	if entryID != 0 {
		entryPredicate = fmt.Sprintf(" AND embedding_entry_id = %d", entryID)
	}
	ddl := fmt.Sprintf(`CREATE INDEX CONCURRENTLY IF NOT EXISTS %s ON chunks
		USING hnsw ((embedding::vector(%d)) vector_cosine_ops)
		WITH (m = 16, ef_construction = 64)
		WHERE kb_id = %d%s AND embedding_dim = %d`, name, dim, kbID, entryPredicate, dim)
	r.indexCache().ensure(ctx, name, ddl, "kb_id", kbID, "entry_id", entryID, "dim", dim)
}
