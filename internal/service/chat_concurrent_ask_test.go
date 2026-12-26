package service_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
	"woodpecker/internal/model"
	"woodpecker/internal/service"
)

type gatedAskStreamer struct {
	entered chan struct{}
	release chan struct{}
	calls   atomic.Int32
	once    sync.Once
}

func (g *gatedAskStreamer) ChatStream(ctx context.Context, _ llm.ResolvedConfig, _ llm.ChatRequest) (<-chan llm.ChatDelta, error) {
	g.calls.Add(1)
	ch := make(chan llm.ChatDelta, 1)
	go func() {
		defer close(ch)
		g.once.Do(func() { close(g.entered) })
		select {
		case <-g.release:
		case <-ctx.Done():
			return
		}
		select {
		case ch <- llm.ChatDelta{Content: "回答正文"}:
		case <-ctx.Done():
		}
	}()
	return ch, nil
}

// TestConcurrentAskSameConversationRejected 同一会话已有未完成的新提问生成时，拒绝第二个并发新提问：
// 防止 U1,U2,A2,A1 按完成顺序落库交错（id 序不等于提问序），继而导致 UserMessageBefore/Regenerate 错配问题。
func TestConcurrentAskSameConversationRejected(t *testing.T) {
	store := newFakeConvStore()
	conv := &model.Conversation{KBID: 1, UserID: 100}
	require.NoError(t, store.CreateConversation(context.Background(), conv))

	gs := &gatedAskStreamer{entered: make(chan struct{}), release: make(chan struct{})}
	var closeOnce sync.Once
	closeRelease := func() { closeOnce.Do(func() { close(gs.release) }) }
	t.Cleanup(closeRelease)

	svc := service.NewChatService(store, &fakeChatMembers{role: 1}, &fakeChatResolver{}, gs, &fakeChatSearch{})

	ch1, err1 := svc.Ask(context.Background(), conv.ID, 100, false, "第一问 UNIQUE_Q1")
	require.NoError(t, err1)
	select {
	case <-gs.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("第一次 Ask 未进入模型流")
	}

	ch2, err2 := svc.Ask(context.Background(), conv.ID, 100, false, "第二问 UNIQUE_Q2")
	closeRelease()

	drainEvents(t, ch1)
	if ch2 != nil {
		drainEvents(t, ch2)
	}

	require.Error(t, err2, "同一会话上一条提问仍在生成时，第二个并发 Ask 应被同步拒绝")
	assert.Nil(t, ch2)

	rows, err := store.ListMessages(context.Background(), conv.ID)
	require.NoError(t, err)
	var userMsgs int
	for _, r := range rows {
		if r.Role == model.MsgRoleUser {
			userMsgs++
		}
	}
	assert.Equal(t, 1, userMsgs, "被拒绝的并发 Ask 不应落第二条 user 消息造成轮次交错")
}
