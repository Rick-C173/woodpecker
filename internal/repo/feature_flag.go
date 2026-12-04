package repo

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"woodpecker/internal/model"
)

// FeatureFlagRepo 功能开关存储（P1）。
type FeatureFlagRepo struct {
	db *gorm.DB
}

func NewFeatureFlagRepo(db *gorm.DB) *FeatureFlagRepo {
	return &FeatureFlagRepo{db: db}
}

// List 全部开关（按 key 排序）。
func (r *FeatureFlagRepo) List(ctx context.Context) ([]model.FeatureFlag, error) {
	var rows []model.FeatureFlag
	err := r.db.WithContext(ctx).Order("key").Find(&rows).Error
	return rows, err
}

// Upsert 写入/更新单个开关。
func (r *FeatureFlagRepo) Upsert(ctx context.Context, key string, enabled bool, updatedBy int64) error {
	now := time.Now()
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"enabled", "updated_by", "updated_at"}),
	}).Create(&model.FeatureFlag{
		Key: key, Enabled: enabled, UpdatedBy: &updatedBy, UpdatedAt: now,
	}).Error
}
