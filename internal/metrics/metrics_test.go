package metrics

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// isolateMetricsTest 在用例前后重置包级 Prometheus 指标子序列与数值，实现跨用例与 -count 多轮隔离。
// Reset() 只清空 MetricVec 的子序列，不解除 DefaultRegisterer 注册关系；生产指标定义与语义不变。
// llmFirstToken 用例仅断言指标族存在性（族数恒为 1），无跨轮绝对值依赖。
func isolateMetricsTest(t *testing.T) {
	t.Helper()
	reset := func() {
		httpRequestsTotal.Reset()
		httpRequestDuration.Reset()
		httpInFlight.Set(0)
		stageDuration.Reset()
		stageFailuresTotal.Reset()
		stageCallsTotal.Reset()
		rerankStepTotal.Reset()
		retrievalRequestsTotal.Reset()
		qaTerminalTotal.Reset()
		qaTerminalDuration.Reset()
		asynqQueueTasks.Reset()
		queueMetricsLastSuccess.Set(0)
		workersOnline.Set(0)
		ingestMetricsLastSuccess.Set(0)
		ingestBacklogAge.Set(0)
		ingestStaleRunning.Set(0)
		ingestFinishedWindow.Reset()
		ingestFinishedWindow.WithLabelValues("15m", "success").Set(0)
		ingestFinishedWindow.WithLabelValues("15m", "failed").Set(0)
	}
	reset()
	t.Cleanup(reset)
}

func testRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Middleware())
	r.GET("/api/v1/ping", func(c *gin.Context) { c.String(http.StatusOK, "pong") })
	return r
}

// TestMiddlewareCountsRequests 命中路由按模板计数；未匹配路径计为 unmatched；
// 在途请求数在请求结束后归零。
func TestMiddlewareCountsRequests(t *testing.T) {
	isolateMetricsTest(t)
	r := testRouter()

	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil))
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil))
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/spa/index.html", nil))

	assert.InDelta(t, 2.0, testutil.ToFloat64(httpRequestsTotal.WithLabelValues("GET", "/api/v1/ping", "200")), 0, "命中路由按模板计数")
	assert.InDelta(t, 1.0, testutil.ToFloat64(httpRequestsTotal.WithLabelValues("GET", "unmatched", "404")), 0, "未匹配路径计 unmatched")
	assert.Equal(t, 2, testutil.CollectAndCount(httpRequestDuration), "耗时直方图样本数（仅本测试写入）")
	assert.InDelta(t, 0.0, testutil.ToFloat64(httpInFlight), 0, "请求结束后在途计数应归零")
}

// TestHandler 指标端点输出 Prometheus 文本格式且包含本包指标族。
func TestHandler(t *testing.T) {
	isolateMetricsTest(t)
	StageFailure("search_rerank", "unconfigured")
	SetQueueTasks("default", "pending", 1) // GaugeVec 无子序列时不输出，先造一个子序列

	r := testRouter()
	r.GET("/api/v1/metrics", Handler())
	// 先自行产生一次 HTTP 样本：Middleware 在 c.Next() 后才计数，且空 MetricVec 不导出指标族，
	// 不能依赖排在前面的用例残留样本（否则 Reset 后或 shuffle 先跑时抓不到指标族）。
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil))

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/metrics", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	for _, family := range []string{
		"woodpecker_http_requests_total",
		"woodpecker_http_request_duration_seconds",
		"woodpecker_stage_failures_total",
		"woodpecker_llm_first_token_seconds",
		"woodpecker_asynq_queue_tasks",
	} {
		assert.Contains(t, body, family, "指标输出缺少 %s", family)
	}
}

// TestHelpers StageFailure / ObserveStage / ObserveFirstToken / SetQueueTasks 均落到对应指标。
func TestHelpers(t *testing.T) {
	isolateMetricsTest(t)
	StageFailure("llm_embed", "error")
	assert.InDelta(t, 1.0, testutil.ToFloat64(stageFailuresTotal.WithLabelValues("llm_embed", "error")), 0)

	ObserveStage("search_hybrid", 250*time.Millisecond)
	assert.Equal(t, 1, testutil.CollectAndCount(stageDuration), "stage 直方图序列已生成（计数型断言取序列存在性）")

	ObserveFirstToken(120 * time.Millisecond)
	assert.Equal(t, 1, testutil.CollectAndCount(llmFirstToken), "TTFT 直方图序列已生成")

	SetQueueTasks("default", "pending", 7)
	assert.InDelta(t, 7.0, testutil.ToFloat64(asynqQueueTasks.WithLabelValues("default", "pending")), 0)
	SetQueueTasks("default", "pending", 3)
	assert.InDelta(t, 3.0, testutil.ToFloat64(asynqQueueTasks.WithLabelValues("default", "pending")), 0, "Gauge 应覆盖上次值")
}
