# E-01 云机隔离测试环境运行与交接手册（非密版）

> 适用对象：测试工程师（QA）、后端联调、后续值班运维。
> 本文只记录非敏感配置、路径、端口与操作方法。**所有明文密码与密钥只保存在目标机 root 权限的 `0600` 文件中，严禁复制进 PR、GitHub Issue、群消息或公开文档。**

---

## 1. 实例速查表（实测已就绪）

| 项目 | 当前值 |
|---|---|
| 服务器 | `root@47.108.65.68`（Ubuntu 24.04.5 LTS，2 vCPU / 1.6 GiB RAM + 2 GiB swap，SSHD/UFW 仅开放 `22/tcp`） |
| Docker / Compose | Engine `29.10.2` / Compose `v5.8.1`（Cgroup v2 `systemd`，json-file 日志滚动 `10m` × `3`） |
| `COMPOSE_PROJECT_NAME` | **`wp-r1-e01-20261229`**（只对本 project 操作，禁止操作默认 `woodpecker` project） |
| 代码与编排目录 | `/opt/wp-r1-e01/src`（compose 文件在 `deploy/test/compose.test.yml` + `deploy/test/compose.prebuilt.yml`） |
| 预编译二进制目录 | `/opt/wp-r1-e01/prebuilt/`（`Dockerfile`、`woodpecker`、`mock-llm`） |
| 密钥配置文件 | `/root/.local/state/woodpecker-r1/wp-r1-e01-20261229/runtime.env`（权限 `0600`，父目录 `0700`） |
| 应用镜像 tag | `wp-r1-e01-20261229-app:e01`（项目专属，后端代码提交 `ce53803467593c4d532ca902221462f94ac154b3` + 内嵌前端） |
| 运行数据库 `APP_DB` | `wp_r1_e01_20261229_app_test`（服务专用；含 `vector`、`pg_trgm` 扩展） |
| 集成清表数据库 `IT_DB` | `wp_r1_e01_20261229_it_test`（供 `go test` 清表测试专用；已预建 `vector`、`pg_trgm` 扩展） |
| API 宿主机绑定 | `127.0.0.1:18080` → 容器 `8080` |
| PG 宿主机绑定 | `127.0.0.1:15432` → 容器 `5432` |
| Redis 宿主机绑定 | `127.0.0.1:16379` → 容器 `6379`（随机密码鉴权） |
| mock-llm 宿主机绑定 | `127.0.0.1:19999` → 容器 `9999`（容器网内访问地址为 `http://mock-llm:9999/v1`） |
| Worker | 无宿主机端口映射、纯容器内运行；`WORKER_ID=wp-r1-e01-20261229-w1`；`BOOTSTRAP_MODE=disabled` |
| 数据卷 / 网络 | `wp-r1-e01-20261229_pg_data`、`..._redis_data`、`..._uploads_data`；独立 bridge 网络 `wp-r1-e01-20261229_e01_net` |

---

## 2. 凭证获取与交接纪律（私有操作）

### 2.1 在服务器本地安全读取参数

只有拿到服务器 root 权限的运维/QA 才能执行（命令只打印到当前 SSH 会话终端，不要重定向到共享目录或贴到公开位置）：

```bash
ssh root@47.108.65.68
# 查看非密端口与库名：
grep -E '^(WP_R1_.*_PORT|APP_DB|IT_DB|POSTGRES_USER|WORKER_ID)=' \
  /root/.local/state/woodpecker-r1/wp-r1-e01-20261229/runtime.env

# 需要登录引导管理员时，单独在终端查看（勿截图外发）：
grep -E '^BOOTSTRAP_(SYSADMIN|TENANT_ADMIN)_' \
  /root/.local/state/woodpecker-r1/wp-r1-e01-20261229/runtime.env
```

初始管理员账号为 `sysadmin_init` 与 `tenantadmin_init`。配置已强制 `BOOTSTRAP_FORCE_PASSWORD_CHANGE=true`，**首次登录必须按系统流程改密**；改密后请把新密码保存到团队密码管理器。`envctl.sh` 生成的 `runtime.env` 仍记录初始密码，改密后 `runtime.env` 中的初始密码即失效（属正常现象；后续 `up` 不会重复建同名用户，也不会覆盖已改密码）。

### 2.2 密钥指纹核对（不泄露密钥本体）

数据库中的模型 API Key / Git 凭据等密文字段由 `ENCRYPTION_KEY` 派生密钥加密。**重建、迁移或回滚时必须使用同一个 `runtime.env`（保留原 `ENCRYPTION_KEY`）**，否则历史密文无法解密。核对两边密钥是否一致用指纹：

```bash
# 在目标机执行，只输出 SHA-256 前 12 位，不打印密钥明文：
python3 - <<'PY'
import hashlib
for line in open('/root/.local/state/woodpecker-r1/wp-r1-e01-20261229/runtime.env'):
    if line.startswith('ENCRYPTION_KEY='):
        print('ENCRYPTION_KEY sha256[:12] =', hashlib.sha256(line.strip().split('=',1)[1].encode()).hexdigest()[:12])
PY
```

---

## 3. 访问入口（必须通过 SSH 隧道）

所有服务端口只绑宿主机 `127.0.0.1`，公网无法直连。在你自己的电脑上执行以下命令（本地端口若被占用可换其它空闲本地端口，远端目标端口不变）：

```bash
# 前台保持隧道（关闭终端即断开）；只映射 API/UI 到本地 28080：
ssh -N -o ExitOnForwardFailure=yes \
  -L 127.0.0.1:28080:127.0.0.1:18080 \
  root@47.108.65.68

# 需要同时访问 PG / Redis / mock-llm 时，用一条隧道映射多个本地端口：
ssh -N -o ExitOnForwardFailure=yes \
  -L 127.0.0.1:28080:127.0.0.1:18080 \
  -L 127.0.0.1:25432:127.0.0.1:15432 \
  -L 127.0.0.1:26379:127.0.0.1:16379 \
  -L 127.0.0.1:29999:127.0.0.1:19999 \
  root@47.108.65.68
```

建立隧道后：
- 前端与 API：`http://127.0.0.1:28080/`（健康检查 `http://127.0.0.1:28080/api/v1/healthz`、`/api/v1/readyz`）。
- PostgreSQL：`127.0.0.1:25432`（用户名/密码见 `runtime.env`，库名 `APP_DB` 或测试专用 `IT_DB`）。
- Redis：`127.0.0.1:26379`（`redis-cli -h 127.0.0.1 -p 26379 -a '<REDIS_PASSWORD>' --no-auth-warning ping`）。
- 也可以不建隧道，直接在云机上操作：`curl -s http://127.0.0.1:18080/api/v1/readyz`。

---

## 4. 日常巡检、日志与容器内操作

以下命令中的工作目录固定为 `/opt/wp-r1-e01/src`：

```bash
ssh root@47.108.65.68
cd /opt/wp-r1-e01/src
export WP_R1_PROJECT=wp-r1-e01-20261229

# 1) 一键状态与探活（查看容器状态、healthz/readyz、docs 404、容器内 metrics 前 5 行、回环 ss）
bash deploy/test/scripts/envctl.sh status
bash deploy/test/scripts/envctl.sh check

# 2) 宿主机整体内存 / swap / 磁盘与容器占用（该机总 RAM 仅 1.6 GiB，需重点关注）
free -m
swapon --show
df -hT /
docker stats --no-stream

# 3) 查看日志（Docker daemon 已限制每容器 json-file 日志 10 MiB × 3 个文件 = 最多约 30 MiB）
docker compose --env-file /root/.local/state/woodpecker-r1/wp-r1-e01-20261229/runtime.env \
  -p wp-r1-e01-20261229 -f deploy/test/compose.test.yml logs --tail=100 api
# 或直接用容器名：
docker logs --tail=100 wp-r1-e01-20261229-worker-1

# 4) 容器内执行只读 SQL / Redis 检查（不要在命令行直接写密码参数，复用容器内环境变量）
docker exec wp-r1-e01-20261229-postgres-1 \
  psql -U woodpecker_test -d wp_r1_e01_20261229_app_test -c "SELECT extname, extversion FROM pg_extension;"
docker exec wp-r1-e01-20261229-redis-1 sh -c 'redis-cli --no-auth-warning -a "$REDIS_PASSWORD" ping'
```

> 说明：worker 无 HTTP 端口，其 `health` 显示为无健康检查属设计预期；`docker ps` 中 `8080/tcp` 只是 `EXPOSE` 元数据，宿主机实际未监听 `8080`（可用 `ss -lnt` 复核）。

---

## 5. 在 E-01 上跑真 PG 集成测试（防止误清联调数据）

**铁律**：`go test -tags=integration`（含 `TruncateAll` 的测试）的 `TEST_DSN` **只能指向 `IT_DB`（`*_it_test`），绝不能指向 `APP_DB`（`*_app_test`）**。`envctl.sh` 也会拒绝 `APP_DB == IT_DB` 或库名不含 `_test` 的配置。

在云机宿主机（已装 `git 2.43.0`）执行：

1. 准备 Go 1.27 工具链与代码（宿主机默认未常驻安装 Go，可把官方/镜像站 Go 工具链解压到 `/tmp/go-toolchain` 使用，测完清理）；
2. 代码使用包含本 PR `deploy/test` 的版本（当前 `/opt/wp-r1-e01/src` 或自行 clone PR 分支）；
3. 导出只指向 `IT_DB` 的 `TEST_DSN`（不要把含密码的命令行贴到公开终端记录）：

```bash
set -a
. /root/.local/state/woodpecker-r1/wp-r1-e01-20261229/runtime.env
set +a
export TEST_DSN="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:${WP_R1_PG_PORT}/${IT_DB}?sslmode=disable"
# 串行跑（小内存机器务必 -p 1）：
go test -tags=integration -p 1 -count=1 ./...
```

若测试在笔记本运行：先建立 PG SSH 隧道（本地 `25432` → 远端 `15432`），然后把上面 DSN 中的 host:port 换为 `127.0.0.1:25432`（在你本地具有源码和 Go 工具链的机器上运行）。

---

## 6. 重启恢复、升级与回滚

### 6.1 宿主机或 Docker 重启后的恢复

容器策略为 `restart: "no"`（刻意保留给故障演练用）。宿主机重启或 Docker 重启后容器会处于停止状态，执行幂等恢复即可（沿用原数据卷与 `runtime.env` 中的 `ENCRYPTION_KEY`）：

```bash
ssh root@47.108.65.68
cd /opt/wp-r1-e01/src
export WP_R1_PROJECT=wp-r1-e01-20261229
export WP_R1_STATE_ROOT=/root/.local/state/woodpecker-r1
# preflight 通过后会按分阶段顺序恢复已存在的容器，不重新生成密钥、不清数据
bash deploy/test/scripts/envctl.sh preflight
bash deploy/test/scripts/envctl.sh up --topology b
bash deploy/test/scripts/envctl.sh check
```

### 6.2 升级应用二进制（小内存机器安全流程）

1. **升级前备份（数据备份属受控运维操作，存放于 root `0700` 目录、文件 `0600`，绝不提交 git）**：
   ```bash
   mkdir -p /root/e01-backups
   chmod 700 /root/e01-backups
   TS=$(date +%Y%m%d-%H%M%S)
   docker exec wp-r1-e01-20261229-postgres-1 pg_dump -U woodpecker_test -d wp_r1_e01_20261229_app_test -Fc \
     > "/root/e01-backups/appdb-${TS}.dump"
   chmod 600 "/root/e01-backups/appdb-${TS}.dump"
   # 同时复制 runtime.env 到受限备份目录（保留原 ENCRYPTION_KEY 与 JWT_SECRET）：
   install -m 0600 /root/.local/state/woodpecker-r1/wp-r1-e01-20261229/runtime.env \
     "/root/e01-backups/runtime-${TS}.env"
   ls -lh /root/e01-backups
   ```
2. **在笔记本/CI 交叉编译新版本**（在目标 tag/commit 上执行）：
   ```bash
   cd web && npm ci && npm run build && cd ..
   go run scripts/embed_web.go
   CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o out/woodpecker ./cmd/server
   CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o out/mock-llm ./cmd/mock-llm
   ```
3. **上传新二进制并触发分阶段滚动更新**：
   ```bash
   scp out/woodpecker out/mock-llm root@47.108.65.68:/opt/wp-r1-e01/prebuilt/
   ssh root@47.108.65.68 'chmod 0755 /opt/wp-r1-e01/prebuilt/woodpecker /opt/wp-r1-e01/prebuilt/mock-llm'
   ```
   然后在云机重跑 §6.1 的 `envctl.sh up --topology b`（Compose 检测到镜像内容变化后只重建 `api`/`worker` 容器；PG/Redis 数据卷与 `runtime.env` 不变）。API 启动会自动执行内嵌数据库迁移，随后跑 `envctl.sh check` 确认 `healthz`/`readyz` 200。

### 6.3 回滚

- **应用版本回滚（数据库迁移向下兼容或新增列可共存时）**：在升级前先用 `docker tag wp-r1-e01-20261229-app:e01 wp-r1-e01-20261229-app:rollback-<TS>` 保存旧镜像，或重新用旧版二进制覆盖 `/opt/wp-r1-e01/prebuilt/` 后重跑 `envctl.sh up --topology b`。
- **数据/密文回滚（涉及不兼容迁移）**：必须先停 API 与 Worker（`docker stop wp-r1-e01-20261229-api-1 wp-r1-e01-20261229-worker-1`），用 §6.2 备份的 `.dump` 恢复到专用恢复库或经确认后恢复 `APP_DB`，并还原对应的 `runtime.env`（确保 `ENCRYPTION_KEY` 与备份时一致），再启动服务。**绝不可在回滚时重新运行 `init` 生成新密钥文件。**
- 任何 `pg_restore --clean` 或删库重建都是高风险破坏性操作，执行前必须确认备份文件非空且目标库名准确（只限 `wp_r1_e01_20261229_*`）。

---

## 7. 清理与销毁本测试环境（只限本项目）

```bash
cd /opt/wp-r1-e01/src

# 1) 仅停并删本 project 容器与网络（保留数据卷与 runtime.env，用于排查或稍后恢复）：
WP_R1_PROJECT=wp-r1-e01-20261229 bash deploy/test/scripts/envctl.sh down

# 2) 彻底销毁本环境容器、网络、数据卷与密钥文件（不可逆！必须显式同名二次确认）：
WP_R1_PROJECT=wp-r1-e01-20261229 bash deploy/test/scripts/envctl.sh down \
  --volumes --purge-secrets --confirm-project wp-r1-e01-20261229

# 3) 如需连镜像标签一起清理（只删本项目专属 tag，绝不用 docker system/image/volume prune）：
docker image rm wp-r1-e01-20261229-app:e01

# 4) 若还要删除预编译与脚本目录（先确认已备份需要保留的运维记录）：
# rm -rf /opt/wp-r1-e01
```

**禁止事项**：
- 禁止执行 `docker system prune`、`docker volume prune`、`docker image prune -a`。
- 禁止停用/重启 `ssh`、`sshd`、`ssh.socket` 或卸载 `openssh-server`；禁止删除 `/root/.ssh`。
- 禁止在 UFW 中删除 `22/tcp` 规则、关闭 UFW 或把测试端口改为 `0.0.0.0` 绑定。
- 禁止把 `METRICS_ALLOW_CIDRS` 或 `FETCH_ALLOW_CIDRS` 设为 `*` / `0.0.0.0/0` / `169.254.169.254`（云元数据）。

---

## 8. 故障排查速查

| 现象 | 排查步骤 |
|---|---|
| 笔记本打不开页面 | 检查 `ssh -N -L ...` 隧道进程是否存活且未报错；在云机执行 `curl -i http://127.0.0.1:18080/api/v1/healthz`；`docker ps` 看 `api` 是否 `healthy`。 |
| `readyz` 非 200 | 看返回 JSON 中 `db` / `redis` 哪个为 `down`；`docker logs --tail=100 wp-r1-e01-20261229-api-1`；检查 PG/Redis 容器健康与内存上限是否触发 OOMKilled（`docker inspect -f '{{.State.OOMKilled}} {{.State.ExitCode}}' <容器名>`）。 |
| Worker 不消费任务 | `docker ps` 看 worker 是否 `running`（若 `Exited` 查 `docker logs wp-r1-e01-20261229-worker-1`）；确认 `APP_DB` 是否迁移完成；检查任务超时配置与 `WORKER_ID`。 |
| 拉不到镜像 | 检查 `/etc/docker/daemon.json` 的 `registry-mirrors`；`docker pull docker.m.daocloud.io/library/<image>:<tag>` 拉取核对 digest 后 `docker tag` 为原名；或用离线 `docker save`/`docker load`。 |
| Git 摄取公网仓库超时 | 当前云机停掉 sni-gate 后直连 `github.com:443` 不通（网络现状）。改用本地 HTTP Git 夹具，并在 API 与 Worker 同时设置精确的 `FETCH_ALLOW_CIDRS=<夹具IP>/32` 后重启这两个服务。 |
| 登录接口返回 429 | 刚执行过 `envctl.sh check --xff` 伪造头限流测试：公开 `/api/v1/auth/bootstrap` 窗口为 60 次/分钟，等 60 秒窗口过期即可，不是故障。 |

---

## 9. 给 QA 的独立验收交接要点

QA 在独立验收时请对照 `docs/iteration/r1-e01-env-acceptance-report.md` 的 `ENV-01`–`ENV-08` 逐项亲自执行并签署（Ops 已提供的证据不能替代 QA 独立验收）：

1. **命名空间隔离（`ENV-01`）**：本实例 project 为 `wp-r1-e01-20261229`，无固定 `container_name`、无顶层 `name:`；有独立 3 卷、1 网络、独立镜像 tag；`APP_DB` 与 `IT_DB` 不同且均含 `_test`；worker `WORKER_ID` 显式唯一。
2. **探针与重启解密（`ENV-02`）**：已实测 `healthz`/`readyz` 200、生产 `docs` 404；QA 可用 `sysadmin` 账号登录后配置一条带 API Key 的模型记录（先用 mock-llm 地址），重启 `api` 与 `worker` 后再读取验证密文可正常解密（密码/Key 由 QA 自测自记）。
3. **弱密钥拒绝（`ENV-03`）**：QA 可用镜像 `wp-r1-e01-20261229-app:e01` 加 `--network none` 自行执行负向用例（参考 `deploy/test/evidence/20261229-cloud-e01/weak-secret-negative.txt`）。
4. **外部端口（`ENV-04`）**：QA 必须从自己的非云机执行：
   ```bash
   python3 deploy/test/scripts/check_surface.py external --host 47.108.65.68 \
     --deny-ports 80,443,5432,6379,7000,7500,8080,9999,15432,16379,18080,19999 --timeout 4
   ```
   并请有阿里云控制台权限的同事补充入方向安全组规则截图/导出（理想基线：公网入方向仅放行办公出口 `/32` 的 22，或直接维持安全组最小化 + 主机 UFW 仅 22）。
5. **伪造 XFF（`ENV-05`）**：QA 在目标机执行 `WP_R1_PROJECT=wp-r1-e01-20261229 bash deploy/test/scripts/envctl.sh check --xff`（确认距上次测试超过 60 秒）。如要检查审计 IP 为真实来源 IP，需 QA 自行登录后触发带审计的业务接口并在 DB 核对审计记录中的 IP 列为隧道/回环来源而非伪造的 XFF 地址。
6. **扩展与防误清（`ENV-06`）**：`APP_DB`、`IT_DB` 均已就位 `vector=1.0.0` 与 `pg_trgm=1.6`；宿主机 `git --version` = `2.43.0`。
7. **Metrics 与泄露（`ENV-07`）**：已提供不含任何密钥明文的 `deploy/test/evidence/20261229-cloud-e01/` 证据集与 SHA-256 清单供交叉核验。
8. **非部署人重建计时（`ENV-08`）**：建议 QA 用**新的独立 project 名**（例如 `WP_R1_PROJECT=wp-r1-qa<标识>`，避免覆盖本共享实例的数据与密钥）在干净目录按 `deploy/test/README.md` 方式 A（源码构建）或方式 B（自行交叉编译预编译二进制）计时重建并记录耗时，验收完成后用 `envctl.sh down --volumes --purge-secrets --confirm-project ...` 只清理 QA 自己的 project。**若在本机同时拉起 QA 第二套栈，请确认宿主机 `free -m` available 充足；1.6 GiB 机器建议先暂停共享栈或错峰执行 QA 临时栈验收，避免双栈并存抢内存。**
