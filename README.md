# Woodpecker（啄木鸟）

AI 驱动的代码/技术文档知识库：把仓库、文档与网页摄取为可检索的知识资产，通过混合检索与流式问答获得带引用来源的回答。

## 功能特性

- **知识库管理**：多知识库、成员角色（owner/editor/member）、用户组授权、全员可见库、管理员越权审计
- **多源摄取**：文件上传、Git 仓库（HTTPS/SSH，支持凭证）、网页 URL；分块 → 向量化 → 入库，任务状态机（pending/running/ready/failed）+ fencing 防僵尸双写 + 递增重试
- **混合检索**：pgvector HNSW 向量检索 + trigram 关键词兜底，RRF 融合（k=60）+ 可选 rerank
- **流式问答**：SSE（delta → citations → done），回答带 `[n]` 引用标注，引用明细与落库一致；多轮上下文；重新生成
- **反馈闭环**：点踩原因（1-4）+ 说明，管理端可查
- **用户管理**：自助注册（默认关闭、功能开关控制）与首次管理员引导、强制改密、锁定/禁用、审计日志
- **个人资料**：登录名创建后不可改（全局唯一），可自维护昵称与头像（未上传回退首字母头像）；登录名 / 邮箱 / 手机号任一可登录，手机号更换需当前密码确认，邮箱改绑走验证码（10 分钟有效、5 次上限、60 秒冷却）
- **模型配置**：管理端配置 OpenAI 兼容服务（embeddings/chat/rerank），支持本机 Ollama

## 技术栈

Go（Gin + GORM + asynq）· PostgreSQL 17 + pgvector（多维度向量）· Redis · 自研迁移 runner（嵌入 SQL）· golangci-lint

## 快速开始

依赖：Go 1.27+、PostgreSQL（需 `pgvector` 扩展）、Redis。备用 Docker 栈见 `docker-compose.dev.yml`（映射 5433/6380）。

```bash
# 1. 准备配置
cp .env.example .env    # 按需修改；开发默认连本机 5432/6379
#    .env.example 默认 BOOTSTRAP_MODE=env，并提供本机开发用的
#    sysadmin / tenant_admin 两个初始账号（密码 password8，首次登录强制改密）。
#    生产部署必须替换全部初始密码与密钥；已有用户的升级库可设 BOOTSTRAP_MODE=disabled。

# 2. 启动（API + Worker 同进程；数据库迁移自动执行）
make run                # 等价于 go run ./cmd/server --mode=all
# 仅 API：make api      # 仅 Worker：make worker

# 3. 健康检查
curl http://127.0.0.1:8080/api/v1/healthz
curl http://127.0.0.1:8080/api/v1/readyz   # {"db":"up","redis":"up"}
```

> 生产环境必须显式注入 `JWT_SECRET` 与 `ENCRYPTION_KEY`（AES-256-GCM，32 字节）并将 `APP_ENV=production`，否则拒绝启动。

### 数据库迁移与升级

迁移在 api/worker 启动时自动执行，规则如下：

- `schema.up.sql` 是已冻结的基线，发布后不再修改；此后的结构变更写成独立文件 `schema_0001_描述.up.sql`（四位序号决定执行顺序）。
- 每个迁移文件按内容记录 SHA-256。已应用的文件内容与当前版本不一致时**拒绝启动**，避免新旧环境的表结构悄悄分叉。
- 升级时直接替换二进制或镜像后启动即可，不需要手工执行 SQL。

由旧版 runner 建的库（迁移记录没有校验和）默认同样拒绝启动：基线在此之后变更过且没有增量文件，请重建数据库。仅在确认库结构与当前迁移文件一致时，设置 `MIGRATIONS_TRUST_UNCHECKSUMMED=true` 启动一次，回填校验和后即可移除该变量。

> **2026-12-11 更新**：已兼容开发期 `5b92a1e`、`48b776d` 两代旧基线——检测到对应校验和会自动回填，并由 `schema_0001_upgrade_20261210.up.sql` 幂等补齐多向量维度、功能开关与任务字段，无需手工改库。更早基线（`a385bd8`/`720a93c`/`45e421e`）及未知校验和仍会拒绝启动，请重建数据库或先人工核对升级路径。升级前仍应先备份。

### 摄取出站策略

网页与 **HTTP(S) Git** 接入会从服务器发起出站请求，默认只允许访问**公网地址**：回环、内网（10/8、172.16/12、192.168/16）、CGNAT（100.64/10）与云元数据（169.254.169.254）一律拒绝，接入时即返回 422，而不是等到 worker 异步失败。连接固定到校验通过的 IP，HTTP 重定向的每一跳都会重新校验。

> SSH Git 同样在克隆前解析并校验全部地址，随后把连接 URL 的主机固定为本次校验通过的 IP，避免二次 DNS 解析绕过；同时忽略 `~/.ssh/config` 的 Hostname/Port 改写。SSH 必须配置 `known_hosts`（`SSH_KNOWN_HOSTS` 或默认位置），找不到有效文件时直接拒绝，不再降级为不校验主机指纹。

需要接入内网页面或自托管 Git（如内网 GitLab）时，由管理员显式放行网段：

```env
FETCH_ALLOW_CIDRS=10.0.0.0/8,192.168.1.0/24
```

- 链路本地（169.254.0.0/16）、未指定与组播地址没有放行口子。
- 拉取不经过 `HTTP_PROXY` / `HTTPS_PROXY`：经代理时目标由代理解析和连接，策略会被绕过。
- API 与 worker 都要配置：API 负责接入时校验，worker 负责连接时校验。
- **升级注意**：此前能接入的内网页面 / 内网仓库，升级后需要在两端配置放行网段，否则接入报「地址不允许访问」。

### 反向代理与客户端 IP

后端默认**不信任任何代理**：客户端 IP 取 TCP 对端地址，请求里的 `X-Forwarded-For` / `X-Real-IP` 一律忽略。这样可以防止伪造请求头绕过按 IP 的限流、污染审计记录。

经 nginx / 网关访问时必须配置可信代理，否则所有客户端都会被识别成代理自己的地址（一个用户登录失败几次就可能让全员被限流）。Compose 生产编排（`docker-compose.yml`）已为 `api` 默认注入 `TRUSTED_PROXIES=10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,127.0.0.1`（可在 `.env` 覆盖或显式置空关闭）；同机裸机 nginx 反代则在 `.env` 配置：

```env
TRUSTED_PROXIES=127.0.0.1
```

- 清单只放真正受控的反代地址；清单内的对端带来的请求头会被直接采信。
- 反代侧必须**覆盖**而不是追加 `X-Forwarded-For`（`proxy_set_header X-Forwarded-For $remote_addr;`），[nginx 模板](scripts/deploy/nginx/woodpecker.conf.template) 已按此配置。
- 指标端点 `/api/v1/metrics` 不需要鉴权，模板对它直接返回 404；Prometheus 请直接抓取 API 端口。

### 首次登录与管理员初始化

系统**没有硬编码的默认管理员**，也不再允许“第一个注册用户自动成为管理员”。首次初始化有三种方式，由 `BOOTSTRAP_MODE` 选择：

| 模式 | 行为 |
|---|---|
| `env`（默认） | 空库必须同时配置 `BOOTSTRAP_SYSADMIN_*` 与 `BOOTSTRAP_TENANT_ADMIN_*`，启动时创建后台管理员与平台管理员；已有角色不会被覆盖。已有用户但缺少某角色、且未配置对应账号时会告警跳过，不阻断升级启动 |
| `web` | 不自动创建账号；配置至少 16 字符的 `BOOTSTRAP_TOKEN` 后访问 `/setup`，一次性创建两个管理员。仅空库可用 |
| `disabled` | 关闭自动引导，适用于由 `cmd/adminctl`、种子脚本或已有完整管理员的部署 |

`.env.example` 提供的**本机开发示例账号**如下（仅用于开发，首次登录强制改密）：

| 用户名 | 密码 | 角色 |
|--------|------|------|
| `sysadmin` | `password8` | 后台管理员（运维 / 系统配置） |
| `tenant_admin` | `password8` | 平台管理员（用户 / 知识库 / 模型 / 反馈） |

> `make seed-dev` 是另一套可选的演示数据：会创建 `root`、`kb_owner`、`kb_editor`、`kb_member`，其默认密码以 `migrations/seed/seed_dev.sql` 与 `Makefile` 说明为准；不要与 `.env.example` 的引导账号混用。生产环境没有种子账号脚本，请使用上述引导配置并设置强密码（漏改模板里的 `CHANGE_ME` 会被拒绝启动）。

平台管理员创建的用户（`POST /api/v1/admin/platform/users`）首次登录强制改密（AUTH_007）。自助注册是否开放由功能开关控制；邀请注册走 `/register?invite=<token>`。

### 模型服务配置

使用**平台管理员**（`tenant_admin`，`.env.example` 中为 `tenant_admin`）登录后，在「平台管理 → 模型服务」配置；下列 curl 的 `<tenant-admin-token>` 也必须是平台管理员 token（OpenAI 兼容 API，`api_key` 任意值也可）：

```bash
# 例：接本机 Ollama（需先 ollama pull bge-m3 qwen2.5:7b）
curl -X POST http://127.0.0.1:8080/api/v1/admin/platform/model-services -H "Authorization: Bearer <tenant-admin-token>" \
  -H "Content-Type: application/json" \
  -d '{"name":"ollama-local","base_url":"http://127.0.0.1:11434/v1","api_key":"ollama"}'
curl -X POST http://127.0.0.1:8080/api/v1/admin/platform/model-entries -H "Authorization: Bearer <tenant-admin-token>" \
  -H "Content-Type: application/json" \
  -d '{"service_id":1,"purpose":"embedding","model_name":"bge-m3","is_default":true}'
curl -X POST http://127.0.0.1:8080/api/v1/admin/platform/model-entries -H "Authorization: Bearer <tenant-admin-token>" \
  -H "Content-Type: application/json" \
  -d '{"service_id":1,"purpose":"chat","model_name":"qwen2.5:7b","is_default":true}'
```

> 支持不同维度的 embedding 模型（如 768/1024/1536）。建议在模型条目 `params.dimensions` 显式声明实际输出维度；未声明时以首批返回向量长度为准。切换模型后需按知识库重建索引，检索按模型条目与维度隔离。

## 监控与告警（可选监控栈）

监控栈由独立文件 [docker-compose.monitoring.yml](docker-compose.monitoring.yml) 提供，不影响默认 `docker compose up -d` 行为：

- **Prometheus**：定时抓取 API 的 `/api/v1/metrics`（compose 内网地址 `api:8080`），也是**唯一告警求值引擎**（加载 [deploy/monitoring/alerts.yml](deploy/monitoring/alerts.yml) 的 11 条规则，通过 `alerting` 推送给 Alertmanager）。
- **Alertmanager**：分组、去重并外发 Webhook（`send_resolved: true`，同时发送 `firing` 与 `resolved`）。接收端为**标准 Alertmanager Webhook JSON**，不内置飞书/企业微信/钉钉群机器人的 `msg_type` 专有报文适配器（群机器人需前置已有适配网关或转发器）。
- **Grafana**：只展示看板（预置 `uid` 为 `woodpecker-overview` 的 `Woodpecker Overview` 看板与 Prometheus 数据源），不配置同名 Grafana 告警规则，避免双引擎重复告警。

### 前置条件与启动步骤

> **干净目录首跑必读（AC-14 实测踩坑前置说明）**
> - **`.env` 文件必须在仓库根目录实际存在**，不能只在 shell 里 `export` / `$env:` 设置变量：`docker-compose.yml` 给 `api`/`worker` 配置了 `env_file: .env`，缺少 `.env` 文件时 `docker compose` 会直接报 `env file .../.env not found`。
> - **`make monitoring-up` 会连带拉起并等待 `api` 健康**：`docker-compose.monitoring.yml` 中 `prometheus` `depends_on` `api`（`service_healthy`），而 `api` 又依赖 `postgres`、`redis` 健康，所以它会一并启动 `postgres`、`redis`、`api`。`.env` 除监控配置外还必须满足业务容器启动条件：
>   - `POSTGRES_PASSWORD`（非空；`.env.example` **默认没有这一项**，必须自行补上）；
>   - `JWT_SECRET`（非空强随机串）与 `ENCRYPTION_KEY`（**32 字节**，例如 32 个 ASCII 字符的随机串）——`docker-compose.yml` 给 `api` 固定了 `APP_ENV=production`，这两项为空时 `api` 报 `配置校验失败` 退出，最终 `make monitoring-up` 报 `dependency failed to start`；
>   - 空库管理员引导配置：`BOOTSTRAP_MODE` 缺省为 `env`，空库首次启动必须配齐 `BOOTSTRAP_SYSADMIN_USERNAME` / `BOOTSTRAP_SYSADMIN_PASSWORD` / `BOOTSTRAP_SYSADMIN_EMAIL` 与 `BOOTSTRAP_TENANT_ADMIN_USERNAME` / `BOOTSTRAP_TENANT_ADMIN_PASSWORD` / `BOOTSTRAP_TENANT_ADMIN_EMAIL`，否则 `api` 迁移后报 `首次启动引导配置不完整` 退出；若监控联调不需要创建业务管理员，也可在 `.env` 显式写 `BOOTSTRAP_MODE=disabled`（二选一）。
> - **先构建当前代码的 `api` 镜像**：`make monitoring-up` 与 `up -d api` 默认**不会重新构建本地已存在的 `woodpecker-server:latest`**。若本机已有旧 tag 镜像，会直接跑旧二进制（缺 `/api/v1/metrics` 时 Prometheus 报 `404 Not Found`、`up=0`；缺 NB-4 指标时新面板 `No data`）。启动前先执行：
>   `docker compose -f docker-compose.yml -f docker-compose.monitoring.yml build api`（也可在启动时用 `up -d --build api`）。
>   请勿在同一数据卷上先用早于自研迁移 runner 的旧镜像初始化库、再换当前二进制（基线迁移重跑可能报 `relation "users" already exists` 并陷入重启循环）。

全新干净目录（非既有生产部署）生成最小可用 `.env` 示例：

```bash
# Linux / macOS / Git Bash：生成随机密钥（ENCRYPTION_KEY 为恰好 32 个 ASCII 字符 = 32 字节）
JWT_SECRET_VAL="$(openssl rand -base64 32)"
ENC_KEY_VAL="$(LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c 32)"
PG_PASS_VAL="$(openssl rand -hex 16)"
cat > .env <<EOF
POSTGRES_USER=woodpecker
POSTGRES_DB=woodpecker
POSTGRES_PASSWORD=${PG_PASS_VAL}
JWT_SECRET=${JWT_SECRET_VAL}
ENCRYPTION_KEY=${ENC_KEY_VAL}
GRAFANA_ADMIN_PASSWORD=$(openssl rand -hex 16)
BOOTSTRAP_MODE=env
BOOTSTRAP_SYSADMIN_USERNAME=sysadmin
BOOTSTRAP_SYSADMIN_EMAIL=sysadmin@woodpecker.local
BOOTSTRAP_SYSADMIN_PASSWORD=$(openssl rand -hex 16)
BOOTSTRAP_TENANT_ADMIN_USERNAME=tenant_admin
BOOTSTRAP_TENANT_ADMIN_EMAIL=tenant@woodpecker.local
BOOTSTRAP_TENANT_ADMIN_PASSWORD=$(openssl rand -hex 16)
# 指向本机测试接收容器（见运行手册 §7.3 方法 A 的容器化接收器示例），生产请换成真实告警网关地址
ALERT_WEBHOOK_URL=http://ac14-webhook:18099/webhook
EOF
```

```powershell
# Windows PowerShell 等价示例（仅在全新空目录生成 .env，勿覆盖既有生产 .env）
$rand32 = -join ((48..57 + 65..90 + 97..122) | Get-Random -Count 32 | ForEach-Object { [char]$_ })
$bootPass1 = -join ((48..57 + 65..90 + 97..122) | Get-Random -Count 24 | ForEach-Object { [char]$_ })
$bootPass2 = -join ((48..57 + 65..90 + 97..122) | Get-Random -Count 24 | ForEach-Object { [char]$_ })
@(
  "POSTGRES_USER=woodpecker",
  "POSTGRES_DB=woodpecker",
  "POSTGRES_PASSWORD=$rand32",
  "JWT_SECRET=$rand32$rand32",
  "ENCRYPTION_KEY=$rand32",
  "GRAFANA_ADMIN_PASSWORD=$(-join ((48..57 + 65..90 + 97..122) | Get-Random -Count 24 | ForEach-Object { [char]$_ }))",
  "BOOTSTRAP_MODE=env",
  "BOOTSTRAP_SYSADMIN_USERNAME=sysadmin",
  "BOOTSTRAP_SYSADMIN_EMAIL=sysadmin@woodpecker.local",
  "BOOTSTRAP_SYSADMIN_PASSWORD=$bootPass1",
  "BOOTSTRAP_TENANT_ADMIN_USERNAME=tenant_admin",
  "BOOTSTRAP_TENANT_ADMIN_EMAIL=tenant@woodpecker.local",
  "BOOTSTRAP_TENANT_ADMIN_PASSWORD=$bootPass2",
  "ALERT_WEBHOOK_URL=http://ac14-webhook:18099/webhook"
) | Set-Content -Path .env -Encoding utf8
```

按场景补齐其余变量：

1. **Grafana 管理员密码**：在 `.env` 中设置 `GRAFANA_ADMIN_PASSWORD`，必须非空且不能含 `CHANGE_ME` / `change_me` 占位（否则 `make monitoring-up` 前置检查拒绝启动）。
2. **外部告警接收端**：在 `.env` 中设置 `ALERT_WEBHOOK_URL`（标准 Alertmanager Webhook 地址，`http`/`https`）；若接收端需要鉴权，另设 `ALERT_WEBHOOK_BEARER_TOKEN`（可选）。如只想在本机查看不外发，必须显式设置 `ALERT_WEBHOOK_DISABLED=1`（stdout 会打印含“未配置外部告警通知”的警示）。不设 URL 又不显式禁用时，`make monitoring-up` 在渲染阶段非零退出，不会拉起任何监控容器。
   - **改 URL / Token / 禁用开关后必须强制重建 Alertmanager**：Alertmanager 通过只读 bind mount 挂载 `.runtime/monitoring` 且未开启 `/-/reload`，仅改这些变量后再跑 `make monitoring-up` **不会重建或重启 Alertmanager**，它仍按内存中的旧配置（旧 URL、旧 token 或旧的本地禁用接收器）投递。改完请先渲染再执行 `docker compose -f docker-compose.yml -f docker-compose.monitoring.yml up -d --force-recreate alertmanager`（详见运行手册 §6.3）。
   - 本地自建接收器注意：Alertmanager 运行在容器中，`ALERT_WEBHOOK_URL` 里的 `127.0.0.1` 指 **Alertmanager 容器自身**而非宿主机；`alertmanager` 服务也未默认配置 `host.docker.internal` 的 `extra_hosts`。本机联调建议把接收器作为容器接入 compose 网络并用服务别名访问（现成命令见运行手册 §7.3 方法 A）。
3. **指标来源白名单配合**：`/api/v1/metrics` 不需要登录鉴权，但受 `METRICS_ALLOW_CIDRS`（基于 TCP 对端 IP，不信任 `X-Forwarded-For`）限制：
   - 生产环境（`APP_ENV=production`）代码默认白名单是 `127.0.0.1/32,::1/128`（仅本机回环），**跨容器 Prometheus 抓取会被 403 拒绝**。
   - 使用 Compose Prometheus 抓取时，请在 `.env` 把 `METRICS_ALLOW_CIDRS` 显式设为包含回环与 **Prometheus 容器内网 IP/32（或最小 compose 子网）** 的列表，例如 `METRICS_ALLOW_CIDRS=127.0.0.1/32,::1/128,172.20.0.10/32`（具体 IP/网段用 `docker inspect` 或 `docker network inspect` 查询），然后执行 `docker compose -f docker-compose.yml -f docker-compose.monitoring.yml up -d api` 重建 API 生效（带全两个 `-f` 可避免 compose 把监控服务误报为 orphan）（仅 `restart` 不会重读 `.env` 环境变量；`METRICS_ALLOW_CIDRS` 经 `env_file` 传入容器，改 `.env` 后 `up -d api` 会自动 recreate `api`）。若 `METRICS_ALLOW_CIDRS` 只在命令行环境临时设置而未写进 `.env`，`api` 容器内同样读不到——必须写进 `.env` 或通过 compose `environment` 注入。
   - 区分 `403` 与 `404`：抓取返回 **`403`** 是白名单未放行；返回 **`404`** 说明目标二进制根本没有 `/api/v1/metrics` 路由（多为复用了本地旧 `woodpecker-server:latest` 镜像），放行白名单无效，须先 `build api` 重建镜像。
   - 仓库 [nginx 模板](scripts/deploy/nginx/woodpecker.conf.template) 对公网路径 `/api/v1/metrics` 固定返回 `404`，Prometheus 请直接抓取 API 端口而非经 nginx 抓取。
4. **本机验收/隔离测试的项目名与 Python 命令**：
   - 仓库两个 compose 文件均写了顶层 `name: woodpecker`。若本机已有项目名为 `woodpecker` 的业务容器/数据卷，默认 `make monitoring-up` 会复用该项目网络与命名卷并可能按当前配置重建既有容器。隔离测试请在同一 shell 中先设置 `COMPOSE_PROJECT_NAME`（如 `wp-r1-obs-ac14`）后再执行所有 `make` / `docker compose` 命令（`COMPOSE_PROJECT_NAME` 优先级高于 compose 文件顶层 `name:`）。
   - `Makefile` 默认 `PYTHON ?= python3`。没有 `python3` 命令的系统（如多数 Windows 环境只有 `python`）请执行 `make PYTHON=python monitoring-up`（或 `export PYTHON=python` / `$env:PYTHON="python"` 注入 make 进程环境；**写在 `.env` 里对 make 无效**，因为 Makefile 不加载 `.env`）。

### 命令与访问入口（默认仅绑回环，BREAKING）

```bash
make monitoring-test   # 离线自检（Linux/POSIX 门禁）：渲染脚本单测 + 与 compose 同镜像 promtool check config / rules 及 test rules
make monitoring-up     # 先渲染并预检配置到 .runtime/monitoring，再 up -d prometheus alertmanager grafana（会连带确保 api 健康）
make monitoring-down   # 停止监控三件套（保留数据卷与配置；不会停止被连带拉起的 api/postgres/redis）
```

> Windows 无 `python3` 时把上面 `make monitoring-*` 改为 `make PYTHON=python monitoring-*`。另外 `make monitoring-test` 的单测断言 POSIX `0700`/`0600` 权限位，在 Windows 原生文件系统上会因权限位模拟差异失败，请在 Linux / CI / Linux 容器中运行。`make monitoring-down` 仅 `stop` 监控三件套，彻底清理本次测试全部资源（含连带拉起的 `api`/`postgres`/`redis`、数据卷与网络）请在**同一项目名**下执行 `docker compose -f docker-compose.yml -f docker-compose.monitoring.yml -p <项目名> down -v --remove-orphans`（确认该项目确为本次测试专用，勿对共享/生产项目执行 `down -v`）。

- `make monitoring-up` 会先用标准库 Python 脚本 [scripts/deploy/render_alertmanager_config.py](scripts/deploy/render_alertmanager_config.py) 把 Alertmanager 配置渲染到 `.runtime/monitoring/`（目录 `0700`、`alertmanager.yml` 与 `token` 文件 `0600`）。根 `.gitignore` 已忽略 `/.runtime/`；Bearer token 只写入独立的 `0600` token 文件并由 YAML 的 `credentials_file` 引用，不内联进 YAML。
- **默认宿主机端口只绑定 `127.0.0.1`**：`3000`（Grafana）、`9090`（Prometheus）、`9093`（Alertmanager）。从其它机器远程访问优先使用 SSH 隧道：

```bash
ssh -N -L 3000:127.0.0.1:3000 -L 9090:127.0.0.1:9090 -L 9093:127.0.0.1:9093 user@<服务器>
# 本地浏览器访问 http://127.0.0.1:3000 、http://127.0.0.1:9090 、http://127.0.0.1:9093
```

- 确需跨机器直接访问时才显式设置 `PROMETHEUS_BIND` / `GRAFANA_BIND` / `ALERTMANAGER_BIND`（如 `0.0.0.0`），并自行加防火墙白名单或前置鉴权（Prometheus 与 Alertmanager 本身无登录鉴权）。
- 完整配置说明、指标字典、11 条告警排查 PromQL、手动测试告警 firing/resolved 步骤与回滚步骤见运行手册：[docs/runbook/observability-and-alerts.md](docs/runbook/observability-and-alerts.md)。

### `/api/v1/metrics` 指标类别

- **既有基础指标（7 族，名称与 label 键保持兼容）**：HTTP 请求与耗时与在途数（`woodpecker_http_requests_total`、`woodpecker_http_request_duration_seconds`、`woodpecker_http_in_flight`）、阶段耗时与失败计数（`woodpecker_stage_duration_seconds`、`woodpecker_stage_failures_total`）、首 token 延迟（`woodpecker_llm_first_token_seconds`）、asynq 队列任务深度（`woodpecker_asynq_queue_tasks`）。
- **NB-4 新增指标（随 NB-4 PR-1～PR-4 引入；PR-5 提供告警规则、Alertmanager 与看板）**：
  - 阶段调用结果计数：`woodpecker_stage_calls_total`（`stage` × 互斥 `outcome=success/timeout/error/cancelled`；`query_rewrite` 仅统计真实发起模型调用的次数，缓存命中与开关关闭不计入）；
  - 检索与 rerank：`woodpecker_retrieval_requests_total`（四结果桶，区分原始零候选与 rerank 截空）、`woodpecker_rerank_step_total`（`applied`/`unconfigured`/`failed`）；
  - 问答终态与引用：`woodpecker_qa_terminal_total`、`woodpecker_qa_terminal_duration_seconds`、`woodpecker_qa_citation_retry_total`（仅统计进入生成执行流程的请求，前置 422/403/404/429 由 HTTP 指标统计）；
  - 队列与摄取采集器：`woodpecker_queue_metrics_last_success_timestamp_seconds`、`woodpecker_workers_online`、`woodpecker_ingest_metrics_last_success_timestamp_seconds`、`woodpecker_ingest_backlog_age_seconds`、`woodpecker_ingest_finished_tasks_window`、`woodpecker_ingest_stale_running_tasks`。
- 所有指标 label 仅使用受控枚举标签，不包含 `kb_id`、`user_id`、模型名或问题/答案/错误原文；Worker 进程不监听 HTTP 端口，其队列与任务健康指标由 API 侧采集器统一暴露。

## 开发命令

```bash
make help          # 全部命令
make build         # 编译到 bin/
make test          # 全量单元测试
make integration   # 集成测试（默认临时 SQLite，无需 PostgreSQL；TEST_DSN 可切 PG 对拍）
make lint          # golangci-lint run
make vet / fmt     # 静态检查 / 格式化
make clean         # 清理编译与运行产物（白名单制，不动 docs/ 与 md/）
make api-docs      # swag init 生成 docs/swagger.json（OpenAPI 事实源）
make monitoring-test   # 监控离线自检（promtool + 渲染脚本单测）
make monitoring-up     # 渲染配置并启动监控栈（Prometheus + Alertmanager + Grafana，默认仅绑 127.0.0.1）
make monitoring-down   # 停止监控栈
```

## API 文档

- 在线接口列表：`APP_ENV=development` 启动后访问 `/api/v1/docs/index.html`；`production`/`prod` 等非开发环境不注册该路由（返回 404）
- OpenAPI 契约事实源：handler 的 swaggo 注解；`make api-docs` 本地生成 `docs/swagger.json`（被 `.gitignore` 忽略、不入库），仓库入库并由 CI 校验无漂移的是 `docs/docs.go` 与前端 `web/src/api/openapi.json`、`web/src/api/schema.d.ts`
- 接口契约同步 Apifox：`make api-sync`（只新增）/ `make api-sync-overwrite`（全量覆盖），同步前自动备份
- 统一响应：成功直接返回数据对象/分页信封；失败 `{"code","message","request_id"}`，错误码见 `internal/httpx/errcode.go`
- 路径约定：全部后端端点（含健康探针与 MCP）统一在 `/api/v1` 下，根路径只服务前端页面；`docs/swagger.json` 的 paths 写完整路径（不使用 basePath），新增接口的 swag `@Router` 注解须自带 `/api/v1` 前缀

## MCP Server（AI 辅助开发接入）

IDE Agent（Cursor / Claude Code / Trae）可通过 MCP 协议查询知识库（检索 + 带引用问答）。两种接入形态：

```bash
# HTTP 远程接入（M17，团队共享推荐）：server 自带 /api/v1/mcp 端点，客户端免安装
#   客户端配置 url: http://wp.corp:8080/api/v1/mcp + header "Authorization: Bearer wpk_xxx"

# 本机 exe（M16，stdio）：
go build -o woodpecker-mcp.exe ./cmd/mcp-server
woodpecker-mcp -server http://localhost:8080 -token wpk_xxx   # token 在网页端个人 API Token 页生成
```

四工具：`list_kbs` / `search` / `ask` / `get_document`；鉴权与权限沿用个人 API Token（M15）。

- 远程 MCP 客户端配置示例：`{"mcpServers":{"woodpecker":{"url":"http://wp.corp:8080/api/v1/mcp","headers":{"Authorization":"Bearer wpk_xxx"}}}}`（`wpk_` token 在网页端「个人 API Token」页生成，明文仅展示一次）。
- 工具回环地址：MCP 工具在本进程内回环调用 REST API，默认走 `http://127.0.0.1:{APP_PORT}`；容器内以非本机服务名回环时可用 `MCP_SELF_URL` 指定（如 `http://api:8080`）。
- 常见排障：同机 Nginx 以 `proxy_pass http://127.0.0.1:8080` 转发且 `proxy_set_header Host $host`（把 Host 改为非 loopback 域名）时，MCP SDK 默认的 DNS rebinding 防护会返回 403——仅该部署形态设 `MCP_DISABLE_LOCALHOST_PROTECTION=true`；功能开关 `mcp` 关闭时 `/api/v1/mcp` 也不可用（管理端「功能开关」开启）。

## 目录结构

```
cmd/server/            服务入口（--mode=all|api|worker）
cmd/mcp-server/        MCP Server 入口（stdio，独立进程）
internal/config        环境配置（.env + .env.{APP_ENV} 分环境加载）
internal/handler       HTTP 层（swaggo 注解）
internal/service       业务层
internal/repo          存储层（检索 SQL 手写，表结构见 migrations/schema.up.sql）
internal/worker        摄取流水线（asynq worker）
internal/llm           Provider（OpenAI 兼容 embeddings/chat/rerank）
internal/rag           分块
internal/mcpserver     MCP 工具层（四工具 + stdio/Streamable HTTP 双传输）
migrations/            嵌入 SQL 迁移（自研 runner；schema.up.sql 为已冻结的基线，后续变更写成 schema_0001_描述.up.sql，只增不改）
docs/                  swag 生成的 OpenAPI spec
```

## 已知限制

- 集成/探针测试默认使用临时 SQLite（纯 Go 驱动，每个包/用例独立库，无需 PostgreSQL）；设置 `TEST_DSN` 可切回 PostgreSQL 对拍。生产/开发服务仍强制 PostgreSQL + pgvector
- 模型连通性测试接口对 embedding+chat 双模型串行冷启动可能超过客户端超时
- 引用事件在生成完成落库后才发送；客户端中途断开时正文仍带 `[n]` 标记可自行解析
- **实现状态（2026-12-13）**：审查报告中的 P0/P1、P2（D6–D18、D23）与 P3（D19–D22）已修复；D18 保留「最多 50 条混合检索候选」的设计上限，但会通过 `truncated` 明确提示，不提供全量深分页。邮件可靠性为“先落库后发送”，不含 outbox 自动重试。
- **告警阈值仍为试点初值**：11 条告警中的 `0.2`（20%）、`0.5`（50%）、`0.02`（2%）比例阈值与计数/时长下限均为未经过真实业务标定的初始值，不作为生产 SLA；上线后需按实际基线噪声调整 `deploy/monitoring/alerts.yml` 中的数值并重跑 `make monitoring-test`。
- **Worker 无独立 HTTP 指标端口**：`--mode=worker` 进程不启动 HTTP 监听、不暴露指标端点；队列深度、在线 Worker 数与摄取任务聚合指标由 API 进程内的周期只读采集器采集后统一从 API `/api/v1/metrics` 暴露，采集故障时需结合“最后成功采集时间戳”新鲜度指标/告警判断 gauge 是否为旧值。
- **窗口 gauge 语义边界**：`woodpecker_ingest_finished_tasks_window` 是“近 15m 内完成且当前状态为 success/failed 的行数”窗口快照，重试改变状态会在桶间移动，**禁止对其使用 `rate()`**；多 API 副本查询同一共享数据库得到相同数值，不能跨副本 `sum` 当作独立任务完成数。
- **阶段与问答指标分母口径差异**：`woodpecker_stage_duration_seconds` 在部分阶段仅记录成功完成路径的耗时（不含失败/取消提前返回），其 P95 不等于覆盖全部终态的严格 SLA；`woodpecker_stage_calls_total{stage="query_rewrite"}` 不含本地缓存命中与开关关闭未调用模型的请求；`woodpecker_qa_terminal_total` 分母不含进入生成前的 422/403/404/429。
- **Alertmanager v0.27.0 Webhook 超时口径**：该版本 `webhook_configs` 无 per-webhook `timeout` 字段，单次出站通知超时由路由 `group_interval`（当前默认 `1m`，Alertmanager 下限 `10s`）决定；`ALERT_WEBHOOK_TIMEOUT`（默认 `10s`）仅由渲染脚本做格式校验，不写入 YAML。
- **外部群机器人直连限制**：告警外发只支持标准 Alertmanager Webhook JSON 接收端；飞书/企业微信/钉钉自定义群机器人需在前面放置协议适配网关/转发器，不支持把 `ALERT_WEBHOOK_URL` 直接填为群自定义机器人地址。

## 开源协议（License）

本项目采用**双许可**模式发布，使用时二者择一：

- **开源许可：AGPL-3.0-only** —— 个人、学习、研究、非营利用途，以及接受 AGPL 全部义务（包括通过网络服务对外提供也须开源修改源码）的商业主体，可免费使用、修改与分发
- **商业许可** —— 不希望受 AGPL-3.0 约束的商业闭源使用（如闭源 SaaS、企业内部商用）需向作者购买商业授权

商业授权请联系：[GitHub Issues](https://github.com/Rick-C173/woodpecker/issues)。完整协议文本见 [LICENSE](./LICENSE)。
