# 更新日志

本项目遵循[语义化版本](https://semver.org/lang/zh-CN/)：`主版本.次版本.修订号`。
破坏性变更（需要手工处理数据或改配置才能升级）在条目标题后标注 **BREAKING**。

## 未发布

本轮的发布前修复与复审结论见内部开发文档 `md/archive/评审结论与修复建议-2026-12-05.md`（`md/` 默认不入库）。

**检索质量已知限制（本轮未做真实模型阈值标定）**：本轮候选版完成了基于确定性向量的 PostgreSQL 混合检索、查询改写开关、迁移与安全回归门禁验证，但**真实模型检索阈值未经真实模型标定**（`Q-02` 因 P3-8 安全修复容量优先让位、脚本承接容量未满足而未在窗口内启动批量标定，延期至后续迭代）。候选版保持保守默认配置：`QUERY_REWRITE_ENABLED` **默认关闭（`false`）**、`QUERY_REWRITE_MIN_RUNES` 默认 `10`、向量检索在模型条目未显式设置 `params.min_similarity` 时使用默认余弦距离上限 `max_distance=0.85`（约对应余弦相似度下限 `0.15`），未配置 `params.min_relevance` 时不做 rerank 分数截断。将本候选版用于实际业务前，请根据您实际选用的 embedding / rerank / chat 模型与语料分布校准 `params.min_similarity`、`params.min_relevance` 后再开启查询改写；不同模型阈值不可直接照搬。

### 安全

- **摄取出站策略（防 SSRF）**：网页、HTTP(S) 与 SSH Git 拉取默认只访问公网地址，回环、内网、云元数据地址一律拒绝；HTTP 连接固定到校验通过的 IP，重定向的每一跳重新校验；SSH 克隆地址固定为本次解析通过的 IP，并忽略 ssh_config 的 Hostname/Port 改写。API 在接入时校验（422），worker 在连接时兜底；被拒绝的地址不重试。SSH 缺少 `known_hosts` 时直接失败，不再降级为不校验主机指纹。
- **内置敏感文件排除规则不可被覆盖**：`.env*`、`*.pem`、`*.key`、`*secret*`、`secrets/` 等始终生效，系统设置中的 `exclusion_rules` 仅作为追加规则；历史自定义配置不会再关闭默认保护。
- **Git 摄取不再跟随符号链接**：仓库里指向克隆目录之外的相对路径链接（如 `../../../../proc/self/environ`）不再被读取。修复前一个 `.md` 链接就能把 worker 进程的密钥读进知识库。
- **生产模板占位值拒绝启动**：`JWT_SECRET` / `ENCRYPTION_KEY` / 引导口令 / 管理员密码仍含 `CHANGE_ME` 时拒绝启动；`JWT_SECRET` 不足 16 字节同样拒绝。引导账号密码为占位值时不会创建管理员。
- **可信代理**：新增 `TRUSTED_PROXIES`，默认不信任任何代理，伪造的 `X-Forwarded-For` / `X-Real-IP` 不再能绕过按 IP 的限流或污染审计 IP。
- **指标端点不再经反代暴露**：两个 nginx 模板对 `/api/v1/metrics` 直接返回 404。
- 删除 `make seed-prod` 与 `migrations/seed/seed_prod.sql`（固定的 `root/root`）。首次初始化用 `BOOTSTRAP_MODE=env|web` 或 `cmd/adminctl bootstrap`。

### 修复

- **摄取任务与上传清理**：置顶、定时同步开关、webhook secret 轮换改为局部列更新，不再用旧快照整行 Save 覆盖 worker 写入的状态、错误与 commit；`auto_sync` 功能开关关闭后 worker 不再周期入队；删库后按删库前枚举的文档 ID 尽力清理本地/S3 上传暂存；认证失败、仓库超限等确定性失败不再做 3 次无效重试。
- **管理员恢复**：官方运行镜像内置 `adminctl`，丢失唯一 sysadmin 时可直接 `docker compose exec api adminctl ...`，无需另行在宿主机编译。
- **知识库级向量模型覆盖生效**：worker 此前漏接知识库模型配置，启用库级覆盖后分块被全局默认模型向量化，而检索按覆盖模型过滤，向量召回归零。API 与 worker 改为共用 `internal/wiring` 的装配。
- **关键词一路重写**：`similarity(content, q) > 0.05` 对长分块里的逐字命中也不命中（实测 800 字分块 0.02）。改为「查询拆项子串命中 + 汉字三字组计数 + `word_similarity` 模糊补充」。真实语料评测：关键词类 recall@5 从 0.06 提升到 0.41（未改写），查询改写后 0.91。
- **检索阈值可按模型校准**：向量条目 `params.min_similarity`、重排条目 `params.min_relevance`（写入时校验）。配置后「没有相关资料」的空态才真正会出现。
- **问答零命中不再调用模型**：直接返回固定提示，省一次调用，也不再被提示词质量左右。
- **多轮追问先改写再检索**：带最近两轮历史，把「那第二种呢」改写成独立问题（`QUERY_REWRITE_ENABLED=true` 时生效，默认仍关闭）。
- **引用提取剔除代码**：``` 围栏与行内代码里的 `arr[1]` 不再被当作引用，也不再因「越界」触发多余的重新生成。
- **重新生成时前端清空旧内容**：新增 SSE `reset` 帧；此前两次生成的增量拼在同一条流里，用户看到两份答案。
- **模型流中断不再污染回答**：上游中断以 `error` 事件告知前端，错误文案不再拼进回答正文落库。
- **prompt 去重**：当前提问此前在历史与【提问】里各出现一次（模板版本 v3）。
- **检索页不再展示 RRF 融合分**：重排后它与展示顺序无关；按名次展示相关度档位。
- `/design` 演示页只在开发构建注册。

### 可观测性与告警（NB-4）

- **监控栈升级与告警外发**：`docker-compose.monitoring.yml` 从「Prometheus + Grafana」扩展为「Prometheus（唯一告警求值引擎）+ Alertmanager（分组/去重/Webhook 外发）+ Grafana（只读看板）」。Prometheus `prometheus.yml` 新增 `alerting` 指向内网 `alertmanager:9093`；Alertmanager 使用固定 digest 的官方镜像与命名卷持久化，通过 `webhook_configs`（`send_resolved: true`）向外部标准 Alertmanager Webhook 接收端发送 JSON（顶层 `status` 为 `firing`/`resolved`，`alerts` 元素含非空 `alertname` 与 `severity`）。默认分组：`group_by: ['alertname', 'severity']`、`group_wait: 30s`、`group_interval: 1m`、`repeat_interval: 4h`。
- **11 条告警规则与 `promtool` 测试**：`deploy/monitoring/alerts.yml` 落盘 11 条规则（`WoodpeckerAPITargetDown`、`WoodpeckerQueueMetricsStale`、`WoodpeckerIngestMetricsStale`、`WoodpeckerIngestQueueBacklog`、`WoodpeckerIngestFailureBurst`、`WoodpeckerIngestTasksStuck`、`WoodpeckerLLMStageFailureRatio`、`WoodpeckerRerankDegraded`、`WoodpeckerQABusinessFailure`、`WoodpeckerRetrievalZeroHitSpike`、`WoodpeckerHTTP5xx`），阈值均为未经真实业务标定的试点初值。新增 `deploy/monitoring/alerts_test.yml`（40 个测试组、108 个断言点），逐条覆盖阈值边界、`< for` 抑制与 `>= for` 触发及规格专项用例。
- **凭据渲染与不入库**：新增纯 Python 3 标准库脚本 `scripts/deploy/render_alertmanager_config.py`（及离线单测 `test_render_alertmanager_config.py`），把 `ALERT_WEBHOOK_URL`（可选 `ALERT_WEBHOOK_BEARER_TOKEN`）渲染到 `.runtime/monitoring/`（目录 `0700`、文件 `0600`）。Bearer token 写入独立 `token` 文件并通过 `http_config.authorization.credentials_file` 引用，不内联进 YAML，也不打印到 stdout/stderr。根 `.gitignore` 新增 `/.runtime/`。缺 `ALERT_WEBHOOK_URL` 且未显式设 `ALERT_WEBHOOK_DISABLED=1` 时拒绝渲染；`make monitoring-up` 先执行渲染与 `GRAFANA_ADMIN_PASSWORD` 非占位检查，通过后才执行 `docker compose up`。
- **Grafana 看板扩充**：`deploy/monitoring/grafana/dashboards/woodpecker.json`（`uid: woodpecker-overview`）保留原有 5 个面板，新增 14 个面板（总 19 个），覆盖问答六终态速率与占比、失败/部分答案 `code` 分布、检索四分类比例与速率、rerank 三态占比、摄取近 15m 窗口结果与最老排队时长、在线 Worker 与队列积压及采集新鲜度单值面板、阶段调用成功率与 P50/P95 耗时，另补充问答终态耗时与引用越界重试速率；不在 Grafana provisioning 创建同名告警规则。
- **NB-4 新增指标族与 `query_rewrite` 超时去重口径说明**（指标埋点与去重代码随 NB-4 前序 PR `PR-1`～`PR-4` 引入，监控规则/看板在 PR-5 消费这些指标；PR-5 合入前必须确认前序 PR 已合入后端代码）：
  - 新增指标包括：`woodpecker_stage_calls_total`（`query_rewrite` 只计真正发起模型改写的调用，不含本地缓存命中与开关关闭）、`woodpecker_rerank_step_total`（区分 `applied`/`unconfigured`/`failed`）、`woodpecker_retrieval_requests_total`（四结果桶）、`woodpecker_qa_terminal_total` 与 `woodpecker_qa_terminal_duration_seconds`（问答六终态与耗时，不含进入生成前 422/403/404/429）、`woodpecker_qa_citation_retry_total`，以及队列/摄取采集新鲜度时间戳、`woodpecker_workers_online`、最老排队年龄、窗口快照 gauge 与僵尸运行任务数等。`woodpecker_ingest_finished_tasks_window` 为窗口快照 gauge，禁止对其使用 `rate()`。
  - **`query_rewrite` 多轮超时计数去重**（PR-1 代码修复，CHANGELOG 同步口径）：修复前多轮查询改写 `RewriteWithContext` 超时会被内部 `drain` 与外层 `RewriteWithContext` 各记录一次 `woodpecker_stage_failures_total{stage="query_rewrite", reason="timeout"}`（一次超时计 2 次）；修复后一次超时只增加 **1** 次 `stage_failures_total`（对应新指标 `stage_calls_total{stage="query_rewrite", outcome="timeout"}` 也只增加 **1** 次）。旧 `woodpecker_stage_failures_total` 指标保留用于兼容既有查询（`search_rerank` 的 `reason="failed"` 暂保留），新代码请优先使用 `woodpecker_stage_calls_total` 与 `woodpecker_rerank_step_total`。
- **Makefile 与运行手册**：更新 `make monitoring-up`、`monitoring-down`，新增 `monitoring-render` 与 `monitoring-test`；新增 `docs/runbook/observability-and-alerts.md`，并在 `README.md` 补充监控前置条件、`METRICS_ALLOW_CIDRS` 配合、`/api/v1/metrics` 指标类别与已知限制。

### 工程

- **数据库迁移**：迁移文件按 SHA-256 校验和防篡改，已发布文件只增不改（`schema_0001_描述.up.sql`）；advisory lock 保证并发启动安全。
- CI 新增 PostgreSQL 17（pgvector）集成任务；golangci-lint 版本固定为 v2.15.0；移除失效的 cgo 冒烟任务。
- `make docker-build` / `docker compose build` 注入 `VERSION` / `COMMIT` / `BUILD_TIME`。
- **修复 Docker 镜像构建**：将 `web-builder` 移到引用它的 `builder` 之前，消除 BuildKit 阶段循环依赖；构建上下文恢复 `docs/docs.go` 并在编译前复制 `docs`，修复 `package woodpecker/docs is not in std`。2026-12-06 已实际构建镜像并验证 server、adminctl 可执行及非 root 运行。

### 升级注意 **BREAKING**

- **监控 compose 默认端口绑定收紧到回环地址（BREAKING）**：`docker-compose.monitoring.yml` 中 Prometheus、Grafana、Alertmanager 的宿主机映射端口默认值由未指定 IP（绑定所有网卡）改为 `127.0.0.1`：`${PROMETHEUS_BIND:-127.0.0.1}:${PROMETHEUS_PORT:-9090}:9090`、`${GRAFANA_BIND:-127.0.0.1}:${GRAFANA_PORT:-3000}:3000`、`${ALERTMANAGER_BIND:-127.0.0.1}:${ALERTMANAGER_PORT:-9093}:9093`。升级前若从其它机器直接访问 `http://<服务器IP>:9090` 或 `:3000`，升级后会被拒绝连接。推荐改用 SSH 隧道（`ssh -L 3000:127.0.0.1:3000 -L 9090:127.0.0.1:9090 -L 9093:127.0.0.1:9093 user@host`）；确需直连须显式设置 `PROMETHEUS_BIND` / `GRAFANA_BIND` / `ALERTMANAGER_BIND` 并自行配置防火墙白名单或前置鉴权反代。
- **监控启动前置条件与 `METRICS_ALLOW_CIDRS` 配合（BREAKING 运维流程变化）**：`make monitoring-up` 现在必须先通过渲染脚本与密码预检——未配置 `ALERT_WEBHOOK_URL` 且未显式设 `ALERT_WEBHOOK_DISABLED=1` 会拒绝启动（避免拉起“在跑但永远发不出告警”的栈）；`GRAFANA_ADMIN_PASSWORD` 缺失或为 `CHANGE_ME` 占位值同样拒绝。新增 `alertmanager` 容器挂载本地 `.runtime/monitoring`（不存在时须先由 `make monitoring-up` 渲染生成）。生产 `METRICS_ALLOW_CIDRS` 默认仅 `127.0.0.1/32,::1/128`，跨容器 Prometheus 抓取前必须把 Prometheus 内网 IP/32（或最小 compose 子网）加入 `METRICS_ALLOW_CIDRS` 并 `docker compose -f docker-compose.yml up -d api` 重建生效（只 `restart` 不重读 `.env`）。
- **旧告警名替代与规则调整（BREAKING 告警订阅变更）**：`WoodpeckerLLMErrors` 与 `WoodpeckerIngestRetriesPiling` 被移除，分别由 `WoodpeckerLLMStageFailureRatio` 与 `WoodpeckerIngestFailureBurst` 替代；若外部路由或排班系统按旧 `alertname` 匹配告警，必须同步改为新名称。`WoodpeckerIngestQueueBacklog` 与 `WoodpeckerHTTP5xx` 保留原名但表达式增强（增加 `max` 聚合、最老排队年龄维度或 `clamp_min` 与最小请求量保护）。原 `WoodpeckerHighLatency` 未纳入本批 11 条规则清单（首 token P95 仍保留在 Grafana 看板面板中）。
- **内网页面 / 内网 Git 接入**：升级后需要在 API 与 worker 上配置 `FETCH_ALLOW_CIDRS`（如 `10.0.0.0/8`）放行网段，否则接入报「地址不允许访问」。`169.254.0.0/16` 不支持放行。
- **反向代理部署**：在 nginx / 网关后面时配置 `TRUSTED_PROXIES`（同机 nginx 填 `127.0.0.1`），否则所有客户端会被当成同一个 IP，限流与审计失真。
- **旧 runner 建的库**：迁移记录没有校验和，默认拒绝启动。确认库结构与当前迁移文件一致时，设 `MIGRATIONS_TRUST_UNCHECKSUMMED=true` 启动一次回填校验和。
- **生产种子**：`make seed-prod` 已删除，改用引导配置或 `adminctl bootstrap`。
- **prompt 版本**：`messages.prompt_version` 新增 `v3`；质量回溯按版本区分。

## 0.1.0

首个内部里程碑版本（M1–M17）：认证与双管理员分域鉴权、知识库与成员、Git / 网页 / 上传三种文档接入、混合检索与引用问答、模型服务配置（含知识库级重排 / 向量覆盖）、MCP 接入、审计与功能开关。尚未对外发布。