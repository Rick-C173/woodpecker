package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

func TestPreInitSLIMetricsBoundedAndComplete(t *testing.T) {
	isolateMetricsTest(t)
	preinitSLIMetrics()

	assert.Equal(t, 20, testutil.CollectAndCount(stageCallsTotal), "stage_calls_total 预建 20 条")
	assert.Equal(t, 3, testutil.CollectAndCount(rerankStepTotal), "rerank_step_total 预建 3 条")
	assert.Equal(t, 8, testutil.CollectAndCount(retrievalRequestsTotal), "retrieval_requests_total 预建 8 条")
	assert.Equal(t, 48, testutil.CollectAndCount(qaTerminalTotal), "qa_terminal_total 预建 48 条（≤60）")
	assert.Equal(t, 18, testutil.CollectAndCount(qaTerminalDuration), "qa_terminal_duration 18 个标签组")
	assert.Equal(t, 2, testutil.CollectAndCount(ingestFinishedWindow), "窗口 gauge 固定 2 条")
	// 重复调用预建不新增序列（幂等）。
	preinitSLIMetrics()
	assert.Equal(t, 48, testutil.CollectAndCount(qaTerminalTotal), "预建幂等，不产生额外标签组合")
}
