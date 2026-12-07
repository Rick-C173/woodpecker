package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// 引用提取：代码里的 [n] 不算引用。不剔除时示例代码会凭空产生引用，
// 甚至因"越界"触发一次多余的重试生成（评审 P1：引用提取对 arr[0] 误判）。
func TestCitationRefsSkipCode(t *testing.T) {
	answer := "配置见 [1]。\n\n" +
		"```go\n" +
		"// 取第一个元素：arr[1]、data[2]\n" +
		"v := arr[0]\n" +
		"```\n\n" +
		"行内代码 `list[4]` 也不是引用，但 [2] 是。"

	nums := citationRefNumbers(answer)
	assert.Equal(t, []int{1, 2}, nums, "只取正文里的 [1] 与 [2]")

	hits := []SearchItem{{ChunkID: 1}, {ChunkID: 2}}
	items := citationsOf(answer, hits)
	assert.Len(t, items, 2)
	assert.Equal(t, 1, items[0].SourceIndex)
	assert.Equal(t, 2, items[1].SourceIndex)

	assert.False(t, hasOutOfBoundsCitation(answer, 2), "代码块里的 [4] 不应触发重新生成")

	// 未闭合的围栏：其后全部当代码（模型被中断时的常见形态），围栏前的正文引用保留
	assert.Equal(t, []int{1}, citationRefNumbers("答案 [1]\n```go\nx := a[3]"))
	// 落单的反引号不影响正文引用
	assert.Equal(t, []int{1}, citationRefNumbers("见 [1]，这是 ` 半个反引号"))
}

// 引用编号与资料条数：越界、零、无资料。
func TestCitationRefsBounds(t *testing.T) {
	assert.Empty(t, parseCitationRefs("见 [1]", 0), "没有资料时任何编号都越界")
	assert.Empty(t, parseCitationRefs("见 [0]", 3))
	assert.Equal(t, []int{2, 1}, parseCitationRefs("先 [2] 再 [1] 又 [2]", 3), "按首次出现顺序去重")
	assert.Empty(t, parseCitationRefs("见 [4]", 3))
	assert.True(t, hasOutOfBoundsCitation("见 [4]", 3))
	assert.False(t, hasOutOfBoundsCitation("见 [3]", 3))
	assert.False(t, hasOutOfBoundsCitation("没有引用", 3))
	assert.True(t, hasOutOfBoundsCitation("见 [1]", 0))
}
