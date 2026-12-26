package service_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
	"woodpecker/internal/model"
	"woodpecker/internal/service"
)

type sseRStoreHook struct {
	service.ConvStore
	saveFn    func(ctx context.Context, m *model.Message, genVersion int64, cs []model.MessageCitation, clearFeedbacks bool) (bool, error)
	releaseFn func(ctx context.Context, messageID, genVersion int64) error
}

func (w *sseRStoreHook) SaveGeneratedMessage(ctx context.Context, m *model.Message, genVersion int64, cs []model.MessageCitation, clearFeedbacks bool) (bool, error) {
	if w.saveFn != nil {
		return w.saveFn(ctx, m, genVersion, cs, clearFeedbacks)
	}
	return w.ConvStore.SaveGeneratedMessage(ctx, m, genVersion, cs, clearFeedbacks)
}

func (w *sseRStoreHook) ReleaseGeneration(ctx context.Context, messageID, genVersion int64) error {
	if w.releaseFn != nil {
		return w.releaseFn(ctx, messageID, genVersion)
	}
	return w.ConvStore.ReleaseGeneration(ctx, messageID, genVersion)
}

type sseRStaticResolver struct {
	cfg llm.ResolvedConfig
}

func (r sseRStaticResolver) GetDefault(context.Context, int16) (llm.ResolvedConfig, error) {
	return r.cfg, nil
}

func seedInterruptedAnswer(t *testing.T, store *fakeConvStore, content string, cites []model.MessageCitation) *model.Message {
	t.Helper()
	ctx := context.Background()
	conv := &model.Conversation{KBID: 1, UserID: 100}
	require.NoError(t, store.CreateConversation(ctx, conv))
	require.NoError(t, store.CreateMessage(ctx, &model.Message{ConversationID: conv.ID, Role: model.MsgRoleUser, Content: "原问题", CreatedAt: time.Now()}))
	m := &model.Message{
		ConversationID: conv.ID, Role: model.MsgRoleAssistant, Content: content, Interrupted: true, CreatedAt: time.Now(),
	}
	require.NoError(t, store.CreateMessage(ctx, m))
	for i := range cites {
		cites[i].MessageID = m.ID
	}
	store.cites[m.ID] = append([]model.MessageCitation(nil), cites...)
	return m
}

func TestContinuePreservesSpaceAndOldCitation(t *testing.T) {
	snippet := "old source snippet"
	oldFile := "old.md"
	oldCites := []model.MessageCitation{{
		Seq: 1, SourceIndex: 1, DocumentID: 111, ChunkID: 1111,
		FilePath: &oldFile, Snippet: &snippet,
	}}

	t.Run("new hit order changed keeps old [1] bound to original chunk and keeps leading space", func(t *testing.T) {
		store := newFakeConvStore()
		m := seedInterruptedAnswer(t, store, "见 [1]，步骤是", oldCites)
		search := &fakeChatSearch{hits: []service.SearchItem{
			{ChunkID: 2222, DocumentID: 222, FilePath: strPtr6("new.md"), Content: "完全不同的新资料"},
		}}
		stream := &fakeChatStream{deltas: []string{" return true"}}
		svc := service.NewChatService(store, &fakeChatMembers{role: 1}, &fakeChatResolver{}, stream, search)
		ctx := context.Background()

		ch, err := svc.Continue(ctx, m.ID, 100, false)
		require.NoError(t, err)
		_ = drainEvents(t, ch)

		got, err := store.GetMessageByID(ctx, m.ID)
		require.NoError(t, err)
		assert.Equal(t, "见 [1]，步骤是 return true", got.Content, "续写前导空格不得被 TrimLeft 删掉（SSE delta 已原样发给客户端）")
		assert.False(t, got.Interrupted)
		require.NotEmpty(t, store.cites[m.ID])
		assert.Equal(t, int64(1111), store.cites[m.ID][0].ChunkID, "旧正文 [1] 必须继续指向原资料 chunk 1111，不能错绑到新检索第 1 条 chunk 2222")
	})

	t.Run("zero new search hits does not wipe old citations referenced by text", func(t *testing.T) {
		store := newFakeConvStore()
		m := seedInterruptedAnswer(t, store, "见 [1]，步骤是", oldCites)
		search := &fakeChatSearch{empty: true}
		stream := &fakeChatStream{deltas: []string{"，后续补充完成"}}
		svc := service.NewChatService(store, &fakeChatMembers{role: 1}, &fakeChatResolver{}, stream, search)
		ctx := context.Background()

		ch, err := svc.Continue(ctx, m.ID, 100, false)
		require.NoError(t, err)
		_ = drainEvents(t, ch)

		got, err := store.GetMessageByID(ctx, m.ID)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Contains(t, got.Content, "[1]", "旧前缀的 [1] 标注保留在正文中")
		require.NotEmpty(t, store.cites[m.ID], "正文仍含 [1] 且续写正常完成，旧引用不得被本次零命中清空")
		assert.Equal(t, int64(1111), store.cites[m.ID][0].ChunkID)
	})
}

func TestContinueCitationFakeStoreKeepsSourceIndex(t *testing.T) {
	store := newFakeConvStore()
	m := seedInterruptedAnswer(t, store, "见 [1]，未完", []model.MessageCitation{{
		Seq: 1, SourceIndex: 1, DocumentID: 111, ChunkID: 1111,
	}})
	rows, err := store.ListMessages(context.Background(), m.ConversationID)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.Len(t, rows[1].Citations, 1)
	assert.Equal(t, 1, rows[1].Citations[0].SourceIndex, "fakeConvStore.ListMessages 必须与真 repo 一致回填 SourceIndex")
}

func TestContinueErrorFrameAfterLeaseReleased(t *testing.T) {
	store := newFakeConvStore()
	m := seedInterruptedAnswer(t, store, "半截 [1]", nil)
	search := &fakeChatSearch{err: errors.New("retrieval backend down")}

	var released atomic.Bool
	hook := &sseRStoreHook{ConvStore: store}
	hook.releaseFn = func(ctx context.Context, messageID, genVersion int64) error {
		err := store.ReleaseGeneration(ctx, messageID, genVersion)
		released.Store(true)
		return err
	}
	svc := service.NewChatService(hook, &fakeChatMembers{role: 1}, &fakeChatResolver{}, &fakeChatStream{}, search)

	ch, err := svc.Continue(context.Background(), m.ID, 100, false)
	require.NoError(t, err)
	releasedAtErrorEvent := false
	sawError := false
	for e := range ch {
		if e.Type == "error" {
			sawError = true
			releasedAtErrorEvent = released.Load()
		}
	}
	require.True(t, sawError, "检索失败应发 error 终态帧")
	assert.True(t, releasedAtErrorEvent, "客户端收到终态 error 时本次生成占位必须已经释放，否则立即重试会撞 422")
}

func TestAskSaveErrorDoesNotLeakSQLState(t *testing.T) {
	store := newFakeConvStore()
	conv := &model.Conversation{KBID: 1, UserID: 100}
	require.NoError(t, store.CreateConversation(context.Background(), conv))
	hook := &sseRStoreHook{ConvStore: store, saveFn: func(context.Context, *model.Message, int64, []model.MessageCitation, bool) (bool, error) {
		return false, errors.New(`ERROR: insert or update on table "messages" violates foreign key constraint "fk_x" (SQLSTATE 23503)`)
	}}
	svc := service.NewChatService(hook, &fakeChatMembers{role: 1}, &fakeChatResolver{},
		&fakeChatStream{deltas: []string{"正常回答内容"}}, &fakeChatSearch{})

	ch, err := svc.Ask(context.Background(), conv.ID, 100, false, "测试问题")
	require.NoError(t, err)
	var internalErr *service.ChatEvent
	for _, e := range drainEvents(t, ch) {
		if e.Type == "error" && e.Code == "INTERNAL" {
			cp := e
			internalErr = &cp
		}
	}
	require.NotNil(t, internalErr, "落库异常应发 INTERNAL 错误帧")
	assert.NotContains(t, internalErr.Message, "SQLSTATE", "SSE 不得向客户端泄露原始 SQL 报错/SQLSTATE")
	assert.NotContains(t, internalErr.Message, "23503")
	assert.NotContains(t, internalErr.Message, "violates")
}

func TestAskFinishReasonLengthPersistedAsInterrupted(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"id\":\"x\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"回答写到一半突然截断\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"id\":\"x\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"length\"}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer upstream.Close()

	store := newFakeConvStore()
	conv := &model.Conversation{KBID: 1, UserID: 100}
	require.NoError(t, store.CreateConversation(context.Background(), conv))

	provider := llm.NewOpenAIProvider()
	provider.HTTPClient = upstream.Client()
	resolver := sseRStaticResolver{cfg: llm.ResolvedConfig{BaseURL: upstream.URL, APIKey: "k", ModelName: "m", Params: `{"temperature":0.3}`}}
	svc := service.NewChatService(store, &fakeChatMembers{role: 1}, resolver, provider, &fakeChatSearch{})

	ch, err := svc.Ask(context.Background(), conv.ID, 100, false, "写一份很长的总结")
	require.NoError(t, err)
	var sawDone bool
	for e := range ch {
		if e.Type == "done" {
			sawDone = true
		}
	}
	assert.True(t, sawDone, "截断落库后应发 done 让前端刷新权威历史并展示 Continue 入口")

	rows, err := store.ListMessages(context.Background(), conv.ID)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assistant := rows[1]
	assert.Contains(t, assistant.Content, "回答写到一半突然截断")
	assert.True(t, assistant.Interrupted, "finish_reason=length 是输出上限截断，必须落 interrupted=true 使用户可以继续生成，不能标完整封死 Continue")
}
