package llm_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
)

func provider() *llm.OpenAIProvider { return llm.NewOpenAIProvider() }

// vecJSON 生成 n 维向量的 JSON 数组文本（首个元素为 seed，便于断言归位）。
func vecJSON(n int, seed float32) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = strconv.FormatFloat(float64(seed)+float64(i)/1000, 'f', -1, 32)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func cfgOf(baseURL string) llm.ResolvedConfig {
	return llm.ResolvedConfig{BaseURL: baseURL, APIKey: "sk-test", ModelName: "test-model", Params: `{"temperature":0.3}`}
}

// mockOpenAI 启动一个 OpenAI 兼容 mock 服务（SSE 流式 + embeddings）。
func mockOpenAI(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	return ts
}

func TestChatStream(t *testing.T) {
	ts := mockOpenAI(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/chat/completions", r.URL.Path)
		assert.Equal(t, "Bearer sk-test", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"你\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"好\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	})
	ch, err := provider().ChatStream(context.Background(), cfgOf(ts.URL), llm.ChatRequest{System: "s", Prompt: "p"})
	require.NoError(t, err)
	var sb strings.Builder
	for d := range ch {
		sb.WriteString(d.Content)
	}
	assert.Equal(t, "你好", sb.String())
}

// TestChatStreamUpstreamError 上游中断（连接被截断）时以 Err 增量告知消费方并关闭通道：
// 错误不能再拼进 Content（会被当成回答的一部分落库）。
func TestChatStreamUpstreamError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"部分\"}}]}\n\n")
		w.(http.Flusher).Flush()
		// 劫持连接后直接断开，模拟上游中断
		hj, ok := w.(http.Hijacker)
		if ok {
			conn, _, _ := hj.Hijack()
			_ = conn.Close()
		}
	}))
	t.Cleanup(ts.Close)
	ch, err := provider().ChatStream(context.Background(), cfgOf(ts.URL), llm.ChatRequest{})
	require.NoError(t, err)
	var contents []string
	var errs []error
	for d := range ch {
		if d.Err != nil {
			errs = append(errs, d.Err)
			continue
		}
		contents = append(contents, d.Content)
	}
	assert.Equal(t, []string{"部分"}, contents, "只保留真实内容，错误不进 Content")
	require.Len(t, errs, 1, "上游中断以 Err 增量告知")
	assert.Error(t, errs[0])
}

// TestChatStreamDialFail 连接不可达 → ErrUnavailable。
func TestChatStreamDialFail(t *testing.T) {
	_, err := provider().ChatStream(context.Background(), cfgOf("http://127.0.0.1:1"), llm.ChatRequest{})
	require.ErrorIs(t, err, llm.ErrUnavailable)
}

// TestEmbed 批量向量化按 index 归位。
func TestEmbed(t *testing.T) {
	const dims = 1024 // chunks.embedding 为 vector(1024)
	ts := mockOpenAI(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/embeddings", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":[{"index":1,"embedding":%s},{"index":0,"embedding":%s}],"model":"test-model"}`,
			vecJSON(dims, 3), vecJSON(dims, 1))
	})
	vecs, err := provider().Embed(context.Background(), cfgOf(ts.URL), []string{"a", "b"})
	require.NoError(t, err)
	require.Len(t, vecs, 2)
	require.Len(t, vecs[0], dims)
	assert.InDelta(t, float32(1), vecs[0][0], 1e-6)
	assert.InDelta(t, float32(3), vecs[1][0], 1e-6)

	// 数量不符 → ErrBadResponse
	ts2 := mockOpenAI(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":[{"index":0,"embedding":%s}]}`, vecJSON(dims, 1))
	})
	_, err = provider().Embed(context.Background(), cfgOf(ts2.URL), []string{"a", "b"})
	require.ErrorIs(t, err, llm.ErrBadResponse)

	// 空输入
	vecs, err = provider().Embed(context.Background(), cfgOf(ts.URL), nil)
	require.NoError(t, err)
	assert.Nil(t, vecs)
}

// TestEmbedSendsDimensions params.dimensions 透传到请求体 dimensions 字段。
func TestEmbedSendsDimensions(t *testing.T) {
	var body map[string]any
	ts := mockOpenAI(t, func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":[{"index":0,"embedding":%s}]}`, vecJSON(1536, 1))
	})
	cfg := cfgOf(ts.URL)
	cfg.Params = `{"dimensions":1536}`
	vecs, err := provider().Embed(context.Background(), cfg, []string{"a"})
	require.NoError(t, err)
	require.Len(t, vecs, 1)
	require.Len(t, vecs[0], 1536)
	assert.EqualValues(t, 1536, body["dimensions"], "请求体应带 dimensions=1536")

	// dims 别名 + 字符串数字同样生效
	body = nil
	cfg.Params = `{"dims":"1536"}`
	_, err = provider().Embed(context.Background(), cfg, []string{"a"})
	require.NoError(t, err)
	assert.EqualValues(t, 1536, body["dimensions"], "params.dims 作为别名透传")
}

// TestEmbedDimensionMismatch 返回维度与期望不符 → 明确错误（不是 DB 的 vector 报错）。
func TestEmbedDimensionMismatch(t *testing.T) {
	ts := mockOpenAI(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":[{"index":0,"embedding":%s}]}`, vecJSON(1536, 1))
	})
	// params 无 dimensions → 以实际返回维度为准，1536 维也允许。
	vecs, err := provider().Embed(context.Background(), cfgOf(ts.URL), []string{"a"})
	require.NoError(t, err)
	require.Len(t, vecs[0], 1536)

	// params 显式配 768 而实际 1536 → 期望值取配置值
	cfg := cfgOf(ts.URL)
	cfg.Params = `{"dimensions":768}`
	_, err = provider().Embed(context.Background(), cfg, []string{"a"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "期望 768 实际 1536")
}

// TestEmbedNoDimensionsInParams params 为空时接受实际返回维度，且请求体不含 dimensions。
func TestEmbedNoDimensionsInParams(t *testing.T) {
	var body map[string]any
	ts := mockOpenAI(t, func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":[{"index":0,"embedding":%s}]}`, vecJSON(1024, 1))
	})
	cfg := cfgOf(ts.URL)
	cfg.Params = ""
	vecs, err := provider().Embed(context.Background(), cfg, []string{"a"})
	require.NoError(t, err)
	require.Len(t, vecs[0], 1024)
	_, sent := body["dimensions"]
	assert.False(t, sent, "未配置维度时不发送 dimensions")
}

// TestRerank 分数按原始 index 归位。
func TestRerank(t *testing.T) {
	var auth string
	ts := mockOpenAI(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/rerank", r.URL.Path)
		auth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"results":[{"index":2,"relevance_score":0.9},{"index":0,"relevance_score":0.5}]}`)
	})
	scores, err := provider().Rerank(context.Background(), cfgOf(ts.URL), "q", []string{"a", "b", "c"})
	require.NoError(t, err)
	assert.Equal(t, "Bearer sk-test", auth)
	require.Len(t, scores, 3)
	assert.InDelta(t, 0.5, scores[0], 0.001)
	assert.True(t, math.IsInf(scores[1], -1), "index 1 未返回应以 -Inf 标记而非 0 分占位")
	assert.InDelta(t, 0.9, scores[2], 0.001)

	// 非 200 → ErrBadResponse
	ts2 := mockOpenAI(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, "boom")
	})
	_, err = provider().Rerank(context.Background(), cfgOf(ts2.URL), "q", []string{"a"})
	require.ErrorIs(t, err, llm.ErrBadResponse)

	// 连接失败 → ErrUnavailable
	_, err = provider().Rerank(context.Background(), cfgOf("http://127.0.0.1:1"), "q", []string{"a"})
	assert.ErrorIs(t, err, llm.ErrUnavailable)
}

// TestRerankTopNFromParams params.top_n 存在时透传，否则取候选文档数。
func TestRerankTopNFromParams(t *testing.T) {
	var body map[string]any
	ts := mockOpenAI(t, func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"results":[{"index":0,"relevance_score":0.9}]}`)
	})
	cfg := cfgOf(ts.URL)
	cfg.Params = `{"top_n":2}`
	_, err := provider().Rerank(context.Background(), cfg, "q", []string{"a", "b", "c"})
	require.NoError(t, err)
	assert.EqualValues(t, 2, body["top_n"], "params.top_n 透传")

	body = nil
	cfg.Params = `{"temperature":0.3}`
	_, err = provider().Rerank(context.Background(), cfg, "q", []string{"a", "b", "c"})
	require.NoError(t, err)
	assert.EqualValues(t, 3, body["top_n"], "未配置时取候选数")
}

// TestTesterImplementations 三项连通性测试。
func TestTesterImplementations(t *testing.T) {
	ts := mockOpenAI(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/chat/completions":
			fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"}}]}`)
		case "/embeddings":
			fmt.Fprintf(w, `{"data":[{"index":0,"embedding":%s}]}`, vecJSON(1024, 1))
		case "/rerank":
			fmt.Fprint(w, `{"results":[{"index":0,"relevance_score":0.5}]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	p := provider()
	cfg := cfgOf(ts.URL)
	assert.NoError(t, p.TestChat(context.Background(), cfg))
	assert.NoError(t, p.TestEmbedding(context.Background(), cfg))
	assert.NoError(t, p.TestRerank(context.Background(), cfg))

	bad := cfgOf("http://127.0.0.1:1")
	assert.ErrorIs(t, p.TestChat(context.Background(), bad), llm.ErrUnavailable)
}

// TestChatStreamCtxCancel ctx 取消后通道应关闭。
func TestChatStreamCtxCancel(t *testing.T) {
	release := make(chan struct{})
	ts := mockOpenAI(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"x\"}}]}\n\n")
		w.(http.Flusher).Flush()
		<-release
	})
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	ch, err := provider().ChatStream(ctx, cfgOf(ts.URL), llm.ChatRequest{})
	require.NoError(t, err)
	var n int
	for range ch {
		n++
	}
	assert.GreaterOrEqual(t, n, 1)
	close(release)
}

// TestAPIErrorClassification 上游返回 OpenAI 错误结构 → ErrBadResponse（classifyErr 的 APIError 分支）。
func TestAPIErrorClassification(t *testing.T) {
	ts := mockOpenAI(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":{"message":"invalid model","type":"invalid_request_error","code":"bad"}}`)
	})
	_, err := provider().Embed(context.Background(), cfgOf(ts.URL), []string{"a"})
	require.ErrorIs(t, err, llm.ErrBadResponse)

	// 同样结构作用于对话流
	_, err = provider().ChatStream(context.Background(), cfgOf(ts.URL), llm.ChatRequest{})
	require.ErrorIs(t, err, llm.ErrBadResponse)
}

// TestEmbedNegativeIndex 向量化返回越界 index → ErrBadResponse（防护分支）。
func TestEmbedNegativeIndex(t *testing.T) {
	ts := mockOpenAI(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"index":-1,"embedding":[1]}]}`)
	})
	_, err := provider().Embed(context.Background(), cfgOf(ts.URL), []string{"a"})
	require.ErrorIs(t, err, llm.ErrBadResponse)
}

// TestEmbedDuplicateIndex 数量相符但 index 重复（如两条 index=0）：必须报 ErrBadResponse，
// 不能带着 nil 向量槽位返回 nil 错误（否则到入库/检索阶段才失败）。
func TestEmbedDuplicateIndex(t *testing.T) {
	ts := mockOpenAI(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":[{"index":0,"embedding":%s},{"index":0,"embedding":%s}],"model":"test-model"}`,
			vecJSON(4, 1), vecJSON(4, 2))
	})
	vecs, err := provider().Embed(context.Background(), cfgOf(ts.URL), []string{"a", "b"})
	require.ErrorIs(t, err, llm.ErrBadResponse)
	assert.Nil(t, vecs)
}
