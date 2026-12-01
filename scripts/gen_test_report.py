# -*- coding: utf-8 -*-
"""Woodpecker 后端全量测试报告生成器。

全部数据来源于工具输出（go test / go tool cover / gremlins / go vet / golangci-lint / apifox-cli），
报告不包含任何手写内容。输出：md/测试报告.html

用法：python scripts/gen_test_report.py
"""
import html
import json
import os
import re
import subprocess
import sys
from datetime import datetime

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT = os.path.join(ROOT, "md", "测试报告.html")
# 测试中间产物目录（bin-*.log / bin-mutation.json / coverage 等），
# 默认仓库根目录；清理工作区时可先移至 %TEMP% 并用 ARTIFACTS_DIR 指向它
ARTIFACTS = os.environ.get("ARTIFACTS_DIR", ROOT)


def read(name):
    path = os.path.join(ARTIFACTS, name)
    if not os.path.exists(path):
        return ""
    with open(path, encoding="utf-8", errors="replace") as f:
        return f.read()


SKIP_PKGS = {"woodpecker/migrations", "woodpecker/internal/testutil", "woodpecker/internal/web"}


def parse_go_test(text):
    """解析 go test 输出：[(pkg, ok/fail, 耗时, coverage|None)]"""
    rows = []
    for line in text.splitlines():
        m = re.match(r"^(ok|FAIL|---)\s+(\S+)\s+([\d.]+)s(?:\s+coverage:\s+([\d.]+)%)?", line)
        if m and m.group(2).startswith("woodpecker/"):
            rows.append({
                "pkg": m.group(2),
                "status": "PASS" if m.group(1) == "ok" else "FAIL",
                "time": float(m.group(3)),
                "cover": float(m.group(4)) if m.group(4) else None,
            })
    return rows


def parse_test_list(text):
    """解析 go test -list 输出：{pkg: [test names]}。
    输出顺序：每个包先列用例名，随后以 `ok\\t<pkg>\\t<time>`（或 FAIL/`?` 无测试）结尾。"""
    pkgs, pending = {}, []
    for line in text.splitlines():
        s = line.strip()
        if not s:
            continue
        m = re.match(r"^(ok|FAIL)\s+(woodpecker/\S+)", line)
        if m:
            if m.group(2) not in pkgs:
                pkgs[m.group(2)] = pending
            pending = []
            continue
        if s.startswith(("?", "can't load", "#")):
            pending = []
            continue
        if s.startswith(("Test", "Example", "Benchmark", "Fuzz")):
            pending.append(s)
    return pkgs


BOUNDARY_RE = re.compile(
    r"(invalid|boundary|edge|empty|blank|malformed|exceed|limit|zero|negative|"
    r"equivalence|out_of_range|outofrange|too_|max|min|short|long|overflow|nil)",
    re.IGNORECASE,
)


def run_cmd(cmd, timeout=300):
    """运行命令返回 (exit_code, stdout)。"""
    try:
        p = subprocess.run(cmd, cwd=ROOT, capture_output=True, text=True,
                           encoding="utf-8", errors="replace", timeout=timeout, shell=True)
        return p.returncode, (p.stdout or "") + (p.stderr or "")
    except Exception as e:  # noqa: BLE001
        return -1, str(e)


def parse_mutation():
    """解析 gremlins/自研 harness JSON 结果：按包汇总变异数量/杀死/存活/未覆盖/超时/效能。"""
    path = os.path.join(ARTIFACTS, "bin-mutation.json")
    if not os.path.exists(path):
        return None
    with open(path, encoding="utf-8", errors="replace") as f:
        data = json.load(f)
    mutants = data.get("mutants") if isinstance(data, dict) else data
    if mutants is None:
        return None
    agg = {}
    for m in mutants:
        pkg = m.get("package") or os.path.dirname(m.get("file", "")).replace("\\", "/") or "unknown"
        # 归一化为模块内包路径
        pkg = pkg.replace("woodpecker/", "").replace("d:/Work/Go/woodpecker/", "")
        st = (m.get("status") or "").upper()
        a = agg.setdefault(pkg, {"total": 0, "KILLED": 0, "LIVED": 0,
                                 "NOT_COVERED": 0, "TIMED_OUT": 0, "SKIPPED": 0})
        a["total"] += 1
        if st in a:
            a[st] += 1
        elif st:
            a[st] = a.get(st, 0) + 1
    for a in agg.values():
        judged = a["KILLED"] + a["LIVED"]
        a["efficacy"] = round(a["KILLED"] / judged * 100, 1) if judged else None
        a["mcover"] = round(judged / a["total"] * 100, 1) if a["total"] else None
    return agg


def parse_web():
    """解析前端测试日志：vitest 汇总 / eslint 问题数 / typecheck 输出。"""
    wt = read("bin-web-test.log")
    wt = re.sub(r"\x1b\[[0-9;]*m", "", wt)  # 去除 ANSI 颜色码
    files = re.search(r"Test Files\s+(\d+)\s+passed", wt)
    tests = re.search(r"Tests\s+([\d,]+)\s+passed", wt)
    failed_tests = re.search(r"Tests\s+([\d,]+)\s+failed", wt)
    lint = read("bin-web-lint.log")
    lm = re.search(r"✖?\s*(\d+)\s+problems?\s*\((\d+)\s+errors?,\s*(\d+)\s+warnings?\)", lint)
    if lm:
        lint_n, lint_err, lint_warn = int(lm.group(1)), int(lm.group(2)), int(lm.group(3))
    elif lint.strip() == "":
        lint_n, lint_err, lint_warn = 0, 0, 0
    else:
        lint_n, lint_err, lint_warn = -1, -1, -1  # 无法解析，视为失败
    tc = read("bin-web-typecheck.log")
    tc_ok = not re.search(r"error TS\d+", tc)  # tsc 失败时输出含 error TSxxxx；仅 npm notice 即通过
    return {
        "files": int(files.group(1)) if files else None,
        "tests": int(tests.group(1).replace(",", "")) if tests else None,
        "failed": int(failed_tests.group(1).replace(",", "")) if failed_tests else 0,
        "lint_n": lint_n, "lint_err": lint_err, "lint_warn": lint_warn,
        "typecheck_ok": tc_ok,
    }


def parse_e2e():
    """解析 E2E 冒烟输出（smoke-runner 直跑格式或 playwright list 格式）。"""
    txt = read("bin-web-e2e.log")
    if not txt.strip():
        return None
    if "SMOKE ALL PASSED" in txt:
        passed = txt.count("PASS ")
        return {"passed": passed, "failed": 0, "ran": True}
    if "FAIL" in txt:
        passed = len(re.findall(r"^PASS ", txt, re.M))
        failed = len(re.findall(r"^FAIL", txt, re.M))
        return {"passed": passed, "failed": max(failed, 1), "ran": True}
    p = re.search(r"(\d+)\s+passed", txt)
    f = re.search(r"(\d+)\s+failed", txt)
    if not (p or f):
        return None
    return {"passed": int(p.group(1)) if p else 0,
            "failed": int(f.group(1)) if f else 0,
            "ran": True}


def parse_apifox():
    path = os.path.join(ARTIFACTS, "bin-apifox.json")
    if not os.path.exists(path):
        return None
    with open(path, encoding="utf-8", errors="replace") as f:
        return json.load(f)


def bar(pct, color="#22c55e"):
    return (f'<div class="bar"><div class="bar-fill" style="width:{pct}%;background:{color}"></div></div>')


def table(headers, rows):
    head = "".join(f"<th>{h}</th>" for h in headers)
    body = ""
    for r in rows:
        body += "<tr>" + "".join(f"<td>{c}</td>" for c in r) + "</tr>"
    return f'<table><thead><tr>{head}</tr></thead><tbody>{body}</tbody></table>'


def main():
    unit_rows = parse_go_test(read("bin-test-unit.log"))
    race_rows = parse_go_test(read("bin-test-race.log"))
    it_rows = parse_go_test(read("bin-test-it.log"))
    test_list = parse_test_list(read("bin-test-list.log"))
    cover_log = read("bin-cover-func.log")

    vet_code, vet_out = run_cmd("go vet ./...", 240)
    lint_code, lint_out = run_cmd("golangci-lint run", 300)

    mut = parse_mutation()
    apifox = parse_apifox()
    web = parse_web()
    e2e = parse_e2e()

    total_cover = None
    m = re.search(r"total:\s+\(statements\)\s+([\d.]+)%", cover_log)
    if m:
        total_cover = float(m.group(1))

    unit_pass = sum(1 for r in unit_rows if r["status"] == "PASS")
    unit_fail = len(unit_rows) - unit_pass
    race_pass = sum(1 for r in race_rows if r["status"] == "PASS")
    race_fail = len(race_rows) - race_pass
    it_pass = sum(1 for r in it_rows if r["status"] == "PASS")
    it_fail = len(it_rows) - it_pass
    test_total = sum(len(v) for v in test_list.values())

    boundary_cases = sorted({t for tests in test_list.values() for t in tests if BOUNDARY_RE.search(t)})

    now = datetime.now().strftime("%Y-%m-%d %H:%M:%S")

    # ---- 各章节 ----
    sec_unit = table(
        ["包", "结果", "耗时(s)", "语句覆盖率"],
        [(html.escape(r["pkg"]),
          f'<span class="{"pass" if r["status"] == "PASS" else "fail"}">{r["status"]}</span>',
          r["time"],
          f'{r["cover"]}% ' + bar(r["cover"]) if r["cover"] is not None else "-")
         for r in unit_rows if r["pkg"] not in SKIP_PKGS])

    sec_race = table(
        ["包", "结果", "耗时(s)"],
        [(html.escape(r["pkg"]),
          f'<span class="{"pass" if r["status"] == "PASS" else "fail"}">{r["status"]}</span>',
          r["time"]) for r in race_rows if r["pkg"] not in SKIP_PKGS])

    sec_it = table(
        ["包（-tags=integration，测试库 woodpecker_test）", "结果", "耗时(s)"],
        [(html.escape(r["pkg"]),
          f'<span class="{"pass" if r["status"] == "PASS" else "fail"}">{r["status"]}</span>',
          r["time"]) for r in it_rows])

    cover_total_row = ""
    if total_cover is not None:
        cover_total_row = f'<div class="kpi">语句总覆盖率（含无测试包）<b>{total_cover}%</b>{bar(total_cover, "#3b82f6")}</div>'

    sec_mut = "<p class='muted'>未找到 bin-mutation.json，变异测试未执行或未产出。</p>"
    mut_summary = ""
    if mut:
        rows = []
        tk = tl = tt = 0
        for pkg in sorted(mut):
            a = mut[pkg]
            tk += a["KILLED"]; tl += a["LIVED"]; tt += a["total"]
            eff = f'{a["efficacy"]}%' if a["efficacy"] is not None else "-"
            rows.append((html.escape(pkg), a["total"], a["KILLED"], a["LIVED"],
                         a.get("NOT_COVERED", 0), a.get("TIMED_OUT", 0),
                         eff, a.get("mcover", "-")))
        judged = tk + tl
        eff_total = round(tk / judged * 100, 1) if judged else 0
        mc_total = round(judged / tt * 100, 1) if tt else 0
        mut_summary = (
            f'<div class="kpis"><div class="kpi">变异总数<b>{tt}</b></div>'
            f'<div class="kpi">杀死<b class="pass">{tk}</b></div>'
            f'<div class="kpi">存活<b class="fail">{tl}</b></div>'
            f'<div class="kpi">测试效能（杀死/(杀死+存活)）<b>{eff_total}%</b>{bar(eff_total)}</div>'
            f'<div class="kpi">变异覆盖<b>{mc_total}%</b>{bar(mc_total, "#3b82f6")}</div></div>')
        sec_mut = mut_summary + table(
            ["包", "变异总数", "杀死", "存活", "未覆盖", "超时", "效能占比", "变异覆盖"],
            rows)

    sec_static = table(
        ["检查项", "命令", "退出码", "结果"],
        [("go vet", "go vet ./...", vet_code, "通过" if vet_code == 0 else f"发现问题：<pre>{html.escape(vet_out)}</pre>"),
         ("golangci-lint", "golangci-lint run", lint_code,
          html.escape(lint_out.strip() or "(无输出)") + ("（通过）" if lint_code == 0 else "（失败）"))])

    sec_boundary = table(["边界值 / 等价类相关用例（按命名自动筛选）"],
                         [(html.escape(t),) for t in boundary_cases]) if boundary_cases else \
        "<p class='muted'>未匹配到边界/等价类命名用例。</p>"

    sec_apifox = "<p class='muted'>未提供 Apifox 接口测试结果（bin-apifox.json 不存在），本次报告仅覆盖代码级测试。</p>"
    if apifox:
        s = apifox.get("data") or {}
        sec_apifox = table(
            ["项", "值"],
            [("报告 ID", html.escape(str(s.get("reportId", "-")))),
             ("通过", str(s.get("passCount", "-"))),
             ("失败", str(s.get("failCount", "-"))),
             ("通过率", str(s.get("passRate", "-")))])

    sec_web = table(
        ["检查项", "命令", "结果"],
        [("单元测试（vitest）", "npm run test",
          (f'{web["tests"]} 用例 / {web["files"]} 文件全部通过' if web["tests"] is not None
           else f'{web["failed"]} 个用例失败')),
         ("ESLint", "npm run lint",
          f'{web["lint_n"]} 个问题（{web["lint_err"]} errors / {web["lint_warn"]} warnings）'),
         ("TypeScript 类型检查", "npm run typecheck",
          "通过" if web["typecheck_ok"] else f"失败：<pre>{html.escape(read('bin-web-typecheck.log'))}</pre>")])

    if e2e:
        sec_web += table(
            ["端到端测试（Playwright）", "命令", "结果"],
            [("五步冒烟：登录→建库→上传→检索→SSE 问答", "npm run test:e2e",
              f'<span class="{"pass" if e2e["failed"] == 0 else "fail"}">{e2e["passed"]} 通过 / {e2e["failed"]} 失败</span>')])

    # ---- 汇总判定 ----
    all_ok = (unit_fail == 0 and race_fail == 0 and it_fail == 0 and vet_code == 0
              and lint_code == 0 and web["failed"] == 0 and web["lint_err"] <= 0
              and web["typecheck_ok"] and (e2e is None or e2e["failed"] == 0)
              and (apifox is None or apifox.get("data", {}).get("failCount", 0) == 0))

    kpis = (
        f'<div class="kpis">'
        f'<div class="kpi">单元测试包<b class="{"pass" if unit_fail == 0 else "fail"}">{unit_pass} 通过 / {unit_fail} 失败</b></div>'
        f'<div class="kpi">测试用例总数<b>{test_total}</b></div>'
        f'<div class="kpi">竞态检测<b class="{"pass" if race_fail == 0 else "fail"}">{race_pass} 包通过</b></div>'
        f'<div class="kpi">集成测试<b class="{"pass" if it_fail == 0 else "fail"}">{it_pass} 包通过</b></div>'
        f'<div class="kpi">静态检查<b class="{"pass" if vet_code == 0 and lint_code == 0 else "fail"}">vet {vet_code} / lint {lint_code}</b></div>'
        f'</div>{cover_total_row}')

    verdict = f'<span class="{"pass" if all_ok else "fail"}">{ "全部通过" if all_ok else "存在失败项" }</span>'

    page = f"""<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8">
<title>Woodpecker 后端全量测试报告</title>
<style>
body{{font-family:"Segoe UI",system-ui,sans-serif;margin:0;background:#0f172a;color:#e2e8f0}}
.wrap{{max-width:1080px;margin:0 auto;padding:32px}}
h1{{font-size:22px;margin:0 0 4px}} h2{{font-size:17px;margin:28px 0 10px;border-left:4px solid #38bdf8;padding-left:10px}}
.muted{{color:#94a3b8;font-size:13px}}
.kpis{{display:flex;flex-wrap:wrap;gap:12px}}
.kpi{{background:#1e293b;border:1px solid #334155;border-radius:10px;padding:12px 16px;min-width:170px;font-size:13px;color:#94a3b8}}
.kpi b{{display:block;font-size:20px;color:#e2e8f0;margin-top:4px}}
.kpi b.pass{{color:#22c55e}} .kpi b.fail{{color:#ef4444}}
table{{border-collapse:collapse;width:100%;font-size:13px;background:#1e293b;border-radius:8px;overflow:hidden}}
th{{background:#0b1220;color:#93c5fd;text-align:left;padding:8px 10px}}
td{{padding:7px 10px;border-top:1px solid #334155;vertical-align:top}}
.pass{{color:#22c55e;font-weight:600}} .fail{{color:#ef4444;font-weight:600}}
.bar{{height:6px;background:#334155;border-radius:3px;margin-top:4px;width:140px}}
.bar-fill{{height:6px;border-radius:3px}}
pre{{background:#0b1220;padding:8px;border-radius:6px;font-size:12px;white-space:pre-wrap}}
.verdict{{font-size:18px}}
</style></head><body><div class="wrap">
<h1>Woodpecker 后端全量测试报告</h1>
<p class="muted">生成时间：{now} · 由 scripts/gen_test_report.py 自动生成，数据全部来源于工具输出 · 判定：{verdict}</p>
<h2>总览</h2>{kpis}
<h2>单元测试（go test ./... -coverprofile）</h2>{sec_unit}
<h2>竞态检测（go test -race）</h2>{sec_race}
<h2>集成测试（make integration，独立测试库）</h2>{sec_it}
<h2>覆盖率（go tool cover -func）</h2>
<p class="muted">语句总覆盖率统计包含 docs / database / migrations 等无测试包，分包覆盖率以单元测试表为准。</p>
{('<table><tr><th>总覆盖率</th></tr><tr><td>' + str(total_cover) + '%</td></tr></table>') if total_cover is not None else ''}
<p class="muted">函数级明细见 coverage.html（go tool cover -html 产物）。</p>
<h2>变异测试（gremlins unleash，仅测试被覆盖变异体）</h2>{sec_mut}
<h2>静态检查</h2>{sec_static}
<h2>边界值与等价类用例覆盖</h2>{sec_boundary}
<h2>接口测试（Apifox 自动化场景）</h2>{sec_apifox}
<h2>前端测试（web/）</h2>{sec_web}
</div></body></html>"""

    os.makedirs(os.path.dirname(OUT), exist_ok=True)
    with open(OUT, "w", encoding="utf-8") as f:
        f.write(page)
    print(f"报告已生成：{OUT}")
    print(f"判定：{'全部通过' if all_ok else '存在失败项'}；单元 {unit_pass}/{len(unit_rows)}，race {race_pass}/{len(race_rows)}，IT {it_pass}/{len(it_rows)}，用例 {test_total}")


if __name__ == "__main__":
    sys.exit(main())
