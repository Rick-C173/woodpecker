package service_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
	"woodpecker/internal/metrics"
	"woodpecker/internal/repo"
	"woodpecker/internal/service"
)

func assertQueryRewriteCallDelta(t *testing.T, before, after map[string]float64, want map[string]float64) {
	t.Helper()
	var total float64
	for _, oc := range []string{"success", "timeout", "error", "cancelled"} {
		d := counterDelta(before, after, "stage", metrics.StageQueryRewrite, "outcome", oc)
		total += d
		assert.InDelta(t, want[oc], d, 0, "query_rewrite outcome=%s 增量", oc)
	}
	assert.InDelta(t, want["__total"], total, 0, "query_rewrite 四 outcome 总增量")
}

func TestStageCallsQueryRewriteCacheAndSwitch(t *testing.T) {
	const q = "数据库连接池的默认参数应该如何配置" // 中文长问句，触发改写
	chatCalls := 0
	chat := func(_ context.Context, _ llm.ResolvedConfig, _ llm.ChatRequest) (<-chan llm.ChatDelta, error) {
		chatCalls++
		ch := make(chan llm.ChatDelta, 1)
		ch <- llm.ChatDelta{Content: "数据库连接池 默认参数 配置"}
		close(ch)
		return ch, nil
	}
	resolver := &fakeRewriteResolver{}
	svc := service.NewQueryRewriteService(resolver, chat, service.QueryRewriteOptions{
		Enabled: true, Timeout: time.Second, MinRunes: 10, CacheTTL: time.Hour,
	})

	// 缓存未命中 → 实际发起一次模型调用，success +1。
	before := counterSnapshot(t, "woodpecker_stage_calls_total")
	out, err := svc.Rewrite(context.Background(), q)
	require.NoError(t, err)
	require.NotEqual(t, q, out)
	assertQueryRewriteCallDelta(t, before, counterSnapshot(t, "woodpecker_stage_calls_total"),
		map[string]float64{"success": 1, "__total": 1})

	// 缓存命中 → 未发起模型调用，增量全 0。
	before = counterSnapshot(t, "woodpecker_stage_calls_total")
	out2, err := svc.Rewrite(context.Background(), q)
	require.NoError(t, err)
	assert.Equal(t, out, out2)
	assertQueryRewriteCallDelta(t, before, counterSnapshot(t, "woodpecker_stage_calls_total"),
		map[string]float64{"__total": 0})
	assert.Equal(t, 1, chatCalls)

	// 开关关闭 → 0。
	disabled := service.NewQueryRewriteService(resolver, chat, service.QueryRewriteOptions{
		Enabled: false, Timeout: time.Second, MinRunes: 10, CacheTTL: time.Hour,
	})
	before = counterSnapshot(t, "woodpecker_stage_calls_total")
	_, err = disabled.Rewrite(context.Background(), "另一个足够长的中文问题应该如何配置呢")
	require.NoError(t, err)
	assertQueryRewriteCallDelta(t, before, counterSnapshot(t, "woodpecker_stage_calls_total"),
		map[string]float64{"__total": 0})

	// 长度不足 MinRunes → 0。
	shortQ := "太短了吗"
	before = counterSnapshot(t, "woodpecker_stage_calls_total")
	_, err = svc.Rewrite(context.Background(), shortQ)
	require.NoError(t, err)
	assertQueryRewriteCallDelta(t, before, counterSnapshot(t, "woodpecker_stage_calls_total"),
		map[string]float64{"__total": 0})

	// 模型未配置（resolver 失败）→ 未发起模型调用，stage_calls_total 增量 0。
	unconfigured := service.NewQueryRewriteService(
		&fakeRewriteResolver{err: errors.New("no default model")}, chat,
		service.QueryRewriteOptions{Enabled: true, Timeout: time.Second, MinRunes: 10})
	before = counterSnapshot(t, "woodpecker_stage_calls_total")
	_, err = unconfigured.Rewrite(context.Background(), q+"的不同写法")
	require.Error(t, err)
	assertQueryRewriteCallDelta(t, before, counterSnapshot(t, "woodpecker_stage_calls_total"),
		map[string]float64{"__total": 0})
}

func TestStageCallsQueryRewriteTimeoutDedup(t *testing.T) {
	blockUntilCtxDone := func(ctx context.Context, _ llm.ResolvedConfig, _ llm.ChatRequest) (<-chan llm.ChatDelta, error) {
		ch := make(chan llm.ChatDelta)
		go func() {
			defer close(ch)
			<-ctx.Done()
		}()
		return ch, nil
	}

	t.Run("single_rewrite_timeout_exactly_once", func(t *testing.T) {
		svc := service.NewQueryRewriteService(&fakeRewriteResolver{}, blockUntilCtxDone,
			service.QueryRewriteOptions{Enabled: true, Timeout: 50 * time.Millisecond, MinRunes: 10})

		beforeCalls := counterSnapshot(t, "woodpecker_stage_calls_total")
		beforeFail := counterSnapshot(t, "woodpecker_stage_failures_total")

		out, err := svc.Rewrite(context.Background(), "数据库连接池的默认参数应该如何配置")
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, "数据库连接池的默认参数应该如何配置", out, "超时回退原查询")

		assertQueryRewriteCallDelta(t, beforeCalls, counterSnapshot(t, "woodpecker_stage_calls_total"),
			map[string]float64{"timeout": 1, "__total": 1})
		assert.InDelta(t, 1, counterDelta(beforeFail, counterSnapshot(t, "woodpecker_stage_failures_total"),
			"stage", metrics.StageQueryRewrite, "reason", "timeout"), 0,
			"单句超时 stage_failures_total 只增加 1")
	})

	t.Run("context_rewrite_timeout_exactly_once_regression", func(t *testing.T) {
		svc := service.NewQueryRewriteService(&fakeRewriteResolver{}, blockUntilCtxDone,
			service.QueryRewriteOptions{Enabled: true, Timeout: 50 * time.Millisecond, MinRunes: 10})
		history := []service.ChatTurn{{Question: "数据库检索有哪些方案", Answer: "方案一关键词，方案二向量"}}

		beforeCalls := counterSnapshot(t, "woodpecker_stage_calls_total")
		beforeFail := counterSnapshot(t, "woodpecker_stage_failures_total")

		out, err := svc.RewriteWithContext(context.Background(), "那第二种呢", history)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, "那第二种呢", out)

		assertQueryRewriteCallDelta(t, beforeCalls, counterSnapshot(t, "woodpecker_stage_calls_total"),
			map[string]float64{"timeout": 1, "__total": 1})
		// AC-03 核心回归：旧代码 drain 与 RewriteWithContext 各记一次 timeout，这里必须为 1。
		assert.InDelta(t, 1, counterDelta(beforeFail, counterSnapshot(t, "woodpecker_stage_failures_total"),
			"stage", metrics.StageQueryRewrite, "reason", "timeout"), 0,
			"多轮超时 stage_failures_total 必须恰好增加 1（回归 query_rewrite.go 双计缺陷）")
	})

	t.Run("real_openai_provider_not_double_counted_as_llm_chat", func(t *testing.T) {
		// 真实 OpenAIProvider + QueryRewriteService 接线：query_rewrite 计 1，llm_chat 不重复计。
		var hits atomic.Int32
		ts := mockHTTPServerForRewrite(t, &hits)
		provider := llm.NewOpenAIProvider()
		chat := llm.ChatStream(provider.ChatStream)
		resolver := &fakeRewriteResolverWithCfg{cfg: llm.ResolvedConfig{BaseURL: ts, APIKey: "k", ModelName: "m"}}
		svc := service.NewQueryRewriteService(resolver, chat, service.QueryRewriteOptions{
			Enabled: true, Timeout: 50 * time.Millisecond, MinRunes: 10,
		})

		beforeCalls := counterSnapshot(t, "woodpecker_stage_calls_total")
		_, err := svc.Rewrite(context.Background(), "数据库连接池的默认参数应该如何配置")
		require.ErrorIs(t, err, context.DeadlineExceeded)

		afterCalls := counterSnapshot(t, "woodpecker_stage_calls_total")
		assertQueryRewriteCallDelta(t, beforeCalls, afterCalls,
			map[string]float64{"timeout": 1, "__total": 1})
		assert.InDelta(t, 0, sumLabelCounterDelta(beforeCalls, afterCalls, "stage", metrics.StageLLMChat), 0,
			"改写调用不应重复计入 llm_chat 的 stage_calls_total")
	})
}

type fakeRewriteResolverWithCfg struct {
	cfg llm.ResolvedConfig
	err error
}

func (f *fakeRewriteResolverWithCfg) GetDefault(context.Context, int16) (llm.ResolvedConfig, error) {
	return f.cfg, f.err
}

func mockHTTPServerForRewrite(t *testing.T, hits *atomic.Int32) string {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-r.Context().Done()
	}))
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestStageCallsSearchHybrid(t *testing.T) {
	newSvc := func(store service.SearchStore) *service.SearchService {
		return service.NewSearchService(store, &fakeSearchResolver{}, &fakeSearchEmbedder{}, nil)
	}
	assertSearch := func(before map[string]float64, wantOC string) {
		after := counterSnapshot(t, "woodpecker_stage_calls_total")
		assert.InDelta(t, 1, counterDelta(before, after, "stage", metrics.StageSearchHybrid, "outcome", wantOC), 0)
		assert.InDelta(t, 1, sumLabelCounterDelta(before, after, "stage", metrics.StageSearchHybrid), 0,
			"search_hybrid 每次 SQL 调用四 outcome 总增量恰为 1")
	}

	// 非空候选 → SQL 成功。
	before := counterSnapshot(t, "woodpecker_stage_calls_total")
	_, err := newSvc(&fakeSearchStore{hits: []repo.SearchHit{mkHit(1, "a")}}).Search(context.Background(), 10, "q", 1, 20)
	require.NoError(t, err)
	assertSearch(before, "success")

	// 0 行候选 → SQL 仍记 success（是否命中由 retrieval_requests_total 表达）。
	before = counterSnapshot(t, "woodpecker_stage_calls_total")
	res, err := newSvc(&fakeSearchStore{hits: nil}).Search(context.Background(), 10, "q", 1, 20)
	require.NoError(t, err)
	require.NotNil(t, res)
	assertSearch(before, "success")

	// SQL 报错 → error +1。
	before = counterSnapshot(t, "woodpecker_stage_calls_total")
	_, err = newSvc(&fakeSearchStore{err: errors.New("pg: connection reset")}).Search(context.Background(), 10, "q", 1, 20)
	require.Error(t, err)
	assertSearch(before, "error")
}
