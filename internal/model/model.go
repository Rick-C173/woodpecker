// Package model GORM 数据模型，与 md/数据库设计.md 一一对应。
package model

import "time"

const (
	UserStatusActive   int16 = 1
	UserStatusDisabled int16 = 2
)

// 管理员角色：0=普通用户 1=后台管理员(sysadmin) 2=平台管理员(tenant_admin)
// 3=运维员工(ops_viewer，后台只读)。角色互斥，不设超级管理员；
// is_admin 仅作过渡期兼容字段，鉴权一律读 AdminRole。
const (
	UserRoleUser        int16 = 0
	UserRoleSysAdmin    int16 = 1
	UserRoleTenantAdmin int16 = 2
	UserRoleOpsViewer   int16 = 3
)

type User struct {
	ID                 int64      `gorm:"primaryKey;column:id"`
	Username           string     `gorm:"column:username;size:64;uniqueIndex"`
	PasswordHash       string     `gorm:"column:password_hash"`
	IsAdmin            bool       `gorm:"column:is_admin"`   // 过渡兼容：不再参与鉴权
	AdminRole          int16      `gorm:"column:admin_role"` // 0=user 1=sysadmin 2=tenant_admin 3=ops_viewer
	Status             int16      `gorm:"column:status"`
	MustChangePassword bool       `gorm:"column:must_change_password"`
	TokenVersion       int        `gorm:"column:token_version"`
	FailedAttempts     int        `gorm:"column:failed_attempts"`
	LockedUntil        *time.Time `gorm:"column:locked_until"`
	Email              *string    `gorm:"column:email;size:255"`        // FR-16：登录可用户名或邮箱；存量账号为空
	AuthSource         int16      `gorm:"column:auth_source;default:1"` // FR-19：1=本地密码（默认）2=OIDC；default tag 防 GORM Create 写 0 覆盖 DB DEFAULT
	DisplayName        string     `gorm:"column:display_name;size:32"`
	Phone              *string    `gorm:"column:phone;size:20"` // 手机号（登录身份之一，唯一；schema_patch_user_profile）
	CreatedAt          time.Time  `gorm:"column:created_at"`
	UpdatedAt          time.Time  `gorm:"column:updated_at"`

	// 邮箱改绑验证码流程（验证通过前旧邮箱照常可用）：验证码只存 sha256 hex
	PendingEmail       *string    `gorm:"column:pending_email;size:255"`
	EmailCodeHash      *string    `gorm:"column:email_code_hash;size:64"`
	EmailCodeExpiresAt *time.Time `gorm:"column:email_code_expires_at"`
	EmailCodeAttempts  int        `gorm:"column:email_code_attempts"`
	EmailCodeSentAt    *time.Time `gorm:"column:email_code_sent_at"`
}

// IsManagementAdmin 是否管理类管理员（后台/平台，可执行写操作与业务管理）。
// 运维员工（ops_viewer）只读，不计入管理类管理员与「最后管理员」保护。
func IsManagementAdmin(role int16) bool {
	return role == UserRoleSysAdmin || role == UserRoleTenantAdmin
}

// IsBackofficeRole 是否可进入后台（后台管理员或运维员工只读）。
func IsBackofficeRole(role int16) bool {
	return role == UserRoleSysAdmin || role == UserRoleOpsViewer
}

// EffectiveAdminRole 取有效管理员角色：
// 新数据直接读 AdminRole；旧测试/存量数据若仅置 is_admin 且未迁移，按 sysadmin 处理。
func (u *User) EffectiveAdminRole() int16 {
	if u.AdminRole != 0 {
		return u.AdminRole
	}
	if u.IsAdmin {
		return UserRoleSysAdmin
	}
	return UserRoleUser
}

// IsSysAdmin / IsTenantAdmin / IsOpsViewer 角色判定（含旧 is_admin 兼容）。
func (u *User) IsSysAdmin() bool    { return u.EffectiveAdminRole() == UserRoleSysAdmin }
func (u *User) IsTenantAdmin() bool { return u.EffectiveAdminRole() == UserRoleTenantAdmin }
func (u *User) IsOpsViewer() bool   { return u.EffectiveAdminRole() == UserRoleOpsViewer }

// IsManagementAdmin 当前用户是否管理类管理员（运维员工只读角色返回 false）。
func (u *User) IsManagementAdmin() bool {
	return IsManagementAdmin(u.EffectiveAdminRole())
}

// 账号来源。
const (
	AuthSourceLocal int16 = 1
	AuthSourceOIDC  int16 = 2
)

func (User) TableName() string { return "users" }

// UserAvatar 用户头像（上传后统一裁剪缩放为 PNG；一行一用户，无记录=使用首字母头像）。
type UserAvatar struct {
	UserID    int64     `gorm:"primaryKey;column:user_id"`
	Data      []byte    `gorm:"column:data"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

func (UserAvatar) TableName() string { return "user_avatars" }

// Invite 邀请（FR-16）：每邮箱一条记录，重复邀请覆盖 token（重发）。
// token 只存 sha256 hex（URL 明文仅出现在邮件与创建响应）。
type Invite struct {
	ID         int64      `gorm:"primaryKey;column:id"`
	Email      string     `gorm:"column:email;size:255;uniqueIndex"`
	TokenHash  string     `gorm:"column:token_hash;size:64;uniqueIndex"`
	Status     int16      `gorm:"column:status"` // 1=待接受 2=已接受 3=已撤销
	ExpiresAt  time.Time  `gorm:"column:expires_at"`
	AcceptedAt *time.Time `gorm:"column:accepted_at"`
	AcceptedBy *int64     `gorm:"column:accepted_by"`
	SendStatus int16      `gorm:"column:send_status"` // 1=已发送 2=发送失败 3=未发送
	SendError  *string    `gorm:"column:send_error"`
	SendCount  int        `gorm:"column:send_count"`
	// 目标用户资料（P1 平台管理员添加用户）：受邀人只需设置密码。
	AdminRole   int16     `gorm:"column:admin_role"` // 0=普通用户 2=平台管理员（不邀请 sysadmin）
	Username    string    `gorm:"column:username;size:64"`
	DisplayName string    `gorm:"column:display_name;size:64"`
	Phone       string    `gorm:"column:phone;size:32"`
	CreatedBy   int64     `gorm:"column:created_by"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (Invite) TableName() string { return "invites" }

// 邀请状态与发送状态。
const (
	InviteStatusPending  int16 = 1
	InviteStatusAccepted int16 = 2
	InviteStatusRevoked  int16 = 3

	InviteSentFailed  int16 = 2
	InviteSentNotSent int16 = 3
)

type AuditLog struct {
	ID         int64     `gorm:"primaryKey;column:id"`
	UserID     *int64    `gorm:"column:user_id"`
	Action     string    `gorm:"column:action;size:50"`
	ObjectType string    `gorm:"column:object_type;size:30"`
	ObjectID   *int64    `gorm:"column:object_id"`
	Detail     []byte    `gorm:"column:detail;type:jsonb"`
	IP         string    `gorm:"column:ip;size:45"`
	CreatedAt  time.Time `gorm:"column:created_at"`
}

func (AuditLog) TableName() string { return "audit_logs" }

type Setting struct {
	Key       string    `gorm:"primaryKey;column:key;size:50"`
	Value     []byte    `gorm:"column:value;type:jsonb"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
	UpdatedBy *int64    `gorm:"column:updated_by"`
}

func (Setting) TableName() string { return "settings" }
