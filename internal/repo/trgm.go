package repo

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 关键词一路的匹配口径（md/调参笔记.md §5；PostgreSQL 与 SQLite 路径共用同一套拆项规则）。
//
// 关键词命中 = 精确支 ∪ 模糊支：
//
//   - 精确支：查询词按空白、标点与字符类别（汉字 / 字母数字下划线）拆项，任一项命中即可；
//     按命中的各项权重之和排序（coord）。
//     · 标识符项（错误码、函数名、英文单词）：整项是分块的子串（大小写不敏感）。
//     · 汉字项：中文没有分词器，整句汉字是一项；逐字匹配时查询比原文多一个词就整条漏掉。
//     所以 4 字以上的汉字项拆成重叠的三字组，命中数达到 cjkTrigramKeep 比例才算命中。
//     三字组正好是 trigram 索引的最小单位，PostgreSQL 上仍走 idx_chunks_trgm。
//     pg_trgm 的 similarity() 是整块交并比，分块一长（上限 800 rune）逐字出现的短语也过不了
//     阈值；strict_word_similarity 只认标点作词边界，整句中文没有边界，实测逐字命中也只有
//     0.47。取"任一项"而不是"每一项"：查询改写产物是 4～7 个词的关键词串，全 AND 时少一个词
//     就整条漏掉。
//   - 模糊支：word_similarity(关键词, 内容) > keywordFuzzyFloor，兜住拼写误差与不连续片段。
//
// PostgreSQL 上，3 个字符以上的探针（标识符、汉字三字组 ILIKE）走 idx_chunks_trgm（GIN）；
// 模糊支采用显式 word_similarity 阈值复核（与 SQLite assess 同口径，避免运算符预筛漏召回），
// 20 万行实测 3ms 量级；旧写法 similarity(content, q) 是函数条件，只能按库扫描（同数据 5~8s）。
// 局限：2 个字符的短项生成不了 trigram。OR 条件里只要有一根这样的探针，整个条件就用不上索引，
// 退回按库扫描（与旧实现同一量级，不退化）。没有为了索引把短项排除——改写后的关键词串大量是
// 2 字词（限流 / 阈值 / 切块），排除后真实语料的改写召回从 0.94 掉到 0.71。根治要靠二元组列或分词。
const (
	// maxKeywordTerms 拆项数上限：超过视为整段文本，不再做精确支（每项都是一次索引探测）。
	maxKeywordTerms = 12
	// minKeywordTermRunes 单字项是噪声，不参与匹配。
	minKeywordTermRunes = 2
	// maxCJKTermRunes 汉字项超过这个长度是整句话而不是关键词，不参与精确支（交给向量一路）。
	maxCJKTermRunes = 12
	// cjkTrigramKeep 汉字项的三字组至少命中的比例。0.4 是在两份评测集上实测取的：
	// 0.6 时"固定窗口计数器实现"查不到内容为"固定窗口…计数器…实现"的分块（3/7 个三字组命中），
	// 降到 0.4 后该用例命中，真实语料 34 题的 recall@5 不变（0.41），噪声没有挤掉正确结果。
	cjkTrigramKeep = 0.4
	// keywordFuzzyFloor 模糊支下限（显式 word_similarity 阈值）：
	// 不用 <<%（实为 strict_word_similarity，要求整词边界且受 strict_word_similarity_threshold 控制），
	// 也不用 <% 预筛（PG17 默认 word_similarity_threshold=0.6 会剪掉 0.5~0.6 区间），直接按本阈值函数条件判定。
	keywordFuzzyFloor = 0.5
)

// keywordStopwords 疑问词与虚词：几乎每篇文档都有，不表达检索意图；命中面大会挤占候选名额。
var keywordStopwords = map[string]struct{}{
	"怎么": {}, "怎样": {}, "如何": {}, "什么": {}, "为什么": {}, "哪些": {}, "哪个": {}, "是否": {},
	"多少": {}, "可以": {}, "一个": {}, "这个": {}, "那个": {}, "以及": {}, "或者": {}, "还是": {},
	"不是": {}, "没有": {}, "我们": {}, "你们": {}, "他们": {}, "自己": {}, "现在": {}, "之后": {},
	"之前": {}, "以后": {}, "以前": {}, "的话": {}, "一下": {}, "一些": {}, "很多": {}, "非常": {},
	"the": {}, "and": {}, "for": {}, "with": {}, "from": {}, "that": {}, "this": {}, "what": {},
	"how": {}, "why": {}, "which": {}, "when": {}, "where": {}, "who": {}, "are": {}, "was": {},
	"were": {}, "has": {}, "have": {}, "had": {}, "not": {}, "but": {}, "can": {}, "did": {},
	"does": {}, "into": {}, "about": {},
}

// exactTerm 精确支的一项。
type exactTerm struct {
	raw string
	cjk bool // 汉字项：按重叠三字组计数匹配；否则整项子串匹配
	// trigrams cjk 时的三字组列表；keep 为至少要命中的个数。
	trigrams []string
	keep     int
}

// keywordQuery 关键词一路的匹配条件。
type keywordQuery struct {
	// terms 精确支的拆项（已去停用词）；为空表示不启用精确支。
	terms []exactTerm
	// fuzzy 是否启用模糊支（关键词不足 3 个字符时生成不了 trigram）。
	fuzzy bool
}

func newKeywordQuery(keyword string) keywordQuery {
	return keywordQuery{
		terms: buildTerms(keywordTerms(keyword)),
		fuzzy: utf8.RuneCountInString(strings.TrimSpace(keyword)) >= 3,
	}
}

// assess SQLite 路径的关键词判定（与 pgKeyword 同口径）：内容命中任一项或模糊支即为命中，
// weight 为各项计入之和（未达阈值的项也计权重，只影响排序）。
func (q keywordQuery) assess(keyword, content string) (hit bool, weight int, ws float64) {
	lower := strings.ToLower(content)
	for _, t := range q.terms {
		h, w := t.assess(lower)
		if h {
			hit = true
		}
		weight += w
	}
	if q.fuzzy {
		ws = wordSimilarity(keyword, content)
		if ws > keywordFuzzyFloor {
			hit = true
		}
	}
	return hit, weight, ws
}

// pgKeyword PostgreSQL 关键词 CTE 用到的三个 SQL 片段；绑定参数写入 params。
type pgKeyword struct {
	// filter 粗筛：全部探针取 OR，再与模糊支 OR；两支都不可用时为 FALSE。
	filter string
	// keep 粗筛后的保留条件：足以判定命中的条件取 OR（汉字项看三字组计数，不看单根探针）。
	keep string
	// score 精确支的加权命中分；无精确支时为 0。
	score string
}

func (q keywordQuery) postgres(keyword string, params map[string]any) pgKeyword {
	var probes []string // 粗筛：探针取 OR
	var hits []string   // 保留：足以判定命中的条件取 OR
	var scores []string
	for i, t := range q.terms {
		// ESCAPE 把 `\` `%` `_` 还原成字面量：不转义时 DOC_003 里的下划线是单字符通配符
		probeOf := func(name, pattern string) string {
			params[name] = pattern
			return "(c.content ILIKE @" + name + " ESCAPE E'\\\\')"
		}
		if !t.cjk {
			probe := probeOf("kw_term_"+strconv.Itoa(i), likePattern(t.raw))
			probes = append(probes, probe)
			hits = append(hits, probe)
			// 权重用原始项的字数（不是带转义与通配符的 LIKE 模式）
			scores = append(scores, fmt.Sprintf("%d * %s::int", utf8.RuneCountInString(t.raw), probe))
			continue
		}
		var sums []string
		for j, g := range t.trigrams {
			probe := probeOf(fmt.Sprintf("kw_term_%d_%d", i, j), likePattern(g))
			probes = append(probes, probe)
			sums = append(sums, probe+"::int")
		}
		sum := strings.Join(sums, " + ")
		hits = append(hits, "("+sum+" >= "+strconv.Itoa(t.keep)+")")
		scores = append(scores, "("+sum+")")
	}
	out := pgKeyword{keep: "FALSE", score: "0"}
	if len(probes) > 0 {
		out.filter = strings.Join(probes, " OR ")
		out.keep = strings.Join(hits, " OR ")
		out.score = strings.Join(scores, " + ")
	}
	if q.fuzzy {
		// 直接使用 word_similarity 显式阈值：避免 <<%（strict_word_similarity）的词边界约束或 GUC 阈值变化截断候选。
		params["kw_fuzzy"] = keyword
		fuzzy := fmt.Sprintf("word_similarity(@kw_fuzzy, c.content) > %g", keywordFuzzyFloor)
		if out.filter == "" {
			out.filter, out.keep, out.score = fuzzy, fuzzy, "0"
		} else {
			out.filter = out.filter + " OR " + fuzzy
			out.keep = out.keep + " OR " + fuzzy
		}
	}
	if out.filter == "" {
		out.filter = "FALSE"
	}
	return out
}

// assess 单个标识符项或短汉字项的子串匹配；三字组汉字项按命中数判定。
func (t exactTerm) assess(lower string) (hit bool, weight int) {
	if !t.cjk {
		if strings.Contains(lower, strings.ToLower(t.raw)) {
			return true, utf8.RuneCountInString(t.raw)
		}
		return false, 0
	}
	m := 0
	for _, g := range t.trigrams {
		if strings.Contains(lower, g) {
			m++
		}
	}
	// 权重按实际命中数计入（未达阈值的项只降低排序，不单独构成命中）
	return m >= t.keep, m
}

func isCJK(r rune) bool { return unicode.Is(unicode.Han, r) }

// keywordTerms 查询词拆项：汉字连续成一项，字母 / 数字 / 下划线连续成一项，其余字符（空白、
// 标点、斜杠）都是分隔符。字母数字项里的连字符留在项内（X-Forwarded-For、state-of-the-art
// 整体匹配），所以停用词表不会把它拆出来的 For 之类误丢。停用词与单字项丢弃；
// 项数超过 maxKeywordTerms 视为整段文本，返回空。
func keywordTerms(keyword string) []string {
	var terms []string
	var b strings.Builder
	class := -1 // 当前连续段的类别：0 汉字，1 字母数字下划线
	flush := func() {
		if b.Len() == 0 {
			return
		}
		w := strings.TrimRight(b.String(), "-")
		b.Reset()
		if utf8.RuneCountInString(w) < minKeywordTermRunes {
			return
		}
		if _, stop := keywordStopwords[strings.ToLower(w)]; stop {
			return
		}
		terms = append(terms, w)
	}
	for _, r := range strings.TrimSpace(keyword) {
		if r == '-' && class == 1 && b.Len() > 0 {
			b.WriteRune(r) // 字母数字项内部的连字符：留在项内
			continue
		}
		c := -1
		switch {
		case isCJK(r):
			c = 0
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
			c = 1
		}
		if c != class {
			flush()
			class = c
		}
		if c >= 0 {
			b.WriteRune(r)
		}
	}
	flush()
	if len(terms) > maxKeywordTerms {
		return nil
	}
	return terms
}

// buildTerms 把拆项变成精确支的匹配条件。
func buildTerms(raw []string) []exactTerm {
	out := make([]exactTerm, 0, len(raw))
	for _, w := range raw {
		n := utf8.RuneCountInString(w)
		first, _ := utf8.DecodeRuneInString(w)
		if !isCJK(first) {
			out = append(out, exactTerm{raw: w})
			continue
		}
		if n < 4 || n > maxCJKTermRunes {
			// 短汉字项整项子串匹配；过长的汉字项是整句话，不参与精确支
			if n <= maxCJKTermRunes {
				out = append(out, exactTerm{raw: w})
			}
			continue
		}
		runes := []rune(w)
		t := exactTerm{raw: w, cjk: true}
		for i := 0; i+3 <= len(runes); i++ {
			t.trigrams = append(t.trigrams, string(runes[i:i+3]))
		}
		t.keep = int(cjkTrigramKeep*float64(len(t.trigrams)) + 0.999)
		out = append(out, t)
	}
	return out
}

// likePattern 精确支的 ILIKE 模式：两侧任意，`\` `%` `_` 按字面量转义
// （不转义时 DOC_003 里的下划线是单字符通配符，会匹配到 DOCX003）。
func likePattern(term string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return `%` + r.Replace(term) + `%`
}

// wordSimilarity 近似 PostgreSQL pg_trgm 的 word_similarity(关键词, 内容)：
// 在内容的 trigram 序列上滑动与关键词等长的窗口，取窗口与关键词 trigram 集合交并比的最大值，
// 即"内容里最像关键词的那一段"的相似度，与分块整体长度无关。
// 仅用于 SQLite 测试库，不追求与 pg_trgm 逐位一致。
func wordSimilarity(keyword, content string) float64 {
	q := trigramSeq(keyword)
	c := trigramSeq(content)
	if len(q) == 0 || len(c) < len(q) {
		return 0
	}
	qset := make(map[string]struct{}, len(q))
	for _, g := range q {
		qset[g] = struct{}{}
	}
	best := 0.0
	for i := 0; i+len(q) <= len(c); i++ {
		window := c[i : i+len(q)]
		inter := 0
		wset := make(map[string]struct{}, len(window))
		for _, g := range window {
			if _, seen := wset[g]; seen {
				continue
			}
			wset[g] = struct{}{}
			if _, ok := qset[g]; ok {
				inter++
			}
		}
		union := len(qset) + len(wset) - inter
		if union > 0 {
			if sim := float64(inter) / float64(union); sim > best {
				best = sim
			}
		}
	}
	return best
}

// trigramSeq 保持文本顺序的 trigram 序列（含重复）。
func trigramSeq(s string) []string {
	var out []string
	for _, w := range normalizedWords(s) {
		runes := []rune("  " + w + " ")
		for i := 0; i+3 <= len(runes); i++ {
			out = append(out, string(runes[i:i+3]))
		}
	}
	return out
}

func normalizedWords(s string) []string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			continue
		}
		b.WriteByte(' ')
	}
	return strings.Fields(b.String())
}
