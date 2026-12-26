# R1 缺陷 GitHub Issue 待建稿：`DEF-E02-01` 与 `DEF-E02-02`（D1–D2 收口材料 b）

> **文档性质**：可直接用于 `gh issue create --body-file` 的 GitHub Issue 待建稿（收口材料 b）。  
> **事实来源**：后端 A 在 `origin/feat/e02-testdb-guardrails` 提交的 `docs/design/r1-e02-testdb-guardrails.md` §4.2（本文归档副本：`docs/iteration/r1-e02-testdb-guardrails.md`）中已完成的真库与干净基线对照实验；补充计划 §6.4（缺陷 SLA）与 §6.3 `EXIT-03` 准出标准形成验收标准。  
> **当前真实状态**：**未创建远端 Issue**（本环境 `gh` 未登录、无 GitHub 写权限；公开 GitHub 网页实测 Issues/PR 编号最大为 `#15`，无 `#16` 及以后的 Issue）。本稿全程不含密钥或 P3-8 子项内容，可安全提交到公开仓库。

---

## 1. 建单摘要与标签建议

| 字段 | `DEF-E02-01` | `DEF-E02-02` |
|---|---|---|
| 建议 Issue 标题 | `[DEF-E02-01] internal/metrics 计数断言依赖全局注册表绝对值，PG 门禁 go test -count=2 必失败` | `[DEF-E02-02] testdb.TruncateAll 与后台 HNSW CIC/DROP 并发存在 TOCTOU 窗口，真 PG 下随机触发 40P01 死锁` |
| 建议标签 | `iter-1`, `type/bug`, `priority/P2`, `area/db` | `iter-1`, `type/bug`, `priority/P1`, `area/db` |
| 建议 Milestone | `R1`（当前未创建，URL **待补**） | `R1`（URL **待补**） |
| 严重度与说明 | 后端 A 建议 `P2`（纯测试断言缺陷、非生产代码错误、不改数据）；**但它直接阻断 `EXIT-03` 要求的真 PG `-count=2 ./...` 硬门禁**，由 QA 负责人 + Arc 在 D3 分诊确认是否按“阻塞准出基线”升为 P1。默认按 `P2` 建单并写明 **D4 12:00 前必须合入** | 后端 A 建议 `P1`（真库死锁 `40P01` 并发缺陷、概率性失败且违反 `EXIT-03` “0 个 `40P01`”硬标准），符合计划 §6.4 P1 级 |
| 建议主负责人 | 后端 B（或指定缺陷池 owner）修复，QA 复核（Be 工时走缺陷专项池） | 后端 A（`testdb`）修复，`Arc` 审并发方案，QA 在共享/CI PG 独立复测 |
| 目标时限 | D3（12-30）立项，**D4（12-31）12:00 前合入 `dev`** | D3（12-30）优先评审立项，**D4（12-31）12:00 前合入 `dev`** |
| 远端 Issue 链接 | **待补**（建单后回填） | **待补**（建单后回填） |

**建单命令模板（需在有 GitHub 写权限且已 `gh auth login` 的环境执行；`--label` 标签名须与仓库实际标签一致，标签未建先用 §预读包 的 `gh label` 脚本创建）**：

```bash
# 先分别把下面第 2、3 节各自的代码块正文保存为 /tmp/DEF-E02-01.md 与 /tmp/DEF-E02-02.md（不要带外层围栏）
gh issue create --repo Rick-C173/woodpecker \
  --title "[DEF-E02-01] internal/metrics 计数断言依赖全局注册表绝对值，PG 门禁 go test -count=2 必失败" \
  --label "iter-1" --label "type/bug" --label "priority/P2" --label "area/db" \
  --body-file /tmp/DEF-E02-01.md

gh issue create --repo Rick-C173/woodpecker \
  --title "[DEF-E02-02] testdb.TruncateAll 与后台 HNSW CIC/DROP 并发存在 TOCTOU 窗口，真 PG 下随机触发 40P01 死锁" \
  --label "iter-1" --label "type/bug" --label "priority/P1" --label "area/db" \
  --body-file /tmp/DEF-E02-02.md
# 注意：指派 assignee 时必须使用已确认的真实 GitHub 账号（当前后端 A/B 的 GitHub 账号映射待补），不要臆测 login。
# 若 Milestone R1 已存在并拿到 number，再追加 --milestone "R1"（建单后用真实 URL 回填上表）。
```

---

## 2. Issue 1 待建正文（`DEF-E02-01`，保存为 `/tmp/DEF-E02-01.md`）

```markdown
## 缺陷编号与定级

- **编号**：`DEF-E02-01`
- **建议优先级**：`P2`（纯测试断言缺陷，非生产业务/数据逻辑错误；但**直接阻断本轮 RC 准出硬门禁 `EXIT-03` 的真 PG `-count=2 ./...` 命令通过**，是否升为 `P1` 由 QA 负责人 + 架构师在 D3 分诊确认）。**无论定 P1/P2，均须在 D4（2026-12-31）12:00 前合入修复**。
- **发现来源**：后端 A 在 E-02 护栏 PR 的 `-count=2` 对拍与干净基线对照实验中确认（非 E-02 改动引入）。详细对照数据见 `docs/iteration/r1-e02-testdb-guardrails.md` §4.2。

## 环境与复现基线

- **基线 commit**：`origin/dev@748218cbf93268b49878db714be52533218a5ef7`（`748218c`）即可复现；后端 A 分支 `f1eb3f4` 亦同样复现。
- **运行环境**：Linux，Go `1.27.0`（与计划基线一致）；**不需要 `TEST_DSN`、不依赖 PostgreSQL**（纯 `internal/metrics` 包内测试）。

## 最小复现命令

在仓库根目录执行：

```bash
git checkout 748218cbf93268b49878db714be52533218a5ef7  # 仅作基线复现，正式修复请从最新 origin/dev 切 fix/r1-def-e02-01-metrics 分支
go test -count=2 -v ./internal/metrics
echo "exit=$?"
```

期望：`exit=0`（两轮均 PASS）。  
实测：**退出码 `1`**，第 1 轮通过、第 2 轮以下两个顶层测试稳定失败：

- `TestMiddlewareCountsRequests`
- `TestHelpers`

典型失败断言输出（来自后端 A 实测记录，两轮跑同一数值累加）：

```text
Max difference between 2 and 4 allowed is 0, but difference was -2
Max difference between 1 and 2 allowed is 0, but difference was -1
```

干净基线对照证据：在无任何改动的独立 worktree（`HEAD = 748218c`）执行 `go test -count=2 -v ./internal/metrics` 同样 `exit=1` 且错误数值逐字相同；全量 `go test -tags=integration -p 1 -count=2 ./...` 在隔离 PG17 上的 `-json` 流同样显示这两个用例第 2 轮 fail。

## 根因分析

1. `internal/metrics` 的 `TestMiddlewareCountsRequests` 与 `TestHelpers` 读取的是**包级全局 Prometheus 注册表中 Counter 的累计绝对值**（跨测试共享同一进程全局指标实例）。
2. `go test -count=2` 在同一测试进程内连续执行两遍测试函数，而**全局 Prometheus Counter 不会随测试轮次重置**。第 2 轮测试再触发一次指标累加后，读取到的是第 1 轮 + 第 2 轮的总和（如期望 2 实测 4、期望 1 实测 2），超出断言允许差值 0。
3. 这两个测试**完全不经过 `internal/testdb`**，因此与 E-02 的测试库拦截、连接池关闭、迁移去重改动无关；根因是测试对共享全局可变状态做了跨轮次非幂等断言。

## 影响范围

1. 阻断 E-02（测试库护栏与连接生命周期治理）要求的 PG 稳定性 `-count=2` 对拍：E-02 治理指标（连接峰值、skip 白名单、迁移去重）虽已达标，但整包 `go test ... -count=2` 退出码被本缺陷拖成 `1`。
2. 阻断计划 `§1.4` / `EXIT-03` 的真 PG 准出硬门禁 `go test -tags=integration -p 1 -count=2 ./...`（基线即红，无法靠本基线拿到全绿）。
3. 若不加区分，容易在 CI 上诱发“重跑试试”的洗白冲动，违反本轮 §6.1 / `Q-03` 禁止靠 rerun 掩盖失败或 flakiness 的纪律。

## 候选修复方向（供作者参考，须架构师确认不改生产指标语义）

- **方向 A（推荐）**：测试改用独立 `prometheus.Registry`（例如 `prometheus.NewRegistry()` 并注册测试专用指标实例/中间件），使每个测试用例与每轮执行持有隔离的指标注册表，互不污染。
- **方向 B**：保留现有装配，但将断言改为比较**测试动作前后的计数器增量**（使用 `github.com/prometheus/client_golang/prometheus/testutil` 读取前后差值，而不是断言全局绝对值）。
- **禁止做法**：不得为了过关调用不安全的“重置全局生产 Counter 变量”而在并发测试下引入 data race；不得放宽断言容差、加 `t.Skip` 或在 CI 加自动 rerun。

## 验收标准

- [ ] PR 描述提供**“修复前在基线代码上失败、修复后通过”**的命令与输出证据（链接对应 CI run 或贴命令 + 退出码摘要）。
- [ ] 修复后 `go test -count=2 -v ./internal/metrics` 与 `go test -count=3 ./internal/metrics` 均 `exit=0`。
- [ ] `go test -race -count=2 ./internal/metrics` `exit=0`，无 `DATA RACE`。
- [ ] 未改变生产指标名称、label 定义或默认值语义（若确需调整装配接口，已附架构师评审说明并同步相关测试/文档）。
- [ ] 无新增 `t.Skip` / `t.Skipf`、无断言放宽、CI workflow 中无测试自动重跑步骤。
- [ ] 在真 PG17 CI `postgres` job（或共享隔离 PG17）上运行全量 `-count=2` 集成命令时，**不再出现 `internal/metrics` 相关失败**（与 `DEF-E02-02` 一并闭环后，`go test -tags=integration -p 1 -count=2 ./...` 全量 `exit=0` 方可满足 `EXIT-03`）。
- [ ] PR 目标分支为 `dev`，`git diff --name-only origin/dev...HEAD -- web/` 为空，通过 `woodpecker` 审查与非作者 GitHub 用户 `Approve`（作者不 self-approve）。

## 关联与排期

- 关联任务：`E-02`、`EXIT-03`；同期缺陷：`DEF-E02-02`。
- 建议负责人：后端 B（或 PMO 指定缺陷池 owner），QA 复核。
- 时限：D3（2026-12-30）立项分诊，D4（2026-12-31）12:00 前 PR 合入 `dev`。
```

---

## 3. Issue 2 待建正文（`DEF-E02-02`，保存为 `/tmp/DEF-E02-02.md`）

```markdown
## 缺陷编号与定级

- **编号**：`DEF-E02-02`
- **优先级**：`P1`（严重并发/测试基础设施死锁缺陷；真 PostgreSQL 下随机 `SQLSTATE 40P01`，破坏本轮“0 死锁、`-count=2` 稳定通过”硬门禁）。
- **发现来源**：后端 A 在 E-02 对拍与干净 `origin/dev` 基线对照实验中确认（**干净 `748218c` 独立基线库同样复现，非 E-02 改动引入**）。详见 `docs/iteration/r1-e02-testdb-guardrails.md` §4.2。

## 环境与复现基线

- **数据库**：PostgreSQL 17（后端 A 实测 `17.12`，`pgvector 0.8.0`，`pg_trgm 1.6`），须使用**独立的、库名含 `_test` 的专用测试库**（严禁指向共享开发库或含非测试数据的库）。宿主机需有 `git` 命令。
- **基线 commit**：`origin/dev@748218cbf93268b49878db714be52533218a5ef7` 与 `f1eb3f463091d0c335da4286ccde834667f0284d` 均复现。
- **前置条件**：`TEST_DSN` 必须是合法 URL 形式并指向独立 `_test` 测试库。

## 最小复现命令

```bash
# 1. 先准备一个独立的空测试库（库名含 _test，例如 woodpecker_repo_test），严禁指向共享库
export TEST_DSN='postgres://<PG_USER>:<PG_PASSWORD>@127.0.0.1:5432/woodpecker_repo_test?sslmode=disable'

# 2. 运行 internal/repo 包级集成测试 -count=2（让前序检索用例触发后台 HNSW 任务，再接 TestEnsureHNSWIndexRunPG）
go test -tags=integration -p 1 -count=2 -v ./internal/repo
echo "exit=$?"

# 提高偶发竞态命中率可多次独立进程运行（如 3~5 轮）：
# for i in 1 2 3 4 5; do go test -tags=integration -p 1 -count=2 ./internal/repo || echo "round $i FAILED rc=$?"; done
```

> 注意：单跑 `-run '^TestEnsureHNSWIndexRunPG$'` 若无前序检索测试遗留的后台 HNSW 索引构建任务，通常不易触发竞态；请保留整包 `./internal/repo` 上下文复现。用完只清理你自建的这个临时 `_test` 库。

期望：全部用例通过，退出码 `0`，**0 个死锁**。  
实测：间歇性 `exit=1`，`TestEnsureHNSWIndexRunPG` 结果序列如 `['pass', 'fail']`，起始清表语句报错：

```text
ERROR: deadlock detected (SQLSTATE 40P01)
```

失败位置在 `internal/testdb/truncate.go` 执行 `TRUNCATE ... RESTART IDENTITY CASCADE` 处（不是测试新加的 `SELECT current_database()` 校验）。后端 A 对照中分支在第 1 轮命中、干净 `748218c` 基线在第 2 轮命中，第 2 轮后续单独运行又 PASS（典型时序竞态）。

## 根因分析（代码级 TOCTOU 竞态窗口）

1. **查杀 CIC 与 `TRUNCATE` 之间的 TOCTOU 空窗**：既有 `internal/testdb/truncate.go`（约 `:30–48` 既有轮询逻辑，清表在 `:53` 附近）先查询 `pg_stat_activity` 找出匹配的后台 CIC 后端 pid 并执行 `pg_cancel_backend` 等待其退出，当查到 `len(pids) == 0` 后、真正执行 `TRUNCATE` 之前**存在无锁保护的时间窗口**。新启动的后台 CIC 可在此窗口内开始执行并获取表锁，随后 `TRUNCATE` 申请 `ACCESS EXCLUSIVE` 锁（或并发 DDL 反过来等锁），形成死锁环。
2. **阻塞在 Go 信号量上的 goroutine 对 SQL 不可见**：后台 HNSW 构建协程（`go runEnsureHNSWIndex(...)`）若已启动但**正阻塞在进程内信号量 `hnswBuildSem`（容量 1）上**，它此时还没有发出任何 SQL 语句，因此在 `pg_stat_activity` 中**完全不可见**。`TruncateAll` 查不到它，而它一旦拿到信号量就在最不合适的时间点发出 DDL。
3. **匹配模式覆盖不全**：既有过滤条件 `LIKE 'CREATE INDEX CONCURRENTLY%ON CHUNKS%'` **无法匹配 `DROP INDEX CONCURRENTLY`**（`internal/repo/vector_index.go:158` 清理失效索引时会执行），也不能完整覆盖 CIC 内部阶段语句，导致并发 DROP/DDL 未被取消/等待就与 `TRUNCATE` 竞争。
4. **既有缓解未根治**：`73d89f2` 曾增加“清表前取消并等待残留 HNSW CIC”逻辑（CI #41 在 `3c9bfdc` 曾出现 PG job 失败，随后 `73d89f2` 缓解），但上述 SQL 不可见的信号量排队 goroutine 与匹配盲区仍在，因此 `748218c` 基线下 `-count=2` 仍会随机死锁。

## 影响范围

1. 使 CI `postgres` job 与本轮准出硬门禁 `EXIT-03`（要求真 PG `-count=2 ./...` 全绿且 **0 个 `40P01`**）处于概率性失败状态。
2. 干扰 E-02 D4 稳定性对拍与 M1/M2 门禁判定：团队成员难以区分“代码真回归”与“后台 HNSW DDL 竞态死锁”，容易诱发 rerun 洗绿或不当加 skip。
3. 反映出测试辅助清表函数与后台异步索引生命周期之间缺少确定性互斥契约（即便 `-p 1` 串行跑测试，测试进程内部的后台 goroutine 依然跨测试边界存活）。

## 候选修复方向（必须先经架构师 `Arc` 方案评审，不得擅改生产锁序）

本问题涉及数据库 DDL 生命周期与并发锁协调，命中 `G-02` / `r1-guardrails.md` **强制方案评审触发条件**（PR 内须附 1 页设计说明：背景、备选方案、数据与回滚影响、失败模式、测试计划，`Arc` 批准后再合入）。

- **方向 A（进程内 quiesce/drain 测试钩子，优先评估）**：在 `testdb` 清表前调用受控测试辅助接口——先暂停向后端派发新的 HNSW 后台任务，再等待当前 **inflight goroutine（包含正阻塞在 `hnswBuildSem` 上的排队 goroutine）全部归零**，然后执行取消残留查询与 `TRUNCATE`，完成后恢复派发。确保“SQL 不可见的排队 goroutine”也被同步覆盖。
- **方向 B（数据库 advisory lock 串行化）**：为测试期的后台 HNSW DDL 与 `TruncateAll` 使用同一约定的 PostgreSQL advisory lock 做互斥串行化（需评估锁 key 与生产路径隔离、持锁时长与超时，确保不会引入新死锁或跨测试锁泄漏）。
- **辅助防线（可与 A/B 配合，不可单独替代根因治理）**：若保留 `pg_stat_activity` 轮询，应将匹配范围收紧补齐 `DROP INDEX CONCURRENTLY` 等并发 DDL，并处理好锁顺序与轮询超时失败关闭（fail-closed）语义。
- **禁止做法**：禁止靠加长固定 `sleep` 盲等赌时序；禁止在 CI 自动重跑测试掩盖 `40P01`；禁止把 `TestEnsureHNSWIndexRunPG` 加 `t.Skip` 或缩小 `-count`；生产锁序变更未经 `Arc` 批准不得混入测试修复 PR。

## 验收标准

- [ ] **修复前失败证据**：PR 附在基线代码（`748218c` 或修复前 commit）上运行 `go test -tags=integration -p 1 -count=2 ./internal/repo` 触发 `40P01` 的失败日志/JSON 片段或 CI 失败 run 链接，说明运行轮数与命中轮次（证明“修复前失败、修复后通过”）。
- [ ] **稳定性压测证据**：修复后在真 PG17 独立 `_test` 库上，`internal/repo` 包连续运行 `-count=5`（至少 3 个独立进程轮次，或等价 `-count=10+` 无重跑）全部通过，`0` 个 `40P01`、`0` 个 `too many clients`、`0` 个 `sql: database is closed`。
- [ ] **全量准出门禁验证**：在合法 URL `TEST_DSN`（库名含 `_test`、装有 `git`）真 PG17 环境下，`go test -tags=integration -p 1 -count=2 ./...` 全量退出码 `0`（与 `DEF-E02-01` 修复汇合后验证，不得跳过 `DEF-E02-01`），且 skip 守门无白名单外跳过（白名单仅 `TestSQLiteSchemaCoversModels`）。
- [ ] **异步 HNSW 功能未破坏**：`TestEnsureHNSWIndexRunPG` 等既有 HNSW 专项用例保持通过，索引最终正确建成（`indisvalid` 等按代码契约），未因新增钩子/锁导致死锁或后台任务永久挂起。
- [ ] **隔离与 race 安全**：相关包 `go test -race` 通过；若新增测试专用暂停/恢复/drain 接口，不得改变 `cmd/server` 生产默认并发语义，接口边界由 `Arc` 与 `woodpecker` 书面确认。
- [ ] **纪律合规**：无 `t.Skip`、无断言删除/放宽、CI 无测试自动 retry；PR 目标 `dev`、含 1 页并发方案设计说明并经 `Arc` 批准、`web/` 零改动、通过 `woodpecker` 审查与非作者 `Approve`。

## 关联与排期

- 关联任务：`E-02`、`B-05`（HNSW 热路径演练 `REL-07` 也依赖 HNSW 并发安全）、`EXIT-03`；同期缺陷：`DEF-E02-01`。
- 建议负责人：后端 A（`testdb`）主修，`Arc` 审方案；QA 在共享/CI PG 独立复测 `-count=2`。
- 时限：D3（2026-12-30）优先方案评审并立项，D4（2026-12-31）12:00 前 PR 合入 `dev`。
```
