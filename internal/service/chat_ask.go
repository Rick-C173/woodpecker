// 本文件由 chat.go 拆分（阶段四-11）：问答 SSE 编排（FR-07）主题。
package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"woodpecker/internal/llm"
	"woodpecker/internal/metrics"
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

	// 同一会话新提问串行推进：assistant 在完成时才插入（id 排序），若允许多个未完成 Ask 并发，
	// 后提问先完成会形成 U1,U2,A2,A1，UserMessageBefore/Regenerate 会把 A1 配到 Q2 上。
	unlockAsk, ok := s.tryLockConversationAsk(convID)
	if !ok {
		return nil, NewServiceError(CodeValidation, "会话上一条提问仍在生成中，请稍后再发送")
	}

	// user 消息先落库（提问已发生；停止生成也保留提问）
	now := s.now()
	msg := &model.Message{
		ConversationID: convID, Role: model.MsgRoleUser, Content: content, CreatedAt: now,
	}
	if err := s.store.CreateMessage(ctx, msg); err != nil {
		unlockAsk()
		return nil, err
	}
	// 会话标题缺省取首条提问摘要（FR-09）
	if c.Title == nil {
		title := truncateRunes(content, titleMaxRunes)
		c.Title = &title
	}
	c.UpdatedAt = now
	if err := s.store.SaveConversation(ctx, c); err != nil {
		unlockAsk()
		return nil, err
	}
	return s.askCore(ctx, c, userID, content, 0, cfg, nil, 0, unlockAsk), nil
}

// Regenerate 重新生成（FR-07 例外）：替换指定回答内容（保留原提问）。
func (s *ChatService) Regenerate(ctx context.Context, messageID, userID int64, isAdmin bool) (<-chan ChatEvent, error) {
	return s.RegenerateWithModel(ctx, messageID, userID, isAdmin, nil)
}

// RegenerateWithModel 重新生成并可选指定模型；未指定时优先沿用原回答记录的模型。
// 与 Continue 共用消息级互斥与代际版本（P2-9）：抢占不到说明已有生成/重生成/续写在跑。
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
	// P1-2：按 id < messageID 精确定位目标回答前的提问（而非最近 10 条里的最后一条 user 消息）。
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
	genVersion, claimed, err := s.store.ClaimMessageForGeneration(ctx, messageID, s.continuingTimeoutMinutes, false)
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, NewServiceError(CodeValidation, "该回答正在生成或续写中，请稍后重试")
	}
	return s.askCore(ctx, c, userID, question, messageID, cfg, m.ModelEntryID, genVersion), nil
}

// Continue 继续生成（P2-A）：对 interrupted=true 的回答，从中断处续写并更新同一条消息。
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
	genVersion, claimed, err := s.store.ClaimMessageForGeneration(ctx, messageID, s.continuingTimeoutMinutes, true)
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, NewServiceError(CodeValidation, "该回答正在继续生成，请稍后重试")
	}
	// 抢占前读取的 m.Content 可能是旧快照（另一轮续写/重生成在抢占前刚提交并释放占位）；
	// 占位已由本请求持有，重新读取当前正文作为续写基底，避免旧内容拼回覆盖新内容。
	fresh, err := s.store.GetMessageByID(ctx, messageID)
	if err != nil {
		_ = s.store.ReleaseGeneration(context.WithoutCancel(ctx), messageID, genVersion)
		return nil, err
	}
	return s.continueCore(ctx, c, userID, question, fresh, cfg, fresh.ModelEntryID, genVersion), nil
}

// questionBeforeMessage 取目标回答 id 之前最近一条 user 消息作为原提问（P1-2）。
func (s *ChatService) questionBeforeMessage(ctx context.Context, convID, messageID int64) (string, error) {
	m, err := s.store.UserMessageBefore(ctx, convID, messageID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return "", NewServiceError(CodeValidation, "未找到原提问")
		}
		return "", err
	}
	return m.Content, nil
}

// startGenerationLease 为已抢占的消息启动周期心跳（防止长生成超过占位超时被别人抢占），
// 返回幂等的收尾函数：close 心跳 goroutine 并等待退出；finalized=false 时按版本释放占位（P2-9）。
func (s *ChatService) startGenerationLease(parent context.Context, messageID, genVersion int64) (stop func(finalized bool)) {
	stopCh := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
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
				hctx, hcancel := context.WithTimeout(context.WithoutCancel(parent), persistTimeout)
				_ = s.store.HeartbeatGeneration(hctx, messageID, genVersion)
				hcancel()
			case <-stopCh:
				return
			}
		}
	}()
	var once sync.Once
	return func(finalized bool) {
		once.Do(func() {
			close(stopCh)
			wg.Wait()
			// 整个「停心跳 + 释放占位」收进 once.Do：提前失败显式释放后，defer 再调用不会重复 Release。
			if !finalized {
				rctx, rcancel := context.WithTimeout(context.WithoutCancel(parent), persistTimeout)
				defer rcancel()
				_ = s.store.ReleaseGeneration(rctx, messageID, genVersion)
			}
		})
	}
}

// tokenCounts 优先使用上游真实 token usage；未提供时回退 rune 粗估（P3-5）。
func tokenCounts(prompt, sys, completion string, usage *llm.TokenUsage) (promptTokens, completionTokens int) {
	if usage != nil && (usage.PromptTokens > 0 || usage.CompletionTokens > 0) {
		return usage.PromptTokens, usage.CompletionTokens
	}
	return utf8.RuneCountInString(prompt) + utf8.RuneCountInString(sys), utf8.RuneCountInString(completion)
}

// continueCore 续写编排：检索 → 续写 prompt → 流式生成 → 合并落库（同一条消息）。
// 任何失败/断连都保留原回答内容，保持 interrupted=true 并释放占位，可再次继续；
// 首 token 前取消或空响应绝不写入占位文案（P2-8）。
func (s *ChatService) continueCore(
	ctx context.Context, c *model.Conversation, userID int64, question string, m *model.Message,
	cfg *llm.ResolvedConfig, recordedModelID *int64, genVersion int64,
) <-chan ChatEvent {
	start := time.Now()
	ch := make(chan ChatEvent, 16)
	go func() {
		defer close(ch)
		// 终态观察挂在 service 内部执行出口（close(ch) 之前完成记录），不依赖 HTTP 侧消费 channel。
		tracker := newQATerminalTracker(ctx, start, metrics.QAOpContinue)
		defer tracker.observe()
		emit := func(e ChatEvent) bool {
			select {
			case ch <- e:
				return true
			case <-ctx.Done():
				return false
			}
		}

		finalized := false
		stopLease := s.startGenerationLease(ctx, m.ID, genVersion)
		defer func() { stopLease(finalized) }()
		// 失败终态 error 帧必须先释放本次占位再发出：客户端收到 error 立即重试不会撞 continuing=1 的 422。
		emitError := func(e ChatEvent) { stopLease(false); emit(e) }

		if cfg == nil {
			resolved, rerr := s.resolveChatConfig(ctx, userID, nil, recordedModelID)
			if rerr != nil {
				tracker.setFailure(codeOfModel(rerr), rerr)
				emitError(ChatEvent{Type: "error", Code: codeOfModel(rerr), Message: rerr.Error()})
				return
			}
			cfg = &resolved
		}
		curCfg := *cfg

		var hits []SearchItem
		if s.search != nil {
			h, serr := s.search.SearchTopN(ctx, c.KBID, question, chatTopN)
			if serr != nil {
				tracker.setFailure(retrievalErrorCode(serr), serr)
				emitError(ChatEvent{Type: "error", Code: retrievalErrorCode(serr), Message: "检索服务暂时不可用：" + serr.Error()})
				return
			}
			hits = h
		}

		// P1-2：续写上下文严格只取目标回答之前的消息，不把后续轮次混入提示词。
		// 稳定资料表：旧引用快照优先保留原 SourceIndex 槽位，新检索按 ChunkID 去重补入剩余槽位；
		// prompt【资料】、续写输出与 citationsOf 共用同一 sources，避免旧 [n] 错绑到新命中或零命中清空旧引用。
		var oldCites []repo.CitationRow
		if rows, lerr := s.store.ListMessages(ctx, c.ID); lerr == nil {
			for _, r := range rows {
				if r.ID == m.ID {
					oldCites = r.Citations
					break
				}
			}
		}
		sources := mergeContinueSources(oldCites, hits)
		history, _ := s.store.LastMessagesBefore(ctx, c.ID, m.ID, chatHistoryTurns+2)
		sys := buildChatContinueSystem(sources)
		prompt, truncated := buildChatContinuePromptBudgeted(historyLines(history, m.ID), question, m.Content, utf8.RuneCountInString(sys))
		if truncated {
			slog.Warn("续写 prompt 超出预算，已裁剪历史/回答尾部", "conversation_id", c.ID,
				"message_id", m.ID, "budget_runes", promptBudgetRunes, "prompt_version", chatContinuationPromptVersion)
		}

		stream, serr := s.streamer.ChatStream(ctx, curCfg, llm.ChatRequest{System: sys, Prompt: prompt})
		if serr != nil {
			tracker.setFailure(streamFailureCode(ctx, serr), serr)
			emitError(ChatEvent{Type: "error", Code: "LLM_001", Message: serr.Error()})
			return
		}
		var sb strings.Builder
		var streamErr error
		var finishReason string
		var usage *llm.TokenUsage
		for delta := range stream {
			if delta.Err != nil {
				streamErr = delta.Err
				break
			}
			if delta.FinishReason != "" {
				finishReason = delta.FinishReason
			}
			if delta.Usage != nil {
				usage = delta.Usage
			}
			if delta.Content != "" {
				sb.WriteString(delta.Content)
				if !emit(ChatEvent{Type: "delta", Content: delta.Content}) {
					break // 客户端断开：若已有续写文本则落库半截，否则保留原文不动
				}
			}
		}

		if strings.TrimSpace(sb.String()) == "" {
			// 一个字都没续出来（含首 token 前停止/断连）：不改写原消息，释放占位即可再次重试（P2-8）。
			slog.Warn("续写未产出内容，保留原消息不动", "conversation_id", c.ID, "message_id", m.ID, "interrupted_err", streamErr, "ctx_err", ctx.Err())
			if streamErr != nil {
				tracker.setFailure(streamFailureCode(ctx, streamErr), streamErr)
			} else {
				tracker.setFailure(codeFromCtx(ctx, metrics.QACodeLLM002), ctx.Err())
			}
			if ctx.Err() == nil {
				if streamErr != nil {
					emitError(ChatEvent{Type: "error", Code: "LLM_001", Message: streamErr.Error()})
				} else {
					emitError(ChatEvent{Type: "error", Code: "LLM_002", Message: "模型服务无有效响应"})
				}
			}
			return
		}
		if streamErr != nil {
			slog.Warn("模型流中断（续写）", "conversation_id", c.ID, "err", streamErr)
		}

		// 原样拼接模型续写（与已发出的 SSE delta 一致）：前导空格/换行/缩进可能是词间空格或代码缩进，不得 TrimLeft。
		continuation := sb.String()
		combined := m.Content + continuation
		cites := citationsOf(combined, sources)
		promptTokens, completionTokens := tokenCounts(prompt, sys, combined, usage)
		interrupted := ctx.Err() != nil || streamErr != nil || finishReason == "length"

		m.Content = combined
		m.Interrupted = interrupted
		m.Continuing = false
		m.ContinuingAt = nil
		m.PromptTokens = &promptTokens
		m.CompletionTokens = &completionTokens
		m.ModelEntryID = modelEntryID(curCfg)
		pv := chatContinuationPromptVersion
		m.PromptVersion = &pv
		tracker.partialCode = partialCodeOf(ctx, streamErr)
		tracker.setFailure(codeFromCtx(ctx, metrics.QACodeInternal), ctx.Err())
		persistCtx, cancelPersist := context.WithTimeout(context.WithoutCancel(ctx), persistTimeout)
		applied, gerr := s.store.SaveGeneratedMessage(persistCtx, m, genVersion, citationModels(m.ID, cites), false)
		cancelPersist()
		if gerr != nil {
			tracker.setFailure(metrics.QACodeInternal, gerr)
			slog.Error("续写落库失败", "message_id", m.ID, "err", gerr)
			emitError(ChatEvent{Type: "error", Code: "INTERNAL", Message: "保存生成结果失败，请稍后重试或刷新会话"})
			return
		}
		if !applied {
			tracker.setFailure(metrics.QACodeInternal, nil)
			// 代际已被更新的生成接管：迟到结果直接丢弃，不覆盖新内容也不发 done（P2-9）；
			// 若客户端仍在线则补发终态 error，避免前端收到无终态 EOF 后一直停留在 streaming。
			slog.Warn("续写落库被代际守卫拒绝（已有更新生成），丢弃本次迟到结果", "message_id", m.ID, "gen_version", genVersion)
			if ctx.Err() == nil {
				emitError(ChatEvent{Type: "error", Code: "INTERNAL", Message: "生成状态已变更，本次续写结果未保存，请刷新会话查看最新内容", MessageID: m.ID})
			}
			return
		}
		finalized = true
		tracker.recordPersist(true, combined, cites, interrupted, false)
		if streamErr != nil {
			// 先完成落库再发 error：前端收到 message_id 后立即刷新，不会读到保存前的旧内容。
			emit(ChatEvent{Type: "error", Code: "LLM_001", Message: streamErr.Error(), MessageID: m.ID})
			return
		}
		if len(cites) > 0 {
			emit(ChatEvent{Type: "citations", Items: cites})
		}
		tracker.notifyDone = true
		emit(ChatEvent{Type: "done", MessageID: m.ID, PromptTokens: promptTokens, CompletionTokens: completionTokens})
	}()
	return ch
}

// askCore 问答编排核心（SSE 事件流后台推进）。
// replaceMsgID > 0 表示重新生成：更新该消息（须携带本次抢占的 genVersion）而非新建。
func (s *ChatService) askCore(
	ctx context.Context, c *model.Conversation, userID int64, question string, replaceMsgID int64,
	cfg *llm.ResolvedConfig, recordedModelID *int64, genVersion int64, onDone ...func(),
) <-chan ChatEvent {
	start := time.Now()
	ch := make(chan ChatEvent, 16)
	go func() {
		defer close(ch)
		if len(onDone) > 0 && onDone[0] != nil {
			defer onDone[0]()
		}
		// 终态观察挂在 service 内部执行出口（close(ch) 之前完成记录），不依赖 HTTP 侧消费 channel。
		op := metrics.QAOpAsk
		if replaceMsgID > 0 {
			op = metrics.QAOpRegenerate
		}
		tracker := newQATerminalTracker(ctx, start, op)
		defer tracker.observe()
		emit := func(e ChatEvent) bool {
			select {
			case ch <- e:
				return true
			case <-ctx.Done():
				return false
			}
		}

		// 重生成持有消息级占位：任何提前返回（模型解析失败、检索失败、首 token 前取消、迟到被拒）
		// 都由 defer 释放占位且不触碰原消息正文/引用（P2-8、P2-9）。
		finalized := false
		var stopLease func(bool)
		if replaceMsgID > 0 && genVersion > 0 {
			stopLease = s.startGenerationLease(ctx, replaceMsgID, genVersion)
			defer func() { stopLease(finalized) }()
		}
		// 失败终态 error 帧在占位仍被持有时先释放再发送（新 Ask 无占位时 stopLease 为 nil 直接发帧）。
		emitError := func(e ChatEvent) {
			if stopLease != nil {
				stopLease(false)
			}
			emit(e)
		}

		// 对话模型：显式选择 > 原回答记录 > 全局默认（缺省 → MODEL_001）
		if cfg == nil {
			resolved, rerr := s.resolveChatConfig(ctx, userID, nil, recordedModelID)
			if rerr != nil {
				tracker.setFailure(codeOfModel(rerr), rerr)
				emitError(ChatEvent{Type: "error", Code: codeOfModel(rerr), Message: rerr.Error()})
				return
			}
			cfg = &resolved
		}
		curCfg := *cfg

		// 多轮上下文（P1-2）：重生成严格只取目标回答之前的最近 N 条，排除目标之后的全部对话。
		var history []model.Message
		if replaceMsgID > 0 {
			history, _ = s.store.LastMessagesBefore(ctx, c.ID, replaceMsgID, chatHistoryTurns+2)
		} else {
			history, _ = s.store.LastMessages(ctx, c.ID, chatHistoryTurns+2)
		}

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
				tracker.setFailure(retrievalErrorCode(serr), serr)
				emitError(ChatEvent{Type: "error", Code: retrievalErrorCode(serr), Message: "检索服务暂时不可用：" + serr.Error()})
				return
			}
			hits = h
		}

		// persist 单事务落库「消息正文/状态 + 引用列表」（重生成同事务清理旧点踩反馈，P2-10/P3-4），
		// 落库成功后（且代际仍由本请求持有）再发送引用与 done 事件。
		// 客户端断开后沿用已取消的 ctx 写库会立即失败，故统一走 WithoutCancel 的 persistCtx（P0-2）。
		persist := func(answer string, cites []CitationItem, promptTokens, completionTokens int, interrupted, notifyDone bool) int64 {
			persistCtx, cancelPersist := context.WithTimeout(context.WithoutCancel(ctx), persistTimeout)
			defer cancelPersist()
			now := s.now()
			pv := chatPromptVersion
			var savedMsgID int64
			if replaceMsgID > 0 {
				m := &model.Message{
					ID: replaceMsgID, Content: answer, Interrupted: interrupted,
					PromptTokens: &promptTokens, CompletionTokens: &completionTokens,
					ModelEntryID: modelEntryID(curCfg), PromptVersion: &pv,
				}
				applied, gerr := s.store.SaveGeneratedMessage(persistCtx, m, genVersion, citationModels(replaceMsgID, cites), true)
				if gerr != nil {
					tracker.setFailure(metrics.QACodeInternal, gerr)
					slog.Error("重生成落库失败", "message_id", replaceMsgID, "err", gerr)
					emitError(ChatEvent{Type: "error", Code: "INTERNAL", Message: "保存生成结果失败，请稍后重试或刷新会话", MessageID: replaceMsgID})
					return 0
				}
				if !applied {
					tracker.setFailure(metrics.QACodeInternal, nil)
					slog.Warn("重生成落库被代际守卫拒绝（已有更新生成），保留新内容", "message_id", replaceMsgID, "gen_version", genVersion)
					if ctx.Err() == nil {
						emitError(ChatEvent{Type: "error", Code: "INTERNAL", Message: "生成状态已变更，本次生成结果未保存，请刷新会话查看最新内容", MessageID: replaceMsgID})
					}
					return 0
				}
				finalized = true
				savedMsgID = replaceMsgID
			} else {
				m := &model.Message{
					ConversationID: c.ID, Role: model.MsgRoleAssistant, Content: answer,
					Interrupted: interrupted, PromptTokens: &promptTokens, CompletionTokens: &completionTokens,
					ModelEntryID: modelEntryID(curCfg), PromptVersion: &pv, CreatedAt: now,
				}
				if _, gerr := s.store.SaveGeneratedMessage(persistCtx, m, 0, citationModels(0, cites), false); gerr != nil {
					tracker.setFailure(metrics.QACodeInternal, gerr)
					slog.Error("问答落库失败", "conversation_id", c.ID, "err", gerr)
					emitError(ChatEvent{Type: "error", Code: "INTERNAL", Message: "保存生成结果失败，请稍后重试或刷新会话"})
					return 0
				}
				savedMsgID = m.ID
			}
			tracker.recordPersist(savedMsgID > 0, answer, cites, interrupted, notifyDone)
			if notifyDone {
				if len(cites) > 0 {
					emit(ChatEvent{Type: "citations", Items: cites})
				}
				emit(ChatEvent{Type: "done", MessageID: savedMsgID, PromptTokens: promptTokens, CompletionTokens: completionTokens})
			}
			return savedMsgID
		}

		// 检索零命中：知识库里没有可作依据的内容，直接给固定回答，不调用模型。
		if s.search != nil && len(hits) == 0 {
			tracker.zeroHit = true
			tracker.partialCode = partialCodeOf(ctx, nil)
			emit(ChatEvent{Type: "delta", Content: noRetrievalAnswer})
			persist(noRetrievalAnswer, nil, 0, utf8.RuneCountInString(noRetrievalAnswer), ctx.Err() != nil, ctx.Err() == nil)
			return
		}

		// 提示词组装：资料与提问必保，预算先扣 system 长度，超预算时从最旧丢弃历史行（prompt.go）。
		sys := buildChatSystem(hits)
		prompt, truncated := buildChatPromptBudgeted(historyLines(history, replaceMsgID), question, utf8.RuneCountInString(sys))
		if truncated {
			slog.Warn("prompt 超出预算，已从最旧丢弃历史", "conversation_id", c.ID,
				"budget_runes", promptBudgetRunes, "prompt_version", chatPromptVersion)
		}

		// 生成回答（引用编号越界时重试一次，FR-07 输出校验）
		for attempt := 0; attempt < chatMaxAttempts; attempt++ {
			if attempt > 0 {
				// 重新生成：先让前端清空已展示的上一版增量（Web 与 MCP 均处理 reset）。
				if !emit(ChatEvent{Type: "reset"}) {
					tracker.setFailure(codeFromCtx(ctx, metrics.QACodeLLM001), ctx.Err())
					return
				}
			}
			stream, serr := s.streamer.ChatStream(ctx, curCfg, llm.ChatRequest{System: sys, Prompt: prompt})
			if serr != nil {
				tracker.setFailure(streamFailureCode(ctx, serr), serr)
				emitError(ChatEvent{Type: "error", Code: "LLM_001", Message: serr.Error()})
				return
			}
			var sb strings.Builder
			var streamErr error
			var finishReason string
			var usage *llm.TokenUsage
			for delta := range stream {
				if delta.Err != nil {
					streamErr = delta.Err // 上游中断：已生成的照常保留，另发 error 事件
					break
				}
				if delta.FinishReason != "" {
					finishReason = delta.FinishReason
				}
				if delta.Usage != nil {
					usage = delta.Usage
				}
				if delta.Content != "" {
					sb.WriteString(delta.Content)
					if !emit(ChatEvent{Type: "delta", Content: delta.Content}) {
						break // 客户端断开：中断生成，下方按是否已有非空文本决定落库或放弃
					}
				}
			}

			partial := strings.TrimSpace(sb.String())
			// P2-8：首 token 前取消/断连（ctx 已取消且未产出任何非空文本）时绝不落库：
			// 不新建「（未生成内容）」空消息；重生成场景原好答案、旧引用保持原样不动。
			if ctx.Err() != nil && partial == "" {
				tracker.setFailure(codeFromCtx(ctx, metrics.QACodeLLM001), ctx.Err())
				slog.Info("首 token 前取消生成，保留原状态不落占位文案", "conversation_id", c.ID, "replace_msg_id", replaceMsgID)
				return
			}
			if streamErr != nil {
				// 非空部分保留并标记 interrupted=true；空文本（非取消的上游秒断）不落占位（D4 / Q5=A）。
				slog.Warn("模型流中断", "conversation_id", c.ID, "generated_runes", utf8.RuneCountInString(partial), "err", streamErr)
				tracker.partialCode = partialCodeOf(ctx, streamErr)
				tracker.setFailure(streamFailureCode(ctx, streamErr), streamErr)
				var savedID int64
				if partial != "" {
					pt, ct := tokenCounts(prompt, sys, partial, usage)
					savedID = persist(partial, citationsOf(partial, hits), pt, ct, true, false)
				}
				if savedID > 0 {
					// 部分文本已落库（SaveGeneratedMessage 同事务已置 continuing=false），直接发 error 供前端刷新。
					emit(ChatEvent{Type: "error", Code: "LLM_001", Message: streamErr.Error(), MessageID: savedID})
				} else if partial == "" {
					// 未走落库（无部分文本），先释放占位再发终态 error。
					emitError(ChatEvent{Type: "error", Code: "LLM_001", Message: streamErr.Error()})
				}
				return
			}
			if partial == "" {
				// 模型返回空内容/纯空白：按无有效响应处理，不写入占位文案污染历史。
				tracker.setFailure(metrics.QACodeLLM002, nil)
				emitError(ChatEvent{Type: "error", Code: "LLM_002", Message: "模型服务无有效响应"})
				return
			}
			answer := partial
			if ctx.Err() == nil && attempt < chatMaxAttempts-1 && hasOutOfBoundsCitation(answer, len(hits)) {
				// 回答引用了超出资料范围的编号 → 发 reset 后重新生成一次；内部决策点直接计数，不依赖客户端读帧
				metrics.ObserveCitationRetry()
				continue
			}
			pt, ct := tokenCounts(prompt, sys, answer, usage)
			tracker.partialCode = partialCodeOf(ctx, nil)
			// finish_reason="length" 表示达到输出 token 上限截断：按部分输出落 interrupted=true（仍可 Continue），
			// 并发 done 让 Web 刷新权威历史、按 message.interrupted 展示「继续生成」入口。
			interrupted := ctx.Err() != nil || finishReason == "length"
			persist(answer, citationsOf(answer, hits), pt, ct, interrupted, ctx.Err() == nil)
			return
		}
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
