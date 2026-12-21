# 更新日志

本项目遵循[语义化版本](https://semver.org/lang/zh-CN/)：`主版本.次版本.修订号`。
破坏性变更（需要手工处理数据或改配置才能升级）在条目标题后标注 **BREAKING**。

## 未发布

本轮的发布前修复与复审结论见内部开发文档 `md/archive/评审结论与修复建议-2026-12-05.md`（`md/` 默认不入库）。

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

### 工程

- **数据库迁移**：迁移文件按 SHA-256 校验和防篡改，已发布文件只增不改（`schema_0001_描述.up.sql`）；advisory lock 保证并发启动安全。
- CI 新增 PostgreSQL 17（pgvector）集成任务；golangci-lint 版本固定为 v2.15.0；移除失效的 cgo 冒烟任务。
- `make docker-build` / `docker compose build` 注入 `VERSION` / `COMMIT` / `BUILD_TIME`。
- **修复 Docker 镜像构建**：将 `web-builder` 移到引用它的 `builder` 之前，消除 BuildKit 阶段循环依赖；构建上下文恢复 `docs/docs.go` 并在编译前复制 `docs`，修复 `package woodpecker/docs is not in std`。2026-12-06 已实际构建镜像并验证 server、adminctl 可执行及非 root 运行。

### 升级注意 **BREAKING**

- **内网页面 / 内网 Git 接入**：升级后需要在 API 与 worker 上配置 `FETCH_ALLOW_CIDRS`（如 `10.0.0.0/8`）放行网段，否则接入报「地址不允许访问」。`169.254.0.0/16` 不支持放行。
- **反向代理部署**：在 nginx / 网关后面时配置 `TRUSTED_PROXIES`（同机 nginx 填 `127.0.0.1`），否则所有客户端会被当成同一个 IP，限流与审计失真。
- **旧 runner 建的库**：迁移记录没有校验和，默认拒绝启动。确认库结构与当前迁移文件一致时，设 `MIGRATIONS_TRUST_UNCHECKSUMMED=true` 启动一次回填校验和。
- **生产种子**：`make seed-prod` 已删除，改用引导配置或 `adminctl bootstrap`。
- **prompt 版本**：`messages.prompt_version` 新增 `v3`；质量回溯按版本区分。

## 0.1.0

首个内部里程碑版本（M1–M17）：认证与双管理员分域鉴权、知识库与成员、Git / 网页 / 上传三种文档接入、混合检索与引用问答、模型服务配置（含知识库级重排 / 向量覆盖）、MCP 接入、审计与功能开关。尚未对外发布。