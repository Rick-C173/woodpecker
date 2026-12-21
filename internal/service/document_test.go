package service_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/httpx"
	"woodpecker/internal/model"
	"woodpecker/internal/netguard"
	"woodpecker/internal/service"
	"woodpecker/internal/testutil"
)

type docEnv struct {
	docs   *testutil.FakeDocRepo
	queue  *testutil.FakeQueue
	svc    *service.DocumentService
	audit  *testutil.FakeAuditRepo
	upload string
}

func newDocEnv(t *testing.T) *docEnv {
	t.Helper()
	env := testutil.NewTestEnv(t, nil)
	docs := testutil.NewFakeDocs()
	queue := &testutil.FakeQueue{}
	svc := service.NewDocumentService(docs, env.Settings, &testutil.FakeCipher{}, queue, env.AuditSvc)
	dir := t.TempDir()
	svc.SetUploadDir(dir)
	// 用例里的仓库/网页地址多为占位值：放行出站校验，避免触发真实 DNS 解析。
	// 出站策略本身见 TestDocCreateBlocksNonPublicTargets。
	svc.SetFetchChecker(testutil.AllowAllTargets{})
	return &docEnv{docs: docs, queue: queue, svc: svc, audit: env.Audit, upload: dir}
}

func TestDocCreateGit(t *testing.T) {
	e := newDocEnv(t)
	ctx := context.Background()

	token := service.GitCredential{Kind: service.CredentialKindToken, Secret: "gh-token"}
	item, err := e.svc.CreateGit(ctx, 1, 10, "https://github.com/x/y.git", "main", token, []string{"*.tmp"}, "ip")
	require.NoError(t, err)
	assert.Equal(t, "git", item.Type)
	assert.Equal(t, "pending", item.Status)
	assert.Len(t, e.queue.IDs, 1, "任务已入队")
	assert.Equal(t, 1, e.audit.CountAction("document.create"))

	stored := e.docs.DocByID(item.ID)
	require.NotNil(t, stored)
	// 凭证按契约 {kind,secret} 序列化后加密落库（审计 P1-12：kind 不再丢失）
	assert.Equal(t, `enc:{"kind":"token","secret":"gh-token"}`, string(stored.CredentialEnc), "凭证加密落库且保留 kind")
	assert.Equal(t, model.StringArray{"*.tmp"}, stored.IgnoreRules)

	// 校验分支
	_, err = e.svc.CreateGit(ctx, 1, 10, "", "", service.GitCredential{}, nil, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	_, err = e.svc.CreateGit(ctx, 1, 10, "ftp://x", "", service.GitCredential{}, nil, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)

	// 凭证校验（审计 P1-12）：kind 非法 / ssh 非 PEM / secret 超长 → 422
	_, err = e.svc.CreateGit(ctx, 1, 10, "https://x/y.git", "", service.GitCredential{Kind: "basic", Secret: "s"}, nil, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	_, err = e.svc.CreateGit(ctx, 1, 10, "git@x:y.git", "", service.GitCredential{Kind: service.CredentialKindSSH, Secret: "not-a-key"}, nil, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	_, err = e.svc.CreateGit(ctx, 1, 10, "https://x/y.git", "", service.GitCredential{Kind: service.CredentialKindToken, Secret: strings.Repeat("t", 4097)}, nil, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)

	// ssh:// 前缀被放行（P1-11：SSH 传输层）
	item, err = e.svc.CreateGit(ctx, 1, 10, "ssh://git@git.internal/o/r.git", "", service.GitCredential{}, nil, "")
	require.NoError(t, err, "ssh:// 地址应被接受")
	assert.NotEmpty(t, item.ID)

	// 无 secret 视为匿名：不落凭据
	anon := e.docs.DocByID(item.ID)
	require.NotNil(t, anon)
	assert.Empty(t, anon.CredentialEnc, "匿名接入不应写入 credential_enc")
}

func TestDocCreateUploadAndURL(t *testing.T) {
	e := newDocEnv(t)
	ctx := context.Background()

	files := []service.UploadFile{
		{Filename: "README.md", Content: []byte("# 说明")},
		{Filename: "main.go", Content: []byte("package main")},
		{Filename: "image.png", Content: []byte("png")},
		{Filename: "big.md", Content: make([]byte, 6<<20)},
	}
	items, rejected, err := e.svc.CreateUpload(ctx, 1, 10, files, "ip")
	require.NoError(t, err)
	assert.Len(t, items, 2, "支持格式落库")
	require.Len(t, rejected, 2, "png→DOC_002、超限→DOC_001")
	assert.Equal(t, httpx.CodeDocFormatNoSupport, rejected[0].Code)
	assert.Equal(t, service.CodeDocRepoTooLarge, rejected[1].Code)

	// 文件已落地
	content, rerr := os.ReadFile(filepath.Join(e.upload, "10", strconv.FormatInt(items[0].ID, 10), "README.md"))
	require.NoError(t, rerr)
	assert.Equal(t, "# 说明", string(content))

	// URL
	item, err := e.svc.CreateURL(ctx, 1, 10, "https://docs.example.com/guide", "")
	require.NoError(t, err)
	assert.Equal(t, "url", item.Type)
	_, err = e.svc.CreateURL(ctx, 1, 10, "ftp://x", "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)

	// 空上传
	_, _, err = e.svc.CreateUpload(ctx, 1, 10, nil, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
}

func TestDocKBCapacity(t *testing.T) {
	e := newDocEnv(t)
	ctx := context.Background()
	for i := 0; i < 1000; i++ {
		e.docs.SeedDoc(10, model.DocTypeUpload, model.DocStatusReady)
	}
	_, err := e.svc.CreateURL(ctx, 1, 10, "https://x.com", "")
	assert.Equal(t, service.CodeDocRepoTooLarge, svcErr(t, err).Code, "R2：库文档数上限 1000")
}

// TestDocCreateBlocksNonPublicTargets 创建任务前拦截非公网目标（防 SSRF）：
// 回环、云元数据地址默认拒绝且不产生文档与任务；管理员放行网段后内网地址可以接入。
func TestDocCreateBlocksNonPublicTargets(t *testing.T) {
	e := newDocEnv(t)
	ctx := context.Background()
	e.svc.SetFetchChecker(netguard.DefaultPolicy()) // 恢复默认策略：仅公网地址

	cases := []struct {
		name   string
		create func() (*service.DocumentItem, error)
	}{
		{"网页回环", func() (*service.DocumentItem, error) {
			return e.svc.CreateURL(ctx, 1, 10, "http://127.0.0.1:8080/api/v1/metrics", "")
		}},
		{"网页云元数据", func() (*service.DocumentItem, error) {
			return e.svc.CreateURL(ctx, 1, 10, "http://169.254.169.254/latest/meta-data/", "")
		}},
		{"网页 localhost", func() (*service.DocumentItem, error) {
			return e.svc.CreateURL(ctx, 1, 10, "http://localhost:8080/admin", "")
		}},
		{"仓库回环 https", func() (*service.DocumentItem, error) {
			return e.svc.CreateGit(ctx, 1, 10, "https://127.0.0.1:1/o/r.git", "", service.GitCredential{}, nil, "")
		}},
		{"仓库回环 scp 形式", func() (*service.DocumentItem, error) {
			return e.svc.CreateGit(ctx, 1, 10, "git@127.0.0.1:o/r.git", "", service.GitCredential{}, nil, "")
		}},
		{"仓库云元数据 ssh", func() (*service.DocumentItem, error) {
			return e.svc.CreateGit(ctx, 1, 10, "ssh://git@169.254.169.254/o/r.git", "", service.GitCredential{}, nil, "")
		}},
	}
	for _, c := range cases {
		_, err := c.create()
		se := svcErr(t, err)
		assert.Equal(t, service.CodeValidation, se.Code, c.name)
		assert.Contains(t, se.Message, "地址不允许访问", c.name)
		assert.Contains(t, se.Message, "FETCH_ALLOW_CIDRS", c.name)
	}
	assert.Empty(t, e.queue.IDs, "被拒绝的地址不产生任务")
	n, err := e.docs.CountByKB(ctx, 10)
	require.NoError(t, err)
	assert.Zero(t, n, "被拒绝的地址不产生文档")

	// 网页地址不允许携带用户名密码（凭证不该出现在 URL 里）
	_, err = e.svc.CreateURL(ctx, 1, 10, "http://user:pass@8.8.8.8/", "")
	assert.Contains(t, svcErr(t, err).Message, "用户名或密码")

	// 管理员放行内网网段后，网段内的地址可以接入；链路本地没有放行口子
	intranet, err := netguard.NewPolicy("10.0.0.0/8,127.0.0.0/8")
	require.NoError(t, err)
	e.svc.SetFetchPolicy(intranet)
	_, err = e.svc.CreateURL(ctx, 1, 10, "http://10.1.2.3/docs", "")
	require.NoError(t, err, "放行网段内的地址可以接入")
	_, err = e.svc.CreateURL(ctx, 1, 10, "http://127.0.0.1:8080/", "")
	require.NoError(t, err, "回环地址可由管理员显式放行")
	_, err = e.svc.CreateURL(ctx, 1, 10, "http://169.254.169.254/latest/meta-data/", "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code, "链路本地地址即使写进放行清单也拒绝")
	metadata, err := netguard.NewPolicy("169.254.169.254/32")
	require.NoError(t, err)
	e.svc.SetFetchPolicy(metadata)
	_, err = e.svc.CreateURL(ctx, 1, 10, "http://169.254.169.254/latest/meta-data/", "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
}

func TestDocListGetDelete(t *testing.T) {
	e := newDocEnv(t)
	ctx := context.Background()
	d1 := e.docs.SeedDoc(10, model.DocTypeGit, model.DocStatusReady)
	e.docs.SeedDoc(11, model.DocTypeGit, model.DocStatusReady) // 其他库

	items, total, err := e.svc.List(ctx, 10, 0, 0, 0, 1, 20)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	assert.Len(t, items, 1)
	assert.True(t, items[0].CanSync, "git 就绪可同步")
	assert.True(t, items[0].CanReindex)

	// 类型过滤
	_, total, err = e.svc.List(ctx, 10, 0, model.DocTypeUpload, 0, 1, 20)
	require.NoError(t, err)
	assert.Equal(t, int64(0), total)

	// 详情（跨库 → 404）
	_, err = e.svc.Get(ctx, 11, d1.ID, 0)
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)
	_, err = e.svc.Get(ctx, 10, 9999, 0)
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)
	detail, err := e.svc.Get(ctx, 10, d1.ID, 0)
	require.NoError(t, err)
	assert.Equal(t, d1.ID, detail.ID)

	// D7：can_* 同时按角色与状态收敛（同一份列表/详情数据）
	for _, tc := range []struct {
		role                int16
		canSync, canReindex bool
	}{
		{role: model.KBRoleMember, canSync: false, canReindex: false},
		{role: model.KBRoleEditor, canSync: true, canReindex: false},
		{role: model.KBRoleOwner, canSync: true, canReindex: true},
	} {
		role := tc.role
		items, _, lerr := e.svc.List(ctx, 10, role, 0, 0, 1, 20)
		require.NoError(t, lerr)
		require.Len(t, items, 1)
		assert.Equal(t, tc.canSync, items[0].CanSync, "role=%d canSync", role)
		assert.Equal(t, tc.canReindex, items[0].CanReindex, "role=%d canReindex", role)
		got, gerr := e.svc.Get(ctx, 10, d1.ID, role)
		require.NoError(t, gerr)
		assert.Equal(t, tc.canSync, got.CanSync)
		assert.Equal(t, tc.canReindex, got.CanReindex)
	}

	// 删除
	require.NoError(t, e.svc.Delete(ctx, 1, 10, d1.ID, "ip"))
	assert.Equal(t, 1, e.audit.CountAction("document.delete"))
	err = e.svc.Delete(ctx, 1, 10, d1.ID, "")
	assert.Equal(t, service.CodeNotFound, svcErr(t, err).Code)
}

// TestReindexAllEnqueuesReadyDocs 三期：全库重建索引只入队本库 ready 文档。
func TestReindexAllEnqueuesReadyDocs(t *testing.T) {
	e := newDocEnv(t)
	ctx := context.Background()
	e.docs.SeedDoc(10, model.DocTypeGit, model.DocStatusReady)
	e.docs.SeedDoc(10, model.DocTypeUpload, model.DocStatusReady)
	e.docs.SeedDoc(10, model.DocTypeGit, model.DocStatusFailed)
	e.docs.SeedDoc(11, model.DocTypeGit, model.DocStatusReady) // 其他库

	n, err := e.svc.ReindexAll(ctx, 1, 10, "ip")
	require.NoError(t, err)
	assert.Equal(t, 2, n, "仅本库 ready 文档入队")
	assert.Len(t, e.queue.IDs, 2)
	assert.Equal(t, 1, e.audit.CountAction("kb.reindex_all"))
}

func TestDocRetryReindexSyncGuards(t *testing.T) {
	e := newDocEnv(t)
	ctx := context.Background()

	// Retry：仅失败态
	ready := e.docs.SeedDoc(10, model.DocTypeGit, model.DocStatusReady)
	err := e.svc.Retry(ctx, 1, 10, ready.ID, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	failed := e.docs.SeedDoc(10, model.DocTypeGit, model.DocStatusFailed)
	require.NoError(t, e.svc.Retry(ctx, 1, 10, failed.ID, "ip"))
	assert.Equal(t, 1, e.audit.CountAction("document.retry"))
	require.Len(t, e.queue.IDs, 1)

	// Reindex：仅就绪态（独立文档避免 409）
	err = e.svc.Reindex(ctx, 1, 10, failed.ID, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	reindex := e.docs.SeedDoc(10, model.DocTypeGit, model.DocStatusReady)
	require.NoError(t, e.svc.Reindex(ctx, 1, 10, reindex.ID, "ip"))
	assert.Equal(t, 1, e.audit.CountAction("document.reindex"))

	// Sync：仅 git 类型（独立文档）
	upload := e.docs.SeedDoc(10, model.DocTypeUpload, model.DocStatusReady)
	err = e.svc.Sync(ctx, 1, 10, upload.ID, "")
	assert.Equal(t, service.CodeValidation, svcErr(t, err).Code)
	syncDoc := e.docs.SeedDoc(10, model.DocTypeGit, model.DocStatusReady)
	require.NoError(t, e.svc.Sync(ctx, 1, 10, syncDoc.ID, "ip"))
	assert.Equal(t, 1, e.audit.CountAction("document.sync"))

	// 幂等：存在运行中任务 → 409 DOC_TASK_RUNNING
	e.queue.IDs = nil
	running := e.docs.SeedDoc(10, model.DocTypeGit, model.DocStatusFailed)
	e.docs.SeedTask(running.ID, model.TaskTypeFull)
	err = e.svc.Retry(ctx, 1, 10, running.ID, "")
	assert.Equal(t, service.CodeDocTaskRunning, svcErr(t, err).Code)
	assert.Empty(t, e.queue.IDs, "409 时不再入队")
}

func TestDocRepoErrorPaths(t *testing.T) {
	e := newDocEnv(t)
	ctx := context.Background()
	boom := errors.New("db down")

	e.docs.ErrOnCount = boom
	_, err := e.svc.CreateURL(ctx, 1, 10, "https://x.com", "")
	require.ErrorIs(t, err, boom)
	e.docs.ErrOnCount = nil

	e.docs.ErrOnCreateDoc = boom
	_, err = e.svc.CreateGit(ctx, 1, 10, "https://x/y.git", "", service.GitCredential{}, nil, "")
	require.ErrorIs(t, err, boom)
	e.docs.ErrOnCreateDoc = nil

	e.docs.ErrOnCreateTask = boom
	_, err = e.svc.CreateURL(ctx, 1, 10, "https://x.com", "")
	require.ErrorIs(t, err, boom)
	e.docs.ErrOnCreateTask = nil

	e.docs.ErrOnList = boom
	_, _, err = e.svc.List(ctx, 10, 0, 0, 0, 1, 20)
	require.ErrorIs(t, err, boom)
	e.docs.ErrOnList = nil

	e.docs.ErrOnHistory = boom
	d := e.docs.SeedDoc(10, model.DocTypeGit, model.DocStatusReady)
	_, err = e.svc.Get(ctx, 10, d.ID, 0)
	require.ErrorIs(t, err, boom)
}

func TestDocFilesLazyPage(t *testing.T) {
	e := newDocEnv(t)
	ctx := context.Background()
	d := e.docs.SeedDoc(10, model.DocTypeGit, model.DocStatusReady)
	for _, p := range []string{"README.md", "src/main.go", "src/a/b.go", "docs/x.md"} {
		require.NoError(t, e.docs.UpsertFile(ctx, &model.DocumentFile{
			DocumentID: d.ID, Path: p, Status: model.FileStatusIndexed,
		}))
	}

	root, err := e.svc.ListFilesPage(ctx, 10, d.ID, "", "", 1, 200)
	require.NoError(t, err)
	require.Len(t, root.Dirs, 2, "直接子目录 docs/src")
	assert.Equal(t, "docs", root.Dirs[0].Name)
	assert.Equal(t, 1, root.Dirs[0].FileCount)
	assert.Equal(t, "src", root.Dirs[1].Name)
	assert.Equal(t, 2, root.Dirs[1].FileCount, "递归文件数")
	require.Len(t, root.Files, 1)
	assert.Equal(t, "README.md", root.Files[0].Path)

	src, err := e.svc.ListFilesPage(ctx, 10, d.ID, "src", "", 1, 200)
	require.NoError(t, err)
	require.Len(t, src.Dirs, 1)
	assert.Equal(t, "a", src.Dirs[0].Name)
	require.Len(t, src.Files, 1)
	assert.Equal(t, "src/main.go", src.Files[0].Path)

	// 搜索模式：大小写不敏感、跨全部目录
	found, err := e.svc.ListFilesPage(ctx, 10, d.ID, "", "MAIN", 1, 200)
	require.NoError(t, err)
	assert.True(t, found.Search)
	assert.Equal(t, 1, found.TotalFiles)
	require.Len(t, found.Files, 1)
	assert.Equal(t, "src/main.go", found.Files[0].Path)
	assert.Empty(t, found.Dirs)
}

func TestDocDetailLazyThreshold(t *testing.T) {
	e := newDocEnv(t)
	ctx := context.Background()
	d := e.docs.SeedDoc(10, model.DocTypeGit, model.DocStatusReady)
	// 2001 个文件：根级 1 个 + 子目录 2000 个
	require.NoError(t, e.docs.UpsertFile(ctx, &model.DocumentFile{
		DocumentID: d.ID, Path: "README.md", Status: model.FileStatusIndexed,
	}))
	for i := 0; i < 2000; i++ {
		require.NoError(t, e.docs.UpsertFile(ctx, &model.DocumentFile{
			DocumentID: d.ID, Path: "src/f" + strconv.Itoa(i) + ".go", Status: model.FileStatusIndexed,
		}))
	}

	detail, err := e.svc.Get(ctx, 10, d.ID, 0)
	require.NoError(t, err)
	assert.True(t, detail.FilesLazy, "超过阈值进入懒加载")
	assert.Equal(t, 2001, detail.FilesTotal)
	require.Len(t, detail.Files, 1, "详情仅保留根级文件")
	assert.Equal(t, "README.md", detail.Files[0].Path)

	root, err := e.svc.ListFilesPage(ctx, 10, d.ID, "", "", 1, 200)
	require.NoError(t, err)
	assert.True(t, root.Lazy)
	assert.Equal(t, 1, root.TotalFiles, "根目录直接文件仅 README")
	require.Len(t, root.Dirs, 1)
	assert.Equal(t, 2000, root.Dirs[0].FileCount)
}
