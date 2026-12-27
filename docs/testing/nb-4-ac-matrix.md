# NB-4 测试与验收追溯矩阵（最终收口）

> 依据规格：`r2-feature-candidates-and-next-increment.md`（NB-4 推荐增量全文）§4.5（指标字典与归类优先级）、§4.6（告警规则与通知架构）、§4.7（AC-01～AC-14 Go/No-Go 门禁）、§4.8（角色分工与 PR 切分）。
> 仓库：`Rick-C173/woodpecker`；签核日期：**2026-12-27**。
> 本文是 NB-4 14 条 AC 的**最终状态追溯矩阵与签核记录**，替代 2026-12-26 初版准备矩阵及后续中间态的 Pending 描述（演进过程简要留痕见 §5.2，历史无 Docker 准备记录不再作为准出依据）。
> AC-09 独立复核检查表见同目录 [nb-4-ac09-review-checklist.md](nb-4-ac09-review-checklist.md)。

---

## 0. 最终结论摘要

**最终质量结论：14 条 AC 全部「通过」（通过 14 / 部分 0 / 不适用 0），签核通过，可进入发布评审。**

- 详细签核意见与签核纪律声明见本文 **[§7 签核结论（2026-12-27）](#7-签核结论2026-12-27)**。
- 每条 AC 的结论取值严格使用枚举：`通过`、`部分`、`不适用`。本次没有用「不适用」豁免任何 AC；凡存在尚未闭环的非阻断风险（如 `IngestFailureBurst` 多副本 `sum` 门限放大、AC-06 序列预算余量、`e2e smoke` 前端冻结基线失败、`ALERT_WEBHOOK_TIMEOUT` 版本限制，以及核对发现的分支文档回流与 CI 自动化接入跟踪项）均**逐条照实写入残留风险**，不因结论为「通过」而省略。

---

## 1. 验收基线、PR/CI 证据与环境索引（2026-12-27 核对）

### 1.1 PR 与分支合入事实（经 GitHub API 与本地 git 核对）

| PR / 分支 | 内容 | 合并状态与目标分支 | 链接 |
|---|---|---|---|
| `origin/dev` | NB-4 后端与监控/测试工装合并后的 dev 基线 | tip = `6450ee2198da53890b19f63cc444489c0c153c56`（含 PR #22～#28、#23） | — |
| `origin/main` | `dev→main` 合并（PR #20）与 AC-14 文档修复（PR #29） | tip = `6bace8d0a73553764108b54616afd0fe6a922377` | — |
| PR #22 | WP-D / PR-5：11 条告警规则与 `alerts_test.yml`、Prometheus `alerting` 接线、Alertmanager 渲染脚本与单测、监控回环绑定、19 面板看板、runbook/README/CHANGELOG | 已合并到 `dev`（head `b8c70d55`） | https://github.com/Rick-C173/woodpecker/pull/22 |
| PR #23 | Qa 初版：AC 追溯矩阵、AC-09 独立复核清单、`tests/obs/` AC-10 第二层工具 | 已合并到 `dev` | https://github.com/Rick-C173/woodpecker/pull/23 |
| PR #24 | PR-1 / WP-A：`stage_calls_total` 接线、`query_rewrite` 超时双计去重 | 已合并到 `dev` | https://github.com/Rick-C173/woodpecker/pull/24 |
| PR #25 | PR-2 / WP-B 前半：`rerank_step_total` 与 `retrieval_requests_total` | 已合并到 `dev` | https://github.com/Rick-C173/woodpecker/pull/25 |
| PR #26 | PR-3 / WP-B 后半：问答六终态、耗时直方图与引用重试计数 | 已合并到 `dev` | https://github.com/Rick-C173/woodpecker/pull/26 |
| PR #27 | PR-4 / WP-C：队列/DB 摄取采集器与新鲜度指标 | 已合并到 `dev` | https://github.com/Rick-C173/woodpecker/pull/27 |
| PR #28 | 修复 AC-10 暴露的真产品缺陷：`default` 队列未创建 `NOT_FOUND` 视为空队列正常采集（消除健康空闲时 `QueueMetricsStale` 误报） | 已合并到 `dev`（merge `e5f45cb`；修复提交 `54c9a50`） | https://github.com/Rick-C173/woodpecker/pull/28 |
| 工装修正提交 `8fa76fc` | 修复初版工具在合并树与 Linux/WSL2 真 Docker 下暴露的 9 项自测/工装修正（自测 fixture、权限、AM `timeout` 字段、argon2 哈希正则、SSE 解析、端口重解析、零命中流量配比、窗口防 flap、Phase D 恢复观测窗口） | 已在 `origin/dev` | https://github.com/Rick-C173/woodpecker/commit/8fa76fce57f66b6987ff1c1697e76b504bbab7f9 |
| PR #29 | AC-14 文档阻塞修复（仅改 `README.md` 与 `docs/runbook/observability-and-alerts.md`） | **已合并到 `main`**（2026-12-27T07:59:38Z，merge commit `6bace8d`）；**尚未回流 `origin/dev`** | https://github.com/Rick-C173/woodpecker/pull/29 |

### 1.2 CI 运行证据链接

| 对象 | `ci.yml` 6 个 job（`workflow-lint`、`lint`、`backend`、`postgres`、`race`、`web`）结果 | CI Run / 证据链接 | 备注 |
|---|---|---|---|
| `main` 并入后 CI run `52070294120` | **6/6 `completed` + `success`**（含真 PG `postgres` job） | https://github.com/Rick-C173/woodpecker/actions/runs/52070294120 | run `head_sha=8a88033c`，结论经 GitHub API 核对 |
| PR #22 CI | 6/6 `success` | https://github.com/Rick-C173/woodpecker/actions/runs/51935614330 | check-runs 结论经 GitHub API 核对 |
| PR #24 CI | 6/6 `success` | https://github.com/Rick-C173/woodpecker/actions/runs/51950044164 | 同上 |
| PR #25 CI | 6/6 `success` | https://github.com/Rick-C173/woodpecker/actions/runs/51951774932 | 同上 |
| PR #26 CI | 6/6 `success` | https://github.com/Rick-C173/woodpecker/actions/runs/51954837820 | 同上 |
| PR #27 CI | 6/6 `success` | https://github.com/Rick-C173/woodpecker/actions/runs/51957121504 | 同上 |
| PR #28 CI | 6/6 `success` | https://github.com/Rick-C173/woodpecker/actions/runs/52064852668 | 同上 |
| PR #29 CI（合入前检查） | **6/6 `completed` + `success`** | https://github.com/Rick-C173/woodpecker/actions/runs/52074923859 | head `7d31869`，check-runs API 核对 |
| PR #29 合入 `main` 后的新 CI run `52078349135` | 最后核对时 `in_progress`（**未作为已完成通过证据引用**） | https://github.com/Rick-C173/woodpecker/actions/runs/52078349135 | 以最终页面状态为准；本文绿证据用已完成的 `52070294120` 与 `52074923859` |
| `e2e.yml` `smoke`（PR #22、#24～#28 均触发） | `failure` | 例（PR #28）：https://github.com/Rick-C173/woodpecker/actions/runs/52064852636/job/160986001133 | **9 个基线失败，属前端冻结已知问题**（非 NB-4 引入；见 §4.2 残留风险 R-03） |

说明：`.github/workflows/ci.yml` 的 6 个检查均包含真实验证内容（`backend`：`go build`/`vet`/`go test ./...`、`swag init` 后 `git diff --exit-code -- docs/docs.go`、SQLite `integration`；`postgres`：`pgvector/pgvector:pg17` 容器 `services` 下 `TEST_DSN` 真库 `go test -tags=integration -p 1 -count=1 ./...`；`race`：关键共享状态包 `-race`）。详情见 [ci.yml](../../.github/workflows/ci.yml)。

### 1.3 验收执行环境汇总

| 验收面 | 实际环境 |
|---|---|
| AC-01～AC-08 后端主验证 | 本地真 **PostgreSQL 17.12 + pgvector + Redis 8** 全量验证 + 各 PR CI（PR #24～#28 `ci` 6/6 绿）+ 并入后 `main` CI run `52070294120` 6/6 绿（含 `postgres` 真 PG17 job） |
| AC-10 第二层（真 Docker L2） | 本机 Windows 11 + Docker Desktop 4.103.0（Engine 29.10.2）+ Docker Compose v5.8.1（WSL2 `Ubuntu-26.04` 集成可用）；PG17（`pgvector/pgvector:pg17`）+ Redis 8（`redis:8-alpine`）+ Prometheus `v2.55.1` + Alertmanager `v0.27.0` + Grafana `11.3.0`；`COMPOSE_PROJECT_NAME` 为合规隔离名 `wp-r1-obs-*` |
| AC-09 / AC-11 原生与离线工具 | 与 compose 同版本的官方原生二进制 `promtool`/`prometheus` `v2.55.1`、`alertmanager`/`amtool` `v0.27.0`；Python 3 标准库 `unittest`；GNU Make 4.4.1；Alertmanager 镜像与 Prometheus 镜像均固定 manifest digest（记录于 [PR #22](https://github.com/Rick-C173/woodpecker/pull/22)） |
| AC-12 / AC-13 容器级验证 | AC-10 同轮真 Docker 栈内完成容器端口绑定、Grafana 容器 API 与看板数据源验证，另有 PR #22 离线/原生验证 |

### 1.4 证据文件与本地归档说明

- **入库证据**：本矩阵给出的所有仓库文件相对链接均指向本分支真实存在的文件（提交前已脚本逐个校验）。
- **本地运行归档（未入 Git）**：AC-10 与 AC-14 真 Docker 运行的产物文件（`tests/obs/artifacts/<project>-<UTC时间戳>/` 下的 `summary.json`、`report.md`、`webhook_records.json`、`webhook_records.jsonl`、`prometheus_alerts.json`、`alertmanager_alerts.json` 等）位于执行验收的机器本地目录。按 [tests/obs/.gitignore](../../tests/obs/.gitignore) 设计不入库（避免秘密/大体积日志入库），按工具策略保留 14 天；关键实测数值与状态已完整记录于本文件 §2 与 §5。
- **证据来源区分**：GitHub PR/CI 状态、合入目标分支、commit SHA、仓库文件 diff 均由本机直接调用 GitHub API / `git` 核对；本机 Docker 全链路耗时与延迟、后端真 PG17.12+Redis 8 验收结论、序列预算实测值（357/400）、AC-14 复跑数值与歧义清单为 QA 团队最终验收回传数据，本文原样如实引用并标注。

---

## 2. 14 条 AC 最终追溯矩阵

### 2.0 最终追溯总表

| AC | 结论 | 验证手段与关键结果 | 证据文件与 CI/PR 链接 | 残留风险（摘要；详见各小节与 §4.2） |
|---|---|---|---|---|
| AC-01 | **通过** | NB-4 各 PR 对受保护路径 diff 全空；swag 生成零漂移门禁绿；SSE JSON 形状与回归测试通过；后端真 PG17.12+Redis 8 全量验证通过 | [ci.yml](../../.github/workflows/ci.yml)、[qa_terminal_test.go](../../internal/service/qa_terminal_test.go)、[chat_sse_regression_test.go](../../internal/service/chat_sse_regression_test.go)；[main CI 52070294120](https://github.com/Rick-C173/woodpecker/actions/runs/52070294120)、PR [#24](https://github.com/Rick-C173/woodpecker/pull/24)～[#28](https://github.com/Rick-C173/woodpecker/pull/28) | 独立 `tests/apie2e` 目录未建，SSE 对拍由 Go 契约/回归测试覆盖；相对早期基线 `migrations/` 增量来自非 NB-4 的 PR #21 |
| AC-02 | **通过** | 既有 7 族与声明 label 兼容测试、跨轮隔离与 `-count=2`/`-race` 验证通过（本地 + CI） | [ac06_cardinality_test.go](../../internal/metrics/ac06_cardinality_test.go)、[metrics_isolation_test.go](../../internal/metrics/metrics_isolation_test.go)、[metrics_test.go](../../internal/metrics/metrics_test.go)、[ci.yml](../../.github/workflows/ci.yml)（`backend`/`postgres`/`race`） | CI `race` job 包列表未单列 `./internal/metrics`（跟踪项 R-09） |
| AC-03 | **通过** | `stage_calls_total` 各阶段每次计一次、`query_rewrite` 缓存命中不计与超时去重、混合检索结果计数单测与真 PG 全量验证通过 | [stage_calls_test.go](../../internal/service/stage_calls_test.go)、[stage_calls_test.go](../../internal/metrics/stage_calls_test.go)、[query_rewrite_test.go](../../internal/service/query_rewrite_test.go)、[llm/stage_calls_test.go](../../internal/llm/stage_calls_test.go)；PR [#24](https://github.com/Rick-C173/woodpecker/pull/24)、[main CI](https://github.com/Rick-C173/woodpecker/actions/runs/52070294120) | `stage_calls` 不含缓存命中的口径需持续在文档/看板说明（已写入 runbook/CHANGELOG） |
| AC-04 | **通过** | 六终态互斥、`code` 白名单与配对、`OTHER` 兜底、断连并发不漏记、保存失败不计成功、引用重试计数与 SSE JSON 不变测试在真 PG 与 CI 通过（判据模型见 §3） | [qa_terminal_test.go](../../internal/service/qa_terminal_test.go)、[qa_terminal_it_test.go](../../internal/service/qa_terminal_it_test.go)、[qa_terminal_mutex_test.go](../../internal/service/qa_terminal_mutex_test.go)、[qa_terminal_save_fail_test.go](../../internal/service/qa_terminal_save_fail_test.go)、[metrics/qa_terminal_test.go](../../internal/metrics/qa_terminal_test.go)；PR [#26](https://github.com/Rick-C173/woodpecker/pull/26) | 真实业务黑盒重负载下终态时序分布依赖持续观测（AC-10 已做并行链路验证） |
| AC-05 | **通过** | 检索四结果 × `search_page`/`chat` 两 `source` 与 rerank 三态正交测试、真 PG 混合检索 IT 通过 | [retrieval_sli_test.go](../../internal/service/retrieval_sli_test.go)、[retrieval_sli_it_test.go](../../internal/service/retrieval_sli_it_test.go)、[metrics/retrieval_sli_test.go](../../internal/metrics/retrieval_sli_test.go)；PR [#25](https://github.com/Rick-C173/woodpecker/pull/25) | `zero_after_rerank_filter` 等分桶在低频场景需靠周期流量维持看板非空 |
| AC-06 | **通过** | 全枚举标签/配对基数测试、序列预算实测 **357 / 400（<400）**、哨兵脱敏检查通过 | [ac06_cardinality_test.go](../../internal/metrics/ac06_cardinality_test.go)、[stage_calls_test.go](../../internal/metrics/stage_calls_test.go)、[qa_terminal_test.go](../../internal/metrics/qa_terminal_test.go)；AC-10 Bearer/脱敏检查 | **357/400 余量仅 43 条（R-02）**，后续新增标签枚举/桶数须复测 |
| AC-07 | **通过** | 模式范围装配测试、队列/DB 采集快照与 AC-07 真 PG 夹具 IT、真 PG17.12+Redis 8 全量验证与 CI 通过 | [metrics_collector_test.go](../../internal/worker/metrics_collector_test.go)、[ingest_metrics_it_test.go](../../internal/worker/ingest_metrics_it_test.go)、[metrics_collectors_test.go](../../cmd/server/metrics_collectors_test.go)、[fixtures_ingest_tasks.sql](../../tests/obs/fixtures_ingest_tasks.sql)；PR [#27](https://github.com/Rick-C173/woodpecker/pull/27) | **`IngestFailureBurst` 多副本 `sum` 门限放大（R-01 / `OBS-RISK-04`）** |
| AC-08 | **通过** | 采集失败冻结全部 gauges 与时间戳、恢复后刷新、模式生命周期与空队列 `NOT_FOUND` 区分测试通过；AC-10 真链路 Stale 触发/恢复通过 | [metrics_collector_test.go](../../internal/worker/metrics_collector_test.go)、[queue_notfound_test.go](../../internal/worker/queue_notfound_test.go)、[metrics_collectors_test.go](../../cmd/server/metrics_collectors_test.go)；PR [#28](https://github.com/Rick-C173/woodpecker/pull/28)、AC-10 实测 | 规格 AC-08 的 100s/120s 注入时长文字临界问题以「保持故障至观测 firing」执行口径闭环（`OBS-RISK-03`） |
| AC-09 | **通过** | 原生 `promtool` v2.55.1（与 compose 同版本）：`check rules` 11 条 `SUCCESS`、`test rules` 40 组 108 断言 `SUCCESS`（约 3.3s）exit 0；变异负向验证 exit 1；AC-10 容器内 11/11 firing 交叉验证 | [alerts.yml](../../deploy/monitoring/alerts.yml)、[alerts_test.yml](../../deploy/monitoring/alerts_test.yml)、[Makefile](../../Makefile)（`monitoring-test`）、[nb-4-ac09-review-checklist.md](nb-4-ac09-review-checklist.md)；[PR #22 正文 §3](https://github.com/Rick-C173/woodpecker/pull/22) | `make monitoring-test` 尚未作为自动步骤接入 CI（跟踪项 R-08） |
| AC-10 | **通过** | 本机 Docker、**零本地补丁**、官方 `tests/obs/run_ac10_l2.sh` 原样执行：exit 0、`overall_status=PASS`、**27 项硬断言全过**；11/11 firing、11/11 Webhook 到达、Bearer 21/21；5/5 关键业务 firing+resolved；清理残留 0；全流程 22m25s | 脚本与归档位置见 §2.10、§5.1；工具来源 PR [#23](https://github.com/Rick-C173/woodpecker/pull/23)、修正 commit [`8fa76fc`](https://github.com/Rick-C173/woodpecker/commit/8fa76fce57f66b6987ff1c1697e76b504bbab7f9)、前置产品修复 PR [#28](https://github.com/Rick-C173/woodpecker/pull/28) | 本地证据目录按 `.gitignore` 策略未入库（保留 14 天）；`IngestFailureBurst` 多副本风险同 R-01 |
| AC-11 | **通过** | 渲染脚本单测 9/9；原生 `alertmanager` v0.27.0 加载、权限 0700/0600、ignore、状态接口不含 token、Webhook firing/resolved Bearer 精确匹配；AC-10 容器内 Bearer 21/21 覆盖 | [render_alertmanager_config.py](../../scripts/deploy/render_alertmanager_config.py)、[test_render_alertmanager_config.py](../../scripts/deploy/test_render_alertmanager_config.py)、[Makefile](../../Makefile)、[alertmanager.example.yml](../../deploy/monitoring/alertmanager.example.yml)；[PR #22 正文 §4](https://github.com/Rick-C173/woodpecker/pull/22) | **`ALERT_WEBHOOK_TIMEOUT` 在 AM v0.27.0 不支持（R-04）** |
| AC-12 | **通过** | 默认回环绑定离线解析与原生非回环拒绝验证通过；容器级端口绑定与 `METRICS_ALLOW_CIDRS` 抓取在 AC-10 轮验证；Grafana 密码预检门禁通过 | [docker-compose.monitoring.yml](../../docker-compose.monitoring.yml)、[metrics_collector_test.go](../../internal/worker/metrics_collector_test.go)、[test_render_alertmanager_config.py](../../scripts/deploy/test_render_alertmanager_config.py)；[PR #22 正文 §5](https://github.com/Rick-C173/woodpecker/pull/22)、AC-10 | 临时 `PROMETHEUS_BIND=0.0.0.0` 公网绑定破坏性演练未在共享环境重复做（跟踪项 R-10） |
| AC-13 | **通过** | 看板 19 面板（≥12）覆盖全部 7 类视图；原生 Prometheus `/api/v1/query` 23/23 HTTP 200 `status="success"`；AC-10/AC-14 真业务栈 Grafana API 与面板数据验证通过 | [woodpecker.json](../../deploy/monitoring/grafana/dashboards/woodpecker.json)、[provisioning](../../deploy/monitoring/grafana/provisioning/dashboards/woodpecker.yml)；[PR #22 正文 §6](https://github.com/Rick-C173/woodpecker/pull/22)、AC-10/AC-14 实测 | AC-14 复跑中 19 面板有 17 个呈现实测数据，另 2 个面板需按具体业务触发场景确认（跟踪项 R-11） |
| AC-14 | **通过** | 原文档 6 项阻塞由 PR #29 修复（仅 README + runbook）；修后从零只读文档复测通过：14.1s 起栈、19 面板 17 有数据、手动告警 30.6s/61.1s、真实规则 104s/58.1s、总耗时 48m、清理与基线精确一致；CI 6/6 绿 | [README.md](../../README.md)（`dev` 分支当前为修前版本，修后版在 `main`）、[observability-and-alerts.md](../../docs/runbook/observability-and-alerts.md)、[CHANGELOG.md](../../CHANGELOG.md)；[PR #29](https://github.com/Rick-C173/woodpecker/pull/29)、[PR #29 CI](https://github.com/Rick-C173/woodpecker/actions/runs/52074923859)、[main CI 52070294120](https://github.com/Rick-C173/woodpecker/actions/runs/52070294120) | **PR #29 在 `main` 未回流 `dev`（R-05）**；11 项非阻塞歧义、`e2e smoke` 9 个基线失败（R-06 / R-03） |

> 注：上表中指向 [README.md](../../README.md) 与 [observability-and-alerts.md](../../docs/runbook/observability-and-alerts.md) 的相对链接在本分支（`origin/dev` 切出）真实存在（因此链接检查有效），但 PR #29 的最新修订内容目前在 `origin/main`（见 AC-14 详卡说明）。审阅修后正文请直接打开 https://github.com/Rick-C173/woodpecker/blob/main/README.md 与 https://github.com/Rick-C173/woodpecker/blob/main/docs/runbook/observability-and-alerts.md 。

---

### 2.1 AC-01
- **结论**：**通过**
- **验证环境与前置条件**：验收环境为本地真 PG17.12 + pgvector + Redis 8 与 GitHub CI（Go 1.27）。
- **验证步骤与实测结果**：
  - 执行 `git diff` 核对受保护路径：NB-4 全部 PR 合入 `dev` 的 merge commit（`5f71ab4`、`f199de7`、`4b51f76`、`1d395c9`、`e5f45cb`、`55068f1`、`6450ee2`）对 `web/`、`migrations/`、`docs/docs.go`、`internal/testdb/schema_sqlite.sql` 的 first-parent diff 经脚本逐个检查均为空（`[]`）。整个 `d322313..origin/dev` 范围内 `web/`、`docs/docs.go`、`internal/testdb/schema_sqlite.sql` 差异也为 0。
  - CI `backend` job 执行 `swag@v1.16.6 init -g cmd/server/main.go -o docs --parseInternal` 后 `git diff --exit-code -- docs/docs.go`，PR #24～#28 与 main CI run `52070294120` 全部通过（exit 0）。
  - SSE 契约不变验证：`TestQATerminalSSEJSONShapeUnchanged` 与 SSE 回归测试、问答测试在后端全量验证与 CI（`go test ./...` 及 `-tags=integration`）中通过；本地真 PG17.12+pgvector+Redis 8 全量验证通过。
- **证据文件与 CI/PR 链接**：
  - [ci.yml](../../.github/workflows/ci.yml)（`backend` job 的 swag diff 门禁与集成测试步骤）
  - [qa_terminal_test.go](../../internal/service/qa_terminal_test.go)（`TestQATerminalSSEJSONShapeUnchanged`）
  - [chat_sse_regression_test.go](../../internal/service/chat_sse_regression_test.go)、[chat_test.go](../../internal/service/chat_test.go)
  - CI 证据：[PR #24](https://github.com/Rick-C173/woodpecker/pull/24)～[PR #28](https://github.com/Rick-C173/woodpecker/pull/28) CI 6/6 绿（各 run 链接见 §1.2）、[main CI run 52070294120](https://github.com/Rick-C173/woodpecker/actions/runs/52070294120)
- **残留风险**：① 规格提到的独立 `tests/apie2e` 目录在 `origin/dev` 未单独建立（R1 E-04 未以该目录落地），SSE 业务不变性由 `TestQATerminalSSEJSONShapeUnchanged` 与既有 SSE 回归测试在真 PG 与 CI 中覆盖，验收判据实质满足；② 相对早期切出点 `d322313`，`migrations/` 目录有两处文件变化（`migrations/schema_0006_source_url_and_auth_source.up.sql` 与 `migrations/migrations_test.go`），经提交溯源确认来自非 NB-4 的后端修复 [PR #21](https://github.com/Rick-C173/woodpecker/pull/21)（commit `0d43e80`），所有 NB-4 PR 自身对 `migrations/` 均为零改动。

### 2.2 AC-02
- **结论**：**通过**
- **验证环境与前置条件**：本地真 PG17.12 + Redis 8 与 Go 1.27（带 CGO/race 环境）+ GitHub CI。
- **验证步骤与实测结果**：
  - 核对既有 7 个指标族名称与声明 label 键集合：由 [ac06_cardinality_test.go](../../internal/metrics/ac06_cardinality_test.go) 的 `TestAC06AllNewMetricsCardinalityAndLegacy7Compatibility` 与新标签保护测试覆盖，label 键未发生不兼容变更。
  - `go test -count=2` 跨轮隔离：`metrics_isolation_test.go`（`TestMetricsCasesAreIsolatedAcrossRuns`）、`stage_calls_test.go`（`TestStageCallDeltaIsolationAcrossRounds`）验证用例间无注册表污染；本地真 PG17.12+Redis 8 全量测试与各 PR CI `backend`/`postgres`（`-count=1`）全绿。
  - `race` 检测：CI `race` job（`go test -race -count=1`）在 PR #24～#28 与 `main` run `52070294120` 全部 `success`；本地验收全量验证通过。
- **证据文件与 CI/PR 链接**：
  - [metrics_isolation_test.go](../../internal/metrics/metrics_isolation_test.go)、[metrics_test.go](../../internal/metrics/metrics_test.go)、[ac06_cardinality_test.go](../../internal/metrics/ac06_cardinality_test.go)、[metrics_delta_test.go](../../internal/service/metrics_delta_test.go)
  - CI 链接：§1.2 中 PR #24～#28 的 CI run（各 6/6 `success`）与 [main CI run 52070294120](https://github.com/Rick-C173/woodpecker/actions/runs/52070294120)
  - [stage_calls_test.go](../../internal/metrics/stage_calls_test.go)（含 `TestStageCallDeltaIsolationAcrossRounds` 跨轮增量隔离断言）
- **残留风险**：CI `race` job 的显式包列表当前为 `./internal/service ./internal/worker ./internal/middleware ./internal/mcpserver`，未显式单列 `./internal/metrics`（`service`/`worker` 会间接编译引用指标包，但直接测 `internal/metrics` 包的竞态需靠该包显式入列表更稳妥；见跟踪项 R-09）。

### 2.3 AC-03
- **结论**：**通过**
- **验证环境与前置条件**：本地真 PG17.12 + Redis 8 全量环境（fake/stub 模型提供方与可控计时）+ CI `backend`/`postgres`/`race`。
- **验证步骤与实测结果**：
  - `llm_chat` 五种终态流场景（两段流成功、建流 500 错误、非空 delta 后错误、首 token 前超时 timeout、手动取消 cancelled）在 `internal/service/stage_calls_test.go` 与 `internal/llm/stage_calls_test.go` 中逐场景断言各 `outcome` 增量恰 +1、其余不变；`stage_calls.go` 的 `TestStageCallLabelsAndCardinalityGuard`、`TestClassifyStageOutcome` 校验标签合法性。
  - `llm_embed` / `llm_rerank` 正常、HTTP 500、维度/条数不符、网络超时路径均有增量测试；`search_hybrid` 由 `TestStageCallsSearchHybrid` 覆盖非空/零命中/SQL 错误计数。
  - `query_rewrite`：`TestStageCallsQueryRewriteCacheAndSwitch` 与 `TestStageCallsQueryRewriteTimeoutDedup` 验证缓存命中增量为 0、缓存未命中计 1、单句与多轮超时各只计一次（`stage_calls_total{timeout}` 与旧 `stage_failures_total{reason="timeout"}` 均不双计）。
- **证据文件与 CI/PR 链接**：
  - [stage_calls_test.go](../../internal/service/stage_calls_test.go)、[stage_calls_test.go](../../internal/metrics/stage_calls_test.go)、[stage_calls_test.go](../../internal/llm/stage_calls_test.go)、[query_rewrite_test.go](../../internal/service/query_rewrite_test.go)、[query_rewrite_internal_test.go](../../internal/service/query_rewrite_internal_test.go)
  - 实现文件：[stage_calls.go](../../internal/metrics/stage_calls.go)
  - PR 与 CI：[PR #24](https://github.com/Rick-C173/woodpecker/pull/24)（CI run https://github.com/Rick-C173/woodpecker/actions/runs/51950044164 6/6 绿）、[main CI run 52070294120](https://github.com/Rick-C173/woodpecker/actions/runs/52070294120)
- **残留风险**：`stage_calls_total` 不包含 `query_rewrite` 缓存命中的语义属于业务口径设计（HELP 与 runbook 已注明），使用者按调用次数做容量规划时需知悉缓存未计入该指标。

### 2.4 AC-04
- **结论**：**通过**
- **验证环境与前置条件**：本地真 PG17.12 + pgvector + Redis 8（含真持久化与代际 fencing 校验）与 CI `postgres`/`backend`/`race`。
- **验证步骤与实测结果**：
  - 六终态（`grounded_done`/`uncited_done`/`zero_hit`/`partial`/`failed`/`cancelled`）与 `code` 白名单、`OTHER` 兜底由 `TestQATerminalSixOutcomesAndCodes` 和 `TestQATerminalCodeOTHERAndWhitelistScrape` 验证；`internal/metrics/qa_terminal_test.go` 的 `TestObserveTerminalWhitelistAndPairing` 强制只允许合法 `(outcome, code)` 配对（消除跨桶错配导致序列爆炸的风险）。
  - 互斥与前置拒绝：`qa_terminal_mutex_test.go`（`TestQATerminalConcurrentAskRejectedNotCounted`）验证前置拒绝/并发互斥拒绝不进入指标分母；保存失败不记成功由 `qa_terminal_save_fail_test.go`（`TestQATerminalPersistFailureNotCountedAsSuccess`）覆盖。
  - 断连与真实持久化：`TestQATerminalConcurrentDisconnectStress`（并发断连压测）与真 PG IT `qa_terminal_it_test.go`（`TestQATerminalRealPGPersistenceAndFencing`）在本地真 PG17.12+Redis 8 全量验证和 CI `postgres` 真库 job 中全部通过；引用重试与 `regenerate`/`continue` 由 `TestQATerminalCitationRetryAndRegenerateContinue` 覆盖；SSE JSON 形状不变由 `TestQATerminalSSEJSONShapeUnchanged` 保证（对应 §3 模型）。
- **证据文件与 CI/PR 链接**：
  - [qa_terminal_test.go](../../internal/service/qa_terminal_test.go)、[qa_terminal_it_test.go](../../internal/service/qa_terminal_it_test.go)、[qa_terminal_mutex_test.go](../../internal/service/qa_terminal_mutex_test.go)、[qa_terminal_save_fail_test.go](../../internal/service/qa_terminal_save_fail_test.go)
  - [qa_terminal.go](../../internal/metrics/qa_terminal.go)、[metrics/qa_terminal_test.go](../../internal/metrics/qa_terminal_test.go)、[chat_terminal.go](../../internal/service/chat_terminal.go)
  - 本文 §3 可执行分类模型与逐场景断言卡；PR [#26](https://github.com/Rick-C173/woodpecker/pull/26)、[PR #26 CI run](https://github.com/Rick-C173/woodpecker/actions/runs/51954837820)、[main CI run 52070294120](https://github.com/Rick-C173/woodpecker/actions/runs/52070294120)
- **残留风险**：指标层验证了终态单次计数、白名单与持久化一致性；生产长期运行中真实用户网络与模型波动下的各 `outcome` 分布需在上线后结合 `WoodpeckerQABusinessFailure` 告警与 Grafana 看板持续观察。

### 2.5 AC-05
- **结论**：**通过**
- **验证环境与前置条件**：本地真 PG17.12（pgvector + pg_trgm 真实混合检索）+ Redis 8 与可控 rerank 桩；CI `postgres` 真库 job。
- **验证步骤与实测结果**：
  - 检索四结果与两入口：`TestRetrievalRequestsFourResultsAndSources` 验证 `nonzero`、`zero_raw_candidates`、`zero_after_rerank_filter`、`error` 四个 `result` 桶与 `source`（`search_page`/`chat`）标签映射；真 PG 集成测试 `retrieval_sli_it_test.go` 的 `TestRetrievalSLIRealDB` 在真 PG 混合检索 SQL 上验证结果分桶。
  - Rerank 三态：`TestRerankStepThreeOutcomes` 覆盖 `applied`/`unconfigured`/`failed`；`TestRerankStepAllNegInfFallsBackFailed` 验证异常分数回退记 `failed`；指标层 `TestRerankStepAndRetrievalRequestGuards` 校验标签白名单，确保 `unconfigured` 不混入 `WoodpeckerRerankDegraded` 的分子分母（与 AC-09 G1 联动）。
- **证据文件与 CI/PR 链接**：
  - [retrieval_sli_test.go](../../internal/service/retrieval_sli_test.go)、[retrieval_sli_it_test.go](../../internal/service/retrieval_sli_it_test.go)、[retrieval_sli_test.go](../../internal/metrics/retrieval_sli_test.go)、[retrieval_sli.go](../../internal/metrics/retrieval_sli.go)
  - PR [#25](https://github.com/Rick-C173/woodpecker/pull/25)、[PR #25 CI run](https://github.com/Rick-C173/woodpecker/actions/runs/51951774932)（6/6 绿）、[main CI run 52070294120](https://github.com/Rick-C173/woodpecker/actions/runs/52070294120)
- **残留风险**：`zero_raw_candidates` 与 `zero_after_rerank_filter` 等检索细分桶在日常低流量时段可能无新样本，Grafana 面板在无流量时呈空值/零值属正常指标语义（已在 AC-13/AC-14 看板验证中区分）。

### 2.6 AC-06
- **结论**：**通过**
- **验证环境与前置条件**：全枚举标签组合压测环境 + 本地真 PG/Redis 业务流量 + AC-10/PR #22 的 Prometheus/Alertmanager 运行环境。
- **验证步骤与实测结果**：
  - 基数与枚举边界测试：`internal/metrics/ac06_cardinality_test.go` 与 `stage_calls_test.go`、`qa_terminal_test.go` 的标签/配对守卫在 CI 中持续通过。
  - 序列预算实测：在跑过业务与告警场景后统计新增指标全部时间序列（含 histogram `_bucket`/`_count`/`_sum`），实测总序列数为 **357 / 400**，满足规格硬门禁 **< 400**。
  - 敏感信息防泄露：`code` 白名单 + `OTHER` 映射确保 `err.Error()` 原文不进入标签；AC-06 哨兵与 AC-10/AC-11 中的 Bearer token、特殊字符凭据检查均验证未出现在指标、Webhook 记录、状态接口、容器日志和 Git 跟踪文件中。
- **证据文件与 CI/PR 链接**：
  - [ac06_cardinality_test.go](../../internal/metrics/ac06_cardinality_test.go)、[stage_calls_test.go](../../internal/metrics/stage_calls_test.go)、[qa_terminal_test.go](../../internal/metrics/qa_terminal_test.go)
  - [webhook_receiver.py](../../tests/obs/webhook_receiver.py)（AC-10 接收端 token 脱敏与记录校验）、[test_render_alertmanager_config.py](../../scripts/deploy/test_render_alertmanager_config.py)
  - AC-10 归档摘要（`summary.json` 本地归档）；PR [#22](https://github.com/Rick-C173/woodpecker/pull/22)、PR [#24](https://github.com/Rick-C173/woodpecker/pull/24)
- **残留风险**：**序列预算余量仅 43 条（357/400，见正式残留风险 R-02）**：当前满足 `<400`，但若后续扩展 `code` 白名单、增加 histogram 桶或引入新的低基数标签枚举，可能迅速顶破 400。后续任何指标标签/桶调整必须重跑全枚举峰值统计并更新 `ac06_cardinality_test.go` 的预算断言。

### 2.7 AC-07
- **结论**：**通过**
- **验证环境与前置条件**：本地真 PG17.12 + pgvector + Redis 8 与 AC-10 隔离 Docker 监控栈；Go 1.27。
- **验证步骤与实测结果**：
  - 模式范围：`TestStartAPIMetricsCollectorsModeScopeAndLifecycle` 校验 `--mode=all`/`--mode=api` 与 `--mode=worker` 下采集器启动与生命周期归属正确。
  - 采集器快照与夹具对拍：`metrics_collector_test.go` 中 `TestIngestCollectorAC07SnapshotAndFreshness`、`TestIngestCollectorCOALESCEAndWindowBoundaries` 验证窗口 gauge、COALESCE 年龄与 15m 窗口边界；真 PG IT `ingest_metrics_it_test.go`（`TestIngestCollectorRealPGFixtures`）使用 [fixtures_ingest_tasks.sql](../../tests/obs/fixtures_ingest_tasks.sql) 真 PG 夹具对拍。
  - 多副本与队列 gauge：`TestQueueCollectorFreshnessAtomicityAndWorkersOnline` 与 `TestIngestCollectorMultiAPISnapshotNotSummed` 验证队列五个 `state`/`workers_online` 原子刷新以及进程内窗口 gauge 不因多副本重复累加；本地真 PG17.12+Redis 8 全量验证通过。
- **证据文件与 CI/PR 链接**：
  - [metrics_collector_test.go](../../internal/worker/metrics_collector_test.go)、[ingest_metrics_it_test.go](../../internal/worker/ingest_metrics_it_test.go)、[metrics_collectors_test.go](../../cmd/server/metrics_collectors_test.go)、[metrics_collectors.go](../../cmd/server/metrics_collectors.go)
  - [fixtures_ingest_tasks.sql](../../tests/obs/fixtures_ingest_tasks.sql)、[queue_ingest_sli_test.go](../../internal/metrics/queue_ingest_sli_test.go)、[queue_ingest_sli.go](../../internal/metrics/queue_ingest_sli.go)
  - PR [#27](https://github.com/Rick-C173/woodpecker/pull/27)、[PR #27 CI run](https://github.com/Rick-C173/woodpecker/actions/runs/51957121504)、[main CI run 52070294120](https://github.com/Rick-C173/woodpecker/actions/runs/52070294120)
- **残留风险**：**`WoodpeckerIngestFailureBurst` 多副本 `sum` 门限放大（`OBS-RISK-04` / 正式残留风险 R-01）**：规则公式保持规格原文未改（含 `sum(failed) >= 3`），在多 API 副本抓取共享 DB 的场景下 `sum` 会把各副本相同的窗口计数相加，放大绝对失败数下限（而比值不变）。单副本/单进程进程内不重复累加已由 `TestIngestCollectorMultiAPISnapshotNotSummed` 验证，跨进程 PromQL `sum` 放大属规则聚合口径问题，需 Ops/Arc 后续评审处理。

### 2.8 AC-08
- **结论**：**通过**
- **验证环境与前置条件**：本地真 PG17.12 + Redis 8（含真实停机/恢复测试）+ AC-10 容器内 Redis 网络阻断与 `postgres-b` 暂停全链路。
- **验证步骤与实测结果**：
  - 队列新鲜度原子性与故障冻结：`TestQueueCollectorFreshnessAtomicityAndWorkersOnline`、miniredis 故障恢复测试及 `TestIngestCollectorFailureFreezesAllGaugesAndTimestamp` 验证采集失败时 `last_success` 严格保持前值、队列 gauges 不伪造成 0，恢复后下一轮成功采集刷新时间戳。
  - 空队列 `NOT_FOUND` 语义修复（PR #28）：`queue_notfound_test.go` 验证空 Redis 首轮即成功刷新时间戳（消除空闲误报）、11 种真实连接/超时/权限错误仍判失败不刷新，并经 AC-10 原样全链路验证。
  - 真链路告警恢复：AC-10 中 `WoodpeckerQueueMetricsStale` firing 113.8s、resolved 9.6s；DB 采集故障 `WoodpeckerIngestMetricsStale` 在 Phase C 触发并在 Phase D 恢复且收到 resolved（AC-10 27 项硬断言全过）。
- **证据文件与 CI/PR 链接**：
  - [metrics_collector_test.go](../../internal/worker/metrics_collector_test.go)、[queue_notfound_test.go](../../internal/worker/queue_notfound_test.go)、[metrics_collectors_test.go](../../cmd/server/metrics_collectors_test.go)
  - PR [#28](https://github.com/Rick-C173/woodpecker/pull/28)、修复 commit [`54c9a50`](https://github.com/Rick-C173/woodpecker/commit/54c9a50e73832cb62b3fceb031db241624d61efb)、[PR #28 CI run](https://github.com/Rick-C173/woodpecker/actions/runs/52064852668)
  - AC-10 本地归档 `summary.json`/`report.md`（数值见 §5.1）
- **残留风险**：规格 AC-08 文字中的「100 秒 DB 故障」「120 秒 Redis 阻断」与 `阈值 + for` 最小触发时长存在临界关系（`OBS-RISK-03`）；本次实测以「保持故障直至 Prometheus 观测到 firing 再恢复」方式执行通过。建议后续规格文字勘误，避免后人机械 sleep 固定秒数造成偶发未触发。

### 2.9 AC-09
- **结论**：**通过**
- **验证环境与前置条件**：原生 `promtool` v2.55.1（与 compose 默认 Prometheus `v2.55.1` 同版本，镜像固定 digest 记录于 PR #22）+ AC-10 容器内 Prometheus。
- **验证步骤与实测结果**：
  - `promtool check rules deploy/monitoring/alerts.yml` → 输出 `SUCCESS: 11 rules found`，退出码 0；`promtool test rules deploy/monitoring/alerts_test.yml` → 输出 `SUCCESS`，退出码 0（实测约 3.3s）；`check config` 检查 `prometheus.yml` 语法与规则加载也通过。
  - 测试覆盖：[alerts_test.yml](../../deploy/monitoring/alerts_test.yml) 共 **40 个命名测试组、108 个断言点**，11 条规则每条 3～5 个独立命名测试组，全部具备「阈值内/等阈值超过 `for` 仍不 firing」「越阈值但持续 `< for` 不 firing」「达到/略超 `for` 时 firing 且 `alertname`、`severity`、非空 `summary`/`description` 精确匹配」三类断言；§4.7 五组专项边界全部覆盖（含双队列 `max` 而非 `sum` 等附加检查）。
  - 非空转验证：将 `RerankDegraded` 阈值篡改为 `> 0.9` 或将 `HTTP5xx` `severity` 篡改为 `warning` 后 `promtool test rules` 均返回 **exit 1**（证明测试确实连上规则并能在改错时变红，非空转通过）。
  - 端到端交叉覆盖：AC-10 在真实 Prometheus 容器中原样加载正式 `alerts.yml`，11/11 规则实际触发 firing 并通过真实 Alertmanager 到达 Webhook 接收端。
- **证据文件与 CI/PR 链接**：
  - [alerts.yml](../../deploy/monitoring/alerts.yml)、[alerts_test.yml](../../deploy/monitoring/alerts_test.yml)、[prometheus.yml](../../deploy/monitoring/prometheus.yml)
  - [Makefile](../../Makefile)（`monitoring-test` 目标：渲染单测 + `promtool check config`/`check rules`/`test rules`，无 `continue-on-error` 或自动重跑）
  - 独立复核清单：[nb-4-ac09-review-checklist.md](nb-4-ac09-review-checklist.md)；详细原生执行记录见 [PR #22 正文 §3](https://github.com/Rick-C173/woodpecker/pull/22)
- **残留风险**：`promtool test rules` 目前通过 `make monitoring-test` 提供但**尚未作为自动步骤写入 [.github/workflows/ci.yml](../../.github/workflows/ci.yml)**（PR #22 遵循不越范围原则未改 `.github/`）。规则或测试后续修改若未主动跑 `make monitoring-test`，存在回归不被 CI 自动拦截的风险（跟踪项 R-08）。

### 2.10 AC-10
- **结论**：**通过**
- **验证环境与前置条件**：**本机 Docker 真环境、零本地补丁、官方 `tests/obs/run_ac10_l2.sh` 原样执行**（脚本 SHA 与工作区版本对应 `origin/dev` 合入 PR #28 后的代码树）。
- **验证步骤与实测结果**：
  - 总体结果：脚本退出码 **exit 0**，`summary.json` 的 `overall_status` = **`PASS`**，**27 项硬断言全部通过**。
  - 规则与通知链路：**11/11 规则在 Prometheus 实际 firing**，**11/11 规则 Webhook 到达接收端**，Alertmanager 侧 active 状态核验通过；接收记录中 **Bearer 鉴权校验 21/21 匹配**。
  - 关键业务恢复：**5/5 关键业务规则（`IngestFailureBurst`、`RerankDegraded`、`QABusinessFailure`、`RetrievalZeroHitSpike`、`LLMStageFailureRatio`）均完成 firing + resolved 闭环**，收到对应 resolved Webhook 通知。
  - 代表规则时延（均在规格预算内）：`WoodpeckerAPITargetDown` firing **65.9s**（预算 ≤150s）、resolved **3.4s**（预算 ≤120s）；`WoodpeckerQueueMetricsStale` firing **113.8s**（预算 ≤150s）、resolved **9.6s**（预算 ≤120s）。
  - 隔离与清理：Grafana 无双发规则、无双发告警；测试结束后强制清理执行完毕，容器/网络/命名卷**残留为 0**；**官方全流程耗时 22m25s**（在并行 `for:15m` 最长窗口与恢复观测预算内完成）。
  - 第一层检查覆盖：AC-09 promtool、渲染单测与 AC-06 标签测试已在 PR #22 原生/离线实跑与后端 CI 通过；后端 scrape 断言已由各 PR CI 真 PG 集成测试与本机 Docker 全链路（真实 server 容器抓取）覆盖。
- **证据文件与 CI/PR 链接**：
  - 执行入口与实现：[run_ac10_l2.sh](../../tests/obs/run_ac10_l2.sh)、[run_ac10_l2.py](../../tests/obs/run_ac10_l2.py)、[webhook_receiver.py](../../tests/obs/webhook_receiver.py)、[compose.obs.yml](../../tests/obs/compose.obs.yml)
  - 工具交付与演进来源：[PR #23](https://github.com/Rick-C173/woodpecker/pull/23)、工装修正 commit [`8fa76fc`](https://github.com/Rick-C173/woodpecker/commit/8fa76fce57f66b6987ff1c1697e76b504bbab7f9)、前置产品修复 [PR #28](https://github.com/Rick-C173/woodpecker/pull/28)
  - 本地产物（运行机本地归档，未入 Git，保留 14 天）：`tests/obs/artifacts/<project>-<UTC>/summary.json`、`report.md`、`webhook_records.json(.jsonl)`、`prometheus_alerts.json`、`alertmanager_alerts.json` 等（详见 §5.1）
- **残留风险**：① AC-10 本地产物目录按 `.gitignore` 设计不入库、保留 14 天，超期后历史明细以本文件记录的关键数值与脚本版本追溯；② `IngestFailureBurst` 在多 API 副本下的 `sum` 门限放大风险仍存在（同 R-01，本次拓扑已验证单目标规则链路正确）。

### 2.11 AC-11
- **结论**：**通过**
- **验证环境与前置条件**：渲染脚本单测与原生 `alertmanager` v0.27.0（PR #22 离线实跑）+ AC-10 真 Docker 容器内 Alertmanager 运行验证。
- **验证步骤与实测结果**：
  - 脚本与权限单测：`test_render_alertmanager_config.py` **9/9 通过**，覆盖正常渲染、特殊字符 token（`"`、`'`、`\`、`+/=:-`、中文、`%2B` 等）序列化往返、缺 URL 拒绝且不留半成品文件、显式禁用输出「未配置外部告警通知」且无 webhook URL、目录 `0700`/文件 `0600` 权限与旧 token 清理、`git check-ignore` 命中、`.env` 不做 shell 求值、`GRAFANA_ADMIN_PASSWORD` 占位拒绝。
  - 门禁顺序与防泄密：`env -i` 干净环境下缺 URL 或密码为 `CHANGE_ME` 时 `make monitoring-up` 非零退出且 `docker compose` 未被执行（Alertmanager 无半成品容器）；`.gitignore` 已含 `/.runtime/`。
  - 原生 Alertmanager 实跑：默认 `0700/0600` 权限产物加载无解析错误、`/-/healthy` 200、`/api/v2/status` 不含完整哨兵 token（URL 序列化为 `<secret>`）；真实投递告警收到 firing（默认 `group_wait:30s` 下 30.0s）与 resolved（`group_interval:1m` 下 60.0s）POST，`Authorization` Bearer 与实际 token 精确匹配；日志与 `git grep` 中哨兵为 0。
  - 容器级补充：AC-10 容器内 Alertmanager 通过 `credentials_file` 发送，接收端 **Bearer 21/21 匹配**，容器运行与挂载权限工作正常。
- **证据文件与 CI/PR 链接**：
  - [render_alertmanager_config.py](../../scripts/deploy/render_alertmanager_config.py)、[test_render_alertmanager_config.py](../../scripts/deploy/test_render_alertmanager_config.py)
  - [Makefile](../../Makefile)（`monitoring-render`/`monitoring-up` 前置依赖）、[alertmanager.example.yml](../../deploy/monitoring/alertmanager.example.yml)、[docker-compose.monitoring.yml](../../docker-compose.monitoring.yml)、[.gitignore](../../.gitignore)
  - [PR #22 正文 §4](https://github.com/Rick-C173/woodpecker/pull/22)；AC-10 Bearer 匹配记录（本地归档 `webhook_records.json`）
- **残留风险**：**`ALERT_WEBHOOK_TIMEOUT` 在 Alertmanager v0.27.0 不支持（正式残留风险 R-04）**：AM v0.27.0 的 `webhook_configs` 没有 `timeout` 字段（写入即被 `amtool` 拒绝：`field timeout not found`）。渲染脚本仅做时长格式校验并在 stdout 打印 `TIMEOUT_NOTE` 说明，单次出站超时实际由 Alertmanager 路由 `group_interval`/内部默认行为约束；已在 README/runbook/CHANGELOG 披露。运维侧不能将 `ALERT_WEBHOOK_TIMEOUT` 视为精确控制单次 HTTP 超时的有效旋钮。

### 2.12 AC-12
- **结论**：**通过**
- **验证环境与前置条件**：离线 compose 插值解析 + 原生进程回环/非回环绑定测试 + AC-10 真 Docker 容器端口绑定与抓取链路。
- **验证步骤与实测结果**：
  - 默认回环绑定：[docker-compose.monitoring.yml](../../docker-compose.monitoring.yml) 三个端口默认 `${PROMETHEUS_BIND:-127.0.0.1}`、`${GRAFANA_BIND:-127.0.0.1}`、`${ALERTMANAGER_BIND:-127.0.0.1}`，默认解析全部为 `127.0.0.1`；原生 `alertmanager` 绑回环时非回环内网地址连接失败、回环 200；**容器级端口绑定在 AC-10 轮验证通过**。
  - `GRAFANA_ADMIN_PASSWORD`：缺失时 Compose `:?` 与脚本预检拒绝，设为 `CHANGE_ME` 占位时脚本预检非零退出且不进入 `docker compose`（严格分支已落地，不是仅非空检查）。
  - `METRICS_ALLOW_CIDRS` 与 nginx 安全边界：后端配置/中间件与 nginx 模板逻辑未削弱（nginx `/api/v1/metrics` 仍 `return 404`）；`internal/metrics`/`internal/middleware` 测试通过；在 AC-10 精确放行测试内网网段后 Prometheus 容器持续抓取 `up=1`。
- **证据文件与 CI/PR 链接**：
  - [docker-compose.monitoring.yml](../../docker-compose.monitoring.yml)、[docker-compose.yml](../../docker-compose.yml)、[Makefile](../../Makefile)
  - [test_render_alertmanager_config.py](../../scripts/deploy/test_render_alertmanager_config.py)、[metrics_collector_test.go](../../internal/worker/metrics_collector_test.go)
  - [PR #22 正文 §5](https://github.com/Rick-C173/woodpecker/pull/22)；AC-10 容器端口绑定与 `up` 验证记录
- **残留风险**：显式临时设置 `PROMETHEUS_BIND=0.0.0.0` 再从外部网卡实测端口暴露并立即恢复的「破坏性公网绑定演练」未在共享环境反复执行（支持覆盖的插值通道已离线验证，默认回环绑定与拒绝外部访问已在容器/原生层验证）。如需在专用安全隔离网段做变更演练可按 runbook 执行并即时复原（跟踪项 R-10）。

### 2.13 AC-13
- **结论**：**通过**
- **验证环境与前置条件**：原生 Prometheus v2.55.1 `/api/v1/query` 逐条实查（PR #22）+ AC-10 与 AC-14 真 Docker 业务栈 Grafana 容器验证。
- **验证步骤与实测结果**：
  - JSON 与面板数量：[woodpecker.json](../../deploy/monitoring/grafana/dashboards/woodpecker.json) 经 `json.load` 解析合法，`uid` 为 `woodpecker-overview`，面板总数 **19（≥12）**，保留原 5 面板（`expr` 未改）并新增 14 面板覆盖 §4.6 全部 7 类新增视图；`gridPos` 无重叠。
  - PromQL 实查：递归提取 19 面板全部非空 `expr`（23 条唯一表达式）在真实 Prometheus `/api/v1/query` 逐个 HTTP GET，**23/23 返回 HTTP 200 且 `status == "success"`**（且在 PR #22 测试输入下全部非空）；正则提取的 17 个 `woodpecker_*` 指标名均在抓取文本与 Prometheus TSDB 中存在；同实例 `/api/v1/rules` 11 条告警规则全部 `health="ok"`。
  - 容器内 Grafana API 与数据源：容器级 Grafana `/api/health`、按 uid/标题查面板与数据源代理在 **AC-10 轮验证通过**；AC-14 修后复跑在真业务栈上 Grafana 19 面板中 **17 个呈现实测数据**。
- **证据文件与 CI/PR 链接**：
  - [woodpecker.json](../../deploy/monitoring/grafana/dashboards/woodpecker.json)、[grafana 面板 provisioning](../../deploy/monitoring/grafana/provisioning/dashboards/woodpecker.yml)、[数据源 provisioning](../../deploy/monitoring/grafana/provisioning/datasources/prometheus.yml)
  - [PR #22 正文 §6](https://github.com/Rick-C173/woodpecker/pull/22)；AC-10 Grafana 无双发与 API 检查、AC-14 复跑记录（§5.3）
- **残留风险**：AC-14 复跑时 19 个面板中 17 个有实测数据，另 2 个面板当次未呈现数据（对应低频异常/特定标签桶未触发或时间窗样本因素；需在使用者查阅时按具体面板 PromQL 口径确认属正常无样本而非指标拼写问题；跟踪项 R-11）。另 PR #22 阶段的 23 条 PromQL 初验使用了合成指标夹具，现已由 AC-10/AC-14 真业务容器验证覆盖。

### 2.14 AC-14
- **结论**：**通过**
- **验证环境与前置条件**：干净独立目录与独立测试 Docker 环境，复跑人员只阅读 README 与 runbook 链接执行（未参与业务编码人员视角验收）；GitHub CI 与合入流程核对。
- **验证步骤与实测结果**：
  - 文档与静态完整性（PR #22 阶段已核对）：runbook 含规格要求全部章节，CHANGELOG `未发布` 写明新指标/告警、AM 配置、默认回环与启动前置 **BREAKING**、旧告警替代（含 `WoodpeckerHighLatency` 去向）与 `query_rewrite` 去重说明；`scripts/check_markdown_links.py`（R1 R-02）未合入，故由脚本核对全部相对链接（PR #22 阶段 22 个链接 0 断链）。
  - 初测阻塞与修复：陌生环境初测发现 **6 项阻塞性文档问题**（缺 `.env` 报错、旧镜像复用与迁移冲突、改 Webhook 配置后不重载等，详见 PR #29 正文），由 [PR #29](https://github.com/Rick-C173/woodpecker/pull/29) 仅修改 `README.md` 与 `docs/runbook/observability-and-alerts.md` 修复（不改代码/Makefile/compose）。PR #29 合入前 `ci` 6/6 检查 `completed`+`success`（run `52074923859`），并已**合并到 `main`**（2026-12-27T07:59:38Z）。
  - 修后从零复测（全部通过）：起栈耗时 **14.1s**；Grafana **19 个面板中 17 个有数据**；手动测试告警收到 firing **30.6s**、resolved **61.1s** 且 Bearer 匹配；真实告警规则触发 firing **104s**、resolved **58.1s**；全流程总耗时 **48m**；复跑记录 **11 项歧义**（均为非阻塞项，修后无剩余阻塞性文档问题）；测试结束后清理结果与初始基线**精确一致**；`main` CI run [`52070294120`](https://github.com/Rick-C173/woodpecker/actions/runs/52070294120) 6/6 绿（含 `postgres`）。
- **证据文件与 CI/PR 链接**：
  - 当前分支真实文件链接：[README.md](../../README.md)、[observability-and-alerts.md](../../docs/runbook/observability-and-alerts.md)、[CHANGELOG.md](../../CHANGELOG.md)、[ci.yml](../../.github/workflows/ci.yml)
  - 修后文档在 `main` 的在线地址：https://github.com/Rick-C173/woodpecker/blob/main/README.md 、https://github.com/Rick-C173/woodpecker/blob/main/docs/runbook/observability-and-alerts.md
  - PR 与 CI 链接：[PR #29](https://github.com/Rick-C173/woodpecker/pull/29)（已合入 `main`）、[PR #29 CI run 52074923859](https://github.com/Rick-C173/woodpecker/actions/runs/52074923859)、[main CI run 52070294120](https://github.com/Rick-C173/woodpecker/actions/runs/52070294120)
- **残留风险**：① **分支同步残留（R-05）**：PR #29 目标分支为 `main` 并已合入 `main`（`6bace8d`），**尚未回流 `origin/dev`**（`dev` 上 README/runbook 仍是修复前版本），直接按 `dev` 分支文档做干净环境复跑会重新踩到旧阻塞；需尽快做 `main→dev` 同步回流（本矩阵只读核对发现，已在 §7 列为优先跟踪项）；② 复跑仍记录 **11 项非阻塞歧义**（R-06）；③ `e2e smoke` 9 个基线失败属前端冻结已知问题（R-03）；④ R1 `G-04/E-04` 的 8 必需检查未生效，规格中「若 G-04/E-04 生效含 `api-e2e`/`postgres-rewrite`」的条件分支未触发，当前按 `ci.yml` 6 个检查判定；⑤ PR #29 合入 `main` 后的新 CI run `52078349135` 最后核对时仍在运行（未作为已完成绿证据）。

---

## 3. AC-04 六终态与 §4.5 归类优先级映射（验收判据与可执行模型）

> **落地状态（2026-12-27）**：本节 §3.1～§3.6 保留验收期编写的可执行判据、白名单配对模型与场景断言卡作为回归真值依据。对应实现已落地在 [qa_terminal.go](../../internal/metrics/qa_terminal.go) 与 [chat_terminal.go](../../internal/service/chat_terminal.go)，并在真 PG17.12+pgvector+Redis 8 本地全量验证及 CI 实跑中通过（测试文件与链接见 §2.4）。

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

## 4. 风险与勘误项收口状态及正式残留风险清单

### 4.1 验收期 `OBS-RISK` 12 项处理/收口状态

| 编号 | 验收期发现摘要 | 2026-12-27 收口状态 | 对应证据 / 去向 |
|---|---|---|---|
| `OBS-RISK-01` | `ingest_tasks.status` 是 SMALLINT 整数而非字符串 | **已闭环**：采集器 SQL 与夹具 SQL 均按整数（1/2/3/4）实现 | [metrics_collector_test.go](../../internal/worker/metrics_collector_test.go)、[fixtures_ingest_tasks.sql](../../tests/obs/fixtures_ingest_tasks.sql)、AC-07 真 PG 与 AC-10 通过 |
| `OBS-RISK-02` | 僵尸/排队清扫器与唯一索引影响夹具稳定性 | **已闭环**：夹具每条任务独立 `documents`；`8fa76fc` 工装修正在 Phase C 窗口内刷新夹具时间防 flap、禁清扫干扰 | commit [`8fa76fc`](https://github.com/Rick-C173/woodpecker/commit/8fa76fce57f66b6987ff1c1697e76b504bbab7f9)、AC-10 零补丁 PASS |
| `OBS-RISK-03` | AC-08 的 100s/120s 注入文字与 `阈值+for` 临界 | **执行口径闭环（文字待规格勘误）**：实测以「保持故障至 Prometheus 观测 firing 再恢复」执行通过 | AC-10 Rule B 与 Phase C/D 实测通过；后续规格文字勘误建议 |
| `OBS-RISK-04` | 多 API 副本下 `IngestFailureBurst` 的 `sum(failed)` 放大 `>=3` 门限 | **未关闭，转为正式残留风险 R-01**：规则公式保持规格未改 | 见 §4.2 R-01 与 AC-07 详卡 |
| `OBS-RISK-05` | `promtool` 找不到 `rule_files` 时仅 WARNING 且可能 exit 0 假绿 | **已闭环（规则测试有效性已验证）**：核对 `SUCCESS: 11 rules found` / `SUCCESS` 输出与变异 exit 1 | [alerts_test.yml](../../deploy/monitoring/alerts_test.yml)、PR #22 正文 §3、AC-09 |
| `OBS-RISK-06` | promtool `exp_labels`/`exp_annotations` 精确匹配、`evaluation_interval` 默认 1m 陷阱 | **已闭环**：`alerts_test.yml` 按全量精确标签/非空注解编写并原生 promtool 通过 | [alerts_test.yml](../../deploy/monitoring/alerts_test.yml)、AC-09 |
| `OBS-RISK-07` | 序列预算 `<400` 余量小，抽样统计易低估峰值 | **实测达标但转为长期监控残留风险 R-02**：全量实测 357/400 | `ac06_cardinality_test.go` 与实测峰值；见 §4.2 R-02 |
| `OBS-RISK-08` | 旧代码 `persist` 返回值/SSE 码透传易误导指标白名单 | **已闭环**：指标层白名单与合法配对保护、保存失败不计成功测试通过 | [qa_terminal.go](../../internal/metrics/qa_terminal.go)、[qa_terminal_save_fail_test.go](../../internal/service/qa_terminal_save_fail_test.go) |
| `OBS-RISK-09` | AC-05 `(source,result)` 分轮口径歧义 | **已闭环**：按 `source` 与 `result` 标签明确断言 | [retrieval_sli_test.go](../../internal/service/retrieval_sli_test.go)、AC-05 |
| `OBS-RISK-10` | Redis 7.2/8 差异与 `METRICS_ALLOW_CIDRS` 默认仅回环 | **已闭环（测试环境显式配置）**：AC-10 默认 `redis:8-alpine` 并放行测试内网网段 | [compose.obs.yml](../../tests/obs/compose.obs.yml)、AC-10 通过 |
| `OBS-RISK-11` | 仓库 `mockllm` 无故障注入后缀能力 | **已闭环**：测试自带 `llm_stub.py` 标记桩与后端 fake/stub，不绑死模型名后缀 | [llm_stub.py](../../tests/obs/llm_stub.py)、后端测试文件 |
| `OBS-RISK-12` | 默认 `woodpecker` project 与 `0.0.0.0` 临时覆盖的安全风险 | **已闭环（安全执行纪律有效）**：全部测试在 `wp-r1-obs-*` 隔离 project 执行，结束清理与基线精确一致 | AC-10 残留 0、AC-14 清理与基线精确一致 |

### 4.2 正式残留风险与后续跟踪项（签核后持续跟踪，本次不阻断准出）

以下前 4 项（R-01～R-04）为本次指定的照实保留残留风险；R-05～R-11 为 QA 在仓库核对与证据整理中补充确认的非阻塞跟踪项。

| 跟踪编号 | 残留风险 / 事项 | 影响范围与证据 | 本次是否阻断准出 | 建议跟踪动作与责任方向 |
|---|---|---|---|---|
| **R-01** | **`IngestFailureBurst` 多副本 `sum` 门限放大**（`OBS-RISK-04`） | 规则 `sum(woodpecker_ingest_finished_tasks_window{result="failed"}) >= 3` 在多 API 副本各自抓共享 DB 时把各副本窗口值相加（比值不变，绝对失败数阈值随副本数放大）。本次按规格不改 `alerts.yml` 公式 | 不阻断（单副本语义已验证，公式与规格一致） | Ops/Arc 评审多副本口径（如 `avg` 或 `max by (...)` / 明确按副本分组的聚合口径），变更须同步改 `alerts_test.yml` 与 runbook 并重跑 promtool |
| **R-02** | **AC-06 序列预算实测 357/400，余量仅 43 条** | 满足 `<400` 硬门禁，但后续扩展合法 `code` 配对、增加 histogram 桶或增加标签维度会逼近 400 | 不阻断（当前 357 < 400） | 指标包 Owner 在每次标签/桶变更时强制跑全枚举峰值测试并核对 `ac06_cardinality_test.go` 断言；设置接近 380 的内部预警习惯 |
| **R-03** | **`e2e smoke` 9 个基线失败，属前端冻结已知问题** | PR #22、#24～#28 的 `e2e.yml` `smoke` job 均 `failure`（9 个基线失败）。例：https://github.com/Rick-C173/woodpecker/actions/runs/52064852636/job/160986001133 ；该 job 不属于 `ci.yml` 的 6 个检查 | 不阻断（前端冻结期已知基线问题，非 NB-4 引入，且非本批 `ci.yml` 门禁项） | 前端 Owner 在前端冻结解除后处理基线 E2E；后续若把 `e2e` 纳入必需检查须先清零基线失败，不得用 rerun 洗绿 |
| **R-04** | **`ALERT_WEBHOOK_TIMEOUT` 在 Alertmanager v0.27.0 不支持** | `webhook_configs` 无 `timeout` 字段（实测 `amtool check-config` 报 `field timeout not found`）。脚本只做格式校验并输出 `TIMEOUT_NOTE`，实际出站超时受 AM 内部与 `group_interval` 约束；README/runbook/CHANGELOG 已披露 | 不阻断（已有替代约束与明确文档披露，容器收发实测正常） | Ops 维护 Alertmanager 升级评估（升级大版本时重新核对 `webhook_configs` 字段支持）；运维按 `group_interval` 理解通知节奏，不误用该变量 |
| **R-05** | **PR #29 文档修复合入 `main`，尚未回流 `origin/dev`** | 核对结果：PR #29 `merged=true`、`merged_at=2026-12-27T07:59:38Z`、merge commit `6bace8d` 在 `origin/main` 上，不在 `origin/dev`（`6450ee2`）上；`dev` 的 README/runbook 仍是修前版。AC-14 修后验证是在 `main` 文档修复基础上通过 | 不阻断本次签核（文档修复已在 `main` 合入并实测复跑通过），但**优先跟踪** | 仓库维护者尽快将 `main` 的文档修复（PR #29 的 `README.md` 与 `docs/runbook/observability-and-alerts.md`）回流合并到 `dev`，避免 `dev` 分支部署/复测踩旧坑 |
| **R-06** | **AC-14 修后复跑仍记录 11 项非阻塞歧义** | 11 项歧义未阻碍复跑在 48m 内完整走通起栈、看板、手动与真实告警 firing/resolved、清理闭环 | 不阻断 | Ops/文档 Owner 将 11 项歧义整理为文档打磨 backlog，在下次文档修订中逐项吸收 |
| **R-07** | **`main` 最新合并后 CI run `52078349135` 核对时仍在运行** | PR #29 合入 `main` 后的新 `ci` run（head `6bace8d`）在最后核对时为 `in_progress`；本文引用的已完成绿证据是 PR #29 自身 CI `52074923859`（6/6 success）与 `main` run `52070294120`（6/6 success） | 不阻断（PR #29 只改 Markdown 文档，且其合入前 CI 与前置 main CI 均绿） | 关注 https://github.com/Rick-C173/woodpecker/actions/runs/52078349135 最终 `completed/success`；若意外非绿立即复查 `main` |
| **R-08** | **`promtool test rules` / `make monitoring-test` 未接入 CI 自动步骤** | 规则与测试经原生 promtool 实跑和 AC-10 验证，Makefile 也提供 `monitoring-test`，但 `.github/workflows/ci.yml` 未自动调用 | 不阻断（本次已有实测与全链路证据） | Ops/CI Owner 后续在 CI 增加执行 `make monitoring-test` 或等价 `promtool` 容器步骤（不带 `continue-on-error`、不重跑），防规则回归 |
| **R-09** | **CI `race` job 包列表未显式单列 `./internal/metrics`** | 当前 `race` job 列表为 `service`/`worker`/`middleware`/`mcpserver`（经 `service`/`worker` 间接编译引用），而指标包新增了并发计数器与注册表逻辑 | 不阻断（后端 `-race` CI 全绿、本地全量验证通过） | 后端/CI Owner 将 `./internal/metrics` 加入 `race` job 包列表直接覆盖指标包竞态 |
| **R-10** | **AC-12 的临时 `0.0.0.0` 公网暴露演练未在共享环境反复做** | 默认回环绑定与非回环拒绝已验证，支持 `PROMETHEUS_BIND` 覆盖的插值通道已离线核对 | 不阻断 | 仅在专用安全隔离网络按需做临时绑定演练，并确保测后立即恢复默认回环 |
| **R-11** | **AC-14 复跑中 19 个面板 17 个有实测数据** | 剩 2 个面板当次未显示数据，可能是未触发对应低频异常桶或时间窗内无样本 | 不阻断（看板 JSON、23 条 PromQL 与 Grafana API 已验证合法可用） | 运维/QA 在对应业务场景（如触发引用重试或特定告警失败）下核对该 2 个面板按预期出数 |

---

## 5. 关键全链路实测详情：AC-10 第二层与 AC-14 陌生复跑

### 5.1 AC-10 第二层正式验收（本机 Docker、零补丁、官方脚本原样执行）

- **执行方式**：在已合入 PR #22～#28 与 PR #24～#27 后端的代码基线上，**不打任何本地补丁、不上传任何绕过性队列初始化夹具**，直接运行仓库官方脚本 `bash tests/obs/run_ac10_l2.sh`（由脚本内部完成离线自测门禁 → 预检 → 镜像构建与起栈 → 规则 A/B → 9 规则并行与恢复 → 无双发检查 → 归档 → `trap` 强制清理）。
- **与中间态测试的关系**：初版合并树测试曾通过「本地临时队列初始化夹具 + 本地未提交补丁」预验证主流程能跑通，但按准出纪律**未采信**（见历史说明保留于 §5.2）。正式结论仅采信 PR #28 修复 `ErrQueueNotFound` 后，**零补丁原样执行 `run_ac10_l2.sh`** 的本次结果。

| 指标项 | 规格要求 / 预算 | 本次实测结果 | 判定 |
|---|---|---|---|
| 脚本退出码 | `0` | **`0`** | 通过 |
| `summary.json` `overall_status` | `PASS` | **`PASS`** | 通过 |
| 硬断言通过数 | 全部通过 | **27 / 27 通过** | 通过 |
| 规则 Prometheus `firing` | 11 条全部触发 | **11 / 11 firing** | 通过 |
| 规则 Webhook 实际到达 | 关键 5 条硬门禁、全链路覆盖 | **11 / 11 全部到达** | 通过 |
| Bearer Token Header 校验 | 精确匹配、不回显 | **21 / 21 匹配** | 通过 |
| 关键业务 5 条 firing + resolved | 5 条均收到 firing 与 resolved | **5 / 5 完成 firing + resolved 闭环** | 通过 |
| `WoodpeckerAPITargetDown`（原 `for:1m`） | firing ≤150s、resolved ≤120s | **firing 65.9s、resolved 3.4s** | 通过 |
| `WoodpeckerQueueMetricsStale`（原 `for:1m`） | firing ≤150s、resolved ≤120s | **firing 113.8s、resolved 9.6s** | 通过 |
| 无双发（Grafana/双引擎/相邻窗口） | 无重复规则、无多源双发 | 通过（含在 27 项硬断言内） | 通过 |
| 测试结束资源清理 | 强制清理本测试 label 资源 | **容器/网络/卷残留为 0** | 通过 |
| 官方全流程耗时 | 合理完成（并行 `for:15m` 上限预算内） | **22m25s** | 通过 |

**本地证据文件位置（未入 Git，运行机保留 14 天）**：`tests/obs/artifacts/<project>-<UTC时间戳>/` 目录下的 `summary.json`（含 27 项检查明细、`overall_status="PASS"`、`alerts_yml_byte_unchanged=true`）、`report.md`（11 条规则 firing/resolved 时间与延迟表）、`webhook_records.json` / `webhook_records.jsonl`（含接收时间戳与 Header/token 校验布尔值，token 已脱敏）、`prometheus_alerts.json`、`alertmanager_alerts.json`、`grafana_alert_rules.json`、脱敏容器日志与 `audit_log.jsonl`。

### 5.2 从准备态到正式 PASS 的演进（诚实留痕）

本文件 2026-12-26 初版及 2026-12-27 上午的中间记录曾把 AC-10 标为「阻塞/Pending」，原因与最终闭环过程如下，避免读者将旧 Pending 状态误读为最终结论：

1. **准备阶段（PR #23）**：沙箱无 Docker，交付了工具与离线自测；初版工具在合并 PR #22 规则文件与真 Linux/WSL2 Docker 后暴露出 9 处测试工装问题（如自测硬编码断言旧 5 条规则导致自测门禁必失败、Prometheus 配置权限不可读、AM v0.27 不支持 `timeout` 字段、argon2 哈希正则漏逗号、SSE 终态二次解析误报、重启后端口缓存、零命中流量比例偏低、窗口 gauge 滑出导致 flap、恢复观测时序漏配）。这些问题属于**测试工装自身缺陷**，在 commit [`8fa76fc`](https://github.com/Rick-C173/woodpecker/commit/8fa76fce57f66b6987ff1c1697e76b504bbab7f9) 中修正（修正了测试代码，未改产品代码、未改 `alerts.yml` 的 `expr`/`for`/阈值，未放宽断言），自测套件扩至 **19 个测试方法**。
2. **原样暴露的产品缺陷**：修正工装后不加上游补丁原样跑，发现 `internal/worker/run.go` 对 asynq `GetQueueInfo("default")` 返回的空队列 `NOT_FOUND` 未特殊处理（asynq v0.26 未包装公开 `ErrQueueNotFound` 哨兵），导致健康空闲环境 `queue_metrics_last_success` 恒为 0、`QueueMetricsStale` 误报。
3. **产品修复与正式通过**：通过 [PR #28](https://github.com/Rick-C173/woodpecker/pull/28)（commit [`54c9a50`](https://github.com/Rick-C173/woodpecker/commit/54c9a50e73832cb62b3fceb031db241624d61efb)，测试见 [queue_notfound_test.go](../../internal/worker/queue_notfound_test.go)）合入 `dev` 后，在**本机 Docker、零补丁、官方 `tests/obs/run_ac10_l2.sh` 原样**条件下取得 §5.1 的正式 PASS，AC-10 由 Pending 正式转为 **通过**。

### 5.3 AC-14 陌生环境复跑与 PR #29 文档修复闭环

| 阶段 | 结果摘要 | 证据/链接 |
|---|---|---|
| 初测（只读 `README.md` + runbook，干净 clone） | 发现 **6 项阻塞性文档问题**（干净目录缺 `.env` 与最小必填变量导致 compose 失败、本地旧镜像未重建导致 `/metrics` 404 与旧卷迁移冲突、改 Webhook URL/Token/禁用开关后 `make monitoring-up` 不重载等） | [PR #29 正文](https://github.com/Rick-C173/woodpecker/pull/29) |
| 文档修复 PR #29 | 仅修改 `README.md` 与 `docs/runbook/observability-and-alerts.md`；CI 6/6 绿；2026-12-27T07:59:38Z 合并到 `main`（merge commit `6bace8d`） | https://github.com/Rick-C173/woodpecker/pull/29 、CI https://github.com/Rick-C173/woodpecker/actions/runs/52074923859 |
| 修后从零复测（最终） | 起栈 **14.1s**；Grafana **19 面板中 17 个有数据**；手动告警 firing **30.6s**、resolved **61.1s**（Bearer 匹配）；真实规则 firing **104s**、resolved **58.1s**；总耗时 **48m**；剩余 **11 项非阻塞歧义**（阻塞项清零）；清理与基线**精确一致** | 运行机本地复跑记录；CI 佐证 [main CI run 52070294120](https://github.com/Rick-C173/woodpecker/actions/runs/52070294120) |

> 分支注意：本矩阵基于最新 `origin/dev`（`6450ee2`）更新，而 PR #29 合入了 `main`。因此 `origin/dev` 工作区中的 `README.md`/`docs/runbook/observability-and-alerts.md` 相对链接有效但内容尚未包含 PR #29 修订；阅读最终修后手册请访问 `main` 分支（见 §2.14 链接），并跟踪 R-05 尽快完成 `main → dev` 回流。

---

## 6. AC-10 第二层工具与复跑说明

### 6.1 文件清单与职责（均在 `tests/obs/` 下，不触碰 `internal/`、`deploy/`、根 `docker-compose*.yml`、`web/`）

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

### 6.2 运行方式（在具备环境的目标机上执行）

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

---

## 7. 签核结论（2026-12-27）

- **签核日期**：2026-12-27
- **签核对象**：NB-4 推荐增量 §4.7 的 14 条 Go/No-Go 验收标准（AC-01～AC-14）
- **签核角色**：QA（测试与质量保障）
- **汇总结果**：**通过 14 条、部分 0 条、不适用 0 条**（结论枚举严格取自「通过 / 部分 / 不适用」）

| AC | 结论 | 一句话签核依据 |
|---|---|---|
| AC-01 | 通过 | NB-4 各 PR 对受保护路径零改动，swag 零漂移门禁与 SSE 契约测试、真 PG 全量回归通过 |
| AC-02 | 通过 | 7 个既有指标族兼容、跨轮隔离与 `-count=2`/`-race` 验证通过 |
| AC-03 | 通过 | 各阶段每次计一次、`query_rewrite` 缓存不计与超时去重测试与真库验证通过 |
| AC-04 | 通过 | 六终态互斥、白名单配对、断连压测与真 PG 持久化一致性测试通过 |
| AC-05 | 通过 | 检索四结果×两入口与 rerank 三态测试及真 PG 混合检索 IT 通过 |
| AC-06 | 通过 | 序列实测 **357/400（<400）**，标签白名单与哨兵防泄露验证通过 |
| AC-07 | 通过 | 采集模式归属、AC-07 快照/窗口与多副本进程内不重复累加验证通过 |
| AC-08 | 通过 | 故障冻结时间戳、gauge 不伪造清零与恢复刷新验证及 AC-10 Stale 链路通过（含 PR #28 `NOT_FOUND` 修复） |
| AC-09 | 通过 | 原生同版本 `promtool` 实测 11 条规则 `check`/`test` 通过（40 组 108 断言），变异负向测试有效，AC-10 容器交叉验证 |
| AC-10 | 通过 | 本机 Docker、零补丁、官方 `run_ac10_l2.sh` 原样执行 exit 0、`PASS`、27/27 硬断言通过，全流程 22m25s、清理残留 0 |
| AC-11 | 通过 | 渲染脚本单测 9/9、原生与容器 Alertmanager 实收发、权限/防泄密与预检门禁通过 |
| AC-12 | 通过 | 默认回环绑定与非回环拒绝、容器端口绑定、白名单抓取与密码预检门禁通过 |
| AC-13 | 通过 | 19 面板覆盖全部视图、23/23 PromQL 实查 `success`，Grafana API 与真业务栈看板验证通过 |
| AC-14 | 通过 | 6 项文档阻塞经 PR #29 修复后从零复测全指标通过（总耗时 48m，清理与基线一致），PR CI 与 main 基线 CI 6/6 绿 |

### 签核意见

**QA 签核意见：同意 NB-4 按「通过」准出，可进入后续发布评审与上线流程。**

签核基于以下核心闭环证据：

1. **后端核心链路在真实基础设施上验证**：AC-01～AC-08 在本地真 PostgreSQL 17.12 + pgvector + Redis 8 环境完成全量验证，各业务 PR（#24～#28）`ci` 检查 6/6 绿，并入后 `main` 的 CI run `52070294120` 6/6 绿（含 `postgres` 真 PG17 集成测试）。
2. **告警与通知全链路真实跑通**：AC-10 在 `ErrQueueNotFound` 产品修复（PR #28）与测试工装修正合入后，以**零本地补丁、官方脚本原样**方式在本机 Docker 取得 exit 0、`overall_status=PASS`、27 项硬断言全过与 11/11 Webhook 到达记录；此前基于临时补丁取得的中间结果一律未作为准出依据。
3. **规则、配置与文档独立验证**：AC-09 的同版本原生 promtool 测试经负向变异证明非空转；AC-11/12/13 结合离线原生验证与 AC-10 容器级验证闭环；AC-14 的 6 个文档阻塞在 PR #29 中完成修复后，经干净环境只读手册复跑确认通过。

### 签核附带的残留风险承诺（不因「通过」而关闭）

本次「通过」是针对 AC 验收门禁的判定，**不表示以下风险已消除**，相关团队须按 §4.2 跟踪清单继续处理：

- 用户指定照实保留的 4 项：**`IngestFailureBurst` 多副本 `sum` 门限放大（R-01）**、**AC-06 序列预算余量仅 43 条（357/400，R-02）**、**`e2e smoke` 9 个前端冻结基线失败（R-03）**、**`ALERT_WEBHOOK_TIMEOUT` 在 AM v0.27.0 不受支持（R-04）**。
- QA 核对补充的跟踪项：**PR #29 文档修复仅在 `main`、待回流 `dev`（R-05，建议优先处理）**、11 项非阻塞文档歧义（R-06）、PR #29 合并后 `main` 新 CI run 最终确认（R-07）、`make monitoring-test` 接入 CI（R-08）、CI `race` 直接纳入 `./internal/metrics`（R-09）、AC-12 临时公网绑定演练边界（R-10）与看板剩余 2 面板业务触发核对（R-11）。

### 质量纪律声明

- 本次收口未要求修改 `alerts.yml` 的 `expr`/`for`/阈值，未给 CI 加 `continue-on-error`、未用自动 rerun 洗绿，也未合并任何 PR。
- 所有指向本仓库文件的相对链接均已在提交前校验指向真实文件；指向本地运行归档但未入库的证据路径已明确注明「未入 Git」，外部 PR/CI 链接均来自实际 GitHub 记录。
