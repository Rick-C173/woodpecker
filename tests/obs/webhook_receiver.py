#!/usr/bin/env python3
"""NB-4 AC-10 / AC-11 验收专用 Alertmanager Webhook 接收器（仅 Python 3 标准库）。

功能与红线：
- 基于 http.server.ThreadingHTTPServer，每条 POST 记录：
  接收时间戳（Unix epoch、UTC ISO-8601、单调时钟）、对端 IP、脱敏后的 Header、
  Header 校验结果（Content-Type、Authorization 是否存在、Bearer scheme、
  与期望 token 的常量时间比对结果）、解析后的 JSON 及 Alertmanager 摘要字段。
- 永不回显 token：Authorization/Cookie 等敏感 Header 值一律写为 "<redacted>"；
  记录文本中的期望 token 子串一律替换为 "<redacted-token>"；
  日志文件以 0600 追加写入；stdout/stderr 只输出序号与计数，不输出路径/Header/正文/token。
- 查询接口（仅测试脚本调用，生产环境绝不暴露）：
    GET  /healthz                  -> {"status":"ok"}
    GET  /__records?since=&alertname=&status= -> {"count":N,"records":[...]}
    POST /__reset                  -> 清空内存与落盘记录（用于测试阶段隔离）

直接运行示例（宿主机本地调试）：
  python3 tests/obs/webhook_receiver.py --host 127.0.0.1 --port 18090 \
      --log-file /tmp/obs-webhook.jsonl --expected-bearer-token-file /path/to/token
"""

from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import hmac
import json
import os
import signal
import ssl
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any
from urllib.parse import parse_qs, urlsplit

REDACTED = "<redacted>"
REDACTED_TOKEN = "<redacted-token>"
SENSITIVE_HEADERS = {
    "authorization",
    "proxy-authorization",
    "cookie",
    "set-cookie",
    "x-api-key",
    "x-auth-token",
    "x-access-token",
}
MAX_BODY_BYTES = 32 * 1024 * 1024


def utc_iso(ts: float) -> str:
    return (
        dt.datetime.fromtimestamp(ts, tz=dt.timezone.utc)
        .isoformat(timespec="milliseconds")
        .replace("+00:00", "Z")
    )


class WebhookRecorder:
    """线程安全的接收记录器；token 只保存在内存，绝不序列化或打印。"""

    def __init__(self, log_path: str | None = None, expected_token: str | None = None):
        self.log_path = log_path
        self.expected_token = expected_token if expected_token else None
        self._lock = threading.Lock()
        self._records: list[dict[str, Any]] = []
        self._seq = 0
        self._fh = None
        if self.log_path:
            parent = os.path.dirname(os.path.abspath(self.log_path))
            os.makedirs(parent, mode=0o700, exist_ok=True)
            fd = os.open(self.log_path, os.O_WRONLY | os.O_CREAT | os.O_APPEND, 0o600)
            os.fchmod(fd, 0o600)
            self._fh = os.fdopen(fd, "a", encoding="utf-8")

    def close(self) -> None:
        with self._lock:
            if self._fh is not None:
                self._fh.flush()
                os.fsync(self._fh.fileno())
                self._fh.close()
                self._fh = None

    def redact_text(self, value: str) -> str:
        if self.expected_token and self.expected_token in value:
            value = value.replace(self.expected_token, REDACTED_TOKEN)
        return value

    def _redact_obj(self, obj: Any) -> Any:
        if isinstance(obj, str):
            return self.redact_text(obj)
        if isinstance(obj, list):
            return [self._redact_obj(x) for x in obj]
        if isinstance(obj, dict):
            out: dict[str, Any] = {}
            for k, v in obj.items():
                nk = self.redact_text(str(k))
                out[nk] = self._redact_obj(v)
            return out
        return obj

    def record(
        self,
        *,
        raw_body: bytes,
        headers: Any,
        peer_ip: str,
        method: str = "POST",
        path: str = "/webhook",
        recv_ts: float | None = None,
        mono_ts: float | None = None,
    ) -> dict[str, Any]:
        if recv_ts is None:
            recv_ts = time.time()
        if mono_ts is None:
            mono_ts = time.monotonic()

        json_obj: Any = None
        json_err_type: str | None = None
        try:
            text = raw_body.decode("utf-8")
            json_obj = json.loads(text)
        except Exception as exc:  # 只记录异常类型名，绝不把可能含 token 的异常文本写入记录
            json_err_type = type(exc).__name__
            json_obj = None

        safe_headers: dict[str, str] = {}
        for k, v in headers.items():
            lk = k.lower()
            safe_headers[lk] = REDACTED if lk in SENSITIVE_HEADERS else self.redact_text(v)

        content_type = headers.get("Content-Type", "") or ""
        auth = headers.get("Authorization")
        auth_present = auth is not None
        auth_scheme = None
        bearer_scheme_valid: bool | None = None
        token_matches: bool | None = None
        if self.expected_token is not None:
            if auth_present and auth:
                parts = auth.split(None, 1)
                auth_scheme = parts[0] if parts else None
                bearer_scheme_valid = bool(parts and parts[0].lower() == "bearer")
                presented = parts[1] if (parts and len(parts) == 2 and bearer_scheme_valid) else ""
                ok_parts = hmac.compare_digest(presented.encode("utf-8"), self.expected_token.encode("utf-8"))
                expected_full = f"Bearer {self.expected_token}".encode("utf-8")
                ok_full = hmac.compare_digest(auth.encode("utf-8"), expected_full)
                token_matches = bool(bearer_scheme_valid and (ok_parts or ok_full))
            else:
                bearer_scheme_valid = False
                token_matches = False
        elif auth_present and auth:
            parts = auth.split(None, 1)
            auth_scheme = parts[0] if parts else None
            bearer_scheme_valid = bool(parts and parts[0].lower() == "bearer")

        payload_status = None
        alert_count = 0
        alert_items: list[dict[str, Any]] = []
        receiver = None
        group_key = None
        if isinstance(json_obj, dict):
            raw_status = json_obj.get("status")
            payload_status = self.redact_text(raw_status) if isinstance(raw_status, str) else None
            raw_receiver = json_obj.get("receiver")
            receiver = self.redact_text(raw_receiver) if isinstance(raw_receiver, str) else None
            raw_gk = json_obj.get("groupKey")
            group_key = self.redact_text(raw_gk) if isinstance(raw_gk, str) else None
            alerts = json_obj.get("alerts")
            if isinstance(alerts, list):
                alert_count = len(alerts)
                for a in alerts:
                    if not isinstance(a, dict):
                        continue
                    labels = a.get("labels") if isinstance(a.get("labels"), dict) else {}
                    annotations = a.get("annotations") if isinstance(a.get("annotations"), dict) else {}
                    name = labels.get("alertname")
                    sev = labels.get("severity")
                    inst = labels.get("instance")
                    aname = self.redact_text(str(name)) if name is not None else None
                    item = {
                        "alertname": aname,
                        "severity": self.redact_text(str(sev)) if sev is not None else None,
                        "instance": self.redact_text(str(inst)) if inst is not None else None,
                        "status": self.redact_text(str(a.get("status"))) if a.get("status") is not None else None,
                        "fingerprint": a.get("fingerprint") if isinstance(a.get("fingerprint"), str) else None,
                        "startsAt": a.get("startsAt") if isinstance(a.get("startsAt"), str) else None,
                        "endsAt": a.get("endsAt") if isinstance(a.get("endsAt"), str) else None,
                        "generatorURL": self.redact_text(str(a.get("generatorURL"))) if a.get("generatorURL") else None,
                        "has_summary": bool(str(annotations.get("summary", "")).strip()),
                        "has_description": bool(str(annotations.get("description", "")).strip()),
                    }
                    alert_items.append(item)
        alertnames = sorted({it["alertname"] for it in alert_items if it.get("alertname")})

        with self._lock:
            self._seq += 1
            seq = self._seq
            rec: dict[str, Any] = {
                "seq": seq,
                "received_at_epoch": round(recv_ts, 6),
                "received_at_iso": utc_iso(recv_ts),
                "monotonic": round(mono_ts, 6),
                "peer_ip": self.redact_text(str(peer_ip)),
                "method": method,
                "path": self.redact_text(urlsplit(path).path),
                "content_length": len(raw_body),
                "body_sha256": hashlib.sha256(raw_body).hexdigest(),
                "headers": safe_headers,
                "header_checks": {
                    "content_type_present": bool(content_type),
                    "content_type_is_json": "application/json" in content_type.lower(),
                    "authorization_present": auth_present,
                    "authorization_scheme": self.redact_text(auth_scheme) if auth_scheme else None,
                    "bearer_scheme_valid": bearer_scheme_valid,
                    "expected_token_configured": self.expected_token is not None,
                    "bearer_token_matches_expected": token_matches,
                },
                "payload_status": payload_status,
                "receiver": receiver,
                "group_key": group_key,
                "alert_count": alert_count,
                "alertnames": alertnames,
                "alert_items": alert_items,
                "json": self._redact_obj(json_obj),
            }
            if json_err_type is not None:
                rec["json_parse_error"] = json_err_type
            line = json.dumps(rec, ensure_ascii=False, separators=(",", ":"))
            # 双保险：落盘行前最后断言不含 token 原文
            if self.expected_token and self.expected_token in line:
                raise RuntimeError("internal redaction invariant violated: token leaked into record line")
            self._records.append(rec)
            if self._fh is not None:
                self._fh.write(line + "\n")
                self._fh.flush()
                os.fsync(self._fh.fileno())
            return rec

    def query(
        self,
        *,
        since: float | None = None,
        alertname: str | None = None,
        status: str | None = None,
    ) -> list[dict[str, Any]]:
        with self._lock:
            snapshot = list(self._records)
        out = []
        for r in snapshot:
            if since is not None and r["received_at_epoch"] < since:
                continue
            if alertname is not None and alertname not in r["alertnames"]:
                continue
            if status is not None and r["payload_status"] != status:
                continue
            out.append(json.loads(json.dumps(r, ensure_ascii=False)))
        return out

    def reset(self) -> None:
        with self._lock:
            self._records.clear()
            self._seq = 0
            if self._fh is not None:
                self._fh.seek(0)
                self._fh.truncate(0)
                self._fh.flush()
                os.fsync(self._fh.fileno())


def make_handler(recorder: WebhookRecorder) -> type[BaseHTTPRequestHandler]:
    class Handler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"
        server_version = "obs-webhook-recorder/1.0"

        def log_message(self, fmt: str, *args: Any) -> None:
            # 禁止默认访问日志：默认格式会输出含敏感路径的 self.path 与客户端信息。
            return

        def _send_json(self, code: int, obj: Any) -> None:
            body = json.dumps(obj, ensure_ascii=False).encode("utf-8")
            self.send_response(code)
            self.send_header("Content-Type", "application/json; charset=utf-8")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            try:
                self.wfile.write(body)
            except (BrokenPipeError, ConnectionResetError):
                pass

        def do_POST(self) -> None:  # noqa: N802
            recv_ts = time.time()
            mono_ts = time.monotonic()
            route = urlsplit(self.path).path
            if route == "/__reset":
                try:
                    length = int(self.headers.get("Content-Length", "0") or "0")
                    if 0 < length <= MAX_BODY_BYTES:
                        self.rfile.read(length)
                except (ValueError, OSError):
                    pass
                recorder.reset()
                self._send_json(200, {"reset": True, "at": utc_iso(time.time())})
                return

            try:
                length = int(self.headers.get("Content-Length", "0") or "0")
            except ValueError:
                self._send_json(400, {"error": "invalid content-length"})
                return
            if length < 0 or length > MAX_BODY_BYTES:
                self._send_json(413, {"error": "payload too large"})
                return
            raw_body = self.rfile.read(length) if length else b""
            rec = recorder.record(
                raw_body=raw_body,
                headers=self.headers,
                peer_ip=self.client_address[0] if self.client_address else "",
                method="POST",
                path=route,
                recv_ts=recv_ts,
                mono_ts=mono_ts,
            )
            # 响应只回序号与记录状态，不回显请求 Header、正文或 token。
            self._send_json(
                200,
                {
                    "status": "ok",
                    "seq": rec["seq"],
                    "payload_status": rec["payload_status"],
                    "token_matched": rec["header_checks"]["bearer_token_matches_expected"],
                },
            )

        def do_GET(self) -> None:  # noqa: N802
            split = urlsplit(self.path)
            route = split.path
            if route == "/healthz":
                self._send_json(200, {"status": "ok"})
                return
            if route in ("/__records", "/records"):
                qs = parse_qs(split.query)
                since = None
                if "since" in qs:
                    try:
                        since = float(qs["since"][0])
                    except (ValueError, TypeError):
                        self._send_json(400, {"error": "invalid since"})
                        return
                alertname = qs.get("alertname", [None])[0]
                status = qs.get("status", [None])[0]
                records = recorder.query(since=since, alertname=alertname, status=status)
                self._send_json(200, {"count": len(records), "records": records})
                return
            self._send_json(404, {"error": "not found"})

    return Handler


class ObsHTTPServer(ThreadingHTTPServer):
    daemon_threads = True
    allow_reuse_address = True
    # socketserver 默认 request_queue_size=5 在突发并发 TCP 连接下易溢出 listen backlog 被对端 RST；
    # 调至 128 覆盖并发通知突发（不改变任何鉴权与记录逻辑）。
    request_queue_size = 128


def build_server(
    host: str,
    port: int,
    *,
    log_path: str | None = None,
    expected_token: str | None = None,
    tls_cert: str | None = None,
    tls_key: str | None = None,
) -> tuple[ObsHTTPServer, WebhookRecorder]:
    recorder = WebhookRecorder(log_path=log_path, expected_token=expected_token)
    server = ObsHTTPServer((host, port), make_handler(recorder))
    if tls_cert and tls_key:
        ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        ctx.load_cert_chain(certfile=tls_cert, keyfile=tls_key)
        server.socket = ctx.wrap_socket(server.socket, server_side=True)
    return server, recorder


def read_token_file(path: str) -> str:
    with open(path, "r", encoding="utf-8") as f:
        return f.read().rstrip("\r\n")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="NB-4 Alertmanager Webhook 接收器（Python 标准库，不回显 token）")
    parser.add_argument("--host", default="127.0.0.1", help="监听地址（宿主机直跑默认 127.0.0.1；容器内传 0.0.0.0）")
    parser.add_argument("--port", type=int, default=18090, help="监听端口（默认 18090）")
    parser.add_argument("--log-file", default="/tmp/obs-webhook-events.jsonl", help="追加写入的 JSONL 文件（0600）")
    parser.add_argument("--expected-bearer-token-file", default=None, help="期望 Bearer token 文件（0600，优先于直接参数）")
    parser.add_argument("--expected-bearer-token", default=None, help="期望 Bearer token（不推荐命令行传入，建议用文件）")
    parser.add_argument("--tls-cert", default=None, help="可选 TLS 证书路径（未设置则用隔离内网 HTTP）")
    parser.add_argument("--tls-key", default=None, help="可选 TLS 私钥路径")
    args = parser.parse_args(argv)

    token = None
    if args.expected_bearer_token_file:
        token = read_token_file(args.expected_bearer_token_file)
    elif args.expected_bearer_token:
        token = args.expected_bearer_token

    server, recorder = build_server(
        args.host,
        args.port,
        log_path=args.log_file,
        expected_token=token,
        tls_cert=args.tls_cert,
        tls_key=args.tls_key,
    )

    def _stop(signum, frame):  # noqa: ANN001, ARG001
        threading.Thread(target=server.shutdown, daemon=True).start()

    signal.signal(signal.SIGTERM, _stop)
    signal.signal(signal.SIGINT, _stop)
    # 启动摘要不含地址凭证以外的任何秘密；地址仅为监听地址。
    print(f"[webhook-receiver] listening on {args.host}:{server.server_address[1]}, token_check={token is not None}", flush=True)
    try:
        server.serve_forever(poll_interval=0.5)
    finally:
        server.server_close()
        recorder.close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
