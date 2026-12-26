package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeSSE(t *testing.T, w http.ResponseWriter, event string, payload any) {
	b, err := json.Marshal(payload)
	require.NoError(t, err)
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
}

// P2-7：MCP ask 收到 reset 必须清空上一版答案、引用与 sawDelta，最终只返回重试后的版本。
func TestAskHandlesResetEvent(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/conversations/1/messages", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		writeSSE(t, w, "delta", map[string]any{"content": "第一版含越界引用 [9]"})
		writeSSE(t, w, "citations", map[string]any{"items": []map[string]any{{"seq": 9, "chunk_id": 999}}})
		writeSSE(t, w, "reset", map[string]any{})
		writeSSE(t, w, "delta", map[string]any{"content": "第二版修正答案 [1]"})
		writeSSE(t, w, "citations", map[string]any{"items": []map[string]any{{"seq": 1, "chunk_id": 101}}})
		writeSSE(t, w, "done", map[string]any{"message_id": 10})
	})
	ts := newFakeBackend(t, mux)

	res, err := NewClient(ts.URL, "wpk_test", 5*time.Second).askViaConversation(context.Background(), 1, "q")
	require.NoError(t, err)
	assert.Equal(t, "第二版修正答案 [1]", res.Answer, "reset 后不得把两版答案拼接")
	assert.False(t, res.Partial)
	require.Len(t, res.Citations, 1)
	assert.Equal(t, int64(101), res.Citations[0].ChunkID, "只保留最后一版引用")
}

// P3-6：客户端 http 超时（而非外部 ctx 取消）也必须返回已读到的部分答案并标注 Partial=true。
func TestAskClientTimeoutKeepsPartialAnswer(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/conversations/1/messages", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		writeSSE(t, w, "delta", map[string]any{"content": "已生成的半截回答"})
		w.(http.Flusher).Flush()
		// 等到请求 context 因客户端超时取消后再收尾
		<-r.Context().Done()
	})
	ts := newFakeBackend(t, mux)

	res, err := NewClient(ts.URL, "wpk_test", 150*time.Millisecond).askViaConversation(context.Background(), 1, "q")
	require.Error(t, err, "超时仍返回 error 供需要感知的调用方判断")
	require.NotNil(t, res)
	assert.True(t, res.Partial)
	assert.Equal(t, "已生成的半截回答", res.Answer)
}

func TestParseToolTimeout(t *testing.T) {
	assert.Equal(t, 5*time.Minute, ParseToolTimeout("5m", DefaultToolTimeout))
	assert.Equal(t, 300*time.Second, ParseToolTimeout("300", DefaultToolTimeout))
	assert.Equal(t, DefaultToolTimeout, ParseToolTimeout("", DefaultToolTimeout))
	assert.Equal(t, DefaultToolTimeout, ParseToolTimeout("-3s", DefaultToolTimeout))
	assert.Equal(t, DefaultToolTimeout, ParseToolTimeout("bad", DefaultToolTimeout))

	t.Setenv("MCP_TOOL_TIMEOUT", "240s")
	assert.Equal(t, 240*time.Second, HTTPToolTimeout())
}
