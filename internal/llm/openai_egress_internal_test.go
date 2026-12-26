package llm

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// P2-2：PublicEgressOnly 必须禁用环境代理（Proxy == nil），并对重定向做协议/降级/内网/次数校验。
func TestPublicEgressOnlyDisablesProxyAndChecksRedirect(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://proxy.corp.internal:8080")
	t.Setenv("HTTPS_PROXY", "http://proxy.corp.internal:8080")
	t.Setenv("NO_PROXY", "")

	p := NewOpenAIProvider()
	hc := p.httpClient(ResolvedConfig{PublicEgressOnly: true, BaseURL: "https://public.example.com/v1"}, 0)
	tr, ok := hc.Transport.(*http.Transport)
	require.True(t, ok)
	assert.Nil(t, tr.Proxy, "PublicEgressOnly 必须为 transport.Proxy = nil，防止环境代理绕过目标 IP 校验")
	require.NotNil(t, hc.CheckRedirect)

	// 管理员自有模型（非 PublicEgressOnly）保持默认代理行为与默认重定向策略
	adminHC := p.httpClient(ResolvedConfig{BaseURL: "http://ollama.internal:11434/v1"}, 0)
	adminTr := adminHC.Transport.(*http.Transport)
	assert.NotNil(t, adminTr.Proxy, "平台管理员模型仍允许按环境代理出网")
	assert.Nil(t, adminHC.CheckRedirect)

	// 重定向校验分支
	via1 := []*http.Request{{URL: mustURL(t, "https://public.example.com/v1/chat")}}
	cases := []struct {
		name string
		req  string
		via  []*http.Request
		want bool
	}{
		{"同 https 正常跳转", "https://public.example.com/v1/other", via1, true},
		{"https 降级 http 拒绝", "http://public.example.com/v1/other", via1, false},
		{"跳转回环 IP 拒绝", "https://127.0.0.1/token", via1, false},
		{"跳转内网 IP 拒绝", "https://10.0.0.5/token", via1, false},
		{"跳转云元数据链路本地拒绝", "https://169.254.169.254/latest", via1, false},
		{"跳转 localhost 拒绝", "https://localhost/admin", via1, false},
		{"跳转 .internal 拒绝", "https://db.internal/admin", via1, false},
		{"跳转非 http 协议拒绝", "file:///etc/passwd", via1, false},
		{"跳转缺少主机名拒绝", "https:///path", via1, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkPublicModelRedirect(&http.Request{URL: mustURL(t, tc.req)}, tc.via)
			if tc.want {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
			}
		})
	}

	// 超出跳转次数上限
	many := make([]*http.Request, maxModelRedirects)
	for i := range many {
		many[i] = &http.Request{URL: mustURL(t, "https://public.example.com/a")}
	}
	err := checkPublicModelRedirect(&http.Request{URL: mustURL(t, "https://public.example.com/b")}, many)
	require.Error(t, err)
}

func mustURL(t *testing.T, raw string) *url.URL {
	u, err := url.Parse(raw)
	require.NoError(t, err)
	return u
}

// P3-5：上游流末尾 usage 帧透传为 ChatDelta.Usage。
func TestChatStreamUsagePassthrough(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"你好\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":123,\"completion_tokens\":7}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer ts.Close()

	ch, err := NewOpenAIProvider().ChatStream(context.Background(),
		ResolvedConfig{BaseURL: ts.URL, APIKey: "k", ModelName: "m"}, ChatRequest{Prompt: "hi"})
	require.NoError(t, err)
	var content string
	var gotUsage *TokenUsage
	for d := range ch {
		content += d.Content
		if d.Usage != nil {
			gotUsage = d.Usage
		}
	}
	assert.Equal(t, "你好", content)
	require.NotNil(t, gotUsage, "上游 usage 帧必须透传给消费方")
	assert.Equal(t, 123, gotUsage.PromptTokens)
	assert.Equal(t, 7, gotUsage.CompletionTokens)
}
