#!/usr/bin/env python3
"""E-01 安全边界独立验证脚本（纯 Python 标准库，零第三方依赖）。

子命令：
  local     经 127.0.0.1 回环检查 /api/v1/healthz=200、/api/v1/readyz=200、生产 /api/v1/docs*=404
  xff       伪造 X-Forwarded-For/X-Real-IP 限流抽查（用只读 GET /api/v1/auth/bootstrap，零账号锁定风险）
  external  从非目标机的外部机器直连探测 PG/Redis/mock/metrics 等端口不可达；支持 --http-proxy 并内置代理假 200 校准
"""
import argparse
import ipaddress
import json
import socket
import sys
import time
import urllib.error
import urllib.request

NO_PROXY_OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def http_status(base_url, path, headers=None, timeout=5.0):
    url = base_url.rstrip("/") + path
    req = urllib.request.Request(url, headers=headers or {}, method="GET")
    try:
        with NO_PROXY_OPENER.open(req, timeout=timeout) as resp:
            body = resp.read(256)
            return resp.status, body.decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        body = e.read(256)
        return e.code, body.decode("utf-8", "replace")


def cmd_local(args):
    results = {}
    ok = True
    for path, want in (("/api/v1/healthz", 200), ("/api/v1/readyz", 200),
                       ("/api/v1/docs", 404), ("/api/v1/docs/index.html", 404)):
        code, body = http_status(args.base_url, path)
        passed = code == want
        ok = ok and passed
        results[path] = {"status": code, "expected": want, "pass": passed, "snippet": body[:80]}
    # /api/v1/metrics 默认仅允许容器内回环 127.0.0.1/32；宿主机经映射端口访问时对端是 bridge 网关 IP，预期 403（或记录实际）
    mcode, _ = http_status(args.base_url, "/api/v1/metrics")
    results["/api/v1/metrics_from_host_loopback"] = {"status": mcode, "note": "403 为预期（IPAllowlist 用 TCP RemoteIP 而非 XFF）；若 200 需确认对端确为本机回环"}
    print(json.dumps(results, ensure_ascii=False, indent=2))
    if not ok:
        print("LOCAL_SURFACE_FAIL", file=sys.stderr)
        return 1
    print("LOCAL_SURFACE_PASS")
    return 0


def cmd_xff(args):
    """TRUSTED_PROXIES 为空时，伪造 XFF 不得改变 ClientIP：固定窗口内连续非 429 响应不可能超过 limit+1 次。"""
    limit = args.limit
    total = 2 * limit + 10
    codes = []
    max_run = 0
    run = 0
    first_429 = None
    t0 = time.time()
    for i in range(total):
        # 使用 RFC 5737 文档保留网段（198.51.100.0/24 与 203.0.113.0/24），绝不伪造真实公网地址
        base_a = int(ipaddress.IPv4Address("198.51.100.1"))
        base_b = int(ipaddress.IPv4Address("203.0.113.1"))
        ip_int = (base_a + i) if i < 254 else (base_b + (i - 254) % 254)
        xff = str(ipaddress.IPv4Address(ip_int))
        last_oct = int(xff.rsplit(".", 1)[1])
        hdrs = {"X-Forwarded-For": f"{xff}, 192.0.2.{last_oct}", "X-Real-IP": xff}
        code, _ = http_status(args.base_url, "/api/v1/auth/bootstrap", headers=hdrs, timeout=5.0)
        codes.append(code)
        if code == 429:
            if first_429 is None:
                first_429 = i + 1
            run = 0
        elif code in (200, 201):
            run += 1
            max_run = max(max_run, run)
        else:
            print(f"XFF 测试出现非预期 HTTP {code}（第 {i + 1} 个请求），中止并判失败", file=sys.stderr)
            return 1
    dt = time.time() - t0
    # 若伪造 XFF 生效，每个请求被当成不同 IP，total 个请求会全部 200（0 个 429、max_run=total）。
    passed = (max_run <= limit + 1) and (sum(1 for c in codes if c == 429) >= 1)
    summary = {
        "limit_per_min": limit,
        "requests_sent": total,
        "elapsed_sec": round(dt, 2),
        "count_200": codes.count(200),
        "count_429": codes.count(429),
        "first_429_at_request": first_429,
        "max_consecutive_non_429": max_run,
        "pass": passed,
        "rule": "max_consecutive_non_429 <= limit+1 且至少出现一次 429；若 XFF 被采信则几乎全是 200",
    }
    print(json.dumps(summary, ensure_ascii=False, indent=2))
    return 0 if passed else 1


def probe_direct(host, port, timeout):
    t0 = time.time()
    try:
        with socket.create_connection((host, port), timeout=timeout):
            return "REACHABLE", round(time.time() - t0, 3), b""
    except (TimeoutError, socket.timeout):
        return "TIMEOUT_OR_FILTERED", round(time.time() - t0, 3), b""
    except ConnectionRefusedError:
        return "REFUSED", round(time.time() - t0, 3), b""
    except OSError as e:
        return f"OSERR:{e.errno}", round(time.time() - t0, 3), b""


def probe_via_http_proxy(proxy_addr, host, port, timeout):
    """HTTP CONNECT 隧道探测。注意某些本地代理会乐观立即回 200 OK，因此绝不以 200 判定开放，只依据隧道内真实应用字节。"""
    phost, pport = proxy_addr.rsplit(":", 1)
    s = socket.create_connection((phost, int(pport)), timeout=timeout)
    try:
        s.settimeout(timeout)
        s.sendall(f"CONNECT {host}:{port} HTTP/1.1\r\nHost: {host}:{port}\r\n\r\n".encode())
        hdr = b""
        while b"\r\n\r\n" not in hdr and len(hdr) < 8192:
            c = s.recv(1024)
            if not c:
                return "TUNNEL_CLOSED", b""
            hdr += c
        status_line = hdr.split(b"\r\n", 1)[0].decode("latin1", "replace")
        if " 200" not in status_line:
            return f"PROXY_REJECT:{status_line}", b""
        proto_payload = build_probe_payload(port)
        if proto_payload:
            s.sendall(proto_payload)
        data = b""
        deadline = time.time() + timeout
        s.settimeout(timeout)
        while len(data) < 128 and time.time() < deadline:
            try:
                b = s.recv(min(128 - len(data), 256))
            except socket.timeout:
                break
            if not b:
                break
            data += b
        return "TUNNELED", data
    finally:
        s.close()


def build_probe_payload(port):
    # 仅发无鉴权的最小协议握手字节（不登录、不发 SQL/Redis 数据命令）
    if port in (5432, 5433, 15432):
        return b"\x00\x00\x00\x08\x04\xd2\x16\x2f"  # PostgreSQL SSLRequest
    if port in (6379, 6380, 16379):
        return b"PING\r\n"  # 开放 Redis 回 +PONG，需鉴权回 -NOAUTH，二者都证明端口对外暴露
    return f"GET / HTTP/1.0\r\nHost: localhost\r\n\r\n".encode()


def looks_like_service_response(port, data):
    if not data or data.startswith(b"<"):
        return False
    if port in (5432, 5433, 15432) and data[:1] in (b"S", b"N"):
        return True
    if port in (6379, 6380, 16379) and data[:1] in (b"+", b"-", b"$"):
        return True
    if data.startswith(b"HTTP/") or data.startswith(b"SSH-2.0-") or data.startswith(b"220 "):
        return True
    # 收到任意非空协议字节也算有应用响应，避免漏报非 HTTP 服务
    return len(data) > 0


def cmd_external(args):
    deny_ports = [int(x) for x in args.deny_ports.split(",") if x.strip()]
    for p in deny_ports:
        if not (1 <= p <= 65535):
            raise SystemExit(f"非法端口 {p}")
    # 防误对目标机发送过量流量：端口数上限保护
    if len(deny_ports) > 40:
        raise SystemExit("单次探测端口数不得超过 40")

    results = {}
    exposed = []
    vantage = "direct_tcp" if not args.http_proxy else f"http_connect_proxy:{args.http_proxy}"
    for p in deny_ports:
        if args.http_proxy:
            st, data = probe_via_http_proxy(args.http_proxy, args.host, p, args.timeout)
            svc = st == "TUNNELED" and looks_like_service_response(p, data)
            results[p] = {
                "transport": st,
                "bytes": len(data),
                "snippet": repr(data[:48]),
                "service_detected": svc,
            }
        else:
            st, dt, _ = probe_direct(args.host, p, args.timeout)
            svc = st == "REACHABLE"
            results[p] = {"state": st, "elapsed_sec": dt, "service_detected": svc}
        if svc:
            exposed.append(p)
    summary = {
        "vantage": vantage,
        "target": args.host,
        "deny_ports": deny_ports,
        "exposed_ports": exposed,
        "pass": len(exposed) == 0,
        "results": results,
        "caveat": (
            "direct_tcp 为外部非云机直连结论" if not args.http_proxy
            else "代理模式：乐观 200 不计开放；NO_RESPONSE 仅代表代理出口视角未收到协议响应，仍需安全组规则导出与宿主机 ss -lntp 交叉确认"
        ),
    }
    print(json.dumps(summary, ensure_ascii=False, indent=2))
    return 0 if not exposed else 2


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    sub = ap.add_subparsers(dest="cmd", required=True)
    p = sub.add_parser("local")
    p.add_argument("--base-url", required=True)
    p.set_defaults(func=cmd_local)
    p = sub.add_parser("xff")
    p.add_argument("--base-url", required=True)
    p.add_argument("--limit", type=int, default=60)
    p.set_defaults(func=cmd_xff)
    p = sub.add_parser("external")
    p.add_argument("--host", required=True)
    p.add_argument("--deny-ports", default="5432,5433,15432,6379,6380,16379,9999,19999,3000,9090")
    p.add_argument("--timeout", type=float, default=3.0)
    p.add_argument("--http-proxy", default="")
    p.set_defaults(func=cmd_external)
    args = ap.parse_args()
    if args.cmd == "xff" and args.limit <= 0:
        raise SystemExit("--limit 必须为正整数（与 PUBLIC_RATE_LIMIT_PER_MIN 一致）")
    return args.func(args)


if __name__ == "__main__":
    sys.exit(main())
