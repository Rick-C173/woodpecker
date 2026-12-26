package service

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"woodpecker/internal/llm"
	"woodpecker/internal/metrics"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// 检索参数（调参笔记 md/调参笔记.md 记录迭代）。
const (
	searchCandidates  = 50  // 混合检索候选数（送 rerank）
	searchMaxQueryLen = 500 // 查询词最大长度
	searchDefaultPage = 1
	searchDefaultPer  = 20
	searchMaxPer      = 100
)

// 模型条目 params 里的检索阈值项。阈值不全局写死：不同向量模型的相似度分布不同
// （bge-m3 实测无关内容余弦相似度 0.29～0.41、相关内容 0.68），要按模型用自己的语料校准。
const (
	// paramMinSimilarity 向量模型条目：向量命中的余弦相似度下限（0～1）；未配置用存储层缺省（0.15）。
	paramMinSimilarity = "min_similarity"
	// paramMinRelevance 重排模型条目：重排分数下限，低于它的分块从结果里剔除；未配置不截断。
	paramMinRelevance = "min_relevance"
)

// SearchStore 混合检索存储（repo.SearchRepo 满足）。
type SearchStore interface {
	HybridSearch(ctx context.Context, kbID int64, queryVec []float32, keyword string, candidates int,
		embeddingEntryID int64, th repo.SearchThresholds) ([]repo.SearchHit, error)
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

// SearchItem 检索结果条目（md/API设计.md 快照字段）。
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
	// 网页文档原文地址（仅 url 类型文档；其余为 null）
	SourceURL *string `json:"source_url"`
	// 分块内容快照
	Content string `json:"content"`
	// 融合得分（RRF 倒数排名之和，越大越相关）。仅供排查：rerank 精排后它与展示顺序无关；
	// 前端按名次展示相关度档位，不展示该分数。
	Score float64 `json:"score"`
}

// SearchResult 检索响应（分页信封）。
type SearchResult struct {
	// 命中条目（按相关度排序）
	Items []SearchItem `json:"items"`
	// 当前候选集条数（rerank/阈值过滤后、分页前；不是全库命中总数）
	Total int64 `json:"total"`
	// 混合检索送入精排的候选上限（固定 50）
	CandidateLimit int `json:"candidate_limit"`
	// 原始检索候选是否达到上限；true 表示可能还有未进入精排的内容
	Truncated bool `json:"truncated"`
	// 当前页码
	Page int `json:"page"`
	// 每页条数（默认 20，最大 100）
	PageSize int `json:"page_size"`
	// 是否经过 rerank 精排（false = rerank 未配置或调用失败，结果为 RRF 融合序）。
	// 阶段一可观测性：降级不再静默，前端可据此展示质量标记。
	Reranked bool `json:"reranked"`
}

// SearchService 混合检索（检索页 + 问答引用复用）。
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

// SearchTopN 问答引用（M6）：rerank 精排后取 Top-N（PRD R5 引用上限 5）。
func (s *SearchService) SearchTopN(ctx context.Context, kbID int64, q string, n int) ([]SearchItem, error) {
	return s.SearchTopNWithHistory(ctx, kbID, q, nil, n)
}

// SearchTopNWithHistory 问答引用（多轮）：history 为最近几轮问答。追问（「那第二种呢」）
// 先结合历史改写成独立问题再检索；rerank 也用改写后的独立问题——单句关键词扩展改写
// 的产物是关键词串，rerank 仍用原问句。
func (s *SearchService) SearchTopNWithHistory(
	ctx context.Context, kbID int64, q string, history []ChatTurn, n int,
) ([]SearchItem, error) {
	if n <= 0 {
		n = 5
	}
	items, _, _, err := s.searchAll(ctx, metrics.RetrievalSourceChat, kbID, q, history)
	if err != nil {
		return nil, err
	}
	if len(items) > n {
		items = items[:n]
	}
	return items, nil
}

// Search 检索页。
func (s *SearchService) Search(ctx context.Context, kbID int64, q string, page, perPage int) (*SearchResult, error) {
	items, reranked, rawCandidates, err := s.searchAll(ctx, metrics.RetrievalSourceSearchPage, kbID, q, nil)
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
	// 溢出保护（P3-3）：先比较 page-1 与 total/perPage，确保乘积 (page-1)*perPage <= total 后再相乘，
	// 避免极端 page（如 MaxInt64）乘法溢出为负数导致切片越界 panic。
	start := len(items)
	if int64(page-1) <= total/int64(perPage) {
		start = (page - 1) * perPage
		if start > len(items) {
			start = len(items)
		}
	}
	meta := func() (int, bool) { return searchCandidates, rawCandidates >= searchCandidates }
	if start >= len(items) {
		limit, truncated := meta()
		return &SearchResult{Items: []SearchItem{}, Total: total, CandidateLimit: limit, Truncated: truncated,
			Page: page, PageSize: perPage, Reranked: reranked}, nil
	}
	end := start + perPage
	if end > len(items) {
		end = len(items)
	}
	limit, truncated := meta()
	return &SearchResult{Items: items[start:end], Total: total, CandidateLimit: limit, Truncated: truncated,
		Page: page, PageSize: perPage, Reranked: reranked}, nil
}

// searchAll 公共管道：校验 → 查询改写 → 向量化 → 混合检索 → rerank 精排；返回结果集与「是否经过精排」。
// source 由调用入口显式传入（search_page / chat），返回时按互斥四结果计一次 retrieval_requests_total。
func (s *SearchService) searchAll(ctx context.Context, source string, kbID int64, q string, history []ChatTurn) (items []SearchItem, reranked bool, rawCandidates int, err error) {
	defer func() {
		result := metrics.RetrievalNonzero
		switch {
		case err != nil:
			result = metrics.RetrievalError
		case rawCandidates == 0:
			result = metrics.RetrievalZeroRawCandidates
		case len(items) == 0:
			result = metrics.RetrievalZeroAfterRerankFilter
		}
		metrics.RetrievalRequest(source, result)
	}()

	q = strings.TrimSpace(q)
	if q == "" {
		return nil, false, 0, NewServiceError(CodeValidation, "查询词 q 不能为空")
	}
	if len([]rune(q)) > searchMaxQueryLen {
		return nil, false, 0, NewServiceError(CodeValidation, "查询词不超过 500 字符")
	}

	// 查询改写（P1-E）：单句改写仅对中文长问句按需触发，产物用于向量化与关键词两路；
	// 有历史且是追问时改写成独立问题（多轮检索）。失败/超时静默回退原查询，不阻断检索。
	retrievalQuery := q
	rerankQuery := q
	if s.rewriter != nil {
		rewritten, rerr := s.rewrite(ctx, q, history)
		if rerr == nil && rewritten != "" {
			retrievalQuery = rewritten
			if rewritten != q && isFollowUpQuery(q) && len(history) > 0 {
				rerankQuery = rewritten
			}
		}
	}

	// 查询向量化（库级 embedding 覆盖 > 全局默认；缺省 → MODEL_001）
	var cfg llm.ResolvedConfig
	if r, ok := s.resolver.(kbEmbeddingResolver); ok {
		cfg, err = r.ResolveEmbedding(ctx, kbID)
	} else {
		cfg, err = s.resolver.GetDefault(ctx, model.ModelPurposeEmbedding)
	}
	if err != nil {
		return nil, false, 0, err
	}
	vecs, err := s.embedder.Embed(ctx, cfg, []string{retrievalQuery})
	if err != nil {
		return nil, false, 0, err
	}
	if len(vecs) == 0 {
		return nil, false, 0, NewServiceError("INTERNAL", "查询向量化无结果")
	}

	// 混合检索（DB 侧耗时单独计量；向量化/精排的耗时与失败由 llm.Provider 层埋点覆盖）。
	// 向量阈值按模型校准（params.min_similarity）：存储层用余弦距离判定，相似度下限换算为距离上限；
	// 指针区分「未配置」（nil → 默认 0.85）与显式 0/1（P2-6：min_similarity=1 → MaxDistance=0 精确匹配）。
	th := repo.SearchThresholds{}
	if minSim := paramFloatPtrFromJSON(cfg.Params, paramMinSimilarity); minSim != nil {
		maxDist := 1 - *minSim
		th.MaxDistance = &maxDist
	}
	start := time.Now()
	hits, err := s.store.HybridSearch(
		ctx, kbID, vecs[0], retrievalQuery, searchCandidates, cfg.EntryID, th,
	)
	metrics.ObserveStage("search_hybrid", time.Since(start))
	metrics.StageCall(metrics.StageSearchHybrid, metrics.ClassifyStageOutcome(ctx, err))
	if err != nil {
		metrics.StageFailure("search_hybrid", "error")
		return nil, false, 0, err
	}
	rawCandidates = len(hits)
	if len(hits) == 0 {
		return []SearchItem{}, false, 0, nil
	}

	// rerank 精排：库级覆盖 > 全局默认；未配置或调用失败时降级为 RRF 排序（调参笔记 §2）
	hits, reranked = s.tryRerank(ctx, kbID, rerankQuery, hits)

	items = make([]SearchItem, 0, len(hits))
	for _, h := range hits {
		items = append(items, SearchItem{
			ChunkID:     h.ChunkID,
			DocumentID:  h.DocumentID,
			FilePath:    h.FilePath,
			LineStart:   h.LineStart,
			LineEnd:     h.LineEnd,
			HeadingPath: h.HeadingPath,
			SourceURL:   redactSourceURL(h.SourceURL),
			Content:     h.Content,
			Score:       h.Score,
		})
	}
	return items, reranked, rawCandidates, nil
}

// rewrite 选择改写入口：改写器支持结合历史（追问改写）且带有历史时走多轮入口，否则走单句入口。
func (s *SearchService) rewrite(ctx context.Context, q string, history []ChatTurn) (string, error) {
	if cr, ok := s.rewriter.(ContextualQueryRewriter); ok && len(history) > 0 {
		return cr.RewriteWithContext(ctx, q, history)
	}
	return s.rewriter.Rewrite(ctx, q)
}

// tryRerank 精排重排；rerank 未配置/失败时静默降级（不影响检索可用性），并记录降级指标。
func (s *SearchService) tryRerank(
	ctx context.Context, kbID int64, q string, hits []repo.SearchHit,
) ([]repo.SearchHit, bool) {
	if s.reranker == nil {
		metrics.StageFailure("search_rerank", "unconfigured")
		metrics.RerankStep(metrics.RerankUnconfigured)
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
		metrics.StageFailure("search_rerank", "unconfigured") // 保持既有指标标签口径不变
		if isRerankUnconfiguredErr(err) {
			metrics.RerankStep(metrics.RerankUnconfigured)
		} else {
			// 配置读取 DB/系统异常或非“未配置”业务错误：新指标归入 failed，但业务仍按原逻辑回退 RRF。
			metrics.RerankStep(metrics.RerankFailed)
		}
		return hits, false
	}
	docs := make([]string, len(hits))
	for i, h := range hits {
		docs[i] = h.Content
	}
	scores, err := s.reranker.Rerank(ctx, cfg, q, docs)
	if err != nil || len(scores) != len(hits) {
		metrics.StageFailure("search_rerank", "failed") // 精排失败：降级
		metrics.RerankStep(metrics.RerankFailed)
		return hits, false
	}
	// 稳定排序：按 rerank 分数降序，同分保持 RRF 顺序（hits 与 scores 打包后排序）
	type scored struct {
		hit   repo.SearchHit
		score float64
	}
	pairs := make([]scored, 0, len(hits))
	for i, h := range hits {
		// -Inf 表示服务端因 top_n 截断未返回该候选，不参与排序与 min_relevance 过滤；
		// 真实 rerank 分数（含负分）不会被未返回项的占位值挤出或反超。
		if math.IsInf(scores[i], -1) {
			continue
		}
		pairs = append(pairs, scored{hit: h, score: scores[i]})
	}
	if len(pairs) == 0 {
		metrics.StageFailure("search_rerank", "failed") // 未返回任何有效候选：降级 RRF，不误报空结果
		metrics.RerankStep(metrics.RerankFailed)
		return hits, false
	}
	sort.SliceStable(pairs, func(i, j int) bool { return pairs[i].score > pairs[j].score })
	// 分数截断（params.min_relevance）：重排分低的分块不是"排后面"，而是不该作为依据出现。
	// 不设截断时"没有相关资料"这个状态触发不了，回答能否承认依据不足全看模型是否服从提示词。
	if floor := paramFloatPtrFromJSON(cfg.Params, paramMinRelevance); floor != nil {
		kept := pairs[:0]
		for _, p := range pairs {
			if p.score >= *floor {
				kept = append(kept, p)
			}
		}
		pairs = kept
	}
	hits = make([]repo.SearchHit, len(pairs))
	for i, p := range pairs {
		hits[i] = p.hit
	}
	// 已返回有效分数即记 applied；即使随后 min_relevance 把结果截为 0 条也不改判 failed。
	metrics.RerankStep(metrics.RerankApplied)
	return hits, true
}

// isRerankUnconfiguredErr 判断配置解析错误是否为明确的“未配置默认 rerank”业务码（MODEL_001）。
// repo.ErrNotFound 或通用 DB/系统异常不属于该业务码（真实 ModelConfigService.GetDefault 已将缺省包装为 MODEL_001）。
func isRerankUnconfiguredErr(err error) bool {
	var se *ServiceError
	return errors.As(err, &se) && se.Code == CodeModelNoDefault
}
