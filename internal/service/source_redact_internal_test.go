package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// TestDocumentAndCitationDTOsRedactUserInfo 文档/文件清单/引用快照的 SourceURL 与 URL 文件 Path 在出口统一脱敏。
func TestDocumentAndCitationDTOsRedactUserInfo(t *testing.T) {
	dirty := "https://alice:s3cr3tToken@example.com/page"

	item := toDocumentFileItem(model.DocumentFile{ID: 1, Path: dirty, Status: model.FileStatusIndexed})
	assert.NotContains(t, item.Path, "s3cr3tToken", "文件清单 DTO 的 URL 路径不得泄露内嵌密码")

	dSvc := &DocumentService{}
	docRow := repo.DocumentRow{ID: 1, Type: model.DocTypeURL, Name: "page", Status: model.DocStatusReady, SourceURL: &dirty}
	di := dSvc.rowToItem(docRow, model.KBRoleMember)
	assert.NotEmpty(t, di.SourceURL)
	assert.NotContains(t, di.SourceURL, "s3cr3tToken", "文档 SourceURL 出口必须脱敏")

	hits := []SearchItem{{DocumentID: 1, ChunkID: 2, Content: "snippet", SourceURL: &dirty}}
	cites := citationsOf("见 [1]", hits)
	require.Len(t, cites, 1)
	require.NotNil(t, cites[0].SourceURL)
	assert.NotContains(t, *cites[0].SourceURL, "s3cr3tToken", "问答引用快照 SourceURL 不得写明文密码")

	ci := citationItem(repo.CitationRow{Seq: 1, SourceIndex: 1, DocumentID: 1, SourceURL: &dirty})
	require.NotNil(t, ci.SourceURL)
	assert.NotContains(t, *ci.SourceURL, "s3cr3tToken", "历史引用行读取出口同样要脱敏")
}
