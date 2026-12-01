# 形态扩展可行性：MCP Server / CLI / 桌面版

> 日期：2026-11-26 · 性质：**探讨文档**——回答「这个项目对 AI 辅助开发有用吗」与三种扩展形态的取舍，供决策，不绑定排期
> 关联：[产品与后端规划.md](./产品与后端规划.md) G2（MCP）/ G4（API Token）
> **状态（2026-12-01）：MCP Server 两种形态均已交付**（M16 stdio exe / M17 Streamable HTTP `/api/v1/mcp`，
> 接入见 [MCP接入指南.md](./MCP接入指南.md)）；CLI / 桌面版维持「MCP 验证价值后再评估」（见 §0 结论）。
> 使用现状与问题请以 md/MCP接入指南.md 与代码为准。

## 0. 结论先行

| 形态 | 价值 | 成本 | 建议 |
|---|---|---|---|
| **MCP Server** | ⭐⭐⭐⭐⭐ | 中（~1 周） | **做，且是下一步最有价值的功能**（前置：个人 API Token G4） |
| CLI | ⭐⭐⭐ | 低（~2~3 天） | 值得做，排在 MCP 之后（CI/脚本场景）；与 MCP 共享同一套 HTTP API，无重复 |
| 桌面版 | ⭐ | 高 | **不做**——形态错配；PWA/浏览器快捷方式已覆盖 |

## 1. 核心命题：这个项目对 AI 辅助开发有用吗？

**有用，且用处具体**——但前提是「AI 助手能问到它」。逐场景评估：

| 场景 | 现状（网页） | 有 MCP 后 | 判定 |
|---|---|---|---|
| IDE Agent 写代码时查「内部某模块怎么用/为什么这么设计」 | ❌ Agent 触不到私有知识库，只能靠训练数据幻觉或让人翻文档 | ✅ Agent 调 `search`/`ask` 拿到带引用的答案，直接引用文件路径 | **核心价值**：RAG 的可溯源让 Agent 回答私有代码问题时有据可依，这正是与通用 AI 的差异点 |
| 新人 onboarding：对着 Trae/Cursor 问「我们的登录流程」 | ❌ | ✅ 同上；答案里的引用本身就是新人该读的文件清单 | 高价值 |
| 代码评审：核实「设计文档里是不是这么写的」 | ⚠️ 网页可查但打断流 | ✅ 评审对话里直接问 | 中价值 |
| CI/发布流水线查部署规范 | ⚠️ 手动 | ✅ CLI 脚本化查询 | 中价值（CLI 场景） |
| 非开发者（产品/QA/运营）查文档 | ✅ 网页 + 权限已就绪 | — 网页仍是他们的入口 | 网页形态不可替代 |

**结论**：项目的产品主张（私有知识 + 可溯源）恰好是 AI 辅助开发最缺的拼图；但没有 MCP/CLI 时，AI 助手触不到它，价值被锁在浏览器里。**MCP 是解锁「对 AI 辅助开发有用」的钥匙。**

## 2. MCP Server 方案草案

### 2.1 架构

```
IDE Agent（Cursor/Claude Code/Trae/其他 MCP 客户端）
        │ stdio / SSE
        ┌────────────────────┐
        │ woodpecker-mcp     │  独立小进程（cmd/mcp-server）
        │  - MCP 协议层      │  复用 internal/httpx 契约，HTTP 调后端
        │  - Bearer API Token│
        └─────────┬──────────┘
                  │ HTTP /api/v1（现有 API 原样复用）
            woodpecker server（现有，零改动或极小改动）
```

- **不内嵌进 server 进程**：MCP 客户端通常在开发者本机 stdio 拉起子进程；server 在机房。独立 `cmd/mcp-server` 是标准做法（参考 GitHub/Linear 官方 MCP）。
- 后端 API **零改动**即可跑通（现有 /search、/conversations/{c}/messages 都是现成的）；唯一前置改动是 G4 个人 API Token（见 §2.4）。

### 2.2 暴露的工具（第一版四个，克制）

| 工具 | 入参 | 映射 API | 说明 |
|---|---|---|---|
| `list_kbs` | — | GET /kbs | Agent 先知道有哪些库、自己有权限的 |
| `search` | kb_id, query, top_k | GET /kbs/{kb}/search | 纯检索：最快、无 LLM 消耗、引用直接可跳 |
| `ask` | kb_id, question | POST /kbs/{kb}/conversations + messages | 完整 RAG 问答（消耗服务端 LLM 配额）——给「search 不够用时」的兜底 |
| `get_document` | kb_id, doc_id, path | GET /kbs/{kb}/documents/{doc} | 拉全文/文件清单，Agent 需要上下文时用 |

权限：Token 绑定用户 → 完全沿用现有 R6 矩阵（成员/组/可见性/管理员），**不新造权限模型**。

### 2.3 客户端接入方式

- Cursor / Claude Code：`mcp.json` 加一条 stdio server（`woodpecker-mcp -server http://wp.corp:8080 -token <个人token>`）
- Trae：MCP 插件配置同上
- 分发：Go 交叉编译单文件（linux/darwin/windows），或让 Agent 侧用 `go run github.com/.../cmd/mcp-server@latest`（私有仓库时提供 release 二进制）

### 2.4 前置依赖：个人 API Token（G4）

- users 加 `api_tokens` 子表（token 哈希、名称、last_used_at、created_at）；管理端「个人设置」页生成/吊销
- middleware.Auth 兼容：`Authorization: Bearer wp_at_<token>` 走 token 哈希查用户（与 JWT 并行分支）
- Token 权限 = 用户本人权限（不引入 scope 细分，内部工具够用）
- 工作量：表 + 迁移 + 中间件分支 + 管理页 ≈ 2~3 天

### 2.5 工作量与里程碑

| 步骤 | 内容 | 估时 |
|---|---|---|
| 1 | G4 个人 API Token（含 IT） | 2~3 天 |
| 2 | cmd/mcp-server 骨架 + 四工具 + stdio 传输 | 2~3 天 |
| 3 | 实测 Cursor/Claude Code/Trae 三客户端接入 | 1 天 |
| 4 | 文档（接入指南）+ IT（工具→API 映射） | 1 天 |

> 进度（2026-11-26）：步骤 1（M15）✅ 已完成；步骤 2 ✅ 已完成（M16，官方 go-sdk v1.8 落地，
> 实现与本文草案的差异：SDK 用官方 `modelcontextprotocol/go-sdk`、包名 internal/mcpserver、
> 引用渲染统一 file:line）；步骤 3/4 → 接入指南已交付（md/MCP接入指南.md），三客户端
> 配置示例已写，真实 IDE 接入由各开发者按指南自助完成；协议真实性已用 stdin JSON-RPC
> 冒烟 + InMemory 协议单测覆盖。
>
> 补充（2026-11-27，M17）：新增 **Streamable HTTP 部署形态**——server 进程自带 `/mcp`
> 端点（Stateless + JSON 响应，个人 API Token 每请求鉴权，internal/mcpserver/http.go），
> 团队成员免安装 exe 直连接入；stdio exe 形态保留（无服务端改造需求时的兜底）。
> 本文 §3 CLI 的 token/传输代码可复用 HTTPClientResolver 与 Client。

## 3. CLI 方案草案

**定位**：脚本化/CI 场景的查问入口，与 MCP 共享后端 API，不与 MCP 重复造轮子。

```bash
# 典型用法
woodpecker-cli login --server http://wp.corp:8080 --token wp_at_xxx   # 存 keyring
woodpecker-cli search 后端平台组 "限流中间件实现" --kb 3 --top 5
woodpecker-cli ask "发版前检查清单" --kb 3        # 走 RAG 问答
woodpecker-cli ask "部署规范" --kb 3 --format md > checklist.md  # 供 CI 拼进报告
```

- 实现：cmd/cli，复用 openapi 契约生成类型；输出 text/md/json 三态
- 场景：CI 里把「部署规范」拉进 release note、批量脚本巡检、终端党不切窗口
- 价值排序低于 MCP 的原因：AI 辅助开发的主战场在 IDE（Agent 需要的是工具协议不是终端输出）；CLI 的受众是流水线与脚本
- 工作量 ~2~3 天；**建议 MCP 落地后顺带做**（token/传输代码可复用）

## 4. 桌面版：为什么不建议做

1. **形态错配**：知识库的交互本质是「问一句答一句 + 引用跳转」，浏览器/Web 已完美承载；桌面壳（Electron/Tauri/Wails）不带来新能力，只带来打包、更新、跨平台适配成本
2. **受众已覆盖**：开发者走 IDE（MCP）/终端（CLI）；非开发者走网页（PWA 已够用：离线场景是伪需求——知识库问答必须联网检索）
3. **维护成本不对称**：桌面版 = 第三个前端要养；同样的时间投给 MCP/CLI 的回报高一个量级
4. 替代方案：浏览器「安装为应用」（Chrome/Edge PWA 安装）零成本获得独立窗口 + 任务栏图标，效果接近桌面壳的 90%

## 5. 决策摘要

1. **MCP Server = 下一个里程碑（M14 建议）**：G4 Token → cmd/mcp-server 四工具 → 三客户端实测；总投入约 1 周，回报是把产品从「网页工具」升级为「AI 辅助开发基础设施」。
2. **CLI = MCP 之后的锦上添花**：共享 Token 与 API，2~3 天，按 CI 需求驱动。
3. **桌面版明确不做**，用 PWA 安装替代。
