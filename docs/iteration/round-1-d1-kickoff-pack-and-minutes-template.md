# Woodpecker R1 D1 启动会预读包（Kickoff Pack）、认领重排与纪要模板（当前基线版 v2.0）

> **对应计划交付项**：迭代计划 §10.1 `项目经理（Pmo）` 第 1 项「会前预读包」（截止 `D1（2026-12-28）09:30`）与第 2 项「启动会纪要与认领表」（截止 `D1 11:30`），以及 §7.4 会议机制、§7.1 协作载体与 §11.3 回填要求。  
> **版本与编制时间**：`v2.0`，2026-12-27（Asia/Shanghai，UTC+8）。本文件替代 2026-12-25 预置的 v1 正文；v1 原文可用 `git show e22a835128a013e619f1941e8f209d134e312d7b:docs/iteration/round-1-d1-kickoff-pack-and-minutes-template.md` 查验。v1 引用的 [基线锁定记录 v1](./round-1-baseline-lock-v1.md)、[风险台账 v1](./round-1-risk-register-v1.md)、[人力确认 v1](./round-1-staffing-confirmation.md)、[PMO 索引 v1](./round-1-pmo-deliverables-index.md) 均作为 **2026-12-25/26 历史快照**保留备查，凡与本文件冲突的事实一律以本文件（当前基线实测）为准。  
> **当前生效代码基线**：`origin/dev = e22a835128a013e619f1941e8f209d134e312d7b`（与 `origin/main = 5792e28dad9c90e485a0cefe8ed05ea0ef1a67db` **文件树完全相同**，tree `d071a8ed4c2ae821a95c2a74afe6cce4fcbc0f56`）。原始 `DEV0 = 748218c` 与 `main@29e50da` 仅为历史记录，**不得作为分支起点**。  
> **验收人**：产品经理（`Pdm`）、系统架构师（`Arc`）（姓名/GitHub 账号 **待本人于 D1 11:30 前回填**）。  
> **投屏入口**：`D1 10:00` 开场直接投屏 [《D1 开场一页提纲（可直接投屏）》](./round-1-d1-kickoff-opening-onepager.md)，本预读包作逐项备查与签署底稿。  
> **诚实性声明**：本环境**无 Jira/飞书项目、无可用 GitHub Project/看板、无日历系统、无已发生的真实会议**。2026-12-27 经 GitHub API（认证读取）实测：仓库 **Milestone 总数 = 0（未创建 `R1`）、非 PR Issue 总数 = 0、open PR 数 = 0（本材料 PR 创建前）**。凡未创建的 Milestone/Issue/日历邀请/私网服务 URL 一律标 **`待补`**，本地替代载体明确写出；绝不虚构链接、不伪造已开会或代他人签署。本材料 PR **只提交文档、不合并、不擅自创建 Milestone/Issue、不修改 ruleset**。P3-8 仅写公网脱敏编号 `SEC-R1-P38-01`～`SEC-R1-P38-05` 与流程状态，**绝不写子项标题、原文、攻击/绕过细节**。本次推送使用的 `GH_TOKEN` 仅通过环境变量用于 git 推送与创建本 PR（不落盘、不 echo、不写入 remote URL 或本文档）。

---

# 第一部分：D1 Kickoff Pack（按当前基线更新）

## 1.1 5 分钟速览与基线事实校准（会前必读）

### A. 不变的迭代骨架

- **定位**：后端基线加固、真库/故障验证闭环与候选版（RC）交付演练；**不做新功能扩张、不做前端开发、不上生产**。
- **周期**：`2026-12-28`（周一）至 `2027-01-15`（周五），仅扣周末与 `2027-01-01` 元旦共 **14 个有效工作日**。关键工作日：`D1`=12-28、`D2`=12-29、`D3`=12-30、`D4`=12-31、`D5`=2027-01-04、`D7`=01-06、`D8`=01-07、`D9`=01-08、`D10`=01-11、`D11`=01-12、`D12`=01-13、`D13`=01-14、`D14`=01-15。若公司通知额外放假，PMO 于 `D1 12:00` 前发布 `D#` 平移表（只平移公历，不改 `D#` 编号与依赖）。
- **MoSCoW 与人力基线**：Must **20** 项（`G-01`–`G-04`、`E-01`–`E-04`、`B-01`–`B-07`、`Q-01`、`Q-03`、`R-01`–`R-03`）、Should **1** 项（`Q-02`，Pdm 预审拍板为**条件 Should，非硬门禁**）、Stretch **1** 项（`S-01`，`D8 12:00` Go/No-Go）。后端已增派 **2 名独立执行者**（后端 A 与后端 B 各一人，**2.0 FTE / 28.0 Be 人日毛产能**），§2.3 单人后端缺口已解除；`Alg` 默认 `= 0`（`Q-02` 启动时再确认）。`Qa` 基准 `1.0 FTE`、`Ops` 基准 `≥0.6 FTE`、`Pdm`/`Arc`/`Pmo` 各 `≥0.4 FTE`（实名与 FTE 于 D1 认领表确认）。
- **5 个里程碑节点不变**：M0 `D2 12-29 18:00`、M1 `D4 12-31 18:00`（节前封板）、M2/RC1 `D9 01-08 15:00–16:00`、M3 功能冻结 `D11 01-12 18:00`、M4 RC 演练与验收 `D12–D14（01-13 至 01-15，D14 15:00–16:30 验收）`。
- **准出硬数字不变**（计划 §1.4 / `EXIT-01`–`EXIT-12`）：最终 **8 个固定必需 CI job** 全绿且候选 commit 连续 **3 次**完整运行无 rerun 洗白；PG17 `-count=2` 通过且 skip 白名单仅 `TestSQLiteSchemaCoversModels`、`0` 个 `40P01`/`too many clients`；`tests/apie2e` **≥28 个顶层方法** 100% 通过且共享环境连续 3 轮全绿；`REL-01`–`REL-07` **7/7** 通过；缺有效备份默认升级中止且隔离恢复后原 `ENCRYPTION_KEY` 可解密；最终已知 **P0=0、P1=0**；真实 `rc` Prerelease（`v0.2.0-rc.1` 或递增 `rc.N`）制品 `SHA256SUMS` 与冷启动通过；生产部署 **0 次**。

### B. 当前基线与 12-25 旧预置稿的差异对照表（全部经 2026-12-27 实测）

| 事项 | 12-25 旧预置稿记载（已过时） | 2026-12-27 实测当前状态（证据） | 对 D1 的直接影响 |
|---|---|---|---|
| `origin/main` 与 `origin/dev` | `main@29e50da` 与 `dev@748218c` 分叉，`dev` 多 83 文件 | `origin/dev = e22a835128a013e619f1941e8f209d134e312d7b`；`origin/main = 5792e28dad9c90e485a0cefe8ed05ea0ef1a67db`；`git diff origin/dev origin/main` **为空**（同 tree `d071a8e…`）。`main` 仅多 PR #32 合并提交 `5792e28`，故 `git merge-base --is-ancestor origin/main origin/dev` 当前返回非 0；但 `73d89f2` 同时是两者的祖先 | 所有人统一从最新 `origin/dev` 切分支、PR `base=dev`；`G-01` 只剩收尾（`main` 合并提交回流或树等价确认 + `bundle/` 治理 + 记录回填） |
| PR #15 去向 | `open`，须 D1 18:00 拍方案 A/B | [PR #15](https://github.com/Rick-C173/woodpecker/pull/15) 已于 `2026-12-26 12:19 CST` 由 `Rick-C173` 合入 `main`（merge commit，方案 A）；随后 PR #17/#20/#32 完成 `dev→main` 收敛 | 原「选方案 A/B」与「保 `73d89f2` 祖先 T1/T2」焦虑**已闭环**；仅需确认 `dev` 日常 PR 统一合并方式与 `main` 合并提交是否回流 `dev` |
| 计划与 22 份文档入 `dev` | 计划未入 `dev`，靠共享盘 + SHA | `round-1-iteration-plan.md` 与 PMO/各角色文档已随 [PR #16](https://github.com/Rick-C173/woodpecker/pull/16) 合入 `dev`（PR #18 又将部分设计文档带入 `docs/design/`） | 原 D-04「开 `docs/r1-g-01-iteration-plan` PR」**已完成，不重复开归档 PR**；本次只提本 kickoff pack 等材料的更新 PR |
| 根目录 32 项缺陷扫描（PR #21） | 不在基线内 | [PR #21](https://github.com/Rick-C173/woodpecker/pull/21) 已于 `2026-12-26 20:37 CST` 合入 `dev`（`9514c8e`）：**32 项缺陷修复** + 迁移禁 `CONCURRENTLY` 静态门禁 + 新增 `schema_0006_source_url_and_auth_source.up.sql` + 50 个顶层回归测试；PR 正文附真 PG17 验证数据 | 认证/检索/SSE/Worker/迁移多卡部分代码提前完成，**严禁重复立项重写**；也带来迁移编号（新迁移从 `0007` 起）、SSE 二次越界仍存、检索基线需重测等校准点（见第二部分） |
| `E-02` 护栏与 `DEF-E02-01/02` | Draft 未推送/未建 PR | [PR #18](https://github.com/Rick-C173/woodpecker/pull/18) 已合入 `dev`（merge `96c7deb`）：`_test` 库名硬拦截（`internal/testdb/guard.go`）、PG 池 `t.Cleanup` 关闭、按 DSN `sync.Once` 迁移、`TruncateAll` 死锁有界重试（`DEF-E02-02`）与指标跨轮重置（`DEF-E02-01`）均已入库 | `E-02` 主体代码已提前完成；**不重写护栏**。剩余为 skip 守门脚本、`ci.yml` 接入、Makefile `integration-pg`/`api-e2e` 目标与 `-count=2` 独立复核 |
| NB-4 可观测性增量 | 不在基线内 | 12 个新增指标族、11 条告警与规则测试、Alertmanager 渲染外发、19 面板看板、`docs/runbook/observability-and-alerts.md`、`tests/obs/` 验收工具已合入（PR [#22](https://github.com/Rick-C173/woodpecker/pull/22)–[#27](https://github.com/Rick-C173/woodpecker/pull/27)）；队列 `NOT_FOUND` 修复 PR [#28](https://github.com/Rick-C173/woodpecker/pull/28)（`54c9a50`）已合入；AC-14 文档修复 PR [#29](https://github.com/Rick-C173/woodpecker/pull/29) 与 14 条 AC 签核收口 PR [#31](https://github.com/Rick-C173/woodpecker/pull/31) 已合入。2026-12-27 QA 签核 NB-4 AC **14/14「通过」**（见 [nb-4-ac-matrix.md](../testing/nb-4-ac-matrix.md)） | 提供现成 SLI 指标、看板、runbook 与容器故障/清理工装经验；但**NB-4 14 条 AC 通过 ≠ R1 黑盒 `AC`/`EXIT` 通过**，且签核明确保留 **R-01～R-09** 九项跟踪项（见 3.4 节） |
| P3-8 安全子项提取 | 原文未获取、`BLOCKED`，D1 12:00 提取、15:00 升级 owner | Arc 已完成提取：共 **5** 个子项（公网编号 `SEC-R1-P38-01`～`05`），状态 `COMPLETED`（[公开状态页](./r1-p3-8-extraction-status.md)）。私有 ACL 文件位于受限共享路径 `/home/trae/cold-team/acl-private/P3-8-技术事实提取-私有ACL.md`（`0700`/`0600`，70,528 B，SHA-256 `f0d9c5a0032f33d6119ef5ca0f14bc06863400a28b86b3e761e8b9bd99b9bd20`）。Pdm 早期稿仍写「原文未获取 BLOCKED」旧快照 | **索取原文与 D1 15:00 向 owner 升级动作取消**。D1 改为：会前私有分发核对 → `16:00–16:30` Pdm 专题会三选一 → `D2 12:00` 正式签署（硬上限 `D2 18:00`）；Arc 须按 PR #21 后最新代码复核各条目闭环状态 |
| 各角色 D1–D2 书面交付物 | 多数写作「待 D1/D2 编写」 | **9 组书面交付 + 2 套离线工程包已提前入库**（逐项见 §2.1），但代码核对类文档多基于 `DEV0@748218c`（2026-12-25/26） | D1–D2 工作从「从零写文档」改为「**按当前基线复核差异并签收**」，释放的人力优先投向 M0 真机环境验收、CI 门禁与 `E-03` 编码 |
| CI 与 ruleset 门禁 | `ci.yml` 6 job、`protect-main` 无必需检查 | 当前 `ci.yml` 仍 6 job：`main` push run [52080673046](https://github.com/Rick-C173/woodpecker/actions/runs/52080673046) 与 `dev` PR run [52080186539](https://github.com/Rick-C173/woodpecker/actions/runs/52080186539) 均 **6/6 success**；但 `ci.yml` `push` 仍只 `[main]`（`dev` push 自身无 CI）、无 `workflow_dispatch`、无 `postgres-rewrite`、无 `api-e2e`；`postgres` job 无 `-json`/skip 守门、未先跑 `swag init`（`TestSwaggerPathsUnderAPIPrefix` 缺 `docs/swagger.json` 必 `t.Skipf`，见 `api_prefix_test.go:114–116`）；`race` 未单列 `./internal/metrics`；`make monitoring-test` 未入 CI。`e2e.yml` PR `paths` 仍含 `internal/**` 等后端目录（run [52069807918](https://github.com/Rick-C173/woodpecker/actions/runs/52069807918) `e2e` 仍 failure）。Rulesets 认证 API 实测：`27912683 Block force pushes`（active、`~ALL`、禁删除+禁强推、`bypass_actors=[]`）与 `28133694 protect-main`（active、仅 `refs/heads/main`、要求 PR 但 `required_approving_review_count=0`、`required_review_thread_resolution=false`、`dismiss_stale_reviews_on_push=false`、**无 required status checks**）；**无 `protect-dev`**（`dev` 未被禁直推）。classic protection API 对本 PAT 返回 403，需 admin 导出 | `G-04` 与分支保护仍是 D3 12:00 硬节点；`E-02` skip 守门与 `G-04` 必须协同；`woodpecker` 非作者审批与非作者人类 reviewer 必须在 D1 锁定（KD-09） |
| 干净构建与本机工具 | `DEV0` 上 `build/test` 绿 | 本 PM 沙箱 Go `1.27.0`、Python `3.13.5` 可用，无 `docker`/`psql`/`gcc`（故本地不能跑 `-race` 与 Docker）。已在 `origin/dev`（`e22a835`）`git archive` 干净导出副本实测 **`go build ./...` 与 `go test -count=1 ./...` 均退出 0** | 代码基线可构建性有一手证据；`-race` 与真 Docker 验证放 GitHub Actions 与目标 L2 机器执行 |

### C. 三条必须全员背下来的防混淆口径（投屏强调）

1. **「同树不同 SHA」**：当前 `origin/dev` 分支指针是 `e22a835`，`origin/main` 是 `5792e28`——两者**代码与文档内容逐字节相同**，但 commit SHA 不同（`main` 多一个合并提交）。一切开发分支仍从**最新 `origin/dev`** 切出、PR 目标 **`dev`**；不要把 `main` 的 SHA 当 `origin/dev` 指针写进脚本。
2. **「NB-4 AC-xx ≠ R1 计划 AC-xx」**：NB-4 的 `AC-01`～`AC-14` 是**可观测性验收标准**（例如 NB-4 `AC-04` = 问答六终态指标）；R1 计划 §6.2 的 `AC-01`–`AC-12` 是**跨进程黑盒业务场景配额**（例如 R1 `AC-04` = Git 摄取 3 个方法）。NB-4 矩阵 AC-01 行明确写明 **`独立 tests/apie2e 目录未建`**。所有文档、PR、看板引用 AC 必须带前缀「NB-4 AC-xx」或「R1 AC-xx（§6.2）」，**严禁拿 NB-4 的绿灯抵扣 R1 的 28 个黑盒方法或 `EXIT` 门禁**。
3. **「提前完成子项 ≠ 整卡 `Done`」**：按 §6.1 DoD 与 §7.1 纪律，截至 2026-12-27 20 张 Must 卡的整卡 `Done` 数为 **`0/20`**（无一张完成全部 DoD 并经复算/验收人勾选闭环）。提前完成的是大量代码修复、文档初稿与离线包，第二部分逐卡标清「已提前完成」与「剩余 Must 工作」，既不重复造轮子，也不虚报 `Must 完成数`。

## 1.2 议程与时间盒（`D1 2026-12-28 10:00–11:30`，90 分钟硬边界）

> **执行方式**：有真实线上/语音会议则按时间盒开会；若仍采用异步书面确认，则 `10:00–11:30` 为异步确认窗口，各角色直接在本文件第四部分「预填纪要底稿」填写确认栏，`11:30` PMO 定稿归档。  
> **11:30 准点出纪要的机制**：第四部分纪要已预填 90% 客观事实与选项，会上只改勾选、实名与数字。凡未能在会内拍板的事项，纪要直接落为「未决项 + 唯一负责人 + 截止时间 + 升级对象」的行动项，**绝不因个别未决项推迟 11:30 纪要发布，也绝不允许写无主『待定』**。

### A. 会前动作（不占 90 分钟会议时间盒）

| 时间 | 责任人 | 动作与完成判据 |
|---|---|---|
| `D1 09:00–09:30` | `Pmo` | 在仓库/团队工作区发出预读包链接（本文件 + [一页投屏提纲](./round-1-d1-kickoff-opening-onepager.md) + §2 重排认领表）。若本材料 PR 在 09:30 前尚未合入 `dev`，则附 **PR 真实链接与分支文件路径**作为预读版本，并在纪要注明「预读包发布于 PR #`<号>`，合入链接待补」；不伪造已合入状态。 |
| `D1 09:30–10:00` | `Pmo` 分发；`Pdm`、`Qa` 负责人核对 | 通过私有渠道将 P3-8 私有 ACL 文件路径 `/home/trae/cold-team/acl-private/P3-8-技术事实提取-私有ACL.md` 与预期 SHA-256 `f0d9c5a0032f33d6119ef5ca0f14bc06863400a28b86b3e761e8b9bd99b9bd20` 单独发给 `Pdm`、`Qa` 负责人（**不发公网 Issue/PR**）；两人运行 `sha256sum` 核对后仅回执「哈希一致可读取」。 |
| `09:50` 前 | 各角色本人 | 预读 §1.1 基线表、§2 自己角色与任务认领行、§1.4 自己有权拍板的 `KD` 决策选项；把拟提异议（附 commit/命令证据）提前写入纪要对应栏，压缩会上争论。 |

### B. 90 分钟正式议程（精确到分钟）

| 时间盒 / 时长 | 议题与要讨论的内容 | 主讲 / 拍板人 | 输入材料 | 本时间盒结束必须产出的结果 |
|---|---|---|---|---|
| `10:00–10:08`（8 min） | **① 开场与当前基线确认**：投屏一页提纲；确认 `e22a835`（与 `main@5792e28` 同树）开工锚点、PR #15 已合、计划已入 `dev`、P3-8 已提取、PR #21/NB-4 已在基线内；宣讲三条防混淆口径 | 主讲 `Pmo`；基线技术确认 `Arc` / `Rick-C173` | 投屏一页、§1.1 | 基线锚点确认（无异议写「一致」；有异议记录具体证据与复核人，转 Action） |
| `10:08–10:23`（15 min） | **② 范围红线、今日目标与明确不做的事**：复核 Must 20 / `Q-02` 条件 Should / `S-01` 条件试点、`v0.2.0-rc.1` 命名；五条范围红线与「今天不做的事」 | `Pdm`（范围）+ `Arc`（技术边界）拍板，`Pmo` 记录 | §1.7（今日目标与不做清单）、Pdm 预审稿 §1 | G-03 范围/门槛 `D1 11:30` 原则确认勾选（含 `Q-02` 条件 Should 与版本名） |
| `10:23–10:48`（25 min） | **③ D1–D2 认领重排与实际到岗人力**：逐角色确认 §2 剩余 Must 分配、D1/D2 交付时刻；后端 A 释放工时投向、`E-03` 窗口保护、Qa 转向 `E-01` 验收；实名/GitHub 账号映射、非 Be FTE 与 `Ops` 重点窗口锁日历 | 主持 `Pmo`；各角色**本人**认领；`Pdm`/`Arc` 核验收人力口径 | §2.3、§2.4、§1.3 | 认领表（含后端 A/B 是否共用 GitHub token 的核实结论；`Qa`/`Ops` 等 FTE 数字；未补齐字段标唯一补录人与 `11:30` 后最迟补录时点） |
| `10:48–11:15`（27 min） | **④ 关键决策快拍（只拍选项，不讲实现细节）**：`E-01` L2 主/备落点（KD-06）；非作者人类 reviewer + 外部 `woodpecker` 账号隔离 + ruleset admin 窗口（KD-07）；`bundle/` 处置与 `main` 合并提交回流（KD-02/KD-01）；B-04 Swagger vs `web` 门禁冲突路线原则（KD-08）；任务追踪载体（KD-05）；`Q-02` manifest v1.1 重签授权（KD-03） | 各决策项签署人（见 §1.4） | §1.4 `KD-01`～`KD-10` | 每个议题勾选一个明确选项并记录签署人；未拍成的转为 `ACT-D1-NN`（唯一负责人+最迟时点+升级对象） |
| `11:15–11:25`（10 min） | **⑤ 风险与 NB-4 R-01～R-09 跟踪归属**：确认 R-06/R-07 随 `G-04` 同 PR 接入（保持必需 job 名不变）；R-02 基数预算护栏即刻生效；R-01/R-05/R-08/R-09 的 Owner 与到期日；`Q-02`（D3 18:00）与 `S-01`（D8 12:00）闸门预告 | `Pmo` 主持；`Ops`、`Arc`、`Qa` 确认各自项 | §3.1～§3.4 | R-01～R-09 每项 Owner（角色+待补实名）与到期日确认；接受 `R-02` `<400` 硬预算不放宽 |
| `11:25–11:30`（5 min） | **⑥ 行动项复述与纪要归档确认**：逐条复述 `ACT-D1-*` 负责人/截止/验收人；宣布纪要定稿归档位置 | `Pmo` | 第四部分预填纪要 | 现场/异步最终异议（无则记「无」）；`11:30` 前导出/提交归档版纪要 |

### C. D1 下午与 D2 关键固定时间窗（本地时间窗表替代日历服务器邀请）

> 所有会议/窗口时间均为 `Asia/Shanghai（UTC+8）`，工作日基准 `09:30–18:30`。本环境无日历服务器，「日历邀请 URL」统一 **`待补（无日历系统）`**；可用下方 `.ics` 文本自行导入个人日历客户端（纯本地导入，非服务器邀请）。

| 时点（公历 · 时刻） | 事项 | 主持 / 必到或主责 | 必留产出与验收判据 |
|---|---|---|---|
| `D1 12-28 12:00` 前 | 放假平移核对；Ops 非破坏勘察快报；P3-8 私有文件收件核对完成 | `Pmo` / `Ops` / `Pdm`+`Qa` | 无额外放假则发「按原 `D#` 日历不变」确认（有放假则发平移表）；Ops 交勘察快报（原始命令输出 + 目标 Docker 机候选评估）；Pdm/Qa 私有回执 SHA 核对一致 |
| `D1 12-28 16:00` 前 | 审查协作方式说明（原 §10.1 节点保留） | 团队审查角色 `woodpecker` 代表；`Ops` 配合身份核查，`Arc` 定后备 reviewer | 书面说明：审查触发方式、报告格式（绑定 commit SHA、`[blocker]`/`[suggestion]` 分级）、SLA（首轮 ≤4 工作小时）与超时转人工后备路径；与 GitHub APPROVE 衔接方式明确 |
| `D1 12-28 16:00–16:30`（30 min） | **P3-8 安全取舍专题会** | 主持/拍板 `Pdm`；必到 `Arc`、`Qa` 负责人、`Pmo`（`woodpecker` 可参加） | 在私有 ACL 文件第 4 节底表对 `SEC-R1-P38-01`～`05` 逐条形成三选一结论（R1 修含验收/人日/置换，或已闭环补断言零净增说明 / 接受风险含补偿+到期日+签字人 / 延期 R2 含理由+R2 负责人）；Arc 附 PR #21 后最新代码状态备注。**公网只同步 5 列脱敏字段**（编号、结论类型、负责人、到期日、私有表位置编号） |
| `D1 12-28 17:00` | 原「`E-02` Draft 初稿」与「测试策略 v1」节点的调整后核对点 | 后端 A / `Qa` | 后端 A：交 skip 守门实测 `-json` 样本分析（或守门脚本 Draft PR 骨架）说明 `swagger.json` 缺失 skip 与无测试包处理方案；`Qa`：完成测试策略 v1 对当前基线的复核注记（`_test` 护栏已合入、`AUTH_007` 后端常量已修、`AC` 配额 28 不变） |
| `D1 12-28 18:00` | 第一批收口点 | `Ops`、后端 A、后端 B、`Pmo`、`Qa` 等 | ① `G-04` 从最新 `origin/dev` 重基后的 `ci.yml`/`e2e.yml` **Draft PR**（含 `dev` push、`workflow_dispatch`、`postgres-rewrite`、`e2e.yml` `paths` 收敛；建议同步带 NB-4 `R-06`/`R-07`）+ ruleset 现状包；② `E-01` 主/备落点最终拍板（若上午未拍）与机器/SSH 授权到位时间承诺；③ `bundle/` 处置方向落字；④ 后端 B 交按当前基线修订的 `E-03` 接口草案；后端 A 交更新后的 `B-03` PG 测量执行要点（反映 PR #21 模糊支 SQL 变更）；⑤ `Pmo` 更新基线锁定记录 v2 注记与风险台账（含 `RK` 校准、NB-4 R-01～R-09 与 `NR` 新风险映射） |
| `D2 12-29 09:45–10:00`（15 min） | 每日站会（D2 起恢复） | `Pmo` 主持；核心角色三句简报 | 异步三句简报（昨日合并 PR/run、今日任务与提审时间、阻塞与需要谁几点前做什么）；`10:15` 前 `Pmo` 更新本地看板与阻塞清单；技术细节另约 ≤20 min 小会 |
| `D2 12-29 12:00` | 四条线并行交付（互不空等） | `Pmo`/`Ops`/后端 A、`Arc`、`Pdm`、`Qa`、后端 B | ① `G-01` 代码对齐收口（新 `origin/dev` 干净 clone 构建/单测复验、`main` 合并提交回流 PR 或 `Arc` 树等价确认、`bundle` 处置 PR 已提交或合入）；② `E-01` `Ops` 自测通过并交私有《环境交接卡》；③ `G-02` 护栏基线校准确认（含 `schema_0007` 编号与 7 文件冻结清单）与 mock 原则结论；④ `Pdm` 正式签 P3-8 结论表与 G-03（`Q-02` 属性、版本名，§11.4 A）；⑤ `Qa` 交复核后的 mock 故障用例表与首批 12 场景清单、`Qa`+`Arc` 拍板 `E-02` skip 口径；⑥ 后端 B 交刷新后的 SSE 现状核对表；后端 A 交 `E-02` 守门脚本/`integration-pg` ready PR（或明确剩余到 D4 12:00 的收尾清单与 CI 验证） |
| `D2 12-29 12:30` | 新基线 SHA 与链接回填 | `Pmo` | 更新计划 §11.3「对齐后的迭代起始基线 SHA」为届时最新 `origin/dev` SHA（保留 D1 启动锚点记录）与本纪要/认领表真实仓库路径或 PR 链接 |
| `D2 12-29 15:30–16:00`（30 min） | Mock 接口方案正式评审 | 主持/裁决 `Arc`；必到后端 B（草案作者）、`Qa` | 按 [r1-mock-review-template.md](./r1-mock-review-template.md) 逐项裁决；**`16:00` 前** Arc 把「通过 / 修改后通过（列明修改点）/ 不通过」书面结论写入 `E-03` 跟踪文档或评审 PR 描述；结论一出后端 B 立即进入主体编码 |
| `D2 12-29 18:00` | **M0 门禁收口（硬节点）** | `Pmo` 组织；`Qa`、`Ops`、`Pdm`、`Arc` 签署 | ① `Qa` 完成 `E-01` `ENV-01`～`ENV-08` 独立验收签署（非部署人 ≤20 min 重建、外部端口/XFF/强密钥等实测），`Arc` 安全抽查；② `G-02` 护栏校准合入闭环；③ `Pdm` 确认模型/语料/预算输入并签发当前基线版 C1（或 C2）manifest v1.1（供 D3 18:00 `Q-02` 核验）；④ 后端 B 交 `B-02` 历史夹具清单基线校准版（补 `0006` 终态说明）；⑤ `Ops`/`Pmo` 完成私有 `md/` 备份状态确认（仅记状态与受限位置编号）；⑥ 按 §1.6 B 核对 M0 七条退出条件——**未全过不得宣布 M0 完成** |
| 后续硬决策窗（预告） | `Q-02` 硬前置核验、`S-01` Go/No-Go、SSE 规则评审 | 见第三部分专题 | `Q-02`：`D3 12-30 18:00`（未过则 `D4 12-31 12:00` 前签延期）；SSE/二次越界规则：`D4 10:30–11:00` 评审、`12:00` 前 `Pdm` 签署；`S-01`：`D8 01-07 12:00` Go/No-Go |

### D. 本地 `.ics` 日历文件（仅关键窗口，可自行保存为 `r1-d1-d3-local.ics` 导入个人客户端）

```ics
BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Cold Team PMO//R1 D1 Updated Local Schedule//CN
CALSCALE:GREGORIAN
METHOD:PUBLISH
BEGIN:VEVENT
UID:r1-d1-kickoff-v2@local-pmo
DTSTAMP:20261227T090000Z
DTSTART:20261228T020000Z
DTEND:20261228T033000Z
SUMMARY:Woodpecker R1 D1 启动会（当前基线版）
DESCRIPTION:10:00-11:30 硬时间盒；11:30 前归档纪要与认领表；投屏 round-1-d1-kickoff-opening-onepager.md
END:VEVENT
BEGIN:VEVENT
UID:r1-d1-p38-v2@local-pmo
DTSTAMP:20261227T090000Z
DTSTART:20261228T080000Z
DTEND:20261228T083000Z
SUMMARY:R1 P3-8 安全取舍专题会（仅私有 ACL 决策表）
DESCRIPTION:Pdm 主持；Arc/Qa/Pmo 必到；5 个脱敏编号三选一；公网只记 5 列脱敏字段
END:VEVENT
BEGIN:VEVENT
UID:r1-d2-standup-v2@local-pmo
DTSTAMP:20261227T090000Z
DTSTART:20261229T014500Z
DTEND:20261229T020000Z
SUMMARY:R1 每日站会（D2 起工作日 09:45-10:00）
DESCRIPTION:三句简报；PMO 10:15 前更新看板（后续工作日请在客户端设重复）
END:VEVENT
BEGIN:VEVENT
UID:r1-d2-mock-review-v2@local-pmo
DTSTAMP:20261227T090000Z
DTSTART:20261229T073000Z
DTEND:20261229T080000Z
SUMMARY:R1 E-03 Mock 接口评审（16:00 前书面裁决）
DESCRIPTION:Arc 主持，后端 B 与 QA 必到；16:00 出结论后立即进入编码
END:VEVENT
BEGIN:VEVENT
UID:r1-d3-q02-gate-v2@local-pmo
DTSTAMP:20261227T090000Z
DTSTART:20261230T100000Z
DTEND:20261230T103000Z
SUMMARY:R1 Q-02 硬前置 Go/No-Go 核验（D3 18:00）
DESCRIPTION:连通/预算/语料合规/模型场景四项缺一不启动；未过则 D4 12:00 前签延期
END:VEVENT
BEGIN:VEVENT
UID:r1-d4-sse-review-v2@local-pmo
DTSTAMP:20261227T090000Z
DTSTART:20261231T023000Z
DTEND:20261231T030000Z
SUMMARY:R1 SSE 与二次越界引用规则评审
DESCRIPTION:Pdm 主持；12:00 前签署无悬空引用不变量与中断落库语义
END:VEVENT
END:VCALENDAR
```

## 1.3 参与角色、到岗基线与裁决边界

> **纪律**：`Pmo` 不替产品经理拍需求/风险接受、不替架构师拍技术方案；各角色实名与 GitHub 登录名除 `Rick-C173` 外**均未在仓库/公共 API 中得到本人确认**，下表统一标「待本人 D1 11:30 前回填」，不猜 login、不代签。

| 角色代码 | 角色与执行者标识 | 基准投入 / 当前确认状态 | GitHub 账号与实名状态 | 启动会职责与必带输入 | 裁决权限边界 |
|---|---|---|---|---|---|
| `Pmo` | 项目经理（本材料编制者，主持与记录） | `≥0.4 FTE`（基准）；本次负责预读包、纪要与基线/风险跟踪 | `<本人于 11:30 前填姓名/GitHub 账号>` | 投屏开场、控时、复述行动项、`11:30` 发纪要；维护看板与风险表 | 协调排期/依赖/资源冲突、发起 §7.5 CR 与升级；**不独自批准范围增减或打破红线** |
| `Pdm` | 产品经理 | `≥0.4 FTE`；须参加 `11:30` 原则确认、`16:00–16:30` P3-8 专题与 `D2 12:00` 正式签署 | `<待本人回填>` | 带预审稿结论到当前基线复核；主持 P3-8 5 子项三选一；拍 `Q-02` 属性、版本名与语料 manifest | **拍板**：业务需求优先级、SSE 产品不变量、P3-8 产品安全取舍/风险接受、`Q-02` 属性与运营点、版本命名 |
| `Arc` | 系统架构师 | `≥0.4 FTE`；D1 基线/迁移/契约边界意见、D2 mock 评审与 skip 口径裁决 | `<待本人回填>` | 确认 `schema_0007` 门禁校准（本 PR 护栏/计划改动需 Arc 审）、`main`/`dev` 合并拓扑、B-04 契约冲突路线、mock 原则与评审结论；按 PR #21 复核 P3-8 技术状态（私有） | **拍板**：代码结构/并发/SQL 与索引、接口技术实现与状态机技术方案、CI/发布拓扑、迁移与隔离安全底线、无 Alg 时技术替代方案 |
| 后端 A（流 A） | 原后端开发执行者（测试底座与检索方向） | `1.0 FTE`（2 后端合计 `2.0 FTE / 28.0 Be 人日` 已拍板）；原 Must Be 分配 `7.7` 人日 | `<姓名/GitHub 登录名待本人填；注明是否与 B 共用 token>` | 认领 `E-02` 剩余 skip/Makefile/CI 对拍、`B-03` PG 基线重测方案、`G-04` YAML/脚本支持（0.5 Be）；D1–D2 支援 `E-01` 测试库联调 | 对本人代码与测试证据真实性负责；WIP `In Progress` ≤2 张；技术方案分歧交 `Arc` |
| 后端 B（流 B） | 团队已新建 Agent「后端开发工程师 B」（mock/会话/迁移方向） | `1.0 FTE`（独立执行者）；原 Must Be 分配 `7.6` 人日 | `<GitHub 登录名/标识待确认；核实是否与 A 共用 token>` | 认领 `E-03` 草案修订→`D2` 评审后主体编码、SSE 现状核对表基线刷新、`B-02` 历史夹具清单补 `0006` 校准 | 同上；`D2 16:00` 评审后至 `D4 12:00` 优先保证 `E-03` 主焦点，不被低优先纸面任务打断 |
| `Qa` | 测试工程师 | 基准 `1.0 FTE`（须本人确认实际 FTE；不足 `1.0` 当场登记预案） | `<待本人回填>` | 认领 `E-01` 独立验收（`ENV-01`–`ENV-08`）、`E-02` skip 口径拍板、mock 用例与首批 12 场景基线复核、P3-8 可测性、`Q-03` 缺陷台账基线初始化 | 独立验收签署权（**环境未实测通过有权拒签**）；缺陷定级复核与测试纪律守门；不代后端写生产修复 |
| `Ops` | 运维工程师 | 基准 `≥0.6 FTE`（确认是否达标；重点窗口 `D1–D3`、`D5–D6`、`D9`、`D11–D13` 锁日历） | `<待本人回填>` | 认领 `E-01` 环境自测与私有交接卡、`G-04` workflow/ruleset 落地、ruleset 现状导出与身份核查、`md/` 私有备份确认、`R-01`/`R-03` 预告 | 环境部署与 CI/ruleset 执行；公网端口/弱口令/非测试容器安全红线不得自行放宽（须 `Arc` 裁决） |
| `Alg` | 算法工程师（可选） | **默认 `Alg = 0`（0 人日，不参与，非待定）**；`D3 18:00` `Q-02` 启动核验时再确认 | `不适用（Alg=0）` | **默认不到场、无 D1 交付**；由 `Pmo` 在认领表显式登记 `Alg=0` | 若 `Q-02` 启动且仍无 `Alg`，由 `Arc` 当场确认是否承接固定网格 `1.5` 人日替代（PMO 不代 `Arc` 承诺） |
| 代码审查（`woodpecker`） | 团队内部代码审查角色 / Agent | 按 PR 审查 SLA（首轮 ≤4 工作小时），不占任务开发人日 | `<代表标识待确认>` | `D1 16:00` 前交审查协作方式说明；对 D1–D2 ready 的 `G-04`/`E-02`/文档门禁 PR 按 SLA 给含 commit SHA 的首轮意见 | 审查把关（`[blocker]` 未解不得合入）；**注意区分外部同名 GitHub 账号**（见下方警示） |
| 仓库 owner | `Rick-C173`（或具 admin 权限者） | 涉权限议题必到或在线授权；D1/D3/D4/M4 预约窗口 | `Rick-C173`（已核实存在） | 拍板/执行：ruleset admin 修改、指定非作者人类 Approve 人、核查 collaborators/bypass、`bundle` 白名单（若保留）、破 `web/` 字面边界 CR（若提出）、M4 tag 值守预约 | 仓库管理与发布权限；**GitHub 禁止作者自审（self-approve）**，凡用 `Rick-C173` 身份创建的 PR 不能靠 `Rick-C173` 自己点 Approve 凑数 |

> **外部同名账号警示（沿用收口材料实测，D1 复核）**：GitHub 公开登录名 `woodpecker`（id `1109082`，公开名 `Woody Kitson`）经此前 Ops 核查疑似**与团队无关的外部个人账号**；本地 git author `woodpecker <woodpecker@localhost>` 只是提交署名。**严禁邀请该外部账号成为 collaborator、严禁将其放入 ruleset `bypass_actors` 或 `required_reviewers`**。团队内部审查角色的结论若不能以团队自有独立 GitHub 账号 `APPROVE`，采用「绑定 commit SHA 的结构化审查意见 + **一名非作者人类 GitHub 用户 Approve**」双要件（计划 §7.3 第 4 条）。

## 1.4 启动会决策清单（`KD` 编号，避免与历史文档中的旧 `D-01`～`D-09` 混淆）

### A. 已在基线/指令中提前闭环、D1 仅需登记知会的旧决策项

| 旧编号 | 事项 | 当前闭环事实 | D1 处理 |
|---|---|---|---|
| 旧 `D-01` | 后端 §2.3 路径选择 | **用户已于 2026-12-25 拍板增派第 2 名后端**，团队已新建 Agent「后端开发工程师 B」；A/B 各一名独立执行者，恢复 `2.0 FTE / 28.0 Be 人日`，§2.3 单人缺口解除 | 登记 `Closed（已执行）`；会上仅补后端 A/B 的姓名/GitHub 账号映射并确认 `Qa`/`Ops` 等其他角色 FTE |
| 旧 `D-02a` | PR #15 去向（方案 A vs B） | **方案 A 已执行**：[PR #15](https://github.com/Rick-C173/woodpecker/pull/15) 于 `2026-12-26` 合入 `main`；后续 PR #17/#20/#32 完成 `dev`/`main` 内容收敛 | 登记 `Closed`；合并方式剩余部分并入下方 `KD-01` |
| 旧 `D-04` | 迭代计划与 PM 文档入 `dev` | **已随 [PR #16](https://github.com/Rick-C173/woodpecker/pull/16) 合入 `dev`**（22 份归档文档同批入库） | 登记 `Closed`；不再开重复归档 PR，本次仅提本 kickoff pack 等材料的更新 PR |

### B. 仍需会上拍板/确认的 `KD` 决策表（预填建议仅供选择，未勾选前不视为已生效决议）

| 决策编号 | 议题与当前事实 | 选项与计划/PMO 建议（未预先勾选） | 决策 / 签署人 | 最晚时点 |
|---|---|---|---|---|
| `KD-01` | **分支合并方式与 `main`→`dev` 尾部合并提交处理**<br>事实：`73d89f2` 已是 `origin/main` 与 `origin/dev` 共同祖先；`origin/main`（`5792e28`）仅比 `origin/dev`（`e22a835`）多 PR #32 merge commit，两者 tree 相同；`origin/dev` 历史含较多 merge commit，计划 §7.2 建议 squash | 1) `dev` 日常 PR 合并方式：□ **squash**（一个任务一个提交，计划推荐） □ **merge commit**（保留分支历史；须与既有习惯一致后写 PR 模板）<br>2) `main` 的 merge commit `5792e28` 处理：□ 提一个小型 `main → dev` 同步 PR（使 `origin/main` 成为 `origin/dev` 祖先，`is-ancestor` 严格通过） □ 不回流合并提交，由 `Arc` 在基线记录书面签认「tree `d071a8e…` 完全一致即满足 M0 ② 同步口径」 | `Arc` + `Rick-C173`（合并方式与回流路径）；`Pmo` 记录 | `D1 11:15`（原则）；同步 PR 或签认在 `D2 12:00` 前完成 |
| `KD-02` | **`bundle/woodpecker-dev.bundle`（2,219,365 B）处置**<br>事实：根目录 4.88MB bundle 已删；`bundle/woodpecker-dev.bundle` 仍在库，其内部 ref `13a2d08` 已是 `origin/dev` 祖先；`.gitignore` 尚无 `*.bundle` | □ **推荐**：确认无需作为离线交付物分发后，普通 PR 停止跟踪（先确认私有/本地无需保留或已备份，物理文件不丢未备份内容）+ `.gitignore` 增加 `*.bundle`（不改写公开 Git 历史、不强推；对应 `EXIT-01` ④）<br>□ 保留白名单：由 owner+`Arc` 书面写明保留理由、用途与存放规范，记入基线记录 | 仓库 owner `Rick-C173` + `Arc`（`Ops`/`Pmo` 执行 PR） | 方向 `D1 18:00`；处置 PR 提交或合入 `D2 12:00` 前（M0 ④ 允许「已提交或合入」） |
| `KD-03` | **`Q-02` 条件 Should 复核与语料 manifest 重签授权**<br>事实：`Q-02` 预审已定为条件 Should；原 C1/C2 manifest 基于 `DEV0`，当前基线已有文件变化与目录新文件（实测见 §3.2 C 节） | 1) `Q-02` 属性：□ 维持 **条件 Should（非硬门禁）**（Pdm 预审结论，推荐） □ 升级为硬门禁（若选此项须 `Pdm` 同步确认预算/语料供应责任与对 Must 缓冲影响，走 §7.5 评估） □ 本轮直接延期<br>2) 若走条件 Should：□ 授权按当前基线重算并签发 **manifest v1.1**（文件白名单安全级别不变、仅更新实测 chunk 数与 SHA；`C1` 保持显式 32 路径，或 `C2` 显式冻结 32 路径），于 `D2 18:00` 前签发 | `Pdm`（属性与语料白名单拍板）；`Ops`/`Qa`（核对执行） | 属性原则 `D1 11:30`、正式签 `D2 12:00`；manifest v1.1 `D2 18:00` 前 |
| `KD-04` | **`E-02` PG skip 守门两个口径冲突拍板**<br>事实：① `postgres` job 无 `swag init` 步骤，`docs/swagger.json` 被 gitignore，`TestSwaggerPathsUnderAPIPrefix`（`api_prefix_test.go:114–116`）缺文件必 `t.Skipf`；② `go test -tags=integration` 下仍有 **7 个包无任何测试文件**（`cmd/adminctl`、`cmd/mcp-server`、`cmd/mock-llm`、`docs`、`internal/domain`、`internal/testutil`、`internal/web`），其包级 `Action=skip` 无 `Test` 字段 | □ **推荐组合方案**：① `postgres` job 在 `go test` 前先 `swag init`（固定 `v1.16.6`），确保 `docs/swagger.json` 存在、契约用例真实执行（同时校验 `docs/docs.go` 零漂移）；② skip 守门脚本用 **`go list -tags=integration`（必须与 `go test` 的 build tags 完全一致！）** 预筛含测试文件的包传参——注意不带 `-tags=integration` 的 `go list` 会把 `internal/database` 和 `internal/wiring` 误判为无测试包！配合脚本只放行 `TestSQLiteSchemaCoversModels`（对确无测试的包按预筛排除，杜绝「无 Test 字段 skip 一刀切」误杀或漏放）。<br>□ 其他：`Arc`+`Qa` 写明替代可执行方案（白名单仍不得新增豁免真实测试用例） | `Qa` 负责人 + `Arc`（后端 A 提供 `-json` 实测样本支持） | 建议 `D2 12:00`（守门 PR ready 前）；最迟 `D3 12:00`（`G-04` 拓扑冻结前） |
| `KD-05` | **任务追踪载体与 Milestone/Issue 处理**<br>事实：GitHub Milestone `R1` 未创建、非 PR Issue 为 0、无 GitHub Project；计划 DoD ① 要求「关联唯一任务 ID 与 Issue/看板卡片」 | □ **选项 A（建远端卡）**：由 owner 授权有权限账号按 `round-1-task-cards.md` §4.1 CSV 批量创建 Milestone `R1` 与 20 张 Must Issue（`Q-02`/`S-01` 按需），回填真实 URL；`woodpecker` 审查走 PR 评论 + 人类 Approve。<br>□ **选项 B（本地看板签认为准）**：正式签认以 `round-1-task-cards.md`（卡 ID 唯一）+ 每日进度记录 + PR 链接为本轮看板载体，并在 G-03/纪要书面明确 DoD ① 中「Issue/看板卡片」在本轮以此本地卡片+PR 锚点满足（需 `Pdm`/`Arc`/`Qa` 共同签字确认，PMO 不自行解释豁免） | `Pdm` + `Arc` + `Qa`（口径）+ `Pmo`（执行/记录）；选项 A 另需 `Rick-C173`/write 权限账号 | `D1 11:15`（写入 11:30 纪要） |
| `KD-06` | **`E-01` 测试环境（L2）主用/备用路线与资源解锁**<br>事实：Ops 离线环境包已备但未在共享机拉起；云机 `47.108.65.68` 的 80/443 运行既有 `Rick file cabinet` 服务且无 SSH 凭据；QA 侧已有一台**实测跑通 NB-4 AC-10/AC-14** 的 Docker 工作站（Windows 11 + Docker Desktop 4.103.0 / WSL2 `Ubuntu-26.04`） | 主用选项：<br>□ **方案 ①（推荐优先争取）**：指定/授权一台团队专用 Docker 工作站（可申请复用 QA 已验证 Docker 机器或另指定干净工作站，≥4 vCPU/8GB 空闲/50GB 空闲，装 Docker+Compose v2+`git`），`Ops` 用 `E-01` 拓扑 B 部署 `wp-r1-*` 隔离环境并授权非作者 SSH/密钥登录复建<br>□ 方案 ②：本机其他指定 Docker 机器（写明机器归属与授权人）<br>备用选项：云机 `47.108.65.68` **仅作条件性备用**（须同时满足受限 SSH 密钥+`sudo docker` 白名单、`Rick file cabinet` 负责人书面同意同机演练且确认剩余资源充足、安全组导出核对不动 80/443 且不开放 DB/Redis/mock/metrics 端口，SSH `-L` 隧道访问）<br>统一安全要求：`APP_ENV=production`、强随机 hex/base64url 密钥、`BOOTSTRAP_MODE=env`、禁 `root/root` 与 `password8`、库名含 `_test`、独立 Redis DB/容器、回环绑定；主验收 Redis 对齐基础 compose `redis:7.2-alpine`（与 NB-4 工具默认 `redis:8-alpine` 的版本差异单独记录，不混用） | 用户 / `Rick-C173`（提供机器、协调业务方与凭据）+ `Ops`（提案/自测）+ `Qa`（独立验收）+ `Arc`（安全抽查） | 优先 `D1 11:15` 当场拍；最迟 `D1 18:00` 锁定主备；`D2 12:00` 交环境、`D2 18:00` QA 签字 |
| `KD-07` | **非作者人类 Approve 人、外部 `woodpecker` 账号隔离与 ruleset admin 窗口**<br>事实：`protect-main` 当前要求 PR 但 `required_approving_review_count=0`；`dev` 无 `protect-dev`（仅全局禁强推/禁删 ruleset `27912683` 覆盖）；PR #18/#21 等历史合并多以 `Rick-C173` 操作 | 1) 明确**至少 1 名非作者人类 GitHub reviewer**（写明 GitHub login，本人 D1 确认）：凡 PR 由某账号推送/创建，Approve 人不得为该同一 GitHub 账号；核实后端 A/B/QA 是否共用同一 token（若共用，跨 Agent PR 在 GitHub 眼里仍是同一作者，**必须靠这名独立人类 reviewer Approve**）。<br>2) owner 核查外部账号 `woodpecker`（id `1109082`）不在 collaborators/teams/`bypass_actors`/`required_reviewers`（**永不邀请为协作者**）。<br>3) 预约 admin 窗口执行 ruleset：D3 12:00 前新建 `protect-dev` 并强化 `protect-main`（禁直推/强推/删除、必需 PR、`required_approving_review_count≥1`、`required_review_thread_resolution=true`、配置必需检查，首批 7 个：`workflow-lint`、`lint`、`backend`、`postgres`、`race`、`web`、`postgres-rewrite`），D4 18:00 前追加第 8 个 `api-e2e`（以 PR 直接跑 `ci` 的 job 名为准，不填 `verify / backend` 前缀名） | 仓库 owner `Rick-C173`（admin 权限与名单拍板）+ `Arc`（审查规则与后备 reviewer 指定）+ `Ops`（身份与 ruleset JSON 导出/执行） | 非作者 reviewer 人选、外部账号核查、A/B token 映射结论 `D1 18:00`；ruleset 与首批 7 检查 `D3 12:00`；第 8 检查 `D4 18:00` |
| `KD-08` | **B-04 Swagger 注解与 `web` 契约门禁冲突处理路线**（本次新识别风险 `NR-01`）<br>事实：`ci.yml` `web` job 执行 `swagger2openapi ../docs/swagger.json -o src/api/openapi.json` 与 `openapi-typescript` 后做 `git diff --exit-code -- src/api/openapi.json src/api/schema.d.ts`；实测 `web/src/api/openapi.json` 中 **119 个操作含 `description`**，`POST /api/v1/conversations/{c}/messages` 的 `description` 直接来自 `chat.go` 注解。因此直接改 `chat.go` 的 `@Description` 会改变 `web/src/api` 两个文件，导致「`web/` 零 diff」与「`web` 必需检查绿」不可兼得（PR #21 的 `43942b5` 已实证为此回退过 3 处 Swagger 文案） | □ **路线 1（生成物白名单 CR）**：走 §7.5 正式 CR，仅允许 `web/src/api/openapi.json` 与 `web/src/api/schema.d.ts` 两个文件由 `npm run gen:api` 机器生成同步（严禁手改任何其他 `web/` 文件、`web/e2e`、文案或 lockfile）。因突破「不改 `web/`」字面边界，**必须 `Pdm`+`Arc`+`Pmo` 三方签 CR 且 owner `Rick-C173` 明确批准**。<br>□ **路线 2（契约落点移至入库文档）**：不改 `chat.go` 现有 `@Description` 文本，将完整 SSE 状态机、`reset` 语义、错误码集合与断开/中断落库契约写入 `R-02` 入库文档 `docs/api/sse-mcp-and-tokens.md` 及非 swag 生成的设计注释，并由 `Pdm`+`Arc` 书面澄清 B-04 注解验收与 `docs/docs.go`/`web` diff 门禁的兼容口径（黑盒帧序列与状态机测试标准不降）。<br>□ **路线 3（`Arc` 指定其他实测零 `web` diff 的 swag 改法）**：须后端 B 在 `D3 18:00` 前提供本地/CI 实测证据（`swag init` 后 `docs/docs.go` 更新且 `swagger2openapi` 输出与 `web/src/api` 两文件零 diff）方可采用。<br>PMO 建议：优先评估路线 2（不破红线）或路线 3；不建议在无实测前默认走需 owner 破例的路线 1。 | 技术路线 `Arc` 裁决；产品契约口径 `Pdm`；仅路线 1 或打破「不改 `web/`」字面边界时必签 `Rick-C173` | `D1` 会上定方向（最晚 `D2 12:00` 书面落字；路线 3 实测证据最迟 `D3 18:00`），**绝不拖到 D7 代码合入日** |
| `KD-09` | **NB-4 残留 R-06/R-07 是否随 `G-04` 同一 `ci.yml` PR 接入**<br>事实：`ci.yml` 本就要为 `G-04` 修改；R-06 为 `monitoring-test`/`promtool` 未入 CI，R-07 为 `race` 未单列 `./internal/metrics` | □ **推荐并入 `G-04` 同一 PR**：在 `race` 包列表追加 `./internal/metrics`（job 名仍 `race`，不改必需 context 名）；`promtool`/`make monitoring-test` 作为**现有 job 内新增执行步骤**（或独立非必需步骤组，**不新增第 9 个必需 job 名**），无 `continue-on-error`、无自动重跑，须确保失败非零退出。注意 `make monitoring-test` 内含 `docker run ... promtool` 容器调用（Ubuntu runner 支持），提交前在 Draft PR CI 实测；本 PM 沙箱无 `gcc` 未本地跑 `-race`，`./internal/metrics` 的 `-race` 结果以 CI 实测为准，若暴露竞态按代码缺陷修复、不得跳过。<br>□ 分开单独 PR（写明原因与合入时点，不得拖过 `D4` 无计划） | `Arc`（拓扑批准）+ `Ops`（执行） | `D1 11:15` 定是否合并 PR 方式；随 `G-04` 于 `D3 12:00` 前合入 |
| `KD-10` | **P3-8 已代码闭环条目的三选一口径确认**<br>事实：Arc 提取证实 P3-8 若干条目在 PR #15 已提前闭环或部分闭环，且 PR #21 后续又改了一批认证/SSE/安全代码；G-03 原文字面只列「① R1 修复 / ② 接受风险 / ③ 延期 R2」 | □ **推荐按 Arc 公开页 §4 口径**：对代码已闭环、仅剩小断言补充的条目选「① R1 修复」，备注写明「生产代码已由 PR #15 / PR #21 提前闭环（附 commit/行号），R1 仅补防回退测试断言、在既有测试任务内吸收，**零新增净人日**」；**绝不允许把已修复代码写成『正在风险接受线上漏洞』，也不允许把未闭环条目写成已修复**。<br>□ 或由 `Pdm`+`Arc`+`Pmo` 在私有签署区书面确认统一备注格式 | `Pdm`（拍板）+ `Arc`（代码事实确认）+ `Pmo`（格式记录） | `D1 16:00` 专题会开始前明确（`11:15` 可预定原则） |

## 1.5 入口准则（Kickoff 召开与 D1 开工的准入条件）

> 入口准则分「已满足的客观前提」与「会前/会中须补齐的动作项」。**已满足项不因会议流程问题被推翻；未满足项如实标明责任人与补齐时点，允许带着明确 Open 补录项开会，但不允许伪造满足状态。**

| 编号 | 入口准则 | 判定标准 | 2026-12-27 核验状态 | 补齐动作 / 责任人 / 时点 |
|---|---|---|---|---|
| `IN-01` | 计划与任务主数据在仓库内可追踪 | `round-1-iteration-plan.md` 与含 22 张卡（Must 20 / Should 1 / Stretch 1）的 `round-1-task-cards.md` 在 `origin/dev` 可读，依赖 DAG 无环 | **已满足**：已随 PR #16 合入 `dev`，本工作区实测文件存在；任务卡 §6 已校验无环 | 无；任务重排差异统一记录在本 kickoff pack §2，不另改原始 22 卡验收正文 |
| `IN-02` | 唯一开工代码基线明确且可构建 | `origin/dev` SHA 明确；从 `origin/dev` 切分支、PR 到 `dev`；干净副本可编译、单测通过 | **已满足（截至 2026-12-27）**：`origin/dev = e22a835`（与 `main@5792e28` 同树），干净导出实测 `go build ./...`、`go test -count=1 ./...` 退出 0 | D1 若有新 PR 合入 `dev`，所有新分支以届时最新 `origin/dev` 为准（PMO 于 09:30 预读通知中写当时最新 SHA） |
| `IN-03` | 会前预读包与投屏提纲按时发布 | 更新版 kickoff pack、一页投屏提纲、重排认领表在 `D1 09:30` 前送达全员 | **文件已就绪，发布待执行**：本 PR 提交后可从 PR/分支读取；合入状态以实际为准 | `Pmo` 于 `D1 09:30` 前发送链接（已合入给 `dev` 文件链接；未合入如实给本 PR 链接并注明预读版本） |
| `IN-04` | P3-8 技术输入已备妥且保密分发合规 | 5 子项技术事实已提取、私有 ACL 文件存在且哈希明确；公网渠道零子项细节 | **提取已满足，分发核对待完成**：状态 `COMPLETED`（5 子项），私有文件 SHA-256 `f0d9c5a0…bd20` 已记录；仓库内公开状态页未泄露子项标题 | `Pmo` 于 `D1 09:30–10:00` 私有分发位置与哈希，`Pdm`/`Qa` 负责人 `10:00` 前回执「哈希一致可读取」；未回执者在专题会前 `15:30` 前必须补核对，不阻塞无关议程 |
| `IN-05` | 人力配置方向明确，认领映射可补录 | 后端 `2` 人独立执行与 `Alg=0` 明确；各角色能指定本人/账号填入认领表 | **部分满足**：`Be=2`（A/B）与 `Alg=0` 已由用户拍板；实名/GitHub 登录名与 `Qa`/`Ops`/`Pdm`/`Arc` 实际 FTE 尚未书面确认 | 允许开会；各角色本人于 `D1 11:30` 前在认领表填齐（GitHub 账号映射最迟 `D1 18:00` 前完成核验，见 `OPEN` 预填项） |
| `IN-06` | 决策与外部权限的对接渠道存在 | 文档 PR 提交通道可用；ruleset admin、非作者人类 reviewer、测试机资源有明确对接人（owner） | **部分满足**：文档分支推送与建 PR 通道本次已具备（本 PR 即证）；ruleset admin、非作者人类 reviewer、共享 Docker 机器凭据未到位 | 不阻塞开会；作为 `KD-06`/`KD-07` 在会上要求 owner 给出明确承诺与执行窗口（未当场拍板者落为带截止时间的 `ACT`） |

## 1.6 出口准则（分两层：散会出口 `D1 11:30` 与 M0 里程碑退出 `D2 18:00`）

### A. 启动会散会出口准则（`D1 11:30` 前必须全部满足，缺一即在纪要标红缺口并给当日补救时点）

- [ ] **A1 纪要按时归档**：`11:30` 前将本文件第四部分预填纪要更新为归档版（记录实际起止时间、确认方式、归档仓库路径或 PR 链接；未完成项如实写未决，不空泛写「圆满完成」）。
- [ ] **A2 认领表到人、到账号、到时刻**：§2 的 D1–D2 剩余任务均标明唯一主责角色与已确认认领人（姓名/GitHub 账号）；`Be` 2 人、`Qa`、`Ops`、`Pdm`、`Arc` FTE 与 `Alg=0` 写入认领表；尚未提供登录名的字段有唯一补录责任人与最迟时点（不晚于 `D1 18:00`）。
- [ ] **A3 范围与非目标红线书面确认**：Must 20 不裁不减、`web/` 与生产/tag/冻结迁移/私有材料红线经 `Pdm`+`Arc` 勾选确认；`Q-02` 属性与版本名原则结论明确。
- [ ] **A4 今日目标与不做的事对齐**：§1.7 今日目标与「D1 当天明确不做的事」向全员宣贯且无异议（有异议写明调整结论与签署人）。
- [ ] **A5 决策无「裸待定」**：`KD-01`～`KD-10` 每项要么勾选了明确选项并记录决策人确认，要么落为 `ACT-D1-NN`（含唯一负责人、最迟截止时间、验收人与逾期升级对象）。
- [ ] **A6 下午硬节点已锁定**：P3-8 专题会（`16:00–16:30`）、`G-04` Draft（`18:00`）与 `E-01` 主备拍板（力争 `11:15`、最迟 `18:00`）的责任人和验收人清楚。

### B. M0 里程碑退出准则（`D2 2026-12-29 18:00`；严格对齐计划 §3.2 M0 七条，**不放宽任何一条**）

| M0 条款 | 当前基线下的具体完成判据与所需证据 | 签署 / 核验人 | 当前（2026-12-27）状态 |
|---|---|---|---|
| **① 纪要与认领表发布** | `D1 11:30` 启动会纪要与任务认领表已归档发布，链接/仓库路径填入本栏：`<D1 回填实际路径/链接>` | `Pmo` 发布；`Pdm`、`Arc` 验收 | 预填模板就绪；待 D1 实际确认归档 |
| **② PR #15 去向与分支基线同步、新 SHA 记录** | PR #15 已合入 `main`（已满足），`73d89f2` 同时为 `origin/main` 与 `origin/dev` 祖先（已实测满足）；`origin/dev` 与 `origin/main` 同步路径明确（文件树已完全一致；`main` merge commit `5792e28` 按 `KD-01` 回流 PR 或由 `Arc` 签认树等价）；记录 D2 最新 `origin/dev` 完整 SHA；在**全新 clone** 检出该 SHA 执行 `go build ./...` 与 `go test -count=1 ./...` 均退出 0（附命令输出/run URL）。D2 12:30 前 `Pmo` 更新计划 §11.3 | `Pmo`（记录）+ `Arc`（拓扑确认） | 部分已满足（PR #15 祖先、当前同树已实测）；D2 最新 SHA 与回流/签认待 D2 回填 |
| **③ 分支规则确认为从最新 `origin/dev` 切出** | 开工公告/纪要明确规则；抽查 D1–D2 新提 R1 PR 的 `merge-base` 包含当前基线提交与 `migrations/schema_0006_source_url_and_auth_source.up.sql`，`base` 均为 `dev`，无 PR 目标 `main` 的日常任务分支 | `Pmo` 核查 + `Ops`/`Qa` 抽查 PR | 待 D1 公告与新 PR 产生后核验（历史旧快照分支不自动合入） |
| **④ bundle 处置 PR 已提交或合入** | `bundle/woodpecker-dev.bundle` 按 `KD-02` 完成普通 untrack + `.gitignore *.bundle` 的 PR（已提交或已合入均可满足 M0 ④ 原文；合入状态如实记录，最终 `EXIT-01` ④ 要求治理落地）；或 owner+`Arc` 书面批准的白名单理由与位置已归档 | `Pmo` 核验 PR 链接；`owner`+`Arc` 批准（白名单时） | **未满足**（`bundle/woodpecker-dev.bundle` 仍在库、`.gitignore` 未加规则） |
| **⑤ 测试环境通过 QA 独立验收** | `Qa` 在 L2 真实环境独立实测并签署 `ENV-01`～`ENV-08` **8/8 通过**（含 `/api/v1/healthz`、`/api/v1/readyz` 200，生产关闭 docs/强密钥拒绝，非服务器外部机器实测 PG/Redis/mock/metrics 无公网暴露，直连伪造 `X-Forwarded-For` 不绕过限流，库名 `_test`，metrics 白名单与无密钥泄露，非部署人 ≤20 min 按私有交接卡干净重建）；`Arc` 完成安全端口与代理抽查。附真实命令输出与私有交接卡受限位置指针（公网文档不写明文密钥） | `Qa`（独立签署）+ `Arc`（安全抽查） | **未满足 / BLOCKED**（QA 既有报告 0/8 正式签署；Ops 离线包未在共享目标机完成 R1 验收） |
| **⑥ P3-8 子项结论全部签署（零「待定」）** | `SEC-R1-P38-01`～`05` **5/5** 在私有 ACL 决策表中取得明确三选一结论（R1 修含验收/负责人/人日/等额置换或已闭环吸收说明；接受风险含补偿/残留/到期日/签字人；延期 R2 含理由/R2 负责人），`Pdm` 正式签字、`Arc` 风险知情签字、`Qa` 可测性确认；公网仅同步 5 列脱敏摘要。计划目标 `D2 12:00`，按 G-02 特许硬顺延**最迟不得超过 `D2 18:00`** | `Pdm`（主签）+ `Arc` + `Qa` 负责人 | **未满足**（提取完成，但 Pdm 尚未对 5 子项签署三选一结论；旧稿 BLOCKED 快照作废） |
| **⑦ 真实模型质量门槛属性与版本名确认** | `Q-02` 属性（建议/预审：条件 Should）与候选版本名（建议/预审：`v0.2.0-rc.1`）在 G-03 / 纪要 §11.4 A 中由 `Pdm` 正式签署，`Arc`/`Qa`/`Pmo` 等按 §11.4 A 签署齐全 | `Pdm`（拍板）+ §11.4 A 各签署人 | 预审结论已出（Pdm 预审稿 §1）；待 D1 11:30 / D2 12:00 正式签署到当前基线 |

> **M0 未全过时的处理规则（防止全项目停摆，也绝不假报 M0 完成）**：若 M0 仅卡在外部环境门（如 ⑤），不依赖共享环境的 L1 CI 开发（`G-04` workflow、`E-02` 守门脚本、`E-04` 框架预写）照常推进；但 **PMO 不得宣布 M0 完成**，必须当天标红未过条款、给出责任人与恢复时点并升级 owner/`Arc`/`Pdm`；P3-8 门禁逾期未签署时按 G-03 口径**不得打 `rc` tag**。M0 全部满足后才关闭 M0 进入 M1 封板冲刺（计划 M1 退出条件 ①–⑨ 同样不放宽）。

## 1.7 今日目标与明确不做的事（`D1 2026-12-28`）

### A. 今日必达目标（全部可检查，按优先级排序）

1. **`11:30` 纪要、认领表与原则范围确认准点归档**：90 分钟时间盒不超时；纪要含实际起止/出席确认、实名与 GitHub 账号映射（未到的由本人在当日最迟 `18:00` 前补签）、非 Be 角色 FTE 与 `Ops` 重点窗口日历锁定、`Alg=0` 显式登记；Must 20 / `Q-02` 条件 Should（原则复核）/ `v0.2.0-rc.1` 命名与五条红线经 `Pdm`+`Arc` 确认；每个 `KD` 要么有勾选签署、要么有带唯一负责人和最迟截止时间的 `ACT-D1-*` 行动项。
2. **`12:00` 前 P3-8 私有输入核对与放假日历核对闭环**：`Pdm`、`Qa` 完成对私有 ACL 文件的 SHA-256 回执核对；`Pmo` 发布公司放假是否平移 `D#` 的明确公告（无额外假则明确写「原日历不变」）。原「15:00 向 owner 索取 P3-8 原文」升级**已取消、不执行**。
3. **`16:00–16:30` P3-8 专题会形成 5 子项明确结论方向**：`Pdm` 主持对 `SEC-R1-P38-01`～`05` 逐条三选一（`Arc` 先按 PR #21 后最新代码给出闭环状态技术备注），明确哪些零净增人日吸收、哪些产生 R1 修复工作量及对应置换对象（严格按 §2.3 第 3 条等额置换，禁止只加不减）；公网仅同步 5 列脱敏字段。正式签署仍在 `D2 12:00`（硬上限 `D2 18:00`）。
4. **锁定 M0 环境与权限外部依赖（今日最重要的外部解锁）**：
   - `E-01` 主/备 L2 落点拍板（力争 `11:15` 当场定，最迟 `18:00`），明确提供 Docker 机器、SSH/密钥授权与既有业务协调的具体责任人与到位时刻，倒排确保 `D2 12:00` Ops 能交环境、`D2 18:00` QA 能签 8 项验收。
   - `KD-07` 权限闭环：`owner` 确认非作者人类 Approve 人、核查外部 `woodpecker`（id `1109082`）隔离状态、明确 A/B token 映射，预约 `D3`/`D4` ruleset admin 窗口；`woodpecker` 于 `16:00` 前交审查协作说明。
5. **CI 与测试底座进入实质执行（不等 M0 环境）**：
   - `Ops`（后端 A 支持 0.5 Be 内 YAML 工作）于 `D1 18:00` 前提交**从最新 `origin/dev` 重基**的 `G-04` Draft PR（覆盖 `ci.yml` `push` 加 `dev`、`workflow_dispatch`、固定名 `postgres-rewrite`，`e2e.yml` PR `paths` 收敛为仅 `web/**`；按 `KD-09` 结果决定是否同含 R-06/R-07），用 GitHub Actions `pull_request` 跑出首轮真实 CI 信号。
   - 后端 A 推进 `E-02` 剩余 skip 守门（附 `-json` 样本与 `KD-04` 方案验证）与 `B-03` 新基线测量要点；后端 B 交修订版 `E-03` 接口草案（对照 QA 用例表与当前代码）并启动 SSE 现状表基线刷新。
6. **`18:00` PMO 台账更新**：完成《基线锁定记录》当前基线补记（`e22a835`/`5792e28` 同树、剩余 `bundle` 状态）与风险台账校准（原 `RK` 概率刷新 + NB-4 `R-01`～`R-09` Owner 落位 + 新风险 `NR-01`～`NR-04` 入册）。

### B. 明确不做的事（分「D1 当天不做」与「R1 全程非目标红线」两层，逐字对齐或确认）

#### B-1. D1 当天明确不做（防忙错方向、防越权、防重复劳动）

1. **不重写已合入的代码修复**：不重新实现 `E-02` 已合入的 `_test` 拦截、连接池关闭、`sync.Once` 迁移、`DEF-E02-01/02` 修复；不重做 PR #21 的 32 项缺陷修复与 NB-4 的指标/告警/看板/runbook。发现旧实现有新 bug 时，按缺陷流程提最小增量修复 PR，绝不整段推翻重写。
2. **不再索取或重复提取 P3-8 原文**：原 `D1 12:00` 提取与 `15:00` 升级 owner 动作取消；公网 Markdown、PR 正文/评论、Issue、CI 日志/artifact 中**绝不出现 P3-8 子项标题、原文句子或具体绕过步骤**。
3. **不重复提归档 PR、不碰旧基线分支**：不再开「把计划/22 份文档搬进 `dev`」的重复 PR（PR #16 已在 `dev`）；禁止从本地旧 `main@29e50da`、`DEV0@748218c` 或远端 `trae/agent-*` 快照分支直接切开发分支；不强推 `main`/`dev`、不为清理 bundle 重写公开 Git 历史。
4. **不把替代工具/NB-4 结果冒充 R1 任务完成**：不把 NB-4 `tests/obs/llm_stub.py` 当成 `E-03` 已完成（它是查询文本标记触发的外部桩，不是 `internal/mockllm` 的模型名后缀扩展，且不提供 E-03 要求的 prompt ring buffer 与 rerank/向量区分契约）；不把 NB-4 14 条 AC 签核通过写成 R1 黑盒 `AC` 或 `EXIT` 已通过。
5. **不在启动会上陷入实现细节长辩、不提前铺非关键代码 WIP**：单点技术争论超 3 分钟未收敛即记录双方观点与证据、另约 ≤20–30 分钟专题会；`D1–D2` 不提前大面积铺开 `B-01`/`B-05`/`B-07` 主体代码挤占 M0 与 CI 人力（每后端 `In Progress` ≤2，保持焦点）。
6. **不擅自做权限/远端状态变更，不伪造链接或代签**：本材料 PR 只提不合；PMO 本次不批量创建 Milestone/Issue、不改 ruleset、不合并任何 PR；不编造 Milestone/日历/看板/私有服务 URL；任何 PR 未经「`woodpecker` 审查记录 + 非作者人类 Approve」闭环不合并，严禁作者用同账号自审顶替。
7. **不用假绿手段催进度**：禁止给 CI 加 `continue-on-error`、自动 rerun 洗绿、临时 `t.Skip` 或放宽测试断言；禁止把已知 9 个前端失败的 `e2e smoke` 设为后端 PR 必需检查，也禁止为修它去改 `web/e2e`。

#### B-2. R1 全周期范围红线与非目标（沿用计划 §1.3，D1 由 `Pdm`+`Arc` 确认）

- **不改 `web/`**：不修改 `web/` 下任何文件（含 `web/src`、`web/e2e`、`package.json`/lockfile、配置、样式、文案；`web/src/api/openapi.json` 与 `schema.d.ts` 在未按 `KD-08` 路线 1 取得 owner 书面特批前同样**不可改动**）。`ci.yml` 既有 `web` job 与 `Dockerfile`/`release.yml` 既有前端构建打包阶段**原样保留执行**，属回归验证而非前端开发。
- **不上生产**：不做生产部署、灰度、割接、DNS/正式域名切换或真实用户数据迁移；`47.108.65.68` 仅作隔离测试资源，PG/Redis/mock/metrics 不得公网暴露。只打 `v*-rc.N` 附注预发布 tag（GitHub `isPrerelease=true`），**绝不推 `v0.2.0` 正式 tag**；tag 一经推送**绝不删除或强移复用**，失败递增 `rc.N+1`。
- **不改写公开 Git 历史与冻结迁移**：`schema.up.sql` 与 `schema_0001`–`0005` 原冻结字节不变，已合入的 `schema_0006` 同样冻结；后续迁移一律新增 **`schema_0007_*.up.sql` 起未占用序号**（本次已最小校准计划与护栏门禁）；严禁提交 `.down.sql` 或事务内 `CONCURRENTLY`（PR #21 已加静态门禁）。
- **不扩产品功能 / 不大改架构依赖**：不做 PDF/Office 新格式、多租户计费配额、新向量库、突破 50 候选的深分页、邮件 outbox 自动重试、新 CLI/桌面形态、OIDC 新流程；不更换 PG/Redis/asynq/Gin 或升级大版本框架/Go、不引重型测试平台（测试脚本优先 Go 标准库/现有依赖与 **Python 3 标准库**）。
- **其他非目标**：不做 `ENCRYPTION_KEY` 在线轮换（只验证保管、恢复用原密钥可解密并文档禁直接换 key）；不做全仓代码注释历史 `md/` 引用大扫除（登记 R2 技术债，只修对外关键指引）；不做大规模生产 QPS 压测调优（只做约定规模基线延迟与 30 分钟 Soak `EXIT-09`）。
- **评测语料与私有材料保护**：冻结语料 `internal/repo/testdata/real_corpus/**` **零字节改动**（其中的历史 `md/` 文字属快照内容，豁免链接修复）；私有 `md/`、`.attachments/`、P3-8 私有报告与提取文件不入公开 Git/PR/Issue/CI artifact，**绝不发送给任何外部模型/Embedding API**。

---

# 第二部分：按当前基线重排 D1–D2 任务认领

## 2.1 提前完成总盘点：哪些已提前交付、哪些仍算整卡未完成

### A. 两条不可动摇的记账纪律

1. **整卡 `Done` 当前为 `0/20` Must**：计划 §7.1 与 §6.1 规定，进 `Done` 必须满足九条 DoD（含 CI 必需门禁、契约/文档同步、`woodpecker` 审查与非作者 Approve、验收人勾选确认）。目前 22 张卡中**没有一张**完成全部验收，故每日进度口径「`Must 完成数 / 20`」在启动会上如实报 **`0/20`**，同时在括号中补充「已提前完成子项与剩余工时下降说明」，既不虚报也不抹杀已交付工作。
2. **「代码/文档已合入」与「整卡验收通过」分开记账**：下面列出的已提前完成项，负责人在剩余工作中**只补缺口、不重写已完成部分**；对已合入代码若在本次专项测试（如真 PG `-count=2`、跨进程黑盒、故障演练）中发现新缺陷，按 §6.4 缺陷 SLA 新建缺陷条目修复，不倒退抹杀已完成的子项事实。

### B. 已提前入库的 9 组书面/提取交付 + 2 套离线工程包（按原计划交付节点对照）

> 重要提醒：下列书面材料多在 `2026-12-25`～`2026-12-26` 编写，**核对基线写的是 `DEV0@748218c`**。PR #21、PR #18、NB-4 随后合入，改变了代码行号、部分行为与迁移链，因此签收方式是「**基线复核 + 差异修订 + 本人确认**」，而不是不看内容直接打勾。

| # | 原计划交付项（原节点） | 已提前入库的位置 | 对应角色 | 基线复核要点（不重写，只校差异） | 复核签收时点 |
|---|---|---|---|---|---|
| 1 | P3-8 技术事实提取（Arc，`D1 12:00`） | [r1-p3-8-extraction-status.md](./r1-p3-8-extraction-status.md)（`COMPLETED`，5 子项）+ 私有 ACL 文件（SHA `f0d9c5a0…bd20`） | `Arc`（提取）→ `Pdm`/`Qa`（使用） | 技术提取本身已完成；但 **PR #21 晚于提取合入**，`Arc` 需在私有 ACL 文件中补充「PR #21 后各条目代码闭环状态是否有变化」的简短备注，防把已被 PR #21 修掉的点误报为未修风险 | 分发核对 `D1 10:00`；专题会前状态备注 `D1 16:00` 前 |
| 2 | 技术护栏与收敛意见（`G-02`，Arc，`D2 12:00`） | [docs/design/r1-guardrails.md](../design/r1-guardrails.md)（及同字节副本 `./r1-guardrails.md`）、[收敛意见](./r1-baseline-convergence-opinion.md)、[mock 评审模板](../design/r1-mock-review-template.md) | `Arc` | 护栏已在库；**迁移编号门禁因 `schema_0006` 占用需改为 `0007` 起并扩冻结集至 7 个**（本材料 PR 已按护栏自身 §1.3 第 4 条做最小校准，待 `Arc` 审查确认）；其余章节标注的行号为 `DEV0` 行号，引用时以当前源码复核 | 护栏校准 PR ready `D2 12:00`（本 PR 已预置 diff）、合入确认 `D2 18:00` 前；mock 原则结论 `D2 12:00` 前 |
| 3 | Pdm 范围/门槛、`Q-02` 属性与模型语料输入（`G-03` 部分，`D1 11:30` / `D2 18:00`） | [r1-d1-d2-pm-deliverables.md](./r1-d1-d2-pm-deliverables.md) | `Pdm` | ① Must 20、`web`/生产红线、`Q-02` 条件 Should、`v0.2.0-rc.1` 已有明确预审拍板；② 稿内 P3-8 段为「原文未获取 BLOCKED」旧快照，须用 Arc 已提取的 5 子项替换为正式签署流程；③ C1/C2 manifest 基于 `DEV0` 已发生漂移（实测见 §3.2 C），须重签 v1.1；④ 人力段按已增派 2 人更新 | `D1 11:30` 原则复核；`D2 12:00` 正式签 G-03；manifest v1.1 `D2 18:00` 前 |
| 4 | 测试策略与验收追踪表 v1（`Qa`，`D1 17:00`） | [r1-test-strategy-and-acceptance-matrix-v1.md](./r1-test-strategy-and-acceptance-matrix-v1.md) | `Qa` | 三层测试边界、`AC-01`–`AC-12` 配额（E-04=12、B-01≥16，总 28）与 SLA 框架已齐；需更新注记：`E-02` `_test` 护栏已合入、`AUTH_007` 后端常量已由 PR #21 修正（Swagger 文案为避 `web` diff 保持原文，测试断言注意区分）、skip 口径待 `KD-04` 落定、NB-4 指标断言与 R1 `AC` 编号区分 | `D1 17:00` 前完成复核注记并自签 |
| 5 | `E-03` 接口草案（后端 B，`D1 18:00`）与 QA 验收用例表（`Qa`，`D2 12:00`） | [d1-e03-mock-llm-interface-draft.md](./d1-e03-mock-llm-interface-draft.md) + [r1-e03-mock-llm-acceptance-cases.md](./r1-e03-mock-llm-acceptance-cases.md) | 后端 B / `Qa` | 草案已给 `<base>--<mode>--r=<run>--d=<N>` 语法、`--semantic` 向量、`--overlap` rerank、7 类故障与 `/stats`/`reset`；复核其与护栏 §5、QA 用例表【待评审冻结】字段的一致性、prompt ring buffer 字段是否满足「重生成 prompt 不含后续轮次」断言，以及 `chat_ask.go` 新行号与 PR #21 修复后的 SSE 交互 | 后端 B 草案修订版 `D1 18:00`；`Qa` 用例表基线复核勾选 `D2 12:00`；正式评审 `D2 15:30–16:00` |
| 6 | `E-04` 首批 12 场景步骤与数据清单（`Qa`，`D2 12:00`） | [r1-e04-first12-scenarios.md](./r1-e04-first12-scenarios.md)（12 个顶层方法名与配额已列，状态 12/12 Not Run） | `Qa` | 核对是否受 PR #21 SSE 行为变更影响（12 场景不依赖 E-03 故障模式，主要确认 `AUTH_007` 流程、`finish_reason=length` 不在首批常规断言冲突、引导改密流程）；明确仍为 **Not Run**，不得把场景文档当测试通过 | `D2 12:00` 基线复核勾选（省出的时间转 `E-01` 验收准备） |
| 7 | 《SSE 与越界引用现状核对表》（后端 B，`D2 12:00`） | [d2-sse-citation-current-state.md](./d2-sse-citation-current-state.md)（297 行，明确标基线 `748218c`） | 后端 B | **必须刷新到当前 `origin/dev`**：PR #21 改了 Continue 引用绑定（用旧基底 sources）、前导空白保留、error 前释放占位租约、`finish_reason=length` 落 `interrupted=true`、删模型 FK 竞态降级与 SQL 不回显、MCP `source_index`、同会话进程内并发新 Ask 互斥；行号已变（如 `chatMaxAttempts=2` 现于 `chat.go:22`，重试与落库循环在 `chat_ask.go:581–662`）；二次越界仍落库见当前 `chat_ask.go:652,662` | `D2 12:00` 前交当前基线修订版（`D1` 下午先改代码事实段） |
| 8 | `B-02` 历史夹具提取清单与 `schema_0005` 脏数据夹具初稿（后端 B，`D2 18:00`） | [d2-b02-legacy-fixture-extraction.md](./d2-b02-legacy-fixture-extraction.md)（577 行，含 `0fdfa65` 非 commit 哈希而是内容哈希前缀、真实 commit `35c8a6c…` 等关键考据；明确写「未在真 PG 执行 SQL」） | 后端 B | 3 个白名单 SHA 常量未变（`database.go` `legacyBaselineChecksums` 仍为 3 个）；需补：`schema_0006` 已存在后的 `applied_migrations` 终态校验（所有后续增量按字典序补齐）、`0006` 清洗 `source_url` 的覆盖关系说明、明确清单内 SQL 尚未在真 PG 执行的待验证标记保留到 `B-02` 实测 | `D2 18:00` 前交基线校准版（补 `0006` 注记） |
| 9 | `B-03` PG 检索基线测量执行计划与 CI 基线确认（后端 A，`D1 18:00`） | [docs/design/r1-b03-pg-baseline-plan.md](../design/r1-b03-pg-baseline-plan.md)（`docs/iteration/` 另有同名早期副本；文档内含 12-26 12:50 的旧 `postgres` 红灯动态，已被后续 CI 转绿超越） | 后端 A | ① 文中 `postgres` CI 红灯是 12-26 中间态，**当前 `origin/dev` PR CI 与 `main` push CI 的 `postgres` 均已转绿**（run `52080186539`、`52080673046`），更新状态；② PR #21 把 PG 模糊支改为 `word_similarity` 显式阈值并调整关键词行为，**原 SQLite `14/34` 与改写约 `30/34` 仅作参照**，正式下限必须按 PR #21 后代码在真 PG `-count=3` 实测冻结；③ 方案预演的 `postgres-rewrite` 依赖 `G-04` job 就绪 | 更新要点确认 `D1 18:00`；正式冻结仍 `D4 18:00`（不提前到 D1 拍死下限） |
| 10 | `G-04` 离线工程包（`Ops`，原 `D1 18:00` Draft 前置材料） | `ops-r1-d1-d2/g04/`：`rendered/ci.yml`、`rendered/e2e.yml`、`feat-r1-g-04-ci-gates.patch`、`rulesets/*.json`、`apply-rulesets.sh`、`Draft-PR-G-04.md`（PR 正文草稿） | `Ops` | 离线补丁只改 `ci.yml`、`e2e.yml`、`README.md`，内容含 `dev` push、`workflow_dispatch`、`postgres-rewrite` 与 `e2e` paths 收敛；但基于**旧基线**生成，且未含 NB-4 R-06/R-07 与 E-02 skip CI 接入；**远端分支与 PR 均未建**（本 PR 核对远端无 `feat/r1-g-04-ci-gates` 分支） | 从最新 `origin/dev` 切分支重基应用并推 **Draft PR**：`D1 18:00`；正式合入仍 `D3 12:00` |
| 11 | `E-01` 离线环境工程包（`Ops`，原环境交付前置材料） | `ops-r1-d1-d2/test-env/`：`feat-r1-e-01-isolated-env.patch`、`origin-dev-to-e01.diff`、[非密版交接卡](../../ops-r1-d1-d2/test-env/环境交接卡-非密版.md)（包内含 `deploy/test/`） | `Ops` | 交接卡自述离线自测 36/36、真二进制强密钥拒绝 7/7 通过，但**真 Docker 共享实例未拉起、`deploy/test/` 未合入 `origin/dev`**；须重基到当前 `origin/dev` 提 PR，并在选定目标 L2 机器实测后由 `Qa` 独立验收 | 目标机拉通自测 `D2 12:00` 前；`Qa` 独立验收 `D2 18:00`（`deploy/test/` PR 合入按评审 SLA 推进） |

## 2.2 已由缺陷扫描（PR #21）与 NB-4 提前完成的内容专表（防重复排期、防误抵扣）

### A. 缺陷扫描 PR #21（32 项修复）与相关前置合入的映射

> PR #21 官方计数口径：6 类共 **32 项**（10 + 4 + 7 + 4 + 2 + 5 = 32），另附 **1 项迁移禁 `CONCURRENTLY` 预防性静态门禁**（不计入 32 项），新增 **50 个顶层回归测试函数**。以下分类计数与内容均照 PR #21 正文与对应 commit 核对，不自创条数拆分。

| 来源 / 领域（官方分类数） | 已提前完成并合入的内容（含关键 commit） | 对应 R1 任务覆盖关系 | **仍未完成、不得抵扣的部分** |
|---|---|---|---|
| **PR #21 · auth / session / API Token（10 项）**<br>（修复 commit `c6a5856` 等） | 改密/重置 CAS 缺失与整行 `Save` 覆盖、`token_version` 非原子自增与 JWT 中间件信任旧 `claims.AdminRole`、并发登录失败计数丢失绕过锁定、`AUTH_007` 常量原错写为 `AUTH_07` 已修正（运行时常量）、API Token 配额并发超限与过期 token 占用配额、存储故障被误当 401 记 `unknown_user`、OIDC 未校验 `userinfo.sub` 与 `id_token.sub` 一致、已禁用管理员撤角色误触 `USER_003`、本地建号 `auth_source=0`。PR 附 12 路并发改密（修复前 12 全 200 → 修复后恰 1 成功）、20 路并发错密码计数、30 路并发建 Token（上限 20 恰好 20 成功）等真 PG17 证据 | 大幅前置 **`B-07`**（账号凭据/OIDC/Token/并发改密安全项）与 **R1 AC-01/AC-02 对应的底层行为正确性**，减少 E2E 首次跑红概率 | `B-07` 要求的**真进程黑盒矩阵**（E-01/E-04 就绪后独立执行、审计断言与跨重启证据）未跑完；Swagger 描述文案为守 `web` diff 门禁未改（运行时已是 `AUTH_007`），QA 断言用运行时常量；PR #21 自述残留：管理员 PATCH `status` 与 `is_admin` 两字段独立事务窗口（合并单事务留后续）、OIDC 一次性 code 内存态在多 API 副本无会话亲和下的跨实例兑换限制（不属本轮新存储改造，须如实写边界） |
| **PR #21 · 检索与 rerank（4 项）**<br>（`38b0ef2`、`06a367e`） | rerank `params.top_n` 截断时未返回候选被填 `0` 分混入、越界/重复索引静默接受（改为截断正确与畸形 index 走 RRF 降级）；PG 模糊支误用 `<<%`（strict_word_similarity）导致非整词边界词形漏召回（改 `word_similarity` 显式阈值，`deploys` 对 `deployment guide` 由 0 命中变可召回）；SQLite 关键词腿误加向量模型/维度过滤（已与 PG 对齐不按模型过滤）；查询改写 `drain` 忽略 `ChatDelta.Err` 把半截改写写入缓存（出错流不再缓存） | 直接覆盖 **`B-06`** 中「rerank 异常索引降级」「关键词一路不按模型过滤的代码行为对齐」等底层点；覆盖 **`Q-01`** 中「改写报错回退原查询且不缓存坏结果」的部分代码前提；改动 **`B-03`** 的检索 SQL 基线表现 | `B-06` 的维度/entry 隔离、`min_similarity=0/1` 边界、库级模型覆盖与重建索引闭环（`CountChunksNotUsingEntry` 归零）、失败重摄取可见性产品规则（`D5 12:00` 前 `Pdm` 签）、候选上限/分页防溢出测试未做；`Q-01` 的 `shouldRewriteQuery` 触发阈值逻辑未变（`minRunes` 默认 10、汉字占比条件不变），「那第二种呢」5 字与 `CHANGELOG` 口径校准及方案 A/B 签署未做；**`B-03` 的 PG `-count=3` 命中整数与改写独立下限 `rewriteKeywordHitAt5Floor` 必须在 PR #21 后重测冻结**（测试里 `keywordHitAt5Floor=14`、过时注释 `2/34`/`9/34` 与 `assert.Greater(kwHitAt5, 14)` 现状仍在，须按 D4 计划处理） |
| **PR #21 · SSE 会话落库（7 项）**<br>（`f152ce6`、`9e4765f`） | Continue 用新检索结果重算旧 `[n]` 引用致错绑/零命中清空（改绑定旧引用稳定资料表）；Continue `TrimLeft` 删必要前导空格/缩进；终态 `error` 帧先于占位释放致立即重试撞 422（改先释放租约再发 error）；`finish_reason="length"` 截断落 `interrupted=false` 封死 Continue（改落 `interrupted=true` 可续写）；`SaveGeneratedMessage` 与删模型条目并发撞外键丢整篇回答且 `INTERNAL` 回显 SQLSTATE（降级与脱敏）；MCP `ask` 引用清单误用 `Seq` 替代 `source_index`；同会话并发新 Ask 轮次交错致 Regenerate 错配提问（加进程内互斥拒绝） | 直接前置 **`B-04`** 的 Continue 一致性、错误时序、截断续写、MCP 编号、进程内并发 Ask 互斥等修复点；同步改善 **R1 AC-07/AC-09/AC-11** 场景的底层行为 | **关键未修项**：第二次（`attempt=1`）仍越界引用时**依然走 `persist(answer, citationsOf(answer, hits), ...)`**（当前 `chat_ask.go:652,662` 实测仍在，`chatMaxAttempts=2` 于 `chat.go:22`），正文可能残留悬空 `[n]` 而引用列表已过滤——`B-04` 产品规则 A/B 签署与修复**完全没做**；SSE 状态机/`reset`/错误码/落库契约文档与 Swagger 对齐（受 `KD-08` 约束）未做；断开/上游中断 4 组合、慢旧快新 `gen_version` fencing ≥20 轮交错、20 轮 race、限流 429 `RATE_LIMITED`、MCP `reset` 缓冲不拼接与超时等黑盒/并发专项未齐；PR #21 自述**进程内互斥只管单 API 进程，多 API 副本无会话亲和时跨实例并发新 Ask 仍可能行序交错**（需 DB 租约/同事务预占的后续专项，列入 `B-04`/`B-01` 风险观察） |
| **PR #21 · 摄取与 URL 抓取（4 项）**<br>（`e7998b2`） | 文件清单 upsert 结构体 `Assign` 跳过 nil 残留历史 `error`/`content_hash`（改显式 map 写入 NULL）；DNS 解析失败被误判策略拒绝 `ErrURLBlocked`（0 重试）（改归**可重试可达性错误**并区分 `ErrBlocked`）；GBK/UTF-16/NUL 文本未归一 UTF-8 触发 `22021` 及 HTML 块级 `.Text()` 粘连；SQLSTATE 22/54000 确定性数据异常误判可重试 3 次并回显裸 SQL 错误（免重试且不泄 SQL） | 前置 **`B-05 REL-04`**（确定性失败免重试 vs 瞬态重试）与 **`B-06` 重摄取残留清理**的部分实现前提；改善 **`B-07`** 敏感信息泄露面 | **注意测试口径变化**：`REL-04` 断言「不存在目标 0 重试拒绝」时**不能用不存在的 DNS 域名当策略拒绝样例**（DNS 失败现在按可达性故障走递增重试），必须用 `ErrGitRefNotFound`、认证失败、超尺寸或未放行 CIDR 拒绝样例！URL 重定向每跳 SSRF 拦截、`169.254.0.0/16` 在宽 CIDR 下仍拒、代理绕过计数为 0、符号链接与敏感文件排除等仍需 `B-07` 矩阵实证 |
| **PR #21 · 迁移与并发（2 项）+ 预防门禁**<br>（`0d43e80`） | 迁移 runner 事务无 `lock_timeout` 且外部持锁会无限等并堆积启动副本 → 设会话级 `lock_timeout` 15s（实测外部持锁基线 >24s 阻塞 → 修复后 15.04s 以 `55P03` 回滚退出且无残留 `applied_migrations`）；`schema_0005` 清洗遗漏 `documents.source_url` 与 `message_citations.source_url` 及读侧出口脱敏、非贪婪正则对密码含未编码 `@` 残留尾段 → **新增 `schema_0006` 迁移清洗回填并按贪婪到最后 `@` 出口脱敏**；预防门禁：`migrations_test.go` 禁止 SQL 含 `CONCURRENTLY`（防事务内 25001） | 前置 **`B-02`** 的并发启动锁安全与 `0005`/`0006` 清洗覆盖的一部分；冻结迁移 `0001`–`0005` 原 SHA 实测未变 | `B-02` 完整迁移真库矩阵（全新库终态对比、3 个历史白名单基线升级与幂等/advisory lock 并发、无校验和拒绝与显式 `TrustUncheckedsummed` 回填、篡改 checksum 拒启、非白名单旧 checksum 拒放行、冻结守卫脚本与负向测试）未做；`0006` 已改变「新迁移从 `0006` 起」的旧门禁文字（本次已最小校准为 `0007` 起，见计划 §0.2 与护栏 §1） |
| **PR #21 · Worker 生命周期与任务状态机并发（5 项）**<br>（`14333b3`） | 领取任务后读文档临时故障 `d.ID` nil 解引用 panic；入队补偿传 `docID=0` 只终结任务致文档永久卡 `pending`（Retry 422）；排队超时清扫 `NOT EXISTS` 漏判 `queued` 误杀排队中文档；fencing 写事务与删除文档反向锁序 `40P01` 死锁（基线 24 轮 12 次死锁 → 修复后 0 死锁，加测 `-count=5` 120 轮仍 0）；优雅停机链路（`ShutdownTimeout` 8s 与外层 30s 错配、停机 ctx 不进 handler、停机取消误走业务 fail 扣重试、`Server.Run` 返回时 Process 仍在写库即关 DB/退出——修复后子进程 `SIGTERM` 实测 555ms 退出且任务恢复 `queued` 由存活 worker 跑成功） | 直接前置 **`B-05`** 的补偿一致性、僵尸清扫不误杀、写删锁序防死锁、优雅停机不丢任务等生产代码正确性（对应 `REL-01`/`REL-03`/`REL-05`/`AC-12` 底层机制） | **`B-05` 交付物本体（`tests/fault/` 7 组可重复 Python 故障编排脚本与 `REL-01`–`REL-07` 真 Docker 报告）完全未做**：`REL-01` 双 worker SIGKILL 回收窗口不变量、`REL-02` pause/unpause 后迟到写 fencing（旧实例迟到分块/进度不能覆盖新结果）、`REL-03` Redis 中断假 `queued` 与 `RunQueuedSweeper` 独立运行窗口、`REL-05` 50 并发文档 × `WORKER_REPLICAS=2` 及相同显式 `WORKER_ID` 行为核对（护栏 §4.4 已有 Arc 裁定，照裁定写断言）、`REL-06` DB/Redis 停 60–120s 探针与致命错误非 0 退出/restart、`REL-07` ≥20,000 chunk HNSW 热路径延迟与跨进程 advisory lock 无残留，均需 L2 就绪后实测 |
| **补充前置：PR #18（`E-02` + `DEF-E02-01/02`）与 PR #15** | PR #18：`_test` 硬拦截、`OpenT` PG 池 `t.Cleanup` 关闭、按 DSN `sync.Once` 迁移、`DEF-E02-01` 指标全局状态跨轮重置、`DEF-E02-02` `TruncateAll` 对 `40P01` 有界重试。PR #15：31 组评审修复（可信代理 `SetTrustedProxies`、生产关闭首注册管理员、`WORKER_ID` 默认 hostname、裸数据/`ErrorBody` 契约、多向量/Token scope/备份脚本部分能力等） | `E-02` 主体代码提前落地；`G-01`/`B-07`/`B-02` 避开重复修复历史项 | `E-02` 的 skip 守门脚本与 CI 接入、Makefile `integration-pg`/`api-e2e` 与 README 命令说明、`-count=2` 独立对拍连接统计仍待收尾（整卡截止 `D4 12:00` 不变）；收口旧表 `TODO-R-06` 写的「建单并修复 DEF-E02-01/02」**代码修复已合入**，剩余仅为 QA 独立复核证据与建单状态回填（不需再写一遍修复） |

### B. NB-4 已交付成果与「能复用什么 / 不能抵扣什么」

NB-4 于 2026-12-27 由 QA 签核 **14/14 AC「通过」**（[追溯矩阵](../testing/nb-4-ac-matrix.md) §7）。它对 R1 的提前贡献和边界如下：

| NB-4 已交付 / 已验证事实 | 对 R1 的可复用价值（提前减负点） | **明确不等于完成的 R1 项（防误抵扣）** |
|---|---|---|
| **12 个新增指标族**：`stage_calls_total`（含 `query_rewrite` 超时双计去重与缓存命中不计口径）、rerank 三态、检索四结果 × 两 `source`、问答六终态/耗时直方图/引用重试计数、API/Worker 队列与 DB 摄取采集器与新鲜度指标等（PR #24～#27、`b2c782a` 等），且兼容既有 7 个指标族 | `EXIT-09` Soak 的吞吐量、终态分布、p95 延迟、错误/超时归因可直接用 Prometheus/这些 SLI 指标采集与对比，省去大量手工拼日志统计脚本；`B-04`/`B-05` 排查时已有现成指标观测面 | 指标观测不等于行为断言：问答六终态指标计数正确（NB-4 AC-04）**不代表 SSE 状态机/二次越界契约已满足产品不变量**；`query_rewrite` 指标去重**不代表 `Q-01` 触发规则与文档口径已校准**；`B-04` 若新增引用错误码进指标白名单须重测 357/400 预算（NB-4 `R-02`） |
| **11 条告警规则 `deploy/monitoring/alerts.yml` + 40 组 108 断言 `alerts_test.yml`**、Prometheus `alerting` 接线、Alertmanager 渲染脚本与 9/9 单测、Bearer Webhook 外发、回环绑定与 `METRICS_ALLOW_CIDRS`（PR #22） | 监控告警底座已交付并实测 11/11 firing、11/11 Webhook 到达、21/21 Bearer 匹配（AC-10）；默认回环绑定与白名单抓取已验证，减轻 `E-01`/`B-07` 中 metrics 暴露面的重复摸底（仍需在 R1 E-01 环境按 `ENV-04`/`ENV-07` 实测确认） | `make monitoring-test` **未接入 CI**（NB-4 `R-06`）、`race` 未单列 `./internal/metrics`（`R-07`）、`IngestFailureBurst` 多副本 `sum` 放大（`R-01`）、AM `timeout` 不支持（`R-04`）——均在 3.4 节跟踪，未关闭 |
| **19 面板 Grafana 看板与 provisioning**、**runbook `docs/runbook/observability-and-alerts.md`**、README/CHANGELOG 监控章节（PR #22；AC-14 文档阻塞 6 项由 PR #29 修复） | `R-02` 可直接引用/整合监控运维章节素材（不重写监控手册），AC-14 已证明修后文档可在干净环境照做复跑（48m 全流程、清理与基线一致）；`B-07` 可复用 Bearer/脱敏哨兵检查思路 | `R-02` 要求的 **三份指定文档**（`docs/runbook/test-environment-and-recovery.md`、`docs/api/sse-mcp-and-tokens.md`、`docs/release/r1-upgrade-and-rollback.md`）**均未创建**；看板剩 2 面板待业务触发核对（`R-09`）与 11 项非阻塞歧义（`R-05`）未闭环 |
| **队列采集器 `NOT_FOUND` 修复**（PR #28，`54c9a50`）：asynq 空 `default` 队列 `GetQueueInfo` 报 `NOT_FOUND` 视为空队列正常采集，消除健康空闲时 `queue_metrics_last_success=0` 与 `WoodpeckerQueueMetricsStale` 误报；测试 `internal/worker/queue_notfound_test.go` | 修复了 NB-4 原样验收暴露的真实产品缺陷；对 `B-05` 健康空队列下的队列状态观测是重要前置（不会再把「队列还没建」误报成采集器故障） | 只修指标采集层对 `NOT_FOUND` 的判读，**不改变任务队列/补偿业务状态机逻辑**，不抵扣 `B-05` 的 7 组故障演练 |
| **`tests/obs/` 验收工具链**（PR #23 + 修正 commit `8fa76fc`）：`run_ac10_l2.py`/`run_ac10_l2.sh`、`cleanup.sh`、`compose.obs.yml`、`llm_stub.py`、`webhook_receiver.py`、夹具 SQL、`selftest.py`（19 方法）及 AC-09 复核清单 | ① 给 `B-05`/`E-01` 提供已实战检验的 Python 标准库工程范式：容器 `stop/start/pause/unpause/network disconnect` 的 label 精确核验与 `try/finally` 恢复、双 label（project + `io.woodpecker.test`）强制清理、`.runtime` 临时密钥 0600/0700 管理与测后擦除；② `llm_stub.py` 可在 `E-03` 代码合入前作为部分早期黑盒联调的外部测试桩参考；③ `tests/obs/` 的 Python HTTP/SSE 客户端解析与脱敏写法可供 `E-04` 借鉴 | **① `tests/apie2e/` 目录仍未建**（NB-4 矩阵 AC-01 备注明写），R1 28 个顶层方法配额 0 完成；**② `llm_stub.py` 不能替代 `E-03`**：它按**查询文本标记**（如 `[[CHAT_OOB]]`）触发而非 `E-03` 的模型名后缀契约、无内容感知语义向量的固定相似度差值契约、无 `/_test/stats` 最近 50 次 prompt 的 ring buffer（`B-04`「重生成 prompt 不含后续轮次」断言依赖它）；`B-05` 的 7 组指定业务不变量与 `tests/fault/` 入口仍需专门编写 |

<a id="d1-d2-reclaim"></a>

## 2.3 D1–D2 任务认领重排总表（覆盖全部 22 张卡；Must 20 范围与整卡截止不变）

> **读表说明**：`D1 交付` 与 `D2 交付` 列是本次**按当前基线重排后**的 48 小时执行承诺（替代计划 §10.1 中已被提前完成的原步骤描述）；`整卡原截止` 列保持原计划不变。凡「实名待确认」的认领栏，由本人在 `D1 11:30` 认领表签字后生效。

| 任务 ID（级别） | 已由基线/缺陷扫描/NB-4 提前完成的部分 | 剩余 Must 工作（验收标准不缩减） | 重排后 `D1（12-28）` 交付与截止 | 重排后 `D2（12-29）` 交付与截止 | 主责 / 协作认领（实名待确认） | 整卡原截止（不变） |
|---|---|---|---|---|---|---|
| **`G-01`（Must）** | PR #15 已合 `main` 且 `73d89f2` 为两分支共同祖先；`dev`/`main` 经 PR #17/#20/#32 已同 tree（`d071a8e…`）；计划与 22 文档已入 `dev`（PR #16）；根目录 4.88MB bundle 已删；`main` push CI 与 `dev` PR CI 6/6 绿；干净导出 `go build`/`go test` 实测通过 | `bundle/woodpecker-dev.bundle` 治理（或白名单签批）与 `.gitignore` 规则；`main` merge commit `5792e28` 回流 `dev` 或 `Arc` 树等价签认（按 `KD-01`）；D2 最新 `origin/dev` 干净 clone 复验与 §11.3 SHA 回填；废弃旧基线分支公告与在途旧分支 rebase/merge 计划 | ① `11:30` 发布纪要与分支基线公告（统一从 `origin/dev` 切、PR 到 `dev`）；② `18:00` `bundle/` 处置方向落字（`KD-02`）并更新基线锁定记录 v2 注记 | ① `12:00` 前提交 `bundle` 处置 PR（或白名单签认）及 `main→dev` 同步 PR（若 `KD-01` 选回流）；完成 D2 最新 `origin/dev` 全新 clone 构建/单测复验并留输出；② `12:30` 回填计划 §11.3 新 SHA 与归档链接 | 主责：`Pmo`（协调/记录）；协作：`Arc`（0.3，拓扑签认）、`Ops`（0.3，PR/扫描）、后端 A（0.1 Be，复验） | `D1 18:00` 去向（已提前闭环）、`D2 12:00` 对齐、`D2 12:30` 回填（节点不变，内容重排） |
| **`G-02`（Must）** | P3-8 5 子项已提取完成（私有 ACL 文件哈希明确）；`docs/design/r1-guardrails.md`（6 节齐全）与收敛意见、mock 评审模板已合入 `dev`；护栏 §4.4 已给重复 `WORKER_ID` 裁定、§5 已给 mock 边界 | 护栏迁移冻结集按基线校准（7 文件含 `0006`、新迁移 `0007` 起——本 PR 已最小预置 diff，`Arc` 审查确认）；冻结守卫脚本/CI 接入仍由 `B-02`/`E-02` 后续落地；P3-8 私有表配合 `Pdm` 提供代码事实答疑；私有 `md/` 异地私有备份确认 | ① `10:00` 前配合 `Pmo` 完成私有文件分发；② `16:00` 前在私有 ACL 文件补 PR #21 后代码状态备注并参加专题会答疑；③ 对本 PR 中护栏/计划的 `schema_0007` 校准给出审查意见（`Arc` 账号或书面评论） | ① `12:00` 前确认护栏基线校准 ready（含 `0001`–`0006` 7 文件冻结清单、无 `.down.sql`/禁 `CONCURRENTLY` 等保持有效）并给 mock 边界原则结论；② `15:30–16:00` 主持 mock 评审、`16:00` 前出书面裁决；③ `18:00` 前确认护栏校准合入闭环 | 主责：`Arc`；协作：后端 B（0.2 Be，冻结清单/命名核对）、`Ops`（0.2，`md/` 私有备份确认）、`Pmo`（分发与合入跟踪） | 提取 `D1 12:00`（已提前完成）、护栏 ready `D2 12:00`、合入 `D2 18:00`（不变） |
| **`G-03`（Must）** | `Pdm` 预审稿已拍板：Must 20、`Q-02` 条件 Should（非硬门禁）、`S-01` 条件试点、`web/` 零改动、不上生产、`v0.2.0-rc.1`；模型组合 `E1`/`E2`、预算 ¥50 预警/¥100 硬停与业务场景已给；`EXIT-07` 缝隙已给 `Pdm` 裁定口径 | 当前基线下的原则与正式签署；**P3-8 5 子项产品三选一签署（核心未完成项）**；生成公网 5 列脱敏结论；若 P3-8 新增 R1 Must 人日须写等额置换并走 §7.5；`EXIT-07` 措辞补全待 `Arc`/`Qa` 确认后落字（未确认前不改 `EXIT-07` 原文） | ① `11:30` 前原则确认范围/MoSCoW/红线/`Q-02` 条件 Should/`v0.2.0-rc.1`；② `16:00–16:30` 主持 P3-8 专题会，完成 5 子项逐条三选一结论方向（形成私有会议结论记录） | ① `12:00` 正式签署《P3-8 决策与风险接受表》（零待定）与 G-03 §11.4 A（更新真实基线 SHA、人力花名册与脱敏索引），公网同步 5 列脱敏字段；② `12:00` 前会同 `Arc`/`Qa` 确认 `EXIT-07` 文字澄清（确认后 PMO 另行小 PR 落字）；③ `18:00`（硬顺延上限）前任何残留子项必须收口，否则 M0 ⑥ 不通过 | 主责：`Pdm`；协作：`Pmo`（组织/记录，不代拍板）、`Arc`（技术风险知情与闭环证据）、`Qa`（可测性） | 原则 `D1 11:30`、正式签署 `D2 12:00`（硬上限 `D2 18:00` 不变） |
| **`G-04`（Must）** | Ops 离线补丁与 rendered YAML、ruleset JSON 与 `apply-rulesets.sh`、PR 正文草稿已在 `ops-r1-d1-d2/g04/`；全局 ruleset `27912683`（禁删除/禁强推覆盖 `~ALL`）已 active；PR 到 `dev` 的 `pull_request` CI 6/6 绿通道已实测可用 | 从最新 `origin/dev` 重基并合入 `ci.yml`/`e2e.yml`（`push` `[main, dev]`、`workflow_dispatch`、固定名 `postgres-rewrite`；`e2e.yml` PR `paths` 仅 `web/**`、保留 schedule/dispatch、不加 `continue-on-error`）；ruleset `protect-dev` 新建与 `protect-main` 强化（PR、`approve≥1`、对话解决等）及 D3 首批 7 个必需检查；非作者审批补偿机制落实；`G-04` PR 本身 CI 绿 | ① `18:00` 前交从最新 `origin/dev` 重基的 **`G-04` Draft PR**（YAML 与离线包对齐；按 `KD-09` 决定同 PR 是否带 R-06/R-07）并在 PR 跑出首轮 CI；② `18:00` 前交 ruleset 现状包（两条 ruleset API JSON + classic protection 由 admin 导出补充）与 `woodpecker`/外部账号身份核查结论（配 `KD-07`） | ① `09:45` 站会同步 Draft CI 结果与 `[blocker]` 处理 ETA；② 继续完善 Draft 为 ready（补 `postgres-rewrite` 在 PR 上的实际绿 run 证据、说明 `workflow_dispatch` 须进默认分支 `main` 后才可触发、不虚报已测 dispatch）；③ 配合 `E-02` 约定 `ci.yml` 后续 rebase 顺序（`G-04` 计划 `D3 12:00` 先合，`E-02` skip CI 步骤随后接入） | 主责：`Ops`（1.0 Ops）；协作：后端 A（0.5 Be，重基 YAML/脚本与 skip CI 协调）、`Arc`（0.3，拓扑批准）、`Pmo`（规则宣贯与 admin 窗口预约）、`Rick-C173`（ruleset admin 执行窗口） | `D3 12:00` 合入与首批 7 检查（第 8 个移交 `E-04` 于 `D4 18:00` 前，原节点不变） |
| **`E-01`（Must）** | Ops 离线环境包与非密交接卡在库（自述离线自测 36/36、真二进制强密钥拒绝 7/7）；NB-4 AC-10/AC-14 已实证一台 Docker 工作站（Win11 + Docker Desktop 4.103 / WSL2）可稳定拉起 PG17+Redis+API/Worker+监控隔离栈并跑通 27 项硬断言；NB-4 已验证默认回环绑定与白名单抓取 | 重基并提交 `deploy/test/` 环境包 PR；在选定目标机拉起 `wp-r1-*` 隔离实例、自测并交付私有《环境交接卡》（含明文密钥仅存在目标机 0600 文件与私有密码工具）；非部署人 `Qa` ≤20 min 重建并实测 `ENV-01`–`ENV-08` 全部通过；外部非本机端口探测与伪造 XFF 实测；`Arc` 安全抽查 | ① `12:00` 前 `Ops` 交非破坏性勘察快报与主/备推荐；② **`11:15` 力争、`18:00` 前必须**拍板主/备落点（`KD-06`）与机器/SSH/业务方许可的交付时点；③ 后端 A 在 D1–D2 承担原挂后端 B 名下的 `E-01` 测试库联调支持（实操分工见 §2.4，卡面静态人日矩阵暂不私改） | ① `12:00` 前 `Ops` 完成目标机环境自测就绪并交私有《环境交接卡》（含重建/清理命令、密钥保管位置引用、compose project 名，**交接卡正文不含明文密钥进公开仓**）；② `12:00–18:00` `Qa` 独立执行 `ENV-01`–`ENV-08` 并计时验证非作者 ≤20 min 重建；③ `18:00` 前 `Qa` 签署验收结论（未过项写责任人与恢复时间）+ `Arc` 安全抽查签字 → 决定 M0 ⑤ 是否通过 | 主责：`Ops`；独立验收：`Qa`（0.2 Qa，签署权）；协作：`Arc`（安全抽查）、后端 A（`E-01` 联调支持，建议替代 B 承担 0.2 Be 实操，D1 本人确认） | 勘察 `D1 18:00`、自测交接 `D2 12:00`、QA 签署 `D2 18:00`（M0 门禁不变） |
| **`E-02`（Must）** | PR #18 已合入：`_test` 库名硬拦截（`guard.go` 含显式豁免变量，CI 不设）、PG `OpenT` 池 `t.Cleanup` 关闭、`migratePostgresOnce` 按 DSN 去重、`TruncateAll` 死锁有界重试（`DEF-E02-02`）、指标跨轮隔离（`DEF-E02-01`）；PR #21 后真 PG 本地验证记录 `pass=835, fail=0, skip=1`；CI `postgres` job 当前绿 | `scripts/check_pg_test_skips.py` 开发与 `ci.yml` `postgres` job 接入（`-json` 流 + `set -o pipefail` 管道负向验证；先解决 `KD-04` 的 `swag init` 与 `-tags=integration` 包预筛口径）；Makefile `integration-pg` 与 `api-e2e` 目标及帮助/README 命令说明；真 PG `-count=2` 独立对拍报告（`pg_stat_activity` 峰值/回落、0 `40P01`、0 `too many clients`） | ① 原「Draft 初稿」已由 PR #18 覆盖，改为交 **skip 守门 `-json` 实测样本分析与 Draft PR 骨架**（含 `TestSwaggerPathsUnderAPIPrefix` 在无 `swagger.json` 时的 skip 实测证据，以及 `-tags=integration` 下 7 个无测试包的处理逻辑）；② 提出 Makefile `integration-pg`（防空/非 `_test` `TEST_DSN` 非零退出）补丁草稿 | ① `12:00` 前配合 `Qa`+`Arc` 完成 `KD-04` skip 口径拍板；② 交 `check_pg_test_skips.py` + `integration-pg` Makefile 目标 ready（或明确剩余到 D4 的清单）PR 供审查，`woodpecker` 首轮 SLA 内反馈；③ 在 CI `postgres` job 跑出真实 `-json` 守门绿证据与一次故意制造非白名单 skip 或测试失败经管道仍非零退出的负向证据（计划要求） | 主责：后端 A（1.2 Be 卡面，主体已由 PR #18 提前支出）；协作：`Qa`（0.4 Qa，skip 口径与独立对拍）、`Arc`（口径拍板）、`Ops`（`ci.yml` 接入顺序协调） | `D4 12:00` 最终合入（不因主体提前合入而放松 D4 验收判据） |
| **`E-03`（Must）** | 接口草案 v0.1、QA 故障用例表、Arc 评审模板与护栏 §5 边界均已入库；NB-4 `tests/obs/llm_stub.py` 可作外部故障桩参考。**`internal/mockllm` 代码本身仍为旧版**（恒 `v[0]=1` 单位向量、固定 `1.0-i*0.01` rerank，未改） | `internal/mockllm` 扩展代码与完整单测：向后兼容（原测试断言不改仍绿）、`--semantic` 内容感知向量（相似对/无关对余弦差实测写死且 ≥0.2 目标）、`--overlap` rerank 可改变 Top-1、6 类 chat 故障（两段流、`bad-citation-once`、`bad-citation-always`、`pretoken-stall`、`midstream-error`、`empty-stream`）+ embedding HTTP 500/超时/错误维度 + rerank HTTP 500/超时、`/_test/stats` 与 `POST /_test/reset`（带 run 隔离、最近 50 次 chat prompt ring buffer）、loopback 边界、`go list -deps ./cmd/server` 不含 `mockllm` 断言、文档说明 | ① `18:00` 前交**按当前基线修订的 `E-03` 接口草案**（核对 `chat_ask.go` 行号、`is_rag` 判定与 PR #21 后流式逻辑、ring buffer 字段满足「重生成 prompt 不含后续轮次」断言、未识别 mode 回落防拼错假绿策略与 QA 用例表对齐）；② 可预先搭建不依赖评审分支的模型名解析纯函数骨架思路（是否提 Draft 由后端 B 自定，不强制） | ① `12:00` 前把最终评审稿与 QA 用例表【待评审冻结】差异点发给 `Arc`/`Qa` 预读；② 必到 `15:30–16:00` 评审；③ **`16:00` 拿到 `Arc` 书面裁决后立即全力投入 `internal/mockllm` 编码与单测**（不在评审后回头做其他低优先文档） | 主责：后端 B（1.3 Be）；协作：`Qa`（0.3 Qa，用例可断言性核对）、`Arc`（0.2 Arc，边界审批与评审裁决） | 接口评审 `D2 16:00`、代码合入全绿 `D4 12:00`（不变；评审后编码窗口紧） |
| **`E-04`（Must）** | 首批 12 场景步骤与数据清单文档已提前入库（`r1-e04-first12-scenarios.md`）；NB-4 `tests/obs/` 有 Python 标准库 HTTP/SSE 解析、子进程与超时管理、故障桩和清理范式可参考 | `tests/apie2e/` Python 标准库套件与 SSE/HTTP 客户端（`done`/`error` 终态区分、EOF 无终态判失败、主动 close 模拟断连、`r1-<run_id>-` 数据隔离）、真实引导改密+公开管理 API 建模（禁 `root/root` 种子）、`ci.yml` 固定名 `api-e2e` job（PG17+Redis service、`go build` server 与 mock-llm、不装 Node 不跑 npm、`set -o pipefail`、20 min 超时、`if: always()` 归档脱敏日志）、首批 ≥12 顶层方法双环境通过、设为第 8 个必需检查并实测阻止未绿合并、红→绿反假绿两次 run 链接 | D1 **无新增硬代码交付要求**（不挤占 M0）。`Qa` 仅需在测试策略复核时确认首批 12 场景基线无冲突（见 §2.1 第 6 行） | D2 **无新增硬代码交付要求**；`Qa` 于 `12:00` 完成首批 12 场景清单的基线复核勾选（已完成书面节点），`Qa` 在 `E-01` 环境验收完成后的剩余精力可自愿预搭 `tests/apie2e/` 目录与客户端骨架（超前准备，不替代 M0 验收优先级） | 主责：`Qa`（1.8 Qa）；协作：后端 B（0.5 Be，主要在 `D3–D4` 契约答疑，避免 D2 16:00 后打断 E-03）、`Ops`（0.3 Ops，CI services 接入） | 框架与 `api-e2e` job `D3 18:00`；首批双环境与第 8 检查 `D4 18:00`（不变） |
| **`B-01`（Must）** | PR #15、#18、#21、NB-4 修复了大量底层业务与并发缺陷，降低了黑盒场景首跑暴露已知旧 bug 的概率；测试策略 v1 已列 `AC-01`–`AC-12` 配额主写分工 | `tests/apie2e` 顶层方法总数 ≥28（E-04 12 + 新增 ≥16），各组配额不挪用；`internal/integration` 权限/Token 组合矩阵补充并在 PG 全绿；三层外部状态+持久化+副作用计数断言与可读诊断输出；CI 与共享环境各过 ≥1 轮 | D1 无交付（预读阶段）；`Qa` 在缺陷台账初始化（`Q-03` 输入）时把 PR #15/#18/#21/#28 已修项标「已有回归覆盖、待 `tests/apie2e` 黑盒抽样复核」，不重复写 Go 单测已覆盖的细粒度断言 | D2 无硬交付；`Qa` 在评审 `E-03` 用例与 `E-04` 清单时确认后续 ≥16 个扩展场景的接口依赖（Git 本地 HTTP 夹具脚本需求提前向 `Ops`/后端 A 提个醒即可，不提前派 Be 编码挤占 D4 封板） | 主责：`Qa`（1.6 Qa）；协作：后端 B（0.6 Be，`D5` 前后补权限矩阵，原分工不变）、`Pdm`（0.3 Pdm 语义确认） | `D8 18:00` 用例齐套双环境各 ≥1 轮（不变） |
| **`B-02`（Must）** | 历史夹具提取清单与脏数据初稿已提前写（577 行，考据了 `0fdfa65` 内容哈希前缀与 `35c8a6c` commit 边界）；PR #21 已加迁移 15s `lock_timeout`、禁 `CONCURRENTLY` 静态门禁与 `schema_0006` 清洗；`0001`–`0005` 原 SHA 未变 | 3 份历史 SQL 原文落 `internal/database/testdata/legacy_<tag>_schema.up.sql`（测试先断言文件 SHA-256 等于白名单常量）与 `applied_migrations` 初始记录构造；临时隔离 PG database 中跑历史 SQL→旧数据→`database.Migrate` 矩阵（checksum 回填、`0001` 起全部增量含 `0006` 按字典序补齐幂等、`gen_version` 等结构、全新库 vs 升级终态列/索引一致、重复 `Migrate` 与 API+2 Worker 并发迁移无死锁）；`schema_0005` 全部脏数据用例 + `0006` 覆盖核对；无 checksum 拒绝/显式信任回填/非白名单拒绝；冻结守卫脚本/CI 与负向验证 | D1 **无硬代码交付**；后端 B 仅在刷新其他材料时同步阅读本任务卡，不在 D1 写迁移测试代码（保持 WIP 聚焦） | ① `18:00` 前交 **`B-02` 历史夹具提取清单基线校准版**（补 `schema_0006` 后 `applied_migrations` 终态断言口径、`0006` 清洗范围与 `0005` 的关系、列明清单 SQL 尚未在真 PG 执行验证的待跑项）；② 主体实现按原计划 `D5–D6` 推进 | 主责：后端 B（1.8 Be）；协作：`Qa`（0.4 Qa 脏数据夹具复核与独立验收）、`Arc`（审夹具真实性/新增 SQL）、`woodpecker` 必审 | 清单 `D2 18:00`（内容校准）、整卡 `D6 18:00`（不变） |
| **`B-03`（Must）** | PG 基线测量执行计划已写（`r1-b03-pg-baseline-plan.md`）；PR #21 已修 PG 模糊支运算符与 SQLite 关键词腿口径并验证 recall 门禁不回落；CI `postgres` 当前绿 | 在当前候选基线真 PG17 上分别跑默认与 `EVAL_REWRITE=1` 各 `-count=3` 记录命中整数/recall/MRR/镜像 tag/commit；核查 RRF tie-break 稳定性（如 `-count=3` 波动由 `Arc` 评估是否加 `, c.id`，不取最小波动硬写）；保留 `keywordHitAt5Floor=14`（非改写），新增独立 `rewriteKeywordHitAt5Floor` 整数常量并在 `useRewrites=true` 断言 `>=` 它且 `require.NotEmpty(rewrites)`；更新文件头 `2/34`/`9/34` 过时注释与核实 `CHANGELOG` `0.91` 口径；`postgres-rewrite` job 固化门禁与负向失败 run 链接 | `18:00` 前由后端 A 交 **`B-03` 测量计划当前基线更新要点**（说明 `r1-b03-pg-baseline-plan.md` 中 `postgres` 红灯已是历史、当前 run `52080186539`/`52080673046` 已绿；说明 PR #21 模糊支 SQL 变更后原 SQLite `14/34` 与约 `30/34` 仅作参照、须以 PG 实测重估预期，并规划如何用 `postgres-rewrite` CI 在 D4 前做 `-count=3` 取数，不依赖本地无 Docker 环境空等） | D2 无新增硬交付；后端 A 推进 `E-02` 守门，顺手核对 `eval_real_corpus_it_test.go` 断言与注释位置（为 D4 下限冻结备好 PR 草稿结构，不在 `postgres-rewrite` job 就绪前强提门禁改动） | 主责：后端 A（0.8 Be）；协作：`Qa`（0.2 Qa 复核）、`Arc`（0.2 Arc 无 Alg 时指标与 tie-break 复核） | 测量方案 `D1 18:00`；下限冻结与门禁固化 `D4 18:00`（不变） |
| **`B-04`（Must）** | PR #21 已完成 7 项 SSE 落库缺陷修复（见 §2.2 A）；NB-4 已完成问答六终态指标、引用重试计数与相关 Go 契约/并发回归测试（如 `qa_terminal_*` 测试） | 二次越界 `attempt=1` 产品规则 A/B 签署与代码修复（消除悬空 `[n]`）及「无悬空引用」硬不变量测试；客户端断开/上游中断 4 组合、Continue 状态机 422/并发互斥/空白续写、历史定位不含后续轮次、`gen_version` fencing 与租约心跳、问答用户级 10 req/min 第 11 次 429 `RATE_LIMITED` 与伪造 XFF、MCP 四工具/`reset` 缓冲/超时黑盒验证；按 `KD-08` 路线完成契约文档/Swagger 对齐与 `docs/docs.go`/`web` 门禁兼容；多 API 副本并发 Ask 边界结论记录 | D1 无整卡硬交付；后端 B 利用已提前写好的 `d2-sse-citation-current-state.md` 开始核对当前 `origin/dev` 差异（重点 `chat_ask.go` 新行号与 PR #21 七项改动点）；`Pdm`/`Arc` 知悉 `KD-08`（Swagger 与 `web` 门禁冲突）并力争 `D1`/`D2 12:00` 定路线 | ① **`12:00` 前后端 B 交刷新后的《SSE 与越界引用现状核对表》当前基线版**（每条标当前代码行号、不抄旧注释；清楚写出二次越界仍在 `chat_ask.go:652,662` 落库、进程内 Ask 互斥边界、`finish_reason=length` 新行为）；② `Qa` 核对可用于写断言的帧序列；③ 产品 D3 预读、**`D4 10:30–11:00` 正式评审、`D4 12:00` 前 `Pdm` 签署两项规则**（原节点不变） | 主责：后端 B（1.8 Be，状态机与修复）；协作：`Pdm`（0.2 Pdm 规则签署）、`Arc`（0.2 Arc 状态机/契约审批）、`Qa`（0.6 Qa 黑盒并发验证） | 产品规则 `D4 12:00`、代码/OpenAPI `D7 18:00`、黑盒并入 `D8 18:00`（不变） |
| **`B-05`（Must）** | PR #21 已修 5 项 Worker 生命周期/锁序/补偿缺陷（nil panic、补偿 `docID=0` 文档卡 pending、清扫误杀 queued、写删死锁、优雅停机丢任务）；PR #28 修队列空队列 `NOT_FOUND` 误报；护栏 §4 已定超时比例与重复 `WORKER_ID` 裁定；NB-4 `tests/obs/` 提供双 label 容器故障操作与恢复范式 | `tests/fault/` Python 标准库可重复脚本（内置 `^wp-r1-` project 正则与容器 `com.docker.compose.project` label 严格校验、拒绝硬编码容器名、审计日志、`finally` 恢复 unpause/拉起/网络）；`REL-01`–`REL-07` 7 组全部在真 L2 执行出 JSON 报告（含 RTO 真实窗口记录）与暴露缺陷修复；D11 前候选干净复跑全绿 | D1 **无代码交付要求**。`Pmo` 在风险/依赖跟踪中明确 `B-05` 关键路径强依赖 `E-01`（L2 共享环境）与 `E-04`（客户端/初始化复用），所以 D1–D2 优先保这两张前置卡；后端 A 不做提前容器脚本开发 | D2 **无代码交付要求**；`Ops` 在 `E-01` 交接卡中预留后续故障演练所需的容器 label/project 命名与宿主机资源余量说明（属于 `E-01` 自身隔离要求的一部分，不另加范围） | 主责：后端 A（2.0 Be，可靠性钩子/缺陷闭环）；协作：`Qa`（0.9 Qa，Python 编排与独立判定）、`Ops`（0.5 Ops，隔离环境与故障支持） | 首轮 7 组报告 `D8 18:00`；候选复跑 `D11 12:00`（不变） |
| **`B-06`（Must）** | PR #21 已修 rerank `top_n` 截断补 0 分与畸形索引降级、PG 模糊支 `word_similarity` 阈值、SQLite 关键词腿不按模型过滤与 PG 对齐、文件 upsert 残留 `error`/`content_hash`；PR #15 已有部分维度隔离测试基础 | 维度与 `embedding_entry_id` 隔离（`entryID=0` 兼容、`min_similarity=0/1` 传递与严格 `< max_dist` 边界）；KB 级模型覆盖后 `internal/wiring` 一致、向量不串召回、`CountChunksNotUsingEntry` 准确与全量重建后归零恢复（未完成重建期间关键词可检索）；失败重摄取可见性规则（`Pdm` 规则 vs 当前代码核对）与删库/删文档清理；50 候选上限 `truncated` 与超大分页参数不溢出/500 | D1–D2 **无交付**（前置依赖 `E-02` 已合入主体，但本卡排在 `D5` 后集中实施，不挤占 D1–D2 M0/E-02/E-03 人力） | D2 **无交付**；仅 `Pmo` 在风险跟踪中记录「`Pdm` 需在 `D5 12:00` 前确认失败重摄取可见性规则（保留上一可用索引 vs 立即下线）」作为未来节点预告 | 主责：后端 A（1.0 Be）；协作：`Qa`（0.4 Qa 复核）、`Pdm`（0.1 Pdm 规则）、`Arc`（0.2 Arc SQL/索引把关） | 核心项 `D9 12:00`、非阻断扩展项 `D10 12:00`（规则 `D5 12:00`，不变） |
| **`B-07`（Must）** | PR #15 与 PR #21 已修大量认证/Token/OIDC/并发管理员边界与 SQL/URL 脱敏代码并带包级/IT 测试；NB-4 已验证 `/metrics` Bearer/白名单/脱敏哨兵与监控回环绑定（AC-10/AC-12）；`SetTrustedProxies`、生产首注册非管理员、`SetAllowFirstUserAdmin(false)` 已存在 | 完整可执行**真进程**安全矩阵（Python 黑盒 + Go 补充）：启动弱密钥/占位/引导模式拒绝矩阵、双管理员/首用户非管理员/最后管理员并发保护、`adminctl` 镜像内 break-glass；`ENCRYPTION_KEY` 字节一致性与换错 key 报 `ErrCiphertextInvalid` 不 panic；SSRF 全链路（userinfo 422、元数据/私网/组播不可放行即使宽 CIDR、重定向每跳校验、HTTP_PROXY 零使用、敏感文件与符号链接排除）；私有模型仅公网 HTTPS vs 平台系统模型允许 loopback 边界；哨兵 API Key 全链路 0 明文；直连与受信代理 XFF、metrics/CORS/非 dev docs、审计无敏感字段；OIDC Cookie `SameSite`/`Secure` 与已绑定账号本地密码绕过边界；P3-8 签署结论对应测试证据链接 | D1 仅输入衔接：① `Qa` 参加 `16:00–16:30` P3-8 专题会确认各结论的可测性；② `Qa` 在测试策略复核中把 PR #21 已提供包级测试的安全点标为「已有单测/IT 证据、待真进程矩阵抽样复核」，避免重复写同等 Go 测试 | D2 **无安全矩阵代码硬交付**；`Qa` 聚焦 `E-01` 环境独立验收（`ENV-03`/`ENV-04`/`ENV-05`/`ENV-07` 本身就在为 `B-07` 真进程环境与代理边界探路，一次实测两处记录各自口径，不重复伪造） | 主责：`Qa`（0.9 Qa，矩阵组织与独立攻击面验证）；协作：后端 A（0.9 Be 测试补充与修复）、`Arc`（0.3 Arc 安全裁定）、`Pdm`（0.1 Pdm 取舍） | 关键矩阵首轮 `D7 18:00`、扩展项 `D10 12:00`（P0/P1 按 SLA 即发现即处理，不变） |
| **`Q-01`（Must）** | PR #21 已修查询改写流 `drain` 忽略 `ChatDelta.Err` 将半截内容写缓存的缺陷（出错流不缓存）；NB-4 PR #24 修复 `query_rewrite` 超时指标双计去重；`shouldRewriteQuery` 当前逻辑已核实（`minRunes<=0` 回退 10、rune 长度与汉字占比条件） | 现状报告行号按当前基线刷新；产品二选一签署（默认建议方案 A 保 `MIN_RUNES=10` 默认不改、修正 `CHANGELOG:28`「那第二种呢」5 字示例与 README/.env 注释及超时延迟风险说明；方案 B 改逻辑须 `Arc` 审调用量/延迟预算）；边界测试（`minRunes-1`/`minRunes`、汉字占比恰好 1/3 与略低、中英代码混排、超时/报错回退原查询且问答不中断、TTL 内缓存命中不重复调 LLM） | D1 **无交付**（前置依赖 `G-03` 机制 `D1/D2` 建立，主体排在 `D5–D6`） | D2 **无交付**；`Pmo` 仅把「`D5 12:00` 前 `Q-01` 规则 A/B 签署」列入 Pdm 未来节点提醒，不提前挤占 D1–D2 P3-8 与环境时间 | 主责：后端 A（0.5 Be）；协作：`Pdm`（0.3 规则）、`Arc`（0.2 成本评估）、`Qa`（0.2 测试） | 规则 `D5 12:00`、测试与文档合入 `D6 18:00`（不变） |
| **`Q-03`（Must）** | 测试策略 v1 已含 P0–P2 缺陷分级与 SLA 模板草稿；PR #15/#18/#21/#28 大量修复自带「修复前失败、修复后通过」回归测试与 PR 正文实测证据，可作为台账中「基线已闭环缺陷」的直接证据来源 | 统一缺陷/flaky 台账（每条唯一编号、级别、SHA、最小复现、期望/实际、request_id、负责人、修复日、回归 PR）；SLA 执行核查（P0 30 min 响应、P1 当日分诊、超期站会点名）；红→绿修复证据纪律与 flaky 零容忍（禁自动重跑、quarantine ≤2 工作日双签）；由工具数据生成的最终验收报告（D13 17:00） | ① `Qa` 于 `D1 17:00` 随测试策略复核给出统一台账载体（本地 Markdown 台账文件或按 `KD-05` 确定的 Issue 标签体系）；② 把已合入的 PR #15/#18/#21/#28 修复列为「基线前置已闭环批次（附 PR/回归测试证据）」，与 R1 新增缺陷分开计数，不虚报为 R1 新发现 P0/P1 | D2 无新增大块交付；`Qa` 把 `E-01` 验收中发现的未通过项（如有）按 §6.4 定级录入台账并挂到 `ACT`（`P0` 立即 30 min 响应流程，`P1` 当日分诊） | 主责：`Qa`（1.0 Qa）；协作：`Pmo`（0.2 SLA 跟踪与升级）、后端 B（0.2 Be 测试数据导出支持） | 贯穿迭代；RC1 复核 `D9 15:00`、最终报告 `D13 17:00`（不变） |
| **`R-01`（Must）** | **核心改造未提前完成**：`scripts/deploy/linux/upgrade.sh` 缺 `pg_dump` 等仍是告警继续路径（未改 fail-closed）、无 `scripts/deploy/compose-backup.sh`、Makefile 无 `docker-backup` 目标 | `upgrade.sh` 默认 fail-closed（缺 `.env`/`DATABASE_URL`、缺 `pg_dump`/`pg_restore`、dump 非 0、文件空、`pg_restore --list` 失败均 `die`；`.partial` 原子改名；仅显式 `--skip-db-backup` 跳过且两次醒目告警）与临时 PATH 注入 Bash 离线分支测试接入 `ci.yml` `backend`；Compose 备份脚本与 `make docker-backup`（PG custom dump + uploads 只读卷打包、`0700`/`0600`）；隔离全新 PG/卷恢复（原 `ENCRYPTION_KEY` 解密哨兵逐字节一致、核心表行数、检索/SSE 问答、`adminctl` 恢复）与回滚演练（记录 RPO/实测 RTO）；异常处置手册素材 | D1 **无交付**（排期在 `D5–D9`；不强抽当前做 `E-01` 环境的 `Ops` 人力去写恢复脚本） | D2 **无交付**；`Ops` 在 `E-01` 设计独立卷/数据库命名时确保后续可干净做 `wp-r1-restore-<run>` 恢复隔离（仅命名规划兼容，不提前写脚本） | 主责：`Ops`（1.3 Ops）；协作：后端 B（0.7 Be 脚本兼容与加密验证支持）、`Qa`（0.5 Qa 独立恢复断言）、`woodpecker`/`Arc` 审 | 脚本与测试 `D6 18:00`；首次恢复演练 `D9 12:00`（不变） |
| **`R-02`（Must）** | **README 原 3 处 `./md/` 失效链接已清除**（由 `591c47a` 清理，本次实测 README 内 `./md/` 相对链接为 0，README 相对链接指向均存在）；NB-4 已交付 `docs/runbook/observability-and-alerts.md` 并经 AC-14 陌生复跑验证，CHANGELOG 已含 NB-4 段 | 新建三份指定手册 `docs/runbook/test-environment-and-recovery.md`、`docs/api/sse-mcp-and-tokens.md`、`docs/release/r1-upgrade-and-rollback.md`；Makefile `md/Apifox同步.md` 注释指引修正与 R1 命令说明；**新建 `scripts/check_markdown_links.py` 并接入 CI（注意当前非 `testdata` 全仓仍有 18 处失效链接集中在两份 `R1-D1-D2-运维交付报告.md` 副本指向未入库 `evidence/*.log`，上线 CI 前必须先把这些链接修正指向真实存在的归档文件或 `ops-r1-d1-d2/` 内位置，否则链接门禁一上线即红！）**；`scripts/gen_test_report.py` 增加 `--output`/`REPORT_OUTPUT` 参数（当前输出写死 `md/测试报告.html`）与 CI artifacts 上传；`CHANGELOG` 补全 R1 BREAKING（含 `0006`/迁移 fail-closed/后续 R1 变更）；`D11` 前干净环境陌生复跑 | D1 **无交付**（不在 D1 做文档大扫除或改链接脚本挤占 M0）；`Pmo` 在本材料中登记「全仓 18 处失效证据链接」事实供后续 `R-02`  owner 知悉，本材料不越权重写运维历史归档 | D2 **无交付**；`Pmo` 在后续任务卡排期中保留 `R-02` 依赖 `Q-01`/`B-04`/`R-01` 口径冻结的说明（草稿可提前，合入按原节点） | 主责：后端 A（0.7 Be 文档整合与检查脚本）；协作：`Pdm`（0.4 边界确认）、`Ops`（0.5 手册实操复核与歧义吸收）、`Qa`（0.3 陌生复跑） | 合入 `D10 12:00`、陌生复跑终检 `D11 12:00`（不变） |
| **`R-03`（Must）** | **未提前完成**：`.github/workflows/release.yml` 仍是顶层 `permissions: contents: write`、无 `workflow_dispatch` dry-run、无 `SHA256SUMS`/`build-info.json` 汇总（本次静态核对确认未变） | `workflow_dispatch`（`dry_run` 默认 true，手动触发永不创建 Release，仅 tag `push` `v*` 创建）；顶层 `contents: read` 仅 release job `contents: write`；`build-info.json` 与 `SHA256SUMS`（4 平台包 + 镜像 tar.gz + build-info）并上传；`VERSION`/`CHANGELOG` 版本段对齐；`D11` 全量 dry-run 绿；`D12 16:00` maintainer 推附注 `v0.2.0-rc.1`（失败递增 `rc.2`，最迟 `D13 11:00`，tag 不可变，绝不推正式 `v0.2.0`）；`D13` 下载真实 Release 在 `wp-r1-rcverify-<run>` 做 `sha256sum -c`、含 `adminctl` 架构核对、`--no-build` 镜像 ID 一致冷启动与黑盒冒烟 | D1 **无代码交付**，但**今天必须做权限预约**：`Pmo` 在会上向 `owner` 预约 `D12 16:00`（备用 `D13 11:00`）maintainer 推 tag 值守窗口与发布 PR 合入窗口（记入纪要「管理员窗口预约表」，只预约不预填已完成） | D2 **无交付**；按原排期 `R-03` workflow 改造代码可在 `D3` 提前并行写（原节点 `D4 12:00` 前合入 `dev` 不变），D1–D2 不提前挤占 `Ops` 的 `E-01` 时间 | 主责：`Ops`（1.4 Ops）；协作：后端 B（0.3 Be，产物/版本核验脚本）、`Qa`（0.5 Qa 独立下载冷启动验收）、`Arc`（0.2 权限与触发审查）、`Rick-C173`/maintainer（tag 推送） | workflow 改造 `D4 12:00`、全量 dry-run `D11 12:00`、tag `D12 16:00`、冷启动验收 `D13 15:00`（不变） |
| **`Q-02`（Should，条件）** | `Pdm` 预审已给属性（条件 Should）、`E1`/`E2` 服务参数卡、业务场景与预算双上限（详见 §3.2） | 取决于 D3 18:00 硬前置是否全过：Go 则金标 v1 冻结、独立评测脚本与缓存、参数矩阵报告与运营点签署；No-Go 则延期签署与 Release Notes 披露 | ① `11:30` 原则复核属性（`Pdm`）；② `Pmo` 把 `Q-02` 关键风险（manifest 漂移、key/算力到位）写入风险表；③ `Ops` 提前排查获取 API Key 或自托管算力的渠道（不等 D3 下午） | ① `12:00` 随 G-03 正式签 `Q-02` 属性；② `18:00` 前 `Pdm` 确认模型/语料/预算输入有效并**签发当前基线 manifest v1.1**（见 §3.2 C），为 `Ops` 的 D3 连通测试留出提前量 | 主责：`Pdm`；协作：`Ops`（连通与限额）、`Arc`（无 Alg 时固定网格技术方案）、`Qa`（独立执行）、后端 A（默认 Be 支持） | 硬核验 `D3 12-30 18:00`；若启动 `D5`/`D8`/`D9` 节点不变；未过 `D4 12:00` 前签延期 |
| **`S-01`（Stretch，可选）** | 计划 §9 已完成威胁模型、白名单/denylist、L0–L4 契约与双层指标设计；PR #21 的「测试 commit + 修复 commit」历史为将来选 5 个基准缺陷提供现成确定性素材（仅可在沙箱分支用） | 严格受 `D8 12:00` Go/No-Go 四闸门约束（见 §3.3）；Go 时执行窗口 `D9–D12`、沙箱与模型网关隔离、`woodpecker` 逐补丁审查、D13 12:00 前复盘；No-Go 转 R2 候选不算失败 | D1 **只预告规则、零试点执行**：在认领表写明 `Alg=0` 下 `Q-02` 启动与 `S-01` 的互斥关系；不为 S-01 提前写沙箱代码或消耗模型 token | D2 **零交付、零投入**（保护 Must 与 M0） | 若未来 Go 主责：`Arc`；当前跟踪：`Pmo`（预算与止损监督） | Go/No-Go `D8 01-07 12:00`；若 Go 复盘 `D13 01-14 12:00`（不变） |

## 2.4 后端 A/B 负载说明、按角色认领确认表与交接时序自检

### A. 后端 A / B 负载与工时分配说明（保护 15.3 Be 预算总账一致）

- **原静态人日分配不变**：`round-1-task-cards.md` §2/§3/CSV 经脚本核对 `Must` Be 合计 `15.3` 人日（后端 A `7.7`、后端 B `7.6`）。**本材料不私改这套已校验的静态预算矩阵**；`E-01` 卡面原挂的 `0.2 Be` 仍列在原处备查。
- **D1–D2 实操工时建议划转（须 D1 由相关本人确认后生效）**：`E-01` 剩余工作以目标机部署、`wp-r1-*` 编排和测试库 `_test`/连接配置核对为主。建议 D1–D2 期间由**后端 A**承担其中测试库与连接联调配合（后端 A 刚完成 `E-02` 上下文最熟），后端 B 不投入 `E-01` 联调，把对应精力留给 `E-03` 评审后编码。如三人（`Pmo`/`Arc`/后端 A）确认要把卡面 `0.2 Be` 正式划转给 A，则由 `Pmo` 在 D1 纪要签署后同步更新 `round-1-task-cards.md` §2/§3/CSV（保持总和 `15.3` 不变，脚本复算通过）；未正式划转前只记实操支援记录。
- **提前完成释放的真实剩余工作量与回补方向**：
  - `E-02` 卡面 `1.2 Be` 中约 `0.6–0.7 Be` 主体（护栏/池/迁移去重/`DEF-E02` 修复）已在 PR #18 提前支出并合入，D1–D4 窗口内剩余待支出约 **`0.4–0.5 Be`**（skip 守门脚本与 CI、`integration-pg` Makefile 目标、对拍复核）。`E-03` 的 `1.3 Be` 主体代码**一分未写**。
  - 因此后端 A 在 D1–D2 释放出的工时按以下顺序回补（**建议分配，D1 认领确认**）：
    1. **第一优先**：支援 `Ops` 完成 `G-04` 离线补丁向当前 `origin/dev` 的重基、YAML/`actionlint` 问题修复与 NB-4 R-06/R-07 CI 步骤联调（正对应卡面已分给后端 A 的 `G-04` `0.5 Be` 预算，名实相符）。
    2. **第二优先**：完成 `E-02` 剩余 skip 守门脚本与 `integration-pg` Makefile 目标（含负向测试），把 CI `postgres` 假绿隐患在 D4 前彻底关掉。
    3. **第三优先**：承担 `E-01` 测试库/连接联调配合（见上）；若仍有余力，只预读 PR #21 Worker 修复点整理 `B-05` 不变量清单（纸面梳理，不提前写容器故障脚本）。
  - **后端 B 保护线**：`D1` 的 SSE 现状表刷新与 `E-03` 草案修订均因底稿已在库而工作量有限；`D2 16:00` 评审裁决一出，后端 B 在 `D2 16:00 → D4 12:00`（仅约 **1.5 个工作日**）的主焦点**只能是 `E-03` 代码与单测**。`E-04` 的 Be 协助、`B-01` 权限矩阵、`B-02` 主体迁移测试均不得在这 1.5 天打断后端 B（卡面 `B-02` 在 D2 仅剩补 `0006` 注记的轻量清单校准，安排评审前完成）。

### B. 按角色汇总的 D1–D2 认领确认表（直接用于启动会勾选与纪要回填；对齐 §10.1 验收判据）

| 角色 / 执行流 | 按当前基线重排后的第一步交付物 | 截止时间（公历） | 实际认领人（姓名/GitHub 账号，本人填） | 验收人与完成判据摘要 | 认领确认（本人填写或书面确认） |
|---|---|---|---|---|---|
| **项目经理（`Pmo`）** | ① 会前预读包发布（更新版 kickoff pack + 一页投屏提纲 + §2 重排认领表 + 真实文件链接；Milestone/看板 URL 未建如实标待补）；② 纪要与认领表（实名/账号/FTE/决议/行动项，11:30 准点）；③ 私有 P3-8 位置与哈希分发核对；④ 《基线锁定记录》当前基线注记与风险台账校准（含 NB-4 R-01～R-09）；⑤ 计划 §11.3 最新 SHA 回填 | 预读包 `D1 12-28 09:30`；P3-8 分发 `D1 10:00` 前；纪要/认领表 `D1 11:30`；基线注记与风险台账 `D1 18:00`；新基线 SHA 回填 `D2 12:30` | `<待本人填>` | `Pdm`、`Arc`：22 卡（20 Must/1 Should/1 Stretch）负责人/截止/依赖无重复遗漏；Be=2 与 Alg=0 已明确，非 Be FTE 低于基准时有对应 §2.3 预案；回填 PR 已开（给真实 PR 链接） | `<待本人确认>` |
| **产品经理（`Pdm`）** | ① 范围与门槛确认（Must 20、`web`/生产红线、`Q-02` 条件 Should、`v0.2.0-rc.1`）；② 主持 P3-8 5 子项三选一专题会并正式签《P3-8 决策与风险接受表》（零待定，公网只 5 列脱敏）；③ G-03 §11.4 A 正式签署（真实 SHA/花名册/脱敏索引），`EXIT-07` 措辞澄清复核；④ `Q-02` 模型/语料/预算当前基线确认与 manifest v1.1 签发授权 | 范围/门槛 `D1 11:30`；私有核对 `D1 10:00` 前；P3-8 专题 `D1 16:00–16:30`；P3-8 与 G-03 正式签 `D2 12:00`（硬上限 `D2 18:00`）；模型/语料/manifest 确认 `D2 18:00` | `<待本人填>` | `Pmo`（程序）+ `Arc`（风险知情）+ `Qa`（可测性）：5 子项每项有结论/补偿/到期/责任人或零净增闭环说明；若 R1 修有人日已写等额置换对象；manifest v1.1 可让 QA 直接核对 SHA 且不含明文 key | `<待本人确认>` |
| **系统架构师（`Arc`）** | ① 启动会技术意见（`main`/`dev` 拓扑、合并方式、`schema_0007` 门禁校准、`KD-08` Swagger/`web` 冲突路线、`KD-04` skip 口径）；② P3-8 私有代码状态按 PR #21 复核备注与技术答疑；③ 护栏 `r1-guardrails.md` 基线校准审查确认（本 PR 已预置 diff）与 mock 原则结论；④ 主持 mock 正式评审出书面裁决 | 技术意见 `D1` 纪要内（`KD` 按时点）；P3-8 私有备注 `D1 16:00` 前；护栏校准确认与 mock 原则 `D2 12:00` 前；skip 口径 `D2 12:00`（最迟 `D3 12:00`）；mock 评审 `D2 15:30–16:00`（`16:00` 前结论落盘）；护栏合入闭环 `D2 18:00` 前 | `<待本人填>` | `woodpecker`（或结构化审查记录）+ 后端代表 + `Pmo`：7 个冻结 SQL 的 SHA 与当前 `migrations/` 实测逐一匹配；mock 边界可直接指导编码；区分代码事实与产品取舍（`Arc` 不代 `Pdm` 签产品取舍） | `<待本人确认>` |
| **后端开发工程师 A（流 A）** | ① `E-02` skip 守门 `-json` 样本分析/脚本与 `integration-pg` Makefile PR（先写 `_test` 拦截回归与 skip 守门测试再实现接入）；② 支援 `Ops` 重基 `G-04` YAML（`G-04` 的 0.5 Be 内）；③ 更新 `B-03` PG 基线测量执行要点（反映 PR #21 SQL 变更与当前 CI 绿状态）；④ `E-01` 测试库联调支持（若确认划转） | skip 样本/草稿 `D1 17:00` 核对、脚本/目标 ready `D2 12:00`（整卡收口 `D4 12:00`）；`G-04` 重基 Draft 支持 `D1 18:00`；`B-03` 更新要点 `D1 18:00`；`E-01` 联调配合 `D2 12:00` 前 | 后端 A（姓名/GitHub 登录名 `<待本人填；注明是否与 B 共用 token>`） | `Arc` + `woodpecker` + `Qa`：PR `base=dev` 且 `web/` 零 diff；skip 白名单严格仅 `TestSQLiteSchemaCoversModels`（含无测试包口径经 `KD-04` 拍板）；`pipefail` 负向验证失败不被吞；不为赶工跳测试 | `<待本人确认>` |
| **后端开发工程师 B（流 B）** | ① 按当前基线修订 `E-03` mock 接口草案并参加正式评审、评审后立即主体编码；② 刷新《SSE 与越界引用现状核对表》到当前基线（含 PR #21 七项修复后行为与行号、二次越界仍存现状）；③ 交 `B-02` 历史夹具提取清单基线校准版（补 `0006` 终态说明） | mock 草案修订 `D1 18:00`；SSE 现状核对表刷新版 `D2 12:00`；mock 评审 `D2 15:30–16:00`；B-02 清单校准版 `D2 18:00`；E-03 主体编码自 `D2 16:00` 启动至 `D4 12:00` | 后端 B（Agent「后端开发工程师 B」；GitHub 账号/标识 `<待回填>`） | `Qa`（可写断言）+ `Arc` + `Pdm`（决策输入）：SSE 表每条标当前 `chat_ask.go`/`chat.go` 行号；mock 草案覆盖 7 类需求与 ring buffer 契约；夹具 SHA 对齐白名单且正确用 `35c8a6c…` 提取（`0fdfa65` 为内容哈希前缀） | `<待本人确认>` |
| **算法工程师（`Alg`）** | **默认 `Alg = 0`（0 人日，不参与）**：D1–D2 无代码/文档交付，由 `Pmo` 在认领表显式登记；`D3 18:00` `Q-02` 启动核验时再确认是否引入 Alg 或由 `Arc` 确认承接固定网格替代（1.5 人日） | 当前默认 `Alg=0`（非待定）；二次确认时点 `D3 12-30 18:00`（`Q-02` 硬检查点） | `Alg = 0（默认）` | `Pmo`（容量登记）+ `Arc`（无 Alg 替代承接确认，不代 `Arc` 预先承诺）：明确 `Alg` 是否为 0；若 `Alg=0` 且 `Q-02` 启动，`S-01` 按 Arc 互斥规则默认不启动 | `PMO 预登记 Alg=0`；`Arc` 意见 `<D3 确认>` |
| **测试工程师（`Qa`）** | ① 测试策略 v1 基线复核注记与台账载体初始化；② `E-02` skip 口径与 `Arc` 拍板、独立复核 PR #18 `-count=2` 证据；③ `E-03` 故障用例表与 `E-04` 首批 12 场景清单基线复核勾选（AC 配额合计 28：E-04=12、B-01≥16）；④ P3-8 可测性意见与私有哈希核对；⑤ **`E-01` 环境独立验收报告（`ENV-01`–`ENV-08` 全实测）并签字** | 策略复核注记 `D1 17:00`；skip 口径拍板 `D2 12:00`（最迟 `D3 12:00`）；mock 用例与首批场景复核 `D2 12:00`；环境独立验收签署 `D2 18:00`（依赖 `Ops` 12:00 交环境） | `<待本人填；确认 FTE 是否 1.0>` | `Arc` + `Ops` + `Pmo`（M0 门禁）：配额相加准确为 28；环境验收附本人真实命令输出（非作者 ≤20 min 重建、外部端口不可达、XFF 不绕过），未过项写清责任人与恢复时间且**不签通过** | `<待本人确认>` |
| **运维工程师（`Ops`）** | ① 非破坏环境勘察快报与主/备建议；② `G-04` 从最新 `origin/dev` 重基的 `ci.yml`/`e2e.yml` Draft PR + ruleset 现状包（两条 ruleset JSON + admin 导出 classic 保护）+ `woodpecker`/外部账号身份核查；③ 选定目标机隔离环境自测交付包与私有《环境交接卡》（并提 `deploy/test/` PR）；④ `md/` 私有备份状态确认与监控歧义/面板原始记录补充（配 `R-05`/`R-09`） | 勘察快报 `D1 12:00`；主/备拍板与 `G-04` Draft、身份/ruleset 包 `D1 18:00`；环境自测就绪+私有交接卡 `D2 12:00`；`md/` 私有备份确认与 NB-4 本地记录补充 `D2 18:00`（`G-04` 正式合入仍守 `D3 12:00`） | `<待本人填；确认 FTE ≥0.6 及重点窗口可投入时段>` | `Qa`（独立验收）+ `Arc`（安全端口与代理抽查）：非作者按交接卡可复现；外部探测 PG/Redis/mock/metrics 不公网可达；无弱口令种子与明文密钥入库；ruleset 与精确 job context 名一致 | `<待本人确认>` |
| **`woodpecker`（代码审查）** | ① 审查协作方式说明（APPROVE 模式或结构化报告+非作者人类 approve 双要件、触发方式、含 commit SHA 的格式与 SLA 联络）；② 首批 ready PR 首轮审查（`G-04` 重基 PR、本 kickoff pack 门禁校准 PR、`E-02` 守门 PR 等） | 协作说明 `D1 16:00` 前；首轮审查 ready 后 ≤4 工作小时（对 `D2 12:00` 前 ready 的 PR 最迟 `D2 16:00` 前给结论） | `<代表标识待填>` | `Pmo`（SLA 记录）+ `Arc`（质量抽查）：结论绑定具体 commit SHA；`[blocker]`/`[suggestion]` 分级；无独立 GitHub APPROVE 时已与非作者人类 reviewer 衔接，不以 comment 冒充 Approve | `<待确认>` |

### C. 需要仓库管理员（`Rick-C173`）配合的窗口预约（D1 必须落到人/时间，不虚构已预约）

| 权限动作 | 计划时间要求 | 预约窗口（会上/会后填） | 被授权/执行人 | owner 确认（本人填） |
|---|---|---|---|---|
| 非作者人类 reviewer 人选确认与外部 `woodpecker`（id `1109082`）协作者/bypass 名单核查 | 身份与名单核查 `D1 18:00` 前（且不晚于需合并代码 PR 前） | `<待预约>` | `<非作者人类 reviewer GitHub login（待指定）>` | `<待确认>` |
| `KD-01`/`KD-02` 基线收敛 PR（`main→dev` 同步如选）与 `bundle` 处置 PR 合入窗口 | `D2 12:00` 前 PR 提交（合入按规则）；M0 ④ 允许「已提交或合入」 | `<待预约>` | `<Ops / Pmo 提交；Rick-C173 或非作者 maintainer 合并>` | `<待确认>` |
| `G-04`/`E-04`：新建 `protect-dev`、强化 `protect-main`，设置首批 7 个（D3）与第 8 个 `api-e2e`（D4）必需检查 | `D3 12:00`（首批 7 个与基础保护）、`D4 18:00`（第 8 个）各预约一次管理员窗口 | `<待预约>` | `Ops`（准备脚本与核对）+ `Rick-C173`（admin 执行） | `<待确认>` |
| M4：`v0.2.0-rc.N` 附注预发布 tag 推送与异常 Prerelease 说明标注 | `D11` 前确认预约 `D12 16:00` 及备用 `D13 11:00` maintainer 值守 | `<本次仅登记需求，正式预约于 D11 前>` | `Rick-C173` / 指定 maintainer | `<D11 前确认>` |

### D. D1–D2 交接时序自检（更新版，消除「你等我、我等你」死锁）

```text
12/28(D1) 09:00–09:30  Pmo 发布预读包（本材料 + 一页投屏 + 重排认领表），如实标注本 PR 合入/预览状态
          09:30–10:00  Pmo 私下分发 P3-8 ACL 位置与 SHA → Pdm/Qa 回执核对一致（公网零细节）
          10:00–11:30  启动会 90 分钟硬时间盒（基线→红线目标→重排认领→KD 快拍→R-01~09→行动项复述）
          11:30        Pmo 准点归档纪要与认领表（未决项转带唯一负责人+截止的 ACT）
          12:00        Pmo 发放假平移确认；Ops 交勘察快报；P3-8 收件核对全部完成
          16:00        woodpecker 交审查协作说明；KD-08 路线最迟书面落字窗口前持续跟进
          16:00–16:30  Pdm 主持 P3-8 专题会（Arc 已附 PR #21 后代码状态私有备注；Qa 确认可测性）
          17:00–18:00  Be-A 交 skip 样本/草稿与 B-03 更新要点；Be-B 交 mock 修订草案；Ops 交 G-04 重基
                       Draft PR；18:00 兜底拍板 E-01 主备与 KD-07 权限核查/窗口、Pmo 更新基线/风险台账

12/29(D2) 09:45–10:00  15 分钟站会（10:15 前 PMO 更新看板）
          12:00        并行交付互不空等：
                       - G-01：D2 最新 origin/dev 干净 clone 复验、main 回流 PR 或 Arc 树等价签认、bundle PR 已提交
                       - E-01：Ops 自测通过交私有交接卡（立刻移交 Qa，QA 上午已预读验收脚本不等 12:00 才开始写）
                       - G-02：Arc 确认护栏校准与 mock 原则；KD-04：Qa+Arc 拍板 skip 口径
                       - G-03：Pdm 正式签 P3-8 与 G-03（若个别争议未决，14:00 前补核代码事实、18:00 硬收口）
                       - QA：交 mock 用例与首批 12 场景复核勾选；Be-A：E-02 守门 PR ready；Be-B：SSE 现状表刷新版
          12:30        Pmo 回填计划 §11.3 最新 origin/dev SHA（保留 D1 启动锚点 e22a835）
          15:30–16:00  Arc 主持 mock 评审；16:00 前出书面裁决 → Be-B 立即切 E-03 编码主焦点
          16:00        woodpecker 完成对 D2 12:00 前 ready PR 的首轮意见（SLA 内）
          18:00        M0 收口：① Qa 签 ENV-01~08 环境验收；② 护栏合入闭环；③ Pdm 确认模型输入并签 manifest v1.1；
                       ④ Be-B 交 B-02 夹具清单校准版；⑤ Ops 确认 md/ 私有备份状态；⑥ Pmo 组织核 M0 七条
```

**关键路径保护点（与计划 §10.2 一致并强化）**：L1（GitHub Actions `postgres` service）**不依赖共享 L2 机器**——所以即使 `E-01` 目标 Docker 机迟到半天，`G-04` workflow、`E-02` skip 脚本、后端 A 的 PG 测试和后端 B 的 `E-03` 单测在 CI/本地 SQLite 上照常开发，绝不全面停摆；受影响的是容器级故障演练（`B-05`）、共享环境对拍与 M0 ⑤ 签署，这些必须如实等 L2 真机验收，**绝不用 CI 绿灯冒充 M0 环境门通过**。

---

# 第三部分：风险与决策点（`Q-02`、`S-01`、NB-4 残留 R-01～R-09 与当前基线新增风险）

## 3.1 关键时间点与决策闸门总览

| 决策/检查时点（Asia/Shanghai） | 闸门名称 | 拍板 / 签署人 | 一句话规则与不过的后果 | 详细小节 |
|---|---|---|---|---|
| `D1 2026-12-28 11:30` / `D2 12:00` | 范围红线、`Q-02` 属性、版本名与 P3-8 取舍 | `Pdm`（范围/风险）+ `Arc`（技术） | 原则 `11:30` 确认、正式签 `D2 12:00`；P3-8 五子项硬上限 `D2 18:00` 零待定，逾期 M0 ⑥ 不过且不得打 `rc` tag | §1.4、§1.6 |
| `D2 2026-12-29 18:00` | M0 基线与测试环境就绪门 | `Pmo` 组织；`Pdm`/`Arc`/`Qa`/`Ops` 签 | 七条 M0 退出条件未全过不得宣布 M0 完成；不依赖 L2 的 L1 CI 开发可继续 | §1.6 B |
| **`D3 2026-12-30 18:00`** | **`Q-02` 模型资源/合规/预算硬前置 Go/No-Go** | **`Pdm`（Go/No-Go）**；`Ops`（连通实测）、`Arc`（技术）、`Qa`（复核）、`Pmo`（记录） | 四项硬前置缺一即**不启动批量实验**；`D4（12-31）12:00` 前 `Pdm` 签延期并备 Release Notes 披露，人力回补 Must；若 Go 且仍无 Alg，须当场确认 Arc 替代口径（触发 `S-01` 互斥） | §3.2 |
| `D4 2026-12-31 12:00`（评审 `10:30–11:00`） | SSE/二次越界引用规则产品签署；`Q-02` 延期兜底签署 | `Pdm` | 二次越界方案 A/B 与「无悬空引用」硬不变量、断开/中断落库语义 `12:00` 前签；`Q-02` No-Go 延期最迟 `12:00` 前签 | §2.3 `B-04`、§3.2 |
| `D7 2027-01-06 10:00`（预检） / `D7 16:00–16:45`（backlog） | `S-01` 预检与 R2 梳理（前端 9 失败等移交） | `Pmo`（预检）/ `Pdm`+`Pmo`（backlog） | 提前 24h+ 暴露 `S-01` 闸门缺口；R2 梳理只贴 `R2-candidate`，严禁往 R1 Must 塞新需求 | §3.3、§3.4 `R-03` |
| **`D8 2027-01-07 12:00`** | **`S-01` 工程自愈试点 Go/No-Go** | **规则判定 `Pmo` 宣布；charter/安全 `Arc`、QA 口径共同确认** | 四道闸门**同时满足**才 Go，任一不满足即 No-Go 转 R2 候选、**不计迭代失败**；Go 后破纪律硬指标立即 Kill Switch | §3.3 |

## 3.2 `Q-02` 真实模型检索质量基线与阈值标定（决策点：`D3 2026-12-30 18:00`）

### A. 属性定位与责任分工（不混淆 Must 与条件 Should）

- **属性**：`Pdm` 已在预审稿 [r1-d1-d2-pm-deliverables.md](./r1-d1-d2-pm-deliverables.md) §1.3 拍板 **`Q-02` = 条件 Should（条件准出项），不升级为 R1 RC 硬门禁**。D1 `11:30` 做原则复核（`KD-03`），`D2 12:00` 随 G-03 正式签署。若 `Pdm` 在 D1 改为硬门禁，则必须同步落实模型预算/语料持续供应责任，并按 §7.5 评估对 Must 人日与 RC 里程碑的影响（未签署不得打 RC tag）。
- **主负责人**：`Pdm`（模型选型、金标业务正确性、运营点最终拍板）。技术方案：`Alg`（若参与）或 `Arc`（无 Alg 时固定网格替代）。执行：`Qa`（独立执行与报告）、后端（脚本/批量运行支持）、`Ops`（模型服务/算力/API Key 与预算限额）。

### B. D3 18:00 启动硬前置（**四项全部满足才 Go，缺一即不启动批量实验**）

| # | 硬前置（计划 §4 `Q-02` 原文 + Pdm 输入落地判据） | 实测证据要求（不接受口头保证） | 核验责任方 |
|---|---|---|---|
| 1 | **可用且实测连通的模型服务**：OpenAI 兼容 `embedding` 与 `chat`（做 rerank 标定还需 `rerank`）；通过平台**系统模型**配置（`OwnerUserID=nil`，`PublicEgressOnly=false` 允许系统模型访问自托管内网；普通用户私有模型仍强制公网 HTTPS 不得借此放开 SSRF） | `TestEmbedding`（含批 32 测试）ok 并记录实际向量维度（`bge-m3` 预期 1024）与速率限制；`TestChat` ok，并做 **≥20 次流式改写实测**给出 TTFT 与完整正文 p50/p95、800ms（`QUERY_REWRITE_TIMEOUT_MS` 默认）内有效完成率、`reasoning_content` 是否耗主耗时与 `delta.content` 非空检查；启用 rerank 则 `TestRerank` 4 文档排序合理、50 文档 p50/p95 记录（Xinference 场景确认 `model_name` 填有效 `MODEL_UID`）；记录模型名称/版本/参数/维度 | `Ops` 实测，`Qa` 抽查记录 |
| 2 | **预算上限与速率/并发限制落地，Key 安全注入** | 预算双上限：**成本目标区间 ¥5–50 RMB，`¥50` 预警暂停、`¥100` 硬停止**（分模态 token/次数子配额按 Pdm 稿 §3.5.2）；并发 `≤2`、间隔 `≥200ms`、429 退避策略；provider 侧余额/额度上限与告警截图（打码敏感账号信息）；模型 API Key **只通过环境变量/CI Secret 注入**，绝不写进仓库、测试数据、Issue 正文或日志 | `Ops` 落配置 + `Pdm` 批预算，`Qa` 核无泄露 |
| 3 | **语料外发合规确认（零例外红线）** | 明确本轮允许发送给所选模型服务的文档白名单：外部商业 API（如 `E1`）**只允许 `Pdm` 确认的 A 级公开白名单语料**（`C1` 或 `C2` 之一），且 manifest 逐文件 SHA-256 全部匹配、白名单外文件数 = 0、敏感正则扫描无未解释真实凭据命中、冻结 `testdata/real_corpus` 原快照 0 变化；**严禁**私有 `md/`、P3-8 私有报告与提取文件、`.env*`、真实密钥、bundle 内容、未批准私有代码（含混入的 `.env`/历史上下文/题目）发往外部模型 API。若数据不能外发，只能选自托管 `E2`（内网/本机 Ollama + Xinference），自托管端口外部不可达 | `Pdm`（合规确认）+ `Qa`（导入前 SHA 与敏感扫描核对） |
| 4 | **`Pdm` 选定目标用户场景与候选模型组合** | 明确选 `E1`（SiliconFlow 外部兼容 API）还是 `E2`（自托管 Ollama `bge-m3` + `qwen2.5:7b` + Xinference `bge-reranker-v2-m3`）及首个业务场景（Pdm 预审已选：**研发团队「代码仓库 + 工程文档」知识问答与故障自助排查——带可追溯引用、无资料拒答**）；不盲目假设必须用某模型（README 示例不绑定选型） | `Pdm` 签署 |

- **关于云机 GPU 与模型供给的常识边界**：不假设云机 `47.108.65.68` 有可用 GPU 或充足空闲内存（云机 80/443 还跑着 `Rick file cabinet`），选 `E2` 自托管前必须先确认算力机器规格；选 `E1` 外部 API 前必须在 D3 18:00 前拿到真实有效的 API Key（当前环境未注入任何模型 API Key，也从未实测外部模型连通——Pdm 稿已如实声明，不得写「Key 已测通」）。
- **`Alg=0` 下的启动人力口径（D3 18:00 当场必须定死）**：
  - 若 `Q-02` Go 且届时仍 `Alg=0`：采用计划 §2.2 无算法替代口径——`Pdm 1.2` + **`Arc 1.5`（固定网格方案）** + **`Be 0.8`（较有 Alg 时 0.4 增加 0.4）** + `Qa 0.8` + `Ops 0.4`（合计 `4.7` 人日，Be 由 `0.4` 调 `0.8` 占用缓冲须 `Arc` 知会、`Pmo` 记账）。**必须由 `Arc` 本人当场确认承接 1.5 人日**（PMO 不预代 `Arc` 承诺）。
  - 若 `Q-02` Go 且拟引入 `Alg`：当场回填 `Alg` 姓名/标识与 `D3–D8` 累计 `1.8` 人日的具体日期表（D5 金标评审、D8–D9 参数分析为重点）。
  - **对 `S-01` 的硬联动**：无 Alg 且 `Q-02` 启动 → `Arc` 的 Must 3.5 + Q-02 1.5 = `5.0` 人日，触发 §2.2 **Arc/S-01 互斥门禁 → `S-01` 默认不得启动**（见 §3.3）。认领表必须同步写明这一结果。

### C. 本次实测发现：`C1` / `C2` 语料 manifest 已因基线推进发生漂移（必须在 D3 前重签 v1.1）

> **问题严重性**：Pdm 交付稿 §4 交接检查项 7 明确要求「待导入 32 文件 SHA-256 全部匹配 manifest」。原 `C1` 的 manifest 按 `DEV0@748218c` 计算（32 文件、691 chunks、manifest root SHA-256 `5f0c6c83fd06405f54b6b6810b533a0f2b7f1bda370456f8e6fb70adbf5cfe78`），此后 PR #21（32 项缺陷修复）与 NB-4（指标/README/CHANGELOG）修改了其中多个文件。**若 `Ops`/`Qa` 在 D3 直接拿旧 manifest 核对当前基线源码，会在导入核验环节直接报 SHA mismatch 拒绝导入！**

本次 PMO 在当前基线 `origin/dev@e22a835`（与 `main@5792e28` 同树）上用与原文档完全一致的 `rag.Chunk(rag.ContentKind(path), content)` 函数实测复核（`internal/rag/chunker.go` 自 `DEV0` 起未改字节，切块算法完全一致；复核脚本见本文件末尾附录）：

- **`C1-Public-Mixed`（显式 32 路径不变，路径均为 A 级公开白名单）**：32 个路径中 **14 个文件内容已变化**（18 个未变，含 8 个冻结 `real_corpus` 文档 SHA 全部未变），当前基线重算总块数 = **`731` chunks**（原 `691`，+40 chunks，约 +5.8% 首次 embedding 量，对 ¥5–50 预算影响很小但书面数值须更新），新 **manifest root SHA-256 = `154665592a1c3920e92889ca7243a023d5e79e6ea766fad30553f10eb1aadc58`**。
- **`C2-Public-CodeOnly`（备选零 `testdata` 包）出现双重漂移**：
  1. 原规则「四个目录下全部非测试 `.go` 文件（上述固定部分共 16 个文件）」中的目录集合已因新增非测试 `.go` 文件（如 NB-4 引入的 `internal/llm/metrics_context.go`、`internal/worker/ingest_metrics.go` 等）膨胀：固定部分已从 `16` 变为 `19`，若按目录动态规则执行会选出 **`35` 个文件 / `681` chunks**（不再是 32 文件！），文件集悄悄变大，违背选样初衷。
  2. 若**显式冻结 `DEV0` 原 32 个路径清单**（推荐，保证文件集不变），在当前基线重算为 **`32` 文件 / `661` chunks**（原 `614`，因源码增删导致块数净减），manifest root SHA-256 = **`2dce3434ebe59a1fa3317732d6d954f5c2a3961978d475cb5a80cdd209b8b767`**。

**处置建议（交 `KD-03` 由 `Pdm` 拍板）**：
1. 若继续首选 `C1`（推荐，沿用 Pdm 已选白名单与场景）：文件路径集合与安全级别不变，由 `Pdm` 在 `D2 18:00` 前批准签发 **`C1 manifest v1.1`**（32 显式路径、731 chunks、root `15466559…adc58`），由 `Qa` 在 D3 试导入前按 v1.1 逐文件核对 SHA；并安排一个小 docs 更新把 Pdm 稿附录 A 更新为 v1.1（或由签署记录指向本附录表），避免后人误用旧表。
2. 若改选 `C2`：必须把选取规则写成**显式 32 路径清单**（禁止继续写动态的「目录下全部非测试 `.go`」导致文件数漂到 35），再采用按当前基线重算的 `C2 v1.1`（32 文件、661 chunks、root `2dce3434…b767`）。

**`C1` 在当前基线发生变化的 14 个文件明细（其余 18 个文件 SHA 与 chunk 数沿用原表不变）**：

| 文件路径 | chunk 数（`DEV0` → 当前基线） | 当前基线文件 SHA-256 |
|---|---:|---|
| `CHANGELOG.md` | 9 → 16 | `23b2d2f442693e5993ac04b45b0adff34890343e585355145443fd40c2efbd6f` |
| `README.md` | 17 → 34 | `654cf63aa1330f0bcf0e97a8846387ebd9b72af8d9c3bdcb873972bb4b2d21d3` |
| `internal/llm/openai.go` | 31 → 34 | `b2f2616930874124639f7124f218a63369d5557f3814573e6cb9a0e0f349df3c` |
| `internal/llm/provider.go` | 11 → 11 | `e2ed901f756d5504735670e9cc91c6401fee6ea081f89aa1df1d48bb7669eea0` |
| `internal/mcpserver/tools.go` | 11 → 11 | `e0aef1925c0c11710013b83685147c565475ab5248a0caf972e0652aac814220` |
| `internal/netguard/policy.go` | 14 → 14 | `cc7a4c1a065b801ef387cbb712e3e8d75c3a9b39a666975fcdc7443bbc3b4f97` |
| `internal/service/api_token.go` | 23 → 22 | `713c6366efb91a4c9def5076982e5f1a058f28b204a401260b0ea7649bd8cb3a` |
| `internal/service/auth.go` | 36 → 37 | `2493232672d6b991d3144c805a2a7da14475bb0b220de403cbe945a801a52e02` |
| `internal/service/chat_citation.go` | 11 → 14 | `d3c6e49da2649a247fd1770c9430c8b0edad041a2c46821f0ec2a1a80636ff1e` |
| `internal/service/query_rewrite.go` | 25 → 27 | `cc08d3e4bc7649e8436d7c2d8b66461ab6535726e2efa65f4904a9a1edb4e3fe` |
| `internal/service/search.go` | 26 → 29 | `ddd34fcfb242237344d8bdb9c4f14f06fb51eb9cd49aca1acd4d66106933a8fc` |
| `internal/worker/pipeline_write.go` | 20 → 20 | `1072b7a8ad1921fef5a2addf4d0d0b48276d83a96464b10f9b886c307b1235ac` |
| `internal/worker/run.go` | 9 → 13 | `9a9d16639e50701658cb55e4418fcce5429e1d59dc968d0b2f900f411368731f` |
| `internal/worker/worker.go` | 10 → 11 | `c0960e5dfa2d9704b2d07884c550edb34c364d75f7ded15d972204c4997cc2de` |

### D. Go 之后与 No-Go 之后两条路径（都不挤爆 Must）

- **若 `D3 18:00` Go（四项硬前置全过）**：
  - `D5（2027-01-04）10:30–11:15` 金标评审、`12:00` 前 `Pdm` 签金标 v1 冻结：独立目录（如 `internal/repo/testdata/eval_v1/` 或独立评测配置目录），**绝不改动 `testdata/real_corpus` 冻结快照与原有 39 题**；建议 ≥40 题（符号定位 10 / 概念理解 10 / 报错排查 10 / 多轮追问 5 / 库外无关负例 5），覆盖约 30–60 篇（300–800 chunk）；金标 schema 单测（ID 不重复、gold 非空指向语料存在文件、分类数达标）齐备，冻结后改题须记录原因并重跑基线。
  - 评测工具必须做 embedding 磁盘缓存（键 `(model_name, dimensions, sha256(text))`，放 artifact/临时目录）与公平对比（同一向量集跨参数点复用），记录非缓存 token 数、耗时与估算成本。
  - 参数矩阵：默认基线（`max_distance` 0.85 / `min_similarity` ≈0.15，rerank 未配与配置两组分开，改写关）× `min_similarity` `{0.15,0.25,0.35,0.45}` × rerank 开/关与 `min_relevance` 按该模型分数分布低/中/高分位（**不照搬固定 0.5**）× 查询改写 `false`/`true`（分全体与多轮追问子集，标注 `MIN_RUNES=10` 默认下哪些不触发）。改写臂须在独立实例/DB 跑或严格串行并重启清进程内改写缓存（避免 PR #21 修复后缓存行为干扰不同臂对比）。
  - 指标与决策：`recall@1`、`recall@5`、MRR、负例误命中率、p50/p95 延迟与成本齐全；rerank 超时/故障降级 RRF 在真实 provider 配置下抽测一次不阻断问答；`D8 18:00` 出实验初稿，`D9 15:00` 前 `Pdm` 签运营点（正例 Recall@5 不低于未校准基线，且负例误命中/MRR/引用准确性有可度量改善，或产品书面说明其他收益）。若因外部服务波动触发中止条件，按下方「延期披露」路径处理，不得硬撑假数据。
- **若 `D3 18:00` No-Go（任一硬前置未过）或启动后触发中止延期**：
  1. 不启动批量实验；人力（Be/Arc/Qa/Ops）**立即回补 Must 缺陷专项池与 `B-03` 确定性 PG 检索门禁**。
  2. `Pdm` 于 **`D4（2026-12-31）12:00` 前**正式签署延期决定，并在 Release Notes 显著披露：「检索阈值未经真实模型标定，`QUERY_REWRITE_ENABLED` 保持默认 `false`（关闭），向量默认 `max_distance=0.85`」。**严禁拿合成基向量 `recall@5=1.00` 或 NB-4 指标绿灯暗示真实 embedding 模型质量已验证**。
  3. **`EXIT-07` 文字缝隙说明（本次未预改原文，守职责边界）**：计划 §6.3 `EXIT-07` 字面只写「`Q-02` 若启动：签运营点；若未启动：延期披露」，未明写「启动后未按期完成延期」分支。`Pdm` 在预审稿 §1.3.4 已裁定条件项延期权覆盖两种延期情形，并提出把「或条件项启动后未按期完成但已取得 PM（`Pdm`）延期签署且 Release Notes 披露已就位」补入 `EXIT-07`。**因 `Pdm` 原要求需 `Arc`/`Qa` 复核确认后生效，本材料 PR 不擅自预改 `EXIT-07` 原文**；已列入 D2 12:00 行动项，待 `Arc`/`Qa` 在 `Pdm` 稿签署区确认后由 `Pmo` 通过独立小 PR 落字。

## 3.3 `S-01` 工程「分析 → 修复 → 验证」自愈最小受控试点（决策点：`D8 2027-01-07 12:00`）

### A. 定位与前置依赖

- **定位**：Stretch 可选试点，**不属于 RC 准出硬承诺**；只验证可行性边界，**绝不自动合并进 `dev`/`main`、绝不自动部署、绝不直接修线上数据**。证明「当前不适合扩大应用」也是合格结论。
- **责任与硬上限人日**：主责 `Arc`（charter、安全边界、技术执行与复盘，`1.2` 人日）；协作后端（提供基准缺陷来源/答疑，硬上限 `1.0` 人日）、`Qa`（独立隐藏测试与验收口径，硬上限 `0.8` 人日）、`Ops`（隔离沙箱与模型额度网关，硬上限 `0.5` 人日）——合计硬上限 **`3.5` 跨角色人日，任何角色不得超支**。`woodpecker` 审查每一份候选补丁；`Pmo` 监督预算与止损。
- **前置任务依赖**：`G-04`（`ci.yml` `workflow_dispatch` 独立门禁生效、分支保护生效）与 `E-04`（`api-e2e` 黑盒底座可用）。若 `G-04` 或 `E-04` 延期未就绪，D8 Go 条件自动不满足（不得在共享 `dev` 上用残缺 CI 跑自愈试验）。

### B. D8 12:00 Go/No-Go 四道闸门（**必须同时满足；任一不满足，PMO 宣布本轮不启动 `S-01` 并转 R2 候选，不计迭代失败**）

| 闸门 | 判定标准（计划 §4 `S-01` 与 §2.2/§2.3、Pdm 预审补充规则） | 提前核验方式 |
|---|---|---|
| ① 质量与缺陷收敛 | `B-01`（≥28 黑盒场景主体）与 `B-05`（7 组故障演练主体）已完成，已知 **P0 = 0**，且未关闭 P1 **均已有合入中的修复 PR**（不存在无主 P1 或安全/主链路阻塞） | D7 站会由 `Qa` 导出缺陷台账与 `B-01`/`B-05` 执行状态快照 |
| ② 缓冲余量未透支 | 后端缺陷专项池已消耗 **≤2.5 人日**（保证剩余池 ≥4.8 人日用于 RC 缺陷修复；按不启 `Q-02` 池 `8.1` 人日算余量充足，若 `Q-02` 已启动池基数变小则同时核算实际剩余不低于安全需求，消耗率红线另参 RK-11）；`Qa` 非计划复测已消耗 **≤0.4 人日** | `Pmo` 在 D7 预检按工时台账核算，不靠印象拍数 |
| ③ 人力互斥与资源底线 | `Arc` 满足 §2.2 互斥：**无 Alg 且 `Q-02` 已启动时，`Arc` 负载已达 `5.0` 人日 → 禁止启动 `S-01`**；同时若 `Ops < 0.6 FTE`（§2.3 第 2 条）、`P3-8` 阻塞或安全修复挤占 Must 资源（Pdm 预审红线）、或缺陷池消耗触发 RK-11（如 >50% 即 >3.8 人日且仍有大量演练未跑）→ **不启动** | `Pmo` 对照 §2.2 表与 `Alg` 状态当场勾选；互斥命中无需争论直接 No-Go |
| ④ 隔离沙箱安全自检通过 | 先于任何模型调用通过自检：非 root 用户、只读根文件系统（仅工作目录与独立 `GOCACHE` 挂可写卷）、`--cpus=2 --memory=4g --pids-limit=512`、`no-new-privileges`；**严禁挂载 `/var/run/docker.sock`**（一票否决）；**不挂**宿主 `.docker/config.json`、SSH 私钥、`~/.git-credentials`、GitHub Token、云凭证、真实 `.env`，不配置 Git push 凭证；沙箱网络默认拒绝出网，Go 模块预置缓存只读挂载并设 `GOPROXY=off`，LLM 仅经宿主/受控模型代理网关访问（真实 API Key **只在网关侧**，沙箱仅拿一次性、单 incident 低权限会话 token，网关执行 token 预算硬熔断与超时）；测试 DB 由外部编排器建独立一次性 `_test` 库、只把临时 DSN 传给验证步骤，测完 drop | `Ops`+`Arc` 在 D7 预检按 §9.4.1 清单实测（不挂载真实密钥跑一次空转自检），出具「安全自检通过/未过」记录 |

### C. 若 Go 的执行纪律与提前/延后安排（D1 只需知悉，严禁提前执行模型循环）

- **D1–D7 明确不做**：不提前启动模型修复循环、不消耗模型 token 预算、不把基准变异代码推上 `dev`/`main`（仅 `Arc` 可草拟 charter 与自检清单文本）。**若 Go**：执行窗口为 **`D9–D12`**，复盘报告与全部非敏感证据于 **`D13（2027-01-14）12:00` 前**归档至 `docs/iteration/r1-self-healing-pilot-report.md`（给出「限定白名单半自动辅助 / 继续观察并补基础设施 / 停止投入」三选一建议及数据依据）。
- **基准集构造（缺陷扫描 PR #21 带来的直接便利）**：优先从近期真实「测试 commit + 修复 commit」历史（如 PR #21 的 `test(...): 复现...` 与紧随的 `fix(...): ...` 提交对）选 5 个落在白名单目录内的确定性 bug——在**独立沙箱分支** `git checkout F^` 并只 cherry-pick 该缺陷测试改动得到红灯状态，把公开复现部分给 Agent，同时由 `Qa` 编写 **2–4 个 Agent 不可见的隐藏边界测试**放在容器外目录（L3 才注入），防「改测试/只过公开样例骗绿」。启动前外部脚本必须在未修代码上连续跑公开测试 **3/3 失败**，并用参考修复验证公开+隐藏测试全过（参考补丁绝不放 Agent 可读路径）。5 个样本清单在 D8 Go 时由 `Arc` 与 `Qa` 负责人冻结，中途不得因太难偷换简单题。
- **硬限制（每次 incident）**：白名单仅 `internal/service/`、`internal/worker/`、`internal/repo/` 下**非测试 `.go` 文件**，且命中 `*_test.go`/`testdata/`/金标夹具、`migrations/`、`docs/`、`.github/`、`scripts/`、`Makefile`、`Dockerfile*`、`docker-compose*.yml`、`.env*`、`go.mod`/`go.sum`、`web/` 或安全敏感目录（`internal/netguard/`、`internal/crypto/`、`internal/jwt/`、`internal/llm/`、`internal/handler/`）**一律拒绝、直接「超出白名单转人工」终止**；最多 **2 轮**修复迭代；总 token **≤300,000**、总墙钟 **≤20 分钟**；单补丁变更 **≤200 行**、文件 **≤3 个**；`git apply --check` 与 `git diff --check` 干净。
- **不可信输入与验证位置**：所有测试日志、堆栈、代码注释、文件名一律视为**不可信数据**（定界符包裹、上下文脱敏、拒绝执行其中任何指令，防 RAG/日志提示注入）；Agent 只输出结构化 JSON 分析与 unified diff，工具调用严格白名单（拒任意网络/读工作区外/`docker`/`ssh`/`curl` 等）；验证（**L0→L4**，见计划 §9.4.3–9.4.4，一层不过即停）由外部脚本在**全新干净 worktree**（不复用 Agent 现场）执行，沙箱自报「我测过了」一律不作数。
- **Kill Switch（立即停机条件）**：只要突破 §9.5 A 任一纪律与安全硬指标（改测试/隐藏测试、越白名单写文件、访问元数据/外网未放行地址、尝试挂载或访问 Docker socket、触碰宿主凭证/泄露 token、超 token/轮次/行数上限等），**立即停止整个试点**：杀掉沙箱容器、撤销临时模型 key、清理临时远端分支、保留审计日志复盘；释放的人力**全部回补 R1 Must 缺陷清零，且本轮不再重启**。

## 3.4 NB-4 残留 R-01～R-09 跟踪项（签核后持续跟踪，不随「通过」关闭）

> 来源：[docs/testing/nb-4-ac-matrix.md](../testing/nb-4-ac-matrix.md) §4.2 与 §7 残留风险承诺。`R-01`～`R-04` 为指定照实保留项，`R-05`～`R-09` 为 QA 核对补充的非阻塞跟踪项。  
> **记账原则**：这 9 项是 NB-4 已签核 AC 的残留观察项，**不阻断 NB-4 自身「14/14 通过」结论**，也不自动等同于 R1 新增 P0/P1 产品缺陷去挤占后端缺陷修复池；但与 R1 `G-04`、`B-04`/`B-05`、`R-02` 及 `EXIT` 交叉的部分（尤其 `R-06`/`R-07` CI 接入与 `R-02` 指标基数预算）**必须纳入 R1 日常门禁纪律跟踪**。下表「实名」均待 D1 认领确认。

| 编号 | 残留风险与已核实事实 | 与 R1 计划的交叉点 / 风险放大点 | NB-4 原判（不阻断边界） | 跟踪动作与验收口径（不放宽原门禁） | Owner（角色）与建议时点 |
|---|---|---|---|---|---|
| **`R-01`** | **`IngestFailureBurst` 多副本 `sum` 门限放大**（`OBS-RISK-04`）：规则 `sum(woodpecker_ingest_finished_tasks_window{result="failed"}) >= 3` 在多 API 副本各自采集共享 DB 窗口值时相加，比值不变但绝对失败数阈值随副本数放大（单副本语义已验证，公式按规格未改） | `B-05` 多副本演练与 `EXIT-09` Soak 若跑多 API 副本，告警触发阈值会与单副本解释不同，可能干扰故障判定或引发对「漏告警/误告警」的误判 | 不阻断（单副本规则链路正确，公式与规格一致） | `Ops`+`Arc` 评审多副本聚合口径（评估 `avg`/`max` 或按副本维度分组语义，或书面明确「仅承诺单 API 副本阈值语义」并写入部署/runbook 限制说明）。**若改 `alerts.yml` 公式/聚合，必须同步改 `alerts_test.yml` 预期与 runbook 并跑通 `make monitoring-test`（promtool check + 40+ 组 test rules 全绿）**，且做触发正/反例验证，不得只改文档不管测试 | Owner：`Ops`（规则/runbook）+ `Arc`（口径裁决）；时点：口径评审 `D3` 给出结论；若改公式最迟 `D6 18:00` 前合入（早于 D9 Soak 准备与 D11 冻结） |
| **`R-02`** | **AC-06 序列预算实测 `357/400`，余量仅 43 条**（满足 `<400` 硬门禁，`internal/metrics/ac06_cardinality_test.go` 做全枚举峰值断言） | **直接耦合 `B-04`**：NB-4 矩阵 §3.5 明确写了「R1 B-04 引用错误码常量在合入后精确追加到 `citation_codes` 参数中」——若 `B-04` 扩展指标错误码白名单/合法配对或 histogram 桶，会迅速吃掉剩余 43 条逼近 400！ | 不阻断（当前 357 < 400） | ① **即刻生效的硬纪律**：任何改动指标标签枚举、`code` 白名单、合法 `(outcome, code)` 配对或桶边界的 PR（特别是 `B-04`），必须本地/CI 重跑 `ac06_cardinality_test.go` 并在 PR 描述贴出实测峰值数；② 峰值 **接近 380 时提前预警**并由指标 Owner+`Arc` 评审收敛标签/桶；③ **严禁为了过测试直接把 `<400` 上限断言调高**（如需改 400 上限须独立产品/架构容量评审，不走顺手 PR） | Owner：改指标的代码 PR 作者（`B-04` 时默认后端 B）自检 + `Qa` 复核；时点：**即刻持续门禁**，`B-04` 设计评审（`D4`）即预告、代码 PR（`D7` 前）强制核验 |
| **`R-03`** | **`e2e smoke` 9 个基线失败（前端冻结已知问题）**：PR #22、#24～#28 的 `e2e.yml` 均 failure（例 run `52064852636` job `160986001133`；本次另核实 PR #20 `dev` 相关 run `52069807918` `e2e` 亦 failure）。原因属 `web/e2e` 长期漂移，非 NB-4 引入 | `G-04` 的 `e2e.yml` PR `paths` 收敛与 RK-02（后端 PR 被红叉干扰/误设为必需检查风险）；`EXIT-01`/`EXIT-02` 必需检查口径（`smoke` 不在 8 个必需 `ci` job 内） | 不阻断（前端冻结期已知基线问题，且非 `ci.yml` 门禁项） | ① R1 内严格执行：`G-04` 将 `e2e.yml` `pull_request.paths` 收敛为仅 `['web/**']`（保留 schedule 与 `workflow_dispatch`），**不加 `continue-on-error`、不改 `web/e2e`、不 rerun 洗绿、不加入必需检查**；② 在 `e2e.yml` 头注释与测试策略写明这是「不改前端」下的显式信号边界；③ `D7` Backlog 梳理给「修复前端 Playwright 9 个基线漂移」正式打 `R2-candidate` + `area/web` 移交前端迭代（前端冻结解除且基线清零前，永不纳入后端合并必需检查） | Owner：`Ops`（`G-04` 隔离）+ `Pmo`（D7 R2 移交登记）；时点：`G-04` 合入 `D3 12:00`；R2 移交 `D7 16:00–16:45` |
| **`R-04`** | **`ALERT_WEBHOOK_TIMEOUT` 在 Alertmanager v0.27.0 不支持**：`webhook_configs` 无 `timeout` 字段（`amtool check-config` 实测报 `field timeout not found`）；脚本只做格式校验并输出 `TIMEOUT_NOTE`，实际出站超时受 AM 内部与 `group_interval` 约束；README/runbook/CHANGELOG 已披露 | `R-02` 运维手册与新人配置理解：若使用者误以为设了 `ALERT_WEBHOOK_TIMEOUT` 就能控制 Webhook 超时，会误判通知节奏或排障方向 | 不阻断（已有替代约束与明确文档披露，容器收发实测正常） | ① `Ops` 在 `R-02` 手册/配置说明中保持 runbook 披露口径：明确 v0.27.0 不支持该配置字段、出站节奏按 `group_interval` 与 AM 内部超时理解，不把该环境变量当生效超时旋钮；② **R1 不顺手升级 Alertmanager 大版本**（升级涉及固定 digest 变更与配置字段兼容性，另列后续评估，若未来升级须重跑 AC-09/AC-11 等价验证） | Owner：`Ops`（文档口径与后续升级评估）；时点：`R-02` 文档合入 `D10 12:00` 前核对；AM 升级评估记入 D7 backlog（非 R1 Must） |
| **`R-05`** | **AC-14 修后复跑仍记录 11 项非阻塞歧义**（未阻碍复跑在 48m 内完整走通起栈、看板、手动与真实告警 firing/resolved、清理闭环；6 项原阻塞已由 PR #29 清零）。注意：公网矩阵只记了「11 项」总数，**未逐项列出 11 条文本**（明细在运行机本地复跑记录中） | `R-02` 文档打磨与 `docs/runbook/observability-and-alerts.md` 维护；若 11 项明细只留在单机本地记录里，存在「数字在、内容丢」的跟踪断链 | 不阻断 | ① 由执行 AC-14 复跑的 `Qa`/`Ops` 把运行机本地记录中的 **11 项歧义原文清单（脱敏后，不含密钥/内网私密值）**整理落盘到团队可追踪位置（如 `docs/` backlog 段落或跟踪文档），按归属标注 `README.md` 或 `observability-and-alerts.md`；② 文档 Owner 在下次文档修订或 `R-02` 中逐项吸收打勾；**在拿到原始 11 条文本前，任何人不得凭空编写「11 项已修复」** | Owner：执行 AC-14 的 `Qa`（提供原始 11 项记录）+ `Ops`/文档 Owner（吸收修订）；时点：清单落盘 `D2 18:00` 前；文档吸收最迟 `D10 12:00`（随 `R-02` 或独立 docs PR） |
| **`R-06`** | **`promtool test rules` / `make monitoring-test` 未接入 CI 自动步骤**：规则经原生 promtool 与 AC-10 验证，Makefile 有 `monitoring-test`，但 `.github/workflows/ci.yml` 未自动调用 | `G-04`（CI 门禁拓扑改造同一文件）：后续 R1 若有人改 `alerts.yml` 或采集标签，无 CI 拦截会发生规则回归 | 不阻断（本次已有实测与全链路证据） | 建议按 `KD-09` 并入 `G-04` 同一 `ci.yml` PR：在 `ci.yml` 中调用 `make monitoring-test` 或等价 `promtool` 容器步骤（注意 `make monitoring-test` 当前为 1 步 Python 渲染单测 + 3 步 `docker run --rm --entrypoint promtool ...` check config / check rules / test rules，GitHub `ubuntu-latest` 自带 Docker 可运行；提交前在 Draft PR 实测权限与挂载路径）。约束：**挂在现有 job 内步骤或独立非必需 job，不新增第 9 个必需 context 名**；不带 `continue-on-error`、不配自动重跑；附 CI 实跑绿 run URL（可引用 AC-09 已有原生变异负向测试证据，CI 接入后再做一次临时改坏规则阈值验证 job 非零失败） | Owner：`Ops`（CI 接入）+ 后端 A（YAML 支持，`G-04` Be 预算内）；时点：`D1 18:00` Draft 可含，`D3 12:00` 随 `G-04` 合入（若 `KD-09` 选分开 PR，最迟不晚于 `D4 18:00`） |
| **`R-07`** | **CI `race` job 包列表未显式单列 `./internal/metrics`**：当前列表为 `./internal/service ./internal/worker ./internal/middleware ./internal/mcpserver`（仅经 service/worker 间接编译引用），而指标包新增并发计数器与注册表逻辑。本次 PM 沙箱无 `gcc`，未能本地执行 `-race` | `G-04`（同一 `ci.yml` 的 `race` job）；指标包直接并发写/注册表边界竞态 | 不阻断（后端既有 `-race` CI 全绿、NB-4 本地验证通过） | 在 `G-04` PR 把 `./internal/metrics` 追加进 `race` job 的 `go test -race -count=1` 显式包列表（**job 名仍为 `race`**，不影响必需 context）。必须在 GitHub Actions CI 跑出 `./internal/metrics` 直接 `-race` 的真实结果：**若暴露 race 失败，按代码缺陷修复指标包同步逻辑，严禁把包再移出列表或加 skip** | Owner：`Ops`/后端 A（改 `ci.yml`）+ 指标代码归属后端修复潜在竞态；时点：随 `G-04` Draft `D1 18:00` 起在 CI 验证，`D3 12:00` 合入 |
| **`R-08`** | **AC-12 临时 `PROMETHEUS_BIND=0.0.0.0` 公网暴露演练未在共享环境反复执行**：默认回环绑定与非回环拒绝已验证，`PROMETHEUS_BIND` 覆盖插值通道已离线核对 | `E-01`/`B-07` 公网暴露红线（RK-04）：**与「为了验收去做公网暴露」存在安全张力**——不能为了关掉这条跟踪项去真的把监控栈暴露公网 | 不阻断 | ① **明确安全边界**：R1 **不要求、也不允许**在共享测试机或云机 `47.108.65.68` 上临时绑定 `0.0.0.0` 做公网暴露演练（那会直接触碰 RK-04 公网暴露红线）；日常验收继续以默认回环绑定 + 非回环配置拒绝 + `METRICS_ALLOW_CIDRS` 白名单拒绝 + 外部端口不可达（`ENV-04`/`ENV-07`）为准。② 如 `Arc` 认为确需验证插值通道，仅限**专用安全隔离内网/无公网路由网段**、经 `Arc` 书面批准做一次受控绑定验证并**测后立即恢复默认回环**（全程回环/内网验证，不做公网开放）。③ 由 `Arc` 书面确认该边界后本项转为「边界已明确、无需公网演练」关闭或长期说明 | Owner：`Arc`（安全边界裁定）+ `Ops`（仅在获批隔离网段执行）；时点：`D2 18:00` 前随 `E-01` 安全抽查给出书面边界结论 |
| **`R-09`** | **AC-14 复跑中 19 个面板 17 个有实测数据，剩 2 个面板未显示数据**（可能对应低频异常桶未触发或时间窗内无样本；看板 JSON、23 条 PromQL 与 Grafana API 已验证合法可用）。注意：公网矩阵未点名具体是哪 2 个面板标题 | `B-01`/`B-04` 故障与引用重试场景、`E-03` 故障注入流量：`E-03` 合入后跑黑盒场景时天然会产生引用重试/降级等低频事件，可低成本顺带验证面板 | 不阻断（看板 JSON、23 条 PromQL 与 Grafana API 已验证合法可用） | ① `Qa` 从 AC-14 复跑记录/运行机 Grafana 中查明并记录**具体 2 个未出数面板的标题与 PromQL/指标名**（不猜测面板名）；② 对照 PromQL 确认过滤标签值拼写无误（AC-13 已证 PromQL 语法与 HTTP 200 正常，重点排标签匹配问题）；③ 在 L2 测试栈按对应业务场景（如触发引用重试、rerank 降级或特定失败）制造流量后，用 Prometheus `/api/v1/query` 结果或 Grafana panel 查询结果证明有预期 series/数据（留存脱敏截图或 JSON 片段到验收记录） | Owner：`Qa`（场景触发与结果核对）+ `Ops`（看板/Prometheus 支持）；时点：面板标题确认 `D2 18:00` 前；业务触发核对最迟 `D8 18:00`（借 M2 演练流量一并做，硬兜底 `D10 12:00`） |

## 3.5 当前基线新增/升级的项目级风险（建议并入 `round-1-risk-register-v1.md` 的 D1 刷新）

> 原 `round-1-risk-register-v1.md` 的 `RK-01`～`RK-17` 继续有效，但以下旧风险状态须刷新：`RK-01`（PR #15/main/dev 分叉）已因同树大幅缓解（主要剩新 PR 误从旧分支拉或误以 `main` 为 base）；P3-8「拿不到原文」阻塞已解除，风险转为 **「`Pdm` 未按期完成 5 子项签署或把已闭环代码误写为风险接受」**。`Pmo` 于 `D1 18:00` 更新台账时同步校准，并新增下面 4 条：

| 新风险编号 | 风险与概率/影响 | 已核实的触发信号 / 事实依据 | 预防与缓解措施 | 应急兜底方案 | 风险 Owner |
|---|---|---|---|---|---|
| `NR-01` | **B-04 Swagger 注解改动触发 `web/` 契约 diff 门禁，与「不改 `web/`」红线正面冲突**（概率 H / 影响 H） | 已实测：`web/src/api/openapi.json` 119 个操作含 `description` 且 `POST /conversations/{c}/messages` 文案直接来自 `chat.go`；`ci.yml` `web` job 跑 `npm run gen:api` 后 `git diff --exit-code -- src/api/openapi.json src/api/schema.d.ts`；PR #21 `43942b5` 已实际回退过 3 处文案 | D1 提出（本材料已预警），按 `KD-08` 在 `D2 12:00` 前拍定路线（优先评估不改 `@Description` 落点文档的路线 2，或实测零 `web` diff 的注解改法路线 3）；路线 1 若走必须 §7.5 CR + owner 明确批准且白名单严格限两个生成文件 | 若 D4 评审后仍按旧理解改 `chat.go` 导致 `web` job 红，立即按既定路线 revert 该注解改动或执行已批 CR 生成物同步，**严禁手改 `web/src/api` 伪造零 diff，也严禁把 `web` 移出必需检查** | `Arc` + `Pdm`（owner 参与破边界审批） |
| `NR-02` | **`E-03` 评审后编码窗口过窄导致 D4 封板顺延，连锁挤压 `B-01`/`B-04`**（概率 M / 影响 H） | `E-03` 主体 `1.3 Be` 代码尚未写，`internal/mockllm` 未改；评审 `D2 16:00` 出结论到 `D4 12:00` 合入仅约 1.5 个工作日；`B-01` 前置含 `E-03`，`B-04` 前置含 `E-03` | ① 评审稿 `D2 12:00` 提前发 `Arc`/`Qa` 预读，会上只裁决分歧点；② `Arc` `16:00` 前一次性给明确书面裁决，未决小字段给默认裁决而非「会后再议」；③ 后端 B 在 `D2 16:00–D4 12:00` 主焦点只放 `E-03` 一张 `In Progress`（第二张 WIP 额度仅留给已在跑 CI 的 `E-03` 子 PR），其他纸面校准在评审前完成 | 若 `D3 12:00` 代码主体进度仍明显落后（如向量/rerank 未单测绿），`Pmo` 当天拉 `Arc`+后端 B+后端 A 评估：后端 A 在完成 `E-02` 后支援 `E-03` 独立模式单测编写（代码归属清晰分工 PR），保 `D4 12:00` 主链路能力优先、严禁砍故障模式测试 | 后端 B（执行）+ `Pmo`（进度监控与协调） |
| `NR-03` | **M0 L2 环境依赖外部机器/凭据/既有业务方许可，无法由团队 Agent 自闭环**（概率 H / 影响 H） | QA 既有 `E-01` 报告 `0/8` 正式签署；云机 `47.108.65.68` 80/443 有 `Rick file cabinet` 且无 SSH 凭据；沙箱无 Docker daemon；Ops 离线包未在共享目标机拉起 | D1 力争 `11:15`（最迟 `18:00`）拍板 `KD-06` 主备落点并指定具体供机人；优先争取已被 NB-4 实证的 Docker 工作站或干净专用工作站（不碰 `Rick file cabinet`）；锁定机器授权最迟到位时点 `D2 10:00` 前，给 `Ops` 留 2h 自测到 `12:00` 交环境 | ① `D2 12:00` 未交环境：`Pmo` 于 `12:30` 前标黄升级 owner 并要求 `Ops` 给出不晚于 `D2 14:00` 的恢复时点；② 仍未恢复：L1 CI 开发照常推进，但 **M0 ⑤ 如实判「未通过」、不宣布 M0 完成**，所有容器级演练顺延时间由 `Pmo` 当天按 §7.5 评估对 `D8`/`D9` 的影响并上报 | `Ops`（交付）+ 用户/`Rick-C173`（机器与权限供给）；`Pmo`（升级跟踪） |
| `NR-04` | **多 Agent/角色共用同一 GitHub token 导致作者身份相同、无法合法 Approve 与追溯**（概率 H / 影响 H） | 此前 PR #15 已实测作者与 `gh` 均为 `Rick-C173` 不能 self-approve；后端 A/B 与 QA 的 GitHub 账号映射至今未回填；本次 `GH_TOKEN` 若被多个执行者共用推 PR，GitHub 会视所有 PR 作者为同一账号 | `D1 11:30` 认领表核实后端 A/B 是否共用 token；按 `KD-07` 指定至少一名**非作者人类 GitHub reviewer** 专门负责 Approve，并在 `ruleset` 要求 `required_approving_review_count ≥ 1`；PR 模板勾选记录内部审查报告对应 commit SHA | 若某 PR 发现 Approve 人与推送/作者账号实为同一 GitHub 身份（GitHub 不允许或规则误放行），该 Approve **无效**，必须改由另一独立非作者人类账号 Approve 后再合入；绝不靠关闭分支保护绕过 | `Rick-C173`（账号与权限）+ `Arc`（审查规则）+ `Pmo`（核对） |

---

# 第四部分：会议纪要与行动项模板

## 4.1 标准空白模板（可整段复制另存为独立纪要文件）

> 使用说明：下方 `markdown` 代码块内是可独立成文的正式纪要模板（可复制为 `docs/iteration/round-1-d1-minutes-2026-12-28.md` 或按团队约定位置存放）。所有 `<...>` 字段必须据实填写；**未确认/未签署的项写 `待签署`/`待补`，绝不预编结论**。

```markdown
# Woodpecker R1 D1 迭代启动会纪要（M0 启动）

- **会议 / 确认窗口名称**：Woodpecker 第一轮迭代启动会（M0 启动）
- **确认方式**：□ 线上/线下会议  □ 本地异步书面确认（无真实会议环境）
- **时间窗**：D1（2026-12-28，周一）10:00–11:30（Asia/Shanghai）；实际起止：<HH:mm–HH:mm>；纪要归档时间：<YYYY-MM-DD HH:mm>
- **主持 / 记录（纪要人）**：Pmo（<姓名或 GitHub 账号>）
- **计划基线文件**：docs/iteration/round-1-iteration-plan.md（commit/PR 链接：<sha 或 PR URL>）
- **代码基线锚点**：origin/dev = <完整 SHA>；origin/main = <完整 SHA>（与 dev 同 tree / 差异说明：<...>）；原始历史 DEV0=748218c（仅留痕）
- **看板 / Milestone / 私有文档 / 日历 URL**：Milestone R1 = <真实 URL 或 未创建/待补>；看板 = <真实 URL 或本地文件路径>；私有 P3-8 决策表受限位置编号 = <私有位置编号（不写公开可直链 token）>；日历邀请 = <ID 或 待补（无日历系统）>

## 1. 出席 / 确认人员与角色（逐角色本人填写；缺席角色注明未确认项与补确认时限）

- Pmo（项目经理）：<姓名 / GitHub 账号 / 出席或确认时间>
- Pdm（产品经理）：<...>
- Arc（系统架构师）：<...>
- 后端开发工程师 A（流 A，独立 1 人）：<姓名 / GitHub 登录名；是否与 B 共用 token：是/否>
- 后端开发工程师 B（流 B，Agent「后端开发工程师 B」，独立 1 人）：<标识 / GitHub 登录名；是否与 A 共用 token：是/否>
- Qa（测试负责人）：<姓名 / GitHub 账号>
- Ops（运维负责人）：<姓名 / GitHub 账号>
- Alg：默认 0（不参与，不到场）（若变更须写明：...）
- 团队代码审查角色 woodpecker 代表：<代表标识 / 确认方式>（注：与外部同名 GitHub 账号 id 1109082 区分）
- 仓库 owner / maintainer（涉权限议题）：Rick-C173 / <出席、在线授权或指定窗口说明>

## 2. 分时间盒议程结论与异议记录

| 议程时间盒 | 议题 | 形成结论（写清数字、选项、任务 ID 与 SHA） | 异议（无则写「无」）与提出人 | 裁决人确认（姓名/账号） |
|---|---|---|---|---|
| 10:00–10:08（8 min） | 当前基线确认（origin/dev、main/dev 同树与同步路径、PR #15 已合、计划已入 dev、三条防混淆口径） | <...> | <...> | <Arc / owner> |
| 10:08–10:23（15 min） | 范围红线、今日目标与明确不做的事（Must 20、Q-02 属性、v0.2.0-rc.1、五条红线） | <...> | <...> | <Pdm + Arc> |
| 10:23–10:48（25 min） | D1–D2 认领重排与实际到岗人力（FTE、WIP、A/B token 映射、Ops 重点窗口） | <...> | <...> | <Pmo 记录 + 各角色本人确认> |
| 10:48–11:15（27 min） | 关键决策快拍（见下方 KD 签署表） | <详见 KD 表勾选> | <...> | <各 KD 签署人> |
| 11:15–11:25（10 min） | NB-4 R-01～R-09 跟踪 Owner/到期日与新风险 NR-01～NR-04 入册 | <...> | <...> | <Ops / Arc / Qa 确认> |
| 11:25–11:30（5 min） | 行动项逐条复述与归档确认 | <归档路径/PR 链接> | <...> | <Pmo> |

## 3. 实际到岗人力确认（同步抄入认领表）

- Be：实际 <n> 人（基准 2），后端 A FTE=<...>、后端 B FTE=<...>；合计 <...> FTE。
- Qa：实际 <n> 人，FTE=<...（基准 1.0）>；Ops：FTE=<...（基准 ≥0.6；重点窗口 D1–D3、D5–D6、D9、D11–D13 可投入时段：...）>。
- Pdm / Arc / Pmo FTE：<... / ... / ...（基准各 ≥0.4）>；Alg：<0（默认）/ 其他（须书面说明）>。
- 若任何角色低于基准：对应 §2.3 预案选择及签署人 = <无偏离 / 具体预案（非 Be 偏离按 §2.3 第 2 条等执行）>。

## 4. 决策签署表（每项必须勾选明确选项；未当场拍板的必须转入行动项表给唯一负责人和最迟时点）

| 决策编号 | 议题 | 现场勾选结论（把 □ 改为 ☑ 或写明选项文字） | 附加条件 / 约束 | 决策人确认（姓名/账号+确认方式） |
|---|---|---|---|---|
| KD-01 | dev 日常 PR 合并方式与 main merge commit 回流/树等价口径 | <...> | <...> | <Arc + owner> |
| KD-02 | bundle/woodpecker-dev.bundle 处置（untrack 并在 .gitignore 忽略 *.bundle，或白名单） | <...> | <...> | <owner + Arc> |
| KD-03 | Q-02 属性（条件 Should / 硬门禁 / 本轮延期）与 manifest v1.1 签发授权 | <...> | <...> | <Pdm> |
| KD-04 | E-02 PG skip 守门口径（swag init + 带 -tags=integration 的 go list 预筛方案） | <...> | <...> | <Qa + Arc> |
| KD-05 | 任务追踪载体（建 GitHub Milestone/Issues vs 签认本地 Markdown 看板+PR） | <...> | <...> | <Pdm + Arc + Qa + Pmo> |
| KD-06 | E-01 L2 主用/备用路线与机器/SSH/业务方许可安排 | <...> | <...> | <owner/用户 + Ops + Qa + Arc> |
| KD-07 | 非作者人类 reviewer、外部 woodpecker 隔离核查与 ruleset admin 窗口 | <...> | <...> | <owner + Arc + Ops> |
| KD-08 | B-04 Swagger 注解 vs web gen:api 门禁冲突处理路线（路线 1/2/3） | <...> | <...> | <Arc + Pdm（路线 1 另须 owner）> |
| KD-09 | NB-4 R-06/R-07 是否并入 G-04 同一 ci.yml PR（必需 job 名不变） | <...> | <...> | <Arc + Ops> |
| KD-10 | P3-8 已代码闭环条目的三选一口径（防把已修复写成风险接受） | <...> | <...> | <Pdm + Arc + Pmo> |

## 5. 行动项（Action Items）主表

| Action ID | 类型 | 行动描述与可验收完成标准（必须可检查） | 关联任务/风险/决策 ID | 唯一跟踪负责人（姓名+GitHub 账号） | 协作 / 输入提供方 | 截止时间（YYYY-MM-DD HH:mm） | 验收人 / 确认方式 | 逾期升级对象 | 状态 | 证据链接 / PR / run / 文件位置 | 关闭确认（验收人+日期） |
|---|---|---|---|---|---|---|---|---|---|---|---|
| ACT-D1-<NN> | <交付物 / 决策落地 / 权限解锁 / 外部依赖 / 风险处置 / 文档回填> | <...> | <G-01 / R-06 / KD-06 ...> | <一人；双人裁决事项在此填唯一落字人，共同签署人写右列> | <角色或姓名/账号；外部权限提供方> | <精确到分钟> | <姓名/角色> | <Pmo / Arc / Pdm / owner> | <Open> | <交付后填真实链接，不预填> | <Done 时必填> |

### 行动项填写与流转纪律（不得删改）

1. **唯一负责人**：每行「唯一跟踪负责人」只能是一个人/独立执行 Agent 的实名+账号（不能写「后端组」「相关同事」）。两人共同裁决的条款（如 KD-04），指定其中一人为唯一落字与跟踪负责人，另一人姓名写进「共同签署」备注并由两人分别确认。
2. **可验收完成标准**：必须写清交付物位置、命令输出、PR/run 链接或签字表字段，不接受「跟进一下」「差不多好了」；进入 `Done` 必须由验收人确认并填写证据链接。
3. **时间精确到分钟**：统一写公历 `YYYY-MM-DD HH:mm`（Asia/Shanghai）并标注对应 `D#`；未决项也有明确截止，不允许无限期 `Open`。
4. **状态枚举**：只用 `Open`（已认领未开始）/ `In Progress`（执行中）/ `Blocked`（写明被谁/什么卡住与解除条件）/ `Done`（验收人已确认关闭）；`11:30` 归档前的预填草稿写 `预填待本人确认`，本人确认后改为 `Open`。
5. **逾期升级**：跨日未关闭的 P0/P1 相关行动项在次日站会第一项点名；普通逾期由 `Pmo` 在到期后 30 分钟内联系负责人，仍无恢复时间则按表中「逾期升级对象」升级。

## 6. 未决项与升级清单（如已在上表完整跟踪，可在此汇总置顶最紧急的 ≤5 项）

| 未决项编号 | 问题描述与卡在哪 | 唯一负责人 | 需要谁提供输入/权限 | 截止时间（公历+时刻） | 逾期升级对象 | 当前状态 |
|---|---|---|---|---|---|---|
| OPEN-D1-<NN> | <...> | <...> | <...> | <...> | <...> | <Open / Blocked> |

## 7. M0 退出条件快照（11:30 为启动时点快照；D2 18:00 更新正式勾选）

- [ ] ① 启动会纪要与任务认领表已发布（位置：<...>）——11:30 勾选目标
- [ ] ② PR #15 去向闭环（已合 main，73d89f2 同祖先）且 origin/dev 与 origin/main 同步路径明确并记录 D2 新基线 SHA（SHA：<D2 回填>），全新 clone go build / go test 退出 0
- [ ] ③ 所有开发分支确认从最新 origin/dev 切出（公告/抽查证据：<...>）
- [ ] ④ bundle 处置 PR 已提交或合入（PR 链接：<...>）
- [ ] ⑤ 测试环境通过 Qa 独立验收 ENV-01～ENV-08（readyz 200、无公网暴露 DB/Redis/mock/metrics、XFF 不绕过等；报告位置：<...>）
- [ ] ⑥ P3-8 5 子项结论 100% 签署零待定（私有表受限位置编号：<...>，公网 5 列脱敏索引位置：<...>）
- [ ] ⑦ 真实模型质量门槛属性与版本名确认（G-03 / §11.4 A 签署位置：<...>）

## 8. 签署栏（本人亲自填写姓名/账号 + 日期时间，禁止代签）

- 产品经理（Pdm）：<待签署>
- 系统架构师（Arc）：<待签署>
- 测试负责人（Qa）：<待签署>
- 后端代表 A：<待签署>；后端 B：<待签署>
- 运维负责人（Ops）：<待签署>
- 仓库 owner / 项目发起人（涉 ruleset/bundle/web 边界/降级或外部权限承诺时必签）：<待签署>
- 项目经理（Pmo）：<待签署>
```

## 4.2 预填式 D1 纪要底稿（供 `2026-12-28` 直接勾选，Pre-baked）

> **诚实声明**：本节是基于 2026-12-27 已核实事实预填的**底稿，不是已经召开会议的记录**。除「已拍板指令」「已合入代码/PR」「API/git 实测数据」外，所有出席、认领确认与决策勾选在本人填写前均保持「待确认/待签署」。  
> **使用方法**：`D1 10:00–11:30` 在现场会议或异步确认中直接修改本节勾选与数字；`11:30` 由 `Pmo` 将定稿另存为 `docs/iteration/round-1-d1-minutes-2026-12-28.md`（或按团队约定路径提交 PR/直接入 `dev` 需权限合规，遵循分支规则走 PR）并在看板与本文件记录真实路径。归档前不得声称纪要已正式发布。

### 4.2.1 已核实客观事实（预填继承区；有异议须附 commit/命令证据）

| 项目 | 预填事实（截至 2026-12-27 实测） | 证据位置 |
|---|---|---|
| 迭代日历与周期 | `2026-12-28`～`2027-01-15` 共 14 个有效工作日（仅扣周末与 `2027-01-01`）；公司是否另有放假安排 **待 `D1 12:00` 前核对公告** | 计划 §3.1；放假核对 Action `ACT-D1-06` |
| 当前代码基线 | `origin/dev = e22a835128a013e619f1941e8f209d134e312d7b`；`origin/main = 5792e28dad9c90e485a0cefe8ed05ea0ef1a67db`；两者 tree 均为 `d071a8ed4c2ae821a95c2a74afe6cce4fcbc0f56`（`git diff` 为空）。`origin/main` 比 `origin/dev` 多 PR #32 合并提交；`73d89f2` 为两者共同祖先 | `git rev-parse`、`git merge-base`、GitHub API 实测 |
| 已合入关键 PR | PR #15（评审修复）已合 `main`；PR #16（R1 计划与 22 份文档归档）已合 `dev`；PR #17/#18/#19/#20/#21/#22～#28/#29/#31 均已合入（#30 为被替代后关闭未合，内容经 #31 入 `dev`）；PR #32 合 `dev` 到 `main`。当前 open PR 数 = **0**（本材料 PR 创建前） | GitHub Pulls API（state=all，1～32 逐条核对）与 `git log --graph` |
| 迁移冻结集校准 | `schema.up.sql` 与 `0001`–`0005` SHA-256 与原护栏 §1.1 完全一致；`schema_0006_source_url_and_auth_source.up.sql`（SHA `adf7642a…cff5d`）已合入并纳入只增不改，冻结集共 7 个文件；**新迁移从 `schema_0007_` 起** | 本 PR 已最小校准计划 §0.2/§1.3/§4/§6.1 与护栏 §1（两处护栏副本同步且 `sha256sum -c` 7/7 OK） |
| CI 与 ruleset 现状 | `ci.yml` 6 job 在 `main@5792e28` push（run `52080673046`）与 `dev@e22a835` PR（run `52080186539`）均 6/6 success；`ci.yml` push 仅 `[main]`、无 `workflow_dispatch`/`postgres-rewrite`/`api-e2e`/skip 守门；`e2e smoke` 仍有 9 个前端基线失败。Rulesets：`27912683`（`~ALL` 禁删/禁强推 active）、`28133694 protect-main`（仅 main，approve=0、无必需检查）；无 `protect-dev` | 本文件 §1.1 B 表给出的 run URL 与 ruleset API 实测 JSON |
| P3-8 提取状态 | `COMPLETED`：5 个子项，公网编号 `SEC-R1-P38-01`～`05`；私有 ACL 文件 SHA-256 `f0d9c5a0032f33d6119ef5ca0f14bc06863400a28b86b3e761e8b9bd99b9bd20`（受限路径见 §1.1 B 表）。**产品三选一结论尚未签署** | [r1-p3-8-extraction-status.md](./r1-p3-8-extraction-status.md) |
| 人力已拍板部分 | 后端 2 人独立执行（后端 A 原执行者 + 后端 B 新建 Agent「后端开发工程师 B」，2.0 FTE / 28.0 Be 人日），§2.3 单人缺口解除；`Alg = 0`（默认）。实名/GitHub login 映射与非 Be FTE **待本人 D1 填** | 用户拍板指令 + [round-1-staffing-confirmation.md](./round-1-staffing-confirmation.md)（分工参考，历史快照口径以本表为准） |
| 整卡进度基线 | Must 整卡 `Done` = **`0/20`**；NB-4 签核为「NB-4 AC 14/14 通过」，**不计入** R1 `AC-01`–`AC-12` 配额（`tests/apie2e` 未建，12 场景文档 12/12 Not Run） | NB-4 矩阵 AC-01 备注与 QA 签核口径；§6.1 DoD |
| 基线可构建性 | 在 `origin/dev`（`e22a835`）干净导出副本实测 `go build ./...` 退出 0、`go test -count=1 ./...` 退出 0 | 本 PM 沙箱实测（Go 1.27.0） |

### 4.2.2 出席与认领确认工作区（现场填写）

- **出席 / 确认记录**：
  - `Pmo`：`<姓名/账号>`，`<确认时间>`；`Pdm`：`<待填>`；`Arc`：`<待填>`；后端 A：`<姓名/GitHub login>`；后端 B：`<标识/GitHub login>`；`Qa`：`<姓名/账号>`；`Ops`：`<姓名/账号>`；团队审查 `woodpecker` 代表：`<标识>`；`Rick-C173`（涉权限议题）：`<出席/授权状态>`；`Alg`：`0（默认不到场）`。
- **FTE 与账号映射确认**：`Qa` 人数/FTE=`<>`；`Ops` FTE=`<>`（是否 ≥0.6：`<>`；重点窗口可投入承诺：`<>`）；`Pdm`/`Arc`/`Pmo` FTE=`<>`；后端 A/B 是否共用 GitHub token=`<是/否>`。
- **本人认领确认勾选**（对 §2.4 B 重排认领表逐行确认后在此登记）：
  - [ ] `Pmo` 已认领（确认人/时间：`<...>`）
  - [ ] `Pdm` 已认领（确认人/时间：`<...>`）
  - [ ] `Arc` 已认领（确认人/时间：`<...>`，含护栏 `schema_0007` 校准审查意见）
  - [ ] 后端 A 已认领（确认人/时间：`<...>`，含是否承接 `E-01` 联调实操分工 `<同意/不同意>`）
  - [ ] 后端 B 已认领（确认人/时间：`<...>`）
  - [ ] `Qa` 已认领（确认人/时间：`<...>`）
  - [ ] `Ops` 已认领（确认人/时间：`<...>`）
  - [ ] `woodpecker` 审查方式说明已认领（确认人/时间：`<...>`）

### 4.2.3 `KD-01`～`KD-10` 现场勾选区（初始全部未勾选，禁止代勾）

| 决策编号 | 勾选栏（现场把对应项 `□` 改为 `☑` 或注明选项） | 决策人签名 / 确认时间 | 备注 / 转 Action ID（若未当场拍板） |
|---|---|---|---|
| `KD-01` | `dev` PR：□ squash □ merge commit；`main` merge commit：□ 回流同步 PR 到 `dev` □ `Arc` 签认树等价满足 M0 ② | `<待签署>` | `<...>` |
| `KD-02` | □ 普通 untrack `bundle/woodpecker-dev.bundle` + `.gitignore *.bundle`（先确认私有备份/无需分发） □ owner+Arc 批准白名单保留（理由：`<...>`） | `<待签署>` | `<...>` |
| `KD-03` | `Q-02`：□ 条件 Should □ 硬门禁（须走 §7.5 与预算确认） □ 本轮延期；manifest v1.1 重签：□ 授权按当前基线签发 | `<待签署>` | `<...>` |
| `KD-04` | □ 推荐组合（`postgres` job 先 `swag init` + 脚本用 `go list -tags=integration` 预筛无测试包，白名单仅 `TestSQLiteSchemaCoversModels`） □ 其他：`<Arc/Qa 写明>` | `<待签署（须 Qa + Arc 双方）>` | `<...>` |
| `KD-05` | □ 选项 A（授权建 Milestone `R1` 与 Must Issue 并回填真实 URL） □ 选项 B（签认本地 Markdown 看板+PR 锚点满足本轮看板追踪并书面明确口径） | `<待签署>` | `<...>` |
| `KD-06` | 主用：□ 复用/授权已验证 Docker 工作站 □ 另一专用 Docker 工作站 `<写明归属>` □ 云机（条件受限）；备用：`<云机 47.108.65.68 条件性备用 / 其他>`；安全红线确认：□ | `<待签署>` | `<...>` |
| `KD-07` | 非作者人类 reviewer GitHub login = `<...>`；外部 `woodpecker`（id `1109082`）不在协作者/bypass 已核查：□ 确认；ruleset admin 窗口：`D3 <时间>` / `D4 <时间>` | `<待签署>` | `<...>` |
| `KD-08` | `B-04` 契约路线：□ 路线 1（仅两生成文件 CR+owner 特批） □ 路线 2（状态机落 `docs/api` 手册，澄清注解口径） □ 路线 3（实测零 `web` diff 注解改法，须 D3 证据） | `<待签署>` | `<...>` |
| `KD-09` | NB-4 R-06/R-07：□ 并入 `G-04` 同一 `ci.yml` PR（挂现有 job 步骤或原 job 包列表，不加必需 context 名，无 continue-on-error） □ 分开 PR（时点：`<...>`） | `<待签署>` | `<...>` |
| `KD-10` | P3-8 已代码闭环条目：□ 选「① R1 修复」并备注「代码已由 PR #15/#21 提前闭环、R1 仅补断言零净增人日」（不写成接受线上漏洞） □ 私有区共同确认其他统一备注格式：`<...>` | `<待签署>` | `<...>` |

### 4.2.4 预填行动项清单（`ACT-D1-01`～`ACT-D1-32`；按截止时间排序，本人认领确认后生效）

> 下表在 `11:30` 纪要中作为**预置底稿**直接继承：各角色在会上核对「是否接受本人为唯一跟踪负责人」，确认后把状态列从 `预填待本人确认` 改为 `Open` 并补上自己的姓名/GitHub 账号；未接受某条的当场在「负责人调整」备注写明双方同意的交接人。**有共同签署要求的事项在「协作/输入方」列显式标出，落字与跟踪只由「唯一负责人」一人承担。**

| Action ID | 类型 | 行动描述与完成判据 | 关联 ID | 唯一跟踪负责人（角色；姓名/账号待本人确认） | 协作 / 输入提供方（含共同签署人） | 截止时间（Asia/Shanghai） | 验收人 | 逾期升级对象 | 初始状态 |
|---|---|---|---|---|---|---|---|---|---|
| `ACT-D1-01` | 交付物 | 发布预读包（本 kickoff pack + 一页投屏提纲 + §2 认领表的真实可读链接；若本材料 PR 未合入则如实附 PR 链接标预览版） | G-03/计划 §10.1 | `Pmo`（`<姓名/账号>`） | — | `2026-12-28 09:30`（D1） | `Pdm`、`Arc` | 用户 / `Pdm` | 预填待本人确认 |
| `ACT-D1-02` | 安全交接 | 通过私有渠道将 P3-8 私有 ACL 文件路径与预期 SHA 发给 `Pdm` 和 `Qa` 负责人（不发公网，留发送记录） | G-02/P3-8 | `Pmo`（`<姓名/账号>`） | `Arc`（提供已提取文件确认未变） | `2026-12-28 10:00`（D1） | `Arc`（核合规） | `Arc` | 预填待本人确认 |
| `ACT-D1-03` | 安全交接 | 在私有渠道回执「已读取私有 P3-8 文件且 sha256sum 等于 `f0d9c5a0…bd20`」 | G-03/P3-8 | `Pdm`（`<姓名/账号>`） | 输入：私有 ACL 文件 | `2026-12-28 10:00`（D1） | `Pmo`（只记回执事实） | `Pmo` → `Arc` | 预填待本人确认 |
| `ACT-D1-04` | 安全交接 | 在私有渠道回执「已读取私有 P3-8 文件且 sha256sum 一致」 | G-03/P3-8 | `Qa` 负责人（`<姓名/账号>`） | 输入：私有 ACL 文件 | `2026-12-28 10:00`（D1） | `Pmo`（只记回执事实） | `Pmo` → `Arc` | 预填待本人确认 |
| `ACT-D1-05` | 会议归档 | 输出归档版 D1 纪要与认领表（含出席、FTE、认领签字、KD 勾选、本行动项状态更新为 `Open` 或调整说明），给出真实仓库路径/PR 链接 | 计划 §10.1/M0 ① | `Pmo`（`<姓名/账号>`） | 各角色本人（会上确认） | `2026-12-28 11:30`（D1） | `Pdm`、`Arc` | `Pdm` / 用户 | 预填待本人确认 |
| `ACT-D1-06` | 日历核对 | 核对公司元旦放假安排并发布「无额外放假、原 `D#` 日历不变」或正式 `D#` 平移表 | 计划 §2.3-4 | `Pmo`（`<姓名/账号>`） | 各角色（公司放假通知输入） | `2026-12-28 12:00`（D1） | `Pdm` | `Pdm` | 预填待本人确认 |
| `ACT-D1-07` | 技术复核 | 在私有 ACL 文件补注 5 个 P3-8 子项在 **PR #21 后当前基线**的代码闭环状态变化（仅在私有文件写细节；公网不写） | G-02/KD-10 | `Arc`（`<姓名/账号>`） | — | `2026-12-28 15:30`（D1） | `Pdm`（私有核对收到） | `Rick-C173` / 项目发起人 | 预填待本人确认 |
| `ACT-D1-08` | 流程交付 | 提交团队审查协作方式说明（报告绑定 commit SHA、blocker/nit 分级、首轮 ≤4h SLA、超时后备人类 reviewer 与 GitHub Approve 衔接方式） | 计划 §7.3 | `woodpecker` 代表（`<标识>`） | `Arc`（后备 reviewer 规则确认）、`Ops`（账号核实输入） | `2026-12-28 16:00`（D1） | `Pmo`、`Arc` | `Arc` | 预填待本人确认 |
| `ACT-D1-09` | 质量门禁 | 提交 `E-02` skip 守门 `-json` 样本分析与实现方案（含 `swagger.json` 缺失 skip 实测与无测试包统计，覆盖 `KD-04` 输入） | E-02/KD-04 | 后端 A（`<姓名/账号>`） | — | `2026-12-28 17:00`（D1） | `Qa` 负责人、`Arc` | `Pmo` | 预填待本人确认 |
| `ACT-D1-10` | 文档校准 | 完成《R1 测试策略与验收追踪表 v1》当前基线复核注记（`_test` 已合入、`AUTH_007` 运行时常量修正与 Swagger 文案差异、NB-4 AC 与 R1 AC 区分） | Qa 前置/E-04 | `Qa` 负责人（`<姓名/账号>`） | — | `2026-12-28 17:00`（D1） | `Arc`（风险覆盖）、`Pmo`（记录） | `Pmo` | 预填待本人确认 |
| `ACT-D1-11` | 安全决策 | 主持 P3-8 专题会（`16:00–16:30`）并将 `SEC-R1-P38-01`～`05` 逐条三选一结论落入私有 ACL 底表（含置换对象/补偿到期/R2 负责人或闭环说明，公网仅同步 5 列脱敏字段） | G-03/KD-10 | `Pdm`（`<姓名/账号>`） | `Arc`（技术事实）、`Qa` 负责人（可测性）、`Pmo`（记录人日/置换账） | `2026-12-28 17:00`（D1，会后整理完成） | `Arc`（风险知情）、`Pmo`（格式/置换程序） | `Rick-C173` / 项目发起人 | 预填待本人确认 |
| `ACT-D1-12` | 人力核对 | 收齐全部角色姓名/GitHub login 映射（含后端 A/B 是否共用 token 结论）并回填认领表归档版（FTE 须已于 11:30 收齐） | KD-07/NR-04 | `Pmo`（`<姓名/账号>`） | 各角色本人（本人信息提供） | `2026-12-28 18:00`（D1） | `Pdm`、`Arc` | `Rick-C173` | 预填待本人确认 |
| `ACT-D1-13` | 权限解锁 | 指定至少 1 名**非作者人类 GitHub reviewer**、核查外部 `woodpecker`（id `1109082`）不在协作者/bypass 名单、确认 `D3`/`D4` ruleset admin 窗口具体执行时间 | KD-07/RK-03 | `Rick-C173`（owner） | `Ops`（API 核查执行）、`Arc`（后备 reviewer 指定建议） | `2026-12-28 18:00`（D1） | `Pmo`（记录）、`Arc`（规则核对） | 用户 / 项目发起人 | 预填待本人确认 |
| `ACT-D1-14` | 外部依赖 | 落实 `E-01` 主/备 L2 选定（力争 11:15）并锁定目标 Docker 机器、SSH/密钥授权与（若涉云机）既有业务方许可的具体到位时刻（不晚于 `D2 10:00` 前可部署） | KD-06/M0 ⑤ | `Ops`（`<姓名/账号>`） | 用户 / `Rick-C173`（机器与凭据供给）、目标机/`Rick file cabinet` 负责人 | `2026-12-28 18:00`（D1） | `Qa` 负责人（可验收性）、`Arc`（安全） | 用户 / `Rick-C173` | 预填待本人确认 |
| `ACT-D1-15` | 工程交付 | 提交从最新 `origin/dev` 重基的 `G-04` **Draft PR**（`dev` push、`workflow_dispatch`、`postgres-rewrite`、`e2e.yml` `paths` 收敛；按 `KD-09` 含 R-06/R-07）并跑出首轮 CI；同时交 ruleset 现状包（含 admin 导出 classic 保护说明） | G-04/R-03(NB-4)/R-06/R-07 | `Ops`（`<姓名/账号>`） | 后端 A（0.5 Be YAML 支持）、`Arc`（拓扑审） | `2026-12-28 18:00`（D1） | `Arc`、`woodpecker`（首轮审查 SLA） | `Pmo` → `Arc` | 预填待本人确认 |
| `ACT-D1-16` | 工程交付 | 提交按当前基线修订的 `E-03` 接口草案（对齐 QA 用例表、护栏 §5 与 prompt ring buffer 断言需求）供 D2 评审 | E-03 | 后端 B（`<标识/账号>`） | `Qa`（核对可断言性） | `2026-12-28 18:00`（D1） | `Qa` 负责人、`Arc` | `Pmo` | 预填待本人确认 |
| `ACT-D1-17` | 方案更新 | 提交 `B-03` PG 测量执行计划当前基线更新要点（标注旧 `postgres` 红灯已转绿 run URL、PR #21 模糊支变更后需重测整数下限与 CI `-count=3` 取数路径） | B-03 | 后端 A（`<姓名/账号>`） | `Qa`（指标复核口径） | `2026-12-28 18:00`（D1） | `Arc`（技术方案） | `Pmo` | 预填待本人确认 |
| `ACT-D1-18` | 台账维护 | 更新《基线锁定记录》当前基线注记（`e22a835`/`5792e28` 同树、剩余 `bundle`）与风险台账（RK 刷新、NB-4 R-01～R-09 入跟踪、新增 NR-01～NR-04） | G-01/PMO | `Pmo`（`<姓名/账号>`） | `Ops`、`Qa`（R-01～R-09 Owner 确认） | `2026-12-28 18:00`（D1） | `Pdm`、`Arc` | `Pdm` | 预填待本人确认 |
| `ACT-D1-19` | 环境交付 | 在选定目标机完成 `E-01` 隔离环境自测就绪、提交 `deploy/test/` PR（已重基当前 `origin/dev`）并交付私有《环境交接卡》（不含明文密钥入公网） | E-01/M0 ⑤ | `Ops`（`<姓名/账号>`） | 后端 A（测试库联调支持）、`Rick-C173`（PR 合并权限如需） | `2026-12-29 12:00`（D2） | `Qa` 负责人（接收与实测） | `Pmo`（`12:30` 内标黄）→ `Rick-C173`/用户 | 预填待本人确认 |
| `ACT-D1-20` | 现状核对 | 提交按当前 `origin/dev` 刷新的《SSE 与越界引用现状核对表》（行号、PR #21 七项改动、`chat_ask.go:652,662` 二次越界现状、进程内互斥边界） | B-04 | 后端 B（`<标识/账号>`） | `Qa`（能否写断言核对） | `2026-12-29 12:00`（D2） | `Qa` 负责人、`Pdm`（收到决策输入） | `Pmo` | 预填待本人确认 |
| `ACT-D1-21` | 口径拍板落字 | 把 `KD-04` skip 守门口径形成书面双签结论并落字到 `E-02` 跟踪记录（白名单严格仅 `TestSQLiteSchemaCoversModels`） | E-02/KD-04 | `Arc`（`<姓名/账号>`，唯一落字人） | **`Qa` 负责人（共同签署人，必须确认）**；后端 A 提供实测样本 | `2026-12-29 12:00`（D2，最迟不超过 `2026-12-30 12:00`） | `Pmo`（核双签齐全） | `Pdm` | 预填待本人确认 |
| `ACT-D1-22` | 产品签署 | 正式签署《P3-8 决策与风险接受表》（5/5 零待定）与 G-03 §11.4 A（当前基线 SHA、人力花名册、Q-02 条件属性、`v0.2.0-rc.1`），公网发布 5 列脱敏索引（仅编号/结论类型/负责人/到期日/私有位置编号） | G-03/M0 ⑥⑦ | `Pdm`（`<姓名/账号>`） | `Arc`（技术风险知情签）、`Qa` 负责人（可测性签）、`Pmo`（脱敏与 §11.4 格式核对） | `2026-12-29 12:00`（D2，硬上限 `2026-12-29 18:00`） | `Arc`、`Qa` 负责人（共同签署）；`Pmo`（程序核验） | `Rick-C173` / 项目发起人（`12:00` 未签即预警） | 预填待本人确认 |
| `ACT-D1-23` | 用例复核 | 完成 `E-03` 故障验收用例表与 `E-04` 首批 12 场景清单的当前基线复核勾选（确认 `AC` 配额仍合计 28：E-04=12、B-01≥16，状态仍为 Not Run 不虚报） | E-03/E-04 | `Qa` 负责人（`<姓名/账号>`） | 后端 B（E-03 字段解释） | `2026-12-29 12:00`（D2） | `Arc` | `Pmo` | 预填待本人确认 |
| `ACT-D1-24` | 文档回填 | 在最新 `origin/dev` 复核并回填计划 §11.3「对齐后的迭代起始基线 SHA」（保留 D1 启动锚点 `e22a835` 记录）及纪要/认领表真实链接，走 PR 提交并附 PR 链接 | G-01/§11.3 | `Pmo`（`<姓名/账号>`） | 后端 A 或 `Ops`（全新 clone `go build`/`go test` 复验输出） | `2026-12-29 12:30`（D2） | `Pdm`、`Arc` | `Arc` | 预填待本人确认 |
| `ACT-D1-25` | 方案裁决 | 主持 `E-03` 接口正式评审（`15:30–16:00`）并在 `16:00` 前把明确书面裁决写入 `E-03` 跟踪记录/评审 PR 描述（后端 B 凭此立即启动编码） | E-03/G-02 | `Arc`（`<姓名/账号>`） | 后端 B（作者，必到）、`Qa`（必到） | `2026-12-29 16:00`（D2） | `Pmo`（时点核对）、后端 B（可编码性确认） | `Pmo` → `Pdm` | 预填待本人确认 |
| `ACT-D1-26` | 独立验收 | 在 L2 真实环境独立实测 `E-01` `ENV-01`～`ENV-08`（含非部署人 ≤20 min 干净重建计时、外部端口、伪造 XFF、强密钥、`_test` 库、metrics 白名单）并出具签署结论（8/8 过才签通过，未过项写责任人与恢复时间） | E-01/M0 ⑤ | `Qa` 负责人（`<姓名/账号>`） | `Ops`（部署与私有交接卡提供方，不得代 QA 执行验收）；`Arc`（安全抽查签署） | `2026-12-29 18:00`（D2） | `Pmo`（M0 门禁记录）、`Arc`（抽查） | `Pdm` + `Rick-C173`（M0 未过立即上报） | 预填待本人确认 |
| `ACT-D1-27` | 语料合规 | 批准并签发当前基线版语料 manifest v1.1（选 C1 则 32 文件/731 chunks/root `15466559…`；选 C2 须冻结显式 32 路径后签发 661 chunks/root `2dce3434…`），供 QA D3 核对 SHA | Q-02/KD-03 | `Pdm`（`<姓名/账号>`） | `Qa` 负责人（按 manifest 逐文件复核 SHA）、`Ops`（连通测试准备） | `2026-12-29 18:00`（D2） | `Qa` 负责人（可执行核验） | `Pmo`（影响 D3 Q-02 Go/No-Go 预警） | 预填待本人确认 |
| `ACT-D1-28` | 迁移输入 | 提交 `B-02` 历史夹具提取清单基线校准版（补 `schema_0006` 后 `applied_migrations` 终态断言说明、`0005`/`0006` 清洗关系、明确未在真 PG 执行的待验项） | B-02 | 后端 B（`<标识/账号>`） | `Arc`（夹具真实性审阅意见） | `2026-12-29 18:00`（D2） | `Arc`、`Qa` 负责人 | `Pmo` | 预填待本人确认 |
| `ACT-D1-29` | 私有备份 | 确认私有 `md/` 文档仓异地私有备份状态（备份工具已在 `ops-r1-d1-d2/md-backup/`；由 `md/` 持有人执行或提供已完成凭据），仅公开记录完成/未完成状态与受限位置编号，不碰明文 | 计划 §7.1/G-02 | `Ops`（`<姓名/账号>`，协调与验证记录） | **`md/` 持有人 / `Rick-C173`（必须本机执行备份与解密校验）** | `2026-12-29 18:00`（D2） | `Arc`（位置合规抽查） | `Rick-C173` | 预填待本人确认 |
| `ACT-D1-30` | 残留项输入 | 从 AC-14 复跑本地记录提取并落盘「11 项非阻塞歧义脱敏清单」及「19 面板中未出数 2 个面板的标题与 PromQL/指标名」，供 R-05/R-09 跟踪（不编造条目） | NB-4 R-05/R-09 | `Qa` 负责人（`<姓名/账号>`） | `Ops`（运行机记录/Grafana 访问配合） | `2026-12-29 18:00`（D2） | `Pmo`（核对条目数与字段完整） | `Arc` | 预填待本人确认 |
| `ACT-D1-31` | 里程碑门禁 | 组织 M0 七条退出条件逐项核验并收齐签署（M0 ①–⑦ 全勾才宣布 M0 完成；未过项标红并给恢复计划上报） | M0/计划 §3.2 | `Pmo`（`<姓名/账号>`） | `Pdm`、`Arc`、`Qa` 负责人、`Ops`（各自签署项） | `2026-12-29 18:00`（D2） | `Pdm`、`Arc`（里程碑签署） | 用户 / `Rick-C173` | 预填待本人确认 |
| `ACT-D1-32` | 硬前置闸门 | 主持 `Q-02` D3 硬前置 Go/No-Go 核验（连通/预算合规/语料 manifest/场景四项证据齐查）；若 Go 当场记录 `Alg` 引入或 `Arc` 承接 1.5 人日确认及 `S-01` 互斥结论；若 No-Go 登记 D4 延期签署责任 | Q-02/RK-08/S-01 | `Pdm`（`<姓名/账号>`） | `Ops`（连通与预算实测）、`Arc`（技术与 Alg 替代确认）、`Qa`（测试复核）、`Pmo`（记录与互斥登记） | `2026-12-30 18:00`（D3） | `Pmo`（程序与四项证据核对） | `Rick-C173`（仅外部供给卡点升级；未过按条件 Should 走延期不阻塞 Must） | 预填待本人确认 |

> **预填行动项与纪要 `Done` 的关系**：本材料 PR 合入 `dev` 只能关闭「PMO 预读包文件已提交/合入」这一文档动作本身；上表 32 条行动项**一条都不因写了文档就预先标 `Done`**，必须由各负责人实际交付并经对应验收人核验后逐条关闭。

## 4.3 常用只读核验命令速查（现场复核用；只读命令，不改远端）

> 注意：部分工作区的 `git config remote.origin.fetch` 只配置了 `main`（本次 PM 沙箱实测即如此），直接 `git fetch origin` 可能拉不到最新 `origin/dev`。用下方显式 refspec 抓取最稳妥。

```bash
# 1. 显式抓取 dev 与 main 最新远端引用并核对 SHA / tree 是否一致
git fetch --no-tags origin '+refs/heads/dev:refs/remotes/origin/dev' '+refs/heads/main:refs/remotes/origin/main'
git rev-parse origin/dev origin/main
git rev-parse origin/dev^{tree} origin/main^{tree}
git diff --stat origin/dev origin/main

# 2. 核验 PR #15 head 是否同时为 origin/main 与 origin/dev 祖先（预期两条都输出 exit=0）
git merge-base --is-ancestor 73d89f2f16cc7fd32dcaf3ea0b81f943f324b936 origin/main; echo "main ancestor exit=$?"
git merge-base --is-ancestor 73d89f2f16cc7fd32dcaf3ea0b81f943f324b936 origin/dev;  echo "dev ancestor exit=$?"

# 3. 开发新分支前自检：必须从最新 origin/dev 切出（merge-base 是 origin/dev，且包含 schema_0006）
git checkout -b feat/r1-<task>-<desc> origin/dev
git merge-base --is-ancestor origin/dev HEAD && echo "branch base OK"
test -f migrations/schema_0006_source_url_and_auth_source.up.sql && echo "baseline includes schema_0006"

# 4. PR 提交前自检：目标应为 dev，web/ 零 diff，未改动 7 个冻结 SQL（下方 sha256sum 校验须 7 行全 OK）
git diff --name-only origin/dev...HEAD -- web/    # 预期无输出（KD-08 路线 1 特批两生成文件时以 CR 范围为准核验）
python3 - <<'PY' | sha256sum -c -
import re
txt = open('docs/design/r1-guardrails.md', encoding='utf-8').read()
print(re.search(r'```text\nMIGRATION-FREEZE-SHA256-V1\n(.*?)```', txt, re.S).group(1).strip())
PY

# 5. 迁移序号与文件命名自检（不得有 0006 新文件重复序号、不得有 *.down.sql 或 CONCURRENTLY）
ls migrations/*.up.sql
go test -count=1 ./migrations

# 6. E-03 合入后的生产组合根依赖隔离自检（预期 grep 无输出；E-03 未合入前 grep 同样无输出）
go list -deps ./cmd/server | grep mockllm || echo "OK: cmd/server does not depend on internal/mockllm"
```

---

# 附录：可复现脚本与参考材料索引

## 附录 A：`C1 manifest v1.1`（当前基线实测版）可复现校验脚本

> 适用基线：`origin/dev = e22a835128a013e619f1941e8f209d134e312d7b`（与 `main@5792e28` 同树）。在仓库根目录用 `python3` 运行下方脚本，可校验 **32 个文件的当前字节 SHA-256、清单表块数合计（731）与 manifest root SHA-256**。  
> 关于块数的诚实说明：脚本中的每个 `chunks` 整数是本次在 `origin/dev` 干净导出副本用 Go 代码 `len(rag.Chunk(rag.ContentKind(path), string(content)))` 实跑得出的结果（Python 脚本直接核对文件 SHA 与清单总和/root 哈希；若要独立复算每个文件的 `rag.Chunk` 块数，请在 `/tmp` 下 `git archive origin/dev | tar -x -C <tmpdir>` 的干净导出目录里建一个临时 `cmd/chkchunks/main.go` 调用 `rag.Chunk` 打印 `len(...)` 运行后删除临时目录，不要在业务工作区遗留文件）。

```python
import hashlib, pathlib
EXPECTED = [
    ('CHANGELOG.md', 16, '23b2d2f442693e5993ac04b45b0adff34890343e585355145443fd40c2efbd6f'),
    ('README.md', 34, '654cf63aa1330f0bcf0e97a8846387ebd9b72af8d9c3bdcb873972bb4b2d21d3'),
    ('internal/config/config.go', 42, '6f3af94ffb3172839b617a0cd44724bdfbb1887b2b969cbfddcd2cdf92d54213'),
    ('internal/llm/openai.go', 34, 'b2f2616930874124639f7124f218a63369d5557f3814573e6cb9a0e0f349df3c'),
    ('internal/llm/provider.go', 11, 'e2ed901f756d5504735670e9cc91c6401fee6ea081f89aa1df1d48bb7669eea0'),
    ('internal/mcpserver/tools.go', 11, 'e0aef1925c0c11710013b83685147c565475ab5248a0caf972e0652aac814220'),
    ('internal/netguard/netguard.go', 4, '1fd8ebf389b0a89b7a8db8527d51bd434b2859995333488267f93ee024ea7381'),
    ('internal/netguard/policy.go', 14, 'cc7a4c1a065b801ef387cbb712e3e8d75c3a9b39a666975fcdc7443bbc3b4f97'),
    ('internal/rag/chunker.go', 17, '405bf75361e141f03c47669a2bfb4fc79f20e3d132fd95aae50467f98b7373d9'),
    ('internal/rag/filter.go', 13, '7e8357f9e101188b54d35db301340d3c062b61de1cd7f83d4e6b0e8d3292cdeb'),
    ('internal/repo/testdata/real_corpus/API设计.md', 28, '62d60f7f3ad4b6f627249ae3adfbb024e6b6b0e76baf927e146dfd4fa3ccb27c'),
    ('internal/repo/testdata/real_corpus/MCP接入指南.md', 15, 'db882d9e5c147d28174e1fde74e9eb44ea5035b8e667f6a5a6059a3199535aa9'),
    ('internal/repo/testdata/real_corpus/PRD.md', 30, '3b41acf9114637982937c45a8f3a9ffe1c38e5fa393a89c97f0fda226542cd3a'),
    ('internal/repo/testdata/real_corpus/技术选型.md', 20, 'acf782e1300946dbeddbb48dea9ab028f86b5f78d0280104aa64312519a54521'),
    ('internal/repo/testdata/real_corpus/数据库设计.md', 32, '2f8dce72cd8b3fae65ce35ee5bb60bab23b4cc058c0510c6254f7d3549b01248'),
    ('internal/repo/testdata/real_corpus/核心架构与痛点.md', 73, '1c5af4d0aeab84d7629d1c5f27a1848cb356467ae41fdf1c32ca7802fbed4fcd'),
    ('internal/repo/testdata/real_corpus/调参笔记.md', 8, '9904b5c13aee46d14145d71653ce51309d3fc7ff78b99aabaa98f964e9ea56e8'),
    ('internal/repo/testdata/real_corpus/运行手册.md', 18, 'ca4e2d00772aa8c461e99f8622eb07de172548c779246bb02086955cf556b79e'),
    ('internal/service/api_token.go', 22, '713c6366efb91a4c9def5076982e5f1a058f28b204a401260b0ea7649bd8cb3a'),
    ('internal/service/auth.go', 37, '2493232672d6b991d3144c805a2a7da14475bb0b220de403cbe945a801a52e02'),
    ('internal/service/chat_citation.go', 14, 'd3c6e49da2649a247fd1770c9430c8b0edad041a2c46821f0ec2a1a80636ff1e'),
    ('internal/service/document_git.go', 15, 'ccee9b9c673168db048ec09d6bc4538ac914a9840a6f92f59c55deec6ef2702a'),
    ('internal/service/document_upload.go', 7, 'e7561be6d2afa14fdbdcf3c224aa61d0073c52796164e382b17d21baa55a9644'),
    ('internal/service/global_search.go', 13, '76fcda033758349dcdb00537e7e0dd2a025c7b8a98be9bb22e59c935cb776458'),
    ('internal/service/modelcfg.go', 87, '5da5cd38f20f6a8e17ff3458ae23c9f929d0f0f4c5135355cd28c70b3e2c1776'),
    ('internal/service/query_rewrite.go', 27, 'cc08d3e4bc7649e8436d7c2d8b66461ab6535726e2efa65f4904a9a1edb4e3fe'),
    ('internal/service/search.go', 29, 'ddd34fcfb242237344d8bdb9c4f14f06fb51eb9cd49aca1acd4d66106933a8fc'),
    ('internal/worker/pipeline_fetch.go', 6, '4a65022884e6ba91265c00177f39f581c082e50e7624c9fd5491b3b8abe32b40'),
    ('internal/worker/pipeline_write.go', 20, '1072b7a8ad1921fef5a2addf4d0d0b48276d83a96464b10f9b886c307b1235ac'),
    ('internal/worker/pipeline_zombie.go', 10, '694235c08360fcceb02399f3246aa5083506b41d7f39a52d4c4af95002e8b1c8'),
    ('internal/worker/run.go', 13, '9a9d16639e50701658cb55e4418fcce5429e1d59dc968d0b2f900f411368731f'),
    ('internal/worker/worker.go', 11, 'c0960e5dfa2d9704b2d07884c550edb34c364d75f7ded15d972204c4997cc2de'),
]
lines = []
total_chunks = 0
for path, chunks, sha in sorted(EXPECTED, key=lambda x: x[0]):
    data = pathlib.Path(path).read_bytes()
    actual = hashlib.sha256(data).hexdigest()
    assert actual == sha, f"SHA mismatch: {path}: {actual} != {sha}"
    lines.append(f"{sha}  {path}\n")
    total_chunks += chunks
root = hashlib.sha256("".join(lines).encode("utf-8")).hexdigest()
assert total_chunks == 731 and len(lines) == 32, (total_chunks, len(lines))
assert root == "154665592a1c3920e92889ca7243a023d5e79e6ea766fad30553f10eb1aadc58", root
print("C1 v1.1 SHA/chunks-table OK: 32 files, 731 chunks, root", root)
```

## 附录 B：参考材料与关联交付索引（全部为仓库内真实路径或已核实外部链接）

| 类别 | 材料 | 位置 / 链接 | 阅读提示 |
|---|---|---|---|
| 主计划 | 第一轮迭代计划（v1.0 基线 + 本次 §0.2 等最小基线/迁移门禁校准） | [./round-1-iteration-plan.md](./round-1-iteration-plan.md) | 已合入 `dev`（PR #16）；本次最小改动清单见本 PR 描述专节 |
| 任务卡 | 22 张任务卡清单与本地看板 | [./round-1-task-cards.md](./round-1-task-cards.md) | 卡内计划验收条款完整保留；D1–D2 认领重排以本文件 §2 为准 |
| 投屏页 | D1 开场一页提纲（可直接投屏） | [./round-1-d1-kickoff-opening-onepager.md](./round-1-d1-kickoff-opening-onepager.md) | `10:00` 开场投屏使用，一屏读完 |
| NB-4 验收 | NB-4 测试与验收追溯矩阵（最终收口，2026-12-27 签核 14/14 通过 + R-01～R-09） | [../testing/nb-4-ac-matrix.md](../testing/nb-4-ac-matrix.md) · [AC-09 复核清单](../testing/nb-4-ac09-review-checklist.md) | 注意 NB-4 `AC` 编号与 R1 §6.2 `AC` 编号不同 |
| 监控 runbook | 监控与告警运维手册（NB-4 PR #22 建、PR #29 修） | [../runbook/observability-and-alerts.md](../runbook/observability-and-alerts.md) | 已在 AC-14 陌生环境复跑验证；R-05 的 11 项非阻塞歧义仍跟踪中 |
| 测试与验收工装 | NB-4 `tests/obs/`（AC-10 L2 编排、清理脚本、`llm_stub.py`、webhook 接收器） | [../../tests/obs/llm_stub.py](../../tests/obs/llm_stub.py)（同目录另有 `run_ac10_l2.sh` / `cleanup.sh` 等） | `llm_stub.py` 可借鉴但**不能替代 `E-03`**；本目录亦含 README/脚本说明（见矩阵 §6.1） |
| P3-8 | P3-8 技术事实提取完成公开状态页 | [./r1-p3-8-extraction-status.md](./r1-p3-8-extraction-status.md) | 私有 ACL 文件只在受限位置访问，公网不写子项标题/细节 |
| 产品预审 | Pdm D1–D2 预审交付稿（MoSCoW、`Q-02` 条件 Should、E1/E2 参数与预算、原 C1 manifest） | [./r1-d1-d2-pm-deliverables.md](./r1-d1-d2-pm-deliverables.md) | P3-8 段为原文未获取时旧快照；C1/C2 manifest 需按 §3.2 C 重签 v1.1 |
| 架构护栏 | 技术护栏与相关评审参考 | [../design/r1-guardrails.md](../design/r1-guardrails.md) · [收敛意见](../design/r1-baseline-convergence-opinion.md) · [mock 评审模板](../design/r1-mock-review-template.md) | 本 PR 对护栏仅做 §1 迁移编号/冻结集最小校准（`docs/iteration/r1-guardrails.md` 副本同步） |
| QA 提前交付 | 测试策略 v1、E-03 用例表、E-04 首批 12 场景、E-01 验收报告 | [测试策略](./r1-test-strategy-and-acceptance-matrix-v1.md) · [E-03 用例](./r1-e03-mock-llm-acceptance-cases.md) · [E-04 12 场景](./r1-e04-first12-scenarios.md) · [E-01 报告](./r1-e01-env-acceptance-report.md) | 前三份基于 `DEV0` 需基线复核；E-01 报告为 `BLOCKED`（0/8 正式签署），D2 待真环境实测更新 |
| 后端提前交付 | E-03 草案、SSE 现状核对表、B-02 夹具清单、B-03 PG 计划、E-02 护栏说明 | [E-03 草案](./d1-e03-mock-llm-interface-draft.md) · [SSE 核对表](./d2-sse-citation-current-state.md) · [B-02 夹具](./d2-b02-legacy-fixture-extraction.md) · [B-03 计划](./r1-b03-pg-baseline-plan.md) · [E-02 说明](./r1-e02-testdb-guardrails.md) | 基于 `DEV0`/`748218c` 或后续时点编写，按 §2.1 差异要点复核 |
| Ops 离线包 | `G-04` 与 `E-01` 离线交付包与草稿 PR 正文 | [G-04 PR 草稿](../../ops-r1-d1-d2/g04/Draft-PR-G-04.md) · [E-01 非密交接卡](../../ops-r1-d1-d2/test-env/环境交接卡-非密版.md) | 离线包尚未推送成对应功能 PR/合入（`ops-r1-d1-d2/` 目录已作为归档入库）；使用前须重基最新 `origin/dev` |
| PMO 历史 v1 | 基线锁定 v1、风险台账 v1、人力确认 v1、PMO 索引 v1、剩余待办收口 | [基线 v1](./round-1-baseline-lock-v1.md) · [风险 v1](./round-1-risk-register-v1.md) · [人力 v1](./round-1-staffing-confirmation.md) · [索引 v1](./round-1-pmo-deliverables-index.md) · [待办收口](./round-1-remaining-todos-closeout.md) | 历史时点记录（含 PR #15 open、PR #16 未推等旧状态）；`待办收口`（12-26）之后的进展以本文件 §1.1 为准 |

