// Package repo GORM / 手写 SQL 实现，接口定义见 internal/service（防倒置）。
package repo

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"woodpecker/internal/model"
)

// ErrNotFound 查询无结果；service 层据此映射业务错误码。
var ErrNotFound = errors.New("记录不存在")

// errInviteClaimLost 邀请条件抢占失败哨兵：仅用于触发事务回滚，对调用方转换为 (false, nil)。
var errInviteClaimLost = errors.New("邀请状态已被并发变更")

// 登录身份唯一索引名（唯一冲突判定用，与 schema 一致）。
const (
	UniqueUsername = "users_username_key"
	UniqueEmail    = "uq_users_email"
	UniquePhone    = "uq_users_phone"
)

// UniqueConflictError 唯一约束冲突：Constraint 为触发的索引名（UniqueUsername / UniqueEmail / UniquePhone）。
type UniqueConflictError struct{ Constraint string }

func (e *UniqueConflictError) Error() string { return "唯一约束冲突: " + e.Constraint }

// asUniqueConflict 把 PG 唯一键冲突（SQLSTATE 23505）转成带索引名的哨兵错误，其余原样返回。
// 并发下「先查后写」仍会撞索引，service 层据 Constraint 映射业务码。
func asUniqueConflict(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.SQLState() == "23505" {
		return &UniqueConflictError{Constraint: pgErr.ConstraintName}
	}
	if c := sqliteUniqueConstraint(err); c != "" {
		return &UniqueConflictError{Constraint: c}
	}
	return err
}

// sqliteUniqueConstraint 把 SQLite 唯一冲突文本映射回 PG 索引名。
// SQLite 不暴露约束名，报错形如 UNIQUE constraint failed: users.email。
func sqliteUniqueConstraint(err error) string {
	msg := err.Error()
	if !strings.Contains(msg, "UNIQUE constraint failed") {
		return ""
	}
	switch {
	case strings.Contains(msg, "users.username"):
		return UniqueUsername
	case strings.Contains(msg, "users.email"):
		return UniqueEmail
	case strings.Contains(msg, "users.phone"):
		return UniquePhone
	default:
		return ""
	}
}

func isNoRows(err error) bool { return errors.Is(err, gorm.ErrRecordNotFound) }

type UserRepo struct{ db *gorm.DB }

func NewUserRepo(db *gorm.DB) *UserRepo { return &UserRepo{db: db} }

func (r *UserRepo) dbx(ctx context.Context) *gorm.DB { return r.db.WithContext(ctx) }

func (r *UserRepo) Count(ctx context.Context) (int64, error) {
	var n int64
	err := r.dbx(ctx).Model(&model.User{}).Count(&n).Error
	return n, err
}

// CountAdmins 「可用管理员」计数（管理类管理员）：只数 admin_role∈{1,2}（或旧 is_admin）且 status=1；
// 运维员工只读（admin_role=3）不计入，避免阻止最后一名管理员的保护逻辑被绕过。
func (r *UserRepo) CountAdmins(ctx context.Context) (int64, error) {
	var n int64
	err := r.dbx(ctx).Model(&model.User{}).
		Where("(admin_role IN (?, ?) OR (admin_role = 0 AND is_admin = ?)) AND status = ?",
			model.UserRoleSysAdmin, model.UserRoleTenantAdmin, true, model.UserStatusActive).
		Count(&n).Error
	return n, err
}

// CountActiveByRole 指定管理员角色的可用人数（status=1）；用于「最后一个平台管理员」保护。
func (r *UserRepo) CountActiveByRole(ctx context.Context, role int16) (int64, error) {
	var n int64
	q := r.dbx(ctx).Model(&model.User{}).Where("status = ?", model.UserStatusActive)
	if role == model.UserRoleSysAdmin {
		// 兼容未迁移的旧管理员行（is_admin=true 且 admin_role=0）
		q = q.Where("admin_role = ? OR (admin_role = 0 AND is_admin = ?)", role, true)
	} else {
		q = q.Where("admin_role = ?", role)
	}
	err := q.Count(&n).Error
	return n, err
}

func (r *UserRepo) GetByUsername(ctx context.Context, username string) (*model.User, error) {
	var u model.User
	if err := r.dbx(ctx).Where("username = ?", username).First(&u).Error; err != nil {
		if isNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

// GetByEmail 按邮箱取用户（登录支持邮箱）；不存在返回 ErrNotFound。
func (r *UserRepo) GetByEmail(ctx context.Context, email string) (*model.User, error) {
	var u model.User
	if err := r.dbx(ctx).Where("email = ?", email).First(&u).Error; err != nil {
		if isNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

// GetByPhone 按手机号取用户（登录身份之一）；不存在返回 ErrNotFound。
func (r *UserRepo) GetByPhone(ctx context.Context, phone string) (*model.User, error) {
	var u model.User
	if err := r.dbx(ctx).Where("phone = ?", phone).First(&u).Error; err != nil {
		if isNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

// CountByEmail 邮箱是否已被占用（FR-16 邀请查重）。
func (r *UserRepo) CountByEmail(ctx context.Context, email string) (int64, error) {
	var n int64
	err := r.dbx(ctx).Model(&model.User{}).Where("email = ?", email).
		Count(&n).Error
	return n, err
}

// CountByUsername 用户名是否已被占用（P1 邀请预校验）。
func (r *UserRepo) CountByUsername(ctx context.Context, username string) (int64, error) {
	var n int64
	err := r.dbx(ctx).Model(&model.User{}).Where("username = ?", username).Count(&n).Error
	return n, err
}

// UserExists 用户存在性（FR-18 组员添加前置校验）。
func (r *UserRepo) UserExists(ctx context.Context, userID int64) (bool, error) {
	var n int64
	if err := r.dbx(ctx).Model(&model.User{}).Where("id = ?", userID).Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *UserRepo) GetByID(ctx context.Context, id int64) (*model.User, error) {
	var u model.User
	if err := r.dbx(ctx).First(&u, id).Error; err != nil {
		if isNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

type UserListQuery struct {
	Keyword string
	Status  int16 // 0=不过滤
	Page    int
	PerPage int
}

func (r *UserRepo) List(ctx context.Context, q UserListQuery) ([]model.User, int64, error) {
	tx := r.dbx(ctx).Model(&model.User{})
	if q.Keyword != "" {
		// 管理端搜索：登录名 / 昵称 / 邮箱 / 手机号任一匹配
		kw := "%" + q.Keyword + "%"
		if isSQLiteDB(r.db) {
			tx = tx.Where(
				`(LOWER(username) LIKE LOWER(?) OR LOWER(display_name) LIKE LOWER(?) OR LOWER(email) LIKE LOWER(?) OR LOWER(phone) LIKE LOWER(?))`,
				kw, kw, kw, kw,
			)
		} else {
			tx = tx.Where(
				`(username ILIKE ? OR display_name ILIKE ? OR email ILIKE ? OR phone ILIKE ?)`,
				kw, kw, kw, kw,
			)
		}
	}
	if q.Status != 0 {
		tx = tx.Where("status = ?", q.Status)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var users []model.User
	err := tx.Order("id ASC").
		Limit(q.PerPage).Offset((q.Page - 1) * q.PerPage).
		Find(&users).Error
	return users, total, err
}

func (r *UserRepo) Create(ctx context.Context, u *model.User) error {
	return asUniqueConflict(r.dbx(ctx).Create(u).Error)
}

// CreateUsers 事务内批量创建用户（启动引导的两个管理员原子落库）。
func (r *UserRepo) CreateUsers(ctx context.Context, users []*model.User) error {
	return asUniqueConflict(r.dbx(ctx).Transaction(func(tx *gorm.DB) error {
		for _, u := range users {
			if err := tx.Create(u).Error; err != nil {
				return err
			}
		}
		return nil
	}))
}

// bootstrapUsersLockKey Web 首次引导串行化用的 PG 事务级 advisory lock key（"wpsetup1"）。
const bootstrapUsersLockKey int64 = 0x7770736574757031

// CreateUsersIfEmpty 在单事务内原子完成「零用户校验 + 批量创建」：仅当 users 表当前为空时插入
// 并返回 (true, nil)；表已非空时不插入并返回 (false, nil)。
// PostgreSQL 用事务级 advisory lock 串行化并发引导请求——表为空时行锁/SELECT FOR UPDATE 锁不到
// 任何行，仅靠「先 SELECT COUNT 再 INSERT」在 READ COMMITTED 下挡不住两个并发事务同时读到 0。
func (r *UserRepo) CreateUsersIfEmpty(ctx context.Context, users []*model.User) (bool, error) {
	created := false
	err := asUniqueConflict(r.dbx(ctx).Transaction(func(tx *gorm.DB) error {
		if !isSQLiteDB(tx) {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", bootstrapUsersLockKey).Error; err != nil {
				return err
			}
		}
		var n int64
		if err := tx.Model(&model.User{}).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
		for _, u := range users {
			if err := tx.Create(u).Error; err != nil {
				return err
			}
		}
		created = true
		return nil
	}))
	if err != nil {
		return false, err
	}
	return created, nil
}

func (r *UserRepo) Save(ctx context.Context, u *model.User) error {
	return asUniqueConflict(r.dbx(ctx).Save(u).Error)
}

// SaveWithAdminGuard 原子执行「最后一名活跃管理员」保护 + 局部列更新（P3-1）。
// guardRole > 0 时在事务内对该角色全部活跃管理员行加 FOR UPDATE 行锁，确认人数仍 >1 后
// 才应用 cols；并发互禁/互降的两个事务在行锁上串行化，后到者看到人数已为 1 而返回 applied=false。
func (r *UserRepo) SaveWithAdminGuard(ctx context.Context, userID int64, cols map[string]any, guardRole int16) (bool, error) {
	allowed := false
	err := r.dbx(ctx).Transaction(func(tx *gorm.DB) error {
		if guardRole > 0 {
			q := tx.Model(&model.User{}).Where("status = ?", model.UserStatusActive)
			if guardRole == model.UserRoleSysAdmin {
				q = q.Where("admin_role = ? OR (admin_role = 0 AND is_admin = ?)", guardRole, true)
			} else {
				q = q.Where("admin_role = ?", guardRole)
			}
			var ids []int64
			if err := q.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Find(&ids).Error; err != nil {
				return err
			}
			if len(ids) <= 1 {
				return nil // 不写库，事务提交 0 变更，allowed=false 返回
			}
		}
		if len(cols) > 0 {
			updateCols := cols
			if _, ok := cols["token_version"]; ok {
				// 版本递增必须在 SQL 内原子计算：忽略调用方预算的数值，避免并发事务同读 v 后都写 v+1。
				updateCols = make(map[string]any, len(cols))
				for k, v := range cols {
					updateCols[k] = v
				}
				updateCols["token_version"] = gorm.Expr("token_version + 1")
			}
			if err := tx.Model(&model.User{}).Where("id = ?", userID).Updates(updateCols).Error; err != nil {
				return err
			}
		}
		allowed = true
		return nil
	})
	return allowed, err
}

// CreateUserWithInvite 单事务完成「创建用户 + 邀请条件置 accepted」（P3-2）。
// 先插用户拿到 ID，再以 `WHERE id=? AND status='pending' AND expires_at > now` 条件更新邀请行
// （该行 UPDATE 同时持有行锁直到提交）；若并发撤销先提交，条件更新命中 0 行，整个事务回滚（用户不落库）。
func (r *UserRepo) CreateUserWithInvite(ctx context.Context, u *model.User, inviteID int64, now time.Time) (bool, error) {
	err := r.dbx(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(u).Error; err != nil {
			return err
		}
		res := tx.Model(&model.Invite{}).
			Where("id = ? AND status = ? AND expires_at > ?", inviteID, model.InviteStatusPending, now).
			Updates(map[string]any{
				"status":      model.InviteStatusAccepted,
				"accepted_at": now,
				"accepted_by": u.ID,
				"updated_at":  now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			// 邀请已被并发接受/撤销/过期：返回哨兵错误触发整体回滚（撤销刚插入的 u）。
			return errInviteClaimLost
		}
		return nil
	})
	if errors.Is(err, errInviteClaimLost) {
		return false, nil
	}
	if err != nil {
		return false, asUniqueConflict(err)
	}
	return true, nil
}

// UpdatePasswordCAS 原子条件密码写入：仅当 token_version = expectedVersion 时写入并令 token_version + 1。
// mustChange=true（管理员重置）同时清零失败计数与锁定；false（自助改密）清除首登强制改密标记。
func (r *UserRepo) UpdatePasswordCAS(ctx context.Context, userID int64, expectedVersion int, passwordHash string, mustChange bool) (bool, error) {
	cols := map[string]any{
		"password_hash":        passwordHash,
		"must_change_password": mustChange,
		"token_version":        gorm.Expr("token_version + 1"),
		"updated_at":           time.Now(),
	}
	if mustChange {
		cols["failed_attempts"] = 0
		cols["locked_until"] = nil
	}
	res := r.dbx(ctx).Model(&model.User{}).
		Where("id = ? AND token_version = ?", userID, expectedVersion).Updates(cols)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// ---- 个人资料：按列更新 ----
// 既有写法是「GetByID → 改字段 → Save 整行」，并发下会互相覆盖（登录每次都整行写回失败计数）。
// 资料类修改一律只更新目标列，且绝不触碰 username / token_version（登录名不可改、改资料不踢人）。

// UpdateFields 按主键更新指定列（cols: 列名 → 新值），同步 updated_at。
func (r *UserRepo) UpdateFields(ctx context.Context, userID int64, cols map[string]any) error {
	if len(cols) == 0 {
		return nil
	}
	cols["updated_at"] = time.Now()
	return asUniqueConflict(r.dbx(ctx).Model(&model.User{}).Where("id = ?", userID).Updates(cols).Error)
}

// UpdateLoginState 登录链路对失败计数 / 锁定时间的写回（只动这两列，不覆盖资料）。
func (r *UserRepo) UpdateLoginState(ctx context.Context, userID int64, failedAttempts int, lockedUntil *time.Time) error {
	return r.dbx(ctx).Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
		"failed_attempts": failedAttempts,
		"locked_until":    lockedUntil,
		"updated_at":      time.Now(),
	}).Error
}

// RecordLoginFailure 在行锁内原子累计一次登录失败并计算阈值锁定：
// 过期锁定窗口（locked_until <= now）先归零从 1 重新计（D12），达到 threshold 则写新锁定截止时间并返回。
func (r *UserRepo) RecordLoginFailure(ctx context.Context, userID int64, threshold int, lockDuration time.Duration, now time.Time) (*time.Time, error) {
	var lockedUntil *time.Time
	err := r.dbx(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&model.User{}).Where("id = ?", userID)
		if !isSQLiteDB(tx) {
			q = q.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		var u model.User
		if err := q.Select("id", "failed_attempts", "locked_until").Take(&u).Error; err != nil {
			if isNoRows(err) {
				return ErrNotFound
			}
			return err
		}
		failed := u.FailedAttempts + 1
		if u.LockedUntil != nil && !u.LockedUntil.After(now) {
			failed = 1
		}
		var locked *time.Time
		if threshold > 0 && failed >= threshold {
			l := now.Add(lockDuration)
			locked = &l
		}
		lockedUntil = locked
		return tx.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
			"failed_attempts": failed,
			"locked_until":    locked,
			"updated_at":      now,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return lockedUntil, nil
}

// SetPhone 设置手机号（传 nil 清除）；唯一冲突返回 *UniqueConflictError（Constraint=UniquePhone）。
func (r *UserRepo) SetPhone(ctx context.Context, userID int64, phone *string) error {
	return asUniqueConflict(r.dbx(ctx).Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
		"phone":      phone,
		"updated_at": time.Now(),
	}).Error)
}

// StartEmailChange 原子占用发送冷却并记录新验证码（D21）。
// 仅当没有未过期的冷却记录时更新；cooldownBefore 为 nil 表示不限制（测试/管理员强制场景不用）。
// 返回 false 表示 60 秒内已有发送请求，调用方重新读取剩余秒数。
func (r *UserRepo) StartEmailChange(
	ctx context.Context, userID int64, email, codeHash string, expiresAt, sentAt, cooldownBefore time.Time,
) (bool, error) {
	res := r.dbx(ctx).Model(&model.User{}).
		Where("id = ? AND (email_code_sent_at IS NULL OR email_code_sent_at < ?)", userID, cooldownBefore).
		Updates(map[string]any{
			"pending_email":         email,
			"email_code_hash":       codeHash,
			"email_code_expires_at": expiresAt,
			"email_code_attempts":   0,
			"email_code_sent_at":    sentAt,
			"updated_at":            time.Now(),
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// RestoreEmailChangeOnSendFailure 发信失败时按本次验证码哈希恢复发送前状态。
// 条件 hash 防止误清除并发的新请求；旧状态由调用方从发送前快照提供。
func (r *UserRepo) RestoreEmailChangeOnSendFailure(
	ctx context.Context, userID int64, codeHash string, previous *model.User,
) error {
	updates := map[string]any{
		"pending_email":         previous.PendingEmail,
		"email_code_hash":       previous.EmailCodeHash,
		"email_code_expires_at": previous.EmailCodeExpiresAt,
		"email_code_attempts":   previous.EmailCodeAttempts,
		"email_code_sent_at":    previous.EmailCodeSentAt,
		"updated_at":            time.Now(),
	}
	return r.dbx(ctx).Model(&model.User{}).
		Where("id = ? AND email_code_hash = ?", userID, codeHash).
		Updates(updates).Error
}

// BumpEmailCodeAttempts 验证码错误一次：尝试次数 +1，返回更新后的次数。
func (r *UserRepo) BumpEmailCodeAttempts(ctx context.Context, userID int64) (int, error) {
	res := r.dbx(ctx).Exec(
		`UPDATE users SET email_code_attempts = email_code_attempts + 1 WHERE id = ? AND email_code_hash IS NOT NULL`,
		userID,
	)
	if res.Error != nil {
		return 0, res.Error
	}
	if res.RowsAffected == 0 {
		return 0, ErrNotFound
	}
	var n int
	if err := r.dbx(ctx).Model(&model.User{}).Where("id = ?", userID).Select("email_code_attempts").Scan(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

// ConfirmEmailChange 确认邮箱改绑：条件更新（验证码哈希匹配且未过期）在一条语句内完成，
// 成功后清空验证码流程字段。返回 false 表示验证码已被替换或已过期。唯一冲突返回 *UniqueConflictError。
func (r *UserRepo) ConfirmEmailChange(ctx context.Context, userID int64, codeHash string, now time.Time) (bool, error) {
	res := r.dbx(ctx).Exec(
		`UPDATE users
		 SET email = pending_email,
		     pending_email = NULL, email_code_hash = NULL, email_code_expires_at = NULL,
		     email_code_attempts = 0, email_code_sent_at = NULL,
		     updated_at = ?
		 WHERE id = ? AND email_code_hash = ? AND email_code_expires_at > ?`,
		time.Now(), userID, codeHash, now,
	)
	if err := asUniqueConflict(res.Error); err != nil {
		return false, err
	}
	return res.RowsAffected == 1, nil
}

// ClearEmailChange 放弃改绑：清空待验证邮箱与验证码字段。
func (r *UserRepo) ClearEmailChange(ctx context.Context, userID int64) error {
	return r.dbx(ctx).Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
		"pending_email":         nil,
		"email_code_hash":       nil,
		"email_code_expires_at": nil,
		"email_code_attempts":   0,
		"email_code_sent_at":    nil,
		"updated_at":            time.Now(),
	}).Error
}

// CountKBMemberships 用户可访问的知识库数（用户列表展示）。
func (r *UserRepo) CountKBMemberships(ctx context.Context, userID int64) (int64, error) {
	var n int64
	err := r.dbx(ctx).Table("kb_members").Where("user_id = ?", userID).Count(&n).Error
	return n, err
}
