# G-04 Draft PR 交付（补丁与 PR 正文模板）

> 当前沙箱无 GitHub 登录态与 push 权限（`gh auth status` 未登录、`git push --dry-run` 因无凭据退出 128），因此**未在远端创建分支或 Draft PR**，以下给出已用 `git apply --check` 验证可干净应用于 `origin/dev@748218c` 的补丁和完整 PR 正文。  
> 基线：`origin/dev = 748218cbf93268b49878db714be52533218a5ef7`；本地 G-04 提交：`886c47b9f69eb98e204999cb203103493d13f0d0`（分支 `feat/r1-g-04-ci-gates`）。  
> 前置依赖提醒：G-04 卡面写前置 `G-01`。G-01 决定 PR #15（head `73d89f2`，已在 `origin/dev` 祖先链中）去向并稳定 `origin/dev` 后，将本分支 rebase/merge 最新 `origin/dev` 再推送；若 `dev` 新增改动触及 `ci.yml`/`e2e.yml`，重新跑 `actionlint`。

## 1. 有写权限成员执行以下命令即可开 Draft PR（目标分支 `dev`）

```bash
# 在仓库根目录、已完成 gh auth login（且对 Rick-C173/woodpecker 有写权限）的环境执行
git fetch origin dev
git switch -c feat/r1-g-04-ci-gates origin/dev   # 若已有同名分支：git switch feat/r1-g-04-ci-gates && git merge origin/dev

# 方式 A（保留本交付提交）：git am /path/to/feat-r1-g-04-ci-gates.patch
# 方式 B（以当前操作者身份提交，推荐）：
git apply /path/to/origin-dev-to-g04.diff
git add .github/workflows/ci.yml .github/workflows/e2e.yml README.md
git commit -m "ci: R1-G-04 启用 dev push/dispatch 门禁与 postgres-rewrite 并收敛 PR Playwright 路径"

# 推送与开 Draft PR（不要勾 self-approve；不要强推共享分支）
git push -u origin feat/r1-g-04-ci-gates
gh pr create --draft --repo Rick-C173/woodpecker --base dev --head feat/r1-g-04-ci-gates \
  --title "ci: R1-G-04 CI 触发与检查拓扑及 e2e PR 路径收敛（D3 7 门禁）" \
  --body-file /path/to/pr-body-only.md
```

## 2. `pr-body-only.md` 正文（直接复制以下分隔线内内容保存为 `pr-body-only.md`）

---
### 任务 ID
`G-04`（目标 PR：`feat/r1-g-04-ci-gates` → `dev`）

### 变更摘要
1. `.github/workflows/ci.yml`
   - `on.push.branches` 从 `[main]` 改为 `[main, dev]`；保留无分支过滤的 `pull_request`（覆盖 PR 目标为 `dev` 与 `main`）、`workflow_call`（供 `release.yml` 的 `verify` 复用），新增 `workflow_dispatch`（任意候选分支或 RC commit 可独立复跑全部门禁）。
   - 新增**非矩阵、固定 job 名** `postgres-rewrite`：`pgvector/pgvector:pg17` service，库名 `woodpecker_test`，执行 `EVAL_REWRITE=1 go test -tags=integration -p 1 -count=1 -run '^TestRealCorpusRetrievalEvalIT$' ./internal/repo`（`TEST_DSN` 指向该 service）。沿用原断言先转绿，由 `B-03` 在 D4 收紧下限。无 `continue-on-error`。
2. `.github/workflows/e2e.yml`
   - `pull_request.paths` 收敛为仅 `['web/**']`，后端 PR 不再每次必触发已知 9/9 失败的 Playwright `smoke`。
   - 保留 `schedule`（`0 18 * * *` UTC，北京 02:00）与 `workflow_dispatch`；**不加 `continue-on-error`**，真实失败状态原样保留。头部注释写明本轮“不改前端”的显式信号边界与恢复条件（P2-17）。
3. `README.md`：在开发命令节后补 1 段 CI/E2E 信号边界说明（与 `e2e.yml` 头部注释一致；若与 E-02 的 README 开发命令改动产生上下文冲突，rebase 时保留双方新增段落即可）。

### 设计说明（1 页：按 G-02 强制方案评审触发条件）
- **背景**：`origin/dev@748218c` check-runs 实测为 `0`（`ci.yml` push 只监听 `main`），且 `protect-main` 未配必需检查；`e2e` `smoke` 因 `web/e2e` 漂移 9/9 失败，PR 改 `internal/**`/`cmd/**` 等路径即被红灯阻塞。分支保护若直接照抄 `release.yml` 复用调用名（`verify / backend`）会导致必需 context 永不命中。
- **备选方案与取舍**：
  - 方案 A（本 PR 采用）：`ci.yml` 固定非矩阵 `postgres-rewrite` job，PR `smoke` 收敛至 `web/**`，夜间继续跑全量；后端跨层信号由 E-04 的 `api-e2e` 补入 `ci.yml`。
  - 方案 B（弃用）：给 `smoke` 加 `continue-on-error` 或保留在必需检查中——前者掩盖真实红灯且计划明确禁止，后者让后端 PR 永久不可合。
  - 方案 C（弃用）：用 matrix 跑改写与默认评测——matrix 会改变 check-run 后缀，导致分支保护 context 不稳定。
  - 分支保护规则集中 `strict_required_status_checks_policy=false`：避免 `dev` 高频集成分支每次合并都迫使其他 PR 重新 rebase 重跑全套 CI 形成合并串行堵塞；release 冻结期（M4）再评估开启或 merge queue。
- **数据与回滚影响**：仅改 GitHub Actions 触发/检查拓扑与文档说明，不触碰数据库迁移、生产代码、`web/` 或部署脚本。`release.yml` 通过 `workflow_call` 复用 `ci.yml`，因此 tag 发布门禁会同步多跑 `postgres-rewrite`（符合 G-04“PR、push 与 release verify 都覆盖”的意图）；`release.yml` 自身权限/dry-run 改造归 `R-03`，本 PR 不改。
- **失败模式与护栏**：
  - 旧分支 PR（未包含 G-04 的 `ci.yml`）在启用 `postgres-rewrite` 必需检查后，会因尚未合入新 `dev` 而缺该 context → 合并前 `git merge origin/dev` 后即触发新门禁，不绕过。
  - `main` 在 G-01/G-04 同步前若被加上 `postgres-rewrite` 必需检查，基于旧 `main` 的 PR 会缺 context → 按下方“两步启用与分支时序”执行，先 `dev` 后 `main`（`main` 获得含 `postgres-rewrite` 的 `ci.yml` 后再启用其必需检查）。
  - `e2e.yml` 夜间失败仍有告警/记录价值，不冒充合并门禁通过。
- **测试计划与证据**：
  - 已跑（本地 worktree，`origin/dev@748218c`）：`actionlint` v1.7.7（SHA-256 与 CI `workflow-lint` 固定值一致）`actionlint -color` 全仓退出码 **0**。
  - 已跑：`EVAL_REWRITE=1 go test -tags=integration -p 1 -count=1 -run '^TestRealCorpusRetrievalEvalIT$' -v ./internal/repo`（本机无 Docker，走 SQLite 分支）通过，`recall@5=0.88`（原断言 >14 命中满足）；真 PG17 service 分支由 PR CI 的 `postgres-rewrite` job 实测。
  - 开 PR 后验证（贴链接回填到 PR 评论）：① 本 PR 目标 `dev` 且触发 `ci` 7 个 job（含 `postgres-rewrite`）全部 success，作为“PR 目标 `dev` 被覆盖”的实测证据；② 检查 PR checks 列表中 context 为裸 job 名（`workflow-lint` 等），不是 `verify / ...`；③ `workflow_dispatch` 实测注意 GitHub 平台约束——通过 REST/UI/`gh workflow run` 触发手动工作流要求该 workflow 文件已存在于默认分支 `main`（触发时的 `ref` 才可指向 `dev` 或 SHA），因此 `gh workflow run ci.yml --ref main` 与 `gh workflow run ci.yml --ref dev` 须在 `ci.yml` 含 `workflow_dispatch` 的版本同步到 `main` 后执行并回填 run URL（在此之前只声称 `pull_request` 门禁已实测，不虚报 dispatch 已通）。

### ruleset 变更清单（与 `ci.yml` 精确 job 名一致）
- 配置文件与脚本随本交付包放在 `g04/rulesets/`（不入本代码 PR，避免与 workflow 权限窗口耦合；如需入库可放 `docs/runbook/rulesets/` 普通 PR）：
  - 目标：`protect-main`（`refs/heads/main`）与 `protect-dev`（`refs/heads/dev`），`enforcement=active`，`bypass_actors=[]`（默认不允许管理员绕过）。
  - 规则：`deletion`（禁删分支）、`non_fast_forward`（禁 force push）、`pull_request`（禁直推、要求 PR、至少 1 个非作者 approve、`dismiss_stale_reviews_on_push=true`、要求解决评审对话）。
  - **D3 首批 7 个必需 context**（裸 job 名）：`workflow-lint`、`lint`、`backend`、`postgres`、`race`、`web`、`postgres-rewrite`。
  - **D4 第 8 个必需 context**：`api-e2e`（E-04 合入 `ci.yml` 且跑绿后再用 `apply-rulesets.sh --phase d4` 追加）。
  - `woodpecker` 审批补偿机制：经核实 GitHub 用户 `woodpecker`（login `Woodpecker`，id `1109082`）显示名为外部个人 `Woody Kitson`，无证据属于团队；当前 PR 审核记录为作者 `Rick-C173` 的 `COMMENTED` 自评（GitHub 禁止 self-approve）。因此 ruleset 必须要求 **1 名非作者人类 reviewer approve**；`woodpecker` Agent 审查结论以 PR 评论/审查报告链接形式由作者在下方强制勾选项中贴出，二者缺一不可，禁止同账号假审批。

### 两步启用 ruleset 与回滚（需 `Rick-C173` 或仓库 admin 操作窗口）
1. **Step A（G-04 PR 合入前）**：先只启用结构性规则，不启用 `required_status_checks`，避免自锁 G-04 PR 自身：
   `bash g04/rulesets/apply-rulesets.sh --phase d3 --structural-only --apply --out-dir /tmp/ruleset-stepA`
   （管理员窗口先执行一次带 `--ci-yml .github/workflows/ci.yml` 的默认 `--dry-run` 核对输出，再 `--apply`；脚本会先备份现有 rulesets 与经典分支保护到 `--out-dir`）。
2. **Step B（G-04 PR 合入 `dev` 且拿到 7 job 全绿的 commit SHA 后）**：
   - `dev` 先启用 7 必需检查：`bash g04/rulesets/apply-rulesets.sh --phase d3 --verified-sha <全绿commit_SHA> --ci-yml <含新job的ci.yml路径> --apply`
   - `main` 在 `origin/main` 合入包含 G-04 `ci.yml` 的代码（或发布 PR `dev -> main` 头部已含新 `ci.yml` 且合入计划确认后）再启用同一 7 必需检查；启用前脚本会自动核对目标分支远端 `ci.yml` 含对应 job 且 `--verified-sha` 上这些 context 均为 `success`，否则拒绝执行。
3. **经典分支保护核对**：若经典 branch protection（`/branches/{branch}/protection`）与 ruleset 并存，两者取交集生效；备份中如发现经典规则要求 `smoke` 或 `verify / ...` 旧 context，需由管理员同步清理。
4. **回滚**：`bash g04/rulesets/apply-rulesets.sh --restore --backup-dir <审计目录> --apply`（按备份 id 原样 PUT 回变更前配置）。紧急 break-glass 仅限指定维护者、全程审计留痕，24 小时内补说明并恢复原配置。

### 强制检查单
- [ ] 目标分支为 `dev`，无 `web/` 改动
- [ ] `workflow-lint`、`lint`、`backend`、`postgres`、`postgres-rewrite`、`race`、`web` 在本 PR 上全部 `success`（`smoke` 若未触发属预期路径收敛，不加 `continue-on-error`）
- [ ] `workflow_dispatch` 实测链接（在含本改动的 `ci.yml` 到达默认分支 `main` 后回填；D3 未上 `main` 前标注“待 main 同步后验证”，不勾假绿）：`<回填 gh run URL 或待验证说明>`
- [ ] 非作者人类 reviewer 已 APPROVE（非作者 `Rick-C173` 自评）
- [ ] **`woodpecker` 审查记录链接（必填，不可自审冒充）**：`<回填 woodpecker 审查评论/报告 URL 与所审 commit SHA>`

---
