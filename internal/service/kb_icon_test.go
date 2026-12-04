package service_test

import (
	"bytes"
	"context"
	"image"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
	"woodpecker/internal/repo"
	"woodpecker/internal/service"
	"woodpecker/internal/testutil"
)

type fakeKBIcons struct {
	data map[int64]*model.KBIcon
}

func newFakeKBIcons() *fakeKBIcons {
	return &fakeKBIcons{data: map[int64]*model.KBIcon{}}
}

func (f *fakeKBIcons) UpsertUpload(_ context.Context, kbID int64, data []byte) error {
	f.data[kbID] = &model.KBIcon{KBID: kbID, Data: data, UpdatedAt: time.Now()}
	return nil
}

func (f *fakeKBIcons) UpsertBuiltin(_ context.Context, kbID int64, iconKey, color string) error {
	f.data[kbID] = &model.KBIcon{KBID: kbID, IconKey: iconKey, Color: color, UpdatedAt: time.Now()}
	return nil
}

func (f *fakeKBIcons) Get(_ context.Context, kbID int64) (*model.KBIcon, error) {
	icon, ok := f.data[kbID]
	if !ok {
		return nil, repo.ErrNotFound
	}
	return icon, nil
}

func (f *fakeKBIcons) Delete(_ context.Context, kbID int64) error {
	delete(f.data, kbID)
	return nil
}

func TestKBIconLifecycle(t *testing.T) {
	env := testutil.NewTestEnv(t, nil)
	kbs := testutil.NewFakeKBs()
	kb := &model.KnowledgeBase{Name: "图标库"}
	require.NoError(t, kbs.Create(context.Background(), kb))
	icons := newFakeKBIcons()
	svc := service.NewKBIconService(kbs, icons, env.AuditSvc)

	// 未设置 → NOT_FOUND
	_, err := svc.Get(context.Background(), kb.ID)
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)

	// 非图片 → VALIDATION_FAILED
	err = svc.Upload(context.Background(), 1, kb.ID, []byte("not an image"), "ip")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)

	// 超过 1MB → DOC_001
	err = svc.Upload(context.Background(), 1, kb.ID, make([]byte, service.KBIconMaxBytes+1), "ip")
	assert.Equal(t, service.CodeDocRepoTooLarge, svcErr(t, err).Code)

	// 合法 PNG → 规范化 256×256
	require.NoError(t, svc.Upload(context.Background(), 1, kb.ID, pngBytes(300, 500), "ip"))
	icon, err := svc.Get(context.Background(), kb.ID)
	require.NoError(t, err)
	cfg, format, err := image.DecodeConfig(bytes.NewReader(icon.Data))
	require.NoError(t, err)
	assert.Equal(t, "png", format)
	assert.Equal(t, 256, cfg.Width)
	assert.Equal(t, 256, cfg.Height)
	assert.Equal(t, 1, env.Audit.CountAction("kb.update_icon"))

	// 内置图标：合法 key/颜色
	require.NoError(t, svc.SetBuiltin(context.Background(), 1, kb.ID, "database", "#2563eb", "ip"))
	icon, err = svc.Get(context.Background(), kb.ID)
	require.NoError(t, err)
	assert.Equal(t, "database", icon.IconKey)
	assert.Equal(t, "#2563eb", icon.Color)
	assert.Empty(t, icon.Data, "切换内置图标后清空上传内容")

	// 非法 key / 颜色
	err = svc.SetBuiltin(context.Background(), 1, kb.ID, "not-exist", "#2563eb", "ip")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	err = svc.SetBuiltin(context.Background(), 1, kb.ID, "database", "blue", "ip")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)

	// 移除 → 再次读取 NOT_FOUND
	require.NoError(t, svc.Remove(context.Background(), 1, kb.ID, "ip"))
	_, err = svc.Get(context.Background(), kb.ID)
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)
	assert.Equal(t, 1, env.Audit.CountAction("kb.remove_icon"))
}

func TestKBIconUnknownKB(t *testing.T) {
	env := testutil.NewTestEnv(t, nil)
	svc := service.NewKBIconService(testutil.NewFakeKBs(), newFakeKBIcons(), env.AuditSvc)
	err := svc.Upload(context.Background(), 1, 999, pngBytes(10, 10), "ip")
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)
}
