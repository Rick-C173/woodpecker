package service

import (
	"context"
	"errors"
	"time"

	"woodpecker/internal/crypto"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// UserAdminService 管理员用户管理，含 USER_002/003 保护。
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

// List 用户列表。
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

// Create 创建用户：初始密码随机生成或指定，首次登录强制修改。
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
		// 只对「当前可用」的管理员做最后一名保护；检查与写入在 SaveWithAdminGuard 单事务内原子完成（P3-1），
		// 两个管理员并发互禁/互降时后提交者必被 USER_003 拦截。
		var guardRole int16
		if target.IsAdmin && target.Status == model.UserStatusActive {
			guardRole = target.EffectiveAdminRole()
		}
		cols := map[string]any{
			"status":        model.UserStatusDisabled,
			"token_version": target.TokenVersion + 1, // 立即失效其全部 token
			"updated_at":    s.now(),
		}
		ok, err := s.users.SaveWithAdminGuard(ctx, targetID, cols, guardRole)
		if err != nil {
			return err
		}
		if !ok {
			if guardRole > 0 {
				return NewServiceError(CodeUserLastAdmin, "最后一个管理员不可被禁用")
			}
			return NewServiceError(CodeNotFound, "用户不存在")
		}
		s.audit.Record(ctx, &actorID, "user.disable", "user", &targetID,
			map[string]any{"username": target.Username}, ip)
		return nil
	}
	cols := map[string]any{
		"status": model.UserStatusActive, "failed_attempts": 0, "locked_until": nil, "updated_at": s.now(),
	}
	if _, err := s.users.SaveWithAdminGuard(ctx, targetID, cols, 0); err != nil {
		return err
	}
	s.audit.Record(ctx, &actorID, "user.enable", "user", &targetID,
		map[string]any{"username": target.Username}, ip)
	return nil
}

// SetAdmin 设/撤管理员：最后一个管理员不可被降级。
// 判断依据为「可用管理员」（is_admin=true 且 status=1）：已禁用管理员不构成可用管理员，
// 撤销唯一可用管理员必须返回 USER_003，否则系统会变成 0 个可用管理员。
func (s *UserAdminService) SetAdmin(ctx context.Context, actorID, targetID int64, makeAdmin bool, ip string) error {
	target, err := s.users.GetByID(ctx, targetID)
	if err != nil {
		return NewServiceError(CodeNotFound, "用户不存在")
	}
	if err := s.ensureCanManage(ctx, actorID, targetID); err != nil {
		return err
	}
	var guardRole int16
	if !makeAdmin && target.IsAdmin && target.Status == model.UserStatusActive {
		guardRole = target.EffectiveAdminRole()
	}
	role := model.UserRoleUser
	if makeAdmin {
		role = model.UserRoleTenantAdmin
	}
	// 权限变化即失效旧 token：middleware 的 adm 取自 JWT claim，设/撤两个方向都 bump。
	cols := map[string]any{
		"admin_role":    role,
		"is_admin":      makeAdmin,
		"token_version": target.TokenVersion + 1,
		"updated_at":    s.now(),
	}
	ok, err := s.users.SaveWithAdminGuard(ctx, targetID, cols, guardRole)
	if err != nil {
		return err
	}
	if !ok {
		if guardRole > 0 {
			return NewServiceError(CodeUserLastAdmin, "最后一个管理员不可被降级")
		}
		return NewServiceError(CodeNotFound, "用户不存在")
	}
	s.audit.Record(ctx, &actorID, "user.set_admin", "user", &targetID,
		map[string]any{"username": target.Username, "role": role}, ip)
	return nil
}

// ResetPassword 重置密码：生成新初始密码，下次登录强制修改，并踢出全部会话。
// P2-5：OIDC 账号不持有本地密码登录资格，拒绝为其重置本地密码以绕过 IdP 认证。
func (s *UserAdminService) ResetPassword(ctx context.Context, actorID, targetID int64, ip string) (string, error) {
	target, err := s.users.GetByID(ctx, targetID)
	if err != nil {
		return "", NewServiceError(CodeNotFound, "用户不存在")
	}
	if target.AuthSource == model.AuthSourceOIDC {
		return "", NewServiceError(CodeValidation, "企业单点登录（OIDC）账号不支持重置本地密码，请通过 SSO 登录或联系 IdP 管理员")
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
	// 只写密码相关列并做 token_version CAS：绝不整行 Save 覆盖并发的禁用/撤权/资料修改。
	applied, err := s.users.UpdatePasswordCAS(ctx, target.ID, target.TokenVersion, hash, true)
	if err != nil {
		return "", err
	}
	if !applied {
		// 非 401：管理员操作失败不应把管理员的会话踢下线；前端提示刷新后重试。
		return "", NewServiceError(CodeValidation, "账号状态已并发变更，请刷新后重试重置")
	}
	s.audit.Record(ctx, &actorID, "user.reset_password", "user", &targetID,
		map[string]any{"username": target.Username}, ip)
	return newPw, nil
}
