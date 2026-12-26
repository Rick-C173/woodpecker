package service

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"woodpecker/internal/repo"
)

func TestMergeContinueSourcesSlotsAndDedup(t *testing.T) {
	f1, f2 := "old.md", "new.md"
	old := []repo.CitationRow{{
		SourceIndex: 2, DocumentID: 20, ChunkID: 200, FilePath: &f1,
	}}

	// 新命中第 1 条碰巧就是旧引用的 chunk 200（去重），第 2 条是新 chunk 300。
	got := mergeContinueSources(old, []SearchItem{
		{ChunkID: 200, DocumentID: 20, FilePath: &f1},
		{ChunkID: 300, DocumentID: 30, FilePath: &f2},
	})
	assert.Len(t, got, 2, "相同 ChunkID 不重复占用两个槽位")
	assert.Equal(t, int64(300), got[0].ChunkID, "1 号槽位空闲时应填入未占位的条目")
	assert.Equal(t, int64(200), got[1].ChunkID, "旧 source_index=2 必须保持在槽位 2（下标 1）")

	cites := citationsOf("见 [2]", got)
	assert.Len(t, cites, 1)
	assert.Equal(t, int64(200), cites[0].ChunkID, "[2] 必须解析到 chunk 200")
	assert.Equal(t, 2, cites[0].SourceIndex)

	// 无旧引用时原顺序不变。
	plain := mergeContinueSources(nil, []SearchItem{{ChunkID: 9}, {ChunkID: 8}})
	assert.Equal(t, int64(9), plain[0].ChunkID)
	assert.Equal(t, int64(8), plain[1].ChunkID)
}
