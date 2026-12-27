package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// 问答操作类型（operation）。
const (
	QAOpAsk        = "ask"
	QAOpRegenerate = "regenerate"
	QAOpContinue   = "continue"
)

// 问答六种业务终态（outcome，互斥）。
const (
	QAOutcomeGroundedDone = "grounded_done"
	QAOutcomeUncitedDone  = "uncited_done"
	QAOutcomeZeroHit      = "zero_hit"
	QAOutcomePartial      = "partial"
	QAOutcomeFailed       = "failed"
	QAOutcomeCancelled    = "cancelled"
)

// 问答终态 code 白名单常量（NB-4 §4.5 表）。
// R1 B-04 若新增引用错误码常量，实施时将其精确加入下方 failed 白名单并补测试。
const (
	QACodeOK           = "OK"
	QACodeNoCitation   = "NO_CITATION"
	QACodeZeroHit      = "ZERO_HIT"
	QACodeClientCancel = "CLIENT_CANCEL"
	QACodeLLM001       = "LLM_001"
	QACodeLLM002       = "LLM_002"
	QACodeModel001     = "MODEL_001"
	QACodeRetrieval001 = "RETRIEVAL_001"
	QACodeInternal     = "INTERNAL"
	QACodeTimeout      = "TIMEOUT"
	QACodeOther        = "OTHER"
)

var qaTerminalTotal = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "woodpecker_qa_terminal_total",
	Help: "进入生成执行流程的问答业务终态计数（operation：ask/regenerate/continue；outcome：grounded_done/uncited_done/zero_hit/partial/failed/cancelled；code 为白名单枚举）",
}, []string{"operation", "outcome", "code"})

var qaTerminalDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
	Name:    "woodpecker_qa_terminal_duration_seconds",
	Help:    "问答从进入生成执行到服务端完成本次终态处理（含断连后 WithoutCancel 收尾写库）的耗时秒数",
	Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120, 300},
}, []string{"operation", "outcome"})

var qaCitationRetryTotal = promauto.NewCounter(prometheus.CounterOpts{
	Name: "woodpecker_qa_citation_retry_total",
	Help: "因引用编号越界触发自动重试（reset 决策点）的次数，与客户端是否读到 reset 帧无关",
})

var (
	allowedQAOperations = map[string]bool{
		QAOpAsk: true, QAOpRegenerate: true, QAOpContinue: true,
	}
	allowedQACodesByOutcome = map[string]map[string]bool{
		QAOutcomeGroundedDone: {QACodeOK: true},
		QAOutcomeUncitedDone:  {QACodeNoCitation: true},
		QAOutcomeZeroHit:      {QACodeZeroHit: true},
		QAOutcomePartial: {
			QACodeClientCancel: true, QACodeLLM001: true, QACodeLLM002: true,
			QACodeTimeout: true, QACodeInternal: true,
		},
		QAOutcomeCancelled: {QACodeClientCancel: true},
		QAOutcomeFailed: {
			QACodeLLM001: true, QACodeLLM002: true, QACodeModel001: true,
			QACodeRetrieval001: true, QACodeInternal: true, QACodeTimeout: true,
			QACodeOther: true,
		},
	}
)

// ObserveTerminal 在问答生成执行完成终态决策（含 persist 出口）时同步记录一次终态计数与耗时。
// code 强制收敛到该 outcome 的白名单内，杜绝任何动态错误文本进入 label；全量序列上限有界（≤60）。
func ObserveTerminal(operation, outcome, code string, d time.Duration) {
	if !allowedQAOperations[operation] {
		return
	}
	allowedCodes, ok := allowedQACodesByOutcome[outcome]
	if !ok {
		outcome = QAOutcomeFailed
		allowedCodes = allowedQACodesByOutcome[outcome]
	}
	if !allowedCodes[code] {
		code = fallbackQACode(outcome)
	}
	qaTerminalTotal.WithLabelValues(operation, outcome, code).Inc()
	qaTerminalDuration.WithLabelValues(operation, outcome).Observe(d.Seconds())
}

func fallbackQACode(outcome string) string {
	switch outcome {
	case QAOutcomeGroundedDone:
		return QACodeOK
	case QAOutcomeUncitedDone:
		return QACodeNoCitation
	case QAOutcomeZeroHit:
		return QACodeZeroHit
	case QAOutcomeCancelled:
		return QACodeClientCancel
	case QAOutcomePartial:
		return QACodeInternal
	default:
		return QACodeOther
	}
}

// ObserveCitationRetry 在因引用越界决定自动重试的内部决策点计 1 次。
func ObserveCitationRetry() {
	qaCitationRetryTotal.Inc()
}
