# E-03 mock-llm 接口草案（1 页评审稿）

> v0.1｜D2 15:30 评审｜后端 B 提交，Arc 审批，QA 验收｜基线 `origin/dev@748218c`。简称：`ask`=`internal/service/chat_ask.go`，`oa`=`internal/llm/openai.go`，`mk`=`internal/mockllm/mockllm.go`，`srch`=`internal/service/search.go`。红线：仅 `cmd/mock-llm` import `internal/mockllm`，CI 断言 `go list -deps ./cmd/server | grep mockllm` 为空。

## 1. 模型名与触发约定（仅后缀触发，无共享可变故障开关）
- 语法：`<base>[--<mode>][--r=<run>][--d=<N>]`，`base ∈ {mock-chat, mock-embedding, mock-rerank}`；先剥末尾可选 `--d`、`--r` 段，余下后缀为 `<mode>`（只含单连字符）。`run` 限 `[A-Za-z0-9_-]{1,32}`。例：`mock-chat--bad-citation-once--r=a1b2`、`mock-embedding--semantic--d=64`。
- **隔离**：计数、`bad-citation-once` 游标以**完整 model 名**（含 run）为 key；并发用例用不同 `run`，不跨用例复用。一个 model 绑定一个 mode；正常/故障对照用不同模型条目或库级覆盖。未识别 mode 回落该 base 默认行为（断言会立即发现拼写错）。
- **RAG 判定 `is_rag`**：`stream=true` 且 system 消息含 `你是企业知识库助手`（`prompt.go:41`）。`bad-citation-once` 游标只对 `is_rag` 推进，查询改写（`query_rewrite.go:236`）与 `TestChat` 不耗步次；非 `stream` 请求回旧非流式 JSON、不触发流故障。
- 请求入口先加锁记数/入 ring 后立即放锁，再写流或阻塞；`pretoken-stall` 阻塞期间即可从 `/stats` 看到计数增量，测试可轮询确认进入阻塞后主动断开。

## 2. 向量与 rerank 模式
- **`mock-embedding`（默认）**：旧版 1024 维 `v[0]=1` 单位向量（`mk:149–153`），原 `mockllm_test.go:38` 相等断言不改仍绿。
- **`mock-embedding--semantic`（可加 `--d=N`）**：确定性内容向量——小写化后取 ASCII 词 `[a-z0-9_]+`、汉字二元组及固定同义概念映射（如 `timeout/超时`、`retry/重试`、`vector/向量` 同 key，清单入包注释），FNV-1a64 有符号哈希投 D 维后 L2 归一化（零范数保持全零）。维度优先级 `--d` > 请求 `dimensions` > 1024。同输入逐位一致；同概念对余弦相似度与无关对差值实测后写死（目标 ≥0.2）；概念表可造“向量命中而字面 pg_trgm 不重叠”样例。
- **`mock-rerank--overlap`**：query 与每个 doc 的词项（ASCII 词 + 汉字二元组）Dice 重叠 `2*inter/(lenQ+lenD)`（0 分母记 0）；返回全部原 `index`（不按 `top_n` 截断，provider 按 `index` 回填 `oa:399–404`）。夹具取严格不同分使 Top-1 改变（同分 provider 保 RRF 序，`srch:313`）。
- **`mock-rerank`（默认）**：旧版 `1.0 - i*0.01`（`mk:169–175`）。

## 3. 七类故障（5 chat 族 + embedding 族 + rerank 族 = 7 族，展开 5+3+2 = 10 个 Must 叶子）
流公共契约：`200`、`Content-Type: text/event-stream`、`Cache-Control: no-cache`、逐帧 flush；正常收尾含 `stop` 帧与 `data: [DONE]\n\n`。`ERR_SSE` 定义为单行紧凑帧 `data: {"error":{"message":"injected midstream","type":"server_error","code":"server_error"}}\n\n`。

1. **`bad-citation-once`**：第 1 个 `is_rag` 请求 2 帧出 `错误引用`+` [999]`+`[DONE]`，其后出 `正常回答`+` [1]`+`[DONE]`。前置：KB 检索命中 ≥1。两次 prompt 逐字节相同（`ask:499–514`）故靠游标；预期恰 1 次 `reset`：`delta* → reset → delta* → citations → done`。
2. **`bad-citation-always`**：每次 `is_rag` 均出 `越界回答`+` [999]`+`[DONE]`。预期 2 次 chat、1 次 `reset`；**DEV0 现状**第 2 次仍落库（留 `[999]`、引用过滤）并发 `done`（`ask:564–569`），B-04 签署 A/B 后按签署口径断言。
3. **`pretoken-stall`**：发 200 SSE 头并 flush，0 delta，阻塞至 `r.Context().Done()`；`-stall-max`（默认 `90s`）兜底发 `ERR_SSE` 关流防泄漏。客户端取消后实收 EOF，无非空白正文不落 assistant、Regenerate 原文/引用不动（`ask:538–544`）。
4. **`midstream-error`**：flush 2 个非空 delta → flush `ERR_SSE` → **直接关连接、不发 `[DONE]`**。已实测触发 `go-openai` `errorPrefix` 非 EOF 错误 → `delta.Err`（`oa:235–245`）→ 落 `interrupted=true` 后发 `error LLM_001` 带 `message_id`（`ask:545–555`）。**严禁只干净 close 或只发 `finish_reason`**（实测均被当正常 EOF 走 `done`）。
5. **`empty-stream`**：0 内容 delta，`stop` 空帧 + `[DONE]` 正常关流。发 `error LLM_002`（无 `message_id`），不落 assistant，Regenerate 原文不动（`ask:558–561`）。
6. **embedding 族 `http-500` / `timeout` / `bad-dim`**：500 在写头前回 HTTP 500 `{"error":{"message":"emb500","type":"server_error"}}`；`timeout` 不发头阻塞至 ctx 取消或 `-fault-timeout`（默认 `35s`）；`bad-dim` 回 `req.dimensions+1` 维（未传则固定 7 维）。前置：模型条目配 `params.dimensions=1024` 以触发 provider 维度校验（`oa:296–328`）；Ask 检索失败发 `RETRIEVAL_001`（`ask:434–436,592–598`）。
7. **rerank 族 `http-500` / `timeout`**：同上 500 JSON / `timeout` 阻塞线格式；rerank 报错降级为 RRF 原序、保留候选、`reranked=false`（`srch:299–302`），500 秒回供快速断言。

- **超时与补充**：provider 非流式超时固定 30s（`oa:36`，`cmd/server/main.go:302` 未覆盖），跨进程 `timeout` 用例客户端预算须 >35s（提前断开只算取消，短 sleep 后回 200 不算超时；单测用 `OpenAIProvider{Timeout:50ms}` 提速）。建议批准补充叶子 `mock-chat--chat-http-500`（SSE 头前直接 500 JSON，不占上述 7 族 Must），专门覆盖 `ChatStream` 建流 `serr!=nil` 分支（`ask:514–517`）对应 AC-08 `LLM_001`。`BaseURL` 配 `<mock>/v1`，loopback mock 由平台管理员配系统模型。

## 4. 统计计数与 prompt ring buffer 字段
- **`GET /_test/stats?model=<前缀>&run=<run>`**：`model` 前缀匹配（省略=全部），`run` 精确匹配（可选，同给取交集）。返回 `models` 与 `prompts`：
  - `models`：`map[完整model]` → `{chat, chat_stream, chat_nonstream, chat_rag, embeddings, rerank}`（均 int64，**HTTP 调用次数**）；`chat = chat_stream + chat_nonstream`，`chat_rag` 为 `is_rag=true` 子集。零命中 chat 增量 0 用 `chat_rag`（开启查询改写时改写也计 `chat_stream`）。
  - `prompts`：过滤后的 ring 快照（按 `seq` 升序），仅 chat 请求入 ring；每条字段：`seq`(int64 单调序号)、`model`(完整名)、`run`(`""` 表无)、`stream`(bool)、`is_rag`(bool)、`messages`(`[{role,content}]` 原序)、`system`(system 文本)、`prompt`(user content 拼接，provider 恒 1 system+1 user，`oa:205–208`)。历史定位断言直接对 `prompt` 查含/不含目标前后轮次标记。
- **`POST /_test/reset`**：body `{"run":"..."}` / `{"model":"<完整model>"}` / `{}`（全清）→ `200 {"ok":true}`，幂等清命中范围的计数、`bad-citation-once` 游标与 ring 条目，不动其他 run/model。
- **容量上界**：全局共享最近 **50** 条 chat 定长 ring（覆盖最旧，不按 run 分桶扩容），每条每文本字段截断上限 256 KiB；并发多 run 合计 >50 次 chat 会挤掉早先 ring 条目，故场景后应尽快读取 `prompts`。

## 5. 向后兼容与测试接口边界
- 保留 `Handler()`（`mk:25`）与 `/healthz`=200 `ok`、不校验 Key：精确 `mock-chat` 仍两段输出 `ChatAnswer`（`mk:19,49–103`）且非流式 JSON 不变，`mock-embedding` 与默认 rerank 不变，原 `mockllm_test.go` 不改断言全绿。新增 `HandlerWithOptions(Options)`；flag `-addr` 默认 `127.0.0.1:9999` 不变，新增 `-test-api`、`-stall-max`、`-fault-timeout`。
- `/_test/*`：`-addr` 为 loopback 自动挂载；非 loopback 绑定（如容器 `0.0.0.0`）默认不挂载（404），仅显式 `-test-api` 开启；端口不公网暴露。互斥锁绝不跨网络写/sleep 持有。
