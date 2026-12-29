# Woodpecker R1 隔离测试环境包（`deploy/test/`，E-01）

本目录只用于 R1 团队隔离联调、跨进程黑盒与容器级故障演练，**不是生产部署方案**。所有资源都在 `wp-r1-*` Docker Compose project 命名空间下，禁止操作默认 `woodpecker` project 或仓库根 `docker-compose*.yml` 的固定容器/项目。

## 1. 安全与资源硬约束（脚本已强制或需外部配合）

- **Project 命名与隔离**：所有子命令强制 `WP_R1_PROJECT` 匹配 `^wp-r1-...`（8..40 字符，小写字母/数字/连字符），并以 `-p "$PROJECT"` 传给 `docker compose`（即使环境里有 `COMPOSE_PROJECT_NAME=woodpecker` 也会被覆盖）。不写顶层 `name:`、不写固定 `container_name`；每个 project 拥有独立的命名卷（`pg_data`/`redis_data`/`uploads_data`）、独立 bridge 网络（`e01_net`）、独立镜像标签（`<project>-app:e01`）与独立 Redis 队列实例。
- **端口与公网红线**：
  - 代码事实：`cmd/server/main.go` 将 HTTP `Addr` 写死为 `":<APP_PORT>"`（容器内监听 `0.0.0.0`）；纯 worker 模式**不启动 HTTP 服务**，因此 worker 不映射任何宿主机端口。
  - **所有宿主机发布端口只绑 `127.0.0.1`**：拓扑 B 中 `api`（默认 18080）、`postgres`（默认 15432）、`redis`（默认 16379）、`mock-llm`（默认 19999）全部只映射到 `127.0.0.1` 高位端口（自动探测空闲端口），不占默认 8080/5432/6379/9999，也绝不绑 `0.0.0.0`。外部访问一律走 `ssh -L` 隧道。
  - **拓扑 A（宿主机跑 Go 二进制）**：仅用于纯私网工作站；检测到公网 IPv4 默认拒绝 `start-host`（除非显式 `WP_R1_HOST_PUBLIC_ACK=1` 并自担防火墙核验责任）。公网云机禁止用拓扑 A。
- **内存、CPU 与并发收敛（面向 2 核 / 1.6 GiB + 2 GiB swap 云机）**：
  | 服务 | `mem_limit` | `mem_reservation` | `memswap_limit` | `cpus` | `pids_limit` | 关键进程内约束 |
  |---|---|---|---|---|---|---|
  | postgres | 320m | 128m | 384m | 0.75 | 128 | `shared_buffers=48MB`、`max_connections=30`、`work_mem=2MB` |
  | redis | 112m | 32m | 160m | 0.5 | 64 | `maxmemory=48mb` + `noeviction` + 随机 `requirepass` |
  | mock-llm | 80m | 24m | 80m | 0.25 | 64 | `GOMEMLIMIT=64MiB`、`GOMAXPROCS=1` |
  | api | 192m | 64m | 224m | 0.75 | 128 | `GOMEMLIMIT=128MiB`、`DB_MAX_OPEN_CONNS=8`、`DB_MAX_IDLE_CONNS=2` |
  | worker | 256m | 64m | 320m | 0.75 | 128 | `GOMEMLIMIT=176MiB`、`DB_MAX_OPEN_CONNS=8`、`DB_MAX_IDLE_CONNS=2` |
  - 全部 `mem_limit` 之和为 **960 MiB**，给 OS、dockerd/containerd 预留 >450 MiB RAM 与完整 2 GiB swap；脚本**绝不调 `vm.overcommit_memory`、不删 swap**。
  - `envctl.sh up --topology b` 默认**分阶段启动**：构建一次共享镜像 → `postgres`（等健康）→ `redis`+`mock-llm`（等健康）→ 创建独立 `IT_DB` → `api`（执行迁移、等 healthz 健康）→ `worker`（`BOOTSTRAP_MODE=disabled`）。任一阶段失败立即停止，不继续叠加服务。
  - 代码内 asynq worker `Concurrency` 目前硬编码为 4（`internal/worker/worker.go`）；本包通过 cgroup `cpus`、`mem_limit`、`GOMEMLIMIT` 与低 DB 连接池约束其资源上限。若业务负载过大导致 worker OOMKilled，应减少摄取并发或升配，而不是放宽主机 overcommit。
  - 日志统一 stdout（`LOG_TO_FILE=false`），依赖 Docker daemon `json-file` `max-size=10m`、`max-file=3`（见 §2 宿主机引导脚本）。
- **生产模式与强密钥**：`APP_ENV=production` 写死；`init` 用 `openssl rand -hex` 生成纯 hex 随机密钥，`runtime.env` 强制 `0600` 且位于仓库外（默认 `~/.local/state/woodpecker-r1/<project>/runtime.env`，目录 `0700`）。弱密钥在 `docker compose up` 前被 `preflight` 拦截；`init` 拒绝覆盖已有 `runtime.env` 以防轮换 `ENCRYPTION_KEY` 破坏已加密数据。
- **双库隔离防 `TRUNCATE` 互清**：运行中服务连 `${APP_DB}`（`wp_r1_*_app_test`）；集成测试清表专用 `${IT_DB}`（`wp_r1_*_it_test`），两者都含 `_test` 且绝不相同。
- **代理与出站默认最小**：`TRUSTED_PROXIES` 默认空（直连不信任 `X-Forwarded-For`）；`FETCH_ALLOW_CIDRS` 默认空（只允许精确 IPv4 `/32`，禁 `0.0.0.0/0`、禁 `169.254.*` 元数据地址）；`METRICS_ALLOW_CIDRS` 默认 `127.0.0.1/32,::1/128`（`/api/v1/metrics` 校验 TCP `RemoteIP` 而非 `XFF`）。
- **故障演练与引导纪律**：全部服务 `restart: "no"`（避免 `docker kill` 被自动拉起掩盖；宿主机重启后需用 `envctl.sh up` 或 `docker compose ... up -d` 手动恢复）；worker `healthcheck.disable: true`（无 HTTP 端口）；不使用 `seed_dev.sql` / `root`/`root` 弱口令种子。

## 2. 宿主机 Docker 基线安装（Ubuntu 24.04）

在干净 Ubuntu 24.04 上（需 root，脚本内置 GPG 指纹与 apt 模拟安全检查）：

```bash
sudo bash deploy/test/scripts/bootstrap_docker_ubuntu.sh
# 国内云机若拉镜像走镜像加速器（已写入 daemon.json registry-mirrors）：
sudo REGISTRY_MIRRORS_JSON='["https://docker.m.daocloud.io","https://docker.1ms.run"]' \
  bash deploy/test/scripts/bootstrap_docker_ubuntu.sh
```

脚本特性：使用阿里云 docker-ce 源（可用 `DOCKER_APT_BASE=https://download.docker.com/linux/ubuntu` 切回官方源），校验官方 Docker GPG 指纹 `9DC858229FC7DD38854AE2D88D81803C0EBFCD88`，配置 `json-file` 日志滚动（`10m` × `3`），安装 `docker-ce`、`docker-ce-cli`、`containerd.io`、`docker-buildx-plugin`、`docker-compose-plugin`，运行 `hello-world` 验证。**不修改 UFW、不停用/卸载 ssh/sshd**。

## 3. 一键重建（拓扑 B，推荐 ≤20 分钟）

前置：Docker Engine + Compose（≥v2.20），`openssl`、`python3`、`bash`、`curl`；仅拓扑 A 或宿主机跑 `go test` 需要宿主机 Go 1.27 与 `git`。

### 方式 A：目标机本地源码构建（默认，适合内存充足的工作站）

```bash
cd <仓库根目录>
export WP_R1_PROJECT=wp-r1-dev1
bash deploy/test/scripts/envctl.sh init
bash deploy/test/scripts/envctl.sh preflight
bash deploy/test/scripts/envctl.sh up --topology b
bash deploy/test/scripts/envctl.sh check
```

### 方式 B：外部交叉编译静态二进制后上传打包（小内存云机首选）

不在云机上跑 Go 编译或 `npm ci`，避免编译期 OOM：

```bash
# 1) 在有网络的笔记本/CI（Linux/macOS/Windows 均可）执行：
cd web && npm ci && npm run build && cd ..
go run scripts/embed_web.go     # 若不想内嵌前端可跳过，仅 API 不受影响
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '-s -w' -o out/woodpecker ./cmd/server
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '-s -w' -o out/mock-llm ./cmd/mock-llm

# 2) 上传到目标机预编译目录（路径不得含空格）：
#    /opt/e01-prebuilt/Dockerfile   （由 deploy/test/Dockerfile.prebuilt 原样复制重命名）
#    /opt/e01-prebuilt/woodpecker
#    /opt/e01-prebuilt/mock-llm
#    chmod 0755 /opt/e01-prebuilt/woodpecker /opt/e01-prebuilt/mock-llm

# 3) 在目标机初始化并启动：
export WP_R1_PROJECT=wp-r1-e01-cloud
export WP_R1_PREBUILT_CONTEXT=/opt/e01-prebuilt
export APK_MIRROR=mirrors.aliyun.com   # 国内云机可选；默认 dl-cdn.alpinelinux.org
bash deploy/test/scripts/envctl.sh init          # 会把上述三项写入 0600 runtime.env
bash deploy/test/scripts/envctl.sh preflight
bash deploy/test/scripts/envctl.sh up --topology b
bash deploy/test/scripts/envctl.sh check
```

## 4. 通过 SSH 隧道访问（云机强制）

云机上 `WP_R1_API_PORT` 等端口只绑 `127.0.0.1`，本地建立隧道后访问：

```bash
# 读取远端 0600 runtime.env 中的端口（不要在公开频道贴含密码整文件）：
ssh root@47.108.65.68 "grep -E '^(WP_R1_.*_PORT)=' ~/.local/state/woodpecker-r1/<project>/runtime.env"

# 将本地端口转发到远端回环（示例本地 18080 → 远端 API 端口）：
ssh -N -L 127.0.0.1:18080:127.0.0.1:<远端WP_R1_API_PORT> root@47.108.65.68
# 浏览器打开 http://127.0.0.1:18080/ ；健康检查 /api/v1/healthz、/api/v1/readyz。
```

初始管理员为 `sysadmin_init` / `tenantadmin_init`，密码只在目标机 `runtime.env`（0600）。首次登录强制改密（`BOOTSTRAP_FORCE_PASSWORD_CHANGE=true`），交接密码须通过团队密码管理工具/私有渠道一对一移交，**严禁写进 PR、Issue 或公开文档**。

接入容器内 `mock-llm`：在平台模型配置中使用 `http://mock-llm:9999/v1`（系统模型 `PublicEgressOnly=false`），`api_key` 任意测试串。

## 5. 真 PG 集成测试（只碰 `IT_DB`）

PG 已默认绑在 `127.0.0.1:${WP_R1_PG_PORT}`；若测试在宿主机执行：

```bash
WP_R1_PROJECT=wp-r1-dev1 bash deploy/test/scripts/envctl.sh up-it
set -a; . "$HOME/.local/state/woodpecker-r1/wp-r1-dev1/runtime.env"; set +a
export TEST_DSN="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:${WP_R1_PG_PORT}/${IT_DB}?sslmode=disable"
go test -tags=integration -p 1 -count=1 ./...
# 切勿把 TEST_DSN 指向 APP_DB（${APP_DB}），否则清表测试会清空联调数据。
```

## 6. 安全验收命令（QA 独立验收）

```bash
# 1) 本地探针与文档关闭：healthz/readyz=200，/api/v1/docs*=404
WP_R1_PROJECT=wp-r1-dev1 bash deploy/test/scripts/envctl.sh check

# 2) 伪造 X-Forwarded-For 限流抽查（只读 GET /api/v1/auth/bootstrap；建议最后跑，会占满 1 分钟窗口）
WP_R1_PROJECT=wp-r1-dev1 bash deploy/test/scripts/envctl.sh check --xff

# 3) 外部端口不可达（必须在非目标机的外部机器上直连执行，目标 IP 填公网 IP）
python3 deploy/test/scripts/check_surface.py external --host 47.108.65.68 \
  --deny-ports 80,443,5432,6379,7000,7500,8080,9999,15432,16379,18080,19999 --timeout 4
# 说明：脚本只把真实 TCP 连接成功判为暴露；同时核对远端 ss -lntp 均为 127.0.0.1，双重验证。

# 4) cgroup 内存/网络/卷隔离抽查
docker ps --filter label=com.docker.compose.project=wp-r1-dev1
docker inspect $(docker ps -q --filter label=com.docker.compose.project=wp-r1-dev1) \
  --format '{{.Name}} mem={{.HostConfig.Memory}} swap={{.HostConfig.MemorySwap}} nanoCpus={{.HostConfig.NanoCpus}}'
```

## 7. 清理与回滚（绝不误伤其他项目）

```bash
# 仅停并删本 project 容器与网络（保留卷与 0600 配置，便于排障后重跑 up 恢复）
WP_R1_PROJECT=wp-r1-dev1 bash deploy/test/scripts/envctl.sh down

# 彻底销毁本测试环境数据卷与密钥文件（不可逆，必须显式同名确认）：
WP_R1_PROJECT=wp-r1-dev1 bash deploy/test/scripts/envctl.sh down --volumes --purge-secrets \
  --confirm-project wp-r1-dev1

# 如需一并删除本 project 专属镜像标签（不会触碰其他 project 镜像）：
docker image rm wp-r1-dev1-app:e01
```

脚本**从不执行** `docker system prune`、`docker volume prune`、不带 `-p` 的 `docker compose down`，也**从不使用 `pkill`**。故障演练后若只是容器停止，直接重跑 `WP_R1_PROJECT=<proj> bash deploy/test/scripts/envctl.sh up --topology b` 即可按原卷与 `ENCRYPTION_KEY` 恢复。

## 8. 自测入口

```bash
# 默认离线自测：只校验 deploy/test 自身（bash -n / Python AST、YAML 结构、compose 资源与端口约束、
# mock docker/go 驱动的 envctl 护栏与生命周期、PID 防误杀、egress_check.sh 密钥不泄露）。
# 需要系统 PATH 中存在 go（用于 go run yaml.v3 解析 YAML）与 bash。
python3 deploy/test/selftest/selftest_package.py --report-dir /tmp/wp-selftest

# 有 Docker 的独立机器：额外用全新临时 wp-r1-* project 真跑 init → up（预编译上下文若已设则复用）→ check → 清理
python3 deploy/test/selftest/selftest_package.py --report-dir /tmp/wp-selftest-real --with-docker

# 可选：显式传 --ci-yml / --e2e-yml / --rulesets-dir / --actionlint 才会附加 G-04 CI 与 ruleset 断言
# （E-01 单独 PR 不应强依赖 G-04 工作流结构是否已合入）。
```

`Dockerfile.backend`、`Dockerfile.prebuilt` 与 `WP_R1_APP_IMAGE` 仅供测试，不得上传到 Release 冒充正式镜像。宿主仓库根 `ci.yml` 与各 workflow 保持原样，不由本包修改。
