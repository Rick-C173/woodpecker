// 本文件由 chat.go 拆分（阶段四-11）：引用提取与展示（审计 P1-16）主题。
package service

import (
	"regexp"
	"strconv"
	"strings"

	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// CitationItem 引用条目（API设计.md §4 citations 帧）。
type CitationItem struct {
	// 引用序号（按回答中 [n] 首次出现顺序，从 1 开始）
	Seq int `json:"seq"`
	// 正文 [n] 的原始资料编号（1 基，与【资料】块编号一致）。
	// 0 = 历史数据未知（阶段二前的落库引用无此信息）。
	SourceIndex int `json:"source_index"`
	// 来源文档 ID
	DocumentID int64 `json:"document_id"`
	// 来源分块 ID
	ChunkID int64 `json:"chunk_id"`
	// 代码/文件路径（url 类型文档为 null）
	FilePath *string `json:"file_path"`
	// 起始行（1-based，url 类型为 null）
	LineStart *int `json:"line_start"`
	// 结束行（含）
	LineEnd *int `json:"line_end"`
	// Markdown 标题路径（如 设计 > 限流），代码文件为 null
	HeadingPath *string `json:"heading_path"`
	// 网页原文 URL（仅 url 类型文档）
	SourceURL *string `json:"source_url"`
	// 来源分块内容快照
	Snippet string `json:"snippet"`
}

// citationsOf 回答中被引用的检索命中 → 引用条目（审计 P1-16）。
//
// 旧实现无条件把全部命中（≤5 条）当作引用发送、Seq 按检索排名编号，
// 与回答正文里的 [n] 完全脱钩：回答只用 [2] 时前端仍展示 5 条、且编号对不上。
// 新语义：只取回答中标注过且未越界的编号，Seq 按「回答中首次出现顺序」从 1 重新编号，
// 未被引用的命中一律不发（Seq 与正文 [n] 的对应关系由前端按 seq 展示，故必须重排）。
func citationsOf(answer string, hits []SearchItem) []CitationItem {
	refs := parseCitationRefs(answer, len(hits))
	items := make([]CitationItem, 0, len(refs))
	for i, ref := range refs {
		h := hits[ref-1] // ref 是资料编号（1 基），转成 hits 下标
		items = append(items, CitationItem{
			Seq: i + 1, SourceIndex: ref, DocumentID: h.DocumentID, ChunkID: h.ChunkID,
			FilePath: h.FilePath, LineStart: h.LineStart, LineEnd: h.LineEnd,
			HeadingPath: h.HeadingPath, SourceURL: redactSourceURL(h.SourceURL), Snippet: h.Content,
		})
	}
	return items
}

// citationModels 引用落库模型。
func citationModels(messageID int64, items []CitationItem) []model.MessageCitation {
	cs := make([]model.MessageCitation, 0, len(items))
	for _, it := range items {
		snippet := it.Snippet
		cs = append(cs, model.MessageCitation{
			MessageID: messageID, DocumentID: it.DocumentID, Seq: it.Seq, SourceIndex: it.SourceIndex,
			ChunkID:  it.ChunkID,
			FilePath: it.FilePath, LineStart: it.LineStart, LineEnd: it.LineEnd,
			HeadingPath: it.HeadingPath, SourceURL: it.SourceURL, Snippet: &snippet,
		})
	}
	return cs
}

// citationItem 引用行 → API 条目。
func citationItem(r repo.CitationRow) CitationItem {
	it := CitationItem{
		Seq: r.Seq, SourceIndex: r.SourceIndex, DocumentID: r.DocumentID, ChunkID: r.ChunkID,
		FilePath: r.FilePath, LineStart: r.LineStart, LineEnd: r.LineEnd,
		HeadingPath: r.HeadingPath, SourceURL: redactSourceURL(r.SourceURL),
	}
	if r.Snippet != nil {
		it.Snippet = *r.Snippet
	}
	return it
}

// citationRefRe 回答中的引用标注 [编号]。
var citationRefRe = regexp.MustCompile(`\[(\d+)\]`)

// citationRefNumbers 回答中所有 [n] 标记的编号序列（去重前，按出现顺序；非法数字丢弃）。
// 先剔除代码块与行内代码：`arr[1]`、`data["k"]`、示例代码里的 `[1]` 都是代码，不是引用；
// 不剔除时会凭空产生引用，甚至因"越界"触发一次多余的重试生成。
func citationRefNumbers(answer string) []int {
	matches := citationRefRe.FindAllStringSubmatch(stripCodeSpans(answer), -1)
	nums := make([]int, 0, len(matches))
	for _, m := range matches {
		num, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		nums = append(nums, num)
	}
	return nums
}

// stripCodeSpans 把围栏代码块与行内代码替换成空格（保留长度大致不变不影响其它逻辑）；
// 围栏块整段替换，行内代码只替换反引号内的内容。
func stripCodeSpans(s string) string {
	if !strings.Contains(s, "`") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for {
		start := strings.Index(s, "```")
		if start < 0 {
			break
		}
		b.WriteString(stripInlineCode(s[:start]))
		rest := s[start+3:]
		// 围栏结束标记：同起点的下一个 ```（允许语言标注在首行）
		if end := strings.Index(rest, "```"); end >= 0 {
			s = rest[end+3:]
			b.WriteByte('\n')
			continue
		}
		s = "" // 未闭合的围栏：其后全部视为代码
		break
	}
	b.WriteString(stripInlineCode(s))
	return b.String()
}

// stripInlineCode 去掉一对反引号内的内容；落单的反引号原样保留。
func stripInlineCode(s string) string {
	if !strings.Contains(s, "`") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for {
		open := strings.Index(s, "`")
		if open < 0 {
			b.WriteString(s)
			return b.String()
		}
		end := strings.Index(s[open+1:], "`")
		if end < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:open])
		b.WriteByte(' ')
		s = s[open+1+end+1:]
	}
}

// parseCitationRefs 从回答正文提取 [n] 引用标记，按首次出现顺序去重，
// 过滤越界编号（n < 1 || n > maxRef），返回编号序列（n 本身，不是 hits 下标）。
// maxRef 为资料条数；maxRef <= 0 表示本次没有资料，任何编号都视为越界（返回空）。
func parseCitationRefs(answer string, maxRef int) []int {
	if maxRef <= 0 {
		return nil
	}
	nums := citationRefNumbers(answer)
	if len(nums) == 0 {
		return nil
	}
	seen := make(map[int]struct{}, len(nums))
	refs := make([]int, 0, len(nums))
	for _, num := range nums {
		if num < 1 || num > maxRef {
			continue // 越界编号不产生引用（由输出校验触发重新生成）
		}
		if _, dup := seen[num]; dup {
			continue
		}
		seen[num] = struct{}{}
		refs = append(refs, num)
	}
	return refs
}

// hasOutOfBoundsCitation 回答中的 [编号] 是否超出资料范围（输出校验，FR-07）。
// 复用 parseCitationRefs 的过滤规则：正文里出现过的不同编号数与过滤后的有效编号数
// 不一致，说明模型引用了不存在的资料 → 需要重新生成一次。
func hasOutOfBoundsCitation(answer string, n int) bool {
	nums := citationRefNumbers(answer)
	if len(nums) == 0 {
		return false
	}
	if n == 0 {
		return true // 无资料时不应出现任何编号引用
	}
	distinct := make(map[int]struct{}, len(nums))
	for _, num := range nums {
		distinct[num] = struct{}{}
	}
	return len(distinct) != len(parseCitationRefs(answer, n))
}

// mergeContinueSources 构造续写专用稳定资料表：
// 旧正文里的 [n] 与原 message_citations.source_index 绑定，新检索命中与旧引用快照按 ChunkID 去重后填入剩余槽位；
// 返回稠密切片使【资料】prompt 编号、续写模型看到的编号与 citationsOf(combined, sources) 三者下标严格一致。
func mergeContinueSources(oldCites []repo.CitationRow, newHits []SearchItem) []SearchItem {
	if len(oldCites) == 0 {
		return newHits
	}
	items := make([]SearchItem, 0, len(oldCites)+len(newHits))
	chunkIdx := map[int64]int{}
	prefPos := map[int]int{}  // 1 基期望槽位 → items 下标
	itemPref := map[int]int{} // items 下标 → 已分配的优先槽位（保证一个条目只占一个优先槽）

	addItem := func(h SearchItem) int {
		if h.ChunkID != 0 {
			if idx, ok := chunkIdx[h.ChunkID]; ok {
				return idx
			}
		}
		idx := len(items)
		items = append(items, h)
		if h.ChunkID != 0 {
			chunkIdx[h.ChunkID] = idx
		}
		return idx
	}

	for _, c := range oldCites {
		h := SearchItem{
			DocumentID: c.DocumentID, ChunkID: c.ChunkID, FilePath: c.FilePath,
			LineStart: c.LineStart, LineEnd: c.LineEnd, HeadingPath: c.HeadingPath, SourceURL: c.SourceURL,
		}
		if c.Snippet != nil {
			h.Content = *c.Snippet
		}
		idx := addItem(h)
		if c.SourceIndex >= 1 && c.SourceIndex <= 200 {
			_, posTaken := prefPos[c.SourceIndex]
			_, itemHasPref := itemPref[idx]
			if !posTaken && !itemHasPref {
				prefPos[c.SourceIndex] = idx
				itemPref[idx] = c.SourceIndex
			}
		}
	}

	for _, nh := range newHits {
		addItem(nh)
	}

	// 两遍分配避免「补空槽抢走后面预留槽位的条目」：先落所有可容纳入数组的优先槽，再用单调指针填补剩余空槽。
	out := make([]SearchItem, len(items))
	used := make([]bool, len(items))
	filled := make([]bool, len(items))
	for pos, pi := range prefPos {
		if pos >= 1 && pos <= len(items) && !used[pi] {
			out[pos-1] = items[pi]
			used[pi] = true
			filled[pos-1] = true
		}
	}
	next := 0
	for pos := 0; pos < len(items); pos++ {
		if filled[pos] {
			continue
		}
		for next < len(items) && used[next] {
			next++
		}
		out[pos] = items[next]
		used[next] = true
	}
	return out
}
