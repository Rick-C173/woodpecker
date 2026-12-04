package repo

import (
	"context"

	"gorm.io/gorm"

	"woodpecker/internal/model"
)

// PlatformStats 平台业务统计（P1 平台首页）。
type PlatformStats struct {
	UsersTotal          int64 `json:"users_total"`
	UsersActive         int64 `json:"users_active"`
	KBsTotal            int64 `json:"kbs_total"`
	DocumentsTotal      int64 `json:"documents_total"`
	DocumentsReady      int64 `json:"documents_ready"`
	DocumentsFailed     int64 `json:"documents_failed"`
	DocumentsProcessing int64 `json:"documents_processing"`
	ConversationsTotal  int64 `json:"conversations_total"`
	FeedbacksTotal      int64 `json:"feedbacks_total"`
	ModelServices       int64 `json:"model_services_enabled"`
}

// OverviewRepo 首页聚合查询（只读计数，不返回业务正文）。
type OverviewRepo struct {
	db *gorm.DB
}

func NewOverviewRepo(db *gorm.DB) *OverviewRepo {
	return &OverviewRepo{db: db}
}

// PlatformStats 平台业务计数（全部轻量 COUNT）。
func (r *OverviewRepo) PlatformStats(ctx context.Context) (*PlatformStats, error) {
	out := &PlatformStats{}
	db := r.db.WithContext(ctx)
	if err := db.Model(&model.User{}).Count(&out.UsersTotal).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&model.User{}).Where("status = ?", model.UserStatusActive).
		Count(&out.UsersActive).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&model.KnowledgeBase{}).Count(&out.KBsTotal).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&model.Document{}).Count(&out.DocumentsTotal).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&model.Document{}).Where("status = ?", model.DocStatusReady).
		Count(&out.DocumentsReady).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&model.Document{}).Where("status = ?", model.DocStatusFailed).
		Count(&out.DocumentsFailed).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&model.Document{}).Where("status IN ?", []int16{model.DocStatusPending, model.DocStatusProcessing}).
		Count(&out.DocumentsProcessing).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&model.Conversation{}).Count(&out.ConversationsTotal).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&model.Feedback{}).Count(&out.FeedbacksTotal).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&model.ModelService{}).Where("enabled = ?", true).
		Count(&out.ModelServices).Error; err != nil {
		return nil, err
	}
	return out, nil
}
