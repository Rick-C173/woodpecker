package handler_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
)

// P2-9：POST /messages/:m/regenerate 必须挂与 messages/continue 同档的 10 次/分钟限流，
// 不得让脚本绕开提问限流刷 LLM。
func TestRegenerateRateLimit(t *testing.T) {
	h, token, kbID := newChatEnv(t)
	_, body := post(t, h.ts, "/api/v1/kbs/"+i64(kbID)+"/conversations", token, nil)
	convID := int64(body["id"].(float64))

	// 先产生一条真实 assistant 消息用于重新生成（10 次内完成提问 + 重生成前的消息准备）
	askPath := "/api/v1/conversations/" + i64(convID) + "/messages"
	sc, _, raw := postSSE(t, h.ts, askPath, token, `{"content":"初始问题"}`)
	if sc != 200 {
		t.Fatalf("初始提问失败: %d %s", sc, raw)
	}
	events := parseSSE(t, raw)
	var msgID int64
	for _, ev := range events {
		if ev.event == "done" {
			m := map[string]any{}
			if json.Unmarshal([]byte(ev.data), &m) == nil {
				msgID = int64(m["message_id"].(float64))
			}
		}
	}
	if msgID == 0 {
		t.Fatalf("未拿到 assistant message_id: %s", raw)
	}

	path := "/api/v1/messages/" + i64(msgID) + "/regenerate"
	status := make([]int, 0, 11)
	for i := 0; i < 11; i++ {
		code, _, _ := postSSE(t, h.ts, path, token, "")
		status = append(status, code)
	}
	for i, code := range status[:10] {
		assert.Equal(t, 200, code, "前 10 次重新生成应放行，第 %d 次=%d", i+1, code)
	}
	assert.Equal(t, 429, status[10], "第 11 次重新生成必须限流 429")
}
