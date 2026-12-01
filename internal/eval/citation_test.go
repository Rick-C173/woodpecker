package eval

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loadCitationCases(t *testing.T) []CitationCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/citation_cases.json")
	require.NoError(t, err)
	var cases []CitationCase
	require.NoError(t, json.Unmarshal(raw, &cases))
	require.NotEmpty(t, cases)
	return cases
}

// P1-D：金标集上的回答侧引用指标门禁。
func TestCitationAccuracyEval(t *testing.T) {
	cases := loadCitationCases(t)
	require.Empty(t, ValidateCitationCases(cases), "fixture 自身必须一致")

	m := EvaluateCitationCases(cases)
	t.Logf("引用评测：%d 例 / %d 条引用 / precision=%.2f coverage=%.2f hallucination=%.2f link=%.2f",
		m.Cases, m.Citations, m.Precision, m.Coverage, m.HallucinationRate, m.LinkResolvableRate)

	assert.GreaterOrEqual(t, m.Cases, 30, "P1-D 金标集至少 30 例")
	assert.Positive(t, m.Citations)
	assert.GreaterOrEqual(t, m.Precision, 0.90, "引用精确率低于基线")
	assert.GreaterOrEqual(t, m.Coverage, 0.90, "引用覆盖率低于基线")
	assert.Zero(t, m.Invalid, "金标集不应出现越界引用编号")
	assert.Zero(t, m.HallucinationRate)
	assert.InDelta(t, 1.0, m.LinkResolvableRate, 1e-9, "金标片段必须可解析到文件路径")
}

// 解析口径：越界编号计 invalid，不进入 supported；重复引用只计一次。
func TestEvaluateCitationInvalidAndDuplicate(t *testing.T) {
	m := EvaluateCitationCases([]CitationCase{{
		ID:          "dup",
		Answer:      "正确 [1]，重复 [1]，越界 [3]。",
		Chunks:      []CitationChunk{{SourceIndex: 1, FilePath: "a.md", Content: "x"}},
		GoldIndices: []int{1},
	}})
	assert.Equal(t, 2, m.Citations)
	assert.Equal(t, 1, m.Supported)
	assert.Equal(t, 1, m.Invalid)
	assert.InDelta(t, 0.5, m.Precision, 1e-9)
	assert.InDelta(t, 0.5, m.HallucinationRate, 1e-9)
	assert.InDelta(t, 1.0, m.Coverage, 1e-9)
}

// 覆盖率：金标片段未被引用时 coverage < 1。
func TestEvaluateCitationCoverageMiss(t *testing.T) {
	m := EvaluateCitationCases([]CitationCase{{
		ID:          "miss",
		Answer:      "只引用了第一段 [1]。",
		Chunks:      []CitationChunk{{SourceIndex: 1, FilePath: "a.md"}, {SourceIndex: 2, FilePath: "b.md"}},
		GoldIndices: []int{1, 2},
	}})
	assert.InDelta(t, 0.5, m.Coverage, 1e-9)
	assert.InDelta(t, 1.0, m.Precision, 1e-9)
}

// 无引用 / 空输入不应除零。
func TestEvaluateCitationEmpty(t *testing.T) {
	m := EvaluateCitationCases(nil)
	assert.Zero(t, m.Precision)
	assert.Zero(t, m.Coverage)
	assert.Zero(t, m.HallucinationRate)

	m = EvaluateCitationCases([]CitationCase{{ID: "no-cite", Answer: "没有引用。", Chunks: nil, GoldIndices: []int{1}}})
	assert.Zero(t, m.Citations)
	assert.Zero(t, m.Coverage)
}

// fixture 校验：重复 source_index / gold 无片段必须被指出。
func TestValidateCitationCases(t *testing.T) {
	problems := ValidateCitationCases([]CitationCase{
		{ID: "dup", Chunks: []CitationChunk{{SourceIndex: 1}, {SourceIndex: 1}}, GoldIndices: []int{1}},
		{ID: "missing", Chunks: []CitationChunk{{SourceIndex: 1}}, GoldIndices: []int{2}},
		{ID: "", Chunks: []CitationChunk{{SourceIndex: 1}}, GoldIndices: []int{1}},
	})
	assert.NotEmpty(t, problems)
	assert.Contains(t, problems, "dup: source_index 重复 1")
	assert.Contains(t, problems, "missing: gold 索引无对应片段 2")
	assert.Contains(t, problems, "case 缺少 id")
}
