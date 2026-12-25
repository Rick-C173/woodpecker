package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"woodpecker/internal/mail"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// 邀请参数。
const (
	inviteTokenTTL = 7 * 24 * time.Hour
	inviteEmailMax = 255
	inviteBatchMax = 50
)

// emailPattern 简单格式校验（本地@域名，域名含点）。
var emailPattern = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

// InviteRepo 邀请存储接口（repo.InviteRepo 满足）。
type InviteRepo interface {
	GetByEmail(ctx context.Context, email string) (*model.Invite, error)
	GetByTokenHash(ctx context.Context, tokenHash string) (*model.Invite, error)
	GetByID(ctx context.Context, id int64) (*model.Invite, error)
	Upsert(ctx context.Context, m *model.Invite) error
	MarkSentIfUnchanged(ctx context.Context, id int64, tokenHash string, sendStatus int16, sendErr string) error
	Revoke(ctx context.Context, id int64) error
	List(ctx context.Context, q repo.InviteListQuery) ([]model.Invite, int64, error)
	CountPendingByUsernameExceptEmail(ctx context.Context, username, exceptEmail string) (int64, error)
	HealthStats(ctx context.Context, since time.Time) (pending, failed int64, err error)
}

// InviteUserLookup 邮箱/用户名占用检查（users 表）。
type InviteUserLookup interface {
	CountByEmail(ctx context.Context, email string) (int64, error)
	CountByUsername(ctx context.Context, username string) (int64, error)
}

// InviteService 邀请生命周期：创建/发送/列表/重发/撤销/校验。
// 持邀注册（创建用户）在 AuthService.RegisterInvited。
type InviteService struct {
	invites InviteRepo
	users   InviteUserLookup
	sender  mail.Sender
	smtp    *mail.SMTPSettingStore // SMTP 配置存取（nil=视为未配置）
	baseURL string                 // 站点外部地址（邀请链接前缀，部署属性 APP_BASE_URL）
	audit   *AuditService
	now     func() time.Time
}

func NewInviteService(invites InviteRepo, users InviteUserLookup, sender mail.Sender, smtp *mail.SMTPSettingStore, baseURL string, audit *AuditService) *InviteService {
	return &InviteService{invites: invites, users: users, sender: sender, smtp: smtp, baseURL: strings.TrimSuffix(baseURL, "/"), audit: audit, now: time.Now}
}

// SetClock 注入时钟（测试用）。
func (s *InviteService) SetClock(now func() time.Time) { s.now = now }

// InviteItem 邀请列表/操作响应。
type InviteItem struct {
	ID          int64  `json:"id"`
	Email       string `json:"email"`
	Role        int16  `json:"role"` // 0=普通用户 2=平台管理员
	Username    string `json:"username,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
	Phone       string `json:"phone,omitempty"`
	Status      string `json:"status"`      // pending | accepted | revoked
	SendStatus  string `json:"send_status"` // sent | failed | not_sent
	SendError   string `json:"send_error,omitempty"`
	ExpiresAt   string `json:"expires_at"`
	CreatedBy   int64  `json:"created_by"`
	CreatedAt   string `json:"created_at"`
	Link        string `json:"link,omitempty"` // 仅创建/重发响应携带（邮件丢失时手动转发）；列表为空
}

func inviteStatusName(s int16) string {
	switch s {
	case model.InviteStatusAccepted:
		return "accepted"
	case model.InviteStatusRevoked:
		return "revoked"
	default:
		return "pending"
	}
}

// inviteStatusAt 过期是派生展示/筛选状态：数据库仍保留 pending，重发可重置有效期。
func inviteStatusAt(m *model.Invite, now time.Time) string {
	if m.Status == model.InviteStatusPending && !m.ExpiresAt.After(now) {
		return "expired"
	}
	return inviteStatusName(m.Status)
}

func sendStatusName(s int16) string {
	switch s {
	case model.InviteSentFailed:
		return "failed"
	case 1:
		return "sent"
	default:
		return "not_sent"
	}
}

func (s *InviteService) toItem(m *model.Invite) *InviteItem {
	return &InviteItem{
		ID:          m.ID,
		Email:       m.Email,
		Role:        m.AdminRole,
		Username:    m.Username,
		DisplayName: m.DisplayName,
		Phone:       m.Phone,
		Status:      inviteStatusAt(m, s.now()),
		SendStatus:  sendStatusName(m.SendStatus),
		ExpiresAt:   m.ExpiresAt.UTC().Format(time.RFC3339),
		CreatedBy:   m.CreatedBy,
		CreatedAt:   m.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// InviteResult 批量邀请的逐邮箱结果。
type InviteResult struct {
	Email  string      `json:"email"`
	OK     bool        `json:"ok"`
	Sent   bool        `json:"sent"` // 邮件是否已发出（false=SMTP 未配置/发送失败，链接可手动转发）
	Invite *InviteItem `json:"invite,omitempty"`
	Link   string      `json:"link,omitempty"` // 降级路径：未发出时返回明文链接
	Error  string      `json:"error,omitempty"`
}

// CreateRequest 发起邀请（单个或批量）+ 目标用户资料（P1 平台管理员添加用户）。
type CreateRequest struct {
	Emails      []string `json:"emails"`
	Role        string   `json:"role"`         // user（默认）| tenant_admin
	Username    string   `json:"username"`     // 仅单邮箱时可指定；邀请接受后锁定登录名
	DisplayName string   `json:"display_name"` // 昵称（可选）
	Phone       string   `json:"phone"`        // 手机号（可选）
	SendEmail   *bool    `json:"send_email"`   // false=只生成激活链接不发邮件；nil=按 SMTP 配置
}

// inviteOptions 单个邀请的目标资料与投递方式。
type inviteOptions struct {
	role        int16
	username    string
	displayName string
	phone       string
	sendEmail   *bool
}

// Create 兼容旧调用：仅邮箱批量邀请（角色普通用户、按 SMTP 状态投递）。
func (s *InviteService) Create(ctx context.Context, actorID int64, emails []string, ip string) ([]InviteResult, error) {
	return s.CreateWithRequest(ctx, actorID, CreateRequest{Emails: emails}, ip)
}

// CreateWithRequest 校验/去重/落库并发送邀请邮件。SMTP 未配置或发送失败不阻断创建
// （降级：返回明文链接供管理员手动转发，EMAIL_001 仅在全部失败时作为整体提示语义）。
func (s *InviteService) CreateWithRequest(ctx context.Context, actorID int64, req CreateRequest, ip string) ([]InviteResult, error) {
	normalized := make([]string, 0, len(req.Emails))
	seen := map[string]struct{}{}
	for _, raw := range req.Emails {
		e := strings.ToLower(strings.TrimSpace(raw))
		if e == "" {
			continue
		}
		if len(e) > inviteEmailMax || !emailPattern.MatchString(e) {
			return nil, NewServiceError(CodeValidation, fmt.Sprintf("邮箱格式不正确: %s", raw))
		}
		if _, dup := seen[e]; !dup {
			seen[e] = struct{}{}
			normalized = append(normalized, e)
		}
	}
	if len(normalized) == 0 {
		return nil, NewServiceError(CodeValidation, "请提供至少一个有效邮箱")
	}
	if len(normalized) > inviteBatchMax {
		return nil, NewServiceError(CodeValidation, fmt.Sprintf("单次最多邀请 %d 个邮箱", inviteBatchMax))
	}

	// 角色：仅普通用户 / 平台管理员（禁止邀请后台管理员）。
	var role int16
	switch strings.ToLower(strings.TrimSpace(req.Role)) {
	case "", "user":
		role = model.UserRoleUser
	case "tenant_admin", "platform_admin":
		role = model.UserRoleTenantAdmin
	default:
		return nil, NewServiceError(CodeValidation, "角色仅支持普通用户或平台管理员")
	}

	username := strings.TrimSpace(req.Username)
	displayName, err := validateDisplayName(req.DisplayName)
	if err != nil {
		return nil, err
	}
	phone := ""
	if rawPhone := strings.TrimSpace(req.Phone); rawPhone != "" {
		phone = NormalizePhone(rawPhone)
		if phone == "" {
			return nil, NewServiceError(CodeValidation, "手机号格式不正确")
		}
	}
	if username != "" {
		if len(normalized) != 1 {
			return nil, NewServiceError(CodeValidation, "仅单个邮箱邀请时可指定用户名")
		}
		if len(username) > 64 {
			return nil, NewServiceError(CodeValidation, "用户名不超过 64 字符")
		}
		if err := s.checkUsernameAvailableExceptEmail(ctx, username, strings.ToLower(strings.TrimSpace(req.Emails[0]))); err != nil {
			return nil, err
		}
	}

	opt := inviteOptions{role: role, username: username, displayName: displayName, phone: phone, sendEmail: req.SendEmail}
	results := make([]InviteResult, 0, len(normalized))
	for _, email := range normalized {
		res := s.inviteOne(ctx, actorID, email, opt)
		results = append(results, res)
	}
	s.audit.Record(ctx, &actorID, "invite.create", "user", nil,
		map[string]any{"count": len(results), "role": role}, ip)
	return results, nil
}

// checkUsernameAvailableExceptEmail 用户名在用户表与其他邮箱的有效待接受邀请中未被占用。
// exceptEmail 用于同邮箱重发/覆盖旧邀请：自己的 pending 记录不应阻止保留原用户名。
func (s *InviteService) checkUsernameAvailableExceptEmail(ctx context.Context, username, exceptEmail string) error {
	if n, err := s.users.CountByUsername(ctx, username); err != nil {
		return err
	} else if n > 0 {
		return NewServiceError(CodeUserExists, "用户名已存在")
	}
	if n, err := s.invites.CountPendingByUsernameExceptEmail(ctx, username, exceptEmail); err != nil {
		return err
	} else if n > 0 {
		return NewServiceError(CodeUserExists, "用户名已被其他待接受邀请占用")
	}
	return nil
}

// inviteOne 单个邮箱的邀请创建与发送（审计在 CreateWithRequest 层统一记录）。
func (s *InviteService) inviteOne(ctx context.Context, actorID int64, email string, opt inviteOptions) InviteResult {
	res := InviteResult{Email: email}
	n, err := s.users.CountByEmail(ctx, email)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	if n > 0 {
		res.Error = "该邮箱已注册"
		return res
	}

	token, err := randomToken()
	if err != nil {
		res.Error = err.Error()
		return res
	}
	m := &model.Invite{
		Email:       email,
		TokenHash:   mail.HashToken(token),
		Status:      model.InviteStatusPending,
		ExpiresAt:   s.now().Add(inviteTokenTTL),
		AdminRole:   opt.role,
		Username:    opt.username,
		DisplayName: opt.displayName,
		Phone:       opt.phone,
		CreatedBy:   actorID,
	}
	cfg, cfgErr := s.smtpConfig(ctx)
	if cfgErr != nil && !errors.Is(cfgErr, mail.ErrNotConfigured) {
		res.Error = cfgErr.Error()
		return res
	}
	// 先持久化有效邀请，再执行可能耗时/失败的 SMTP 发送（D21）：
	// 已发出的 token 不会因进程崩溃或落库失败而成为“无记录邀请”。
	m.SendStatus = model.InviteSentNotSent
	if err := s.invites.Upsert(ctx, m); err != nil {
		res.Error = err.Error()
		return res
	}
	// repo.Upsert 使用 ON CONFLICT，不保证回填自增 ID；发送结果 MarkSent 需要真实 ID。
	persisted, err := s.invites.GetByEmail(ctx, email)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	m.ID = persisted.ID
	// 发送（未配置/失败不阻断创建）；send_email=false 时只生成激活链接。
	send := opt.sendEmail == nil || *opt.sendEmail
	switch {
	case !send:
		res.Link = s.inviteLink(token)
	case cfgErr != nil && !errors.Is(cfgErr, mail.ErrNotConfigured):
		res.Error = cfgErr.Error()
		return res
	case cfg == nil || !cfg.Valid():
		res.Link = s.inviteLink(token)
	default:
		if serr := s.sender.Send(ctx, email, "Woodpecker 知识库邀请", s.inviteBody(token)); serr != nil {
			m.SendStatus = model.InviteSentFailed
			m.SendError = ptr(serr.Error())
			res.Error = "邮件发送失败: " + serr.Error()
		} else {
			m.SendStatus = 1
			m.SendError = nil
			res.Sent = true
		}
		if uerr := s.invites.MarkSentIfUnchanged(ctx, m.ID, m.TokenHash, m.SendStatus, sendErrorString(m.SendError)); uerr != nil {
			res.Error = uerr.Error()
			return res
		}
		// 链接始终返回：邮件丢失时管理员可复制手动转发
		res.Link = s.inviteLink(token)
	}
	saved, err := s.invites.GetByEmail(ctx, email)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	if saved.TokenHash != m.TokenHash {
		res.Error = "邀请在邮件发送期间已被其他操作更新，请刷新后使用最新邀请链接"
		return res
	}
	res.OK = true
	res.Invite = s.toItem(saved)
	res.Link = s.inviteLink(token)
	return res
}

// smtpConfig 读 SMTP 配置；未配置返回 mail.ErrNotConfigured 且 cfg 为 nil。
func (s *InviteService) smtpConfig(ctx context.Context) (*mail.Config, error) {
	if s.smtp == nil {
		return nil, mail.ErrNotConfigured
	}
	return s.smtp.Load(ctx)
}

func (s *InviteService) inviteLink(token string) string {
	if s.baseURL == "" {
		return ""
	}
	return s.baseURL + "/register?invite=" + url.QueryEscape(token)
}

// List 邀请列表。
func (s *InviteService) List(ctx context.Context, status string, page, size int) ([]InviteItem, int64, error) {
	q := repo.InviteListQuery{Page: page, Size: size}
	if status != "" {
		var st int16
		switch status {
		case "pending":
			st = model.InviteStatusPending
		case "expired":
			q.Expired = true
		case "accepted":
			st = model.InviteStatusAccepted
		case "revoked":
			st = model.InviteStatusRevoked
		default:
			return nil, 0, NewServiceError(CodeValidation, "status 取值 pending|expired|accepted|revoked")
		}
		if !q.Expired {
			q.Status = &st
		}
	}
	rows, total, err := s.invites.List(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	items := make([]InviteItem, 0, len(rows))
	for i := range rows {
		items = append(items, *s.toItem(&rows[i]))
	}
	return items, total, nil
}

// Resend 重发（覆盖 token、重置有效期与发送状态）。
func (s *InviteService) Resend(ctx context.Context, actorID, id int64, ip string) (*InviteItem, error) {
	m, err := s.invites.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "邀请不存在")
		}
		return nil, err
	}
	if m.Status == model.InviteStatusAccepted {
		return nil, NewServiceError(CodeInviteUsed, "该邀请已被使用")
	}
	token, err := randomToken()
	if err != nil {
		return nil, err
	}
	cfg, cfgErr := s.smtpConfig(ctx)
	if cfgErr != nil && !errors.Is(cfgErr, mail.ErrNotConfigured) {
		return nil, cfgErr
	}
	m.TokenHash = mail.HashToken(token)
	m.Status = model.InviteStatusPending
	m.ExpiresAt = s.now().Add(inviteTokenTTL)
	m.SendStatus = model.InviteSentNotSent
	m.SendError = nil
	m.UpdatedAt = s.now()
	// 先让新 token 生效并落库，再发信（D21）。
	if err := s.invites.Upsert(ctx, m); err != nil {
		return nil, err
	}
	sendErr := ""
	switch {
	case cfgErr != nil && !errors.Is(cfgErr, mail.ErrNotConfigured):
		return nil, cfgErr
	case cfg == nil || !cfg.Valid():
		m.SendStatus = model.InviteSentNotSent
		m.SendError = nil
	default:
		if serr := s.sender.Send(ctx, m.Email, "Woodpecker 知识库邀请", s.inviteBody(token)); serr != nil {
			m.SendStatus = model.InviteSentFailed
			sendErr = serr.Error()
			m.SendError = ptr(sendErr)
		} else {
			m.SendStatus = 1
			m.SendError = nil
		}
		if err := s.invites.MarkSentIfUnchanged(ctx, m.ID, m.TokenHash, m.SendStatus, sendErr); err != nil {
			return nil, err
		}
	}
	s.audit.Record(ctx, &actorID, "invite.resend", "user", &m.ID,
		map[string]any{"email": m.Email}, ip)
	saved, err := s.invites.GetByID(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	if saved.TokenHash != m.TokenHash {
		return nil, NewServiceError(CodeInviteUsed, "邀请已被其他操作更新，请刷新后重试")
	}
	item := s.toItem(saved)
	item.Link = s.inviteLink(token)
	return item, nil
}

// Revoke 撤销未接受邀请。
func (s *InviteService) Revoke(ctx context.Context, actorID, id int64, ip string) error {
	m, err := s.invites.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return NewServiceError(CodeNotFound, "邀请不存在")
		}
		return err
	}
	if m.Status == model.InviteStatusAccepted {
		return NewServiceError(CodeInviteUsed, "该邀请已被使用，不可撤销")
	}
	if err := s.invites.Revoke(ctx, id); err != nil {
		return err
	}
	// 复查状态：若并发接受在条件 UPDATE 前完成，Revoke 的 WHERE status=pending 命中 0 行，
	// 邀请仍为 accepted，此处补判避免并发下向调用方误报撤销成功（P3-2）。
	if after, gerr := s.invites.GetByID(ctx, id); gerr == nil && after.Status == model.InviteStatusAccepted {
		return NewServiceError(CodeInviteUsed, "该邀请已被使用，不可撤销")
	}
	s.audit.Record(ctx, &actorID, "invite.revoke", "user", &m.ID,
		map[string]any{"email": m.Email}, ip)
	return nil
}

// InviteInfo 公开校验可展示信息（注册页只读展示邮箱/用户名/昵称）。
type InviteInfo struct {
	Email       string    `json:"email"`
	Username    string    `json:"username,omitempty"`
	DisplayName string    `json:"display_name,omitempty"`
	ExpiresAt   time.Time `json:"-"`
}

// ValidateInfo 公开端点：校验 token，返回可展示的邮箱/用户名/昵称与过期时间。
func (s *InviteService) ValidateInfo(ctx context.Context, token string) (*InviteInfo, error) {
	m, err := s.invites.GetByTokenHash(ctx, mail.HashToken(token))
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeInviteInvalid, "邀请无效或已过期")
		}
		return nil, err
	}
	if m.Status == model.InviteStatusAccepted {
		return nil, NewServiceError(CodeInviteUsed, "该邀请已被使用")
	}
	if m.Status == model.InviteStatusRevoked || s.now().After(m.ExpiresAt) {
		return nil, NewServiceError(CodeInviteInvalid, "邀请无效或已过期")
	}
	return &InviteInfo{
		Email: m.Email, Username: m.Username, DisplayName: m.DisplayName, ExpiresAt: m.ExpiresAt,
	}, nil
}

// Validate 兼容旧调用：只返回邮箱与过期时间。
func (s *InviteService) Validate(ctx context.Context, token string) (email string, expiresAt time.Time, err error) {
	info, err := s.ValidateInfo(ctx, token)
	if err != nil {
		return "", time.Time{}, err
	}
	return info.Email, info.ExpiresAt, nil
}

// EmailHealth 邮件发送健康（后台只读）：配置概要 + 待发送/失败统计，不含密码。
type EmailHealth struct {
	Configured       bool   `json:"configured"`
	Host             string `json:"host,omitempty"`
	Port             int    `json:"port,omitempty"`
	From             string `json:"from,omitempty"`
	Username         string `json:"username,omitempty"`
	PendingInvites   int64  `json:"pending_invites"`
	FailedInvites24h int64  `json:"failed_invites_24h"`
	Error            string `json:"error,omitempty"`
}

// Health 邮件健康数据（P1 /admin/system/email-health）。
func (s *InviteService) Health(ctx context.Context) (*EmailHealth, error) {
	out := &EmailHealth{}
	cfg, err := s.smtpConfig(ctx)
	switch {
	case err == nil && cfg != nil && cfg.Valid():
		out.Configured = true
		out.Host = cfg.Host
		out.Port = cfg.Port
		out.From = cfg.From
		out.Username = cfg.Username
	case err != nil && !errors.Is(err, mail.ErrNotConfigured):
		out.Error = err.Error()
	}
	pending, failed, err := s.invites.HealthStats(ctx, s.now().Add(-24*time.Hour))
	if err != nil {
		return nil, err
	}
	out.PendingInvites = pending
	out.FailedInvites24h = failed
	return out, nil
}

// randomToken 32 字节随机 → hex（64 字符）。
func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("生成邀请 token 失败: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// inviteBody 邀请邮件正文。
func (s *InviteService) inviteBody(token string) string {
	link := s.inviteLink(token)
	return strings.Join([]string{
		"您好，",
		"",
		"您被邀请加入 Woodpecker 企业知识库。请在 7 天内点击以下链接完成注册（设置用户名与密码）：",
		"",
		link,
		"",
		"如果链接无法点击，请复制到浏览器地址栏打开。此邀请为一次性链接，注册成功后即失效。",
		"",
		"Woodpecker 企业知识库",
	}, "\n")
}

func ptr[T any](v T) *T { return &v }

func sendErrorString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
