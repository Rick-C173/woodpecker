package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	prommodel "github.com/prometheus/common/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAC06AllNewMetricsCardinalityAndLegacy7Compatibility(t *testing.T) {
	isolateMetricsTest(t)

	// 先通过 HTTP 中间件制造既有 HTTP 指标样本，保证其指标族在抓取中出现。
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Middleware())
	r.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ping", nil))
	// MetricVec 在无子序列时不导出指标族（见 metrics_test.go 注释），按真实服务运行状态补齐样本。
	ObserveStage("search_hybrid", 10*time.Millisecond)
	StageFailure("search_hybrid", "error")
	ObserveFirstToken(20 * time.Millisecond)

	// 把新增指标的全部合法标签组合填满（最坏情况基数饱和），并混入带哨兵/长中文特殊字符的非法标签输入。
	sentinel := "sk-r1-obs-sentinel-9c8b7a6d5e4f-数据库检索报错原文+特殊字符{}/\\\"\n"
	StageCall(sentinel, sentinel)
	for _, st := range []string{StageLLMChat, StageLLMEmbed, StageLLMRerank, StageSearchHybrid, StageQueryRewrite} {
		for _, oc := range []string{StageOutcomeSuccess, StageOutcomeTimeout, StageOutcomeError, StageOutcomeCancelled} {
			StageCall(st, oc)
		}
	}
	for _, oc := range []string{RerankApplied, RerankUnconfigured, RerankFailed, sentinel} {
		RerankStep(oc)
	}
	for _, src := range []string{RetrievalSourceSearchPage, RetrievalSourceChat, sentinel} {
		for _, res := range []string{RetrievalNonzero, RetrievalZeroRawCandidates, RetrievalZeroAfterRerankFilter, RetrievalError, sentinel} {
			RetrievalRequest(src, res)
		}
	}

	ops := []string{QAOpAsk, QAOpRegenerate, QAOpContinue}
	outcomes := []string{QAOutcomeGroundedDone, QAOutcomeUncitedDone, QAOutcomeZeroHit, QAOutcomePartial, QAOutcomeFailed, QAOutcomeCancelled}
	codes := []string{QACodeOK, QACodeNoCitation, QACodeZeroHit, QACodeClientCancel, QACodeLLM001, QACodeLLM002, QACodeModel001, QACodeRetrieval001, QACodeInternal, QACodeTimeout, QACodeOther, sentinel}
	for _, op := range ops {
		for _, oc := range outcomes {
			for _, code := range codes {
				ObserveTerminal(op, oc, code, 123*time.Millisecond)
			}
		}
	}
	ObserveCitationRetry()

	for _, state := range []string{"pending", "active", "scheduled", "retry", "archived"} {
		SetQueueTasks("default", state, 3)
	}
	ts := time.Unix(1750000999, 0)
	SetQueueMetricsLastSuccess(ts)
	SetWorkersOnline(2)
	SetIngestMetricsLastSuccess(ts)
	SetIngestBacklogAge(1200)
	SetIngestFinishedWindow("success", 5)
	SetIngestFinishedWindow("failed", 4)
	SetIngestStaleRunning(1)

	// 抓取 /api/v1/metrics 文本并用 expfmt 解析。
	mr := gin.New()
	mr.GET("/api/v1/metrics", Handler())
	rec := httptest.NewRecorder()
	mr.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/metrics", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.NotContains(t, body, "sk-r1-obs-sentinel", "抓取文本零哨兵泄露")

	parser := expfmt.NewTextParser(prommodel.LegacyValidation)
	fams, err := parser.TextToMetricFamilies(strings.NewReader(body))
	require.NoError(t, err, "Prometheus expfmt 解析必须合法")

	// AC-02：既有 7 个指标族名称与 label 键集合与合入前完全一致。
	legacy7Labels := map[string][]string{
		"woodpecker_http_requests_total":           {"method", "route", "status"},
		"woodpecker_http_request_duration_seconds": {"method", "route"},
		"woodpecker_http_in_flight":                {},
		"woodpecker_stage_duration_seconds":        {"stage"},
		"woodpecker_stage_failures_total":          {"stage", "reason"},
		"woodpecker_llm_first_token_seconds":       {},
		"woodpecker_asynq_queue_tasks":             {"queue", "state"},
	}
	for name, wantKeys := range legacy7Labels {
		f, ok := fams[name]
		require.True(t, ok, "既有指标族 %s 必须存在", name)
		require.NotEmpty(t, f.GetMetric())
		for _, m := range f.GetMetric() {
			gotKeys := make([]string, 0, len(m.GetLabel()))
			for _, l := range m.GetLabel() {
				gotKeys = append(gotKeys, l.GetName())
			}
			assert.ElementsMatch(t, wantKeys, gotKeys, "既有指标族 %s 的 label 键集合不得变化", name)
		}
	}

	// AC-06：新增 12 个指标族的 label 键白名单与序列总数 <400（含最坏饱和组合）。
	newLabelKeys := map[string][]string{
		"woodpecker_stage_calls_total":                             {"outcome", "stage"},
		"woodpecker_rerank_step_total":                             {"outcome"},
		"woodpecker_retrieval_requests_total":                      {"result", "source"},
		"woodpecker_qa_terminal_total":                             {"code", "operation", "outcome"},
		"woodpecker_qa_terminal_duration_seconds":                  {"operation", "outcome"},
		"woodpecker_qa_citation_retry_total":                       {},
		"woodpecker_queue_metrics_last_success_timestamp_seconds":  {},
		"woodpecker_workers_online":                                {},
		"woodpecker_ingest_metrics_last_success_timestamp_seconds": {},
		"woodpecker_ingest_backlog_age_seconds":                    {},
		"woodpecker_ingest_finished_tasks_window":                  {"result", "window"},
		"woodpecker_ingest_stale_running_tasks":                    {},
	}
	for name, keys := range newLabelKeys {
		f, ok := fams[name]
		require.True(t, ok, "新增指标族 %s 必须存在且被导出", name)
		require.NotEmpty(t, f.GetMetric(), "指标族 %s 应有样本", name)
		for _, m := range f.GetMetric() {
			gotKeys := make([]string, 0, len(m.GetLabel()))
			for _, l := range m.GetLabel() {
				gotKeys = append(gotKeys, l.GetName())
			}
			assert.ElementsMatch(t, keys, gotKeys, "新增指标 %s label 键超出声明", name)
		}
	}

	// 按 Prometheus 实际样本序列计数（每条 _bucket/_count/_sum/普通样本各 1 条时间序列）。
	totalNewSeries := 0
	for _, line := range strings.Split(body, "\n") {
		if line == "" || strings.HasPrefix(line, "#") || !strings.HasPrefix(line, "woodpecker_") {
			continue
		}
		metricName := line
		if idx := strings.IndexAny(metricName, "{ "); idx >= 0 {
			metricName = metricName[:idx]
		}
		baseName := metricName
		for _, suffix := range []string{"_bucket", "_count", "_sum"} {
			if strings.HasSuffix(metricName, suffix) {
				cand := strings.TrimSuffix(metricName, suffix)
				if _, isNewHist := newLabelKeys[cand]; isNewHist {
					baseName = cand
				}
			}
		}
		if _, isNew := newLabelKeys[baseName]; isNew {
			totalNewSeries++
		}
	}
	// 理论最坏上界：stage 20 + rerank 3 + retrieval 8 + qa_terminal ≤54 + qa_duration 18×15=270 + 其余 gauge/counter 9 = 364 < 400。
	assert.Less(t, totalNewSeries, 400, "最坏标签饱和下新增指标总时间序列数也必须 <400")
	assert.Equal(t, 357, totalNewSeries, "全部合法组合饱和时恰为 357 条新增序列（与 preinit 预建数一致）")

	qaTotalFam := fams["woodpecker_qa_terminal_total"]
	assert.LessOrEqual(t, len(qaTotalFam.GetMetric()), 60, "qa_terminal_total 全部序列 ≤60")
	assert.Equal(t, dto.MetricType_COUNTER, qaTotalFam.GetType())

	// 核对几条 gauge 的实际值未被非法输入篡改。
	for _, m := range fams["woodpecker_ingest_finished_tasks_window"].GetMetric() {
		for _, l := range m.GetLabel() {
			if l.GetName() == "window" {
				assert.Equal(t, "15m", l.GetValue())
			}
		}
	}
}
