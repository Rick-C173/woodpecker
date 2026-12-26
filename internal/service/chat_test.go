package service_test

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
	"woodpecker/internal/service"
)

// ---- 会话问答测试替身 ----

type fakeConvStore struct {
	mu           sync.Mutex
	convs        map[int64]*model.Conversation
	msgs         map[int64]*model.Message
	cites        map[int64][]model.MessageCitation // message_id → citations
	feedbacks    map[int64]*model.Feedback         // (message_id,user_id) 打包 key
	nextConv     int64
	nextMsg      int64
	ErrOnSaveMsg error
}

func newFakeConvStore() *fakeConvStore {
	return &fakeConvStore{
		convs:     map[int64]*model.Conversation{},
		msgs:      map[int64]*model.Message{},
		cites:     map[int64][]model.MessageCitation{},
		feedbacks: map[int64]*model.Feedback{},
	}
}

func fbKey(messageID, userID int64) int64 { return messageID*1e9 + userID }

func (f *fakeConvStore) CreateConversation(_ context.Context, c *model.Conversation) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	c.ID = f.nextConv + 1
	f.nextConv++
	cp := *c
	f.convs[c.ID] = &cp
	return nil
}

func (f *fakeConvStore) SaveConversation(_ context.Context, c *model.Conversation) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.convs[c.ID]; !ok {
		return repo.ErrNotFound
	}
	cp := *c
	f.convs[c.ID] = &cp
	return nil
}

func (f *fakeConvStore) GetConversationByID(_ context.Context, id int64) (*model.Conversation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.convs[id]
	if !ok {
		return nil, repo.ErrNotFound
	}
	cp := *c
	return &cp, nil
}

func (f *fakeConvStore) ListMine(_ context.Context, kbID, userID int64) ([]repo.ConversationRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rows := make([]repo.ConversationRow, 0)
	for _, c := range f.convs {
		if c.KBID != kbID || c.UserID != userID {
			continue
		}
		rows = append(rows, repo.ConversationRow{
			ID: c.ID, KBID: c.KBID, UserID: c.UserID, Title: c.Title,
			MessageCount: 0, UpdatedAt: c.UpdatedAt,
		})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].UpdatedAt.After(rows[j].UpdatedAt) })
	return rows, nil
}

func (f *fakeConvStore) ListRecentByUser(_ context.Context, userID int64, limit int, _ bool) ([]repo.RecentConversationRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rows := make([]repo.RecentConversationRow, 0)
	for _, c := range f.convs {
		if c.UserID != userID {
			continue
		}
		rows = append(rows, repo.RecentConversationRow{
			ID: c.ID, KBID: c.KBID, KBName: fmt.Sprintf("kb-%d", c.KBID),
			Title: c.Title, UpdatedAt: c.UpdatedAt,
		})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].UpdatedAt.After(rows[j].UpdatedAt) })
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, nil
}

func (f *fakeConvStore) DeleteConversation(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.convs[id]; !ok {
		return repo.ErrNotFound
	}
	delete(f.convs, id)
	for id, m := range f.msgs {
		if m.ConversationID == id {
			delete(f.msgs, id)
			delete(f.cites, id)
		}
	}
	return nil
}

// CreateMessage 尊重 ctx：已取消/已超时立即返回错误，与真库 database/sql 行为一致
// （否则「断连后落库」的缺陷在单测里永远不可见，见）。
func (f *fakeConvStore) CreateMessage(ctx context.Context, m *model.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	m.ID = f.nextMsg + 1
	f.nextMsg++
	cp := *m
	f.msgs[m.ID] = &cp
	return nil
}

func (f *fakeConvStore) SaveMessage(ctx context.Context, m *model.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ErrOnSaveMsg != nil {
		return f.ErrOnSaveMsg
	}
	if _, ok := f.msgs[m.ID]; !ok {
		return repo.ErrNotFound
	}
	cp := *m
	f.msgs[m.ID] = &cp
	return nil
}

func (f *fakeConvStore) GetMessageByID(_ context.Context, id int64) (*model.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.msgs[id]
	if !ok {
		return nil, repo.ErrNotFound
	}
	cp := *m
	return &cp, nil
}

func (f *fakeConvStore) ClaimMessageForContinuation(_ context.Context, messageID int64, timeoutMinutes int) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.msgs[messageID]
	if !ok || m.Role != model.MsgRoleAssistant || !m.Interrupted {
		return false, nil
	}
	if m.Continuing {
		if timeoutMinutes <= 0 || m.ContinuingAt == nil || time.Since(*m.ContinuingAt) < time.Duration(timeoutMinutes)*time.Minute {
			return false, nil
		}
	}
	now := time.Now()
	m.Continuing = true
	m.ContinuingAt = &now
	return true, nil
}

func (f *fakeConvStore) HeartbeatContinuation(_ context.Context, messageID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if m, ok := f.msgs[messageID]; ok && m.Continuing {
		now := time.Now()
		m.ContinuingAt = &now
	}
	return nil
}

func (f *fakeConvStore) ReleaseContinuation(_ context.Context, messageID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if m, ok := f.msgs[messageID]; ok {
		m.Continuing = false
		m.ContinuingAt = nil
	}
	return nil
}

func (f *fakeConvStore) ReleaseStaleContinuations(_ context.Context, timeoutMinutes int) (int64, error) {
	if timeoutMinutes <= 0 {
		return 0, nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var n int64
	for _, m := range f.msgs {
		if !m.Continuing {
			continue
		}
		base := m.CreatedAt
		if m.ContinuingAt != nil {
			base = *m.ContinuingAt
		}
		if time.Since(base) >= time.Duration(timeoutMinutes)*time.Minute {
			m.Continuing = false
			m.ContinuingAt = nil
			n++
		}
	}
	return n, nil
}

func (f *fakeConvStore) ListMessages(_ context.Context, conversationID int64) ([]repo.MessageRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rows := make([]repo.MessageRow, 0)
	for _, m := range f.msgs {
		if m.ConversationID != conversationID {
			continue
		}
		row := repo.MessageRow{
			ID: m.ID, ConversationID: m.ConversationID, Role: m.Role, Content: m.Content, Interrupted: m.Interrupted,
			Continuing:   m.Continuing,
			PromptTokens: m.PromptTokens, CompletionTokens: m.CompletionTokens, ModelEntryID: m.ModelEntryID,
			CreatedAt: m.CreatedAt,
			Citations: []repo.CitationRow{},
		}
		for _, ct := range f.cites[m.ID] {
			row.Citations = append(row.Citations, repo.CitationRow{
				ID: ct.ID, MessageID: ct.MessageID, DocumentID: ct.DocumentID, Seq: ct.Seq, SourceIndex: ct.SourceIndex,
				ChunkID: ct.ChunkID, FilePath: ct.FilePath, LineStart: ct.LineStart, LineEnd: ct.LineEnd,
				HeadingPath: ct.HeadingPath, SourceURL: ct.SourceURL, Snippet: ct.Snippet,
			})
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows, nil
}

func (f *fakeConvStore) LastMessages(_ context.Context, conversationID int64, n int) ([]model.Message, error) {
	all, err := f.ListMessages(context.Background(), conversationID)
	if err != nil {
		return nil, err
	}
	if len(all) > n {
		all = all[len(all)-n:]
	}
	out := make([]model.Message, 0, len(all))
	for _, r := range all {
		out = append(out, model.Message{
			ID: r.ID, ConversationID: conversationID, Role: r.Role, Content: r.Content,
			Interrupted: r.Interrupted, Continuing: r.Continuing, CreatedAt: r.CreatedAt,
		})
	}
	return out, nil
}

func (f *fakeConvStore) ReplaceCitations(ctx context.Context, messageID int64, cs []model.MessageCitation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cites[messageID] = cs
	return nil
}

func (f *fakeConvStore) UpsertFeedback(_ context.Context, fb *model.Feedback) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.feedbacks[fbKey(fb.MessageID, fb.UserID)] = fb
	return nil
}

func (f *fakeConvStore) DeleteFeedback(_ context.Context, messageID, userID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := fbKey(messageID, userID)
	if _, ok := f.feedbacks[key]; !ok {
		return repo.ErrNotFound
	}
	delete(f.feedbacks, key)
	return nil
}

func (f *fakeConvStore) GetFeedbackByUser(_ context.Context, messageID, userID int64) (*repo.FeedbackRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fb, ok := f.feedbacks[fbKey(messageID, userID)]
	if !ok {
		return nil, nil
	}
	return &repo.FeedbackRow{Reason: fb.Reason, Comment: fb.Comment}, nil
}

func (f *fakeConvStore) ListFeedbacksByUser(_ context.Context, messageIDs []int64, userID int64) ([]repo.FeedbackRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]repo.FeedbackRow, 0, len(messageIDs))
	for _, id := range messageIDs {
		if fb, ok := f.feedbacks[fbKey(id, userID)]; ok {
			out = append(out, repo.FeedbackRow{MessageID: id, UserID: userID, Reason: fb.Reason, Comment: fb.Comment})
		}
	}
	return out, nil
}

func (f *fakeConvStore) UserMessageBefore(_ context.Context, convID, beforeID int64) (*model.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var best *model.Message
	for _, m := range f.msgs {
		if m.ConversationID == convID && m.Role == model.MsgRoleUser && m.ID < beforeID {
			if best == nil || m.ID > best.ID {
				best = m
			}
		}
	}
	if best == nil {
		return nil, repo.ErrNotFound
	}
	cp := *best
	return &cp, nil
}

func (f *fakeConvStore) LastMessagesBefore(_ context.Context, conversationID, beforeID int64, n int) ([]model.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	list := make([]model.Message, 0)
	for _, m := range f.msgs {
		if m.ConversationID == conversationID && m.ID < beforeID {
			list = append(list, *m)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	if n > 0 && len(list) > n {
		list = list[len(list)-n:]
	}
	return list, nil
}

func (f *fakeConvStore) ClaimMessageForGeneration(_ context.Context, messageID int64, timeoutMinutes int, requireInterrupted bool) (int64, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.msgs[messageID]
	if !ok || m.Role != model.MsgRoleAssistant || (requireInterrupted && !m.Interrupted) {
		return 0, false, nil
	}
	if m.Continuing {
		if timeoutMinutes <= 0 {
			return 0, false, nil
		}
		base := m.CreatedAt
		if m.ContinuingAt != nil {
			base = *m.ContinuingAt
		}
		if time.Since(base) < time.Duration(timeoutMinutes)*time.Minute {
			return 0, false, nil
		}
	}
	m.GenVersion++
	m.Continuing = true
	now := time.Now()
	m.ContinuingAt = &now
	return m.GenVersion, true, nil
}

func (f *fakeConvStore) HeartbeatGeneration(_ context.Context, messageID, genVersion int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if m, ok := f.msgs[messageID]; ok && m.Continuing && m.GenVersion == genVersion {
		now := time.Now()
		m.ContinuingAt = &now
	}
	return nil
}

func (f *fakeConvStore) ReleaseGeneration(_ context.Context, messageID, genVersion int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if m, ok := f.msgs[messageID]; ok && m.Continuing && m.GenVersion == genVersion {
		m.Continuing = false
		m.ContinuingAt = nil
	}
	return nil
}

func (f *fakeConvStore) SaveGeneratedMessage(ctx context.Context, m *model.Message, genVersion int64, cs []model.MessageCitation, clearFeedbacks bool) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ErrOnSaveMsg != nil {
		return false, f.ErrOnSaveMsg
	}
	if m.ID > 0 {
		cur, ok := f.msgs[m.ID]
		if !ok {
			return false, nil
		}
		if genVersion > 0 && (cur.GenVersion != genVersion || !cur.Continuing) {
			return false, nil
		}
		cp := *cur
		cp.Content = m.Content
		cp.Interrupted = m.Interrupted
		cp.Continuing = false
		cp.ContinuingAt = nil
		cp.PromptTokens = m.PromptTokens
		cp.CompletionTokens = m.CompletionTokens
		cp.ModelEntryID = m.ModelEntryID
		cp.PromptVersion = m.PromptVersion
		f.msgs[m.ID] = &cp
		f.cites[m.ID] = append([]model.MessageCitation(nil), cs...)
		if clearFeedbacks {
			for k, fb := range f.feedbacks {
				if fb.MessageID == m.ID {
					delete(f.feedbacks, k)
				}
			}
		}
		return true, nil
	}
	m.ID = f.nextMsg + 1
	f.nextMsg++
	cp := *m
	f.msgs[m.ID] = &cp
	savedCites := append([]model.MessageCitation(nil), cs...)
	for i := range savedCites {
		savedCites[i].MessageID = m.ID
	}
	f.cites[m.ID] = savedCites
	return true, nil
}

// conv 添加一条会话（测试种子）。
func (f *fakeConvStore) conv(userID int64) *model.Conversation {
	c := &model.Conversation{KBID: 1, UserID: userID, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	_ = f.CreateConversation(context.Background(), c)
	return c
}

func (f *fakeConvStore) message(convID int64, role int16, content string) *model.Message {
	m := &model.Message{ConversationID: convID, Role: role, Content: content, CreatedAt: time.Now()}
	_ = f.CreateMessage(context.Background(), m)
	return m
}

type fakeChatMembers struct {
	role       int16
	visibility int16
}

func (f *fakeChatMembers) GetEffectiveRole(context.Context, int64, int64) (int16, error) {
	if f.role == 0 {
		return 0, repo.ErrNotFound
	}
	return f.role, nil
}

func (f *fakeChatMembers) GetVisibility(context.Context, int64) (int16, error) {
	if f.visibility == 0 {
		return model.KBVisibilityPrivate, nil
	}
	return f.visibility, nil
}

type fakeChatStream struct {
	deltas   []string   // 单轮序列（所有调用相同）
	attempts [][]string // 多轮序列（每次 ChatStream 取下一个；耗尽后复用最后一轮）
	delay    time.Duration
	err      error
	midErr   error // 产出全部 deltas 后通过 delta.Err 注入上游中断
	mu       sync.Mutex
	gotReq   llm.ChatRequest
	lastCfg  llm.ResolvedConfig
	calls    int
}

func (f *fakeChatStream) ChatStream(ctx context.Context, cfg llm.ResolvedConfig, req llm.ChatRequest) (<-chan llm.ChatDelta, error) {
	f.mu.Lock()
	f.gotReq = req
	f.lastCfg = cfg
	err := f.err
	idx := f.calls
	f.calls++
	f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	var deltas []string
	if len(f.attempts) > 0 {
		if idx >= len(f.attempts) {
			idx = len(f.attempts) - 1
		}
		deltas = f.attempts[idx]
	} else {
		deltas = f.deltas
	}
	ch := make(chan llm.ChatDelta, len(deltas))
	go func() {
		defer close(ch)
		for _, d := range deltas {
			if f.delay > 0 {
				time.Sleep(f.delay)
			}
			select {
			case ch <- llm.ChatDelta{Content: d}:
			case <-ctx.Done():
				return
			}
		}
		if f.midErr != nil {
			select {
			case ch <- llm.ChatDelta{Err: f.midErr}:
			case <-ctx.Done():
			}
		}
	}()
	return ch, nil
}

func (f *fakeChatStream) request() llm.ChatRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.gotReq
}

type fakeChatResolver struct {
	err error
}

func (f *fakeChatResolver) GetDefault(_ context.Context, purpose int16) (llm.ResolvedConfig, error) {
	if f.err != nil {
		return llm.ResolvedConfig{}, f.err
	}
	if purpose != model.ModelPurposeChat {
		return llm.ResolvedConfig{}, fmt.Errorf("unexpected purpose %d", purpose)
	}
	return llm.ResolvedConfig{EntryID: 7, ModelName: "qwen2.5"}, nil
}

type fakeChatSearch struct {
	hits []service.SearchItem
	err  error
	// empty 显式模拟零命中。零值替身默认给一条命中：检索零命中时问答不再调用模型，
	// 直接回答「未找到相关资料」，与"有资料但模型自述依据不足"是两条不同的路径。
	empty bool
}

func (f *fakeChatSearch) SearchTopN(_ context.Context, _ int64, _ string, _ int) ([]service.SearchItem, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.empty {
		return nil, nil
	}
	if len(f.hits) == 0 {
		return []service.SearchItem{{ChunkID: 1, DocumentID: 1, Content: "资料片段"}}, nil
	}
	return f.hits, nil
}

func intptr6(v int) *int       { return &v }
func strPtr6(v string) *string { return &v }

func newChatSvc(store *fakeConvStore, members service.ChatMemberChecker, stream *fakeChatStream, resolver service.ChatConfigResolver, search service.ChatSearcher) *service.ChatService {
	return service.NewChatService(store, members, resolver, stream, search)
}

func drainEvents(t *testing.T, ch <-chan service.ChatEvent) []service.ChatEvent {
	t.Helper()
	var out []service.ChatEvent
	for e := range ch {
		out = append(out, e)
	}
	return out
}

// ---- 会话访问规则（非成员 404 → 他人 404 → 管理员放行） ----

func TestChatAccessRules(t *testing.T) {
	store := newFakeConvStore()
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, &fakeChatStream{}, &fakeChatResolver{}, &fakeChatSearch{})

	owner := store.conv(100)
	other := store.conv(200)

	// 非成员 → 404（不泄露）
	_, err := svc.Get(context.Background(), owner.ID, 300, false)
	requireSvcCode(t, err, service.CodeNotFound)

	// 成员但非本人会话 → 404
	_, err = svc.Get(context.Background(), other.ID, 100, false)
	requireSvcCode(t, err, service.CodeNotFound)

	// 本人 → OK
	d, err := svc.Get(context.Background(), owner.ID, 100, false)
	require.NoError(t, err)
	assert.Equal(t, owner.ID, d.ID)

	// 管理员访问他人 → OK；但改删他人会话 → 404
	_, err = svc.Get(context.Background(), other.ID, 1, true)
	require.NoError(t, err)
	err = svc.Rename(context.Background(), other.ID, 1, true, "新名")
	requireSvcCode(t, err, service.CodeNotFound)
	err = svc.Delete(context.Background(), other.ID, 1, true)
	requireSvcCode(t, err, service.CodeNotFound)

	// 会话不存在 → 404
	_, err = svc.Get(context.Background(), 9999, 100, false)
	requireSvcCode(t, err, service.CodeNotFound)
}

// ---- Ask：事件序列与落库 ----

func TestAskEventSequenceWithCitations(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	search := &fakeChatSearch{hits: []service.SearchItem{
		{ChunkID: 11, DocumentID: 5, FilePath: strPtr6("internal/handler/auth.go"), LineStart: intptr6(45), LineEnd: intptr6(62), Content: "func Login"},
		{ChunkID: 12, DocumentID: 5, HeadingPath: strPtr6("指南/限流"), Content: "限流实现"},
	}}
	stream := &fakeChatStream{deltas: []string{"该接口在 ", "internal/handler 中实现 [1]"}}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, &fakeChatResolver{}, search)

	events, err := svc.Ask(context.Background(), c.ID, 100, false, "登录怎么实现的")
	require.NoError(t, err)
	got := drainEvents(t, events)

	// 序列：delta* → citations → done
	require.Len(t, got, 4)
	assert.Equal(t, "delta", got[0].Type)
	assert.Equal(t, "delta", got[1].Type)
	assert.Equal(t, "citations", got[2].Type)
	assert.Equal(t, "done", got[3].Type)
	assert.Equal(t, "该接口在 ", got[0].Content)
	// 回答只引用了 [1] → 只发 1 条（不再无条件发全部命中）
	require.Len(t, got[2].Items, 1)
	assert.Equal(t, 1, got[2].Items[0].Seq)
	assert.Equal(t, "internal/handler/auth.go", *got[2].Items[0].FilePath)
	assert.Positive(t, got[3].MessageID)
	assert.Positive(t, got[3].PromptTokens)
	assert.Positive(t, got[3].CompletionTokens)

	// 落库：user + assistant 消息、引用 1 条（与 SSE 同一份 cites）、溯源 entry_id
	msgs, _ := store.ListMessages(context.Background(), c.ID)
	require.Len(t, msgs, 2)
	assert.Equal(t, model.MsgRoleUser, msgs[0].Role)
	ans := msgs[1]
	assert.Equal(t, model.MsgRoleAssistant, ans.Role)
	assert.Equal(t, "该接口在 internal/handler 中实现 [1]", ans.Content)
	assert.False(t, ans.Interrupted)
	require.NotNil(t, ans.ModelEntryID)
	assert.Equal(t, int64(7), *ans.ModelEntryID)
	cites := store.cites[ans.ID]
	require.Len(t, cites, 1)
	assert.Equal(t, int64(11), cites[0].ChunkID)

	// 标题缺省取首条提问摘要
	cNow, _ := store.GetConversationByID(context.Background(), c.ID)
	require.NotNil(t, cNow.Title)
	assert.Equal(t, "登录怎么实现的", *cNow.Title)

	// 流式请求包含检索资料与提问
	req := stream.request()
	assert.Contains(t, req.System, "【资料】")
	assert.Contains(t, req.System, "func Login")
	assert.Contains(t, req.Prompt, "【提问】")
}

// TestAskSearchErrorExplicit 阶段一可观测性：检索基础设施失败（如 embedding 未配置）显式报错
// 终止本次回答，不再静默无引用直答；业务错误码（MODEL_001）原样透传，仅落库 user 提问。
func TestAskSearchErrorExplicit(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	search := &fakeChatSearch{err: service.NewServiceError("MODEL_001", "该用途缺少默认条目")}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, &fakeChatStream{}, &fakeChatResolver{}, search)

	events, err := svc.Ask(context.Background(), c.ID, 100, false, "登录怎么实现的")
	require.NoError(t, err)
	got := drainEvents(t, events)

	require.Len(t, got, 1)
	assert.Equal(t, "error", got[0].Type)
	assert.Equal(t, "MODEL_001", got[0].Code)
	assert.Contains(t, got[0].Message, "检索服务暂时不可用")
	// 仅 user 提问落库，不产生 assistant 回答与引用
	msgs, _ := store.ListMessages(context.Background(), c.ID)
	require.Len(t, msgs, 1)
	assert.Equal(t, model.MsgRoleUser, msgs[0].Role)
	assert.Empty(t, store.cites)
}

// TestAskSearchErrorNormalized 非业务错误（DB 断连等）统一归 RETRIEVAL_001。
func TestAskSearchErrorNormalized(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	search := &fakeChatSearch{err: fmt.Errorf("db closed")}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, &fakeChatStream{}, &fakeChatResolver{}, search)

	events, err := svc.Ask(context.Background(), c.ID, 100, false, "登录怎么实现的")
	require.NoError(t, err)
	got := drainEvents(t, events)

	require.Len(t, got, 1)
	assert.Equal(t, "error", got[0].Type)
	assert.Equal(t, "RETRIEVAL_001", got[0].Code)
}

// TestAskNoHitsSkipsModel 检索零命中：直接给固定回答，不调用模型，不发 citations；
// 回答照常落库（会话里能看到）。
func TestAskNoHitsSkipsModel(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	stream := &fakeChatStream{deltas: []string{"模型不应该被调用"}}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, &fakeChatResolver{}, &fakeChatSearch{empty: true})

	events, err := svc.Ask(context.Background(), c.ID, 100, false, "冷门问题")
	require.NoError(t, err)
	got := drainEvents(t, events)

	require.Len(t, got, 2, "delta + done")
	assert.Equal(t, "delta", got[0].Type)
	assert.Contains(t, got[0].Content, "没有找到")
	assert.Equal(t, "done", got[1].Type)
	assert.Zero(t, stream.calls, "零命中不调用模型")
	assert.Equal(t, 0, got[1].PromptTokens, "没有发送提示词")
	msgs, _ := store.ListMessages(context.Background(), c.ID)
	require.Len(t, msgs, 2)
	assert.Equal(t, got[0].Content, msgs[1].Content, "固定回答落库")
	assert.Empty(t, store.cites[msgs[1].ID])
}

// TestAskModelSaysInsufficientNoCitations 有资料但模型自述依据不足：正常输出说明文字，
// 不发 citations（FR-07）。
func TestAskModelSaysInsufficientNoCitations(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	stream := &fakeChatStream{deltas: []string{"知识库中未找到足够依据"}}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, &fakeChatResolver{}, &fakeChatSearch{})

	events, err := svc.Ask(context.Background(), c.ID, 100, false, "冷门问题")
	require.NoError(t, err)
	got := drainEvents(t, events)

	require.Len(t, got, 2)
	assert.Equal(t, "delta", got[0].Type)
	assert.Equal(t, "知识库中未找到足够依据", got[0].Content)
	assert.Equal(t, "done", got[1].Type)
	assert.Equal(t, 1, stream.calls)
	msgs, _ := store.ListMessages(context.Background(), c.ID)
	assert.Empty(t, store.cites[msgs[1].ID])
}

func TestAskValidation(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, &fakeChatStream{}, &fakeChatResolver{}, &fakeChatSearch{})

	// 空内容 → 422
	_, err := svc.Ask(context.Background(), c.ID, 100, false, "  ")
	requireSvcCode(t, err, service.CodeValidation)

	// 超长 → 422
	_, err = svc.Ask(context.Background(), c.ID, 100, false, strings.Repeat("长", 4001))
	requireSvcCode(t, err, service.CodeValidation)

	// 他人会话 → 404
	_, err = svc.Ask(context.Background(), c.ID, 200, false, "问题")
	requireSvcCode(t, err, service.CodeNotFound)
}

func TestAskModelConfigMissing(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, &fakeChatStream{},
		&fakeChatResolver{err: service.NewServiceError("MODEL_001", "缺默认")}, &fakeChatSearch{})

	events, err := svc.Ask(context.Background(), c.ID, 100, false, "问题")
	require.NoError(t, err)
	got := drainEvents(t, events)
	require.Len(t, got, 1)
	assert.Equal(t, "error", got[0].Type)
	assert.Equal(t, "MODEL_001", got[0].Code)

	// user 消息已落库，无 assistant 消息
	msgs, _ := store.ListMessages(context.Background(), c.ID)
	require.Len(t, msgs, 1)
	assert.Equal(t, model.MsgRoleUser, msgs[0].Role)
}

func TestAskStreamError(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, &fakeChatStream{err: assert.AnError},
		&fakeChatResolver{}, &fakeChatSearch{})

	events, err := svc.Ask(context.Background(), c.ID, 100, false, "问题")
	require.NoError(t, err)
	got := drainEvents(t, events)
	require.Len(t, got, 1)
	assert.Equal(t, "error", got[0].Type)
	assert.Equal(t, "LLM_001", got[0].Code)
}

// 中断生成：ctx 取消后已生成部分落库并标记 interrupted。
func TestAskInterruptedSavesPartial(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	stream := &fakeChatStream{deltas: []string{"第一段", "第二段", "第三段"}, delay: 30 * time.Millisecond}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, &fakeChatResolver{}, &fakeChatSearch{})

	ctx, cancel := context.WithCancel(context.Background())
	events, err := svc.Ask(ctx, c.ID, 100, false, "问题")
	require.NoError(t, err)

	// 收到首个 delta 后取消
	<-events
	cancel()
	drainEvents(t, events)

	// 中断路径：已生成部分落库并标记 interrupted（done/citations 是否发出与断开竞速，不作断言）
	msgs, _ := store.ListMessages(context.Background(), c.ID)
	require.Len(t, msgs, 2)
	ans := msgs[1]
	assert.Equal(t, model.MsgRoleAssistant, ans.Role)
	assert.True(t, ans.Interrupted, "中断标记 interrupted")
	assert.NotEmpty(t, ans.Content)
}

// 上游已吐出部分文本后断流：部分答案落库为 interrupted，error 帧带 message_id（D4）。
func TestAskMidStreamErrorPersistsPartial(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	stream := &fakeChatStream{deltas: []string{"第一段", "第二段"}, midErr: assert.AnError}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, &fakeChatResolver{}, &fakeChatSearch{})

	events, err := svc.Ask(context.Background(), c.ID, 100, false, "问题")
	require.NoError(t, err)
	got := drainEvents(t, events)

	require.Len(t, got, 3) // 两个 delta + error
	assert.Equal(t, "error", got[2].Type)
	assert.Equal(t, "LLM_001", got[2].Code)
	msgs, _ := store.ListMessages(context.Background(), c.ID)
	require.Len(t, msgs, 2)
	ans := msgs[1]
	assert.True(t, ans.Interrupted)
	assert.Equal(t, "第一段第二段", ans.Content)
	assert.Equal(t, ans.ID, got[2].MessageID, "error 必须带已保存消息 ID")
}

// 重新生成时零文本断流：不覆盖旧答案、不发 message_id（Q5=A）。
func TestRegenerateMidStreamErrorEmptyKeepsOldAnswer(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	q := store.message(c.ID, model.MsgRoleUser, "问题")
	old := store.message(c.ID, model.MsgRoleAssistant, "旧回答")
	_ = q
	before, err := store.GetMessageByID(context.Background(), old.ID)
	require.NoError(t, err)
	stream := &fakeChatStream{midErr: assert.AnError}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, &fakeChatResolver{}, &fakeChatSearch{})

	events, err := svc.Regenerate(context.Background(), old.ID, 100, false)
	require.NoError(t, err)
	got := drainEvents(t, events)
	require.Len(t, got, 1)
	assert.Equal(t, "error", got[0].Type)
	assert.Zero(t, got[0].MessageID)
	after, gerr := store.GetMessageByID(context.Background(), old.ID)
	require.NoError(t, gerr)
	assert.Equal(t, before.Content, after.Content)
}

// 全员可见库的非成员可访问自己的会话；私有库非成员仍 404（D3）。
func TestAskOrgVisitorAndGroupMemberCanAccessConversation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		members *fakeChatMembers
		wantErr bool
	}{
		{name: "org visitor", members: &fakeChatMembers{visibility: model.KBVisibilityOrg}},
		{name: "group effective member", members: &fakeChatMembers{role: model.KBRoleMember}},
		{name: "private outsider", members: &fakeChatMembers{visibility: model.KBVisibilityPrivate}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newFakeConvStore()
			c := store.conv(100)
			svc := newChatSvc(store, tc.members, &fakeChatStream{}, &fakeChatResolver{}, &fakeChatSearch{})
			_, err := svc.Ask(context.Background(), c.ID, 100, false, "问题")
			if tc.wantErr {
				requireSvcCode(t, err, service.CodeNotFound)
				return
			}
			require.NoError(t, err)
		})
	}
}

// ---- Regenerate：替换回答保留提问 ----

func TestRegenerateReplacesAnswer(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	q := store.message(c.ID, model.MsgRoleUser, "什么是限流")
	old := store.message(c.ID, model.MsgRoleAssistant, "旧回答")
	store.ReplaceCitations(context.Background(), old.ID, []model.MessageCitation{
		{MessageID: old.ID, DocumentID: 99, Seq: 1, ChunkID: 1},
	})

	stream := &fakeChatStream{deltas: []string{"新回答 [1]"}}
	search := &fakeChatSearch{hits: []service.SearchItem{{ChunkID: 20, DocumentID: 3, Content: "限流资料"}}}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, &fakeChatResolver{}, search)

	events, err := svc.Regenerate(context.Background(), old.ID, 100, false)
	require.NoError(t, err)
	got := drainEvents(t, events)

	require.Len(t, got, 3) // delta + citations + done
	assert.Equal(t, "done", got[2].Type)
	assert.Equal(t, old.ID, got[2].MessageID, "done 回传被替换消息 ID")

	// 提问保留，回答被替换
	msgs, _ := store.ListMessages(context.Background(), c.ID)
	require.Len(t, msgs, 2)
	assert.Equal(t, q.ID, msgs[0].ID)
	assert.Equal(t, "什么是限流", msgs[0].Content)
	assert.Equal(t, old.ID, msgs[1].ID)
	assert.Equal(t, "新回答 [1]", msgs[1].Content)
	assert.False(t, msgs[1].Interrupted)

	// 引用被替换
	cites := store.cites[old.ID]
	require.Len(t, cites, 1)
	assert.Equal(t, int64(20), cites[0].ChunkID)

	// 重新生成的 prompt 不含旧回答
	req := stream.request()
	assert.NotContains(t, req.Prompt, "旧回答")
	assert.Contains(t, req.Prompt, "什么是限流")
}

func TestRegenerateValidation(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	u := store.message(c.ID, model.MsgRoleUser, "提问")
	a := store.message(c.ID, model.MsgRoleAssistant, "回答")
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, &fakeChatStream{}, &fakeChatResolver{}, &fakeChatSearch{})

	// user 消息不可重新生成
	_, err := svc.Regenerate(context.Background(), u.ID, 100, false)
	requireSvcCode(t, err, service.CodeValidation)

	// 消息不存在 → 404
	_, err = svc.Regenerate(context.Background(), 9999, 100, false)
	requireSvcCode(t, err, service.CodeNotFound)

	// 他人会话 → 404
	_, err = svc.Regenerate(context.Background(), a.ID, 200, false)
	requireSvcCode(t, err, service.CodeNotFound)
}

// ---- P2-A 继续生成：追加到同一条 interrupted 回答 ----

func TestContinueAppendsToInterruptedAnswer(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	_ = store.message(c.ID, model.MsgRoleUser, "固定窗口限流怎么实现")
	a := store.message(c.ID, model.MsgRoleAssistant, "固定窗口按分钟计数")
	a.Interrupted = true
	require.NoError(t, store.SaveMessage(context.Background(), a))

	stream := &fakeChatStream{deltas: []string{"，超过阈值即拒绝 [1]。"}}
	search := &fakeChatSearch{hits: []service.SearchItem{{
		ChunkID: 20, DocumentID: 3, Content: "固定窗口限流资料", FilePath: strPtr6("internal/middleware/ratelimit.go"),
	}}}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, &fakeChatResolver{}, search)

	events, err := svc.Continue(context.Background(), a.ID, 100, false)
	require.NoError(t, err)
	got := drainEvents(t, events)
	require.Len(t, got, 3)
	assert.Equal(t, "delta", got[0].Type)
	assert.Equal(t, "citations", got[1].Type)
	assert.Equal(t, "done", got[2].Type)
	assert.Equal(t, a.ID, got[2].MessageID, "续写更新同一条消息，不新建")

	msgs, _ := store.ListMessages(context.Background(), c.ID)
	require.Len(t, msgs, 2, "不应新增消息")
	assert.Equal(t, "固定窗口按分钟计数，超过阈值即拒绝 [1]。", msgs[1].Content)
	assert.False(t, msgs[1].Interrupted)
	assert.False(t, msgs[1].Continuing)
	require.Len(t, store.cites[a.ID], 1)
	assert.Equal(t, int64(20), store.cites[a.ID][0].ChunkID)

	req := stream.request()
	assert.Contains(t, req.Prompt, "已生成但因连接中断的回答")
	assert.Contains(t, req.Prompt, "固定窗口按分钟计数")
	assert.Contains(t, req.System, "【续写任务】")
}

// 续写中途断流：已追加内容与原回答合并落库，保持 interrupted，error 带同一消息 ID。
func TestContinueMidStreamErrorStaysInterrupted(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	_ = store.message(c.ID, model.MsgRoleUser, "问题")
	a := store.message(c.ID, model.MsgRoleAssistant, "前半段")
	a.Interrupted = true
	require.NoError(t, store.SaveMessage(context.Background(), a))

	stream := &fakeChatStream{deltas: []string{"，后半段"}, midErr: assert.AnError}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, &fakeChatResolver{}, &fakeChatSearch{})

	events, err := svc.Continue(context.Background(), a.ID, 100, false)
	require.NoError(t, err)
	got := drainEvents(t, events)
	require.Len(t, got, 2) // delta + error
	assert.Equal(t, "error", got[1].Type)
	assert.Equal(t, a.ID, got[1].MessageID)

	after, gerr := store.GetMessageByID(context.Background(), a.ID)
	require.NoError(t, gerr)
	assert.Equal(t, "前半段，后半段", after.Content)
	assert.True(t, after.Interrupted, "上游断流后必须仍可再次续写")
	assert.False(t, after.Continuing)
}

func TestContinueValidation(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	u := store.message(c.ID, model.MsgRoleUser, "提问")
	a := store.message(c.ID, model.MsgRoleAssistant, "已回答")
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, &fakeChatStream{}, &fakeChatResolver{}, &fakeChatSearch{})

	// 未中断 → 422
	_, err := svc.Continue(context.Background(), a.ID, 100, false)
	requireSvcCode(t, err, service.CodeValidation)

	// 已在续写 → 422（幂等占位）
	a.Interrupted = true
	a.Continuing = true
	require.NoError(t, store.SaveMessage(context.Background(), a))
	_, err = svc.Continue(context.Background(), a.ID, 100, false)
	requireSvcCode(t, err, service.CodeValidation)

	// user 消息 → 422
	a.Continuing = false
	require.NoError(t, store.SaveMessage(context.Background(), a))
	_, err = svc.Continue(context.Background(), u.ID, 100, false)
	requireSvcCode(t, err, service.CodeValidation)

	// 他人会话 → 404
	_, err = svc.Continue(context.Background(), a.ID, 200, false)
	requireSvcCode(t, err, service.CodeNotFound)
}

// 客户端断开：已生成的续写部分落库，仍标记 interrupted=true，可再次继续。
func TestContinueClientDisconnectKeepsInterrupted(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	_ = store.message(c.ID, model.MsgRoleUser, "问题")
	a := store.message(c.ID, model.MsgRoleAssistant, "前半段")
	a.Interrupted = true
	require.NoError(t, store.SaveMessage(context.Background(), a))

	stream := &fakeChatStream{deltas: []string{"续写一", "续写二"}, delay: 30 * time.Millisecond}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, &fakeChatResolver{}, &fakeChatSearch{})
	ctx, cancel := context.WithCancel(context.Background())
	events, err := svc.Continue(ctx, a.ID, 100, false)
	require.NoError(t, err)

	first := <-events
	assert.Equal(t, "delta", first.Type)
	cancel()
	for range events { // 排空
	}

	m, err := store.GetMessageByID(context.Background(), a.ID)
	require.NoError(t, err)
	assert.Contains(t, m.Content, "前半段")
	assert.True(t, m.Interrupted, "断连后半截仍标记 interrupted")
	assert.False(t, m.Continuing)
}

// ---- 会话 CRUD ----

func TestListRecentConversations(t *testing.T) {
	store := newFakeConvStore()
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, &fakeChatStream{}, &fakeChatResolver{}, &fakeChatSearch{})
	ctx := context.Background()

	mine := store.conv(100)
	store.conv(200) // 他人的不返回

	items, err := svc.ListRecent(ctx, 100, false, 0)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, mine.ID, items[0].ID)
	assert.Equal(t, int64(1), items[0].KBID)
	assert.Equal(t, "kb-1", items[0].KBName)
	assert.NotEmpty(t, items[0].UpdatedAt)
}

func TestConversationCRUD(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, &fakeChatStream{}, &fakeChatResolver{}, &fakeChatSearch{})
	ctx := context.Background()

	// 新建
	item, err := svc.CreateConversation(ctx, 1, 100)
	require.NoError(t, err)
	assert.Positive(t, item.ID)

	// 列表（仅我的）
	store.conv(200) // 他人的
	items, err := svc.ListMine(ctx, 1, 100)
	require.NoError(t, err)
	assert.Len(t, items, 2)

	// 重命名
	require.NoError(t, svc.Rename(ctx, c.ID, 100, false, "我的会话"))
	cNow, _ := store.GetConversationByID(ctx, c.ID)
	assert.Equal(t, "我的会话", *cNow.Title)

	// 重命名校验：空 / 超长
	requireSvcCode(t, svc.Rename(ctx, c.ID, 100, false, "  "), service.CodeValidation)
	requireSvcCode(t, svc.Rename(ctx, c.ID, 100, false, strings.Repeat("题", 201)), service.CodeValidation)

	// 删除（级联：消息与反馈随会话清理）
	fb := &model.Feedback{MessageID: 1, UserID: 100, Reason: 1, CreatedAt: time.Now()}
	_ = store.UpsertFeedback(ctx, fb)
	require.NoError(t, svc.Delete(ctx, c.ID, 100, false))
	_, err = store.GetConversationByID(ctx, c.ID)
	require.ErrorIs(t, err, repo.ErrNotFound)
}

// ---- 点踩反馈 ----

func TestFeedbackRules(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	u := store.message(c.ID, model.MsgRoleUser, "提问")
	a := store.message(c.ID, model.MsgRoleAssistant, "回答")
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, &fakeChatStream{}, &fakeChatResolver{}, &fakeChatSearch{})
	ctx := context.Background()

	// 仅 assistant 消息可反馈
	requireSvcCode(t, svc.Feedback(ctx, u.ID, 100, false, 1, ""), service.CodeValidation)

	// reason 非法
	requireSvcCode(t, svc.Feedback(ctx, a.ID, 100, false, 0, ""), service.CodeValidation)
	requireSvcCode(t, svc.Feedback(ctx, a.ID, 100, false, 5, ""), service.CodeValidation)

	// reason=4（其他）comment 必填
	requireSvcCode(t, svc.Feedback(ctx, a.ID, 100, false, 4, " "), service.CodeValidation)

	// 他人会话 → 404
	requireSvcCode(t, svc.Feedback(ctx, a.ID, 200, false, 1, ""), service.CodeNotFound)

	// 合法：重复覆盖（UNIQUE(message_id,user_id) 语义）
	require.NoError(t, svc.Feedback(ctx, a.ID, 100, false, 1, ""))
	fb, _ := store.GetFeedbackByUser(ctx, a.ID, 100)
	require.NotNil(t, fb)
	assert.Equal(t, int16(1), fb.Reason)
	require.NoError(t, svc.Feedback(ctx, a.ID, 100, false, 4, "换个说法"))
	fb, _ = store.GetFeedbackByUser(ctx, a.ID, 100)
	require.NotNil(t, fb)
	assert.Equal(t, int16(4), fb.Reason)
	require.NotNil(t, fb.Comment)
	assert.Equal(t, "换个说法", *fb.Comment)

	// 历史展示含反馈
	detail, err := svc.Get(ctx, c.ID, 100, false)
	require.NoError(t, err)
	for _, m := range detail.Messages {
		if m.ID == a.ID {
			require.NotNil(t, m.Feedback)
			assert.Equal(t, 4, m.Feedback.Reason)
		}
	}

	// 撤销点踩：无记录 → 404
	requireSvcCode(t, svc.DeleteFeedback(ctx, u.ID, 100), service.CodeNotFound)
	require.NoError(t, svc.DeleteFeedback(ctx, a.ID, 100))
	fb, _ = store.GetFeedbackByUser(ctx, a.ID, 100)
	assert.Nil(t, fb)
}

// ---- 引用与回答脱钩：只发回答里真正标注过的命中 ----

// 回答只引用 [2] → 只落 1 条引用、seq=1、内容对应 hits[1]。
func TestAskCitationsOnlyReferencedHits(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	search := &fakeChatSearch{hits: []service.SearchItem{
		{ChunkID: 11, DocumentID: 5, FilePath: strPtr6("a.go"), Content: "资料一"},
		{ChunkID: 12, DocumentID: 5, FilePath: strPtr6("b.go"), Content: "资料二"},
		{ChunkID: 13, DocumentID: 5, FilePath: strPtr6("c.go"), Content: "资料三"},
	}}
	stream := &fakeChatStream{deltas: []string{"依据见第 ", "[2] 段"}}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, &fakeChatResolver{}, search)

	events, err := svc.Ask(context.Background(), c.ID, 100, false, "问题")
	require.NoError(t, err)
	got := drainEvents(t, events)

	var cites []service.CitationItem
	for _, e := range got {
		if e.Type == "citations" {
			cites = e.Items
		}
	}
	require.Len(t, cites, 1, "只发被引用的命中")
	assert.Equal(t, 1, cites[0].Seq, "按回答出现顺序从 1 重新编号")
	assert.Equal(t, int64(12), cites[0].ChunkID, "内容对应 hits[1]")
	assert.Equal(t, "资料二", cites[0].Snippet)

	// 落库与 SSE 同一份 cites
	msgs, _ := store.ListMessages(context.Background(), c.ID)
	require.Len(t, msgs, 2)
	saved := store.cites[msgs[1].ID]
	require.Len(t, saved, 1)
	assert.Equal(t, int64(12), saved[0].ChunkID)
	assert.Equal(t, 1, saved[0].Seq)
}

// 检索有命中但回答一个 [n] 都没用 → citations 为空、不发 citations 帧、库里无引用行。
func TestAskNoCitationsWhenAnswerHasNoRefs(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	search := &fakeChatSearch{hits: []service.SearchItem{
		{ChunkID: 11, DocumentID: 5, FilePath: strPtr6("a.go"), Content: "资料一"},
		{ChunkID: 12, DocumentID: 5, FilePath: strPtr6("b.go"), Content: "资料二"},
	}}
	stream := &fakeChatStream{deltas: []string{"这段回答没有标注任何编号"}}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, &fakeChatResolver{}, search)

	events, err := svc.Ask(context.Background(), c.ID, 100, false, "问题")
	require.NoError(t, err)
	got := drainEvents(t, events)

	require.Len(t, got, 2, "delta + done，不发 citations 帧")
	assert.Equal(t, "delta", got[0].Type)
	assert.Equal(t, "done", got[1].Type)

	msgs, _ := store.ListMessages(context.Background(), c.ID)
	require.Len(t, msgs, 2)
	assert.Empty(t, store.cites[msgs[1].ID], "未引用的命中不落库")
}

// 回答引用 [1][1][3]（含重复）→ 2 条引用、seq 1/2、顺序为 1 再 3。
func TestAskCitationsDedupAndReorder(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	search := &fakeChatSearch{hits: []service.SearchItem{
		{ChunkID: 11, DocumentID: 5, FilePath: strPtr6("a.go"), Content: "资料一"},
		{ChunkID: 12, DocumentID: 5, FilePath: strPtr6("b.go"), Content: "资料二"},
		{ChunkID: 13, DocumentID: 5, FilePath: strPtr6("c.go"), Content: "资料三"},
	}}
	stream := &fakeChatStream{deltas: []string{"先看 [1]，再看 [1]，最后 [3]"}}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, &fakeChatResolver{}, search)

	events, err := svc.Ask(context.Background(), c.ID, 100, false, "问题")
	require.NoError(t, err)
	got := drainEvents(t, events)

	var cites []service.CitationItem
	for _, e := range got {
		if e.Type == "citations" {
			cites = e.Items
		}
	}
	require.Len(t, cites, 2, "重复编号去重")
	assert.Equal(t, 1, cites[0].Seq)
	assert.Equal(t, int64(11), cites[0].ChunkID)
	assert.Equal(t, 2, cites[1].Seq)
	assert.Equal(t, int64(13), cites[1].ChunkID)
}

// ---- 多轮上下文 ----

func TestAskCarriesHistory(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	store.message(c.ID, model.MsgRoleUser, "第一问")
	store.message(c.ID, model.MsgRoleAssistant, "第一答")
	stream := &fakeChatStream{deltas: []string{"回答"}}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, &fakeChatResolver{}, &fakeChatSearch{})

	events, err := svc.Ask(context.Background(), c.ID, 100, false, "第二问")
	require.NoError(t, err)
	drainEvents(t, events)

	req := stream.request()
	assert.Contains(t, req.Prompt, "第一问")
	assert.Contains(t, req.Prompt, "第一答")
	assert.Contains(t, req.Prompt, "第二问")
}

// ---- 输出校验与重试（引用编号越界 → 重新生成一次） ----

func TestAskRetriesOnOutOfBoundsCitation(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	search := &fakeChatSearch{hits: []service.SearchItem{
		{ChunkID: 11, DocumentID: 5, FilePath: strPtr6("a.go"), Content: "资料一"},
	}}
	// 第一轮引用 [9] 越界 → 重试；第二轮正常
	stream := &fakeChatStream{attempts: [][]string{
		{"这是错误的", "回答 [9]"},
		{"正确回答 ", "[1]"},
	}}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, &fakeChatResolver{}, search)

	events, err := svc.Ask(context.Background(), c.ID, 100, false, "问题")
	require.NoError(t, err)
	got := drainEvents(t, events)

	// 第一次尝试的增量 → reset（前端清空）→ 第二次尝试的增量 → citations + done
	types := make([]string, 0, len(got))
	for _, e := range got {
		types = append(types, e.Type)
	}
	assert.Equal(t, []string{"delta", "delta", "reset", "delta", "delta", "citations", "done"}, types,
		"重新生成前发 reset：前端是纯追加，不清空会看到两份答案拼接")

	// 落库为第二轮（正常）回答
	msgs, _ := store.ListMessages(context.Background(), c.ID)
	require.Len(t, msgs, 2)
	assert.Equal(t, "正确回答 [1]", msgs[1].Content)
	assert.Equal(t, 2, stream.calls, "调用了两次流式生成")
}

func TestAskNoRetryWhenCitationValid(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	search := &fakeChatSearch{hits: []service.SearchItem{
		{ChunkID: 11, DocumentID: 5, FilePath: strPtr6("a.go"), Content: "资料一"},
	}}
	stream := &fakeChatStream{deltas: []string{"依据 [1] 的回答"}}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, &fakeChatResolver{}, search)

	events, err := svc.Ask(context.Background(), c.ID, 100, false, "问题")
	require.NoError(t, err)
	got := drainEvents(t, events)
	require.Len(t, got, 3) // delta + citations + done
	assert.Equal(t, 1, stream.calls, "编号合法不重试")
}

// ---- 辅助 ----

func requireSvcCode(t *testing.T, err error, code string, msgAndArgs ...any) {
	t.Helper()
	require.Error(t, err, msgAndArgs...)
	var se *service.ServiceError
	require.ErrorAs(t, err, &se, msgAndArgs...)
	assert.Equal(t, code, se.Code, msgAndArgs...)
}

// ---- 对话模型选择（一期） ----

// fakeChatEntryResolver 同时实现默认解析与按条目解析。
type fakeChatEntryResolver struct {
	fakeChatResolver
	entries map[int64]llm.ResolvedConfig
	err     error
}

func (f *fakeChatEntryResolver) ResolveChatEntry(_ context.Context, _ int64, entryID int64) (llm.ResolvedConfig, error) {
	if f.err != nil {
		return llm.ResolvedConfig{}, f.err
	}
	cfg, ok := f.entries[entryID]
	if !ok {
		return llm.ResolvedConfig{}, service.NewServiceError(service.CodeNotFound, "模型不存在")
	}
	return cfg, nil
}

func int64Ptr(v int64) *int64 { return &v }

func TestAskWithModelEntry(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	resolver := &fakeChatEntryResolver{entries: map[int64]llm.ResolvedConfig{
		17: {EntryID: 17, ModelName: "my-model", BaseURL: "https://x/v1", APIKey: "k"},
	}}
	stream := &fakeChatStream{deltas: []string{"回答"}}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, resolver, &fakeChatSearch{})

	events, err := svc.AskWithModel(context.Background(), c.ID, 100, false, "问题", int64Ptr(17))
	require.NoError(t, err)
	drainEvents(t, events)

	msgs, _ := store.ListMessages(context.Background(), c.ID)
	require.Len(t, msgs, 2)
	require.NotNil(t, msgs[1].ModelEntryID)
	assert.Equal(t, int64(17), *msgs[1].ModelEntryID, "回答须记录所选模型条目")
}

func TestModelSelectionDisabledFallsBackToSystemDefault(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	resolver := &fakeChatEntryResolver{entries: map[int64]llm.ResolvedConfig{
		17: {EntryID: 17, ModelName: "private-model"},
	}}
	stream := &fakeChatStream{deltas: []string{"回答"}}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, resolver, &fakeChatSearch{})
	svc.SetModelSelectionGate(func(context.Context, string) bool { return false })

	events, err := svc.AskWithModel(context.Background(), c.ID, 100, false, "问题", int64Ptr(17))
	require.NoError(t, err)
	drainEvents(t, events)

	msgs, _ := store.ListMessages(context.Background(), c.ID)
	require.Len(t, msgs, 2)
	require.NotNil(t, msgs[1].ModelEntryID)
	assert.Equal(t, int64(7), *msgs[1].ModelEntryID, "关闭选择后应使用系统默认条目")
	assert.Equal(t, int64(7), stream.lastCfg.EntryID, "流式请求应使用默认配置条目")
}

func TestAskWithInvalidModelDoesNotPersist(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	resolver := &fakeChatEntryResolver{err: service.NewServiceError(service.CodeNotFound, "模型不存在")}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, &fakeChatStream{}, resolver, &fakeChatSearch{})

	_, err := svc.AskWithModel(context.Background(), c.ID, 100, false, "问题", int64Ptr(99))
	requireSvcCode(t, err, service.CodeNotFound)
	msgs, _ := store.ListMessages(context.Background(), c.ID)
	assert.Empty(t, msgs, "非法模型不得产生提问消息")
}

func TestRegenerateUsesRecordedModel(t *testing.T) {
	store := newFakeConvStore()
	c := store.conv(100)
	_ = store.message(c.ID, model.MsgRoleUser, "问题")
	a := store.message(c.ID, model.MsgRoleAssistant, "旧回答")
	recorded := int64(8)
	a.ModelEntryID = &recorded
	require.NoError(t, store.SaveMessage(context.Background(), a))

	resolver := &fakeChatEntryResolver{entries: map[int64]llm.ResolvedConfig{
		8: {EntryID: 8, ModelName: "recorded-model"},
	}}
	stream := &fakeChatStream{deltas: []string{"新回答"}}
	svc := newChatSvc(store, &fakeChatMembers{role: 1}, stream, resolver, &fakeChatSearch{})

	events, err := svc.Regenerate(context.Background(), a.ID, 100, false)
	require.NoError(t, err)
	drainEvents(t, events)

	msgs, _ := store.ListMessages(context.Background(), c.ID)
	require.Len(t, msgs, 2)
	require.NotNil(t, msgs[1].ModelEntryID)
	assert.Equal(t, int64(8), *msgs[1].ModelEntryID, "未显式指定时沿用原回答模型")
}
