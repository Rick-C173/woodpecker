# E-02 D1–D2 测试库护栏、连接生命周期最小修复与 PG skip 守门说明（后端 A）

- 对应计划：`round-1-iteration-plan.md` §10.1 后端开发工程师 A 第 1 项、§4.2 `E-02`。
- 分支与基线：分支 `feat/e02-testdb-guardrails` 最初基于 `origin/dev@748218cbf93268b49878db714be52533218a5ef7`（仓内自带 bundle head `13a2d08` 未误用）。
  - **上游合入动态（2026-12-26 12:50 CST 核实）**：本文前 5 个提交（`ac7bd59`..`0e53f74`）已被推送到远端并通过 `7beb66e` 合入 `origin/dev`；此后 `origin/dev` 继续推进至 `e4ff1d8`（含其他团队分支与归档文档），`main` 推进至 `ce4dc4f`。
  - **本轮缺陷修复提交**：`0b26af9`（metrics 红测）、`338ac7c`（testdb 红测）、`4697049`（metrics 修复）、`71ef1ea`（testdb 修复）、`8551a66`（E-02 文档修复闭环）直接叠在已进 `origin/dev` 的 `0e53f74` 上；自 `0e53f74` 以来上游未改动 `internal/testdb`、`internal/metrics` 或本文档，故补丁可干净打到最新 `origin/dev`（`e4ff1d8`）上。PR 目标分支仍为 `dev`。
- **目标 PR**：Draft，**base 选 `dev`**，head `feat/e02-testdb-guardrails`。当前环境无 GitHub 登录/推送凭据（`gh auth status` 未登录），因此未推送远端、未在 GitHub 创建 PR；代码与文档已按小步提交保留在本地分支，并导出补丁与 git bundle（见交付说明）。
- 变更边界：**零 `web/` 改动**，不改 `ci.yml`/`e2e.yml`（避免与 G-04 的 `ci.yml` Draft 冲突），不改 `Makefile`/`README.md`，不修改任何既有测试断言或跳过既有测试。

---

## 1. 本次 D1–D2 完成范围 vs E-02 D4 收尾项（防止把 Draft 说成 E-02 全量完成）

### 1.1 本次已完成（对应 §10.1 “`_test` 库名拦截与连接清理 + 最小修改 + skip 守门说明”）

1. **PG 打开/迁移前 DSN 库名硬拦截**（`internal/testdb/open.go` `openPostgres` 首行）：
   - 用 `pgx.ParseConfig` 解析并解码 DSN 数据库名（支持 `postgres://`/`postgresql://` URL、百分号编码如 `%5F`、以及 `key=value` keyword DSN），库名不含字面 `_test` 即返回 `ErrUnsafeTestDatabase` 包装错误，**绝不发起 TCP 拨号或执行迁移**。
   - 不是对整个 DSN 字符串做 `strings.Contains(dsn, "_test")`：查询参数里写 `application_name=it_test` 不能掩盖 `.../woodpecker`；URL 编码 `.../woodpecker%5Ftest`（原始字符串无字面 `_test`）解码后是合法测试库，必须放行（均有单测覆盖）。
2. **PG `TruncateAll` 清表前硬拦截**（`internal/testdb/truncate.go`）：
   - 对任何非 SQLite `*gorm.DB`，先 `SELECT current_database()` 取**实际连接的数据库名**（即使调用方绕过 `OpenT` 自行 `database.Open` 传入连接，也无法误清非测试库），不含 `_test` 直接返回错误，且发生在 `pg_cancel_backend` 取消 CIC 与 `TRUNCATE` 之前。
3. **临时豁免开关**：
   - 仅环境变量 `TESTDB_ALLOW_NON_TEST_DB=1`（精确等于字符串 `"1"`，`"true"`/`"yes"` 不放行）可临时豁免；CI 与 Makefile **默认不设置**，本分支也未在任何 workflow/Makefile 中设置它。
4. **PG 连接池生命周期治理**（`internal/testdb/open.go`）：
   - `OpenT` PG 分支每次仍返回独立 `*gorm.DB`（保持既有调用语义、不共享可变池），同时注册 `t.Cleanup` 关闭底层 `*sql.DB`；`t.Cleanup` LIFO 保证用例内后注册的 HTTP server / worker 停止钩子先于关池执行。
   - `Open()` PG 分支原返回空 `func(){}`，现返回关闭底层 `*sql.DB` 的真实 `cleanup`（供 `internal/repo` `TestMain` 在 `m.Run()` 后调用）。
   - `openPostgres` 在 `PingContext` 或迁移失败时也会主动 `Close` 已建立的池，消除错误路径泄漏。
5. **按 DSN 进程内迁移一次**（`internal/testdb/open.go`）：
   - `sync.Map`（key 为 DSN 字符串）存 `struct{ once sync.Once; err error }`，`once.Do` 内执行 `database.Migrate(dsn)` 并缓存错误。并发首次打开同一 DSN 只跑一个迁移，其它 goroutine 在 `once.Do` 阻塞等待并共享结果（内存可见性由 `sync.Once` 保证）。
   - `database.Migrate` 内部的库级 `pg_advisory_xact_lock` 不变，跨进程/跨 DSN 仍安全。

### 1.2 E-02 `-count=2` 缺陷追加修复（本轮后续指令已完成）与 D4 收尾边界

- 后续按专项指令追加修复了上一轮全量 PG `-count=2` 暴露的两个基线缺陷 **`DEF-E02-01`**（`metrics` 全局计数器跨轮污染）与 **`DEF-E02-02`**（`TruncateAll` 与并发索引 DDL 撞 `40P01`），均坚持“先写失败复现、再最小修复”，**不改检索语义、不改生产指标语义**（见 §4.2、§4.3）。修复后本机 PG17 官方原命令 `go test -tags=integration -p 1 -count=2 ./...` 与 `-count=1 ./...` 全部通过，`-count=2` 连跑两轮全量均绿（见 §4.4）。
- 仍留在 E-02 D4（12-31 12:00）最终合入前完成的非代码阻塞项：
  - `scripts/check_pg_test_skips.py` 正式入库（本文件 §6 附已实测参考实现）并在 G-04 版 `ci.yml` 的 `postgres` job 接入（含 `swag init`、包预过滤、`pipefail` 和 GitHub Actions 负向失败 run URL 证据）。
  - `Makefile` 新增 `integration-pg`（非空且含 `_test` 校验 + `-tags=integration -p 1 -count=1` + skip 守门）与 `api-e2e`（依赖 E-04 的 `tests/apie2e` 命令冻结）；同步更新 Makefile 帮助与 README 开发命令说明。
  - 在 GitHub `postgres` CI 与 E-01 共享 PG17 上由 QA 复核签署 `-count=2` 对拍报告（本机结果见 §4，不冒充远端 CI URL）。

---

## 2. 新增单测清单与构建标签设计

所有新测试在旧代码上**编译通过并以断言失败（`--- FAIL`）红灯**，不是靠“引用新符号导致编译失败”伪造红测。

| 文件 | 构建标签 | 新增顶层测试 | 覆盖点 | 在无 PG 的 backend job 是否实际执行 |
|---|---|---|---|---|
| `internal/testdb/guard_truncate_test.go` | 无（默认即跑） | `TestTruncateAllPostgresDatabaseGuard` | 用内存 `database/sql` driver 模拟 `current_database()`，直接驱动 GORM Postgres `TruncateAll`：`woodpecker`/`woodpeckertest`/空库名拒绝且无 `TRUNCATE`；`woodpecker_test`/`woodpecker_test_r1`/`it_test_shard_2` 正常 `TRUNCATE`；豁免值 `"1"` 放行而 `"true"` 拒绝 | 执行（不 skip） |
| `internal/testdb/open_guard_it_test.go` | `integration` | `TestOpenDSNGuardBeforeConnect` | `Open()` 对 URL 共享库、查询参数含 `_test` 干扰、keyword DSN、URL 编码非测试名拒绝且错误不含 `dial tcp`；`woodpecker_test`、`woodpecker_test_r1`、编码 `woodpecker%5Ftest`、keyword `_test` 放行到达拨号错误；`TESTDB_ALLOW_NON_TEST_DB=1` 豁免 | 执行（`127.0.0.1:1` 无需外部 PG，不 skip） |
| 同上 | `integration` | `TestOpenPostgresDSNGuardBeforeConnect` | 直接调用 `openPostgres` 确认在拨号/迁移前拦截 | 执行（不 skip） |
| `internal/testdb/open_pg_it_test.go` | `integration` | `TestOpenTClosesPostgresPool` | 连续 3 轮子测试 `OpenT`：子测试结束（Cleanup 已执行）后 `Ping` 必须报 `database is closed`、`OpenConnections==0`、`pg_stat_activity` 对应后端 PID 退出、库内其它连接数回落到基线 | 仅 `TEST_DSN` 非空时执行（PG CI 必跑不 skip；与既有 `migrate_it_test.go` 同约定，无 `TEST_DSN` 时跳过） |
| 同上 | `integration` | `TestOpenPostgresMigratesOncePerDSN` | 用唯一 `application_name` 构造本进程未见 DSN key（保证 `-count=2/3` 重跑互不污染）：首次 `openPostgres` 日志含 `数据库迁移完成`，第二次同 DSN 打开日志不再含该条且两池均可用 | 同上 |
| 同上 | `integration` | `TestOpenPostgresConcurrentOpenMigratesOnce` | 8 路 goroutine 并发首次打开同一新 DSN：全部成功且 `数据库迁移完成` 日志**恰好 1 次** | 同上 |

> PG skip 守门关系说明：后三个真库生命周期用例仅在 `TEST_DSN == ""`（SQLite 集成路径）时 `t.Skip`。在 E-02 `postgres` CI（配置合法 URL `TEST_DSN`）下它们**全部实际运行并 pass**（下文实测已验证），因此不违反 PG CI 唯一白名单 `TestSQLiteSchemaCoversModels`。本次 D1–D2 在任何验收运行中都未通过跳过新测试来转绿。

---

## 3. 红 → 绿证据（可在 git 提交历史上直接复现）

### 3.1 提交顺序

- 基线：`origin/dev` = `748218cbf93268b49878db714be52533218a5ef7`
- Commit 1（仅 3 个新测试文件）：`ac7bd5970a1c0d6364a0c067199ae6a110f12285`（`test(testdb): 新增测试库护栏与连接生命周期回归测试（E-02）`）
- Commit 2（最小实现，仅 3 个生产文件：`guard.go` 新增、`open.go` 与 `truncate.go` 修改）：`f1eb3f463091d0c335da4286ccde834667f0284d`（`fix(testdb): E-02 拦截非 _test 库并关闭连接池、按 DSN 迁移一次`）

审查者无需手工挑文件即可复现红灯（只要求一个库名含 `_test` 的空 PG 库）：

```bash
git worktree add --detach /tmp/wp-e02-c1 ac7bd5970a1c0d6364a0c067199ae6a110f12285
cd /tmp/wp-e02-c1
export TEST_DSN='postgres://woodpecker:woodpecker@127.0.0.1:5432/woodpecker_e02_c1_test?sslmode=disable'
go test -tags=integration -count=1 \
  -run '^(TestTruncateAllPostgresDatabaseGuard|TestOpenDSNGuardBeforeConnect|TestOpenPostgresDSNGuardBeforeConnect|TestOpenTClosesPostgresPool|TestOpenPostgresMigratesOncePerDSN|TestOpenPostgresConcurrentOpenMigratesOnce)$' \
  -v ./internal/testdb
# 预期退出码 1（6 个顶层测试全部 FAIL）；用完执行：
# cd - && git worktree remove /tmp/wp-e02-c1
```

### 3.2 红灯实测（在 Commit 1 `ac7bd59` 的独立干净 worktree 上执行，退出码 = **1**）

真库 DSN 指向全新空库 `woodpecker_e02_c1_test`（DSN 本身含 `_test`，不是被豁免绕过），关键失败原文：

- `TestTruncateAllPostgresDatabaseGuard`（`--- FAIL`）：4 个应拒绝子用例全部报 `An error is expected but got nil.` / `非 _test 库必须拒绝清表`——旧代码对 `woodpecker` 实际执行了 `TRUNCATE` 且返回 `nil`。
- `TestOpenDSNGuardBeforeConnect`（`--- FAIL`）与 `TestOpenPostgresDSNGuardBeforeConnect`（`--- FAIL`）：期望护栏错误却得到 `"failed to connect to ... dial tcp 127.0.0.1:1: connect: connection refused"`（`does not contain "测试库数据库名"`）——旧代码未做库名检查就直接拨号，若连上真实共享库就会直接迁移。
- `TestOpenTClosesPostgresPool`（`--- FAIL`）：三轮子测试结束后 `Ping` 仍返回 `nil`（池未关闭）、`pg_stat_activity` 后端未退出，实测库内连接数线性累积：
  ```text
  open_pg_it_test.go:76: round_0 结束后库内其它连接数: before=0 after=1
  open_pg_it_test.go:76: round_1 结束后库内其它连接数: before=0 after=2
  open_pg_it_test.go:76: round_2 结束后库内其它连接数: before=0 after=3
  Messages: 3 轮 OpenT 结束后连接数应回落到基线 0，实测 3
  ```
  单轮子测试 `round_0_cleanup_check`、`round_1_cleanup_check`、`round_2_cleanup_check` 均 `--- FAIL`。
- `TestOpenPostgresMigratesOncePerDSN`（`--- FAIL`）：第二次 `openPostgres` 日志再次出现 `level=INFO msg=数据库迁移完成`（`should not contain "数据库迁移完成"` / `同一 DSN 第二次打开不得重复执行迁移`）。
- `TestOpenPostgresConcurrentOpenMigratesOnce`（`--- FAIL`）：8 路并发首次打开日志出现 8 次 `数据库迁移完成` 而非 1 次（`8 路并发首次打开同一 DSN 应只执行一次迁移` / `Not equal`）。

### 3.3 绿灯实测（修复后代码，全部未跳过新增测试）

| 验证命令（均在仓库根目录） | 环境 | 结果 |
|---|---|---|
| `go test -count=1 -v ./internal/testdb`（无 tag） | 本机，不连 PG | PASS（`rc=0`），新增无 tag 护栏测试全过 |
| `go test -tags=integration -count=1 ./internal/testdb` | `TEST_DSN` 未设（SQLite） | PASS（`rc=0`）；`open_guard` 两组单测实际执行通过 |
| 6 个新增测试精确 `-run`：`TEST_DSN=...woodpecker_test... go test -tags=integration -count=2 -run '<上节正则>' -v ./internal/testdb` | 本机 PG17.12 | **PASS（`rc=0`）**，`-count=2` 两轮 6 个顶层测试共 12 次全部通过 |
| 同一 6 测试加 `-race`：`CGO_ENABLED=1 TEST_DSN=... go test -race -tags=integration -count=1 -v -run '<上节正则>' ./internal/testdb` | 本机 PG17.12，gcc 14.2 | **PASS（`rc=0`）**，`--- PASS` 全部 6 个，无任何 `DATA RACE` |
| 临时一次性手工验证（运行后即删临时文件，不进提交）：对真实非测试库 `woodpecker` 建 `guard_canary` 哨兵行，先调 `Open()`（`TEST_DSN` 指 `woodpecker`），再用独立 `database.Open` 句柄调 `TruncateAll` | 本机 PG17.12，真实库 `woodpecker` | PASS（`0.03s`）：两者均报 `测试库数据库名必须包含 _test（当前库名 "woodpecker" ...）`；`woodpecker` 中 `applied_migrations` **未创建**（证明未执行迁移）；`guard_canary` 计数仍为 1（数据未清） |

---

## 4. 全量真 PG 回归、`-count=2` 缺陷修复闭环与最终验收（本机 PG17.12，非 GitHub runner）

环境：PostgreSQL `17.12`（Debian `17.12-0+deb13u1`）、pgvector `0.8.0`、pg_trgm `1.6`、`max_connections=100`、`deadlock_timeout=1s`；`TEST_DSN=postgres://.../woodpecker_test?sslmode=disable`（含 `_test`）。全量测试前执行 CI 同版本 `swag init -g cmd/server/main.go -o docs --parseInternal`（v1.16.6；`git diff --exit-code -- docs/docs.go` 为 0，`docs/swagger.json` 被 gitignore）。连接峰值通过连接另一个库 `postgres` 执行 `psql -d postgres` 每 0.5s 读取 `pg_stat_database.numbackends`（采样器自身不计入 `woodpecker_test`）。

### 4.1 E-02 初版护栏的全量 `-count=1` 结果（提交 `f1eb3f4`）

初版护栏代码（`f1eb3f4`）在 29 个含测试包的全量 PG `-count=1` 下已全绿：29/29 包 pass、604 个顶层测试 pass / 0 fail / 1 skip（唯一 skip 为白名单 `TestSQLiteSchemaCoversModels`），连接峰值 5、结束 0，非 `database` 包迁移日志从基线 30 次降至 7 次（各 1 次），参考 skip 守门脚本 `ok: true`。

但同一提交下全量 `-count=2` 暴露了 3 个顶层测试失败（2 个在 `metrics`、1 个在 `repo` 的 `TestEnsureHNSWIndexRunPG` `40P01`）；经在未改动的 `origin/dev@748218c` 独立 worktree 对照复现，确认全部来自基线已有缺陷（后编号 `DEF-E02-01`、`DEF-E02-02`），随后在本轮追加修复如下。

### 4.2 两个缺陷的“先复现、后最小修复”闭环

#### DEF-E02-01（P2）metrics 跨轮全局计数污染 —— 测试隔离修复（不动 `metrics.go`）

- **红灯复现（先于修复）**：
  - 基线/初版代码直接跑 `go test -count=2 -v ./internal/metrics`：`rc=1`，`TestMiddlewareCountsRequests`（`Max difference between 2 and 4 allowed is 0, but difference was -2` 等）与 `TestHelpers`（期望 1 实测 2）失败。
  - 新增确定性复现测试 `TestMetricsCasesAreIsolatedAcrossRuns`（`internal/metrics/metrics_isolation_test.go`）：在同一进程内连续两轮调用现有 3 个测试函数，**不加 `-count=2`** 也能稳定复现第二轮 `2 vs 4`、`1 vs 2` 失败。测试提交 commit **`0b26af9e37a17fd65b1c64a11cdde2fc0e198a92`**，并连同 DEF-E02-02 红测在干净提交 `338ac7c` 的独立 worktree 复验全部 `rc=1`（见 `evidence/red-c5-*.log`）。
- **根因补充发现**：原 `TestHandler` 还隐性依赖排在它前面的测试残留 HTTP 样本——Prometheus 空 MetricVec 不导出指标族，且 `Middleware` 在 `c.Next()` 后才计数，若用例前清空状态而不自己发请求，抓取 `/metrics` 会缺少 `http_requests_total` / `http_request_duration_seconds` 指标族（原代码在 `-shuffle=on` 先跑 `TestHandler` 时也会暴露该顺序依赖）。
- **最小修复（commit `469704969cd5518e5675b6f8c13101ff5c356b72`）**：
  - **仅改 `internal/metrics/metrics_test.go`**，**`internal/metrics/metrics.go` 零 diff**（生产指标名、标签、Registry、Middleware/Handler 行为完全不变）。
  - 新增 `isolateMetricsTest(t)`：在用例开始前及 `t.Cleanup` 调用 `httpRequestsTotal.Reset()`、`httpRequestDuration.Reset()`、`stageDuration.Reset()`、`stageFailuresTotal.Reset()`、`asynqQueueTasks.Reset()` 和 `httpInFlight.Set(0)`——Prometheus `MetricVec.Reset()` 只清空子序列不解除 `DefaultRegisterer` 注册，完全符合“重置隔离”方案。`llmFirstToken` 用例只断言指标族存在（族数恒为 1），不依赖跨轮观察次数。
  - 3 个现有用例首行调用该隔离函数；`TestHandler` 在抓 `/metrics` 前先自己向 `/api/v1/ping` 发一次请求产生 HTTP 样本，消除对前序用例的顺序依赖。
- **修复后验证**：`internal/metrics` 在 `-count=1`、`-count=2`、`-count=5 -shuffle=on`、`-race -count=2` 下全部通过，lint 0 issues。

#### DEF-E02-02（P1）TRUNCATE 与并发索引 DDL 死锁 `40P01` —— testdb 清表恢复修复（不改检索语义）

- **根因证据（PG 17.12 锁行为探针 + 服务端 deadlock DETAIL）**：
  - PG17 `TRUNCATE t1, ..., t24` 按表顺序逐张申请 `AccessExclusiveLock`：当 `TRUNCATE` 阻塞在 `chunks` 时，已持有排在前面的 `api_tokens`、`audit_logs` 的 `AccessExclusiveLock`，并在 `chunks` 上等待后台 CIC 持有的 `ShareUpdateExclusiveLock`。
  - 后台 CIC 持锁期间继续访问/等待其他对象时形成“`TRUNCATE` 持 A 等 B、DDL 会话持 B 等 A”的锁环；先进入锁等待超过 `deadlock_timeout=1s` 的一方被 PostgreSQL 杀死并回滚当前事务（原失败日志耗时 `1000.761ms` 正是 1s 死锁检测超时）。
  - 原 `TruncateAll` 仅用 `pg_stat_activity` 轮询 `CREATE INDEX CONCURRENTLY%ON CHUNKS%` 存在 TOCTOU 窗口：检查返回 0 到 `TRUNCATE` 之间，新的 CIC 可启动；阻塞在进程内信号量 `hnswBuildSem` 上的后台 goroutine 检查时还没发 SQL；`DROP INDEX CONCURRENTLY`（`vector_index.go` 清理失效索引会执行）也不在匹配范围内。单次 `TRUNCATE` 失败原代码直接 `return` 错误给测试。
- **确定性失败复现（不靠抽奖）**：
  - 单元层（`internal/testdb/truncate_retry_unit_test.go`，默认 `go test` 无 tag 即跑）：用 fake driver 向 `TRUNCATE` 注入 `*pgconn.PgError{Code:"40P01"}`，要求“首次 40P01 重试一次成功且实际发出 2 次 TRUNCATE”、“持续 40P01 有界重试后仍报错并保留 `PgError`（次数 >1 且 ≤10）”、“非 40P01（如 42501 权限错）只执行 1 次绝不重试”。
  - 真 PG 层（`TestTruncateAllSurvivesConcurrentIndexLock`）：会话 B 先 `BEGIN; LOCK TABLE chunks IN SHARE UPDATE EXCLUSIVE MODE`；启动 `TruncateAll`；用一条原子 SQL 从 `pg_stat_activity`+`pg_locks` 确认 TRUNCATE 已持有 `api_tokens` 的 `AccessExclusiveLock` 并阻塞在 `chunks`；随后会话 B 执行 `SELECT count(*) FROM api_tokens` 闭合死锁环——因 TRUNCATE 先进入等待几十毫秒，PG 死锁检测器先杀掉 `TRUNCATE`；会话 B 解除阻塞后立刻 `ROLLBACK` 释放锁。测试断言 `TruncateAll` 返回成功，且预先写入 `settings` 的哨兵行已被**真正清空**（防止“吞掉错误不执行 TRUNCATE”的假修复）。
  - 红测提交：metrics 红测 commit `0b26af9`，testdb 红测 commit **`338ac7cb00bc34a2141fa7c125b6db03ca902e9d`**。在 `338ac7c` 干净 detached worktree 上实测 4 条红测命令（metrics 新测试、metrics `-count=2`、testdb 单元注入、testdb 真 PG 锁环）退出码**全部为 1**，真 PG 测试报错精确为 `清空表: ERROR: deadlock detected (SQLSTATE 40P01)`（耗时 1.14s）。
- **最小修复（commit `71ef1ea44e4169644eeb47fd74d9f1033f3e5ff1`）**：
  - **仅改 `internal/testdb/truncate.go`**（另把上一行测试断言写成 `require.ErrorAs` 以满足 `testifylint`）。**`internal/repo/vector_index.go`、`internal/repo/search.go` 零改动，检索 SQL、HNSW 参数、索引创建与异步调度逻辑完全不变**。
  - 取消函数提取为 `cancelRunningIndexDDL`：匹配 `upper(query) LIKE 'CREATE INDEX CONCURRENTLY%'` 或 `'DROP INDEX CONCURRENTLY%'`（**语句开头前缀匹配**，不会把含这些字样的监控 `SELECT` 误当 DDL），在每次清表尝试前执行。
  - `TRUNCATE` 执行改为最多 **`maxTruncateAttempts = 5`** 次的循环，仅当 `isDeadlockError`（`errors.As` 解 `*pgconn.PgError` 且 `Code == "40P01"`）时按 `50ms` 退避重试；非死锁错误立即返回，重试耗尽仍失败时返回 `fmt.Errorf("清空表: %w", lastErr)` 保留 `%w` 错误链。
  - 安全性说明：单语句 `TRUNCATE` 在 autocommit 下被 `40P01` 中止后事务已由服务端回滚，连接可直接归还/复用；PG 死锁检测器保证了环中一方必定被回滚，因此重试不会形成死循环。`go list -deps ./cmd/server` 验证**不包含 `internal/testdb`**——该修复连生产 server 二进制都不进入，生产检索语义零影响。
- **修复后受影响包验证（PG17）**：`internal/testdb` 无 tag 单测、SQLite 集成模式、PG `-count=1`、PG `-count=2`、新死锁测试 `-count=3` 连跑全部 `rc=0`；`internal/repo` 全包 PG `-count=2` 与 `-count=3` 压测全部 `rc=0`（含 `TestEnsureHNSWIndexRunPG`）。

### 4.3 两张缺陷卡状态更新（已同步至交付包 `defect-cards.md`）

| 字段 | DEF-E02-01 | DEF-E02-02 |
|---|---|---|
| 优先级 | P2 | P1 |
| 标题 | `internal/metrics` 计数断言依赖全局注册表绝对值，`-count=2` 失败 | `testdb.TruncateAll` 与后台索引 DDL 存在锁环/TOCTOU，触发 `40P01` 抛给测试 |
| **当前状态** | **✅ 已修复（本地分支已提交，本机 PG17 复验通过；待推送后补远端 CI run 并关闭 Issue）** | **✅ 已修复（本地分支已提交，本机 PG17 复验通过；待推送后补远端 CI run 并关闭 Issue）** |
| 红测提交 / 修复提交 | 红测 `0b26af9`；修复 `4697049`（仅 `metrics_test.go`） | 红测 `338ac7c`；修复 `71ef1ea`（仅 `truncate.go` 与 1 行测试 lint 写法） |
| 生产代码改动 | 无（`metrics.go` 零 diff） | 无（`vector_index.go`/`search.go` 零 diff；`testdb` 不进 server 二进制） |
| 是否跳过测试 | 否 | 否 |
| 验证结果 | `metrics` count=1、count=2、count=5+shuffle、race+count=2 全绿；全量 PG `-count=1`/`-count=2` 全绿 | 确定性锁环复现测试在旧代码稳定 40P01、修复后重试成功且真删哨兵数据；全量 PG `-count=1`/`-count=2` 全绿 |
| 关闭条件（远端流程） | PMO 建 Issue 回填本分支/PR commit SHA → 推送后 `postgres` CI 或 QA 在 CI PG17 跑一次 `-count=2` 绿 run → QA/woodpecker 复核关闭 | 同左（远端 GitHub Actions 尚无本分支 run，不虚报 URL） |

### 4.4 修复后最终全量验收汇总（精确提交 `71ef1ea44e4169644eeb47fd74d9f1033f3e5ff1`）

| 验收命令 / 项目 | 环境 | 实测结果 |
|---|---|---|
| 受影响包 `go test -tags=integration -p 1 -count=1`（`metrics`、`testdb`、`repo`） | 本机 PG17.12，`TEST_DSN` 指向 `woodpecker_test` | 三个包全部 **PASS（rc=0）** |
| 受影响包 `go test -tags=integration -p 1 -count=2`（`metrics`、`testdb`、`repo`） | 同上 | 三个包全部 **PASS（rc=0）** |
| **官方原命令全量 `go test -tags=integration -p 1 -count=1 ./...`** | 同上（无任何 `-run` 过滤） | **PASS（rc=0，186s）**，29 个含测试包 `ok` |
| **官方原命令全量 `go test -tags=integration -p 1 -count=2 ./...`** | 同上（无任何 `-run` 过滤） | **PASS（rc=0，235s）**，29 个含测试包 `ok` |
| 第二轮全量 `-count=2`（`-json` 落盘 + 连接采样 + skip 守门） | 同上，同一 commit `71ef1ea`（验证可重复性，非单次侥幸） | **PASS（rc=0，227s）**；29/29 包 pass；顶层终态累计 **1214 pass / 0 fail / 2 skip**（每轮 607 pass、白名单 skip 1，0 子测试 skip） |
| skip 守门脚本（文档 §6 参考实现） | 对上述 `-count=2` JSONL 传 `--expected-whitelist-skips 2` | **退出码 0**，`{"ok": true, "package_terminal": {"pass": 29}, "test_skip_total": 2, "whitelist_skips": 2, "violations": []}` |
| 连接与资源指标（第二轮 `-count=2`） | 0.5s 间隔采样 `numbackends` | 382 次采样**峰值 5**、均值 0.41，结束后 **`numbackends = 0`**；`sql: database is closed`=**0**、`too many clients`=**0**、`panic:`=**0** |
| `deadlock` 日志行位置核查（第二轮 `-count=2`） | 检索 JSONL 的 `Output` | 共 14 行且**全部位于 `internal/testdb` 我们主动注入/触发死锁的 3 个测试内**（含单元 fake 注入的 40P01 日志）；**`internal/repo` 等其他所有包 0 条死锁日志** |
| `go test -count=1 ./...`（默认单测）与 `go test -tags=integration -p 1 -count=1 ./...`（SQLite 集成，无 `TEST_DSN`） | 本地 | 均 **PASS（rc=0）** |
| `go vet ./...` 与 `go vet -tags=integration ./...` | 本地 | 均 **PASS** |
| `golangci-lint v2.15.0` `run`（CI 默认口径） | 本地 | **`0 issues`（rc=0）** |
| `golangci-lint --build-tags integration ./internal/testdb/... ./internal/metrics/...` | 本地 | **`0 issues`（rc=0）**；全仓加 `integration` tag 仍为基线原有 **64 issues**（39 ineffassign + 3 revive + 16 testifylint + 6 unparam），**本次新增 0** |
| `-race`：`CGO_ENABLED=1` PG 模式 `internal/testdb`、`-count=2` `internal/metrics`、CI `race` 包集 | 本地 | 全部 **PASS（rc=0）** |

> 口径说明：本机全量 `-count=1`、两轮全量 `-count=2` 已证明代码在本机 PG17 下稳定全绿；但当前环境无 GitHub 凭据，仍不能虚构 GitHub `postgres` CI run URL。正式 E-02 D4 验收在推送本分支 PR（目标 `dev`）后由 GitHub `postgres` job 与 QA 在 E-01 共享 PG 上复核确认。

---

## 5. PG skip 守门说明（§10.1 必交：真实 `-json` 样本与守门规则）

### 5.1 守门适用前提

只有当以下条件同时成立时才按“PG CI 严格白名单”判定（即计划 `postgres` CI job 的目标形态）：
1. `TEST_DSN` 非空且为合法 URL（`postgres://` 或 `postgresql://`），解析出的数据库名含 `_test`；
2. runner 能找到 `git` 可执行文件（`fetch_git_http_test.go` 的前置条件）；
3. 未设置 `TESTDB_ALLOW_NON_TEST_DB` 豁免，且测试过程使用了真 PG（防 SQLite 冒充 PG 假绿，§5.4 交叉断言负责兜底）。

普通本地 `go test ./...`（不带 `integration` tag）或 backend job 的 SQLite 集成测试（无 `TEST_DSN`）**不适用**这套“仅 1 个 skip”判定——那两种模式下 HNSW、PG 注释、PG 迁移、PG 触发器测试本来就会按方言跳过。

### 5.2 实测发现的两个口径冲突（必须在写正式脚本前由 QA/Arc 拍板）

本机在真实 PG17、`TEST_DSN` 为合法 URL、系统已安装 `git`、未生成 `docs/swagger.json`（与当前 `postgres` CI job 完全一致的前置条件）下，对**未修改的 `origin/dev`** 跑 `go test -tags=integration -p 1 -count=1 -json ./...`：

- `go test` 退出码为 **`0`**（当前 `ci.yml` 的 `postgres` job 就此判绿）；
- 却同时产生了 **2 个测试级 skip**（其中 1 个不在计划白名单内）和 **7 个无 `Test` 字段的包级 skip**！

**冲突 1：计划白名单只写了 `TestSQLiteSchemaCoversModels`，但 `postgres` job 现状还会跳过 `TestSwaggerPathsUnderAPIPrefix`。**
原因：`internal/handler/api_prefix_test.go:113-114` 的 `TestSwaggerPathsUnderAPIPrefix` 在 `docs/swagger.json` 不存在时 `t.Skipf`；`docs/*.json` 在 `.gitignore` 中不入库，而 `ci.yml` 只在 `backend` 与 `web` job 执行 `swag init`，`postgres` job **没有**执行 `swag init`。

实测 `-json` 片段（`origin/dev` PG17 基线真实输出）：

```json
{"Time": "2026-12-25T23:47:00.953379677+08:00", "Action": "output", "Package": "woodpecker/internal/handler", "Test": "TestSwaggerPathsUnderAPIPrefix", "Output": "    api_prefix_test.go:114: docs/swagger.json 不存在（未执行 make api-docs），跳过契约校验: open ../../docs/swagger.json: no such file or directory\n"}
{"Time": "2026-12-25T23:47:00.953439653+08:00", "Action": "skip", "Package": "woodpecker/internal/handler", "Test": "TestSwaggerPathsUnderAPIPrefix", "Elapsed": 0}
```

处理建议（**推荐收窄跳过、不扩大白名单**）：在 `postgres` job 跑 `go test` 前补齐与 `backend` job 相同版本的 `go install github.com/swaggo/swag/cmd/swag@v1.16.6` 和 `swag init -g cmd/server/main.go -o docs --parseInternal`（本次已验证生成后 `docs/docs.go` 零漂移）。这样 `TestSwaggerPathsUnderAPIPrefix` 在 PG CI 上实际执行并通过（§4.1 实测已 pass），白名单保持**严格只有 `TestSQLiteSchemaCoversModels`**。若 QA 决定暂不生成 swagger 而把它临时加白名单，则必须在 PR 中写明到期条件，不建议这么做。

**冲突 2：“package 级无 `Test` 字段的 skip 一律失败”若直接套到 `./...`，会误杀 7 个无测试文件的包。**
实测发现，Go 1.27 `go test -json ./...` 对没有任何测试文件的包（`-tags=integration` 下有 7 个：`cmd/adminctl`、`cmd/mcp-server`、`cmd/mock-llm`、`docs`、`internal/domain`、`internal/testutil`、`internal/web`）发出的事件是 `Action: "skip"`、**既无 `Test` 字段也无 `Output` 字段**（不是带 `[no test files]` 文本的 `output` 事件）：

```json
{"Time": "2026-12-25T23:46:11.192184925+08:00", "Action": "skip", "Package": "woodpecker/cmd/adminctl", "Elapsed": 0}
```

因此守门脚本无法从单个 JSON 事件内部区分“无测试文件包的正常 skip”与“构建约束导致的包级 skip”。给出两个选项供 QA/Arc 选择：
- **方案 A（推荐，完全保留计划字面严格规则）**：调 `go test` 前先通过 `go list` 过滤掉无测试文件的包，显式传含测试文件的包路径列表。这样 `go test` 根本不会为 `[no test files]` 包发出 `Action: "skip"`，守门脚本可对**任何**无 `Test` 字段的 `Action == "skip"` **一律判失败**。
  - 本机实测：用过滤后的 29 个包运行，29 个包 `start` 与 `pass` 一一对应，包级 `skip` 为 **0**。
  - `go list` 失败（编译/包解析错误）时必须让管道非零退出（不要写进会吞错误的子 shell 赋值而不检查退出码；下面 §5.3 用 `mapfile` 加独立校验示范）。
- 方案 B：脚本预读 `go list` 产出的“无测试文件包集合”，仅当无 `Test` 的 `skip` 事件的 `Package` 命中该集合时豁免；其它无 `Test` 的 skip 一律失败。等价安全，但脚本与 `go list` 两次耦合，不如方案 A 干净。

### 5.3 推荐 CI 接入命令片段（E-02 D4 在 G-04 之后接入 `postgres` job）

```yaml
      - name: Generate swagger.json (avoid TestSwaggerPathsUnderAPIPrefix skip)
        run: |
          go install github.com/swaggo/swag/cmd/swag@v1.16.6
          swag init -g cmd/server/main.go -o docs --parseInternal
          git diff --exit-code -- docs/docs.go
      - name: PG integration tests with skip gate
        shell: bash
        env:
          TEST_DSN: postgres://woodpecker:woodpecker@127.0.0.1:5432/woodpecker_test?sslmode=disable
        run: |
          set -euo pipefail
          # 方案 A：只传含测试文件的包，彻底消除无 Test 字段的 [no test files] skip 事件
          # 先独立落盘 go list 输出，确保 go list 失败时 set -e 立即终止（不靠进程替换传播退出码）
          go list -tags=integration -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./... > /tmp/pg-pkgs.txt
          mapfile -t PKGS < /tmp/pg-pkgs.txt
          test "${#PKGS[@]}" -gt 0
          go test -tags=integration -p 1 -count=1 -json "${PKGS[@]}" | tee pg-integration.jsonl
          # 只有 go test 与管道都成功才会走到这里；再独立运行 skip 守门（非 0 即 job 失败）
          python3 scripts/check_pg_test_skips.py --expected-whitelist-skips 1 pg-integration.jsonl
```

`pipefail` 必要性负向验证（本次用 Commit 1 旧代码上的失败测试在本地实测）：

| 管道执行方式 | 结果 |
|---|---|
| `bash -c 'set -o pipefail; go test ... \| tee out.log'` | pipeline 退出码 = **1**（`tee` 未吞掉 `go test` 失败） |
| `bash -c 'set +o pipefail; go test ... \| tee out.log'` | pipeline 退出码 = **0**（反假绿失效，只剩 `tee` 的成功码） |

注意 Makefile 默认 `/bin/sh` 在部分系统（如 Debian dash）不支持 `-o pipefail`；E-02 D4 的 Makefile `integration-pg` 目标应显式使用 `SHELL := /bin/bash`（或在目标 recipe 首行 `bash -o pipefail -c '...'`）并在 `go test | tee` 后立即跑 Python 守门脚本，或先 `go test -json ... > out.jsonl` 再执行 `cat out.jsonl` 与守门脚本（重定向到文件最简单、天然无管道吞错问题，缺点是不实时刷终端）。CI GitHub Actions 默认 `bash` 本身带 `-eo pipefail`，仍显式写 `set -euo pipefail` 保持自说明。

### 5.4 白名单与判定规则（逐条对应 `-json` 事件）

1. **唯一允许的白名单 skip**（且必须出现）：仅 `Package == "woodpecker/internal/testdb"`、`Test == "TestSQLiteSchemaCoversModels"` 的顶层 `skip`（`t.Skip` 和 `t.Skipf` 在 Go 的 JSON 流里同样产生 `Action == "skip"`，无需分开识别）。
   真实样本（本修复后 PG 全量运行）：
   ```json
   {"Time": "2026-12-25T23:55:40.5184374+08:00", "Action": "output", "Package": "woodpecker/internal/testdb", "Test": "TestSQLiteSchemaCoversModels", "Output": "    schema_parity_test.go:19: 仅在 SQLite 测试库上校验 schema\n"}
   {"Time": "2026-12-25T23:55:40.518601261+08:00", "Action": "skip", "Package": "woodpecker/internal/testdb", "Test": "TestSQLiteSchemaCoversModels", "Elapsed": 0.01}
   ```
   **为什么它必须真的 skip（次数等于运行轮数）**：它在 `if db.Name() != "sqlite" { t.Skip(...) }` 分支跳过。若 `TEST_DSN` 配错或未生效导致测试实际连了 SQLite，它会 `pass` 而不是 `skip`！所以 PG CI 下若看到它 `pass`（或没出现），本身就是“没在 PG 上跑”的假绿信号，脚本必须判失败。`-count=1` 期望 skip 1 次；`-count=2` 对拍期望 skip 2 次（通过 `--expected-whitelist-skips` 参数传入，不能写死恒 1）。

2. **非白名单 skip 一律失败**（包括以下真实样本，全部由 Go 测试真实运行采集 `-json`）：

   - `migrate_it_test.go` 因 `TEST_DSN` 非 URL 跳过（`scratchDSN` 检查 `url.Parse` 的 scheme，导致整个 `internal/database` 的 8 个 PG 迁移测试都会跳过；采集条件：`TEST_DSN='host=127.0.0.1 port=5432 user=woodpecker dbname=woodpecker_test'`）：
     ```json
     {"Time": "2026-12-25T23:53:21.489585007+08:00", "Action": "output", "Package": "woodpecker/internal/database", "Test": "TestMigrateFreshDatabaseRecordsChecksums", "Output": "    migrate_it_test.go:90: TEST_DSN 不是 URL 形式：跳过 PostgreSQL 迁移测试\n"}
     {"Time": "2026-12-25T23:53:21.489668826+08:00", "Action": "skip", "Package": "woodpecker/internal/database", "Test": "TestMigrateFreshDatabaseRecordsChecksums", "Elapsed": 0}
     ```

   - `fetch_git_http_test.go` 因缺 `git` 跳过（采集条件：测试进程 PATH 置空，由 `-exec` 包装器设置；`t.Skip` 在顶层测试内被调用，所以 `Test` 字段为顶层测试名）：
     ```json
     {"Time": "2026-12-25T23:53:30.380978806+08:00", "Action": "output", "Package": "woodpecker/internal/rag", "Test": "TestFetchGitHTTPCloneSkipsSymlink", "Output": "    fetch_git_http_test.go:128: 未找到 git 可执行文件，跳过需要真实 git 服务端的用例\n"}
     {"Time": "2026-12-25T23:53:30.387159224+08:00", "Action": "skip", "Package": "woodpecker/internal/rag", "Test": "TestFetchGitHTTPCloneSkipsSymlink", "Elapsed": 0.02}
     ```
     注：同类 `newGitSmartHTTP` 的用例若在子测试内调用，`Test` 字段会变成 `TestParent/...`（含 `/`），规则 3 同样拦截。

   - PG 专属用例在 SQLite 上跳过（采集条件：不设置 `TEST_DSN` 跑 `-tags=integration`。若在 PG CI 出现，说明测试根本没连上 PG 或方言判断走错）：
     ```json
     {"Time": "2026-12-25T23:53:39.822245967+08:00", "Action": "skip", "Package": "woodpecker/internal/repo", "Test": "TestFailStaleQueuedTasksProtectsRunningDocIT", "Elapsed": 0}
     {"Time": "2026-12-25T23:53:39.822467262+08:00", "Action": "skip", "Package": "woodpecker/internal/repo", "Test": "TestEnsureHNSWIndexRunPG", "Elapsed": 0}
     ```
     同理 `internal/testdb` 的 `TestPostgresSchemaCommentsComplete` 在 SQLite 下也会 `t.Skip("仅 PostgreSQL 校验表/字段注释")`，在非白名单 skip 检查下直接失败。新增的本分支 PG 生命周期 3 个测试（`TestOpenTClosesPostgresPool`、`TestOpenPostgresMigratesOncePerDSN`、`TestOpenPostgresConcurrentOpenMigratesOnce`）若在 `TEST_DSN` 缺失时 skip，同样会被判失败——从而确保 PG CI 连“新加的生命周期测试没跑”也漏不过去。

   - 评测语料缺失跳过：`TestRealCorpusRetrievalEvalIT`（`eval_real_corpus_it_test.go:89` 语料不可读时 `t.Skipf`）非白名单，判失败（B-03 的 `postgres-rewrite` 若接守门同样有效）。

3. **子测试 skip 与包级 skip**：
   - `Test` 含 `/` 的子测试 skip：计划只批准了顶层 `TestSQLiteSchemaCoversModels`，未批准任何子测试 skip。当前实测 PG 全套有 0 个子测试 skip，建议一律判失败（避免某个测试内部循环里悄悄 `t.Skipf` 掉关键子场景而顶层显示 PASS）。若 QA 后续确认存在正当子测试 skip，再按 `顶层/子测试` 精确路径单独评审加白名单，不开通配。
   - `Test` 字段为空/缺失的包级 skip：一律判失败（配合 §5.2 方案 A 的包预过滤，不会误杀无测试文件包）。

4. **防假绿与防截断交叉断言**（与“测试失败”正交，独立检查）：
   - 任何 `Action == "fail"`（测试或包级）即失败（第一道防线仍是 `pipefail` + `go test` 退出码，双重保险）。
   - stdout 中任一非空行不是合法 JSON 即失败（编译失败/异常输出混入 stdout 时不允许静默跳过非 JSON 行）。
   - 包完整性：所有出现 `Action == "start"` 且非 `Test` 的包，必须都收到包级终态（`pass`/`fail`/`skip`），且包级 `pass` 数 > 0、`fail` 数为 0——防止进程被 kill 或输出文件截断后“没看到的测试全没跑”却判绿。
   - PG 旁证用例 `TestPostgresSchemaCommentsComplete`（`Package=woodpecker/internal/testdb`）若出现在流中，其所有终态必须为 `pass`；在全量套件 + `TEST_DSN` 场景下它也必然会被执行，它与 `TestSQLiteSchemaCoversModels` 的 skip 共同证明“确实连的是 PG”。
   - 评测/核心检索用例若在本 job 范围内运行，`TestRealCorpusRetrievalEvalIT` 必须 `pass` 非 skip（B-03 的 `postgres-rewrite` 单测守门可直接检查它 `pass` 且无 `skip`）。

### 5.5 参考脚本实测验证矩阵（零第三方依赖 Python，已真实运行）

下面 §6 附参考实现（拟作为 D4 `scripts/check_pg_test_skips.py` 的初稿）。本次已用真实采集的 JSONL 流实测以下 6 组（脚本退出码与预期完全一致）：

| 输入流 | 参数 `--expected-whitelist-skips` | 期望 / 实测退出码 | 守门输出关键内容 |
|---|---|---|---|
| 修复后全量 PG `-count=1`（先生成 swagger + 29 个含测试包） | `1`（默认） | **0** | `ok: true`，`package_terminal: {"pass": 29}`，`test_skip_total: 1`，`whitelist_skips: 1`，`violations: []` |
| 未改 `origin/dev` 按当前 CI 方式跑 `-json ./...`（`go test` 自身退出码 0） | `1` | **1**（反假绿生效） | `violations_total: 8`：`TestSwaggerPathsUnderAPIPrefix` 非白名单 skip ×1 + 7 个无 `Test` 包级 skip |
| `TEST_DSN` 非 URL 触发 migrate skip 的真实流 | `0`（非全量单测采样） | **1** | 拦截 `woodpecker/internal/database/TestMigrateFreshDatabaseRecordsChecksums x1` |
| 测试进程缺 `git` 触发真实 skip 的流 | `0` | **1** | 拦截 `woodpecker/internal/rag/TestFetchGitHTTPCloneSkipsSymlink x1` |
| SQLite 下 HNSW + 触发器测试真实 skip 的流 | `0` | **1** | 同时拦截 `TestEnsureHNSWIndexRunPG` 与 `TestFailStaleQueuedTasksProtectsRunningDocIT` |
| 把通过的全量 JSONL 截掉末尾 200 行（模拟提前终止/截断） | `1` | **1** | `包终态不完整（可能截断或提前崩溃）：... missing=['woodpecker/internal/worker']` |

> E-02 D4 正式落地时还必须补做计划 §E-02 要求的 CI 负向证明：临时推一个含“故意 fail 的测试 + 非白名单 skip”的分支在 GitHub `postgres` job 跑出失败 run URL，再 revert 恢复绿 run URL。当前无推送凭据，本节不虚报 CI run 链接。

---

## 6. 附：PG skip 守门参考脚本（已实测 6 组正反例）

```python
#!/usr/bin/env python3
"""PG 集成测试 go test -json skip 守门参考实现（零第三方依赖，拟于 E-02 D4 落到 scripts/）。"""

import argparse
import json
import sys
from collections import Counter

WL_PACKAGE = "woodpecker/internal/testdb"
WL_TEST = "TestSQLiteSchemaCoversModels"
PG_PROOF_PACKAGE = "woodpecker/internal/testdb"
PG_PROOF_TEST = "TestPostgresSchemaCommentsComplete"


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("jsonl", help="go test -json 输出文件路径")
    parser.add_argument("--expected-whitelist-skips", type=int, default=1,
                        help="白名单用例期望 skip 次数（-count=1 为 1，-count=2 为 2）")
    args = parser.parse_args()

    violations = []
    skip_counter = Counter()
    test_terminal = {}
    pkg_terminal = Counter()
    started_pkgs = set()
    finished_pkgs = set()
    fail_actions = 0

    with open(args.jsonl, encoding="utf-8") as fh:
        for lineno, raw in enumerate(fh, 1):
            line = raw.strip()
            if not line:
                continue
            try:
                ev = json.loads(line)
            except json.JSONDecodeError as exc:
                violations.append(f"L{lineno}: 非合法 JSON 行（{exc}）")
                continue
            action = ev.get("Action")
            pkg = ev.get("Package", "")
            test = ev.get("Test")
            if action == "skip":
                skip_counter[(pkg, test or "")] += 1
            if test and action in ("pass", "fail", "skip"):
                test_terminal.setdefault((pkg, test), []).append(action)
            if not test:
                if action == "start":
                    started_pkgs.add(pkg)
                if action in ("pass", "fail", "skip"):
                    finished_pkgs.add(pkg)
                    pkg_terminal[action] += 1
            if action == "fail":
                fail_actions += 1

    if fail_actions:
        violations.append(f"存在 {fail_actions} 个 Action=fail 事件")
    missing_pkgs = sorted(started_pkgs - finished_pkgs)
    if not started_pkgs or missing_pkgs:
        violations.append(f"包终态不完整（可能截断或提前崩溃）：started={len(started_pkgs)} missing={missing_pkgs[:5]}")

    for (pkg, test), count in sorted(skip_counter.items(), key=lambda kv: (kv[0][0], kv[0][1])):
        if not test:
            violations.append(f"包级无 Test 字段 skip: package={pkg} x{count}")
        elif "/" in test:
            violations.append(f"子测试 skip: {pkg}/{test} x{count}")
        elif not (pkg == WL_PACKAGE and test == WL_TEST):
            violations.append(f"非白名单测试 skip: {pkg}/{test} x{count}")

    wl_got = skip_counter.get((WL_PACKAGE, WL_TEST), 0)
    if wl_got != args.expected_whitelist_skips:
        violations.append(
            f"{WL_TEST} skip 次数={wl_got}，期望={args.expected_whitelist_skips}（非 0 说明测试未真正在 PG 上运行）"
        )

    proof_results = test_terminal.get((PG_PROOF_PACKAGE, PG_PROOF_TEST))
    if proof_results is not None and any(a != "pass" for a in proof_results):
        violations.append(f"PG 证明用例 {PG_PROOF_TEST} 终态非全 pass: {proof_results}")

    report = {
        "ok": not violations,
        "package_terminal": dict(pkg_terminal),
        "test_skip_total": sum(skip_counter.values()),
        "whitelist_skips": wl_got,
        "violations": violations[:50],
        "violations_total": len(violations),
    }
    print(json.dumps(report, ensure_ascii=False))
    return 0 if not violations else 1


if __name__ == "__main__":
    sys.exit(main())
```

---

## 7. 审查关注点与已知非本任务范围说明

1. **CIC 与关池时序**：`OpenT` PG 分支关池在 `t.Cleanup` 执行。若用例刚触发后台 HNSW `CREATE INDEX CONCURRENTLY` 且 goroutine 尚在运行，`database/sql.DB.Close` 会立即关闭空闲连接并阻止新查询，正在专用 `*sql.Conn` 上执行的 CIC 语句结束后归还连接时才真正关闭底层连接；`TruncateAll` 在下一次清表前仍会取消并等待残留 CIC（`73d89f2` 既有机制保留未动）。全量 `-count=1` 实测 `sql: database is closed` 日志为 **0**、无 panic。`TestOpenTClosesPostgresPool` 不测后台 CIC 中的池，只断言本池所有连接均已关闭，结果确定。
2. **测试间清表互斥**：PG 下 `OpenT` 复用同一 `TEST_DSN` 库（未改成每用例独立 schema/库），跨包清表互斥仍依赖既有 `-p 1` 与 `testutil.AcquireDBProbeLock`（本次未改跨包隔离模型，避免扩大改动范围）。
3. **`key=value` DSN 与 URL DSN 在 `database.Migrate` 的兼容性**：本次 `validateTestDSN` 用 `pgx.ParseConfig` 支持两种格式；但计划中的 skip 白名单说明指出 `migrate_it_test.go` 对非 URL DSN 会跳过——因此 CI/Makefile 仍应统一传 **URL 形式 `TEST_DSN`**，不能依赖关键字 DSN。
4. **仓库卫生**：未触碰 `web/`、`ci.yml`、`migrations/`、根目录既有的 `woodpecker-dev.bundle` 或 `bundle/`。工作区根目录用于导出的补丁/bundle 放在 gitignore 或本地 exclude 的交付目录中，不进代码 diff。
