# SSE 与越界引用现状核对表（B-04 现状输入）

> 交付角色：后端 B｜计划位置：第一轮 D2（§10.1）｜用途：贴入 `B-04` Issue/设计评论，供产品 D3 预审、D4 10:30 评审与 12:00 签署；供 QA 写断言。本文只陈述现状与待决策点，**不代替产品签署 A/B 规则**。
> **唯一核对基线**：`origin/dev = 748218cbf93268b49878db714be52533218a5ef7`（计划简称 `DEV0`）。注意任务初始工作区检出的 `main@29e50da` 落后 `DEV0`，本文全部行号均在 `git archive DEV0` 干净导出副本上逐行读取核对，**不可拿 `29e50da` 行号套用**。

## 文件与行号简称约定

| 简称 | 仓库相对路径（均位于 `DEV0`） | 简称 | 仓库相对路径 |
|---|---|---|---|
| `ask` | `internal/service/chat_ask.go` | `hchat` | `internal/handler/chat.go` |
| `svc` | `internal/service/chat.go` | `repo` | `internal/repo/conversation.go` |
| `cit` | `internal/service/chat_citation.go` | `mcpc` / `mcp` | `internal/mcpserver/client.go` / `internal/mcpserver/sse.go` |
| `prompt` | `internal/service/prompt.go` | `mcpt` / `mcph` | `internal/mcpserver/tools.go` / `internal/mcpserver/http.go` |
| `oa` | `internal/llm/openai.go` | `mcpauth` | `internal/middleware/mcp_auth.go` |

下文写 `ask:564–569` 即 `<上表完整路径>:564–569`。SSE 帧序列默认省略可穿插的心跳 `ping`（见 §1），`delta*` 表示 0 次或多次非空增量（实际非空 `Content` 才发 `delta`）。

## 0. 给产品/架构/测试的十条速览结论（均经代码或实测核实）

1. **正常用户点击 Regenerate 的首帧不是 `reset`**：只有引用越界后服务端自动重试（`attempt>0`）才发 `reset`，全仓非测试代码唯一生产点是 `ask:508–513`；Regenerate 正常流从 `delta`（或等待期 `ping`、终态 `error`）开始（`ask:507–570`；`hchat:248`）。
2. **第二次（`attempt=1`）仍越界当前会当作成功落库并发 `done`，不发 `error`**：条件是 `attempt < chatMaxAttempts-1`（`ask:564`，`chatMaxAttempts=2` 在 `svc:21`），`attempt=1` 不再满足，直接 `persist`（`ask:568–569`）。实测：
   - 第二次只含 `[999]`：SSE `delta* → reset → delta* → done`（**无 `citations` 帧**），DB 正文含 `[999]`、`interrupted=false`、`message_citations` 为 0 行。
   - 第二次含 `[999]` 和 `[1]`：发 `citations`（只含 `[1]`），正文仍留 `[999]`；Regenerate 会**覆盖旧好答案、替换引用、清空旧点踩反馈**（`ask:450–469,483–487`，`clearFeedbacks=true` 硬编码在 `ask:456`）。
3. **两次尝试送给模型的 `sys` 与 `prompt` 完全相同**：二者在循环前只构造一次（`ask:499–500`），循环内每次原样传给 `ChatStream`（`ask:514`），没有附加“上次编号越界”的纠错提示。因此测试 mock 不能靠 prompt 差异识别重试，必须按调用序号区分。
4. **“正文无悬空引用”硬不变量需明确是否只管 `interrupted=false` 成功答案，以及用 `source_index` 对齐**：中断/断连保存非空白 partial 时也直接走 `citationsOf(partial, hits)` 过滤引用落库，**不做越界重试**（`ask:549–551,564` 中 `ctx.Err()==nil` 拦截、`569`）。已实测 partial=`"partial [999]"` 上游中断时落库 `content="partial [999]"`、`interrupted=true`、有效引用不含 999。正文 `[n]` 与引用项对应的字段是 `source_index`（`cit:17,19,50`），`seq` 是按首次出现顺序从 1 重排的稠序号（`cit:15,49–50`），二者在只引用 `[2]` 时分别是 `source_index=2, seq=1`。
5. **权限注释旧描述不可信**：`Ask` 注解写“管理员可代任意会话提问”（`hchat:187`），但代码在 `canAccess` 之后**无条件**执行 `if c.UserID != userID → 404`（`ask:34–36,95–97,145–147`），`canAccess` 给管理员的放行只覆盖读取等路径（`svc:240–269`；`Get` 无此属主检查 `svc:321–328`）。因此管理员读取他人会话可行，代他人 Ask/Regenerate/Continue 现状均返回 404。
6. **Continue 的 SSE `delta` 只是新续写的片段，不是合并后的全文**：循环直接 emit 上游新 `delta.Content`（`ask:307–310`）；落库时才拼 `fresh.Content + TrimLeft(sb, " \t\r\n")`（`ask:331–335`）。同时 Continue 会用**本次重新检索的 `hits`**（`ask:273–280`，用的是 `SearchTopN` 而非 `SearchTopNWithHistory`）对**合并后全文**重算 `citations`（`ask:336,350`），旧 `[1]` 的 `source_index` 可能因此映射到新检索排序的另一个 chunk（实测旧文 `[1]` 关联到本次新命中 `DocumentID=99`）。
7. **非空中断落库与旧反馈清理**：Regenerate 只要 `TrimSpace(partial)!=""` 走了 partial 保存，就会覆盖原答案并清理该消息**所有用户的点踩反馈**（`ask:444–457`，`repo:424–431`，实测 PROBE3）；只有首 token 前取消、首 token 前上游错误零文本、空流/纯空白失败不调用 `persist`，才完整保留原正文/引用/反馈。Continue 保存时 `clearFeedbacks=false`（`ask:350`），保留原反馈（实测 PROBE4）。
8. **客户端收 `error` 的时刻 ≠ 占位一定已释放**：前置失败分支先 `emit(error)`（如 `ask:265,276,293,320–322`），随后函数 return 才执行 `defer stopLease(finalized=false)` 做 `ReleaseGeneration`（`ask:258–260,397–404,218–227`）；而 HTTP `writeSSE` 写完第一个 `done`/`error` 立即 return、不排空 channel（`hchat:399–407`）。所以在线收到前置失败 `error` 后**立即重试 Continue/Regenerate 可能撞上未释放完的旧占位返回 422**，测试应轮询 `continuing=false` 或带超时重试。反之，带非空 partial 的落库是在 `persist` 内先完成事务提交、返回后才发 `LLM_001` + `message_id`（`ask:349–368,549–555`），因此**收到这类带 `message_id` 的 `LLM_001` 后立刻查历史能读到已提交内容**。
9. **`error` 的 `message_id` 有两类相反含义**：`LLM_001` partial 中断帧的 `message_id` 表示“刚保存的这条部分答案”（`ask:554,368`）；`INTERNAL` 代际拒绝帧的 `message_id` 表示“去刷新这个目标的最新内容，本次结果未保存”（`ask:361,464`）。二者都通过 `hchat:432–434` 在 `MessageID>0` 时输出；`INTERNAL` 保存异常（`gerr!=nil`）不带 `message_id`（`ask:353,458,477`）。
10. **MCP 对 `reset` 处理本身正确，但方案 A 与 MCP 的 partial 吞错规则组合有陷阱**：MCP 收到 `reset` 会清空答案缓冲、引用与 `sawDelta`（`mcp:201–205`）。但 MCP 收到 `error` 时只要当前缓冲 `answer.Len()>0` 就转成 `Partial=true` 结果（`mcp:241–246,254–259`），而 `ask` 工具对 `Partial=true` 且非空的结果**吞掉 error、返回 `IsError=false` 并加 partial 提示前缀**（`mcpt:96–112`）。方案 A 若在第二次越界的 `delta` 已经发出后再只发 `error`（服务端流结束才校验，`ask:564`），MCP 会把坏答案第二版作为 `partial=true` 的“成功工具结果”返回给调用方（详见 §7.4，需产品/架构在方案 A 的帧契约里一并处理）。

---

## 1. 公共 SSE 线格式、终态与 HTTP 非 200 边界

### 1.1 帧字节格式与心跳穿插（`hchat:358–438`）

`writeSSE` 在 `svc.AskWithModel` / `RegenerateWithModel` / `ContinueWithModel` **同步返回无错之后**才调用（`hchat:208–216,241–248,276–283`）。进入 `writeSSE` 后先写响应头并 `WriteHeader(200)`（`hchat:366–369`）：

| HTTP event | `data:` JSON 形状 | 服务端构造代码 | 精确字节模板与触发时机 |
|---|---|---|---|
| `delta` | `{"content":"..."}` | `ask:307–310,493,530–532` | `event: delta\ndata: {"content":"..."}\n\n`（`hchat:415–417,437`）；每个非空上游 content 一帧；Continue 为续写片段 |
| `reset` | `{}` | `ask:510` | `event: reset\ndata: {}\n\n`（`hchat:418–420` 写无尾换行串，`437` 统一补 `\n\n`） |
| `citations` | `{"items":[CitationItem,...]}` | `ask:372,484` | `event: citations\ndata: {"items":[...]}\n\n`（`hchat:421–423,437`）；仅 `len(cites)>0` 且保存成功且 `notifyDone` 分支时发（`ask:371,483`） |
| `done` | `{"message_id":N,"prompt_tokens":P,"completion_tokens":C}` | `ask:374,486` | `event: done\ndata: {...}\n\n`（`hchat:424–428,437`）；字段无 `omitempty`，三个键恒在 |
| `error` | `{"code":"...","message":"..."}`，可选 `"message_id"` | 多处 `emit(ChatEvent{Type:"error"...})` | `event: error\ndata: {...}\n\n`（`hchat:429–435,437`）；`message_id` **仅 `e.MessageID > 0` 才出现**（`hchat:432–434`），无 `request_id` 键 |
| `ping` | `{}` | handler 自产 | 固定字符串 `event: ping\ndata: {}\n\n`（`hchat:397`） |

- **心跳**：独立 goroutine 每 15s tick（`hchat:371–390`），主 select 收到 heartbeat 即写 `ping` 并 flush（`hchat:396–398`）。它可穿插在任意两个非终态事件之间（包括 `delta` 之间、`reset` 前后、`citations` 与 `done` 之间）；一旦写出 `done`/`error` 或 `ctx.Done()` 或 channel 关闭，handler 立即 return（`hchat:394–395,400–401,405–406`），defer 停心跳并 flush（`hchat:373–374`）。
- **Header**：`Content-Type: text/event-stream`、`Cache-Control: no-cache`、`Connection: keep-alive`（`hchat:366–368`）。
- **HTTP 客户端断开 vs service 后台 goroutine**：客户端断开后 `hchat:394–395` 使 `writeSSE` 立即返回并关闭 HTTP 响应流，不再读取 `events`。service 侧 `emit` 是 `select { case ch <- e: return true; case <-ctx.Done(): return false }`（`ask:249–255,388–394`），而 `ch` 是缓冲 16 的 channel（`ask:246,385`）：ctx 取消后若缓冲有空位，`select` 随机命中 `ch <- e` 或 `ctx.Done()`，所以 **service 内部 channel 是否还收到 `done`/`citations` 在断连时有竞态**（既有测试注释 `internal/service/chat_test.go:847` 已明确“不作断言”）。黑盒测试只应断言**断开客户端实际收到的 socket 帧**，不断言无人读取的后台 channel。

### 1.2 在线终态与无终态 EOF 的边界

- 在线且全程 `ctx.Err()==nil` 时，核对 `askCore`（`ask:386–571`）与 `continueCore`（`ask:247–375`）所有 return 分支，都会发出 `done` 或 `error`；handler 收到第一个 `done`/`error` 就写帧并 return（`hchat:405–406`），因此客户端最多看到 **1 个终态帧**，其后无帧（handler 不再读后续 channel 内容）。
- 落库失败不会额外再发 `done`：非空中断 partial 保存时，若 `SaveGeneratedMessage` 返回 `gerr` 或 `applied=false`，`persist` 内部已发 `error INTERNAL` 并令 `savedID=0`；回到 `ask:553` 判断 `savedID>0 || partial==""` 为 false（因 `partial!=""`），不会再发第二个 `error`（`ask:457–467,477–478,551–555`）。
- 未带终态关闭 channel（`!ok`）时 handler 在 `hchat:400–401` **直接 return，不补 `error` 帧**，形成 EOF。对仍在线的正常路径这只在取消竞速窗口出现（如 `ask:569` 调用 `persist` 参数求值时 `ctx.Err()==nil` 捕获了 `notifyDone=true`，进入 persist 后客户端才断开，随后 `emit(done)` 因 ctx 取消返回 false，`ask:388–394,486`）。

### 1.3 SSE `error` 错误码全集来源（按代码构造点核实，不写死过宽“全集”）

| 触发分支 | `code` 取值 | `message` | `message_id`（在线客户端可见时） | 行号 |
|---|---|---|---|---|
| 模型解析失败（仅默认/沿用模型异步解析，见下） | `codeOfModel(err)`：若为 `*ServiceError` 透传 `se.Code`（典型 `MODEL_001`），否则 `"LLM_001"` | `err.Error()` | 无 | `ask:262–266,407–411,581–588`；`MODEL_001` 常量 `internal/httpx/errcode.go:58` |
| 检索失败 | `retrievalErrorCode(err)`：`ServiceError` 透传 `se.Code`，其余归 `"RETRIEVAL_001"`（常量 `CodeRetrievalUnavailable`） | `"检索服务暂时不可用：" + serr.Error()` | 无 | `ask:275–277,434–436,592–598`；常量 `errcode.go:69` |
| `ChatStream` 建流失败 `serr!=nil` | `"LLM_001"` | `serr.Error()` | 无（结构体未填 `MessageID`） | `ask:514–517`；Continue `ask:291–294` |
| 流中返回 `delta.Err`（`streamErr!=nil`）且零非空白正文 | `"LLM_001"`（`askCore` 走 `streamErr` 分支；Continue 走 `315` 分支按 `streamErr` 选码） | `streamErr.Error()` | 无 | `ask:545–555`（`partial==""` 不 persist，`savedID=0`，`553` 条件命中）；Continue `ask:315–324` |
| 流中 `streamErr!=nil` 且有非空白 partial，partial 保存成功 | `"LLM_001"` | `streamErr.Error()` | **有**（刚保存的 assistant `ID`；Continue 为原 `m.ID`） | `ask:549–555`；Continue `ask:366–369` |
| 正常流结束但 `TrimSpace` 后无内容 / Continue 未产出非空白续写 | `"LLM_002"` | `"模型服务无有效响应"` | 无 | `ask:558–561`；Continue `ask:318–323` |
| 落库异常 `gerr!=nil` 或代际守卫拒绝 `applied=false` | `"INTERNAL"`（字符串字面量，不在 `errcode.go` 常量表） | `gerr.Error()`；或固定文案 `"生成状态已变更，本次生成结果未保存，请刷新会话查看最新内容"` / `"...本次续写结果未保存..."` | `gerr` 分支**无**；`applied=false` 分支**有**（目标消息 ID，非新落库行） | `ask:352–364,457–467,476–478` |

补充上游错误如何变成 `delta.Err` 的代码依据：`oa:235–246` 在 `stream.Recv()` 返回**非 `io.EOF` 且 `ctx.Err()==nil`** 时向 `ch` 发送 `ChatDelta{Err: classifyErr(...)}`；若 ctx 已取消或错误是干净 `io.EOF`（含 `[DONE]` 触发的 EOF），provider 直接关闭 channel、不发 `Err`。这也解释了实测：mock 干净关闭连接即使没发 `[DONE]` 也会被当成正常 EOF（见 §5 脚注）。

### 1.4 SSE 建立之前的普通 HTTP JSON 错误（不是 SSE）

在 `writeSSE` 写出 200 头之前失败时，返回普通 JSON 信封 `{"code":...,"message":...,"request_id":...}`（`internal/httpx/response.go:41–46`）。`FailServiceError` 对 `*ServiceError` 按 `StatusOf(code)` 设 HTTP 状态；非 `ServiceError` 统一 **HTTP 500 `code="INTERNAL"`、`message="服务内部错误"`**（`response.go:58–70`；状态码映射 `internal/httpx/errcode.go:76–130`，未知码默认 500 `errcode.go:125–130`）。

| 层 / 检查 | 触发条件与 HTTP / `code` | 副作用与行号 |
|---|---|---|
| 认证 / 全局限流 / Token scope | `Auth` 401（如 `AUTH_004`/`TOK_002`）；全局限流 429；`RequireTokenWrite` 对 `scope=read` API Token 的非 GET/HEAD/OPTIONS 请求一律 **403 `TOK_003`** | 均在建流前拒绝、无业务落库。挂载：`internal/handler/router_routes.go:59`，scope 判断 `internal/middleware/auth.go:243–255` |
| 首登强制改密 | 未完成改密访问非白名单接口：**403 `AUTH_007`** | 中间件 `RequirePasswordChanged` 挂在 `router_routes.go:74`；精确码值为 `"AUTH_0"+"7"`=`"AUTH_007"`（`errcode.go:21`；`router_routes.go:72` 注释写成 `AUTH_07` 是旧注释笔误） |
| 问答专用限流 | `Ask`、`Regenerate`、`Continue` 各自挂 `NewRateLimiter(10, time.Minute).Handler(UserKey)` → **HTTP 429 `RATE_LIMITED`** | 路由：`router_routes.go:232,234,236`。**三处分别 new 了三个独立实例**，`RateLimiter.buckets` 是实例内 map、固定窗口（`internal/middleware/ratelimit.go:29–43,64–72`），且未使用 Redis 配置 limiter——因此是**每路由、每 API 进程、每用户独立 10 次/分钟固定窗口**（不是三接口共享额度）。QA 测第 11 次 429 应单接口集中连发，或另换用户验证隔离 |
| Ask handler 绑定与显式模型校验 | JSON 绑定失败 422 `VALIDATION_FAILED`（`hchat:204–206`）；空串/纯空白 422（`ask:37–40`）；>4000 rune 422（`ask:41–43`）；显式 `model_entry_id>0` 解析失败透传对应 `ServiceError`（如 `MODEL_001` 422 / `NOT_FOUND` 404） | Ask 的显式模型校验在 user 消息落库**之前**（`ask:44–51` 先于 `53–60`），故这些非 200 不会写入提问。`model_entry_id` 为 `0` 或负数被当作未指定（`ask:45` 的 `>0` 判断） |
| Regenerate 同步前置校验 | 消息不存在 404 `NOT_FOUND`；非 assistant 422；无权限/他人会话 404；目标前找不到 user 提问 422；显式模型错误透传；抢占失败（正在生成/续写）422；DB 异常非 `ServiceError` 500 `INTERNAL` | `ask:81–117,177–185`；抢占在返回事件 channel 前已完成，成功后 `gen_version` 已 +1、`continuing=true`（`repo:335–370`），不创建新消息 |
| Continue 同步前置校验 | 同上 404/422；`m.Interrupted==false` 直接 422；并发 Continue 或正在重生成导致 `ClaimMessageForGeneration(..., true)` 失败 422；抢占成功后重读 `fresh` 失败：用 `WithoutCancel` 释放占位并返回对应非 200 错误 | `ask:128–174`（`fresh` 读取失败释放：`ask:170–172`）；抢占条件 `repo:335–360`（行锁内检查 role、`requireInterrupted` 要求 `interrupted=true`、`continuing` 未超时） |
| 抢占成功后异步首阶段错误 | HTTP 已是 200 SSE，事件为 `error`（`MODEL_001`/`RETRIEVAL_001`/`LLM_001` 等） | 见 §1.3 前三行。**Ask 的 user 消息已在进入 `askCore` 前落库**（`ask:53–60,70`），所以异步默认模型解析失败/检索失败时提问仍在 DB、无 assistant 消息；Regenerate/Continue 原文不动但占位稍后由 defer 释放（注意 §0-8 释放时序） |

---

## 2. Ask / Regenerate / Continue 实际事件序列与落库总表

下表为**在线未断开**的帧序列（均允许插入 `ping`；`citations?` 仅 `len(cites)>0` 时发一次）。每次检索 `chatTopN=5`（`svc:19`），历史取最近 `chatHistoryTurns+2 = 10` 条（`svc:18`；`ask:283,420,422`）。

| 入口与分支 | 事件序列（不含穿插 `ping`） | 最终终态 | 落库正文 / `interrupted` / `continuing` | `message_citations` 与反馈 | 代码行号 |
|---|---|---|---|---|---|
| **Ask 正常有命中且模型输出有效 `[n]`** | `delta* → citations → done`（若正文无任何有效 `[n]`，则 `citations` 省略，为 `delta* → done`） | `done{message_id, prompt_tokens, completion_tokens}` | user 消息在 SSE 前先插入（`ask:53–60`）；assistant **新插一行**，`content` 为各 delta 拼接后 `TrimSpace` 的文本（`ask:538,563,471–475`），`interrupted=false`、`continuing=false`（新行默认零值，插入分支未显式设 `Continuing`） | 单事务写入正文 + 有效引用（`repo:435–445`）；`source_index` 为原命中序号、`seq` 重排；新回答无旧反馈清理需求（`clearFeedbacks=false`） | `ask:53–70,417–438,482–487,507–570`；`repo:395–447` |
| **Ask 零检索命中**（`s.search != nil && len(hits)==0`） | `delta(noRetrievalAnswer) → done`（无 `citations`） | `done` | 新插 assistant 固定文案 `"知识库中没有找到与这个问题相关的内容。请换个说法再试，或确认相关文档已经上传并完成索引。"`，`interrupted=false`（取调用 `persist` 时的 `ctx.Err()!=nil`） | `cites=nil` → 0 行引用；聊天模型 **0 次调用**（但检索前 query 向量/混合检索已执行；若开启查询改写，改写可能在零命中前调过 chat，见 §6 注） | `ask:491–495,577`；默认 `QUERY_REWRITE_ENABLED=false` 在 `internal/config/config.go:338` |
| **Regenerate 正常成功**（`replaceMsgID>0`） | 无首帧 `reset`：`delta* → citations? → done` | `done{message_id: 原ID, ...}` | 不新建消息；事务内**原地替换**目标 assistant `content`（`TrimSpace` 后新答案）、`interrupted=false`、`continuing=false`、`continuing_at=NULL`、tokens、`model_entry_id`、`prompt_version="v4"`（常量 `prompt:19`） | 同事务先删后插引用（`repo:424,453–460`）；**同事务删除该消息全部点踩反馈**（`clearFeedbacks=true`） | `ask:111–118,401–404,448–469,482–487`；`repo:410–431,453–460`；`prompt:19` |
| **Continue 正常成功**（原 `interrupted=true` 且续写出非空白、流正常结束） | `delta*`（**仅新续写片段**）`→ citations? → done` | `done{message_id: 原ID, ...}` | 同一条消息更新为 `oldContent + TrimLeft(新续写, " \t\r\n")`（`ask:331–335,340`），`interrupted=false`（`ask:338`）、`continuing=false`、`continuing_at=NULL`、`prompt_version="v4-continue"`（`ask:347`；`prompt:22`） | 用合并全文对**本次新检索 hits** 重算并整体替换引用；**保留旧点踩反馈**（`clearFeedbacks=false`） | `ask:160–174,272–289,307–313,331–350,365–374`；`prompt:22,132–181`；`repo:410–431` |

注释偏差提醒：`hchat:180` 写“依据不足时正常输出说明文字，不发 citations 直接 done”，代码里只有检索零命中固定文案保证不发 citations；若检索有命中、模型自述依据不足且没写 `[n]`，`cites` 也为空、不发 `citations`（`ask:482–485`）——结果序列同样是 `delta* → done`，但文案由模型生成而非固定常量。

---

## 3. `reset` 唯一触发点核对

| 核对项 | 代码事实 | 行号依据 |
|---|---|---|
| 唯一生产点 | `DEV0` 全仓 Go 代码中业务构造 `ChatEvent{Type: "reset"}` 的位置**只有 `ask:510`**。其余 `"reset"` 出现处为：handler 序列化分支 `hchat:418`、MCP 消费分支 `mcp:201`、单测（如 `internal/service/chat_test.go:1351`、`internal/mcpserver/review_fix_test.go:28`）。服务层常量/类型注释 `svc:29` 只是类型说明 | `ask:508–513`；`hchat:418–420`；`mcp:201–205` |
| 精确触发条件 | 循环 `for attempt := 0; attempt < chatMaxAttempts; attempt++`（`ask:507`）进入 `attempt > 0` 分支（`ask:508`），且 `emit(ChatEvent{Type:"reset"})` 未被 ctx 取消打断（`ask:510–512`）。而能进入下一轮 `attempt` 的唯一路径是 `ask:564–566` 执行 `continue`：`ctx.Err()==nil && attempt < chatMaxAttempts-1 && hasOutOfBoundsCitation(answer, len(hits))` 全为 true | `ask:507–513,564–566`；`chatMaxAttempts=2` 于 `svc:21` |
| 在帧序列中的位置 | `reset` 写在**下一次循环开头**（`ask:508–513`），不是在 `continue` 之前（`ask:565` 注释“发 reset 后重新生成”是意图描述）。因此线上顺序严格是：第 0 轮已发出的 `delta*` → `reset` → 第 1 轮开始后的帧 | `ask:508–514,530–535,564–566` |
| 数量上限 | 最多 **1 次**。`chatMaxAttempts=2` 时 `attempt` 只会取 `0,1`；第 1 轮末 `attempt < chatMaxAttempts-1` 为 `1<1=false`（`ask:564`） | `svc:21`；`ask:507,564` |
| 越界判定口径 | `hasOutOfBoundsCitation` 复用 `citationRefNumbers`：先剔除围栏代码块与行内代码（`cit:92–93,107–155`），再用正则 `\[(\d+)\]` 提取并 `strconv.Atoi`（`cit:87,93–100`）。判定逻辑：无数字串 → false；`len(hits)==0` 且有数字串 → true（`cit:191–193`）；否则比较去重后的编号个数与过滤掉 `<1` 或 `>len(hits)` 后的有效编号个数是否不等（`cit:194–198`）。`[0]` 越界；`[01]` 解析为 1 合法；`[-1]` 因负号不匹配 `\d+` 被忽略（不会触发越界）；整数溢出 `Atoi` 失败的串被丢弃（`cit:97`）；未闭合围栏从 ```` ``` ```` 到文末全部被当代码剔除（`cit:121–127`） | `cit:87–198`（剔除区间 `107–155`） |
| 不发 `reset` 的场景 | 用户主动 Regenerate 或 Continue；零命中固定文案；回答无越界引用或编号只在代码块/行内代码里；`ctx.Err()!=nil`（`ask:564` 短路）；第 0 轮流中出错走 `streamErr` 分支（`ask:545–557` 在 `564` 前 return）或空内容走 `LLM_002`（`ask:558–562` 先 return） | `ask:491–495,538–562,564` |
| 特殊组合：第 0 轮越界后第 1 轮建流失败 / 空流 | `reset` 已经在 `attempt=1` 开头发出，随后若第 1 轮 `ChatStream` 返回 `serr`，序列为 `delta*(第0轮) → reset → error LLM_001`（无第 1 轮 delta、无 DB 保存）；若第 1 轮空流则为 `delta* → reset → error LLM_002`。若第 1 轮在客户端仍在线时上游流中途 `streamErr` 且非空白，序列为 `delta* → reset → delta*(残段) → error LLM_001(message_id)`，落的是**第 1 轮 partial**（不回到第 0 轮） | `ask:508–517,538–561` |

---

## 4. `chatMaxAttempts=2` 时第二次仍越界的落库现状

### 4.1 代码路径逐步追踪

1. 第 0 轮 `attempt=0` 流正常结束、非空白、`ctx.Err()==nil` 且 `hasOutOfBoundsCitation(answer, len(hits))` 为 true：`ask:564` 条件满足，执行 `continue`（`ask:566`），**本轮未调用 `persist`**（第一次坏答案不落库、不写 `message_citations`）。
2. 第 1 轮 `attempt=1` 开头发一次 `reset`（`ask:508–513`），用**完全相同的 `sys` 和 `prompt`** 再调 `s.streamer.ChatStream`（`ask:514`；`sys`/`prompt` 构造于 `ask:499–500`）。
3. 第 1 轮流正常结束且非空白后，到 `ask:564`：`attempt < chatMaxAttempts-1` 即 `1 < 1` 为 **false**——即使 `hasOutOfBoundsCitation` 仍为 true，也**不再 continue、不报 error**，直接走到 `ask:568–569`：
   `persist(answer, citationsOf(answer, hits), pt, ct, ctx.Err()!=nil, ctx.Err()==nil)`（在线时 `interrupted=false, notifyDone=true`）。
4. `citationsOf`（`cit:44–56`）内部调用 `parseCitationRefs(answer, len(hits))`，在 `cit:171–172` 把 `num<1 || num>len(hits)` 的编号**静默 `continue` 丢弃**，只对保留的有效编号生成 `{Seq: i+1, SourceIndex: ref}`（`cit:47–53`）。正文本身不做清洗，`answer` 原样传给 `persist`。
5. `persist`（`ask:444–489`）单事务调用 `SaveGeneratedMessage` 写入正文和**已过滤的引用**，成功后才按 `len(cites)>0` 决定发不发 `citations`，然后发 `done`（`ask:482–487`）。若保存时报 DB 错或代际拒绝则发 `error INTERNAL`（`ask:457–467`），此时不会发 `done`。

### 4.2 第二次仍越界结果对照表（含临时探针实测结果）

下表结果已在 `/tmp` 的 `DEV0` 导出副本用现有 `fakeConvStore`/`fakeChatStream` 跑临时 Go 探针验证（探针文件测试后已删除，未改工作区代码）：

| 子情形 | SSE 帧序列（不含 `ping`） | `messages` 表正文 / 状态 | `message_citations` | 点踩反馈 | 实测/代码证据 |
|---|---|---|---|---|---|
| **第二次只输出越界（如 `"坏2 [999]"`）— Ask** | `delta* → reset → delta* → done`（**无 `citations` 帧、无 `error` 帧**） | 新建 assistant 行，`content="坏2 [999]"`（含悬空 `[999]`），`interrupted=false`、`continuing=false` | **0 行**（999 被 `cit:171` 过滤，`len(cites)==0` 使 `ask:483` 不发 `citations`） | 新行无反馈 | 探针实测输出：`types=[delta reset delta done] content="坏2 [999]" interrupted=false detailCites=0 calls=2`，`done.MessageID` 等于该行 ID |
| **第二次混有有效与越界（如 `"bad2 [999] [1]"`，hits≥1）— Ask** | `delta* → reset → delta* → citations → done`（`citations.items` 只含 `[1]` 对应项，`seq=1, source_index=1`） | 新行 `content` 原样含 `[999]` 与 `[1]`，`interrupted=false` | 仅 1 行（`source_index=1`），无 `source_index=999` 的行 | 新行无反馈 | 代码：`cit:45–54,171–178`；`ask:483–486`。探针实测 `delta reset delta citations done` |
| **第二次只输出越界或混越界 — Regenerate** | 同上两种（由第二次是否有有效引用决定 `citations` 有无） | **旧好答案被覆盖**为第二次坏答案，`interrupted=false`、`continuing=false`、`prompt_version="v4"` | 旧引用被删除并替换为第二次答案过滤后的引用 | **旧点踩被全部删除**（`ask:456` 传 `clearFeedbacks=true`，`repo:427–431`） | 探针实测：原 `"GOOD [1]"` 有反馈，两次输出 `[999]`/`[999] [1]` 后，帧为 `delta reset delta citations done`，`content="bad2 [999] [1]"`、`interrupted=false`、`feedbackNil=true`。**原好答案和旧引用不会保留** |

### 4.3 与硬不变量直接相关的两个扩展事实（产品签署时需一并明确范围）

1. **`source_index` vs `seq` 对齐公式**：正文里的 `[n]` 是原始资料编号（`cit:17`），映射到引用项的 **`source_index`**（`cit:50`）；`seq` 是有效引用首次出现顺序的 `1..len(cites)` 稠序号（`cit:15,49–50`）。因此针对 `done` 成功落库的无悬空不变量，可执行断言应写成：
   - 对 `cit:92–103` 的 `citationRefNumbers`（剔除代码块/行内代码后的 `\[(\d+)\]` 且 `Atoi` 成功）得到的每个非重复 `n`：`n >= 1` 且存在一条引用项满足 `source_index == n`（注意 `source_index=0` 是历史老数据兼容值，`cit:18`）；
   - 引用项的 `seq` 集合恰为 `{1,2,...,len(items)}`，且按正文首次引用顺序排列；
   - 历史接口 `GET /api/v1/conversations/{c}` 返回的 `messages[].citations` 与落库 `message_citations` 一致（`svc:348–360` 转换），SSE `citations` 帧若发出则与成功提交的 `cites` 同源（`ask:336,350` 与 `371–372`；`ask:484`）。
   若错用 `seq` 集合去包含正文 `n`，当正文只引用了 `[2]` 时会得到 `seq={1}`、`source_index={2}` 而误判失败。
2. **中断 partial 也可能含完整越界 `[n]`**：`streamErr` partial 落库（`ask:551`）与客户端断连非空白 partial 落库（`ask:569`）都不经过 `hasOutOfBoundsCitation` 拦截，直接 `citationsOf` 过滤引用。探针实测 partial=`"partial [999]"` 上游中断后落库为 `interrupted=true`、正文含 `[999]`、引用 0 行，SSE 为 `delta → error LLM_001(message_id)`。
   - 若产品把不变量限定为“终态成功落库（`done` 完成、`interrupted=false`）的 assistant 正文”，以上 partial 属于 `interrupted=true` 可续写状态，需明确排除或另定清洗策略；
   - 若产品希望所有已结束生成的 assistant 正文都无悬空编号，方案 A/B 仅改 `ask:564–569` 不够，还需处理 `ask:551`（流中断 partial）和 `ask:569`（取消 partial）。这一点请在 D4 一并确认。

### 4.4 给 D4 产品方案 A / B 的现状影响清单（供决策，不预选）

| 对比维度 | 现状（不改） | 计划选项 A：第二次仍越界不落坏答案、发 `error` | 计划选项 B：清洗无效编号后落库 |
|---|---|---|---|
| 第二次越界 SSE | `... reset → delta* → [citations] → done` | 需决定在 attempt=1 校验失败后发什么 `code`（现有字面量 `LLM_002` 在 `errcode.go:66`，也可新码；需产品定），且注意 attempt=1 的 `delta` 已经流出（见 §7.4 MCP 陷阱） | `... reset → delta*(原始未清洗增量) → citations? → done` 或清洗后重发（若只在落库时清洗，**SSE `delta` 已流出的无效 `[n]` 与最终落库正文不一致**——方案 B 若保持实时流式，必须明确前端/客户端如何对齐或重发 `reset` 后清洗文本） |
| Ask 第二次越界落库 | 落坏正文 + 有效子集引用 + `done` | 不写 assistant 坏答案；user 提问仍在（`ask:53–60`） | 落清洗后正文与过滤后引用，`done`；需同步清洗流内已发标记或约定客户端以 `done` 后历史为准 |
| Regenerate 第二次越界 | 覆盖原好答案、替换引用、清旧反馈、发 `done` | 早 return 不调用 `persist`，走 `stopLease(false)`（`ask:223–227,403`），原正文/引用/反馈自然不动（现成机制已具备）；只需在 `persist` 前加拒绝分支并 emit `error` | 覆盖为清洗后答案，正常清理旧反馈并发 `done`（沿用 `ask:450–468`） |
| `seq`/`source_index` 不变量 | 仅对 `interrupted=false` 且非二次越界答案成立；二次越界与含越界 partial 均不成立 | 天然满足（坏答案不落成功态）；是否覆盖 partial 见 §4.3 | 清洗语法必须与 `cit:87–155` 完全同源（含代码块/行内代码/未闭合围栏规则），否则会误删代码示例 `[99]` 或漏清 |

---

## 5. 客户端断开 / 上游中断 / 空流 / fencing 落库矩阵

### 5.1 阅读矩阵前必知的四个底层行为

1. **“非空”阈值是 `TrimSpace` 后非空，不是原始字节非空**：`askCore` 在 `ask:538` 执行 `partial := strings.TrimSpace(sb.String())`，后续判空、落库都用这个 `partial`（`ask:541,549–551,558,563`）。因此模型只吐了空格/换行（例如 `" "`）就断连或断流，按“零非空白正文”处理，**不落库**（尽管空格 delta 可能已经发给过在线客户端）。
2. **落库脱离取消与超时**：所有保存走 `context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)`（`ask:18–19,349,445`），所以断连后 partial 写库不会因 ctx 取消立即失败；对应单测保护在 `internal/probe/service_and_admin_test.go` 与 `internal/service/chat_test.go:832–854`。
3. **`interrupted` 与 `notifyDone` 在调用 `persist` 的参数位置一次性求值**：`ask:494` 与 `ask:569` 在调用瞬间读取两次 `ctx.Err()`。若客户端在 persist 开始**之前**已断开，则 `interrupted=true, notifyDone=false`；若在 persist 的最多 5s 写库**期间**才断开，参数已捕获为 `interrupted=false, notifyDone=true`，提交后 service 仍向缓冲 channel 发 `citations`/`done`（但 HTTP handler 已在 `hchat:394–395` 因 ctx 取消退出，断连客户端收不到）——这就是 `internal/service/chat_test.go:847` 注释“done/citations 是否发出与断开竞速”的根因。
4. **`gen_version` 抢占即 +1，失败释放不回滚版本号**：`ClaimMessageForGeneration` 在 `repo:361–365` 设置 `gen_version=old+1, continuing=true`；`ReleaseGeneration`（`repo:383–387`）只把 `continuing=false, continuing_at=NULL`，**不减小 `gen_version`**。所以失败/取消后 `gen_version` 会比原来 +1、`continuing=false` 是正常状态。心跳与释放都按 `(id, gen_version, continuing=true)` 过滤（`repo:376–386`），旧代际的 `stopLease(false)` 不会误释放新代际的占位。

### 5.2 主矩阵（mock 触发模式与状态断言一一对应）

记 `P` = `TrimSpace(累计 delta)`。凡写“客户端实收 EOF（无终态）”均指客户端主动 close/断开后观察自身 socket，符合计划 E-04 客户端对主动 close 的定义；服务端后台仍可能继续完成 partial 落库与占位释放，断言 DB 时用带超时的轮询收敛。

| # | 入口 × 场景（E-03 mock 模式） | 在线未断开时的帧序列（断连列已注明） | assistant 正文与 `interrupted` / `continuing` | `message_citations` / `feedbacks` | 代码行号 |
|---|---|---|---|---|---|
| M1 | **Ask × 首 token 前客户端取消**（`pretoken-stall` 期间客户端 close，或首 delta 前 cancel） | 客户端已断开：实收 EOF、无 `done/error`；handler `hchat:394–395` 退出 | **user 提问消息保留**（SSE 前已写入 `ask:53–60`）；**不新增 assistant 行**（`ask:541–544`） | 无新引用/反馈写入 | `ask:53–60,532–544`；`hchat:394–395` |
| M2 | **Regenerate × 首 token 前客户端取消** | 客户端实收 EOF 无终态 | 目标行原 `content`、原 `interrupted` 完全不改；`gen_version` 已 +1，`continuing` 经 `WithoutCancel` 释放为 `false`（defer 在关 channel 前执行） | 原引用、原点踩反馈均保留 | `ask:111–118,397–404,538–544,218–227`；`repo:383–387` |
| M3 | **Continue × 首 token 前取消 / 0 字 / 纯空白续写** | 若纯空流/纯空白且客户端仍在线：`error LLM_002`（若流同时带非取消 `streamErr` 则 `error LLM_001`），均无 `message_id`；若客户端取消：实收 EOF | 因 `TrimSpace(sb)==""` 在 `ask:315` 提前 return，**原文、`interrupted=true` 状态完全不改**（仍可 Continue）；`gen_version` +1，`continuing` 在 defer 中稍后释放 | 原引用不变；反馈保留 | `ask:258–260,296–325,315–325`；`repo:383–387` |
| M4 | **Ask × 非空白 delta 后客户端取消**（非零命中 LLM 分支） | 客户端断开前已收到若干 `delta`；close 后实收 EOF（无 `done/error`） | 用 `WithoutCancel` 新建 assistant 行，落 `content=P`，`interrupted=true`、`continuing=false`（前提：断开发生在 `ask:569` 求值后或已捕获 `ctx.Err()!=nil`；写入期间才断开见 §5.1-3 竞态） | DB 写入 `citationsOf(P, hits)` 过滤后的有效引用（**即使客户端没收到 `citations` 帧，DB 也可能有引用行**）；无反馈清理 | `ask:530–538,541,563–569,444–481`；`repo:435–445`；客户端断开 `hchat:394–395` |
| M5 | **Regenerate × 非空白 delta 后客户端取消** | 已收部分 `delta` 后客户端 close，实收 EOF | **覆盖目标行**为 `P`，`interrupted=true`、`continuing=false`、`prompt_version="v4"` | DB 引用替换为 `P` 的有效引用；**旧点踩反馈被清空**（`clearFeedbacks=true` 在 `ask:456` 对 partial 保存同样生效） | `ask:450–468,538–544,569`；`repo:410–431` |
| M6 | **Continue × 非空白续写后客户端取消** | 已收续写 `delta` 后 close，实收 EOF；service channel 内可能因缓冲竞态出现 `citations`/`done` 或 `error`，但 HTTP handler 已退出无人消费 | 落 `combined = oldContent + TrimLeft(sb, " \t\r\n")`，`interrupted=true`（`ask:338`）、`continuing=false`（`repo:413`），可再次 Continue | DB 引用按 `combined` 对当前 `hits` 重算替换；反馈保留（`ask:350` 传 `false`） | `ask:299–313,331–351,365–374`；真实 provider 在 ctx 取消时抑制 `delta.Err`（`oa:237–246`）所以通常 `streamErr=nil` 走 `371–374`；若取消前已收到 `streamErr` 则走 `366–368` |
| M7 | **Ask / Regenerate / Continue × 首 token 前 `ChatStream` 建流失败**（mock HTTP 500 或建流连接失败，`ctx` 未取消） | `error LLM_001`（`message=serr.Error()`，**无 `message_id`**），其后 EOF；无 `reset`、无 `citations`、无 `done` | Ask：user 提问已落库，无 assistant 新行；Regenerate/Continue：原 `content`、原 `interrupted` 不变；Regenerate/Continue `gen_version` +1，`continuing` 在 `error` 发出**之后**由 defer 释放（`stopLease` 用 `WithoutCancel` 5s） | 原引用与反馈均不动 | `ask:514–517,291–294,223–227,397–404,258–260`；`hchat:405–406`；provider `oa:223–227` |
| M8 | **Ask / Regenerate / Continue × 首 token 前上游秒断（已建流 200，流立即给非取消错误零正文）** | `error LLM_001`（`streamErr.Error()`，无 `message_id`），无 `done`（区别于 M9 的 `LLM_002`） | 三入口均不落新 assistant / 不覆盖目标；Regenerate/Continue 原文与 `interrupted` 保持原值、占位稍后释放 | 原引用/反馈不变 | Ask/Regen `ask:545–555`（`partial==""` 跳过 `551` persist，`554` emit）；Continue `ask:315–324` |
| M9 | **Ask / Regenerate / Continue × `empty-stream`（正常 `[DONE]` EOF 但无非空白正文）** | `error LLM_002`（`"模型服务无有效响应"`，无 `message_id`）；无 `reset` | 同 M8：不新建、不覆盖；Continue 原 `interrupted=true` 保留；Regenerate/Continue `continuing` 稍后释放 | 原引用/反馈不动 | `ask:538,558–561`；Continue `ask:315–323`；provider `[DONE]`→EOF 于 go-openai `stream_reader.go:100–103` 与 `oa:237–246` |
| M10 | **Ask × 非空白后上游中断**（`midstream-error` 已输出非空白再报错） | `delta* → error LLM_001`（带 `message_id`=新 assistant ID），**无 `citations`、无 `done`**（`persist` 的 `notifyDone=false` 于 `ask:551`） | 新插 assistant 行 `content=P`、`interrupted=true`、`continuing=false`。**先提交落库后发 `error`**（`persist` 同步返回 `savedID` 后才 `emit`），因此收到 `error` 立即调历史 GET 能读到同一 `message_id` 的该行 | DB 已写入 `citationsOf(P)` 的有效引用（虽然 SSE 无 `citations` 帧）；历史 GET 可见 | `ask:545–555,470–489`；`repo:435–445`；历史读取 `svc:321–370`；单测佐证 `internal/service/chat_test.go:857–875` |
| M11 | **Regenerate × 非空白后上游中断** | `delta* → error LLM_001`（带 `message_id`=目标 ID），无 `citations`、无 `done` | **目标行被覆盖**为 `P`，`interrupted=true`、`continuing=false`；落库提交在 `error` 之前完成（`ask:551` → `554`） | 引用替换为 `P` 的有效引用；**旧点踩反馈被清空**（`ask:456`）；收到 `error` 立即可在历史读到新 partial | `ask:450–469,545–555`；`repo:410–431`。临时探针实测 PROBE3：`delta,error`、`content="partial [999]"`、`interrupted=true`、反馈已删、`error.message_id` 正确 |
| M12 | **Continue × 非空白后上游中断** | `delta*(续写片段) → error LLM_001`（带 `message_id=原ID`），无 `citations`、无 `done` | 同一条消息落 `oldContent + TrimLeft(sb," \t\r\n")`，`interrupted=true`、`continuing=false`；`SaveGeneratedMessage` 已提交且 `finalized=true`（`ask:365`）后才发 `error`，故收到 `error` 立即查历史可见新内容、立即再次 Continue 不会因本占位 422（新抢占已可拿） | 引用按 `combined` 对本次 `hits` 重算替换（旧 `[1]` 可能改指新命中）；反馈保留 | `ask:331–370`；`repo:410–431`。临时探针实测 PROBE4：`content="旧文 [1]续文 [999]"`（`TrimLeft` 去掉了续写前导两个空格，直接拼接）、`interrupted=true`、引用指向新命中 `DocumentID=99`、反馈保留 |
| M13 | **Regenerate / Continue × fencing 拒绝（`SaveGeneratedMessage` 返回 `applied=false`）** | 客户端仍在线：恰一个终态 `error INTERNAL`（固定文案含“未保存，请刷新会话查看最新内容”，带 `message_id=目标ID`），**无 `done`**；若已断连实收 EOF | 迟到正文**完全不写库**（`repo:407–409` 在更新前 return，事务无写入）；目标行的当前新正文/新状态来自最新 `gen_version` 持有者 | 新引用、新反馈不被旧代际清除（`repo:407` 在 `424–431` 之前拦截）；旧代际 `stopLease(false)` 的 `ReleaseGeneration` 因 `gen_version` 不等是 no-op（`repo:385`） | `ask:356–364,461–467`；`repo:398–409,427–431,383–386` |
| M14 | **任一入口 × `SaveGeneratedMessage` 返回 DB 错误 `gerr!=nil`** | 客户端仍在线：终态 `error INTERNAL`（`gerr.Error()`，**无 `message_id`**），无 `done` | 事务回滚（`repo:397` 闭包报错，GORM Transaction 回滚），正文/引用无部分提交；Regenerate/Continue `finalized` 保持 false，defer 释放自身占位（不影响已抢占新代际） | 引用与反馈在同一事务内回滚，不变 | `ask:352–355,457–460,476–479`；`repo:397–447` |

补充特殊分支——**零命中固定文案与断连重叠**：`ask:492–495` 的零命中分支**没有** `ask:541` 那样的“首 token 前取消不 persist”守卫。它先 `emit(delta)`（若 ctx 已取消，缓冲 channel 仍可能收下该 delta），然后无条件调用 `persist(..., ctx.Err()!=nil, ctx.Err()==nil)`。因此若客户端在检索已返回零命中、固定文案处理窗口内断开，固定文案**仍会落库**（`interrupted` 取调用瞬间 `ctx.Err()!=nil`），而不是像 LLM 分支那样首 token 前不落库。正常客户端在线时就是 §2 的 `delta → done`（`interrupted=false`）。

---

## 6. 历史定位与送入 mock 的 prompt 边界（供 E-03 ring buffer 断言）

1. **送给 `ChatStream` 的 OpenAI 消息结构**：`OpenAIProvider.ChatStream` 固定组装两条消息：`[{role:"system", content:req.System}, {role:"user", content:req.Prompt}]`，`stream=true`，`stream_options.include_usage=true`（`oa:205–215`）。因此 mock ring buffer 里 `system` 字段对应 `req.System`（含 `【资料】` 块 `[1]`..`[N]` 与 `<context id="i">`，`prompt:39–54`），`prompt` 字段对应 `req.Prompt`。
2. **Ask 的历史**：`ask:421–422` 调 `LastMessages(c.ID, 10)`（repo 按 `id DESC LIMIT 10` 再反转为升序，`repo:291–298`），包含刚落库的当前 user 提问。`historyLines` 后由 `trimCurrentQuestion` 在末尾一行等于 `"用户: "+TrimSpace(question)` 时去掉该当前提问（`prompt:58–70,76–80,98–107`），再由 `renderPrompt` 以 `【提问】\n<question>` 渲染一次（`prompt:111–123`）。注意 `LastMessages` 查询错误被 `_` 忽略（`ask:422`）。
3. **Regenerate 的历史与提问（P1-2）**：提问取 `UserMessageBefore(convID, messageID)`，SQL 条件严格 `role=user AND id < messageID ORDER BY id DESC` 取第一条（`repo:303–310`；调用 `ask:99,177–186`），目标前无 user 消息返回 422。历史取 `LastMessagesBefore(c.ID, messageID, 10)` 严格 `id < messageID`（`ask:420`；`repo:315–322`），`historyLines(history, replaceMsgID)` 再跳过 `ID==replaceMsgID`（`prompt:61–63`），最后 `trimCurrentQuestion` 去掉作为历史末行的原提问（`prompt:79,104–106`）。因此**目标回答之后（`id > messageID`）的用户/助手消息不会进入 `prompt`，也不会作为原提问传给 `question`**。检索侧若走 `ChatContextSearcher`，传入 `chatTurns(history, replaceMsgID)`（`ask:429–430`；`chatTurns` 配对跳过 `skipMessageID` 见 `internal/service/query_rewrite.go:100–115`），同样是 `id < messageID` 的子集。
4. **Continue 的历史与 `fresh` 正文（P1-2）**：抢占成功后**重读 `fresh`**（`ask:167–174`），传给 `continueCore` 的是 `fresh`（`ask:174`）而非抢占前快照 `m`；续写基底 `partial` 参数用的是 `fresh.Content`（`ask:285`）。提问同样取 `UserMessageBefore`（`ask:148,177–186`）；历史取 `LastMessagesBefore(c.ID, m.ID, 10)`（`ask:283`，错误同样被 `_` 忽略），`trimCurrentQuestion` 在 `prompt:133` 去掉末行原提问；prompt 含 `【提问】` + `【已生成但因连接中断的回答（末尾）】`（末尾最多 2000 rune，`prompt:24–26,132–181`）+ `【续写要求】`。因此 ring buffer 里断言 Continue 基底应查 `fresh.Content` 尾部是否出现在 `prompt` 的对应段落、以及目标后消息标记是否缺失。
5. **预算裁剪**：`promptBudgetRunes=16000`、`promptOverheadRunes=64`（`prompt:29–34`），先扣 system 与提问长度，历史放不下时从最旧行开始丢弃（`prompt:80–95`）。测试 P1-2 时控制历史文本短小（总长远小于预算）即可稳定断言目标前后标记的包含/排除，不受裁剪干扰。

---

## 7. MCP 对 `reset` 与终态 / 超时 / 错误的消费逻辑

### 7.1 调用链、鉴权与传输形态（不是进程内直接调 `ChatService`）

- `/api/v1/mcp` 挂载：`router_routes.go:338–344`，中间件依次 `featureGate(service.FeatureMCP)` → `middleware.MCPAuth` → `gin.WrapH(mcpserver.NewHTTPHandler(...))`。`MCPAuth`（`internal/middleware/mcp_auth.go:17–30`）只接受 `Authorization: Bearer wpk_...`（拒绝 JWT），校验 token 有效/未吊销，失败返回 **401 `TOK_002`** JSON 信封。
- Streamable HTTP 配置：`mcph:101–108` 设 `Stateless: true`、`JSONResponse: true`（响应为 `application/json`，**不是 SSE**；GET/DELETE 由 stateless 处理返回 405，`mcph:7–9` 与 `router_routes.go:339`）。因此黑盒直接 POST `tools/call` 断言 JSON-RPC body 中的 `result.isError` 与 `result.content[].text`，或按 MCP SDK `CallTool` 返回 `res.IsError` 断言（现有测试 `internal/mcpserver/http_test.go:82–105` 即此模式）。
- 工具层通过 `HTTPClientResolver` 从每次请求 `req.Extra.Header` 提取调用者 `Bearer wpk_` 构造 `NewClient(selfURL, token, timeout)`（`mcph:65–79`），权限等于该 token 所属用户；`internal/mcpserver` 包按边界**只 import HTTP 客户端逻辑**、回环调用本进程 `/api/v1`（`mcpc:3–5`）。
- 工具层 handler 返回普通 Go `err` 时，go-sdk `v1.8.0` 会把非 `*jsonrpc.Error` 的普通 error 转成 `CallToolResult`（`IsError=true`，`Content=[TextContent{Text: err.Error()}]`），而不是 JSON-RPC 协议层 error（SDK `server.go:420–433` 与 `protocol.go:337–343`；仓库依赖版本见 `go.mod`）。

### 7.2 `ask` 工具完整调用路径（只有 Ask，没有 MCP 版 Regenerate/Continue）

1. 只注册 4 个工具：`list_kbs`、`search`、`ask`、`get_document`（`mcpt:26–148`，`ask` 在 `mcpt:88–113`）。MCP 的 `ask` **固定走普通提问接口**，不调 `/regenerate` 或 `/continue`。
2. `mcpt:96` 调 `c.Ask(ctx, kbID, question)`；`c.Ask`（`mcp:288–294`）先调 `CreateConversation`（`POST /api/v1/kbs/{kb}/conversations`，`mcp:77–83`）**每次新建一个会话**，再调 `askViaConversation`；残留会话不在 MCP 侧删除（已知取舍，`mcpt:90` 工具描述与 `mcp:287` 注释）。因此一次 MCP `ask` 对 REST 的调用序列是 `POST /conversations(201) → POST /conversations/{id}/messages(SSE)`，后端落 1 个新会话与 1 条 user 提问，若发生越界重试仍只产生 1 条 assistant（服务端最终只 persist 一次，除断连/错误分支外）。
3. `read` scope API Token 注意：`MCPAuth` 本身放行 read token，但 `CreateConversation` 是 `POST`，回环 REST 命中 `RequireTokenWrite` 返回 **403 `TOK_003`**（`router_routes.go:59`；`internal/middleware/auth.go:243–255`）。`c.Ask` 在 `CreateConversation` 阶段直接返回错误、`res=nil`（`mcp:289–291`），不进入 SSE 消费；经 `ask` 工具包装后在 MCP 层表现为 `IsError=true`、文本含 `TOK_003(403)`（`APIError.Error()` 格式为 `"<code>(<status>): <message>"`，`mcpc:49–51`）。所以 AC-11 的 MCP `ask` 正向用例应使用 **`full` scope** 个人 API Token。
4. `askViaConversation` 请求与超时（`mcp:133–170`；`mcpc:24–39`）：
   - POST `<baseURL>/api/v1/conversations/<convID>/messages`，body `{"content":...}`，头带 `Bearer <token>`、`Content-Type: application/json`、`Accept: text/event-stream`（`mcp:140–148`）。
   - 若 `c.timeout > 0`，用 `context.WithTimeout(ctx, c.timeout)` 生成 `rctx`（`mcp:134–139`）；流请求用 `c.streamHC`（`mcp:150–154`），而 `streamHC` 特意**不设 `http.Client.Timeout`**（`mcpc:24–26,37`），避免 `http.Client.Timeout` 触发时 `req.Context().Err()` 仍为 nil 导致超时误判，超时由 `rctx` 统一驱动。
   - HTTP MCP 超时配置来自环境变量 **`MCP_TOOL_TIMEOUT`**（`mcph:32–36`），支持 Go duration（如 `300s`）或纯整数秒（如 `300`），未设/非法/`<=0` 回退默认 **120s**（`DefaultToolTimeout=120*time.Second`，`mcph:29–51`）。独立 stdio 二进制 `cmd/mcp-server` 用 `-timeout` flag（默认环境变量 `WOODPECKER_TIMEOUT`，缺省 120s，`cmd/mcp-server/main.go:27,45`）。
   - 非 SSE 响应（`StatusCode>=300` 或 `Content-Type` 不含 `text/event-stream`）在 `mcp:164–170` 走普通 JSON 错误解析返回 `*APIError`，不会当 SSE 处理。

### 7.3 MCP SSE 分帧与各事件消费表（`mcp:172–285`）

- 扫描器：`bufio.NewScanner(resp.Body)`，单行上限 1 MiB（`mcp:231–232`）。行解析：`event:` 覆盖当前事件名（`TrimSpace`），`data:` 去掉前缀与最多一个空格后**直接 `WriteString` 拼接（多行 `data:` 之间不插入 `\n`**，`mcp:236–239`），`line==""` 触发 `dispatch()`（`mcp:240–250`；`bufio.ScanLines` 会剥掉 `\r`，故 `\r\n` 兼容）。流结束再对残留缓冲调用一次 `dispatch()`（`mcp:253–254`）。服务端单帧 JSON 不换行，所以当前协议完全兼容；QA 自写 E-04 Python SSE 解析器按计划应把多行 `data:` 用 `\n` 拼接，两处差异只需了解不必互抄。
- 每请求局部状态：`result := &AskResult{}`、局部 `answer strings.Builder`、`sawDelta bool`（`mcp:172–178`），不同 MCP 请求间无共享缓冲，天然并发安全。

| SSE 事件 | MCP 消费动作（`mcp:185–229` dispatch） | 对后续 `done` / `error` / EOF 的影响 |
|---|---|---|
| `delta` | `json.Unmarshal` 取 `content` 追加到 `answer`；`sawDelta = sawDelta || d.Content != ""`（`mcp:193–200`）。JSON 解析失败时静默忽略该帧不报错 | 增大 `answer`、置 `sawDelta`，影响后续 `error`/EOF 是否走 partial 分支 |
| **`reset`** | 依次执行 **`answer.Reset()`、`result.Citations = nil`、`sawDelta = false`**（`mcp:201–205`） | 第一版已拼接文本、已收引用、已有非空 delta 标记**全部清零**；后续 `error`/超时判 partial 只看 reset 之后新产生的缓冲（不会把 reset 前第一版当 partial 返回） |
| `citations` | 解析 `items` 并整体覆盖 `result.Citations`（`mcp:206–212`） | `done` 或后续结果携带最近一次 `citations` 帧内容。真实服务端只在成功 persist 后发 `citations`，所以正常越界重试序列中 reset 前本就没有 `citations` 帧，此重置属于协议防御（单测 `review_fix_test.go:27` 专门构造了 reset 前带 citations 的合成序列覆盖该分支） |
| `done` | `result.Answer = answer.String()`，返回 `done=true, err=nil`（`mcp:222–224`）；外层立即 `return result, nil`（`mcp:248–250`） | `result.Partial` 保持零值 **`false`**。忽略 `done` payload 里的 `message_id`/tokens（不读），也不再消费 `done` 之后的任何帧 |
| `error` | 只解析 `code` 与 `message` 两个字段（结构体在 `mcp:214–217`，**不解析服务端可选的 `message_id`**），返回 `*APIError{Status: resp.StatusCode（SSE 下为 200）, Code: ee.Code, Message: ee.Message}`（`mcp:218–221`）。`code` 为空则 `Code:"SSE"` | 外层收到 `derr!=nil`（`mcp:241–247`；EOF 冲刷在 `254–260`）：若当前 `answer.Len()>0` → `finishPartial(derr)` 返回**非 nil `result`**（`Answer=answer.String(), Partial=true`）**和同一个非 nil error**；若 `answer.Len()==0` → 返回 **`nil, derr`** |
| `ping` 或无 `event:` 名的帧 | `case "ping", "":` 忽略（`mcp:225–227`） | 不进入正文；注意 `data:` 已被累积进 builder，若一个 `data: {...}` 后没写 `event:` 就直接空行，会落入 `ev==""` 分支被忽略但 `data` 已清空，不会混入下次事件 |

**EOF（未收到 `done`）与超时统一处理（`mcp:261–282`）**：
- 先算 `cause`：优先外层 `ctx.Err()`，其次 `rctx.Err()`（覆盖 `c.timeout` 到期），再退 `sc.Err()`（`mcp:262–269`）。
- 若 `sawDelta || answer.Len() > 0`（注意这里判断的是原始 `answer.Len()`，不是 `TrimSpace`）：返回 `finishPartial(fmt.Errorf("问答流中断（已返回部分答案，可能不完整）: %w", cause))`（若 `cause==nil` 补默认 cause `"问答流在未收到 done 的情况下结束"`，`mcp:270–275`），即非 nil `AskResult{Partial:true}` + 非 nil error。
- 若 reset 后无有效新内容且 `answer.Len()==0`（`sawDelta` 也 false）：`cause!=nil` 时返回 `nil, fmt.Errorf("问答流中断且未收到内容: %w", cause)`（`mcp:276–278`）；若 `cause==nil` 走到 `mcp:280–281` 返回 `nil, errors("问答流已结束但未收到任何内容")`（除非存在未正常清理的 `result.Citations` 极端边角）。**所以未收到 `done` 时绝不会返回 `Partial=false` 的普通完整答案。**

### 7.4 MCP `ask` 工具最终输出矩阵（`mcpt:96–113` + 上述 client 逻辑）

| 场景 | `c.Ask` 返回值 | MCP `ask` 工具结果（Streamable HTTP JSON 的 `result`） | 调用方能否看到错误码 / 坏答案 |
|---|---|---|---|
| `bad-citation-once`：服务端 `delta*(坏) → reset → delta*(好 [1]) → citations → done` | `res.Answer=第二版好答案`，`Citations=最终引用`，`Partial=false`，`err=nil` | `IsError=false`；`TextContent` = `好答案` +（有引用时）`"\n\n引用："` 及每条 `\n[<ct.Seq>] <路径行号或标题>`（`mcpt:105–111`；注意这里方括号数字用的是 **`ct.Seq`**，不是 `source_index`） | **不含第一版坏文本、不含 `[999]`**。已有单测 `TestAskHandlesResetEvent`（`internal/mcpserver/review_fix_test.go:22–41`）验证 `reset` 后不拼接两版、只留第二版引用；对应服务端重试测试 `TestAskRetriesOnOutOfBoundsCitation`（`internal/service/chat_test.go:1329–1359`） |
| `bad-citation-always`（当前 DEV0 行为） | 服务端第二次仍发 `citations? → done`，MCP 第一次 `reset` 清空后缓冲第二次坏文本，随后 `done` 正常返回 | `IsError=false`、`Partial=false` 概念下的普通文本结果（无 partial 前缀），文本含第二次的 `[999]` | **MCP 调用方完全感知不到越界失败**——根因在服务端 DEV0 发了 `done`（§4），MCP 的 `reset` 只能防拼接、不能识别内容越界 |
| 超时 / 流中断 / EOF 未到 `done`，且当前缓冲有非空 `answer`（含 reset 后新产出的非空文本） | `res` 非 nil、`res.Partial=true`、`res.Answer` 非空，同时 `err!=nil`（`mcp:243–245,270–275`） | `mcpt:97` 条件 `err != nil && (res == nil || res.Answer == "" || !res.Partial)` 为 false，进入 `mcpt:101–111`：返回 **`IsError=false`**，文本 = 固定前缀 `"[提示] 本次回答未完整结束（超时或连接中断，partial=true），以下仅为已生成的部分答案：\n\n"` + `res.Answer` + 可选引用列表 | **错误原因被吞掉，文本里不含 `LLM_001` 或原始 timeout 错误串**（`mcpt:101–111` 没有使用 `err`）！QA 断言 partial 应查该固定 `[提示]...partial=true` 前缀 + 部分文本 + `IsError=false`，不能断言文本含 `LLM_001`。DB 侧 partial 是否已落库由服务端 §5 矩阵决定，MCP 不读 `message_id` 也不回查历史 |
| `error` SSE 帧（如 `LLM_001`/`LLM_002`）且当前缓冲 `answer.Len()==0`（例如 `empty-stream`、首 token 前上游失败；或越界重试前 `reset` 后立刻失败且缓冲已清零） | `res=nil, err=*APIError`（`mcp:218–221,246`） | `mcpt:97–98` 返回 `nil, nil, err` → go-sdk 转 **`IsError=true`**，`TextContent` 为 `err.Error()`，形如 `LLM_002(200): 模型服务无有效响应` | **能看到 `code`**（如 `LLM_001`/`LLM_002`），无 partial 提示前缀，无正文。`error` 里的 `message_id` 被 `mcp:214–217` 丢弃 |
| `pretoken-stall` 持续到 MCP 超时 / 外部 ctx 超时，始终 0 内容 | `answer.Len()==0`，EOF/scan 结束后 `cause=rctx.Err()` → `nil, fmt.Errorf("问答流中断且未收到内容: ...")`（`mcp:276–278`） | **`IsError=true`**，文本含 `"问答流中断且未收到内容"` 与 context deadline 文案（不是 `LLM_001` 格式） | 客户端主动断开上游连接触发服务端 ctx 取消（服务端按 M1/M2/M3 零文本不覆盖处理）。已有 `TestAskClientTimeoutKeepsPartialAnswer` 验证有内容时的 partial 分支（`review_fix_test.go:44–60`） |
| **`reset` 后紧接 `error` 且中间没有新 `delta`（或新 delta 为空串）** | `reset` 已将 `answer.Len()` 归零（`mcp:203`），随后 `error` 走到 `mcp:246` → `nil, derr` | **`IsError=true`**，错误文本含服务端 `code` 与 `message` | **这是 MCP 不泄露被拒绝草稿的安全路径**（见下方方案 A 陷阱） |

**方案 A 与 MCP 的集成陷阱（D4 必须一并决策）**：
- 服务端是在流读完、拼出完整 `answer` 后才调用 `hasOutOfBoundsCitation`（`ask:538,564`）。第 1 次重试（attempt=1）的 `delta` 已经在校验前发给了客户端；如果方案 A 只在第二次越界落库点（原 `ask:569` 前）直接 `emit(error)` 而不清洗已发流，MCP 在 `reset` 之后又已经 `answer.WriteString` 收进了第二版坏文本，`answer.Len()>0`（`mcp:243`），会进入 partial 分支并被 `mcpt:97–111` 包装成 **`IsError=false` + partial 提示 + 第二版坏答案 `[999]`** 返回给 Agent！
- 可选解法供架构/产品选定（本文不代替拍板）：
  1. **服务端拒绝时先发 `reset` 再发 `error`（且 reset 后不再发坏 delta）**：利用现有 MCP `reset` 清空 `answer`（`mcp:201–205`），随后 `error` 时 `answer.Len()==0` 自然走 `IsError=true`（`mcp:246` → `mcpt:98`）。代价是 `reset` 的语义从“重试前清空”扩展为“丢弃当前作废草稿”，Swagger 与前端语义需同步说明。
  2. **MCP 客户端侧按特定错误码/标记不转 partial**：例如 MCP 在 `error` 分支识别约定错误码或附加字段时忽略 `answer.Len()` 直接返回 `nil, APIError`（改 `mcp:213–221,243`），或 `reset` 后设置 `invalidating` 标志并在非 `done` 的 `error` 到达时优先丢弃当前缓冲。此方案不影响 `reset` 现有定义，但要改 MCP 代码与单测。
  3. 方案 A 若同时选择缓存 attempt=1 的 `delta` 至校验通过再发送（牺牲首 token 延迟，改动较大），则 MCP 不会先收到坏 delta，也自然 `answer.Len()==0`；一般不推荐为测试契约扩大此改动。

---

## 8. Swagger 注解与当前实现不一致清单（B-04 改注解核对用）

| 位置 | 现有注解/注释描述 | 代码真实行为（行号） | 修订要点 |
|---|---|---|---|
| `hchat:178–185`（Ask `@Description`） | 只写 `delta* → citations? → done`、异常 `error`；`185` 写“流式期间消息不落库，done 时才写库” | 有 `reset` 与 `ping`；user 消息在 SSE 前已落库（`ask:53–60`）；assistant 除 `done` 路径外还在非空断连/上游中断 partial 时落库为 `interrupted=true`（`ask:549–551,569`），保存失败/代际拒绝发 `INTERNAL`（`ask:353,458,464,477`），零命中走固定文案（`ask:492–495`） | 写明完整序列 `ping` 可穿插、`reset` 仅越界自动重试前最多 1 次、`delta* → citations? → done`、中断落库与 `LLM_001`/`LLM_002`/`RETRIEVAL_001`（含 `ServiceError` 透传）/`INTERNAL`；删改“done 时才写库”绝对表述 |
| `hchat:180` | “依据不足时正常输出说明文字，不发 citations 直接 done” | 检索零命中是固定文案 `delta → done`（`ask:492–495,577`）；有命中但模型未给出有效 `[n]` 同样不发 `citations`（`ask:483`） | 区分“零命中固定文案”与“模型自述依据不足/无有效引用”两条路径，两者均可 `delta* → done` 无 `citations` |
| `hchat:182–183` | 停止生成已生成部分照常落库 `interrupted`；上游中断零文本不落库 | 对，但“非空”需明确为 `TrimSpace` 后非空（`ask:538,541`）；取消若在 `persist` 写库期间才发生存在参数预捕获竞态（`ask:569`）；零命中固定文案窗口见 §5 脚注 | 把“非空”写成“非空白文本”，补充 `error` 携带 `message_id` 时历史已提交可读（`ask:549–555`） |
| `hchat:187,193`（Ask 权限与 Success） | “管理员可代任意会话提问”；`citations` 条件只写“标注 [n] 时” | 管理员代他人会话提问被 `ask:34–36` 拒绝返回 404；`citations` 还要求解析后在 `1..len(hits)` 内有效（`cit:160–180`）且落库成功、`notifyDone`（`ask:482–486`） | 权限写“会话所属用户（管理员也不可代他人会话发起；管理员可读历史）”；`citations` 写明有效引用且 `source_index`/`seq` 规则 |
| `hchat:193–198`（Ask `@Failure`） | 已列 422/404/429/401 | 还可能有 `RequireTokenWrite` 的 **403 `TOK_003`**（API Token read scope）、首登未改密 **403 `AUTH_007`**、显式模型错误的 **422 `MODEL_001`** 或其他业务码；非 `ServiceError` 同步 DB 错为 **500 `INTERNAL`**（`response.go:58–70`） | `@Failure` 补 403（或注明通用 403 业务码）及模型解析 4xx 说明；注明非 200 均为普通 JSON `{code,message,request_id}` 非 SSE |
| `hchat:221–233`（Regenerate） | “事件协议同提问接口”；`@Failure` 只有 404/429/401，无 422 | 正常首帧是 `delta` 不是 `reset`；非 assistant、正在生成/续写抢占失败、未找到原提问、非法 `model_entry_id` JSON 均 **422 `VALIDATION_FAILED`**（`ask:88–90,115–117,181–183`；`hchat:236–239`）；非空中断 partial 也会覆盖原内容并清反馈（§5 M5/M11） | 补 `@Failure 422`（`httpx.ErrorBody`）；写明成功后覆盖原消息、`gen_version` 抢占与反馈清理时机（`repo:410–431`） |
| `hchat:253–267`（Continue） | `263` 写 `delta* → citations? → done；异常 error` | `delta` 是续写增量片段（`ask:307–310`），DB 是合并后全文；非空上游中断落库后发 `error LLM_001` 带 `message_id`（`ask:366–369`）且无 `citations` 帧（DB 引用已更新）；零/纯空白产出按流错误发 `LLM_001` 或 `LLM_002`（`ask:318–323`） | 明确 delta 只含续写增量、落库为拼接全文；补充 `LLM_001`（含 `message_id` 区分落库 partial 与否）、`LLM_002`、`INTERNAL`；`@Failure 422` 补非 assistant / 并发 Regenerate 冲突 |

---

## 9. 既有测试锚点与本沙箱验证记录（可复现口径）

### 9.1 已有测试锚点（`DEV0` 当前全部通过）

- 越界一次重试帧序列：`TestAskRetriesOnOutOfBoundsCitation`（`internal/service/chat_test.go:1329–1359`），断言精确 `["delta","delta","reset","delta","delta","citations","done"]` 与 `calls==2`。
- 断连保存 partial：`TestAskInterruptedSavesPartial`（`internal/service/chat_test.go:832–854`）；上游 partial 断流落库 `interrupted` 且 `error.message_id` 正确：`TestAskMidStreamErrorPersistsPartial`（`internal/service/chat_test.go:857–876`）；重生成零文本断流保留旧答案：`TestRegenerateMidStreamErrorEmptyKeepsOldAnswer`（`internal/service/chat_test.go:878` 起）。
- Continue 追加/中断/取消：`TestContinueAppendsToInterruptedAnswer`（`internal/service/chat_test.go:991` 起）、`TestContinueMidStreamErrorStaysInterrupted`（`internal/service/chat_test.go:1029–1052`）、`TestContinueValidation`（`internal/service/chat_test.go:1054–1081`）、`TestContinueClientDisconnectKeepsInterrupted`（`internal/service/chat_test.go:1084–1107` 起）。
- MCP `reset` 清答案与引用：`TestAskHandlesResetEvent`（`internal/mcpserver/review_fix_test.go:22–41`）；超时保留 partial：`TestAskClientTimeoutKeepsPartialAnswer`（`review_fix_test.go:44–60`）；`error` SSE 帧转 `APIError`：`TestAskSSEErrorEvent`（`internal/mcpserver/client_test.go:145–164`）；HTTP MCP `application/json` 非 SSE 响应与四工具：`TestHTTPFullChain`（`internal/mcpserver/http_test.go:54–106`）。

### 9.2 本次交付已执行的验证（诚实区分已跑与未跑）

1. 在 `/tmp` 用 `git archive origin/dev` 解出的干净副本（HEAD `748218cbf93268b49878db714be52533218a5ef7`）执行 `go test -count=1 ./internal/mockllm ./internal/mcpserver ./internal/handler ./internal/service` → **4 个包全部 `ok`**（耗时分别约 0.03s / 1.01s / 14.36s / 9.91s）。
2. 在上述临时副本加入临时文件 `internal/service/zz_d2_audit_probe_test.go` 跑 5 个子用例（运行后**已删除该临时文件**），全部 PASS，关键输出见 §4.2 与 §5.2 的 PROBE1–5（另确认 `Regenerate` 首 token 前取消后 `types=[]`、`content="GOOD"` 不变、`continuing=false`、`gen_version` 已从原值 +1）。
3. 在临时副本运行一次性 `cmd/mockprobe`（运行后**已删除**）直接调用生产 `llm.NewOpenAIProvider().ChatStream` 验证三种 SSE 结尾：
   - 2 段 delta 后干净 close、不发 `[DONE]`：`errCount=0`，正常结束 → 在 service 中会被当作正常完成落库并发 `done`；
   - 2 段 delta + `finish_reason:"stop"` 帧后 close、不发 `[DONE]`：`errCount=0`，仍按正常 EOF；
   - 2 段 delta + `data: {"error":{"message":"injected midstream","type":"server_error","code":"server_error"}}` 后 close（无 `[DONE]`）：`errCount=1`，`firstErr="模型服务无有效响应（对话）: injected midstream"`，进入 service 的 `streamErr` 分支发 `LLM_001`（`ask:554` 固定码）。
   以上依据与 go-openai `v1.43.0` `stream_reader.go:16–17,48–107`（`errorPrefix = ^data:\s*{"error":`、`[DONE]` 置 `isFinished` 返回 `io.EOF`）一致。
4. 未执行项说明：本沙箱没有 Docker、`psql`、`postgres`（已逐项检查为 MISSING），因此本文 PG 相关描述（事务、`FOR UPDATE` 行锁、`gen_version` 条件更新、`ON CONFLICT`、唯一索引）均基于 `repo` SQL 与 `database` 代码逐行核对，未在本沙箱起真 PG 重跑；B-04 的 20 轮并发 fencing、多 API 副本限流与真 PG `race` 验证仍按计划在真 PG 环境执行。
