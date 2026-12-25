package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
	"woodpecker/internal/service"
)

// ---- 检索测试替身 ----

type fakeSearchStore struct {
	hits                []repo.SearchHit
	err                 error
	gotKB               int64
	gotKW               string
	gotEmbeddingEntryID int64
	gotTH               repo.SearchThresholds
}

func (f *fakeSearchStore) HybridSearch(_ context.Context, kbID int64, _ []float32, keyword string, _ int, embeddingEntryID int64, th repo.SearchThresholds) ([]repo.SearchHit, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.gotKB, f.gotKW = kbID, keyword
	f.gotEmbeddingEntryID = embeddingEntryID
	f.gotTH = th
	return f.hits, nil
}

type fakeSearchEmbedder struct {
	err      error
	empty    bool
	gotTexts []string
}

func (f *fakeSearchEmbedder) Embed(_ context.Context, _ llm.ResolvedConfig, texts []string) ([][]float32, error) {
	f.gotTexts = append([]string(nil), texts...)
	if f.err != nil {
		return nil, f.err
	}
	if f.empty {
		return nil, nil
	}
	return [][]float32{{0.1, 0.2}}, nil
}

type fakeSearchResolver struct {
	embedErr     error
	rerankErr    error
	embedParams  string // 向量条目 params（JSON）
	rerankParams string // 重排条目 params（JSON）
}

func (f *fakeSearchResolver) GetDefault(_ context.Context, purpose int16) (llm.ResolvedConfig, error) {
	switch purpose {
	case model.ModelPurposeEmbedding:
		if f.embedErr != nil {
			return llm.ResolvedConfig{}, f.embedErr
		}
		return llm.ResolvedConfig{ModelName: "bge-m3", Params: f.embedParams}, nil
	case model.ModelPurposeRerank:
		if f.rerankErr != nil {
			return llm.ResolvedConfig{}, f.rerankErr
		}
		return llm.ResolvedConfig{ModelName: "bge-reranker", Params: f.rerankParams}, nil
	}
	return llm.ResolvedConfig{}, errors.New("unexpected purpose")
}

type fakeSearchReranker struct {
	scores   []float64
	err      error
	calls    int
	gotQuery string
	gotCfg   llm.ResolvedConfig
}

func (f *fakeSearchReranker) Rerank(_ context.Context, cfg llm.ResolvedConfig, query string, _ []string) ([]float64, error) {
	f.calls++
	f.gotQuery = query
	f.gotCfg = cfg
	if f.err != nil {
		return nil, f.err
	}
	return f.scores, nil
}

// fakeKBRerankResolver 同时支持默认解析与知识库级重排解析（二期）。
type fakeKBRerankResolver struct {
	fakeSearchResolver
	cfg          llm.ResolvedConfig
	embeddingCfg llm.ResolvedConfig
	err          error
	gotKB        int64
}

func (f *fakeKBRerankResolver) ResolveRerank(_ context.Context, kbID int64) (llm.ResolvedConfig, error) {
	f.gotKB = kbID
	if f.err != nil {
		return llm.ResolvedConfig{}, f.err
	}
	return f.cfg, nil
}

func (f *fakeKBRerankResolver) ResolveEmbedding(context.Context, int64) (llm.ResolvedConfig, error) {
	return f.embeddingCfg, nil
}

type fakeSearchRewriter struct {
	out   string
	err   error
	calls int
	got   string
}

func (f *fakeSearchRewriter) Rewrite(_ context.Context, q string) (string, error) {
	f.calls++
	f.got = q
	if f.err != nil {
		return q, f.err
	}
	return f.out, nil
}

func mkHit(id int64, content string) repo.SearchHit {
	return repo.SearchHit{ChunkID: id, DocumentID: 100 + id, Content: content, Score: 1.0 / (60 + float64(id))}
}

func newSearchSvc(store service.SearchStore, embed *fakeSearchEmbedder, resolver *fakeSearchResolver, rerank service.SearchReranker) *service.SearchService {
	// rerank 参数为接口类型：传 nil 才是真正的「未注入 reranker」（*fakeSearchReranker(nil)
	// 会变成持有 nil 指针的非 nil 接口，绕过 tryRerank 的 nil 判断）
	return service.NewSearchService(store, resolver, embed, rerank)
}

// ---- 用例 ----

// TestSearchUsesKBRerankOverride 二期：检索按知识库解析 rerank 覆盖。
func TestSearchUsesKBRerankOverride(t *testing.T) {
	store := &fakeSearchStore{hits: []repo.SearchHit{mkHit(1, "a"), mkHit(2, "b")}}
	resolver := &fakeKBRerankResolver{
		cfg:          llm.ResolvedConfig{EntryID: 42, ModelName: "kb-reranker"},
		embeddingCfg: llm.ResolvedConfig{EntryID: 55, ModelName: "kb-embed"},
	}
	reranker := &fakeSearchReranker{scores: []float64{0.1, 0.9}}
	svc := service.NewSearchService(store, resolver, &fakeSearchEmbedder{}, reranker)

	_, err := svc.Search(context.Background(), 77, "限流", 1, 20)
	require.NoError(t, err)
	assert.Equal(t, int64(77), resolver.gotKB, "应按知识库解析 rerank")
	assert.Equal(t, "kb-reranker", reranker.gotCfg.ModelName)
	assert.Equal(t, int64(55), store.gotEmbeddingEntryID, "查询向量模型 ID 应下推给检索过滤")
}

func TestSearchNormalAndPaging(t *testing.T) {
	store := &fakeSearchStore{hits: []repo.SearchHit{mkHit(1, "限流实现"), mkHit(2, "限流配置"), mkHit(3, "无关")}}
	svc := newSearchSvc(store, &fakeSearchEmbedder{}, &fakeSearchResolver{}, &fakeSearchReranker{})
	ctx := context.Background()

	res, err := svc.Search(ctx, 10, "限流实现", 1, 2)
	require.NoError(t, err)
	assert.Equal(t, int64(3), res.Total)
	assert.Equal(t, 50, res.CandidateLimit)
	assert.False(t, res.Truncated)
	require.Len(t, res.Items, 2)
	assert.Equal(t, int64(1), res.Items[0].ChunkID)
	assert.Equal(t, int64(10), store.gotKB)
	assert.Equal(t, "限流实现", store.gotKW)

	// 第二页：只剩 1 条
	res, err = svc.Search(ctx, 10, "限流实现", 2, 2)
	require.NoError(t, err)
	require.Len(t, res.Items, 1)
	assert.Equal(t, int64(3), res.Items[0].ChunkID)

	// 页越界 → 空但 total 正确
	res, err = svc.Search(ctx, 10, "限流实现", 9, 2)
	require.NoError(t, err)
	assert.Empty(t, res.Items)
	assert.Equal(t, int64(3), res.Total)

	// page_size 非法 → 归一化 20
	res, err = svc.Search(ctx, 10, "限流实现", 0, 999)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Page)
	assert.Equal(t, 20, res.PageSize)
}

func TestSearchSourceURLAndTruncatedCandidates(t *testing.T) {
	source := "https://example.com/guide"
	hit := mkHit(1, "网页内容")
	hit.SourceURL = &source
	store := &fakeSearchStore{hits: []repo.SearchHit{hit}}
	svc := newSearchSvc(store, &fakeSearchEmbedder{}, &fakeSearchResolver{}, nil)
	res, err := svc.Search(context.Background(), 10, "网页", 1, 20)
	require.NoError(t, err)
	require.Len(t, res.Items, 1)
	require.NotNil(t, res.Items[0].SourceURL)
	assert.Equal(t, source, *res.Items[0].SourceURL)

	store.hits = make([]repo.SearchHit, 50)
	for i := range store.hits {
		store.hits[i] = mkHit(int64(i+1), "候选")
	}
	res, err = svc.Search(context.Background(), 10, "候选", 1, 20)
	require.NoError(t, err)
	assert.True(t, res.Truncated, "原始候选达到 50 即提示可能截断")
	assert.Equal(t, int64(50), res.Total)
}

func TestSearchValidation(t *testing.T) {
	svc := newSearchSvc(&fakeSearchStore{}, &fakeSearchEmbedder{}, &fakeSearchResolver{}, nil)

	// 空查询 → 422
	_, err := svc.Search(context.Background(), 10, "  ", 1, 20)
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	// 超长查询 → 422
	long := make([]rune, 501)
	for i := range long {
		long[i] = '词'
	}
	_, err = svc.Search(context.Background(), 10, string(long), 1, 20)
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
}

func TestSearchEmptyState(t *testing.T) {
	store := &fakeSearchStore{hits: []repo.SearchHit{}}
	svc := newSearchSvc(store, &fakeSearchEmbedder{}, &fakeSearchResolver{}, nil)
	res, err := svc.Search(context.Background(), 10, "不存在的词", 1, 20)
	require.NoError(t, err)
	assert.Empty(t, res.Items, "空态：items 为空数组")
	assert.Equal(t, int64(0), res.Total)
}

func TestSearchEmbeddingConfigMissing(t *testing.T) {
	svc := newSearchSvc(&fakeSearchStore{}, &fakeSearchEmbedder{}, &fakeSearchResolver{embedErr: service.NewServiceError("MODEL_001", "缺默认")}, nil)
	_, err := svc.Search(context.Background(), 10, "q", 1, 20)
	assert.Equal(t, "MODEL_001", svcErr(t, err).Code, "缺默认 embedding 透传 MODEL_001")
}

func TestSearchEmbedEmptyResult(t *testing.T) {
	svc := newSearchSvc(&fakeSearchStore{}, &fakeSearchEmbedder{empty: true}, &fakeSearchResolver{}, nil)
	_, err := svc.Search(context.Background(), 10, "q", 1, 20)
	assert.Equal(t, "INTERNAL", svcErr(t, err).Code)
}

func TestSearchEmbedErrorPassthrough(t *testing.T) {
	boom := errors.New("模型服务不可用")
	svc := newSearchSvc(&fakeSearchStore{}, &fakeSearchEmbedder{err: boom}, &fakeSearchResolver{}, nil)
	_, err := svc.Search(context.Background(), 10, "q", 1, 20)
	require.ErrorIs(t, err, boom)
}

func TestSearchStoreErrorPassthrough(t *testing.T) {
	boom := errors.New("db down")
	svc := newSearchSvc(&fakeSearchStore{err: boom}, &fakeSearchEmbedder{}, &fakeSearchResolver{}, nil)
	_, err := svc.Search(context.Background(), 10, "q", 1, 20)
	require.ErrorIs(t, err, boom)
}

func TestSearchRerankReorder(t *testing.T) {
	// RRF 顺序 1,2,3；rerank 希望顺序 3,1,2
	store := &fakeSearchStore{hits: []repo.SearchHit{mkHit(1, "a"), mkHit(2, "b"), mkHit(3, "c")}}
	rerank := &fakeSearchReranker{scores: []float64{0.5, 0.9, 0.99}}
	svc := newSearchSvc(store, &fakeSearchEmbedder{}, &fakeSearchResolver{}, rerank)

	res, err := svc.Search(context.Background(), 10, "q", 1, 20)
	require.NoError(t, err)
	assert.Equal(t, 1, rerank.calls)
	assert.True(t, res.Reranked, "rerank 成功 → 显式标记")
	assert.Equal(t, int64(3), res.Items[0].ChunkID, "rerank 分数最高的排最前")
	assert.Equal(t, int64(2), res.Items[1].ChunkID)
	assert.Equal(t, int64(1), res.Items[2].ChunkID)
	// score 字段保留 RRF 融合分（API 示例量级）
	assert.Less(t, res.Items[0].Score, 0.05)
}

func TestSearchRerankNotConfiguredFallsBack(t *testing.T) {
	store := &fakeSearchStore{hits: []repo.SearchHit{mkHit(1, "a"), mkHit(2, "b")}}
	rerank := &fakeSearchReranker{scores: []float64{0.9, 0.1}}
	svc := newSearchSvc(store, &fakeSearchEmbedder{}, &fakeSearchResolver{rerankErr: service.NewServiceError("MODEL_001", "缺默认")}, rerank)

	res, err := svc.Search(context.Background(), 10, "q", 1, 20)
	require.NoError(t, err)
	assert.Equal(t, 0, rerank.calls, "未配置 rerank 时不调用")
	assert.False(t, res.Reranked, "未配置 rerank → 降级标记（阶段一：不再静默）")
	assert.Equal(t, int64(1), res.Items[0].ChunkID, "保持 RRF 顺序")
}

// TestSearchRerankNilDegrades reranker 未注入（最小组装/测试态）同样显式降级标记。
func TestSearchRerankNilDegrades(t *testing.T) {
	store := &fakeSearchStore{hits: []repo.SearchHit{mkHit(1, "a")}}
	svc := newSearchSvc(store, &fakeSearchEmbedder{}, &fakeSearchResolver{}, nil)

	res, err := svc.Search(context.Background(), 10, "q", 1, 20)
	require.NoError(t, err)
	assert.False(t, res.Reranked)
}

func TestSearchRerankErrorFallsBack(t *testing.T) {
	store := &fakeSearchStore{hits: []repo.SearchHit{mkHit(1, "a"), mkHit(2, "b")}}
	rerank := &fakeSearchReranker{err: errors.New("rerank down")}
	svc := newSearchSvc(store, &fakeSearchEmbedder{}, &fakeSearchResolver{}, rerank)

	res, err := svc.Search(context.Background(), 10, "q", 1, 20)
	require.NoError(t, err, "rerank 失败应降级而非报错")
	assert.False(t, res.Reranked, "rerank 失败 → 降级标记（阶段一：不再静默）")
	assert.Equal(t, int64(1), res.Items[0].ChunkID, "保持 RRF 顺序")
}

// 阈值按模型校准：向量条目 params.min_similarity 换算成距离上限传给存储层；重排条目
// params.min_relevance 低于阈值的分块被剔除。未配置或缺省时不改变行为。
func TestSearchPerModelThresholds(t *testing.T) {
	three := func() []repo.SearchHit {
		return []repo.SearchHit{mkHit(1, "a"), mkHit(2, "b"), mkHit(3, "c")}
	}

	// 配置了阈值
	store := &fakeSearchStore{hits: three()}
	rerank := &fakeSearchReranker{scores: []float64{0.9, 0.2, 0.7}}
	resolver := &fakeSearchResolver{embedParams: `{"min_similarity":0.5}`, rerankParams: `{"min_relevance":0.6}`}
	res, err := newSearchSvc(store, &fakeSearchEmbedder{}, resolver, rerank).Search(context.Background(), 10, "q", 1, 20)
	require.NoError(t, err)
	require.NotNil(t, store.gotTH.MaxDistance)
	assert.InDelta(t, 0.5, *store.gotTH.MaxDistance, 1e-9, "相似度下限 0.5 → 距离上限 0.5")
	require.Len(t, res.Items, 2, "重排分 0.2 的分块被截断")
	assert.Equal(t, int64(1), res.Items[0].ChunkID)
	assert.Equal(t, int64(3), res.Items[1].ChunkID)

	// 数字字符串同样接受
	store = &fakeSearchStore{hits: three()}
	resolver = &fakeSearchResolver{embedParams: `{"min_similarity":"0.35"}`}
	_, err = newSearchSvc(store, &fakeSearchEmbedder{}, resolver, nil).Search(context.Background(), 10, "q", 1, 20)
	require.NoError(t, err)
	require.NotNil(t, store.gotTH.MaxDistance)
	assert.InDelta(t, 0.65, *store.gotTH.MaxDistance, 1e-9)

	// 边界值不被哨兵吞掉（P2-6）：min_similarity=1 → 距离上限 0；min_similarity=0 → 距离上限 1
	for minSim, wantDist := range map[string]float64{"1": 0, "0": 1} {
		store = &fakeSearchStore{hits: three()}
		resolver = &fakeSearchResolver{embedParams: `{"min_similarity":` + minSim + `}`}
		_, err = newSearchSvc(store, &fakeSearchEmbedder{}, resolver, nil).Search(context.Background(), 10, "q", 1, 20)
		require.NoError(t, err)
		require.NotNil(t, store.gotTH.MaxDistance, "min_similarity="+minSim+" 必须显式传值")
		assert.InDelta(t, wantDist, *store.gotTH.MaxDistance, 1e-9)
	}

	// 未配置：存储层缺省阈值、不截断
	store = &fakeSearchStore{hits: three()}
	rerank = &fakeSearchReranker{scores: []float64{0.9, 0.2, 0.7}}
	res, err = newSearchSvc(store, &fakeSearchEmbedder{}, &fakeSearchResolver{}, rerank).Search(context.Background(), 10, "q", 1, 20)
	require.NoError(t, err)
	assert.Nil(t, store.gotTH.MaxDistance, "nil → 存储层缺省 0.85")
	assert.Len(t, res.Items, 3)

	// params 写坏了不致检索失败：按未配置处理
	store = &fakeSearchStore{hits: three()}
	rerank = &fakeSearchReranker{scores: []float64{0.9, 0.2, 0.7}}
	resolver = &fakeSearchResolver{embedParams: `{"min_similarity":"abc"}`, rerankParams: `not json`}
	res, err = newSearchSvc(store, &fakeSearchEmbedder{}, resolver, rerank).Search(context.Background(), 10, "q", 1, 20)
	require.NoError(t, err)
	assert.Nil(t, store.gotTH.MaxDistance)
	assert.Len(t, res.Items, 3)

	// 截断后全部剔除 → 空态（问答据此直接回答"未找到相关资料"）
	store = &fakeSearchStore{hits: three()}
	rerank = &fakeSearchReranker{scores: []float64{0.1, 0.2, 0.15}}
	resolver = &fakeSearchResolver{rerankParams: `{"min_relevance":0.3}`}
	res, err = newSearchSvc(store, &fakeSearchEmbedder{}, resolver, rerank).Search(context.Background(), 10, "q", 1, 20)
	require.NoError(t, err)
	assert.Empty(t, res.Items)
	assert.True(t, res.Reranked)
}

func TestSearchTopN(t *testing.T) {
	hits := []repo.SearchHit{mkHit(1, "a"), mkHit(2, "b"), mkHit(3, "c"), mkHit(4, "d"), mkHit(5, "e"), mkHit(6, "f")}
	store := &fakeSearchStore{hits: hits}
	rerank := &fakeSearchReranker{scores: []float64{0.1, 0.2, 0.3, 0.4, 0.9, 0.5}}
	svc := newSearchSvc(store, &fakeSearchEmbedder{}, &fakeSearchResolver{}, rerank)

	items, err := svc.SearchTopN(context.Background(), 10, "q", 5)
	require.NoError(t, err)
	require.Len(t, items, 5, "R5：引用上限 Top-5")
	assert.Equal(t, int64(5), items[0].ChunkID, "rerank 最高分 0.9")
	assert.Equal(t, int64(6), items[1].ChunkID)
}

// P1-E：改写结果用于向量化与关键词两路；rerank 仍使用用户原问句。
func TestSearchUsesRewrittenQueryForRetrieval(t *testing.T) {
	store := &fakeSearchStore{hits: []repo.SearchHit{mkHit(1, "a")}}
	embed := &fakeSearchEmbedder{}
	rerank := &fakeSearchReranker{scores: []float64{0.5}}
	rewriter := &fakeSearchRewriter{out: "数据库 连接池 默认参数"}
	svc := newSearchSvc(store, embed, &fakeSearchResolver{}, rerank)
	svc.SetQueryRewriter(rewriter)

	original := "数据库连接池的默认参数是多少"
	_, err := svc.Search(context.Background(), 10, original, 1, 20)
	require.NoError(t, err)
	require.Equal(t, original, rewriter.got)
	assert.Equal(t, "数据库 连接池 默认参数", embed.gotTexts[0], "向量化应使用改写查询")
	assert.Equal(t, "数据库 连接池 默认参数", store.gotKW, "关键词检索应使用改写查询")
	assert.Equal(t, original, rerank.gotQuery, "rerank 应使用用户原问句")
}

// P1-E：改写失败不阻断检索，回退原查询。
func TestSearchRewriteFailureFallsBack(t *testing.T) {
	store := &fakeSearchStore{hits: []repo.SearchHit{mkHit(1, "a")}}
	embed := &fakeSearchEmbedder{}
	rewriter := &fakeSearchRewriter{err: errors.New("rewrite down")}
	svc := newSearchSvc(store, embed, &fakeSearchResolver{}, &fakeSearchReranker{scores: []float64{0.5}})
	svc.SetQueryRewriter(rewriter)

	original := "数据库连接池的默认参数是多少"
	_, err := svc.Search(context.Background(), 10, original, 1, 20)
	require.NoError(t, err, "改写失败应回退，不影响检索")
	assert.Equal(t, original, embed.gotTexts[0])
	assert.Equal(t, original, store.gotKW)
}
