package llm_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
)

// stageCallSnapshot 只读抓取 stage_calls_total 当前值（不通过 WithLabelValues 预建序列，避免改变导出标签集）。
func stageCallSnapshot(t *testing.T) map[string]float64 {
	t.Helper()
	fams, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	out := map[string]float64{}
	for _, f := range fams {
		if f.GetName() != "woodpecker_stage_calls_total" {
			continue
		}
		for _, m := range f.GetMetric() {
			var st, oc string
			for _, l := range m.GetLabel() {
				switch l.GetName() {
				case "stage":
					st = l.GetValue()
				case "outcome":
					oc = l.GetValue()
				}
			}
			out[st+"/"+oc] = m.GetCounter().GetValue()
		}
	}
	return out
}

// assertStageCallDelta 断言指定 stage 四个 outcome 增量与期望一致，且四桶总增量恰为 1。
func assertStageCallDelta(t *testing.T, before, after map[string]float64, stage string, want map[string]float64) {
	t.Helper()
	var total float64
	for _, oc := range []string{"success", "timeout", "error", "cancelled"} {
		d := after[stage+"/"+oc] - before[stage+"/"+oc]
		total += d
		assert.InDelta(t, want[oc], d, 0, "stage=%s outcome=%s 增量不符", stage, oc)
	}
	assert.InDelta(t, 1, total, 0, "stage=%s 四个 outcome 总增量", stage)
}

func sseChunk(content string) string {
	b, _ := json.Marshal(content)
	return fmt.Sprintf("data: {\"id\":\"x\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{\"content\":%s}}]}\n\n", string(b))
}

func TestStageCallsLLMChatOutcomes(t *testing.T) {
	p := llm.NewOpenAIProvider()

	t.Run("normal_stream_success", func(t *testing.T) {
		ts := mockOpenAI(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(sseChunk("你好") + sseChunk("世界") + "data: [DONE]\n\n"))
		})
		before := stageCallSnapshot(t)
		ch, err := p.ChatStream(context.Background(), cfgOf(ts.URL), llm.ChatRequest{Prompt: "q"})
		require.NoError(t, err)
		var sb strings.Builder
		for d := range ch {
			require.NoError(t, d.Err)
			sb.WriteString(d.Content)
		}
		assert.Equal(t, "你好世界", sb.String())
		after := stageCallSnapshot(t)
		assertStageCallDelta(t, before, after, "llm_chat", map[string]float64{"success": 1})
	})

	t.Run("create_stream_500_error", func(t *testing.T) {
		ts := mockOpenAI(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":{"message":"boom"}}`))
		})
		before := stageCallSnapshot(t)
		ch, err := p.ChatStream(context.Background(), cfgOf(ts.URL), llm.ChatRequest{Prompt: "q"})
		require.Error(t, err)
		assert.Nil(t, ch)
		after := stageCallSnapshot(t)
		assertStageCallDelta(t, before, after, "llm_chat", map[string]float64{"error": 1})
	})

	t.Run("midstream_error_after_delta", func(t *testing.T) {
		ts := mockOpenAI(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(sseChunk("部分") + "data: {not-json}\n\n"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		})
		before := stageCallSnapshot(t)
		ch, err := p.ChatStream(context.Background(), cfgOf(ts.URL), llm.ChatRequest{Prompt: "q"})
		require.NoError(t, err)
		var gotContent bool
		var gotErr bool
		for d := range ch {
			if d.Content != "" {
				gotContent = true
			}
			if d.Err != nil {
				gotErr = true
			}
		}
		assert.True(t, gotContent && gotErr, "应先产出非空增量再收到错误增量")
		after := stageCallSnapshot(t)
		assertStageCallDelta(t, before, after, "llm_chat", map[string]float64{"error": 1})
	})

	t.Run("first_token_before_ctx_deadline_timeout", func(t *testing.T) {
		ts := mockOpenAI(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			select {
			case <-time.After(500 * time.Millisecond):
				_, _ = w.Write([]byte(sseChunk("迟到") + "data: [DONE]\n\n"))
			case <-r.Context().Done():
			}
		})
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
		defer cancel()
		before := stageCallSnapshot(t)
		ch, err := p.ChatStream(ctx, cfgOf(ts.URL), llm.ChatRequest{Prompt: "q"})
		require.NoError(t, err, "已发出响应头，建流成功，首 token 前超时发生在流读取阶段")
		for range ch {
		}
		after := stageCallSnapshot(t)
		assertStageCallDelta(t, before, after, "llm_chat", map[string]float64{"timeout": 1})
	})

	t.Run("manual_cancel_midstream_cancelled", func(t *testing.T) {
		ts := mockOpenAI(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(sseChunk("第一段")))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			<-r.Context().Done()
		})
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		ch, err := p.ChatStream(ctx, cfgOf(ts.URL), llm.ChatRequest{Prompt: "q"})
		require.NoError(t, err)
		// 从真实连接上读到首个增量后再手动取消，确保处于上游流中途。
		first := <-ch
		require.Equal(t, "第一段", first.Content)
		before := stageCallSnapshot(t)
		cancel()
		for range ch {
		}
		after := stageCallSnapshot(t)
		assertStageCallDelta(t, before, after, "llm_chat", map[string]float64{"cancelled": 1})
	})
}

func TestStageCallsEmbedAndRerankOutcomes(t *testing.T) {
	newServer := func(t *testing.T, embedFn, rerankFn http.HandlerFunc) string {
		t.Helper()
		return mockOpenAI(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case strings.HasSuffix(r.URL.Path, "/embeddings"):
				embedFn(w, r)
			case strings.HasSuffix(r.URL.Path, "/rerank"):
				rerankFn(w, r)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}).URL
	}

	t.Run("embed_success", func(t *testing.T) {
		base := newServer(t,
			func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"object":"list","data":[{"object":"embedding","index":0,"embedding":[0.1,0.2]},{"object":"embedding","index":1,"embedding":[0.3,0.4]}]}`))
			},
			func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
		p := llm.NewOpenAIProvider()
		before := stageCallSnapshot(t)
		vecs, err := p.Embed(context.Background(), cfgOf(base), []string{"a", "b"})
		require.NoError(t, err)
		require.Len(t, vecs, 2)
		assertStageCallDelta(t, before, stageCallSnapshot(t), "llm_embed", map[string]float64{"success": 1})
	})

	t.Run("embed_http_500", func(t *testing.T) {
		base := newServer(t,
			func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
			func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
		p := llm.NewOpenAIProvider()
		before := stageCallSnapshot(t)
		_, err := p.Embed(context.Background(), cfgOf(base), []string{"a"})
		require.Error(t, err)
		assertStageCallDelta(t, before, stageCallSnapshot(t), "llm_embed", map[string]float64{"error": 1})
	})

	t.Run("embed_count_mismatch", func(t *testing.T) {
		base := newServer(t,
			func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"object":"list","data":[{"object":"embedding","index":0,"embedding":[0.1,0.2]}]}`))
			},
			func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
		p := llm.NewOpenAIProvider()
		before := stageCallSnapshot(t)
		_, err := p.Embed(context.Background(), cfgOf(base), []string{"a", "b"})
		require.Error(t, err)
		assertStageCallDelta(t, before, stageCallSnapshot(t), "llm_embed", map[string]float64{"error": 1})
	})

	t.Run("embed_dim_mismatch", func(t *testing.T) {
		base := newServer(t,
			func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"object":"list","data":[{"object":"embedding","index":0,"embedding":[0.1,0.2,0.3]}]}`))
			},
			func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
		p := llm.NewOpenAIProvider()
		cfg := cfgOf(base)
		cfg.Params = `{"dimensions": 4}`
		before := stageCallSnapshot(t)
		_, err := p.Embed(context.Background(), cfg, []string{"a"})
		require.Error(t, err)
		assertStageCallDelta(t, before, stageCallSnapshot(t), "llm_embed", map[string]float64{"error": 1})
	})

	t.Run("embed_http_client_timeout", func(t *testing.T) {
		base := newServer(t,
			func(w http.ResponseWriter, r *http.Request) {
				select {
				case <-time.After(300 * time.Millisecond):
					_, _ = w.Write([]byte(`{"object":"list","data":[]}`))
				case <-r.Context().Done():
				}
			},
			func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
		p := llm.NewOpenAIProvider()
		p.Timeout = 50 * time.Millisecond // HTTP 客户端整体超时，而非父 ctx 超时
		before := stageCallSnapshot(t)
		_, err := p.Embed(context.Background(), cfgOf(base), []string{"a"})
		require.Error(t, err)
		assertStageCallDelta(t, before, stageCallSnapshot(t), "llm_embed", map[string]float64{"timeout": 1})
	})

	t.Run("rerank_success_and_topn", func(t *testing.T) {
		cases := []struct {
			name      string
			handler   http.HandlerFunc
			params    string
			timeout   time.Duration
			want      map[string]float64
			wantScore []float64
			wantErr   bool
		}{
			{
				name: "rerank_success", params: "",
				handler: func(w http.ResponseWriter, _ *http.Request) {
					_, _ = w.Write([]byte(`{"results":[{"index":0,"relevance_score":0.9},{"index":1,"relevance_score":0.1}]}`))
				},
				want:      map[string]float64{"success": 1},
				wantScore: []float64{0.9, 0.1},
			},
			{
				name: "rerank_topn_legit", params: `{"top_n":1}`,
				handler: func(w http.ResponseWriter, _ *http.Request) {
					_, _ = w.Write([]byte(`{"results":[{"index":1,"relevance_score":0.95}]}`))
				},
				want: map[string]float64{"success": 1},
			},
			{
				name: "rerank_count_mismatch", params: "",
				handler: func(w http.ResponseWriter, _ *http.Request) {
					_, _ = w.Write([]byte(`{"results":[{"index":0,"relevance_score":0.9}]}`))
				},
				want: map[string]float64{"error": 1},
			},
			{
				name: "rerank_http_500", params: "",
				handler: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
				want:    map[string]float64{"error": 1},
				wantErr: true,
			},
			{
				name: "rerank_http_timeout", params: "", timeout: 50 * time.Millisecond,
				handler: func(w http.ResponseWriter, r *http.Request) {
					select {
					case <-time.After(300 * time.Millisecond):
						_, _ = w.Write([]byte(`{"results":[{"index":0,"relevance_score":0.9}]}`))
					case <-r.Context().Done():
					}
				},
				want:    map[string]float64{"timeout": 1},
				wantErr: true,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				base := newServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }, tc.handler)
				p := llm.NewOpenAIProvider()
				if tc.timeout > 0 {
					p.Timeout = tc.timeout
				}
				cfg := cfgOf(base)
				cfg.Params = tc.params
				before := stageCallSnapshot(t)
				scores, err := p.Rerank(context.Background(), cfg, "q", []string{"d0", "d1"})
				if tc.wantErr {
					require.Error(t, err)
				} else {
					require.NoError(t, err)
				}
				if tc.wantScore != nil {
					assert.Equal(t, tc.wantScore, scores)
				}
				assertStageCallDelta(t, before, stageCallSnapshot(t), "llm_rerank", tc.want)
			})
		}
	})
}
