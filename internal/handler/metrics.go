package handler

import (
	"github.com/gin-gonic/gin"

	"woodpecker/internal/metrics"
)

// Metrics Prometheus 指标端点（阶段一可观测性）。
//
//	@Summary		Prometheus 运行指标
//	@Description	输出 text/plain 格式的运行指标：HTTP 请求计数/耗时（method/route/status）、
//	@Description	在途请求数、LLM 调用耗时与失败（llm_chat/llm_embed/llm_rerank）、
//	@Description	混合检索耗时（search_hybrid）、检索降级计数、对话首 token 时延（TTFT）、
//	@Description	asynq 队列深度（worker/all 模式周期采集）。
//	@Description
//	@Description	无需鉴权：仅含聚合统计，不含业务数据；公网暴露时可在反代层拦截该路径。
//	@Tags		health
//	@Produce	plain
//	@Success	200	{string}	string	"Prometheus 文本格式指标"
//	@Router		/api/v1/metrics [get]
func Metrics() gin.HandlerFunc { return metrics.Handler() }
