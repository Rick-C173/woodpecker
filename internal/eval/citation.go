// Package eval 回答侧引用质量评测（P1-D）：对「已录制的回答 + 检索片段 + 金标」
// 计算引用精确率/覆盖率/幻觉率，不依赖在线 LLM，可在 CI 重复运行。
//
// 口径说明：
//   - 引用 = 回答正文中的 [n]（n 为 1 基资料编号，与 message_citations.source_index 一致）；
//   - supported = 被引片段在本题 gold_indices 中；
//   - invalid   = [n] 在给定的检索片段里找不到对应 source_index（幻觉编号）；
//   - precision = supported / 去重后的引用数；
//   - coverage  = 被引到的 gold 片段数 / gold 片段总数；
//   - hallucination_rate = invalid / 引用数；
//   - link_resolvable_rate = 有 file_path 的被引片段 / 引用数。
package eval

import (
	"regexp"
	"strconv"
)

var citationPattern = regexp.MustCompile(`\[(\d{1,3})\]`)

// CitationChunk 检索片段（评测输入；file_path 可为空，表示无文件路径的网页片段）。
type CitationChunk struct {
	SourceIndex int    `json:"source_index"`
	FilePath    string `json:"file_path"`
	Content     string `json:"content"`
}

// CitationCase 一条已录制回答的评测样本。
type CitationCase struct {
	ID          string          `json:"id"`
	Question    string          `json:"question"`
	Answer      string          `json:"answer"`
	Chunks      []CitationChunk `json:"chunks"`
	GoldIndices []int           `json:"gold_indices"`
}

// CitationMetrics 汇总指标。
type CitationMetrics struct {
	Cases              int
	CasesWithCitation  int
	Citations          int
	Supported          int
	Invalid            int
	GoldTotal          int
	GoldCited          int
	Precision          float64
	Coverage           float64
	HallucinationRate  float64
	LinkResolvable     int
	LinkResolvableRate float64
}

// EvaluateCitationCases 汇总所有样本的引用指标。
func EvaluateCitationCases(cases []CitationCase) CitationMetrics {
	var m CitationMetrics
	for _, c := range cases {
		m.Cases++
		chunks := make(map[int]CitationChunk, len(c.Chunks))
		for _, ch := range c.Chunks {
			chunks[ch.SourceIndex] = ch
		}
		gold := make(map[int]bool, len(c.GoldIndices))
		for _, idx := range c.GoldIndices {
			gold[idx] = true
			m.GoldTotal++
		}
		cited := parseCitationIndices(c.Answer)
		if len(cited) > 0 {
			m.CasesWithCitation++
		}
		citedSet := make(map[int]bool, len(cited))
		for _, idx := range cited {
			if citedSet[idx] {
				continue
			}
			citedSet[idx] = true
			m.Citations++
			ch, ok := chunks[idx]
			if !ok {
				m.Invalid++
				continue
			}
			if ch.FilePath != "" {
				m.LinkResolvable++
			}
			if gold[idx] {
				m.Supported++
			}
		}
		for idx := range gold {
			if citedSet[idx] {
				m.GoldCited++
			}
		}
	}
	if m.Citations > 0 {
		m.Precision = float64(m.Supported) / float64(m.Citations)
		m.HallucinationRate = float64(m.Invalid) / float64(m.Citations)
		m.LinkResolvableRate = float64(m.LinkResolvable) / float64(m.Citations)
	}
	if m.GoldTotal > 0 {
		m.Coverage = float64(m.GoldCited) / float64(m.GoldTotal)
	}
	return m
}

// ValidateCitationCases 校验 fixture 自身一致性（gold 索引必须有对应片段、source_index 不重复）。
// 返回人类可读的问题列表；空表示通过。
func ValidateCitationCases(cases []CitationCase) []string {
	var problems []string
	for _, c := range cases {
		if c.ID == "" {
			problems = append(problems, "case 缺少 id")
		}
		seen := make(map[int]bool, len(c.Chunks))
		for _, ch := range c.Chunks {
			if ch.SourceIndex <= 0 {
				problems = append(problems, c.ID+": source_index 必须为正数")
			}
			if seen[ch.SourceIndex] {
				problems = append(problems, c.ID+": source_index 重复 "+strconv.Itoa(ch.SourceIndex))
			}
			seen[ch.SourceIndex] = true
		}
		if len(c.GoldIndices) == 0 {
			problems = append(problems, c.ID+": gold_indices 不能为空")
		}
		for _, idx := range c.GoldIndices {
			if !seen[idx] {
				problems = append(problems, c.ID+": gold 索引无对应片段 "+strconv.Itoa(idx))
			}
		}
	}
	return problems
}

// parseCitationIndices 提取 [n] 并去重（保持首次出现顺序）。
func parseCitationIndices(answer string) []int {
	matches := citationPattern.FindAllStringSubmatch(answer, -1)
	out := make([]int, 0, len(matches))
	seen := make(map[int]bool, len(matches))
	for _, m := range matches {
		n, err := strconv.Atoi(m[1])
		if err != nil || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}
