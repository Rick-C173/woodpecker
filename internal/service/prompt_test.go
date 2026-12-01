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
	prompt, truncated := buildChatPromptBudgeted(history, "问题")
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
	prompt, truncated := buildChatPromptBudgeted(history, "问")
	assert.False(t, truncated, "恰好用满预算不应裁剪")
	assert.Contains(t, prompt, strings.Repeat("旧", mid))
}

// 等价类：历史超预算 → 从最旧丢弃，保最近语境与提问。
func TestPromptBudgetTruncatesOldest(t *testing.T) {
	// 每条历史 1000 rune × 20 条 = 20000 > 预算余量：必裁剪
	big := strings.Repeat("史", 1000)
	history := make([]string, 20)
	for i := range history {
		history[i] = big
	}
	prompt, truncated := buildChatPromptBudgeted(history, "问题")
	assert.True(t, truncated)
	// 提问必保
	assert.Contains(t, prompt, "【提问】\n问题")
	// 至少保留最近 promptMinHistoryLines 条
	assert.Contains(t, prompt, big, "最近的语境应保留")
	// prompt 总长受控：预算 + min-keep 突破量（2 条 × 1000）+ 框架头
	assert.LessOrEqual(t, utf8.RuneCountInString(prompt),
		promptBudgetRunes+promptMinHistoryLines*1000+128, "总长应接近预算上限")
}

// 边界：提问本身吃满预算 → 仅保留最近 promptMinHistoryLines 条历史。
func TestPromptBudgetQuestionEatsBudget(t *testing.T) {
	question := strings.Repeat("问", promptBudgetRunes) // 问题 = 全预算
	history := []string{strings.Repeat("旧", 100), strings.Repeat("旧2", 100), strings.Repeat("旧3", 100)}
	prompt, truncated := buildChatPromptBudgeted(history, question)
	assert.True(t, truncated)
	assert.Contains(t, prompt, "【提问】")
	// 最近 2 条是 min-keep（即使超预算也保留）；最旧一条应被丢弃
	assert.Contains(t, prompt, "旧2", "min-keep 行保留")
	assert.Contains(t, prompt, "旧3", "min-keep 行保留")
	assert.NotContains(t, prompt, "旧\n", "超出 min-keep 的最旧行应丢弃")
}

// 极端边界：提问超预算（avail=0）；min-keep 行仍保留，总量突破预算但不崩溃。
func TestPromptBudgetQuestionOverBudget(t *testing.T) {
	question := strings.Repeat("问", promptBudgetRunes+5000)
	history := []string{"用户: 旧"}
	prompt, truncated := buildChatPromptBudgeted(history, question)
	assert.False(t, truncated, "仅有的 1 行即 min-keep，保留后 keep=0 不算裁剪")
	assert.Contains(t, prompt, "用户: 旧", "min-keep 行即使超预算也保留")
	assert.Contains(t, prompt, question)
}

// ---- 模板版本 ----

// TestPromptVersionSemantics 版本常量随模板演进必须递增；v2 = 预算裁剪引入。
func TestPromptVersionSemantics(t *testing.T) {
	assert.Equal(t, "v2", chatPromptVersion)
	// 资料块编号与【资料】结构（引用契约 [n] 语义锚点）
	sys := buildChatSystem([]SearchItem{{Content: "资料内容", FilePath: strPtr("a.go")}})
	assert.Contains(t, sys, "[1] (a.go)")
	assert.Contains(t, sys, "【资料】")
}

func strPtr(s string) *string { return &s }
