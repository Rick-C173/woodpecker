# NB-4 测试与验收追溯矩阵（Qa 准备部分）

> 依据规格：`r2-feature-candidates-and-next-increment.md`（NB-4 推荐增量全文）§4.5（指标字典与归类优先级）、§4.6（告警与通知架构）、§4.7（AC-01～AC-14 Go/No-Go 门禁）、§4.8（角色分工与 PR 切分）。
> 仓库：`Rick-C173/woodpecker`；分支：`feat/obs-acceptance`（从 `origin/dev` 最新 tip `d32231306725970705a470867dd800164b4019d6` 切出）；PR 目标分支（base）：`dev`。
> 本文只写 QA 测试计划、追溯矩阵、可执行断言模型与验收准备工具的使用/阻塞说明；不替代业务代码验收执行，也不修改 Ops 后续提交的 `deploy/monitoring/alerts.yml` / `alerts_test.yml`（计划中，尚未在 `origin/dev` 创建）。
> AC-09 独立复核检查表见同目录 [nb-4-ac09-review-checklist.md](nb-4-ac09-review-checklist.md)。

---

## 0. 总结论（诚实质量结论，不以「准备完成」冒充「验收通过」）

**当前 NB-4 准出结论：`No-Go`。14 条 Go/No-Go AC 中，0 条达成全量验收通过，14 条全部处于阻塞状态。**

- 本交付（Qa 部分）已完成的**准备工作**：
  1. 本追溯矩阵（14 条 AC 的验证手段、前置条件、可执行断言、所需环境、证据文件、当前状态与阻塞项；AC-04 六终态与 §4.5 优先级已映射为经离线执行的参考分类器与增量断言函数）。
  2. `tests/obs/` 下 AC-10 第二层全链路验收工具（Python 3 标准库 Webhook 接收器、可控 OpenAI 模型桩、Compose override、`ingest_tasks` 夹具 SQL、一键执行与强制清理脚本、离线自测脚本）。
  3. AC-09 独立复核清单（[nb-4-ac09-review-checklist.md](nb-4-ac09-review-checklist.md)，11 条规则 × 3 类断言 + 5 组专项边界 + 参考参数 + 实测 promtool 陷阱 + 变异测试验证记录）。
- 上述工具在本沙箱的**已执行验证仅限于离线/无 Docker 部分**（自测 18/18 通过、清理护栏模拟 Docker CLI 验证、Web 接收器/模型桩真实本地 HTTP 自测、Promtool v2.55.1 对 §4.6 基准规则文件的离线验证、AC-04 参考模型穷举自测、基线部分 `go test` 实跑）。
- **没有执行**真实 Docker L2 全链路（AC-10 第二层）、真实 PG17/Redis 业务终态/检索集成（AC-03～AC-05、AC-07、AC-08 真链路）、11 条正式规则 `promtool test rules`（Ops `alerts_test.yml` 未交付）等硬门禁实测，因此**本文不宣称任何 AC 验收通过**。

---

## 1. 基线、远端与环境核验事实（2026-12-26 实测/查询）

### 1.1 Git 与远端交付现状

| 核验项 | 实测结果（基线 `origin/dev` = `d32231306725970705a470867dd800164b4019d6`） | 对 AC 的直接影响 |
|---|---|---|
| 远端分支与 PR | 分支 `feat/obs-acceptance` 切自 `origin/dev` tip `d322313`。GitHub API 查询所有 open PR 仅有 `#20`（`dev -> main`）、`#21`（`fix/backend-defect-scan-2026-12-26 -> dev`）。**无任何 NB-4 PR-1～PR-5 远端分支或 PR** | AC-02～AC-09、AC-10 第一层、AC-11、AC-12、AC-13、AC-14 均缺上游代码/配置交付物 |
| 监控规则文件 | `deploy/monitoring/alerts.yml` 为旧 5 条：`WoodpeckerIngestQueueBacklog`、`WoodpeckerIngestRetriesPiling`、`WoodpeckerLLMErrors`、`WoodpeckerHighLatency`、`WoodpeckerHTTP5xx`（`sha256=983ad4400ccc67cae9e259aebd593fd60ec5f5a2004214f12589ab879072040a`）。无 `deploy/monitoring/alerts_test.yml` | AC-09 无 11 条规则与 `alerts_test.yml` 可测；AC-10 规则表达式前置不满足 |
| 既有指标定义 | [internal/metrics/metrics.go](../../internal/metrics/metrics.go) 仅 7 个既有指标族；12 个新增指标族名全部不存在；`internal/service/chat_ask.go` 未 import/call `metrics`；`internal/worker/run.go` 无新鲜度时间戳 gauge | AC-03～AC-10、AC-13 的新指标断言全部缺被测对象 |
| 告警外发与渲染 | `deploy/monitoring/prometheus.yml` 只有 `rule_files`，无 `alerting`；`docker-compose.monitoring.yml` 无 `alertmanager` 服务，Prometheus/Grafana 端口写 `${PROMETHEUS_PORT:-9090}:9090`、`${GRAFANA_PORT:-3000}:3000`（无 `127.0.0.1` 前缀）；`scripts/deploy/` 下无 `render_alertmanager_config.py`；`Makefile` 的 `monitoring-up` 直接 `docker compose ... up -d prometheus grafana` 未先渲染 | AC-10、AC-11、AC-12 阻塞 |
| Grafana 看板与 provisioning | `deploy/monitoring/grafana/dashboards/woodpecker.json` 存在（现有 5 个面板，无 `$` 模板变量）；`provisioning/` 下仅有 `dashboards` 与 `datasources`，无 `alerting`（无双发 provisioning 红线当前满足，但需防后续 PR 引入） | AC-13 面板数 ≥12 不满足；AC-10 无双发检查脚本已就绪 |
| 文档与脚本 | 无 `docs/runbook/observability-and-alerts.md`（计划中，尚未创建）；无 `scripts/check_markdown_links.py`（R1 `R-02` 未合入）；`CHANGELOG.md`、`README.md` 未含 NB-4 条目 | AC-14 阻塞 |
| R1 前置依赖 | R1 `M4` 未准出（`docs/iteration/round-1-remaining-todos-closeout.md` 中 M4 窗口项仍 `Open`）；R1 `B-04` 二次越界方案 A/B 未签署合入；`tests/` 目录在 `origin/dev` **不存在**（AC-01 写的 `tests/apie2e` 未合入）；R1 `E-03` mock 故障注入不在 `origin/dev`（`internal/mockllm/mockllm.go` 与 `cmd/mock-llm/main.go` 仅固定回答与固定向量，无故障注入分支） | AC-01、AC-04（二次越界预期分支）、AC-05（故障注入桩选择）、AC-14 CI 前置 |
| CI 与分支保护 | `.github/workflows/ci.yml`（PR 全路径触发）现有 jobs：`workflow-lint`、`lint`、`backend`（含 `swag init` diff 门禁、SQLite `integration` 测试）、`postgres`（PG17 集成）、`race`（跑 `./internal/service ./internal/worker ./internal/middleware ./internal/mcpserver`，**未含 `./internal/metrics`**）、`web`。`.github/workflows/e2e.yml` 仅 job `smoke` 且 `paths` 过滤器不含 `docs/**`、`tests/**`。无 `api-e2e`、`postgres-rewrite` job 名（R1 `G-04`/`E-04` 8 必需检查未落地）。GitHub API 可读 rulesets 仅 `Block force pushes`、`protect-main`（无 `protect-dev`）；读取 `branches/dev/protection` 对本 PAT 返回 `403 Resource not accessible by personal access token` | AC-02 `race` 需显式补跑/扩 job；AC-14 CI 必需检查基线不满足 |

### 1.2 本沙箱工具链与环境核验

| 工具/环境 | 状态 | 实测输出/说明 |
|---|---|---|
| Docker CLI / daemon / `docker compose` | **缺失** | `docker: command not found`；`/var/run/docker.sock` 不存在。无法在本沙箱执行任何真实容器编排（AC-07、AC-10 L2、AC-11、AC-12） |
| `psql` / `postgres` / `redis-server` | **缺失** | 本机无 PostgreSQL/pgvector、无 Redis 8 运行环境 |
| Python 3 | 可用 | Python `3.13.5`；本工具链只用标准库，无第三方包依赖 |
| Go | 可用 | `go1.27.0 linux/amd64`（与 `go.mod` `go 1.27` 一致） |
| C 编译器 `gcc` | **缺失** | `go test -race -count=1 ./internal/metrics` 在本机编译失败：`cgo: C compiler "gcc" not found`（`-race` 需要 CGO+C 编译器） |
| `swag` CLI | 本机未预装 | CI `backend` job 使用 `go install github.com/swaggo/swag/cmd/swag@v1.16.6`（本 PR 未改任何 Go handler 注解，`docs/docs.go` 零 diff 由 git 直接核验） |
| `promtool` | 本机未预装；QA 临时下载官方二进制用于离线核对 | 下载 Prometheus 官方 release `v2.55.1`（linux/amd64）到 `/tmp/promtool-nb4`（**未写入仓库、不修改 `deploy/`**），`promtool --version` = `2.55.1`（revision `6d756911...`，go1.23.2）。用于核对 §4.6 基准 YAML 语法与 AC-09 参考测试块有效性 |
| 云服务器 `47.108.65.68` | **未连接、未使用** | 本沙箱无 `~/.ssh` 目录/SSH 密钥，也未获该主机凭据；列为后续可用测试环境候选，使用前需确认 SSH 权限、Docker Engine + Compose 版本与共享机隔离约束 |
| 推送凭据 | 已按要求仅环境变量注入 | 全程通过 `GIT_ASKPASS`（临时脚本读 `GH_TOKEN` 环境变量，用完即删）或 git `http.extraheader` 环境变量方式使用，未写入任何仓库文件、未 echo 明文 token、未改 ruleset、未 force push |

---

## 2. 状态定义与 14 条 AC 追溯总表

**状态取值约定**（禁止把「部分就绪/基线通过」写成「AC 通过」）：
- `阻塞（Dep+Env）`：同时存在上游交付物未合入与测试环境缺失双重阻塞。
- `阻塞（Dep）`：主要因上游代码/配置/文档未合入或不符合 §4.5–§4.7 契约而阻塞（工具本身已就绪）。
- `阻塞（Env）`：上游交付物已具备，但当前执行环境缺 Docker/Redis/PG/gcc 等。

所有行的当前总状态详见下表；**「证据文件」列中**：
- 已存在的仓库文件用可点击相对链接或行内代码路径给出；
- 计划中、尚未由上游 PR 创建的文件统一写成 `` `路径`（计划中，尚未创建） `` 形式，不作为可点击链接（对齐 AC-14 断链规则）。

| AC | 标题 / 对应工作包与 PR（§4.8） | 验证手段（核心命令与硬断言摘要） | 所需环境 | 证据文件 | 当前状态 | 阻塞项 |
|---|---|---|---|---|---|---|
| **AC-01** | 范围、契约与零迁移边界（全局门禁；WP-A～WP-D 所有 PR） | ① `git diff --name-only origin/dev...HEAD -- web/ migrations/ docs/docs.go` 为空，且补查 `internal/testdb/schema_sqlite.sql` 零改动（以 PR merge-base 等价核验）；② `swag@v1.16.6 init -g cmd/server/main.go -o docs --parseInternal` 后 `git diff --exit-code -- docs/docs.go` == 0；③ SSE 黑盒回归（正常引用/零命中/越界重试/断开中断）100% 通过，固定输入脚本合入前后 SSE 事件类型序列、落库正文与引用行完全一致（`delta`/`citations`/`error` JSON 不加字段、字节不变） | Git + Go 1.27 + `swag@v1.16.6`；SSE 对拍需真 PG17 + Redis 8 + 可控 LLM 桩（或 CI `api-e2e` 同级环境） | 已存在：[ci.yml](../../.github/workflows/ci.yml)（`backend` job 已有 swag diff 门禁）；计划中的上游测试：`tests/apie2e`（计划中，尚未在 `origin/dev` 创建）。本 QA PR 的 `git diff` 输出（本地离线已核验） | 阻塞（Dep+Env） | 本 QA PR 自身已验证仅改 `docs/testing/` 与 `tests/obs/`，对禁改路径零 diff；但 NB-4 业务 PR-1～PR-4 未合入，`tests/apie2e` 不存在，本机无 Docker/PG/Redis 跑 SSE 对拍 |
| **AC-02** | 既有 7 指标族兼容与跨轮隔离（WP-A；PR-1） | ① 抓 `/api/v1/metrics` 核对 7 个既有族名全存在、声明 label 键集合与合入前一致；② `go test -count=2 ./internal/metrics ./internal/service` exit 0；③ `go test -race -count=1 ./internal/metrics` exit 0；新增指标单测用独立 `Registry` 或前后增量断言，无 `t.Skip`、CI 无 retry | ① 需运行 server（真 PG17+Redis）；② Go 1.27；③ Go + CGO + C 编译器（`gcc`） | 计划中的上游测试文件（`internal/metrics/*_test.go`、`internal/service/*_test.go` 中的新增测试）；本机实测命令输出记录见 §2.2 AC-02 详卡 | 阻塞（Dep+Env） | 7 族基线 label 键已核对；基线 `go test -count=2` 实跑通过（`origin/dev` 无新指标）；`-race` 本机因无 `gcc` 构建失败；新指标隔离测试未交付、无运行环境抓 `/api/v1/metrics`；CI `race` job 未包含 `./internal/metrics` |
| **AC-03** | 阶段调用每次计一次与超时去重（WP-A；PR-1） | 可控 fake/stub provider + DB stub 读 `woodpecker_stage_calls_total` 前后差值：`llm_chat` 5 场景（两段流+`[DONE]`→`success`、建流 500→`error`、非空 delta 后错→`error`、首 token 前 deadline→`timeout`、中途手动取消→`cancelled`）各总和恰 +1、其余三 outcome +0；`llm_embed`/`llm_rerank` 正常/HTTP 500/条数或维度不符/网络超时各总和恰 +1；`query_rewrite` 缓存命中增量 0（HELP 注明不含缓存命中）、缓存未命中 `success`+1、单句 `Rewrite` 与多轮 `RewriteWithContext` 超时各使 `stage_calls_total{timeout}` **恰好 +1** 且 `stage_failures_total{reason="timeout"}` **也恰好 +1**；`search_hybrid` 非空与 0 行各 `success`+1、SQL 错 `error`+1 | Go 1.27（包内 fake/stub，可不依赖外部模型 Key）；若做黑盒 L2 子集需 Docker+PG17+Redis | 计划中：`internal/metrics/*_test.go` 或调用方包新增单测文件（尚未创建），CI `backend` / `race` 日志 | 阻塞（Dep） | `woodpecker_stage_calls_total` 未定义；`query_rewrite.go:202` 与 `:263` 双计超时缺陷尚未修复；PR-1 未合入。本机 Go 可跑但无被测代码 |
| **AC-04** | 问答六终态互斥、`code` 白名单与断连不漏记（WP-B；PR-3） | 真 PG17+Redis（或 CI `api-e2e` 同级）逐场景在独立测试用户/干净基线下读指标前后增量：每个场景 `qa_terminal_total` 全标签组合**总增量恰为 1**、目标 `(operation,outcome,code)` +1、其余 outcome +0、`qa_terminal_duration_seconds_count` 对应 `(operation,outcome)` +1；白名单、`OTHER` 注入、序列组合 ≤60、跨桶错配为 0、前置 422/403/404/429 增量 0；完整可执行模型与映射见本文 **§3** | 真 PG17（pgvector+pg_trgm）+ Redis 8 + 可控 LLM 故障注入（fake/stub 或黑盒 HTTP 桩）+ 运行中 server（`--mode=all` 或 `api`）；SQLite 不足以覆盖 PG 检索路径 | 计划中：PR-3 observer 单测与真 PG IT、SSE 对拍报告、`/api/v1/metrics` 前后抓取样本（尚未创建）；离线参考模型见本文 §3.5（已实跑） | 阻塞（Dep+Env） | PR-3 未实现（`chat_ask.go` 无埋点、无 observer）；R1 `B-04` 方案 A/B 未签署合入（二次越界预期分支依赖签署结果）；本机无 Docker/PG/Redis；`chat_ask.go` 现有 `zero_hit` 忽略 `persist` 返回值、二次越界第 2 次仍走 `done` 等代码风险见 `OBS-RISK-09` |
| **AC-05** | 检索四结果与 rerank 三态正交准确（WP-B；PR-2） | 真实阈值参数 + 可控 rerank fake/HTTP 桩：按 `source` **分轮**验证（`search_page` `/kbs/:kb/search` 一轮、`chat` 问答入口一轮）：四桶 `nonzero`、`zero_raw_candidates`、`zero_after_rerank_filter`（原始候选 >0 但 `min_relevance` 调高截空）、`error` 各执行 3 次 → 该 `source` 下四个 `(source,result)` 各 **+3**、该 `source` 四桶总增量 **+12**，另一 `source` 增量 0、四桶无交叉漏计；rerank 三态 `applied`（且顺序真改变）、`unconfigured`（`Reranked=false`）、`failed`（HTTP 500/超时回退 RRF 且 `Reranked=false`）各 +3；resolver 返回 DB 系统异常（非未配置业务码）单测计 `failed` 不计 `unconfigured`；`unconfigured` 不进 `WoodpeckerRerankDegraded` 分子分母 | 真 PG17（`HybridSearch` 在 PG 与 SQLite 走不同 SQL 实现，不能只用 SQLite）+ 可控 embed/rerank stub 或 PR-2 fake | 计划中：PR-2 `rerank_step_total`/`retrieval_requests_total` 单测与真 PG IT 文件、测试增量 JSON（尚未创建） | 阻塞（Dep+Env） | PR-2 未合入（两指标未定义）；需真 PG17/pgvector/pg_trgm 与本机缺失的 Docker/DB 环境；故障注入需 fake/桩补齐（不绑死 E-03 模型名后缀） |
| **AC-06** | 标签基数预算与零敏感信息泄露（WP-A～D 联合；PR-5 快门禁） | 跑完 AC-03～05 全场景 + 全枚举组合覆盖（见 `OBS-RISK-07`）+ 长中文特殊字符查询 + 哨兵 `sk-r1-obs-sentinel-<uuid>` 查询，同一哨兵再作 `ALERT_WEBHOOK_BEARER_TOKEN` 与模型 API Key：① Go `expfmt` 解析器或真实 Prometheus 抓取（`up==1` 且 target `lastError==""`）确认 exposition 合法；② 新增指标全部序列（含 `_bucket`/`_count`/`_sum`）**< 400**；③ label 键集合 ⊆ `{stage,outcome,result,code,operation,window}`，值全在枚举内、无原文/用户名/哨兵；④ `git grep` 跟踪文件、stdout/stderr、Prometheus/Grafana/Alertmanager 容器日志、测试 HTML/JSON artifact 中哨兵出现次数 **= 0** | AC-03～05 运行环境 + Docker 监控栈（Prometheus、Alertmanager、Grafana）+ Git | 计划中：AC-06 标签解析/基数测试文件、序列数与 label 值清单 JSON、哨兵 grep 审计日志（尚未创建） | 阻塞（Dep+Env） | 新指标未实现、无运行环境/监控栈；需先按全枚举组合测试避免抽样低估序列数（见 `OBS-RISK-07`）；注意 `window` 是 §4.5 表声明的合法键，勿漏进白名单导致误报 |
| **AC-07** | 单进程与拆分多副本拓扑抓取且不重复（WP-C；PR-4，配合 PR-5 Prometheus 抓取） | 隔离 Docker L2 两套独立拓扑（独立 project 名 `wp-r1-obs-*`、独立 `_test` DB 与独立 Redis）：拓扑 A `--mode=all` 单容器（`WORKER_REPLICAS=0`/不启动独立 worker 容器）；拓扑 B `1 × --mode=api` + `2 × --mode=worker`（`WORKER_ID` 空取 hostname、`WORKER_REPLICAS=2`）。断言：① Worker `HostConfig.PortBindings` 与发布端口为空；② `/api/v1/targets` `woodpecker` job `up`，`woodpecker_asynq_queue_tasks` 五个 `state`（`pending/active/scheduled/retry/archived`，注意还有 `queue` 标签键）与 asynq inspector 真值误差 0，`workers_online` 拓扑 B 在心跳注册完成后 =2（拓扑 A 按实际注册数）；③ 写入 `tests/obs/fixtures_ingest_tasks.sql` `scenario=ac07` 夹具，≤2 采集周期后 `finished_tasks_window` success=5/failed=4（同时与 DB `COUNT` 真值核对）、`stale_running_tasks` == 满足条件 DB 行数（夹具为 1，同时满足 `>=1`）、`backlog_age_seconds` 在 1200±90s 误差窗内；④ 拓扑 B gauge 与 inspector 直读一致不乘 2；两个 API 副本**按 `instance` 分别比较**窗口 gauge 相等（不用 PromQL `sum` 当单副本值） | Docker Engine + Compose ≥2.24.4、PG17+pgvector、Redis 8、Prometheus（与 compose 同镜像） | 本 PR 已交付可复用夹具 [fixtures_ingest_tasks.sql](../../tests/obs/fixtures_ingest_tasks.sql)（`scenario=ac07`）与 [compose.obs.yml](../../tests/obs/compose.obs.yml)；计划中：AC-07 集成测试脚本与 inspector/DB/metric 三方对拍 JSON（尚未创建） | 阻塞（Dep+Env） | PR-4 采集器未实现；本机无 Docker/PG/Redis；夹具须防僵尸清扫器漂移（见 `OBS-RISK-02`）并注意 status 整数值（`OBS-RISK-01`）与多副本 `sum` 口径（`OBS-RISK-04`） |
| **AC-08** | 采集器故障新鲜度与故障恢复（WP-C；PR-4） | ① 队列：单测注入 inspector 读失败或 L2 受控阻断隔离 Redis → 失败期 `queue_metrics_last_success_timestamp_seconds` 与失败前最后一次值**严格相等**、队列 gauges 不伪造成 0、原始 `alerts.yml` 的 `WoodpeckerQueueMetricsStale` 超阈值+`for` 后 firing（AC-10 真链路验证）、恢复后下一次成功采集（≤15s+周期余量）刷新到当前时间附近且表达式转非激活；② DB：注入 DB 查询失败使 `ingest_metrics_last_success_timestamp_seconds` 停滞、`WoodpeckerIngestMetricsStale` 触发、DB 恢复后自动恢复 | 单测 fake inspector/DB（Go）；真链路需 Docker+隔离 Redis+PG17+Prometheus+Alertmanager+Webhook | 工具已就绪（本 PR）：AC-10 L2 编排器内 Rule B 与 `postgres-b` 暂停/恢复检查（见 [run_ac10_l2.py](../../tests/obs/run_ac10_l2.py)）；计划中：PR-4 单测与 AC-08 真链路报告 | 阻塞（Dep+Env） | PR-4 新鲜度指标未实现、本机无 Docker；**规格 AC-08 写的 100s DB 故障 < `90s+2m(for)` 最小触发时长**，Redis 120s 也在 `60s+1m` 临界边缘，测试注入时长须调整（`OBS-RISK-03`） |
| **AC-09** | 11 条告警规则的 `promtool` 正反边界单元测试（WP-D；PR-5，QA 主写/复核） | 用与监控 compose 相同 tag/digest 的 Prometheus 镜像运行 `promtool`：`docker run --rm --entrypoint promtool -v "$PWD/deploy/monitoring:/mnt:ro" prom/prometheus:v2.55.1 check rules /mnt/alerts.yml` 与 `... test rules /mnt/alerts_test.yml`（若测试文件在别处，按实际路径修正挂载与 `rule_files`）；11 条每条 ≥3 测试块或断言点（阈值内/等阈值在 `for` 后仍不 firing、越界但持续 <`for` 不 firing、越界且 ≥`for` 时 firing 且 `alertname` 正确、`severity` 与 §4.6 一致、`summary`/`description` 非空）+ 5 组专项边界全过；exit 0；CI 无 `continue-on-error`、无自动重跑。**另强制检查 stdout/stderr 无 `no file match pattern`** | 任意能跑 Docker 的环境（`docker run` 单容器即可，不需起整套栈；或本机直接 `promtool` v2.55.1 二进制） | 计划中的 Ops 交付：`deploy/monitoring/alerts.yml`、`deploy/monitoring/alerts_test.yml`（尚未创建/未更新）；本 PR 已交付独立复核清单 [nb-4-ac09-review-checklist.md](nb-4-ac09-review-checklist.md)（含经 promtool v2.55.1 实跑与变异验证的参考参数） | 阻塞（Dep） | `alerts.yml` 当前仍是旧 5 条、`alerts_test.yml` 尚未创建；CI 中尚无 `promtool test rules` 步骤。QA 已对 §4.6 基准 YAML 用真实 promtool v2.55.1 完成基准自检（语法 11 条通过、60 个参考块全过、57 个变异 100% 检出），**该基准自检不代表 Ops 提交文件已通过验收** |
| **AC-10** | 真实 Prometheus、Alertmanager 与 Webhook 全链路（分两层；第二层 Qa 主写脚本、Ops 配合） | **第一层（PR CI，≤5 分钟）**：AC-09 promtool + 渲染脚本离线单测 + AC-06 标签解析测试 + GitHub `services` PG17(pgvector)+Redis 起编译 server（`--mode=api` 与 `--mode=worker`）跑核心 scrape 断言（AC-03～05 子集）。**第二层（合入/发版前隔离 Docker L2）**：正式 `alerts.yml` 一字不改只读挂载（sha256 前后比对），测试 `prometheus.yml` 缩短 `scrape_interval/evaluation_interval` 到 5s、测试 AM 配置 `group_wait=5s`、`group_interval=10s`；Python 标准库接收器记录时间戳、Header 校验与 JSON 不回显 token；代表规则 A `APITargetDown` firing ≤150s / resolved ≤120s；代表规则 B `QueueMetricsStale` firing ≤150s / resolved ≤120s；其余 9 条并行造数（原始 `for`，最长 15m，并行墙钟 ≤20m）在 Prom `/api/v1/alerts` 全 firing、AM `/api/v2/alerts` active，关键业务 5 条收到 firing 且报告记录 firing 时间与端到端延迟，恢复后关键 5 条收到 resolved；无双发/去重；失败归档脱敏保留 14 天；结束强制清理测试 project 资源 | **第一层**：GitHub Actions `services`（PG17+pgvector、Redis）+ Go 构建。**第二层**：Docker Engine + Compose ≥2.24.4、PG17+pgvector（`pgvector/pgvector:pg17`）、Redis 8（工具默认 `redis:8-alpine`）、Prometheus（`prom/prometheus:v2.55.1`）、Alertmanager（`prom/alertmanager:v0.27.0`）、Grafana（`grafana/grafana:11.3.0`）、Python 3 标准库；NB-4 PR-1～PR-5 已合入目标分支 | **已交付工具**（[tests/obs/run_ac10_l2.sh](../../tests/obs/run_ac10_l2.sh)、[tests/obs/run_ac10_l2.py](../../tests/obs/run_ac10_l2.py)、[tests/obs/webhook_receiver.py](../../tests/obs/webhook_receiver.py)、[tests/obs/compose.obs.yml](../../tests/obs/compose.obs.yml) 等）；**计划生成的证据目录**：`tests/obs/artifacts/<project>-<UTC时间戳>/`（`summary.json`、`report.md`、`webhook_records.json/.jsonl`、`prometheus_alerts.json`、`alertmanager_alerts.json`、`alertmanager_status.json`、容器脱敏日志、`audit_log.jsonl`；已被 [tests/obs/.gitignore](../../tests/obs/.gitignore) 忽略，保留 14 天）。第一层 CI job 尚未配置 | 阻塞（Dep+Env） | 第一层：CI 无对应 job、PR-1～PR-5 未合入。第二层：本机无 Docker（预检实测 exit 2 BLOCKED，明确列出缺 9 条新规则、12 个新指标族与 docker CLI）；PR-1～PR-5 未合入；云服务器 `47.108.65.68` 未获凭据/未验证 Docker 环境。工具自身离线自测通过不等于链路验收通过 |
| **AC-11** | 渲染脚本、凭据权限与防泄密验收（WP-D；PR-5） | 在隔离克隆目录/独立测试 project（**禁止在跑着正式 `woodpecker` 栈的目录直接跑默认 project**）执行：① 干净 shell `env -u ALERT_WEBHOOK_URL -u ALERT_WEBHOOK_DISABLED make monitoring-up`（或底层渲染命令）非零退出、中文提示含两个解决方向，Alertmanager 容器**未被创建/启动**（无半成品栈）；② `ALERT_WEBHOOK_DISABLED=1` 时成功且 stdout 含固定警示「未配置外部告警通知」、AM 配置不引用空 URL webhook；③ 合法 URL + `ALERT_WEBHOOK_BEARER_TOKEN="obs-sentinel-<UUID>+/=:-"`（含 `+/=: -` 特殊字符）渲染后：`stat -c '%a'` 检查 `.runtime/monitoring` == `700`、生成 YAML 与 token 文件 == `600`，`git check-ignore -q` 退出码 0；YAML 解析合法且 AM 容器启动日志无解析错误；`/api/v2/status` 响应不含完整哨兵 token，接收器 `Authorization` Header 与实际 Bearer token **精确匹配**（可直接用本工具 [webhook_receiver.py](../../tests/obs/webhook_receiver.py) 的 `bearer_token_matches_expected` 布尔校验）；`git grep`、stdout/stderr、容器日志哨兵均为 0；结束清除 `.runtime/` 测试生成物与临时环境变量 | Docker Engine + Compose、Alertmanager 镜像、Python 3（含 YAML 解析能力：Go `gopkg.in/yaml.v3` 或容器内解析） | 计划中：`scripts/deploy/render_alertmanager_config.py`（尚未创建）及其单元测试文件（尚未创建）、`.runtime/monitoring/`（运行时生成，不入 Git，根 `.gitignore` 待加 `/.runtime/`）；AC-11 验收日志与脱敏检查报告 | 阻塞（Dep+Env） | 渲染脚本、`/.runtime/` gitignore、Makefile 先渲染逻辑、Alertmanager 服务均未合入；本机无 Docker |
| **AC-12** | 监控端口默认回环绑定与既有指标访问安全（WP-D；PR-5） | 为同时满足「不传 `*_BIND`」与「绝不操作默认 `woodpecker` project」，在隔离克隆目录并设 `COMPOSE_PROJECT_NAME=wp-r1-obs-ac12<suffix>` 启动默认 compose 栈：① 不显式设 `*_BIND`，`docker port` 检查 Prometheus/Grafana/Alertmanager 绑定 IP **全部 `127.0.0.1`**；② 从宿主机非回环内网 IP（`hostname -I`）或同机另一容器经宿主网关 IP 连 9090/3000/9093 **连接失败/拒绝**，而 `127.0.0.1` 与 `ssh -L` 本地转发正常；③ 隔离测试网络中临时 `PROMETHEUS_BIND=0.0.0.0` 重建 Prometheus 验证绑定变为 `0.0.0.0`，测完**立即恢复默认并清理**；④ `METRICS_ALLOW_CIDRS` 配精确最小网段（只放行 Prometheus 内网来源），Prom 抓取持续成功、非白名单来源请求 `/api/v1/metrics` 403/拒绝、启用仓库 nginx 模板时经 nginx 仍 404；⑤ `GRAFANA_ADMIN_PASSWORD` 未设置时 `docker compose config` 校验失败；为 `CHANGE_ME...` 时按启动前检查拒绝（若 PR 仅实现 Compose 非空检查，按规格允许分支**明确记录走了该分支**并用强随机密码验收，不得宣称占位拒绝已实现） | 独立测试机/隔离克隆目录 + Docker Engine + Compose + 多网卡/非回环内网地址（`hostname -I`）+ nginx 模板（第④项 nginx 部分） | 计划中：更新后的 `docker-compose.monitoring.yml`（当前未改）、AC-12 网络连通性/绑定/403/404 实测记录（尚未创建） | 阻塞（Dep+Env） | 当前 `docker-compose.monitoring.yml` 端口仍为 `${PROMETHEUS_PORT:-9090}:9090` 等全网卡默认绑定、无 Alertmanager 端口映射；本机无 Docker；共享机直接改 `0.0.0.0` 测试有暴露风险，须在受控隔离网段短暂执行并立即恢复 |
| **AC-13** | Grafana 看板 JSON 与所有 PromQL 实查可用（WP-D；PR-5） | ① Python `json.load` 解析 `deploy/monitoring/grafana/dashboards/woodpecker.json` 成功；递归统计（含 row 内嵌 `panels`）面板数 **≥12** 且含 §4.6 要求的 7 类新增视图；② 在 AC-10 已跑过业务场景的同一真实 Prometheus 上，提取全部非空 `"expr"`（含 row 内嵌；若含 Grafana 变量占位符 `$var`/`${var}`，按看板模板默认值实例化并在报告记录替换映射），逐个 HTTP GET Prometheus `/api/v1/query?query=<urlencoded>` 断言 **HTTP 200 且 `status=="success"`**（注意硬断言只要求语法/函数/标签可执行，零流量空向量不等于失败；另断言指标名存在防拼错）；用正则 `woodpecker_[a-z_]+` 提取指标名，核对在 `/api/v1/metrics` 抓取指标族中存在（histogram 的 `_bucket`/`_count`/`_sum` 后缀映射回族名核对）；③ Grafana 启动加载 provisioning 后 `/api/health` 200；按 uid 或标题查 `/api/dashboards/uid/<uid>` 200 且 `panels` 非空；数据源 `prometheus` 健康可用（经 Grafana 数据源代理查询 `up` 返回 200/`status="success"`） | Docker 监控栈（Prometheus+Grafana）+ 已跑过业务的 API（或 AC-10 同环境） | 已存在：[woodpecker.json](../../deploy/monitoring/grafana/dashboards/woodpecker.json)（当前 5 面板旧版）；计划中：扩充后的 `woodpecker.json` 与 AC-13 PromQL 实查结果 JSON（查询列表、HTTP status、`status` 字段、指标族核对表） | 阻塞（Dep+Env） | 当前看板仍 5 面板，缺 §4.6 的 ≥7 个新面板；本机无 Docker 起真实 Prometheus/Grafana；需 AC-10 同环境已产生业务指标 |
| **AC-14** | 文档、CHANGELOG 与陌生环境照手册复跑（WP-D；PR-5 + 独立 QA/Ops） | ① 文档齐全且一致：`docs/runbook/observability-and-alerts.md`（计划中，尚未创建）含规格列出的 7 类内容（单引擎架构图、完整指标字典含窗口 gauge 禁 `rate()`/`stage_calls` 不含缓存命中/终态分母不含建流前 429/422、11 条告警含义/排查/PromQL/阈值位置、Webhook 格式与群机器人适配说明、显式禁用外发方式、回环下 SSH 隧道命令、被替换旧告警 `WoodpeckerLLMErrors`/`WoodpeckerIngestRetriesPiling` 对照表）；更新 `README.md`（监控启动前置、Prom 白名单配合、`/metrics` 类别、已知限制三条口径）；更新 `CHANGELOG.md`（新指标/告警、AM 配置要求、默认绑定 `0.0.0.0`→`127.0.0.1` 标 **BREAKING**、两条旧告警替代、`query_rewrite` 多轮超时双计去重写明）；若 `scripts/check_markdown_links.py` 合入则 CI 通过且不扩大排除规则，文档相对链接全部真实存在（明确标注「计划中/尚未创建」的代码格式路径除外），新增注释不新增断链；② **陌生复跑**：由未参与本增量编码的 QA/Ops 在干净目录与独立测试环境**只看** runbook 与 README 链接完成配置接收端→启动监控栈→看板有数、手动触发测试告警收到 firing 与恢复后 resolved，记录全流程耗时与每处歧义/卡壳，阻塞性文档错误修复后复测为 0；③ 合入门禁：PR 目标分支 CI 必需检查全绿（若 R1 `G-04`/`E-04` 生效含全部 8 个必需检查含 `api-e2e`/`postgres-rewrite`，且非 rerun 洗绿），非作者审核按 ruleset | ① 静态仓库/CI；② 干净独立环境（Docker+PG+Redis+AM+Prom+Grafana+Webhook 接收端）；③ GitHub CI 与 ruleset 权限 | 计划中：`docs/runbook/observability-and-alerts.md`、更新后的 [README.md](../../README.md) 与 [CHANGELOG.md](../../CHANGELOG.md)、陌生复跑记录报告（均未创建/未更新）。当前仓库无 `scripts/check_markdown_links.py` | 阻塞（Dep） | runbook/README/CHANGELOG 尚未更新；无符合资格的「未参与编码人员」在独立环境完成照手册复跑；R1 `G-04`/`E-04` 8 必需检查尚未在 CI 落地（当前 `ci.yml` 6 个 job 名 + `e2e.yml` `smoke`），ruleset 无 `protect-dev` |

---

### 2.1 既有 7 个指标族的基线 label 键（供 AC-02 对拍）

以下来自当前 [internal/metrics/metrics.go](../../internal/metrics/metrics.go) 源码，是 AC-02「label 键集合与合入前一致」的基线真值：

| 既有指标族名 | 类型 | 代码声明 label 键集合 | 备注（抓取解析注意事项） |
|---|---|---|---|
| `woodpecker_http_requests_total` | Counter | `{method, route, status}` | `status` 是字符串数字（如 `"200"`） |
| `woodpecker_http_request_duration_seconds` | Histogram | `{method, route}` | Histogram 的 `_bucket` 样本会多一个 `le` label；比对“声明 label 键集合”时应核对非 `_bucket` 主序列或排除 `le` |
| `woodpecker_http_in_flight` | Gauge | `{}`（无业务 label） | — |
| `woodpecker_stage_duration_seconds` | Histogram | `{stage}` | 同上注意 `_bucket` 的 `le` |
| `woodpecker_stage_failures_total` | Counter | `{stage, reason}` | 新代码虽推荐改用 `stage_calls_total`/`rerank_step_total`，本族名称与 label 键仍须保留；`search_rerank` 的 `reason="failed"` 在旧族暂保留（CHANGELOG 需说明） |
| `woodpecker_llm_first_token_seconds` | Histogram | `{}`（无业务 label） | `_bucket` 含 `le` |
| `woodpecker_asynq_queue_tasks` | GaugeVec | `{queue, state}` | 当前 `RunQueueMetrics` 仅写 `queue="default"` 与 5 个 `state`：`pending`、`active`、`scheduled`、`retry`、`archived`（[run.go](../../internal/worker/run.go) `RunQueueMetrics`）。**不能只核对 `state` 而漏掉 `queue` 键** |

**抓取解析防误判提示**：Prometheus 抓取的 `/api/v1/metrics` 原始文本不含 `job`/`instance` 标签（那些是 Prometheus 抓取时附加的 target label，只有查 Prometheus HTTP API `/api/v1/query` 才会带上 `job`、`instance`、`service`）。若用 Prometheus `/api/v1/query` 核对 label 键集合，必须先剔除 `job`、`instance`、`service` 与（histogram `_bucket` 的）`le`，再与上表对比，否则会误判 label 键漂移。

### 2.2 AC-02 在本沙箱的真实执行记录（仅限基线部分）

在 `origin/dev`（`d322313`）代码、本沙箱 Go 1.27 下实际执行（无 Docker）：

```text
$ go test -count=2 ./internal/metrics ./internal/service
ok  	woodpecker/internal/metrics	0.026s
ok  	woodpecker/internal/service	23.263s
退出码 = 0

$ go test -race -count=1 ./internal/metrics   # 本沙箱 CGO 需 gcc，未装 gcc
# runtime/cgo
cgo: C compiler "gcc" not found: exec: "gcc": executable file not found in $PATH
FAIL	woodpecker/internal/metrics [build failed]
FAIL
退出码 = 1（构建环境失败，不是断言失败，也绝不是通过）
```

结论：基线 `origin/dev` 的 `-count=2` 可跑通，但 AC-02 门禁要求的是**合入 NB-4 新指标后**的全量 `-count=2` 与 `./internal/metrics` 的 `-race` 均绿 + 7 族 scrape label 对拍，因此 AC-02 仍为阻塞未通过。后续在有 `gcc` 的环境（如 CI `ubuntu-latest` 或安装 gcc 的测试机）需显式执行：

```bash
go test -count=2 ./internal/metrics ./internal/service
go test -race -count=1 ./internal/metrics
# 若将 PR-1 测试并入 CI race job，应把 ./internal/metrics 加入现有 .github/workflows/ci.yml 的 race job 包列表（当前未包含）
```

---

## 3. AC-04 六终态与 §4.5 归类优先级 → 可执行断言映射

### 3.1 观察点与埋点的强制前置约束（不满足则以下断言必然不可靠）

依据 §4.5「实现位置的安全约束」与对 [chat_ask.go](../../internal/service/chat_ask.go) 现状的代码核对：

1. **埋点位置**：禁止挂在 HTTP handler 消费 `events` channel 的位置（`chat_ask.go` channel 缓冲为 16，断连后 `emit` 在 `ch <- e` 与 `<-ctx.Done()` 间随机选择；`writeSSE` 收到第一个 `done`/`error` 或 `ctx.Done()` 即退出）。必须挂在 `ChatService` 内部 `askCore`（以及 `regenerate`/`continue` 对应执行核心）的**终态决策与 `persist` 结果单一出口观察点**，保证每次进入生成执行恰好调用一次 `ObserveTerminal`。
2. **`persist` 结果必须显式回传观察点**：当前 `askCore` 内闭包 `persist(...) int64` 用 `0` 同时表示 `gerr != nil` 和 `!applied`（代际拒绝），而正常路径与零命中路径（`persist(noRetrievalAnswer, ...)` 后直接 `return`）存在忽略返回值的调用。PR-3 观察点必须能区分：
   - 是否真正落库成功（insert 分支 `gerr == nil`；replace/续写分支 `applied == true && gerr == nil`）；
   - 失败原因是 `persist_error`（DB `gerr != nil`）还是 `fencing_rejected`（`applied == false` 被代际守卫拒绝）；
   - `interrupted` 实际落库值与是否走了 `notifyDone`（`done` 通知）路径。
3. **SSE 帧 `code` 与指标 label `code` 解耦**：SSE `error` 帧上的 `code` 按既有契约原样发出（`LLM_001`、`LLM_002`、`INTERNAL`、`retrievalErrorCode(serr)` 透传的 `ServiceError.Code` 等），AC-01 要求 SSE JSON 字节不变；但 `qa_terminal_total` 的 `code` label **必须过白名单映射器**（§4.5 允许值之外一律 `OTHER`），绝不直接透传 `se.Code`（`retrievalErrorCode`/`codeOfModel` 会透传任意 `ServiceError.Code`），更绝不放 `err.Error()`。
4. **分母边界（前置拒绝不混入）**：前置参数校验 422、权限 403/404、进入生成前的 HTTP 429 发生在 `ChatService` 生成执行之前，由 `http_requests_total` 统计，`qa_terminal_total` 与 `qa_terminal_duration_seconds` **增量必须为 0**。测试需专门构造三类前置拒绝请求断言增量 0（并注意这些请求仍会增加 `http_requests_total`）。
5. **`operation` 标签三值覆盖**：枚举为 `ask`、`regenerate`、`continue`。AC-04 场景列表主要描述提问路径，验收时除 `ask` 全量场景外，必须对 `regenerate` 与 `continue` 各抽样验证终态归类与 `operation` 标签值正确（例如 `regenerate` 代际抢占/拒绝、`continue` 正常落库与续写空流/中断），防止埋点把所有入口硬编码成 `ask`。

### 3.2 §4.5 优先级 1→6 逐条映射表（先匹配先得）

观察输入字段（全部在 service 内部终态观察点采集）：

- `entered_generation: bool`（False 时根本不调用计数）
- `operation: "ask" | "regenerate" | "continue"`
- `zero_hit_branch: bool`（进入 `len(hits)==0` 固定文案 `noRetrievalAnswer` 分支）
- `persist_ok: bool`（本次终态落库是否成功；insert `gerr==nil`，replace/续写 `applied==true && gerr==nil`）
- `done_notified: bool`（走了正常完成 `notifyDone=true` 路径）
- `interrupted: bool`（落库 `interrupted` 标记）
- `valid_citations: int`（有效引用条数；方案 B 清洗后取清洗落库的有效引用）
- `partial_committed: bool`（非空 partial 成功提交且 `applied=true`）
- `primary_failure_kind: str`（首个导致终态退出的主因：`ctx_canceled` / `ctx_deadline` / `upstream_error` / `empty_stream` / `model_config` / `retrieval_error` / `citation_rejected` / `persist_failed` / `fencing_rejected` / `none`）
- `raw_code: str`（分支原始错误码，仅作映射输入，绝不直接当 label）
- `citation_rejected: bool`（方案 A 二次越界拒绝坏答案标志；此时 `persist_ok` 应为 False）

| 优先级 | `outcome` | §4.5 判定条件 → 可执行布尔表达式（严格先匹配先得） | 允许的 `code` 值与本模型映射规则 | 对应 AC-04 场景 / 构造方式 | 必加增量断言（除通用单终态断言外） |
|---|---|---|---|---|---|
| 0（前置门禁） | 不计数（返回 `None`） | `not entered_generation` | 不产生任何 `qa_terminal_total` 或 `duration` 序列 | 空 `content`（422）、非成员访问他人会话（404/403）、触发用户级 10 req/min 限流（第 11 次 HTTP 429） | `qa_terminal_total` 所有序列总增量 == **0**，`duration_seconds_count` 总增量 == **0**；`http_requests_total` 对应状态码增量正常增加 |
| **1** | `zero_hit` | `zero_hit_branch and not citation_rejected and persist_ok`（默认按 §4.5 字面：固定回复成功持久化；断连 `interrupted` 参数化见 §3.4） | 固定 `ZERO_HIT`（唯一合法配对 `("zero_hit","ZERO_HIT")`） | 空知识库或超严 `min_similarity` 使检索 0 命中；固定文案落库并发 `done` | `zero_hit` +1；`llm_chat` 的 `stage_calls_total` **增量 == 0**（本请求不调上游 chat 模型）；`duration` 同步 +1；若固定文案落库失败（`persist_ok=False`）则不得归 `zero_hit`（落入 6 `failed`） |
| **2** | `grounded_done` | `not zero_branch and persist_ok and done_notified and not interrupted and not citation_rejected and valid_citations >= 1` | 固定 `OK`（唯一合法配对 `("grounded_done","OK")`） | 模型输出含有效 `[1]` 且引用存在，`done` 落库（`interrupted=false`） | 目标组合 +1，其余 outcome 增量 0；落库正文 `[1]` 与引用行存在 |
| **3** | `uncited_done` | `not zero_branch and persist_ok and done_notified and not interrupted and not citation_rejected and valid_citations == 0` | 固定 `NO_CITATION`（唯一合法配对 `("uncited_done","NO_CITATION")`） | 检索有命中，模型只输出不带 `[n]` 的普通文本（或自述依据不足文本）正常 `done` | `uncited_done{code="NO_CITATION"}` +1；不得因「发了 done 帧」误记 `grounded_done`（无引用 done 桶正是用来抓该盲区） |
| **4** | `partial` | 未满足 1–3，且 `partial_committed == True`（非空 partial 已提交 `applied=true`） | `primary_failure_kind=="ctx_canceled"` → `CLIENT_CANCEL`；`ctx_deadline` → `TIMEOUT`；其余上游错误默认 `LLM_001`（若 `raw_code` 在 `partial` 白名单内则取白名单值；非 `ctx_canceled` 不标 `CLIENT_CANCEL`） | 已输出非空 delta 后：① 注入 `midstream-error` → `partial/LLM_001`；② 客户端收到非空 delta 后主动 close socket → `partial/CLIENT_CANCEL`（服务端 `WithoutCancel` 完成 partial 写库后计） | 即使同时满足 ctx 取消（看似符合优先级 5）也因**优先级 4 高于 5**归 `partial`；服务端落库消息 `interrupted=true`、正文为已输出非空残段；`duration` 终点覆盖 `WithoutCancel` 写库完成时刻（§3.6 断言） |
| **5** | `cancelled` | 未满足 1–4，且 `primary_failure_kind == "ctx_canceled"`（主因为客户端请求 `context.Canceled`，无覆盖性的 DB 保存错误） | 固定 `CLIENT_CANCEL`（唯一合法配对 `("cancelled","CLIENT_CANCEL")`） | **首 token 前**客户端主动取消且没有任何 partial 落库；即使 socket 已关闭、服务端无人读取 channel 也不漏计 | `cancelled{code="CLIENT_CANCEL"}` +1；新提问无新增空占位 assistant 消息（重生成保留原答案）；`duration` 在服务端收尾完成后记录 +1。注意区分 `ctx_deadline`（首 token 前超时无 partial 应归优先级 6 `failed/TIMEOUT`，**不是** `cancelled`） |
| **6** | `failed` | 其余全部进入生成后未成功分支（优先级 1–5 均未命中） | 若 `primary_failure_kind=="ctx_deadline"` 或 `raw_code=="TIMEOUT"` → `TIMEOUT`；否则 `raw_code` 在 `{LLM_001, LLM_002, MODEL_001, RETRIEVAL_001, INTERNAL}` ∪ `B04_CITATION_CODES` 内取原值；**其余一律 `OTHER`** | ① 首 token 前 chat 建流 500 → `failed/LLM_001`；② 检索 SQL 注入失败 → `failed/RETRIEVAL_001`；③ 空流（仅 finish+`[DONE]` 无内容）→ `failed/LLM_002`；④ 模型配置缺失/解析失败 → `failed/MODEL_001`；⑤ 二次越界按 R1 `B-04` 最终签署规则（见下方）；⑥ 非标准错误注入 → `failed/OTHER` | 所有 `failed` 的 `code` 都在白名单内；二次越界方案 A **绝不记 `grounded_done`** 且坏答案不落库（重生成保留原答案与旧引用）；最终全量 scrape `code` 标签值 100% 在白名单、`(outcome,code)` 全在合法配对集合、组合序列数 **≤ 60** |

**二次越界（R1 `B-04`）两种签署分支的可执行判别**（当前 `origin/dev` 尚未合入 `B-04`，[chat_ask.go](../../internal/service/chat_ask.go) 第 564–569 行现状是第 2 次仍越界时依然 `persist(answer, citationsOf(...), ..., interrupted=false, notifyDone=true)` 并发 `done`）：

- **方案 A（拒绝坏答案）**：第二次仍越界时不落含无效编号回答（新提问发 `error` 且不写坏答案，重生成保留原好答案与旧引用）。
  - 断言输入预期：`citation_rejected=True`、`persist_ok=False`、`partial_committed=False`（未落库坏答案）→ `classify_qa_terminal` 落入 **优先级 6 `failed`**，`code` 等于白名单中的 R1 `B-04` 引用错误码常量（该常量名以 `B-04` 合入代码的精确常量名为准，填入 `citation_codes` 参数并补单测；若测试时不存在该码或未加入白名单，模型保守落 `OTHER` 并视为测试配置错误先修正常量列表）。
  - 业务硬不变量：DB 中正文按现有语法解析（排除代码块/行内代码）后**无悬空 `[n]`**（每个引用号都能在 `message_citations`/`citations` 找到映射）；新提问无坏行；重生成原正文与原引用完全不变；`woodpecker_qa_citation_retry_total` 增量 **= 1**（仅第 1 次越界决策点触发 reset 时计 1 次）。
- **方案 B（清洗无效编号后落库）**：清洗无效 `[n]` 后正文落库并正常 `done`。
  - 按清洗后**实际落库的正文与有效引用**走优先级 2 或 3：清洗后有效引用 `>=1` 且 `done` 正常落库 → `grounded_done/OK`；清洗后有效引用 `==0` → `uncited_done/NO_CITATION`。
  - 验收报告必须附**清洗规则与清洗测试说明**（哪些编号被删、是否残留连续空格/标点破坏可读性不作为指标门禁但需记录）；硬不变量仍是「终态成功落库正文每个 `[n]` 都有对应有效引用映射，无悬空引用」，且同样断言 `code` 白名单与序列上限。若方案 B 落库后模型原本还带有效 `[1]`，允许归 `grounded_done`（与旧现状的区别在于正文里 `[999]` 已被清洗干净而非悬空残留——PR-3 审查须核对 `citationsOf` 只按有效 `[n]` 落引用且正文无残留无效 `[999]`）。
- **测试混合陷阱防护**：构造二次越界测试时，必须同时覆盖「模型输出只含越界 `[999]`」与「同时含有效 `[1]` 和越界 `[999]`」两种输入：后者在旧代码下 `citationsOf` 过滤后 `valid_citations=1` 最容易被错误埋点归成 `grounded_done`，是必抓的反例。

### 3.3 `code` 白名单、合法 `(outcome, code)` 配对与序列上限算术

1. **标签键全集**（AC-04/AC-06 共用）：`qa_terminal_total` 仅允许键 `{operation, outcome, code}`；全部新增指标合法 label 键并集 = `{stage, outcome, result, code, operation, window}`（其中 `window` 仅用于 `woodpecker_ingest_finished_tasks_window`，固定枚举值 `"15m"`）。禁止出现 `kb_id`、`user_id`、`conversation_id`、`message_id`、`document_id`、`chunk_id`、`model_name`、`username` 或任何查询/答案/错误原文键。
2. **各 label 枚举白名单**：
   - `operation` ∈ `{ask, regenerate, continue}`
   - `outcome` ∈ `{grounded_done, uncited_done, zero_hit, partial, failed, cancelled}`
   - `code`（按 `outcome` 分桶白名单，不允许跨桶乱配）：
     - `zero_hit` → `{ZERO_HIT}`
     - `grounded_done` → `{OK}`
     - `uncited_done` → `{NO_CITATION}`
     - `partial` → `{CLIENT_CANCEL, LLM_001, LLM_002, TIMEOUT, INTERNAL}`
     - `cancelled` → `{CLIENT_CANCEL}`
     - `failed` → `{LLM_001, LLM_002, MODEL_001, RETRIEVAL_001, INTERNAL, TIMEOUT}` ∪ `B04_CITATION_CODES` ∪ `{OTHER}`
3. **序列数上限推导**（直接决定 AC-04 `<= 60` 与 AC-06 `< 400` 是否可能稳定达标）：
   - 单个 `operation` 下允许的 `(outcome, code)` 合法配对数 = `1 (zero_hit) + 1 (grounded_done) + 1 (uncited_done) + 5 (partial) + 1 (cancelled) + (6 固定 failed + 1 OTHER + N 个 B-04 引用码)` = **`16 + N`**。
   - 乘上 `operation` 的 3 个值（`ask`/`regenerate`/`continue`），合法组合理论最大序列数 = **`3 × (16 + N) = 48 + 3N`**。
   - 要满足 `<= 60`，需 `48 + 3N ≤ 60` ⇒ **`N ≤ 4`**（R1 `B-04` 新增引用错误码常量不超过 4 个）。若 R1 `B-04` 合入后 `N > 4`，QA 必须在 PR-3 评审阶段提请 Pdm/Arc 书面裁决（扩展 `code` 合并规则或调整 60 上限），不能到 AC-04 实跑失败后临时改阈值。
   - 反过来，只要严格禁止跨桶错配（例如 `grounded_done` 配 `LLM_001`、`uncited_done` 配 `INTERNAL`、`partial` 配 `ZERO_HIT` 等）且 `N ≤ 4`，实际产生的不同标签组合数天然 ≤ 60。因此在 `assert_single_terminal_execution` 中**同时断言「每个出现的 `(outcome,code)` 都在 `allowed_pairs` 中」与「`len(qa_after) <= 60`」**，缺一不可。

### 3.4 需 Pdm/Arc 在 PR-3 观察点设计评审书面锁定的两处口径细节

§4.5 表格 + AC-04 文本交叉阅读有两处微小灰区。为了不阻塞测试编写，本参考模型给出**确定性默认值**并已参数化；PR-3 评审（Arc 0.2 人日观察点评审项）须将选定口径写入评审结论，QA 按签署值固定常量重跑：

1. **零命中分支内客户端中途断连（`interrupted=true`）但固定文案已持久化**：
   - 默认（`zero_hit_requires_uninterrupted=False`，对齐 §4.5 优先级 1 字面「进入检索零命中固定文案分支且该固定回复成功持久化」）：归 `zero_hit`/`ZERO_HIT`。
   - 备选（`zero_hit_requires_uninterrupted=True`）：若该断连请求已有非空 `partial` 落库则按优先级 4 归 `partial/CLIENT_CANCEL`；无 partial 落库则按优先级 5 归 `cancelled/CLIENT_CANCEL`（注意当前代码 `persist` 返回值需传回观察点才能区分是否已持久化固定文案）。
2. **非 ctx 取消的上游流超时（`streamErr` 为上游网络 timeout 而 `ctx.Err()==nil`）**：
   - 默认（对齐 AC-04「上游错误导致时 `code="LLM_001"`」字面）：非 ctx 取消的上游流错误统一归 `LLM_001`（`ctx_deadline` 明确归 `TIMEOUT`）。
   - 备选（若 Arc 希望上游 `net.Error.Timeout()` 也细分为 `TIMEOUT`）：在 `partial`/`failed` 映射中把「`errors.Is(streamErr, context.DeadlineExceeded)` 或 `net.Error.Timeout()` 且非手动取消」映射为 `TIMEOUT`（两者都在 §4.5 白名单内），PR-3 测试与参考函数同步更新后执行。

### 3.5 可执行参考分类器与增量断言（离线已运行验证）

以下 Python 代码与 §3.6 抓取解析器组合后**不依赖第三方库**，可直接放进 QA 验收脚本或改造成 Go 单测断言表。代码逻辑已在本沙箱 Python 3.13 实跑通过：**28 个具名场景断言全部通过**，且对 **18,432 组**（3 `operation` × 64 布尔组合 × 6 `primary_failure_kind` × 8 `raw_code` × 2 `citation_rejected`）输入穷举组合全部满足「输出属于 `allowed_pairs` 且 `(operation,outcome,code)` 组合数 ≤ 60（实测无 B-04 引用码时穷举产生 48 种组合）」；增量断言函数的通过/失败（双计、漏计、跨 outcome 漏计）正反测试也已实跑通过。

```python
"""Executable reference model for NB-4 §4.5 / AC-04 qa_terminal_total classification.

Embedded verbatim in docs/testing/nb-4-ac-matrix.md and unit-tested offline.
"""

ALLOWED_OPERATIONS = ("ask", "regenerate", "continue")
ALLOWED_OUTCOMES = ("grounded_done", "uncited_done", "zero_hit", "partial", "failed", "cancelled")

# §4.5 白名单（R1 B-04 引用错误码常量在合入后精确追加到 citation_codes 参数中，绝不放入任意动态文本）
FIXED_FAILED_CODES = {"LLM_001", "LLM_002", "MODEL_001", "RETRIEVAL_001", "INTERNAL", "TIMEOUT"}
PARTIAL_CODES = {"CLIENT_CANCEL", "LLM_001", "LLM_002", "TIMEOUT", "INTERNAL"}

# §4.5 表逐行允许的 (outcome, code) 配对，用于序列基数硬上限与跨桶错配断言
def allowed_pairs(citation_codes=()):
    cc = set(citation_codes)
    return (
        {("zero_hit", "ZERO_HIT"), ("grounded_done", "OK"), ("uncited_done", "NO_CITATION"), ("cancelled", "CLIENT_CANCEL")}
        | {("partial", c) for c in PARTIAL_CODES}
        | {("failed", c) for c in (FIXED_FAILED_CODES | cc | {"OTHER"})}
    )


def classify_qa_terminal(obs: dict, citation_codes=(), zero_hit_requires_uninterrupted: bool = False):
    """按 §4.5 优先级 1→6「先匹配先得」返回 (outcome, code)；未进入生成执行流程返回 None。

    obs 字段（全部由 service 内部单一出口观察点采集，不读 HTTP events channel）：
      operation: 'ask' | 'regenerate' | 'continue'
      entered_generation: bool          # False = 前置 422/403/404/进入生成前 429（不计入本指标分母）
      zero_hit_branch: bool             # 进入检索零命中固定文案分支
      persist_ok: bool                  # 落库成功（insert 分支 gerr==nil；replace/重生成 applied==true 且 gerr==nil）
      done_notified: bool               # 正常完成态 done 通知路径（notifyDone=true）
      interrupted: bool                 # 落库消息 interrupted 标记
      valid_citations: int              # 有效引用数（方案 B 清洗后取清洗并落库后的有效引用数）
      partial_committed: bool           # 非空 partial 已成功提交且 applied=true
      primary_failure_kind: str         # 触发终态的首个主因：'none','ctx_canceled','ctx_deadline',
                                        # 'upstream_error','empty_stream','model_config','retrieval_error',
                                        # 'citation_rejected','persist_failed','fencing_rejected'
      raw_code: str                     # 业务/SSE 分支原始错误码（模型配置透传码如 MODEL_001 等；不可直接放 label）
      citation_rejected: bool           # 方案 A 二次越界拒绝坏答案标志（此时 persist_ok 应为 False，绝不进 done 桶）
    """
    op = obs["operation"]
    if op not in ALLOWED_OPERATIONS:
        raise AssertionError(f"非法 operation 标签值: {op!r}（必须属于 {ALLOWED_OPERATIONS}）")
    if not obs.get("entered_generation", False):
        return None  # 未进入生成执行流程：禁止计数（前置 422/403/404/429 由 http_requests_total 统计）

    cc = set(citation_codes)
    raw_code = obs.get("raw_code") or ""
    pkind = obs.get("primary_failure_kind", "none")
    zero_branch = bool(obs.get("zero_hit_branch")) and not bool(obs.get("citation_rejected"))

    # 优先级 1：zero_hit
    # 默认按 §4.5 字面判定条件：进入零命中固定文案分支且固定回复成功持久化（zero_hit_requires_uninterrupted=False）。
    # 若 Pdm/Arc 书面决定断连 interrupted=true 的零命中归入 partial，则将参数置 True 或把代码常量改为 True。
    zero_ok = obs.get("persist_ok") and (not zero_hit_requires_uninterrupted or not obs.get("interrupted"))
    if zero_branch and zero_ok:
        return ("zero_hit", "ZERO_HIT")

    # 优先级 2：grounded_done（非零命中模型生成、正常完成持久化 interrupted=false 且通知 done 路径、有效引用 >=1）
    normal_done_ok = (
        not zero_branch
        and obs.get("persist_ok")
        and obs.get("done_notified")
        and not obs.get("interrupted")
        and not obs.get("citation_rejected")
    )
    if normal_done_ok and int(obs.get("valid_citations", 0)) >= 1:
        return ("grounded_done", "OK")

    # 优先级 3：uncited_done（同上正常完成持久化，但有效引用 == 0；含模型未写 [n] 或自述依据不足）
    if normal_done_ok and int(obs.get("valid_citations", 0)) == 0:
        return ("uncited_done", "NO_CITATION")

    # 优先级 4：partial（未满足 1–3，但非空 partial 已成功提交 applied=true）
    if obs.get("partial_committed"):
        if pkind == "ctx_canceled":
            code = "CLIENT_CANCEL"
        elif pkind == "ctx_deadline":
            code = "TIMEOUT"
        else:
            # AC-04：上游错误导致时 code="LLM_001"；非白名单原始码不得直接透传
            code = raw_code if raw_code in PARTIAL_CODES else "LLM_001"
            if code == "CLIENT_CANCEL":
                code = "LLM_001"  # 非 ctx 取消不标 CLIENT_CANCEL，保持映射与原因一致
        if code not in PARTIAL_CODES:
            code = "INTERNAL"
        return ("partial", code)

    # 优先级 5：cancelled（未满足 1–4，主因为客户端请求 context.Canceled，且无独立 DB 保存错误）
    if pkind == "ctx_canceled":
        return ("cancelled", "CLIENT_CANCEL")

    # 优先级 6：failed（其余全部进入执行后未成功分支）
    if pkind == "ctx_deadline" or raw_code == "TIMEOUT":
        return ("failed", "TIMEOUT")
    if raw_code in (FIXED_FAILED_CODES | cc):
        return ("failed", raw_code)
    # 未识别值（含 se.Code 透传的 MODEL_004 等非白名单业务码、空串、err.Error() 原文、含密钥文本）统一 OTHER
    return ("failed", "OTHER")


def make_scrape(qa_series):
    """qa_series: dict[(operation, outcome, code)] -> count。构造与 Prometheus 抓取等价的数值映射便于离线断言。"""
    return dict(qa_series)


def assert_single_terminal_execution(qa_before, qa_after, dur_before, dur_after, op, outcome, code, citation_codes=()):
    """对单次请求断言：所有 qa_terminal_total 标签组合总增量恰好 1、仅目标组合 +1、duration_count 同步 +1。

    并在最终 scrape（qa_after 全量）上断言：所有标签组合属于合法 (outcome, code) 配对、总序列数 <=60。
    """
    all_keys = set(qa_before) | set(qa_after)
    deltas = {k: qa_after.get(k, 0) - qa_before.get(k, 0) for k in all_keys}
    total_delta = sum(deltas.values())
    assert total_delta == 1, f"qa_terminal_total 总增量应为 1，实际 {total_delta}（deltas={deltas}）"
    target = (op, outcome, code)
    for k, d in deltas.items():
        expected = 1 if k == target else 0
        assert d == expected, f"标签组合 {k} 增量应为 {expected}，实际 {d}"

    all_dk = set(dur_before) | set(dur_after)
    dur_deltas = {k: dur_after.get(k, 0) - dur_before.get(k, 0) for k in all_dk}
    assert sum(dur_deltas.values()) == 1, f"duration_seconds_count 总增量应为 1，实际 {sum(dur_deltas.values())}"
    assert dur_deltas.get((op, outcome), 0) == 1, f"({op},{outcome}) duration_count 增量应=1，实际 {dur_deltas.get((op, outcome), 0)}"

    ap = allowed_pairs(citation_codes)
    for k in qa_after:
        k_op, k_out, k_code = k
        assert k_op in ALLOWED_OPERATIONS, f"非法 operation: {k_op}"
        assert k_out in ALLOWED_OUTCOMES, f"非法 outcome: {k_out}"
        assert (k_out, k_code) in ap, f"非法 (outcome,code) 跨桶配对: {k}（code 不在该 outcome 白名单内）"
    # §4.5 序列上限与「总序列数不超过 60」：标签组合数不超过 60
    assert len(qa_after) <= 60, f"qa_terminal_total 标签组合序列数 {len(qa_after)} > 60"
    # 且与 §4.5 白名单算术理论上限 3*(16+N) 一致（N 为 B-04 引用错误码个数）
    # 理论配对上限 = 3 个 operation × (4 个单码 outcome + 5 个 partial code + 7+N 个 failed code) = 3*(16+N)
    theoretical_cap = 3 * (16 + len(set(citation_codes)))
    assert len(qa_after) <= 60, f"qa_terminal_total 组合数超 60，或白名单理论上限 {theoretical_cap} 与 60 冲突（N={len(set(citation_codes))}）"
    return True
```

从真实 `/api/v1/metrics` 文本构建 `qa_before` / `qa_after` 与读取计数器增量（解决标签顺序、空值与直方图序列干扰）：

```python
import re

QA_LINE_RE = re.compile(r'^woodpecker_qa_terminal_total\{([^}]+)\}\s+([0-9]+(?:\.[0-9]+)?)\s*$')
LABEL_RE = re.compile(r'([a-zA-Z_][a-zA-Z0-9_]*)="((?:\\.|[^"\\])*)"')

def qa_series_from_exposition(text: str) -> dict:
    """从真实 GET /api/v1/metrics 文本提取 {(operation, outcome, code): 值}（未触发的组合不会出现在文本中）。"""
    out = {}
    for line in text.splitlines():
        m = QA_LINE_RE.match(line.strip())
        if not m:
            continue
        labels = dict((k, v.replace('\\"', '"').replace('\\\\', '\\')) for k, v in LABEL_RE.findall(m.group(1)))
        key = (labels.get("operation", ""), labels.get("outcome", ""), labels.get("code", ""))
        assert key not in out, f"同一标签组合出现重复序列: {key}（CounterVec 不应有重复标签集）"
        out[key] = float(m.group(2))
    return out

def counter_from_exposition(text: str, metric_name: str, label_filter: dict) -> float:
    """读取指定 Counter 按 label_filter 过滤后的求和值（未出现的组合返回 0.0，注意标签顺序无关）。"""
    total = 0.0
    prefix = metric_name + "{"
    for line in text.splitlines():
        line = line.strip()
        if not line.startswith(prefix) and not line.startswith(metric_name + " "):
            continue
        if line.startswith(prefix):
            blob = line[len(prefix):line.index("}")]
            labels = dict((k, v.replace('\\"', '"')) for k, v in LABEL_RE.findall(blob))
            val_s = line[line.index("}") + 1:].split()[0]
        else:
            labels = {}
            val_s = line[len(metric_name):].split()[0]
        if all(labels.get(k) == v for k, v in label_filter.items()):
            total += float(val_s)
    return total
```

调用示例（每个场景独立测试用户/干净基线，请求前抓一次、服务端终态收尾完成后抓一次）：

```python
# before_text / after_text 为两次 GET http://<api>/api/v1/metrics 的原始文本（或服务端内 Prometheus Registry Gather 文本）
qa_b = qa_series_from_exposition(before_text)
qa_a = qa_series_from_exposition(after_text)
dur_b_key = ("ask", "grounded_done")

# duration_seconds_count 按 (operation, outcome) 汇总（Counter 值单调递增，直接取前后差值）
def dur_count_map(text):
    out = {}
    for line in text.splitlines():
        if line.startswith("woodpecker_qa_terminal_duration_seconds_count{"):
            labels = dict(LABEL_RE.findall(line.split("{", 1)[1].rsplit("}", 1)[0]))
            val = float(line.rsplit("}", 1)[1].strip())
            k = (labels["operation"], labels["outcome"])
            out[k] = out.get(k, 0.0) + val
    return out

assert_single_terminal_execution(
    qa_b, qa_a, dur_count_map(before_text), dur_count_map(after_text),
    "ask", "grounded_done", "OK",
    citation_codes=(),  # B-04 合入后填入精确引用错误码常量字符串元组
)
# zero_hit 场景额外断言上游 chat 模型未被调用（对应 stage_calls_total{stage="llm_chat"} 各 outcome 求和增量为 0）：
llm_b = sum(counter_from_exposition(before_text, "woodpecker_stage_calls_total", {"stage": "llm_chat", "outcome": o}) for o in ("success", "timeout", "error", "cancelled"))
llm_a = sum(counter_from_exposition(after_text, "woodpecker_stage_calls_total", {"stage": "llm_chat", "outcome": o}) for o in ("success", "timeout", "error", "cancelled"))
# zero_hit 用例中：assert llm_a - llm_b == 0.0（且独立 LLM 桩 /__stats 的 chat_calls 增量也为 0，双源交叉验证）
```

### 3.6 AC-04 逐场景验收执行卡（前置条件、步骤、预期结果与补充断言）

**通用前置条件**：
- 真 PG17（含 pgvector、pg_trgm 扩展）+ Redis 8（与验收环境要求一致；可附跑 Redis 7.2 对拍但不替代 Redis 8 主验）+ 编译后的 server 二进制/容器（含 PR-1～PR-4 指标埋点）+ 可控 OpenAI 兼容 LLM HTTP 桩（可使用本 PR [llm_stub.py](../../tests/obs/llm_stub.py) 的标记注入，或 PR-3 包内 fake + R1 E-03 桩）+ 已配置 chat/embedding 模型条目（`purpose=1/2` 默认条目，API Key 经服务端加密）与已入库有效 chunk（向量与关键词可命中）的测试知识库。
- 每个场景使用**新建独立测试用户**或清理该用户会话与限流窗口（注意用户级问答限流 `10 req/min`），读取 `/api/v1/metrics` 前后两次全量文本并保存为证据文件；请求发出后须等**服务端终态持久化完成**（在线场景收到 `done`/`error` 后按 DB 落库可见再补短轮询；断连场景轮询 DB/历史接口直至 `WithoutCancel` 写库完成）再抓 `after_text`，避免把「服务端还在收尾」误判为漏记或把「耗时终点」量成客户端 socket 关闭时刻。

| 编号 | 场景与输入构造 | 预期 `(operation, outcome, code)` 增量 | 专项断言与业务零回归核对 |
|---|---|---|---|
| S-00 | 前置 422（`content=""`）、403/404（非成员/他人会话）、HTTP 429（同用户 1 分钟内第 11 次提问，按 `B-04` 10 req/min 窗口集中发起） | **全部增量 0** | `qa_terminal_total` 总增量 0、`duration_count` 总增量 0；前置请求 HTTP 状态码分别确为 422/403(404)/429，且响应是普通 JSON 错误信封而非 SSE |
| S-01 | `grounded_done`：KB 有命中 chunk，模型桩输出含有效 `[1]` 的回答并正常 `[DONE]` | `("ask","grounded_done","OK")` **+1**，其余 outcome 全 +0，`duration_count{ask,grounded_done}` +1 | 走 `assert_single_terminal_execution`；DB `interrupted=false`，`message_citations`/`citations` 含有效引用，`done` 帧携带 `message_id`；`reset` 帧数 = 0 |
| S-02 | `uncited_done`：KB 有命中，模型输出不含任何 `[n]` 的普通文本正常结束 | `("ask","uncited_done","NO_CITATION")` +1 | 不能归 `grounded_done`；DB 落库正常完成，`citations` 事件为空（不发 `citations`），发 `done` |
| S-03 | `uncited_done` 子分支：模型自述依据不足（无有效 `[n]`）正常结束 | 同 S-02（`uncited_done/NO_CITATION` +1） | 验证规格括号说明「模型未写 `[n]` 或自述依据不足均在此桶」 |
| S-04 | `zero_hit`：空 KB 或超严 `min_similarity` 使检索 0 命中，收到固定文案 `noRetrievalAnswer` | `("ask","zero_hit","ZERO_HIT")` +1 | `llm_chat` `stage_calls_total` 增量 **== 0** 且 LLM 桩 `chat_calls` 增量 **== 0**（本请求不调用上游 chat）；无 `citations` 帧，发固定文案 `delta` + `done`；若注入固定文案保存失败（`SaveGeneratedMessage` 返回 error）则断言归 `failed/INTERNAL` 且 `zero_hit` +0 |
| S-05 | `partial`（上游中途错）：已输出非空 delta 后注入 `midstream-error` | `("ask","partial","LLM_001")` +1 | 落库 `interrupted=true`、正文为已输出非空部分；在线客户端先收 `delta` 后收 `error`（`LLM_001`、带 `message_id`）；`qa_terminal_total` 总增量仍恰 1（不因先 `delta` 后 `error` 多计） |
| S-06 | `partial`（客户端断连）：客户端收到非空 delta 后主动 close socket | `("ask","partial","CLIENT_CANCEL")` +1 | **断连不漏记**：尽管 HTTP handler 已退出、`events` channel 无人再读，服务端 `WithoutCancel` 收尾完成后仍恰好 +1；落库 `interrupted=true`；并发连跑 ≥20 次逐次断言每次总增量为 1（防 channel 竞态随机漏计） |
| S-07 | `cancelled`：首 token 前客户端主动取消（未产出任何非空 delta），socket 已关、无人读 channel | `("ask","cancelled","CLIENT_CANCEL")` +1 | 无 partial 落库（新提问不新建空占位消息；重生成场景原答案与旧引用不变）；连续 ≥20 次断连压测不漏计、不双计；并发跑 `-race` 相关包测试无 data race |
| S-08 | `failed` 子场景 1：首 token 前 chat `CreateChatCompletionStream` 建流 HTTP 500 | `("ask","failed","LLM_001")` +1 | SSE 发 `error` `LLM_001`、无 `done`、不落 assistant 回答行；指标 `failed` +1 |
| S-09 | `failed` 子场景 2：检索 SQL 注入失败（使混合检索 SQL 报错） | `("ask","failed","RETRIEVAL_001")` +1 | 指标 `failed{code="RETRIEVAL_001"}` +1；SSE `error` 码符合契约（业务码透传规则见 `retrievalErrorCode`）且 HTTP 响应仍为 200 SSE（佐证 HTTP5xx 告警看不到此类业务失败） |
| S-10 | `failed` 子场景 3：模型返回空流（0 内容 finish + `[DONE]`）或纯空白文本 | `("ask","failed","LLM_002")` +1 | 不落占位消息、不覆盖重生成前旧回答；`code="LLM_002"` |
| S-11 | `failed` 子场景 4：模型条目/配置缺失或解析失败（未进入有效 chat 流） | `("ask","failed","MODEL_001")`（或对应白名单码）+1 | 进入生成执行后的模型配置失败计入 `qa_terminal_total`（注意若在进入生成执行**之前**的前置校验阶段直接返回非 200 JSON，则属前置拒绝按 S-00 增量 0 —— 测试须以实际 HTTP/SSE 阶段分界核对，并以 PR-3/Arc 冻结的「进入生成执行」观察起点为准） |
| S-12 | `failed` 子场景 5：ctx deadline 超时（首 token 前 deadline 到期，非手动取消，无 partial 落库） | `("ask","failed","TIMEOUT")` +1（按 §3.4 默认口径） | 验证 `deadline` 与 `context.Canceled` 分开：`DeadlineExceeded` **不归 `cancelled`**；若 deadline 到期前已有非空 partial 提交成功，按优先级 4 归 `partial`（默认 `code="TIMEOUT"`，随 §3.4 签署值） |
| S-13 | 二次越界：第 1 次输出越界触发 `reset` 自动重试（`citation_retry_total` 同步验证）；第 2 次按方案 A 拒绝 | `("ask","failed", <B04_CITATION_CODE>)` +1（白名单内精确常量）；若方案 B 则按清洗后 `done` 与 `valid_citations` 归 `grounded_done/OK` 或 `uncited_done/NO_CITATION` | ① `citation_retry_total` 本次请求增量 **恰为 1**（且客户端断连未读到 `reset` 帧时内部决策点仍计 1；正常 `regenerate` 无越界时 `citation_retry_total` 增量为 0）；② 方案 A 断言绝不记 `grounded_done`、坏答案未落库、重生成原答案与引用不变；③ 方案 B 断言清洗后正文无悬空 `[999]` 并记录清洗说明；④ 额外跑「`[1]` 与 `[999]` 混合输出」子场景防 `citationsOf` 过滤后误判 grounded |
| S-14 | 非标准错误注入：`primary` 错误携带动态原文（含 `sk-r1-obs-sentinel-<uuid>` 与模型返回长文本）触发 `failed` | `("ask","failed","OTHER")` +1 | 指标 `code` 严格等于 `"OTHER"`，完整 `/api/v1/metrics` 文本中 grep 不到该原始错误片段与哨兵字符串；`qa_terminal_total` 序列数 ≤ 60 |
| S-15 | 跨入口抽样：`regenerate` 正常带引用 `done`、`regenerate` 被代际 fencing 拒绝（`applied=false`）、`continue` 正常落库与续写空流/中断 | 与各自路径的 §3.2 映射一致，`operation` 分别为 `"regenerate"`、`"continue"` | `operation` label 值精确等于入口名（不错标 `ask`）；代际 fencing 拒绝在线时发终态 `error` 不静默 EOF，指标 `failed/INTERNAL`（若拒绝时旧生成上下文已被 ctx 取消且无 partial 持久化，按观察点主因与 §3.4 规则核对） |
| S-16 | 耗时直方图口径与最终汇总门禁 | 全部 18 个 `(operation,outcome)` 理论桶与 `_count`/`_sum` 一致 | ① 每个观测同步一次 `duration` 观察（`_count` 增量与 `qa_terminal_total` 增量相等）；② 断连场景 `duration_seconds` 值 ≥ 服务端完成 `WithoutCancel` persist 的耗时（验证计时终点不是 socket 关闭时刻）；③ 桶边界集合为声明桶并含 `le="+Inf"`（若按建议桶 12 个则 `_bucket` 每组合 13 条）；④ 全部场景跑完后 `qa_terminal_total` 所有 label 的 `code` ∈ 白名单、每个 `(outcome,code)` ∈ `allowed_pairs`、组合数 **≤ 60**；⑤ 对同一固定输入脚本跑合入前后 SSE 对拍：事件类型序列（`delta`/`citations`/`reset`/`done`/`error`/`ping`）、落库正文与引用行完全一致（AC-01 联动） |

---

## 4. 规格/代码交叉核验风险与口径勘误清单（测试侧发现，供 Be/Arc/Ops/Pdm 处理）

以下每一条均有代码或本机工具实测依据，建议在对应 PR 合入前闭环（标「规格勘误建议」的项需 Pdm/Arc 确认后更新口径或在评审结论中书面记录，QA 不擅自修改正式规则文件）：

| 编号 | 发现与证据位置 | 影响（不处理的后果） | 测试侧已采取措施 / 建议处理 |
|---|---|---|---|
| `OBS-RISK-01` | `ingest_tasks.status` 是 `SMALLINT`：`1=queued, 2=running, 3=success, 4=failed`（[document.go](../../internal/model/document.go) `TaskStatus*` 常量、`migrations/schema.up.sql` `status SMALLINT`）。规格 §4.5 表格写 `status = queued`/`success`/`failed`/`running`，AC-07 写 `` `status=success` `` 等 | 采集器 SQL 若按字面写 `WHERE status = 'success'` 在 PG 会报 `invalid input syntax for type smallint` 直接查询失败，DB 采集器永远报错、`last_success` 卡在 0，`IngestMetricsStale` 持续 firing | 已在 [fixtures_ingest_tasks.sql](../../tests/obs/fixtures_ingest_tasks.sql) 头部与 SQL 中显式写整数常量（1/2/3/4）并在注释标明映射；**建议 Pdm/Arc 在 §4.5 勘误注明为整数值**，QA 对采集器 SQL 审查时检查 `status` 条件必须为整数或 int16 绑定参数 |
| `OBS-RISK-02` | `uq_ingest_tasks_running` 部分唯一索引要求同一 `document_id` 最多 1 条 `status IN (1,2)`（`migrations/schema.up.sql`）；Worker 启动 `RecoverStartup` 与周期 `RunSweeper` 会把心跳超时的 `status=2` 行改成 `status=4`（`finished_at=now()`），`RunQueuedSweeper` 默认每 1 分钟把超过 `WORKER_QUEUED_TIMEOUT_MINUTES`（默认 120m）的 `status=1` 行改成 `status=4`（[pipeline_zombie.go](../../internal/worker/pipeline_zombie.go)、[run.go](../../internal/worker/run.go)、[document.go](../../internal/repo/document.go) `FailZombieTasks`/`FailStaleTasks`/`FailStaleQueuedTasks`） | AC-07 夹具若共用一个 `document_id` 会插库冲突；若 stale running 夹具在测试中途被清扫器回收成 `failed`，`stale_running_tasks` 会从 1 掉到 0，同时 15m 窗口 `failed` 数被污染变大 | 夹具 SQL 为每条任务创建独立 `documents` 行并挂独立夹具 `users`/`knowledge_bases`（按精确 FK 链清理）；[compose.obs.yml](../../tests/obs/compose.obs.yml) 对 worker 默认 `WORKER_ZOMBIE_SWEEP_MINUTES=0`、`WORKER_QUEUED_TIMEOUT_MINUTES=120`；编排脚本在夹具存活期间绝不重启 worker，并在 AC-10 里用 DB 真值 `COUNT` 与 Prom gauge 对拍 |
| `OBS-RISK-03` | 规格 AC-08 写「临时阻断测试 Redis 网络 120 秒」以及「对 DB 采集器注入 100 秒查询失败……`WoodpeckerIngestMetricsStale` 触发」；而规则为队列 `time()-ts > 60` + `for:1m`（最少 60+60=120s 连续真值）、DB `time()-ts > 90` + `for:2m`（最少 **90+120=210s** 连续真值） | **DB 只注入 100s 故障时，`for:2m` 最多只累积约 10s 就被恢复撤销 pending，规则根本不会 firing（测试必假红）**；Redis 120s 在考虑 15s 采集周期对齐、`GetQueueInfo` 超时延迟与求值间隔后也处于临界边缘，偶发差 1～5s 未 firing | **规格勘误建议（Pdm/Arc 确认）**：Redis 阻断时长改为 **≥150s**，DB 查询失败注入时长改为 **≥240s**（或断言以故障窗口内实际观测到 `state=="firing"` 为准并保持故障直到观测到 firing 再恢复，墙钟预算单独记录）。本工具 AC-10 的 Rule B 恢复在观测到 firing 后执行、`postgres-b` 暂停保持到收敛快照后才 unpause，避免「固定短 sleep 提前恢复导致未 firing」 |
| `OBS-RISK-04` | `WoodpeckerIngestFailureBurst` 建议 `expr` 对窗口 gauge 用了 `sum(...)`（未按 `instance` 聚合或去重）；§4.5 说明多 API 副本各自查同一 DB 得到相同窗口 gauge | 多 API 副本下 `sum` 把每个副本的相同 gauge 乘以副本数 N：比值 `failed/(failed+success)` 因上下同乘 N **不变**，但绝对门槛 `failed >= 3` 被放大 N 倍 —— 具体反例：DB 中 `failed=2, success=1`（比例 66.7%），1 个 API 副本 `failed=2<3` 不触发，2 个 API 副本 `sum(failed)=4≥3` **触发**。同理 AC-07「两个不同 API 副本查询 DB 得到的窗口 gauge 数值一致（不重复累加）」若用 PromQL `sum` 查询比较会看到 2 倍值 | QA 侧 AC-07 断言按 `instance` 分别读取各 API 副本的指标值比对（或直接抓各自 `/api/v1/metrics`），与 Redis inspector/DB 真值对比时不混用跨实例 `sum`；**提交 Arc/Ops 评审风险**：评估 `WoodpeckerIngestFailureBurst` 绝对计数下限在多 API 副本下是否改用 `max(sum by (instance)(...))` / `avg(...)`（AVG 比值不变且绝对值还原单 DB 真值）或在 runbook 注明按单副本求值口径 —— QA 不擅自改动 §4.6 基准公式，记录评审结论 |
| `OBS-RISK-05` | **实测 promtool v2.55.1**：当 `alerts_test.yml` 的 `rule_files` 路径无文件匹配时，`promtool test rules` 仅打印 `WARNING: no file match pattern <path>` 并输出 `SUCCESS`；若测试只断言 `exp_alerts: []`，**退出码为 0（假绿）**；同时 `rule_files` 相对路径相对**测试 YAML 所在目录**而非当前工作目录解析 | AC-09 若只检查「命令退出码为 0」，挂载路径或 `rule_files` 写错时可能加载 0 条规则却显示测试通过；含 firing 断言的测试虽然也会失败，但定位困难 | 已写入 AC-09 复核清单 **第 0 项一票否决检查**：先跑 `promtool check rules` 确认输出含 `SUCCESS: 11 rules found`；`test rules` 的 stdout/stderr **严禁出现 `no file match pattern`**；并用临时翻转一个正例 `exp_alerts` 的负向试验证明测试确实加载了规则 |
| `OBS-RISK-06` | **实测 promtool v2.55.1**：`exp_labels` 与 `exp_annotations` 均为**全集合精确匹配**（`alertname` 会自动加入 expected labels，其余如 `job`、`instance`、`stage` 及所有 annotation 键必须全部列出）；顶层 `evaluation_interval` 缺省为 `1m`（不等于块内 `interval` 时，`time()` 取最近一次规则组求值时刻，短于 `for` 的断言落在非求值 tick 上会失真）；`for` 在 `t == activeAt + for` 时刻即满足（`>= for`） | Ops 测试若用 `exp_annotations` 只写 `summary`（漏 `description`）会误红，若偷懒写 `{}` 在规则有注解时又必红（从而逼迫写全量精确值）；若漏写 `stage`/`job` label 误红；若只写 `interval: 10s` 不写 `evaluation_interval` 测 `time()` 类规则会出现诡异数值偏差 | 已在 [nb-4-ac09-review-checklist.md](nb-4-ac09-review-checklist.md) 中给出经 promtool 实测的配置规范（统一 `interval: 30s` 与顶层 `evaluation_interval: 30s`、最小化输入 label 集、精确写全 `severity`/`stage`/`job` 与 `summary`/`description`），所有参考块与 `eval_time` 均经 promtool 实跑通过 |
| `OBS-RISK-07` | §4.5 Histogram 建议桶 `{0.05,0.1,0.25,0.5,1,2.5,5,10,30,60,120,300}`（12 个桶，加 `+Inf` 共 **13 个 `_bucket` 序列/组合**，再加 `_count`、`_sum` 共 **15 条序列/`(operation,outcome)` 组合**）；18 个 `(operation,outcome)` 全满时 histogram 就达 `18×15 = 270` 条序列，加上 `qa_terminal_total`（≤60）、`stage_calls_total`（≤20）、`rerank_step_total`（≤3）、`retrieval_requests_total`（≤8）、`qa_citation_retry_total`（1）、各 Gauge（≤7）理论满配约 **369** 条 | AC-06 预算 `<400` 的余量只有约 31 条；如果 QA 只触发 2～3 个 outcome 就去抓 `/api/v1/metrics` 数序列，看到的只有几十条，会**严重低估真实峰值**造成假绿；上线后用户触发全部 outcome 组合时序列数才冒出来（若实现中桶数更多或标签超集膨胀就会冲破 400） | AC-06 步骤强制要求**先覆盖全部 3 个 `operation` × 6 个 `outcome` 以及全部 `code` 白名单配对**再抓最终峰值统计序列数（含 `_bucket`/`_count`/`_sum`）断言 `<400`；并核对实现中 Histogram bucket 数与声明一致 |
| `OBS-RISK-08` | `chat_ask.go` 现有 `zero_hit` 分支（约 490 行）`persist(...)` 返回值未接收直接 `return`；内部 `persist` 闭包把 `gerr != nil` 与 `!applied` 都 `return 0`；`codeOfModel`/`retrievalErrorCode` 对 `*ServiceError` 直接透传 `se.Code`；`attempt=1` 二次越界未拦截直接 `persist` 并发 `done` | 若埋点直接复用现有 SSE 分支出口或透传 SSE `code`，会出现：落库失败的 `zero_hit` 被记成成功 `zero_hit`、代际拒绝漏计 `failed`、非白名单 `ServiceError.Code` 写进 `code` label、二次越界方案 A 下坏答案记成 `grounded_done` | 已在 §3.1、§3.2、§3.5 给出区分 `persist_ok`/`partial_committed`/`primary_failure_kind` 的白名单映射函数与对应用例；PR-3 代码评审必查 observer 入参来源（须从 `SaveGeneratedMessage` 的真实 `(applied, err)` 返回与终态分支变量取值） |
| `OBS-RISK-09` | AC-05 原文「各执行 3 次。断言对应 `(source, result)` 增量各为 3，四桶总增量为 12……分别用 `search_page` 和 `chat` 验证 `source` 标签正确」 | 若两轮流量混在一起最后只看 `result` 总量，四桶各会变 6、总增量变 24，与「各 3 / 总 12」对不上，或漏验某个 `source` | 明确为**按 `source` 分轮断言**：`source="search_page"` 轮断言四个 `(source="search_page", result=...)` 各 +3 且该 `source` 总增量 +12、`source="chat"` 四桶增量 0；随后重置基线（或算差值）对 `source="chat"` 重复一轮断言对称结果。若团队最终解读为两轮混合共 12，请 Pdm 书面确认后调整；分轮断言更严格且直接验证 `source` 标签正确性 |
| `OBS-RISK-10` | 当前 `docker-compose.yml` Redis 镜像为 `redis:7.2-alpine`；用户任务要求环境含 **Redis 8**；`APP_ENV=production` 默认 `METRICS_ALLOW_CIDRS=127.0.0.1/32,::1/128`（[config.go](../../internal/config/config.go) `defaultMetricsAllowCIDRs`） | 用默认生产环境变量起监控栈时，Prometheus 容器抓 `api:8080` 会被 `METRICS_ALLOW_CIDRS` 403 拒绝（`up=0` 误触 `APITargetDown`）；Redis 版本若只测 7.2 不满足 Redis 8 环境要求 | 本工具 [compose.obs.yml](../../tests/obs/compose.obs.yml) 默认 Redis 镜像设为 `redis:8-alpine`（可 `OBS_REDIS_IMAGE` 覆盖对拍）并显式放行内网 RFC1918 段 + 回环到 `METRICS_ALLOW_CIDRS`（仅测试隔离网络）；建议上游 runbook 按 §4.6 写明 `METRICS_ALLOW_CIDRS` 需放行 compose 内网最小网段，另建议 CI/测试矩阵增加 Redis 8 兼容验证 |
| `OBS-RISK-11` | `mockllm` 在 `origin/dev` 仅固定回答含 `[1]` 与固定 `v[0]=1` 向量（`internal/mockllm/mockllm.go`），无故障注入能力；R1 `E-03` 未合入 | AC-03/04/05/10 若硬编码依赖某个「E-03 模型名后缀故障注入」，在 `origin/dev` 直接跑不通 | 按 §3.4 允许原则用包内 fake 或黑盒 HTTP 桩补齐同名故障输入；本 PR 已提供不改动业务代码的 `llm_stub.py`（按查询文本标记产生 `CHAT_500`/`CHAT_MIDSTREAM_ERR`/`CHAT_EMPTY`/`CHAT_TIMEOUT`/`RERANK_500`/`EMBED_500`/正交向量等），单测层仍建议用 Go fake 精确断言 `stage_calls_total` 前后差值 |
| `OBS-RISK-12` | AC-11 与 AC-12 原文命令示例（`make monitoring-up`、默认 `docker compose -f docker-compose.yml -f docker-compose.monitoring.yml ...`）在默认 project 名 `woodpecker`（基础两个 compose 文件都有顶层 `name: woodpecker`）下执行 | 在共享测试机（如团队云服务器 `47.108.65.68`）上若已有默认 `woodpecker` 栈在跑，直接执行会重建/覆盖默认项目容器、Alertmanager 或挂载 `.runtime/monitoring` 真实文件，违反「绝不操作默认 `woodpecker` 项目」 | AC-11 必须在**干净隔离克隆目录**（无正式 `.env`/独立 `.env`）执行，AC-12 通过 `COMPOSE_PROJECT_NAME=wp-r1-obs-<id>` 与独立 project label 隔离；AC-12 临时设 `PROMETHEUS_BIND=0.0.0.0` 只在无公网暴露风险的隔离网络/安全组内短暂执行并立即恢复 |

---

## 5. AC-10 第二层工具使用说明（本交付已落盘文件）

### 5.1 文件清单与职责（均在 `tests/obs/` 下，不触碰 `internal/`、`deploy/`、根 `docker-compose*.yml`、`web/`）

| 文件 | 职责 | 关键安全/质量特性 |
|---|---|---|
| [webhook_receiver.py](../../tests/obs/webhook_receiver.py) | Python 3 标准库 `ThreadingHTTPServer` Webhook 接收器 | 每条 POST 记录接收时间戳（epoch、UTC ISO-8601、单调时钟）、脱敏 Header、`Authorization` 校验结果（存在性、Bearer scheme、与期望 token 的 `hmac.compare_digest` 常量时间比对布尔值）与完整 JSON；token 从不回显（Header 写 `<redacted>`，JSON 内嵌 token 子串也替换为 `<redacted-token>`）；JSONL 以 `0600` 追加写入并 `fsync`；提供 `GET /healthz`、`GET /__records`（支持 `since`/`alertname`/`status` 过滤）、`POST /__reset`；日志函数禁用默认路径打印 |
| [llm_stub.py](../../tests/obs/llm_stub.py) | 测试专用可控 OpenAI 兼容模型桩（标准库，独立小工具） | 不依赖外部 Key 或 R1 E-03 模型名后缀，通过查询文本标记（仅测试桩识别，业务代码无感知）产生确定性模型行为：`[[CHAT_500]]` 建流 500、`[[CHAT_MIDSTREAM_ERR]]` 非空 delta 后坏流、`[[CHAT_EMPTY]]` 空流、`[[CHAT_TIMEOUT]]` 首字节延迟、`[[CHAT_NOCITE]]`/`[[CHAT_OOB]]`/`[[CHAT_OOB_BOTH]]`/`[[CHAT_CITE]]`、`[[EMBED_500]]`、 `[[ZERO_VEC]]` 正交向量、`[[RERANK_500]]`/`[[RERANK_BAD_COUNT]]`；`/healthz` 与 `/__stats` 调用计数交叉验证 `zero_hit` 不调 chat |
| [compose.obs.yml](../../tests/obs/compose.obs.yml) | 隔离 L2 Compose override（**无顶层 `name:`、无 `container_name:`**） | 所有服务、默认网络、命名卷带 `io.woodpecker.test: "nb-4-obs"` label；宿主机端口全部 `127.0.0.1::<随机端口>`（避免共享机端口冲突与公网暴露）；`worker` 与所有非映射服务 `ports: !override []`（Worker 零宿主机端口）；`postgres` 为 `pgvector/pgvector:pg17`，`redis` 默认 `redis:8-alpine`（Redis 8）；`prometheus` 默认 `prom/prometheus:v2.55.1`、`alertmanager` 默认 `prom/alertmanager:v0.27.0`、Python 容器 `python:3.12-alpine`；额外 `api-target-b` 挂独立 `postgres-b`（用于 DB 采集器故障隔离，不影响主 `api` 业务流量，保证 9 规则可同时 firing） |
| [obs-backend.Dockerfile](../../tests/obs/obs-backend.Dockerfile) | 测试专用 Go server 轻量镜像 | 只编译 `cmd/server`（复用 `internal/web/dist/.gitkeep` 满足 `go:embed`），不构建 `web/` 前端，不 push 不冒充正式交付镜像；命名避开根 `.gitignore` 的 `*.test`（Go 测试二进制）规则防止漏提交 |
| [fixtures_ingest_tasks.sql](../../tests/obs/fixtures_ingest_tasks.sql) | `ingest_tasks` 夹具 SQL（PG17 `psql -v ON_ERROR_STOP=1`） | 状态全部写 SMALLINT 整数（1/2/3/4）；`action=apply/cleanup`、`scenario=ac07/ac10`、`marker`（正则 `^[a-z0-9-]{1,24}$` 强校验）、`zombie_timeout_minutes` 参数化；每条任务独立 `documents` 规避 `uq_ingest_tasks_running` 冲突；带 2 小时前窗口外负对照验证 15m 窗口语义；`cleanup` 按精确外键链只删本 `marker` 行、幂等可重复执行 |
| [run_ac10_l2.sh](../../tests/obs/run_ac10_l2.sh) | **一键执行入口**（bash） | 强制 `COMPOSE_PROJECT_NAME` 匹配 `^wp-r1-obs-[a-z0-9-]+$`（环境已设非法 `COMPOSE_PROJECT_NAME` 直接拒绝 exit 2）；先跑离线自测；`trap EXIT/INT/TERM` 无论成败都调用 `cleanup.sh --force`；退出码语义明确（`0` 全过、`1` 断言失败已归档、`2` 环境/前置阻塞或护栏拒绝） |
| [run_ac10_l2.py](../../tests/obs/run_ac10_l2.py) | AC-10 第二层全链路 Python 标准库编排器 | 运行时目录 `0700`、env/token 文件严格管理；生成测试 `prometheus.yml`（5s scrape/eval）与测试 `alertmanager.yml`（`group_wait=5s`、`group_interval=10s`、`send_resolved=true`、`repeat_interval=4h` 便于窗口内去重识别，token 经 `credentials_file` 引用不进 YAML）；`alerts.yml` sha256 前后比对确保一字未改；带 label 双重校验与审计日志执行 `stop/start/pause/unpause/network disconnect` 并有 `try/finally` 恢复；执行规则 A、B、9 规则并行与收敛、AM active、关键业务 5 firing/resolved Webhook（记录 `startsAt→received` 纯通知段延迟与 `activeAt→received` 含 `for` 端到端延迟）、恢复时精确稀释流量计算、Grafana/来源/相邻窗口无双发校验、归档秘密泄漏自检、14 天过期附件清理 |
| [cleanup.sh](../../tests/obs/cleanup.sh) | **强制清理脚本**（可独立手工执行） | 支持 `--project` 或 `COMPOSE_PROJECT_NAME`（匹配 `^wp-r1-obs-[a-z0-9-]+$`，拒绝 `woodpecker`/`default`/空值/末尾连字符）；删除任何资源前逐一 `inspect` 核验 `com.docker.compose.project == $PROJECT` **且** `io.woodpecker.test == nb-4-obs` 双 label；先 unpause 本测试 paused 容器再 `compose down`（带 dummy env 防止缺失变量阻塞 down），随后 label 兜底清理残留容器（`rm -f -v`）/网络/卷；绝不 `prune`、绝不用名字模糊匹配、不动共享构建镜像、不动无测试 label 容器；最后安全擦除/删除 `.runtime/<project>` 临时 token/env 目录并复核残留为 0；无 `docker` CLI 时也保证本地临时密钥目录被删除 |
| [selftest.py](../../tests/obs/selftest.py) | 离线自测套件（19 个测试方法，标准库 `unittest`） | 不需要 Docker/外网；覆盖 Webhook 接收器与模型桩真实 HTTP 行为、脱敏与并发写入、纯函数、夹具 SQL 与 Go 常量对拍、compose 静态护栏，以及用 PATH 注入模拟 `docker` CLI 验证 `cleanup.sh` 的双 label 隔离/拒绝非法项目/不动诱饵资源；`test_alerts_spec_parser_and_contract` 的旧 5 条规则负对照改为内置 fixture，兼容 PR #22 合入前后的分支与合并树 |
| [.gitignore](../../tests/obs/.gitignore) | 忽略测试运行产物 | 忽略 `.runtime/`、`artifacts/`、`__pycache__/`、`*.pyc`，不修改仓库根 `.gitignore`（根 `.gitignore` 加 `/.runtime/` 属 Ops PR-5 范围） |

### 5.2 运行方式（在具备环境的目标机上执行）

环境前置清单（缺一不可，工具预检会自动检查并如实报 `BLOCKED`）：
- **Docker Engine + Docker Compose v2.24.4+**（override 使用 `!override` YAML 标签重置 `env_file`/`ports`/`volumes`）；运行 `docker info` 成功。
- **PostgreSQL 17 + pgvector**（默认镜像 `pgvector/pgvector:pg17`）与 **Redis 8**（默认 `redis:8-alpine`，可用 `OBS_REDIS_IMAGE` 显式指定；另注意仓库基础 compose 当前为 `redis:7.2-alpine`，建议合入前额外对拍基础 Redis 版本或确认生产 Redis 版本计划）。
- **Prometheus**（工具默认 `prom/prometheus:v2.55.1`，与 AC-09 `promtool` 镜像一致；运行时记录实际镜像 ID 与 `RepoDigests`）与 **Alertmanager**（默认 `prom/alertmanager:v0.27.0`）及 **Grafana**（默认 `grafana/grafana:11.3.0`）。
- **Python 3 标准库**（宿主机 ≥3.10 即可，本沙箱 3.13 实测；容器内 Python 3.12 无需 pip 安装任何包）。
- **代码前置**：NB-4 PR-1～PR-5 已合入目标分支 `dev`（含 12 个新增指标族、11 条告警规则 `deploy/monitoring/alerts.yml`、Prometheus 告警配置；R1 M4 准出前置按 §4.1 先决）。
- 磁盘与墙钟预算：镜像构建（Go 编译，首次约 3～8 分钟）+ 初始化（约 1～2 分钟）+ 规则 A（约 3～5 分钟）+ 规则 B（约 4～6 分钟）+ Phase C 9 规则并行收敛（≤20 分钟硬上限，预计 ~16 分钟）+ Phase D 恢复与稀释 resolved（预计 ~2～5 分钟，硬上限 11 分钟）+ 归档清理。总体预留 **约 35～50 分钟**窗口（工具硬超时上限均按 §4.7 预算设定，失败即非零退出并先归档再清理）。

执行命令：

```bash
# 方式 1：显式设置符合规范的 COMPOSE_PROJECT_NAME（必须匹配 ^wp-r1-obs-[a-z0-9-]+$）
export COMPOSE_PROJECT_NAME=wp-r1-obs-ac10run01
bash tests/obs/run_ac10_l2.sh

# 方式 2：用 --project 传入（环境若残留非法 COMPOSE_PROJECT_NAME 会拒绝执行，先 unset）
unset COMPOSE_PROJECT_NAME
bash tests/obs/run_ac10_l2.sh --project wp-r1-obs-ac10run01

# 仅跑离线自测（无需 Docker）：
python3 tests/obs/selftest.py -v
# 或通过一键脚本入口跑自测（脚本入口会先强制校验 COMPOSE_PROJECT_NAME 合法性）：
COMPOSE_PROJECT_NAME=wp-r1-obs-selftest bash tests/obs/run_ac10_l2.sh --selftest

# 异常中断后手工强制清理某个测试 project（只清理带本测试双 label 的资源与对应 runtime 目录）
bash tests/obs/cleanup.sh --project wp-r1-obs-ac10run01 --force
```

验收证据位置（运行后自动产生，均位于 `tests/obs/` 内，已 gitignore）：
- 运行证据目录 `tests/obs/artifacts/<COMPOSE_PROJECT_NAME>-<YYYYMMDDTHHMMSSZ>/`：
  - `report.md`（人读报告：断言清单、POST 时间戳与 Header/token 校验汇总、11 条规则 firing/resolved 接收时间与延迟表、相关文件清单）；
  - `summary.json`（`overall_status` 为 `PASS`/`FAIL`/`BLOCKED`、每条检查 `info_only` 标记、耗时/延迟、`alerts_yml` 前后 sha256、镜像 digest、环境说明）；
  - `webhook_records.json` 与 `webhook_records.jsonl`（全部接收记录：时间戳、Header 校验布尔值、脱敏 Header 与 JSON，无 token）；
  - `prometheus_alerts.json`、`prometheus_rules.json`、`alertmanager_alerts.json`、`alertmanager_status.json`、`grafana_alert_rules.json`；
  - `container_logs/*.log`（脱敏后的项目容器日志）、`audit_log.jsonl`（每次容器/网络操作的目标 ID、镜像与 label 核验记录）。
- 归档保留 **14 天**（`run_ac10_l2.py` 每次启动清理 `tests/obs/artifacts/` 下超过 14 天的本测试目录）。
- 临时密钥与渲染目录 `tests/obs/.runtime/<project>/` 在测试结束由 `cleanup.sh` 强制删除（`--keep-env` 仅人工调试可显式指定，脚本会打印醒目警告与清理命令，默认绝不保留）。

### 5.3 本机（无 Docker）实测运行结果

在本沙箱实际执行 `COMPOSE_PROJECT_NAME=wp-r1-obs-preflight4 bash tests/obs/run_ac10_l2.sh`（重复两次独立验证结果一致）：

1. 前置离线自测：`Ran 18 tests ... OK`（18 个测试方法全部通过）。
2. 编排器预检返回 **exit code = 2（BLOCKED）**，预检完整原文要点如下（准确区分了「缺新规则」「旧规则未替代」「同名规则仍是旧表达式」三类问题）：

```text
[BLOCKED] AC-10 第二层前置条件未就绪（环境/上游 PR 未交付），工具拒绝执行并明确报告 BLOCKED，绝不宣称验收通过：
- deploy/monitoring/alerts.yml 尚未满足 NB-4 §4.6 规则契约：
  - alerts.yml 缺少 9 条 NB-4 规则: WoodpeckerAPITargetDown, WoodpeckerQueueMetricsStale, WoodpeckerIngestMetricsStale, WoodpeckerIngestFailureBurst, WoodpeckerIngestTasksStuck, WoodpeckerLLMStageFailureRatio, WoodpeckerRerankDegraded, WoodpeckerQABusinessFailure, WoodpeckerRetrievalZeroHitSpike
  - 已废弃旧规则 WoodpeckerLLMErrors 仍存在于 alerts.yml（应由 WoodpeckerLLMStageFailureRatio 替代）
  - 已废弃旧规则 WoodpeckerIngestRetriesPiling 仍存在于 alerts.yml（应由 WoodpeckerIngestFailureBurst 替代）
  - alerts.yml 含 11 条基准之外的额外规则: WoodpeckerHighLatency（须清理或获 Pdm 书面口径确认）
  - WoodpeckerIngestQueueBacklog expr 缺少关键结构标记 'woodpecker_ingest_backlog_age_seconds'（疑似仍是旧表达式或未按 §4.6 实现）: woodpecker_asynq_queue_tasks{state="pending"} > 50
  - WoodpeckerHTTP5xx expr 缺少关键结构标记 'clamp_min('（疑似仍是旧表达式或未按 §4.6 实现）: rate(woodpecker_http_requests_total{status=~"5.."}[5m]) / rate(woodpecker_http_requests_total[5m]) > 0.02
  - WoodpeckerHTTP5xx expr 缺少关键结构标记 'increase('（疑似仍是旧表达式或未按 §4.6 实现）: rate(woodpecker_http_requests_total{status=~"5.."}[5m]) / rate(woodpecker_http_requests_total[5m]) > 0.02
- internal/metrics 尚未定义 NB-4 全部新增指标族（PR-1~PR-4 未合入）：缺 woodpecker_stage_calls_total, woodpecker_rerank_step_total, woodpecker_retrieval_requests_total, woodpecker_qa_terminal_total, woodpecker_qa_terminal_duration_seconds, woodpecker_qa_citation_retry_total, woodpecker_queue_metrics_last_success_timestamp_seconds, woodpecker_workers_online, woodpecker_ingest_metrics_last_success_timestamp_seconds, woodpecker_ingest_backlog_age_seconds, woodpecker_ingest_finished_tasks_window, woodpecker_ingest_stale_running_tasks
- 当前环境未安装 docker CLI（需要 Docker Engine + Compose v2.24.4+）
```

3. 预检阻塞时仍生成 `summary.json`（`overall_status: "BLOCKED"`，`alerts_yml_byte_unchanged: true`，`alerts.yml` sha256 = `983ad440...`），随后 `trap` 调用 `cleanup.sh --force`；在无 `docker` CLI 情况下 `cleanup.sh` 仍成功删除了 `tests/obs/.runtime/<project>/` 临时 token/env 目录（输出「已删除本测试 runtime 目录（含临时 token 与 env）」并正常退出）。本地验证产生的临时 `artifacts/` 与空 `.runtime` 目录已在检查后清理，未纳入 Git。

---

## 6. 后续执行排期与签核顺序（对齐 §4.8 PR 切分）

| 阶段 / PR | 上游交付后 Qa 立即执行项 | 准出前必须拿到的硬证据 | 签核责任配合 |
|---|---|---|---|
| PR-1（WP-A）合入前/合入后 | AC-03 全量 Go 单测与 `-count=2`、`-race`（含 `./internal/metrics`）；AC-02 单测部分；AC-01 swag diff | `go test -count=2 ./internal/metrics ./internal/service` 与 `go test -race -count=1 ./internal/metrics` 退出码 0；`query_rewrite` 单/多轮 timeout 各只 +1 红→绿证据 | Be 提供 fake/stub 测试与去重 diff；QA 审用例并执行；Arc 抽查 |
| PR-2（WP-B 前半） | AC-05 真 PG17 四结果 × 两 `source` 分轮各 +3、rerank 三态与 DB 异常归 `failed` 单测 | 真 PG IT 输出、`(source,result)` 与 `outcome` 前后增量 JSON | Be + Qa（审用例与 PG 对拍） |
| PR-3（WP-B 后半） | 冻结 §3.4 两处口径与 R1 `B-04` 方案 A/B；执行本文 §3.5/§3.6 AC-04 全量断言（含 ≥20 轮断连压测、`citation_retry_total`、全配对序列 ≤60）与 AC-01 SSE 零差异对拍 | 六终态每场景增量证据 JSON、SSE 前后字节/序列对拍报告、`-race` 与压测日志 | Arc 评审观察点与口径；Pdm 确认口径；Qa 执行 |
| PR-4（WP-C） | AC-07 拓扑 A/B 与 DB 夹具对拍（可复用 `tests/obs/fixtures_ingest_tasks.sql` `scenario=ac07`）；AC-08 单测与新鲜度故障恢复（按 `OBS-RISK-03` 修正注入时长） | 两套独立 project 拓扑的端口/up/inspector/DB/gauge 对拍 JSON，故障期时间戳严格相等与恢复证据 | Be 提供采集器实现；Qa 执行；Ops 支持隔离环境 |
| PR-5（WP-D） | AC-09 按 [nb-4-ac09-review-checklist.md](nb-4-ac09-review-checklist.md) 独立复核（不修改 Ops 同一文件）；AC-06 全枚举序列预算与哨兵；AC-10 第一层入 CI 绿、第二层在本工具或 CI 隔离 Docker L2 实跑全过；AC-11、AC-12、AC-13 全量实测 | 11/11 AC 在依赖满足后全部真实通过的证据附件（含 AC-10 第二层完整 firing/resolved Webhook 与延迟记录），CI 必需检查全绿非 rerun，非作者审核批准 | Ops 主写配置/渲染，Qa 主写 promtool 与全链路验收脚本并独立复核；Pdm 参加 AC-14 陌生复跑评审 |

**最终 Go/No-Go 纪律**：只有 `AC-01`～`AC-14` **全部**在真实要求的执行环境跑出退出码 0 / 断言通过且证据文件齐全（不得以 mock 掉被测对象、跳过失败项、加 `continue-on-error`、临时改 `for`/`expr` 或 `rerun` 洗绿的方式换取绿灯），才允许由 Qa 签署 NB-4 测试准出结论。当前为 **No-Go（全部阻塞）**。
---

## 7. AC-10 第二层本机真 Docker 实测与工装修正状态（2026-12-27）

> 本节为后续真 Docker 实测补充记录；§5.3 保留的是本交付最初在无 Docker 沙箱中的历史自测/预检记录，不代表真 Docker L2 结果。

### 7.1 环境与组合

- 真 Docker 环境：本机 Windows 11 + Docker Desktop 4.103.0（Engine 29.10.2）+ Docker Compose v5.8.1（≥2.24.4，`!override` 可用），WSL2 `Ubuntu-26.04`（Docker Desktop WSL2 集成开启并实测可用），PG17（`pgvector/pgvector:pg17`）+ Redis 8（`redis:8-alpine`）+ Prometheus `v2.55.1` + Alertmanager `v0.27.0` + Grafana `11.3.0`。
- 测试代码组合：`origin/dev`（`1d395c9`）+ PR #22（`b8c70d5`）+ PR #23（`fcdbaa2`）本地合并（仅本地测试用临时分支）。

### 7.2 原样实测暴露的问题（本次已修复的测试工装缺陷）

原 PR #23 自测与工具在合并场景及真 Linux/WSL2 Docker 下原样执行**未通过**，定位出以下 9 处测试工装问题并已在本次提交修复（仅改 `tests/obs/**`，未改产品代码、未改 `alerts.yml` 的 `expr`/`for`/阈值、未放宽断言）：

1. `selftest.py` `test_alerts_spec_parser_and_contract` 读取工作区当前 `alerts.yml` 并硬编码断言其为旧 5 条，与 PR #22 合入结果互斥（PR #23 单分支 18/18 通过、合并后确定性 FAIL，导致 `run_ac10_l2.sh` 自测门禁 exit 1）。现改为内置旧 5 条负对照 fixture，并对仓库当前 11 条规则做正向契约校验（仍为旧基线的分支兼容解析校验）。
2. `_write_runtime_files` 将 `prometheus.yml` 写为 `0600` 且 runtime 目录为 `0700`，`prom/prometheus`（默认 `nobody` uid 65534）无法读取而退出（`permission denied`）。现保证 `prometheus.yml` `0644`、目录可穿越 `0711`（不含秘密；token 与 env 文件仍保持 `0600`）。
3. 测试生成的 `alertmanager.yml` 在 `webhook_configs` 下写入 `timeout: 10s`，Alertmanager v0.27.0 拒载（`amtool check-config` 报 `field timeout not found in type config.plain`），与 `scripts/deploy/render_alertmanager_config.py` 的 `TIMEOUT_NOTE` 冲突。已移除该字段。
4. `SEED_HASH_RE` 字符类漏逗号 `,`，把 argon2 参数 `m=65536,t=3,p=2` 在逗号处截断，导致负载用户登录全部 401。已补逗号并新增 `test_seed_hash_regex_keeps_full_argon2_params` 回归断言。
5. `SETUP-PROBE-CHAT` 对已返回摘要的 `post_chat_sse` 结果再次调用 `extract_sse_terminal` 导致恒 `terminal=None` 误报 FAIL。已改为读取 `p_res.get("terminal")`。
6. `mapped_url` 取 `docker compose port` 末行且只在 `start_stack` 解析一次，规则 A 重启 `api-target-b` 后旧映射端口不可达，造成 `readyz` 线程大量连死端口自旋（0 个真实 503 到达目标、采样 0 样本、抢占 GIL 影响检索流量）。现改为对已核验双 label 容器的 `docker inspect` `NetworkSettings.Ports` 读取权威回环映射，并在规则 A 重启后与 Phase C 开始前刷新 URL，`readyz_worker` 加 `0.2s` 退避。
7. `loop_search_zero` 单线程速率低于 `loop_search_rerank`，零命中比值（约 0.28–0.33）低于规则 `>0.5` 阈值，`WoodpeckerRetrievalZeroHitSpike` 无法触发。现改为 3 个并发零命中检索线程使稳态比值 >0.5。
8. `fixtures_ingest_tasks.sql` 窗口夹具 `finished_at = now()` 在写入 15m 时滑出窗口，早于 `RetrievalZeroHitSpike(for:15m)` 满足 `for`，导致 `IngestFailureBurst` 在收敛前到期掉回非 firing 触发 `flap_events` 失败。现 Phase C 存活期内由随 `stop_event` 停止的后台线程周期刷新本 marker 窗口内行的 `finished_at`（保持窗口计数 `failed=4/success=2` 与 2h 负对照语义不变），Phase C 结束立即停止，不影响 Phase D 清理。
9. `postgres-b` 原先在 Phase C 末尾（AM 等待与 Webhook 检查之前）unpause，`IngestMetricsStale` 恢复与 resolved Webhook 在 Phase D 开始观测前提前完成而漏配。现改为 Phase C 正常结束时保持暂停、Phase C 异常退出 `finally` 立即兜底 unpause，并在 Phase D 起点先取 firing 快照再 unpause `postgres-b`，使恢复与 resolved 通知完整落在 Phase D 观测窗口内。

补充（自测稳定性）：`webhook_receiver.py` 的 `ObsHTTPServer.request_queue_size` 由默认 `5` 调至 `128`，消除宿主机 Python 3.14 + WSL2 下 `test_concurrent_posts_and_reset`（16 线程 80 并发 POST）因 listen backlog 溢出偶发 `ConnectionResetError` 的问题；`codes == [200]*80` 等全部断言保持不变。

### 7.3 当前准出状态：仍为 Pending（待上游产品修复后统一原样复跑全链路）

- **已确认的本地验证**：本次提交后 `selftest.py` 在 `feat/obs-acceptance` 单分支以及 `dev + #22 + #23` 合并树上均实测 `OK`（19 个测试方法全部通过，离线自测不涉及 Docker L2 全链路重跑）。
- **链路与规则能力预验证（非正式准出证据）**：在本机真 Docker 上，在仅叠加本地临时队列初始化夹具（绕开下述产品缺陷）与上述工装修正的条件下，曾完整跑通 `run_ac10_l2.py` 主流程硬断言 PASS（11/11 规则 firing 且 firing Webhook 全部到达接收端且 Bearer 校验匹配、A/B 与关键业务 5 条 firing/resolved 延迟均在预算内、无双发、清理容器/卷/网络残留为 0）。这证明被测告警链路与 11 条规则本身具备端到端通过能力，但该临时 bootstrap 与本地补丁未作为正式准出依据。
- **剩余上游产品阻塞缺陷（未在本提交中规避或修改）**：`internal/worker/run.go` `collectQueueOnce` 调用 `GetQueueInfo("default")` 时未区分 `asynq.ErrQueueNotFound`（队列尚未因任何入队而创建），一律视为采集失败返回，导致全新空队列环境下 `woodpecker_queue_metrics_last_success_timestamp_seconds` 恒为 0，进而：
  1) 空闲健康系统上 `time() - last_success > 60` 持续成立而误报 `WoodpeckerQueueMetricsStale`；
  2) `run_ac10_l2.py` `run_rule_b` 前置断言 `ts_before > 0` 在原样产品上失败。
  本次正式提交**不**在测试工装里上传初始化任务掩盖该产品问题，保留测试对该前置条件的真实暴露。
- **准出纪律**：待后端修复 `collectQueueOnce` 的 `ErrQueueNotFound` 语义并合入目标分支后，在不打任何本地补丁的前提下于合并树上原样运行 `bash tests/obs/run_ac10_l2.sh`（含自测门禁、预检、全链路与强制清理），取得退出码 0 与完整归档后再将 AC-10 第二层标记为正式 PASS。
