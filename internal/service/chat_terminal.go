package service

import (
	"context"
	"errors"
	"time"

	"woodpecker/internal/metrics"
)

// qaTerminalTracker 单次生成执行（askCore / continueCore goroutine）的终态观察状态。
// 只由该次执行的后台 goroutine 读写（persist 闭包与 defer observe 均在同一 goroutine 内同步调用），
// 不经过 SSE channel，不受客户端是否读取/断连影响，无数据竞争。
type qaTerminalTracker struct {
	operation string
	ctx       context.Context
	start     time.Time

	zeroHit        bool
	persistApplied bool
	hasContent     bool
	interrupted    bool
	notifyDone     bool
	citesCount     int

	partialCode string
	failCode    string
	causeErr    error
}

func newQATerminalTracker(ctx context.Context, start time.Time, operation string) *qaTerminalTracker {
	return &qaTerminalTracker{ctx: ctx, start: start, operation: operation}
}

// setFailure 记录未落库终态分支的错误码候选与原因（后续按 failed 白名单收敛）。
func (t *qaTerminalTracker) setFailure(code string, cause error) {
	t.failCode = code
	t.causeErr = cause
}

// recordPersist 在 persist 单一落库出口记录本次是否成功提交及其完成态/引用数。
func (t *qaTerminalTracker) recordPersist(applied bool, content string, cites []CitationItem, interrupted, notifyDone bool) {
	t.persistApplied = applied
	t.hasContent = content != ""
	t.citesCount = len(cites)
	t.interrupted = interrupted
	t.notifyDone = notifyDone
}

// observe 作为单次执行的 defer 调用恰好一次，按 §4.5 优先级表 1→6 归类并同步记录耗时。
func (t *qaTerminalTracker) observe() {
	outcome, code := t.classify()
	metrics.ObserveTerminal(t.operation, outcome, code, time.Since(t.start))
}

func (t *qaTerminalTracker) classify() (outcome, code string) {
	// 1. 零命中固定回复已成功持久化。
	if t.zeroHit && t.persistApplied {
		return metrics.QAOutcomeZeroHit, metrics.QACodeZeroHit
	}
	// 2/3. 非零命中、正常完成态持久化（interrupted=false 且通知 done）按有效引用数区分。
	if !t.zeroHit && t.persistApplied && !t.interrupted && t.notifyDone {
		if t.citesCount >= 1 {
			return metrics.QAOutcomeGroundedDone, metrics.QACodeOK
		}
		return metrics.QAOutcomeUncitedDone, metrics.QACodeNoCitation
	}
	// 4. 未满足 1–3，但非空 partial 已成功提交。
	if t.persistApplied && t.hasContent {
		return metrics.QAOutcomePartial, t.normalizedPartialCode()
	}
	// 5. 未成功保存 done 或 partial，主因是客户端请求 context.Canceled。
	if errors.Is(t.ctx.Err(), context.Canceled) {
		return metrics.QAOutcomeCancelled, metrics.QACodeClientCancel
	}
	// 6. 其余全部未成功分支。
	return metrics.QAOutcomeFailed, t.normalizedFailedCode()
}

func (t *qaTerminalTracker) normalizedPartialCode() string {
	switch t.partialCode {
	case metrics.QACodeClientCancel, metrics.QACodeLLM001, metrics.QACodeLLM002, metrics.QACodeTimeout, metrics.QACodeInternal:
		return t.partialCode
	default:
		return metrics.QACodeInternal
	}
}

func (t *qaTerminalTracker) normalizedFailedCode() string {
	if errors.Is(t.ctx.Err(), context.DeadlineExceeded) || errors.Is(t.causeErr, context.DeadlineExceeded) {
		return metrics.QACodeTimeout
	}
	switch t.failCode {
	case metrics.QACodeLLM001, metrics.QACodeLLM002, metrics.QACodeModel001,
		metrics.QACodeRetrieval001, metrics.QACodeInternal, metrics.QACodeTimeout:
		return t.failCode
	default:
		return metrics.QACodeOther
	}
}

// partialCodeOf 计算落库为 partial 时的白名单 code。
func partialCodeOf(ctx context.Context, streamErr error) string {
	if errors.Is(ctx.Err(), context.Canceled) {
		return metrics.QACodeClientCancel
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || metrics.IsTimeoutError(streamErr) {
		return metrics.QACodeTimeout
	}
	if streamErr != nil {
		return metrics.QACodeLLM001
	}
	return metrics.QACodeInternal
}

// streamFailureCode 计算未落库上游流/建流失败归入 failed 时的 code（白名单内）。
func streamFailureCode(ctx context.Context, streamErr error) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || metrics.IsTimeoutError(streamErr) {
		return metrics.QACodeTimeout
	}
	return metrics.QACodeLLM001
}

func codeFromCtx(ctx context.Context, fallback string) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return metrics.QACodeTimeout
	}
	return fallback
}
