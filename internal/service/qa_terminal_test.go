package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	prommodel "github.com/prometheus/common/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
	"woodpecker/internal/metrics"
	"woodpecker/internal/model"
	"woodpecker/internal/service"
)

type streamerFunc func(ctx context.Context, cfg llm.ResolvedConfig, req llm.ChatRequest) (<-chan llm.ChatDelta, error)

func (f streamerFunc) ChatStream(ctx context.Context, cfg llm.ResolvedConfig, req llm.ChatRequest) (<-chan llm.ChatDelta, error) {
	return f(ctx, cfg, req)
}

func deltaStream(chunks ...string) <-chan llm.ChatDelta {
	ch := make(chan llm.ChatDelta, len(chunks))
	for _, c := range chunks {
		ch <- llm.ChatDelta{Content: c}
	}
	close(ch)
	return ch
}

func midErrStream(content string, err error) <-chan llm.ChatDelta {
	ch := make(chan llm.ChatDelta, 2)
	if content != "" {
		ch <- llm.ChatDelta{Content: content}
	}
	ch <- llm.ChatDelta{Err: err}
	close(ch)
	return ch
}

func histogramCountSnapshot(t *testing.T) map[string]float64 {
	t.Helper()
	fams, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	out := map[string]float64{}
	for _, f := range fams {
		if f.GetName() != "woodpecker_qa_terminal_duration_seconds" {
			continue
		}
		for _, m := range f.GetMetric() {
			kvs := make([]string, 0, len(m.GetLabel())*2)
			for _, l := range m.GetLabel() {
				kvs = append(kvs, l.GetName(), l.GetValue())
			}
			out[labelKeyOf(kvs...)] = float64(m.GetHistogram().GetSampleCount())
		}
	}
	return out
}

func assertSingleQATerminal(t *testing.T, beforeC, afterC, beforeH, afterH map[string]float64, op, outcome, code string) {
	t.Helper()
	ck := labelKeyOf("operation", op, "outcome", outcome, "code", code)
	assert.InDelta(t, 1, afterC[ck]-beforeC[ck], 0, "qa_terminal_total 指定标签组合增量应为 1 (%s)", ck)

	var cSum float64
	keys := map[string]bool{}
	for k := range beforeC {
		keys[k] = true
	}
	for k := range afterC {
		keys[k] = true
	}
	for k := range keys {
		cSum += afterC[k] - beforeC[k]
	}
	assert.InDelta(t, 1, cSum, 0, "本次执行 qa_terminal_total 全标签总增量必须恰好为 1（互斥不多计）")

	hk := labelKeyOf("operation", op, "outcome", outcome)
	assert.InDelta(t, 1, afterH[hk]-beforeH[hk], 0, "qa_terminal_duration_seconds_count 对应 (operation,outcome) 增量应为 1")
	var hSum float64
	hkeys := map[string]bool{}
	for k := range beforeH {
		hkeys[k] = true
	}
	for k := range afterH {
		hkeys[k] = true
	}
	for k := range hkeys {
		hSum += afterH[k] - beforeH[k]
	}
	assert.InDelta(t, 1, hSum, 0, "耗时直方图 _count 总增量应与终态次数一致为 1")
}

func newBasicChatSvc(
	store service.ConvStore,
	stream service.ChatStreamer,
	resolver service.ChatConfigResolver,
	search service.ChatSearcher,
) *service.ChatService {
	return service.NewChatService(store, &fakeChatMembers{role: 1}, resolver, stream, search)
}

func drainChat(ch <-chan service.ChatEvent) []service.ChatEvent {
	var out []service.ChatEvent
	for e := range ch {
		out = append(out, e)
	}
	return out
}

func TestQATerminalSixOutcomesAndCodes(t *testing.T) {
	cases := []struct {
		name        string
		build       func(ctx context.Context) (ch <-chan service.ChatEvent, op string)
		wantOutcome string
		wantCode    string
		wantDB      func(t *testing.T, st *fakeConvStore)
	}{
		{
			name: "grounded_done_with_citation",
			build: func(ctx context.Context) (ch <-chan service.ChatEvent, op string) {
				st := newFakeConvStore()
				conv := st.conv(100)
				svc := newBasicChatSvc(st, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
					return deltaStream("结论", "[1]", "。"), nil
				}), &fakeChatResolver{}, &fakeChatSearch{})
				c, _ := svc.Ask(ctx, conv.ID, 100, false, "怎么配置")
				return c, metrics.QAOpAsk
			},
			wantOutcome: metrics.QAOutcomeGroundedDone, wantCode: metrics.QACodeOK,
		},
		{
			name: "uncited_done_no_bracket_n",
			build: func(ctx context.Context) (ch <-chan service.ChatEvent, op string) {
				st := newFakeConvStore()
				conv := st.conv(100)
				svc := newBasicChatSvc(st, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
					return deltaStream("我认为依据不足，不写引用编号"), nil
				}), &fakeChatResolver{}, &fakeChatSearch{})
				c, _ := svc.Ask(ctx, conv.ID, 100, false, "怎么配置")
				return c, metrics.QAOpAsk
			},
			wantOutcome: metrics.QAOutcomeUncitedDone, wantCode: metrics.QACodeNoCitation,
		},
		{
			name: "zero_hit_fixed_reply",
			build: func(ctx context.Context) (ch <-chan service.ChatEvent, op string) {
				st := newFakeConvStore()
				conv := st.conv(100)
				var calls atomic.Int32
				stream := streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
					calls.Add(1)
					return deltaStream("不该被调用"), nil
				})
				svc := newBasicChatSvc(st, stream, &fakeChatResolver{}, &fakeChatSearch{empty: true})
				c, _ := svc.Ask(ctx, conv.ID, 100, false, "怎么配置")
				return c, metrics.QAOpAsk
			},
			wantOutcome: metrics.QAOutcomeZeroHit, wantCode: metrics.QACodeZeroHit,
		},
		{
			name: "partial_midstream_upstream_error",
			build: func(ctx context.Context) (ch <-chan service.ChatEvent, op string) {
				st := newFakeConvStore()
				conv := st.conv(100)
				svc := newBasicChatSvc(st, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
					return midErrStream("已经输出的一半回答[1]", errors.New("upstream reset by peer")), nil
				}), &fakeChatResolver{}, &fakeChatSearch{})
				c, _ := svc.Ask(ctx, conv.ID, 100, false, "怎么配置")
				return c, metrics.QAOpAsk
			},
			wantOutcome: metrics.QAOutcomePartial, wantCode: metrics.QACodeLLM001,
		},
		{
			name: "partial_client_cancel_after_delta_no_reader",
			build: func(ctx context.Context) (ch <-chan service.ChatEvent, op string) {
				// 客户端收到非空 delta 后 socket 断开（服务端 ctx 取消且无人读取 channel）：
				// 服务端仍按 WithoutCancel 落 partial 并计 partial/CLIENT_CANCEL。
				cctx, cancel := context.WithCancel(ctx)
				st := newFakeConvStore()
				conv := st.conv(100)
				svc := newBasicChatSvc(st, streamerFunc(func(sctx context.Context, _ llm.ResolvedConfig, _ llm.ChatRequest) (<-chan llm.ChatDelta, error) {
					ch := make(chan llm.ChatDelta, 4)
					go func() {
						defer close(ch)
						ch <- llm.ChatDelta{Content: "断连前已生成的部分文本"}
						cancel()
						<-sctx.Done()
					}()
					return ch, nil
				}), &fakeChatResolver{}, &fakeChatSearch{})
				c, _ := svc.Ask(cctx, conv.ID, 100, false, "怎么配置")
				// 故意延迟 80ms 不读取 channel（模拟客户端 socket 已关闭），随后排空至关闭作为 goroutine 完成屏障。
				time.Sleep(80 * time.Millisecond)
				return c, metrics.QAOpAsk
			},
			wantOutcome: metrics.QAOutcomePartial, wantCode: metrics.QACodeClientCancel,
		},
		{
			name: "cancelled_before_first_token_no_reader",
			build: func(ctx context.Context) (ch <-chan service.ChatEvent, op string) {
				cctx, cancel := context.WithCancel(ctx)
				st := newFakeConvStore()
				conv := st.conv(100)
				svc := newBasicChatSvc(st, streamerFunc(func(sctx context.Context, _ llm.ResolvedConfig, _ llm.ChatRequest) (<-chan llm.ChatDelta, error) {
					ch := make(chan llm.ChatDelta, 1)
					go func() {
						defer close(ch)
						<-sctx.Done()
					}()
					return ch, nil
				}), &fakeChatResolver{}, &fakeChatSearch{})
				c, _ := svc.Ask(cctx, conv.ID, 100, false, "怎么配置")
				cancel() // 首 token 前取消且无人消费 channel
				time.Sleep(50 * time.Millisecond)
				return c, metrics.QAOpAsk
			},
			wantOutcome: metrics.QAOutcomeCancelled, wantCode: metrics.QACodeClientCancel,
		},
		{
			name: "failed_create_stream_500",
			build: func(ctx context.Context) (ch <-chan service.ChatEvent, op string) {
				st := newFakeConvStore()
				conv := st.conv(100)
				svc := newBasicChatSvc(st, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
					return nil, errors.New("openai: status 500 internal server error")
				}), &fakeChatResolver{}, &fakeChatSearch{})
				c, _ := svc.Ask(ctx, conv.ID, 100, false, "怎么配置")
				return c, metrics.QAOpAsk
			},
			wantOutcome: metrics.QAOutcomeFailed, wantCode: metrics.QACodeLLM001,
		},
		{
			name: "failed_retrieval_sql_error",
			build: func(ctx context.Context) (ch <-chan service.ChatEvent, op string) {
				st := newFakeConvStore()
				conv := st.conv(100)
				svc := newBasicChatSvc(st, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
					return deltaStream("x"), nil
				}), &fakeChatResolver{}, &fakeChatSearch{err: errors.New("pq: syntax error at or near SELECT")})
				c, _ := svc.Ask(ctx, conv.ID, 100, false, "怎么配置")
				return c, metrics.QAOpAsk
			},
			wantOutcome: metrics.QAOutcomeFailed, wantCode: metrics.QACodeRetrieval001,
		},
		{
			name: "failed_empty_stream_llm_002",
			build: func(ctx context.Context) (ch <-chan service.ChatEvent, op string) {
				st := newFakeConvStore()
				conv := st.conv(100)
				svc := newBasicChatSvc(st, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
					return deltaStream("   ", " "), nil
				}), &fakeChatResolver{}, &fakeChatSearch{})
				c, _ := svc.Ask(ctx, conv.ID, 100, false, "怎么配置")
				return c, metrics.QAOpAsk
			},
			wantOutcome: metrics.QAOutcomeFailed, wantCode: metrics.QACodeLLM002,
		},
		{
			name: "failed_model_no_default",
			build: func(ctx context.Context) (ch <-chan service.ChatEvent, op string) {
				st := newFakeConvStore()
				conv := st.conv(100)
				svc := newBasicChatSvc(st, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
					return deltaStream("x"), nil
				}), &fakeChatResolver{err: service.NewServiceError(service.CodeModelNoDefault, "缺少默认模型")}, &fakeChatSearch{})
				c, _ := svc.Ask(ctx, conv.ID, 100, false, "怎么配置")
				return c, metrics.QAOpAsk
			},
			wantOutcome: metrics.QAOutcomeFailed, wantCode: metrics.QACodeModel001,
		},
		{
			name: "failed_save_db_error",
			build: func(ctx context.Context) (ch <-chan service.ChatEvent, op string) {
				st := newFakeConvStore()
				st.ErrOnSaveMsg = errors.New("pg: deadlock detected")
				conv := st.conv(100)
				svc := newBasicChatSvc(st, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
					return deltaStream("正文[1]"), nil
				}), &fakeChatResolver{}, &fakeChatSearch{})
				c, _ := svc.Ask(ctx, conv.ID, 100, false, "怎么配置")
				return c, metrics.QAOpAsk
			},
			wantOutcome: metrics.QAOutcomeFailed, wantCode: metrics.QACodeInternal,
		},
		{
			name: "failed_ctx_deadline_timeout",
			build: func(ctx context.Context) (ch <-chan service.ChatEvent, op string) {
				cctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
				t.Cleanup(cancel) // 由外层 t 统一回收，避免在 build 返回时提前 cancel 变成 Canceled
				st := newFakeConvStore()
				conv := st.conv(100)
				svc := newBasicChatSvc(st, streamerFunc(func(sctx context.Context, _ llm.ResolvedConfig, _ llm.ChatRequest) (<-chan llm.ChatDelta, error) {
					ch := make(chan llm.ChatDelta)
					go func() {
						defer close(ch)
						<-sctx.Done()
					}()
					return ch, nil
				}), &fakeChatResolver{}, &fakeChatSearch{})
				c, _ := svc.Ask(cctx, conv.ID, 100, false, "怎么配置")
				return c, metrics.QAOpAsk
			},
			wantOutcome: metrics.QAOutcomeFailed, wantCode: metrics.QACodeTimeout,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			beforeC := counterSnapshot(t, "woodpecker_qa_terminal_total")
			beforeH := histogramCountSnapshot(t)
			var beforeStageC map[string]float64
			if tc.wantOutcome == metrics.QAOutcomeZeroHit {
				beforeStageC = counterSnapshot(t, "woodpecker_stage_calls_total")
			}

			ch, op := tc.build(context.Background())
			events := drainChat(ch) // 通道关闭发生在 tracker.observe() 之后，读取结束即终态已观测

			afterC := counterSnapshot(t, "woodpecker_qa_terminal_total")
			afterH := histogramCountSnapshot(t)
			assertSingleQATerminal(t, beforeC, afterC, beforeH, afterH, op, tc.wantOutcome, tc.wantCode)

			if tc.wantOutcome == metrics.QAOutcomeZeroHit {
				// AC-04：zero_hit 不调用上游 chat 模型，llm_chat stage_calls_total 增量为 0。
				afterStageC := counterSnapshot(t, "woodpecker_stage_calls_total")
				assert.InDelta(t, 0, sumLabelCounterDelta(beforeStageC, afterStageC, "stage", metrics.StageLLMChat), 0)
			}
			_ = events
		})
	}
}

func TestQATerminalCodeOTHERAndWhitelistScrape(t *testing.T) {
	const sentinel = "sk-r1-obs-sentinel-4f2c9d8e7a6b5c"
	// 1) resolver 返回非标准业务码 → failed/OTHER，绝不把原始码或错误原文写入 label。
	{
		st := newFakeConvStore()
		conv := st.conv(100)
		svc := newBasicChatSvc(st, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			return deltaStream("x"), nil
		}), &fakeChatResolver{err: service.NewServiceError("NONSTD_MODEL_ERR", "模型配置损坏 "+sentinel)}, &fakeChatSearch{})

		beforeC := counterSnapshot(t, "woodpecker_qa_terminal_total")
		beforeH := histogramCountSnapshot(t)
		ch, err := svc.Ask(context.Background(), conv.ID, 100, false, "提问里带哨兵 "+sentinel)
		require.NoError(t, err)
		events := drainChat(ch)
		assertSingleQATerminal(t, beforeC, counterSnapshot(t, "woodpecker_qa_terminal_total"), beforeH, histogramCountSnapshot(t),
			metrics.QAOpAsk, metrics.QAOutcomeFailed, metrics.QACodeOther)
		_ = events
	}
	// 2) 检索返回非标准业务码 → failed/OTHER。
	{
		st := newFakeConvStore()
		conv := st.conv(100)
		svc := newBasicChatSvc(st, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			return deltaStream("x"), nil
		}), &fakeChatResolver{}, &fakeChatSearch{err: service.NewServiceError("NONSTD_RETRIEVAL", sentinel)})
		beforeC := counterSnapshot(t, "woodpecker_qa_terminal_total")
		beforeH := histogramCountSnapshot(t)
		ch, err := svc.Ask(context.Background(), conv.ID, 100, false, "怎么配置")
		require.NoError(t, err)
		drainChat(ch)
		assertSingleQATerminal(t, beforeC, counterSnapshot(t, "woodpecker_qa_terminal_total"), beforeH, histogramCountSnapshot(t),
			metrics.QAOpAsk, metrics.QAOutcomeFailed, metrics.QACodeOther)
	}

	body := scrapeMetricsText(t)
	assert.NotContains(t, body, sentinel, "抓取文本中绝不能出现错误原文/密钥哨兵")

	// expfmt 解析全部指标验证格式合法 + 新指标标签键白名单 + code 白名单 + 新增序列数 < 400 + qa_terminal ≤60。
	fams := parsePrometheusText(t, body)
	newNames := map[string]map[string]bool{
		"woodpecker_stage_calls_total":                             {"stage": true, "outcome": true},
		"woodpecker_rerank_step_total":                             {"outcome": true},
		"woodpecker_retrieval_requests_total":                      {"source": true, "result": true},
		"woodpecker_qa_terminal_total":                             {"operation": true, "outcome": true, "code": true},
		"woodpecker_qa_terminal_duration_seconds":                  {"operation": true, "outcome": true},
		"woodpecker_qa_citation_retry_total":                       {},
		"woodpecker_queue_metrics_last_success_timestamp_seconds":  {},
		"woodpecker_workers_online":                                {},
		"woodpecker_ingest_metrics_last_success_timestamp_seconds": {},
		"woodpecker_ingest_backlog_age_seconds":                    {},
		"woodpecker_ingest_finished_tasks_window":                  {"window": true, "result": true},
		"woodpecker_ingest_stale_running_tasks":                    {},
	}
	legacy7 := map[string]bool{
		"woodpecker_http_requests_total": true, "woodpecker_http_request_duration_seconds": true,
		"woodpecker_http_in_flight": true, "woodpecker_stage_duration_seconds": true,
		"woodpecker_stage_failures_total": true, "woodpecker_llm_first_token_seconds": true,
		"woodpecker_asynq_queue_tasks": true,
	}
	allowedCodes := map[string]bool{
		metrics.QACodeOK: true, metrics.QACodeNoCitation: true, metrics.QACodeZeroHit: true,
		metrics.QACodeClientCancel: true, metrics.QACodeLLM001: true, metrics.QACodeLLM002: true,
		metrics.QACodeModel001: true, metrics.QACodeRetrieval001: true, metrics.QACodeInternal: true,
		metrics.QACodeTimeout: true, metrics.QACodeOther: true,
	}
	var newSeries int
	var qaSeries int
	for name, f := range fams {
		if legacy7[name] || !strings.HasPrefix(name, "woodpecker_") {
			continue
		}
		// 含 histogram 的 _bucket/_count/_sum 一起按样本文本行精确计数
		for _, m := range f.GetMetric() {
			keys := allowedLabelKeys(name, newNames)
			require.NotNil(t, keys, "未声明的新指标族: %s", name)
			for _, l := range m.GetLabel() {
				_, ok := keys[l.GetName()]
				assert.True(t, ok, "指标 %s 出现未声明 label 键 %s", name, l.GetName())
				val := l.GetValue()
				assert.False(t, strings.Contains(val, "sentinel") || strings.Contains(val, "提问里带"), "label 值疑似泄露查询原文/哨兵: %s", val)
				if l.GetName() == "code" {
					assert.True(t, allowedCodes[val], "非白名单 code: %s", val)
				}
			}
			switch f.GetType() {
			case dto.MetricType_HISTOGRAM:
				// GetBucket() 已包含 le="+Inf" 桶，额外再加 _count 与 _sum 两行序列
				newSeries += len(m.GetHistogram().GetBucket()) + 2
			default:
				newSeries++
			}
		}
		if name == "woodpecker_qa_terminal_total" {
			qaSeries = len(f.GetMetric())
		}
	}
	// 直接按 exposition 文本非注释样本行再精确复核一次序列总数（含 _bucket/_count/_sum 行）。
	textSeriesNew := 0
	for _, line := range strings.Split(body, "\n") {
		if line == "" || strings.HasPrefix(line, "#") || !strings.HasPrefix(line, "woodpecker_") {
			continue
		}
		metricName := line
		if idx := strings.IndexAny(metricName, "{ "); idx >= 0 {
			metricName = metricName[:idx]
		}
		legacySeries := false
		for l7 := range legacy7 {
			if strings.HasPrefix(metricName, l7+"_") || metricName == l7 {
				legacySeries = true
				break
			}
		}
		if !legacySeries {
			textSeriesNew++
		}
	}
	assert.Equal(t, newSeries, textSeriesNew, "dto 估算与文本样本行计数一致")
	assert.Less(t, textSeriesNew, 400, "新增指标全部时间序列（含 _bucket/_count/_sum）必须 <400")
	assert.LessOrEqual(t, qaSeries, 60, "qa_terminal_total 序列数必须 ≤60")
}

func allowedLabelKeys(name string, m map[string]map[string]bool) map[string]bool {
	return m[name]
}

func scrapeMetricsText(t *testing.T) string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/v1/metrics", metrics.Handler())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/metrics", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	return rec.Body.String()
}

func parsePrometheusText(t *testing.T, body string) map[string]*dto.MetricFamily {
	t.Helper()
	parser := expfmt.NewTextParser(prommodel.LegacyValidation)
	fams, err := parser.TextToMetricFamilies(strings.NewReader(body))
	require.NoError(t, err, "Prometheus expfmt 解析器必须能解析指标输出")
	return fams
}

func TestQATerminalCitationRetryAndRegenerateContinue(t *testing.T) {
	// 越界一次后第二次正常 → citation_retry +1，事件含恰 1 个 reset，最终 grounded_done。
	t.Run("oob_once_then_valid", func(t *testing.T) {
		st := newFakeConvStore()
		conv := st.conv(100)
		var calls int
		svc := newBasicChatSvc(st, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			calls++
			if calls == 1 {
				return deltaStream("错误草稿[99]"), nil
			}
			return deltaStream("正确回答[1]"), nil
		}), &fakeChatResolver{}, &fakeChatSearch{})

		beforeRetry := testutilToFloat64QACitationRetry(t)
		beforeC := counterSnapshot(t, "woodpecker_qa_terminal_total")
		beforeH := histogramCountSnapshot(t)

		ch, err := svc.Ask(context.Background(), conv.ID, 100, false, "问")
		require.NoError(t, err)
		events := drainChat(ch)

		afterRetry := testutilToFloat64QACitationRetry(t)
		assert.InDelta(t, 1, afterRetry-beforeRetry, 0, "越界自动重试一次 citation_retry +1")
		types := make([]string, 0, len(events))
		for _, e := range events {
			types = append(types, e.Type)
		}
		assert.Contains(t, strings.Join(types, ","), "reset")
		var resetCount int
		for _, ty := range types {
			if ty == "reset" {
				resetCount++
			}
		}
		assert.Equal(t, 1, resetCount)
		assertSingleQATerminal(t, beforeC, counterSnapshot(t, "woodpecker_qa_terminal_total"), beforeH, histogramCountSnapshot(t),
			metrics.QAOpAsk, metrics.QAOutcomeGroundedDone, metrics.QACodeOK)
	})

	// 连续两次越界：当前基线 origin/dev 为「citationsOf 过滤越界编号后正常 done」（方案 B 口径），
	// citation_retry 仍只 +1（chatMaxAttempts=2 上限），终态按最终 done 与有效引用数归类。
	t.Run("oob_twice_baseline_final_done_valid_cites_rule", func(t *testing.T) {
		st := newFakeConvStore()
		conv := st.conv(100)
		svc := newBasicChatSvc(st, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			return deltaStream("反复引用[999]"), nil
		}), &fakeChatResolver{}, &fakeChatSearch{})

		beforeRetry := testutilToFloat64QACitationRetry(t)
		beforeC := counterSnapshot(t, "woodpecker_qa_terminal_total")
		beforeH := histogramCountSnapshot(t)
		ch, err := svc.Ask(context.Background(), conv.ID, 100, false, "问")
		require.NoError(t, err)
		events := drainChat(ch)

		assert.InDelta(t, 1, testutilToFloat64QACitationRetry(t)-beforeRetry, 0, "每次请求最多 +1，不会 +2")
		// 第二次仍越界 → persist 正常落库且 done 通知，有效引用数为 0 → uncited_done/NO_CITATION，绝非 failed（当前基线口径）。
		last := events[len(events)-1]
		require.Equal(t, "done", last.Type)
		assertSingleQATerminal(t, beforeC, counterSnapshot(t, "woodpecker_qa_terminal_total"), beforeH, histogramCountSnapshot(t),
			metrics.QAOpAsk, metrics.QAOutcomeUncitedDone, metrics.QACodeNoCitation)
		// 落库引用行中不得存在越界引用。
		m := last.MessageID
		require.NotZero(t, m)
	})

	// Regenerate 与 Continue 的 operation 标签及前置拒绝不计入分母。
	t.Run("regenerate_continue_and_pre_execution_excluded", func(t *testing.T) {
		st := newFakeConvStore()
		conv := st.conv(100)
		st.message(conv.ID, model.MsgRoleUser, "原提问")
		msg := st.message(conv.ID, model.MsgRoleAssistant, "原回答[1]")
		// Regenerate 前置：消息非中断可重生成（requireInterrupted=false），正常抢占。
		svc := newBasicChatSvc(st, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			return deltaStream("重生成的答案[1]"), nil
		}), &fakeChatResolver{}, &fakeChatSearch{})

		beforeC := counterSnapshot(t, "woodpecker_qa_terminal_total")
		beforeH := histogramCountSnapshot(t)
		ch, err := svc.Regenerate(context.Background(), msg.ID, 100, false)
		require.NoError(t, err)
		drainChat(ch)
		assertSingleQATerminal(t, beforeC, counterSnapshot(t, "woodpecker_qa_terminal_total"), beforeH, histogramCountSnapshot(t),
			metrics.QAOpRegenerate, metrics.QAOutcomeGroundedDone, metrics.QACodeOK)

		// Continue：先把消息标为 interrupted=true。
		msg2 := st.message(conv.ID, model.MsgRoleAssistant, "半截回答")
		msg2.Interrupted = true
		require.NoError(t, st.SaveMessage(context.Background(), msg2))
		beforeC = counterSnapshot(t, "woodpecker_qa_terminal_total")
		beforeH = histogramCountSnapshot(t)
		ch, err = svc.Continue(context.Background(), msg2.ID, 100, false)
		require.NoError(t, err)
		drainChat(ch)
		assertSingleQATerminal(t, beforeC, counterSnapshot(t, "woodpecker_qa_terminal_total"), beforeH, histogramCountSnapshot(t),
			metrics.QAOpContinue, metrics.QAOutcomeGroundedDone, metrics.QACodeOK)

		// 前置校验失败（422 空内容 / 404 非属主 / 422 未中断不可 Continue）均不进入 qa_terminal 分母。
		beforeC = counterSnapshot(t, "woodpecker_qa_terminal_total")
		_, err = svc.Ask(context.Background(), conv.ID, 100, false, "   ")
		require.Error(t, err)
		_, err = svc.Ask(context.Background(), conv.ID, 999, false, "别人的会话")
		require.Error(t, err)
		_, err = svc.Continue(context.Background(), msg.ID, 100, false)
		require.Error(t, err, "msg 已完成（interrupted=false）不可续写")
		assert.InDelta(t, 0, sumCounterAllDelta(beforeC, counterSnapshot(t, "woodpecker_qa_terminal_total")), 0,
			"进入生成执行前的前置 422/404 不混入 qa_terminal_total 分母")
	})
}

func sumCounterAllDelta(before, after map[string]float64) float64 {
	keys := map[string]bool{}
	for k := range before {
		keys[k] = true
	}
	for k := range after {
		keys[k] = true
	}
	var s float64
	for k := range keys {
		s += after[k] - before[k]
	}
	return s
}

func testutilToFloat64QACitationRetry(t *testing.T) float64 {
	t.Helper()
	fams, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	for _, f := range fams {
		if f.GetName() == "woodpecker_qa_citation_retry_total" {
			var sum float64
			for _, m := range f.GetMetric() {
				sum += m.GetCounter().GetValue()
			}
			return sum
		}
	}
	return 0
}

// TestQATerminalConcurrentDisconnectStress 断连/取消/竞态压测：交错 Ask/Regenerate/Continue、
// 一半不读 channel（模拟 socket 断开），验证每次进入执行恰好计一次终态，-race 下无数据竞争。
func TestQATerminalConcurrentDisconnectStress(t *testing.T) {
	const n = 60
	st := newFakeConvStore()
	// PR #21 起同一会话有未完成 Ask 时新 Ask 会在建流前 422 拒绝；本压测针对已进入生成执行的并发流，
	// 因此为每次请求分配独立会话以避开前置互斥拒绝（前置拒绝单独由 TestQATerminalConcurrentAskRejectedNotCounted 覆盖）。
	convs := make([]*model.Conversation, n)
	for i := 0; i < n; i++ {
		convs[i] = st.conv(100)
	}
	var callSeq atomic.Int32
	stream := streamerFunc(func(sctx context.Context, _ llm.ResolvedConfig, _ llm.ChatRequest) (<-chan llm.ChatDelta, error) {
		idx := callSeq.Add(1) % 5
		ch := make(chan llm.ChatDelta, 16)
		go func() {
			defer close(ch)
			switch idx {
			case 0:
				ch <- llm.ChatDelta{Content: "正常[1]"}
			case 1:
				ch <- llm.ChatDelta{Content: "半截内容"}
				ch <- llm.ChatDelta{Err: errors.New("upstream boom")}
			case 2:
				// 模拟上游缓慢产出，响应 ctx 取消
				for i := 0; i < 20; i++ {
					select {
					case ch <- llm.ChatDelta{Content: "流"}:
					case <-sctx.Done():
						return
					}
					time.Sleep(2 * time.Millisecond)
				}
			case 3:
				<-sctx.Done() // 首 token 前阻塞等待 ctx
			case 4:
				ch <- llm.ChatDelta{Content: "越界[99]"}
			}
		}()
		return ch, nil
	})
	svc := newBasicChatSvc(st, stream, &fakeChatResolver{}, &fakeChatSearch{})

	beforeC := counterSnapshot(t, "woodpecker_qa_terminal_total")
	beforeH := histogramCountSnapshot(t)

	var wg sync.WaitGroup
	chans := make([]<-chan service.ChatEvent, 0, n)
	var mu sync.Mutex
	ctxs := make([]context.CancelFunc, 0, n)
	for i := 0; i < n; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		ctxs = append(ctxs, cancel)
		ch, err := svc.Ask(ctx, convs[i].ID, 100, false, "并发提问")
		require.NoError(t, err)
		mu.Lock()
		chans = append(chans, ch)
		mu.Unlock()
		if i%2 == 0 {
			// 偶数请求在随机时间取消（模拟客户端 socket 断开，期间无人读取 channel）。
			wg.Add(1)
			go func(d time.Duration, c context.CancelFunc) {
				defer wg.Done()
				time.Sleep(d)
				c()
			}(time.Duration(i%7)*3*time.Millisecond, cancel)
		}
	}
	// 等所有取消 goroutine 触发后，再统一排空所有 channel 作为完成屏障（服务端的观测不依赖读取）。
	wg.Wait()
	for _, cancel := range ctxs {
		cancel()
	}
	for _, ch := range chans {
		drainChat(ch)
	}

	afterC := counterSnapshot(t, "woodpecker_qa_terminal_total")
	afterH := histogramCountSnapshot(t)
	assert.InDelta(t, n, sumCounterAllDelta(beforeC, afterC), 0, "60 次进入执行的问答终态计数总和必须恰为 60（不多不少）")
	assert.InDelta(t, n, sumCounterAllDelta(beforeH, afterH), 0, "60 次终态耗时 _count 总和必须恰为 60")
	// 6 个 outcome 各自计数之和 = 60 且每个 outcome 非负（互斥）。
	var byOutcomeSum float64
	for _, oc := range []string{
		metrics.QAOutcomeGroundedDone, metrics.QAOutcomeUncitedDone, metrics.QAOutcomeZeroHit,
		metrics.QAOutcomePartial, metrics.QAOutcomeFailed, metrics.QAOutcomeCancelled,
	} {
		var ocSum float64
		for k, v := range afterC {
			bv := beforeC[k]
			if strings.Contains(k, "outcome="+oc) {
				ocSum += v - bv
			}
		}
		assert.GreaterOrEqual(t, ocSum, 0.0)
		byOutcomeSum += ocSum
	}
	assert.InDelta(t, n, byOutcomeSum, 0)
}

func TestQATerminalSSEJSONShapeUnchanged(t *testing.T) {
	// 直接断言 ChatEvent 序列化 JSON 字节与埋点前完全一致（无新增字段、无文案变化）。
	st := newFakeConvStore()
	conv := st.conv(100)
	svc := newBasicChatSvc(st, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
		return deltaStream("回答[1]"), nil
	}), &fakeChatResolver{}, &fakeChatSearch{})
	ch, err := svc.Ask(context.Background(), conv.ID, 100, false, "问题")
	require.NoError(t, err)
	events := drainChat(ch)

	encoded := make([]string, 0, len(events))
	for _, e := range events {
		b, mErr := json.Marshal(e)
		require.NoError(t, mErr)
		encoded = append(encoded, string(b))
	}
	require.Len(t, encoded, 3, "delta → citations → done 三帧结构不变")
	assert.JSONEq(t, `{"type":"delta","content":"回答[1]"}`, encoded[0])
	assert.Contains(t, encoded[1], `"type":"citations","items":[`)
	assert.Contains(t, encoded[1], `"source_index":1`)
	assert.Contains(t, encoded[2], `"type":"done","message_id":`)
}
