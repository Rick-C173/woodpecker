package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/httpx"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
	"woodpecker/internal/service"
	"woodpecker/internal/testutil"
)

type mcEnv struct {
	env    *testutil.TestEnv
	repo   *testutil.FakeModelCfgRepo
	cipher *testutil.FakeCipher
	cache  *testutil.FakeCache
	tester *testutil.FakeTester
	svc    *service.ModelConfigService
}

func mcSetup(t *testing.T) *mcEnv {
	t.Helper()
	env := testutil.NewTestEnv(t, nil)
	repoF := testutil.NewFakeModelCfgRepo()
	cipher := &testutil.FakeCipher{}
	cacheF := testutil.NewFakeCache()
	tester := &testutil.FakeTester{}
	svc := service.NewModelConfigService(repoF, cipher, cacheF, tester, env.AuditSvc)
	svc.SetKBModelConfigRepo(env.KBs)
	return &mcEnv{env: env, repo: repoF, cipher: cipher, cache: cacheF, tester: tester, svc: svc}
}

// TestMCEntryRetrievalParams 检索阈值项写入时校验：embedding 的 min_similarity 必须是 0～1 的数字，
// rerank 的 min_relevance 必须是数字（不限定区间：不同重排服务的分数标度不同）。
func TestMCEntryRetrievalParams(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()
	svc, err := e.svc.CreateService(ctx, 1, "Embed", "https://x.com", "k", "ip")
	require.NoError(t, err)

	for _, p := range []string{`{"min_similarity":0.5}`, `{"min_similarity":"0.35","dimensions":1024}`, `{"dimensions":768}`} {
		_, err = e.svc.CreateEntry(ctx, 1, svc.ID, "embedding", "bge-m3", p, true, "")
		require.NoError(t, err, p)
	}
	for _, p := range []string{`{"min_similarity":1.5}`, `{"min_similarity":-0.1}`, `{"min_similarity":"abc"}`, `{"min_similarity":true}`} {
		_, err = e.svc.CreateEntry(ctx, 1, svc.ID, "embedding", "bge-m3", p, true, "")
		assert.Equal(t, service.CodeValidation, svcErr(t, err).Code, p)
		assert.Contains(t, svcErr(t, err).Message, "min_similarity", p)
	}

	for _, p := range []string{`{"min_relevance":0.3}`, `{"min_relevance":"0.3"}`, `{"top_n":5}`} {
		_, err = e.svc.CreateEntry(ctx, 1, svc.ID, "rerank", "bge-reranker", p, true, "")
		require.NoError(t, err, p)
	}
	for _, p := range []string{`{"min_relevance":"abc"}`, `{"min_relevance":[1]}`} {
		_, err = e.svc.CreateEntry(ctx, 1, svc.ID, "rerank", "bge-reranker", p, true, "")
		assert.Equal(t, service.CodeValidation, svcErr(t, err).Code, p)
		assert.Contains(t, svcErr(t, err).Message, "min_relevance", p)
	}

	// 更新同样校验
	entry, err := e.svc.CreateEntry(ctx, 1, svc.ID, "embedding", "bge-m3", `{}`, false, "")
	require.NoError(t, err)
	bad := `{"min_similarity":2}`
	_, err = e.svc.UpdateEntry(ctx, 1, entry.ID, nil, nil, &bad, nil, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)

	// 阈值项放在不适用的用途上不校验取值（只要求是合法 JSON 对象）
	_, err = e.svc.CreateEntry(ctx, 1, svc.ID, "chat", "qwen", `{"min_similarity":5}`, true, "")
	require.NoError(t, err)
}

func TestMCServiceCRUD(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()

	// 创建：API Key 加密落库
	item, err := e.svc.CreateService(ctx, 1, "DeepSeek", "https://api.deepseek.com/v1", "sk-secret", "ip")
	require.NoError(t, err)
	assert.True(t, item.HasKey)
	assert.NotEmpty(t, item.ID)
	stored, err := e.repo.GetServiceByID(ctx, item.ID)
	require.NoError(t, err)
	assert.Equal(t, "enc:sk-secret", string(stored.APIKeyEnc), "API Key 必须加密落库")
	assert.Equal(t, 1, e.env.Audit.CountAction("model.service_update"))

	// 校验：名称为空 / URL 非法 / key 为空
	_, err = e.svc.CreateService(ctx, 1, "", "https://x.com", "k", "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	_, err = e.svc.CreateService(ctx, 1, "x", "ftp://x.com", "k", "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	_, err = e.svc.CreateService(ctx, 1, "x", "https://x.com", " ", "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)

	// 列表：不泄露 Key
	list, err := e.svc.ListServices(ctx)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.True(t, list[0].HasKey)
	raw, _ := jsonOf(list)
	assert.NotContains(t, raw, "sk-secret")

	// 更新：key 缺省不修改；停用
	newURL := "https://api.deepseek.com/v2"
	updated, err := e.svc.UpdateService(ctx, 1, item.ID, nil, &newURL, nil, boolPtr(false), "")
	require.NoError(t, err)
	assert.False(t, updated.Enabled)
	stored, _ = e.repo.GetServiceByID(ctx, item.ID)
	assert.Equal(t, "enc:sk-secret", string(stored.APIKeyEnc), "key 缺省不应修改")
	// 非法更新
	_, err = e.svc.UpdateService(ctx, 1, item.ID, strPtr(""), nil, nil, nil, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	_, err = e.svc.UpdateService(ctx, 1, 9999, nil, nil, nil, nil, "")
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)

	// 删除：存在条目 → MODEL_003
	e.repo.SeedModelEntry(item.ID, model.ModelPurposeChat, "deepseek-chat", false)
	err = e.svc.DeleteService(ctx, 1, item.ID, "")
	assert.Equal(t, service.CodeModelHasEntries, svcErr(t, err).Code)
}

func TestMCEntryAndDefaults(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()
	svcID, err := e.svc.CreateService(ctx, 1, "DeepSeek", "https://api.deepseek.com/v1", "sk-1", "")
	require.NoError(t, err)

	// 创建默认条目
	item, err := e.svc.CreateEntry(ctx, 1, svcID.ID, "chat", "deepseek-chat", `{"temperature":0.3}`, true, "")
	require.NoError(t, err)
	assert.True(t, item.IsDefault)
	assert.Equal(t, 1, e.env.Audit.CountAction("model.entry_update"))

	// GetDefault：命中并带缓存
	cfg, err := e.svc.GetDefault(ctx, model.ModelPurposeChat)
	require.NoError(t, err)
	assert.Equal(t, "sk-1", cfg.APIKey)
	assert.Equal(t, "https://api.deepseek.com/v1", cfg.BaseURL)
	callsAfterFirst := e.repo.GetDefaultCalls
	cfg2, err := e.svc.GetDefault(ctx, model.ModelPurposeChat)
	require.NoError(t, err)
	assert.Equal(t, cfg, cfg2)
	assert.Equal(t, callsAfterFirst, e.repo.GetDefaultCalls, "缓存命中不应再访问 repo")

	// 写操作失效缓存
	_, err = e.svc.UpdateEntry(ctx, 1, item.ID, nil, strPtr("deepseek-v3"), nil, nil, "")
	require.NoError(t, err)
	assert.Equal(t, 0, e.cache.Size(), "写后缓存应失效")
	cfg3, err := e.svc.GetDefault(ctx, model.ModelPurposeChat)
	require.NoError(t, err)
	assert.Equal(t, "deepseek-v3", cfg3.ModelName)

	// 无默认用途 → MODEL_001
	_, err = e.svc.GetDefault(ctx, model.ModelPurposeEmbedding)
	assert.Equal(t, service.CodeModelNoDefault, svcErr(t, err).Code)

	// 停用持有默认条目的服务 → 422 MODEL_004（审计 P1-6 / PRD FR-12）
	// 修复前这里会成功，随后全站抛 MODEL_001：问答、检索、摄取同时失效。
	_, err = e.svc.UpdateService(ctx, 1, svcID.ID, nil, nil, nil, boolPtr(false), "")
	assert.Equal(t, httpx.CodeModelHasDefaultEntry, svcErr(t, err).Code)
	svcNow, gerr := e.repo.GetServiceByID(ctx, svcID.ID)
	require.NoError(t, gerr)
	assert.True(t, svcNow.Enabled, "拦截后服务应保持启用")

	// 同用途第二个默认：切换后旧的不再是默认
	svc2, err := e.svc.CreateService(ctx, 1, "SiliconFlow", "https://api.siliconflow.cn/v1", "sk-2", "")
	require.NoError(t, err)
	item2, err := e.svc.CreateEntry(ctx, 1, svc2.ID, "chat", "qwen-max", "", true, "")
	require.NoError(t, err)
	got, err := e.repo.GetEntryByID(ctx, item.ID)
	require.NoError(t, err)
	assert.False(t, got.IsDefault, "切换默认后旧条目不再是默认")
	got2, err := e.repo.GetEntryByID(ctx, item2.ID)
	require.NoError(t, err)
	assert.True(t, got2.IsDefault)

	// 默认已切走 → 停用成功，且该用途仍有默认（来自未停用的服务）
	_, err = e.svc.UpdateService(ctx, 1, svcID.ID, nil, nil, nil, boolPtr(false), "")
	require.NoError(t, err)
	cfg4, err := e.svc.GetDefault(ctx, model.ModelPurposeChat)
	require.NoError(t, err)
	assert.Equal(t, "sk-2", cfg4.APIKey, "默认应回落到未停用的服务")

	// 停用服务上直接设默认 → 拒绝
	_, err = e.svc.CreateEntry(ctx, 1, svcID.ID, "embedding", "bge-m3", "", true, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	_, err = e.svc.UpdateService(ctx, 1, svcID.ID, nil, nil, nil, boolPtr(true), "")
	require.NoError(t, err)

	// 默认条目不可删 → MODEL_002
	err = e.svc.DeleteEntry(ctx, 1, item2.ID, "")
	assert.Equal(t, httpx.CodeModelDefaultLocked, svcErr(t, err).Code)

	// 取消默认也不允许（必须切换）
	fv := false
	_, err = e.svc.UpdateEntry(ctx, 1, item2.ID, nil, nil, nil, &fv, "")
	assert.Equal(t, httpx.CodeModelDefaultLocked, svcErr(t, err).Code)

	// 非默认条目可删
	non, err := e.svc.CreateEntry(ctx, 1, svcID.ID, "rerank", "bge-reranker", "", false, "")
	require.NoError(t, err)
	require.NoError(t, e.svc.DeleteEntry(ctx, 1, non.ID, ""))

	// 校验类错误
	_, err = e.svc.CreateEntry(ctx, 1, svcID.ID, "vision", "x", "", false, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	_, err = e.svc.CreateEntry(ctx, 1, svcID.ID, "chat", "x", "not-json", false, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	_, err = e.svc.CreateEntry(ctx, 1, svcID.ID, "chat", "", "", false, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	_, err = e.svc.CreateEntry(ctx, 1, 9999, "chat", "x", "", false, "")
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)
	_, err = e.svc.UpdateEntry(ctx, 1, 9999, nil, nil, nil, nil, "")
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)
	err = e.svc.DeleteEntry(ctx, 1, 9999, "")
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)
}

func TestMCTestConnection(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()
	svcID, err := e.svc.CreateService(ctx, 1, "SF", "https://api.siliconflow.cn/v1", "sk-x", "")
	require.NoError(t, err)
	e.repo.SeedModelEntry(svcID.ID, model.ModelPurposeChat, "deepseek-chat", true)
	e.repo.SeedModelEntry(svcID.ID, model.ModelPurposeEmbedding, "bge-m3", false)

	// chat ok / embedding err
	e.tester.EmbedErr = errors.New("模型服务不可用（向量化测试）: dial refused")
	res, err := e.svc.TestConnection(ctx, 1, svcID.ID, "ip")
	require.NoError(t, err)
	assert.Equal(t, "ok", res["chat"])
	assert.Contains(t, res["embedding"], "err:")
	assert.NotContains(t, res, "rerank", "未配置的用途不出现在结果")
	assert.Contains(t, strings.Join(e.tester.Calls, ","), "chat")
	assert.Contains(t, strings.Join(e.tester.Calls, ","), "embedding")

	// 服务不存在
	_, err = e.svc.TestConnection(ctx, 1, 9999, "")
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)
}

func TestMCRepoErrorPaths(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()
	boom := errors.New("db down")
	svcID, err := e.svc.CreateService(ctx, 1, "X", "https://x.com/v1", "k", "")
	require.NoError(t, err)

	// CreateService 存储失败
	e.repo.ErrOnServiceCreate = boom
	_, err = e.svc.CreateService(ctx, 1, "Y", "https://y.com/v1", "k", "")
	require.ErrorIs(t, err, boom)
	e.repo.ErrOnServiceCreate = nil

	// UpdateService 存储失败（回读失败）
	e.repo.ErrOnServiceGet = boom
	_, err = e.svc.UpdateService(ctx, 1, svcID.ID, nil, nil, nil, boolPtr(false), "")
	require.ErrorIs(t, err, boom)
	e.repo.ErrOnServiceGet = nil

	e.repo.ErrOnList = boom
	_, err = e.svc.ListServices(ctx)
	require.ErrorIs(t, err, boom)
	_, err = e.svc.TestConnection(ctx, 1, svcID.ID, "")
	require.ErrorIs(t, err, boom)
	e.repo.ErrOnList = nil

	e.repo.ErrOnServiceSave = boom
	_, err = e.svc.UpdateService(ctx, 1, svcID.ID, nil, nil, nil, boolPtr(false), "")
	require.ErrorIs(t, err, boom)
	e.repo.ErrOnServiceSave = nil

	e.repo.ErrOnServiceDelete = boom
	err = e.svc.DeleteService(ctx, 1, svcID.ID, "")
	require.ErrorIs(t, err, boom)
	e.repo.ErrOnServiceDelete = nil

	e.repo.ErrOnEntryCreate = boom
	_, err = e.svc.CreateEntry(ctx, 1, svcID.ID, "chat", "m", "", false, "")
	require.ErrorIs(t, err, boom)
	e.repo.ErrOnEntryCreate = nil

	e.repo.ErrOnDefault = boom
	_, err = e.svc.GetDefault(ctx, model.ModelPurposeChat)
	require.ErrorIs(t, err, boom)
	e.repo.ErrOnDefault = nil

	// 解密失败（缓存未命中回源路径）：需要存在默认条目
	e.repo.SeedModelEntry(svcID.ID, model.ModelPurposeChat, "m", true)
	e.cipher.FailOnDecrypt = true
	_, err = e.svc.TestConnection(ctx, 1, svcID.ID, "")
	require.ErrorContains(t, err, "解密")
	_, err = e.svc.GetDefault(ctx, model.ModelPurposeChat)
	require.ErrorContains(t, err, "解密")
}

func TestMCUpdateEntryServiceMissing(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()
	svcID, err := e.svc.CreateService(ctx, 1, "X", "https://x.com/v1", "k", "")
	require.NoError(t, err)
	entryID := e.repo.SeedModelEntry(svcID.ID, model.ModelPurposeChat, "m", false)
	// 条目存在但服务已删除 → 更新返回 NOT_FOUND
	require.NoError(t, e.repo.DeleteService(ctx, svcID.ID))
	_, err = e.svc.UpdateEntry(ctx, 1, entryID, nil, nil, nil, nil, "")
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)
}

func TestMCGetDefaultCorruptCache(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()
	svcID, err := e.svc.CreateService(ctx, 1, "X", "https://x.com/v1", "k", "")
	require.NoError(t, err)
	e.repo.SeedModelEntry(svcID.ID, model.ModelPurposeChat, "m", true)

	// 预置损坏缓存 → 回源
	require.NoError(t, e.cache.Set(ctx, "wp:model-default:1", "not-json", 0))
	cfg, err := e.svc.GetDefault(ctx, model.ModelPurposeChat)
	require.NoError(t, err)
	assert.Equal(t, "k", cfg.APIKey)
	assert.Equal(t, "m", cfg.ModelName)
}

// ---- 辅助 ----

func boolPtr(v bool) *bool    { return &v }
func strPtr(v string) *string { return &v }

func jsonOf(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

// ---- 边界与分支补测 ----

// TestMCDeleteServiceBranches 删除服务的 NotFound/成功路径与条目计数错误。
func TestMCDeleteServiceBranches(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()
	svcID, err := e.svc.CreateService(ctx, 1, "X", "https://x.com/v1", "k", "")
	require.NoError(t, err)

	// 不存在 → NOT_FOUND
	err = e.svc.DeleteService(ctx, 1, 9999, "")
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)

	// TestConnection 的解密失败分支（服务存在但 key 解密失败）
	e.cipher.FailOnDecrypt = true
	_, err = e.svc.TestConnection(ctx, 1, svcID.ID, "")
	require.ErrorContains(t, err, "解密")
	e.cipher.FailOnDecrypt = false

	// 无条目 → 成功删除 + 审计
	before := e.env.Audit.CountAction("model.service_update")
	require.NoError(t, e.svc.DeleteService(ctx, 1, svcID.ID, "ip"))
	assert.Greater(t, e.env.Audit.CountAction("model.service_update"), before)
	_, err = e.repo.GetServiceByID(ctx, svcID.ID)
	assert.ErrorIs(t, err, repo.ErrNotFound)
}

// TestMCUpdateEntryValidation 更新条目的参数校验边界。
func TestMCUpdateEntryValidation(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()
	svcID, err := e.svc.CreateService(ctx, 1, "X", "https://x.com/v1", "k", "")
	require.NoError(t, err)
	entryID := e.repo.SeedModelEntry(svcID.ID, model.ModelPurposeChat, "m", false)

	// purpose 非法
	_, err = e.svc.UpdateEntry(ctx, 1, entryID, strPtr("vision"), nil, nil, nil, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	// 模型名空 / 超长
	_, err = e.svc.UpdateEntry(ctx, 1, entryID, nil, strPtr(" "), nil, nil, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	_, err = e.svc.UpdateEntry(ctx, 1, entryID, nil, strPtr(strings.Repeat("m", 201)), nil, nil, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	// params 非法 JSON 对象（数组）
	bad := "[1,2]"
	_, err = e.svc.UpdateEntry(ctx, 1, entryID, nil, nil, &bad, nil, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)

	// 停用服务后设默认 → VALIDATION
	_, err = e.svc.UpdateService(ctx, 1, svcID.ID, nil, nil, nil, boolPtr(false), "")
	require.NoError(t, err)
	_, err = e.svc.UpdateEntry(ctx, 1, entryID, nil, nil, nil, boolPtr(true), "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)

	// 非默认条目传 isDefault=false → 正常保存（无副作用）
	updated, err := e.svc.UpdateEntry(ctx, 1, entryID, nil, nil, nil, boolPtr(false), "")
	require.NoError(t, err)
	assert.False(t, updated.IsDefault)
}

// TestMCUpdateEntryDefaultGuards 默认条目守卫与设默认成功路径。
func TestMCUpdateEntryDefaultGuards(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()
	svcID, err := e.svc.CreateService(ctx, 1, "X", "https://x.com/v1", "k", "")
	require.NoError(t, err)
	defID := e.repo.SeedModelEntry(svcID.ID, model.ModelPurposeChat, "m1", true)
	nonID := e.repo.SeedModelEntry(svcID.ID, model.ModelPurposeChat, "m2", false)

	// 默认条目取消默认 → MODEL_002
	_, err = e.svc.UpdateEntry(ctx, 1, defID, nil, nil, nil, boolPtr(false), "")
	assert.Equal(t, httpx.CodeModelDefaultLocked, svcErr(t, err).Code)

	// 设默认成功：is_default 切换并重读
	updated, err := e.svc.UpdateEntry(ctx, 1, nonID, nil, nil, nil, boolPtr(true), "")
	require.NoError(t, err)
	assert.True(t, updated.IsDefault)

	// 更新不存在的条目 → NOT_FOUND
	_, err = e.svc.UpdateEntry(ctx, 1, 9999, nil, nil, nil, nil, "")
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)
}

// TestMCUpdateEntryRepoErrors 更新条目的存储错误分支。
func TestMCUpdateEntryRepoErrors(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()
	svcID, err := e.svc.CreateService(ctx, 1, "X", "https://x.com/v1", "k", "")
	require.NoError(t, err)
	entryID := e.repo.SeedModelEntry(svcID.ID, model.ModelPurposeChat, "m", false)
	boom := errors.New("db down")

	// SaveEntry 失败
	e.repo.ErrOnEntrySave = boom
	_, err = e.svc.UpdateEntry(ctx, 1, entryID, nil, strPtr("m2"), nil, nil, "")
	require.ErrorIs(t, err, boom)
	e.repo.ErrOnEntrySave = nil

	// 设默认成功但重读失败
	e.repo.ErrOnEntryGet = boom
	_, err = e.svc.UpdateEntry(ctx, 1, entryID, nil, nil, nil, boolPtr(true), "")
	require.ErrorIs(t, err, boom)
	e.repo.ErrOnEntryGet = nil

	// DeleteEntry 存储失败
	e.repo.ErrOnEntryDelete = boom
	err = e.svc.DeleteEntry(ctx, 1, entryID, "")
	require.ErrorIs(t, err, boom)
	e.repo.ErrOnEntryDelete = nil

	// DeleteEntry 不存在 → NOT_FOUND
	err = e.svc.DeleteEntry(ctx, 1, 9999, "")
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)

	// ListEntries 存储失败
	e.repo.ErrOnList = boom
	_, err = e.svc.ListEntries(ctx, svcID.ID, 0)
	require.ErrorIs(t, err, boom)
	e.repo.ErrOnList = nil
}

// TestMCUpdateServiceFields 更新服务的字段替换边界。
func TestMCUpdateServiceFields(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()
	svcID, err := e.svc.CreateService(ctx, 1, "X", "https://x.com/v1", "sk-old", "")
	require.NoError(t, err)

	// 非法 baseURL → VALIDATION
	bad := "ftp://x.com"
	_, err = e.svc.UpdateService(ctx, 1, svcID.ID, nil, &bad, nil, nil, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	// 超长 baseURL → VALIDATION
	long := "https://" + strings.Repeat("x", 500)
	_, err = e.svc.CreateService(ctx, 1, "L", long, "k", "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)

	// apiKey 替换 + 启用切换成功
	newKey := "sk-new"
	updated, err := e.svc.UpdateService(ctx, 1, svcID.ID, nil, nil, &newKey, boolPtr(true), "")
	require.NoError(t, err)
	assert.True(t, updated.Enabled)
	stored, err := e.repo.GetServiceByID(ctx, svcID.ID)
	require.NoError(t, err)
	assert.Equal(t, "enc:sk-new", string(stored.APIKeyEnc), "新 Key 应加密落库")
}

// TestMCCreateEntryValidation 创建条目的参数校验边界。
func TestMCCreateEntryValidation(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()
	svcID, err := e.svc.CreateService(ctx, 1, "X", "https://x.com/v1", "k", "")
	require.NoError(t, err)

	// 模型名空 / 超长
	_, err = e.svc.CreateEntry(ctx, 1, svcID.ID, "chat", "", "", false, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	_, err = e.svc.CreateEntry(ctx, 1, svcID.ID, "chat", strings.Repeat("m", 201), "", false, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	// params 非法 JSON
	_, err = e.svc.CreateEntry(ctx, 1, svcID.ID, "chat", "m", "{", false, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	// 默认成功路径（服务启用中）
	item, err := e.svc.CreateEntry(ctx, 1, svcID.ID, "rerank", "bge-reranker", `{"top_n":5}`, true, "ip")
	require.NoError(t, err)
	assert.True(t, item.IsDefault)
	assert.Equal(t, "rerank", item.Purpose)
}

// TestUserChatModelCRUD 用户私有对话模型：创建/目录/更新/测试/删除。
func TestUserChatModelCRUD(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()

	item, err := e.svc.CreateUserChatModel(ctx, 100, "我的 GLM", "https://8.8.8.8/v1", "sk-user", "glm-4-flash", `{"temperature":0.2}`, "ip")
	require.NoError(t, err)
	require.NotZero(t, item.ID)
	require.NotZero(t, item.ServiceID)
	assert.True(t, item.HasKey)
	raw, _ := json.Marshal(item)
	assert.NotContains(t, string(raw), "sk-user", "API Key 不得回显")

	storedSvc, err := e.repo.GetServiceByID(ctx, item.ServiceID)
	require.NoError(t, err)
	require.NotNil(t, storedSvc.OwnerUserID)
	assert.Equal(t, int64(100), *storedSvc.OwnerUserID)
	assert.Equal(t, "enc:sk-user", string(storedSvc.APIKeyEnc))
	storedEntry, err := e.repo.GetEntryByID(ctx, item.ID)
	require.NoError(t, err)
	assert.Equal(t, model.ModelPurposeChat, storedEntry.Purpose)
	assert.False(t, storedEntry.IsDefault, "用户模型不参与系统默认")

	catalog, err := e.svc.ListChatModels(ctx, 100)
	require.NoError(t, err)
	assert.Empty(t, catalog.System)
	require.Len(t, catalog.Mine, 1)
	assert.Equal(t, "user", catalog.Mine[0].Owner)
	assert.Equal(t, item.ID, catalog.Mine[0].ID)

	newName, newKey := "改名", "sk-user-2"
	updated, err := e.svc.UpdateUserChatModel(ctx, 100, item.ID, &newName, nil, &newKey, nil, nil, "ip")
	require.NoError(t, err)
	assert.Equal(t, newName, updated.ServiceName)
	storedSvc, _ = e.repo.GetServiceByID(ctx, item.ServiceID)
	assert.Equal(t, "enc:sk-user-2", string(storedSvc.APIKeyEnc))

	ok, err := e.svc.TestUserChatModel(ctx, 100, item.ID, "ip")
	require.NoError(t, err)
	assert.Equal(t, "ok", ok)

	require.NoError(t, e.svc.DeleteUserChatModel(ctx, 100, item.ID, "ip"))
	_, _, err = e.repo.GetEntryWithService(ctx, item.ID)
	require.ErrorIs(t, err, repo.ErrNotFound)
	assert.GreaterOrEqual(t, e.env.Audit.CountAction("model.user_update"), 4)
}

// TestUserChatModelOwnershipAndResolve 归属隔离与模型解析。
func TestUserChatModelOwnershipAndResolve(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()
	mine, err := e.svc.CreateUserChatModel(ctx, 100, "mine", "https://8.8.8.8/v1", "sk-mine", "m", "", "")
	require.NoError(t, err)

	// 他人不可见、不可改/删/测/解析
	cat, err := e.svc.ListChatModels(ctx, 200)
	require.NoError(t, err)
	assert.Empty(t, cat.Mine)
	newName := "hack"
	_, err = e.svc.UpdateUserChatModel(ctx, 200, mine.ID, &newName, nil, nil, nil, nil, "")
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)
	assert.Equal(t, service.CodeNotFound, svcErr(t, e.svc.DeleteUserChatModel(ctx, 200, mine.ID, "")).Code)
	_, err = e.svc.TestUserChatModel(ctx, 200, mine.ID, "")
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)
	_, err = e.svc.ResolveChatEntry(ctx, 200, mine.ID)
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)

	// 本人可解析，带条目 ID 与解密后的 Key
	cfg, err := e.svc.ResolveChatEntry(ctx, 100, mine.ID)
	require.NoError(t, err)
	assert.Equal(t, mine.ID, cfg.EntryID)
	assert.Equal(t, "sk-mine", cfg.APIKey)

	// 系统条目：任意用户可解析；目录归入 system
	sysSvc := e.repo.SeedModelService("sys", "https://8.8.8.8/v1", "sys-key", true)
	sysEntry := e.repo.SeedModelEntry(sysSvc, model.ModelPurposeChat, "sys-chat", true)
	cfg2, err := e.svc.ResolveChatEntry(ctx, 200, sysEntry)
	require.NoError(t, err)
	assert.Equal(t, sysEntry, cfg2.EntryID)
	cat, err = e.svc.ListChatModels(ctx, 200)
	require.NoError(t, err)
	require.Len(t, cat.System, 1)
	assert.Equal(t, "system", cat.System[0].Owner)
	assert.True(t, cat.System[0].IsDefault)

	// 非对话用途拒绝
	emb := e.repo.SeedModelEntry(sysSvc, model.ModelPurposeEmbedding, "bge", false)
	_, err = e.svc.ResolveChatEntry(ctx, 100, emb)
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)

	// 停用服务的条目不可解析
	offSvc := e.repo.SeedModelService("off", "https://8.8.8.8/v1", "k", false)
	offEntry := e.repo.SeedModelEntry(offSvc, model.ModelPurposeChat, "off-chat", false)
	_, err = e.svc.ResolveChatEntry(ctx, 100, offEntry)
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
}

// TestUserChatModelBaseURLGuard 用户模型 Base URL 的 SSRF 防护。
func TestUserChatModelBaseURLGuard(t *testing.T) {
	blocked := []string{
		"http://localhost:8080/v1",
		"http://127.0.0.1:8080/v1",
		"http://[::1]:8080/v1",
		"http://10.1.2.3/v1",
		"http://172.16.0.1/v1",
		"http://192.168.1.1/v1",
		"http://169.254.169.254/latest/meta-data",
		"http://100.64.0.1/v1",
		"http://0.0.0.0/v1",
		"ftp://8.8.8.8/v1",
	}
	e := mcSetup(t)
	for _, raw := range blocked {
		t.Run(raw, func(t *testing.T) {
			_, err := e.svc.CreateUserChatModel(context.Background(), 100, "n", raw, "k", "m", "", "")
			require.Error(t, err)
			assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
		})
	}
	// 公网 IP 字面量允许（不依赖 DNS）
	_, err := e.svc.CreateUserChatModel(context.Background(), 100, "ok", "https://8.8.8.8/v1", "k", "m", "", "")
	require.NoError(t, err)
}

// TestUserChatModelLimit 单用户模型数量上限。
func TestUserChatModelLimit(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()
	for i := 0; i < 10; i++ {
		_, err := e.svc.CreateUserChatModel(ctx, 100, "m"+strconv.Itoa(i), "https://8.8.8.8/v1", "k", "model", "", "")
		require.NoError(t, err)
	}
	_, err := e.svc.CreateUserChatModel(ctx, 100, "overflow", "https://8.8.8.8/v1", "k", "model", "", "")
	assert.Equal(t, service.CodeModelUserLimit, svcErr(t, err).Code)
}

// fakeChunkStats 三期：待重建分块数固定返回值。
type fakeChunkStats struct{ pending int64 }

func (f fakeChunkStats) CountChunksNotUsingEntry(context.Context, int64, int64) (int64, error) {
	return f.pending, nil
}

// TestKBEmbeddingOverrideAndResolve 三期：知识库级向量覆盖、维度校验与解析回退。
func TestKBEmbeddingOverrideAndResolve(t *testing.T) {
	e := mcSetup(t)
	e.svc.SetChunkEmbeddingStats(fakeChunkStats{pending: 7})
	ctx := context.Background()
	kb := &model.KnowledgeBase{Name: "embed-kb", Visibility: 1, CreatedBy: 1}
	require.NoError(t, e.env.KBs.Create(ctx, kb))

	svcID := e.repo.SeedModelService("embed-svc", "https://8.8.8.8/v1", "k", true)
	def := e.repo.SeedModelEntry(svcID, model.ModelPurposeEmbedding, "bge-m3", true)
	alt := e.repo.SeedModelEntry(svcID, model.ModelPurposeEmbedding, "bge-large", false)
	altEntry, err := e.repo.GetEntryByID(ctx, alt)
	require.NoError(t, err)
	altEntry.Params = []byte(`{"dimensions":1024}`)
	require.NoError(t, e.repo.SaveEntry(ctx, altEntry))

	// 未声明 dimensions 的条目也可用于库级覆盖：运行时按实际返回向量推断。
	noDim := e.repo.SeedModelEntry(svcID, model.ModelPurposeEmbedding, "no-dim", false)
	require.NoError(t, e.svc.UpdateKBEmbeddingConfig(ctx, 1, kb.ID, &noDim, "ip"))
	require.NoError(t, e.svc.UpdateKBEmbeddingConfig(ctx, 1, kb.ID, &alt, "ip"))
	// 向量条目不可原地改模型名（避免同 ID 混入不同模型的向量）
	_, err = e.svc.UpdateEntry(ctx, 1, alt, nil, strPtr("bge-new"), nil, nil, "ip")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)

	// 当前库覆盖为 alt（上面先验证了无 dimensions 条目可切换，再切回 alt）。
	cfg, err := e.svc.ResolveEmbedding(ctx, kb.ID)
	require.NoError(t, err)
	assert.Equal(t, alt, cfg.EntryID)

	require.NoError(t, e.svc.UpdateKBEmbeddingConfig(ctx, 1, kb.ID, &alt, "ip"))
	cfg, err = e.svc.ResolveEmbedding(ctx, kb.ID)
	require.NoError(t, err)
	assert.Equal(t, alt, cfg.EntryID)

	conf, err := e.svc.GetKBEmbeddingConfig(ctx, kb.ID)
	require.NoError(t, err)
	require.NotNil(t, conf.EmbeddingEntryID)
	assert.Equal(t, alt, *conf.EmbeddingEntryID)
	assert.Len(t, conf.Items, 3)
	assert.Equal(t, int64(7), conf.PendingChunks)

	// 768 维合法；0、负数和超过 pgvector 存储上限才拒绝。
	entry, err := e.repo.GetEntryByID(ctx, alt)
	require.NoError(t, err)
	entry.Params = []byte(`{"dimensions":768}`)
	require.NoError(t, e.repo.SaveEntry(ctx, entry))
	require.NoError(t, e.svc.UpdateKBEmbeddingConfig(ctx, 1, kb.ID, &alt, "ip"))
	entry.Params = []byte(`{"dimensions":0}`)
	require.NoError(t, e.repo.SaveEntry(ctx, entry))
	err = e.svc.UpdateKBEmbeddingConfig(ctx, 1, kb.ID, &alt, "ip")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)

	// 清空 → 回退默认
	require.NoError(t, e.svc.UpdateKBEmbeddingConfig(ctx, 1, kb.ID, nil, "ip"))
	cfg, err = e.svc.ResolveEmbedding(ctx, kb.ID)
	require.NoError(t, err)
	assert.Equal(t, def, cfg.EntryID)

	// 非 embedding 条目 → 422
	chatEntry := e.repo.SeedModelEntry(svcID, model.ModelPurposeChat, "chat-x", false)
	err = e.svc.UpdateKBEmbeddingConfig(ctx, 1, kb.ID, &chatEntry, "ip")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
}

// TestKBRerankOverrideAndResolve 二期：知识库级重排覆盖与解析回退。
func TestKBRerankOverrideAndResolve(t *testing.T) {
	e := mcSetup(t)
	ctx := context.Background()
	kb := &model.KnowledgeBase{Name: "rerank-kb", Visibility: 1, CreatedBy: 1}
	require.NoError(t, e.env.KBs.Create(ctx, kb))

	svcID := e.repo.SeedModelService("rerank-svc", "https://8.8.8.8/v1", "k", true)
	def := e.repo.SeedModelEntry(svcID, model.ModelPurposeRerank, "bge-a", true)
	alt := e.repo.SeedModelEntry(svcID, model.ModelPurposeRerank, "bge-b", false)

	// 未覆盖 → 全局默认
	cfg, err := e.svc.ResolveRerank(ctx, kb.ID)
	require.NoError(t, err)
	assert.Equal(t, def, cfg.EntryID)

	// 设置覆盖 → 使用库级条目
	require.NoError(t, e.svc.UpdateKBRerankConfig(ctx, 1, kb.ID, &alt, "ip"))
	cfg, err = e.svc.ResolveRerank(ctx, kb.ID)
	require.NoError(t, err)
	assert.Equal(t, alt, cfg.EntryID)
	assert.Equal(t, 1, e.env.Audit.CountAction("kb.model_config_update"))

	conf, err := e.svc.GetKBRerankConfig(ctx, kb.ID)
	require.NoError(t, err)
	require.NotNil(t, conf.RerankEntryID)
	assert.Equal(t, alt, *conf.RerankEntryID)
	assert.Len(t, conf.Items, 2)

	// 清空 → 回退默认
	require.NoError(t, e.svc.UpdateKBRerankConfig(ctx, 1, kb.ID, nil, "ip"))
	cfg, err = e.svc.ResolveRerank(ctx, kb.ID)
	require.NoError(t, err)
	assert.Equal(t, def, cfg.EntryID)
	conf, err = e.svc.GetKBRerankConfig(ctx, kb.ID)
	require.NoError(t, err)
	assert.Nil(t, conf.RerankEntryID)

	// 非 rerank 条目 / 停用服务 / 不存在：拒绝
	chatEntry := e.repo.SeedModelEntry(svcID, model.ModelPurposeChat, "chat-x", false)
	err = e.svc.UpdateKBRerankConfig(ctx, 1, kb.ID, &chatEntry, "ip")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	offSvc := e.repo.SeedModelService("off", "https://8.8.8.8/v1", "k", false)
	offEntry := e.repo.SeedModelEntry(offSvc, model.ModelPurposeRerank, "off-rerank", false)
	err = e.svc.UpdateKBRerankConfig(ctx, 1, kb.ID, &offEntry, "ip")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	missing := int64(99999)
	err = e.svc.UpdateKBRerankConfig(ctx, 1, kb.ID, &missing, "ip")
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)

	// 库不存在 → 404
	err = e.svc.UpdateKBRerankConfig(ctx, 1, 99999, &alt, "ip")
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)
	_, err = e.svc.GetKBRerankConfig(ctx, 99999)
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)
}
