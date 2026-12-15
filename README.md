# Woodpecker（啄木鸟）

AI 驱动的代码/技术文档知识库：把仓库、文档与网页摄取为可检索的知识资产，通过混合检索与流式问答获得带引用来源的回答。

## 功能特性

- **知识库管理**：多知识库、成员角色（owner/editor/member）、管理员越权审计
- **多源摄取**：文件上传、Git 仓库（HTTPS/SSH，支持凭证）、网页 URL；分块 → 向量化 → 入库，任务状态机（pending/running/ready/failed）+ fencing 防僵尸双写 + 递增重试
- **混合检索**：pgvector HNSW 向量检索 + trigram 关键词兜底，RRF 融合（k=60）+ 可选 rerank
- **流式问答**：SSE（delta → citations → done），回答带 `[n]` 引用标注，引用明细与落库一致；多轮上下文；重新生成
- **反馈闭环**：点踩原因（1-4）+ 说明，管理端可查
- **用户管理**：自助注册（首管理员引导）、强制改密、锁定/禁用、审计日志
- **个人资料**：登录名创建后不可改（全局唯一），可自维护昵称与头像（未上传回退首字母头像）；登录名 / 邮箱 / 手机号任一可登录，手机号更换需当前密码确认，邮箱改绑走验证码（10 分钟有效、5 次上限、60 秒冷却）
- **模型配置**：管理端配置 OpenAI 兼容服务（embeddings/chat/rerank），支持本机 Ollama

## 技术栈

Go（Gin + GORM + asynq）· PostgreSQL 17 + pgvector（vector(1024)）· Redis · 自研迁移 runner（嵌入 SQL）· golangci-lint

## 快速开始

依赖：Go 1.27+、PostgreSQL（需 `pgvector` 扩展）、Redis。备用 Docker 栈见 `docker-compose.dev.yml`（映射 5433/6380）。

```bash
# 1. 准备配置
cp .env.example .env    # 按需修改；开发默认连本机 5432/6379

# 2. 启动（API + Worker 同进程；数据库迁移自动执行）
make run                # 等价于 go run ./cmd/server --mode=all
# 仅 API：make api      # 仅 Worker：make worker

# 3. 健康检查
curl http://127.0.0.1:8080/api/v1/healthz
curl http://127.0.0.1:8080/api/v1/readyz   # {"db":"up","redis":"up"}
```

> 生产环境必须显式注入 `JWT_SECRET` 与 `ENCRYPTION_KEY`（AES-256-GCM，32 字节）并将 `APP_ENV=production`，否则拒绝启动。

### 首次登录与管理员初始化

系统**没有内置账号**，也**不再**「首个注册用户自动成为管理员」（生产组合根已关闭该行为：
空库时自助注册返回 `AUTH_005`）。首次初始化由 `BOOTSTRAP_MODE` 选择：

| 模式 | 行为 |
|------|------|
| `env`（缺省） | 空库时按 `BOOTSTRAP_SYSADMIN_*` / `BOOTSTRAP_TENANT_ADMIN_*` 创建后台管理员与平台管理员；已有角色不会被覆盖 |
| `web` | 不建号；配置 ≥16 字符的 `BOOTSTRAP_TOKEN` 后访问 `/setup` 一次性创建两个管理员（仅空库可用） |
| `disabled` | 关闭自动引导，适用于已有管理员的升级库，或改用 `make seed-dev` / `cmd/adminctl` |

`.env.example` 提供的是**本机开发示例账号**（首次登录强制改密，生产部署务必替换）：

| 用户名 | 密码 | 角色 |
|--------|------|------|
| `sysadmin` | `password8` | 后台管理员（系统设置 / 审计 / OIDC） |
| `tenant_admin` | `password8` | 平台管理员（用户 / 知识库 / 模型 / 反馈） |

> `make seed-dev` 是另一套可选演示数据（`root` 与 kb_owner/editor/member 等，密码见
> `migrations/seed/seed_dev.sql`），不要与 `.env.example` 的引导账号混用。
> 管理员创建的用户（`POST /api/v1/admin/platform/users`）首次登录同样强制改密（AUTH_007）。

### 反向代理与客户端 IP

后端默认**不信任任何代理**：客户端 IP 取 TCP 对端地址，请求里的 `X-Forwarded-For` /
`X-Real-IP` 一律忽略。这样可以防止伪造转发头绕过按 IP 的限流（登录/注册爆破防护）并污染审计记录。

经 nginx / 网关访问时必须配置可信代理，否则所有客户端都会被识别成代理自己的地址：

```env
TRUSTED_PROXIES=127.0.0.1,172.16.0.0/12
```

- 只放真正受控的反代地址/CIDR；清单外的对端带来的转发头不会被采信。
- 反代侧应**覆盖**而非追加 `X-Forwarded-For`（`proxy_set_header X-Forwarded-For $remote_addr;`），
  `web/nginx.conf` 与裸机模板已按此配置。
- `docker-compose.yml` 的 api 服务默认信任 compose 网段（`172.16.0.0/12`），即只采信 nginx 的转发头。
- `/api/v1/metrics` 是安全边界：nginx 已对该路径直接返回 404，只允许监控网段直连 API 抓取
  （生产缺省白名单 `127.0.0.1/32,::1/128`，compose 部署默认放行 compose 网段）。

### 模型服务配置

登录管理员后在管理端配置（OpenAI 兼容 API，`api_key` 任意值也可）：

```bash
# 例：接本机 Ollama（需先 ollama pull bge-m3 qwen2.5:7b）
curl -X POST http://127.0.0.1:8080/api/v1/admin/model-services -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"name":"ollama-local","base_url":"http://127.0.0.1:11434/v1","api_key":"ollama"}'
curl -X POST http://127.0.0.1:8080/api/v1/admin/model-entries -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"service_id":1,"purpose":"embedding","model_name":"bge-m3","is_default":true}'
curl -X POST http://127.0.0.1:8080/api/v1/admin/model-entries -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"service_id":1,"purpose":"chat","model_name":"qwen2.5:7b","is_default":true}'
```

> 向量维度需与 `chunks.embedding` 的 `vector(1024)` 一致，或在模型条目 `params.dimensions` 显式声明。

## 开发命令

```bash
make help          # 全部命令
make build         # 编译到 bin/
make test          # 全量单元测试
make integration   # 集成测试（默认临时 SQLite，无需 PostgreSQL；TEST_DSN 可切 PG 对拍）
make lint          # golangci-lint run
make vet / fmt     # 静态检查 / 格式化
make clean         # 清理编译与运行产物（白名单制，不动 docs/ 与 md/）
make api-docs      # swag init 生成 docs/swagger.json（OpenAPI 事实源）
```

## API 文档

- OpenAPI 事实源：`docs/swagger.json`（由 handler 注解 `make api-docs` 生成）
- 接口契约同步 Apifox：`make api-sync`（只新增）/ `make api-sync-overwrite`（全量覆盖），同步前自动备份
- 统一响应：成功直接返回数据对象/分页信封；失败 `{"code","message","request_id"}`，错误码见 `internal/httpx/errcode.go`
- 路径约定：全部后端端点（含健康探针与 MCP）统一在 `/api/v1` 下，根路径只服务前端页面；`docs/swagger.json` 的 paths 写完整路径（不使用 basePath），新增接口的 swag `@Router` 注解须自带 `/api/v1` 前缀

## MCP Server（AI 辅助开发接入）

IDE Agent（Cursor / Claude Code / Trae）可通过 MCP 协议查询知识库（检索 + 带引用问答）。两种接入形态：

```bash
# HTTP 远程接入（M17，团队共享推荐）：server 自带 /api/v1/mcp 端点，客户端免安装
#   客户端配置 url: http://wp.corp:8080/api/v1/mcp + header "Authorization: Bearer wpk_xxx"

# 本机 exe（M16，stdio）：
go build -o woodpecker-mcp.exe ./cmd/mcp-server
woodpecker-mcp -server http://localhost:8080 -token wpk_xxx   # token 在网页端个人 API Token 页生成
```

四工具：`list_kbs` / `search` / `ask` / `get_document`；鉴权与权限沿用个人 API Token（M15）。接入配置与排障见 [md/MCP接入指南.md](./md/MCP接入指南.md)。

## 目录结构

```
cmd/server/            服务入口（--mode=all|api|worker）
cmd/mcp-server/        MCP Server 入口（stdio，独立进程）
internal/config        环境配置（.env + .env.{APP_ENV} 分环境加载）
internal/handler       HTTP 层（swaggo 注解）
internal/service       业务层
internal/repo          存储层（检索 SQL 手写，见 md/数据库设计.md）
internal/worker        摄取流水线（asynq worker）
internal/llm           Provider（OpenAI 兼容 embeddings/chat/rerank）
internal/rag           分块
internal/mcpserver     MCP 工具层（四工具 + stdio/Streamable HTTP 双传输）
migrations/            嵌入 SQL 迁移（自研 runner，schema.up.sql 基线 + 开发期 patch）
docs/                  swag 生成的 OpenAPI spec
```

## 已知限制

- 集成/探针测试默认使用临时 SQLite（纯 Go 驱动，每个包/用例独立库，无需 PostgreSQL）；设置 `TEST_DSN` 可切回 PostgreSQL 对拍。生产/开发服务仍强制 PostgreSQL + pgvector
- 模型连通性测试接口对 embedding+chat 双模型串行冷启动可能超过客户端超时
- 引用事件在生成完成落库后才发送；客户端中途断开时正文仍带 `[n]` 标记可自行解析

## 开源协议（License）

本项目采用**双许可**模式发布，使用时二者择一：

- **开源许可：AGPL-3.0-only** —— 个人、学习、研究、非营利用途，以及接受 AGPL 全部义务（包括通过网络服务对外提供也须开源修改源码）的商业主体，可免费使用、修改与分发
- **商业许可** —— 不希望受 AGPL-3.0 约束的商业闭源使用（如闭源 SaaS、企业内部商用）需向作者购买商业授权

商业授权请联系：[GitHub Issues](https://github.com/Rick-C173/woodpecker/issues)。完整协议文本见 [LICENSE](./LICENSE)。
