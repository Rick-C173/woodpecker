package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	openai "github.com/sashabaranov/go-openai"

	"woodpecker/internal/metrics"
	"woodpecker/internal/netguard"
)

// 分类错误：网络层不可达 → ErrUnavailable；API 返回异常 → ErrBadResponse。
var (
	ErrUnavailable = errors.New("模型服务不可用")
	ErrBadResponse = errors.New("模型服务无有效响应")
)

// OpenAIProvider OpenAI 兼容 API 实现（无状态：配置随调用注入）。
type OpenAIProvider struct {
	HTTPClient *http.Client
	Timeout    time.Duration // 非流式调用超时
}

func NewOpenAIProvider() *OpenAIProvider {
	return &OpenAIProvider{Timeout: 30 * time.Second}
}

func (p *OpenAIProvider) client(cfg ResolvedConfig) *openai.Client {
	cc := openai.DefaultConfig(cfg.APIKey)
	cc.BaseURL = strings.TrimSuffix(cfg.BaseURL, "/")
	cc.HTTPClient = p.httpClient(cfg, p.Timeout)
	return openai.NewClientWithConfig(cc)
}

// maxModelRedirects 用户自带模型请求允许的最大重定向次数。
const maxModelRedirects = 5

// httpClient 构造 HTTP 客户端；用户自带模型在 DialContext 中对解析后的 IP 做私网拦截，
// 防止保存时 DNS 校验后发生 rebinding，并禁用环境代理与限制重定向（P2-2）。
// 管理员自有模型不受限（允许内网部署）。
func (p *OpenAIProvider) httpClient(cfg ResolvedConfig, timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	httpClient := &http.Client{Transport: transport}
	if cfg.PublicEgressOnly {
		// 关键：必须禁掉 ProxyFromEnvironment。经 HTTP_PROXY 连接时 DialContext 收到的是代理 IP，
		// 真实目标由代理去解析连接，BlockedIP 与 DNS rebinding 防线会被整体绕过（与 netguard 一致）。
		transport.Proxy = nil
		dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
		transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			if len(addrs) == 0 {
				return nil, fmt.Errorf("用户模型地址无可用 IP")
			}
			for _, a := range addrs {
				if netguard.BlockedIP(a.IP) {
					return nil, fmt.Errorf("用户模型地址解析到受限 IP：%s", a.IP)
				}
			}
			var lastErr error
			for _, a := range addrs {
				conn, derr := dialer.DialContext(ctx, network, net.JoinHostPort(a.IP.String(), port))
				if derr == nil {
					return conn, nil
				}
				lastErr = derr
			}
			if lastErr == nil {
				lastErr = fmt.Errorf("用户模型地址无可用 IP")
			}
			return nil, lastErr
		}
		httpClient.CheckRedirect = checkPublicModelRedirect
	}
	if timeout > 0 {
		httpClient.Timeout = timeout
	}
	return httpClient
}

// checkPublicModelRedirect 用户自带模型的重定向守卫：
// 限制跳转次数；只允许 http/https；禁止 HTTPS → HTTP 降级；拒绝回环/内网字面量与 .localhost/.local/.internal 主机名。
// 域名最终连接 IP 仍由 DialContext 逐次解析校验，防跳转后的 DNS rebinding。
func checkPublicModelRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxModelRedirects {
		return errors.New("用户模型重定向次数过多")
	}
	scheme := strings.ToLower(req.URL.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("用户模型重定向协议不允许：%s", scheme)
	}
	if len(via) > 0 && strings.EqualFold(via[len(via)-1].URL.Scheme, "https") && scheme != "https" {
		return errors.New("用户模型禁止从 HTTPS 降级重定向到 HTTP")
	}
	host := strings.ToLower(strings.TrimSpace(req.URL.Hostname()))
	if host == "" {
		return errors.New("用户模型重定向目标缺少主机名")
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return fmt.Errorf("用户模型禁止跳转到内网或本机主机名：%s", host)
	}
	if ip := net.ParseIP(host); ip != nil && netguard.BlockedIP(ip) {
		return fmt.Errorf("用户模型禁止跳转到受限 IP：%s", host)
	}
	return nil
}

// streamClient 流式调用专用客户端：**不设** http.Client.Timeout。
// http.Client.Timeout 是整个请求（含读流式 body）的墙钟上限——端到端验证发现长回答
// 生成超过 30s 即被掐断（真实缺陷）。流式生命周期由请求 ctx 控制：SSE 客户端断开、
// handler 超时都会取消 ctx，取消经 ctx 传播即可中止底层连接。
func (p *OpenAIProvider) streamClient(cfg ResolvedConfig) *openai.Client {
	cc := openai.DefaultConfig(cfg.APIKey)
	cc.BaseURL = strings.TrimSuffix(cfg.BaseURL, "/")
	cc.HTTPClient = p.httpClient(cfg, 0)
	return openai.NewClientWithConfig(cc)
}

// chatParams 从配置 JSON 解析对话参数（temperature/top_p）。
type chatParams struct {
	Temperature *float32 `json:"temperature"`
	TopP        *float32 `json:"top_p"`
}

// 未在 params 中声明 dimensions 时，以模型实际返回的向量长度为准；
// 存储层使用不限定维度的 vector 列，因此不再假设所有模型都是 1024 维。
// 显式 dimensions 仍会随请求发送，并用于建立对应维度的 HNSW 部分索引。

// paramInt 从 params JSON 里读取整数字段（keys 按优先级排列；兼容数字与数字字符串）。
// 未配置 / 类型非法 → (0,false)，调用方据此决定「不发送该字段」。
func paramInt(params string, keys ...string) (int, bool) {
	if strings.TrimSpace(params) == "" {
		return 0, false
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(params), &m); err != nil {
		return 0, false
	}
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case float64:
			if t != math.Trunc(t) {
				continue // 非整数（如 1024.5）视为非法配置
			}
			return int(t), true
		case string:
			n, err := strconv.Atoi(strings.TrimSpace(t))
			if err != nil {
				continue
			}
			return n, true
		}
	}
	return 0, false
}

// embeddingDims 期望的向量维度：优先 params.dimensions，兼容 params.dims。
// hasExplicit 表示模型条目是否显式配置了维度（决定是否向服务端发送 dimensions）；
// 未配置时 dims=0，表示以返回向量的实际长度为准。
func embeddingDims(params string) (dims int, hasExplicit bool) {
	if n, ok := paramInt(params, "dimensions", "dims"); ok && n > 0 {
		return n, true
	}
	return 0, false
}

func classifyErr(err error, action string) error {
	if err == nil {
		return nil
	}
	var apiErr *openai.APIError
	if errors.As(err, &apiErr) {
		return fmt.Errorf("%w（%s）: %s", ErrBadResponse, action, apiErr.Error())
	}
	return fmt.Errorf("%w（%s）: %w", ErrUnavailable, action, err)
}

// ChatStream 流式对话（Provider 接口实现）。
func (p *OpenAIProvider) ChatStream(ctx context.Context, cfg ResolvedConfig, req ChatRequest) (<-chan ChatDelta, error) {
	params := chatParams{}
	_ = json.Unmarshal([]byte(cfg.Params), &params)

	messages := []openai.ChatCompletionMessage{
		{Role: openai.ChatMessageRoleSystem, Content: req.System},
		{Role: openai.ChatMessageRoleUser, Content: req.Prompt},
	}
	creq := openai.ChatCompletionRequest{
		Model:    cfg.ModelName,
		Messages: messages,
		Stream:   true,
		// 请求上游在流末尾回传真实 token usage（OpenAI 兼容协议；不支持的服务端会忽略该字段）。
		StreamOptions: &openai.StreamOptions{IncludeUsage: true},
	}
	if params.Temperature != nil {
		creq.Temperature = *params.Temperature
	}
	if params.TopP != nil {
		creq.TopP = *params.TopP
	}
	ownedByCaller := stageCallOwnedByCaller(ctx)
	start := time.Now()
	stream, err := p.streamClient(cfg).CreateChatCompletionStream(ctx, creq)
	if err != nil {
		if !ownedByCaller {
			metrics.StageCall(metrics.StageLLMChat, metrics.ClassifyStageOutcome(ctx, err))
		}
		metrics.StageFailure("llm_chat", "error")
		return nil, classifyErr(err, "对话")
	}
	ch := make(chan ChatDelta, 16)
	go func() {
		callOutcome := metrics.StageOutcomeSuccess
		defer close(ch)
		defer func() {
			metrics.ObserveStage("llm_chat", time.Since(start))
			if !ownedByCaller {
				metrics.StageCall(metrics.StageLLMChat, callOutcome)
			}
		}()
		defer func() { _ = stream.Close() }()
		firstSeen := false
		for {
			resp, err := stream.Recv()
			if err != nil {
				if !errors.Is(err, io.EOF) {
					if ctx.Err() != nil {
						callOutcome = metrics.ClassifyStageOutcome(ctx, ctx.Err())
					} else {
						callOutcome = metrics.ClassifyStageOutcome(ctx, err)
						// 上游异常：以 Err 增量告知消费方（消费方发 error 事件并保留已生成部分）。
						// 以前是把「[生成中断] …」拼进内容通道，错误文案会落库成回答的一部分。
						metrics.StageFailure("llm_chat", "error")
						select {
						case ch <- ChatDelta{Err: classifyErr(err, "对话")}:
						case <-ctx.Done():
							callOutcome = metrics.ClassifyStageOutcome(ctx, ctx.Err())
						}
					}
				}
				return
			}
			var usage *TokenUsage
			if resp.Usage != nil && (resp.Usage.PromptTokens > 0 || resp.Usage.CompletionTokens > 0) {
				usage = &TokenUsage{PromptTokens: resp.Usage.PromptTokens, CompletionTokens: resp.Usage.CompletionTokens}
			}
			if len(resp.Choices) == 0 {
				if usage != nil {
					select {
					case ch <- ChatDelta{Usage: usage}:
					case <-ctx.Done():
						callOutcome = metrics.ClassifyStageOutcome(ctx, ctx.Err())
						return
					}
				}
				continue
			}
			delta := resp.Choices[0].Delta.Content
			finish := string(resp.Choices[0].FinishReason)
			// finish_reason 帧通常 Content 为空（如 length 截断帧）：也要透传，不能当空帧跳过。
			if delta == "" && usage == nil && finish == "" {
				continue
			}
			if delta != "" && !firstSeen {
				metrics.ObserveFirstToken(time.Since(start)) // TTFT（含建连）
				firstSeen = true
			}
			select {
			case ch <- ChatDelta{Content: delta, Usage: usage, FinishReason: finish}:
			case <-ctx.Done():
				callOutcome = metrics.ClassifyStageOutcome(ctx, ctx.Err())
				return
			}
		}
	}()
	return ch, nil
}

// Embed 批量向量化（Provider 接口实现）。
//
// 维度处理：模型条目 params 里配了 dimensions（或 dims）就随请求发送并校验；
// 未配置时以本批第一条向量的实际维度为基准，校验整批一致且为正数。
// 维度会随 chunk 持久化，检索按 embedding_entry_id 隔离，避免不同语义空间互相计算距离。
func (p *OpenAIProvider) Embed(ctx context.Context, cfg ResolvedConfig, texts []string) (out [][]float32, err error) {
	if len(texts) == 0 {
		return nil, nil
	}
	start := time.Now()
	defer func() {
		metrics.ObserveStage("llm_embed", time.Since(start))
		if err != nil {
			metrics.StageFailure("llm_embed", "error")
		}
		metrics.StageCall(metrics.StageLLMEmbed, metrics.ClassifyStageOutcome(ctx, err))
	}()
	expectDims, hasExplicit := embeddingDims(cfg.Params)
	req := openai.EmbeddingRequest{
		Model: openai.EmbeddingModel(cfg.ModelName),
		Input: texts,
	}
	if hasExplicit {
		req.Dimensions = expectDims // 0 值表示不发送（见 go-openai 的 omitempty）
	}
	resp, err := p.client(cfg).CreateEmbeddings(ctx, req)
	if err != nil {
		return nil, classifyErr(err, "向量化")
	}
	if len(resp.Data) != len(texts) {
		return nil, fmt.Errorf("%w（向量化）: 返回 %d 条，期望 %d 条", ErrBadResponse, len(resp.Data), len(texts))
	}
	res := make([][]float32, len(texts))
	seen := make([]bool, len(texts))
	actualDims := expectDims
	for _, d := range resp.Data {
		if d.Index < 0 || d.Index >= len(texts) {
			return nil, fmt.Errorf("%w（向量化）: 非法索引 %d", ErrBadResponse, d.Index)
		}
		if seen[d.Index] {
			return nil, fmt.Errorf("%w（向量化）: 索引 %d 重复返回，结果不完整", ErrBadResponse, d.Index)
		}
		seen[d.Index] = true
		got := len(d.Embedding)
		if actualDims == 0 {
			if got == 0 {
				return nil, fmt.Errorf("%w（向量化）: 模型返回了空向量，请检查 embedding 模型", ErrBadResponse)
			}
			actualDims = got
		}
		if got != actualDims {
			return nil, fmt.Errorf(
				"%w（向量化）: 向量化维度不一致: 本批期望 %d 实际 %d（请检查模型条目 params.dimensions 或服务商响应）",
				ErrBadResponse, actualDims, got)
		}
		res[d.Index] = d.Embedding
	}
	return res, nil
}

// rerankRequest / rerankResponse SiliconFlow/Jina 风格 /v1/rerank。
type rerankRequest struct {
	Model     string   `json:"model"`
	Query     string   `json:"query"`
	Documents []string `json:"documents"`
	TopN      int      `json:"top_n"`
}

// rerankTopN 重排请求的 top_n：默认取候选文档数（全量打分），
// 模型条目 params.top_n 存在时透传该值（同一 params 契约）。
func rerankTopN(params string, docs int) int {
	if n, ok := paramInt(params, "top_n"); ok && n > 0 {
		return n
	}
	return docs
}

type rerankResult struct {
	Index          int     `json:"index"`
	RelevanceScore float64 `json:"relevance_score"`
}

type rerankResponse struct {
	Results []rerankResult `json:"results"`
}

// Rerank 按相关度重排（Provider 接口实现）。
func (p *OpenAIProvider) Rerank(ctx context.Context, cfg ResolvedConfig, query string, docs []string) (scores []float64, err error) {
	if len(docs) == 0 {
		return nil, nil
	}
	start := time.Now()
	callOutcome := ""
	defer func() {
		metrics.ObserveStage("llm_rerank", time.Since(start))
		if err != nil {
			metrics.StageFailure("llm_rerank", "error")
		}
		if callOutcome == "" {
			callOutcome = metrics.ClassifyStageOutcome(ctx, err)
		}
		metrics.StageCall(metrics.StageLLMRerank, callOutcome)
	}()
	payload, _ := json.Marshal(rerankRequest{
		Model: cfg.ModelName, Query: query, Documents: docs, TopN: rerankTopN(cfg.Params, len(docs)),
	})
	url := strings.TrimSuffix(cfg.BaseURL, "/") + "/rerank"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, classifyErr(err, "重排")
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	client := p.HTTPClient
	if client == nil {
		client = p.httpClient(cfg, p.Timeout)
	}
	httpResp, err := client.Do(httpReq)
	if err != nil {
		return nil, classifyErr(err, "重排")
	}
	defer func() { _ = httpResp.Body.Close() }()
	if httpResp.StatusCode != http.StatusOK {
		snippet, _ := io.ReadAll(io.LimitReader(httpResp.Body, 300))
		return nil, fmt.Errorf("%w（重排）: HTTP %d %s", ErrBadResponse, httpResp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	var rr rerankResponse
	if err := json.NewDecoder(httpResp.Body).Decode(&rr); err != nil {
		return nil, fmt.Errorf("%w（重排）: %s", ErrBadResponse, err.Error())
	}
	// 指标口径：返回条数与期望 top_n 不符属于上游响应异常（top_n 截断时以 min(top_n, len(docs)) 为准）。
	// 仅标记 stage_calls_total 为 error；非法/重复下标由下方逻辑返回 error 后由 defer 统一归类。
	expectCount := rerankTopN(cfg.Params, len(docs))
	if expectCount > len(docs) {
		expectCount = len(docs)
	}
	if len(rr.Results) != expectCount {
		callOutcome = metrics.StageOutcomeError
	}
	out := make([]float64, len(docs))
	seen := make([]bool, len(docs))
	for i := range out {
		out[i] = math.Inf(-1)
	}
	for _, r := range rr.Results {
		if r.Index < 0 || r.Index >= len(docs) {
			return nil, fmt.Errorf("%w（重排）: 非法索引 %d", ErrBadResponse, r.Index)
		}
		if seen[r.Index] {
			return nil, fmt.Errorf("%w（重排）: 索引 %d 重复返回", ErrBadResponse, r.Index)
		}
		seen[r.Index] = true
		out[r.Index] = r.RelevanceScore
	}
	return out, nil
}

// ---- 连通性测试（Tester 实现）----

// TestChat 对话连通性：发起一次 max_tokens=1 的补全。
func (p *OpenAIProvider) TestChat(ctx context.Context, cfg ResolvedConfig) error {
	_, err := p.client(cfg).CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model:               cfg.ModelName,
		Messages:            []openai.ChatCompletionMessage{{Role: openai.ChatMessageRoleUser, Content: "ping"}},
		MaxCompletionTokens: 1,
	})
	return classifyErr(err, "对话测试")
}

// TestEmbedding 向量化连通性。
func (p *OpenAIProvider) TestEmbedding(ctx context.Context, cfg ResolvedConfig) error {
	_, err := p.Embed(ctx, cfg, []string{"ping"})
	return err
}

// TestRerank 重排连通性。
func (p *OpenAIProvider) TestRerank(ctx context.Context, cfg ResolvedConfig) error {
	_, err := p.Rerank(ctx, cfg, "ping", []string{"pong"})
	return err
}
