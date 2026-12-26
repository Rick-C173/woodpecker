# Woodpecker R1《基线锁定记录》v1（D1–D2 本地版）

> **版本**：`v1`（对应计划 `G-01` 交付物《R1 基线锁定记录》与 §10.1 PMO 第 3 项交付；`v2` 将于 `D2` 代码基线对齐后追加新 `origin/dev` SHA）。  
> **编制时间**：2026-12-25 23:40–23:50（Asia/Shanghai，UTC+8，当前沙箱实测时钟；计划正式截止节点为 `D1（2026-12-28）18:00` 基线记录 v1、`D2（2026-12-29）12:30` 新基线 SHA 回填）。  
> **核验方式**：本次由 PMO 在本沙箱对远端执行**只读** `git ls-remote`、`git fetch --no-tags`（仅更新本地 remote-tracking 引用，不改工作区代码、不推送远端）、`git merge-base` / `git diff` / `git show` / `sha256sum` / `git bundle verify` 以及未认证 GitHub 公开 REST API（`curl`）核验；**未合并任何 PR、未改 ruleset、未推 tag、未触碰云机 `47.108.65.68`**。  
> **计划文件**：`/home/trae/cold-team/iteration/round-1-iteration-plan.md`（SHA-256 `4c52da2a92f626990ac91a16dcccc684c931c1096a97282e4d46fbd9e854752a`）。  
> **关联文档**：[启动会预读包与纪要模板](./round-1-d1-kickoff-pack-and-minutes-template.md) · [22 个任务卡清单](./round-1-task-cards.md) · [实际到岗人力确认](./round-1-staffing-confirmation.md) · [风险台账 v1](./round-1-risk-register-v1.md)。

---

## 1. 基线一句话结论

截至本次核验，`origin/main` 仍为 **`29e50da03b868edebc887ad1996933b1adb0f855`**、`origin/dev` 仍为 **`748218cbf93268b49878db714be52533218a5ef7`（`DEV0`）**，**PR #15 仍为 `open` 未合并**；`dev` 已包含 `main` 与 PR #15 head `73d89f2` 的全部代码修复，但多出一个根目录 4.88 MB 的 `woodpecker-dev.bundle` 快照二进制，`main` 尚缺 `dev` 上的 31 组评审修复与 `schema_0004/0005`。**开发基线必须锁定对齐后的 `origin/dev`，严禁从本地 `main@29e50da` 或未合入 `dev` 的 `trae/agent-*` 快照分支切 R1 分支**；对齐后新 `origin/dev` SHA 当前 **待补（D2 12:00 后由 PMO 于 D2 12:30 前回填）**。

---

## 2. 核心分支与提交基线快照（已实测）

| 基线对象 | 完整 SHA / 标识 | 本次核验状态与证据 | 对 R1 执行的约束 |
|---|---|---|---|
| 远端主干 `origin/main` | `29e50da03b868edebc887ad1996933b1adb0f855` | `git ls-remote origin refs/heads/main` 实测为 `29e50da...`；提交信息 `Merge pull request #14 from Rick-C173/dev`，作者 `Rick-C173`，时间 `2026-12-21 17:38:24 +0800`；`git merge-base --is-ancestor 29e50da 748218c` 返回 **0（是 `origin/dev` 祖先，经 `d1dc8ac` 合回 `dev`）** | 当前落后于 `origin/dev`（83 个文件差异，`+4,148/-627` 行，含 `schema_0004`、`schema_0005` 与 31 组评审修复）；**禁止从 `main` 直接开 R1 功能分支** |
| 远端集成分支 `origin/dev`（`DEV0`） | `748218cbf93268b49878db714be52533218a5ef7` | `git ls-remote origin refs/heads/dev` 实测为 `748218c...`；父提交 `dace44ec9868fee8b148a982f6a2ee2351caad7f`（`Merge branch 'fix/backend-review-2026-12-25' into dev`），`748218c` 提交信息 `feat: update workspace`，作者 `woodpecker`，时间 `2026-12-25 22:50:51 +0800` | 本轮代码从**对齐后的最新 `origin/dev`** 切出（`DEV0` 是原始基线参照点）；`DEV0` 尚未合入本轮计划文档（见 §4） |
| PR #15 | 页面：https://github.com/Rick-C173/woodpecker/pull/15 ；head `73d89f2f16cc7fd32dcaf3ea0b81f943f324b936`（分支 `fix/backend-review-2026-12-25`），base `main` | 公开 REST API（`GET /repos/Rick-C173/woodpecker/pulls/15`）实测：`state=open`、`merged=false`、`mergeable=true`；`73d89f2` **已是** `origin/dev@748218c` 的祖先（`merge-base --is-ancestor` 返回 0）；`git diff --stat 73d89f2..748218c` 仅有 `woodpecker-dev.bundle \| Bin 0 -> 4877708 bytes` | **D1 18:00 前必须选定去向（方案 A 或 B），D2 12:00 前完成代码对齐**；杜绝 PR #15 进 `main`、迭代分支进 `dev` 的双轨开发 |
| PR #15 审核记录 | Review ID `6508357729` | 公开 REST API `GET .../pulls/15/reviews` 实测：仅有 `[(6508357729, 'COMMENTED', 'Rick-C173')]`，**无任何 `APPROVED` 审核记录** | 证实 GitHub 同账号 self-approve 限制；R1 不能靠作者评论冒充独立批准（见 §6 与计划 §7.3） |
| PR #15 CI 证据 | Actions run `51797802969`：https://github.com/Rick-C173/woodpecker/actions/runs/51797802969 | 证据来源为计划 §0.2 与审核评论 `6508357729`：提交 `73d89f2` 对应 run 为 **6/6 success**（`workflow-lint`、`lint`、`backend`、`postgres`、`race`、`web`）；`e2e smoke` 为已知历史漂移 **9/9 失败**。本次重查 `73d89f2` check-runs 时未认证 API 触发 rate limit，未重复拉取逐 job JSON，如实标注证据来源 | `73d89f2` 源码有 CI 绿证据；但 `748218c` 末端无 CI run，对齐后的新 `origin/dev` 与 R1 分支仍须在自己分支/PR 上跑绿 |
| `origin/dev@748218c` 的 CI 记录 | Commit `748218cbf93268b49878db714be52533218a5ef7` | 公开 API `GET .../commits/748218c.../check-runs` 实测返回 **`total_count: 0`**；`git show 748218c:.github/workflows/ci.yml` 第 3–8 行实测：`on: push: branches: [main]`、`pull_request:`（无分支过滤）、`workflow_call:` | `dev` push 当前不触发 CI，且 `workflow_dispatch` 尚未加（`G-04` 任务）；但**向 `dev` 提 PR 会触发 `pull_request` CI**，后端 D1/D2 的 `E-02` 可先用 PR 触发 `postgres` CI |
| 远端 tag 与 GitHub Releases | 远端 `refs/tags` / Releases 列表 | `git ls-remote --tags origin` 输出为**空（0 个 tag）**；公开 API `GET /repos/Rick-C173/woodpecker/releases?per_page=10` 返回 **`[]`（0 个 Release）** | 当前不存在历史 `v0.2.0` 或 `rc` tag 冲突；若本轮走 RC 路径，`v0.2.0-rc.1` 将是首个 tag，必须严格打附注预发布 tag 且不可复用 |
| 本 PM 沙箱工作区 | 路径 `/workspace/woodpecker-bl1p35zm`；分支 `trae/agent-a6ff7f0aa0a77a05`；HEAD `29e50da03b868edebc887ad1996933b1adb0f855` | `git status --short --branch` 干净；`git rev-parse --is-shallow-repository` = `true`（`.git/shallow` 含 `29e50da`，故 `main` 本地父链截断，`dev` 历史链完整回到 `29e50da`） | **该工作区 HEAD 就是旧 `main`**，只用于只读核验与存放 PM 文档（`docs/iteration/`）；业务开发须另起干净工作区或 clone 并从对齐后 `origin/dev` 切分支 |

---

## 3. 快照 bundle 核实（`git bundle` 只读实测）

计划指出 `748218c` 相比 PR #15 head 新增了根目录 `woodpecker-dev.bundle`。本次进一步对两个 bundle 做了 `git bundle verify` 与 `git bundle list-heads` 只读检查：

| 路径（均在 `origin/dev@748218c` 中） | 精确字节数 | Git blob SHA-1 | `git bundle verify` | 包含的 ref 与指向 commit | commit 是否在 `origin/dev` 历史中 |
|---|---:|---|---|---|---|
| `woodpecker-dev.bundle`（根目录） | **4,877,708** | `d6f0ef401526da38e8cca732d9cbeeba10ce8242` | 通过（完整历史，hash 算法 sha1，非依赖外部 prerequisite 的 thin 包） | 仅 1 个：`refs/heads/dev` → `dace44ec9868fee8b148a982f6a2ee2351caad7f` | **是**（`dace44e` 正是 `748218c` 的直接父提交，2026-12-25 22:45 将 `fix/backend-review-2026-12-25` 合入 `dev` 的 merge commit） |
| `bundle/woodpecker-dev.bundle` | **2,219,365** | `c149324a0f9427c467fb23eea6e08a8fdf33c3e9` | 通过（完整历史，sha1） | 2 个 ref（同一目标）：`refs/heads/dev` 与 `HEAD` → `13a2d08cee15dd9fc50c8f39a457990475067ad8` | **是**（`13a2d08` 为 2026-12-15 历史 merge commit，是 `748218c` 祖先） |

**事实判读与处置要求**：
1. 两个 bundle 指向的 commit **均已包含在 `origin/dev` 的公开提交历史中**，bundle 内不含指向未公开新提交的分支 ref；结合根 bundle 只比 `dace44e` 多打一个快照文件的时间线，高度符合“跨工作区/沙箱用 git bundle 传递 `dev` 分支后，被 `feat: update workspace` 一并提交入库”的特征。
2. 但这**不等于已获团队正式批准作为交付通道**：按 `G-01` 与 `RK-13`，D1 必须由仓库 owner（`Rick-C173`）与架构师确认是否为约定跨机交付通道。
   - **若非约定通道**：先把 bundle 备份到团队私有存储（私有位置 **待补**），再通过普通 PR 对两处执行 `git rm --cached`（untrack）并在 `.gitignore` 增加 `*.bundle` 规则；**不改写公开 Git 历史、不强推、不直接删除他人未备份文件**。
   - **若确为约定通道**：在 `G-01` 记录白名单理由与存放规范（计划 `EXIT-01` 允许写明“经架构师/owner 批准的保留白名单及理由”，但须防止后续每次 `feat: update workspace` 继续滚动提交新 bundle）。
   - **凭据历史检查**：bundle 内打包的是完整历史树，是否包含历史提交中误提交的密钥尚未做全历史 secret 扫描（**待 G-01 执行人检查**）；若发现真实凭据历史，立即按密钥泄露流程轮换，不能只 `git rm`。

---

## 4. 远端分支合并状态实测（与计划编制时的差异更新）

> **重要差异**：计划 §0.2 编制时实测“未合并分支数为 0”；本次（2026-12-25 晚间）重新执行 `git ls-remote --heads origin` 并对全部远端 heads 执行 `git merge-base --is-ancestor <sha> 748218c`，结果为：**远端共 21 个 branch heads，其中 18 个已合入 `origin/dev`，3 个 `trae/agent-*` 快照分支未合入 `origin/dev`**。

| 未合入分支（remote-tracking ref） | tip 完整 SHA | 提交时间 / 作者 / 说明 | 相对 `main@29e50da` 的变更内容 | 风险与处置建议（PMO 建议，待 D1 确认） |
|---|---|---|---|---|
| `origin/trae/agent-ba0a57b6c7941f17` | `8943e1dae0f85328042607a3680fe6b1396981a5` | `2026-12-25 23:33:08 +0800` / `traeagent` / `feat: update workspace` | 仅新增 `docs/iteration/round-1-iteration-plan.md`（1,338 行）。实测其文件 SHA-256 为 `4c52da2a92f626990ac91a16dcccc684c931c1096a97282e4d46fbd9e854752a`，**与共享路径 `/home/trae/cold-team/iteration/round-1-iteration-plan.md` 逐字节完全一致** | **迭代计划本身尚未进入 `origin/dev`/`main`（对应新增风险 RK-16）**。建议在 `G-01` 中从最新 `origin/dev` 切 `docs/r1-g-01-iteration-plan` 分支，将该计划文件（及本轮脱敏后的 PM 跟踪文档）通过正常 PR 合入 `dev`，使主仓 `docs/iteration/` 成为可追踪事实源；合并前统一引用共享路径 + SHA-256 防版本漂移 |
| `origin/trae/agent-c6c1661619568557` | `591c47a8adda1e2126abbc6141ee32e5aac0ed00` | `2026-12-25 23:17:40 +0800` / `traeagent` / `feat: update workspace` | 基于旧 `main@29e50da` 的 32 文件工作区快照（`+1,801/-99` 行），含 `cmd/server/main.go`、`internal/...`、`docs/worklog/2026-12-25.md` 以及 **`web/nginx.conf`、`web/src/api/openapi.json`、`web/src/api/schema.d.ts`** | **典型 `RK-01` 旧 `main` 基线漂移样本且触碰 `web/`**：绝不可直接整体合入 `dev` 或 `main`（既漏掉 `dev` 的评审修复，又违反“不改 `web/`”红线）。请仓库 owner / PMO 在 D1 核查该快照来源，通知属主从最新 `origin/dev` 重新切分支、按需提取非 `web/` 改动并重新评审；不擅自删除远端分支 |
| `origin/trae/agent-d922cd1b51fe675e` | `1ca32cedfe1ebea40df0b7221853944840dbfe1f` | `2026-12-25 23:16:44 +0800` / `traeagent` / `feat: update workspace` | 基于旧 `main@29e50da` 仅新增根目录 `woodpecker_software_team_plan.md`（697 行团队规划报告） | 团队规划报告快照，**不作为 R1 执行排期依据**（R1 排期以 `round-1-iteration-plan.md` 为准；该文建议 4 后端编制也与本轮基准 2 后端不同）。留在原分支作参考，不合入代码主干以免混淆 SSOT |

- **不变的事实**：除上述 3 个新生成的 `trae/agent-*` 工作区快照分支外，其余全部 18 个远端分支（含 `main`、`dev`、`fix/backend-review-2026-12-25` 及所有历史 `feat/*`、`fix/*`、`feature/*` 分支）**均已合入 `origin/dev`**。
- **红线重申**：所有 R1 任务分支必须从对齐后的最新 `origin/dev` 切出，命名 `feat|fix|test|docs/r1-*`，PR 目标 `dev`；禁止在本地 `main`、`trae/agent-*` 快照分支或共享 `dev` 上直接开发提交。

---

## 5. GitHub Rulesets、权限与工具环境现状

### 5.1 Rulesets 实测结果（公开 API）

公开 API `GET https://api.github.com/repos/Rick-C173/woodpecker/rulesets` 返回 **2 个 active rulesets**：

| Ruleset ID | 名称 | 状态 | 覆盖分支 / 规则明细 | 与计划差异及待补项 |
|---|---|---|---|---|
| `28133694` | `protect-main` | `active`（target: `branch`） | `conditions.ref_name.include = ["refs/heads/main"]`、`exclude = []`；rules 包含：`deletion`、`non_fast_forward`、`pull_request`。其中 `pull_request` 参数实测：`required_approving_review_count = 0`、`dismiss_stale_reviews_on_push = false`、`required_reviewers = []`、`require_code_owner_review = false`、`require_last_push_approval = false`、`require_review_thread_resolution = false`、`require_extra_approval_for_unattributed_changes = true`、`allowed_merge_methods = ["merge", "squash", "rebase"]`（API 实拉地址：https://api.github.com/repos/Rick-C173/woodpecker/rulesets/28133694 ） | **已实测确认**：① **没有任何 `required_status_checks`（0 个必需 CI 检查）**；② **要求 0 个 approving review**；③ **未强制解决评审对话**（`require_review_thread_resolution=false`）。须由 `G-04` 在 D3/D4 补齐 |
| `27912683` | `Block force pushes` | `active`（列表接口返回） | **具体 `rules` 与 `conditions.ref_name.include`（覆盖 `dev` 还是 `main`）未获取**：本次查询详情接口时未认证 API 返回 `API rate limit exceeded` | **待补**（不得凭名字猜测它保护哪些分支）：由 `Ops` 在 D1 18:00 前用已认证 `gh` 执行 `gh api repos/Rick-C173/woodpecker/rulesets/27912683` 导出 JSON，并回填到本记录更新版 |
| `protect-dev` | — | **不存在**（公开 rulesets 列表中无 `dev` 专属保护规则集） | 列表接口仅返回上述 2 个规则集；`dev` 是否被 `27912683` 的 `Block force pushes` 覆盖待该规则集详情确认 | 须由 `G-04` 新增/扩展 `protect-dev`（覆盖 `refs/heads/dev`），D3 启用首批 7 必需检查、D4 由 `E-04` 追加第 8 个 `api-e2e` |

### 5.2 权限与本沙箱工具环境（实测）

| 项目 | 实测结果 | 影响与待补项 |
|---|---|---|
| GitHub 认证与权限 | `/usr/bin/gh` 存在，但 `gh auth status` 输出 `You are not logged into any GitHub hosts`；环境中未为 `gh` 设置 `GH_TOKEN`；公开 `curl` 可访问公开数据但受未认证 rate limit 限制 | 当前沙箱**无法**直接创建 Milestone `R1`/Issues/Project、修改 ruleset、合并 PR #15 或推送 tag。上述动作的 URL 与结果一律 **待补**，须预约仓库 owner `Rick-C173` 窗口或由具权限者执行 |
| `woodpecker` 审查身份 | 本环境未核实 `woodpecker` 是否拥有独立 GitHub 机器人/账号及 repo 权限 | **待补**（`woodpecker` D1 16:00 前交审查协作方式说明；`Ops` D1 18:00 前核实）。若无独立 APPROVE 权限，采用“`woodpecker` 结构化审查意见（绑定 commit SHA）+ 非作者人类 reviewer Approve”双要件 |
| 语言与脚本运行时 | `go version go1.27.0 linux/amd64`；`python3` 版本 `Python 3.13.5` | 满足 Go 1.27 与 Python 3 标准库脚本要求 |
| 本机缺失工具 | `docker`、`psql`、`redis-server`、`golangci-lint`、`swag`、`actionlint` 均不在 PATH（`which` 无结果） | 本 PM 沙箱不能本机起 PG/Redis/容器；`E-02` 真 PG 验证走 GitHub `postgres` CI job 或运维 `E-01` 隔离环境；`swag` 重生成需在具备工具环境执行 `swag@v1.16.6` |
| 云机 `47.108.65.68` | **未做 SSH 探测或任何变更**（无授权凭据且遵循非破坏原则） | 主用/备用环境选型 **待补**，由 `Ops` 按 `E-01` D1 勘察、D2 12:00 自测交付、D2 18:00 QA 独立验收 |
| `DEV0` 构建与测试结果来源 | 本次 PMO 未切换业务分支重跑全量 Go 测试；引用计划 §0.3 在 `origin/dev@748218c` 的 `git archive` 干净导出副本（`go1.27.0 linux/amd64`）已实测记录：`go build ./...`、`go test -count=1 ./...`、`go vet ./...`、`go test -tags=integration -p 1 -count=1 ./...`（默认临时 SQLite）均**退出码 0**；确定性合成评测 `recall@5=1.00/MRR=1.000`（正交基向量模拟，非真实语义质量） | 上述“通过”是**计划编制时的干净 `DEV0` 实测**；`G-01` 对齐后的新 `origin/dev` SHA 仍须在**全新 clone / 干净导出目录**重跑 `go build ./...` 与 `go test -count=1 ./...` 并记录退出码（见 §8） |

---

## 6. 冻结迁移清单与历史基线夹具核验

### 6.1 `DEV0` 迁移链 SQL 冻结清单（SHA-256 实测，供 `G-02` / `B-02` / `EXIT-03` 直接使用）

在 `origin/dev@748218cbf93268b49878db714be52533218a5ef7` 上，对 `migrations/` 顶层全部 **6 个迁移链 `.sql` 文件**执行 `git show <sha>:<file> | sha256sum` 实测如下（**自本基线起只增不改，结构修复只能新增 `schema_0006_*.up.sql` 及以后序号，绝不允许改这 6 个文件任何字节**）：

| 序号 | 文件路径（相对仓库根目录） | 字节数 | 实测 SHA-256 |
|---|---|---:|---|
| 基线 | `migrations/schema.up.sql` | 44,122 | `b1f03b71c33085a770f29158bfba6e2200e5fde785ab9365e3df379025b89620` |
| 0001 | `migrations/schema_0001_upgrade_20261210.up.sql` | 3,286 | `cff2f3591c4efd442a567ee16e41a731495617f0c50434bffbc56a11dc107006` |
| 0002 | `migrations/schema_0002_continuation_heartbeat.up.sql` | 478 | `8af6e8f3f361c188d27fa742350a2fb17e67e56b6d7fc0a714a67c6e260a3855` |
| 0003 | `migrations/schema_0003_add_column_comments.up.sql` | 350 | `6d39cbfbb3539bd0a373f18f63ddef56f4873e7b6ca74ddcabb131f77d91eb13` |
| 0004 | `migrations/schema_0004_message_gen_version.up.sql` | 705 | `886b8b7b241b43103b10c9d1d5d298a8ba0332a15fd4b0ecd1cf3b4136912f52` |
| 0005 | `migrations/schema_0005_review_cleanup_and_comments.up.sql` | 2,701 | `386993e249f54362cea49286b6bf11f2851708f82b8a39d6f4283551f00a219a` |

**目录内其他文件边界说明**（避免把非迁移链文件误当冻结 SQL 或因漏看漏查）：
- `migrations/` 下另有 `migrations.go`（702 B，嵌入加载逻辑）、`migrations_test.go`（1,469 B）、`migrations/seed/seed_dev.sql`（2,948 B）、`migrations/seed/seed_e2e.sql`（1,328 B）。它们不属于 `applied_migrations` 迁移链，不纳入上述 6 个文件的 checksum 比对；但 `migrations.go` 属核心迁移代码，改动须经架构师与 `woodpecker` 审查，且不得通过修改嵌入逻辑绕过 checksum。
- `seed_e2e.sql` / `scripts/seed_e2e.go` 使用弱口令种子（`root/root`），在 `E-01` 共享/公网测试环境与 `E-04` 黑盒测试中**明令禁用**，测试引导必须走 `BOOTSTRAP_MODE=env` + 强随机密钥 + 公开管理 API。

<a id="legacy"></a>

### 6.2 历史 `schema.up.sql` 白名单与第 3 份夹具的“非 commit 号”陷阱（已实测）

核对 `DEV0` 的 `internal/database/database.go`（`legacyBaselineChecksums` map）白名单与实测历史文件哈希：

| 白名单标签 | 可提取的完整 Git commit（已实测存在） | 提取路径 | 要求 SHA-256 | 本次实测结果 |
|---|---|---|---|---|
| `5b92a1e` | `5b92a1e00aa2e005a687584c2d7e8023da71ed2a` | `migrations/schema.up.sql` | `51df58632a1a294f1d1bb8686db6e3d7617d8beef9d64aaa59f072991748d881` | **一致（通过）** |
| `48b776d` | `48b776dbba05fae9e35b90fc4b24e350f1278b30` | `migrations/schema.up.sql` | `65e76991e13bee98b7147258fd1a72208b88dce36aa064156c0a7bf725312076` | **一致（通过）** |
| `0fdfa65(35c8a6c)` | **`35c8a6c2885f0610b06a8a574fa5160a06de06df`**（提交时间 `2026-12-21 16:59:21 +0800`） | `migrations/schema.up.sql` | `0fdfa65aa29c3c6ddb4322e7b7ffe5eeaca194e825fdbefb25a3d09f2674c026` | **一致（通过）** |

> **给后端 B（`B-02` D2 18:00 夹具清单）的关键防踩坑提示**：  
> `0fdfa65` **不是 git commit SHA**，而是该历史 `schema.up.sql` 的 SHA-256（`0fdfa65aa29...`）的**前 7 位十六进制前缀缩写**（因此白名单注释写 `0fdfa65(35c8a6c)`，即“校验和标签 `0fdfa65`（对应提交窗口从 `35c8a6c` 起）”）。本次已实测 `git rev-parse 0fdfa65^{commit}` 报“未知的版本或路径”，GitHub commits API 查询 `0fdfa65` 也返回 `No commit found for SHA: 0fdfa65`。  
> 该基线窗口为 `35c8a6c2885f0610b06a8a574fa5160a06de06df`（16:59:21，`schema.up.sql` SHA-256 = `0fdfa65...`）起，到 `d62da30942deb25b9a19d750a2c80a8cf5386502`（17:05:09，`schema.up.sql` 已恢复为当前基线 `b1f03b71...`）前约 6 分钟。因此第 3 份夹具必须用 **`35c8a6c2885f0610b06a8a574fa5160a06de06df`** 提取，提取命令与校验如下（注意本机是浅克隆，D2 提取时若本地缺更早 commit 需先 `git fetch --no-tags --depth=300 origin` 或临时完整 fetch 到本地临时对象库，**测试中不得运行时联网 fetch**）：

```bash
git show 5b92a1e00aa2e005a687584c2d7e8023da71ed2a:migrations/schema.up.sql > legacy_5b92a1e_schema.up.sql
git show 48b776dbba05fae9e35b90fc4b24e350f1278b30:migrations/schema.up.sql > legacy_48b776d_schema.up.sql
git show 35c8a6c2885f0610b06a8a574fa5160a06de06df:migrations/schema.up.sql > legacy_0fdfa65_35c8a6c_schema.up.sql
sha256sum legacy_*_schema.up.sql
# 期望依次严格等于：
# 51df58632a1a294f1d1bb8686db6e3d7617d8beef9d64aaa59f072991748d881
# 65e76991e13bee98b7147258fd1a72208b88dce36aa064156c0a7bf725312076
# 0fdfa65aa29c3c6ddb4322e7b7ffe5eeaca194e825fdbefb25a3d09f2674c026
```

---

## 7. PR #15 / `main` / `dev` 收敛路径与 Squash Merge 验收陷阱

### 7.1 拓扑现状（ASCII 摘要）

```text
origin/main:
  ... ──> 29e50da03b868edebc887ad1996933b1adb0f855  (Merge PR #14 from dev，此后 origin/main 无新提交)
             \ (作为第二父提交合入 dev)
origin/dev 主线：
  ... ──> 686a988 ──> d1dc8ac (Merge branch 'main' into dev)
                       │  父提交 = (686a988e..., 29e50da...)
                       └──> dace44e (Merge branch 'fix/backend-review-2026-12-25' into dev)
                             │  父提交 = (d1dc8ac..., 73d89f2...)
                             │           ↑ 第二父为 73d89f2f16cc7fd32dcaf3ea0b81f943f324b936 (PR #15 head)
                             └──> 748218c (= origin/dev DEV0，唯一父提交 dace44e，差异仅根目录 woodpecker-dev.bundle)

精确父子关系（本次 git rev-parse <commit>^1 ^2 实测）：
- d1dc8ac 父提交 = (686a988e4d4d6ac4c422dadbde269edd435de03b, 29e50da03b868edebc887ad1996933b1adb0f855) → main@29e50da 已合入 dev；
- dace44e 父提交 = (d1dc8ac207ac08cbbcc86025722dda233acac69b, 73d89f2f16cc7fd32dcaf3ea0b81f943f324b936) → PR #15 head 已合入 dev；
- 748218c 唯一父提交 = dace44ec9868fee8b148a982f6a2ee2351caad7f → DEV0 与 PR #15 head 源码同源，仅多根目录 bundle。
```

### 7.2 方案 A / 方案 B 执行路径与负责人

- **方案 A（计划推荐）**：先将 CI run `51797802969` 已绿的 PR #15（head `73d89f2`）合入 `main`，再把 `main` 合回 `dev`（或从 `main` 向 `dev` 发同步 PR），保留 PR #15 `merged` 正式历史。  
  - 执行人：仓库 owner `Rick-C173`（或有权限 maintainer）合并 PR；`Ops` 操作、`Arc` 审核拓扑、`Pmo` 记录与更新基线。  
  - 时间：`D1 18:00` 完成去向决策与合并窗口预约，`D2 12:00` 前完成代码对齐。
- **方案 B（备选）**：经仓库 owner 与架构师同意，关闭/取代 PR #15（评论注明被何 `dev -> main` 同步 PR 取代），立即提交 `dev -> main` 同步 PR 合入。  
  - 完成标准不变：`origin/main` 必须包含全部 `73d89f2` 后端源码修复，`origin/dev` 不落后；bundle 治理与计划文档入库通过独立 `→ dev` PR 完成，禁止混入 `web/` 改动。

### 7.3 ⚠️ 必须在 D1 拍板的验收口径冲突：`squash merge` 与 `is-ancestor 73d89f2` 不兼容

PMO 在核对 `G-01` 任务卡验收条款与 `protect-main` 配置时发现一处**技术口径陷阱**，提请架构师与仓库 owner 在 D1 明确选择（PMO 不替架构师做技术决策）：

- **事实 1**：`G-01` 任务级验收要求“用 `git merge-base --is-ancestor` 复核 PR #15 head `73d89f2` 同时为 `origin/main` 与 `origin/dev` 祖先”。
- **事实 2**：`protect-main` 实测 `allowed_merge_methods = ["merge", "squash", "rebase"]`；计划 §7.2 又建议“合入 `dev` 采用 Squash merge（推荐）或普通 merge commit，D1 由架构师/仓库 owner 统一指定一种”。
- **冲突后果**：如果对 PR #15（或 `dev -> main`）采用 **Squash merge**，GitHub 会在目标分支生成一个**全新 SHA** 的压缩提交，原提交 `73d89f2` **不会成为 `origin/main` 的祖先**，届时 `git merge-base --is-ancestor 73d89f2 origin/main` 即使代码完全一致也会返回非 0，导致 `G-01` 验收“假失败”。
- **建议裁决项（写入启动确认纪要决策栏）**：
  - **选项 T1（保 `is-ancestor 73d89f2` 原验收不变）**：PR #15 合入 `main`（及必要的同步合并）使用 **merge commit（`--merge`）** 保留原始提交祖先；`dev` 日常任务 PR 是否 squash 由架构师另行统一（日常任务 squash 不影响 `73d89f2` 祖先，因为它已在 `dev` 历史中）。
  - **选项 T2（全仓统一 squash）**：若架构师/owner 坚持 `main` 也用 squash，则通过计划/验收说明把 `G-01` 中“`73d89f2` 为 `origin/main` 祖先”的校验口径书面改为**树等价 / patch 等价校验**（例如验证合入后 `origin/main` 的源码树包含 `73d89f2` 全部改动且 `git diff` 无后端源码缺失），同时保留 `73d89f2` 为 `origin/dev` 祖先的 `is-ancestor` 校验，并由 `Arc` 与仓库 owner 签字记录。
  - 当前状态：**待架构师与仓库 owner 决策（待补结论）**。

---

## 8. 对齐后新基线 SHA 回填区（D2 12:30 前完成，当前待补）

> 填写规则：只有 `G-01` 的 PR #15/main/dev 代码对齐实际在远端完成后才填写真实 SHA，**严禁预填猜测值**。D2 12:00 对齐完成，PMO 最迟 **D2（2026-12-29）12:30** 回填本表并同步至计划附录 §11.3（通过普通 PR 或本地回填记录更新，链接见归档纪要）。

| 回填字段 | 当前值（v1，2026-12-25） | D2 回填目标值 | 回填人 / 截止 |
|---|---|---|---|
| 对齐后的新 `origin/dev` 完整 SHA | **待补**（G-01 尚未在远端执行；原始 `DEV0` = `748218cbf93268b49878db714be52533218a5ef7`） | `<D2 12:00 后 git ls-remote origin refs/heads/dev 的 40 位 SHA>` | 项目经理 / `D2 12:30` |
| 对齐后的新 `origin/main` 完整 SHA | **待补**（原始 `origin/main` = `29e50da03b868edebc887ad1996933b1adb0f855`） | `<D2 12:00 后 git ls-remote origin refs/heads/main 的 40 位 SHA>` | 项目经理 / `D2 12:30` |
| PR #15 最终处置 | `open`、未合并（`merged=false`） | `<方案 A：已 merged（附 PR #15 链接与 merge commit SHA）；或方案 B：已关闭，由 PR <编号/链接>（dev -> main）取代>` | 项目经理 / `D2 12:00`（`D1 18:00` 先记去向决策） |
| 合并方式（merge commit / squash） | `protect-main` 允许 `merge/squash/rebase`，未统一指定 | `<T1 merge commit / T2 squash + 验收口径变更说明>` | 系统架构师 + 仓库 owner / D1 确认时 |
| 计划文档入库 `dev` 的 PR 链接 | 仅在 `origin/trae/agent-ba0a57b6c7941f17`（`8943e1d`）与共享路径存在，`origin/dev` 中**不存在** | `<PR 链接及合并 commit SHA>` | 项目经理 / `D2 12:00`（随 G-01 入库） |
| bundle 处置方式与 PR/白名单结论 | 两个 bundle 均在跟踪中（见 §3），用途待 owner 确认 | `<已 untrack + .gitignore PR 链接 / 或 owner+Arc 批准的保留白名单记录>`；私有备份位置（若备份）：**待补** | 项目经理 + 运维 + 架构师 / D2 |
| 新基线干净环境构建/测试复验 | 未对“新对齐后 SHA”执行（仅计划对 `DEV0` 实测通过） | `<在全新临时 clone 检出 <新 origin/dev SHA> 后：go build ./... exit=<n>；go test -count=1 ./... exit=<n>；go vet ./... exit=<n>；执行时间>` | 后端代表执行 + 项目经理记录 / `D2 18:00`（或明确 CI run 证据替代口径由 Arc 确认） |
| 祖先与 `web/` 边界复核输出 | — | `<git merge-base --is-ancestor 73d89f2 <新 origin/dev>（结果）；git diff --stat 29e50da..<新 origin/dev>；个人分支 -- web/ 检查公告>` | 项目经理 + 后端代表 / `D2 12:30` |

### 8.1 新基线核验命令模板（D2 执行，非本轮已运行）

```bash
git ls-remote origin refs/heads/dev refs/heads/main
NEW_DEV=<填入对齐后 origin/dev 完整 SHA>
git fetch --no-tags origin "$NEW_DEV"
git merge-base --is-ancestor 73d89f2f16cc7fd32dcaf3ea0b81f943f324b936 "$NEW_DEV" && echo "PR15 head in dev: OK"
# 若选 T1（merge commit）：另执行下面这行并须返回 0（若选 T2 squash，则按 Arc 批准的树等价校验执行）
# git merge-base --is-ancestor 73d89f2f16cc7fd32dcaf3ea0b81f943f324b936 origin/main

TMPDIR_CHECK=$(mktemp -d /tmp/r1-baseline-verify-XXXXXX)
git archive "$NEW_DEV" | tar -x -C "$TMPDIR_CHECK"
(cd "$TMPDIR_CHECK" && go build ./... && go vet ./... && go test -count=1 ./...)
echo "clean tree verify exit=$?"
# 清理仅限本次 mktemp 自建目录：
rm -rf "$TMPDIR_CHECK"
```

---

## 9. 基线签署记录（对应计划 §11.4 A，未签一律标“待签署”）

```markdown
## R1 范围与基线签署记录（v1）
- 计划文件标识：round-1-iteration-plan.md SHA-256 = 4c52da2a92f626990ac91a16dcccc684c931c1096a97282e4d46fbd9e854752a（入 dev 后补 commit SHA：<待补>）
- 迭代日期：2026-12-28 至 2027-01-15（有效工作日数：14；公司额外放假通知确认：<待补 / 无额外放假>）
- 原始基线提交：origin/dev = 748218cbf93268b49878db714be52533218a5ef7；origin/main = 29e50da03b868edebc887ad1996933b1adb0f855
- 对齐后基线提交：origin/dev = <D2 回填，当前待补>；origin/main = <D2 回填，当前待补>；PR #15 去向 = <待决策/待执行>
- 合并方式口径：□ T1 merge commit 保祖先  □ T2 squash（验收口径同步调整说明：<待补>）
- 人力确认：Be = 2 人（后端 A 与后端 B 各 1 人，2.0 FTE 基准；后端 B 为新建 Agent「后端开发工程师 B」）；Qa = <待确认，基准 1.0 FTE>；Ops = <待确认，基准 ≥0.6 FTE>；
  Arc = <待确认，基准 ≥0.4 FTE>；Pdm = <待确认，基准 ≥0.4 FTE>；Pmo = ≥0.4 FTE（PMO Agent 执行）；Alg = 0（默认不参与，Q-02 启动时再确认）
- 人力预案选择（§2.3）：☑ 增派第 2 名后端（**已决定并执行**：2026-12-25 用户拍板增派并已新建 Agent「后端开发工程师 B」，Be 恢复 2.0 FTE / 28.0 人日，后端缺口已解除）  □ 延期保范围（不适用）  □ 降级为 R1 内部验证基线（不适用）
- Q-02 属性：□ 硬门禁  □ 条件 Should（按 §1.2 规则）  □ 本轮延期 —— **待产品经理签署**
- 已确认降级/例外（若有，链接对应 CR）：<无（后端已增派恢复完整 RC 范围，无降级例外）>

签署人（角色 + 姓名/账号 + 日期；未签不得由他人代填）：
- 产品经理：**待签署**
- 系统架构师：**待签署**
- 测试负责人：**待签署**
- 后端代表：**待签署**
- 运维代表：**待签署**
- 仓库 owner / 项目发起人（涉及方案 B、T2 squash 口径、降级路径或保留 bundle 白名单时）：Rick-C173 / <签署日期与结论，当前待签署>
- 项目经理：PMO 预置登记 v1（2026-12-25 实测核验完成；D1 18:00 正式锁定归档待确认）
```
