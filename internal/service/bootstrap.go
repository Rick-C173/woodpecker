package service

// 首次启动引导（双管理员）：
//   - env 模式：启动时按环境变量创建缺失的管理员（两个账号/缺失角色），事务落库；
//   - web 模式：无任何管理员时，凭一次性 token 在 /setup 同时创建后台管理员与平台管理员；
//   - disabled：关闭（测试/特殊部署），由 CLI 管理。
//
// 不设超级管理员；两种模式都只创建 sysadmin + tenant_admin 两个互斥角色。

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"woodpecker/internal/crypto"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// BootstrapAccount 启动引导账号输入。
type BootstrapAccount struct {
	Username string
	Email    string
	Password string
}

// complete 引导账号至少需要登录名与密码；邮箱可选。
func (a BootstrapAccount) complete() bool {
	return strings.TrimSpace(a.Username) != "" && a.Password != ""
}

// configured 用于区分“完全未配置”和“只填了一部分”。
func (a BootstrapAccount) configured() bool {
	return strings.TrimSpace(a.Username) != "" || strings.TrimSpace(a.Email) != "" || a.Password != ""
}

// missingBootstrapAccounts 列出仍缺失且配置不完整的管理员角色。
func missingBootstrapAccounts(cfg BootstrapConfig, sysCount, tenantCount int64) []string {
	var missing []string
	if sysCount == 0 && !cfg.SysAdmin.complete() {
		missing = append(missing, "BOOTSTRAP_SYSADMIN_USERNAME/PASSWORD")
	}
	if tenantCount == 0 && !cfg.TenantAdmin.complete() {
		missing = append(missing, "BOOTSTRAP_TENANT_ADMIN_USERNAME/PASSWORD")
	}
	return missing
}

// BootstrapConfig 引导配置（由 config.Config 映射，避免 service 依赖 config 包）。
type BootstrapConfig struct {
	Mode                string // env | web | disabled
	Token               string
	SysAdmin            BootstrapAccount
	TenantAdmin         BootstrapAccount
	ForcePasswordChange bool
}

// BootstrapRepo 引导所需用户存储（*repo.UserRepo 满足）。
type BootstrapRepo interface {
	Count(ctx context.Context) (int64, error)
	CountActiveByRole(ctx context.Context, role int16) (int64, error)
	GetByUsername(ctx context.Context, username string) (*model.User, error)
	CountByEmail(ctx context.Context, email string) (int64, error)
	CreateUsers(ctx context.Context, users []*model.User) error
	// CreateUsersIfEmpty 原子校验零用户后创建整批账号；非空返回 (false, nil)。
	CreateUsersIfEmpty(ctx context.Context, users []*model.User) (bool, error)
}

// BootstrapStatus 引导状态（公开接口，不泄露 token/账号）。
type BootstrapStatus struct {
	Mode              string `json:"mode"`
	NeedsSetup        bool   `json:"needs_setup"`
	SysAdminCount     int64  `json:"sysadmin_count"`
	TenantAdminCount  int64  `json:"tenant_admin_count"`
	WebSetupAvailable bool   `json:"web_setup_available"`
}

// BootstrapService 首次启动引导。
type BootstrapService struct {
	users  BootstrapRepo
	audit  *AuditService
	policy PasswordPolicy
	cfg    BootstrapConfig
}

func NewBootstrapService(users BootstrapRepo, audit *AuditService, cfg BootstrapConfig) *BootstrapService {
	return &BootstrapService{users: users, audit: audit, policy: DefaultPasswordPolicy(), cfg: cfg}
}

// mode 引导模式统一去空白并转小写，与 config.Validate 的容忍口径保持一致。
func (s *BootstrapService) mode() string {
	return strings.ToLower(strings.TrimSpace(s.cfg.Mode))
}

// SetPolicy 注入密码策略（与登录/管理端保持一致）。
func (s *BootstrapService) SetPolicy(p PasswordPolicy) { s.policy = p }

// Status 当前引导状态；needs_setup 在 web 模式下表示可进入首次引导。
func (s *BootstrapService) Status(ctx context.Context) (*BootstrapStatus, error) {
	sys, err := s.users.CountActiveByRole(ctx, model.UserRoleSysAdmin)
	if err != nil {
		return nil, err
	}
	tenant, err := s.users.CountActiveByRole(ctx, model.UserRoleTenantAdmin)
	if err != nil {
		return nil, err
	}
	total, err := s.users.Count(ctx)
	if err != nil {
		return nil, err
	}
	web := s.mode() == "web" && total == 0
	return &BootstrapStatus{
		Mode:              s.cfg.Mode,
		NeedsSetup:        web || sys == 0 || tenant == 0,
		SysAdminCount:     sys,
		TenantAdminCount:  tenant,
		WebSetupAvailable: web,
	}, nil
}

// EnsureFromEnv env 模式启动钩子：只创建缺失的角色；已有角色不覆盖。
func (s *BootstrapService) EnsureFromEnv(ctx context.Context) error {
	if s.mode() != "env" {
		return nil
	}
	sys, err := s.users.CountActiveByRole(ctx, model.UserRoleSysAdmin)
	if err != nil {
		return err
	}
	tenant, err := s.users.CountActiveByRole(ctx, model.UserRoleTenantAdmin)
	if err != nil {
		return err
	}
	if sys > 0 && tenant > 0 {
		return nil
	}
	// 已填写但不完整通常是部署笔误，应明确报错；完全未配置的升级库则在下面告警跳过。
	if sys == 0 && s.cfg.SysAdmin.configured() && !s.cfg.SysAdmin.complete() {
		return errors.New("BOOTSTRAP_SYSADMIN_* 配置不完整：登录名与密码必须同时提供；如不创建后台管理员，请清空该组配置或改用 BOOTSTRAP_MODE=disabled")
	}
	if tenant == 0 && s.cfg.TenantAdmin.configured() && !s.cfg.TenantAdmin.complete() {
		return errors.New("BOOTSTRAP_TENANT_ADMIN_* 配置不完整：登录名与密码必须同时提供；如不创建平台管理员，请清空该组配置或改用 BOOTSTRAP_MODE=disabled")
	}
	// 区分全新空库与已有用户的升级库：
	//   - 空库缺任一账号配置：快速失败，提示完整的初始化方式，避免用空密码/半套管理员启动；
	//   - 已有用户但只缺某类管理员：未配置对应账号时告警跳过，不能因此让整个升级无法启动。
	total, err := s.users.Count(ctx)
	if err != nil {
		return err
	}
	if total == 0 {
		if missing := missingBootstrapAccounts(s.cfg, sys, tenant); len(missing) > 0 {
			return fmt.Errorf("首次启动引导配置不完整：%s；请配置完整的 BOOTSTRAP_SYSADMIN_* 与 BOOTSTRAP_TENANT_ADMIN_*，或改用 BOOTSTRAP_MODE=web/disabled（参考 .env.example）", strings.Join(missing, "、"))
		}
	}
	var accounts []struct {
		acc  BootstrapAccount
		role int16
	}
	if sys == 0 {
		if !s.cfg.SysAdmin.complete() {
			slog.Warn("缺少后台管理员，且未配置 BOOTSTRAP_SYSADMIN_*；本次跳过创建，可稍后用 adminctl 或补齐配置处理")
		} else {
			accounts = append(accounts, struct {
				acc  BootstrapAccount
				role int16
			}{s.cfg.SysAdmin, model.UserRoleSysAdmin})
		}
	}
	if tenant == 0 {
		if !s.cfg.TenantAdmin.complete() {
			slog.Warn("缺少平台管理员，且未配置 BOOTSTRAP_TENANT_ADMIN_*；本次跳过创建，可稍后用 adminctl 或补齐配置处理")
		} else {
			accounts = append(accounts, struct {
				acc  BootstrapAccount
				role int16
			}{s.cfg.TenantAdmin, model.UserRoleTenantAdmin})
		}
	}
	if len(accounts) == 0 {
		return nil
	}
	users := make([]*model.User, 0, len(accounts))
	for _, item := range accounts {
		u, err := s.buildUser(ctx, item.acc, item.role)
		if err != nil {
			return err
		}
		users = append(users, u)
	}
	if err := s.users.CreateUsers(ctx, users); err != nil {
		return userUniqueError(err)
	}
	s.record(ctx, users, "")
	return nil
}

// BootstrapWeb web 模式：一次性 token + 零用户空库，原子创建两个管理员账号。
func (s *BootstrapService) BootstrapWeb(ctx context.Context, token string, sys, tenant BootstrapAccount, ip string) error {
	if s.mode() != "web" {
		return NewServiceError(CodeForbidden, "当前部署未启用 Web 首次引导")
	}
	if s.cfg.Token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(s.cfg.Token)) != 1 {
		return NewServiceError(CodeForbidden, "引导口令无效")
	}
	total, err := s.users.Count(ctx)
	if err != nil {
		return err
	}
	if total > 0 {
		return NewServiceError(CodeForbidden, "系统已初始化，引导入口已关闭")
	}
	sysUser, err := s.buildUser(ctx, sys, model.UserRoleSysAdmin)
	if err != nil {
		return err
	}
	tenantUser, err := s.buildUser(ctx, tenant, model.UserRoleTenantAdmin)
	if err != nil {
		return err
	}
	if sysUser.Username == tenantUser.Username {
		return NewServiceError(CodeValidation, "后台管理员与平台管理员不能使用同一登录名")
	}
	if sysUser.Email != nil && tenantUser.Email != nil && *sysUser.Email == *tenantUser.Email {
		return NewServiceError(CodeValidation, "后台管理员与平台管理员不能使用同一邮箱")
	}
	// 空库判断必须和插入在同一事务内原子完成：上面事务外的 Count 只是快速失败路径，
	// 并发下两个携带合法 token 的请求可能同时读到 0，由 CreateUsersIfEmpty 兜底串行化。
	created, err := s.users.CreateUsersIfEmpty(ctx, []*model.User{sysUser, tenantUser})
	if err != nil {
		return userUniqueError(err)
	}
	if !created {
		return NewServiceError(CodeForbidden, "系统已初始化，引导入口已关闭")
	}
	s.record(ctx, []*model.User{sysUser, tenantUser}, ip)
	return nil
}

// bootstrapPlaceholder 生产模板（deploy/.env.production.example）里占位值的标记，
// 与 config.placeholderMarker 保持一致（service 不依赖 config 包）。
const bootstrapPlaceholder = "CHANGE_ME"

// buildUser 校验输入并构造待落库用户（不含 ID）。
func (s *BootstrapService) buildUser(ctx context.Context, acc BootstrapAccount, role int16) (*model.User, error) {
	username := strings.TrimSpace(acc.Username)
	password := acc.Password
	if username == "" || password == "" {
		return nil, NewServiceError(CodeValidation, "管理员账号与密码不能为空")
	}
	// 模板占位密码不能用来创建管理员：它的长度足以通过密码策略。
	// env / web / adminctl 三条创建路径都经过这里。
	if strings.Contains(strings.ToUpper(password), bootstrapPlaceholder) {
		return nil, NewServiceError(CodeValidation, "密码仍是模板占位值（含 "+bootstrapPlaceholder+"）：请设置真实密码")
	}
	if err := validateCredentials(username, password, s.policy.MinLen); err != nil {
		return nil, err
	}
	if _, err := s.users.GetByUsername(ctx, username); err == nil {
		return nil, NewServiceError(CodeUserExists, "用户名已存在")
	} else if !errors.Is(err, repo.ErrNotFound) {
		return nil, err
	}
	hash, err := crypto.HashPassword(password)
	if err != nil {
		return nil, err
	}
	u := &model.User{
		Username:           username,
		PasswordHash:       hash,
		AdminRole:          role,
		IsAdmin:            true,
		Status:             model.UserStatusActive,
		MustChangePassword: s.cfg.ForcePasswordChange,
	}
	if email := strings.ToLower(strings.TrimSpace(acc.Email)); email != "" {
		if !emailPattern.MatchString(email) {
			return nil, NewServiceError(CodeValidation, "邮箱格式不正确")
		}
		n, err := s.users.CountByEmail(ctx, email)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			return nil, NewServiceError(CodeUserEmailExists, "该邮箱已被其他账号使用")
		}
		u.Email = &email
	}
	return u, nil
}

func (s *BootstrapService) record(ctx context.Context, users []*model.User, ip string) {
	for _, u := range users {
		role := "sysadmin"
		if u.AdminRole == model.UserRoleTenantAdmin {
			role = "tenant_admin"
		}
		s.audit.Record(ctx, nil, "bootstrap.create_admin", "user", &u.ID,
			map[string]any{"username": u.Username, "role": role}, ip)
	}
}
