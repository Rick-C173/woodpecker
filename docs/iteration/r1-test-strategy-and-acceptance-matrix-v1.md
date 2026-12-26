# R1 测试策略与验收追踪表 v1

> - **版本 / 日期**：v1.0（D1–D2 首版）/ 编制于 2026-12-25（Asia/Shanghai，UTC+8）
> - **作者**：测试工程师（`Qa`）；**验收人（待本人实际确认后回填签字，不代签）**：系统架构师（`Arc`，技术风险覆盖）、运维工程师（`Ops`，环境交接）、项目经理（`Pmo`，M0 门禁记录）
> - **依据**：迭代计划 `round-1-iteration-plan.md`（共享路径 `/home/trae/cold-team/iteration/round-1-iteration-plan.md`）§2.1、§4（E/B/Q 组）、§5、§6.1–§6.4、§10.1；代码契约核对基于 `DEV0 = 748218cbf93268b49878db714be52533218a5ef7` 的 `git archive` 干净导出副本。
> - **当前基线状态（实测只读核验，非推测）**：远端 `refs/heads/dev` 仍为 `748218c`、`refs/heads/main` 仍为 `29e50da03b868edebc887ad1996933b1adb0f855`、PR #15 head `73d89f2f16cc7fd32dcaf3ea0b81f943f324b936` 仍存在（G-01 尚未在远端完成）。G-01 对齐后所有任务分支必须重切到新 `origin/dev`，届时重新核验本表中的代码行号与哈希。
> - **关联交付**：E-03 验收见 [r1-e03-mock-llm-acceptance-cases.md](./r1-e03-mock-llm-acceptance-cases.md)；E-04 首批 12 场景见 [r1-e04-first12-scenarios.md](./r1-e04-first12-scenarios.md)；E-01 环境验收见 [r1-e01-env-acceptance-report.md](./r1-e01-env-acceptance-report.md)。

---

## 1. 测试目标、范围红线与三层测试边界

### 1.1 目标与不可突破红线

- **目标**：证明后端在真 PostgreSQL 17（pgvector + pg_trgm）+ Redis 7、真实 `server`（拆分 `--mode=api`/`--mode=worker` 与 `--mode=all`）和独立 `mock-llm` 下核心链路可用、不可逆变更有护栏、故障后可恢复，并产出可复核的 RC 准出证据。
- **范围红线**：不修改 `web/` 任何文件（含 `web/e2e` 已知 9/9 失败的历史 Playwright 用例）；该红灯与后端合并门禁隔离，但**禁止用 `continue-on-error` 或删除检查洗白**；不上生产、不推正式 `v*` tag、不改写公开 Git 历史；`schema.up.sql` 与 `schema_0001`–`0005` 字节零变化；测试脚本优先 Go / **Python 3 标准库**，不引入第三方 Python 包，不使用 `scripts/seed_e2e.go`（`root/root`），不打印明文密码/Token/API Key。

### 1.2 三层核心测试边界（外加 L0 前置门禁）

> L0（编译、`go vet`、`go test ./...` 包内单测、默认 SQLite 集成、`swag` diff、lint、`race`）是每个 PR 的 DoD 前置门禁，不与下表三层配额混算。

| 维度 | 第 1 层：`internal/integration`（权限/业务/真 PG 集成） | 第 2 层：`tests/apie2e`（跨进程黑盒 API E2E） | 第 3 层：`tests/fault`（容器级故障注入与恢复） |
|---|---|---|---|
| **定位与边界** | **Go 进程内**调用 handler/service/repo + 真实 GORM/DB；本轮核心聚焦**权限矩阵、Token scope、参数/CRUD 组合**及已有业务 IT | **纯黑盒跨进程**：Python 通过 HTTP/SSE/MCP（Streamable HTTP）访问运行中的 `server`（`--mode=api`+`--mode=worker` 或 `--mode=all`）与 `mock-llm`、Redis、PG；验进程间契约与状态机 | **宿主机/容器编排级**：对运行中的多 API/Worker/PG/Redis 拓扑注入进程 `SIGKILL`/`SIGTERM`、`docker pause/unpause`、受控网络/依赖中断，验恢复、 fencing 与补偿 |
| **依赖与数据库** | `go test -tags=integration`；权限矩阵准出必须在 **PG17（CI `postgres` job + 共享 `_test` 库）** 全绿；SQLite 通过不能替代 PG 通过（PG 专有 SQL/HNSW/触发器仅 PG 下有效） | PG17(pgvector+pg_trgm) + Redis 7 + 真实编译产物 `bin/server` 与 `bin/mock-llm`（`go build`，**不构建 Node/前端、不启 Playwright**）；需覆盖拆分与 `--mode=all` 两种拓扑 | **拓扑 B**（容器化 API 与 Worker **分容器/分进程**，`--mode=api` 与 `--mode=worker` 分开，禁止用 `--mode=all` 单容器同时扮演二者）；独立 uploads 卷；PG/Redis 独立容器卷/DB |
| **允许 / 禁止事项** | 可用 Go repo/service 接口、测试夹具与 SQL 断言；禁止仅凭 SQLite fake 宣称 PG 权限/并发语义通过 | 仅 Python 3 标准库；经 `API_E2E_BASE_URL` 访问真实服务；**禁止 import 被测 Go 内部包、禁止在测试方法内 `go run` 被测服务冒充外部既有服务、禁止依赖执行顺序、禁止 `root/root` 种子**；模型/用户/KB 必须经公开 API 创建 | 仅 Python 3 标准库 + `docker` CLI；启动前强校验 `COMPOSE_PROJECT_NAME` 匹配 `^wp-r1-[a-zA-Z0-9_-]+$`，且每个目标容器 `docker inspect` 的 label `com.docker.compose.project` **严格等于**该项目名；禁止硬编码 `woodpecker-pg`/`woodpecker-redis`、禁止全局模糊匹配容器、禁止全局 `iptables`/`docker system prune`、禁止操作 `docker-compose.dev.yml` 固定容器 |
| **数据隔离与清理** | 仅允许库名含 `_test` 的 PG 库（E-02 后非 `_test` 硬拦截）；包级清理 `TRUNCATE ... CASCADE` 不得指向非测试库；`-p 1` 串行防并发清库互踩 | 统一前缀 `r1-<run_id>-` + UUID；`addCleanup`/`tearDown` 尽力清理自建 KB/文档/Token/用户；权限与授权变更立即回读验证；不共用会被他人 `TRUNCATE` 的库或同一 asynq 队列 Redis DB | 每次演练唯一 `COMPOSE_PROJECT_NAME`（`wp-r1-<run>`）与独立卷/网络；记录目标容器 ID/镜像/时间戳与审计日志；`finally` 中强制恢复 `unpause`、拉起停止容器、还原网络与临时配置；演练后断言永久 `queued`/`running`/`processing` 任务 = 0 |
| **统一入口与 CI** | CI `postgres` job：`swag init` 生成契约后 `TEST_DSN=<URL 型 _test DSN> go test -tags=integration -p 1 -count=1 ./... -json` + skip 守门（准出 `-count=2`）；目标 `make integration-pg`（E-02） | CI 第 8 个必需 job 固定名 **`api-e2e`**（`timeout-minutes: 20`、`set -o pipefail`、`if: always()` 归档 `server.log`/`worker.log`/`mock-llm.log` 与结果，保留 14 天）；入口 `make api-e2e` / `python3 -m unittest discover -s tests/apie2e -p 'test_*.py' -v` | 共享 L2 环境手工/定期编排（不进 PR 阻塞门禁以免宿主机故障抖动误伤 PR，结果纳入 M2/M3/M4 准出）：`COMPOSE_PROJECT_NAME=wp-r1-<run> python3 -m unittest discover -s tests/fault -p 'test_*.py' -v` |
| **配额与准出硬判据** | 权限/Token 组合矩阵在 PG job **100% 通过**；`-count=2` 通过；`40P01` 死锁 = 0、`too many clients` = 0；白名单外 skip = 0；`internal/integration` 权限矩阵在 `EXIT-04` 核验 | 顶层 `test_*` 方法 **≥28**（`E-04=12` + `B-01 新增≥16`），`AC-01`–`AC-12` **各组最低数不得互相挪用**；通过率 **100%**；CI + 共享环境各通过，且共享隔离环境对候选 commit **连续 3 轮全绿**（`EXIT-04`）；无跳过的主场景 | `REL-01`–`REL-07` **7/7** 执行并通过（D8 首跑全量、D11 12:00 前候选干净复跑）；`EXIT-05` 要求的恢复窗口收敛、无跨 worker 误杀、无迟到写覆盖；恢复 RTO 如实记录（分钟级窗口不虚报秒级） |
| **主写 / 协作 / 复核** | **后端 B 主写权限与 Token 组合矩阵**（核对 `m2_kb`、`m11_visibility`、`m12_groups`、`m15_api_token`，补 Token `read\|full`×MCP、管理员跨库 `kb.admin_access` 审计、私有+平台模型混合）；后端 A 主写 `E-02` `testdb` 护栏；领域 IT 由对应 Be 随码编写。**Qa 审口径并独立在真 PG 对拍复核** | **Qa（测试工程师）主写全部场景、公共客户端与框架**；后端 B 协作权限/状态机/MCP 接口答疑与修复（B-01 内 Be 0.6 人日），后端提供本地 Git HTTP 夹具脚本；`Ops` 负责 CI services 接入与共享 Docker 环境；`Pdm` 签署 SSE/二次越界产品不变量（D4 12:00） | **Qa 主写 Python 故障编排脚本并独立执行判定**（B-05 Qa 0.9 人日）；`Be` 主写可靠性修复与白盒钩子（B-05 Be 2.0 人日）；`Ops` 提供隔离 Docker/网络支持（0.5 人日）；`Arc` 审 fencing/恢复语义 |

---

## 2. `AC-01`–`AC-12` 配额、主写人与验收追踪表

### 2.1 配额与责任矩阵（合计严格 = 28：E-04 = 12，B-01 新增 = 16）

> 计数单位仅为 `unittest.TestCase` 子类中的**顶层 `def test_*` 方法**；`subTest`、表驱动循环条数、helper 内断言均**不计入**门槛。各组最低数不可互相挪用（如 AC-01 多写不能抵 AC-09 少写）。B-04 状态机额外黑盒点（如代码围栏内 `[99]`、Regenerate 首帧非 `reset`）若作为独立方法补充，属于**超额增量**（总数 `>28` 允许），不得挤占或替代其他组配额。

| AC 组（名称） | 最低顶层 | E-04 | B-01 新增 | B-01 后≥ | 黑盒 E2E 主写人 | 第 1 层 / Go 专项主写与协作人 | 关联任务与截止 | 验收追踪证据（交付/合入后回填真实值，不预填假 URL） |
|---|---:|---:|---:|---:|---|---|---|---|
| `AC-01` 生产启动拒绝与管理员引导 | 3 | 3 | 0 | 3 | Qa | Go 配置单测与引导逻辑：`Be`（B-07 协作 0.9 人日）；生产组合根 `SetAllowFirstUserAdmin(false)` 核验：Qa | E-04（D4 18:00）、B-07（关键 D7 18:00） | 方法名清单：`<待填 tests/apie2e 文件::类::方法>`；CI run：`<待填>`；红→绿负向 run：`<待填>` |
| `AC-02` 权限、成员与 API Token 跨进程抽样 | 2 | 2 | 0 | 2 | Qa（E2E） | **`internal/integration` 权限/Token 矩阵：后端 B 主写（D5 前补齐）**，Qa 真 PG `-count=2` 复核 | E-04（D4）、B-01（D8） | PG IT 新增测试函数：`<待填>`；E2E 方法名与 run URL：`<待填>` |
| `AC-03` 文件上传摄取与清理 | 2 | 2 | 0 | 2 | Qa | 上传/暂存清理回归单测：`Be`（摄取负责人） | E-04（D4） | 方法名：`test_ac03_*` 2 个（见 E-04 清单）；CI/共享 run：`<待填>` |
| `AC-04` Git 摄取、增量同步与出站策略 | 3 | 0 | 3 | 3 | Qa（主写） | 本地 Git HTTP 夹具脚本：后端开发（默认后端 B，D5 站会确认 A/B）；`REL-04` 复用：Qa+Be B | B-01（D8）、B-05（D8） | 夹具脚本 PR：`<待填>`；3 个方法名与双环境 run：`<待填>` |
| `AC-05` URL 网页摄取与重定向安全 | 2 | 1 | 1 | 2 | Qa | 出站策略 `netguard` 单测：后端既有 + `Be` 缺口补充（B-07） | E-04（D4）、B-01（D8） | 新增方法名（1+1）与 run URL：`<待填>` |
| `AC-06` 混合检索、rerank 与向量模型边界 | 3 | 0 | 3 | 3 | Qa（主写） | 仓储维度/HNSW/分页深测：**后端 A**（B-06）；E-03 mock 扩展：**后端 B** | B-01（D8）、B-06（D10 12:00 扩展收尾） | B-06 真 PG IT 清单：`<待填>`；3 个 E2E 方法与 run：`<待填>` |
| `AC-07` SSE 正常引用与零命中契约 | 2 | 2 | 0 | 2 | Qa | SSE 状态机 Go 单测/IT：**后端 B**（B-04）；`chat_citation_test.go` 代码围栏引用剔除已有单测保留 | E-04（D4）、B-04（D7 代码、D8 黑盒；B-04 可另补超额方法，总数 >28 允许） | E-04 2 个方法名；B-04 增量测试清单（如有）：`<待填>` |
| `AC-08` 引用越界重试与错误终态分支 | 3 | 0 | 3 | 3 | Qa（主写） | 状态机/二次越界修复：**后端 B**（B-04）；产品方案 A/B 签署：**`Pdm`**（D4 12:00）；mock：**后端 B**（E-03） | B-01（D8）、B-04（D7–D8） | Pdm 签署方案（A/B）：`<待填>`；3 个方法名与 run：`<待填>` |
| `AC-09` 断开、上游中断、续写与并发 fencing | 3 | 0 | 3 | 3 | Qa（主写黑盒并发序列） | Go 并发 IT + `go test -race`：**后端 B**（B-04）；`gen_version` 仓储守卫：后端 B | B-01（D8）、B-04（D7–D8） | `race` job run URL：`<待填>`；3 个黑盒方法与 20 轮交错日志：`<待填>` |
| `AC-10` 问答限流与可信代理（跨进程） | 1 | 0 | 1 | 1 | Qa | `trusted_proxy_test.go` 等包级安全回归保持全绿；B-07 安全矩阵 Qa 组织 | B-01（D8）、B-07（D7/D10） | 方法名：`test_ac10_*`；429 `RATE_LIMITED` 响应证据：`<待填>` |
| `AC-11` MCP Streamable HTTP 与超时/reset | 2 | 0 | 2 | 2 | Qa（主写） | `internal/mcpserver` 单测与 `reset` 消费修复：后端 B 协作（B-04） | B-01（D8）、B-04（D8） | 2 个方法名、MCP 工具调用结果与超时用例证据：`<待填>` |
| `AC-12` 运行模式、优雅停机与重启持久化 | 2 | 2 | 0 | 2 | Qa | 停机/探针行为既有 `health_test.go`、worker 测试保持全绿 | E-04（D4） | 2 个方法名；SIGTERM 退出码 0 与重启一致性日志：`<待填>` |
| **合计** | **28** | **12** | **16** | **28** | — | — | — | E-04 12 与 B-01 16 无重复计数（`E-04` 6 组：3+2+2+2+2+1=12；`B-01` 7 组：3+1+3+3+3+1+2=16） |

### 2.2 机器可复核的命名与计数契约（`EXIT-04` 证据）

- **命名强制约定**：测试方法名统一为 `test_ac<两位组号>_<英文短描述>`，例如 `test_ac07_normal_citation_stream`；公共基类（非 `TestCase` 或名字不以 `Test` 开头的 mixin/helper 类）中的 `test_` 方法不得存在。对应 AC 组由方法名前缀 `test_ac(\d\d)_` 解析（组号转两位字符串 `AC-01`–`AC-12`），既避免类名归类歧义，也使机器脚本能直接审计各组配额与 E-04/B-01 归属（E-04 文件名建议 `test_e04_ac01_*.py` / 或统一在模块常量 `E04_METHODS` 登记，推荐文件名以 `test_ac<NN>_e04_...` 形式区分首批：统一 **`def test_ac<NN>_e04_<slug>` 属于 E-04 首批 12 个，`def test_ac<NN>_b01_<slug>` 属于 B-01 新增方法**）。
- 上述命名下，E-04 顶层方法恰为 12 个（`test_ac*_e04_*`），B-01 新增恰为 `test_ac*_b01_*`（≥16 个），机器审计无需猜测文件归属。
- **标准库 AST 计数核验命令**（仓库根目录执行，退出码非 0 即配额不达标）：

```bash
python3 - <<'PY'
import ast, collections, pathlib, sys
counts = collections.Counter()
e04 = collections.Counter()
b01 = collections.Counter()
files = sorted(pathlib.Path("tests/apie2e").glob("test_*.py"))
if not files:
    print("NO test_*.py under tests/apie2e"); sys.exit(2)
for p in files:
    tree = ast.parse(p.read_text(encoding="utf-8"), filename=str(p))
    for node in tree.body:  # 只遍历模块顶层类，忽略嵌套类与函数内定义
        if isinstance(node, ast.ClassDef) and node.name.startswith("Test"):
            for item in node.body:
                if isinstance(item, (ast.FunctionDef, ast.AsyncFunctionDef)) and item.name.startswith("test_"):
                    import re
                    m = re.fullmatch(r"test_ac(\d\d)_(e04|b01)_.+", item.name)
                    if not m:
                        print(f"BAD NAME {p}:{item.lineno} {node.name}.{item.name}"); sys.exit(2)
                    ac = f"AC-{m.group(1)}"
                    counts[ac] += 1
                    (e04 if m.group(2) == "e04" else b01)[ac] += 1
floors = {"AC-01":3,"AC-02":2,"AC-03":2,"AC-04":3,"AC-05":2,"AC-06":3,"AC-07":2,"AC-08":3,"AC-09":3,"AC-10":1,"AC-11":2,"AC-12":2}
ok = True
for ac, floor in floors.items():
    if counts[ac] < floor:
        print(f"QUOTA FAIL {ac}: got {counts[ac]} < {floor}"); ok = False
print("total=", sum(counts.values()), "e04_total=", sum(e04.values()), "b01_total=", sum(b01.values()))
print("by_ac=", {ac: counts[ac] for ac in sorted(floors)})
if sum(e04.values()) != 12:
    print("E-04 top-level count must be exactly 12"); ok = False
if sum(b01.values()) < 16 or sum(counts.values()) < 28:
    print("B-01 new methods must be >=16 and total >=28"); ok = False
sys.exit(0 if ok else 1)
PY
```

### 2.3 追踪链与 `EXIT` 映射规则

- 每条测试证据必须形成闭环：`AC-xx / REL-xx` → 顶层测试函数/演练脚本名 → PR 与合入 commit SHA → CI run URL（`postgres` / `postgres-rewrite` / `api-e2e` / `backend`）→ 共享隔离环境执行批次号与日志归档位置 → 对应 `EXIT` 门禁。
- 映射关系（详版逐任务勾选在 Q-03 最终报告展开）：`AC-01..AC-12` → `EXIT-04`（其中 AC-01/02/10 安全项同时供 `EXIT-08` 证据；AC-12 探针与 REL-06 互证）；`REL-01..07` → `EXIT-05`；PG `-count=2`、skip 守门、迁移矩阵、冻结 SQL SHA → `EXIT-03`；8 必需 CI 连续 3 次无 rerun 全绿 → `EXIT-02`；P0/P1 清零与隔离审批台账 → `EXIT-10`。

---

## 3. 真 PG skip 唯一白名单与守门契约（E-02 / `EXIT-03`）

### 3.1 唯一白名单（严格 1 项，不扩容）

| 允许项 | `Package`（精确相等） | `Test`（精确相等） | 代码位置 | 允许跳过理由 |
|---|---|---|---|---|
| 唯一成员（1/1） | `woodpecker/internal/testdb` | `TestSQLiteSchemaCoversModels` | `internal/testdb/schema_parity_test.go:19` | 该用例仅校验 GORM 模型与手写 `schema_sqlite.sql` 表/列存在性；PG 结构由自研迁移保证，PG 下按设计跳过。PG 表/列注释由 `TestPostgresSchemaCommentsComplete`（`comments_it_test.go`）在 PG 真库**执行且必须 pass** |

**守门匹配规则（对 `scripts/check_pg_test_skips.py` 的口径要求）**：
1. 逐行解析 `go test -json` 的 NDJSON 流，凡 `Action == "skip"` **全部纳入判定**（不区分 `t.Skip`/`t.Skipf`；覆盖顶层测试、子测试 `Test="TestFoo/Sub"`、helper 内 `t.Skip` 产生的顶层 `Test` 事件）。
2. 豁免条件仅一条：`ev.get("Package") == "woodpecker/internal/testdb" and ev.get("Test") == "TestSQLiteSchemaCoversModels"`。因此：
   - 无 `Test` 字段的 **package 级 skip**（`Test` 缺失或空串）→ 立即失败；
   - **任何子测试 skip**（如 `TestX/...`、`TestSQLiteSchemaCoversModels/...`）→ 不匹配精确 `Test` 全等，立即失败；
   - 其他全部测试/helper 触发的 skip（含 `TestMigrateAcceptsLegacyBaselineChecksums` 在 `migrate_it_test.go:165` 子测试里调 `scratchDSN` 触发的 skip）→ 立即失败。
3. **双向防假绿（防止“根本没连到 PG”静默变绿）**：
   - 正向：`go test` 退出码必须为 0（CI shell 必须 `set -o pipefail`，防 `go test ... -json | tee out.json` 吞掉非零码；`fail` 事件也为 0）；豁免 skip 按 `(Package, Test)` 去重后集合**必须恰好等于** `{("woodpecker/internal/testdb","TestSQLiteSchemaCoversModels")}`（**计数为 0 同样判失败**：若没连真 PG 而跑成 SQLite，该测试会 `pass` 而非 `skip`，skip 集合为空会立刻暴露“假 PG”！）。
   - 反向哨兵（可选加固，Qa 强烈建议纳入）：断言 `woodpecker/internal/testdb.TestPostgresSchemaCommentsComplete`、`woodpecker/internal/repo.TestEnsureHNSWIndexRunPG`、`woodpecker/internal/repo.TestFailStaleQueuedTasksProtectsRunningDocIT` 在 JSON 流中均存在且最终 `Action == "pass"`——它们在 SQLite 下会 skip，在 PG 下必须 pass，是“确实跑了真 PG 且没偷跳核心 PG 用例”的硬证据。

### 3.2 白名单成立的前置环境条件（缺一即守门判失败，不许靠扩白名单糊过）

| # | 前置条件 | 不满足时的跳过点 | 保障措施（CI `postgres` job / `make integration-pg`） |
|---|---|---|---|
| P1 | `TEST_DSN` 非空、为合法 URL（scheme 非空），且 URL path 解析出的**库名含 `_test`** | `internal/database/migrate_it_test.go:39,43` `scratchDSN` `t.Skip`（非 URL 如 `woodpecker_test` 也会跳过！） | E-02 在测试前置与 Makefile 同时校验 URL scheme ∈ {`postgres`,`postgresql`} 且 `url.Path` 库名含 `_test`；`Migrate` 可达 |
| P2 | 宿主机 PATH 中存在 `git` 可执行文件 | `internal/rag/fetch_git_http_test.go:86` `newGitSmartHTTP` `t.Skip`（影响 `TestFetchGitHTTPCloneSkipsSymlink`） | CI `ubuntu-latest` 默认自带 `git`；共享/自托管 runner 显式 `command -v git` 预检 |
| P3 | Linux 环境允许创建符号链接；冻结语料快照 `internal/repo/testdata/real_corpus` 在仓库且非空 | `internal/rag/fetch_test.go:238` `TestFetchLocalDirSkipsSymlinks`（`os.Symlink` 失败 skip）；`eval_real_corpus_it_test.go:89` `TestRealCorpusRetrievalEvalIT`（快照与 `md/` 均不可读 skip） | PG 门禁限定在 Linux runner/共享 Linux 机执行（macOS/Windows 本地自测不冒充 PG 准出）；CI checkout 后 `test -d internal/repo/testdata/real_corpus` 预检 |
| P4 | **运行 `go test` 前已生成 `docs/swagger.json`** | `internal/handler/api_prefix_test.go:114` `TestSwaggerPathsUnderAPIPrefix` 因 `docs/*.json` 被 `.gitignore` 忽略且未生成而 `t.Skipf` | **E-02/G-04 必改项**：在 `postgres` job 的 `go test` 之前执行 `go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g cmd/server/main.go -o docs --parseInternal`（或 `go install` 固定版本后 `swag init`），与 `backend` job 对齐，使该契约测试在 PG job **真实执行而非跳过** |

> **⚠️ 基线实证预警（本次实测确认，需 E-02 负责人后端 A 与 Arc 在 D2 处理）**：按 `DEV0` 当前 `.github/workflows/ci.yml` 的 `postgres` job（只做 checkout → `go test`，**不执行 `swag init`**），`docs/swagger.json` 不存在，`TestSwaggerPathsUnderAPIPrefix` **必然跳过**。我在 `/tmp/wp-dev0` 干净副本实测（未生成 `docs/swagger.json`）得到的真实输出：
>
> ```json
> {"Time":"2026-12-25T23:45:31.938969961+08:00","Action":"skip","Package":"woodpecker/internal/handler","Test":"TestSwaggerPathsUnderAPIPrefix","Elapsed":0}
> ```
>
> 处置结论：**不为它开白名单口子**（否则违背 §EXIT-03 唯一白名单硬指标），而是按 P4 在 PG job 先跑 `swag init` 让它真跑。若 D4 前 `swag init` 在 `postgres` job 遇到额外网络/耗时阻碍，须由 Arc + 测试负责人书面记录临时风险与截止日（最晚 D4 M1 封板前消除），不得静默放行。

### 3.3 `DEV0` 全仓 `Skip`/`Skipf` 调用点全量审计（共 10 处、9 个文件）

> 复核命令：`grep -rnE '\.Skip(f|Now)?\(' --include='*.go' .`（在 `DEV0` 干净副本实测 `Found 10 total occurrences across 9 files`）。下表解释为什么合法 PG 环境下只有 1 个顶层测试应跳过。

| # | 文件:行 | 所属函数 / 顶层测试 | 跳过触发条件 | 满足 P1–P4 的真 PG 下是否跳过 |
|---|---|---|---|---|
| 1 | `internal/database/migrate_it_test.go:39` | `scratchDSN`（被 8 处顶层测试与 1 处子测试调用） | `TEST_DSN == ""` | 否（P1） |
| 2 | `internal/database/migrate_it_test.go:43` | `scratchDSN` | `url.Parse` 出错或 `u.Scheme == ""` | 否（P1；注意纯库名字符串也会触发） |
| 3 | `internal/rag/fetch_test.go:238` | `TestFetchLocalDirSkipsSymlinks` | `os.Symlink` 返回错误 | 否（P3 Linux） |
| 4 | `internal/rag/fetch_git_http_test.go:86` | `newGitSmartHTTP`（顶层调用者 `TestFetchGitHTTPCloneSkipsSymlink`） | `exec.LookPath("git")` 失败 | 否（P2 有 `git`） |
| 5 | `internal/testdb/schema_parity_test.go:19` | `TestSQLiteSchemaCoversModels` | `db.Name() != "sqlite"`（即 PG 连接） | **是——唯一白名单成员** |
| 6 | `internal/testdb/comments_it_test.go:16` | `TestPostgresSchemaCommentsComplete` | `db.Name() != "postgres"`（即 SQLite） | 否（PG 下必须 `pass`，若 skip 说明连错库） |
| 7 | `internal/handler/api_prefix_test.go:114` | `TestSwaggerPathsUnderAPIPrefix` | `docs/swagger.json` 不存在 | **默认 `ci.yml` 下会跳过 → 按 P4 预生成 `swagger.json` 消除，不入白名单** |
| 8 | `internal/repo/eval_real_corpus_it_test.go:89` | `TestRealCorpusRetrievalEvalIT` | `testdata/real_corpus` 与 `md/` 均不可读 | 否（P3 快照在库） |
| 9 | `internal/repo/ingest_worker_it_test.go:173` | `TestFailStaleQueuedTasksProtectsRunningDocIT` | `isSQLiteDB(itDB)`（SQLite 专用跳过） | 否（PG 下必须 `pass`） |
| 10 | `internal/repo/vector_dimensions_it_test.go:67` | `TestEnsureHNSWIndexRunPG` | `isSQLiteDB(itDB)`（SQLite 专用跳过） | 否（PG 下必须 `pass`） |

### 3.4 守门负向验收（E-02 合入与 CI 必查）

- **管道退出码负向**：构造一个必失败的临时测试（或执行 `bash -c 'set -o pipefail; (echo ...; exit 1) | tee /tmp/x.json'` 等价形态与真实 `go test` 失败）验证：`go test -json | tee` 左侧失败时整个 CI step **非零退出**。
- **合成 NDJSON 负向样例（喂给守门脚本必须全部退出非 0）**：① `{"Action":"skip","Package":"woodpecker/internal/repo"}`（无 `Test`）；② `{"Action":"skip","Package":"woodpecker/internal/testdb","Test":"TestSQLiteSchemaCoversModels"}` 单独存在但同时再混入一条 `{"Action":"skip","Package":"woodpecker/internal/database","Test":"TestMigrateAcceptsLegacyChecksums/51df58632a1a"}`；③ 仅子测试 skip `{"Action":"skip","Package":"p","Test":"TestA/sub"}` 而顶层 `TestA` `pass`；④ 空 skip 集（没有任何 `TestSQLiteSchemaCoversModels` skip，疑似跑成 SQLite）。
- **共享 PG 库权限前置（运维交接卡须写明）**：`scratchDSN` 需在该库执行 `CREATE SCHEMA` / `DROP SCHEMA ... CASCADE`，`testdb.openPostgres` 启动执行 `CREATE EXTENSION IF NOT EXISTS vector` / `pg_trgm`。为避免非 superuser 角色权限不足，**Ops 建测试库时用 superuser 预先执行 `CREATE EXTENSION vector; CREATE EXTENSION pg_trgm;`**（扩展已存在时 `IF NOT EXISTS` 仅发 NOTICE 不再要 superuser 权限），并将测试 DB owner 赋给测试角色（或授予该库 `CREATE` 权限），同时保证 `search_path` 可解析 `public` 下的向量/扩展类型（`scratchDSN` 已拼 `search_path=<tmp_schema>,public`）。

---

## 4. 缺陷 P0–P2 分级、SLA 与治理模板（严格对齐 §6.4）

> 当前无生产环境，定级依据是**“若按候选版交付/部署将造成的影响”与“是否破坏本轮共享验证基线”**，不因无线上用户而降低安全/数据问题等级。P3（注释拼写、风格、内部历史 `md/` 注释引用、前端视觉细节）按 §6.4 转每周 refinement / R2+ 标签，不阻塞本轮准出（前端问题贴 `area/web` + `R2+` 移交，不进 R1 分支）。

### 4.1 分级定义与 SLA 总表

| 级别 | 定级标准（满足任一即定该级）与项目实例 | 响应与分诊 SLA | 修复 / 止损目标 | 合并与里程碑准出规则 |
|---|---|---|---|---|
| **P0（阻断/灾难）** | ① 明文凭据/密钥/Token 泄露（如模型 API Key 明文出现在响应/审计/日志）；② 跨租户越权读改私有知识或模型凭据；③ SSRF 可触达云元数据 `169.254.169.254` 或未授权内网核心服务（含代理/重定向绕过）；④ 误清/不可逆损坏非预期数据（如非 `_test` 库被 `TRUNCATE`、迁移把库写坏）；⑤ 权限或最后管理员保护失效（`USER_003` 被绕过）；⑥ 候选版完全无法构建或空库无法迁移启动；⑦ 默认无备份升级路径直接暴露不可逆风险 | **工作时间 ≤30 分钟**认领响应；立即在看板/Issue 标 `priority/P0` 并在群内/PMO 频道@负责人 | 立即暂停相关模块非修复合并；**1 个工作日内**给出修复 + 回归测试，或回退到最近绿色基线消除影响 | 禁止带病合并/准出；只放行指向该 P0 的修复 PR 与必要测试。**任何里程碑准出均要求已知 P0 = 0** |
| **P1（严重/主链路或数据一致性）** | ① 文件/Git/URL 主摄取链路失败；② 混合检索核心 SQL（HNSW/pg_trgm/RRF）/rerank 过滤错误致主功能不可用；③ 任务假 `queued` 无法重试、僵尸双写、旧 `gen_version` 覆盖新答案或删除文档复活；④ SSE 在线异常无终态（EOF 无 `done`/`error`）致客户端永久卡住；⑤ 升级迁移失败、校验和误判拒绝合法升级、`schema_0005` 清洗破坏数据；⑥ 备份恢复后数据丢失或原 `ENCRYPTION_KEY` 下密文不可解密；⑦ 可信代理/Token scope/OIDC/私有模型隔离等安全边界在特定条件下被绕过；⑧ 必测黑盒 `AC` 或故障 `REL` 场景稳定失败 | **当日分诊完成**（最迟下一工作日站会前给结论），指定**唯一负责人** | **2 个工作日内**完成修复与回归；影响 M2/M3 里程碑时当天由 PMO 重排非阻断工作让路 | M2（D9）：核心主链路/安全/数据 P1 = 0，其余未关 P1 **≤3 且全部有合入中的修复 PR**；M3（D11 18:00 功能冻结）与 M4 最终准出：**P1 = 0**（非安全/数据/迁移/权限/主链路的极特殊例外须 `Pdm+Arc+Qa负责人` 三方书面签字 + 可验证规避方案 + 写明 R2 修复日期，默认不批） |
| **P2（一般/有规避边界）** | 非主路径边界参数报错不友好但有输入规避；低频异常提示文案不精确但状态正确；非阻断测试报告/脚本输出体验问题；局部文档表述歧义但未误导安全配置或数据操作；非安全边界内的 P2 级边界清理 | **1 个工作日内**分诊确认级别与影响面 | 优先在迭代缓冲内修；装不下时由 `Pdm + Arc` 书面确认移 R2，并排定负责人与目标迭代 | 不单独阻断 RC，但必须 **100% 建卡**，并在 `EXIT-10` 清单与 Release Notes「已知问题」中写明现象、影响与规避方法 |
| **P3（轻微/范围外，参照）** | 注释拼写、内部 `md/` 注释残留、代码风格、不影响使用的日志润色、前端视觉/交互细节 | 每周 backlog refinement 处理 | 转 R2/R3 或随相关文件小改（不扩大 diff） | 不阻塞准出；前端贴 `area/web` + `R2+` |

### 4.2 跨级纪律、共享环境护栏与 Flaky 治理

1. **共享测试环境基线保护**：任何导致共享环境不可用 **超过 30 分钟**的故障（如迁移校验和写坏、误清共享库），由 PMO 立即指定环境负责人按最近快照/一键重建说明恢复；若为代码缺陷导致，修复合入前**暂停向 `dev` 合并其他会触发自动迁移或冲突变更的 PR**；恢复后由 **Qa 先跑核心冒烟**（`readyz` + 登录改密后状态 + 上传检索 + SSE 问答最小冒烟）确认基线恢复，再恢复并发开发。
2. **修复证据纪律（关单必要条件）**：每个缺陷修复 PR 必须链接**至少一条“修复前在基线 commit 失败、修复后通过”的证据**（具体命令 + 失败/通过输出片段，或两次 CI run URL 对比；纯 CI/部署脚本修复用修复前失败 run 与修复后成功 run），以及新增/更新回归测试的文件与函数位置。禁止以“本地跑了一下好了”关单；安全/数据修复默认必须有回归测试进库（DoD §6.1.4）。
3. **Flaky 零容忍掩盖**：CI、PG `-count`、`-race`、E2E 或故障脚本出现非代码改动引起的失败时，**必须建 flake issue**（标签 `type/bug` + `area/flaky`，关联 `flaky` 跟踪清单）并附**至少两次失败/通过与通过的完整对照日志**（时间戳、commit SHA、run URL、失败签名）；**禁止在 workflow 中新增测试自动重跑（retry/rerun）步骤掩盖抖动后判绿**；`EXIT-02` 的连续 3 次完整运行不允许靠 rerun 洗白。
4. **隔离（quarantine）审批**：只允许非 P0 安全/数据路径的测试临时隔离；必须经**测试负责人 + 架构师书面批准**（Issue 内显式回复记录），写明原因、负责人与到期日（**≤2 个工作日**）；到期未修自动恢复执行并计入门禁失败。准出时未到期批准的隔离数必须为 0（`EXIT-10`）。
5. **里程碑超期升级**：超期未闭环的 P0/P1 在每日站会**第一项点名**，由 PMO 当天升级给 `Arc`/`Pdm` 协调资源或执行回退最近绿色提交。

### 4.3 缺陷台账字段规范与单卡模板

- **看板载体与标签**：优先 GitHub Milestone `R1` + Issues（最终以 PMO D1 回填的真实看板 URL 为准；未回填前本策略不虚构 URL）。标签组合：`iter-1`、`type/bug`（flake 追加 `area/flaky`）、`priority/P0|P1|P2|P3`、`area/auth|ingest|search|chat|worker|db|ci|deploy|docs`（可附 `area/flaky`）、`owner/<角色>`。
- **必填字段核对清单**（台账视图须可直接筛选 P0/P1 超期与统计 SLA 达成率）：
  唯一编号（GitHub Issue # 或内部索引 `BUG-R1-<NNN>` 双向互链）、优先级、状态（`Open → Triaged → In Fix(PR) → Verify(QA) → Closed` / `Deferred-R2` / `Duplicate`）、发现环境（L1 CI job 名 / L2 共享环境 project 名 / L3 冷启动目录）、二进制版本或镜像 digest、commit SHA、最小复现命令或自动化用例名、期望 vs 实际、HTTP `request_id` 与关键脱敏日志（附归档链接）、影响范围、唯一负责人、发现时间、首次响应时间、分诊完成时间、SLA 修复截止日、修复 PR、回归测试位置、修复前失败/修复后通过证据链接、关单验证人（Qa）与关单时间。
- **Issue 正文模板（复制即用）**：

```markdown
### 缺陷元数据
- 编号 / 优先级：BUG-R1-<NNN> / P<0|1|2>（标签已同步 `priority/P*`）
- 关联任务 / AC / REL：<如 B-04 / AC-09；非任务缺陷填 `hotfix`>
- 发现环境：<L1 CI job 名 或 L2 COMPOSE_PROJECT_NAME；L2 写拓扑 A/B>
- 代码基线：commit SHA = `<完整 40 位 SHA>`；二进制构建时间/镜像 digest = `<值或 N/A（源码 go build）>`
- 唯一负责人：<姓名/账号>；发现时间：<ISO8601+08:00>；SLA 截止：<按 §4.1 推算时间>

### 最小复现（黑盒命令或用例，可一键重放）
- 复现步骤 / 命令 / 用例名：`<pytest 不适用——写 unittest 方法路径或 curl/python 脚本路径及参数；不含明文密钥>`
- 触发频率：<必现 N/N 或偶现 k/n，附失败 run 列表>

### 期望结果 vs 实际结果
- 期望：<精确到 HTTP 状态、`code`、SSE 帧序列、DB/任务终态>
- 实际：<实际观测值；若有悬空引用/永久 processing/非零退出码等写明>

### 诊断证据（脱敏，不含完整 Token/密码/userinfo/真实 Key）
- `request_id`：`<响应体或 X-Request-Id 值>`；时间窗：<起止时间>
- 关键日志 / 响应摘录（<=30 行，长正文截断）：
  <粘贴脱敏片段或归档文件链接>
- DB 状态快照（只读 SELECT 计数/状态，不在共享库跑 TRUNCATE）：<可选>

### 影响范围与准出判定
- 影响链路 / 是否核心主链路·安全·数据·迁移·权限：<说明，决定 P1 是否属于 M2 硬清零范围>
- 是否导致共享环境不可用及持续时长：<分钟数；>30min 触发 §4.2 共享环境保护>

### 闭环与回归证据（关单前必填）
- 分诊结论与时间：<YYYY-MM-DD HH:mm>
- 修复 PR：<PR 链接，绑定 head SHA>
- 回归测试位置：`<文件路径>::<Test 函数或 Python 方法名>`
- 红→绿证据：<修复前在基线 SHA 失败的 run/命令输出链接> + <修复后通过的 run/命令输出链接>
- 复测结论（Qa 填写）：<验证环境、commit、轮次（如 `-count=2` 或 E2E 3 轮中的轮次）与结论>
```

---

## 5. 契约核对差异预警与本轮实测基线记录（供 Arc/Be/PMO 对齐）

### 5.1 代码事实与计划文字不一致项（测试断言一律以代码事实 + 签署结论为准）

| # | 计划文字表述 | `DEV0` 代码实证（文件:行） | 测试执行口径与后续动作 |
|---|---|---|---|
| 1 | 首登强制改密码写为 `AUTH_007`（§4.2 E-04、§6.2 AC-01） | `internal/httpx/errcode.go:20–21` 定义 `CodeAuthMustChangePassword = "AUTH_0" + "7"`，**实际值为 `AUTH_07`**，HTTP **403**（`:83`）；`internal/middleware/auth.go:142` 返回 403 `AUTH_07` | **黑盒断言写 `code == "AUTH_07"`、HTTP 403**。建议 PMO/Arc 修订计划文案，避免他人按 `AUTH_007` 误写断言 |
| 2 | 计划称合法 PG 下唯一跳过是 `TestSQLiteSchemaCoversModels` | `TestSwaggerPathsUnderAPIPrefix`（`api_prefix_test.go:114`）在 `docs/swagger.json` 缺失时 `t.Skipf`，而 `ci.yml` `postgres` job 不生成它（本次已实测复现 skip JSON） | 按 §3.2 P4 在 `postgres` job 先 `swag init` 再跑 `go test`，不扩白名单 |
| 3 | 要求“被测 HTTP 端口绑定宿主机 `127.0.0.1`” | `cmd/server/main.go:408`：`srv.Addr = fmt.Sprintf(":%d", cfg.Port)`（绑定全部网卡 `:PORT`），`config.go` **无 `APP_HOST`/监听地址环境变量** | 拓扑 A（宿主机二进制）只能靠安全组 + 宿主机防火墙限制公网入方向，不能靠环境变量绑回环；拓扑 B（Docker `ports: "127.0.0.1:<port>:8080"`）才能由端口映射保证回环绑定。E-01 报告已列为强制核查项 |
| 4 | URL 接入 `DOC_003` 描述地址不可达/SSRF | `internal/service/document.go:269–273,312–315`：URL 含 userinfo 或 `checkFetchTarget` 被 `netguard` 拒绝时返回 `CodeValidation`（**HTTP 422 `VALIDATION_FAILED`**，message 为“地址不允许访问：…”）；`DOC_003` 仅出现在仓库凭证/可达性相关路径 | URL 默认拒绝、元数据拒绝、userinfo 拒绝断言 **HTTP 422 且 `code == "VALIDATION_FAILED"`**；不硬断言文案全等（只做关键字脱敏检查） |
| 5 | E-04 计划摘要写“子进程启动检查、`AUTH_007`、‘web’ bootstrap”与共享 `API_E2E_BASE_URL` 单地址混跑 | `server` 启动自动迁移、env/web 引导仅空库触发、Ask/Regenerate/Continue 各有 10 req/min 固定窗口限流（`UserKey` 按 `u:<user_id>` 计）、`public` 认证端点 IP 限流默认 `PUBLIC_RATE_LIMIT_PER_MIN=60`、账号连续错密 5 次锁 10 分钟 `AUTH_002` | E-04 采用自管理隔离实例组（每个破坏性用例独立临时 `_test` DB、独立 Redis DB/代理、独立临时端口与 uploads 目录）；改密类用例**绝不修改交接卡共享管理员口令**；提问用户按方法隔离防 10/min 限流误伤；详见 E-04 清单 §1–§2 |
| 6 | `/admin/platform/*` 常被口头统称“管理员接口” | `router_routes.go:284,289–325`：`/admin/platform`（用户、模型服务、模型条目）挂 `RequireTenantAdmin()`（仅 `role=2` `tenant_admin`）；`/admin/system` 写接口挂 `RequireSysAdmin()`（仅 `role=1` `sysadmin`）；建 KB `POST /kbs` 挂 `middleware.Admin()`（sysadmin/tenant_admin 均可） | E-04 建模型服务/条目、建测试用户用 **`tenant_admin`** token；改 `feature-flags`/`settings`/`exclusion_rules` 用 **`sysadmin`** token；跨角色负向断言验证 `403 FORBIDDEN` |

### 5.2 编制期间本沙箱真实执行记录（未伪造 PG/Docker 结果）

- **执行位置**：干净导出副本 `/tmp/wp-dev0`（`git fetch --no-tags origin 748218cb...` 后 `git archive FETCH_HEAD` 解出，未改动主工作区分支与文件）；工具链 `go version go1.27.0 linux/amd64`、`python3`、`git` 存在。
- **已实测通过（SQLite / 编译层，非真 PG）**：
  - `go build ./...` → 退出码 **0**（2026-12-25 23:44:38 → 23:45:06）。
  - `go test -tags=integration -p 1 -count=1 ./...`（默认临时 SQLite）→ 退出码 **0**（2026-12-25 23:45:13 → 23:48:42，耗时约 3m29s；`ok` 包行数 **29**，`FAIL` 行数 **0**；完整日志留存于本沙箱 `/tmp/wp-dev0-sqlite-it.log`）。
  - `TestSwaggerPathsUnderAPIPrefix` 在缺少 `docs/swagger.json` 时的 `-json` skip 输出已在 §3.2 原样摘录。
- **本沙箱不能执行项（明确未执行，不宣称通过）**：本沙箱无 `docker`（`command not found`）、无 `psql`、无 `redis-server`；因此**真 PG17 集成测试、`-count=2` PG 稳定性、容器级故障演练、E-01 容器/环境启动实测均未在本沙箱执行**。E-01 环境独立验收因运维交接卡与环境尚未交付当前处于 **BLOCKED** 状态，详见 [r1-e01-env-acceptance-report.md](./r1-e01-env-acceptance-report.md)。

### 5.3 签署栏（实际评审确认后填写；当前仅列待签项，不预填签名或日期）

| 验收角色 | 验收重点 | 结论（通过 / 有条件通过 / 不通过） | 签署人 / 日期 / 依据链接 |
|---|---|---|---|
| 系统架构师（`Arc`） | 三层边界、skip 白名单与 P4 前置、fencing/错误码口径 | `<待 Arc 签署>` | `<待填>` |
| 运维工程师（`Ops`） | 环境隔离入口、L2 拓扑 A/B 参数与交接边界可执行性 | `<待 Ops 确认>` | `<待填>` |
| 项目经理（`Pmo`） | AC 配额（E-04=12 / B-01≥16 / 总=28）与主写人、M0 门禁记录 | `<待 Pmo 签署>` | `<待填>` |
