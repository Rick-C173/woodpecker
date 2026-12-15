# Woodpecker 仓库概览报告

> 分析对象：`Rick-C173/woodpecker`（main 分支快照，HEAD `24ba3a0`）
> 结论基于源码实读 + 实机验证：`go build ./...` 通过；`go test ./internal/{config,crypto,httpx,rag,jwt}` 全绿。
> 同步状态：`git fetch` 后工作区与 `origin/main`（默认分支）完全一致，无需同步；上游 `dev` 分支另有
> 199 个提交未合入 main，本次仍以 main 为基线（详见第 7 节的修复状态）。

---

## 1. 项目定位

AI 驱动的代码/技术文档知识库（RAG）：把 Git 仓库、上传文件、网页 URL 摄取为可检索知识资产，通过
「pgvector 向量 + pg_trgm 关键词 → RRF 融合 → rerank 精排」召回，再经 SSE 流式问答输出带 `[n]`
引用标注的回答。单二进制可同时跑 API + Worker，也可分离部署；另附 MCP Server 供 IDE Agent 接入。

规模：Go 264 文件 / 56.4k 行（业务 37.4k，测试 19.1k，占比约 34%）；前端 138 文件 / 30.6k 行。

## 2. 目录结构与核心模块

```
cmd/server/        主入口（--mode=api|worker|all，Windows 服务模式 --svc）
cmd/mcp-server/    MCP stdio 入口（独立进程）
cmd/adminctl/      运维小工具（账号/重置类）
cmd/mock-llm/      E2E 用 OpenAI 兼容 mock 服务
internal/config/   环境配置（.env + .env.{APP_ENV}，含 Validate 启动期安全校验）
internal/handler/  HTTP 层（Gin + swaggo 注解；router.go 装配 / router_routes.go 按域注册）
internal/service/  业务层（auth/kb/document/chat/search/modelcfg/invite/oidc/profile…）
internal/repo/     存储层（GORM + 手写检索/摄取 SQL；document.go 含 fencing 写入）
internal/worker/   摄取流水线（asynq，心跳 + 僵尸回收 + 自动同步）
internal/llm/      OpenAI 兼容 Provider（chat 流式 / embeddings / rerank + 连通性测试）
internal/rag/      拉取（Git/URL/本地目录）与切块（MD 标题 / 代码函数边界 / 递归字符）
internal/mcpserver/ MCP 工具层（list_kbs/search/ask/get_document，stdio + Streamable HTTP）
internal/middleware/ 鉴权、限流、CORS、KB 权限、功能开关、IP 白名单、指标
internal/{crypto,jwt,netguard,cache,blobstore,mail,oidc,metrics,httpx,domain}/ 基础件
migrations/        自研迁移：schema.up.sql 基线 + seed/*.sql（手动执行）
web/               React 19 + Vite 前端（pages/components/hooks/lib/stores + Playwright e2e）
deploy/, scripts/  compose 监控栈、裸机/Windows 安装脚本、Apifox 同步、内嵌前端拷贝
docs/docs.go       swag 生成物（OpenAPI 事实源，入库受契约门禁保护）
tools/cgo-smoke/   独立小模块，冒烟 tree-sitter cgo 依赖（主模块未使用）
```

分层为严格的 `main（组合根）→ handler → service → repo`，各层以接口（`DocStore`、`SearchStore`、
`Embedder` 等）解耦，`main.go` 里集中 `SetXxx` 注入，便于测试替身（`internal/testutil` 提供 976+863 行 fake）。

## 3. 技术栈与主要依赖

**后端**：Go 1.27 · Gin 1.12 · GORM 1.31（pgx 驱动）· asynq 0.26 · PostgreSQL 17 + pgvector + pg_trgm ·
Redis（队列 / 默认模型配置缓存 / 分布式限流）· JWT（golang-jwt v5）· AES-256-GCM（模型凭证、SMTP 密码）·
go-git v5（纯 Go 拉仓库）· goquery（网页抓取）· go-enry（语言检测）· minio-go（可选 S3 暂存）·
modelcontextprotocol/go-sdk（MCP）· prometheus client · swaggo（OpenAPI）。

直接依赖 26 个、间接约 100 个；无 cgo（`CGO_ENABLED=0` 静态二进制）。

**前端**：React 19 + TypeScript 5.8 + Vite 6 · React Router 7 · TanStack Query 5 · zustand ·
Radix/shadcn + Tailwind 4 · react-markdown + shiki · openapi-typescript/openapi-fetch（契约生成客户端）·
zod + react-hook-form · Vitest + Testing Library · Playwright。

## 4. 构建 / 运行 / 测试

```bash
cp .env.example .env && make run          # = go run ./cmd/server --mode=all
make api / make worker                    # 单跑 API / Worker
make build                                # 仅后端 → bin/
make build-all                            # 前端构建 → 拷贝 internal/web/dist → 内嵌单二进制
make test / make integration / make cover # 单测 / 集成（默认临时 SQLite）/ 覆盖率
make lint / fmt / vet                     # golangci-lint v2（24 个 linter）
make api-docs / api-check                 # swag 生成 + 契约漂移门禁
make seed-dev / seed-prod                 # 种子数据（幂等）
make docker-up / monitoring-up            # 生产编排 / Prometheus+Grafana
```

必需运行时：PostgreSQL（需 vector、pg_trgm 扩展）、Redis。生产强校验：`APP_ENV=production` 下
缺 `JWT_SECRET`/`ENCRYPTION_KEY` 或密钥过短直接拒绝启动（`config.Validate`）。

CI（`.github/workflows/`）：`ci.yml` = lint + build/vet/test + swag 漂移校验 + SQLite 集成测试 +
cgo-smoke + 前端 typecheck/lint/单测/构建/契约漂移；`e2e.yml` = 真 PG+Redis+Redis 队列 + mock LLM +
种子脚本 + Playwright（PR 跑 `@core`，nightly 全量）。

## 5. 关键入口与调用链

**启动**：`cmd/server/main.go:main` → `config.Load()` → `cfg.Validate()` → `run(mode)` →
goroutine `worker.Run`（worker/all）/ `runAPI`（api/all）。
`runAPI` 内完成：`database.Open` → `database.Migrate`（自研 runner，advisory lock + `applied_migrations`
抢锁，幂等）→ 逐层构造 repo/service/handler → `handler.NewRouter(Deps{…})` → `http.Server`（ReadHeader/Idle
超时、Read/WriteTimeout 恒 0 以兼容大上传与 SSE）→ `ctx.Done()` 优雅关闭。

**路由**（164 条，全部挂在 `/api/v1`，根路径交给 `NoRoute` 内嵌 SPA）：
公开端点（登录/注册/引导/邀请/OIDC/健康探针，IP 限流）→ `Auth`（JWT 或 `wpk_` Token 双凭证）→
全局限流 → `RequireTokenWrite` → `RequirePasswordChanged` → KB 域 `KBAccess`/`RequireKBEditor`/
`RequireKBOwner` → 业务 handler。

**问答链**：`POST /api/v1/conversations/{c}/messages` → `ChatHandler.Ask` →
`ChatService.AskWithModel`（`canAccess` 校验库成员 + 会话归属，先落 user 消息）→ `askCore`（goroutine 推进）：
`SearchService.SearchTopN` → `searchAll`（可选查询改写 → embedding → `repo.HybridSearch`（向量 HNSW
+ trigram 两路候选 → RRF k=60）→ `tryRerank` 降级）→ `prompt.go` 组 system/prompt（token 预算裁剪）→
`llm.ChatStream`（SSE delta，越界引用重试一次）→ `citationsOf` → 落库（脱离取消信号的 `persistCtx`）→
`writeSSE`（delta* → citations? → done，15s ping）。

**摄取链**：`POST /api/v1/kbs/{kb}/documents/{upload|git|url}` → `DocumentService` 建 document +
ingest_task(queued) → asynq 入队 `wp:ingest` → `worker.Pipeline.Process`：parse（`rag.FetchGit/FetchURL/
FetchLocal`）→ chunk（`rag.Chunk`）→ embed（批量）→ `Replace*ChunksIfTaskRunning`（fencing：事务内校验
任务仍 running）→ `FinishTaskIfRunning`（任务与文档终态同事务）→ 站内通知。失败按 30s/2m/10m 三段重试，
心跳 + 周期 sweeper 回收僵尸任务。

**前端**：`main.tsx` → `router.tsx`（路由守卫按 `localStorage` 登录态与角色）→ 页面用 TanStack Query
调 `src/api/client.ts`（openapi-fetch 注入 Bearer，401→清 token 登出，AUTH_007→跳改密）；SSE 单独走
`src/lib/sse.ts`（fetch + ReadableStream，45s 无事件超时，断连不自动重连）。

## 6. 代码风格与项目约定

- **语言**：全仓中文注释，写「为什么」而非「做什么」，并显式标注决策来源（`PRD FR-07`、`审计 P1-16`、
  `验收回归 8-1`、`审查 #1/#5`），可读性很强，是该项目最大亮点。
- **格式化**：gofmt/goimports（Tab）；`.editorconfig` 统一缩进与换行；前端 Prettier + ESLint。
- **lint**：golangci-lint v2，`default: none` + 24 个显式 linter（errcheck/staticcheck/revive/errorlint/
  sloglint/gocritic/testifylint…），测试目录与 testutil 有定向豁免，`max-issues-per-linter: 0` 不折叠问题。
- **API 约定**：成功直接返回数据或 `{items,total,page,page_size}`，失败 `{code,message,request_id}`；
  错误码集中在 `internal/httpx/errcode.go`，状态码由码表决定；所有路径含 `/api/v1` 前缀（有守卫测试
  `api_prefix_test.go` + `api_boundary_test.go`）。
- **可观测性**：slog 结构化日志（key-value 风格由 sloglint 强制）、`request_id` 贯穿、Prometheus
  指标含分阶段耗时与 asynq 队列深度、`/healthz`（存活）与 `/readyz`（依赖探测）分离。
- **安全基线**：token_version 使改密/权限变更即时失效、首登强制改密中间件、AES-GCM 存模型凭证、
  `netguard` 防 SSRF（保存时 DNS 校验 + 拨号期 IP 复核防 rebinding）、审计日志、管理员越权访问留痕。
- **测试**：表驱动 + testify + fake 仓储；集成测试打 `integration` tag；契约漂移（swag / openapi.json /
  schema.d.ts）纳入 CI；query/fencing/sweeper 等易错点都有专门回归用例。

## 7. 风险点与待改进项

按严重度排序，均已在源码中定位到证据。✅ = 本轮已修复（含回归测试），⬜ = 未修复并说明原因。

### 严重（第二轮补检新增，本轮已修复）

0. ✅ **URL 摄取没有 SSRF 防护，普通编辑就能读内网。** `internal/rag/fetch.go:325` 的 `FetchURL`
   只用 `http.DefaultClient` 抓 `http(s)` 目标，没有任何内网/回环/链路本地校验，也不限制重定向，
   而 URL 文档由知识库编辑（非管理员）创建、抓回正文会入库并可被检索/问答读出。
   因此填 `http://169.254.169.254/latest/meta-data/`（云元数据，可拿实例凭证）、
   `http://redis:6379/`、`http://127.0.0.1:8080/api/v1/...`（自身接口）都能成功。
   `netguard` 此前只覆盖管理员配置的模型 Base URL（`llm/openai.go`、`service/modelcfg.go`），
   普通用户的 URL 摄取是缺口。
   修复：抽出 `netguard.DialPublicContext`（拨号期解析并拒绝受限 IP，同时挡住 DNS rebinding 与
   「302 到内网」），`rag.FetchURL` 改用它并把重定向限制为 5 跳、只允许 http(s)；
   `llm/openai.go` 复用同一实现，避免两份拨号逻辑漂移；回归测试见 `internal/rag/fetch_ssrf_test.go`。

### 高

1. ✅ **未设置可信代理，按 IP 的限流可被伪造成本极低。** `middleware.IPKey` 用 `c.ClientIP()`
   （`internal/middleware/ratelimit.go:110`），全仓无 `SetTrustedProxies` 调用；Gin 默认
   `trustedProxies = 0.0.0.0/0`（gin@v1.12.0/gin.go:225），任意客户端伪造 `X-Forwarded-For`
   即可绕过登录/注册的 60 req/min IP 限流（爆破防护）并污染审计 IP。
   （更正：`/metrics` 的 `IPAllowlist` 用的是 `c.RemoteIP()`，本就不采信转发头，不受此问题影响。）
   修复：新增 `TRUSTED_PROXIES`（缺省空 = 不信任任何代理）+ 启动期校验 + `applyTrustedProxies`；
   nginx 模板改为覆盖而非追加 `X-Forwarded-For`；回归测试见 `internal/handler/trusted_proxy_test.go`。
2. ✅ **首启引导文档与代码冲突，新用户会按 README 卡住。** README 与 `docker-compose.yml` 都写
   「注册首个账号自动成为管理员」，但 `cmd/server/main.go:215` 调用了 `SetAllowFirstUserAdmin(false)`，
   `service/auth.go:196-199` 在零用户时直接返回 `AUTH_005`（除非 `BOOTSTRAP_MODE=env` 配了账号或
   `web`+token）；README 里的 `root/password8` 也与 `seed_dev.sql`（密码 `root`）不符。
   修复：README 重写「首次登录与管理员初始化」（三种 `BOOTSTRAP_MODE` + 真实示例账号）、
   `.env.example` 补齐 `BOOTSTRAP_*`（否则 `cp .env.example .env` 后空库无任何建号途径）、compose 头注释同步。
3. ⬜ **设计文档不在仓库内，注释大量悬空引用。** 代码/文档中 100+ 处引用 `md/API设计.md`、`md/数据库设计.md`、
   `md/调参笔记.md`、`md/核心架构与痛点.md`、`md/运行手册.md` 等，但 `md/` 被 `.gitignore` 忽略且
   工作区中不存在（注释称「由自身 git 仓库管理，不推远程」）。外部读者无法追溯错误码表、检索阈值、
   fencing 设计等关键决策依据。**未修复**：这批文档在另一处版本控制中，重建等于编造，需作者决定是否公开。
4. ✅ **CORS 默认全放行。** `CORS_ORIGINS` 缺省 `*` 且 `middleware/cors.go` 在 `*` 时回显任意 Origin，
   叠加前端 token 存 `localStorage`（`web/src/lib/auth.ts:2`），生产沿用默认值即等于允许任意站点跨域读接口。
   修复：生产缺省改为「不放行跨域」（同源 SPA/反代无需 CORS），开发仍 `*`；生产显式配 `*` 时启动告警；
   生产模板 `.env.production.example` 改为注释显式 origin 示例。
   （JWT 存 localStorage 属架构选择，改为 HttpOnly Cookie 涉及前后端契约，本轮未动。）

### 中

5. ⬜ **生产 PostgreSQL 语义在单测中不覆盖。** 集成测试默认临时 SQLite（`internal/testdb/open.go:28`，
   注释明确「CI 不再注入」），核心检索 SQL（HNSW 阈值、`pg_trgm`、RRF）、部分唯一索引等只在 e2e
   （真 PG + Playwright）或手工 `TEST_DSN` 下跑到；schema 有两份事实源（`migrations/schema.up.sql` 与
   `internal/testdb/schema_sqlite.sql`）。**部分更正**：`schema_parity_test.go` 已校验「表 + 列」，
   未校验的是索引/约束。**未修复**：给 CI 加 PG service 需要重跑整套集成用例并修历史漂移，属独立任务。
6. ✅ **多副本 Worker 与 `WORKER_ID` 冲突。** compose 用 `WORKER_REPLICAS` 配 `WORKER_ID: ${WORKER_ID:-worker-1}`，
   多副本会拿到同一 ID（正是 `.env.example` 警告的互杀场景）；非 swarm 的 compose 也不支持 `deploy.replicas`。
   修复：`WORKER_ID` 缺省留空（回落容器主机名，副本间唯一）、`deploy.replicas` 处补注扩容方式与限制。
7. ⬜ **限流在 Redis 故障时 fail-open**（`middleware/ratelimit_redis.go:7`），且 `RATE_LIMIT_BACKEND`
   默认 memory——多副本未显式切换时按单实例计数。**未修复**：属于可用性与精度的既有取舍，改动需产品决定。
8. ✅ **响应契约描述自相矛盾。** `cmd/server/main.go:6` 的 swagger 描述写「统一信封 `{code,message,data,request_id}`」，
   实际成功响应是裸对象/分页信封（`internal/httpx/response.go:11-23`），前端与 Apifox 都以此为准。
   修复：改为准确描述并重新生成 `docs/docs.go`（契约门禁仍为 0 漂移）。
9. ✅ **CI 不可完全复现。** golangci-lint 用 `version: latest`（`ci.yml:17`），新规则会让既有代码凭空变红。
   修复：固定 `v2.15.0`（与 `.golangci.yml` 头部注释一致，本地已用该版本跑通 `0 issues`）。
   `go 1.27` 与 `docs/docs.go` 入库属既定选型，未动。

### 低（代码卫生）

10. ⬜ `internal/service/modelcfg.go` 1129 行、`internal/repo/document.go` 748 行、`internal/handler/modelcfg.go`
    655 行；modelcfg 混合服务/条目/用户模型/库级 rerank/库级 embedding 五类职责，最需要按 topic 再拆。
    **未修复**：拆分纯结构性、风险与收益不匹配，建议单独提 PR。
11. ⬜ `httpx/errcode.go:21,29-31` 用 `"AUTH_0" + "7"` 拼接「绕开工具链改写」。**未修复**：作者注释表明是
    对既有工具链的经验性规避，直接改字面量可能被工具再次改写，需先确认工具行为。
12. ✅ 依赖与配置残留：`cn` 包无人引用（`lib/utils.ts` 已用 clsx+tailwind-merge）——已从 `package.json`
    与 lock 移除（`npm ci --dry-run` 通过）；`web/package-lock.json` 被 `.gitignore` 忽略却又入库——
    已删除该忽略行（`npm ci`/Dockerfile 都依赖 lock）。
13. ⬜ `internal/probe/`、`internal/qa_probe/` 是纯测试包（仅 `_test.go`），与 `internal/testutil`、
    `internal/eval` 定位重叠，可合并。**未修复**：仅目录整理，无功能影响。
14. ⬜ Git 历史只有一个 squash 合并提交，无法做增量 review 或追溯「哪次改动引入的」。
    **未修复**：历史无法回填，建议后续保留可追溯的分支提交。

### 值得肯定

摄取状态机的 fencing/CAS 设计（`Replace*IfTaskRunning`、`FinishTaskIfRunning`、`TransitionTaskIfRunning`）、
心跳 + 周期 sweeper + 启动恢复三层僵尸回收、SSE 落库脱离取消信号（`context.WithoutCancel`）、
RRF/rerank 失败显式降级并可观测、单一事实源的领域常量、以及把「契约漂移/路由前缀」做成 CI 门禁，
都是超出一般项目水准的工程实践。

## 8. 本轮修复清单（可核对）

| # | 文件 | 改动 |
|---|------|------|
| 1 | `internal/config/config.go`、`internal/handler/router.go` | 新增 `TRUSTED_PROXIES`、启动期校验、`applyTrustedProxies`（缺省不信任任何代理） |
| 2 | `internal/handler/trusted_proxy_test.go`（新增） | 伪造 XFF 被忽略 / 可信反代被采信 / 清单解析 |
| 3 | `internal/config/config_test.go` | 可信代理校验、生产 CORS 与指标默认值收敛 |
| 4 | `internal/config/config.go` | 生产缺省：`CORS_ORIGINS` 空、`METRICS_ALLOW_CIDRS=127.0.0.1/32,::1/128`；生产 `CORS=*` 告警 |
| 5 | `README.md`、`.env.example`、`docker-compose.yml`、`deploy/.env.production.example` | 首启引导文档与代码对齐（`BOOTSTRAP_MODE`）、补充 `BOOTSTRAP_*`、可信代理与多副本说明 |
| 6 | `web/nginx.conf`、`scripts/deploy/nginx/woodpecker.conf.template` | `X-Forwarded-For` 改为覆盖（`$remote_addr`） |
| 7 | `cmd/server/main.go`、`docs/docs.go` | 修正 swagger 响应契约描述并重新生成 |
| 8 | `.github/workflows/ci.yml` | golangci-lint 固定 `v2.15.0` |
| 9 | `web/package.json`、`web/package-lock.json`、`.gitignore` | 移除未使用的 `cn` 依赖；取消忽略必须入库的 lock |
| 10 | `internal/netguard/netguard.go`、`internal/rag/fetch.go`、`internal/llm/openai.go` | URL 摄取 SSRF 防护（拨号期 IP 校验 + 重定向限制），模型 Base URL 复用同一实现 |
| 11 | `internal/rag/fetch_ssrf_test.go`（新增） | 内网/云元数据/非 http(s)/重定向跳数 5 组回归用例 |

验证：`go build ./...`、`go test ./...`、`go vet ./...`、`golangci-lint run`（0 issues，本地 v2.15.0）、
`swag init` 后 `docs/docs.go` 零漂移、`npm ci --dry-run` 通过；集成测试（`-tags=integration`，SQLite）另行执行。
