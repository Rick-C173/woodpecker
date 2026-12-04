package service

import (
	"context"
	"strings"

	"woodpecker/internal/repo"
)

// GlobalSearchKBItem 知识库搜索结果。
type GlobalSearchKBItem struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// GlobalSearchDocumentItem 文档搜索结果。
type GlobalSearchDocumentItem struct {
	ID     int64  `json:"id"`
	KBID   int64  `json:"kb_id"`
	Name   string `json:"name"`
	KBName string `json:"kb_name"`
}

// GlobalSearchConversationItem 会话搜索结果。
type GlobalSearchConversationItem struct {
	ID     int64  `json:"id"`
	KBID   int64  `json:"kb_id"`
	Title  string `json:"title"`
	KBName string `json:"kb_name"`
}

// GlobalSearchResult 全局搜索分组结果（一期仅名称/标题匹配）。
type GlobalSearchResult struct {
	KBs           []GlobalSearchKBItem           `json:"kbs"`
	Documents     []GlobalSearchDocumentItem     `json:"documents"`
	Conversations []GlobalSearchConversationItem `json:"conversations"`
}

// GlobalSearchKBStore 可见知识库（repo.KBRepo 满足）。
type GlobalSearchKBStore interface {
	ListForUser(ctx context.Context, userID int64) ([]repo.KBRow, error)
	ListAll(ctx context.Context) ([]repo.KBRow, error)
}

// GlobalSearchDocStore 文档名称搜索（repo.DocumentRepo 满足）。
type GlobalSearchDocStore interface {
	SearchDocuments(ctx context.Context, kbIDs []int64, q string, limit int) ([]repo.DocumentSearchRow, error)
}

// GlobalSearchConversationStore 会话标题搜索（repo.ConversationRepo 满足）。
type GlobalSearchConversationStore interface {
	SearchConversations(ctx context.Context, userID int64, q string, limit int, isAdmin bool) ([]repo.ConversationSearchRow, error)
}

// GlobalSearchService 全局搜索（P2）：知识库名称、文档名称、我的会话标题，按权限过滤。
type GlobalSearchService struct {
	kbs   GlobalSearchKBStore
	docs  GlobalSearchDocStore
	convs GlobalSearchConversationStore
}

func NewGlobalSearchService(kbs GlobalSearchKBStore, docs GlobalSearchDocStore, convs GlobalSearchConversationStore) *GlobalSearchService {
	return &GlobalSearchService{kbs: kbs, docs: docs, convs: convs}
}

// Search q 为空返回空结果；每类最多 limit 条。
func (s *GlobalSearchService) Search(ctx context.Context, userID int64, isAdmin bool, q string, limit int) (*GlobalSearchResult, error) {
	out := &GlobalSearchResult{
		KBs: []GlobalSearchKBItem{}, Documents: []GlobalSearchDocumentItem{},
		Conversations: []GlobalSearchConversationItem{},
	}
	q = strings.TrimSpace(q)
	if q == "" {
		return out, nil
	}
	if limit < 1 || limit > 20 {
		limit = 5
	}

	var kbRows []repo.KBRow
	var err error
	if isAdmin {
		kbRows, err = s.kbs.ListAll(ctx)
	} else {
		kbRows, err = s.kbs.ListForUser(ctx, userID)
	}
	if err != nil {
		return nil, err
	}
	kw := strings.ToLower(q)
	kbIDs := make([]int64, 0, len(kbRows))
	for _, kb := range kbRows {
		kbIDs = append(kbIDs, kb.ID)
		if len(out.KBs) < limit && strings.Contains(strings.ToLower(kb.Name), kw) {
			out.KBs = append(out.KBs, GlobalSearchKBItem{ID: kb.ID, Name: kb.Name})
		}
	}

	docs, err := s.docs.SearchDocuments(ctx, kbIDs, q, limit)
	if err != nil {
		return nil, err
	}
	for _, d := range docs {
		out.Documents = append(out.Documents, GlobalSearchDocumentItem{
			ID: d.ID, KBID: d.KBID, Name: d.Name, KBName: d.KBName,
		})
	}

	convs, err := s.convs.SearchConversations(ctx, userID, q, limit, isAdmin)
	if err != nil {
		return nil, err
	}
	for _, c := range convs {
		title := "未命名会话"
		if c.Title != nil && strings.TrimSpace(*c.Title) != "" {
			title = *c.Title
		}
		out.Conversations = append(out.Conversations, GlobalSearchConversationItem{
			ID: c.ID, KBID: c.KBID, Title: title, KBName: c.KBName,
		})
	}
	return out, nil
}
