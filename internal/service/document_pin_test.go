package service_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
	"woodpecker/internal/service"
	"woodpecker/internal/testutil"
)

// ---- G1 入门清单：文档置顶（md/功能缺口实施方案.md §1）----

// TestSetPinnedToggle 置顶切换：状态落库、幂等、审计 document.pin。
func TestSetPinnedToggle(t *testing.T) {
	env := testutil.NewTestEnv(t, nil)
	base := testutil.NewFakeDocs()
	svc := service.NewDocumentService(base, env.Settings, &testutil.FakeCipher{}, &testutil.FakeQueue{}, env.AuditSvc)
	ctx := context.Background()

	doc := base.SeedDoc(1, model.DocTypeUpload, model.DocStatusReady)
	require.False(t, base.DocByID(doc.ID).Pinned, "默认不置顶")

	// 置顶：状态落库 + 审计一次
	require.NoError(t, svc.SetPinned(ctx, 1, 1, doc.ID, true, ""))
	require.True(t, base.DocByID(doc.ID).Pinned)
	assert.Equal(t, 1, env.Audit.CountAction("document.pin"))

	// 幂等：同值再设不再记审计
	require.NoError(t, svc.SetPinned(ctx, 1, 1, doc.ID, true, ""))
	assert.Equal(t, 1, env.Audit.CountAction("document.pin"))

	// 取消置顶
	require.NoError(t, svc.SetPinned(ctx, 1, 1, doc.ID, false, ""))
	require.False(t, base.DocByID(doc.ID).Pinned)
	assert.Equal(t, 2, env.Audit.CountAction("document.pin"))
}

// TestSetPinnedNotFound 文档不存在 / 属库不符 → 404（getOwned 语义）。
func TestSetPinnedNotFound(t *testing.T) {
	env := testutil.NewTestEnv(t, nil)
	base := testutil.NewFakeDocs()
	svc := service.NewDocumentService(base, env.Settings, &testutil.FakeCipher{}, &testutil.FakeQueue{}, env.AuditSvc)
	ctx := context.Background()

	doc := base.SeedDoc(1, model.DocTypeUpload, model.DocStatusReady)
	err := svc.SetPinned(ctx, 1, 2, doc.ID, true, "")
	require.Error(t, err, "跨库置顶按 404 拒绝")
}
