# docs(iteration)：Q-02 落库链接回填（PR #42 / `9170eba`）与 `EXIT-07` ③ 证据链更新

> **说明**：本 PR 仅回填已发生事实的公开归档链接与证据索引（`base=dev`），**不改判据阈值、不改他人签署字段、不代签**。配套脚本只普通推送分支并创建/复用 `base=dev` PR，**绝不执行 merge、不开 auto-merge、不 force push、不 amend**；是否合入由 owner / 有权限审查会话决定。

## 1. 已发生的上游事实（实测核验）

- **PR [#42](https://github.com/Rick-C173/woodpecker/pull/42) 已合入 `dev`**：merge commit **`9170eba05ff7b2803ea7e7f7761f7c219f3fa451`**，合入时间 `2026-12-31T03:10:51Z`（commit 时间戳 `11:10:50 +0800`）。§5 Release Notes 定稿披露文案已在 `CHANGELOG.md`「未发布」段生效（git blob `55f72da62f6392dc8d815892ef5fc540615bd0f3`）。
- **`dev` tip 核对（如实注明前进）**：PR #42 合入时 `origin/dev` tip 为 `9170eba`；随后 `dev` 相继合入 PR #34、PR #40（`1dad93b`）、PR #41（`5dc6e06`）。本回填分支基于切分时最新 `origin/dev`（`5dc6e06e0a9a9e395e5a818a5d18191302fa77d9`）切出。`9170eba` 是 `origin/dev` 祖先，且 `9170eba` 与 `5dc6e06` 上 `CHANGELOG.md` blob 均为 `55f72da6…`（§5 披露持续生效）。本 PR 同时写明用户指定回填的 `dev` tip `9170eba` 与切分时最新 `dev` tip `5dc6e06`（若审查合入前 `dev` 再前进且与本行无冲突可正常合入；若有冲突须先同步最新基线）。
- **签署状态（实测 PR #42 评论）**：Pmo（`#issuecomment-8242575087`）、Arc（`#issuecomment-8242582227`）、Qa（`#issuecomment-8242582928`，`11:02:03` 落签，含条件跟踪不触发确认）三条本人签署评论已就位；**Ops 本人签署仍待补，评论未发布（不代签）**。

## 2. 改动文件与差异摘要（严格 2 个 Markdown 文件）

1. `docs/iteration/round-1-iteration-plan.md`（仅改 2 行的第 3 列单元格追加，单表行格式完整）：
   - **§11.3「真实模型服务与 Q-02 属性」行**：在第 3 列（回填目标值与链接）追加 Pmo 归档补登——`Q-02` 实际为 `No-Go` 延期 R2（条件 Should 不变）、决定文档固定链接、PR #42 与 merge commit `9170eba`、PR #42 合入后 `dev` tip `9170eba` 及核验时切分时最新 `dev` tip `5dc6e06`、`CHANGELOG` 披露固定链接。**第 4 列回填人「产品经理 / 运维」原样未动**（注明 Pmo 仅补登归档链接，不代改其结论字段），原模型服务占位提示未删。
   - **`EXIT-07` 行**：仅在**第 3 列证据列**追加 ③ 延期证据链状态。**第 2 列判据原文（①②③ 阈值与措辞）与第 4 列验收人 0 字节改动**（脚本断言通过）。
2. `docs/iteration/r1-d1-d2-pm-deliverables.md`（§6 待回填区）：
   - **`Q-02` D3 资源 Go/No-Go 结果行**：在第 2 列追加实际结果 `No-Go → D4 延期签署已生效`（延期至 R2）+ 延期决定文档链接 + PR #42/`9170eba`/`5dc6e06`/`CHANGELOG` 链接 + Pdm 原件与 Pmo/Arc/Qa 三条评论链接，并明写 **Ops 签署待本人补签（未发布，不代签）**；原「当前值」文字、第 3 列责任人与第 4 列截止未改。
   - **新增一行 `EXIT-07` ③（未启动）延期证据链状态**：登记下方新表述与对应链接；紧接的 `EXIT-07` 条件项文字澄清行（L557）**保持原样未动**（文字澄清串未统一，不冒充已确认）。

## 3. `EXIT-07` ③ 新表述（本次写入证据列的核心口径）

> `EXIT-07` ③（未启动分支）证据链：**延期决定 + §5 披露文案已落库 `dev`（PR #42，merge commit `9170eba05ff7b2803ea7e7f7761f7c219f3fa451`；PR #42 合入后 `dev` tip `9170eba`，切分时最新 `dev` tip `5dc6e06` 亦含同一披露，`CHANGELOG.md`「未发布」段可见）**；`Pdm` 延期签署（`08:20`）与 `Pmo`/`Arc`/`Qa` 本人签署评论已在 PR #42 就位（链接已回填）；**`Ops` 本人签署仍待补（评论未发布，不代签）**；**`EXIT-07` ①② Must 门禁尚未验收通过，故 `EXIT-07` 整体仍不判满足，也不授权打任何 `rc` tag**。

## 4. 自查

- [x] 仅改上述 2 个 `docs/iteration/*.md`；未改 `CHANGELOG.md`（已在上游 PR #42 生效）、`web/`、`migrations/`、任何代码或 `EXIT-07` 判据原文。
- [x] 单行表格单元格追加（pipe 数不变），表格无断行；无私有路径/私有哈希泄露。
- [x] 本沙箱未 push、未建 PR、未合并。
