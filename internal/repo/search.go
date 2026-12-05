package repo

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/pgvector/pgvector-go"
	"gorm.io/gorm"

	"woodpecker/internal/model"
)

// SearchHit 混合检索单条命中（快照字段，API设计.md §5）。
type SearchHit struct {
	ChunkID     int64
	DocumentID  int64
	FilePath    *string
	LineStart   *int
	LineEnd     *int
	HeadingPath *string
	Content     string
	Score       float64 // RRF 融合分（k=60）
}

// SearchRepo 手写检索 SQL（数据库设计.md §4：不走 GORM 条件构造）。
type SearchRepo struct{ db *gorm.DB }

func NewSearchRepo(db *gorm.DB) *SearchRepo { return &SearchRepo{db: db} }

// hybridSearchSQL 混合检索：向量 HNSW + trigram 模糊，RRF 融合（k=60），Top-50 送 rerank。
// 两个候选侧均带阈值过滤（见 md/调参笔记.md §1）：
//   - 向量侧余弦距离 > 0.85（相似度 < 0.15）的命中丢弃：HNSW top-N 语义下总会返回最近邻，
//     无阈值则任何查询都有结果，空态（无命中）永远不会出现；
//   - 关键词侧 similarity > 0.05 而非 % 运算符默认 0.3：中文短词（2 字）的 trigram
//     similarity 上限低，默认阈值会导致关键词兜底几乎不命中。
//
// 三期：向量侧只比较同模型的分块（embedding_entry_id）；entryID=0 时省略该条件
// （旧测试/未配置场景）。关键词侧不过滤，保证重建索引期间仍可文本检索。
// @entry_filter 是代码生成的 SQL 片段（entryID 为 int64），不是用户输入。
const hybridSearchSQL = `
WITH vec_top AS (
    SELECT id, (embedding::vector(@dim_sql)) <=> (@vec_text)::vector(@dim_sql) AS distance
    FROM chunks
    WHERE kb_id = @kb
      AND embedding_dim = @dim
      @entry_filter
      AND CASE WHEN embedding_dim = @dim
               THEN (embedding::vector(@dim_sql)) <=> (@vec_text)::vector(@dim_sql) < 0.85
               ELSE FALSE END
    ORDER BY distance
    LIMIT @candidate
), vec AS (
    SELECT id, row_number() OVER (ORDER BY distance) AS rank
    FROM vec_top
), kw AS (
    SELECT id, row_number() OVER (ORDER BY similarity(content, @keyword) DESC) AS rank
    FROM chunks
    WHERE kb_id = @kb AND similarity(content, @keyword) > 0.05
    ORDER BY similarity(content, @keyword) DESC
    LIMIT @candidate
)
SELECT c.id AS chunk_id, c.document_id, c.file_path, c.line_start, c.line_end,
       c.heading_path, c.content,
       COALESCE(1.0 / (60 + vec.rank), 0) + COALESCE(1.0 / (60 + kw.rank), 0) AS score
FROM chunks c
LEFT JOIN vec ON vec.id = c.id
LEFT JOIN kw  ON kw.id  = c.id
JOIN documents d ON d.id = c.document_id
WHERE vec.id IS NOT NULL OR kw.id IS NOT NULL
ORDER BY score DESC
LIMIT @candidate`

// HybridSearch 执行混合检索，返回按 RRF 分数降序的候选集（≤50 条）。
// queryVec 为查询向量；keyword 为原始查询词（trigram 模糊兜底）；
// embeddingEntryID 为查询向量所属模型（0=不过滤，兼容旧装配）。
func (r *SearchRepo) HybridSearch(
	ctx context.Context, kbID int64, queryVec []float32, keyword string, candidates int, embeddingEntryID int64,
) ([]SearchHit, error) {
	if candidates <= 0 || candidates > 100 {
		candidates = 50
	}
	if isSQLiteDB(r.db) {
		return r.hybridSearchSQLite(ctx, kbID, queryVec, keyword, candidates, embeddingEntryID)
	}
	if len(queryVec) == 0 {
		return nil, errors.New("检索查询向量为空")
	}
	r.ensureVectorIndex(ctx, kbID, embeddingEntryID, len(queryVec))
	// @dim_sql / @entry_filter 均由内部整数生成，不接受用户字符串；其余值全部走绑定参数。
	sqlText := strings.ReplaceAll(hybridSearchSQL, "@dim_sql", fmt.Sprintf("%d", len(queryVec)))
	entryFilter := ""
	if embeddingEntryID != 0 {
		entryFilter = fmt.Sprintf("AND embedding_entry_id = %d", embeddingEntryID)
	}
	sqlText = strings.ReplaceAll(sqlText, "@entry_filter", entryFilter)
	var rows []SearchHit
	err := r.db.WithContext(ctx).Raw(sqlText, map[string]any{
		"kb":        kbID,
		"vec_text":  pgvector.NewVector(queryVec).String(),
		"dim":       len(queryVec),
		"keyword":   keyword,
		"candidate": candidates,
	}).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// CountChunksNotUsingEntry 库内尚未使用指定向量模型的分块数（含 NULL）；
// entryID<=0 时不统计（返回 0），用于重建索引进度提示。
func (r *SearchRepo) CountChunksNotUsingEntry(ctx context.Context, kbID, entryID int64) (int64, error) {
	if entryID <= 0 {
		return 0, nil
	}
	var n int64
	op := "IS DISTINCT FROM"
	if isSQLiteDB(r.db) {
		op = "IS NOT" // SQLite 的 IS NOT 等价于 NULL 安全不等式
	}
	err := r.db.WithContext(ctx).Model(&model.Chunk{}).
		Where("kb_id = ? AND embedding_entry_id "+op+" ?", kbID, entryID).
		Count(&n).Error
	return n, err
}

// CountReadyChunks 库内已就绪分块数（空态判定/监控用）。
func (r *SearchRepo) CountReadyChunks(ctx context.Context, kbID int64) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&model.Chunk{}).Where("kb_id = ?", kbID).Count(&n).Error
	return n, err
}
