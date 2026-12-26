# Woodpecker 下一批功能候选与推荐增量建议

- 文档版本：`v1.0`
- 编制日期：2026-12-26（Asia/Shanghai）
- 编制角色：产品经理（Pdm）
- 文档状态：产品建议稿，供仓库 owner、Arc、QA、Ops、PMO 评审签署；不替代 R1 `G-03` 范围基线
- 代码核验基线：`origin/dev = 96c7debb6dc2146f921a56b3a2b3568f3e49aacd`（下文简称 `DEV-96c7deb`）
- 对照分支与计划基线：`origin/main = e4d29daa9e960cda6e014c58b7c0a8b13ce58958`；原始 R1 计划基线 `DEV0 = 748218cbf93268b49878db714be52533218a5ef7`
- 依据文件：[CHANGELOG.md](../../CHANGELOG.md)、[README.md](../../README.md)、[R1 迭代计划](./round-1-iteration-plan.md)、[风险台账 v1.1](./round-1-risk-register-v1.md)、[Pdm D1–D2 预审交付](./r1-d1-d2-pm-deliverables.md)、[剩余待办收口](./round-1-remaining-todos-closeout.md)、[SSE 与引用现状核对](./d2-sse-citation-current-state.md)
- 保密与公开边界：本文不含 P3-8 子项标题、原文、利用条件或私有 ACL 文件内容，不含密钥与凭据，可按团队约定放入 `docs/iteration/` 跟踪

## 1. 判断依据与范围边界

### 1.1 核验方法与阅读约定

本次通过 `git ls-remote`、`git fetch origin dev` 与 `git fetch --unshallow` 获取完整远端历史，并用 `git archive origin/dev` 导出独立干净快照逐文件核对代码、SQL、CI workflow 与配置；同时用 `refs/pull/*/head` 和 GitHub 公开页面交叉核对 PR 合入状态，未修改远端分支、ruleset、tag 或当前工作区检出分支。本文中的代码行号均指 `DEV-96c7deb`。

证据与估算标签：

- `[代码核实]`：直接读取 `DEV-96c7deb` 源码、SQL、workflow 或配置，或执行只读 Git/SQL 文本核对得出。
- `[文档记录]`：来自计划、`docs/iteration/`、`CHANGELOG.md`、`README.md` 的书面结论；若与代码冲突，以代码事实为准并明确指出。
- `[估算—待评审]`：PM 按现有模块复杂度给出的粗人日与目标初值，需对应角色负责人在立项评审时确认，不等于已承诺排期。
- `[假设—待确认]`：环境或运营输入尚未提供时的默认假设，正文同时给出默认值与影响。

优先级口径：本文 `BP0` / `BP1` / `BP2` 指产品待办优先级，与 R1 计划 §6.4 的缺陷严重度 `P0` / `P1` / `P2` 完全分开。

- `BP0`：建议立即立项的唯一下一增量，仅 1 个。
- `BP1`：高优先候选，前置依赖满足后可进入 R1 后批次立项；同一优先级内按依赖和业务窗口排序。
- `BP2`：条件型候选，达到文中写明的产品触发条件后可升级为 `BP1`，否则延后。

“不改前端”的两层边界需要分清：

1. 用户约束为前端大改暂缓。本批 5 个候选全部不做页面、组件、布局、样式、文案或交互改造，交付形态为后端 API、MCP 工具输出、CLI、Prometheus 指标、告警配置与运维脚本。
2. R1 内部有更严的红线：`web/` 目录任何文件零字节改动，包含自动生成的 `web/src/api/openapi.json`、`web/src/api/schema.d.ts` 和 `web/nginx.conf`（见 [r1-d1-d2-pm-deliverables.md](./r1-d1-d2-pm-deliverables.md) §1.2）。`ci.yml` 的 `web` job 会执行 `swag init` 与 `npm run gen:api` 后检查这两份前端契约文件无 diff（[ci.yml](../../.github/workflows/ci.yml#L111-L121)）。因此，凡新增或改变带 swaggo 注解的 REST 路径、请求或响应字段的候选，在 R1 内落地都会撞上 `web/` 零改动红线；R1 准出后正常执行 `gen:api` 同步两份自动生成文件即可，不属于前端大改。

人日口径与 R1 任务卡一致：分列 `Pdm`（产品）、`Arc`（架构）、`Be`（后端）、`Qa`（测试）、`Ops`（运维），`Alg` 默认按 `0` 估算；常规站会、PR 互审与 PMO 日常统筹由既有角色预留承担，触发正式变更控制（CR）时再单列 `Pmo` 投入。`woodpecker` 代码审查按 R1 约定按 SLA 响应，不另计开发人日。

### 1.2 R1 范围基线与 origin/dev 真实现状

R1 计划（2026-12-28 至 2027-01-15，14 个有效工作日）定位为后端基线加固、真 PG/Redis 与故障验证、备份恢复与 RC 发布演练，候选版本为 `v0.2.0-rc.1`，不上生产、不改 `web/`、不打正式版 tag。

| 层级 | 任务范围 | 承诺口径与当前状态 |
|---|---|---|
| Must（20 项，准出硬承诺） | `G-01`–`G-04`、`E-01`–`E-04`、`B-01`–`B-07`、`Q-01`、`Q-03`、`R-01`–`R-03` | 产品已拍板全部纳入（[r1-d1-d2-pm-deliverables.md](./r1-d1-d2-pm-deliverables.md) §1.1）；P3-8 若产生新增 Must 修复，必须按等额置换或正式调整里程碑处理 |
| Should（1 项，条件启动） | `Q-02` 真实模型检索质量基线与阈值标定 | 已拍板为条件 Should、非 RC 硬门禁；D3 18:00 前模型连通、预算限额、合规语料、目标组合四项前置缺一即不启动，未按期完成走产品延期签署与 Release Notes 披露 |
| Stretch（1 项，条件试点） | `S-01` 工程自愈最小试点 | 默认不启动，D8 12:00 严格 Go/No-Go；触发 Arc 负载互斥、Ops/缺陷池不足等任一条件即不启动 |

`[代码核实]` 截至本次核验，`origin/dev` 与 R1 归档文档写作时点（`748218c` / 12-26 中午）相比已经发生变化，下一批规划必须基于以下最新事实：

| 事项 | `DEV-96c7deb` 实测事实 | 对 R1 与候选判断的影响 |
|---|---|---|
| PR 与远端分支 | 远端有 `refs/pull/1/head` 至 `refs/pull/19/head` 共 19 个 PR head 引用，全部已是 `origin/main` 或 `origin/dev` 祖先；GitHub 页面抽查（#15–#19）均为 Merged。未发现携带未合入代码的在途 PR | 归档收口材料里“等待推送建 PR”的描述已过时；但大量 R1 代码补丁仍只存在于仓内 `.patch` 文件或文档中，未应用进主代码 |
| PR #15 与 `main`/`dev` 祖先 | `73d89f2`（PR #15 head）同时是 `origin/main` 与 `origin/dev` 祖先；但 `origin/main` 不是 `origin/dev` 祖先，`git rev-list --left-right --count origin/main...origin/dev` = `2  7` | `main` 比 `dev` 多 `e4d29da`（PR #17 合并）与 `dded882`（PR #19 合并）两个合并提交，仍需一次 `main → dev` 同步回合才能满足 G-01 完整收敛 |
| 快照分支与 `web/` 历史事实 | Arc 裁决明确禁止直接合入的快照提交 `591c47a`（`trae/agent-c6c166…` head）已合入 `origin/dev`（`8028d66`），并已成为 `origin/main` 祖先。`DEV0..origin/dev` 区间唯一触碰 `web/` 与 `README.md` 的提交就是 `591c47a` | 相对 `DEV0`，`web/nginx.conf`、`web/src/api/openapi.json`、`web/src/api/schema.d.ts` 三个文件已被改动并进入两条主分支，属已发生的历史事实。下一批按“最新 `origin/dev` 起 PR 不再新增 `web/` diff”执行，同时 PMO/Arc 需在 G-01 复核中如实记录该偏差 |
| README 断链变化 | `591c47a` 已删除原 `README.md` 中 3 处指向 `md/` 的链接并补充 MCP/契约说明。按 R-02 核心规则近似预扫 `DEV-96c7deb` 全部非 `testdata` 的 40 个 `.md` 文件，未发现相对路径断链 | 不能把归档文档“README 有 3 处断链”当现状重复写任务；但正式 `scripts/check_markdown_links.py` 尚未入库，R-02 仍须以正式脚本与坏链负向用例验收 |
| 仓内跟踪的交接产物 | 根目录 4.88 MB `woodpecker-dev.bundle` 已移除，但 `bundle/woodpecker-dev.bundle` 仍被跟踪；`.gitignore` 只有 `md/` 与 `/.attachments/`，没有 `*.bundle`。根目录还跟踪了 `r1-arc-d1-d2-deliverables.patch`、`r1-arc-p3-8-update.patch`、`ops-r1-d1-d2/` 交接目录与 277 KB 的 `woodpecker_software_team_plan.md` | `G-01` bundle untrack 与 `.gitignore` 尚未完成；`R-02`/`G-02` 应裁定这些补丁、交接目录和过期团队计划稿的去留，避免后续协作者误把 `.patch` 当已生效代码 |
| 已合入代码的 R1 工作 | `schema_0004`/`0005` 与 PR #15 评审修复已在；E-02 的 `_test` 库名拦截、连接池关闭、按 DSN 单次迁移，以及 `DEF-E02-01`（metrics 测试跨轮污染）、`DEF-E02-02`（清表 40P01 有界重试）已通过 PR #18 合入 | `E-02` 不是“从零未做”，但只完成了部分范围，不能把整卡标成 Done |
| 尚未合入代码的 R1 Must | `ci.yml` push 仍只监听 `[main]`，无 `workflow_dispatch`、无 `postgres-rewrite`、无 `api-e2e`；`e2e.yml` PR 路径仍含 `internal/**`、`cmd/**` 等。`scripts/check_pg_test_skips.py`、`Makefile` 的 `integration-pg`/`api-e2e`、`tests/` 目录、`scripts/deploy/compose-backup.sh`、三份 R-02 手册均不存在。`mock-llm` 仍是恒单位向量与固定 rerank 分（[mockllm.go](../../internal/mockllm/mockllm.go#L149-L174)）；`upgrade.sh` 缺备份时仍 warn 后继续（[upgrade.sh](../../scripts/deploy/linux/upgrade.sh#L261-L277)）；`release.yml` 无 dry-run 与 `SHA256SUMS` 且顶层 `contents: write` | 20 项 Must 中的绝大部分生产/测试改造与全部 CI、E2E、故障、备份恢复、RC 演练工作仍在 R1 前方。本批任何新功能插入 R1 都会直接争抢这批 Must 的人力与评审通道 |

R1 角色产能基准（[round-1-iteration-plan.md](./round-1-iteration-plan.md) §2.2，后端已恢复 2 人）与本文“挤占”判断直接相关：

| 角色 | 14 个工作日承诺产能 | Must 已知负载 | 剩余缓冲与使用纪律 |
|---|---:|---:|---|
| `Be`（2 人） | 28.0 人日 | 15.3 人日 | 扣除会议/互审预留 4.6 人日后，缺陷专项池为 `8.1`（不启 Q-02）或 `7.7` / `7.3`（启 Q-02，无 Alg 替代取低档）人日，专款用于 Must 新暴露缺陷，不能默认挪给新功能 |
| `Qa`（1 人） | 14.0 人日 | 10.4 人日 | 非计划复测/回归机动仅 `2.4`（未启 Q-02）或 `1.6`（启 Q-02）人日 |
| `Ops` | 8.4 人日（基准 ≥0.6 FTE） | 6.7 人日 | 环境突发余量仅 `0.9` 人日（未启 Q-02）或 `0.5` 人日（启 Q-02），且 D1–D3、D5–D6、D9、D11–D13 为峰值窗口 |
| `Arc` | 5.6 人日（≥0.4 FTE） | 3.5 人日 | 无 Alg 且启动 `Q-02` 时总负载达 5.0 人日，与 `S-01` 互斥，机动仅约 0.6 人日 |
| `Pdm` | 5.6 人日（≥0.4 FTE） | 2.4 人日 | 缓冲 `2.4` 人日（未启 Q-02）或 `1.2` 人日（启 Q-02）；P3-8 签署与 `Q-02` 运营点决策优先占用 |

下文每个候选的“是否挤占 R1 Must”均按两种口径同时回答：

- 推荐排期口径：按本文建议放在 R1 M4 准出之后（或满足文中写明的 R1 完成前置后）启动与合入，是否占用 R1 Must 承诺人日或修改其验收口径。
- 强塞 R1 窗口口径：假设在 R1 当前窗口内并行开发、合入并作为交付承诺，对具体 Must 任务、CI 门禁和角色缓冲的冲击。

### 1.3 CHANGELOG、README 已知限制与代码事实校准

`CHANGELOG.md` 的 `未发布` 段已记录 SSRF 出站收敛、敏感文件排除不可覆盖、符号链接防护、弱密钥拒绝启动、`TRUSTED_PROXIES`、知识库向量模型装配修复、关键词一路重写、`params.min_similarity` 与 `params.min_relevance` 阈值、零命中不调模型、查询改写、引用解析与 `reset` 帧、迁移校验和等能力，并列出 5 项 BREAKING 升级注意（`FETCH_ALLOW_CIDRS`、`TRUSTED_PROXIES`、无 checksum 旧库一次性回填、删除 `seed-prod`、prompt v3）。`0.1.0` 已包含双管理员分域、成员/用户组/全员可见、三源摄取、混合检索与引用问答、模型覆盖、MCP、审计与功能开关（[CHANGELOG.md](../../CHANGELOG.md#L6-L53)）。下一批候选不把这些已交付能力当成新需求重提。

`README.md` 当前“已知限制”列出 4 类边界（[README.md](../../README.md#L182-L187)）：默认 SQLite 测试、`TEST_DSN` 切 PG；模型连通性测试双模型串行冷启动可能超客户端超时；引用事件在落库后才发送、断连时正文保留原始 `[n]`；50 条候选上限（已有 `truncated` 提示）与邮件无 outbox 自动重试。

除了 README 已写明的限制，本次代码核对还确认以下直接影响候选定义与 R1 执行的细节：

| 主题 | 代码核实的事实 | 产品含义与影响 |
|---|---|---|
| 查询改写的 `MIN_RUNES` 只约束单句路径 | `SearchService.rewrite` 在有 `history` 时调用 `RewriteWithContext`（[search.go](../../internal/service/search.go#L268-L274)）；`RewriteWithContext` 在存在完整问答历史且 `isFollowUpQuery(q)` 为真时直接进入改写与缓存分支，不调用 `shouldRewriteQuery`（[query_rewrite.go](../../internal/service/query_rewrite.go#L170-L182)）。只有无完整历史或非追问句才回落 `Rewrite`，受 `MinRunes`（默认 10）和汉字占比 ≥1/3 约束（同文件 `:216-219,281-295`） | `[代码核实]` 在 `QUERY_REWRITE_ENABLED=true` 且有 ≥1 轮完整历史时，5 字的「那第二种呢」因命中追问标记会触发改写，不受 `MIN_RUNES=10` 限制；`QUERY_REWRITE_ENABLED=false` 默认时两条路径都不触发。R1 `Q-01` 任务卡若写成“在默认 `MIN_RUNES=10` 下不会触发”并据此写断言，会写出假失败或错误手册口径。建议立即提示 PMO/Arc/QA 在 D5 签署时把单句触发与多轮追问触发分开表述（见 §5） |
| 改写缓存键不含知识库与模型条目 | 单例 `QueryRewriteService` 在 API 启动时按全局 env 构造（[main.go](../../cmd/server/main.go#L320-L325)）；单句缓存键仅为 `q`（`query_rewrite.go:221`），多轮键为 `q + 最近一轮问答`（`:181`），均不含 `kb_id`、模型 `entry_id` 或模型参数 | 同一字符串在不同知识库间共享缓存；管理员在线更换全局默认 chat 模型条目后，TTL 内仍可能返回旧模型生成的改写结果。NB-2 必须把策略命名空间与 `model_entry_id` 纳入缓存隔离，preview 路径不使用旧缓存 |
| 改写超时指标重复计数 | `drain` 在 `rctx.Done()` 时记一次 `query_rewrite/timeout`（`query_rewrite.go:263`），`RewriteWithContext` 收到 `drain` 错误后又记一次同标签（`:200-203`）；另外 `RewriteWithContext` 对非 `context.DeadlineExceeded` 的 drain 错误也统一打成 `timeout` 标签 | 现有多轮改写 `timeout` 失败指标在部分路径一次请求计 2 次。NB-4 新增正交调用计数时按每次调用终态只记一次，并顺手修复该重复计数缺陷（附修复前失败测试） |
| 混合检索仅暴露 RRF 分 | `hybridSearchSQL` 内部分别算 `vec.rank`、`kw.rank` 和 RRF `score`，但最终只返回合并后的 `score`（[search.go](../../internal/repo/search.go#L62-L98)）；`SearchResult` 已有 `reranked`、`truncated`、`candidate_limit` 字段（[search.go](../../internal/service/search.go#L87-L104)），单条结果只有最终 `score` | 已有能力包括结果是否 reranked、候选是否截断与阈值配置；缺的是“每个候选在哪一阶段被过滤/排序靠后、定向文档为什么没进来”的过程解释。NB-1 在保留这些已有字段的基础上补诊断，不推翻现有 `/search` 契约 |
| 点踩反馈语义与时间字段 | 实际界面与管理列表文案为 `1 答案不相关 / 2 引用错误 / 3 内容过时 / 4 其他`（`FEEDBACK_REASON_LABELS` 与 [admin.go](../../internal/repo/admin.go#L171-L174)），但 `model.Feedback` 常量注释和 `schema.up.sql:333` 注释写的是另一套语义。`UpsertFeedback` 冲突时只更新 `reason/comment`，不更新 `created_at`（[conversation.go](../../internal/repo/conversation.go#L473-L480)），列表排序与近 7/30 天统计仍用 `created_at`。他人反馈正文只对 `tenant_admin` 开放（`/admin/platform/feedbacks`），`sysadmin`/`ops_viewer` 只能看不含正文的聚合（[router_routes.go](../../internal/handler/router_routes.go#L257-L282,L284-L328)） | NB-1 坏例原因标签沿用前端/管理端现行 1–4 文案，不改历史 SQL 注释；时间口径新增 `last_feedback_at` 快照字段，不改现有反馈统计定义；坏例详情默认严格沿用 `tenant_admin` 可见边界，不向 KB owner 扩大他人提问可见性 |
| MCP 问答的会话残留与引用编号 | MCP `ask` 每次 `CreateConversation` 新建持久会话且不清理（[sse.go](../../internal/mcpserver/sse.go#L287-L294)、[tools.go](../../internal/mcpserver/tools.go#L88-L91)）；`read` token 因 `RequireTokenWrite` 拦截一切非 GET 方法而在建会话时收到 403 `TOK_003`（[auth.go](../../internal/middleware/auth.go#L241-L255)）。Web 端用 `buildCitationSeqMap` 把正文 `[source_index]` 映射到展示 `seq`（`web/src/lib/chat-events.ts:183-193`、`markdown.tsx:228-230`），但 MCP 客户端 `Citation` 不解析 `source_index`（`sse.go:86-94`），正文原样输出 `res.Answer`、引用行却写 `ct.Seq`（`tools.go:105-110`） | 正文只引用 `[2]` 时，Web 徽标显示 `[1]` 并对应正确来源，MCP 文本却是正文 `[2]`、下面引用行写 `[1]`，Agent 无法正确追溯。MCP 部分答案分支还会把错误码吞成中文前缀文本。以上构成 NB-3 的真实痛点 |
| 引用的持久化快照机制 | `message_citations` 存 `snippet`、`file_path`、行号等快照字段，`document_id`/`chunk_id` 无外键（[schema.up.sql](../../migrations/schema.up.sql#L311-L326)），`feedbacks` 与引用对 `message_id` 是 `ON DELETE CASCADE`（`:313,331`） | 文档重建索引删除旧 chunk（如 `internal/repo/document.go:242`）不会级联删掉历史引用正文快照，这一点设计正确；坏例与检索上下文新增表也必须遵守“删会话即级联清理、不私留用户内容”的原则 |

### 1.4 明确排除与不予重复立项的范围

1. 三项已签署接受的风险（按用户本次指令明确排除）：
   - 无服务端登出：不设计服务端会话黑名单/登出失效改造，也不在任何候选验收中要求登出后旧 JWT 立即失效。
   - API Token 不随密码重置吊销：不改动 `APIToken` 不受 `users.token_version` 约束的现状（[api_token.go](../../internal/model/api_token.go#L11-L13)）；任何候选的风险兜底都不得依赖“重置密码自动吊销 Token”，只能使用 Token 过期时间、主动吊销、scope 最小化与限流审计。
   - 双管理员互管：不放开或重构 `sysadmin` 与 `tenant_admin` 互斥及互管边界；保留现有 `adminctl` break-glass 与最后管理员并发保护。
2. 前端大改：不做 Web 页面/组件/交互/样式重构，不修 `web/e2e` Playwright 历史漂移用例，不在本批候选中夹带 UI 需求。后 R1 阶段仅允许后端接口变更伴随仓库既有 `gen:api` 自动更新 `openapi.json`/`schema.d.ts`。
3. R1 未完成的 Must 与已排 Should/Stretch 不包装成新候选：CI 门禁拓扑、测试库护栏收尾、mock 故障注入、API 黑盒与故障演练、迁移矩阵、SSE 二次越界与状态机不变量、确定性检索下限、查询改写触发口径文档、安全矩阵、备份 fail-closed 与首次恢复演练、release dry-run 与 `rc` tag 演练，全部属于当前 R1 内存量承诺，下一批候选只把它们作为前置条件，不重复计为新功能。
4. R1 明确非目标且本批无充分理由推翻的项：PDF/Office 新解析格式、多租户计费/配额、新向量数据库、突破现有 50 条候选的深度分页、邮件 outbox 自动重试、新 CLI/桌面产品形态、OIDC 新流程、`ENCRYPTION_KEY` 在线轮换、大规模性能压测调优、`S-01` 自愈试点扩大化。`S-01` 是否转为后续工程能力只应在 R1 D8/D13 复盘数据出来后另行决策，不预占本批候选。
5. P3-8 私有未公开子项的边界：公开文档只证实 5 个子项已完成技术事实提取（[r1-p3-8-extraction-status.md](./r1-p3-8-extraction-status.md)），正式签署结论在私有 ACL 表中。本文不读取、不推断、不公开其余子项；除了用户明确点名的三项已接受风险外，若私有签署表中还有“延期 R2”结论的子项，须由 Pdm 对照私有表另行核对排期，不能默认并入本文候选。

## 2. 候选总览与优先级

### 2.1 候选索引

以下 5 个候选按用户给出的四个优先方向组织（知识库与检索质量 2 个、权限与协作 1 个、可观测性 1 个、部署运维体验 1 个），编号使用 `NB-`（Next Batch），避免与 R1 `Q-02` 语料包代号 `C1` 或 Must 任务 ID 混淆。

| 编号 | 方向 | 候选名称 | 产品优先级 | 核心价值 | 总工作量（跨角色人日） | 推荐排期是否挤占 R1 Must | 强塞 R1 窗口是否挤占 |
|---|---|---|---|---|---:|---|---|
| `NB-1` | 知识库与检索质量 | 检索可解释诊断与点踩坏例回归工具 | `BP1`（检索质量域内首选） | 回答“文档明明在库里为什么搜不到/没引用”；把点踩从一次性反馈变成可回放、可导出金标的回归样本 | 11.0 | 否（R1 M4 后启动） | 是，高冲突 |
| `NB-2` | 知识库与检索质量 | 库级查询改写策略与运行时总开关 | `BP2`（满足触发条件升 `BP1`） | 把全局 env 一刀切、重启才生效的查询改写变成按库可控、可预览对比、平台可随时急停的运行策略 | 7.8 | 否（R1 `Q-01` 冻结且 M4 后启动） | 是，极高冲突且污染 Q-02 |
| `NB-3` | 权限与协作（含 MCP 引用可追溯） | MCP 最小权限问答与引用一致性 | `BP1`（独立性强） | 给 IDE Agent 专用 `qa` scope，不授予写库权限也能问答；消除会话残留、多轮断上下文和正文/引用编号错位 | 10.6 | 否（R1 M4 后启动） | 是，高冲突（仅引用标签小修除外） |
| `NB-4` | 可观测性 | RAG 业务终态与摄取可观测性及告警外发 | `BP0`（本批唯一推荐下一增量） | 让 HTTP 200 内的问答失败、零命中根因、rerank 静默降级、摄取全败零积压变得可见，并让告警真正发到外部接收端 | 12.2 | 否（R1 M4 后合入代码；可选 M4 前纯文档预审） | 是，高冲突 |
| `NB-5` | 部署运维体验 | Compose 安全升级预检与可验证周期备份 | `BP1`（依赖 R-01/R-03 产物） | 升级前先只读体检（禁止误触自动迁移）、预拉镜像、停机窗口内强制备份与显式迁移；定时备份并自动恢复到隔离环境验证 | 12.0 | 否（R-01/R-03 合入并 M4 后启动） | 是，极高冲突 |

### 2.2 为什么推荐顺序是 NB-4 → NB-1，而不是把检索质量候选排在代码开工第一

检索质量是业务目标上的第一优先方向，`NB-1` 在检索质量域内排第一。但“业务价值优先”不等于“度量工具尚未就位就先调线上检索参数”：

- R1 大概率按保守配置交付 RC：`QUERY_REWRITE_ENABLED=false`、默认 `max_distance=0.85`（约 `min_similarity=0.15`），真实模型阈值未经标定时会按 Pdm 已拟定的披露文案明确说明（[r1-d1-d2-pm-deliverables.md](./r1-d1-d2-pm-deliverables.md) §1.3.3）。进入真实语料试点后，最先需要看清的是零命中率及根因、rerank 降级率、SSE 业务失败率。
- 当前 Prometheus 只能看到这些事件的局部投影，告警不会外发（证据见 §3 `NB-4` 与 §4）。`NB-4` 上线后，`NB-1` 在回放对比前后、以及后续 `NB-2` 在按库开启改写时，都有统一的线上质量信号与告警兜底来判断改动是否引入了回归。
- `NB-4` 不依赖外部模型 API Key、GPU、算法人力或 SQL 迁移，也不新增 REST Swagger 路径；`NB-1` 的真实语义阈值标定仍依赖可用模型与金标，`NB-3` 依赖 R1 `B-04` 最终帧契约，`NB-5` 依赖 R1 `R-01`/`R-03` 尚未合入的产物。综合业务依赖与当下可交付确定性，`NB-4` 先行的成本最低、对后续所有候选都有正向复利。

建议的 R1 后落地顺序与条件分支：

```text
R1 M4 准出（v0.2.0-rc.1 演练与验收完成、main 与 dev 收敛）
  └─> NB-4（RAG 业务终态与摄取可观测性及告警外发，BP0，唯一下一增量）
        ├─> NB-1（检索诊断与坏例回放，BP1，检索质量主线）
        ├─> NB-3（MCP qa scope 与引用一致性，BP1，若团队 MCP 接入紧迫可与 NB-1 按窗口二选一先排）
        ├─> NB-5（Compose 安全升级与周期恢复自检，BP1，在首次真实生产/准生产升级前完成即可）
        └─> NB-2（库级改写策略，默认 BP2）
              升 BP1 条件（满足其一）：R1 Q-02 已产出改写正收益数据但受全局开关限制难以上线；
              或 ≥3 个活跃知识库明确提出互不相同的改写/追问触发需求且平台管理员愿意提供运行时总开关兜底。
```

若 `R1` 在 D2 的 P3-8 签署中新增 Must 安全修复，或在 M1/M2 出现缺陷池透支，本文所有 `NB-*` 的后移都无需 CR（它们本来就不在 R1 Must 内）；只有试图提前拉入 R1 才需要走等额置换 CR。

### 2.3 角色人日汇总

| 编号 | `Pdm` | `Arc` | `Be` | `Qa` | `Ops` | 合计（人日） | 建议主力投入形态 |
|---|---:|---:|---:|---:|---:|---:|---|
| `NB-1` | 1.0 | 0.8 | 6.5 | 2.5 | 0.2 | 11.0 | 后端 1 人主力（检索/仓储方向），QA 约半量配合，产品与架构评审把关；Alg 非必需 |
| `NB-2` | 0.6 | 0.5 | 4.5 | 2.0 | 0.2 | 7.8 | 后端 1 人独立承担，QA 半量集中验收；需 R1 `Q-01` 口径已冻结 |
| `NB-3` | 0.8 | 0.6 | 6.0 | 3.0 | 0.2 | 10.6 | 后端 1 人主力（Chat/MCP/中间件），QA 真 PG + 双副本限流矩阵 |
| `NB-4` | 0.6 | 0.6 | 5.5 | 3.0 | 2.5 | 12.2 | 后端 1 人 + Ops 深度协作（监控栈、规则、Alertmanager），QA 黑盒与告警链路验收 |
| `NB-5` | 0.4 | 0.6 | 4.0 | 3.0 | 4.0 | 12.0 | 后端与 Ops 约 1:1 投入，QA 用隔离 Docker 环境做破坏性升级/恢复演练 |

`[估算—待评审]` 上述人日包含对应角色编写单元测试、集成测试和文档的工作量；不含 R1 Must 存量任务本身、不含真实模型 API 费用、不含前端页面开发。实施前由 `Arc`、`Ops`、`QA` 负责人按立项时最新 `origin/dev` 代码复核报价。

## 3. 候选详述

### 3.1 NB-1 检索可解释诊断与点踩坏例回归工具

**用户故事**：作为平台管理员（知识库质量运营负责人），我希望在确认点踩坏例时能回看模型当时看到的检索上下文、对“某篇文档为什么没被召回”做逐级诊断，并用当前索引对候选阈值参数做同向量 A/B 回放和导出金标，以便在改动线上检索参数前拿到可复算的证据，而不是凭感觉调 `min_similarity` 或 `min_relevance`。

**目标用户与场景**

| 角色 | 熟练程度、频率与决策权 | 典型场景与痛点 |
|---|---|---|
| 平台管理员 `tenant_admin`（主要决策者） | 熟悉模型参数与知识库运营；每周质量巡检或模型换型时使用；有权决定知识库参数与模型条目配置 | 现有 `/admin/platform/feedbacks` 只能看被点踩回答摘要、`reason` 与 `comment`（[admin.go](../../internal/repo/admin.go#L162-L180)），看不到模型当时检索到的其余 Top-5 切片，也分不清是文档没索引好、模型条目不一致、阈值太严还是 rerank 截断 |
| 知识库 owner / editor（非 `tenant_admin`） | 熟悉库内文档内容；上传文档或调优阶段高频自助排查；无权看其他用户的私有提问与反馈正文 | 自己测试“明明上传了这份手册，为什么搜不到某节内容”时，`/search` 只返回命中项，返回空列表或结果不符预期时没有任何排查线索 |
| 后端研发 / 模型质量协作者（无生产管理权限） | 通过管理员导出的脱敏金标 JSONL 离线复算与定位 SQL/排序问题；无线上参数修改权 | `Q-02` 金标只有公开白名单语料约 40 题，缺少来自真实使用的坏例子集；每次复盘坏例都靠手工复制对话和参数拼临时脚本 |

**范围定义（做什么）**

1. 轻量检索上下文快照（覆盖所有新生成的持久化 assistant 消息）
   - 记录真正送入模型 prompt 的最终 Top-5 检索命中（当前 `chatTopN = 5`，[chat.go](../../internal/service/chat.go#L19)），而不只是被正文引用、最后落进 `message_citations` 的子集。
   - 独立 1:1 旁表（建议名 `message_retrieval_contexts`），`message_id` 主键并外键引用 `messages(id) ON DELETE CASCADE`，`kb_id` 外键引用 `knowledge_bases(id) ON DELETE CASCADE`；字段包括：`question` 对应的检索词快照（`original_query` 不冗余存储用户问题全文，读取时按消息前序 user 消息关联，`rewritten_query` 单独存）、`rewrite_status`（`disabled` / `not_matched` / `applied` / `cache_hit` / `fallback_timeout` / `fallback_error`）、`embedding_entry_id` 与维度、生效 `max_distance` / `min_similarity`、`rerank_entry_id`（可空）与 `min_relevance`（可空）、`reranked`、`search_duration_ms`、`hits` JSONB。
   - `hits` 最多 5 项，每项含 `chunk_id`、`document_id`、`rank`、`rrf_score`、`rerank_score`（可空）和最多 500 字符的 `snippet` 快照，单行 JSONB 硬上限 16 KB。只记 5 项且随消息级联删除，写入开销有明确上界。
   - 写入语义：上下文旁表写入失败不得让正常问答失败、不得改变 SSE 帧序列或延迟到超时；记独立内部失败计数并打告警日志（接入 `NB-4` 的指标告警风格）。`interrupted=true` 的 partial 消息若已有部分检索上下文可写，则标记 `partial_context=true` 或如实记录当时已确定的 `hits`；零命中固定回复也记录 `hits=[]` 与当时的检索配置，便于解释为何零命中。
   - 历史存量消息不回填（无 `hits` 时返回 `context_available=false`，UI 不存在也能由 JSON 字段明确表达）。

2. 检索解释与目标文档探针接口（只读诊断，不改线上结果）
   - 新增 `POST /api/v1/kbs/:kb/search/explain`。权限：通过 `KBAccess` 的库 `editor` / `owner` 或管理管理员（`middleware.Admin()`），普通 `member` 与全员可见库的非成员访客返回 403；支持 JWT 或 `full` scope API Token（`read` token 调 POST 沿用现有 `RequireTokenWrite` 返回 403 `TOK_003`，不改该中间件）。按用户做 20 req/min 限流。
   - 请求字段：`query`（必填，去空白后 1–500 rune，与现有检索长度上限一致）；`min_similarity`（可选，0–1，覆盖本次诊断的向量相似度下限，不写回模型条目）；`min_relevance`（可选，有限浮点数，覆盖本次诊断的 rerank 截断分）；`disable_rerank`（可选 bool，默认 `false`）；`target_document_id`（可选正整数，必须与 `kb` 内现有文档对应）；`target_chunk_id`（可选正整数，若与 `target_document_id` 同时给出，必须属于该文档，否则 422 `VALIDATION_FAILED`）。
   - 明确不支持在 `explain` 中临时更换 `embedding` 模型条目或修改候选数上限：更换向量模型会改变向量空间，必须先按现有产品流程换模型并重建索引（[README.md](../../README.md#L123)）；`candidate` 仍固定为 50。
   - 响应结构：
     - `config`：本次生效的 `embedding_entry_id`、`dim`、`min_similarity`、`max_distance`、`rerank_entry_id`、`min_relevance`、`query`、`rewritten_query`、`rewrite_status`。
     - `funnel`：向量阈值内候选数、关键词复核通过数、合并后候选数（≤50）、rerank 后剩余数、按线上问答口径截取 Top-5 的数量。
     - `candidates`：进入混合候选集的条目（最多 50 条），每条含 `chunk_id`、`document_id`、`file_path`、行号、`snippet`（≤500 字符）、`vector_rank`、`vector_distance`、`keyword_rank`、`rrf_score`、`rrf_rank`、`rerank_score`（未执行精排时为空）、`final_rank`（未进入最终结果时为空）、`excluded_by`（`none` 或 `min_relevance`）。
     - `target_probe`（传入目标文档或分块时返回）：先给出整个目标文档在当前检索口径下的首个未通过阶段分布计数（SQL 按文档内分块聚合），再给出不超过 5 个示例 `chunk_id` 与对应实测值和阈值。阶段枚举覆盖并严格按漏斗先后取第一个失败原因：`document_not_ready`（文档或目标文件状态非 ready）、`no_chunks`（无分块）、`embedding_entry_mismatch`（分块 `embedding_entry_id` 与当前解析模型不一致，说明覆盖模型后尚未重建索引）、`vector_dim_mismatch`、`vector_distance_above_threshold`（返回该组最小距离与 `max_distance`）、`keyword_keep_not_satisfied`（关键词阶段未过复核；若该分块本可走向量路命中则单独标注 `satisfied_by_vector=true` 而不是误报未召回）、`beyond_candidate_limit`（在向量或关键词分支内排名超出 50 候选截断，返回其分支内名次与候选数）、`rerank_floor_filtered`（进入精排但低于 `min_relevance`，返回最高分与阈值）、`below_requested_top_n`（进入精排保留集但排在请求名次之外）。对单个 `target_chunk_id` 给出精确的单分块判定与距离/名次；若指定分块不在库中或不属于该 KB 返回 404（不泄露其他库分块存在性）。

3. 点踩坏例快照、标注与生命周期
   - 新表 `badcase_snapshots`（名称实施时由 Arc 确认），以 `message_id` 为唯一键（`UNIQUE(message_id)` 即可：现有代码只有会话属主本人能点踩，`c.UserID != userID` 返回 404，见 [chat_feedback.go](../../internal/service/chat_feedback.go#L25-L31)），外键 `message_id`、`kb_id` 均为 `ON DELETE CASCADE`。
   - 快照内容：问题正文与点踩回答正文快照（来自生成/反馈时数据库已提交内容）、当时 `message_citations` 引用快照、`message_retrieval_contexts` 完整检索上下文快照（若有）、当时的 `prompt_version`、`model_entry_id` 和解析到的检索阈值/模型条目配置、`reason`、`comment`、`first_feedback_at`、`last_feedback_at`、`feedback_active`（bool）、`source_feedback_id`（普通数值列，不对 `feedbacks` 建外键）、标注字段（`retained` 默认 `false`、`expected_document_id` 可空、`expected_chunk_ids` JSONB 可空且最多 10 个、`expect_no_answer` 默认 `false`、`note` 最长 500 rune）、`created_at` 与 `expires_at`。
   - 原因文案统一采用现行前端和管理端口径 `1 答案不相关 / 2 引用错误 / 3 内容过时 / 4 其他`，不采用 `model` 常量旧注释里的名称；本候选不修改 `schema.up.sql` 或 `schema_0005` 的历史列注释。
   - 状态流转规则（直接回应 `UpsertFeedback` 覆盖时间戳与 `B-04` 重生成清反馈的现状）：
     - 首次点踩：同事务写入或更新坏例快照，`feedback_active=true`，`first_feedback_at` 取本次值，`last_feedback_at` 取当前时间；若重复点踩已有行，保留原 `first_feedback_at` 但刷新 `last_feedback_at` 与快照内容/原因。
     - 修改原因或补充说明：沿用 `Feedbacks` 覆盖语义，`last_feedback_at` 更新，`feedback_active=true`。
     - 用户主动撤销点踩（`DELETE .../feedback`）或重生成按 R1 `B-04` 既有规则清除旧点踩反馈：**不改动现有 feedback 删除与重生成清理行为**；对应快照行保留（若 `retained=true` 或未到期），但置 `feedback_active=false` 并记录 `deactivated_reason`（`withdrawn` 或 `regenerated`）。这样不会与 R1 `B-04`“重生成清理旧点踩”验收打架，又保住质量团队对历史坏例的追踪。
     - 到期与用户删除优先：默认保留期 180 天（`[假设—待确认]` 运营保留期，可在系统设置配置为 30–365 天整数），到期快照由后台周期清理物理删除；用户删除会话或删除知识库时，无论是否 `retained=true`、是否到期，都通过外键级联立即物理删除快照与检索上下文。导出到本地文件后的保管责任在导出的 `tenant_admin`，导出审计记录条数与操作人，不把问题正文写进审计日志。
   - 标注校验：`expect_no_answer=true` 与 `expected_document_id` / 非空 `expected_chunk_ids` 互斥（同传返回 422）；`expected_document_id` 必须是该坏例所属 KB 下存在的文档；`expected_chunk_ids` 必须是 1–10 个同 KB 分块 ID。允许在不修改用户 `reason/comment` 的前提下更新标注。

4. 坏例管理、A/B 回放与金标导出 API（默认无 UI，全部 `tenant_admin` 专属）
   - 全部放在现有 `/admin/platform/` 分组下（自动继承 `RequireTenantAdmin()`，与现有 `/admin/platform/feedbacks` 完全同级），REST 支持 JWT 或 `full` token：
     - `GET /api/v1/admin/platform/badcases`：分页（`page` 默认 1，`page_size` 默认 20、1–100）列出坏例摘要，支持 `kb_id`、`reason`、`feedback_active`、`retained`、`from`、`to`（作用于 `last_feedback_at`）筛选，按 `last_feedback_at DESC, id DESC` 稳定排序。
     - `GET /api/v1/admin/platform/badcases/:id`：返回完整快照、检索上下文、标注字段；记录 `badcase.view` 审计（仅元数据，不记正文）。
     - `PATCH /api/v1/admin/platform/badcases/:id`：更新上述标注字段（不允许改用户问题和回答快照）；`retained=true` 表示纳入回归导出候选集。
     - `POST /api/v1/admin/platform/badcases/replay`：请求 `{ids: [1..20 个互不相同的正整数], candidate: {min_similarity?, min_relevance?, disable_rerank?}}`，单次最多 20 条，超限返回 422。回放规则：
       - 基线 A = 该知识库当前生效检索配置（实时读取模型条目与 KB 覆盖，不读历史快照中的旧阈值）；候选 B = 在 A 基础上叠加给定覆盖项（未给的项沿用 A）。
       - 对每条坏例只生成一次查询向量，同时供 A、B 两路检索复用；多轮改写若 A/B 复用同一改写结果或按配置执行需如实记录 `rewritten_query`（检索参数回放默认不重复改变查询改写开关，避免把改写效果混进阈值效果；若后续与 NB-2 联动扩展需另立参数开关）。
       - 金标匹配规则：显式提供 `expected_chunk_ids` 时按分块精确匹配；未提供但提供 `expected_document_id` 时按文档级命中（Top-K 内任一结果属于该文档即命中）；`expect_no_answer=true` 为负例样本，只进入误命中率统计。若标注里的 `expected_chunk_ids` 在回放时已不存在（文档重建索引换了 chunk ID），将该样本计入 `stale_labels` 并从 Recall/MRR 分母剔除，返回 `stale_label_ids` 供管理员改用文档级金标重标；绝不把失效金标悄悄算作检索 miss。
       - 聚合输出同时给 A、B 两组指标和每组有效样本数：`evaluated_items`、`requested_items`、`stale_labels`、正例的 `recall_at_1`、`recall_at_5`、`mrr`，以及负例的 `false_positive_rate`（超过阈值仍有非空结果的负例占比）和负例总数。另返回每条样本的 A/B Top-5 `chunk_id`/`document_id` 序列供排查。
   - `POST /api/v1/admin/platform/badcases/export`：导出 `retained=true` 且未过期、可选 `ids`（≤500）或当前筛选集的坏例为 UTF-8 JSONL 下载；每行含稳定 `id`、`question`、`category`（固定 `"feedback_badcase"`）、`gold_source`（结构化标识：`file_path` / `source_url` / `document_id` 三态之一，导出时实时校验对应来源仍存在）或 `expect_no_answer=true`、可选单轮 `history`、以及回溯字段 `source_badcase_id`、`kb_id`、`exported_at`。提供 JSON Schema 单测或等价校验测试，确保导出的金标文件无空 `question`、无既无正例金标也无 `expect_no_answer` 的行（不满足的行跳过并在响应头/汇总清单报告 `skipped_count` 与原因，不能静默漏掉）。导出记录 `badcase.export` 审计（条数、筛选条件摘要、操作人、时间）。

**本期不做**

- 不做自动 LLM 答案生成对比或“模型自评幻觉分”（避免外部 chat 费用、评分漂移和新的提示词偏差）；`replay` 只做检索侧指标与候选差异，引用正文核对由人看快照与导出样本完成。
- 不在本候选中做按库在线改写参数覆盖（那是 `NB-2` 的范围），也不允许超过 50 候选深分页。
- 不向非 `tenant_admin` 开放他人提问与反馈正文；不建独立工单/任务管理系统，不实现复杂审批流。

**价值与优先级**

- 价值依据 `[代码核实]`：反馈数据目前只有当前状态行和聚合统计，改原因不动 `created_at`、重生成清空反馈；线上 `/search` 只有最终结果和 RRF 分；`Q-02` 是一次性的离线条件标定项目，不是常驻诊断工具。本候选把“反馈发生时的证据保留、参数原因解释、改动前公平回放”连成同一套后端能力。
- 优先级：`BP1`，是检索质量方向最值得先做的功能增量；在推荐顺序中紧跟 `NB-4`（可观测性底座）之后。`[目标值—待确认]` 可衡量收益不设虚构百分比，先用以下可核验指标验收：目标探针对未召回原因给出确定首个失败阶段的覆盖率 100%；回放过程 chat 模型调用增量恒为 0；同参同向量重复回放结果 100% 可复算；上线试点 4 周后能统计“标注为 `retained=true` 且带有效正例/负例金标的坏例占比”，作为后续质量运营基线（当前基线 `[待实测建立]`）。

**工作量（人日与角色）**

| 工作包 | `Pdm` | `Arc` | `Be` | `Qa` | `Ops` | 小计 |
|---|---:|---:|---:|---:|---:|---:|
| 检索上下文快照表、写入与级联清理、双 schema 同步 | 0.2 | 0.3 | 1.8 | 0.6 | 0.0 | 2.9 |
| `explain` 诊断 SQL、漏斗与目标探针、参数校验与限流 | 0.2 | 0.3 | 2.2 | 0.7 | 0.0 | 3.4 |
| 坏例快照生命周期、管理 API 与审计、导出 JSONL | 0.3 | 0.1 | 1.5 | 0.6 | 0.1 | 2.6 |
| A/B 公平回放指标、金标失效处理与集成测试 | 0.3 | 0.1 | 1.0 | 0.6 | 0.1 | 2.1 |
| 合计 | 1.0 | 0.8 | 6.5 | 2.5 | 0.2 | 11.0 |

**技术依赖与风险**

| 类型 | 具体内容 | 缓解与控制 |
|---|---|---|
| R1 前置依赖 | 必须在 R1 `B-03`（PG 检索下限与排序 tie-break 结论）、`B-04`（`persist` 事务、代际 fencing、重生成清反馈与 `source_index` 契约）、`B-06`（模型/维度隔离与重建期可见性规则）合入且 R1 M4 准出后启动；复用 R1 `E-02` PG 测试护栏 | 不修改线上 `HybridSearch` 默认 SQL 与返回顺序；诊断查询用独立的诊断仓储方法，通过差分测试保证默认配置下 Top-5 与线上接口一致 |
| 迁移与双 schema 维护 | 新增 2 张表必须新增 PG 迁移（从实施时 `origin/dev` 下一个未占用序号起，先核对 R1 是否已占用 `0006`）并同步更新 `internal/testdb/schema_sqlite.sql` 与 `internal/testdb/schema_parity_test.go` 的 `models` 列表（[schema_parity_test.go](../../internal/testdb/schema_parity_test.go#L14-L53)） | 绝不改动 `schema.up.sql` 和 `schema_0001`–`0005` 的字节；新增索引与外键在 PG 17 `-count=2` 下验证无死锁；坏例清理周期任务走批量有界删除，避免一次大事务锁表 |
| OpenAPI 与前端生成契约 | 新增 6 个左右 REST 端点会改 `docs/docs.go`，并使 `web/src/api/openapi.json`、`schema.d.ts` 生成结果变化（`ci.yml` `web` job 强制无 diff） | 因此默认排在 R1 M4 之后：R1 后按既有流程运行 `gen:api` 提交两份生成文件，不改动 `web/src` 其他文件；若确实想在 R1 内提供最小诊断能力，只能另议纯 `adminctl` CLI 形态并冻结 REST 部分（需 Arc 重新评估 CLI 不开自动迁移问题，不默认承诺） |
| 热路径写放大与延迟 | 每条 assistant 消息多写一行约 1–4 KB 的 JSONB 旁表，若同步阻塞在生成事务里会增加落库延迟 | 旁表写入与消息主事务解耦或同事务短插入由 Arc 评审决定，但必须满足“失败不阻塞问答”；单行 16 KB 硬上限；在 ≥10,000 条消息规模、30 并发问答下对比基线落库 p95，增幅超过 5% 不通过验收，退回异步/关闭持久化写入的降级开关（保留诊断按需重放能力） |
| A/B 指标误导（`RK-09`） | 用“当前重放结果”直接对比“几个月前快照结果”会把文档增删和索引重建算成参数收益；两次分别 embedding 的浮点微差也会干扰阈值对比 | 强制 A/B 共享同一次查询向量、在同一当前索引上执行；历史快照只用于还原问题与上下文；报告固定披露 `evaluated_items`、`stale_labels` 和查询改写状态；不把 Top-5 重叠率写成 Recall 提升 |
| 隐私与权限扩大 | 快照包含用户提问与未引用切片原文；若开放给 KB owner 查看他人坏例会扩大现有数据可见面 | 坏例详情、回放与导出严格限 `tenant_admin`；`sysadmin`/`ops_viewer` 如未来需要聚合视图也只给不含问题/切片原文的统计接口（不在本期新增）；删除会话/KB 立即级联物理删除；快照旁表不记录模型 API Key |

**是否挤占 R1 的 Must 范围**

- 推荐排期口径：否。排在 R1 M4 准出后从当时最新 `origin/dev` 切分支，投入 `11.0` 人日全部是 R1 后增量预算，不占用 R1 的 Must 任务人日、不修改 `EXIT` 准出标准。
- 强塞 R1 窗口口径：是，且属高冲突。
  - `Be 6.5 + Qa 2.5` 人日会显著吃掉后端缺陷专项池与 QA 仅 `2.4 / 1.6` 人日的非计划余量。
  - 热路径旁表写入与 `B-04` 正在改的 `persist`/代际/反馈清理代码同点冲突；检索诊断逻辑与 `B-06`、`B-03` 检索测试重叠。
  - 新增 2 张表会改变 `B-02` 历史基线升级后的终态表集合口径与 `E-02` PG 测试模型 parity，迫使在途 Must 测试同步返工。
  - 新增 REST 端点导致 `web/src/api/openapi.json`、`schema.d.ts` 生成 diff，直接违反 R1 `web/` 零改动红线并触发 `web` CI 失败，除非申请打破红线的正式四方变更。因此本候选不申请进入 R1。

**候选级验收要点**

1. 迁移与 schema：6 个既有冻结迁移 SQL 的 SHA-256 零变化；新迁移在全新 PG 与 3 个历史基线升级库上幂等执行通过；`internal/testdb/schema_sqlite.sql`、parity `models` 列表同步，`TestSQLiteSchemaCoversModels` 在 SQLite 实际执行通过，PG `-count=2 ./...` 0 死锁、白名单外 0 skip。
2. 诊断与线上同序：固定无并发写入的库与相同配置下（`disable_rerank=false`、无阈值覆盖、关闭或固定缓存的改写配置一致），`explain` 的最终 Top-5 `chunk_id` 序列与线上 `SearchTopN` 100% 一致；对向量/关键词/Rerank 开启三种组合分别验证。
3. 目标探针：对上述漏斗原因表中的每一类阶段各构造至少 1 个确定性样本（含 `embedding_entry_mismatch`、`vector_dim_mismatch` 与 `beyond_candidate_limit`），返回的“首个失败阶段”、实测值与阈值 100% 正确；探针全程 chat 模型调用增量为 0，且不写业务配置表。
4. 快照与级联：首次点踩、改原因、重复覆盖、用户撤回、重生成清反馈、会话删除、KB 删除 7 条路径逐一断言 `feedback_active`、时间字段与物理行数符合规则；删除会话/KB 后 `message_retrieval_contexts` 与 `badcase_snapshots` 对应行数为 0。
5. 权限与审计：`tenant_admin` 全部接口可用；`sysadmin`、`ops_viewer`、非管理员 KB owner 访问坏例详情/标注/回放/导出均返回 403；`read` token 调全部 POST 返回 403 `TOK_003`；审计记录无问题正文、无完整切片内容和任何 Token 明文。
6. 回放与导出：spy 断言 A/B 回放 embedding 调用次数等于参与回放的非缓存样本问题数（不因 A/B 两路翻倍），chat 调用增量为 0；手算小样本 Recall@1/Recall@5/MRR 与接口结果误差 `<1e-6`；失效 `chunk_id` 金标进入 `stale_labels` 且不计入分母；导出 JSONL 通过 schema 校验，`skipped_count` 与实际跳过行数一致。

### 3.2 NB-2 库级查询改写策略与运行时总开关

**用户故事**：作为系统后台/平台管理员，我希望查询改写能从“全局环境变量、改配置要重启进程”变成有平台运行时总开关兜底、可按知识库选择继承/开启/关闭并单独控制多轮追问与单句长度门槛、改动前能小批量预览对比的运行策略，以便只在适合的知识库和场景开启改写，控制额外 LLM 调用成本和首 token 延迟风险。

**目标用户与场景**

| 角色 | 熟练程度、频率与决策权 | 典型场景 |
|---|---|---|
| 平台管理员 `tenant_admin` / 后台管理员 `sysadmin` | 熟悉模型调用成本与平台配置；日常低频配置、故障时应急关停；有权修改系统开关与 KB 级检索策略 | 英文代码标识符占比较高的仓库 KB 开启长中文单句改写收益低，而客服/产品文档 KB 中文长问句改写收益高；全局开关一开全站所有库都受影响，停也停不干净 |
| 知识库 owner（只读查看者） | 熟悉本库语料；偶发查看为何某类问题被改写 | 用户反馈“提问被改得不像原意”时，owner 能看到当前库实际生效的改写策略与来源，但无需自行承担全站配额风险 |
| 运维工程师 / 值班人员 | 熟悉功能开关与应急流程；线上模型超时或成本超预算时分钟级处置 | 发现查询改写导致 TTFT 抖动或 chat 调用量突增时，希望不改 `.env`、不重启 API 进程就能把全平台改写立即关掉 |

**范围定义（做什么）**

1. 平台运行时总开关（无重启急停）
   - 新增功能开关键 `query_rewrite`，加入 `defaultFeatureFlags`，默认 `Enabled: true`（默认 true 不代表默认开启改写，只是“允许按策略执行改写”；默认仍由 `QUERY_REWRITE_ENABLED=false` 使最终有效值关闭）。同步补入 `knownFeature` 判定（见 [feature_flags.go](../../internal/service/feature_flags.go#L91-L115)）与增量迁移种子 `INSERT ... ON CONFLICT (key) DO NOTHING`。
   - 复用现有 `GET/PATCH /api/v1/admin/system/feature-flags`（写仅 `RequireSysAdmin()`，读允许 `RequireBackofficeRead()`，见 [router_routes.go](../../internal/handler/router_routes.go#L273-L276)）管理该总开关，不为总开关新加 REST 路由；实施时核对 `FeatureFlags.Patch` 入参校验集合并加单测。`PATCH` 后立即写审计（现有开关服务已带 `audit`，核对 `query_rewrite` 变更记录包含新旧布尔值）。
   - 有效开启判定公式固定为：`effective_enabled = master_feature_enabled AND (kb_mode == 'on' OR (kb_mode == 'inherit' AND env_query_rewrite_enabled))`，其中 `kb_mode == 'off'` 恒为 false。由此保证：总开关 `false` 时任何 KB 都无法开启改写；总开关默认 `true` 且 KB 未覆盖时与当前全局 env 行为完全一致。

2. 知识库级策略字段与语义（默认全部继承，零行为突变）
   - `knowledge_bases` 新增 3 列（通过 R1 之后的 PG 增量迁移与同步的 `internal/testdb/schema_sqlite.sql`）：
     - `query_rewrite_mode VARCHAR(16) NOT NULL DEFAULT 'inherit'`，允许 `'inherit'` / `'on'` / `'off'`，加 `CHECK` 约束。
     - `query_rewrite_min_runes INTEGER NULL`，非空时 `2..50`（加 `CHECK`），`NULL` 表示继承 `QUERY_REWRITE_MIN_RUNES`（当前默认 10）。
     - `query_rewrite_followup BOOLEAN NULL`，`NULL` 表示继承现有上下文追问行为；`true` 表示允许多轮上下文追问分支；`false` 表示关闭多轮追问快捷分支、把追问句回落到普通单句 `Rewrite` 规则（与 `RewriteWithContext` 在 `:176-177` 现有回落结构一致）。
   - 两条路径边界明确：
     - 单句路径（无完整问答历史、非追问句，或 `followup=false` 时的追问）：沿用 `shouldRewriteQuery` 的长度与汉字占比规则，`minRunes` 取解析后的 `query_rewrite_min_runes`。
     - 多轮上下文路径（`followup` 解析为 `true`、开关已启用、有完整问答历史且命中 `Q-01` 最终签署的追问判定）：按 R1 `Q-01` 冻结后的判定逻辑执行，不用本候选自行发明一套追问词表。
   - 改写所用 chat 模型仍使用平台默认 chat 模型条目（与 `query_rewrite.go:186,225` 现状一致），本期不支持指定某个用户私有模型做改写；超时上限仍沿用 `QUERY_REWRITE_TIMEOUT_MS`（默认 800ms），本期不允许 KB 覆盖超时时间，防止单库把全站首字延迟预算拉高。

3. 策略查询、修改、审计与缓存隔离
   - `GET /api/v1/kbs/:kb/query-rewrite-policy`：KB 成员与可见库访问者（通过 `KBAccess` 即可）可读；返回 `kb` 原始覆盖值、`effective` 解析后的有效策略（`enabled`、`min_runes`、`followup`、`timeout_ms`）、每个字段的来源（`global_env` / `kb_override` / `system_flag`）和当前平台总开关状态。无模型密钥等敏感字段。
   - `PATCH /api/v1/kbs/:kb/query-rewrite-policy`：仅 `middleware.Admin()`（`sysadmin` 或 `tenant_admin`）可写，JWT 或 `full` token（`read` token 403）；字段可部分更新，显式传 `null` 表示恢复继承（`query_rewrite_mode` 传 `"inherit"`），未知字段或越界值返回 422。修改写审计 `kb.query_rewrite_policy.update`（含 `before`/`after` 策略 JSON 和操作人，不含任何密钥）。把 `mode` 改回 `"inherit"` 且其余两个字段恢复 `null` 即完成一键回退到全局默认。
   - 跨进程缓存键修复：改写缓存键必须至少包含 `(生效 chat 模型 entry_id, 规范化后的有效策略指纹, 原始问题 q 或上下文缓存键)`；为满足不同 KB 策略隔离和后续按库排查，再纳入 `kb_id`。命中缓存仅在有效策略相同且 `chat_model_entry_id` 相同时复用；切换默认 chat 模型条目后旧缓存不得被命中。
   - 生效时效：策略存 DB，API 读取可使用 ≤5 秒的短 TTL 缓存或每次请求直读（由 Arc 按检索 QPS 评审决定）；产品验收口径为多 API 副本在 `PATCH` 后 ≤5 秒读到一致的有效策略，无需重启进程。

4. 小批量 A/B 预览接口（不改线上配置、不读写正式缓存）
   - `POST /api/v1/kbs/:kb/query-rewrite/preview`：权限同 `PATCH`（仅 `middleware.Admin()`，JWT 或 `full` token），按用户 5 req/min 限流（超限 429 `RATE_LIMITED` 并带 `Retry-After`）。
   - 请求体：`items`（必填数组，1–10 项；每项含 `query` 必填 1–500 rune，可选 `history` 为最多 2 组 `{question, answer}`，每条 `question` ≤1000 rune、`answer` ≤2000 rune）与 `candidate_policy`（必填：`mode` 必填 `"on"` 或 `"off"`，`min_runes` 可选 2–50 或 `null`，`followup` 可选 bool 或 `null`）。`items` 总输入字符硬上限 20,000 rune，超限返回 422。
   - 处理与输出：每项并行或串行计算 `baseline`（当前有效策略）与 `candidate`（给定候选策略）两条检索路径的摘要，返回 `top_k`（固定取前 5 条）的 `chunk_id`/`document_id` 序列、实际送入向量检索与关键词检索的 `retrieval_query`、`rerank_query`（按现有规则：仅追问上下文改写产物用于 rerank）、`rewrite_decision`（`cache_hit` 标记恒为 false，因预览绕过正式缓存）、`latency_ms`、单项 `error`（若有，单路失败不使整批 500）以及两者之间的 `top5_overlap_count`、`top5_jaccard` 与 `rewrite_changed`。
   - 预览成本与缓存规则：预览全程既不读也不写线上正式改写缓存，避免测试查询污染线上结果；每路改写超时取 `min(解析后 timeout_ms, 2000ms)`，整次请求服务端总预算 15 秒，超时未完成项返回该项超时标记。响应顶层固定带字符串字段 `metric_note = "Top-5 重叠率与 Jaccard 只表示结果差异，不代表相关性或答案质量提升；上线前请结合金标 Recall/MRR 或人工核对。"`。

**本期不做**

- 不做按用户百分比随机灰度（同一问题不同时间得到不同改写路径会严重干扰排障与评测）。
- 不允许 KB 覆盖改写超时时间或更换 embedding 模型；不把改写模型改为用户私有模型（避免私有模型端点被全库查询间接调用）。
- 不改 Web 设置页和开关面板（前端暂缓）；运行时总开关复用现有功能开关 API，由管理员通过 API/脚本调用。

**价值与优先级**

- 价值依据 `[代码核实]`：查询改写参数只在进程启动时从 env 读入 `QueryRewriteOptions`（[main.go](../../cmd/server/main.go#L320-L325)），线上调整要改 env 并重启 API；全局开启会影响所有库；且多轮与单句触发规则混在一起，容易因配置说明与实际代码偏差误开（见 §1.3）。运行时总开关补齐了开启改写后的安全急停手段。
- 优先级：默认 `BP2`，原因是 R1 默认 `QUERY_REWRITE_ENABLED=false` 且 `Q-02` 真实模型标定很可能延期；在尚未证明改写对目标模型/语料有正收益前先建库级在线开关，价值兑现慢。满足 §2.2 的两个触发条件之一时升为 `BP1`：若 R1 `Q-02` 证明改写有效但全局开关难以上线，则它是把实验成果安全产品化的直接下一步。

**工作量（人日与角色）**

| 工作包 | `Pdm` | `Arc` | `Be` | `Qa` | `Ops` | 小计 |
|---|---:|---:|---:|---:|---:|---:|
| 3 个 KB 列迁移与双 schema 同步、`query_rewrite` 总开关接入 | 0.1 | 0.1 | 1.2 | 0.5 | 0.0 | 1.9 |
| 策略解析、单句/多轮分流、缓存键隔离与多副本生效 | 0.1 | 0.2 | 1.5 | 0.6 | 0.1 | 2.5 |
| 策略 GET/PATCH 与审计、批量 preview 与超时/限流预算 | 0.2 | 0.1 | 1.5 | 0.6 | 0.0 | 2.4 |
| 规则文档、OpenAPI 说明与整体回归 | 0.2 | 0.1 | 0.3 | 0.3 | 0.1 | 1.0 |
| 合计 | 0.6 | 0.5 | 4.5 | 2.0 | 0.2 | 7.8 |

**技术依赖与风险**

| 类型 | 具体内容 | 缓解与控制 |
|---|---|---|
| R1 前置依赖 | 硬依赖 R1 `Q-01`（`D5` 产品规则签署、`D6` 测试与文档合入）最终冻结的单句与多轮判定函数，以及 `B-06` 检索回归；默认在 R1 M4 后启动 | `NB-2` 只包裹策略解析层与缓存隔离，不改写 `Q-01` 冻结的判定函数；若 `Q-01` 选了方案 B 改变触发规则，本候选的 `followup` 语义以新判定为准重新评审测试表 |
| 实验口径污染（`RK-09`） | R1 `Q-02` 若启动，按全局 `QUERY_REWRITE_ENABLED` 分组跑实验；若数据库里已有 KB 级 `on` 覆盖，实验脚本以为关了全局 env 就测的是“未改写”，实际部分库仍在改写 | 上线本候选时 `Q-02` 早已结束或延期；仍须在 runbook 写明离线评测脚本跑实验前检查并固定目标 KB 覆盖为 `inherit`（或由评测参数显式传有效策略并记录进 JSON 报告） |
| 多副本配置一致性与缓存膨胀 | 缓存键增加 `kb_id`、策略指纹与模型 ID 后，原固定 1024 条 LRU/淘汰容量（`queryRewriteCacheMax=1024`）更容易被多 KB 分散命中率 | 保持容量上限不放大（防内存膨胀），命中率变化通过既有 `query_rewrite` 耗时与调用指标观察；Arc 评审缓存淘汰算法在容量不变下的淘汰策略正确性（无内存泄漏） |
| 并发请求重复打 LLM | 缓存未命中瞬间同一热门追问并发进来可能同时发起多次改写调用（现有代码已存在该窗口） | 本期不承诺分布式 singleflight 重构；通过默认关闭、单句/多轮开关分离、预览并发限制与总开关急停控制风险；若在压测中发现惊群放大超过阈值，另由 Arc 评估进程内 singleflight（不默认扩大本期范围） |
| OpenAPI 与契约生成文件 | 新增 2 个 REST 路径（`GET`/`PATCH` 同路径算 1 个 path 加 `/preview` 共 2 个 path）会改变 `web/src/api/openapi.json` 和 `schema.d.ts` | 排在 R1 `web/` 零改动红线结束之后执行，正常 `gen:api` 更新两份生成文件，`web/src` 业务源码零改动 |

**是否挤占 R1 的 Must 范围**

- 推荐排期口径：否。在 R1 `Q-01` 口径冻结且 R1 M4 准出后启动，投入 7.8 人日独立于 R1 Must 预算。
- 强塞 R1 窗口口径：是，且为极高冲突，原则上应直接拒绝。
  - 直接改写 `query_rewrite.go` 与 `search.go` 的运行分支，与 Must `Q-01`（其任务卡方案 A 明确以“不改默认行为、只校准测试和文档”为主）范围正面冲突，也使 `B-06` 检索可见性/重建测试需要额外处理“KB 级覆盖是否干扰固定 fixture”。
  - 若 `Q-02` 在 R1 启动，KB 级覆盖会成为未写入实验矩阵的隐藏变量，直接污染 `Q-02` 基线与运营点结论（对应 `RK-09`）。
  - 新增 KB 列与功能开关种子迁移改变 `B-02` 终态 schema 对照目标；新增 REST 路径改变 `web/` 生成契约文件，触发 `web` CI 门禁与 R1 红线冲突。

**候选级验收要点**

1. 默认值零回归：迁移后未改任何策略时，所有 KB 在 `QUERY_REWRITE_ENABLED` 分别为 `true`/`false` 两种启动配置下的改写行为、检索 Top-5 与请求前后完全一致；冻结迁移哈希零变化；新迁移在 PG 重跑幂等，SQLite parity 通过。
2. 优先级矩阵：用真 HTTP 测试覆盖总开关 `false/true` × KB `mode=inherit/on/off` 共 6 种组合，以及 `min_runes` 为 `null`/`3`/默认值的继承与覆盖：总开关 `false` 时全部组合 chat 改写调用增量均为 0；`off` 恒不改写；`inherit` 严格跟随 env。
3. 端到端路径触发（不只测内部函数）：在 `QUERY_REWRITE_ENABLED=true` 下，通过带真实历史的 Ask 接口和 `/search` 接口分别验证：5 字追问「那第二种呢」在有完整历史且 `followup=true` 时触发改写（不受单句 `min_runes=10` 拦截）；把该库 `followup=false` 且 `min_runes` 保持 10 后，同一句不再走上下文改写；`minRunes-1` 单句不触发、达到 `minRunes` 且汉字占比达标触发。
4. 缓存隔离：spy 验证同一 `q` 在两个不同 KB（不同 `min_runes` 或 `mode`）下各自按策略执行；同 KB 同策略第二次命中缓存；管理员切换默认 chat 模型条目后旧缓存不被复用；preview 前后正式缓存命中率状态不变（preview 的查询写不进正式缓存）。
5. 预览只读与边界：分别验证 0 项、11 项、单项超 500 rune、累计超 20,000 rune 均返回 422；第 6 次/分钟 preview 返回 429 且带 `Retry-After`；模型超时/500 时对应项回退原 query 并返回明确状态、不影响同批其他项；preview 前后数据库中策略列与配置表无变化；所有响应带固定 `metric_note`。
6. 权限、审计与多副本：非可见私有库对非成员一律 404；普通 KB `owner`/`editor` 可读 `GET` 但 `PATCH` 与 `preview` 返回 403；`sysadmin` 可改平台总开关而 `tenant_admin` 调 `/admin/system/feature-flags` 写接口按现有边界返回 403（保持双管理员分域现状，不做互管改动）；`PATCH` 审计含 `before/after`；2 个 API 容器在 `PATCH` 后 5 秒内同时返回新的 `effective` 策略。

### 3.3 NB-3 MCP 最小权限问答与引用一致性

**用户故事**：作为通过 IDE Agent 接入团队知识库的研发人员，我希望用专门的最小权限 Token 就能让 MCP `ask` 返回正文与引用编号严格对应的结构化回答、支持传入受控历史处理追问且不在我的会话列表里留下垃圾会话，以便放心把 Agent 凭证配置到团队开发环境，而不必为了问一个问题给出能改文档和成员的全权限 Token。

**目标用户与场景**

| 角色 | 熟练程度、频率与决策权 | 典型场景与痛点 |
|---|---|---|
| 研发人员 / IDE Agent 用户（主要使用者） | 熟悉 MCP 客户端配置（Cursor、Claude Code、Trae 等）；每天数十次调用 `ask`/`search`；只能为自己授权范围内可见的知识库决定凭证权限 | 现在 `ask` 用 `read` token 报 403 `TOK_003`；用 `full` token 权限过大（可上传/同步/删文档—只要本人角色允许），且每次 `ask` 都在 Web 端“我的会话”里新增一个会话，追问还没有上下文 |
| 团队安全 / 平台管理员 `tenant_admin` | 负责凭证授权策略与最小权限审计；决定是否为团队成员或 CI 开放机器凭证 | 现有 Token 只有 `full`（用户全部权限）和 `read`（禁一切非 GET）两档，缺少“只读知识 + 允许消耗问答配额提问、但不能改知识库和会话”的中间档 |
| CI / 内部工具开发者 | 用脚本调用 MCP 或 HTTP 接口做研发助手；频率高、要求机器可解析返回 | 现在 MCP `ask` 只返回拼接后的纯文本：超时/中断把 `LLM_001` 等错误码吞掉，partial 只能靠正则匹配中文前缀；引用行 `[seq]` 与正文 `[source_index]` 错位，Agent 常把编号解释错 |

**范围定义（做什么）**

1. 新增 Token scope：`qa`（`qa` = 只读知识 + 非持久问答，不授予业务写权限）
   - 取值常量 `TokenScopeQA = "qa"`，`api_tokens.scope` 为 `VARCHAR(16)` 且无数据库 `CHECK` 约束（已核对 [schema.up.sql](../../migrations/schema.up.sql#L389-L400)），因此表结构无需改列宽；`api_token.go:108` 的服务校验放开 `qa` 合法值。列注释更新如需要，只能用新的增量迁移 `COMMENT ON COLUMN` 追加，绝不改 `schema.up.sql` 或已冻结的 `schema_0005`。
   - 权限矩阵（`qa` token 仍先经过用户禁用/锁定、过期、吊销校验，权限上限不超过 token 所属用户本人权限）：

     | 操作类别 | `read` token（保持现状） | `qa` token（新增） | `full` token（保持现状） |
     |---|---|---|---|
     | `GET` / `HEAD` / `OPTIONS` 且通过用户/KB 权限校验的读接口（含 `/search`、`/documents`、列 KB 等） | 允许 | 允许 | 允许 |
     | 新增非持久问答 `POST /api/v1/kbs/:kb/qa` | 拒绝，403 `TOK_003` | 允许 | 允许（JWT 也允许） |
     | 既有持久会话问答 `POST /kbs/:kb/conversations`、`POST /conversations/:c/messages` 及重生成/续写 | 拒绝，403 `TOK_003` | 拒绝，403 `TOK_003` | 允许（按既有权限规则） |
     | 文档上传/同步/重试/删除、成员/用户组管理、模型配置、`/tokens` 创建与吊销、点踩写入等其他一切非 GET 接口 | 拒绝，403 `TOK_003` | 拒绝，403 `TOK_003` | 按用户权限允许 |

   - `RequireTokenWrite` 改造安全要求：允许 `qa` 访问非持久问答端点时必须匹配 Gin 路由模板（`c.Request.Method == POST && c.FullPath() == "/api/v1/kbs/:kb/qa"`），禁止用未规范化的原始 `URL.Path` 做前缀匹配，防止路径穿越或编码绕过（如 `/kbs/1/qa/../documents/upload`、`%2e%2e`、双斜杠）。白名单精确到这一个路由模板；`/admin/*` 下所有路径即便误配也不得被 `qa` 放行。
   - 不做改动：不修改 `read` scope 语义（`read` 仍然不能调问答、不能花 LLM 配额）；`qa` token 与密码重置的关系保持现有已接受边界（改密/重置密码不吊销 `qa` token），泄露止损手段为创建时设 `expires_days`（支持现有 1–3650 天）、手动 `Revoke`（吊销后立即失效，沿用现有鉴权查询）、scope 限制、限流与审计。个人 Token 列表/创建 API 的 Swagger 描述同步支持 `full` / `read` / `qa` 枚举。

2. 非持久问答接口 `POST /api/v1/kbs/:kb/qa`（新 REST 入口，复用既有生成逻辑但零会话写入）
   - 请求字段：`question`（必填，TrimSpace 后 1–4000 rune，与现有 Ask 上限一致）；`model_entry_id`（可选正整数，沿用现有 Ask 的可见性规则：平台公共模型或调用者本人的私有模型，他人私有模型不可见/不可用；`0` 视为未指定走默认解析）；`history`（可选数组，最多 4 组 `{question, answer}`，每项 `question` TrimSpace 后 1–4000 rune、`answer` 1–8000 rune，全部 `history` 合计不超过 12,000 rune，超限返回 422 `VALIDATION_FAILED`，空数组视为无历史）。
   - 知识库访问规则：与现有 `KBAccess` + `canAccess` 规则完全一致——直接成员、组授权成员、`visibility=org`（全员可见）库的非成员只读访客均可问答（`canAccess` 现状注释明确“全员可见库的非成员按只读访客放行（可使用问答）”，[chat.go](../../internal/service/chat.go#L255)）；私有库非成员一律 404 `NOT_FOUND` 不泄露存在性；管理管理员按 `KBAccess` 放行并记录现有 `kb.admin_access` 审计。`qa` token 仍受本人对目标模型条目的访问限制。
   - 检索与 prompt 规则：检索沿用 `SearchTopNWithHistory` 的改写与混合检索能力（`history` 非空时传给检索侧做追问改写，条数与 `chatTurns` 配对截断规则一致）；prompt 上下文使用本次传入的 `history`（按时间正序，`question`/`answer` 映射为用户/助手轮次），复用现有 prompt 模板、`prompt_version` 与 16,000 rune 历史裁剪预算，保证当前提问只出现一次、不引入目标之后的消息。`history` 中 `answer` 里若含 `[n]` 或提示词注入字样，按普通历史文本处理，不能改变系统指令块位置或资料编号解析规则。
   - 持久化硬约束：调用前后 `conversations`、`messages`、`message_citations`、`feedbacks` 四张表针对该用户的新增/修改行数为 0；不占用 `continuing` 生成租约列。写入审计事件 `kb.qa.invoke`（`detail` JSON 只记录 `question_sha256`、`question_runes`、`model_entry_id`、命中数、prompt/completion tokens、耗时与终态码，**不记录问题原文或答案正文**，避免把私有内容写入管理员审计详情）。
   - 限流与并发成本保护：进入生成流程前做按用户（跨其所有 Token 合并计数）的 10 req/min 限制，超限返回 HTTP 429 `RATE_LIMITED` 和 `Retry-After`。多副本部署要求跨进程共享计数：使用仓库已有 `Limiter` 接口的 Redis 后端（`RATE_LIMIT_BACKEND=redis`，见 [ratelimit.go](../../internal/middleware/ratelimit.go#L14-L36)）；若部署显式为 `memory` 后端（默认配置），在响应头上暴露限流按单进程计算的运维说明并在 runbook 标明单副本适用，验收覆盖 `RATE_LIMIT_BACKEND=redis` 的 2 副本共享配额。
   - 返回契约：不建立 SSE，返回一次普通 JSON（便于无状态脚本和 MCP 同步消费；首 token 等待期间客户端可用请求超时控制，默认服务端请求超时沿用 HTTP server 与模型上下文限制）：
     ```json
     {
       "answer": "……[2]……",
       "partial": false,
       "citations": [
         {
           "seq": 1,
           "source_index": 2,
           "document_id": 12,
           "chunk_id": 345,
           "file_path": "internal/config/config.go",
           "line_start": 10,
           "line_end": 24,
           "heading_path": null,
           "source_url": null,
           "snippet": "..."
         }
       ],
       "usage": {"prompt_tokens": 420, "completion_tokens": 85},
       "latency_ms": 860,
       "error_code": null
     }
     ```
   - 终态与错误映射（保持 R1 `B-04` 产品不变量，绝不产出悬空引用“成功答案”）：
     - 成功完成且非零命中：`200`，`partial=false`，`error_code=null`；若 R1 `B-04` 判定该答案应因二次越界被拒（如方案 A）或清洗无效标记（如方案 B），非持久接口与持久接口采用**同一终态规则**（方案 A 下返回 `200` 但业务失败？为避免 HTTP 200 混淆失败，非持久同步接口在非 SSE 模式下对“生成失败且无可用答案”返回对应 HTTP 状态与标准 `{code,message,request_id}` 错误信封——与仓库 `httpx.FailServiceError` 一致；对已有非空 partial 的流中断返回 `200` 且 `partial=true`、`error_code` 为 `LLM_001` 等具体码，`answer` 为已产生部分文本。二次越界被拒绝属于“不可用草稿”，**不得**作为 `partial=true` 的答案返回，必须走非 200 错误信封并在 `error_code` 中返回 `B-04` 签署的错误码）。这样把“中断残段（允许 partial）”与“引用校验失败作废稿（禁止冒充 partial 成功）”彻底区分开，正面修复 R1 现状核对里指出的 MCP partial 吞错陷阱。
     - 参数/权限/限流在建流逻辑开始前失败：返回标准非 200 JSON 错误信封（422/404/429 等），零业务表写入。
     - 客户端主动断开（HTTP 连接取消）：服务端按 ctx 取消收尾，不残留任何占位或半行消息。

3. MCP `ask` 工具升级（`/api/v1/mcp` 与 stdio `cmd/mcp-server` 共用 `Client` 与工具逻辑）
   - `ask` 工具输入新增可选 `history`（结构同非持久接口，最多 4 组、同样长度上限；由调用 Agent 显式传入最近问答，不隐式绑定某个服务端会话 ID）。保留 `kb_id`、`question` 原参数名，已有 MCP 客户端无需改配置格式。
   - `Client.Ask`（或新增 `AskStateless` 并让 MCP `ask` 统一调用它）不再调用 `CreateConversation`，改为调用 `POST /api/v1/kbs/:kb/qa`，因此 `qa` scope Token 可直接在 MCP 上使用；`read` scope Token 调用 MCP `ask` 时在请求非持久问答端点后收到明确 `TOK_003` 错误（错误文案提示“只读 Token 不支持问答，请使用 qa 或 full scope”），在发起 POST 前不会创建会话。
   - 工具结果返回 `structuredContent`（MCP `CallToolResult` 结构化字段，由 `mcp.AddTool` 返回第二个 `out` 参数承载，替换当前恒传的 `nil`，见 [tools.go](../../internal/mcpserver/tools.go#L97-L113)），字段与非持久 JSON 一致（`answer`、`partial`、`citations`、`usage`、`error_code`、`message`），便于 Agent 直接读取 `partial` 与 `error_code`，无需正则解析中文。
   - 人类可读 `content` 文本同步对齐引用编号：
     - 规则选定为：保留 `res.Answer` 原文不改（其中 `[n]` 是模型看到的资料序号），末尾引用列表每一行用 **`[source_index]`** 作方括号编号，例如 `[2] internal/config/config.go:10-24`（附标题路径或 `source_url` 的现有可读格式保持风格统一）。
     - 兼容性与边界：当引用本来就连续按序（`source_index` 恰为 `1..k`）时，新文本与旧的 `[seq]` 文本逐字节相同，对现有正确场景零破坏；只有原先编号就错位的非连续/乱序引用（如只引 `[2]`、或先引 `[3]` 再引 `[1]`）从错误的 `[1]` 修正为 `[2]`。`source_index` 为 0 的历史兜底仅可能出现在持久化旧数据，非持久实时问答只消费本次新 SSE 引用（`source_index` 恒 ≥1），若异常返回 0 则降级用 `seq` 并在 structured 中如实保留原值。
     - 非空 partial（超时/中断且有部分内容）仍向人返回已生成文本和引用，但文本保留醒目 partial 前缀、`structuredContent.partial=true`、`structuredContent.error_code` 填真实错误码、`IsError=false`（方便 Agent 在人工确认后继续）；零内容失败或引用作废失败一律返回 `IsError=true` 的工具错误，错误文本与 `structuredContent`（若 SDK 在错误结果下支持透传）包含真实 `code`，不再吞码。若 `go-sdk` 对返回非 nil `err` 的包装行为只产纯文本错误，则通过返回 `*mcp.CallToolResult{IsError: true, StructuredContent: ...}`（配合 nil `err`）让结构化错误字段真正出现在 MCP 响应里——具体 SDK 调用方式由后端实现时核对 `go-sdk v1.8.0` 契约，但对外 MCP 协议验收字段不变。
   - MCP 工具描述更新：去掉“每次调用会新建一个会话（可在网页端查看/删除）”的旧描述，改为说明默认不创建会话、可传 `history` 支持多轮、`read` token 不可用、`qa`/`full` 可用。`docs/api/sse-mcp-and-tokens.md`（R1 `R-02` 产物，届时已在 `dev`）同步更新此行为变化并写入 `CHANGELOG.md`。
   - 持久会话需求出路：需要保留在 Web 会话列表、做断点续写/重生成/点踩的调用方继续使用既有 REST `POST /kbs/:kb/conversations` + `POST /conversations/:c/messages`（`full` token）或 Web 页面，行为完全不变。

**本期不做**

- 不新增第三态 `conversation_id` 持久续聊分支（非持久接口与持久接口各自单一职责，避免翻倍测试矩阵）；不在 MCP `ask` 增加隐式服务端会话记忆。
- 不改密码重置吊销 Token 规则、不做服务端登出、不改双管理员互管，也不把 JWT 会话改成像 `qa` 一样的特定 scope。
- 不做 MCP `search` / `get_document` 输出结构破坏性变更；`search` 保持原纯文本兼容（如未来给 `search` 加 `structuredContent` 另走小版本向后兼容变更，不在本候选捆绑）。

**价值与优先级**

- 价值依据 `[代码核实]`：Woodpecker 的差异化场景之一是 IDE Agent 通过 MCP 接入（README 列明 M15–M17 四种工具与远程 `/mcp`）。但当前 `ask` 对 `read` 凭证不可用、对 `full` 凭证制造会话残留、无多轮上下文，而且 `seq`/`source_index` 在 MCP 纯文本输出里错位（Web 有映射而 MCP 没有）。本候选一次解决“授权最小化、会话零污染、多轮可用、引用对得上、错误可机读”五个相互咬合的 Agent 问答问题。
- 优先级：`BP1`，独立性强，不依赖 `NB-1` 或 `NB-2`；只依赖 R1 `B-04` 签署并实现的引用/中断终态规则。若团队把 MCP 作为核心分发入口且试点团队正在接入 IDE Agent，可与 `NB-1` 二选一排在 `NB-4` 之后第一个实施。

**工作量（人日与角色）**

| 工作包 | `Pdm` | `Arc` | `Be` | `Qa` | `Ops` | 小计 |
|---|---:|---:|---:|---:|---:|---:|
| `qa` scope 校验、精确路由模板白名单与跨实例限流配置 | 0.2 | 0.2 | 1.6 | 0.7 | 0.1 | 2.8 |
| 非持久问答 service 路径（history/prompt 预算/终态映射/零写库） | 0.2 | 0.2 | 2.4 | 1.0 | 0.0 | 3.8 |
| 新 REST 端点与 OpenAPI、`Client` 与非持久消费 | 0.1 | 0.1 | 1.1 | 0.5 | 0.0 | 1.8 |
| MCP 工具输入/structuredContent/引用标签与兼容回归、文档 | 0.3 | 0.1 | 0.9 | 0.8 | 0.1 | 2.2 |
| 合计 | 0.8 | 0.6 | 6.0 | 3.0 | 0.2 | 10.6 |

**技术依赖与风险**

| 类型 | 具体内容 | 缓解与控制 |
|---|---|---|
| R1 前置契约 | 硬依赖 R1 `B-04`（二次越界处置 A/B 方案、`reset`/拒绝草稿帧序列、partial 落库与错误码）和 `B-01`（`AC-02` Token scope 矩阵、`AC-11` MCP 四工具断言）已经合入 | 非持久路径通过抽取共用内部生成执行函数复用 R1 `B-04` 的最终判定，不另写一份越界检查正则；MCP `ask` 改走非持久端点后，`B-04` 原 MCP `reset` 黑盒用例需同步改为在新端点路径下验证相同业务不变量（属 R1 后正常测试维护，不是改 R1 验收标准） |
| `RequireTokenWrite` 白名单绕过 | 全局组中间件挂在所有 `authed` 路由上，若放行逻辑写得宽（如 `strings.HasPrefix(path, "/api/v1/kbs/")`）会把文档上传等接口一并放开给 `qa` token | 只用精确 `FullPath()` 模板与 `POST` 方法双匹配；新增针对路径规范化、尾斜杠、编码 `%2e%2e`、`%2f`、大小写变体、`/admin` 伪路径与 30 个代表性写端点的自动化攻击面回归测试，全部必须 403 `TOK_003` |
| 同步非流式接口的等待体验与网关超时 | 同步 JSON 要等整段回答生成完才返回（比 SSE 首字反馈慢，长答案可能 20–60s），经过 nginx 反代若读超时太短会被掐断 | 接口定位机器/Agent 调用而非浏览器交互；MCP 已有 `MCP_TOOL_TIMEOUT`（默认 120s，`sse.go` 客户端按上下文超时）控制超时；runbook 写明 nginx `proxy_read_timeout` 需覆盖 `MCP_TOOL_TIMEOUT`；不承诺首字流式体验 |
| 外部历史内容的上下文与提示注入风险 | Agent 自行传入的 `history.answer` 可能包含伪装的“系统指令”或 `[999]` 标记 | 把 `history` 作为普通对话历史文本放入既有 prompt 预算模板（不进入 system 资料块编号区），限制总 rune 上限；测试断言伪指令不改变 system prompt 位置、历史中的 `[999]` 不计入当前回答引用越界解析（引用解析只针对当前生成的 `answer`） |
| 行为变更影响既有 `full` token MCP 用户 | 统一后 `full` token 调 MCP `ask` 不再自动建 Web 会话；若有外部脚本依赖“调用 MCP ask 后在会话列表找到该会话”会失效 | 写入 `CHANGELOG`（列为行为变更说明）与 R-02 MCP 文档；README MCP 段落更新；说明需要持久化的调用方改用现有两步 REST 接口。不用环境变量保留双份永久分支，避免长期维护两套行为 |
| OpenAPI 生成契约 | 新增 `/qa` 路径、Token `scope` 枚举说明与请求响应结构会改 `docs/docs.go` 并引起 `web/src/api/*` 生成 diff | 默认 R1 M4 后实施并正常 `gen:api` 同步两份生成文件；不改动 `web/src` 业务代码 |

**是否挤占 R1 的 Must 范围**

- 推荐排期口径：否。R1 M4 后启动，人日独立，不修改 R1 已验收的 Must 指标。
- 强塞 R1 窗口口径：是，高冲突。
  - 改 `RequireTokenWrite` 与 Token scope 会直接冲击 R1 `B-01`（`AC-02`）和 `B-07` 权限矩阵已排定的真 PG 测试断言；若改了 `AC-11` 对 MCP `ask` 预期行为的设定，属于修改 Must 验收口径，必须走三方 CR。
  - 新增 REST `/qa` 与 `api_token` 枚举注解导致 `web/src/api/openapi.json`、`schema.d.ts` 生成 diff，撞 R1 `web/` 零字节红线与 `ci.yml` `web` job 契约门禁。
  - 与 `B-04` 并行改 `chat_ask.go`、MCP `sse.go`/`tools.go`（`B-04` 正在改 MCP `reset`/越界行为），同一文件高风险冲突，约 `Be 6.0 / Qa 3.0` 人日超出 R1 非缺陷池余量。
  - 唯一可在 R1 内单独拆出的极小例外（不属于本候选推荐做法）：只修 `internal/mcpserver` 中“引用列表按 `source_index` 标注 + `Citation` 解析 `source_index`”而不动 Token scope 和非持久接口，粗估 `Be 0.3 + Qa 0.2` 人日、不改 Swagger/`web/`。但即便如此也会改变连续编号以外场景的 MCP 输出文本，须先核对 `B-04`/`AC-11` 黑盒是否断言旧文本，故本文仍建议整体在 R1 后做，不主动往 R1 塞这项小修。

**候选级验收要点**

1. scope 创建与矩阵：创建 `qa` token 成功（返回明文一次、库中只存哈希），列表返回 `scope="qa"`；非法 scope 仍 422；`read`/`full` 行为与旧测试完全兼容。完整执行本文权限矩阵表：`qa` 对 GET 正常放行、对 `/qa` 放行、对所有其他 POST/PUT/PATCH/DELETE（含建会话、发持久消息、文档同步、成员授权、Token 创建、模型管理）一律返回 403 `code="TOK_003"`。
2. 路径绕过负向用例：对 `/api/v1/kbs/{id}/qa/`（尾斜杠按 Gin 行为处理但不得放行其他 handler）、`/api/v1/kbs/{id}/qa/..%2f..%2fdocuments/upload`、重复斜杠、`/api/v1/admin/...` 等构造请求，`qa` 即使返回非 403 的规范化跳转也最终不能执行任何被禁写操作，终态响应为 403 `TOK_003` 或 404，且对应写接口副作用（任务、文档、会话、审计业务记录）为 0。
3. 零持久化写入：连续用 `qa`、`full` token 和 JWT 各调用 N=10 次 `/kbs/:kb/qa`（含正常、零命中、上游流中断 partial、二次越界失败、history 多轮），SQL 校验 `conversations`、`messages`、`message_citations`、`feedbacks` 全表行数前后完全相等；`GET /conversations` 列表条数不变；`audit_logs` 有对应次数的 `kb.qa.invoke`（或失败拒绝事件）且 `detail` 不含问题原文字符串。
4. 权限隔离：私有库非成员（含 `qa` token）调 `/qa` 返回 404；全员可见库非成员 `member` 权限可问答（符合 `canAccess` 现行语义）；指定他人私有 `model_entry_id` 返回 404/422 错误且不调用该私有模型端点；被吊销或过期的 `qa` token 立即 401 `TOK_002`（吊销生效测试，不涉及改密吊销）。`qa` 不能创建或吊销任何 Token。
5. 引用一致性端到端：通过可控模型桩让回答只引用 `[2]`（`"结论见资料 [2]"`），以及先引 `[3]` 再引 `[1]`：非持久 JSON 的 `citations` 含 `source_index=2, seq=1`（第一例）与正确的 `source_index` 映射；MCP `structuredContent.citations` 含完整 `seq` 与 `source_index`；MCP 纯文本中正文保持 `[2]`，引用列表行以 `[2] ` 开头并指向 `source_index=2` 的路径，绝不存在正文 `[2]` 对应列表 `[1]` 的错位；当引用连续为 `[1],[2]` 时文本输出与旧格式逐字节一致。
6. 历史与 prompt 预算：传 3 组 `history` 时送入模型与检索改写的上下文顺序与内容正确，当前问题只出现一次；构造超过 12,000 rune 的输入 `history` 返回 422；构造接近预算上限的合法 `history` 时送入模型的 prompt 总 rune 不超过现有 `promptBudgetRunes`（16,000）裁剪规则；历史中伪造的 `[999]` 不会导致当前回答触发引用越界拒绝。
7. 终态、partial 与 MCP 错误不吞码：用 R1 `E-03` mock 模式（届时已合入）验证：`midstream-error` 非空 partial 返回 `partial=true` 且 `error_code` 为真实码；`pretoken-stall`/首 token 前 500 返回非 200 或 `IsError=true` 且含 `LLM_001`；`empty-stream` 返回 `LLM_002`；`bad-citation-always` 严格按 R1 `B-04` 签署规则处理，绝不在 MCP `IsError=false` 的普通结果里夹带被拒绝的 `[999]` 草稿。`bad-citation-once` 触发 reset 重试后 `answer` 只含第二版内容。
8. 跨副本限流：在 `RATE_LIMIT_BACKEND=redis` 下启动 2 个 API 容器（`--mode=api`），前置轮询负载均衡用同一用户的不同 `qa`/`full` token 交替向两个副本发有效请求，同一分钟内合计前 10 次进入生成、第 11 次返回 429 `RATE_LIMITED` 并带正整数 `Retry-After`；换另一用户不受影响。
9. 契约与文档：R1 后正常 `gen:api` 生成文件同步入库，`web/src`（除 `api/openapi.json` 与 `api/schema.d.ts`）零 diff；`docs/api/sse-mcp-and-tokens.md`、README MCP 段落、`CHANGELOG.md` 与工具描述一致写明 `qa` scope、`history` 上限和非持久行为变化；MCP `initialize` + `tools/list` + `tools/call` 在 Streamable HTTP 与 stdio 两种传输下均通过黑盒测试。

### 3.4 NB-4 RAG 业务终态与摄取可观测性及告警外发

**用户故事**：作为系统运维工程师（`sysadmin`）和负责知识库质量运营的平台管理员，我希望在 Prometheus 和 Grafana 中直接看到问答业务终态（带引用成功、无引用回答、零命中及根因、部分中断、业务失败、主动取消）、检索精排降级和摄取任务结果，并让重要告警通过 Webhook 真正发到外部接收端，以便在 HTTP 状态仍是 200 或队列积压还没超过阈值时就能发现质量问题与故障。

**目标用户与场景**

| 角色 | 熟练程度、频率与决策权 | 典型场景与当前盲区 |
|---|---|---|
| 运维工程师 / `sysadmin`（第一责任人） | 熟悉 Prometheus、Docker Compose 与反代配置；7×24 接收告警，工作时间处置；有权调整部署配置与阈值 | 模型 API Key 欠费或超时导致问答 SSE 内返回 `error LLM_001`，但 HTTP 状态是 200，现有 `WoodpeckerHTTP5xx` 一直绿；或者批量上传因 Git 认证失败/地址被拒而确定性失败、不重试，`pending` 和 `retry` 都没堆积，队列两条告警也不触发 |
| 运维只读员工 `ops_viewer` | 熟悉看板读图和初步排查；日常盯盘；只有 `/admin/system` 读权限，无写配置权 | 能通过 Grafana 看板区分“检索零命中是没有原始候选，还是 rerank 阈值把候选全截掉了”，缩小问题给后端还是模型配置，但看不到用户提问正文与密钥 |
| 平台管理员 `tenant_admin` / 知识库运营负责人 | 理解 embedding/rerank 阈值概念；周度复盘或模型换型后观察；决定是否调整参数（后续配合 `NB-1`） | 模型未配 rerank 或 rerank 接口抖动降级时，结果仍正常返回但精度下降（`Reranked=false`），现有告警正则不匹配 `search_rerank`/`llm_rerank` 降级场景，运营完全无感知 |
| 后端研发工程师 | 熟悉代码阶段划分；按告警和指标归因修复缺陷 | `chat_ask.go` 的检索失败、引用越界重试、落库代际拒绝等业务分支没有任何 Prometheus 计数，`internal/service/chat_ask.go` 与 `internal/worker/pipeline*` 目前都没有调用 `metrics` |

`[代码核实]` 当前监控已有 7 个指标族、Prometheus/Grafana compose 配置、5 条告警规则和 5 个看板面板（[metrics.go](../../internal/metrics/metrics.go#L24-L62)、[docker-compose.monitoring.yml](../../docker-compose.monitoring.yml)、[alerts.yml](../../deploy/monitoring/alerts.yml)），不能从零重做；`RunQueueMetrics` 也确实在所有模式启动并只读 Redis inspector，API `/metrics` 能看到队列深度（[main.go](../../cmd/server/main.go#L202-L203)、[worker/run.go](../../internal/worker/run.go#L121-L148)）。真正的缺口是：

1. 业务终态与失败原因盲区：SSE 在发出响应头后业务错误以 `error` 帧结束，HTTP 状态恒为 200（SSE 错误码包括 `LLM_001`、`LLM_002`、`RETRIEVAL_001`、`MODEL_001`、`INTERNAL`，见 [d2-sse-citation-current-state.md](./d2-sse-citation-current-state.md) §1.3）；零命中固定回复也发 `done`（`chat_ask.go:491-495`）；有命中但模型不写 `[n]` 时也发 `done` 且无引用（同文档 §2 末注）；rerank 失败静默回退 RRF 序。这些全都不体现为 HTTP 5xx。
2. 指标口径混用与漏告警：告警 `WoodpeckerLLMErrors` 用绝对失败速率 `rate(...) > 0.1` 而非失败比例，且匹配 `stage=~"llm_.*"` 漏掉 `search_hybrid`、`query_rewrite` 和业务层 `search_rerank` 降级（`search.go:281,292,301` 的 `reason` 标签还混用 `unconfigured` 与 `failed`，与 `metrics.go` help 注释不一致）；队列指标采集失败只 `slog.Warn` 后继续，Prometheus gauge 保留上次旧值（`worker/run.go:136-145`），Redis 抖动时可能长期展示过期积压数。
3. 摄取确定性失败无告警覆盖：`WoodpeckerIngestRetriesPiling` 只看 `retry > 10`、`WoodpeckerIngestQueueBacklog` 只看 `pending > 50`；`CHANGELOG` 已明确确定性失败不再做 3 次无效重试，因此认证错误、仓库超限或 SSRF 拒绝可以在 0 重试、低积压下让任务大批失败。DB 里的 `FinishedAt`、`HeartbeatAt`（[document.go](../../internal/model/document.go#L99-L115)）和 asynq 在线 Worker 列表（`OpsHandler.checkQueue` 已有查询逻辑，`ops.go:200-222`）目前没有变成 Prometheus 可告警指标。
4. 告警只停在 Prometheus 页面：现有 `prometheus.yml` 只有 `rule_files` 没有 `alerting` 接收器配置（[prometheus.yml](../../deploy/monitoring/prometheus.yml)），`docker-compose.monitoring.yml` 只起 Prometheus 和 Grafana，Grafana provisioning 目录只有 `datasources` 和 `dashboards`，没有任何通知联系点；触发告警后无人收到外部通知。
5. 监控端口默认全网卡暴露：监控 compose 直接写 `${PROMETHEUS_PORT:-9090}:9090` 和 `${GRAFANA_PORT:-3000}:3000`（`docker-compose.monitoring.yml:23-24,40-41`），未指定绑定 IP 时默认绑 `0.0.0.0`；Prometheus 自身无鉴权，在共享云机或办公网络上会直接暴露指标、查询和告警状态，与 R1 `E-01` 网络隔离红线冲突。

**范围与价值摘要**

- 做什么（详细规格统一在 §4，不在两处重复维护）：保留既有 7 个指标族；新增正交的阶段调用计数、rerank 三态、检索四种结果、问答六种业务终态与耗时、引用自动重试计数；新增 API 进程内采集的队列新鲜度、在线 Worker 数、最老排队时长、近 15 分钟完成结果快照与僵尸候选任务数（worker 保持无 HTTP 端口）；把告警统一收敛到 Prometheus 单引擎求值，新增 Alertmanager 服务并通过 Webhook 外发；默认把 Prometheus/Grafana/Alertmanager 宿主机端口绑定到 `127.0.0.1`；扩充 Grafana 看板与运维 runbook。
- 本期不做：OpenTelemetry 分布式 Tracing 全链路改造、按用户/租户的 Token 计费账单、Prometheus 高可用或长期存储集群、自动调整线上检索阈值、任何 Web 页面改动、新增 SQL 表/列迁移、在指标标签中放 `kb_id`/`user_id`/查询原文/模型 Key。
- 优先级与价值：`BP0`，本批唯一建议立即立项的下一增量。它不直接提升模型排序分数，但能消除 R1 RC 进入真实模型试点后最大的运营盲区，并为后续 `NB-1` 坏例回放与 `NB-2` 改写策略上线提供可信的前后对比指标。可核验目标：进入生成执行的问答终态 100% 计入六种互斥终态之一；rerank 降级与确定性摄取失败在测试条件下 100% 触发对应告警规则并送达 Webhook；指标标签 0 用户正文/密钥泄露；既有 REST/SSE 与检索排序行为零变化。
- 工作量：总计 12.2 人日（`Pdm 0.6`、`Arc 0.6`、`Be 5.5`、`Qa 3.0`、`Ops 2.5`），详细工作包拆分与 PR 切分见 §4.8。

**技术依赖与风险（摘要）**

- 硬前置为 R1 M4 准出（代码改动在 M4 后合入），以及 R1 `B-04` 已确定的问答终态/引用规则（指标埋点只观察终态，不改状态机分支）。测试依赖 R1 `E-03` mock 故障注入（若届时个别故障模式在 R1 有调整，用包内 fake 或黑盒桩补齐同名故障输入，不把验收绑死在某个模型名后缀上）。
- 主要技术风险：多副本进程内 Counter 重复计算、SSE 多分支重复或漏计终态、新指标标签基数膨胀、PromQL 向量标签不匹配、Grafana 与 Alertmanager 双引擎重复告警、Webhook URL/Token 泄露、监控端口改绑回环对远程运维习惯的影响。每一项的具体约束、阈值和回滚方法都在 §4 对应小节中给出可测试规则。
- `web/` 与数据库影响：不新增 REST 路由、不改 swaggo 注解，因此 `docs/docs.go` 与 `web/src/api/*` 均可保持零 diff；不改 `migrations/` 和 `schema_sqlite.sql`，备份恢复与回滚只涉及二进制镜像与监控配置，无数据库回滚负担。

**是否挤占 R1 的 Must 范围**

- 推荐排期口径：否（R1 M4 后代码合入）。如希望在 R1 M4 前提前做口径对齐，只允许在 R1 D11 功能冻结后评审纯文档版指标字典与告警阈值表，投入不超过 `Pdm 0.2 + Arc 0.2` 人日；若此时 `Arc` 已达 5.0 人日负载（无 Alg 且启 `Q-02`）则连这项预审也推迟到 M4 后，代码 PR 一律等 M4 完成后再合入。
- 强塞 R1 窗口口径：是，高冲突。
  - 问答终态埋点需要触碰 `internal/service/chat_ask.go`（至少读终态分支挂观察点），与 Must `B-04`（Be 1.8 / Qa 0.6，D7 前持续改 SSE 状态机与并发测试）同文件重叠；检索/改写计数与 `B-06`（Be 1.0）、`Q-01`（Be 0.5）改动文件重叠，可能引入时序抖动干扰 R1 Soak 与 `Q-03` 稳定性基线。
  - `Ops 2.5` 人日远超 R1 Ops 仅有的 `0.9`（未启 Q-02）或 `0.5`（启 Q-02）人日突发余量；`Qa 3.0` 人日也超过 QA `2.4 / 1.6` 人日机动余量，会直接挤压 Must 的 `R-01` 恢复演练、`B-05` 7 组故障复跑和 `R-03` 发布演练。
  - 若坚持在 R1 内合入，必须走 PM + Arc + PMO 三方 CR 并按规则从非阻断测试扩展或取消 `Q-02`/`S-01` 中置换，不得默认挪用 Be 缺陷专项池。本文不建议这样做。

**验收标准**

候选的完整 14 条 Go/No-Go 验收标准统一在本文 §4.7（`AC-01` 至 `AC-14`）给出，覆盖契约零变化、指标精确计数与 `-count=2` 隔离、标签基数与脱敏、单进程/多副本拆分拓扑抓取、采集器故障新鲜度、`promtool test rules` 正反边界、真实 Prometheus + Alertmanager + Webhook 收发与恢复通知、凭据文件权限与零泄密、默认回环绑定、看板 PromQL 实查以及陌生环境照手册复跑。此处不维护第二份简化验收口径，避免两处漂移。

### 3.5 NB-5 Compose 安全升级预检与可验证周期备份

**用户故事**：作为用 Docker Compose 自托管 Woodpecker 的运维工程师，我希望升级前有一条不会偷偷触发自动迁移的只读体检命令、一条先验证备份再停机切换目标镜像的安全升级命令，并且平时备份能定时跑、定期自动恢复到隔离环境证明真能恢复，以便遇到无 down 迁移和数据清洗时升级有底气、出问题知道怎么回退、日常备份不是摆设。

**目标用户与场景**

| 角色 | 熟练程度、频率与决策权 | 典型场景与痛点 |
|---|---|---|
| 自托管运维工程师 / `sysadmin`（主要使用者） | 熟悉 Docker Compose 和 `.env`，不一定熟悉 Go/GORM 迁移内部；每次版本升级（低频关键操作）和日常值班 | `docker-compose.yml` 中 API 与 Worker 启动时各自自动迁移（[docker-compose.yml](../../docker-compose.yml#L44-L46)、`main.go:249`、`worker/run.go:32`），直接 `up -d` 会并发换新旧容器；`upgrade.sh` 是裸机/二进制升级路径且当前在 `origin/dev` 上缺备份仍 warn 继续（R1 `R-01` 正在修该路径，但不替代 Compose 编排） |
| 仓库 owner / 数据负责人 | 关注数据不可逆损坏与凭据可解密；批准升级与回滚窗口 | 迁移无 down，`schema_0005` 做不可逆清洗；只备份 DB 不备份 `uploads` 或弄错 `ENCRYPTION_KEY`（多空格、换行、写错变量）会导致库能恢复但模型 API Key/Git 凭据解不开（`ErrCiphertextInvalid`） |
| 运维接班人 / 值班同事 | 未参与上次升级；需要照命令和清单执行 | 现有 `adminctl` 子命令在 `switch` 之前无条件执行 `database.Open` 和 `MigrateWithOptions`（[main.go](../../cmd/adminctl/main.go#L38-L53)），运行 `adminctl list` 查看用户也会先跑迁移；未来加 `doctor` 若沿用这个 main 结构，“体检”本身就会改库 |

**范围定义（做什么）**

1. 只读体检命令 `adminctl doctor`（绝不执行迁移）
   - 先调整 `cmd/adminctl` 的子命令分发顺序：先解析 `os.Args[1]` 是否为已知子命令，未知子命令直接打印 usage 并以退出码 2 退出，**不连接 DB、不执行迁移**。既有 `list`/`set-role`/`reset-password`/`bootstrap` 四个子命令的正常迁移行为保持不变（避免破坏 R-01 回滚演练和管理员恢复习惯）；只有新增的 `doctor` 走全新的只读入口。
   - `doctor` 打开连接池时绝不调用 `Migrate` / `MigrateWithOptions`，也不做任何 `AutoMigrate`、DDL 或写业务表操作；检查范围只依赖自现有基线起就存在的核心表与字段，保证“用新镜像体检旧 schema 库”不会崩。
   - 检查项与判定级别：

     | 检查组 | 检查内容 | 判定规则（`FAIL` / `WARN` / 信息） |
     |---|---|---|
     | 配置与密钥强度 | `cfg.Validate()` 生产校验、`BOOTSTRAP_MODE` 合法性与半配置账号、`JWT_SECRET`/`ENCRYPTION_KEY` 非占位且长度达标（只报通过与否，永不输出值） | 校验拒绝为 `FAIL`；部分账号组已配置但不完整为 `FAIL`；仅已有用户升级库完全未配某组引导账号按现有规则允许跳过但给 `WARN` |
     | 代理与出站配置 | `TRUSTED_PROXIES` 是否含 `0.0.0.0/0` 或 `::/0`；`FETCH_ALLOW_CIDRS` 规范化列表 | 通配全网可信代理为 `FAIL`（除非显式 `--allow-insecure-proxy` 并打醒目警告）；普通宽私网段给 `WARN` 提示按 `README` 收窄到实际反代 IP |
     | DB/Redis 与扩展 | PG 连接与只读查询延迟、Redis `PING`、`pgvector`/`pg_trgm` 扩展是否安装 | 连接失败或扩展缺失为 `FAIL`；延迟只记录数值 |
     | 迁移一致性（不改库） | 查询 `applied_migrations` 与嵌入迁移文件 SHA-256 对照：`pending_count`、`checksum_mismatch_count`、`unchecksummed_count`、未识别记录 | `checksum_mismatch_count > 0` 或存在非 NULL 的异常 checksum 记录为 `FAIL`；无 checksum 旧记录且未显式开 `MIGRATIONS_TRUST_UNCHECKSUMMED` 为 `FAIL`；默认模式下 `pending_count > 0` 只作信息展示（升级前本来就有待迁移项，不能因此误拦升级！），带 `--require-up-to-date` 时 `pending_count > 0` 判 `FAIL`（用于升级后与恢复后验收） |
     | 密文可解密性 | 用当前 `ENCRYPTION_KEY` 在内存中逐一尝试解密所有非空的模型服务凭据与 Git 凭据密文，统计 `checked`、`decrypt_ok`、`decrypt_failed` | `decrypt_failed > 0` 为 `FAIL`；只输出失败数量与前 20 条记录 ID（不含密钥明文/密文）；若历史库凭据列名与当前一致则全量覆盖，不抽样漏检 |
     | 存储与磁盘余量 | `BLOB_BACKEND=local` 时 `UPLOAD_DIR` 可读与占用字节；通过 `pg_database_size` 估算 DB 体积；`--backup-dir` 所在文件系统可用字节 | 目录不可读为 `FAIL`；可用空间 `< (DB 体积 + uploads 体积) × (1 + margin/100)` 为 `FAIL`（`margin` 默认 20，可配置整数 10–100）；`S3` 后端时只做配置完整性检查并注明 S3 对象本体不在本地 uploads 备份内（与 `blobstore` 职责一致） |

   - CLI 参数与输出：`adminctl doctor [--backup-dir <path>] [--require-up-to-date] [--strict] [--json]`。`--strict` 把配置类 `WARN` 提升为 `FAIL`。默认人类可读输出逐条 `PASS/WARN/FAIL`；`--json` 输出稳定结构 `{overall: "pass"|"fail", checked_at: <RFC3339>, duration_ms: N, checks: [{id, status, summary, details?}]}`。退出码：`0` = 通过（允许无 `--strict` 下的 WARN），`1` = 任一 `FAIL`，`2` = 命令参数错误。全程零外部模型推理调用、零自动建账号。

2. 单次迁移运行模式 `server --migrate-only`
   - `cmd/server` 新增 flag `--migrate-only`：加载并校验配置后，只执行一次 `database.MigrateWithOptions` 并返回退出码（成功 0、失败非 0），不启动 HTTP 服务、不启动 asynq Worker 消费、不启动 `RunQueueMetrics` goroutine。
   - 作用是让 Compose 升级在“所有旧 API/Worker 均已停止”的窗口内只由一个受控进程执行迁移，而不是让新 API 和多个新 Worker 同时起来各自迁移。

3. Compose 安全升级脚本 `scripts/deploy/compose-upgrade.sh` 与 `make docker-upgrade`
   - 调用形式：`make docker-upgrade IMAGE_REF=<registry/image:tag或digest> [IMAGE_TAR=<woodpecker-server-image.tar.gz>]`。支持两种明确目标来源：指定 registry 镜像引用（预拉取并解析 digest），或使用 R-03 产出的离线镜像 tar.gz 并先用 Release 的 `SHA256SUMS` 校验文件哈希（`sha256sum -c` 只针对对应镜像包与 `build-info.json` 条目执行）。不接受“什么都不传就默默构建源码 latest”。
   - 升级性质明确定位为计划内停机维护升级，不宣传零停机滚动切换（原因是迁移含不可逆清洗、未声明跨版本新旧 schema 双向兼容）。
   - 固定阶段与每阶段失败动作（状态机要求写进脚本头部注释和 runbook）：

     | 阶段 | 关键动作 | 失败时动作（保持数据安全优先） |
     |---|---|---|
     | S0 无停机预检 | 解析并校验 `COMPOSE_PROJECT_NAME`（只操作该 project label 匹配的容器）；`docker compose config -q`；`flock` 检查无其他升级/备份持锁；预拉目标镜像或校验并 `docker load` tar；记录目标 Image ID、旧 `api`/`worker` Image ID；目标镜像内运行 `adminctl doctor --backup-dir <dir>` 预检；**跨容器配置一致性检查**：对比 `api` 与 `worker` 的 `ENCRYPTION_KEY` SHA-256 指纹（不打印 key 本身）、规范化 `FETCH_ALLOW_CIDRS` 集合、显式 `WORKER_ID` 与 `WORKER_REPLICAS` | 立即非零退出；此阶段尚未停任何业务容器，线上服务 0 中断。硬失败项：`ENCRYPTION_KEY` 两端指纹不一致（升级后必有一端解不开密文）、规范化 `FETCH_ALLOW_CIDRS` 两端不一致（README 明确两端都要配，不一致会导致接入通过但 worker 拉取失败）、`WORKER_REPLICAS > 1` 且显式设了非空固定 `WORKER_ID`（多副本共用同一 ID 有互杀风险）；若 `api` 多副本且 `RATE_LIMIT_BACKEND != redis` 在 `--strict` 下拦截、默认给 WARN |
     | S1 建独占运行目录 | 创建 `${BACKUP_DIR}/upgrades/<UTC时间戳>-<pid>/`（目录 `0700`），获取与定时备份共用的排他 `flock` | 退出非 0，业务容器未停 |
     | S2 停写入流量（维护窗口开始） | 记录 `maintenance_start`；先 `docker compose stop -t 45 worker`，再 `stop -t 45 api` | 停止失败时尝试用原镜像 `--no-build` 恢复原服务并校验旧服务状态，非零退出并打印人工介入提示 |
     | S3 强制备份与校验 | 调用 R-01 交付的 `compose-backup.sh`（不另写简化版裸 `pg_dump` 逻辑）产出 PG custom dump 与 uploads 归档；执行文件非空、SHA-256 和 `pg_restore --list` 校验；原子 `.partial` 改名；写出 `manifest.json`（备份时间、各文件相对名/SHA-256/字节数、DB 名、核心表行数快照、`applied_migrations` 完整列表、**原镜像 `image_ref` 与 `image_digest`/`Image ID`**、uploads 文件数）与权限 `0600` 的 `env.backup` 原配置副本 | 未执行任何迁移！清理或保留明确命名的 `.partial` 残片（绝不改名为正式 `.dump`），用旧镜像 `--no-build` 重新拉起旧 API/Worker 并验证旧 `/readyz` 200，然后非零退出 |
     | S4 单次受控迁移 | 用目标镜像以相同 `.env` 与 `DATABASE_URL` 运行 `server --migrate-only` | 保持新 API 不对用户开放（不自动拿旧二进制去启动已变更 schema），打印该运行目录路径、已生成备份路径和精确手册回滚步骤；重跑脚本支持幂等续跑（已完成迁移由 runner 自动跳过） |
     | S5 启动目标 API 并禁源码构建 | 在运行目录生成临时 override（`0600`），固定 `api.image`/`worker.image` 为解析后的目标镜像；执行 `docker compose ... up -d --no-build api`；`docker inspect` 核对实际 `.Image` ID == 预拉目标 Image ID | 不自动恢复旧二进制；输出诊断日志位置与回滚手册命令；返回非 0 |
     | S6 升级后验收与启动 Worker | 轮询 `/readyz`（上限 120s）→ 运行目标 `adminctl doctor --require-up-to-date --json`（必须 `pending=0` 且 `decrypt_failed=0`）→ 核对 `/api/v1/version` 非空（若 R-03 `build-info.json` 可用则核对 commit 一致）→ `up -d --no-build worker` → 核对全部 worker 容器 Image ID 为目标 Image ID，连续 60 秒无状态退化成 exited/反复重启 | 同上，保持可诊断现场、给出精确回滚入口，绝不自动 `pg_restore` 覆盖已有新写入的数据库 |
     | S7 完成 | 写 `result.json`（`status="success"`、总停机秒数 `rto_seconds`、开始/结束时间、备份 manifest SHA-256、旧/新 Image ID） | 打印总停机秒数、备份路径与回滚手册链接，退出 0 |

   - 历史首版升级兼容：若当前运行的旧镜像内还没有 `adminctl doctor`，S0 改用目标镜像中的 `doctor` 执行只读检查（`doctor` 已验证只依赖基线核心表列），并跳过“旧容器内执行 doctor”的分支；其余 S0–S7 校验一项不少。
   - 回滚保护纪律：迁移无 down，且升级后新服务可能已产生新数据，因此脚本绝不默认自动把旧 dump 覆盖恢复到原库。提供独立显式回滚恢复脚本 `scripts/deploy/compose-rollback-restore.sh --from-upgrade-dir <dir> --confirm-project <project名>`：执行前校验 manifest 和 `.env` 备份哈希，强制要求显式传入当前 compose project 名作为防误触口令；内部流程为停新服务 → 恢复 dump 到**新的临时数据库/卷**并先跑隔离自检 → 自检通过后才切换 compose 数据卷指向（或按手册受控替换）并启动指定旧镜像 `--no-build` → 全程记录丢失窗口 RPO（升级开始后的新写入不在升级前备份内，必须在手册和命令输出中明确写出）。若 `env.backup` 中 `ENCRYPTION_KEY` 与当前环境不同，恢复时明确按升级前 `.env` 的原密钥启动，避免把“密钥改了导致解密失败”当成数据损坏。

4. 周期定时备份、保留策略、并发锁与失败通知
   - 交付文件与入口：新增 `scripts/deploy/compose-scheduled-backup.sh`、systemd service/timer 单元模板（放在 `deploy/systemd/` 或 `scripts/deploy/` 下合适目录，路径评审时定）与非 systemd 环境的 crontab 配置示例；提供 `make docker-backup-schedule-install` / `make docker-backup-schedule-remove`（仅生成并复制 unit + `systemctl enable --now`，执行前要求 root 且明确打印目标 unit 路径，不在 CI 默认执行）。
   - 默认计划：每天一次，默认时间 `03:17`（可用 `BACKUP_SCHEDULE` 环境变量覆盖 calendar spec），脚本启动时读取 `COMPOSE_PROJECT_NAME` 与 `BACKUP_DIR`（默认 `/var/backups/woodpecker`，目录权限强制 `0700`、文件 `0600`）。
   - 并发互斥：定时备份与 `compose-upgrade.sh` 的备份阶段使用同一把 `flock -n` 锁文件（如 `/run/lock/woodpecker-compose-backup-<project>.lock`，无 `/run/lock` 权限环境用 `${BACKUP_DIR}/.backup.lock`）；拿不到锁时本次跳过、写状态文件 `last_run.json` 标记 `status="skipped_locked"`，不并发跑两个 `pg_dump` 抢满磁盘 IO。
   - 保留策略：日常定时备份保留最近 `KEEP_DAILY`（默认 14，范围 1–60）份**完整校验通过**的备份，另保留最近 `KEEP_WEEKLY`（默认 4，范围 0–12）个 ISO 自然周内各第一份已验证备份；最新一份已验证备份和任何带有升级锁标记的文件永不清理。只删除受管 `daily/` 目录内同时具备同名有效 `.dump`/manifest 且命名严格匹配固定时间戳格式的过期文件，清理清单写入 `prune.log`；升级备份保存在独立的 `upgrades/` 子目录，周期清理**绝不跨目录删除** `upgrades/` 下任何文件（升级备份保留 30 天由独立规则处理或按手册人工清理，脚本默认不在周期任务里删升级备份，防止误删回滚点）。
   - 状态与可选失败 Webhook：每次运行原子写 `${BACKUP_DIR}/state/last_scheduled_backup.json`（0600，含 `status`（`success`/`failed`/`skipped_locked`）、`finished_at`、`duration_seconds`、`backup_path`、`sha256_ok`、失败摘要脱敏串）。若配置 `BACKUP_ALERT_WEBHOOK_URL`，在备份失败或连续两次 `skipped_locked` 时发送 HTTP POST JSON `{event, project, status, finished_at, error_summary, backup_path}`（用 Python3 标准库 `urllib.request` 实现，避免依赖额外 curl 参数差异；超时 10s，失败只记日志不影响原退出码）；`error_summary` 先经脱敏函数替换 URL userinfo、密码、`ENCRYPTION_KEY`/`POSTGRES_PASSWORD` 环境变量值再截断到 500 字符。systemd unit 以非 0 退出使服务进入 `failed` 状态供 systemd/监控采集。

5. 隔离恢复自检 `scripts/deploy/compose-verify-restore.sh`（及 `make docker-verify-restore`）与升级联动门禁
   - 入参：`make docker-verify-restore [BACKUP_DIR_OVERRIDE=<目录>] [KEEP_ON_FAILURE=1]`，默认取 `state/last_scheduled_backup.json` 指向的最新成功备份（也可 `--backup <manifest路径>` 显式指定升级前备份）。
   - 恢复用镜像严格绑定备份版本：从备份 `manifest.json` 读取产生该备份时的 `image_digest`（或本地 `Image ID` + 原 `image_ref`），恢复自检使用该确切镜像启动临时服务，**绝不用当前最新镜像去恢复旧备份后顺手把临时库迁移了**。若该原版本镜像本机不存在且拉取失败，立即报错退出并提示先 `docker load` 或 pull 原 digest，不自动换版本。
   - 一致性快照与清单（解决在线备份行数口径漂移）：定时备份与升级前备份在产出 `manifest.json` 的 `core_table_counts` 时，统一使用 PostgreSQL 原生快照导出机制：先在一个 `REPEATABLE READ` 只读事务内执行 `SELECT pg_export_snapshot()` 并在同一事务内查出 8 张核心表（`users`、`knowledge_bases`、`documents`、`chunks`、`conversations`、`messages`、`message_citations`、`feedbacks`）的行数，保持该事务连接打开直到 `pg_dump --snapshot=<snapshot_id>` 完成后再提交关闭。这样 dump 的内容与 `core_table_counts` 严格对应同一时点快照，不受备份期间外部并发增删影响；升级 S3 处于停写窗口时同样走该逻辑，保持代码路径唯一。manifest 记录各表行数、`applied_migrations` 列表、备份文件与 uploads tar 包的 SHA-256 和字节数，以及从打好的 uploads tar 包内成员列表统计出的 `uploads_file_count`（直接读归档成员计数，不与打包后仍可能清理的源目录比对）。若 R-01 的 `compose-backup.sh` 暂不支持 `--snapshot`，由本候选在复用其校验与原子改名逻辑的基础上补充该参数支持，并由 Arc 评审长事务保活实现。
   - 隔离环境拓扑：临时 compose project 名匹配 `^wp-restore-verify-[a-z0-9-]+$`（由时间戳与 PID 生成），使用全新的 `pgvector/pgvector:pg17` 容器与全新命名卷，不映射任何宿主机 PG 端口。把备份的 `pg_dump` 与 uploads 恢复到全新临时库和临时卷后，以备份时的 `ENCRYPTION_KEY` 启动临时 API 容器（固定 `--mode=api`，避免后台 Worker 消费任务或改写恢复后的数据；同时设 `BOOTSTRAP_MODE=disabled`、`MIGRATIONS_TRUST_UNCHECKSUMMED=false`）。临时 API 同样不映射宿主机端口，探针与检查命令通过 `docker compose exec` 或临时内网工具容器执行；密钥通过权限 `0600` 的临时 env 文件注入并在脚本退出 trap 中 `rm -f` 清理，不打印到 stdout/stderr。
   - 自检断言（全程不调用任何外部模型推理接口）：
     1. 临时 `/readyz` 返回 200；`applied_migrations` 全表 `(name, checksum)` 与 `manifest.json` 中的列表完全一致（既验证迁移元数据完整恢复，也证明启动临时容器时没有偷跑新迁移）。
     2. 上述 8 张核心表在恢复后的 `count(*)` 与 `manifest.json` 的 `core_table_counts` 逐表完全相等（行数严格一致，不靠近似范围容忍）。
     3. 在临时 API 容器内执行 `adminctl doctor --require-up-to-date`（同版本恢复库 `pending=0`）：退出码为 0，模型与 Git 凭据 `decrypt_failed=0`，证明原 `ENCRYPTION_KEY` 与密文匹配。
     4. SQL 校验 `pg_extension` 同时含 `vector` 与 `pg_trgm`；任取一条非空 `embedding` 分块，在 SQL 内计算它与自身向量的余弦距离 `< 1e-6`（验证向量列和扩展查询可用，不调外部 embedding 服务）；`message_citations` 非空时抽查至少一条引用快照字段可读。
     5. uploads 一致性：校验 uploads tar 包整体 SHA-256 与 manifest 一致；将归档解压到新的临时卷后，统计其中的文件成员数量与 manifest 的 `uploads_file_count` 完全相等（对空包则断言计数为 0）。
   - 清理与自我保护：脚本用 `trap cleanup EXIT INT TERM` 保证正常结束、断言失败、超时或收到信号时，先收集临时容器必要日志到 `${BACKUP_DIR}/verify-reports/<run>.log`（扫描并脱敏替换密码/密钥字符串），再执行 `docker compose -p <temp_project> down -v --remove-orphans`，最后删除临时 `0600` env 文件和临时解压目录。仅当显式传 `--keep-on-failure` 且结果为失败时保留现场供调试（打印醒目保留警告与手动清理命令，且绝不自动删除源库）。
   - 自检报告与升级门禁联动：
     - 每次自检原子写 `${BACKUP_DIR}/state/last_restore_verify.json`（`status`、`verified_at`、`backup_manifest_sha256`、`rto_seconds`、各断言结果），自检失败同样触发可选 `BACKUP_ALERT_WEBHOOK_URL` 通知。
     - 可选 systemd 周度自检 timer：默认每周日 `04:37` 运行，可用 `ENABLE_WEEKLY_RESTORE_VERIFY=false` 显式关闭（关闭时在安装输出打印“备份将只做格式校验，不做实际恢复验证”警告）。
     - 与 `compose-upgrade.sh` 联动规则（精确判定表）：
       - 从未有过自检记录（`last_restore_verify.json` 不存在）：允许升级，但打印醒目提示“尚未做过历史备份恢复自检，请在升级后 7 天内执行 `make docker-verify-restore`”；本次 S3 升级前备份仍必须实时通过 `pg_restore --list` 与哈希校验。
       - 已有自检记录，最近一次 `status="failed"` 且 `verified_at` 距今 `< 7` 天，或最近一次成功自检距今 `> 14` 天且配置了 `REQUIRE_RECENT_RESTORE_VERIFY=1`：默认中止升级（发生在 S0 未停机前）；运维确认风险后可显式追加 `--allow-unverified-restore` 参数继续，并在开始和结束摘要两次打印风险警告。

**本期不做**

- 不改造裸机 `scripts/deploy/linux/upgrade.sh` 的主流程（这是 R1 `R-01` Must 的范围）；NB-5 只做 Docker Compose 部署形态，不混写两条升级路径。
- 不实现跨机房自动异地容灾集群、不停机在线滚动迁移、不做数据库 PITR（WAL 归档回放）方案；周期备份默认仍在本地/运维挂载的 `BACKUP_DIR`，自动上传到加密对象存储列入后续再评估项，本文在已知限制中如实写明“主机整体损毁且未将 `BACKUP_DIR` 挂到外部存储或未手动异地拷贝时，本地备份也会一并丢失”。
- 不做备份加密密钥托管系统（因为 `BACKUP_DIR` 强制 `0700`/`0600`；若用户把 `BACKUP_DIR` 挂到外部存储或手动异地拷贝，手册要求该外部存储/介质自行加密并限制访问权限）。

**价值与优先级**

- 价值依据 `[代码核实]`：R1 `R-01` 解决的是“升级前必须有备份”和首次人工恢复演练，`R-03` 解决制品校验与手工冷启动；日常运行中的“体检命令一跑就自动迁移”（`adminctl` 现状）、“API/Worker 双端各自自动迁移与镜像 `latest` + `build:` 导致误构建”、“备份写出来了但从未真正 restore 验证过”仍是产品化空白。NB-5 把这些手工动作收敛成可重复、可测试、可回滚的 Compose 运维产品能力。
- 优先级：`BP1`。它硬依赖 R1 `R-01`（`compose-backup.sh`、`make docker-backup` 与恢复手册）和 `R-03`（`SHA256SUMS`、可用镜像 tar 与不可变 tag 规则），这两项在 `DEV-96c7deb` 上尚未合入代码，因此必须在 R1 M4 之后启动最自然；建议在任何真实团队生产/准生产环境从 R1 RC 升级到下一版之前完成。

**工作量（人日与角色）**

| 工作包 | `Pdm` | `Arc` | `Be` | `Qa` | `Ops` | 小计 |
|---|---:|---:|---:|---:|---:|---:|
| `adminctl doctor`（只读不迁移、全量解密与快照比对）与 `server --migrate-only` | 0.1 | 0.2 | 2.4 | 0.6 | 0.2 | 3.5 |
| `compose-upgrade.sh`、`make docker-upgrade` 停机升级编排与显式回滚恢复脚本 | 0.1 | 0.2 | 1.0 | 0.8 | 1.6 | 3.7 |
| 定时备份 timer/cron、`pg_dump --snapshot` 一致性清单、互斥锁、保留与失败 Webhook | 0.1 | 0.0 | 0.3 | 0.6 | 1.0 | 2.0 |
| `compose-verify-restore.sh` 隔离自检、周度任务、升级联动门禁与运维手册 | 0.1 | 0.2 | 0.3 | 1.0 | 1.2 | 2.8 |
| 合计 | 0.4 | 0.6 | 4.0 | 3.0 | 4.0 | 12.0 |

**技术依赖与风险**

| 类型 | 具体内容 | 缓解与控制 |
|---|---|---|
| R1 产物硬依赖 | 硬依赖 R1 `R-01` 的 `scripts/deploy/compose-backup.sh`、`make docker-backup` 与 `upgrade.sh` Bash 测试框架经验，依赖 `R-03` 的 `SHA256SUMS`、镜像 tar 命名与 `--no-build` 镜像 ID 验收方法 | 在 `R-01`/`R-03` 合入且 M4 后启动，直接调用 R-01 备份脚本或在其基础上扩展 `--snapshot` 支持，绝不另起一套互不一致的备份脚本；若 R-01 延期，NB-5 同步顺延，不在 R1 内抢跑脚本分叉 |
| 快照 `pg_dump --snapshot` 兼容性 | `pg_export_snapshot()` 要求调用方持有长事务且与 `pg_dump` 同库同用户权限，外部命令行组合要处理事务保活（连接断开快照即失效）与连接数占用 | 使用一个常驻后台 `psql`/Python `pg` 会话（或 Go 小程序封装，仓库已有 `pgx` 驱动）保持事务打开直到 `pg_dump` 完成；子进程失败时 `defer` 回滚关闭；在真 PG17 用并发写入压测验证导出期间新插入的行不进 dump 且 `core_table_counts` 与恢复后行数逐表严格相等 |
| 停机窗口时长与用户预期 | 停机窗口包含停进程 + `pg_dump` + uploads 打包 + 迁移 + 健康检查，数据量大时可能超过几十分钟 | 目标镜像预拉/预加载与 `doctor` 预检放在停机前（S0）；维护窗口从 S2 停容器才计时；`result.json` 记录实测 `rto_seconds` 与各阶段耗时；手册明确如何事前估算备份时长与通知用户，不承诺未经数据规模验证的固定 RTO 数字 |
| 多版本 schema 下运行新 `doctor` | 升级前拿新镜像里的 `doctor` 查旧库，如果 SQL 引用了新迁移才加的列会失败 | `doctor` 只查询基线已有的表/列（用户、文档、模型服务凭据等自 M1 起存在的核心表）和 `information_schema` 动态探测可选列；写“3 个历史基线库升级前运行新版 `doctor`”的 PG 集成测试 |
| 临时恢复误触源库或自动迁移 | 恢复脚本若拼错 `DATABASE_URL` 指向源库，或启动新镜像自动迁移源库，会造成不可逆灾难 | 临时项目强制使用脚本内部生成的独立 PG 容器服务名连接（脚本不接受外部传入目标 `DATABASE_URL`，只从临时容器网络内部拼接临时 DB 连接串！源 `DATABASE_URL` 仅用于 `pg_dump` 源连接，恢复连接串只可能指向 `wp-restore-verify-*` 内部主机名）；启动前断言临时 DB 容器 ID 不属于源 compose project label；`applied_migrations` 自检前后逐行相等 |
| 密钥落盘与清理 | 临时 env 文件和 `env.backup` 含明文 `ENCRYPTION_KEY`/密码 | 目录 `0700`、文件 `0600` 创建后立即 `chmod`；使用 `umask 077`；trap 清理临时 env 文件；日志写盘前统一脱敏；验收用哨兵密钥扫描全部 stdout/stderr/日志和 Git 未跟踪临时目录，确认 0 明文残留（`env.backup` 和备份目录自身受 0600 保护除外，测试结束后清理测试目录） |
| Shell 脚本可测性与破坏性误删 | Bash 拼接路径、未加引号变量或通配清理可能误删 | 遵循 R1 `R-01` Bash 测试模式（`set -euo pipefail`、`bash -n`、临时 `PATH` 注入 mock `docker`/`pg_dump`/`pg_restore`/`systemctl` 替身做离线分支测试 + 真 Docker `wp-*` project 实测）；所有 `rm`/`docker ... down -v` 只对脚本内部生成的受管路径与已通过 label 校验的临时 project 执行 |

**是否挤占 R1 的 Must 范围**

- 推荐排期口径：否。排在 R1 `R-01`（D6 脚本、D9 首次恢复演练）和 `R-03` 合入且 R1 M4 准出后启动；`doctor` 不改动 R-01 正在改的 `upgrade.sh` 主路径，R1 后扩展 `compose-backup.sh` 也不影响 R1 已验收结论。
- 强塞 R1 窗口口径：是，且为极高冲突（脚本、Makefile 与测试文件直接撞车）。
  - 直接重叠 Must `R-01`（Ops 1.3 / Be 0.7 / Qa 0.5，D5–D9 活跃开发 `upgrade.sh`、`compose-backup.sh`、Makefile 与恢复手册）、`R-02`（Ops 0.5 / Be 0.7 / Pdm 0.4，D10 前改 README/Makefile/CHANGELOG 与三份手册）和 `R-03`（Ops 1.4 / Be 0.3 / Qa 0.5，镜像 tag、SHA256 与冷启动编排逻辑）。同时改同一批脚本和 Makefile 目标必然产生合并冲突与重复定义。
  - 角色占用直接击穿缓冲：NB-5 需 `Ops 4.0 + Be 4.0 + Qa 3.0`，而 R1 Ops 总余量只有 `0.9 / 0.5` 人日，QA 非计划余量只有 `2.4 / 1.6` 人日，后端缺陷专项池必须留给 B-05/B-07/R-01 暴露的真实缺陷。强塞 NB-5 必然推迟 `rc` tag 或砍掉恢复演练质量，违反 R1 非目标“不扩新产品功能”。
  - 不新增 `web/` 或 Swagger 改动（`--migrate-only`、`adminctl` 和脚本都不改 OpenAPI 生成文件），所以它在 R1 的冲突纯粹来自运维脚本/测试与 Ops/QA 人力超载，而非前端契约。

**候选级验收要点**

1. `doctor` 绝不迁移与输出安全：构造缺最新迁移（`pending>0`）、`NULL checksum`、篡改 checksum、错误 `ENCRYPTION_KEY` 四种隔离库分别执行 `adminctl doctor --json`：`applied_migrations` 行数和所有业务表结构/行数前后零变化；退出码分别为 `0`（默认模式仅 pending 不失败）或 `1`（`--require-up-to-date` 下 pending、无 checksum 记录、checksum mismatch、解密失败均为 1）；加 `eval` 危险输入式文件名测试 JSON 输出可被标准解析器读取；输出中不含密钥明文。未知子命令在无 DB 环境下 0.5 秒内以退出码 2 返回且不产生网络连接。
2. 历史基线与新 `doctor` 兼容：从 3 个白名单历史基线 SQL（`5b92a1e`、`48b776d`、`0fdfa65` 对应 `35c8a6c` 窗口）建库并执行旧迁移到中间态后，用新版本二进制运行 `adminctl doctor --json` 均能正常执行并正确报告 `pending_count`（证明没有误查新版本才有的表列）。
3. S0 跨容器预检（真 Docker 隔离环境）：分别构造 `api`/`worker` 的 `ENCRYPTION_KEY` 差一个字符、`FETCH_ALLOW_CIDRS` 一端为 `10.1.0.0/16` 另一端为空、多 worker 显式同 `WORKER_ID` 三组配置运行 `compose-upgrade.sh`：全部在 S0 失败退出（非 0），脚本退出后原 API 容器保持 running、`/readyz` 持续 200、业务停机次数为 0；日志中打印的是不一致项名称与指纹前后 8 位而非完整密钥。
4. `--migrate-only` 行为：在含 1 个待执行测试迁移的专用测试库上执行 `server --migrate-only`：退出 0，`applied_migrations` 包含该迁移；运行期间 `GET :8080/api/v1/healthz` 不可连接（HTTP server 未启动），队列无本进程消费的 active 任务；再执行一次退出 0 且无重复迁移日志；注入一个校验失败的迁移记录时退出非 0。
5. 升级各失败阶段的 fail-closed 与恢复旧服务（离线 Bash 替身 + 真 Docker 双证据）：覆盖 S0 磁盘不足/目标镜像拉取失败、S3 `pg_dump` 非零、dump 为 0 字节、`pg_restore --list` 报错四类失败，全部在迁移前中止、源 `applied_migrations` 不变，脚本尝试拉起原镜像后旧服务 `/readyz` 恢复 200，正式目录下无把失败残片当有效备份的文件；S4 用专门注入失败 SQL 的一次性测试镜像触发迁移失败时脚本非零退出、保持新版本不对外提供流量、未执行自动 `pg_restore` 覆盖源库，输出包含本次备份 manifest 路径的回滚步骤。
6. 成功升级防假构建与计时：真 Docker 隔离 project 从旧版本镜像升级到本地 `docker load` 的目标版本镜像，运行 `make docker-upgrade IMAGE_TAR=...`（附正确 `SHA256SUMS`）：全日志中源码 `build` 步骤执行次数为 0（命令带 `--no-build`）；升级后所有 `api` 与 `worker` 容器 `docker inspect` 的 `.Image` ID 都等于刚加载的目标镜像 ID；`doctor --require-up-to-date` 通过；做一次真实“上传文档 → ready → 检索命中”冒烟（模型可用 E-03 或 mock）；`result.json` 记录的 `rto_seconds` 与脚本时间戳差一致（误差 ≤2 秒）。
7. 定时备份快照一致性、锁与保留：
   - 定时备份导出期间用并发脚本持续向 `conversations` 写入新行：`pg_dump` 使用已导出 snapshot，恢复后对应核心表行数与 manifest 的 `core_table_counts` **逐表精确相等**（不多不少），验证快照机制真实有效。
   - 同时启动两个定时备份进程：一个拿锁执行完成，另一个记 `skipped_locked` 不并发执行 `pg_dump`；两个进程与一次 `compose-upgrade.sh` 互斥同样成立。
   - 设置 `KEEP_DAILY=3, KEEP_WEEKLY=1` 并预造多日期已验证备份文件后执行清理：保留数量与规则一致、最新备份保留、`upgrades/` 子目录内全部文件原样未动；模拟备份失败时本地 Webhook 接收端收到含 `status="failure"` 的 JSON，报文与日志中不含数据库密码。
8. 恢复自检防偷迁移、无模型依赖与彻底清理：
   - 在正常与备份后源库又有新增/删除数据的两种情况下运行恢复自检：临时库 `applied_migrations` 与 manifest **完全一致**（证明用原 digest 镜像启动且未偷跑迁移）、8 张核心表计数与 manifest 快照完全相等、`decrypt_failed=0`、向量自距离 SQL 通过、全程外部 chat/embedding/rerank HTTP 调用次数为 0；源库行数在自检前后不因自检而变化。
   - 把备份 dump 改 1 字节或把 manifest 的 `image_digest` 改成另一个版本镜像：自检均在早期非零退出并给出准确原因。
   - 分别正常结束、故意断言失败、向脚本发 `SIGTERM` 三种方式结束自检（均不加 `--keep-on-failure`）：`docker ps -a`、`docker volume ls`、`docker network ls` 中匹配该 `wp-restore-verify-*` 名称的资源残留数均为 0，临时明文 env 文件不存在；状态文件与失败 Webhook 按结果正确更新。
9. 升级联动门禁：无自检记录首次升级可按规则继续并输出 7 天自检提醒；最近一次自检失败距今 2 天时再次升级在 S0 中止且停机 0 次，追加 `--allow-unverified-restore` 后允许继续并在首尾日志打印风险警告；所有脚本通过 `bash -n`，`README`、runbook、`CHANGELOG` 与 `make help` 描述一致，`git diff --name-only origin/dev...HEAD -- web/ migrations/schema.up.sql` 为空（不新增 `web/` diff，不改 `schema.up.sql`）。

## 4. 建议的下一个增量（唯一）

### 4.1 结论与交付定位

本批 5 个候选中，建议作为下一个增量立项的只有 **`NB-4`：RAG 业务终态与摄取可观测性及告警外发**（产品优先级 `BP0`）。`NB-1`、`NB-3`、`NB-5` 保持 `BP1` 进入 R1 后候选池，`NB-2` 保持 `BP2` 条件候选；它们都不与 `NB-4` 捆绑打包进同一期承诺。

- 启动与合入时点：R1 M4 准出完成后启动代码实施，从当时收敛后的最新 `origin/dev` 切 `feat/obs-rag-sli`（或按届时分支规范命名）分支提 PR。若 R1 未走成 RC tag 而是按变更流程降级为内部验证基线，须由 PMO 和 Arc 先给出收敛后的明确基线 commit，不能用仍在漂移的 `dev` 当起点。
- 交付物形态：更新后的后端二进制/镜像（新增 Prometheus 指标，不改变业务响应与排序）+ 更新后的 `docker-compose.monitoring.yml`、`deploy/monitoring/prometheus.yml`、`deploy/monitoring/alerts.yml`、Alertmanager 配置模板与渲染脚本、Grafana 看板 JSON、runbook 与 `CHANGELOG`。
- 承诺边界：本增量让故障与质量退化“看得见、告得出去”，**本身不改变检索召回排序、不改模型默认阈值、不开查询改写、不改任何 Web 页面**。因此验收不承诺“回答准确率提升 X%”，而承诺指标计数准确、告警按条件触发并送达、业务契约零回归。

### 4.2 为什么现在做

1. R1 证明了“链路能跑通”，但 RC 进入试点后最缺的是持续运行的业务质量信号。
   `[代码核实]` R1 计划的目标是把后端基线、真 PG/Redis 链路、故障恢复和发布演练做实（[round-1-iteration-plan.md](./round-1-iteration-plan.md) §0.1、§1.1），刻意不扩新功能。这些验证大部分在 CI、E2E 和 D5–D13 演练窗口内发生；候选版交到试点团队手里 7×24 运行后，不能靠 CI 绿灯知道今晚模型是不是在报错或召回是不是突然变空。R1 M4 刚结束就是试点验证 `v0.2.0-rc.1` 的起点，此时补齐业务指标和告警外发，时间衔接最紧、浪费最少。
2. 默认保守配置和“阈值未标定”披露会把运营压力推向可观测性。
   `[文档记录]` Pdm 已拍板 `Q-02` 为条件 Should、非硬门禁，并为延期写好了标准 Release Notes 披露：保持 `QUERY_REWRITE_ENABLED=false`、默认 `max_distance=0.85`、未显式设 `min_relevance` 不截断，真实模型阈值未经标定（[r1-d1-d2-pm-deliverables.md](./r1-d1-d2-pm-deliverables.md) §1.3.3）。`[代码核实]` 目前 `TODO-O-07` 所需模型 API Key 尚未注入、`Q-02` 延期风险真实存在（[round-1-remaining-todos-closeout.md](./round-1-remaining-todos-closeout.md)）。一旦用户在未标定阈值上跑真实语料，最需要观察的信号就是零命中来自哪一层、rerank 有没有悄悄降级、回答里有效引用占比多少。`NB-4` 恰好把这些信号直接量出来。
3. 现有告警存在“条件触发不到 + 触发了也发不出去”的双重断点，不是锦上添花。
   `[代码核实]` 问答在 SSE 里发 `error` 帧时 HTTP 已是 200，HTTP 5xx 告警看不到；确定性摄取失败不重试，`pending>50`/`retry>10` 也看不到；`WoodpeckerLLMErrors` 的 `stage=~"llm_.*"` 匹配不到 rerank 逻辑降级；即使某条规则真的 firing，当前编排里没有 Alertmanager、Prometheus 没配接收端、Grafana 也没配通知联系点，告警不会离开 Prometheus 页面。另外队列采集失败时 gauge 保留旧值，监控还可能给出虚假的“一切正常”。
4. 当下外部供给和人力限制对 `NB-4` 几乎没有约束。
   `NB-4` 不需要模型 API Key、不需要 GPU/Ollama 推理（测试全部用 mock/fake/本地桩触发状态码与流行为即可，只有数据库和 Redis 状态断言需要真实服务）、不需要 `Alg` 人力（当前 `Alg=0`）、不需要新增 SQL 迁移、不改 Swagger/OpenAPI 和 `web/` 生成契约文件。相比依赖真实模型语料与金标的 `NB-1`、依赖 R-01 脚本产物的 `NB-5`、依赖 B-04 契约细节改动与新路由契约的 `NB-3`，它的交付确定性最高。
5. 它是后续检索质量与改写候选的前置度量底座。
   后续做 `NB-1` 回放调参或考虑开启 `NB-2` 查询改写时，判断“改好了还是改坏了”必须看零命中率、`zero_after_rerank_filter` 比例、`reranked=false` 降级率、`query_rewrite` 超时/失败和问答六类终态占比。没有 `NB-4` 这层口径统一的业务指标，这些调优都会陷入 R1 `RK-09` 所警惕的“拿失真或单一口径指标误导参数决策”。

### 4.3 目标用户、权限与成功度量

| 角色 | 使用入口与权限边界 | 频率与决策权 |
|---|---|---|
| `sysadmin` / 运维工程师 | Grafana 看板、Prometheus Alerts、Alertmanager（默认均绑 `127.0.0.1`，远程通过 SSH 隧道或运维自己的受控反代访问）；`METRICS_ALLOW_CIDRS` 允许的来源抓取 API `/api/v1/metrics` | 日常盯盘与告警第一响应人；有权调整监控部署配置、阈值 YAML 和 Webhook 配置；本增量不改变其业务写权限 |
| `ops_viewer`（运维员工只读角色） | 通过 SSH 隧道/受控反代只读访问 Grafana 看板；已有的 `/admin/system/ops/overview` 接口保持不变 | 日常协助排查；无 `/metrics` 之外的新管理写接口开放（本增量不新增任何业务 REST 接口） |
| `tenant_admin` / 知识库运营负责人 | 阅读 Grafana 业务看板（仅聚合指标与阶段标签，不含用户提问/文档正文/密钥） | 模型换型或阈值调整前后的趋势观察；决定是否结合后续 `NB-1` 工具调整参数 |
| 后端研发 / QA | 抓取 `/api/v1/metrics`、阅读 Prometheus/Alertmanager 告警标签、查阅 runbook 的指标—代码阶段映射 | 按 `stage`、`outcome`、`code` 定位失败环节；通过告警标签快速判断是模型、检索 SQL、rerank 降级还是摄取任务失败 |

区分“度量指标”与“采集/通知动作”（避免只写埋点不写用途）：

| 指标或信号 | 观察目的（支持什么决策） | 采集/产生位置与触发时机 | 不做的事 |
|---|---|---|---|
| 阶段调用计数 `stage_calls_total` | 判断模型/检索阶段调用量、超时占比与真实故障率；区分未配置和真失败 | 实际发起一次外部模型/SQL/改写调用并到达终态时，由服务端进程内 observer 计 1 次 | 缓存命中未发起调用的不伪造调用计数；不把 label 设为原始 URL/模型名 |
| rerank 三态 `rerank_step_total` | 判断 rerank 配置覆盖率和失败降级占比，决定是否排查 rerank 服务或调整配置 | 每次检索进入逻辑精排步骤并得出结论（`applied`/`unconfigured`/`failed`）时 | 不把 `unconfigured` 计入 `failed` 分母分子 |
| 检索结果四分类 `retrieval_requests_total` | 区分“库里/阈值下根本没候选”和“有候选但被 rerank 分数截没”，指导校准 `min_similarity` 还是 `min_relevance` | 每次检索服务执行 `searchAll` 返回时计 1 次 | 不把历史回放或诊断（未来 NB-1）流量混进 `chat` 线上流量（预留调用来源参数隔离） |
| 问答六终态 `qa_terminal_total` 与耗时 | 衡量用户真正拿到带引用答案、无引用回答、零命中、残段或失败的比例 | 服务端 `ChatService` 实际完成一次生成终态决策/持久化结果时计 1 次（挂 service 内部终态点，不挂 HTTP channel 消费端） | 不因客户端断连后 channel 没被读取而漏记；不把 HTTP 200 当成功 |
| 队列/摄取窗口 gauges 与新鲜度时间戳 | 判断 Worker 是否在线、队列是否老化、任务是否大批量失败、采集器本身是否还活着 | API 进程内周期采集 goroutine（队列 15s、DB 30s）只读 Redis inspector 与 `ingest_tasks` | 保持 Worker 无 HTTP 端口；不把窗口 gauge 当累计 counter 用 `rate()` |
| 告警 Webhook 外发与配置变更审计 | 确认故障通知真正到达值班人员；指标/阈值配置变更有迹可循 | Prometheus 求值告警规则 → Alertmanager 分组去重 → POST Webhook；仓库内规则改动走 PR 审计 | 不新建 Web 告警管理后台；不在告警正文中附带提问或切片正文 |

上线后的效果观察指标（不混入功能 DoD 硬门禁，避免把不可控业务分布当代码合格标准）：

- 功能验收的硬指标见 §4.7，全部可在测试环境确定性判定。
- 部署试点后建议观察 4 周 `[假设—建议观察期]`：
  - 建立首批真实基线（当前线上基线均为 `[未知—待实测建立]`，不编造数值）：`grounded_done` / `uncited_done` / `zero_hit` 占比、`zero_raw_candidates` 与 `zero_after_rerank_filter` 分布、rerank `failed` 占比、摄取失败完成占比、问答阶段 p95 耗时。
  - 告警运行质量：测试告警 Webhook 送达成功率目标 100%；值班人员对每条真实 firing 标注“有效/误报/重复”，若同一规则周误报率超过 50%（`[目标阈值—试点初值]`），优先调整该规则阈值或 `for` 窗口，而不是调 `continue-on-error` 或静默忽略告警。

### 4.4 功能范围与非目标

**纳入本增量的四个模块**

1. 指标口径统一与新增业务指标（API 进程可抓取，保持既有 7 个指标族兼容）。
2. API 侧队列、Worker 与摄取任务采集器及新鲜度监控（保持 Worker 无 HTTP 端口；`--mode=api` 与 `--mode=all` 均采集）。
3. Prometheus 告警规则更新、`promtool test rules` 规则测试、Alertmanager 服务接入与通用 Webhook 外发、配置渲染与凭据保护。
4. Grafana 看板扩充、监控端口默认回环绑定、`README`/`CHANGELOG`/运维 runbook 更新与陌生环境复跑验收。

**非目标（明确排除）**

- 不做 OpenTelemetry 全链路 Tracing、Jaeger/Tempo 部署或 trace_id 改造（现有 `request_id` 日志排障保持不变）。
- 不做按用户/租户的 Token 成本核算、账单或配额扣费（`messages` 已有 token 字段供后续统计；本增量不新增计费口径）。
- 不改 Worker 网络模型：不给 Worker 新增业务 HTTP 端口或 Prometheus 抓取端口，也不改 `docker-compose.yml` 里 Worker `healthcheck.disable: true` 的约定（R1 `B-05`/`R-02` 已明确该预期）。
- 不做 Prometheus 联邦/高可用/远程写入长期存储集群；不承诺未经真实容量测试的生产 QPS SLA。
- 不自动修改 `min_similarity`、`min_relevance`、`QUERY_REWRITE_*` 或任何模型条目配置；告警只提示人去排查，不做自动调参。
- 不改三项已接受风险（无服务端登出、API Token 不随密码重置吊销、双管理员互管），不做前端页面改动，不新增 SQL 迁移。

### 4.5 指标字典与采集规则

整体数据流（单引擎求值，避免双份告警）：

```mermaid
flowchart LR
    subgraph API["API 进程（--mode=api 或 --mode=all）"]
        Q["问答终态观察点（service 内）"]
        R["检索与 rerank 计数点"]
        S["LLM / SQL / 改写阶段计数点"]
        C["周期只读采集器（Redis inspector 与 DB ingest_tasks）"]
        M["内存 Prometheus Registry\nGET /api/v1/metrics"]
        Q --> M
        R --> M
        S --> M
        C --> M
    end
    subgraph MW["数据与队列（仅内网）"]
        DB[("PostgreSQL ingest_tasks")]
        RD[("Redis / asynq")]
    end
    subgraph MON["Monitoring Compose（宿主机端口默认仅 127.0.0.1）"]
        P["Prometheus\n抓取与规则求值（唯一告警求值引擎）"]
        AM["Alertmanager\n分组、去重、发送 resolved"]
        G["Grafana\n只读看板（不配同名告警规则）"]
    end
    W["通用 Webhook 接收端\n（Alertmanager 标准 JSON）"]
    DB --> C
    RD --> C
    P -->|"每 15s 抓取，遵守 METRICS_ALLOW_CIDRS"| M
    P --> G
    P -->|"alerting → alertmanager:9093"| AM
    AM -->|"HTTPS POST，send_resolved=true"| W
```

**既有指标兼容规则**

保留现有 7 个指标族的名称、类型和 label 键不变（`woodpecker_http_requests_total`、`woodpecker_http_request_duration_seconds`、`woodpecker_http_in_flight`、`woodpecker_stage_duration_seconds`、`woodpecker_stage_failures_total`、`woodpecker_llm_first_token_seconds`、`woodpecker_asynq_queue_tasks`），外部已有看板不因此断图。

唯一对既有计数行为的修正：`query_rewrite` 多轮分支超时目前会被 `drain` 和 `RewriteWithContext` 记两次 `stage_failures_total{reason="timeout"}`（`query_rewrite.go:200-203` 与 `:263`），本增量去掉重复的那一次，保证一次超时只在 `stage_failures_total` 增加 1；同时 `search_rerank` 旧的 `reason="failed"` 在既有 `stage_failures_total` 里暂保留以兼容旧查询，但在 CHANGELOG 说明新代码请使用下方新的 `rerank_step_total` 和 `stage_calls_total`，逐步替代口径含混的 `stage_failures_total`。

**新增指标字典**

| 指标名 | 类型 | 标签及允许值 | 记录规则与精确定义 |
|---|---|---|---|
| `woodpecker_stage_calls_total` | Counter | `stage`：`llm_chat`、`llm_embed`、`llm_rerank`、`search_hybrid`、`query_rewrite`；`outcome`：`success`、`timeout`、`error`、`cancelled` | 每次实际调用对应阶段恰好计 1 次，四个 `outcome` 互斥。`llm_chat` 以整条流的结果为准：正常 EOF/`[DONE]` 且无错误增量记 `success`；中途上游错误（即便已产出部分文本）记 `error` 或 `timeout`；`context.Canceled` 记 `cancelled`；`context.DeadlineExceeded`/网络超时记 `timeout`。`llm_embed`/`llm_rerank` 按本次 HTTP 调用返回结果分类（非 2xx、维度错误、返回条数不符记 `error`）。`search_hybrid` 指混合检索 SQL 调用本身（返回 0 行也是 `success`，空结果由检索指标表达）。`query_rewrite` 只在真正发起模型改写调用时计数（命中本地缓存或开关关闭未调用模型不计入，指标 HELP 写明这一点，使计数直接对应 LLM 改写开销） |
| `woodpecker_rerank_step_total` | Counter | `outcome`：`applied`、`unconfigured`、`failed` | 每次检索进入逻辑 `tryRerank` 步骤计 1 次。已执行精排并返回有效分数（即使随后被 `min_relevance` 截成 0 条）记 `applied`；确未配置 rerank（解析器返回明确的未配置/未找到配置业务码）记 `unconfigured`；已配置但调用报错、分数长度不符、或读取配置发生 DB/系统异常（非未配置业务码）记 `failed`。线上检索结果仍按原逻辑回退 RRF，行为不变，仅新指标把“未配置”和“配置读取故障”区分开 |
| `woodpecker_retrieval_requests_total` | Counter | `source`：`search_page`、`chat`；`result`：`nonzero`、`zero_raw_candidates`、`zero_after_rerank_filter`、`error` | 每次 `searchAll` 调用返回时计 1 次，四个 `result` 互斥，总和等于检索请求次数。`nonzero`：过滤后最终 `items > 0`；`zero_raw_candidates`：`HybridSearch` 正常返回 0 行；`zero_after_rerank_filter`：原始候选 `>0` 但最终 `items == 0`（由 `min_relevance` 截空）；`error`：查询向量化失败或混合检索 SQL 报错导致 `searchAll` 返回 error（具体原因看对应 `stage_calls_total`）。`source` 由调用入口显式传入，不用调用栈猜测 |
| `woodpecker_qa_terminal_total` | Counter | `operation`：`ask`、`regenerate`、`continue`；`outcome`：`grounded_done`、`uncited_done`、`zero_hit`、`partial`、`failed`、`cancelled`；`code`：白名单（见下） | 仅统计进入生成执行流程的请求（前置参数 422、权限 403/404、进入生成前 HTTP 429 由既有 `http_requests_total` 统计，不混入本指标分母）。每次执行按下面的持久化与终态优先规则恰好计 1 次。`qa_terminal_total` 总序列数不超过 60 |
| `woodpecker_qa_terminal_duration_seconds` | Histogram | `operation` 同上；`outcome` 同上述 6 值 | 每次记录 `qa_terminal_total` 时同步观察一次耗时：起点为进入生成执行处理，终点为服务端完成本次终态处理（含断连后按现有 `WithoutCancel` 收尾完成写库的时刻，而不是只看客户端 socket 关闭时刻）。桶建议 `{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120, 300}` |
| `woodpecker_qa_citation_retry_total` | Counter | 无 | 服务端每次因引用越界触发自动重试（产生 `reset` 语义的那个决策点）计 1 次；按当前 `chatMaxAttempts=2` 每次请求最多 +1。挂内部决策点，不依赖客户端是否读到 `reset` 帧 |
| `woodpecker_queue_metrics_last_success_timestamp_seconds` | Gauge | 无 | 初始化为 `0`。每次 Redis `GetQueueInfo` 与同周期读取成功完成后设为当前 Unix 时间戳；采集失败不更新。初始为 0 配合 `for: 1m` 可让“启动后一直采不到”在启动 1 分钟后报警，而正常 15 秒首轮采集成功会自动撤销 pending |
| `woodpecker_workers_online` | Gauge | 无 | 最近一次队列采集成功时 asynq inspector `Servers()` 返回的活跃 server 数（多 worker 副本的真实在线数；查询失败不刷新） |
| `woodpecker_ingest_metrics_last_success_timestamp_seconds` | Gauge | 无 | 初始化为 `0`。API 侧 DB 摄取采集器（每 30s 一轮，单次查询超时 3s）成功完成一轮全部 DB 聚合查询后设为当前 Unix 时间戳；任一步失败则本轮不更新 DB gauges 与该时间戳 |
| `woodpecker_ingest_backlog_age_seconds` | Gauge | 无 | 当前 `status = queued` 任务中最早的 `COALESCE(queued_at, created_at)` 距采集时刻的秒数；当前无 `queued` 任务时为 `0` |
| `woodpecker_ingest_finished_tasks_window` | Gauge | `window`：固定 `"15m"`；`result`：`success`、`failed` | `ingest_tasks` 中 `status` 对应 `success`/`failed` 且 `finished_at` 落在 `[采集时刻 - 15m, 采集时刻]` 内的行数。HELP 与 runbook 明确写明这是“窗口内当前完成结果快照 gauge，重试后状态改变会移动桶，**禁止对其使用 `rate()`**”，多 API 副本各自查询共享 DB 得到相同数值，不会重复累加 |
| `woodpecker_ingest_stale_running_tasks` | Gauge | 无 | 当前 `status = running` 且 `COALESCE(heartbeat_at, started_at, created_at) < now - WORKER_ZOMBIE_TIMEOUT_MINUTES` 的任务数，用于发现僵尸清扫延迟或卡死未被回收的任务 |

`qa_terminal_total` 的互斥归类优先级与 `code` 映射规则（验收直接按此表写断言）：

| 优先级（先匹配先得） | `outcome` | 判定条件 | 允许的 `code` 值 |
|---|---|---|---|
| 1 | `zero_hit` | 进入检索零命中固定文案分支且该固定回复成功持久化 | `ZERO_HIT` |
| 2 | `grounded_done` | 非零命中模型生成、成功以正常完成态持久化（`interrupted=false` 且通知 `done` 路径）且 `len(有效引用) >= 1` | `OK` |
| 3 | `uncited_done` | 非零命中模型生成、成功以正常完成态持久化且 `len(有效引用) == 0`（模型未写 `[n]` 或自述依据不足均在此桶） | `NO_CITATION` |
| 4 | `partial` | 未满足上述成功桶，但非空 partial 已成功提交（`applied=true`） | `CLIENT_CANCEL`（ctx 取消导致）、`LLM_001`、`LLM_002`、`TIMEOUT`、`INTERNAL` 白名单内映射值 |
| 5 | `cancelled` | 未满足 1–4（没有成功保存 done 或 partial），主因是客户端请求 `context.Canceled` | `CLIENT_CANCEL` |
| 6 | `failed` | 其余全部进入执行后未成功的分支：模型解析失败、检索失败、首 token 前失败、空流、二次越界按 R1 `B-04` 规则拒绝、保存失败或代际 fencing 拒绝、ctx deadline 超时等 | `LLM_001`、`LLM_002`、`MODEL_001`、`RETRIEVAL_001`、`INTERNAL`、`TIMEOUT`、R1 `B-04` 引用错误码、未识别值统一 `OTHER` |

实现位置的安全约束（防止踩现有 channel 竞态）：

- `[代码核实]` 现有 `ChatService` 的事件 channel 缓冲为 16，断连后 `emit` 在 `ch <- e` 与 `<-ctx.Done()` 间随机选择，且 handler `writeSSE` 在收到第一个 `done/error` 或 `ctx.Done()` 后就退出（[d2-sse-citation-current-state.md](./d2-sse-citation-current-state.md) §1.1 与 §5.1-3）。因此埋点禁止挂在 HTTP handler 读取 `events` channel 的位置，必须挂在 service 内部执行分支与 `persist` 返回的单一出口观察点上，保证：每次进入执行恰好调用一次 `ObserveTerminal`，客户端断开与否都不会造成双计或漏计。
- `code` 标签只接受上表白名单常量（R1 `B-04` 若新增引用错误码常量，实施时把该常量精确加入白名单并补测试），绝不把 `err.Error()` 原文或动态模型返回文本放进 label。

**标签基数与安全约束**

- 禁止出现的 label 键：`kb_id`、`user_id`、`conversation_id`、`message_id`、`document_id`、`chunk_id`、`model_name`、`username` 以及任何查询/答案/错误原文。`stage`、`outcome`、`result`、`code`、`operation` 均只能取上述枚举值。
- 全场景跑完后 `/api/v1/metrics` 抓取文本中，本增量新增指标的时间序列总数必须 `< 400`（含 histogram 的 `_bucket` 序列），且每条新增序列的 label 集合都属于本文声明的键。
- `RunQueueMetrics` 采集器在纯 `--mode=worker` 进程里产生的 Prometheus 数据无人抓取，保留启动无害但允许顺手改为只在 `api`/`all` 模式启动以减少每个 Worker 每 15s 重复查 Redis 的开销；无论是否改这一行，API 进程抓到的值都必须准确。所有周期采集 goroutine 跟随进程 `ctx` 取消退出，单次 DB 查询超时 ≤3s，不在请求热路径上执行采集 SQL。

### 4.6 告警规则、通知链路与默认网络边界

#### 告警规则总表（共 11 条）

以下阈值为 `[试点初值—可在 YAML 中调整，尚未经真实业务标定]`，与 R1 `Q-02` 阈值诚实披露原则一致：验收验证的是规则表达式和链路的触发正确性，不宣称 0.2、0.5 等比例在所有业务规模下都是最优阈值。

| 告警名 | 告警含义与触发条件（人话） | `severity` | `for` | 与旧规则关系 |
|---|---|---|---|---|
| `WoodpeckerAPITargetDown` | Prometheus 抓不到 API 指标目标 | `critical` | `1m` | 新增 |
| `WoodpeckerQueueMetricsStale` | 队列采集器超过 60s 没有成功读取 Redis（旧 gauge 已过期） | `warning` | `1m` | 新增 |
| `WoodpeckerIngestMetricsStale` | 摄取 DB 采集器超过 90s 没有完成一轮成功聚合（周期 30s） | `warning` | `2m` | 新增 |
| `WoodpeckerIngestQueueBacklog` | 队列 `pending > 50` 或业务 `queued` 最老任务已等超过 600s | `warning` | `10m` | 保留原名并增强条件 |
| `WoodpeckerIngestFailureBurst` | 近 15 分钟完成且当前为 `failed` 的任务 ≥3，且占（`failed+success`）比例 >50%（能抓确定性失败零重试场景） | `warning` | `5m` | 替代旧 `WoodpeckerIngestRetriesPiling`（旧 `retry` gauge 保留在看板） |
| `WoodpeckerIngestTasksStuck` | 已有超过僵尸超时时长仍未被回收的 `running` 任务 | `warning` | `10m` | 新增 |
| `WoodpeckerLLMStageFailureRatio` | `llm_chat` 或 `llm_embed` 在 10 分钟内错误+超时占比 >20% 且调用量 ≥20 次（只看真实发起的调用，不含未配置） | `warning` | `10m` | 替代旧 `WoodpeckerLLMErrors`（旧规则是绝对速率且漏掉降级、不看分母） |
| `WoodpeckerRerankDegraded` | 已配置 rerank 时，`failed` 占（`applied+failed`）比例 >20% 且样本 ≥10 次，提示正在静默回退 RRF | `warning` | `10m` | 新增（覆盖原有盲区） |
| `WoodpeckerQABusinessFailure` | 非取消的问答终态中 `failed` 占比 >20% 且终态数 ≥20，捕捉 HTTP 200 SSE 内的业务失败 | `warning` | `5m` | 新增（覆盖原有盲区） |
| `WoodpeckerRetrievalZeroHitSpike` | 非错误检索中零命中（原始候选 0 + 被 rerank 截空）占比 >50% 且检索数 ≥20 | `warning` | `15m` | 新增（试点调阈值核心信号） |
| `WoodpeckerHTTP5xx` | HTTP 5xx 占全部 HTTP 请求比例 >2% 且请求量 ≥10，分母加下限防零流量除零/单请求误报 | `critical` | `5m` | 保留原名并加 `clamp_min` 与最小请求量保护 |

以上 11 条规则的完整 `alerts.yml` 建议正文如下（作为产品口径评审基准，工程 PR 按此落盘后用 `promtool` 校验）：

```yaml
groups:
  - name: woodpecker
    rules:
      - alert: WoodpeckerAPITargetDown
        expr: up{job="woodpecker"} == 0
        for: 1m
        labels:
          severity: critical
        annotations:
          summary: "Woodpecker API 指标抓取目标不可用"
          description: "Prometheus 连续抓取 woodpecker job 失败，检查 API 进程、容器网络与 METRICS_ALLOW_CIDRS。"

      - alert: WoodpeckerQueueMetricsStale
        expr: time() - woodpecker_queue_metrics_last_success_timestamp_seconds > 60
        for: 1m
        labels:
          severity: warning
        annotations:
          summary: "队列指标采集超时未更新"
          description: "队列深度 gauge 超过 60 秒未刷新，检查 Redis 连通与采集器状态，勿把当前展示值当成实时积压。"

      - alert: WoodpeckerIngestMetricsStale
        expr: time() - woodpecker_ingest_metrics_last_success_timestamp_seconds > 90
        for: 2m
        labels:
          severity: warning
        annotations:
          summary: "摄取任务指标采集超时未更新"
          description: "摄取窗口指标超过 90 秒未刷新，检查数据库查询超时与采集器运行状态。"

      - alert: WoodpeckerIngestQueueBacklog
        expr: max(woodpecker_asynq_queue_tasks{state="pending"}) > 50 or max(woodpecker_ingest_backlog_age_seconds) > 600
        for: 10m
        labels:
          severity: warning
        annotations:
          summary: "摄取队列积压或任务长时间排队"
          description: "pending 超过 50 持续 10 分钟，或最老排队任务超过 600 秒，检查 Worker 在线数与 embedding 配额。"

      - alert: WoodpeckerIngestFailureBurst
        expr: ((sum(woodpecker_ingest_finished_tasks_window{window="15m",result="failed"}) / clamp_min(sum(woodpecker_ingest_finished_tasks_window{window="15m",result=~"failed|success"}), 1)) > 0.5) and (sum(woodpecker_ingest_finished_tasks_window{window="15m",result="failed"}) >= 3)
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "摄取任务近期失败占比突增"
          description: "近 15 分钟完成且当前失败的摄取任务不少于 3 个且占比过半，检查认证、仓库超限、出站拒绝与模型向量化错误。"

      - alert: WoodpeckerIngestTasksStuck
        expr: woodpecker_ingest_stale_running_tasks > 0
        for: 10m
        labels:
          severity: warning
        annotations:
          summary: "存在超时的运行中摄取任务未被回收"
          description: "running 任务心跳时间已超僵尸阈值且持续 10 分钟未被清扫，检查 Worker 心跳与僵尸清扫器。"

      - alert: WoodpeckerLLMStageFailureRatio
        expr: ((sum by (stage) (rate(woodpecker_stage_calls_total{stage=~"llm_chat|llm_embed",outcome=~"error|timeout"}[10m])) / on(stage) clamp_min(sum by (stage) (rate(woodpecker_stage_calls_total{stage=~"llm_chat|llm_embed"}[10m])), 0.001)) > 0.2) and on(stage) (sum by (stage) (increase(woodpecker_stage_calls_total{stage=~"llm_chat|llm_embed"}[10m])) >= 20)
        for: 10m
        labels:
          severity: warning
        annotations:
          summary: "模型调用错误与超时占比超过 20%"
          description: "llm_chat 或 llm_embed 阶段近 10 分钟错误加超时比例超过 20% 且调用量达标，检查供应商状态、限流与密钥。"

      - alert: WoodpeckerRerankDegraded
        expr: ((sum(rate(woodpecker_rerank_step_total{outcome="failed"}[10m])) / clamp_min(sum(rate(woodpecker_rerank_step_total{outcome=~"applied|failed"}[10m])), 0.001)) > 0.2) and (sum(increase(woodpecker_rerank_step_total{outcome=~"applied|failed"}[10m])) >= 10)
        for: 10m
        labels:
          severity: warning
        annotations:
          summary: "Rerank 失败降级比例超过 20%"
          description: "已配置 rerank 的检索中超过 20% 降级回 RRF 序，回答引用质量可能下降；未配置 rerank 不计入本告警。"

      - alert: WoodpeckerQABusinessFailure
        expr: ((sum(rate(woodpecker_qa_terminal_total{outcome="failed"}[10m])) / clamp_min(sum(rate(woodpecker_qa_terminal_total{outcome!="cancelled"}[10m])), 0.001)) > 0.2) and (sum(increase(woodpecker_qa_terminal_total{outcome!="cancelled"}[10m])) >= 20)
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "问答业务失败比例超过 20%"
          description: "排除客户端主动取消后的问答终态中失败比例超过 20%（含 HTTP 200 SSE 内的 error 终态），结合 code 标签排查。"

      - alert: WoodpeckerRetrievalZeroHitSpike
        expr: ((sum(rate(woodpecker_retrieval_requests_total{result=~"zero_raw_candidates|zero_after_rerank_filter"}[30m])) / clamp_min(sum(rate(woodpecker_retrieval_requests_total{result!="error"}[30m])), 0.001)) > 0.5) and (sum(increase(woodpecker_retrieval_requests_total{result!="error"}[30m])) >= 20)
        for: 15m
        labels:
          severity: warning
        annotations:
          summary: "检索零命中率超过 50%"
          description: "非错误检索中零命中超过一半并持续 15 分钟，查看检索结果分布区分原始候选为零还是被 rerank 阈值截空。"

      - alert: WoodpeckerHTTP5xx
        expr: ((sum(rate(woodpecker_http_requests_total{status=~"5.."}[5m])) / clamp_min(sum(rate(woodpecker_http_requests_total[5m])), 0.001)) > 0.02) and (sum(increase(woodpecker_http_requests_total[5m])) >= 10)
        for: 5m
        labels:
          severity: critical
        annotations:
          summary: "HTTP 5xx 比例超过 2%"
          description: "5xx 比例超过 2% 且 5 分钟内请求量不少于 10，检查 API 日志与依赖服务；SSE 内业务错误另看问答业务失败告警。"
```

#### 告警求值与外发架构（避免双发和配置陷阱）

- 唯一求值引擎是 Prometheus：保留 `deploy/monitoring/alerts.yml` 通过 `prometheus.yml` 的 `rule_files` 加载（与现状一致，可用 `promtool test rules` 直接测试）；**不**在 Grafana provisioning 中创建同名 Grafana managed alert rules。Grafana 只负责看板展示和跳转链接，避免 Prometheus 和 Grafana 各算一遍、同一故障发两遍。
- 新增 Alertmanager 服务：在 `docker-compose.monitoring.yml` 增加 `alertmanager` 服务，建议固定 `prom/alertmanager:v0.27.0`（实施时记录并使用镜像 digest，遵循 R1 `B-03` 镜像可追溯原则），持久化数据卷保存通知日志/静默状态，配置挂载为只读。
- `prometheus.yml` 增加 `alerting` 指向 `alertmanager:9093`（compose 内网地址），`rule_files` 继续指向 `/etc/prometheus/alerts.yml`。Prometheus 的告警表达统一收敛为 Alertmanager 单一接收方，配置前检查仓库确认没有其它隐藏接收器配置。
- Webhook 消息格式与接收端要求：Alertmanager 标准 `webhook_configs`（显式配置 `send_resolved: true`），发送的 JSON 顶层含 `status`（`"firing"` 或 `"resolved"`）和 `alerts` 数组，每个元素含 `labels`（至少含非空 `alertname` 与 `severity`）。默认分组配置 `group_by: ['alertname', 'severity']`、`group_wait: 30s`、`group_interval: 1m`、`repeat_interval: 4h`。
  - **重要集成边界**：本增量直接支持的是接收 Alertmanager 标准 JSON 的 HTTPS 接收端（例如团队已有运维告警网关、Alertmanager webhook adapter 或自建接收服务）。飞书/钉钉/企业微信群机器人的自定义机器人 Webhook 期望的是各自平台定义的 `msg_type`/`text` 报文，**不会把裸 Alertmanager JSON 渲染成可读群消息**。若团队要求直发这类群机器人且没有现成网关，需要在立项前拍板是否增加一个协议适配转发器（预计另加约 `Be/Ops 1.5–2.0` 人日与对应适配测试），这属于 §5 立项前必须确认的输入，不在本文默认 12.2 人日内暗含。
- 凭据渲染与不入库规则：Alertmanager 原生 YAML 不依赖未验证的 env 展开参数，改用仓库内 Python 3 标准库脚本 `scripts/deploy/render_alertmanager_config.py` 生成运行配置：
  - 输入来自环境变量：`ALERT_WEBHOOK_URL`（必填，除非显式设 `ALERT_WEBHOOK_DISABLED=1`）、可选 `ALERT_WEBHOOK_BEARER_TOKEN`、可选 `ALERT_WEBHOOK_TIMEOUT`（默认 `10s`）。
  - 当 `ALERT_WEBHOOK_URL` 为空且 `ALERT_WEBHOOK_DISABLED` 不等于 `1` 时，渲染脚本以非零退出并打印中文指引（如何配置 Webhook，或如何显式确认仅本机查看不外发）；`make monitoring-up` 在调用 `docker compose` 前先运行该脚本，因此缺配置不会拉起一个“看起来在跑但永远发不出告警”的栈。
  - 若设置 `ALERT_WEBHOOK_BEARER_TOKEN`，脚本把 token 写入单独的 `token` 文件（`0600`），Alertmanager YAML 通过 `http_config.authorization.credentials_file` 引用该文件，**不把 token 明文写进 YAML**（防止 Alertmanager `/api/v2/status` 的 `config.original` 回显 token）。`ALERT_WEBHOOK_URL` 本身可能含接收端密钥路径，因此 Alertmanager 的宿主机端口也必须默认只绑回环。
  - 生成目录固定为仓库下 `.runtime/monitoring/`（目录 `0700`、渲染出的 YAML 与 token 文件 `0600`），在根 `.gitignore` 中新增 `/.runtime/` 忽略规则；渲染脚本单元测试覆盖正常渲染、缺 URL 拒绝、显式禁用放行、特殊字符 URL/Token 正确序列化（不破坏 YAML 引号）、文件权限和 `git check-ignore` 命中。同时提供一份不含任何真实地址的脱敏示例配置供未用 Makefile 启动 compose 的高级用户参考。
- 默认端口绑定收紧（**BREAKING 升级注意**）：`docker-compose.monitoring.yml` 三个宿主机映射改为显式 IP 前缀形式：
  - `"${PROMETHEUS_BIND:-127.0.0.1}:${PROMETHEUS_PORT:-9090}:9090"`
  - `"${GRAFANA_BIND:-127.0.0.1}:${GRAFANA_PORT:-3000}:3000"`
  - `"${ALERTMANAGER_BIND:-127.0.0.1}:${ALERTMANAGER_PORT:-9093}:9093"`（也可选择不映射宿主机端口，本规格默认绑回环方便 SSH 隧道排查）
  - 保持 `GRAFANA_ADMIN_PASSWORD` 必填且渲染/启动前检查不得为 `CHANGE_ME` 等占位值。需要从其他机器直接访问的用户必须显式设置 `*_BIND`（升级文档给出警告和前置防火墙/反代要求）或优先用 `ssh -L 3000:127.0.0.1:3000 -L 9090:127.0.0.1:9090 user@host`。此项默认绑定变更必须在 `CHANGELOG.md` 标 **BREAKING**，并同步进 R-02 升级文档（若已合入）。
- `METRICS_ALLOW_CIDRS` 与 nginx 安全边界不动：不修改后端 `METRICS_ALLOW_CIDRS` 的默认值与鉴权逻辑，不改 nginx 对 `/api/v1/metrics` 返回 404 的模板（这两项是 R1 `B-07` 安全测试对象）。Prometheus 通过 compose 内网抓取 `api:8080` 时，若部署配置了 `METRICS_ALLOW_CIDRS`，runbook 与 compose 注释明确指引把 compose 内网网段（或 Prometheus 固定出口地址所在最小网段）加入白名单，并用测试证明白名单配置下抓取成功、非白名单来源仍被拒。

#### Grafana 看板更新要求

保留现有 5 个面板（核对现有表达式无语法错误），新增至少 7 个面板使总面板数 ≥12：

1. 问答六终态速率与占比（按 `outcome` 分组，能看出 `grounded_done`、`uncited_done`、`zero_hit`、`partial`、`failed`、`cancelled` 各自走势）。
2. 问答失败与部分答案的 `code` 分布（按 `code` 分组）。
3. 检索结果四分类比例与绝对速率（特别把 `zero_raw_candidates` 和 `zero_after_rerank_filter` 并排展示，运营一眼区分该调向量阈值还是 rerank 阈值）。
4. Rerank 执行三态占比（`applied` / `unconfigured` / `failed`）。
5. 摄取近 15 分钟完成结果（`success` vs `failed` 窗口 gauge）与最老排队时长 `woodpecker_ingest_backlog_age_seconds`。
6. 在线 Worker 数与队列积压（`woodpecker_workers_online` 与 `woodpecker_asynq_queue_tasks` 按 `state` 分组），并标注“队列/摄取指标最后成功采集距今秒数”单值面板（`time() - last_success_timestamp_seconds`）。
7. 各阶段调用成功率与 p50/p95 耗时（成功率用 `stage_calls_total{outcome="success"}` 占比；耗时用既有 `stage_duration_seconds_bucket` 并写明部分阶段只记录成功完成耗时的口径差异，避免把口径不一的分位数当严格 SLA）。

### 4.7 验收标准（Go/No-Go 门禁）

以下 14 条全部通过才允许宣布 `NB-4` 达到合入准出。除标注为夜间/发版前一次性完整演练的 `AC-10` 外，其余每条在 PR CI 或可重复的一键隔离测试脚本中执行。所有 Docker 测试必须使用匹配 `^wp-r1-obs-[a-z0-9-]+$` 的独立 `COMPOSE_PROJECT_NAME`（遵循团队既有测试命名安全习惯；若 R1 的隔离规范已更新为正式命名，则遵循届时最新规范），测试结束清理自建容器、卷、网络与临时密钥文件，绝不操作默认 `woodpecker` 项目或未带本测试 project label 的容器。

#### AC-01 范围、契约与零迁移边界

- 命令检查：`git diff --name-only origin/dev...HEAD -- web/ migrations/ docs/docs.go` 输出为空（实施时若目标分支名或基线变化，按 PR merge-base 等价核验 `web/`、`migrations/` 目录、`docs/docs.go` 和 `internal/testdb/schema_sqlite.sql` 零改动）。
- 使用仓库固定版本 `swag@v1.16.6` 执行 `swag init -g cmd/server/main.go -o docs --parseInternal` 后 `git diff --exit-code -- docs/docs.go` 为 0，确认新增指标调用没有污染任何 handler 的 Swagger 注解。
- 回归 R1 已合入的 SSE 黑盒用例（`tests/apie2e` 中的正常引用、零命中、越界重试、断开/中断相关用例）100% 通过；同一个固定输入脚本在合入前后跑出的 SSE 事件类型序列、落库正文与引用行完全一致（新指标只旁路计数，不往 `delta`/`citations`/`error` JSON 里加字段、不改字节）。

#### AC-02 既有指标兼容与测试跨轮隔离

- 抓取 `/api/v1/metrics` 文本，断言 §4.5 列出的 7 个既有指标族名称全部存在且各自 label 键集合与合入前一致。
- 执行 `go test -count=2 ./internal/metrics ./internal/service` 和 `go test -race -count=1 ./internal/metrics` 退出码均为 0。所有新增指标单测使用独立 `prometheus.Registry` 或测试前后隔离/前后增量断言（吸取 `DEF-E02-01` 全局 Counter 跨轮累加教训），`-count=2` 不依赖上一轮残留状态、无 `t.Skip`、CI 无自动 retry。

#### AC-03 阶段调用每次计一次与超时去重

用可控 fake/stub provider 和 DB stub 分别执行以下场景，读取 `stage_calls_total` 前后差值断言：

- `llm_chat`：正常两段流 + `[DONE]` 结束计 `success` +1；`CreateChatCompletionStream` 建流返回 500 计 `error` +1；先输出非空 delta 再返回错误计 `error` +1；首 token 前超过 ctx deadline 计 `timeout` +1；上游流中途 ctx 被手动取消（非 deadline）计 `cancelled` +1。每个场景四个 outcome 的总增量恰为 1，其余三个增量均为 0。
- `llm_embed` 与 `llm_rerank`：正常返回计 `success` +1；HTTP 500、返回条数不符或向量维度不符计 `error` +1；网络超时计 `timeout` +1，每次调用同样总和恰为 1。
- `query_rewrite`：命中本地缓存的请求调用次数增量为 0（未发起模型调用）；缓存未命中正常改写计 `success` +1；单句 `Rewrite` 超时与多轮 `RewriteWithContext` 超时各只使 `stage_calls_total{stage="query_rewrite", outcome="timeout"}` **增加恰好 1**，且 `stage_failures_total{stage="query_rewrite", reason="timeout"}` 也**只增加恰好 1**（直接回归验证 `query_rewrite.go:200-203` 与 `:263` 双计缺陷已消除）。
- `search_hybrid`：SQL 正常返回非空、正常返回 0 行各计 `success` +1（不混淆“查询成功”与“有命中”），SQL 报错计 `error` +1。

#### AC-04 问答六终态互斥、代码白名单与断连不漏记

在真 PG17 + Redis 或 R1 CI `api-e2e` 同等级环境中运行以下场景（每个场景在独立测试用户/干净基线下读取指标前后增量）：

- `grounded_done`（`code="OK"`）：模型输出含有效 `[1]` 且引用存在，`done` 落库。
- `uncited_done`（`code="NO_CITATION"`）：检索有命中，但模型只输出不带 `[n]` 的普通文本并正常 `done`。
- `zero_hit`（`code="ZERO_HIT"`）：空知识库或超严 `min_similarity` 使检索零命中，收到固定文案 `done`，上游 chat 模型计数增量为 0（`zero_hit` 计数 +1，且本请求不使 `llm_chat` 的 `stage_calls_total` 增加）。
- `partial`：已输出非空 delta 后注入 `midstream-error`（或客户端收到非空 delta 后主动 close socket），服务端按现有规则完成 partial 写库后计 `partial` +1；上游错误导致时 `code="LLM_001"`，客户端取消导致时 `code="CLIENT_CANCEL"`。
- `failed`：首 token 前 chat 建流 500 计 `failed`/`code="LLM_001"`；检索 SQL 注入失败计 `failed`/`code="RETRIEVAL_001"`；空流计 `failed`/`code="LLM_002"`；二次越界按 R1 `B-04` 最终签署规则断言（若方案 A 拒绝坏答案则计 `failed` 且对应白名单引用错误码、绝不记 `grounded_done`；若方案 B 清洗后落库则按其最终 `done` 与有效引用归类并记录清洗测试说明）。
- `cancelled`（`code="CLIENT_CANCEL"`）：首 token 前客户端主动取消且没有任何 partial 落库，计 `cancelled` +1，即使客户端 socket 已关闭、服务端无人读取 channel 也不漏计。
- 对以上每个场景断言 `woodpecker_qa_terminal_total` 所有标签组合的**总增量恰好等于 1**，其他 outcome 增量为 0；同时 `woodpecker_qa_terminal_duration_seconds_count` 对应 `outcome` 增量也为 1。最终 scrape 中 `qa_terminal_total` 的所有 `code` label 值全部属于 §4.5 白名单（构造一个返回非标准错误的注入点，验证落入 `code="OTHER"` 而不是把原始错误文本写进 label），全部时间序列组合数 `<= 60`。

#### AC-05 检索四结果与 rerank 三态正交准确

通过真实阈值参数与可控 rerank fake/HTTP 桩构造固定次数的独立请求：

- 检索 `result` 四桶：正常非空（`nonzero`）、向量与关键词原始候选即为 0（`zero_raw_candidates`）、原始候选 >0 但把 `min_relevance` 临时设为高于最高分使 `items` 变空（`zero_after_rerank_filter`）、检索 SQL 或查询向量调用注入失败（`error`）各执行 3 次。断言对应 `(source, result)` 增量各为 3，四桶总增量为 12，无交叉漏计；分别用 `search_page`（`/kbs/:kb/search`）和 `chat`（问答入口）验证 `source` 标签正确。
- rerank `outcome` 三桶：正常 rerank 并改变顺序（`applied`）、未配置 rerank 返回 `Reranked=false`（`unconfigured`）、rerank 返回 HTTP 500 或超时使结果回退 RRF 且 `Reranked=false`（`failed`）各执行 3 次，断言三个计数各 +3；另构造 resolver 返回 DB 系统异常而非“未配置”错误的单测场景，断言计入 `failed` 而不计入 `unconfigured`（线上结果仍按现有回退行为返回，不改业务逻辑）。`unconfigured` 的增量绝不计入 `WoodpeckerRerankDegraded` 公式的分母或分子（由 AC-09 的 PromQL 测试同步覆盖）。

#### AC-06 标签基数预算与零敏感信息泄露

- 在 AC-03 至 AC-05 的全部场景以及带特殊字符的长中文查询、包含假密钥形态（如 `sk-r1-obs-sentinel-<uuid>`）的查询跑完后，抓取完整 `/api/v1/metrics` 文本并用 Prometheus 解析器（或 `promtool` 解析能力）确认格式合法。
- 统计本增量新增指标名前缀对应的全部时间序列（含 `_bucket`、`_count`、`_sum`）总数 `< 400`。
- 解析所有新增指标的 label 键集合，除 §4.5 表格明确列出的键外不得有其他键；检查所有 label 值均在声明枚举内，不含测试问题原文片段、测试用户名、任何 `sk-r1-obs-sentinel-` 哨兵值。
- 用同一哨兵字符串作为 `ALERT_WEBHOOK_BEARER_TOKEN` 和模拟模型 API Key 执行后续测试，最终 grep 渲染后挂载目录之外的 Git 跟踪文件、stdout/stderr、Grafana/Prometheus/Alertmanager 容器日志、测试 HTML/JSON artifact，哨兵出现次数必须为 0（`credentials_file` 内部文件本身受 `0600` 保护且不入 Git）。

#### AC-07 单进程与拆分多副本拓扑下指标可抓取且不重复

在隔离 Docker L2 环境中分别拉起两套独立测试拓扑（均使用独立 `_test` 数据库与独立 Redis DB/实例）：

- 拓扑 A：`--mode=all` 单容器，Prometheus 配置为默认 `docker-compose.monitoring.yml` 抓取路径。
- 拓扑 B：1 个 `--mode=api` 容器 + 2 个 `--mode=worker` 容器（`WORKER_ID` 留空各自取容器 hostname，`WORKER_REPLICAS=2`），Prometheus 挂载与正式一致的 `prometheus.yml` 抓取配置。
- 两套拓扑均断言：
  - Worker 容器 `docker inspect` 的宿主机端口映射（`HostConfig.PortBindings` 与对外发布的端口）为空，未新增任何 Worker HTTP 监听端口。
  - Prometheus `/api/v1/targets` 中 `woodpecker` job 的 target 状态为 `up`，能查到 `woodpecker_asynq_queue_tasks`（五个 `state` 值在制造对应队列状态后与 asynq inspector 真值误差为 0 或相等）、`woodpecker_workers_online`（拓扑 B 在心跳注册完成后等于 `2`，拓扑 A 按实际 mode 对应 server 注册数）。
  - 在专用测试 DB 直接写入/更新可控 `ingest_tasks` 夹具（使 5 条任务 `status=success` 且 `finished_at=now()`、4 条 `status=failed` 且 `finished_at=now()`、1 条 `status=running` 且 `heartbeat_at` 早于当前时间超过配置僵尸阈值、2 条 `status=queued` 其中一条 `queued_at` 为 20 分钟前），等待 ≤2 个采集周期（≤60s）后抓取指标：`woodpecker_ingest_finished_tasks_window{result="success"}` = `5`、`result="failed"` = `4`、`woodpecker_ingest_stale_running_tasks` >= `1`（精确等于夹具中满足条件的行数）、`woodpecker_ingest_backlog_age_seconds` 在 1200 秒附近的合理误差窗内（误差 ≤90s）。
  - 拓扑 B 中上述队列 gauge 数值与 Redis inspector 直接读数一致，不因存在 2 个 Worker 而变成 2 倍；两个不同 API 副本查询 DB 得到的窗口 gauge 数值一致（不重复累加）。

#### AC-08 采集器故障新鲜度与故障恢复

- 单测/集成测试注入 Redis inspector 读取失败或临时阻断测试 Redis 网络 120 秒：
  - 失败期间 `woodpecker_queue_metrics_last_success_timestamp_seconds` 保持失败前最后一次成功的时间戳不变（断言数值严格相等，不随时间前进）；队列 gauges 不被伪造成 0。
  - 原始 `alerts.yml` 中 `WoodpeckerQueueMetricsStale` 在超过阈值和 `for` 后进入 `firing`（由 AC-10 真实链路通知验证）。
  - 恢复 Redis 连通后，下一次成功采集（≤15s 加采集周期余量）使时间戳更新到接近当前时间，随后 Prometheus 该规则表达式变为非激活。
- 同样对 DB 采集器注入 100 秒查询失败，验证 `woodpecker_ingest_metrics_last_success_timestamp_seconds` 停滞、`WoodpeckerIngestMetricsStale` 触发、DB 恢复后自动恢复。

#### AC-09 11 条告警规则的 `promtool` 正反边界单元测试

- 新增 `deploy/monitoring/alerts_test.yml`（或 `tests` 下对应规则测试文件），使用与监控 compose 完全相同 tag/digest 的 Prometheus 镜像中的 `promtool` 运行（示例命令：`docker run --rm --entrypoint promtool -v "$PWD/deploy/monitoring:/mnt:ro" prom/prometheus:v2.55.1 check rules /mnt/alerts.yml` 与 `... test rules /mnt/alerts_test.yml`，挂载路径按实际参数顺序写对）。
- 11 条规则**每条**在测试文件中至少覆盖 3 个测试块或断言点：
  1. 条件在阈值内（如比例恰好等于阈值 `0.2`、`0.5`、`0.02`，计数恰好等于下限 `20` 减一 `19` 等边界）：在 `for` 之后仍不 firing。
  2. 条件越过阈值但持续时间小于 `for`（例如 `for:10m` 的规则只持续 9m）：不 firing。
  3. 条件越过阈值且持续时间达到或略超 `for`：进入 `firing` 且 `alertname` 正确、`severity` label 与 §4.6 表完全一致、`summary` 和 `description` 非空。
- 额外专项边界用例必须通过：
  - `WoodpeckerRerankDegraded`：只有大量 `unconfigured` 而 `failed=0` 时不 firing；`failed` 占比 30% 但样本总数只有 5 次（`<10`）时不 firing；样本 20 次且 `failed=6`（30%）满 `for` 时 firing。
  - `WoodpeckerQABusinessFailure`：大量 `cancelled`（`code="CLIENT_CANCEL"`）而 `failed=0` 时不 firing；`failed` 比例高但样本 <20 时不 firing。
  - `WoodpeckerLLMStageFailureRatio`：构造 `llm_chat` 错误率 50% 与 `llm_embed` 错误率 0% 同时存在时，只产生 `stage="llm_chat"` 标签的那一条 firing（验证 `by (stage)` 与 `on(stage)` 分组匹配没有把两个模型阶段混在一起算平均）。
  - `WoodpeckerIngestFailureBurst` 与 `WoodpeckerIngestQueueBacklog`：窗口 `failed` gauge 直接给数值触发（证明测试不使用 `rate()` 套 gauge）；`failed=4, success=2`（66.7%）触发，`failed=2, success=20` 不触发。
  - `WoodpeckerQueueMetricsStale` 与 `WoodpeckerIngestMetricsStale`：时间戳为 0 持续超过 `for` 时 firing（覆盖“启动后从未采集成功”），时间戳为 `now()` 时不 firing。
- 命令退出码必须为 0；CI 中禁止 `continue-on-error`，禁止在 CI workflow 对测试步骤配置失败自动重跑。

#### AC-10 真实 Prometheus、Alertmanager 与 Webhook 收发全链路（分两层）

第一层：PR 快门禁（目标 5 分钟内完成，CI 必跑）

- 运行 AC-09 `promtool` 检查与测试、渲染脚本离线单测、AC-06 标签解析测试。
- 在 CI 用 GitHub `services` 的 PG17(pgvector) + Redis 起编译后的 server 二进制（`--mode=api` 与 `--mode=worker`）跑一轮核心指标 scrape 断言（覆盖 AC-03 至 AC-05 的子集），验证真实二进制 `/api/v1/metrics` 输出的序列含新指标。

第二层：合入前与发版前在隔离 Docker L2 完整实测（真容器编排，非模拟告警）

- 用正式 `deploy/monitoring/alerts.yml` **一字不改**挂载到隔离环境 Prometheus；允许在测试专用 `prometheus.yml` override 中把全局 `scrape_interval` 与 `evaluation_interval` 缩短到 `5s`、测试 Alertmanager 配置把 `group_wait` 缩短到 `5s`、`group_interval` 缩短到 `10s`（不改任何规则的 `expr` 和 `for`）。用 Python 3 标准库编写 Webhook 接收器（`http.server.ThreadingHTTPServer`，作为隔离网络内的一个测试容器或映射在 `127.0.0.1` 的宿主机进程，接收 URL 不经过公网），把每次 POST 的接收时间戳、Header（含 Authorization 校验结果，不回打 token 到日志）和解析后的 JSON 追加写入测试报告文件。
- 代表规则 A `WoodpeckerAPITargetDown`（原样 `for:1m`）：通过 Compose 停止被测额外 API target 容器使 `up` 变 0（注意不要停掉承载 Webhook 接收器的容器），断言从 `up==0` 连续成立时刻起 ≤150 秒（`for 60s` + 90s 链路余量）收到 `status=="firing"` 且 `alerts[*].labels.alertname` 含 `WoodpeckerAPITargetDown`、`severity=="critical"` 的 POST；重新拉起 API 容器恢复抓取后，断言 ≤120 秒收到对应 `status=="resolved"` 的 POST。
- 代表规则 B `WoodpeckerQueueMetricsStale`（原样 `for:1m`）：通过仅对该测试 project 内 Redis 容器做受控网络阻断（或暂停被测采集用的隔离 Redis，断言测试脚本带 label 安全校验与 `finally` 恢复）使采集连续失败，断言 ≤150 秒收到该 `alertname` 的 firing Webhook；解除阻断后断言 ≤120 秒收到对应 resolved Webhook。
- 其余 9 条规则并行造数验证路由无遗漏：在同一隔离环境中通过 DB 夹具、可控制造流量与测试桩同时满足其余 9 条规则的触发条件，等待各自原始 `for` 到期（最长一条为 `for:15m`，整组并行墙钟控制在 ≤20 分钟内）：
  - 查询 Prometheus `/api/v1/alerts`，断言 9 个规则名全部以 `state=="firing"` 出现；
  - 查询 Alertmanager `/api/v2/alerts`（通过 SSH 隧道/回环访问），断言 9 个规则名对应的告警均已被 Alertmanager 接收且状态 active，并配置接收测试在此期间至少收到覆盖这 9 个 `alertname` 中关键业务 5 条（`WoodpeckerIngestFailureBurst`、`WoodpeckerRerankDegraded`、`WoodpeckerQABusinessFailure`、`WoodpeckerRetrievalZeroHitSpike`、`WoodpeckerLLMStageFailureRatio`）的实际 Webhook POST（证明它们不仅停在 Prometheus，还穿过了 Alertmanager 到达接收端；测试报告记录每条实际收到的 firing 时间与端到端延迟秒数）。
  - 测试完成后逐项恢复所有造数条件并确认关键业务 5 条均收到对应 `resolved` 通知（或先完成该验证再统一清理环境）。
- 通知去重与无双发验证：在 `AC-10` 全过程中，Grafana 的 `/api/v1/provisioning/alert-rules` 返回列表中不存在本项目的重复规则（`deploy/monitoring/grafana/provisioning/` 下也没有 `alerting` 规则文件）；同一规则同一轮 firing 在相邻秒级窗口内不因 Prometheus/Grafana 双引擎产生两份独立来源的通知（允许 Alertmanager 按 `repeat_interval` 正常重复提醒，验收窗口远小于默认 `4h`）。
- 失败时归档 Prometheus `/api/v1/alerts`、Alertmanager `/api/v2/alerts`、容器日志与 Webhook 接收记录（全部先脱敏）作为 CI/验收附件，保留 14 天；测试结束强制清理测试 project 资源。

#### AC-11 渲染脚本、凭据权限与防泄密验收

- 在未设 `ALERT_WEBHOOK_URL` 且未设 `ALERT_WEBHOOK_DISABLED=1` 的干净 shell 环境执行 `make monitoring-up`（或底层渲染命令）：非零退出，错误提示明确给出两个解决方向；断言 Alertmanager 容器没有被创建/启动（无半成品栈）。
- 显式设置 `ALERT_WEBHOOK_DISABLED=1` 时命令成功，但 stdout 摘要中出现固定警示文案（含“未配置外部告警通知”字样）；此模式下产生的 Alertmanager 配置不引用任何空 URL Webhook。
- 设置合法测试 URL 与哨兵 `ALERT_WEBHOOK_BEARER_TOKEN="obs-sentinel-<固定测试UUID>"`（包含特殊字符如 `+/=:-`）运行渲染：
  - `stat -c '%a'` 检查 `.runtime/monitoring` 目录权限为 `700`，生成的 YAML 与 token 文件权限均为 `600`；`git check-ignore -q .runtime/monitoring/<文件名>` 退出码为 0。
  - 用 YAML 解析（可通过临时 Python venv 或容器内工具，或 Go yaml 测试）确认渲染 YAML 合法；Alertmanager 容器启动日志无配置解析错误。
  - 查询 Alertmanager `/api/v2/status` 的响应文本，断言不包含完整哨兵 token（证明走了 `credentials_file` 而非明文内联）；同时抓取 Webhook 接收器收到的 `Authorization` Header，断言与实际 Bearer token 精确匹配（证明凭据文件确实被 Alertmanager 使用）。
  - 执行 `git grep` 与日志 grep 确认哨兵在 Git 跟踪文件、stdout/stderr、容器日志中均为 0 次；测试结束后清除 `.runtime/` 测试生成物和临时环境变量。

#### AC-12 监控端口默认回环绑定与既有指标访问安全边界

- 不显式设置 `*_BIND` 环境变量，按文档默认启动 monitoring 栈（`docker compose -f docker-compose.yml -f docker-compose.monitoring.yml ...`，具体命令以仓库文档为准）：在宿主机执行 `docker port` 检查 Prometheus、Grafana、Alertmanager 三个容器，端口绑定 IP 必须全部为 `127.0.0.1`。
- 从宿主机非回环网卡地址（用 `hostname -I` 取到的内网 IP 或同机另一容器经宿主机网关 IP）连接宿主机的 `9090`、`3000`、`9093` 端口，连接必须失败/被拒绝（证明不是绑在 `0.0.0.0`）；而 `ssh` 本地转发或宿主机 `127.0.0.1` 访问三个服务均正常。
- 显式设置 `PROMETHEUS_BIND=0.0.0.0`（仅在隔离测试网络中临时测试）后重新创建 Prometheus 容器，验证绑定变为 `0.0.0.0`（证明自定义覆盖通道可用），测试完立即恢复默认并清理。
- `METRICS_ALLOW_CIDRS` 安全回归：在 API 配置精确白名单（仅放行 Prometheus 所在内网最小网段，不含外部测试来源 IP）下，Prometheus 抓取持续成功；从非白名单来源直接请求 `/api/v1/metrics` 返回 403/拒绝（与 R1 `B-07` 既有口径一致）；若启用仓库 nginx 模板，`/api/v1/metrics` 经 nginx 仍返回 404。
- `GRAFANA_ADMIN_PASSWORD` 未设置时 `docker compose` 配置校验失败；设置为 `CHANGE_ME...` 时按新增启动前检查拒绝（或明确记录仅 Compose 非空检查并用强随机密码验收，不能保留占位弱口令进测试环境）。

#### AC-13 Grafana 看板 JSON 与所有 PromQL 实查可用

- 用 Python `json.load` 解析 `deploy/monitoring/grafana/dashboards/woodpecker.json` 成功；面板数（含 row 内嵌 panels 递归统计）≥12，包含 §4.6 要求的 7 类新增视图。
- 在 AC-10 已跑过业务场景的同一真实 Prometheus 上，编写验收脚本提取看板中全部非空 `"expr"` 字符串：
  - 逐个 HTTP GET 调用 Prometheus `/api/v1/query?query=<urlencoded expr>`，每个请求都返回 HTTP 200 且 JSON 中 `status == "success"`（证明 PromQL 语法、函数名、标签匹配写法在真实 Prometheus 上可执行，不是只过了 JSON 格式检查）。
  - 从每个 `expr` 中用正则提取 `woodpecker_[a-z_]+` 指标名，逐一检查该名称出现在同一环境 `/api/v1/metrics` 抓取结果的指标族中（防止看板写了拼错或本增量未实现的指标名，查询永远返回空向量）。
- Grafana 启动并加载 provisioning 后：`/api/health` 返回 200；通过 Grafana API 按本看板 `uid`（或标题）查询看板返回 200 且 `panels` 非空；数据源 `prometheus` 健康检查可用（通过 Grafana 数据源代理查询 `up` 返回 200/`status="success"`）。

#### AC-14 文档、CHANGELOG 与陌生环境照手册复跑

- 文档更新齐全且互相一致：
  - 新增 `docs/runbook/observability-and-alerts.md`，至少包含：采集架构图（单引擎 Prometheus 求值 + Alertmanager 外发、Grafana 只画看板）、完整指标字典（含窗口 gauge 禁用 `rate()`、`stage_calls` 不含缓存命中、问答终态分母不含建流前 429/422 等口径细节）、11 条告警的含义/排查步骤/常用 PromQL/阈值修改位置、Webhook 接收端格式与群机器人适配说明、显式禁用外发的方式、默认回环绑定下远程访问的 SSH 隧道命令、被替换旧告警名（`WoodpeckerLLMErrors`、`WoodpeckerIngestRetriesPiling`）对照表。
  - 更新 `README.md`（监控启动方式与前置条件、Prometheus 白名单配合、`/metrics` 指标类别说明）和“已知限制”（明确阈值仍为试点初值、非生产标定 SLA；Worker 无 HTTP 端口但指标已由 API 暴露；窗口 gauge 的语义边界）。核对 `README` 中 `TRUSTED_PROXIES` 等描述若顺手涉及只按真实 compose 值写，不新增无关大改。
  - 更新 `CHANGELOG.md`：`未发布`（或对应下一版本段，按仓库届时的版本管理规则）写明新增指标/告警、Alertmanager 与通知配置要求，并把监控 compose 默认绑定地址由全接口改为 `127.0.0.1`、旧告警 `WoodpeckerLLMErrors`/`WoodpeckerIngestRetriesPiling` 被新规则替代、`query_rewrite` 多轮超时计数去重明确写出（默认绑定收紧标注 **BREAKING**）。
  - 若 R1 `R-02` 的 `scripts/check_markdown_links.py` 已合入，必须在 CI 通过链接检查（排除规则不临时扩大）；所有文档内相对链接（除明确标注“计划中/尚未创建”的代码格式路径外）指向真实存在文件。代码注释中原有私有 `md/` 引用不在本增量做大扫除（遵循 R1 技术债边界），但新增注释不得新增断链。
- 陌生复跑验收（人为独立验收，不由编写者代做）：由一名未参与本增量编码的 QA 或运维同事，在干净目录和独立测试环境**只看** `docs/runbook/observability-and-alerts.md` 和 README 链接：
  1. 从配置 Webhook 接收端到启动 monitoring 栈并确认 Grafana 看板有数据，无口头求助完成；
  2. 按 runbook 步骤手动触发一次测试告警并收到 Webhook firing、恢复后收到 resolved，各记录一次；
  3. 记录全流程耗时与遇到的每一处歧义/卡壳，验收报告列出清单且所有阻塞性文档错误已修复复测为 0。
- 合入门禁：PR 目标分支的 CI 必需检查全部绿（若 R1 `G-04`/`E-04` 已生效，则包括全部 8 个必需检查，含 `api-e2e` 和 `postgres-rewrite`，且不是通过 rerun 洗绿），非作者审核批准流程按仓库 ruleset 执行。

### 4.8 角色分工、任务拆解与 PR 切分

人日拆分与 §2.3、§3.4 完全一致（总计 `12.2` 人日，`Alg = 0`）。工作包编号用于任务认领，不直接作为 R1 Must 编号。

| 工作包 | 范围与交付 | `Pdm` | `Arc` | `Be` | `Qa` | `Ops` | 小计（人日） |
|---|---|---:|---:|---:|---:|---:|---:|
| `WP-A` 阶段计数基元与去重 | `stage_calls_total`、统一超时/取消分类、`query_rewrite` 超时双计修复、缓存命中不计调用的单测 | 0.1 | 0.1 | 1.2 | 0.4 | 0.0 | 1.8 |
| `WP-B` 检索与问答终态指标 | `rerank_step_total`（区分未配置与配置读取故障）、`retrieval_requests_total` 四结果、`qa_terminal_total` 与耗时直方图、`citation_retry_total` 及白名单映射单测 | 0.2 | 0.2 | 2.8 | 1.2 | 0.0 | 4.4 |
| `WP-C` 队列与摄取采集器 | 队列采集新鲜度时间戳与在线 Worker 数、`ingest_tasks` 30s 只读聚合采集器（窗口 gauge、最老排队年龄、stale running 数、独立 DB 新鲜度）、进程模式启动范围与上下文退出测试 | 0.1 | 0.2 | 1.5 | 0.5 | 0.3 | 2.6 |
| `WP-D` 告警外发与运维交付 | 11 条 `alerts.yml` 与 `promtool` 测试文件、Alertmanager 服务与渲染脚本及权限/忽略规则、`prometheus.yml`、默认回环端口、看板 JSON 扩充、runbook/README/CHANGELOG 与陌生复跑 | 0.2 | 0.1 | 0.0 | 0.9 | 2.2 | 3.4 |
| 合计 | — | 0.6 | 0.6 | 5.5 | 3.0 | 2.5 | 12.2 |

建议拆分为 5 个有依赖顺序的小 PR（尽量延续团队非生成 diff ≤400 行的审查习惯；含测试超过时拆纯逻辑文件与接线文件两个 PR，或在 PR 描述写明不可拆理由）：

1. PR-1（对应 `WP-A`，`Be` 主写，`Qa` 审用例）：指标定义扩展、`stage_calls_total` 接线与 `query_rewrite` 超时去重红→绿测试。先合此 PR 可让后续 PR 复用统一指标命名和测试隔离辅助函数。
2. PR-2（`WP-B` 前半）：`rerank_step_total` 与 `retrieval_requests_total` 及对应单测/真 PG IT。
3. PR-3（`WP-B` 后半）：问答终态 observer（挂在 service 终态与 `persist` 单一出口）、直方图、`citation_retry_total` 与断连/竞态压测；附与 R1 SSE 行为零差异的回归说明。
4. PR-4（`WP-C`）：API 侧周期采集器（Redis + DB）、新鲜度 gauges、goroutine 生命周期与 AC-07 所需集成测试支撑。
5. PR-5（`WP-D`，`Ops` 主写配置与渲染脚本，`Be` 仅做只读协助不计入 WP-D Be 工时，`Qa` 主写 `promtool` 与全链路验收脚本）：Alertmanager、渲染脚本、端口回环、11 条规则与测试、看板与 runbook。PR-5 的合入与上线演示在 PR-1 至 PR-4 已合入的目标分支上跑 `AC-10` 第二层完整验收（也可把 PR-5 先提 Draft 并行准备规则和文档，标记依赖前 4 个 PR 合入后再合并）。

`Arc` 的 0.6 人日分配：0.2 人日评审指标字典/基数预算与 `chat_ask.go` 观察点设计（在 PR-1 开工前给出书面认可，避免写完后返工状态机出口）、0.2 人日评审 PromQL/告警路由/凭据挂载方案、0.2 人日抽查 PR-3 与 PR-5 关键 diff 和验收证据。`Pdm` 的 0.6 人日分配：0.2 人日冻结指标与终态口径表、0.2 人日评审告警阈值试点初值和 runbook 业务解释、0.2 人日参加 AC-14 陌生复跑评审并签准出意见。

### 4.9 上线步骤、回滚与风险兜底

上线前门禁（R1 后首次部署到试点/准生产前）：

1. 确认部署目标代码包含 PR-1 至 PR-5，且 `/api/v1/metrics` 在升级后能查到全部新增指标族；确认 `.env` 中 Prometheus 所在 compose 内网网段已被 `METRICS_ALLOW_CIDRS` 放行（若配置了白名单）。
2. 运维在变更前确认告警接收端：拿到真实 `ALERT_WEBHOOK_URL`（若是飞书/企微/钉钉等群机器人，确认其前面已有兼容 Alertmanager JSON 的适配接收地址），通过安全环境注入环境变量或 0600 env 文件，不写进仓库或聊天群明文记录。
3. 若远程机器或办公网其他主机此前直接访问 `http://<服务器IP>:9090` 或 `:3000`，提前通知默认绑定改为回环的 BREAKING 变更，并给出迁移方式（SSH 隧道，或显式设置 `PROMETHEUS_BIND`/`GRAFANA_BIND` 配合防火墙）。

推荐上线顺序（先让指标存在，再切新告警，避免新旧交替窗口告警误报）：

1. 部署含新指标的 API 镜像（按届时升级手册完成；本增量本身无 SQL 迁移，不改变 schema）。确认 `/readyz` 200，抓取 `/api/v1/metrics` 确认新指标族存在且标签枚举符合预期。
2. 在同一机器设置 `ALERT_WEBHOOK_URL`（或 Bearer Token），执行 `make monitoring-up`（内部先渲染配置到 `0600` 文件，再 `docker compose ... up -d prometheus alertmanager grafana`，确保重建 Prometheus 使其加载新 `alerting` 与规则、启动 Alertmanager、加载新 Grafana 看板；不要用只 restart 不 recreate 导致挂载环境或 compose ports 未更新的方式——`docker compose up -d` 对配置 hash 变化会自动 recreate，若改的是 `.env` 变量需确认 `docker compose config` 渲染出的端口和 environment 已更新）。
3. 立即做一次“测试告警”验证：临时用一条受控测试条件或按 runbook 提供的测试查询验证 Prometheus `/api/v1/alerts` 到 Alertmanager 再到真实 Webhook 接收端的 firing 与 resolved 通路（不通过伪造生产事故来测，可用测试告警名或隔离实例测试后确认正式栈 receiver 配置一致）。
4. 观察 24 小时基线噪声：检查是否有因初始 gauge=0 或低流量阈值导致的误报，若出现把证据记入上线记录并按规则调整阈值（只允许调整阈值数值，不删除告警断言或加 `continue-on-error`）。

回滚方案（简单、无数据迁移负担）：

- 仅回滚告警与监控配置（常见）：切回上一版本的 `alerts.yml`、`prometheus.yml`、`docker-compose.monitoring.yml` 与渲染前配置，执行 `docker compose -f docker-compose.yml -f docker-compose.monitoring.yml up -d prometheus grafana` 后，**显式停止并移除遗留的 Alertmanager 容器**（例如 `docker compose ... stop alertmanager` 与 `docker compose ... rm -f alertmanager`，或确认 `--remove-orphans` 参数会移除该 compose project 内不再定义于 YAML 的服务，但不能误删其它同项目手工容器时优先精确 `stop/rm alertmanager`）。否则配置回滚后旧 Alertmanager 进程仍按内存中的旧配置继续发 Webhook。
- 回滚后端镜像：由于本增量不新增/修改数据库表和迁移、不改变检索和问答业务行为，直接按既有流程切回上一版本后端镜像即可；回滚后 `/api/v1/metrics` 不再暴露新增指标，上一版本 `alerts.yml`（与旧后端配套的那套）继续正常工作，形成自洽组合，不会报 PromQL 语法错（查询不存在的新指标只会返回空向量）。
- 风险兜底：若上线后发现指标采集导致 DB 查询压力异常，`ingest` 采集器有 30s 周期与 3s 查询超时上限，可先回滚监控抓取/规则不影响业务；若新指标埋点引发任何性能异常，立即回滚 API 镜像到 R1 RC 原版本（无 schema 变化，秒级回退代码路径），并在修复分支补齐基准测试后再上。

## 5. 立项前待拍板事项

下表只列会影响立项范围或立即修正 R1 风险的事项，并给出建议默认选项，便于负责人一次性确认。本文其余候选在各自立项里程碑再做详细设计评审，现在不预占 R1 资源。

| 编号 | 待拍板事项 | 决策人（建议） | 建议默认结论与理由 | 需要拍板的时间点 |
|---|---|---|---|---|
| `D-01` | 是否批准 `NB-4` 为本批唯一的下一个增量（`BP0`），代码合入放在 R1 M4 准出后 | 用户 / 项目发起人 + `Pdm` + `PMO` | 批准。原因：它是真实模型试点前消除 HTTP 200 假绿、零命中与 rerank 降级盲区的最短路径，也是后续 `NB-1`/`NB-2` 调优的度量前置；不占 R1 Must 人日 | 本次评审即可确认（R1 M4 前仅按 §4.7 口径定稿 PR 需求，不写业务代码） |
| `D-02` | R1 `Q-01` 触发口径勘误是否立即同步进 R1 计划与测试（不新增 Must 功能，只纠正 Must 的测试与文档事实） | `Pdm`（口径拍板）+ `Arc` + `QA` + `PMO` | 立即同步。`[代码核实]` 在 `QUERY_REWRITE_ENABLED=true` 且有完整历史时，`RewriteWithContext` 对命中追问标记的「那第二种呢」绕过 `MinRunes=10`（`query_rewrite.go:170-182` 对比 `:216-219`）；`Q-01` 任务卡测试若只按 `shouldRewriteQuery` 断言“默认 10 字下不触发”，到 D5/D6 会写出错误断言或错误运维手册。建议 `Q-01` 把单句 `Rewrite` 和多轮 `RewriteWithContext` 两条路径分开写边界测试（在现有 `Q-01` Be 0.5 / Qa 0.2 内吸收，属于纠正测试事实而非新增功能）。改写 `timeout` 双计 bug 在 R1 只登记已知缺陷，修复放 `NB-4`（`AC-03` 已覆盖），避免临时扩大 R1 代码改动 | 建议在 R1 D5 `Q-01` 规则确认（2027-01-04 12:00）之前，由 PMO 尽早发给 Arc/QA |
| `D-03` | `NB-4` 的外部告警接收端到底是哪一类系统、Webhook URL/Token 由谁保管注入 | 用户 / 运维负责人 + `Ops` | 默认按“通用 Alertmanager 标准 Webhook 接收端已存在”估算（12.2 人日、本文 `AC-10`/`AC-11` 验收）。如果实际目标是飞书/企业微信/钉钉群机器人直发且当前没有适配网关，需要立项前明确是否纳入一个协议适配小转发器（粗估另加 `Be` 或 `Ops` 1.5–2.0 人日 + `Qa` 0.5 人日，总人日同步上调到约 14.5–14.7 人日），不能只改个 URL 就以为能收到群消息 | `NB-4` 正式开工评审前必须明确（不影响 R1 计划） |
| `D-04` | 是否接受监控 compose 默认端口绑定由 `0.0.0.0` 收紧为 `127.0.0.1` 这一 BREAKING 变更 | 用户 / `Ops` + `Arc` | 接受并标 BREAKING。Prometheus 无鉴权，默认全网卡暴露与团队安全红线冲突；远程访问优先 SSH 隧道，确需直连的部署者显式设 `*_BIND` 并自行加防火墙/反代鉴权 | 评审 `D-01` 时一并确认 |
| `D-05` | R1 `M2`（D9）后是否微调后续候选顺序（例如 MCP 接入需求紧迫时把 `NB-3` 提到 `NB-1` 前面），以及私有 P3-8 表中“延期 R2”项的补登方式 | `Pdm` + `Pmo`（涉及范围变更报项目发起人） | 保持本次唯一推荐不变，后续顺序在 D9 结合真实故障分布、试点 MCP 使用反馈与 R1 实际延期项复评。若私有 P3-8 签署表中除用户已点名三项外还有“延期 R2”子项，由 `Pdm` 在私有 ACL 表中核对后排入 R2 待办，公网只登记脱敏编号 `SEC-R1-P38-NN`、结论、负责人和到期日，绝不把子项标题或细节写进公开文档 | R1 D9 RC1 评审窗口（P3-8 私有延期项在其正式签署完成后先登记私有责任人与到期日） |



