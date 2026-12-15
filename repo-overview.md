# Woodpecker 仓库概览报告

> 分析对象：`Rick-C173/woodpecker`（main 分支快照，HEAD `24ba3a0`）
> 结论基于源码实读 + 实机验证：`go build ./...` 通过；`go test ./internal/{config,crypto,httpx,rag,jwt}` 全绿。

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

按严重度排序，均已在源码中定位到证据。

### 高

1. **未设置可信代理，IP 维度限流与白名单可被伪造成本极低。** `middleware.IPKey` 用 `c.ClientIP()`
   （`internal/middleware/ratelimit.go:110`），全仓无 `SetTrustedProxies` 调用；Gin 默认
   `trustedProxies = 0.0.0.0/0`（gin@v1.12.0/gin.go:225），因此任意客户端伪造 `X-Forwarded-For`
   即可绕过登录/注册的 60 req/min IP 限流（爆破防护）、`METRICS_ALLOW_CIDRS` 白名单，并污染审计 IP。
   建议：启动时按部署形态 `SetTrustedProxies` 显式配置反代网段。
2. **首启引导文档与代码冲突，新用户会按 README 卡住。** README:41-45 与 `docker-compose.yml:5`
   都写「注册首个账号自动成为管理员」，但 `cmd/server/main.go:215` 调用了
   `SetAllowFirstUserAdmin(false)`，`service/auth.go:196-199` 在零用户时直接返回 `AUTH_005`
   （除非 `BOOTSTRAP_MODE=env` 配了账号或 `web`+token）。README 里 `root/password8` 也是特定开发库的
   遗留信息，会误导新部署。
3. **设计文档不在仓库内，注释大量悬空引用。** 代码/文档中 100+ 处引用 `md/API设计.md`、`md/数据库设计.md`、
   `md/调参笔记.md`、`md/核心架构与痛点.md`、`md/运行手册.md` 等，但 `md/` 被 `.gitignore` 忽略且
   工作区中不存在（`.gitignore`：`md/` 注释称「由自身 git 仓库管理，不推远程」）。外部读者无法追溯
   错误码表、检索阈值、fencing 设计等关键决策依据。
4. **CORS 默认全放行 + JWT 存 localStorage。** `CORS_ORIGINS=*`（`.env.example:23`）且 `middleware/cors.go`
   在 `*` 时回显任意 Origin；前端 token 落 `localStorage`（`web/src/lib/auth.ts:2`）。一旦生产沿用默认值，
   任意站点可跨域读取 API 响应；任一 XSS 即可长期窃取凭证。建议生产强校验 CORS_ORIGINS 非 `*`，
   评估 HttpOnly Cookie + SameSite 方案。

### 中

5. **生产 PostgreSQL 语义在单测中不覆盖。** 集成测试默认临时 SQLite（`internal/testdb/open.go:28`，
   注释明确「CI 不再注入」），而核心检索 SQL（HNSW 阈值、`pg_trgm`、RRF）、部分唯一索引、JSONB
   行为只在 e2e/手工 `TEST_DSN` 下跑到；且 schema 有两份事实源（`migrations/schema.up.sql` 与
   `internal/testdb/schema_sqlite.sql` 341 行），parity 测试（`schema_parity_test.go`）只校验「表存在」，
   不校验列/索引/约束。建议 CI 增加 PG service 跑关键 repo 用例，并让 parity 校验列与索引。
6. **多副本 Worker 与 `WORKER_ID` 冲突。** `docker-compose.yml:77,88` 用 `WORKER_REPLICAS` 配
   `WORKER_ID: ${WORKER_ID:-worker-1}`，多副本会拿到同一 ID，正是 `.env.example:81-85` 警告的互杀场景；
   非 swarm 的 compose 也不支持 `deploy.replicas`，配置实际不生效。
7. **限流在 Redis 故障时 fail-open**（`middleware/ratelimit_redis.go:7`），且 `RATE_LIMIT_BACKEND`
   默认 memory——多副本部署未显式切换时，限流精度按单实例计算。
8. **响应契约描述自相矛盾。** `cmd/server/main.go:6` 的 swagger 描述写「统一信封
   `{code,message,data,request_id}`」，实际成功响应是裸对象/分页信封（`internal/httpx/response.go:11-23`）；
   前端与 Apifox 都以此为准，容易误导接入方。
9. **CI 不可完全复现。** golangci-lint 用 `version: latest`（`ci.yml:17`），`go 1.27` 属很新工具链，
   镜像/本地版本漂移时结论会变；`docs/docs.go`（9075 行生成物）入库换来了契约门禁，但也意味着每次改注解
   都要提交生成物。

### 低（代码卫生）

10. `internal/service/modelcfg.go` 1129 行、`internal/repo/document.go` 748 行、`internal/handler/modelcfg.go`
    655 行，其中 modelcfg 混合了服务/条目/用户模型/库级 rerank/库级 embedding 五类职责，是该仓最需要按
    topic 再拆的文件（此前 chat.go → chat_ask/chat_citation/prompt 的拆分已是正确示范）。
11. `httpx/errcode.go:21,29-31` 用 `"AUTH_0" + "7"` 字符串拼接「绕开工具链改写」，属于对工具行为的
    经验性规避，建议改为单一常量或从码表生成，避免后人误改。
12. 依赖与配置残留：`web/package.json` 的 `cn` 包未被任何代码引用（`lib/utils.ts` 已用 clsx+tailwind-merge）；
    `web/package-lock.json` 同时被 `.gitignore` 忽略又已入库；`is_admin` 与 `admin_role` 双轨（
    `schema.up.sql:26` 自注「过渡兼容字段」）建议尽快收敛到单一字段。
13. `internal/probe/`、`internal/qa_probe/` 是纯测试包（仅 `_test.go`），与 `internal/testutil`、
    `internal/eval` 定位重叠，可合并到 `test/` 或 `internal/testutil` 下。
14. Git 历史只有一个 squash 合并提交（`24ba3a0 Merge pull request #13 from Rick-C173/dev`），
    无法做增量 review 或追溯「哪次改动引入的」，建议保留可追溯的分支提交。

### 值得肯定

摄取状态机的 fencing/CAS 设计（`Replace*IfTaskRunning`、`FinishTaskIfRunning`、`TransitionTaskIfRunning`）、
心跳 + 周期 sweeper + 启动恢复三层僵尸回收、SSE 落库脱离取消信号（`context.WithoutCancel`）、
RRF/rerank 失败显式降级并可观测、单一事实源的领域常量、以及把「契约漂移/路由前缀」做成 CI 门禁，
都是超出一般项目水准的工程实践。
