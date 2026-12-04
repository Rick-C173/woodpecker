package model

import "time"

// Notification 站内通知（P3）：按用户隔离；read_at 为空表示未读。
type Notification struct {
	ID        int64      `gorm:"primaryKey;column:id"`
	UserID    int64      `gorm:"column:user_id"`
	Type      string     `gorm:"column:type;size:64"`
	Title     string     `gorm:"column:title;size:255"`
	Body      *string    `gorm:"column:body"`
	Link      *string    `gorm:"column:link;size:512"`
	ReadAt    *time.Time `gorm:"column:read_at"`
	CreatedAt time.Time  `gorm:"column:created_at"`
}

func (Notification) TableName() string { return "notifications" }
