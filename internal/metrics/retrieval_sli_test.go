package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

func TestRerankStepAndRetrievalRequestGuards(t *testing.T) {
	isolateMetricsTest(t)

	for _, oc := range []string{RerankApplied, RerankUnconfigured, RerankFailed} {
		RerankStep(oc)
		RerankStep(oc)
	}
	RerankStep("unknown-outcome")
	assert.InDelta(t, 2, testutil.ToFloat64(rerankStepTotal.WithLabelValues(RerankApplied)), 0)
	assert.InDelta(t, 2, testutil.ToFloat64(rerankStepTotal.WithLabelValues(RerankUnconfigured)), 0)
	assert.InDelta(t, 2, testutil.ToFloat64(rerankStepTotal.WithLabelValues(RerankFailed)), 0)
	assert.Equal(t, 3, testutil.CollectAndCount(rerankStepTotal), "rerank_step_total 恰 3 个枚举序列")

	for _, src := range []string{RetrievalSourceSearchPage, RetrievalSourceChat} {
		for _, r := range []string{RetrievalNonzero, RetrievalZeroRawCandidates, RetrievalZeroAfterRerankFilter, RetrievalError} {
			RetrievalRequest(src, r)
		}
	}
	RetrievalRequest("kb-123-user-body", RetrievalNonzero)
	RetrievalRequest(RetrievalSourceChat, "sk-sentinel")
	assert.Equal(t, 8, testutil.CollectAndCount(retrievalRequestsTotal), "retrieval_requests_total 恰 2 source × 4 result = 8 序列")
}
