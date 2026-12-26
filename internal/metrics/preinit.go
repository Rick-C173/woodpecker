package metrics

func init() {
	preinitSLIMetrics()
}

// preinitSLIMetrics 预建新增 CounterVec / HistogramVec / GaugeVec 白名单内全部合法标签组合的 0 值序列：
//   - stage_calls_total：5×4 = 20 条
//   - rerank_step_total：3 条
//   - retrieval_requests_total：2×4 = 8 条
//   - qa_terminal_total：3 ops ×（1+1+1+5+1+7）= 48 条（≤60，且 ObserveTerminal 只写 allowedQACodesByOutcome 内组合）
//   - qa_terminal_duration_seconds：3×6 = 18 组直方图（每组 12 显式桶 + +Inf + _count + _sum = 15 序列，共 270 条）
//   - ingest_finished_tasks_window：window=15m 固定 2 条
//
// 加上无标签计数器 1 条与无标签 gauge 5 条，新增指标总序列恒定为 357（恒 <400），且冷启动零流量也可被抓取。
func preinitSLIMetrics() {
	for _, st := range []string{StageLLMChat, StageLLMEmbed, StageLLMRerank, StageSearchHybrid, StageQueryRewrite} {
		for _, oc := range []string{StageOutcomeSuccess, StageOutcomeTimeout, StageOutcomeError, StageOutcomeCancelled} {
			stageCallsTotal.WithLabelValues(st, oc)
		}
	}
	for _, oc := range []string{RerankApplied, RerankUnconfigured, RerankFailed} {
		rerankStepTotal.WithLabelValues(oc)
	}
	for _, src := range []string{RetrievalSourceSearchPage, RetrievalSourceChat} {
		for _, res := range []string{RetrievalNonzero, RetrievalZeroRawCandidates, RetrievalZeroAfterRerankFilter, RetrievalError} {
			retrievalRequestsTotal.WithLabelValues(src, res)
		}
	}
	for _, op := range []string{QAOpAsk, QAOpRegenerate, QAOpContinue} {
		for outcome, codes := range allowedQACodesByOutcome {
			for code := range codes {
				qaTerminalTotal.WithLabelValues(op, outcome, code)
			}
			qaTerminalDuration.WithLabelValues(op, outcome)
		}
	}
	ingestFinishedWindow.WithLabelValues("15m", "success").Set(0)
	ingestFinishedWindow.WithLabelValues("15m", "failed").Set(0)
}
