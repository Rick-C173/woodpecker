//go:build integration

// G10 检索评测集（md/功能缺口实施方案.md §3）：确定性合成语料上的混合检索回归。
//
// 语料构造保证结果可精确预言：
//   - 向量侧：每篇文档一组 1024 维正交基向量——相关查询余弦距离 ≈ 0（< 0.85 通过），
//     无关文档 ≈ √2（被阈值过滤）；带干扰的查询仅污染一篇邻居，仍以目标文档胜出；
//   - 关键词侧：pg_trgm similarity > 0.05 的中文兜底路径——均匀噪声向量对全部文档
//     距离 ≈ 1（> 0.85，向量侧为空），仅关键词命中。
//
// 评测口径（调参笔记 §4）：10 个预设问题（接口用法 / 设计原因 / 报错排查 / 功能定位 /
// 文档查阅五类），断言期望 file_path 出现在 Top-5；recall@5 < 0.9 即检索管道回归
// （合成语料应接近满分——真实 embedding 语料的质量评测另行扩展，见调参笔记）。
package repo

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/pgvector/pgvector-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
)

const evalDims = 1024

// evalDoc 语料文档：keyword 为主命中词（正文与查询共享），content 为中文关键词密集文本。
type evalDoc struct {
	path    string
	content string
}

func evalNormalize(v []float32) []float32 {
	var n float64
	for _, x := range v {
		n += float64(x) * float64(x)
	}
	n = math.Sqrt(n)
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = float32(float64(x) / n)
	}
	return out
}

// evalUnitVec 第 idx 篇文档的基向量（占位 1.0 + 正交抖动 0.1，位置互不重叠 → 严格正交）。
func evalUnitVec(idx int) []float32 {
	v := make([]float32, evalDims)
	v[idx*128] = 1.0
	v[idx*128+1] = 0.1
	return evalNormalize(v)
}

// evalExactVec 精确查询向量：= 目标文档基向量（余弦距离 ≈ 0）。
func evalExactVec(idx int) []float32 { return evalUnitVec(idx) }

// evalNoisyVec 带干扰查询：目标基向量 + 0.3×邻居基向量——目标距离 ≈ 0.29 仍居首，
// 邻居距离 ≈ 0.96 > 0.85 被过滤（向量侧不会误召回）。
func evalNoisyVec(idx, neighbor int) []float32 {
	v := make([]float32, evalDims)
	for i, x := range evalUnitVec(idx) {
		v[i] = x
	}
	for i, x := range evalUnitVec(neighbor) {
		v[i] += 0.3 * x
	}
	return evalNormalize(v)
}

// evalKeywordVec 关键词兜底查询：均匀向量对全部文档距离 ≈ 1（> 0.85，向量侧为空）。
func evalKeywordVec() []float32 {
	v := make([]float32, evalDims)
	for i := range v {
		v[i] = 1.0
	}
	return evalNormalize(v)
}

func TestRetrievalEvalIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()

	users := NewUserRepo(itDB)
	kbs := NewKBRepo(itDB)
	docs := NewDocumentRepo(itDB)
	admin := itSeedUser(t, users, "evaluser", true)

	kb := &model.KnowledgeBase{Name: "评测库", CreatedBy: admin.ID}
	require.NoError(t, kbs.Create(ctx, kb))

	corpus := []evalDoc{
		{path: "internal/middleware/ratelimit.go", content: "固定窗口限流中间件：按时间窗口维护请求计数器，超过阈值直接拒绝。窗口切换时计数器清零，实现简单但存在边界突刺。"},
		{path: "internal/service/auth.go", content: "登录认证实现：校验用户名与密码，argon2id 哈希比对；密码连续错误超过阈值触发账号锁定，锁定期间拒绝登录。"},
		{path: "internal/worker/pipeline.go", content: "摄取管道：拉取文档内容后切块，批量调用向量化模型生成 embedding，写入向量库；任务经队列异步执行并支持失败重试。"},
		{path: "internal/repo/search.go", content: "混合检索 SQL：向量近邻与关键词相似度两路召回，RRF 融合排序；向量走 pgvector 余弦距离阈值，关键词走 trigram 相似度阈值。"},
		{path: "internal/handler/router.go", content: "HTTP 路由注册：按业务域分组挂载端点，认证、限流、审计日志中间件按顺序装配；管理端路由单独分组并强制管理员权限。"},
		{path: "internal/mail/mail.go", content: "邮件发送实现：SMTP 拨号携带认证信息，构造 MIME 报文；邀请邮件含一次性注册链接，发送失败降级为明文链接由管理员转发。"},
		{path: "internal/crypto/aesgcm.go", content: "对称加密组件：AES-256-GCM 加解密模型密钥与 Git 凭证，密钥来自环境变量；密文带随机 nonce，解密失败返回错误。"},
		{path: "internal/jwt/jwt.go", content: "JWT 令牌签发与校验：claims 携带用户 ID 与管理员标记；token_version 变更或密码修改后旧令牌立即过期失效。"},
	}
	for i, d := range corpus {
		doc := &model.Document{KBID: kb.ID, Type: model.DocTypeUpload, Name: d.path, Status: model.DocStatusReady, CreatedBy: admin.ID}
		require.NoError(t, docs.CreateDocument(ctx, doc))
		for c := 0; c < 2; c++ {
			content := d.content
			if c == 1 {
				content = d.content + "（续）本节为该主题的补充说明与边界条件描述。"
			}
			fp := d.path
			// embedding 为 pgvector 列：与 repo.insertChunks 相同，显式 ::vector 转换写入
			require.NoError(t, itDB.Exec(`INSERT INTO chunks
				(document_id, kb_id, file_id, content, chunk_index, token_count, file_path, line_start, line_end, heading_path, embedding, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?::vector, ?, ?)`,
				doc.ID, kb.ID, nil, content, c, nil, &fp, nil, nil, nil,
				pgvector.NewVector(evalUnitVec(i)), time.Now(), time.Now()).Error,
				"doc %d chunk %d", i, c)
		}
	}

	// 10 个预设问题：kind = exact | noisy | keyword；expected 为期望命中的 file_path。
	cases := []struct {
		name     string
		query    string
		kind     string
		expected string
	}{
		{"接口用法-登录锁定", "登录密码错误锁定策略在哪个文件实现", "noisy", "internal/service/auth.go"},
		{"功能定位-限流实现", "限流中间件的固定窗口计数器怎么实现", "exact", "internal/middleware/ratelimit.go"},
		{"设计原因-摄取流程", "摄取任务的切块与向量化流程在哪", "exact", "internal/worker/pipeline.go"},
		{"设计原因-检索融合", "混合检索的向量与关键词融合逻辑", "noisy", "internal/repo/search.go"},
		{"功能定位-路由注册", "路由注册与中间件分组在哪实现", "exact", "internal/handler/router.go"},
		{"接口用法-邮件发送", "邀请邮件的 SMTP 发送实现在哪", "noisy", "internal/mail/mail.go"},
		{"文档查阅-加密组件", "AES 密钥加密解密组件说明", "exact", "internal/crypto/aesgcm.go"},
		{"文档查阅-JWT 签发", "JWT 令牌签发与过期校验说明", "noisy", "internal/jwt/jwt.go"},
		{"关键词兜底-计数器", "固定窗口计数器实现", "keyword", "internal/middleware/ratelimit.go"},
		{"关键词兜底-SMTP", "SMTP 发送邀请邮件", "keyword", "internal/mail/mail.go"},
	}

	search := NewSearchRepo(itDB)
	hitAt5, mrr := 0, 0.0
	t.Logf("%-24s %-8s %-42s %s", "case", "kind", "expected", "top1")
	for _, tc := range cases {
		var qvec []float32
		switch tc.kind {
		case "exact":
			qvec = evalExactVec(indexOfEvalDoc(corpus, tc.expected))
		case "noisy":
			self := indexOfEvalDoc(corpus, tc.expected)
			qvec = evalNoisyVec(self, (self+1)%len(corpus))
		default:
			qvec = evalKeywordVec()
		}
		hits, err := search.HybridSearch(ctx, kb.ID, qvec, tc.query, 50, 0)
		require.NoError(t, err, tc.name)
		require.NotEmpty(t, hits, "%s：不应空态", tc.name)

		rank := -1
		for r, h := range hits {
			if h.FilePath != nil && *h.FilePath == tc.expected {
				rank = r + 1
				break
			}
		}
		require.Greater(t, rank, 0, "%s：期望 %s 未出现在 Top-50（top1=%v）", tc.name, tc.expected, fileOf(hits[0]))
		if rank <= 5 {
			hitAt5++
		}
		mrr += 1.0 / float64(rank)
		t.Logf("%-24s %-8s %-42s %s", tc.name, tc.kind, tc.expected, fileOf(hits[0]))
	}

	recall5 := float64(hitAt5) / float64(len(cases))
	mrr /= float64(len(cases))
	t.Logf("评测结果：recall@5=%.2f MRR=%.3f（%d 个预设问题）", recall5, mrr, len(cases))
	assert.GreaterOrEqual(t, recall5, 0.9, "合成语料应接近满分，跌破即检索管道回归（阈值/融合/排序）")
}

func fileOf(h SearchHit) string {
	if h.FilePath != nil {
		return fmt.Sprintf("%s:%d", *h.FilePath, derefInt(h.LineStart))
	}
	return "(nil)"
}

// indexOfEvalDoc 期望文件在合成语料中的下标（向量槽位按文档绑定，不按用例序号）。
func indexOfEvalDoc(corpus []evalDoc, path string) int {
	for i, d := range corpus {
		if d.path == path {
			return i
		}
	}
	return 0
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
