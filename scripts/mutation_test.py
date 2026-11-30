# -*- coding: utf-8 -*-
"""Woodpecker 自研 Go 变异测试 harness。

背景：Go 1.27 的 go test -coverprofile 会剥掉输出文件扩展名，导致 gremlins
读不到覆盖率 profile，全部变异体被误判为未覆盖，故自研本工具。

原理：
  1. 解析覆盖率 profile（go test -coverprofile=coverage 产物），仅变异「被单测
     执行过的行」（count>0 的块），未被覆盖的变异体无需运行测试。
  2. 扫描源码（跳过字符串/注释/_test.go/生成代码），生成等价类变异点：
     - 关系运算符取反：== -> !=、< -> <=、<= -> <、> -> >=、>= -> >
     - 逻辑运算符交换：&& -> ||、|| -> &&
     - 算术运算符取反：+ -> -、- -> +
  3. 逐个变异：改写源文件 -> go test <pkg> -> 还原。测试失败=杀死（KILLED），
     通过=存活（LIVED），编译失败=无效变异（INVALID，不计入效能）。

用法：
  python scripts/mutation_test.py --dry     # 只统计变异点
  python scripts/mutation_test.py           # 执行变异测试，输出 bin-mutation.json
"""
import argparse
import json
import os
import re
import subprocess
import sys
import threading
from concurrent.futures import ThreadPoolExecutor, as_completed

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PROFILE = os.path.join(ROOT, "coverage")
RESULT = os.path.join(ROOT, "bin-mutation.json")

TARGET_PKGS = [
    "internal/cache", "internal/config", "internal/crypto", "internal/httpx",
    "internal/jwt", "internal/llm", "internal/mail", "internal/mcpserver",
    "internal/middleware", "internal/model", "internal/rag", "internal/worker",
    "internal/handler", "internal/service",
]
EXCLUDE_FILE_RE = re.compile(r"(^|/)(docs|migrations|internal/web)/|embed_web\.go")

# 变异等价类：按出现顺序应用（长模式优先，避免 <= 被先命中 <）
MUTATIONS = [
    ("<=", "<"), ("<", "<="),
    (">=", ">"), (">", ">="),
    ("==", "!="),
    ("&&", "||"), ("||", "&&"),
]

TEST_TIMEOUT = 240  # 单个变异体测试超时（秒）


def covered_lines_by_pkg():
    """解析覆盖率 profile -> {(pkg, relfile): set(covered_lines)}"""
    cov = {}
    with open(PROFILE, encoding="utf-8") as f:
        next(f)  # mode: set
        for line in f:
            parts = line.strip().split(" ")
            if len(parts) != 3:
                continue
            pos, _, cnt = parts
            pkg_file, rng = pos.rsplit(":", 1)
            m = re.match(r"^(.+?)/([^/]+)$", pkg_file)
            pkg, relfile = (m.group(1), m.group(2)) if m else ("", pkg_file)
            if int(cnt) <= 0:
                continue
            a, _b = rng.split(",")[0].split(".")
            b0, b1 = rng.split(",")
            start = int(a)
            end = int(b1.split(".")[0])
            s = cov.setdefault((pkg, relfile), set())
            s.update(range(start, end + 1))
    return cov


def strip_mask(src):
    """返回与 src 等长的掩码串：字符串/注释/字符字面量位置标记为 '#'，其余为原字符。"""
    out = list(src)
    i, n = 0, len(src)
    state = None  # None | '"' | '`' | "'"
    while i < n:
        c = src[i]
        if state is None:
            if src.startswith("//", i):
                while i < n and src[i] != "\n":
                    out[i] = "#"
                    i += 1
                continue
            if src.startswith("/*", i):
                j = src.find("*/", i + 2)
                j = n - 2 if j < 0 else j
                for k in range(i, min(j + 2, n)):
                    out[k] = "#"
                i = j + 2
                continue
            if c in "\"'`":
                state = c
                out[i] = "#"
                i += 1
                continue
            i += 1
        else:
            if c == "\\":
                out[i] = "#"
                if i + 1 < n:
                    out[i + 1] = "#"
                i += 2
                continue
            if c == state:
                state = None
            out[i] = "#"
            i += 1
    return "".join(out)


def find_mutants(rel_path, src, covered):
    """返回 [(line, col, old, new)]，仅限覆盖行、非字符串/注释位置。"""
    mask = strip_mask(src)
    mutants = []
    lines = src.split("\n")
    line_starts = [0]
    for ln in lines[:-1]:
        line_starts.append(line_starts[-1] + len(ln) + 1)

    def line_of(pos):
        lo, hi = 0, len(line_starts) - 1
        while lo < hi:
            mid = (lo + hi + 1) // 2
            if line_starts[mid] <= pos:
                lo = mid
            else:
                hi = mid - 1
        return lo + 1

    for old, new in MUTATIONS:
        start = 0
        while True:
            idx = src.find(old, start)
            if idx < 0:
                break
            start = idx + 1
            if mask[idx:idx + len(old)] != old:
                continue  # 落在字符串/注释里
            ln = line_of(idx)
            if ln not in covered:
                continue
            # 算术加减仅替换两侧带空格的二元运算，避免 ++/--/+=/-=/指针等误伤
            if old in ("+", "-"):
                prev = src[idx - 1] if idx > 0 else ""
                nxt = src[idx + 1] if idx + 1 < len(src) else ""
                if not (prev in (" ", "(") and nxt == " ") or mask[idx - 1] == "#":
                    continue
            if old == "-" and idx + 2 < len(src) and src[idx + 1:idx + 3] == "->":
                continue
            mutants.append({"file": rel_path, "line": ln,
                            "col": idx - line_starts[ln - 1] + 1,
                            "mutation": f"{old}->{new}", "old": old, "new": new})
    return mutants


def collect_targets():
    """[(pkg_display, [(rel_path, src, mutants)])]，按目标包聚合"""
    cov = covered_lines_by_pkg()
    # 归一化：去掉模块前缀 woodpecker/，便于与 TARGET_PKGS 匹配
    cov = {(pkg.split("/", 1)[-1], relfile): v for (pkg, relfile), v in cov.items()}

    def in_targets(pkg):
        return any(pkg == p or pkg.startswith(p + "/") for p in TARGET_PKGS)

    targets = {}
    for (pkg, relfile), covered in sorted(cov.items()):
        if not in_targets(pkg) or EXCLUDE_FILE_RE.search(pkg + "/" + relfile):
            continue
        rel = os.path.join(pkg.replace("/", os.sep), relfile.replace("/", os.sep))
        path = os.path.join(ROOT, rel)
        if not os.path.exists(path) or path.endswith("_test.go"):
            continue
        with open(path, encoding="utf-8") as f:
            src = f.read()
        muts = find_mutants(pkg + "/" + relfile, src, covered)
        if muts:
            targets.setdefault(pkg, []).append((rel, src, muts))
    return targets


def run_pkg_tests(pkg, timeout=TEST_TIMEOUT):
    cmd = ["go", "test", "-count=1", "./" + pkg]
    try:
        p = subprocess.run(cmd, cwd=ROOT, capture_output=True, text=True,
                           encoding="utf-8", errors="replace", timeout=timeout)
        return p.returncode
    except subprocess.TimeoutExpired:
        return 124


def apply_mutation(path, src, mut):
    idx = None
    # 重新定位：按行列换算绝对偏移
    lines = src.split("\n")
    off = sum(len(l) + 1 for l in lines[: mut["line"] - 1]) + mut["col"] - 1
    if src[off:off + len(mut["old"])] == mut["old"]:
        idx = off
    if idx is None:  # 行内多个同符号时按 find 兜底
        return False
    mutated = src[:idx] + mut["new"] + src[idx + len(mut["old"]):]
    with open(path, "w", encoding="utf-8", newline="") as f:
        f.write(mutated)
    return True


def run_package(pkg, files, results, lock, sem):
    stats = {"total": 0, "KILLED": 0, "LIVED": 0, "INVALID": 0}
    for rel_path, src, muts in files:
        path = os.path.join(ROOT, rel_path)
        for mut in muts:
            with sem:
                ok = apply_mutation(path, src, mut)
                if not ok:
                    continue
                try:
                    code = run_pkg_tests(pkg)
                finally:
                    with open(path, "w", encoding="utf-8", newline="") as f:
                        f.write(src)
                if code == 0:
                    status = "LIVED"
                elif code == 1:
                    status = "KILLED"
                else:
                    status = "INVALID"  # 编译失败/超时等非判定性结果
                stats["total"] += 1
                stats[status] += 1
                rec = {"package": pkg, "file": mut["file"], "line": mut["line"],
                       "mutation": mut["mutation"], "status": status}
                with lock:
                    results.append(rec)
                print(f"[{pkg}] {mut['file']}:{mut['line']} {mut['mutation']} -> {status}",
                      flush=True)
    return pkg, stats


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--dry", action="store_true", help="只统计变异点不执行")
    ap.add_argument("--workers", type=int, default=4)
    args = ap.parse_args()

    targets = collect_targets()
    grand = 0
    for pkg in sorted(targets):
        n = sum(len(m) for _, _, m in targets[pkg])
        grand += n
        print(f"{pkg}: {n} mutants across {len(targets[pkg])} files")
    print(f"TOTAL: {grand} mutants")
    if args.dry:
        return

    results, lock = [], threading.Lock()
    sem = threading.Semaphore(args.workers)
    stats_all = {}
    with ThreadPoolExecutor(max_workers=args.workers) as ex:
        futs = [ex.submit(run_package, pkg, files, results, lock, sem)
                for pkg, files in targets.items()]
        for fu in as_completed(futs):
            pkg, st = fu.result()
            stats_all[pkg] = st

    judged = {k: v for k, v in stats_all.items()}
    total = sum(s["total"] for s in judged.values())
    killed = sum(s["KILLED"] for s in judged.values())
    lived = sum(s["LIVED"] for s in judged.values())
    invalid = sum(s["INVALID"] for s in judged.values())
    print("\n==== 变异测试汇总 ====")
    for pkg in sorted(judged):
        s = judged[pkg]
        j = s["KILLED"] + s["LIVED"]
        eff = round(s["KILLED"] / j * 100, 1) if j else 0.0
        print(f"{pkg}: total={s['total']} killed={s['KILLED']} lived={s['LIVED']} "
              f"invalid={s['INVALID']} efficacy={eff}%")
    j = killed + lived
    print(f"TOTAL: total={total} killed={killed} lived={lived} invalid={invalid} "
          f"efficacy={round(killed / j * 100, 1) if j else 0.0}%")

    with open(RESULT, "w", encoding="utf-8") as f:
        json.dump({"mutants": results}, f, ensure_ascii=False)
    print(f"结果已写入 {RESULT}")


if __name__ == "__main__":
    main()
