package mcpserver

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// ---- API 契约 DTO（仅本包所需字段；字段名与后端 JSON 契约逐一对齐）----

// KBItem 知识库条目（GET /api/v1/kbs，响应 {items:[...]}）。
type KBItem struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	MyRole      string `json:"my_role"` // owner/editor/member（全员可见库对非成员为 member）
}

type kbList struct {
	Items []KBItem `json:"items"`
}

// ListKBs 列出 token 用户可见（有权 + 全员可见）的知识库。
func (c *Client) ListKBs(ctx context.Context) ([]KBItem, error) {
	var out kbList
	if err := c.do(ctx, http.MethodGet, "/api/v1/kbs", nil, &out); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// SearchItem 检索命中（GET /api/v1/kbs/{kb}/search）。
type SearchItem struct {
	ChunkID     int64   `json:"chunk_id"`
	DocumentID  int64   `json:"document_id"`
	FilePath    *string `json:"file_path"`
	LineStart   *int    `json:"line_start"`
	LineEnd     *int    `json:"line_end"`
	HeadingPath *string `json:"heading_path"`
	Content     string  `json:"content"`
	Score       float64 `json:"score"`
}

type searchResult struct {
	Items []SearchItem `json:"items"`
}

// Search 混合检索（RRF + 可选 rerank）；topK 由调用方 clamp 到 [1,100]。
func (c *Client) Search(ctx context.Context, kbID int64, query string, topK int) ([]SearchItem, error) {
	if topK < 1 {
		topK = 1
	}
	if topK > 100 {
		topK = 100 // 后端 page_size 上限 100，越界静默回落 20——客户端必须自行 clamp
	}
	var out searchResult
	path := fmt.Sprintf("/api/v1/kbs/%d/search?q=%s&page=1&page_size=%d", kbID, url.QueryEscape(query), topK)
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// Conversation 建会话响应（POST /api/v1/kbs/{kb}/conversations，201）。
type Conversation struct {
	ID    int64  `json:"id"`
	KBID  int64  `json:"kb_id"`
	Title string `json:"title"`
}

// CreateConversation 在知识库下新建问答会话。
func (c *Client) CreateConversation(ctx context.Context, kbID int64) (*Conversation, error) {
	var out Conversation
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/api/v1/kbs/%d/conversations", kbID), map[string]any{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Citation 问答引用（SSE citations 事件；字段与 service.CitationItem 对齐）。
type Citation struct {
	Seq         int64   `json:"seq"`
	SourceIndex int64   `json:"source_index"` // 正文原始 [n] 编号（0 为旧数据未知）
	DocumentID  int64   `json:"document_id"`
	ChunkID     int64   `json:"chunk_id"`
	FilePath    *string `json:"file_path"`
	LineStart   *int    `json:"line_start"`
	LineEnd     *int    `json:"line_end"`
	HeadingPath *string `json:"heading_path"`
}

// DocumentDetail 文档详情（GET /api/v1/kbs/{kb}/documents/{doc}）。
type DocumentDetail struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Stage     string `json:"stage"`
	Error     string `json:"error"`
	FileCount int64  `json:"file_count"`
	RepoURL   string `json:"repo_url"`
	SourceURL string `json:"source_url"`
}

// GetDocument 取文档详情（文件清单与状态；v1 不含 chunk 全文，全文走 search）。
func (c *Client) GetDocument(ctx context.Context, kbID, docID int64) (*DocumentDetail, error) {
	var out DocumentDetail
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v1/kbs/%d/documents/%d", kbID, docID), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AskResult ask 工具的最终输出。
type AskResult struct {
	Answer    string // 流式 delta 拼接的答案（reset 事件后重置为最新一版）
	Citations []Citation
	// Partial 为 true 表示流因超时/中断提前结束、当前答案只是已生成的部分（P3-6）。
	Partial bool
}

// askViaConversation 在既有会话中提问并消费 SSE 流，拼装非流式答案。
//
// SSE 协议（internal/handler/chat.go）：`event: <名>` + `data: <JSON>`，空行分隔事件；
// 事件名 delta/reset/citations/done/error，ping 为 15s 心跳：
//   - delta 追加正文；citations 覆盖引用；done 正常结束；error 返回业务错误（若已产出部分文本一并保留）；
//   - reset（引用越界重生成前服务端发出）清空已拼装的答案、引用与 sawDelta（P2-7）；
//   - 超时或流中断且已有部分文本时，返回 partial=true 的部分答案与非 nil error（调用方可取回部分内容）。
func (c *Client) askViaConversation(ctx context.Context, convID int64, question string) (*AskResult, error) {
	rctx := ctx
	var cancel context.CancelFunc
	if c.timeout > 0 {
		rctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(rctx, http.MethodPost,
		c.baseURL+fmt.Sprintf("/api/v1/conversations/%d/messages", convID),
		strings.NewReader(fmt.Sprintf(`{"content":%q}`, question)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")

	hc := c.streamHC
	if hc == nil {
		hc = c.hc
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	// 非 SSE（4xx JSON 信封或代理错误页）：走统一错误解析
	if resp.StatusCode >= 300 || !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		var eb apiErrorBody
		if jerr := json.NewDecoder(resp.Body).Decode(&eb); jerr == nil && eb.Code != "" {
			return nil, &APIError{Status: resp.StatusCode, Code: eb.Code, Message: eb.Message}
		}
		return nil, &APIError{Status: resp.StatusCode, Code: "HTTP", Message: resp.Status}
	}

	result := &AskResult{}
	var (
		event    string
		data     strings.Builder
		answer   strings.Builder
		sawDelta bool
	)
	finishPartial := func(cause error) (*AskResult, error) {
		result.Answer = answer.String()
		result.Partial = true
		return result, cause
	}
	// dispatch 处理一个已累积的事件；返回 done=true 表示问答正常结束
	dispatch := func() (bool, error) {
		payload := strings.TrimSpace(data.String())
		ev := event
		event, data = "", strings.Builder{}
		if payload == "" && ev == "" {
			return false, nil
		}
		switch ev {
		case "delta":
			var d struct {
				Content string `json:"content"`
			}
			if json.Unmarshal([]byte(payload), &d) == nil {
				answer.WriteString(d.Content)
				sawDelta = sawDelta || d.Content != ""
			}
		case "reset":
			// P2-7：引用越界重生成前服务端发 reset——丢弃第一版答案与引用，只保留重试版本。
			answer.Reset()
			result.Citations = nil
			sawDelta = false
		case "citations":
			var ce struct {
				Items []Citation `json:"items"`
			}
			if json.Unmarshal([]byte(payload), &ce) == nil {
				result.Citations = append(result.Citations[:0], ce.Items...)
			}
		case "error":
			var ee struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			}
			if json.Unmarshal([]byte(payload), &ee) == nil && ee.Code != "" {
				return false, &APIError{Status: resp.StatusCode, Code: ee.Code, Message: ee.Message}
			}
			return false, &APIError{Status: resp.StatusCode, Code: "SSE", Message: payload}
		case "done":
			result.Answer = answer.String()
			return true, nil
		case "ping", "":
			// 心跳/无事件名：忽略
		}
		return false, nil
	}

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024) // delta 的 data 行可能很长
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event:"):
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			data.WriteString(strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		case line == "":
			done, derr := dispatch()
			if derr != nil {
				if answer.Len() > 0 {
					return finishPartial(derr) // 已产出半截答案：一并返回供调用方参考
				}
				return nil, derr
			}
			if done {
				return result, nil
			}
		}
	}
	// 流 EOF：冲刷最后一个事件（服务端异常断开时可能没有 done）
	done, derr := dispatch()
	if derr != nil {
		if answer.Len() > 0 {
			return finishPartial(derr)
		}
		return nil, derr
	}
	if !done {
		// 超时/取消判断：rctx.Err() 覆盖 WithTimeout 到期（含 http client timer 与 context 双重路径，P3-6）
		cause := ctx.Err()
		if cause == nil {
			cause = rctx.Err()
		}
		if cause == nil {
			cause = sc.Err()
		}
		if sawDelta || answer.Len() > 0 {
			if cause == nil {
				cause = fmt.Errorf("问答流在未收到 done 的情况下结束")
			}
			return finishPartial(fmt.Errorf("问答流中断（已返回部分答案，可能不完整）: %w", cause))
		}
		if cause != nil {
			return nil, fmt.Errorf("问答流中断且未收到内容: %w", cause)
		}
	}
	if !sawDelta && len(result.Citations) == 0 && !done {
		return nil, fmt.Errorf("问答流已结束但未收到任何内容")
	}
	result.Answer = answer.String()
	return result, nil
}

// Ask 发起完整 RAG 问答：每次新建会话（残留可见可手动删除，v1 已知取舍）→ 消费 SSE → 拼装答案。
func (c *Client) Ask(ctx context.Context, kbID int64, question string) (*AskResult, error) {
	conv, err := c.CreateConversation(ctx, kbID)
	if err != nil {
		return nil, err
	}
	return c.askViaConversation(ctx, conv.ID, question)
}
