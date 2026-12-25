package repo

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/pgvector/pgvector-go"
	"gorm.io/gorm"

	"woodpecker/internal/model"
)

// SearchHit 混合检索单条命中（快照字段，md/API设计.md）。
type SearchHit struct {
	ChunkID     int64
	DocumentID  int64
	FilePath    *string
	LineStart   *int
	LineEnd     *int
	HeadingPath *string
	SourceURL   *string // 网页文档原文地址（documents.source_url；其他类型为空）
	Content     string
	Score       float64 // RRF 融合分（k=60），越大越相关
}

// SearchThresholds 混合检索阈值（零值取默认）。
type SearchThresholds struct {
	// MaxDistance 向量一侧的余弦距离上限（<= 含边界：相似度下限 sim >= minSim 等价于距离 <= 1-minSim）。
	// MaxDistanceSet=false 且值为 0 时取默认 0.85（相似度 0.15）。
	// 推荐的 bge-m3 实测无关内容的距离在 0.59~0.71，默认值基本不过滤；
	// 按模型在条目 params.min_similarity 校准后传到这里。
	MaxDistance float64
	// MaxDistanceSet 显式指定距离上限（如 min_similarity=1 → MaxDistance=0），
	// 避免合法边界 0 被当作「未配置」哨兵回退成默认阈值。
	MaxDistanceSet bool
}

// DefaultVectorMaxDistance 向量距离阈值缺省值（相似度 0.15）：HNSW top-N 语义下总会返回最近邻，
// 无阈值则任何查询都有结果，空态（无命中）永远不会出现。
const DefaultVectorMaxDistance = 0.85

func (t SearchThresholds) maxDistance() float64 {
	if t.MaxDistanceSet || t.MaxDistance > 0 {
		return t.MaxDistance
	}
	return DefaultVectorMaxDistance
}

// SearchRepo 手写检索 SQL（数据库设计.md：不走 GORM 条件构造）。
type SearchRepo struct {
	db         *gorm.DB
	vecIdxOnce sync.Once
	vecIdx     *vectorIndexCache
}

func NewSearchRepo(db *gorm.DB) *SearchRepo { return &SearchRepo{db: db} }

// indexCache 惰性初始化向量索引缓存（生产同一 SearchRepo 实例跨请求共享）。
func (r *SearchRepo) indexCache() *vectorIndexCache {
	r.vecIdxOnce.Do(func() {
		if r.vecIdx == nil {
			r.vecIdx = newVectorIndexCache(r.db)
		}
	})
	return r.vecIdx
}

// hybridSearchSQL 混合检索：向量 HNSW + 关键词（拆项子串命中 ∪ trigram 词相似度），RRF 融合
// （k=60），Top-50 送 rerank。两支的阈值见 md/调参笔记.md §1、§5。
//
// 三期：向量侧只比较同模型的分块（embedding_entry_id）；entryID=0 时省略该条件
// （旧测试/未配置场景）。关键词侧不过滤模型，保证重建索引期间仍可文本检索。
// @dim_sql / @entry_filter 是代码生成的 SQL 片段（整数），不含用户输入；其余值全部走命名绑定参数。
// @kw_filter / @kw_keep / @kw_score 由 keywordQuery.postgres 生成，全部走绑定参数：
//   - filter 粗筛：各项的 ILIKE 探针取 OR，汉字项的每个三字组是一根探针；与模糊支（可走
//     idx_chunks_trgm 的 <<% 运算符）一起以 OR 组合，规划器走 BitmapOr。
//   - keep 复核：汉字项的三字组命中数达到阈值才算命中（窗口函数在复核之后才计算名次）。
//   - score 加权命中分：标识符项按字数、汉字项按命中的三字组数。
const hybridSearchSQL = `
WITH vec_top AS (
    SELECT id, (embedding::vector(@dim_sql)) <=> (@vec_text)::vector(@dim_sql) AS distance
    FROM chunks
    WHERE kb_id = @kb
      AND embedding_dim = @dim
      @entry_filter
      AND (embedding::vector(@dim_sql)) <=> (@vec_text)::vector(@dim_sql) <= @max_dist
    ORDER BY distance, id
    LIMIT @candidate
), vec AS (
    SELECT id, row_number() OVER (ORDER BY distance, id) AS rank
    FROM vec_top
), kw AS (
    SELECT c.id,
           row_number() OVER (ORDER BY kw_score DESC,
                                       word_similarity(@keyword, c.content) DESC,
                                       length(c.content), c.id) AS rank
    FROM (
        SELECT c.id, c.content, (@kw_score) AS kw_score
        FROM chunks c
        WHERE c.kb_id = @kb AND (@kw_filter)
    ) c
    WHERE (@kw_keep)
    ORDER BY rank
    LIMIT @candidate
)
SELECT c.id AS chunk_id, c.document_id, c.file_path, c.line_start, c.line_end,
       c.heading_path, d.source_url, c.content,
       COALESCE(1.0 / (60 + vec.rank), 0) + COALESCE(1.0 / (60 + kw.rank), 0) AS score
FROM chunks c
LEFT JOIN vec ON vec.id = c.id
LEFT JOIN kw  ON kw.id  = c.id
JOIN documents d ON d.id = c.document_id
WHERE vec.id IS NOT NULL OR kw.id IS NOT NULL
ORDER BY score DESC, c.id
LIMIT @candidate`

// HybridSearch 执行混合检索，返回按 RRF 分数降序的候选集（≤50 条）。
// queryVec 为查询向量；keyword 为检索用的查询词；embeddingEntryID 为查询向量所属模型
// （0=不过滤，兼容旧装配）；th 为阈值（零值取默认）。
func (r *SearchRepo) HybridSearch(
	ctx context.Context, kbID int64, queryVec []float32, keyword string, candidates int, embeddingEntryID int64,
	th SearchThresholds,
) ([]SearchHit, error) {
	if candidates <= 0 || candidates > 100 {
		candidates = 50
	}
	if isSQLiteDB(r.db) {
		return r.hybridSearchSQLite(ctx, kbID, queryVec, keyword, candidates, embeddingEntryID, th)
	}
	if len(queryVec) == 0 {
		return nil, errors.New("检索查询向量为空")
	}
	r.ensureVectorIndex(ctx, kbID, embeddingEntryID, len(queryVec))
	sqlText := strings.ReplaceAll(hybridSearchSQL, "@dim_sql", fmt.Sprintf("%d", len(queryVec)))
	entryFilter := ""
	if embeddingEntryID != 0 {
		entryFilter = fmt.Sprintf("AND embedding_entry_id = %d", embeddingEntryID)
	}
	sqlText = strings.ReplaceAll(sqlText, "@entry_filter", entryFilter)
	params := map[string]any{
		"kb":        kbID,
		"vec_text":  pgvector.NewVector(queryVec).String(),
		"dim":       len(queryVec),
		"max_dist":  th.maxDistance(),
		"keyword":   keyword,
		"candidate": candidates,
	}
	kw := newKeywordQuery(keyword).postgres(keyword, params)
	sqlText = strings.ReplaceAll(sqlText, "@kw_filter", kw.filter)
	sqlText = strings.ReplaceAll(sqlText, "@kw_keep", kw.keep)
	sqlText = strings.ReplaceAll(sqlText, "@kw_score", kw.score)

	var rows []SearchHit
	if err := r.db.WithContext(ctx).Raw(sqlText, params).Scan(&rows).Error; err != nil {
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
