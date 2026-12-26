package mcpserver

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mcpCiteBearerRT struct{}

func (mcpCiteBearerRT) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set("Authorization", "Bearer wpk_cite_test")
	return http.DefaultTransport.RoundTrip(r)
}

func TestMCPAskCitationLabelUsesSourceIndex(t *testing.T) {
	t.Run("out of order citations match body numbers", func(t *testing.T) {
		backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/conversations") {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"id":10,"kb_id":1,"title":""}`))
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "event: delta\ndata: {\"content\":\"方案B更好 [2]，方案A见 [1]。\"}\n\n")
			fmt.Fprint(w, "event: citations\ndata: {\"items\":[{\"seq\":1,\"source_index\":2,\"document_id\":22,\"chunk_id\":202,\"file_path\":\"b.go\"},{\"seq\":2,\"source_index\":1,\"document_id\":11,\"chunk_id\":101,\"file_path\":\"a.go\"}]}\n\n")
			fmt.Fprint(w, "event: done\ndata: {\"message_id\":99}\n\n")
		}))
		defer backend.Close()

		mcpSrv := httptest.NewServer(NewHTTPHandlerWithTimeout(backend.URL, false, 0))
		defer mcpSrv.Close()
		ctx := context.Background()
		cli := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil)
		conn, err := cli.Connect(ctx, &mcp.StreamableClientTransport{
			Endpoint: mcpSrv.URL, HTTPClient: &http.Client{Transport: mcpCiteBearerRT{}},
		}, nil)
		require.NoError(t, err)
		defer func() { _ = conn.Close() }()

		res, err := conn.CallTool(ctx, &mcp.CallToolParams{Name: "ask", Arguments: map[string]any{"kb_id": 1, "question": "哪个方案好"}})
		require.NoError(t, err)
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		out := sb.String()
		assert.Contains(t, out, "\n[2] b.go", "正文 [2] 必须对应引用列表里的 [2] b.go（source_index=2）")
		assert.Contains(t, out, "\n[1] a.go", "正文 [1] 必须对应引用列表里的 [1] a.go（source_index=1）")
		assert.NotContains(t, out, "\n[1] b.go")
	})

	t.Run("single non-first citation keeps its number", func(t *testing.T) {
		backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/conversations") {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"id":11,"kb_id":1,"title":""}`))
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "event: delta\ndata: {\"content\":\"详见 [2]。\"}\n\n")
			fmt.Fprint(w, "event: citations\ndata: {\"items\":[{\"seq\":1,\"source_index\":2,\"document_id\":22,\"chunk_id\":202,\"file_path\":\"b.go\"}]}\n\n")
			fmt.Fprint(w, "event: done\ndata: {\"message_id\":100}\n\n")
		}))
		defer backend.Close()
		mcpSrv := httptest.NewServer(NewHTTPHandlerWithTimeout(backend.URL, false, 0))
		defer mcpSrv.Close()

		ctx := context.Background()
		cli := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil)
		conn, err := cli.Connect(ctx, &mcp.StreamableClientTransport{
			Endpoint: mcpSrv.URL, HTTPClient: &http.Client{Transport: mcpCiteBearerRT{}},
		}, nil)
		require.NoError(t, err)
		defer func() { _ = conn.Close() }()

		res, err := conn.CallTool(ctx, &mcp.CallToolParams{Name: "ask", Arguments: map[string]any{"kb_id": 1, "question": "在哪"}})
		require.NoError(t, err)
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		assert.Contains(t, sb.String(), "\n[2] b.go", "只引用 [2] 时引用列表也应标 [2] 而非重排后的 [1]")
		assert.NotContains(t, sb.String(), "\n[1] b.go")
	})
}
