//go:build integration

package repo

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
)

// TestHybridSearchIsolatesDifferentDimensions 同一知识库可共存不同维度，
// 查询只在目标维度/模型内计算距离，不因向量长度不一致报错。
func TestHybridSearchIsolatesDifferentDimensions(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()

	owner := itSeedUser(t, NewUserRepo(itDB), "dimowner", false)
	kb := &model.KnowledgeBase{Name: "multi-dim", Visibility: model.KBVisibilityPrivate, CreatedBy: owner.ID}
	require.NoError(t, itDB.Create(kb).Error)
	doc := &model.Document{KBID: kb.ID, Type: model.DocTypeUpload, Name: "doc.md", Status: model.DocStatusReady, CreatedBy: owner.ID}
	require.NoError(t, itDB.Create(doc).Error)

	svc := &model.ModelService{Name: "dim-svc", BaseURL: "http://localhost", APIKeyEnc: []byte("x"), Enabled: true}
	require.NoError(t, itDB.Create(svc).Error)
	entryA := &model.ModelEntry{ServiceID: svc.ID, Purpose: model.ModelPurposeEmbedding, ModelName: "emb-3d", Params: []byte("{}")}
	entryB := &model.ModelEntry{ServiceID: svc.ID, Purpose: model.ModelPurposeEmbedding, ModelName: "emb-5d", Params: []byte("{}")}
	require.NoError(t, itDB.Create(entryA).Error)
	require.NoError(t, itDB.Create(entryB).Error)
	itInsertChunk(t, itDB, &model.Chunk{
		DocumentID: doc.ID, KBID: kb.ID, Content: "target alpha", ChunkIndex: 0,
		Embedding: []float32{1, 0, 0}, EmbeddingDim: 3, EmbeddingEntryID: &entryA.ID,
	})
	itInsertChunk(t, itDB, &model.Chunk{
		DocumentID: doc.ID, KBID: kb.ID, Content: "unrelated beta", ChunkIndex: 1,
		Embedding: []float32{1, 0, 0, 0, 0}, EmbeddingDim: 5, EmbeddingEntryID: &entryB.ID,
	})
	var targetID, otherID int64
	require.NoError(t, itDB.Raw("SELECT id FROM chunks WHERE chunk_index = 0").Scan(&targetID).Error)
	require.NoError(t, itDB.Raw("SELECT id FROM chunks WHERE chunk_index = 1").Scan(&otherID).Error)

	sr := NewSearchRepo(itDB)
	hits, err := sr.HybridSearch(ctx, kb.ID, []float32{1, 0, 0}, "target", 50, entryA.ID, SearchThresholds{})
	require.NoError(t, err)
	require.Len(t, hits, 1)
	require.Equal(t, targetID, hits[0].ChunkID)
	require.NotEqual(t, otherID, hits[0].ChunkID)

	// entryID=0 的兼容路径只按维度过滤，也不能对异维向量计算距离。
	hits, err = sr.HybridSearch(ctx, kb.ID, []float32{1, 0, 0}, "target", 50, 0, SearchThresholds{})
	require.NoError(t, err)
	require.Len(t, hits, 1)
	require.Equal(t, targetID, hits[0].ChunkID)

	var dims []int
	require.NoError(t, itDB.Raw("SELECT embedding_dim FROM chunks WHERE kb_id = ? ORDER BY chunk_index", kb.ID).Scan(&dims).Error)
	require.Equal(t, []int{3, 5}, dims)
}
