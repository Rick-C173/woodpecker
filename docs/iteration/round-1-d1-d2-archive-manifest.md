# R1 D1–D2 公开交付文档归档清单与来源说明（Manifest）

> **归档分支**：`docs/r1-d1-d2-archive`（基线严格为 `origin/dev@748218cbf93268b49878db714be52533218a5ef7`）。  
> **归档目标目录**：`docs/iteration/`（全部为普通 Markdown 文件，无符号链接，不改仓库其它目录）。  
> **归档原则**：源文件**逐字节原文归档**（保留下方 SHA-256 供核验），不改写原作者的签字、时点状态与内容；作者文档中的时点差异统一在第 4 节与《剩余待办跟踪表》§0 说明。本清单与 3 份收口材料在第二个文档提交中加入，清单本身不预填包含自身在内的提交号。

## 1. 归档内容计数总览

| 来源分组 | 份数 | 归档文件 |
|---|---:|---|
| PMO（6 份） | 6 | `round-1-baseline-lock-v1.md`、`round-1-d1-kickoff-pack-and-minutes-template.md`、`round-1-pmo-deliverables-index.md`、`round-1-risk-register-v1.md`、`round-1-staffing-confirmation.md`、`round-1-task-cards.md` |
| 产品经理 Pdm（1 份） | 1 | `r1-d1-d2-pm-deliverables.md` |
| 测试 Qa（4 份） | 4 | `r1-e01-env-acceptance-report.md`、`r1-e03-mock-llm-acceptance-cases.md`、`r1-e04-first12-scenarios.md`、`r1-test-strategy-and-acceptance-matrix-v1.md` |
| 后端 B（3 份） | 3 | `d1-e03-mock-llm-interface-draft.md`、`d2-b02-legacy-fixture-extraction.md`、`d2-sse-citation-current-state.md` |
| 系统架构师 Arc（4 份） | 4 | `r1-baseline-convergence-opinion.md`、`r1-guardrails.md`、`r1-mock-review-template.md`、`r1-p3-8-extraction-status.md` |
| 运维 Ops 主报告（1 份） | 1 | `R1-D1-D2-运维交付报告.md` |
| 后端 A 已提交技术文档（2 份） | 2 | `r1-e02-testdb-guardrails.md`、`r1-b03-pg-baseline-plan.md` |
| 基线主计划（1 份） | 1 | `round-1-iteration-plan.md` |
| **源文件合计（逐字节原文归档）** | **22** | — |
| PMO 收口材料（本分支新增） | 4 | `round-1-d1-d2-archive-manifest.md`（本文件）、`round-1-remaining-todos-closeout.md`、`round-1-def-e02-github-issues-draft.md`、`round-1-pending-branches-pr-and-push-plan.md` |
| **分支 `docs/iteration/` 文件总数** | **26** | 全部为 `.md` 文档 |

## 2. 22 份源文件逐份来源与 SHA-256 核对表

下表 SHA-256 在复制写入后立即逐文件重算核对一致（脚本断言 `bytes_equal == True`）。

| # | 分组 | 归档文件名（`docs/iteration/`） | 字节数 | 文件 SHA-256 | 原始来源 |
|---|---|---|---:|---|---|
| 1 | PMO（6 份） | `round-1-baseline-lock-v1.md` | 31,901 | `df8751c4ad894dcb674383dac544819655125d8da007342d05c3851835687033` | /home/trae/cold-team/iteration/pmo-d1-d2/round-1-baseline-lock-v1.md（与 PMO 工作区交付一致） |
| 2 | PMO（6 份） | `round-1-d1-kickoff-pack-and-minutes-template.md` | 68,998 | `5dce2ab77f3809c5a4ac62ee16a68ca140e0be5a27858107a506942133424d87` | /home/trae/cold-team/iteration/pmo-d1-d2/round-1-d1-kickoff-pack-and-minutes-template.md（与 PMO 工作区交付一致） |
| 3 | PMO（6 份） | `round-1-pmo-deliverables-index.md` | 25,399 | `8b4ed8cd0b86cd6ab11b17516665b41cde77694e90bad7f073c052b55d99feab` | /home/trae/cold-team/iteration/pmo-d1-d2/round-1-pmo-deliverables-index.md（与 PMO 工作区交付一致） |
| 4 | PMO（6 份） | `round-1-risk-register-v1.md` | 59,947 | `3802ecf33d76e96b0b1f4e94f636d16a31e3b317525784de9318d6c37b076716` | /home/trae/cold-team/iteration/pmo-d1-d2/round-1-risk-register-v1.md（与 PMO 工作区交付一致） |
| 5 | PMO（6 份） | `round-1-staffing-confirmation.md` | 36,417 | `513dbf409c021c3a34eb6ec9a1952bee97281fedb42867bcccb71616778356e5` | /home/trae/cold-team/iteration/pmo-d1-d2/round-1-staffing-confirmation.md（与 PMO 工作区交付一致） |
| 6 | PMO（6 份） | `round-1-task-cards.md` | 158,098 | `913e8d78340c5812f8b051c9352c98cc0d45abbb8ad7094f6339fcfe1d1d311a` | /home/trae/cold-team/iteration/pmo-d1-d2/round-1-task-cards.md（与 PMO 工作区交付一致） |
| 7 | 产品经理 Pdm（1 份） | `r1-d1-d2-pm-deliverables.md` | 114,932 | `6b877c0975713759c02fbef4ee7477cf2d381153001ae4403443c6308e3fdbe2` | git commit `09787e5546509ad1709f4a14ab23af20e2296282` 中 `docs/iteration/r1-d1-d2-pm-deliverables.md`（该分支后续快照 `e8f72da` 从工作区移除了此文件，原件字节完整保存在其父提交 `09787e5` 中） |
| 8 | 测试 Qa（4 份） | `r1-e01-env-acceptance-report.md` | 78,895 | `27314ceecf32ad6179a808ba93dd70b4849cb3afa9d4887030b5706390721870` | `/home/trae/cold-team/iteration/qa-d1-d2/r1-e01-env-acceptance-report.md`（与快照 `origin/trae/agent-daa28e292ea8a1b6` 字节一致） |
| 9 | 测试 Qa（4 份） | `r1-e03-mock-llm-acceptance-cases.md` | 56,005 | `d1ef20f88c01314996036d0553970783d1a87f6c1ce8158ef1da965a5877dbb1` | `/home/trae/cold-team/iteration/qa-d1-d2/r1-e03-mock-llm-acceptance-cases.md`（与快照 `origin/trae/agent-daa28e292ea8a1b6` 字节一致） |
| 10 | 测试 Qa（4 份） | `r1-e04-first12-scenarios.md` | 116,084 | `203e6ad6c290610b6e4170eff824f149f76a6e2e94cea5b8785396861b260480` | `/home/trae/cold-team/iteration/qa-d1-d2/r1-e04-first12-scenarios.md`（与快照 `origin/trae/agent-daa28e292ea8a1b6` 字节一致） |
| 11 | 测试 Qa（4 份） | `r1-test-strategy-and-acceptance-matrix-v1.md` | 40,108 | `eb8a4df21fdb86ed1f1e10721641490291cc7570f5cc9ac99e25cbf4b3c044b1` | `/home/trae/cold-team/iteration/qa-d1-d2/r1-test-strategy-and-acceptance-matrix-v1.md`（与快照 `origin/trae/agent-daa28e292ea8a1b6` 字节一致） |
| 12 | 后端 B（3 份） | `d1-e03-mock-llm-interface-draft.md` | 8,039 | `0012330b75341eee06db7aa825813d4cd187eec09e4947750fcb31ca847eac87` | `/home/trae/cold-team/iteration/be-b/d1-e03-mock-llm-interface-draft.md`（与快照 `origin/trae/agent-79490ecc38cdddcc` 字节一致） |
| 13 | 后端 B（3 份） | `d2-b02-legacy-fixture-extraction.md` | 83,905 | `d3f682206c1991776c584f4355c376143bb7534a78c872537b6675fea014bb87` | `/home/trae/cold-team/iteration/be-b/d2-b02-legacy-fixture-extraction.md`（与快照 `origin/trae/agent-79490ecc38cdddcc` 字节一致） |
| 14 | 后端 B（3 份） | `d2-sse-citation-current-state.md` | 68,510 | `9659fcda5655b204ddea2e87df3107ae3a223601f8fbb380788caae3e04b192c` | `/home/trae/cold-team/iteration/be-b/d2-sse-citation-current-state.md`（与快照 `origin/trae/agent-79490ecc38cdddcc` 字节一致） |
| 15 | 系统架构师 Arc（4 份） | `r1-baseline-convergence-opinion.md` | 38,963 | `15e407861618f82335bd43d9f8c480effe10d2eef7440ae17fda7c02dd019d5a` | `origin/trae/agent-59ec0c0ec07fd345`（tip `eb9406c187695da1673e01175140dbe57b835afa`）:`docs/design/r1-baseline-convergence-opinion.md` |
| 16 | 系统架构师 Arc（4 份） | `r1-guardrails.md` | 106,858 | `8f1012a1dc79d84e928dc3c7c5eea7acf44d13743146651fb1e9fb19e3bf4c0d` | `origin/trae/agent-59ec0c0ec07fd345`（tip `eb9406c187695da1673e01175140dbe57b835afa`）:`docs/design/r1-guardrails.md` |
| 17 | 系统架构师 Arc（4 份） | `r1-mock-review-template.md` | 36,615 | `73f2efb70738666f458b690cd4b98f59b44c1bf32a7dd1b4c11abf45e4203e19` | `origin/trae/agent-59ec0c0ec07fd345`（tip `eb9406c187695da1673e01175140dbe57b835afa`）:`docs/design/r1-mock-review-template.md` |
| 18 | 系统架构师 Arc（4 份） | `r1-p3-8-extraction-status.md` | 13,899 | `8c0c258cc347f5ae5d748aeced37c03628c36cd05d57718bbee5b3f979d9fcec` | `origin/trae/agent-59ec0c0ec07fd345`（tip `eb9406c187695da1673e01175140dbe57b835afa`）:`docs/iteration/r1-p3-8-extraction-status.md` |
| 19 | 运维 Ops 主报告（1 份） | `R1-D1-D2-运维交付报告.md` | 71,338 | `244ef58914d790b284c60de26edde8eb6ecc9a2ff7a2a4c6cb4910ce609cc43a` | `/home/trae/cold-team/ops-d1-d2/R1-D1-D2-运维交付报告.md`（与快照 `origin/trae/agent-1ca4c3d256d2f89b` 中版本字节一致） |
| 20 | 后端 A 已提交技术文档（2 份） | `r1-e02-testdb-guardrails.md` | 43,268 | `7346ac5916fd83703b32f1c0a0286a30e1bf6d1964bb7b2356f48a174a3811c8` | `origin/feat/e02-testdb-guardrails`（tip `0e53f74a18fc739ff4c92f529a61b1f7daaf76f5`）:`docs/design/r1-e02-testdb-guardrails.md` |
| 21 | 后端 A 已提交技术文档（2 份） | `r1-b03-pg-baseline-plan.md` | 34,932 | `7e53c9d03ef8a18711c49681f8ebbe4d82c1fecd50f6993bda48266498492a38` | `origin/feat/e02-testdb-guardrails`（tip `0e53f74a18fc739ff4c92f529a61b1f7daaf76f5`）:`docs/design/r1-b03-pg-baseline-plan.md` |
| 22 | 基线主计划（1 份） | `round-1-iteration-plan.md` | 263,680 | `4c52da2a92f626990ac91a16dcccc684c931c1096a97282e4d46fbd9e854752a` | `/home/trae/cold-team/iteration/round-1-iteration-plan.md` |

## 3. 边界项透明说明（后端 A 交付材料与“两份设计文档”）

1. **后端 A 的 2 份文档已收齐归档**：在 `origin/feat/e02-testdb-guardrails`（远端 tip `0e53f74a18fc739ff4c92f529a61b1f7daaf76f5`）上，后端 A 提交了 2 份 `docs/design/` 公开文档：
   - `r1-e02-testdb-guardrails.md`：《E-02 D1–D2 测试库护栏、连接生命周期最小修复与 PG skip 守门说明（后端 A）》，完整记录了完成范围、红→绿测试证据、PG `-count=1` 全绿与 `-count=2` 对拍报告、`DEF-E02-01`/`DEF-E02-02` 缺陷台账与参考守门脚本，**实质承载后端 A 的交付技术报告内容**。
   - `r1-b03-pg-baseline-plan.md`：《B-03 PG 检索基线测量执行计划与当前 `postgres` CI 基线确认》。
2. **独立《交付说明》单文件与独立《Draft PR 正文》单文件原稿未在可达共享存储中找到（如实标注，不伪造）**：后端 A 文档第 5 行提到本地导出补丁与 bundle“见交付说明”，但经核查：① `/home/trae/cold-team/` 全部公开子目录无该文件；② 全挂载点文件搜索无该文件；③ 所有本地 git 对象（blob 与 commit message 全量扫描）与远端分支无独立文件；④ GitHub 公开网页实测 `openCount=0, closedCount=15`，不存在 PR `#16` 或其它 `#16+` Issue（对 `#16`–`#30` 直接探测均返回 GitHub `404`）。因此本归档收录了后端 A 已提交的两份仓库文档，并在 `round-1-remaining-todos-closeout.md`（`TODO-R-03`）登记“由后端 A 补交独立原稿或确认以仓库文档+代拟稿为准”的待办；`round-1-pending-branches-pr-and-push-plan.md` §2.3 已提供可直接提交的 Draft PR 正文。
3. **“两份设计文档”覆盖说明**：为保证不遗漏任何公开设计文档，本次归档把**所有来源中的公开 `docs/design/` 设计类文档全部纳入**——既包括架构师 4 份中的 3 份 `docs/design/` 文档（`r1-baseline-convergence-opinion.md`、`r1-guardrails.md`、`r1-mock-review-template.md`），也包括后端 A 的 2 份 `docs/design/` 文档。无论“两份设计文档”特指其中哪两份，归档集中均已 100% 收齐。按收口要求统一放在 `docs/iteration/`（未保留 `docs/design/` 子目录），原文件路径已在第 2 节逐行记录。

## 4. 明确排除项与保密纪律（全程未读取/未复制私有内容）

| 排除类别 | 具体对象 | 本次处理事实 |
|---|---|---|
| 私有 `md/` 目录 | 任意位置下的 `md/`（含 `md/private-r1`、`md/r1-p3-8-decision-private.md`、`md/后端评审报告-2026-12-25.md` 等）及主仓历史中的旧 `md/` 文件 | **全程未读取、未修改、未复制任何 `md/` 文件**；归档分支工作树与 `DEV0` 一样不含 `md/` |
| 私有 ACL 目录 | `/home/trae/cold-team/acl-private/`（其中 `P3-8-技术事实提取-私有ACL.md` 权限 `0600`） | **排除整个 `acl-private` 目录，未打开或读取其中文件内容**（仅 `ls` 确认了文件名存在以避免误收；文件 SHA-256 引用自 Arc 公开状态页原文） |
| 其它私有备份目录 | `/home/trae/cold-team/private-backup/`（0700，含 `md/STATUS-BLOCKED.txt`）、`/home/trae/cold-team/ops-private/`（0700） | **未读取内容、未复制任何文件**（私有状态说明参考自 Ops 公开主报告中的描述） |
| 附件原件 | 平台上传的私有报告原件目录（`.attachments/`）或任何附件文件 | 未复制任何附件原件；核查了候选 git 分支树，`md` 与 `.attachments` 跟踪文件数均为 **0** |
| bundle / patch / diff / 压缩包大文件 | `r1-arc-d1-d2-deliverables.patch`、`r1-arc-p3-8-update.patch`、`feat-r1-g-04-ci-gates.patch`、`feat-r1-e-01-isolated-env.patch`、各 `*.diff`、`woodpecker-dev.bundle`、`bundle/woodpecker-dev.bundle`、`r1-ops-d1-d2-deliverables.tar.gz` | **全部排除，未放入归档文档，也未纳入分支 diff**。原始 patch 仍留在共享盘原目录供后续代码 PR 使用（见收口材料 c §4） |
| Ops 原始运行日志与未点名子脚本/JSON | `ops-d1-d2/evidence/*.log`、`selftest-results.json`、`rulesets/*.json` 与脚本源码、后端 B/A 本地导出的中间证据文件等 | 未放入 `docs/iteration/`（只收用户点名的公开交付文档），仍在原共享盘位置可访问 |
| Arc 旧版状态页快照 | 早期快照提交 `1b89b43` 中的旧版 `r1-p3-8-extraction-status.md`（178 行旧版） | **不采用旧版**；采用 Arc 分支最新 tip `eb9406c` 的 106 行公开定稿（Arc 定稿时主动将其精简为“不含子项明细”的公开版，经全文审读确认 0 个子项标题/原文） |
| 快照分支的非文档代码改动 | `origin/trae/agent-*` 分支中相对 `DEV0` 的差异（部分分支基于旧 `main@29e50da`，甚至删除 `schema_0004/0005` 或含 `web/` 改动） | **绝不合并快照分支整支代码**；只从中用 `git show <ref>:<path>` 提取指定公开 `.md` 文本，归档分支基线严格为 `origin/dev@748218c` |
| 含 P3-8 子项标题/原文的内容 | 任何包含 P3-8 子项标题、攻击条件细节或报告原文摘录的文件 | 已对全部 22 份候选 `.md` 逐文件扫描 P3-8 相关段落、编号模式与引用块；所有文件只含“P3-8”总包名、`SEC-R1-P38-NN` 脱敏编号或“禁止写入”的红线声明，**无 1 份含 P3-8 子项标题或报告原文，故 22 份公开源文件全部可安全归档**（另：本收口新增 4 份文档同样遵守该红线） |

## 5. 归档文档内部相对链接说明（原文不改字节的自然结果）

归档保留了 22 份源文件原字节，因此源文件原文中指向**未纳入本次归档目录的配套原始证据文件**的相对链接，在归档目录下不会解析到本地文件（这是“只收公开文档、不收日志/补丁/脚本原件”的正常结果，未篡改原文伪造链接）。脚本扫描结果如下：

| 归档文件 | 原文中存在但本次未一并归档的相对链接目标（仍指向源目录原位置） | 原始位置说明 |
|---|---|---|
| `R1-D1-D2-运维交付报告.md` | `evidence/cloud-network-survey.log`、`evidence/egress_check_script.log`、`evidence/github-survey.log`、`evidence/local-environment.log`、`evidence/md_backup_selftest.log`、`evidence/secret_validation_selftest.log`、`evidence/selftest-console.log`、`evidence/selftest-results.json` 等共 10 处 | `evidence/*` 等运维/测试配套原始日志仍保存在共享盘 `/home/trae/cold-team/` 对应角色的原目录下；如需在仓库内可点，后续由对应角色单独走 PR 评估是否入库脱敏证据包 |

各源文件**之间**的交叉链接（例如 QA 文档之间的 `./r1-*.md`、Arc `r1-guardrails.md` 中的 `(r1-baseline-convergence-opinion.md)`）因为 22 份文件统一归档在 `docs/iteration/` 同一目录下而**保持有效**。PMO 原 6 份文档互相之间的 `./round-1-*.md` 链接同样全部有效（本清单与 3 份收口材料的内部相对链接也已通过脚本自检，0 个断链）。

---

## 6. 归档后敏感内容扫描与边界自检结果

本清单随收口材料提交前，已对 `docs/iteration/` 下**全部 26 个 Markdown 文件**执行脚本化扫描，结果如下：

| 扫描项 | 方法 / 规则 | 实测结果 |
|---|---|---|
| P3-8 子项标题或报告原文 | 检查全部含 `P3-8`/`P38`/`SEC-R1-P38` 的行与上下文；匹配脱敏编号后接具体条目标题的表格/键值形态、`P3-8` 后带点分数字子编号形态、子项列举标题与原文摘录模式 | **0 处子项标题、0 处报告原文**。所有出现均为总包名 `P3-8`、脱敏编号 `SEC-R1-P38-01`～`05`、或“禁止写入公网”的红线规则说明；无一张子项数据表含实际条目 |
| 私有 ACL / 私有报告文件混入 | 检查分支新增文件路径是否含 `md/`、`acl-private`、`private-backup`、`.attachments`、`private` 文件，以及二进制/非 md 文件混入 | **0 个**。本分支相对 `origin/dev@748218c` 仅新增 `docs/iteration/*.md`，无其他类型或目录文件 |
| 私钥 / 令牌 / 活密钥 | 正则匹配 PEM 私钥块、GitHub PAT/OAuth token（`ghp_`/`github_pat_` 等）、JWT 结构串、活 API Key（`sk-` 长随机串） | **0 处命中** |
| URL userinfo（`scheme://user:pass@host`）与口令字段 | 扫描所有 URL userinfo 并逐条人工核对上下文；扫描 `JWT_SECRET`/`ENCRYPTION_KEY`/`PASSWORD=` 赋值 | 检出 10 处 URL userinfo 逐条核实全部为**公开测试夹具**（5 处为公开仓库 `.github/workflows/ci.yml` 原生公开 GitHub service 本地容器口令 `woodpecker:woodpecker` 指向 `127.0.0.1`；1 处 `git.example.com` 保留域名的清洗测试串；其余 4 处为迁移脏数据清洗假哨兵 `DIRTYSECRET`/`PAT123` 或错误口令负例 `postgres:wrong@127.0.0.1:1`）。口令字段全部为弱密钥拒绝启动的负例字面量（`password8`/`CHANGE_ME`/`123456789012345`）或环境变量引用，**0 个真实凭据** |
| 64 位十六进制串抽查 | 列出所有 64 位 hex 串核对是否可能是生成的 `ENCRYPTION_KEY` | 全部为公开文件 SHA-256 校验和（SQL 迁移哈希、语料快照哈希、bundle 文件 SHA-256），无密钥值 |
| 源文件完整性 | 22 份源文件复制后与原始来源逐文件比对 SHA-256 | **22/22 完全一致** |
| PMO 与新增收口文档链接 | 检查 4 份 PMO 文档间的交叉链接与本次 4 份收口/清单文档的内部及锚点链接 | **0 个断链、0 个悬空锚点**（仅 Ops 主报告原文指向未归档 `evidence/*` 等共享盘原文件的 10 个相对链接按原文保留，已在第 5 节如实列出） |
| `web/` 与迁移改动 | `git diff --name-only origin/dev...HEAD -- web/`、`git diff --name-only origin/dev...HEAD -- migrations/` | **两者均为 0 行输出** |
