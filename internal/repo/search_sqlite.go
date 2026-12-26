package repo

import (
	"context"
	"math"
	"sort"

	"woodpecker/internal/model"
)

// searchChunkRow SQLite 检索候选行（embedding 为 BLOB）。
type searchChunkRow struct {
	ID               int64
	DocumentID       int64
	FilePath         *string
	LineStart        *int
	LineEnd          *int
	HeadingPath      *string
	SourceURL        *string
	Content          string
	Embedding        []byte
	EmbeddingDim     *int
	EmbeddingEntryID *int64
}

// hybridSearchSQLite SQLite 下的混合检索近似实现：
// 全量加载本库分块 -> Go 侧余弦相似度 + 关键词（拆项子串 ∪ trigram 词相似度）两路召回 -> RRF 融合。
// 测试语料规模小（单库几十到几百块），无需向量索引；生产仍走 pgvector HNSW + GIN。
func (r *SearchRepo) hybridSearchSQLite(
	ctx context.Context, kbID int64, queryVec []float32, keyword string, candidates int, embeddingEntryID int64,
	th SearchThresholds,
) ([]SearchHit, error) {
	q := r.db.WithContext(ctx).Table("chunks").
		Select("chunks.id, chunks.document_id, chunks.file_path, chunks.line_start, chunks.line_end, chunks.heading_path, documents.source_url, chunks.content, chunks.embedding, chunks.embedding_dim, chunks.embedding_entry_id").
		Joins("JOIN documents ON documents.id = chunks.document_id").
		Where("chunks.kb_id = ?", kbID)
	if len(queryVec) == 0 {
		return nil, nil
	}
	// 与 PostgreSQL 一致：维度/模型过滤只作用于向量腿（vec_top CTE），不能加在底层查询上把关键词一路的同库分块也筛掉。
	var rows []searchChunkRow
	if err := q.Scan(&rows).Error; err != nil {
		return nil, err
	}

	// 两路候选各自的排序键：向量一路按距离；关键词一路与 PostgreSQL 的 kw CTE 同序——
	// 加权命中分（命中的各项字数之和）降序、词相似度降序、短分块在前、ID 升序。
	type rankedHit struct {
		hit   SearchHit
		dist  float64
		hitKw bool // 关键词一路是否命中（短项与未达阈值的三字组只计权重，不构成命中）
		coord int
		ws    float64
	}
	kq := newKeywordQuery(keyword)
	maxDist := th.maxDistance()
	vecHits := make([]rankedHit, 0, len(rows))
	kwHits := make([]rankedHit, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		hit := SearchHit{
			ChunkID:     row.ID,
			DocumentID:  row.DocumentID,
			FilePath:    row.FilePath,
			LineStart:   row.LineStart,
			LineEnd:     row.LineEnd,
			HeadingPath: row.HeadingPath,
			SourceURL:   row.SourceURL,
			Content:     row.Content,
		}
		r := rankedHit{hit: hit, dist: 1}
		// 只在同维度、同模型（若指定）的向量集合中计算距离；无向量/异维度分块仍参与关键词腿。
		dimOK := row.EmbeddingDim != nil && *row.EmbeddingDim == len(queryVec) && len(row.Embedding) > 0
		entryOK := embeddingEntryID == 0 || (row.EmbeddingEntryID != nil && *row.EmbeddingEntryID == embeddingEntryID)
		if dimOK && entryOK {
			emb, err := model.DecodeVector(row.Embedding)
			if err != nil {
				return nil, err
			}
			r.dist = 1 - cosineSimilarity(queryVec, emb)
			if r.dist <= maxDist {
				vecHits = append(vecHits, r)
			}
		}
		// 关键词一路与 PostgreSQL 同口径（keywordQuery）：向量未通过阈值不影响文本命中
		r.hitKw, r.coord, r.ws = kq.assess(keyword, row.Content)
		if r.hitKw {
			kwHits = append(kwHits, r)
		}
	}

	byID := func(a, b rankedHit) bool { return a.hit.ChunkID < b.hit.ChunkID }
	sort.Slice(vecHits, func(i, j int) bool {
		if vecHits[i].dist != vecHits[j].dist {
			return vecHits[i].dist < vecHits[j].dist
		}
		return byID(vecHits[i], vecHits[j])
	})
	sort.Slice(kwHits, func(i, j int) bool {
		a, b := kwHits[i], kwHits[j]
		if a.coord != b.coord {
			return a.coord > b.coord
		}
		if a.ws != b.ws {
			return a.ws > b.ws
		}
		if len(a.hit.Content) != len(b.hit.Content) {
			return len(a.hit.Content) < len(b.hit.Content)
		}
		return byID(a, b)
	})
	if len(vecHits) > candidates {
		vecHits = vecHits[:candidates]
	}
	if len(kwHits) > candidates {
		kwHits = kwHits[:candidates]
	}

	merged := make(map[int64]*SearchHit, len(vecHits)+len(kwHits))
	add := func(list []rankedHit) {
		for i := range list {
			h := list[i].hit
			rrf := 1.0 / (60.0 + float64(i+1))
			if exist, ok := merged[h.ChunkID]; ok {
				exist.Score += rrf
				continue
			}
			h.Score = rrf
			copied := h
			merged[h.ChunkID] = &copied
		}
	}
	add(vecHits)
	add(kwHits)

	out := make([]SearchHit, 0, len(merged))
	for _, h := range merged {
		out = append(out, *h)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ChunkID < out[j].ChunkID
	})
	if len(out) > candidates {
		out = out[:candidates]
	}
	return out, nil
}

// cosineSimilarity 余弦相似度；零向量或维度不一致返回 0。
func cosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, normA, normB float64
	for i := range a {
		x, y := float64(a[i]), float64(b[i])
		dot += x * y
		normA += x * x
		normB += y * y
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}
