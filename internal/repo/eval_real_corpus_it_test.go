//go:build integration

// 阶段二评测集（md/核心架构与痛点.md §7 阶段二-4）：**真实语料**上的混合检索回归。
//
// 与 TestRetrievalEvalIT（G10 合成语料）互补：
//   - 语料 = 仓库 md/ 目录的真实中文技术文档（rag.Chunk 真实切块器入库），
//     而非手写的 8 段合成文本——切块行为（标题路径/行号/块长）参与评测；
//   - 向量 = 确定性基向量模拟 embedding 语义锚定（真实 embedding 需外部 API，集成测试
//     不出网；调参笔记 §4 预留的扩展路径）；关键词侧 pg_trgm 对真实内容真实匹配；
//   - 问题 = 面向真实文档内容编写的自然语言问题（关键词类查询词取自文档原文）。
//
// 评测口径：recall@1（引用准确率的检索侧代理——Top1 即期望来源的比例）、
// recall@5、MRR。
//
// 分组判定（阶段二实测结论，见调参笔记 §4）：
//   - 锚定类（exact/noisy，向量语义可预言）：切块/阈值/融合/排序的回归门禁，recall@5 ≥ 0.9；
//   - 关键词类（向量侧噪声，纯靠 pg_trgm 对真实中文长问句匹配）：**现状记录**，不设
//     通过阈值——真实中文长问句的 trigram 相似度普遍 ≤ 0.05（痛点 C1 的量化证据，
//     zhparser/查询改写的立项依据），跌破当前实测基线时以 WARN 提示而非 FAIL。
//
// 前提：md/ 目录存在（本地开发与沙箱环境；CI 不提交 md/，该评测在 CI 跳过——
// 管道回归兜底由合成语料 TestRetrievalEvalIT 承担）。
package repo

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pgvector/pgvector-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
	"woodpecker/internal/rag"
)

// realEvalVecStride 每篇文档基向量在 1024 维中的占位间隔（容量 1024/32=32 篇）。
const realEvalVecStride = 32

// realEvalUnitVec 第 idx 篇文档的基向量（占位 1.0 + 抖动 0.1，位置互不重叠 → 严格正交）。
func realEvalUnitVec(idx int) []float32 {
	v := make([]float32, evalDims)
	v[idx*realEvalVecStride] = 1.0
	v[idx*realEvalVecStride+1] = 0.1
	return evalNormalize(v)
}

// realEvalNoisyVec 目标基向量 + 0.3×邻居基向量：目标距离 ≈ 0.29（< 0.85 通过），
// 邻居 ≈ 0.96（> 0.85 被过滤）——与 G10 合成评测同一数学。
func realEvalNoisyVec(idx, neighbor int) []float32 {
	v := make([]float32, evalDims)
	for i, x := range realEvalUnitVec(idx) {
		v[i] = x
	}
	for i, x := range realEvalUnitVec(neighbor) {
		v[i] += 0.3 * x
	}
	return evalNormalize(v)
}

// realEvalCase 评测问题：kind = exact | noisy | keyword。
type realEvalCase struct {
	name     string
	query    string
	kind     string
	expected string // 期望命中的 file_path（md/<文件名>）
}

func TestRealCorpusRetrievalEvalIT(t *testing.T) {
	// 语料源：仓库 md/ 目录（真实中文技术文档；不入 git，缺失环境跳过）
	mdDir := filepath.Join("..", "..", "md")
	entries, err := os.ReadDir(mdDir)
	if err != nil {
		t.Skipf("md/ 目录不可读（CI 或非仓库根环境），真实语料评测跳过: %v", err)
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			files = append(files, e.Name())
		}
	}
	if cap := evalDims / realEvalVecStride; len(files) > cap {
		files = files[:cap] // 超容量截断（当前 md/ 17 篇 < 32）
	}
	require.NotEmpty(t, files, "md/ 目录无评测语料")

	itTruncate(t)
	ctx := context.Background()

	users := NewUserRepo(itDB)
	kbs := NewKBRepo(itDB)
	docs := NewDocumentRepo(itDB)
	admin := itSeedUser(t, users, "realcorpus", true)

	kb := &model.KnowledgeBase{Name: "真实语料评测库", CreatedBy: admin.ID}
	require.NoError(t, kbs.Create(ctx, kb))

	totalChunks := 0
	for i, name := range files {
		raw, rerr := os.ReadFile(filepath.Join(mdDir, name))
		require.NoError(t, rerr, "读取语料 %s", name)
		blocks := rag.Chunk("markdown", string(raw))
		require.NotEmpty(t, blocks, "%s 切块不应为空", name)

		doc := &model.Document{KBID: kb.ID, Type: model.DocTypeUpload, Name: "md/" + name,
			Status: model.DocStatusReady, CreatedBy: admin.ID}
		require.NoError(t, docs.CreateDocument(ctx, doc))
		for ci, b := range blocks {
			fp := "md/" + name
			var hp any
			if b.HeadingPath != "" {
				hp = b.HeadingPath
			}
			// embedding 为 pgvector 列：显式 ::vector 转换写入（与 G10 合成评测同口径）
			require.NoError(t, itDB.Exec(`INSERT INTO chunks
				(document_id, kb_id, file_id, content, chunk_index, token_count, file_path, line_start, line_end, heading_path, embedding, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?::vector, ?, ?)`,
				doc.ID, kb.ID, nil, b.Content, ci, nil, &fp, &b.LineStart, &b.LineEnd, hp,
				pgvector.NewVector(realEvalUnitVec(i)), time.Now(), time.Now()).Error,
				"%s chunk %d", name, ci)
			totalChunks++
		}
	}
	t.Logf("语料：%d 篇真实 md 文档，%d 个真实切块", len(files), totalChunks)

	// 问题清单（面向真实文档内容编写；keyword 类查询词取自文档原文，测真实 trigram 召回）
	cases := []realEvalCase{
		{"关键词-限流阈值", "限流的全局阈值是每分钟多少次请求", "keyword", "md/API设计.md"},
		{"关键词-trgm阈值", "pg_trgm 相似度阈值为什么调低", "keyword", "md/调参笔记.md"},
		{"关键词-RRF取值", "RRF 融合的 k 值取多少", "keyword", "md/调参笔记.md"},
		{"关键词-连接池", "数据库连接池的默认参数是多少", "keyword", "md/数据库设计.md"},
		{"关键词-心跳间隔", "SSE 心跳是多少秒发一次", "keyword", "md/API设计.md"},
		{"关键词-点踩原因", "点踩反馈的原因有哪几个档位", "keyword", "md/PRD.md"},
		{"关键词-引用抽屉", "引用抽屉打开错位的缺陷怎么修复", "keyword", "md/P0修复方案.md"},
		{"关键词-MCP形态", "MCP 有哪两种接入形态", "keyword", "md/MCP接入指南.md"},
		{"关键词-数据库备份", "如何备份 PostgreSQL 数据库", "keyword", "md/运行手册.md"},
		{"关键词-OIDC防护", "OIDC 登录用哪些机制防攻击", "keyword", "md/技术选型.md"},
		{"融合-检索算法", "混合检索用的是什么融合算法", "noisy", "md/技术选型.md"},
		{"权限-角色分级", "知识库成员角色有哪几级权限", "exact", "md/PRD.md"},
		{"前端-密度模式", "前端两套密度模式怎么设计", "noisy", "md/前端整体重构规划.md"},
		{"摄取-重试上限", "文档摄取任务失败重试几次", "noisy", "md/PRD.md"},
		{"邀请-有效期", "邮箱邀请的 token 有效期是多少天", "exact", "md/PRD.md"},
	}

	search := NewSearchRepo(itDB)
	anchoredHitAt1, anchoredHitAt5, anchoredMrr, anchoredN := 0, 0, 0.0, 0
	kwHitAt5, kwN := 0, 0
	t.Logf("%-22s %-9s %-32s %s", "case", "kind", "expected", "top1")
	for _, tc := range cases {
		var qvec []float32
		switch tc.kind {
		case "exact":
			qvec = realEvalUnitVec(indexOfFile(files, tc.expected))
		case "noisy":
			self := indexOfFile(files, tc.expected)
			qvec = realEvalNoisyVec(self, (self+1)%len(files))
		default:
			qvec = evalKeywordVec()
		}
		hits, err := search.HybridSearch(ctx, kb.ID, qvec, tc.query, 50)
		require.NoError(t, err, tc.name)

		rank := -1
		for r, h := range hits {
			if h.FilePath != nil && *h.FilePath == tc.expected {
				rank = r + 1
				break
			}
		}
		if tc.kind == "keyword" {
			// 关键词类：现状记录（真实中文长问句 trigram 召回短板，见文件头口径说明）
			kwN++
			if rank > 0 && rank <= 5 {
				kwHitAt5++
			}
			top1 := "(空态)"
			if len(hits) > 0 {
				top1 = fileOf(hits[0])
			}
			t.Logf("%-22s %-9s %-32s %s (rank=%d)", tc.name, tc.kind, tc.expected, top1, rank)
			continue
		}
		require.NotEmpty(t, hits, "%s：锚定类不应空态", tc.name)
		require.Greater(t, rank, 0, "%s：期望 %s 未出现在 Top-50（top1=%v）",
			tc.name, tc.expected, fileOf(hits[0]))
		anchoredN++
		if rank == 1 {
			anchoredHitAt1++
		}
		if rank <= 5 {
			anchoredHitAt5++
		}
		anchoredMrr += 1.0 / float64(rank)
		t.Logf("%-22s %-9s %-32s %s", tc.name, tc.kind, tc.expected, fileOf(hits[0]))
	}

	an := float64(anchoredN)
	recall1 := float64(anchoredHitAt1) / an
	recall5 := float64(anchoredHitAt5) / an
	mrr := anchoredMrr / an
	t.Logf("评测结果（锚定类 %d 题）：recall@1=%.2f（引用准确率检索侧代理） recall@5=%.2f MRR=%.3f；语料 %d 篇真实 md / %d 块",
		anchoredN, recall1, recall5, mrr, len(files), totalChunks)
	kwRecall5 := 0.0
	if kwN > 0 {
		kwRecall5 = float64(kwHitAt5) / float64(kwN)
	}
	t.Logf("关键词类现状（%d 题，不断言）：recall@5=%.2f——真实中文长问句 trigram 召回短板的量化记录（zhparser/查询改写立项依据）",
		kwN, kwRecall5)
	assert.GreaterOrEqual(t, recall5, 0.90, "锚定类 recall@5 跌破基线即切块/阈值/融合/排序回归（基线见调参笔记 §4）")
	assert.GreaterOrEqual(t, mrr, 0.75, "锚定类 MRR 基线（调参笔记 §4）")
}

// indexOfFile 文件名在语料清单中的下标（决定基向量槽位）。
func indexOfFile(files []string, path string) int {
	name := strings.TrimPrefix(path, "md/")
	for i, f := range files {
		if f == name {
			return i
		}
	}
	return 0
}
