// Package llm Provider 抽象：Chat 流式 / Embed 批量 / Rerank。
// 实现面向 OpenAI 兼容 API；Rerank 走 SiliconFlow/Jina 风格 /v1/rerank 端点。
// 配置随调用注入（管理员改默认配置后新请求立即生效）。
package llm

import "context"

// 用途常量。
const (
	PurposeChat      = "chat"
	PurposeEmbedding = "embedding"
	PurposeRerank    = "rerank"
)

// ResolvedConfig 一条可用的模型配置（service 层解密后注入）。
type ResolvedConfig struct {
	EntryID   int64 // 默认条目 ID（问答溯源 messages.model_entry_id；测试/直连场景为 0）
	BaseURL   string
	APIKey    string
	ModelName string
	Params    string // 原始 JSON 参数（temperature 等），实现自行解析
	// PublicEgressOnly 用户自带模型：运行时禁止连接内网/回环/云元数据地址（SSRF 防护）。
	PublicEgressOnly bool
}

// TokenUsage 上游模型返回的真实 token 用量（P3-5：统计优先使用真实 usage，缺失再回退估算）。
type TokenUsage struct {
	PromptTokens     int
	CompletionTokens int
}

// ChatDelta 流式增量：正常内容用 Content，上游中断用 Err（消费方据此发 error 事件，
// 不再把错误文案拼进回答正文——那会落库成"回答的一部分"，并被引用提取与统计当成内容）。
// Usage 非空表示上游在本帧返回了累计/最终 token 用量。
// FinishReason 非空表示上游给出的结束原因（如 stop / length）；length 表示达到输出 token 上限截断。
type ChatDelta struct {
	Content      string
	Err          error
	Usage        *TokenUsage
	FinishReason string
}

// ChatRequest 对话请求。
type ChatRequest struct {
	System string
	Prompt string
}

// ChatStream 发起流式对话；返回增量通道与首错（连接失败立即返回错误）。
// 通道关闭表示生成结束；ctx 取消时实现须停止请求并关闭通道。
type ChatStream func(ctx context.Context, cfg ResolvedConfig, req ChatRequest) (<-chan ChatDelta, error)

// Embed 批量向量化，返回与 texts 等长的向量切片。
type Embed func(ctx context.Context, cfg ResolvedConfig, texts []string) ([][]float32, error)

// Rerank 按相关度重排：返回与 docs 等长的分数切片；服务端因 top_n 截断未返回的下标以 -Inf 标记（分数本身可为负，不能用 0 占位）。
type Rerank func(ctx context.Context, cfg ResolvedConfig, query string, docs []string) ([]float64, error)

// Provider 三能力聚合。
type Provider interface {
	ChatStream
	Embed
	Rerank
}

// Tester 逐项连通性测试（测试连接端点用）。
type Tester interface {
	TestChat(ctx context.Context, cfg ResolvedConfig) error
	TestEmbedding(ctx context.Context, cfg ResolvedConfig) error
	TestRerank(ctx context.Context, cfg ResolvedConfig) error
}
