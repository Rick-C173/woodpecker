#!/usr/bin/env python3
"""E-01 隔离测试环境交付包自测器（默认无需 Docker；--with-docker 供有 Docker 的目标机独立验收）。

默认自测内容（在无 Docker 沙箱可完整执行）：
  1. deploy/test 下 shell 脚本 bash -n、Python 脚本 AST 语法检查与 Go yaml.v3 解析 compose YAML；
     compose 无顶层 name/container_name、端口全绑 127.0.0.1、内存/CPU/PID 上限、独立网络与卷断言；
  2. 用 mock docker + mock go 驱动 envctl.sh，验证权限 0600、密钥不落 stdout、project/库名/CIDR 护栏、
     弱密钥在 docker compose up 前拦截、-p 始终为 wp-r1-*、分阶段 up 成功、down 默认保卷、清卷需二次确认；
  3. 真实进程生命周期测试（fake go 产出 sleep 脚本二进制）：start-host/stop-host 只杀本目录进程，
     对 PID 文件指向他人 sleep 进程的防误杀保护，以及公网 IP 主机 start-host 默认拒绝；
  4. egress_check.sh 验证模型 API Key 绝不打印到终端。
  仅显式传入 --ci-yml / --e2e-yml / --rulesets-dir / --actionlint 时，才附加 G-04 工作流与 ruleset 断言。

--with-docker 模式（在装有 Docker 的干净工作站/云机由非作者执行）：
  额外真实执行 envctl.sh init -> up --topology b -> check --xff -> 容器 label 核验 -> down --volumes 清理。
"""
import argparse
import json
import os
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import time
from pathlib import Path

EXPECTED_D3 = ["backend", "lint", "postgres", "postgres-rewrite", "race", "web", "workflow-lint"]
EXPECTED_D4 = sorted(EXPECTED_D3 + ["api-e2e"])

GO_YAML_HELPER = r'''
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"go.yaml.in/yaml/v3"
)

func norm(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, vv := range x {
			out[k] = norm(vv)
		}
		return out
	case map[any]any:
		out := map[string]any{}
		for k, vv := range x {
			out[fmt.Sprint(k)] = norm(vv)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, vv := range x {
			out[i] = norm(vv)
		}
		return out
	default:
		return v
	}
}

func main() {
	res := map[string]any{}
	for _, p := range os.Args[1:] {
		b, err := os.ReadFile(p)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		var v any
		if err := yaml.Unmarshal(b, &v); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", p, err)
			os.Exit(1)
		}
		res[p] = norm(v)
	}
	if err := json.NewEncoder(os.Stdout).Encode(res); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
'''


class Runner:
    def __init__(self):
        self.results = []

    def record(self, name, ok, detail=""):
        self.results.append({"name": name, "pass": bool(ok), "detail": str(detail)[:2000]})
        print(f"[{'PASS' if ok else 'FAIL'}] {name}" + (f" :: {str(detail)[:400]}" if detail and not ok else ""))

    def run(self, cmd, **kw):
        return subprocess.run(cmd, capture_output=True, text=True, timeout=kw.pop("timeout", 60), **kw)


def parse_yamls(module_dir, real_go, paths):
    with tempfile.TemporaryDirectory(prefix="wp-yamlcheck-") as td:
        helper = Path(td) / "yamlcheck.go"
        helper.write_text(GO_YAML_HELPER)
        p = subprocess.run(
            [real_go, "run", str(helper)] + [str(x) for x in paths],
            cwd=str(module_dir), capture_output=True, text=True, timeout=180,
        )
        if p.returncode != 0:
            raise RuntimeError(f"Go yaml.v3 解析失败: {p.stderr[:500]}")
        raw = json.loads(p.stdout)
        return {Path(k).name if Path(k).name in ("ci.yml", "e2e.yml") else k: v for k, v in raw.items()}, raw


def make_fake_docker(bin_dir: Path, log_path: Path):
    script = bin_dir / "docker"
    script.write_text(
        r'''#!/usr/bin/env python3
import os, re, sys

args = sys.argv[1:]
log = os.environ["FAKE_DOCKER_LOG"]
dbs_file = os.environ["FAKE_DOCKER_DBS"]
with open(log, "a") as f:
    f.write("ENV_PROJECT=%s ARGS=%s\n" % (os.environ.get("COMPOSE_PROJECT_NAME", ""), " ".join(args)))

joined = " ".join(args)
if "system prune" in joined or "volume prune" in joined or "image prune" in joined:
    with open(log, "a") as f:
        f.write("VIOLATION_PRUNE " + joined + "\n")
    sys.exit(99)

FLAGS_WITH_VAL = {"-f", "--file", "-p", "--project-name", "--env-file", "--project-directory"}

if args and args[0] == "compose":
    i = 1
    sub = None
    sub_idx = None
    files = []
    pnames = []
    while i < len(args):
        a = args[i]
        if a in FLAGS_WITH_VAL:
            if a in ("-f", "--file"):
                files.append(args[i + 1])
            if a in ("-p", "--project-name"):
                pnames.append(args[i + 1])
            i += 2
            continue
        if a.startswith("-"):
            i += 1
            continue
        sub = a
        sub_idx = i
        break
    if sub == "version":
        print("Docker Compose version v2.29.7")
    elif sub == "down":
        with open(log, "a") as f:
            f.write("DOWN_CALLED project=%s files=%s flags=%s\n" % (pnames, files, " ".join(args[sub_idx + 1:])))
    elif sub == "exec":
        rest = args[sub_idx + 1:]
        j = 0
        svc = None
        cmd = []
        while j < len(rest):
            if rest[j] in ("-T", "--no-TTY", "--interactive"):
                j += 1
                continue
            svc = rest[j]
            cmd = rest[j + 1:]
            break
        if svc == "api":
            if cmd and cmd[0] == "true":
                sys.exit(0)
            print("# HELP wp_test_ok metric\nwp_test_ok 1")
        elif svc == "postgres":
            sql = " ".join(cmd)
            m = re.search(r"datname='([^']+)'", sql)
            if m:
                db = m.group(1)
                existing = set(open(dbs_file).read().split())
                print("1" if db in existing else "")
            else:
                mc = re.search(r'CREATE DATABASE "([^"]+)"', sql)
                if mc:
                    with open(dbs_file, "a") as f:
                        f.write(mc.group(1) + "\n")
                    print("CREATE DATABASE")
    sys.exit(0)

if args and args[0] in ("info", "ps"):
    sys.exit(0)
sys.exit(0)
'''
    )
    script.chmod(0o755)


def make_fake_go(bin_dir: Path):
    script = bin_dir / "go"
    script.write_text(
        r'''#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "build" ]]; then
  out=""
  while [[ $# -gt 0 ]]; do
    if [[ "$1" == "-o" ]]; then out="$2"; shift 2; continue; fi
    shift
  done
  cat > "$out" <<'PYEOF'
#!/usr/bin/python3
import time
time.sleep(3600)
PYEOF
  chmod 0755 "$out"
  exit 0
fi
exit 0
'''
    )
    script.chmod(0o755)


def make_fake_hostname(bin_dir: Path, ip_text: str):
    p = bin_dir / "hostname"
    p.write_text(f'#!/usr/bin/env bash\necho "{ip_text}"\n')
    p.chmod(0o755)


def run_envctl(envctl: Path, project_root_env: dict, args, extra_env=None):
    env = dict(project_root_env)
    if extra_env:
        env.update(extra_env)
    return subprocess.run(["bash", str(envctl)] + args, cwd=str(project_root_env["REPO_CWD"]), env=env,
                          capture_output=True, text=True, timeout=60)


def make_fake_gh(bin_dir: Path, state_dir: Path, verify_mode="good"):
    gh = bin_dir / "gh"
    state_file = state_dir / "gh_calls.jsonl"
    payloads_dir = state_dir / "gh_payloads"
    payloads_dir.mkdir(parents=True, exist_ok=True)
    gh.write_text(
        r'''#!/usr/bin/env python3
import json, os, sys

state_file = os.environ["FAKE_GH_CALLS"]
pdir = os.environ["FAKE_GH_PAYLOADS"]
args = sys.argv[1:]
stdin_data = ""
if "--input" in args:
    stdin_data = sys.stdin.read()
with open(state_file, "a") as f:
    f.write(json.dumps({"args": args, "stdin": stdin_data}) + "\n")

def jq_filter(obj, jq_expr):
    if not jq_expr:
        return json.dumps(obj)
    if jq_expr == ".login":
        return "ops-admin"
    if jq_expr.startswith(".permissions.admin"):
        return "true"
    if jq_expr.startswith(".id"):
        return str(obj.get("id"))
    if jq_expr.startswith("._links"):
        return (obj.get("_links", {}).get("self", {}).get("href")) or "https://api.github.com/mock"
    if jq_expr == ".content":
        return obj.get("content", "")
    return json.dumps(obj)

def out(obj):
    jq_expr = None
    if "--jq" in args:
        jq_expr = args[args.index("--jq") + 1]
    if jq_expr is not None and obj is not None:
        r = jq_filter(obj, jq_expr)
        print(r)
    elif obj is not None:
        print(json.dumps(obj))

# parse -X METHOD and endpoint
method = "GET"
if "-X" in args:
    method = args[args.index("-X") + 1]
nonopt = []
skip = False
for i, a in enumerate(args):
    if skip:
        skip = False
        continue
    if a in ("-X", "--jq", "--input", "-f", "-F"):
        if a in ("-f", "-F"):
            skip = True
        else:
            skip = True
        continue
    if a.startswith("-"):
        continue
    nonopt.append(a)
# args[0] is 'api'
endpoint = nonopt[1] if nonopt and nonopt[0] == "api" else (nonopt[0] if nonopt else "")

with open(os.path.join(pdir, "writes.jsonl"), "a") as wf:
    if method in ("POST", "PUT", "PATCH", "DELETE"):
        wf.write(json.dumps({"method": method, "endpoint": endpoint, "body": stdin_data}) + "\n")

if method == "GET":
    if endpoint == "user":
        out({"login": "ops-admin"})
    elif endpoint == "repos/Rick-C173/woodpecker":
        out({"permissions": {"admin": True}, "private": False})
    elif endpoint.startswith("repos/Rick-C173/woodpecker/rulesets"):
        out([
            {"id": 101, "name": "protect-main", "target": "branch", "enforcement": "active",
             "conditions": {"ref_name": {"include": ["refs/heads/main"], "exclude": []}},
             "rules": [{"type": "pull_request", "parameters": {"required_approving_review_count": 0}}],
             "bypass_actors": [{"actor_id": 5, "actor_type": "RepositoryRole"}]}
        ])
    elif endpoint == "repos/Rick-C173/woodpecker/branches/main/protection":
        out({"required_status_checks": {"contexts": ["smoke"]}})
    elif endpoint == "repos/Rick-C173/woodpecker/branches/dev/protection":
        print("not found", file=sys.stderr)
        sys.exit(1)
    elif "/check-runs" in endpoint:
        mode = os.environ.get("FAKE_GH_VERIFY_MODE", "good")
        ctxs = ["workflow-lint", "lint", "backend", "postgres", "race", "web", "postgres-rewrite"]
        if mode == "bad":
            ctxs.remove("postgres-rewrite")
        out({"total_count": len(ctxs), "check_runs": [{"name": c, "status": "completed", "conclusion": "success"} for c in ctxs]})
    elif "/contents/.github/workflows/ci.yml" in endpoint:
        import base64
        ci_path = os.environ.get("FAKE_GH_CI_YML", "")
        b = base64.b64encode(open(ci_path, "rb").read()).decode() if ci_path else ""
        out({"content": b})
    else:
        out({})
elif method in ("PUT", "POST"):
    body = json.loads(stdin_data) if stdin_data else {}
    rid = 101 if method == "PUT" and endpoint.endswith("/101") else (102 if method == "POST" else 101)
    out({"id": rid, "name": body.get("name", ""), "_links": {"self": {"href": f"https://api.github.com/repos/Rick-C173/woodpecker/rulesets/{rid}"}}})
sys.exit(0)
'''
    )
    gh.chmod(0o755)


def main():
    ap = argparse.ArgumentParser()
    script_dir = Path(__file__).resolve().parent
    ap.add_argument("--package-dir", default=str(script_dir.parent))
    ap.add_argument("--module-dir", default="")
    ap.add_argument("--ci-yml", default="")
    ap.add_argument("--e2e-yml", default="")
    ap.add_argument("--rulesets-dir", default="")
    ap.add_argument("--actionlint", default="")
    ap.add_argument("--report-dir", required=True)
    ap.add_argument("--with-docker", action="store_true")
    args = ap.parse_args()

    pkg = Path(args.package_dir).resolve()
    scripts = pkg / "scripts"
    envctl = scripts / "envctl.sh"
    report_dir = Path(args.report_dir).resolve()
    report_dir.mkdir(parents=True, exist_ok=True)

    module_dir = Path(args.module_dir).resolve() if args.module_dir else None
    if module_dir is None:
        cur = pkg
        while cur != cur.parent:
            if (cur / "go.mod").exists():
                module_dir = cur
                break
            cur = cur.parent
    assert module_dir and (module_dir / "go.mod").exists(), "找不到 go.mod（传 --module-dir）"

    real_go = os.environ.get("REAL_GO") or shutil.which("go") or "/usr/local/go/bin/go"

    # G-04 的 ci.yml/e2e.yml/rulesets 结构不属于 E-01 deploy/test 目录；仅在显式传参时附加校验，避免默认自测耦合未合入任务。
    ci_yml = Path(args.ci_yml).resolve() if args.ci_yml else None
    e2e_yml = Path(args.e2e_yml).resolve() if args.e2e_yml else None
    rulesets_dir = Path(args.rulesets_dir).resolve() if args.rulesets_dir else None

    r = Runner()

    # ---------- 1. 本包脚本语法与 YAML 结构校验 ----------
    sh_files = sorted(scripts.glob("*.sh"))
    sh_rc = [str(p.name) for p in sh_files if r.run(["bash", "-n", str(p)]).returncode != 0]
    py_files = sorted(scripts.glob("*.py")) + [Path(__file__).resolve()]
    import ast
    py_bad = []
    for pf in py_files:
        try:
            ast.parse(pf.read_text(encoding="utf-8"), filename=str(pf))
        except SyntaxError as e:
            py_bad.append(f"{pf.name}:{e}")
    r.record("deploy/test 全部 shell 脚本通过 bash -n、Python 脚本通过 AST 语法检查",
             not sh_rc and not py_bad, f"sh_bad={sh_rc} py_bad={py_bad}")

    if args.actionlint:
        al = Path(args.actionlint)
        if ci_yml and al.exists():
            p = r.run([str(al), "-color"], cwd=str(ci_yml.parent.parent))
            r.record("actionlint 指定工作流静态检查退出码 0", p.returncode == 0, p.stdout + p.stderr)

    compose_ymls = [
        pkg / "compose.deps.yml", pkg / "compose.test.yml", pkg / "compose.test.it-ports.yml",
        pkg / "compose.prebuilt.yml",
    ]
    yml_paths = list(compose_ymls)
    if ci_yml and e2e_yml:
        yml_paths += [ci_yml, e2e_yml]
    _, raw = parse_yamls(module_dir, real_go, yml_paths)
    cdeps = raw[str(pkg / "compose.deps.yml")]
    ctest = raw[str(pkg / "compose.test.yml")]
    citp = raw[str(pkg / "compose.test.it-ports.yml")]
    cpre = raw[str(pkg / "compose.prebuilt.yml")]

    if ci_yml and e2e_yml:
        ci = raw[str(ci_yml)]
        e2e = raw[str(e2e_yml)]
        on_ci = ci.get("on") or ci.get(True)
        r.record("ci.yml on 触发包含 [main, dev] push + pull_request + workflow_call + workflow_dispatch",
                 isinstance(on_ci, dict) and on_ci.get("push", {}).get("branches") == ["main", "dev"]
                 and "pull_request" in on_ci and "workflow_call" in on_ci and "workflow_dispatch" in on_ci,
                 str(on_ci))
        job_names = sorted(ci["jobs"].keys())
        r.record("ci.yml 恰为 D3 的 7 个非矩阵 job（无 continue-on-error、无 api-e2e）",
                 job_names == EXPECTED_D3 and all("strategy" not in j and not j.get("continue-on-error") for j in ci["jobs"].values()),
                 str(job_names))
        on_e2e = e2e.get("on") or e2e.get(True)
        r.record("e2e.yml 保留 schedule/workflow_dispatch，无 continue-on-error",
                 "schedule" in on_e2e and "workflow_dispatch" in on_e2e and "continue-on-error" not in json.dumps(e2e),
                 str(on_e2e))

        # ruleset JSON 与 ci job 名精确一致（仅显式传入 rulesets-dir 时检查）
        if rulesets_dir and (rulesets_dir / "protect-main.json").exists():
            for fn in ("protect-main.json", "protect-dev.json"):
                doc = json.loads((rulesets_dir / fn).read_text())
                ctxs = sorted(c["context"] for rule in doc["rules"] if rule["type"] == "required_status_checks"
                              for c in rule["parameters"]["required_status_checks"])
                r.record(f"{fn} 必需 context 与 ci.yml job 名一致且 bypass 为空",
                         ctxs == sorted(job_names) and doc["bypass_actors"] == [], str(ctxs))

    # compose 隔离与安全结构
    all_compose = [cdeps, ctest, citp, cpre]
    no_top_name = all("name" not in c for c in all_compose)
    no_cname = all("container_name" not in s for c in all_compose for s in (c.get("services") or {}).values())
    no_auto_restart = all(s.get("restart") not in ("always", "unless-stopped") for c in all_compose for s in (c.get("services") or {}).values())
    r.record("compose 无顶层 name/container_name，restart 非 unless-stopped（防故障演练干扰）",
             no_top_name and no_cname and no_auto_restart, "")

    port_map = {name: svc.get("ports", []) for name, svc in ctest["services"].items()}
    all_ports = [str(p) for ports in port_map.values() for p in ports]
    expected_mapped = {"api", "postgres", "redis", "mock-llm"}
    ports_all_loopback = (
        set(port_map) == {"api", "worker", "postgres", "redis", "mock-llm"}
        and all(len(port_map.get(k) or []) == 1 for k in expected_mapped)
        and not port_map.get("worker")
        and all(p.startswith("127.0.0.1:") and "0.0.0.0" not in p for p in all_ports)
    )
    r.record("拓扑 B 所有宿主机发布端口均仅绑 127.0.0.1，worker 无宿主机端口映射",
             ports_all_loopback, str(port_map))

    def _mem_mb(v):
        s = str(v).strip().lower()
        for suffix, mult in (("gib", 1024.0), ("gb", 1000.0), ("g", 1024.0), ("mib", 1.0), ("mb", 1.0), ("m", 1.0), ("kb", 1 / 1024), ("k", 1 / 1024)):
            if s.endswith(suffix):
                return float(s[:-len(suffix)]) * mult
        return float(s) / (1024 * 1024)

    mem_limits = {n: s.get("mem_limit") for n, s in ctest["services"].items()}
    total_mem_mb = sum(_mem_mb(v) for v in mem_limits.values() if v is not None)
    nets = set((ctest.get("networks") or {}).keys())
    vols = set((ctest.get("volumes") or {}).keys())
    svc_net_ok = all(s.get("networks") == ["e01_net"] for s in ctest["services"].values())
    r.record("拓扑 B 每服务均设 mem_limit/memswap_limit/cpus/pids_limit，RAM 上限总和 ≤1024MiB，独立网络与命名卷",
             len(mem_limits) == 5 and all(mem_limits.values())
             and all("memswap_limit" in s and "cpus" in s and "pids_limit" in s for s in ctest["services"].values())
             and total_mem_mb <= 1024 and nets == {"e01_net"} and svc_net_ok
             and {"pg_data", "redis_data", "uploads_data"} <= vols,
             f"mem_limits={mem_limits} total_mb={total_mem_mb} nets={nets} vols={vols}")

    # 预编译覆盖文件只改 build，不改 ports / mem_limit / environment
    cpre_svc = cpre.get("services") or {}
    r.record("compose.prebuilt.yml 仅覆盖 build.context/dockerfile/args，不放宽任何端口或资源边界",
             set(cpre_svc) == {"api", "worker", "mock-llm"}
             and all(set(s.keys()) == {"build"} for s in cpre_svc.values()), str(list(cpre_svc)))

    api_env = ctest["services"]["api"]["environment"]
    wk_env = ctest["services"]["worker"]["environment"]
    r.record("拓扑 B APP_ENV=production、worker 无引导密码且 BOOTSTRAP_MODE=disabled、api/worker 共享 uploads 卷",
             api_env.get("APP_ENV") == "production" and wk_env.get("APP_ENV") == "production"
             and wk_env.get("BOOTSTRAP_MODE") == "disabled"
             and "BOOTSTRAP_SYSADMIN_PASSWORD" not in wk_env and "BOOTSTRAP_TENANT_ADMIN_PASSWORD" not in wk_env
             and api_env.get("TRUSTED_PROXIES") == "${TRUSTED_PROXIES:-}"
             and api_env.get("BOOTSTRAP_MODE") == "${BOOTSTRAP_MODE:-env}"
             and "uploads_data:/data/uploads" in ctest["services"]["api"]["volumes"]
             and "uploads_data:/data/uploads" in ctest["services"]["worker"]["volumes"]
             and wk_env.get("WORKER_ID") == "${WORKER_ID:?}"
             and str(api_env.get("LOG_TO_FILE")) == "false" and str(wk_env.get("LOG_TO_FILE")) == "false",
             "")
    deps_ports = cdeps["services"]["postgres"]["ports"] + cdeps["services"]["redis"]["ports"]
    r.record("拓扑 A PG/Redis 仅发布宿主机 127.0.0.1 端口",
             all(str(p).startswith("127.0.0.1:") for p in deps_ports), str(deps_ports))

    df_txt = (pkg / "Dockerfile.backend").read_text()
    df_instr = "\n".join(l for l in df_txt.splitlines() if l.strip() and not l.strip().startswith("#"))
    r.record("Dockerfile.backend 指令不含前端构建且编译 server/adminctl/mock-llm、非 root 运行",
             "web-builder" not in df_instr and "npm ci" not in df_instr and "npm run build" not in df_instr
             and not re.search(r"^COPY\s+web/", df_instr, re.M)
             and "./cmd/server" in df_instr and "./cmd/adminctl" in df_instr and "./cmd/mock-llm" in df_instr
             and "USER woodpecker" in df_instr and "CGO_ENABLED=0" in df_instr, "")

    # ---------- 2 & 3. envctl.sh 行为测试（mock docker + mock go + 真实进程生命周期） ----------
    with tempfile.TemporaryDirectory(prefix="wp-env-selftest-") as td:
        td = Path(td)
        fakebin = td / "fakebin"
        fakebin.mkdir()
        flog = td / "docker.log"
        dbs = td / "dbs.txt"
        dbs.write_text("postgres\n")
        make_fake_docker(fakebin, flog)
        make_fake_go(fakebin)

        # envctl.sh 内部固定 cd 到自身包根（deploy/test/scripts/../../..），-f deploy/test/... 均相对该根解析
        repo_cwd = pkg.parent.parent

        # 自测代码不读取主机真实密钥：全新干净 env
        clean_env = {
            "PATH": f"{fakebin}:/usr/local/bin:/usr/bin:/bin",
            "HOME": str(td / "home"),
            "REPO_CWD": str(repo_cwd),
            "FAKE_DOCKER_LOG": str(flog),
            "FAKE_DOCKER_DBS": str(dbs),
            "COMPOSE_PROJECT_NAME": "woodpecker",  # 故意放入错误默认名，验证 -p 一定覆盖它
            "LANG": "C.UTF-8",
        }
        state_root = td / "state"

        p = run_envctl(envctl, clean_env, ["init", "--state-root", str(state_root)])
        r.record("envctl 未设 project 拒绝 init 且不调用 docker", p.returncode != 0 and not flog.exists(), p.stderr[-200:])

        for badp in ("woodpecker", "wp-r1-Bad", "wp-r1-", "wp-r1-" + "a" * 45, "default"):
            p = run_envctl(envctl, clean_env, ["init", "--project", badp, "--state-root", str(state_root)])
            if p.returncode == 0:
                r.record(f"非法 project {badp} 被拒绝", False, "unexpected rc=0")
                break
        else:
            r.record("5 种非法 project（woodpecker/大写/空后缀/超长/default）全部拒绝 init", True)

        proj = "wp-r1-selftest1"
        p = run_envctl(envctl, clean_env, ["init", "--project", proj, "--state-root", str(state_root)])
        env_file = state_root / proj / "runtime.env"
        kv = {}
        for line in env_file.read_text().splitlines():
            if "=" in line:
                k, v = line.split("=", 1)
                kv[k] = v
        secret_vals = [kv[k] for k in ("JWT_SECRET", "ENCRYPTION_KEY", "POSTGRES_PASSWORD", "REDIS_PASSWORD",
                                       "BOOTSTRAP_SYSADMIN_PASSWORD", "BOOTSTRAP_TENANT_ADMIN_PASSWORD")]
        leaked = any(s in (p.stdout + p.stderr) for s in secret_vals)
        mode = env_file.stat().st_mode & 0o777
        dir_mode = env_file.parent.stat().st_mode & 0o777
        r.record("init 生成 0600 文件/0700 目录、APP_DB 与 IT_DB 分离且均含 _test、终端不泄漏任何密钥",
                 p.returncode == 0 and mode == 0o600 and dir_mode == 0o700 and not leaked
                 and kv["APP_DB"].endswith("_app_test") and kv["IT_DB"].endswith("_it_test")
                 and kv["APP_DB"] != kv["IT_DB"] and len(set(secret_vals)) == 6,
                 f"rc={p.returncode} mode={oct(mode)} leaked={leaked}")

        p2 = run_envctl(envctl, clean_env, ["init", "--project", proj, "--state-root", str(state_root)])
        r.record("init 拒绝覆盖已有 runtime.env（防 ENCRYPTION_KEY 轮换破坏密文）", p2.returncode != 0 and "ENCRYPTION_KEY" in p2.stderr, "")

        p = run_envctl(envctl, clean_env, ["preflight", "--project", proj, "--state-root", str(state_root)])
        r.record("合法生成配置 preflight 通过", p.returncode == 0, p.stderr)

        # 逐项篡改负向测试：up 必须失败且 docker 日志里不得出现 up 调用
        def test_tamper(key, badval, label):
            good_text = env_file.read_text()
            new_lines = []
            found = False
            for ln in good_text.splitlines():
                if ln.startswith(key + "="):
                    new_lines.append(f"{key}={badval}")
                    found = True
                else:
                    new_lines.append(ln)
            if not found:
                new_lines.append(f"{key}={badval}")
            env_file.write_text("\n".join(new_lines) + "\n")
            env_file.chmod(0o600)
            flog.write_text("")
            pu = run_envctl(envctl, clean_env, ["up", "--topology", "b", "--project", proj, "--state-root", str(state_root)])
            logtxt = flog.read_text() if flog.exists() else ""
            ok = pu.returncode != 0 and "up -d" not in logtxt
            env_file.write_text(good_text)
            env_file.chmod(0o600)
            r.record(label, ok, f"rc={pu.returncode} log={logtxt[:200]}")

        test_tamper("JWT_SECRET", "password8", "up 前拦截弱 JWT（password8）且不调用 docker compose up")
        test_tamper("ENCRYPTION_KEY", "short", "up 前拦截弱 ENCRYPTION_KEY")
        test_tamper("BOOTSTRAP_SYSADMIN_PASSWORD", "CHANGE_ME_01234567890123456789012345678901", "up 前拦截 CHANGE_ME 引导密码")
        test_tamper("FETCH_ALLOW_CIDRS", "0.0.0.0/0", "up 前拦截 FETCH_ALLOW_CIDRS=0.0.0.0/0")
        test_tamper("FETCH_ALLOW_CIDRS", "169.254.169.254/32", "up 前拦截云元数据链路本地地址 169.254.169.254/32")
        test_tamper("TRUSTED_PROXIES", "0.0.0.0/0", "up 前拦截 TRUSTED_PROXIES 0.0.0.0/0")
        test_tamper("APP_DB", "woodpecker", "up 前拦截不含 _test 的 APP_DB=woodpecker")
        test_tamper("IT_DB", kv["APP_DB"], "up 前拦截 IT_DB 与运行中服务库 APP_DB 相同")

        # 权限过宽拒绝
        env_file.chmod(0o644)
        p = run_envctl(envctl, clean_env, ["preflight", "--project", proj, "--state-root", str(state_root)])
        env_file.chmod(0o600)
        r.record("runtime.env 权限 0644 被 preflight 拒绝", p.returncode != 0, "")

        # 正常拓扑 B up：全部 compose 调用 -p 与 COMPOSE_PROJECT_NAME 必须为 $proj
        flog.write_text("")
        p = run_envctl(envctl, clean_env, ["up", "--topology", "b", "--project", proj, "--state-root", str(state_root)])
        logtxt = flog.read_text()
        # 只检查带 --env-file 的项目级 compose 调用（排除 require_docker 的全局 `compose version`）
        compose_lines = [l for l in logtxt.splitlines() if "ARGS=compose --env-file " in l]
        all_proj_ok = all(f" -p {proj} " in f" {l} " for l in compose_lines) and all(f"ENV_PROJECT={proj} " in l for l in compose_lines)
        r.record("拓扑 B up 成功且所有 compose 调用显式 -p wp-r1-*（覆盖环境 COMPOSE_PROJECT_NAME=woodpecker）",
                 p.returncode == 0 and compose_lines and all_proj_ok and "CREATE DATABASE" in logtxt and kv["IT_DB"] in logtxt,
                 f"rc={p.returncode} stderr={p.stderr[-300:]}")

        # down 默认保卷，--volumes 需二次确认
        flog.write_text("")
        p1 = run_envctl(envctl, clean_env, ["down", "--project", proj, "--state-root", str(state_root)])
        down_txt1 = flog.read_text()
        flog.write_text("")
        p2 = run_envctl(envctl, clean_env, ["down", "--volumes", "--project", proj, "--state-root", str(state_root)])
        down_txt2 = flog.read_text()
        p3 = run_envctl(envctl, clean_env, ["down", "--volumes", "--project", proj, "--confirm-project", proj,
                                           "--purge-secrets", "--state-root", str(state_root)])
        down_txt3 = flog.read_text()
        no_v_flag = not re.search(r"(?:\s|^)-v(?:\s|$)", down_txt1)
        has_v_flag = bool(re.search(r"(?:\s|^)-v(?:\s|$)", down_txt3))
        r.record("down 默认保卷；--volumes 无确认拒绝；带确认才 down -v 且可 --purge-secrets 删密钥文件",
                 p1.returncode == 0 and no_v_flag
                 and p2.returncode != 0 and "DOWN_CALLED" not in down_txt2
                 and p3.returncode == 0 and has_v_flag and not env_file.exists(),
                 f"p1={p1.returncode} p2={p2.returncode} p3={p3.returncode}")

        # start-host 公网 IP 默认拒绝 + 生命周期与 PID 防误杀
        make_fake_hostname(fakebin, "47.108.65.68 10.0.0.2")
        # 重新 init（上一用例已 --purge-secrets）
        run_envctl(envctl, clean_env, ["init", "--project", proj, "--state-root", str(state_root)])
        p_pub = run_envctl(envctl, clean_env, ["start-host", "--workers", "2", "--project", proj, "--state-root", str(state_root)])
        r.record("公网 IP 主机（47.108.65.68）start-host 默认拒绝（0.0.0.0 绑定风险护栏）",
                 p_pub.returncode != 0 and "公网 IP" in p_pub.stderr, p_pub.stderr[-200:])

        make_fake_hostname(fakebin, "10.71.160.62 172.18.0.1")
        p_start = run_envctl(envctl, clean_env, ["start-host", "--workers", "2", "--project", proj, "--state-root", str(state_root)])
        pid_dir = state_root / proj / "pids"
        pid_files = sorted(pid_dir.glob("*.pid")) if pid_dir.exists() else []
        # 防 PID 复用测试：启动一个无关 sleep 进程并把它的 PID 放进本目录 pid 文件
        decoy = subprocess.Popen(["/usr/bin/sleep", "300"])
        (pid_dir / "decoy.pid").write_text(str(decoy.pid))
        p_stop = run_envctl(envctl, clean_env, ["stop-host", "--project", proj, "--state-root", str(state_root)])
        time.sleep(0.3)
        our_pids_alive = []
        # 从 start 输出提取本环境 pid
        started_pids = [int(x) for x in re.findall(r"pid=(\d+)", p_start.stdout)]
        for spid in started_pids:
            try:
                os.kill(spid, 0)
                st = Path(f"/proc/{spid}/stat").read_text().split()[2]
                if st != "Z":
                    our_pids_alive.append(spid)
            except (ProcessLookupError, PermissionError, FileNotFoundError, IndexError):
                pass
        decoy_alive = decoy.poll() is None
        decoy.terminate()
        decoy.wait(timeout=5)
        r.record("start-host 启动 mock/api/2 workers 共 4 进程，stop-host 全停且不误杀非本目录进程（PID 复用保护）",
                 p_start.returncode == 0 and len(started_pids) == 4 and len(pid_files) == 4
                 and len(our_pids_alive) == 0 and decoy_alive and p_stop.returncode == 0,
                 f"rc_start={p_start.returncode} pids={started_pids} alive={our_pids_alive} decoy_alive={decoy_alive} err={p_start.stderr[-300:]}")
        run_envctl(envctl, clean_env, ["down", "--volumes", "--purge-secrets", "--confirm-project", proj,
                                      "--project", proj, "--state-root", str(state_root)])

    # ---------- 4. apply-rulesets.sh 测试（仅在显式传入 rulesets_dir 与 ci_yml 时执行） ----------
    if rulesets_dir and ci_yml and (rulesets_dir / "apply-rulesets.sh").exists():
        ars = rulesets_dir / "apply-rulesets.sh"
        with tempfile.TemporaryDirectory(prefix="wp-ruleset-test-") as td:
            td = Path(td)
            ghbin = td / "ghbin"
            ghbin.mkdir()
            state_d = td / "ghstate"
            state_d.mkdir()
            calls_f = state_d / "calls.jsonl"
            make_fake_gh(ghbin, state_d)
            ghenv = {
                "PATH": f"{ghbin}:/usr/local/bin:/usr/bin:/bin",
                "HOME": str(td),
                "FAKE_GH_CALLS": str(calls_f),
                "FAKE_GH_PAYLOADS": str(state_d / "gh_payloads"),
                "FAKE_GH_CI_YML": str(ci_yml),
                "LANG": "C.UTF-8",
            }

            # dry-run（含完全不把 fake gh 放进 PATH）零写请求
            p_dry = subprocess.run(["bash", str(ars), "--phase", "d3", "--ci-yml", str(ci_yml), "--dry-run"],
                                  env={k: v for k, v in ghenv.items() if k != "PATH"} | {"PATH": "/usr/local/bin:/usr/bin:/bin"},
                                  capture_output=True, text=True, timeout=30)
            calls_txt = calls_f.read_text() if calls_f.exists() else ""
            r.record("rulesets dry-run 无需 gh 认证、零写接口调用且渲染 7 contexts",
                     p_dry.returncode == 0 and calls_txt == "" and '"workflow-lint"' in p_dry.stdout, p_dry.stderr)

            # apply 缺 --verified-sha 拒绝且零写
            p_no_sha = subprocess.run(["bash", str(ars), "--phase", "d3", "--apply"], env=ghenv,
                                      capture_output=True, text=True, timeout=30)
            wfile = state_d / "gh_payloads" / "writes.jsonl"
            writes1 = wfile.read_text() if wfile.exists() else ""
            r.record("rulesets --apply 未提供 --verified-sha 拒绝且零 PUT/POST",
                     p_no_sha.returncode != 0 and writes1 == "", f"rc={p_no_sha.returncode} writes={writes1[:200]}")

            # apply verified-sha 上缺 postgres-rewrite context 拒绝且零写
            env_bad = dict(ghenv, FAKE_GH_VERIFY_MODE="bad")
            p_bad = subprocess.run(["bash", str(ars), "--phase", "d3", "--verified-sha", "badsha123", "--apply"], env=env_bad,
                                   capture_output=True, text=True, timeout=30)
            writes2 = wfile.read_text() if wfile.exists() else ""
            r.record("rulesets --apply 指定 commit 缺 postgres-rewrite success check-run 时拒绝且零写（防 verify/ 前缀错配）",
                     p_bad.returncode != 0 and writes2 == "", f"rc={p_bad.returncode} writes={writes2[:200]}")

            # 正常 apply
            audit_dir = td / "audit"
            p_ok = subprocess.run(["bash", str(ars), "--phase", "d3", "--verified-sha", "goodsha123",
                                   "--out-dir", str(audit_dir), "--apply"], env=ghenv,
                                  capture_output=True, text=True, timeout=30)
            writes3 = [json.loads(x) for x in wfile.read_text().splitlines()] if wfile.exists() else []
            bodies_ok = True
            for w in writes3:
                if w["method"] in ("PUT", "POST") and w["body"]:
                    b = json.loads(w["body"])
                    ctxs = sorted(c["context"] for rule in b.get("rules", []) if rule["type"] == "required_status_checks"
                                  for c in rule["parameters"]["required_status_checks"])
                    if b.get("bypass_actors") != [] or b.get("enforcement") != "active" or ctxs != EXPECTED_D3:
                        bodies_ok = False
            methods_eps = [(w["method"], w["endpoint"]) for w in writes3 if w["method"] in ("PUT", "POST")]
            before_file = audit_dir / "before-rulesets.json"
            r.record("rulesets --apply 先备份（含旧 bypass_actors 原样留存）再 PUT 已有 protect-main(id=101)、POST 新建 protect-dev，bypass 清空为 []",
                     p_ok.returncode == 0 and before_file.exists()
                     and json.loads(before_file.read_text())[0]["bypass_actors"] != []
                     and ("PUT", "repos/Rick-C173/woodpecker/rulesets/101") in methods_eps
                     and ("POST", "repos/Rick-C173/woodpecker/rulesets") in methods_eps
                     and bodies_ok and "经典 branch protection" in p_ok.stderr,
                     f"rc={p_ok.returncode} methods={methods_eps} stderr={p_ok.stderr[-400:]}")

            # 回滚
            if wfile.exists():
                wfile.write_text("")
            p_rb = subprocess.run(["bash", str(ars), "--restore", "--backup-dir", str(audit_dir), "--apply"], env=ghenv,
                                  capture_output=True, text=True, timeout=30)
            rb_writes = [json.loads(x) for x in wfile.read_text().splitlines()] if wfile.exists() else []
            rb_body = json.loads(rb_writes[0]["body"]) if rb_writes else {}
            r.record("rulesets --restore 按原 id=101 PUT 回变更前备份配置",
                     p_rb.returncode == 0 and len(rb_writes) == 1
                     and rb_writes[0]["endpoint"] == "repos/Rick-C173/woodpecker/rulesets/101"
                     and rb_body.get("rules") == json.loads(before_file.read_text())[0]["rules"],
                     f"rc={p_rb.returncode} rb_writes={len(rb_writes)}")

    # ---------- 5. egress_check.sh 密钥不打印测试 ----------
    eg = scripts / "egress_check.sh"
    sentinel = "sk-sentinel-DONOTPRINT-9f8e7d6c"
    with tempfile.TemporaryDirectory() as td:
        marker = Path(td) / "server_saw_auth.txt"
        import http.server, threading
        class H(http.server.BaseHTTPRequestHandler):
            def do_GET(self):
                marker.write_text(self.headers.get("Authorization", ""))
                self.send_response(200)
                self.end_headers()
                self.wfile.write(b'{"data":[]}')
            def log_message(self, *a):
                pass
        srv = http.server.HTTPServer(("127.0.0.1", 0), H)
        th = threading.Thread(target=srv.serve_forever, daemon=True)
        th.start()
        port = srv.server_address[1]
        eenv = dict(os.environ, MODEL_BASE_URL=f"http://127.0.0.1:{port}/v1", MODEL_API_KEY=sentinel, NO_PROXY="127.0.0.1,localhost")
        # urllib 仍尊重 no_proxy；NO_PROXY 已含 127.0.0.1
        eenv["http_proxy"] = ""
        eenv["HTTP_PROXY"] = ""
        p_eg = r.run(["bash", str(eg)], env=eenv, timeout=120)
        srv.shutdown()
        saw_auth = marker.read_text() if marker.exists() else ""
        leaked_eg = sentinel in (p_eg.stdout + p_eg.stderr)
        r.record("egress_check.sh 向模型端点发送鉴权头但 stdout/stderr 绝不打印 API Key 明文",
                 p_eg.returncode == 0 and saw_auth == f"Bearer {sentinel}" and not leaked_eg,
                 f"saw_auth_ok={saw_auth.startswith('Bearer sk-')} leaked={leaked_eg} out={p_eg.stdout[-300:]}")

    # ---------- 6. 可选：真实 Docker 端到端验收 ----------
    if args.with_docker:
        with tempfile.TemporaryDirectory(prefix="wp-e2e-real-docker-") as td:
            proj = "wp-r1-qa" + str(os.getpid())[-4:]
            sroot = Path(td) / "state"
            eenv = dict(os.environ)
            eenv.pop("COMPOSE_PROJECT_NAME", None)
            r.repo_cwd = module_dir
            envctl_args = ["--project", proj, "--state-root", str(sroot)]
            try:
                p1 = r.run(["bash", str(envctl), "init"] + envctl_args, cwd=str(module_dir), env=eenv, timeout=60)
                r.record("[真实Docker] init", p1.returncode == 0, p1.stderr)
                p2 = r.run(["bash", str(envctl), "up", "--topology", "b"] + envctl_args, cwd=str(module_dir), env=eenv, timeout=900)
                r.record("[真实Docker] up --topology b", p2.returncode == 0, p2.stderr[-800:])
                if p2.returncode == 0:
                    time.sleep(5)
                    p3 = r.run(["bash", str(envctl), "check"] + envctl_args, cwd=str(module_dir), env=eenv, timeout=120)
                    r.record("[真实Docker] healthz/readyz 200、docs 404", p3.returncode == 0, p3.stdout[-500:])
                    # 端口绑定检查：PG/Redis/mock/API 在 127.0.0.1 可连，但宿主机非回环 IP 上必须拒绝连接。
                    ef = sroot / proj / "runtime.env"
                    kv2 = dict(l.split("=", 1) for l in ef.read_text().splitlines() if "=" in l)
                    import socket as _s
                    nonloop = []
                    loopback_bad = []
                    ip_out = subprocess.run(["hostname", "-I"], capture_output=True, text=True).stdout.split()
                    eth_ips = [x for x in ip_out if not x.startswith("127.")]
                    for pk in ("WP_R1_PG_PORT", "WP_R1_REDIS_PORT", "WP_R1_MOCK_PORT", "WP_R1_API_PORT"):
                        port = int(kv2[pk])
                        try:
                            with _s.create_connection(("127.0.0.1", port), timeout=2):
                                pass
                        except OSError:
                            loopback_bad.append(pk)
                        for ip in eth_ips:
                            try:
                                with _s.create_connection((ip, port), timeout=2):
                                    nonloop.append((pk, ip))
                            except OSError:
                                pass
                    r.record("[真实Docker] 拓扑 B PG/Redis/mock/API 仅回环可连、宿主机非回环 IP 不可连",
                             not loopback_bad and not nonloop, f"loopback_bad={loopback_bad} nonloop={nonloop}")
                    ps_out = subprocess.run(["docker", "ps", "--filter", f"label=com.docker.compose.project={proj}", "-q"],
                                            capture_output=True, text=True).stdout.split()
                    insp = subprocess.run(
                        ["docker", "inspect", "--format", "{{.Name}} mem={{.HostConfig.Memory}} swap={{.HostConfig.MemorySwap}}", *ps_out],
                        capture_output=True, text=True).stdout.strip().splitlines() if ps_out else []
                    mem_ok = len(ps_out) == 5 and len(insp) == 5 and all(
                        int(l.split("mem=")[1].split()[0]) > 0 and int(l.split("swap=")[1]) > 0 for l in insp
                    )
                    r.record("[真实Docker] 5 个容器均实际生效 cgroup 内存与 memory-swap 上限", mem_ok, "\n".join(insp))
            finally:
                r.run(["bash", str(envctl), "down", "--volumes", "--purge-secrets", "--confirm-project", proj] + envctl_args,
                      cwd=str(module_dir), env=eenv, timeout=180)

    summary = {
        "total": len(r.results),
        "passed": sum(1 for x in r.results if x["pass"]),
        "failed": sum(1 for x in r.results if not x["pass"]),
        "all_pass": all(x["pass"] for x in r.results),
        "results": r.results,
        "note": "--with-docker 未运行时，不代表容器级 PG17/Redis 链路已在真 Docker 跑通；本报告明确区分离线自测与真 Docker 验收。",
    }
    (report_dir / "selftest-results.json").write_text(json.dumps(summary, ensure_ascii=False, indent=2))
    print(f"SUMMARY total={summary['total']} passed={summary['passed']} failed={summary['failed']} all_pass={summary['all_pass']}")
    return 0 if summary["all_pass"] else 1


if __name__ == "__main__":
    sys.exit(main())
