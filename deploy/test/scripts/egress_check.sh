#!/usr/bin/env bash
# 在目标测试宿主机（本机工作站或云机）执行的出网与模型端点初查脚本。
# 只发匿名 HTTP GET 探测状态码；模型 API Key（如提供 MODEL_API_KEY）仅从环境变量读取并通过 header 发送，绝不打印明文。
set -uo pipefail

STRICT=0
for a in "$@"; do
  [[ "$a" == "--strict" ]] && STRICT=1
done

python3 - "$STRICT" <<'PY'
import json, os, ssl, sys, urllib.error, urllib.request

strict = int(sys.argv[1]) == 1
ctx = ssl.create_default_context()

def probe(label, url, headers=None, want=()):
    err = ""
    req = urllib.request.Request(url, headers=headers or {}, method="GET")
    try:
        with urllib.request.urlopen(req, timeout=12, context=ctx) as r:
            code = r.getcode()
    except urllib.error.HTTPError as e:
        code = e.code
    except Exception as e:
        code = 0
        err = f"{type(e).__name__}: {e}"[:120]
    ok = code in want if want else code != 0
    print(f"{label:38s} url={url:42s} http_code={code} {'OK' if ok else 'FAIL'} {err}")
    return ok

results = {}
results["github"] = probe("github.com", "https://github.com", want=(200,))
results["codeload"] = probe("codeload.github.com", "https://codeload.github.com", want=(200, 400, 404))
results["docker_hub"] = probe("registry-1.docker.io/v2/", "https://registry-1.docker.io/v2/", want=(200, 401))
results["ghcr"] = probe("ghcr.io/v2/", "https://ghcr.io/v2/", want=(200, 401))
results["goproxy_cn"] = probe("goproxy.cn (默认 Go 模块代理)", "https://goproxy.cn", want=(200,))
results["goproxy_official"] = probe("proxy.golang.org", "https://proxy.golang.org", want=(200,))
results["sumdb"] = probe("sum.golang.org", "https://sum.golang.org", want=(200, 404, 405))

mb = os.environ.get("MODEL_BASE_URL", "").strip().rstrip("/")
if mb:
    hdr = {}
    if os.environ.get("MODEL_API_KEY"):
        hdr["Authorization"] = "Bearer " + os.environ["MODEL_API_KEY"]
    # OpenAI 兼容端点 GET /models 或 Ollama /api/version
    if mb.endswith("/v1"):
        results["model_endpoint"] = probe("MODEL_BASE_URL /models", mb + "/models", headers=hdr, want=(200, 401, 403, 404))
    else:
        results["model_endpoint"] = probe("MODEL_BASE_URL 根/版本", mb + ("/api/version" if "11434" in mb else ""), headers=hdr)
else:
    print("MODEL_BASE_URL 未提供：模型端点连通未测（按计划在 D2 18:00 由产品经理给选型与合规端点，D3 18:00 测连通）")

hard_ok = results["github"] and results["goproxy_cn"]
hub_ok = results["docker_hub"] or results["ghcr"]
summary = {
    "hard_ok_github_and_goproxy": hard_ok,
    "any_container_registry_reachable": hub_ok,
    "note": "若 docker_hub=False 而 ghcr=True：GitHub 代码/包源可用但 Docker Hub 被出口策略拦截；依赖镜像需离线 docker load 或获准的镜像加速（核 digest）",
}
print("EGRESS_SUMMARY " + json.dumps(summary, ensure_ascii=False))
if strict and not (hard_ok and hub_ok):
    sys.exit(1)
PY
