package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"woodpecker/internal/crypto"
	"woodpecker/internal/jwt"
	"woodpecker/internal/mail"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// 业务错误 httpx.ServiceError（唯一定义在 internal/httpx）：Code 与 md/API设计.md
// 一一对应，常量全局唯一定义于 httpx/errcode.go，service 与 handler 共用。

// PasswordPolicy 密码与锁定策略：默认值见 DefaultPasswordPolicy，
// 可通过 SetPolicy 由配置文件注入。
type PasswordPolicy struct {
	MinLen        int           // 密码最小长度
	LockThreshold int           // 连续失败 N 次锁定
	LockDuration  time.Duration // 锁定时长
	InitialLen    int           // 随机初始密码长度
}

func DefaultPasswordPolicy() PasswordPolicy {
	return PasswordPolicy{MinLen: 8, LockThreshold: 5, LockDuration: 10 * time.Minute, InitialLen: 12}
}

type UserRepo interface {
	Count(ctx context.Context) (int64, error)
	CountAdmins(ctx context.Context) (int64, error)
	CountActiveByRole(ctx context.Context, role int16) (int64, error)
	GetByUsername(ctx context.Context, username string) (*model.User, error)
	GetByEmail(ctx context.Context, email string) (*model.User, error)
	GetByPhone(ctx context.Context, phone string) (*model.User, error)
	GetByID(ctx context.Context, id int64) (*model.User, error)
	List(ctx context.Context, q repo.UserListQuery) ([]model.User, int64, error)
	Create(ctx context.Context, u *model.User) error
	Save(ctx context.Context, u *model.User) error
	// UpdateLoginState 登录成功时只写回失败计数与锁定时间（不整行覆盖资料）。
	UpdateLoginState(ctx context.Context, userID int64, failedAttempts int, lockedUntil *time.Time) error
	// RecordLoginFailure 原子记录一次登录失败（行锁/单语句内自增与阈值锁定，防并发丢计数），返回新的锁定截止时间（未锁定为 nil）。
	RecordLoginFailure(ctx context.Context, userID int64, threshold int, lockDuration time.Duration, now time.Time) (*time.Time, error)
	// UpdatePasswordCAS 带版本前置条件的原子密码写入：仅当 token_version == expectedVersion 时更新密码哈希并 token_version+1（条件由 DAO 原子保证）。
	// mustChange=true 用于管理员重置（同时清零失败计数与锁定）；false 用于自助改密（清除首登标记）。
	UpdatePasswordCAS(ctx context.Context, userID int64, expectedVersion int, passwordHash string, mustChange bool) (bool, error)
	// SaveWithAdminGuard 原子更新用户列：guardRole > 0 时校验该角色活跃管理员数仍 >1 再写入（P3-1）。
	SaveWithAdminGuard(ctx context.Context, userID int64, cols map[string]any, guardRole int16) (bool, error)
}

// InviteLookup 持邀注册所需（repo.InviteRepo 满足）。
type InviteLookup interface {
	GetByTokenHash(ctx context.Context, tokenHash string) (*model.Invite, error)
	MarkAccepted(ctx context.Context, id, userID int64) error
}

type AuthService struct {
	users    UserRepo
	settings SettingRepo
	audit    *AuditService
	issuer   *jwt.Issuer
	policy   PasswordPolicy
	invites  InviteLookup // FR-16 持邀注册（nil=未启用邀请功能）
	// allowLegacyBootstrap 旧行为：系统零用户时首个注册者自动成为管理员。
	// 生产组合根在启用正式启动引导（env/web）后关闭；测试保持默认 true 以减少夹具改动。
	allowLegacyBootstrap bool
	// features 功能开关（P1）：非 nil 时自助注册以开关为准，settings 仅作回退。
	features FeatureGate
	// notifier 站内通知（P3）：nil=不发送。
	notifier NotificationWriter
	now      func() time.Time
}

// NotificationWriter 站内通知写入（service.NotificationService 满足）。
type NotificationWriter interface {
	Notify(ctx context.Context, userID int64, typ, title, body, link string)
}

func NewAuthService(users UserRepo, settings SettingRepo, audit *AuditService, issuer *jwt.Issuer) *AuthService {
	return &AuthService{users: users, settings: settings, audit: audit, issuer: issuer, policy: DefaultPasswordPolicy(), allowLegacyBootstrap: true, now: time.Now}
}

// SetAllowFirstUserAdmin 关闭/开启旧的首用户自动管理员行为（正式引导启用时必须关闭）。
func (s *AuthService) SetAllowFirstUserAdmin(v bool) { s.allowLegacyBootstrap = v }

// SetInvites 注入邀请存储（FR-16 持邀注册）。
func (s *AuthService) SetInvites(invites InviteLookup) { s.invites = invites }

// SetFeatureFlags 注入功能开关（P1）：自助注册以开关表为准，nil 时回退 settings 旧键。
func (s *AuthService) SetFeatureFlags(features FeatureGate) { s.features = features }

// SetNotifier 注入站内通知（P3）：邀请接受等事件通知相关用户。
func (s *AuthService) SetNotifier(n NotificationWriter) { s.notifier = n }

// SetClock 注入时钟（测试用）。
func (s *AuthService) SetClock(now func() time.Time) { s.now = now }

// SetPolicy 注入密码策略（默认 DefaultPasswordPolicy）。
func (s *AuthService) SetPolicy(p PasswordPolicy) { s.policy = p }

type AuthResult struct {
	Token              string `json:"token"`                // JWT，后续请求以 Authorization: Bearer <token> 携带
	MustChangePassword bool   `json:"must_change_password"` // 首登强制改密标记：true 时除改密接口外一律 403 AUTH_007
	IsAdmin            bool   `json:"is_admin"`             // 兼容字段：role != 0
	AdminRole          int16  `json:"role"`                 // 0=普通用户 1=后台管理员 2=平台管理员
	UserID             int64  `json:"user_id"`              // 用户 ID
	Username           string `json:"username"`             // 用户名
	DisplayName        string `json:"display_name"`         // 昵称（空=未设置，前端回退显示登录名）
}

func (s *AuthService) result(u *model.User) (*AuthResult, error) {
	token, err := s.issuer.Issue(u)
	if err != nil {
		return nil, err
	}
	return &AuthResult{
		Token:              token,
		MustChangePassword: u.MustChangePassword,
		IsAdmin:            u.IsManagementAdmin(),
		AdminRole:          u.EffectiveAdminRole(),
		UserID:             u.ID,
		Username:           u.Username,
		DisplayName:        u.DisplayName,
	}, nil
}

// lookupLogin 登录身份解析：登录名精确匹配优先；未命中时含 @ 按邮箱（统一小写）、
// 符合手机号格式按手机号。登录名本身可以是任意字符（含 @ 或纯数字），因此顺序不可调换。
func (s *AuthService) lookupLogin(ctx context.Context, identifier string) (*model.User, error) {
	u, err := s.users.GetByUsername(ctx, identifier)
	if err == nil || !errors.Is(err, repo.ErrNotFound) {
		return u, err
	}
	if strings.Contains(identifier, "@") {
		u, err = s.users.GetByEmail(ctx, strings.ToLower(identifier))
	} else if phone := NormalizePhone(identifier); phone != "" {
		u, err = s.users.GetByPhone(ctx, phone)
	}
	return u, err
}

// Login 登录名 / 邮箱 / 手机号任一 + 密码。
func (s *AuthService) Login(ctx context.Context, identifier, password, ip string) (*AuthResult, error) {
	u, err := s.lookupLogin(ctx, identifier)
	if err != nil {
		if !errors.Is(err, repo.ErrNotFound) {
			// 存储/DB 故障不是用户密码输错：返回 503 SYS_001 且不污染撞库审计。
			slog.WarnContext(ctx, "登录身份查询存储失败", "err", err)
			return nil, NewServiceError(CodeDBUnreachable, "数据库暂时不可用，请稍后重试")
		}
		s.audit.Record(ctx, nil, "auth.login_failed", "user", nil,
			map[string]any{"identifier": maskIdentifier(identifier), "reason": "unknown_user"}, ip)
		return nil, NewServiceError(CodeAuthInvalid, "用户名或密码错误")
	}
	if u.Status == model.UserStatusDisabled {
		return nil, NewServiceError(CodeAuthDisabled, "账号已被禁用，请联系管理员")
	}
	// P2-5：OIDC 账号的 password_hash 是随机不可知哈希，设计注释承诺不可本地登录；
	// 即使管理端误写入本地密码哈希，这里也统一拒绝，必须走 IdP 的 SSO/MFA/停用策略。
	if u.AuthSource == model.AuthSourceOIDC {
		s.audit.Record(ctx, &u.ID, "auth.login_failed", "user", &u.ID,
			map[string]any{"reason": "oidc_account_local_password"}, ip)
		return nil, NewServiceError(CodeAuthInvalid, "企业单点登录账号请通过 SSO 登录")
	}
	if u.LockedUntil != nil && u.LockedUntil.After(s.now()) {
		remaining := int(time.Until(*u.LockedUntil).Minutes()) + 1
		return nil, NewServiceError(CodeAuthLocked, fmt.Sprintf("账号已锁定，请 %d 分钟后重试", remaining))
	}
	ok, verr := crypto.VerifyPassword(password, u.PasswordHash)
	if verr != nil || !ok {
		// 计数递增与阈值锁定在 DB 行锁内原子完成（含过期锁定窗口归零语义 D12），避免并发错密码互相覆盖计数。
		locked, err := s.users.RecordLoginFailure(ctx, u.ID, s.policy.LockThreshold, s.policy.LockDuration, s.now())
		if err != nil {
			return nil, err
		}
		if locked != nil {
			s.audit.Record(ctx, &u.ID, "auth.locked", "user", &u.ID, map[string]any{"user_id": u.ID}, ip)
		}
		s.audit.Record(ctx, &u.ID, "auth.login_failed", "user", &u.ID, map[string]any{"user_id": u.ID}, ip)
		return nil, NewServiceError(CodeAuthInvalid, "用户名或密码错误")
	}

	// 清零失败计数与锁定时间（与旧行为一致：每次成功登录都写回；只动这两列）
	if err := s.users.UpdateLoginState(ctx, u.ID, 0, nil); err != nil {
		return nil, err
	}
	u.FailedAttempts, u.LockedUntil = 0, nil
	return s.result(u)
}

// maskIdentifier 审计用：手机号只留首尾（138****1234），其余原样。
func maskIdentifier(identifier string) string {
	if p := NormalizePhone(identifier); len(p) == 11 {
		return p[:3] + "****" + p[7:]
	}
	return identifier
}

// Register 自助注册（PRD FR-01）：仅当系统无任何用户（首管理员引导）或管理员开启开关时放行。
func (s *AuthService) Register(ctx context.Context, username, password, ip string) (*AuthResult, error) {
	total, err := s.users.Count(ctx)
	if err != nil {
		return nil, err
	}
	isBootstrap := total == 0
	if isBootstrap && !s.allowLegacyBootstrap {
		return nil, NewServiceError(CodeRegisterClosed, "系统尚未初始化，请使用启动引导或管理员创建的账号")
	}
	if !isBootstrap {
		// 唯一事实源为 feature_flags.self_register；未注入开关时按默认关闭处理。
		enabled := s.features != nil && s.features(ctx, FeatureSelfRegister)
		if !enabled {
			s.audit.Record(ctx, nil, "auth.register_denied", "user", nil,
				map[string]any{"username": username, "reason": "register_closed"}, ip)
			return nil, NewServiceError(CodeRegisterClosed, "自助注册未开放，请联系管理员创建账号")
		}
	}
	if err := validateSelfRegistrationCredentials(username, password, s.policy.MinLen); err != nil {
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
		Username:     username,
		PasswordHash: hash,
		IsAdmin:      isBootstrap, // 仅当显式 SetAllowFirstUserAdmin(true) 时，首个注册者才为管理员（测试/旧部署兼容）
		Status:       model.UserStatusActive,
	}
	if err := s.users.Create(ctx, u); err != nil {
		return nil, userUniqueError(err)
	}
	s.audit.Record(ctx, &u.ID, "user.register", "user", &u.ID,
		map[string]any{"username": username, "bootstrap_admin": isBootstrap}, ip)
	return s.result(u)
}

// NeedsBootstrap 系统是否零用户（旧版状态接口）。首个注册用户不再自动成为管理员；
// 新部署的初始化状态以 BootstrapService.Status / GET /setup/status 为准。
func (s *AuthService) NeedsBootstrap(ctx context.Context) (bool, error) {
	total, err := s.users.Count(ctx)
	if err != nil {
		return false, err
	}
	return total == 0, nil
}

// RegisterInvited 持邀注册（FR-16）：校验邀请 token（一次性、未过期）→ 创建用户
// （email 绑定邀请邮箱；用户名/昵称/手机号/角色可随邀请锁定）→ 标记邀请已接受。
// 首管理员引导不走此路径（创建邀请需要管理员登录，系统零用户时必然无邀请，走 /auth/register）。
func (s *AuthService) RegisterInvited(ctx context.Context, token, username, password, ip string) (*AuthResult, error) {
	if s.invites == nil {
		return nil, NewServiceError(CodeNotFound, "邀请功能未启用")
	}
	m, err := s.invites.GetByTokenHash(ctx, mail.HashToken(token))
	if err != nil {
		return nil, NewServiceError(CodeInviteInvalid, "邀请无效或已过期")
	}
	if m.Status == model.InviteStatusAccepted {
		return nil, NewServiceError(CodeInviteUsed, "该邀请已被使用")
	}
	if m.Status == model.InviteStatusRevoked || s.now().After(m.ExpiresAt) {
		return nil, NewServiceError(CodeInviteInvalid, "邀请无效或已过期")
	}

	// 邀请锁定的用户名优先；未锁定时采用注册页输入。
	lockedUsername := strings.TrimSpace(m.Username)
	if lockedUsername != "" {
		if username != "" && username != lockedUsername {
			return nil, NewServiceError(CodeValidation, "该邀请已锁定用户名")
		}
		username = lockedUsername
	}
	if err := validateSelfRegistrationCredentials(username, password, s.policy.MinLen); err != nil {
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
	// 防御：邀请只能创建普通用户或平台管理员，绝不允许后台管理员。
	role := m.AdminRole
	if role != model.UserRoleTenantAdmin {
		role = model.UserRoleUser
	}
	email := m.Email
	displayName, err := validateDisplayName(m.DisplayName)
	if err != nil {
		return nil, NewServiceError(CodeValidation, "邀请中的昵称不合法，请联系管理员")
	}
	u := &model.User{
		Username:     username,
		PasswordHash: hash,
		IsAdmin:      role != 0, // 兼容字段
		AdminRole:    role,
		DisplayName:  displayName,
		Status:       model.UserStatusActive,
		Email:        &email,
	}
	if rawPhone := strings.TrimSpace(m.Phone); rawPhone != "" {
		phone := NormalizePhone(rawPhone)
		if phone == "" {
			return nil, NewServiceError(CodeValidation, "邀请中的手机号格式不正确，请联系管理员")
		}
		u.Phone = &phone
	}
	// P3-2：单事务内「条件更新邀请 pending→accepted + 创建用户」，任一步失败整体回滚；
	// 与并发撤销/并发接受互斥，避免撤销被覆盖或留下「已建用户但邀请仍 pending」。
	if atomicRepo, ok := s.users.(interface {
		CreateUserWithInvite(ctx context.Context, u *model.User, inviteID int64, now time.Time) (bool, error)
	}); ok {
		accepted, aerr := atomicRepo.CreateUserWithInvite(ctx, u, m.ID, s.now())
		if aerr != nil {
			return nil, userUniqueError(aerr)
		}
		if !accepted {
			return nil, NewServiceError(CodeInviteUsed, "该邀请已被使用、撤销或已过期")
		}
	} else {
		if err := s.users.Create(ctx, u); err != nil {
			return nil, userUniqueError(err)
		}
		if err := s.invites.MarkAccepted(ctx, m.ID, u.ID); err != nil {
			return nil, err
		}
	}
	s.audit.Record(ctx, &u.ID, "user.register", "user", &u.ID,
		map[string]any{"username": username, "email": email, "via_invite": true, "role": role}, ip)
	if s.notifier != nil && m.CreatedBy > 0 && m.CreatedBy != u.ID {
		s.notifier.Notify(ctx, m.CreatedBy, "invite.accepted", "邀请已接受",
			fmt.Sprintf("%s 已接受邀请并加入", username), "/platform/users")
	}
	return s.result(u)
}

// ChangePassword 修改自己密码（含首登强制改密）：成功后 token_version+1，旧 token 全部失效。
func (s *AuthService) ChangePassword(ctx context.Context, userID int64, oldPassword, newPassword, ip string) (*AuthResult, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, NewServiceError(CodeAuthInvalid, "用户不存在")
	}
	if u.AuthSource == model.AuthSourceOIDC {
		return nil, NewServiceError(CodeValidation, "企业单点登录账号不支持修改本地密码")
	}
	ok, verr := crypto.VerifyPassword(oldPassword, u.PasswordHash)
	if verr != nil || !ok {
		return nil, NewServiceError(CodeAuthInvalid, "原密码错误")
	}
	if utf8.RuneCountInString(newPassword) < s.policy.MinLen {
		return nil, NewServiceError(CodePasswordWeak, fmt.Sprintf("新密码长度不足 %d 位", s.policy.MinLen))
	}
	hash, err := crypto.HashPassword(newPassword)
	if err != nil {
		return nil, err
	}
	// 条件更新：仅当 token_version 仍为读快照时的版本才写入并原子 +1。
	// 若期间发生管理员重置/并发改密/禁用/撤权 bump，CAS 失败并拒绝签发 JWT。
	applied, err := s.users.UpdatePasswordCAS(ctx, u.ID, u.TokenVersion, hash, false)
	if err != nil {
		return nil, err
	}
	if !applied {
		return nil, NewServiceError(CodeAuthStaleToken, "账号凭证已变更，请重新登录后再试")
	}
	u.PasswordHash, u.MustChangePassword, u.TokenVersion = hash, false, u.TokenVersion+1
	s.audit.Record(ctx, &u.ID, "user.change_password", "user", &u.ID, nil, ip)
	return s.result(u)
}

func validateCredentials(username, password string, minLen int) error {
	return validateCredentialsWithPasswordCode(username, password, minLen, CodeValidation)
}

// validateSelfRegistrationCredentials 自助/邀请注册的弱密码使用 AUTH_006；
// 用户名等其他格式错误仍为 VALIDATION_FAILED（Q9=A）。
func validateSelfRegistrationCredentials(username, password string, minLen int) error {
	return validateCredentialsWithPasswordCode(username, password, minLen, CodePasswordWeak)
}

func validateCredentialsWithPasswordCode(username, password string, minLen int, passwordCode string) error {
	// 用户名/密码格式错误属于请求校验（422），与登录失败的 AUTH_001（401）区分
	if username == "" || len(username) > 64 {
		return NewServiceError(CodeValidation, "用户名非法（1~64 字符）")
	}
	if utf8.RuneCountInString(password) < minLen {
		return NewServiceError(passwordCode, fmt.Sprintf("密码长度不足 %d 位", minLen))
	}
	return nil
}
