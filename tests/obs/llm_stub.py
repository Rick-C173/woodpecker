#!/usr/bin/env python3
"""NB-4 AC-10 L2 可控 OpenAI 兼容模型桩（仅 Python 3 标准库）。

用途：在没有外部真实模型 Key、也不依赖 R1 E-03 mock 故障注入后缀的前提下，为 AC-10 L2
产生确定性的 llm_chat / llm_embed / llm_rerank 成功、错误、超时与检索零命中输入。
所有触发逻辑只存在于本测试桩内，Woodpecker 被测代码不感知任何标记，业务分支原样执行。

请求标记（由测试流量脚本放入查询/提问文本；匹配最后一条 user 消息或 embeddings input）：
  Embedding (/v1/embeddings)：
    [[EMBED_500]]      -> HTTP 500（llm_embed outcome=error）
    [[ZERO_VEC]]       -> 返回正交单位向量 e_1=[0,1,0,...]（与夹具 chunk 的 e_0=[1,0,...] 余弦距离=1）
  Chat (/v1/chat/completions)：
    [[CHAT_500]]          -> 建流即 HTTP 500（llm_chat error；问答 failed/LLM_001）
    [[CHAT_MIDSTREAM_ERR]]-> 先输出一个非空 delta 再写坏 SSE JSON 并断开（流中途 error）
    [[CHAT_EMPTY]]        -> 0 内容 finish stop + [DONE]（llm_chat 流正常结束但问答空流 LLM_002）
    [[CHAT_TIMEOUT]]      -> 首字节前睡眠 slow_seconds（触发客户端 ctx deadline）
    [[CHAT_NOCITE]]       -> 返回不含 [n] 的回答文本
    [[CHAT_OOB]]          -> 返回只含越界 [999] 的回答
    [[CHAT_OOB_BOTH]]     -> 返回同时含 [1] 与越界 [999] 的回答
    [[CHAT_CITE]] / 其它  -> 返回含有效 [1] 的回答（默认）
  Rerank (/v1/rerank)：
    [[RERANK_500]]       -> HTTP 500（rerank outcome=failed，业务回退 RRF）
    [[RERANK_BAD_COUNT]] -> 返回条数少 1（分数长度不符 -> rerank outcome=failed）
    其它                 -> 返回递减分数（rerank outcome=applied）

统计与自检接口（只读计数，供测试编排交叉核对，如验证 zero_hit 不调用上游 chat）：
    GET  /healthz        -> 200
    GET  /__stats        -> {"chat_calls":N,"embed_calls":N,"rerank_calls":N}
    POST /__reset_stats  -> 清零计数
"""

from __future__ import annotations

import argparse
import json
import signal
import socket
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any

DIMS_DEFAULT = 1024
ANSWER_CITE = "这是包含有效引用的测试回答 [1]。"
ANSWER_DEFAULT = "啄木鸟观测验收默认回答 [1]。"
ANSWER_NOCITE = "这是不包含任何引用编号的无引用测试回答。"
ANSWER_OOB = "这是只包含越界编号 [999] 的回答。"
ANSWER_OOB_BOTH = "这是同时包含 [1] 与越界编号 [999] 的回答。"
MIDSTREAM_PARTIAL = "上游中断前已经输出的非空部分文本"

_lock = threading.Lock()
_stats = {"chat_calls": 0, "embed_calls": 0, "rerank_calls": 0}


def bump_stat(key: str) -> None:
    with _lock:
        _stats[key] += 1


def unit_vector(dim: int, idx: int) -> list[float]:
    if dim < 2:
        dim = DIMS_DEFAULT
    vec = [0.0] * dim
    vec[idx] = 1.0
    return vec


def extract_chat_last_user_text(body: dict[str, Any]) -> str:
    messages = body.get("messages")
    if not isinstance(messages, list):
        return ""
    last_user = ""
    for m in messages:
        if isinstance(m, dict) and m.get("role") == "user":
            c = m.get("content")
            if isinstance(c, str):
                last_user = c
            elif isinstance(c, list):
                parts = [p.get("text", "") for p in c if isinstance(p, dict) and p.get("type") == "text"]
                last_user = "".join(parts)
    return last_user


def extract_embed_texts(body: dict[str, Any]) -> list[str]:
    raw = body.get("input")
    if isinstance(raw, str):
        return [raw]
    if isinstance(raw, list):
        out = []
        for x in raw:
            if isinstance(x, str):
                out.append(x)
            elif isinstance(x, dict):
                out.append(str(x.get("text", "")))
        return out
    return [""]


def chat_answer_for(text: str) -> str:
    if "[[CHAT_NOCITE]]" in text:
        return ANSWER_NOCITE
    if "[[CHAT_OOB_BOTH]]" in text:
        return ANSWER_OOB_BOTH
    if "[[CHAT_OOB]]" in text:
        return ANSWER_OOB
    if "[[CHAT_CITE]]" in text:
        return ANSWER_CITE
    return ANSWER_DEFAULT


def make_handler(slow_seconds: float = 20.0, dims: int = DIMS_DEFAULT) -> type[BaseHTTPRequestHandler]:
    class StubHandler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def log_message(self, fmt: str, *args: Any) -> None:
            # 不打印请求体（可能包含测试哨兵串）；只由计数器暴露调用统计。
            return

        def _send_json(self, code: int, obj: Any) -> None:
            payload = json.dumps(obj, ensure_ascii=False).encode("utf-8")
            self.send_response(code)
            self.send_header("Content-Type", "application/json; charset=utf-8")
            self.send_header("Content-Length", str(len(payload)))
            self.end_headers()
            try:
                self.wfile.write(payload)
                self.wfile.flush()
            except (BrokenPipeError, ConnectionResetError, OSError):
                pass

        def _read_json(self) -> dict[str, Any]:
            try:
                n = int(self.headers.get("Content-Length", "0") or "0")
            except ValueError:
                n = 0
            raw = self.rfile.read(n) if 0 < n < 32 * 1024 * 1024 else b""
            try:
                data = json.loads(raw.decode("utf-8"))
                return data if isinstance(data, dict) else {}
            except Exception:
                return {}

        def _write_chunk(self, payload: str) -> None:
            data = (payload + "\n\n").encode("utf-8")
            self.wfile.write(data)
            self.wfile.flush()

        def _sse_obj(self, model: str, delta: dict[str, Any], finish: Any = None) -> str:
            return "data: " + json.dumps(
                {
                    "id": "obs-stub-chat",
                    "object": "chat.completion.chunk",
                    "created": int(time.time()),
                    "model": model,
                    "choices": [{"index": 0, "delta": delta, "finish_reason": finish}],
                },
                ensure_ascii=False,
            )

        def do_GET(self) -> None:  # noqa: N802
            if self.path.split("?")[0] == "/healthz":
                self._send_json(200, {"status": "ok"})
                return
            if self.path.split("?")[0] == "/__stats":
                with _lock:
                    snap = dict(_stats)
                self._send_json(200, snap)
                return
            self._send_json(404, {"error": "not found"})

        def do_POST(self) -> None:  # noqa: N802
            route = self.path.split("?")[0]
            if route == "/__reset_stats":
                with _lock:
                    for k in _stats:
                        _stats[k] = 0
                self._send_json(200, {"ok": True})
                return

            body = self._read_json()
            if route.endswith("/embeddings"):
                self._handle_embed(body)
            elif route.endswith("/chat/completions"):
                self._handle_chat(body)
            elif route.endswith("/rerank"):
                self._handle_rerank(body)
            else:
                self._send_json(404, {"error": "not found"})

        def _handle_embed(self, body: dict[str, Any]) -> None:
            bump_stat("embed_calls")
            texts = extract_embed_texts(body)
            joined = "\n".join(texts)
            if "[[EMBED_500]]" in joined:
                self._send_json(500, {"error": {"message": "obs injected embed failure", "type": "server_error"}})
                return
            dim = int(body.get("dimensions") or dims or DIMS_DEFAULT)
            ortho = "[[ZERO_VEC]]" in joined
            idx = 1 if ortho else 0
            data = [
                {"object": "embedding", "index": i, "embedding": unit_vector(dim, idx)}
                for i in range(max(len(texts), 1))
            ]
            self._send_json(
                200,
                {
                    "object": "list",
                    "data": data,
                    "model": body.get("model", "obs-embed"),
                    "usage": {"prompt_tokens": 8, "total_tokens": 8},
                },
            )

        def _handle_chat(self, body: dict[str, Any]) -> None:
            bump_stat("chat_calls")
            model = str(body.get("model", "obs-chat"))
            stream = bool(body.get("stream", True))
            text = extract_chat_last_user_text(body)

            if "[[CHAT_500]]" in text:
                self._send_json(500, {"error": {"message": "obs injected chat create 500", "type": "server_error"}})
                return

            if stream:
                # 标准库 http.server 不做 chunked 编码：显式 Connection: close 并在结束时关闭连接，
                # 让客户端按 EOF 明确判定 SSE 流结束（否则 HTTP/1.1 keep-alive 下 read() 会一直挂起）。
                self.close_connection = True
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                self.send_header("Cache-Control", "no-cache")
                self.send_header("Connection", "close")
                self.end_headers()
                try:
                    if "[[CHAT_TIMEOUT]]" in text:
                        time.sleep(slow_seconds)
                    if "[[CHAT_MIDSTREAM_ERR]]" in text:
                        self._write_chunk(self._sse_obj(model, {"role": "assistant", "content": MIDSTREAM_PARTIAL}))
                        time.sleep(0.05)
                        # 输出非法 JSON SSE 数据并直接关闭 TCP，模拟上游流中途损坏（非 ctx 取消）
                        self._write_chunk("data: {obs-broken-json-fragment")
                        self.close_connection = True
                        try:
                            self.wfile.flush()
                            self.connection.shutdown(socket.SHUT_WR)  # 立即发送 EOF
                        except OSError:
                            pass
                        return
                    if "[[CHAT_EMPTY]]" in text:
                        self._write_chunk(self._sse_obj(model, {}, "stop"))
                        self._write_chunk("data: [DONE]")
                        return
                    answer = chat_answer_for(text)
                    mid = max(len(answer) // 2, 1)
                    for part in (answer[:mid], answer[mid:]):
                        if part:
                            self._write_chunk(self._sse_obj(model, {"content": part}))
                    self._write_chunk(self._sse_obj(model, {}, "stop"))
                    self._write_chunk("data: [DONE]")
                except (BrokenPipeError, ConnectionResetError, OSError):
                    self.close_connection = True
                return

            # 非流式
            if "[[CHAT_TIMEOUT]]" in text:
                time.sleep(slow_seconds)
            if "[[CHAT_EMPTY]]" in text:
                content = ""
            else:
                content = chat_answer_for(text)
            self._send_json(
                200,
                {
                    "id": "obs-stub-chat",
                    "object": "chat.completion",
                    "created": int(time.time()),
                    "model": model,
                    "choices": [
                        {"index": 0, "message": {"role": "assistant", "content": content}, "finish_reason": "stop"}
                    ],
                    "usage": {"prompt_tokens": 10, "completion_tokens": 10, "total_tokens": 20},
                },
            )

        def _handle_rerank(self, body: dict[str, Any]) -> None:
            bump_stat("rerank_calls")
            q = str(body.get("query", ""))
            docs = body.get("documents")
            docs = docs if isinstance(docs, list) else []
            joined = q + "\n" + "\n".join(str(d) for d in docs)
            if "[[RERANK_500]]" in joined:
                self._send_json(500, {"error": {"message": "obs injected rerank failure"}})
                return
            n = len(docs)
            if "[[RERANK_BAD_COUNT]]" in joined and n > 0:
                n = n - 1
            results = [{"index": i, "relevance_score": 0.99 - 0.01 * i} for i in range(n)]
            self._send_json(200, {"results": results})

    return StubHandler


class StubHTTPServer(ThreadingHTTPServer):
    daemon_threads = True
    allow_reuse_address = True


def build_server(host: str, port: int, slow_seconds: float = 20.0, dims: int = DIMS_DEFAULT) -> StubHTTPServer:
    return StubHTTPServer((host, port), make_handler(slow_seconds=slow_seconds, dims=dims))


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="NB-4 OpenAI 兼容可控模型桩（标准库）")
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=19999)
    parser.add_argument("--slow-seconds", type=float, default=20.0)
    parser.add_argument("--dims", type=int, default=DIMS_DEFAULT)
    args = parser.parse_args(argv)
    server = build_server(args.host, args.port, args.slow_seconds, args.dims)

    def _stop(signum, frame):  # noqa: ANN001, ARG001
        threading.Thread(target=server.shutdown, daemon=True).start()

    signal.signal(signal.SIGTERM, _stop)
    signal.signal(signal.SIGINT, _stop)
    print(f"[llm-stub] listening on {args.host}:{server.server_address[1]}", flush=True)
    try:
        server.serve_forever(poll_interval=0.5)
    finally:
        server.server_close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
