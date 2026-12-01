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
	StageFailure("search_rerank", "unconfigured")
	SetQueueTasks("default", "pending", 1) // GaugeVec 无子序列时不输出，先造一个子序列

	rec := httptest.NewRecorder()
	r := testRouter()
	r.GET("/api/v1/metrics", Handler())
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
