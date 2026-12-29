## 概述

R1 **M0 管理项收口**（执行角色：`Pmo` 项目经理 Agent），严格按用户指令以最新 `origin/dev` = **`7a43d12df6ef7695c40971ec9225e121d86d6990`**（tree `ec7ac150e1a70ae74e40fa121037fe760f9ca798`）为基点切出普通分支提交。

- **目标分支**：`base=dev`（**本 PR 保持未合并，请勿合并**）。
- **提交纪律**：普通提交、无 `--force`、无 amend、不改写任何公开历史；PR #34 保持 Open 不合并、不挪动其固定 commit。
- **禁区零 diff**：`web/`、`migrations/`、`docs/docs.go` 与所有 Go 代码（`*.go`）**零改动**；不改 ruleset、不建 Milestone/Issue、不打任何 tag。
- **签署纪律**：**不代签**。所有需 `Pdm`/`Arc`/`Qa`/`Ops`/`owner` 本人验收或追认的项均标 `待本人签署` / `待 owner 决策` 并在收口报告 §8 单列。
- **文件变更清单（仅 4 个路径）**：
  1. `bundle/woodpecker-dev.bundle`：untrack（停止跟踪，从最新树移除）；
  2. `.gitignore`：新增 `*.bundle`（第 82 行）；
  3. `docs/iteration/round-1-iteration-plan.md`：§11.3 回填「对齐后的迭代起始基线 SHA」（保留 `e22a835` 历史锚点、补记 `7a43d12` 与全新 clone build/test 证据）并新增「D1 纪要与认领表归档发布链接（M0 ① / OD-07 通道 B）」行（只改 `Pmo` 回填人行，其他角色回填行不动）；
  4. `docs/iteration/r1-m0-closeout-2026-12-29.md`（新增）：完整 M0 收口报告，含 OD-07 验收签署单、OD-02 记录、② 基线证据（内嵌 `test.log` 全文与 SHA-256）、③ 抽查记录、⑤ 关闭登记、M0 七条状态表、owner/本人追认单列与附录原始证据。

---

## 一、OD-07 纪要归档（通道 B：PR #34 不合并 + commit 固定链接）

- **发布载体（固定 commit 文件链接，实测 HTTP 200）**：
  https://github.com/Rick-C173/woodpecker/blob/56d2bdbdfcf319b4cf14b22e95b1738b9e68fc08/docs/iteration/round-1-d1-minutes-2026-12-28.md
  - 发布 commit：`56d2bdbdfcf319b4cf14b22e95b1738b9e68fc08`（[commit 链接](https://github.com/Rick-C173/woodpecker/commit/56d2bdbdfcf319b4cf14b22e95b1738b9e68fc08)，当前 `refs/pull/34/head` 实测一致）；
  - 归档 PR：[PR #34](https://github.com/Rick-C173/woodpecker/pull/34)（`base=dev`，Open，**保持不合并**）。
- **时点标注**：**补做（原 11:30 逾期）**。原定 `2026-12-28（D1）11:30` 归档时点已客观错过，绝不写为「11:30 按时达成」；本次发布载体登记与验收单开立亦晚于 M0 `2026-12-29 18:00` 硬节点，如实记录。
- **不改动 `56d2bdb` 底稿的原因**：commit 固定链接一经给出即不可变；保持 `56d2bdb` 不变才能保证 `Pdm`/`Arc` 打开固定链接看到的一直是同一份验收底稿，本人验收意见通过 PR 评论（或本人后续签署 PR）留痕。
- **Pmo 发布登记与 Pdm/Arc 验收签署**：
  - `Pmo` 发布登记已完成（见报告 §2.3 A），上述固定链接已同步回填计划 §11.3。
  - 已开立 `Pdm` 与 `Arc` 双判据验收单（§2.3 B/C）：① 文本内容验收；② 是否认可补做归档满足 M0 ①（或认定原 11:30 硬时点不可豁免）。本人可在 [PR #34](https://github.com/Rick-C173/woodpecker/pull/34) 评论回复「确认/有条件确认/不通过 + 本人姓名或 GitHub login + 日期时间 + ①②结论」完成签署。
  - **当前真实签署状态**：截至 `2026-12-29T19:01:05+08:00` 实测 PR #34 评论 0 条、0 approve，未收到 `Pdm`/`Arc` 本人验收意见。因此两人签署栏如实保留 **`待本人签署`（PMO 未代签）**，**M0 ① 当前仍判未满足**（不自行豁免 11:30 判据）。

## 二、OD-02 bundle 治理（普通 untrack，不改写历史）

- **方向来源**：用户本次指令直接指定选项①（普通 untrack + `*.bundle`，不改写历史），故 `ACT-D1-34` 方向拍板已由该指令给定（`Arc` 共同签署/知悉仍走 PR 审查本人留痕，不代签）。
- **提交**：`69a21d684a37a118a2d41c5f78b7f95715e15a46` `chore(repo): G-01 / M0-④ 普通 untrack 旧 bundle 并忽略 *.bundle`
- **实测验证**：
  - `git ls-files bundle/` → **空输出**（已停止跟踪）；
  - `git check-ignore -v bundle/woodpecker-dev.bundle` → `.gitignore:82:*.bundle	bundle/woodpecker-dev.bundle`；
  - bundle 内部 ref `13a2d08cee15dd9fc50c8f39a457990475067ad8` 在全量历史中是 `origin/dev`（`7a43d12`）祖先（`git merge-base --is-ancestor` **exit 0**），停止跟踪不丢任何 Git 历史；
  - 本地执行 `git rm --cached` 保留工作区文件未被误删，且已被 `*.bundle` 忽略。
- **M0 ④ 判定**：本 PR 真实创建后即为**「已提交未合入」**，满足 M0 ④ 字面「已提交或已合入」；**`EXIT-01` ④ 最终治理仍要求合入生效**，届时须走合规审查与非作者人类 Approve，不因 M0 ④ 字面通过而豁免。

## 三、② 基线同步：`7a43d12` 全新 clone build/test 实测与 §11.3 回填

- **全新全量 clone**：`git clone https://github.com/Rick-C173/woodpecker.git /tmp/r1-m0-fresh-clone`（无 `--depth`，`is_shallow=false`），`git checkout 7a43d12df6ef7695c40971ec9225e121d86d6990` exit 0，`HEAD` 与 `tree`（`ec7ac150e1a70ae74e40fa121037fe760f9ca798`）精确匹配。clone 前（`18:58:44`）与测试后（`19:00:35` 之后）`git ls-remote` 确认 `origin/dev` 始终为 `7a43d12` 未前移。
- **环境**：`go1.27.0 linux/amd64`、`CGO_ENABLED=0`、`nproc=5`、`git 2.47.3`、无 docker/psql/gcc/swag；使用沙箱已有 `GOMODCACHE`/`GOCACHE`（非冷缓存，如实披露）；测试带 `-count=1`（禁用测试结果缓存）。
- **实测结果**：

| 命令 | 窗口 | 耗时 | 退出码 | 统计 |
|---|---|---|---|---|
| `go build ./...` | `18:59:01`–`18:59:31` | 29.579s | **0** | 日志 0 字节 |
| `go test -count=1 ./...` | `18:59:31`–`19:00:35` | 63.659s | **0** | 34 包中 **25 `ok` / 9 `[no test files]` / 0 `FAIL` / 0 `panic:`** |

  - `test.log`（1377 B / 34 行）完整 SHA-256：`e4da4c7c27162f04acf27e562f4d3fb25f73c1380475ff1fcc0649bf61b62b13`（34 行原文逐字节收录于报告附录 B，可直接哈希复核）；测试前后 `git status --porcelain` 均为 0 行。
  - 冻结 SQL 7/7 SHA-256 与 `r1-guardrails.md` 匹配；`schema_0006` SHA-256 `adf7642a53f43c203de399b01194853f4444d5b30075606fe110c88b774cff5d`。
- **CI 边界如实说明**：`7a43d12` 为 `dev` merge commit，`ci.yml` `push` 仍只监听 `[main]`，故 **`7a43d12` 自身 0 个 push check-run**，不以他人 CI 冒充。辅助参考：PR #35 head `659b464` CI run [`52473274165`](https://github.com/Rick-C173/woodpecker/actions/runs/52473274165) 6/6 success，且 `git diff 7a43d12 659b464` 仅差 `docs/iteration/r1-e01-env-acceptance-report.md` 1 个 `.md` 文件（`7a43d12` 全部代码与 deploy/migrations 与该绿提交一致）。默认单测口径不抵扣 M1 真 PG `-count=2` 门禁。
- **计划 §11.3 回填**：已回填 `7a43d12` 完整 SHA、commit 链接、build/test 摘要与收口报告/纪要固定链接（保留 `e22a835` 历史锚点并注明同 tree 仅在该锚点成立；原 `D2 12:30` 回填节点已逾期，如实标补做）。
- **⚠️ `main`/`dev` 同步新事实（`7a43d12` 全量历史）**：
  - `merge-base = e22a835`；`73d89f2` 同时为 `origin/main` 与 `origin/dev` 祖先（均 exit 0）；**`origin/main`（`5792e28`）仍非 `origin/dev` 祖先（exit 1）**，独有提交 `main / dev = 1 / 9`。
  - 非 `docs/` 差异已**不再是 0**：共 **42 个非 `docs/` 文件**（`.gitattributes` + `deploy/test/` 41 文件，来自 PR #35），`docs/` 差异 **9 个**（合计 51 文件）；但 **Go 代码（`*.go`/`go.mod`/`go.sum`）与 `migrations/` diff 仍为 0**。
  - 因此 D1 纪要旧的「非 docs diff 为空 / 仅差 6 个文档」口径**在 `7a43d12` 已失效**：`KD-01`/`OD-01` 若选 `Arc` 签认路径，必须由 `Arc` 按报告 §4.5 新口径亲签（或 `main→dev` 回流 PR 合规合入），本 PR 不代签、不私拍。

## 四、③ 分支规则抽查记录（当前打开的 R1 相关 PR）

- **规则公告**：计划 §7.2、kickoff v2.0 与报告 §5.1 已明确「从最新 `origin/dev` 切、`base=dev`、禁止日常 PR 到 `main`、禁强推共享分支」，并在报告 §5.1 由 `Pmo` 正式公告（全员回执未收齐，如实标待确认）。
- **样本范围**：`2026-12-29T19:00:00+08:00` 实测 GitHub Open PR 列表**仅 PR #34 一个打开 PR**（也是唯一 R1 相关打开 PR），**抽查覆盖 1/1（100%）**；近期合入 R1 PR #33/#35/#36 的合入目标经 PR 页与 merge commit 核实均为 `dev`，`main` 近期合入仅 `dev→main`（#32）等收敛/文档历史，当前打开 PR 中目标 `main` 的日常分支为 **0**。
- **PR #34 抽查结果**（head `56d2bdbdfcf319b4cf14b22e95b1738b9e68fc08`）：

| 项 | 实测 | 结论 |
|---|---|---|
| `base` | `dev` | ✅ |
| 与最新 `origin/dev` 的 `merge-base` | `d5f02f82b1747bb1d159ad8ba531ce7fe3417187`（`merge-base(d5f02f8, 7a43d12)` 亦为其自身） | 切出时为当时最新 `origin/dev`；`is-ancestor(d5f02f8, 56d2bdb)` exit 0 |
| 是否含最新 `7a43d12` | `is-ancestor(7a43d12, 56d2bdb)` **exit 1**（因 #35/#36 于 18:45–18:46 才合入，晚于 PR #34 的 14:24 切出；`d5f02f8..7a43d12` 间 7 个提交） | ⚠️ 严格对照「含核验瞬间最新基线」字面不满足（非旧快照违规切分支）；`merge-tree` 与 `7a43d12` 干净合并无冲突（exit 0，tree `e00daf3…`） |
| `schema_0006` | `migrations/schema_0006_source_url_and_auth_source.up.sql` 在 `merge-base`、`head`、最新 `dev` 树中均存在；blob SHA 均为 `6d6dc3ef0a658d83a0b45aa66ee0bd19cd0d0a7f`，内容 SHA-256 均为冻结值 `adf7642a…` | ✅ 且 `migrations/` diff 为 0 |
| 签署状态 | `Pmo` 抽查记录已完成；**`Ops`/`Qa` 抽查确认签署 `待本人签署`（未代签）** | M0 ③ 当前为部分满足（未完整闭环） |

## 五、环境门 ⑤ 关闭与 M0 七条状态表更新

- **⑤ 关闭依据**：E-01 报告已随 PR #35/#36 入库 `origin/dev`（[报告固定链接 @`7a43d12`](https://github.com/Rick-C173/woodpecker/blob/7a43d12df6ef7695c40971ec9225e121d86d6990/docs/iteration/r1-e01-env-acceptance-report.md)）：`ENV-01`～`ENV-08` **8 PASS / 0 FAIL / 0 BLOCKED**，非部署人 QA 本人签署「独立验收结论 + 环境全量放行」，签署标识 `QA-Independent-Acceptance-Agent/session-20261229-e01`，v2.1 终版签署 **`2026-12-29T17:41:29+08:00`（早于 `18:00`）**。结合用户明确指令「环境门 ⑤ 已由 E-01 验收关闭（8/8 PASS）」，PMO 在状态表中将 **⑤ 登记为已关闭**。
- **保留事实（不代签）**：① `Arc` 安全端口与代理抽查栏在报告 §0.3/§5.3 仍为 **`待签署`**（kickoff ⑤ 字面含 `Arc` 抽查，列为本人补签项）；`Ops` 交接确认栏亦 `待签署`，`E01-OBS-07`（22 全网放行仅密钥认证、`80/443` 放行但无监听）为 QA 已判非阻塞风险建议。② PR #35（`18:45:48`）/#36（`18:46:01`）合入 `dev` 晚于 `18:00`（QA 签署本身 `17:41` 早于 18:00），如实记录。

| M0 条款 | 更新后状态 | 关键缺口与负责人 |
|---|---|---|
| ① 纪要与认领表发布 | **未满足**（补做（原 11:30 逾期），发布载体与登记已就绪） | `Pdm`、`Arc` 本人验收签署（含补做认定）—— `Pdm`/`Arc` 本人 |
| ② 基线同步与新 SHA | **部分满足（未达成）** | `KD-01` 合并方式与 `main` 收敛未闭环（回流合入或 `Arc` 按新差异口径签认）—— `owner` 拍板 + `Arc` 签认（`Pmo` 记录/§11.3 回填已做） |
| ③ 分支规则 | **部分满足（未完整闭环）** | `Ops`/`Qa` 抽查签署与公告回执未收；PR #34 merge-base 口径说明 —— `Ops`/`Qa` 本人（`Arc` 口径） |
| ④ bundle PR | **已提交未合入（本 PR 真实创建后满足 M0 ④ 字面）** | 后续 `EXIT-01` ④ 要求合规合入（依赖非作者 reviewer）—— `owner`/reviewer（`Pmo` 核验） |
| ⑤ 测试环境 QA 验收 | **已关闭（按 owner 指令 + QA 8/8 PASS 登记）** | `Arc` 抽查栏本人补签、`Ops` 交接确认与 `E01-OBS-07` 跟进 —— `Arc`、`Ops` 本人 |
| ⑥ P3-8 5/5 零待定签署 | **未满足** | 私有 ACL 实测 SHA/mtime 仍停 `12-26 00:06`（未补 PR #21 后备注与三选一，三方亲签 0）；**已触发 `rc` tag 禁打** —— `Pdm`+`Arc`+`Qa` 本人 |
| ⑦ `Q-02` 属性与版本名 | **未满足** | 预审（条件 Should / `v0.2.0-rc.1`）已有，当前基线正式签与 §11.4 A 六方签未齐（前置实名/FTE 未收）—— `Pdm` 主签 + 六方本人 |

**M0 整体判定：仍未达成，`Pmo` 不宣布 M0 完成。** 未过项已标红，原截止（`12:00`/`12:30`/`18:00`）均已逾期保留不改写，PMO 建议恢复时点与全部需 owner/本人追认项（`ZR-01`～`ZR-09`，含非作者人类 reviewer 与 ruleset 窗口 `OD-05`）完整列于收口报告 **§7.1 与 §8**。

## 六、审查与合并边界

- 按团队 DoD / 计划 §7.3 与纪律：**本 PR 按用户指令不合并**。即便未来用户另行授权合入，也必须先具备 `woodpecker`（或绑定 commit SHA 的结构化审查）与**非作者人类 `Approve`**，严禁 `Rick-C173` 作者自审顶替。
- 关联索引：D1 纪要原报告 PR #34；E-01 交付 PR #35、E-01 独立验收 PR #36；计划 §3.2 / §7.2 / §7.3 / §11.3。
