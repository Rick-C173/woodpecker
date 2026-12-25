package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"woodpecker/internal/cache"
	"woodpecker/internal/httpx"
	"woodpecker/internal/llm"
	"woodpecker/internal/model"
	"woodpecker/internal/netguard"
	"woodpecker/internal/repo"
)

// 错误码 MODEL_001~004 定义于 httpx/errcode.go（全局唯一事实源）。

// 模型服务字段上限。
const (
	maxModelServiceName = 100
	maxModelServiceURL  = 500
	maxModelName        = 200
)

// modelCacheTTL 默认配置缓存时长；写操作即时失效。
const modelCacheTTL = 5 * time.Minute

// ModelCipher API Key 加解密接口（crypto.AESGCM 满足）。
type ModelCipher interface {
	Encrypt(plaintext []byte) ([]byte, error)
	Decrypt(ciphertext []byte) ([]byte, error)
}

// KBModelCfgRepo 知识库级模型配置存储（*repo.KBRepo 满足；二期重排 / 三期向量覆盖）。
type KBModelCfgRepo interface {
	GetRerankEntryID(ctx context.Context, kbID int64) (*int64, error)
	SetRerankEntryID(ctx context.Context, kbID int64, entryID *int64) error
	GetEmbeddingEntryID(ctx context.Context, kbID int64) (*int64, error)
	SetEmbeddingEntryID(ctx context.Context, kbID int64, entryID *int64) error
}

// ChunkEmbeddingStats 分块向量归属统计（三期：重建索引进度提示）。
type ChunkEmbeddingStats interface {
	CountChunksNotUsingEntry(ctx context.Context, kbID, entryID int64) (int64, error)
}

// ModelCfgRepo 模型配置存储接口（实现在 internal/repo）。
// 平台方法全部限定 owner_user_id IS NULL，用户私有方法全部限定 owner_user_id = ?（P2-4）。
type ModelCfgRepo interface {
	CreateService(ctx context.Context, s *model.ModelService) error
	GetPlatformServiceByID(ctx context.Context, id int64) (*model.ModelService, error)
	SavePlatformService(ctx context.Context, s *model.ModelService) error
	DeletePlatformService(ctx context.Context, id int64) error
	GetServiceByID(ctx context.Context, id int64) (*model.ModelService, error)
	ListServices(ctx context.Context) ([]repo.ModelServiceRow, error)
	CountEntriesByService(ctx context.Context, serviceID int64) (int64, error)
	// CountDefaultEntries 该平台服务下 is_default=true 的条目数（停用前的守门条件）。
	CountDefaultEntries(ctx context.Context, serviceID int64) (int64, error)
	CreateEntry(ctx context.Context, e *model.ModelEntry) error
	SavePlatformEntry(ctx context.Context, e *model.ModelEntry) error
	GetEntryByID(ctx context.Context, id int64) (*model.ModelEntry, error)
	ListEntries(ctx context.Context, serviceID int64, purpose int16) ([]repo.ModelEntryRow, error)
	DeletePlatformEntry(ctx context.Context, id int64) error
	GetDefaultEntry(ctx context.Context, purpose int16) (*model.ModelEntry, *model.ModelService, error)
	SetDefaultEntry(ctx context.Context, purpose int16, entryID int64) error
	// 用户私有对话模型（一期）：全部按 owner_user_id 限定
	ListChatModelRows(ctx context.Context, userID int64) ([]repo.ChatModelRow, error)
	GetEntryWithService(ctx context.Context, entryID int64) (*model.ModelEntry, *model.ModelService, error)
	CreateServiceWithEntry(ctx context.Context, s *model.ModelService, e *model.ModelEntry) error
	CountServicesByOwner(ctx context.Context, userID int64) (int64, error)
	SaveUserService(ctx context.Context, s *model.ModelService) error
	SaveUserEntry(ctx context.Context, e *model.ModelEntry, ownerID int64) error
	DeleteUserService(ctx context.Context, id, ownerID int64) error
}

// ModelConfigService 模型服务配置。
type ModelConfigService struct {
	repo     ModelCfgRepo
	cipher   ModelCipher
	cache    cache.KVCache
	tester   llm.Tester
	audit    *AuditService
	now      func() time.Time
	cacheTTL time.Duration
	// validateUserURL 用户私有模型的 Base URL 校验（默认禁止内网/回环；测试可注入）。
	validateUserURL func(string) error
	// kbRepo 知识库级模型配置（二期重排 / 三期向量覆盖；可为 nil，表示未启用）。
	kbRepo KBModelCfgRepo
	// chunkStats 分块向量归属统计（可选；用于展示待重建分块数）。
	chunkStats ChunkEmbeddingStats
}

func NewModelConfigService(cfgRepo ModelCfgRepo, cipher ModelCipher, kv cache.KVCache, tester llm.Tester, audit *AuditService) *ModelConfigService {
	return &ModelConfigService{
		repo: cfgRepo, cipher: cipher, cache: kv, tester: tester, audit: audit,
		now: time.Now, cacheTTL: modelCacheTTL, validateUserURL: validateUserModelBaseURL,
	}
}

// SetKBModelConfigRepo 注入知识库级模型配置存储（二期重排 / 三期向量覆盖；生产环境必须注入）。
func (s *ModelConfigService) SetKBModelConfigRepo(r KBModelCfgRepo) { s.kbRepo = r }

// SetChunkEmbeddingStats 注入分块向量归属统计（三期重建索引进度提示；可选）。
func (s *ModelConfigService) SetChunkEmbeddingStats(r ChunkEmbeddingStats) { s.chunkStats = r }

// SetUserBaseURLValidator 注入用户模型 Base URL 校验（测试用；默认拒绝内网/回环）。
func (s *ModelConfigService) SetUserBaseURLValidator(fn func(string) error) {
	if fn != nil {
		s.validateUserURL = fn
	}
}

// SetClock 注入时钟（测试用）。
func (s *ModelConfigService) SetClock(now func() time.Time) { s.now = now }

// cacheKey 各用途默认配置的缓存键。
func cacheKey(purpose int16) string { return "wp:model-default:" + fmt.Sprint(purpose) }

// invalidateDefaults 任一写操作后失效三个用途的缓存。
func (s *ModelConfigService) invalidateDefaults(ctx context.Context) {
	for _, p := range []int16{model.ModelPurposeChat, model.ModelPurposeEmbedding, model.ModelPurposeRerank} {
		_ = s.cache.Del(ctx, cacheKey(p))
	}
}

// ---- 响应结构 ----

type ModelServiceItem struct {
	ID         int64  `json:"id"`          // 服务 ID
	Name       string `json:"name"`        // 服务名称
	BaseURL    string `json:"base_url"`    // OpenAI 兼容端点前缀
	Enabled    bool   `json:"enabled"`     // 是否启用（停用持有默认条目的服务 → MODEL_004）
	EntryCount int64  `json:"entry_count"` // 服务下条目数
	HasKey     bool   `json:"has_key"`     // API Key 永不回显明文，仅返回此标记
	CreatedAt  string `json:"created_at"`  // 创建时间 RFC3339 UTC
	UpdatedAt  string `json:"updated_at"`  // 最近更新时间 RFC3339 UTC
}

type ModelEntryItem struct {
	ID          int64  `json:"id"`           // 条目 ID
	ServiceID   int64  `json:"service_id"`   // 所属服务 ID
	ServiceName string `json:"service_name"` // 所属服务名称
	Purpose     string `json:"purpose"`      // 用途：chat|embedding|rerank
	ModelName   string `json:"model_name"`   // 模型名称
	Params      string `json:"params"`       // 模型参数 JSON 字符串（temperature/top_p/dimensions/top_n 等）
	IsDefault   bool   `json:"is_default"`   // 该用途唯一默认条目
	Enabled     bool   `json:"enabled"`      // 是否启用
	CreatedAt   string `json:"created_at"`   // 创建时间 RFC3339 UTC
	UpdatedAt   string `json:"updated_at"`   // 最近更新时间 RFC3339 UTC
}

func (s *ModelConfigService) toServiceItem(r repo.ModelServiceRow) ModelServiceItem {
	return ModelServiceItem{
		ID: r.ID, Name: r.Name, BaseURL: r.BaseURL, Enabled: r.Enabled,
		EntryCount: r.EntryCount, HasKey: true,
		CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: r.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func (s *ModelConfigService) toEntryItem(r repo.ModelEntryRow) ModelEntryItem {
	return ModelEntryItem{
		ID: r.ID, ServiceID: r.ServiceID, ServiceName: r.ServiceName,
		Purpose: model.ModelPurposeName(r.Purpose), ModelName: r.ModelName,
		Params:    string(r.Params),
		IsDefault: r.IsDefault, Enabled: r.Enabled,
		CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: r.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// ---- 服务 CRUD ----

// ListServices 服务列表（API Key 不回显）。
func (s *ModelConfigService) ListServices(ctx context.Context) ([]ModelServiceItem, error) {
	rows, err := s.repo.ListServices(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]ModelServiceItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, s.toServiceItem(r))
	}
	return items, nil
}

// CreateService 创建服务：名称/BaseURL 必填，API Key 加密落库。
func (s *ModelConfigService) CreateService(ctx context.Context, actorID int64, name, baseURL, apiKey, ip string) (*ModelServiceItem, error) {
	name, baseURL = strings.TrimSpace(name), strings.TrimSpace(baseURL)
	if name == "" || len(name) > maxModelServiceName {
		return nil, NewServiceError(CodeValidation, "服务名称不能为空且不超过 100 字符")
	}
	if err := validateBaseURL(baseURL); err != nil {
		return nil, err
	}
	if strings.TrimSpace(apiKey) == "" {
		return nil, NewServiceError(CodeValidation, "API Key 不能为空")
	}
	enc, err := s.cipher.Encrypt([]byte(apiKey))
	if err != nil {
		return nil, err
	}
	now := s.now()
	svc := &model.ModelService{Name: name, BaseURL: baseURL, APIKeyEnc: enc, Enabled: true, CreatedAt: now, UpdatedAt: now}
	if err := s.repo.CreateService(ctx, svc); err != nil {
		return nil, err
	}
	s.audit.Record(ctx, &actorID, "model.service_update", "model_service", &svc.ID,
		map[string]any{"action": "create", "name": name}, ip)
	s.invalidateDefaults(ctx)
	return &ModelServiceItem{
		ID: svc.ID, Name: name, BaseURL: baseURL, Enabled: true, HasKey: true,
		CreatedAt: now.UTC().Format(time.RFC3339), UpdatedAt: now.UTC().Format(time.RFC3339),
	}, nil
}

// UpdateService 更新/启停：各字段缺省表示不修改；API Key 缺省不修改。
func (s *ModelConfigService) UpdateService(ctx context.Context, actorID, id int64, name, baseURL, apiKey *string, enabled *bool, ip string) (*ModelServiceItem, error) {
	svc, err := s.repo.GetPlatformServiceByID(ctx, id)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "模型服务不存在")
		}
		return nil, err
	}
	detail := map[string]any{}
	if name != nil {
		n := strings.TrimSpace(*name)
		if n == "" || len(n) > maxModelServiceName {
			return nil, NewServiceError(CodeValidation, "服务名称不能为空且不超过 100 字符")
		}
		svc.Name, detail["name"] = n, n
	}
	if baseURL != nil {
		b := strings.TrimSpace(*baseURL)
		if err := validateBaseURL(b); err != nil {
			return nil, err
		}
		svc.BaseURL, detail["base_url"] = b, b
	}
	if apiKey != nil && strings.TrimSpace(*apiKey) != "" {
		enc, err := s.cipher.Encrypt([]byte(*apiKey))
		if err != nil {
			return nil, err
		}
		svc.APIKeyEnc = enc
		detail["api_key"] = "replaced"
	}
	if enabled != nil {
		// 停用持有默认条目的服务 → 422 MODEL_004（「已停用的服务不允许
		// 作为默认」）：GetDefaultEntry 带 `AND s.enabled = TRUE`，一旦停用，该用途就没有默认
		// 配置，问答与检索/摄取同时抛 MODEL_001，管理员只是想「临时停用」却打死了整条 RAG 链路。
		if !*enabled {
			n, cerr := s.repo.CountDefaultEntries(ctx, svc.ID)
			if cerr != nil {
				return nil, cerr
			}
			if n > 0 {
				return nil, NewServiceError(httpx.CodeModelHasDefaultEntry, "服务下存在默认条目，请先取消默认")
			}
		}
		svc.Enabled = *enabled
		detail["enabled"] = *enabled
	}
	svc.UpdatedAt = s.now()
	if err := s.repo.SavePlatformService(ctx, svc); err != nil {
		return nil, err
	}
	s.audit.Record(ctx, &actorID, "model.service_update", "model_service", &id, detail, ip)
	s.invalidateDefaults(ctx)
	return &ModelServiceItem{
		ID: svc.ID, Name: svc.Name, BaseURL: svc.BaseURL, Enabled: svc.Enabled,
		HasKey:    true,
		CreatedAt: svc.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: svc.UpdatedAt.UTC().Format(time.RFC3339),
	}, nil
}

// DeleteService 删除服务：存在条目时 409 MODEL_003。
func (s *ModelConfigService) DeleteService(ctx context.Context, actorID, id int64, ip string) error {
	svc, err := s.repo.GetPlatformServiceByID(ctx, id)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return NewServiceError(CodeNotFound, "模型服务不存在")
		}
		return err
	}
	n, err := s.repo.CountEntriesByService(ctx, id)
	if err != nil {
		return err
	}
	if n > 0 {
		return NewServiceError(CodeModelHasEntries, "服务下存在模型条目，请先删除条目")
	}
	if err := s.repo.DeletePlatformService(ctx, id); err != nil {
		return err
	}
	s.audit.Record(ctx, &actorID, "model.service_update", "model_service", &id,
		map[string]any{"action": "delete", "name": svc.Name}, ip)
	s.invalidateDefaults(ctx)
	return nil
}

// TestConnection 逐项验证该服务下已有条目的用途连通性。
// 返回 purpose → "ok" 或 "err: 原因"；该服务未配置的用途不出现在结果中。
func (s *ModelConfigService) TestConnection(ctx context.Context, actorID, serviceID int64, ip string) (map[string]string, error) {
	svc, err := s.repo.GetPlatformServiceByID(ctx, serviceID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "模型服务不存在")
		}
		return nil, err
	}
	rows, err := s.repo.ListEntries(ctx, serviceID, 0)
	if err != nil {
		return nil, err
	}
	key, err := s.cipher.Decrypt(svc.APIKeyEnc)
	if err != nil {
		return nil, fmt.Errorf("解密 API Key: %w", err)
	}
	result := map[string]string{}
	tested := map[int16]bool{}
	for _, r := range rows {
		if tested[r.Purpose] {
			continue // 同用途多条目只测第一条
		}
		tested[r.Purpose] = true
		cfg := llm.ResolvedConfig{BaseURL: svc.BaseURL, APIKey: string(key), ModelName: r.ModelName, Params: string(r.Params)}
		var terr error
		switch r.Purpose {
		case model.ModelPurposeChat:
			terr = s.tester.TestChat(ctx, cfg)
		case model.ModelPurposeEmbedding:
			terr = s.tester.TestEmbedding(ctx, cfg)
		case model.ModelPurposeRerank:
			terr = s.tester.TestRerank(ctx, cfg)
		}
		if terr != nil {
			result[model.ModelPurposeName(r.Purpose)] = "err: " + terr.Error()
		} else {
			result[model.ModelPurposeName(r.Purpose)] = "ok"
		}
	}
	s.audit.Record(ctx, &actorID, "model.service_update", "model_service", &serviceID,
		map[string]any{"action": "test_connection", "result": result}, ip)
	return result, nil
}

// ---- 条目 CRUD ----

// ListEntries 条目列表（可按服务/用途过滤）。
func (s *ModelConfigService) ListEntries(ctx context.Context, serviceID int64, purpose int16) ([]ModelEntryItem, error) {
	rows, err := s.repo.ListEntries(ctx, serviceID, purpose)
	if err != nil {
		return nil, err
	}
	items := make([]ModelEntryItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, s.toEntryItem(r))
	}
	return items, nil
}

// entryInput 条目创建/更新公共校验：用途合法、模型名非空、params 为合法 JSON 对象。
func validateEntryInput(purpose int16, modelName, params string) error {
	if purpose == 0 {
		return NewServiceError(CodeValidation, "purpose 取值仅 chat|embedding|rerank")
	}
	if strings.TrimSpace(modelName) == "" || len(modelName) > maxModelName {
		return NewServiceError(CodeValidation, "模型名不能为空且不超过 200 字符")
	}
	if strings.TrimSpace(params) == "" {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(params), &m); err != nil {
		return NewServiceError(CodeValidation, "params 必须是合法的 JSON 对象")
	}
	if purpose == model.ModelPurposeEmbedding {
		if dims, ok := paramIntValue(m, "dimensions", "dims"); ok && (dims <= 0 || dims > 16000) {
			return NewServiceError(CodeValidation, "向量维度必须为 1～16000 的整数；超过 2000 维时无法使用 HNSW 索引，将退化为精确扫描")
		}
		if v, ok, err := paramFloatValue(m, "min_similarity"); err != nil || (ok && (v < 0 || v > 1)) {
			return NewServiceError(CodeValidation, "min_similarity 必须是 0～1 之间的数字（向量命中的余弦相似度下限）")
		}
	}
	if purpose == model.ModelPurposeRerank {
		// 不限定取值区间：不同重排服务的分数标度不同（归一化到 0～1，或未归一化的原始分）
		if _, _, err := paramFloatValue(m, "min_relevance"); err != nil {
			return NewServiceError(CodeValidation, "min_relevance 必须是数字（重排分数下限，低于它的分块不作为引用）")
		}
	}
	return nil
}

// paramFloatValue 读取 params 里的数字项（兼容 JSON 数字与数字字符串）；
// 项不存在返回 ok=false；存在但不是有限数字返回错误。
func paramFloatValue(m map[string]any, keys ...string) (value float64, ok bool, err error) {
	for _, key := range keys {
		v, exists := m[key]
		if !exists || v == nil {
			continue
		}
		switch n := v.(type) {
		case float64:
			if math.IsNaN(n) || math.IsInf(n, 0) {
				return 0, true, fmt.Errorf("%s 不是有限数字", key)
			}
			return n, true, nil
		case string:
			parsed, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
			if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
				return 0, true, fmt.Errorf("%s 不是数字", key)
			}
			return parsed, true, nil
		default:
			return 0, true, fmt.Errorf("%s 不是数字", key)
		}
	}
	return 0, false, nil
}

// ensureEmbeddingDimsUnchanged 校验向量条目更新 params 时 dimensions/dims 保持不变（含显式/未显式状态）。
// 改维度会让存量 chunks 的 embedding_dim 与新查询向量维度错位；检索超参（min_similarity 等）不受影响。
func ensureEmbeddingDimsUnchanged(oldParams, newParams string) error {
	oldDims, oldExplicit := embeddingDimsParam(oldParams)
	newDims, newExplicit := embeddingDimsParam(newParams)
	if oldDims != newDims || oldExplicit != newExplicit {
		return NewServiceError(CodeValidation,
			"向量条目不可原地修改 params.dimensions/dims（会改变向量维度归属）；仅可调整 min_similarity 等检索超参，换模型请新建条目并重建索引")
	}
	return nil
}

func embeddingDimsParam(params string) (int, bool) {
	if strings.TrimSpace(params) == "" {
		return 0, false
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(params), &m); err != nil {
		return 0, false
	}
	return paramIntValue(m, "dimensions", "dims")
}

// paramFloatPtrFromJSON 从模型条目 params（JSON 字符串，可为空）读取阈值项：
// 返回 nil 表示「未配置/非法」，非 nil 返回具体数值——显式配置 0 不会被哨兵吞掉（P2-6）。
func paramFloatPtrFromJSON(params, key string) *float64 {
	if strings.TrimSpace(params) == "" {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(params), &m); err != nil {
		return nil
	}
	v, ok, err := paramFloatValue(m, key)
	if err != nil || !ok {
		return nil
	}
	return &v
}

// CreateEntry 创建平台条目（私有服务不属于平台管理域，按 404 处理）。
func (s *ModelConfigService) CreateEntry(ctx context.Context, actorID, serviceID int64, purposeStr, modelName, params string, isDefault bool, ip string) (*ModelEntryItem, error) {
	svc, err := s.repo.GetPlatformServiceByID(ctx, serviceID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "模型服务不存在")
		}
		return nil, err
	}
	purpose, ok := model.ParseModelPurpose(purposeStr)
	if !ok {
		return nil, NewServiceError(CodeValidation, "purpose 取值仅 chat|embedding|rerank")
	}
	if err := validateEntryInput(purpose, modelName, params); err != nil {
		return nil, err
	}
	if isDefault && !svc.Enabled {
		return nil, NewServiceError(CodeValidation, "已停用的服务不允许作为默认")
	}
	if strings.TrimSpace(params) == "" {
		params = "{}"
	}
	// 先落库为非默认，再经 SetDefaultEntry 清同用途旧默认（部分唯一索引保证唯一）
	now := s.now()
	e := &model.ModelEntry{ServiceID: serviceID, Purpose: purpose, ModelName: modelName, Params: []byte(params), IsDefault: false, CreatedAt: now, UpdatedAt: now}
	if err := s.repo.CreateEntry(ctx, e); err != nil {
		return nil, err
	}
	if isDefault {
		if err := s.repo.SetDefaultEntry(ctx, purpose, e.ID); err != nil {
			return nil, err
		}
	}
	s.audit.Record(ctx, &actorID, "model.entry_update", "model_entry", &e.ID,
		map[string]any{"action": "create", "service_id": serviceID, "purpose": purposeStr, "model": modelName, "is_default": isDefault}, ip)
	s.invalidateDefaults(ctx)
	return &ModelEntryItem{
		ID: e.ID, ServiceID: serviceID, ServiceName: svc.Name,
		Purpose: purposeStr, ModelName: modelName, Params: params,
		IsDefault: isDefault, Enabled: svc.Enabled,
		CreatedAt: now.UTC().Format(time.RFC3339), UpdatedAt: now.UTC().Format(time.RFC3339),
	}, nil
}

// UpdateEntry 更新条目：字段缺省不修改；isDefault=true 切换默认（服务须启用中）。
func (s *ModelConfigService) UpdateEntry(ctx context.Context, actorID, id int64, purposeStr, modelName, params *string, isDefault *bool, ip string) (*ModelEntryItem, error) {
	e, err := s.repo.GetEntryByID(ctx, id)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "模型条目不存在")
		}
		return nil, err
	}
	svc, err := s.repo.GetServiceByID(ctx, e.ServiceID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "模型服务不存在")
		}
		return nil, err
	}
	// P2-4：平台条目管理域不能触碰用户私有服务下的条目。
	if svc.OwnerUserID != nil {
		return nil, NewServiceError(CodeNotFound, "模型条目不存在")
	}
	detail := map[string]any{}
	if purposeStr != nil {
		p, ok := model.ParseModelPurpose(*purposeStr)
		if !ok {
			return nil, NewServiceError(CodeValidation, "purpose 取值仅 chat|embedding|rerank")
		}
		if p != e.Purpose {
			// 跨用途改参会令旧用途默认漂移、向量/对话/重排语义混用（P2-4）。
			return nil, NewServiceError(CodeValidation, "模型用途（purpose）不可原地修改，请新建对应用途的条目")
		}
	}
	if e.Purpose == model.ModelPurposeEmbedding {
		// 三期：向量条目 ID 与维度即分块向量归属，原地改模型/维度会造成旧向量与新查询向量混比；
		// 但 params 中的检索超参（min_similarity 等）允许在线调参（P2-6）。
		if modelName != nil && *modelName != e.ModelName {
			return nil, NewServiceError(CodeValidation, "向量模型条目的 model_name 不可原地修改；请新建条目并切换后重建索引")
		}
		if params != nil {
			if err := ensureEmbeddingDimsUnchanged(string(e.Params), *params); err != nil {
				return nil, err
			}
		}
	}
	if modelName != nil {
		if err := validateEntryInput(e.Purpose, *modelName, "{}"); err != nil {
			return nil, err
		}
		e.ModelName, detail["model"] = *modelName, *modelName
	}
	if params != nil {
		if err := validateEntryInput(e.Purpose, "x", *params); err != nil {
			return nil, err
		}
		p := *params
		if strings.TrimSpace(p) == "" {
			p = "{}"
		}
		e.Params, detail["params"] = []byte(p), p
	}
	if isDefault != nil && *isDefault {
		if !svc.Enabled {
			return nil, NewServiceError(CodeValidation, "已停用的服务不允许作为默认")
		}
		if err := s.repo.SetDefaultEntry(ctx, e.Purpose, e.ID); err != nil {
			return nil, err
		}
		// 与 SetDefaultEntry 结果保持一致：随后的 SavePlatformEntry 局部写回时不会覆盖掉默认标记
		e.IsDefault = true
		detail["is_default"] = true
	}
	if isDefault != nil && !*isDefault && e.IsDefault {
		return nil, NewServiceError(httpx.CodeModelDefaultLocked, "默认条目不可取消默认，请先将默认切换到其他条目")
	}
	e.UpdatedAt = s.now()
	if err := s.repo.SavePlatformEntry(ctx, e); err != nil {
		return nil, err
	}
	// isDefault 切换后重读最新状态
	if isDefault != nil {
		e, err = s.repo.GetEntryByID(ctx, id)
		if err != nil {
			return nil, err
		}
	}
	s.audit.Record(ctx, &actorID, "model.entry_update", "model_entry", &id, detail, ip)
	s.invalidateDefaults(ctx)
	return &ModelEntryItem{
		ID: e.ID, ServiceID: e.ServiceID, ServiceName: svc.Name,
		Purpose: model.ModelPurposeName(e.Purpose), ModelName: e.ModelName,
		Params: string(e.Params), IsDefault: e.IsDefault, Enabled: svc.Enabled,
		CreatedAt: e.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: e.UpdatedAt.UTC().Format(time.RFC3339),
	}, nil
}

// DeleteEntry 删除条目：默认条目拦截 MODEL_002。
func (s *ModelConfigService) DeleteEntry(ctx context.Context, actorID, id int64, ip string) error {
	e, err := s.repo.GetEntryByID(ctx, id)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return NewServiceError(CodeNotFound, "模型条目不存在")
		}
		return err
	}
	if svc, serr := s.repo.GetServiceByID(ctx, e.ServiceID); serr != nil {
		if errors.Is(serr, repo.ErrNotFound) {
			return NewServiceError(CodeNotFound, "模型条目不存在")
		}
		return serr
	} else if svc.OwnerUserID != nil {
		// P2-4：私有条目只能由其属主通过 /me 私有模型接口管理。
		return NewServiceError(CodeNotFound, "模型条目不存在")
	}
	if e.IsDefault {
		return NewServiceError(httpx.CodeModelDefaultLocked, "默认条目不可删除，请先将默认切换到其他条目")
	}
	if err := s.repo.DeletePlatformEntry(ctx, id); err != nil {
		return err
	}
	s.audit.Record(ctx, &actorID, "model.entry_update", "model_entry", &id,
		map[string]any{"action": "delete", "purpose": model.ModelPurposeName(e.Purpose)}, ip)
	s.invalidateDefaults(ctx)
	return nil
}

// ---- 默认配置（带缓存） ----

// cachedDefault 缓存载荷：API Key 存密文（base64），命中后再解密。
type cachedDefault struct {
	EntryID   int64  `json:"entry_id"`
	ServiceID int64  `json:"service_id"`
	BaseURL   string `json:"base_url"`
	APIKeyEnc string `json:"api_key_enc"`
	ModelName string `json:"model_name"`
	Params    string `json:"params"`
}

// GetDefault 解析某用途的默认配置（Redis 缓存 + 写时失效）；无默认 → MODEL_001。
func (s *ModelConfigService) GetDefault(ctx context.Context, purpose int16) (llm.ResolvedConfig, error) {
	key := cacheKey(purpose)
	if raw, ok, _ := s.cache.Get(ctx, key); ok {
		var cd cachedDefault
		if err := json.Unmarshal([]byte(raw), &cd); err == nil {
			enc, derr := base64.StdEncoding.DecodeString(cd.APIKeyEnc)
			if derr == nil {
				if plain, perr := s.cipher.Decrypt(enc); perr == nil {
					return llm.ResolvedConfig{
						EntryID: cd.EntryID, BaseURL: cd.BaseURL, APIKey: string(plain),
						ModelName: cd.ModelName, Params: cd.Params,
					}, nil
				}
			}
		}
		// 缓存损坏：静默回源
		_ = s.cache.Del(ctx, key)
	}
	e, svc, err := s.repo.GetDefaultEntry(ctx, purpose)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return llm.ResolvedConfig{}, NewServiceError(CodeModelNoDefault, fmt.Sprintf("用途 %s 缺少默认模型条目", model.ModelPurposeName(purpose)))
		}
		return llm.ResolvedConfig{}, err
	}
	plain, err := s.cipher.Decrypt(svc.APIKeyEnc)
	if err != nil {
		return llm.ResolvedConfig{}, fmt.Errorf("解密 API Key: %w", err)
	}
	cfg := llm.ResolvedConfig{EntryID: e.ID, BaseURL: svc.BaseURL, APIKey: string(plain), ModelName: e.ModelName, Params: string(e.Params)}
	if payload, jerr := json.Marshal(cachedDefault{
		EntryID: e.ID, ServiceID: svc.ID, BaseURL: svc.BaseURL,
		APIKeyEnc: base64.StdEncoding.EncodeToString(svc.APIKeyEnc),
		ModelName: e.ModelName, Params: string(e.Params),
	}); jerr == nil {
		_ = s.cache.Set(ctx, key, string(payload), s.cacheTTL)
	}
	return cfg, nil
}

func validateBaseURL(u string) error {
	if u == "" || len(u) > maxModelServiceURL {
		return NewServiceError(CodeValidation, "Base URL 不能为空且不超过 500 字符")
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return NewServiceError(CodeValidation, "Base URL 必须以 http:// 或 https:// 开头")
	}
	return nil
}

// ================= 对话模型选择（一期）：用户私有模型 =================

// maxUserChatModels 单用户私有模型数量上限。
const maxUserChatModels = 10

// ChatModelItem 对话模型目录条目。
type ChatModelItem struct {
	ID          int64  `json:"id"`
	ServiceName string `json:"service_name"`
	ModelName   string `json:"model_name"`
	IsDefault   bool   `json:"is_default"`
	Owner       string `json:"owner"` // system|user
}

// ChatModelCatalog 对话模型目录（系统 + 我的）。
type ChatModelCatalog struct {
	System []ChatModelItem `json:"system"`
	Mine   []ChatModelItem `json:"mine"`
}

// UserChatModelItem 用户私有对话模型（API Key 不回显）。
type UserChatModelItem struct {
	ID          int64  `json:"id"`
	ServiceID   int64  `json:"service_id"`
	ServiceName string `json:"service_name"`
	ModelName   string `json:"model_name"`
	BaseURL     string `json:"base_url"`
	HasKey      bool   `json:"has_key"`
	Params      string `json:"params"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// ListChatModels 当前用户可用的对话模型目录（系统 + 本人私有，仅启用服务）。
func (s *ModelConfigService) ListChatModels(ctx context.Context, userID int64) (*ChatModelCatalog, error) {
	rows, err := s.repo.ListChatModelRows(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := &ChatModelCatalog{System: []ChatModelItem{}, Mine: []ChatModelItem{}}
	for _, r := range rows {
		item := ChatModelItem{ID: r.ID, ServiceName: r.ServiceName, ModelName: r.ModelName, IsDefault: r.IsDefault}
		if r.OwnerUserID == nil {
			item.Owner = "system"
			out.System = append(out.System, item)
		} else {
			item.Owner = "user"
			out.Mine = append(out.Mine, item)
		}
	}
	return out, nil
}

// ListUserChatModels 我的对话模型（管理页：含 Base URL / 参数 / 时间）。
func (s *ModelConfigService) ListUserChatModels(ctx context.Context, userID int64) ([]UserChatModelItem, error) {
	rows, err := s.repo.ListChatModelRows(ctx, userID)
	if err != nil {
		return nil, err
	}
	items := make([]UserChatModelItem, 0)
	for _, r := range rows {
		if r.OwnerUserID == nil {
			continue // 系统模型不在管理页展示
		}
		items = append(items, UserChatModelItem{
			ID: r.ID, ServiceID: r.ServiceID, ServiceName: r.ServiceName,
			ModelName: r.ModelName, BaseURL: r.BaseURL, HasKey: true,
			Params:    string(r.Params),
			CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt: r.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	return items, nil
}

// CreateUserChatModel 创建用户私有对话模型（服务 + chat 条目，事务）。
func (s *ModelConfigService) CreateUserChatModel(
	ctx context.Context, userID int64, name, baseURL, apiKey, modelName, params, ip string,
) (*UserChatModelItem, error) {
	name, baseURL = strings.TrimSpace(name), strings.TrimSpace(baseURL)
	modelName = strings.TrimSpace(modelName)
	if name == "" || len(name) > maxModelServiceName {
		return nil, NewServiceError(CodeValidation, "模型名称不能为空且不超过 100 字符")
	}
	if err := s.validateUserURL(baseURL); err != nil {
		return nil, err
	}
	if strings.TrimSpace(apiKey) == "" {
		return nil, NewServiceError(CodeValidation, "API Key 不能为空")
	}
	if err := validateEntryInput(model.ModelPurposeChat, modelName, params); err != nil {
		return nil, err
	}
	n, err := s.repo.CountServicesByOwner(ctx, userID)
	if err != nil {
		return nil, err
	}
	if n >= maxUserChatModels {
		return nil, NewServiceError(httpx.CodeModelUserLimit, "自定义模型数量已达上限（10 个）")
	}
	enc, err := s.cipher.Encrypt([]byte(apiKey))
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(params) == "" {
		params = "{}"
	}
	now := s.now()
	owner := userID
	svc := &model.ModelService{
		Name: name, BaseURL: baseURL, APIKeyEnc: enc, Enabled: true,
		OwnerUserID: &owner, CreatedAt: now, UpdatedAt: now,
	}
	entry := &model.ModelEntry{
		Purpose: model.ModelPurposeChat, ModelName: modelName,
		Params: []byte(params), IsDefault: false, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.CreateServiceWithEntry(ctx, svc, entry); err != nil {
		return nil, err
	}
	s.audit.Record(ctx, &userID, "model.user_update", "model_entry", &entry.ID,
		map[string]any{"action": "create", "service": name, "model": modelName}, ip)
	return userChatModelItem(entry, svc), nil
}

// UpdateUserChatModel 修改用户私有模型；字段缺省不修改，api_key 缺省不修改。
func (s *ModelConfigService) UpdateUserChatModel(
	ctx context.Context, userID, entryID int64, name, baseURL, apiKey, modelName, params *string, ip string,
) (*UserChatModelItem, error) {
	entry, svc, err := s.ownedChatEntry(ctx, userID, entryID)
	if err != nil {
		return nil, err
	}
	detail := map[string]any{}
	if name != nil {
		n := strings.TrimSpace(*name)
		if n == "" || len(n) > maxModelServiceName {
			return nil, NewServiceError(CodeValidation, "模型名称不能为空且不超过 100 字符")
		}
		svc.Name, detail["name"] = n, n
	}
	if baseURL != nil {
		b := strings.TrimSpace(*baseURL)
		if err := s.validateUserURL(b); err != nil {
			return nil, err
		}
		svc.BaseURL, detail["base_url"] = b, b
	}
	if apiKey != nil && strings.TrimSpace(*apiKey) != "" {
		enc, err := s.cipher.Encrypt([]byte(*apiKey))
		if err != nil {
			return nil, err
		}
		svc.APIKeyEnc = enc
		detail["api_key"] = "replaced"
	}
	if modelName != nil {
		if err := validateEntryInput(model.ModelPurposeChat, *modelName, "{}"); err != nil {
			return nil, err
		}
		entry.ModelName, detail["model"] = strings.TrimSpace(*modelName), *modelName
	}
	if params != nil {
		if err := validateEntryInput(model.ModelPurposeChat, "x", *params); err != nil {
			return nil, err
		}
		p := strings.TrimSpace(*params)
		if p == "" {
			p = "{}"
		}
		entry.Params, detail["params"] = []byte(p), p
	}
	now := s.now()
	svc.UpdatedAt, entry.UpdatedAt = now, now
	if err := s.repo.SaveUserService(ctx, svc); err != nil {
		return nil, err
	}
	if err := s.repo.SaveUserEntry(ctx, entry, userID); err != nil {
		return nil, err
	}
	s.audit.Record(ctx, &userID, "model.user_update", "model_entry", &entryID, detail, ip)
	return userChatModelItem(entry, svc), nil
}

// DeleteUserChatModel 删除用户私有模型（删除服务，条目级联）。
func (s *ModelConfigService) DeleteUserChatModel(ctx context.Context, userID, entryID int64, ip string) error {
	entry, svc, err := s.ownedChatEntry(ctx, userID, entryID)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteUserService(ctx, svc.ID, userID); err != nil {
		return err
	}
	s.audit.Record(ctx, &userID, "model.user_update", "model_entry", &entryID,
		map[string]any{"action": "delete", "service": svc.Name, "model": entry.ModelName}, ip)
	return nil
}

// TestUserChatModel 用户模型对话连通性测试，返回 "ok" 或 "err: 原因"。
func (s *ModelConfigService) TestUserChatModel(ctx context.Context, userID, entryID int64, ip string) (string, error) {
	entry, svc, err := s.ownedChatEntry(ctx, userID, entryID)
	if err != nil {
		return "", err
	}
	key, err := s.cipher.Decrypt(svc.APIKeyEnc)
	if err != nil {
		return "", fmt.Errorf("解密 API Key: %w", err)
	}
	cfg := llm.ResolvedConfig{
		EntryID: entry.ID, BaseURL: svc.BaseURL, APIKey: string(key),
		ModelName: entry.ModelName, Params: string(entry.Params), PublicEgressOnly: true,
	}
	result := "ok"
	if terr := s.tester.TestChat(ctx, cfg); terr != nil {
		result = "err: " + terr.Error()
	}
	s.audit.Record(ctx, &userID, "model.user_update", "model_entry", &entryID,
		map[string]any{"action": "test_connection", "result": result}, ip)
	return result, nil
}

// ResolveChatEntry 解析用户显式选择的对话模型条目（系统条目或本人私有）。
func (s *ModelConfigService) ResolveChatEntry(ctx context.Context, userID, entryID int64) (llm.ResolvedConfig, error) {
	entry, svc, err := s.repo.GetEntryWithService(ctx, entryID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return llm.ResolvedConfig{}, NewServiceError(CodeNotFound, "模型不存在")
		}
		return llm.ResolvedConfig{}, err
	}
	if entry.Purpose != model.ModelPurposeChat {
		return llm.ResolvedConfig{}, NewServiceError(CodeValidation, "仅支持对话模型")
	}
	if !svc.Enabled {
		return llm.ResolvedConfig{}, NewServiceError(CodeValidation, "模型未启用")
	}
	if svc.OwnerUserID != nil && *svc.OwnerUserID != userID {
		return llm.ResolvedConfig{}, NewServiceError(CodeNotFound, "模型不存在")
	}
	key, err := s.cipher.Decrypt(svc.APIKeyEnc)
	if err != nil {
		return llm.ResolvedConfig{}, fmt.Errorf("解密 API Key: %w", err)
	}
	return llm.ResolvedConfig{
		EntryID: entry.ID, BaseURL: svc.BaseURL, APIKey: string(key),
		ModelName: entry.ModelName, Params: string(entry.Params),
		PublicEgressOnly: svc.OwnerUserID != nil,
	}, nil
}

// ownedChatEntry 取本人私有的 chat 条目；不存在/非本人/非对话用途均按不存在处理。
func (s *ModelConfigService) ownedChatEntry(ctx context.Context, userID, entryID int64) (*model.ModelEntry, *model.ModelService, error) {
	entry, svc, err := s.repo.GetEntryWithService(ctx, entryID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, nil, NewServiceError(CodeNotFound, "模型不存在")
		}
		return nil, nil, err
	}
	if svc.OwnerUserID == nil || *svc.OwnerUserID != userID {
		return nil, nil, NewServiceError(CodeNotFound, "模型不存在")
	}
	if entry.Purpose != model.ModelPurposeChat {
		return nil, nil, NewServiceError(CodeValidation, "仅支持对话模型")
	}
	return entry, svc, nil
}

func userChatModelItem(entry *model.ModelEntry, svc *model.ModelService) *UserChatModelItem {
	return &UserChatModelItem{
		ID: entry.ID, ServiceID: svc.ID, ServiceName: svc.Name, ModelName: entry.ModelName,
		BaseURL: svc.BaseURL, HasKey: true, Params: string(entry.Params),
		CreatedAt: entry.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: entry.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// validateUserModelBaseURL 用户模型 Base URL：仅 https，禁止回环/私网/链路本地/云元数据地址。
// 保存时做一次 DNS 校验；运行时由 llm 的 DialContext 再次校验解析后的 IP，防 DNS rebinding。
func validateUserModelBaseURL(raw string) error {
	if err := validateBaseURL(raw); err != nil {
		return err
	}
	if err := netguard.ValidatePublicBaseURL(raw); err != nil {
		return NewServiceError(CodeValidation, err.Error())
	}
	return nil
}

// ================= 知识库级模型配置（二期：重排覆盖） =================

// KBRerankConfig 知识库重排配置（当前覆盖 + 可选条目）。
type KBRerankConfig struct {
	// RerankEntryID 当前覆盖；nil = 跟随全局默认
	RerankEntryID *int64 `json:"rerank_entry_id"`
	// Items 可选的 rerank 条目（含启用状态，仅系统模型）
	Items []ModelEntryItem `json:"items"`
}

// GetKBRerankConfig 知识库重排配置（管理员）。
func (s *ModelConfigService) GetKBRerankConfig(ctx context.Context, kbID int64) (*KBRerankConfig, error) {
	if s.kbRepo == nil {
		return nil, NewServiceError(CodeValidation, "知识库模型配置未启用")
	}
	entryID, err := s.kbRepo.GetRerankEntryID(ctx, kbID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "知识库不存在")
		}
		return nil, err
	}
	rows, err := s.repo.ListEntries(ctx, 0, model.ModelPurposeRerank)
	if err != nil {
		return nil, err
	}
	items := make([]ModelEntryItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, s.toEntryItem(r))
	}
	return &KBRerankConfig{RerankEntryID: entryID, Items: items}, nil
}

// UpdateKBRerankConfig 设置/清空知识库重排覆盖（仅管理员；查询期生效，无需重建索引）。
func (s *ModelConfigService) UpdateKBRerankConfig(
	ctx context.Context, actorID, kbID int64, entryID *int64, ip string,
) error {
	if s.kbRepo == nil {
		return NewServiceError(CodeValidation, "知识库模型配置未启用")
	}
	if entryID != nil {
		entry, svc, err := s.repo.GetEntryWithService(ctx, *entryID)
		if err != nil {
			if errors.Is(err, repo.ErrNotFound) {
				return NewServiceError(CodeNotFound, "模型条目不存在")
			}
			return err
		}
		if entry.Purpose != model.ModelPurposeRerank {
			return NewServiceError(CodeValidation, "仅重排（rerank）模型可用于知识库配置")
		}
		if !svc.Enabled {
			return NewServiceError(CodeValidation, "模型服务未启用")
		}
		if svc.OwnerUserID != nil {
			return NewServiceError(CodeValidation, "用户自定义模型不能用于知识库配置")
		}
	}
	if err := s.kbRepo.SetRerankEntryID(ctx, kbID, entryID); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return NewServiceError(CodeNotFound, "知识库不存在")
		}
		return err
	}
	var value any
	if entryID != nil {
		value = *entryID
	}
	s.audit.Record(ctx, &actorID, "kb.model_config_update", "kb", &kbID,
		map[string]any{"rerank_entry_id": value}, ip)
	return nil
}

// ResolveRerank 解析知识库使用的重排模型：库级覆盖（可用时）> 全局默认。
// 覆盖失效（条目删除/服务停用/非系统模型）时回退默认，避免管理员误配置打断检索。
func (s *ModelConfigService) ResolveRerank(ctx context.Context, kbID int64) (llm.ResolvedConfig, error) {
	if s.kbRepo == nil {
		return s.GetDefault(ctx, model.ModelPurposeRerank)
	}
	entryID, err := s.kbRepo.GetRerankEntryID(ctx, kbID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return s.GetDefault(ctx, model.ModelPurposeRerank)
		}
		return llm.ResolvedConfig{}, err
	}
	if entryID == nil {
		return s.GetDefault(ctx, model.ModelPurposeRerank)
	}
	entry, svc, err := s.repo.GetEntryWithService(ctx, *entryID)
	if err != nil || entry.Purpose != model.ModelPurposeRerank ||
		!svc.Enabled || svc.OwnerUserID != nil {
		return s.GetDefault(ctx, model.ModelPurposeRerank)
	}
	key, err := s.cipher.Decrypt(svc.APIKeyEnc)
	if err != nil {
		return llm.ResolvedConfig{}, fmt.Errorf("解密 API Key: %w", err)
	}
	return llm.ResolvedConfig{
		EntryID: entry.ID, BaseURL: svc.BaseURL, APIKey: string(key),
		ModelName: entry.ModelName, Params: string(entry.Params),
	}, nil
}

// ================= 知识库级向量模型配置（三期：embedding 覆盖） =================

// KBEmbeddingConfig 知识库向量模型配置（当前覆盖 + 可选条目 + 待重建分块数）。
type KBEmbeddingConfig struct {
	// EmbeddingEntryID 当前覆盖；nil = 跟随全局默认
	EmbeddingEntryID *int64 `json:"embedding_entry_id"`
	// Items 可选的 embedding 条目（含启用状态，仅系统模型）
	Items []ModelEntryItem `json:"items"`
	// PendingChunks 尚未使用当前生效向量模型的分块数（>0 表示需要重建索引）
	PendingChunks int64 `json:"pending_chunks"`
}

// GetKBEmbeddingConfig 知识库向量模型配置（管理员）。
func (s *ModelConfigService) GetKBEmbeddingConfig(ctx context.Context, kbID int64) (*KBEmbeddingConfig, error) {
	if s.kbRepo == nil {
		return nil, NewServiceError(CodeValidation, "知识库模型配置未启用")
	}
	entryID, err := s.kbRepo.GetEmbeddingEntryID(ctx, kbID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "知识库不存在")
		}
		return nil, err
	}
	rows, err := s.repo.ListEntries(ctx, 0, model.ModelPurposeEmbedding)
	if err != nil {
		return nil, err
	}
	items := make([]ModelEntryItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, s.toEntryItem(r))
	}
	// 当前生效模型：覆盖优先，否则全局默认
	effectiveID := int64(0)
	if entryID != nil {
		effectiveID = *entryID
	} else if cfg, derr := s.GetDefault(ctx, model.ModelPurposeEmbedding); derr == nil {
		effectiveID = cfg.EntryID
	}
	pending := int64(0)
	if s.chunkStats != nil && effectiveID > 0 {
		if n, cerr := s.chunkStats.CountChunksNotUsingEntry(ctx, kbID, effectiveID); cerr == nil {
			pending = n
		}
	}
	return &KBEmbeddingConfig{
		EmbeddingEntryID: entryID,
		Items:            items,
		PendingChunks:    pending,
	}, nil
}

// UpdateKBEmbeddingConfig 设置/清空知识库向量模型覆盖（仅管理员）。
// 切换后旧向量不会参与向量检索，需要重建索引才会恢复完整召回。
func (s *ModelConfigService) UpdateKBEmbeddingConfig(
	ctx context.Context, actorID, kbID int64, entryID *int64, ip string,
) error {
	if s.kbRepo == nil {
		return NewServiceError(CodeValidation, "知识库模型配置未启用")
	}
	if entryID != nil {
		entry, svc, err := s.repo.GetEntryWithService(ctx, *entryID)
		if err != nil {
			if errors.Is(err, repo.ErrNotFound) {
				return NewServiceError(CodeNotFound, "模型条目不存在")
			}
			return err
		}
		if entry.Purpose != model.ModelPurposeEmbedding {
			return NewServiceError(CodeValidation, "仅向量（embedding）模型可用于知识库配置")
		}
		if !svc.Enabled {
			return NewServiceError(CodeValidation, "模型服务未启用")
		}
		if svc.OwnerUserID != nil {
			return NewServiceError(CodeValidation, "用户自定义模型不能用于知识库配置")
		}
		if err := validateEmbeddingDimensions(entry); err != nil {
			return err
		}
	}
	if err := s.kbRepo.SetEmbeddingEntryID(ctx, kbID, entryID); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return NewServiceError(CodeNotFound, "知识库不存在")
		}
		return err
	}
	var value any
	if entryID != nil {
		value = *entryID
	}
	s.audit.Record(ctx, &actorID, "kb.model_config_update", "kb", &kbID,
		map[string]any{"embedding_entry_id": value}, ip)
	return nil
}

// ResolveEmbedding 解析知识库使用的向量模型：库级覆盖（可用时）> 全局默认。
func (s *ModelConfigService) ResolveEmbedding(ctx context.Context, kbID int64) (llm.ResolvedConfig, error) {
	if s.kbRepo == nil {
		return s.GetDefault(ctx, model.ModelPurposeEmbedding)
	}
	entryID, err := s.kbRepo.GetEmbeddingEntryID(ctx, kbID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return s.GetDefault(ctx, model.ModelPurposeEmbedding)
		}
		return llm.ResolvedConfig{}, err
	}
	if entryID == nil {
		return s.GetDefault(ctx, model.ModelPurposeEmbedding)
	}
	entry, svc, err := s.repo.GetEntryWithService(ctx, *entryID)
	if err != nil || entry.Purpose != model.ModelPurposeEmbedding ||
		!svc.Enabled || svc.OwnerUserID != nil {
		return s.GetDefault(ctx, model.ModelPurposeEmbedding)
	}
	key, err := s.cipher.Decrypt(svc.APIKeyEnc)
	if err != nil {
		return llm.ResolvedConfig{}, fmt.Errorf("解密 API Key: %w", err)
	}
	return llm.ResolvedConfig{
		EntryID: entry.ID, BaseURL: svc.BaseURL, APIKey: string(key),
		ModelName: entry.ModelName, Params: string(entry.Params),
	}, nil
}

// validateEmbeddingDimensions 校验模型参数中的 dimensions（兼容 dims）。
// 存储使用裸 vector，支持不同模型/知识库使用不同维度；未声明时由 Provider
// 按实际返回向量推断。pgvector 单向量存储上限为 16000 维，HNSW 索引上限另见索引迁移。
func validateEmbeddingDimensions(entry *model.ModelEntry) error {
	if len(entry.Params) == 0 {
		return nil
	}
	var p map[string]any
	if err := json.Unmarshal(entry.Params, &p); err != nil {
		return NewServiceError(CodeValidation, "params 必须是合法的 JSON 对象")
	}
	dims, ok := paramIntValue(p, "dimensions", "dims")
	if !ok {
		return nil
	}
	if dims <= 0 || dims > 16000 {
		return NewServiceError(CodeValidation, "向量维度必须为 1～16000 的整数；超过 2000 维时无法使用 HNSW 索引，将退化为精确扫描")
	}
	return nil
}

// paramIntValue 从已解析的参数对象读取整数（兼容 JSON number 与数字字符串）。
func paramIntValue(p map[string]any, keys ...string) (int, bool) {
	for _, key := range keys {
		v, exists := p[key]
		if !exists || v == nil {
			continue
		}
		switch n := v.(type) {
		case float64:
			if n == math.Trunc(n) {
				return int(n), true
			}
		case string:
			if parsed, err := strconv.Atoi(strings.TrimSpace(n)); err == nil {
				return parsed, true
			}
		}
	}
	return 0, false
}
