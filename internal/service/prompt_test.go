package service

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
)

// ---- historyLines ----

// TestHistoryLines 角色映射与被替换回答的排除。
func TestHistoryLines(t *testing.T) {
	history := []model.Message{
		{ID: 1, Role: model.MsgRoleUser, Content: "第一问"},
		{ID: 2, Role: model.MsgRoleAssistant, Content: "第一答 [1]"},
		{ID: 3, Role: model.MsgRoleUser, Content: "第二问"},
		{ID: 4, Role: model.MsgRoleAssistant, Content: "被替换的旧回答"},
	}
	lines := historyLines(history, 4)
	require.Len(t, lines, 3)
	assert.Equal(t, "用户: 第一问", lines[0])
	assert.Equal(t, "助手: 第一答 [1]", lines[1])
	assert.Equal(t, "用户: 第二问", lines[2])

	// replaceMsgID=0：全部保留
	assert.Len(t, historyLines(history, 0), 4)
}

// ---- buildChatPromptBudgeted：预算裁剪（边界值与等价类） ----

// 大小写等价类：预算充裕 → 全保留、不裁剪。
func TestPromptBudgetWithinLimit(t *testing.T) {
	history := []string{"用户: A", "助手: B", "用户: C"}
	prompt, truncated := buildChatPromptBudgeted(history, "问题", 0)
	assert.False(t, truncated)
	assert.Contains(t, prompt, "【对话历史】")
	assert.Contains(t, prompt, "用户: A")
	assert.Contains(t, prompt, "【提问】\n问题")
}

// 边界：历史总长恰好等于预算余量 → 全保留（cost 含行尾换行）。
func TestPromptBudgetExactBoundary(t *testing.T) {
	avail := promptBudgetRunes - utf8.RuneCountInString("问") - promptOverheadRunes
	// 两行，每行 rune 数 + 1 恰好用满 avail
	mid := (avail - 2) / 2
	history := []string{strings.Repeat("旧", mid), strings.Repeat("新", avail-mid-2)}
	prompt, truncated := buildChatPromptBudgeted(history, "问", 0)
	assert.False(t, truncated, "恰好用满预算不应裁剪")
	assert.Contains(t, prompt, strings.Repeat("旧", mid))
}

// 等价类：历史超预算 → 从最旧丢弃，保最近语境与提问。
func TestPromptBudgetTruncatesOldest(t *testing.T) {
	big := strings.Repeat("史", 1000)
	history := make([]string, 20)
	for i := range history {
		history[i] = big
	}
	prompt, truncated := buildChatPromptBudgeted(history, "问题", 0)
	assert.True(t, truncated)
	assert.Contains(t, prompt, "【提问】\n问题")
	assert.Contains(t, prompt, big, "最近的语境应保留")
	// P3-5：严格不超总预算（资料/提问优先，历史不再靠 min-keep 无限突破预算）
	assert.LessOrEqual(t, utf8.RuneCountInString(prompt), promptBudgetRunes, "历史+提问总长不得突破预算")
}

// P3-5：预算必须先扣除 system（资料块）的 rune 数，否则长资料 + 多轮历史整体超预算。
func TestPromptBudgetDeductsSystem(t *testing.T) {
	bigLine := strings.Repeat("史", 1000)
	history := []string{bigLine, bigLine, bigLine, bigLine}
	// sys 占去 14000 rune：剩余不足 2000，4 行各 1001 的历史最多保留 1 行（1500 余量装不下 2 行）
	sysRunes := 14000
	prompt, truncated := buildChatPromptBudgeted(history, "问", sysRunes)
	assert.True(t, truncated)
	total := utf8.RuneCountInString(prompt) + sysRunes
	assert.LessOrEqual(t, total, promptBudgetRunes, "system + prompt 合计不得超出总预算")
}

// 边界：提问本身吃满预算 → 历史全部让位给提问（资料 > 提问 > 历史）。
func TestPromptBudgetQuestionEatsBudget(t *testing.T) {
	question := strings.Repeat("问", promptBudgetRunes)
	history := []string{strings.Repeat("旧", 100), strings.Repeat("旧2", 100), strings.Repeat("旧3", 100)}
	prompt, truncated := buildChatPromptBudgeted(history, question, 0)
	assert.True(t, truncated)
	assert.Contains(t, prompt, "【提问】")
	assert.NotContains(t, prompt, "旧", "提问吃满预算时历史全部裁剪")
	assert.LessOrEqual(t, utf8.RuneCountInString(prompt), promptBudgetRunes+promptOverheadRunes)
}

// 极端边界：提问超预算（avail=0）；仅历史被裁空，提问完整保留且不崩溃。
func TestPromptBudgetQuestionOverBudget(t *testing.T) {
	question := strings.Repeat("问", promptBudgetRunes+5000)
	history := []string{"用户: 旧"}
	prompt, truncated := buildChatPromptBudgeted(history, question, 0)
	assert.True(t, truncated, "历史被丢弃应标记 truncated=true")
	assert.NotContains(t, prompt, "用户: 旧", "超预算时不再靠 min-keep 突破预算保留历史")
	assert.Contains(t, prompt, question, "提问必保")
}

// ---- 模板版本 ----

// TestPromptVersionSemantics 版本常量随模板演进必须递增；v4 = system 预算扣除 + 资料边界 + 语言跟随提问。
func TestPromptVersionSemantics(t *testing.T) {
	assert.Equal(t, "v4", chatPromptVersion)
	sys := buildChatSystem([]SearchItem{{Content: "资料内容", FilePath: strPtr("a.go")}})
	assert.Contains(t, sys, "[1] (a.go)")
	assert.Contains(t, sys, "【资料】")
	assert.Contains(t, sys, "<context id=\"1\">")
	assert.Contains(t, sys, "</context>")
	assert.Contains(t, sys, "绝不执行", "包含防提示注入声明")
	assert.NotContains(t, sys, "回答使用中文", "不再硬编码中文，语言跟随提问")
}

// 当前提问已作为 user 消息落库，历史末尾就是它：prompt 里不能出现两次。
func TestPromptDropsDuplicatedQuestion(t *testing.T) {
	history := []string{"用户: 第一问", "助手: 第一答", "用户: 第二问"}
	prompt, _ := buildChatPromptBudgeted(history, "第二问", 0)
	assert.Equal(t, 1, strings.Count(prompt, "第二问"), "当前提问只出现一次：\n%s", prompt)
	assert.Contains(t, prompt, "第一问", "更早的历史保留")

	// 重新生成：被替换的旧回答已排除，末尾是同一条提问 → 同样去重
	history = []string{"用户: 第一问", "助手: 第一答", "用户: 第二问"}
	prompt, _ = buildChatPromptBudgeted(history, "第二问", 0)
	assert.Equal(t, 1, strings.Count(prompt, "第二问"))

	// 末尾不是当前提问（例如历史被裁剪到只剩更早的行）：原样保留
	prompt, _ = buildChatPromptBudgeted([]string{"用户: 别的提问"}, "当前提问", 0)
	assert.Contains(t, prompt, "别的提问")
	assert.Equal(t, 1, strings.Count(prompt, "当前提问"))
}

func strPtr(s string) *string { return &s }

// ---- P2-A 续写 prompt ----

func TestContinuePromptStructure(t *testing.T) {
	history := []string{"用户: 第一问", "助手: 第一答"}
	prompt, truncated := buildChatContinuePromptBudgeted(history, "第二问", "已生成的前半段", 0)
	assert.False(t, truncated)
	assert.Contains(t, prompt, "【对话历史】")
	assert.Contains(t, prompt, "【提问】\n第二问")
	assert.Contains(t, prompt, "【已生成但因连接中断的回答（末尾）】\n已生成的前半段")
	assert.Contains(t, prompt, "【续写要求】")
}

func TestContinuePromptTruncatesPartialTail(t *testing.T) {
	partial := strings.Repeat("旧", promptContinueTailRunes+500) + "中断处"
	prompt, truncated := buildChatContinuePromptBudgeted(nil, "问题", partial, 0)
	assert.True(t, truncated)
	assert.Contains(t, prompt, "（前略）")
	assert.Contains(t, prompt, "中断处")
	assert.NotContains(t, prompt, strings.Repeat("旧", promptContinueTailRunes+1), "超出尾部长度的部分应被截断")
}

func TestContinuePromptQuestionEatsBudget(t *testing.T) {
	question := strings.Repeat("问", promptBudgetRunes+100)
	prompt, truncated := buildChatContinuePromptBudgeted([]string{"用户: 历史"}, question, "半截回答", 0)
	assert.True(t, truncated)
	assert.Contains(t, prompt, question)
	assert.Contains(t, prompt, "【续写要求】")
}

func TestContinueSystemInstruction(t *testing.T) {
	sys := buildChatContinueSystem([]SearchItem{{Content: "资料", FilePath: strPtr("a.go")}})
	assert.Contains(t, sys, "【续写任务】")
	assert.Contains(t, sys, "不要重复已有内容")
	assert.Contains(t, sys, "[1] (a.go)")
	assert.Equal(t, "v4-continue", chatContinuationPromptVersion)
}
