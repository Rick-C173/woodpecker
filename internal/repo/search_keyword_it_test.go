//go:build integration

// 关键词一路的真库行为（SQLite 与 PostgreSQL 都跑）：只验证关键词侧，查询向量与所有分块正交。
package repo

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
)

func TestHybridSearchKeywordLegIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	users := NewUserRepo(itDB)
	kbs := NewKBRepo(itDB)
	owner := itSeedUser(t, users, "kwowner", true)
	kb := &model.KnowledgeBase{Name: "关键词库", CreatedBy: owner.ID}
	require.NoError(t, kbs.Create(ctx, kb))
	docs := NewDocumentRepo(itDB)
	doc := &model.Document{KBID: kb.ID, Type: model.DocTypeUpload, Name: "kw", Status: model.DocStatusReady, CreatedBy: owner.ID}
	require.NoError(t, docs.CreateDocument(ctx, doc))

	seed := func(idx int, content, path string) {
		vec := make([]float32, 1024)
		vec[0] = 1 // 与查询向量正交
		itInsertChunk(t, itDB, &model.Chunk{
			DocumentID: doc.ID, KBID: kb.ID, Content: content, ChunkIndex: idx,
			FilePath: &path, Embedding: vec,
		})
	}
	// 435 字 / 825 字符的长分块：旧写法 similarity(content, q) 实测只有 0.022 / 0.017，逐字出现也漏掉
	seed(0, strings.Repeat("系统运行状态正常。", 30)+"管理员越权审计"+strings.Repeat("其他说明文字。", 12), "docs/audit.md")
	seed(1, strings.Repeat("lorem ipsum dolor sit amet ", 24)+"HybridSearch"+strings.Repeat(" consetetur sadipscing ", 8), "src/search.go")
	seed(2, "错误码 DOC_003 表示仓库不可达", "docs/errors.md")
	seed(3, "错误码 DOCX003 表示另一种情况", "docs/other.md")
	seed(4, "先安装 nginx，再修改配置文件，最后执行部署脚本。", "docs/deploy.md")
	seed(5, "审计日志保留九十天，越权访问会被记录。", "docs/log.md")
	seed(6, "系统会对管理员越权审计，并保存结果。", "docs/perm.md")

	// 查询向量落在所有分块都不占用的维度上：向量一路空，结果全部来自关键词一路
	far := make([]float32, 1024)
	far[700] = 1
	search := NewSearchRepo(itDB)
	cases := []struct {
		query       string
		want, noWay []string
	}{
		{"管理员越权审计", []string{"docs/audit.md", "docs/perm.md"}, nil},
		{"HybridSearch", []string{"src/search.go"}, nil},
		{"DOC_003", []string{"docs/errors.md"}, []string{"docs/other.md"}}, // 下划线按字面量
		{"审计", []string{"docs/log.md"}, nil},                               // 2 个汉字的短词
		{"部署 nginx 配置", []string{"docs/deploy.md"}, nil},                   // 三个词分散在同一段
		{"今天天气怎么样", nil, nil},                                              // 无关查询：空态
		{"怎么 如何", nil, nil},                                                // 只有停用词：空态
	}
	for _, c := range cases {
		hits, err := search.HybridSearch(ctx, kb.ID, far, c.query, 50, 0, SearchThresholds{})
		require.NoError(t, err, c.query)
		got := map[string]bool{}
		for _, h := range hits {
			require.NotNil(t, h.FilePath)
			got[*h.FilePath] = true
		}
		for _, w := range c.want {
			assert.True(t, got[w], "查询 %q 应命中 %s（实际 %v）", c.query, w, got)
		}
		for _, n := range c.noWay {
			assert.False(t, got[n], "查询 %q 不应命中 %s", c.query, n)
		}
		if len(c.want) == 0 {
			assert.Empty(t, hits, "查询 %q 应为空态", c.query)
		}
	}
}
