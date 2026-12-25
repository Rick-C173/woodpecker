//go:build integration

package repo

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
)

// 验证向量距离上限含边界（<=）与并列结果的确定性 ChunkID 决胜（PG 与 SQLite 同口径）。
// keyword 传空串关闭关键词一路，纯测向量距离阈值与排序。
func TestHybridSearchVectorThresholdAndTieBreakIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()

	owner := itSeedUser(t, NewUserRepo(itDB), "thowner", false)
	kb := &model.KnowledgeBase{Name: "th-kb", Visibility: model.KBVisibilityPrivate, CreatedBy: owner.ID}
	require.NoError(t, itDB.Create(kb).Error)
	doc := &model.Document{KBID: kb.ID, Type: model.DocTypeUpload, Name: "th", Status: model.DocStatusReady, CreatedBy: owner.ID}
	require.NoError(t, NewDocumentRepo(itDB).CreateDocument(ctx, doc))

	// 距离（相对查询 [1,0,0]）：p0=0, p1=0（并列）, p2=1（正交）, p3=2（反向）
	vectors := [][]float32{{1, 0, 0}, {1, 0, 0}, {0, 1, 0}, {-1, 0, 0}}
	paths := []string{"p0.md", "p1.md", "p2.md", "p3.md"}
	for i, v := range vectors {
		p := paths[i]
		itInsertChunk(t, itDB, &model.Chunk{
			DocumentID: doc.ID, KBID: kb.ID, Content: "阈值测试分块", ChunkIndex: i,
			FilePath: &p, Embedding: v, EmbeddingDim: 3,
		})
	}

	sr := NewSearchRepo(itDB)
	qvec := []float32{1, 0, 0}

	// 1) min_similarity=1 → MaxDistance=0：只有距离恰为 0 的两块命中（严格 <0 会漏掉距离 0 的同向量）
	hits, err := sr.HybridSearch(ctx, kb.ID, qvec, "", 50, 0, SearchThresholds{MaxDistance: 0, MaxDistanceSet: true})
	require.NoError(t, err)
	require.Len(t, hits, 2)
	got := []string{*hits[0].FilePath, *hits[1].FilePath}
	assert.Equal(t, []string{"p0.md", "p1.md"}, got, "同距离并列必须按 c.id 升序稳定排序（与 SQLite 一致）")

	// 再查一次顺序完全一致（跨请求分页不漂移）
	hits2, err := sr.HybridSearch(ctx, kb.ID, qvec, "", 50, 0, SearchThresholds{MaxDistance: 0, MaxDistanceSet: true})
	require.NoError(t, err)
	require.Len(t, hits2, 2)
	assert.Equal(t, hits[0].ChunkID, hits2[0].ChunkID)
	assert.Equal(t, hits[1].ChunkID, hits2[1].ChunkID)

	// 2) min_similarity=0 → MaxDistance=1：包含正交块（距离恰为 1，含边界 <=），排除反向块（距离 2）
	hits, err = sr.HybridSearch(ctx, kb.ID, qvec, "", 50, 0, SearchThresholds{MaxDistance: 1, MaxDistanceSet: true})
	require.NoError(t, err)
	got = got[:0]
	for _, h := range hits {
		got = append(got, *h.FilePath)
	}
	assert.ElementsMatch(t, []string{"p0.md", "p1.md", "p2.md"}, got)

	// 3) 未显式设置：默认 0.85，只召回距离 0 的两块
	hits, err = sr.HybridSearch(ctx, kb.ID, qvec, "", 50, 0, SearchThresholds{})
	require.NoError(t, err)
	assert.Len(t, hits, 2)
}
