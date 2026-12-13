package service

import (
	"context"
	"errors"
	"time"

	"woodpecker/internal/crypto"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// UserAdminService 管理员用户管理（PRD FR-13），含 USER_002/003 保护。
type UserAdminService struct {
	users  UserRepo
	audit  *AuditService
	policy PasswordPolicy
	now    func() time.Time
}

func NewUserAdminService(users UserRepo, audit *AuditService) *UserAdminService {
	return &UserAdminService{users: users, audit: audit, policy: DefaultPasswordPolicy(), now: time.Now}
}

// SetClock 注入时钟（测试用）。
func (s *UserAdminService) SetClock(now func() time.Time) { s.now = now }

// SetPolicy 注入密码策略（默认 DefaultPasswordPolicy）。
func (s *UserAdminService) SetPolicy(p PasswordPolicy) { s.policy = p }

type AdminUserItem struct {
	ID                 int64   `json:"id"`                   // 用户 ID
	Username           string  `json:"username"`             // 登录名（唯一，不可修改）
	DisplayName        string  `json:"display_name"`         // 昵称（空=未设置）
	Email              *string `json:"email"`                // 邮箱（登录身份之一，可空）
	Phone              *string `json:"phone"`                // 手机号（登录身份之一，可空）
	IsAdmin            bool    `json:"is_admin"`             // 兼容：role != 0
	AdminRole          int16   `json:"role"`                 // 0=普通用户 1=后台管理员 2=平台管理员
	Status             int16   `json:"status"`               // 1=启用 2=禁用
	MustChangePassword bool    `json:"must_change_password"` // 首登强制改密标记
	KBCount            int64   `json:"kb_count"`             // 所属知识库数量
	CreatedAt          string  `json:"created_at"`           // 创建时间 RFC3339 UTC
}

func (s *UserAdminService) toItem(ctx context.Context, u *model.User) (*AdminUserItem, error) {
	var kbCount int64
	if counter, ok := s.users.(interface {
		CountKBMemberships(ctx context.Context, userID int64) (int64, error)
	}); ok {
		var err error
		kbCount, err = counter.CountKBMemberships(ctx, u.ID)
		if err != nil {
			return nil, err
		}
	}
	return &AdminUserItem{
		ID:                 u.ID,
		Username:           u.Username,
		DisplayName:        u.DisplayName,
		Email:              u.Email,
		Phone:              u.Phone,
		IsAdmin:            u.IsManagementAdmin(),
		AdminRole:          u.EffectiveAdminRole(),
		Status:             u.Status,
		MustChangePassword: u.MustChangePassword,
		KBCount:            kbCount,
		CreatedAt:          u.CreatedAt.UTC().Format(time.RFC3339),
	}, nil
}

// List 用户列表（FR-13）。
func (s *UserAdminService) List(ctx context.Context, q repo.UserListQuery) ([]AdminUserItem, int64, error) {
	users, total, err := s.users.List(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	items := make([]AdminUserItem, 0, len(users))
	for i := range users {
		item, err := s.toItem(ctx, &users[i])
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *item)
	}
	return items, total, nil
}

// Create 创建用户（FR-13）：初始密码随机生成或指定，首次登录强制修改。
// 返回一次性展示的初始密码。
func (s *UserAdminService) Create(ctx context.Context, actorID int64, username, password string, isAdmin bool, ip string) (string, *model.User, error) {
	if password == "" {
		gen, err := crypto.RandomPassword(s.policy.InitialLen)
		if err != nil {
			return "", nil, err
		}
		password = gen
	}
	if err := validateCredentials(username, password, s.policy.MinLen); err != nil {
		return "", nil, err
	}
	if _, err := s.users.GetByUsername(ctx, username); err == nil {
		return "", nil, NewServiceError(CodeUserExists, "用户名已存在")
	} else if !errors.Is(err, repo.ErrNotFound) {
		return "", nil, err
	}
	hash, err := crypto.HashPassword(password)
	if err != nil {
		return "", nil, err
	}
	u := &model.User{
		Username:           username,
		PasswordHash:       hash,
		IsAdmin:            isAdmin,
		AdminRole:          model.UserRoleUser,
		Status:             model.UserStatusActive,
		MustChangePassword: true,
	}
	if isAdmin {
		// 平台管理员创建的“管理员”只能是平台管理员；sysadmin 仅由启动引导/CLI 产生。
		u.AdminRole = model.UserRoleTenantAdmin
	}
	if err := s.users.Create(ctx, u); err != nil {
		return "", nil, userUniqueError(err)
	}
	s.audit.Record(ctx, &actorID, "user.create", "user", &u.ID,
		map[string]any{"username": username, "role": u.AdminRole}, ip)
	return password, u, nil
}

// ensureCanManage 平台管理员不可操作后台管理员（防跨角色降级/禁用/重置密码）。
func (s *UserAdminService) ensureCanManage(ctx context.Context, actorID, targetID int64) error {
	if actorID == targetID {
		return nil
	}
	actor, err := s.users.GetByID(ctx, actorID)
	if err != nil {
		return err
	}
	target, err := s.users.GetByID(ctx, targetID)
	if err != nil {
		return err
	}
	if actor.EffectiveAdminRole() == model.UserRoleTenantAdmin &&
		model.IsBackofficeRole(target.EffectiveAdminRole()) {
		return NewServiceError(CodeForbidden, "平台管理员不能操作后台管理员/运维员工")
	}
	return nil
}

// SetStatus 禁用/启用（FR-13）：禁用立即踢出（token_version+1），数据保留。
func (s *UserAdminService) SetStatus(ctx context.Context, actorID, targetID int64, disable bool, ip string) error {
	target, err := s.users.GetByID(ctx, targetID)
	if err != nil {
		return NewServiceError(CodeNotFound, "用户不存在")
	}
	if err := s.ensureCanManage(ctx, actorID, targetID); err != nil {
		return err
	}
	if disable {
		if targetID == actorID {
			return NewServiceError(CodeUserSelfDisable, "不能禁用自己")
		}
		// 只对「当前可用」的管理员做最后一名保护；重复禁用已禁用用户是幂等操作。
		if target.IsAdmin && target.Status == model.UserStatusActive {
			role := target.EffectiveAdminRole()
			admins, err := s.users.CountActiveByRole(ctx, role)
			if err != nil {
				return err
			}
			if admins <= 1 {
				return NewServiceError(CodeUserLastAdmin, "最后一个管理员不可被禁用")
			}
		}
		target.Status = model.UserStatusDisabled
		target.TokenVersion++ // 立即失效其全部 token
		target.UpdatedAt = s.now()
		if err := s.users.Save(ctx, target); err != nil {
			return err
		}
		s.audit.Record(ctx, &actorID, "user.disable", "user", &targetID,
			map[string]any{"username": target.Username}, ip)
		return nil
	}
	target.Status = model.UserStatusActive
	target.FailedAttempts = 0
	target.LockedUntil = nil
	target.UpdatedAt = s.now()
	if err := s.users.Save(ctx, target); err != nil {
		return err
	}
	s.audit.Record(ctx, &actorID, "user.enable", "user", &targetID,
		map[string]any{"username": target.Username}, ip)
	return nil
}

// SetAdmin 设/撤管理员（FR-13）：最后一个管理员不可被降级。
// 判断依据为「可用管理员」（is_admin=true 且 status=1）：已禁用管理员不构成可用管理员，
// 撤销唯一可用管理员必须返回 USER_003，否则系统会变成 0 个可用管理员（P0-3）。
func (s *UserAdminService) SetAdmin(ctx context.Context, actorID, targetID int64, makeAdmin bool, ip string) error {
	target, err := s.users.GetByID(ctx, targetID)
	if err != nil {
		return NewServiceError(CodeNotFound, "用户不存在")
	}
	if err := s.ensureCanManage(ctx, actorID, targetID); err != nil {
		return err
	}
	if !makeAdmin && target.IsAdmin {
		role := target.EffectiveAdminRole()
		admins, err := s.users.CountActiveByRole(ctx, role)
		if err != nil {
			return err
		}
		if admins <= 1 {
			return NewServiceError(CodeUserLastAdmin, "最后一个管理员不可被降级")
		}
	}
	if makeAdmin {
		target.AdminRole = model.UserRoleTenantAdmin
	} else {
		target.AdminRole = model.UserRoleUser
	}
	target.IsAdmin = makeAdmin
	// 权限变化即失效旧 token（审计 P1-2）：middleware 的 adm 取自 JWT claim，
	// 不 bump 版本号会让「已撤权管理员」在 JWT 有效期内继续越权（PRD R6 要求立即生效）。
	// 设/撤两个方向都 bump：与 SetStatus/ResetPassword 保持一致的失效模型。
	target.TokenVersion++
	target.UpdatedAt = s.now()
	if err := s.users.Save(ctx, target); err != nil {
		return err
	}
	s.audit.Record(ctx, &actorID, "user.set_admin", "user", &targetID,
		map[string]any{"username": target.Username, "role": target.AdminRole}, ip)
	return nil
}

// ResetPassword 重置密码（FR-13）：生成新初始密码，下次登录强制修改，并踢出全部会话。
func (s *UserAdminService) ResetPassword(ctx context.Context, actorID, targetID int64, ip string) (string, error) {
	target, err := s.users.GetByID(ctx, targetID)
	if err != nil {
		return "", NewServiceError(CodeNotFound, "用户不存在")
	}
	if err := s.ensureCanManage(ctx, actorID, targetID); err != nil {
		return "", err
	}
	newPw, err := crypto.RandomPassword(s.policy.InitialLen)
	if err != nil {
		return "", err
	}
	hash, err := crypto.HashPassword(newPw)
	if err != nil {
		return "", err
	}
	target.PasswordHash = hash
	target.MustChangePassword = true
	target.TokenVersion++
	target.FailedAttempts = 0
	target.LockedUntil = nil
	target.UpdatedAt = s.now()
	if err := s.users.Save(ctx, target); err != nil {
		return "", err
	}
	s.audit.Record(ctx, &actorID, "user.reset_password", "user", &targetID,
		map[string]any{"username": target.Username}, ip)
	return newPw, nil
}
