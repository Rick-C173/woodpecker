# R1 基线收敛、分支模型、Bundle 处置与迁移冻结书面技术意见

> **任务归属**：`G-01`（系统架构师协作职责）/ 迭代计划 §10.1 系统架构师第 2 项交付；为 `G-02`、`G-04` 及全部 `feat|fix|test|docs/r1-*` 分支提供技术裁决依据。
> **出具人**：系统架构师（Arc）。
> **核验时点与性质**：本意见于 D1 前沙箱预检期基于**只读**远端抓取（`git ls-remote`、`git fetch`、`git merge-tree` 内存合并模拟、`git archive` 临时导出）出具，未推送远端、未修改工作区业务代码、未切换工作区分支。**D1/D2 实际执行前必须由运维/项目经理重新执行 `git ls-remote` 复核下列 SHA 是否仍为最新远端值。**
> **决策边界**：本文给出架构师明确技术结论与推荐选项；PR #15 正式合并/关闭、ruleset 变更、tag 操作需仓库 owner（`Rick-C173`）或获授权维护者执行（计划 §10.1「需要仓库管理员配合的动作」）。本文不含敏感凭据与漏洞利用细节，可入库公开跟踪。

---

## 1. 一页结论速览

| 议题 | 架构师书面结论（明确选项，不含糊） | 关键依据（均已实测核实） |
|---|---|---|
| **PR #15 / `main` / `dev` 收敛路径** | **采纳方案 A**：先将 PR #15（head `73d89f2`）以 **Merge commit** 合入 `main`，再将 `main` 以 **Merge commit** 合回 `dev`；**禁止**对这两步使用 Squash merge 或 Rebase merge。D1 方向确认即可并行开展 `G-02` 文档与测试代码，不等 D2 全部合完才动工。 | `origin/main@29e50da` 是 `origin/dev@748218c` 的祖先（`main` 领先 0 个提交、落后 228 个）；`73d89f2` 已通过 `dace44e` 进入 `dev` 但未进 `main`。G-01 验收硬指标要求 `73d89f2` 同时是 `main` 和 `dev` 祖先——Squash/Rebase 会产生新 SHA，使 `git merge-base --is-ancestor 73d89f2 origin/main` **必然失败**。已用 `git merge-tree` 实测两步合并均无冲突，回合后 `dev` 文件树与 `DEV0` **字节级一致**（tree OID 同为 `bbd60132a128d58b84dcc109e196fb5967904a5b`）。 |
| **分支模型与合并策略** | `dev` 是唯一日常集成分支，`main` 只接受基线收敛、发布 PR（`dev -> main`）和获批 hotfix；日常分支一律 `feat\|fix\|test\|docs/r1-<任务ID小写>-<短描述>` 从**最新 `origin/dev`** 切出。**收敛/发布 PR 用 Merge commit；日常任务 PR 合入 `dev` 统一用 Squash merge。** 立即封禁把 `trae/agent-*` 分支作为开发起点或直接提 PR 合入 `main`/`dev`。 | 计划 §4.0、§7.2、RK-01。收敛/发布 PR 若 Squash 会切断真实祖先关系、在 `main`/`dev` 之间制造重复补丁；日常任务分支生命周期 ≤3 工作日、无跨支祖先依赖，Squash 保持单任务单提交可回溯。 |
| **新发现的 3 个未合入 `origin/dev` 分支** | 计划 §0.2「未合并分支数 0」在计划编制后**已不再成立**。本次核验发现 3 个 2026-12-25 23:16–23:33 推送的 `origin/trae/agent-*` 分支含 `origin/dev` 之外的提交。处置：① 迭代计划入库文件按规范路径提 PR 合入；② 根目录团队计划草稿由 PMO 裁定去留与归位，不直接合主干；③ **`trae/agent-c6c1661619568557` 严禁直接合并**：它基于旧 `main`、触碰 `web/` 3 个文件、与 `dev` 有 **7 个文件冲突**，须先冻结合并、只读盘点有效增量后重写为基于 `origin/dev` 的小 PR。 | 本次 `git merge-base --is-ancestor` 与 `git merge-tree --write-tree` 实测（详见 §4）。证明 RK-01 基线漂移正在实时发生，必须在启动会立即宣贯。 |
| **两份 Bundle 处置** | **先备份到团队私有存储并广播 SHA-256 → 再通过普通 PR 移除版本库跟踪（untrack）+ `.gitignore` 增加 `*.bundle` → 不改写公开历史、不强推。** 两份 bundle 都不含任何 `origin/dev` 之外的提交，均属冗余过期快照（分别落后 `DEV0` 19 个和 1 个提交）。提醒：移除跟踪合入后，协作者 `pull` 时本地 clean 的已跟踪文件会被 Git 一并删除，所以**先备份和通知是硬前置**，`git rm --cached` 并不能保护未备份的其他成员。 | 两个 bundle 的 `refs/heads/dev`（`dace44e`、`13a2d08`）均为 `origin/dev` 祖先，`git rev-list --count <head> --not origin/dev` 均为 **0**。当前 `.gitignore` 未忽略 `*.bundle`。详见 §5。 |
| **迁移 `schema.up.sql` 与 `0001`–`0005` 冻结** | **维持全部 6 个嵌入迁移文件 100% 字节冻结，只增不改。** 任何修复从 `schema_0006_<描述>.up.sql` 起编号；任何增量迁移一旦合入 `dev`（或被共享测试库/他人本地库应用）即立即追加进冻结清单，禁止改名或改字节。**严禁往 `migrations/` 提交 `.down.sql` 文件。** 行尾由 `.gitattributes` `*.sql text eol=lf` 锁定。 | `internal/database/database.go:151–216` 按文件名比对 `applied_migrations.checksum` 的 SHA-256，不匹配报 `ErrMigrationMismatch` 拒绝启动且不重跑；兼容白名单 `legacyBaselineChecksums` 在 `database.go:205` 写死只对 `name == "schema.up.sql"` 生效，**不能给 `0001`–`0003` 兜底**。详见 §6 与 `r1-guardrails.md` §1。 |

---

## 2. 当前分支与提交拓扑事实（截至本次只读核验）

### 2.1 关键引用值

| 引用 | 提交 SHA | 说明 |
|---|---|---|
| `origin/main`（`origin/HEAD`） | `29e50da03b868edebc887ad1996933b1adb0f855` | PR #14 合并提交（2026-12-21 17:38:24 +0800）；**不包含** `73d89f2`，也不包含 `migrations/schema_0004_*`、`migrations/schema_0005_*` |
| `origin/dev`（`DEV0`） | `748218cbf93268b49878db714be52533218a5ef7` | 提交信息 `feat: update workspace`（在 `dace44e` 基础上新增根目录 `woodpecker-dev.bundle`） |
| PR #15 `head` / `origin/fix/backend-review-2026-12-25` | `73d89f2f16cc7fd32dcaf3ea0b81f943f324b936` | PR #15 `state=open, merged=false, base=main`，GitHub API 报告 `mergeable=true` |
| PR #15 祖先链 | `73d89f2` ← `3c9bfdc` ← `9f2a83a` ← `2861f20` ← `686a988` | `73d89f2` 是 `origin/dev` 的祖先（merge commit `dace44e`），**不是** `origin/main` 的祖先 |
| `origin/dev` 与 `origin/main` 左右差集 | `git rev-list --left-right --count origin/main...origin/dev` = `0  228` | `origin/main` 是 `origin/dev` 祖先（`d1dc8ac Merge branch 'main' into dev` 已将 `main` 合入 `dev`），`main` 没有任何 `dev` 缺失的提交 |

`DEV0` 局部拓扑摘要（`git log --graph --oneline` 摘要）：

```text
* 748218c  feat: update workspace                     (origin/dev, 仅新增根目录 woodpecker-dev.bundle)
*   dace44e Merge branch 'fix/backend-review-2026-12-25' into dev
|\
| * 73d89f2  test(testdb): PG 清表前取消并等待残留的后台 HNSW CIC 避免 40P01 死锁   (PR #15 head)
| * 3c9bfdc  test(repo): 在真 PG 集成测试中覆盖 HNSW 后台建索引与幂等路径
| * 9f2a83a  fix(review): 处理 PR #15 审查发现与首轮 CI 门禁失败
| * 2861f20  fix(review): 修复后端评审报告（2026-12-25）中的安全、并发与交付问题
* |   d1dc8ac Merge branch 'main' into dev
|\ \
| |/
|/|
| * 29e50da Merge pull request #14 from Rick-C173/dev   (origin/main)
```

其他基线事实：
- `73d89f2` 对应的 CI run `51797802969` 据 PR #15 审核评论 `6508357729` 为 **6/6 success**（`workflow-lint`、`lint`、`backend`、`postgres`、`race`、`web`）；但 `748218c` 末端在 GitHub check-runs 中无记录，因为 `.github/workflows/ci.yml:4–5` 的 `push.branches` 只有 `[main]`（`G-04` 负责改为 `[main, dev]`）。
- 当前沙箱工作区检出在本地分支 `trae/agent-59ec0c0ec07fd345`，HEAD 为旧 `main@29e50da`，落后 `DEV0` 的后端评审修复与 `schema_0004/0005`。**本工作区 HEAD 不可直接作为 R1 开发起点**；本批架构师文档全部以新增文件方式交付，SHA 清单与代码行号均从 `origin/dev@748218c`（`git archive` 到临时目录）读取核验。

### 2.2 方案 A 的合并模拟验证（只读、可复现）

在完整历史（`--deepen` 解除浅克隆边界后）下使用不触碰工作区与引用的 `git merge-tree --write-tree` 模拟：

1. 合并 `origin/main@29e50da` 与 `73d89f2`：退出码 **0（无冲突）**，产生树对象 `470567784c1e937a3254401257f9ea219017c362`。
   - 该树与 `origin/dev@748218c` 比较：`git diff --stat 47056778 origin/dev` 输出仅一行 `woodpecker-dev.bundle | Bin 0 -> 4877708 bytes`。也就是说 PR #15 合入 `main` 后的代码内容，与 `origin/dev`（除根目录多余 bundle 外）**完全一样**。
2. 将上述合并提交（模拟为 commit `C1`）再合并进 `origin/dev@748218c`：退出码 **0（无冲突）**，结果树为 `bbd60132a128d58b84dcc109e196fb5967904a5b`，与 `origin/dev@748218c` 自身的 tree OID **完全相等**（`git diff origin/dev <结果树>` 为空）。

**技术推论**：方案 A 执行完成后（bundle 清理前），`origin/dev` 的文件字节与 `DEV0` 完全一致——这意味着 `migrations/*.sql` 的 SHA-256 不变、评审修复源码行号不变；`73d89f2` 和 `29e50da` 同时成为 `origin/main` 与 `origin/dev` 的祖先；不需要任何 rebase 或强推。若 bundle 清理 PR 先或后合入 `dev`，差异也仅是删除两个 `.bundle` 文件与修改 `.gitignore`，SQL 字节依然不变。

---

## 3. PR #15 / `main` / `dev` 收敛执行方案（推荐方案 A 的操作级规程）

### 3.1 为什么选方案 A 而不选方案 B，以及为什么禁止 Squash / Rebase

- **方案 B（关闭 PR #15、直接提 `dev -> main` 同步 PR）的副作用**：`73d89f2` 虽然最终能通过 `dev` 进入 `main` 的祖先链，但 PR #15 会被标为 `closed (not merged)` 而非 `merged`，与 PR #15 已有正式审核记录（评论 `6508357729`）与 `CI run 51797802969` 的对应关系被弱化；且 `dev` 比 `main` 多出的 228 个提交里包含 `748218c` 引入的根目录 `woodpecker-dev.bundle`，直接 `dev -> main` 会把 4.88 MB 二进制 bundle 一并带进 `main`（若 bundle 清理尚未先合入 `dev`）。方案 A 则精确把 `73d89f2` 评审修复送入 `main`，不带入根目录 bundle，保留 PR #15 正式 merged 历史。
- **禁止 Squash / Rebase 合并 PR #15 和回合同步 PR**：
  - Squash 会把 4 个提交压成一个新 SHA，Rebase 会重写成 4 个新 SHA，二者都使 `73d89f2` 不在 `main` 的祖先链中，`git merge-base --is-ancestor 73d89f2 origin/main` 返回非零，**直接违反 G-01 任务级验收第 2 条**；并且由于 `dev` 已包含原 `73d89f2`，之后再把 `main` 回合 `dev` 时，Git 会因为两边修改同一批代码而触发大量「内容重复/冲突」。
  - Merge commit 保留真实父指针，是唯一能同时满足「`73d89f2` 成为 `main` 祖先」和「`main` 回合 `dev` 零源码冲突」的方式。

### 3.2 方案 A 标准操作步骤（供有权限维护者 / 运维执行）

> 前置检查：先跑 `git ls-remote origin refs/heads/main refs/heads/dev refs/pull/15/head` 确认仍是 `29e50da` / `748218c` / `73d89f2`；若任一已变，暂停并按新 SHA 重新评估，不盲执行。

1. **步骤 1 — 合 PR #15 到 `main`**（仓库 owner 或获授权维护者在 GitHub PR #15 页面或 `gh` 执行）：
   - 合并方式选择 **Create a merge commit**（在仓库 Settings → Pull Requests 中不要关闭 Merge commit 能力；若团队希望防止误操作，可在合并后恢复日常 PR 默认 Squash 按钮，靠本规程约束收敛 PR）。
   - 审核与保护现状：`protect-main` 当前未配置必需状态检查（据审核评论 `6508357729`）；PR #15 已有 `73d89f2` 的 6/6 CI 绿记录。注意 GitHub self-approve 限制：作者 `Rick-C173` 不能用同一账号 APPROVE 自己的 PR，PR #15 审核记录当时以 `--comment` 留存。若合并前临时启用了「Require approving review」，须由**非作者人类 reviewer** 点 Approve（或按 `G-04` 规则记录明确审批补偿），不能作者自批。
   - 合并后验证：`origin/main` 变为新 merge commit `M_main`，`73d89f2` 与 `29e50da` 均为 `M_main` 祖先。
2. **步骤 2 — 将 `main` 回合到 `dev`**：
   - 从最新 `origin/dev` 切一个短生命周期同步分支提交 PR（符合禁直推原则）：
     ```bash
     git fetch origin
     git checkout -b chore/r1-g-01-sync-main-into-dev origin/dev
     git merge --no-ff origin/main -m "merge: R1-G-01 回合 main（含 PR #15）到 dev 完成基线收敛"
     git push -u origin chore/r1-g-01-sync-main-into-dev
     ```
     然后向 `dev` 提 PR，同样使用 **Merge commit** 合入（不要用 Squash！Squash 回合虽然单次 tree diff 可能为空，但会让 `main` 的 merge commit 仍不在 `dev` 祖先里，下一次 `dev -> main` 发布 PR 时依然背着未合祖先包袱）。
   - 若 GitHub 上直接把 `main` 作为 head 提 PR 到 `dev`（`base=dev, compare=main`）也可行，只要合并按钮选 **Create a merge commit**。
3. **步骤 3 — bundle 清理 PR（与步骤 1/2 解耦，可并行准备）**：
   - 从最新 `origin/dev` 切 `fix/r1-g-01-untrack-bundle`，只改 `.gitignore` 与移除两个 `.bundle` 跟踪（详见 §5），向 `dev` 提 PR，普通 Squash 或 Merge 均可（它不携带需要保留祖先语义的旧提交，但本批治理 PR 用 Merge 也完全干净）。
4. **步骤 4 — 全新 clone 基线验收与《R1 基线锁定记录》回填**：
   - 记录对齐后的 `origin/dev` 新完整 SHA 到计划附录 §11.3 与《基线锁定记录》（由 PMO 回填，D2 12:30 前）。
   - 在全新空目录 clone 并检出该 SHA（不要用本沙箱基于旧 `main` 的工作区冒充全新 clone）：
     ```bash
     git clone https://github.com/Rick-C173/woodpecker.git /tmp/wp-r1-verify
     cd /tmp/wp-r1-verify
     git checkout <对齐后 origin/dev 完整 SHA>
     git merge-base --is-ancestor 73d89f2f16cc7fd32dcaf3ea0b81f943f324b936 origin/main && echo "73d89f2 in main OK"
     git merge-base --is-ancestor 73d89f2f16cc7fd32dcaf3ea0b81f943f324b936 origin/dev  && echo "73d89f2 in dev OK"
     go build ./...
     go test -count=1 ./...
     # 复算 6 个冻结迁移文件 SHA-256 与 r1-guardrails.md §1 逐一比对：
     sha256sum migrations/*.sql
     ```
     预期：`go build ./...` 与 `go test -count=1 ./...` 退出码均为 0（计划 §0.3 已在 `DEV0` 干净导出实测通过），6 个迁移 SHA-256 与冻结清单完全一致。
5. **分支保护衔接**：`G-04`（D3 12:00 合入、D3 完成首批 7 个必需检查）落地前，`main`/`dev` 的 ruleset 保护可能尚不完整。在 `G-01` 完成到 `G-04` 生效之间的窗口期，**任何人不得直接向 `main` 或 `dev` push**，全部走 PR；运维在 D1 18:00 前先导出 `protect-main` 现状备份。

---

## 4. 分支模型裁决与新发现未合并分支的处置

### 4.1 分支角色、命名与合并方式矩阵（裁决版）

| 分支类型 | 命名规则 | 从哪里切出 / PR 目标 | 合并方式 | 生命周期与纪律 |
|---|---|---|---|---|
| 集成分支 `dev` | 固定 `dev` | — | 只接受 PR 合入（禁直推、禁 force push、禁删除） | 本轮唯一日常集成分支；`ci.yml` 在 `G-04` 后监听 `dev` push 与全部 PR |
| 准发布分支 `main` | 固定 `main` | — | 只接受 PR 合入；只接受基线收敛、M4 `dev -> main` 发布 PR、经 Arc+Pdm 批准的紧急 hotfix | 禁止任何日常 R1 任务 PR 以 `main` 为 base |
| 日常任务分支 | `feat/r1-<任务id小写>-<短描述>`、`fix/r1-...`、`test/r1-...`、`docs/r1-...`（文档/纯测试底座可用 `docs/r1-g-02-guardrails` 等） | 一律 `git fetch origin && git checkout -b <branch> origin/dev`；统一 PR 到 `dev` | **Squash merge**（一个任务一个提交），合并后删除远端任务分支 | 目标寿命 ≤3 个工作日；开工 1 个工作日内开 Draft PR；非生成代码有效 diff ≤400 行（`docs/docs.go`、lockfile 除外，超出写明不可拆分理由） |
| 基线/发布同步分支 | 临时 `chore/r1-g-01-*`（或直接在 GitHub 用 `main` / `dev` 互提） | `main` → `dev` 回合；`dev` → `main` 发布 | **Merge commit（严禁 Squash/Rebase）** | 保留完整提交祖先，避免下次同步重复冲突 |
| 平台快照分支 | `trae/agent-*` | **禁止**作为 R1 开发起点；**禁止**直接作为 head 提 PR 到 `main`/`dev` | 不进入合并流程 | 仅为 Agent 环境自动快照；远端已存在的按 §4.2 一次性清理归档，不批量强删他人未盘点分支 |

补充纪律：
- **同步最新 `dev` 的方式**：在自有未共享分支可 `git rebase origin/dev` 或 `git merge origin/dev`；对已推送共享/他人共同开发的分支**只准 `git merge origin/dev`**，绝不 rebase 后强推（计划 §7.2）。注意 rebase 自有分支后 force push 到远端同名个人分支也可能影响已拉取该分支的审查者，R1 统一推荐 `git merge origin/dev`，简单且不改 SHA。
- **`web/` 零改动红线**：R1 不改 `web/` 下任何文件（含 `web/e2e`、`web/src/api/openapi.json`、`web/src/api/schema.d.ts`、`web/nginx.conf`）。注意 `web/src/api/openapi.json` 与 `schema.d.ts` 由前端 `gen:api` 生成，即使后端改了 Swagger 注解，若前端生成产物变化，本轮处理方式是：**后端仅改不影响前端 TS 契约的 Swagger 描述/注解**（如 B-04 完善 SSE 事件文字说明，改后跑 `swag init` 只提交 `docs/docs.go` 且确认 `git diff` 不含 `web/`），若某改动必然改变 `web/` 生成文件，必须停下来找架构师裁决，**不允许顺手把 `web/` 文件提交进 PR**。PR 提交前自检命令：`git diff --name-only origin/dev...HEAD -- web/` 输出必须为空。
- **提交信息**：Conventional Commits + 任务 ID，如 `test(testdb): R1-E-02 PG 测试库名包含 _test 硬拦截`、`docs(design): R1-G-02 技术护栏与迁移冻结清单`；提交信息不写真实密钥、私密 URL 或个人机器绝对路径。

### 4.2 本次核验发现的 3 个未合入 `origin/dev` 分支（计划外实时风险，须 D1 立即处置）

计划 §0.2 记录「抓取全部远端分支逐一检查，未合并分支数为 0」是**计划编制时点（22:45 前后）**的事实。本次核验重新 `git ls-remote` 并抓取全部远端分支后，发现 3 个在 **23:16–23:33（Asia/Shanghai，计划编制之后）** 由 `traeagent` 推送的远端分支，全部从旧 `main@29e50da` 切出，各含 1 个 `feat: update workspace` 提交未进入 `origin/dev`：

| 远端分支 | Head SHA（提交时间 +0800） | 相对 `origin/dev` 的独有改动 | 与 `origin/dev` 的 `git merge-tree` 结果 | 架构师处置裁决 |
|---|---|---|---|---|
| `origin/trae/agent-ba0a57b6c7941f17` | `8943e1dae0f85328042607a3680fe6b1396981a5`（2026-12-25 23:33:08） | 新增 `docs/iteration/round-1-iteration-plan.md`（1338 行，SHA-256 `4c52da2a92f626990ac91a16dcccc684c931c1096a97282e4d46fbd9e854752a`，与共享计划逐字节相同） | `rc=0`（无冲突，纯新增文件） | **内容可保留，但走规范路径入库**：不直接以 `trae/agent-*` 分支提 PR；由 PMO 或指定后端从最新 `origin/dev` 切 `docs/r1-g-01-iteration-plan`，将 `docs/iteration/round-1-iteration-plan.md` 原样放入（保留原 SHA-256 或按计划维护规则注明变更记录）提 PR 合入 `dev`。合入后删除/归档该 `trae/agent-ba0a...` 远端分支。 |
| `origin/trae/agent-d922cd1b51fe675e` | `1ca32cedfe1ebea40df0b7221853944840dbfe1f`（2026-12-25 23:16:44） | 新增根目录 `woodpecker_software_team_plan.md`（697 行） | `rc=0`（无冲突，纯新增文件） | **不直接合入主干**：位置与命名不符合 §7.1「计划与进度摘要放 `docs/iteration/`」规范，且需先确认与 `round-1-iteration-plan.md` 的关系（是否过期草稿/重复）。PMO 在 D1 12:00 前裁定：有独立保留价值则移到 `docs/iteration/` 下规范命名并通过 PR 合入；否则仅留分支/tag 归档引用，不合代码主干。 |
| `origin/trae/agent-c6c1661619568557` | `591c47a8adda1e2126abbc6141ee32e5aac0ed00`（2026-12-25 23:17:40） | **32 个文件变更（+1801/-99 行）**，含 `cmd/server/main.go`、`docker-compose.yml`、`internal/repo/search.go`、`internal/repo/vector_index.go`、`internal/service/bootstrap.go`、`internal/service/modelcfg.go`、`internal/middleware/ratelimit.go`、`docs/worklog/2026-12-25.md`，以及 **`web/nginx.conf`、`web/src/api/openapi.json`、`web/src/api/schema.d.ts`** | **`rc=1`，7 个文件内容冲突**：`cmd/server/main.go`、`deploy/.env.production.example`、`docker-compose.yml`、`internal/repo/search.go`、`internal/repo/vector_index.go`、`internal/service/modelcfg.go`、`internal/service/search.go` | **冻结直接合并（最高优先级处置）**：① 立即通知 PMO 与该 Agent 会话责任人**停止从 `29e50da` 继续向 `main`/`dev` 推送或提 PR**；② 架构师与后端负责人对其相对 `29e50da` 的 diff 做只读盘点，与 `DEV0`（已含 PR #15 对 `vector_index.go`、`modelcfg.go`、`main.go`、`docker-compose.yml` 等的修复）逐项比对，判定哪些是「旧版重复修复（直接废弃）」、哪些是「PR #15 未覆盖的新增量」；③ 仅对确认有效且符合 R1 范围的增量，由后端工程师**基于最新 `origin/dev` 重写为规范 `fix/r1-...` 小分支**（剥离全部 `web/` 改动，非生成 diff ≤400 行，涉及启动/限流/bootstrap 行为变更按护栏 §6 写 1 页设计说明并过架构师评审）；④ 盘点结论记录到该分支关联 Issue 后再归档分支。**绝不允许用「解完 7 个冲突直接 merge」的方式把旧 `main` 上的重复实现倒灌回 `dev`。** |

> 这 3 个分支正是计划 `RK-01`（「开发者从本地旧 `main@29e50da` 或 `trae/agent-*` 拉分支」）的活体样本。建议 PMO 在启动会第一分钟宣布：**远端分支列表里出现的新 `trae/agent-*` 提交一律视为快照，不是交付分支；看板认领与 PR 只认 `*/r1-*` 分支。**

---

## 5. Bundle 处置技术意见与操作规程

### 5.1 两份 Bundle 的实测档案

| 属性 | 仓内既有 `bundle/woodpecker-dev.bundle` | `DEV0` 新增根目录 `woodpecker-dev.bundle` |
|---|---|---|
| 所在分支 | `main@29e50da` 与 `origin/dev@DEV0` 均存在（blob OID 相同：`c149324a0f9427c467fb23eea6e08a8fdf33c3e9`） | 仅 `DEV0`（`748218c` `feat: update workspace` 引入），`main` 无此文件（blob OID：`d6f0ef401526da38e8cca732d9cbeeba10ce8242`） |
| 字节大小 | 2,219,365 字节（约 2.22 MB） | 4,877,708 字节（约 4.88 MB） |
| 文件 SHA-256 | `a9d03a9f1da8199520a9d2c43b70ecffd9ffc18f57a52d8b2ee079c98ee91f63` | `17425db8e6ec3e41173d95e73d91e1ef6c6a5d50a634170e513e864eef20b8e5` |
| `git bundle verify` 内嵌引用 | `refs/heads/dev` 与 `HEAD` 均指向 `13a2d08cee15dd9fc50c8f39a457990475067ad8`（完整历史，SHA-1） | `refs/heads/dev` 指向 `dace44ec9868fee8b148a982f6a2ee2351caad7f`（完整历史，SHA-1） |
| 与 `origin/dev` 的祖先关系 | `13a2d08` 是 `origin/dev` 祖先；`git rev-list --count 13a2d08 --not origin/dev` = **0**；落后 `DEV0` **19** 个提交（在 PR #15 修复 `2861f20` 之前） | `dace44e` 是 `origin/dev` 直接父提交；`git rev-list --count dace44e --not origin/dev` = **0**；落后 `DEV0` **1** 个提交 |
| 是否含独有代码或 `md/` 私有报告 | 否（所有提交与文件对象均已在公开 `origin/dev` 提交历史中） | 否（同理） |
| 主要危害 | 过期快照陷阱：若有人用它恢复代码，直接丢失 PR #15 安全/并发/迁移修复与 `schema_0004/0005`；每次 clone 永久下载不可压缩 diff 的二进制 | 同上一次提交的工作区快照误入库；每次 clone 多下载 4.88 MB；向团队传递「根目录二进制文件可以随手提交」的错误信号 |

**凭据/敏感面评估结论**：由于两份 bundle 的提交图均为公开 `origin/dev` 历史的真子集（独有提交数为 0），**bundle 没有引入任何公开分支历史之外的隐藏提交或私有 `md/` 文件**。这不等于宣称整个仓库历史绝对没有任何历史遗留凭据——若后续全历史密钥扫描发现真实凭据，按 G-01 规定走密钥泄露轮换流程（轮换/吊销密钥优先于清理文件），但**不能**为了删 bundle 去重写公开 Git 历史。

### 5.2 处置 SOP（严格对齐 G-01，不改写公开历史、不强推）

1. **核实是否约定交付通道并先私有备份**：D1 上午由 PMO/Arc 在团队内确认当前无人依赖 bundle 作为跨机代码交接通道。从上述技术证据看，仓库代码同步已完全走 GitHub `origin/dev` 远端，bundle 没有必要继续跟踪。
2. **备份到私有存储并公布 SHA-256**：
   - 把两份 bundle 原样复制到团队私有文件存储（带访问控制，**不要**推到公开网盘或公网 artifact），目录权限受限；在基线锁定记录里只写私有备份位置编号和 §5.1 的两个 SHA-256，便于任何人按哈希校验找回。
3. **理解并规避 `git rm --cached` 的常见误解（重要技术澄清）**：
   - `git rm --cached <file>` 只在你**执行该命令时**保留本地磁盘文件；但一旦提交并合并进 `dev`，远端 tree 中该文件已被删除，**任何协作者执行 `git pull` / `git merge` 时，Git 都会把其工作区中处于 clean 状态的该跟踪文件一并删除**。`--cached` 不能保护其他成员未备份的本地文件！
   - 因此真正保护他人文件的机制是**「先备份到私有存储 + 合并前 ≥2 小时在团队群/看板广播通知所有人本地备份」**（计划 G-01「不直接物理删除他人未备份文件」的正确落地方式）。提交本身用普通删除/untrack 即可。
4. **普通 PR 停止跟踪并忽略**：
   - 从最新 `origin/dev` 切分支 `fix/r1-g-01-untrack-bundle`：
     ```bash
     # 确认已备份后执行（git rm 提交效果与 git rm --cached 后 commit 在仓库 tree 上相同）
     git rm woodpecker-dev.bundle bundle/woodpecker-dev.bundle
     ```
   - 在 `.gitignore` 的 `# local dev artifacts` 区块追加：
     ```gitignore
     # Git bundle 快照属本地交接/备份产物，不入库（历史跟踪文件已由 G-01 普通 PR 移除）
     *.bundle
     ```
     推荐用 `*.bundle` 而非仅 `bundle/`，因为本次根目录 `woodpecker-dev.bundle` 正是放在 `bundle/` 之外才被忽略的（计划 G-01 举例也是 `*.bundle`）。`bundle/` 下清空后 Git 不跟踪空目录，不需要保留 `.gitkeep`。
   - 提 PR 到 `dev`，走 `woodpecker` 审查；验收点：`git ls-files '*.bundle'` 输出为空，`git check-ignore -v woodpecker-dev.bundle bundle/any.bundle` 命中 `*.bundle`，`go build ./...` 通过。
5. **禁止事项**：
   - 不执行 `git filter-branch` / `git filter-repo` / BFG 清理历史 bundle，不 force push `main`/`dev`（计划 §1.3 非目标与 G-01 验收明确禁止）；
   - 不把 bundle 复制进 `docs/`、CI artifact 或 RC 发布包（RC 制品只含 `R-03` 规定的 4 平台二进制 tar.gz、镜像 tar.gz、`SHA256SUMS`、`build-info.json`）；
   - 跨机临时传递工作区补丁统一改用 `git format-patch` / `git diff` 文本补丁或经评审的 PR 分支，不传递二进制 bundle 快照。

---

## 6. 迁移 `schema.up.sql` 与 `schema_0001`–`schema_0005` 冻结技术意见

### 6.1 冻结裁决与不可替代理由

**裁决：`migrations/schema.up.sql` 与 `schema_0001`–`schema_0005` 共 6 个文件自 `DEV0` 起永久冻结，不允许修改哪怕一个字节（包括注释、空格、末尾换行与行尾格式）。** 完整 SHA-256 清单见 `docs/design/r1-guardrails.md` §1（此处不重复粘贴哈希以免两处维护漂移，冻结清单单一事实源放在 `r1-guardrails.md`）。

基于 `DEV0` 源码（`internal/database/database.go`）的硬约束机理：

1. **checksum 机制是「记录即拒改、不重跑」**：`applyMigration`（`database.go:151–181`）对文件内容计算 SHA-256（`migrationChecksum`，`database.go:220–223`），按文件名 `name` 写入 `applied_migrations (name, checksum)`。文件已存在记录时走 `verifyApplied`（`database.go:185–216`）比对 `recorded.String != sum`：一旦不等，返回 `ErrMigrationMismatch`（`database.go:213–214`）并**拒绝启动**，原 SQL 不会重跑。因此改 `0005` 不会让已升级库重新执行清洗，只会让该库以后**再也无法启动新版本二进制**（`docker-compose.yml:44–46` 为 API/Worker 启动自动迁移），而未升级库执行的是新版文件——造成新旧环境 schema/数据语义不可逆分叉。
2. **白名单救不了 `0001`–`0005`（极易误判点，特予澄清）**：
   - `legacyBaselineChecksums`（`database.go:41–45`）的兼容分支在 `database.go:205` 写死了条件 `if legacy, ok := legacyBaselineChecksums[recorded.String]; ok && name == "schema.up.sql"`——**仅对基线文件 `schema.up.sql` 生效**。
   - 因此修改 `schema_0001`～`schema_0005` 中任意一个文件，**没有任何白名单可以豁免**，已应用库 100% 触发 `ErrMigrationMismatch`。
3. **`MIGRATIONS_TRUST_UNCHECKSUMMED=true` 也不是绕过工具**：
   - 该选项（`database.go:67–71,190–200`）只在 `!recorded.Valid`（即 `applied_migrations.checksum` 为 `NULL` 的旧记录）时允许回填 checksum；当记录**已有 checksum 且与文件不一致**时，代码直接进入 `database.go:202` 的 `recorded.String != sum` 分支，**完全不检查 `TrustUncheckedsummed`**。
   - 生产/测试环境严禁把它当常规开关常驻；按 `database.go:198` 提示，仅允许在确认库结构与当前文件一致后临时启动一次回填 `NULL` checksum，随后立即移除。
4. **三份历史基线白名单 checksum 与真实 commit 的映射已实测核对（供 `B-02` 夹具真实性复核）**：

   | `database.go` 中 `legacyBaselineChecksums` 键（`schema.up.sql` 内容 SHA-256） | 标签值 | 对应真实历史 commit 完整 SHA（本次实测 `git show <commit>:migrations/schema.up.sql \| sha256sum` 完全匹配） | 说明 |
   |---|---|---|---|
   | `51df58632a1a294f1d1bb8686db6e3d7617d8beef9d64aaa59f072991748d881` | `5b92a1e` | `5b92a1e00aa2e005a687584c2d7e8023da71ed2a` | 2026-12-04 `chore(db): 合并开发期 SQL patch 回 schema 基线`，标签即提交短 SHA |
   | `65e76991e13bee98b7147258fd1a72208b88dce36aa064156c0a7bf725312076` | `48b776d` | `48b776dbba05fae9e35b90fc4b24e350f1278b30` | 2026-12-05 `feat(vector): 支持不同维度的 embedding 模型共存`，标签即提交短 SHA |
   | `0fdfa65aa29c3c6ddb4322e7b7ffe5eeaca194e825fdbefb25a3d09f2674c026` | `0fdfa65(35c8a6c)` | `35c8a6c2885f0610b06a8a574fa5160a06de06df`（提交 `35c8a6c` 的 `schema.up.sql` 内容摘要恰为 `0fdfa65aa2…`；提交区间 `35c8a6c`～`d62da30`） | **注意：标签里的 `0fdfa65` 是 SQL 文件 SHA-256 的前 7 位，不是提交号**！按提交号去 `git cat-file 0fdfa65` 会找不到对象。提取 `B-02` 第三份历史基线夹具必须用提交 **`35c8a6c`** |

   补充对照：从 `d62da30`（2026-12-21 `fix(db): 合并注释清理时保持已发布基线校验和不变`）起，经 `686a988`、`29e50da`（`main`）直到 `DEV0`，`schema.up.sql` 的 SHA-256 均为 `b1f03b71c33085a770f29158bfba6e2200e5fde785ab9365e3df379025b89620`，从未再变。

5. **`0004`/`0005` 的不可逆业务影响（为何还要配 R-01 备份门禁）**：
   - `schema_0004_message_gen_version.up.sql`：`ALTER TABLE messages ADD COLUMN IF NOT EXISTS gen_version BIGINT NOT NULL DEFAULT 0` 并加列注释（`705` 字节小增量，幂等 DDL，但已记录 checksum，同样禁改）。
   - `schema_0005_review_cleanup_and_comments.up.sql`：**包含不可逆数据改写（UPDATE）**——清洗 `documents.repo_url`、`documents.name`、`audit_logs.detail` 中的 URL userinfo 凭据，清理私有模型条目的 `is_default`，并用 `COMMENT ON COLUMN` 覆盖列注释。userinfo 密码段一旦被正则移除，**SQL 层面无法逆向还原**，唯一回退来源是升级前的数据库备份。本文件当前字节已经过审核评论 `6508357729` 指出的三轮边界修正（去掉 201–500 字合法名称截断、正则排除 `?`/`#` 防误伤 query 中 `@`），**再改 `0005` 本身既违法 checksum 又会把修复变成对旧库的零生效**。若 `B-02` 脏数据测试发现 `0005` 仍有问题（例如 `::jsonb` 边界转换失败），唯一合法路径是新增 `schema_0006_*.up.sql` 做补救/修正（或按 G-02 经架构师评估）。
6. **回滚哲学与 down 文件禁区**：项目无 down 迁移（`README.md`、计划 §1.3）。数据库回滚只有两个合法路径：① 迁移向前修复（新增更高序号的 `schema_000N_*.up.sql`）；② 从升级前经验证的 `pg_dump` 备份恢复（`R-01` 隔离演练）。**严禁在 `migrations/` 根目录新增任何 `*.down.sql` 文件**——`migrations/migrations_test.go:14` 的 `TestMigrationNaming` 要求 `schema.up.sql` 之外的文件全部匹配 `^schema_([0-9]{4})_[a-z0-9_]+\.up\.sql$`，放入 `.down.sql` 会直接让 `migrations` 包单测失败。

### 6.2 新增迁移 `schema_0006_` 起的工程纪律（防止「合并前改、合并后炸」）

- **命名正则**：必须匹配 `^schema_([0-9]{4})_[a-z0-9_]+\.up\.sql$`（描述段小写字母/数字/下划线），四位序号唯一（`TestMigrationNaming` 检查重复序号），文件名字典序必须晚于 `schema_0005_...`。
- **序号分配**：R1 第一个增量从 **`0006`** 开始；多任务并行起草迁移时，先在任务看板/Issue 登记预占序号，后合入 `dev` 的 PR 若序号落后则改号。
- **冻结时点「取最早发生者」**（比「只在合入 main 后冻结」更严格，防止协作者本地库被坑）：
  1. 一旦合入 `origin/dev`，立即冻结，并在下一个包含迁移守卫的 PR 中把新文件名与 SHA-256 追加进冻结清单（清单只增不删）；
  2. 尚未合入 `dev` 但已被部署到共享测试库、或已被其他同事拉取并执行迁移的文件，**同样视为已冻结**——后续修正一律再写下一个序号的新迁移。临时分支未共享、未在任何他人/共享库执行的迁移，才允许在 PR 内 amend。
- **SQL 编写约束**：优先 `IF NOT EXISTS` / `ADD COLUMN IF NOT EXISTS` 等幂等写法并保证在事务内可重入安全（runner 单文件单事务执行，`database.go:153–179`，注意 `CREATE INDEX CONCURRENTLY` **不能在事务块内执行**——若未来 `schema_0006+` 需要并发建索引，不能直接走当前单事务 runner！这是重要的架构限制：当前 `applyMigration` 用 `tx.ExecContext(ctx, content)` 在事务内执行 SQL，`CREATE INDEX CONCURRENTLY` 会报 `cannot be executed from a function or multi-command string / cannot run inside a transaction block`。生产异步建索引已有 `vector_index.go` 后台 CIC 路径；若确需迁移内并发建索引，须先提交架构方案变更 runner，不得直接往 `0006` 塞 `CONCURRENTLY`）。
- **行尾保护**：`.gitattributes` 已有 `*.sql text eol=lf`（`DEV0` 6 个迁移文件均实测 0 个 CR 字节，工作区 `sha256sum` 与 `git show <blob> | sha256sum` 一致）。CI/守卫测试校验 SHA-256 时应在 Git 工作区或 `git show` 字节上计算，且不得修改 `.gitattributes` 中 `*.sql` 的 `eol=lf`。
- **B-02 历史夹具存放隔离**：`B-02` 需要的 3 份历史 `schema.up.sql` 原文保存到 `internal/database/testdata/legacy_<tag>_schema.up.sql`（`testdata` 不参与 Go 构建嵌入），由测试先校验其 SHA-256 等于 §6.1 表中的白名单哈希再使用；**绝不**把历史文件拷进 `migrations/` 目录（否则 `//go:embed *.sql` 会把非 `.up.sql` 之外或不符合命名的文件打进 FS 并触发命名单测失败/执行顺序错乱）。

---

## 7. 风险与回退预案（与计划 RK-01 对齐）

| 场景 | 早期信号 | 止损与回退动作 | 裁决人 |
|---|---|---|---|
| 有人误用 Squash 合并了 PR #15 到 `main`，`73d89f2` 不在 `main` 祖先 | `git merge-base --is-ancestor 73d89f2 origin/main` 非零；`main` 与 `dev` 出现大量重复 diff | **不改写 `main` 历史、不强推**。通过 PR 把 `origin/dev`（其祖先链天然含原 `73d89f2`）以 **Merge commit** 合入 `main`（或在 `main` 上 `git merge` 一个包含原 `73d89f2` 祖先的受控同步 PR），使 `73d89f2` 真实进入 `main` 祖先链并解决可能的 squash 重复 diff | 架构师 + 仓库 owner |
| `main` 或 `dev` 在窗口期被直推或双轨提 PR | 出现 base 为 `main` 的 R1 日常 PR，或 `origin/dev` 意外出现非 PR 提交 | PMO 立即冻结非收敛 PR 合入 `main`；基线偏离分支通过 `merge origin/dev` 拉回基线重跑 CI；`G-04` 提前合入 `dev` 触发与基础 ruleset | 架构师 + PMO |
| 误把 `trae/agent-c6c...` 的 7 冲突分支合入 `dev` | PR diff 出现大量 `web/` 文件、`search.go`/`vector_index.go` 回退 PR #15 修复 | 不 force push；立即开 revert PR 回退该 merge commit（`git revert -m 1 <merge_sha>`），把有效增量改由干净小 PR 重做；按 §4.2 重新盘点 | 架构师 + `woodpecker` |
| 迁移文件被误改导致启动 `ErrMigrationMismatch` | 日志 `迁移文件内容与已应用版本不一致`，`applied_migrations` 中 checksum 与文件不符 | **不改 `applied_migrations` 表硬凑哈希、不设 `TRUST_UNCHECKSUMMED` 蒙混**。立即把误改文件恢复为冻结 SHA-256 对应字节（`git checkout <冻结commit> -- <file>`），把结构变更移到新序号 `schema_0006+` 文件，重跑测试 | 架构师 + 后端负责人 |

---

## 8. 启动会需当场确认与签署的事项（供 PMO 写入 D1 纪要）

1. PR #15 去向确认选择 **方案 A**（Merge commit 合入 `main`，再 Merge commit 回合 `dev`），执行人与仓库 owner 操作窗口（D1 内或 D2 上午固定窗口，最迟 D2 12:00 完成代码基线对齐）。
2. 确认合并策略约定：**收敛/发布 PR 用 Merge commit，日常 `r1-*` 任务 PR 用 Squash merge**；确认 GitHub 仓库允许 Merge commit 不被全局禁用。
3. 确认 §4.2 三个 `trae/agent-*` 分支处置责任人与截止时间（特别是 `c6c166...` 分支的作者/会话联络人与停止推送通知，以及 `docs/iteration/round-1-iteration-plan.md` 的规范入库 PR 负责人）。
4. 确认两份 bundle 已完成私有备份与团队广播，指定 bundle untrack PR 作者与审查人（`woodpecker`）。
5. 确认 `migrations/` 6 文件冻结清单（`r1-guardrails.md` §1）与 `schema_0006_` 起编号规则即刻生效（从 D1 起，即使 `r1-guardrails.md` 正式 PR 在 D2 合入，迁移冻结纪律自本意见出具起即执行）。
