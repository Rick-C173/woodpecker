package metrics

import (
	"context"
	"errors"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// 阶段调用 outcome 枚举（NB-4 §4.5 指标字典）。
const (
	StageOutcomeSuccess   = "success"
	StageOutcomeTimeout   = "timeout"
	StageOutcomeError     = "error"
	StageOutcomeCancelled = "cancelled"
)

// 阶段枚举：与既有 stage_duration_seconds / stage_failures_total 的 stage 取值对齐。
const (
	StageLLMChat      = "llm_chat"
	StageLLMEmbed     = "llm_embed"
	StageLLMRerank    = "llm_rerank"
	StageSearchHybrid = "search_hybrid"
	StageQueryRewrite = "query_rewrite"
)

var stageCallsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "woodpecker_stage_calls_total",
	Help: "阶段实际调用次数（stage：llm_chat/llm_embed/llm_rerank/search_hybrid/query_rewrite；outcome：success/timeout/error/cancelled）；query_rewrite 仅在实际发起模型改写调用时计数，命中本地缓存、开关关闭或未配置未调用模型不计入",
}, []string{"stage", "outcome"})

var (
	allowedStageValues = map[string]bool{
		StageLLMChat: true, StageLLMEmbed: true, StageLLMRerank: true,
		StageSearchHybrid: true, StageQueryRewrite: true,
	}
	allowedStageOutcomes = map[string]bool{
		StageOutcomeSuccess: true, StageOutcomeTimeout: true,
		StageOutcomeError: true, StageOutcomeCancelled: true,
	}
)

// StageCall 记录一次实际发起的阶段调用结果（每次调用四个 outcome 恰好计 1 次）。
// 非枚举的 stage/outcome 直接忽略，防止动态错误文本等进入 label 造成基数膨胀。
func StageCall(stage, outcome string) {
	if !allowedStageValues[stage] || !allowedStageOutcomes[outcome] {
		return
	}
	stageCallsTotal.WithLabelValues(stage, outcome).Inc()
}

// ClassifyStageOutcome 按 ctx 与底层错误把一次阶段调用归为 success/timeout/error/cancelled。
// 优先级：err == nil → success；ctx 已取消 → cancelled；ctx 超时 → timeout；
// 错误本身为 context.Canceled → cancelled；context.DeadlineExceeded 或网络超时 → timeout；其余 → error。
func ClassifyStageOutcome(ctx context.Context, err error) string {
	if err == nil {
		return StageOutcomeSuccess
	}
	if ctx != nil {
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			return StageOutcomeCancelled
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return StageOutcomeTimeout
		}
	}
	if errors.Is(err, context.Canceled) {
		return StageOutcomeCancelled
	}
	if IsTimeoutError(err) {
		return StageOutcomeTimeout
	}
	return StageOutcomeError
}

// IsTimeoutError 判断错误是否为上下文超时或网络/HTTP 客户端超时（含 net.Error / url.Error 的 Timeout）。
func IsTimeoutError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var timeoutErr interface{ Timeout() bool }
	return errors.As(err, &timeoutErr) && timeoutErr.Timeout()
}
