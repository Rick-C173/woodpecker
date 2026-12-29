# E-01 云服务器清机与测试环境搭建执行报告（47.108.65.68，2026-12-29）

> - **文档性质**：运维执行留痕与非密证据索引（不含任何数据库/Redis/管理员密码、`JWT_SECRET`、`ENCRYPTION_KEY`、TLS 私钥或 GitHub Token 明文）。
> - **执行角色**：运维工程师（`Ops`）。本报告只记录运维侧执行与自测结果，**不代测试工程师签署 `ENV-01`–`ENV-08` 独立验收结论**。
> - **目标主机**：阿里云 ECS `47.108.65.68`（主机名 `Ubuntu-Server`，Ubuntu 24.04.5 LTS noble，内核 `6.8.0-63-generic`，x86_64，2 vCPU / 1.6 GiB RAM + 2 GiB swap）。
> - **交付落点**：部署与生命周期脚本在 `deploy/test/`；机器可读与命令审计证据在 `deploy/test/evidence/20261229-cloud-e01/`；本报告与运行手册在 `docs/runbook/`。

---

## 1. 结论摘要

| 项目 | 实测结论 |
|---|---|
| 授权清机 | 已完成。nginx、`rick-c173.me` 证书与 `/etc/letsencrypt`、PostgreSQL 17 服务与全部数据库数据、Redis 服务与全部数据、filebrowser、frps、sni-gate，以及上次测试遗留的 `woodpecker.service`/目录/二进制/临时文件均已停用、卸载或删除。 |
| 配置备份纪律 | `/root/prewipe-backup-20261229/` 仅存 **39 个配置文本文件**（0 个软链接、0 个 `.key/.pem/.crt/.cer` 文件、0 处私钥内容），目录 `0700`、文件 `0600`；数据库/Redis/上传文件等业务数据与私钥按用户要求未保留。 |
| SSH / 22 与防火墙基线 | 全程未停用或卸载 sshd/`openssh-server`，未删 `/root/.ssh`；`ssh` 与 `ssh.socket` 全程 active，`authorized_keys` SHA-256 前后一致；UFW 保持 active 且仅放行 `22/tcp`（IPv4+IPv6）。清理后已用**笔记本全新 SSH 连接**登录验证成功。 |
| 端口释放 | 清理后 `80/443/5432/6379/7000/7500/8080`（以及 sni-gate 的 `16443`）全部无监听、本机连接 `ECONNREFUSED`；从笔记本公网直连实测仅 22 可达。 |
| Docker Engine / Compose | Docker Engine CE **29.10.2**（API 1.57，containerd **v2.4.3**，runc **1.5.3**），Docker Compose **v5.8.1**；官方 GPG 指纹校验通过；`json-file` 日志滚动 `10m` × `3` 实测生效；`docker run --rm hello-world` 与 `docker compose version` 均通过。 |
| E-01 常驻栈状态 | `WP_R1_PROJECT=wp-r1-e01-20261229`（非默认项目名），`running(5)`：`postgres`（PG17 + pgvector）、`redis`、`api`、`worker` 四个核心服务 + 按 E-01 拓扑 B 配套的 `mock-llm`（仅回环/内网测试用途）。API/Redis/PG/mock 健康检查全 healthy，worker `running`（无 HTTP 端口故禁用 healthcheck）。 |
| 健康与接口实测 | `/api/v1/healthz`=200、`/api/v1/readyz`=200（`{"db":"up","redis":"up","status":"ok"}`）、`/api/v1/docs` 与 `/api/v1/docs/index.html`=404、内嵌前端 SPA 正常返回。 |
| 端口绑定与外部可达性 | 宿主机所有 Docker 发布端口均只绑 `127.0.0.1`（`18080/15432/16379/19999`），worker 无发布端口；宿主机 `0.0.0.0` 上无任何应用/DB 监听。笔记本外部直连 13 个端口 `pass: true, exposed_ports: []`；笔记本经 SSH 隧道访问 `healthz`/`readyz`/前端/PG 均成功。 |
| 内存与资源余量 | 5 个容器 `mem_limit` 总和 **960 MiB**，cgroup 实测 `memory.peak` 合计约 **313.6 MiB**；宿主机稳定后 `MemAvailable` **840–894 MiB**，swap 使用 **0 MiB**，`vm.overcommit_memory=0`（未调 overcommit、未删 swap），磁盘可用约 **30 GB**。 |
| 安全负向与限流 | `APP_ENV=production` 下短 JWT（`password8`）、短 `ENCRYPTION_KEY`、缺失密钥 3 组测试全部 `exit_code=1` 拒绝启动；伪造 `X-Forwarded-For`/`X-Real-IP` 130 请求测试得到 60 次 200 + 70 次 429（第 61 个请求首次 429，`max_consecutive_non_429=60`），伪造头未绕过 IP 限流。 |
| 自测 | 离线包自测 **27/27 通过**（最终版脚本复跑同为 27/27）；真 Docker 临时隔离项目自测 **32/32 通过**（测完自动 `down -v` 并删临时镜像 tag）；`shellcheck -S warning`（0.9.0）退出码 **0**。 |

---

## 2. 步骤 1：清理前现状快照（存证）

采集时间：`2026-12-29T14:42:39+08:00` 起。
- 远端完整快照：`/root/e01-ops-20261229/snapshot/snapshot.log`（含 `systemctl` 全量列表、`ss -lntup`、`ps auxww`、完整 `dpkg -l`、目录清单、自定义 unit `systemctl cat` 等）。
- 本 PR 非密关键摘录：[snapshot-summary.txt](../../../deploy/test/evidence/20261229-cloud-e01/snapshot-summary.txt)。

关键事实：

| 维度 | 清理前实测 |
|---|---|
| CPU / 内存 / Swap | 2 vCPU；RAM 总计 `1.6Gi`（used `501Mi`、available `1.1Gi`）；Swap `/swapfile` `2G`（used `0B`） |
| 磁盘 | `/dev/vda3` ext4 `40G`，used `8.1G`（22%），avail `30G` |
| 活跃目标服务 | `nginx.service`、`postgresql.service` / `postgresql@17-main.service`、`redis-server.service`、`filebrowser.service`、`frps.service`、`sni-gate.service`（均 enabled + active）；`woodpecker.service` 存在但 disabled/inactive |
| 监听端口（TCP） | `0.0.0.0:22`/`[::]:22`（sshd）、`0.0.0.0:80`/`[::]:80` 与 `0.0.0.0:443`/`[::]:443`（nginx）、`127.0.0.1:5432`（postgres）、`127.0.0.1:6379`/`[::1]:6379`（redis）、`0.0.0.0:7000` 与 `127.0.0.1:7500`（frps）、`127.0.0.1:8080`（filebrowser）、`127.0.0.1:16443`（sni-gate） |
| 其他占用 | sni-gate 另占用临时 UDP 端口；sni-gate 在 `nat/OUTPUT` 建立 `SNI_GATE_OUTPUT` 链，把本机所有 TCP 443 出站 DNAT 到 `127.0.0.1:16443` |
| 已安装目标包 | `nginx 1.24.0-2ubuntu7.23`、`nginx-common`、`postgresql-17 17.12-1.pgdg24.04+1`、`postgresql-17-pgvector`、`postgresql-client-17`、`postgresql-client-common`、`postgresql-common`、`redis-server 7.0.15`、`redis-tools`、`certbot 2.9.0`、`python3-certbot` |
| 容器运行时 | 清理前未安装 `docker` / `podman` / `nerdctl` / `containerd`，无 `/var/lib/docker` 或 `/var/lib/containerd`，无遗留容器/镜像（容器侧实际无残留） |
| 防火墙 | UFW active，`default deny incoming / allow outgoing`，放行 `22/tcp`、`80/tcp`、`443/tcp`、`7000/tcp`（含 v6） |

### 2.1 快照中发现的上次测试遗留（已纳入清理）

除用户点名的服务外，快照还识别出以下明确的旧测试遗留，均按“上次测试遗留目录/服务”一并处理并记录在审计日志中：
- 自定义 unit：`/etc/systemd/system/woodpecker.service`（disabled、inactive）。
- 二进制与旧构建/工具链目录：`/opt/woodpecker`（含多份 `.bak` 二进制与 `.env`）、`/opt/woodpecker-src`、`/opt/woodpecker-tools`（上次测试安装的 Go/Node 工具链）、`/data/woodpecker`、`/usr/local/bin/woodpecker-deploy`。
- 证书相关目录：`/ssl`（经 `openssl x509` 核对内含 `CN=www.rick-c173.me` 证书链及私钥）与 `/var/www/letsencrypt`、`/var/www/rick-c173.me`。
- 其它残留：`/root/go`（12-04 测试工具链对应的模块缓存）、`/root/fb_admin_pw.txt`、`/tmp/woodpecker-release-*`（3 个目录）、`/tmp/filebrowser.json`、`/tmp/filebrowser.service`、Node 解压遗留的 `/tmp/{CHANGELOG.md,LICENSE,README.md}`（属主 1001，与 `node-v22.22.3` 包内 uid 一致）。

---

## 3. 配置文本备份范围与边界

### 3.1 备份位置与完整性约束

- **目录**：`/root/prewipe-backup-20261229/`（`0700 root:root`，目录 `0700`、文件 `0600`）。
- **仅配置文本**：Python 备份器逐个读取文件，拒绝软链接（不跟随 `sites-enabled`/`live` 等符号链接）、拒绝 `.key/.pem/.crt/.cer/.p12/.pfx` 后缀、拒绝含 NUL 字节或非 UTF-8 文本、拒绝包含 `PRIVATE KEY` 的内容、单文件上限 5 MiB。
- **复核结果**：普通文件 **39 个**、符号链接 **0**、密钥/证书后缀文件 **0**、`grep 'PRIVATE KEY'` 命中 **0**（见 [final-security-and-backup-check.txt](../../../deploy/test/evidence/20261229-cloud-e01/final-security-and-backup-check.txt)）。
- **SHA-256 清单**：`/root/e01-ops-20261229/backup-manifest-deduplicated.txt`，本 PR 副本为 [config-backup-manifest.txt](../../../deploy/test/evidence/20261229-cloud-e01/config-backup-manifest.txt)。

### 3.2 已备份内容分类

- nginx：`/etc/nginx` 下全部配置文本（`nginx.conf`、`sites-available/*`、`snippets/*`、`mime.types` 等）。
- PostgreSQL：`/etc/postgresql/17/main/`（`postgresql.conf`、`pg_hba.conf`、`pg_ident.conf` 等）与 `/etc/postgresql-common` 配置文本。
- Redis：`/etc/redis/redis.conf`。
- 隧道与文件服务配置：`/etc/frp/frps.toml`、`/etc/filebrowser/filebrowser.json`。
- systemd 自定义配置文本：`filebrowser.service`、`frps.service`、`sni-gate.service`、`woodpecker.service`。
- 证书续期配置文本（不含账号/私钥/证书本体）：`/etc/letsencrypt/renewal/rick-c173.me.conf` 与 `/etc/letsencrypt/cli.ini`。
- 其他配置文本：`/opt/woodpecker/.env`、`pgdg.list`、`/etc/cron.d/certbot`、UFW `/etc/ufw/user.rules` 与 `user6.rules`。

### 3.3 明确未备份、按要求删除的数据（不可恢复提示）

用户明确要求“数据按用户要求不留”，因此以下内容**未做数据备份**，已从磁盘删除，**不可逆**：
- PostgreSQL 全部数据目录 `/var/lib/postgresql`（含 `17/main` 集群全部库表）及 `/var/log/postgresql`。
- Redis `/var/lib/redis`（`dump.rdb`/AOF）与日志。
- filebrowser 数据库与文件 `/data/filebrowser`；woodpecker 上传数据 `/data/woodpecker`；旧部署目录 `/opt/woodpecker*`。
- TLS 私钥与证书本体：`/etc/letsencrypt`（含 `accounts/live/archive` 与私钥）、`/ssl` 全部文件、`/root/fb_admin_pw.txt` 明文密码记录文件。
- 若未来仍需恢复 `rick-c173.me` 证书，需重新走 ACME 签发（域名解析与 80/443 届时需另行确认开放），备份中只保留了续期参数供参考。

---

## 4. 步骤 2 & 3：逐项停用、删除、复核及退出码记录

### 4.1 执行时间线与两次运行说明（如实记录）

1. **第 1 次执行（14:47:54–14:48:01）**：完成全部目标服务的 stop/disable 与 `sni-gate-iptables reset`（均 `exit=0`），`iptables -t nat -S` 确认 `SNI_GATE_OUTPUT` 链与 443 DNAT 规则已全部清空；确认 `ssh`/`ssh.socket` 为 active。随后网络闸门对 `https://download.docker.com/linux/ubuntu/dists/noble/Release` 发起直连请求返回 **curl exit=35**（`Recv failure: Connection reset by peer`），脚本按保护设计立即中止（`ABORT`，未进入包删除与目录删除阶段），原有软件包和数据文件在该时点仍原封未动，SSH 未中断。
   - 注：第 1 次外层 PowerShell 包装命令中 `\$` 转义写法导致屏幕回显的 `WIPE_SCRIPT_EXIT` 汇总行打印成了 0，但远端日志逐条记录了真实的 `curl ... [exit=35]` 与中止原因；第 2 次已改用可靠的 `rc=$?` 捕获，实测 `WIPE_SCRIPT_EXIT=0`。
2. **原因定位**：sni-gate 此前劫持了出站 TCP 443 流量做转发。停掉 sni-gate 后，本云机（国内阿里云网络）直连 `download.docker.com` 被重置，直连 `registry-1.docker.io`、`auth.docker.io`、`github.com` 均超时；而 `https://mirrors.aliyun.com/docker-ce/...` 直连返回 HTTP 200。
3. **第 2 次执行（14:50:00–14:50:24，脚本幂等）**：把网络闸门改为检查可达的阿里云 docker-ce 镜像站（`HTTP/2 200 [exit=0]`，同样用于验证停掉 sni-gate 后直连出站 HTTPS 畅通），完整重跑停用/禁用、自定义 unit 删除、apt 模拟白名单门禁、`apt-get purge`、逐路径 `rm`、账号清理与 UFW 规则收敛，最终 `verify_python_rc=0`、`CLEANUP_VERIFY_RESULT=PASS`、`WIPE_SCRIPT_EXIT=0`。

### 4.2 每条命令与退出码的审计位置

- 本 PR 完整逐条记录（格式为 `+ <命令>` 后接输出与 `[exit=N]`）：
  - 清机主脚本：[wipe-commands-audit.txt](../../../deploy/test/evidence/20261229-cloud-e01/wipe-commands-audit.txt)
  - Docker 安装脚本：[docker-install-audit.txt](../../../deploy/test/evidence/20261229-cloud-e01/docker-install-audit.txt)
- 远端留存（root 可读）：
  - `/root/e01-ops-20261229/scripts/wipe_legacy.sh`、`wipe-commands.log`
  - `/root/e01-ops-20261229/scripts/install_docker.sh`、`docker-install.log`、`apt-purge-simulation.txt`
  - `/root/e01-ops-20261229/e01-postsetup-commands.log`（宿主机 `git` 核验、`IT_DB` 扩展创建与临时文件清理，均 `[exit=0]`）

### 4.3 防误伤系统安全门禁（已实际执行）

- **sni-gate 先停后删脚本**：先 `systemctl stop/disable sni-gate.service` 并由 root 显式执行 `/usr/local/bin/sni-gate-iptables reset`，验证 `iptables -t nat -S` 无任何 `SNI_GATE` 或 `127.0.0.1:16443` 规则后，才在后续阶段删除 `sni-gate-iptables` 二进制脚本与用户 `snigate`。`nat/OUTPUT` 恢复默认链策略 `ACCEPT`。
- **apt purge 白名单模拟门禁**：执行真实 purge 前先运行 `apt-get -s purge`，用 Python 解析所有 `Remv` 包名，强制要求 `Remv` 集合是以下 11 个显式授权包名的子集，否则 `exit 99` 中止；**不使用 `autoremove`、不使用通配包名、不批量 purge 系统基础包**。实际 purge 列表：
  `nginx nginx-common postgresql-17 postgresql-17-pgvector postgresql-client-17 postgresql-client-common postgresql-common redis-server redis-tools certbot python3-certbot`（命令退出码 `0`）。
- **账号删除白名单**：只对 `snigate frp filebrowser woodpecker postgres redis` 执行存在性检查后的 `userdel`/`groupdel`（不存在则跳过并打印记录）；绝不触碰 `root`、`admin`、`sshd` 等账号。
- **UFW 精确规则删除**：仅执行 `ufw --force delete allow 80/tcp`、`443/tcp`、`7000/tcp`（各 `exit=0`，v4/v6 对应规则一并移除），不执行 `ufw disable`，不改默认策略，不动 `22/tcp`。

### 4.4 清理后复核结果（起 E-01 栈之前）

| 复核项 | 实测结果 |
|---|---|
| 新 SSH 连接 | 第 1 次和第 2 次清理后均从笔记本发起**新的** `ssh -o BatchMode=yes root@47.108.65.68` 连接成功（`FRESH_SSH_OK`） |
| SSH 服务与文件完整性 | `systemctl is-active ssh ssh.socket` -> `active / active`；`openssh-server` 状态 `ii`；`sha256sum -c .../authorized_keys.sha256` -> `/root/.ssh/authorized_keys: OK`；`/root/.ssh` 权限 `0700` |
| UFW | `Status: active`，仅剩 `[ 1] 22/tcp ALLOW IN Anywhere` 与 `[ 2] 22/tcp (v6) ALLOW IN Anywhere (v6)` |
| 目标服务状态 | `nginx / postgresql / postgresql@17-main / redis-server / redis / filebrowser / frps / sni-gate / woodpecker` 全部 `is-active -> inactive` |
| 指定端口释放（服务器本机） | `80, 443, 5432, 6379, 7000, 7500, 8080`（附加 `16443`）全部 `listening=False, connect_ex=111`（连接拒绝，即端口释放可绑定），22 正常监听 |
| 指定端口外部探测（笔记本直连公网 IP） | [external-port-probe-after-wipe.json](../../../deploy/test/evidence/20261229-cloud-e01/external-port-probe-after-wipe.json)：22 `Reachable=True`（约 43ms）；80/443/5432/6379/7000/7500/8080/16443 全部 `Reachable=False`（3.5s 超时） |
| 目标包清理 | `dpkg -l` 无任何 `ii` 状态的 `nginx/postgresql/redis/certbot` 包（脚本内断言通过） |
| 目录与遗留二进制 | `/etc/nginx`、`/etc/letsencrypt`、`/ssl`、`/var/lib/postgresql`、`/etc/postgresql`、`/var/lib/redis`、`/etc/redis`、`/opt/frp`、`/etc/frp`、`/data/filebrowser`、`/data/woodpecker`、`/opt/woodpecker*` 等全部删除（逐条 `rm` 命令与 `exit=0` 见审计文件） |
| 磁盘与内存余量（清理刚完成时） | 磁盘 `/` 从 `8.1G` 占用降至 `5.8G`（可用 `32G`）；`free -h` available `1.1Gi`，swap `2.0Gi` 使用 `0B`；无旧进程残留 |

---

## 5. 步骤 4：Docker Engine 与 Compose 插件安装及验证

### 5.1 软件源与 GPG 信任链

由于云机直连 `download.docker.com` 被重置，本次使用阿里云 docker-ce 镜像站作为 APT 软件源分发地址，但**仍强制使用 Docker 官方 GPG 密钥签名校验软件包**：
- keyring：`/etc/apt/keyrings/docker.asc`（`0644`），实测主密钥指纹 `9DC858229FC7DD38854AE2D88D81803C0EBFCD88`，与 Docker 官方公布指纹完全一致，脚本内置不等即退出保护。
- APT 源文件 `/etc/apt/sources.list.d/docker.list`：
  `deb [arch=amd64 signed-by=/etc/apt/keyrings/docker.asc] https://mirrors.aliyun.com/docker-ce/linux/ubuntu noble stable`
- 安装包：`docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin`（`--no-install-recommends`，安装前模拟确认不移除 `openssh-server`/`ssh`/`systemd`）。原始软件安装审计见 [docker-install-audit.txt](../../../deploy/test/evidence/20261229-cloud-e01/docker-install-audit.txt)。
- 入库的可复现引导脚本：`deploy/test/scripts/bootstrap_docker_ubuntu.sh`（可设 `DOCKER_APT_BASE=https://download.docker.com/linux/ubuntu` 切换官方源）。

### 5.2 日志限额与镜像加速器

`/etc/docker/daemon.json`（`0644`）：
```json
{
  "log-driver": "json-file",
  "log-opts": { "max-size": "10m", "max-file": "3" },
  "registry-mirrors": [
    "https://docker.m.daocloud.io",
    "https://docker.1ms.run"
  ]
}
```
- 配置 `registry-mirrors` 的原因：云机直连 Docker Hub（`registry-1.docker.io`）超时；实测这两个镜像加速端点返回标准 registry 401 认证挑战且响应约 0.14s，可用作拉取中转。基础镜像均仍用官方镜像名拉取并记录 digest（见下表）。
- 容器实测日志配置：运行 `docker run --name e01-logcfg-check hello-world` 后 `docker inspect` 输出 `json-file {"max-file":"3","max-size":"10m"}`，随后已 `docker rm` 删除该检查容器（见安装审计日志 `[exit=0]`）。
- 所有常驻容器同样在 `HostConfig.LogConfig` 中继承该配置（[containers-safe.json](../../../deploy/test/evidence/20261229-cloud-e01/containers-safe.json)），且应用层强制 `LOG_TO_FILE=false`（只输出到 stdout），不会出现绕过 Docker 滚动策略写入容器内 `logs/app.log` 的问题。

### 5.3 版本、hello-world 与基础镜像 digest

- Docker Engine：`Client=29.10.2 Server=29.10.2`（API `1.57`，`go1.27.5`，Client git `57d3ebd` / Server git `d47b472`）。
- containerd `v2.4.3`（commit `4c315d1b6e22360ebab31214e9e4302f503988df`），runc `1.5.3`，docker-init `0.19.0`；Cgroup Driver `systemd`，Cgroup Version `2`。
- `docker compose version` -> `Docker Compose version v5.8.1`（`[exit=0]`）。
- `docker run --rm hello-world` -> 输出 `Hello from Docker!`（`[exit=0]`）。
- 镜像 digest（实测拉取后 `docker images --digests`）：
  | 镜像 | RepoDigest |
  |---|---|
  | `hello-world:latest` | `sha256:8c1bdbe92e92a6c632bd8ece95b3547a40c7607df1e44fd91f649a030a4abdd1` |
  | `pgvector/pgvector:pg17` | `sha256:5b07d56d9dff59b4dcfa6bb385f1870c9c4a2f30389bab4444e8d361e0739061` |
  | `redis:7.2-alpine` | `sha256:2f66de68111e64c3927859f158f8e666066dae2b97d9f82770a6f37a5aa1c335` |
  | `alpine:3.21` | `sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab` |

---

## 6. 步骤 5：E-01 常驻测试栈拓扑、隔离与资源上限

### 6.1 实例坐标与目录

- **Compose project**：`wp-r1-e01-20261229`（匹配 `^wp-r1-`，非默认 `woodpecker`；Compose 所有容器名、卷名、网络名均由 project 前缀隔离）。
- **持久化路径**：
  - 源码/脚本目录：`/opt/wp-r1-e01/src`（基于 `origin/dev` `d5f02f82b1747bb1d159ad8ba531ce7fe3417187` + 本分支首个代码提交 `ce53803467593c4d532ca902221462f94ac154b3` 的干净导出，后续已同步最新 `envctl.sh`）。
  - 预编译上下文：`/opt/wp-r1-e01/prebuilt/`（`Dockerfile` 来自 `deploy/test/Dockerfile.prebuilt`、`woodpecker`、`mock-llm`，均非 root 运行用户 uid/gid `10001` 执行）。
  - 运行配置与密钥目录：`/root/.local/state/woodpecker-r1/wp-r1-e01-20261229/`（`0700`），其中 `runtime.env` 为 `0600`（`init` 生成强随机纯 hex 密钥；`init` 拒绝覆盖已存在文件，防止 `ENCRYPTION_KEY` 轮换破坏密文）。
- **应用镜像**：`wp-r1-e01-20261229-app:e01`（项目专属 tag，不与其他 project 共享 tag；基于 commit `ce53803467593c4d532ca902221462f94ac154b3` 在笔记本交叉编译并内嵌前端 SPA 后上传，避免在 1.6 GiB 云机上运行 `npm ci`/Go 源码编译导致 OOM）。
- **不用默认卷/网络/项目名**：3 个命名卷 `wp-r1-e01-20261229_{pg_data,redis_data,uploads_data}` 均带 `com.docker.compose.project=wp-r1-e01-20261229` 标签；1 个独立 bridge 网络 `wp-r1-e01-20261229_e01_net`；`docker compose ls` 仅显示本项目（无默认 `woodpecker` project）。

### 6.2 服务组成说明（为什么有第 5 个 `mock-llm`）

用户要求的四个核心服务 `api`、`worker`、独立 PostgreSQL 17+pgvector、独立 Redis 均已分容器独立运行。此外按仓库既有 E-01 拓扑 B 规范（原任务卡 `round-1-task-cards.md` 与离线交付包拓扑 B）保留了轻量 `mock-llm` 容器作为离线模型端点，供后续模型/RAG 链路测试在无外部付费 API Key 时联调使用：
- `mock-llm` 只绑宿主机 `127.0.0.1:19999`，容器内网地址 `http://mock-llm:9999/v1`，内存上限仅 `80 MiB`（实测 peak 约 `6 MiB`），不增加公网暴露面。
- `worker` 强制 `BOOTSTRAP_MODE=disabled` 且不注入任何 `BOOTSTRAP_*` 密码，`WORKER_ID=wp-r1-e01-20261229-w1`（唯一）；`api` 使用 `BOOTSTRAP_MODE=env` 引导双初始管理员（首次登录强制改密）。API 与 Worker 共享同一 `uploads_data` 卷（跨进程文件摄取一致），与其他 project 隔离。

### 6.3 端口矩阵（全部仅绑 127.0.0.1）

| 服务 | 宿主机监听地址 | 容器端口 | 公网可达性（外部笔记本实测） | 访问方式 |
|---|---|---|---|---|
| api | `127.0.0.1:18080` | `8080/tcp` | 不可达（timeout/filtered） | `ssh -L` 隧道访问 `http://127.0.0.1:<本地端口>` |
| postgres | `127.0.0.1:15432` | `5432/tcp` | 不可达 | `ssh -L` 隧道或容器内 `psql` |
| redis | `127.0.0.1:16379` | `6379/tcp` | 不可达 | `ssh -L` 隧道（需随机 `REDIS_PASSWORD`） |
| mock-llm | `127.0.0.1:19999` | `9999/tcp` | 不可达 | `ssh -L` 隧道或容器网 `http://mock-llm:9999` |
| worker | 无宿主机端口映射 | 无 HTTP 服务 | 不可达 | 查看容器状态与日志 |

> 注：`docker ps` 的 `PORTS` 列中 worker 与 mock-llm 出现的裸 `8080/tcp` 是 Dockerfile `EXPOSE 8080` 的镜像元数据；`docker inspect` 中对应 `NetworkSettings.Ports["8080/tcp"] = null`（未发布到宿主机）。宿主机 `ss -lnt` 也证明没有任何 `0.0.0.0:8080` 或 `0.0.0.0:9999` 监听（见 [resources-and-ports.txt](../../../deploy/test/evidence/20261229-cloud-e01/resources-and-ports.txt)）。

### 6.4 内存、CPU、PID 上限与实测占用

| 服务 | 配置 `mem_limit` | 配置 `mem_reservation` | 配置 `memswap_limit` | `cpus` / `pids_limit` | `docker stats` 实测 | cgroup `memory.current` / `peak` | 峰值占上限 |
|---|---|---|---|---|---|---|---|
| postgres | 320 MiB | 128 MiB | 384 MiB | 0.75 / 128 | 74.28 MiB | 124.97 / 129.73 MiB | 40.5% |
| redis | 112 MiB | 32 MiB | 160 MiB | 0.5 / 64 | 11.47 MiB | 11.54 / 16.30 MiB | 14.6% |
| mock-llm | 80 MiB | 24 MiB | 80 MiB | 0.25 / 64 | 1.20 MiB | 1.23 / 5.98 MiB | 7.5% |
| api | 192 MiB | 64 MiB | 224 MiB | 0.75 / 128 | 127.1 MiB | 127.11 / 131.95 MiB | 68.7% |
| worker | 256 MiB | 64 MiB | 320 MiB | 0.75 / 128 | 29.71 MiB | 29.68 / 30.18 MiB | 11.8% |
| **合计** | **960 MiB** | **312 MiB** | **1168 MiB** | — | — | 峰值合计 **≈313.6 MiB** | — |

宿主机整体余量（启动并稳定 15 秒后，`free -m`）：
- RAM：总 `1613 MiB`，used `772 MiB`，available `840 MiB`（后续清理临时文件后 available 达 `894 MiB`）。
- Swap：总 `2047 MiB`，used **`0 MiB`**（`/swapfile` 完整保留）。
- `vm.overcommit_memory = 0`（未做任何内核 overcommit 修改）。
- 磁盘：40G 总量，`/` 可用约 `30G`（镜像与卷全部落盘后实测）。
- `postgres` 进程内参数收敛：`shared_buffers=48MB`、`max_connections=30`、`work_mem=2MB`、`maintenance_work_mem=32MB`；API 与 Worker 均 `DB_MAX_OPEN_CONNS=8`、`DB_MAX_IDLE_CONNS=2` 并设 `GOMEMLIMIT`（`128MiB`/`176MiB`）。

### 6.5 分阶段启动实测记录

`envctl.sh up --topology b` 按以下顺序逐阶段执行（每阶段 `up -d --no-build --no-deps --wait` 等待健康检查通过，失败立即停止）：
1. 预构建一次共享镜像 `wp-r1-e01-20261229-app:e01`（BuildKit 打包预编译二进制，约 1s 级缓存/导出）；
2. `[stage 1/4]` 启动 `postgres` -> `Healthy`；
3. `[stage 2/4]` 启动 `redis` 与 `mock-llm` -> 两者均 `Healthy`；随后创建独立 IT 库 `wp_r1_e01_20261229_it_test`；
4. `[stage 3/4]` 启动 `api`（启动期执行内嵌 SQL 迁移到 `wp_r1_e01_20261229_app_test`）-> `Healthy`；
5. `[stage 4/4]` 启动 `worker`（依赖 API 健康后启动，避免抢在未建表前消费）-> `running`。

原始输出与阶段耗时现场见 [staged-up.txt](../../../deploy/test/evidence/20261229-cloud-e01/staged-up.txt)。

---

## 7. 验收自测与实测证据索引

所有证据文件位于 `deploy/test/evidence/20261229-cloud-e01/`，SHA-256 见 [SHA256SUMS.txt](../../../deploy/test/evidence/20261229-cloud-e01/SHA256SUMS.txt)。
**脱敏核验**：在远端用 `runtime.env` 中全部 6 个密钥值（`JWT_SECRET`、`ENCRYPTION_KEY`、`POSTGRES_PASSWORD`、`REDIS_PASSWORD`、两个 `BOOTSTRAP_*_PASSWORD`）对证据目录逐文件全文扫描，结果 `EVIDENCE_SECRET_LEAK_CHECK: PASS`（0 泄漏）。所有 `docker inspect` 仅抽取 `HostConfig` 资源/日志/重启策略、`State` 状态与 `NetworkSettings.Ports` 白名单字段，从不导出 `Config.Env`。

| 验收维度 | 实测结论 | 证据文件（位于 `deploy/test/evidence/20261229-cloud-e01/`） |
|---|---|---|
| 离线包自测 | 27/27 通过（最终修改后复跑同为 27/27） | `selftest-offline-results.json`、`shellcheck-and-selftest-verify.txt` |
| 真 Docker 临时栈自测 | 32/32 通过（临时 `wp-r1-qa*` 项目 init/up/check/回环与非回环绑定/cgroup 上限/自动 down -v 全通过） | `selftest-with-docker-results.json` |
| ShellCheck | `shellcheck -S warning`（v0.9.0，临时解包执行未安装软件包）退出码 0 | `shellcheck-and-selftest-verify.txt` |
| 健康探针与文档关闭 | `healthz` 200 `{"status":"ok"}`；`readyz` 200 `{"db":"up","redis":"up","status":"ok"}`；`docs` 与 `docs/index.html` 404；`LOCAL_SURFACE_PASS` | `local-surface-output.txt`、`http-probes.txt` |
| 生产文档与 Metrics 白名单 | `/api/v1/metrics` 从宿主机经映射端口访问返回 **403**（对端为 bridge 网关 IP，不在 `127.0.0.1/32` 白名单，证明用 TCP RemoteIP 而非 XFF 鉴权） | `http-probes.txt`、`local-surface-output.txt` |
| 前端内嵌产物 | `/` 返回完整 HTML `<title>啄木鸟 Woodpecker · 企业知识库问答</title>` | `http-probes.txt` |
| 容器健康/内存/端口/网络/卷 | 5 个容器 `mem>0`、`swap>0`、`nanoCpus>0`、`pids_limit>0` 全部实测生效；`non_loop_bindings=0`；3 卷、1 网络全部带本项目标签 | `containers-safe.json`、`container-cgroup-and-ports.txt`、`networks-and-volumes.json` |
| 数据库、扩展与引导账号 | `APP_DB` 与 `IT_DB` 两个独立库均含 `_test`；`vector=1.0.0`、`pg_trgm=1.6` 在两个库均已就位（`IT_DB` 扩展在 15:16 补齐并在脚本 `ensure_it_db` 固化，见 `it-db-extensions-verified.txt`）；初始账号 `sysadmin_init`、`tenantadmin_init` 已创建 | `db-and-bootstrap.txt`、`it-db-extensions-verified.txt` |
| 生产弱密钥拒绝启动 | 3 组（短 JWT `password8`、短 `ENCRYPTION_KEY`、缺失密钥）`--network none` 临时容器全部 `exit_code=1`，日志明确报弱密钥拒绝 | `weak-secret-negative.txt` |
| 伪造 XFF 限流 | `limit=60`，发 130 个带不同 RFC5737 伪造 IP 的请求：`count_200=60`、`count_429=70`、`first_429_at_request=61`、`max_consecutive_non_429=60`、`pass=true` | `xff-check.json` |
| 外部端口不可达（笔记本直连） | 13 个端口（含全部测试端口与 80/443/5432/6379/7000/7500/8080/16443）`exposed_ports: []`、`pass: true` | `external-check-surface.json` |
| SSH 隧道可用性（笔记本） | 隧道 `28080->18080`、`25432->15432`：`healthz` 200、`readyz` 200、SPA `<title>` 正常、PG 回环端口经隧道 `True`（测试后隧道进程已停止） | `ssh-tunnel-from-laptop.txt` |
| 重启后数据/密钥一致性 | `docker restart ...-api-1` rc=0，轮询 `readyz` 恢复 200（`readyz_200_after_restart=True`）；15:21 复查 API `Up 6 minutes (healthy)`、4 个依赖全 healthy | `restart-api.txt`、`it-db-extensions-verified.txt` |
| 宿主机 git / SSH / 备份终检 | `git version 2.43.0`；UFW 仅 22；`authorized_keys` SHA-256 OK；配置备份 39 文件 0 软链 | `it-db-extensions-verified.txt`、`final-security-and-backup-check.txt` |

---

## 8. 与原离线 E-01 包相比的工程调整说明（入库内容）

本 PR 将原归档在 `ops-r1-d1-d2/test-env/` 下的未入库交付补丁正式落到根目录 `deploy/test/`（原 `ops-r1-d1-d2/` 目录保持不动），并做了以下面向本次实机与通用复现的调整：

1. **端口策略**：拓扑 B 的 `postgres`、`redis`、`mock-llm` 由“零宿主机端口映射”调整为“只绑 `127.0.0.1` 高位端口”（满足本次用户明确的“端口全部只绑 127.0.0.1”，并方便经 SSH 隧道访问 PG/Redis/mock）；全部默认端口（18080/15432/16379/19999）避开 5432/6379/8080/9999。`compose.test.it-ports.yml` 改为空的兼容覆盖，避免重复映射冲突。
2. **资源上限**：为 5 个容器补齐 `mem_limit`、`mem_reservation`、`memswap_limit`、`cpus`、`pids_limit`；PG/Redis 配置内部内存参数；API/Worker 配置连接池与 `GOMEMLIMIT`；强制 `LOG_TO_FILE=false`。
3. **分阶段启动与唯一 Worker ID / 独立镜像 tag**：`envctl.sh` 拓扑 B `up` 改为分阶段 `up`；`init` 在 `runtime.env` 写入 `WORKER_ID=${PROJECT}-w1`、`WP_R1_APP_IMAGE=${PROJECT}-app:e01` 与 `WP_R1_PREBUILT_CONTEXT`（可选）；`ensure_it_db` 幂等预建 `vector`/`pg_trgm` 扩展。
4. **小内存机器预编译路径**：新增 `Dockerfile.prebuilt` 与 `compose.prebuilt.yml`，配置 `WP_R1_PREBUILT_CONTEXT` 后只覆盖 `build` 三要素（context/dockerfile/args），不改变任何端口、内存或安全边界；同时给 `Dockerfile.backend` 增加可选 `ARG APK_MIRROR`（默认仍为官方 `dl-cdn.alpinelinux.org`）。
5. **宿主机 Docker 引导**：新增 `deploy/test/scripts/bootstrap_docker_ubuntu.sh`（GPG 指纹与 apt 模拟双重保护、日志滚动、不碰 ssh/UFW）。
6. **自测器解耦与增强**：`selftest_package.py` 默认只校验 `deploy/test` 自身（G-04 的 `ci.yml`/`e2e.yml`/`rulesets` 断言改为显式传 `--ci-yml`/`--rulesets-dir` 才执行，避免 E-01 单卡 PR 强依赖未合入的 G-04 工作流）；更新端口/资源断言与真 Docker 回环+cgroup 验证。
7. **换行保护**：`.gitattributes` 增加 `Dockerfile* text eol=lf` 与 `*.example text eol=lf`，所有 `deploy/test` 文件统一 LF。

---

## 9. 已知限制、风险与待 QA 独立签署项（不隐瞒）

1. **`restart: "no"` 是刻意的故障演练设计**：所有容器 `restart: "no"`，因此云机重启或 Docker daemon 重启后容器不会自动拉起，需要按运行手册执行 `envctl.sh up`（幂等复用原卷与 `runtime.env`）恢复。好处是 `docker kill`/`pause` 故障演练不会被重启策略掩盖。
2. **Worker 无 HTTP 端口与固定消费并发**：纯 worker 模式不启动 HTTP 服务（`main.go` 明确仅 `api/all` 起 HTTP），因此 Docker 状态显示 `health=none`（`disable: true`）而非 unhealthy；需以 `docker ps` 的 `running` 状态与 `docker logs` 观察。代码内 asynq `Concurrency` 硬编码为 `4`（`internal/worker/worker.go`），本机以 cgroup CPU/内存上限和 `GOMEMLIMIT` 兜底。在 1.6 GiB 小机上同时摄取超大文件仍可能触发**单容器** OOMKilled（不会把宿主机 swap 吃满），出现时应减小测试并发/文件大小或升配机器，而非调 `overcommit`。
3. **停掉 sni-gate 后的出站网络事实**：云机现在直连 GitHub（`github.com:443`）与 Docker Hub 官方端点不可达：
   - Docker 镜像拉取已靠配置的 `registry-mirrors` 解决；若未来镜像站失效，可从外网可达机器 `docker save` 离线导入或临时指定可用镜像加速器，核对 digest 后再用。
   - **Git 摄取测试注意**：如果被测功能要 clone 公网 `https://github.com/...` 仓库，当前容器/宿主机直连网络会超时。建议 Git 摄取测试使用仓库自建的本地 HTTP Git 夹具，并在 API 与 Worker 两端一致设置精确的 `FETCH_ALLOW_CIDRS=<夹具IP>/32`（禁止 `0.0.0.0/0`）；或者使用合规的出站代理配置后另做反代/出站专项验证。
4. **Metrics 抓取边界**：`/api/v1/metrics` 默认只允许 TCP `RemoteIP` 为 `127.0.0.1`/`::1`，因此从宿主机经 `127.0.0.1:18080` 映射访问返回 403 属预期保护。未来若接入独立 Prometheus 容器跨容器网抓取，必须给 `METRICS_ALLOW_CIDRS` 配 Prometheus 容器固定 IP 的 `/32` 并重启 API，切勿改成 `*` 或用 XFF 绕过。
5. **XFF 测试限流窗口**：本次 `xff` 测试消耗了 `/api/v1/auth/bootstrap` 公开端点 60 次/分钟的固定窗口配额（该端点在此后 60 秒内对本机来源返回 429 属正常限流表现，窗口过期自动恢复；不影响 `healthz`/`readyz`/登录外其他接口）。QA 复跑前确认距上次运行超过 60 秒即可。
6. **阿里云安全组控制台核验与 QA 签署不在本报告代做**：
   - 本次外部端口结论来自**笔记本真实公网直连 TCP 探测**（非云机本机回环）+ 宿主机 `ss` + UFW 三重交叉验证，但没有阿里云控制台权限，未伪造安全组规则导出截图。请有控制台权限的同学导出安全组入方向规则附到验收记录（E-01 计划建议入方向仅放行受限来源 SSH）。
   - `docs/iteration/r1-e01-env-acceptance-report.md` 由 QA 维护，本 PR **未修改**该文件；其中 `ENV-01`–`ENV-08`（特别是 `ENV-08` 非部署人 ≤20 分钟干净环境计时重建、独立外部端口与伪造 XFF 抽查签署）留待测试工程师亲自执行并签字。
