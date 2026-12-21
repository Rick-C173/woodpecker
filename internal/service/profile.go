package service

// 个人资料服务：昵称 / 手机号（登录身份）/ 邮箱改绑（验证码）/ 头像。
//
// 登录名（username）不在本服务的可修改范围内——保持创建后不可变、全局唯一。
// 所有写操作只更新目标列，不触碰 username / token_version：改资料不让登录态失效。
// 约束：资料类接口的输入错误一律返回非 401 的业务码（AUTH_011~013）——
// 前端对非公开接口的 401 会全局登出，资料页填错密码不应把人踢下线。

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"woodpecker/internal/crypto"
	"woodpecker/internal/mail"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// 头像请求体上限：规范化后的 PNG 远小于此；留出 multipart 头部余量。
// handler 用它做 MaxBytesReader 上限（导出以便跨包引用）。
const AvatarBodyLimit = AvatarMaxBytes + (1 << 20)

// 邮箱改绑验证码参数。
const (
	EmailCodeLength    = 6
	EmailCodeTTL       = 10 * time.Minute
	EmailCodeMaxTries  = 5
	EmailCodeResendGap = 60 * time.Second
)

// 手机号：中国大陆 11 位（1[3-9] 开头），可带 +86 / 0086 前缀，允许空格与横线分隔。
var phonePattern = regexp.MustCompile(`^1[3-9]\d{9}$`)

// NormalizePhone 规范化手机号：去空格/横线/括号与前缀；不合法返回空串。
func NormalizePhone(raw string) string {
	s := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", "\t", "").Replace(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, "+86")
	s = strings.TrimPrefix(s, "0086")
	if !phonePattern.MatchString(s) {
		return ""
	}
	return s
}

func maskPhone(phone string) string {
	if len(phone) != 11 {
		return phone
	}
	return phone[:3] + "****" + phone[7:]
}

// sanitizeDisplayName SSO 的 name claim → 初始昵称：非字符串或清洗后为空返回空串（不阻塞建号）。
// 控制字符替换为空格，空白折叠后去除两端，截断到 32 个字符。
func sanitizeDisplayName(raw any) string {
	s, ok := raw.(string)
	if !ok {
		return ""
	}
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	clean = strings.Join(strings.Fields(clean), " ")
	if utf8.RuneCountInString(clean) > 32 {
		r := []rune(clean)
		clean = string(r[:32])
	}
	return clean
}

func normalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > 255 || !emailPattern.MatchString(email) {
		return "", NewServiceError(CodeValidation, "邮箱格式不正确")
	}
	return email, nil
}

// validateDisplayName 昵称：1~32 个字符（按 rune 计），不允许换行；两端空白去除后不能为空以外的控制字符。
func validateDisplayName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", nil // 留空=清除昵称，回退显示登录名
	}
	if utf8.RuneCountInString(name) > 32 {
		return "", NewServiceError(CodeValidation, "昵称不能超过 32 个字符")
	}
	if strings.ContainsAny(name, "\r\n\x00") {
		return "", NewServiceError(CodeValidation, "昵称不能包含换行符")
	}
	return name, nil
}

// ProfileRepo 个人资料所需存储（*repo.UserRepo 满足）。
type ProfileRepo interface {
	GetByID(ctx context.Context, id int64) (*model.User, error)
	GetByUsername(ctx context.Context, username string) (*model.User, error)
	GetByPhone(ctx context.Context, phone string) (*model.User, error)
	CountByEmail(ctx context.Context, email string) (int64, error)
	UpdateFields(ctx context.Context, userID int64, cols map[string]any) error
	SetPhone(ctx context.Context, userID int64, phone *string) error
	StartEmailChange(ctx context.Context, userID int64, email, codeHash string, expiresAt, sentAt, cooldownBefore time.Time) (bool, error)
	RestoreEmailChangeOnSendFailure(ctx context.Context, userID int64, codeHash string, previous *model.User) error
	BumpEmailCodeAttempts(ctx context.Context, userID int64) (int, error)
	ConfirmEmailChange(ctx context.Context, userID int64, codeHash string, now time.Time) (bool, error)
	ClearEmailChange(ctx context.Context, userID int64) error
}

// AvatarRepo 头像存取（*repo.UserAvatarRepo 满足）。
type AvatarRepo interface {
	Upsert(ctx context.Context, userID int64, data []byte) error
	Get(ctx context.Context, userID int64) ([]byte, time.Time, error)
	Delete(ctx context.Context, userID int64) error
	Exists(ctx context.Context, userID int64) (bool, error)
}

// ProfileItem 当前用户资料（GET /api/v1/auth/me）。
type ProfileItem struct {
	UserID             int64      `json:"user_id"`
	Username           string     `json:"username"`              // 登录名（不可修改）
	DisplayName        string     `json:"display_name"`          // 昵称；空=未设置
	Email              *string    `json:"email"`                 // 当前生效邮箱（SSO 账号由 IdP 管理）
	PendingEmail       *string    `json:"pending_email"`         // 待验证的新邮箱（改绑进行中）
	EmailCodeExpiresAt *time.Time `json:"email_code_expires_at"` // 待验证验证码的过期时间
	Phone              *string    `json:"phone"`                 // 手机号（登录身份之一）
	HasAvatar          bool       `json:"has_avatar"`
	IsAdmin            bool       `json:"is_admin"`    // 兼容：role != 0
	AdminRole          int16      `json:"role"`        // 0=普通用户 1=后台管理员 2=平台管理员
	AuthSource         int16      `json:"auth_source"` // 1=本地密码 2=OIDC
	CreatedAt          time.Time  `json:"created_at"`
}

type ProfileService struct {
	users   ProfileRepo
	avatars AvatarRepo
	mailer  mail.Sender
	audit   *AuditService
	now     func() time.Time
}

func NewProfileService(users ProfileRepo, avatars AvatarRepo, mailer mail.Sender, audit *AuditService) *ProfileService {
	return &ProfileService{users: users, avatars: avatars, mailer: mailer, audit: audit, now: time.Now}
}

// SetClock 注入时钟（测试用）。
func (s *ProfileService) SetClock(now func() time.Time) { s.now = now }

// userUniqueError 用户唯一约束冲突 → 与预检查一致的业务码（D20）。
// 未知约束返回原错误，由 handler 按非业务错误记录并返回 INTERNAL。
func userUniqueError(err error) error {
	var uc *repo.UniqueConflictError
	if errors.As(err, &uc) {
		switch uc.Constraint {
		case repo.UniqueUsername:
			return NewServiceError(CodeUserExists, "用户名已存在")
		case repo.UniquePhone:
			return NewServiceError(CodeUserPhoneExists, "该手机号已被其他账号使用")
		case repo.UniqueEmail:
			return NewServiceError(CodeUserEmailExists, "该邮箱已被其他账号使用")
		}
	}
	return err
}

// profileUniqueError 保留资料域调用名。
func profileUniqueError(err error) error { return userUniqueError(err) }

// Get 当前用户资料。
func (s *ProfileService) Get(ctx context.Context, userID int64) (*ProfileItem, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, NewServiceError(CodeNotFound, "用户不存在")
	}
	has, err := s.avatars.Exists(ctx, userID)
	if err != nil {
		return nil, err
	}
	return toItem(u, has), nil
}

func toItem(u *model.User, hasAvatar bool) *ProfileItem {
	return &ProfileItem{
		UserID:             u.ID,
		Username:           u.Username,
		DisplayName:        u.DisplayName,
		Email:              u.Email,
		PendingEmail:       u.PendingEmail,
		EmailCodeExpiresAt: u.EmailCodeExpiresAt,
		Phone:              u.Phone,
		HasAvatar:          hasAvatar,
		IsAdmin:            u.IsManagementAdmin(),
		AdminRole:          u.EffectiveAdminRole(),
		AuthSource:         u.AuthSource,
		CreatedAt:          u.CreatedAt,
	}
}

// UpdateDisplayName 修改昵称（允许重名）；留空即清除。
func (s *ProfileService) UpdateDisplayName(ctx context.Context, userID int64, raw, ip string) (*ProfileItem, error) {
	name, err := validateDisplayName(raw)
	if err != nil {
		return nil, err
	}
	if err := s.users.UpdateFields(ctx, userID, map[string]any{"display_name": name}); err != nil {
		return nil, err
	}
	s.audit.Record(ctx, &userID, "user.update_display_name", "user", &userID,
		map[string]any{"display_name": name}, ip)
	return s.Get(ctx, userID)
}

// SetPhone 设置或更换手机号（需当前密码确认）。SSO 账号无本地密码，免密确认。
func (s *ProfileService) SetPhone(ctx context.Context, userID int64, rawPhone, password, ip string) (*ProfileItem, error) {
	phone := NormalizePhone(rawPhone)
	if phone == "" {
		return nil, NewServiceError(CodeValidation, "手机号格式不正确")
	}
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, NewServiceError(CodeNotFound, "用户不存在")
	}
	// 当前密码确认：登录名 / 邮箱 / 手机号三种身份都可登录，改手机号等于改登录身份，必须验密。
	// SSO 账号的 password_hash 是随机不可登录值，无法用密码确认——其身份由 IdP 保证，免验。
	if u.AuthSource != model.AuthSourceOIDC {
		if ok, verr := crypto.VerifyPassword(password, u.PasswordHash); verr != nil || !ok {
			s.audit.Record(ctx, &userID, "user.update_phone_denied", "user", &userID,
				map[string]any{"phone": maskPhone(phone), "reason": "bad_password"}, ip)
			return nil, NewServiceError(CodeCurrentPassword, "当前密码错误")
		}
	}
	// 手机号会成为登录身份：不能等于任何现有登录名（登录名优先匹配，否则该用户无法再用登录名登录）
	if other, err := s.users.GetByUsername(ctx, phone); err == nil && other.ID != userID {
		return nil, NewServiceError(CodeValidation, "手机号不能与现有登录名相同")
	} else if err != nil && !errors.Is(err, repo.ErrNotFound) {
		return nil, err
	}
	p := phone
	if err := s.users.SetPhone(ctx, userID, &p); err != nil {
		return nil, profileUniqueError(err)
	}
	s.audit.Record(ctx, &userID, "user.update_phone", "user", &userID,
		map[string]any{"phone": maskPhone(phone)}, ip)
	return s.Get(ctx, userID)
}

// ClearPhone 清除手机号。
func (s *ProfileService) ClearPhone(ctx context.Context, userID int64, ip string) (*ProfileItem, error) {
	if err := s.users.SetPhone(ctx, userID, nil); err != nil {
		return nil, err
	}
	s.audit.Record(ctx, &userID, "user.clear_phone", "user", &userID, nil, ip)
	return s.Get(ctx, userID)
}

// RequestEmailChange 向新邮箱发送验证码。验证通过前旧邮箱照常可用。
// SMTP 未配置 / 冷却中 / 发信失败 都不改变当前邮箱。
func (s *ProfileService) RequestEmailChange(ctx context.Context, userID int64, rawEmail, ip string) (*ProfileItem, error) {
	email, err := normalizeEmail(rawEmail)
	if err != nil {
		return nil, err
	}
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, NewServiceError(CodeNotFound, "用户不存在")
	}
	// SSO 靠邮箱关联账号：改了会导致下次 SSO 登录被当成新用户重建
	if u.AuthSource == model.AuthSourceOIDC {
		return nil, NewServiceError(CodeValidation, "SSO 账号的邮箱由身份提供商管理，不能在此修改")
	}
	if u.Email != nil && *u.Email == email {
		return nil, NewServiceError(CodeValidation, "新邮箱与当前邮箱相同")
	}
	now := s.now()
	// 冷却：先做一次快速失败；最终以 StartEmailChange 的条件 UPDATE 为准（D21）。
	if u.EmailCodeSentAt != nil && now.Sub(*u.EmailCodeSentAt) < EmailCodeResendGap {
		return nil, emailResendLimited(now, *u.EmailCodeSentAt)
	}
	if s.mailer == nil || !s.mailer.Configured() {
		return nil, NewServiceError(CodeEmailSendFail, "邮件服务未配置，请联系管理员")
	}
	// 预检占用与冲突（并发下的最终保证是唯一索引 + 确认时的冲突处理）
	if n, err := s.users.CountByEmail(ctx, email); err != nil {
		return nil, err
	} else if n > 0 {
		return nil, NewServiceError(CodeUserEmailExists, "该邮箱已被其他账号使用")
	}
	if other, err := s.users.GetByUsername(ctx, email); err == nil && other.ID != userID {
		return nil, NewServiceError(CodeValidation, "邮箱不能与现有登录名相同")
	} else if err != nil && !errors.Is(err, repo.ErrNotFound) {
		return nil, err
	}

	code, err := crypto.RandomDigits(EmailCodeLength)
	if err != nil {
		return nil, err
	}
	codeHash := mail.HashToken(code)
	// 先持久化新码与发送时间，再发信：即使进程在 SMTP 期间崩溃，已经发出的验证码也有记录。
	started, err := s.users.StartEmailChange(ctx, userID, email, codeHash,
		now.Add(EmailCodeTTL), now, now.Add(-EmailCodeResendGap))
	if err != nil {
		return nil, err
	}
	if !started {
		latest, gerr := s.users.GetByID(ctx, userID)
		if gerr == nil && latest.EmailCodeSentAt != nil {
			return nil, emailResendLimited(s.now(), *latest.EmailCodeSentAt)
		}
		return nil, NewServiceError(CodeRateLimited, "发送过于频繁，请稍后再试")
	}
	if err := s.mailer.Send(ctx, email, "Woodpecker 邮箱验证码",
		fmt.Sprintf("您正在修改 Woodpecker 账号的登录邮箱。\n\n验证码：%s\n\n验证码 %d 分钟内有效，请勿转发给他人。如非本人操作，请忽略此邮件。",
			code, int(EmailCodeTTL.Minutes()))); err != nil {
		// 发送失败恢复发送前状态（含旧冷却），保持原有“失败不替换旧验证码”语义。
		// 若恢复失败则保留新记录，至少不会出现“邮件可能已发出但系统无记录”。
		restoreCtx, cancelRestore := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		rerr := s.users.RestoreEmailChangeOnSendFailure(restoreCtx, userID, codeHash, u)
		cancelRestore()
		if rerr != nil {
			s.audit.Record(ctx, &userID, "user.email_change_restore_failed", "user", &userID,
				map[string]any{"email": email, "reason": rerr.Error()}, ip)
		}
		s.audit.Record(ctx, &userID, "user.email_change_send_failed", "user", &userID,
			map[string]any{"email": email, "reason": "send_failed"}, ip)
		return nil, NewServiceError(CodeEmailSendFail, "验证码邮件发送失败，请稍后重试")
	}
	s.audit.Record(ctx, &userID, "user.email_change_requested", "user", &userID,
		map[string]any{"email": email}, ip)
	return s.Get(ctx, userID)
}

func emailResendLimited(now, sentAt time.Time) error {
	remain := int(EmailCodeResendGap.Seconds()-now.Sub(sentAt).Seconds()) + 1
	if remain < 1 {
		remain = 1
	}
	return NewServiceError(CodeRateLimited, fmt.Sprintf("发送过于频繁，请 %d 秒后再试", remain))
}

// ConfirmEmailChange 校验验证码并使新邮箱生效。
func (s *ProfileService) ConfirmEmailChange(ctx context.Context, userID int64, code, ip string) (*ProfileItem, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, NewServiceError(CodeNotFound, "用户不存在")
	}
	if u.PendingEmail == nil || u.EmailCodeHash == nil {
		return nil, NewServiceError(CodeEmailCodeExpired, "请先获取验证码")
	}
	if u.EmailCodeAttempts >= EmailCodeMaxTries {
		return nil, NewServiceError(CodeEmailCodeWrong, "验证码错误次数过多，请重新获取")
	}
	now := s.now()
	if u.EmailCodeExpiresAt == nil || !now.Before(*u.EmailCodeExpiresAt) {
		return nil, NewServiceError(CodeEmailCodeExpired, "验证码已过期，请重新获取")
	}
	if subtle.ConstantTimeCompare([]byte(mail.HashToken(code)), []byte(*u.EmailCodeHash)) != 1 {
		attempts, err := s.users.BumpEmailCodeAttempts(ctx, userID)
		if err != nil {
			return nil, err
		}
		s.audit.Record(ctx, &userID, "user.email_change_denied", "user", &userID,
			map[string]any{"reason": "bad_code", "attempts": attempts}, ip)
		if attempts >= EmailCodeMaxTries {
			return nil, NewServiceError(CodeEmailCodeWrong, "验证码错误次数过多，请重新获取")
		}
		return nil, NewServiceError(CodeEmailCodeWrong, "验证码错误")
	}
	ok, err := s.users.ConfirmEmailChange(ctx, userID, mail.HashToken(code), now)
	if err != nil {
		// 并发下另一用户先占用了该邮箱
		return nil, profileUniqueError(err)
	}
	if !ok {
		return nil, NewServiceError(CodeEmailCodeExpired, "验证码已过期或已被替换，请重新获取")
	}
	s.audit.Record(ctx, &userID, "user.email_changed", "user", &userID,
		map[string]any{"email": u.PendingEmail}, ip)
	return s.Get(ctx, userID)
}

// CancelEmailChange 放弃进行中的邮箱改绑。
func (s *ProfileService) CancelEmailChange(ctx context.Context, userID int64, ip string) error {
	if err := s.users.ClearEmailChange(ctx, userID); err != nil {
		return err
	}
	s.audit.Record(ctx, &userID, "user.email_change_cancelled", "user", &userID, nil, ip)
	return nil
}

// UploadAvatar 处理头像上传（raw 为 multipart 文件内容），返回规范化后的 PNG 字节数。
func (s *ProfileService) UploadAvatar(ctx context.Context, userID int64, raw []byte, ip string) (*ProfileItem, error) {
	if len(raw) == 0 {
		return nil, NewServiceError(CodeValidation, "请选择头像图片")
	}
	if len(raw) > AvatarMaxBytes {
		return nil, NewServiceError(CodeDocRepoTooLarge, fmt.Sprintf("头像不能超过 %d MB", AvatarMaxBytes>>20))
	}
	img, err := ProcessAvatar(raw)
	if err != nil {
		return nil, NewServiceError(CodeValidation, "头像必须是 JPEG / PNG / GIF / WebP 图片，且尺寸不超过 4096×4096")
	}
	if err := s.avatars.Upsert(ctx, userID, img); err != nil {
		return nil, err
	}
	s.audit.Record(ctx, &userID, "user.update_avatar", "user", &userID,
		map[string]any{"bytes": len(img)}, ip)
	return s.Get(ctx, userID)
}

// GetAvatar 取头像；不存在返回 CodeNotFound。
func (s *ProfileService) GetAvatar(ctx context.Context, userID int64) ([]byte, time.Time, error) {
	data, updatedAt, err := s.avatars.Get(ctx, userID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, time.Time{}, NewServiceError(CodeNotFound, "未上传头像")
		}
		return nil, time.Time{}, err
	}
	return data, updatedAt, nil
}

// RemoveAvatar 恢复默认（首字母）头像。
func (s *ProfileService) RemoveAvatar(ctx context.Context, userID int64, ip string) (*ProfileItem, error) {
	if err := s.avatars.Delete(ctx, userID); err != nil {
		return nil, err
	}
	s.audit.Record(ctx, &userID, "user.remove_avatar", "user", &userID, nil, ip)
	return s.Get(ctx, userID)
}
