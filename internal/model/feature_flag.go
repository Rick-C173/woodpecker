package model

import "time"

// FeatureFlag 功能开关（P1）：运行时启停可选/高风险能力，后台管理员维护。
type FeatureFlag struct {
	Key         string    `gorm:"primaryKey;column:key;size:64"`
	Enabled     bool      `gorm:"column:enabled"`
	Description string    `gorm:"column:description;size:255"`
	UpdatedBy   *int64    `gorm:"column:updated_by"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (FeatureFlag) TableName() string { return "feature_flags" }
