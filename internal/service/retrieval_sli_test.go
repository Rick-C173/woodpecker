package service_test

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
	"woodpecker/internal/metrics"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
	"woodpecker/internal/service"
)

func TestRerankStepThreeOutcomes(t *testing.T) {
	hits := []repo.SearchHit{mkHit(1, "doc-a"), mkHit(2, "doc-b")}

	// 1) applied ×3（含改变顺序，以及 min_relevance 截成 0 条也算 applied）。
	for _, tc := range []struct {
		name      string
		params    string
		scores    []float64
		wantFirst int64
		wantTotal int
	}{
		{"reorder", "", []float64{0.1, 0.95}, 2, 2},
		{"filtered_to_zero_still_applied", `{"min_relevance":0.9}`, []float64{0.1, 0.2}, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resolver := &fakeSearchResolver{rerankParams: tc.params}
			reranker := &fakeSearchReranker{scores: tc.scores}
			svc := newSearchSvc(&fakeSearchStore{hits: hits}, &fakeSearchEmbedder{}, resolver, reranker)
			before := counterSnapshot(t, "woodpecker_rerank_step_total")
			for i := 0; i < 3; i++ {
				res, err := svc.Search(context.Background(), 10, "q", 1, 20)
				require.NoError(t, err)
				assert.True(t, res.Reranked)
				assert.Equal(t, int64(tc.wantTotal), res.Total)
				if tc.wantFirst > 0 {
					assert.Equal(t, tc.wantFirst, res.Items[0].ChunkID, "按 rerank 分数重排")
				}
			}
			after := counterSnapshot(t, "woodpecker_rerank_step_total")
			assert.InDelta(t, 3, counterDelta(before, after, "outcome", metrics.RerankApplied), 0)
			assert.InDelta(t, 0, counterDelta(before, after, "outcome", metrics.RerankUnconfigured), 0)
			assert.InDelta(t, 0, counterDelta(before, after, "outcome", metrics.RerankFailed), 0)
		})
	}

	// 2) unconfigured ×3：nil reranker / MODEL_001 业务码均归 unconfigured。
	t.Run("unconfigured_variants", func(t *testing.T) {
		before := counterSnapshot(t, "woodpecker_rerank_step_total")
		svcNil := newSearchSvc(&fakeSearchStore{hits: hits}, &fakeSearchEmbedder{}, &fakeSearchResolver{}, nil)
		for i := 0; i < 3; i++ {
			res, err := svcNil.Search(context.Background(), 10, "q", 1, 20)
			require.NoError(t, err)
			assert.False(t, res.Reranked)
		}
		svcNoDefault := newSearchSvc(&fakeSearchStore{hits: hits}, &fakeSearchEmbedder{},
			&fakeSearchResolver{rerankErr: service.NewServiceError(service.CodeModelNoDefault, "未配置默认重排模型")}, &fakeSearchReranker{})
		for i := 0; i < 3; i++ {
			res, err := svcNoDefault.Search(context.Background(), 10, "q", 1, 20)
			require.NoError(t, err)
			assert.False(t, res.Reranked)
			assert.Equal(t, int64(2), res.Total, "未配置回退 RRF 原候选")
		}
		after := counterSnapshot(t, "woodpecker_rerank_step_total")
		assert.InDelta(t, 6, counterDelta(before, after, "outcome", metrics.RerankUnconfigured), 0)
		assert.InDelta(t, 0, counterDelta(before, after, "outcome", metrics.RerankApplied), 0)
		assert.InDelta(t, 0, counterDelta(before, after, "outcome", metrics.RerankFailed), 0)
	})

	// 3) failed ×3：rerank 调用失败 / 分数条数不符 / resolver DB 系统异常（绝不记 unconfigured）。
	t.Run("failed_variants_and_db_error_not_unconfigured", func(t *testing.T) {
		cases := []struct {
			name     string
			resolver *fakeSearchResolver
			reranker service.SearchReranker
		}{
			{"call_error", &fakeSearchResolver{}, &fakeSearchReranker{err: errors.New("rerank HTTP 500")}},
			{"score_len_mismatch", &fakeSearchResolver{}, &fakeSearchReranker{scores: []float64{0.5}}},
			{"resolver_db_error", &fakeSearchResolver{rerankErr: errors.New("pg: connection refused (SQLSTATE 08001)")}, &fakeSearchReranker{scores: []float64{0.5, 0.6}}},
			{"resolver_other_service_error", &fakeSearchResolver{rerankErr: service.NewServiceError(service.CodeValidation, "参数异常")}, &fakeSearchReranker{scores: []float64{0.5, 0.6}}},
		}
		before := counterSnapshot(t, "woodpecker_rerank_step_total")
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				svc := newSearchSvc(&fakeSearchStore{hits: hits}, &fakeSearchEmbedder{}, tc.resolver, tc.reranker)
				for i := 0; i < 3; i++ {
					res, err := svc.Search(context.Background(), 10, "q", 1, 20)
					require.NoError(t, err, "rerank 异常仍回退 RRF，不改变业务响应")
					assert.False(t, res.Reranked)
					assert.Equal(t, int64(2), res.Total)
				}
			})
		}
		after := counterSnapshot(t, "woodpecker_rerank_step_total")
		// 4 个子场景各 3 次 = 12 次 failed，unconfigured 0 增量。
		assert.InDelta(t, 12, counterDelta(before, after, "outcome", metrics.RerankFailed), 0)
		assert.InDelta(t, 0, counterDelta(before, after, "outcome", metrics.RerankUnconfigured), 0)
		assert.InDelta(t, 0, counterDelta(before, after, "outcome", metrics.RerankApplied), 0)
	})

	// 4) 真实 OpenAIProvider + HTTP 桩：500 与超时使结果回退 RRF 且计 failed（AC-05）。
	t.Run("http_500_and_timeout_via_openai_provider", func(t *testing.T) {
		ts500 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		t.Cleanup(ts500.Close)
		tsSlow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(300 * time.Millisecond):
				_, _ = w.Write([]byte(`{"results":[]}`))
			case <-r.Context().Done():
			}
		}))
		t.Cleanup(tsSlow.Close)

		pFast := llm.NewOpenAIProvider()
		pSlow := llm.NewOpenAIProvider()
		pSlow.Timeout = 50 * time.Millisecond

		svc500 := service.NewSearchService(&fakeSearchStore{hits: hits},
			&fixedRerankCfgResolver{cfg: llm.ResolvedConfig{BaseURL: ts500.URL, Params: "{}"}}, &fakeSearchEmbedder{}, pFast)
		svcSlow := service.NewSearchService(&fakeSearchStore{hits: hits},
			&fixedRerankCfgResolver{cfg: llm.ResolvedConfig{BaseURL: tsSlow.URL, Params: "{}"}}, &fakeSearchEmbedder{}, pSlow)

		before := counterSnapshot(t, "woodpecker_rerank_step_total")
		for i := 0; i < 3; i++ {
			res, err := svc500.Search(context.Background(), 10, "q", 1, 20)
			require.NoError(t, err)
			assert.False(t, res.Reranked)
			res, err = svcSlow.Search(context.Background(), 10, "q", 1, 20)
			require.NoError(t, err)
			assert.False(t, res.Reranked)
		}
		after := counterSnapshot(t, "woodpecker_rerank_step_total")
		assert.InDelta(t, 6, counterDelta(before, after, "outcome", metrics.RerankFailed), 0)
		assert.InDelta(t, 0, counterDelta(before, after, "outcome", metrics.RerankUnconfigured), 0)
	})
}

type fixedRerankCfgResolver struct {
	cfg llm.ResolvedConfig
}

func (f *fixedRerankCfgResolver) GetDefault(_ context.Context, purpose int16) (llm.ResolvedConfig, error) {
	if purpose == model.ModelPurposeRerank {
		return f.cfg, nil
	}
	return llm.ResolvedConfig{ModelName: "emb"}, nil
}

func TestRetrievalRequestsFourResultsAndSources(t *testing.T) {
	hits := []repo.SearchHit{mkHit(1, "doc-a"), mkHit(2, "doc-b")}

	type env struct {
		store    *fakeSearchStore
		embed    *fakeSearchEmbedder
		resolver *fakeSearchResolver
		rerank   service.SearchReranker
	}
	makeEnv := func(result string) *service.SearchService {
		e := env{store: &fakeSearchStore{}, embed: &fakeSearchEmbedder{}, resolver: &fakeSearchResolver{}}
		switch result {
		case metrics.RetrievalNonzero:
			e.store.hits = hits
			e.rerank = &fakeSearchReranker{scores: []float64{0.8, 0.7}}
		case metrics.RetrievalZeroRawCandidates:
			e.store.hits = nil
			e.rerank = &fakeSearchReranker{scores: []float64{0.8}}
		case metrics.RetrievalZeroAfterRerankFilter:
			e.store.hits = hits
			e.resolver.rerankParams = `{"min_relevance":0.99}`
			e.rerank = &fakeSearchReranker{scores: []float64{0.1, 0.2}}
		case metrics.RetrievalError:
			e.store.err = errors.New("SQLSTATE 42601 syntax error")
			e.rerank = &fakeSearchReranker{}
		}
		return service.NewSearchService(e.store, e.resolver, e.embed, e.rerank)
	}

	// AC-05：四桶各 3 次，总增量 12，source 标签按入口显式区分。
	for _, sourceCase := range []struct {
		source string
		run    func(svc *service.SearchService) error
	}{
		{
			source: metrics.RetrievalSourceSearchPage,
			run: func(svc *service.SearchService) error {
				_, err := svc.Search(context.Background(), 10, "q", 1, 20)
				return err
			},
		},
		{
			source: metrics.RetrievalSourceChat,
			run: func(svc *service.SearchService) error {
				_, err := svc.SearchTopN(context.Background(), 10, "q", 5)
				return err
			},
		},
	} {
		t.Run(sourceCase.source, func(t *testing.T) {
			results := []string{metrics.RetrievalNonzero, metrics.RetrievalZeroRawCandidates, metrics.RetrievalZeroAfterRerankFilter, metrics.RetrievalError}
			before := counterSnapshot(t, "woodpecker_retrieval_requests_total")
			for _, result := range results {
				svc := makeEnv(result)
				for i := 0; i < 3; i++ {
					err := sourceCase.run(svc)
					if result == metrics.RetrievalError {
						require.Error(t, err)
					} else {
						require.NoError(t, err)
					}
				}
			}
			after := counterSnapshot(t, "woodpecker_retrieval_requests_total")
			var total float64
			for _, result := range results {
				d := counterDelta(before, after, "source", sourceCase.source, "result", result)
				total += d
				assert.InDelta(t, 3, d, 0, "source=%s result=%s 增量应为 3", sourceCase.source, result)
			}
			otherSource := metrics.RetrievalSourceChat
			if sourceCase.source == metrics.RetrievalSourceChat {
				otherSource = metrics.RetrievalSourceSearchPage
			}
			for _, result := range results {
				assert.InDelta(t, 0, counterDelta(before, after, "source", otherSource, "result", result), 0,
					"本入口执行不应污染另一 source 标签")
			}
			assert.InDelta(t, 12, sumLabelCounterDelta(before, after, "source", sourceCase.source), 0)
			assert.InDelta(t, 12, total, 0)
		})
	}

	// 向量化失败与 resolver 失败同样计入 result=error（保证四桶总和 = searchAll 调用次数）。
	t.Run("embed_error_counts_as_result_error", func(t *testing.T) {
		svc := service.NewSearchService(&fakeSearchStore{}, &fakeSearchResolver{}, &fakeSearchEmbedder{err: errors.New("embed 500")}, nil)
		before := counterSnapshot(t, "woodpecker_retrieval_requests_total")
		_, err := svc.Search(context.Background(), 10, "q", 1, 20)
		require.Error(t, err)
		after := counterSnapshot(t, "woodpecker_retrieval_requests_total")
		assert.InDelta(t, 1, counterDelta(before, after, "source", metrics.RetrievalSourceSearchPage, "result", metrics.RetrievalError), 0)
	})
}

// PR #21 合并回归：rerank 全部返回 -Inf（top_n 截断无有效候选）时回退 RRF，且 rerank_step_total 计 failed。
func TestRerankStepAllNegInfFallsBackFailed(t *testing.T) {
	hits := []repo.SearchHit{mkHit(1, "doc-a"), mkHit(2, "doc-b")}
	scores := []float64{math.Inf(-1), math.Inf(-1)}
	svc := newSearchSvc(&fakeSearchStore{hits: hits}, &fakeSearchEmbedder{}, &fakeSearchResolver{}, &fakeSearchReranker{scores: scores})

	before := counterSnapshot(t, "woodpecker_rerank_step_total")
	res, err := svc.Search(context.Background(), 10, "q", 1, 20)
	require.NoError(t, err)
	assert.False(t, res.Reranked)
	assert.Equal(t, int64(2), res.Total, "降级回 RRF 原候选")

	after := counterSnapshot(t, "woodpecker_rerank_step_total")
	assert.InDelta(t, 1, counterDelta(before, after, "outcome", metrics.RerankFailed), 0)
	assert.InDelta(t, 0, counterDelta(before, after, "outcome", metrics.RerankApplied), 0)
	assert.InDelta(t, 0, counterDelta(before, after, "outcome", metrics.RerankUnconfigured), 0)
}
