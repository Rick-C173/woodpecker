package service

// prompt 模板组装（阶段二：token 预算裁剪 + 版本化，md/核心架构与痛点.md §7 阶段二-7）。
// 从 chat.go 拆出集中维护：模板变更必须递增 chatPromptVersion 并同步 prompt_test.go 结构断言。

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"woodpecker/internal/model"
)

// chatPromptVersion prompt 模板版本（落库 messages.prompt_version，供质量回溯——
// 排查「改了 prompt 之后回答质量变化」时按版本对齐）。v2 = 阶段二：引入 token
// 预算裁剪（历史从最旧丢弃）；v1 = M6 初版（无预算控制，历史固定 8 条全量拼接）。
const chatPromptVersion = "v2"

// 预算参数（rune 粗算 ≈ token 上限：中文 1 rune 约 0.6~1 token，按 1:1 保守估算）。
const (
	// promptBudgetRunes system + 历史 + 提问的总预算。
	// 依据：主流模型上下文 ≥32k token；资料块（Top5 × ≤800 rune）+ 提问（≤4000 rune）
	// + system 头部 ≈ 8k rune，剩余预算给历史。超出即从最旧丢弃历史行。
	promptBudgetRunes = 16000
	// promptOverheadRunes prompt 组装的框架开销估算（【对话历史】/【提问】头与换行）。
	promptOverheadRunes = 64
	// promptMinHistoryLines 预算再紧也至少保留的最近历史条数（多轮语境的最低保障；
	// 超预算的 min-keep 行仍会突破总量预算——优先级：资料 > 提问 > 最近语境 > 完整历史）。
	promptMinHistoryLines = 2
)

// buildChatSystem 系统提示：仅依据资料回答 + 依据不足自述（FR-07 依据不足规则）。
func buildChatSystem(hits []SearchItem) string {
	var b strings.Builder
	b.WriteString("你是企业知识库助手。仅依据下方【资料】回答用户问题；资料不足以回答时，明确说明\"知识库中未找到足够依据\"，不要编造。回答使用中文。引用资料时，必须在对应语句末尾标注该资料的编号：格式为方括号内纯数字，如 [1]、[2]（不要写成 [编号1] 或其他变体）。")
	if len(hits) == 0 {
		return b.String()
	}
	b.WriteString("\n\n【资料】\n")
	for i, h := range hits {
		loc := citationLoc(h)
		fmt.Fprintf(&b, "[%d] (%s)\n%s\n\n", i+1, loc, h.Content)
	}
	return b.String()
}

// historyLines 多轮历史 → prompt 行（"用户: ..." / "助手: ..."）；
// 重新生成（replaceMsgID > 0）时排除被替换的旧回答。
func historyLines(history []model.Message, replaceMsgID int64) []string {
	lines := make([]string, 0, len(history))
	for _, m := range history {
		if replaceMsgID > 0 && m.ID == replaceMsgID {
			continue
		}
		role := "用户"
		if m.Role == model.MsgRoleAssistant {
			role = "助手"
		}
		lines = append(lines, role+": "+m.Content)
	}
	return lines
}

// buildChatPromptBudgeted 组装 prompt：历史行超出预算时从最旧丢弃，提问必保。
// 返回 prompt 与「是否发生了裁剪」（调用方记日志/落库溯源）。
// 裁剪优先级（高→低）：资料（system，不参与裁剪）> 提问 > 最近 promptMinHistoryLines 条 > 其余历史。
func buildChatPromptBudgeted(history []string, question string) (string, bool) {
	avail := promptBudgetRunes - utf8.RuneCountInString(question) - promptOverheadRunes
	if avail < 0 {
		avail = 0
	}
	keep := 0 // 保留 history[keep:]；0 = 全保留
	used := 0
	for i := len(history) - 1; i >= 0; i-- {
		cost := utf8.RuneCountInString(history[i]) + 1 // 含行尾换行
		minKeep := len(history)-i <= promptMinHistoryLines
		if used+cost > avail && !minKeep {
			break
		}
		used += cost
		keep = i
	}
	truncated := keep > 0
	return renderPrompt(history[keep:], question), truncated
}

// renderPrompt 模板拼装（buildChatPrompt 与预算裁剪共用同一结构，保证模板单源）。
func renderPrompt(history []string, question string) string {
	var b strings.Builder
	if len(history) > 0 {
		b.WriteString("【对话历史】\n")
		for _, l := range history {
			b.WriteString(l)
			b.WriteString("\n")
		}
	}
	b.WriteString("【提问】\n")
	b.WriteString(question)
	return b.String()
}

// citationLoc 引用位置描述（文件路径+行号 或 标题路径）。
func citationLoc(h SearchItem) string {
	if h.FilePath != nil && *h.FilePath != "" {
		if h.LineStart != nil {
			return fmt.Sprintf("%s:%d", *h.FilePath, *h.LineStart)
		}
		return *h.FilePath
	}
	if h.HeadingPath != nil && *h.HeadingPath != "" {
		return *h.HeadingPath
	}
	return "未知来源"
}
