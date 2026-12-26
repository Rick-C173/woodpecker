# B-02 历史夹具提取清单与 `schema_0005` 脏数据夹具初稿

> 交付角色：后端 B｜计划依据：第一轮计划 §4.3 `B-02`（`round-1-iteration-plan.md:444–469`）与 §10.1 后端 B 第 3 项｜状态：D2 提取清单与夹具初稿（供架构师审真实性、QA 复核脏数据用例；**本文未在真 PG 执行 SQL**，原因见 §9）。
> 当前迁移与代码基线：`origin/dev = 748218cbf93268b49878db714be52533218a5ef7`（`DEV0`）。历史 `schema.up.sql` 与当版 `database.go` 行号分别按对应历史 commit 标注；未注明 commit 的当前代码行号均指 `DEV0`。

## 0. 动手前必须知道的 8 个已核实事实（直接决定测试会不会写错）

以下每一条均用真实 git 对象和源码核实，不是照抄注释：

1. **计划/代码白名单里的第三个标签 `0fdfa65` 不是 commit 短哈希**：执行 `git rev-parse --verify 0fdfa65^{commit}` 失败（不存在该 commit）。`0fdfa65` 是 `schema.up.sql` 的 **SHA-256 `0fdfa65aa2…` 的前 7 位**；`database.go:44` map 的 value 字符串写的是 `"0fdfa65(35c8a6c)"`（即“checksum 短前缀(commit 短哈希)”）。它真实对应的 commit 是 **`35c8a6c2885f0610b06a8a574fa5160a06de06df`**。
2. **窗口 `35c8a6c～d62da30` 精确边界**：
   - `35c8a6c2885f0610b06a8a574fa5160a06de06df`：2026-12-21 16:59:21 +08:00，merge `chore/remove-stage-comments` into `dev`，`schema.up.sql` SHA-256 = `0fdfa65aa2…c026`。
   - 其直接子提交 `d62da30942deb25b9a19d750a2c80a8cf5386502`（`parent` 恰为 `35c8a6c…`）：2026-12-21 17:05:09 +08:00，`fix(db): 合并注释清理时保持已发布基线校验和不变`，把 `schema.up.sql` 恢复为当前冻结基线 `b1f03b71…`。
   - `git rev-list --ancestry-path 35c8a6c^..d62da30` **只有这两个 commit**（存续窗口 5 分 48 秒）。`git diff 35c8a6c d62da30 -- migrations/schema.up.sql` 仅 `7 insertions / 7 deletions`，且全部是 SQL 行内 `--` 注释文字（7 处 `--` 注释恢复），**表结构、列、约束、索引、内嵌 DML 与当前 `schema.up.sql` 逐字节相同**（非注释 diff 为空）。
3. **重大历史事实：`51df5863…` 与 `65e76991…` 从未与 checksum runner 在同一 commit 树出现**。用脚本遍历 `git rev-list --remotes=origin` 全部远端分支可达的 **232 个 commit**，对每棵树的 `migrations/schema.up.sql` 计算 SHA-256，并检查同树 `internal/database/database.go` 是否含 `INSERT INTO applied_migrations (name, checksum)`：
   - checksum runner 首次出现于 **`c4f2cca917c879b3598eff155e5e0fa33344ff88`**（2026-12-05 19:17:22 +08:00）；而 `schema.up.sql` 早在 `dff8531303fec37cc0e12c1d200337cac2a7a70e`（12-05 13:44）就合并成了当前的 `b1f03b71…`。
   - `51df5863…` 对应的 8 个 commit（`5b92a1e`、`24ba3a0`、`e2c737c`、`b5481e4`、`bc8e244`、`2f72379`、`2df48ce`、`6f81c70`）**全部是只写 `name` 的旧 runner**。
   - `65e76991…` 对应的 3 个 commit（`48b776d`、`48633ae`、`a8c70af`）**也全部是只写 `name` 的旧 runner**。
   - 只有第三个 `0fdfa65…` 在 `35c8a6c` 与 checksum runner 同树出现。
   - 推论：在仓库可见历史中，`applied_migrations.checksum = '51df…'` 或 `'65e…'` 的非空记录**不可能由那两个 commit 自带的 runner 自动写出**（可能来自未入库外部 runner、人工 SQL 或预先填写）。现有单测 `TestMigrateAcceptsLegacyBaselineChecksums` 也是手工写入这两行（`internal/database/migrate_it_test.go:171–175`，注释 `168` 明写“这里只伪造迁移记录”）。
4. **当版 `5b92a1e` / `48b776d` runner 写的是 NULL checksum，默认升级会走不到白名单**：这两个 commit 的 `internal/database/database.go:77–110`（具体建表与插入在 `:89–99`）建的是两列表：
   `CREATE TABLE IF NOT EXISTS applied_migrations (name TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`，插入语句为 `INSERT INTO applied_migrations (name) VALUES ($1)`，**没有 `checksum`**。
   当前升级时 `ensureMigrationsTable` 会执行 `ALTER TABLE applied_migrations ADD COLUMN IF NOT EXISTS checksum TEXT`（`internal/database/database.go:136–145`），旧行 `checksum` 变成 **NULL**。随后 `verifyApplied` **先判断 `!recorded.Valid`**（`database.go:190`）：默认 `Options{}` 在 `database.go:191–193` 直接返回 `ErrMigrationUncheckedsummed`，**根本到不了 `database.go:202–211` 的白名单分支**！只有 `TrustUncheckedsummed=true` 时走 `database.go:195` 回填**当前文件 checksum**，也不走白名单。
5. **`applied_migrations` 不在任何 `schema.up.sql` 文件里**：grep 三个历史与当前 `schema.up.sql` 均无 `applied_migrations`（`database.go:124` 注释也写明记录表独立于业务 schema、不进基线）。所以只执行历史 `schema.up.sql` 后库里**没有** `applied_migrations` 表，夹具必须显式建表并插入初始记录。为模拟旧 runner 建表后再被新版补列的真实演进，建议先建两列旧表、再执行 `ALTER TABLE ... ADD COLUMN checksum TEXT`（或直接按 `migrate_it_test.go:171–172` 三列建表，代码只按列名访问，列顺序无影响）。
6. **`48b776d` 当版完整 `Migrate` 会执行 3 个 `.up.sql` 文件并留下当前已删除的 patch 记录**：`48b776d:migrations/` 下有：
   - `schema.up.sql`（字典序第一：`.` ASCII 46 < `_` ASCII 95，见 `database.go:80` 说明；当版遍历 `database.go:49–62`）；
   - `schema_patch_20261204_self_register_feature_flag.up.sql`（SHA-256 `cf7a4a5f645b20495c4eb2369006310a8472165396ea488360623865249f3458`）；
   - `schema_patch_20261205_multi_vector_dimensions.up.sql`（SHA-256 `4a41e18d55a3d37213f8054299615a1d970ebbcebcc2b77304759095c6286e27`）。
   `48b776d` 的 `schema.up.sql` 本身已含裸 `vector`、`embedding_dim` 和维度触发器，两个 patch 写在 SQL 上也能重复跑（幂等）。但当前 `DEV0` 已把这两个 patch 合并删除（`dff8531` 删除 patch 文件），当前 `migrate` **只按当前嵌入 FS 的文件名遍历**（`database.go:99–119`），**从不删除或补写数据库里多出来的历史 patch 记录**。所以若夹具放入这两行历史 patch 记录（尤其旧 runner 留下的 `checksum=NULL`），升级后它们会原样残留为 NULL。因此计划里“全部已应用记录 checksum 与当前嵌入文件一致”的断言必须区分：
   - **最小基线夹具**（只预写 `schema.up.sql` 一行记录）：升级后 `applied_migrations` 行集**恰好等于**当前嵌入 `.up.sql` 集合（`DEV0` 为 6 行），此时可以断言行数相等 + 每行 checksum 等于当前文件摘要；
   - **含历史 patch 行的全量当版夹具**：必须断言“当前每个嵌入文件都有一行且 `checksum` 与当前一致”，同时显式断言残留历史行集合 == 预期历史 patch 文件名集合（它们不在当前 FS 中，属预期惰性残留，runner 不会碰它们）。
7. **`35c8a6c` 不能把 baseline-only DDL 配上 0001/0002 已应用记录**：`35c8a6c:migrations/` 同树已包含 `schema_0001_upgrade_20261210.up.sql` 与 `schema_0002_continuation_heartbeat.up.sql`（二者在 `35c8a6c` 的 SHA-256 分别为 `cff2f359…`、`8af6e8f3…`，与 `DEV0` 完全相同），但它的 `schema.up.sql` 是从冻结基线派生的，**不含 `ingest_tasks.queued_at`（0001 加）与 `messages.continuing_at`（0002 加）**（已 grep 核实）。如果夹具只跑 `schema.up.sql` 建表，却写入 0001/0002 的 `applied_migrations` 行，当前 runner 会跳过 0001/0002，`queued_at`/`continuing_at` 永远不会被加上，终态对比全新库必缺列。正确做法见 §4 的两种互斥合法夹具。
8. **`MigrateWithOptions` 不读 `MIGRATIONS_TRUST_UNCHECKSUMMED` 环境变量**：`internal/database/database.go` **没有 import `os`**，`Options.TrustUncheckedsummed`（`database.go:66–71`）完全由调用方传入。环境变量是在 `internal/config/config.go:310` 通过 `envBool("MIGRATIONS_TRUST_UNCHECKSUMMED", false)` 读取到 `cfg.MigrationsTrustUncheckedsummed`，再于 `cmd/server/main.go:250`、`internal/worker/run.go:33`、`cmd/adminctl/main.go:46`、`scripts/seed.go:48` 传给 `Options`。因此：
   - 在 `internal/database` 里直接调 `database.MigrateWithOptions(dsn, opts)` 的测试，**用 `t.Setenv("MIGRATIONS_TRUST_UNCHECKSUMMED", "true")` 不会生效**，必须显式传 `Options{TrustUncheckedsummed: true}`；
   - 若任务验收要验证“环境变量 → 启动第二次去掉后成功”，需用 `config.Load()`（或子进程拉起入口）测 `cfg.MigrationsTrustUncheckedsummed` 传递链，并注意 `config_test.go:20` 已把该环境变量列入测试隔离清理清单。

---

## 1. 三个白名单 checksum ↔ 真实 commit 对照与目标文件

来源：`DEV0` 的 `internal/database/database.go:31–45`（`legacyBaselineChecksums`）与 git 对象实测。白名单 map 的 key 是 64 位 hex 完整 SHA-256，匹配方式是 **map 精确 key 查找**（`database.go:205` `legacyBaselineChecksums[recorded.String]`），**不是前缀匹配**。

| 序号 / 建议 `<tag>` | 白名单 map 项（`database.go:42–44`） | `schema.up.sql` SHA-256（64 hex，测试硬编码校验值） | 真实对应 commit（完整 40 hex）与 Git blob SHA-1 | 提交时间 (+08:00) / 标题 | 行数 / 字节数 | 当版 runner 写记录方式 |
|---|---|---|---|---|---|---|
| 1 / `5b92a1e` | key `51df5863…748d881`，value `"5b92a1e"` | `51df58632a1a294f1d1bb8686db6e3d7617d8beef9d64aaa59f072991748d881` | commit `5b92a1e00aa2e005a687584c2d7e8023da71ed2a`；blob `8ba8a1a8894dabe42029cd8b4c3e85246e3e7858` | 2026-12-04 19:52:51 `chore(db): 合并开发期 SQL patch 回 schema 基线` | 409 行 / 21,771 B | 无 checksum 列，插 `('schema.up.sql')`（NULL） |
| 2 / `48b776d` | key `65e76991…12076`，value `"48b776d"` | `65e76991e13bee98b7147258fd1a72208b88dce36aa064156c0a7bf725312076` | commit `48b776dbba05fae9e35b90fc4b24e350f1278b30`；blob `a89e525c0e6cc250bc85ec5a3a40cd76117c47f8` | 2026-12-05 12:39:19 `feat(vector): 支持不同维度的 embedding 模型共存` | 436 行 / 23,262 B | 无 checksum 列；若跑完整目录会插 `schema.up.sql` + 2 个 `schema_patch_*` 共 3 行（NULL） |
| 3 / `0fdfa65` | key `0fdfa65a…4c026`，value `"0fdfa65(35c8a6c)"` | `0fdfa65aa29c3c6ddb4322e7b7ffe5eeaca194e825fdbefb25a3d09f2674c026` | **commit `35c8a6c2885f0610b06a8a574fa5160a06de06df`**（不是 `0fdfa65`！）；blob `ab85dd15430773eb7a27379ede5f153f72f84f4d` | 2026-12-21 16:59:21 `Merge branch 'chore/remove-stage-comments' into dev`（存续至子提交 `d62da30` 17:05:09） | 723 行 / 43,999 B | 有 checksum 列，写 `('schema.up.sql', '0fdfa65…')`；同树还有 0001、0002 |

**入库路径与命名建议**（严格对齐计划 `round-1-iteration-plan.md:455`）：

```text
internal/database/testdata/legacy_5b92a1e_schema.up.sql
internal/database/testdata/legacy_48b776d_schema.up.sql
internal/database/testdata/legacy_0fdfa65_schema.up.sql
```
- 第三个 `<tag>` 取 `0fdfa65`（与 checksum 前 7 位一致），**不要把 map 展示标签 `"0fdfa65(35c8a6c)"` 原样塞进文件名**（圆括号给 shell/URL 引用添麻烦）；commit 对应关系写在本清单与测试注释里。
- 放在 `internal/database/testdata/` 而不会污染生产嵌入：生产 `migrations/migrations.go:13` 用 `//go:embed *.sql` 只嵌 `migrations/` 顶层文件，`go test` 下读取 `testdata/` 常规路径即可，也不会被 `migrations.FS` 当成迁移执行。
- 文件内容纯度说明：三份均为公开 DDL + `CREATE EXTENSION IF NOT EXISTS vector, pg_trgm`（分两行语句），**无任何用户/业务数据或密钥**；但严格说不是“零 INSERT”——三份都带固定的 **7 行 `feature_flags` 字典初始化**（`5b92a1e` 在 `:386–393`、`48b776d` 在 `:413–420`、`35c8a6c` 在 `:415–422`），且 `35c8a6c` 尾部 `:441–450` 还有一条从 `settings` 表读取 `self_register_enabled` 的 `INSERT INTO feature_flags ... SELECT ... ON CONFLICT DO UPDATE`（新建空库 `settings` 为空，所以执行时不额外插行）。审查真实性说明里按此准确表述即可。

---

## 2. `schema.up.sql` 离线提取步骤（禁止测试运行时联网或切分支）

### 2.1 一次性开发/提取阶段（人工或独立生成脚本执行一次，不进 `go test`）

```bash
# 在完整 woodpecker 仓库根目录执行；全程 git show 只读对象库，不 git checkout、不切换工作区分支。
# 1) 若仓库是 shallow clone（git rev-parse --is-shallow-repository 输出 true），先一次性补全历史：
if [ "$(git rev-parse --is-shallow-repository)" = "true" ]; then
  git fetch --no-tags --unshallow origin '+refs/heads/dev:refs/remotes/origin/dev'
fi

# 2) 确认三个目标 commit 与中间边界 commit 都是本地已知对象
git cat-file -e 5b92a1e00aa2e005a687584c2d7e8023da71ed2a^{commit}
git cat-file -e 48b776dbba05fae9e35b90fc4b24e350f1278b30^{commit}
git cat-file -e 35c8a6c2885f0610b06a8a574fa5160a06de06df^{commit}
git cat-file -e d62da30942deb25b9a19d750a2c80a8cf5386502^{commit}

# 3) 按完整 commit SHA 逐字节导出（git show 输出 blob 原始字节，不改换行/编码）
mkdir -p internal/database/testdata
git show 5b92a1e00aa2e005a687584c2d7e8023da71ed2a:migrations/schema.up.sql \
  > internal/database/testdata/legacy_5b92a1e_schema.up.sql
git show 48b776dbba05fae9e35b90fc4b24e350f1278b30:migrations/schema.up.sql \
  > internal/database/testdata/legacy_48b776d_schema.up.sql
git show 35c8a6c2885f0610b06a8a574fa5160a06de06df:migrations/schema.up.sql \
  > internal/database/testdata/legacy_0fdfa65_schema.up.sql

# 4) 本地离线复核 SHA-256 与 Git blob ID（两条都应 100% 对上才提交 PR）
sha256sum internal/database/testdata/legacy_5b92a1e_schema.up.sql \
          internal/database/testdata/legacy_48b776d_schema.up.sql \
          internal/database/testdata/legacy_0fdfa65_schema.up.sql
# 预期（顺序同上三条路径）：
# 51df58632a1a294f1d1bb8686db6e3d7617d8beef9d64aaa59f072991748d881
# 65e76991e13bee98b7147258fd1a72208b88dce36aa064156c0a7bf725312076
# 0fdfa65aa29c3c6ddb4322e7b7ffe5eeaca194e825fdbefb25a3d09f2674c026
# 再用 git hash-object 按同一顺序核对三个 blob ID：
for f in legacy_5b92a1e_schema.up.sql legacy_48b776d_schema.up.sql legacy_0fdfa65_schema.up.sql; do
  printf '%s ' "$f"; git hash-object "internal/database/testdata/$f"
done
# 期望依次输出：
# legacy_5b92a1e_schema.up.sql 8ba8a1a8894dabe42029cd8b4c3e85246e3e7858
# legacy_48b776d_schema.up.sql a89e525c0e6cc250bc85ec5a3a40cd76117c47f8
# legacy_0fdfa65_schema.up.sql ab85dd15430773eb7a27379ede5f153f72f84f4d
```

注意事项：
- **禁止在 Go 测试运行时执行 `git fetch`、`git show` 或访问网络**：计划明确要求离线可复现、入库保存 SQL 原文、测试先校验 SHA-256 常量（`round-1-iteration-plan.md:455`）。这样 GitHub runner 默认 checkout（即使未来 fetch-depth 有限）也能直接跑测试。
- 提取后要核对 `git status --short`：只应出现 `internal/database/testdata/` 下 3 个新增 SQL（以及后续测试 `.go`），**不应出现任何 `migrations/*.sql` 变动**（工作区原有 `migrations/` 文件一个字节都不能碰）。
- 换行规则已核实：`DEV0:.gitattributes:8` 明确配置 `*.sql text eol=lf`（第 11 行 `.md` 亦固定 LF）。用 `git show` 重定向导出即原始 LF blob，不受 Windows CRLF 自动转换影响；仍建议在提交前跑一次 `sha256sum` 核对 §1 的 64 位常量。

### 2.2 测试内防伪造 SHA-256 校验（建议放无 build tag 的普通单测，PR 不带 PG 也能跑）

建议新建 `internal/database/legacy_fixture_guard_test.go`（**不加 `//go:build integration`**，这样 `backend` 普通单测 job 与 `postgres` job 都会运行）：
- 硬编码 `map[string]string`：文件名 → 上述 3 个 SHA-256 常量。
- `os.ReadFile(filepath.Join("testdata", name))` → `sum := sha256.Sum256(b)` → `hex.EncodeToString(sum[:])` 与常量严格相等，不等直接 `t.Fatalf`。
- **任何使用夹具建库的 PG 测试，第一步也必须先调用同一个校验 helper 再 `Exec` SQL**，保证即使有人绕过单测单独 `-run` PG 用例，伪造/损坏的 SQL 也绝不会先写进数据库再报错。
- 同时在此文件写迁移冻结守卫 `TestFrozenMigrationsSHA256`：直接读生产导出的 `migrations.FS`（`migrations/migrations.go:13–14` 导出变量）核对 §8 的 `DEV0` 六个文件哈希常量。注意**冻结清单断言固定 6 个已知文件哈希**，而“升级后 DB 记录与当前嵌入文件一致性”断言应从 `migrations.FS` 动态枚举 `.up.sql`（见 §6），这样未来新增 `schema_0006_*.up.sql` 时升级矩阵仍适用，只需冻结守卫保持原 6 文件不动并校验新文件命名合法。

---

## 3. `applied_migrations` 初始记录构造：三套互斥 SQL 模板

### 3.1 模板 A：checksum 白名单分支定向夹具（对应计划“按白名单回填为新 checksum”验收）

> **定位声明（必须写进测试注释供架构师审）**：本夹具在数据库里放入**非空**历史 SHA-256 记录，用于精确覆盖 `database.go:202–211` 的白名单回填分支。如 §0-3/0-4 所证，前两条非空记录不是对应 commit 当版 runner 原生产物；这是与既有 `migrate_it_test.go:157–183` 一致的显式分支前置构造。

在**已执行完对应历史 `legacy_<tag>_schema.up.sql`** 的临时库上执行（可与基线 DDL 放同一事务，模仿 runner 的“DDL + 记录同事务提交”语义，当前 runner 事务结构见 `database.go:151–180`）：

```sql
-- 模拟旧两列记录表经新版 ensureMigrationsTable 演进后的结构（name, applied_at, checksum）
CREATE TABLE IF NOT EXISTS applied_migrations (
    name       TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE applied_migrations ADD COLUMN IF NOT EXISTS checksum TEXT;

INSERT INTO applied_migrations (name, checksum, applied_at)
VALUES ('schema.up.sql', '<LEGACY_SHA256>', now());
```
其中 `<LEGACY_SHA256>` 按夹具取：
- `legacy_5b92a1e_schema.up.sql` → `51df58632a1a294f1d1bb8686db6e3d7617d8beef9d64aaa59f072991748d881`
- `legacy_48b776d_schema.up.sql` → `65e76991e13bee98b7147258fd1a72208b88dce36aa064156c0a7bf725312076`
- `legacy_0fdfa65_schema.up.sql` → `0fdfa65aa29c3c6ddb4322e7b7ffe5eeaca194e825fdbefb25a3d09f2674c026`

**为什么只预写 `schema.up.sql` 一行（不预写 0001/0002 或 patch 行）**：
- 最小夹具只执行了历史 `schema.up.sql`，没有执行当版后续增量；只记录 `schema.up.sql` 已应用，让当前真实 `MigrateWithOptions` 按字典序依次执行 `schema_0001`–`0005` 补齐，正好符合计划“`schema_0001`–`0005` 按字典序补齐且幂等”的验收。
- 升级后 `applied_migrations` 表里**没有当前 FS 之外的历史残留行**，因此可以严格断言：行数 == 当前嵌入 `.up.sql` 文件数（从 `migrations.FS` 动态算出，`DEV0` 为 6），且每一行 `checksum` 等于对应当前嵌入文件内容 SHA-256。

### 3.2 模板 B：当版 runner 原生产物（name-only / `checksum IS NULL`）——测拒绝与显式信任路径

用于覆盖计划 `round-1-iteration-plan.md:468` 的 `ErrMigrationUncheckedsummed` 与显式信任路径，同时也是对 §0-4 真实迁移行为的端到端验证。

**B1（`5b92a1e` 真实当版完整产物）**：执行 `legacy_5b92a1e_schema.up.sql` 后执行：
```sql
CREATE TABLE applied_migrations (
    name       TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO applied_migrations (name) VALUES ('schema.up.sql');
```
（当版 `5b92a1e:migrations/` 只有 `schema.up.sql` 一个 `.up.sql`，所以真实完整跑当版 `Migrate` 就只产生这 1 行。已核对 `git ls-tree` 文件列表。）

**B2（`48b776d` 真实当版完整产物）**：当版 `48b776d` 若完整执行 `Migrate`，除 `schema.up.sql` 外还会执行两个 `schema_patch_*` 文件并按字典序插入两行。完整还原时，先按顺序执行从 `48b776dbba05fae9e35b90fc4b24e350f1278b30` 提取的两个 patch SQL（或执行 `48b776d` 完整迁移目录 SQL），然后：
```sql
CREATE TABLE applied_migrations (
    name       TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO applied_migrations (name) VALUES
  ('schema.up.sql'),
  ('schema_patch_20261204_self_register_feature_flag.up.sql'),
  ('schema_patch_20261205_multi_vector_dimensions.up.sql');
```
若采用更省事的 **B2-lite**（只执行 `48b776d` 基线 SQL、只插 `('schema.up.sql')` 一行 NULL 记录，表结构保持两列无 `checksum`），它同样是合法的“基线已跑、补丁未跑、尚无 checksum 列”的中间态（runner 每个文件单独事务，`database.go:77–112`，进程可在第 1 个文件提交后、第 2 个 patch 前退出）。**B2-lite 升级后 `applied_migrations` 也只有当前 6 个文件对应的行，便于做全表 checksum 断言；B2 完整版则多 2 个 `checksum=NULL` 的残留历史 patch 行，按 §0-6 第二条断言口径验证。** 建议 B2-lite 放主断言，B2 完整版单列一个子用例专门验证残留 patch 行不被误改也不阻断启动。

预期行为（代码行号均在 `DEV0` `internal/database/database.go`）：
1. `ensureMigrationsTable`（`:126–145`）在事务 + advisory lock 内给表补上 `checksum` 列（`:142`），旧行变为 `NULL`。
2. `verifyApplied` 读到 `!recorded.Valid`（`:190`）：
   - 默认 `Options{}`：返回包装了 `ErrMigrationUncheckedsummed` 的错误（`:192` 用 `%w` 包装，`errors.Is(err, ErrMigrationUncheckedsummed)` 为 true）；事务 defer rollback（`:155`），不执行基线、不写增量记录、不回填 checksum。
   - `Options{TrustUncheckedsummed: true}`：在 `:195` 执行 `UPDATE applied_migrations SET checksum = $1 WHERE name = $2` 把 `schema.up.sql` 回填为**当前嵌入 `schema.up.sql` 的 SHA-256**（`DEV0` 为 `b1f03b71…`，**不是** `51df`/`65e`），并提交（`:200` `tx.Commit()`）。随后基线不重跑（claim 未插入新行，`applyMigration` 在 `:171–173` 走 verify 分支返回 `false`），`schema_0001`–`0005` 正常执行。
3. 第三次再调用 `MigrateWithOptions(dsn, Options{})`（不带 Trust）：所有行 `checksum` 非空且等于当前文件哈希 → 走 `verifyApplied` `:202` 不相等判断为 false → `:216` 返回 nil → 全部跳过，成功且 `applied_at` 全部不变。

### 3.3 模板 C：第三个基线 `35c8a6c`（`0fdfa65…`）的两种真实可达初始状态

`35c8a6c` 同树已经包含 `schema_0001` 和 `schema_0002`（两个文件与 `DEV0` 字节相同，SHA-256 分别为 `cff2f3591c4efd442a567ee16e41a731495617f0c50434bffbc56a11dc107006` 与 `8af6e8f3f361c188d27fa742350a2fb17e67e56b6d7fc0a714a67c6e260a3855`），当版 runner 写 `(name, checksum)`（`35c8a6c:internal/database/database.go:148–178`）。因此它有两种真实可达状态：

**C1（主矩阵用）首次部署在基线提交后、增量执行前中断/失败**：
- DDL：只执行 `legacy_0fdfa65_schema.up.sql`。
- 初始记录：三列 `applied_migrations`（含 `checksum` 列）+ **只插一行** `('schema.up.sql', '0fdfa65aa29c3c6ddb4322e7b7ffe5eeaca194e825fdbefb25a3d09f2674c026')`。
- 真实性依据：当版 runner 在 `applyMigration` 内对每个文件独立开事务、执行 SQL 后 `tx.Commit()`（`35c8a6c:internal/database/database.go:150–175`），下一个文件 `schema_0001` 尚未 claim 时进程崩溃/机器重启，就留下这个精确状态（`schema.up.sql` 已提交且有 `0fdfa…` checksum，0001/0002 未记录也未执行）。
- 当前 `MigrateWithOptions` 预期：
  - `schema.up.sql` 已有非空 `0fdfa…` ≠ 当前 `b1f03…` → 命中 `legacyBaselineChecksums` 白名单分支（`database.go:205` map 含第三个 key）→ `:208` 只 `UPDATE checksum` 为当前 `b1f03…`（**不动 `applied_at`**），`:211` commit，不重跑基线 SQL；
  - 随后按字典序执行 `schema_0001` → `schema_0002` → `schema_0003` → `schema_0004` → `schema_0005`，各插入一行并记录当前 checksum。升级后共 6 行（或当前 FS 动态总数），全部与当前文件哈希一致。

**C2（补充对照）`35c8a6c` 当版 `Migrate` 已完整跑完的库**：
- DDL：依次执行 `35c8a6c:migrations/schema.up.sql`、`schema_0001_upgrade_20261210.up.sql`、`schema_0002_continuation_heartbeat.up.sql`（0001/0002 字节与当前相同，测试中可直接读 `migrations.FS.ReadFile(...)` 执行，但执行前先断言其 SHA-256 等于上面两个常量，防未来基线改动假设失真）。
- 初始记录：三列 `applied_migrations` 写入 3 行真实 checksum：
  - `('schema.up.sql', '0fdfa65aa29c3c6ddb4322e7b7ffe5eeaca194e825fdbefb25a3d09f2674c026')`
  - `('schema_0001_upgrade_20261210.up.sql', 'cff2f3591c4efd442a567ee16e41a731495617f0c50434bffbc56a11dc107006')`
  - `('schema_0002_continuation_heartbeat.up.sql', '8af6e8f3f361c188d27fa742350a2fb17e67e56b6d7fc0a714a67c6e260a3855')`
- 当前 `MigrateWithOptions` 预期：`schema.up.sql` 走白名单回填 checksum（不重跑 DDL），0001/0002 checksum 与当前一致直接跳过（不重跑 0001 的 HNSW 清理/向量 ALTER），只执行 `schema_0003`–`schema_0005`。最终终态同样与全新库对比关键结构。

---

## 4. B-02 历史升级场景总清单（表驱动初稿）

下表把“3 个基线 × 初始记录语义”整理成明确的测试场景，避免把“白名单定向夹具”和“真实 NULL 记录”混在一个断言里。

| 场景 ID | 基线 SQL | 初始 `applied_migrations` | 调用 `MigrateWithOptions` 参数 | 预期结果与关键断言 |
|---|---|---|---|---|
| `upgrade_5b92_whitelist` | `legacy_5b92a1e_schema.up.sql` | 模板 A：`schema.up.sql` checksum=`51df…` | `Options{}` | 成功；`schema.up.sql` 行 checksum 被白名单回填为当前 `migrations.FS` 的 `schema.up.sql` sha256，`applied_at` 不变；补齐全部当前增量；当前嵌入文件每行 checksum 匹配；第二次 `Migrate` 幂等且所有行 `applied_at` 不变 |
| `upgrade_48b776d_whitelist` | `legacy_48b776d_schema.up.sql` | 模板 A：`schema.up.sql` checksum=`65e7…` | `Options{}` | 同上；另断言升级后 `chunks.embedding` 为裸 `vector`、`embedding_dim` 存在、`uq_model_entries_default` 索引存在 |
| `upgrade_0fdfa65_c1_baseline_only` | `legacy_0fdfa65_schema.up.sql` | 模板 C1：仅 `schema.up.sql` 行 checksum=`0fdfa…` | `Options{}` | 同上；额外断言 C1 基线原本缺少的 `ingest_tasks.queued_at` 与 `messages.continuing_at` 已补齐（防止误预写 0001/0002 记录跳列） |
| `upgrade_0fdfa65_c2_completed`（建议补充） | `35c8a6c` 的 baseline + 0001 + 0002 | 模板 C2：3 行 checksum | `Options{}` | 只补 `0003` 及以后；0001/0002 的 `applied_at` 不变；最终结构与全新库一致 |
| `runner_null_default_reject_5b92` | `legacy_5b92a1e_schema.up.sql` | 模板 B1：两列表、1 行 NULL checksum | `Options{}` | 返回错误满足 `errors.Is(err, database.ErrMigrationUncheckedsummed)`；`schema.up.sql` 记录 checksum 仍为 NULL；增量未执行（如 `ingest_tasks.queued_at` 不存在） |
| `runner_null_trust_then_restart_5b92` | 同上初始库（可复用独立新临时库） | 模板 B1 | 第一次 `Options{TrustUncheckedsummed:true}`；第二次 `Options{}` | 第一次成功并把 `schema.up.sql` checksum 回填为**当前文件 sha256**（非 `51df…`）；第二次不传 Trust 成功且全部 `applied_at` 不变 |
| `runner_null_default_reject_48b_lite` / `trust` | `legacy_48b776d_schema.up.sql` | 模板 B2-lite（两列表、仅 `schema.up.sql` NULL 行） | 先 `Options{}` 再 `Options{TrustUncheckedsummed:true}` | 与上两行相同 |
| `runner_48b_full_patches_residual`（可选增强） | 执行 `48b776d` 当版完整 3 个 `.up.sql`（或基线后跑两个 patch） | 模板 B2（3 行 NULL name-only） | 先 `Options{}`（期望 `ErrMigrationUncheckedsummed`）→ 再 `Options{TrustUncheckedsummed:true}` | 信任路径成功；当前所有嵌入文件记录 checksum 与当前一致；残留的 2 行 `schema_patch_20261204…`、`schema_patch_20261205…` 记录仍在且 runner 不报错（若断言行集合需把这 2 个历史名列入预期集合，见 §0-6） |

> **注意区分测试层级**：计划 `:468` 括号里的 `MIGRATIONS_TRUST_UNCHECKSUMMED=true` 是组合根环境变量。要测环境变量名本身，补一个小型配置/进程测试：`t.Setenv("MIGRATIONS_TRUST_UNCHECKSUMMED", "true")` 后调 `config.Load()` 断言 `cfg.MigrationsTrustUncheckedsummed == true`（`internal/config/config.go:310`）；或直接验证 `cmd/server` 启动时把它传给 `database.MigrateWithOptions`（`cmd/server/main.go:250`）。不要只在 `database` 包里 `t.Setenv` 后调 `MigrateWithOptions` 当作验证了环境变量。

---

## 5. 隔离临时 PG database、代表性旧数据与终态断言清单

### 5.1 临时 database 生命周期与安全护栏（不要用 `testdb` 共享清表）

计划要求测试自建/自毁独立临时 database（随机名带 `_test`），不依赖 `testdb` 共享清表（`round-1-iteration-plan.md:447,456`），也不用现有 `scratchDSN` 的单库多 schema 模式（`migrate_it_test.go:35–63`）。独立 database 还有两个额外好处：
- `schema.up.sql` 里的 `CREATE EXTENSION IF NOT EXISTS vector; CREATE EXTENSION IF NOT EXISTS pg_trgm;`（`schema.up.sql:16–17`）直接在独立临时库的 `public` 下生效，不和别的测试 schema `search_path` 互相干扰；
- 当前 runner 的 advisory lock key 是 `pg_advisory_xact_lock(hashtext(current_database()))`（`database.go:133,159`），按**数据库名**加锁——同库不同 schema 的 `scratchDSN` 会共用一把锁并干扰 `current_schema()`/`pg_indexes.schemaname = current_schema()` 判断（`schema_0001:17` 用 `current_schema()`），独立 database 才干净。

**推荐安全实现要点**：
1. 构建标签与 skip 口径：PG 测试文件加 `//go:build integration`（CI `postgres` job 在 `.github/workflows/ci.yml:82–84` 以 `go test -tags=integration -p 1 -count=1 ./...` 并注入 `TEST_DSN` 运行）。仅当 `TEST_DSN` 为空或无法 `url.Parse` 成含 scheme 的 URL 时 `t.Skip`（与现有 `migrate_it_test.go:38–44` 一致：本地无 PG 默认集成测试可跳过，CI 真 PG job 中 **0 新增 skip**，符合计划 §0.3/E-02 的 skip 白名单）。
2. **管理连接与目标连接的 DSN 分离**：用 `TEST_DSN` 原值打开管理用 `adminDB`（CI 中库名为 `woodpecker_test`，自带 `_test`），在 `adminDB` 上只执行 `CREATE DATABASE "<tmp>"` 和测试结束的 `DROP DATABASE IF EXISTS "<tmp>" WITH (FORCE)`；**绝不对 `TEST_DSN` 指向的原库跑迁移或清表**。
3. **临时库名强校验**：随机名格式固定为 `fmt.Sprintf("wp_b02_%s_test", hex16)`（16 位随机 hex），在拼 SQL 前用正则 `^wp_b02_[0-9a-f]{16}_test$` 自校验并加双引号引用标识符；名字以 `_test` 结尾，满足所有 `_test` 库名护栏。目标 DSN 由解析后的 `TEST_DSN` URL 替换 `u.Path = "/" + tmpName`、保留原 query（含 `sslmode`），并可显式设 `q.Set("search_path", "public")`。
4. **清理顺序**：`t.Cleanup` 先关闭本用例打开的所有目标 `*sql.DB` 和 GORM `*gorm.DB`（先取 `sqlDB, _ := gdb.DB(); sqlDB.Close()`）再关闭 management 之前执行 `DROP DATABASE ... WITH (FORCE)`（PG17 支持 `FORCE` 强制断开残留连接）；若需排查连接残留，先 `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`（参数传 tmpName 字符串）再 DROP。
5. **执行历史基线 SQL 的方式**：`pgx` stdlib 无参数 `Exec(string(sqlBytes))` 走简单查询协议支持多语句（`database.go:16` import 注释即说明此机制）。夹具初始化建议显式包在单个 `sql.Tx`（`tx.ExecContext(ctx, string(content))`）里执行建基线 + 建 `applied_migrations` + 插入初始记录后 `tx.Commit()`，保证夹具初始状态原子、没有半初始化临时库。

### 5.2 插入旧数据的时机与跨 3 个基线通用的代表性旧数据 SQL 初稿

**顺序严格按**：`历史基线 SQL` → `建 applied_migrations + 写初始记录` → **插入代表性旧数据** → `调用真实 database.MigrateWithOptions`。
放在迁移**之前**插入，才能让 `schema_0001`/`0002`/`0005` 的历史数据回填与清洗逻辑真正作用到旧行上；若迁移后才插旧数据，测到的只是新代码写入，不是升级清洗。

以下 SQL 在 `5b92a1e`、`48b776d`、`35c8a6c` 三份基线建出的表上均可直接执行（只用三版共有列，**不引用** `gen_version`、`continuing_at`、`queued_at` 等后加列；已核对 `source_index` 在三版 `message_citations` 中都存在）：

```sql
-- 1) 用户、知识库、成员
INSERT INTO users (username, password_hash) VALUES ('u_b02_owner', 'legacy-not-a-login-hash');
INSERT INTO knowledge_bases (name, created_by)
VALUES ('kb_b02_legacy', (SELECT id FROM users WHERE username = 'u_b02_owner'));
INSERT INTO kb_members (kb_id, user_id, role)
SELECT k.id, u.id, 1 FROM knowledge_bases k, users u
WHERE k.name = 'kb_b02_legacy' AND u.username = 'u_b02_owner';

-- 2) 模型服务与条目：尊重 uq_model_entries_default(purpose) WHERE is_default 全局部分唯一索引！
--    同一 purpose 在迁移前就全库最多 1 行 is_default=TRUE（该索引在 3 个旧基线里已存在，行号分别为 85/85/87）。
--    平台 chat 条目先非默认，私有 chat 条目占 purpose=1 唯一默认位（复现私有默认残留）；平台 embedding 条目占 purpose=2 默认（验证 0005 不清平台默认）。
INSERT INTO model_services (name, base_url, api_key_enc, owner_user_id)
VALUES ('svc_b02_plat', 'https://plat.example.invalid/v1', decode('00112233', 'hex'), NULL);
INSERT INTO model_services (name, base_url, api_key_enc, owner_user_id)
VALUES ('svc_b02_priv', 'http://priv.example.invalid/v1', decode('44556677', 'hex'),
        (SELECT id FROM users WHERE username = 'u_b02_owner'));

INSERT INTO model_entries (service_id, purpose, model_name, is_default)
SELECT id, 1, 'plat-chat-b02', FALSE FROM model_services WHERE name = 'svc_b02_plat';
INSERT INTO model_entries (service_id, purpose, model_name, is_default)
SELECT id, 2, 'plat-emb-b02', TRUE FROM model_services WHERE name = 'svc_b02_plat';
INSERT INTO model_entries (service_id, purpose, model_name, is_default)
SELECT id, 1, 'priv-chat-b02', TRUE FROM model_services WHERE name = 'svc_b02_priv';

-- 3) 文档（1 条干净、1 条带 userinfo 供升级时 0005 清洗）与 document_files
INSERT INTO documents (kb_id, type, name, repo_url, created_by)
SELECT k.id, 1, 'clean-repo-b02', 'https://git.example.com/org/clean.git', u.id
FROM knowledge_bases k, users u WHERE k.name = 'kb_b02_legacy' AND u.username = 'u_b02_owner';
INSERT INTO documents (kb_id, type, name, repo_url, created_by)
SELECT k.id, 1,
       'https://oauth2:DIRTYLEGACY@gitlab.example.com/g/r.git',
       'https://oauth2:DIRTYLEGACY@gitlab.example.com/g/r.git', u.id
FROM knowledge_bases k, users u WHERE k.name = 'kb_b02_legacy' AND u.username = 'u_b02_owner';
INSERT INTO document_files (document_id, path)
SELECT id, 'README.md' FROM documents WHERE name = 'clean-repo-b02';

-- 4) 1024 维向量 chunk：不写死大字符串，SQL 生成 1024 个 0.001；省略 embedding_dim 让触发器或 0001 补齐
INSERT INTO chunks (document_id, kb_id, content, chunk_index, file_path, embedding)
SELECT d.id, d.kb_id, '历史知识片段 B02', 0, 'README.md',
       (SELECT '[' || string_agg('0.001', ',') || ']' FROM generate_series(1, 1024))::vector
FROM documents d WHERE d.name = 'clean-repo-b02';

-- 5) 会话、提问与中断回答、引用、排队/已完成任务
INSERT INTO conversations (kb_id, user_id, title)
SELECT k.id, u.id, '历史会话 B02' FROM knowledge_bases k, users u
WHERE k.name = 'kb_b02_legacy' AND u.username = 'u_b02_owner';
INSERT INTO messages (conversation_id, role, content, interrupted, continuing)
SELECT id, 1, '历史提问 B02-Q1', FALSE, FALSE FROM conversations WHERE title = '历史会话 B02';
INSERT INTO messages (conversation_id, role, content, interrupted, continuing)
SELECT id, 2, '历史回答 B02-A1 [1]', TRUE, FALSE FROM conversations WHERE title = '历史会话 B02';

INSERT INTO message_citations (message_id, document_id, seq, source_index, file_path, snippet)
SELECT m.id, d.id, 1, 1, 'README.md', '历史知识片段 B02'
FROM messages m, documents d
WHERE m.content = '历史回答 B02-A1 [1]' AND d.name = 'clean-repo-b02';

INSERT INTO ingest_tasks (document_id, type, status)
SELECT id, 1, 1 FROM documents WHERE name = 'clean-repo-b02';  -- status=1 queued：0001 应回填 queued_at
INSERT INTO ingest_tasks (document_id, type, status)
SELECT id, 1, 3 FROM documents WHERE name = 'clean-repo-b02';  -- status=3 成功：queued_at 应保持 NULL

-- 6) 旧 settings 开关与审计（干净行 + 带凭据行各一）
INSERT INTO settings (key, value) VALUES ('self_register_enabled', 'true'::jsonb);
INSERT INTO audit_logs (action, detail) VALUES ('b02.clean', '{"keep": 1, "ok": true}'::jsonb);
INSERT INTO audit_logs (action, detail) VALUES
  ('b02.dirty', '{"url": "https://ci:DIRTYAUDIT@git.example.com/r.git", "n": 7}'::jsonb);
```
（在 `35c8a6c` 基线上执行上面 SQL 时，`schema.up.sql` 尾部的 settings→feature_flags 迁移已在建基线时跑过，那时 `settings` 还是空表；随后这里插入的 `settings` 行会由紧随其后的 `schema_0001:56–67` 处理，三基线路径一致。）

**`settings` → `feature_flags` 两个子变体建议**：
- 变体 1（`updated_by IS NULL`）：上面默认插入，迁移后断言 `feature_flags` 中 `key='self_register'` 的 `enabled = TRUE`（由 `schema_0001:60–67` 迁移）。
- 变体 2（管理员已改过开关，`updated_by IS NOT NULL`）：把上面的 `feature_flags` 对应行改为 `enabled=FALSE, updated_by=(SELECT id FROM users WHERE username='u_b02_owner')`，保留 `settings` 为 `'true'`；迁移后断言 `enabled` **仍为 FALSE**（不被旧 settings 覆盖，`schema_0001:54–67` 注释与 SQL 条件）。

### 5.3 升级后断言清单（可观察结构 + 持久化数据 + 幂等记录）

1. **`applied_migrations` 精确断言（动态枚举 `migrations.FS`）**：
   - 用 `fs.ReadDir(migrations.FS, ".")` 过滤非目录且 `strings.HasSuffix(name, ".up.sql")`，构造 `want := map[string]string{文件名: sha256(内容)}`（不要硬编码文件数 6，未来加 `0006` 仍正确）。
   - 最小夹具（模板 A / B1 / B2-lite / C1 / C2 均无 patch 残留）：查询全表 `SELECT name, checksum, applied_at FROM applied_migrations`，断言行数 == `len(want)`，`map[name]checksum` 与 `want` **逐项 DeepEqual**，所有 `checksum.Valid && checksum.String != ""`。
   - 含历史 patch 残留行夹具（模板 B2）：对每个 `want` 中的 `name` 单独查行存在且 `checksum == want[name]`；再查 `SELECT name FROM applied_migrations WHERE name NOT IN (<当前文件列表>)` 的结果集合恰等于预期残留 patch 名集合（当前即那两个 `schema_patch_20261204…/20261205…`）。
   - **白名单回填不碰 `applied_at`**：`schema.up.sql` 初始行的 `applied_at`（插入时记录或迁移前 `SELECT` 出来）与迁移后 `applied_at` 用 Go `time.Time.Equal` 比较相等（`database.go:195,208` 的 UPDATE 只改 `checksum`）。
   - **白名单只回填 checksum、不重跑基线**：基线 SQL 里有大量非幂等 `CREATE TABLE <name>`（无 `IF NOT EXISTS`），若误重跑基线必报 `42P07 duplicate_table`；升级成功本身即证明未重跑。再辅以原插入的 marker 行数不变断言。
2. **升级后关键结构断言**：
   - `messages.gen_version` 存在，`is_nullable='NO'`、`column_default` 含 `0`（来自 `schema_0004_message_gen_version.up.sql:6` 的 `BIGINT NOT NULL DEFAULT 0`）；预插入的旧 `messages` 行迁移后 `gen_version = 0`。
   - `ingest_tasks.queued_at` 存在；`messages.continuing_at` 存在；`chunks.embedding_dim` 存在且 `chunks.embedding` 的 `udt_name = 'vector'`。
   - 唯一索引/约束：`pg_indexes` 中存在 `uq_model_entries_default`，且 `indexdef` 含 `UNIQUE`、按 `purpose`、`WHERE (is_default = true)`（`pg_get_indexdef` 文本以子串断言 `uq_model_entries_default`、`ON public.model_entries`、`is_default`，不要硬编码括号的精确空格，PG 不同版本 `pg_get_indexdef` 格式化可能有细微差别，可用 `pg_index`/`pg_constraint` 系统表或 `indexdef` 规范化空白后断言关键子串）。
   - `api_tokens.scope` 相关约束：核对模型定义——当前 `api_tokens.scope` 是 `VARCHAR(16) NOT NULL DEFAULT 'full'`（`migrations/schema.up.sql:395`），**代码里没有 `CHECK (scope IN (...))` 约束**（grep 基线与 0001–0005 确认只有列默认值和非空约束，0005 只改列注释为 `'权限范围：full 读写，read 只读'`，`schema_0005:42`）！所以这里不要断言存在 scope CHECK 约束，应断言：`scope` 列默认 `'full'`、NOT NULL、`scope` 列注释包含 `read` 且不包含 `readonly`（沿用现有测试 `migrate_it_test.go:273–276` 的 `col_description` 口径），`api_tokens` 表 `token_hash` 唯一约束存在。
3. **原有数据行数与内容未被意外破坏**（迁移前后各查一次快照对比）：
   - 行数必须**完全不变**的表：`users`、`knowledge_bases`、`kb_members`、`model_services`、`model_entries`、`documents`、`document_files`、`chunks`、`conversations`、`messages`、`message_citations`、`ingest_tasks`、`audit_logs`、`settings`、`feature_flags`（三基线种子均为 7 行，`0001` 的 `ON CONFLICT DO NOTHING` 不会加新行）。
   - 字段值必须**逐字节不变**的行/列（用快照前后 `md5` 或查询值直接 `assert.Equal`）：
     - `users.username`、`knowledge_bases.name`、`documents` 中干净行的 `name` 和 `repo_url`（不含 userinfo，0005 的 `WHERE` 不命中，连 `UPDATE` 都不执行）、`messages.content` / `role` / `interrupted`、`message_citations` 的 `seq/source_index/snippet`；
     - `chunks.content` 与向量本身：`embedding = (迁移前向量文本)::vector` 或 `vector_dims(embedding)=1024` 且抽样距离/向量串相等（`0001:24` `ALTER COLUMN TYPE vector USING embedding::vector` 不改数值）；
     - 非 userinfo 的干净 `audit_logs.detail`（`{"keep":1,"ok":true}`）迁移后 `detail = '{"keep":1,"ok":true}'::jsonb`。
   - **允许且必须发生变化的预期迁移效果单独断言**：
     - 脏文档清洗：`repo_url` → `https://gitlab.example.com/g/r.git`；`name` → `https://gitlab.example.com/g/r.git`（name 通用正则只剥 scheme 后 userinfo 含 `@`，结果同为 `https://gitlab.example.com/g/r.git`），不含 `DIRTYLEGACY`；
     - 脏审计清洗：`detail->>'url'` = `https://git.example.com/r.git`，`detail->>'n'` 仍是字符串/数字 `'7'`（`jsonb_typeof(detail->'n') = 'number'`），凭据 `DIRTYAUDIT` 消失；
     - 私有默认清理：私有 `priv-chat-b02` 的 `is_default` 变 `FALSE`；平台 `plat-emb-b02`（purpose=2）的 `is_default` 保持 `TRUE`；
     - `gen_version` 旧行补 0、queued 任务 `status=1` 的 `queued_at` 非 NULL 而 `status=3` 的为 NULL（`schema_0001:71–74`）、`chunks.embedding_dim = vector_dims(embedding) = 1024`（`schema_0001:25–30`）。
4. **连续调用幂等**：紧接上面再调一次 `database.Migrate(dsn)`（或 `MigrateWithOptions(dsn, Options{})`）→ 无错误；所有 `applied_migrations.applied_at` 与第二次调用前完全一致；业务表行数、关键字段快照完全一致；`feature_flags.self_register` 仍为原值（注意 `0001` 的 `UPDATE feature_flags ... SET updated_at = now()` 如果重跑会刷新 `updated_at` 并覆盖值，所以**业务表关键字段快照不变 + 当前文件行数不变 + `applied_at` 不变**能证明 `0001` 没有被重复执行）。
5. **终态结构对比（全新库 vs 3 个基线最小升级库）**：
   - 另起独立临时库执行真实 `database.Migrate(dsn)` 从零建库（作为 `fresh` 对照）。
   - 因为每个场景都是独立临时 database 的 `public` schema（不是 `scratchDSN` 自定义 schema），直接比较：
     - 列集合与定义：`SELECT table_name, column_name, data_type, udt_name, is_nullable, COALESCE(column_default,''), COALESCE(character_maximum_length,0) FROM information_schema.columns WHERE table_schema='public' ORDER BY 1,2`（带上 `udt_name` 与长度才能区分 `USER-DEFINED` 的 `vector` 和其他自定义类型/ varchar 长度）。
     - 索引集合：`SELECT tablename, indexname, regexp_replace(indexdef, '\s+', ' ', 'g') FROM pg_indexes WHERE schemaname='public' ORDER BY 1,2`（主键隐式索引两边同名，因为表名和主键约束名相同）。
   - 静态 DDL 预检结论（已用脚本解析 `CREATE TABLE` 列、约束、`CREATE INDEX` 集合对比三份历史基线与当前 `schema.up.sql`）：
     - 三份基线的表集合与当前基线**完全一致**（无缺表/多表）；
     - `5b92a1e` 相对当前基线的唯一列/索引结构差异是：`chunks.embedding` 为 `vector(1024)`（当前为裸 `vector`）、缺 `chunks.embedding_dim`、多 `idx_chunks_hnsw`——全部由 `schema_0001:9–50` 显式处理（`0001:14–23` 会按 `pg_indexes` 删掉 `chunks` 上所有 HNSW 索引，包括 `idx_chunks_hnsw`）。列内联/表级约束与当前基线无差异。`48b776d` 基线 DDL 与当前基线在列和约束上已无差异（它已合并多向量 DDL），两者与当前基线都同样依赖 `0001` 补 `queued_at`、`0002` 补 `continuing_at`、`0004` 补 `gen_version`（当前基线本身也不含这三列）。
     - 因此在迁移刚结束时（未触发运行时懒建 HNSW），预期上述列查询与索引查询差异为 **0**。如果实测真 PG 有差异，按计划 `:460` 交架构师决定是否新增 `schema_0006_*.up.sql` 修复，测试固化差异覆盖。
   - **不要断言所有列注释完全一致**：`schema_0003` 只注释 `ingest_tasks.queued_at` 和 `messages.continuing_at`（`0003:2–3`），`schema_0005` 只注释 `api_tokens.scope`、`documents.repo_url`、`messages.continuing`、`messages.continuing_at`（`schema_0005:42–45`）。合并后总共只覆盖 **5 个不同列**；历史基线里其他曾改过的列注释不会被 `schema.up.sql` 重跑更新，升级库保留旧注释属预期现象，不应误判为结构差异。注释断言只针对这 5 个由增量管理的列（外加 `gen_version` 的 `schema_0004:7` 注释，共 6 列）即可。

### 5.4 API + 2 Worker 并发迁移与多库并发说明

- **同一临时库 3 进程并发**：模拟 1 个 API + 2 个 Worker 同时启动，跑两组（空全新库 1 组 + 每个 legacy 升级前状态各 1 组）：用 `start := make(chan struct{})` 同时放行 3 个 goroutine，每个 goroutine 调真实导出函数 `database.MigrateWithOptions(dsn, database.Options{})`（与 `cmd/server/main.go:250`、`internal/worker/run.go:33` 相同入口），`select` 等 3 个结果并设 60s 总超时防死锁挂死。断言 3 个 error 全为 nil、错误文本不含 `40P01`/`deadlock`/`duplicate key`；最终 `applied_migrations` 行集合与 checksum 与单进程结果一致、marker 业务数据行数不变、`gen_version` 列只加一次。
- **精确一次执行计数微证明（可选但很强）**：真实 `MigrateWithOptions` 固定使用 `migrations.FS` 不能注入计数 SQL；同包测试可另起一个干净临时库，调未导出的 `migrate(dsn, customFS, Options{})`（`database.go:88`），`customFS` 用 `fstest.MapFS` 放一个 `schema.up.sql`（如 `CREATE TABLE mig_counter(n INT NOT NULL); INSERT INTO mig_counter VALUES (0);`）和一个非幂等增量 `schema_0001_count.up.sql`（内容 `UPDATE mig_counter SET n = n + 1;`，**不可重复执行**——如果锁失效被执行两次，`n` 会变成 2 或报错，立即暴露）。3 goroutine 并发跑 `migrate` 后断言 `n == 1`、`applied_migrations` 恰好 2 行。现有 `TestMigrateConcurrentRunners`（`migrate_it_test.go:297–321`）跑的是纯幂等 `ALTER TABLE ADD COLUMN`，本测试补上“非幂等 DML 恰好执行 1 次”的更强证据。
- 额外测 `applied_migrations` 初始化并发安全：`ensureMigrationsTable` 注释特别提到并发 `CREATE TABLE IF NOT EXISTS` 需放在 advisory lock 内防撞 `pg_type` 唯一键（`database.go:124–135`）——空库 3 进程同时首次进入 `MigrateWithOptions` 正好真实覆盖 `ensureMigrationsTable` 的并发建表分支。

---

## 6. 拒绝、无 checksum 信任与非白名单负向测试清单

下面条件聚焦的小场景可以在临时 PG 库上用 `package database` 内部测试直接调未导出的 `migrate(dsn, fsys, opts)` 配合 `fstest.MapFS`（沿用现有 `migrate_it_test.go:76–184` 的做法），也可在真实基线临时库上用 `MigrateWithOptions` 跑关键几条。推荐核心 3 条基线白名单与 NULL 拒绝走真实 `MigrateWithOptions`，纯 checksum 条件组合走小 FS 快速表驱动：

| 用例 | 预置 `applied_migrations` 状态 | 调用参数 | 预期结果与行号依据（`DEV0`） |
|---|---|---|---|
| 随机/篡改 checksum | `schema.up.sql` 行 `checksum = 'deadbeef…'`（64 位非白名单 hex） | `Options{}` | `errors.Is(err, ErrMigrationMismatch)`（`database.go:213` `%w` 包装）；原错误 checksum 原样保留（事务 rollback，`deadbeef` 不被覆盖）；增量文件未执行（对照 `migrate_it_test.go:280–294`） |
| 非白名单更老基线真实 checksum（3 个全测） | `schema.up.sql` 行分别写下面 3 个**真实 64 位 SHA-256**（不是写字符串 `"a385bd8"`） | `Options{}` | 全部返回 `ErrMigrationMismatch`；证明 map 精确匹配不误放古老基线。值与 commit 对照见下方表格 |
| 前缀/截断伪造 | `schema.up.sql` 行写 `'51df586'`（7 位前缀）或白名单 SHA 的前 63 位 | `Options{}` | 必须 `ErrMigrationMismatch`（`legacyBaselineChecksums[recorded.String]` 是 map 精确 key 查找，`database.go:205`） |
| 白名单 checksum 挂在非基线文件名上 | 在某增量文件名（如 `schema_0001_...up.sql`）行写入 `51df5863…` 合法白名单值 | `Options{}` | 仍返回 `ErrMigrationMismatch`——白名单条件要求 `name == "schema.up.sql"`（`database.go:205` `ok && name == "schema.up.sql"`） |
| 白名单 map 里存的基线记录与实际内容不符（信任边界） | 在 `schema.up.sql` 已写入非白名单值或 NULL，不传 Trust | `Options{}` | 非白名单值报 `ErrMigrationMismatch`、NULL 报 `ErrMigrationUncheckedsummed`，两者 sentinel 互不混淆（测试用 `errors.Is` 分别断言且不 match 另一个） |
| NULL checksum 默认拒绝 → 显式信任 → 去 Trust 重启 | 见 §3.2 模板 B | 依次 `Options{}` → `Options{TrustUncheckedsummed:true}` → `Options{}` | 第一次 `ErrMigrationUncheckedsummed`；第二次成功且回填为当前 `sum`（`database.go:195`）；第三次无 Trust 成功、记录数与 `applied_at` 不变 |
| 信任回填后篡改内容保护仍然生效 | 用上面信任回填完成的库，调用时把 `migrate` 的 FS 中 `schema.up.sql` 换成另一个内容（同文件名不同字节） | `Options{TrustUncheckedsummed:true}`（保持开启！） | 仍返回 `ErrMigrationMismatch`——因为回填后 `recorded.Valid=true` 且不等于新 sum，走 `database.go:202–215`，即使 `TrustUncheckedsummed=true` 也不能绕过非空 checksum 不匹配（现有断言先例 `migrate_it_test.go:152–154`） |

**3 个非白名单古老基线的真实 commit 与 `schema.up.sql` SHA-256**（已用 `git show <commit>:migrations/schema.up.sql | sha256sum` 实测，均在 11-26～11-30，早于白名单最小代）：

| 提交简称 / 标签 | 完整 commit SHA | `schema.up.sql` SHA-256（64 hex） | 提交时间 (+08:00) / 说明 |
|---|---|---|---|
| `a385bd8` | `a385bd832ebbe88efc34df6ad3f01a558518574f` | `c74bf3e33ae89c3b659247dcfb2c427fa82e6448287b2775a024e5826df8135b` | 2026-11-26 20:26:20 迁移去数字版本号、自研 runner 替代 golang-migrate；无 checksum 列 runner |
| `720a93c` | `720a93c9fdfacab4196c0c2bf9a105ff8bc45029` | `871a4131e517e9459aaf3300145169a306f61f64d563eb19f953bc64216eea45` | 2026-11-26 21:18:19 M15 API Token；无 checksum 列 runner |
| `45e421e` | `45e421e0d54727d5b761892c88a75ea9a276f900` | `8378bed8ab7f85e6abb3efbc7e3afbf98389e27ad399e83b36f895467dcbe61b` | 2026-11-30 22:24:59 用户资料/角色等；无 checksum 列 runner |

> 这 3 个哈希只用于**写进 `applied_migrations.checksum` 列测试拒绝分支**（其对应 DDL 不必执行，因为 runner 在 `schema.up.sql` 记录验证失败时直接报错退出，根本不会跑到执行 DDL 那步）。若要测试“古老基线 DDL 物理执行后升级”，它们缺完整增量链、本就不在白名单（`database.go:39–40` 注释），预期同样因 NULL checksum 报 `ErrMigrationUncheckedsummed`（若原样 NULL 记录）或被拒绝——不必把这 3 个老 DDL 加入白名单升级通过矩阵。

---

## 7. `schema_0005` 脏数据夹具：独立前置、逐列期望表与 SQL 模板初稿

### 7.1 怎样让 `schema_0005` 真正执行一次（最容易写错的点）

`schema_0005_review_cleanup_and_comments.up.sql` 是普通一次性迁移：如果测试先直接调用 `database.Migrate(dsn)` 把全新库迁到最新，**0005 已经执行过了**，之后再插入脏数据，0005 不会重跑，脏数据会原样留着导致测试失败！

**正确隔离前置**（在同包 `package database` 测试中实现，`internal/repo` 不 import `internal/database` 已核实，因此 `package database` 测试文件可以直接同时 import `repo` 调用 `SetDefaultEntry` 而无 import cycle）：
1. 从 `migrations.FS` 读出 `schema.up.sql` 与 `schema_0001`–`schema_0004` 这 5 个文件的原始字节，构造 `fstest.MapFS`（文件名与嵌入名一致）。先校验这 5 个文件的 SHA-256 等于 §8 冻结常量。
2. 调未导出 `migrate(dsn, pre0005FS, Options{})`（`database.go:88`）把临时库迁移到 **0004 完成、0005 未执行** 的状态。断言此时 `applied_migrations` 恰好 5 行（文件名 == 上述 5 个）。
3. **现在插入下面的脏数据夹具**（此时表结构已是含 `gen_version`/`queued_at`/`continuing_at` 的最新业务基线结构，只是还没跑 0005 清洗，插入 SQL 不受旧基线差异限制）。
4. 调真实导出 `database.MigrateWithOptions(dsn, database.Options{})`（`database.go:84`）→ 前 5 个文件因记录存在且 checksum 相等全部跳过（`database.go:164–172,216`），**只有 `schema_0005_review_cleanup_and_comments.up.sql` 被实际执行并记录**。
5. 断言 0005 记录的 checksum == 当前 `schema_0005` SHA-256（`386993e2…`），前 5 行的 `applied_at` 未变；再查下列每行数据断言。再重复插入一组新脏数据后调第二次 `Migrate` 可验证“不会重复清洗已迁移行/后续新写入行由应用层保证不含凭据”，不过迁移本身只跑一次是设计语义，不要期望第二次 Migrate 清洗迁移后新插入的脏行。

### 7.2 关键逐列差异警告（计划文字与 SQL 的不完全对齐处）

计划 `round-1-iteration-plan.md:463` 写 `ssh://user:pass@host/repo.git → ssh://user@host/repo.git`（保留 SSH 用户名）。这条 SQL **只对 `documents.repo_url` 成立**！三处正则在 `migrations/schema_0005_review_cleanup_and_comments.up.sql:8–38` 的精确行为如下：

下面按“目标列 × 具体输入字符串”直接给出执行完 `schema_0005` 对应清洗段后的真实结果，不跨列套用：

| 目标列（文件行号均指 `schema_0005_...up.sql`） | 输入示例字符串 | 执行后真实结果 | 命中的 SQL 规则与原因 |
|---|---|---|---|
| `documents.repo_url`（`:8–15` 两段 UPDATE） | `https://user:pass@host/repo.git` | `https://host/repo.git` | http/https 规则 `regexp_replace(repo_url, '^(https?://)[^/@]+@', '\1')`（`:9`）剥掉整段 userinfo 与 `@` |
| `documents.repo_url`（`:8–15`） | `ssh://user:pass@host/repo.git` | **`ssh://user@host/repo.git`**（保留 `user@`） | SSH 专用规则 `regexp_replace(repo_url, '^(ssh://[^/@:]+):[^/@]*@', '\1@')`（`:14`），`\1` 为 `ssh://user` |
| `documents.repo_url`（`:8–15`） | `ssh://git@host/repo.git`（无密码） | `ssh://git@host/repo.git`（**完全不变**） | SSH 的 `WHERE` 条件 `^ssh://[^/@]+:[^/@]*@`（`:15`）强制要求 `:` 密码分隔，本行不满足；http `WHERE` 也不满足 |
| `documents.repo_url`（`:8–15`） | `ftp://user:pass@host/repo.git` | `ftp://user:pass@host/repo.git`（**当前不清洗**） | 第一条 `WHERE` 只认 `^https?://`（`:10`），第二条只认 `^ssh://`（`:15`），ftp 两者都不命中 |
| `documents.name`（`:18–20`） | `https://user:pass@host/repo.git` | `https://host/repo.git` | 通用规则 `regexp_replace(name, '([a-zA-Z][a-zA-Z0-9+.-]*://)[^/@?#[:space:]]+@', '\1', 'g')`（`:19`），`'\1'` 只有 scheme（含 `://`），`@` 和整段 userinfo 都被替换掉 |
| `documents.name`（`:18–20`） | `ssh://user:pass@host/repo.git` | **`ssh://host/repo.git`（用户名也被剥掉）** | 同上通用规则：scheme 后 `user:pass` 匹配 `[^/@?#[:space:]]+` 并紧跟 `@`，整段连同 `@` 被替换为 `ssh://` |
| `documents.name`（`:18–20`） | `ssh://git@host/repo.git`（无密码） | **`ssh://host/repo.git`（`git@` 也被当作 userinfo 剥掉）** | 该正则不区分有没有 `:` 密码：只要 `scheme://` 后有非排除字符紧跟 `@` 就匹配，`git` 符合字符类且紧跟 `@` |
| `audit_logs.detail`（`:24–27`，对 `detail::text` 替换后 `::jsonb`） | JSON 字符串值 `"https://user:pass@host/r"` 或 `"ssh://user:pass@host/r"` | 分别为 `"https://host/r"` 与 **`"ssh://host/r"`** | 与 `name` 相同语义的通用规则，仅字符类额外排除双引号 `"`（`[^/@"?#[:space:]]+`，`:25`），替换串同样只有 `scheme://` |
| `audit_logs.detail`（`:24–27`） | JSON 字符串值 `"ssh://git@host/r"`（无密码） | **`"ssh://host/r"`** | 同理，`git@` 命中 `[^/@"?#[:space:]]+@`（`"` 不在 userinfo 内部所以不挡路，字符类在遇到结束引号 `"` 前已匹配到 `git@`） |

> 结论给评审签字：`name`/`detail` 与 `repo_url` 在 SSH 上的差异源于两套不同正则（一个保 `scheme` 全剥 userinfo，一个专门保留 `ssh://user`）。这与现有测试不冲突——现有 `migrate_it_test.go:262–270` 只断言了 `repo_url` 保留 `ssh://git@`，没有对 `name`/`detail` 的 SSH 结果做断言。计划 `:463` 的 `ssh://user@…` 表述只对 `repo_url` 成立。由于 `schema_0005` 已冻结不可改，本清单按**当前 SQL 事实**给逐列期望；若产品希望 `name`/`detail` 也保留 SSH 用户名或 `user@`，属新行为变更，需架构师/产品评估新增 `schema_0006`（只增不改）。

### 7.3 脏数据夹具表初稿 A：`documents.repo_url` 与 `documents.name` 表驱动用例

以下用 Go 表驱动结构表达（`strings.Repeat` 生成精确 rune 数），通过参数化 SQL 插入：
`db.Exec("INSERT INTO documents (kb_id, type, name, repo_url, created_by) VALUES ($1, 1, $2, $3, $4) RETURNING id", kbID, tc.name, tc.repoURL, userID)`。
其中 `name` 与 `repo_url` 可以独立给值（下表为方便默认同值或分别指定）：

**A 组：`documents.repo_url` 用例**（`name` 固定给干净的 `'doc-repo-case'` 避免 name 干扰）

| Case ID | 输入 `repo_url` | 预期迁移后 `repo_url` | 覆盖规则与 SQL 依据 |
|---|---|---|---|
| R-HTTP-1 | `https://user:pass@host/repo.git` | `https://host/repo.git` | 计划基本 HTTPS 去 userinfo（`:9`） |
| R-HTTP-2 | `http://oauth2:PAT123@127.0.0.1:8080/group/repo.git` | `http://127.0.0.1:8080/group/repo.git` | http scheme + 端口保留（`:9`） |
| R-SSH-1 | `ssh://user:pass@host/repo.git` | `ssh://user@host/repo.git` | SSH 保留 user 去 pass（`:14`） |
| R-SSH-2 | `ssh://git:sshsecret777@git.example.com:2222/g/r.git` | `ssh://git@git.example.com:2222/g/r.git` | SSH 端口与路径保留（与现有 `migrate_it_test.go:262–264` 一致） |
| R-SSH-NOPASS | `ssh://git@host/repo.git` | `ssh://git@host/repo.git`（**不变**） | `repo_url` ssh WHERE 要求有 `:`（`:15`） |
| R-QUERY-1 | `https://host/path?e=x@b.com` | 完全不变（`md5` 前后相等、`updated_at` 不变） | `@` 在 `?` 后且不在 authority 起始段（`:9` 中 `[^/@]` 不能跨 `/`） |
| R-FRAG-1 | `https://host/path#frag@x` | 完全不变 | `@` 在 `#` 片段后（`:9`） |
| R-PATH-AT | `https://host/user@repo` | 完全不变 | 普通带端口/路径含 `@` 但无 userinfo 不误伤；再加一条 `https://host:8443/a/b.git` 也完全不变 |
| R-FTP-ONLY | `ftp://user:pass@host/repo.git` | **`ftp://user:pass@host/repo.git`（当前 `repo_url` 不清洗非 http(s) scheme）** | `WHERE repo_url ~ '^https?://...'` 限定 http/https（`:10`）。若产品要求 repo_url 也覆盖 ftp，属规则缺口供评审记录 |

**B 组：`documents.name` 用例**（`repo_url` 固定给干净值 `'https://git.example.com/clean.git'`，注意长度须 ≤500 字节——`name VARCHAR(500)`、`repo_url VARCHAR(1000)`，DDL 在 `schema.up.sql:189,193`）

| Case ID | 输入 `name`（Go 表达式） | 预期迁移后 `name` | 额外断言 | 规则 / 依据 |
|---|---|---|---|---|
| N-HTTP-1 | `"https://user:pass@host/repo.git"` | `"https://host/repo.git"` | `got == want` | 计划基本项（`schema_0005:19`） |
| N-SSH-USERINFO | `"ssh://user:pass@host/repo.git"` | `"ssh://host/repo.git"` | `got == want`（**不含 `user@`**，按 §7.2 逐列事实） | 通用正则 `'\1'` 只保留 `ssh://`（`:19`） |
| N-GIT-SSH-NOPASS | `"ssh://git@host/repo.git"` | `"ssh://host/repo.git"` | 同上，明确记录通用正则不区分有无密码 | `:19` `[^...]+@` 匹配 `git@` |
| N-QUERY-AT | `"https://host/path?e=x@b.com"` | 与输入完全相等 | `md5` 前后相等 | userinfo 类排除 `?`、`#`（`:19`） |
| N-FRAG-AT | `"https://host/path#frag@x"` | 完全不变 | `md5` 前后相等 | `:19` |
| N-MULTI-IN-ONE-NAME | `"镜像 https://u:p@a.com/x 与 ssh://u2:p2@b.com/y"` | `"镜像 https://a.com/x 与 ssh://b.com/y"` | 两处凭据都消失 | `'g'` 全局替换标志（`:19`） |
| N-UNTOUCHED-LEN-201 | `strings.Repeat("知", 201)`（纯中文多字节，3 字节/字） | 与输入**逐字节相等** | `char_length(name)=201`、`utf8.ValidString(got)`、`md5` 前后相等、`updated_at` 前后相等 | 不含 userinfo 的 201 字合法名称完全不变（防 PR #15 误截断回归）；`name VARCHAR(500)` 容量允许 |
| N-UNTOUCHED-LEN-500 | `strings.Repeat("知", 500)` | 与输入**逐字节相等** | `char_length(name)=500`、`octet_length(name)=1500`、`md5` 前后相等 | 不含 userinfo 的 500 字上限合法名称完全不变 |
| N-WITHINFO-PRELEN-201 | `"https://u:p@" + strings.Repeat("知", 189)`（迁移前 `char_length=12+189=201`） | `"https://" + strings.Repeat("知", 189)`（期望 `char_length=8+189=197`） | `got == want` 精确相等（不做 `left(got,200)` 截断）、`utf8.ValidString(got)`、不含 `u:p` | 含 userinfo 且在 201–500 窗口下边界，剥掉凭据后名字完整保留 |
| N-WITHINFO-LEN-213 | `"https://u:p@" + strings.Repeat("知", 201)`（迁移前 213 字） | `"https://" + strings.Repeat("知", 201)`（期望 `char_length=209`） | `got == want`、`char_length(name)=209`、无 U+FFFD 替换字符 | 多字节尾部一字不丢（schema 不会被截短到 200） |
| N-WITHINFO-PRELEN-500 | `"https://u:p@" + strings.Repeat("知", 488)`（迁移前 `char_length=12+488=500`，正好顶满 VARCHAR(500)） | `"https://" + strings.Repeat("知", 488)`（期望 `char_length=496`） | `got == want`、`char_length(name)=496`、`len([]byte(got))` 与 `want` 一致 | 500 字顶格边界插入与清洗双重验证 |
| N-WITHINFO-MULTIBYTE-PASS | `"https://u:" + strings.Repeat("密", 50) + "@" + strings.Repeat("知", 201)`（密码本身是多字节汉字） | `"https://" + strings.Repeat("知", 201)`（`char_length=209`） | `got == want`、迁移无 SQL 报错 | 证明 POSIX 正则在字符（非字节）层面匹配 `[^...]`，剥掉多字节密码不会留下半个 UTF-8 字符（`:19–20`） |

### 7.4 脏数据夹具表初稿 B：`audit_logs.detail`（JSONB）表驱动用例

插入用参数化：
`db.Exec("INSERT INTO audit_logs (user_id, action, detail) VALUES ($1, 'b02.dirty.test', $2::jsonb) RETURNING id", userID, tc.inJSON)`（`inJSON == ""` 时代表 SQL `NULL`，单独分支执行 `VALUES (..., NULL)` 插入）。
断言建议 SQL：
- 非 NULL 行：`SELECT detail = $1::jsonb, jsonb_typeof(detail), detail::text FROM audit_logs WHERE id=$2`（`$1` 传 `tc.wantJSON`）→ 第一个返回值必须为 `true`（用 JSONB 相等比较，避免键顺序/空格差异误判），`jsonb_typeof` 等于 `tc.wantType`，且 `detail::text` **不包含** `DIRTYSECRET`（测试专用密码标记串，方便直接断言凭据子串消失）。

| Case ID | 输入 JSON（Go raw string，直接可传 `::jsonb`） | 期望 `wantJSON`（按 JSONB 相等比较） | `wantType` | 验证点（`schema_0005:24–27`） |
|---|---|---|---|---|
| J-OBJ-NESTED | ``{"url":"https://u:DIRTYSECRET@h/r.git","n":42,"ok":true,"nil":null,"nested":{"k":["a",1,true]}}`` | ``{"url":"https://h/r.git","n":42,"ok":true,"nil":null,"nested":{"k":["a",1,true]}}`` | `"object"` | 计划“其他 key/value 与嵌套类型保持”（字符串/数字/布尔/null/嵌套数组对象类型全保留） |
| J-MULTI-IN-STR | ``{"msg":"repo https://u:DIRTYSECRET@h/a 和 https://u2:DIRTYSECRET@h/b 完成"}`` | ``{"msg":"repo https://h/a 和 https://h/b 完成"}`` | `"object"` | `'g'` 多次替换 + 一段 JSON 字符串内多处 URL |
| J-SSH-IN-JSON | ``{"ssh":"ssh://user:DIRTYSECRET@host/r.git","plain":"ssh://user@host/r.git"}`` | ``{"ssh":"ssh://host/r.git","plain":"ssh://host/r.git"}`` | `"object"` | `detail` 正则对 ssh 与无密码 `user@` 都剥整段 userinfo（与 `repo_url` 不同，§7.2） |
| J-ARRAY-WITH-URL | ``["https://u:DIRTYSECRET@h/x", {"u":"https://a:DIRTYSECRET@b/y"}, 3, null]`` | ``["https://h/x", {"u":"https://b/y"}, 3, null]`` | `"array"` | **非空数组内含待清洗 URL** 也能清洗且 `::jsonb` 后仍是合法数组（不只是空数组） |
| J-EMPTY-OBJ-ARR | 两行分别输入 ``{}`` 与 ``[]`` | 分别 ``{}`` 与 ``[]`` | `"object"` / `"array"` | `WHERE` 正则不匹配不执行 UPDATE；`{}`/`[]` 保持原样且类型不变 |
| J-NULL-SQL | SQL `NULL`（不走 `::jsonb` 参数转换） | SQL `NULL`（查询 `detail IS NULL` 为 true） | 不适用（`detail IS NULL`） | `WHERE detail IS NOT NULL`（`:26`）保护 NULL 不被转换 |
| J-QUERY-FRAG-AT | ``{"q":"https://host/path?e=x@b.com","f":"https://host/path#frag@x"}`` | ``{"q":"https://host/path?e=x@b.com","f":"https://host/path#frag@x"}`` | `"object"` | 正则排除 `?`/`#` 与空白，`@` 在 query/fragment 不误伤 JSON 结构 |
| J-ESCAPED-QUOTE-BOUNDARY | Go raw 字符串：``{"msg":"前缀 \" https://u:DIRTYSECRET@h/x 后缀","k":"v"}`` | Go raw 字符串：``{"msg":"前缀 \" https://h/x 后缀","k":"v"}`` | `"object"` | 合法 JSON 内含转义双引号 `\"`、空格与中文字符，URL 紧跟转义引号之后：正则 userinfo 字符类不含 `\"` 里的 `"`，只匹配 URL 本身的 `u:DIRTYSECRET@` 段，替换后 `::jsonb` 成功且转义引号、前后中英文文本与 `k` 字段值原样保留。此行为计划“转义引号边界不导致 `::jsonb` 失败”的主验收用例 |
| J-SCALAR-STRING | ``"https://u:DIRTYSECRET@h/scalar"``（JSONB 顶层是 string 标量，`jsonb_typeof` 为 `'string'`） | ``"https://h/scalar"`` | `"string"` | 补充边界：`detail::text` 对 JSONB 标量字符串也合法，清洗后仍是合法 JSONB 字符串 |

**需要真 PG 首跑确认的静态正则风险探针（先放探针/报告，不让它们在未实测前变成自相矛盾的 Must 硬编码断言）**：

| 探针 ID | 输入 | 静态正则分析预期（基于 PG POSIX 字符类与 `detail::text` 行为推演，需真 PG 确认） | 测试处置建议 |
|---|---|---|---|
| P-ESC-USERINFO-QUOTE | Go raw：``{"u":"https://u:p\"DIRTYSECRET@h/r"}``（密码内含 JSON 转义引号，对应真实密码含 `"` 字符） | `detail::text` 中该位置是反斜杠+双引号 `\"`；`schema_0005:25` 的 userinfo 字符类 `[^/@"?#[:space:]]+` **排除 `"` 且不排除 `\`**，引擎在 `"` 前停下时下一个字符不是 `@`，无法跨越 `"` 到达后面的 `@` → **该行 WHERE 不匹配、不执行 UPDATE**，JSONB 当然保持合法、迁移不会失败，但**凭据子串残留** | 首跑记录 `Migrate` 是否报错（预期不报错）与实际 `detail`。若实测凭据残留，这属于“合法 JSON 中特殊字符凭据未脱敏”的安全缺口（不是 `::jsonb` 语法错误但同样严重）：按计划 `:466` 上报架构师/产品定级，**不改 `0005`**，经批准新增 `schema_0006` 修复（例如先按 JSONB path 遍历字符串值处理或改进 JSON 转义感知正则），修复测试转红为绿。若产品显式接受该残留边界，则由架构师/产品在测试注释里写明豁免原因 |
| P-AT-IN-PASSWORD | `repo_url` / `detail` 中密码含未转义 `@`：如 `https://u:p@ss@host/r`（规范 URL 应把 `@` 编码为 `%40`） | `[^/@]` 类完全排除 `@`，POSIX ARE 匹配只能到**第一个** `@` 前 → 会剥掉 `https://u:p@` 留下 `ss@host/r` 残段（`repo_url` 变成 `https://ss@host/r`，可能仍残留部分密码文本） | 同作边界探针记录，不与 `user:pass` 主验收混淆；在风险清单注明“假设输入为 RFC3986 合法编码 userinfo（`@` 必须 `%40` 编码）” |

### 7.5 私有模型 `is_default` 清理与平台 `SetDefaultEntry` 夹具表初稿

相关 SQL 与索引事实（全部已核对代码）：
- 全局唯一部分索引：`CREATE UNIQUE INDEX uq_model_entries_default ON model_entries(purpose) WHERE is_default`（`migrations/schema.up.sql:87`），**没有按 `owner_user_id` 过滤**——作用域是**全库同一 `purpose` 最多一行 `is_default=TRUE`（无论平台还是私有）**。
- `schema_0005` 清理 SQL（`schema_0005:32–38`）：
  `UPDATE model_entries SET is_default = FALSE WHERE is_default = TRUE AND EXISTS (SELECT 1 FROM model_services s WHERE s.id = model_entries.service_id AND s.owner_user_id IS NOT NULL)`。
  即：**只把私有服务（`model_services.owner_user_id IS NOT NULL`）名下的默认条目清为 FALSE；平台条目（`owner_user_id IS NULL`）的 `is_default` 完全不动**（“平台模型默认状态按规则处理”= 平台原有默认保持不变，不是把平台默认也重置掉）。
- 因为索引是全 purpose 唯一的，在**有该索引的原生 schema 上**（所有 3 个白名单基线和当前基线都已经带这个索引），迁移前**不可能合法插入同一 `purpose` 下“1 个私有默认 + 1 个平台默认”两行 `is_default=TRUE`**——硬插会当场撞 `23505`。历史上真实的脏状态只能是：**该 purpose 当前唯一 `is_default=TRUE` 的那一行恰好是私有条目，平台视角没有默认**（现有真库测试 `TestModelCfgRepoSetDefaultHealsStalePrivateDefaultIT` 就是这么构造的，见 `internal/repo/user_kb_modelcfg_it_test.go:228–239` 注释与插入代码）。不要为了“同时存在两个默认”去 `DROP INDEX` 造一个生产物理上不可能的库，除非另立明确标注的合成边界用例。

`SetDefaultEntry` 真实事务 SQL（`internal/repo/modelcfg.go:346–374`）：
- 目标必须是 `model_entries.id = entryID AND purpose = purpose` 且 `JOIN model_services s ON s.id = service_id AND s.owner_user_id IS NULL` 的平台条目（`:349–356`），查不到返回 `repo.ErrNotFound`（私有条目 ID 传进来也会被拒绝）。
- 事务内先 `UPDATE model_entries SET is_default=false WHERE purpose=? AND is_default=true`（`:358–361`，**不限 owner**，所以即使 0005 漏清了私有默认，这里的 repo 方法本身也会清；0005 测试应在调 `SetDefaultEntry` **之前先单独断言 0005 已把私有 `is_default` 清成 FALSE**，避免被 repo 自愈掩盖 0005 本身没清干净的缺陷——**这是关键防假绿断言顺序**！）。
- 再更新目标行 `is_default=true`（`:363–370`）。

**测试步骤表（在 §7.1 的 pre-0005 库上插入以下模型行，跑 0005，然后按顺序断言）**：

初始数据（同一 `purpose` 严格只有一行 `is_default=TRUE`）：

| 行标识 | `model_services` | `model_entries`（迁移前插入值） | 0005 刚跑完（**未调任何 repo 方法前**）的期望 `is_default` |
|---|---|---|---|
| `privDefaultChat` | 私有服务 `owner_user_id = u.ID` | `purpose = 1 (model.ModelPurposeChat)`，`is_default = TRUE` | **FALSE**（被 `schema_0005:32–38` 清掉） |
| `platChatA` | 平台服务 `owner_user_id IS NULL` | `purpose = 1`，`is_default = FALSE` | **FALSE**（0005 不动平台行） |
| `platChatB` | 同一个或另一个平台服务 `owner_user_id IS NULL` | `purpose = 1`，`is_default = FALSE` | **FALSE** |
| `platEmbDefault` | 平台服务 `owner_user_id IS NULL` | `purpose = 2 (model.ModelPurposeEmbedding)`，`is_default = TRUE` | **TRUE（保持不变）**，证明 0005 只清私有、不误伤平台默认 |
| `privEmbNonDefault` | 私有服务 `owner_user_id = u.ID` | `purpose = 2`，`is_default = FALSE` | **FALSE** |

后续平台 `SetDefaultEntry` 动作序列（调用 `r := repo.NewModelCfgRepo(gormDB)`，gorm 连接指向同一临时库；`SetDefaultEntry(ctx, purpose, entryID)` 签名在 `internal/repo/modelcfg.go:346`，purpose 类型 `int16`，`model.ModelPurposeChat` 是 `int16 = 1`，见 `internal/model/modelcfg.go:7`）：

| 步骤 | 动作 | 期望结果（每次动作后立即 SQL 查询断言） |
|---|---|---|
| S1 | 调用 `r.SetDefaultEntry(ctx, model.ModelPurposeChat, platChatA.ID)` | `err == nil`（无 `23505`）；DB 中 `purpose=1 AND is_default=TRUE` 恰好 **1 行**且 `id == platChatA.ID`、所属 `service.owner_user_id IS NULL`；`privDefaultChat.is_default == false` |
| S2 | 连续重复调用 `SetDefaultEntry(ctx, purpose=1, platChatA.ID)` **5 次** | 每次 `err == nil`；每次都只有 `platChatA` 为默认（检查幂等切换事务先清后设自身不撞唯一索引） |
| S3 | 在 `platChatA` 与 `platChatB` 之间交替切换 10 次 | 每次无 `23505`；每次结束 `purpose=1` 的默认行恰为刚设置的 `platChatA` 或 `platChatB`；任意时刻查询 `SELECT count(*) FROM model_entries WHERE purpose=1 AND is_default=TRUE` 都 `<= 1`（实际每次事务后恒为 1） |
| S4 | 尝试对私有条目调用 `SetDefaultEntry(ctx, model.ModelPurposeChat, privDefaultChat.ID)` | 返回 `repo.ErrNotFound`（用 `errors.Is` 断言，`internal/repo/modelcfg.go:356`）；`purpose=1` 的平台默认仍是切换前最后一个平台条目，私有行仍为 `is_default=false` |
| S5 | 校验其他 purpose 隔离 | `purpose=2` 的 `platEmbDefault` 依然 `is_default=TRUE`（前面所有 `purpose=1` 切换不影响其他 purpose）；最后对 `purpose=1` 调 `r.GetDefaultEntry(ctx, model.ModelPurposeChat)` 能查到当前平台默认（不存在“私有默认占位导致平台查不到默认”的残留） |

> **关于“任意时刻”与并发**：上述 S1–S5 是**连续/顺序调用**后的状态不变量（对齐计划“连续多次调用”措辞）。如果还想测两个 goroutine 同时对不同平台条目调 `SetDefaultEntry`，建议作为独立并发探针另跑并观察是否会出现交错 `23505`（两个事务的 `UPDATE ... WHERE is_default=TRUE` 与随后单条 `UPDATE is_default=TRUE` 在 READ COMMITTED 下的交错不由本清单预设结论）；不要把它混进顺序用例里造成偶发红。

---

## 8. 迁移文件冻结守卫清单（`DEV0` 实测 SHA-256 与命名规则）

以下 6 个文件在 `DEV0` `migrations/` 下实测 `sha256sum` 如下（其中 `schema.up.sql` 的值与现有 `migrate_it_test.go:191–192` 的硬编码常量完全一致，可交叉印证）：

| 文件名（位于 `migrations/`） | 冻结 SHA-256（64 hex） |
|---|---|
| `schema.up.sql` | `b1f03b71c33085a770f29158bfba6e2200e5fde785ab9365e3df379025b89620` |
| `schema_0001_upgrade_20261210.up.sql` | `cff2f3591c4efd442a567ee16e41a731495617f0c50434bffbc56a11dc107006` |
| `schema_0002_continuation_heartbeat.up.sql` | `8af6e8f3f361c188d27fa742350a2fb17e67e56b6d7fc0a714a67c6e260a3855` |
| `schema_0003_add_column_comments.up.sql` | `6d39cbfbb3539bd0a373f18f63ddef56f4873e7b6ca74ddcabb131f77d91eb13` |
| `schema_0004_message_gen_version.up.sql` | `886b8b7b241b43103b10c9d1d5d298a8ba0332a15fd4b0ecd1cf3b4136912f52` |
| `schema_0005_review_cleanup_and_comments.up.sql` | `386993e249f54362cea49286b6bf11f2851708f82b8a39d6f4283551f00a219a` |

守卫测试建议（无 build tag，PR 早期即拦截）：
1. `TestFrozenMigrationsSHA256`：遍历上表 6 个文件名，从 `migrations.FS.ReadFile(name)` 读字节算 SHA-256 并逐一等于表中常量。首选 `migrations.FS` 有两个理由：它嵌入的字节正是生产 runner 实际执行的字节（`database.go:108` 同样读 `migrations.FS`）；它不依赖测试进程当前工作目录（`internal/database` 测试 cwd 是 `internal/database/`，若改用 `os.ReadFile` 访问仓库根目录反而要拼 `../../migrations/...`）。CI 配合 `git diff --exit-code` 检查这 6 个冻结文件零改动。
2. 与 `migrations/migrations_test.go:9–48` 既有命名测试对齐并补强：
   - 既有正则 `^schema_([0-9]{4})_[a-z0-9_]+\.up\.sql$`（`migrations_test.go:11`）已限制增量命名、四位序号不重复、第一个必须是 `schema.up.sql`。
   - B-02 守卫可额外断言：当前 FS 中**不存在** `schema_patch_` 前缀的 `.up.sql` 文件（开发期临时 patch 纪律已关闭）；除 `schema.up.sql` 与上表 5 个增量外，未来新增文件名必须匹配 `^schema_(000[6-9]|00[1-9][0-9]|0[1-9][0-9]{2}|[1-9][0-9]{3})_[a-z0-9_]+\.up\.sql$`（或直接复用 `migrations` 四位序号正则并显式断言序号数值 `>= 6`，用 `strconv.Atoi` 最直观不出正则笔误）。本轮发现的结构修复只新增 `schema_0006_*.up.sql` 起的文件，绝不改上面 6 个文件的任何字节。
3. 交付 PR 自检命令（人工/脚本均可）：
   ```bash
   git diff origin/dev -- migrations/schema.up.sql migrations/schema_0001_*.sql migrations/schema_0002_*.sql \
     migrations/schema_0003_*.sql migrations/schema_0004_*.sql migrations/schema_0005_*.sql
   # 预期输出为空；sha256sum migrations/*.sql 与上表逐一一致
   ```

---

## 9. 验证状态、风险台账与评审确认清单

### 9.1 本次已实测验证（可直接复核的命令与结果）

- 已在当前沙箱执行只读 `git fetch` 补全 `origin/dev` 与完整提交历史（未切换工作区分支，当前仍在本地分支 `trae/agent-79490ecc38cdddcc`，工作区源码 `git status --short` 干净，仅新增本次交付的 Markdown 文档）。
- 三个白名单基线 commit 的完整 SHA、parent、时间戳、`schema.up.sql` 字节数/行数、SHA-256、Git blob ID 均已实测，与 §1 表完全一致；`35c8a6c` 的 `0fdfa65…` 与 `d62da30` 的 `b1f03b71…` 之间非注释 diff 已实测为空。
- 遍历 `origin` 全部远端分支可达的 232 个 commit 逐树检查 runner 类型与 schema SHA-256，确认 `51df…`、`65e…` 只出现在无 `checksum` 列的 runner 树上（0 次与 checksum runner 同树）；确认 `5b92a1e` 当版 `migrations/` 只有 `schema.up.sql`，`48b776d` 有 3 个 `.up.sql`（含 2 个 `schema_patch_*`），`35c8a6c` 有 `schema.up.sql` + `0001` + `0002`。
- 已 grep 确认 3 个历史基线与当前基线都包含 `uq_model_entries_default` 部分唯一索引、`source_index` 列、`feature_flags` 7 行种子，且均**不含** `applied_migrations` 表。
- 已确认 `internal/repo` 不 import `internal/database`（`package database` 测试内可同时调未导出 `migrate` 和 `repo.NewModelCfgRepo` 而无循环依赖）；CI `postgres` job 在 `DEV0:.github/workflows/ci.yml:61–84` 用 `pgvector/pgvector:pg17`、`go test -tags=integration -p 1 -count=1 ./...` 和 `TEST_DSN` 环境变量运行。

### 9.2 尚未执行 / 需要环境的事项（诚实声明）

- 本沙箱没有 `docker`、`psql`、`postgres`（均已检查不存在），因此本文所有夹具 SQL、正则结果与结构对比预期**尚未在真 PostgreSQL 17 上执行**。代码与 SQL 文本已逐行核对，静态 DDL 差集已用脚本预检；真 PG 首次执行仍可能暴露 SQL 方言细节或 POSIX ARE 边界行为，届时按“先记录真实输出 → 对照本文标注预期 → 差异交架构师评审”处理，绝不改冻结 SQL 凑绿。
- 已明确标注需真 PG 首跑重点观察的 3 项：
  1. `audit_logs.detail` 的 `P-ESC-USERINFO-QUOTE`（userinfo 内含转义引号 `\"`）与 `P-AT-IN-PASSWORD`（未编码 `@`）边界探针是否出现凭据残留（§7.4）；
  2. 终态结构对比（列类型/默认值/nullable、`pg_indexes` 集合）在真 PG 上是否严格 0 差异（§5.3-5）；
  3. 私有默认清理后连续 `SetDefaultEntry` 在真库唯一索引下 0 `23505`（§7.5，已有类似 repo IT 通过记录可参照，但需在本临时库夹具路径再实证）。

### 9.3 建议架构师在评审时一次性确认的 5 个决策点

1. **非空 `51df…`/`65e…` 记录的定位**：确认同意将其明确标注为“checksum 白名单分支定向构造前置”（与现有测试同口径），同时把模板 B 的“真实 NULL checksum 记录默认报 `ErrMigrationUncheckedsummed`、显式 Trust 才能升级”列为独立必测验收。若产品/运维期望 `5b92a1e`/`48b776d` 的原始 NULL 记录库**不配 `MIGRATIONS_TRUST_UNCHECKSUMMED` 就能默认自动升级**，那与当前 `database.go:190–193` 代码行为冲突，属于需要架构师拍板是否改迁移代码或调整运维升级文档的真实差异（不能靠伪造夹具掩盖）。
2. **`48b776d` 历史 patch 残留记录断言口径**：确认接受“当前嵌入文件逐行 checksum 一致 + 历史 patch 残留行集合显式匹配（对 B2-lite 则无残留，行集与当前完全相等）”的精确断言方式，替代无差别的“全表每行 checksum 都等于某个当前嵌入文件”。
3. **`schema_0005` 三列 SSH 输出不一致**：确认测试按 SQL 事实写（`repo_url` 保留 `user@`，`name`/`detail` 通用正则连 `user@` 或 `git@` 一起剥成只剩 `ssh://`）；产品是否要求后续 `0006` 统一行为由架构师/产品决定，本轮不改 `0005`。
4. **转义引号/裸 `@` 凭据探针定级预案**：若真 PG 实测 `P-ESC-USERINFO-QUOTE` 残留凭据，确认按安全脱敏缺口走 `schema_0006` 修复流程（严重级别由架构师/产品签署），而不是删测试或放宽成“只看迁移不报错”。
5. **未来新增 `schema_0006` 时的测试兼容**：确认升级矩阵对“当前嵌入记录一致性”采用 `migrations.FS` 动态枚举，冻结守卫只锁 `schema.up.sql` 与 `0001`–`0005` 的 6 个哈希，新增文件只校验命名序号 `>=0006`。
