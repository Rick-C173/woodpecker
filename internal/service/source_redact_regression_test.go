package service_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/repo"
	"woodpecker/internal/service"
)

// TestSearchResultSourceURLRedactsUserInfo 检索命中来自历史遗留带 userinfo 的 source_url 时，API 返回不得回显密码。
func TestSearchResultSourceURLRedactsUserInfo(t *testing.T) {
	dirty := "https://alice:s3cr3tToken@example.com/page"
	store := &fakeSearchStore{hits: []repo.SearchHit{{
		ChunkID: 1, DocumentID: 10, Content: "正文", SourceURL: &dirty, Score: 0.02,
	}}}
	svc := service.NewSearchService(store, &fakeSearchResolver{}, &fakeSearchEmbedder{}, nil)

	res, err := svc.Search(context.Background(), 1, "正文", 1, 20)
	require.NoError(t, err)
	require.Len(t, res.Items, 1)
	require.NotNil(t, res.Items[0].SourceURL)
	assert.NotContains(t, *res.Items[0].SourceURL, "s3cr3tToken")
	assert.NotContains(t, *res.Items[0].SourceURL, "alice:")
}
