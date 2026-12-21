//go:build integration

// API 与 worker 共用装配的真库集成测试：摄取与检索对"知识库级向量模型覆盖"的解析必须一致。
package wiring_test

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"woodpecker/internal/config"
	"woodpecker/internal/crypto"
	"woodpecker/internal/llm"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
	"woodpecker/internal/service"
	"woodpecker/internal/testdb"
	"woodpecker/internal/testutil"
	"woodpecker/internal/wiring"
	"woodpecker/internal/worker"
)

// constEmbedder 恒定向量的替身：查询向量与分块向量完全相同，向量一侧必然命中；
// 同时记录每次 Embed 拿到的模型条目，用来断言"分块到底是用哪个模型向量化的"。
type constEmbedder struct {
	mu    sync.Mutex
	entry []int64
}

func (e *constEmbedder) Embed(_ context.Context, cfg llm.ResolvedConfig, texts []string) ([][]float32, error) {
	e.mu.Lock()
	e.entry = append(e.entry, cfg.EntryID)
	e.mu.Unlock()
	out := make([][]float32, len(texts))
	for i := range out {
		out[i] = []float32{0.1, 0.2, 0.3}
	}
	return out, nil
}

type overrideEnv struct {
	db       *gorm.DB
	cipher   *crypto.AESGCM
	cfg      *config.Config
	owner    *model.User
	kb       *model.KnowledgeBase
	global   *model.ModelEntry // 全局默认向量模型
	override *model.ModelEntry // 知识库覆盖的向量模型
}

// newOverrideEnv 一个知识库 + 两个向量模型条目（全局默认 / 待覆盖），并已把知识库切到覆盖模型。
func newOverrideEnv(t *testing.T) *overrideEnv {
	t.Helper()
	db := testdb.OpenT(t)
	require.NoError(t, testdb.TruncateAll(db))
	ctx := context.Background()
	cipher, err := crypto.NewAESGCM("0123456789abcdef0123456789abcdef")
	require.NoError(t, err)

	owner := &model.User{Username: "owner", PasswordHash: "x", Status: model.UserStatusActive}
	require.NoError(t, repo.NewUserRepo(db).Create(ctx, owner))
	kb := &model.KnowledgeBase{Name: "覆盖库", CreatedBy: owner.ID}
	require.NoError(t, repo.NewKBRepo(db).Create(ctx, kb))

	apiKey, err := cipher.Encrypt([]byte("k"))
	require.NoError(t, err)
	mc := repo.NewModelCfgRepo(db)
	msvc := &model.ModelService{Name: "embed", BaseURL: "http://127.0.0.1:1/v1", APIKeyEnc: apiKey, Enabled: true}
	require.NoError(t, mc.CreateService(ctx, msvc))
	global := &model.ModelEntry{ServiceID: msvc.ID, Purpose: model.ModelPurposeEmbedding, ModelName: "global-embed", IsDefault: true, Params: []byte("{}")}
	require.NoError(t, mc.CreateEntry(ctx, global))
	override := &model.ModelEntry{ServiceID: msvc.ID, Purpose: model.ModelPurposeEmbedding, ModelName: "kb-embed", Params: []byte("{}")}
	require.NoError(t, mc.CreateEntry(ctx, override))

	// 检索侧（API 装配）与管理配置都用同一个服务：知识库切到覆盖模型
	modelCfgSvc := wiring.ModelConfigService(db, cipher, testutil.NewFakeCache(), nil, service.NewAuditService(repo.NewAuditRepo(db)))
	require.NoError(t, modelCfgSvc.UpdateKBEmbeddingConfig(ctx, owner.ID, kb.ID, &override.ID, "ip"))

	return &overrideEnv{db: db, cipher: cipher, cfg: &config.Config{UploadDir: t.TempDir()},
		owner: owner, kb: kb, global: global, override: override}
}

// ingest 上传一份文档并交给 worker 处理；resolver 即 worker 的模型配置装配。
func (e *overrideEnv) ingest(t *testing.T, resolver worker.ConfigResolver) (*model.Document, *constEmbedder) {
	t.Helper()
	ctx := context.Background()
	audit := service.NewAuditService(repo.NewAuditRepo(e.db))
	docSvc, err := wiring.DocumentService(e.db, e.cfg, e.cipher, &testutil.FakeQueue{}, audit)
	require.NoError(t, err)
	items, rejected, err := docSvc.CreateUpload(ctx, e.owner.ID, e.kb.ID, []service.UploadFile{
		{Filename: "部署指南.md", Content: []byte("# 部署指南\n\n蓝鲸集群滚动升级步骤说明")},
	}, "ip")
	require.NoError(t, err)
	require.Empty(t, rejected)
	require.Len(t, items, 1)

	emb := &constEmbedder{}
	p := worker.NewPipeline(repo.NewDocumentRepo(e.db), repo.NewSettingRepo(e.db), e.cipher, resolver, emb, nil)
	p.SetUploadDir(e.cfg.UploadDir)
	docs := repo.NewDocumentRepo(e.db)
	tasks, err := docs.ListTaskHistory(ctx, items[0].ID, 1)
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	require.NoError(t, p.Process(ctx, tasks[0].ID))

	doc, err := docs.GetDocumentByID(ctx, items[0].ID)
	require.NoError(t, err)
	require.Equal(t, model.DocStatusReady, doc.Status)
	return doc, emb
}

func (e *overrideEnv) chunksWithTag(t *testing.T, entryID int64) int64 {
	t.Helper()
	var n int64
	require.NoError(t, e.db.Raw("SELECT COUNT(*) FROM chunks WHERE kb_id = ? AND embedding_entry_id = ?", e.kb.ID, entryID).Scan(&n).Error)
	return n
}

// TestKBEmbeddingOverrideIT 知识库启用库级向量模型后：worker 用覆盖模型向量化并给分块打上覆盖条目标记，
// 检索侧（同一套装配）按覆盖条目过滤后向量一路能命中，"待重建分块数"归零。
func TestKBEmbeddingOverrideIT(t *testing.T) {
	e := newOverrideEnv(t)
	ctx := context.Background()
	modelCfgSvc := wiring.ModelConfigService(e.db, e.cipher, testutil.NewFakeCache(), nil, service.NewAuditService(repo.NewAuditRepo(e.db)))

	_, emb := e.ingest(t, modelCfgSvc)
	assert.Equal(t, []int64{e.override.ID}, emb.entry, "分块用库级覆盖模型向量化")
	assert.Positive(t, e.chunksWithTag(t, e.override.ID), "分块标记为覆盖条目")
	assert.Zero(t, e.chunksWithTag(t, e.global.ID), "没有分块落在全局默认条目上")

	// 界面的"尚未使用当前向量模型"提示：重建统计归零
	kc, err := modelCfgSvc.GetKBEmbeddingConfig(ctx, e.kb.ID)
	require.NoError(t, err)
	assert.Zero(t, kc.PendingChunks)

	// 查询与分块没有关键词重叠，只能靠向量一路命中
	search := service.NewSearchService(repo.NewSearchRepo(e.db), modelCfgSvc, emb, nil)
	res, err := search.Search(ctx, e.kb.ID, "完全无关的查询词", 1, 10)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, res.Total, int64(1), "向量一路应命中")
}

// TestKBEmbeddingOverrideMissingWiringIT 反向验证：模型配置服务漏接知识库级覆盖（修复前 worker 的装配）时，
// 分块被全局默认模型向量化，检索按覆盖条目过滤后向量召回归零，"待重建"提示永远不清。
func TestKBEmbeddingOverrideMissingWiringIT(t *testing.T) {
	e := newOverrideEnv(t)
	ctx := context.Background()
	modelCfgSvc := wiring.ModelConfigService(e.db, e.cipher, testutil.NewFakeCache(), nil, service.NewAuditService(repo.NewAuditRepo(e.db)))

	legacy := service.NewModelConfigService(repo.NewModelCfgRepo(e.db), e.cipher, testutil.NewFakeCache(), nil, service.NewAuditService(repo.NewAuditRepo(e.db)))
	_, emb := e.ingest(t, legacy)
	assert.Equal(t, []int64{e.global.ID}, emb.entry, "漏接时退回全局默认模型")
	assert.Positive(t, e.chunksWithTag(t, e.global.ID))

	search := repo.NewSearchRepo(e.db)
	res, err := service.NewSearchService(search, modelCfgSvc, emb, nil).Search(ctx, e.kb.ID, "完全无关的查询词", 1, 10)
	require.NoError(t, err)
	assert.Zero(t, res.Total, "向量召回归零")

	kc, err := modelCfgSvc.GetKBEmbeddingConfig(ctx, e.kb.ID)
	require.NoError(t, err)
	assert.Positive(t, kc.PendingChunks, "界面一直提示需要重建索引")
}
