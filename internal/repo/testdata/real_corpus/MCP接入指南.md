# MCP Server 接入指南

> M16（2026-11-26）stdio · M17（2026-11-27）Streamable HTTP。让 Cursor / Claude Code / Trae 等 IDE Agent 通过 MCP 协议查询 Woodpecker 知识库。
> 两种部署形态：**HTTP 远程接入**（§2，服务端自带 `/api/v1/mcp` 端点，免安装，团队共享推荐）与**本机 exe（stdio）**（§3，独立小进程，无需服务端改造的旧方案）。
> 权限均为个人 API Token 所属用户的 R6 矩阵。

## 1. 前置：生成个人 API Token

登录网页端 → 右上角用户菜单 → **API Token**（/settings/tokens）→ 新建（如「我的 IDE」）→ **明文 `wpk_xxx` 仅显示一次，立即复制保存**。

每人最多 20 个有效 token；泄露或不用时随时吊销（吊销后 IDE 立即失效，无需重启服务）。

## 2. HTTP 远程接入（团队共享，免安装，推荐）

M17 起 server 进程自带 Streamable HTTP 端点 **`http://<服务地址>/api/v1/mcp`**（随 API/ALL 模式启动，无需任何额外进程）。IDE Agent 直连该端点，携带个人 API Token 即可，**无需下载 exe**。

> **路径迁移（2026-11-29）**：端点由根路径 `/mcp` 迁至 `/api/v1/mcp`，与其余后端接口统一前缀。已配置的客户端需把 URL 改为新路径；反代侧无需改动——端点落在 `location /api/` 规则内（旧路径 `/mcp` 在两份 nginx 模板中都没有单独放行，经反代原本不可达）。

### Cursor（~/.cursor/mcp.json）

```json
{
  "mcpServers": {
    "woodpecker": {
      "url": "http://wp.corp:8080/api/v1/mcp",
      "headers": { "Authorization": "Bearer wpk_你的token" }
    }
  }
}
```

### Claude Code

```bash
claude mcp add --transport http woodpecker http://wp.corp:8080/api/v1/mcp --header "Authorization: Bearer wpk_你的token"
```

### Trae

设置 → MCP → 添加 Server（HTTP/SSE），URL 填 `http://wp.corp:8080/api/v1/mcp`，Headers 添加 `Authorization: Bearer wpk_你的token`。

### 实现要点（排障时参考）

- 传输为 **Stateless Streamable HTTP**：不使用 `Mcp-Session-Id` 会话，每请求独立鉴权；仅支持 POST（GET/DELETE 返回 405）。
- 响应为 `application/json`（非 SSE），Nginx 反代无需关闭缓冲。
- **Nginx 反代注意**：若 `proxy_pass http://127.0.0.1:8080` 且设置了 `proxy_set_header Host $host`，会触发 SDK 的 DNS rebinding 防护返回 403——需在服务端设 `MCP_DISABLE_LOCALHOST_PROTECTION=true`（仅同机反代这一种部署形态需要；其余保持缺省 false）。
- 服务端 `MCP_SELF_URL`：工具回环调用本进程 REST API 的自访问地址，缺省 `http://127.0.0.1:{APP_PORT}`，仅在非常规网络拓扑（如容器内经服务名自访）时需要配置。
- 客户端对 MCP 端点**仅接受个人 API Token**（wpk_ 前缀），JWT 一律 401 TOK_002。

## 3. 获取 woodpecker-mcp 可执行文件（stdio 形态）

```bash
# 仓库根目录构建（Windows；linux/darwin 交叉编译加 GOOS）
go build -trimpath -ldflags "-s -w" -o woodpecker-mcp.exe ./cmd/mcp-server
```

## 4. 客户端配置（stdio 形态）

### Cursor（~/.cursor/mcp.json）

```json
{
  "mcpServers": {
    "woodpecker": {
      "command": "D:\\path\\to\\woodpecker-mcp.exe",
      "args": ["-server", "http://wp.corp:8080", "-token", "wpk_你的token"]
    }
  }
}
```

### Claude Code

```bash
claude mcp add woodpecker -- D:\path\to\woodpecker-mcp.exe -server http://wp.corp:8080 -token wpk_你的token
```

### Trae

设置 → MCP → 添加 Server（stdio），命令与参数同上；或编辑 `~/.trae/mcp.json`：

```json
{
  "mcpServers": {
    "woodpecker": {
      "command": "D:\\path\\to\\woodpecker-mcp.exe",
      "args": ["-server", "http://wp.corp:8080", "-token", "wpk_你的token"]
    }
  }
}
```

### 参数说明

| 参数 | 环境变量兜底 | 说明 |
|---|---|---|
| `-server` | `WOODPECKER_SERVER` | woodpecker 服务地址（容器部署时 api 端口经 nginx 暴露） |
| `-token` | `WOODPECKER_TOKEN` | 个人 API Token（不建议写进团队共享的 mcp.json——个人凭证） |
| `-timeout` | `WOODPECKER_TIMEOUT` | 单工具调用超时，缺省 120s |

## 5. 工具清单

| 工具 | 说明 | 成本 |
|---|---|---|
| `list_kbs` | 列出可见知识库（角色标注），先确认 kb_id | 无 |
| `search` | 混合检索（向量+关键词），返回 `file_path:line` 引用切片 | 无 LLM 消耗，快 |
| `ask` | RAG 问答（检索 Top-5 → LLM 生成带引用答案） | 消耗服务端模型配额；**每次调用新建一个会话**（网页端可见可删，v1 取舍） |
| `get_document` | 文档元信息（状态/文件数/来源），排查摄取问题用 | 无 |

Agent 使用建议：**默认 search**（快、免费、引用直接可跳），答案不满意再 ask；`top_k` 最大 100。

## 6. 超时与排障

- **ask 较慢**：本地 Ollama（CPU/GPU 小模型）生成可能 30~120s。若 IDE 客户端有 tool 超时设置，建议放宽到 **≥180s** 并与 `-timeout` 对齐（HTTP 形态服务端固定 120s）。
- **401 TOK_002**：token 被吊销/过期——网页端重新生成并更新 mcp.json。
- **403**：token 用户对目标库无权限（R6 矩阵）——让管理员授权或改用有权账号；HTTP 形态下同机 Nginx 反代触发的 403 见 §2 实现要点。
- **连不上**：先确认 `curl -H "Authorization: Bearer wpk_xxx" http://wp.corp:8080/api/v1/kbs` 可达；HTTP 形态再确认客户端 URL 是新路径 `/api/v1/mcp`（旧路径 `/mcp` 已于 2026-11-29 移除）。
- **日志**：stdio 形态的日志全部写 stderr（stdout 是协议通道），IDE 的 MCP 面板通常能看到；HTTP 形态走服务端 slog。

## 7. 协议与实现

- 传输：stdio（JSON-RPC over stdin/stdout，M16）与 Streamable HTTP（Stateless + JSON 响应，M17）；均为 MCP spec 2025-06-18
- 实现：官方 Go SDK `github.com/modelcontextprotocol/go-sdk`（internal/mcpserver 工具层 + cmd/mcp-server 薄壳 + http.go HTTP 传输层）
- 工具调用后端 API 的映射关系见 md/形态扩展可行性-MCP-CLI-桌面.md §2.2
