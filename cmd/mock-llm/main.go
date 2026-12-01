// mock-llm 是 P2-C E2E 专用的 OpenAI 兼容 mock 服务（固定回答 + 固定向量）。
// 仅用于 CI/本地冒烟：go run ./cmd/mock-llm -addr 127.0.0.1:9999
package main

import (
	"flag"
	"log"
	"net/http"

	"woodpecker/internal/mockllm"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:9999", "listen address")
	flag.Parse()
	log.Printf("mock-llm listening on %s", *addr)
	if err := http.ListenAndServe(*addr, mockllm.Handler()); err != nil {
		log.Fatal(err)
	}
}
