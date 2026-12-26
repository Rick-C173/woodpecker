package llm

import "context"

type stageCallOwnerKey struct{}

// WithStageCallOwnedByCaller 标记本次 ChatStream 的 stage_calls_total 由调用方自行计量（如 query_rewrite），
// 底层 OpenAIProvider 不再重复计入 llm_chat；不影响流内容、耗时观测与错误返回。
func WithStageCallOwnedByCaller(ctx context.Context) context.Context {
	return context.WithValue(ctx, stageCallOwnerKey{}, true)
}

func stageCallOwnedByCaller(ctx context.Context) bool {
	v, _ := ctx.Value(stageCallOwnerKey{}).(bool)
	return v
}
