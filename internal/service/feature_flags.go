package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"woodpecker/internal/model"
)

// 功能开关 key（P1，后台管理员维护）。
const (
	FeatureSelfRegister = "self_register"
	FeatureFilePreview  = "file_preview"
	FeatureModelSelect  = "model_selection"
	FeatureAutoSync     = "auto_sync"
	FeatureMCP          = "mcp"
	FeatureGlobalSearch = "global_search"
	FeatureFeedback     = "feedback"
)

// defaultFeatureFlags 初始开关（与迁移种子一致；DB 缺行时按此兜底）。
var defaultFeatureFlags = []FeatureFlagItem{
	{Key: FeatureSelfRegister, Enabled: false, Description: "自助注册（登录页允许自助创建账号）"},
	{Key: FeatureFilePreview, Enabled: true, Description: "文件预览（文档内文件内容预览）"},
	{Key: FeatureModelSelect, Enabled: true, Description: "对话模型选择（问答页切换模型）"},
	{Key: FeatureAutoSync, Enabled: true, Description: "Git 定时同步（M14 自动拉取）"},
	{Key: FeatureMCP, Enabled: true, Description: "MCP 服务（/api/v1/mcp 端点）"},
	{Key: FeatureGlobalSearch, Enabled: true, Description: "全局搜索（顶栏跨域搜索）"},
	{Key: FeatureFeedback, Enabled: true, Description: "问答反馈（点踩与反馈列表）"},
}

// FeatureFlagItem 开关展示项。
type FeatureFlagItem struct {
	Key         string `json:"key"`
	Enabled     bool   `json:"enabled"`
	Description string `json:"description"`
	UpdatedAt   string `json:"updated_at,omitempty"`
}

// FeatureFlagStore 开关存储（repo.FeatureFlagRepo 满足）。
type FeatureFlagStore interface {
	List(ctx context.Context) ([]model.FeatureFlag, error)
	Upsert(ctx context.Context, key string, enabled bool, updatedBy int64) error
}

// FeatureFlagService 功能开关（P1）：平台级运行时开关，读取以 DB 为准、缺省回退内置默认。
type FeatureFlagService struct {
	store FeatureFlagStore
	audit *AuditService
}

func NewFeatureFlagService(store FeatureFlagStore, audit *AuditService) *FeatureFlagService {
	return &FeatureFlagService{store: store, audit: audit}
}

// List 全部开关（DB 行 + 内置默认补齐，按 key 排序）。
func (s *FeatureFlagService) List(ctx context.Context) ([]FeatureFlagItem, error) {
	rows, err := s.store.List(ctx)
	if err != nil {
		return nil, err
	}
	byKey := make(map[string]FeatureFlagItem, len(rows))
	for _, r := range rows {
		byKey[r.Key] = FeatureFlagItem{
			Key: r.Key, Enabled: r.Enabled, Description: r.Description,
			UpdatedAt: r.UpdatedAt.UTC().Format(time.RFC3339),
		}
	}
	items := make([]FeatureFlagItem, 0, len(defaultFeatureFlags))
	for _, d := range defaultFeatureFlags {
		if row, ok := byKey[d.Key]; ok {
			if row.Description == "" {
				row.Description = d.Description
			}
			items = append(items, row)
			delete(byKey, d.Key)
		} else {
			items = append(items, d)
		}
	}
	// 未来新增但代码未知的 key 也展示（可读性），追加在后。
	for _, row := range byKey {
		items = append(items, row)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Key < items[j].Key })
	return items, nil
}

// Enabled 单个开关是否开启；DB 读取失败/缺行按内置默认（安全项默认关闭）。
func (s *FeatureFlagService) Enabled(ctx context.Context, key string) bool {
	return s.EnabledMap(ctx)[key]
}

// EnabledMap 返回全部已知开关的有效值（DB 覆盖 + 内置默认），供登录用户前端消费。
// 读取失败时整体回退内置默认，与 Enabled 的容错语义一致。
func (s *FeatureFlagService) EnabledMap(ctx context.Context) map[string]bool {
	out := make(map[string]bool, len(defaultFeatureFlags))
	for _, d := range defaultFeatureFlags {
		out[d.Key] = d.Enabled
	}
	if s == nil || s.store == nil {
		return out
	}
	rows, err := s.store.List(ctx)
	if err != nil {
		return out
	}
	for _, r := range rows {
		if knownFeature(r.Key) {
			out[r.Key] = r.Enabled
		}
	}
	return out
}

// Update 批量更新（仅允许已知 key），逐项记审计 feature_flag.update。
func (s *FeatureFlagService) Update(ctx context.Context, actorID int64, flags map[string]bool, ip string) error {
	if len(flags) == 0 {
		return NewServiceError(CodeValidation, "至少提供一个功能开关")
	}
	keys := make([]string, 0, len(flags))
	normalized := make(map[string]bool, len(flags))
	for k, v := range flags {
		k = strings.TrimSpace(k)
		if !knownFeature(k) {
			return NewServiceError(CodeValidation, "未知的功能开关: "+k)
		}
		keys = append(keys, k)
		normalized[k] = v
	}
	sort.Strings(keys)
	for _, k := range keys {
		enabled := normalized[k]
		if err := s.store.Upsert(ctx, k, enabled, actorID); err != nil {
			return err
		}
		s.audit.Record(ctx, &actorID, "feature_flag.update", "feature_flag", nil,
			map[string]any{"key": k, "enabled": enabled}, ip)
	}
	return nil
}

func knownFeature(key string) bool {
	for _, d := range defaultFeatureFlags {
		if d.Key == key {
			return true
		}
	}
	return false
}

// FeatureGate 判定函数（middleware.FeatureGate 注入；nil=一律放行）。
type FeatureGate func(ctx context.Context, key string) bool
