package repo

import (
	"context"
	"math"
	"sort"

	"woodpecker/internal/model"
)

// searchChunkRow SQLite 检索候选行（embedding 为 BLOB）。
type searchChunkRow struct {
	ID           int64
	DocumentID   int64
	FilePath     *string
	LineStart    *int
	LineEnd      *int
	HeadingPath  *string
	Content      string
	Embedding    []byte
	EmbeddingDim int
}

// hybridSearchSQLite SQLite 下的混合检索近似实现：
// 全量加载本库分块 -> Go 侧余弦相似度 + trigram 相似度两路召回 -> RRF 融合。
// 测试语料规模小（单库几十到几百块），无需向量索引；生产仍走 pgvector HNSW。
func (r *SearchRepo) hybridSearchSQLite(
	ctx context.Context, kbID int64, queryVec []float32, keyword string, candidates int, embeddingEntryID int64,
) ([]SearchHit, error) {
	q := r.db.WithContext(ctx).Table("chunks").
		Select("id, document_id, file_path, line_start, line_end, heading_path, content, embedding, embedding_dim").
		Where("kb_id = ?", kbID)
	if len(queryVec) == 0 {
		return nil, nil
	}
	// 与 PostgreSQL 一致：只在同维度、同模型（若指定）的向量集合中计算距离。
	q = q.Where("embedding_dim = ?", len(queryVec))
	if embeddingEntryID != 0 {
		q = q.Where("embedding_entry_id = ?", embeddingEntryID)
	}
	var rows []searchChunkRow
	if err := q.Scan(&rows).Error; err != nil {
		return nil, err
	}

	type rankedHit struct {
		hit   SearchHit
		score float64
	}
	vecHits := make([]rankedHit, 0, len(rows))
	kwHits := make([]rankedHit, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		emb, err := model.DecodeVector(row.Embedding)
		if err != nil {
			return nil, err
		}
		hit := SearchHit{
			ChunkID:     row.ID,
			DocumentID:  row.DocumentID,
			FilePath:    row.FilePath,
			LineStart:   row.LineStart,
			LineEnd:     row.LineEnd,
			HeadingPath: row.HeadingPath,
			Content:     row.Content,
		}
		if sim := cosineSimilarity(queryVec, emb); sim >= 0.15 {
			vecHits = append(vecHits, rankedHit{hit: hit, score: sim})
		}
		if sim := trigramSimilarity(row.Content, keyword); sim > 0.05 {
			kwHits = append(kwHits, rankedHit{hit: hit, score: sim})
		}
	}

	sortCandidates := func(list []rankedHit) {
		sort.Slice(list, func(i, j int) bool {
			if list[i].score != list[j].score {
				return list[i].score > list[j].score
			}
			return list[i].hit.ChunkID < list[j].hit.ChunkID
		})
	}
	sortCandidates(vecHits)
	sortCandidates(kwHits)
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
