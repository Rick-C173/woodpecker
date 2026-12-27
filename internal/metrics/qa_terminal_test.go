package metrics

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func gatherFamiliesByName(t *testing.T, names ...string) map[string]*dto.MetricFamily {
	t.Helper()
	fams, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	out := map[string]*dto.MetricFamily{}
	for _, f := range fams {
		for _, n := range names {
			if f.GetName() == n {
				out[n] = f
			}
		}
	}
	return out
}

func TestObserveTerminalWhitelistAndPairing(t *testing.T) {
	isolateMetricsTest(t)
	retryBefore := testutil.ToFloat64(qaCitationRetryTotal)

	// 固定 code 的 outcome 即使传入脏字符串也被强制收敛到 canonical code。
	ObserveTerminal(QAOpAsk, QAOutcomeGroundedDone, "err: sk-sentinel-raw", 10*time.Millisecond)
	ObserveTerminal(QAOpAsk, QAOutcomeZeroHit, "something", time.Second)

	// 非白名单 code：failed 落 OTHER，partial 落 INTERNAL，绝不落原始错误文本。
	ObserveTerminal(QAOpRegenerate, QAOutcomeFailed, "SQLSTATE 42601 sk-r1-obs-sentinel-xyz", 100*time.Millisecond)
	ObserveTerminal(QAOpContinue, QAOutcomePartial, "user raw error", 50*time.Millisecond)

	assert.InDelta(t, 1, testutil.ToFloat64(qaTerminalTotal.WithLabelValues(QAOpAsk, QAOutcomeGroundedDone, QACodeOK)), 0)
	assert.InDelta(t, 1, testutil.ToFloat64(qaTerminalTotal.WithLabelValues(QAOpAsk, QAOutcomeZeroHit, QACodeZeroHit)), 0)
	assert.InDelta(t, 1, testutil.ToFloat64(qaTerminalTotal.WithLabelValues(QAOpRegenerate, QAOutcomeFailed, QACodeOther)), 0)
	assert.InDelta(t, 1, testutil.ToFloat64(qaTerminalTotal.WithLabelValues(QAOpContinue, QAOutcomePartial, QACodeInternal)), 0)

	// 遍历所有合法 outcome×operation 与脏 code 组合，验证总序列数 ≤60。
	for _, op := range []string{QAOpAsk, QAOpRegenerate, QAOpContinue} {
		for _, oc := range []string{QAOutcomeGroundedDone, QAOutcomeUncitedDone, QAOutcomeZeroHit, QAOutcomePartial, QAOutcomeFailed, QAOutcomeCancelled} {
			ObserveTerminal(op, oc, "任意动态文本 sk-r1-obs-sentinel", time.Millisecond)
		}
	}
	assert.LessOrEqual(t, testutil.CollectAndCount(qaTerminalTotal), 60, "qa_terminal_total 总序列数不得超过 60")

	// 直方图 _count 与 counter 一一对应（本测试写入的样本全部计入）。
	histFamilies := gatherFamiliesByName(t, "woodpecker_qa_terminal_duration_seconds")
	histFam := histFamilies["woodpecker_qa_terminal_duration_seconds"]
	require.NotNil(t, histFam)

	mfs := gatherFamiliesByName(t, "woodpecker_qa_terminal_total")
	sumCounter := 0.0
	for _, m := range mfs["woodpecker_qa_terminal_total"].GetMetric() {
		sumCounter += m.GetCounter().GetValue()
	}
	var histCount uint64
	var bucketCount int
	for _, m := range histFam.GetMetric() {
		histCount += m.GetHistogram().GetSampleCount()
		bucketCount = len(m.GetHistogram().GetBucket())
	}
	assert.InDelta(t, sumCounter, float64(histCount), 0, "每次终态计数同步观察一次直方图")
	assert.Equal(t, 12, bucketCount, "耗时直方图桶数与规格建议一致（12 个显式桶）")

	ObserveCitationRetry()
	ObserveCitationRetry()
	assert.InDelta(t, 2, testutil.ToFloat64(qaCitationRetryTotal)-retryBefore, 0, "citation_retry 无 label Counter 前后增量正确")

	// 确保原始脏字符串没有作为任何 label 值出现。
	for _, m := range mfs["woodpecker_qa_terminal_total"].GetMetric() {
		for _, l := range m.GetLabel() {
			assert.NotContains(t, l.GetValue(), "sk-", "label 值不得包含错误原文/密钥片段")
			if l.GetName() == "code" {
				assert.True(t, isWhitelistedCodeValue(l.GetValue()), "非白名单 code: %s", l.GetValue())
			}
		}
	}
}

func isWhitelistedCodeValue(code string) bool {
	for _, m := range allowedQACodesByOutcome {
		if m[code] {
			return true
		}
	}
	return false
}
