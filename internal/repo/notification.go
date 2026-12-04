package repo

import (
	"context"
	"time"

	"gorm.io/gorm"

	"woodpecker/internal/model"
)

// NotificationRepo 站内通知存储（P3）。
type NotificationRepo struct{ db *gorm.DB }

func NewNotificationRepo(db *gorm.DB) *NotificationRepo { return &NotificationRepo{db: db} }

func (r *NotificationRepo) dbx(ctx context.Context) *gorm.DB { return r.db.WithContext(ctx) }

// Create 写入一条通知。
func (r *NotificationRepo) Create(ctx context.Context, n *model.Notification) error {
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now()
	}
	return r.dbx(ctx).Create(n).Error
}

// List 我的通知（新→旧，可分页/仅未读）。
func (r *NotificationRepo) List(ctx context.Context, userID int64, limit int, unreadOnly bool) ([]model.Notification, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	q := r.dbx(ctx).Where("user_id = ?", userID)
	if unreadOnly {
		q = q.Where("read_at IS NULL")
	}
	var rows []model.Notification
	err := q.Order("created_at DESC, id DESC").Limit(limit).Find(&rows).Error
	return rows, err
}

// UnreadCount 未读数。
func (r *NotificationRepo) UnreadCount(ctx context.Context, userID int64) (int64, error) {
	var n int64
	err := r.dbx(ctx).Model(&model.Notification{}).
		Where("user_id = ? AND read_at IS NULL", userID).Count(&n).Error
	return n, err
}

// MarkRead 标记单条已读（仅本人；已读重复调用幂等）。
func (r *NotificationRepo) MarkRead(ctx context.Context, id, userID int64) error {
	return r.dbx(ctx).Model(&model.Notification{}).
		Where("id = ? AND user_id = ? AND read_at IS NULL", id, userID).
		Update("read_at", time.Now()).Error
}

// MarkAllRead 全部已读。
func (r *NotificationRepo) MarkAllRead(ctx context.Context, userID int64) error {
	return r.dbx(ctx).Model(&model.Notification{}).
		Where("user_id = ? AND read_at IS NULL", userID).
		Update("read_at", time.Now()).Error
}
