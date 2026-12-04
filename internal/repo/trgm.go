package repo

import (
	"strings"
	"unicode"
)

// trigramSimilarity 近似 PostgreSQL pg_trgm 的 similarity()：
// 小写化 -> 非字母/数字作为分隔 -> 每个词加双空格前缀、单空格后缀 -> 3-rune gram 集合交并比。
// 仅用于 SQLite 测试库的关键词召回兜底，不追求与 pg_trgm 逐位一致。
func trigramSimilarity(a, b string) float64 {
	ga := trigramSet(a)
	gb := trigramSet(b)
	if len(ga) == 0 || len(gb) == 0 {
		return 0
	}
	inter := 0
	for g := range ga {
		if _, ok := gb[g]; ok {
			inter++
		}
	}
	union := len(ga) + len(gb) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func trigramSet(s string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, w := range normalizedWords(s) {
		runes := []rune("  " + w + " ")
		for i := 0; i+3 <= len(runes); i++ {
			out[string(runes[i:i+3])] = struct{}{}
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
