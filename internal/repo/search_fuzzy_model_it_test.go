//go:build integration

package repo

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
)

// TestHybridSearchFuzzyWordSimilarityIT 模糊支设计口径是 word_similarity > 0.5（词形/非整词边界片段），
// 不能被 strict_word_similarity（<<%）的词边界约束提前剪掉。
func TestHybridSearchFuzzyWordSimilarityIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	owner := itSeedUser(t, NewUserRepo(itDB), "fuzzowner", true)
	kb := &model.KnowledgeBase{Name: "模糊检索库", CreatedBy: owner.ID}
	require.NoError(t, NewKBRepo(itDB).Create(ctx, kb))
	docs := NewDocumentRepo(itDB)
	doc := &model.Document{KBID: kb.ID, Type: model.DocTypeUpload, Name: "fuzzy", Status: model.DocStatusReady, CreatedBy: owner.ID}
	require.NoError(t, docs.CreateDocument(ctx, doc))

	for idx, p := range [][2]string{
		{"deployment guide", "deploy-guide.md"},
		{"configuration file", "config-file.md"},
		{"unrelated text about cooking recipes", "cook.md"},
	} {
		vec := make([]float32, 16)
		vec[0] = 1
		path := p[1]
		itInsertChunk(t, itDB, &model.Chunk{
			DocumentID: doc.ID, KBID: kb.ID, Content: p[0], ChunkIndex: idx, FilePath: &path, Embedding: vec,
		})
	}

	far := make([]float32, 16)
	far[7] = 1 // 与所有分块正交，向量腿零命中
	search := NewSearchRepo(itDB)
	for _, tc := range []struct{ q, wantPath string }{
		{"deploys", "deploy-guide.md"}, // word_similarity=0.75 > 0.5，但 strict_word_similarity≈0.46
		{"configs", "config-file.md"},  // word_similarity=0.75 > 0.5，strict_word_similarity≈0.375
	} {
		hits, err := search.HybridSearch(ctx, kb.ID, far, tc.q, 50, 0, SearchThresholds{})
		require.NoError(t, err, tc.q)
		found := false
		for _, h := range hits {
			if h.FilePath != nil && *h.FilePath == tc.wantPath {
				found = true
			}
		}
		assert.True(t, found, "查询 %q 应通过模糊支召回 %s，实际命中 %d 条", tc.q, tc.wantPath, len(hits))
	}
}

// TestHybridSearchKeywordLegModelFilterParityIT 关键词腿不过滤向量模型/维度（PG 既有设计：重建索引期间仍可文本检索），
// SQLite 测试方言必须与 PG 一致。
func TestHybridSearchKeywordLegModelFilterParityIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	owner := itSeedUser(t, NewUserRepo(itDB), "kmentowner", true)
	kb := &model.KnowledgeBase{Name: "模型过滤关键词库", CreatedBy: owner.ID}
	require.NoError(t, NewKBRepo(itDB).Create(ctx, kb))
	docs := NewDocumentRepo(itDB)
	doc := &model.Document{KBID: kb.ID, Type: model.DocTypeUpload, Name: "km", Status: model.DocStatusReady, CreatedBy: owner.ID}
	require.NoError(t, docs.CreateDocument(ctx, doc))

	svc := &model.ModelService{Name: "emb-svc", BaseURL: "http://x/v1", APIKeyEnc: []byte("k"), Enabled: true}
	require.NoError(t, itDB.Create(svc).Error)
	e1 := &model.ModelEntry{ServiceID: svc.ID, Purpose: model.ModelPurposeEmbedding, ModelName: "e1", Params: []byte("{}")}
	e2 := &model.ModelEntry{ServiceID: svc.ID, Purpose: model.ModelPurposeEmbedding, ModelName: "e2", Params: []byte("{}")}
	require.NoError(t, itDB.Create(e1).Error)
	require.NoError(t, itDB.Create(e2).Error)

	seed := func(idx int, path, content string, entryID *int64, dims int) {
		vec := make([]float32, dims)
		vec[1] = 1 // 与查询 [1,0,...] 正交（距离 1.0 > 默认阈值 0.85），向量腿零命中
		itInsertChunk(t, itDB, &model.Chunk{
			DocumentID: doc.ID, KBID: kb.ID, Content: content, ChunkIndex: idx, FilePath: &path,
			Embedding: vec, EmbeddingEntryID: entryID,
		})
	}
	seed(0, "cur.md", "rebuildtokenxyz current", &e1.ID, 4)
	seed(1, "oldentry.md", "rebuildtokenxyz old entry", &e2.ID, 4)
	seed(2, "legacydim.md", "rebuildtokenxyz legacy null entry", nil, 3)

	queryVec := []float32{1, 0, 0, 0}
	hits, err := NewSearchRepo(itDB).HybridSearch(ctx, kb.ID, queryVec, "rebuildtokenxyz", 50, e1.ID, SearchThresholds{})
	require.NoError(t, err)
	got := map[string]bool{}
	for _, h := range hits {
		if h.FilePath != nil {
			got[*h.FilePath] = true
		}
	}
	assert.Len(t, hits, 3, fmt.Sprintf("关键词腿应召回全部 3 条命中，实际只召回 %d 条: %v", len(hits), got))
	assert.True(t, got["cur.md"] && got["oldentry.md"] && got["legacydim.md"], "旧 entry / NULL entry / 异维度分块不应被关键词腿过滤掉: %v", got)
}
