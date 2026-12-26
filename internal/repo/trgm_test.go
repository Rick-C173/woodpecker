package repo

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// 查询词拆项：字符类别是边界（汉字 / 字母数字下划线），空白与标点是分隔符，停用词与单字项丢弃。
func TestKeywordTerms(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"部署 nginx 配置", []string{"部署", "nginx", "配置"}},
		{"配置FETCH_ALLOW_CIDRS放行内网", []string{"配置", "FETCH_ALLOW_CIDRS", "放行内网"}},
		{"X-Forwarded-For", []string{"X-Forwarded-For"}}, // 字母数字项里的连字符留在项内
		{"知识库-配置", []string{"知识库", "配置"}},                // 汉字之间的连字符是分隔符
		{"DOC_003", []string{"DOC_003"}},                 // 下划线留在标识符里
		{"怎么 如何 备份？", []string{"备份"}},                    // 停用词与标点
		{"golang.org/x/net", []string{"golang", "org", "net"}},
		{"for the and", nil},
		{"a b", nil},
		{"one two three four five six seven eight nine ten eleven twelve thirteen", nil}, // 超过 12 项
		{"", nil},
		{"   ", nil},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, keywordTerms(c.in), "query=%q", c.in)
	}
}

// 精确支的匹配方式：标识符与短汉字项整项子串；4～12 字的汉字项拆成重叠三字组按命中数判定；
// 更长的汉字项是整句话，不参与精确支。
func TestBuildTerms(t *testing.T) {
	terms := buildTerms([]string{"DOC_003", "审计", "管理员越权审计", "固定窗口计数器实现", "一二三四五六七八九十甲乙丙丁"})
	if assert.Len(t, terms, 4, "超过 12 字的汉字项不参与精确支") {
		assert.False(t, terms[0].cjk)
		assert.Equal(t, "DOC_003", terms[0].raw)
		assert.False(t, terms[1].cjk)
		assert.Equal(t, "审计", terms[1].raw)

		audit := terms[2]
		assert.True(t, audit.cjk)
		assert.Equal(t, []string{"管理员", "理员越", "员越权", "越权审", "权审计"}, audit.trigrams)
		assert.Equal(t, 2, audit.keep, "5 个三字组 × 0.4 向上取整")

		fixed := terms[3]
		assert.Equal(t, []string{"固定窗", "定窗口", "窗口计", "口计数", "计数器", "数器实", "器实现"}, fixed.trigrams)
		assert.Equal(t, 3, fixed.keep, "7 个三字组 × 0.4 向上取整")
	}
}

func TestExactTermAssess(t *testing.T) {
	identifier := buildTerms([]string{"DOC_003"})[0]
	hit, w := identifier.assess(strings.ToLower("错误码 doc_003 表示仓库不可达"))
	assert.True(t, hit, "大小写不敏感")
	assert.Equal(t, 7, w, "权重为字数")
	hit, _ = identifier.assess(strings.ToLower("错误码 DOCX003 表示另一种情况"))
	assert.False(t, hit, "下划线按字面量：不匹配 DOCX003")

	fixed := buildTerms([]string{"固定窗口计数器实现"})[0]
	hit, w = fixed.assess(strings.ToLower("固定窗口限流中间件：按时间窗口维护请求计数器，超过阈值直接拒绝。"))
	assert.True(t, hit, "查询比原文多一个词仍能命中（固定窗 / 定窗口 / 计数器 3 个三字组）")
	assert.Equal(t, 3, w)
	hit, w = fixed.assess("今天天气怎么样，适合出去走走。")
	assert.False(t, hit)
	assert.Zero(t, w)
	// 未达阈值的命中只计权重，不单独构成命中
	hit, w = fixed.assess("窗口切换时计数器清零。")
	assert.False(t, hit)
	assert.Equal(t, 1, w)
}

// PostgreSQL 片段：全部探针进粗筛（含 2 字短项——中文关键词以 2 字词为主，不能为索引丢掉），
// 汉字项带命中数复核，下划线转义，模糊支按显式 word_similarity 阈值判定（不用 <<% 严格词边界运算符）。
func TestKeywordQueryPostgres(t *testing.T) {
	params := map[string]any{}
	raw := "部署 DOC_003 管理员越权审计"
	kw := newKeywordQuery(raw).postgres(raw, params)

	assert.Contains(t, kw.filter, "c.content ILIKE @kw_term_0 ESCAPE", "2 字短项：ILIKE 探针")
	assert.Contains(t, kw.filter, "c.content ILIKE @kw_term_1 ESCAPE", "标识符项：ILIKE 探针")
	assert.Contains(t, kw.filter, "word_similarity(@kw_fuzzy, c.content) > 0.5", "模糊支：按 word_similarity 显式阈值判定")
	assert.NotContains(t, kw.filter, "<<%", "模糊支不得用 <<%（strict_word_similarity）提前剪掉非整词边界命中")
	// 两个子串项 + 汉字项的 5 根三字组探针 + 模糊支 = 8 段，7 个 OR
	assert.Equal(t, 7, strings.Count(kw.filter, " OR "), kw.filter)
	assert.Contains(t, kw.keep, ">= 2)", "汉字项：三字组命中数达到阈值才保留")
	assert.True(t, strings.HasPrefix(kw.keep, "(c.content ILIKE @kw_term_0 ESCAPE"), "子串项：探针即命中条件")
	assert.Equal(t, `%DOC\_003%`, params["kw_term_1"], "下划线按字面量转义")
	assert.Equal(t, raw, params["kw_fuzzy"])
	assert.Contains(t, kw.score, "2 * (c.content ILIKE @kw_term_0", "权重为原始项的字数")

	// 两支都不可用（关键词只有一个字符）
	params = map[string]any{}
	kw = newKeywordQuery("a").postgres("a", params)
	assert.Equal(t, "FALSE", kw.filter)
	assert.Equal(t, "FALSE", kw.keep)
	assert.Equal(t, "0", kw.score)
	assert.Empty(t, params)
}

func TestLikePattern(t *testing.T) {
	assert.Equal(t, `%DOC\_003%`, likePattern("DOC_003"))
	assert.Equal(t, `%100\%%`, likePattern("100%"))
	assert.Equal(t, `%a\\b%`, likePattern(`a\b`))
}

// 近似 word_similarity：取"内容里最像关键词的那一段"，与分块整体长度无关；
// 查询在内容里逐字出现时接近 1（边界填充的差异使其略小于 1），无关内容为 0。
func TestWordSimilarity(t *testing.T) {
	q := "部署 nginx 配置"
	short := "部署 nginx 配置的步骤如下。"
	long := strings.Repeat("系统运行状态正常。", 30) + short + strings.Repeat("其他说明文字。", 12)
	assert.InDelta(t, 0.85, wordSimilarity(q, short), 0.01)
	assert.InDelta(t, wordSimilarity(q, short), wordSimilarity(q, long), 1e-9, "与分块长度无关")
	assert.Zero(t, wordSimilarity(q, "今天天气怎么样"))
	assert.Zero(t, wordSimilarity(q, ""), "空内容")
}
