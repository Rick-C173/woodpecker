package repo

import (
	"context"
	"time"

	"gorm.io/gorm"

	"woodpecker/internal/model"
)

// KBIconRepo 知识库图标存取（一行一库）：
// 上传图片存 data（BYTEA），内置图标存 icon_key + color。
type KBIconRepo struct{ db *gorm.DB }

func NewKBIconRepo(db *gorm.DB) *KBIconRepo { return &KBIconRepo{db: db} }

func (r *KBIconRepo) dbx(ctx context.Context) *gorm.DB { return r.db.WithContext(ctx) }

// UpsertUpload 写入上传图标（替换旧图标，并清空内置图标字段）。
func (r *KBIconRepo) UpsertUpload(ctx context.Context, kbID int64, data []byte) error {
	return r.dbx(ctx).Exec(
		`INSERT INTO kb_icons (kb_id, data, icon_key, color, updated_at) VALUES (?, ?, NULL, NULL, ?)
		 ON CONFLICT (kb_id) DO UPDATE SET data = EXCLUDED.data, icon_key = NULL, color = NULL, updated_at = EXCLUDED.updated_at`,
		kbID, data, time.Now(),
	).Error
}

// UpsertBuiltin 写入内置图标（替换旧图标，并清空上传内容）。
func (r *KBIconRepo) UpsertBuiltin(ctx context.Context, kbID int64, iconKey, color string) error {
	return r.dbx(ctx).Exec(
		`INSERT INTO kb_icons (kb_id, data, icon_key, color, updated_at) VALUES (?, NULL, ?, ?, ?)
		 ON CONFLICT (kb_id) DO UPDATE SET data = NULL, icon_key = EXCLUDED.icon_key, color = EXCLUDED.color, updated_at = EXCLUDED.updated_at`,
		kbID, iconKey, color, time.Now(),
	).Error
}

// Get 取图标记录；不存在返回 ErrNotFound。
func (r *KBIconRepo) Get(ctx context.Context, kbID int64) (*model.KBIcon, error) {
	var row model.KBIcon
	if err := r.dbx(ctx).First(&row, "kb_id = ?", kbID).Error; err != nil {
		if isNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &row, nil
}

// Delete 删除图标（恢复首字母回退）；不存在视为成功。
func (r *KBIconRepo) Delete(ctx context.Context, kbID int64) error {
	return r.dbx(ctx).Exec("DELETE FROM kb_icons WHERE kb_id = ?", kbID).Error
}

// Exists 是否已设置图标。
func (r *KBIconRepo) Exists(ctx context.Context, kbID int64) (bool, error) {
	var n int64
	err := r.dbx(ctx).Model(&model.KBIcon{}).Where("kb_id = ?", kbID).Count(&n).Error
	return n > 0, err
}
