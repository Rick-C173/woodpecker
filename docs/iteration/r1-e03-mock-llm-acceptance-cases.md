# E-03 可判别、可故障注入 `mock-llm` 验收用例表

> - **版本 / 编制日期**：v1.0（D2 12:00 评审输入稿）/ 2026-12-25（Asia/Shanghai）
> - **编写人**：测试工程师（`Qa`）；**被测实现主负责人**：后端开发工程师 B（`Be B`）；**方案审批 / 评审主持**：系统架构师（`Arc`，D2 15:30–16:00）；**审查**：`woodpecker`
> - **依据**：迭代计划 §4.2 `E-03`、§6.2 `AC-06`–`AC-09`/`AC-11`、§10.1；代码核对基于 `DEV0 = 748218cbf93268b49878db714be52533218a5ef7`（`internal/mockllm/mockllm.go`、`internal/llm/openai.go`、`internal/service/chat_ask.go`、`search.go`、`chat_citation.go`）及 `go-openai@v1.43.0` 源码。
> - **状态声明（不虚构评审结论）**：本文编写时尚未到 D2，**D2 15:30 mock 接口评审尚未召开、E-03 代码尚未合入**，因此下表全部用例当前状态均为 **待执行（Not Run）**，没有任何“已通过”结论。标记 **【待评审冻结】** 的命名/字段细节为 Qa 提案，最终以 D2 16:00 前写入 `E-03` Issue/文档与 G-02 护栏的书面结论为准。
> - **关联交付**：测试总策略见 [r1-test-strategy-and-acceptance-matrix-v1.md](./r1-test-strategy-and-acceptance-matrix-v1.md)；E-04 首批场景（不依赖本表 E-03 新能力）见 [r1-e04-first12-scenarios.md](./r1-e04-first12-scenarios.md)。

---

## 1. 验收分层、执行入口与命名防假绿约定

### 1.1 三层验收分工（互不替代，不混计 AC 配额）

| 验收组 | 内容 | 执行方式与代码位置 | 主写 / 执行 | 通过判据与门禁归属 |
|---|---|---|---|---|
| **A. Go 包内单测与 `-race`** | 向量数学性质、模式解析、计数与 ring buffer 并发安全、原有用例回归 | `internal/mockllm/*_test.go`，命令 `go test -race -count=2 ./internal/mockllm/...` | `Be B` 主写（E-03 内）；`Qa` 独立复跑并核对“原测试断言未改” | 100% pass、`0` race 报告；CI `lint`/`backend`/`race` 绿（`race` job 视改动范围纳入 mockllm） |
| **B. Qa 独立线协议黑盒验收（本文 §3–§5）** | 直接以 HTTP/SSE/JSON 客户端打 mock-llm 数据面与 `/_test/*` 观测面，验证 wire format、flush、截断方式、维度、rerank 下标映射、故障隔离与计数 | **Python 3 标准库**脚本，放 `tests/mockcontract/`（如 `test_mock_llm_contract.py`），运行 `python3 -m unittest discover -s tests/mockcontract -p 'test_*.py' -v` | `Qa` 主写并独立执行 | **不放进 `tests/apie2e/`**：E-04 的 `api-e2e` job 只 `discover` `tests/apie2e`，直接打 mock 的测试若混入会被迫要求 `api-e2e` job 额外开放 mock 管理面，且会混淆 AC 顶层配额。可在 CI `backend`/`postgres` 附带步骤或 E-03 PR 验收 job 中独立运行（非 8 必需 job 名之一，除非 G-04 另批） |
| **C. 经 Woodpecker `server` 触发的下游联动** | 用扩展 mock 驱动检索 rerank 改变顺序/降级、SSE 越界 `reset`/二次越界、中断落库、续写 prompt 历史裁剪、MCP `reset` 消费 | 写入 `tests/apie2e/` 的 B-01 方法（命名 `test_ac06_b01_*`、`test_ac07_b01_*`、`test_ac08_b01_*`、`test_ac09_b01_*`、`test_ac11_b01_*`）及 Go 集成测试 | `Qa` 主写黑盒；`Be B` 负责服务端状态机修复 | 计入 §6.2 对应 `AC` 组配额（详见 [r1-test-strategy-and-acceptance-matrix-v1.md](./r1-test-strategy-and-acceptance-matrix-v1.md) §2），**不计入 E-04 首批 12 个**；E-04 首批 12 个**完全不依赖 E-03** |

**B 组环境变量**：`MOCK_DATA_BASE_URL`（mock OpenAI 数据面根地址，默认 `http://127.0.0.1:19999`，**不带** `/v1`，脚本自行拼 `/v1/...`）；`MOCK_ADMIN_BASE_URL`（`/_test/*` 观测面地址，默认同 `MOCK_DATA_BASE_URL`；若评审采用独立 loopback 管理端口则单独指向 `http://127.0.0.1:<admin_port>`）。每次用例运行生成唯一 `run_tag = "r1m-" + uuid4().hex[:8]`，测试结束按 run/model 调用 `/_test/reset` 清理自己的计数状态。

### 1.2 模型名与后缀约定（提案，【待评审冻结】）

- **基名**：保留 `mock-embedding`、`mock-chat` 作为默认旧行为；rerank 基名建议 `mock-rerank`（旧实现不校验 `model` 字段，扩展后对带 rerank 模式后缀的模型名路由到对应故障/排序逻辑）。
- **新模型名 / 后缀方案**：建议统一采用 `<base>--<mode>`（双连字符分隔，纯 ASCII 字母数字与 `-`，避免 `:`、`/` 被 URL/标签/解析器特殊处理），例如 `mock-chat--bad-citation-once`。旧模型名 `mock-chat`、`mock-embedding`、`mock-rerank`（裸基名）行为 100% 不变。
- **防“拼错后缀静默回退正常”假绿硬规则（Qa 强制要求）**：
  - 凡模型名以 `mock-chat--`、`mock-embedding--`、`mock-rerank--` 开头，但 `<mode>` **不在已支持枚举内**（含空后缀 `mock-chat--`、拼写错误 `mock-chat--bad-citaion-once`），mock **必须返回 HTTP 400**（JSON error body，含 `"unknown mock mode"` 提示）并计入 `errors`/`rejected` 计数，**绝不静默按默认正常模式回答**！
  - 否则测试者把 `bad-citation-once` 拼错成正常分支未匹配的名字时，mock 会返回正常 `[1]` 回答，制造“越界一次后第二次恢复正常”的假绿。
  - 非 `mock-*` 前缀的任意模型名（旧调用方可能自定义模型名）继续按默认兼容行为处理（chat 两段流、embedding 1024 单位向量、rerank `1.0 - i*0.01`），保证向后兼容。
- 脚本集中用一个字典 `MODEL_NAMES` 映射逻辑模式名 → 实际模型字符串，评审若改用其他分隔符只改一处常量。

### 1.3 扩展模式枚举总表（建议）

| 能力域 | 模式（`<mode>`） | 建议完整模型名 | 线协议核心行为（mock 侧） | Woodpecker 下游预期（联动组 C 依据） |
|---|---|---|---|---|
| Chat | （裸基名 / 默认）`normal` | `mock-chat` | 旧两段流：`啄木鸟冒烟：这是 mock 模型的` + `确定性回答 [1]。`，末尾 `finish_reason:"stop"` 空 delta + `data: [DONE]`；非流式 `stream:false` 返回 `ChatAnswer` JSON | 非空 KB 命中后正常 `delta* → citations? → done`；正文含 `[1]` 且 `len(hits)>=1` 时发 `citations`（1 条） |
| Chat | `bad-citation-once` | `mock-chat--bad-citation-once` | 该模型**自上次 reset 后第 1 次** chat 输出含 `[999]` 的非空正文（如 `错误引用回答 [999]。`）并正常 `[DONE]`；**第 2 次及以后**输出正常含 `[1]` 正文（如 `正常引用回答 [1]。`）并含 `[DONE]` | `attempt=0` 检出越界 → `chat_ask.go:564` `continue` → **发且仅发 1 次 `reset`**（`chat_ask.go:508–512`）→ 第二次 `[1]` → `delta* → reset → delta* → citations? → done`；落库只含 reset 后正文，无 `[999]` |
| Chat | `bad-citation-always` | `mock-chat--bad-citation-always` | 第 1、2 次均输出含 `[999]` 的非空正文并正常 `[DONE]`（2 次后第 3+ 次仍输出 `[999]`，便于超时/重试验证计数） | `chatMaxAttempts=2`：第 2 次仍越界 → 严格按 `Pdm` D4 12:00 签署方案 A 或 B（见 §3.4 用例 B-08/B-09 双分支）；硬不变量：成功落库正文无悬空 `[999]`，在线有且仅有 1 个终态（`done` 或 `error`） |
| Chat | `pretoken-stall` | `mock-chat--pretoken-stall` | 接收请求后**不发送任何 `data:` 内容 chunk**（也不发送 `[DONE]`），阻塞直到请求 `ctx` 取消（客户端断开/超时）或兜底上限（建议 60s）到期后关闭；维护 `inflight` 计数，退出时 defer 递减 | 客户端主动断开（停止生成）：非空判断 `partial == ""` 且 `ctx.Err() != nil` → **新提问不落空占位 assistant 消息；重生成原好答案与旧引用不动**（`chat_ask.go:539–544`）；上游无文本超时取消同理 |
| Chat | `midstream-error` | `mock-chat--midstream-error` | 先发 **≥2 个非空 delta**（如 `"前半段"`、`"中间段"`）并逐帧 flush，**不发 `finish_reason:"stop"`、不发 `[DONE]`**，然后 **Hijack 底层连接直接关闭**（传输层截断，模拟 TCP 异常断开，见 §3.4 实测依据） | 客户端收到 `unexpected EOF`（非 `io.EOF`）→ `streamErr != nil` → 已收非空文本落库 **`interrupted=true`**，随后发 `error` 帧：`code="LLM_001"`、携带 `message_id`（`chat_ask.go:545–556`）；立即读历史接口能读到同一 `message_id` |
| Chat | `empty-stream` | `mock-chat--empty-stream` | 返回 HTTP 200 `text/event-stream`，仅发 `finish_reason:"stop"` 空 delta（或纯空白 `"  "` delta）后正常发 `data: [DONE]` 并正常结束 HTTP body | `streamErr == nil` 且 `strings.TrimSpace(content) == ""` → 发 `error`：`code="LLM_002"`、`message="模型服务无有效响应"`（`chat_ask.go:558–561`），**不带 `message_id`，不落 assistant 占位**（重生成原答案不动） |
| Chat | `http-500`（建流失败扩展，**建议新增**） | `mock-chat--http-500` | 在写任何 SSE header 前返回 **HTTP 500**、`Content-Type: application/json`，body `{"error":{"message":"injected chat 500","type":"server_error"}}` | `CreateChatCompletionStream` 返回错误 → `ChatStream` 直接返回 `err` → `chat_ask.go:514–517` 发 `error`：`code="LLM_001"`、无 `message_id`、不落 assistant 消息（满足 §6.2 AC-08 ③“建流失败触发 `LLM_001`”；亦可用停 mock 或指向关闭端口替代，评审二选一） |
| Chat | `code-fence-citation`（**建议新增**，正常变体） | `mock-chat--code-fence-citation` | 输出正文含一个真实引用 `[1]`，同时包含围栏代码块 ```` ```go\nx := arr[99]\n```` 与行内代码 `` `list[99]` ``（代码内 `[99]` 不在代码外出现），正常 `[DONE]` | `stripCodeSpans` 剔除代码后只识别 `[1]` → **不触发越界、不出现 `reset`**、`chat` 调用增量 = **1**、`citations` 恰 1 条（`seq=1, source_index=1`）。满足 §6.2 AC-07 代码围栏 `[99]` 不触发越界（包级已有 `chat_citation_test.go` 覆盖，此项补跨进程黑盒证据） |
| Chat | `slow-stream`（**建议新增**，供 AC-09 慢生成与取消测试） | `mock-chat--slow-stream`（可带固定段间隔如每段 80ms 共 20 段） | 分多段（≥10 段）小步输出非空 delta，每段 sleep 固定间隔（建议 50–100ms）并 flush；客户端断开时 `r.Context().Done()` 立即退出循环、递减 `inflight`、不 panic；未取消时末尾正常输出含 `[1]` 段与 `[DONE]` | 用于：① 非空后客户端 close socket → 落 `interrupted=true`；② 慢速旧生成与快速新生成（普通模型）交错完成 ≥20 轮 → 旧 `gen_version` 被 `SaveGeneratedMessage` 拒绝，在线旧流收到终态 `error`（`chat_ask.go:461–466` 代码 `INTERNAL`）而非无终态 EOF |
| Embedding | （裸基名 / 默认） | `mock-embedding` | 旧行为：1024 维 `v[0]=1` 其余 0，兼容 `input` 为 string 或 `[]string` | 旧单测不改断言全绿；E-04 首批用例可用（非空库恒有向量命中，零命中测试须用**空库**） |
| Embedding | `semantic`（可判别向量，建议作为新模型名 `mock-embedding-semantic` 或后缀 `mock-embedding--semantic`，评审定其一） | `mock-embedding--semantic`（提案） | 基于分词/子串哈希投影到 `dimensions`（若请求带 `dimensions` 则取之，否则默认 1024）并 **L2 归一化**；内容确定性与顺序确定性 | 支撑 `AC-06` ①向量主导命中与关键词/pg_trgm 命中区分；相同文本距离 0、相关文本余弦相似度显著高于无关文本（差值 ≥0.2） |
| Embedding | `http-500` | `mock-embedding--http-500` | 返回 HTTP 500 JSON error body | 向量化失败：检索报错（问答走 `retrievalErrorCode` → `RETRIEVAL_001` 或业务码透传），**绝不静默无引用直答（chat 计数增量 = 0）**；摄取任务失败且错误文案不含密钥 |
| Embedding | `timeout` | `mock-embedding--timeout` | 阻塞直到请求 `ctx` 取消（客户端超时/断开）或 60s 兜底后关闭，维护 `inflight` | 与 `http-500` 相同的失败收口（无静默直答、任务/文档状态终态一致、无永久卡死），结束后 mock `inflight` 回落到 0 |
| Embedding | `wrong-dim` | `mock-embedding--wrong-dim` | 固定返回**错误维度**向量（例如默认/期望 1024 时返回 768 维全为非零随机感确定性值的合法 JSON 数组），`data` 条数与 `input` 完全一致、`index` 从 0 连续正确、HTTP 200 | 当条目 `params={"dimensions":1024}` 时，`openai.go:324` 直接返回 `ErrBadResponse`（“向量化维度不一致”）→ 摄取失败/检索失败，**不写坏维度向量入库** |
| Rerank | `lexical`（词项重叠精排，建议 `mock-rerank--lexical` 或新基名 `mock-rerank-lexical`，评审定） | `mock-rerank--lexical`（提案） | 按 `query` 与每个 `documents[i]` 的词项重叠度（如 BM25-lite/词频覆盖或子串命中加权）计算确定性分数；`results` 元素 `index` 必须为**原输入 `documents` 下标**，`relevance_score` 为该下标分数 | 开启 rerank 后顺序与未开 rerank 的 RRF 序不同（证明 rerank 真被调用且改变排序），且检索响应 `reranked=true` |
| Rerank | `http-500` | `mock-rerank--http-500` | 返回 HTTP 500（JSON error body） | `search.go:248–249,316–325` `tryRerank` 失败降级为 RRF 排序：检索 HTTP 200、候选仍返回、响应 **`reranked == false`**、mock rerank 调用计数增量 > 0 |
| Rerank | `timeout` | `mock-rerank--timeout` | 阻塞至请求 `ctx` 取消或客户端超时后结束（兜底 60s） | 降级 RRF：检索 HTTP 200 返回候选、`reranked == false`、降级不静默（指标/响应标记可观测），`inflight` 最终归零 |

---

## 2. 客户端解析侧已核实的代码契约（写断言前必读，全部有行号依据）

1. **`base_url` 拼接**：`openai.go:41` `cc.BaseURL = strings.TrimSuffix(cfg.BaseURL, "/")`，rerank `openai.go:375` `strings.TrimSuffix(cfg.BaseURL, "/") + "/rerank"`。因此模型服务 `base_url` 必须配成 `http://<host>:<port>/v1`，客户端实际请求 `/v1/chat/completions`、`/v1/embeddings`、`/v1/rerank`。mock 必须在这三个路径上服务（与现有 `mockllm.go:31–33` 一致）。
2. **Embedding 校验（`openai.go:296–331`）**：
   - 请求带 `params.dimensions`（或 `dims`）时发送 `"dimensions": N` 到请求体（`openai.go:301–302`），期望维度 `actualDims` 初始化为该 `N`；
   - `len(resp.Data) != len(texts)` → `ErrBadResponse`（`:308`）；`d.Index` 越界 → `ErrBadResponse`（`:314`）；`got != actualDims`（首条为基准或显式 `dimensions`）→ `ErrBadResponse`（`:324–328`）；
   - 赋值按 `res[d.Index] = d.Embedding`（`:329`）——**所以 mock 返回的 `index` 必须与输入顺序对应**，乱序返回但 `index` 正确是合法的；建议 mock 默认顺序返回 `index=0..n-1`。
3. **Rerank 分数映射与降级（`openai.go:399–403`、`search.go:248–249`）**：Woodpecker 按 `out[r.Index] = r.RelevanceScore` 回填长度为 `len(docs)` 的数组——未出现在 `results` 里的下标分数为 **0**！因此 mock rerank 若按 `top_n` 截断 `results` 条数，被截掉的文档分数会变为 0，可能误触发后续 `min_relevance` 阈值剔除（`search.go:316–323`）。**Qa 推荐：mock 始终返回全部 `len(documents)` 个元素的分数（`results` 长度 = `len(documents)`，`index` 覆盖 `0..len-1` 不重复），`top_n` 可用于排序参考但不截断元素**，把截断留给服务端既有逻辑。【待评审冻结，见 §6 问题 4】
4. **SSE 帧消费（`go-openai@v1.43.0` `stream_reader.go:48–106` + `internal/llm/openai.go:223–275`）**：
   - 流式请求固定带 `"stream": true` 和 `"stream_options": {"include_usage": true}`（`openai.go:209–215`）；mock 可忽略 `stream_options`，不返回 `usage` 也能正常跑（token 数服务端有兜底估算 `tokenCounts`）。
   - 客户端按 `data: ` 前缀逐行读取 JSON，`choices` 为空时跳过（除非带 `usage`），`delta.content` 为空且 `usage` 为空时跳过（`openai.go:252–265`）。
   - **正常结束标志**：发送 `data: [DONE]\n\n`（`go-openai` 将其置为 `isFinished` 并返回 `io.EOF`）；末帧建议同时带 `choices[0].delta={}`、`finish_reason:"stop"`（与旧 mock `mockllm.go:89–99` 一致）。

---

## 3. A/B 组：mock-llm 自身黑盒与线协议验收用例（Qa 主写执行）

> 每条用例前置均假设：mock-llm 新二进制已启动并可访问 `MOCK_DATA_BASE_URL` / `MOCK_ADMIN_BASE_URL`；每个涉及计数或第几次调用的用例，开始前先执行 `POST /_test/reset` 清理本用例使用的模型名计数（隔离方式以 §4 契约为准）。
> **“用例通过”的统一前提**：以下 A/B 组全部用例直接针对 mock-llm 验证，不需要启动 Woodpecker `server`。标 `联动预期` 的列是给组 C（经 `server`）引用的，不作为 A/B 组直接断言对象。

### 3.1 向后兼容与基础 OpenAI 线协议（用例组 M-BASE）

| 用例 ID | 前置条件 | 步骤与输入 | 预期结果（可判定硬指标） | 依据 |
|---|---|---|---|---|
| `M-BASE-01` 旧 `mock-chat` 非流式兼容 | 裸模型名 `mock-chat` | `POST /v1/chat/completions`，body `{"model":"mock-chat","stream":false,"messages":[{"role":"user","content":"hi"}]}` | HTTP `200`，`Content-Type` 含 `application/json`；JSON `object=="chat.completion"`，`choices[0].message.content == "啄木鸟冒烟：这是 mock 模型的确定性回答 [1]。"`（与 `mockllm.ChatAnswer` 常量完全一致） | `mockllm.go:18–20,49–62`；计划 E-03 向后兼容 |
| `M-BASE-02` 旧 `mock-chat` 流式两段与 `[DONE]` | 裸模型名 `mock-chat` | `POST /v1/chat/completions`，`stream:true`，按原始字节流边收边计时 | HTTP `200`；`Content-Type: text/event-stream`；收到 `data:` 帧 ≥3，拼接非空 `delta.content` 恰等于 `ChatAnswer`（两段拼接：`啄木鸟冒烟：这是 mock 模型的` + `确定性回答 [1]。`）；末段前有 `finish_reason:"stop"` chunk；最后一条数据行为 `data: [DONE]` 且随后连接正常关闭；首个非空 delta 在请求发出后 2s 内到达（证明分帧 flush 而非缓冲到最后一次性写） | `mockllm.go:65–103`；E-03“分帧 flush、`[DONE]`” |
| `M-BASE-03` 旧 `mock-embedding` 恒单位向量与单/多输入 | 裸模型名 `mock-embedding` | 分别发 `input` 为字符串 `"abc"` 与数组 `["a","b","c"]` | 均 HTTP `200`；`object=="list"`；`len(data)` 分别 = 1、3；`data[i].index == i`；每个 `embedding` 长度恰为 1024 且 `v[0]==1.0`、其余分量均为 0；`model` 回显请求值 | `mockllm.go:106–153` |
| `M-BASE-04` 旧 `mock-rerank` 固定递减分 | 裸模型名 `mock-rerank`（或非 `mock-` 自定义名） | `POST /v1/rerank`，`{"model":"mock-rerank","query":"q","documents":["d0","d1","d2"],"top_n":3}` | HTTP `200` JSON；`results` 长度 3；`index` 为 `0,1,2`（顺序或集合一致且每个 `index` 只出现一次），对应 `relevance_score` 为 `1.0`、`0.99`、`0.98`（浮点容差 `1e-9`） | `mockllm.go:162–178` |
| `M-BASE-05` 原有 Go 单测零改动回归 | 拉取 E-03 PR 分支 | ① `git diff <base>...HEAD -- internal/mockllm/mockllm_test.go` 人工/脚本核对无删除或修改原有测试断言（只允许文件末尾新增或另建 `*_test.go`）；② `go test -count=1 -v ./internal/mockllm/...` | 原测试函数（逐一比对基线 `func Test` 名单）全部存在且原断言表达式未被弱化/删除；命令退出码 0，所有原测试 `PASS` | 计划 E-03“`mockllm_test.go` 原有测试不改断言仍全绿” |
| `M-BASE-06` `/healthz` 存活与错误方法 | mock 运行中 | ① `GET /healthz`；② `GET /v1/chat/completions`（错误方法） | ① HTTP `200` 且 body 为 `ok`；② HTTP `405` | `mockllm.go:27–28,43–45` |

### 3.2 非均匀确定性向量（用例组 M-EMB）

| 用例 ID | 前置条件 | 步骤与输入 | 预期结果 | 依据 |
|---|---|---|---|---|
| `M-EMB-01` 确定性与位级可重复 | 启用 `semantic` 模式 | 固定 5 个文本（含中文、英文代码标识符、混合符号）数组作为 `input` 调 3 次；再拆成单条逐个调用 | 3 次批量调用返回的每个向量**逐元素完全相等**（float 序列位级一致，非仅近似）；同一文本在批量与单条输入中返回向量一致（或仅因批次位置差异为 0 差异——若实现仅依赖文本内容哈希，应完全一致） | 计划 E-03“同输入多次调用逐位一致” |
| `M-EMB-02` 非恒向量与 L2 归一化 | 启用 `semantic` 模式 | 输入 `"令牌桶限流 每分钟 配额"` 与 `"跨洋海运 集装箱 季风"` | 两向量均非全零、`len==1024`（未指定 dimensions 时）；各向量 L2 范数在 `[0.99999, 1.00001]`；两向量不完全相同，余弦相似度 `< 0.99`（排除旧 mock 恒向量距离恒 0） | 计划 E-03 可区分向量 |
| `M-EMB-03` 相关/无关余弦间隔 ≥0.2 | 启用 `semantic` 模式 | 固定测试对：相关对 `T1="令牌桶限流算法 控制每分钟请求配额"`、`T2="限流器按分钟窗口限制请求配额"`；无关对 `T3="深海鱼类洄游与珊瑚礁生态"`（或不含共同业务词项的无关长句）。计算 `cos(T1,T2) - cos(T1,T3)`（用标准库 `math` 实现余弦） | **余弦相似度差值 ≥ 0.2**（计划底线）；建议实现目标 ≥0.3 并**把实测固定数值写死进 Go 单测阈值常量**（评审确认写死值）；同时验证交换输入顺序结果不变 | 计划 E-03“差值 ≥0.2，具体数值由实现实测写死” |
| `M-EMB-04` 指定 `dimensions` 维度响应 | 启用 `semantic` 模式，条目 `params={"dimensions":512}` | ① 直接发请求体含 `"dimensions":512`；② 经 `OpenAIProvider` 或直接 HTTP 验证返回维度 | 每个返回向量 `len(embedding) == 512`（若评审决定不支持 `dimensions` 请求字段而固定 1024，则本用例改为明确验证“文档声明不支持 dimensions，且测试建条目不得配非 1024 dimensions”——**评审必须二选一拍板，禁止含糊**）【待评审冻结，见 §6 问题 3】 | `openai.go:138–139,296–303` |
| `M-EMB-05` 空输入不异常 | 启用 `semantic` 模式 | `input: []` 或 `input: ""` | 不 panic、不 500；`input:[]` 返回 `200` 且 `data:[]`（Woodpecker 端对空 `texts` 根本不发 HTTP，`openai.go:286`，直接 HTTP 测只验证 mock 健壮性） | 代码健壮性 |

### 3.3 可验证 rerank（用例组 M-RNK）

| 用例 ID | 前置条件 | 步骤与输入 | 预期结果 | 依据 |
|---|---|---|---|---|
| `M-RNK-01` 词项重叠分数区分度 | `lexical` 模式 | `query="asynq zombie task recovery"`，`documents=["asynq worker 心跳与僵尸任务 recovery 超时回收", "cookie recipe baking oven temperature", "database migration checksum lock"]` | HTTP `200`；`results` 中 `index==0` 的 `relevance_score` 显著高于另外两个（差值 ≥0.2 或实现定义的明确单调间隔）；`relevance_score` 均为有限数值（非 NaN/Inf，JSON 可解析） | 计划 E-03 按查询-文档词项重叠打分 |
| `M-RNK-02` 返回乱序时 `index` 仍为原下标 | `lexical` 模式 | `query="quasar"`，`documents=["unrelated alpha","quasar astrophysics jet","another unrelated beta"]`（目标文档原下标为 1） | `results` 中 `index==1` 的对象 `relevance_score` 最高（即使 `results` 数组把该对象排在第 0 个位置，`index` 字段仍是 `1` 而非 `0`）；所有 `index ∈ [0,2]` 且不重复 | `openai.go:400–403` 按 `r.Index` 映射，防“按数组位置当 index” bug |
| `M-RNK-03` 全量分数不截断（推荐契约） | `lexical` 模式 | `documents` 传 5 条，`top_n` 传 `2` | 按 §2 第 3 点推荐契约：`results` 返回 5 个元素覆盖 `index 0..4`（或若评审决定尊重 `top_n=2` 截断，必须同步确认 Woodpecker `out` 剩余下标分数为 0 的语义不影响本用例目标场景——明确写入契约注释）【待评审冻结】 | `openai.go:344–348,399` |
| `M-RNK-04` 联动：证明 rerank 真改变 Top-1（**组 C，归 AC-06**） | E-03 合入；`server` 拆分模式；构造两篇文档 A、B：使未开 rerank 时 RRF 初排 Top-1 = A，而 A 与查询词项重叠低、B 与查询重叠高（通过控制文档长度/词项重复度与查询向量特征构造；若 RRF 序难以精确控制为 A 第一，允许通过 mock 固定注入排序或通过 KB 关闭/开启 rerank 对比 `reranked` 标志与顺序） | ① KB 未配 rerank 调 `GET /api/v1/kbs/{kb}/search?q=...` 记录 `items` 的 `document_id` 顺序 S0 与 `reranked`；② 用 `tenant_admin` 配库级 rerank（`PATCH /api/v1/kbs/{kb}/model-config` 或全局默认 rerank entry）指向 `lexical` 模型后再查同 `q`，记录顺序 S1、`reranked` 与 `GET /_test/stats` rerank 计数 | 第一次 `reranked=false`、rerank 调用计数增量 = 0；第二次 `reranked=true`、rerank 调用计数增量 ≥1、S1 的 Top-1 ≠ S0 的 Top-1（即 S1[0] 变为目标文档 B）。若构造数据两轮 S0[0] 碰巧等于 B，判**测试数据构造无效**（换夹具重来，不能判通过） | 计划 E-03“使 rerank 后 Top-1 与未重排前初始候选顺序不同”；B-01 三层断言 |

### 3.4 Chat 故障模式与特殊流（用例组 M-CHT）

| 用例 ID | 前置条件 | 步骤与输入 | 预期结果（mock 侧线协议硬断言 + 联动预期） | 依据 |
|---|---|---|---|---|
| `M-CHT-01` `bad-citation-once` 首次越界、二次恢复且按模型隔离 | 新建专用模型名 `mock-chat--bad-citation-once` 并先 `POST /_test/reset` 清该模型计数 | 连续对该模型发 3 次流式 chat 请求 | 第 1 次：HTTP 200、`text/event-stream`，拼接正文含 `[999]` 且非空，有 `finish_reason:"stop"` 与 `[DONE]`；第 2 次：正文含 `[1]` 且**不含 `[999]`**，正常 `[DONE]`；第 3 次：正文正常含 `[1]`、不含 `[999]`。**计数增量：本模型 chat = 3；裸 `mock-chat` 的 chat 计数增量 = 0**（证明计数按 model 隔离） | 计划 E-03；`chat_ask.go:507–513,564–566` |
| `M-CHT-02` `bad-citation-once` 下游 SSE 序列（**组 C，AC-08①**） | KB 内至少有 1 条 `ready` 文档可命中（确保 `len(hits)>=1`，使 `[1]` 为合法引用）；`tenant_admin` 建一个指向 `mock-chat--bad-citation-once` 的 chat 条目并传 `model_entry_id`（或设默认后测试完恢复）；`/_test/reset` 该 mock 模型 | `POST /api/v1/conversations/{c}/messages`（body `{"content":"测试引用重试 <run>","model_entry_id":<id>}`），记录全部 SSE 帧与相对时间 | HTTP 200 SSE；事件类型序列形如 `["delta",...,"reset","delta",...,"citations"?, "done"]`（允许中间穿插 `ping` 不计）；**`reset` 出现次数恰为 1**；`reset` 之后拼接的 `delta.content` 不包含 `reset` 前的文本（不拼接），最终完整正文含 `[1]`、不含 `[999]`；`done` 有且仅有 1 个且 `message_id>0`；mock `chat` 调用增量 **恰为 2**；`GET /api/v1/conversations/{c}` 历史里该 `message_id` 的 `content` 与 SSE `reset` 后拼接正文完全一致，`citations` 与历史消息 `citations` 一致且每条满足 `source_index ∈ [1, len(hits)]` | §6.2 AC-08①；B-04 专项 |
| `M-CHT-03` `bad-citation-always` 两次均越界（**组 C，AC-08②**） | 专用 `bad-citation-always` 模型；先 reset；其余同 `M-CHT-02` | 发起 Ask（另建一条好答案后对该回答调 `Regenerate` 验证保留原答案分支） | **前置闸门**：`Pdm` 必须在 D4 12:00 前签署方案 A 或 B，未签署前本用例标记 **Blocked-Decision（不是 Pass，也不是 Skip——准出前必须解封）**。<br>• **若选方案 A（推荐）**：① 新 Ask：收到且仅收到 1 个终态帧且类型为 `error`（非 `done`），正文无成功落库的新坏 assistant 消息（查历史确认未新增含悬空 `[999]` 的 assistant 行；user 提问按代码现状保留）；② 对已有好答案 Regenerate：原好答案内容与旧 `citations` 保持不变，**不覆盖成坏答案**。<br>• **若选方案 B（清洗后落库）**：终态 `done`，落库与 SSE 最终正文**不含 `[999]` 等越界编号**，且正文中每个 `[n]`（排除代码块/行内代码）都能在该消息 `citations` 中找到 `source_index == n` 的映射。<br>两方案共同：mock chat 调用次数 == 2（1 次重试后终止），`reset` 帧数 ≤1 | 计划 §6.2 AC-08②、B-04 产品规则 1（`chat_ask.go:564–569` 现状第二次越界仍落库且 `citationsOf` 过滤，存在悬空编号风险） |
| `M-CHT-04` `pretoken-stall` 阻塞至取消与资源释放 | 模型 `mock-chat--pretoken-stall`；`/_test/reset` | 线程 A 发 `stream:true` 请求；主线程等待直到 `GET /_test/stats` 显示该模型 `inflight >= 1`（超时 3s 未进入挂起判失败）；保持 1.5s 确认未收到任何非空 delta；随后关闭客户端 socket（模拟用户停止生成）；轮询 `inflight` 最长 5s | 阻塞期间：客户端 0 个非空 content delta（不提前发 `[DONE]` 或正常答案）；连接保持打开直到客户端主动断开；**客户端断开（ctx 取消）后 ≤5s 内 mock `inflight` 回落到 0**（无 goroutine/连接永久泄漏），mock 进程不 panic、日志无未捕获异常 | 计划 E-03“阻塞直到请求 ctx 取消或测试超时” |
| `M-CHT-05` 首 token 前客户端取消不落占位（**组 C，AC-09①**） | 非空 KB 可命中；chat 模型指向 `pretoken-stall` | ① 新会话发 Ask，等 `inflight>=1` 后客户端 close socket，等待 2s 后 `GET /api/v1/conversations/{c}`；② 先构造一条好答案（普通模型），切 `pretoken-stall` 模型对该答案 `POST /api/v1/messages/{m}/regenerate`（body `{}` 或带模型 ID），等 `inflight>=1` 后 close socket，再读会话详情 | ① 会话历史中**只有 user 提问消息，没有空内容/占位 assistant 消息**，`continuing` 为 false；② 原好答案 `content`、`citations`、`interrupted` 完全未变；两次操作后过 5s 复查仍一致（无迟到写入覆盖） | `chat_ask.go:539–544`；B-04 断开组合 1 |
| `M-CHT-06` `midstream-error` **线协议传输层截断** | 模型 `mock-chat--midstream-error`；`/_test/reset` | 直接 HTTP 流式请求，使用原始 socket/HTTP 客户端逐字节读取直到连接关闭，记录：是否收到 HTTP 200 `text/event-stream`、非空 delta 数、`[DONE]` 是否出现、关闭前是否收到完整 HTTP/1.1 chunked 终止块（`0\r\n\r\n`）或 TCP RST | 收到 HTTP 200 与 `Content-Type: text/event-stream`；收到 **≥2 个非空文本 delta**；**未收到 `data: [DONE]`**；连接在发送非空文本后**异常关闭**（未正常发送 chunked 终止块即断开，或带 RST），**绝不是干净结束的 HTTP body** | 计划 E-03；下方“实测依据”证明干净 EOF 与传输截断在客户端结果截然不同 |
| `M-CHT-07` `midstream-error` 下游落库与终态（**组 C，AC-08③ / AC-09①**） | 非空 KB 可命中；chat 模型指向 `midstream-error` | Ask 提问并完整读 SSE 至 EOF；随后立即 `GET /api/v1/conversations/{c}`；再测一次重生成原好答案 | ① 帧序列先出现 ≥1 个非空 `delta`，随后**有且仅有 1 个终态 `error`**（其后无 `done`/`citations`），`error.data.code == "LLM_001"`，且 **`error.data.message_id` 存在且 >0**（非空中断带 `message_id`，见 `chat.go:432–434`）；SSE 结束后响应流立即 EOF（在线终态后服务端关闭，`chat.go:405–407`）。② 立即读历史：存在 `id == error.message_id` 的 assistant 消息，`interrupted == true`，`content` 恰等于已收到的非空 delta 拼接且非空，`continuing == false`。③ 若对原好答案 Regenerate 且首段前有非空输出则按 `chat_ask.go` 替换语义核对；对 `pretoken` 建流即失败场景原答案不动（本条只验非空中断，另由 `http-500` 用例验零文本重生成原答案不动） | `chat_ask.go:545–556`；`chat_test.go:866–875`；B-04 产品规则 2 |
| `M-CHT-08` `empty-stream` 空流无有效响应（**组 C，AC-08③**） | chat 模型指向 `empty-stream`；非空 KB 可命中 | ① 新 Ask 读完整 SSE 并查历史；② 对一条已有好答案 Regenerate | mock 返回 HTTP 200、`text/event-stream` 且**有 `data: [DONE]`**（或正常 stop chunk + `[DONE]` 收尾），正文累计为空或纯空白。<br>下游：① 新 Ask 收到 `error` 帧（**`code == "LLM_002"`**、`message` 非空、`message_id` 缺省或为 0），无 `done`、无 `citations`，历史里**只新增 user 消息、不新增空 assistant 占位**；② Regenerate：**原好答案正文与引用保持不变**、`error` 无 `message_id`（对照 `chat_test.go:878–898`） | `chat_ask.go:558–562`；计划 AC-08③“`empty-stream` 触发 `LLM_002`” |
| `M-CHT-09` 建流失败 HTTP 500 → `LLM_001`（**组 C，AC-08③**） | chat 模型指向 `http-500`（若评审选“不可达端口”替代，则把模型服务 `base_url` 临时改为指向同机已关闭端口 `http://127.0.0.1:<closed_port>/v1`，测试后恢复） | Ask 提问并读完整响应 | mock 侧（若用 `http-500`）：返回 HTTP 500、`Content-Type: application/json` 含 `error.message`，不返回 `text/event-stream`。下游：HTTP 响应为 200 SSE（因为 `Ask` 先建 SSE 流再异步调模型，见 `chat.go:216`），流内仅一个终态 `error` 且 **`code == "LLM_001"`**、**无 `message_id`**，无 `citations`/`done`；历史中只有 user 消息无 assistant 占位；Regenerate 场景原答案不动 | `chat_ask.go:514–517`；`openai.go:223–227`；§6.2 AC-08③ |
| `M-CHT-10` `code-fence-citation` 代码内 `[99]` 不越界（**组 C，AC-07 扩展**） | chat 模型指向 `code-fence-citation`（若评审不加此模式，本用例转为对既有 `chat_citation_test.go` 包级覆盖的核验并在 B-04 记录黑盒未覆盖原因——但计划 §6.2 AC-07 明确要求，**Qa 强烈建议保留该模式**） | 非空 KB 可命中（保证 `[1]` 有效）下 Ask，读 SSE 并查历史 | 最终拼接正文包含围栏代码块（如 `arr[99]`）与行内代码 `[99]`，且代码外含 `[1]`；**SSE 中 `reset` 帧数 = 0**；`delta* → citations → done`；mock `chat` 调用增量 **= 1**（未发生自动重试！）；`citations.items` 恰 1 条且 `seq=1`、`source_index=1`，历史 `message_citations` 一致 | §6.2 AC-07“代码围栏/行内代码中的 `[99]` 不触发越界”；`chat_citation.go:90–120` |
| `M-CHT-11` `slow-stream` 非空后取消与慢生成 fencing（**组 C，AC-09①③**） | chat 模型指向 `slow-stream`（间隔如 80ms、≥12 段）；另备正常快模型条目 | ① 发 Ask，收到 ≥2 个非空 delta 后客户端 close socket，等 2s 查历史；② 并发生成 fencing（≥20 轮随机交错）：同一会话对同一消息先发起慢速 Regenerate（`slow-stream`），在其输出非空但未完成时再发起一次快速 Regenerate/新提问（按 B-04 实际接口并发语义编排），收集两次 SSE 帧序列与终态，读最终历史消息与引用 | ① 落库 assistant `interrupted == true`，正文为非空前缀（以服务端 `WithoutCancel` 落库为准），`continuing == false`，且长度大于 0；② 每轮在线且未主动断开的 SSE 连接**都收到且只收到 1 个终态（`done` 或 `error`），不允许无终态 EOF**；最终数据库该消息正文/引用来自最新持有 `gen_version` 的一方（不出现“慢旧正文 + 新引用”混搭），旧 `gen_version` 迟到保存被拒绝；若旧流仍在线收到 `error`（当前代码 `chat_ask.go:464` 发 `Code:"INTERNAL", Message:"生成状态已变更，本次生成结果未保存，请刷新会话查看最新内容"`） | `chat_ask.go:461–466`；B-04 并发与 fencing 条款（具体错误码以 B-04 签署后的契约为准，若 B-04 调整为业务码则同步更新断言） |

> **【关键实测依据】`midstream-error` 为什么不能只写“EOF 结束、不发 `[DONE]`”**
> 我在本沙箱用 `DEV0` 的真实 `internal/llm` 代码和 `go-openai@v1.43.0` 做了对照实验（临时测试文件运行后已删除）：
> - **Case A（Hijack 后直接关闭 TCP 连接，HTTP/1.1 chunked 终止块未发出）**：`ChatStream` 输出
>   `content="前半后半", err_count=1, errs=[模型服务不可用（对话）: unexpected EOF]` → `chat_ask.go` 走 `streamErr != nil` 分支，落 `interrupted=true` 并发 `LLM_001`（带 `message_id`）。
> - **Case B（handler 正常 `return`，Go HTTP 服务器正常补齐 `0\r\n\r\n` 终止块，只是没写 `[DONE]`）**：`ChatStream` 输出
>   `content="前半后半", err_count=0, errs=[]` → `openai.go:237` 的 `!errors.Is(err, io.EOF)` 为 false，`streamErr == nil` → `chat_ask.go:563–569` **把半截内容当“正常完成”落库（`interrupted=false`）并发 `done`**！
>
> 因此：① `M-CHT-06` 强制要求 mock `midstream-error` 用传输层异常截断（Hijack 后直接关连接 / TCP RST，可在 Go 单测或 Python socket 层验证），不能用普通 `return` 冒充；② **“上游干净关闭但漏发 `[DONE]` 被当成正常完整回答落库”是一个真实潜在契约缺口**，已列入 §6 评审问题 1 请 `Arc` + `Be B` 裁定是否需要 B-04 补“未见 `[DONE]` 视为中断”逻辑。这是测试发现的候选缺陷线索，不等线上爆发才暴露。

### 3.5 Embedding 与 Rerank 故障注入（用例组 M-EFLT / M-RFLT）

| 用例 ID | 前置条件 | 步骤与输入 | 预期结果 | 依据 |
|---|---|---|---|---|
| `M-EFLT-01` embedding HTTP 500 | 模型 `mock-embedding--http-500` | `POST /v1/embeddings`，`{"model":..., "input":["t1","t2"]}` | HTTP **500**（非 200 包裹错误），`Content-Type: application/json`，body 为合法 JSON（含 `error.message` 或等价 OpenAI error 结构）使 `go-openai` 解析为 API 错误；调用后 `stats` 中该模型 embedding 到达计数增加 1（含失败请求计数语义见 §4） | 计划 E-03；`openai_test.go:205–212` |
| `M-EFLT-02` embedding 超时/取消 | 模型 `mock-embedding--timeout` | 客户端设置 2s 超时发请求；记录开始与结束时间；结束后 3s 内查 `stats.inflight` | 在客户端 2s 超时前**不返回正常向量响应**（不提前 200 返回）；客户端观察到超时/取消错误；`inflight` 在请求取消后 ≤5s 内归零（若 mock 实现为固定 sleep 后返回，则 sleep 时长必须大于客户端超时阈值且 ≤30s，并在文档注明）【超时机制待评审冻结，推荐阻塞至 ctx 取消】 | 计划 E-03“HTTP 500/超时” |
| `M-EFLT-03` embedding 错误维度（线协议） | 模型 `mock-embedding--wrong-dim` | `input` 传 3 个字符串 | HTTP **200**、`application/json`；`data` 长度 == 3、`index` 为 `0,1,2`；每个 `embedding` 是合法浮点数数组且长度 **≠ 1024**（建议固定 768 维，且非 0 长度）；各向量长度一致（确保失败原因是维度不匹配而非 batch 内不一致） | `openai.go:317–328` |
| `M-EFLT-04` 错误维度不污染入库与问答不静默直答（**组 C，AC-06/AC-08③**） | 新建 embedding 条目 `model_name` 指向 `wrong-dim`，`params={"dimensions":1024}`（显式声明使 `openai.go:324` 确定性拦截）；将该条目设为某测试 KB 的库级向量模型或全局默认（测试后恢复/清理 KB）；另建 chat 计数观测 | ① 在该 KB 上传 Markdown 文档并轮询任务/文档终态（超时上限 60s）；② 用另一个正常 embedding 模型建好的 KB（临时把库向量模型指向 `wrong-dim`）发起检索 `GET /search` 与 SSE 问答，记录 `chat` 计数前后差 | ① 摄取不能 `ready` 成功（文档到 `failed` 或明确错误终态；`error` 文案包含维度不一致提示且不含密钥，任务不永久卡 `queued/running`）；② 检索接口返回非 200 错误信封（业务码或 5xx，非返回伪造命中）；③ 问答在 embedding/检索失败时发 `error` 终态（`RETRIEVAL_001` 或业务码如 `MODEL_001` 透传），**绝不调用 chat 模型裸答——`chat` 计数增量严格 = 0** | `retrievalErrorCode`（`chat_ask.go:592–597`）；计划 AC-08③“检索/embedding 故障触发 `RETRIEVAL_001`（或透传业务错误码）而不静默无引用直答” |
| `M-RFLT-01` rerank HTTP 500 与下游降级（**组 C，AC-06②**） | 已有可命中的 ≥2 chunk 文档；库级或全局 rerank 条目指向 `mock-rerank--http-500`；调用前查 `stats` | ① 直接 HTTP 调 mock `/v1/rerank`；② 经 `server` `GET /api/v1/kbs/{kb}/search?q=<命中词>` | ① mock 返回 HTTP 500；② 检索接口 **HTTP 200**、返回合法候选 `items`（不因 rerank 挂掉而整页报错），**`reranked == false`**（降级 RRF 明确标记，`search.go:103`），且 `stats` 中该 rerank 模型请求计数增量 ≥1（证明确实尝试调用了 rerank，不是根本没配置而“假降级”） | `search.go:248–249`；计划 AC-06②“rerank 返回 500/超时时按设计降级仍返回正确候选” |
| `M-RFLT-02` rerank 超时降级（**组 C，AC-06②**） | rerank 条目指向 `mock-rerank--timeout`（若客户端 HTTP 超时默认太长，测试应在超时上限内等待，或按代码实际 rerank HTTP client 超时阈值设定脚本超时；查 `stats.inflight`） | 调 `GET /api/v1/kbs/{kb}/search?q=...` 记录耗时、状态码、`reranked` 与候选集合，测试后恢复 rerank 配置 | 检索在客户端超时阈值内返回 HTTP 200，`reranked == false`，候选集合与 RRF 基线一致（候选 `chunk_id` 集合相同，顺序按 RRF）；mock 端 `inflight` 最终回落到 0（若耗时超出服务端 rerank 超时，记录实际实测秒数进报告，**不把测试超时阈值硬编码成与代码不符的 1s**） | 计划 AC-06②；降级可观测 |

---

## 4. 观测接口、并发隔离与安全边界验收（用例组 M-OBS）

### 4.1 接口契约草案【待评审冻结字段名，语义要求为硬指标】

- `GET /_test/stats?model=<可选前缀>`：返回 JSON，包含按模型名统计的累计计数与最近 chat 请求缓冲。Qa 建议结构：
  ```json
  {
    "models": {
      "mock-chat--bad-citation-once": {"chat": 2, "embeddings": 0, "rerank": 0, "inflight": 0, "errors": 0}
    },
    "recent_chats": [
      {"model": "...", "messages": [{"role": "system", "content": "..."}, {"role": "user", "content": "..."}], "ts": 1735200000}
    ]
  }
  ```
  若后端选择扁平字段（如 `chat_calls`/`recent` 或按前缀聚合值），评审结论中必须写死 JSON 路径映射表供 Qa 脚本使用。
- **计数字段语义硬要求**：`chat`/`embeddings`/`rerank` 建议定义为**对应端点收到的有效模型请求次数（含注入 HTTP 500 的请求）**——理由：测试断言“rerank 确实被调用（即使它返回 500）”和“chat 完全没被调用（增量 0）”都依赖“到达次数”而非“成功次数”；`errors`（或 `failed`）单独统计返回非 200 或因模式注入失败的次数，`inflight` 为当前尚未结束的请求数（仅统计已开始未完成的流/阻塞调用）。若评审把 `chat` 定义为仅成功 200 次数，则必须为注入 500 也提供单独的到达计数字段，**禁止出现“rerank 被调用了但因返回 500 导致计数为 0”的歧义**。
- `POST /_test/reset`：body 建议 `{"model": "<精确模型名或前缀>", "prefix": true|false}`（或 `run_id` 标签，评审定）；清空匹配范围内计数、`recent_chats` 与 `bad-citation-once` 等模式的“第几次调用”内部序号。

### 4.2 观测与隔离验收用例表

| 用例 ID | 前置条件 | 步骤 | 预期结果 | 依据 |
|---|---|---|---|---|
| `M-OBS-01` 计数精确增量与前缀过滤 | reset 全部测试模型；准备模型 A=`mock-chat--empty-stream` 与模型 B=`mock-chat`（两个不同且都在枚举内的合法模型名） | 调 A chat 3 次、`mock-embedding` 2 次、`mock-rerank` 1 次；再调 B chat 2 次。查询 `GET /_test/stats?model=<A 全名>`、`GET /_test/stats?model=mock-chat` 与不带 `model` 的全量 stats | `model=<A 全名>` 只返回 A；`model=mock-chat`（若按前缀过滤）返回 A 与 B 而不返回 `mock-embedding`；A 的 `chat` 恰为 3，`embeddings`/`rerank` 为 0；全量视图中 `mock-embedding` 计数 = 2、`mock-rerank` 计数 = 1、B 的 `chat` = 2。A 的调用不增加 B 的计数（若评审定 `model` 参数为精确匹配而非前缀，需在 §6 问题 5 同步写死，此处按 E-03 原文 `model=<模型名前缀>` 断言前缀语义） | 计划 E-03 观测接口（`model=<模型名前缀>`）；E-04 断言“chat 增量 0”依赖计数精确 |
| `M-OBS-02` `recent_chats` ring buffer 上限 50 且内容完整 | reset | 连续发送 **60 次** chat 请求，第 `i` 次（`i=1..60`）user 消息含唯一标记 `RING-MARK-<i>-<run_tag>`；随后查 `stats` | 缓冲列表长度 **恰为 50**（不超过 50）；包含最新的第 60 次标记，**不包含**最旧的第 1–10 次标记（`RING-MARK-1-`、`RING-MARK-10-` 均不在列表中，第 11 次在列）；每条记录含 `model` 与完整 messages/prompt **文本内容**（非仅长度或 hash），可供断言“prompt 包含/不包含某轮历史” | 计划 E-03“保留最近最多 50 次 chat 请求的 `model` 与 messages/prompt 文本（有界 ring buffer）” |
| `M-OBS-03` `reset` 作用域不串扰其他模型/run | 两个不同模型 A、B 各有 chat 计数与 ring 记录，且 A 为 `bad-citation-once` 已调过 1 次（已返回越界 `[999]`） | 只对 A 执行 reset；然后分别查 A、B 的 stats，并对 A 再发 1 次 chat | A 的计数归零（或从 reset 后重新计数 = 本次 1 次）、A 的 ring 记录清空、**A 的第 1 次调用重新返回 `[999]`**（序号随 reset 重置）；B 的累计计数与 ring 记录**保持不变** | 计划 E-03“带测试 run 前缀隔离”“不同模型名互不串扰” |
| `M-OBS-04` 并发请求与 reset/stats 无竞态（含 `inflight`） | `-race` 编译/运行或 Go 单测 `go test -race -count=2 ./internal/mockllm/...` | 20 个并发线程（或 Go goroutine）同时混跑：调不同故障模型 chat（含 `pretoken-stall` 短超时取消、`bad-citation-once`）、调 embeddings/rerank、轮询 `GET /_test/stats`、按各自模型前缀 `POST /_test/reset` | 无 panic、无数据竞争（`-race` 输出 0 个 `DATA RACE`）；请求全部有明确 HTTP 结果（无意外连接挂死）；全部线程结束后等待 2s，`inflight` 全部回落到 0；任意两个不同模型名的 `bad-citation-once` 各自独立维护自己的首次越界计数（10 个不同后缀 run 模型名并发各调 2 次第 1 次均越界、第 2 次均正常） | 计划 E-03“同一时刻不同模型名互不串扰” |
| `M-OBS-05` 未知模式后缀拒绝（防拼写假绿） | 任意时刻 | 请求 `model = "mock-chat--not-a-real-mode-<rand>"`、`model = "mock-embedding--typo-mode"`、`model = "mock-rerank--"` | 均返回 **HTTP 4xx（建议 400）**，非 200 正常回答/向量/分数；响应错误文案指明未知模式（不含敏感信息）；裸 `mock-chat` 与不带 `--` 的普通自定义模型名仍正常返回 | §1.2 防假绿设计【待评审确认】 |
| `M-OBS-06` `/_test/*` 仅测试/loopback 可达 | 拓扑 A（宿主机回环）与拓扑 B（mock 容器/宿主端口映射）分别核对 | ① 从宿主机 loopback 访问 `/_test/stats`、`POST /_test/reset`；② 若 mock 数据面绑定非 loopback 地址（如 `0.0.0.0` 供容器调用），从非 loopback 来源 IP（如同局域网另一台机/另一容器网络命名空间）访问 `/_test/stats` 与 `POST /_test/reset` | ① loopback 访问正常 200；② 非 loopback 来源访问 `/_test/*` 被拒绝（403 或连接不可达），**不能通过 `POST /_test/reset` 篡改他人测试计数**（防同环境并发测试互踩）。【拓扑 B 实现建议】数据面 `0.0.0.0`（容器内网可达）+ 独立管理 listener 只绑 `127.0.0.1:<admin_port>` 最稳妥；若单 listener 靠 `RemoteAddr` 判断，必须实测 Docker 端口映射/userland-proxy 是否把外部来源改写成 `127.0.0.1`——若会改写，单 listener 方案**不通过**，必须用独立 loopback 管理端口 | 计划 E-03“仅 loopback 测试用”【待评审冻结实现方式】 |

---

## 5. 生产依赖隔离与静态质量验收（用例组 M-SHIP）

| 用例 ID | 步骤与命令（仓库根目录执行） | 预期结果 | 依据 |
|---|---|---|---|
| `M-SHIP-01` `cmd/server` 二进制不依赖 `internal/mockllm` | `go list -deps ./cmd/server` 输出检查：`if go list -deps ./cmd/server | grep -E 'woodpecker/internal/mockllm'; then echo "FORBIDDEN mockllm dep in server" && exit 1; else echo "OK no mockllm in server deps"; fi` | `grep` 无任何输出，脚本退出码 **0**（注意不用裸 `grep -q` 管道在 `pipefail` 下被 SIGPIPE 误伤，用上面 if 结构最稳） | 计划 E-03“`cmd/server` 依赖图不包含 `internal/mockllm`” |
| `M-SHIP-02` 构建、vet、竞态与 lint 门禁 | `go build ./... && go vet ./... && go test -race -count=2 ./internal/mockllm/...`；检查 PR 对应 GitHub CI `lint`、`backend`、`workflow-lint` 等必需检查 | 本地命令退出码 0；CI 对应 commit SHA 的必需检查全部 `success`（附真实 run URL，不引用旧 commit 的 CI） | DoD §6.1.5 |
| `M-SHIP-03` 故障模式文档与使用说明同步 | 阅读 E-03 PR 写入的测试工具文档 / 包注释 / README 测试章节 | 明确列出：全部启用方式（模型名或 flag/后缀）、每个模式名与触发行为、默认向后兼容保证、`/_test/stats`/`/_test/reset` 字段语义与示例、loopback/容器拓扑用法、清理方式；无指向私有 `md/` 的公开断链（代码注释历史 `md/` 引用按 R-02 规则不强制清理，文档正文不得新增断链） | 计划 E-03 交付物“模式说明、调用统计观测接口说明”；DoD §6.1.6 |

---

## 6. D2 15:30–16:00 mock 评审必须拍板的开放问题（Qa 建议附影响范围）

> 以下问题直接影响断言可写性与跨进程可观测性，建议评审会上逐条当场拍板并写进 `E-03` Issue/护栏文档；**未拍板项不允许后端靠个人理解编码后再返工**。

| # | 开放问题 | Qa 推荐方案 | 未决风险 / 影响用例 |
|---|---|---|---|
| 1 | `midstream-error` 采用传输截断还是干净 EOF？以及“上游干净结束但漏发 `[DONE]`”是否应视为异常中断（补 `openai.go` `[DONE]` 缺失检测）？ | `midstream-error` **固定用 Hijack 异常截断（非 `io.EOF`）**；同时把“干净 EOF 无 `[DONE]` 被当正常 `done` 落库（本次已实测复现 `err_count=0`）”交由 `Arc`+`Be B` 当场裁定：若判为缺陷，纳入 B-04 修复并列 P1/P2 台账 + 回归测试；若判为可接受行为，写进 SSE 契约文档明示 | 不定清会导致 AC-09 中断用例 mock 行为“看起来断了、服务端却发 `done`”的诡异假失败；影响 `M-CHT-06/07`、AC-09 |
| 2 | 新能力启用方式与模型名分隔符（后缀 `--` vs 新基名 `mock-embedding-semantic` 等） | 统一 `<base>--<mode>`，裸 `mock-chat`/`mock-embedding`/`mock-rerank` 不变；`semantic`/`lexical` 也用后缀 `--semantic`/`--lexical` 便于统计接口按模型名前缀区分 | 分隔符不统一导致测试配置表反复改；影响全部用例的 `MODEL_NAMES` |
| 3 | `semantic` embedding 是否支持请求体 `dimensions`（Woodpecker `params.dimensions` 会透传，见 `openai.go:301–302`）？ | 支持 `dimensions`（未传默认 1024），便于 B-06 维度隔离/模型切换测试直接用非 1024 维度；若不做，文档与评审结论必须写死“仅支持 1024” | 若测试建了 `dimensions=768` 而 mock 固定返回 1024，`Embed` 直接报维度不一致；影响 `M-EMB-04`、B-06、AC-06③ |
| 4 | rerank `top_n` 截断语义（Woodpecker 对未返回下标补 0 分）与 `results` 是否恒返回全部文档 | 始终返回全部 `len(documents)` 个分数（`index` 覆盖 `0..n-1`），由服务端现有 top_n/截断逻辑处理 | 截断返回导致未返回下标分数变 0，可能意外触发 `min_relevance` 过滤，干扰排序断言；影响 `M-RNK-03`、`M-RNK-04` |
| 5 | `/_test/stats` 计数字段语义（含不含注入 500）与具体 JSON 字段名 | `chat`/`embeddings`/`rerank` = 到达请求总数（含注入 500），另加 `errors` 与 `inflight`；给出最终 JSON 字段示例并写入文档 | 语义不明会导致“rerank 500 测试断言计数 >0 却拿到 0”或“零命中断言 chat==0 误判”；影响 `M-OBS-01`、`M-RFLT-01`、AC-07/AC-06 |
| 6 | `/_test/reset` 参数（按 `model` 前缀 vs `run_id`）与 `bad-citation-once` 计数重置粒度 | 支持 `{"model": "<name或前缀>"}` 重置匹配模型全部计数与模式内部序号；`run_id` 前缀通过测试自建带 run 标识的模型条目名（如模型名固定用模式后缀、DB 条目用 run 前缀，mock 模型名即天然隔离键）实现 | reset 粒度过粗（一键全清）会让并行 CI/共享环境并发用例互清计数；影响 `M-OBS-03` 与并行稳定性 |
| 7 | `timeout` 模式（embedding/rerank/chat 超时）是“阻塞到 ctx 取消”还是“固定 sleep N 秒”？以及 Woodpecker 对应客户端超时阈值是多少 | **阻塞至请求 `ctx` 取消**（带 60s 兜底防泄漏）+ `inflight` 指标；评审请 `Be B` 一并确认 `llm` 对 embed/rerank 的实际 HTTP client timeout（`openai.go` 非流式 `p.Timeout` 默认 30s，rerank `p.HTTPClient` 是否设超时需核对并在文档写明），测试脚本超时据此设置 | 固定 sleep 若短于客户端超时就不会超时，若远长于客户端超时则拖慢套件并残留挂起连接；影响 `M-EFLT-02`、`M-RFLT-02` |
| 8 | `/_test/*` 在拓扑 B（容器化 API/Worker 访问宿主机或容器 mock）下如何既可达又仅限 loopback | 独立管理端口只绑 `127.0.0.1:<admin_port>`，数据面供容器内网访问；评审确认共享云机 QA 通过 SSH 本地转发同时映射数据/管理端口（或登录共享宿主机执行测试） | 单端口绑 `0.0.0.0` 会把 reset 暴露到非 loopback 来源；只绑 `127.0.0.1` 又会让容器内 API 调不到模型服务；影响 `M-OBS-06` 与拓扑 B 全部联动 |
| 9 | Chat 补充模式 `http-500`（建流失败）、`code-fence-citation`（代码内 `[99]` 不越界）、`slow-stream`（慢生成 fencing）是否纳入 E-03 范围 | **全部纳入**（每个实现量都很小，各 <30 行），可让 AC-08 建流失败、AC-07 代码围栏 `[99]`、AC-09 慢生成 fencing 全部走可重复 mock 而不靠改端口/改代码 hack | 不纳入则对应黑盒断言需找替代注入手段（改 base_url 到关闭端口可替 `http-500`，但 `code-fence` 与 `slow-stream` 无干净替代）；影响 AC-07/08/09 |

---

## 7. 执行结果回填表（E-03 合入验收时填写，当前全部未执行）

| 验收组 | 计划执行日期 | 实际执行命令 / 环境 | 用例数 / 通过数 / 失败数 | 证据链接（CI run / 日志归档） | 结论与签署 |
|---|---|---|---|---|---|
| A. Go 包内单测 + `-race` | D4（12-31）上午 | `go test -race -count=2 ./internal/mockllm/...`（SHA：`<待填>`） | `<待填>` | `<待填>` | `<Qa 填>` |
| B. Qa `tests/mockcontract` 黑盒线协议 | D4（12-31） | `MOCK_DATA_BASE_URL=... python3 -m unittest discover -s tests/mockcontract -p 'test_*.py' -v` | `<待填>` | `<待填>` | `<Qa 填>` |
| C. 下游联动（随 B-01 / B-04 并入 AC） | D7–D8 | CI `api-e2e` + 共享环境命令 | `<按 AC 方法数填>` | `<CI run URL 与共享 run 记录待填>` | `<Qa 填>` |
