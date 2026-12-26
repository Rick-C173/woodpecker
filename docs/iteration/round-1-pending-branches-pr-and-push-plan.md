# R1 待推送分支 PR 正文与推送命令清单（收口材料 c）

> **范围**：按收口要求覆盖三组流向——① 文档归档分支 `docs/r1-d1-d2-archive`；② 后端 A 的 `feat/e02-testdb-guardrails`；③ `dev → main`（发布/基线收敛同步 PR）。  
> **执行纪律声明**：本次收口**全程未执行任何 `git push`（含 dry-run 外的真实写操作，本次真实 push 为 0）、未调用 `gh pr create` 或任何 GitHub 写 API、未修改任何 ruleset**。以下所有推送与建 PR 命令均为**供有权限账号批准后执行的清单**，当前状态一律标 **待执行**。  
> **安全总规则**：
> 1. **严禁直推共享分支**：任何时候都不要执行 `git push origin dev` 或 `git push origin main`；所有变更一律通过分支 + PR 合入。严禁对共享分支使用 `--force` / `--force-with-lease` 强推。
> 2. **凭据安全**：在具备权限的安全终端执行 `gh auth login`（浏览器或交互式输入 token），不要把 `GH_TOKEN` / Personal Access Token 写进文档、Issue、PR 正文或命令历史明文参数。
> 3. **审查与自审限制**：`woodpecker` 当前无已归属团队的独立 GitHub APPROVE 账号（GitHub 登录名 `woodpecker` 属外部无关账号 `Woody Kitson`，id `1109082`，**严禁邀请或配置进 ruleset**）。所有 PR 按补偿机制执行：`woodpecker` 在 PR 留含被审 commit SHA 的结构化审查意见 + **一名非作者人类 GitHub 用户点 `Approve`**（作者/推送者若与 owner 同为 `Rick-C173` 则不能 self-approve）。

---

## 0. 三组分支远端现状与拓扑实测（截至本次收口 2026-12-26）

| 分支 / 流向 | 本地分支与基线 | 远端当前实测（`git ls-remote origin`） | PR 现状（公开网页实测） | 本清单结论 |
|---|---|---|---|---|
| `docs/r1-d1-d2-archive` | 基线严格取自 `origin/dev = 748218cbf93268b49878db714be52533218a5ef7`；包含 2 个本地提交（公开文档归档提交 + 收口材料提交，提交号以本地 `git log` 为准） | 远端 **尚无** `refs/heads/docs/r1-d1-d2-archive` | 无对应 PR | **需要推分支到远端 + 创建目标 `dev` 的 PR** |
| `feat/e02-testdb-guardrails` | 本地远端跟踪引用 `origin/feat/e02-testdb-guardrails` | 远端**已存在** `refs/heads/feat/e02-testdb-guardrails` = `0e53f74a18fc739ff4c92f529a61b1f7daaf76f5`（3 个提交基于 `748218c`，作者 `Cold-Backend-A`） | **未创建 PR**：GitHub 公开页面嵌入数据实测 `openCount=0, closedCount=15`，无 `#16` PR | 分支代码**已在远端**（与 `0e53f74` 一致则无需重推），**缺的是创建 Draft PR（base `dev`）**。若后端 A 后续追加 D4 提交，给出普通非强推 push 命令 |
| `dev → main` | 远端 `origin/dev = 748218cbf93268b49878db714be52533218a5ef7`；远端 `origin/main = ce4dc4f483772afcf402b329681d2bc818a33aa4`（PR #15 已于 `2026-12-26 12:19` 由 `Rick-C173` 以 merge commit 合入 `main`） | 同左（只读 `git ls-remote` 实测） | 当前 0 个 open PR | `73d89f2` 已是 `main` 与 `dev` 的共同祖先；但 `main` 比 `dev` 多 1 个 merge commit `ce4dc4f`，`dev` 比 `main` 多 3 个提交，且 **`git diff origin/main origin/dev` 目前只有根目录 `woodpecker-dev.bundle`（4,877,708 B 二进制）**。直接合 `dev → main` 会把 4.88 MB bundle 带进 `main`！**必须先清理/治理 bundle 并按 G-01 把 `main` 合回 `dev`**（见 §3 前置门禁） |

---

## 1. 分支 `docs/r1-d1-d2-archive`（PR 目标 `dev`）

### 1.1 推送命令（当前未执行，待有写权限环境执行）

本分支已提交于本地仓库 `/workspace/woodpecker-bl1p35zm`（分支名 `docs/r1-d1-d2-archive`），工作区干净。若该仓库目录被归档/跨机拷贝，也可从随附的完整历史 bundle 或 patch 先恢复分支（恢复方法见收口汇报与 `round-1-d1-d2-archive-manifest.md`）。

```bash
# 在包含 docs/r1-d1-d2-archive 分支的干净仓库中执行（例如本沙箱仓库或 bundle 还原仓）：
git fetch --no-tags origin dev
git checkout docs/r1-d1-d2-archive
git status --porcelain          # 必须输出为空（工作区干净）
git branch --show-current       # 必须输出 docs/r1-d1-d2-archive

# 边界自检：相对基线 origin/dev@748218c 只新增 docs/iteration/*.md，web/ 与 migrations/ 零改动
git diff --stat 748218cbf93268b49878db714be52533218a5ef7...HEAD
test -z "$(git diff --name-only 748218cbf93268b49878db714be52533218a5ef7...HEAD -- web/)" && echo "web/ diff = 0 OK"
test -z "$(git diff --name-only 748218cbf93268b49878db714be52533218a5ef7...HEAD -- migrations/)" && echo "migrations/ diff = 0 OK"

# 推送分支（无 force）并记录远端 tip：
git push -u origin docs/r1-d1-d2-archive:refs/heads/docs/r1-d1-d2-archive
git ls-remote origin refs/heads/docs/r1-d1-d2-archive
```

### 1.2 PR 正文（标题：`docs(iteration): R1 归档 D1-D2 各角色公开交付与收口跟踪材料`）

将下方代码块内容保存为 `/tmp/pr-body-r1-archive.md`（不含外层围栏），供 `gh pr create --body-file` 直接使用：

```markdown
## 任务与追踪

- 任务 ID：`G-01`（计划与基线文档入 `docs/iteration/` 可追踪）及 R1 D1–D2 角色交付收口归档；计划 §7.1 文档分层（公开技术计划与进度文档放 `docs/iteration/`）。
- 关联材料：迭代计划 `docs/iteration/round-1-iteration-plan.md`；归档清单与逐文件 SHA-256 核对表见 `docs/iteration/round-1-d1-d2-archive-manifest.md`。
- 基线：本分支直接从 `origin/dev@748218cbf93268b49878db714be52533218a5ef7` 切出；目标分支为 `dev`（**不目标 `main`，不携带任何 `trae/agent-*` 快照分支代码**）。

## 变更摘要

- 仅在 `docs/iteration/` 下**新增**公开 Markdown 文档，共 26 个文件（**22 份各角色公开源文件逐字节原文归档** + 4 份 PMO 收口/清单文档）：
  - **22 份源文件原文归档（字节与源文件 SHA-256 完全一致，未改写）**：PMO 6 份、产品经理交付 1 份、QA 4 份、后端 B 3 份、架构师公开文档 4 份、运维主报告 1 份、后端 A 已提交技术文档 2 份（`r1-e02-testdb-guardrails.md`、`r1-b03-pg-baseline-plan.md`）、基线主计划 1 份。
  - **4 份收口与清单文档**：`round-1-d1-d2-archive-manifest.md`（来源/SHA-256/排除说明）、`round-1-remaining-todos-closeout.md`（剩余待办跟踪表）、`round-1-def-e02-github-issues-draft.md`（`DEF-E02-01`/`DEF-E02-02` Issue 待建稿）、`round-1-pending-branches-pr-and-push-plan.md`（推送与 PR 清单）。
- **代码零改动**：不修改任何 `.go` 生产/测试代码、不修改 `.github/workflows/`、不修改 `migrations/`、不修改 `.env*` 或 `Dockerfile`。

## 测试与证据

- 纯文档 PR，无生产代码行为变更；归档后执行了脚本化校验：
  - 逐文件核对源文件与归档文件 SHA-256 一致（见 `round-1-d1-d2-archive-manifest.md` 表）；
  - 敏感内容扫描：0 个 P3-8 子项标题或报告原文、0 个私有 ACL 文件内容、0 个真实凭据（仅含测试夹具中的假哨兵串与弱密钥负例字面量）；
  - `git diff --name-only origin/dev...HEAD -- web/` 输出为空，`git diff --name-only origin/dev...HEAD -- migrations/` 输出为空。
- CI 说明：若 GitHub ruleset 尚未启用必需检查（`G-04` 状态），请维护者确认 PR 触发的现有 `ci` 检查（`ci.yml` 的 `pull_request` 无分支过滤，会运行后端既有 CI 检查）；前端 `web` job 仅做既有编译/typecheck 回归，本次无 `web/` 变更。

## 配置、迁移与兼容性

- 无配置项、环境变量或数据库结构变化；冻结迁移 SHA-256 零变化（未触碰 `migrations/`）。
- **读者须知（归档快照时效性）**：部分源文件撰写于 `2026-12-25` 深夜至 `12-26 00:12`（当时 `origin/main=29e50da`、PR #15 为 open、P3-8 原文尚在提取前或 Pdm 预审阶段、E-01 环境未交付）。归档为保持证据原貌**未改动原件字节**；截至本次收口（`2026-12-26`）的最新状态变化（PR #15 已合入 `main`、P3-8 私有提取已完成待 `Pdm` 签署、`feat/e02-testdb-guardrails` 已推远端但未建 PR 等）已在 `round-1-d1-d2-archive-manifest.md` 和 `round-1-remaining-todos-closeout.md` 中单独列表说明。

## 备份、升级与回滚方式

- 无需备份数据库；回滚方式：如本 PR 已合入 `dev` 后需撤销，使用普通 revert PR（`git revert`）回退文档提交，不改写远端历史、不强推 `dev`。

## 风险点与审查请求

1. **无敏感内容入库复核**：请审查者重点抽查归档文档不含 P3-8 子项标题/原文与任何密钥（私有材料仅在受限 ACL 目录，未进入本 PR）。
2. 提交归属说明：`r1-d1-d2-pm-deliverables.md` 取自 git 提交 `09787e5546509ad1709f4a14ab23af20e2296282`（该分支后续快照 `e8f72da` 从工作区移除了此文件，但文件在其父提交中完整保存，且作者声明其为非敏感、可放 `docs/iteration/` 的预审交付稿），已在 manifest 中注明原因供 `Pdm` 确认。
3. `docs/iteration/` 下多份文档交叉引用的相对链接指向同目录归档文件（原 `docs/design/` 来源的 5 份文档按收口要求统一平铺到 `docs/iteration/`），请知悉来源路径已在 manifest 逐行记录。

## 合入前作者/合并人勾选

- [ ] `git diff --name-only origin/dev...HEAD -- web/` 为空，`migrations/` diff 为空；
- [ ] 敏感内容扫描通过（无 P3-8 子项标题/原文、无报告原文、无真实凭据）；
- [ ] `woodpecker` 已在本 PR 留审查意见并写明所审 commit SHA（本 PR 为纯文档，重点审契约/链接与脱敏边界）；
- [ ] 已有 **1 名非作者人类 GitHub reviewer** 点击 `Approve`（禁止作者自审），所有审查对话已解决；
- [ ] CI 触发与必需检查满足当前阶段要求后再合入 `dev`（合并方式按团队统一约定，普通 PR 合入不直推）。
```

### 1.3 建 PR 命令（当前未执行）

```bash
gh pr create --repo Rick-C173/woodpecker \
  --base dev --head docs/r1-d1-d2-archive \
  --title "docs(iteration): R1 归档 D1-D2 各角色公开交付与收口跟踪材料" \
  --body-file /tmp/pr-body-r1-archive.md
# 成功后记录真实 PR URL（https://github.com/Rick-C173/woodpecker/pull/<N>），回填到基线锁定记录与剩余待办表（当前待补，不预编 PR 编号）。
```

---

## 2. 分支 `feat/e02-testdb-guardrails`（Draft PR，目标 `dev`）

### 2.1 分支事实与推送命令（当前未执行任何 push）

**实测事实**：
- 远端**已有** `feat/e02-testdb-guardrails`，tip 为 `0e53f74a18fc739ff4c92f529a61b1f7daaf76f5`（后端 A 撰写文档时本地尚未 push，之后已被推送到远端）。merge-base 与 `origin/dev` 均为 `748218cbf93268b49878db714be52533218a5ef7`。
- 远端分支领先 `origin/dev` 共 3 个提交：
  - `ac7bd5970a1c0d6364a0c067199ae6a110f12285` `test(testdb): 新增测试库护栏与连接生命周期回归测试（E-02）`（先写失败测试）
  - `f1eb3f463091d0c335da4286ccde834667f0284d` `fix(testdb): E-02 拦截非 _test 库并关闭连接池、按 DSN 迁移一次`（最小实现）
  - `0e53f74a18fc739ff4c92f529a61b1f7daaf76f5` `docs(design): E-02 skip 守门说明与 B-03 PG 检索基线执行计划`
- 代码规模：8 个文件（`+1,352 / -4`），含 `internal/testdb/` 3 个生产文件（`guard.go` 新增、`open.go`/`truncate.go` 修改）与 3 个测试文件，以及 2 份 `docs/design/` 文档；**不改 `web/`、不改 `migrations/`、不改 `.github/workflows/`（避免与 G-04 冲突）**。

```bash
# 情况 A（当前实测即此情况：远端已是 0e53f74，无本地追加提交）——无需再 push 代码，直接跳到第 2.3 节建 Draft PR。
git ls-remote origin refs/heads/feat/e02-testdb-guardrails
# 预期输出包含 0e53f74a18fc739ff4c92f529a61b1f7daaf76f5

# 情况 B（后端 A 在本地/自己的工作区对 feat/e02-testdb-guardrails 追加了提交）——普通推送，禁止强推：
git fetch --no-tags origin feat/e02-testdb-guardrails
git checkout feat/e02-testdb-guardrails
git merge-base --is-ancestor 0e53f74a18fc739ff4c92f529a61b1f7daaf76f5 HEAD && echo "Contains remote tip OK"
# 若本地落后于远端（远端有本地没有的提交），先合并远端更新而非强推：
# git merge --no-ff origin/feat/e02-testdb-guardrails
test -z "$(git diff --name-only origin/dev...HEAD -- web/)" && echo "web/ diff = 0 OK"
git push origin feat/e02-testdb-guardrails:refs/heads/feat/e02-testdb-guardrails
# 注意：若服务器因分支保护或历史分歧拒绝非快进 push，绝不加 --force；应 fetch 后 merge 远端分支或另开新分支名推送。
```

### 2.2 Draft PR 正文说明（后端 A 原 Draft PR 正文原文件状态）

- 后端 A 在其文档第 4 行写明当时“未在 GitHub 创建 PR”，并提到本地导出材料“见交付说明”；**经检索共享盘全部公开目录、全部 git 分支与 commit 对象库、GitHub Issues/PR（当前 0 个 open PR、最大编号 `#15`），未找到后端 A 独立保存的《交付报告/交付说明》单文件与《Draft PR 正文》单文件原件**。
- 后端 A 已提交仓库的 `docs/design/r1-e02-testdb-guardrails.md`（已归档至 `docs/iteration/r1-e02-testdb-guardrails.md`）实质完整承载了 E-02 交付技术说明、红绿证据、PG 对拍报告与缺陷台账。
- 下面提供的是 **PMO 依据后端 A 分支真实代码与上述已提交文档整理的“可直接提交的 Draft PR 正文”**（已忠实采用后端 A 的实测数据，不冒充为其本地未共享原文件原文），可直接用于建 Draft PR；独立原文件补交确认已列入 `round-1-remaining-todos-closeout.md`（`TODO-R-03`）。

### 2.3 Draft PR 正文（标题：`[Draft] test(testdb): E-02 测试库防误清护栏、连接生命周期与迁移去重（D1-D2 Draft）`）

将下方代码块内容保存为 `/tmp/pr-body-e02-draft.md`（不含外层围栏）：

```markdown
## 任务与追踪

- 任务 ID：`E-02`（本轮 **D1–D2 阶段 Draft**，对应计划 §10.1 后端 A 第 1 项交付；**不是 E-02 全部 DoD 的最终完成声明**）。
- 目标分支：`dev`（`base = dev`，`head = feat/e02-testdb-guardrails`）。
- 分支基线：`origin/dev@748218cbf93268b49878db714be52533218a5ef7`。
- 关联文档：E-02 护栏说明与 PG skip 守门说明（提交于本分支 `docs/design/r1-e02-testdb-guardrails.md`，归档亦见 `docs/iteration/r1-e02-testdb-guardrails.md`）；B-03 PG 检索基线测量执行计划（本分支 `docs/design/r1-b03-pg-baseline-plan.md`）。

## 变更摘要

本次仅完成 `E-02` 的 D1–D2 最小护栏与连接生命周期范围（3 个提交，提交历史本身可复现“先失败后修复”）：

1. **PG DSN 库名硬拦截（`internal/testdb/open.go`）**：新增 `internal/testdb/guard.go`，用 `pgx.ParseConfig` 解析真实数据库名（支持 URL、百分号编码库名与 `key=value` DSN），不含字面 `_test` 即返回 `ErrUnsafeTestDatabase` 包装错误，**在 TCP 拨号与执行迁移之前拒绝**（查询参数如 `application_name=it_test` 不能伪造绕过）。
2. **`TruncateAll` 清表前硬拦截（`internal/testdb/truncate.go`）**：对非 SQLite `*gorm.DB` 先查 `SELECT current_database()` 校验实际连接库名含 `_test`，不通过则在 `pg_cancel_backend` 与 `TRUNCATE` **之前**直接报错，即使调用方绕过 `OpenT` 直连也不可误清非测试库。
3. **临时人工豁免受控**：仅 `TESTDB_ALLOW_NON_TEST_DB=1`（精确等于 `"1"`）放行豁免；CI 与 Makefile 默认不设置，本 PR 未在 workflow/Makefile 中开启。
4. **PG 连接池关闭治理**：`OpenT` PG 分支注册 `t.Cleanup` 关闭底层 `*sql.DB`（保持返回独立池语义，`t.Cleanup` LIFO 先停 HTTP/worker 钩子再关池）；`Open()` PG 分支返回真实关池 cleanup（供 `internal/repo` `TestMain` 调用）；`PingContext` 或迁移失败路径主动关闭已建池。
5. **按 DSN 进程内迁移一次**：`sync.Map`（key 为 DSN）+ `sync.Once` 缓存迁移结果与错误，并发首次打开同一 DSN 只执行一次 `database.Migrate`（保留库级 `pg_advisory_xact_lock` 跨进程安全）。
6. **测试与文档**：3 个新增测试文件（无 tag 单测 + PG 集成测试）与 2 份技术文档；文档 §6 附有**已实测的 skip 守门参考 Python 脚本**（尚未作为正式 `scripts/` 文件入库，见 D4 收尾清单）。

## 测试证据（均来自后端 A 实测记录，未重跑洗白）

1. **提交顺序红 → 绿证据**：
   - Commit 1（仅测试）`ac7bd597...` 在独立干净 worktree + 全新 `_test` 空库执行 6 个新增测试，**退出码 1（6 个顶层测试全部 `--- FAIL`）**：证明旧代码对非 `_test` 库实际执行了 `TRUNCATE`、未拨号前拦截、连接数线性累积不关池（实测 0→1→2→3）、同一 DSN 重复迁移（8 路并发 8 次迁移）。测试是编译通过后以**断言失败**跑红，不是编译错误伪造。
   - Commit 2（修复）`f1eb3f4...` 后同一组 6 个测试通过。
2. **单元 / race / 集成验证**（详见文档 §3.3）：
   - `go test -count=1 -v ./internal/testdb`（无 tag）：PASS；
   - `go test -tags=integration -count=1 ./internal/testdb`（SQLite）：PASS；
   - 6 个新增测试真 PG `-count=2`：PASS（12 次全过）；`-race` 真 PG：PASS（无 `DATA RACE`）；
   - 真实非 `_test` 库哨兵临时手工验证：库名拦截生效，`applied_migrations` 未创建，哨兵行未删（验证后已清理临时哨兵）。
3. **全量真 PG `-count=1`（本机 PG17.12，pgvector 0.8.0，pg_trgm 1.6，预先生成 `swagger.json` 后）**：
   - 29 个含测试包 `29 pass / 0 fail`；顶层测试 **`604 pass / 0 fail / 1 skip`**，唯一 skip 为白名单 `TestSQLiteSchemaCoversModels`；
   - 连接 `numbackends` 峰值仅 5、结束后 `0`；7 个含 `testdb` 包各只迁移 1 次（合计 7 次，基线非 database 包为 30 次）；`sql: database is closed` / `40P01` / `too many clients` / `panic` 均为 **0**；参考 skip 守门脚本 `rc=0`。
4. **全量真 PG `-count=2`（诚实声明：套件未转绿，但归因于基线已有缺陷）**：
   - 本 PR 治理指标全部达标（两轮合计 `1205 pass / 3 fail / 2 skip`；唯一 skip 仍为白名单用例两轮各 1 次；连接峰值 5、结束后 `0`、无 `closed`/`panic`；迁移次数不翻倍）；
   - **3 个失败已在无改动的干净 `748218c` 基线上复现，且与本次改动无关**，已按任务卡要求登记为缺陷 Issue 候选稿（不跳过、不缩小 `-run`、不在本 PR 顺手改）：
     - **`DEF-E02-01`**：`internal/metrics` 的 `TestMiddlewareCountsRequests`、`TestHelpers` 依赖全局 Prometheus Counter 绝对值，`-count=2` 第 2 轮必失败（`go test -count=2 ./internal/metrics` 无需 PG 即可复现）；
     - **`DEF-E02-02`**：`testdb.TruncateAll` 与后台 HNSW CIC/DROP 存在 TOCTOU 竞态，真 PG 下 `TestEnsureHNSWIndexRunPG` 清表随机报 `40P01` 死锁（`internal/repo` `-count=2` 复现）。

## 留给 E-02 D4（12-31 12:00 前）收尾的事项（本 Draft 不虚报完成）

1. skip 守门正式脚本 `scripts/check_pg_test_skips.py` 入库及口径拍板（文档 §5.2 揭示两个基线冲突须 QA/Arc 拍板：① `postgres` job 未跑 `swag init` 导致 `TestSwaggerPathsUnderAPIPrefix` 额外 skip，建议先 `swag init` 保持白名单仅 1 项；② Go 1.27 对 7 个无测试文件包发无 `Test` 字段的 `Action=skip`，建议用 `go list` 预过滤含测试包，避免包级 skip 误杀）。
2. 在 `G-04` 的 `ci.yml` 改动合入/对齐后，将 skip 守门与 `set -o pipefail` 接入 `ci.yml` 的 `postgres` job（本 PR 刻意不改 `ci.yml` 以避免与 G-04 冲突）。
3. `Makefile` 新增 `integration-pg` 与 `api-e2e` 目标并同步 Makefile 帮助、`README.md`（本 Draft 未改 Makefile/README）。
4. 两个基线缺陷 `DEF-E02-01`、`DEF-E02-02` 单独走缺陷修复 PR 合入后，在 CI `postgres` 与 E-01 共享 PG17 完成 QA 复核的 `-count=2` 对拍报告。

## 配置、迁移与兼容性

- 配置变化：新增**可选临时测试豁免环境变量** `TESTDB_ALLOW_NON_TEST_DB`（默认未设置即严格拦截非 `_test` 库；仅人工临时使用）。CI/Makefile 默认行为更严格（非 `_test` 库直接报错，不再误清共享库）——这是安全加固预期行为变化，D4 正式合入时按 DoD 同步 `CHANGELOG.md` 测试章节说明。
- 迁移文件：`migrations/` **零改动**，`schema.up.sql` 与 `0001`–`0005` SHA-256 不变；`web/` **零改动**。
- `TEST_DSN` 建议统一传 URL 形式（关键字 DSN 虽可被护栏正确解析，但既有 `migrate_it_test.go` 对非 URL DSN 会 skip，CI 应统一 URL 形式）。

## 备份、升级与回滚方式

- 仅影响测试辅助包 `internal/testdb`，不改生产启动迁移逻辑（生产组合根直接调用 `database.Migrate` 不经 `testdb`），不影响线上数据与升级路径。
- 回滚：若合入后发现测试基础设施回归，用普通 revert PR 回退对应 commit（无数据库 schema 变更，无需数据回滚）。

## 风险点与审查请求

1. **CIC 与关池时序**：`t.Cleanup` 在测试结束时关池；正在专用 `*sql.Conn` 上执行的后台 CIC 结束时才释放底层连接，下一次清表仍走既有取消/等待机制。`-count=1` 全量实测 `sql: database is closed = 0`，但请在审查中重点把关是否有长生命周期后台 goroutine 跨测试引用已关闭池的场景。
2. **DSN 解析一致性**：`validateTestDSN` 使用 `pgx.ParseConfig`，与运行时实际连接解析保持一致（避免字符串包含误判）。
3. **`Open()` cleanup 调用方确认**：请检查 `internal/repo` 等 `Open()` 调用方是否已正确接收/调用返回的 cleanup（`TestMain` 已适配的核对结果见后端 A 文档 §3.3）。

## 合入前作者/审查人勾选（Draft 阶段保持 Draft，D4 收尾项齐备后逐项勾选）

- [ ] Draft 阶段测试与文档审查完成（红→绿证据真实可复现，`web/` 零改动）；
- [ ] `DEF-E02-01`、`DEF-E02-02` 已建 GitHub Issue 并指派负责人（Issue URL 回填此处：**待补**）；
- [ ] skip 口径两冲突已获 QA + Arc 书面结论；
- [ ] `G-04` 对齐后 CI `postgres` skip 守门接入、Makefile 目标与 README/CHANGELOG 同步完成；
- [ ] `woodpecker` 已按被审 commit SHA 留审查意见，且 **1 名非作者人类 GitHub reviewer `Approve`** 后，方可去掉 Draft 并合入 `dev`。
```

### 2.4 创建 Draft PR 命令（当前未执行）

```bash
# 注意：在 PR 标题加 [Draft] 只是文字标识；必须用 gh 的 --draft 参数才是在 GitHub 上真正的 Draft PR！
gh pr create --repo Rick-C173/woodpecker --draft \
  --base dev --head feat/e02-testdb-guardrails \
  --title "[Draft] test(testdb): E-02 测试库防误清护栏、连接生命周期与迁移去重（D1-D2 Draft）" \
  --body-file /tmp/pr-body-e02-draft.md
# 建好后记录真实 PR URL 回填到任务卡与待办表（当前为待补，不虚构 PR 编号）。
# 后续 D4 收尾项全部完成、CI 全绿并移除标题中的 [Draft] 后，由作者执行：gh pr ready <PR编号> --repo Rick-C173/woodpecker
```

---

## 3. `dev → main`（同步 / 发布候选 PR，目标 `main`）

### 3.1 当前拓扑硬约束与强制前置门禁（先读再执行！）

截至本次收口实测（2026-12-26）：

- `origin/main = ce4dc4f483772afcf402b329681d2bc818a33aa4`（PR #15 已合入 `main`，merge commit；`73d89f2` 已是 `origin/main` 祖先）。
- `origin/dev = 748218cbf93268b49878db714be52533218a5ef7`（`73d89f2` 也已是 `origin/dev` 祖先）。
- 祖先差异：`git rev-list --left-right --count origin/main...origin/dev` = **`1	3`**（`main` 有 1 个 `dev` 尚无的提交 `ce4dc4f`；`dev` 有 3 个 `main` 尚无的提交）。
- **文件差异**：`git diff --name-only origin/main origin/dev` 实测**只有 `woodpecker-dev.bundle`**（根目录 4,877,708 B 二进制，`dev` 有、`main` 没有）！

**因此直接对当前 `origin/dev` 开 `dev → main` PR 并合入的唯一代码树效果，就是把 4.88 MB 的 `woodpecker-dev.bundle` 提交进 `main`**，这既违背 G-01 bundle 治理目标，又会触发不必要的二进制进主干。

**执行 `dev → main` 前必须全部满足的前置条件（不可跳过）**：
1. `origin/dev` 上已通过 PR 完成 **bundle 治理**（推荐普通 untrack PR：`git rm --cached woodpecker-dev.bundle`（如私有备份确认后再处理 `bundle/woodpecker-dev.bundle`）+ `.gitignore` 加 `*.bundle`；或 owner + Arc 书面签署的白名单说明）。不得未经确认强删他人未备份文件。
2. `origin/dev` 已合入计划/本轮 R1 必要文档（如 `docs/r1-d1-d2-archive` PR 及 `G-02` 护栏文档等）。
3. 已把 `origin/main`（含 `ce4dc4f`）**通过 PR 合回 `origin/dev`**（`main` 与 `dev` 双轨收敛：保证 `git merge-base --is-ancestor origin/main origin/dev` 为真），并复核 `origin/main` 与 `origin/dev` 均含 `73d89f2`。
4. 若是 **M4 正式发布候选 `dev → main` PR**（区别于 M0 收敛同步），还必须通过 `D12` 发布 Go/No-Go 评审（`EXIT-01`–`EXIT-11` 证据齐备、`P0=0/P1=0`、Soak 与文档陌生复跑通过、`release.yml` 全量 dry-run 绿）。

### 3.2 安全准备 `main → dev` 同步分支与前置检查命令（不直推 `dev`/`main`）

以下命令用于把 `origin/main` 合回 `dev` 方向（通过同步 PR 合入 `dev`，不直接 push `dev`）：

```bash
git fetch --no-tags origin main dev
git checkout -b chore/r1-sync-main-into-dev origin/dev
git merge --no-ff --no-edit origin/main
# 说明：当前源码树除根目录 bundle 外两侧一致，预期 merge 自动完成且无代码冲突。
# 若意外出现冲突：立即停止，交 Arc 裁决，不用 checkout --theirs/--ours 盲目覆盖。

# 推送同步分支（不是推 dev 本身）并开 PR 到 dev：
git push -u origin chore/r1-sync-main-into-dev:refs/heads/chore/r1-sync-main-into-dev
gh pr create --repo Rick-C173/woodpecker \
  --base dev --head chore/r1-sync-main-into-dev \
  --title "chore(r1): R1-G-01 将已合入 PR #15 的 main 同步回 dev 收敛基线" \
  --body "任务 G-01 基线收敛：把 origin/main（含 PR #15 merge commit ce4dc4f）合回 dev，保证 main 是 dev 祖先。不含 web/ 改动；请审查确认合入后 git merge-base --is-ancestor origin/main origin/dev 成立。"
```

当 `dev` 上的 bundle 治理 PR、文档 PR 与上述 `main → dev` 同步 PR 都已合入后，执行 **`dev → main` 开 PR 前的强制门禁自检**（任何一条不过就停止，不要创建/合并 `dev → main` PR）：

```bash
git fetch --no-tags origin main dev
# 1. main 必须已是 dev 的祖先（同步已完成）
git merge-base --is-ancestor origin/main origin/dev || { echo "FAIL: main 尚未合回 dev"; exit 1; }
# 2. PR #15 head 同时是 main 与 dev 祖先
git merge-base --is-ancestor 73d89f2f16cc7fd32dcaf3ea0b81f943f324b936 origin/main || exit 1
git merge-base --is-ancestor 73d89f2f16cc7fd32dcaf3ea0b81f943f324b936 origin/dev || exit 1
# 3. diff 中绝不能包含 .bundle 文件，也不能含 web/ 改动
if git diff --name-only origin/main...origin/dev | grep -E '\.bundle$|(^|/)md/|^web/'; then
  echo "FAIL: 发现 .bundle、md/ 私有路径或 web/ 改动，禁止向 main 提此 PR"; exit 1
fi
git diff --stat origin/main...origin/dev   # 人工核对 diff 范围符合本次 PR 意图
```

### 3.3 `dev → main` PR 正文模板（标题按场景区分）

将下方代码块保存为 `/tmp/pr-body-dev-to-main.md`（不含外层围栏）。模板中用 `<...>` 标出的字段在真正提 PR 时填入实测值/链接（本清单不预填假链接）。

```markdown
## 任务与追踪

- 任务 / 阶段：<二选一填写：`G-01 基线收敛同步（M0）` 或 `M4 发布候选合并（D12 Go/No-Go 已通过）`>
- 流向：`dev` → `main`（仅通过 PR 合入，未直推 `main`/`dev`）。
- 基线核对：
  - `origin/main` = `<提 PR 时 git rev-parse origin/main 实测 SHA>`（初始收敛前已含 PR #15 merge commit `ce4dc4f`）
  - `origin/dev` = `<提 PR 时 git rev-parse origin/dev 实测 SHA>`
- PR #15 与祖先检查：`73d89f2f16cc7fd32dcaf3ea0b81f943f324b936` 已为 `origin/main` 与 `origin/dev` 共同祖先；`origin/main` 已是本 PR head `origin/dev` 的祖先（无历史分叉丢失）。

## 变更摘要（从 origin/main...origin/dev 实测摘录）

<用 3–8 条概括本次从 dev 带入 main 的真实文件/功能范围。例如 M0 阶段：入库迭代计划与 D1-D2 公开归档文档、R1 技术护栏文档、bundle untrack 清理（若本批次含）等。严禁把 `.bundle` 或私有 `md/` 带入。>

- 文件统计摘要（粘贴 `git diff --stat origin/main...origin/dev | tail -5` 实测结果）：
  `<粘贴实测 diff --stat 摘要>`
- `web/` 改动检查：`git diff --name-only origin/main...origin/dev -- web/` 输出为 **空**。
- 迁移冻结检查：冻结的 `migrations/schema.up.sql` 与 `schema_0001`–`0005` SHA-256 与 `DEV0` 锁定值一致，变化文件数 = **0**（若有新增 `schema_0006+` 须在此列明并附 `B-02` 测试报告）。

## 测试与 CI 证据

- 本 PR 在 GitHub Actions 上的 `ci` 工作流 run URL：<粘贴真实 Actions run URL，当前未建 PR 故待执行后回填，不预编 run ID>。
- 必需状态检查状态：`<7 个（D3 阶段）或 8 个（D4 后）固定 job 全绿截图/API 导出链接；列出当前阶段 context 名：workflow-lint / lint / backend / postgres / race / web / postgres-rewrite [/ api-e2e]>`
- 若为 **M4 发布候选合并**，另需附：
  - `EXIT-01`–`EXIT-11` 逐项核验表与证据链接（含真 PG `-count=2 ./...` 全绿与 skip 守门 0 违规、`api-e2e` ≥28 顶层方法连续 3 轮全绿、7 组 `REL` 演练 JSON、隔离恢复/回滚演练、`DEF-E02-*` 等缺陷清零、Soak 报告、文档陌生复跑与链接检查、release dry-run 全绿）；
  - `D12` Go/No-Go 签署记录链接与签署人（产品、架构、测试、运维、项目经理）。
  - 若为 **M0 收敛合并**，注明 `Q-02`/P3-8/阶段门禁状态：`P3-8` 签署状态 `<按实际填，引用公开编号 SEC-R1-P38-NN 结论索引，不贴子项标题>`，本合并是否属 M4 准出 `<否/是>`。

## 配置、迁移与兼容性

- 配置/环境变量变化汇总：<无则写“无”；有则逐条列出变量名、默认值变化与 `.env.example` 同步情况（严禁贴任何真实密钥值）>。
- 迁移变化：<无则写“无”；有新增迁移时说明 checksum、无 down 的 forward-fix/恢复策略与升级前强制备份前置>。

## 备份、升级与回滚方式

- 本 PR 为分支合并，不触发生产部署（**生产部署次数 = 0**）。
- 回滚方式：若合入后发现阻断问题，使用普通 revert PR 回退 merge commit（禁止 force-push 或删除已推送 tag）；如涉及数据库结构变更须按 `R-01` 手册执行备份恢复预案（迁移无 down）。

## 风险点、Tag 纪律与审查请求

1. **Tag 纪律**：本 PR 合入 `main` 本身**不触发任何 Release**（`release.yml` 仅由 `v*` tag push 触发）。只有 M4 场景且合入后 `main` CI 全绿时，才由 maintainer 在确认 commit 上打附注预发布 tag `git tag -a v0.2.0-rc.1 -m "v0.2.0-rc.1"` 并推送；**tag 不可变**，失败递增 `rc.N+1`（最迟 D13 11:00 推 `rc.2`），绝不复用/强移 tag，绝不推无后缀正式 `v0.2.0`。
2. **审查要求**：本 PR 目标为 `main`，需 `Arc` 审查基线/发布范围，所有代码/workflow/脚本变更已由 `woodpecker` 按 commit SHA 审查且无未解决 `blocker`；必须有 **1 名非作者人类 GitHub reviewer `Approve`**（若由 `Rick-C173` 账号建 PR，须由另一名具备权限的人类 GitHub 账号 Approve，owner 本人不可 self-approve）。

## 合并人合入前勾选

- [ ] 已运行合并前门禁脚本：`.bundle`、私有 `md/`、`web/` 违规改动均为 0，`origin/main` 已是 head 祖先；
- [ ] CI 必需检查全部 `success`（非重跑洗白）；
- [ ] `Arc` 审查通过，非作者人类 reviewer 已 `Approve`，对话全部 resolve；
- [ ] 合并方式符合团队统一约定（`dev → main` 用 merge commit 保留完整历史与祖先链）；
- [ ] 本次合并未做任何生产部署，未推正式版 tag。
```

### 3.4 `dev → main` 建 PR 命令（前置门禁全过后才执行，当前未执行）

```bash
# 仅在第 3.2 节的前置自检全部通过（无 .bundle / md/ / web/ 改动且 main 已合回 dev）后执行：
gh pr create --repo Rick-C173/woodpecker \
  --base main --head dev \
  --title "<M0 填：chore(r1): R1-G-01 dev→main 基线收敛同步 | M4 填：release(r1): v0.2.0-rc.1 发布候选合并>" \
  --body-file /tmp/pr-body-dev-to-main.md

# PR 审查与 CI 全绿后，由有权限的合并人合并（推荐 merge commit 以保留 dev→main 祖先历史；具体方式以团队约定为准）：
# gh pr merge <PR编号> --repo Rick-C173/woodpecker --merge
# 合并后仅 M4 场景由 maintainer 执行附注预发布 tag（本次未执行）：
# git fetch origin main && git checkout main && git pull --ff-only origin main
# git tag -a v0.2.0-rc.1 -m "v0.2.0-rc.1" <确认的origin/main完整SHA>
# git push origin refs/tags/v0.2.0-rc.1
```

---

## 4. 其它尚未推送到远端的任务分支（补充提示，不属于本次要求写 PR 正文的 3 个分支）

以下工作已在共享盘以 patch 形式交付，但提交只存在于各角色本地沙箱，远端 `refs/heads` 尚无对应分支（已在 `round-1-remaining-todos-closeout.md` 登记为待办）：

- `feat/r1-g-04-ci-gates`（Ops G-04 提交 `886c47b9f69eb98e204999cb203103493d13f0d0`）：补丁与完整 PR 正文在共享盘公开目录 `/home/trae/cold-team/ops-d1-d2/g04/`（`feat-r1-g-04-ci-gates.patch`、`Draft-PR-G-04.md`、`pr-body-only.md`）。需在有写权限环境从最新 `origin/dev` 切 `feat/r1-g-04-ci-gates`、应用补丁后推送并建 `→ dev` 的 PR。
- `feat/r1-e-01-isolated-env`（Ops E-01 提交 `a3144a6d8f4d402e6436c86262b6888083d3bb8f`）：补丁在 `/home/trae/cold-team/ops-d1-d2/test-env/feat-r1-e-01-isolated-env.patch`；按收口要求这些 patch 文件未放入 `docs/iteration/` 文档归档，仍保留在共享盘原目录，供运维/有权限成员应用后走正常 PR 流程。
- `G-02` 护栏与 P3-8 公开状态文档目前随本归档分支 `docs/r1-d1-d2-archive` 一并入 `docs/iteration/`；若架构师希望按原计划路径将 `r1-guardrails.md` 单独放在 `docs/design/r1-guardrails.md` 并在 `docs/design/` 路径追踪，可在此归档 PR 基础上追加一个把该文件复制/移动到 `docs/design/` 的小 PR（需同步修正归档文档内的交叉链接），当前归档按收口要求统一放 `docs/iteration/` 未做移动。
