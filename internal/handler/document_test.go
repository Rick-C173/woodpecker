package handler_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
	"woodpecker/internal/netguard"
	"woodpecker/internal/service"
	"woodpecker/internal/testutil"
)

func docSetupHandler(t *testing.T) (*hEnv, *testutil.FakeDocRepo, *testutil.FakeQueue) {
	t.Helper()
	h := setup(t)
	return h, h.docDocs, h.docQueue
}

func TestDocAPIFlows(t *testing.T) {
	h, docs, queue := docSetupHandler(t)

	// 平台管理员（owner），同时需要调用用户管理接口准备成员夹具
	body := registerTenantAdminForTest(t, h)
	rootToken, _ := body["token"].(string)
	require.NotEmpty(t, rootToken)

	// 建库
	sc, body := post(t, h.ts, "/api/v1/kbs", rootToken, map[string]any{"name": "文档库"})
	require.Equal(t, 201, sc, body)
	kbID := int64(body["id"].(float64))

	// 编辑者与成员
	_, _ = post(t, h.ts, "/api/v1/admin/platform/users", rootToken, map[string]any{"username": "editor", "password": "editor-pass-1"})
	editorToken := loginReadyToken(t, h.ts, "editor", "editor-pass-1", "editor-pass-2")
	_, _ = post(t, h.ts, "/api/v1/admin/platform/users", rootToken, map[string]any{"username": "member", "password": "member-pass-1"})
	memberToken := loginReadyToken(t, h.ts, "member", "member-pass-1", "member-pass-2")
	sc, _ = post(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/members", rootToken, map[string]any{"user_id": 2, "role": "editor"})
	require.Equal(t, 201, sc)
	sc, _ = post(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/members", rootToken, map[string]any{"user_id": 3, "role": "member"})
	require.Equal(t, 201, sc)

	// 列表（成员可读）
	sc, body = get(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents", memberToken)
	assert.Equal(t, 200, sc)
	assert.InDelta(t, 0, body["total"], 0.001)

	// URL 接入（编辑者+）
	sc, body = post(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/url", editorToken, map[string]any{"url": "https://docs.example.com"})
	require.Equal(t, 201, sc, body)
	docID := int64(body["id"].(float64))
	assert.Equal(t, "pending", body["status"])
	assert.Len(t, queue.IDs, 1)

	// Git 接入（编辑者+；凭证不回显）
	sc, body = post(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/git", editorToken,
		map[string]any{"repo_url": "https://github.com/x/y.git", "git_ref": "main", "credential": "tok-1"})
	require.Equal(t, 201, sc, body)
	gitID := int64(body["id"].(float64))
	assert.NotContains(t, jsonOf(body), "tok-1")

	// 上传（编辑者+；不支持格式逐个报 DOC_002）
	sc, body = postMultipart(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/upload", editorToken,
		[]string{"readme.md", "photo.png"}, [][]byte{[]byte("# hi"), []byte("png")})
	require.Equal(t, 201, sc, body)
	items, _ := body["items"].([]any)
	assert.Len(t, items, 1)
	rejected, _ := body["rejected"].([]any)
	require.Len(t, rejected, 1)
	assert.Equal(t, "DOC_002", rejected[0].(map[string]any)["code"])

	// 校验失败：非法 URL / 空 repo_url
	sc, _ = post(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/url", editorToken, map[string]any{"url": "ftp://x"})
	assert.Equal(t, 422, sc)
	sc, _ = post(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/git", editorToken, map[string]any{})
	assert.Equal(t, 422, sc)
	sc, _ = post(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/git", editorToken, "not-json")
	assert.Equal(t, 422, sc)

	// 详情（成员可读）
	sc, body = get(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/"+i64(docID), memberToken)
	assert.Equal(t, 200, sc)
	assert.InDelta(t, float64(docID), body["id"], 0.001)

	// 不存在 / 跨库 → 404
	sc, _ = get(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/9999", memberToken)
	assert.Equal(t, 404, sc)
	sc, _ = get(t, h.ts, "/api/v1/kbs/abc/documents/"+i64(docID), rootToken)
	assert.Equal(t, 404, sc)

	// 状态流转（pending → ready 模拟）
	docs.FinishTasks(gitID) // 模拟接入任务已被 worker 消费
	readyDoc := docs.DocByID(gitID)
	readyDoc.Status = model.DocStatusReady
	require.NoError(t, docs.SaveDocument(t.Context(), readyDoc))

	// 重试（仅失败态）→ 422；同步（git 才行）→ 202；reindex（管理者+）
	sc, _ = post(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/"+i64(gitID)+"/retry", editorToken, nil)
	assert.Equal(t, 422, sc)
	sc, _ = post(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/"+i64(gitID)+"/sync", editorToken, nil)
	assert.Equal(t, 202, sc)
	docs.FinishTasks(gitID) // 模拟同步任务已消费
	// sync 后文档复位为 pending：模拟 worker 完成 → ready
	syncedDoc := docs.DocByID(gitID)
	syncedDoc.Status = model.DocStatusReady
	require.NoError(t, docs.SaveDocument(t.Context(), syncedDoc))
	sc, _ = post(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/"+i64(gitID)+"/reindex", editorToken, nil)
	assert.Equal(t, 403, sc, "reindex 需要管理者（R6）")
	sc, _ = post(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/"+i64(gitID)+"/reindex", rootToken, nil)
	assert.Equal(t, 202, sc)

	// 成员（只读）→ 403
	sc, _ = post(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/url", memberToken, map[string]any{"url": "https://x.com"})
	assert.Equal(t, 403, sc)
	// 非成员（不可见）→ 404
	_, _ = post(t, h.ts, "/api/v1/admin/platform/users", rootToken, map[string]any{"username": "outsider", "password": "outside-pass-1"})
	outToken := loginReadyToken(t, h.ts, "outsider", "outside-pass-1", "outside-pass-2")
	sc, _ = get(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents", outToken)
	assert.Equal(t, 404, sc)

	// 删除（管理者+）
	sc, _ = del(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/"+i64(docID), editorToken)
	assert.Equal(t, 403, sc, "删除需要管理者（R6）")
	sc, _ = del(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/"+i64(docID), rootToken)
	assert.Equal(t, 200, sc)
	sc, _ = get(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/"+i64(docID), rootToken)
	assert.Equal(t, 404, sc)
}

// TestDocCreateBlockedTarget 出站策略拒绝的地址在接入时即返回 422（VALIDATION_FAILED），
// 不产生文档与任务，错误文案说明放行方式（防 SSRF）。
func TestDocCreateBlockedTarget(t *testing.T) {
	h, token, kbID := newChatEnv(t)
	h.docSvc.SetFetchChecker(netguard.DefaultPolicy()) // 未配置 FETCH_ALLOW_CIDRS 时的生产策略

	cases := []struct {
		path    string
		payload map[string]any
	}{
		{"url", map[string]any{"url": "http://169.254.169.254/latest/meta-data/"}},
		{"url", map[string]any{"url": "http://127.0.0.1:8080/api/v1/metrics"}},
		{"url", map[string]any{"url": "http://user:pass@8.8.8.8/"}},
		{"git", map[string]any{"repo_url": "http://10.0.0.5/git/o/r.git"}},
		{"git", map[string]any{"repo_url": "git@192.168.1.10:o/r.git"}},
	}
	for _, c := range cases {
		sc, body := post(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/"+c.path, token, c.payload)
		require.Equal(t, 422, sc, c.payload)
		assert.Equal(t, service.CodeValidation, jcode(t, body), c.payload)
		if c.payload["url"] != "http://user:pass@8.8.8.8/" {
			assert.Contains(t, body["message"], "FETCH_ALLOW_CIDRS", c.payload)
		}
	}
	assert.Empty(t, h.docQueue.IDs, "被拒绝的地址不入队")
	n, err := h.docDocs.CountByKB(t.Context(), kbID)
	require.NoError(t, err)
	assert.Zero(t, n, "被拒绝的地址不产生文档")
}

func TestDocUploadMultipartValidation(t *testing.T) {
	h, _, _ := docSetupHandler(t)
	_, body := post(t, h.ts, "/api/v1/auth/register", "", map[string]any{"username": "root", "password": "password8"})
	rootToken, _ := body["token"].(string)
	_, kbBody := post(t, h.ts, "/api/v1/kbs", rootToken, map[string]any{"name": "上传库"})
	kbID := int64(kbBody["id"].(float64))

	// 缺 files[] → 422
	sc, _ := post(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/documents/upload", rootToken, nil)
	assert.Equal(t, 422, sc)
}

// TestDocGitCredentialContract credential 契约（审计 P1-12）：
// 新契约为 {"kind","secret"} 对象并保留 kind 落库；裸字符串按 kind=token 向后兼容；
// 非法 kind / 空 secret / 非 PEM 的 ssh 私钥 → 422 VALIDATION_FAILED。
func TestDocGitCredentialContract(t *testing.T) {
	h, docs, _ := docSetupHandler(t)
	_, body := post(t, h.ts, "/api/v1/auth/register", "", map[string]any{"username": "root", "password": "password8"})
	rootToken, _ := body["token"].(string)
	sc, body := post(t, h.ts, "/api/v1/kbs", rootToken, map[string]any{"name": "凭证库"})
	require.Equal(t, 201, sc, body)
	kbID := int64(body["id"].(float64))
	path := "/api/v1/kbs/" + i64(kbID) + "/documents/git"

	// 对象契约：kind 保留到密文载荷
	sc, body = post(t, h.ts, path, rootToken, map[string]any{
		"repo_url":   "https://github.com/x/y.git",
		"credential": map[string]any{"kind": "token", "secret": "ghp_obj"},
	})
	require.Equal(t, 201, sc, body)
	gitID := int64(body["id"].(float64))
	assert.NotContains(t, jsonOf(body), "ghp_obj", "凭证不回显")
	stored := docs.DocByID(gitID)
	require.NotNil(t, stored)
	assert.Equal(t, `enc:{"kind":"token","secret":"ghp_obj"}`, string(stored.CredentialEnc),
		"落库载荷必须是 {kind,secret} JSON，kind 不再丢失")

	// 向后兼容：裸字符串 → kind=token
	sc, body = post(t, h.ts, path, rootToken, map[string]any{
		"repo_url": "https://github.com/x/z.git", "credential": "ghp_legacy",
	})
	require.Equal(t, 201, sc, body)
	legacy := docs.DocByID(int64(body["id"].(float64)))
	require.NotNil(t, legacy)
	assert.Equal(t, `enc:{"kind":"token","secret":"ghp_legacy"}`, string(legacy.CredentialEnc),
		"裸字符串应按 kind=token 兼容")

	// ssh + PEM 私钥 → 201（此处只校验契约，私钥在 worker 拉取时才真正使用）
	sc, body = post(t, h.ts, path, rootToken, map[string]any{
		"repo_url":   "git@github.com:x/w.git",
		"credential": map[string]any{"kind": "ssh", "secret": "-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n-----END OPENSSH PRIVATE KEY-----"},
	})
	require.Equal(t, 201, sc, body)

	// 非法 kind → 422
	sc, body = post(t, h.ts, path, rootToken, map[string]any{
		"repo_url": "https://github.com/x/y.git", "credential": map[string]any{"kind": "basic", "secret": "x"},
	})
	assert.Equal(t, 422, sc)
	assert.Equal(t, "VALIDATION_FAILED", jcode(t, body))

	// 空 secret → 422
	sc, body = post(t, h.ts, path, rootToken, map[string]any{
		"repo_url": "https://github.com/x/y.git", "credential": map[string]any{"kind": "token", "secret": ""},
	})
	assert.Equal(t, 422, sc)
	assert.Equal(t, "VALIDATION_FAILED", jcode(t, body))

	// ssh 但 secret 不是 PEM → 422
	sc, body = post(t, h.ts, path, rootToken, map[string]any{
		"repo_url": "git@github.com:x/y.git", "credential": map[string]any{"kind": "ssh", "secret": "not-a-private-key"},
	})
	assert.Equal(t, 422, sc)
	assert.Equal(t, "VALIDATION_FAILED", jcode(t, body))

	// credential 非法类型（数字）→ 422
	sc, _ = post(t, h.ts, path, rootToken, map[string]any{
		"repo_url": "https://github.com/x/y.git", "credential": 123,
	})
	assert.Equal(t, 422, sc)
}
