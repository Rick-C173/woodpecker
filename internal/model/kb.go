package model

import "time"

// 库内角色（PRD R6）：层级 管理者 > 编辑者 > 成员，数值越小权限越高。
const (
	KBRoleOwner  int16 = 1
	KBRoleEditor int16 = 2
	KBRoleMember int16 = 3
)

// 知识库可见性（PRD FR-17）：1=私有（默认，仅成员可见）；2=全员可见（登录用户只读）。
const (
	KBVisibilityPrivate int16 = 1
	KBVisibilityOrg     int16 = 2
)

// KBRoleName 角色对外名称（API `my_role` 字段）。
func KBRoleName(role int16) string {
	switch role {
	case KBRoleOwner:
		return "owner"
	case KBRoleEditor:
		return "editor"
	case KBRoleMember:
		return "member"
	default:
		return ""
	}
}

// ParseKBRole 解析 API 传入的角色字符串。
func ParseKBRole(s string) (int16, bool) {
	switch s {
	case "owner":
		return KBRoleOwner, true
	case "editor":
		return KBRoleEditor, true
	case "member":
		return KBRoleMember, true
	default:
		return 0, false
	}
}

type KnowledgeBase struct {
	ID          int64  `gorm:"primaryKey;column:id"`
	Name        string `gorm:"column:name;size:50"`
	Description string `gorm:"column:description;size:500"`
	Visibility  int16  `gorm:"column:visibility"` // 1=私有 2=全员可见（FR-17）
	CreatedBy   int64  `gorm:"column:created_by"`
	// RerankEntryID 知识库级重排模型覆盖：NULL = 跟随全局默认（二期，仅管理员可设）。
	RerankEntryID *int64 `gorm:"column:rerank_entry_id"`
	// EmbeddingEntryID 知识库级向量模型覆盖：NULL = 跟随全局默认（三期，仅管理员可设）。
	EmbeddingEntryID *int64    `gorm:"column:embedding_entry_id"`
	CreatedAt        time.Time `gorm:"column:created_at"`
	UpdatedAt        time.Time `gorm:"column:updated_at"`
}

func (KnowledgeBase) TableName() string { return "knowledge_bases" }

type KBMember struct {
	ID        int64     `gorm:"primaryKey;column:id"`
	KBID      int64     `gorm:"column:kb_id"`
	UserID    int64     `gorm:"column:user_id"`
	Role      int16     `gorm:"column:role"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (KBMember) TableName() string { return "kb_members" }

// KBIcon 知识库自定义图标（一行一库）：
// data 非空=上传图片（256×256 PNG）；icon_key 非空=内置图标（前端按 key 渲染）。
type KBIcon struct {
	KBID      int64     `gorm:"primaryKey;column:kb_id"`
	Data      []byte    `gorm:"column:data"`
	IconKey   string    `gorm:"column:icon_key;size:50"`
	Color     string    `gorm:"column:color;size:20"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

func (KBIcon) TableName() string { return "kb_icons" }
