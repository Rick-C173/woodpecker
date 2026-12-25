//go:build integration

package repo

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
)

// 真 PG 验证：pg_index 有效性检查 SQL 可执行，CREATE INDEX CONCURRENTLY 在非事务 Exec 下可运行且索引可用。
// SQLite 分支没有 HNSW/pg_index，跳过（CI postgres job 用 TEST_DSN 跑真库）。
func TestEnsureVectorIndexPGIT(t *testing.T) {
	if isSQLiteDB(itDB) {
		t.Skip("HNSW 索引与 pg_index 仅 PostgreSQL 支持")
	}
	itTruncate(t)
	ctx := context.Background()

	owner := itSeedUser(t, NewUserRepo(itDB), "vecidxowner", false)
	kb := &model.KnowledgeBase{Name: "vec-idx", Visibility: model.KBVisibilityPrivate, CreatedBy: owner.ID}
	require.NoError(t, itDB.Create(kb).Error)
	doc := &model.Document{KBID: kb.ID, Type: model.DocTypeUpload, Name: "v.md", Status: model.DocStatusReady, CreatedBy: owner.ID}
	require.NoError(t, itDB.Create(doc).Error)
	itInsertChunk(t, itDB, &model.Chunk{
		DocumentID: doc.ID, KBID: kb.ID, Content: "向量索引验证 alpha", ChunkIndex: 0,
		Embedding: []float32{1, 0, 0}, EmbeddingDim: 3,
	})

	sr := NewSearchRepo(itDB)
	name := vectorIndexName(kb.ID, 0, 3)
	t.Cleanup(func() {
		_ = itDB.Exec("DROP INDEX IF EXISTS " + name).Error
	})

	sr.ensureVectorIndex(ctx, kb.ID, 0, 3)

	var valid bool
	require.NoError(t, itDB.Raw(`SELECT EXISTS (
		SELECT 1 FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid
		WHERE c.relname = ? AND i.indisvalid AND i.indisready
	)`, name).Scan(&valid).Error)
	require.True(t, valid, "CONCURRENTLY 创建的索引应存在且有效")

	// 存在性缓存函数对真实索引返回 true，对不存在的名字返回 false
	exists, err := sr.indexCache().existsFn(ctx, name)
	require.NoError(t, err)
	require.True(t, exists)
	exists, err = sr.indexCache().existsFn(ctx, "idx_chunks_hnsw_not_exist_999999")
	require.NoError(t, err)
	require.False(t, exists)

	// 建索引后正常执行检索 SQL（确保索引表达式与查询兼容）
	hits, err := sr.HybridSearch(ctx, kb.ID, []float32{1, 0, 0}, "alpha", 10, 0, SearchThresholds{})
	require.NoError(t, err)
	require.Len(t, hits, 1)
}
