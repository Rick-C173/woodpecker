# R1 技术护栏（迁移冻结、测试隔离、Mock 边界、CI 拓扑与强制评审）

> **文档定位**：`G-02` 核心交付物；同时作为 `E-01`、`E-02`、`E-03`、`E-04`、`B-02`、`B-05`、`B-07`、`G-04`、`R-01`、`R-03` 的统一技术护栏与验收依据。
> **编写 / 维护责任**：系统架构师（Arc）起草，后端负责人评审可执行性，`woodpecker` 审查；合入后变更本节红线须走 §6 强制方案评审或 §7.5 CR。
> **基线锚点**：`DEV0 = origin/dev@748218cbf93268b49878db714be52533218a5ef7`。本文所有 `DEV0` SHA-256 与源码行号均从 `git archive origin/dev` 干净导出实测核验，**不取自旧 `main@29e50da`**（旧 `main` 缺 `schema_0004/0005`）。
> **2026-12-27 基线校准（仅按 §1.3 第 4 条“合入 `dev` 后只增追加冻结清单”规则更新 §1 迁移编号门禁）**：当前生效基线为 `origin/dev = e22a835128a013e619f1941e8f209d134e312d7b`（与 `origin/main = 5792e28dad9c90e485a0cefe8ed05ea0ef1a67db` 文件树完全一致）。`migrations/schema_0006_source_url_and_auth_source.up.sql` 已随 PR #21 合入，现将 §1 冻结集由 6 个扩为 **7 个**（`schema.up.sql` 与 `0001`–`0005` 原哈希实测不变，追加 `0006`），后续新增迁移一律从 **`schema_0007_`** 起未占用序号编号。其余技术红线与流程条款不变；本节校准随 D1 kickoff pack PR 提请 Arc 评审确认。
> **密级声明**：本文为非敏感工程护栏，可公开入库跟踪；不包含私有评审报告原文、PoC 载荷或真实凭据。
> **生效时间**：迁移冻结（§1）与测试隔离/故障安全红线（§3、§4）自架构师书面意见出具起立即生效；其余流程条款自本文件 PR 合入 `dev` 起正式生效（计划目标 D2 18:00 前合入）。

## 章节导航（与 G-02 验收 6 节 + CI 拓扑要求一一对应）

| 计划 G-02 验收节 / 架构师清单要求 | 本文章节 |
|---|---|
| 1. 迁移冻结清单（含 SHA-256、新增迁移 `schema_0007_` 起编号） | [§1 迁移冻结清单](#1-迁移冻结清单) |
| 2. 分支与 PR 模板（`feat\|fix\|test\|docs/r1-* -> dev`、`dev -> main`、≤400 行、PR 描述模板） | [§2 分支与 PR 模板](#2-分支与-pr-模板) |
| 3. 测试隔离与故障安全规则（`_test` 库、独立 PG/Redis/uploads/WORKER_ID、`^wp-r1-` project label） | [§3 测试隔离与故障脚本安全规则](#3-测试隔离与故障脚本安全规则) |
| 4. 后台任务参数安全关系（30s 心跳 vs 僵尸超时/清扫窗口、推荐演练值） | [§4 后台任务参数安全关系](#4-后台任务参数安全关系) |
| 5. mock 与测试控制接口边界（包依赖隔离、loopback/测试 flag、统计与故障注入边界） | [§5 mock 与测试控制接口边界](#5-mock-与测试控制接口边界) |
| 6. 强制方案评审触发条件（六大类 + PR 内 1 页设计说明 + 架构师批准后合入） | [§6 强制方案评审触发条件](#6-强制方案评审触发条件) |
| 用户清单补充 / `G-04`+`E-04`+`R-03`：CI job 拓扑、必需检查 context、ruleset 门禁 | [§7 CI job 拓扑与分支保护门禁](#7-ci-job-拓扑与分支保护门禁) |

---

## 1. 迁移冻结清单

### 1.1 `DEV0` 冻结文件与 SHA-256 主清单

冻结对象为 `migrations/` 根目录下全部被 `//go:embed *.sql`（`migrations/migrations.go`）嵌入并由迁移 runner 按文件名字典序执行的 `.sql` 文件（`migrations/migrations_test.go` 规则：`schema.up.sql` 排第一，其余匹配 `^schema_([0-9]{4})_[a-z0-9_]+\.up\.sql$`）。

下表第 1～6 行为 `DEV0@748218cbf93268b49878db714be52533218a5ef7` 原始冻结集（当前基线复测 SHA-256 全部不变），第 7 行为已合入并按 §1.3 第 4 条追加的 `schema_0006`；**当前完整冻结集共 7 个文件**（磁盘文件 `sha256sum` 与 `migrationChecksum` 一致，全部 `0` 个 CR 字符）：

| 执行顺序 | 文件路径 | 字节数 | Git blob OID | SHA-256（十六进制，64 字符） |
|---:|---|---:|---|---|
| 1 | `migrations/schema.up.sql` | 44,122 | `cc77e409d04978c7220d67fbfdb37f6a71729742` | `b1f03b71c33085a770f29158bfba6e2200e5fde785ab9365e3df379025b89620` |
| 2 | `migrations/schema_0001_upgrade_20261210.up.sql` | 3,286 | `2fb2156b4a85cdb70a08fd6691fdeed71271323a` | `cff2f3591c4efd442a567ee16e41a731495617f0c50434bffbc56a11dc107006` |
| 3 | `migrations/schema_0002_continuation_heartbeat.up.sql` | 478 | `72f1a34122c47a431d7027ddac617025ff5edf53` | `8af6e8f3f361c188d27fa742350a2fb17e67e56b6d7fc0a714a67c6e260a3855` |
| 4 | `migrations/schema_0003_add_column_comments.up.sql` | 350 | `045a07db78ee9c71b618b28fb7b36c6ba5cc42a1` | `6d39cbfbb3539bd0a373f18f63ddef56f4873e7b6ca74ddcabb131f77d91eb13` |
| 5 | `migrations/schema_0004_message_gen_version.up.sql` | 705 | `23b2a57e8f79a7370cd594537b61f0d32eefc22c` | `886b8b7b241b43103b10c9d1d5d298a8ba0332a15fd4b0ecd1cf3b4136912f52` |
| 6 | `migrations/schema_0005_review_cleanup_and_comments.up.sql` | 2,701 | `9881e3d4939098e277b1e759dfe96a37a17b3a63` | `386993e249f54362cea49286b6bf11f2851708f82b8a39d6f4283551f00a219a` |
| 7（已合入追加冻结） | `migrations/schema_0006_source_url_and_auth_source.up.sql` | 1,102 | `6d6dc3ef0a658d83a0b45aa66ee0bd19cd0d0a7f` | `adf7642a53f43c203de399b01194853f4444d5b30075606fe110c88b774cff5d` |

**机器可读校验块（`sha256sum -c` 标准格式）**：冻结守卫脚本可直接从本文件中提取下面 fenced 代码块（首行标记 `MIGRATION-FREEZE-SHA256-V1`），在仓库根目录用 `sha256sum -c -` 执行严格字节校验，确保「文档声明」与「自动门禁」单一事实源：

```text
MIGRATION-FREEZE-SHA256-V1
b1f03b71c33085a770f29158bfba6e2200e5fde785ab9365e3df379025b89620  migrations/schema.up.sql
cff2f3591c4efd442a567ee16e41a731495617f0c50434bffbc56a11dc107006  migrations/schema_0001_upgrade_20261210.up.sql
8af6e8f3f361c188d27fa742350a2fb17e67e56b6d7fc0a714a67c6e260a3855  migrations/schema_0002_continuation_heartbeat.up.sql
6d39cbfbb3539bd0a373f18f63ddef56f4873e7b6ca74ddcabb131f77d91eb13  migrations/schema_0003_add_column_comments.up.sql
886b8b7b241b43103b10c9d1d5d298a8ba0332a15fd4b0ecd1cf3b4136912f52  migrations/schema_0004_message_gen_version.up.sql
386993e249f54362cea49286b6bf11f2851708f82b8a39d6f4283551f00a219a  migrations/schema_0005_review_cleanup_and_comments.up.sql
adf7642a53f43c203de399b01194853f4444d5b30075606fe110c88b774cff5d  migrations/schema_0006_source_url_and_auth_source.up.sql
```

### 1.2 非迁移 SQL 与测试 SQL 的边界说明（防误读范围）

`DEV0` 仓库内还存在其它 `.sql` 文件，它们**不在** `migrations/*.sql` glob、**不在** `//go:embed *.sql`（Go embed 不递归子目录）、**不由**迁移 runner 执行，因此**不占用增量迁移编号链**。此处记录其 `DEV0` SHA-256 供完整性参考，管理规则单列如下：

| 文件路径 | 大小 / 字节 | `DEV0` SHA-256 | 管理属性与规则 |
|---|---:|---|---|
| `migrations/seed/seed_dev.sql` | 2,948 | `f3600893be7b11292024af75a9ae11eebb4c9bd022dbe8f07dfbfd070a911a0c` | 开发种子脚本（非迁移）。E-01 公网/共享测试环境**禁用弱口令种子**；本文件在 R1 不因迁移冻结被改字节，若需修改按普通代码 PR 走评审，但禁止用于 `APP_ENV=production` 环境 |
| `migrations/seed/seed_e2e.sql` | 1,328 | `2f26cbf4fd7a3fca7cb9bc5dc45741f934ffafb4d5d4a300b0d04309df074d6b` | 前端 E2E 种子（含 `root/root` 弱口令账号语义，`scripts/seed_e2e.go` 同类）。`E-04` Python 黑盒 E2E **明确不依赖**它，改用 `BOOTSTRAP_MODE=env` 强随机口令 + 公开管理 API 建模 |
| `internal/testdb/schema_sqlite.sql` | — | 不在 `migrations/` 冻结集（SQLite 测试专用全量 schema，`internal/testdb/open.go:22–23` `//go:embed`） | SQLite 测试夹具 schema，属 `E-02`/`B-02` 真 PG vs SQLite parity 对齐范围；修改它不允许顺手改 PG 冻结文件，也不代表 PG 结构变更 |

### 1.3 只增不改铁律与新迁移编号规则

1. **永久冻结、零字节改动**：§1.1 列出的 7 个冻结文件以及今后追加进 §1.1 清单的任何文件，**不得修改、重命名、删除或改变换行符**。冻结机制由两层保证：
   - 应用层：`internal/database/database.go` 按文件名记录内容 SHA-256 到 `applied_migrations.checksum`，不一致返回 `ErrMigrationMismatch` 拒绝启动且不重跑；兼容白名单 `legacyBaselineChecksums` **只对 `name == "schema.up.sql"` 生效**，不能豁免任何增量迁移（`0001` 起，当前含 `0006`）；`MIGRATIONS_TRUST_UNCHECKSUMMED` 只对 `checksum IS NULL` 记录回填生效，对有 checksum 的冲突**完全无效**（行号随当前 `origin/dev` 源码演进，不再锁定旧 `DEV0` 行号）。
   - 仓库层：§1.1 机器可读块校验 + `migrations/migrations_test.go` 命名单测 + CI 守卫。
2. **新结构变更唯一入口**：从 **`schema_0007_<描述>.up.sql`** 起新增未占用序号文件（`0006` 已由 `schema_0006_source_url_and_auth_source.up.sql` 占用，严禁复用 `0006` 序号），文件名必须匹配 `^schema_([0-9]{4})_[a-z0-9_]+\.up\.sql$`（四位序号、描述段仅小写字母/数字/下划线、序号不重复、字典序排在 `schema_0006` 之后）。命名符合 `migrations/migrations_test.go` 既有规则。
3. **严禁提交 `.down.sql` 到 `migrations/`**：`TestMigrationNaming` 要求除 `schema.up.sql` 外所有文件都匹配 `.up.sql` 正则；任何 `*.down.sql` 或临时 `.sql.bak` 都会使单测失败（runner 也只执行 `.up.sql`，`database.go:105`）。无 down 迁移下的回滚走「升级前 `pg_dump` 备份恢复」（`R-01`）或新增更高序号 forward-fix 迁移。
4. **冻结时点（取最早发生者）**：
   - 合入 `origin/dev` 即刻冻结；
   - 未合入 `dev` 但已被部署到共享测试库、或已被其他协作者拉取执行过的迁移文件，**同样立即冻结**。后续修正只能再写一个新序号迁移。
   - 新增迁移合入 `dev` 后，在后续 PR（或本批 B-02/E-02 迁移守卫 PR）中把它的文件名与 SHA-256 **追加**进 §1.1 表格与机器可读块（只增不删，保持编号顺序）。
5. **序号并发冲突**：并行任务预占序号先看 `migrations/` 与开放 PR；后合入 `dev` 的 PR 若序号重复或顺序倒退，在**确认该文件尚未在任何他人/共享库执行**的前提下修改文件名序号；否则用下一个未占用序号新增迁移而不是改名已执行文件。
6. **SQL 执行环境限制（架构约束）**：`applyMigration`（`database.go:153–179`）在**单个事务** `tx.ExecContext(ctx, content)` 中执行整个迁移文件内容。因此迁移内**严禁直接写 `CREATE INDEX CONCURRENTLY` / `DROP INDEX CONCURRENTLY`**（PG 禁止在事务块或含多语句字符串中执行 CIC）；生产异步 HNSW 建索引走既有 `vector_index.go` 后台机制（`B-05 REL-07` 验证）。若确需 runner 支持非事务 CIC 步骤，必须先按 §6 提交 runner 设计变更，不得偷塞进已冻结迁移（含 `0006`）。
7. **行尾与编码锁定**：`.gitattributes` 已配置 `*.sql text eol=lf`（`DEV0` 生效）。禁止修改该行或覆盖 `working-tree-encoding`；守卫校验必须直接对文件原始字节做 SHA-256（不做 CRLF→LF 归一化，防止 Windows 构建产物嵌入字节与 Linux 不一致）。
8. **历史夹具与冻结目录隔离**：`B-02` 需要的 3 份历史 `schema.up.sql` 夹具只能放在 `internal/database/testdata/legacy_<tag>_schema.up.sql`，SHA-256 分别为 `51df5863…748d881`（commit `5b92a1e00aa2e005a687584c2d7e8023da71ed2a`）、`65e76991…312076`（commit `48b776dbba05fae9e35b90fc4b24e350f1278b30`）、`0fdfa65a…74c026`（commit `35c8a6c2885f0610b06a8a574fa5160a06de06df`；标签中 `0fdfa65` 是内容哈希前 7 位，**不是**提交号）——完整哈希以 `internal/database/database.go:41–45` 常量和 `B-02` 测试常量为准，测试先校验夹具 SHA-256 再使用，**绝不把历史文件放回 `migrations/`**。

### 1.4 自动冻结守卫验收规格（交后端 A / B-02 实现）

- 新增零第三方依赖守卫脚本（如 `scripts/check_migration_freeze.py`，Python 标准库）或 Go 测试接入 `ci.yml` `backend` job（且建议同时进 `postgres` job 前置检查）：
  1. 读取本文件（`docs/design/r1-guardrails.md`）中 `MIGRATION-FREEZE-SHA256-V1` 代码块的每一行 `<64-hex-sha>  migrations/<name>`；
  2. 断言每个清单文件存在且原始字节 SHA-256 **完全相等**（不等则打印期望值/实际值并非零退出）；
  3. 扫描 `migrations/` 目录下所有文件：除 `migrations.go`、`migrations_test.go` 与目录外，所有文件必须符合 `^(schema\.up\.sql|schema_[0-9]{4}_[a-z0-9_]+\.up\.sql)$`（禁止任何多余文件混入嵌入目录），且序号集合无重复、`schema.up.sql` 字典序最前；
  4. 对未在冻结清单中的新 `schema_NNNN_*.up.sql`（序号 > `0006`）放行并打印新增迁移提示，同时校验其序号不与任何已有迁移序号重复且大于当前冻结清单最大增量序号 `0006`（正常从 `0007` 起递增，不得跳回 `≤0006` 的空洞或已占用序号）。
- **反假绿要求**：PR 中必须附一次负向验证输出——临时给某个冻结 SQL 末尾加一个空格后运行守卫脚本，确认非零退出，再恢复干净文件转绿。冻结语料 `internal/repo/testdata/real_corpus/**` 与上述 SQL 无关，不得触碰。

---

## 2. 分支与 PR 模板

### 2.1 分支流向与合并策略（与《r1-baseline-convergence-opinion.md》一致）

```text
最新 origin/dev ──┬──> feat/r1-<任务id小写>-<短描述>  ──PR(Squash)──> origin/dev ──发布PR(dev->main, Merge commit)──> main
                  ├──> fix/r1-...   （修缺陷/测试库护栏）      │                                      ▲
                  ├──> test/r1-...  （测试/评测/故障脚本）      │ G-01 收敛：main 含 PR #15 后            │
                  └──> docs/r1-...  （文档/护栏/计划入库）      └── main --> dev 回合同步(Merge commit) ──┘
```

- **`feat|fix|test|docs/r1-*` 一律 PR 到 `dev`**；发布 PR 为 **`dev -> main`**（另仅允许 G-01 基线收敛 PR、以及经 Arc+Pdm 批准的紧急主线 hotfix 进 `main`）。**禁止**向 `main` 直接提日常 R1 任务 PR。
- **合并方式硬规定**：
  - PR #15 → `main`、`main` → `dev` 回合、`dev` → `main` 发布：**Merge commit（禁止 Squash / Rebase）**，保留真实提交祖先（否则 `73d89f2` 祖先验收与后续双向同步失败）。
  - 日常 `feat|fix|test|docs/r1-*` → `dev`：**Squash merge**（统一一个任务一个提交），合并后删除远端任务分支。
- **禁止作为起点/PR 源**：`main`、`trae/agent-*` 快照分支、共享 `dev` 本机直推。已存在于远端的三条未合并 `trae/agent-*` 分支按《r1-baseline-convergence-opinion.md》§4.2 处置。
- **分支同步**：需要跟进 `dev` 时执行 `git fetch origin && git merge origin/dev`（个人独享分支也可 rebase，但**绝不 rebase 后强推共享分支或他人共同开发的分支**；R1 统一推荐 merge）。
- **分支生命周期**：目标 ≤3 个工作日；开工 1 个工作日内开 Draft PR（可只有接口骨架与失败测试）；PR 就绪自测通过去掉 Draft 并 @`woodpecker`。

### 2.2 PR 大小、`web/` 红线与审查 SLA

- **大小上限**：单次 PR 非生成代码**有效 diff ≤ 400 行**（`docs/docs.go`、生成的 `*.pb.go`/lockfile `go.sum`/`web/package-lock.json` 等明确生成物除外；纯文档围栏示例适度说明）。超过 400 行必须在 PR「风险点与拆分说明」中写明**无法拆分的理由**，并提前与审查者约定评审时间（SLA 最长不超过 1 个工作日，计划 §7.3）。
- **`web/` 零改动硬红线**：R1 不改 `web/` 下任何文件（含 `web/e2e`、前端源码、`web/nginx.conf`、前端生成契约 `web/src/api/openapi.json` 与 `web/src/api/schema.d.ts`）。自检命令输出必须为空：
  ```bash
  git diff --name-only origin/dev...HEAD -- web/
  ```
  若后端改了 Swagger 注解，只允许提交 `swag init` 更新的 `docs/docs.go`，且必须保证 `web/` 契约文件无 diff；若某改动不可避免引起 `web/` 生成文件漂移，停止改动并提请架构师裁决，不得自行提交 `web/` 产物。`G-04` 同时把 `e2e.yml` 的 `pull_request.paths` 收敛为仅 `['web/**']` 以隔离既有 9/9 Playwright 红灯（见 §7）。
- **审查与合入 SLA**（计划 §7.3）：
  - `woodpecker` 首次响应：常规 PR ready 后 **≤4 个工作小时**；作者对 `[blocker]` 响应 **≤1 个工作日**（P0 **≤2 个工作小时**）；复审 **≤4 个工作小时**。
  - 所有 `.go` 生产代码、`migrations/`、`.github/workflows/`、`Dockerfile`/`docker-compose*.yml`、`scripts/deploy/` 与备份升级脚本 PR **必须**有 `woodpecker` 审查记录。
  - 作者不得自审：若 `woodpecker` 无独立 GitHub approval 权限，采用「`woodpecker` 留绑定 commit SHA 的结构化审查意见 + 非作者人类 reviewer GitHub Approve」双要件（详见 §7.4）。

### 2.3 统一 PR 描述模板（放入 `.github/pull_request_template.md` 或 PR 正文，由 `G-02`/`G-04` 落库）

> 注：若 `.github/pull_request_template.md` 新增，本模板全文适用；模板本身不含任何 `web/` 改动。

```markdown
## 任务与追踪
- 任务 ID：`G-XX / E-XX / B-XX / Q-XX / R-XX / S-01`（无任务卡的 P0/P1 缺陷填 Issue 编号）
- 关联 Issue / CR：<链接>（涉及 P3-8 时只填公网编号 `SEC-R1-P38-NN` 与脱敏结论，禁止贴私有原文）
- 基线 commit（origin/dev）：`<本分支 merge-base origin/dev 的完整 SHA>`

## 变更摘要
- 做了什么（3–6 条要点，聚焦行为变化而非逐文件流水账）：
- 明确**没有**做什么（边界确认）：`web/` 零改动（是/否，附 `git diff --name-only origin/dev...HEAD -- web/` 为空）；未触碰生产环境（是/否）

## 测试证据（必须贴真实命令与结果，不接受“本地跑过”四字）
- 本地/CI 执行命令与退出码：
  - `go build ./...` / `go vet ./...`：
  - `go test -count=1 ./...`：
  - 相关集成/真 PG 测试（注明 SQLite 还是 `TEST_DSN` PG，是否 `-count=2`）：
  - 黑盒 / 故障演练 / 脚本测试（对应 `tests/apie2e`、`tests/fault` 或脚本路径）：
- CI run 链接（本 PR head SHA 对应的 `ci` run，列出 7 个或 8 个必需检查状态）：
- 新增测试的“先红后绿”或反假绿验证证据（新护栏/防误清/故障脚本必填，附失败运行链接或负向命令输出）：
- 检索/评测指标（如涉及 `search.go`、RRF、阈值、改写、语料）：注明向量来源（合成基向量/确定性 mock/真实模型名）与 Recall@K/MRR/负例口径：

## 配置、迁移与兼容性
- 新增/变更环境变量或配置默认值（列出键名、旧默认、新默认、`.env.example`/`docker-compose.yml` 是否同步；禁止写真实密钥值）：
- SQL 迁移：
  - 是否新增 `migrations/schema_0007_*.up.sql`（或更新未占用序号）：□ 否 □ 是，文件名=`<...>`（命名正则与序号唯一自检已过）
  - `MIGRATION-FREEZE-SHA256-V1` 冻结清单校验结果（脚本输出全 OK）：
- 公开 HTTP / SSE / MCP / CLI 契约是否变化：□ 无 □ 有（说明向后兼容性，Swagger `docs/docs.go` 是否同步且无 `web/` diff）：
- 跨进程状态/并发语义是否变化：□ 无 □ 有（fencing、心跳、队列归属、幂等键说明）：

## 备份、升级与回滚方式
- 数据/升级前备份要求：□ 不涉及数据变更 □ 涉及不可逆变更（必须已具备 `R-01` 备份前提与验证证据）
- 回滚方式：□ 直接回退二进制/镜像兼容 □ 需 forward-fix 新迁移（禁止改旧 SQL） □ 需从备份恢复（写明 RPO 影响）
- 灰度/验证步骤（在隔离环境如何确认升级安全）：

## 风险点与审查请求
- 主要风险点与缓解措施：
- 若超过 400 行非生成有效 diff：无法拆分的理由 = `<必填，否则改拆小 PR>`；预期评审时长 =
- 是否命中强制方案评审触发条件（`docs/design/r1-guardrails.md` §6）：□ 否 □ 是 → 1 页设计说明位置（见下节链接）：
- `woodpecker` 审查记录（comment/review 链接 + 审查的 commit SHA）：`<审查后回填>`

## 合入前作者勾选（全部勾上才允许去掉 Draft / 请求合入）
- [ ] PR 目标分支正确（日常任务为 `dev`；发布/基线收敛按规程为 `main`/`dev`）且合并方式符合规程（日常任务 Squash，基线收敛与发布 Merge commit）
- [ ] 分支从最新 `origin/dev` 切出或已 merge 最新 `origin/dev`，无 `trae/agent-*` 提交混入，`web/` diff 为空
- [ ] 冻结迁移 SQL 零字节改动；无 `*.down.sql`；测试连接库名含 `_test`；无硬编码 `woodpecker-pg`/`woodpecker-redis` 操作
- [ ] 未引入 `continue-on-error: true`、跳过白名单外 `t.Skip`、降低断言阈值来“修绿”测试
- [ ] 密钥/凭据/内网私密 URL/私有报告原文未写入代码、提交信息、日志、测试快照或 CI artifact
```

---

## 3. 测试隔离与故障脚本安全规则

本节为**防误清共享数据、防多 run 互抢、防故障演练误伤宿主机/他组容器**的硬红线（对应 `RK-05`、`RK-06`、`RK-10`）。所有 `tests/apie2e`、`tests/fault`、Bash 测试脚本、`internal/testdb` 与 CI job 必须遵守。

### 3.1 命名空间与隔离矩阵（每次运行 / 每个团队环境必须独立）

| 资源维度 | 强制隔离规则 | 禁止事项（直接判失败） |
|---|---|---|
| **PG 数据库名** | **库名（database name）必须包含 `_test` 子串**（如 `woodpecker_test`、`woodpecker_test_r1_<run_id>`）；故障恢复演练在独立 PG 容器/独立库（如 `woodpecker_restore_test`） | 连接 `woodpecker`、`woodpecker_dev`、生产/共享默认库执行迁移、`TRUNCATE`、DDL 或故障写入 |
| **PG 实例/容器** | 优先**每次运行独立 PG 容器 + 独立数据卷**（镜像 `pgvector/pgvector:pg17`，需 `vector`、`pg_trgm` 扩展）；同一隔离 PG 实例内并行跑互不共享数据的套件时使用不同 `_test` 库名 | 多团队/多 run 共用同一个业务库名互相 `TRUNCATE`；把测试库指向 `docker-compose.dev.yml` 的 `woodpecker` 库 |
| **Redis** | 优先**独立 Redis 容器**；若同实例复用则使用独立 `REDIS_DB`（`0`–`15` 中选不冲突编号）且 `api` 与 `worker` 的 `REDIS_DB`/`REDIS_ADDR` 完全一致。**注意 asynq 队列隔离是硬约束：多 worker 消费同一队列的测试，不同测试环境之间绝不共用同一 asynq 队列 DB**，否则会互相抢任务（计划 E-01 明确红线） | 连接本机默认 `6379` 或 `docker-compose.dev.yml` 映射的 `6380`（容器 `woodpecker-redis`）跑故障停启或 `FLUSHALL`；用 `FLUSHALL` 清整个 Redis 实例代替按项目隔离键清理 |
| **uploads 暂存目录/卷** | 每次运行独立 `UPLOAD_DIR`（宿主机 `mktemp -d` 目录或独立 named volume）；API 与 Worker 若在同一测试环境内必须挂载**同一** `uploads` 卷（`docker-compose.yml:10` 契约），不同测试环境之间**绝不共享** uploads 卷 | 多个独立测试环境共用默认 `uploads_data` 卷或宿主 `./data/uploads`；测试直接读写生产/他人上传目录 |
| **Worker 标识 `WORKER_ID`** | 优先**留空**取容器 hostname（`docker-compose.yml:98` `WORKER_ID: ${WORKER_ID:-}`，`internal/config/config.go:504–510`），或显式设置包含 run 标识的唯一值（如 `r1-<run_id>-w1`）；不同环境 `WORKER_ID` 绝不相同 | **多副本 `WORKER_REPLICAS>1` 时在 `.env` 写死同一个显式 `WORKER_ID`**（`docker-compose.yml:109` 会把同一值传给所有副本，重启恢复按 `worker_id` 互杀在途任务，见 §4.4 架构师裁定） |
| **Compose project 名** | `COMPOSE_PROJECT_NAME` 必须匹配正则 **`^wp-r1-[a-zA-Z0-9_-]+$`**（例如 `wp-r1-e2e-<run>`、`wp-r1-rel02-<run>`、`wp-r1-restore-<run>`、`wp-r1-rcverify-<run>`）。Compose 项目名本身必须以 `wp-r1-` 开头 | 使用默认 project 名 **`woodpecker`**（`docker-compose.yml:13` 写死 `name: woodpecker`！测试编排必须显式覆盖 `COMPOSE_PROJECT_NAME` 或在测试 override compose 文件中设不同 `name:`）、`docker-compose.dev.yml` 默认 project、不带 `wp-r1-` 前缀的任何 project |
| **容器命名** | 不使用固定 `container_name`（让 Compose 生成 `<project>-<service>-<index>` 容器名），通过 label `com.docker.compose.project` 和 `com.docker.compose.service` 定位容器 | 在测试 compose override 中写死 `container_name`（会与并行 run 冲突，也会诱导脚本按容器名误杀） |
| **宿主机端口绑定** | 被测 HTTP API 与本地夹具端口发布到宿主机时绑定 **`127.0.0.1`**（compose `ports: ["127.0.0.1:<host_port>:<container_port>"]`），每次运行用空闲端口或动态分配；PG/Redis/mock 优先不发布宿主机端口，必须发布时只绑 `127.0.0.1` | 云机（尤其公网机 `47.108.65.68`）把 PG、Redis、mock-llm、Prometheus `/metrics` 或 `APP_ENV` 调试端口映射到 `0.0.0.0` 暴露公网；抢占默认开发端口 `8080`/`5433`/`6380` 造成撞车 |

### 3.2 严禁触碰的容器、project 与宿主机范围

1. **默认生产编排 project `woodpecker`**：`docker-compose.yml:13` 显式 `name: woodpecker`，其容器名通常为 `woodpecker-postgres-1`、`woodpecker-api-1`、`woodpecker-worker-1`、`woodpecker-nginx-1` 等。测试与故障脚本**严禁**对它执行 `stop`/`start`/`restart`/`kill`/`pause`/`unpause`/`rm`/`down` 或 `exec ... psql ... TRUNCATE`。
2. **`docker-compose.dev.yml` 固定开发容器**：`docker-compose.dev.yml:4,21` 写死了 `container_name: woodpecker-pg`（映射宿主 `5433`）和 `container_name: woodpecker-redis`（映射宿主 `6380`），数据卷名为其 project 下的 `pg_data`/`redis_data`。**严禁**故障脚本或测试清理对 `woodpecker-pg`/`woodpecker-redis` 做停启、清表、`FLUSHALL` 或删卷；也禁止测试 DSN 误连 `127.0.0.1:5433`/`6380` 的 dev 库（`.env.development` 提示 dev 用 `woodpecker_dev`，但 `docker-compose.dev.yml` 内建库名默认 `POSTGRES_DB: woodpecker`，两个名字都不含 `_test`，本就不该被测试连入！）。
3. **宿主机全局状态**：
   - **禁止**全局 `iptables`/`nft`/`pfctl` 规则、`tc` 全局 qdisc 或修改宿主路由表来模拟断网（会影响同机其它 project 和 SSH 连接）。网络故障只允许在**本 project 的容器网络命名空间内**操作（例如对已校验 label 的目标容器 `docker network disconnect/connect <本project网络> <目标容器>`，或使用 compose 内独立 sidecar `toxiproxy`/`tc` 只作用于目标容器 netns，并确保容器具备所需 cap 且仅限测试 override 开启）。
   - **禁止**向宿主 `/etc`、`/usr/local/bin`、`/var/backups` 写入测试文件（`R-01` `upgrade.sh` 测试必须在 `mktemp -d` + 临时 `PATH` 注入 mock `pg_dump`/`pg_restore`/`psql` 替身，安装/备份目录用仅限测试入口的环境变量覆盖）。
   - **禁止**停止宿主 Docker daemon、`systemctl stop docker` 或重启共享云机来模拟故障。

### 3.3 故障脚本启动前「双门禁 + label 精确匹配」硬校验（所有 `tests/fault` 与清理脚本必须内置）

所有会调用 `docker kill/pause/stop/rm/restart/exec`、`docker compose down`、`docker network disconnect` 的脚本，在**执行第一条写/破坏性命令之前**必须完成以下校验，任一失败立即非零退出（`sys.exit(2)` / `exit 1`）且不执行任何 `docker` 变更操作：

1. **环境变量门禁**：读取 `os.environ.get("COMPOSE_PROJECT_NAME", "")`，必须 `re.fullmatch(r"^wp-r1-[a-zA-Z0-9_-]+$", project)` 且不能等于 `woodpecker`；同时拒绝显式黑名单 `{"woodpecker", "default", "wp-r1-"}`。注意必须检查环境变量本身，不能只检查脚本参数，因为脚本常用 `docker compose` 子命令隐式继承环境变量 project。
2. **目标容器显式枚举（禁止全局模糊匹配）**：只允许通过 `docker ps -aq --filter "label=com.docker.compose.project=<project>"` 枚举**本 project** 的容器 ID（或按 service label 进一步筛选 `com.docker.compose.service=<service>`）。**严禁**硬编码 `woodpecker-pg`/`woodpecker-redis`、**严禁** `docker ps -q` 不加 label 过滤后按名字 grep `pg`/`redis`/`worker` 模糊匹配。
3. **逐容器 `docker inspect` label 复核**：对即将操作的**每一个**容器 ID 执行 `docker inspect`，断言返回 JSON 中：
   - `Config.Labels["com.docker.compose.project"] == project`（严格相等，非前缀模糊匹配）；
   - `Name` 不以 `/woodpecker-pg` 或 `/woodpecker-redis` 结尾，且容器 ID 非空。
   如任一容器不满足，立即中止整个脚本。
4. **数据库 DSN 二次复核（防连错库 `exec psql`）**：脚本内执行任何 SQL 前，若通过 `psql`/`python` 直连 PG，解析 DSN 的库名必须含 `_test`（如 `urllib.parse.urlparse` 后 `unquote(path.lstrip('/'))` 含 `_test`）；若通过 `docker compose exec -T postgres psql -U ... -d ...` 访问，必须同时校验 `COMPOSE_PROJECT_NAME` 门禁且显式传入 `-d <含 _test 的库名>`（因为 Compose 容器内默认 `POSTGRES_DB` 可能被配成不含 `_test` 的名字！E-01 环境默认库名就必须含 `_test`，例如 `POSTGRES_DB=woodpecker_test`）。

**Python 标准库最小安全门骨架（供后端/测试直接复用或等价实现，不引第三方包）**：

```python
import json, os, re, subprocess, sys

PROJECT_RE = re.compile(r"^wp-r1-[a-zA-Z0-9_-]+$")
FORBIDDEN_PROJECTS = {"woodpecker", "default", ""}
FORBIDDEN_NAMES = {"/woodpecker-pg", "/woodpecker-redis"}

def checked_project() -> str:
    p = os.environ.get("COMPOSE_PROJECT_NAME", "").strip()
    if p in FORBIDDEN_PROJECTS or not PROJECT_RE.fullmatch(p):
        sys.exit(f"FATAL: COMPOSE_PROJECT_NAME={p!r} 不匹配 ^wp-r1- 或为保留 project，拒绝执行故障操作")
    return p

def project_containers(service: str | None = None) -> list[dict]:
    p = checked_project()
    filters = ["--filter", f"label=com.docker.compose.project={p}"]
    if service:
        filters += ["--filter", f"label=com.docker.compose.service={service}"]
    ids = subprocess.check_output(["docker", "ps", "-aq", *filters], text=True).split()
    if not ids:
        sys.exit(f"FATAL: project={p} 下未找到目标容器，拒绝继续")
    out = []
    for cid in ids:
        meta = json.loads(subprocess.check_output(["docker", "inspect", cid], text=True))[0]
        labels = (meta.get("Config") or {}).get("Labels") or {}
        if labels.get("com.docker.compose.project") != p or meta.get("Name") in FORBIDDEN_NAMES:
            sys.exit(f"FATAL: 容器 {cid} label/name 校验失败，拒绝操作")
        out.append(meta)
    return out
```

### 3.4 `internal/testdb` 防误清、连接池与 skip 守门（`E-02` 验收对齐）

`DEV0` 现状缺口（行号已核实）：
- `internal/testdb/open.go:55–63` `OpenT` 在 PG 分支每次新建连接池且不注册 `t.Cleanup` 关闭（SQLite 分支在 `open.go:69–73` 有关闭）；
- `open.go:78–97` `openPostgres` 每次调用都执行 `database.Migrate(dsn)`；
- `internal/testdb/truncate.go:19–56` `TruncateAll` 直接对 `public` 下除 `applied_migrations` 外所有表执行 `TRUNCATE ... RESTART IDENTITY CASCADE`（当前无任何 `_test` 库名校验；现有防护仅有 `truncate.go:26–41` 清表前取消本库 `CREATE INDEX CONCURRENTLY ... ON CHUNKS` 并最多等 10s 以防 `40P01` 死锁——**该 CIC 取消保护必须保留，不得为了修连接池删掉**）；
- `internal/database/migrate_it_test.go:37–44` 在 `TEST_DSN` 为空或非 URL 时 `t.Skip`；`schema_parity_test.go:19` 的 `TestSQLiteSchemaCoversModels` 在 PG 下按设计跳过。

护栏要求：
1. **库名硬拦截**：在 `testdb` PG 打开/迁移入口和 `TruncateAll` PG 分支**之前**统一解析 DSN 数据库名（支持 `postgres://`/`postgresql://` URL 形式，兼容 query 参数与 `url.PathUnescape` 解码后的库名；若使用关键字 DSN 形式须安全解析 `dbname=`，解析不出库名一律视为不安全拒绝）：
   - 解码后的库名**不包含 `_test`** → `t.Fatal`（`OpenT`）或返回明确 error（`Open`/`TruncateAll`），拒绝执行迁移与清表。例：`postgres://u:p@host:5432/woodpecker` 拒绝，`.../woodpecker_test` 与 `.../woodpecker_test_r1` 放行，`.../woodpecker%5Ftest` 解码后含 `_test` 放行（需测试覆盖）。
   - 临时豁免：仅当显式设置专用确认环境变量（如 `TESTDB_ALLOW_NON_TEST_DB=I_KNOW_THIS_IS_NOT_SHARED` 固定短语，具体名由 `E-02` 定并文档化）且经测试负责人知情时才放行；**CI、Makefile 与默认开发脚本一律不设该变量**，豁免单测只验证显式变量路径本身。
2. **连接生命周期与迁移去重**：进程内按规范化 DSN 用 `sync.Once` 执行一次 `database.Migrate`（注意并发错误共享：`Once` 内保存 `err` 供后续调用返回，避免首次失败后后续静默跳过迁移）；`OpenT` PG 分支注册 `t.Cleanup` 关闭该次返回的 `*sql.DB`（或采用进程级共享受控池、`TestMain` 统一关闭并在 `E-02` 方案中明确，避免后台 fire-and-forget HNSW CIC 在池关闭后刷 `sql: database is closed` 噪音或 panic——具体选型按 §6 由 Arc 审 `E-02` 设计）。验收目标：`go test -tags=integration -p 1 -count=2 ./...` 在真 PG17 上 0 死锁、0 `too many clients`、连接数不随用例线性增长。
3. **PG skip 白名单守门（`scripts/check_pg_test_skips.py`）**：
   - 用 `go test -json` 输出流判定；shell 必须 `set -o pipefail`（若 `go test ... -json | tee result.jsonl` 不接 pipefail，`go test` 非零会被 `tee` 的 0 吞掉造成假绿！验收必须包含「测试故意失败但输出经 tee 时 job 仍失败」负向验证）。
   - 配置合法 URL `TEST_DSN` 且系统有 `git`（用 `git --version` 确认）时，**唯一允许的顶层测试跳过是 `TestSQLiteSchemaCoversModels`**；凡 `Action == "skip"`：若带 `Test` 字段且不在白名单内 → 非零退出；若不带 `Test` 字段（package 级 skip）→ 一律非零退出。`TestSQLiteSchemaCoversModels` 若在白名单内也要求其余所有用例真实执行。守门脚本先核对是否设置合法 `TEST_DSN`（不含 `_test` 或非 URL 直接报错）。

### 3.5 环境配置、密钥、出站与代理安全基线（E-01 / B-07 对齐）

- **生产模式与强随机密钥**：共享/公网隔离测试环境统一 `APP_ENV=production`、`BOOTSTRAP_MODE=env`（或按测试用例临时指定 `web`/`disabled` 的专用新库实例），`JWT_SECRET` 与 `ENCRYPTION_KEY` 用 ≥32 字节随机量的**纯 hex 或 base64url（无 `#`、引号、首尾空格、换行）**生成（`openssl rand -hex 32`），`BOOTSTRAP_SYSADMIN_*`/`BOOTSTRAP_TENANT_ADMIN_*` 密码强随机。`ENCRYPTION_KEY` 经 SHA-256 归一化派生 AES 密钥（`internal/crypto/aesgcm.go:17–25`），环境变量多一个尾部换行会改变派生密钥——容器 `environment` 注入优先于易解析出错的 `.env` 拼接，并实测跨重启解密成功。生产模式下长度 <16 字节或含 `CHANGE_ME` 的密钥必须启动非零退出（`config.go:26–35,486–493`）。
- **禁用弱口令种子**：任何公网或跨人共享环境不得使用 `root/root`、`password8`；CI 黑盒测试用 `openssl rand` 生成密码并先用 `::add-mask::` 写入 GitHub Actions 日志脱敏，再写 `$GITHUB_ENV`，测试内走真实登录 + `AUTH_007` 强制改密流程。`ENCRYPTION_KEY`、密码等只放权限 `0600` 的临时文件或内存变量，测试结束后清理，不进日志/报告/artifact。
- **可信代理 `TRUSTED_PROXIES`**：测试客户端直连 API（不经 nginx/反代）时 `TRUSTED_PROXIES` **必须置空**（防伪造 `X-Forwarded-For` 绕过 IP 限流，`internal/handler/router.go:114–118` 已按配置 `SetTrustedProxies`）。经反代测试时只填实际反代地址/最小受控子网，且确认反代**覆盖**而非追加 `X-Forwarded-For`。注意 `docker-compose.yml:65` 给 `api` 默认配了宽 RFC1918 网段，因此直连 override compose 必须显式写 `TRUSTED_PROXIES: ""` 覆盖它。
- **出站 `FETCH_ALLOW_CIDRS` 最小放行**：需要本地 HTTP Git/URL 夹具时，**API 与 Worker 两端**一致设置精确夹具 CIDR（如 `127.0.0.1/32` 或夹具容器 IP `/32`），**禁止 `0.0.0.0/0`**。即使配置了放行，`169.254.0.0/16` 链路本地（云元数据 `169.254.169.254`）、未指定地址与组播地址仍在 `netguard` 无放行口子（`internal/netguard/policy.go:13–17,68–79`），测试不得试图为测元数据而改 `netguard` 红线。私有模型 `PublicEgressOnly` 禁止内网/HTTP（`modelcfg.go:979–988`），所以测试用 loopback `mock-llm` 只能由平台管理员配置为**系统模型（`owner_user_id IS NULL`）**。
- **模型外发合规**：测试/评测调用外部模型 API 时，**严禁**把私有 `md/` 安全评审报告、`.env`、真实密钥、未批准私有代码作为输入发送（计划 Q-02 硬前置第 3 条）；黑盒测试用哨兵假 key（如 `sk-r1-sentinel-<uuid>`）验证日志/响应/审计 `detail` 零明文泄露。
- **清理安全**：执行 `docker compose down -v` 前必须重新跑 §3.3 的 `checked_project()` 校验并确认该 project 数据卷无需保留；脚本内禁用不带 project 限定的 `docker system prune -af --volumes` 或 `docker volume prune`（会删其它 project 卷！）。

---

## 4. 后台任务参数安全关系

本节给出后台心跳、僵尸回收、排队清扫与生成占位超时的**代码真实实现口径、安全比例公式与演练推荐参数**，防止故障演练把正常任务误杀、或因 sleep 拍脑袋导致测试假红/假绿。

### 4.1 代码现状参数与实现位置（均已核对 `DEV0`）

| 参数 / 机制 | 代码位置（`DEV0`） | 默认值与运行规则 |
|---|---|---|
| 摄取任务心跳间隔 `heartbeatInterval` | `internal/worker/pipeline_zombie.go:10–15`；`heartbeatLoop` 在 `122–138` | 包级变量 `heartbeatIntervalDefault = 30 * time.Second`（生产恒为 30s，测试可在包内注入）。**进入循环立即写一次心跳**再每 30s tick（`122–128`）。注释明确要求心跳间隔必须是 `WorkerZombieTimeoutMinutes` 的 **1/5 以下**（`11`） |
| 僵尸任务超时 `WORKER_ZOMBIE_TIMEOUT_MINUTES` | `internal/config/config.go:47–49,178,332`；`run.go:69`；`pipeline_zombie.go:21–36` | 默认 `DefaultWorkerZombieTimeoutMinutes = 5`（分钟）。超时基准为 `COALESCE(heartbeat_at, started_at, created_at) < cutoff`（`internal/repo/document.go` `FailStaleTasks` 路径，`doc_fake.go:1002` 同口径注释） |
| 僵尸周期清扫间隔 `WORKER_ZOMBIE_SWEEP_MINUTES` | `config.go:51–54,181–184,333`；`run.go:76–81`；`pipeline_zombie.go:17–19,54–74` | 默认 `DefaultWorkerZombieSweepMinutes = 2` 分钟（=4 个心跳周期）。`RunSweeper` 用 `time.NewTicker(p.sweepInterval)` 触发 `sweepRunningZombies`；**`<=0` 关闭 `RunSweeper`**（`run.go:76` 打 WARN 不启动 goroutine），此时心跳超时的 running 僵尸只能靠 worker 重启 `RecoverStartup` 回收（除非显式调 `SweepZombies`） |
| 排队超时 `WORKER_QUEUED_TIMEOUT_MINUTES` 与独立 `RunQueuedSweeper` | `config.go:56–59,186–188,334`；`run.go:70,84`；`pipeline_zombie.go:76–100` | 默认 `DefaultWorkerQueuedTimeoutMinutes = 120` 分钟。**独立清扫循环 `RunQueuedSweeper` 不受 `WORKER_ZOMBIE_SWEEP_MINUTES` 开关影响（PR #15 P2-13）**：只要 `queuedTimeoutMinutes > 0`，`run.go:84` 始终启动它，且**tick 间隔在 `pipeline_zombie.go:83` 硬编码为 `time.Minute`（1 分钟，不可由配置改变）**；`queuedTimeoutMinutes <= 0` 时关闭 |
| 启动恢复 `RecoverStartup` | `run.go:67–71`（在 `SetWorkerID` 之后、清扫循环启动之前调用）；`pipeline_zombie.go:102–117`；`internal/repo/document.go:483–496` | 调用 `FailZombieTasks(ctx, p.workerID, p.zombieTimeoutMinutes)`，匹配条件为 **`(worker_id = ? AND status = running) OR (status = running AND lease < cutoff)`**（`document.go:491`）——**第一分支只看 `worker_id` 相等，不检查心跳新鲜度** |
| 失败重试退避 | `internal/worker/pipeline.go:344` | `retryDelays = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute}`（3 次重试延迟累计约 12.5 分钟，外加每次执行时长）。`asynq` 入队 `MaxRetry(0)` 不自动重投（`pipeline.go:211` 注释），重排由业务代码处理 |
| 消息生成/续写占位超时与租约心跳 | `config.go:61–63`（`DefaultChatContinuingTimeoutMinutes`，默认 30 分钟）；`internal/service/chat_ask.go:198–201` | `CHAT_CONTINUING_TIMEOUT_MINUTES` 默认 30 分钟；生成期间租约心跳间隔取 `continuingTimeoutMinutes * time.Minute / 3`（默认 10 分钟；若 `<=0` 回退 `30s`，`chat_ask.go:198–201`），心跳用 `context.WithoutCancel` + 5s `persistTimeout` 写库（`chat_ask.go:209`） |

### 4.2 30s 心跳与僵尸超时/清扫窗口的安全比例公式

定义：
- 心跳周期 `H = 30s = 0.5min`（不可配）；
- 僵尸超时阈值 `Z = WORKER_ZOMBIE_TIMEOUT_MINUTES`（整数分钟）；
- 僵尸清扫周期 `S = WORKER_ZOMBIE_SWEEP_MINUTES`（分钟，`S > 0` 时周期清扫运行）。

**必须同时满足以下硬约束**：

1. **防误杀约束（健康 worker 绝不能被判僵尸）**：
   - 代码注释硬规则 `H ≤ Z/5`（`pipeline_zombie.go:11` 写「必须是 1/5 以下」，即 `Z ≥ 5H`；`config.go:178` 写「建议 ≥5 倍」）。
   - 代入 `H = 0.5min` 得理论下限 `Z ≥ 2.5min`。由于 `WORKER_ZOMBIE_TIMEOUT_MINUTES` 是整数分钟且还需容忍一次 DB 短暂抖动/调度延迟，**工程硬规则定为 `Z ≥ 3`（即至少 6 个心跳周期）**。
   - **禁止**跨进程/容器演练把 `Z` 设为 `1`（仅 2 个心跳周期）或 `2`（仅 4 个心跳周期，低于 5 倍安全下限）：一次慢 GC、DB 短暂锁等待或 CPU 抖动就可能让健康任务被其它实例 `FailStaleTasks` 误杀，制造假故障或脏数据。
2. **清扫生效约束**：
   - 正常测试 `S > 0` 且推荐 `S` 大于心跳周期 `0.5min`（`pipeline_zombie.go:18` 注释说明周期大于心跳间隔可避免同一批任务被反复判定；`S=1min` 为 2 个心跳周期，满足要求且是整数分钟最小推荐值）。
   - 专门测试 `S <= 0`（关闭僵尸清扫）时，必须清楚其后果：**running 僵尸不会被后台周期回收**，只会保留 `queued` 清扫（见下）；此类用例不能断言 running 僵尸在无重启情况下按周期回收成功，应改为验证「重启触发 `RecoverStartup`」或验证 PR #15 P2-13 的「`queued` 独立回收不受 `S<=0` 影响」（`REL-03`）。
3. **收敛时间窗口公式（断言超时必须大于理论最坏窗口，而不是盲 sleep 固定秒数）**：
   - 对 `pause`（假死、停止心跳）场景：最坏情况下任务恰在被 pause 前刚写完一次心跳，需要等满 `Z` 分钟过期；`RunSweeper` 是固定频率 ticker 而非事件驱动，过期点距下一次 tick 最坏还要等近 `S` 分钟。
   - 因此从 `docker pause`（或心跳停止）到任务被后台清扫回收的**理论最坏耗时 ≈ `Z + S` 分钟**，外加 DB 事务执行与轮询观测延迟。
   - **测试轮询超时上限规则**：采用带间隔的条件轮询（例如每 5–10s 查一次 API/DB 状态）断言「在窗口内收敛为预期终态」，窗口上限设为 **`≥ (Z + S) + 余量`**。对推荐值 `Z=3, S=1`：理论上限 `4min`，**建议轮询超时设为 `5.5–6min`（至少 ≥5min）**，验收记录真实收敛耗时（如 3m40s），不得为了把报告数字压小而在 4 分钟整还没触发 sweep 时提前判失败。
   - **验收硬指标是「在窗口内收敛且最终无脏写」**，不是「必须在 X 秒内完成」（计划 `B-05 REL-02` 明确记录真实分钟级 RTO）。

### 4.3 演练推荐参数表与适用场景

| 场景 / 演练 | `WORKER_ZOMBIE_TIMEOUT_MINUTES` (`Z`) | `WORKER_ZOMBIE_SWEEP_MINUTES` (`S`) | `WORKER_QUEUED_TIMEOUT_MINUTES` (`Q`) | 参数安全核对与断言等待窗口 |
|---|---:|---:|---:|---|
| **日常测试 / CI 默认基线（不测超时收敛）** | `5`（或生产默认） | `2`（默认） | `120`（默认，或测试库隔离用 `30` 以上避免正常退避误判） | `5min` = 10 个心跳周期（最稳）；`S=2min` = 4 个心跳周期；`Q` 必须显著大于 `retryDelays` 最大重试跨度（约 12.5 分钟 + 执行时间），防止把正常退避重试中的 queued 任务误回收 |
| **僵尸与唤醒迟到写演练（`REL-02`）推荐演练值** | **`3`** | **`1`** | `3`（或保持默认；非本演练焦点时不主动压小） | `Z=3min` = 6 个心跳周期（≥5 倍安全比）；`S=1min` = 2 个心跳周期。pause 后僵尸回收轮询窗口设 **≥5min（建议 5.5–6min）**；`unpause` 后旧实例迟到写 fencing 断言轮询窗口另设 **≥2min** 观察无脏写（防迟到写异步落库，不能 unpause 后立刻查一次就过） |
| **Redis 中断假 `queued` 与 `S<=0` 解耦演练（`REL-03`）** | `5`（running 清扫用默认即可） | **`0` 或 `-1`**（专门验证 `WORKER_ZOMBIE_SWEEP_MINUTES<=0` 时关闭 running 清扫） | **`3`** | 只要 `Q=3 > 0`，`RunQueuedSweeper` 仍每 **1 分钟** tick（`pipeline_zombie.go:83`）；假 queued 回收理论最坏窗口 `Q + 1min = 4min`，**验收等待窗口必须预留 ≥5 分钟**（与计划 `REL-03` 硬指标完全一致）。测试必须确认日志出现 `WORKER_ZOMBIE_SWEEP_MINUTES<=0` 警告而**没有** `WORKER_QUEUED_TIMEOUT_MINUTES<=0` 警告 |
| **Worker 崩溃恢复（`REL-01` `SIGKILL`）** | `3`（加快跨实例归属变化时的兜底） | `1` | `3`（默认亦可） | worker-1 被 `kill` 后重启/被 worker-2 兜底：按归属恢复（`worker_id` 相同）立即清理同归属残留，跨实例时间兜底最坏 `Z+S=4min`；轮询窗口同样 ≥5min。断言 **worker-2 自己在跑的任务（不同 `WORKER_ID` 且心跳新鲜）不被误标失败** |

补充规则：
- 包内 Go 单测若需秒级验证超时，可用包内测试注入口（`SetZombieSweepInterval(d)`，`pipeline.go:182–183`；同包可改 `heartbeatInterval` 变量，`pipeline_zombie.go:15`），但**必须同步按比例缩小心跳间隔（`H_test < Z_test/5`）并在测试结束恢复全局变量**（防包内后续测试污染）；外部跨进程黑盒/`tests/fault` 不得假设能改 Go 包变量，只能用上面的环境变量安全值。
- `CHAT_CONTINUING_TIMEOUT_MINUTES` 若专项缩短（如测占位超时回收），同样须满足租约心跳间隔（`timeout/3`）显著小于占位超时阈值（默认 10 分钟心跳 vs 30 分钟超时），轮询回收窗口预留至少 1 个清理周期余量，不与摄取任务心跳参数混为一谈。

### 4.4 架构师专项裁定：`REL-05` 重复显式 `WORKER_ID` 的预期行为（回应计划未决项）

计划 `B-05 REL-05` 提出：「两个 worker 若被人为配成相同显式 `WORKER_ID` 时的行为——先由架构师确认预期（启动告警/拒绝或仅文档约束），测试与文档一致」。架构师核查 `DEV0` 代码后裁决如下：

- **代码事实（已核实）**：`RecoverStartup` → `FailZombieTasks` 的 SQL 条件为 `(worker_id = ? AND status = running) OR (status = running AND COALESCE(heartbeat_at, started_at, created_at) < cutoff)`（`internal/repo/document.go:489–494`；`FakeDocRepo` `doc_fake.go:855–863` 同为 `own || stale` 口径）。即：**只要 `worker_id` 等于本进程 ID，启动恢复会无条件把该 `worker_id` 下所有 `running` 任务置 `failed`**，不看心跳是否新鲜。因此两个不同存活容器若被显式配成同一个 `WORKER_ID`（典型场景：在 `.env` 写 `WORKER_ID=worker-1` 同时设 `WORKER_REPLICAS=2`，`docker-compose.yml:98` 会把同一值注入两个副本），任一进程启动/重启都会把另一健康进程正在处理的任务置失败并可能连带置失败文档（`document.go:518–529`）。现有 `TestPipelineRecoverStartupKeepsLiveHeartbeat`（`pipeline_workerid_test.go:145–158`）只覆盖了 `worker_id` **不同**的活任务保护，未覆盖同 `worker_id` 双活。
- **为什么既不选「仅文档约束」也不简单选「心跳未过期则拒绝启动」**：
  - 「仅文档约束」会默许真实的双活互杀数据一致性缺陷，与计划「若发现旧实例仍能双写/互杀记为缺陷并修复」的方向冲突；
  - 「发现同名新鲜心跳任务就拒绝启动」虽然防互杀，但**正常容器崩溃后秒级重启**时，前任任务最后一次心跳可能才过去几秒（远未过期），会把正常自恢复误判成「存在另一个同名活进程」而拒绝启动，形成 `restart: unless-stopped` CrashLoop，破坏 `REL-06` 重启恢复语义。
- **架构师裁定方案（推荐 R1 实施，最小且不破坏现有接口/迁移）**：在 **Worker 组合根装配处（`internal/worker/run.go` 调用 `pipeline.SetWorkerID` 前）** 将传入的实例归属标识归一化为**包含宿主机/容器 hostname 的唯一值**：
  - 规则：取 `os.Hostname()`（取不到时回退进程启动随机短 UUID 并打 WARN），内部归属 ID = `<cfg.WorkerID 非空则取 cfg.WorkerID，否则直接取 hostname>`，**若 `cfg.WorkerID` 显式非空且不等于 hostname，则组合为 `<cfg.WorkerID>@<hostname>`**（例如显式 `worker-1` + 容器 hostname `abc123` → `worker-1@abc123`）；总长度按 `ingest_tasks.worker_id VARCHAR(100)`（`schema.up.sql:350`、`model/document.go:107`）限制在 **100 字节内**——超出时先截断配置前缀保留 `@<hostname>`（hostname 本身过长时再对整体取尾部 16 字节 SHA-256 hex 后缀保证唯一性），严禁切断 UTF-8 多字节字符产生乱码。
  - 保持 `Pipeline.SetWorkerID` 与 `RecoverStartup` 接口语义不变（`SetWorkerID` 继续原样保存传入字符串，`pipeline_workerid_test.go` 中 `SetWorkerID("worker-a")` 断言 `"worker-a"` 的既有单测**无需改断言继续通过**）；归一化逻辑放在 `run.go` 或其小型 helper（附独立单测）中。
  - 当显式配置了非空 `cfg.WorkerID` 且因组合发生变化时，启动打一条结构化 WARN：`worker_id 已附加实例标识以避免多副本显式 WORKER_ID 重复导致互杀`（含原始 `WORKER_ID` 与最终实例标识，不含敏感信息）。
  - 同容器/同 Pod 重启 hostname 不变 → 归一化后的 `worker_id` 不变 → `RecoverStartup` 依然能正常回收本实例前任残留（秒级重启不回归）；不同容器 hostname 不同 → 即使人为显式配了相同 `WORKER_ID`，二者内部归属 ID 也不同 → **根除互杀**。跨主机裸机部署若 `hostname` 和显式 `WORKER_ID` 同时撞车属极端运维错误，运维文档继续要求 `WORKER_ID` 全局唯一。
- **`REL-05` 对应测试断言口径**（后端与 QA 按此对齐，如实施上述方案）：
  1. compose `WORKER_REPLICAS=2` 且 `WORKER_ID` 留空：两个 worker 各 50 个并发小文档摄取全收敛、chunk 无重复（既有要求）；
  2. 显式设置两个**不同** `WORKER_ID`（如 `r1-w-a`、`r1-w-b`）同样全收敛、归属隔离；
  3. 人为把两个容器显式 `WORKER_ID` 配成**相同值** `dup-worker`：两者均能正常启动提供消费（不 CrashLoop、非拒绝一切服务），日志出现 `worker_id` 附加实例标识的 WARN；重启其中一个容器时，**另一个容器正在运行的任务不被误标 `failed`**，全部文档最终收敛到合法终态且无重复 chunk；若代码评审决定不采纳后缀派生而改其它方案，须按 §6 写 1 页设计说明经 Arc 批准并同步更新本节与测试口径（禁止无设计直接默许互杀）。

---

## 5. mock 与测试控制接口边界

本节是 `E-03` 的 **D2 12:00 原则结论**（供后端 B 立即并行编码；D2 15:30–16:00 正式接口评审会在此原则结论上确认细节并填写《mock 接口评审结论模板》`docs/design/r1-mock-review-template.md`）。

### 5.1 包引用与生产组合根硬隔离（不可绕过的红线）

- **`internal/mockllm` 只允许**被以下目标引用：
  1. 独立测试工具二进制 **`cmd/mock-llm`**（当前唯一生产外引用方，`cmd/mock-llm/main.go:10`）；
  2. Go 测试文件（`*_test.go`，如 `internal/mockllm/mockllm_test.go`）或明确 `integration` build tag 下的测试辅助包（不得被非测试 `.go` 文件 import）。
- **严禁被生产二进制引用**：`cmd/server`（含其传递依赖 `internal/wiring`、`cmd/server/main.go`）和 `cmd/adminctl` **一律不得直接或间接 import `internal/mockllm`**。测试故障/观测开关不得做成 `cmd/server` 的启动参数或生产配置项（例如不得在 `cmd/server` 加 `--mock-mode` 或 `APP_MOCK_LLM=true` 走 `mockllm` 包内实现——`server` 测试时通过把**系统模型配置的 Base URL 指向外部运行的 `cmd/mock-llm` HTTP 地址**来接入 mock，走与真实模型完全一致的 OpenAI 兼容 HTTP 出站路径！这才能保证黑盒测试覆盖真实 `internal/llm` HTTP/SSE/超时/错误处理链路）。
- **CI 或验收脚本强制断言**（`E-03` 验收硬项）：
  ```bash
  # 期望两个命令输出均为空（不在 shell 直接依赖 grep 退出码，避免误判）：
  if go list -deps ./cmd/server | grep -q 'woodpecker/internal/mockllm'; then
    echo "FAIL: cmd/server 依赖了 internal/mockllm" >&2; exit 1
  fi
  if go list -deps ./cmd/adminctl | grep -q 'woodpecker/internal/mockllm'; then
    echo "FAIL: cmd/adminctl 依赖了 internal/mockllm" >&2; exit 1
  fi
  ```
  （架构师在 `DEV0` 归档目录实测 `go list -deps ./cmd/server` 当前**不包含** `mockllm`，`go list -deps ./cmd/mock-llm` 包含 `woodpecker/internal/mockllm`。）

### 5.2 监听地址、控制端点与网络安全边界

| 边界项 | 默认状态（安全默认） | 测试环境显式开启规则 | 禁止事项 |
|---|---|---|---|
| **监听地址 `-addr`** | `127.0.0.1:9999`（`cmd/mock-llm/main.go:14` 现状默认即为回环地址，**保持不变**） | 同机进程/CI runner 直接跑：保持 `127.0.0.1:<port>`。容器化测试（mock 在独立容器或 API/Worker 在容器内需访问）可显式传 `-addr 0.0.0.0:<容器内端口>`，但 compose `ports` 映射到宿主机时**必须写 `"127.0.0.1:<宿主端口>:<容器端口>"`**，不映射宿主机端口仅在 compose 内网可达更优 | 在公网云机（如 `47.108.65.68`）将 mock 端口映射到 `0.0.0.0` 或放通安全组公网入站；测试 mock 监听与生产 API 冲突的固定端口导致误连 |
| **测试观测/控制端点 `/_test/*`** | **默认关闭**（未显式开启时返回 `404`，不暴露任何请求内容或计数）且设计上只允许 loopback/测试 run 访问。符合计划 G-02「默认仅监听 `127.0.0.1` 或由显式测试 flag 开启」 | 需使用统计/ring buffer 观测时，由测试编排显式传入测试 flag（建议 `-enable-test-api`）或环境变量（如 `MOCK_LLM_ENABLE_TEST_API=1`）开启。**容器拓扑注意**：若 Python 测试从宿主机经发布端口访问容器内 mock，mock 看到的 `RemoteAddr` 是 docker bridge 网关 IP（如 `172.x.0.1`）而非 `127.0.0.1`——因此不能简单硬编码「非 127.0.0.1 一律拒绝 `/_test/*`」，正确做法是「**默认关闭 + 显式测试 flag 开启 + 不映射公网端口（仅 `127.0.0.1` 宿主机绑定或纯容器内网）+ `reset` 按 run 前缀隔离**」 | 生产 `docker-compose.yml` 或 release 交付物中包含 `mock-llm` 服务或默认开启 `/_test/*`；`POST /_test/reset` 无 run/前缀参数直接清空全局全部计数导致并发测试互相清零（见 §5.4） |
| **认证与 TLS** | 与现有 mock 一致：**不校验 API Key**（`internal/mockllm/mockllm.go:6` 包注释明确），仅 HTTP | 测试模型条目填任意非空假 key（如 `mock` 或 `sk-r1-sentinel-<uuid>`），证明 mock 不校验 key 且不会泄露真 key | 为「像真模型」给 mock 加真实密钥校验而引入密钥配置漂移；在 mock 日志打印请求 `Authorization` 头 |
| **并发安全** | `httptest`/多 goroutine 并发请求安全 | 所有计数器、prompt ring buffer、故障模式计数状态必须用 `sync.Mutex`/`sync.RWMutex` 或 `atomic` 保护，`go test -race ./internal/mockllm` 必须通过 | 用普通 `map` 无锁并发写导致 `fatal error: concurrent map writes` |

### 5.3 向后兼容与模型名触发约定（防拼错假绿 + 防并发串扰）

1. **向后兼容硬约束**（`E-03` 验收第一条）：
   - 现有默认模型名 **`mock-chat`、`mock-embedding`** 的既有行为与响应格式**保持不变**：
     - `mock-chat`：非流式返回 `ChatAnswer = "啄木鸟冒烟：这是 mock 模型的确定性回答 [1]。"`（`mockllm.go:19`）；流式两段 delta 输出同样文本 + `finish_reason:"stop"` + `data: [DONE]\n\n`（`mockllm.go:65–103`），包含关键词「啄木鸟冒烟」和 `[1]`；
     - `mock-embedding`：对任何文本返回固定 1024 维 `v[0]=1` 向量（`unitVector()`，`mockllm.go:149–153`）；
     - 默认 rerank 模型（现状按 `model` 字段不区分名字固定递减）：维持 `index=i, relevance_score=1.0-i*0.01` 默认行为或仅对新后缀模型名启用新行为（`E-03` 选定的方案须保证现有调用方不受影响）。
   - **`internal/mockllm/mockllm_test.go` 原有测试不改断言仍全绿**（`mockllm_test.go:38` 明确断言 `vecs[0]` 等于 `vecs[1]` 固定向量——**绝不能把 `mock-embedding` 默认改成非均匀向量**，否则这条原测试就会红！可区分向量必须用**新模型名**如 `mock-embedding-distinct` 启用）。同理原 `ChatAnswer` 关键词不能被默认改掉，因为 `mockllm_test.go:29–30` 断言包含「啄木鸟冒烟」和 `[1]`。
2. **模型名编码约定（推荐裁决方案，D2 评审确认后写入评审结论）**：采用 **`<base-model>--<mode>` 双连字符后缀**（或 D2 评审一致选定的其它显式分隔符，全仓统一一种），解析规则必须严格：
   - 模型名不含 `--` → 使用默认/基础模式（原行为）；
   - 模型名含 `--` → 以**最后一个** `--` 为界拆成 `base` 与 `mode`：`base` 必须属于已声明支持的模型基名白名单（chat 基名如 `mock-chat` 及 `E-03` 声明的向量模型基名 `mock-embedding`、rerank 基名如 `mock-rerank` 等），`mode` 必须严格等于已注册的**模式枚举常量**之一（精确字符串匹配，区分大小写）；
   - **未知模型名或未知/拼错 mode 后缀：返回 HTTP 400 或 404（OpenAI 风格错误体 `{"error":{"message":"unknown model or mock mode","type":"invalid_request_error","code":"model_not_found"}}`），严禁静默回退到默认正常行为！**
     - 为什么这是硬要求：如果测试把 `mock-chat--bad-citation-once` 误拼成 `--bad-citation-onces` 而 mock 悄悄回退成正常 `[1]` 回答，`B-04` 的「触发越界后收到 1 次 `reset`」测试就会因为根本没触发越界而莫名其妙失败，或者更糟——在「不应触发越界」类测试里**假绿**。显式报错让模型名配置错误在第一秒暴露。
   - 「不同模型名/模式同一时刻互不串扰」：模式选择是**按请求 `model` 字段无状态决定**的（每个请求自己携带 `model` 字符串解析 mode），不设置全局可变的「当前故障模式」单例状态——因此不同模型条目并发调用互不影响。跨请求的序列状态（如 `bad-citation-once` 第几次）必须按**隔离键**存储（见下），绝不存进程级单个计数器。
3. **OpenAI 兼容协议与客户端契约对齐**（基于 `DEV0` `internal/llm/openai.go` 实测源码）：
   - **chat 流式**：`Content-Type: text/event-stream`、`Cache-Control: no-cache`，每个 chunk 以 `data: <json>\n\n` 写入并**每帧立即 `Flush()`**；正常结束包含 `finish_reason:"stop"` 帧与 `data: [DONE]\n\n`（`openai_test.go:48–50`）。生产 `ChatStream`（`openai.go:201–278`）发送 `stream:true`、`stream_options.include_usage:true`、messages 为 `[{role:"system",content:System},{role:"user",content:Prompt}]`；mock 解析请求体时应读取 `messages`（兼容 `role: system/user/assistant` 数组提取 prompt 供记录）而不是假设 `prompt` 顶层字段（现有 `chatRequest` 只解了 `model`/`stream`，`mockllm.go:37–40`，记录 prompt 需扩展结构体解析 `messages`）。
   - **chat 非流式**（模型「测试连接」按钮 `TestChat` 走非流式 `CreateChatCompletion`，`openai.go:411–418`）：必须返回 `choices[0].message.content` + `finish_reason:"stop"` 的 `chat.completion` JSON（现有 `mockllm.go:49–62` 已实现）。故障模式对非流式请求的行为必须明确（推荐：`pretoken-stall` 对非流式直接返回 HTTP 504/500 而非无限挂起，防止模型配置「测试连接」卡死 UI；`embedding`/`chat` 5xx 故障模式对 `TestEmbedding`/`TestChat` 同样返回 500，使「测试连接」如实反映模型不可用）。
   - **embedding**：OpenAI `{"object":"list","data":[{"object":"embedding","index":i,"embedding":[...]}],"model":...}`；生产 `Embed` 校验 `len(resp.Data) == len(texts)`、`index` 在范围内且整批维度一致（`openai.go:308–330`）。**维度期望的真实规则（极易踩坑，已核实 `openai.go:180–187,296–303,312–329`）**：只有当模型条目 `params` 显式配置了正整数 `dimensions`（或别名 `dims`）时，客户端才向请求体发送 `dimensions` 并以它为期望维度 `actualDims`；若 `params` 未配置 `dimensions`，客户端会把**第一条返回向量的长度**当作 `actualDims`（只拒绝 0 维空向量或批内长度不一致）！同时 `chunks.embedding` 在 PG 中是不限定维度的 `vector` 列（`schema.up.sql:245` `embedding vector NOT NULL`，`schema_0001` 改为 `TYPE vector` 并用 `embedding_dim` 列记录维度），`mockllm.go:20` 注释里写的 `vector(1024)` 已过时。因此 **wrong-dimension 故障模式**必须分两种请求情况确保稳定触发 `ErrBadResponse` 而不是「默默写入另一个维度的向量成功入库」：
     1. 请求 JSON 带非零 `dimensions` 字段（测试模型条目已配 `params.dimensions`）→ 返回 `len(data)==len(input)`、`index` 正确但长度统一为 **`dimensions` 以外的值**（如请求 `1024` 时返回 `512`）→ 命中 `openai.go:324` 期望维度不一致；
     2. 请求 JSON 不带 `dimensions`（`params.dimensions` 未配置）→ 若 `len(input) >= 2`，返回**批内长度不一致**向量（如 `index=0` 长度 1024、`index>=1` 长度 768）→ 命中 `openai.go:324` 批内不一致；若 `len(input) == 1`（如单条查询向量化），返回 `index=0` 的 **0 维空向量 `[]`** → 命中 `openai.go:319–321` `got == 0` 空向量错误（返回非 0 任意长度都会被当作合法 `actualDims` 接受！）。
     另外 E2E 配置 embedding 测试模型条目时建议显式设置 `params.dimensions`（如 `1024`），让维度故障断言简单直观；测试 wrong-dims 的黑盒场景必须确认检索/摄取确实返回了维度类错误（而非成功摄取了非预期维度 chunk）。
   - **rerank**：请求体 `{model, query, documents[], top_n}`；响应体 `{"results":[{"index":<原始下标>,"relevance_score":<float64>}, ...]}`（`openai.go:334–358`）。**关键实现细节**：生产 `OpenAIProvider.Rerank`（`openai.go:399–405`）把返回的每个 `r.relevance_score` 写回 `out[r.Index]`（**按原始文档下标对齐，不在 provider 内排序**；未出现在 `results` 里的下标得分会变成 `0.0`），由调用方排序。因此「改变 Top-1」的 rerank 模式必须给**非 0 下标**（例如 `index=1`）更高分（如 `0.95`）、给 `index=0` 较低分（如 `0.10`），并确保为**全部输入 `documents` 下标**返回分数（不要漏返回导致缺省 0 分干扰）。同时注意 `top_n` 参数：若 mock 按 `top_n` 截断 `results` 条数，未返回的下标在 provider 里全是 0 分——可判别 rerank 测试默认返回全部 `len(documents)` 的打分结果最安全（或在模式说明中写明 `top_n` 处理规则并与 provider 调用方核对排序逻辑）。
   - **真实重试上下文机制（mock 实现 `bad-citation-once` 和 ring buffer 断言必读）**：
     - `chat_ask.go:507–567` 中 `sys := buildChatSystem(hits)` 和 `prompt` 在 `for attempt := 0; attempt < chatMaxAttempts` **循环外**计算，`attempt=0` 越界后 `continue` 进入 `attempt=1` 时**不会修改 `sys` 和 `prompt`**（`chat_ask.go:499–514,564–566`）——重试发送给模型的 HTTP 请求 messages **完全相同**（这正是 `reset` 只是让前端清空已展示增量、而不是模型看到自己上一轮错误的原因）！
     - 因此 **`bad-citation-once` 推荐按「prompt 指纹」计数而非全局计数器**：key = `sha256(system + "\x00" + userPrompt)`（必要时再叠加测试 run 标识），用带锁 `map[string]int` 记录该指纹已请求次数——同一提问第 1 次返回越界 `[999]`，第 2 次（同一指纹自动重试）返回正常 `[1]`。**这样即使多个不同问题的会话并发使用同一模型名，也互不消耗对方的「第一次」**！若测试需要跨两轮完全相同文本提问隔离，可在 ring buffer 记录中同时保存请求序号与 run 前缀过滤。
     - 越界判定逻辑：只要回答中出现超出 `[1, len(hits)]` 的 `[数字]` 编号（且不在代码围栏/行内代码反引号内，`internal/service/chat_citation.go:105–131` `stripCodeSpans` 已剥离代码段）即触发 `hasOutOfBoundsCitation`（`chat_citation.go:186–199`）。mock 用 **`[999]`** 足够稳定（`[999]` 不在代码围栏内）；`bad-citation-once` 第二次必须输出不含越界编号且含 `[1]` 的正常答案（确保知识库至少有 1 条命中，非零命中场景），触发预期 `delta → reset → delta → citations → done` 序列（`chat_ask.go:507–569`）。`bad-citation-always` 两次都输出 `[999]`（`chatMaxAttempts = 2`，`chat.go:21`），第二次仍会走到 `chat_ask.go:569` `persist(...)`（当前代码第二次越界会把带 `[999]` 的正文落库而 `citationsOf` 过滤掉 `[999]`——这是已知边界，对应 `B-04` D4 产品方案 A/B 决策；mock 侧只负责稳定产生两次越界流，**不负责替服务端掩盖落库结果**，测试按 D4 产品签署方案断言）。
   - **`midstream-error` 的实现方式（极易做错，重点强调）**：生产 `OpenAIProvider.ChatStream` 的循环是 `stream.Recv()`（`openai.go:234–247`）——只有收到**非 `io.EOF` 错误**（如连接异常断开 `io.ErrUnexpectedEOF`、SSE 协议解析错误）时才向 `ch` 发送 `ChatDelta{Err: ...}`（`openai.go:237–245`），随后 `chat_ask.go:545–556` 才会保留部分回答并发 `error` 事件。如果 mock 只「正常发两段 delta 然后直接写 `data: [DONE]` 或干净关闭且 go-openai 视作 EOF」，客户端会把这次流当成**正常结束**并走 `persist` 落 `done`，根本测不到 `interrupted=true`！
     - **正确实现（与 `internal/llm/openai_test.go:66–69` 上游中断测试同法）**：先设置 SSE header、写出 1–2 个非空 delta 并 `Flush()`，然后使用 `w.(http.Hijacker)` 取出 `net.Conn` 直接**强制关闭底层 TCP 连接**（不发送 `finish_reason:"stop"`、不发送 `[DONE]`、不写正常 EOF chunk），让 `stream.Recv()` 返回非 EOF 的意外断流错误。同时用 `GET /_test/stats` 或单测断言该模式下服务端确实发出了 `LLM_001` `error` 帧而非 `done`。若 Hijacker 不可用在封装 ResponseWriter 场景，备选为发送畸形 SSE JSON 帧使 `Recv()` 解析失败，但首选 Hijack 断连（真实模拟网络中断）。

### 5.4 观测接口（`/_test/stats` 与 `/_test/reset`）契约边界

以下为 `E-03` 边界约束（具体字段名在 D2 15:30 评审模板中最终签字确认，语义不得缩水）：

1. **`GET /_test/stats`**：
   - 查询参数支持 `model=<模型名前缀>`（前缀匹配过滤，例如传 `mock-chat` 汇总所有 `mock-chat*` 模型，传完整模型名查单个；**响应里同时按完整模型名分开列出计数**，避免不同后缀模式的调用次数混在一起导致「chat 增量 = 0」断言误读！），支持可选 `run_id=<测试运行前缀>` 过滤（若请求头/参数携带 run 标签）。
   - 返回内容至少包含：每个完整模型名的累计 `chat`（细分 `chat_stream`/`chat_nonstream` 或合计，写明口径）、`embeddings`（请求次数与向量化文本条数 `embedding_items` 建议都给出，断言「增量 = 0」用请求次数最直观）、`rerank` 调用次数；
   - **有界 prompt ring buffer**：保留**最近最多 50 次** chat 请求记录（硬上限 50，环形覆盖最旧记录，内存中字符串单条也建议做最大字节截断保护，如单条 messages 文本最多保留 64 KiB 并标记 `truncated=true`，防止超大上下文撑爆内存——计划 G-02/E-03 要求有界 ring buffer 防内存无限增长）。每条记录建议含：`seq`（单调递增序号）、`time`（RFC3339Nano）、`model`（完整模型名）、`stream`（bool）、`system` 与 `prompt`（或 `messages` 原文摘要：因生产 `ChatStream` 只发 `system` + `user` 两条消息（`openai.go:205–208`），把 `system` 和 `user` prompt 全文分别记录即可完整满足「重生成 prompt 只含目标之前历史、不含后续轮次」断言）。
   - **只读性**：`GET /_test/stats` 本身**不得增加 `chat/embeddings/rerank` 业务计数**，不得修改 ring buffer 顺序；多次轮询 stats 不会改变被测计数（否则 QA 轮询拉取计数本身会污染计数）。
2. **`POST /_test/reset`**：
   - 必须支持按 `model` 前缀或 `run_id` 隔离重置（例如 JSON body `{"model_prefix":"...","run_id":"...","clear_stats":true,"clear_prompts":true}` 或 query 参数，D2 定稿），**缺省参数时的行为要在文档写死**——推荐缺省不带任何过滤参数时返回 `400` 拒绝全量清空（或要求显式 `{"all":true}` 确认），防止测试 A 调一次空 reset 把并发测试 B 的计数清零。重置计数不影响正在进行中的其它故障流请求。
3. **并发与内存上限验收**：单测覆盖 `-race` 下 50+ goroutine 并发打 chat/embeddings 同时轮询 `/_test/stats` 与按前缀 reset；ring buffer 压入 200 条后断言长度恒为 `≤50` 且保留的是最新 50 条 `seq`。

### 5.5 故障模式完整覆盖清单（7 类 + embedding/rerank 边界，对齐 `E-03` 验收）

| 类别 | 模式名建议（后缀接在合法基名后） | 行为契约（OpenAI 兼容层） | 主要验证目标与已知边界提醒 |
|---|---|---|---|
| 1. 正常两段流 | 默认 `mock-chat`（无后缀）或 `--normal` | 正常两段 delta（含 `[1]`）+ `finish_reason:"stop"` + `[DONE]`，每帧 flush | 基线对照；`mock-chat` 原样保留不改 |
| 2. 引用越界一次后恢复 | `mock-chat--bad-citation-once` | 同一 prompt 指纹第 1 次输出含 `[999]` 的回答，第 2 次输出正常含 `[1]` 的回答；均正常 SSE 帧结束 | 触发 1 次 `reset`，第二次不拼接旧增量；要求 KB 至少有 1 条检索命中（否则 `chat_ask.go:492` 零命中短路根本不会调 chat！QA 注意：**非空 KB 测 mock chat 故障前必须确保文档已 `ready` 且检索能命中**） |
| 3. 引用越界两次 | `mock-chat--bad-citation-always` | 每次都输出含 `[999]` 的回答 | `chatMaxAttempts=2` 内恰好调 2 次 chat（stats 增量 = 2）、1 次 `reset`；最终断言按 D4 产品方案 A/B 签署 |
| 4. 首 token 前阻塞 | `mock-chat--pretoken-stall` | **不写响应头、不写 body（或先写 SSE header 不发任何 delta——两者语义不同，推荐默认「不 flush 任何 delta 直到 ctx 取消」并在模式文档明确属于哪一种；为覆盖「建流成功后首 token 前阻塞」建议先写 SSE 200 header + flush，然后 `select` 等待 `r.Context().Done()` 或安全上限（如 120s）后返回，不发送 `[DONE]`）**，收到请求 ctx 取消立即退出 handler | **关键代码事实**：`streamClient`（`openai.go:126–134`）**不设 `http.Client.Timeout`**，且 `chat_ask.go` 对话生成路径**没有服务端首 token 超时定时器**——因此 `pretoken-stall` **不会**在几秒后自动收到服务端 `error` 事件！测试必须主动**关闭客户端 SSE 连接（客户端超时 cancel）**（或调 MCP 并配置短 MCP 超时），触发 `c.Request.Context().Done()` 沿 ctx 传到 mock，再按 `chat_ask.go:541–544` 断言「首 token 前取消不落空占位消息、重生成原好答案不动」。QA 若傻等服务端自动报超时，测试会一直等到测试超时！ |
| 5. 非空 delta 后流中断 | `mock-chat--midstream-error` | 先输出 ≥1 个非空 delta（如 `"部分回答内容"`）并 flush，然后 **Hijack 直接关闭 TCP 连接**（不发 `stop`、不发 `[DONE]`） | 客户端 `stream.Recv()` 收到非 EOF 错误 → `chat_ask.go:545–556` 落库部分回答且 `interrupted=true`（不发 `citations`/`done`），发送 `error` 帧（`code="LLM_001"`，带 `message_id`），历史接口立即能读到同一 `message_id`。区分于 `partial == ""`（首 token 前上游秒断：`chat_ask.go:545–555` 不落库，发 `LLM_001` 且 `message_id=0` 不带该字段）——可加 `--connect-fail` 或在模式文档说明秒断变体（见下） |
| 6. 空流结束 | `mock-chat--empty-stream` | 不发非空 content delta（可发空 delta 或只发 `finish_reason:"stop"` 帧）+ `[DONE]`，正常关闭 | `partial == ""` 且无 `streamErr`、非客户端取消 → `chat_ask.go:558–561` 发 **`LLM_002`**「模型服务无有效响应」且不落库；与 `midstream-error` 发 `LLM_001` 明确区分 |
| 7. 上游建流即失败（补充变体，建议一并支持） | `mock-chat--http-500` | `POST /v1/chat/completions` 立即返回 HTTP 500（OpenAI 错误 JSON），不建流 | `chat_ask.go:514–517` `ChatStream` 返回 `serr` → 立即发 `error`（`LLM_001`）且不重试（`chat` 调用计数增量 = 1，**不会**像越界那样重试 2 次）；首 token 前重生成原答案不动（对应 `B-04`「建流失败 `LLM_001` 且原文不动」用例，零额外成本补齐覆盖！） |
| 向量故障 1：HTTP 500 | `mock-embedding--http-500` | `/v1/embeddings` 返回 HTTP 500 JSON 错误体 | `Embed` 返回错误；**注意边界**：若这是 KB 的 embedding 模型，Worker 摄取会失败、查询侧向量化失败会导致 `searchAll` 返回错误（进而问答在 `chat_ask.go:434–436` 以检索错误码终止，**不会走到 chat**）——测试不要误以为是 chat 报错 |
| 向量故障 2：超时 | `mock-embedding--timeout`（或 `--stall`） | 阻塞直到 `r.Context().Done()` 或短安全上限（如 10s）后返回 504/中断 | 验证调用方超时取消与 Worker 错误处理；mock handler 监听 ctx.Done 立即释放 goroutine |
| 向量故障 3：错误维度 | `mock-embedding--wrong-dims`（或 `--bad-dims`） | 按 §5.3 双分支规则：请求带 `dimensions=D` → 返回统一非 D 维度（如 `D/2`）；请求不带 `dimensions` → 批量 `len>=2` 返回批内长度不一（1024 与 768），`len==1` 返回空向量 `[]` | 稳定命中 `openai.go:319–328` 的 provider 层 `ErrBadResponse`（而非静默接受新维度写入 `vector` 列）；测试模型条目推荐配 `params.dimensions` |
| 精排故障 1：HTTP 500 | `mock-rerank--http-500`（基名以 `E-03` 定） | `/v1/rerank` 返回 HTTP 500 | **已核实代码行为**：`tryRerank`（`internal/service/search.go:276–305`）在 `Rerank` 返回 err（或 `len(scores) != len(hits)`）时记录降级指标 `search_rerank/failed` 并返回 `(原 hits 顺序, reranked=false)` **静默降级，不阻断检索与后续问答**。断言应为：检索仍成功返回结果、Top-1 保持未重排前顺序、响应 `reranked == false`、rerank 调用计数有增量而问答 chat 正常执行 |
| 精排故障 2：超时 | `mock-rerank--timeout` | 阻塞至请求 ctx 取消或短安全上限后超时返回（使 provider `Rerank` 返回 error） | 同样走 `tryRerank` 降级路径（`reranked=false`、检索/问答不中断）；mock 端监听 `r.Context().Done()` 并有短安全上限（如 2–5s 可配 flag）避免测试无人取消时永久挂起 |

所有 5xx / 错误响应也应返回 OpenAI 风格 JSON（`Content-Type: application/json` + `{"error":{"message":...,"type":"server_error"}}`）与正确 HTTP 状态码；`pretoken-stall` / `timeout` 类 handler 必须响应 `r.Context().Done()` 退出，确保客户端断开后 mock 不留永久挂起 goroutine（可用 `go test -race` + handler goroutine 计数测试验证）。

---

## 6. 强制方案评审触发条件

### 6.1 六大类强制触发清单（命中任一即必须评审，不得以「改动小」豁免）

命中下列任一类的 PR，**必须在 PR 描述中附 1 页设计说明**（模板见 §6.2），并满足「**`woodpecker` 审查 + 架构师（Arc）对设计方案明确批准后才合入**」。评审与编码可以并行：允许先写原型/测试/代码，但**未获得 Arc 设计批准不得合入 `dev`**。

| # | 触发类别 | 具体覆盖范围（举例，不限于这些） | 重点审查技术风险 |
|---|---|---|---|
| 1 | **新增/修改 SQL 迁移与数据库结构、索引、SQL 语义** | `migrations/` 下新增 `schema_0007_` 起未占用序号迁移；修改 `internal/database` 迁移 runner/兼容白名单/`applied_migrations` 逻辑；`internal/testdb/schema_sqlite.sql` 结构同步；`internal/repo/` 手写 SQL、HNSW/pg_trgm/RRF 索引策略或 CIC 后台 DDL、advisory lock 变更；新增 GORM AutoMigrate（禁止引入未受控自动迁移） | 是否触碰 §1 冻结文件；不可逆 UPDATE/DELETE/类型收窄；checksum 与历史 3 白名单兼容；锁表时长、死锁（`40P01`）、连接池耗尽；SQLite 与 PG 双实现漂移；排序变化对检索 recall 的影响（如 RRF tie-break `, c.id` 需全套评测） |
| 2 | **认证、权限、会话安全、`netguard` 出站与模型出站** | `internal/service/auth*`、`useradmin`、`api_token`、`oidc`、邀请/密码重置/`bootstrap`、RBAC/知识库成员权限与 404 语义；`internal/middleware` 鉴权/限流/IP 提取、`internal/handler/router.go` `SetTrustedProxies`；`internal/netguard`（`policy.go` 等）、`internal/rag/fetch` Git/URL 拉取与重定向、敏感文件排除规则；`modelcfg.go` 私有/系统模型隔离、`validateUserModelBaseURL`、`PublicEgressOnly`、`openai.go` transport/`Proxy`/`DialContext`/重定向策略；`crypto` 密钥派生/加解密 | SSRF 绕过（DNS rebinding、302 跳内网、HTTP_PROXY 环境变量绕过、userinfo 混淆、IPv6/十进制 IP 编码）；云元数据 `169.254.169.254` 放行口子（红线：永不放开）；Token `read`/`full` scope 绕过；首用户提权/最后管理员竞态；私有模型凭据混入全局默认；Cookie `Secure`/`SameSite`；把测试开关暴露进生产鉴权路径 |
| 3 | **SSE 状态机或公开 API / MCP / CLI 契约变更** | `Ask`/`Regenerate`/`Continue` SSE 事件类型（`delta`/`reset`/`citations`/`done`/`error`/`ping`）的发送顺序、条件、终态码（`LLM_001`/`LLM_002`/`MODEL_001`/`INTERNAL` 等）或 payload 字段；`message_id`、`interrupted` 落库规则；`internal/mcpserver` 四工具与 `sse.go` 事件消费；HTTP 路由路径、请求/响应字段、错误码（含「成功裸数据或 `{items,total,page,page_size}`、失败 `{code,message,request_id}`」信封约定）、分页/截断语义、HTTP 状态码；Swagger 注解变更（确认只改 `docs/docs.go` 不改 `web/`）；`adminctl` 命令与参数 | 无终态 EOF（客户端卡 `streaming`）；`reset` 前后增量拼接/越界编号残留正文；断开与上游中断落库矩阵不一致；MCP `reset` 消费不同步；分页 `int` 溢出；为兼容测试改变公开 API 既有契约导致前端/第三方客户端回归（涉及产品语义还须 Pdm 签字，如 D4 `B-04` 二次越界方案 A/B） |
| 4 | **跨进程状态机、队列、并发 fencing 与回收语义** | `ingest_tasks` 状态机（`queued`/`running`/`success`/`failed`）、`Claim`/重试/`requeueInfra`/`FinishTaskIfQueued` 补偿、僵尸/queued 清扫与 `RecoverStartup` 归属条件、`WORKER_ID` 生成规则（§4.4）、`heartbeatLoop`、文档 `status`/`stage`/`commit`/`pinned`/`auto_sync` 字段读写归属（防整行 `Save` 覆盖 API 并发修改）；消息生成占位 `continuing` 抢占、`gen_version` fencing、租约心跳、`SaveGeneratedMessage` 事务边界；HNSW `hnswBuildSem` 与 `pg_try_advisory_lock` 生命周期 | 迟到写覆盖新代际/新任务、旧实例 `unpause` 双写复活已删文档；同 `WORKER_ID` 互杀；锁顺序颠倒、goroutine 泄漏、`context.Background()` 脱离取消；无终态 `error` 通知；重试风暴/无限重试；同事务原子性被破坏（出现「新正文配旧引用」中间态） |
| 5 | **部署、备份、升级、回滚脚本与编排变更** | `scripts/deploy/linux/upgrade.sh`（尤其 `:261–277` 备份 fail-closed 改造、`--skip-db-backup`、SHA256 校验与 14 份轮转、`.partial` 原子改名）、`install.sh`、回滚脚本、新增 `compose-backup.sh` 与 Makefile 备份/恢复目标；`docker-compose*.yml`（`name`、`container_name`、端口映射、`volumes`、`TRUSTED_PROXIES`、`WORKER_ID`/`WORKER_REPLICAS`、healthcheck、自动迁移启动顺序）、`Dockerfile`、`.env*.example`；`scripts/seed*`、`gen_test_report.py`（默认输出到 gitignored `md/` 的路径变更） | 「缺 `pg_dump`/`.env`/`DATABASE_URL` 或 dump 为空只 warn 继续升级」的红线回退（必须 fail-closed 非零中止，除显式 `--skip-db-backup` 且双次醒目告警）；测试环境暴露公网端口或宽 `TRUSTED_PROXIES`/`FETCH_ALLOW_CIDRS=0.0.0.0/0`；备份不含 `uploads` 或漏记录 `ENCRYPTION_KEY` 一致性导致恢复后 `ErrCiphertextInvalid`；脚本误删非本 project 卷/文件 |
| 6 | **GitHub Actions 权限、触发条件、必需检查与发布流程** | `.github/workflows/ci.yml`、`e2e.yml`、`release.yml` 及新增 workflow；`on:` 触发器（`push`/`pull_request`/`paths`/`tags`/`schedule`/`workflow_call`/`workflow_dispatch`）、`permissions`（`contents: read` vs `write`）、`if:` 条件、secrets 引用与 `GITHUB_TOKEN` 使用；job 名称（固定名 vs matrix 改名）、`continue-on-error`、skip 守门脚本、`Makefile` 测试入口；ruleset 必需检查 context 清单与 `protect-main`/`protect-dev`；tag 触发与 Release 创建/`prerelease`/`SHA256SUMS` 生成上传 | 给含必需检查的 `ci.yml` 误加 `paths` 过滤导致纯文档 PR 永不触发必需检查、永远灰色 `Expected`（见 §7.2 红线）；把 `verify / backend` 或 matrix 后缀名误填为必需 context；`continue-on-error` 掩盖失败；手动 `workflow_dispatch` 误创建正式 Release；`v*` tag 误发非 prerelease 正式版；顶层 `contents: write` 权限过大；shell 管道无 `pipefail` 吞掉测试失败码；工作流打印密钥；`release.yml` 镜像 `latest` 触发源码重建导致假验收 |

**补充触发规则**：
- **范围与准出规则变更**：改变 Must/Should 范围、`web/` 非目标、不上生产边界、Q-02 硬门禁属性、P0/P1 准出标准或里程碑日期 >0.5 天的，除 §6 外还必须按 §7.5 提交 **CR 三方签署**（Pdm + Arc + Pmo；打破「不改 `web`」「不部署生产」还需项目发起人/仓库 owner 签）。
- **敏感安全修复的写法**：设计说明中可以写安全不变量与攻击类别，**不要**把可直接武器化的 PoC 或私有评审报告原文贴进公开 PR（公开 PR 写脱敏描述 + 内部 `SEC-R1-xx` 编号，测试断言本身使用无害本地地址如 `127.0.0.1` 和哨兵字符串）。

### 6.2 PR 内 1 页设计说明模板（放在 PR 描述折叠区 `<details>` 或链接到 PR 内首评，控制在约 1 页 A4 篇幅）

```markdown
### 方案设计说明（强制评审：<六大类中的哪一类>）
1. **背景与问题陈述**：现状代码事实（附 `文件:行号` 与基线 commit SHA）、复现现象/失败证据、必须解决的不变量。
2. **备选方案与取舍（至少 2 个，含「不改」基线）**：
   - 方案 1（推荐）：<做法概述>；优点：<…>；缺点/成本：<人日/延迟/复杂度>；
   - 方案 2：<做法概述>；优点：<…>；缺点/成本：<…>；
   - 为什么不选其它方案（特别是为什么不直接改冻结迁移/不改公开默认/不改 `web/`）：<…>。
3. **数据、兼容与回滚影响**：
   - 数据结构/迁移：<无 / schema_0007_ 起实际文件名与幂等性 / 是否清洗数据>；存量数据兼容与 checksum 影响；
   - 配置与契约兼容：<环境变量默认值、公开 API/SSE/MCP 兼容性、SQLite 与 PG 双路径一致性>；
   - 回滚路径：<回退二进制是否安全 / forward-fix 新迁移 / 升级前备份恢复与 RPO>。
4. **失败模式分析（Failure Modes）**：列出至少 3 个最可能的异常/边界场景（如超时、部分失败、进程崩溃/重启、并发竞争、上游返回脏数据、备份工具缺失），逐一写明：触发条件 → 系统预期行为与不变量 → 如何恢复/补偿 → 是否有残留脏状态。
5. **测试计划与可观测性**：
   - 新增单测/真 PG IT（说明哪些在 SQLite 测不出来、必须在真 PG 验证）、黑盒 E2E（`AC-xx`）、故障演练（`REL-xx`）用例与关键断言；
   - 负向/反假绿测试（怎样故意破坏证明测试会红）、`-race`/`-count=2` 或 `-count=3` 稳定性计划；
   - 观测手段：关键日志字段、指标/计数、`pg_stat_activity`/`pg_locks` 或 mock `/_test/stats` 观测点（无敏感信息）。
6. **评审签署**：
   - 作者提交设计时间：<YYYY-MM-DD HH:mm>；
   - `woodpecker` 代码/方案意见链接：<…>；
   - 架构师结论：□ 批准  □ 修改后批准（附条件）  □ 驳回（需重做）；签字（Arc）/ 日期 / 对应 commit SHA：<…>；
   - （涉及产品安全取舍/用户可见行为时）产品经理 Pdm 会签：<…>。
```

### 6.3 审批 SLA 与紧急 P0 例外规则

- **常规评审 SLA**：作者 @Arc 并标记 §6 设计说明后，架构师在 **≤4 个工作小时内**给出首轮结论（复杂跨进程/迁移方案最长不超过 **1 个工作日**，须在收到时先回一句预计评审时间）；作者修订后 **≤4 个工作小时**复审。逾期未响应按 §7.3 升级 PMO 协调后备裁决时间，**不能**因架构师超时自行把「待评审」视为「默认批准」合入。
- **紧急 P0 修复例外（严格限定）**：
  - 适用范围：正在造成数据损坏/丢失扩大、严重安全泄露或核心服务完全不可用等 P0 级问题（普通 P1 测试失败、进度赶工**不算** P0，不得滥用紧急通道跳过设计评审）。
  - 允许「**先实施修复与验证，后补正式设计评审记录**」，但**合入前仍必须获得架构师本人对修复方案与补丁的明确确认**（PR 内评论 `Approve P0 emergency merge` 或明确批准回复）+ `woodpecker`（或其离线时按 §7.3 指定的非作者后备人类 reviewer）审查，必需 CI 门禁不得跳过（不得为救火临时删必需检查或用 `--admin` 绕过而不留说明）。
  - 若情况紧急到需启用 ruleset break-glass（仅限指定人员且有审计，计划 G-04）：事后 **24 小时内**在 PR 与跟踪 Issue 补齐原因、操作人、审计截图/记录与正式设计说明，架构师与 Pmo 复核签名。
- **D11 18:00 功能冻结后附加约束**：即使属于 §6 已批准范围内的变更，冻结期也只允许 §7.5 白名单（P0/P1 修复、不降断言的 flaky 修复、发布阻断 workflow/打包修复、文档纠错），每个合入 PR **额外需要测试负责人对回归影响的书面确认**及产品/架构任一方对行为影响确认，合入后重跑相关必需门禁。

---

## 7. CI job 拓扑与分支保护门禁

本节是架构师对 `G-04`（D3 12:00 合入）、`E-04`（第 8 个必需检查 D4 上线）与 `R-03`（`release.yml` 权限与 dry-run 拓扑 D4 12:00 前合代码）的**门禁拓扑批准输入**（对应 `G-04` 协作职责「系统架构师（门禁拓扑批准）」）。

### 7.1 起点现状（`DEV0` 实测）

| Workflow / 项 | `DEV0` 现状（文件与行号） | 缺口 |
|---|---|---|
| `ci.yml` 触发器 | `.github/workflows/ci.yml:3–8`：`push.branches: [main]`、`pull_request:`（无分支与 paths 过滤）、`workflow_call:` | **`dev` push 不触发 CI**（`origin/dev@748218c` check-runs 为空）；无 `workflow_dispatch` 独立复跑入口 |
| `ci.yml` 现有 6 个 job（均非矩阵，未写 `name:` 字段，job key 即 job 名） | `workflow-lint`（`:13`，actionlint v1.7.7 pinned SHA-256 + shellcheck）、`lint`（`:26`，golangci-lint v2.15.0）、`backend`（`:40–57`，build/vet/`go test ./...`/`swag init` 校验 `docs/docs.go` diff/SQLite `go test -tags=integration -p 1`）、`postgres`（`:61–84`，`pgvector/pgvector:pg17` service，`POSTGRES_DB: woodpecker_test`，`TEST_DSN` 注入跑 `go test -tags=integration -p 1 -count=1 ./...`）、`race`（`:87–95`，`-race` 跑 `service`/`worker`/`middleware`/`mcpserver`）、`web`（`:98–123`，Node 22、swag、`npm ci/typecheck/lint/gen:api diff/test/build`） | 无 `postgres-rewrite`（`EVAL_REWRITE=1` 改写下限 CI 缺失）；`postgres` 无 skip 守门（`migrate_it_test.go` 非 URL skip 等假绿风险）；无 `api-e2e` 黑盒 job；`backend` 尚未接迁移冻结守卫与 `upgrade.sh` 离线备份测试（后续 `E-02`/`R-01` 接入点） |
| `e2e.yml` 触发器与已知红灯 | `.github/workflows/e2e.yml:5–19`：`schedule` cron `'0 18 * * *'`、`workflow_dispatch`、`pull_request.paths` 包含 `'web/**'`、`'internal/**'`、`'cmd/**'`、`'scripts/**'`、`'migrations/**'`、`'go.mod'`、`'go.sum'`、`'.github/workflows/e2e.yml'`；`smoke` job（`:26–29`，`timeout-minutes: 30`） | 后端 PR 必触发已知 **9/9 失败**的前端 Playwright（`web/e2e` 自 12-01 漂移）；`protect-main` 无必需状态检查（审核评论 `6508357729`），但若团队凭红叉人工阻塞也会误伤后端 PR |
| `release.yml` 现状 | `.github/workflows/release.yml:11–23`：仅 `push.tags: ['v*']` 触发；顶层 `permissions: contents: write`；`verify` job 以 `workflow_call` 复用 `./.github/workflows/ci.yml` 且 `permissions: contents: read`（`:20–23`）；`binaries`（4 平台含 `adminctl`，matrix job）与 `image` `needs: [verify]`；`release` `needs: [binaries, image]` 跑 `gh release create`（含 `-` tag 加 `--prerelease`，`:102–110`） | 无手动 `dry_run`；顶层 `contents: write` 过大；无 `SHA256SUMS`/`build-info.json`；未实测 `rc` tag；compose 默认 `image: woodpecker-server:latest` 与 tar 内 `woodpecker-server:<tag>` 不一致（验收须 `--no-build` + Image ID 核对） |

### 7.2 目标 `ci.yml` 拓扑（固定 job 名、无 `paths` 过滤、阶段式必需检查）

**架构红线（先于一切配置细节，防全仓锁死）**：
1. **`ci.yml` 的 `pull_request` 触发器严禁加 `paths` 或 `paths-ignore` 过滤！**
   - 原因：GitHub 分支保护/ruleset 的必需状态检查在「触发条件因 paths 过滤被跳过」时**不会自动跳过检查**，而是永远停留在 `Expected — Waiting for status to be reported` 灰色待上报状态，**导致所有纯文档等不在 paths 内的 PR 永远无法合并**（`RK-02` 同源陷阱）。
   - 推论：`ci.yml` 内所有要作为必需检查的 job（`workflow-lint`、`lint`、`backend`、`postgres`、`race`、`web`、`postgres-rewrite`、`api-e2e`）**也都不加会跳过整个 job 的 `paths` 条件 `if:`**，保证任何 PR 到 `dev`/`main` 都真实运行并产出固定 context 的 success/failure 结果。
   - 相反，`e2e.yml` 可以安全地设 `pull_request.paths: ['web/**']`，**前提只有一个：`e2e / smoke` 绝不被列入 `dev` 或 `main` 的必需状态检查**。
2. **必需检查 job 一律用非矩阵、固定 job key 名（且不另设带变量插值的 `name:`）**，使 check-run context 名稳定为 job key 本身：`workflow-lint`、`lint`、`backend`、`postgres`、`race`、`web`、`postgres-rewrite`、`api-e2e`。**禁止**给必需 job 套 `strategy.matrix`，否则 check context 会变成 `backend (linux, ...)` 带括号后缀，矩阵参数一改必需 context 立即失效。
3. **必需 context 以 `ci` workflow 在 PR 上直接运行产出的 check-run `name` 为准**，不要误填 `release.yml` 复用调用时显示的 `verify / backend`（GitHub 在 ruleset 配置项/`required_status_checks.context` 里填的是 job 名本身，如 `backend`；上线前由运维用 API 查询该 PR 的 check-runs `.check_runs[].name` 或 `gh api repos/.../commits/<sha>/check-runs --jq '.check_runs[].name'` 输出核对 8 个名称精确一致，不靠肉眼猜前缀）。

**`ci.yml` 目标触发器配置**：

```yaml
on:
  push:
    branches: [main, dev]
  pull_request:          # 不加 branches/paths 限制，确保目标 dev/main 的所有 PR 都触发全部必需检查
  workflow_call:         # 供 release.yml verify 复用，保证 RC 前置门禁 = PR 门禁
  workflow_dispatch:     # 支持 gh workflow run ci.yml --ref <分支或SHA> 任意独立门禁复跑
```

**`ci.yml` 目标 job 拓扑图**（8 个门禁 job 相互独立并行跑在 `ubuntu-latest` 上；`G-04` 先上线前 7 个，第 8 个 `api-e2e` 由 `E-04` D4 接入）：

```text
触发：push(main, dev) | pull_request(全部, 无 paths 过滤) | workflow_call | workflow_dispatch
│
├── workflow-lint      [必需 #1]  actionlint + shellcheck（静态检查全部 workflow 自身语法）
├── lint               [必需 #2]  golangci-lint v2.15.0
├── backend            [必需 #3]  go build/vet/test + swag diff + SQLite 集成
│                                 ├─ G-02/E-02 接入：迁移 SHA-256 冻结守卫（§1.4，失败即红）
│                                 ├─ R-01 接入：bash -n scripts/deploy/linux/upgrade.sh + 离线 mock 备份测试脚本
│                                 └─ R-02 接入：scripts/check_markdown_links.py（排除 internal/repo/testdata/**）
├── postgres           [必需 #4]  services: pgvector/pgvector:pg17 (DB=woodpecker_test)
│                                 └─ E-02 改造：TEST_DSN 合法 URL 注入、确认 git 存在、set -o pipefail、
│                                    go test -tags=integration -p 1 -count=1 -json ./... | tee <file>
│                                    → python3 scripts/check_pg_test_skips.py <file>（唯一白名单 TestSQLiteSchemaCoversModels）
├── race               [必需 #5]  go test -race -count=1 ./internal/service ./internal/worker ./internal/middleware ./internal/mcpserver
│                                 └─ E-03 合入后建议扩含 ./internal/mockllm（非新必需 job，沿用 race job 内加路径）
├── web                [必需 #6]  前端既有 typecheck/lint/gen:api diff/test/build（仅回归保留，不改 web/）
├── postgres-rewrite   [必需 #7，G-04 D3 新增，非矩阵固定名]
│                                 services: pgvector/pgvector:pg17（同 postgres healthcheck）
│                                 run: EVAL_REWRITE=1 go test -tags=integration -p 1 -count=1 -run '^TestRealCorpusRetrievalEvalIT$' ./internal/repo
└── api-e2e            [必需 #8，E-04 D4 新增至 ci.yml，非矩阵固定名，timeout-minutes: 20]
                                  services: pgvector/pgvector:pg17 + redis:7.2-alpine（均配 healthcheck）
                                  纯 Go 二进制起服（不装 Node / 不 npm / 不构建前端 / 不起 Playwright）：
                                  go build -o bin/server ./cmd/server
                                  go build -o bin/mock-llm ./cmd/mock-llm
                                  → APP_ENV=production + BOOTSTRAP_MODE=env + openssl rand 强密钥(::add-mask::)
                                    + TRUSTED_PROXIES="" + 最小 FETCH_ALLOW_CIDRS=127.0.0.1/32 + 独立 UPLOAD_DIR + 唯一 WORKER_ID
                                    分别启动 bin/server --mode=api 与 bin/server --mode=worker（另按需在 127.0.0.1 loopback 起 bin/mock-llm）
                                  → 轮询 http://127.0.0.1:<port>/api/v1/readyz 至 200（带总超时，失败 tail 日志并非零退出）
                                  → set -o pipefail 下执行 python3 -m unittest discover -s tests/apie2e -p 'test_*.py' -v
                                  → if: always() 归档 server.log/worker.log/mock-llm.log 与测试输出（retention-days: 14，无真实密钥）
```

**拓扑关键决策理由**：
- **为什么第 8 个 `api-e2e` 必须放进 `ci.yml` 而不是单独建 `apie2e.yml`**：因为 `release.yml` 的 `verify` job 通过 `workflow_call` 只复用 `./.github/workflows/ci.yml`（`release.yml:20–23`）。把 `api-e2e` 放进 `ci.yml` 后，**PR 门禁、`dev`/`main` push 门禁、手动 `workflow_dispatch` 门禁、RC 发布 `verify` 前置门禁四处自动共享同一套 `api-e2e`**；若单独建独立 workflow，RC 打 tag 时 `release.yml` 的 `verify` 不会跑黑盒 E2E，形成「PR 过了、发版没测黑盒」的缺口。
- **为什么 `api-e2e` 与 `postgres-rewrite` 不需要等共享云机**：二者都在 GitHub 托管 runner 上用 `services`（容器化 PG17/Redis）与宿主机 `go build` 二进制自包含运行，不受 `47.108.65.68` 或本机 Docker 环境延期阻塞（计划 §10.2 关键路径保护点）。已在 `DEV0` `git archive` 干净目录实测：**在不安装/不调用 Node、不跑 `npm`、不构建前端的情况下，`go build ./cmd/server` 与 `go build ./cmd/mock-llm` 均直接成功退出 0**（`internal/web/dist/.gitkeep` 已入库满足 embed 目录非空），证明 `api-e2e` 走纯后端二进制路线完全可行。
- **`postgres-rewrite` 基线下限衔接**：`G-04` D3 先沿用现有测试断言（`eval_real_corpus_it_test.go` 原断言 `>14`，先转绿并记录 PG 实测命中数）；`B-03` 在 D4 用真 PG 实测分布（建议 `-count=3` 测量）冻结独立整数下限并校准过时注释（`0.06`/`0.26` 旧数字）。**SQLite 实测改写命中 `0.88`（约 30/34）不能未经验证直接当作 PG 硬下限**，因为 PG 全文/trgm 排序与 SQLite 实现可能不同；先测 PG 再冻下限，禁止为了过测试取波动最小值或硬编码 SQLite 数字。
- **`race` job 覆盖 `internal/mockllm`**：`E-03` 给 `mockllm` 增加并发计数器与 ring buffer 后，建议在同一 `race` job 的 `go test -race` 包列表追加 `./internal/mockllm`（不新增必需 job 名，不改 ruleset context 列表）。

### 7.3 `e2e.yml` 收敛与已知 Playwright 红灯隔离

- `pull_request.paths` 收敛为**仅 `['web/**']`**（后端 `internal/**`、`cmd/**`、`scripts/**`、`migrations/**`、`go.mod`/`go.sum` 改动不再自动触发 `smoke`）。
- 保留 `schedule`（夜间 cron `'0 18 * * *'`）与 `workflow_dispatch`（手动），让浏览器层漂移继续有夜间/按需信号可观测。
- **不添加 `continue-on-error: true`**（保留真实失败状态与信号）；`smoke` **不加入** `dev` 或 `main` 的必需状态检查列表（与 PR #15 P2-17 原口径「确认 `@core` 稳定后再作为合并必需检查」一致）。
- 在 `e2e.yml` 头部注释和 README/测试说明中写明显式边界：本轮不改 `web/`，`smoke` 已知 9/9 失败属历史用例漂移；后端跨进程链路信号由 `ci.yml` 的 `api-e2e` 承担；待后续前端迭代修好 `web/e2e` 并连续稳定后再评估恢复为必需检查。

### 7.4 分支保护（Rulesets）与 `woodpecker` 审批身份拓扑

1. **规则集覆盖与规则**（由运维在仓库 owner 授权窗口执行，D1 18:00 前先导出当前 `protect-main` 现状备份；配置名可扩展现有 `protect-main` 并新增 `protect-dev`，覆盖目标分支 `main` 和 `dev`）：
   - 禁止直接 push（要求走 PR）；禁止 force push；禁止删除分支；
   - 要求 Pull Request before merging；要求解决评审对话（Require conversation resolution）；
   - **默认不允许管理员绕过**（bypass 列表为空）；紧急 break-glass 仅限指定人员、留审计记录，事后 **24 小时内**补书面说明（计划 G-04）；
   - 分阶段启用必需状态检查：
     - **D3 第一阶段 7 个**（`G-04` 合入并实测 PR 跑绿后启用）：`workflow-lint`、`lint`、`backend`、`postgres`、`race`、`web`、`postgres-rewrite`；
     - **D4 第二阶段凑齐 8 个**（`E-04` 的 `api-e2e` 合入 `ci.yml` 且双环境验证通过后由运维追加）：再加入 `api-e2e`。
     - 启用方式：每加一个必需 context 前，先确认它已经至少在一个真实 PR 上**运行并产生过对应名字的 check-run**（避免先填 context 再写 job 造成数小时灰色 `Expected` 锁死）；若配错导致锁死，只移除错误 context 名，**不要临时关闭整个分支保护**。
2. **`woodpecker` 独立审批与反自审（按实际 GitHub 身份二选一，D1 运维核实后写死）**：
   - **路径 1（`woodpecker` 有独立 GitHub 账号/机器人且有仓库写权限）**：ruleset 开启「至少 1 个 approving review」+ 保持 GitHub 默认「禁止作者批准自己的 PR」；`woodpecker` 提交 `APPROVE` review 作为有效审批。注意 `Rick-C173` 既是 PR 作者又是 `gh` 登录账号时不能 self-approve（PR #15 实测教训）。
   - **路径 2（`woodpecker` 是团队 Agent、无独立 GitHub approval 权限或只能共用 token）**：采用**补偿双要件**并在 ruleset 要求**至少 1 名非作者人类 reviewer approve**：
     1. `woodpecker` 在 PR 留下**结构化审查结论评论**，必须包含：审查的 commit SHA（全 40 位或明确 7+ 位且链接到 commit）、检查项清单、按 `[blocker]`/`[suggestion]`/`[nit]` 分级的意见、明确结论（通过/需修改）；
     2. 非作者人类 reviewer 在 GitHub 点击 **Approve**（且其 approve 时的 head SHA 与最新 PR head 一致；作者 push 新 commit 后旧 `woodpecker` 审查结论与旧 approve 不自动覆盖新 diff——ruleset 开启「Require review from Code Owners」按需，以及「Dismiss stale pull request approvals when new commits are pushed」建议开启或人工核验 SHA）。
   - **严禁**作者用同一 GitHub 账号发 comment 冒充 approval 去满足分支保护；`[blocker]` 只能由「代码修复+测试证据」或「架构师在 PR 书面说明不成立/接受残余风险（产品安全取舍还需 Pdm 共同确认）」关闭，不允许作者单方面 resolve（计划 §7.3）。

### 7.5 `release.yml` 发布门禁拓扑（`R-03` 架构师批准口径）

1. **触发与干跑硬隔离**：
   - `on` 保留 `push: tags: ['v*']`，增加 `workflow_dispatch`（inputs `dry_run` `type: boolean`, `default: true`）。
   - **手动触发永远只做 dry-run，永不创建 GitHub Release**（采纳计划 `R-03` 推荐的最小风险口径，不支持手动 `dry_run=false` 建 Release）：`verify`、`binaries`、`image` 在 `workflow_dispatch` 下正常执行并上传 workflow artifacts（artifact 名含 commit 短 SHA 与 run_id 防混淆），但 `release` 创建步骤必须**硬编码显式条件** `if: github.event_name == 'push' && startsWith(github.ref, 'refs/tags/v')`（不能只靠 input `dry_run` 布尔值，防手动误传参数触发真发布）。用一次真实 `workflow_dispatch` dry-run 实测确认 GitHub Releases 列表**没有新增条目**。
2. **最小权限**：
   - 顶层 `permissions:` 改为 **`contents: read`**；
   - 仅 `release` job 内部声明 `permissions: contents: write`（仅该 job 允许 `gh release create`）；
   - `verify` 保持 `permissions: contents: read`（且因 `ci.yml` 不读 secrets 跑测试，无需传任何生产 secrets 给 `workflow_call`）；`binaries`/`image` 上传 artifact 使用 Actions runtime token 无需 `contents: write`（以 D11 dry-run 全绿实测证明）。校验 `workflow-lint` 对 `permissions` 表达式与 `if:` 语法的静态检查通过。
3. **制品清单与 `SHA256SUMS` / `build-info.json`**：
   - `build-info.json` 写入 `tag`/ref、完整 commit SHA、UTC 构建时间、各平台包名与镜像名；
   - 汇总后生成 `SHA256SUMS`，覆盖 **4 个平台压缩包、`woodpecker-server-image.tar.gz` 和 `build-info.json`**（注意 `binaries` 现有上传路径同时传了裸二进制和 `.tar.gz`，`SHA256SUMS` 必须明确覆盖计划要求的 4 个 `.tar.gz` + 镜像 tar.gz + `build-info.json`，若同时把裸二进制放进 Release assets 也必须一并纳入校验清单，**不得出现 Release 里有未进 `SHA256SUMS` 的可执行资产**；建议 Release assets 精简为 4 个平台 `.tar.gz` + 镜像 tar.gz + `SHA256SUMS` + `build-info.json`），文件内使用**纯相对文件名、稳定排序（如 `LC_ALL=C sort`）、无多余目录前缀**，保证下载到同一目录后 `sha256sum -c SHA256SUMS` 全部 `OK`。
4. **Tag 不可变与预发布纪律**：
   - 本轮只打形如 `v0.2.0-rc.N`（含 `-`）的附注 tag（`git tag -a v0.2.0-rc.1 -m "v0.2.0-rc.1"`），由 maintainer 在 M4 Go/No-Go 通过、`dev -> main` 发布 PR 合入且该 commit 直接 `ci.yml` run 全绿后推送；`release.yml` 现有 `case *-*) PRE="--prerelease" ;;` 逻辑使 `gh release view` 返回 `isPrerelease == true`（改造后仍须实测保持）。
   - **绝不删除或强移已推送远端 tag**；`rc.1` 验证失败时在 Release 说明标注废弃原因并递增推 `v0.2.0-rc.2`；本轮**绝不推无预发布后缀的正式 tag**（如 `v0.2.0`）。
   - 版本注入核对：`VERSION` 取 `github.ref_name`（含 `v` 前缀，`release.yml:50`），测试核对 `/api/v1/version` 格式与文档一致，不假设会自动去 `v`。
5. **制品冷启动防假测源码构建**（`R-03` 验收技术点）：`docker load -i woodpecker-server-image.tar.gz` 后镜像名是 `woodpecker-server:<tag>`，而 `docker-compose.yml:56,85` 默认 `image: woodpecker-server:latest` 且带 `build:`。验收时必须二选一避免误跑源码构建：① 先 `docker tag woodpecker-server:<tag> woodpecker-server:latest` 再 `docker compose ... up -d --no-build postgres redis api worker`；或 ② 用显式 compose override 把 `api.image`/`worker.image` 固定为 `woodpecker-server:<tag>` 且不触发 build。启动后用 `docker inspect` 核对运行容器 `.Image` **等于**刚 `docker load` 的镜像 ID，并声明全程源码构建次数为 0；override 直连端口时 `TRUSTED_PROXIES` 按 §3.5 显式收窄。
