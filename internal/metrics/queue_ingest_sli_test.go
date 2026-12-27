package metrics

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

func TestQueueAndIngestGaugeInitialAndSetters(t *testing.T) {
	isolateMetricsTest(t)

	// 初始新鲜度时间戳为 0（未成功采集时导出 0，配合 time() - ts > 阈值 告警）。
	assert.InDelta(t, 0, testutil.ToFloat64(queueMetricsLastSuccess), 0)
	assert.InDelta(t, 0, testutil.ToFloat64(workersOnline), 0)
	assert.InDelta(t, 0, testutil.ToFloat64(ingestMetricsLastSuccess), 0)
	assert.InDelta(t, 0, testutil.ToFloat64(ingestBacklogAge), 0)
	assert.InDelta(t, 0, testutil.ToFloat64(ingestStaleRunning), 0)
	assert.InDelta(t, 0, testutil.ToFloat64(ingestFinishedWindow.WithLabelValues("15m", "success")), 0)
	assert.InDelta(t, 0, testutil.ToFloat64(ingestFinishedWindow.WithLabelValues("15m", "failed")), 0)

	ts := time.Unix(1700000123, 0)
	SetQueueMetricsLastSuccess(ts)
	SetWorkersOnline(2)
	SetIngestMetricsLastSuccess(ts.Add(30 * time.Second))
	SetIngestBacklogAge(1205.5)
	SetIngestFinishedWindow("success", 5)
	SetIngestFinishedWindow("failed", 4)
	SetIngestStaleRunning(1)
	// 非法 result 与动态 window 均不可能进入 label。
	SetIngestFinishedWindow("cancelled-or-sk-secret", 999)

	assert.InDelta(t, 1700000123, testutil.ToFloat64(queueMetricsLastSuccess), 0)
	assert.InDelta(t, 2, testutil.ToFloat64(workersOnline), 0)
	assert.InDelta(t, 1700000153, testutil.ToFloat64(ingestMetricsLastSuccess), 0)
	assert.InDelta(t, 1205.5, testutil.ToFloat64(ingestBacklogAge), 0)
	assert.InDelta(t, 5, testutil.ToFloat64(ingestFinishedWindow.WithLabelValues("15m", "success")), 0)
	assert.InDelta(t, 4, testutil.ToFloat64(ingestFinishedWindow.WithLabelValues("15m", "failed")), 0)
	assert.InDelta(t, 1, testutil.ToFloat64(ingestStaleRunning), 0)
	assert.Equal(t, 2, testutil.CollectAndCount(ingestFinishedWindow), "ingest_finished_tasks_window 固定只有 2 个序列（window 硬编码 15m）")
}
