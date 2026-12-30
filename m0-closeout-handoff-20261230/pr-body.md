# R1 M0 收口 v2.1：按 owner Agent 口径更新 §11.4 A 花名册，①③⑦ 验收签署材料与 `4b675c8` 抽查

> **基线与发布纪律**
> - **基线**：`origin/dev` = `4b675c8bec4aaf284b25c66c4a02edb83c2435a7`（已含 PR #37、#38 合入与 `main→dev` 回流 PR #39）。分支：`docs/r1-m0-closeout-20261230`。
> - **PR 合入说明**：交接脚本 `publish-pr.sh` **只负责普通推送分支、创建 `base=dev` 的普通 PR、以普通追加提交回填真实 PR 链接**，**绝不执行 `gh pr merge`、不开 auto-merge、不 force push、不 amend 已推送提交**。本 PR 是否合入及合并方式（`KD-01` Squash 或 merge commit 见下文待拍板项），由 **owner / 有权限会话按审查流程决定**。
> - **当前 M0 总结论（重要）**：**M0 七条仍判 3/7 达成（④⑤⑥，含补做/逾期补签因素）、4/7 未达成（①②③⑦）。当前不宣布 M0 完成，不得打 `v0.2.0-rc.1` 或任何 `rc` tag。**
> - **不代签与保密**：所有他人签署栏均为「待本人签署」或留空模板，未代签 Pdm/Arc/Qa/Ops/后端 A 任何栏位。公网只含 `SEC-R1-P38-01`～`05` 编号、结论类型、负责人、到期日与哈希/受限位置代号，**0 私有子项标题、0 内部子项编目、0 绕过细节**。

## 1. 净变更范围（相对 `4b675c8` 仅 2 个 Markdown 文件）

- `docs/iteration/r1-m0-closeout-2026-12-29.md`：更新为 **v2.1**（在 v2.0 基础上按 owner `2026-12-30` Agent 花名册口径更新 ⑦、§4.2–§4.3.1、§7 缺口表；保留 `4b675c8` 全部实测证据）。
- `docs/iteration/round-1-iteration-plan.md`：**净变更仅为 §11.3 中回填人为 `Pmo` 的 3 行**（「对齐后的迭代起始基线 SHA」追加 `4b675c8` 复验补记；「D1 纪要与认领表归档发布链接」链接不动、仅更新验收状态指针；「实际到岗人力」按 owner Agent 口径填列）。**未代填任何其他角色行。**
- **未触碰**：`EXIT-07` 原文（L835 0 改动）、M0 日期与七条判据原文、`CHANGELOG.md`、`r1-e01-env-acceptance-report.md`（Qa 封存件 0 改动，`Arc` 公开文本在报告 §6.2 原样转录）、`web/`、`migrations/`、`docs/docs.go`、任何 `*.go` 或 SQL。`SIG-PMO-04` 三项公网文字统一按 Pdm 规定不夹带本 PR。
- **提交链说明（不改写本地快照历史）**：分支自 `4b675c8` 起的净 tree diff 就是上述 2 个 `.md` 文件。中途环境在本地自动生成过一次 `feat: update workspace` 快照提交（作者 `traeagent`，仅把未跟踪的临时交接目录文件纳入本地 Git 索引，**从未推送远端**）；按不改写历史原则保留该本地提交原样，并在随后的普通提交中通过 `git rm --cached` 取消其 Git 跟踪（磁盘文件保留），因此最终树与 PR diff 严格只含上述 2 个文档。

## 2. 本次更新核心：owner §11.4 A 花名册口径（⑦ 判定更新）

**owner 拍定口径**：六个角色都是 Agent 身份，没有实名与 GitHub 账号；后端代表固定为**后端 A**。

| §11.4 A 角色栏 | 姓名栏（Agent 标识） | GitHub login 栏 | FTE 栏 | §11.4 A 签名行状态 |
|---|---|---|---|---|
| 产品经理（`Pdm`） | `Pdm-Agent-M0-Closeout` | `无（Agent 身份，无 GitHub 账号）` | `≥0.4`（基准值，未经实名确认） | **待本人签署** |
| 系统架构师（`Arc`） | `Arc-Agent-M0-Closeout` | `无（Agent 身份，无 GitHub 账号）` | `≥0.4`（基准值，未经实名确认） | **待本人签署** |
| 测试负责人（`Qa`） | `Qa-Agent-M0-Closeout` | `无（Agent 身份，无 GitHub 账号）` | `1.0`（基准值，未经实名确认） | **待本人签署** |
| 后端代表（**后端 A**，已固定） | `后端 A`（后端开发工程师 A） | `无（Agent 身份，无 GitHub 账号）` | `1.0`（基准值，未经实名确认） | **待本人签署** |
| 运维代表（`Ops`） | `运维工程师（Ops）` | `无（Agent 身份，无 GitHub 账号）` | `≥0.6`（基准值，未经实名确认） | **待本人签署** |
| 项目经理（`Pmo`） | `Pmo-Agent-M0-Closeout-20261230` | `无（Agent 身份，无 GitHub 账号）` | `≥0.4`（基准值，未经实名确认） | **待本人落签** |

- **⑦ 更新后判定：仍为「未达成」，但缺口已大幅收窄**。
  - **已从阻塞项移除**：实名/FTE/GitHub login/后端代表人选 → 在缺口表中统一标为 **「已按 Agent 口径填列」（非阻塞）**。`Q-02` 条件 Should 与 `v0.2.0-rc.1` 已由 Pdm 拍定（不改）。
  - **唯一剩余阻塞项**：**§11.4 A 六方本人签名行未签齐**（Pdm 明文声明未签 §11.4 A 整表；Arc/Qa/后端 A/Ops/Pmo 对应行亦未在 §11.4 A 模板上落本人签名）。
  - 报告 **§4.3.1** 已给出预填全部公共字段与 Agent 标识的 §11.4 A 模板（代码块①）和六方可直接照抄的签回短句（代码块②），owner 可像派 ①③ 一样派人同步收齐六方签名；六行对同一锁定 commit 均签「确认签署」后，Pmo 才将⑦改判达成（补做口径，原时点逾期不回溯）。
- **边界提醒**：花名册 GitHub login 写「无」是身份事实口径，**不豁免** GitHub 平台非作者人类 Approve / `KD-07` / ruleset 要求（`ZR-03` 独立跟踪）。

## 3. ①③ 及其他项状态（截至 `2026-12-30 08:38:13` 实测）

| 项 | 判定 | 事实与还缺签署 |
|---|---|---|
| **① OD-07 纪要归档** | **未达成** | PR #34 head 仍 `56d2bdb…` 未变、commit 固定链接 HTTP 200；`issues/34/comments` 仍 0。owner/用户已派人收签；仍缺 **`Pdm`、`Arc` 本人双判据验收签**（照报告 §2.3 模板在 PR #34 评论） |
| **② 基线同步** | **未达成** | `main` 已是 `dev` 祖先（#39 回流，`is-ancestor` exit 0）；`4b675c8` 全新全量 clone build/test 双 exit 0。缺：本分支 PR 合入 `dev`（或复核最新 tip）、`Arc` 对 `4b675c8` 基线本人确认、owner 拍板 `KD-01` 日常合并方式 |
| **③ 分支规则抽查** | **未达成** | 打开 PR 仅 #34（1/1 覆盖），`base=dev`，merge-base/head 含 `schema_0006`（SHA `adf7642a…`），切出时点即当时最新 dev。owner/用户已派人收签；仍缺 **`Ops`、`Qa` 两栏本人签署**（§3.4 模板含口径 A/B 勾选） |
| **④ bundle 处置** | **达成（已合入）** | PR #37 已合入 `dev`（`8f00dfd`），`bundle/` 跟踪文件为 0，`.gitignore` 含 `*.bundle` |
| **⑤ QA 环境验收** | **达成（Arc 逾期补签）** | Qa 17:41:29 8/8 PASS（按时）+ Arc 19:38 安全抽查 PASS（逾期补签，不回溯），公开文本在 §6.2 逐字转录 |
| **⑥ P3-8 签署** | **达成（逾期补签）** | 5/5 三方本人签署齐（Pdm 19:07/Qa 19:37/Arc 19:38），Pmo 逐字归档副本与 `SIG-PMO-01/02/03` 已落字，公网 4 列索引已合入。**不解除 `rc` tag 阻断** |
| **⑦ Q-02 / §11.4 A** | **未达成** | `Q-02=条件 Should`、`v0.2.0-rc.1` 已签且不改；花名册已按 Agent 口径填列；仅差 §11.4 A 六方本人签名行 |

## 4. 关键实测数据摘要

- **PR #34 复核（`2026-12-30T08:38:13+08:00`）**：`refs/pull/34/head` 与分支头均 `56d2bdbdfcf319b4cf14b22e95b1738b9e68fc08`；固定文件链接 HTTP `200`；评论数 `0`；全仓 open PR 编号列表 `[34]`（Pdm D3 `Q-02` No-Go 公网 PR 仍未创建，本分支与其预定文件零重叠）。
- **`origin/dev` / `origin/main` 拓扑**：`origin/dev=4b675c8…`、`origin/main=5792e28…`；`git merge-base --is-ancestor origin/main origin/dev` exit `0`；`rev-list --left-right --count` = `0 / 19`。
- **`4b675c8` 全新全量 clone build/test**（`go1.27.0 linux/amd64`，`CGO_ENABLED=0`，共享 Go cache）：
  - `go build ./...` exit `0`（27.889s，输出 `0 B`）；
  - `go test -count=1 ./...` exit `0`（66.153s，25 `ok` / 9 `no test files` / 0 `FAIL`），日志 SHA-256 `d8fe5f79734823aa6c29bdc81606585c26c2ec814a229859e94f8f67feab7aca`（全文见报告附录 A，脚本已断言字节与哈希一致）。

## 5. `Q-02` 与 `EXIT-07` 边界（不改口径）

- `Q-02` 属性保持 **条件 Should**、候选版本名保持 **`v0.2.0-rc.1`**。
- `Pdm` 已于 `2026-12-30 08:20:00 +0800` 签署 D3 `Q-02` **`No-Go`**（条件 Should 下安全容量让位不启动、延期 R2，属性与版本名不变、不授权打 tag）。因属启动前「未启动」，`EXIT-07` ③ 直接适用现行原文「若未启动」分支，本分支不改 `EXIT-07` 原文；但披露文案入 `CHANGELOG.md`/Release Notes 草稿、`Arc`/`Qa` 核验与 `EXIT-07` ①② Must 门禁仍须按原流程完成，本 PR 不宣称 `EXIT-07` 通过。

## 6. 自查清单

- [x] 相对基线 `4b675c8` 的净 diff 严格为上述 2 个 `docs/iteration/*.md`；`web/`、`migrations/`、`docs/docs.go`、`*.go`、`CHANGELOG.md`、`EXIT-07` 零改动。
- [x] 未改写历史、未 amend、未 force push；未推送远端、未伪造 PR 号。
- [x] 六方花名册严格按 owner Agent 口径填列（姓名=Agent 标识、login=`无（Agent 身份，无 GitHub 账号）`、FTE=基准值并标注「基准值，未经实名确认」、后端代表固定后端 A）；实名/FTE 已标为「已按 Agent 口径填列」移出阻塞项。
- [x] 未代签 Pdm/Arc/Qa/Ops/后端 A 任何栏位；未宣布 M0 完成；未授权打任何 `rc` tag；0 私有敏感内容泄露。
