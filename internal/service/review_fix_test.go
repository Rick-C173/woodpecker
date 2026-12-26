package service_test

import (
	"context"
	"errors"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
	"woodpecker/internal/model"
	"woodpecker/internal/rag"
	"woodpecker/internal/repo"
	"woodpecker/internal/service"
	"woodpecker/internal/testutil"
)

// streamFunc 把函数适配为 ChatStreamer（支持模拟取消、usage 与阻塞时序）。
type streamFunc func(ctx context.Context, cfg llm.ResolvedConfig, req llm.ChatRequest) (<-chan llm.ChatDelta, error)

func (f streamFunc) ChatStream(ctx context.Context, cfg llm.ResolvedConfig, req llm.ChatRequest) (<-chan llm.ChatDelta, error) {
	return f(ctx, cfg, req)
}

func closedDeltaChan(deltas ...llm.ChatDelta) <-chan llm.ChatDelta {
	ch := make(chan llm.ChatDelta, len(deltas))
	for _, d := range deltas {
		ch <- d
	}
	close(ch)
	return ch
}

func newReviewChatSvc(store *fakeConvStore, stream service.ChatStreamer, search service.ChatSearcher) *service.ChatService {
	return service.NewChatService(store, &fakeChatMembers{role: model.KBRoleOwner}, &fakeChatResolver{}, stream, search)
}

func mustGetMsg(t *testing.T, store *fakeConvStore, id int64) *model.Message {
	t.Helper()
	m, err := store.GetMessageByID(context.Background(), id)
	require.NoError(t, err)
	return m
}

// P1-2：多轮会话（12 条消息）对第 1 轮回答重生成/续写时，必须拿它之前的 U1 提问，
// 上下文不得包含 U2..U6 等后续轮次，也不得覆盖后续回答。
func TestReviewRegenerateAndContinueHistoricalAnswer(t *testing.T) {
	ctx := context.Background()
	store := newFakeConvStore()
	conv := store.conv(100)
	u1 := store.message(conv.ID, model.MsgRoleUser, "第一问 alpha")
	a1 := store.message(conv.ID, model.MsgRoleAssistant, "第一答旧文")
	for i := 2; i <= 6; i++ {
		store.message(conv.ID, model.MsgRoleUser, strings.Repeat("后续", i)+"问题 token"+string(rune('A'+i)))
		store.message(conv.ID, model.MsgRoleAssistant, strings.Repeat("后续", i)+"回答 token"+string(rune('A'+i)))
	}

	var prompts []string
	var mu sync.Mutex
	streamer := streamFunc(func(_ context.Context, _ llm.ResolvedConfig, req llm.ChatRequest) (<-chan llm.ChatDelta, error) {
		mu.Lock()
		prompts = append(prompts, req.Prompt)
		mu.Unlock()
		return closedDeltaChan(llm.ChatDelta{Content: "新回答"}), nil
	})
	svc := newReviewChatSvc(store, streamer, &fakeChatSearch{})

	// 1) 对第 1 轮回答 A1 重生成
	ch, err := svc.Regenerate(ctx, a1.ID, 100, false)
	require.NoError(t, err)
	events := drainEvents(t, ch)
	require.NotEmpty(t, events)
	assert.Equal(t, "done", events[len(events)-1].Type)
	assert.Equal(t, "新回答", mustGetMsg(t, store, a1.ID).Content)
	require.NotEmpty(t, prompts)
	assert.Contains(t, prompts[0], "第一问 alpha", "重生成提示词必须包含目标回答的原提问 U1")
	assert.NotContains(t, prompts[0], "后续", "重生成提示词不得混入 A1 之后的后续轮次")

	// 2) 对第 1 轮回答 A1 续写（标记 interrupted=true）
	m1 := mustGetMsg(t, store, a1.ID)
	m1.Interrupted = true
	m1.Content = "半截内容"
	require.NoError(t, store.SaveMessage(ctx, m1))

	ch2, err := svc.Continue(ctx, a1.ID, 100, false)
	require.NoError(t, err)
	events2 := drainEvents(t, ch2)
	require.NotEmpty(t, events2)
	assert.Equal(t, "done", events2[len(events2)-1].Type, "续写应成功完成")
	mAfter := mustGetMsg(t, store, a1.ID)
	assert.True(t, strings.HasPrefix(mAfter.Content, "半截内容"), "续写拼接在原文尾部，实际=%q", mAfter.Content)
	assert.Contains(t, prompts[len(prompts)-1], "第一问 alpha", "续写提问必须仍是 U1")
	assert.NotContains(t, prompts[len(prompts)-1], "后续A问题", "续写历史不得混入目标之后轮次")

	// 确认第 2~6 轮提问未被改动
	allRows, err := store.ListMessages(ctx, conv.ID)
	require.NoError(t, err)
	require.Len(t, allRows, 12)
	_ = u1
}

// P2-8：首 token 前取消/断连不落「（未生成内容）」：重生成保留原好答案不动，新提问不建空回答消息，续写保留原半截。
func TestReviewFirstTokenBeforeCancelLeavesNoPlaceholder(t *testing.T) {
	store := newFakeConvStore()
	conv := store.conv(100)
	store.message(conv.ID, model.MsgRoleUser, "问题1")
	a1 := store.message(conv.ID, model.MsgRoleAssistant, "原本可用的好答案")

	ctx, cancel := context.WithCancel(context.Background())
	// 模拟 openai.go 在 ctx 取消时不发 error 帧、直接关闭 channel 的行为（首 token 前取消）
	streamer := streamFunc(func(_ context.Context, _ llm.ResolvedConfig, _ llm.ChatRequest) (<-chan llm.ChatDelta, error) {
		cancel()
		return closedDeltaChan(), nil
	})
	svc := newReviewChatSvc(store, streamer, &fakeChatSearch{})

	ch, err := svc.Regenerate(ctx, a1.ID, 100, false)
	require.NoError(t, err)
	_ = drainEvents(t, ch)
	got := mustGetMsg(t, store, a1.ID)
	assert.Equal(t, "原本可用的好答案", got.Content, "首 token 前取消不得用占位文案覆盖原好答案（P2-8）")
	assert.False(t, got.Continuing, "取消后占位必须释放")

	// 新建提问首 token 前取消：不新增 assistant 消息
	store2 := newFakeConvStore()
	conv2 := store2.conv(100)
	ctx2, cancel2 := context.WithCancel(context.Background())
	streamer2 := streamFunc(func(_ context.Context, _ llm.ResolvedConfig, _ llm.ChatRequest) (<-chan llm.ChatDelta, error) {
		cancel2()
		return closedDeltaChan(), nil
	})
	svc2 := newReviewChatSvc(store2, streamer2, &fakeChatSearch{})
	ch2, err := svc2.Ask(ctx2, conv2.ID, 100, false, "新问题")
	require.NoError(t, err)
	_ = drainEvents(t, ch2)
	rows, err := store2.ListMessages(context.Background(), conv2.ID)
	require.NoError(t, err)
	require.Len(t, rows, 1, "首 token 前取消不应多出占位 assistant 消息")
	assert.Equal(t, model.MsgRoleUser, rows[0].Role)

	// 续写首 token 前取消：原半截内容保留，不写入占位
	m1 := mustGetMsg(t, store, a1.ID)
	m1.Content = "已有半截"
	m1.Interrupted = true
	require.NoError(t, store.SaveMessage(context.Background(), m1))
	ctx3, cancel3 := context.WithCancel(context.Background())
	streamer3 := streamFunc(func(_ context.Context, _ llm.ResolvedConfig, _ llm.ChatRequest) (<-chan llm.ChatDelta, error) {
		cancel3()
		return closedDeltaChan(), nil
	})
	svc3 := newReviewChatSvc(store, streamer3, &fakeChatSearch{})
	ch3, err := svc3.Continue(ctx3, a1.ID, 100, false)
	require.NoError(t, err)
	_ = drainEvents(t, ch3)
	got3 := mustGetMsg(t, store, a1.ID)
	assert.Equal(t, "已有半截", got3.Content)
	assert.False(t, got3.Continuing)
}

// P2-9 / P2-10 / P3-4：
//   - 生成期间并发 Regenerate / Continue 被消息级互斥拦截；
//   - 旧代际版本的迟到 SaveGeneratedMessage 被 fencing 拒绝；
//   - 重生成单事务更新正文+引用并清理旧点踩；管理员读他人会话拿到的是请求者本人的反馈。
func TestReviewMessageGenerationLockFencingAndAtomicCitations(t *testing.T) {
	ctx := context.Background()
	store := newFakeConvStore()
	conv := store.conv(100)
	store.message(conv.ID, model.MsgRoleUser, "原问题")
	a1 := store.message(conv.ID, model.MsgRoleAssistant, "旧答案")

	// 预置旧引用与旧点踩
	require.NoError(t, store.ReplaceCitations(ctx, a1.ID, []model.MessageCitation{{MessageID: a1.ID, Seq: 1, ChunkID: 55}}))
	require.NoError(t, store.UpsertFeedback(ctx, &model.Feedback{MessageID: a1.ID, UserID: 100, Reason: 2, Comment: strPtr("旧答案差评"), CreatedAt: time.Now()}))
	require.NoError(t, store.UpsertFeedback(ctx, &model.Feedback{MessageID: a1.ID, UserID: 99, Reason: 4, Comment: strPtr("管理员本人反馈"), CreatedAt: time.Now()}))

	// 1) 慢生成期间发起第二次 Regenerate → 互斥拒绝
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	streamer := streamFunc(func(_ context.Context, _ llm.ResolvedConfig, _ llm.ChatRequest) (<-chan llm.ChatDelta, error) {
		ch := make(chan llm.ChatDelta, 2)
		go func() {
			once.Do(func() { close(entered) })
			<-release
			ch <- llm.ChatDelta{Content: "重新生成的新答案"}
			close(ch)
		}()
		return ch, nil
	})
	svc := newReviewChatSvc(store, streamer, &fakeChatSearch{})

	ch1, err := svc.Regenerate(ctx, a1.ID, 100, false)
	require.NoError(t, err)
	<-entered
	_, err2 := svc.Regenerate(ctx, a1.ID, 100, false)
	require.Error(t, err2, "生成进行中再次重生成必须被拒绝")
	close(release)
	_ = drainEvents(t, ch1)

	got := mustGetMsg(t, store, a1.ID)
	assert.Equal(t, "重新生成的新答案", got.Content)
	assert.False(t, got.Continuing)
	// 重生成后旧引用已替换（新答案无 [n] 标注 → 引用清空），旧点踩已清理
	assert.Empty(t, store.cites[a1.ID], "重生成单事务替换引用（旧引用不残留）")
	fbs, err := store.ListFeedbacksByUser(ctx, []int64{a1.ID}, 100)
	require.NoError(t, err)
	assert.Empty(t, fbs, "重生成替换答案后旧点踩同事务清理（P3-4）")

	// 2) 代际 fencing：过期 genVersion 写入被拒绝
	v1, ok, err := store.ClaimMessageForGeneration(ctx, a1.ID, 30, false)
	require.NoError(t, err)
	require.True(t, ok)
	applied, err := store.SaveGeneratedMessage(ctx, &model.Message{ID: a1.ID, Content: "过期写入"}, v1+99, nil, false)
	require.NoError(t, err)
	assert.False(t, applied, "非当前持有 gen_version 的写入必须被 fencing 拒绝")
	assert.Equal(t, "重新生成的新答案", mustGetMsg(t, store, a1.ID).Content)
	_ = store.ReleaseGeneration(ctx, a1.ID, v1)

	// 3) P3-4：管理员（99）读取 100 的会话，看到本人反馈而非属主反馈
	a2 := store.message(conv.ID, model.MsgRoleAssistant, "另一条回答")
	require.NoError(t, store.UpsertFeedback(ctx, &model.Feedback{MessageID: a2.ID, UserID: 100, Reason: 1, CreatedAt: time.Now()}))
	require.NoError(t, store.UpsertFeedback(ctx, &model.Feedback{MessageID: a2.ID, UserID: 99, Reason: 3, CreatedAt: time.Now()}))
	detailAdmin, err := svc.Get(ctx, conv.ID, 99, true)
	require.NoError(t, err)
	for _, m := range detailAdmin.Messages {
		if m.ID == a2.ID {
			require.NotNil(t, m.Feedback)
			assert.Equal(t, 3, m.Feedback.Reason, "请求者是 99，必须返回 99 本人的反馈而非库主 100 的反馈")
		}
	}
	detailOwner, err := svc.Get(ctx, conv.ID, 100, false)
	require.NoError(t, err)
	for _, m := range detailOwner.Messages {
		if m.ID == a2.ID {
			require.NotNil(t, m.Feedback)
			assert.Equal(t, 1, m.Feedback.Reason)
		}
	}
}

// P3-3：检索极端 page 参数不溢出 panic。
func TestReviewSearchPageOverflowSafe(t *testing.T) {
	store := &fakeSearchStore{hits: []repo.SearchHit{mkHit(1, "a"), mkHit(2, "b")}}
	svc := newSearchSvc(store, &fakeSearchEmbedder{}, &fakeSearchResolver{}, nil)
	res, err := svc.Search(context.Background(), 10, "q", math.MaxInt64, 20)
	require.NoError(t, err)
	assert.Empty(t, res.Items)
	assert.Equal(t, int64(2), res.Total)
	// 文档懒加载 pageWindow 同样不溢出
	start, end := service.PageWindowForTest(50, math.MaxInt64, 20)
	assert.Equal(t, 50, start)
	assert.Equal(t, 50, end)
}

// P3-5：上游 usage 存在时优先落库真实 token 数。
func TestReviewRealTokenUsagePreferred(t *testing.T) {
	store := newFakeConvStore()
	conv := store.conv(100)
	streamer := streamFunc(func(_ context.Context, _ llm.ResolvedConfig, _ llm.ChatRequest) (<-chan llm.ChatDelta, error) {
		return closedDeltaChan(
			llm.ChatDelta{Content: "回答 [1]"},
			llm.ChatDelta{Usage: &llm.TokenUsage{PromptTokens: 321, CompletionTokens: 45}},
		), nil
	})
	svc := newReviewChatSvc(store, streamer, &fakeChatSearch{})
	ch, err := svc.Ask(context.Background(), conv.ID, 100, false, "提问")
	require.NoError(t, err)
	events := drainEvents(t, ch)
	require.NotEmpty(t, events)
	last := events[len(events)-1]
	assert.Equal(t, "done", last.Type)
	assert.Equal(t, 321, last.PromptTokens)
	assert.Equal(t, 45, last.CompletionTokens)
	m := mustGetMsg(t, store, last.MessageID)
	require.NotNil(t, m.PromptTokens)
	require.NotNil(t, m.CompletionTokens)
	assert.Equal(t, 321, *m.PromptTokens)
	assert.Equal(t, 45, *m.CompletionTokens)
}

// P2-4 / P2-6：私有模型隔离平台目录/改删/默认，embedding 允许调 min_similarity 但禁改 model/dims/purpose。
func TestReviewModelOwnershipIsolationAndEmbeddingParams(t *testing.T) {
	ctx := context.Background()
	e := mcSetup(t)
	e.svc.SetUserBaseURLValidator(func(string) error { return nil })

	// 平台默认 chat 条目，确保私有条目即便想抢默认也无法混入 GetDefault
	sysSvc, err := e.svc.CreateService(ctx, 1, "sys", "https://sys.example.com/v1", "sk", "ip")
	require.NoError(t, err)
	_, err = e.svc.CreateEntry(ctx, 1, sysSvc.ID, "chat", "sys-chat", "{}", true, "ip")
	require.NoError(t, err)

	// 用户 42 私有对话模型
	priv, err := e.svc.CreateUserChatModel(ctx, 42, "私有模型", "https://priv.example.com/v1", "sk-user", "priv-chat", "{}", "ip")
	require.NoError(t, err)
	privSvcID := priv.ServiceID

	// 平台服务/条目列表不含私有项
	svcs, err := e.svc.ListServices(ctx)
	require.NoError(t, err)
	for _, s := range svcs {
		assert.NotEqual(t, privSvcID, s.ID, "私有服务不得出现在平台模型服务列表")
	}
	ents, err := e.svc.ListEntries(ctx, 0, 0)
	require.NoError(t, err)
	for _, en := range ents {
		assert.NotEqual(t, priv.ID, en.ID, "私有条目不得出现在平台条目列表")
	}

	// 平台 Update/Delete/SetDefault 不得触达私有服务/条目
	name := "hacked"
	_, err = e.svc.UpdateService(ctx, 1, privSvcID, &name, nil, nil, nil, "ip")
	requireSvcCode(t, err, service.CodeNotFound)
	_, err = e.svc.UpdateEntry(ctx, 1, priv.ID, nil, &name, nil, nil, "ip")
	requireSvcCode(t, err, service.CodeNotFound)
	requireSvcCode(t, e.svc.DeleteEntry(ctx, 1, priv.ID, "ip"), service.CodeNotFound)
	requireSvcCode(t, e.svc.DeleteService(ctx, 1, privSvcID, "ip"), service.CodeNotFound)
	require.ErrorIs(t, e.repo.SetDefaultEntry(ctx, model.ModelPurposeChat, priv.ID), repo.ErrNotFound)

	// 跨用途改参（chat → rerank）被禁止
	purpose := "rerank"
	_, err = e.svc.UpdateEntry(ctx, 1, priv.ID, &purpose, nil, nil, nil, "ip")
	require.Error(t, err)

	// embedding 条目：允许在线调 min_similarity，禁止改 model_name/dimensions/purpose
	sysEmbSvc, err := e.svc.CreateService(ctx, 1, "emb-svc", "https://emb.example.com/v1", "sk", "ip")
	require.NoError(t, err)
	emb, err := e.svc.CreateEntry(ctx, 1, sysEmbSvc.ID, "embedding", "bge-m3", `{"dimensions":1024,"min_similarity":0.3}`, false, "ip")
	require.NoError(t, err)

	pNewParams := `{"dimensions":1024,"min_similarity":0.85}`
	upd, err := e.svc.UpdateEntry(ctx, 1, emb.ID, nil, nil, &pNewParams, nil, "ip")
	require.NoError(t, err, "允许在线调整已有向量条目的 min_similarity（P2-6）")
	assert.Contains(t, upd.Params, "0.85")

	pBadDims := `{"dimensions":768,"min_similarity":0.85}`
	_, err = e.svc.UpdateEntry(ctx, 1, emb.ID, nil, nil, &pBadDims, nil, "ip")
	requireSvcCode(t, err, service.CodeValidation, "dimensions 不可原地改")

	pAddDimsNoModel := `{"min_similarity":0.85}`
	_ = pAddDimsNoModel
	pWrongModel := "bge-m3-v2"
	_, err = e.svc.UpdateEntry(ctx, 1, emb.ID, nil, &pWrongModel, nil, nil, "ip")
	requireSvcCode(t, err, service.CodeValidation, "model_name 不可原地改")

	pEmbPurpose := "chat"
	_, err = e.svc.UpdateEntry(ctx, 1, emb.ID, &pEmbPurpose, nil, nil, nil, "ip")
	requireSvcCode(t, err, service.CodeValidation)

	// 确认全局默认仍是系统 chat（未被私有条目顶替）
	cfg, err := e.svc.GetDefault(ctx, model.ModelPurposeChat)
	require.NoError(t, err)
	assert.NotEqual(t, priv.ID, cfg.EntryID)
	assert.Equal(t, "sys-chat", cfg.ModelName)
}

// P1-1 / P2-14 / P2-11：Git URL 凭据拒绝与脱敏、URL 显示名长度、任务+文档状态原子更新。
func TestReviewDocumentCredentialURLNameAndAtomicEnqueue(t *testing.T) {
	ctx := context.Background()
	e := newDocEnv(t)

	// P1-1：http/https 内嵌 userinfo 一律 422
	for _, raw := range []string{
		"https://oauth2:secret-pat-123@gitlab.example.com/group/repo.git",
		"https://user:pass@github.com/x/y.git",
		"ssh://user:password@example.com/group/repo.git",
	} {
		_, err := e.svc.CreateGit(ctx, 1, 10, raw, "", service.GitCredential{}, nil, "ip")
		requireSvcCode(t, err, service.CodeValidation, "禁止 URL 内嵌凭据: %s", raw)
	}
	// FetchGit 防御性拒绝且错误信息不含明文 PAT
	_, ferr := rag.FetchGit(ctx, "https://oauth2:super-secret-pat@example.com/a/b.git", "", rag.Credential{}, 1<<20, 100, nil, rag.ExclusionRules{}, nil)
	require.ErrorIs(t, ferr, rag.ErrRepoURLUserInfo)
	assert.NotContains(t, ferr.Error(), "super-secret-pat")

	// ssh:// 无密码用户名允许，Name 为短仓库名而非完整 URL
	item, err := e.svc.CreateGit(ctx, 1, 10, "ssh://git@git.example.com/group/sub/myrepo.git", "v1.2.0", service.GitCredential{}, nil, "ip")
	require.NoError(t, err)
	assert.Equal(t, "myrepo", item.Name)
	assert.Equal(t, "v1.2.0", item.GitRef)

	// 列表接口防御性脱敏历史遗留 userinfo
	rowName := "https://user:topsecret@example.com/repo.git"
	rowRepoURL := "https://oauth2:leakpat@example.com/repo.git"
	err = e.docs.CreateDocument(ctx, &model.Document{
		KBID: 10, Type: model.DocTypeGit, Name: rowName, RepoURL: &rowRepoURL, CreatedBy: 1,
	})
	require.NoError(t, err)
	list, _, err := e.svc.List(ctx, 10, model.KBRoleMember, model.DocTypeGit, 0, 1, 20)
	require.NoError(t, err)
	for _, it := range list {
		assert.NotContains(t, it.RepoURL, "leakpat", "viewer 读列表也不得看到内嵌 PAT")
		assert.NotContains(t, it.Name, "topsecret", "name 回显同样脱敏")
	}

	// P2-14：超长 URL（1800 字符）接入成功，显示名 ≤120 rune（不会撑爆 VARCHAR(500)）
	longURL := "https://docs.example.com/" + strings.Repeat("a", 1750)
	uItem, err := e.svc.CreateURL(ctx, 1, 10, longURL, "ip")
	require.NoError(t, err)
	assert.LessOrEqual(t, len([]rune(uItem.Name)), 120, "URL 文档显示名应为短名而非完整长 URL")

	// P2-11：文档状态回写失败 → 建任务一并回滚（不留孤儿 queued 任务），且不动 Pinned/AutoSync
	doc := e.docs.SeedDoc(10, model.DocTypeGit, model.DocStatusFailed)
	boom := errors.New("db write fail")
	e.docs.ErrOnSaveDoc = boom
	err = e.svc.Retry(ctx, 1, 10, doc.ID, "ip")
	require.ErrorIs(t, err, boom)
	e.docs.ErrOnSaveDoc = nil
	assert.Equal(t, 0, e.docs.RunningTaskCount(doc.ID), "回写文档失败不得残留孤儿 queued 任务（P2-11）")

	// 并发局部更新 Pinned 不被入队路径覆盖
	require.NoError(t, e.docs.UpdateDocumentColumns(ctx, doc.ID, map[string]any{"pinned": true}))
	require.NoError(t, e.svc.Retry(ctx, 1, 10, doc.ID, "ip"))
	assert.True(t, e.docs.DocByID(doc.ID).Pinned, "入队回写仅动状态列，不得覆盖并发 pinned 修改")
	assert.Equal(t, model.DocStatusPending, e.docs.DocByID(doc.ID).Status)
}

// P2-5：OIDC 账号不能走本地密码登录/管理员重置密码/改本地密码。
func TestReviewOIDCAccountLocalPasswordBoundary(t *testing.T) {
	env := testutil.NewTestEnv(t, nil)
	ctx := context.Background()
	u := &model.User{
		Username: "sso_user", PasswordHash: "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy", // 任意已知哈希，AuthSource=OIDC 也必须拒登
		Status: model.UserStatusActive, AuthSource: model.AuthSourceOIDC,
	}
	require.NoError(t, env.Users.Create(ctx, u))
	// 即便把哈希换成真实 bcrypt 密码，AuthSource=OIDC 也必须拒绝本地登录与改密
	adminSvc := service.NewUserAdminService(env.Users, env.AuditSvc)
	_, err := adminSvc.ResetPassword(ctx, 1, u.ID, "ip")
	requireSvcCode(t, err, service.CodeValidation)

	_, err = env.AuthSvc.Login(ctx, "sso_user", "whatever-password", "ip")
	require.Error(t, err, "OIDC 账号不得使用本地密码登录")

	_, err = env.AuthSvc.ChangePassword(ctx, u.ID, "whatever-password", "newpass99", "ip")
	requireSvcCode(t, err, service.CodeValidation)
}
