package service_test

import (
	"context"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
	"woodpecker/internal/service"
)

type fakeNotificationStore struct {
	mu   sync.Mutex
	rows []model.Notification
	seq  int64
}

func (f *fakeNotificationStore) Create(_ context.Context, n *model.Notification) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	n.ID = f.seq
	f.rows = append(f.rows, *n)
	return nil
}

func (f *fakeNotificationStore) List(_ context.Context, userID int64, limit int, unreadOnly bool) ([]model.Notification, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]model.Notification, 0)
	for _, n := range f.rows {
		if n.UserID != userID {
			continue
		}
		if unreadOnly && n.ReadAt != nil {
			continue
		}
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeNotificationStore) UnreadCount(_ context.Context, userID int64) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var n int64
	for _, row := range f.rows {
		if row.UserID == userID && row.ReadAt == nil {
			n++
		}
	}
	return n, nil
}

func (f *fakeNotificationStore) MarkRead(_ context.Context, id, userID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.rows {
		if f.rows[i].ID == id && f.rows[i].UserID == userID && f.rows[i].ReadAt == nil {
			now := time.Now()
			f.rows[i].ReadAt = &now
		}
	}
	return nil
}

func (f *fakeNotificationStore) MarkAllRead(_ context.Context, userID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	for i := range f.rows {
		if f.rows[i].UserID == userID && f.rows[i].ReadAt == nil {
			f.rows[i].ReadAt = &now
		}
	}
	return nil
}

func TestNotificationServiceListAndRead(t *testing.T) {
	store := &fakeNotificationStore{}
	svc := service.NewNotificationService(store)
	ctx := context.Background()

	svc.Notify(ctx, 1, "invite.accepted", "邀请已接受", "alice 已加入", "/platform/users")
	svc.Notify(ctx, 1, "document.ready", "文档摄取完成", "README", "/kbs/1/documents/2")
	svc.Notify(ctx, 2, "other", "别人的通知", "", "")

	list, err := svc.List(ctx, 1, 20, false)
	require.NoError(t, err)
	assert.Equal(t, int64(2), list.UnreadCount)
	require.Len(t, list.Items, 2)
	assert.False(t, list.Items[0].Read)
	assert.Equal(t, "文档摄取完成", list.Items[0].Title, "新→旧")

	// 用户隔离
	other, err := svc.List(ctx, 2, 20, false)
	require.NoError(t, err)
	require.Len(t, other.Items, 1)
	assert.Equal(t, int64(1), other.UnreadCount)

	// 单条已读
	require.NoError(t, svc.MarkRead(ctx, 1, list.Items[1].ID))
	list, err = svc.List(ctx, 1, 20, false)
	require.NoError(t, err)
	assert.Equal(t, int64(1), list.UnreadCount)
	assert.True(t, list.Items[1].Read)

	// 仅未读
	unread, err := svc.List(ctx, 1, 20, true)
	require.NoError(t, err)
	require.Len(t, unread.Items, 1)

	// 全部已读
	require.NoError(t, svc.MarkAllRead(ctx, 1))
	list, err = svc.List(ctx, 1, 20, false)
	require.NoError(t, err)
	assert.Equal(t, int64(0), list.UnreadCount)
}

func TestNotificationServiceValidation(t *testing.T) {
	svc := service.NewNotificationService(&fakeNotificationStore{})
	ctx := context.Background()
	err := svc.MarkRead(ctx, 1, 0)
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)

	// 空用户/空标题不写
	svc.Notify(ctx, 0, "x", "y", "", "")
	svc.Notify(ctx, 1, "x", "   ", "", "")
	list, err := svc.List(ctx, 1, 20, false)
	require.NoError(t, err)
	assert.Empty(t, list.Items)
}
