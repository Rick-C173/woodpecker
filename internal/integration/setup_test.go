//go:build integration

// 集成测试环境准备：默认 SQLite（internal/testdb.OpenT，用例级独立库）；
// TEST_DSN 非空时走 PostgreSQL（手工对拍）。
package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"woodpecker/internal/llm"
	"woodpecker/internal/service"
	"woodpecker/internal/testdb"
)

type gormDB = gorm.DB

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	return testdb.OpenT(t)
}

func truncateAll(db *gorm.DB) {
	// SQLite 用例库天然独立；PG 对拍时仍需清表
	if err := testdb.TruncateAll(db); err != nil {
		panic(err) // 清表失败：用例数据不可信，直接终止（与 t.Fatalf 同效）
	}
}

// emptyChatSearch 集成测试检索替身：始终零命中，问答走固定回答，不依赖模型服务。
type emptyChatSearch struct{}

func (emptyChatSearch) SearchTopN(context.Context, int64, string, int) ([]service.SearchItem, error) {
	return nil, nil
}

// integrationChatStream 仅在测试误走到真实生成时返回固定文本；正常零命中问答不会调用。
type integrationChatStream struct{}

func (*integrationChatStream) ChatStream(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
	ch := make(chan llm.ChatDelta, 1)
	ch <- llm.ChatDelta{Content: "集成测试回答"}
	close(ch)
	return ch, nil
}

// sseCall 发起 SSE 请求并读取完整响应（测试回答会立即结束）。
func (e *env) sseCall(t *testing.T, method, path, token string, payload any) (int, string) {
	t.Helper()
	buf := bytes.NewBuffer(nil)
	if payload != nil {
		b, err := json.Marshal(payload)
		require.NoError(t, err)
		buf = bytes.NewBuffer(b)
	}
	req, err := http.NewRequest(method, e.ts.URL+path, buf)
	require.NoError(t, err)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w, err := e.ts.Client().Do(req)
	require.NoError(t, err)
	defer func() { _ = w.Body.Close() }()
	raw, err := io.ReadAll(w.Body)
	require.NoError(t, err)
	return w.StatusCode, string(raw)
}

// sseEventData 提取最后一个指定事件的 data JSON（不存在返回 nil）。
func sseEventData(t *testing.T, raw, event string) map[string]any {
	t.Helper()
	var found map[string]any
	for _, block := range strings.Split(raw, "\n\n") {
		var name, data string
		for _, line := range strings.Split(block, "\n") {
			if strings.HasPrefix(line, "event: ") {
				name = strings.TrimPrefix(line, "event: ")
			}
			if strings.HasPrefix(line, "data: ") {
				data = strings.TrimPrefix(line, "data: ")
			}
		}
		if name != event || data == "" {
			continue
		}
		var body map[string]any
		require.NoError(t, json.Unmarshal([]byte(data), &body))
		found = body
	}
	return found
}

// assertSSEEvent 断言原始事件流包含指定事件。
func assertSSEEvent(t *testing.T, raw, event string) {
	t.Helper()
	require.Contains(t, raw, "event: "+event+"\n")
}

// createDefaultChatModel 准备一个默认对话条目。问答在零命中时不会真正请求模型，
// 但服务在检索前仍会解析默认配置，因此必须存在可用条目。
func (e *env) createDefaultChatModel(t *testing.T, adminToken string) int64 {
	t.Helper()
	sc, body := e.call(t, "POST", "/api/v1/admin/platform/model-services", adminToken, map[string]any{
		"name": "IT-LLM", "base_url": "http://127.0.0.1:9/v1", "api_key": "sk-it-secret",
	})
	require.Equal(t, 201, sc, body)
	svcID := int64(body["id"].(float64))
	sc, body = e.call(t, "POST", "/api/v1/admin/platform/model-entries", adminToken, map[string]any{
		"service_id": svcID, "purpose": "chat", "model_name": "it-chat", "is_default": true,
	})
	require.Equal(t, 201, sc, body)
	return int64(body["id"].(float64))
}
