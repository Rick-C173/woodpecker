package service_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
	"woodpecker/internal/service"
)

type rerankParamsResolver struct {
	baseURL      string
	embedParams  string
	rerankParams string
}

func (r *rerankParamsResolver) GetDefault(_ context.Context, purpose int16) (llm.ResolvedConfig, error) {
	if purpose == model.ModelPurposeEmbedding {
		return llm.ResolvedConfig{BaseURL: r.baseURL, ModelName: "embed", Params: r.embedParams}, nil
	}
	return llm.ResolvedConfig{BaseURL: r.baseURL, ModelName: "rerank", Params: r.rerankParams}, nil
}

// TestSearchRerankTopNDropsUnreturnedCandidates 验证 params.top_n 截断时，服务端未返回的候选
// 不会被填成 0 分并排到真实的负分之前；rerank 分数标度允许为负（modelcfg 明确不限制 min_relevance 区间）。
func TestSearchRerankTopNDropsUnreturnedCandidates(t *testing.T) {
	hits := []repo.SearchHit{
		mkHit(11, "doc-a"),
		mkHit(12, "doc-b"),
		mkHit(13, "doc-c"),
		mkHit(14, "doc-d"),
	}

	for _, tc := range []struct {
		name   string
		params string
	}{
		{name: "top_n only", params: `{"top_n":2}`},
		{name: "top_n with negative min_relevance", params: `{"top_n":2,"min_relevance":-10}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/rerank", r.URL.Path)
				var body map[string]any
				if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
					return
				}
				assert.EqualValues(t, 2, body["top_n"], "params.top_n 应透传给 rerank 服务")
				w.Header().Set("Content-Type", "application/json")
				// 服务端只返回 Top-2：index=2 (-1.5) 优于 index=0 (-3.25)，index=1/3 未入选。
				_, _ = w.Write([]byte(`{"results":[{"index":2,"relevance_score":-1.5},{"index":0,"relevance_score":-3.25}]}`))
			}))
			t.Cleanup(ts.Close)

			provider := llm.NewOpenAIProvider()
			provider.HTTPClient = ts.Client()
			store := &fakeSearchStore{hits: hits}
			svc := service.NewSearchService(store, &rerankParamsResolver{baseURL: ts.URL, rerankParams: tc.params}, &fakeSearchEmbedder{}, provider)

			res, err := svc.Search(context.Background(), 1, "query", 1, 20)
			require.NoError(t, err)
			assert.True(t, res.Reranked, "rerank 成功返回应标记 Reranked=true")
			assert.Equal(t, int64(2), res.Total, "top_n=2 时不得把未返回的候选以 0 分混入结果")
			require.Len(t, res.Items, 2)
			assert.Equal(t, int64(13), res.Items[0].ChunkID, "index=2 的 rerank 分数 -1.5 最高，应排第一")
			assert.Equal(t, int64(11), res.Items[1].ChunkID, "index=0 的 rerank 分数 -3.25 次之，应排第二")
		})
	}
}

// TestSearchRerankMalformedIndexFallsBackToRRF 验证重复索引或越界索引属于异常响应，
// 不能静默覆盖/忽略后伪装成精排结果，应走既有 RRF 降级路径。
func TestSearchRerankMalformedIndexFallsBackToRRF(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{
			name: "duplicate index overwrites previous score",
			body: `{"results":[{"index":0,"relevance_score":0.1},{"index":2,"relevance_score":0.8},{"index":2,"relevance_score":0.99}]}`,
		},
		{
			name: "out of range index",
			body: `{"results":[{"index":0,"relevance_score":0.9},{"index":99,"relevance_score":0.8},{"index":1,"relevance_score":0.7}]}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(ts.Close)

			provider := llm.NewOpenAIProvider()
			provider.HTTPClient = ts.Client()
			hits := []repo.SearchHit{mkHit(11, "doc-a"), mkHit(12, "doc-b"), mkHit(13, "doc-c")}
			store := &fakeSearchStore{hits: hits}
			svc := service.NewSearchService(store, &rerankParamsResolver{baseURL: ts.URL, rerankParams: `{}`}, &fakeSearchEmbedder{}, provider)

			res, err := svc.Search(context.Background(), 1, "query", 1, 20)
			require.NoError(t, err)
			assert.False(t, res.Reranked, "rerank 响应索引非法时应降级为 RRF 并置 Reranked=false")
			require.Len(t, res.Items, 3)
			for i, h := range hits {
				assert.Equal(t, h.ChunkID, res.Items[i].ChunkID)
				assert.InDelta(t, h.Score, res.Items[i].Score, 1e-12)
			}
		})
	}
}
