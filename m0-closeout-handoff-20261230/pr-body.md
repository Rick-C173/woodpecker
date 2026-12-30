# R1 M0 收口续作：①③⑦ 可判定签署材料、`4b675c8` 分支规则抽查复验与 §11.4 A 花名册核对

> **基线与发布纪律**
> - **基线**：`origin/dev` = `4b675c8bec4aaf284b25c66c4a02edb83c2435a7`（已含 PR #37、#38 合入与 `main→dev` 回流 PR #39）。分支：`docs/r1-m0-closeout-20261230`，普通提交，**不 force push、不改写历史、不 amend 已推送提交**。
> - **PR 合入说明**：交接脚本 `publish-pr.sh` **只负责普通推送分支、创建 `base=dev` 的普通 PR、以普通追加提交回填本 PR 的真实链接**，**脚本绝不执行 `gh pr merge` / 不开启 auto-merge / 不删除分支**。本 PR 是否合入及采用何种合并方式（Squash 或 merge commit，见下文 `KD-01` 待拍板项），由 **owner / 有权限会话按审查流程决定**。
> - **当前 M0 总结论（重要）**：**M0 七条当前 3/7 达成（④⑤⑥，含补做/逾期补签因素）、4/7 未达成（①②③⑦）。当前不宣布 M0 完成，不得打 `v0.2.0-rc.1` 或任何 `rc` tag。**
> - **不代签与保密**：所有他人签署栏均为「待本人签署」或留空模板，PR 作者/token 归属不构成任何人本人签署。公网只含 `SEC-R1-P38-01`～`05` 编号、结论类型、负责人、到期日与哈希/受限位置代号，**0 私有子项标题、0 内部子项编目、0 绕过细节、0 私有正文复制**。

## 1. 变更文件范围（仅 2 个 Markdown 文件）

- `docs/iteration/r1-m0-closeout-2026-12-29.md`：更新为 **v2.0**（基线 `4b675c8`；v1 已随 PR #37 合入，历史原文可用 `git show 4b675c8:docs/iteration/r1-m0-closeout-2026-12-29.md` 查验）。
- `docs/iteration/round-1-iteration-plan.md`：**仅修改 §11.3 中回填人为 `Pmo` 的两行**（「对齐后的迭代起始基线 SHA」追加 `4b675c8` 复验补记并保留历史记录；「D1 纪要与认领表归档发布链接」链接不动，仅更新验收状态说明与报告 §2 指针）。**未代填任何其他角色行。**
- **未触碰**：`EXIT-07` 原文（L835 0 改动）、里程碑日期与七条判据原文、`CHANGELOG.md`、`r1-e01-env-acceptance-report.md`（Qa 封存件保持 0 改动，`Arc` 公开文本在报告 §6.2 原样转录）、`web/`、`migrations/`、`docs/docs.go`、任何 `*.go` 或 SQL。`SIG-PMO-04` 三项公网文字统一按 Pdm 规定**不夹带本 PR**，另走后续独立小 PR。

## 2. M0 七条状态表（逐条二值判定）

| 条款 | 判定 | 核心依据与缺口 |
|---|---|---|
| **① 纪要与认领表发布** | **未达成** | 通道 B（PR #34 不合并 + commit `56d2bdb…` 固定链接）就绪：`2026-12-30 08:26` 实测 head 未变、文件/commit/PR 链接均 HTTP 200。缺 **`Pdm`、`Arc` 本人双判据验收签署**（评论 0、reviews 0）。报告 §2.3 已给出可直接照抄评论模板。原 D1 `11:30` 逾期不回溯 |
| **② 基线同步与新 SHA** | **未达成** | PR #15 已合 `main`；#39 回流使 `origin/main` 成为 `origin/dev` 祖先（`is-ancestor` exit 0）；`4b675c8` 全新 clone build/test 双 exit 0；§11.3 已补记（随本 PR 待合入）。仍缺：补记合入 `dev`（或复核最新 tip）、`Arc` 对 `4b675c8` 新基线本人确认、owner 对 `KD-01` 合并方式拍板；原 `D2 12:30`/`18:00` 逾期 |
| **③ 分支规则抽查** | **未达成**（事实已 100% 就绪，仅差两栏签署与字面口径确认） | 以 `4b675c8` 为基线，打开 PR 仅 #34（1/1 全覆盖），`base=dev`，merge-base 与 head 均含 `schema_0006` 且 SHA `adf7642a…` 一致；#34 切出时点 dev tip 正是 `d5f02f8`（切出时最新 dev）。若把「当前基线提交」机械解释为核验时点 tip `4b675c8`，则 #34 merge-base 不含 `4b675c8`（通道 B 固定链接不 rebase）。缺 **`Ops`、`Qa` 两栏本人签署**，报告 §3.4 给出含口径 A/B 勾选的可回填文本 |
| **④ bundle 处置** | **达成（已合入 `dev`）** | PR #37 已合入（merge commit `8f00dfd`）；`4b675c8` 上 `git ls-files bundle/` 与 `ls-tree` 均为空，`.gitignore:82` 为 `*.bundle`，历史未改写 |
| **⑤ 环境 QA 独立验收** | **达成（Qa 按时 + Arc 逾期补签）** | `Qa` 17:41:29 签 8/8 PASS 全量放行（早于 18:00）；`Arc` 19:38 安全端口与代理抽查 PASS（逾期补签，不回溯），私有件哈希核验 OK，公开文本在报告 §6.2 逐字转录。`Ops` 交接确认栏另列跟进（非⑤判据签署人） |
| **⑥ P3-8 签署** | **达成（逾期补签闭环）** | `SEC-R1-P38-01`～`05` 5/5 三方本人签署齐（Pdm 19:07、Qa 19:37、Arc 19:38，均逾期补签），零待定；`Pmo` 逐字归档副本与 `SIG-PMO-01/02/03` Pmo 侧落字已完成；公网 4 列索引已随 PR #38 合入。**仅解除 P3-8 子项签署不完整这一项阻断，不解除 `rc` tag 阻断** |
| **⑦ Q-02 属性/版本名与 §11.4 A** | **未达成** | `Q-02=条件 Should`（非 RC 硬门禁）、版本名 `v0.2.0-rc.1` 已由 Pdm 拍定且**不改**；但 §11.4 A 六方签名行未齐、六方自然人姓名/GitHub login/本人确认实际 FTE 未收齐，后端代表人选未定 |

## 3. 关键实测数据摘要

- **`main→dev` 拓扑**：`origin/dev=4b675c8…`、`origin/main=5792e28…`；`git merge-base --is-ancestor origin/main origin/dev` → exit `0`，`merge-base` = `5792e28…`，`rev-list --left-right --count` = `0 / 19`；`73d89f2` 是 `dev` 祖先（exit `0`）。
- **`4b675c8` 全新全量 clone build/test**（`go1.27.0 linux/amd64`，`CGO_ENABLED=0`，共享 Go cache 非冷缓存）：
  - `go build ./...`：exit `0`，`27.889s`，输出 `0 B`；
  - `go test -count=1 ./...`：exit `0`，`66.153s`，**25 `ok` / 9 `no test files` / 0 `FAIL`**，日志 `1377 B` / `34` 行，SHA-256 `d8fe5f79734823aa6c29bdc81606585c26c2ec814a229859e94f8f67feab7aca`（全文见报告附录 A）；
  - 测试后 `git status --porcelain` 0 行，远端 `dev` 仍为 `4b675c8…`。
- **③ `4b675c8` 抽查明细**：见报告 §3.2–§3.3（含 #34 主表与 #37/#38/#39 切出时点基线附查、merge-tree 无冲突验证）。

## 4. `Q-02` 属性/版本名不变与 D3 No-Go 边界

- `Q-02` 属性保持 **条件 Should**、候选版本名保持 **`v0.2.0-rc.1`**（报告 §4 按此口径给出 §11.4 A 模板勾行与花名册表）。
- 同步知会：`Pdm` 已于 `2026-12-30 08:20:00 +0800` 本人签署 D3 `Q-02` **`No-Go`**（安全容量让位、启动前不启动、延期至 R2 重新立项评估；属性仍条件 Should、版本名仍 `v0.2.0-rc.1`）。Pdm 侧公网 PR 交接材料（分支 `docs/q-02-d3-nogo-decision-20261230`，仅新增 1 个 `docs/iteration/r1-q-02-d3-gate-and-deferral-decision-2026-12-30.md`）与本 PR **文件零重叠**，可由有权限会话独立发布（先后均可）。`EXIT-07` ③ 因「未启动」且为条件 Should 可直接适用现行原文「若未启动」分支，但披露文案落 `CHANGELOG.md`/Release Notes 草稿与 `Arc`/`Qa` 核验及 ①② Must 门禁仍须按原流程完成，本 PR 不宣称 `EXIT-07` 通过。

## 5. 待本人签署/拍板速查（均不代签）

- **①**：`Pdm`、`Arc` 本人 → 照报告 **§2.3** 模板在 [PR #34](https://github.com/Rick-C173/woodpecker/pull/34) 发验收评论。
- **③**：`Ops`、`Qa` 本人 → 照报告 **§3.4** 模板勾选口径（A 或 B）、总体结论并签名发出。
- **⑦**：`Pdm`、`Arc`、`Qa`、后端代表（先定 A/B 人选）、`Ops` 及 `Pmo` 本人行 → 花名册（姓名、GitHub login、实际确认 FTE）与报告 **§4.2–§4.3** §11.4 A 整表本人签名；owner/本人提供花名册身份事实来源。
- **②**：owner/审查会话处理本 PR 合入 → `Arc` 确认 `4b675c8`（或届时最新 `dev`）基线 → owner 拍板 `KD-01` 日常合并方式（护栏 §2.1 Squash vs 近期 merge commit）。

## 6. 自查清单

- [x] 仅改上述 2 个 `docs/iteration/*.md`；`web/`、`migrations/`、`docs/docs.go`、`*.go`、`CHANGELOG.md`、`EXIT-07` 原文零 diff。
- [x] 分支父提交为指定基线 `4b675c8bec4aaf284b25c66c4a02edb83c2435a7`，普通新提交，无 force/amend。
- [x] 嵌入的 `test.log` 34 行字节与 SHA-256 经脚本断言与实测日志一致；`Arc` §2.4 两段文本经脚本断言与私有原件字符级一致。
- [x] 公开文件与 PR 正文扫描：0 私有子项内部编目、0 私有子项标题、0 私有正文/完整主机私有路径泄露。
- [x] 未代签任何他人栏位；未宣布 M0 完成；未授权打任何 `rc` tag。
