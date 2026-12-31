#!/usr/bin/env python3
"""SSH ProxyCommand：经本地 HTTP CONNECT 代理连接目标 SSH（供禁止直连 TCP 的沙箱/办公网使用）。

用法（~/.ssh/config 或 ssh -o ProxyCommand）：
  ProxyCommand python3 /path/to/http_connect_proxy.py %h %p

安全说明：
  - 本脚本只做 TCP CONNECT 隧道与字节透传，不发送任何 SSH 认证字节、不保存密码；
  - 认证由 ssh 客户端用你自己的私钥完成（建议 ~/.ssh/config 配 IdentitiesOnly yes + BatchMode yes）；
  - 代理地址默认取 HTTPS_PROXY / https_proxy / HTTP_PROXY / http_proxy，或第一个参数 `--proxy` 指定。
"""
import os
import select
import socket
import sys
import urllib.parse


def parse_proxy():
    args = sys.argv[1:]
    proxy_url = None
    if len(args) == 4 and args[0] == "--proxy":
        proxy_url = args[1]
        host, port = args[2], args[3]
    elif len(args) == 2:
        host, port = args
    else:
        sys.stderr.write("usage: http_connect_proxy.py [--proxy http://127.0.0.1:PORT] <host> <port>\n")
        sys.exit(2)
    if not proxy_url:
        proxy_url = (os.environ.get("HTTPS_PROXY") or os.environ.get("https_proxy")
                     or os.environ.get("HTTP_PROXY") or os.environ.get("http_proxy"))
    if not proxy_url:
        sys.stderr.write("未找到代理设置（HTTPS_PROXY/HTTP_PROXY）\n")
        sys.exit(2)
    u = urllib.parse.urlsplit(proxy_url if "://" in proxy_url else "http://" + proxy_url)
    if u.scheme not in ("http", "https"):
        sys.stderr.write(f"本脚本仅支持 HTTP CONNECT 代理（当前 scheme={u.scheme}）\n")
        sys.exit(2)
    proxy_host = u.hostname
    proxy_port = u.port or 8080
    # 安全约束：SSH 流量只允许连 loopback 本地代理，避免把目标信息发往未知第三方明文代理
    if proxy_host not in ("127.0.0.1", "localhost", "::1"):
        sys.stderr.write(f"拒绝连接非本机回环代理 {proxy_host}（如需自定义请先审查代理信任边界）\n")
        sys.exit(2)
    if u.username or u.password:
        sys.stderr.write("提示：脚本不向代理发送 Proxy-Authorization 凭据；如需代理认证请使用支持凭据的系统代理配置。\n")
    return proxy_host, proxy_port, host, int(port)


def main():
    phost, pport, host, port = parse_proxy()
    sock = socket.create_connection((phost, pport), timeout=15)
    sock.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
    sock.sendall(f"CONNECT {host}:{port} HTTP/1.1\r\nHost: {host}:{port}\r\n\r\n".encode())

    hdr = b""
    while b"\r\n\r\n" not in hdr and len(hdr) < 16384:
        chunk = sock.recv(1024)
        if not chunk:
            sys.stderr.write("代理在返回 CONNECT 响应前关闭连接\n")
            sys.exit(1)
        hdr += chunk
    headers, _, leftover = hdr.partition(b"\r\n\r\n")
    status_line = headers.split(b"\r\n", 1)[0].decode("latin1", "replace")
    if " 200" not in status_line:
        sys.stderr.write(f"代理拒绝 CONNECT：{status_line}\n")
        sys.exit(1)

    if leftover:
        os.write(1, leftover)

    # 阻塞 socket + select 可读触发：避免非阻塞 send/recv 的 EAGAIN 边界处理错误
    sock.setblocking(True)
    sock.settimeout(None)
    stdin_open = True
    try:
        while True:
            rlist = [sock]
            if stdin_open:
                rlist.append(0)
            ready, _, _ = select.select(rlist, [], [], 60)
            if not ready:
                continue
            if sock in ready:
                try:
                    data = sock.recv(65536)
                except OSError:
                    break
                if not data:
                    break
                view = memoryview(data)
                while view:
                    n = os.write(1, view)
                    view = view[n:]
            if stdin_open and 0 in ready:
                try:
                    data = os.read(0, 65536)
                except OSError:
                    data = b""
                if not data:
                    stdin_open = False
                    try:
                        sock.shutdown(socket.SHUT_WR)
                    except OSError:
                        pass
                else:
                    view = memoryview(data)
                    while view:
                        n = sock.send(view)
                        view = view[n:]
    finally:
        sock.close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
