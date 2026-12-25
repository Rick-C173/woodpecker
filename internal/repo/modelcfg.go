package repo

import (
	"context"
	"time"

	"gorm.io/gorm"

	"woodpecker/internal/model"
)

// ModelServiceRow 服务列表行（含条目数）。
type ModelServiceRow struct {
	ID         int64
	Name       string
	BaseURL    string
	Enabled    bool
	EntryCount int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// ModelEntryRow 条目行（含服务信息）。
type ModelEntryRow struct {
	ID          int64
	ServiceID   int64
	ServiceName string
	Purpose     int16
	ModelName   string
	Params      []byte
	IsDefault   bool
	Enabled     bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ChatModelRow 对话模型目录行（系统 + 本人私有）。
type ChatModelRow struct {
	ID          int64
	ServiceID   int64
	ServiceName string
	BaseURL     string
	ModelName   string
	Params      []byte
	IsDefault   bool
	OwnerUserID *int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// DefaultModelConfig 默认模型配置快照（供 Provider 工厂使用；APIKey 为解密后的明文）。
type DefaultModelConfig struct {
	EntryID   int64
	ServiceID int64
	BaseURL   string
	APIKey    string
	ModelName string
	Params    string
}

type ModelCfgRepo struct{ db *gorm.DB }

func NewModelCfgRepo(db *gorm.DB) *ModelCfgRepo { return &ModelCfgRepo{db: db} }

func (r *ModelCfgRepo) dbx(ctx context.Context) *gorm.DB { return r.db.WithContext(ctx) }

// CreateService 创建服务；api_key_enc 已由上层加密。
func (r *ModelCfgRepo) CreateService(ctx context.Context, s *model.ModelService) error {
	return r.dbx(ctx).Create(s).Error
}

func (r *ModelCfgRepo) SaveService(ctx context.Context, s *model.ModelService) error {
	return r.dbx(ctx).Save(s).Error
}

func (r *ModelCfgRepo) GetServiceByID(ctx context.Context, id int64) (*model.ModelService, error) {
	var s model.ModelService
	if err := r.dbx(ctx).First(&s, id).Error; err != nil {
		if isNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *ModelCfgRepo) ListServices(ctx context.Context) ([]ModelServiceRow, error) {
	const q = `
SELECT s.id, s.name, s.base_url, s.enabled, s.created_at, s.updated_at,
       (SELECT COUNT(*) FROM model_entries e WHERE e.service_id = s.id) AS entry_count
FROM model_services s
WHERE s.owner_user_id IS NULL
ORDER BY s.id ASC`
	var rows []ModelServiceRow
	err := r.dbx(ctx).Raw(q).Scan(&rows).Error
	return rows, err
}

func (r *ModelCfgRepo) DeleteService(ctx context.Context, id int64) error {
	return r.dbx(ctx).Where("id = ?", id).Delete(&model.ModelService{}).Error
}

func (r *ModelCfgRepo) CountEntriesByService(ctx context.Context, serviceID int64) (int64, error) {
	var n int64
	err := r.dbx(ctx).Model(&model.ModelEntry{}).Where("service_id = ?", serviceID).Count(&n).Error
	return n, err
}

// CountDefaultEntries 指定服务下被标记为「某用途默认」的条目数。
// 停用服务前必须为 0：GetDefaultEntry 带 `AND s.enabled = TRUE`，
// 停用持有默认条目的服务会让该用途整体失去默认配置（问答/检索/摄取同时失效）。
func (r *ModelCfgRepo) CountDefaultEntries(ctx context.Context, serviceID int64) (int64, error) {
	var n int64
	err := r.dbx(ctx).Model(&model.ModelEntry{}).
		Where("service_id = ? AND is_default = TRUE", serviceID).
		Where("EXISTS (SELECT 1 FROM model_services s WHERE s.id = model_entries.service_id AND s.owner_user_id IS NULL)").
		Count(&n).Error
	return n, err
}

// ---- 平台级显式归属方法（P2-4）：所有 SQL 显式限定 owner_user_id IS NULL，绝不触达用户私有模型 ----

// GetPlatformServiceByID 仅返回平台服务；私有服务一律按 ErrNotFound 处理。
func (r *ModelCfgRepo) GetPlatformServiceByID(ctx context.Context, id int64) (*model.ModelService, error) {
	var s model.ModelService
	if err := r.dbx(ctx).Where("id = ? AND owner_user_id IS NULL", id).First(&s).Error; err != nil {
		if isNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *ModelCfgRepo) SavePlatformService(ctx context.Context, s *model.ModelService) error {
	res := r.dbx(ctx).Model(&model.ModelService{}).
		Where("id = ? AND owner_user_id IS NULL", s.ID).
		Updates(map[string]any{
			"name": s.Name, "base_url": s.BaseURL, "api_key_enc": s.APIKeyEnc,
			"enabled": s.Enabled, "updated_at": s.UpdatedAt,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ModelCfgRepo) DeletePlatformService(ctx context.Context, id int64) error {
	res := r.dbx(ctx).Where("id = ? AND owner_user_id IS NULL", id).Delete(&model.ModelService{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ModelCfgRepo) SavePlatformEntry(ctx context.Context, e *model.ModelEntry) error {
	res := r.dbx(ctx).Model(&model.ModelEntry{}).
		Where("id = ?", e.ID).
		Where("EXISTS (SELECT 1 FROM model_services s WHERE s.id = model_entries.service_id AND s.owner_user_id IS NULL)").
		Updates(map[string]any{
			"purpose": e.Purpose, "model_name": e.ModelName, "params": e.Params,
			"is_default": e.IsDefault, "updated_at": e.UpdatedAt,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ModelCfgRepo) DeletePlatformEntry(ctx context.Context, id int64) error {
	res := r.dbx(ctx).Where("id = ?", id).
		Where("EXISTS (SELECT 1 FROM model_services s WHERE s.id = model_entries.service_id AND s.owner_user_id IS NULL)").
		Delete(&model.ModelEntry{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- 用户私有模型显式归属方法（P2-4）：严格按 owner_user_id = ? 限定 ----

func (r *ModelCfgRepo) SaveUserService(ctx context.Context, s *model.ModelService) error {
	if s.OwnerUserID == nil {
		return ErrNotFound
	}
	res := r.dbx(ctx).Model(&model.ModelService{}).
		Where("id = ? AND owner_user_id = ?", s.ID, *s.OwnerUserID).
		Updates(map[string]any{
			"name": s.Name, "base_url": s.BaseURL, "api_key_enc": s.APIKeyEnc, "updated_at": s.UpdatedAt,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ModelCfgRepo) SaveUserEntry(ctx context.Context, e *model.ModelEntry, ownerID int64) error {
	res := r.dbx(ctx).Model(&model.ModelEntry{}).
		Where("id = ?", e.ID).
		Where("EXISTS (SELECT 1 FROM model_services s WHERE s.id = model_entries.service_id AND s.owner_user_id = ?)", ownerID).
		Updates(map[string]any{
			"model_name": e.ModelName, "params": e.Params, "updated_at": e.UpdatedAt,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ModelCfgRepo) DeleteUserService(ctx context.Context, id, ownerID int64) error {
	res := r.dbx(ctx).Where("id = ? AND owner_user_id = ?", id, ownerID).Delete(&model.ModelService{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ModelCfgRepo) CreateEntry(ctx context.Context, e *model.ModelEntry) error {
	return r.dbx(ctx).Create(e).Error
}

func (r *ModelCfgRepo) SaveEntry(ctx context.Context, e *model.ModelEntry) error {
	return r.dbx(ctx).Save(e).Error
}

func (r *ModelCfgRepo) GetEntryByID(ctx context.Context, id int64) (*model.ModelEntry, error) {
	var e model.ModelEntry
	if err := r.dbx(ctx).First(&e, id).Error; err != nil {
		if isNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &e, nil
}

func (r *ModelCfgRepo) ListEntries(ctx context.Context, serviceID int64, purpose int16) ([]ModelEntryRow, error) {
	const q = `
SELECT e.id, e.service_id, s.name AS service_name, e.purpose, e.model_name, e.params,
       e.is_default, s.enabled, e.created_at, e.updated_at
FROM model_entries e
JOIN model_services s ON s.id = e.service_id
WHERE s.owner_user_id IS NULL
  AND (? = 0 OR e.service_id = ?) AND (? = 0 OR e.purpose = ?)
ORDER BY e.purpose ASC, e.id ASC`
	var rows []ModelEntryRow
	err := r.dbx(ctx).Raw(q, serviceID, serviceID, purpose, purpose).Scan(&rows).Error
	return rows, err
}

func (r *ModelCfgRepo) DeleteEntry(ctx context.Context, id int64) error {
	return r.dbx(ctx).Where("id = ?", id).Delete(&model.ModelEntry{}).Error
}

// GetDefaultEntry 指定用途的默认条目（仅启用中的服务）；无则 ErrNotFound。
func (r *ModelCfgRepo) GetDefaultEntry(ctx context.Context, purpose int16) (*model.ModelEntry, *model.ModelService, error) {
	var e model.ModelEntry
	err := r.dbx(ctx).
		Joins("JOIN model_services s ON s.id = model_entries.service_id AND s.enabled = TRUE AND s.owner_user_id IS NULL").
		Where("model_entries.purpose = ? AND model_entries.is_default = TRUE", purpose).
		First(&e).Error
	if err != nil {
		if isNoRows(err) {
			return nil, nil, ErrNotFound
		}
		return nil, nil, err
	}
	var s model.ModelService
	if err := r.dbx(ctx).First(&s, e.ServiceID).Error; err != nil {
		return nil, nil, err
	}
	return &e, &s, nil
}

// ListChatModelRows 当前用户可用的对话条目：系统条目（owner_user_id IS NULL）+ 本人私有，
// 仅启用服务、purpose=chat。排序：系统在前、默认优先、id 升序。
func (r *ModelCfgRepo) ListChatModelRows(ctx context.Context, userID int64) ([]ChatModelRow, error) {
	const q = `
SELECT e.id, e.service_id, s.name AS service_name, s.base_url, e.model_name, e.params,
       e.is_default, s.owner_user_id, e.created_at, e.updated_at
FROM model_entries e
JOIN model_services s ON s.id = e.service_id
WHERE e.purpose = ? AND s.enabled = TRUE
  AND (s.owner_user_id IS NULL OR s.owner_user_id = ?)
ORDER BY (s.owner_user_id IS NULL) DESC, e.is_default DESC, e.id ASC`
	var rows []ChatModelRow
	err := r.dbx(ctx).Raw(q, model.ModelPurposeChat, userID).Scan(&rows).Error
	return rows, err
}

// GetEntryWithService 条目 + 所属服务（归属/启用校验用）。
func (r *ModelCfgRepo) GetEntryWithService(ctx context.Context, entryID int64) (*model.ModelEntry, *model.ModelService, error) {
	e, err := r.GetEntryByID(ctx, entryID)
	if err != nil {
		return nil, nil, err
	}
	s, err := r.GetServiceByID(ctx, e.ServiceID)
	if err != nil {
		return nil, nil, err
	}
	return e, s, nil
}

// CreateServiceWithEntry 事务内创建服务与条目（用户模型原子创建）。
func (r *ModelCfgRepo) CreateServiceWithEntry(ctx context.Context, s *model.ModelService, e *model.ModelEntry) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(s).Error; err != nil {
			return err
		}
		e.ServiceID = s.ID
		return tx.Create(e).Error
	})
}

// CountServicesByOwner 用户私有服务数（模型数量上限校验）。
func (r *ModelCfgRepo) CountServicesByOwner(ctx context.Context, userID int64) (int64, error) {
	var n int64
	err := r.dbx(ctx).Model(&model.ModelService{}).Where("owner_user_id = ?", userID).Count(&n).Error
	return n, err
}

// SetDefaultEntry 事务内切换平台默认：目标必须是属于平台服务（owner_user_id IS NULL）的对应用途条目，
// 私有条目即使传入 ID 也会被拒绝（P2-4）。清旧默认也只作用于平台条目。
func (r *ModelCfgRepo) SetDefaultEntry(ctx context.Context, purpose int16, entryID int64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cnt int64
		if err := tx.Model(&model.ModelEntry{}).
			Where("model_entries.id = ? AND model_entries.purpose = ?", entryID, purpose).
			Joins("JOIN model_services s ON s.id = model_entries.service_id AND s.owner_user_id IS NULL").
			Count(&cnt).Error; err != nil {
			return err
		}
		if cnt == 0 {
			return ErrNotFound
		}
		if err := tx.Model(&model.ModelEntry{}).
			Where("purpose = ? AND is_default = TRUE", purpose).
			Where("EXISTS (SELECT 1 FROM model_services s WHERE s.id = model_entries.service_id AND s.owner_user_id IS NULL)").
			Update("is_default", false).Error; err != nil {
			return err
		}
		res := tx.Model(&model.ModelEntry{}).
			Where("id = ? AND purpose = ?", entryID, purpose).
			Update("is_default", true)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		return nil
	})
}
