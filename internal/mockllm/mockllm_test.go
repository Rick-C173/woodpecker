package mockllm

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
)

// P2-C：mock 服务必须与生产 llm.OpenAIProvider 契约兼容（chat 流式 + embeddings 维度）。
func TestMockLLMProviderContract(t *testing.T) {
	ts := httptest.NewServer(Handler())
	t.Cleanup(ts.Close)

	provider := llm.NewOpenAIProvider()
	cfg := llm.ResolvedConfig{BaseURL: ts.URL + "/v1", ModelName: "mock-chat", APIKey: "mock"}

	ch, err := provider.ChatStream(context.Background(), cfg, llm.ChatRequest{System: "s", Prompt: "p"})
	require.NoError(t, err)
	var answer strings.Builder
	for d := range ch {
		answer.WriteString(d.Content)
	}
	assert.Contains(t, answer.String(), "啄木鸟冒烟")
	assert.Contains(t, answer.String(), "[1]")

	vecs, err := provider.Embed(context.Background(), llm.ResolvedConfig{
		BaseURL: ts.URL + "/v1", ModelName: "mock-embedding", APIKey: "mock",
	}, []string{"a", "b"})
	require.NoError(t, err)
	require.Len(t, vecs, 2)
	require.Len(t, vecs[0], EmbeddingDims)
	assert.Equal(t, vecs[0], vecs[1], "所有文本使用固定向量，保证 E2E 检索稳定")
}
