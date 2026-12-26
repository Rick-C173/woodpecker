package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// rerank 逻辑步骤三态（NB-4 §4.5）。
const (
	RerankApplied      = "applied"
	RerankUnconfigured = "unconfigured"
	RerankFailed       = "failed"
)

// 检索来源（searchAll 显式传入，不由调用栈猜测）。
const (
	RetrievalSourceSearchPage = "search_page"
	RetrievalSourceChat       = "chat"
)

// 检索四结果桶（互斥）。
const (
	RetrievalNonzero               = "nonzero"
	RetrievalZeroRawCandidates     = "zero_raw_candidates"
	RetrievalZeroAfterRerankFilter = "zero_after_rerank_filter"
	RetrievalError                 = "error"
)

var rerankStepTotal = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "woodpecker_rerank_step_total",
	Help: "逻辑精排步骤结果计数（outcome：applied=返回有效精排分数/unconfigured=未配置 rerank/failed=调用失败、分数异常或配置读取系统异常）",
}, []string{"outcome"})

var retrievalRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "woodpecker_retrieval_requests_total",
	Help: "检索服务检索请求结果计数（source：search_page/chat；result：nonzero/zero_raw_candidates/zero_after_rerank_filter/error）",
}, []string{"source", "result"})

var (
	allowedRerankOutcomes = map[string]bool{
		RerankApplied: true, RerankUnconfigured: true, RerankFailed: true,
	}
	allowedRetrievalSources = map[string]bool{
		RetrievalSourceSearchPage: true, RetrievalSourceChat: true,
	}
	allowedRetrievalResults = map[string]bool{
		RetrievalNonzero: true, RetrievalZeroRawCandidates: true,
		RetrievalZeroAfterRerankFilter: true, RetrievalError: true,
	}
)

// RerankStep 记录一次进入逻辑 tryRerank 的三态结果。
func RerankStep(outcome string) {
	if !allowedRerankOutcomes[outcome] {
		return
	}
	rerankStepTotal.WithLabelValues(outcome).Inc()
}

// RetrievalRequest 记录一次 searchAll 返回的四分类结果。
func RetrievalRequest(source, result string) {
	if !allowedRetrievalSources[source] || !allowedRetrievalResults[result] {
		return
	}
	retrievalRequestsTotal.WithLabelValues(source, result).Inc()
}
