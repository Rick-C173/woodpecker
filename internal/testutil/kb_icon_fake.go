package testutil

import (
	"context"
	"sync"
	"time"

	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// FakeKBIcons 知识库图标存储替身（内存实现）。
type FakeKBIcons struct {
	mu   sync.Mutex
	data map[int64]*model.KBIcon
}

func NewFakeKBIcons() *FakeKBIcons {
	return &FakeKBIcons{data: map[int64]*model.KBIcon{}}
}

func (f *FakeKBIcons) UpsertUpload(_ context.Context, kbID int64, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.data[kbID] = &model.KBIcon{KBID: kbID, Data: append([]byte(nil), data...), UpdatedAt: time.Now()}
	return nil
}

func (f *FakeKBIcons) UpsertBuiltin(_ context.Context, kbID int64, iconKey, color string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.data[kbID] = &model.KBIcon{KBID: kbID, IconKey: iconKey, Color: color, UpdatedAt: time.Now()}
	return nil
}

func (f *FakeKBIcons) Get(_ context.Context, kbID int64) (*model.KBIcon, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	icon, ok := f.data[kbID]
	if !ok {
		return nil, repo.ErrNotFound
	}
	cp := *icon
	cp.Data = append([]byte(nil), icon.Data...)
	return &cp, nil
}

func (f *FakeKBIcons) Delete(_ context.Context, kbID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.data, kbID)
	return nil
}
