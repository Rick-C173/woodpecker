package service

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"woodpecker/internal/model"
)

// NotificationStore 通知存储（repo.NotificationRepo 满足）。
type NotificationStore interface {
	Create(ctx context.Context, n *model.Notification) error
	List(ctx context.Context, userID int64, limit int, unreadOnly bool) ([]model.Notification, error)
	UnreadCount(ctx context.Context, userID int64) (int64, error)
	MarkRead(ctx context.Context, id, userID int64) error
	MarkAllRead(ctx context.Context, userID int64) error
}

// NotificationItem 通知展示项。
type NotificationItem struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Body      string `json:"body,omitempty"`
	Link      string `json:"link,omitempty"`
	Read      bool   `json:"read"`
	CreatedAt string `json:"created_at"`
}

// NotificationList 通知列表 + 未读数。
type NotificationList struct {
	Items       []NotificationItem `json:"items"`
	UnreadCount int64              `json:"unread_count"`
}

// NotificationService 站内通知（P3）：写入为 best-effort，读取/已读按用户隔离。
type NotificationService struct {
	store NotificationStore
}

func NewNotificationService(store NotificationStore) *NotificationService {
	return &NotificationService{store: store}
}

// Notify 写入通知（失败仅记日志，不影响主流程）；userID<=0 或标题为空时忽略。
func (s *NotificationService) Notify(ctx context.Context, userID int64, typ, title, body, link string) {
	if s == nil || s.store == nil || userID <= 0 {
		return
	}
	title = truncateRunes(strings.TrimSpace(title), 255)
	if title == "" {
		return
	}
	n := &model.Notification{
		UserID: userID, Type: truncateRunes(typ, 64), Title: title, CreatedAt: time.Now(),
	}
	if body = truncateRunes(strings.TrimSpace(body), 2000); body != "" {
		n.Body = &body
	}
	if link = truncateRunes(strings.TrimSpace(link), 512); link != "" {
		n.Link = &link
	}
	if err := s.store.Create(ctx, n); err != nil {
		slog.Warn("通知写入失败（不影响主流程）", "user_id", userID, "type", typ, "err", err)
	}
}

// List 我的通知（新→旧）；unreadOnly=true 仅未读。
func (s *NotificationService) List(ctx context.Context, userID int64, limit int, unreadOnly bool) (*NotificationList, error) {
	rows, err := s.store.List(ctx, userID, limit, unreadOnly)
	if err != nil {
		return nil, err
	}
	unread, err := s.store.UnreadCount(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := &NotificationList{Items: make([]NotificationItem, 0, len(rows)), UnreadCount: unread}
	for _, n := range rows {
		item := NotificationItem{
			ID: n.ID, Type: n.Type, Title: n.Title, Read: n.ReadAt != nil,
			CreatedAt: n.CreatedAt.UTC().Format(time.RFC3339),
		}
		if n.Body != nil {
			item.Body = *n.Body
		}
		if n.Link != nil {
			item.Link = *n.Link
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// MarkRead 标记单条已读。
func (s *NotificationService) MarkRead(ctx context.Context, userID, id int64) error {
	if id <= 0 {
		return NewServiceError(CodeValidation, "通知 ID 非法")
	}
	return s.store.MarkRead(ctx, id, userID)
}

// MarkAllRead 全部已读。
func (s *NotificationService) MarkAllRead(ctx context.Context, userID int64) error {
	return s.store.MarkAllRead(ctx, userID)
}
