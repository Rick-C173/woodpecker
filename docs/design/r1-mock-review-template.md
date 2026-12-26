# Mock 接口方案评审结论模板（`E-03` 专用）

> **适用范围**：`E-03` 可判别、可故障注入的测试 `mock-llm` 扩展（向后兼容）的接口方案评审与书面结论归档。
> **架构师原则预结论**：已写入 `docs/design/r1-guardrails.md` §5（G-02 D2 12:00 原则结论），后端 B 可据此提前并行设计；本模板用于 **D2 15:30–16:00 正式评审会**逐项确认细节，并在 **D2 16:00 前**形成书面结论。
> **存放与归档方式**：本文件为可公开入库的非敏感模板。评审当天先在副本中填写，结论定稿后将 **Part B 全文**复制到 GitHub `E-03` 任务 Issue（正文置顶区或首条结论评论）与 `E-03` PR 描述中（对应迭代计划 §7.4「评审结论写入 `E-03` Issue/PR 描述，这就是 `E-03` 16:00 前完成的评审结论」）。归档后的评审结论链接回填到迭代看板 `E-03` 卡片。

---

## 0. 评审主持人使用规则（会前 5 分钟读完，评审时遵守）

1. **会议纪律**：时间 **D2（2026-12-29）15:30–16:00（30 分钟）**；主持 **系统架构师（Arc）**；**必到** 后端开发工程师 B（实现人）、测试工程师（Qa，断言验收人）；按需列席 产品经理（Pdm）、算法工程师（Alg）、`woodpecker`。
2. **输入前置检查**（缺输入不得空开 30 分钟会）：
   - 后端 B 的《`E-03` mock-llm 接口草案》（计划截止 D1 18:00，0.5–1 页：模型名/触发约定、向量与 rerank 模式、全部故障模式枚举、统计计数与 prompt ring buffer 接口字段、向后兼容方案）；
   - Qa 的《`E-03` 故障模式验收用例表》（计划截止 D2 12:00）；
   - `docs/design/r1-guardrails.md` §5 原则结论（仓库内固定 commit SHA 链接）。
3. **结论时限与防卡死规则**：16:00 必须给出整体可编码的结论。采用「**按模块逐项裁定**」方式，**禁止**因某一个字段命名或向量参数细节未谈拢而让整份接口方案无限期挂起：
   - 已达成的子项立即标记「通过」，后端 B 从 16:00 起即可编码；
   - 未达成一致的细节记入「条件/阻塞项登记表」，写清**是否阻塞并行编码**、唯一负责人、最迟闭环时间（接口级硬阻塞项最晚不超过 **D2 20:00**，纯常量/数值细节最晚不超过 **D3 12:00** 代码联调前）与拍板人；**不允许无负责人、无到期日的「待定」项留过 D2**。
4. **三类总体结论（只能三选一）**：
   - `通过（APPROVED）`：全部接口项通过，后端 B 按本结论实施，`E-03` 代码合入截止 D4 12:00；
   - `有条件通过（APPROVED_WITH_CONDITIONS）`：主体接口骨架已锁定可立即编码，条件项不影响主干结构，须在登记表截止时间内闭环并由 Arc 以 Issue 回复确认；
   - `不通过（CHANGES_REQUESTED）`：核心契约（如依赖隔离、模型名触发或统计口径）存在根本性分歧或安全风险；已通过的局部模块可并行推进，未通过模块须在指定复评时间前完成修订（不得把 `E-03` 整体停工到超过 D3 12:00 而不触发容量预案）。
5. **结论变更规则**：评审结论写入 `E-03` Issue 后，任何对已批准接口契约（模型名解析规则、故障枚举行为、stats/reset JSON 字段、向后兼容断言）的推翻性修改，必须在 `E-03` Issue 追加「接口变更说明 + 原因 + 影响」并由 **Arc 回复批准**，不得在后端 B 与 Qa 私下口头改口径导致测试与实现对不上。

---

## Part A — 会务与输入登记表（会前由主持/Arc 填好）

| 字段 | 填写内容 |
|---|---|
| 评审日期与时段 | D2（2026-12-29）`15:30–16:00` Asia/Shanghai |
| 评审方式 / 会议链接 | `<线下会议室 / 私有会议链接（非敏感可填）>` |
| 主持人（裁决人） | 系统架构师（Arc）：`<姓名 / 账号>` |
| 必到出席人（到场勾选） | [ ] 后端开发工程师 B：`<姓名/账号>`　[ ] 测试工程师（Qa）：`<姓名/账号>` |
| 列席人员（如有） | `<Pdm / Alg / Pmo / woodpecker，注明账号；未到写“无”>` |
| 评审代码基线 commit | `origin/dev` = `<填写会议时最新 origin/dev 完整 40 位 SHA>`（须包含 §5 护栏文档，或注明护栏文档 PR 链接） |
| 后端 B 接口草案位置与版本 | `<Issue 评论链接 / PR 链接 / 文档路径 + 版本号或 commit SHA>` |
| Qa 故障模式验收用例表位置 | `<链接 + 版本/时间>` |
| Alg 向量区分建议到位情况 | `<已提前到会前 / 未到位（计划 §10.1 Alg 建议时间为 D2 18:00，晚于 16:00 评审结束，见附录 C 第 10 条衔接预案）>` |

---

## Part B — 评审结论正文（定稿后整段复制到 `E-03` Issue 与 PR 描述）

> **使用提示**：复制时删除本提示行及所有 `<... 提示>` 尖括号占位，替换为真实结论；勾选项把对应 `[ ]` 改成 `[x]`。所有结论基于真实的会议决议，不预填虚假签字。

### E-03 `mock-llm` 接口方案评审结论

- **总体结论（三选一）**：
  - [ ] **通过（APPROVED）**
  - [ ] **有条件通过（APPROVED_WITH_CONDITIONS）**（仅条件项待闭环，主体接口已锁定可并行编码）
  - [ ] **不通过（CHANGES_REQUESTED）**（须按登记表限定时间复评未通过模块）
- **评审时间**：`2026-12-29 15:30–16:00 Asia/Shanghai`（实际结束时间 `<HH:mm>`）
- **代码基线与输入**：基线 commit `<sha>`；后端 B 草案 `<链接 + 版本/commit>`；Qa 用例表 `<链接>`；护栏文档 `docs/design/r1-guardrails.md` §5 `<链接或 commit SHA>`
- **评审主持 / 出席确认**：Arc `<账号>`；后端 B `<账号>`；Qa `<账号>`；其他 `<账号或“无”>`
- **生效与修改规则**：本结论自写入本 Issue 起作为 `E-03` 实现与验收的唯一接口基线；后续任何契约级修改须在本 Issue 追加说明并经 Arc 书面批准。代码合入目标截止：**D4（2026-12-31）12:00**。

#### B.1 模型名编码与触发约定（模块结论：□ 通过 □ 修改后通过 □ 不通过）

| 决议项 | 架构师原则基线（G-02 §5） | 本次评审最终裁定（填写实际定稿值） |
|---|---|---|
| 模式启用方式 | 以**模型名后缀**为主（请求级无状态解析，不同模型名互不串扰）；不采用修改进程全局可变「当前故障模式」接口的方式切业务模型行为（防并发测试互踩） | 采用方式：`<推荐：模型名后缀；如选其他方式写明理由与隔离保证>` |
| 模型名解析格式 | `<base>--<mode>`（双连字符），按最后一个 `--` 拆分；不含 `--` 走默认模式 | 分隔符与解析正则：`<如 ^(?P<base>[a-z0-9-]+)(?:--(?P<mode>[a-z0-9-]+))?$>` |
| 合法 `base` 白名单 | 已声明支持的 chat / embedding / rerank 基础模型名 | chat 基名：`<如 mock-chat>`；embedding 基名：`<如 mock-embedding>`；rerank 基名：`<如 mock-rerank>`；其他：`<无 / 列表>` |
| 未知模型名 / 未知或拼错 `mode` | **返回 HTTP 400 或 404 + OpenAI 错误 JSON，严禁回退默认正常回答**（防拼错后缀假绿） | HTTP 状态码：`<400 或 404>`；错误 JSON `code`/`type`：`<...>`；是否包含未知模型名回显（不回显敏感 header）：`<是>` |
| 非流式 chat（`stream:false`，含 `TestChat` 连通性探测） | 正常模式返回 `chat.completion`；故障模式行为须明确且不能无限挂死 | 各故障模式在非流式下的统一行为：`<如 pretoken-stall 返回 504、5xx 类返回 500、bad-citation 仍按内容返回非流式 JSON 等>` |
| 测试环境模型配置方式 | 通过公开管理 API 配为平台**系统模型**（`owner_user_id IS NULL`），`BaseURL` 指向 `cmd/mock-llm` 外部 HTTP 地址；模型 `params` 是否设 `dimensions` 按下文向量项执行 | mock 模型条目命名示例（仅测试数据前缀，不含密钥）：`<r1-<run_id>-mock-chat-normal 等>`；embedding `params.dimensions` 配置规则：`<如固定配 1024 / 各场景指定>` |

#### B.2 可区分向量模式（模块结论：□ 通过 □ 修改后通过 □ 不通过）

- **触发模型名**：`<如 mock-embedding--distinct 或 mock-embedding-distinct（与 B.1 分隔符规则保持一致）>`
- **算法与确定性约束**（最终选定写法）：`<如：文本转小写 → Unicode 词元/CJK 二元字组或 n-gram 分词 → 词元哈希到维度桶累加权重 → L2 归一化为 float32 向量；同输入多次调用逐位完全一致>`。
- **维度与参数透传**：
  - 默认输出维度：`<默认 1024>`；请求体显式携带 `dimensions` 时的行为：`<按请求 dimensions 输出对应维度并 L2 归一化 / 其他>`；
  - 测试模型条目 `params` 约定：`<params.dimensions=1024 或不配（说明对 wrong-dims 断言的影响）>`。
- **区分度量化断言（必须写固定数值间隔，不能只写 `>0` 或「明显更高」）**：
  - 测试文本对样本（写进单测固定样本）：共同关键语义文本对示例 `<填入固定示例文本对>`；无关文本对示例 `<填入固定无关文本对>`；
  - 实现实测数值：`sim(共同语义) = <实测均值或单值>`，`sim(无关文本) = <实测均值或单值>`，余弦相似度差值 **`Δ = <实测值>`**；
  - **单测硬断言下限写死为**：`Δ ≥ <小于实测值的安全下限，例如 E-03 建议参考线 ≥0.2，以实测写死为准>`，且同时断言 `sim(共同语义) > <下限>`、`sim(无关) < <上限>`；同一文本连续调用 3 次结果逐元素 `assert.Equal`。
- **已知边界提醒**：PG `chunks.embedding` 为不限定维度 `vector` 列 + `embedding_dim` 列；检索按 `embedding_entry_id` 与 `embedding_dim` 隔离。可区分向量模型必须与测试 chunk 的 `embedding_entry_id`/`embedding_dim` 对齐使用（模型切换场景参考 `B-06`）。

#### B.3 可验证 rerank 模式（模块结论：□ 通过 □ 修改后通过 □ 不通过）

- **触发模型名**：`<如 mock-rerank--overlap>`
- **打分算法（确定性）**：`<如按 query 词项在 document 中的加权命中率/重叠度打分到 [0,1] 区间；同分保持原始 index 次序的确定性 tie-break>`；分数范围与边界：`<如 [0.0, 1.0]>`。
- **响应与 provider 契约对齐**：
  - 响应格式 `{"results":[{"index":i,"relevance_score":s}, ...]}`；
  - **必须为全部输入 `documents` 下标返回结果**（除非明确按 `top_n` 截断——若截断，写明原因与 `openai.go:399–404` 未返回下标默认 `0.0` 分的兼容性确认：`□ 已核对调用方排序无冲突`）；
  - 分数映射回原始 `index`（不在 mock 里打乱 `index` 字段，由调用方 `sort.SliceStable` 排序——`openai.go:399–404`、`internal/service/search.go:313` 已核实）。
- **「rerank 改变 Top-1 / 过滤生效」验证场景（必填固定样例）**：
  - 输入 query 与 `documents[0..N-1]` 固定测试内容：`<填写简版固定样例或测试函数名>`；
  - 重排前初始顺序 Top-1 = `index <初值>`；重排后预期顺序 Top-1 = `index <新值>`（两者**必须不同**，或与 `top_n`/`min_relevance` 过滤组合验证）；
  - `params.min_relevance` 过滤阈值断言（如适用）：`<阈值取值与保留/剔除的预期下标集合>`。

#### B.4 chat 故障模式枚举与行为契约核对表（模块结论：□ 通过 □ 修改后通过 □ 不通过）

> 下表为架构师根据 `E-03` 验收和 `DEV0` 代码核对列出的**必备模式全集**（第 7 项建流 HTTP 500 为架构师强烈建议补充的低成本高价值模式，用于稳定覆盖「首 token 前建流失败 `LLM_001` 原文不动」）。逐行确认后缀定稿；如后端 B 改名，填在「最终模型后缀」列。

| # | 能力项 | 最终模型名后缀（定稿） | 流式/HTTP 行为契约（定稿，含帧结束方式） | 服务端预期终态/事件序列（基于 `DEV0` 代码） | QA 验收用例编号/场景映射 | 评审结论 |
|---|---|---|---|---|---|---|
| 1 | 正常两段流（默认） | `mock-chat`（默认无后缀，或定稿显式后缀 `<...>`） | `Content-Type: text/event-stream`，两段非空 delta（含 `[1]`）flush → `finish_reason:"stop"` → `data: [DONE]` | `delta+ → citations → done`（非零命中且含合法 `[1]`） | `<如 AC-07-1 / QA 表编号>` | □通过 □改 |
| 2 | 越界一次后重试正常 | `<定稿后缀，建议 bad-citation-once>` | 按**请求 prompt 指纹**计数：同一 `(system, prompt)` 指纹第 1 次输出含 `[999]`（**不放在代码围栏/反引号内**）的正常两段 SSE；第 2 次输出含 `[1]` 的正常两段 SSE；均以 `stop` + `[DONE]` 结束 | 第 1 次越界触发 `delta... → reset`（1 次），第 2 次输出最终答案 → `citations → done`；chat 调用次数 = 2；MCP 最终答案不拼接 reset 前内容 | `<...>` | □通过 □改 |
| 3 | 越界两次（持续越界） | `<定稿后缀，建议 bad-citation-always>` | 每次都输出含 `[999]` 的正常 SSE 结束帧 | `chatMaxAttempts=2`：chat 调用次数 = 2，`reset` 恰好 1 次；最终第二次越界结果按 D4 产品方案 A/B 签署断言（mock 只负责给两次越界流） | `<...>` | □通过 □改 |
| 4 | 首 token 前阻塞 | `<定稿后缀，建议 pretoken-stall>` | `<定稿明确二选一：A) 已写 SSE 200 header+flush 但不发任何 delta；B) 连 header 也不写>`，随后阻塞直到 `r.Context().Done()` 或安全上限 `<秒数，如 120s>`；**不发 `[DONE]`** | **服务端无首 token 超时定时器且 `streamClient` 无 `http.Client.Timeout`**：必须靠客户端关闭 SSE socket / 请求 ctx 取消触发。取消后服务端在 `chat_ask.go:541–544` 直接 return **不发 error 帧**；黑盒断言「客户端断开后历史无新增空消息、重生成原答案与原引用不变」 | `<...>` | □通过 □改 |
| 5 | 非空后上游流中断 | `<定稿后缀，建议 midstream-error>` | 先输出 1–2 段非空 delta（如固定字符串 `<定稿文本>`）并 flush，然后 **Hijack `net.Conn` 强制断开底层 TCP 连接**（不发 `finish_reason:stop`、不发 `[DONE]`） | `stream.Recv()` 收到非 EOF 错误 → 保留非空部分落库 `interrupted=true`，发送 `error`（`code=LLM_001`，带刚落库的 `message_id`），**不发 `citations` 和 `done`**；立即查历史接口能读到同一 `message_id` | `<...>` | □通过 □改 |
| 6 | 空流正常结束 | `<定稿后缀，建议 empty-stream>` | 不发送非空 content（可发空 content delta 或直接 `finish_reason:"stop"`），随后 `[DONE]` 正常关闭 | `partial == ""` 且无 `streamErr` → 发 `error`（`code=LLM_002`，无 `message_id`），**不落库消息、不发 `done`** | `<...>` | □通过 □改 |
| 7 | 建流 HTTP 失败（建议补入） | `<定稿后缀，建议 http-500>` | `/v1/chat/completions` 直接返回 HTTP 500 + OpenAI error JSON（不建 SSE 流） | `ChatStream` 返回 `serr` → 立即发 `error`（`code=LLM_001`，无 `message_id`），**不重试**（chat 计数增量 = 1）；重生成原好答案不动 | `<...>` | □通过 □改 / □不纳入本轮 |

#### B.5 embedding 与 rerank 故障模式核对表（模块结论：□ 通过 □ 修改后通过 □ 不通过）

| 类别 | 最终模型名后缀 | 响应行为（定稿） | 服务端预期表现（已核对代码） | 评审结论 |
|---|---|---|---|---|
| embedding HTTP 500 | `<建议 http-500>` | `/v1/embeddings` HTTP 500 JSON | provider `Embed` 返回 error。**注意**：若故障的是当前 KB/查询的 embedding 模型，检索阶段 `searchAll` 即报错，问答在 `chat_ask.go:434–436` 发 `error`（`RETRIEVAL_001` 或映射码）而**不会调用 chat**；worker 摄取任务则失败并按重试/错误契约处理 | □通过 □改 |
| embedding 超时 | `<建议 timeout>` | 阻塞至 `r.Context().Done()` 或短安全上限 `<如 5–10s>` 后超时/断开 | 验证调用 ctx 取消/超时传播；mock handler 必须监听 ctx 退出不泄漏 goroutine | □通过 □改 |
| embedding 错误维度 | `<建议 wrong-dims>` | 按护栏 §5.3 双分支：① 请求 JSON 有非零 `dimensions=D` → 返回 `len(data)==len(input)`、正确 `index`、统一非 D 长度（如 `512`）；② 请求无 `dimensions` → `len(input)>=2` 返回批内长度不一（1024/768），`len(input)==1` 返回 `index:0` 的 `embedding: []` | 稳定命中 `openai.go:319–328` `ErrBadResponse`（空向量/维度不一致），不会静默把新维度向量写入 `vector` 列造成假成功 | □通过 □改 |
| rerank HTTP 500 | `<建议 http-500>` | `/v1/rerank` HTTP 500 JSON | `tryRerank`（`search.go:276–305`）捕获错误 → 记录降级指标，**返回原 RRF 候选顺序 `reranked=false` 静默降级**，检索与问答不阻断 | □通过 □改 |
| rerank 超时 | `<建议 timeout>` | 阻塞至 ctx 取消或短安全上限 `<如 2–5s>` 后超时 | 同上走 `tryRerank` 降级（`reranked=false`、结果仍返回）；mock 端保证安全上限触发后不泄漏 goroutine | □通过 □改 |

#### B.6 观测接口 `GET /_test/stats` 与 ring buffer 契约定稿（模块结论：□ 通过 □ 修改后通过 □ 不通过）

- **开启前提**：只有显式开启测试 API（flag/环境变量定稿见 B.8）时 `/_test/stats` 可访问，否则返回 `404`。
- **Query 参数**：
  - `model`：`<前缀匹配完整模型名 / 精确匹配（选其一写死）>`，示例 `?model=mock-chat`；
  - `run_id`（可选）：`<取值来源说明，如请求头 X-Test-Run-Id 或模型名 run 段>`。
- **HTTP 状态码与 Content-Type**：`200` + `application/json`；`GET` 请求**只读**，不改变业务调用计数与 ring buffer 内容。
- **JSON 响应顶层与字段（填写定稿字段名，下框为架构师建议基线结构）**：

```json
{
  "models": {
    "<完整模型名（区分后缀，不合并不同故障模式）>": {
      "chat": 0,
      "chat_stream": 0,
      "chat_nonstream": 0,
      "embeddings": 0,
      "embedding_items": 0,
      "rerank": 0
    }
  },
  "total": {
    "chat": 0,
    "embeddings": 0,
    "rerank": 0
  },
  "prompts": [
    {
      "seq": 1,
      "time": "<RFC3339Nano>",
      "model": "<完整模型名>",
      "stream": true,
      "system": "<system 消息文本（单条超长截断）>",
      "prompt": "<最后一条 user 消息全文（或完整 user/messages 拼接，规则写死）>",
      "truncated": false
    }
  ]
}
```

> 说明：生产 `ChatStream`（`openai.go:205–208`）只发 `system` + `user` 两条消息，故分别记录 `system` 与 `prompt`（user 消息内容）即可完整支持「重生成/续写 prompt 只含目标之前的历史、不含后续轮次」断言（P1-2）。若后端 B 提案用 `messages` 数组字段亦可，在此注明最终字段名与结构：`<最终字段结构差异说明，若与上图完全一致写“无差异”>`。
> 计数口径定稿（必须写清）：`chat` 是 `chat_stream + chat_nonstream` 之和，每次收到 `/v1/chat/completions` 有效 POST 请求计 1 次（重试算新的一次调用）——确认：`<是 / 修改说明>`；`embeddings` 为 `/v1/embeddings` 请求次数，`embedding_items` 为输入文本总条数；`rerank` 为 `/v1/rerank` 请求次数。
- **ring buffer 上限**：容量硬上限 **≤ 50 条**（全局最近 50 条还是按模型分桶最近 50 条，必须写死一种并保证内存上界明确）：`<定稿：全局最近 50 条（推荐，测试按 model/seq 过滤即可）>`；单条文本截断阈值（字节或 rune）：`<如 64 KiB，超出置 truncated=true>`；返回排序：`<按 seq 升序或降序，写死>`；是否包含 `model` 查询过滤联动：`<`prompts` 是否跟随 ?model= 过滤——推荐跟随过滤>`。

#### B.7 控制接口 `POST /_test/reset` 契约定稿（模块结论：□ 通过 □ 修改后通过 □ 不通过）

- **路径与请求格式**：`POST /_test/reset`，`Content-Type: application/json`。
- **请求参数定稿**（复制填写最终 JSON schema 示例）：
  ```json
  {
    "model_prefix": "<可选：按完整模型名前缀过滤，如 mock-chat--bad>",
    "run_id": "<可选：按测试 run 隔离>",
    "all": false
  }
  ```
- **安全防误清规则（必须明确）**：
  - 既无 `model_prefix`/`run_id` 过滤又未显式传 `all: true` 的空 body `{}` 请求 → **返回 HTTP 400 拒绝全量清空**（防并发测试互清）；只有显式 `{"all": true}` 才清空全部计数与 ring buffer。
  - 指定 `model_prefix` 时：计数清零范围 = `<所有匹配该前缀的模型计数 / 同时删除 prompts 中匹配模型记录，规则写死>`；返回 JSON 含重置后的确认信息（如 `{"reset": true, "models_cleared": [...]}`）。
- **默认关闭与非测试环境防护**：未开启测试 API 时返回 `404`；开启方式见 B.8。

#### B.8 监听、测试 flag 与生产隔离边界核对（模块结论：□ 通过 □ 修改后通过 □ 不通过）

| 核对项 | 本次定稿值 | 验收方式 |
|---|---|---|
| 测试控制端点开启开关 | `<推荐 flag：-enable-test-api（bool，默认 false）；或环境变量 MOCK_LLM_ENABLE_TEST_API=1（二选一或都支持，写死优先级）>` | 默认启动 `cmd/mock-llm` 请求 `/_test/stats` 返回 `404`；带开关启动返回 `200`（单测覆盖） |
| `cmd/mock-llm` 监听参数 | 默认 `-addr` = `127.0.0.1:9999`（保持不变）；容器测试显式传 `-addr 0.0.0.0:<port>` 时宿主机映射绑 `127.0.0.1` | compose 检查 / 端口绑定测试；E-01 公网环境外部不可达测试 |
| 包依赖隔离 | `internal/mockllm` 只被 `cmd/mock-llm` 与测试代码引用；`cmd/server` 与 `cmd/adminctl` 依赖图不含 `mockllm` | CI/验收脚本执行 `go list -deps ./cmd/server`、`go list -deps ./cmd/adminctl` 断言 grep `woodpecker/internal/mockllm` 为空（输出附 PR） |
| 并发安全 | 计数器、ring buffer、prompt 指纹计数 map 均有锁保护 | `go test -race -count=1 ./internal/mockllm` 退出码 0（CI `race` job 包含该包） |
| 错误与流格式兼容 | `Content-Type: text/event-stream`、分帧 flush、`data: [DONE]`（正常结束）、非流式 `chat.completion`、OpenAI 错误 JSON | 经 `llm.NewOpenAIProvider()` 真实 provider 跑契约单测（沿用 `mockllm_test.go` 模式） |

#### B.9 向后兼容与 `E-03` 合入准入 DoD 核对清单（全部必须满足才可合入）

- [ ] `internal/mockllm/mockllm_test.go` **原有测试一行断言不改**全部通过：默认 `mock-chat` 仍输出含「啄木鸟冒烟」和 `[1]` 的 `ChatAnswer`（两段流与非流式），默认 `mock-embedding` 对任意输入仍返回固定 `v[0]=1` 的 1024 维向量（`vecs[0] == vecs[1]`）。
- [ ] 默认模型名（无 `--mode` 后缀）行为与 `DEV0` 完全一致；rerank 默认行为保持调用方预期（若默认 rerank 分数规则微调，须在此写明并确认现有 `mockllm_test.go` 及现有调用测试全绿）：`<说明>`。
- [ ] `cmd/server` 与 `cmd/adminctl` 二进制依赖图不包含 `internal/mockllm`（附 `go list -deps` 验证输出片段或 CI 步骤日志链接）。
- [ ] 所有新模式/故障枚举（B.4、B.5 全部打勾项）均有 Go 单测覆盖（含正常帧格式、未知模型名 400/404、并发隔离、`/_test/stats` 只读与计数口径、ring buffer 压入 >50 条后长度恒 ≤50 且为最新记录、`reset` 空前缀 400 与按前缀隔离重置）。
- [ ] 词项重叠 rerank 模式有「重排前后 Top-1 不同」单测；可区分向量模式有写死数值间隔的余弦相似度断言（B.2 数值已填实）。
- [ ] `go test -race ./internal/mockllm` 通过；CI `lint`、`workflow-lint`（若改 workflow）、`backend`、`race`、`postgres`、`postgres-rewrite`、`web`（`E-04` 后含 `api-e2e`）全绿，无 `continue-on-error`。
- [ ] `web/` 目录 diff 为 0；未修改任何 `migrations/` 冻结 SQL。
- [ ] 模式说明已写入包注释 / 测试工具文档（非 gitignored `md/` 路径，建议写入 `docs/` 下测试文档或 README 测试章节允许的非敏感部分），测试同学仅凭该说明能写出黑盒用例。

#### B.10 条件 / 未决项登记表（`通过` 时此表填「无」；`有条件通过` 或 `不通过` 时逐项填实，禁止留空项）

| 编号 | 未决 / 条件事项 | 阻塞范围（是否阻塞后端 B 立即开始主体编码） | 拍板人 / 负责人 | 最迟闭环时间（Asia/Shanghai） | 验证方式与闭环记录（Issue 评论链接） |
|---|---|---|---|---|---|
| C-1 | `<事项描述>` | `<否，主体可编码 / 是，仅阻塞哪个子模块>` | `<账号>` | `<D2 或 D3 具体 HH:mm>` | `<闭环后填链接>` |

（若无条件项，填写：**无未决项，全部接口按本结论锁定。**）

#### B.11 评审签署（写入 `E-03` Issue 时可在 Issue 回复确认并将链接填于下方）

- **系统架构师（Arc，接口方案审批）**：`<姓名/账号>`｜结论 `<批准/有条件批准/驳回>`｜日期时间 `<YYYY-MM-DD HH:mm>`｜确认方式 `<会议现场确认 / Issue 评论链接>`
- **后端开发工程师 B（实现承诺）**：`<姓名/账号>`｜确认按本结论实现，主体编码自 `16:00` 启动｜日期时间 `<...>`｜确认链接 `<...>`
- **测试工程师（Qa，断言可测性确认）**：`<姓名/账号>`｜确认统计/ring buffer/故障帧契约可支持验收用例断言｜日期时间 `<...>`｜确认链接 `<...>`
- **`woodpecker` 审查（如参会或事后补审）**：`<审查结论评论链接 + 审查 commit SHA>`（代码 PR 阶段必审，接口评审阶段可选）

---

## 附录 C — 架构师预审技术核对卡（开会纠偏用，已从 `DEV0` 源码核实）

> 以下事实均已逐行核对 `DEV0 = 748218cbf93268b49878db714be52533218a5ef7` 源码（非猜测）。评审草案若与其中任何一条冲突，说明草案没有按生产代码路径设计，应当场指出并修正。

1. **「向后兼容原测试」的硬边界来自测试断言本身，不只是口头约定**：
   `internal/mockllm/mockllm_test.go:29–30` 断言默认回答含 `"啄木鸟冒烟"` 与 `"[1]"`；`:37–38` 断言 `len(vecs[0]) == EmbeddingDims(1024)` 且 **`assert.Equal(t, vecs[0], vecs[1])`**（明确注释「所有文本使用固定向量，保证 E2E 检索稳定」）。所以把默认 `mock-embedding` 改成分词向量、或改默认 `ChatAnswer` 文案，**都会直接打红现有单测**——这也是 `E-03` 要求「原有测试不改断言仍全绿」的原因。可区分向量必须用新模型后缀。
2. **重试时发给模型的 `prompt` 完全不变 → `bad-citation-once` 用「prompt 指纹计数」最抗并发**：
   `chat_ask.go:499–514` 在 `for attempt := 0; attempt < chatMaxAttempts` 循环**外**算好 `sys` 和 `prompt`；`attempt=0` 越界后在 `:564–566` 直接 `continue`，**没有**把上一版错误回答拼进 `prompt` 或 `messages`。因此两次请求的 JSON body 相同。若后端 B 用「全局调用计数器奇数次/偶数次」实现 `bad-citation-once`，两个并发会话用同一模型名就会互相打乱（会话 A 的第 1 次碰到会话 B 的第 1 次，有一个会话直接收到第 2 次的正常回答 → 测试偶发 flaky！）。**正解：以 `hash(system + userPrompt)`（可选叠加测试 run 前缀）为 key 做计数**，同指纹第 1 次越界、后续正常，天然按问题隔离。同时注意 `E-03` 需求里「重生成 prompt 只含目标之前的历史、不含后续轮次」验证的是 **Regenerate 场景**（`chat_ask.go:419–420` `LastMessagesBefore` 只取目标消息之前的轮次），由 ring buffer 记录的 `prompt` 文本断言，与「自动越界重试 prompt 相同」不矛盾。
3. **`pretoken-stall` 不会自动触发服务端超时 `error` 帧；客户端取消时服务端是静默 return**：
   - `internal/llm/openai.go:126–134` `streamClient` 注释明确「不设 `http.Client.Timeout`……流式生命周期由请求 ctx 控制」；
   - `chat_ask.go` 的 Ask 生成路径没有首 token/总时长 `WithTimeout`（只有落库用的 `persistTimeout = 5s`，`chat_ask.go:19,445`）；
   - `chat_ask.go:541–544`：当 `ctx.Err() != nil && partial == ""`（首 token 前取消/客户端断开）时，**打一条 Info 日志后直接 `return`，不发送 `error` 事件，也不写数据库**（这正好满足 `B-04`「首 token 前取消不落占位文案」的不变量！）。
   - 因此 QA 用 Python SSE 客户端测 `pretoken-stall` 时，正确步骤是：请求发出后读到 SSE header（或确认 mock 收到请求）→ **客户端主动关闭 socket / 取消请求**（或调用带较短超时的 MCP `ask` 触发其超时 ctx 取消）→ 等待短暂传播时间后轮询历史接口，断言「会话消息列表没有新增空回答 / 重生成前原答案正文与引用完全未变」。**不要断言客户端收到了服务端发出的 `LLM_001` 帧**（客户端都断开了，服务端也不会发）。
4. **三种「非成功」终态的错误码与落库差异（QA 断言最易混的地方）**：

   | 场景（对应 mock 模式） | 代码分支 | HTTP SSE `error` 事件 `code` 与字段 | 是否落库新消息/改原答案 | `done` / `citations` 事件 | chat 调用次数 |
   |---|---|---|---|---|---|
   | 非空 delta 后上游断流（`midstream-error` Hijack 断连） | `chat_ask.go:545–556`（`streamErr != nil && partial != ""`） | `LLM_001`，**带刚落库的 `message_id`**（`savedID > 0`） | 落库部分正文，`interrupted=true`（重生成则改原消息） | 均不发 | 1 |
   | 首 token 前上游建流失败 / 立即断流（`http-500` 或上游零字节秒断） | `chat_ask.go:515–517`（建流 `serr`）或 `:545–555`（`streamErr != nil && partial == ""`） | `LLM_001`，`savedID == 0` 故**不带 `message_id` 字段** | **不落库**，重生成原文不动 | 均不发 | 1（不重试） |
   | 正常 SSE 流结束但无有效正文（`empty-stream`） | `chat_ask.go:558–561` | **`LLM_002`**（「模型服务无有效响应」），不带 `message_id` | **不落库**（不写入占位文案污染历史） | 均不发 | 1 |
   | 客户端主动取消（含 `pretoken-stall` 被客户端断开） | `chat_ask.go:541–544` 或 `:532–533` | 客户端已断开收不到帧；若已产出非空部分再取消，服务端会走 `persist(..., interrupted=true, notifyDone=false)`（`:569`）落中断部分但**不 notify done/citations** | 首 token 前无 `partial` 不落库；非空后取消按 `interrupted=true` 落部分 | 因 `notifyDone=false` 不发 `citations`/`done` | 1 |

   （上表「非空后取消」补充自 `chat_ask.go:532–533,569`：`emit(delta)` 返回 false 时 `break`，随后 `ctx.Err()!=nil` 且 `partial!=""`，不命中 `:541` 空文本早退，最终 `:569` `persist(answer, ..., interrupted=true, notifyDone=false)` 落库部分正文但不发 `citations`/`done`。这正是 `B-04`「非空后客户端取消（落 `interrupted=true`）」的代码依据。）
5. **越界检测前会先剥离代码围栏与行内代码（所以 `[99]` 放代码里不越界已实现）**：
   `internal/service/chat_citation.go:105–131` `stripCodeSpans` 会去掉 ```` ```...``` ```` 围栏块和 `` `...` `` 行内代码，再提 `[n]` 编号；`hasOutOfBoundsCitation`（`:186–199`）用「提取出的不同编号数」与 `parseCitationRefs(answer, n)` 过滤后的有效编号数比较，无资料（`n==0`）时任何 `[n]` 都越界。因此：
   - mock 输出 `[999]` 要放在普通中文句子里，**不要**包在反引号内；
   - QA 可以直接用 mock 或自定义输出测试计划 AC-07 里的「代码围栏/行内代码中的 `[99]` 不触发越界」（当前 `DEV0` 代码已支持，建议把注释同步进 Swagger 描述走 `B-04`）。
6. **`rerank` 失败是静默降级而不是报错；分数按原始下标回填**：
   - `internal/service/search.go:276–305` `tryRerank`：rerank 未配置、resolver 报错、`Rerank` 返回 err 或返回分数长度不等于候选数时，都返回 `(原 hits, false)`，只记录 metrics 不中断；所以 `rerank--http-500` / `rerank--timeout` 的断言必须是「检索/问答继续成功、`reranked=false`、顺序保持未精排顺序」，不能断言整体请求失败。
   - 排序在 `search.go:309–313` 由调用方按 `scores[i]` 做 `sort.SliceStable`（同分保持 RRF 原序），随后 `params.min_relevance` 按 **`score >= floor`** 截断（`:316–324`）。因此 mock 只需把 `results` 里正确的 `(index, relevance_score)` 给准。
7. **`embedding` 维度期望的真实逻辑（`mockllm.go:20` 注释已过时）**：
   - `mockllm.go:20` 写「与 `chunks.embedding vector(1024)` 对齐」是旧描述；`schema.up.sql:245` 现在是 `embedding vector NOT NULL`（不限定维度），`schema_0001:24–25` 显式改成了 `TYPE vector` 并增加 `embedding_dim` 列与触发器；
   - `openai.go:180–187` `embeddingDims`：只有模型 `params` 配了正整数 `dimensions`/`dims` 才 `hasExplicit=true` 并在请求里带 `dimensions`；未配时以**本批第一条向量长度**为 `actualDims`（`openai.go:312–329`），只拒绝 `0` 维和「批内长度不一致」。
   - 所以 wrong-dims 若只傻傻返回「统一 768 维」而测试模型条目又没配 `params.dimensions`，**`Embed` 会返回成功**，把 768 维向量写进库！必须按护栏 §5.3 / 本表 B.5 的双分支契约实现（或在测试条目强制配 `params.dimensions` 并要求请求带 `dimensions` 时返回不同长度，同时无 `dimensions` 分支也做对，二者不冲突）。
8. **「chat 调用增量 = 0」不能单独证明「零命中固定回复」——必须同时断言事件帧**：
   `chat_ask.go:434–437`（检索失败）与 `:492–495`（零命中短路）都**不会调用 chat**，两者的 chat 计数增量都是 `0`！区别在于：
   - 真正的零命中：emit `delta`（内容固定为 `noRetrievalAnswer`：「知识库中没有找到与这个问题相关的内容。请换个说法再试，或确认相关文档已经上传并完成索引。」，`chat_ask.go:577`）→ 落库 → emit `done`（无 `citations`），**无 `error` 事件**，chat 计数增量 = 0；
   - embedding/检索故障：emit `error`（如 `RETRIEVAL_001`），**无 `delta` 固定文案、无 `done`**，chat 计数增量 = 0。
   因此 `AC-07` 零命中测试若只查 chat 计数增量 = 0，遇到 mock 向量配错导致检索报错时也会假绿！评审时必须把这条写进 Qa 验收标准（用空知识库提问天然 `len(hits)==0`，只要 KB 确实为空且不配会报错的 embedding 模型，固定文案 + `done` + 无 `error` + chat 增量 0 四条件一起断言即严密）。
9. **Docker 容器拓扑下 `/_test/*` 的来源 IP 不是 `127.0.0.1`**：
   若测试脚本在宿主机通过 `127.0.0.1:<映射端口>` 访问容器里的 mock，Docker 用户态代理/bridge NAT 使 mock 看到的 `r.RemoteAddr` 是网关 IP（如 `172.18.0.1`）。因此控制端点保护必须采用「**默认关闭（返回 404）+ 显式测试 flag 开启 + 宿主机只绑 `127.0.0.1` 端口 / 不公网暴露 + reset 按前缀防误清**」组合，而不能只写 `if clientIP != "127.0.0.1" { 403 }` 导致容器化 `api-e2e` 全部拿不到 stats。
10. **排期衔接提醒（计划 §10.1 Alg 向量建议 18:00 晚于评审会 16:00）**：
    计划 §10.1 给算法工程师（Alg）的「mock 向量建议」截止时间是 **D2 18:00**，而 Mock 接口评审会 16:00 结束。处理方式：
    - 若 `Alg` 确认参与（D1 18:00 确认）：由 PMO/Arc 请 Alg 把「分词/子串哈希向量特征建议」提前到 **D2 15:00 前**以文字形式发进 `E-03` Issue（不动评审会时间）；
    - 若 Alg 建议只能 18:00 给：评审会按 B.2 先把**接口形式、L2 归一化与确定性约束、维度规则、单测断言框架**批准通过；词项特征/权重细节和具体 `Δ` 数值作为 `有条件通过` 的条件项登记在 B.10，由 Arc 在收到 Alg 建议（D2 18:00 后）与后端 B 实测值后于 **D2 20:00 前**在 `E-03` Issue 回复确认定稿，不推翻接口结构、不阻塞后端 B 16:00 起写框架代码。
    - 若 `Alg = 0`（不参与）：直接由 Arc + 后端 B 按 B.2 框架定分词哈希方案，无外部依赖。
