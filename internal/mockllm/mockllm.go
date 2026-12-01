// Package mockllm 提供一个 OpenAI 兼容的确定性模型服务（P2-C E2E 专用）：
//   - /v1/chat/completions：固定回答（含 E2E 断言关键词与 [1] 引用）；
//   - /v1/embeddings：固定 1024 维单位向量（所有文本相同，保证检索命中）；
//   - /v1/rerank：按文档顺序递减分数。
//
// 仅用于 CI/本地 E2E，不参与生产运行；不校验 API Key。
package mockllm

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	// ChatAnswer E2E 冒烟断言的关键词 + 引用编号。
	ChatAnswer = "啄木鸟冒烟：这是 mock 模型的确定性回答 [1]。"
	// EmbeddingDims 与 chunks.embedding vector(1024) 对齐。
	EmbeddingDims = 1024
)

// Handler 返回 mock 模型服务路由。
func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/v1/chat/completions", handleChat)
	mux.HandleFunc("/v1/embeddings", handleEmbeddings)
	mux.HandleFunc("/v1/rerank", handleRerank)
	return mux
}

type chatRequest struct {
	Model  string `json:"model"`
	Stream bool   `json:"stream"`
}

func handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req chatRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	if !req.Stream {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":      "mock-chat",
			"object":  "chat.completion",
			"created": time.Now().Unix(),
			"model":   req.Model,
			"choices": []map[string]any{{
				"index":         0,
				"message":       map[string]string{"role": "assistant", "content": ChatAnswer},
				"finish_reason": "stop",
			}},
		})
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher, _ := w.(http.Flusher)

	// 分两段输出，覆盖 SSE 增量解析路径。
	parts := []string{"啄木鸟冒烟：这是 mock 模型的", "确定性回答 [1]。"}
	for _, p := range parts {
		payload := map[string]any{
			"id":      "mock-chat",
			"object":  "chat.completion.chunk",
			"created": time.Now().Unix(),
			"model":   req.Model,
			"choices": []map[string]any{{
				"index":         0,
				"delta":         map[string]string{"content": p},
				"finish_reason": nil,
			}},
		}
		writeSSE(w, payload)
		if flusher != nil {
			flusher.Flush()
		}
	}
	writeSSE(w, map[string]any{
		"id":      "mock-chat",
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   req.Model,
		"choices": []map[string]any{{
			"index":         0,
			"delta":         map[string]any{},
			"finish_reason": "stop",
		}},
	})
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

type embeddingsRequest struct {
	Input json.RawMessage `json:"input"`
	Model string          `json:"model"`
}

func handleEmbeddings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req embeddingsRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	inputs := parseEmbeddingInputs(req.Input)
	data := make([]map[string]any, len(inputs))
	for i := range inputs {
		data[i] = map[string]any{
			"object":    "embedding",
			"index":     i,
			"embedding": unitVector(),
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"object": "list",
		"data":   data,
		"model":  req.Model,
		"usage":  map[string]int{"prompt_tokens": len(inputs), "total_tokens": len(inputs)},
	})
}

// parseEmbeddingInputs 兼容字符串与字符串数组两种 OpenAI embeddings 输入。
func parseEmbeddingInputs(raw json.RawMessage) []string {
	var arr []string
	if err := json.Unmarshal(raw, &arr); err == nil {
		return arr
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return []string{s}
	}
	return nil
}

func unitVector() []float32 {
	v := make([]float32, EmbeddingDims)
	v[0] = 1
	return v
}

type rerankRequest struct {
	Model     string   `json:"model"`
	Query     string   `json:"query"`
	Documents []string `json:"documents"`
	TopN      int      `json:"top_n"`
}

func handleRerank(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req rerankRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	results := make([]map[string]any, len(req.Documents))
	for i := range req.Documents {
		results[i] = map[string]any{
			"index":           i,
			"relevance_score": 1.0 - float64(i)*0.01,
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
}

func writeSSE(w http.ResponseWriter, payload any) {
	b, _ := json.Marshal(payload)
	_, _ = fmt.Fprintf(w, "data: %s\n\n", strings.TrimSpace(string(b)))
}
