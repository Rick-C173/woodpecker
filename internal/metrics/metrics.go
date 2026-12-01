// Package metrics Prometheus 运行指标（核心架构与痛点.md §7 阶段一-1）：
// HTTP 时延/状态码、LLM 调用耗时与失败、检索降级、asynq 队列深度。
// 单一默认 registry，经 /api/v1/metrics（promhttp）暴露；指标名统一 woodpecker_ 前缀。
//
// 设计约定：
//   - HTTP 路由标签取 gin 路由模板（FullPath），未匹配路径（SPA 静态资源/404）计为
//     "unmatched"，标签基数有界，不会随 URL 参数膨胀；
//   - stage 维度：llm_chat（对话流式）/ llm_embed（向量化）/ llm_rerank（精排）/
//     search_hybrid（混合检索 SQL）/ query_rewrite（P1-E 查询改写）；失败原因以 reason
//     标签区分（error/unconfigured/timeout）；
//   - 队列深度由 worker 包的采集循环周期性 Set（RunQueueMetrics），非拉取时为上次值。
package metrics

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	httpRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "woodpecker_http_requests_total",
		Help: "HTTP 请求总数（method/route/status）",
	}, []string{"method", "route", "status"})

	httpRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "woodpecker_http_request_duration_seconds",
		Help:    "HTTP 请求耗时分布（method/route）",
		Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60},
	}, []string{"method", "route"})

	httpInFlight = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "woodpecker_http_in_flight",
		Help: "当前正在处理的 HTTP 请求数",
	})

	stageDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "woodpecker_stage_duration_seconds",
		Help:    "下游调用阶段耗时分布（stage：llm_chat/llm_embed/llm_rerank/search_hybrid）",
		Buckets: []float64{.01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60, 300},
	}, []string{"stage"})

	stageFailuresTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "woodpecker_stage_failures_total",
		Help: "阶段失败/降级次数（stage + reason：error=调用失败，unconfigured=未配置静默降级）",
	}, []string{"stage", "reason"})

	llmFirstToken = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "woodpecker_llm_first_token_seconds",
		Help:    "对话流式响应的首个增量到达耗时（TTFT）",
		Buckets: []float64{.05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60},
	})

	asynqQueueTasks = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "woodpecker_asynq_queue_tasks",
		Help: "asynq 队列各状态任务数（queue/state：pending/active/scheduled/retry/archived）",
	}, []string{"queue", "state"})
)

// Middleware HTTP 指标中间件：请求计数、耗时直方图与在途请求量。
// 必须挂在 gin.Recovery() 之前（外层），panic 路径才能以 500 计入。
func Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		httpInFlight.Inc()
		c.Next()
		httpInFlight.Dec()

		route := c.FullPath()
		if route == "" {
			route = "unmatched" // SPA 静态资源 / 404 / MCP SDK 的 405 等
		}
		status := strconv.Itoa(c.Writer.Status())
		method := c.Request.Method
		httpRequestsTotal.WithLabelValues(method, route, status).Inc()
		httpRequestDuration.WithLabelValues(method, route).Observe(time.Since(start).Seconds())
	}
}

// Handler Prometheus 指标端点（GET /api/v1/metrics，promhttp 默认 registry）。
func Handler() gin.HandlerFunc {
	return gin.WrapH(promhttp.Handler())
}

// ObserveStage 记录一次阶段调用耗时。
func ObserveStage(stage string, d time.Duration) {
	stageDuration.WithLabelValues(stage).Observe(d.Seconds())
}

// StageFailure 记录一次阶段失败或降级（reason：error / unconfigured）。
func StageFailure(stage, reason string) {
	stageFailuresTotal.WithLabelValues(stage, reason).Inc()
}

// ObserveFirstToken 记录对话流式首个增量的到达耗时。
func ObserveFirstToken(d time.Duration) {
	llmFirstToken.Observe(d.Seconds())
}

// SetQueueTasks 周期采集回填 asynq 队列各状态任务数（RunQueueMetrics 调用）。
func SetQueueTasks(queue, state string, n int64) {
	asynqQueueTasks.WithLabelValues(queue, state).Set(float64(n))
}
