package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
	"woodpecker/internal/metrics"
	"woodpecker/internal/service"
)

// 同会话未完成 Ask 的第二次并发请求属于进入生成前 422 拒绝，不进入 qa_terminal_total 分母。
func TestQATerminalConcurrentAskRejectedNotCounted(t *testing.T) {
	st := newFakeConvStore()
	conv := st.conv(100)
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	svc := newBasicChatSvc(st, streamerFunc(func(_ context.Context, _ llm.ResolvedConfig, _ llm.ChatRequest) (<-chan llm.ChatDelta, error) {
		ch := make(chan llm.ChatDelta, 2)
		go func() {
			defer close(ch)
			close(firstEntered)
			<-releaseFirst
			ch <- llm.ChatDelta{Content: "第一次的回答[1]"}
		}()
		return ch, nil
	}), &fakeChatResolver{}, &fakeChatSearch{})

	ch1, err := svc.Ask(context.Background(), conv.ID, 100, false, "第一问")
	require.NoError(t, err)
	<-firstEntered
	// 等第一次生成进入 stream 读取阶段后发起同会话第二次 Ask：在建流前被互斥拒绝。
	time.Sleep(10 * time.Millisecond)

	beforeC := counterSnapshot(t, "woodpecker_qa_terminal_total")
	_, err2 := svc.Ask(context.Background(), conv.ID, 100, false, "并发第二问")
	require.Error(t, err2)
	requireSvcCode(t, err2, service.CodeValidation)

	close(releaseFirst)
	drainChat(ch1)

	afterC := counterSnapshot(t, "woodpecker_qa_terminal_total")
	// 只有第一次进入生成执行的请求贡献 1 次 grounded_done 终态，被拒的第二次增量为 0。
	assert.InDelta(t, 1, sumCounterAllDelta(beforeC, afterC), 0)
	assert.InDelta(t, 1, counterDelta(beforeC, afterC, "operation", metrics.QAOpAsk, "outcome", metrics.QAOutcomeGroundedDone, "code", metrics.QACodeOK), 0)
}
