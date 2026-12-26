# Rick-C173/woodpecker `origin/dev` 后端缺陷扫描与修复报告

## 0. 交付结论速览

- **基线**：`origin/dev` = `96c7debb6dc2146f921a56b3a2b3568f3e49aacd`（`origin/dev` 保持未变）。
- **修复分支**：`fix/backend-defect-scan-2026-12-26`（基于最新 `origin/dev` 新建，**未**复用 `feat/e02-testdb-guardrails`）。
- **分支 HEAD**：`9e4765ff0f650a1d637f8de3b1f5be5c2b8152ec`（共 14 个提交：6 个先行红灯测试提交 + 8 个最小修复提交，严格体现“先复现失败 → 最小修复 → 补/跑回归测试”）。
- **未推送、未建 PR**：`git ls-remote --heads origin fix/backend-defect-scan-2026-12-26` 返回 0 行；全程未调用任何推送或 PR 接口。
- **改动边界审计**：
  - `git diff --name-only origin/dev..HEAD -- web` 结果 **0 个文件**（未改 `web/**`；验证 `AUTH_007` 时只改后端常量与后端测试，前端本来就期望 `AUTH_007`）。
  - 冻结迁移 `migrations/schema.up.sql` 与 `schema_0001`～`schema_0005` **零改动**；迁移目录只新增了 `schema_0006_source_url_and_auth_source.up.sql` 和静态测试 `migrations_test.go`。
  - 产品已签署接受的三项风险**未动**：无服务端登出、API Token 不随密码重置吊销（API Token 路径仍跳过 `token_version` 比对）、双管理员互管。
  - 未做架构重写、未顺手清理无关 lint、未改动 `docs/iteration/*` 历史归档和 `internal/repo/testdata/` 语料文件。
- **确认缺陷**：共确认 **32 个**真实缺陷，全部有红灯复现（仓内回归测试或真 PG/Redis/子进程 E2E 探针），修复后全部转绿；另附 **1 项预防性静态门禁**（迁移 SQL 禁含 `CONCURRENTLY`，单独标注，**不计入**已复现缺陷数）。
- **验证总结果**：`go build ./...`（0）、`go vet ./...`（0）、CI 固定版 `golangci-lint v2.15.0` 全量 **0 issues**（0）、`swag` 契约零漂移（0）、全量单测 `-count=1`（0）、全量 SQLite 集成 `-count=1`（0）、**本机真实 PostgreSQL 17.12 + pgvector 0.8.0** 全量集成 `-count=1`（0，`pass=835, fail=0, skip=1`，唯一 skip 为 SQLite 专属模型 schema 检查）、受影响单测包 `-count=2`（0）、受影响 PG 集成包 `-count=2`（0）、PG 并发/锁序/幂等关键用例 `-count=5`（0）、CI 同款 `-race`（`CGO_ENABLED=1`，0）全部通过。

---

## 1. 环境与工具链说明

- OS：Linux（Debian 13 trixie），Go `1.27.0`。
- Lint：按 `.github/workflows/ci.yml` 固定版本 `golangci-lint v2.15.0`，因本机预编译二进制需与 Go 1.27 匹配，使用 `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0` 在 Go 1.27.0 下构建，路径 `/tmp/woodpecker-tools/golangci-lint`；`version` 输出确认 `2.15.0 built with go1.27.0`。
- Swagger：`swag@v1.16.6`（`/tmp/woodpecker-tools/swag`）。生成了 gitignored 的 `docs/swagger.json`/`swagger.yaml` 保留在工作区，使 `TestSwaggerPathsUnderAPIPrefix` 在集成测试中真实执行而不跳过（PG 下已确认未跳过且通过）；`docs/docs.go` 已随 `AUTH_007` 描述同步提交，二次非落盘生成逐字节一致。
- 数据库与缓存：
  - 本机 apt 默认源不可达（`sudo` 丢代理且指向 HTTP 镜像），通过显式 HTTPS 代理 + 临时 `deb.debian.org` sources 安装 **PostgreSQL 17.12、postgresql-17-pgvector 0.8.0、Redis 8.0.2**，另装 `gcc`/`libc6-dev` 用于 `-race`。
  - PG 实例监听 `127.0.0.1:5432`，`woodpecker`（superuser），预建 `vector`、`pg_trgm` 扩展（与 CI `pgvector/pgvector` 镜像初始化行为一致）。
  - 基线与修复后全量 PG 集成测试均使用 URL 形式 `TEST_DSN='postgres://woodpecker:woodpecker@127.0.0.1:5432/woodpecker_test?sslmode=disable'`，避免非 URL DSN 导致迁移测试按既有规则跳过。
  - `-race` 需要 CGO，环境默认 `CGO_ENABLED=0`，故显式 `CGO_ENABLED=1` 运行（首轮未开 CGO 的 `-race` 退出码 2 仅未执行，之后已真实运行通过）。
  - 子代理遗留的临时 PG（`/tmp/wp-review-pg`）在验证后已正常停止，不影响系统 5432 集群。

---

## 2. 验证矩阵（修复后最终结果，均记录真实退出码）

所有验证日志保存在沙箱 `/tmp/evidence/`（下表“日志”列均为该目录下的文件名）。

| 验证项 | 命令 | 退出码 | 结果摘要 | 日志 |
| --- | --- | --- | --- | --- |
| 编译 | `go build ./...` | 0 | 全仓编译通过 | `final-build.log` |
| 静态检查 | `go vet ./...` | 0 | 通过 | `final-vet.log` |
| CI Lint | `golangci-lint run`（v2.15.0） | 0 | `0 issues.` | `final-lint.log` |
| Swagger 契约漂移 | `swag init -g cmd/server/main.go -o /tmp/swag-root/docs --parseInternal` 后 `diff -u docs/docs.go /tmp/swag-root/docs/docs.go` | 0 | `docs.go` 与生成物完全一致（早前临时目录名 `swag-verify` 导致的 `package swag_verify` 包名差异已排除） | `final-swag.log` |
| 全量单测 | `go test -count=1 ./...` | 0 | 25 个有测试的包全 `ok`，9 个包无测试文件 | `final-unit-count1.log` |
| 全量集成（SQLite） | `env -u TEST_DSN go test -tags=integration -p 1 -count=1 ./...` | 0 | 29 个有测试的包全 `ok` | `final-sqlite-it-count1.log` |
| 全量集成（真 PG17.12） | `TEST_DSN='postgres://woodpecker:woodpecker@127.0.0.1:5432/woodpecker_test?sslmode=disable' go test -tags=integration -p 1 -count=1 -json ./...` | 0 | 顶层+子测试事件 `pass=835, fail=0, skip=1`；唯一 skip 为 `woodpecker/internal/testdb.TestSQLiteSchemaCoversModels`（SQLite 专属 schema 检查，PG 下预期跳过）；`TestSwaggerPathsUnderAPIPrefix` 真实执行并通过 | `final-pg-it-count1.json` |
| 受影响单测包重复 | 按 `origin/dev..HEAD` 改动自动推导全部有 GoFiles 的包并执行 `go test -count=2 <pkgs>`（含 `handler, httpx, llm, mcpserver, middleware, model, netguard, rag, repo, service, worker, migrations`） | 0 | 12 个有测试的包全部 `ok` | `final-affected-unit-count2.log` |
| 受影响 PG 集成包重复 | `TEST_DSN=...woodpecker_pgcount2_test... go test -tags=integration -p 1 -count=2 ./internal/database ./internal/integration ./internal/repo ./internal/service ./internal/worker ./internal/testdb` | 0 | 6 个包全部 `ok`（含每轮 15s 的迁移锁超时测试 2 轮全通过） | `final-affected-pg-it-count2.log` |
| CI 竞态测试 | `CGO_ENABLED=1 go test -race -count=1 ./internal/service ./internal/worker ./internal/middleware ./internal/mcpserver` | 0 | 4 个包全部 `ok`，无数据竞态报告 | `final-race.log` |
| PG 并发稳定性加测 | PG 下 `-count=5` 跑 `TestWorkerFencingVsDeleteNoDeadlockIT`（共 5×24=120 轮，默认 `deadlock_timeout=1s`）、`TestFailStaleQueuedTasksKeepsRequeuedDocIT`、`TestConcurrentChangePasswordRealDB`（12 并发 HTTP 改密）、`TestConcurrentAskSameConversationRejected` | 0 | 全部 PASS，0 死锁、0 计数/版本异常 | `final-pg-race-stability-count5.log` |
| Patch 可用性 | 在 `git archive origin/dev` 干净目录 `git apply --check` 与 `git apply` `backend-defect-scan.patch` | 0 | `GIT_APPLY_OK` | 实测输出 |
| Bundle 可用性 | `git bundle verify`；`git clone <bundle> /tmp/bundle-clone-verify` 后 checkout 分支 | 0 | 非瘦（完整历史）bundle，`verify` 通过；clone 后 `HEAD=9e4765f...`、分支名正确、`git status` 干净 | `git bundle list-heads` 见 §8 |
| 收尾工作区 | `git symbolic-ref --short HEAD`、`git status --short`（tracked 文件） | 0 | 非 detached HEAD，tracked 文件无未提交残留（交付目录 `deliverables/` 未提交，避免污染 patch） | — |

> 说明：基线（`origin/dev` 未改动代码）同样预跑过 `build`、`vet`、unit `-count=1`、lint 0 issues、SQLite 集成 `-count=1`、真 PG17 集成 `-count=1`（全 `ok`，`/tmp/it-pg-baseline.log`）、`-race`（0），确认本轮发现的问题不是环境搭建或基线已红。

---

## 3. 逐缺陷证据、影响、修复与验证

> 行号说明：下面“位置”中的文件行号均指**修复后分支 HEAD（`9e4765f`）** 上的函数/关键行位置；基线出错行在证据描述中单独注明。红测日志文件名均在 `/tmp/evidence/` 下，前缀 `red-` 表示在修复前代码上失败、`green-` 表示修复后通过。所有红测均通过断言失败（或预期业务状态未达成）复现，不靠引用未定义新符号制造编译失败。

### 一、auth / session / API Token（缺陷 1–10）

#### 1. 自助改密无版本 CAS：并发改密全部签发同版本有效 JWT，旧改密可覆盖管理员重置密码
- **位置**：`internal/service/auth.go:356`（`ChangePassword`）、`internal/repo/user.go:350`（`UpdatePasswordCAS`）。
- **证据与复现**：
  - 基线逻辑：先 `GetByID` 读快照与哈希，Argon2 验密+哈希耗时窗口后，按 `token_version = u.TokenVersion + 1` 无条件 `WHERE id = ?` 写回。
  - 红测 `TestConcurrentChangePasswordSingleWinner`（`internal/service/auth_security_regression_test.go`）：8 路并发同一旧密码改密，`expected: 1, actual: 8`（8 个全部成功）。
  - 真 PG17 + HTTP 路由红测 `TestConcurrentChangePasswordRealDB`（`internal/integration/auth_security_it_test.go`）：12 路不同新密码并发改密，实测 **12 个 HTTP 200**（`expected:1 actual:12`），且随后用这 12 个响应中的 JWT 请求 `/api/v1/auth/me` **12 个全部 200**（`expected:1 actual:12`），因为 DB `token_version` 被写成同一个 `v+1`。
  - 交错红测 `TestChangePasswordLosesToConcurrentAdminReset`：用户读快照后管理员先执行 `ResetPassword`，用户旧快照改密仍成功覆盖，把管理员刚下发的随机密码覆盖失效、把 `must_change_password` 清为 `false` 并签发有效 JWT。
- **影响**：掌握旧密码的一方可在受害者改密或管理员重置密码止损窗口内保住/夺回会话；同一批并发请求可全部获得有效会话，密码版本失效机制失效。
- **最小修复**：新增 `UpdatePasswordCAS`：单条 `UPDATE users ... WHERE id = ? AND token_version = ?`，SQL 内 `token_version = token_version + 1`；影响行数为 0 时返回 401 `AUTH_004`（`CodeAuthStaleToken`）且不签 JWT；成功时内存版本号按 `快照值+1` 更新后签发（WHERE 已钉死旧版本，结果确定）。API Token 路径保持不随改密吊销（接受风险未动）。
- **回归测试与验证**：上述 3 个测试修复后全部通过；PG 下 `-count=5`（共 5 轮 12 路 HTTP 并发）全部恰好 1 个 200、仅胜出 token 可用。

#### 2. 管理员 ResetPassword 整行 `Save` 覆盖并发状态，adminctl 同类整行覆盖
- **位置**：`internal/service/user_admin.go:242`（`ResetPassword`）、`internal/repo/user.go:350`、`cmd/adminctl/main.go`（`set-role`/`reset-password`）。
- **证据与复现**：红测 `TestResetPasswordDoesNotRevertConcurrentDisable` 在 `ResetPassword` 读完用户快照后插入另一管理员的 `SetStatus(disable=true)`，再让旧快照继续走 `s.users.Save(ctx, target)`：基线测试断言 `Status == 禁用` 失败，DB 被整行旧快照回滚为启用，同时 `ResetPassword` 还返回成功。若两次并发 `ResetPassword` 各自对旧版本 `TokenVersion++` 后 `Save`，两次都可能返回成功但前一位管理员拿到的随机密码已被后一次覆盖。
- **影响**：并发禁用的账号被“复活”为启用（同时旧快照还会回滚 `admin_role`/`is_admin`/资料等列）；并发重置返回的明文初始密码静默失效。
- **最小修复**：`ResetPassword` 不再 `Save` 整行，改调 `UpdatePasswordCAS(..., mustChange=true)`，只更新 `password_hash`、`must_change_password=true`、`failed_attempts=0`、`locked_until=nil`、`token_version+1`，并带版本前置条件；CAS 失败返回非 401 的 `CodeValidation`（避免管理员因 401 被全局登出）。`cmd/adminctl` 的 `reset-password` 改用同一 CAS 方法，`set-role` 改用只更新指定列的 `SaveWithAdminGuard`。
- **回归测试与验证**：`TestResetPasswordDoesNotRevertConcurrentDisable`、`TestRepoErrorPropagation` 中 `ResetPassword CAS 写入失败` 注入测试全部通过。

#### 3. `token_version` 非原子自增 + JWT 中间件信任旧 `claims.AdminRole`，撤权碰撞后旧 JWT 仍有管理员权限
- **位置**：`internal/repo/user.go:302`（`SaveWithAdminGuard` 内原子 `token_version + 1`）、`internal/middleware/auth.go:78,105`（`roleFromUserState`）。
- **证据与复现**：
  - `SetStatus`/`SetAdmin` 把事务外读到的 `target.TokenVersion + 1` 写进 `SaveWithAdminGuard` 的固定值 `cols`，两个并发管理操作可同写 `v+1`。
  - `Auth` 中间件 JWT 分支虽然每请求已执行 `lookup` 拿到 `UserState`（含 DB 实时 `AdminRole`），却丢弃 `state.AdminRole`，用 `claims.AdminRole` 写 `CtxAdminRole`/`CtxIsAdmin`。
  - 红测 `TestJWTAuthUsesDBRoleFromLookup`（`internal/middleware/auth_db_role_test.go`）：DB `UserState` 已是普通角色（`AdminRole=0, TokenVersion=1`），JWT `claims` 携带 `role=2, ver=1`，请求 `RequireTenantAdmin` 接口——基线返回 **200** 而非期望的 **403**。
- **影响**：撤权与改密/状态变更撞在同一版本号时，已降级用户可继续以 JWT 里的旧管理员角色访问后台接口，直到 JWT 过期（默认 24h）。同源探针还实测：并发撤权与改密交错后，同一 token 在 `/auth/me` 显示 `role:0`，在 `/admin/platform/users` 却返回 200。
- **最小修复**：`SaveWithAdminGuard` 检测到 `cols` 含 `token_version` 时统一改用 `gorm.Expr("token_version + 1")` 在 SQL 内原子自增；JWT 分支直接用每请求已回查出的 `state.AdminRole`/`state.IsAdmin`（复用 API Token 分支的归一化 `roleFromUserState`，零额外 SQL）设置上下文角色。
- **回归测试与验证**：`TestJWTAuthUsesDBRoleFromLookup`、`TestRevokeAdminInvalidatesToken` 及 `middleware`/`handler`/`service` 全包测试通过（同步补齐了 `middleware_test.go` 中 `UserState` 未填 `AdminRole` 的旧夹具字段）。

#### 4. 登录失败计数非原子读-改-写，并发错误密码可绕过账号锁定
- **位置**：`internal/service/auth.go:149`（`Login`）、`internal/repo/user.go:393`（`RecordLoginFailure`）。
- **证据与复现**：基线 `Login` 按快照 `u.FailedAttempts` 计算后 `UpdateLoginState` 写绝对值。红测 `TestConcurrentLoginFailuresCountedAtomically` 用屏障让 20 个错误密码请求同时读到 `FailedAttempts=0` 后放行：基线 DB `failed_attempts` **只变成 1（期望 20）**，`locked_until` 仍为 NULL。子代理真实 HTTP 探针另实测：默认 `PublicRateLimitPerMin=60` 不变时，第 1 波 50 个并发错密码全部返回 401（0 个 429），DB `failed_attempts=1`；第 2 波只涨到 2。
- **影响**：账号锁定防爆破防线可被并发口令猜测绕过（攻击者一波并发即可试几十个密码而不触发 5 次锁定）。
- **最小修复**：新增 `RecordLoginFailure`：事务内对 `users` 行 `SELECT ... FOR UPDATE`（PG 行锁，SQLite 单写者）后基于**行内最新值**自增、判断过期锁定窗口归零（保留 D12 语义）与阈值锁定，提交后返回新的 `locked_until`；service 依据返回的 `locked != nil` 记 `auth.locked` 审计。保持既有产品口径：第 5 次失败仍返回 `AUTH_001`，第 6 次请求返回 `AUTH_002`（不改测试与 PRD 已锁定的交互）。
- **回归测试与验证**：`TestConcurrentLoginFailuresCountedAtomically` 修复后 `failed_attempts=20` 且 `locked_until` 非空；既有 `TestLoginAndLockout` 等全部通过。

#### 5. 强制改密错误码常量少拼一个 `0`：实际返回 `AUTH_07`，契约与前端期望 `AUTH_007`
- **位置**：`internal/httpx/errcode.go:21`。
- **证据与复现**：常量写为 `"AUTH_0" + "7"`，Go 求值为 `"AUTH_07"`。红测 `TestCodeAuthMustChangePasswordValue` 断言 `"AUTH_007"` 失败（实际 `"AUTH_07"`）；PG/HTTP 集成红测 `TestMustChangePasswordCodeContractIT` 请求非白名单接口实测返回 `{"code":"AUTH_07"}`（期望 `"AUTH_007"`）。契约证据：`internal/repo/testdata/real_corpus/API设计.md` 为 `AUTH_007`，`web/src/api/client.ts` 全局处理精确判断 `body.code === 'AUTH_007'`（未改 web），原提交 `0dd78ce` 也是 `"AUTH_007"`；后续 `193effc` 试图用拼接绕开外部工具对完整码串的误改写，却漏写了 `"07"` 里的一个 `0`。既有测试中有 4 处精确断言被改成了错误的 `"AUTH_07"`。
- **影响**：强制改密机器可读信号失真；依赖 `AUTH_007` 的客户端（含仓内前端全局兜底跳改密逻辑）无法把该 403 与普通 403 区分，SPA 全局兜底不跳转改密页。
- **最小修复**：常量改为 `"AUTH_0" + "07"`（值精确等于 `"AUTH_007"`，同时保留对历史外部工具误改写的规避）；把后端测试断言改回精确 `"AUTH_007"`，更新 Go/Swagger 注释并重跑 `swag init` 同步 `docs/docs.go`。
- **回归测试与验证**：`TestCodeAuthMustChangePasswordValue`、`TestMustChangePasswordCodeContractIT` 通过；`handler`、`middleware`、`integration` 全包通过，swag 二次生成零 diff。

#### 6. API Token 数量上限“先 Count 后 Create”并发超限，且过期未吊销 Token 永久占配额
- **位置**：`internal/service/api_token.go:133`（`CreateWithScope`）、`internal/repo/api_token.go:35`（`CreateWithinLimit`）。
- **证据与复现**：
  - 并发上限红测 `TestAPITokenQuotaConcurrentCreateRespectsLimit`：30 路并发都先通过 `CountByUser` 屏障再创建，基线实测 **30 个全部成功（期望 20），0 个返回 `TOK_001`（期望 10 个）**。
  - 过期配额红测 `TestAPITokenExpiredTokensDoNotConsumeQuota`：20 个有效期 1 天的 token 过期 48 小时后（`ValidateToken` 已全部判过期返回 `TOK_002`），再创建新 token 仍返回 `TOK_001` 被拒。
- **影响**：并发或滚雪球式操作可绕过“每人 20 个有效 Token”治理上限；轮换短期 CI token 的用户在一轮 token 到期后反而全部无法新建，只能手动吊销已失效记录。
- **最小修复**：新增 `CreateWithinLimit(ctx, m, limit, now)` 放进同一事务：PG 下先 `SELECT id FROM users WHERE id = ? FOR UPDATE` 按用户串行化并发创建，再按 `revoked_at IS NULL AND (expires_at IS NULL OR expires_at >= now)` 计数并插入（`expires_at >= now` 与 `ValidateToken` 的 `now.After(ExpiresAt)` 判失效严格互补，不提前一秒误杀边界 token）；不满足上限返回原 `TOK_001`。
- **回归测试与验证**：上述两个测试修复后通过（并发 30 路恰好 20 成功 10 个 `TOK_001`；全过期后可立即新建）；`api_token` 既有测试全通过。

#### 7. 存储/数据库故障被伪装成 401 `AUTH_001`/`TOK_002`，并误记 `unknown_user` 撞库审计
- **位置**：`internal/service/auth.go:149`（`Login`）、`internal/service/api_token.go:185`（`ValidateToken`）、`internal/middleware/auth.go:65` 与 `internal/middleware/mcp_auth.go`。
- **证据与复现**：红测 `TestStoreErrorsAreNot401CredentialErrors` 注入普通 DB 错误：基线 `Login` 返回 `AUTH_001`（期望 `SYS_001`，红日志 `expected:"SYS_001" actual:"AUTH_001"`）且 `auth.login_failed` 审计新增 1 条（`reason:unknown_user`）；`ValidateToken` 对 `GetByHash` 错误一律返回 `TOK_002`。中间件红测 `TestTokenLookupInfraErrorNot401` 中 `tokens` 返回普通 DB 错误时 `Auth` 和 `MCPAuth` 均硬编码返回 HTTP 401 `TOK_002`。
- **影响**：DB 抖动时用户被提示密码错、CI/MCP 被提示 token 已吊销/过期而停止重试；监控按 401 和 `unknown_user` 聚合会把数据库故障误判成撞库攻击，掩盖真实故障。
- **最小修复**：`Login`/`ValidateToken` 用 `errors.Is(err, repo.ErrNotFound)` 区分：不存在仍走原 `AUTH_001`/`TOK_002` 与审计；非 `ErrNotFound` 记录服务端 `slog.WarnContext` 并返回 503 `SYS_001`（`CodeDBUnreachable`），不写 `unknown_user`。中间件 `Auth`/`MCPAuth` 对 `tokens` 返回的错误统一调用 `httpx.FailServiceError(c, err)` 后 `c.Abort()`（`*ServiceError` 按原状态码/业务码渲染，普通 error 映射为 500 `INTERNAL`）。
- **回归测试与验证**：`TestStoreErrorsAreNot401CredentialErrors`、`TestTokenLookupInfraErrorNot401` 通过；`TestAPITokenValidateFailures`、`TestAuthTokenPathRouting` 等既有测试在将测试桩返回值对齐为接口文档约定的 `*ServiceError(TOK_002)` 后全部通过。

#### 8. OIDC 未校验 `userinfo.sub` 与已验证 `id_token.sub` 一致
- **位置**：`internal/service/oidc.go:214`（`HandleCallback`）。
- **证据与复现**：红测 `TestOIDCUserInfoSubjectMismatchRejectedIT`（真实 HTTP login/callback/token 与 RSA 签名 mock IdP）：`id_token` 合法签名、`aud/nonce/exp` 均正确且 `sub="user-sub-1"`，但 `/userinfo` 返回 `{"sub":"attacker-sub-999","email":"victim@corp.com","email_verified":true}`。基线没有拒绝，callback 正常发一次性 code，`oidcLogin` 拿到 **HTTP 200 及受害者邮箱对应账号的 JWT**（红日志期望 302 带 `oidc_error`，实际 200）。对照组同 `sub` 正常登录。
- **影响**：OIDC Core 1.0 §5.3.2 强制要求 client 校验两者 `sub` 相同。在 IdP userinfo 缓存串号、前置代理误缓存 userinfo 响应或多客户端混淆时，攻击者用自己的合法 IdP 登录可被映射到他人邮箱对应的本地账号（含管理员）。
- **最小修复**：在 `HandleCallback` 读取 `claims.Raw["sub"]` 并与 `idToken.Subject` 比对，要求两者均非空且完全相等，否则返回 `AUTH_010`（`CodeOIDCLoginFail`）业务错误。同步给 `m13_oidc_test.go` 的 mock userinfo 在未显式给 `sub` 时补齐与 `id_token` 相同的默认 `sub="user-sub-1"`（OIDC 规范要求 UserInfo 必含 `sub`，原 mock 漏给）。
- **回归测试与验证**：`TestOIDCUserInfoSubjectMismatchRejectedIT` 及全部 OIDC/M13 集成测试在 SQLite 与 PG17 下通过。

#### 9. 撤销已禁用管理员的角色被误拦为 `USER_003`“最后一名管理员不可被降级”
- **位置**：`internal/service/user_admin.go:212`（`SetAdmin` 的 `guardRole` 条件）。
- **证据与复现**：`SetStatus` 设置 `guardRole` 时有 `target.Status == model.UserStatusActive` 判断，`SetAdmin` 漏了这一判断；而 `SaveWithAdminGuard` 只统计 `status = 1` 的活跃行数，若目标本身已禁用，统计到的活跃人数不含目标，只要当前只有 1 名其他活跃管理员就会 `len(ids) <= 1` 误判。红测 `TestSetAdminDemoteAlreadyDisabledAdminAllowed` 修正夹具后在隔离基线代码副本上精确失败于 `SetAdmin` 行，返回 `USER_003`（日志 `/tmp/evidence/red-setadmin-disabled-verify.log`）。
- **影响**：管理员无法清理已禁用账号遗留的管理员标记，只能先重新启用再撤权（引入短暂账号启用窗口和多余审计噪音）。
- **最小修复**：`SetAdmin` 条件补一行 `&& target.Status == model.UserStatusActive`，使保护只作用于“真的从活跃集合中减少人数”的操作（1 行最小修复）。
- **回归测试与验证**：`TestSetAdminDemoteAlreadyDisabledAdminAllowed` 通过，`user_admin` 既有管理保护测试全部通过。

#### 10. 本地建号 `auth_source` 落库为未定义枚举 `0`（应为 1=本地密码）
- **位置**：`internal/model/model.go:33`（`User.AuthSource` GORM tag）、`migrations/schema_0006_source_url_and_auth_source.up.sql`。
- **证据与复现**：schema 定义 `auth_source` 枚举为 1（本地，默认）/2（OIDC），但 `model.User.AuthSource` 缺 `default:1` GORM tag，`UserRepo` 用 GORM `Create` 写入全部字段，四条本地建号路径（注册、邀请注册、管理员创建、Bootstrap）又都没给 `AuthSource` 赋值，于是显式把零值 `0` 写库覆盖 DB 的 `DEFAULT 1`（`schema.up.sql` 注释恰好警告过这一机制）。红测 `TestLocalUserAuthSourceDefaultOne` 和 `TestLocalUserAuthSourceDBDefaultIT` 实测自助注册与管理员创建的本地账号 `auth_source` 均为 **0（期望 1）**，`/auth/me` 也返回 `auth_source:0`。
- **影响**：破坏账号来源数据完整性；按 `auth_source = 1` 过滤本地账号的运维/统计 SQL 会漏掉全部本地用户。
- **最小修复**：给 `AuthSource` tag 补 `;default:1`（GORM 对带 `default` tag 的零值字段自动省略，交由 DB `DEFAULT 1` 填充；非零 `2` 仍照常写入，OIDC 路径不受影响），并在 `schema_0006` 中执行 `UPDATE users SET auth_source = 1 WHERE auth_source = 0` 回填存量；`FakeUserRepo` 同步该默认值语义。
- **回归测试与验证**：上述两个测试在 SQLite 与 PG17 下通过（显式 OIDC `2` 仍保持 `2`），0006 迁移测试验证存量 `0` 回填为 `1`。

---

### 二、检索与 rerank（缺陷 11–14）

#### 11. Rerank `params.top_n` 截断未返回项被填 `0` 分混入结果，越界/重复索引静默接受
- **位置**：`internal/llm/openai.go:368`（`Rerank` 及 `:415-418` 索引校验）、`internal/service/search.go:314`（`tryRerank` 过滤）。
- **证据与复现**：
  - `Provider.Rerank` 契约是“返回与 `docs` 等长的分数切片”，但 `params.top_n` 允许传给上游请求前 N 名。上游只返回 `top_n` 条时，客户端为整个 `docs` 分配 `out` 并只填返回的 index，**未返回位置保持 `0.0`**；而 rerank 模型分数允许为负（`modelcfg` 对 `min_relevance` 不限定区间），伪造的 `0.0` 会排在真实的负分之前。同时越界 index 被静默忽略、重复 index 互相覆盖，只要长度对得上 `tryRerank` 就标记 `Reranked=true`（越界+高 `min_relevance` 时还能把候选全部滤空，让问答误答“没有找到相关内容”）。
  - 跨层红测（真实 `OpenAIProvider` + 真实 `SearchService` + `httptest` 上游）：4 个候选，`top_n=2`，上游返回 index 2（-1.5）与 index 0（-3.25）。基线实测 `Reranked=true, Total=4`，顺序为 `[12, 14, 13, 11]`——未入选的候选 12、14 被填 `0` 后排在第一、第二，期望的 `[13, 11]` 被挤到第三、第四。另两组红测（重复 index 覆盖、越界 index 99）基线均 `Reranked=true`（应降级 RRF）。
- **影响**：配置 `top_n` 的 rerank 不仅没截断，反而把被 reranker 淘汰的低分资料推上检索头部并计入 RAG 问答上下文；畸形响应静默污染精排结果。
- **最小修复**：`Rerank` 对越界 index 或重复 index 返回 `ErrBadResponse`（触发既有 `tryRerank` RRF 降级）；未返回位置填 `math.Inf(-1)` 显式哨兵（注释写入 `Provider.Rerank` 契约）；`tryRerank` 在配对与 `min_relevance` 过滤前剔除 `-Inf` 项，若剔除后为空（上游没给出任何有效候选）则回退 RRF（不误伤 `min_relevance` 合法筛空语义）。`top_n` 参数本身仍原样透传上游。
- **回归测试与验证**：`TestSearchRerankTopNDropsUnreturnedCandidates`、`TestSearchRerankMalformedIndexFallsBackToRRF` 通过（修复前红日志 `red-rerank.log`、后绿日志 `green-rerank.log`），`llm`/`service` 包测试全通过。

#### 12. PG 模糊检索支误用 `<<%`（`strict_word_similarity`）预筛，漏召回非整词边界词形变体
- **位置**：`internal/repo/trgm.go:153`（`fuzzy` SQL 条件）及 `trgm.go` 常量注释。
- **证据与复现**：基线 SQL 写为 `(@kw_fuzzy <<% c.content AND word_similarity(@kw_fuzzy, c.content) > 0.5)`，注释声称 `<<%` 按 `pg_trgm.word_similarity_threshold`（还误写缺省值 0.5）预筛。实际 PostgreSQL 系统目录与文档中 `<<%` 对应 **`strict_word_similarity`**（受 `strict_word_similarity_threshold` 控制，强制词边界对齐），`<%` 才是 `word_similarity`（PG17 默认 GUC 为 0.6，不是注释写的 0.5）。内层粗筛被 `<<%` 过滤后，后面的 `word_similarity > 0.5` 复核根本没机会执行。PG17 实测：`"deploys"` 对 `"deployment guide"` 的 `word_similarity=0.75`、`strict_word_similarity≈0.46`，`<<%` 为 false 而 `<%` 为 true。红测 `TestHybridSearchFuzzyWordSimilarityIT`（向量正交屏蔽向量腿）：PG 下查询 `"deploys"` 与 `"configs"` 均 **0 命中**，而 SQLite 命中对应文件。
- **影响**：生产 PG 的模糊兜底支对英文词形变化、跨词边界片段大量漏召回，与代码自身声明的 `word_similarity > 0.5` 口径及 SQLite 测试行为不一致。
- **最小修复**：模糊支条件改为 `word_similarity(@kw_fuzzy, c.content) > %g`（值 `0.5`）。不用 `<<%`（词边界错误），也不用 `<%` 预筛（GUC 默认 0.6 会剪掉 0.5～0.6 区间），直接按显式阈值判定；同步修正注释和 `trgm_test.go` 字符串断言。实测 `EXPLAIN` 确认 `kb_id` 条件仍可用索引（`Index Cond: kb_id = 1`）只在本库分块内过滤。
- **回归测试与验证**：`TestHybridSearchFuzzyWordSimilarityIT` 在 PG17 与 SQLite 均通过；真实语料检索评测门禁 `keywordHitAt5Floor`（14/34）在 PG 下继续通过。

#### 13.（测试方言一致性缺陷）SQLite 混合检索把向量模型/维度过滤加在整表查询上，关键词腿丢分块
- **位置**：`internal/repo/search_sqlite.go:73`（向量腿过滤条件）。
- **证据与复现**：PG 设计明确“关键词侧不过滤模型，保证重建索引期间仍可文本检索”（`kw` CTE 只按 `kb_id` 过滤），但 SQLite 实现把 `chunks.embedding_dim = ?` 和 `embedding_entry_id = ?` 加在加载所有候选行的底层 GORM 查询上，使关键词腿也只能看到当前模型/维度分块。红测 `TestHybridSearchKeywordLegModelFilterParityIT`：同库 3 条分块都含精确关键词，分别属于当前 entry、另一 entry、`NULL` entry（异维度）且向量均与查询正交，传当前 `embeddingEntryID` 检索——PG 返回 **3 条**（符合设计），SQLite 只返回 **1 条**。
- **影响**：主要影响跑在 SQLite 上的集成测试与本地联调：切换 embedding 模型后重建期间或存在 `NULL` entry 分块时，SQLite 下关键词召回少于线上 PG，掩盖生产表现。PG 生产 SQL 本身无此缺陷（如实注明）。
- **最小修复**：`search_sqlite.go` 只在计算向量距离和加入 `vecHits` 前判断 `EmbeddingDim`（改用 `*int` 兼容 NULL）与 `EmbeddingEntryID` 是否匹配，且仅在满足向量过滤条件时 `DecodeVector`；关键词 `kq.assess` 对所有本库行执行。
- **回归测试与验证**：`TestHybridSearchKeywordLegModelFilterParityIT` 与全部 `TestHybridSearch*`、向量维度集成测试在 SQLite 和 PG17 下均通过。

#### 14. 查询改写 `drain` 忽略 `ChatDelta.Err`，半截改写被当成功并写入缓存
- **位置**：`internal/service/query_rewrite.go:269-286`（`drain`）、`:200`（去重超时指标）。
- **证据与复现**：`llm.ChatDelta` 契约明确“上游中断用 `Err`”（`OpenAIProvider.ChatStream` 在流中断时推入 `ChatDelta{Err:...}` 再关闭通道），但 `drain` 只看通道是否关闭，从不检查 `d.Err`。红测 `TestQueryRewriteStreamErrNotTreatedAsSuccessOrCached`（覆盖 `Rewrite` 与 `RewriteWithContext`）：上游先发 `Content:"半截改写词"` 再发 `ChatDelta{Err: ...}` 后关闭，基线返回 `err == nil` 且返回残句而非原查询，还写入缓存——第二次相同查询直接命中坏缓存，上游只被调用了 **1 次（期望 2 次）**。另 `RewriteWithContext` 在 `drain` 超时已记一次 `StageFailure("query_rewrite","timeout")` 后又重复记一次，造成超时指标双计。
- **影响**：开启 `QUERY_REWRITE_ENABLED` 后，上游一次中途抖动不仅本次检索用了残缺检索词，还会在整个 `CacheTTL` 内持续拉低该查询的召回质量，且监控没有改写失败指标。
- **最小修复**：`drain` 记录首个 `d.Err` 并继续排空通道至关闭（防上游发送方阻塞），通道关闭时若有 `streamErr` 则记一次 `error` 指标并返回错误（超时仍记一次 `timeout`）；上层已有的 `err != nil` 分支自然回退原查询 `q` 且不执行 `cachePut`；删掉 `RewriteWithContext` 外层重复的 timeout 指标计数。
- **回归测试与验证**：`TestQueryRewriteStreamErrNotTreatedAsSuccessOrCached` 两个子测试均返回原查询+非 nil 错误、第二次重新调用上游；全部 `TestQueryRewrite*` 既有用例通过。

---

### 三、SSE 会话落库（缺陷 15–21）

#### 15. Continue 用本次新检索 `hits` 对合并全文重算引用，旧 `[n]` 错绑新文档或零命中时旧引用被清空
- **位置**：`internal/service/chat_ask.go:306`（`sources` 构建）、`:361`（`citationsOf(combined, sources)`）、`internal/service/chat_citation.go:204`（`mergeContinueSources`）。
- **证据与复现**：基线 `continueCore` 在续写完成后执行 `combined := m.Content + continuation; cites := citationsOf(combined, hits)`，`hits` 是**本次重新检索**的结果，`citationsOf` 按正文 `[ref]` 直接取 `hits[ref-1]`；随后 `SaveGeneratedMessage` 在事务里先 DELETE 该消息全部旧引用再插入新引用。两个场景的红测（`TestContinuePreservesSpaceAndOldCitation`）：
  - 场景 A：原回答 `"见 [1]，步骤是"`，原引用 `SourceIndex=1, ChunkID=1111`；本次新检索第 1 条变成 `ChunkID=2222`，续写只输出 `" return true"`（根本没提 `[1]`），合并正文里的旧 `[1]` 被映射到 `2222`——基线落库引用 `expected ChunkID: 1111, actual: 2222`。
  - 场景 B：本次检索返回 **0 命中**，模型正常续写出文字完成，正文仍有 `[1]`，但 `citationsOf(combined, nil)` 为空，`SaveGeneratedMessage` 把所有旧引用删光（基线引用数变 0）。
- **影响**：永久污染 `message_citations` 落库数据：用户点击旧回答的 `[1]` 跳到完全无关的文档，或在正文仍有编号时丢失全部出处；后续历史接口一直返回错绑/缺失引用。
- **最小修复**：新增纯函数 `mergeContinueSources(oldCites, newHits)`：优先把旧引用快照放到原 `SourceIndex` 对应的 1 基槽位（对 `1..200` 合理范围且不超最终数组长度的槽位），旧引用与 `newHits` 按 `ChunkID` 去重，剩余空位用线性两遍指针填充剩余条目成稠密切片（两遍分配避免补空槽抢走后面预留槽位的条目）。在 `continueCore` 中通过既有 `ConvStore.ListMessages` 读取原引用，构造 `sources`，再用**同一个 `sources`** 传给 `buildChatContinueSystem(sources)` 和 `citationsOf(combined, sources)`，使 prompt【资料】编号、模型看到的编号与旧正文 `[n]` 三者严格一致。零新命中时旧资料仍在 `sources` 中，引用不会丢。同步补 `fakeConvStore.ListMessages` 回填 `SourceIndex`（测试替身与真 repo 对齐）。
- **回归测试与验证**：`TestContinuePreservesSpaceAndOldCitation` 两子场景、`TestMergeContinueSourcesSlotsAndDedup`（含 `SourceIndex=2` 非 1 起始与 ChunkID 去重边界）及 `chat` 既有引用测试全部通过；真实 DB `integration` 套件在 SQLite 与 PG17 下通过。

#### 16. Continue 拼接前 `TrimLeft` 删除前导空格/换行/缩进，正文粘连且与 SSE delta 不一致
- **位置**：`internal/service/chat_ask.go:359-360`。
- **证据与复现**：SSE 发送给客户端的 `delta` 是未裁剪的原片段，但落库前基线做 `strings.TrimLeft(sb.String(), " \t\r\n")` 再拼到 `m.Content`。红测：基底 `"见 [1]，步骤是"` + 模型 delta `" return true"`，基线落库为 `"见 [1]，步骤是return true"`（期望 `"见 [1]，步骤是 return true"`，红日志精确打印该差异）。英文 `"the quick"+" brown"` 会变 `"the quickbrown"`，代码 `"\n    return true"` 会被剥成 `"return true"` 直接粘在上一行末尾。
- **影响**：续写后的英文句子、代码块缩进和 Markdown 换行被永久破坏；用户流式过程中看到的正确文本与刷新后的历史文本不一致。
- **最小修复**：去掉 `TrimLeft` 和冗余二次判断，直接 `continuation := sb.String(); combined := m.Content + continuation`（纯空白续写在函数前段已有专门分支处理，无需在拼接处删空白）。
- **回归测试与验证**：`TestContinuePreservesSpaceAndOldCitation` 断言精确字符串相等通过；SSE/Chat 集成测试通过。

#### 17. 终态 `error` 帧先于生成占位释放发出，客户端收到后立即重试撞 422“正在生成”
- **位置**：`internal/service/chat_ask.go:218`（`startGenerationLease` 幂等释放）、`:272`（`continueCore` `emitError`）、`:436`（`askCore` `emitError`）。
- **证据与复现**：基线把 `ReleaseGeneration` 放在 `defer` 中执行，所有提前失败分支都先 `emit(error)` 再 `return`；而 HTTP 层 `writeSSE` 收到 `error` 写完并 Flush 后立即返回，不等服务协程跑完 defer。且原 `stopLease` 的 `once.Do` 只包了 `close(stopCh); wg.Wait()`，`ReleaseGeneration` 在 `once.Do` 外面，多次调用会重复执行。红测 `TestContinueErrorFrameAfterLeaseReleased` 在 store 包装层追踪 `ReleaseGeneration` 完成状态：基线客户端（事件通道消费方）收到 `error` 事件时，释放动作尚未发生（`releasedAtErrorEvent == false`）。子代理在可控阻塞 `ReleaseGeneration` 的探针中同步立即重试 `Regenerate`，实测第二次拿到 `VALIDATION_FAILED: 该回答正在生成或续写中`（422）。
- **影响**：遇到 LLM 空响应（`LLM_002`）、模型短暂报错或检索错误时，用户/前端/MCP 立刻点重试却得到莫名其妙的 422，必须再手动重试一次。
- **最小修复**：`startGenerationLease` 把“停心跳 + 非 finalized 时的 `ReleaseGeneration`”整体放进 `once.Do`（保证幂等）；在 `askCore`/`continueCore` 中新增 `emitError` helper，所有终态失败在发 `error` 事件前先调用 `stopLease(false)`（新 Ask 无占位时 `stopLease == nil` 直接发帧；`ReleaseGeneration` 带 `gen_version` 条件，不会误释放新持有者租约）。成功/部分文本已落库的路径因 `SaveGeneratedMessage` 已在事务内置 `continuing=false`，保持原行为。
- **回归测试与验证**：`TestContinueErrorFrameAfterLeaseReleased` 通过；既有生成/重生成/续写并发测试及 `-race` 全通过。

#### 18. `finish_reason="length"`（token 上限截断）被当作完整回答落库，`interrupted=false` 封死 Continue
- **位置**：`internal/llm/provider.go`（`ChatDelta.FinishReason`）、`internal/llm/openai.go:263`（ChatStream 透传）、`internal/service/chat_ask.go:618`（`askCore` `interrupted` 判定）及 `continueCore` 的 `length` 处理。
- **证据与复现**：`OpenAIProvider.ChatStream` 原先只取 `Delta.Content` 和 `Usage`，`finish_reason="length"` 那一帧 `Content` 为空被 `continue` 跳过，结束原因被丢弃。红测 `TestAskFinishReasonLengthPersistedAsInterrupted` 使用**真实 `OpenAIProvider`** 消费 mock SSE（delta 文本帧 + `{"delta":{},"finish_reason":"length"}` 帧 + `[DONE]`）并走真实 `ChatService.Ask`：基线落库消息 `interrupted=false`；再调 `Continue` 会被 `ContinueWithModel` 拒绝（`VALIDATION_FAILED: 该回答未中断，无需继续生成`）。子代理在 SQLite 与 PG 上探针实测一致。
- **影响**：模型输出达到 `max_tokens` 上限被截断的长回答（长代码、长总结最常见）显示为“正常完成”，却永远无法通过 `Continue` 补全，用户只能整条重生成再冒一次被截断风险。
- **最小修复**：`ChatDelta` 增加 `FinishReason string` 字段并在 `ChatStream` 遇到非空 `FinishReason` 时即使 `Content` 为空也下发；`askCore`/`continueCore` 流读取中记录 `FinishReason`，若为 `"length"` 则按部分输出落 `interrupted=true`，同时 `streamErr == nil` 且在线时照常发 `done`（`notifyDone=true`）。只读核对前端代码确认：前端 `use-chat.ts` 的 `done` 分支触发 `finishAndSync` 拉取权威历史，而 `reading.tsx` 按 `message.interrupted` 渲染「中断」标签与「继续生成」入口——因此**不改 `web/**`** 就能正确展示 Continue 按钮。
- **回归测试与验证**：`TestAskFinishReasonLengthPersistedAsInterrupted` 断言 `done` 事件到达且落库 `interrupted=true` 通过；`llm` 包全部流式测试通过。

#### 19. `SaveGeneratedMessage` 与并发删模型条目撞外键丢整篇回答，且 INTERNAL 错误直接回显原始 SQLSTATE
- **位置**：`internal/repo/conversation.go:403`（`FOR KEY SHARE` 检查）、`internal/service/chat_ask.go` 中 `persist`/`continueCore` 的 `gerr != nil` 分支。
- **证据与复现**：
  - FK 竞态红测 `TestSaveGeneratedMessageMissingModelEntryIT`（SQLite + PG17 双端）：模拟生成期间模型条目已被删除（传入库中不存在的 `model_entry_id=987654321`）后调用 `SaveGeneratedMessage` 写正文。`ON DELETE SET NULL` 只清理**当时已存在**的消息行，新写入的旧 ID 撞 `messages_model_entry_id_fkey`（PG `SQLSTATE 23503`、SQLite FK 约束失败），整个事务回滚，回答正文丢失（基线返回非 nil error、`applied=false`）。非默认条目允许管理员删除，因此该竞态在正常运维操作下即可触发。
  - SQL 泄露红测 `TestAskSaveErrorDoesNotLeakSQLState`：store 返回含 `SQLSTATE 23503` 和约束名的数据库错误，基线原样放进 SSE `error` 帧 `Message: gerr.Error()`（对比 HTTP 接口的 `FailServiceError` 对非业务错误统一只返回 `"服务内部错误"`）。
- **影响**：管理员清理/下线非默认模型条目时，正在生成的用户回答整篇落库失败直接丢弃；API 客户端收到内部表名/约束名/SQLSTATE 等数据库实现细节。
- **最小修复**：在 `SaveGeneratedMessage` 事务开头，若 `m.ModelEntryID != nil` 则对 `model_entries` 对应行加 `FOR KEY SHARE` 锁（阻塞并发 `DELETE` 直到本事务提交，SQLite 自动忽略锁子句），查询不到行则把 `m.ModelEntryID` 置 `nil` 写 NULL 保住正文。所有落库失败的 SSE `INTERNAL` 分支改为发通用文案（如 `"保存生成结果失败，请稍后重试或刷新会话"`），并用 `slog.Error` 在服务端日志记录完整 `gerr`（`!applied` 代际守卫拒绝分支同样走 `emitError` 先释放再提示）。
- **回归测试与验证**：`TestSaveGeneratedMessageMissingModelEntryIT`（双端）和 `TestAskSaveErrorDoesNotLeakSQLState` 通过；`conversation` 事务回滚一致性测试在 PG 下继续通过。

#### 20. MCP `ask` 工具引用列表用 `Seq` 编号而正文用原始 `[n]`，Agent 引用错配文件
- **位置**：`internal/mcpserver/sse.go`（`Citation.SourceIndex` 字段）、`internal/mcpserver/tools.go:110`（编号标签）。
- **证据与复现**：服务端契约中 `Seq` 是按正文首次出现顺序从 1 重排的序号，`SourceIndex` 才是正文里的 `[n]`；Web 端已用 `source_index` 映射，但 `mcpserver.Citation` 结构体漏了 `SourceIndex` 字段，反序列化时直接丢弃，输出尾部清单时用 `ct.Seq` 编号。红测 `TestMCPAskCitationLabelUsesSourceIndex` 通过真实 MCP Streamable HTTP Server + 官方 MCP Client `CallTool("ask")` 全链路执行：
  - 正文 `"详见 [2]。"`，citations 为 `[{seq:1, source_index:2, file_path:"b.go"}]`：基线输出尾部为 `引用：\n[1] b.go`——正文 `[2]` 在列表里找不到 `[2]`，列表 `[1]` 反而标的是只出现在 `[2]` 语境的 `b.go`。
  - 正文先 `[2]` 后 `[1]`：基线输出 `[1] b.go`、`[2] a.go`，两个编号全部对调。
- **影响**：MCP 主要消费者是 IDE/Agent 里的大模型，编号错配直接导致模型把论据归到错误源码文件并在后续回答中引用错路径。
- **最小修复**：`Citation` 补 `SourceIndex int64 \`json:"source_index"\``；`tools.go` 渲染标签时优先用 `ct.SourceIndex`（`<=0` 时回退 `ct.Seq` 兼容缺字段旧数据）。
- **回归测试与验证**：`TestMCPAskCitationLabelUsesSourceIndex` 两个子测试通过；`mcpserver` 全包测试与 `-race` 通过。

#### 21. 同会话并发新 `Ask` 无互斥导致 U1,U2,A2,A1 交错落库，Regenerate 用错问题覆盖 A1
- **位置**：`internal/service/chat.go:187`（`tryLockConversationAsk`）、`internal/service/chat_ask.go:55`（`AskWithModel` 互斥与 `askCore` `onDone`）。
- **证据与复现**：`AskWithModel` 先插 `user` 消息，但 `assistant` 消息直到生成收尾才插入，ID 由完成顺序决定。两个并发提问 U1、U2 若 Q2 先完成，则消息 `id` 顺序为 `U1, U2, A2, A1`；而 `UserMessageBefore(convID, A1.ID)` 取 `id < A1.id` 的最后一条 user 消息，得到的是 **U2（Q2）**。子代理用可控阻塞 streamer 在 SQLite 和 PG 真库实测：对 A1 调 `Regenerate` 后，A1 的内容被覆盖成了 Q2 的新回答，多轮历史也变成连续两个 user、连续两个 assistant 导致 `chatTurns` 错配。我们的红测 `TestConcurrentAskSameConversationRejected` 在第一路 Ask 阻塞在 LLM 流时发起第二个 Ask：基线第二个 `Ask` 返回 `err == nil`（红日志 `An error is expected but got nil`）。
- **影响**：历史展示与模型多轮上下文错乱；对某条回答重生成时实际重生成的是另一条提问并覆盖原回答内容。
- **最小修复**：在 `ChatService` 增加 `sync.Map` 存放按会话的 `cap=1` channel 作非阻塞互斥（`LoadOrStore` + 非阻塞发送占位，避免泄漏式阻塞堆积）。`AskWithModel` 在插入 `user` 消息前 `tryLockConversationAsk`，若未抢到立即返回非 401 的 `CodeValidation` 错误（`"会话上一条提问仍在生成中，请稍后再发送"`，**不落第二条 user 消息**）；抢到后在 `CreateMessage`/`SaveConversation` 出错路径即时释放，正常路径通过给 `askCore` 增加可选 `onDone` 回调把释放挂到后台生成协程结束处（确保占位一直保留到 assistant 落库完成）。Regenerate/Continue 是原地更新既有 `m.ID` 行，不改变消息 `id` 顺序。
- **回归测试与验证**：`TestConcurrentAskSameConversationRejected` 通过（断言第二个 Ask 报错且库中只有 1 条 user 消息），PG 下 `-count=5` 全通过；全部既有并发/多轮 `service`/`integration` 测试无回归（没有既有测试依赖同会话未完成的并发双 Ask）。

---

### 四、摄取与 URL 抓取（缺陷 22–25）

#### 22. 文件清单 upsert 用结构体 `Assign` 被 GORM 跳过 nil，残留历史 error 与 content_hash
- **位置**：`internal/repo/document.go:179`（`fileUpsertAssign`）、`UpsertFile` 与 `upsertFileTx`。
- **证据与复现**：`UpsertFile` 和 `upsertFileTx` 用 `.Assign(model.DocumentFile{... ContentHash: f.ContentHash, Error: f.Error ...})`；GORM 对 `Assign(struct)` 走 `BuildCondition` 跳过零值/nil 指针字段，导致 SQL 里没有 `error = NULL` 和 `content_hash = NULL`。红测 `TestUpsertFileClearsNilFieldsIT`（SQLite + PG17 双端）实测三类失败：
  - 文件之前因超 5MB 写入 `FileStatusFailed` 与 `error="超过单文件 5MB 上限"`，恢复索引后传 `Error=nil` 的 indexed 元数据，DB 中 `Error` 依然非 nil；
  - 已索引文件全量重建时加入排除规则，`MaintainFilesIfTaskRunning` 写入 `Excluded` 标记（`ContentHash=nil`），旧 `content_hash` 保留在 DB 中；
  - `UpsertFile` 传 `ContentHash=nil` 同样清不掉旧 hash。
- **影响**：前端文件列表对已恢复文件继续展示历史报错；更严重的是排除标记留着旧 `content_hash` 后，管理员取消排除规则，下一次增量同步按 `existing.ContentHash == hash` 直接 `continue` 跳过该文件，使其**永久保持 0 分块不被索引**，除非远端内容再次改变或人工全量重建。
- **最小修复**：抽出 `fileUpsertAssign(f) map[string]any`，显式列出 `status, language, size, content_hash, error, updated_at` 全部键（nil 值以 `map` 传入不会被 GORM 零值过滤），两个入口统一使用。
- **回归测试与验证**：`TestUpsertFileClearsNilFieldsIT` 在 SQLite 与 PG17 下全部通过（红日志 `red-upsert-it.log` 三条消息均失败 → 修复后全绿）；`repo` 全量集成测试通过。

#### 23. URL/Git 预检 DNS 解析失败被误判为 `Blocked` 策略拒绝，0 次重试并误导修改 `FETCH_ALLOW_CIDRS`
- **位置**：`internal/netguard/policy.go:16`（`ErrBlocked`）与 `ResolveHost`/`checkIP`、`internal/rag/fetch.go:506`（Git）和 `:697`（URL）的分支映射。
- **证据与复现**：`netguard` 的 `ResolveHost` 对 `localhost`/私网命中和 `LookupIPAddr` 解析失败共用普通 error 返回通道，`FetchURL`/`FetchGit` 把 `CheckHost`/`ResolveHost` 的所有错误一律包成 `ErrURLBlocked`/`ErrRepoBlocked`，而 `pipeline.go` 的 `isNonRetryable` 把两者判为不可重试，`pipeline.go` 注释却明确写着“DNS、连接超时等仍走最多 3 次递增重试”。红测 `TestFetchURLDNSFailureIsNotPolicyBlocked` 与 `TestFetchGitDNSFailureIsNotPolicyBlocked` 访问 `.invalid` 保留域（稳定解析失败）：基线均返回 `ErrURLBlocked`/`ErrRepoBlocked`。子代理真实 Pipeline 探针实测：NXDOMAIN 后任务直接 `status=4 (failed)`、`retries=0`、队列 0 次重投，错误摘要却是“回环、内网与云元数据地址默认拒绝……配置 FETCH_ALLOW_CIDRS 放行”。
- **影响**：DNS 服务器超时/SERVFAIL/临时解析故障时，本可 30s 后自愈的任务直接终态失败（0 次重试），且错误文案引导管理员去修改无关的 `FETCH_ALLOW_CIDRS` 安全白名单。
- **最小修复**：`netguard` 新增哨兵错误 `ErrBlocked`，仅在策略判拦截处（`localhost` 分支、`checkIP`/`DialContext` 命中 `p.Blocked`）用 `%w` 包装；`LookupIPAddr` 失败不包 `ErrBlocked`。`FetchURL`/`FetchGit` 预检处按 `errors.Is(err, netguard.ErrBlocked)` 分流：策略拦截仍包 `ErrURLBlocked`/`ErrRepoBlocked`（不可重试），其余解析失败包可达性错误 `ErrURLUnreachable`/`ErrRepoUnreachable`（不在 `isNonRetryable` 黑名单标记中，自动进入递增重试），对外摘要变为“URL 无法访问/仓库地址不可达”（不含错误诱导）。
- **回归测试与验证**：上述两个 DNS 测试通过；`netguard` 全部 SSRF 测试（含 `localhost`、回环、私网、元数据 IP 拦截断言）通过；URL 真正不可达的网络故障仍可重试。

#### 24. 非 UTF-8 文本/网页（GBK、UTF-16）与 NUL 未归一 UTF-8 导致整篇摄取 `22021` 失败；HTML 块级文本粘连
- **位置**：`internal/rag/text_encoding.go:14`（`ToUTF8Text`/`decodeTextToUTF8`）、`internal/rag/fetch.go:740-751`（URL 解码与块级换行）、`internal/worker/pipeline_write.go:97`（切块前清洗）。
- **证据与复现**：
  - `FetchURL` 原先把原始字节直接 `string(raw)` 交给 goquery，不解析 `charset`；`FetchGit`/`FetchLocalDir` 直接 `os.ReadFile` 字节进切块；而切块器对小于窗口的块保留原字节、不做 `[]rune` 转换。GBK `.md`/网页或含 NUL 的 UTF-16 文本向量化后写 PG TEXT 时触发 `SQLSTATE 22021 invalid byte sequence for encoding "UTF8"`。子代理真 PG 探针实测 GBK `.md` 和 `charset=gb2312` 网页均重试 4 次后整篇 `failed`。
  - 红测 `TestFetchURLGBKCharsetNormalizedToUTF8`：GB2312 编码的网页（`<title>测试标题</title>`、两段正文）基线返回的 `title` 是乱码字节串 `"\xb2\xe2\xcaԱ\xea\xcc\xe2"`、`utf8.Valid(body)=false`、`utf8.ValidString(title)=false`。
  - 红测 `TestFetchURLBlockTagsSeparated`：`goquery` 的 `body.Text()` 把 `<p>Hello</p><p>World</p>` 直接拼成 `"HelloWorld"`（段落与列表项首尾粘连，破坏词边界、embedding 与关键词检索）。
- **影响**：中文 Windows 常见的 GBK 文本文件与老旧中文网页摄取必败，且在失败前已白调用多轮外部 embedding；HTML 段落粘连降低检索质量。
- **最小修复**：新增 `ToUTF8Text`/`decodeTextToUTF8`（UTF-8 BOM 去除、UTF-16LE/BE BOM 或 charset 声明解码、显式 GBK/GB2312/GB18030 解码、无 charset 但非合法 UTF-8 时尝试 GB18030 再兜底 `ToValidUTF8`，并剥离 NUL）；在 `FetchURL` 先按 `Content-Type` 的 `charset` 解码再解析 HTML，并在读 `.Text()` 前给 `br` 和块级标签（`p/div/li/tr/h1-h6/pre/blockquote/section/article`）前后插入换行，最后把非空行规整为单个 `\n` 连接；在 `pipeline_write.go` 的 `buildChunks` 循环开头对 `sf.Content` 统一 `rag.ToUTF8Text` 归一（hash、文件大小与切块均基于归一后的 UTF-8 文本）。
- **回归测试与验证**：两个 URL 红测与 `TestToUTF8TextGBKUTF16AndNUL` 通过；`rag` 全包测试与摄取集成测试通过。

#### 25. 确定性 SQLSTATE 数据异常（22 类/54000）被当临时故障重试 3 次，且裸 SQLSTATE 写入用户可见 error
- **位置**：`internal/worker/pipeline.go:512`（`isNonRetryable`）、`:550`（`classifyFail` default 分支）。
- **证据与复现**：红测 `TestSQLDataExceptionsAreNonRetryableAndSanitized` 对包装后的 `pgconn.PgError{Code:"22001"/"22021"/"54000"}` 调用 `isNonRetryable` 与 `classifyFail`：基线 `isNonRetryable` 全部返回 **false（期望 true）**，`classifyFail` 返回原串，其中含 `SQLSTATE 22001` 和底层错误细节。子代理真 PG 探针构造 1160 字符深层 Git 路径，写入 `VARCHAR(1000)` 触发 `22001` 后重试 3 次仍失败，文档 error 直接存 `ERROR: value too long ... (SQLSTATE 22001)`。
- **影响**：超长路径、字段长度超限、非法编码等确定性输入错误重抓+重嵌入重试 3 次（每次间隔递增累计数分钟并重复调用付费 embedding API）也必然失败；原始数据库报错直接展示给用户。
- **最小修复**：`isNonRetryable` 通过 `errors.As` 识别 `*pgconn.PgError`，当 SQLSTATE 属于 class `22`（data_exception）或 `54000`（program_limit_exceeded，如 btree 索引项超 2704 字节）时返回 `true`；`classifyFail` 遇到 `pgconn.PgError` 时返回通用友好摘要（提示检查文本编码、字段大小或路径长度，带 `DOC_003` 码），不回显 SQL/SQLSTATE/约束名。网络/DNS 可达性错误不在此列，保留重试（测试中也单独断言了 `ErrURLUnreachable` 仍 `isNonRetryable == false`）。
- **回归测试与验证**：`TestSQLDataExceptionsAreNonRetryableAndSanitized` 通过；`worker` 全包单测与集成测试通过。

---

### 五、迁移与并发（缺陷 26–27）

#### 26. 迁移 runner 无 `lock_timeout`，外部持锁会话可无限期阻塞并拖死全部副本启动
- **位置**：`internal/database/database.go:126`（`migrationLockTimeoutSQL`）、`:138`（`ensureMigrationsTable` 事务）、`:167`（`applyMigration` 事务）。
- **证据与复现**：迁移 runner 顶层 `ctx := context.Background()`，每个迁移事务拿到连接后先执行 `SELECT pg_advisory_xact_lock(...)`，事务的 `lock_timeout` 默认为 `0`（无限等）。红测 `TestMigrateLockTimeoutOnAdvisoryLockIT` 用独立数据库连接在会话级持有 `pg_advisory_lock(hashtext(current_database()))`，随后在 goroutine 中调用真实 `Migrate(dsn)`：基线超过 **24 秒**仍不返回（红测因 `t.Fatal` 触发，defer 释放锁后协程才正常退出，无测试泄漏）。子代理另用另一会话对表加 `ACCESS EXCLUSIVE` 锁验证：`Migrate` 3 秒后仍在 `wait_event_type='Lock'` 等待，`lock_timeout=0`。
- **影响**：滚动升级或蓝绿发布时，只要旧实例存在未提交长事务（如持有 `ALTER TABLE` 所需的 `ACCESS EXCLUSIVE` 冲突锁）或异常实例未释放迁移锁，新实例会一直握着 advisory 锁无限等待，后续所有启动的 API/Worker 副本全部堆积在 `pg_advisory_xact_lock` 上，整个集群卡死无法启动。
- **最小修复**：新增常量 `migrationLockTimeoutSQL = "SET LOCAL lock_timeout = '15s'"`，在 `ensureMigrationsTable` 与 `applyMigration` 两处 `BeginTx` 之后、**获取 advisory lock 之前**执行——使 `lock_timeout` 同时对后续 advisory 锁和 DDL 表锁生效。超时触发 `55P03` 后事务整体回滚（不会留下半拉子 `applied_migrations`），进程启动失败退出并由 K8s/compose 重启策略重试。刻意不设置短 `statement_timeout`，避免大表正常数据清洗迁移被误杀。
- **附带预防性门禁（非计数缺陷）**：新增 `TestMigrationSQLNoConcurrentlyOutsideComments`，检查内嵌迁移 SQL（剥离 `--` 注释后）不含 `CONCURRENTLY`，防止后续有人把必须在事务外执行的 `CREATE INDEX CONCURRENTLY` 写进迁移文件、上线时才在启动事务里撞 `SQLSTATE 25001` 卡死所有副本。当前仓库所有迁移文件本身不含 `CONCURRENTLY`，因此该测试在基线上也是通过的，明确标注为预防性测试。
- **回归测试与验证**：`TestMigrateLockTimeoutOnAdvisoryLockIT` 修复后在 **15.04s** 因 `55P03` 返回错误且 `applied_migrations` 表未残留；PG17 下 `internal/database` 全包（含并发多进程 `Migrate`、checksum、旧基线升级测试）及 `-count=2` 全部通过。

#### 27. `schema_0005` userinfo 清洗遗漏多处持久化列且读侧未脱敏，正则非贪婪对未编码 `@` 密码残留尾段
- **位置**：`migrations/schema_0006_source_url_and_auth_source.up.sql`、`internal/rag/fetch.go:340`（`userInfoRe`）、`internal/service/document.go`（`rowToItem` 与 `toDocumentFileItem` 及 `redactSourceURL`）、`internal/service/search.go:261`、`internal/service/chat_citation.go`（`citationsOf`/`citationItem`）。
- **证据与复现**：
  - `schema_0005` 只清洗了 `documents.repo_url`、`documents.name`、`audit_logs.detail`，遗漏了 `documents.source_url` 和 `message_citations.source_url`（引用快照来自检索时的 `h.SourceURL`），而文件路径类列（历史 URL 文档在 2861f20 前无 `<title>` 时用 `source_url` 作 `path`）和读侧 API 均未脱敏。子代理在 PG17 预置升级前带 `https://alice:s3cr3tToken@example.com/page` 的行执行真实迁移后调用真实 `DocumentService.List`、文件清单与 `ListMessages`：`name` 被清洗成 `https://example.com/page`，但同一行的 `source_url`、文件 `path`、`citation.source_url` 原封不动带着密码，且对 `visibility=2` 全员可见库的任何登录用户可读。
  - 正则本身也有缺陷：`schema_0005` 和 `rag.userInfoRe` 用的字符类是 `[^/@?#...]+`（排除 `@`），遇到密码里未编码的 `@`（如 `https://user:p@ss@host/...`）只吃到第一个 `@`，残留 `ss@host`。我们的红测 `TestRedactURLUserInfoUnencodedAtInPassword` 在基线上即失败。
  - 红测 `TestDocumentAndCitationDTOsRedactUserInfo`（`toDocumentFileItem`、`rowToItem`、`citationsOf`、`citationItem`）和 `TestSearchResultSourceURLRedactsUserInfo` 在基线上全部失败，输出均原样含 `s3cr3tToken`；PG 迁移红测 `TestMigrate0006ScrubsLegacySourceURLAndAuthSourceIT` 实测迁移后 `source_url` 仍含 `s3cr3tToken` 和 `ssword99` 残余段。
- **影响**：历史明文密码在宣称已做 P1-1 清洗后仍能通过文档列表/详情、检索和问答引用接口外泄；不完整的正则还给用户造成“已脱敏”的假象。
- **最小修复**（三管齐下，不改已冻结的 `schema_0005`）：
  1. **新增增量迁移 `schema_0006`**：对 `documents.source_url` 和 `message_citations.source_url` 用 POSIX 正则 `'([a-zA-Z][a-zA-Z0-9+.-]*://)[^/?#[:space:]]+@'` 做 `regexp_replace(..., '\1', 'g')`——字符类允许 `@` 但排除路径/查询/片段分隔符 `/` `?` `#` 和空白，贪婪匹配到最后一个 `@`，既保留 `scheme://` 前缀又不吃进 host/路径。只 UPDATE 这两列**无唯一索引**的文本列，避免盲目 UPDATE 路径列撞 `UNIQUE(document_id, path)` 的 23505 迁移风险。
  2. **`rag.userInfoRe` 同步改为贪婪** `[^/?#\s]+@`（含 `@` 字符），`RedactURLUserInfo` 对未编码多 `@` 密码也清洗彻底。
  3. **读侧纵深防御**：文档 `SourceURL`（`rowToItem` 同时供列表与详情 `itemOf`）、文件清单 DTO `Path`、检索结果 `SourceURL`、问答引用快照生成 `citationsOf` 与历史引用读取 `citationItem` 统一套 `RedactURLUserInfo`。严格只在响应 DTO 出口脱敏，不改数据库里 `document_files.path` 原值，因此 `PreviewFile` 按原始路径读磁盘的逻辑完全不受影响。
- **回归测试与验证**：所有上述脱敏单测和 PG 升级清洗 IT 通过（`https://alice:p@ssword99@example.com/page2` 迁移后精确变为 `https://example.com/page2`）；全新库与从 `schema_0005` 升级库的 schema 一致性不受影响（0006 为纯数据 UPDATE）。

---

### 六、Worker 生命周期与任务状态机并发（缺陷 28–32）

#### 28. 任务领取后 `GetDocumentByID` 临时 DB 故障触发 `d.ID` 空指针解引用 panic
- **位置**：`internal/worker/pipeline.go:275`（改为传 `t.DocumentID`；基线在 265 行写 `d.ID`）。
- **证据与复现**：`DocumentRepo.GetDocumentByID` 的所有错误分支（包括非 `ErrNotFound` 的连接错误/超时）都返回 `(nil, mapNotFound(err))`。`Process` 在 `ClaimQueuedTask` 把任务置 `running` 后读取文档，在 `err != nil && !ErrNotFound` 分支写 `p.requeueInfra(ctx, t.ID, d.ID, err, true)`，对 `d == nil` 求值 `d.ID`。红测 `TestProcessGetDocumentInfraErrorRequeuesWithoutPanic` 注入 `GetDocumentByID` 返回 `(nil, errors.New("db connection reset"))`：基线触发 `runtime error: invalid memory address or nil pointer dereference`（红日志 `red-worker-getdoc.log` 显示 `require.NotPanics` 捕获到 panic）。
- **影响**：DB 短暂抖动时，本应走 `requeueInfra` 恢复 `queued` 并在 15s 后延迟重投的任务变成 panic；asynq 虽有 recover 捕获 panic，但任务设置了 `MaxRetry(0)`，消息被直接归档不再投递，而 DB 任务仍停在 `running`（心跳 defer 已停），要等数分钟心跳超时的僵尸清扫才被人工重试。
- **最小修复**：把该处 `d.ID` 改为任务对象 `t` 上必定存在的 `t.DocumentID`（`t` 在函数前面已判非 nil），1 行改动恢复既有重投与补偿链路。
- **回归测试与验证**：`TestProcessGetDocumentInfraErrorRequeuesWithoutPanic` 的两个子测试通过（正常重投恢复 `queued`；Redis 同时故障时补偿把任务和文档都置 `failed`）。

#### 29. `requeueInfra` 传 `documentID=0` 补偿时只终结任务，文档永久卡 `pending` 且 Retry 永远 422
- **位置**：`internal/repo/document.go:818`（`FinishTaskIfQueued`）、`internal/testutil/doc_fake.go`（fake 同步）。
- **证据与复现**：`Process` 开头 `GetTaskByID` 返回非 `ErrNotFound` 临时错误时 `t` 为 nil，调用 `requeueInfra(ctx, taskID, 0, err, false)` 传 `documentID=0`。当 Redis 延迟入队也失败（同一机故障/网络分区时常见）进入补偿 `FinishTaskIfQueued`：基线用调用方传来的 `documentID` 执行 `UPDATE documents WHERE id = 0`（0 行受影响但不报错），任务却按条件更新成了 `failed` 并返回 `applied=true`。子代理真 PG 探针实测补偿后 `task.status=4, doc.status=1 (pending), doc.error=NULL`，排队/僵尸清扫都不再处理该文档，用户调 `Retry` 收到 `422 仅失败状态的文档可重试`，只能删除重传。红测 `TestFinishTaskIfQueuedResolvesDocumentFromTaskIT` 在 SQLite 与 PG 均稳定复现 `doc.Status` 未变为 `failed`。
- **影响**：补偿函数注释承诺“任务与文档同事务置 failed（可手动重试）”，实际把文档推进永久不可自助恢复的僵尸 `pending` 态。
- **最小修复**：`FinishTaskIfQueued` 在事务内不再信任传入的 `documentID`（实现参数改名为 `_ int64`，接口签名不变），改为用子查询按**任务行自身的 `document_id`** 锁定并更新所属文档行（`WHERE id IN (SELECT document_id FROM ingest_tasks WHERE id = ?)` 先锁文档行，再条件更新任务，再按锁定文档 ID 更新 `docUpdates`）。`FakeDocRepo.FinishTaskIfQueued` 同步按 `t.DocumentID` 更新。
- **回归测试与验证**：`TestFinishTaskIfQueuedResolvesDocumentFromTaskIT` 双端通过；既有 `document_task` 入队失败补偿集成测试（`enqueueNewTask` 等）全部通过。

#### 30. 排队超时清扫 `FailStaleQueuedTasks` 的 `NOT EXISTS` 漏判 `queued`，把仍有排队任务的文档误置 `failed`
- **位置**：`internal/repo/document.go:885`（`FailStaleQueuedTasks` 的 `NOT EXISTS` 子查询）。
- **证据与复现**：`FailStaleQueuedTasks` 先 `Pluck` 收集候选 `docIDs`（Stmt1），再更新仍满足陈旧条件的任务（Stmt2），最后按 `NOT EXISTS (it.status = running)` 把候选文档置 `failed`（Stmt3）——`NOT EXISTS` 只排除了 `running` 漏了 `queued`，而同文件 `failTasksAndDocs` 和 `FailProcessingDocs` 都正确用了 `IN (queued, running)`。若某文档任务在 Stmt1 后被 worker 取走又因失败/基础设施重排刷新 `queued_at` 变回新鲜 `queued`，Stmt2 不会更新它，但 Stmt3 看到它“非 running”就把文档置 `failed`。红测 `TestFailStaleQueuedTasksKeepsRequeuedDocIT`（PG17 触发器精确对齐语句内行间时序，非概率碰撞）稳定复现：交错后任务 A 确实为 `queued`（断言通过），但所属文档 A 被置为 `status=4 (failed)`（`Should not be: 4`）。
- **影响**：仍在排队、即将被投递执行的任务，其文档却显示“排队超时失败”（状态机自相矛盾）；用户点 Retry 又因存在 queued 活跃任务撞 409，过一会任务又自己执行改写状态。
- **最小修复**：Stmt3 的 `NOT EXISTS` 改为 `it.status IN (?, ?)` 传 `model.TaskStatusQueued, model.TaskStatusRunning`；同时在事务内更新任务前先按升序锁候选 `documents` 行（见缺陷 31 的统一锁序）。
- **回归测试与验证**：`TestFailStaleQueuedTasksKeepsRequeuedDocIT` 通过，PG 下 `-count=5` 重复全部稳定通过。

#### 31. Worker fencing 写事务与删除文档/知识库加锁顺序相反，常规并发触发 `40P01` 死锁
- **位置**：`internal/repo/document.go:632`（`lockTaskRunning`）、`:818`（`FinishTaskIfQueued`）、`:962`（`lockDocumentRowsForUpdateTx`，供 `failTasksAndDocs`/`FailStaleQueuedTasks` 调用）。
- **证据与复现**：基线 worker 写路径在事务开头 `lockTaskRunning` 先锁 `ingest_tasks` 行（`FOR UPDATE`），随后去 `UPDATE documents`、upsert `document_files`、insert `chunks`（后两者外键检查还需父表行锁）；而 `DeleteDocument` 先对 `documents` 加删除锁（`FOR UPDATE`），再由 `ON DELETE CASCADE` 触发器去删 `ingest_tasks` 等子表，形成经典的 `ingest_tasks → documents` 与 `documents → ingest_tasks` 反向锁环。PG 死锁检测器（默认 `deadlock_timeout=1s`）随机杀死其中一个事务（SQLSTATE `40P01`）。红测 `TestWorkerFencingVsDeleteNoDeadlockIT` 在**生产默认 `deadlock_timeout`（不修改全局参数）** 下做 24 轮并发 `FinishTaskIfRunning`/`UpdateDocumentIfTaskRunning` 对 `DeleteDocument`：基线出现 **12 次 `40P01` 死锁**（测试耗时 12.17s）。子代理独立探针另测 `ReplaceFileChunksIfTaskRunning` 在 30 轮中也出现 19 次死锁。
- **影响**：用户删除正在摄取的文档或知识库、或后台清理任务与 worker 提交分块/收尾并发时，API 删除大量以 HTTP 500 INTERNAL 失败，worker 事务也被回滚中止产生非预期重试。
- **最小修复**（统一全局锁序为「先 `documents` 行、后 `ingest_tasks` 行」）：
  - `lockTaskRunning`：先通过子查询 `WHERE id IN (SELECT document_id FROM ingest_tasks WHERE id = ?)` 对目标 `documents` 行加 `FOR NO KEY UPDATE`（`clause.Locking` 在 SQLite 自动忽略；与 `DELETE` 的 `FOR UPDATE` 互斥，不与后续自身 `UPDATE documents` 冲突），再锁 `ingest_tasks` 行 `FOR UPDATE` 并校验 `status=running`（逻辑与返回值完全不变）。
  - `FinishTaskIfQueued`：同样先按子查询锁 `documents` 行再更新任务和文档。
  - 清扫批量路径（`failTasksAndDocs` 与 `FailStaleQueuedTasks`）：在 `Pluck` 到候选 `docIDs` 后、执行批量 `UPDATE ingest_tasks` 前调用 `lockDocumentRowsForUpdateTx` 按 `id` 升序锁这些父表行，固定多行锁顺序。
  - 单条原子语句路径（`ClaimQueuedTask`、`TransitionTaskIfRunning`、`HeartbeatTask`）只操作 `ingest_tasks` 单表，不会在持有子表锁后再去锁父表，不会形成锁环。
- **回归测试与验证**：`TestWorkerFencingVsDeleteNoDeadlockIT` 修复后从 12.17s（12 次死锁）降到约 **0.15s（0 次死锁）**；在 PG 下加跑 `-count=5`（累计 **120 轮并发**）**0 死锁**，且任务/文档终态符合 fencing 不变量。

#### 32. 优雅停机链路多处断裂：默认 8s 硬掐断、停机 ctx 不进 handler、取消误扣业务重试、关库退出时在途 Process 仍在写
- **位置**：`internal/worker/worker.go:46`（`workerShutdownTimeout = 20s`）、`:75,85`（`Server.Run` 保存 `runCtx` 并等在途收尾）、`:107`（`handleIngest` 通过 `context.AfterFunc` 关联停机 ctx）、`internal/worker/pipeline.go`（`processWG`/`WaitInflight`、`Process` 计数、`:406` `fail` 开头识别 `ctx.Err()`）。
- **证据与复现**：
  - `NewServer` 的 `asynq.Config` 未设 `ShutdownTimeout`，asynq v0.26 默认只有 **8s**，而外层 `worker.go` 计时器写的是 **30s**，`cmd/server/main.go` 注释按“asynq Shutdown ≤30s”写了 40s 预算，形成严重错配；且 asynq 到点 `abort` 时会把消息推回 Redis `pending`、取消任务 ctx 但**不等**内层 `Process` goroutine 收尾就返回。
  - asynq `Shutdown()` 只停止取新任务并等 handler 自然完成，**不会立即取消 handler 的任务 ctx**，因此停机信号不能传导到正在执行的长 `fetch`/`embed`。
  - 停机导致 `ctx` 取消时，`embedAndStore` 报错走 `p.fail` 按普通业务失败处理，会递增 `retries` 消耗业务重试配额（甚至把剩余最后一次配额的任务直接置 `failed`）。
  - 子进程真实 `SIGTERM` E2E 探针（同一自包含测试文件，分别跑在 `git archive origin/dev` 干净副本与修复分支上，真 PG + 真 Redis + 健康 worker B 并存）：
    - **基线红灯**（`red-shutdown-e2e-baseline.log`）：子进程收到 SIGTERM 后 **9.13s** 才退出（`RunReturnedAfterMs: 9440`），退出时 `TaskStatusAtExit:2 (running)`、`DocStatusAtExit:2 (processing)`、`EmbedStillActive:1`（还有任务在跑）；asynq 推回的队列消息随后被健康 worker B 领走，B 读到 PG 任务还是 `running` 直接 `return nil` 把消息当成功 ACK 删除，此后队列计数归零而 PG 任务永远卡在 `running`，35s 内也未被执行到成功（`expected TaskStatusSuccess` 失败）。
    - **修复后绿灯**（`green-shutdown-e2e-fixed.log`）：仅 `ShutdownTimeout` 调整但未关联 ctx 时，子进程仍等满 15s 自然跑完 Embed；加入 `handleIngest` 停机 ctx 即时取消后，子进程在 **555ms** 内干净退出，`EmbedStillActive=0`、退出时任务已恢复 `TaskStatusAtExit:1 (queued)`，存活 worker B 随后接手并在约 **22s** 内把任务执行到 `TaskStatusSuccess` 且文档 `DocStatusReady`。
  - 单测红测 `TestProcessContextCanceledRequeuesWithoutRetryPenalty`：Embed 中触发 `cancel()` 返回取消错误，基线 `Process` 走 `fail` 把任务 `retries` 从 2 扣到 3（红测断言 `Retries==2` 失败）。
- **影响**：滚动发布/缩容等日常停机操作会硬掐断正常进行中的长摄取任务并丢失队列消息，使健康文档卡死在 `running/processing` 长达 5～7 分钟直至被僵尸清扫误判为“服务重启导致中断”而失败，必须人工 Retry；若关闭周期清扫则永久卡死。
- **最小修复**（四处协同的小改动，无架构重写）：
  1. `asynq.Config` 显式设置 `ShutdownTimeout: 20s`（`workerShutdownTimeout` 常量），给正常任务足够优雅完成窗口，且远小于外层 30s 和 `main.go` 的 40s 总预算。
  2. `Server` 保存 `Run` 的停机 `runCtx`，`handleIngest` 用 `context.WithCancel(taskCtx)` + `context.AfterFunc(s.runCtx, cancel)` 把停机取消即时传导到在途任务 ctx（`defer stop()` 注销回调，不泄漏 goroutine）。
  3. `Pipeline.fail` 最开头判断 `if ctx.Err() != nil`：停机/asynq 超时取消不是业务失败，直接 `requeueInfra(context.WithoutCancel(ctx), t.ID, t.DocumentID, cause, true)` 恢复 `queued` 并延迟重投，不扣 `retries`、不置文档 `failed`（`requeueInfra` 同时把 `error` 清 NULL）。
  4. `Pipeline` 用 `sync.WaitGroup` 跟踪在途 `Process` 并导出 `WaitInflight()`；`Server.Run` 停机时在 `s.srv.Shutdown()` 后接着调用 `s.pipeline.WaitInflight()` 再关闭完成信号，保留外层 30s 兜底计时器，确保上层关闭 DB/queue 连接或 `os.Exit` 时 `Process` 一定已退出。
- **回归测试与验证**：单测 `TestProcessContextCanceledRequeuesWithoutRetryPenalty`、`TestHandleIngestPropagatesServerShutdownToTaskCtx`（内部包验证停机 ctx 传播使 handler 及时 requeue 返回）、`TestPipelineWaitInflight`（验证 `Process` 未结束时 `WaitInflight` 不返回、结束后正常返回）全部通过；真实 SIGTERM E2E 在修复分支通过。

---

## 4. 提交映射（`git log --reverse origin/dev..HEAD`）

共 14 个提交，逐提交红绿测试均可追溯（`deliverables/patches/` 下有按顺序编号的 14 个 `git am` 格式 patch）：

| # | 提交短哈希 | 说明 | 类型 |
| --- | --- | --- | --- |
| 1 | `d6a14ce` | test(search): 复现 rerank top_n 未返回项 0 分混入及非法索引未降级 | 红灯测试 |
| 2 | `38b0ef2` | fix(search): rerank top_n 截断剔除未返回候选并拒绝非法索引响应 | 修复 |
| 3 | `518a720` | test(worker): 复现任务领取后读文档临时故障 nil 解引用 panic | 红灯测试 |
| 4 | `0d9da49` | test(worker,repo): 复现摄取补偿、文件 upsert、清扫与锁序及停机取消缺陷 | 红灯测试 |
| 5 | `14333b3` | fix(worker): 修复摄取补偿错配、nil 解引用、upsert 漏清 NULL、清扫误杀与锁序死锁及停机丢任务 | 修复 |
| 6 | `3cb83ad` | test(auth,token,oidc): 复现并发改密/重置竞态、登录锁计数丢失、配额超限、AUTH_007 等缺陷 | 红灯测试 |
| 7 | `c6a5856` | fix(auth,token,oidc): 修复改密/重置 CAS 竞态、登录锁并发丢计数、JWT 旧角色、Token 配额与过期、OIDC sub 校验、AUTH_007 与本地 auth_source 默认值 | 修复 |
| 8 | `c9c6d85` | test(search,sse,url,migrate): 复现模糊支运算符、关键词方言、改写吞错、续写引用/空白、error 租约时序、截断标记、FK 竞态、SQL 泄露、DNS/编码、迁移锁超时与 0006 清洗缺陷 | 红灯测试 |
| 9 | `e7998b2` | fix(url,worker): DNS 解析失败归为可重试可达性错误并区分 ErrBlocked，网页/文件文本归一 UTF-8 与段落分隔，SQLSTATE 22/54000 免重试且失败摘要不泄 SQL | 修复 |
| 10 | `06a367e` | fix(search,rewrite): 模糊支改用 word_similarity 显式阈值修复词形漏召回，SQLite 关键词腿与 PG 对齐不按模型过滤，改写流 Err 不缓存并去重超时指标 | 修复 |
| 11 | `0d43e80` | fix(migrate,creds): 迁移事务设置 15s lock_timeout 与禁 CONCURRENTLY 静态门禁，新增 0006 清洗 source_url/回填 auth_source 并在出口脱敏 URL 凭据（贪婪去到最后 @） | 修复 |
| 12 | `f152ce6` | fix(sse,mcp,chat): 续写稳定资料表绑定旧引用并保留前导空白，失败 error 帧前释放占位，落库错误不回显 SQL，length 截断标记 interrupted 可续写，模型条目删除 FK 竞态降级与 MCP source_index 编号对齐 | 修复 |
| 13 | `a14976d` | test(chat): 复现同会话并发新 Ask 无互斥导致提问与回答交错落库 | 红灯测试 |
| 14 | `9e4765f` | fix(chat): 同会话未完成新 Ask 进程内互斥拒绝，防止轮次交错导致 Regenerate 错配提问 | 修复 |

- 新增顶层回归测试函数 `git diff origin/dev..HEAD -- '*_test.go' | grep -c '^+func Test'` 实测为 **50** 个（另有子测试与对既有测试夹具/断言的契约对齐），其中包含多个 `-tags=integration` 在 SQLite 与 PG17 双端运行的集成测试。
- 全仓改动统计：`80 files changed`（`git diff --stat origin/dev..HEAD`），`web/**` 0 文件。

---

## 5. 已排查并确认无缺陷或明确不动的项（防止误报说明）

1. **三项已签署接受风险**：未实现服务端登出黑名单、API Token 不随密码重置吊销、双管理员互管——按用户要求完全未触碰。
2. **已修复的 XFF/可信代理问题**：`internal/handler/router.go` 已 `SetTrustedProxies`（空配置不信任代理），代理配置覆盖 `X-Forwarded-For`，既有 `TestClientIPTrustedProxies`/`TestPublicRateLimitIgnoresForgedForwardedFor` 通过，未重复改动。
3. **SSRF / URL 抓取主防线（核查无绕过）**：`netguard.Transport()` 显式 `Proxy = nil` 不走环境代理；`DialContext` 每次解析对全部 IP 判 `Blocked` 并直接连接已校验 IP 防 DNS rebinding；链路本地/云元数据 `169.254.169.254` 在 `alwaysBlocked` 中无放行口子；重定向 `CheckRedirect` 逐跳检查且底层仍走同一受控 Transport；Git SSH 解析固定 IP、强制 `known_hosts` 且忽略 `ssh_config` 改写；压缩响应体 `LimitReader` 对**解压后**字节封顶 10MB（防 gzip 炸弹）；Git/本地上传目录只读 `d.Type().IsRegular()` 跳过符号链接（有既有测试佐证）。
4. **迁移 checksum 与历史基线升级链（实证无缺陷）**：`legacyBaselineChecksums`（`5b92a1e`、`48b776d`、`0fdfa65`）SHA-256 与真实历史文件一致；在 PG17 实测两代旧基线无论走白名单 checksum 还是 `MIGRATIONS_TRUST_UNCHECKSUMMED=true` 升级后，**362 个非内部 schema 对象（列、索引、约束、触发器）与全新库安装零差异**。并发 8 路独立 `Migrate` 在同一空库上 8 路全部成功、`applied_migrations` 无重复。`schema.up.sql` 叠加 `0001`～`0005` 与 SQLite 测试 schema 在表、列、非空、外键（含 `ON DELETE/UPDATE` 动作）上完全一致。
5. **MCP 鉴权与 `read` scope**：`MCPAuth` 不写 `CtxUserID` 是刻意设计——MCP 工具携带调用方原始 Bearer token 回环调用 REST `/api/v1`，走完整 `Auth`/`RequireTokenWrite`/用户禁用状态/KB 权限链。子代理实测 `read` token 在 REST 写接口与 MCP `ask` 写操作均被 `TOK_003` 拦截，禁用用户 API Token 调 MCP 工具时回环 REST 返回 `AUTH_003`；因此未把 `MCPAuth` 外层未写 `CtxUserID` 当成缺陷修改。
6. **生成 fencing 与代际版本骨架**：`ClaimMessageForGeneration`/`HeartbeatGeneration`/`ReleaseGeneration`/`SaveGeneratedMessage` 的 `gen_version` 守卫、迟到写入拒绝、`WithoutCancel` 加 `persistTimeout` 落库事务原子性均实测正常；问题仅在“终态 error 帧先于释放发出”（已修 D-17）和落库异常路径（已修 D-18/D-19）。
7. **明确的既有设计/产品口径未改**：
   - 第 5 次密码错误写锁但返回 `AUTH_001`、第 6 次才返回 `AUTH_002`（既有测试与 PRD 文案口径如此，未改）。
   - 第二次引用编号越界仍落库并发 `done`（`docs/iteration/d2-sse-citation-current-state.md` §4 明确留给产品签署方案 A/B，未动；本次只修不属于该 A/B 决策项的 Continue 旧引用错绑/清空和空白粘连）。
   - 流式 LLM 无固定总墙钟超时 + 15s ping 保活（代码注释明确声明的设计取舍，未改）。
   - `golang-migrate` 时代的 `schema_migrations` 老库（`8f88ebf`～`a385bd8` 前）在 `database.go` 顶部注释已明确声明不在自动升级兼容范围（会报 42P07 拒绝启动），未越界添加桥接逻辑。
   - 各 service 统一用 `len(name)` 字节长度校验字段长度上限（项目普遍约定，不单改某一处制造不一致）。

---

## 6. 残留风险与未在本轮修改的边界（如实报告）

以下问题在审阅/探针中有观察到，但因涉及架构/产品语义/超范围或存量数据升级风险，遵循“最小修复、不重写架构、不扩大范围”要求未在本轮修改：

1. **同会话新 Ask 互斥是进程内互斥**：本轮在 `ChatService` 用非阻塞锁阻止同一进程内的并发新 Ask，覆盖默认单 API 容器及单二进制部署；若 API 横向扩为多副本且无会话亲和，跨实例同时向同一会话发新 Ask 仍可能产生 `U1,U2,A2,A1` 行序交错（彻底方案需在同事务预占 assistant 占位行或数据库级会话租约，改动面较大）。
2. **OIDC 一次性兑换 code 存于单进程内存 map**：`internal/oidc/oidc.go` 的 `OneTimeCodes` 不支持跨 API 实例消费。单实例部署正常；多 API 副本无 LB 会话亲和时 callback 落 A、token 兑换落 B 会失败（需外置到 Redis/PG 共享存储，属新基础设施引入，未在本轮改）。
3. **超长文件路径（>1000 字符或复合 btree >2704 字节）仍会失败，但已不再白重试和泄露 SQL**：本轮通过 SQLSTATE 22/54000 非重试和摘要脱敏消除了 4 次重复抓取向量与 SQL 原文泄露；未做路径截断入库，是因为截断后 `document_files.path` 与磁盘原路径不一致会导致 `PreviewFile` 找不到原文件，且需处理 `UNIQUE(document_id, path)` 碰撞或改表结构，属于需单独设计的路径映射改造。
4. **`AdminUsersHandler.Patch` 多字段部分提交**：同时传 `status` 和 `is_admin` 时 handler 依次调用两个独立事务的 `SetStatus` 与 `SetAdmin`，若第二步失败，第一步已提交但接口返回 422（本次已修好 `SetAdmin` 对已禁用用户的误拦，合并单事务更新留待专项）。
5. **超出核心范围或带存量升级风险的管理/并发项（供后续排期参考）**：
   - `knowledge_bases.name` 只有先查后写无 DB 唯一约束，并发创建/改名可产生同名知识库（`KB_001` 预查可被并发绕过）；直接加唯一索引可能卡已有重名数据的存量库启动升级，需先决策清重方案。
   - 用户组 `Create`/`AddMember`/`Grant` 并发撞唯一约束时未把 PG `23505` 映射成既有 409 业务码，会返回 500（组管理域）。
   - `ModelCfgRepo.SetDefaultEntry` 在 READ COMMITTED 下并发切换默认条目存在 `23505` 部分唯一索引冲突导致 500 的窗口（探针实测约 113/300），以及 `CreateEntry(isDefault=true)` 非原子可能留孤儿条目（模型配置管理域，未混入本轮核心 7 域改动）。
   - 个人资料邮箱改绑验证码次数校验非原子（`profile` 域，受 10 分钟有效期和限流约束）。
6. **大表外键级联列缺子表前导索引**：如 `chunks.file_id`（`ON DELETE CASCADE`）、`messages.model_entry_id`（`ON DELETE SET NULL`）、`conversations.kb_id` 等无左前缀索引，大表上批量删文件/删模型条目会触发 RI 触发器全表扫（探针在 10 万行 `chunks` 上实测 `Seq Scan`）。未用普通 `CREATE INDEX` 放进自研迁移事务里冒险锁大表（runner 不支持 `CONCURRENTLY`，CIC 现已加静态门禁拦截）。
7. **迁移 `lock_timeout` 行为依赖编排重启**：新增 15s `lock_timeout` 后，若 15 秒内拿不到锁，迁移进程快速失败退出（已回滚无脏状态），依赖 K8s/compose 重启策略稍后自动重试；长时间锁冲突场景需运维关注重启告警。

---

## 7. 交付物清单与使用方法

交付物均位于 `/workspace/woodpecker-zwysbt3s/deliverables/`，**未提交进分支**（保证 `origin/dev..HEAD` 的分支历史和 patch 干净）：

| 文件 | 内容 | 校验/用途 |
| --- | --- | --- |
| `defect-scan-report.md` | 本报告 | 阅读审阅 |
| `backend-defect-scan.patch` | `git diff origin/dev..HEAD` 单文件合并补丁（二进制安全文本 diff，含新文件） | 直接在 `origin/dev` 基线上 `git apply`（已在干净 `origin/dev` 解包目录实测 `git apply --check` 与 `git apply` 成功） |
| `patches/0001-...patch` ～ `0014-...patch` | `git format-patch origin/dev..HEAD` 生成的 14 个按序补丁，完整保留“红测先行、最小修复随后”的提交边界与 commit message | 在基于 `origin/dev` 的分支上执行 `git am patches/*.patch` 按原顺序重放 |
| `backend-defect-scan.bundle` | `git bundle create` 包含 `HEAD`、`refs/heads/fix/backend-defect-scan-2026-12-26`、`refs/remotes/origin/dev` 三个 ref 的**完整历史（非 thin）bundle** | 已实测 `git bundle verify` 通过、无需外部前提提交，`git clone <bundle>` 后 checkout 分支得到精确 HEAD `9e4765f...` |
| `SHA256SUMS` | 上述全部文件的 SHA-256 清单 | `cd deliverables && sha256sum -c SHA256SUMS` |

### 使用方式示例

```bash
# 方式 A：直接 apply 合并 patch（不产生新提交，自行审阅提交）
git clone https://github.com/Rick-C173/woodpecker.git wp-review
cd wp-review
git checkout -b review-scan 96c7debb6dc2146f921a56b3a2b3568f3e49aacd
git apply --check /path/to/backend-defect-scan.patch
git apply /path/to/backend-defect-scan.patch

# 方式 B：重放保留红→绿过程的逐提交 patch
git checkout -b review-scan-am 96c7debb6dc2146f921a56b3a2b3568f3e49aacd
git am /path/to/patches/*.patch

# 方式 C：直接解 bundle（自足，不依赖远端对象）
git clone /path/to/backend-defect-scan.bundle wp-bundle
cd wp-bundle
git checkout fix/backend-defect-scan-2026-12-26
git rev-parse HEAD   # 应为 9e4765ff0f650a1d637f8de3b1f5be5c2b8152ec
```

### 复跑验证命令参考

```bash
go build ./... && go vet ./...
golangci-lint run --timeout=10m   # CI 固定版本 v2.15.0
go test -count=1 ./...
go test -tags=integration -p 1 -count=1 ./...   # 默认 SQLite 测试库
TEST_DSN='postgres://woodpecker:woodpecker@127.0.0.1:5432/woodpecker_test?sslmode=disable' \
  go test -tags=integration -p 1 -count=1 ./...  # 需预装 vector、pg_trgm 扩展的 PG17 测试库
CGO_ENABLED=1 go test -race -count=1 ./internal/service ./internal/worker ./internal/middleware ./internal/mcpserver
```
