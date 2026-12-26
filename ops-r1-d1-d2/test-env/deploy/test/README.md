# Woodpecker R1 隔离测试环境包（`deploy/test/`，E-01）

本目录只用于 R1 团队隔离联调、跨进程黑盒与容器级故障演练，**不是生产部署方案**。所有资源都在 `wp-r1-*` Docker Compose project 命名空间下，禁止操作默认 `woodpecker` project 或 `docker-compose.dev.yml` 的固定容器。

## 1. 安全硬约束（脚本已强制或需外部配合）

- **Project 命名**：所有子命令强制要求 `WP_R1_PROJECT` 匹配 `^wp-r1-...`（8..40 字符），并以 `-p "$PROJECT"` 传给 `docker compose`，即使环境里设了 `COMPOSE_PROJECT_NAME=woodpecker` 也会被覆盖。
- **端口与公网红线**：
  - 代码事实：`cmd/server/main.go:408` 将 HTTP `Addr` 写死为 `":<APP_PORT>"`（监听 `0.0.0.0`），没有绑定 IP 的配置项。
  - **拓扑 B（推荐用于共享机/云机）**：容器 `api` 在容器网内监听 `:8080`，Docker 仅发布到宿主机 `127.0.0.1:${WP_R1_API_PORT}`；`postgres`、`redis`、`mock-llm` **零宿主机端口映射**。外部访问一律走 SSH 本地转发。
  - **拓扑 A（宿主机跑 Go 二进制）**：宿主机进程直接监听 `:<APP_PORT>`（所有网卡）。默认只允许纯私网 IP 工作站使用；`start-host` 检测到主机有公网 IPv4 时默认拒绝执行（除非显式 `WP_R1_HOST_PUBLIC_ACK=1` 并已用主机防火墙+外部实测确认不可达）。公网云机请直接用拓扑 B。
- **生产模式与强密钥**：`APP_ENV=production` 写死；`envctl.sh init` 用 `openssl rand -hex` 生成纯 hex 随机密钥（无 `#`、引号、`CHANGE_ME`、URL 特殊字符），`runtime.env` 权限强制 `0600` 且保存在仓库外（`~/.local/state/woodpecker-r1/<project>/runtime.env`）。弱密钥在 `docker compose up` 前被 `preflight` 拦截；`init` 拒绝覆盖已有配置以防轮换 `ENCRYPTION_KEY` 破坏密文。
- **双库隔离防 `TRUNCATE` 互清**：运行中的 API/Worker 使用 `${APP_DB}`（`*_app_test`）；供宿主机 `go test -tags=integration`（`TEST_DSN`）与 `TruncateAll` 使用的是另一个库 `${IT_DB}`（`*_it_test`）。两库名都含 `_test`（兼容 E-02 护栏），但绝不共用，避免测试清表抹掉共享联调数据。
- **Redis 队列隔离**：每个 `wp-r1-*` project 使用**独立 Redis 容器**（带随机 `REDIS_PASSWORD`、appendonly），不同测试 run 不共享 asynq 队列 DB。
- **代理与出站默认最小**：
  - `TRUSTED_PROXIES` 默认空串（直连不信任 `X-Forwarded-For`）；反代专项测试须显式设 `ALLOW_TRUSTED_PROXIES=1` 且仍禁止 `/0`。
  - `FETCH_ALLOW_CIDRS` 默认空；只允许精确 IPv4 `/32` 且拒绝 `169.254.*`（云元数据链路本地地址）、`0.0.0.0/0`、多播地址；改后需 API 与 Worker 同时重启生效。
  - `METRICS_ALLOW_CIDRS` 默认 `127.0.0.1/32,::1/128`（`/api/v1/metrics` 的 IP 白名单用 TCP `RemoteIP`，不信 `XFF`）；从宿主机经映射端口抓取对端是 bridge 网关 IP，可能被 403，这是预期保护——可在容器内回环抓取或给专用 Prometheus 配精确 `/32`。
- **故障演练不互相干扰**：compose 所有服务 `restart: "no"`，避免 `docker kill` 被 `unless-stopped` 自动拉起掩盖崩溃窗口；`worker` `healthcheck.disable: true`（对齐 P2-16）；`api` 用 `BOOTSTRAP_MODE=env` 引导双管理员，`worker` 强制 `BOOTSTRAP_MODE=disabled` 且不注入引导密码。
- **禁用弱口令种子**：本包不运行 `scripts/seed_e2e.go`（`root/root`）。初始管理员通过 `BOOTSTRAP_SYSADMIN_*` / `BOOTSTRAP_TENANT_ADMIN_*` 强随机密码引导，首次登录强制改密（`BOOTSTRAP_FORCE_PASSWORD_CHANGE=true`）。

## 2. 非部署成员一键重建（目标：≤20 分钟）

前置：Linux 主机，Docker Engine + Compose v2（≥2.20），`openssl`、`python3`、`git`、`curl/wget`、`go`（Go 1.27，`go.mod`）；仅拓扑 A 需要宿主机 `git` 与 `go`（`fetch_git_http_test.go` 依赖宿主机 `git` 二进制；`go-git` 纯 Go 拉取不依赖容器内 `git` CLI）。

```bash
cd <仓库根目录>   # 分支为包含本 deploy/test/ 目录的版本

export WP_R1_PROJECT=wp-r1-dev1    # 每个人/每次隔离环境取唯一名字

# 1) 初始化配置与密钥（0600，仓库外）
bash deploy/test/scripts/envctl.sh init
# 可选：查看非密配置摘要 / 改 runtime.env 中端口或 CIDR 后先校验
bash deploy/test/scripts/envctl.sh preflight

# 2a) 拓扑 B（共享联调/故障演练首选，云机强制）：容器化拆分 api/worker + PG + Redis + mock-llm
bash deploy/test/scripts/envctl.sh up --topology b
bash deploy/test/scripts/envctl.sh check          # healthz=200、readyz=200、/api/v1/docs*=404

# 2b) 拓扑 A（本地私网工作站快速回归）：
# bash deploy/test/scripts/envctl.sh up --topology a
# bash deploy/test/scripts/envctl.sh start-host --workers 1
# bash deploy/test/scripts/envctl.sh check
```

### 在云机（如 `47.108.65.68`）上通过 SSH 隧道访问

云机 API 仅绑 `127.0.0.1`，本地终端建立转发后访问 `http://127.0.0.1:18080`（端口以本环境 `runtime.env` 的 `WP_R1_API_PORT` 为准）：

```bash
# 普通办公网络（直连 22 可达）
ssh -N -L 127.0.0.1:18080:127.0.0.1:<远端WP_R1_API_PORT> <ssh_user>@47.108.65.68

# 代理型沙箱（直连外网 TCP 被禁、只能走本地 HTTP 代理 127.0.0.1:18080）：
# 使用包内 ProxyCommand 透传脚本（只做 CONNECT 隧道，不代发任何认证信息）
ssh -o BatchMode=yes -o IdentitiesOnly=yes -i ~/.ssh/<你的密钥> \
  -o UserKnownHostsFile=~/.ssh/known_hosts -o StrictHostKeyChecking=accept-new \
  -o ProxyCommand="python3 $(pwd)/deploy/test/scripts/http_connect_proxy.py %h %p" \
  -N -L 127.0.0.1:18080:127.0.0.1:<远端WP_R1_API_PORT> <ssh_user>@47.108.65.68
```

## 3. 接入 mock-llm 模型服务与运行真 PG 集成测试

`mock-llm` 在拓扑 B 的 compose 内网地址为 `http://mock-llm:9999/v1`（健康检查 `/healthz`）；拓扑 A 为 `http://127.0.0.1:${WP_R1_MOCK_PORT}/v1`。模型条目按平台管理端 API 配置（与根 `README.md`“本地模型”示例一致，用 tenant-admin token 调 `POST /api/v1/admin/platform/model-services` 与 `POST /api/v1/admin/platform/model-entries` 建 `embedding`/`chat`/`rerank` 三个条目，`api_key` 可填任意测试字符串；平台系统模型 `PublicEgressOnly=false` 允许内网 base_url）。

在宿主机对拓扑 B 跑 `go test` 真 PG 集成（只碰 `IT_DB`）：

```bash
# 1) 启动拓扑 B 并额外把 PG 仅绑到 127.0.0.1:${WP_R1_PG_PORT}
bash deploy/test/scripts/envctl.sh up-it

# 2) 从 0600 runtime.env 取密码与 IT_DB 导出 TEST_DSN（不要把含密码命令贴到公开 Issue）
set -a; . "$HOME/.local/state/woodpecker-r1/${WP_R1_PROJECT}/runtime.env"; set +a
export TEST_DSN="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:${WP_R1_PG_PORT}/${IT_DB}?sslmode=disable"
go test -tags=integration -p 1 -count=1 ./...
```

## 4. 安全验收命令（QA 独立验收必跑）

```bash
# 1) 伪造 X-Forwarded-For 限流抽查（GET /api/v1/auth/bootstrap 只读接口，零账号锁定风险）
#    若 TRUSTED_PROXIES 为空且直连 API：即使每次换 XFF，也会在固定窗口 limit 内触发 429；建议放在功能测试最后执行。
bash deploy/test/scripts/envctl.sh check --xff

# 2) 外部端口不可达检查：必须另从“非云机本机”的外部机器直连执行（去掉 --http-proxy 参数）
python3 deploy/test/scripts/check_surface.py external --host 47.108.65.68 \
  --deny-ports 5432,5433,15432,6379,6380,16379,9999,19999,3000,9090,<本环境API端口若确认不公网开也加上> --timeout 4

# 3) 弱密钥拒绝启动（真实二进制层）：见运维交付报告 §3 实测证据，或本地手动：
#    APP_ENV=production JWT_SECRET=password8 ENCRYPTION_KEY=<32+位随机hex> <编译的 woodpecker> --mode=api -> 退出码 1 并报弱密钥

# 4) 宿主机 git 版本核对（fetch_git_http_test.go 依赖）
git --version

# 5) 出网与模型端点初查（在目标宿主机上执行；MODEL_API_KEY 只走环境变量，脚本不会打印）
MODEL_BASE_URL="https://<模型端点>/v1" MODEL_API_KEY="<密钥>" bash deploy/test/scripts/egress_check.sh
```

## 5. 清理与回滚（绝不误伤其他项目）

```bash
# 默认仅停止并删除本 project 容器与网络，保留数据卷和密钥文件（可复查现场）
bash deploy/test/scripts/envctl.sh down --project wp-r1-dev1

# 确认演练完成、彻底清空本环境数据卷并删除密钥文件（需显式 --confirm-project 同名）：
bash deploy/test/scripts/envctl.sh down --volumes --purge-secrets \
  --confirm-project wp-r1-dev1 --project wp-r1-dev1
```

脚本**从不执行** `docker system prune`、`docker volume prune`、不带 `-p` 的 `docker compose down`，也**从不使用 `pkill`**；`stop-host` 只终止 PID 文件指向且 `/proc/<pid>/cmdline` 含本环境专属 `$STATE_DIR/bin/` 路径的进程。

## 6. 自测入口

```bash
# 无 Docker 环境（静态/结构、护栏行为、进程生命周期、mock gh ruleset 测试）
python3 deploy/test/selftest/selftest_package.py --report-dir /tmp/wp-selftest \
  --actionlint /path/to/actionlint --ci-yml .github/workflows/ci.yml --e2e-yml .github/workflows/e2e.yml

# 有 Docker 的干净机器（在上一项基础上增加真实拓扑 B 拉起、探活、端口检查与自动清理）
python3 deploy/test/selftest/selftest_package.py --report-dir /tmp/wp-selftest-real --with-docker \
  --actionlint /path/to/actionlint --ci-yml .github/workflows/ci.yml --e2e-yml .github/workflows/e2e.yml
```

注意：E-01 独立合入而 G-04 尚未合入时，当前分支默认的 `ci.yml` 还没有 `postgres-rewrite` job；此时请用 `--ci-yml`、`--e2e-yml`、`--rulesets-dir` 显式指向包含 G-04 的工作流文件与 ruleset JSON 目录（本次交付即按此组合实测 36/36 通过；若目录中找不到 ruleset 文件则跳过对应 ruleset 断言，其余断言仍强制执行）。`Dockerfile.backend` 仅供测试，不得上传到 Release 冒充正式镜像。
