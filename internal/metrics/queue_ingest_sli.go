package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	queueMetricsLastSuccess = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "woodpecker_queue_metrics_last_success_timestamp_seconds",
		Help: "最近一次队列 Redis 采集（GetQueueInfo 与同周期 Servers 均成功）完成的 Unix 时间戳；从未成功或失败期间保持上次值，初始为 0",
	})
	workersOnline = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "woodpecker_workers_online",
		Help: "最近一次队列采集成功时 asynq inspector Servers() 返回的在线 Worker server 数（查询失败不刷新）",
	})
	ingestMetricsLastSuccess = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "woodpecker_ingest_metrics_last_success_timestamp_seconds",
		Help: "最近一次 API 侧 DB 摄取采集器完整成功完成一轮全部聚合查询的 Unix 时间戳（任一步失败不更新，初始为 0）",
	})
	ingestBacklogAge = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "woodpecker_ingest_backlog_age_seconds",
		Help: "当前 status=queued 任务最早 COALESCE(queued_at, created_at) 距采集时刻的秒数；无 queued 任务时为 0（快照 gauge）",
	})
	ingestFinishedWindow = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "woodpecker_ingest_finished_tasks_window",
		Help: "ingest_tasks 近 15m 窗口内当前完成结果快照（window=15m；result：success/failed，按 finished_at 落在 [采集时刻-15m, 采集时刻] 且当前 status 统计）。这是窗口快照 gauge，重试后状态改变会移动桶，禁止对其使用 rate()",
	}, []string{"window", "result"})
	ingestStaleRunning = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "woodpecker_ingest_stale_running_tasks",
		Help: "当前 status=running 且 COALESCE(heartbeat_at, started_at, created_at) 早于僵尸超时阈值的未回收任务数（快照 gauge）",
	})
)

func init() {
	// 无 label gauge 初始化为 0 并显式导出，保证启动后未成功采集时告警表达式即可求值。
	queueMetricsLastSuccess.Set(0)
	workersOnline.Set(0)
	ingestMetricsLastSuccess.Set(0)
	ingestBacklogAge.Set(0)
	ingestStaleRunning.Set(0)
	// window 固定 "15m"、result 固定 success/failed，初始化两条序列避免空向量。
	ingestFinishedWindow.WithLabelValues("15m", "success").Set(0)
	ingestFinishedWindow.WithLabelValues("15m", "failed").Set(0)
}

// SetQueueMetricsLastSuccess 仅在队列采集整轮成功后刷新时间戳。
func SetQueueMetricsLastSuccess(ts time.Time) {
	queueMetricsLastSuccess.Set(float64(ts.Unix()))
}

// SetWorkersOnline 更新在线 asynq server 数。
func SetWorkersOnline(n int) {
	workersOnline.Set(float64(n))
}

// SetIngestMetricsLastSuccess 仅在 DB 采集整轮全部聚合成功后刷新时间戳。
func SetIngestMetricsLastSuccess(ts time.Time) {
	ingestMetricsLastSuccess.Set(float64(ts.Unix()))
}

// SetIngestBacklogAge 更新最老排队任务年龄秒数（0 表示无排队任务）。
func SetIngestBacklogAge(seconds float64) {
	ingestBacklogAge.Set(seconds)
}

// SetIngestFinishedWindow 回填固定 15m 窗口的完成结果快照；window 标签值硬编码为 "15m"，不开放动态值。
func SetIngestFinishedWindow(result string, n int64) {
	if result != "success" && result != "failed" {
		return
	}
	ingestFinishedWindow.WithLabelValues("15m", result).Set(float64(n))
}

// SetIngestStaleRunning 更新超时未回收的 running 任务数。
func SetIngestStaleRunning(n int64) {
	ingestStaleRunning.Set(float64(n))
}
