package repo

import (
	"context"
	"time"

	"gorm.io/gorm"

	"woodpecker/internal/model"
)

// UserAvatarRepo 用户头像存取（BYTEA，一行一用户）。
type UserAvatarRepo struct{ db *gorm.DB }

func NewUserAvatarRepo(db *gorm.DB) *UserAvatarRepo { return &UserAvatarRepo{db: db} }

func (r *UserAvatarRepo) dbx(ctx context.Context) *gorm.DB { return r.db.WithContext(ctx) }

// Upsert 写入头像（替换同一用户的旧头像）。
func (r *UserAvatarRepo) Upsert(ctx context.Context, userID int64, data []byte) error {
	return r.dbx(ctx).Exec(
		`INSERT INTO user_avatars (user_id, data, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT (user_id) DO UPDATE SET data = EXCLUDED.data, updated_at = EXCLUDED.updated_at`,
		userID, data, time.Now(),
	).Error
}

// Get 取头像内容；不存在返回 ErrNotFound。
func (r *UserAvatarRepo) Get(ctx context.Context, userID int64) ([]byte, time.Time, error) {
	var row model.UserAvatar
	if err := r.dbx(ctx).First(&row, "user_id = ?", userID).Error; err != nil {
		if isNoRows(err) {
			return nil, time.Time{}, ErrNotFound
		}
		return nil, time.Time{}, err
	}
	return row.Data, row.UpdatedAt, nil
}

// Delete 删除头像（恢复首字母头像）；不存在视为成功。
func (r *UserAvatarRepo) Delete(ctx context.Context, userID int64) error {
	return r.dbx(ctx).Exec("DELETE FROM user_avatars WHERE user_id = ?", userID).Error
}

// Exists 是否已上传头像。
func (r *UserAvatarRepo) Exists(ctx context.Context, userID int64) (bool, error) {
	var n int64
	err := r.dbx(ctx).Model(&model.UserAvatar{}).Where("user_id = ?", userID).Count(&n).Error
	return n > 0, err
}
