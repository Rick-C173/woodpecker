# E-04 首批 12 个跨进程黑盒场景：步骤与测试数据清单

> - **版本 / 编制日期**：v1.0（D2 12:00 用例与数据清单定稿提案）/ 2026-12-25（Asia/Shanghai）
> - **编写 / 主写实现**：测试工程师（`Qa`）；**协作**：后端开发（接口契约答疑与必要辅助，E-04 内 Be 0.5 人日）、运维工程师（CI services 接入与共享环境，Ops 0.3 人日）；**审查**：`woodpecker`、后端/测试交叉评审断言质量
> - **依据**：迭代计划 §4.2 `E-04`、§5.1–§5.5、§6.2（`AC` 矩阵）、§6.3（`EXIT-04`）、§10.1；所有接口路径、请求字段、响应字段、HTTP 状态与错误码均对照 `DEV0 = 748218cbf93268b49878db714be52533218a5ef7` 源码逐一核实（引用行号写在各场景内）。
> - **当前执行状态**：**12/12 全部未执行（Not Run）**。`E-04` 主体排期为 D3 框架联调、D4（2026-12-31）18:00 双环境通过；当前沙箱无 Docker/PG/Redis，**不得把本文预期结果当作实测通过记录**。
> - **关联交付**：[测试策略与 AC 配额/计数契约](./r1-test-strategy-and-acceptance-matrix-v1.md)、[E-03 mock 扩展验收（E-04 首批不依赖它）](./r1-e03-mock-llm-acceptance-cases.md)、[E-01 环境独立验收](./r1-e01-env-acceptance-report.md)。

---

## 1. 12 个顶层方法与配额核对表

全部 12 个方法**均不依赖 E-03 的非均匀向量、故障注入或 `/_test/*` 观测接口**，在 `DEV0` 原版 `mock-llm`（固定单位向量、`ChatAnswer` 固定回答）下即可确定性运行。方法命名严格遵循策略文档 §2.2 的 AST 机器计数规则（`test_ac<NN>_e04_<slug>`）。

| # | AC 组 | 文件名（位于 `tests/apie2e/`） | 顶层方法名（精确） | 覆盖要点（方法内用表驱动覆盖更多边界） | 依赖 E-03？ | 当前状态 |
|---:|---|---|---|---|:---:|---|
| 1 | `AC-01` | `test_ac01_e04_startup.py` | `test_ac01_e04_weak_secrets_and_bootstrap_config_rejected` | 生产短/空密钥、`CHANGE_ME` 占位密码、非法 `BOOTSTRAP_MODE`、`web` 短 token 子进程启动非零退出（表驱动）；强密钥正向启动对照 | 否 | Not Run |
| 2 | `AC-01` | `test_ac01_e04_startup.py` | `test_ac01_e04_env_bootstrap_two_admins_and_password_change` | `env` 双管理员创建、`role` 1/2 边界、首登 `AUTH_07` 强制改密、改密后旧密码失效/旧 token `AUTH_004`/新密码可登、重启不覆盖已改密码 | 否 | Not Run |
| 3 | `AC-01` | `test_ac01_e04_startup.py` | `test_ac01_e04_self_register_rules_and_web_bootstrap_once` | 零用户 `AUTH_005`、自助注册关闭 `AUTH_005`、开启后注册非管理员 `is_admin=false`；`web` 一次性 token `/setup/bootstrap` 原子回滚与第二次拒绝 | 否 | Not Run |
| 4 | `AC-02` | `test_ac02_e04_access.py` | `test_ac02_e04_kb_roles_nonmember_404_and_admin_audit` | `owner`/`editor`/`member`/非成员关键动作抽样、非成员私有库 404 不泄露库名、授权撤销立即生效、管理员非成员访问触发 `kb.admin_access` 审计 | 否 | Not Run |
| 5 | `AC-02` | `test_ac02_e04_access.py` | `test_ac02_e04_api_token_read_full_scope_and_revoke` | Token `read` 可读拒写 `TOK_003`（用管理员身份 token 排除“非管理员 403”干扰）、`full`（含缺省 scope）按权限可写、吊销后立即 `TOK_002` 401 | 否 | Not Run |
| 6 | `AC-03` | `test_ac03_e04_upload.py` | `test_ac03_e04_upload_markdown_ready_and_search_hit` | multipart `files[]` 上传 Markdown → 任务 `success`/文档 `ready` → 分块可检索命中与快照字段 | 否 | Not Run |
| 7 | `AC-03` | `test_ac03_e04_upload.py` | `test_ac03_e04_sensitive_exclusion_limits_and_cleanup` | `.env`/`*.key` 与不支持扩展名/超限/超文件数拒绝、worker 敏感规则 `excluded` 零泄漏、自定义规则追加不覆盖内置、删文档/删库后 0 命中与不可访问 | 否 | Not Run |
| 8 | `AC-07` | `test_ac07_e04_chat.py` | `test_ac07_e04_normal_citation_stream_and_history_consistency` | `[1]` 引用回答 `delta* → citations → done`（允许中间 `ping`），正文与 `citations.items`、历史消息、`message_citations` 一致，`seq`/`source_index` 规则 | 否 | Not Run |
| 9 | `AC-07` | `test_ac07_e04_chat.py` | `test_ac07_e04_empty_kb_zero_hit_fixed_reply_and_zero_chat_calls` | **在空知识库中提问**触发固定文案 `noRetrievalAnswer`、`delta → done` 无 `citations`、正常落库，经内嵌计数代理断言 `chat` 调用增量 = **0** | 否 | Not Run |
| 10 | `AC-12` | `test_ac12_e04_runtime.py` | `test_ac12_e04_all_mode_vs_split_mode_smoke_and_sigterm_graceful_exit` | `--mode=all` 与拆分 `--mode=api`+`--mode=worker` 核心冒烟一致、SIGTERM 优雅停机退出码 0（期限内退出，非强杀） | 否 | Not Run |
| 11 | `AC-12` | `test_ac12_e04_runtime.py` | `test_ac12_e04_restart_persistence_and_readyz_redis_dependency` | 重启 API 与 Worker 后 KB/文档/chunk 检索/会话/引用/模型配置持久一致；Redis 不可达时 `readyz` 503 `SYS_002` 而 `healthz` 200，恢复后 `readyz` 200 | 否 | Not Run |
| 12 | `AC-05` | `test_ac05_e04_url.py` | `test_ac05_e04_url_ingest_allowed_local_fixture_and_searchable` | 最小 `FETCH_ALLOW_CIDRS=127.0.0.1/32`（API/Worker 一致）放行本地 HTTP 页面夹具 → `ready` → 检索命中 `source_url` → 引用无 `file_path` | 否 | Not Run |

- **配额加总**：`AC-01` 3 + `AC-02` 2 + `AC-03` 2 + `AC-07` 2 + `AC-12` 2 + `AC-05` 1 = **12**；其余 6 组（`AC-04/06/08/09/10/11`）由 `B-01` 在 D8 前补足 ≥16 个 `test_ac*_b01_*` 新方法（见策略文档 §2.1）。

---

## 2. 执行拓扑、生命周期与隔离铁律（确保不破坏共享环境、不被限流误伤）

### 2.1 自管理隔离实例组（`API_E2E_MANAGED=1`，准出默认且 CI 唯一口径）

12 个用例里包含**弱密钥拒绝启动、空库 `web` 引导一次性、改管理员密码、`SIGTERM` 优雅停机、重启进程、Redis 不可达探针**等**必须控制进程/实例生命周期**的操作。把它们直接打到多团队共享的长驻 `API_E2E_BASE_URL` 上，要么做不到，要么会改掉别人的管理员密码、重启别人的服务、停掉共享 Redis 导致他人测试大面积失败。

因此规定：

1. **标准执行方式（CI `api-e2e` job 与共享环境准出验收一致）**：测试套件在**能够编译/访问 `bin/server` 与 PG/Redis 的宿主机本地**运行（CI 在 GitHub runner 本机；共享云机/本机 Docker 环境则通过 SSH/终端登录到**共享宿主机**执行 Python，不在外部沙箱隔着 SSH 隧道去 `kill` 云机进程或访问云机的 `127.0.0.1` 夹具）。Python 框架在 `setUpModule` / `TestCase.setUpClass` 中用 `subprocess.Popen` 拉起**本批次专属的子进程实例组**，`tearDownModule` / `addCleanup` 负责回收。
2. **与 E-02 `Makefile api-e2e` 契约兼容**：Makefile 要求 `API_E2E_BASE_URL` 非空（否则拒绝运行，防误跑）。我们定义：
   - `API_E2E_BASE_URL`（必填非空）：外部给定的主入口地址（CI 与 `make api-e2e` 传 `http://127.0.0.1:<base_port>`，如 `http://127.0.0.1:18080`）。
   - `API_E2E_MANAGED`（默认 `"1"`，准出必须为 `"1"`）：为 `"1"` 时，框架将 `API_E2E_BASE_URL` 作为**主实例组 API 的预期监听端口来源**（若该端口已被占用，框架 fail-fast 报“端口被占用，请释放或改 `API_E2E_BASE_URL`”，绝不误杀占用端口的未知进程！），拉起本批次专属主实例组；生命周期敏感用例（`AC-01` 全部 3 个、`AC-12` 2 个、`AC-05` 1 个）使用各自独立的临时子实例。
   - `API_E2E_MANAGED=0` 仅供研发手工对已启动实例做只读/非破坏性调试，**禁止用于 M1/M2/EXIT 准出证据**（因为准出 12 个包含生命周期操作，非自管理模式下直接报失败而非跳过！）。
3. **每类临时实例的资源隔离清单（全部显式传入子进程环境变量，不依赖默认值）**：
   - **独立 PG 数据库**：用框架通过 `psycopg`？**禁止第三方库！** Python 标准库无 PG 驱动——创建/删除临时数据库用两种零依赖方式之一（按优先级）：
     - **首选**：框架调用 `psql` CLI（若宿主机已装 `postgresql-client`），执行 `CREATE DATABASE wp_r1_e04_<hex>_test OWNER <test_user>` 与清理时 `DROP DATABASE IF EXISTS wp_r1_e04_<hex>_test WITH (FORCE);`（PG 13+ 支持 `WITH (FORCE)`，PG17 可用；DSN 中的密码通过环境变量 `PGPASSWORD` 传给 `psql` 子进程，**不写进命令行参数**，防止 `ps aux` 泄露）。
     - **无 `psql` 时的零依赖备选（与 worker 零抢队列更彻底）**：CI `api-e2e` job 与共享拓扑 A 均由启动脚本预建足够数量的测试库？不推荐预建。更通用的零依赖方案：**通过 `adminctl` 或一个一次性 `go run`？不允许 `go run` 被测服务，但允许构建/调用 PG 管理辅助二进制吗？** 最干净的做法是：**在 CI 与共享宿主机测试镜像/环境中预装 `postgresql-client`（仅提供 `psql` 命令行客户端，不是 Python 依赖）**，并把 `psql --version` 列为 `tests/apie2e` 前置自检（缺失立即报错退出码非 0 并提示安装 `postgresql-client`，绝不 `Skip`！）。这一点在 CI `api-e2e` job 中 `ubuntu-latest` **默认已预装 `psql`/`postgresql-client`**（GitHub ubuntu-latest 镜像自带 PostgreSQL 客户端；在 job 里加一步 `psql --version` 显式核验即可）。共享宿主机若无 `psql`，由 `Ops` 在交接卡环境准备时安装客户端（`apt-get install -y postgresql-client`，不污染运行中的服务）。
   - **数据库名强制含 `_test`**：所有自建临时库名格式 `wp_r1_e04_<12位hex>_test`（注意 `_test` 在结尾同时满足包含 `_test` 与便于识别）；每个子实例独立 DB，**绝不连 `woodpecker` 默认库、绝不对共享库执行 `TRUNCATE`**（`server` 启动自动 `database.Migrate` 只在自己的空临时库里建表）。清理时 `DROP DATABASE ... WITH (FORCE)`；若清理失败，测试报告记录残留 DB 名供运维按前缀 `wp_r1_e04_*_test` 定期清理。
   - **独立 `REDIS_DB`（asynq 队列隔离）**：`REDIS_ADDR` 指向同一 Redis 服务时，每个并行/子实例组分配**互不重叠的 `REDIS_DB` 整数编号**（asynq 队列与任务消费按 Redis DB 隔离）。规则：主实例组用 `REDIS_DB`（如 `0` 或交接卡指定值），子实例组从预先划分给 E-04 子实例的区间（默认 `20..59`）中按随机+占用检测挑选未使用编号；子实例组之间、子实例与主实例之间**绝不共用同一个 `REDIS_DB`**，否则会出现 A 实例上传的文档被 B 实例 Worker 抢走消费的灾难性串扰！清理时**只允许对自己专属的 `REDIS_DB` 操作**（不在共享 Redis 上执行 `FLUSHALL`；如需 `FLUSHDB` 必须先核对当前连接的 `SELECT` DB 编号等于本实例专属 DB 且该 DB 专属于本次 run；默认不执行 `FLUSHDB`，靠任务自然消费完 + 独立 DB 下次重启选择随机未用 DB 规避）。
   - **独立 `APP_PORT`（Worker 也要独立端口！）**：`cmd/server/main.go` 在 `mode == "worker" || mode == "all"` 与 `mode == "api" || mode == "all"` 下均启动 HTTP 服务（探针也在 HTTP 上），监听地址固定为 `:<APP_PORT>`（全接口）。因此同一台机器上同时运行多个实例时，**每个进程（包括每个 `--mode=worker`）都必须分配不同的空闲 `APP_PORT`**（通过先 `socket.bind(("127.0.0.1", 0))` 取空闲端口关闭后立即传给子进程，并对启动失败做有限重试换端口）。
   - **`UPLOAD_DIR` 隔离与共享边界**：同一实例组的 API 与 Worker 之间**必须共享同一个 `UPLOAD_DIR`**（生产契约要求共享暂存目录，否则 API 落盘文件 Worker 看不到）；不同实例组之间使用**各自独立的临时目录**（`tempfile.mkdtemp(prefix="r1-e04-upload-")`），测试结束清理。
   - **密钥与引导环境**：每个临时实例组用 `secrets.token_hex(32)`（64 字符纯 hex，无特殊字符/换行/`#`）生成 `JWT_SECRET` 与 `ENCRYPTION_KEY`，重启同一实例组时**复用同一组值**（保证已加密模型 API Key 可解密、旧 JWT 可按 token_version 策略验证）。`BOOTSTRAP_MODE=env` 时为临时实例生成专属强随机 `BOOTSTRAP_SYSADMIN_PASSWORD` 与 `BOOTSTRAP_TENANT_ADMIN_PASSWORD`（`secrets.token_urlsafe(18)` 或 24 位 hex，≥8 位且不含 `CHANGE_ME`），**绝不使用交接卡共享管理员口令做改密测试**。测试脚本内部密码/token 绝不写入 `print`/日志/失败消息。
   - **通用安全环境**：`APP_ENV=production`（除非子测试显式验证非生产差异）、`TRUSTED_PROXIES=""`（显式置空覆盖 compose 默认宽网段，直连测试）、`QUERY_REWRITE_ENABLED=false`（默认 false，显式写死防止改写链路额外调用 chat 干扰计数）、`RATE_LIMIT_PER_MIN` 保持默认 `100`（普通业务调用足够）、`PUBLIC_RATE_LIMIT_PER_MIN` 保持默认 `60`（除专门测公开限流的用例自行子实例覆盖外，普通登录注册调用控制在限流内）、`MCP_TOOL_TIMEOUT` 保持默认。非 DB 端口绑定回环访问通过 `127.0.0.1` 连接；云机上宿主机进程监听 `:PORT` 的公网防护依赖安全组+主机防火墙（见 E-01 报告）。

### 2.2 环境变量契约表（CI、Makefile 与共享环境统一）

| 环境变量 | 必填性 | 示例 / 生成方式 | 用途与说明 |
|---|---|---|---|
| `API_E2E_BASE_URL` | **必填非空**（E-02 Makefile 门禁） | `http://127.0.0.1:18080` | 主实例组 API 基地址（不带 `/api/v1`，客户端拼接）；自管理模式下框架在此地址拉起主实例组 |
| `API_E2E_MANAGED` | 默认 `1`（准出必须 `1`） | `1` | `1` = 框架自管理临时子进程/临时 `_test` DB 生命周期 |
| `API_E2E_SERVER_BIN` | 自管理必填（缺省时框架可自动 `go build` 到临时目录一次缓存） | `/abs/path/to/bin/server` | `go build -o bin/server ./cmd/server` 产物绝对路径 |
| `API_E2E_MOCK_BIN` | 同上 | `/abs/path/to/bin/mock-llm` | `go build -o bin/mock-llm ./cmd/mock-llm` 产物绝对路径 |
| `API_E2E_MOCK_UPSTREAM_URL` | 默认 `http://127.0.0.1:9999` | `http://127.0.0.1:9999` | 真实 mock-llm 根地址（框架若自起 mock 则用其监听地址）；**测试内嵌计数代理的上游目标** |
| `API_E2E_PG_ADMIN_DSN` | 自管理必填 | `postgres://woodpecker:<pwd>@127.0.0.1:5432/postgres?sslmode=disable` | 仅供框架用 `psql` 创建/DROP 本批次 `wp_r1_e04_*_test` 临时库；密码含特殊字符时用 URL 编码或 `PGPASSWORD` 环境变量传给 `psql`（禁止打印） |
| `API_E2E_TEST_DB_DSN_TEMPLATE` | 可选 | 默认由框架从 `API_E2E_PG_ADMIN_DSN` 替换数据库名生成 | 子实例 `DATABASE_URL` 模板（确保 sslmode 等参数保留、库名替换为对应 `_test` 库） |
| `API_E2E_REDIS_ADDR` | 自管理必填 | `127.0.0.1:6379` | 真实 Redis 地址（与 `REDIS_PASSWORD`/`REDIS_DB` 参数一致传给子实例） |
| `API_E2E_REDIS_PASSWORD` | 可选（默认空） | `<pwd 或无>` | 传给子实例及代理连接上游 Redis 使用；不打印 |
| `API_E2E_MOCK_MODEL_BASE_URL_FOR_API` | 默认取内嵌计数代理地址 | 自动 `http://127.0.0.1:<proxy_port>/v1` | **传给模型服务 `base_url` 的地址**（API 进程视角可达！拓扑 A 下为 `http://127.0.0.1:<proxy_port>/v1`；拓扑 B 下 API 在容器内需用 `http://host.docker.internal:<proxy_port>/v1` 等容器可达地址，框架通过显式环境变量覆盖，**必须带 `/v1` 后缀**） |

> **模型服务 `base_url` 必须带 `/v1` 后缀**：`internal/llm/openai.go:41,375` 使用 `strings.TrimSuffix(cfg.BaseURL, "/") + "/chat/completions"` / `"/rerank"`（`go-openai` 的 `CreateEmbeddings` 同样在 `BaseURL` 后拼 `/embeddings`）。若误传 `http://127.0.0.1:9999`（漏 `/v1`），客户端会去请求 `/chat/completions`（少一层 `/v1`）导致 404 或页面响应！同时 `model-entries` 的 `model_name` 填 mock 识别的名字（E-04 用 `"mock-chat"`、`"mock-embedding"`）。

---

## 3. 测试数据清单与公共客户端/夹具规范

### 3.1 测试数据总表（所有业务数据带 `r1-<run_id>-` 唯一前缀）

- `run_id`：每次 `unittest` 进程启动生成一次，格式 `datetime.now().strftime("%m%d%H%M%S") + "-" + uuid.uuid4().hex[:6]`（如 `12252345-a1b2c3`），全批日志与资源命名共用；每次测试方法内部再生成短随机 `tag = uuid.uuid4().hex[:8]`，确保同方法重复运行/连续 3 轮无残留冲突。
- `PREFIX = f"r1-{run_id}-"`（用于 KB 名、文档名、用户名、模型服务名、Token 名；注意 KB 名称限制 **≤50 字符**，所以 `run_id` 控制在 ~18 字符内，拼上 slug 后总长控制在 ≤40 字符）。

| 数据类别 | 标识 / 字段 | 具体构造值与规格 | 用途 / 注意事项 |
|---|---|---|---|
| 密钥类（环境注入，不落库明文展示） | `JWT_SECRET`、`ENCRYPTION_KEY` | `secrets.token_hex(32)`（64 hex 字符，32 字节随机量，纯字母数字无 `#`/引号/空格/换行） | `config.go` 最小 16 字节，建议 ≥32；`ENCRYPTION_KEY` 经 SHA-256 派生，重启必须字节级一致 |
| 初始管理员口令 | `sys_pwd`、`tenant_pwd` | `secrets.token_hex(12)`（24 hex 字符） | 满足 ≥8 位密码策略，不含 `CHANGE_ME`；只存在于子进程 env 与测试内存，不打印 |
| 改密后新口令 | `new_pwd` | `secrets.token_hex(12)`（另生成一个不同值，确保新旧不同） | 旧密码长度/内容不沿用 |
| 弱密钥负向测试值（仅用于验证拒绝启动） | 空串、`"short123"`（8B）、`"1234567890123"`（13B，<16B）、`"CHANGE_ME_JWT_SECRET"`（含占位）、`"change_me_jwt"`（小写 change_me，代码 `strings.ToUpper(v)` 检查大小写不敏感！见 `config.go:44`） | 表驱动负向输入 | `Validate` 用 `strings.Contains(strings.ToUpper(v), "CHANGE_ME")` 判定占位，大小写混合也能测 |
| 普通测试用户 | `username` / `password` | `username = f"r1u{uuid.uuid4().hex[:12]}"`（注意用户名若含 `..` 或特殊字符可能触发校验，用纯小写字母数字最稳）；初始密码由管理员创建接口返回 `initial_password`（`MustChangePassword=true`）或显式传 24 hex | 通过 `POST /api/v1/admin/platform/users`（**`tenant_admin` token**，`role=2`）创建；创建后必须**登录 + 调 `POST /auth/password` 改密**才能访问非白名单接口 |
| 管理员角色差异 | `sysadmin` vs `tenant_admin` | `role=1`（后台管理员） vs `role=2`（平台管理员） | 模型服务/条目、用户管理、用户组在 `/admin/platform/*`（`RequireTenantAdmin`，`tenant_admin` 专属）；系统设置/功能开关/系统审计在 `/admin/system/*`（`RequireSysAdmin` 写 / `RequireBackofficeRead` 读，**`tenant_admin` 访问 `/admin/system/settings` 为 403**） |
| 模型假 API Key 哨兵 | `api_key` | `"sk-r1-sentinel-" + uuid.uuid4().hex` | `createModelServiceReq.APIKey` `binding:"required"` **不能为空**；mock 不校验 Key；哨兵串用于检查接口响应/审计不泄露明文 Key |
| 系统模型服务与条目（公开 API 创建） | `model-services` / `model-entries` | Service：`{"name": f"{PREFIX}mock", "base_url": MOCK_MODEL_BASE_URL_FOR_API, "api_key": API_KEY_SENTINEL}`；Entries：`chat`：`{"purpose":"chat","model_name":"mock-chat","params":{},"is_default":true}`；`embedding`：`{"purpose":"embedding","model_name":"mock-embedding","params":{"dimensions":1024},"is_default":true}` | **E-04 不创建全局默认 `rerank`**（避免改变默认 RRF 排序；未配置 rerank 时降级 RRF，`reranked=false`，结果确定）。若共享实例上他人建了全局 rerank，`model_name` 传默认 mock 也不会丢候选 |
| 私有知识库 | `name`、`visibility` | `{"name": f"{PREFIX}kb-<tag>"[:48], "description": "r1 e04 <tag>", "visibility": 1}` | `visibility=1` 私有（缺省也是 1，显式传 1）；`2` 为全员可见（权限对照测试可单独建 `visibility=2` 库） |
| 正常 Markdown 正路径文件 | `guide.md` 内容 | 见下方“Markdown 正文模板” | 包含多级标题、连续唯一英文锚定标识符（`pg_trgm` 可稳定匹配）与中文说明；大小 ~1–3 KB（多块或单块均可，检索断言 `total >= 1`） |
| 敏感与不支持/超限文件 | 见 3.3 文件清单表 | 见 §3.3 | 区分 API `rejected`（`DOC_002`/`DOC_001`）与 worker 文件状态 `excluded` 两条不同路径 |
| URL 本地 HTML 夹具 | `/doc-<tag>` 响应体 | 见 3.4 HTML 模板 | Python `http.server.ThreadingHTTPServer` 绑 `127.0.0.1:0` 内存动态返回，带 `Content-Length` 与 `text/html; charset=utf-8` |
| 提问文本 | `content` | 常规提问 `f"请总结知识库要点并引用资料（{tag}）"`；空库提问 `f"空库零命中验证问题{tag}"` | 长度限制 **≤4000 rune**（`chatMaxContentLen=4000`），空串返回 `422 VALIDATION_FAILED`（可表驱动顺带测）；`model_entry_id` 可选 |

**Markdown 正文模板**（`guide.md` 示例；其中 `ANCHOR` 为 `kestrel` + 12 位 hex，连续无空格便于 trigram 匹配）：

```markdown
# R1 架构运行手册 <ANCHOR>

## 部署拓扑与回滚窗口

本节用于验证跨进程检索。核心锚定标识符为 <ANCHOR>，回滚演练代号 ROLLBACK-<TAG>。
当系统出现队列积压时，运维人员应先检查 worker 心跳与 Redis 连接状态。

## 灰度发布检查清单

- 检查数据库迁移校验和是否匹配；
- 确认备份文件 SHA256 校验通过；
- 验证回滚后加密凭据仍可解密。
```

### 3.2 公共 HTTP / multipart / SSE 客户端要求（Python 3 标准库）

- **HTTP 封装**：基于 `http.client.HTTPConnection`（对每次请求显式设 `timeout`，普通 API `timeout=15`，SSE `timeout=60`，启动弱密钥检查 `timeout=10`）或 `urllib.request`（`urllib` 在 HTTP 4xx/5xx 会抛 `HTTPError`，需捕获后读取状态码/body，不当作未处理异常崩溃丢诊断信息——推荐直接用 `http.client` 最可控）。
  - 统一入口 `api.request(method, path, json_body=None, raw_body=None, headers=None, token=None, timeout=15)` 返回 `Resp(status, headers_dict, body_bytes, json_or_none)`。
  - 拼接路径：`BASE = API_E2E_BASE_URL.rstrip("/")`，业务接口 `BASE + "/api/v1" + path`（路径里传 `/kbs` 而非 `/api/v1/kbs`，防止双前缀）。
  - 非 2xx 响应自动尝试解析 JSON 信封 `{code, message, request_id}`（`internal/httpx/response.go`：成功为裸数据对象或 `{items,total,page,page_size}`，失败为 `{code,message,request_id}`，**没有统一外层 `data` 包裹**！取值写 `body["token"]` 而非 `body["data"]["token"]`）。
  - 断言失败消息统一包含：`run_id`、方法/路径、HTTP 状态、`request_id`（响应头 `X-Request-Id` 或响应体 `request_id`，以实际响应头名为准两者都检查——中间件 `middleware.RequestID()` 设置，读取时大小写不敏感处理）、期望 vs 实际摘要；**绝不把 `Authorization` 头值、JWT、API Token 明文或密码写进断言消息**。
- **multipart 编码（标准库手写）**：
  - `boundary = "----R1Boundary" + uuid.uuid4().hex`
  - 每个文件一个 part：`--{boundary}\r\nContent-Disposition: form-data; name="files[]"; filename="{filename}"\r\nContent-Type: application/octet-stream\r\n\r\n` + 文件原始 bytes + `\r\n`
  - 结尾 `--{boundary}--\r\n`；请求头 `Content-Type: multipart/form-data; boundary={boundary}`。注意字段名必须是 **`files[]`**（`document.go:202` `form.File["files[]"]`），文件名只传 basename（服务端 `filepath.Base` 处理，测试路径穿越文件名如 `../evil.md` 会被 `filepath.Base` 归一成 `evil.md`，不作为 `..` 拒绝——所以测文件名非法不要用带路径的 `../` 期待 422，避免误判）。
- **SSE 客户端（`sse_read`）**：
  - 用 `http.client.HTTPResponse` 按字节缓冲后逐行切分，识别 `\n` 与 `\r\n`；累积 `event:`（无则默认 `"message"`）与若干行 `data:`（多行用 `"\n"` 拼接）；遇到空行（仅 `\r` 或空白）时 dispatch 一帧；忽略以 `:` 开头的 SSE comment 行；非 JSON 的 `data`（如 `[DONE]`，本服务 SSE 不发 `[DONE]` 而是发 `event: done` + JSON）原样保留字符串并标记。
  - 每帧记录 `Frame(event=str, data=dict_or_str, t_rel=float_seconds, raw_data=str)`；支持回调 `on_frame(frame)`（供 AC-12/中断类用例在收到第 N 个 delta 后主动 `resp.close()` / `conn.close()` 关闭 socket 模拟“客户端停止生成”）。
  - 结束判定辅助函数 `classify_stream(frames, closed_by_client=False)`：
    - `terminal = [f for f in frames if f.event in ("done", "error")]`；
    - 若 `closed_by_client`（客户端主动 close socket）：返回中断状态供 DB 侧历史轮询断言，不要求客户端收到终态（服务端在 `c.Request.Context().Done()` 后直接退出，客户端收不到 `done/error`，`chat.go:394–395`）；
    - 若非主动关闭：若 `len(terminal) == 0`（EOF 但无终态）→ **判失败**，打印已收帧类型序列；若 `len(terminal) > 1` → 判失败；若 `terminal` 不在 `frames`（滤掉 `ping` 后）的最后一个位置 → 判失败。
  - 序列匹配辅助：过滤 `event == "ping"` 后的 `types = [f.event for f in non_ping]`，用精确/模式断言（如 AC-07 正常引用断言 `types[0]=="delta"`、`types[-1]=="done"`、`types.count("done")==1`、`types.count("reset")==0`、`"citations" in types` 且 `citations` 下标大于最后一个 `delta` 下标、小于 `done` 下标）。

### 3.3 文件上传测试数据明细（AC-03 用）

| 数据项 | 文件名 | 内容 / 大小 | API 预期（`POST /kbs/{kb}/documents/upload`） | Worker / DB 与检索预期 | 代码依据 |
|---|---|---|---|---|---|
| 正常正路径 | `guide.md` | 3.1 Markdown 模板，~500B | `201`，`items` 长度 1，`rejected` 空/缺省 | 文档终态 `ready`，文件 `status="indexed"`，任务 `success`，检索命中 `document_id` | `CreateUpload`、`pipeline.go:316–329` |
| 扩展名敏感拒绝 1 | `.env` | `APP_SECRET=CANARY_ENV_<tag>\n`（~30B） | `201` 响应中进入 **`rejected`**，`code == "DOC_002"`，**不在 `items` 中**，不产生文档行 | 不存在该文档的检索命中；响应不含文件内容 | `path.Ext(".env")=".env"` 不在 `supportedExts` → `CreateUpload` `IsSupportedExt` 拒绝 `CodeDocFormatNoSupport`（`document_upload.go:52–54`） |
| 扩展名敏感拒绝 2 | `tls.key` | `-----BEGIN KEY----- CANARY_KEY_<tag>` | 同上：`rejected` 中 `code=="DOC_002"` | 不产生文档、不可检索 | `.key` 不在 `supportedExts`（`filter.go:13–21`） |
| 不支持格式 | `diagram.png` | `\x89PNG\r\n\x1a\n` + 64B | `rejected` 中 `code == "DOC_002"` | 不产生文档 | `IsSupportedExt` false |
| 单文件超限 | `big.md` | `6 * 1024 * 1024` 字节（6 MiB，确定大于 5MB 上限）以 `"A"` 填充 | `rejected` 中 `code == "DOC_001"`（HTTP 响应整体仍为 `201` 因其他/逐项拒绝机制——单独发 `big.md` 时 `items` 为 `[]`） | 不产生文档（`len > maxUploadFileBytes` 直接 reject，`document_upload.go:56–59`） | `document_upload.go:56–59`、`httpx` `DOC_001`→422 但此处走逐项 `rejected` 数组返回 201 |
| 文件数超限 | 51 个 `f{i}.txt`（各 10B） | `files[]` 重复 51 个 part | **HTTP 422**，JSON `code == "DOC_001"`（整个请求被拒，非逐项 `rejected`！） | 不产生任何文档 | `document.go:203–206` `len(fhs) > 50` 直接 `httpx.Fail(CodeDocRepoTooLarge)` → 422 |
| 总请求体超限（可选表驱动，非必做） | 单个或少量大文件使 body > 251MB | 体积大（251MB），E-04 首批**不做**（耗时/内存不划算），留 `B-06`/`B-01` 按需评估 | 若执行预期 `413` `DOC_001`（`document.go:192–196`） | 不读文件内容直接拒 | `maxUploadBodyBytes = 50*5MB + 1MB` |
| worker 排除（内置敏感 glob） | `ops-secret-notes.md` | 含独特哨兵正文 `CANARY_SECRET_BODY_<tag>` 及中文说明（`.md` 扩展名受支持！） | HTTP `201`，进入 **`items`**（有 `doc_id`），`rejected` 空 | 轮询至 `status == "ready"`（依据 `pipeline.go:316–329` 终态置 `DocStatusReady`）；详情 `files` 中该项 `status == "excluded"`；`search?q=CANARY_SECRET_BODY_<tag>` 返回 `total == 0`、`items == []` | `filter.go:34` 默认规则含 `*secret*`；`pipeline_write.go:71–74` 将 `res.Excluded` 写入 `FileStatusExcluded`（`"excluded"`）；`FetchLocalDir` 在 `IsSupportedExt` 前先判 `IsExcluded` |
| 自定义排除追加 | `keep.r1skip.md` + 复查 `another-secret.md` | `exclusion_rules` 设为 `["*.r1skip.md"]`（`sysadmin` 调 `PATCH /api/v1/admin/system/settings` body `{"exclusion_rules":["*.r1skip.md"]}`） | 两文件均 `201` 进 `items` | 两个文件在各自文档详情 `files` 中均为 `status == "excluded"`，检索对应哨兵词均 `total == 0`（证明自定义规则追加且内置规则没被覆盖）；**测完恢复原设置值** | `admin_settings.go:49`、 `settings.go:118` `ExclusionRules *[]string`、`filter.go:45–52` 内置规则始终保留 |

> **防误判提醒**：不要用上传 `.env` 去断言“文件出现在详情 `files` 里 `status='excluded'`”——因为 `.env` 在 API 层就被 `IsSupportedExt` 以 `DOC_002` 拒掉了，根本进不了库、不会有 `document_files` 行！`excluded` 文件行要拿 **扩展名受支持（如 `.md`）但文件名命中 `*secret*`/自定义 glob** 的文件验证。这是读代码后才能拆准的两条边界。

### 3.4 本地 HTTP URL 夹具模板（AC-05 用）

```python
# 标准库夹具示意（框架公共模块 helper）：ThreadingHTTPServer(("127.0.0.1", 0), Handler)
# Handler.do_GET 对精确路径 /doc-<tag> 返回：
body = (
    f"<html><head><meta charset='utf-8'><title>R1 检索页面 {tag}</title></head>"
    f"<body><article><h1>容灾切换演练</h1>"
    f"<p>页面唯一锚定词 URLANCHOR{tag} 用于验证网页摄取与引用溯源。</p>"
    f"<p>切换步骤：先确认备份校验通过，再切换流量并观察队列消费速率。</p>"
    f"</article></body></html>"
).encode("utf-8")
# 响应头 Content-Type: text/html; charset=utf-8，正确写 Content-Length；未知路径返回 404。
# 用 threading.Thread(target=httpd.serve_forever, daemon=True).start() 启动；
# 测试结束在 tearDown 调 httpd.shutdown(); httpd.server_close()。
```

### 3.5 两个内嵌标准库代理（支撑不依赖 E-03 的副作用计数与安全的 Redis 探针）

1. **OpenAI 透明计数代理（默认给每个自管理实例组的模型服务使用）**：
   - 用 `http.server.ThreadingHTTPServer(("127.0.0.1", 0), ProxyHandler)`（若 API 在容器内，监听地址需允许容器网关到达，且模型服务 `base_url` 用容器可达地址如 `http://host.docker.internal:<port>/v1`）。
   - 代理收到 `POST /v1/chat/completions` 时对 `chat_calls` 原子计数 +1；`POST /v1/embeddings` 对 `embed_calls` +1；`POST /v1/rerank` 对 `rerank_calls` +1（可用 `threading.Lock` 保护计数器）。
   - 用 `http.client.HTTPConnection(upstream_host, upstream_port, timeout=...)` 把方法、原始 path、请求头（含 `Content-Type`、`Authorization`）与 body 原样转发给上游 mock-llm；把上游响应 `status` 与 `Content-Type` 写回客户端，**流式逐块读取 `upstream_resp.read1(4096)`（或按行）并立即 `self.wfile.flush()`**（不能 `read()` 全量读完再一次性写回，否则破坏流式 delta 到达时间与首 token 语义！）。上游连接关闭时代理结束响应并关闭上游连接；客户端提前断开时捕获 `BrokenPipeError`/`ConnectionResetError` 关闭上游连接（让上游 mock 感知 ctx 断开）且不打印堆栈噪音。
   - 每个实例组独立一个代理端口（计数器互不共享），读取 `proxy.stats_snapshot()` 即可得到精确的 `{chat, embeddings, rerank}` 调用计数——**零外部依赖、零 E-03 依赖、精确到本实例组**。
2. **Redis TCP 转发开关代理（AC-12 探针用）**：
   - 双线程转发 TCP 字节流（`socket` + `select`/`recv`），维护当前活跃 socket 对集合（加锁）。
   - `cut()` 操作：关闭监听 socket（新连接立即 `ECONNREFUSED`）并遍历关闭所有已建立的客户端↔上游 socket 对（使服务端 go-redis 连接池里的存量长连接立刻读写失败）。
   - `restore()` 操作：在原端口重新 `listen()` 并启动 accept 循环（先确认原端口已释放可立即重绑，必要时设 `SO_REUSEADDR`）。
   - 作用：让测试子实例的 `REDIS_ADDR` 指向 `127.0.0.1:<代理端口>`，`REDIS_DB` 仍为独立 DB；模拟“Redis 不可达”时 `/readyz` 探测 `RedisPinger` 失败返回 `503 SYS_002`，而**不需要 `docker stop` 共享 Redis 容器**，绝不影响其他并行测试。

---

## 4. 首批 12 场景详细步骤、测试数据与预期断言

> 每个场景均按 B-01 同样要求落实**三层断言**：① 外部可观察状态（HTTP 状态码、错误码、SSE 帧序列）；② 持久化/回读状态（详情/列表/历史接口读回的落库内容）；③ 副作用计数或外部痕迹（代理调用计数、审计记录、夹具命中次数、进程退出码与存活状态）。清理动作全部用 `self.addCleanup(...)` 注册（LIFO 顺序执行，即使中途断言失败也会尽力清理）。

---

### 4.1 `AC-01` 场景 1：弱密钥与引导配置拒绝启动

- **方法**：`tests/apie2e/test_ac01_e04_startup.py` → `test_ac01_e04_weak_secrets_and_bootstrap_config_rejected`
- **前置条件**：存在 `API_E2E_SERVER_BIN`；宿主机可启动子进程；分配未监听空闲端口 `APP_PORT`；每个子用例都传入**独立的临时 `_test` 库 DSN**（即使代码缺陷导致意外启动成功，也只连接隔离空测试库，不碰共享 `woodpecker` 库）、独立 `REDIS_DB`、独立临时 `UPLOAD_DIR`。
- **步骤**：
  1. 构造基础合法生产环境变量字典 `base_env`：`APP_ENV="production"`、`DATABASE_URL=<临时 _test 库 DSN>`、`REDIS_ADDR`、独立 `REDIS_DB`、`APP_PORT=<free_port>`、`UPLOAD_DIR=<tmp>`、`TRUSTED_PROXIES=""`、`QUERY_REWRITE_ENABLED="false"`、`JWT_SECRET=secrets.token_hex(32)`、`ENCRYPTION_KEY=secrets.token_hex(32)`、`BOOTSTRAP_MODE="env"`、`BOOTSTRAP_SYSADMIN_USERNAME="r1sys"+rand6`、`BOOTSTRAP_SYSADMIN_PASSWORD=secrets.token_hex(12)`、`BOOTSTRAP_TENANT_ADMIN_USERNAME="r1ten"+rand6`、`BOOTSTRAP_TENANT_ADMIN_PASSWORD=secrets.token_hex(12)`（注意子进程环境变量继承时用最小干净环境覆盖，避免父进程残留的 `.env` 文件干扰：在临时空目录作为 `cwd` 启动子进程，防止 `config` 自动加载仓库目录下的 `.env.development` / `.env` 文件！**重要**：`config.go:220–270` 会加载工作目录下 `.env` 和 `.env.{APP_ENV}`，所以从仓库根目录启动临时测试子进程时必须在 `cwd=临时空目录` 下运行，确保环境完全由测试显式控制！主实例组同理）。
  2. 表驱动 `subTest`（每个子项修改 `base_env` 后启动 `subprocess.Popen([SERVER_BIN, "--mode=api"], cwd=tmp_empty_dir, env=case_env, stdout=log_file, stderr=subprocess.STDOUT)`）：

     | 子项 | 覆盖的环境变量变更 | 预期 |
     |---|---|---|
     | `jwt_missing` | 显式将 `JWT_SECRET` 从环境中移除（或不设置且 cwd 无 `.env`） | 进程在超时（建议 10s）内退出且 **退出码 ≠ 0** |
     | `jwt_short_13b` | `JWT_SECRET="1234567890123"`（13 字节 <16） | 10s 内退出码 ≠ 0 |
     | `jwt_placeholder` | `JWT_SECRET="CHANGE_ME_jwt_0123456789abcdef"` | 退出码 ≠ 0 |
     | `jwt_placeholder_lowercase` | `JWT_SECRET="change_me_jwt_0123456789abcdef"` | 退出码 ≠ 0（大小写不敏感占位检查） |
     | `encryption_missing` | 移除 `ENCRYPTION_KEY` | 退出码 ≠ 0 |
     | `encryption_short_10b` | `ENCRYPTION_KEY="0123456789"` | 退出码 ≠ 0 |
     | `bootstrap_sys_pwd_placeholder` | `BOOTSTRAP_SYSADMIN_PASSWORD="CHANGE_ME_PASS_123"` | 退出码 ≠ 0 |
     | `bootstrap_tenant_pwd_placeholder` | `BOOTSTRAP_TENANT_ADMIN_PASSWORD="CHANGE_ME_PASS_123"` | 退出码 ≠ 0 |
     | `bootstrap_mode_invalid` | `BOOTSTRAP_MODE="magic"` | 退出码 ≠ 0 |
     | `bootstrap_web_short_token` | `BOOTSTRAP_MODE="web"`、`BOOTSTRAP_TOKEN="12345678"`（8 字符 <16） | 退出码 ≠ 0 |
     | `env_mode_prod_alias_short_jwt` | `APP_ENV="prod"`（生产别名！`config.go:410`）、`JWT_SECRET="short"` | 退出码 ≠ 0（验证别名也受生产强校验） |

     每个子项断言逻辑：`try: rc = proc.wait(timeout=10)` —— 若 `TimeoutExpired`（10s 还没退出，可能已错误启动监听）→ 立即 `proc.kill(); proc.wait(5)` 并 `self.fail(...)`（附日志尾部最后 30 行，先对日志做脱敏：把 `case_env` 中所有 `*_SECRET`、`*PASSWORD`、`ENCRYPTION_KEY` 的具体值替换为 `<redacted>` 再打印！）。若拿到 `rc`，断言 `self.assertNotEqual(rc, 0)`，并检查该 `APP_PORT` 上没有成功提供服务的 `readyz`（防“退出前已完成错误引导写入”——确认临时库没有被意外建号：若进程非零退出则未通过启动门禁）。另外断言日志中不含明文密码值（打印前自检一遍日志文本里不出现 `BOOTSTRAP_*_PASSWORD` 原始值，防配置错误日志打印秘密）。
  3. **正向对照子用例**（防止“服务坏了所以全退出非 0”的假绿）：用完全合法的 `base_env`（强随机密钥、`BOOTSTRAP_MODE="env"` 强密码）在同样临时 `_test` 库和 `cwd` 启动子进程 → 轮询 `GET http://127.0.0.1:<port>/api/v1/readyz`（最长 30s，0.5s 间隔）直到 **HTTP 200**；确认非零拒绝不是因为“任何参数都启动不了”；随后对该子进程发 `SIGTERM`，断言 `wait(timeout=40)` 退出码 **0**，并 `DROP DATABASE` 清理。

- **清理**：每个子用例结束确保子进程已退出（`proc.poll() is None` 时先 `terminate`/`kill` 兜底），关闭日志文件句柄，`shutil.rmtree(tmp_upload, ignore_errors=True)`，`DROP DATABASE IF EXISTS <db> WITH (FORCE)`（库名匹配 `^wp_r1_e04_[0-9a-f]+_test$` 正则才允许执行 DROP！）。

---

### 4.2 `AC-01` 场景 2：`env` 双管理员引导、强制改密与角色边界

- **方法**：`test_ac01_e04_env_bootstrap_two_admins_and_password_change`
- **前置条件**：全新空临时 `_test` 库 + 独立 `REDIS_DB` + 专属子进程（`BOOTSTRAP_MODE="env"`，已知初始口令 `sys_pwd`、`tenant_pwd` 存在测试内存中，非共享交接卡口令）。其余环境同 §4.1 强密钥生产配置。模型服务配置不在本用例需要范围（纯权限/认证链路）。
- **步骤与预期断言**：

  | 步骤 | 操作（HTTP 方法 + 路径 + body） | 预期结果与断言 |
  |---|---|---|
  | 1 | `GET /api/v1/healthz` 与 `GET /api/v1/readyz` | 均 `200`；`readyz` body `{"status":"ok","db":"up","redis":"up"}` |
  | 2 | 公开接口 `GET /api/v1/setup/status`（无需 token） | `200`；`mode=="env"`、`sysadmin_count==1`、`tenant_admin_count==1`、`web_setup_available==false`（`bootstrap.go:101–120`；`needs_setup` 因两个管理员都齐为 `false`） |
  | 3 | 公开接口 `GET /api/v1/auth/bootstrap` | `200`；`needs_bootstrap == false`（已有用户，`NeedsBootstrap` 基于零用户判断） |
  | 4 | 用 `sysadmin` 用户名 + `sys_pwd` 调 `POST /api/v1/auth/login` body `{"username":...,"password":...}`；用 `tenant_admin` 用户名 + `tenant_pwd` 同样登录 | 均 `200` 裸 JSON：`sys` 返回 `role == 1`、`is_admin == true`、`must_change_password == true`、`token` 非空、`user_id > 0`；`tenant` 返回 `role == 2`、`is_admin == true`、`must_change_password == true`。记录 `sys_tok0`、`tenant_tok0` |
  | 5 | 用 `sys_tok0` 访问非白名单接口 `GET /api/v1/kbs`、`GET /api/v1/admin/system/settings` | 均返回 **HTTP 403**，JSON **`code == "AUTH_07"`**（⚠️ 代码真实值是 `AUTH_07`，不是计划文字里的 `AUTH_007`！见 `errcode.go:20–21` 与 `middleware/auth.go:142`），响应含 `message` 与 `request_id` |
  | 6 | 用 `sys_tok0` 访问白名单 `GET /api/v1/auth/me` 和 `GET /api/v1/features` | 均 `200`（改密白名单允许，`router_routes.go:63–65,100`）；`auth/me` 响应不含 `password_hash` 字段（可选安全断言） |
  | 7 | 负向改密：① `old_password` 故意填错、`new_password` 合法 → `POST /api/v1/auth/password`；② `old_password` 正确、`new_password="abc"`（<8 位） | ① **401** `code=="AUTH_001"`；② **422** `code=="AUTH_006"`（`auth.go:100–101`）。两次失败后仍未改密成功，用 `sys_tok0` 访问 `/kbs` 仍 `403 AUTH_07` |
  | 8 | 正确改密：`sys_tok0` 调 `POST /api/v1/auth/password` `{"old_password": sys_pwd, "new_password": sys_new_pwd}`；随后同样流程改 `tenant_admin` 密码（得 `tenant_new_tok`） | `200` 返回新 `AuthResult`：`token` 非空且 ≠ 旧 token、`must_change_password == false`、`role` 保持 1（或 2）不变 |
  | 9 | 旧凭证失效与旧口令失效验证：① 用改密前旧 token `sys_tok0` 调 `GET /api/v1/auth/me`；② 用旧密码 `sys_pwd` 调 `POST /api/v1/auth/login`；③ 用新密码 `sys_new_pwd` 调 `POST /api/v1/auth/login` | ① **401** `code == "AUTH_004"`（token_version 不符旧 token 立即失效）；② **401** `code == "AUTH_001"`；③ **200** `must_change_password == false`、`role == 1`（返回的新 token 记为 `sys_tok`） |
  | 10 | 角色权限边界（双管理员互斥，`RequireSysAdmin` vs `RequireTenantAdmin`）：<br>• `sys_tok` `GET /api/v1/admin/system/settings`；`tenant_tok` 同请求；<br>• `tenant_tok` `GET /api/v1/admin/platform/users`；`sys_tok` 同请求；<br>• `tenant_tok` `GET /api/v1/admin/platform/model-services`；`sys_tok` 同请求 | • `sys` → `200`；`tenant` → **`403` `FORBIDDEN`**（`systemRead` 要求 `RequireBackofficeRead` = sysadmin 或 ops_viewer，平台管理员不可见系统设置，`router_routes.go:255–257`）<br>• `tenant` → `200`（含 `items`/`total` 分页）；`sys` → `403`（`/admin/platform` 要求 `RequireTenantAdmin`）<br>• `tenant` → `200`；`sys` → `403` |
  | 11 | 重启不覆盖已有管理员密码：对该子进程发 `SIGTERM`（`wait(40)` 退出码 0），用**完全相同的 `BOOTSTRAP_SYSADMIN_PASSWORD=sys_pwd`、初始 `tenant_pwd` 环境变量**（模拟运维不改 env 重启）重新启动子进程连同一临时 DB → 就绪后用 `sys_new_pwd` 与 `sys_pwd` 分别登录 | `EnsureFromEnv` 只创建缺失角色不覆盖已有密码（`bootstrap.go:124–138`）：`sys_new_pwd` 登录 `200` 成功；旧 `sys_pwd` 登录仍 `401 AUTH_001`；`/setup/status` 显示 `sysadmin_count==1`、`tenant_admin_count==1`（没有重复创建账号） |

- **副作用与持久化核对**：`/api/v1/setup/status` 的计数前后不变；`sysadmin` 与 `tenant_admin` 的 `username` 唯一、`role` 未串。清理时先 SIGTERM 停进程（确认退出后再 DROP 库，避免连接占用；必要时 DROP `WITH (FORCE)` 兜底）。

---

### 4.3 `AC-01` 场景 3：自助注册规则与 `web` 一次性引导

- **方法**：`test_ac01_e04_self_register_rules_and_web_bootstrap_once`
- **前置条件**：复用场景 2 完成后已改密的 `env` 临时实例（或本方法自建一个新的 `env` 临时实例，推荐自建保持用例独立），另起一个 **`BOOTSTRAP_MODE="web"`、带 `BOOTSTRAP_TOKEN = secrets.token_urlsafe(18)`（≥16 字符）的全新空 `_test` 库子实例**。

- **步骤与预期断言（Part A：生产二进制注册规则）**：
  1. `GET /api/v1/auth/features`（公开）→ `200` 且 `self_register == false`（默认关闭）。确认当前库 `total > 0`（已有两个管理员）后再测零用户场景在下方 web 实例完成前也可在另一个 `BOOTSTRAP_MODE=disabled` 临时空库上补测（见第 4 步表驱动补充）。
  2. `POST /api/v1/auth/register` body `{"username": "r1reg"+rand10, "password": secrets.token_hex(12)}` → 预期 **HTTP 403** 且 **`code == "AUTH_005"`**（`CodeRegisterClosed` 403，`auth.go:218–224`）。断言失败后数据库没有多出新用户（用 `tenant_tok` 查 `GET /api/v1/admin/platform/users?q=<username>` → `total == 0`）。
  3. 开启自助注册（用 `sysadmin` token，经 `POST /auth/password` 改密后的有效 JWT）：`PATCH /api/v1/admin/system/feature-flags` body **`{"flags":{"self_register": true}}`**（字段是 `flags` map，`feature_flags.go:78–80`）→ `200`；随后立即 `GET /api/v1/auth/features` 确认 `self_register == true`（`addCleanup` 强制恢复 `PATCH` `{"flags":{"self_register": false}}` 并断言恢复后 `GET` 为 false！防止残留开启状态）。
  4. 开启状态下：
     - 用普通密码 `secrets.token_hex(12)` 注册 `u1` → **HTTP 201**（`httpx.Created`），返回 `token`、`role == 0`、**`is_admin == false`**、`must_change_password == false`（`Register` 普通用户不强制首登改密，`MustChangePassword` 零值 false；`auth.go:239–250` `IsAdmin: isBootstrap` 而 `isBootstrap` 此时为 false）；
     - 重名注册同名用户 `u1` → **409** `code == "USER_001"`（`auth.go:229–230`）；
     - 短密码 `password="123"` 注册新名 → **422** `code == "AUTH_006"`（`auth.go:62` 注释）；
     - 用 `u1` 的返回 token 调 `POST /api/v1/kbs` body `{"name":...}`（建库要求 `Admin()`）→ **403 `FORBIDDEN`**（实证该新注册用户确实没有建库管理权限）；
     - 用 `tenant_tok` 查 `GET /api/v1/admin/platform/users?q=u1` → 用户列表中该用户记录 `is_admin == false`（且 `u1` 的 JWT 调 `GET /api/v1/auth/me` 成功返回 200）。
  5. **零用户生产库公开注册拒绝（补充子流程）**：另起一个 **`BOOTSTRAP_MODE="disabled"` 的临时空 `_test` 库**子实例（`BOOTSTRAP_MODE=disabled` 合法值不自动建号，空库保持零用户）→ 确认 `GET /api/v1/auth/bootstrap` 返回 `{"needs_bootstrap": true}` → 对该**零用户空库**调 `POST /api/v1/auth/register` → 预期 **403 `AUTH_005`**（因为生产组合根 `cmd/server/main.go:265` 执行了 `SetAllowFirstUserAdmin(false)`，`auth.go:213–215` 拒绝 legacy 首用户引导注册！）→ 核对 `sysadmin` 不存在、没有任何用户被创建（`GET /setup/status` `sysadmin_count==0`）。**这直接证明生产组合根关闭了“首注册自动成管理员”，没有被 `internal/integration` 测试夹具的 `SetAllowFirstUserAdmin(true)` 误导（计划 §0.4 核心关注点）！**

- **步骤与预期断言（Part B：`web` 一次性 `/setup` 引导）**：
  1. 对 `web` 空库实例 `GET /api/v1/setup/status` → `200`：`mode=="web"`、`needs_setup==true`、`web_setup_available==true`、`sysadmin_count==0`、`tenant_admin_count==0`。
  2. 错误 token：`POST /api/v1/setup/bootstrap` body `{"token":"wrong-token-0123456789","sysadmin":{"username":"wsys"+rand,"password":<强密码>},"tenant_admin":{"username":"wten"+rand,"password":<强密码>}}` → **HTTP 403 `code=="FORBIDDEN"`**（`BootstrapWeb` 口令无效 `NewServiceError(CodeForbidden,...)`，`bootstrap.go:205–207`）。随后查 `/setup/status` 仍 `web_setup_available==true`（未消耗）。
  3. 正确 token 但非法 payload 验证**事务原子回滚**：body 中两个管理员使用**相同 `username`** 但不同密码（`bootstrap.go:223–224` 检测同名返回 `CodeValidation`）→ 预期 **HTTP 422 `code=="VALIDATION_FAILED"`**；再查 `/setup/status` 仍 `sysadmin_count==0`（未留下半个管理员，事务整体回滚）。
  4. 正确 token + 两个不同用户名与合规强密码（sys username `wsys...`、tenant username `wten...`）调 `POST /api/v1/setup/bootstrap` → **HTTP 201**，body 含 `message` 字段（`{"message":"初始化完成，请登录"}`，`setup.go:81`）。
  5. 用刚才的 `sysadmin` username/password 登录 → `200`、`role == 1`（若 `must_change_password==true` 走完改密流程）；`tenant_admin` 登录 → `200`、`role == 2`。`GET /api/v1/setup/status` → `web_setup_available == false`、`sysadmin_count == 1`、`tenant_admin_count == 1`。
  6. **第二次使用同一正确 token 重放 `/setup/bootstrap`**（换成第三组新用户名）→ 预期 **HTTP 403 `code == "FORBIDDEN"`**（`"系统已初始化，引导入口已关闭"`，`bootstrap.go:212–214`）；查 `/setup/status` 确认 `sysadmin_count` 仍为 `1`、`tenant_admin_count` 仍为 `1`（没有新增管理员）；尝试登录第三组新用户名 → `401 AUTH_001`（证明账号从未落库）。
  7. 顺带在 `web` 已初始化实例上测 `disabled`/`env` 差异一行（可选）：不需要额外实例，`BOOTSTRAP_MODE=web` 初始化后 `POST /auth/register` 默认 `self_register=false` 仍 `403 AUTH_005`。

- **清理**：恢复 `self_register=false`（若改过）；停全部临时子进程（SIGTERM → 超时后 kill 兜底）→ DROP 对应 `*_test` 临时库。

---

### 4.4 `AC-02` 场景 1：核心角色权限、非成员 404 与管理员越权审计

- **方法**：`test_ac02_e04_kb_roles_nonmember_404_and_admin_audit`
- **前置条件**：自建一个干净临时 `_test` 实例（`env` 双管理员已登录并完成改密，持有 `sys_tok`、`tenant_tok`）；无需真实文档检索内容也可测权限，但为验证文档级权限先准备一篇小 `.md` 到 `ready`（建库与上传模型配置夹具见 §5 公共模型初始化流程）。
- **测试数据**：
  - 知识库 `KB`：`name = PREFIX + "kb-" + tag`（`tag` 内嵌一段保密标记 `KBNAMECONF_<tag>`），`visibility = 1`（私有）。创建者用 `tenant_tok`（`POST /api/v1/kbs` `middleware.Admin()` 允许 sysadmin 或 tenant_admin），创建者 `user_id` 记为 `creator_uid`。
  - 通过 `tenant_tok` `POST /api/v1/admin/platform/users` 创建 4 个普通用户（body `{"username": uname, "password": init_pwd}`，`is_admin` 不传/false → `role=0`）：响应 `201` 含 `id`、`initial_password`、`must_change_password: true`（若显式传了 `password`，响应 `initial_password` 为传入密码或按接口返回字段取——为稳妥统一**不传 `password` 字段**让服务端生成一次性初始密码，直接用响应的 `initial_password` 登录改密，顺便验证随机初始密码生成路径！）。4 个用户分别完成登录 + `POST /auth/password` 改密后拿到有效 JWT：`T_owner`、`T_editor`、`T_member`、`T_out`（外加第 5 个非成员 `T_out2`）。
  - 通过 `tenant_tok`（管理员）依次调 `POST /api/v1/kbs/{kb}/members`（`addMemberReq` `{user_id, role}`）将用户加为成员：
    - `u_owner` 加 `{"user_id": u_owner_id, "role": "owner"}` → **201**；
    - `u_editor` 加 `{"user_id": u_editor_id, "role": "editor"}` → **201**；
    - `u_member` 加 `{"user_id": u_member_id, "role": "member"}` → **201**；
    - `u_out`、`u_out2` **不加成员**（同时确认 `sysadmin` 也没有被加进该 KB 的 `members` 列表，便于后面验证管理员非成员 bypass）。
    - 注意 `middleware.KBMemberManager()` 允许管理员或 owner 操作，这里用 `tenant_tok`（管理员）加成员无障碍。

- **步骤与预期断言（表驱动子用例 `subTest`）**：

  | 主体（Token） | 请求（方法 + 路径 + body） | 预期状态码 / `code` | 依据 |
  |---|---|---|---|
  | 非成员 `T_out` | `GET /api/v1/kbs` | `200`；返回 `items` 中**不含 `kb_id`** | `kbs.List` 普通用户只列被授权库 |
  | 非成员 `T_out` | `GET /api/v1/kbs/{kb}` | **`404`** `code == "NOT_FOUND"`；**响应原始 body 字符串不包含 KB 的完整名称**（也不包含 `KBNAMECONF_<tag>`） | `KBAccess` 私有库非成员 404 不泄露库名 |
  | 非成员 `T_out` | `GET /api/v1/kbs/{kb}/documents` | `404` `NOT_FOUND` | 路由挂在 `kb` 组共享 `KBAccess` |
  | 非成员 `T_out` | `GET /api/v1/kbs/{kb}/search?q=test` | `404` `NOT_FOUND` | 同上 |
  | 非成员 `T_out` | `POST /api/v1/kbs/{kb}/conversations` body `{}` | `404` `NOT_FOUND` | 非成员不可建会话 |
  | 非成员 `T_out` | `POST /api/v1/kbs` body `{"name": PREFIX+"evil"}` | `403` `code == "FORBIDDEN"`（普通用户不能建库） | `middleware.Admin()` |
  | `member`（`T_member`） | `GET /api/v1/kbs/{kb}` 与 `GET /api/v1/kbs/{kb}/documents` | 均 `200`（可读） | 成员只读权限 |
  | `member`（`T_member`） | `POST /api/v1/kbs/{kb}/documents/upload`（multipart 小 `.md`） | **`403` `code == "FORBIDDEN"`**（`member` 低于 `editor`） | `RequireKBEditor()` |
  | `member`（`T_member`） | `DELETE /api/v1/kbs/{kb}/documents/{doc_id}` | `403` `FORBIDDEN`（在 `RequireKBOwner` 拦截） | 删除需 owner+ |
  | `member`（`T_member`） | `POST /api/v1/kbs/{kb}/members` body `{"user_id": u_out2_id, "role": "member"}` | `403` `FORBIDDEN` | `KBMemberManager` |
  | `editor`（`T_editor`） | `POST /api/v1/kbs/{kb}/documents/upload`（multipart `editor-note.md`） | `201` 成功，`items` 含新文档（用 `addCleanup` 记录由管理员最后清理） | `RequireKBEditor` 允许 `editor`（角色值越小权限越高，`role <= KBRoleEditor` 放行，`kb.go:103`——注意核实 `KBRoleOwner=1, KBRoleEditor=2, KBRoleMember=3` 数值顺序，`requireKBRole` 用 `role <= minRole` 判定，已核实 `owner`/`editor` 通过、`member` 不通过） |
  | `editor`（`T_editor`） | `DELETE /api/v1/kbs/{kb}/documents/{上传返回的doc_id}` | `403` `FORBIDDEN`（`editor` 不能删文档，删除需 owner+） | `RequireKBOwner` |
  | `editor`（`T_editor`） | `POST /api/v1/kbs/{kb}/members` body `{"user_id": u_out_id, "role": "member"}` | `403` `FORBIDDEN`（只有管理员或库 `owner` 能管成员） | `KBMemberManager` `role == 0 \|\| role == owner` |
  | 库 `owner`（`T_owner`，非平台管理员！） | `POST /api/v1/kbs/{kb}/members` body `{"user_id": u_out2_id, "role": "member"}` | **`201`** 成功，返回 `KBMemberItem` `role=="member"`、`user_id == u_out2_id` | `KBMemberManager` 放行 `owner`（`router_routes.go` 注释 owner 可授权 FR-02 扩展）；`AddMember` `httpx.Created` 201 |
  | 刚被 `u_owner` 加进来的 `u_out2` | 先 `GET /api/v1/kbs/{kb}`（此时已是 member → 预期 `200`）；然后由 `tenant_tok`（管理员）执行 `DELETE /api/v1/kbs/{kb}/members/{u_out2_id}` 将其移出 | 移除前 `200`；`DELETE` 成员返回 `200`（成员删除返回码：按 `httpx.OK` 预期 `200`；**授权变更立即生效**：移除后**不重新登录、沿用同一个 `T_out2`** 立即调 `GET /api/v1/kbs/{kb}` → 立刻变成 **`404`**！） | `GetEffectiveRole` 实时查 DB 无缓存延迟（`KBLookup` 注释实时判定）；`u_out2` 后来查列表也不含该库 |

  - **角色修改立即生效补充（表驱动一行）**：管理员调 `PATCH /api/v1/kbs/{kb}/members/{u_editor_id}` body `{"role": "member"}` → 成功后 `u_editor` 再调 `POST .../documents/upload` → 立即从 `201` 变为 **`403`**（证明角色调整实时生效，无需重新签发 token）。测试后恢复或不恢复（`u_editor` 后续不再用于写断言即可）。
  - **管理员非成员访问审计（`kb.admin_access`）**：
    1. 用 `sys_tok`（`sysadmin` **不是**本 KB 成员）调 `GET /api/v1/kbs/{kb}` 与 `GET /api/v1/kbs/{kb}/documents` → 均 `200`（管理员跨库访问放行，`KBAccess` 对 `isAdmin==true` 放行并触发 `onAdminBypass` 回调，`router_routes.go:134–140` 调 `auditSvc.Record(ctx, &userID, "kb.admin_access", "kb", &kbID, ...)`）。
    2. 稍候（审计同步 `Record` 一般同步落库，若异步给 ≤5s 轮询）用 `sys_tok` 调 `GET /api/v1/admin/system/audit-logs?action=kb.admin_access&page=1&page_size=50`（`systemRead` 允许 `sysadmin`；query 参数名 `action` 见 `admin_settings.go:115`）→ `200` `PageOK`（`items` 为列表）。
    3. 在 `items` 中找到满足以下条件的记录（`AuditRow` 字段已核实：`action`、`user_id`、`object_type`、`object_id`、`detail`、`ip`）：`row["action"] == "kb.admin_access"` 且 `row["object_type"] == "kb"` 且 `row["object_id"] == kb_id` 且 `row["user_id"] == sys_user_id`。断言**至少 1 条**（多次请求可对应多条），且记录含合法 `ip` 字符串与 `created_at`。普通用户 `u_out` 调该 `/admin/system/audit-logs` 接口 → **`403 FORBIDDEN`**（审计日志不对普通成员暴露）。
- **清理**：用 `tenant_tok` `DELETE /api/v1/kbs/{kb}` 删除测试 KB（级联清理文档与成员），再停子实例/DROP 临时库。

---

### 4.5 `AC-02` 场景 2：API Token `read`/`full` 与吊销立即失效

- **方法**：`test_ac02_e04_api_token_read_full_scope_and_revoke`
- **前置条件**：自建临时实例，`tenant_tok`（平台管理员 JWT）和 `sys_tok` 可用；另建一个普通活跃用户 `u_tok`（改密后 `jwt_u`），给 `u_tok` 建一个 KB 或把 `u_tok` 加为某 KB `member`。
- **关键防混淆设计**：测试 `read` token 拒绝写时，**必须使用 `tenant_tok` 用户本人创建的 `read` token 去调用该用户本有权限写的接口（如建 KB `POST /api/v1/kbs`）**。这样如果返回 `403 TOK_003`，100% 证明是 `RequireTokenWrite` scope 拦截，而不是“普通用户本来就没权限建库”的假阳性！

- **步骤与预期断言**：
  1. **创建 `read` token（以 `tenant_tok` 身份）**：`POST /api/v1/tokens` body `{"name": f"{PREFIX}read", "scope": "read"}` → **HTTP 201**；响应 JSON 结构为 `CreatedToken`：`body["token"]` 为明文字符串且以 **`"wpk_"`** 开头、长度 == `4 + 64 = 68` 字符（`TokenPrefix="wpk_"` + 64 hex，`errcode.go:9`、`api_token.go:83–84` 注释），`body["item"]["scope"] == "read"`、`body["item"]["id"] > 0`。记下 `read_plain`、`read_id`。
  2. **`read` token 允许读取（GET）**：用 `Authorization: Bearer <read_plain>`：
     - `GET /api/v1/kbs` → `200`（列表可读）；
     - `GET /api/v1/tokens` → `200`，且返回的 `items` 数组中**每一项都不包含完整的明文 token 值 `read_plain`，也不包含任何密码哈希字段**（列表元素是 `APITokenItem`：`id/name/prefix/scope/...`，`prefix` 只是展示片段，`token` 字段不存在或为空，`api_token.go:35` 承诺明文永不回显）。
  3. **`read` token 拒绝一切写方法（`RequireTokenWrite` → `403 TOK_003`）**：用 `read_plain` 依次发：
     - `POST /api/v1/kbs` body `{"name": f"{PREFIX}should-fail"}`（该用户 `tenant_admin` 本人用 JWT 建库是能成功的）→ **HTTP 403，`code == "TOK_003"`**（`errcode.go:57` `CodeTokenScope`，`middleware/auth.go:243–252`）；
     - `POST /api/v1/tokens` body `{"name": "nested"}`（用 token 再创建 token）→ **`403` `code == "TOK_003"`**（`router_routes.go:59` `authed` 组挂了 `RequireTokenWrite`，先于 handler）；
     - `PATCH /api/v1/kbs/{any_valid_kb_id}` body `{"name": "x"}`（任意有效 id 即可，即使 KB 不存在也应在路由级被 scope 拦截——若担心路由顺序，就传第 1 步验证存在的 `tenant` 自有 KB id）→ `403` `code == "TOK_003"`；
     - `POST /api/v1/conversations/1/messages`（写/SSE 类，即便会话 ID 不存在也应被 scope 前置拦截返回 JSON 403）→ `403` `code == "TOK_003"`，且响应 `Content-Type` 为 JSON 而非 SSE。
     - 每步负向之后用 `tenant_tok` 核对没有真的建出 `{PREFIX}should-fail` 知识库（查 `GET /api/v1/kbs` 不含该名字）——验证“未产生副作用”。
  4. **`full` token 与缺省 `scope` 归一**：用 `tenant_tok` 分别创建：
     - `POST /api/v1/tokens` `{"name": f"{PREFIX}full", "scope": "full"}` → `201`，`item.scope == "full"`，记下 `full_plain`、`full_id`；
     - `POST /api/v1/tokens` `{"name": f"{PREFIX}defaultscope"}`（**不传 `scope` 字段**）→ `201`，`item.scope == "full"`（`createTokenReq` 注释 `full（缺省）`，验证缺省值）。
     - 用 `full_plain` 调 `POST /api/v1/kbs` body `{"name": f"{PREFIX}byfull", "visibility": 1}` → **HTTP 201 成功**（`full` token 按用户权限允许写），返回 `id` 记下用于清理；用缺省 scope 的 token 调 `GET /api/v1/kbs` 也 `200`（写能力已由 `scope=="full"` 与文档规则确认，再发一次 `POST /kbs` 建第二个 KB 或删除自建 KB 验证写权限亦可）。
  5. **吊销后立即失效**：
     - 用 `tenant_tok`（JWT）调 `DELETE /api/v1/tokens/{full_id}` → `200` 且 body `{"revoked": true}`（`api_token.go:101`）。
     - **立即（不 sleep）**用刚吊销的 `full_plain` 调 `GET /api/v1/kbs` → **HTTP 401，`code == "TOK_002"`**（`CodeTokenInvalid` = `TOK_002`，401 `errcode.go:55,110`）；紧接着调 `POST /api/v1/kbs` 同样 → `401` `TOK_002`（不能变成 403 或 200）。
     - 同样吊销 `read_id`（及 `defaultscope` 的 id，先查出其 id）后用 `read_plain` 调 `GET /api/v1/kbs` → `401` `TOK_002`。
     - 重放幂等性/边界：对已吊销的 `full_id` 再调一次 `DELETE /api/v1/tokens/{full_id}`，以及对不存在的 token ID（如 `999999999`）调 `DELETE` → 按接口规则应为 `200`（幂等软吊销）或 `404`（本人不存在 token 404，`api_token.go:86` 注释“他人与不存在统一 404”）——写精确预期：对本用户已存在（含已软吊销行）的 id 重复吊销按 service 实现返回 200/404（这里避免不确定断言，只断言对**不存在的随机大整数 ID** `DELETE /api/v1/tokens/987654321` 返回 **`404` `NOT_FOUND`**）。
- **持久化核对**：用 `tenant_tok` `GET /api/v1/tokens` 查列表：`full_id` 对应的 `item["revoked_at"]` 非空（已记录吊销时间），但列表里依然不回显 `full_plain` 明文。
- **清理**：删除本用例创建的 KB；自建临时实例整体随 tearDown 销毁。
- **给 B-01/B-07 的延伸关注提示（不在本首批方法硬断言，单列跟踪）**：`registerMCP` 路由（`/api/v1/mcp`）只挂了 `MCPAuth` 与 `featureGate`，**没有挂 `RequireTokenWrite`**（`router_routes.go:338–344`）。`read` scope 的 API Token 通过 MCP 调用 `ask`（会写 user/assistant 消息）或 `search` 时是否受 `scope` 限制，需要 `后端 B` 在 B-01 权限矩阵中核对（`internal/integration/m15_api_token` / `p2_token_scope_test.go`），若 MCP 写工具未被 scope 拦截属安全边界缺陷候选。

---

### 4.6 `AC-03` 场景 1：上传 Markdown → `ready` → 检索命中

- **方法**：`test_ac03_e04_upload_markdown_ready_and_search_hit`
- **前置条件**：自建临时实例（拆分 `--mode=api` + `--mode=worker` 两个子进程，共享同一临时 DB、`UPLOAD_DIR` 和同组 `REDIS_DB`）；已通过公开 API 配好默认 `chat`（`mock-chat`）与 `embedding`（`mock-embedding`，`params={"dimensions":1024}`）条目（流程见 §5）。提问使用专用普通用户或 `tenant_admin`（本方法内 Ask 0–1 次，不触发限流；此处以检索为主，本用例甚至不需要 Ask，把 LLM 问答留给 AC-07）。
- **步骤与预期断言**：
  1. 创建私有 KB（`tenant_tok` `POST /api/v1/kbs`）→ `201`，得 `kb_id`。
  2. 生成唯一锚定串 `anchor = "kestrel" + uuid.uuid4().hex[:12]`，按 §3.1 Markdown 模板生成 `content_md`（`encode("utf-8")`）。记录上传前时间戳 `t0`。
  3. 用标准库手工构造 `multipart/form-data`（`files[]`，filename `guide.md`），`POST /api/v1/kbs/{kb_id}/documents/upload`（带 `tenant_tok`）：
     - 预期 **HTTP 201**；JSON `items` 为长度 1 的列表；`rejected` 不存在或为空列表（`len(body.get("rejected", [])) == 0`）；`doc = body["items"][0]`：`doc["id"] > 0`、`doc["name"] == "guide.md"`、`doc["type"] == "upload"`（`docTypeName` = `"upload"`）、初始 `doc["status"]` ∈ `{"pending", "processing", "ready"}`（异步 worker 可能很快完成，不死卡 pending）。记下 `doc_id`。
  4. **轮询文档终态**：循环（每 0.5s 一次，总超时 60s）调 `GET /api/v1/kbs/{kb_id}/documents/{doc_id}`：
     - 每次先断言 HTTP `200`；若 `status == "failed"` → 立即 `self.fail(...)`，打印 `doc.get("error")` 与 `tasks[0]` 的状态/错误字段（如有）以便定位是向量化、队列还是存储问题；
     - 直到 `status == "ready"` 后做详情断言：`stage` 为空（`None` 或字段缺省——`DocumentItem.Stage *string json:"stage,omitempty"` 为 nil 时 key 被省略，所以用 `detail.get("stage") is None`）、`error` 为空（`detail.get("error") in (None, "")`）、`files` 中存在 `path` 含 `guide.md` 且 `status == "indexed"` 的文件记录、`tasks` 非空且最新任务（`tasks[0]`）`status == "success"`（`taskStatusName` 为 `"success"`，`service/document.go:643–644`）。
     - 超过 60s 仍是 `pending`/`processing` → 判失败（摄取链路未完成，`pipeline` 卡住缺陷）。
  5. **检索命中断言**：`q = urllib.parse.quote(anchor)`，调 `GET /api/v1/kbs/{kb_id}/search?q={q}&page=1&page_size=20`：
     - HTTP `200`；响应为分页信封但含扩展字段：`items` 非空列表、`total >= 1`、`candidate_limit == 50`（`SearchResult.CandidateLimit` 固定 50，`search.go:93`）、`page == 1`、`page_size == 20`、`reranked` 是布尔值（未配 rerank 时为 `False`）。
     - 至少一条命中项满足：`item["document_id"] == doc_id`、`item["chunk_id"] > 0`、`anchor in item["content"]`（分块内容包含锚定串）、`item["file_path"]` 非空且以 `guide.md` 结尾（或包含 `guide.md`）。用 `any(...)` 断言存在该条，**不强求 `len(items) == 1`**（chunker 可能将文档切成多块同含锚定，只要不漏检即可，更稳）。
  6. **参数校验负向抽样（本方法内表驱动补一行）**：
     - `GET /api/v1/kbs/{kb_id}/search?q=`（空 `q`）→ **HTTP 422，`code == "VALIDATION_FAILED"`**（`search.go:187–188`）；
     - `GET /api/v1/kbs/{kb_id}/search`（缺 `q` 参数）→ `422` `VALIDATION_FAILED`；
     - `GET /api/v1/kbs/{kb_id}/documents/{不存在的id 999999999}` → `404` `NOT_FOUND`。
  7. **上传前无数据对照（防“检索接口不管问什么都返回真”假绿）**：在第 3 步上传之前（或另建空 KB），先对空库 `search?q={q}` → `200` 且 `total == 0`、`items == []`（空库本来就 0 命中），上传并 `ready` 后同一查询变成 `total >= 1`——证明检索命中确实来自本次上传的文档！（把此步放在步骤 3 上传前执行：步骤 2.5 先查一次空库 0 命中，再上传！）

- **清理**：`DELETE` 自建 KB / 停实例 / DROP 临时库。

---

### 4.7 `AC-03` 场景 2：排除、拒绝、超限与删除清理

- **方法**：`test_ac03_e04_sensitive_exclusion_limits_and_cleanup`
- **前置条件**：同场景 1 的自管理实例与默认模型配置；`tenant_tok`（`role=2`）与 `sys_tok`（`role=1`，用于改 `/admin/system/settings`）均已完成首登改密。
- **步骤与预期断言（分 4 个子段）**：

  **子段 A：API 层逐项 `rejected`（`DOC_002`/`DOC_001`）与文件数整体拒绝（精确数据见 §3.3 表）**
  1. 新建私有 KB `kb1`（`tenant_tok`）。先查 `GET /kbs/{kb1}/documents` `total == 0` 作为基线。
  2. 一次 multipart 请求（4 个 `files[]` part：`.env`、`tls.key`、`diagram.png`、`big.md`(6MiB)）上传 → 预期 **HTTP 201**；断言：
     - `body["items"] == []`（空列表或长度 0；这 4 个全被拒，无正常入库项）；
     - `len(body.get("rejected", [])) == 4`；
     - 从响应文本或逐条 `message` 中能对应出每个文件名（实现中 `message` 格式为 `"%s：格式不支持"` / `"%s：超过单文件 5MB 上限"`，即 `message` 含文件名，`document_upload.go:53,57`），断言：**4 条 `rejected` 中，属于 `.env`、`tls.key`、`diagram.png` 的 3 条 `code` 全为 `"DOC_002"`；属于 `big.md` 的 1 条 `code` 为 `"DOC_001"`**（通过 `any(r["code"]=="DOC_002" and ".env" in r["message"] for r in rejected)` 等精确匹配，比按下标顺序硬断言更健壮！）；
     - 每条 `rejected` 对象**不包含文件原始内容**（序列化整个 `rejected` JSON 字符串，断言不包含 `CANARY_ENV_<tag>`、`CANARY_KEY_<tag>`）。
  3. 再次 `GET /api/v1/kbs/{kb1}/documents?page_size=100` → `total == 0`、`items == []`（确认 4 个被拒文件**一个文档行都没建**，不留孤儿 `pending` 记录）。
  4. 单独上传 **51 个**小 `.txt` 文件（`files[]` 51 个 part，每个内容 `hello <i>`）→ 预期 **HTTP 422**，JSON `code == "DOC_001"`；再次查 `documents` 列表仍 `total == 0`（全部未建库，无部分入库残留）。

  **子段 B：worker 敏感文件排除（`status == "excluded"`）与零泄漏**
  5. 构造 `secret_name = "ops-secret-notes.md"`，内容含独特哨兵 `canary = "CANARYSECRET" + uuid.uuid4().hex` 与正文中文说明。单独 multipart 上传（1 个文件）→ **HTTP 201**，`items` 长度 **1**、`rejected` 为空（`.md` 受支持所以过了 API 层），得 `doc_secret_id`。
  6. 轮询 `GET /kbs/{kb1}/documents/{doc_secret_id}`（间隔 0.5s，超时 60s）直到 `status` 不在 `("pending", "processing")`：
     - 预期 **`status == "ready"`**（代码依据 `pipeline.go:316–329` 正常走完写库后置 `DocStatusReady`；若实测发现 worker 对 0 有效文件有其他明确分支状态，需记录并更新契约——但**文件行 `status` 与检索零命中两条硬断言无论文档终态为何都必须满足**）；
     - 详情 `files` 列表中找到 `f["path"] == secret_name` 的项（或 `os.path.basename` 相等项），断言 **`f["status"] == "excluded"`**（`fileStatusName(FileStatusExcluded)` = `"excluded"`，`service/document.go:623`），且其内容**不在任何 chunk 里**。
  7. 检索敏感哨兵：`GET /api/v1/kbs/{kb1}/search?q={urllib.parse.quote(canary)}` → HTTP `200`，断言 **`total == 0` 且 `items == []`**（敏感内容未生成可检索分块）。
  8. **内置敏感保护不被自定义规则覆盖**：
     - 先用 `sys_tok` `GET /api/v1/admin/system/settings` 读取当前 `exclusion_rules` 原值 `orig_rules`（`addCleanup` 恢复 `PATCH` `{"exclusion_rules": orig_rules or []}`）。
     - `sys_tok` `PATCH /api/v1/admin/system/settings` body **`{"exclusion_rules": ["*.r1skip.md"]}`**（JSON 数组字符串，对应 `ExclusionRules *[]string`）→ `200`。
     - 上传两个文件 `keep.r1skip.md`（含 `canary_custom = "CANARYCUSTOM" + uuid4hex`）与 `another-secret.txt`（含 `canary_builtin = "CANARYBUILTIN" + uuid4hex`，`.txt` 受支持但名字命中内置 `*secret*`）→ 均进 `items` 各有文档 id；轮询两者到终态，读各自详情 `files` → 对应文件 `status` 均为 **`"excluded"`**；分别检索 `canary_custom` 与 `canary_builtin` → 两次均 `total == 0`（证明自定义排除生效且**没有覆盖掉内置 `*secret*` 排除**）。

  **子段 C：删除文档后检索为 0 且详情 404**
  9. 上传正常 `clean.md`（含唯一干净锚定 `cleananchor = "cleanmark" + uuid4hex`）→ 等到 `status == "ready"`（`doc_clean_id`）→ 先 `GET /search?q={cleananchor}` 确认 `total >= 1` 且命中 `doc_clean_id`（确认删除前确实可搜到，防“从来没搜到所以删除后也是 0”的假绿！）。
  10. 用 `tenant_tok`（管理员）或 `u_owner` 调 `DELETE /api/v1/kbs/{kb1}/documents/{doc_clean_id}` → 预期 **HTTP 200** 且 body `message` 非空（`document.go:377` `httpx.OK(gin.H{"message":"已删除"})`）。
  11. 删除后立即复查：
      - `GET /api/v1/kbs/{kb1}/documents/{doc_clean_id}` → **`404` `NOT_FOUND`**；
      - `GET /api/v1/kbs/{kb1}/documents?page_size=100` → `items` 中不含 `doc_clean_id`；
      - `GET /api/v1/kbs/{kb1}/search?q={cleananchor}`（同一查询词）→ HTTP `200` 且 **`total == 0`、`items == []`**。

  **子段 D：删库清理**
  12. 新建 KB `kb2`，上传 `todelete.md`（含锚定 `delkbmark` + hex）→ 等 `ready` → 确认在 `kb2` 内检索能命中。
  13. `DELETE /api/v1/kbs/{kb2}` → **HTTP 200**（`kb.go:160`）。随后立即验证：
      - `GET /api/v1/kbs/{kb2}` → `404`；`GET /api/v1/kbs/{kb2}/documents` → `404`；`GET /api/v1/kbs/{kb2}/search?q=...` → `404`；
      - 在另一个仍存在的 `kb1` 里检索 `kb2` 的文档专属标记（若两库文档用了不同唯一锚定词，直接检索 `kb2` 的锚定词于 `kb1`）→ `total == 0`（跨库隔离不串数据）。
  14. **宿主机暂存目录清理（自管理拓扑 A 本地执行时启用硬断言）**：若框架持有本实例组的 `UPLOAD_DIR` 绝对路径（自管理子进程模式满足），检查 `{UPLOAD_DIR}/{kb1}/{doc_clean_id}` 与 `{UPLOAD_DIR}/{kb2}` 目录在删除后**已不存在**（`os.path.exists(...) == False`，给异步清理留 ≤5s 轮询窗口；代码 `kbSvc.SetDocumentCleanup` / `DocumentService.Delete` 清理 blob 目录）。若纯远程黑盒无文件系统访问权限，跳过本地磁盘断言但**必须在测试报告中注明“仅验证外部可观察清理状态，宿主机卷清理留 R-01/B-01 宿主机侧核对”**，不得声称磁盘已验证。

- **恢复与清理**：`addCleanup` 恢复 `exclusion_rules` 原值并读回确认；删除 `kb1`；销毁临时实例。

---

### 4.8 `AC-07` 场景 1：正常 `[1]` 引用回答与落库一致性

- **方法**：`test_ac07_e04_normal_citation_stream_and_history_consistency`
- **前置条件**：自管理实例（`--mode=api` + `--mode=worker` 或主实例组），默认 `chat` = `mock-chat`、默认 `embedding` = `mock-embedding`；`QUERY_REWRITE_ENABLED=false`；测试用户的提问用户**使用本方法专属的普通用户 `u_chat`**（由 `tenant_tok` 创建、改密后加入本 KB 为 `owner` 或 `member`），避免与批内其他提问用例共用同一 user_id 触发 10 req/min 固定窗口限流！
- **测试数据**：私有 KB `kb` 内上传 `guide.md`（含 `anchor` 锚定词）到 `status == "ready"`（确认库内**只有这一篇 `ready` 文档**，使所有检索命中都来自它）。
- **步骤与预期断言**：
  1. 用 `u_chat` 的有效 JWT 调 `POST /api/v1/kbs/{kb}/conversations`（body `{}` 或不带 body）→ **HTTP 201** `ConversationItem`（`id > 0`、`kb_id == kb_id`、`title` 默认非空字符串）。得 `conv_id`。
  2. 提问：`POST /api/v1/conversations/{conv_id}/messages` body `{"content": "请根据资料回答并引用（" + tag + "）"}`（显式 `Content-Type: application/json`，带 `Authorization: Bearer <u_chat_jwt>`），使用 §3.2 SSE 客户端读至 EOF（超时 30s），记录 `frames` 和每帧相对到达时间 `t_rel`。
  3. **HTTP 与 SSE 帧序列断言（外部可观察层）**：
     - 响应初始 HTTP 状态 **`200`**，`Content-Type` 以 **`text/event-stream`** 开头；
     - 过滤 `ping` 后的事件类型列表 `types` 满足 `types[0] == "delta"`、`types[-1] == "done"`，且所有元素 ∈ `{"delta", "citations", "done"}`（**不允许出现 `reset` 和 `error`**）；
     - `done` 出现次数 **恰为 1**（且 `error` 为 0）；至少 1 个 `delta`；`citations` 出现次数 **恰为 1**；
     - 位置关系：最后一个 `delta` 的索引 < `citations` 的索引 < `done` 的索引（严格符合 `delta* → citations → done`）；每帧 `data` 为合法 JSON 对象。
  4. **内容与引用结构断言**：
     - 拼接全部 `delta` 的 `data["content"]` 得 `answer`：`answer` 非空且包含 **`[1]`**（与旧 mock `ChatAnswer` 行为一致；可断言等于 `"啄木鸟冒烟：这是 mock 模型的确定性回答 [1]。"`，若未来 mock 默认文案有变则至少保持与历史落库一致且含 `[1]`，推荐严格相等以锁定 mock 默认回归）；
     - `citations` 帧 `data["items"]` 为列表且 **`len(items) == 1`**（`citationsOf` 只保留正文实际引用的资料，mock 只引用 `[1]` 故只有 1 条，见 `chat_test.go:662–663`）；
     - `c0 = items[0]`：`c0["seq"] == 1`（`seq` 按首次出现顺序从 1 开始）、`c0["source_index"] == 1`（原资料编号 `[1]`，`chat_citation.go:50`）、`c0["document_id"] == doc_id`（本库唯一文档）、`c0["chunk_id"] > 0`、**`c0["snippet"]` 为非空字符串**（`Snippet` 快照字段）、`c0["file_path"]` 非空且含 `guide.md`（upload 类型有 `file_path`；`source_url` 对 upload 为 `None` 或缺省）；
     - `done` 帧 `data`：`done["message_id"] > 0`（记为 `msg_id`），`prompt_tokens` 与 `completion_tokens` 字段存在且为 `int`。
  5. **历史接口与落库一致性断言（持久化层）**：立即 `GET /api/v1/conversations/{conv_id}`（带同一 `u_chat` JWT）→ HTTP `200`：
     - 返回 `ConversationDetail`：`body["id"] == conv_id`，`body["messages"]` 列表**长度恰为 2**（本用例该会话只问了一次）；
     - `m0, m1 = body["messages"][0], body["messages"][1]`：`m0["role"] == "user"` 且 `m0["content"] == 提问的 content`；`m1["role"] == "assistant"` 且 `m1["id"] == msg_id`（与 `done.message_id` 同一 ID！）；
     - `m1["content"] == answer`（落库正文与 SSE `delta` 拼接结果**逐字符完全相等**）、`m1["interrupted"] is False`、`m1["continuing"] is False`；
     - `m1["citations"]` 为长度 1 的列表，其 `[0]` 的 `seq`、`source_index`、`document_id`、`chunk_id` 与 SSE `c0` 对应字段**全部相等**（证明 SSE `citations` 与 `message_citations` 落库同源一致）；
     - 他人会话隔离抽查：用另一个普通用户 `u_other` 的 JWT 调 `GET /api/v1/conversations/{conv_id}` → **`404`**（非会话所属用户 404，`handler/chat.go:99`），且用 `u_other` 调 `POST /api/v1/conversations/{conv_id}/messages` 也 → `404`（不消耗模型）。
- **副作用与计数**：本用例若使用 §3.5 内嵌计数代理作为模型 `base_url`，记录提问前后 `chat_calls` 差值——应 **`chat_calls_delta == 1`**（旧 mock 输出 `[1]` 不越界不触发重试！调用次数恰为 1 证明没有隐藏重试/多次调用！这是极有力的断言）。
- **清理**：删除会话/KB，停临时实例。

---

### 4.9 `AC-07` 场景 2：空知识库零命中固定文案且 `chat` 调用增量 = 0

- **方法**：`test_ac07_e04_empty_kb_zero_hit_fixed_reply_and_zero_chat_calls`
- **为什么必须用空库（计划明确要求的设计逻辑）**：`DEV0` 旧 `mock-llm` 对所有文本返回**同一个 1024 维单位向量 `v[0]=1`**（`mockllm.go:149–153`），导致任意两个向量的余弦距离为 0、相似度为 1.0（远大于默认向量相似度下限），所以**非空知识库通过向量一路永远有命中**（计划 §0.5.6 与 E-04 line 422 已明确指出）。只有**知识库内没有任何可检索 chunk（空库）**时，混合检索才会返回 `len(hits) == 0`，从而走到 `chat_ask.go:492–495` 的零命中分支。E-03 合入非均匀向量后可另行补“非空库但内容低于相似度阈值导致零命中”的用例，E-04 首批只用空库，保证在旧 mock 上 100% 确定。
- **前置条件**：模型服务 `base_url` 配为 **§3.5 内嵌计数代理地址**（代理上游指向真实 mock-llm）；`QUERY_REWRITE_ENABLED=false`（已显式传给子进程——防止查询改写环节在非空/多字中文问题时调用 `ChatStream` 改写而增加 `chat_calls`！默认即 false，这里双保险）；默认 `chat`、`embedding` 条目已配置；本方法专属提问用户 `u_zero`（不与上一方法共用 `UserKey`）。
- **步骤与预期断言**：
  1. 用 `tenant_tok` 新建私有 KB `kb_empty`（`visibility=1`）→ `201`；确认 `GET /api/v1/kbs/{kb_empty}/documents` 返回 **`total == 0`**（确实是 0 文档空库）。
  2. 将 `u_zero` 加为 `kb_empty` 的 `member`（或 `owner`；`u_zero` 已改密拿 JWT）；用 `u_zero` `POST /api/v1/kbs/{kb_empty}/conversations` → `201` 得 `conv_id`。
  3. 读取计数代理快照 `before = proxy.stats()`（记录 `chat0 = before["chat"]`、`emb0 = before["embeddings"]`）。
  4. 用 `u_zero` 调 `POST /api/v1/conversations/{conv_id}/messages` body `{"content": "空库零命中验证问题 " + tag}` → 用 SSE 客户端完整读至 EOF。
  5. **SSE 帧断言**：
     - HTTP `200`，`Content-Type: text/event-stream`；
     - 过滤 `ping` 后的事件类型列表 **`types` 精确等于 `["delta", "done"]`**（`chat_ask.go:493` 发 1 次 `delta`，随后 `persist` 发 `done`，`len(cites)==0` 不发 `citations`——`chat_ask.go:483` `if len(cites) > 0`！）；
     - `delta` 帧 `data["content"]` **精确等于**：
       `知识库中没有找到与这个问题相关的内容。请换个说法再试，或确认相关文档已经上传并完成索引。`
       （`chat_ask.go:577` `noRetrievalAnswer` 常量逐字相等，含中文句号）；该字符串里不含 `[1]`；
     - **没有任何 `citations` 帧，也没有 `reset`、`error` 帧**；
     - `done` 帧 `data["message_id"] > 0` 且 `data.get("prompt_tokens") == 0`（`chat_ask.go:494` 传 `promptTokens = 0`；`chat.go:427` 序列化包含 `"prompt_tokens":0`）。
  6. **副作用计数硬断言（防“mock 坏了刚好没调用”与“零命中其实也偷偷调了模型”双向防假绿）**：
     - 读代理快照 `after = proxy.stats()`：断言 **`after["chat"] - chat0 == 0`**（`chat` 调用增量严格 = 0！）。
     - **注意**：**不要断言 `embeddings` 计数增量为 0**——检索流程先对问题做向量化再查库（`searchAll` 管道 `search.go:184–188` 注释顺序为“校验 → 查询改写 → 向量化 → 混合检索”），查询 `embedding` 调用完全正常且预期发生（即使空库仓储层提前短路返回 0 命中，我们只硬断言 `chat` 增量 = 0，`embeddings` 增量记录日志不断言等于 0）。
     - 验证计数代理本身工作正常（防代理计数坏了恒显示 0 的假绿！）：在本方法末尾或前置夹具自检中，对该代理直接（或对该测试环境另建一个非空 KB 发起一次正常 Ask）调用一次 chat，确认 `after["chat"]` 能增加 ≥1，证明计数器是真在统计而非坏掉的常 0——**这是关键的对照自检**（推荐放在 `setUpModule` 启动时做一次：直接往计数代理的 `/v1/chat/completions` 发一条最小直连测试请求，验证代理计数 +1 且能拿到 mock 200 响应，再清零测试基线计数差值基准，这样正式用例只关心增量差值！）。
  7. **持久化断言**：`GET /api/v1/conversations/{conv_id}` → `200`：`messages` 长度恰为 2；`messages[0]["role"] == "user"`；`messages[1]["role"] == "assistant"`、`id == done.message_id`、`content` == 上述 `noRetrievalAnswer` 全文、`interrupted is False`、`continuing is False`、`citations` 为空列表（`len(m1.get("citations") or []) == 0`）。
- **清理**：删除 `kb_empty`、销毁临时实例。

---

### 4.10 `AC-12` 场景 1：`--mode=all` 与拆分模式冒烟对照及 `SIGTERM` 优雅停机

- **方法**：`test_ac12_e04_all_mode_vs_split_mode_smoke_and_sigterm_graceful_exit`
- **前置条件**：本方法自管理拉起**两组完全独立的实例**（绝不共用 DB，绝不共用 `REDIS_DB`）：
  - **组 A（`all` 模式）**：1 个子进程 `Popen([SERVER_BIN, "--mode=all"], ...)`；独立临时 `_test` 库 `dbA`、独立 `REDIS_DB = dbA_redis`、独立 `APP_PORT = portA`、独立 `UPLOAD_DIR = upA`、强随机 `JWT_SECRET_A`/`ENCRYPTION_KEY_A`、`BOOTSTRAP_MODE=env`、强随机临时引导密码、`TRUSTED_PROXIES=""`、`FETCH_ALLOW_CIDRS=""`（本用例只上传文件不抓 URL，出站保持默认拒绝更安全）、`QUERY_REWRITE_ENABLED="false"`。cwd 为临时空目录。
  - **组 B（拆分模式）**：2 个子进程，共用同一个独立临时 `_test` 库 `dbB`、同一个独立 `REDIS_DB = dbB_redis`、同一个 `UPLOAD_DIR = upB`、同一组 `JWT_SECRET_B`/`ENCRYPTION_KEY_B`：
    - API 子进程：`Popen([SERVER_BIN, "--mode=api"], env={..., "APP_PORT": portB_api})`；
    - Worker 子进程：`Popen([SERVER_BIN, "--mode=worker"], env={..., "APP_PORT": portB_worker})`（**Worker 也有 HTTP 监听端口，必须传独立 `portB_worker`**！`BOOTSTRAP_MODE=env` 在 worker 启动路径是否重复执行建号无妨——`EnsureFromEnv` 幂等只建缺失角色；确保 API 先启动完成建号或各自幂等无冲突：`main.go` 的 worker 路径有独立初始化，测试等待 API `/readyz` 200 即完成迁移与引导）。
  - 两组的默认 `chat` / `embedding` 模型条目都指向**各自的计数代理**（上游同一 mock-llm 即可，模型服务配置写各自库互不干扰）。
- **核心冒烟函数 `run_smoke(base_url, label)`（供两组复用同一断言逻辑，保证“对照”口径一致）**：
  1. 轮询 `GET {base_url}/api/v1/readyz` 至 `200`（`status=="ok"`、`db=="up"`、`redis=="up"`，30s 超时）；同时验证组 B 的 `GET {base_url_worker_port}/api/v1/healthz` 也 `200`（若 worker HTTP 只挂探针按实际响应断言 200）。
  2. 管理员登录 + 改密拿新 token（`env` 初始密码首次登录 `must_change_password=true` → 改密后 `token` 可用）；通过公开管理 API 建模型服务 + `chat`/`embedding` 默认条目（若已建则复用）。
  3. 建私有 KB（带各自 `label` 前缀）→ multipart 上传含各自锚定词的 `.md` → 轮询到 `status == "ready"` 且任务 `success`。
  4. `GET /kbs/{kb}/search?q=<各自锚定词>` → `200` 且命中该 KB 文档（`total >= 1`）。
  5. 用该管理员 token 建会话并 `Ask` 一次 → SSE 收到 `done` 终态、无 `error`、历史落库 assistant 消息 1 条且引用与 SSE 一致（提问次数仅 1 次/实例，不触发限流）。
  6. 记录该组冒烟结果摘要（`kb_id`, `doc_id`, `msg_id`, `conv_id`, `search_total`, `chat_calls_delta`）。
- **对照与 `SIGTERM` 优雅停机断言**：
  1. 断言组 A 与组 B 的冒烟摘要**关键指标完全一致**：两组均完成 `文档 ready + 检索命中（search_total >= 1）+ SSE done 且落库一致 + 单实例 chat 调用计数增量 == 1`；两组 `/api/v1/readyz` 响应结构字段一致。
  2. **对组 B（拆分）验证“Worker 停机不影响 API 存活”**：先对 Worker 子进程发 `SIGTERM` → `w_proc.wait(timeout=40)` 返回 **退出码 `0`**（代码 `main.go:222–238` 捕获 `SIGTERM` 走 `cancel()` 优雅停机，正常 `exitCode` 为 0，超时 40s 会置 1 强退——所以退出码 0 是硬判据！）→ 此时 API 进程仍在运行且 `GET /api/v1/healthz` 仍为 `200`（liveness 语义）。随后对 API 进程发 `SIGTERM` → `api_proc.wait(timeout=40)` 退出码 **`0`**。
  3. **对组 A（`--mode=all`）发 `SIGTERM`**：`a_proc.send_signal(signal.SIGTERM)`，计时 `t0`，`rc = a_proc.wait(timeout=40)` → 断言 **`rc == 0`**，记录实测停机耗时 `dt`（秒，写进测试日志），断言 `dt <= 40`（满足优雅停机上限；正常无长任务阻塞时应远小于 40s）。停机后确认 `http://127.0.0.1:{portA}/api/v1/healthz` 连接失败（进程确实退出，不是只关了部分组件进程还在）。
  4. **无残留 `continuing` 占位/卡死任务核对**：在停机前（步骤 1 冒烟刚结束时）记录历史消息状态（`continuing` 全为 `false`）与文档状态（无 `processing` 悬挂）；优雅停机后再重启实例的场景由方法 11 覆盖验证，不在停机后进程已退出时去连死端口断言（避免把“进程已退出”误判为查询失败）。本方法额外启动一次组 A 新进程（复用 `dbA`/`upA`/`REDIS_DB_A`）读回历史确认停机时**没有 `continuing == true` 的悬挂占位消息**、文档 `status` 仍为 `ready`，随即再 SIGTERM 停掉并检查 `rc == 0`。
- **异常清理兜底**：`addCleanup` 中若发现子进程 `poll() is None`，先 `send_signal(SIGTERM)` 并 `wait(10)`，仍未退出才 `kill()` 并记录到测试日志（**用 `kill()` 清理掉失败的子进程不影响已判失败的用例，但绝不能在断言 `SIGTERM` 优雅退出时用 `kill()` 然后声称退出码为 0**——断言必须用首次 `send_signal(SIGTERM)` 后 `wait(40)` 拿到的真实 `returncode`）。

---

### 4.11 `AC-12` 场景 2：重启持久化一致与 `/readyz` 对 Redis 依赖探针行为

- **方法**：`test_ac12_e04_restart_persistence_and_readyz_redis_dependency`
- **前置条件**：自管理拆分实例组（`--mode=api` + `--mode=worker`），连接**本用例专属临时 `_test` 库**与专属 `REDIS_DB`；**API 与 Worker 的 `REDIS_ADDR` 都指向本用例的 Redis TCP 开关代理（§3.5）地址**（初始 `restore` 正常转发状态），代理上游指向真实 Redis。API 进程在容器/宿主机上启动后监听 `:APP_PORT`（测试从 `127.0.0.1:APP_PORT` 访问）。
- **测试数据**：管理员完成改密后的账号、默认模型服务（含**假哨兵 API Key `sk-r1-sentinel-<tag>`**，落库加密、重启靠同一 `ENCRYPTION_KEY` 解密）与默认 `chat`/`embedding` 条目、私有 KB、已 `ready` 文档 `guide.md`（含锚定 `persistmark` + hex）、一条已完成的会话（含 user 提问 + assistant 带 `[1]` 引用回答）。
- **步骤与预期断言**：

  | 阶段 | 步骤 | 预期结果与断言 |
  |---|---|---|
  | 1. 预置与快照 | 启动实例就绪后完成模型配置、上传文档到 `ready`、Ask 一次到 `done`。记录：`kb_id`、`doc_id`、文档详情 `content` 检索结果首条 `chunk_id`、会话 `conv_id` 的完整 `messages` 快照（含 `content`、`citations` 的 `chunk_id`/`seq`）、模型服务列表 `GET /admin/platform/model-services` 返回项 | 全部预置成功；`GET /api/v1/readyz` 返回 `200` 且 body 为 `{"status":"ok","db":"up","redis":"up"}`（`health.go:47`） |
  | 2. 停 API 与 Worker | 分别对 API 与 Worker 进程发 `SIGTERM`，各自 `wait(timeout=40)`；确认两者退出后，在停止状态下尝试连 API `healthz` | 两进程 `returncode` 均为 **`0`**；停机后 API 端口无 HTTP 响应（连接拒绝） |
  | 3. 原配置重启（新 PID） | 用**完全相同的 `DATABASE_URL`、`UPLOAD_DIR`、`REDIS_ADDR`（指向仍存活的 TCP 代理地址）、`REDIS_DB`、`JWT_SECRET`、`ENCRYPTION_KEY`** 和原引导环境变量重新拉起 `--mode=api` 与 `--mode=worker` 新进程（新 PID，验证不是复用旧内存） | 30s 内两者正常启动；`GET /api/v1/healthz` → `200 {"status":"ok"}`；`GET /api/v1/readyz` → `200`（`db=="up"`、`redis=="up"`） |
  | 4. 持久一致性逐项回读 | ① 原 JWT（改密后签发、用户未再改密、`JWT_SECRET` 未变）调 `GET /api/v1/auth/me`；若返回 401 则用新密码重新登录（以记录实际行为，首选断言原 token 直接可用 `200`，因 `JWT_SECRET` 与 `token_version` 均未变）；<br>② `GET /api/v1/kbs/{kb_id}`、`GET /api/v1/kbs/{kb_id}/documents/{doc_id}`；<br>③ `GET /api/v1/kbs/{kb_id}/search?q={persistmark}`；<br>④ `GET /api/v1/conversations/{conv_id}`；<br>⑤ `GET /api/v1/admin/platform/model-services`（`tenant_tok`） | ① `200`；<br>② KB 存在 `name` 一致、`document_count` 与重启前一致；文档 `status=="ready"`、文件 `status=="indexed"`；<br>③ `total >= 1`，存在 `document_id == doc_id` 且 **`chunk_id` 与重启前快照中的分块 ID 一致**（证明持久化不是重建了一套不同 chunk 糊弄）；<br>④ `messages` 长度、`role`、`content`、每条 `citations` 的 `(seq, source_index, chunk_id, document_id)` 序列与重启前快照**逐项相等**，`interrupted` 不变；<br>⑤ 原模型服务存在（按 id 匹配），其 JSON 序列化后**不包含明文哨兵串 `sk-r1-sentinel-<tag>`**（密钥脱敏/加密存储持久验证），随后发起一次新提问能正常返回 `done`（证明加密 API Key 用同一 `ENCRYPTION_KEY` 能解密调通模型） |
  | 5. 重启后新摄取活性验证 | 在 KB 中再上传一篇新 `.md`（含新锚定 `postrestart` + hex）→ 轮询至 `ready` → 检索新锚定词 | 新文档在 60s 内到 `ready` 且能检索命中（证明重启后 worker 队列消费链路已恢复工作，而非只读旧库能查、新任务卡死） |
  | 6. Redis 中断探针行为（TCP 代理 `cut()`） | 调用代理 `cut()`（关闭监听 + 关闭全部已建立双向 socket，使连接池长连接立即失效）；每 0.5s 轮询 `GET /api/v1/readyz` 直到拿到非 200（最长 12s，go-redis 探测超时上限 3s，`health.go:18` `probeTimeout=3s`） | 在 12s 内收到 `GET /api/v1/readyz` 返回 **HTTP 503**；JSON 响应同时满足：<br>• **`code == "SYS_002"`**（`CodeRedisUnreachable`；DB 仍健康，所以不应该是 `SYS_001`！`health.go:50–55` 逻辑：`dbUp && !redisUp` → `SYS_002`）；<br>• `status == "error"`、`redis == "down"`、`db == "up"`；<br>• `message` 非空、`request_id` 非空。<br>在 Redis 中断期间调 `GET /api/v1/healthz` → 立即返回 **HTTP 200** 且 body `status == "ok"`（liveness 不探测 DB/Redis，进程不重启，`health.go:74–89`） |
  | 7. 恢复探针与业务恢复（代理 `restore()`） | 调用代理 `restore()`（重新监听原端口恢复转发）；每 1s 轮询 `GET /api/v1/readyz`（最长 20s，覆盖 3s 探测与 go-redis 自动重连）→ 200 后执行一次业务冒烟（检索 `persistmark` 命中 + 新提问一次收到 `done`） | `GET /api/v1/readyz` 自动恢复 **HTTP 200**，`status=="ok"`、`db=="up"`、`redis=="up"`（无需重启 API/Worker 进程——核对当前 API 进程 `pid` 与中断前相同且 `poll() is None`！）；恢复后检索命中正常、问答能收到 `done`，证明依赖恢复后业务自愈 |

- **代理边界提醒**：若实现 TCP 代理在 `cut()` 时只关 listener 而**没有关存量已连接隧道 socket**，go-redis 的 keep-alive 长连接会继续正常使用，导致 `/readyz` 不会变 503，测试就会假失败！所以 §3.5 特别强调 `cut()` 必须**同时关闭所有存量双向 socket**（这是模拟真实 Redis 进程宕机时连接被 RST/FIN 断开的必要条件）。
- **清理**：先 `restore()` 代理确保子进程收尾时可连 Redis（让 worker 优雅停机不卡在 Redis 超时），再按 API/Worker SIGTERM 停进程，最后 `DROP` 临时 `_test` 库并 `shutil.rmtree` 上传目录。

---

### 4.12 `AC-05` E-04 场景：最小 `FETCH_ALLOW_CIDRS` 放行本地 URL 摄取并可检索

- **方法**：`test_ac05_e04_url_ingest_allowed_local_fixture_and_searchable`
- **职责边界**：本方法（E-04 首批的 1 个 `AC-05`）只负责**最小放行正路径全链路**；`AC-05` 第 2 个最低配额方法（默认未放行拒绝、重定向跳内网/元数据拦截、错误脱敏）由 **B-01 新增 `test_ac05_b01_...`** 在 D8 前覆盖（组内合计 2 个满足 §6.2 最低 2）。
- **前置条件（关键：API 与 Worker 两端一致）**：
  - 本方法自管理拉起一组**专属拆分实例**（或专属 `--mode=all` 子实例，推荐拆分以同时覆盖跨进程队列与 Worker 抓取）：API 进程与 Worker 进程的 `FETCH_ALLOW_CIDRS` **都显式设为 `"127.0.0.1/32"`**（精确最小 `/32` 回环，**禁止设 `0.0.0.0/0`**），`TRUSTED_PROXIES=""`，`APP_ENV=production`，独立 `_test` DB、独立 `REDIS_DB`、共享本实例组 `UPLOAD_DIR`。
  - 本地 HTTP 页面夹具（§3.4 `ThreadingHTTPServer`）绑定在**与 API/Worker 子进程同一宿主机**的 `127.0.0.1` 随机端口（所以测试脚本必须与 server 子进程同机运行，见 §2.1）。夹具路由 `/doc-<tag>` 返回含唯一锚定 `urlanchor`（`"urlmark" + uuid4hex`）的 HTML；记录请求命中计数 `hits` 与请求路径列表。
  - 默认 `chat`/`embedding` 模型条目已配（检索不依赖 rerank）。
- **步骤与预期断言**：
  1. 确认夹具在测试脚本侧可访问（自检：Python 直接 `GET http://127.0.0.1:<fixture_port>/doc-<tag>` 返回 200 且 body 含锚定词，同时记录自检前 `hits` 基线 `hits0`，避免后面把自检请求算进“worker 抓取次数”里：`worker_fetched_count = hits_end - hits0`）。
  2. 建私有 KB（`POST /api/v1/kbs`）→ `201` `kb_id`。确认 `GET /api/v1/kbs/{kb}/documents` `total == 0`。
  3. 提交 URL 接入：`POST /api/v1/kbs/{kb_id}/documents/url`（带 `tenant_tok` 或 KB owner/editor JWT），JSON body **`{"url": "http://127.0.0.1:" + str(fixture_port) + "/doc-" + tag}`**（字段名是 `url`，不是 `source_url` 或 `repo_url`！`document.go:239` `URL string json:"url"`）：
     - 预期 **HTTP 201** `DocumentItem`：`id > 0`、`type == "url"`（`docTypeName` = `"url"`，`service/document.go:581`）、`status == "pending"`（API 立即返回 201 异步抓取，`document.go:245`）、`source_url` == 提交的完整 URL。记下 `doc_id`。
  4. 轮询文档到 `ready`：每 0.5s `GET /api/v1/kbs/{kb_id}/documents/{doc_id}`（总超时 60s）：
     - 若变 `failed` → 立即 fail 并输出 `error`（若错误里含“地址不允许访问”说明 Worker 端 `FETCH_ALLOW_CIDRS` 没配对或与 API 不一致——正是本用例要抓的配置/代码缺陷！）；
     - 到 `ready` 后断言：`detail["source_url"] == 提交URL`（持久化源地址一致）、`detail.get("error") in (None, "")`、`files` 中存在 `status == "indexed"` 的记录、`tasks` 最新任务 `status == "success"`。
  5. **抓取副作用核对**：读取夹具服务请求计数与记录列表：断言在 `hits0` 之后夹具收到了 **≥1 次对 `/doc-<tag>` 路径的 GET 请求**（证明服务端确实从本地 HTTP 服务拉取了页面，而不是凭空返回成功）；断言夹具收到的请求中**未携带任何测试管理员密码或完整 token**（正常抓取不需要 Authorization，若有也绝不含 `sys_pwd`）。
  6. **检索命中与快照字段**：
     - `GET /api/v1/kbs/{kb_id}/search?q={urllib.parse.quote("urlmark" + uuid_part 或完整锚定 urlanchor)}` → HTTP `200`；`total >= 1`；存在至少一个 `item` 满足：
       - `item["document_id"] == doc_id`；
       - `item["content"]` 非空且包含页面正文关键词（如锚定词 `urlanchor` 或“容灾切换”）；
       - **`item["source_url"]` 非空且等于提交的 URL**（`SearchItem.SourceURL` 对 `url` 类型返回原文 URL，`search.go:78–79`）；
       - `item["file_path"]` 为 `None`（网页类型 `file_path` 为 null，`search.go:70` 注释“url 类型为 null”；`rag` chunker 对 url 文档 `file_path` 置空——此处若实现存了页面标题作 file_path，则以实测字段语义为准，**核心硬断言放在 `source_url` 精确匹配上**，`file_path` 为 null 作为严格契约校验项对照 `search.go` 注释）。
  7. **问答引用中 URL 溯源断言（本方法内加一次 Ask，用户用专属普通用户防限流）**：用专属提问用户对该 KB 建会话并 Ask 提问（问题含页面主题词），读 SSE 至 `done`：
     - 若收到 `citations` 帧且 `items` 非空（非空库且 mock 回答含 `[1]`，只要检索有命中就会发 `citations`）→ 遍历所有引用项：`item["source_url"]` 非空且等于本测试 URL、`item["file_path"]` 为 `None`（`chat_citation.go:24–33`：url 类型 `file_path` 为 null、`source_url` 为原文 URL；本 KB 只有这一篇 url 文档，所有命中都来源于它，因此所有引用 `source_url` 都必须是本 URL）——强验证引用溯源闭环！若意外无 `citations`（例如 `answer` 没引用），则判失败（mock 固定回答含 `[1]` 且有命中时必须发 `citations`，`chat_ask.go:483–486`）。
- **清理**：关闭本地 HTTP 夹具（`httpd.shutdown()` + `httpd.server_close()`）、删 KB、停子实例并 DROP 临时库。

---

## 5. 公共初始化流程：如何通过公开 API 配好模型（禁止 SQL 种子）

E-04 所有需要摄取/检索/问答的测试实例，在引导管理员改密完成后统一走以下公开 API 初始化（写入 `tests/apie2e` 的公共 `setup_models(client, tenant_jwt, mock_base_url)` helper）：

1. **用 `tenant_tok`（`tenant_admin`，`role=2`）** 调用 `POST /api/v1/admin/platform/model-services`（`router_routes.go:318` 挂 `RequireTenantAdmin`）：
   - body：`{"name": f"{PREFIX}mock-svc", "base_url": mock_base_url_for_api, "api_key": f"sk-r1-sentinel-{tag}"}`
     - `mock_base_url_for_api` = 本实例组 OpenAI 计数代理地址 + `"/v1"`（或上游 mock 直连 + `"/v1"`，例如 `http://127.0.0.1:<proxy_port>/v1`）。**代理路径必须同时转发 `/v1/chat/completions`、`/v1/embeddings`、`/v1/rerank`**，且代理上游 `MOCK_UPSTREAM` 配成 `http://127.0.0.1:<mock_port>`，转发时保留完整 `/v1/...` 路径，不要出现代理把 `/v1` 拼成 `/v1/v1` 的双重前缀（代理转发用客户端原始 `self.path` 原样转发即可）。
   - 预期 `201`，取 `svc_id = body["id"]`。
   - 可选验证：`POST /api/v1/admin/platform/model-services/{svc_id}/test`（`tenant_tok`）→ `200`，若返回 `chat`/`embedding` 字段值期望 `"ok"`（`modelcfg.go:156–159` 注释返回 `"ok"` 或 `"err: <原因>"`；首次联调确认对 mock 的返回是否包含 rerank 键——只检查已配置的 `chat`/`embedding` 值为 `"ok"`，没有配置的用途 key 可缺省）。
2. **创建默认 `chat` 条目**：`POST /api/v1/admin/platform/model-entries`（`tenant_tok`），body：
   `{"service_id": svc_id, "purpose": "chat", "model_name": "mock-chat", "params": {}, "is_default": true}` → `201`，记录返回的 `id`（`entry_chat_id`）。
3. **创建默认 `embedding` 条目**：`POST /api/v1/admin/platform/model-entries`，body：
   `{"service_id": svc_id, "purpose": "embedding", "model_name": "mock-embedding", "params": {"dimensions": 1024}, "is_default": true}` → `201`，记录 `entry_emb_id`（`params.dimensions=1024` 与 mock 返回 1024 维一致，`openai.go` 会校验 1024）。
4. **不创建默认 `rerank`**（E-04 首批不需要重排改变顺序，不配时走 RRF 且 `reranked=false`）。**不要建私有模型（`/me/chat-models`）指向回环/内网 mock**——`validateUserModelBaseURL` 要求用户私有模型必须是公网 HTTPS（拒绝 HTTP 与内网 IP，B-07 已明确此信任边界），普通用户私有模型指向 `127.0.0.1` mock 会被 422 拒绝；因此测试模型一律用 `tenant_tok` 创建**系统模型**（`OwnerUserID == nil`，`PublicEgressOnly=false` 允许内网/loopback mock，B-07 line 562–563 明确说明）。
5. **配置缓存生效注意**：`ModelConfigService` 默认配置可能走 Redis 缓存（`cmd/server/main.go:303` `kvCache`）。公开 `POST model-entries` 由 service 层负责刷新缓存，创建完默认条目后**建议直接发起一次检索或 `GET /api/v1/kbs/{kb}/search` 验证配置已生效**，不要在测试里手写 SQL 去改 `model_entries` 或删 Redis key。
6. **清理顺序（`tearDown`）**：若删除模型服务报 `409 MODEL_003`（“服务下存在条目，不可删除”），先 `DELETE /api/v1/admin/platform/model-entries/{entry_id}` 删掉条目（默认条目若有锁定保护 `MODEL_002`，先把临时 KB 删掉/或临时实例整体 DROP 库最干净）再 `DELETE` 服务。**因为 E-04 自管理模式每个实例组有独立临时 `_test` 数据库，测试结束停进程后直接 DROP 整个临时 DB 即可彻底清理所有模型/用户/会话/KB 数据**，无需在生产共享库上逐个删除默认条目！业务对象级 `addCleanup` 删除主要用于**用例之间共用同一临时库**时保持用例互不污染。

---

## 6. CI `api-e2e` job、Makefile 联调、双环境与反假绿验收方案

### 6.1 `ci.yml` 新增固定 job `api-e2e` 的配置核对清单（Qa 提需求，Ops 协助接入，目标 D4）

- **固定 job ID/名**：`api-e2e`（后续由 `Ops` 在 ruleset 中把它设为第 8 个必需状态检查 context，与现有 `workflow-lint`、`lint`、`backend`、`postgres`、`race`、`web`、`postgres-rewrite` 凑齐 8 个）。
- **触发与执行约束**：`ci.yml` 必须监听 `dev` 与 `main` push、所有 `pull_request`，以及 `workflow_dispatch`（G-04 保证）；`timeout-minutes: 20`；不使用 `continue-on-error`。
- **services**：
  - `postgres`：`image: pgvector/pgvector:pg17`，`env: {POSTGRES_USER: woodpecker, POSTGRES_PASSWORD: <CI 专用密码或 woodpecker 本地 service 密码>, POSTGRES_DB: woodpecker_test}`，`ports: ["5432:5432"]`，`options` 复用现有 `postgres` job 的 `--health-cmd pg_isready ...` 参数；
  - `redis`：`image: redis:7.2-alpine`，`ports: ["6379:6379"]`，带 `options: --health-cmd "redis-cli ping" --health-interval 5s --health-timeout 3s --health-retries 20`。
- **构建与后台辅助进程**：**不安装 Node、不跑 `npm ci`、不构建前端、不跑 Playwright**；只执行：
  - `go build -o bin/server ./cmd/server`
  - `go build -o bin/mock-llm ./cmd/mock-llm`
- **密钥与凭据生成（CI step 内生成，不明文硬编码）**：
  - 生成强随机 `JWT_SECRET` / `ENCRYPTION_KEY` / `BOOTSTRAP_SYSADMIN_PASSWORD` / `BOOTSTRAP_TENANT_ADMIN_PASSWORD`（`openssl rand -hex 32` 或 `python3 -c 'import secrets; print(secrets.token_hex(32))'`）；
  - 每个值先写 `::add-mask::<值>` 到 GitHub Actions 日志脱敏列表，再写进 `$GITHUB_ENV`（同时映射成测试框架读取的变量名，密码/密钥**不要出现在 echo 的普通日志行里**，用 `::add-mask::` 命令本身打印在日志里会被 GitHub 自动打码为 `***`）；
  - 若测试套件采用 §2.1 **自管理子进程模式**，CI 可以不在外层手工分别起 `server`——但计划 E-04 line 417 明确要求 CI job 步骤里“以 `APP_ENV=production`、强随机密钥、`BOOTSTRAP_MODE=env` 分别启动 `--mode=api` 和 `--mode=worker` 两个后台进程并轮询 `/api/v1/readyz`（带超时与失败时 `tail` 日志退出非 0）”。
  - **兼容协调方案（两种写法二选一，推荐 A 避免两套口径）**：
    - **方案 A（外层脚本起主实例组 + Python 只起生命周期专项临时子实例）**：CI 先启动 `bin/mock-llm -addr 127.0.0.1:9999` 和主实例组（`--mode=api` 端口取 `API_E2E_BASE_URL` 端口，以及配套 `--mode=worker` 独立端口）并轮询 `readyz` 200（失败 `tail` 日志并 `exit 1`），然后把 `API_E2E_BASE_URL` 指向该**外部已就绪主实例组**；Python 框架在 `API_E2E_MANAGED` 模式下识别“主实例组已由外部 CI 脚本拉起（传 `API_E2E_EXTERNAL_MAIN=1`）”——普通 CRUD/上传/检索/问答类方法（`AC-02`、`AC-03`、`AC-07` 共 6 个方法）直接在外部主实例组上各用独立 `r1-` 前缀资源执行；需要生命周期控制的 6 个方法（`AC-01` 3 个、`AC-12` 2 个、`AC-05` 1 个）由 Python 用 `API_E2E_SERVER_BIN` 拉起**自己的独立临时 `_test` 库与独立端口/Redis DB** 子进程（其中 `AC-05` 也可在外部主实例若配了 `FETCH_ALLOW_CIDRS=127.0.0.1/32` 时直接跑，推荐外部主实例直接配 `FETCH_ALLOW_CIDRS=127.0.0.1/32` 让 `AC-05` 也跑在主实例上，进一步减少子进程数量与总耗时）。
    - **方案 B（全部由 Python 自管理拉起）**：外层脚本只起 `mock-llm` 并把 `API_E2E_BASE_URL` 预留给 Python 拉起主实例组。仍满足“真实 `--mode=api` 与 `--mode=worker` 后台进程运行并轮询 `readyz`”的实质（只是拉起者从 shell 换成 Python `subprocess.Popen`），但若严格按 E-04 字面要求验收 CI shell 步骤，方案 A 更贴合任务卡文字。
    - **采用方案 A**（主实例组由 CI shell 按 E-04 原文拉起并轮询 `readyz`；框架对外部主实例只做非破坏性业务测试，绝不重启外部主实例或改它的引导密码；专项 6 个生命周期用例在 Python 内自起独立临时子实例），共享环境也按相同方式组织。此对应关系在 PR 评审时向 `woodpecker` 与后端评审人说明即可无缝通过。
- **Shell 防假绿与产物归档**：
  - 所有含管道的步骤显式 `set -euo pipefail`；
  - 运行测试：`python3 -m unittest discover -s tests/apie2e -p 'test_*.py' -v 2>&1 | tee api-e2e-results.txt`（必须 `pipefail`），并设 `PYTHONUNBUFFERED=1`；
  - 预检步骤：`command -v git`、`command -v psql`（`psql --version`）、`test -n "$API_E2E_BASE_URL"`；跑 `python3` AST 配额校验脚本确认 ≥12 且命名规范（B-01 后 ≥28 且各组满足下限——AST 脚本在 B-01 阶段同步从“≥12”切换为完整 28 门槛）；
  - 结束后无论成败归档（`if: always()`）：`server.log`、`worker.log`、`mock-llm.log`、各临时子实例日志目录、`api-e2e-results.txt`，使用 `actions/upload-artifact@v4` 保留 **14 天**（`retention-days: 14`）；上传前用脚本扫描确认日志文件不含本次生成的真实随机密钥值（防止 shell `set -x` 把 env 打出来——job 内**禁止开启 `set -x`**！）。
  - 退出前 `trap` / 收尾 step 杀掉 CI 脚本启动的后台 `server`/`worker`/`mock-llm` 进程（按记录的 PID 杀，不 `pkill -f server` 乱杀 runner 上其他进程）。

### 6.2 双环境通过、必需检查与 `make api-e2e` 联调验收清单

| 验收项 | 执行步骤 | 硬判据 | 证据（回填真实值） |
|---|---|---|---|
| 本地/共享静态计数与语法 | `python3 -m py_compile tests/apie2e/*.py`；运行策略文档 §2.2 AST 脚本（E-04 阶段断言 e04=12） | 编译 0 错；AST 计数退出码 0、E-04 顶层方法数恰为 12、无 subTest 凑数 | `<PR 链接 / 命令输出摘要>` |
| 非 `_test` / 错误 DSN 保护 | 故意把 `API_E2E_PG_ADMIN_DSN` 指向非测试库名（如库名 `woodpecker` 而非 `*_test`）运行 `make api-e2e` | 框架在创建任何表/数据前 **fail-fast 非零退出**，拒绝操作非测试库名（框架自建校验：所有临时库名模板必须含 `_test`） | `<负向命令与输出>` |
| CI `api-e2e` job 通过 | 提 E-04 PR（目标 `dev`，确认 `git diff --name-only origin/dev...HEAD -- web/` 输出为空） | job 名恰为 `api-e2e`、运行成功（`conclusion=success`）、不依赖 Node/npm、日志 artifact 归档成功 | `<GitHub run URL 待填>` |
| 共享测试环境通过 | 在 E-01 验收通过的隔离共享环境（`wp-r1-*` 或本机 Docker `wp-r1-*`）按拓扑 A/B 准备入口后执行同一命令 `API_E2E_BASE_URL=... make api-e2e` | 同一批 12 个顶层方法 100% `OK`（unittest 汇总 `Ran 12 tests`），无 `skipped`；退出码 0 | `<共享环境执行日志路径与 commit SHA 待填>` |
| `make api-e2e` 门禁 | ① 不设 `API_E2E_BASE_URL` 跑 `make api-e2e`；② 设置有效 `API_E2E_BASE_URL` 跑 `make api-e2e` | ① Makefile 立即非零退出并提示需设置 `API_E2E_BASE_URL`；② 调用 `python3 -m unittest discover -s tests/apie2e -p 'test_*.py' -v` 正常执行 | `<命令输出待填>` |
| 设为第 8 个必需检查 | 运维将 `api-e2e` 加入 `dev` 与 `main` ruleset 必需状态检查后，另开一个测试 PR 验证 | 在 `api-e2e` 未通过/ pending 状态下，GitHub 合并按钮被阻止（`mergeStateStatus` 非 CLEAN / ruleset 拦截）；`api-e2e` 变绿且其他 7 项绿后才可合并 | `<ruleset 导出片段 + 测试 PR 链接/截图存档路径待填>` |

### 6.3 反假绿红 → 绿验证方案（E-04 PR 强制证据）

在 E-04 PR 验证过程中，由 `Qa` 在同一个 PR 上**先推一次故意破坏断言的临时 commit（标红 run），再 revert/修正推一次恢复正常的 commit（转绿 run）**，PR 描述中同时贴出**红色 run URL 与绿色 run URL**（计划 E-04 line 427 硬要求）。建议做以下两组负向试验（至少执行第 1 组，第 2 组一并做证据更扎实）：

1. **负向试验 1（验证核心业务断言与 CI 阻断真实有效）**：
   - 临时修改：把 `test_ac03_e04_upload_markdown_ready_and_search_hit` 中检索命中断言临时改为要求一个**不可能存在的 `document_id`（如 `-999999`）**，或临时在 `test_ac07_e04_normal_citation_stream_and_history_consistency` 中把预期 `seq` 断言改为 `assertEqual(c0["seq"], 999)`。
   - 预期（红）：本地 `python3 -m unittest ...` 输出 `FAILED (failures=1)`、**退出码非 0**；CI `api-e2e` job **失败（failure，非 success）**；若 `api-e2e` 已设为必需检查，该 PR 合并按钮被阻止。同时检查上传产物 `server.log`/`api-e2e-results.txt` 确实包含失败断言详情（`run_id`、路径、`request_id`、帧类型摘要）。
2. **负向试验 2（验证“空库零命中”断言与“非空库假零命中”真的能区分，以及 chat 计数断言有效）**：
   - 临时修改：在 `test_ac07_e04_empty_kb_zero_hit_fixed_reply_and_zero_chat_calls` 中**故意往 `kb_empty` 里先上传一篇包含无关内容的 `.md` 并等到 `ready`**（把空库变成非空库！）再提问，其余断言不变。
   - 预期（红）：因为旧 mock 恒单位向量导致非空库向量检索命中 ≥1 条，服务端不再走 `noRetrievalAnswer` 零命中分支，而是调用 mock chat 生成带 `[1]` 的回答并发出 `citations`！测试将在 **`types == ["delta","done"]` 断言或固定文案断言或 `chat` 增量 == 0 断言处失败**，退出码非 0、CI 变红。
   - 这个负向试验同时用实验证明了计划强调的「旧 mock 恒向量使非空库零命中测不出来，必须用空库」不是纸上谈兵！
3. **恢复转绿**：通过 `git revert` 撤销临时破坏 commit（不要靠本地 stash 不推来假转绿），推送后 CI 全套必需 job 重新在最新 commit 上跑绿，将“红 run URL（失败 commit SHA）→ 绿 run URL（恢复 commit SHA）”成对贴入 E-04 PR 与 Q-03 台账。

---

## 7. 首批 12 场景执行结果回填表（当前全部未执行）

| AC | 顶层方法名 | D3 本地/CI 联调状态 | D4 CI `api-e2e` job（run URL） | D4 共享环境运行（日志/批次） | 关联缺陷单（如有） |
|---|---|---|---|---|---|
| AC-01 | `test_ac01_e04_weak_secrets_and_bootstrap_config_rejected` | Not Run | `<待填>` | `<待填>` | `<无则填—>` |
| AC-01 | `test_ac01_e04_env_bootstrap_two_admins_and_password_change` | Not Run | `<待填>` | `<待填>` | `<待填>` |
| AC-01 | `test_ac01_e04_self_register_rules_and_web_bootstrap_once` | Not Run | `<待填>` | `<待填>` | `<待填>` |
| AC-02 | `test_ac02_e04_kb_roles_nonmember_404_and_admin_audit` | Not Run | `<待填>` | `<待填>` | `<待填>` |
| AC-02 | `test_ac02_e04_api_token_read_full_scope_and_revoke` | Not Run | `<待填>` | `<待填>` | `<待填>` |
| AC-03 | `test_ac03_e04_upload_markdown_ready_and_search_hit` | Not Run | `<待填>` | `<待填>` | `<待填>` |
| AC-03 | `test_ac03_e04_sensitive_exclusion_limits_and_cleanup` | Not Run | `<待填>` | `<待填>` | `<待填>` |
| AC-07 | `test_ac07_e04_normal_citation_stream_and_history_consistency` | Not Run | `<待填>` | `<待填>` | `<待填>` |
| AC-07 | `test_ac07_e04_empty_kb_zero_hit_fixed_reply_and_zero_chat_calls` | Not Run | `<待填>` | `<待填>` | `<待填>` |
| AC-12 | `test_ac12_e04_all_mode_vs_split_mode_smoke_and_sigterm_graceful_exit` | Not Run | `<待填>` | `<待填>` | `<待填>` |
| AC-12 | `test_ac12_e04_restart_persistence_and_readyz_redis_dependency` | Not Run | `<待填>` | `<待填>` | `<待填>` |
| AC-05 | `test_ac05_e04_url_ingest_allowed_local_fixture_and_searchable` | Not Run | `<待填>` | `<待填>` | `<待填>` |
| **汇总** | **12 个顶层方法** | — | **通过数：`<待填>` / 12** | **通过数：`<待填>` / 12；连续 3 轮证据在 Q-03 回填** | 开放 P0=`<待填>`、P1=`<待填>` |
