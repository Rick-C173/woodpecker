package metrics

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeTimeoutErr struct{}

func (fakeTimeoutErr) Error() string { return "dial tcp: i/o timeout" }
func (fakeTimeoutErr) Timeout() bool { return true }

func TestStageCallLabelsAndCardinalityGuard(t *testing.T) {
	isolateMetricsTest(t)
	stageCallsTotal.Reset()
	t.Cleanup(func() { stageCallsTotal.Reset() })

	for _, st := range []string{StageLLMChat, StageLLMEmbed, StageLLMRerank, StageSearchHybrid, StageQueryRewrite} {
		for _, oc := range []string{StageOutcomeSuccess, StageOutcomeTimeout, StageOutcomeError, StageOutcomeCancelled} {
			StageCall(st, oc)
			assert.InDelta(t, 1, testutil.ToFloat64(stageCallsTotal.WithLabelValues(st, oc)), 0)
		}
	}
	// 非白名单值不落指标（防动态文本进入 label）。
	StageCall("sk-secret-sentinel", StageOutcomeSuccess)
	StageCall(StageLLMChat, "err: connection refused")
	assert.Equal(t, 20, testutil.CollectAndCount(stageCallsTotal), "5 stage × 4 outcome = 20 条序列，非法标签不生成序列")
}

func TestClassifyStageOutcome(t *testing.T) {
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	deadlineCtx, cancelDeadline := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancelDeadline()
	time.Sleep(2 * time.Millisecond)
	require.ErrorIs(t, deadlineCtx.Err(), context.DeadlineExceeded)

	cases := []struct {
		name string
		ctx  context.Context
		err  error
		want string
	}{
		{"nil_err_is_success", context.Background(), nil, StageOutcomeSuccess},
		{"nil_err_ignores_ctx", canceledCtx, nil, StageOutcomeSuccess},
		{"ctx_canceled", canceledCtx, errors.New("use of closed network connection"), StageOutcomeCancelled},
		{"ctx_deadline", deadlineCtx, errors.New("stream closed"), StageOutcomeTimeout},
		{"err_canceled", context.Background(), fmt.Errorf("wrap: %w", context.Canceled), StageOutcomeCancelled},
		{"err_deadline", context.Background(), fmt.Errorf("wrap: %w", context.DeadlineExceeded), StageOutcomeTimeout},
		{"network_timeout", context.Background(), fakeTimeoutErr{}, StageOutcomeTimeout},
		{"generic_error", context.Background(), errors.New("http 500"), StageOutcomeError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, ClassifyStageOutcome(tc.ctx, tc.err))
		})
	}
}

func TestStageCallDeltaIsolationAcrossRounds(t *testing.T) {
	isolateMetricsTest(t)
	for round := 0; round < 2; round++ {
		beforeOK := testutil.ToFloat64(stageCallsTotal.WithLabelValues(StageSearchHybrid, StageOutcomeSuccess))
		beforeErr := testutil.ToFloat64(stageCallsTotal.WithLabelValues(StageSearchHybrid, StageOutcomeError))
		beforeTO := testutil.ToFloat64(stageCallsTotal.WithLabelValues(StageSearchHybrid, StageOutcomeTimeout))
		beforeCancel := testutil.ToFloat64(stageCallsTotal.WithLabelValues(StageSearchHybrid, StageOutcomeCancelled))

		StageCall(StageSearchHybrid, StageOutcomeSuccess)
		StageCall(StageSearchHybrid, StageOutcomeError)

		assert.InDelta(t, 1, testutil.ToFloat64(stageCallsTotal.WithLabelValues(StageSearchHybrid, StageOutcomeSuccess))-beforeOK, 0)
		assert.InDelta(t, 1, testutil.ToFloat64(stageCallsTotal.WithLabelValues(StageSearchHybrid, StageOutcomeError))-beforeErr, 0)
		assert.InDelta(t, 0, testutil.ToFloat64(stageCallsTotal.WithLabelValues(StageSearchHybrid, StageOutcomeTimeout))-beforeTO, 0)
		assert.InDelta(t, 0, testutil.ToFloat64(stageCallsTotal.WithLabelValues(StageSearchHybrid, StageOutcomeCancelled))-beforeCancel, 0)
	}
}
