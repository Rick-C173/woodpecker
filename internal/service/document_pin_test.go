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

// staleSnapshotDocRepo 让 GetDocumentByID 始终返回 worker 提交前的旧快照，
// 复现「请求读到旧行 → worker 写入终态 → 请求才 Save」的竞态窗口。
type staleSnapshotDocRepo struct {
	*testutil.FakeDocRepo
	stale *model.Document
}

func (r *staleSnapshotDocRepo) GetDocumentByID(ctx context.Context, id int64) (*model.Document, error) {
	if r.stale != nil && r.stale.ID == id {
		cp := *r.stale
		return &cp, nil
	}
	return r.FakeDocRepo.GetDocumentByID(ctx, id)
}

// TestMetadataTogglesPreserveWorkerFields 置顶/自动同步/轮换 secret 只更新自身列，
// 不能用请求开始时的整行快照 Save，否则会覆盖 worker 刚写入的 status/error/last_commit。
func TestMetadataTogglesPreserveWorkerFields(t *testing.T) {
	base := testutil.NewFakeDocs()
	env := testutil.NewTestEnv(t, nil)
	docs := &staleSnapshotDocRepo{FakeDocRepo: base}
	svc := service.NewDocumentService(docs, env.Settings, &testutil.FakeCipher{}, &testutil.FakeQueue{}, env.AuditSvc)
	ctx := context.Background()
	doc := base.SeedDoc(1, model.DocTypeGit, model.DocStatusProcessing)
	stale, err := base.GetDocumentByID(ctx, doc.ID)
	require.NoError(t, err)
	docs.stale = stale

	// worker 在请求读取旧快照之后提交终态与 commit。
	errMsg := "worker 写入的失败原因"
	commit := "0123456789abcdef0123456789abcdef01234567"
	doc.Status = model.DocStatusFailed
	doc.Error = &errMsg
	doc.LastCommit = &commit
	require.NoError(t, base.SaveDocument(ctx, doc))

	require.NoError(t, svc.SetPinned(ctx, 1, 1, doc.ID, true, ""))
	require.NoError(t, svc.SetAutoSync(ctx, 1, 1, doc.ID, true, ""))
	_, err = svc.RotateWebhookSecret(ctx, 1, 1, doc.ID, "")
	require.NoError(t, err)

	after := base.DocByID(doc.ID)
	assert.Equal(t, model.DocStatusFailed, after.Status, "旧快照不得把 failed 写回 processing")
	require.NotNil(t, after.Error)
	assert.Equal(t, errMsg, *after.Error)
	require.NotNil(t, after.LastCommit)
	assert.Equal(t, commit, *after.LastCommit)
	assert.True(t, after.Pinned)
	assert.True(t, after.AutoSync)
	assert.NotEmpty(t, after.WebhookSecret)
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
