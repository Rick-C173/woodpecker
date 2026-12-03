package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"woodpecker/internal/llm"
	"woodpecker/internal/metrics"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// 检索参数（技术选型 §6.2；调参笔记 md/调参笔记.md 记录迭代）。
const (
	searchCandidates  = 50  // 混合检索候选数（送 rerank）
	searchMaxQueryLen = 500 // 查询词最大长度
	searchDefaultPage = 1
	searchDefaultPer  = 20
	searchMaxPer      = 100
)

// SearchStore 混合检索存储（repo.SearchRepo 满足）。
type SearchStore interface {
	HybridSearch(ctx context.Context, kbID int64, queryVec []float32, keyword string, candidates int, embeddingEntryID int64) ([]repo.SearchHit, error)
}

// SearchConfigResolver 模型配置解析（*ModelConfigService 满足）。
type SearchConfigResolver interface {
	GetDefault(ctx context.Context, purpose int16) (llm.ResolvedConfig, error)
}

// kbRerankResolver 可选能力：按知识库解析重排模型（二期库级覆盖）。
type kbRerankResolver interface {
	ResolveRerank(ctx context.Context, kbID int64) (llm.ResolvedConfig, error)
}

// kbEmbeddingResolver 可选能力：按知识库解析向量模型（三期库级覆盖）。
type kbEmbeddingResolver interface {
	ResolveEmbedding(ctx context.Context, kbID int64) (llm.ResolvedConfig, error)
}

// SearchEmbedder 查询向量化（llm.Provider 满足）。
type SearchEmbedder interface {
	Embed(ctx context.Context, cfg llm.ResolvedConfig, texts []string) ([][]float32, error)
}

// SearchReranker 精排（llm.Provider 满足）。
type SearchReranker interface {
	Rerank(ctx context.Context, cfg llm.ResolvedConfig, query string, docs []string) ([]float64, error)
}

// SearchItem 检索结果条目（API设计.md §5 快照字段）。
type SearchItem struct {
	// 分块 ID
	ChunkID int64 `json:"chunk_id"`
	// 所属文档 ID
	DocumentID int64 `json:"document_id"`
	// 文件路径（url 类型为 null）
	FilePath *string `json:"file_path"`
	// 起始行
	LineStart *int `json:"line_start"`
	// 结束行
	LineEnd *int `json:"line_end"`
	// Markdown 标题路径
	HeadingPath *string `json:"heading_path"`
	// 分块内容快照
	Content string `json:"content"`
	// 融合得分（RRF，越小越相关）
	Score float64 `json:"score"`
}

// SearchResult 检索响应（分页信封）。
type SearchResult struct {
	// 命中条目（按相关度排序）
	Items []SearchItem `json:"items"`
	// 命中总数
	Total int64 `json:"total"`
	// 当前页码
	Page int `json:"page"`
	// 每页条数（默认 20，最大 100）
	PageSize int `json:"page_size"`
	// 是否经过 rerank 精排（false = rerank 未配置或调用失败，结果为 RRF 融合序）。
	// 阶段一可观测性：降级不再静默，前端可据此展示质量标记。
	Reranked bool `json:"reranked"`
}

// SearchService 混合检索（FR-10 检索页 + M6 问答引用复用）。
type SearchService struct {
	store    SearchStore
	resolver SearchConfigResolver
	embedder SearchEmbedder
	reranker SearchReranker
	rewriter QueryRewriter
	now      func() time.Time
}

func NewSearchService(store SearchStore, resolver SearchConfigResolver, embedder SearchEmbedder, reranker SearchReranker) *SearchService {
	return &SearchService{store: store, resolver: resolver, embedder: embedder, reranker: reranker, now: time.Now}
}

// SetQueryRewriter 注入查询改写器（P1-E；nil=不改写，保持原行为）。
func (s *SearchService) SetQueryRewriter(r QueryRewriter) { s.rewriter = r }

// Search 检索页：查询向量化 → 混合检索（RRF Top-50）→ rerank 精排（缺省配置时降级 RRF 排序）→ 分页。
func (s *SearchService) Search(ctx context.Context, kbID int64, q string, page, perPage int) (*SearchResult, error) {
	items, reranked, err := s.searchAll(ctx, kbID, q)
	if err != nil {
		return nil, err
	}
	if page < 1 {
		page = searchDefaultPage
	}
	if perPage < 1 || perPage > searchMaxPer {
		perPage = searchDefaultPer
	}
	total := int64(len(items))
	start := (page - 1) * perPage
	if start >= len(items) {
		return &SearchResult{Items: []SearchItem{}, Total: total, Page: page, PageSize: perPage, Reranked: reranked}, nil
	}
	end := start + perPage
	if end > len(items) {
		end = len(items)
	}
	return &SearchResult{Items: items[start:end], Total: total, Page: page, PageSize: perPage, Reranked: reranked}, nil
}

// SearchTopN 问答引用（M6）：rerank 精排后取 Top-N（PRD R5 引用上限 5）。
func (s *SearchService) SearchTopN(ctx context.Context, kbID int64, q string, n int) ([]SearchItem, error) {
	if n <= 0 {
		n = 5
	}
	items, _, err := s.searchAll(ctx, kbID, q)
	if err != nil {
		return nil, err
	}
	if len(items) > n {
		items = items[:n]
	}
	return items, nil
}

// searchAll 公共管道：校验 → 向量化 → 混合检索 → rerank 精排；返回结果集与「是否经过精排」。
func (s *SearchService) searchAll(ctx context.Context, kbID int64, q string) ([]SearchItem, bool, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, false, NewServiceError(CodeValidation, "查询词 q 不能为空")
	}
	if len([]rune(q)) > searchMaxQueryLen {
		return nil, false, NewServiceError(CodeValidation, "查询词不超过 500 字符")
	}

	// 查询改写（P1-E）：仅对中文长问句按需触发；失败/超时静默回退原查询，
	// 不阻断检索。改写结果用于向量化与关键词两路；rerank 仍用用户原问句。
	retrievalQuery := q
	if s.rewriter != nil {
		rewritten, rerr := s.rewriter.Rewrite(ctx, q)
		if rerr == nil && rewritten != "" {
			retrievalQuery = rewritten
		}
	}

	// 查询向量化（库级 embedding 覆盖 > 全局默认；缺省 → MODEL_001）
	var cfg llm.ResolvedConfig
	var err error
	if r, ok := s.resolver.(kbEmbeddingResolver); ok {
		cfg, err = r.ResolveEmbedding(ctx, kbID)
	} else {
		cfg, err = s.resolver.GetDefault(ctx, model.ModelPurposeEmbedding)
	}
	if err != nil {
		return nil, false, err
	}
	vecs, err := s.embedder.Embed(ctx, cfg, []string{retrievalQuery})
	if err != nil {
		return nil, false, err
	}
	if len(vecs) == 0 {
		return nil, false, NewServiceError("INTERNAL", "查询向量化无结果")
	}

	// 混合检索（DB 侧耗时单独计量；向量化/精排的耗时与失败由 llm.Provider 层埋点覆盖）
	start := time.Now()
	hits, err := s.store.HybridSearch(
		ctx, kbID, vecs[0], retrievalQuery, searchCandidates, cfg.EntryID,
	)
	metrics.ObserveStage("search_hybrid", time.Since(start))
	if err != nil {
		metrics.StageFailure("search_hybrid", "error")
		return nil, false, err
	}
	if len(hits) == 0 {
		return []SearchItem{}, false, nil
	}

	// rerank 精排：库级覆盖 > 全局默认；未配置或调用失败时降级为 RRF 排序（调参笔记 §2）
	hits, reranked := s.tryRerank(ctx, kbID, q, hits)

	items := make([]SearchItem, 0, len(hits))
	for _, h := range hits {
		items = append(items, SearchItem{
			ChunkID:     h.ChunkID,
			DocumentID:  h.DocumentID,
			FilePath:    h.FilePath,
			LineStart:   h.LineStart,
			LineEnd:     h.LineEnd,
			HeadingPath: h.HeadingPath,
			Content:     h.Content,
			Score:       h.Score,
		})
	}
	return items, reranked, nil
}

// tryRerank 精排重排；rerank 未配置/失败时静默降级（不影响检索可用性），并记录降级指标。
func (s *SearchService) tryRerank(
	ctx context.Context, kbID int64, q string, hits []repo.SearchHit,
) ([]repo.SearchHit, bool) {
	if s.reranker == nil {
		metrics.StageFailure("search_rerank", "unconfigured")
		return hits, false
	}
	var cfg llm.ResolvedConfig
	var err error
	if r, ok := s.resolver.(kbRerankResolver); ok {
		cfg, err = r.ResolveRerank(ctx, kbID)
	} else {
		cfg, err = s.resolver.GetDefault(ctx, model.ModelPurposeRerank)
	}
	if err != nil {
		metrics.StageFailure("search_rerank", "unconfigured") // 未配置默认 rerank：降级
		return hits, false
	}
	docs := make([]string, len(hits))
	for i, h := range hits {
		docs[i] = h.Content
	}
	scores, err := s.reranker.Rerank(ctx, cfg, q, docs)
	if err != nil || len(scores) != len(hits) {
		metrics.StageFailure("search_rerank", "failed") // 精排失败：降级
		return hits, false
	}
	// 稳定排序：按 rerank 分数降序，同分保持 RRF 顺序（hits 与 scores 打包后排序）
	type scored struct {
		hit   repo.SearchHit
		score float64
	}
	pairs := make([]scored, len(hits))
	for i, h := range hits {
		pairs[i] = scored{hit: h, score: scores[i]}
	}
	sort.SliceStable(pairs, func(i, j int) bool { return pairs[i].score > pairs[j].score })
	for i, p := range pairs {
		hits[i] = p.hit
	}
	return hits, true
}
