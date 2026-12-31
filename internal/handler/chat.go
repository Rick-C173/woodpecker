package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"woodpecker/internal/httpx"
	"woodpecker/internal/middleware"
	"woodpecker/internal/service"
)

// ChatHandler 会话与问答（md/API设计.md）。
type ChatHandler struct{ svc *service.ChatService }

func NewChatHandler(svc *service.ChatService) *ChatHandler {
	return &ChatHandler{svc: svc}
}

// convID 解析路径参数（非法返回 0）。
func convID(c *gin.Context) int64 {
	id, _ := strconv.ParseInt(c.Param("c"), 10, 64)
	return id
}

// ListConversations GET /api/v1/kbs/{kb}/conversations（成员，仅我的）
//
//	@Summary	我的会话列表
//	@Description	我在该知识库下的会话列表（仅自己的，不含他人），按最近活跃排序。返回 {items:[...]}，不分页（会话数规模小）。
//	@Description
//	@Description	权限：库成员（直接/组授权）或全员可见库的 org 访客；仅返回自己的会话。
//	@Tags		conversations
//	@Produce	json
//	@Success	200	{object}	object{items=[]service.ConversationItem}
//	@Param	kb	path	integer	true	"知识库 ID"
//	@Failure	401	{object}	httpx.ErrorBody	"未登录 / token 失效（AUTH_004）/ 账号被禁用（AUTH_003）"
//	@Router		/api/v1/kbs/{kb}/conversations [get]
func (h *ChatHandler) ListConversations(c *gin.Context) {
	items, err := h.svc.ListMine(c.Request.Context(), middleware.KBID(c), middleware.UserID(c))
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"items": items})
}

// ListRecent GET /api/v1/conversations（跨库最近会话）
//
//	@Summary	我的最近会话（跨知识库）
//	@Description	当前用户跨知识库的最近会话，按最近活跃倒序；limit 缺省 10、最大 50。
//	@Description
//	@Description	非管理员仅返回仍可访问的库（成员，或全员可见库）；管理员不限制。
//	@Tags		conversations
//	@Produce	json
//	@Success	200	{object}	object{items=[]service.RecentConversationItem}
//	@Param		limit	query	integer	false	"返回条数（默认 10，最大 50）"
//	@Failure	401	{object}	httpx.ErrorBody	"未登录 / token 失效（AUTH_004）/ 账号被禁用（AUTH_003）"
//	@Router		/api/v1/conversations [get]
func (h *ChatHandler) ListRecent(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	items, err := h.svc.ListRecent(c.Request.Context(), middleware.UserID(c), middleware.IsAdmin(c), limit)
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"items": items})
}

// CreateConversation POST /api/v1/kbs/{kb}/conversations（成员）
//
//	@Summary	新建会话
//	@Description	在该知识库下新建空会话，返回会话条目。标题默认为「新会话」，首条提问后自动改为提问摘要（≤50 字）。
//	@Description
//	@Description	权限：库成员（直接/组授权）或全员可见库的 org 访客；新会话归当前用户所有。
//	@Tags		conversations
//	@Produce	json
//	@Success	201	{object}	service.ConversationItem
//	@Param	kb	path	integer	true	"知识库 ID"
//	@Failure	401	{object}	httpx.ErrorBody	"未登录 / token 失效（AUTH_004）/ 账号被禁用（AUTH_003）"
//	@Router		/api/v1/kbs/{kb}/conversations [post]
func (h *ChatHandler) CreateConversation(c *gin.Context) {
	item, err := h.svc.CreateConversation(c.Request.Context(), middleware.KBID(c), middleware.UserID(c))
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.Created(c, item)
}

// GetConversation GET /api/v1/conversations/{c}（所属用户/管理员）
//
//	@Summary	消息历史（含引用与我的反馈）
//	@Description	会话详情：基础信息 + 全部消息（含每条回答的 citations 引用与我（当前请求者）的 feedback 点踩）。
//	@Description
//	@Description	访问规则：先校验会话所属知识库的访问资格（直接/组授权成员；全员可见库的非成员按 org 访客放行；无资格 → 404，不泄露存在性），再校验会话所属用户（他人会话 → 404）；管理员可读取任意会话。授权撤销或库转私有后立即失去历史会话访问。
//	@Description
//	@Description	权限：会话所属用户或管理员。
//	@Tags conversations
//	@Produce	json
//	@Success	200	{object}	service.ConversationDetail
//	@Param	c	path	integer	true	"会话 ID"
//	@Failure	404	{object}	httpx.ErrorBody	"会话不存在 / 非所属用户且非管理员 / 非库成员（统一 404，不泄露存在性）"
//	@Failure	401	{object}	httpx.ErrorBody	"未登录 / token 失效（AUTH_004）/ 账号被禁用（AUTH_003）"
//	@Router		/api/v1/conversations/{c} [get]
func (h *ChatHandler) GetConversation(c *gin.Context) {
	detail, err := h.svc.Get(c.Request.Context(), convID(c), middleware.UserID(c), middleware.IsAdmin(c))
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, detail)
}

// renameConversationReq 重命名会话请求体。
type renameConversationReq struct {
	Title string `json:"title" binding:"required"` // 新标题
}

// RenameConversation PATCH /api/v1/conversations/{c}（所属用户）
//
//	@Summary	重命名会话
//	@Description	重命名会话。字段缺省不修改；title 必填。
//	@Description
//	@Description	权限：仅会话所属用户；管理员可读取任意会话，但不能重命名他人会话。
//	@Tags		conversations
//	@Accept		json
//	@Produce	json
//	@Param		body	body	renameConversationReq	true	"新标题"
//	@Success	200	{object}	object{message=string}
//	@Param	c	path	integer	true	"会话 ID"
//	@Failure	422	{object}	httpx.ErrorBody	"title 为空（VALIDATION_FAILED）"
//	@Failure	404	{object}	httpx.ErrorBody	"会话不存在或无权访问"
//	@Failure	401	{object}	httpx.ErrorBody	"未登录 / token 失效（AUTH_004）/ 账号被禁用（AUTH_003）"
//	@Router		/api/v1/conversations/{c} [patch]
func (h *ChatHandler) RenameConversation(c *gin.Context) {
	var req renameConversationReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "title 不能为空")
		return
	}
	if err := h.svc.Rename(c.Request.Context(), convID(c), middleware.UserID(c), middleware.IsAdmin(c), req.Title); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"message": "已重命名"})
}

// DeleteConversation DELETE /api/v1/conversations/{c}（所属用户；反馈级联删）
//
//	@Summary	删除会话
//	@Description	删除会话及其全部消息，反馈记录级联删除。
//	@Description
//	@Description	权限：仅会话所属用户；管理员可读取任意会话，但不能删除或重命名他人会话。
//	@Tags		conversations
//	@Produce	json
//	@Success	200	{object}	object{message=string}
//	@Param	c	path	integer	true	"会话 ID"
//	@Failure	404	{object}	httpx.ErrorBody	"会话不存在或无权访问"
//	@Failure	401	{object}	httpx.ErrorBody	"未登录 / token 失效（AUTH_004）/ 账号被禁用（AUTH_003）"
//	@Router		/api/v1/conversations/{c} [delete]
func (h *ChatHandler) DeleteConversation(c *gin.Context) {
	if err := h.svc.Delete(c.Request.Context(), convID(c), middleware.UserID(c), middleware.IsAdmin(c)); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"message": "已删除"})
}

// Ask POST /api/v1/conversations/{c}/messages（所属用户，问答限流 10 req/min）：SSE 响应。
//
//	@Summary	提问（SSE 流式回答 + 引用）
//	@Description	提问（SSE 流式回答）。Content-Type: text/event-stream。
//	@Description
//	@Description	事件流顺序：delta*（回答增量，多次）→ citations?（引用列表，仅当回答中出现 [n] 标注且引用有效时发一次）→ done（结束）。异常时发 error 终止；每 15s 发 ping 心跳防代理断连。
//	@Description
//	@Description	citations 规则：只包含回答正文里真正标注过的资料，seq 按「回答中首次出现顺序」从 1 重新编号；检索命中但回答未引用的一律不发、不落库。依据不足时正常输出说明文字，不发 citations 直接 done。
//	@Description
//	@Description	停止生成 = 客户端断开连接；已生成的部分照常落库（role=assistant，标记 interrupted）。
//	@Description	上游中途报错且已有非空文本时同样落库为 interrupted，随后 error 帧携带可选 message_id（前端据此刷新权威历史）；零文本不落库、不覆盖重新生成前的旧回答。
//	@Description
//	@Description	流式期间消息不落库，done 时才写库（含 tokens 与 citations）。
//	@Description
//	@Description	权限：会话所属用户（管理员可代任意会话提问）；问答限流 10 req/min/用户 → 429 RATE_LIMITED。
//	@Tags conversations
//	@Accept json
//	@Produce	text/event-stream
//	@Param	c	path	integer	true	"会话 ID"
//	@Param	body	body	object{content=string,model_entry_id=integer}	true	"提问内容（≤4000 字符）与可选对话模型条目 ID"
//	@Success	200	{string}	string	"SSE 事件流：delta*（回答增量）→ citations?（引用，仅回答中实际标注 [n] 时）→ done（message_id/prompt_tokens/completion_tokens）；异常 error；每 15s 心跳 ping；停止生成=客户端断开"
//	@Failure	422	{object}	httpx.ErrorBody	"content 为空或超长（VALIDATION_FAILED）"
//	@Failure	404	{object}	httpx.ErrorBody	"会话不存在或无权访问"
//	@Failure	429	{object}	httpx.ErrorBody	"问答限流 10 req/min/用户（RATE_LIMITED）"
//	@Failure	401	{object}	httpx.ErrorBody	"未登录 / token 失效（AUTH_004）/ 账号被禁用（AUTH_003）"
//	@Router		/api/v1/conversations/{c}/messages [post]
func (h *ChatHandler) Ask(c *gin.Context) {
	var req struct {
		Content      string `json:"content" binding:"required"`
		ModelEntryID *int64 `json:"model_entry_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "提问内容不能为空")
		return
	}
	events, err := h.svc.AskWithModel(
		c.Request.Context(), convID(c), middleware.UserID(c), middleware.IsAdmin(c),
		req.Content, req.ModelEntryID,
	)
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	writeSSE(c, events)
}

// Regenerate POST /api/v1/messages/{m}/regenerate（所属用户）：SSE；替换该回答内容。
//
//	@Summary	重新生成（SSE）
//	@Description	重新生成指定回答（SSE 流，事件协议同提问接口）。成功后**替换**该条 assistant 消息内容与引用，原回答不保留版本。
//	@Description
//	@Description	权限：会话所属用户；同样受问答限流 10 req/min → 429。
//	@Tags messages
//	@Produce	text/event-stream
//	@Param	m	path	integer	true	"回答消息 ID（须为 assistant 消息）"
//	@Param	body	body	object{model_entry_id=integer}	false	"可选：本次重新生成使用的对话模型条目 ID"
//	@Success	200	{string}	string	"SSE 事件流：协议同提问接口；成功后替换该回答内容与引用"
//	@Failure	404	{object}	httpx.ErrorBody	"消息不存在或无权访问"
//	@Failure	429	{object}	httpx.ErrorBody	"问答限流（RATE_LIMITED）"
//	@Failure	401	{object}	httpx.ErrorBody	"未登录 / token 失效（AUTH_004）/ 账号被禁用（AUTH_003）"
//	@Router		/api/v1/messages/{m}/regenerate [post]
func (h *ChatHandler) Regenerate(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("m"), 10, 64)
	modelID, ok := optionalModelEntryID(c)
	if !ok {
		httpx.Fail(c, httpx.CodeValidation, "model_entry_id 非法")
		return
	}
	events, err := h.svc.RegenerateWithModel(
		c.Request.Context(), id, middleware.UserID(c), middleware.IsAdmin(c), modelID,
	)
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	writeSSE(c, events)
}

// Continue POST /api/v1/messages/{m}/continue（所属用户）：SSE；从中断处续写同一条回答。
//
//	@Summary	继续生成（SSE）
//	@Description	对 `interrupted=true` 的回答继续生成：SSE 事件协议同提问接口，服务端把续写内容追加到原回答并更新同一条消息（不新建重复消息）。
//	@Description
//	@Description	仅支持「基于已落库半截回答继续生成」，不做字节级断点续传；并发重复请求返回 422（该回答正在继续生成）。
//	@Description
//	@Description	权限：会话所属用户；同样受问答限流 10 req/min → 429。
//	@Tags		messages
//	@Produce	text/event-stream
//	@Param		m	path	integer	true	"回答消息 ID（须为 assistant 且 interrupted=true）"
//	@Param		body	body	object{model_entry_id=integer}	false	"可选：本次继续生成使用的对话模型条目 ID"
//	@Success	200	{string}	string	"SSE 事件流：delta* → citations? → done；异常 error"
//	@Failure	404	{object}	httpx.ErrorBody	"消息不存在或无权访问"
//	@Failure	422	{object}	httpx.ErrorBody	"回答未中断 / 正在继续生成（VALIDATION_FAILED）"
//	@Failure	429	{object}	httpx.ErrorBody	"问答限流（RATE_LIMITED）"
//	@Failure	401	{object}	httpx.ErrorBody	"未登录 / token 失效（AUTH_004）/ 账号被禁用（AUTH_003）"
//	@Router		/api/v1/messages/{m}/continue [post]
func (h *ChatHandler) Continue(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("m"), 10, 64)
	modelID, ok := optionalModelEntryID(c)
	if !ok {
		httpx.Fail(c, httpx.CodeValidation, "model_entry_id 非法")
		return
	}
	events, err := h.svc.ContinueWithModel(
		c.Request.Context(), id, middleware.UserID(c), middleware.IsAdmin(c), modelID,
	)
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	writeSSE(c, events)
}

// messageFeedbackReq 点踩反馈请求体。
type messageFeedbackReq struct {
	Reason  int16  `json:"reason" binding:"required"` // 1=答案不相关 2=引用错误 3=内容过时 4=其他
	Comment string `json:"comment"`                   // 补充说明（reason=4 必填）
}

// Feedback POST /api/v1/messages/{m}/feedback（所属用户）：点踩（重复覆盖）。
//
//	@Summary	点踩反馈
//	@Description	对回答点踩。reason: 1=答案不相关 2=引用错误 3=内容过时 4=其他；comment 可选。重复提交覆盖上次反馈（一条回答一人一条反馈）。
//	@Description
//	@Description	权限：会话所属用户。
//	@Tags messages
//	@Accept json
//	@Produce	json
//	@Param		body	body	messageFeedbackReq	true	"点踩原因与补充说明"
//	@Success	200	{object}	object{message=string}
//	@Param	m	path	integer	true	"回答消息 ID"
//	@Failure	422	{object}	httpx.ErrorBody	"reason 缺省或非法（VALIDATION_FAILED）"
//	@Failure	404	{object}	httpx.ErrorBody	"消息不存在或无权访问"
//	@Failure	401	{object}	httpx.ErrorBody	"未登录 / token 失效（AUTH_004）/ 账号被禁用（AUTH_003）"
//	@Router		/api/v1/messages/{m}/feedback [post]
func (h *ChatHandler) Feedback(c *gin.Context) {
	var req messageFeedbackReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "reason 不能为空")
		return
	}
	id, _ := strconv.ParseInt(c.Param("m"), 10, 64)
	if err := h.svc.Feedback(c.Request.Context(), id, middleware.UserID(c), middleware.IsAdmin(c), req.Reason, req.Comment); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"message": "已记录反馈"})
}

// DeleteFeedback DELETE /api/v1/messages/{m}/feedback（所属用户）：撤销点踩。
//
//	@Summary	撤销点踩
//	@Description	撤销自己对某条回答的点踩。未点踩时同样返回成功（幂等）。
//	@Description
//	@Description	权限：会话所属用户。
//	@Tags messages
//	@Produce	json
//	@Success	200	{object}	object{message=string}
//	@Param	m	path	integer	true	"回答消息 ID"
//	@Failure	404	{object}	httpx.ErrorBody	"消息不存在或无权访问"
//	@Failure	401	{object}	httpx.ErrorBody	"未登录 / token 失效（AUTH_004）/ 账号被禁用（AUTH_003）"
//	@Router		/api/v1/messages/{m}/feedback [delete]
func (h *ChatHandler) DeleteFeedback(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("m"), 10, 64)
	if err := h.svc.DeleteFeedback(c.Request.Context(), id, middleware.UserID(c)); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"message": "已撤销"})
}

// optionalModelEntryID 解析 SSE 端点可选的 model_entry_id；无请求体视为未指定。
func optionalModelEntryID(c *gin.Context) (*int64, bool) {
	if c.Request.Body == nil || c.Request.ContentLength <= 0 {
		return nil, true
	}
	var req struct {
		ModelEntryID *int64 `json:"model_entry_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, false
	}
	return req.ModelEntryID, true
}

// writeSSE 按 SSE 协议写出事件流（API设计.md §4）：
// delta* → citations? → done；异常 error；每 15s 心跳 ping；客户端断开即停止。
// 收到终态帧（done/error）后不提前返回，而是读到 events 关闭为止：askCore/continueCore 在 close(events)
// 前的 defer 里才释放会话 Ask 互斥锁与生成占位，提前结束 HTTP 响应会让客户端在锁释放前发起下一轮请求。
func writeSSE(c *gin.Context, events <-chan service.ChatEvent) {
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		httpx.Fail(c, "INTERNAL", "当前连接不支持流式响应")
		return
	}
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.WriteHeader(http.StatusOK)

	// 心跳：每 15s ping（防止代理断连）
	heartbeat := make(chan struct{})
	done := make(chan struct{})
	defer func() { close(done); flusher.Flush() }()
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				select {
				case heartbeat <- struct{}{}:
				case <-done:
					return
				}
			case <-done:
				return
			}
		}
	}()

	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-heartbeat:
			_, _ = fmt.Fprint(c.Writer, "event: ping\ndata: {}\n\n")
			flusher.Flush()
		case e, ok := <-events:
			if !ok {
				return
			}
			writeEvent(c.Writer, e)
			flusher.Flush()
		}
	}
}

// writeEvent 单帧序列化（event 行 + data 行 + 空行结束）。
func writeEvent(w http.ResponseWriter, e service.ChatEvent) {
	switch e.Type {
	case "delta":
		_, _ = fmt.Fprint(w, "event: delta\ndata: ")
		mustWriteJSON(w, map[string]string{"content": e.Content})
	case "reset":
		// 重新生成：清空前端已展示的上一版增量，避免两份答案拼接
		_, _ = fmt.Fprint(w, "event: reset\ndata: {}")
	case "citations":
		_, _ = fmt.Fprint(w, "event: citations\ndata: ")
		mustWriteJSON(w, map[string]any{"items": e.Items})
	case "done":
		_, _ = fmt.Fprint(w, "event: done\ndata: ")
		mustWriteJSON(w, map[string]any{
			"message_id": e.MessageID, "prompt_tokens": e.PromptTokens, "completion_tokens": e.CompletionTokens,
		})
	case "error":
		_, _ = fmt.Fprint(w, "event: error\ndata: ")
		payload := map[string]any{"code": e.Code, "message": e.Message}
		if e.MessageID > 0 {
			payload["message_id"] = e.MessageID
		}
		mustWriteJSON(w, payload)
	}
	_, _ = fmt.Fprint(w, "\n\n")
}

func mustWriteJSON(w http.ResponseWriter, v any) {
	b, _ := json.Marshal(v)
	_, _ = w.Write(b)
}
