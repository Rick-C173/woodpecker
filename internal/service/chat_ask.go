// 本文件由 chat.go 拆分（阶段四-11）：问答 SSE 编排（FR-07）主题。
package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"woodpecker/internal/llm"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// persistTimeout 落库超时：客户端断开后 ctx 已取消，落库必须脱离该取消信号（P0-2）。
const persistTimeout = 5 * time.Second

// Ask 提问（FR-07）：返回事件通道（delta* → citations? → done；异常 error；ctx 取消=停止生成）。
// 调用返回即完成校验与 user 消息落库；SSE 流式与 assistant 落库在后台进行。
func (s *ChatService) Ask(ctx context.Context, convID, userID int64, isAdmin bool, content string) (<-chan ChatEvent, error) {
	return s.AskWithModel(ctx, convID, userID, isAdmin, content, nil)
}

// AskWithModel 提问并显式选择对话模型（modelEntryID 为空 = 全局默认）。
// 显式模型在落库前校验，非法选择直接返回业务错误（不产生提问消息）。
func (s *ChatService) AskWithModel(ctx context.Context, convID, userID int64, isAdmin bool, content string, modelEntryID *int64) (<-chan ChatEvent, error) {
	c, err := s.canAccess(ctx, convID, userID, isAdmin)
	if err != nil {
		return nil, err
	}
	if c.UserID != userID {
		return nil, NewServiceError(CodeNotFound, "会话不存在")
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, NewServiceError(CodeValidation, "提问内容不能为空")
	}
	if utf8.RuneCountInString(content) > chatMaxContentLen {
		return nil, NewServiceError(CodeValidation, "提问不超过 4000 字符")
	}
	var cfg *llm.ResolvedConfig
	if modelEntryID != nil && *modelEntryID > 0 {
		resolved, rerr := s.resolveChatConfig(ctx, userID, modelEntryID, nil)
		if rerr != nil {
			return nil, rerr
		}
		cfg = &resolved
	}

	// user 消息先落库（提问已发生；停止生成也保留提问）
	now := s.now()
	msg := &model.Message{
		ConversationID: convID, Role: model.MsgRoleUser, Content: content, CreatedAt: now,
	}
	if err := s.store.CreateMessage(ctx, msg); err != nil {
		return nil, err
	}
	// 会话标题缺省取首条提问摘要（FR-09）
	if c.Title == nil {
		title := truncateRunes(content, titleMaxRunes)
		c.Title = &title
	}
	c.UpdatedAt = now
	if err := s.store.SaveConversation(ctx, c); err != nil {
		return nil, err
	}
	return s.askCore(ctx, c, userID, content, 0, cfg, nil), nil
}

// Regenerate 重新生成（FR-07 例外）：替换指定回答内容（保留原提问）。
func (s *ChatService) Regenerate(ctx context.Context, messageID, userID int64, isAdmin bool) (<-chan ChatEvent, error) {
	return s.RegenerateWithModel(ctx, messageID, userID, isAdmin, nil)
}

// RegenerateWithModel 重新生成并可选指定模型；未指定时优先沿用原回答记录的模型。
func (s *ChatService) RegenerateWithModel(ctx context.Context, messageID, userID int64, isAdmin bool, modelEntryID *int64) (<-chan ChatEvent, error) {
	m, err := s.store.GetMessageByID(ctx, messageID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "消息不存在")
		}
		return nil, err
	}
	if m.Role != model.MsgRoleAssistant {
		return nil, NewServiceError(CodeValidation, "仅回答消息可重新生成")
	}
	c, err := s.canAccess(ctx, m.ConversationID, userID, isAdmin)
	if err != nil {
		return nil, err
	}
	if c.UserID != userID {
		return nil, NewServiceError(CodeNotFound, "会话不存在")
	}
	question, err := s.questionBeforeMessage(ctx, m.ConversationID, messageID)
	if err != nil {
		return nil, err
	}
	var cfg *llm.ResolvedConfig
	if modelEntryID != nil && *modelEntryID > 0 {
		resolved, rerr := s.resolveChatConfig(ctx, userID, modelEntryID, nil)
		if rerr != nil {
			return nil, rerr
		}
		cfg = &resolved
	}
	return s.askCore(ctx, c, userID, question, messageID, cfg, m.ModelEntryID), nil
}

// Continue 继续生成（P2-A）：对 interrupted=true 的回答，从中断处续写并更新同一条消息。
// 不做 SSE 字节级续传（服务端无 delta 日志）；只支持「基于已落库半截回答继续生成」。
func (s *ChatService) Continue(ctx context.Context, messageID, userID int64, isAdmin bool) (<-chan ChatEvent, error) {
	return s.ContinueWithModel(ctx, messageID, userID, isAdmin, nil)
}

// ContinueWithModel 继续生成并可选指定模型；未指定时优先沿用原回答记录的模型。
func (s *ChatService) ContinueWithModel(ctx context.Context, messageID, userID int64, isAdmin bool, modelEntryID *int64) (<-chan ChatEvent, error) {
	m, err := s.store.GetMessageByID(ctx, messageID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "消息不存在")
		}
		return nil, err
	}
	if m.Role != model.MsgRoleAssistant {
		return nil, NewServiceError(CodeValidation, "仅回答消息可继续生成")
	}
	if !m.Interrupted {
		return nil, NewServiceError(CodeValidation, "该回答未中断，无需继续生成")
	}
	c, err := s.canAccess(ctx, m.ConversationID, userID, isAdmin)
	if err != nil {
		return nil, err
	}
	if c.UserID != userID {
		return nil, NewServiceError(CodeNotFound, "会话不存在")
	}
	question, err := s.questionBeforeMessage(ctx, m.ConversationID, messageID)
	if err != nil {
		return nil, err
	}
	var cfg *llm.ResolvedConfig
	if modelEntryID != nil && *modelEntryID > 0 {
		resolved, rerr := s.resolveChatConfig(ctx, userID, modelEntryID, nil)
		if rerr != nil {
			return nil, rerr
		}
		cfg = &resolved
	}
	claimed, err := s.store.ClaimMessageForContinuation(ctx, messageID, s.continuingTimeoutMinutes)
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, NewServiceError(CodeValidation, "该回答正在继续生成，请稍后重试")
	}
	return s.continueCore(ctx, c, userID, question, m, cfg, m.ModelEntryID), nil
}

// questionBeforeMessage 取某条回答之前最近一条 user 消息作为原提问。
func (s *ChatService) questionBeforeMessage(ctx context.Context, convID, messageID int64) (string, error) {
	history, err := s.store.LastMessages(ctx, convID, chatHistoryTurns+2)
	if err != nil {
		return "", err
	}
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].ID == messageID {
			continue // 跳过回答本身
		}
		if history[i].Role == model.MsgRoleUser {
			return history[i].Content, nil
		}
	}
	return "", NewServiceError(CodeValidation, "未找到原提问")
}

// continueCore 续写编排：检索 → 续写 prompt → 流式生成 → 合并落库（同一条消息）。
// 任何失败/断连都保留已生成部分并保持 interrupted=true，可再次继续。
func (s *ChatService) continueCore(
	ctx context.Context, c *model.Conversation, userID int64, question string, m *model.Message,
	cfg *llm.ResolvedConfig, recordedModelID *int64,
) <-chan ChatEvent {
	ch := make(chan ChatEvent, 16)
	go func() {
		defer close(ch)
		emit := func(e ChatEvent) bool {
			select {
			case ch <- e:
				return true
			case <-ctx.Done():
				return false
			}
		}

		// 落库/释放使用独立的短超时 ctx，且必须在真正写库时创建：
		// 不能在检索和流式生成之前创建，否则长回答结束后 5s 预算早已耗尽。
		finalized := false
		release := func() {
			rctx, rcancel := context.WithTimeout(context.WithoutCancel(ctx), persistTimeout)
			defer rcancel()
			_ = s.store.ReleaseContinuation(rctx, m.ID)
		}
		defer func() {
			if !finalized {
				release()
			}
		}()
		// 长回答可能超过占位超时：生成期间周期续心跳，避免被其他请求误抢占。
		stopHeartbeat := make(chan struct{})
		go func() {
			interval := 5 * time.Minute
			if s.continuingTimeoutMinutes > 0 {
				interval = time.Duration(s.continuingTimeoutMinutes) * time.Minute / 3
				if interval < 30*time.Second {
					interval = 30 * time.Second
				}
			}
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					hctx, hcancel := context.WithTimeout(context.WithoutCancel(ctx), persistTimeout)
					_ = s.store.HeartbeatContinuation(hctx, m.ID)
					hcancel()
				case <-stopHeartbeat:
					return
				}
			}
		}()
		defer close(stopHeartbeat)

		if cfg == nil {
			resolved, rerr := s.resolveChatConfig(ctx, userID, nil, recordedModelID)
			if rerr != nil {
				emit(ChatEvent{Type: "error", Code: codeOfModel(rerr), Message: rerr.Error()})
				return
			}
			cfg = &resolved
		}
		curCfg := *cfg

		var hits []SearchItem
		if s.search != nil {
			h, serr := s.search.SearchTopN(ctx, c.KBID, question, chatTopN)
			if serr != nil {
				emit(ChatEvent{Type: "error", Code: retrievalErrorCode(serr), Message: "检索服务暂时不可用：" + serr.Error()})
				return
			}
			hits = h
		}

		history, _ := s.store.LastMessages(ctx, c.ID, chatHistoryTurns+2)
		sys := buildChatContinueSystem(hits)
		prompt, truncated := buildChatContinuePromptBudgeted(historyLines(history, m.ID), question, m.Content)
		if truncated {
			slog.Warn("续写 prompt 超出预算，已裁剪历史/回答尾部", "conversation_id", c.ID,
				"message_id", m.ID, "budget_runes", promptBudgetRunes, "prompt_version", chatContinuationPromptVersion)
		}

		stream, serr := s.streamer.ChatStream(ctx, curCfg, llm.ChatRequest{System: sys, Prompt: prompt})
		if serr != nil {
			emit(ChatEvent{Type: "error", Code: "LLM_001", Message: serr.Error()})
			return
		}
		var sb strings.Builder
		generated := false
		var streamErr error
		for delta := range stream {
			if delta.Err != nil {
				streamErr = delta.Err
				break
			}
			sb.WriteString(delta.Content)
			generated = true
			if !emit(ChatEvent{Type: "delta", Content: delta.Content}) {
				break // 客户端断开：保留半截续写，interrupted=true
			}
		}
		if streamErr != nil {
			slog.Warn("模型流中断（续写）", "conversation_id", c.ID, "err", streamErr)
			if strings.TrimSpace(sb.String()) == "" {
				// 一个字都没续出来：不改写原消息，释放 continuing 占位即可再次重试。
				emit(ChatEvent{Type: "error", Code: "LLM_001", Message: streamErr.Error()})
				return
			}
		}

		continuation := strings.TrimLeft(sb.String(), " \t\r\n")
		if !generated && ctx.Err() == nil {
			emit(ChatEvent{Type: "error", Code: "LLM_002", Message: "模型服务无有效响应"})
			return
		}
		combined := m.Content + continuation
		if strings.TrimSpace(continuation) == "" {
			combined = m.Content
		}
		if strings.TrimSpace(combined) == "" {
			combined = "（未生成内容）"
		}
		cites := citationsOf(combined, hits)
		promptTokens := utf8.RuneCountInString(prompt) + utf8.RuneCountInString(sys)
		completionTokens := utf8.RuneCountInString(combined)
		interrupted := ctx.Err() != nil || streamErr != nil || strings.TrimSpace(continuation) == ""

		m.Content = combined
		m.Interrupted = interrupted
		m.Continuing = false
		m.ContinuingAt = nil // 完整 SaveMessage 也必须清空心跳时间（D9）
		m.PromptTokens = &promptTokens
		m.CompletionTokens = &completionTokens
		m.ModelEntryID = modelEntryID(curCfg)
		pv := chatContinuationPromptVersion
		m.PromptVersion = &pv
		persistCtx, cancelPersist := context.WithTimeout(context.WithoutCancel(ctx), persistTimeout)
		gerr := s.store.SaveMessage(persistCtx, m)
		if gerr == nil {
			gerr = s.store.ReplaceCitations(persistCtx, m.ID, citationModels(m.ID, cites))
		}
		cancelPersist()
		if gerr != nil {
			emit(ChatEvent{Type: "error", Code: "INTERNAL", Message: gerr.Error()})
			return
		}
		finalized = true
		if streamErr != nil {
			// 先完成落库再发 error：前端收到 message_id 后立即刷新，不会读到保存前的旧内容。
			emit(ChatEvent{Type: "error", Code: "LLM_001", Message: streamErr.Error(), MessageID: m.ID})
			return
		}
		if len(cites) > 0 {
			emit(ChatEvent{Type: "citations", Items: cites})
		}
		emit(ChatEvent{Type: "done", MessageID: m.ID, PromptTokens: promptTokens, CompletionTokens: completionTokens})
	}()
	return ch
}

// askCore 问答编排核心（SSE 事件流后台推进）。
// replaceMsgID > 0 表示重新生成：更新该消息而非新建。
func (s *ChatService) askCore(
	ctx context.Context, c *model.Conversation, userID int64, question string, replaceMsgID int64,
	cfg *llm.ResolvedConfig, recordedModelID *int64,
) <-chan ChatEvent {
	ch := make(chan ChatEvent, 16)
	go func() {
		defer close(ch)
		emit := func(e ChatEvent) bool {
			select {
			case ch <- e:
				return true
			case <-ctx.Done():
				return false
			}
		}

		// 对话模型：显式选择 > 原回答记录 > 全局默认（缺省 → MODEL_001）
		if cfg == nil {
			resolved, rerr := s.resolveChatConfig(ctx, userID, nil, recordedModelID)
			if rerr != nil {
				emit(ChatEvent{Type: "error", Code: codeOfModel(rerr), Message: rerr.Error()})
				return
			}
			cfg = &resolved
		}
		curCfg := *cfg

		// 多轮上下文（最近 N 条；重新生成时排除被替换的旧回答）：先取历史，检索与提示词组装共用。
		history, _ := s.store.LastMessages(ctx, c.ID, chatHistoryTurns+2)

		// 检索 Top-5 引用（PRD R5）。基础设施失败（embedding 未配置/模型不可达/DB 错误）
		// 显式报错终止本次回答（阶段一可观测性：不再静默无引用直答）。零命中（库内无相关内容）
		// 直接给固定回答，不再调用模型（见下方 noRetrievalAnswer）。
		// 带上最近几轮问答：追问先改写成独立问题再检索（改写器支持且已启用时生效）。
		var hits []SearchItem
		if s.search != nil {
			var h []SearchItem
			var serr error
			if cs, ok := s.search.(ChatContextSearcher); ok {
				h, serr = cs.SearchTopNWithHistory(ctx, c.KBID, question, chatTurns(history, replaceMsgID), chatTopN)
			} else {
				h, serr = s.search.SearchTopN(ctx, c.KBID, question, chatTopN)
			}
			if serr != nil {
				emit(ChatEvent{Type: "error", Code: retrievalErrorCode(serr), Message: "检索服务暂时不可用：" + serr.Error()})
				return
			}
			hits = h
		}

		// persist 落库并发送引用 / done 事件；落库失败时已发 error 事件，调用方直接结束。
		// done 时才写库（API设计.md §4）；中断标记 interrupted。
		// 客户端断开后入参 ctx 已被取消，若沿用同一个 ctx 落库，database/sql 会立即返回
		// context canceled，「已生成部分保留 + interrupted=true」就永远不成立（P0-2）。
		// 故落库走脱离取消信号的 persistCtx（保留 ctx 的 value/trace，仅去掉取消与超时）。
		persist := func(answer string, cites []CitationItem, promptTokens, completionTokens int, interrupted, notifyDone bool) int64 {
			persistCtx, cancelPersist := context.WithTimeout(context.WithoutCancel(ctx), persistTimeout)
			defer cancelPersist()
			now := s.now()
			pv := chatPromptVersion // prompt 模板版本溯源（messages.prompt_version，阶段二）
			var savedMsgID int64
			if replaceMsgID > 0 {
				m, gerr := s.store.GetMessageByID(persistCtx, replaceMsgID)
				if gerr != nil {
					emit(ChatEvent{Type: "error", Code: "INTERNAL", Message: gerr.Error()})
					return 0
				}
				m.Content = answer
				m.Interrupted = interrupted
				m.PromptTokens = &promptTokens
				m.CompletionTokens = &completionTokens
				m.ModelEntryID = modelEntryID(curCfg)
				m.PromptVersion = &pv
				if gerr := s.store.SaveMessage(persistCtx, m); gerr != nil {
					emit(ChatEvent{Type: "error", Code: "INTERNAL", Message: gerr.Error()})
					return 0
				}
				if gerr := s.store.ReplaceCitations(persistCtx, replaceMsgID, citationModels(replaceMsgID, cites)); gerr != nil {
					emit(ChatEvent{Type: "error", Code: "INTERNAL", Message: gerr.Error()})
					return 0
				}
				savedMsgID = replaceMsgID
			} else {
				m := &model.Message{
					ConversationID: c.ID, Role: model.MsgRoleAssistant, Content: answer,
					Interrupted: interrupted, PromptTokens: &promptTokens, CompletionTokens: &completionTokens,
					ModelEntryID: modelEntryID(curCfg), PromptVersion: &pv, CreatedAt: now,
				}
				if gerr := s.store.CreateMessage(persistCtx, m); gerr != nil {
					emit(ChatEvent{Type: "error", Code: "INTERNAL", Message: gerr.Error()})
					return 0
				}
				if gerr := s.store.ReplaceCitations(persistCtx, m.ID, citationModels(m.ID, cites)); gerr != nil {
					emit(ChatEvent{Type: "error", Code: "INTERNAL", Message: gerr.Error()})
					return 0
				}
				savedMsgID = m.ID
			}
			if notifyDone {
				if len(cites) > 0 {
					emit(ChatEvent{Type: "citations", Items: cites})
				}
				emit(ChatEvent{Type: "done", MessageID: savedMsgID, PromptTokens: promptTokens, CompletionTokens: completionTokens})
			}
			return savedMsgID
		}

		// 检索零命中：知识库里没有可作依据的内容，直接给固定回答——省一次模型调用，
		// 也不会被提示词质量左右。阈值按模型校准（params.min_similarity / min_relevance）后
		// 这个状态才真正会出现。
		if s.search != nil && len(hits) == 0 {
			emit(ChatEvent{Type: "delta", Content: noRetrievalAnswer})
			persist(noRetrievalAnswer, nil, 0, utf8.RuneCountInString(noRetrievalAnswer), ctx.Err() != nil, true)
			return
		}

		// 提示词组装：资料与提问必保，token 超预算时从最旧丢弃历史行（prompt.go buildChatPromptBudgeted）。
		sys := buildChatSystem(hits)
		prompt, truncated := buildChatPromptBudgeted(historyLines(history, replaceMsgID), question)
		if truncated {
			slog.Warn("prompt 超出预算，已从最旧丢弃历史", "conversation_id", c.ID,
				"budget_runes", promptBudgetRunes, "prompt_version", chatPromptVersion)
		}

		// 生成回答（引用编号越界时重试一次，FR-07 输出校验）
		var answer string
		for attempt := 0; attempt < chatMaxAttempts; attempt++ {
			if attempt > 0 {
				// 重新生成：先让前端清空已展示的上一版增量。前端是纯追加，
				// 不清空时用户看到两份答案拼接，结束时再闪成最终版。
				if !emit(ChatEvent{Type: "reset"}) {
					return
				}
			}
			stream, serr := s.streamer.ChatStream(ctx, curCfg, llm.ChatRequest{System: sys, Prompt: prompt})
			if serr != nil {
				emit(ChatEvent{Type: "error", Code: "LLM_001", Message: serr.Error()})
				return
			}
			var sb strings.Builder
			generated := false
			var streamErr error
			for delta := range stream {
				if delta.Err != nil {
					streamErr = delta.Err // 上游中断：已生成的照常保留，另发 error 事件
					break
				}
				sb.WriteString(delta.Content)
				generated = true
				if !emit(ChatEvent{Type: "delta", Content: delta.Content}) {
					break // 客户端断开：中断生成，走下方落库（保留已生成部分）
				}
			}
			if streamErr != nil {
				// 与「停止生成」一致：已产出的非空部分必须落库并标记 interrupted。
				// error 帧携带 message_id，前端据此转 interrupted 并刷新权威历史；
				// 空文本不保存，重新生成时也就不会覆盖上一版可用回答（Q5=A）。
				partial := strings.TrimSpace(sb.String())
				slog.Warn("模型流中断", "conversation_id", c.ID, "generated_runes", utf8.RuneCountInString(partial), "err", streamErr)
				var savedID int64
				if partial != "" {
					promptTokens := utf8.RuneCountInString(prompt) + utf8.RuneCountInString(sys)
					savedID = persist(partial, citationsOf(partial, hits), promptTokens,
						utf8.RuneCountInString(partial), true, false)
				}
				if savedID > 0 || partial == "" {
					emit(ChatEvent{Type: "error", Code: "LLM_001", Message: streamErr.Error(), MessageID: savedID})
				}
				return
			}
			if !generated && ctx.Err() == nil {
				emit(ChatEvent{Type: "error", Code: "LLM_002", Message: "模型服务无有效响应"})
				return
			}
			answer = strings.TrimSpace(sb.String())
			if answer == "" {
				answer = "（未生成内容）"
			}
			if ctx.Err() != nil || attempt == chatMaxAttempts-1 || !hasOutOfBoundsCitation(answer, len(hits)) {
				break
			}
			// 回答引用了超出资料范围的编号 → 重新生成一次
		}

		// 引用事件：只发回答里真正标注过的 [n]（审计 P1-16）。
		// 回答未引用任何命中（含「未找到足够依据」自述）→ cites 为空 → 不发明细帧；
		// 落库与 SSE 使用同一份 cites，避免「库里 5 条、前端 1 条」的不一致。
		persist(answer, citationsOf(answer, hits),
			utf8.RuneCountInString(prompt)+utf8.RuneCountInString(sys), utf8.RuneCountInString(answer),
			ctx.Err() != nil, true)
	}()
	return ch
}

// noRetrievalAnswer 检索零命中时的固定回答。
const noRetrievalAnswer = "知识库中没有找到与这个问题相关的内容。请换个说法再试，或确认相关文档已经上传并完成索引。"

// ---- prompt 组装已拆至 prompt.go（阶段二：预算裁剪 + 版本化） ----

// codeOfModel 模型配置错误码映射（MODEL_001 等透传，其余 LLM_001）。
func codeOfModel(err error) string {
	var se *ServiceError
	if errors.As(err, &se) {
		return se.Code
	}
	return "LLM_001"
}

// retrievalErrorCode 检索失败的事件错误码：业务错误（如 MODEL_001 缺默认条目）原样透传，
// 其余（DB 错误、非业务封装错误）统一归 RETRIEVAL_001。
func retrievalErrorCode(err error) string {
	var se *ServiceError
	if errors.As(err, &se) {
		return se.Code
	}
	return CodeRetrievalUnavailable
}

// modelEntryID 从配置提取默认条目 ID（溯源 messages.model_entry_id）。
func modelEntryID(cfg llm.ResolvedConfig) *int64 {
	if cfg.EntryID == 0 {
		return nil
	}
	id := cfg.EntryID
	return &id
}
