package repo

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	"woodpecker/internal/model"
)

// InviteRepo 邀请存储：每邮箱一条，重复邀请覆盖 token。
type InviteRepo struct{ db *gorm.DB }

func NewInviteRepo(db *gorm.DB) *InviteRepo { return &InviteRepo{db: db} }

func (r *InviteRepo) dbx(ctx context.Context) *gorm.DB { return r.db.WithContext(ctx) }

// GetByEmail 按邮箱取邀请；不存在返回 ErrNotFound。
func (r *InviteRepo) GetByEmail(ctx context.Context, email string) (*model.Invite, error) {
	var m model.Invite
	if err := r.dbx(ctx).Where("email = ?", email).First(&m).Error; err != nil {
		if isNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &m, nil
}

// GetByTokenHash 按 token 哈希取邀请；不存在返回 ErrNotFound。
func (r *InviteRepo) GetByTokenHash(ctx context.Context, tokenHash string) (*model.Invite, error) {
	var m model.Invite
	if err := r.dbx(ctx).Where("token_hash = ?", tokenHash).First(&m).Error; err != nil {
		if isNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &m, nil
}

// GetByID 按 ID 取邀请；不存在返回 ErrNotFound。
func (r *InviteRepo) GetByID(ctx context.Context, id int64) (*model.Invite, error) {
	var m model.Invite
	if err := r.dbx(ctx).First(&m, id).Error; err != nil {
		if isNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &m, nil
}

// Save 创建或覆盖（按 email 唯一冲突更新 token/状态/有效期/发送信息）。
func (r *InviteRepo) Save(ctx context.Context, m *model.Invite) error {
	return r.dbx(ctx).Save(m).Error
}

// Create 幂等插入：邮箱已存在时更新为一次全新邀请（覆盖 token/重置状态/目标资料）。
func (r *InviteRepo) Upsert(ctx context.Context, m *model.Invite) error {
	return r.dbx(ctx).Exec(`
INSERT INTO invites (email, token_hash, status, expires_at, send_status, send_count,
    admin_role, username, display_name, phone, created_by, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (email) DO UPDATE SET
    token_hash = EXCLUDED.token_hash,
    status     = EXCLUDED.status,
    expires_at = EXCLUDED.expires_at,
    accepted_at = NULL,
    accepted_by = NULL,
    send_status = EXCLUDED.send_status,
    send_error  = NULL,
    admin_role  = EXCLUDED.admin_role,
    username    = EXCLUDED.username,
    display_name = EXCLUDED.display_name,
    phone       = EXCLUDED.phone,
    updated_at  = EXCLUDED.updated_at
`, m.Email, m.TokenHash, m.Status, m.ExpiresAt, m.SendStatus, m.SendCount,
		m.AdminRole, m.Username, m.DisplayName, m.Phone, m.CreatedBy, time.Now(), time.Now()).Error
}

// MarkSentIfUnchanged 只在邀请仍持有本次 token 哈希时记录发送结果。
// 管理员在 SMTP 期间重发会替换 token，此时旧请求不得覆盖新邀请的发送状态。
func (r *InviteRepo) MarkSentIfUnchanged(ctx context.Context, id int64, tokenHash string, sendStatus int16, sendErr string) error {
	updates := map[string]any{
		"send_status": sendStatus,
		"send_count":  gorm.Expr("send_count + 1"),
		"updated_at":  time.Now(),
	}
	if sendErr == "" {
		updates["send_error"] = nil
	} else {
		updates["send_error"] = sendErr
	}
	return r.dbx(ctx).Model(&model.Invite{}).
		Where("id = ? AND token_hash = ?", id, tokenHash).
		Updates(updates).Error
}

// MarkAccepted 标记已接受（条件更新：仅 pending 可改为 accepted，不覆盖并发撤销/重复接受）。
func (r *InviteRepo) MarkAccepted(ctx context.Context, id, userID int64) error {
	return r.dbx(ctx).Model(&model.Invite{}).
		Where("id = ? AND status = ?", id, model.InviteStatusPending).
		Updates(map[string]any{
			"status":      model.InviteStatusAccepted,
			"accepted_at": time.Now(),
			"accepted_by": userID,
			"updated_at":  time.Now(),
		}).Error
}

// Revoke 撤销（条件更新：仅 pending 可撤销，绝不覆盖已 accepted 的邀请）。
func (r *InviteRepo) Revoke(ctx context.Context, id int64) error {
	return r.dbx(ctx).Model(&model.Invite{}).
		Where("id = ? AND status = ?", id, model.InviteStatusPending).
		Updates(map[string]any{"status": model.InviteStatusRevoked, "updated_at": time.Now()}).Error
}

// CountPendingByUsernameExceptEmail 其他邮箱的有效待接受邀请是否已占用该用户名。
// exceptEmail 非空时排除同邮箱旧邀请（同邮箱重发/覆盖应允许保留原用户名）；
// 过期是派生状态，不参与用户名预占用。
func (r *InviteRepo) CountPendingByUsernameExceptEmail(ctx context.Context, username, exceptEmail string) (int64, error) {
	var n int64
	tx := r.dbx(ctx).Model(&model.Invite{}).
		Where("status = ? AND username = ? AND expires_at > ?", model.InviteStatusPending, username, time.Now())
	if exceptEmail != "" {
		// 邮箱在写入前已统一转为小写；LOWER 兼容历史大写数据。
		tx = tx.Where("LOWER(email) <> ?", strings.ToLower(strings.TrimSpace(exceptEmail)))
	}
	err := tx.Count(&n).Error
	return n, err
}

// HealthStats 邮件发送健康（P1 后台只读）：待接受邀请数 + 近 24h 发送失败数。
func (r *InviteRepo) HealthStats(ctx context.Context, since time.Time) (pending, failed int64, err error) {
	if err := r.dbx(ctx).Model(&model.Invite{}).
		Where("status = ? AND expires_at > ?", model.InviteStatusPending, time.Now()).
		Count(&pending).Error; err != nil {
		return 0, 0, err
	}
	if err := r.dbx(ctx).Model(&model.Invite{}).
		Where("send_status = ? AND updated_at >= ?", model.InviteSentFailed, since).
		Count(&failed).Error; err != nil {
		return 0, 0, err
	}
	return pending, failed, nil
}

// InviteListQuery 邀请列表查询条件。
type InviteListQuery struct {
	Status *int16
	// Expired=true 仅筛「仍为 pending 但已过期」的派生状态；与 Status 互斥使用。
	Expired bool
	From    *time.Time
	To      *time.Time
	Page    int
	Size    int
}

// List 分页列表（created_at 倒序）。
func (r *InviteRepo) List(ctx context.Context, q InviteListQuery) ([]model.Invite, int64, error) {
	page, size := q.Page, q.Size
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 20
	}
	tx := r.dbx(ctx).Model(&model.Invite{})
	if q.Expired {
		tx = tx.Where("status = ? AND expires_at <= ?", model.InviteStatusPending, time.Now())
	} else if q.Status != nil {
		tx = tx.Where("status = ?", *q.Status)
	}
	if q.Status != nil && *q.Status == model.InviteStatusPending && !q.Expired {
		tx = tx.Where("expires_at > ?", time.Now())
	}
	if q.From != nil {
		tx = tx.Where("created_at >= ?", *q.From)
	}
	if q.To != nil {
		tx = tx.Where("created_at <= ?", *q.To)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.Invite
	if err := tx.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}
