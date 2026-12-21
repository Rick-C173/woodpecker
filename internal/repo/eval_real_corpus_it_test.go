//go:build integration

// 阶段二评测集（md/核心架构与痛点.md §7 阶段二-4）：**真实语料**上的混合检索回归。
//
// 与 TestRetrievalEvalIT（G10 合成语料）互补：
//   - 语料 = testdata/real_corpus 的 15 篇真实中文技术文档快照（P1-B 冻结；rag.Chunk
//     真实切块入库），快照缺失时回退仓库 md/；快照随仓库提交，CI 可复跑；
//   - 向量 = 确定性基向量模拟 embedding 语义锚定（真实 embedding 需外部 API，集成测试
//     不出网；调参笔记 §4 预留的扩展路径）；关键词侧 pg_trgm 对真实内容真实匹配；
//   - 问题 = 34 个关键词类 + 5 个锚定类自然语言问题。
//
// 评测口径：recall@1（引用准确率的检索侧代理——Top1 即期望来源的比例）、
// recall@5、MRR。
//
// 分组判定（阶段二/P1-B 实测结论，见调参笔记 §4）：
//   - 锚定类（exact/noisy，向量语义可预言）：切块/阈值/融合/排序的回归门禁，recall@5 ≥ 0.9；
//   - 关键词类（向量侧噪声，纯靠 pg_trgm 对真实中文长问句匹配）：冻结基线 2/34
//     （recall@5=0.06），跌破即 FAIL；EVAL_REWRITE=1 时用 testdata/eval_rewrites.json
//     做改写 A/B（当前夹具 9/34，recall@5=0.26）。
package repo

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
	"woodpecker/internal/rag"
)

// realEvalVecStride 每篇文档基向量在 1024 维中的占位间隔（容量 1024/32=32 篇）。
const realEvalVecStride = 32

// keywordHitAt5Floor 关键词类 recall@5 冻结基线：34 题命中 14 题（recall@5=0.41）。
// 用命中数而非浮点数做门禁，避免 14/34 的精度误差。改写/分词实验以本值为对照；跌破即回退。
//
// 沿革：2026-12-01（P1-B）基线 2/34——关键词一路是 similarity(content, q) > 0.05，真实中文长句
// 几乎不命中；2026-12-05 关键词一路重写为「拆项子串命中 + 汉字三字组计数 + word_similarity 模糊」
// 后升到 14/34，SQLite 与 PostgreSQL 实测一致（md/调参笔记.md §4、§5）。
const keywordHitAt5Floor = 14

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
	// 语料源（P1-B 冻结基线）：优先 testdata/real_corpus 快照（入库、CI 可跑），
	// 快照缺失时回退仓库 md/（本地开发）。
	snapshotDir := filepath.Join("testdata", "real_corpus")
	mdDir := filepath.Join("..", "..", "md")
	corpusDir := snapshotDir
	entries, err := os.ReadDir(corpusDir)
	if err != nil || len(entries) == 0 {
		corpusDir = mdDir
		entries, err = os.ReadDir(corpusDir)
	}
	if err != nil {
		t.Skipf("评测语料不可读（快照与 md/ 均缺失），真实语料评测跳过: %v", err)
	}
	t.Logf("语料源：%s", corpusDir)
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			files = append(files, e.Name())
		}
	}
	if cap := evalDims / realEvalVecStride; len(files) > cap {
		files = files[:cap] // 超容量截断（当前快照 15 篇 < 32）
	}
	require.NotEmpty(t, files, "评测语料为空")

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
		raw, rerr := os.ReadFile(filepath.Join(corpusDir, name))
		require.NoError(t, rerr, "读取语料 %s", name)
		blocks := rag.Chunk("markdown", string(raw))
		require.NotEmpty(t, blocks, "%s 切块不应为空", name)

		doc := &model.Document{KBID: kb.ID, Type: model.DocTypeUpload, Name: "md/" + name,
			Status: model.DocStatusReady, CreatedBy: admin.ID}
		require.NoError(t, docs.CreateDocument(ctx, doc))
		for ci, b := range blocks {
			fp := "md/" + name
			var hp *string
			if b.HeadingPath != "" {
				hp = &b.HeadingPath
			}
			itInsertChunk(t, itDB, &model.Chunk{
				DocumentID: doc.ID, KBID: kb.ID, Content: b.Content, ChunkIndex: ci,
				FilePath: &fp, LineStart: &b.LineStart, LineEnd: &b.LineEnd,
				HeadingPath: hp, Embedding: realEvalUnitVec(i),
			})
			totalChunks++
		}
	}
	t.Logf("语料：%d 篇真实 md 文档，%d 个真实切块", len(files), totalChunks)

	// 问题清单（面向真实文档内容编写；keyword 类查询词取自文档原文，测真实 trigram 召回）。
	// P1-B：keyword 题集扩到 30+，基线以本文件与调参笔记 §4 的单一数字为准。
	cases := []realEvalCase{
		{"关键词-限流阈值", "限流的全局阈值是每分钟多少次请求", "keyword", "md/API设计.md"},
		{"关键词-trgm阈值", "pg_trgm 相似度阈值为什么调低", "keyword", "md/调参笔记.md"},
		{"关键词-RRF取值", "RRF 融合的 k 值取多少", "keyword", "md/调参笔记.md"},
		{"关键词-连接池", "数据库连接池的默认参数是多少", "keyword", "md/数据库设计.md"},
		{"关键词-心跳间隔", "SSE 心跳是多少秒发一次", "keyword", "md/API设计.md"},
		{"关键词-点踩原因", "点踩反馈的原因有哪几个档位", "keyword", "md/PRD.md"},
		{"关键词-页面拆分", "前端超长页面按什么思路拆分", "keyword", "md/前端体验改进方案.md"},
		{"关键词-MCP形态", "MCP 有哪两种接入形态", "keyword", "md/MCP接入指南.md"},
		{"关键词-数据库备份", "如何备份 PostgreSQL 数据库", "keyword", "md/运行手册.md"},
		{"关键词-OIDC防护", "OIDC 登录用哪些机制防攻击", "keyword", "md/技术选型.md"},
		{"关键词-库可见性", "知识库可见性私有和全员可见怎么区分", "keyword", "md/PRD.md"},
		{"关键词-用户组授权", "用户组授权与直接授权的角色怎么取", "keyword", "md/开发计划.md"},
		{"关键词-审计动作数", "审计动作枚举一共覆盖了多少项", "keyword", "md/开发计划.md"},
		{"关键词-上传大小", "单个上传文件的大小上限是多少", "keyword", "md/PRD.md"},
		{"关键词-仓库文件上限", "单个 Git 仓库最多允许多少个文件", "keyword", "md/PRD.md"},
		{"关键词-切块长度", "切块的最大长度是多少 rune", "keyword", "md/调参笔记.md"},
		{"关键词-切块重叠", "递归字符切块的重叠窗口是多少", "keyword", "md/调参笔记.md"},
		{"关键词-向量阈值", "向量余弦距离阈值取多少", "keyword", "md/调参笔记.md"},
		{"关键词-rerank降级", "rerank 未配置或失败时怎么降级", "keyword", "md/调参笔记.md"},
		{"关键词-引用条数", "问答引用最多返回几条依据", "keyword", "md/核心架构与痛点.md"},
		{"关键词-Token上限", "每个用户最多可以创建多少个 API Token", "keyword", "md/开发计划.md"},
		{"关键词-邀请有效期", "邮箱邀请的 token 有效期是多少天", "keyword", "md/PRD.md"},
		{"关键词-改密失效", "修改密码后旧的 JWT 是否立即失效", "keyword", "md/API设计.md"},
		{"关键词-僵尸超时", "worker 僵尸任务的心跳超时默认几分钟", "keyword", "md/运行手册.md"},
		{"关键词-密度模式", "前端普通用户和管理端的密度模式怎么区分", "keyword", "md/前端架构设计.md"},
		{"关键词-命令面板", "命令面板的全局快捷键是什么", "keyword", "md/前端架构设计.md"},
		{"关键词-历史条数", "多轮问答固定携带最近多少条历史消息", "keyword", "md/核心架构与痛点.md"},
		{"关键词-source_index", "引用契约里的 source_index 是什么含义", "keyword", "md/API设计.md"},
		{"关键词-迁移回滚", "迁移没有 down 脚本时如何回滚", "keyword", "md/运行手册.md"},
		{"关键词-Redis高可用", "Redis 单点有哪些高可用建议", "keyword", "md/运行手册.md"},
		{"关键词-WORKER_ID", "多副本 worker 为什么必须设置唯一标识", "keyword", "md/运行手册.md"},
		{"关键词-反馈统计", "反馈统计接口按哪些维度聚合", "keyword", "md/API设计.md"},
		{"关键词-多租户", "系统是否支持多租户和计费配额", "keyword", "md/PRD.md"},
		{"关键词-PDF", "PDF 和 Office 文档接入是否已支持", "keyword", "md/PRD.md"},
		{"融合-检索算法", "混合检索用的是什么融合算法", "noisy", "md/技术选型.md"},
		{"权限-角色分级", "知识库成员角色有哪几级权限", "exact", "md/PRD.md"},
		{"前端-密度模式", "前端两套密度模式怎么设计", "noisy", "md/前端架构设计.md"},
		{"摄取-重试上限", "文档摄取任务失败重试几次", "noisy", "md/PRD.md"},
		{"邀请-有效期", "邮箱邀请的 token 有效期是多少天", "exact", "md/PRD.md"},
	}

	// P1-B 改写对照：EVAL_REWRITE=1/on 时用 testdata/eval_rewrites.json 的改写结果
	// 替换 keyword 参数（向量侧保持合成噪声），用于改写前后 A/B；默认关闭。
	useRewrites := strings.EqualFold(os.Getenv("EVAL_REWRITE"), "on") || os.Getenv("EVAL_REWRITE") == "1"
	rewrites := loadEvalRewrites(t)
	if useRewrites {
		t.Logf("改写对照已启用：%d 条 fixture", len(rewrites))
	}
	for _, tc := range cases {
		require.Contains(t, files, strings.TrimPrefix(tc.expected, "md/"), "评测期望文件不在语料快照中：%s", tc.expected)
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
		query := tc.query
		if useRewrites {
			if rw, ok := rewrites[tc.name]; ok && strings.TrimSpace(rw) != "" {
				query = strings.TrimSpace(rw)
			}
		}
		hits, err := search.HybridSearch(ctx, kb.ID, qvec, query, 50, 0, SearchThresholds{})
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
	if useRewrites {
		t.Logf("关键词类·改写对照（%d 题，未改写基线 %d/%d）：recall@5=%.2f——查询改写产物是关键词串，关键词一路应明显优于未改写",
			kwN, keywordHitAt5Floor, kwN, kwRecall5)
	} else {
		t.Logf("关键词类现状（%d 题，基线 %d/%d）：recall@5=%.2f——自然语言长句只靠关键词一路的召回；剩余缺口靠向量一路与查询改写补",
			kwN, keywordHitAt5Floor, kwN, kwRecall5)
	}
	assert.GreaterOrEqual(t, recall5, 0.90, "锚定类 recall@5 跌破基线即切块/阈值/融合/排序回归（基线见调参笔记 §4）")
	assert.GreaterOrEqual(t, mrr, 0.75, "锚定类 MRR 基线（调参笔记 §4）")
	if useRewrites {
		assert.Greater(t, kwHitAt5, keywordHitAt5Floor, "改写夹具应优于未改写基线；否则说明 fixture 或评测口径失效")
	} else {
		assert.GreaterOrEqual(t, kwHitAt5, keywordHitAt5Floor, "关键词类命中数跌破冻结基线（改写 A/B 以本值为对照）")
	}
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

// loadEvalRewrites 读取改写夹具（P1-B；文件缺失返回空，不阻断默认评测）。
func loadEvalRewrites(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "eval_rewrites.json"))
	if err != nil {
		return nil
	}
	var m map[string]string
	require.NoError(t, json.Unmarshal(raw, &m), "解析 testdata/eval_rewrites.json")
	return m
}
