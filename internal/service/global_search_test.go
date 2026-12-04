package service_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/repo"
	"woodpecker/internal/service"
)

type fakeSearchKBStore struct {
	forUser []repo.KBRow
	all     []repo.KBRow
}

func (f *fakeSearchKBStore) ListForUser(_ context.Context, _ int64) ([]repo.KBRow, error) {
	return f.forUser, nil
}

func (f *fakeSearchKBStore) ListAll(_ context.Context) ([]repo.KBRow, error) {
	return f.all, nil
}

type fakeSearchDocStore struct {
	rows     []repo.DocumentSearchRow
	gotKBIDs []int64
	gotQuery string
	gotLimit int
}

func (f *fakeSearchDocStore) SearchDocuments(_ context.Context, kbIDs []int64, q string, limit int) ([]repo.DocumentSearchRow, error) {
	f.gotKBIDs = kbIDs
	f.gotQuery = q
	f.gotLimit = limit
	return f.rows, nil
}

type fakeSearchConvStore struct {
	rows []repo.ConversationSearchRow
}

func (f *fakeSearchConvStore) SearchConversations(_ context.Context, _ int64, _ string, _ int, _ bool) ([]repo.ConversationSearchRow, error) {
	return f.rows, nil
}

func TestGlobalSearchPermissionAndLimit(t *testing.T) {
	title := "如何接入 Git"
	kbs := &fakeSearchKBStore{
		forUser: []repo.KBRow{{ID: 1, Name: "团队知识库"}, {ID: 2, Name: "个人库"}, {ID: 3, Name: "Other"}},
		all:     []repo.KBRow{{ID: 1, Name: "团队知识库"}, {ID: 2, Name: "个人库"}, {ID: 4, Name: "运维库"}},
	}
	docs := &fakeSearchDocStore{rows: []repo.DocumentSearchRow{
		{ID: 10, KBID: 1, KBName: "团队知识库", Name: "Git 接入指南"},
	}}
	convs := &fakeSearchConvStore{rows: []repo.ConversationSearchRow{
		{ID: 20, KBID: 1, KBName: "团队知识库", Title: &title},
	}}
	svc := service.NewGlobalSearchService(kbs, docs, convs)
	ctx := context.Background()

	res, err := svc.Search(ctx, 7, false, "库", 10)
	require.NoError(t, err)
	assert.Len(t, res.KBs, 2, "非管理员只搜索可见知识库")
	assert.Equal(t, []int64{1, 2, 3}, docs.gotKBIDs, "文档范围=可见知识库")
	assert.Equal(t, "库", docs.gotQuery)
	require.Len(t, res.Documents, 1)
	assert.Equal(t, "Git 接入指南", res.Documents[0].Name)
	require.Len(t, res.Conversations, 1)
	assert.Equal(t, "如何接入 Git", res.Conversations[0].Title)

	// limit 生效
	res, err = svc.Search(ctx, 7, false, "库", 1)
	require.NoError(t, err)
	assert.Len(t, res.KBs, 1)

	// 管理员使用 ListAll
	res, err = svc.Search(ctx, 7, true, "库", 10)
	require.NoError(t, err)
	assert.Len(t, res.KBs, 3, "管理员可见全部知识库")
	assert.Equal(t, []int64{1, 2, 4}, docs.gotKBIDs)

	// 空关键词不查询
	res, err = svc.Search(ctx, 7, false, "  ", 10)
	require.NoError(t, err)
	assert.Empty(t, res.KBs)
	assert.Empty(t, res.Documents)
	assert.Empty(t, res.Conversations)
}
