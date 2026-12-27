package metrics

import "testing"

// TestMetricsCasesAreIsolatedAcrossRuns 模拟同一测试进程内跨轮重复执行（等价 -count=2 的进程状态），
// 验证指标测试自身具备状态隔离，不会因上一轮全局 Prometheus 计数器残留而失败。
func TestMetricsCasesAreIsolatedAcrossRuns(t *testing.T) {
	t.Run("round_1_middleware", TestMiddlewareCountsRequests)
	t.Run("round_1_helpers", TestHelpers)
	t.Run("round_1_handler", TestHandler)

	t.Run("round_2_middleware", TestMiddlewareCountsRequests)
	t.Run("round_2_helpers", TestHelpers)
	t.Run("round_2_handler", TestHandler)
}
