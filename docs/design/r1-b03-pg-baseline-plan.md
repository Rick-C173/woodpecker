# B-03 PG 检索基线测量执行计划与当前 `postgres` CI 基线确认（D1–D2 后端 A）

- 所属计划：`round-1-iteration-plan.md` §10.1 后端开发工程师 A 第 2 项、§4.3 `B-03`。
- 测量基线 `origin/dev`：`748218cbf93268b49878db714be52533218a5ef7`（2026-12-25 从 `https://github.com/Rick-C173/woodpecker` fetch）。
- 本文定位：D1–D2 交付**执行计划 + 当前 CI 基线状态确认**。本次**不修改** `eval_real_corpus_it_test.go` 断言/注释、`CHANGELOG.md` 或检索 SQL（这些属于 D4 B-03 收口范围，前置依赖 G-04 的 `postgres-rewrite` job）。文中额外附了本机隔离 PG17 上的方案预演结果（`-count=3`），供审查者核对命令与解析脚本可用，**不冒充** GitHub `postgres` CI 或 E-01 共享环境的正式冻结值。

---

## 1. 当前 `postgres` CI 基线状态（实测核验）

> **后续动态更新（2026-12-26 12:50 CST 复核）**：上一节的时点快照（截至 00:26 CST，`postgres` 最近绿 run #42）之后，仓库发生基线收敛：`main` 合入 PR #15 到 `ce4dc4f`，`origin/dev` 合入 PR #15、本分支 D1–D2 提交（`7beb66e` 含 `0e53f74`）及多个团队分支后到 `e4ff1d8`。最新公开 CI 显示**当前 `postgres` 已转红**：
> - run **#43**（`push main` `ce4dc4f`，2026-12-26 04:19:05Z）：整流 failure，`postgres` job `160447509090` 的 `go test -tags=integration -p 1 -count=1 ./...` 步骤 failure（其余 5 个 job 步骤均 success）：https://github.com/Rick-C173/woodpecker/actions/runs/51895785946
> - run **#45**（`origin/dev` tip `e4ff1d8`，PR #17 `release: dev→main`，2026-12-26 04:42:06Z）：整流 failure，**仅 `postgres`** job `160455248772` 的 `go test` 步骤 failure（其余 5 个 job 步骤均 success）：https://github.com/Rick-C173/woodpecker/actions/runs/51898211854
> - run #44（`docs/r1-d1-d2-archive` PR #16 中间提交 `ca7a3d0`）`lint`/`backend`/`postgres`/`race` 失败（后续归档分支又继续推进，非最新 `dev` tip）：https://github.com/Rick-C173/woodpecker/actions/runs/51897882173
>
> 公开页面 annotation 只给出 `Process completed with exit code 1`（未登录无法下载原始 job 日志），故具体失败测试名须由有权限账号读取上述 run 日志确认，不臆测。B-03 正式测量若选在最新 `origin/dev` 上执行，应先确认上述 `postgres` `-count=1` 红灯已恢复或由测量 PR 一并携带对应修复。


### 1.1 触发规则与分支现状决定了 `dev` tip 没有 CI 运行

核对 `origin/dev:.github/workflows/ci.yml` 与 GitHub 公开 Actions 页面 / job 步骤页（首次查询 `2026-12-25 23:38–23:58 CST`，并于 `2026-12-26 00:26 CST` 复核 `origin/dev`/`origin/main` 头 SHA 与 `ci.yml` 最新 run 列表均无变化）：

- `ci.yml` 触发条件为 `push.branches: [main]`、`pull_request`（无分支过滤）、`workflow_call`；**没有 `workflow_dispatch`**，**push 到 `dev` 不会触发 `ci`**。
- `postgres-rewrite` job **尚不存在**（属于 G-04，计划 D3 12:00 交付）；`postgres` job 当前命令为 `go test -tags=integration -p 1 -count=1 ./...`，**无 `-json`、无 skip 守门**，service 镜像为 `pgvector/pgvector:pg17`（tag 可变，当前 workflow 未记录 digest）。
- PR #15（`fix(backend-review-2026-12-25)` → base **`main`**，head `73d89f2`）在 GitHub 上仍为 **Open**；其分支被本地 merge 到 `dev` 形成 `dace44ec9868fee8b148a982f6a2ee2351caad7f`（`Merge branch 'fix/backend-review-2026-12-25' into dev`），随后产生 `748218c`（`feat: update workspace`）。因此近期 CI 运行来自目标为 `main` 的 PR #15，**不是** `dev` 的 push CI 或以 `dev` 为 base 的 PR CI。

### 1.2 近期 `ci` 工作流与 `postgres` job 明细（含 URL 与运行时间）

| 运行编号 / run ID | 触发与分支 / head SHA | 工作流结论 | `postgres` job 结论 | `go test` 步骤时间（UTC）与耗时 | 说明 / URL |
|---|---|---|---|---|---|
| #38 `50771896910` | push `main` `29e50da` | success | **success**（job `156676392619`） | 2026-12-21 09:39:10–09:41:49（2m39s） | [run](https://github.com/Rick-C173/woodpecker/actions/runs/50771896910) / [postgres job](https://github.com/Rick-C173/woodpecker/actions/runs/50771896910/job/156676392619) |
| #39 `51788580865` | PR #15 opened `2861f20` | failure | **success**（job `160104388477`） | 2026-12-25 12:57:52–13:00:40（2m48s） | `postgres` 通过；整流因 `workflow-lint`（actionlint）与 `race` 失败而红：[run](https://github.com/Rick-C173/woodpecker/actions/runs/51788580865) / [postgres job](https://github.com/Rick-C173/woodpecker/actions/runs/51788580865/job/160104388477) |
| #40 `51796316606` | PR #15 sync `9f2a83a` | success | **success**（job `160129056357`） | 2026-12-25 14:01:19–14:04:27（3m08s） | 6 个 job 全绿：[run](https://github.com/Rick-C173/woodpecker/actions/runs/51796316606) / [postgres job](https://github.com/Rick-C173/woodpecker/actions/runs/51796316606/job/160129056357) |
| #41 `51797104784` | PR #15 sync `3c9bfdc` | failure | **failure**（job `160131543887`） | 2026-12-25 14:07:38–14:10:54（3m16s） | `go test` 步骤 failure（其余 5 个 job 绿）：[run](https://github.com/Rick-C173/woodpecker/actions/runs/51797104784) / [postgres job](https://github.com/Rick-C173/woodpecker/actions/runs/51797104784/job/160131543887) |
| #42 `51797802969` | PR #15 sync `73d89f2` | success | **success**（job `160133767845`） | 2026-12-25 14:13:13–14:16:21（3m08s） | **最近一次 `postgres` CI 绿灯**；6 个 job 全绿：[run](https://github.com/Rick-C173/woodpecker/actions/runs/51797802969) / [postgres job](https://github.com/Rick-C173/woodpecker/actions/runs/51797802969/job/160133767845) |

补充说明：

- `#41` 失败原始测试日志接口未登录访问返回 404，故未直接读到失败堆栈；紧随其后的提交 `73d89f2` 提交说明为 `test(testdb): PG 清表前取消并等待残留的后台 HNSW CIC 避免 40P01 死锁`，代码改动为 `internal/testdb/truncate.go` 清表前取消并等待后台 CIC，`#42` 随即转绿。这与 `E-02` 要治理的 PG 连接/CIC 生命周期问题同源。
- 当前 `origin/dev` tip 与其最接近的绿灯代码关系（本地 `git diff` 实测）：
  - `git diff 73d89f2..dace44e`：**空 diff**（合入 `dev` 的 merge commit 与 `73d89f2` 树完全一致，`73d89f2` 是 `origin/dev` 祖先）。
  - `git diff --stat dace44e..748218c`：仅新增根目录二进制 `woodpecker-dev.bundle`（4,877,708 bytes，0 行文本差异），**不含任何 Go / SQL / web 源文件改动**。
- 结论（可直接回填 PMO 基线记录）：
  1. **代码等价口径**：`origin/dev` 的全部 Go / SQL / 检索评测代码与 `postgres` CI 绿灯 commit `73d89f2`（run [#42](https://github.com/Rick-C173/woodpecker/actions/runs/51797802969)，job `160133767845`）完全一致，故**当前 PG CI 代码基线等价于绿**。
  2. **精确 commit 口径**：`origin/dev` tip `748218c`（及 merge commit `dace44e`）**本身没有任何 GitHub Actions `ci` / `postgres` 运行记录**，不是“在 `748218c` 上跑绿过一次”。本机同代码在自建 PG17 上已另跑通全量集成套件（见 E-02 文档与本节预演），但正式 CI 运行 URL 仍须待目标为 `dev` 的 PR（例如 E-02 Draft PR 目标 `dev`，`pull_request` 无分支过滤会自动触发 `postgres`）或 G-04 触发拓扑落地后产生。
  3. **防假绿口径**：当前 `postgres` 绿灯只看进程退出码，无 skip 守门；本机同条件 PG17 复现已证实退出码为 0 时仍会跳过非白名单测试（详见 `docs/design/r1-e02-testdb-guardrails.md` §5）。B-03 测量因此一律用 `-json` 保留原始流并断言目标测试 `pass`、绝不 skip。

---

## 2. 测量对象、指标与依赖边界

- 评测入口：`TestRealCorpusRetrievalEvalIT`（`internal/repo/eval_real_corpus_it_test.go`）。
- 离线可复现性：向量使用测试内确定性正交基向量（不出网），`EVAL_REWRITE=1` 使用入库离线夹具 `internal/repo/testdata/eval_rewrites.json`（实测 34 个 key 与 34 个 keyword case 一一对应，无缺 key/多 key），**不调用 LLM、不依赖外部 API**。因此 B-03 不依赖 `E-03` 非均匀 mock，也不依赖 `Q-02` 真实模型输入/合规审批，可立即在 CI PG17 或共享 PG17 上测。
- 每次运行必须记录：
  - `commit_sha`（`git rev-parse HEAD`）、是否 dirty（`git status --porcelain` 须为空，或明确记录临时测量 diff 文件 SHA-256）；
  - PG 镜像 `tag` 与 **`RepoDigest`**（例如 `pgvector/pgvector:pg17@sha256:...`）、`SELECT version()`、`pg_extension` 中 `vector` / `pg_trgm` 版本、`max_connections`、`pg_trgm.similarity_threshold` 与 `pg_trgm.word_similarity_threshold`（需先 `LOAD 'pg_trgm'`）；
  - 脱敏 DSN（仅 scheme、`host:port`、dbname、`sslmode`，绝不打印 user/password）；
  - 原始整数：`kwHitAt5 / 34`（默认、改写分开）、每题 rank 明细；
  - 锚定类（5 题）：`recall@1`、`recall@5`、`MRR`；
  - 文档数与 `totalChunks`（当前快照为 15 篇 / **380** 块）；
  - 语料快照逐文件 SHA-256 清单及汇总哈希、`eval_rewrites.json` SHA-256（§5 给出 `748218c` 基准值，正式跑测前必须比对一致，不一致先停查快照版本）。

---

## 3. 执行通道与具体步骤（按优先级）

> 通用硬约束：
> 1. 库名必须含 `_test`（E-02 合入后 `testdb` 强制，未合入前也按本计划纪律人工保证）；显式 `unset TESTDB_ALLOW_NON_TEST_DB`。
> 2. 评测内部每轮调用 `itTruncate(t)` 清空业务表，**必须独占该 PG database**。E-01 共享 PG 上若同时跑着服务/API/Worker 或其它测试，**绝不可共用同一个 database 跑本评测**——在同一 PG17 实例新建专用库（如 `woodpecker_b03_test`），避免互相清表污染导致“假波动”。
> 3. 所有带管道的命令必须 `set -euo pipefail`（避免 `tee` 吞掉 `go test` 非零退出码）。不要用自动重跑掩盖失败；任何一轮 fail/skip 或非确定性都保留原始失败日志进入排查。

### 3.1 通道 A（首选正式口径）：GitHub Actions `postgres` / `postgres-rewrite` / `workflow_dispatch`

**前置状态核对（G-04，D3 12:00）**：
- 当前 `ci.yml` 尚无 `workflow_dispatch` 与 `postgres-rewrite`。
- **平台规则提醒（G-04 落地易踩坑）**：GitHub Actions 的 `workflow_dispatch` 只有在 workflow 文件已存在于**默认分支 `main`** 时，才能通过 UI 或 API/`gh workflow run` 正常触发；`--ref` 用于指定运行的分支/commit，但不能绕过“workflow 须在默认分支注册”的限制。因此在 G-04 的 `ci.yml` 合入 `main` 之前，不要把“对任意分支直接 `gh workflow run ci.yml`”当作立即可用通道——此时请用下面的**通道 B（目标 `dev` 的 Draft PR）**，它在当前 `ci.yml` 下立刻可用。

G-04 就绪且 `workflow_dispatch` 已在默认分支生效后：
- 固定门禁 job `postgres-rewrite` 命令（与计划 G-04 一致）：`EVAL_REWRITE=1 go test -tags=integration -p 1 -count=1 -run '^TestRealCorpusRetrievalEvalIT$' ./internal/repo`，作为后续下限回归门禁。
- 正式 `-count=3` 测量不要直接改坏常驻门禁 job 语义。两种方式：
  1. **独立手动参数通道**：在 `ci.yml` 增加仅供 `workflow_dispatch` 使用的独立测量 job（非矩阵、不占用必需检查名），用 `inputs.eval_rewrite`（`"0"`/`"1"`）与固定 `-count=3 -json` 运行单测并上传 artifact。有权限执行者命令示例：
     ```bash
     # 先确认 workflow 已在默认分支 main 注册 workflow_dispatch：
     gh workflow list
     # 默认（未改写）与改写各触发一次，--ref 指向冻结的测量 commit 所在分支
     gh workflow run ci.yml --ref <measure-branch> -f job=pg-baseline -f eval_rewrite=0
     gh workflow run ci.yml --ref <measure-branch> -f job=pg-baseline -f eval_rewrite=1
     # 记录真实 run URL，轮询至 completed，下载 artifact（jsonl + summary.json + env.json）
     gh run watch <run-id> --exit-status
     gh run download <run-id> -D b03-artifacts
     ```
  2. **临时测量 commit + `postgres` / `postgres-rewrite` job 通道**：在一次性 Draft PR（base `dev`）里临时把目标 job 的 `-count=1` 改为 `-count=3`、加 `-json | tee`，跑完保存 run URL 与日志后 **revert 临时 commit**（保留红/绿 run 链接对，不把临时参数合入 `dev`）。注意 `postgres` job 跑的是全量 `./...`，若要只测 `TestRealCorpusRetrievalEvalIT` 应使用独立测量 step/job 或通道 B/C，避免改 `postgres` 主 job 的测试范围。

### 3.2 通道 B（当前即可用、不依赖 `workflow_dispatch` 在 `main` 注册）：目标 `dev` 的 Draft PR + 临时测量 commit

当前 `ci.yml` 的 `pull_request:` 无分支过滤且 `postgres` job 自带 `pgvector/pgvector:pg17` service，**PR 目标选 `dev` 立即会跑 `postgres`**。步骤（使用有推送权限的账号执行）：

1. 从冻结 commit 拉临时分支 `measure/b03-pg-<sha8>`，在临时 commit 中新增 `.github/workflows/b03-measure.yml`（或修改现有 workflow 临时加独立 job `b03-measure`，不改原有 job 定义与 job 名）：
   - `on: pull_request`（无需 `workflow_dispatch`），job 使用与 `postgres` 完全一致的 `pgvector/pgvector:pg17` service（`POSTGRES_DB: woodpecker_test`）与 `TEST_DSN: postgres://woodpecker:woodpecker@127.0.0.1:5432/woodpecker_test?sslmode=disable`。
   - 显式加 `timeout-minutes: 20`、`shell: bash` 且脚本首行 `set -euo pipefail`；先运行 §3.3 中的环境记录片段，再按顺序执行 `EVAL_REWRITE` 未设置与 `EVAL_REWRITE=1` 两组 `-count=3`，最后运行 §3.5 解析脚本。
   - 上传步骤配置 `if: always()`（建议固定 `actions/upload-artifact@v4`）归档：`b03-default-count3.jsonl`、`b03-rewrite-count3.jsonl`、`b03-summary.json`、`b03-env.json`（14 天保留）。`postgres` 既有 job 可保留不动作对照。
2. 向 `dev` 开 **Draft PR**（标题标注 `[measure-only][B-03] 不合入`），触发后把 Draft PR URL、`ci` run URL、`postgres` job URL 与本次临时测量 job URL 一起记录。
3. 下载 artifact 核对指标与三次一致性；若改动了检索 SQL（如加 tie-break），**同一测量 job 在新 commit 上重跑**，对比修改前后 artifact。
4. 测量记录归档后关闭 Draft PR，不合入 `dev`；B-03 D4 真正合入的代码 PR 保持干净，只含正式下限常量、断言、注释与 CHANGELOG 说明。

### 3.3 通道 C（共享/隔离 PG17 环境）：E-01 交接卡就绪后或本地隔离 PG17 对拍

适用：CI 排队受限、需与共享环境对拍，或 CI 前先做预演。共享环境须满足 Ops/QA 已确认专用 PG database 独占。

```bash
#!/usr/bin/env bash
set -euo pipefail

: "${TEST_DSN:?必须设置指向专用 _test 数据库的 URL 形式 TEST_DSN}"
unset TESTDB_ALLOW_NON_TEST_DB EVAL_REWRITE
export TEST_DSN

# 记录脱敏 DSN：只保留 scheme / host:port / db / 查询参数（不输出用户名与密码）
MASKED_DSN="$(python3 - <<'PY'
import os, urllib.parse
u = urllib.parse.urlsplit(os.environ["TEST_DSN"])
hostport = u.hostname or ""
if u.port:
    hostport += f":{u.port}"
print(urllib.parse.urlunsplit((u.scheme, hostport, u.path, u.query, "")))
PY
)"

{
  echo "commit_sha=$(git rev-parse HEAD)"
  echo "dirty_lines=$(git status --porcelain | wc -l)"
  echo "date_utc=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "go_version=$(go version)"
  echo "dsn_masked=${MASKED_DSN}"
  echo "hostname=$(uname -n)"
  if command -v docker >/dev/null 2>&1; then
    cid="$(docker ps --filter ancestor=pgvector/pgvector:pg17 --format '{{.ID}}' | head -n1 || true)"
    if [ -n "${cid}" ]; then
      iid="$(docker inspect --format '{{.Image}}' "${cid}")"
      echo "pg_container_image=${iid}"
      docker image inspect "${iid}" --format 'pg_image_repoids={{json .RepoDigests}}' || true
    fi
  fi
  psql "${TEST_DSN}" -X -At \
    -c "SELECT 'pg_version=' || version();" \
    -c "SELECT 'ext=' || extname || ':' || extversion FROM pg_extension WHERE extname IN ('vector','pg_trgm') ORDER BY extname;" \
    -c "SHOW max_connections;" \
    -c "LOAD 'pg_trgm'; SHOW pg_trgm.similarity_threshold; SHOW pg_trgm.word_similarity_threshold;"
} | tee b03-env.txt

# 语料与改写夹具哈希清单（LC_ALL=C 固定排序）
LC_ALL=C ls internal/repo/testdata/real_corpus/*.md | LC_ALL=C sort | xargs sha256sum | tee b03-corpus-manifest.txt
sha256sum b03-corpus-manifest.txt internal/repo/testdata/eval_rewrites.json | tee b03-snapshot-hashes.txt

# 两组各 -count=3；pipefail 保证 go test 失败即脚本失败
go test -tags=integration -p 1 -count=3 -run '^TestRealCorpusRetrievalEvalIT$' -json ./internal/repo \
  | tee b03-default-count3.jsonl
EVAL_REWRITE=1 go test -tags=integration -p 1 -count=3 -run '^TestRealCorpusRetrievalEvalIT$' -json ./internal/repo \
  | tee b03-rewrite-count3.jsonl

python3 scripts/b03_parse_eval.py \
  --default-jsonl b03-default-count3.jsonl \
  --rewrite-jsonl b03-rewrite-count3.jsonl \
  --out b03-summary.json
```

- 脚本落库前，`b03_parse_eval.py` 直接使用 §3.4 的参考实现（已在本机真实 `-json` 输出上验证退出码与解析结果）。
- 若所在环境未装 `psql` 客户端，可在 Go/Python 内用已有 `pgx` 或 `database/sql` 查询同样元数据；CI `ubuntu-latest` 自带 `psql`。

### 3.4 统一指标解析与确定性校验脚本（已实测）

将下面内容保存为 `scripts/b03_parse_eval.py`（零第三方依赖，Python 3 标准库）。逻辑：按每次 `Action=="run"` 到终态切分顶层运行，从每行 `(rank=N)` 统计 `kwHitAt5`，从锚定类 Top1 行计算 `recall@1/recall@5/MRR`（若非 Top1 保守记为非命中并要求人工核对明细），对逐题 rank 字典做 SHA-256 比对，要求两组各恰 3 次 `pass`、题量 34/5、chunk=380、三次命中整数与 rank 哈希完全一致、锚定 `recall@5>=0.90` 且 `MRR>=0.75`，任一不满足退出码为 1。

```python
#!/usr/bin/env python3
"""解析 go test -json 中 TestRealCorpusRetrievalEvalIT 的 -count=N 评测流，校验确定性与门禁指标。"""

import argparse
import hashlib
import json
import re
import sys

CASE_RE = re.compile(r":\d+:\s+(\S+)\s+(keyword|exact|noisy)\s+(\S+)\s+(\S+?)(?:\s+\(rank=(-?\d+)\))?\s*$")
CORPUS_RE = re.compile(r"语料：(\d+) 篇真实 md 文档，(\d+) 个真实切块")
RW_RE = re.compile(r"改写对照已启用：(\d+) 条 fixture")


def parse_stream(path: str, expect_rewrite: bool) -> dict:
    runs = []
    cur = None
    top_actions = []
    for lineno, raw in enumerate(open(path, encoding="utf-8"), 1):
        if not raw.strip():
            continue
        ev = json.loads(raw)
        if ev.get("Test") != "TestRealCorpusRetrievalEvalIT":
            continue
        action = ev.get("Action")
        out = ev.get("Output", "")
        if action == "run":
            cur = {
                "kw_hits": 0, "kw_n": 0, "a_n": 0, "a_h1": 0, "a_h5": 0, "a_rr": 0.0,
                "ranks": {}, "doc_count": None, "chunk_count": None, "rw_count": None,
            }
            runs.append(cur)
        elif cur is not None and action == "output":
            m = CASE_RE.search(out)
            if m:
                name, kind, exp, top = m.group(1), m.group(2), m.group(3), m.group(4)
                if kind == "keyword":
                    rank = int(m.group(5))
                    cur["kw_n"] += 1
                    cur["ranks"][name] = rank
                    if 1 <= rank <= 5:
                        cur["kw_hits"] += 1
                else:
                    cur["a_n"] += 1
                    top_path = top.rsplit(":", 1)[0]
                    # exact/noisy 行若期望非 Top1，日志无 rank 字段，需按非 Top1 保守处理并标记
                    if top_path == exp:
                        cur["a_h1"] += 1
                        cur["a_h5"] += 1
                        cur["a_rr"] += 1.0
                    else:
                        cur.setdefault("non_top1_anchor", []).append(name)
            cm = CORPUS_RE.search(out)
            if cm:
                cur["doc_count"], cur["chunk_count"] = int(cm.group(1)), int(cm.group(2))
            rm = RW_RE.search(out)
            if rm:
                cur["rw_count"] = int(rm.group(1))
        elif action in ("pass", "fail", "skip"):
            # TestRealCorpusRetrievalEvalIT 无子测试，这里只可能是顶层终态
            top_actions.append(action)
            if cur is not None:
                cur["result"] = action

    summary_runs = []
    for r in runs:
        n = r["a_n"]
        r["anchored_recall_at1"] = round(r["a_h1"] / n, 6) if n else 0.0
        r["anchored_recall_at5"] = round(r["a_h5"] / n, 6) if n else 0.0
        r["anchored_mrr"] = round(r["a_rr"] / n, 6) if n else 0.0
        r["kw_recall_at5"] = round(r["kw_hits"] / r["kw_n"], 6) if r["kw_n"] else 0.0
        r["ranks_sha256"] = hashlib.sha256(
            "\n".join(f"{k}={r['ranks'][k]}" for k in sorted(r["ranks"])).encode()
        ).hexdigest()
        del r["ranks"]
        summary_runs.append(r)

    errors = []
    if len(summary_runs) != 3 or len(top_actions) != 3:
        errors.append(f"期望 3 次顶层运行，实际 run={len(summary_runs)} terminal={len(top_actions)}")
    if any(a != "pass" for a in top_actions):
        errors.append(f"存在非 pass 顶层终态: {top_actions}")
    for i, r in enumerate(summary_runs, 1):
        if r["kw_n"] != 34 or r["a_n"] != 5:
            errors.append(f"run{i} 题量异常: kw={r['kw_n']} anchored={r['a_n']}")
        if r["chunk_count"] != 380:
            errors.append(f"run{i} chunk 数={r['chunk_count']}（当前快照预期 380，若语料更新须先审快照）")
        if expect_rewrite and r["rw_count"] != 34:
            errors.append(f"run{i} 改写夹具条数={r['rw_count']}（预期 34，防静默按未改写跑）")
        if not expect_rewrite and r["rw_count"] is not None:
            errors.append(f"run{i} 非改写模式却加载了 EVAL_REWRITE 夹具")
        if r["anchored_recall_at5"] < 0.90 or r["anchored_mrr"] < 0.75:
            errors.append(f"run{i} 锚定指标跌破门禁: recall@5={r['anchored_recall_at5']} MRR={r['anchored_mrr']}")

    stable = False
    if len(summary_runs) == 3:
        stable = (
            len({r["kw_hits"] for r in summary_runs}) == 1
            and len({r["ranks_sha256"] for r in summary_runs}) == 1
        )
        if not stable:
            errors.append("3 次运行关键词命中整数或逐题 rank 不完全一致：先做 tie-break 稳定性定位，禁止冻结下限")

    return {
        "ok": not errors and stable,
        "mode": "rewrite" if expect_rewrite else "default",
        "top_actions": top_actions,
        "stable_across_3_runs": stable,
        "runs": summary_runs,
        "errors": errors,
    }


def main() -> int:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--default-jsonl", required=True)
    p.add_argument("--rewrite-jsonl", required=True)
    p.add_argument("--out", required=True)
    args = p.parse_args()
    default_res = parse_stream(args.default_jsonl, False)
    rewrite_res = parse_stream(args.rewrite_jsonl, True)
    merged = {
        "ok": default_res["ok"] and rewrite_res["ok"],
        "default": default_res,
        "rewrite": rewrite_res,
        "proposed_floors_if_stable": {
            "keywordHitAt5Floor": default_res["runs"][0]["kw_hits"] if default_res["runs"] else None,
            "rewriteKeywordHitAt5Floor": rewrite_res["runs"][0]["kw_hits"] if rewrite_res["runs"] else None,
        },
    }
    with open(args.out, "w", encoding="utf-8") as fh:
        json.dump(merged, fh, ensure_ascii=False, indent=2)
    print(json.dumps(merged, ensure_ascii=False, indent=2))
    return 0 if merged["ok"] else 1


if __name__ == "__main__":
    sys.exit(main())
```

---

## 4. 稳定性波动与 tie-break 处置预案

1. 若 §3.4 报 `stable_across_3_runs=false` 或两次独立 CI 运行整数不一致：
   - 先保留各次原始 `b03-*-count3.jsonl`，用 Python 对比每次 `run` 段内 34 个关键词题的 `name -> rank` 差集，列出具体波动的题号与各轮 rank，再导出对应查询 Top-50 候选 `chunk_id`、两路 rank 与 RRF `score`（可用同一测试临时加诊断 `t.Logf` 的临时测量 commit，不合入）。
   - 排查确定性排序缺口（代码核对，行号基于 `748218c`）：
     - `internal/repo/search.go:98` 外层 `ORDER BY score DESC` **未写稳定 tie-break**（多路候选 RRF 同分时顺序由 PostgreSQL 计划/扫描顺序决定）；计划已点出此处。
     - 额外发现：`search.go:75` 向量 CTE `row_number() OVER (ORDER BY distance)` 也未加 `, id`（多行向量距离相同时名次同样可能漂移）；`kw` CTE（`search.go:81–83`）已有 `length(c.content), c.id` tie-break。
   - 是否加 `, c.id`（以及 `vec` 是否同步加 `, id`）**由架构师评估批准后在独立 commit 实施**，测量者不得私自为让指标变好看而改 SQL。
   - 加 tie-break 后必须用同一执行通道、同一镜像 digest、同一语料快照重跑全套 `-count=3`（未改写 + 改写），对比改动前后 recall/MRR 与命中整数，形成“改前/改后”对照 JSON。
2. 绝不为了过门禁取 3 轮中的最小值或把偶发高值写进下限；只冻结 `-count=3`（及合并前 CI 复核）确认的整数。若仍有不可消除的合法波动，先升级给 Arc + QA 决定是否需要确定性排序修复，不以 rerun 洗绿。

---

## 5. 基线语料哈希清单（`origin/dev@748218c`）

逐文件 SHA-256（命令：`LC_ALL=C ls internal/repo/testdata/real_corpus/*.md | LC_ALL=C sort | xargs sha256sum`）：

```text
62d60f7f3ad4b6f627249ae3adfbb024e6b6b0e76baf927e146dfd4fa3ccb27c  internal/repo/testdata/real_corpus/API设计.md
db882d9e5c147d28174e1fde74e9eb44ea5035b8e667f6a5a6059a3199535aa9  internal/repo/testdata/real_corpus/MCP接入指南.md
3b41acf9114637982937c45a8f3a9ffe1c38e5fa393a89c97f0fda226542cd3a  internal/repo/testdata/real_corpus/PRD.md
b7e2a7a71719f0101b5d01c1c4657247b036400c8ad6cdfd467f496fa9471938  internal/repo/testdata/real_corpus/产品与后端规划.md
db65468f567c5719e71c60cfb3277a45d7a0fe34d3df2f31546ea0aadaeaa59c  internal/repo/testdata/real_corpus/代码可读性与协作指南.md
028626850c69ac87c4818184a1e21a27b588edcd259a8c1af51b81c780449ef9  internal/repo/testdata/real_corpus/前端UI-UX评审报告.md
1ea3c4edf0623db96e24a44cc7eee9eda51b9e9996fc20490811d20b565663dc  internal/repo/testdata/real_corpus/前端体验改进方案.md
2f2cf2f769043eae72944b0cb937cb5797fdff428157c751d90dc5914c508a4f  internal/repo/testdata/real_corpus/前端架构设计.md
74c1eeee0249ac9df5f19d792285b808bb7f017bc35ba5b1dd919c63334bbe41  internal/repo/testdata/real_corpus/开发计划.md
dd17f2cbb1cbb15370a32f948594cc4d3297ba3d6b3676bcf72773d7953cf69f  internal/repo/testdata/real_corpus/形态扩展可行性-MCP-CLI-桌面.md
acf782e1300946dbeddbb48dea9ab028f86b5f78d0280104aa64312519a54521  internal/repo/testdata/real_corpus/技术选型.md
2f8dce72cd8b3fae65ce35ee5bb60bab23b4cc058c0510c6254f7d3549b01248  internal/repo/testdata/real_corpus/数据库设计.md
1c5af4d0aeab84d7629d1c5f27a1848cb356467ae41fdf1c32ca7802fbed4fcd  internal/repo/testdata/real_corpus/核心架构与痛点.md
9904b5c13aee46d14145d71653ce51309d3fc7ff78b99aabaa98f964e9ea56e8  internal/repo/testdata/real_corpus/调参笔记.md
ca4e2d00772aa8c461e99f8622eb07de172548c779246bb02086955cf556b79e  internal/repo/testdata/real_corpus/运行手册.md
```

- 上述 manifest 文本自身的 SHA-256：`5fd85f26d0fac5f82e105b409ae1b0fc01042944ac1223a1506dba5845ed7e9a`（结尾含换行，`sha256sum b03-corpus-manifest.txt` 应复现该值）。
- `internal/repo/testdata/eval_rewrites.json`（34 条）SHA-256：`e5d89dc040893f812ba882c2a1ad0e4beb097c449d71b637d7da7c87c154b060`。

---

## 6. 本机隔离 PG17 预演实测（验证方案可用性；非正式 CI 冻结值）

测量在切换/修改任何业务或测试代码**之前**完成，工作区为干净 `origin/dev@748218cbf93268b49878db714be52533218a5ef7`。本机实例不是 Docker 容器，无 `pgvector/pgvector:pg17` 镜像 digest——正式冻结时必须用通道 A/B/C 记录容器 `RepoDigest` 后复测确认。

- 环境元数据：
  - PostgreSQL：`PostgreSQL 17.12 (Debian 17.12-0+deb13u1) on x86_64-pc-linux-gnu`（非容器本机进程）
  - 扩展：`vector 0.8.0`（`postgresql-17-pgvector` 包 `0.8.0-1`）、`pg_trgm 1.6`
  - GUC：`max_connections=100`，`pg_trgm.similarity_threshold=0.3`，`pg_trgm.word_similarity_threshold=0.6`
  - 机器：Intel Xeon Platinum 8582C，5 vCPU，时区 Asia/Shanghai
  - DSN（脱敏）：`postgres://127.0.0.1:5432/woodpecker_test?sslmode=disable`（专用 `_test` 库）
- 命令（两组分开跑，均退出码 0）：
  ```bash
  TEST_DSN='postgres://woodpecker:woodpecker@127.0.0.1:5432/woodpecker_test?sslmode=disable' \
    go test -tags=integration -p 1 -count=3 -run '^TestRealCorpusRetrievalEvalIT$' -v -json ./internal/repo > b03-default.jsonl
  TEST_DSN='postgres://woodpecker:woodpecker@127.0.0.1:5432/woodpecker_test?sslmode=disable' EVAL_REWRITE=1 \
    go test -tags=integration -p 1 -count=3 -run '^TestRealCorpusRetrievalEvalIT$' -v -json ./internal/repo > b03-rewrite.jsonl
  ```
- 用 §3.4 脚本汇总（脚本实测退出码 `0`，输出 `b03-local-dry-run-summary.json`）：

| 模式 | run 1 / 2 / 3 关键词命中 `kwHitAt5` | 关键词 recall@5（日志 `%.2f`） | 锚定 `recall@1` / `recall@5` / `MRR`（5 题） | chunk 数 | 3 轮逐题 rank 一致性 | 3 轮 rank 字典 SHA-256 |
|---|---|---|---|---|---|---|
| 默认（未改写） | **14 / 14 / 14**（`14/34`） | `0.41`（精确 `0.411765`） | `1.00`（5/5）/ `1.00`（5/5）/ `1.000` | 380 | 完全一致 | `cf1f58f046f41ec7d46affed86ba83b7ed7412b574cbbbca4e7628a50ba28012` |
| `EVAL_REWRITE=1` | **31 / 31 / 31**（`31/34`） | `0.91`（精确 `0.911765`） | `1.00`（5/5）/ `1.00`（5/5）/ `1.000` | 380 | 完全一致 | `9acde1c65681eb9fc842d73a6743e0237ae4a5b4de8688cbe4ddc6e71307702a` |

- 改写组日志确认 `改写对照已启用：34 条 fixture`（未静默回退未改写）。改写后仍未进 Top-5 的 3 题：`关键词-OIDC防护`（rank=6）、`关键词-引用条数`（rank=7）、`关键词-心跳间隔`（rank=11），可在正式 CI 运行中优先核对这 3 题的稳定性。
- 与计划预期对照：计划写“改写约 `30/34 (0.88)` 只作预期参照”；PG 实测整数是 **`31/34`（`0.9118`）**，因此若正式 CI 同结果，`rewriteKeywordHitAt5Floor` 应冻结为 **`31`**，而不是计划估算的约 30（正式值仍以通道 A/B/C 实测为准）。

### 6.1 `CHANGELOG.md:25` 的 `0.91` 溯源核实结论（已完成核查）

- `git blame -L 25,25 CHANGELOG.md`：`0.41（未改写），查询改写后 0.91` 由 commit `c4f2cca9`（`Rick_C173`，2026-12-05）写入。
- 历史 SHA 核对：
  - `eval_rewrites.json` 首次出现于 `e6ba6c9`（2026-12-01），其 SHA-256 为 `e5d89dc040893f812ba882c2a1ad0e4beb097c449d71b637d7da7c87c154b060`；
  - `git show c4f2cca9:internal/repo/testdata/eval_rewrites.json | sha256sum` 同为 `e5d89dc0…`（34 条）；
  - 当前 `origin/dev@748218c` 工作区文件 SHA-256 仍为同一 `e5d89dc0…`。即该夹具自入库以来**从未改动过**。
- 数值一致性：本次 PG17 实测改写 `31/34`，按代码 `%.2f` 格式化正好是 `0.91`；未改写 `14/34` 正好是 `0.41`。
- 结论：**`0.91` 不是笔误，也不是不同改写夹具造成的历史数字**——它与当前入库 `eval_rewrites.json` 完全吻合。D4 处理建议（按计划在 Arc/产品确认后执行）：**保留原 `0.91` 记录不篡改历史**，在同行或紧随注释补充精确整数口径与当前夹具/commit，例如：
  > （整数口径：`14/34` 未改写、`31/34` 改写；当前入库 `eval_rewrites.json` SHA-256 `e5d89dc0…`，PG17 `<正式commit>` 实测确认）

---

## 7. D4 B-03 代码收口与门禁负向验证清单（本次不改，列作执行交接）

1. **断言与常量**（`internal/repo/eval_real_corpus_it_test.go`）：
   - 保留 `keywordHitAt5Floor = 14`；新增独立常量 `rewriteKeywordHitAt5Floor = <正式PG实测整数>`（预演值 `31`，以正式 CI/共享 PG `-count=3` 为准）。
   - 现状 `useRewrites` 分支是 `assert.Greater(t, kwHitAt5, keywordHitAt5Floor)`（即 `>14`），按计划改为 `require.GreaterOrEqual` 或 `assert.GreaterOrEqual(t, kwHitAt5, rewriteKeywordHitAt5Floor)`；非改写分支保持 `>= keywordHitAt5Floor`；锚定 `recall@5 >= 0.90`、`MRR >= 0.75` 保持。
   - 防静默回退（除计划要求的 `require.NotEmpty(t, rewrites)` 外，建议一起补齐以下缺口）：
     - `loadEvalRewrites` 目前在文件读取失败时 `return nil` 而不报错；应改为 `require.NoError(t, err)` 读取与 JSON 解析，确保文件缺失/损坏直接失败。
     - `useRewrites` 循环里现在对每个 case 若 key 缺失或值为空白会**静默沿用原查询**（`eval_real_corpus_it_test.go:211-215`）。除 `require.NotEmpty(t, rewrites)` 外，在 `useRewrites == true` 时逐题断言 `require.Contains(t, rewrites, tc.name)` 且 `require.NotEmpty(t, strings.TrimSpace(rewrites[tc.name]))`（对 keyword case 生效），彻底杜绝“改写夹具部分缺失时退化成普通对照”。
2. **注释修正**（不改历史 CHANGELOG 原值）：
   - 更新 `eval_real_corpus_it_test.go:15–19`（仍写 `2/34`、`9/34（0.26）`）与 `:40–46` 注释，统一写明当前未改写基线 `14/34（0.41）`、改写基线 `<X>/34（0.xx）`、PG 实测 commit 与更新日期；同步核对 `调参笔记` 引用口径。
   - `CHANGELOG.md:25` 按 §6.1 保留 `0.91` 并加注当前夹具与整数实测口径（文案经 Arc/产品确认）。
3. **`postgres-rewrite` 门禁负向证明（必须留真实 run URL，禁止虚构）**：
   - 步骤 1（下限过高判失败）：在临时 Draft PR 分支 commit 中把 `rewriteKeywordHitAt5Floor` 临时改为 `rewriteKeywordHitAt5Floor + 1`（例如正式值为 31 时改为 32），推送触发 G-04 建好的固定 job `postgres-rewrite`。预期 job conclusion = **failure**（`assert.GreaterOrEqual` 失败），记录 run URL、job URL、commit SHA。
   - 步骤 2（夹具失效判失败，可选增强）：在另一个临时测量 commit 中临时把 `testdata/eval_rewrites.json` 替换为 `{}` 或在临时 commit 中让文件名读不到，验证 `require.NotEmpty` / `require.NoError` 让 `postgres-rewrite` 失败并留 run URL。
   - 步骤 3（撤销转绿，保留证据对）：用 `git revert` 撤销上述临时 commit（不 force-push 抹掉历史，便于审计红→绿对比），确认同一 PR 上 `postgres-rewrite` 转绿；最终 PR diff 不包含任何临时改下限或删夹具的提交残留（revert 后净 diff 为零）。
   - 若 `postgres-rewrite` 接入 `go test -json | tee` 以接 skip 守门，必须同时有 `set -o pipefail`，并在负向验证中确认测试失败时 pipeline 返回非零（本仓本地实测：`set -o pipefail` 下失败测试经 `tee` 返回 `rc=1`，无 `pipefail` 时返回 `rc=0`）。
4. **正式基线记录回填模板**（测量完成后将 `<...>` 替换为真实值再回填计划/看板）：

| 字段 | 值 |
|---|---|
| 测量 commit SHA / 分支 / run URL | `<完整40位SHA>` / `<branch>` / `<GitHub Actions run URL>` |
| PG 镜像 tag + RepoDigest | `pgvector/pgvector:pg17@sha256:<真实digest>` |
| `version()` / vector / pg_trgm 版本 | `<pg version()>` / `<vector>` / `<pg_trgm>` |
| 语料 manifest SHA-256 / `eval_rewrites.json` SHA-256 | `<manifest sha256>` / `<fixture sha256>`（须等于或经审批异于 §5） |
| 未改写 `kwHitAt5` × 3 次 / 锚定 recall@1, recall@5, MRR / chunks | `<n1,n2,n3>` / `<...>` / `<chunks>` |
| 改写 `kwHitAt5` × 3 次 / 锚定 recall@1, recall@5, MRR / chunks | `<n1,n2,n3>` / `<...>` / `<chunks>` |
| 冻结常量 `keywordHitAt5Floor` / `rewriteKeywordHitAt5Floor` | `14` / `<正式整数>` |
| 门禁负向 run URL（高下限失败）→ 恢复绿 run URL | `<fail run URL>` → `<pass run URL>` |
