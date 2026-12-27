# Woodpecker 可观测性与告警运行手册

- 适用范围：Woodpecker NB-4（`WP-D`）监控栈（Prometheus + Alertmanager + Grafana）、11 条告警规则、Alertmanager Webhook 外发与凭据渲染。
- 关联文件：
  - 告警规则：[alerts.yml](../../deploy/monitoring/alerts.yml)
  - 规则测试：[alerts_test.yml](../../deploy/monitoring/alerts_test.yml)
  - 抓取与告警目标配置：[prometheus.yml](../../deploy/monitoring/prometheus.yml)
  - 监控编排：[docker-compose.monitoring.yml](../../docker-compose.monitoring.yml)（配合 [docker-compose.yml](../../docker-compose.yml) 使用）
  - 渲染脚本与单测：[render_alertmanager_config.py](../../scripts/deploy/render_alertmanager_config.py)、[test_render_alertmanager_config.py](../../scripts/deploy/test_render_alertmanager_config.py)
  - 看板与参考配置：[woodpecker.json](../../deploy/monitoring/grafana/dashboards/woodpecker.json)、[alertmanager.example.yml](../../deploy/monitoring/alertmanager.example.yml)
  - 命令入口：[Makefile](../../Makefile)、仓库 [README.md](../../README.md)、[CHANGELOG.md](../../CHANGELOG.md)

> **合入顺序前提**：本文新增的 11 条规则与看板直接依赖 NB-4 的 `PR-1`（`woodpecker_stage_calls_total` 与 `query_rewrite` 超时去重）、`PR-2`（`woodpecker_rerank_step_total`、`woodpecker_retrieval_requests_total`）、`PR-3`（`woodpecker_qa_terminal_*`、`woodpecker_qa_citation_retry_total`）与 `PR-4`（队列/摄取新鲜度与窗口采集器）合入后端代码。
> 在仅含 `WP-D`（PR-5）而后端尚未合入 `PR-1`–`PR-4` 的分支上，抓取端不会输出新增指标，新增告警与对应新面板会处于空向量状态（PromQL 语法仍合法、不会报错）。上线前必须确认 `/api/v1/metrics` 已包含全部新增指标族。

---

## 1. 采集与告警架构（单求值引擎，避免双发）

- **唯一告警求值引擎是 Prometheus**：11 条规则全部在 `deploy/monitoring/alerts.yml` 中定义，经 `deploy/monitoring/prometheus.yml` 的 `rule_files` 加载并求值，再由 `alerting` 推送给 compose 内网的 `alertmanager:9093`。
- **Alertmanager 只做分组、去重、静默与发送（含 `resolved`）**：不在 Grafana provisioning 中创建任何同名 Grafana managed alert rules。`deploy/monitoring/grafana/provisioning/` 下只有 `datasources/` 与 `dashboards/`，没有 `alerting/` 规则文件。
- **Grafana 只看板展示与跳转**：Grafana 数据源固定指向 `http://prometheus:9090`（`uid: prometheus`），看板 `uid` 为 `woodpecker-overview`。Grafana 自身不向外发本项目告警，因此同一故障不会因双引擎各算一遍而收到两份独立来源的通知。
- **外部接收端已拍板为标准 Alertmanager Webhook**：直接发送 Alertmanager 原生 JSON 报文（`status` 为 `"firing"` / `"resolved"`，`alerts` 数组内每项含非空 `labels.alertname` 与 `labels.severity`）。本增量**不包含**飞书/企业微信/钉钉自定义群机器人的协议适配器（详见 §6）。

```mermaid
flowchart LR
    subgraph API["API 进程（--mode=api 或 --mode=all）"]
        Q["问答终态观察点（service 内单一出口）"]
        R["检索与 rerank 计数点"]
        S["LLM / SQL / 改写阶段计数点"]
        C["周期只读采集器（Redis inspector 15s / DB ingest_tasks 30s）"]
        M["内存 Prometheus Registry\nGET /api/v1/metrics"]
        Q --> M
        R --> M
        S --> M
        C --> M
    end
    subgraph DATA["数据与队列（仅内网，不映射 Worker HTTP 端口）"]
        DB[("PostgreSQL ingest_tasks")]
        RD[("Redis / asynq")]
    end
    subgraph MON["Monitoring Compose（宿主机端口默认仅 127.0.0.1）"]
        P["Prometheus\n抓取 + 唯一告警求值引擎"]
        AM["Alertmanager\n分组、去重、发 firing / resolved"]
        G["Grafana\n只读看板（无同名告警规则）"]
    end
    W["标准 Alertmanager Webhook 接收端\n（团队告警网关 / 适配器 / 自建服务）"]
    DB --> C
    RD --> C
    P -->|"抓取 api:8080/api/v1/metrics（受 METRICS_ALLOW_CIDRS 约束）"| M
    P -->|"PromQL 查询"| G
    P -->|"alerting → alertmanager:9093"| AM
    AM -->|"HTTP(S) POST，send_resolved: true\n可选 Authorization: Bearer（credentials_file）"| W
```

---

## 2. 指标字典与口径边界

### 2.1 标签安全与基数预算（全局约束）

- **禁止出现的 label 键**：`kb_id`、`user_id`、`conversation_id`、`message_id`、`document_id`、`chunk_id`、`model_name`、`username`，以及任何用户问题原文、答案原文或 `err.Error()` 原始错误文本。
- 所有枚举型标签（`stage`、`outcome`、`result`、`code`、`operation`）只能取下表声明的枚举常量；`code` 中的未识别错误统一收敛为 `OTHER`。
- 抓取端由 Prometheus 附加 `job`、`instance`（以及 `prometheus.yml` 静态配置的 `service: woodpecker`）标签，这是 Prometheus 标准 target label，不是业务高基标签。
- 基数预算：NB-4 新增指标时间序列总数（含 histogram `_bucket`/`_count`/`_sum`）**< 400**；其中 `woodpecker_qa_terminal_total` 序列组合数 **≤ 60**（`3 operation × 6 outcome` 最多 18 个非零桶，按声明的 `(operation, outcome, code)` 白名单组合收敛，总量上限 60）。

### 2.2 既有 7 个指标族（名称、类型、label 键保持兼容）

| 指标名 | 类型 | 标签键 | 说明 |
|---|---|---|---|
| `woodpecker_http_requests_total` | Counter | `method`、`route`、`status` | HTTP 请求计数（含进入生成前的 422/403/404/429 与 SSE HTTP 层状态码） |
| `woodpecker_http_request_duration_seconds` | Histogram | `method`、`route` | HTTP 请求耗时分布（路由级，非问答服务端业务终态耗时） |
| `woodpecker_http_in_flight` | Gauge | 无 | 当前在途 HTTP 请求数 |
| `woodpecker_stage_duration_seconds` | Histogram | `stage` | 下游阶段耗时分布（`llm_chat`/`llm_embed`/`llm_rerank`/`search_hybrid`）。**口径注意**：部分阶段仅记录成功完成路径的耗时，不含失败/超时/取消提前返回样本，不可直接当严格 SLA |
| `woodpecker_stage_failures_total` | Counter | `stage`、`reason` | 旧阶段失败/降级计数。**口径说明**：`search_rerank` 的 `reason="failed"` 暂保留兼容旧查询；新告警与新看板请优先用 `woodpecker_stage_calls_total` 与 `woodpecker_rerank_step_total` 替代语义含混的 `stage_failures_total`（PR-1 已修复 `query_rewrite` 多轮超时的双计缺陷，一次超时只计 1） |
| `woodpecker_llm_first_token_seconds` | Histogram | 无 | 对话流式响应首增量到达耗时（TTFT） |
| `woodpecker_asynq_queue_tasks` | Gauge | `queue`、`state` | asynq 队列各状态任务数快照（`state`：`pending`/`active`/`scheduled`/`retry`/`archived`） |

### 2.3 NB-4 新增指标族（依赖 PR-1～PR-4）

| 指标名（全名前缀 `woodpecker_` 省略处见说明，下表写全名） | 类型 | 标签及允许值 | 精确定义与使用边界 |
|---|---|---|---|
| `woodpecker_stage_calls_total` | Counter | `stage`：`llm_chat`、`llm_embed`、`llm_rerank`、`search_hybrid`、`query_rewrite`；`outcome`：`success`、`timeout`、`error`、`cancelled` | 每次实际调用对应阶段**恰好计 1 次**，四个 `outcome` 互斥。`llm_chat` 以整条流终态为准（正常 EOF/`[DONE]` 为 `success`；中途上游错误即便已输出部分 delta 也记 `error`/`timeout`；`context.Canceled` 记 `cancelled`；deadline/网络超时记 `timeout`）。`llm_embed`/`llm_rerank` 非 2xx、维度或条数不符记 `error`。`search_hybrid` 指混合检索 SQL 本身（**返回 0 行也是 `success`**）。**`query_rewrite` 只在真正发起模型改写调用时计数：命中本地缓存或开关关闭未调用模型不计入** |
| `woodpecker_rerank_step_total` | Counter | `outcome`：`applied`、`unconfigured`、`failed` | 每次检索进入逻辑 `tryRerank` 步骤计 1 次。执行精排并返回有效分数（即便随后被 `min_relevance` 截成 0 条）记 `applied`；解析器明确返回未配置业务码记 `unconfigured`；已配置但调用报错、分数长度不符、读取配置发生 DB/系统异常（非未配置业务码）记 `failed`（业务仍回退 RRF，指标把“未配置”与“配置故障”区分开） |
| `woodpecker_retrieval_requests_total` | Counter | `source`：`search_page`、`chat`；`result`：`nonzero`、`zero_raw_candidates`、`zero_after_rerank_filter`、`error` | 每次 `searchAll` 返回计 1 次，四桶互斥，总和等于检索请求次数。`nonzero`：过滤后 `items > 0`；`zero_raw_candidates`：`HybridSearch` 正常返回 0 行；`zero_after_rerank_filter`：原始候选 >0 但最终 `items == 0`；`error`：查询向量化失败或混合检索 SQL 报错。`source` 由调用入口显式传入 |
| `woodpecker_qa_terminal_total` | Counter | `operation`：`ask`、`regenerate`、`continue`；`outcome`：`grounded_done`、`uncited_done`、`zero_hit`、`partial`、`failed`、`cancelled`；`code`：白名单 | **仅统计进入生成执行流程的请求**：前置参数 422、权限 403/404、进入生成前 HTTP 429 **不在本指标分母内**（由 `http_requests_total` 统计）。每次执行在 service 终态与 `persist` 单一出口观察点**恰好计 1 次**，客户端断连不会导致双计或漏计 |
| `woodpecker_qa_terminal_duration_seconds` | Histogram | `operation` 同上；`outcome` 同上 6 值（无 `code`） | 记录终态时同步观察一次耗时：起点为进入生成执行处理，终点为服务端完成本次终态处理（含断连后 `WithoutCancel` 收尾写库完成时刻，不是客户端 socket 关闭时刻）。桶：`{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120, 300}` |
| `woodpecker_qa_citation_retry_total` | Counter | 无 | 服务端每次因引用越界触发自动重试（产生 `reset` 语义的决策点）计 1 次；按 `chatMaxAttempts=2` 每次请求最多 +1。挂在内部决策点，不依赖客户端是否读到 `reset` 帧 |
| `woodpecker_queue_metrics_last_success_timestamp_seconds` | Gauge | 无 | 初始为 `0`；每次 Redis `GetQueueInfo` 与同周期读取成功完成后设为当前 Unix 时间戳，采集失败不更新。配合 `time() - gauge > 60` 与 `for: 1m` 可同时覆盖“启动后从未成功”与“中途采集失败” |
| `woodpecker_workers_online` | Gauge | 无 | 最近一次队列采集成功时 asynq inspector `Servers()` 返回的活跃 server 数（查询失败不刷新）。Worker 进程无 HTTP 端口，该值由 API 侧采集器统一暴露 |
| `woodpecker_ingest_metrics_last_success_timestamp_seconds` | Gauge | 无 | 初始为 `0`；API 侧 DB 摄取采集器（每 30s 一轮、单次查询超时 ≤3s）成功完成一轮**全部** DB 聚合查询后设为当前 Unix 时间戳；任一步失败则本轮不更新 DB gauges 与该时间戳 |
| `woodpecker_ingest_backlog_age_seconds` | Gauge | 无 | 当前 `status = queued` 任务中最早的 `COALESCE(queued_at, created_at)` 距采集时刻的秒数；无 `queued` 任务时为 `0` |
| `woodpecker_ingest_finished_tasks_window` | Gauge | `window`：固定 `"15m"`；`result`：`success`、`failed` | `ingest_tasks` 中 `status` 为 `success`/`failed` 且 `finished_at` 落在 `[采集时刻 - 15m, 采集时刻]` 内的行数。**这是窗口快照 gauge，重试后状态改变会移动桶：禁止对其使用 `rate()`！** 多 API 副本各自查询共享 DB 得到相同数值，不要用 `sum` 跨副本累加当独立完成次数（直接看单副本序列或 `max`） |
| `woodpecker_ingest_stale_running_tasks` | Gauge | 无 | 当前 `status = running` 且 `COALESCE(heartbeat_at, started_at, created_at) < now - WORKER_ZOMBIE_TIMEOUT_MINUTES` 的任务数，用于发现僵尸清扫延迟或卡死未回收任务 |

> **数据库状态值映射提示**：指标定义里的业务状态名 `queued` / `running` / `success` / `failed` 在 PostgreSQL `ingest_tasks.status` 中是 `SMALLINT` 枚举（`1`=排队、`2`=运行中、`3`=成功、`4`=失败），最近失败原因列名为 `error`，排队时间列 `queued_at` 由 `schema_0001_upgrade_20261210.up.sql` 补充。运维手工查库时请用整数状态码与 `error` 列名。

### 2.4 问答终态 `outcome` / `code` 互斥归类规则

优先级从上到下“先匹配先得”，只记录白名单 `code`：

| 优先级 | `outcome` | 判定条件（简述） | 允许的 `code` |
|---|---|---|---|
| 1 | `zero_hit` | 检索零命中固定文案分支且该固定回复成功持久化（不调用上游 chat 模型） | `ZERO_HIT` |
| 2 | `grounded_done` | 非零命中模型生成、正常 `done` 持久化且有效引用 `>= 1` | `OK` |
| 3 | `uncited_done` | 非零命中模型生成、正常 `done` 持久化但有效引用 `== 0` | `NO_CITATION` |
| 4 | `partial` | 未满足 1–3，但非空 partial 已成功提交（`applied=true`） | `CLIENT_CANCEL`、`LLM_001`、`LLM_002`、`TIMEOUT`、`INTERNAL`（及白名单映射值） |
| 5 | `cancelled` | 未满足 1–4（未保存 done 或 partial），主因客户端 `context.Canceled` | `CLIENT_CANCEL` |
| 6 | `failed` | 其余进入执行后未成功分支（模型解析失败、检索失败、首 token 前失败、空流、引用二次越界拒绝、保存/代际 fencing 失败、ctx deadline 等） | `LLM_001`、`LLM_002`、`MODEL_001`、`RETRIEVAL_001`、`INTERNAL`、`TIMEOUT`、R1 `B-04` 引用错误码常量，其余未识别值统一 `OTHER` |

---

## 3. 启动前准备、凭据与端口安全（AC-11 / AC-12）

### 3.1 环境变量与配置优先级

渲染脚本只使用 Python 3 标准库，不依赖 PyYAML，也不做 shell 求值（`.env` 中的 `$HOME`、`$(...)`、`&` 原样保留、不展开、不执行）。

| 变量 | 必填性 | 默认值 | 说明 |
|---|---|---|---|
| `ALERT_WEBHOOK_URL` | 条件必填 | 无 | 标准 Alertmanager Webhook 的 `http://` 或 `https://` 地址。未设置（或纯空白）且 `ALERT_WEBHOOK_DISABLED != 1` 时，渲染脚本非零退出并拒绝执行后续 `docker compose up`。校验协议、主机名、控制字符与 `%` 转义 |
| `ALERT_WEBHOOK_DISABLED` | 可选 | 未设置 | 严格等于 `"1"` 时显式禁用外部 Webhook 外发（仅本机查看）。其它取值（如 `"0"`、`"true"`）不视为禁用 |
| `ALERT_WEBHOOK_BEARER_TOKEN` | 可选 | 空 | 非空时写入 `.runtime/monitoring/token`（`0600`，文件内容为 token 原始字节、无尾随换行），YAML 通过 `http_config.authorization.credentials_file` 引用，**不把 token 明文写进 YAML**，也不会打印到 stdout/stderr |
| `ALERT_WEBHOOK_TIMEOUT` | 可选 | `10s` | 仅做 Prometheus duration 格式校验（如 `10s`、`30s`、`500ms`、`1m30s`；拒绝 `0s` 与非法字符串）。**重要上游限制见下方说明** |
| `GRAFANA_ADMIN_PASSWORD` | 启动必填 | 无 | 非空且不得为 `CHANGE_ME` / `change_me` 等占位值（`make monitoring-up` 渲染前预检 + compose `:?` 双重把关） |
| `PROMETHEUS_BIND` / `GRAFANA_BIND` / `ALERTMANAGER_BIND` | 可选 | `127.0.0.1` | 宿主机端口绑定的 IP。**默认只绑回环（BREAKING）**；确需跨机器直连才显式改为具体内网 IP 或 `0.0.0.0`（需自担防火墙/反代鉴权） |
| `PROMETHEUS_PORT` / `GRAFANA_PORT` / `ALERTMANAGER_PORT` | 可选 | `9090` / `3000` / `9093` | 宿主机映射端口 |
| `PROMETHEUS_IMAGE` | 可选 | 固定 digest 的官方镜像 | 默认 `quay.io/prometheus/prometheus:v2.55.1@sha256:2659f4c2ebb718e7695cb9b25ffa7d6be64db013daba13e05c875451cf51b0d3`（官方 `quay.io` 源与 Docker Hub `prom/prometheus:v2.55.1` 同源发布；固定 manifest digest 遵循镜像可追溯原则）。`make monitoring-test` 使用同名 Makefile 变量，若覆盖需两侧保持一致 |

配置读取优先级：**进程环境变量 > 仓库根 `.env` 文件**（针对渲染脚本与 compose 变量插值）。推荐 `.env` 权限设为 `0600`。

> **干净目录启动的硬性前提（AC-14 陌生环境实测结论，务必先读）**
> 1. **`.env` 文件本身必须存在**，不能只靠 shell 环境变量：虽然渲染脚本与 compose `${...}` 插值支持进程环境变量优先，但 `docker-compose.yml` 给 `api`/`worker` 配置了 `env_file: .env`，`.env` 文件缺失时 `docker compose` 直接报 `env file .../.env not found` 退出（即使已 `export` 其它变量）。同理，`METRICS_ALLOW_CIDRS` 在 compose 里没有 `environment:` 插值项，只靠 `env_file: .env` 传给 `api`——**必须写进 `.env`**，`export METRICS_ALLOW_CIDRS=...` 不会传进 `api` 容器。
> 2. **`make monitoring-up` 会连带启动 `postgres`、`redis`、`api` 并等待 `api` 健康**：`docker-compose.monitoring.yml` 中 `prometheus` `depends_on` `api`（`condition: service_healthy`），`api` 又 `depends_on` `postgres` 与 `redis` 健康。因此 `.env` 除上表监控变量外还必须满足 `api` 启动条件：
>    - `POSTGRES_PASSWORD`（非空强密码）：`postgres` 服务插值必填 `${POSTGRES_PASSWORD:?...}`，**`.env.example` 没有这一项**，只 `cp .env.example .env` 再跑监控会因 `POSTGRES_PASSWORD is missing a value` 失败。
>    - `JWT_SECRET`（非空）与 `ENCRYPTION_KEY`（32 字节）：`docker-compose.yml` 给 `api` 固定 `APP_ENV=production`（覆盖 `.env.example` 的 `APP_ENV=development`），而 `.env.example` 里这两项默认留空，会导致 `api` 报 `配置校验失败，拒绝启动` 并重启循环，最终 `make monitoring-up` 报 `dependency failed to start: container ...-api-1 is unhealthy`（此时 `prometheus`/`grafana` 只会停留在 `Created` 未启动）。
>    - 空库管理员引导配置：`BOOTSTRAP_MODE` 缺省为 `env`，若 `.env` 未配置完整的 `BOOTSTRAP_SYSADMIN_USERNAME`/`PASSWORD`/`EMAIL` 与 `BOOTSTRAP_TENANT_ADMIN_USERNAME`/`PASSWORD`/`EMAIL`，`api` 在数据库迁移完成后报 `首次启动引导失败: 首次启动引导配置不完整` 并退出（已实测复现）。二选一：① 按下面生成块配齐 `BOOTSTRAP_*`；② 监控联调不需要业务账号时在 `.env` 显式写 `BOOTSTRAP_MODE=disabled`。
>    - 全新空目录可用 README「监控与告警 → 前置条件与启动步骤」中的最小 `.env` 生成块生成；若从 `.env.example` 复制，至少补齐 `POSTGRES_PASSWORD` 并把 `JWT_SECRET`/`ENCRYPTION_KEY` 填上（`BOOTSTRAP_*` 在 `.env.example` 中已带开发默认值）。`BOOTSTRAP_SYSADMIN_PASSWORD=password8` 默认能通过启动配置预检，但仅为开发示例口令，非本机隔离环境请改为强密码。
> 3. **`PYTHON` 是 Makefile 变量，不读 `.env`**：Makefile 设 `PYTHON ?= python3` 且只 `-include .env.test`。没有 `python3` 命令的环境（如多数 Windows 机器只有 `python`）直接 `make monitoring-up` 会在 `monitoring-render` 报 `CreateProcess(...python3...) failed` / `python3: command not found`。请用 `make PYTHON=python monitoring-up` 或 `export PYTHON=python` 传给 make（写进 `.env` 无效）。
> 4. **隔离项目名一致性**：compose 文件顶层写了 `name: woodpecker`，`COMPOSE_PROJECT_NAME`（或 `docker compose -p <项目名>`）优先级高于它。若使用自定义项目名做隔离验收，有两种稳妥写法任选其一：① 直接在根目录 `.env` 中写入 `COMPOSE_PROJECT_NAME=<项目名>`（Compose 会自动读取该 `.env` 项，跨 shell 不失效，推荐）；② 在执行所有 `make` 与 `docker compose` 命令的**同一个 shell** 中先 `export COMPOSE_PROJECT_NAME=<项目名>`（PowerShell：`$env:COMPOSE_PROJECT_NAME="<项目名>"`），且新开终端执行单条 `docker compose` 时注意不要漏设，否则该条命令会回落到 `woodpecker` 项目，误操作该项目既有容器/网络。

> **`ALERT_WEBHOOK_TIMEOUT` 与 Alertmanager v0.27.0 的真实超时口径（诚实披露）**
> Alertmanager `v0.27.0` 的 `webhook_configs` 结构体**没有 `timeout` 字段**（写入该字段会被 Alertmanager 直接拒绝，实测报错 `field timeout not found in type config.plain`），`http_config` 也没有 HTTP 响应超时字段。Alertmanager 单次出站通知的超时上下文来自路由的 `group_interval`（且最小不低于 `10s`）。本增量按规格固定 `group_interval: 1m`，因此单次 Webhook 投递的通知上下文超时实际上限为 **1m**（重试间隔由 Alertmanager 内部退避控制）。脚本保留 `ALERT_WEBHOOK_TIMEOUT`（默认 `10s`）作为输入参数格式校验并在 stdout 打印该说明，不把它伪装成已生效的 per-webhook HTTP 超时写入 YAML，也不为迁就它篡改 `group_interval` 规范值。接收端网关应在自身侧控制响应时限。

> **Alertmanager 容器为什么用 `user: "0:0"`？**
> `prom/alertmanager`（本仓库用同源官方 `quay.io/prometheus/alertmanager:v0.27.0` digest 固定镜像）镜像默认 `USER nobody`（uid 65534），而宿主机 `.runtime/monitoring` 是 `0700`、`token` 与 `alertmanager.yml` 是 `0600` 且属主为执行渲染的运维账号。若用默认 `nobody` 运行容器，绑定挂载后容器内进程会因目录/文件权限拒绝而读不到 `alertmanager.yml` 或 `token`。因此在 `docker-compose.monitoring.yml` 中让 Alertmanager 以 uid 0 运行，**只读**挂载配置目录、配置数据只写命名卷 `alertmanager_data`，且宿主机端口默认只绑 `127.0.0.1`，不修改宿主机上的任何文件权限。

### 3.2 渲染产物与文件权限

`python3 scripts/deploy/render_alertmanager_config.py`（或带 Grafana 预检的 `make monitoring-render`）默认输出到仓库根目录：

```text
.runtime/monitoring/            # 目录权限 0700（已存在为 0755 时也会被强制收紧为 0700）
├── alertmanager.yml            # 文件权限 0600（原子写入，token 写完后最后替换 YAML）
└── token                       # 仅当配置 ALERT_WEBHOOK_BEARER_TOKEN 时存在，权限 0600；不带 token 重渲染会自动删除旧 token 文件
```

- 根 `.gitignore` 已加入 `/.runtime/`；用 `git check-ignore -q .runtime/monitoring/alertmanager.yml` 与 `git check-ignore -q .runtime/monitoring/token` 可验证退出码均为 `0`。
- `docker-compose.monitoring.yml` 把整个 `./.runtime/monitoring` **只读**挂载到容器 `/etc/alertmanager`，YAML 内 `credentials_file` 默认指向容器路径 `/etc/alertmanager/token`（可用渲染脚本参数 `--token-file-path` 覆盖，例如裸机直接运行 `alertmanager` 时指向宿主机绝对路径）。
- 高级用户不使用 Makefile 手工启动 compose 时，至少先运行一次渲染脚本生成 `.runtime/monitoring/alertmanager.yml`；也可参考脱敏示例 [alertmanager.example.yml](../../deploy/monitoring/alertmanager.example.yml) 自行编写（注意示例中的 URL 是 RFC 2606 保留的 `.invalid` 占位域，不能直接上线使用）。

### 3.3 `METRICS_ALLOW_CIDRS` 与 nginx 边界（不改动后端与反代配置）

- `/api/v1/metrics` 不走 nginx 对外暴露：[nginx 模板](../../scripts/deploy/nginx/woodpecker.conf.template) 对 `location = /api/v1/metrics` 返回 **404**（本增量不改 nginx 模板、不碰云服务器既有 nginx）。
- 后端 `/api/v1/metrics` 按 **TCP 对端 IP（`RemoteIP`，不信 `X-Forwarded-For`）** 匹配 `METRICS_ALLOW_CIDRS` 白名单，非白名单来源返回 **403 FORBIDDEN**：
  - `APP_ENV=production` 代码默认值为 `127.0.0.1/32,::1/128`（`internal/config/config.go` 既有逻辑，本增量未修改）。非生产默认不限制，但生产/预发布显式配置时应精确收敛。
  - Compose 中 Prometheus 容器通过内网访问 `api:8080`，API 看到的 TCP 对端是 **Prometheus 容器的内网 IP**（不是 `127.0.0.1`）。如果生产保持默认 `127.0.0.1/32,::1/128` 白名单，Prometheus 抓取会收到 403，`up{job="woodpecker"}` 会变成 `0` 并触发 `WoodpeckerAPITargetDown`！
- **最小网段放行步骤（推荐只放行 Prometheus 出口 IP 的 `/32` 或最小 `/32` 集合）**：

```bash
# 0) 前置：.env 文件已存在且含 POSTGRES_PASSWORD / JWT_SECRET / ENCRYPTION_KEY / GRAFANA_ADMIN_PASSWORD
#    （干净目录生成方法见 §3.1 提示框与 README 监控章节）。
#    若使用自定义隔离项目名，确保本 shell 已 export COMPOSE_PROJECT_NAME=<项目名>（后续所有命令保持同一 shell）。

# 0.5) 关键：先从当前源码构建 api 镜像，避免本地旧 woodpecker-server:latest 被直接复用！
#    普通 up -d / make monitoring-up 不会重建已存在的本地同名镜像；旧镜像可能无 /api/v1/metrics（抓取 404）或无 NB-4 指标。
#    注意 build 会更新本地 woodpecker-server:latest tag；请勿用早于自研迁移 runner 的旧镜像初始化数据卷后再切新二进制。
docker compose -f docker-compose.yml -f docker-compose.monitoring.yml build api

# 1) 首次启动监控栈（若 API 尚未放行 Prometheus IP，此时 Grafana 面板暂无数据属预期，稍等下一步放行后自动恢复）
#    把强密码写进 .env（不要只在当前 shell export GRAFANA_ADMIN_PASSWORD 后下次换 shell 时丢失）：
#    若全新 .env 尚未设置 GRAFANA_ADMIN_PASSWORD，可执行：
#    echo "GRAFANA_ADMIN_PASSWORD=$(openssl rand -base64 24)" >> .env
#    若只配置了本机查看可在 .env 写 ALERT_WEBHOOK_DISABLED=1，生产必须配 ALERT_WEBHOOK_URL。
make monitoring-up   # Windows 无 python3 时执行：make PYTHON=python monitoring-up

# 2) 查 Prometheus 在 compose 网络里的内网 IP（用 compose ps -q 按服务名查容器 ID，兼容任意 COMPOSE_PROJECT_NAME）
PROM_CID="$(docker compose -f docker-compose.yml -f docker-compose.monitoring.yml ps -q prometheus)"
PROM_IP="$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$PROM_CID")"
echo "Prometheus IP: ${PROM_IP}"

# 3) 在根 .env 中设置精确白名单（保留回环，仅追加 Prometheus IP/32；若容器重建 IP 可能变，可改为查 docker network inspect 的 compose 子网最小 CIDR）
#    例如追加/更新一行：METRICS_ALLOW_CIDRS=127.0.0.1/32,::1/128,<PROM_IP>/32
#    注意必须写进 .env 文件！仅 export METRICS_ALLOW_CIDRS=... 不会传入 api 容器（api 通过 env_file: .env 读取它）。
# 4) 重建 api 使新环境变量生效（注意：仅 docker compose restart api 不会重读 .env 的环境变量变更，必须 up -d 触发 recreate）
#    由于 api 环境来自 env_file，up -d 检测到容器 Env 变化会自动 recreate api。
#    带上两个 -f 文件可避免把同项目的 prometheus/grafana/alertmanager 报为 orphan；切勿在只带单个 -f 时加 --remove-orphans（会误删监控三件套）！
docker compose -f docker-compose.yml -f docker-compose.monitoring.yml up -d api

# 5) 验证：Prometheus 内查询 up == 1；非白名单来源直连 api 返回 403 且伪造 XFF 无效
#    （若自定义了项目名，确保 COMPOSE_PROJECT_NAME 仍在环境中，或补 -p <项目名>）
docker compose -f docker-compose.yml -f docker-compose.monitoring.yml exec prometheus \
  wget -qO- http://api:8080/api/v1/metrics >/dev/null && echo "prometheus scrape OK"
# 从不含在白名单的机器请求 http://<api-host>:8080/api/v1/metrics 应返回 403
# 若 wget 返回 404 而不是 403，说明 api 跑的是旧镜像（无 /metrics 路由），回到第 0.5 步 build api 后再 up -d api
```

如果 Docker 网络 IP 会变，建议在隔离环境/测试编排中为 Prometheus 配置固定内网 `ipv4_address` 并仅放行该 `/32`（或在确保网段不与其他不可信容器共享时放行 compose 子网 CIDR，例如 `172.20.0.0/24`）。**不要把 `METRICS_ALLOW_CIDRS=*` 作为常规默认值。**

### 3.4 默认回环绑定（BREAKING）与远程访问

三个服务的宿主机端口映射分别为：

- Prometheus：`"${PROMETHEUS_BIND:-127.0.0.1}:${PROMETHEUS_PORT:-9090}:9090"`
- Grafana：`"${GRAFANA_BIND:-127.0.0.1}:${GRAFANA_PORT:-3000}:3000"`
- Alertmanager：`"${ALERTMANAGER_BIND:-127.0.0.1}:${ALERTMANAGER_PORT:-9093}:9093"`

升级前若有人在其它机器直接访问 `http://<服务器IP>:9090` 或 `http://<服务器IP>:3000`，升级后这些地址将连接拒绝。**优先使用 SSH 本地端口转发**（无需改动任何 `*_BIND`）：

```bash
ssh -N \
  -L 3000:127.0.0.1:3000 \
  -L 9090:127.0.0.1:9090 \
  -L 9093:127.0.0.1:9093 \
  user@<部署服务器>
# 本地浏览器随后访问：
#   Grafana:      http://127.0.0.1:3000   （左侧 Dashboards -> Woodpecker -> Woodpecker Overview）
#   Prometheus:   http://127.0.0.1:9090   （Alerts 页面看规则 pending/firing 状态）
#   Alertmanager: http://127.0.0.1:9093   （Alerts / Silences 页面）
```

确需从其他机器直接访问时：显式设置 `PROMETHEUS_BIND` / `GRAFANA_BIND` / `ALERTMANAGER_BIND`（例如 `10.x.x.x` 内网地址或 `0.0.0.0`），并**必须**同时满足：宿主机防火墙/安全组仅放行运维网段、不暴露公网；Prometheus 与 Alertmanager 本身无内置登录鉴权（Alertmanager 的静默接口可被直接调用），跨不可信网络必须前置带鉴权的反代。注意 Grafana 密码变更也要同步更新 `.env` 后 `make monitoring-up` 重建容器。

---

## 4. 11 条告警规则与排查手册

阈值统一修改位置：**[deploy/monitoring/alerts.yml](../../deploy/monitoring/alerts.yml)** 中对应 `- alert: <规则名>` 的 `expr` / `for`（本文件没有外部变量插值，直接编辑数值）。
修改后必须执行：

```bash
make monitoring-test
# 加载规则无需重建容器（compose 已开启 --web.enable-lifecycle）：
curl -X POST http://127.0.0.1:9090/-/reload
# 若同时修改了 prometheus.yml 的 alerting/rule_files/scrape 结构或端口/环境变量，请执行 make monitoring-up（自动 recreate），不要只 restart
```

> 所有阈值为**试点初值（尚未经真实业务标定）**。上线后先观察 24 小时基线噪声，调整时只允许调整阈值数值并在 PR 写明数据依据，不删除测试断言、不加 `continue-on-error`。

### 4.1 规则速查总表

| # | 告警名 | `severity` | `for` | 触发条件（人话） | 替代/保留关系 |
|---|---|---|---|---|---|
| 1 | `WoodpeckerAPITargetDown` | `critical` | `1m` | Prometheus 抓不到 `job="woodpecker"`（`up == 0`） | 新增 |
| 2 | `WoodpeckerQueueMetricsStale` | `warning` | `1m` | 队列指标最后成功采集时间距现在 `> 60s`（或启动后时间戳一直为 `0`） | 新增 |
| 3 | `WoodpeckerIngestMetricsStale` | `warning` | `2m` | 摄取 DB 指标最后成功聚合时间距现在 `> 90s`（周期 30s，或初始时间戳为 `0`） | 新增 |
| 4 | `WoodpeckerIngestQueueBacklog` | `warning` | `10m` | `max(pending) > 50` 或 `max(最老 queued 年龄) > 600s` | 保留原名并增强条件 |
| 5 | `WoodpeckerIngestFailureBurst` | `warning` | `5m` | 近 15m 窗口 `failed / (failed+success) > 50%` 且 `failed >= 3` | 替代 `WoodpeckerIngestRetriesPiling` |
| 6 | `WoodpeckerIngestTasksStuck` | `warning` | `10m` | `woodpecker_ingest_stale_running_tasks > 0`（超僵尸阈值 running 未回收） | 新增 |
| 7 | `WoodpeckerLLMStageFailureRatio` | `warning` | `10m` | 按 `stage` 分别统计 `llm_chat`/`llm_embed`：10m `(error+timeout)` 占比 `> 20%` 且 `increase >= 20` | 替代 `WoodpeckerLLMErrors` |
| 8 | `WoodpeckerRerankDegraded` | `warning` | `10m` | `failed / (applied+failed) > 20%` 且样本 `>= 10`（不含 `unconfigured`），静默回退 RRF | 新增 |
| 9 | `WoodpeckerQABusinessFailure` | `warning` | `5m` | 非取消终态中 `failed > 20%` 且终态数 `>= 20`（抓 HTTP 200 SSE 内的业务失败） | 新增 |
| 10 | `WoodpeckerRetrievalZeroHitSpike` | `warning` | `15m` | 非错误检索中零命中（原始 0 + rerank 截空）占比 `> 50%` 且非错误检索 `increase >= 20`（30m 窗口） | 新增 |
| 11 | `WoodpeckerHTTP5xx` | `critical` | `5m` | `5xx` 占全部 HTTP 请求 `> 2%` 且 5m 请求量 `>= 10`（`clamp_min` + 最小请求量防除零/单请求误报） | 保留原名并加保护 |

### 4.2 被替换/调整的旧告警名对照表

旧 `alerts.yml` 共 5 条，升级后对照如下：

| 旧规则名（旧表达式概要） | 升级后去向 | 原因与迁移说明 |
|---|---|---|
| `WoodpeckerIngestQueueBacklog`（`woodpecker_asynq_queue_tasks{state="pending"} > 50`，10m） | **保留同名** `WoodpeckerIngestQueueBacklog` | 升级为 `max(pending) > 50 or max(woodpecker_ingest_backlog_age_seconds) > 600`，兼容多队列/多副本并补充业务排队年龄信号 |
| `WoodpeckerIngestRetriesPiling`（`retry` gauge `> 10`，10m） | 由 **`WoodpeckerIngestFailureBurst`** 替代 | `retry` 在确定性失败不重试、或无重试直接全败的场景抓不到真实失败突增。旧 `woodpecker_asynq_queue_tasks{state="retry"}` gauge 仍保留在看板「在线 Worker 数与队列积压」及既有指标中，可继续人工查看 |
| `WoodpeckerLLMErrors`（`rate(stage_failures_total{stage=~"llm_.*"}[10m]) > 0.1`） | 由 **`WoodpeckerLLMStageFailureRatio`** 替代 | 旧规则只看绝对速率（低流量误报/高流量漏报）、漏降级且不区分未配置。新规则用 `stage_calls_total` 算比例并设样本量下限 `>=20`，按 `llm_chat` / `llm_embed` 分开告警 |
| `WoodpeckerHighLatency`（`llm_first_token_seconds` P95 `> 10s`） | **未纳入本批 11 条冻结规则清单**（首 token P95 保留在 Grafana 看板面板 `LLM first token P95`） | §4.6 评审冻结的 11 条规则不含该条。若业务对 TTFT 有明确试点标定后的硬指标，可自行在 `alerts.yml` 追加本地规则并补 `alerts_test.yml` 用例；默认看板仍持续展示 TTFT P95 |
| `WoodpeckerHTTP5xx`（`rate(5xx)/rate(all) > 0.02`，5m） | **保留同名** `WoodpeckerHTTP5xx` | 原表达式在零流量或极小流量下易除零/单请求误报；增加 `clamp_min(..., 0.001)` 与 `increase >= 10` 最小请求量保护 |

### 4.3 逐条排查指引与常用 PromQL

#### 1. `WoodpeckerAPITargetDown`（critical，1m）
- **含义**：Prometheus 连续 1 分钟抓取 `job="woodpecker"`（`http://api:8080/api/v1/metrics`）失败。
- **常见原因**：API 进程退出/unhealthy；compose 内网解析或网络异常；`METRICS_ALLOW_CIDRS` 未放行 Prometheus 容器 IP（抓取返回 **403**）；**复用了本地旧版 `woodpecker-server:latest` 镜像导致目标路径不存在（抓取返回 404）**；`api` 容器重建后名字/健康检查异常。
- **排查步骤**：
  1. `docker compose -f docker-compose.yml -f docker-compose.monitoring.yml ps api prometheus` 确认 `api` 为 `healthy`、`prometheus` 在运行（自定义项目名时确认 `COMPOSE_PROJECT_NAME` 已设置，否则命令默认查 `woodpecker` 项目）。
  2. `docker compose -f docker-compose.yml -f docker-compose.monitoring.yml logs --tail=100 api` 与 `... logs --tail=50 prometheus` 查看启动与抓取错误。典型三类：
     - `403`：`METRICS_ALLOW_CIDRS` 未放行 Prometheus 出口 IP → 按 §3.3 在 `.env` 配白名单并 `up -d api`。
     - **`404 Not Found`（如 `server returned HTTP status 404 Not Found`）**：不是白名单问题！说明当前运行的 `api` 二进制早于 `/api/v1/metrics` 路由。常见诱因是本地已有旧 `woodpecker-server:latest` tag，`make monitoring-up` / `up -d api` 未加 `--build` 直接复用了它。修复：先 `docker compose -f docker-compose.yml -f docker-compose.monitoring.yml build api` 再 `up -d api`（或 `up -d --build api`）。若该库此前被旧版迁移 runner 初始化过、换当前二进制后 `api` 日志出现 `执行迁移 schema.up.sql: ... relation "users" already exists` 并重启循环，测试环境请清理**本测试专用项目**的数据卷（`docker compose ... down -v`，仅限专用测试项目）后用当前源码全新初始化。
     - `connection refused` / `timeout` / `lookup api ... server misbehaving`：API 未监听或容器未在运行/未接入网络（如 `api` 正在重启循环导致 Docker 内嵌 DNS 暂时无记录），先看 `api` 日志定位退出原因。
  3. 在 Prometheus 内测试抓取：`docker compose -f docker-compose.yml -f docker-compose.monitoring.yml exec prometheus wget -S -O- http://api:8080/api/v1/metrics`。
  4. 恢复后确认收到 Webhook `resolved`。
- **常用 PromQL**：`up{job="woodpecker"}`、`up`、`scrape_duration_seconds{job="woodpecker"}`。

#### 2. `WoodpeckerQueueMetricsStale`（warning，1m）
- **含义**：`woodpecker_queue_metrics_last_success_timestamp_seconds` 超过 60 秒未更新（当前差距 >60s）。队列 gauge（`pending` 等）此时显示的是**最后一次成功采集的旧值**，不能当实时深度使用。
- **排查步骤**：检查 API 到 Redis 的网络与 `REDIS_ADDR`/密码是否一致（Redis 容器是否正常 `redis-cli ping`）；看 API 日志中队列采集器报错；确认 API 容器负载/CPU 是否卡死。恢复后时间戳应在下一轮采集（约 15s）更新，告警自动转 resolved。
- **常用 PromQL**：`time() - woodpecker_queue_metrics_last_success_timestamp_seconds`、`woodpecker_asynq_queue_tasks`、`up{job="woodpecker"}`。

#### 3. `WoodpeckerIngestMetricsStale`（warning，2m）
- **含义**：摄取 DB 采集器（30s 周期、单次查询超时 3s）超过 90s 未完成一轮全部聚合查询。
- **排查步骤**：检查 PostgreSQL 是否可连接、是否存在锁等待或慢查询导致 3s 超时（DB 负载突增时 30s 周期连续超时）；查 API 日志采集器超时记录；确认 `api` 未处于高负载阻塞。注意此时 `ingest_finished_tasks_window` 等窗口 gauge 也是最后一次成功轮次的旧值。
- **常用 PromQL**：`time() - woodpecker_ingest_metrics_last_success_timestamp_seconds`、`woodpecker_ingest_finished_tasks_window`。

#### 4. `WoodpeckerIngestQueueBacklog`（warning，10m）
- **含义**：asynq `pending` 最大队列深度 >50 持续 10m，或最老业务 `queued` 任务已等待 >600s。
- **排查步骤**：区分“Worker 不在线”还是“处理太慢/模型配额限流”：查看 `woodpecker_workers_online` 是否为 0（Worker 容器全挂或未启动 `--mode=worker`/`all`）；若在线则看 `active` 是否满载、队列是否大量 `retry`、模型 embed 接口是否超时/429。注意多队列时用 `max by (queue)` 找到具体积压队列。
- **常用 PromQL**：`max by (queue) (woodpecker_asynq_queue_tasks{state="pending"})`、`woodpecker_workers_online`、`woodpecker_ingest_backlog_age_seconds`、`sum by (state) (woodpecker_asynq_queue_tasks)`。

#### 5. `WoodpeckerIngestFailureBurst`（warning，5m）
- **含义**：近 15m 完成且当前仍为 `failed` 的任务 ≥3 且占比 >50%（专门抓认证失败、仓库超限、出站 SSRF 拒绝等确定性失败零重试场景）。指标是窗口快照 gauge，**不要用 `rate()`**。
- **排查步骤**：在数据库执行只读查询查看近 15 分钟完成任务的失败摘要（`status`：`3`=成功、`4`=失败；`error` 列截断 120 字符，转发到外部工单前注意脱敏）：

  ```bash
  docker compose exec postgres psql -U "${POSTGRES_USER:-woodpecker}" -d "${POSTGRES_DB:-woodpecker}" -c \
    "SELECT status, left(error, 120) AS err_summary, count(*) FROM ingest_tasks WHERE finished_at > now() - interval '15 minutes' GROUP BY status, left(error, 120) ORDER BY count(*) DESC;"
  ```

  重点核对：Git token 失效/无权限、仓库大小超限、`FETCH_ALLOW_CIDRS` 未放行内网 URL、embedding 模型服务地址/密钥/维度配置错误。与 rerank `unconfigured` 无关。
- **常用 PromQL**：`sum(woodpecker_ingest_finished_tasks_window{window="15m", result="failed"}) / clamp_min(sum(woodpecker_ingest_finished_tasks_window{window="15m", result=~"failed|success"}), 1)`。

#### 6. `WoodpeckerIngestTasksStuck`（warning，10m）
- **含义**：`running` 任务的心跳（`COALESCE(heartbeat_at, started_at, created_at)`）已超过 `WORKER_ZOMBIE_TIMEOUT_MINUTES` 却持续 10 分钟未被僵尸清扫回收。
- **排查步骤**：查看 `woodpecker_workers_online` 与 Worker 日志是否出现大分块/大模型调用长时间不刷新心跳；检查 DB 时钟与 Worker 时钟偏移；确认僵尸清扫器在运行（Worker 进程是否处于僵死状态需重启 Worker 容器，重启前先确认任务 fencing 机制能防止旧写入覆盖）。持续 >30m 未自愈时考虑滚动重启 Worker。
- **常用 PromQL**：`woodpecker_ingest_stale_running_tasks`、`woodpecker_workers_online`。

#### 7. `WoodpeckerLLMStageFailureRatio`（warning，10m）
- **含义**：`llm_chat` 或 `llm_embed` 各自在 10 分钟内 `error+timeout` 占比 >20% 且总调用量 ≥20。告警标签带 `stage`（`stage="llm_chat"` 或 `stage="llm_embed"`），两阶段独立求值不混算平均。
- **排查步骤**：按告警的 `stage` 标签定位是问答 chat 模型还是向量化 embed 模型；检查对应模型条目的 `base_url`、密钥、供应商限流（429）与配额、模型冷启动超时；`query_rewrite` 的模型调用不在本规则分母中。
- **常用 PromQL**：
  - `sum by (stage, outcome) (rate(woodpecker_stage_calls_total{stage=~"llm_chat|llm_embed"}[10m]))`
  - `sum by (stage) (rate(woodpecker_stage_calls_total{stage=~"llm_chat|llm_embed", outcome=~"error|timeout"}[10m])) / on(stage) clamp_min(sum by (stage) (rate(woodpecker_stage_calls_total{stage=~"llm_chat|llm_embed"}[10m])), 0.001)`

#### 8. `WoodpeckerRerankDegraded`（warning，10m）
- **含义**：已配置 rerank 的检索里 `failed` 占 `applied+failed` 比例 >20% 且样本 ≥10，说明系统正大量静默回退 RRF 融合序，回答引用相关性可能下降。未配置 rerank（`unconfigured`）绝不会触发本告警。
- **排查步骤**：查看 rerank 服务 `base_url`/密钥/超时与模型负载；用看板「Rerank 执行三态占比」确认 `failed` 与 `unconfigured` 比例（若 `unconfigured` 高只是未启用精排，检查 KB/全局是否预期关闭 rerank）。服务恢复后占比回落自动 resolved。
- **常用 PromQL**：`sum(rate(woodpecker_rerank_step_total{outcome="failed"}[10m])) / clamp_min(sum(rate(woodpecker_rerank_step_total{outcome=~"applied|failed"}[10m])), 0.001)`。

#### 9. `WoodpeckerQABusinessFailure`（warning，5m）
- **含义**：排除客户端主动取消（`cancelled`）后，问答终态 `failed` 占比 >20% 且样本 ≥20。专门捕捉 HTTP 状态码仍是 **200** 的 SSE 流内部失败（`error` 终态、空流、引用越界拒绝、检索或保存失败），补传统 `HTTP5xx` 盲区。
- **排查步骤**：按 `code` 标签拆分定位（看板「问答失败与部分答案 code 分布」）：
  - `LLM_001`/`LLM_002`：chat 模型流中断或空流 → 查模型供应商状态、代理超时缓冲（SSE 反代 `proxy_buffering off`）。
  - `MODEL_001`：模型解析/配置失败 → 查模型条目与密钥。
  - `RETRIEVAL_001`：检索执行失败 → 查 PG/pgvector 慢查询或 SQL 异常日志。
  - `TIMEOUT`：上下文 deadline → 查上游耗时与超时配置。
  - `INTERNAL`/`OTHER`：保存失败或未分类异常 → 查 API 服务日志与 DB 写入。
- **常用 PromQL**：`sum by (code, outcome) (rate(woodpecker_qa_terminal_total{outcome=~"failed|partial"}[10m]))`、`sum by (outcome) (increase(woodpecker_qa_terminal_total[10m]))`。

#### 10. `WoodpeckerRetrievalZeroHitSpike`（warning，15m）
- **含义**：非错误检索中零命中（`zero_raw_candidates` + `zero_after_rerank_filter`）占比 >50% 且非错误检索 30m 内 ≥20 次，持续 15m。用于试点调阈值期发现“模型调了但搜不到资料”的退化。
- **排查步骤**：看板「检索结果四分类比例」并排对比两种零命中：
  - `zero_raw_candidates` 高：混合检索原始候选即为 0 → 检查 `min_similarity`（`max_distance`）是否过严、知识库文档是否完成索引（`ready`）、查询是否命中了错误的 embedding 模型覆盖/未重建索引、关键词阈值与中文分词。
  - `zero_after_rerank_filter` 高：原始候选 >0 但被 `min_relevance` 截空 → rerank 分数分布整体偏低或阈值标定过严。
  - 若伴随 `error` 桶上升，先处理 `stage_calls_total` 中的 `llm_embed` 失败。
- **常用 PromQL**：`sum by (result) (rate(woodpecker_retrieval_requests_total{result!="error"}[30m]))`、各 `source` 分布 `sum by (source, result) (increase(woodpecker_retrieval_requests_total[30m]))`。

#### 11. `WoodpeckerHTTP5xx`（critical，5m）
- **含义**：HTTP 5xx 占全部请求 >2% 且 5m 总请求 ≥10。区别于 SSE 内的 200 业务失败（后者看 `WoodpeckerQABusinessFailure`）。
- **排查步骤**：按 `route` / `status` 定位具体接口（是 `/healthz`、鉴权接口、上传还是检索接口）；查 nginx 与 API 日志 panic/超时；确认 `up{job="woodpecker"}` 是否同时为 0（若 API 直接不可达通常伴随 `WoodpeckerAPITargetDown` critical，优先恢复 API 可用性）。
- **常用 PromQL**：`sum by (status, route) (rate(woodpecker_http_requests_total{status=~"5.."}[5m]))`、`sum by (status) (rate(woodpecker_http_requests_total[5m]))`。

---

## 5. Grafana 看板说明

- 路径：Grafana 左侧 **Dashboards → Woodpecker → Woodpecker Overview**（`uid`：`woodpecker-overview`）。
- 数据源：provisioning 自动注入的 `Prometheus`（`uid`：`prometheus`，地址 `http://prometheus:9090`）。若面板显示 `No data`：
  1. 先查 Prometheus `up` 是否为 `1`（若为 0 且返回 `403`，见 §3.3 配置 `METRICS_ALLOW_CIDRS`；若返回 **`404`** 为旧镜像无 `/metrics` 路由，见 §4.3 第 1 条重新 `build api`）；
  2. 再查对应指标是否已由后端版本暴露（新增指标依赖 PR-1～PR-4 合入并部署，见文首前提；若 Prometheus 连基础指标都没抓到或指标族缺失，核对当前容器镜像 ID 是否确实由当前源码构建）；
  3. 注意 histogram `rate` 需要至少 2 个抓取点，刚启动看板约 30–60s 后出曲线。
  4. **区分「链路无数据」与「业务零事件」**：`up=1` 且指标族已暴露时，19 个面板中大多数（实测干净环境启动后即有 17 个出数）会立即有值；而 `Stage failures by stage/reason`（基于 `woodpecker_stage_failures_total`）与「各阶段 P50/P95 耗时」（基于 `woodpecker_stage_duration_seconds_bucket`）只对**已发生的阶段调用**求 `rate`，全新环境尚未产生 LLM 调用/检索等阶段事件时返回空向量属正常业务零样本，不是监控故障，产生业务请求后自然出曲线。
- 面板构成（共 19 个面板，递归计数同为 19）：
  - 保留原有 5 个面板（HTTP 状态速率、HTTP P95 按路由、LLM TTFT P95、asynq 队列按状态、旧 `stage_failures_total` 速率）。
  - 新增覆盖 §4.6 全部 7 类要求的视图，另加问答终态耗时与引用越界重试速率：
    1. 问答六终态速率与占比（`outcome` 分组）；
    2. 问答失败与部分答案 `code` 分布（`code` 分组）；
    3. 检索结果四分类比例与绝对速率（`zero_raw_candidates` 与 `zero_after_rerank_filter` 同视图并排区分）；
    4. Rerank 三态占比（`applied` / `unconfigured` / `failed`）；
    5. 摄取近 15m `success` vs `failed` 窗口快照与最老排队时长（面板描述明确禁止 `rate()`）；
    6. 在线 Worker 数与队列积压，以及「队列/摄取指标最后成功采集距今秒数」单值面板（`time() - ..._last_success_timestamp_seconds`）；
    7. 各阶段调用成功率（`stage_calls_total{outcome="success"}` 占比）与 `stage_duration_seconds` 的 P50/P95（面板描述写明部分阶段只记录成功耗时的口径差异），另补充 `woodpecker_qa_terminal_duration_seconds` 的 P50/P95 供业务终态 SLA 对照。

---

## 6. Webhook 接收端格式、鉴权与群机器人边界

### 6.1 报文格式与分组节奏

默认 `route` 配置：

```yaml
route:
  receiver: woodpecker-webhook
  group_by: ['alertname', 'severity']
  group_wait: 30s
  group_interval: 1m
  repeat_interval: 4h
```

接收端收到的 `POST` 请求：
- `Content-Type: application/json`
- 若配置了 `ALERT_WEBHOOK_BEARER_TOKEN`：Header `Authorization: Bearer <token>`（由 `http_config.authorization` 从 `credentials_file` 读取）
- Body 为 Alertmanager 标准 JSON：

```json
{
  "version": "4",
  "groupKey": "{}:{alertname=\"WoodpeckerHTTP5xx\", severity=\"critical\"}",
  "truncatedAlerts": 0,
  "status": "firing",
  "receiver": "woodpecker-webhook",
  "groupLabels": {
    "alertname": "WoodpeckerHTTP5xx",
    "severity": "critical"
  },
  "commonLabels": {
    "alertname": "WoodpeckerHTTP5xx",
    "severity": "critical",
    "job": "woodpecker"
  },
  "commonAnnotations": {
    "summary": "HTTP 5xx 比例超过 2%",
    "description": "5xx 比例超过 2% 且 5 分钟内请求量不少于 10，检查 API 日志与依赖服务；SSE 内业务错误另看问答业务失败告警。"
  },
  "externalURL": "http://127.0.0.1:9093",
  "alerts": [
    {
      "status": "firing",
      "labels": {
        "alertname": "WoodpeckerHTTP5xx",
        "severity": "critical",
        "job": "woodpecker",
        "instance": "api:8080"
      },
      "annotations": {
        "summary": "HTTP 5xx 比例超过 2%",
        "description": "..."
      },
      "startsAt": "2026-12-26T10:00:00.000Z",
      "endsAt": "0001-01-01T00:00:00Z",
      "generatorURL": "http://.../graph?g0.expr=..."
    }
  ]
}
```

- **`status` 顶层字段**为 `"firing"` 或 `"resolved"`（数组内每个 alert 元素也有自己的 `status`）。因为 `send_resolved: true`，恢复后 Alertmanager 会推送 `status: "resolved"`，接收端应据此关闭/消除对应告警事件（按 `labels` 或 `fingerprint` 匹配 firing 事件）。
- **重试与状态码**：接收端处理成功返回 **2xx**（建议 `200`）。非 2xx 或超时会触发 Alertmanager 重试；请让接收端尽量幂等（可用 `groupKey` + 时间窗口或 `alerts[*].fingerprint` 去重）。
- **超时口径**：见 §3.1 关于 `ALERT_WEBHOOK_TIMEOUT` 与 `group_interval` 的诚实说明（当前单次通知上下文超时上限为 `1m`）。接收端处理耗时建议控制在秒级（先落队列异步转发外部渠道再返回 200，避免接收端慢导致 Alertmanager 反复重投）。
- **状态接口脱敏**：Alertmanager `/api/v2/status` 返回的 `config.original` 中 `url` 会被序列化为 `<secret>`（`SecretURL` 类型），Bearer token 也不会回显（因为放在外部 `credentials_file` 中）；实测 token 明文不出现在 YAML、`/api/v2/status` 与 Alertmanager 日志中（通知报错日志里 URL 亦显示为 `Post "<redacted>"`）。但 `.runtime/monitoring/alertmanager.yml` 本地文件本身仍明文含 URL（所以文件 `0600`、目录 `0700`、宿主机端口默认绑 `127.0.0.1`）。

### 6.2 飞书 / 企业微信 / 钉钉群机器人适配边界（已拍板不做原生适配器）

- 本增量交付的外部接收端是**标准 Alertmanager Webhook 接收端**（例如团队已有运维告警网关、Alertmanager webhook adapter、自建 HTTP 接收服务）。
- **不能直接把 `ALERT_WEBHOOK_URL` 填成飞书/企微/钉钉自定义群机器人的 Webhook 地址就期待群里收到可读文本**。这些自定义机器人要求各自的专有报文（飞书/企微为 `msg_type` + `text`/`content`，钉钉为 `msgtype` + `text`），收到裸 Alertmanager JSON 会返回参数错误并丢弃消息。
- 若团队最终告警落点是这类群机器人，必须在 `ALERT_WEBHOOK_URL` 前面部署一层**协议适配转发器**（由现有运维告警网关转换，或另行立项开发专用转发器），本增量不内置该适配器（避免把未经确认的群消息模板和外部平台 SDK 混入仓库）。

### 6.3 显式禁用外发（仅本机查看）

临时或纯内网演示不想外发时：

```bash
# .env 中写 ALERT_WEBHOOK_DISABLED=1，或命令行注入：
ALERT_WEBHOOK_DISABLED=1 make monitoring-up
```

行为保证：
1. 渲染命令返回 `0`，stdout 摘要固定打印含 **“未配置外部告警通知”** 的警示文案；
2. 生成的 `.runtime/monitoring/alertmanager.yml` 中 `route.receiver` 指向无 `webhook_configs` 的本地空接收器 `disabled-local-only`，**不引用任何空 URL Webhook**，也不会生成 `token` 文件（若之前有旧 `token` 文件会被清理）；
3. Prometheus 与 Alertmanager 仍正常抓取、求值、保存和展示告警（通过 `http://127.0.0.1:9090/alerts` 和 `http://127.0.0.1:9093` 查看），只是不外发。
4. 恢复外发：从 `.env` 移除 `ALERT_WEBHOOK_DISABLED=1`（或改为非 `"1"`），配置真实 `ALERT_WEBHOOK_URL`，然后**先渲染并强制重建 Alertmanager 容器**（仅重跑 `make monitoring-up` 不够，原因见下）：

   ```bash
   make monitoring-render   # Windows 无 python3 时：make PYTHON=python monitoring-render
   docker compose -f docker-compose.yml -f docker-compose.monitoring.yml up -d --force-recreate alertmanager
   ```

   > **为什么仅改 `.env` 里的 URL/Token/`ALERT_WEBHOOK_DISABLED` 后跑 `make monitoring-up` 不生效（AC-14 实测确认）**
   > `docker-compose.monitoring.yml` 只把宿主机 `./.runtime/monitoring` **只读 bind mount** 到容器 `/etc/alertmanager`，并未把 `ALERT_WEBHOOK_URL` 等变量放进 `alertmanager` 服务的 `environment`。Compose 按服务配置 hash 决定是否重建容器：只改挂载文件内容，compose 服务配置 hash 不变，`make monitoring-up`（内部是普通 `up -d`）会打印 `Container ...-alertmanager-1 Running` 而**原样复用旧容器**。同时 Alertmanager 启动参数没有 `--web.enable-lifecycle`，`POST /-/reload` 不可用（`docker restart` 虽能重读挂载文件，但 compose 文档与配置 hash 不更新，统一推荐上面的 `up -d --force-recreate alertmanager`）。实测改 URL 后直接 `make monitoring-up`：容器 `Created` 时间戳不变、磁盘 YAML 已是新 URL，但测试告警仍投递到**旧 URL**；执行 `up -d --force-recreate alertmanager` 后立即投递到新 URL。同理，从 `ALERT_WEBHOOK_DISABLED=1` 切回外发若不强制重建，Alertmanager 会继续按内存中的 `disabled-local-only` 空接收器运行而**不发任何外部通知**。

---

## 7. 离线自检与上线/回滚操作步骤

### 7.1 离线自检命令（CI 与合入前必跑）

```bash
# 方式一：Makefile 一键（渲染脚本单测 + Docker 内与 compose 同镜像 promtool 检查）
make monitoring-test

# 方式二：等价手工命令（promtool 使用与 docker-compose.monitoring.yml 完全相同的镜像 tag/digest）
docker run --rm --entrypoint promtool \
  -v "$PWD/deploy/monitoring:/mnt:ro" \
  -v "$PWD/deploy/monitoring/alerts.yml:/etc/prometheus/alerts.yml:ro" \
  quay.io/prometheus/prometheus:v2.55.1@sha256:2659f4c2ebb718e7695cb9b25ffa7d6be64db013daba13e05c875451cf51b0d3 \
  check config /mnt/prometheus.yml

docker run --rm --entrypoint promtool \
  -v "$PWD/deploy/monitoring:/mnt:ro" \
  quay.io/prometheus/prometheus:v2.55.1@sha256:2659f4c2ebb718e7695cb9b25ffa7d6be64db013daba13e05c875451cf51b0d3 \
  check rules /mnt/alerts.yml

docker run --rm --entrypoint promtool \
  -v "$PWD/deploy/monitoring:/mnt:ro" \
  quay.io/prometheus/prometheus:v2.55.1@sha256:2659f4c2ebb718e7695cb9b25ffa7d6be64db013daba13e05c875451cf51b0d3 \
  test rules /mnt/alerts_test.yml

# 渲染脚本离线单测（纯标准库，不依赖 Docker）
python3 -m unittest discover -s scripts/deploy -p "test_render_alertmanager_config.py" -v
```

> **平台差异说明**：完整 `make monitoring-test` 是 **Linux/POSIX 门禁**（CI 在 Linux 上执行）：Windows 上即便改用 `make PYTHON=python monitoring-test` 让解释器跑起来，渲染脚本单测中的 `0700`/`0600` 权限断言也会因 NTFS 权限位模拟差异失败（如 `438 != 384` / `511 != 448`），且方式二 `docker run -v "$PWD/..."` 依赖 POSIX 路径风格。Windows 本地如需在宿主机直接跑渲染逻辑检查可单独运行 `python scripts/deploy/render_alertmanager_config.py --help` 或指向临时目录验证渲染输出；完整离线自检请在 Linux 或 CI 中执行。

`alerts_test.yml` 共 40 个测试组、108 个断言点，对 11 条规则每条提供独立命名的 ≥3 个测试块，覆盖阈值内边界（含 `=` 阈值精确边界与计数下限 `n-1`/`n`）、持续 `< for` 不触发、达到 `for` 进入 `firing`（校验精确 `alertname`、`severity` 与 `stage`/`job` 标签及非空 `summary`/`description`），以及规格全部专项边界。测试使用 Prometheus 镜像内 `promtool` 原生执行，不设置 `continue-on-error`、不做失败自动重跑。

### 7.2 推荐上线顺序（先让指标存在，再切新告警）

1. **确认代码与镜像版本并构建 API 镜像**：确认部署目标包含 PR-1～PR-5，使用含新指标埋点构建的 API 镜像（本增量无 SQL schema 变更）。**Compose 默认只在本地缺少 `woodpecker-server:latest` 时才构建**：若机器上已有旧 tag 镜像，直接 `up -d` 或 `make monitoring-up` 会静默复用旧二进制。源码部署/验收请在仓库根目录先显式构建：

```bash
docker compose -f docker-compose.yml -f docker-compose.monitoring.yml build api
# 或在启动时强制构建：docker compose -f docker-compose.yml -f docker-compose.monitoring.yml up -d --build api
```

   若 R-02 升级手册届时已合入，按 `scripts/deploy/linux/upgrade.sh` 及仓库升级手册流程先备份（R-02 手册脚本当前不在 `origin/dev` 上，属尚未合入产物，不在本文中写死链接）。
2. **确认后端指标与白名单**：
   - `curl -sS http://<host>/api/v1/readyz` 返回 200；
   - 在允许的来源上确认 `/api/v1/metrics` 含 `woodpecker_stage_calls_total`、`woodpecker_qa_terminal_total`、`woodpecker_rerank_step_total`、`woodpecker_retrieval_requests_total` 及新鲜度/窗口 gauge；
   - 按 §3.3 在 `.env` 把 `METRICS_ALLOW_CIDRS` 设为含 Prometheus 内网出口 IP/32（或最小 compose 子网）的列表，并 `docker compose -f docker-compose.yml -f docker-compose.monitoring.yml up -d api` 生效（`up` 会自动 recreate 容器；只 `restart` 不重读环境变量）。
3. **配置 Webhook 凭据（不入库）**：根目录 **`.env` 文件必须存在**，写入 `ALERT_WEBHOOK_URL`（以及可选 `ALERT_WEBHOOK_BEARER_TOKEN`）和强随机 `GRAFANA_ADMIN_PASSWORD`；干净环境还需在 `.env` 含 `POSTGRES_PASSWORD`、`JWT_SECRET`、32 字节 `ENCRYPTION_KEY`（见 §3.1 提示框）。Linux 下 `chmod 600 .env`。若是群机器人，确认 URL 前面已有兼容 Alertmanager JSON 的适配网关。提前通知运维团队端口默认绑定收紧为 `127.0.0.1` 的 BREAKING 变更与 SSH 隧道访问方式。
4. **启动监控栈**：

```bash
make monitoring-up
# Windows 无 python3 命令时：make PYTHON=python monitoring-up
# 若 Alertmanager 此前已在运行，且本次修改了 ALERT_WEBHOOK_URL / ALERT_WEBHOOK_BEARER_TOKEN / ALERT_WEBHOOK_DISABLED，
# 在 make monitoring-up 之后还必须执行（否则 Alertmanager 仍按内存旧配置投递，见 §6.3）：
# docker compose -f docker-compose.yml -f docker-compose.monitoring.yml up -d --force-recreate alertmanager
```

   内部顺序为：先 `python3 scripts/deploy/render_alertmanager_config.py --check-grafana-password` 检查并渲染 `.runtime/monitoring`（任一检查不过即非零退出，**不会**调用 `docker compose up`），再执行 `docker compose -f docker-compose.yml -f docker-compose.monitoring.yml up -d prometheus alertmanager grafana`。`up -d` 会根据配置 hash 变化自动 recreate `prometheus` 与 `api`（环境变量/`env_file` 变化时）、启动 `alertmanager`、更新 Grafana 看板；但**不会仅因挂载的 `alertmanager.yml` 内容变化而 recreate `alertmanager`**。自定义 `COMPOSE_PROJECT_NAME` 时确保与首次启动使用同一个项目名。
5. **确认目标与规则健康**：浏览器经 SSH 隧道打开 Prometheus `http://127.0.0.1:9090/targets` 确认 `woodpecker` target 为 `UP`（刚启动 15s 内尚未首轮抓取属正常，稍等刷新；若为 `DOWN` 且 `lastError` 是 `404` 说明用了旧镜像，回第 1 步 `build api`）；`http://127.0.0.1:9090/rules` 确认 `woodpecker` group 下 11 条规则全部加载且无错误。打开 Grafana `Woodpecker Overview`（`uid: woodpecker-overview`）确认面板出数（业务零样本面板的 `No data` 见 §5 第 4 条）。

### 7.3 手动触发一次测试告警（不伪造生产事故）

下面给两种安全做法。QA/陌生同事独立验收时建议按顺序执行：

#### 方法 A：直接经 Alertmanager API 验证“Alertmanager → Webhook”外发与鉴权通路（最轻量，不触碰业务容器）

> **为什么接收器不能简单监听宿主机 `127.0.0.1:18099`？**
> Alertmanager 在容器中运行，容器里的 `127.0.0.1` 是 **Alertmanager 容器自身的回环网卡**，不是宿主机。若接收器只监听宿主机 `127.0.0.1:18099` 且 `ALERT_WEBHOOK_URL=http://127.0.0.1:18099/...`，Alertmanager 出站请求会在自己容器内得到 `Connection refused`（本环境实测复现）。`alertmanager` 服务默认也没有配置 `host.docker.internal` 的 `extra_hosts` 映射。
> 最稳的本机做法是把临时接收器作为 **Docker 容器接入监控栈所在的 compose 网络**，用容器别名 `ac14-webhook` 通信；下面命令用 `python -c` 内联运行脚本，**不挂载宿主机文件**（避免 Windows 盘符冒号/非 ASCII 路径导致挂载失败），跨平台 bash 与 PowerShell 均可直接粘贴执行。

前置检查：
- 监控栈已经按 §7.2 启动且 `alertmanager` 容器已创建（`docker compose -f docker-compose.yml -f docker-compose.monitoring.yml ps` 可见 `alertmanager`）。
- 当前 shell 的项目名设置与启动监控栈时一致（或 `.env` 中写有 `COMPOSE_PROJECT_NAME`）：若启动监控栈时 `export COMPOSE_PROJECT_NAME=xxx` 了，请保持该变量在同一个 shell 生效；未设置则使用默认项目。下面通过 `docker compose ... ps -aq` 自动取实际容器与网络名，**不硬编码 `woodpecker-*` 容器名或网络名**。
- 先按「无 Bearer 鉴权」跑通默认示例：确认 `.env` 中**没有**非空的 `ALERT_WEBHOOK_BEARER_TOKEN`（若有，删除该行或设为空值，或按后面可选 Bearer 小节同步设置 `EXPECT_TOKEN`）。

启动临时接收容器（根据你的终端从下面两个完整版中**二选一**复制执行）：

PowerShell 完整版（Windows 直接复制这一整块执行）：

```powershell
$AM_CID = (docker compose -f docker-compose.yml -f docker-compose.monitoring.yml ps -aq alertmanager)
$MON_NET = (docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}}{{end}}' $AM_CID)
Write-Host "Alertmanager container=$AM_CID network=$MON_NET"
docker rm -f ac14-webhook 2>$null | Out-Null
docker run -d --name ac14-webhook --network $MON_NET --network-alias ac14-webhook -e EXPECT_TOKEN= python:3.12-alpine python -c '
import http.server, json, os
expected = os.environ.get("EXPECT_TOKEN") or None

class H(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        d = json.loads(body.decode("utf-8"))
        names = [a.get("labels", {}).get("alertname") for a in d.get("alerts", [])]
        auth = self.headers.get("Authorization", "")
        ok = (auth == "Bearer " + expected) if expected else (auth == "")
        print("received status=" + str(d.get("status")) + " alertnames=" + str(names) + " bearer_match=" + str(ok), flush=True)
        self.send_response(200)
        self.end_headers()
        self.wfile.write(b"{}")

    def log_message(self, *args):
        pass

http.server.ThreadingHTTPServer(("0.0.0.0", 18099), H).serve_forever()
'
docker logs ac14-webhook
```

Bash 完整版（Linux / macOS / Git Bash 复制这一整块执行）：

```bash
AM_CID="$(docker compose -f docker-compose.yml -f docker-compose.monitoring.yml ps -aq alertmanager)"
MON_NET="$(docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}}{{end}}' "$AM_CID")"
echo "Alertmanager container=$AM_CID network=$MON_NET"
docker rm -f ac14-webhook 2>/dev/null || true
docker run -d --name ac14-webhook \
  --network "$MON_NET" --network-alias ac14-webhook \
  -e EXPECT_TOKEN= \
  python:3.12-alpine python -c '
import http.server, json, os
expected = os.environ.get("EXPECT_TOKEN") or None

class H(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        d = json.loads(body.decode("utf-8"))
        names = [a.get("labels", {}).get("alertname") for a in d.get("alerts", [])]
        auth = self.headers.get("Authorization", "")
        ok = (auth == "Bearer " + expected) if expected else (auth == "")
        print("received status=" + str(d.get("status")) + " alertnames=" + str(names) + " bearer_match=" + str(ok), flush=True)
        self.send_response(200)
        self.end_headers()
        self.wfile.write(b"{}")

    def log_message(self, *args):
        pass

http.server.ThreadingHTTPServer(("0.0.0.0", 18099), H).serve_forever()
'
docker logs ac14-webhook
```

刚启动时 `docker logs ac14-webhook` 暂无输出属正常（脚本收到首个 POST 才打印日志）；执行 `docker ps --filter name=ac14-webhook` 确认容器状态为 `Up` 即启动成功（若立即退出，用 `docker logs ac14-webhook` 看报错，常见为未整段复制或容器名冲突）。

然后临时把 `.env` 的 `ALERT_WEBHOOK_URL` 指向该接收容器（`http://ac14-webhook:18099/webhook`；若 `.env` 之前有 `ALERT_WEBHOOK_DISABLED=1` 先删除或改为 `0`），**重新渲染并强制重建 Alertmanager** 使新 URL 生效。按你的终端二选一执行下面的幂等更新块：

- PowerShell 更新 `.env` 中 URL 一行（若不存在则追加）：
  ```powershell
  $txt = Get-Content .env -Raw
  if ($txt -match '(?m)^ALERT_WEBHOOK_URL=') {
    $txt = $txt -replace '(?m)^ALERT_WEBHOOK_URL=.*$', 'ALERT_WEBHOOK_URL=http://ac14-webhook:18099/webhook'
  } else {
    $txt = $txt.TrimEnd() + "`nALERT_WEBHOOK_URL=http://ac14-webhook:18099/webhook`n"
  }
  $txt = $txt -replace '(?m)^ALERT_WEBHOOK_DISABLED=.*\r?\n?', ''
  Set-Content -Path .env -Value $txt -Encoding utf8
  make PYTHON=python monitoring-render
  docker compose -f docker-compose.yml -f docker-compose.monitoring.yml up -d --force-recreate alertmanager
  ```
- Bash 更新 `.env` 中 URL 一行：
  ```bash
  sed -i '/^ALERT_WEBHOOK_URL=/d; /^ALERT_WEBHOOK_DISABLED=/d' .env
  echo 'ALERT_WEBHOOK_URL=http://ac14-webhook:18099/webhook' >> .env
  make monitoring-render
  docker compose -f docker-compose.yml -f docker-compose.monitoring.yml up -d --force-recreate alertmanager
  ```

验证从 Alertmanager 容器能连通接收器（命令输出 `{}` 且退出码为 0 即网络与端口可达；接收器日志会多一行 `status=probe alertnames=[]` 的连通性探针记录，与后面的测试告警互不干扰）：

```bash
docker compose -f docker-compose.yml -f docker-compose.monitoring.yml exec alertmanager \
  wget -qO- -T 5 --post-data='{"version":"4","status":"probe","alerts":[]}' http://ac14-webhook:18099/webhook
```

经 Alertmanager API 投递一条**非生产业务规则名**的测试告警。**请先在同一 shell 会话中执行投递 firing 的部分，等接收器 `docker logs` 打印 `status=firing` 后，再执行第二段带 `endsAt` 的恢复部分**（不要把 `endsAt` 与 `startsAt` 同时设为当前时间直接发——从未激活即过期的告警 Alertmanager 不会按 firing 发送）：

Bash：

```bash
# 第一段：投递 firing（$NOW 保留在当前 shell 供第二段使用）
NOW="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
curl -sS -X POST http://127.0.0.1:9093/api/v2/alerts \
  -H "Content-Type: application/json" \
  -d "[{\"labels\":{\"alertname\":\"WoodpeckerManualWebhookTest\",\"severity\":\"info\"},\"annotations\":{\"summary\":\"manual webhook path test\",\"description\":\"ops manual verification\"},\"startsAt\":\"$NOW\"}]"

# 等约 group_wait: 30s 后查看接收器输出（另开终端执行，或在当前终端等 35s）：
# docker logs --tail=10 ac14-webhook
# 预期看到：received status=firing alertnames=['WoodpeckerManualWebhookTest'] bearer_match=True

# 第二段：确认收到 firing 后，再在同一 shell 执行本段恢复（$NOW 沿用第一段）
END="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
curl -sS -X POST http://127.0.0.1:9093/api/v2/alerts \
  -H "Content-Type: application/json" \
  -d "[{\"labels\":{\"alertname\":\"WoodpeckerManualWebhookTest\",\"severity\":\"info\"},\"annotations\":{\"summary\":\"manual webhook path test\",\"description\":\"ops manual verification\"},\"startsAt\":\"$NOW\",\"endsAt\":\"$END\"}]"
# 约 group_interval: 1m 内 docker logs ac14-webhook 出现：
# received status=resolved alertnames=['WoodpeckerManualWebhookTest'] bearer_match=True
```

PowerShell（请在同一 PowerShell 会话中依次执行；用字符串拼接确保请求体是 JSON 数组 `[...]`，避免 `ConvertTo-Json` 把单元素数组展开成对象导致 400）：

```powershell
# 第一段：投递 firing
$NOW = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
$bodyFire = '[{"labels":{"alertname":"WoodpeckerManualWebhookTest","severity":"info"},"annotations":{"summary":"manual webhook path test","description":"ops manual verification"},"startsAt":"' + $NOW + '"}]'
Invoke-WebRequest -Uri "http://127.0.0.1:9093/api/v2/alerts" -Method Post -ContentType "application/json" -Body $bodyFire

# 第二段：等 docker logs ac14-webhook 出现 status=firing ... bearer_match=True 后，再执行恢复：
$END = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
$bodyRes = '[{"labels":{"alertname":"WoodpeckerManualWebhookTest","severity":"info"},"annotations":{"summary":"manual webhook path test","description":"ops manual verification"},"startsAt":"' + $NOW + '","endsAt":"' + $END + '"}]'
Invoke-WebRequest -Uri "http://127.0.0.1:9093/api/v2/alerts" -Method Post -ContentType "application/json" -Body $bodyRes
# 随后查看：docker logs --tail=20 ac14-webhook
```

收到 `resolved` 后清理测试接收容器（不残留容器、不占用宿主机端口）：

```bash
docker rm -f ac14-webhook
# 如原先 .env 配的是正式告警网关地址，恢复 .env 中的 ALERT_WEBHOOK_URL 后再次执行：
# make monitoring-render（Windows: make PYTHON=python monitoring-render）
# docker compose -f docker-compose.yml -f docker-compose.monitoring.yml up -d --force-recreate alertmanager
```

> **可选：连 Bearer 鉴权一起验收**：先在 `.env` 设置 `ALERT_WEBHOOK_BEARER_TOKEN=<你的随机token>`，然后在上面 `docker run` 参数里加 `-e EXPECT_TOKEN=<同一个随机token>`（两边值必须完全一致）重建 `ac14-webhook`，再执行 `make monitoring-render` + `up -d --force-recreate alertmanager`。收到投递时 `bearer_match=True` 即证明 `credentials_file` 中的 Bearer token 被正确附带且匹配；`bearer_match=False` 优先检查两侧 token 是否一致、改 `.env` 后是否漏了 `--force-recreate alertmanager`。

> 注意：方法 A 验证的是 Alertmanager→Webhook（含可选 Bearer 凭据）通路，告警直接注入 Alertmanager，不经过 Prometheus 规则求值，因此 `WoodpeckerManualWebhookTest` 不会出现在 Prometheus `/api/v1/alerts` 中。

#### 方法 B：验证完整“Prometheus 规则求值 → Alertmanager → Webhook”真实触发与恢复（用隔离 Compose 环境）

在具备 Docker 的隔离测试机上，使用**严格隔离的独立 Compose 项目名**（必须匹配 `^wp-r1-obs-[a-z0-9-]+$`，绝不用默认 `woodpecker` 项目名，绝不停生产 Redis/API）：

```bash
export COMPOSE_PROJECT_NAME="wp-r1-obs-manual-$(date +%s)"
# 根目录 .env 必须存在且含 POSTGRES_PASSWORD / JWT_SECRET / ENCRYPTION_KEY / GRAFANA_ADMIN_PASSWORD（见 §3.1）；
# 若 ALERT_WEBHOOK_URL 写在 .env 中，进程环境变量的 ALERT_WEBHOOK_URL 优先级更高（见 §3.1），两侧保持一致避免混淆。
export ALERT_WEBHOOK_URL="http://ac14-webhook:18099/webhook"   # 必须是容器内可达的地址！不要填容器视角的 127.0.0.1 宿主机接收器
```

- **让接收容器在该隔离项目网络可达**：隔离项目的 compose 网络名是 `${COMPOSE_PROJECT_NAME}_default`（以 `docker network inspect` 实际为准）。若复用方法 A 创建的 `ac14-webhook` 容器，先把它接入本隔离项目网络（不要停其它项目容器）：
  `docker network connect --alias ac14-webhook "${COMPOSE_PROJECT_NAME}_default" ac14-webhook`（或在启动监控栈后按方法 A 在本项目网络内新建接收容器）。若用团队内网已有 Webhook 网关，直接把 `ALERT_WEBHOOK_URL` 填为网关的容器可达 URL。
- 先构建当前源码镜像再启动（首次在项目内初始化 DB 也应使用当前源码镜像，避免旧迁移格式污染）：

  ```bash
  docker compose -f docker-compose.yml -f docker-compose.monitoring.yml build api
  make monitoring-up   # Windows: make PYTHON=python monitoring-up；若改了 .env 的 ALERT_WEBHOOK_URL 且 Alertmanager 已存在，补 up -d --force-recreate alertmanager
  ```

  如需先把该项目的 `METRICS_ALLOW_CIDRS` 配好（`.env` 写入 `METRICS_ALLOW_CIDRS` 后 `docker compose -f docker-compose.yml up -d api`），见 §3.3。
- 触发 `WoodpeckerAPITargetDown`（原样 `for: 1m`）：在隔离项目中停止**本项目自己的** API 容器（`docker compose -f docker-compose.yml -f docker-compose.monitoring.yml stop api`，绝不用 `woodpecker-api-1` 等其它项目容器名），让 Prometheus 抓取失败；约 `for:1m`（实测停止后约 118s、runbook 上限约 150s 内）收到 `alertname="WoodpeckerAPITargetDown"`、`severity="critical"` 的 firing POST；重新拉起本项目 API 容器（`docker compose -f docker-compose.yml -f docker-compose.monitoring.yml start api`）后 ≤120s（实测约 58s）收到对应 resolved POST。
- 触发 `WoodpeckerQueueMetricsStale`（原样 `for: 1m`）：在隔离项目中对本项目自己的 Redis 容器做临时暂停（`docker pause "$(docker compose -f docker-compose.yml -f docker-compose.monitoring.yml ps -q redis)"`，测试结束务必 `docker unpause` 同一容器恢复，禁止操作其它 project 容器），超过采集新鲜度阈值与 `for` 后收到 firing；恢复后收到 resolved。
- 测试全部结束后清理隔离项目与临时接收容器（只清理本测试 project 的资源）：

```bash
docker compose -f docker-compose.yml -f docker-compose.monitoring.yml -p "$COMPOSE_PROJECT_NAME" down -v --remove-orphans
docker rm -f ac14-webhook
unset COMPOSE_PROJECT_NAME
```

### 7.4 24 小时基线观察与阈值纪律

上线后前 24 小时重点观察：
- 启动初期 `woodpecker_queue_metrics_last_success_timestamp_seconds` 与 `woodpecker_ingest_metrics_last_success_timestamp_seconds` 初值为 `0`：首轮采集成功（分别约 15s / 30s）后即刷新；若进程启动后 Redis/DB 一直不可达，会按设计触发 `WoodpeckerQueueMetricsStale` / `WoodpeckerIngestMetricsStale`（这是预期保护行为，不是误报）。
- 低流量时段是否接近比例告警的样本量下限（20 次 LLM 调用、10 次 rerank、20 次问答终态、10 次 HTTP 请求）；试点初值（`0.2`、`0.5`、`0.02`）未经真实业务标定，若正常业务波动噪声大，把证据（Prometheus 截图/查询结果、时间段、业务特征）记入上线记录后只调整 `alerts.yml` 数值并同步补充 `alerts_test.yml` 边界值、重跑 `make monitoring-test`。

### 7.5 回滚方案（无数据库迁移负担）

#### 仅回滚监控与告警配置（常见）

不要只改文件后 `docker compose restart`（Alertmanager 若不再挂载对应文件或仍跑旧容器，会继续按内存中的旧配置发 Webhook！）。按顺序执行：

```bash
# 1. 切回上一版本已跟踪的监控配置（确认仓库工作区在目标回滚提交/发布 tag）
git checkout <上一版本提交或tag> -- \
  deploy/monitoring/alerts.yml \
  deploy/monitoring/prometheus.yml \
  deploy/monitoring/grafana/dashboards/woodpecker.json \
  docker-compose.monitoring.yml

# 2. 用上一版本的 compose 重建 prometheus / grafana
docker compose -f docker-compose.yml -f docker-compose.monitoring.yml up -d prometheus grafana

# 3. 显式停止并移除遗留的 Alertmanager 容器（关键步骤！否则旧 Alertmanager 进程仍按内存旧配置继续外发 Webhook）
docker compose -f docker-compose.yml -f docker-compose.monitoring.yml stop alertmanager
docker compose -f docker-compose.yml -f docker-compose.monitoring.yml rm -f alertmanager

# 4. 确认没有遗留 alertmanager 容器在运行
docker compose -f docker-compose.yml ps -a
```

- 如果该 compose project 中没有其它手工启动的未定义在 YAML 中的容器，也可以用 `up -d --remove-orphans prometheus grafana` 让 compose 移除孤儿 `alertmanager` 服务；存在不确定的手工容器时优先上面的精确 `stop` + `rm -f alertmanager`。
- 回滚后旧版本 `alerts.yml`（只引用旧 7 个指标族）搭配含新埋点的后端同样自洽工作；命名卷 `prometheus_data`、`grafana_data`、`alertmanager_data` 默认保留（若需彻底清理监控历史数据，确认无需保留后再单独删卷）。
- 本地 `.runtime/monitoring/`（`0600` 凭据）在回滚后若不再使用，可直接删除目录（`rm -rf .runtime`）清理本地凭据残留。

#### 回滚后端镜像

本增量无 SQL schema 变更、不改变检索与问答业务行为，直接按既有升级流程切回上一版本后端镜像（`api`/`worker` 同版本）即可。回滚后 `/api/v1/metrics` 不再暴露新增指标，**上一版本 `alerts.yml`（与旧后端配套的那套）继续正常工作**，形成自洽组合：PromQL 查询不存在的新指标只返回空向量，不会报语法错。

#### 指标采集导致 DB 压力异常的兜底

DB 摄取采集器固定 30s 周期与 ≤3s 单次查询超时，且不在请求热路径执行 SQL。若监控侧异常需快速止损，可先回滚监控抓取/规则（或 `make monitoring-down` 停掉监控三件套），不影响业务读写；若埋点本身引发性能异常，回滚 API 镜像到上一版本即可秒级退掉新埋点代码路径。
