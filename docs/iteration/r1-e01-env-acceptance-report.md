# R1 `E-01` 隔离测试环境独立验收报告

> - **文档版本**：v2.1（2026-12-29 非部署人正式独立验收终版：`ENV-04` 按轻量应用服务器防火墙口径复核转 PASS，总体 **8/8 PASS** 并签署环境全量放行；v2.0 于 16:31 签署 7 PASS / 1 BLOCKED；v1.0 于 2026-12-25 环境未交付时的首次初查存档保留于 §2 前半部分并明确标为历史）
> - **正式实测、补充复核与证据封存时间**：首轮正式实测 **2026-12-29 15:32–16:25**；`ENV-04` 云防火墙补充复核与外部复探 **2026-12-29 17:31–17:37**（Asia/Shanghai，UTC+8）；签字时间见 §0.3 与 §5.3
> - **验收执行人（测试工程师 `QA`）**：测试工程师（QA，`🧊Cold🧊` 团队测试 Agent），**非部署人**。QA 从自己的笔记本以已配置的 SSH 密钥免密直连 `ssh root@47.108.65.68`（OS 登录账号同为 `root`，但与部署执行属不同人员/不同机器会话，委托方已明确确认此「同机不同人」模式符合非部署人要求）独立完成全部实测与计时，全程未向 `Ops` 口头求助操作步骤（求助次数 **0**）。报告推送仅使用笔记本已登录的 `gh` keyring 凭据，未把任何 PAT 写入命令或文件。
> - **被验收交付方（运维工程师 `Ops`）**：`PR #35`（源分支 `ops/e01-test-env-20261229`，目标分支 `dev`，交付 HEAD `659b46486d40cb76b5e966470bc790b5f7f2f348`）；交付文档为 `deploy/test/README.md`、`docs/runbook/e01-cloud-test-env-runbook.md`、非密摘要 `/root/e01-ops-20261229/e01-evidence/handoff-summary-nonsecret.env` 与 `0600` 权限 `runtime.env` 路径指针。
> - **后端代码与构建基线**：PR #35 声明后端代码提交 `ce53803467593c4d532ca902221462f94ac154b3`。QA 本地用 `git diff` 核对 `ce53803` 与 PR #35 HEAD `659b464` 在 `cmd/`、`internal/`、`migrations/`、`go.mod`、`go.sum`、`web/src/`、`web/package.json` **差异为 0**；后续提交仅改 `deploy/test` 证据、文档与 `.gitattributes`。
> - **被测环境标识**：云服务器 `47.108.65.68`（**阿里云轻量应用服务器**，Ubuntu；控制台路径「轻量应用服务器 → 服务器 → Ubuntu → 防火墙」页签；元数据只读返回值：实例 ID `i-2vcj20dqarznw1sm1dz2`、地域 `cn-chengdu`、可用区 `cn-chengdu-b`、VPC `vpc-2vcfq7db38ye1w1lshwbr`、VSwitch `vsw-2vcubh6ew23fc6dm1c6pr`——实例 ID 虽为 `i-...` 形态，但产品形态是轻量应用服务器而非 ECS 安全组管辖，已于 v2.1 纠正）；Ubuntu 24.04（内核 `6.8.0-63-generic`），**2 vCPU / 1613 MiB RAM / 2047 MiB swap**，Docker Engine `29.10.2`、Compose `v5.8.1`。
> - **改动纪律声明**：本次验收**未修改** `Ops` 的 `deploy/test/` 文件（含服务器 `/opt/wp-r1-e01/src/deploy/test` 与 git 内文件），**未修改**任何 Go 与前端代码，`web/`、`migrations/` **零改动**；QA 脚本均放在服务器 `/tmp` 临时路径或 `/root` 私有目录（用后已清理 `/tmp` 脚本），计时重建严格使用全新干净目录与全新 `wp-r1-rebuild-*` project。测试后已复核 `/opt/wp-r1-e01/src` 566 个文件与 `659b464` blob（CRLF 归一化）**566/566 一致**，`/opt/wp-r1-e01/prebuilt` 两个二进制 SHA-256 不变。
> - **关联交付**：[PR #35 隔离测试环境](https://github.com/Rick-C173/woodpecker/pull/35)、[R1 测试策略与验收追踪表 v1](./r1-test-strategy-and-acceptance-matrix-v1.md)、[E-02 测试库护栏说明](./r1-e02-testdb-guardrails.md)。

---

## 0. 验收结论与签字（置顶结论）

### 0.1 总体结论：**PASS（8 项 PASS / 0 项 FAIL / 0 项 BLOCKED；QA 已签署独立验收结论与环境全量放行）**

- **E-01 环境独立验收总体状态**：**PASS — 8/8 项验收通过**。`ENV-04` 已于 2026-12-29 17:31–17:37 按**轻量应用服务器防火墙**口径完成复核转为 `PASS`，原唯一阻塞项 `E01-BLK-SG` 关闭，全部阻塞项清零。
- **为什么 `ENV-04` 现在判 `PASS`（取证口径纠正与判据达成）**：
  - **取证口径纠正**：这台机器是**阿里云轻量应用服务器**，公网入方向端口放行由控制台「轻量应用服务器 → 服务器 → 防火墙」页签的**轻量应用服务器防火墙**规则集控制，**不是 ECS 安全组**。v2.0 因实例元数据返回 `i-...` 形态实例 ID 误判为 ECS 安全组、按 ECS 安全组 API/CLI 写取证路径，属于产品形态误判；v2.1 已按轻量应用服务器防火墙重写 `ENV-04` 判据与取证路径，**不再引用 ECS 安全组 API/CLI**。宿主机 UFW 仍仅作辅助交叉核对，不以 UFW 替代云侧防火墙规则核对。
  - **控制台实测规则（owner 提供两轮原始截图，QA 亲自逐行目视核对并哈希封存）**：删除前共 **6 条**：`TCP 80`、`TCP 443`、`TCP 22`、`ICMP -1（全部）`、`TCP 7000`（备注 `frp`）、`UDP 7000`（备注 `frp`），来源均 `0.0.0.0/0`，状态均「已启用」；owner 已在控制台删除 `7000 TCP` 与 `7000 UDP`，删除后共 **4 条**：`TCP 80`、`TCP 443`、`TCP 22`、`ICMP -1（全部）`，来源均 `0.0.0.0/0`，状态均「已启用」。两图页脚分别为「共 6 条」「共 4 条」，均为第 1 页、`10 条/页`，单页完整展示无漏页。
  - **规则判据达成（白名单模型）**：轻量应用服务器防火墙按「已启用规则」放行入站，未命中的端口在云侧默认丢弃。删除后的 4 条规则**不含 `5432、6379、9999、9090、18080、15432、16379、19999`**，也不含 `7000`（TCP/UDP 均已移除）及任何高位映射端口（如 `28180–28183` 等），故上述端口在云防火墙层面**均未被放行**。
  - **QA 独立外部复探与宿主机交叉核验（不引用运维结论）**：QA 于防火墙删除后 **`2026-12-29T17:34:01+08:00`** 从笔记本清代理直连复探 39 个非邮件端口：正对照 `22` `OPEN_TCP`（0.032s，真实 `OpenSSH_9.6p1` banner），39 个端口**全部 `TIMEOUT_BLOCKED`**、`open_tcp_ports=[]`、`pass=true`（与 16:22 首轮 39 端口结果一致）；同时刻服务器 `ss` 非回环 TCP 监听仅 `22`（`80/443` 无监听、无 `frp` 进程/systemd 单元/容器、UDP 7000 无监听），4 个 Docker 发布端口仍全绑 `127.0.0.1`，UFW 仍仅放行 `22/tcp`。
  - **两项保留事实按委托列为非阻塞风险建议（不判 FAIL，见 `E01-OBS-07`）**：① `22` 仍对 `0.0.0.0/0` 放行（缓解事实：`sshd -T` 实测 `passwordauthentication no`、`permitrootlogin without-password`，仅密钥登录；建议按办公出口收敛 `/32`）；② `80/443` 云防火墙已放行但当前宿主机无监听（`ss` 无监听、UFW 未放行、外探超时；未来若在 80/443 启动公网服务会立即暴露，建议闲置时移除或保持最小化）。
- **其余 7 项均为 QA 亲自实测 PASS**：`ENV-01`（命名与隔离）、`ENV-02`（探针与重启后 AES-GCM 密文解密）、`ENV-03`（9 组弱密钥拒绝 + 强密钥正向对照 + 弱种子禁用）、`ENV-05`（伪造 XFF/X-Real-IP 第 61 次起 429 且审计 IP 为真实非回环 IP）、`ENV-06`（`_test` 分库、扩展、E-02 与 `envctl.sh` 防误清护栏及真实 `IT_DB` `TRUNCATE` 验证）、`ENV-07`（metrics 白名单与无密钥/种子泄露）、`ENV-08`（非部署人干净环境错峰 ≤20 分钟**可重复**重建，两轮全链冒烟均通过）。
- **签字口径说明（v2.1 更新）**：8 大项现已全部实测 PASS，满足本报告「8 大项全部实测通过方可签署环境放行」的门禁规则。QA 在 **§0.3 与 §5.3 同时签署「独立验收事实与结论」与「环境全量放行」**。`Ops`（运维交接确认）、`Arc`（安全端口与代理边界抽查）与 `Pmo`（M0 门禁登记）栏仍由对应角色本人签署/登记，QA 不代签；`Pmo` 可据 QA 已签署的放行结论办理 M0 环境门关闭登记。
- **真实性承诺与证据封存完整性**：§2.4 与 §5 收录 QA 亲自执行的命令、真实返回及对原始截图的逐行目视核验记录（明确区分本人实测、owner 控制台截图提供、模板勘误与过程异常恢复）。首轮已封存的 47 文件清单 `/root/e01-qa-acceptance-20261229/SHA256SUMS.txt` **原样保留未改动**（复核仍 47/47 OK，SHA-256 `a91b7e55...`）；v2.1 新增证据单独封存于子目录 `firewall-supplement-20261229/`（独立 `SHA256SUMS.txt` 6/6 OK），实现只追加、不改写已签证据。

### 0.2 验收项状态总览

| 验收编号 | 验收项（对应计划 E-01 / §10.1 Qa 判据） | 当前状态 | 说明（详细命令与原始输出见对应小节） |
|---|---|---|---|
| `ENV-01` | 交接卡完整性与命名空间隔离（`^wp-r1-` project、无固定 `container_name`、独立卷/Redis/唯一 `WORKER_ID`、`APP_ENV`、资源上限、`git`） | **PASS** | project `wp-r1-e01-20261229`、5 容器 label 一致、无顶层 `name`/`container_name`、3 独立卷 + 1 独立 bridge 网络 + 专属 Redis 实例/卷 + 独立镜像 tag、`WORKER_ID=wp-r1-e01-20261229-w1`、`APP_ENV=production`、`TRUSTED_PROXIES=""`、cgroup 限额生效、`git 2.43.0`、`runtime.env` 0600/父目录 0700（§5.2.1） |
| `ENV-02` | 探针与生产姿态（`healthz`/`readyz` 200、`docs` 404、SPA 与重启后密文可解密） | **PASS** | `healthz`/`readyz` 200 字段精确匹配，`docs` 与 `docs/index.html` 404 `NOT_FOUND`；模型 API Key 加密落库，重启 API（`readyz` 1.01s 恢复）与 Worker 后 `test_connection` 对 chat/embedding/rerank 全返回 `ok`、`ENCRYPTION_KEY` 容器内指纹不变、密文未变；原密码哈希与首登标记已精确复原（§5.2.2） |
| `ENV-03` | 弱口令/强密钥拒绝启动与强密钥正向对照 | **PASS** | 干净 `env -i` + `--network none` 下 9/9 负向用例均 `rc=1`（0.316–0.439s）且输出“配置校验失败，拒绝启动”、无 DB 拨号干扰；引导口令为 32 位随机 hex 非弱种子；专用临时 `_test` 库 + 合法空闲 Redis DB 11 下正向对照 `readyz` 200 且直接 SIGTERM 退出码 `0`、无 OOM、临时资源清零（§5.2.3） |
| `ENV-04` | 外部端口不可达与回环绑定（含阿里云**轻量应用服务器防火墙**规则核对） | **PASS** | 轻量应用服务器「防火墙」页签删除 `7000 TCP/UDP` 后共 4 条（TCP 80/443/22、ICMP -1，`0.0.0.0/0` 已启用），**不含 5432/6379/9999/9090/18080/15432/16379/19999、7000 及任何高位映射端口**；QA 笔记本外探仅 22 有真实 SSH banner，17:34 删除后最新复探与 16:22 复探的 39 个非邮件端口均全 `TIMEOUT_BLOCKED`（`open_tcp_ports=[]`）；宿主机非回环 TCP 监听仅 22、4 个发布端口全绑 `127.0.0.1`、UFW 仅放行 22、SSH 隧道四服务全通；QA 重建栈 `28180–28183` 运行时也全不可达。22 对全网放行与 80/443 放行但无监听按事实保留为非阻塞风险建议 `E01-OBS-07`（§5.2.4） |
| `ENV-05` | `TRUSTED_PROXIES` 直连伪造 `X-Forwarded-For`/`X-Real-IP` 限流与审计 IP | **PASS** | `TRUSTED_PROXIES=""`、`PUBLIC_RATE_LIMIT_PER_MIN=60`；临时容器以独立真实 bridge IP `172.18.0.7` 跨 65 个新 TCP 连接、每次换不同合法伪造 XFF/X-Real-IP：第 1–60 次全 `401 AUTH_001`、第 **61–65** 次全 `429 RATE_LIMITED`（`Retry-After: 60`）；60 条 `auth.login_failed` 审计 `ip` 全为 `172.18.0.7`，伪造前缀命中 0（§5.2.5） |
| `ENV-06` | 测试库名与防误清（`_test`、双库分离、`vector`/`pg_trgm`、清表护栏、`git`） | **PASS** | `APP_DB`/`IT_DB` 均含 `_test` 且不同，`psql` `current_database()` 一致，两库 `vector=1.0.0`、`pg_trgm=1.6` 就位，`TESTDB_ALLOW_NON_TEST_DB` 未设；E-02 连接前拦截与 `TruncateAll` 非 `_test` 零 `TRUNCATE` 单测、`envctl.sh` 库名/同名/覆盖/二次确认护栏全过；真实 `IT_DB` 执行 `TRUNCATE` 死锁恢复与连接回收测试通过且 `APP_DB` 零影响（§5.2.6） |
| `ENV-07` | `/api/v1/metrics` 白名单与无密钥/种子泄露 | **PASS** | 真实 TCP 回环（容器内 `127.0.0.1:8080`）200 且为 Prometheus 文本；跨容器非回环来源伪造 `XFF/X-Real-IP=127.0.0.1` 为 403 `FORBIDDEN`；宿主机映射端口与 SSH 隧道因 `docker-proxy` 转发后对端为网关 `172.18.0.1`，也均 403（包内 `check_surface.py` 明确判为预期）；`METRICS_ALLOW_CIDRS` 非 `*`；PR #35 证据清单 26/26 哈希匹配、43 个已提交文件及 QA 46 个私有归档文件对真实密钥扫描均 0 命中（§5.2.7） |
| `ENV-08` | 非部署人按交接卡 ≤20 分钟干净环境可重复重建与核心冒烟 | **PASS** | QA 本人照 README 方式 B 从干净 `git archive` 目录自编译预编译二进制并在全新 project/端口/卷/密钥下重建，且拉起前**停掉常驻 5 容器（错峰、无双栈并存）**：第 1 轮主计时到就绪 **367.20s**、到冒烟完成 **371.28s**（服务器干净段 38.31s）；第 2 轮重复验证主计时 **121.08s / 125.26s**（服务器段 32.26s），均远小于 1200s；两轮「登录改密→mock 模型 chat/embedding→上传 `.md` 至 `ready`→检索命中」冒烟全过，QA 临时资源清理归零，常驻栈恢复（§5.2.8） |
| **总体** | **8 大项全部 PASS 方可签署环境放行** | **PASS（8 PASS / 0 FAIL / 0 BLOCKED）** | 8 大项全部通过，QA 已签署环境全量放行（`E01-BLK-SG` 已关闭；`E01-OBS-07` 为非阻塞风险建议） |

### 0.3 签字栏

- **验收结论勾选**：☑ **通过（放行）**　☐ 有条件通过　☐ 不通过
- **QA 独立验收事实与结论签字（已签署）**：测试工程师（QA，`🧊Cold🧊` 团队测试 Agent；电子签署标识 `QA-Independent-Acceptance-Agent/session-20261229-e01`）　**首轮签署时间**：`2026-12-29T16:31:30+08:00`　**v2.1 复核更新签署时间**：`2026-12-29T17:41:29+08:00`（Asia/Shanghai）
  - **证据清单哈希**：① 首轮原清单（未改动，47/47 OK）`/root/e01-qa-acceptance-20261229/SHA256SUMS.txt` SHA-256 = `a91b7e55939ff6b1493bd005ca74eb311faf42423a47dd3cc74b065a0a440f15`；② v2.1 防火墙补充证据独立清单（6/6 OK）`/root/e01-qa-acceptance-20261229/firewall-supplement-20261229/SHA256SUMS.txt` SHA-256 = `50fd1f17ee90286e67d5242036b890ca56f2a4fa8330fe9def9a0800cfb8ae16`。
  - 签署声明：本人（非部署人角色）已按本报告判据独立执行全部 8 项验收并核对证据。`ENV-04` 云侧规则证据为 owner 在其已登录控制台截取的两轮原始截图，QA 未将其当作运维测试结论直接引用，而是亲自目视核对原始图片每一行规则、状态与分页总数、核验原文件哈希并封存，再以本人笔记本外部复探和服务器现场 `ss`/UFW/Docker/sshd 状态独立交叉验证一致后判 `PASS`；其余 7 项全部由 QA 亲自命令实测。`§5.2` 所列 8 项结论真实、无私钥/PAT/密码泄露。
- **环境放行通过签字（8/8 PASS 已达成，准予放行）**：**已签署 —— 环境全量放行（PASS）**。签署人：测试工程师（QA，电子签署标识 `QA-Independent-Acceptance-Agent/session-20261229-e01`）；签署时间：`2026-12-29T17:41:29+08:00`（Asia/Shanghai）。放行范围：`47.108.65.68` 上 `wp-r1-e01-20261229` 隔离测试环境可用于 R1 后续集成 / E2E 测试。附带非阻塞风险提醒（不影响放行效力，见 `E01-OBS-07`）：`22` 对 `0.0.0.0/0` 放行（已禁密码登录仅密钥认证），`80/443` 云防火墙已放行但当前宿主机无监听且 UFW 未放行。
- **运维交接确认（`Ops`）**：`待签署`（建议同时确认非阻塞交接文档补强项 `E01-OBS-03/06/07`；初始交付事实已由 PR #35 与服务器交接文件佐证，QA 不代签）
- **架构师安全端口与代理边界抽查（`Arc`）**：`待签署`（建议抽查点：`TRUSTED_PROXIES=""` 下 65 伪造头限流与审计 IP `172.18.0.7` 证据、`docker-proxy` 下 metrics 白名单语义、`ENV-04` 轻量应用服务器防火墙 4 条规则与 22/80/443 非阻塞风险项）
- **PMO M0 门禁记录（`Pmo`）**：`待登记`（QA 环境验收与环境放行已于 v2.1 签署通过，建议 `Pmo` 据本报告登记 M0 环境门第⑤项验收通过并按团队流程关闭；本栏仍由 `Pmo` 本人填写）

---

## 1. 阻塞项登记与非阻塞发现（责任人、恢复条件与恢复材料）

### 1.1 门禁阻塞项处置状态（当前未解除阻塞项：**0 个**；原 `E01-BLK-SG` 已关闭核销）

**截至 v2.1（`2026-12-29T17:41:29+08:00`），无任何未解除门禁阻塞项。** 原 `E01-BLK-SG` 已按正确的「轻量应用服务器防火墙」取证路径完成闭环，处置档案如下（不再引用任何 ECS 安全组 API/CLI 取证要求）：

| 阻塞 ID | 当前状态 | 原阻塞原因与口径纠正 | 实际收到的解锁材料与 QA 独立复核 | 关闭后结论 |
|---|---|---|---|---|
| `E01-BLK-SG` | **已关闭（CLOSED，2026-12-29 17:37 前后由 QA 核销）** | v2.0 登记为「云侧入方向规则未取证」，并误按 ECS 安全组口径要求导出。经 owner 提供控制台截图证实：本机是**阿里云轻量应用服务器**，入方向由控制台「防火墙」页签的**轻量应用服务器防火墙**管理，不存在 ECS 安全组取证问题。 | owner 于 `2026-12-29 17:31` 通过团队消息转交两轮控制台截图：① 删除前 6 条（TCP 80/443/22、ICMP -1、TCP 7000、UDP 7000，均 `0.0.0.0/0` 已启用，7000 备注 `frp`）；② 用户已在控制台删除 `7000 TCP` 与 `7000 UDP` 后为 4 条（TCP 80/443/22、ICMP -1，`0.0.0.0/0` 已启用）。QA 独立目视核对原图每行与页脚「共 6 条」「共 4 条」分页完整性，确认 4 条白名单不含任何 DB/Redis/mock/metrics/测试/高位映射端口；并于 **17:34:01** 从本人笔记本重新外探 39 个非邮件端口全部 `TIMEOUT_BLOCKED`（正对照 22 有真实 SSH banner）、核对服务器 `ss`/UFW/Docker 现场无漂移。证据封存于 `/root/e01-qa-acceptance-20261229/firewall-supplement-20261229/`（独立清单 SHA-256 `50fd1f17...`）。 | `ENV-04` → **PASS**；总体 → **8/8 PASS**；QA 已签署 §0.3/§5.3 环境全量放行。 |

> **v1.0 历史阻塞项 `E01-BLK-01`～`E01-BLK-05` 处置说明**：交付物、端口/拓扑、密钥注入路径、双库分离和 SSH 登录通道在 PR #35 部署完成后均已具备，QA 已于 2026-12-29 实测逐项核销（分别落入 `ENV-01/02/05/06/08` 的 PASS 证据中）。原 `E01-BLK-04` 担心的「只交付一个库」未发生：`APP_DB` 与 `IT_DB` 是两个真实独立数据库。历史阻塞表原文不再作为当前状态重复展示，其文字仍可从 git 历史 `d5f02f8` 查阅。

### 1.2 非阻塞发现、模板勘误与加固建议（不阻塞上述验收 PASS 与环境放行）

| 编号 | 类型 | 事实与证据 | 影响与建议（责任方） |
|---|---|---|---|
| `E01-OBS-01` | 验收脚本模板缺陷（QA 实测触发并已在本报告修正） | 原报告 §4.2 正向对照硬编码 `REDIS_DB: "57"`（负向环境构造写 `"59"`），而本环境 Redis 7 为默认 `databases=16`（合法索引仅 `0–15`）。QA 首次按模板用 `REDIS_DB=57/58` 跑正向对照时，进程正常启动但 `readyz` 返回 **503**，日志明确报 `asynq 队列指标采集失败（GetQueueInfo） err="UNKNOWN: ERR DB index is out of range"`。另注意 `redis-cli -n <越界DB>` 在 `SELECT` 失败后回落 DB 0 执行后续命令（QA 因先判断 `DBSIZE==0` 未做任何删除，实测 DB 0 始终 `keys=3` 未受影响）。 | **QA 已在 §4.2 模板中改为参数化默认 `11` 并加运行前必须确认 `SELECT` 成功且 `DBSIZE=0` 的注释**；QA 实际正向对照使用专用临时 `_test` 库 + 合法空闲 `REDIS_DB=11` 后 `readyz` 200、SIGTERM `0` 全过（§5.2.3）。建议 `Ops` 在 runbook/后续测试模板引用处同步说明 Redis 默认仅 16 库。（`QA`/`Ops` 文档同步） |
| `E01-OBS-02` | 拓扑 B 代理行为与旧静态推断差异（安全结果正确） | 宿主机 `127.0.0.1:18080` 由 `docker-proxy` 转发至 API 容器 `172.18.0.5:8080`，容器看到的 TCP `RemoteIP` 是 bridge 网关 **`172.18.0.1`**（非 `127.0.0.1`）。因此宿主机映射端口、`ssh -L` 隧道内访问 `/api/v1/metrics` 均返回 **403 `FORBIDDEN`**（即使伪造 XFF 也是 403）；只有容器内 `127.0.0.1:8080` 的真实 TCP 回环返回 **200**。包内 `check_surface.py local` 明确断言宿主机映射 metrics 403 为预期。旧报告 §2.3 中“经 `ssh -L` 隧道访问 metrics 返回 200”的静态推断被实测推翻。 | 安全目标（非白名单来源拒绝、不信 XFF、metrics 不暴露公网）完全达成，`ENV-07` 判 `PASS`；§4.4 已加拓扑 B 注解。若团队需要通过隧道读取 metrics，应使用容器内抓取或受控监控网段单独评审，不能为方便把 `METRICS_ALLOW_CIDRS` 放宽到整个 bridge 网段。（`Arc` 知悉） |
| `E01-OBS-03` | 交接文档细节可补强项 | ① `runtime.env` 存放组件变量（`APP_DB`、`IT_DB`、`POSTGRES_USER`、`POSTGRES_PASSWORD`、`WP_R1_*_PORT`），不预置字面 `TEST_DSN=` 行；`DATABASE_URL` 由 compose 渲染进容器 env，`TEST_DSN` 由 runbook §5 给出 export 拼接命令（QA 按该公式生成后实测可用）。② `envctl.sh init` 支持通过环境变量 `WP_R1_API_PORT`/`WP_R1_PG_PORT`/`WP_R1_REDIS_PORT`/`WP_R1_MOCK_PORT` 指定独立端口（QA 重建实测有效），但 `deploy/test/README.md` §3 命令块未列出这几个变量名。③ 镜像 `WP_BUILD_COMMIT=unknown`（`Dockerfile.prebuilt` 默认 `ARG COMMIT=unknown` 且 `compose.prebuilt.yml` 未传 `COMMIT` build-arg），预编译 `woodpecker` 二进制 `go buildinfo` 无 `vcs.revision`。 | 不影响本次 `ENV-01/06/08` 实测 PASS（判据看实际库名、隔离与效果，均满足）；建议 `Ops` 在 README/runbook 补一张环境变量覆盖表，并在预编译构建命令加 `-ldflags "... -X woodpecker/internal/handler.BuildCommit=<commit>"` 或给 `compose.prebuilt.yml` 传 `COMMIT` build-arg，使运行时可直接自证源码 commit。（`Ops`） |
| `E01-OBS-04` | PG 角色最小权限加固机会 | `POSTGRES_USER=woodpecker_test` 是官方 postgres 镜像初始化的超级用户（实测 `rolsuper=true, rolcreatedb=true, rolcreaterole=true`），同时用于服务 `APP_DB` 与集成测试 `IT_DB` 连接。缓解条件：PG 仅绑宿主 `127.0.0.1:15432`、独立 project 专用实例、密码 48 位随机 hex、`APP_DB` 与 `IT_DB` 物理分库且 E-02 护栏拦截非 `_test`、真实 `IT_DB` 清表对 `APP_DB` 零影响。 | `ENV-06` 判据全部满足故 `PASS`；建议后续演进为单独 superuser 仅预建扩展、服务与测试角色改为非 superuser 库所有者，进一步降低误操作爆炸半径。（`Ops` + 后端） |
| `E01-OBS-05` | 错峰恢复后常驻镜像 tag 指向说明（非数据/二进制变化） | 两轮重建后 QA 均用 runbook §6.1 官方命令 `envctl.sh up --topology b` 恢复常驻。该脚本内部会执行一次 `docker compose build api`，把常驻 tag `wp-r1-e01-20261229-app:e01` 从原镜像 ID `f2322650b696...` 重指向新打包出的 `fb7747f4ff25`；但 `up -d --no-build` 未重建运行中容器，**3 个应用容器当前仍实际引用原镜像 `f2322650b696...`**。QA 实测新 tag 镜像内二进制 SHA-256 与原镜像完全一致（`woodpecker` `3121f7d9...`、`mock-llm` `f331381b...`），数据卷、`runtime.env` SHA-256/mtime、容器内二进制也全部不变。QA 按安全红线未执行 `prune`，原 `f232...` 未打 tag 但仍被运行中容器引用。 | 环境完全可用且字节级数据/配置/二进制未变（QA 私有 JSON 中 `image_id_unchanged=false` 仅是“tag 解析到的镜像 ID”比较项，报告已说明原因，不能误读为镜像内程序变了）。后续正常重启容器使用当前 tag 也运行同一 SHA-256 二进制；无需处理，更不可执行 `image prune`。（QA 说明，`Ops` 知悉） |
| `E01-OBS-06` | QA 自编译预编译二进制与 `Ops` 预编译哈希对比说明 | QA 从干净 `git archive 659b464`（纯 LF blob）执行 README 方式 B 交叉编译：`mock-llm` SHA-256 **`f331381b8ecbcf3e34863e26b5d5894d404ce28805826d8af701103c9703e13a` 与 `Ops` 预编译文件字节级完全相同**；`woodpecker` 为 `82207d982ae20bb992dcf4b64b708f48b7a615444b9e84678468575bc1a30e0e`（`Ops` 预编译为 `3121f7d9...`）。 | `mock-llm` 不含内嵌前端，证明 QA 的 Go 1.27.4、`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 -trimpath -ldflags '-s -w'` 编译链与 `Ops` 完全等价；`woodpecker` 哈希差异来自内嵌前端产物（`Ops` 源码目录 159 个非 `.gitattributes` 管控的 `web/` 文本文件为 Windows CRLF，QA 从 git blob 导出为 LF，构建产物哈希随之不同）。QA 两轮重建均使用 **QA 自己编译的这套二进制**（非复用 `Ops` 二进制）独立通过全部冒烟。 |
| `E01-OBS-07` | **保留的云防火墙暴露面风险建议（按委托事实保留、不判 FAIL）**：① 22 对全网放行；② 80/443 已放行但当前无监听 | 轻量应用服务器「防火墙」删除后保留的 4 条规则来源全部为 `0.0.0.0/0`（另含 ICMP `-1` 全部）：<br>① **`TCP 22` 仍对 `0.0.0.0/0` 放行**：外网任意来源均可触达 SSH 端口（QA 笔记本外探确认 22 有 `OpenSSH_9.6p1` banner）。QA 于 17:34 实测 `sshd -T` 有效配置：`passwordauthentication no`、`permitrootlogin without-password`、`pubkeyauthentication yes`，即**已禁用密码登录、仅允许密钥认证**，暴力破解密码风险已被配置层抑制（主机未装 fail2ban，纯密钥模式下非必需）。<br>② **`TCP 80` 与 `TCP 443` 已在云防火墙放行但当前宿主机无监听**：17:32–17:34 实测 `ss` 无 80/443 监听（清机后原 nginx 业务已不在），宿主机 UFW 未放行 80/443，QA 笔记本外探 `80/443` 均 `TIMEOUT_BLOCKED`。**潜在风险在于未来**：一旦有人在宿主机 `0.0.0.0` 或 Docker `0.0.0.0` 上启动 80/443 服务（如临时调试 Web），云防火墙规则会立即允许公网直接访问。 | ① 与 ② 均按委托作为风险建议单列，**不因此判 `ENV-04` FAIL**。建议 `owner`/`Ops`：a) 若团队办公/笔记本出口 IP 相对固定，将 `TCP 22` 的 `来源IP` 从 `0.0.0.0/0` 收敛为办公出口 `/32`（或堡垒机 `/32`），收敛后 QA 复探时的正对照端口需改用仍在白名单内的来源可达方式确认；b) `80/443` 若无明确公网服务计划，建议在控制台删除这两条规则，仅保留 SSH（22）与 ICMP；若确需保留作未来 Web 入口，请在交接文档注明「80/443 已预放行，起服务即对公网开放」，并在 Docker 映射非 80/443 服务时继续强制 `127.0.0.1` 绑定。（`owner`/`Ops`） |

## 2. 核验记录总览：12-25 历史初查存档（§2.1–§2.3）与 12-29 正式交叉核验（§2.4）

> **历史与当前分界（必读）**：下方 §2.1–§2.3 是 2026-12-25 23:37–23:48 环境**尚未交付**时的沙箱/外部初查原始记录，逐字存档以保证审计可追溯。其中的环境判断（“无 SSH、无 Docker、无 PG、80/443 被 `rick-c173.me` nginx 占用、端口未知、E-02 未合入”等）**仅对 2026-12-25 当时成立，均已被 2026-12-29 正式验收推翻或取代**：当前 SSH 直连正常、Docker 29.10.2 运行中、80/443 外部实测超时不可达且本机未监听、测试端口与库名均已交付（§3）、E-02 护栏已合入。**本次正式结论与证据一律以 §0、§2.4、§5 为准。**

> 以下命令均由本人在本次会话沙箱中实际执行，摘录真实返回内容（时间均为 Asia/Shanghai UTC+8）。每条标明**它能证明什么、不能证明什么**。

### 2.1 本沙箱工具、端口与运行进程核查（证明：本沙箱内没有待验收的 woodpecker 环境）

**执行 1**（2026-12-25T23:38:02+08:00）：
```bash
echo "=== date ==="; date -Iseconds
echo "=== ss -lntp ==="; ss -lntp
echo "=== docker check ==="; command -v docker || echo "docker: command not found (exit $?)"
echo "=== psql check ==="; command -v psql || echo "psql: command not found"
echo "=== running server processes ==="; ps -eo pid,comm,args | grep -E 'woodpecker|server|postgres|redis|mock-llm' | grep -v grep || echo "no woodpecker/postgres/redis/mock-llm processes"
```

**真实输出**（`ss -lntp` 仅摘录关键监听项，完整进程列保留未篡改）：
```text
=== date ===
2026-12-25T23:38:02+08:00
=== ss -lntp ===
LISTEN 0      0          127.0.0.1:18080      0.0.0.0:*
LISTEN 0      0          127.0.0.1:18081      0.0.0.0:*
LISTEN 0      0            0.0.0.0:19092      0.0.0.0:*    users:(("browser-ctrl",pid=19,fd=9))
LISTEN 0      0            0.0.0.0:19091      0.0.0.0:*    users:(("agent-tool-host",pid=20,fd=21))
LISTEN 0      0          127.0.0.1:19093      0.0.0.0:*
LISTEN 0      0          127.0.0.1:40477      0.0.0.0:*    users:(("agent-tool-host",pid=20,fd=23))
LISTEN 0      0          127.0.0.1:51008      0.0.0.0:*    users:(("ckg_server",pid=17,fd=7))
LISTEN 0      0          127.0.0.1:9002       0.0.0.0:*    users:(("agent-tool-host",pid=20,fd=31))
LISTEN 0      0            0.0.0.0:9003       0.0.0.0:*    users:(("agent-tool-host",pid=20,fd=29))
LISTEN 0      0          127.0.0.1:5900       0.0.0.0:*    users:(("Xvnc",pid=9,fd=8))
LISTEN 0      0          127.0.0.1:9222       0.0.0.0:*    users:(("chrome",pid=21,fd=89))
LISTEN 0      0                  *:16000            *:*    users:(("agent-tool-host",pid=20,fd=32))
LISTEN 0      0                  *:18000            *:*    users:(("agent-tool-host",pid=20,fd=30))
LISTEN 0      0                  *:8088             *:*    users:(("browser-ctrl",pid=19,fd=11))
LISTEN 0      0                  *:8087             *:*    users:(("browser-ctrl",pid=19,fd=10))
LISTEN 0      0                  *:9091             *:*
LISTEN 0      0                  *:9001             *:*    users:(("agent-tool-host",pid=20,fd=22))
LISTEN 0      0                  *:9000             *:*    users:(("agent-tool-host",pid=20,fd=24))
LISTEN 0      0                  *:13080            *:*    users:(("fs-server",pid=18,fd=9))
=== docker check ===
docker: command not found (exit 1)
=== psql check ===
psql: command not found
=== running server processes ===
     14 python3         /usr/bin/python3 /usr/local/lib/trae-bot/chrome-design-server.py
     17 ckg_server      /app/bin/ckg_server -port=51008 ...
     18 fs-server       /app/bin/fs-server --port 13080 ...
```
（注：`ckg_server` 长参数行中间的省略号 `...` 为本报告摘录排版截断，进程名为沙箱代码索引服务，非 woodpecker 服务；`ps` 过滤无 `woodpecker`/`postgres`/`redis`/`mock-llm` 进程。`redis-server` 同样不在 PATH，此前 `which docker psql redis-server` 未返回这三个路径。）

**执行 2（识别本机 18080/18081 端口真实身份）**：
```bash
curl -sS -m 3 -i http://127.0.0.1:18080/api/v1/healthz | head -20
curl -sS -m 3 -i http://127.0.0.1:18081/api/v1/healthz | head -20
```
**真实输出**：
```text
HTTP/1.1 403 Forbidden
content-length: 31
date: Fri, 25 Dec 2026 15:38:50 GMT

Egress traffic denied by policy
---
HTTP/1.1 407 Proxy Authentication Required
proxy-authenticate: Basic realm="Egress Sidecar"
content-length: 29
date: Fri, 25 Dec 2026 15:38:50 GMT

Proxy Authentication Required
```
**结论**：本沙箱 `127.0.0.1:18080/18081` 是**沙箱 Egress Sidecar 网络代理**（返回 `Egress traffic denied by policy` / `407 Proxy Authentication Required`），**不是 woodpecker API**。这证明：① 本机没有 woodpecker 在跑；② 如果后续有人拿本沙箱 `http://127.0.0.1:18080` 当 `API_E2E_BASE_URL` 测，连到的会是沙箱代理而不是被测服务，必须避免端口撞车（共享环境端口建议避开 18080/18081，或测试时使用隧道映射到本沙箱其他未占用端口/在云机本地执行）。

**执行 3（共享交付目录检查）**：
```bash
find /home/trae/cold-team -type f -o -type d
```
**真实输出**：
```text
/home/trae/cold-team
/home/trae/cold-team/iteration
/home/trae/cold-team/iteration/round-1-iteration-plan.md
```
**结论**：共享目录中只有迭代计划本身，**没有运维交接卡、勘察报告或环境就绪通知文件**。

### 2.2 云机 `47.108.65.68` 外部网络初查（非正式 E-01 端口验收，如实标注校准过程与局限）

#### （a）方法学校准：为什么本沙箱里直接 `nc`/`socket.connect` 超时不能证明云机端口关闭

**执行**（Python 标准库 `socket` 直连，timeout=4s）：
```text
github.com:443 NOT_OPEN (TimeoutError: timed out)
github.com:22 NOT_OPEN (TimeoutError: timed out)
47.108.65.68:22 NOT_OPEN (TimeoutError: timed out)
```
**结论**：连已知正常公网开放的 `github.com:22`、`github.com:443` 直连 TCP 都超时，说明**本沙箱的直接原始 TCP 出站被沙箱出口策略拦截**。因此在本沙箱里直接 `nc -zv 47.108.65.68 5432` 超时**完全不能作为“云机安全组已拦截 5432”的证据**！同理，后来测试中发现沙箱 HTTP CONNECT 代理对任意目标端口（含 `github.com:59999` 关闭端口）都**先返回 `HTTP/1.1 200 OK`**（隧道头先回，后台再拨号），所以**只看 CONNECT 返回 200 也不能判定端口开放**。

#### （b）经沙箱 HTTP CONNECT 出口代理的校准端口探测（真实执行结果）

**校准方法**：通过沙箱出口 HTTP 代理（`127.0.0.1:18080`）发 `CONNECT <host>:<port>` 建立隧道后，在隧道内发送 `GET / HTTP/1.0`（或被动读取 SSH banner），观察是否收到真实应用层字节。校准基准：`github.com:22` 0.55s 收到 SSH banner `b'SSH-2.0-f2a366d0\r\n'`；`github.com:59999`（关闭端口）约 3.01s 无字节 EOF 关闭。

**真实执行结果 1（被动 banner / 存活探测，`probe_time: 2026-12-25T23:39:51+08:00` 起）**：
```text
CALIB github.com:22 -> OPEN_BANNER (0.55s): b'SSH-2.0-f2a366d0\r\n'
CALIB github.com:443 -> OPEN_OR_FILTERED_SILENT (no banner & no close within 4s post-CONNECT)
CALIB github.com:59999 -> CLOSED_OR_REFUSED (EOF after 3.01s post-CONNECT)
47.108.65.68:22 -> OPEN_BANNER (0.09s): b'SSH-2.0-OpenSSH_9.6p1 Ubuntu-3ubuntu13.20\r\n'
```
**真实执行结果 2（HTTP GET 应用层探测，`2026-12-25T23:41:21+08:00` 前后，每条 timeout=9s）**：
```text
github.com:59999 -> 3.01s EMPTY/CLOSED_OR_TIMEOUT (no bytes returned to HTTP GET)
47.108.65.68:80 -> 0.08s BYTES: b'HTTP/1.1 301 Moved Permanently\r\nServer: nginx\r\nDate: Fri, 25 Dec 2026 15:41:21 GMT\r\nContent-Type: text/html\r\nContent-Length: 162\r\nConnection'
47.108.65.68:8080 -> 5.00s EMPTY/CLOSED_OR_TIMEOUT (no bytes returned to HTTP GET)
47.108.65.68:3000 -> 5.00s EMPTY/CLOSED_OR_TIMEOUT (no bytes returned to HTTP GET)
47.108.65.68:9090 -> 5.00s EMPTY/CLOSED_OR_TIMEOUT (no bytes returned to HTTP GET)
47.108.65.68:5432 -> 5.00s EMPTY/CLOSED_OR_TIMEOUT (no bytes returned to HTTP GET)
47.108.65.68:6379 -> 5.00s EMPTY/CLOSED_OR_TIMEOUT (no bytes returned to HTTP GET)
47.108.65.68:9999 -> 5.00s EMPTY/CLOSED_OR_TIMEOUT (no bytes returned to HTTP GET)
47.108.65.68:15432 -> 5.00s EMPTY/CLOSED_OR_TIMEOUT (no bytes returned to HTTP GET)
47.108.65.68:16379 -> 5.00s EMPTY/CLOSED_OR_TIMEOUT (no bytes returned to HTTP GET)
47.108.65.68:18080 -> 5.00s EMPTY/CLOSED_OR_TIMEOUT (no bytes returned to HTTP GET)
47.108.65.68:19999 -> 5.00s EMPTY/CLOSED_OR_TIMEOUT (no bytes returned to HTTP GET)
```
补充对 `https://47.108.65.68:443/` 的真实 TLS/HTTP 观测（经同一出口代理，`curl` 命令真实执行）：
```text
> CONNECT 47.108.65.68:443 HTTP/1.1
* CONNECT tunnel established, response 200
*  subject: CN=rick-c173.me
*  issuer: C=US; O=Let's Encrypt; CN=YE2
...
HTTP/1.1 200 OK
HTTP/2 200
server: nginx
content-type: text/html; charset=utf-8
strict-transport-security: max-age=31536000
...
    <title>
      Rick file cabinet
    </title>
```

#### （c）从上述真实输出能得出的结论（仅限初查，不冒充交接后验收）

1. **`47.108.65.68` 是承载既有线上/个人服务的活跃主机**：公网 `443` 提供 `nginx` HTTPS 服务（证书 `CN=rick-c173.me`，页面标题 **`Rick file cabinet`**），`80` 为 `nginx` 301 跳转，`22` 开放 OpenSSH。**这不是一台空白测试机！**
   - **对 Ops 的硬约束**：测试环境**严禁占用宿主机 80/443 端口、严禁修改或重载系统既有 nginx 配置去抢 `/` 路由、严禁对非 `wp-r1-*` 容器/卷执行停止或清理**（计划 §5.4.3 已规定，本次探测从外部证实了这条红线的现实必要性）。
2. **端口 `22` 对公网开放**（返回真实 SSH banner）：若非刻意对全网开放 SSH，建议 Ops 按 §5.4.1 核查云安全组将 22 收敛到办公/测试固定出口 `/32`；至少确认仅密钥登录、禁密码登录。
3. **常见 DB/Redis/mock/metrics 端口（5432/5433/6379/6380/15432/16379/9999/19999/9090/3000/8080）在本次经代理 HTTP 探测中均未返回应用层字节**（5s 窗口无响应）。由于：
   - 探测经由共享出口代理（代理的拨号超时/策略过滤行为会影响超时形态，5s 是代理拨号超时窗口而非目标机明确 RST）；
   - 测试环境**尚未部署/交付**，将来实际映射的宿主端口可能不同于这些默认值；
   因此这项结果**不能抵扣** `ENV-04` 正式验收。正式 `ENV-04` 必须在环境交付后按交接卡**实际端口**，用 §4.3 的**带正对照直连探针**从**非云机外部机器**实测，并结合云机本机 `ss -lntp` 与 `docker inspect` 端口绑定三方交叉确认。

### 2.3 代码静态核对结果（验收判据的代码依据，`DEV0 = 748218c`）

| 核对点 | 代码位置与事实 | 对验收命令/判据的影响 |
|---|---|---|
| HTTP 监听绑定地址 | `cmd/server/main.go:408`：`srv := &http.Server{Addr: fmt.Sprintf(":%d", cfg.Port), ...}`；`internal/config/config.go` 仅有 `APP_PORT`（默认 8080），**没有 `APP_HOST` 绑定地址变量** | **拓扑 A（宿主机直接运行 Go 二进制）会监听全部网卡（`0.0.0.0`/`::`）**，不能只靠 `127.0.0.1` 环境变量绑定！云机上用拓扑 A 时，必须由**云安全组 + 宿主机防火墙**阻断公网访问 `APP_PORT`，并在 `ENV-04` 用外部探针实测验证；拓扑 B 可用 Docker `ports: ["127.0.0.1:<port>:8080"]` 限制回环绑定 |
| 强密钥阈值与占位检查 | `internal/config/config.go:26–40`：`MinJWTSecretLen=16`、`MinEncryptionKeyLen=16`、`placeholderMarker="CHANGE_ME"`（`strings.ToUpper` 大小写不敏感包含判断）；`:451` `web` 模式 `BOOTSTRAP_TOKEN` ≥16；`:454` `BOOTSTRAP_MODE` 仅允许 `env\|web\|disabled`；`:468–492` 仅 `production`/`prod`（`:410` 别名）强校验 `JWT_SECRET`/`ENCRYPTION_KEY` 非空且 ≥16、各密码/Token 不含 `CHANGE_ME` | 负向测试必须显式设 `APP_ENV=production`（及抽测别名 `prod`），并设**干净环境（`env -i`）与空 `cwd`** 防止目录下 `.env` 文件的强密钥把弱值“覆盖/补齐”导致假阴性。`16` 字节整与 `15` 字节是天然边界（可顺带补 15 字节边界，长度够但含 `CHANGE_ME` 也必须拒） |
| `.env` 文件加载优先级 | `internal/config/config.go:247–272`：加载 `.env`、`.env.<APP_ENV>`；**进程已显式设置（`os.LookupEnv` 存在）的环境变量优先于文件**（`APP_ENV` 选择环境文件后不被文件反向切换） | 用 `docker compose run` 做弱密钥测试时，compose 的 `env_file` 注入与 `environment` 覆盖关系需防歧义——**优先用宿主机二进制 + `env -i` 显式变量**最确定；容器法则用 `docker compose ... run --rm -e KEY=VAL` 显式 `-e` 覆盖并先 `printenv`（仅打印非密钥长度）确认 |
| `TRUSTED_PROXIES` 与伪造 XFF | `router.go:116` `r.SetTrustedProxies(trustedProxyList(cfg.TrustedProxies))`；`trustedProxyList("")` 返回**空 slice**（`:176–184`）；`trusted_proxy_test.go:38` 验证 `trusted=""` 时伪造 XFF/X-Real-IP 被忽略、`ClientIP` 取 TCP 对端 IP | 直连测试必须确认进程/容器实际 `TRUSTED_PROXIES` **为空**（不能是 compose 默认宽 RFC1918 网段，见 `docker-compose.yml:65`）；伪造头用合法 IPv4（`203.0.113.x` 文档测试段），不要填非法字符串（非法值按代码也会回落对端 IP，测不出“伪造合法 IP 是否被采信”） |
| 公开认证端点 IP 限流阈值与键 | `config.go:290` `PUBLIC_RATE_LIMIT_PER_MIN` 默认 **60**/min；`router_routes.go:27` 挂在 `/auth/login`、`/auth/register` 等 `pub` 组；`ratelimit.go:50–73` 固定窗口 1 分钟，`IPKey = "ip:" + c.ClientIP()`（`:110–111`）；`auth.go:146–151` 用户名不存在直接返回 `AUTH_001`，**不进入密码失败计数**（只有用户存在且密码错才累加 `FailedAttempts` 到 5 次锁 10 分钟 `AUTH_002`） | 测伪造 XFF 限流绕过时应：① 使用**每次不同且不存在的用户名**（既避开账号锁定，又排除业务差异干扰）；② 按交接卡实际 `PUBLIC_RATE_LIMIT_PER_MIN` 计算第 N+1 次预期 `429 RATE_LIMITED`（不要默认按 10 次测！）；③ **放在所有登录用例之后执行**，测完等窗口恢复 |
| 探针与生产 docs | `health.go:47` 正常 `readyz` 200 `{"status":"ok","db":"up","redis":"up"}`；`:50–63` DB down → 503 `SYS_001`（`db:"down"`），Redis down（DB up）→ 503 `SYS_002`（`redis:"down"`）；`healthz` 恒 200 不探测依赖。`docs.go:16` 仅 `env == "development"` 注册 `/docs/*any`，非 dev 下 `/api/v1/docs/index.html` 走 `NoRoute` 对 `/api/` 前缀返回 JSON **404 `NOT_FOUND`**（`router.go:188–191`） | `ENV-02` 断言 `healthz`/`readyz` 的精确 JSON 字段；生产 `/api/v1/docs/index.html` 断言 HTTP 404 且 JSON `code == "NOT_FOUND"` |
| `metrics` 白名单 IP 取值 | `router.go:147` `/api/v1/metrics` 挂 `middleware.IPAllowlist(cfg.MetricsAllowCIDRs)`；`config.go:387–393` 生产默认 `METRICS_ALLOW_CIDRS="127.0.0.1/32,::1/128"`；`ipallowlist.go:67–72` **使用 `c.RemoteIP()`（TCP 对端，不信 XFF）**，非白名单返回 **403 `FORBIDDEN`** | loopback 访问 `metrics` 应 200；**非白名单来源即使伪造 `X-Forwarded-For: 127.0.0.1` 也应 403**。注意：通过 `ssh -L` 隧道访问时服务器侧对端是 `127.0.0.1`，`metrics` 会返回 200——所以“metrics 不公网可达”要靠外部非 loopback 探测或云安全组不开放端口证明，不能靠“SSH 隧道里 curl metrics 返回了 403”当证据 |

---

---
### 2.4 2026-12-29 正式独立验收交叉核验、方法学校准与过程异常透明记录

> 本节与 §5 是 **2026-12-29 环境交付后的正式独立验收记录**；上方 §2.1–§2.3 为 2026-12-25 交付前初查存档（其中“无 SSH/无 Docker/80 与 443 被 nginx 占用/测试端口未知”均只反映 12-25 当时状态，**不代表当前状态**：当前 SSH 直连正常、Docker 29.10.2 在跑、80/443 外部实测均超时不可达且宿主机未监听）。**术语口径提示**：历史存档 §2.1–§2.3 中泛称的“云安全组”系按当时未交付前假定书写，按 v2.1 核实的产品形态，本机实际指**阿里云轻量应用服务器防火墙**（控制台「防火墙」页签），不是 ECS 安全组。

#### 2.4.1 被测源码、预编译产物与运行容器的对应关系（QA 自算，不引用运维结论）

1. **PR #35 与提交基线**：`gh pr view 35` 实测 `state=OPEN`、`baseRefName=dev`、`headRefName=ops/e01-test-env-20261229`、`headRefOid=659b46486d40cb76b5e966470bc790b5f7f2f348`；提交链 `d5f02f8 (origin/dev)` → `ce53803`（部署代码）→ `eebae40`（证据/runbook/IT 扩展说明）→ `659b464`（`.gitattributes` LF 固化）。`ce53803` 与 `659b464` 的后端/迁移/前端源码输入 `git diff --stat` 为空。
2. **服务器 `/opt/wp-r1-e01/src` 逐文件 git blob 校验**：QA 在本地用 `git ls-tree -r 659b464` 提取 `cmd/`、`internal/`、`migrations/`、`deploy/test/`（不含 evidence）、`web/`（不含 `dist`）及 `go.mod`/`go.sum`/`.gitattributes`/`Dockerfile` 共 **566** 个文件的 blob SHA-1，上传到服务器脚本逐个重算：
   - 精确字节一致 `407` 个；`CRLF→LF` 归一化后一致 **566/566**，`bad_norm_count=0`。
   - 差异原因：`file` 实测 `/opt/wp-r1-e01/src/web/src/App.tsx` 为 `with CRLF line terminators`，而 `internal/service/auth.go`、`deploy/test/scripts/envctl.sh` 为 LF；即 `Ops` 从 Windows 工作树打包上传了工作树副本，文本内容（忽略 CRLF）与 `659b464` 完全一致。
3. **二进制哈希与容器一致性**：
   - `/opt/wp-r1-e01/prebuilt/woodpecker` SHA-256：`3121f7d962cddf9f2c482649b406ce04653f915356f41b6827c6edb39de03d9d`；`mock-llm`：`f331381b8ecbcf3e34863e26b5d5894d404ce28805826d8af701103c9703e13a`。
   - `docker exec` 实测 `api`、`worker`、`mock-llm` 三个容器内 `/usr/local/bin/woodpecker` 与 `/usr/local/bin/mock-llm` 的 SHA-256 **全部与上述两个文件逐一相同**。
   - 镜像：被测应用镜像原 ID `sha256:f2322650b69659d0a5c7da469b9a2c6de70cffe7524c541f67da0bce5c297511`；`pgvector/pgvector:pg17` ID `sha256:5b07d56d9dff...`（digest `pgvector/pgvector@sha256:5b07d56d9dff...`），`redis:7.2-alpine` ID `sha256:2f66de68111e...`。
   - `go buildinfo` 解析：两个二进制均为 `go1.27.4` 编译，模块 `woodpecker (devel)`，无 `vcs.*` 构建戳（与 `WP_BUILD_COMMIT=unknown` 一致，见 `E01-OBS-03/06`）。

#### 2.4.2 阿里云轻量应用服务器防火墙口径纠正与控制台取证核验（v2.1 重写）

1. **产品形态与取证口径纠正（v2.0 为什么写错）**：
   - v2.0 时 QA 读到实例元数据 `instance-id=i-2vcj20dqarznw1sm1dz2`、`region-id=cn-chengdu`、`vpc-id=vpc-2vcfq7db38ye1w1lshwbr` 等字段（轻量应用服务器底层同样暴露这组元数据），先入为主认定本机按 ECS 安全组管理，并因本机与服务器无云 API 凭据（无云 CLI、无配置文件、无凭据环境变量、元数据 RAM 角色路径 404）将云侧规则子项标为 `BLOCKED`。
   - **v2.1 经 owner 提供的控制台原图核实**：本机控制台左侧导航为「轻量应用服务器」（含「服务器 / 快照 / 镜像 / 域名 / 密钥对 / **防火墙模板** / 命令助手 / 内网互通 / 配额管理」），面包屑为「轻量应用服务器 / 服务器 / Ubuntu」，实例标题 `Ubuntu`、`IPv4 47.108.65.68`，当前高亮页签为「**防火墙**」。因此本机的云侧公网入站规则集是**轻量应用服务器防火墙**，正确取证路径是控制台「服务器 → 防火墙」页签的规则列表截图/导出，**不是 ECS 安全组**。ECS 安全组 API/CLI 不适用于该产品页签的防火墙规则，本报告自 v2.1 起在判据、取证路径与复核动作中**不再引用 ECS 安全组 API/CLI**。
2. **取证独立性说明（诚实边界）**：QA 笔记本与服务器均无已登录的阿里云控制台会话或云 API 凭据，因此两张控制台截图由 **owner 在自己已登录的控制台截取并提供**；QA **未直接照抄 owner 或转述者的文字结论**，而是：
   - 用图像读取工具亲自打开两张原始 PNG，逐行核对「协议 / 端口范围 / 来源IP / 状态 / 标签 / 备注」与底部「共 N 条 / 页码 / 每页条数」，并核验附件原始文件与归档副本 SHA-256 完全一致；
   - 独立在删除后的现场（17:32–17:34）从本人笔记本执行外部 TCP 直连复探，并登录服务器只读核查 `ss`、`ufw status`、`docker inspect`、`ps`、`systemctl` 与 `sshd -T`，交叉验证规则效果与环境状态吻合。
3. **控制台两轮规则截图逐行核对结果**：

| 序号 | 删除前规则（原图 1，共 6 条） | 删除后规则（原图 2，共 4 条） | 来源 IP | 状态 | 备注 / 变化 |
|---|---|---|---|---|---|
| 1 | TCP `80` | TCP `80` | `0.0.0.0/0` | 已启用 | 保留（当前宿主机无 80 监听） |
| 2 | TCP `443` | TCP `443` | `0.0.0.0/0` | 已启用 | 保留（当前宿主机无 443 监听） |
| 3 | TCP `22` | TCP `22` | `0.0.0.0/0` | 已启用 | 保留（SSH 仅密钥登录） |
| 4 | ICMP `-1（全部）` | ICMP `-1（全部）` | `0.0.0.0/0` | 已启用 | 保留（ICMP 协议，非 TCP/UDP 端口） |
| 5 | TCP `7000` | **已删除，不存在** | 原为 `0.0.0.0/0` | 原已启用 | 原备注 `frp`，本轮已移除 |
| 6 | UDP `7000` | **已删除，不存在** | 原为 `0.0.0.0/0` | 原已启用 | 原备注 `frp`，本轮已移除 |
| **页脚** | **共 6 条，第 1 页，10 条/页** | **共 4 条，第 1 页，10 条/页** | — | — | 两图均单页容纳全部规则（6 < 10、4 < 10），分页器均只显示第 1 页，**无第 2 页隐藏规则** |

   - **画面完整性透明说明**：原图 1（`console-firewall-before-delete-6-rules.png`）为完整控制台页面（含实例名 `Ubuntu`、`IPv4 47.108.65.68` 与「防火墙」高亮页签）；原图 2（`console-firewall-after-delete-4-rules.png`）为同一规则表格区域的裁剪截图（表头七列名称、顺序、行样式与页脚分页组件完全一致，顶部服务器 IP 栏未包含在裁剪框内）。两张图规则顺序、字体、列宽与操作列按钮一致，且原图 2 恰好只比原图 1 少掉备注 `frp` 的两行 `7000`；结合 owner 消息明确说明删除的是 `7000 TCP/UDP`、以及 QA 删除后实测 `7000` 不可达且宿主机无监听，可相互印证原图 2 对应 `47.108.65.68` 删除后的同一规则表。另两张截图画面内不含拍摄时钟，变更时间窗由 owner `17:31` 消息送达时间与 QA `17:32–17:34` 现场复测结果共同夹逼确认。

4. **轻量应用服务器防火墙规则判据核对结论（PASS）**：
   - 轻量应用服务器「防火墙」采用白名单规则放行：只有「已启用」规则匹配的协议/端口/来源流量才会被云侧放行，未命中的入站流量默认丢弃。
   - 删除后仅有的 TCP 放行端口为 **`80`、`443`、`22`**（外加 ICMP `-1`，仅 ICMP 非 TCP/UDP 端口）。因此委托要求核对的 **`5432、6379、9999、9090、18080、15432、16379、19999`** **全部不在放行规则中，云防火墙均未放行**；`7000`（TCP 与 UDP）已删除放行；**所有高位映射端口**（包括 QA 重建测试使用过的 `28180–28183`、`28080/25432/26379/29999` 等）也均未被放行。宿主机 UFW 仅作辅助交叉核对（同样只放行 22），判据达成不依赖 UFW 替代云侧规则。

#### 2.4.3 公网端口探测方法学校准：直连可用、但邮件端口 25/110/143 存在本机出口透明劫持

1. **正/负对照（笔记本清代理直连原始 TCP）**：
   - `47.108.65.68:22`：`OPEN`（0.016–0.203s），收到真实应用 banner `SSH-2.0-OpenSSH_9.6p1 Ubuntu-3ubuntu13.20\r\n`。
   - `47.108.65.68:59999`：`TimeoutError`（4s 超时）；`47.108.65.68:80/443/5432/6379/18080/15432/16379/19999` 等全部连接超时无响应。
   - 证明笔记本到目标 IP 的原始 TCP 出站**未被统一策略拦截**（区别于 12-25 旧沙箱 `github.com:22` 也超时的环境），外部探测结果对本目标有效。
2. **大范围扫描与 25/110/143 假阳性识别（重要校准，避免误判云机开放邮件端口）**：
   - QA 用异步 TCP connect（并发 256、单端口超时 2.0s）扫描 TCP `1–10000` 加常用/项目高位端口（非 22 共 **10029** 个端口，耗时 `84.16s`），扫描后再次连 22 收到真实 SSH banner。裸 `connect` 结果为除 `22` 外还有 `25, 110, 143` 显示 `OPEN_TCP`。
   - QA **没有**据此误报云机开放邮件端口，也没有忽略它，而是做了三层交叉验证：
     1) 云机宿主机 `ss -lntp` 非回环 TCP 监听**只有 `22`**（无 25/110/143 进程监听），Docker 容器端口也只绑回环；
     2) 顺序重连 `47.108.65.68` 的 `25/110/143`：虽在 15–156ms 内 `connect` 成功，但等待 **4s 均无任何 SMTP/POP3/IMAP banner**（而同笔记本连真实邮件服务器 `smtp.qq.com:25` 在 0.047s 收到 `220 ... QQ Mail Server` banner）；相邻端口 `26/111/1143` 均为超时；
     3) **RFC 5737 不可路由保留测试地址对照铁证**：向根本不存在真实主机的文档保留 IP `192.0.2.123`、`198.51.100.77`、`203.0.113.99` 连接 `25/110/143`，同样全部在 **0–16ms** `connect` 成功且随后 **4s 超时无任何 banner**（9/9 全部如此）！
   - **结论**：笔记本所在出口网络存在针对邮件端口 `25/110/143` 的透明 SYN 代理/劫持中间设备（对任意目标 IP 都代答 SYN-ACK 然后静默）。因此本探测机上**有真实应用层响应证明可达的公网端口只有 `22`**；排除这 3 个已被对照实验证明的劫持端口后，正式探测的 32 个端口（§4.3 脚本，rc=0）与最终 39 个端口（含常驻与 QA 临时重建端口，均不含邮件端口）全部不可建立 TCP 连接（`open_tcp_ports=[]`）。
   - 原始证据：`broad-port-scan.json`（SHA-256 `9d0e930ed4a1f177ca6244706c759cebc366d1de7fa4ed26fd440c05b3681b11`）与 `doc-ip-mail-intercept-proof.json`（SHA-256 `e5b729e2b20f679ec4eadfa76273d04c6dc2b92688d0a41854f63260699fac31`），均已归档至私有证据目录。
   - **与全来源网段规则的互补关系（v2.1 更新）**：外部端口实测代表 QA 笔记本出口视角，而轻量应用服务器「防火墙」规则列表中的 4 条规则来源均为 `0.0.0.0/0`（面向所有 IPv4 来源同一规则），因此「规则列表全量核对（白名单不含测试/高位端口）+ 外部实测（测试端口不可达、22 正对照可达）」两者互证。若未来 `22` 收敛到特定办公 `/32` 导致非办公来源探测 22 也不通，应换用交接卡指定且探测机来源已被放行的正对照端口。若 owner 希望额外消除本机出口中间盒因素，可从另一台干净外网主机复跑 §4.3 脚本（非阻塞辅助项）。

#### 2.4.4 QA 测试脚本自身过程异常与恢复记录（非产品缺陷，完整披露）

为使记录完全可审计，本次执行中有两次 **QA 自建测试脚本自身的缺陷**（均非被测代码缺陷），QA 当场恢复并验证了环境复原：

1. **`ENV-02` 首轮临时脚本未捕获 TCP reset 导致清理中断（15:54–15:56）**：
   - 原因：QA 自写的临时 Python `http()` 只捕获了 `urllib.error.HTTPError`，漏捕了 `docker restart api` 瞬间 `docker-proxy` 重置连接抛出的 `ConnectionResetError`。脚本在第一次 readyz 轮询异常退出，随后 `finally` 中清理请求又因容器尚在重启瞬间同样报 `ConnectionResetError` 未捕获而中断。
   - 现场影响：常驻 `tenantadmin_init` 的密码已被脚本改为未落盘的临时随机密码；临时创建的 1 个非默认模型服务（`id=1`，名 `qa-e01-restart-4d636521`）和 3 个非默认条目（`id=1,2,3`，`service_id=1`、`is_default=false`）暂留在 `APP_DB`。被测 API 本身 **0.5s 后正常重启成功**（日志 `07:54:33.915 进程退出 exit_code=0` → `07:54:34.399 api 已启动`），测试前应用二进制与配置无任何损坏。
   - 恢复与验证：QA 在笔记本用 `argon2-cffi` 按应用 `internal/crypto/password.go` 完全相同的参数（`argon2id v=19, m=65536, t=3, p=2, salt=16B, key=32B`）为 `runtime.env` 中的原卡面密码生成新 PHC 哈希（通过 SSH stdin 管道传输，不进命令行/日志），先在只读核对服务/条目 ID 与名称归属后于**单个数据库事务**内删除这 3 条条目和 1 条服务、更新 `password_hash` 为原密码的新哈希、恢复 `must_change_password=true` 并递增 `token_version`。随后实测：
     ```text
     verify_users=2,verify_svcs=0,verify_ents=0,mcp=true
     HTTP login with card password after recovery: 200 must_change_password=True
     gated endpoint with initial-password token: 403 AUTH_007   （首登未改密门禁复原）
     ```
     恢复结果文件 `env02-recovery-verify.json` 已归档。之后用加固脚本（捕获全部网络异常、预存原始哈希到 root-only `0600` 恢复文件）重跑 `ENV-02` 全流程 **PASS**。
   - 最终常驻账号状态：`tenantadmin_init` 的 `password_hash` 恢复为与测试前完全字节一致的字符串、`must_change_password=t`（卡面原密码登录返回 200 `must_change_password=true`），模型服务/条目表计数恢复为 `0/0`。唯一正常差异是 `token_version` 因改密与复原递增（用于吊销 QA 测试签发的 JWT），以及审计表按只增不删原则新增了 QA 测试期间的 `user.change_password`、`model.service_update` 等正常审计行（未删除任何审计记录）。
2. **`ENV-03` 正向对照首轮照抄模板 `REDIS_DB=57` 越界（已转化为模板勘误 `E01-OBS-01`）**：详见 §5.2.3 与 §4.2 修正说明；未对 DB 0 的 3 个常驻 Redis key 做任何删除（复核 `INFO keyspace` 前后均为 `db0:keys=3`）。
3. **`ENV-08` 第二次重建的来源与未中断收尾说明**：
   - 第 1 轮计时重建脚本在本地前台工具 600 秒超时限制处被工具转入后台；实际远端与本地业务逻辑在第 **468.48s** 已全部跑完并退出（只因 Windows 上删除含 `node_modules` 的干净目录耗时较长使外层进程尚未立即退出）。
   - 随后工具执行器在后台**自动重放**了同一条本地驱动命令，于 `16:16:07` 启动了第 2 轮本地驱动。QA 发现后立即通过 `StopCommand` 终止外层任务，但远端 Python（PID `302422`）在其原 SSH 会话中仍存活并已执行到收尾前段。为避免在半途强杀导致跳过 `finally`，QA **有意不杀远端进程**，改为阻塞等待其自然完成 `finally`（实测 54s 后自然退出），随后逐项复核：第 2 轮 QA 的 5 容器/3 卷/网络/`runtime.env`/临时目录/专属镜像 tag 全部清理为 0，常驻 5 容器全部恢复 `Up`、`readyz` 200。
   - 因此第 2 轮虽非人工排期触发，但它同样满足「QA 非部署人自动流程、全新干净源码目录、全新 project `wp-r1-rebuild-12291616`、全新端口/卷/密钥、常驻全程错峰停止、独立外部端口探测、完整业务冒烟、自动清理与恢复」的全部条件，且与第 1 轮构成真实的**两次独立可重复重建实测**（第 1 轮无缓存倾向耗时 371.28s，第 2 轮热缓存耗时 125.26s）。QA 如实披露触发来源，不虚报实验安排。

## 3. 环境交接前置输入表（2026-12-29 实测填齐，凭据只存路径不存明文）

下表替换 v1.0 中的 `<BLOCKED>` 占位。所有非密参数均经 QA 现场读取 `docker inspect`、`runtime.env`（仅读非密项）、`ss` 与 `psql` 核实；敏感值只从 `0600` 文件或容器内存环境注入 QA 子进程，**不写入本报告**。

| 参数名 | 来源 | 本次实测值 / 存放位置 |
|---|---|---|
| `ENV_HOST_KIND` | 交接 runbook §1 / 元数据实测 | `cloud-47.108.65.68`（阿里云 `cn-chengdu` / `cn-chengdu-b`，实例 `i-2vcj20dqarznw1sm1dz2`） |
| `SSH_TARGET` / `SSH_KEY_PATH` | 委托方指定 / 实测连通 | `root@47.108.65.68`（使用笔记本默认 SSH 密钥/agent 免密登录，未指定非默认私钥路径；密码登录未使用） |
| `COMPOSE_PROJECT_NAME` | `runtime.env` / `envctl` / inspect labels | `wp-r1-e01-20261229`（注意：`envctl.sh` 生命周期入参名是 `WP_R1_PROJECT`，脚本内部覆盖 `COMPOSE_PROJECT_NAME` 并以 `-p` 传入） |
| `COMPOSE_FILES`（常驻栈） | `docker inspect` label `com.docker.compose.project.config_files` | `/opt/wp-r1-e01/src/deploy/test/compose.test.yml` + `/opt/wp-r1-e01/src/deploy/test/compose.prebuilt.yml`（工作目录 `/opt/wp-r1-e01/src/deploy/test`；`envctl.sh down` 内部叠加 `compose.deps.yml`） |
| `TOPOLOGY` | compose 与进程模式 | `B`（容器化 `api` `--mode=api` + `worker` `--mode=worker` + 独立 `postgres` + 独立 `redis` + 独立 `mock-llm`） |
| `API_BASE_URL` | 端口绑定实测 | 服务器宿主机本地：`http://127.0.0.1:18080`；笔记本访问：`ssh -N -L 127.0.0.1:<本地空闲端口>:127.0.0.1:18080 root@47.108.65.68`（QA 实测本地 `28080` 映射成功） |
| `SERVER_BIN`（拓扑 A 备用） | 拓扑 B 容器内路径 | 拓扑 B 主测不依赖宿主机二进制；容器内为 `/usr/local/bin/woodpecker`（镜像 `ENTRYPOINT ["woodpecker"]`）。宿主机预编译副本 `/opt/wp-r1-e01/prebuilt/woodpecker`（SHA-256 `3121f7d9...`）仅作来源核对 |
| `MOCK_DATA_URL` | README §4 / compose / 隧道实测 | 容器网内（API/Worker 调用）：`http://mock-llm:9999/v1`；宿主机回环：`http://127.0.0.1:19999/v1`；笔记本隧道映射后如 `http://127.0.0.1:29999/v1`（QA 实测 `/v1/embeddings` 返回 1024 维向量） |
| `TRUSTED_PROXIES` | 容器 `Config.Env` 实测 | 空串 `""`（api、worker 均为空） |
| `FETCH_ALLOW_CIDRS` | `runtime.env` / 容器 env 实测 | 空串 `""`（精确 `/32` 白名单默认未放任何网段） |
| `METRICS_ALLOW_CIDRS` | `runtime.env` / 容器 env 实测 | `127.0.0.1/32,::1/128`（不含 `*`） |
| `PUBLIC_RATE_LIMIT_PER_MIN` | `runtime.env` / api env 实测 | `60`（另有普通登录态/全局限流 `RATE_LIMIT_PER_MIN=100`） |
| `QUERY_REWRITE_ENABLED` | 容器 env 实测 | `false`（api 与 worker 均为 `false`） |
| `ENV_FILE`（0600 权限） | `docker inspect` label `project.environment_file` + `stat` | `/root/.local/state/woodpecker-r1/wp-r1-e01-20261229/runtime.env`（权限 `0600 root:root`，父目录 `0700`；文件 SHA-256 `d252a8ffa936f18ced89f83b0dac21a36ee109f6f3dec22f5100e4c7c5fb2a27`、大小 988B、mtime `2026-12-29 15:13:13 +0800` 全程未变） |
| `APP_DB` / 服务 `DATABASE_URL` 库名 | `runtime.env` / api 容器 `DATABASE_URL` / `psql` | `APP_DB=wp_r1_e01_20261229_app_test`；api/worker 容器内 `DATABASE_URL=postgres://woodpecker_test:<密码见0600文件>@postgres:5432/wp_r1_e01_20261229_app_test?sslmode=disable`（`psql` 实测 `current_database()` 为 `wp_r1_e01_20261229_app_test`） |
| `IT_DB` / `TEST_DSN` 库名 | `runtime.env` / runbook §5 公式 | `IT_DB=wp_r1_e01_20261229_it_test`；`TEST_DSN` 按 runbook §5 公式 `postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:${WP_R1_PG_PORT}/${IT_DB}?sslmode=disable` 生成（笔记本跑 Go 测试时把 host:port 换为 SSH 本地转发地址 `127.0.0.1:25432`，QA 已实测连真 PG 通过）。库名含 `_test` 且与 `APP_DB` 不同 |
| `POSTGRES_USER` / `PG_PORT` | `runtime.env` | 用户名 `woodpecker_test`（角色为 PG 初始化 superuser，见 `E01-OBS-04`），宿主回环端口 `15432` → 容器 `5432` |
| `REDIS_ADDR` / `REDIS_DB` / 鉴权 | 容器 env / Redis 实测 | 容器内 `redis:6379`，宿主回环 `127.0.0.1:16379`；逻辑库 `REDIS_DB=0`（独立专用 Redis 实例/容器/卷，`databases=16`）；开启 `requirepass`（无密码 PING 返回 `-NOAUTH`，带密码返回 `PONG`） |
| 引导管理员与首登改密状态 | `runtime.env` / DB 实测 | `BOOTSTRAP_SYSADMIN_USERNAME=sysadmin_init`（role 1 sysadmin，`must_change_password=t`）、`BOOTSTRAP_TENANT_ADMIN_USERNAME=tenantadmin_init`（role 2 tenantadmin，测后已恢复 `must_change_password=t`）；`BOOTSTRAP_MODE=env`（api）、worker 为 `disabled`；`BOOTSTRAP_FORCE_PASSWORD_CHANGE=true`；密码均为 32 位随机 hex，存于上述 `0600 runtime.env`，**明文不入报告**。`tenantadmin_init` 卡面密码经 QA 实测可登录且返回 `must_change_password=true`；未改共享卡面最终口令 |
| Worker `WORKER_ID` / 重启策略 | 容器 env / `HostConfig` | `WORKER_ID=wp-r1-e01-20261229-w1`；全部服务 `restart="no"`（人为保留给故障演练；宿主机重启需按 runbook §6.1 恢复） |
| QA 私有证据归档目录（仅 root 可读） | QA 本次实测生成 | 服务器 `/root/e01-qa-acceptance-20261229/`（目录 `0700`、文件 `0600`；只含脱敏日志、非密 JSON、公开探针脚本输出与哈希清单，**不含密钥明文**） |

## 4. 可执行独立验收清单（环境交接后按顺序执行）

### 4.1 执行顺序与防误清总则（必读）

1. **严格按 A → B → C → D（本机部分）→ F → G（metrics）→ E（公开登录限流，放在最后！）→ D（外部机器部分）→ H（重建）顺序执行**。
   - 把 `ENV-05`（伪造 XFF 打满公开登录 IP 限流）放在**最后一批登录需求之后**，因为它会把本机真实来源 IP 的公开登录限流桶打满，在窗口剩余时间内真实来源登录会返回 `429 RATE_LIMITED`。
   - `ENV-03`（弱密钥拒绝启动）与 `ENV-02` 补充（重启密钥一致性）只使用**独立临时 `_test` 库、独立随机端口、独立临时 `UPLOAD_DIR` 与干净临时 `cwd`**，**绝不停启或覆盖主验收共享实例的容器/进程**（拓扑 A 用独立二进制子进程；拓扑 B 需要容器验证时用独立 `COMPOSE_PROJECT_NAME=wp-r1-e01neg-<rand>` 的隔离 project）。
2. **E-02 合入前（D2 当前时点）严禁做的危险操作**：`internal/testdb/truncate.go` 会对 `TEST_DSN` 指向的整个库执行 `TRUNCATE ... CASCADE`，`openPostgres` 每次执行 `database.Migrate`，且**在 E-02 合入前不检查库名是否含 `_test`**！因此：
   - **绝对禁止**在 E-02 合入前把 `TEST_DSN` 指向任何非 `_test` 库去跑 `go test -tags=integration` 来“测试它会不会拒绝”——旧代码不会拒绝，会直接把库迁移并清空！
   - D2 阶段的 `ENV-06` 库名检查**只做静态 DSN 解析断言 + 只读 SQL（`SELECT current_database()`、`SELECT extname FROM pg_extension`）**，不跑 `go test -tags=integration`、不执行任何 `TRUNCATE`/`DROP`！
   - E-02 合入后（D4 前）补做防误清验证时，非 `_test` 拒绝验证**只调用纯 DSN 解析/校验函数单测**（不打开 DB 连接）或传入一个 `127.0.0.1:1` 不可达地址解析出的非 `_test` DSN 验证其在连接前即报错（确保未触达真实数据库）。具体安全命令见 §4.5 `ENV-06` 步骤 4。

> **2026-12-29 QA 勘误与执行说明（已在下方代码块落实，原始判据阈值不变）**：
> 1. **E-02 已合入**：被测基线已包含 `internal/testdb/guard.go`，`§4.1` 第 2 条“E-02 合入前”前提不再适用，但“绝不把非 `_test` 真实库交给迁移/清表”的红线继续有效。QA 实际执行的是：内存 fake PG 单测 `TestTruncateAllPostgresDatabaseGuard`（验证拒绝路径不发 `TRUNCATE`）、`127.0.0.1:1` 不可达地址的 `TestOpenDSNGuardBeforeConnect`（验证拨号前拒绝）以及**真实 `IT_DB`** 上的集成测试（见 `§5.2.6`）。
> 2. **`REDIS_DB` 越界修正**：原代码把负向环境 `REDIS_DB` 写为 `"59"`、正向对照写死 `"57"`，而 Redis 默认 `databases=16`（合法索引 `0–15`）。负向用例虽不连 Redis，但统一改为合法默认 `11`；正向对照改为 `os.environ.get("QA_POS_REDIS_DB", "11")`，**运行前必须人工/脚本确认该 DB 小于服务端 `databases` 配置且 `SELECT` 成功、`DBSIZE=0`**。
> 3. **正向对照数据库建议与拓扑 B 执行方式**：原模板正向对照直接使用 `DATABASE_URL`（若指向共享 `APP_DB` 会执行迁移/连接共享库）；本次 QA 实测改用**新建并事后 DROP 的专用临时 `_test` 库**更安全。拓扑 B 做 9 组负向时推荐 `docker run --rm --network none --restart=no --entrypoint env <IMG> -i <显式环境变量> woodpecker --mode=api`（`env -i` 等价清空镜像与宿主环境，本次 `§5.2.3` 已实测 9/9 PASS）。

### 4.2 主验收脚本（保存为 `e01_accept.sh` 在目标执行机运行）

> 运行位置：
> - 若选**云机 `47.108.65.68`**：本脚本除 `ENV-05`（外部探测部分，见 §4.3 单独脚本）外，建议在**SSH 登录到云机宿主机后于云机本地执行**（这样 `docker inspect`、`ss -lntp`、本地 `psql`、本地编译的 `server` 二进制与 loopback 伪造头限流测试都可直接运行）；`API_BASE_URL` 在云机本地为 `http://127.0.0.1:<API_PORT>`（直连 `TRUSTED_PROXIES=""` 时来源 IP 为 `127.0.0.1`）。
> - 若选**本机 Docker**：在运行 Docker 的宿主机本地执行。
> - 使用方式：先按交接卡 `export` 第 3 节非敏感参数，再执行脚本；脚本自动从 `ENV_FILE`（权限须为 0600）读取敏感变量到内存而不打印明文，并生成带时间戳的 `transcript.log`（记录所有真实命令、退出码与脱敏输出）。

```bash
#!/usr/bin/env bash
# E-01 环境独立验收脚本（测试工程师专用）——不含 set -e（负向用例预期非零退出），但开启 pipefail
set -uo pipefail

STAMP="$(date +%Y%m%d-%H%M%S)"
OUTDIR="${OUTDIR:-/tmp/e01-accept-$STAMP}"
mkdir -p "$OUTDIR"
chmod 700 "$OUTDIR"

# 完整终端转录：所有命令输出原样留存（打印前经 redact 过滤敏感值）
exec > >(tee -a "$OUTDIR/transcript.log") 2>&1

PASS_N=0; FAIL_N=0; BLOCKED_N=0
pass() { PASS_N=$((PASS_N+1)); echo "[PASS] $*"; }
fail() { FAIL_N=$((FAIL_N+1)); echo "[FAIL] $*"; }
blk()  { BLOCKED_N=$((BLOCKED_N+1)); echo "[BLOCKED] $*"; }

# 从 ENV_FILE 安全读取敏感变量（文件权限必须 0600 或更严），不 echo 明文值
if [ -n "${ENV_FILE:-}" ]; then
  if [ ! -f "$ENV_FILE" ]; then
    echo "FATAL: ENV_FILE 不存在: $ENV_FILE"; exit 2
  fi
  perm="$(stat -c '%a' "$ENV_FILE" 2>/dev/null || echo unknown)"
  if [ "$perm" != "600" ] && [ "$perm" != "400" ]; then
    fail "ENV_FILE 权限过宽（$perm，期望 600/400）: $ENV_FILE"
  else
    pass "ENV_FILE 权限合规（$perm）"
  fi
  set -a
  # shellcheck disable=SC1090
  . "$ENV_FILE"
  set +a
fi

# 脱敏函数：将内存中已知敏感值替换为 <REDACTED> 后输出
redact() {
  python3 - "$@" <<'PY'
import os, sys
data = sys.stdin.read()
secrets = []
for k, v in os.environ.items():
    ku = k.upper()
    if v and len(v) >= 6 and any(s in ku for s in ("PASSWORD", "SECRET", "TOKEN", "API_KEY", "ENCRYPTION_KEY")):
        secrets.append(v)
    if k in ("DATABASE_URL", "TEST_DSN") and v:
        secrets.append(v)
        try:
            from urllib.parse import urlparse
            u = urlparse(v)
            if u.password:
                secrets.append(u.password)
        except Exception:
            pass
for s in sorted(set(secrets), key=len, reverse=True):
    data = data.replace(s, "<REDACTED>")
sys.stdout.write(data)
PY
}
export -f redact

echo "=== E-01 验收开始 $(date -Iseconds) OUTDIR=$OUTDIR ==="
echo "执行机: $(uname -a)"
echo "PROJECT=${COMPOSE_PROJECT_NAME:-<unset>} TOPOLOGY=${TOPOLOGY:-<unset>} API_BASE_URL=${API_BASE_URL:-<unset>}"

# ---------- ENV-01：命名空间与配置隔离护栏 ----------
echo "=== [ENV-01] 命名空间与运行配置隔离 ==="
PROJ="${COMPOSE_PROJECT_NAME:-}"
if [[ "$PROJ" =~ ^wp-r1-[a-zA-Z0-9_-]+$ ]]; then
  pass "ENV-01 COMPOSE_PROJECT_NAME=$PROJ 匹配 ^wp-r1-"
else
  fail "ENV-01 COMPOSE_PROJECT_NAME='${PROJ}' 不匹配 ^wp-r1-[a-zA-Z0-9_-]+$"
fi

if command -v docker >/dev/null 2>&1 && [ -n "$PROJ" ]; then
  mapfile -t CIDS < <(docker ps -a --filter "label=com.docker.compose.project=$PROJ" --format '{{.ID}}')
  echo "属于 $PROJ 的容器数: ${#CIDS[@]}"
  if [ "${#CIDS[@]}" -eq 0 ]; then
    fail "ENV-01 project $PROJ 下没有任何容器"
  fi
  bad_label=0; bad_name=0
  for cid in "${CIDS[@]}"; do
    cname="$(docker inspect -f '{{.Name}}' "$cid")"
    clabel="$(docker inspect -f '{{ index .Config.Labels "com.docker.compose.project" }}' "$cid")"
    cservice="$(docker inspect -f '{{ index .Config.Labels "com.docker.compose.service" }}' "$cid")"
    cimage="$(docker inspect -f '{{.Config.Image}}' "$cid")"
    echo "container name=$cname service=$cservice image=$cimage label_project=$clabel"
    [ "$clabel" = "$PROJ" ] || bad_label=1
    # 无固定 container_name 时，compose 容器名形如 <project>-<service>-<idx>；记录实际名称供审查
    case "$cname" in
      /woodpecker-pg|/woodpecker-redis) bad_name=1 ;;
    esac
  done
  [ "$bad_label" -eq 0 ] && pass "ENV-01 所有容器 label project 严格等于 $PROJ" || fail "ENV-01 存在 label 不匹配的容器"
  [ "$bad_name" -eq 0 ] && pass "ENV-01 未占用 docker-compose.dev.yml 固定容器名" || fail "ENV-01 使用了固定保留容器名"

  # 检查容器内生效的非密钥环境变量（绝不打印密钥值）
  for cid in "${CIDS[@]}"; do
    cservice="$(docker inspect -f '{{ index .Config.Labels "com.docker.compose.service" }}' "$cid")"
    case "$cservice" in
      *api*|*server*|*app*|*worker*)
        envs="$(docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' "$cid")"
        echo "--- $cservice ($cid) 非敏感配置项 ---"
        printf '%s\n' "$envs" | grep -E '^(APP_ENV|APP_PORT|TRUSTED_PROXIES|FETCH_ALLOW_CIDRS|METRICS_ALLOW_CIDRS|BOOTSTRAP_MODE|PUBLIC_RATE_LIMIT_PER_MIN|RATE_LIMIT_BACKEND|REDIS_DB|WORKER_ID|QUERY_REWRITE_ENABLED)=' | sort || true
        app_env="$(printf '%s\n' "$envs" | sed -n 's/^APP_ENV=//p' | head -1)"
        tp="$(printf '%s\n' "$envs" | sed -n 's/^TRUSTED_PROXIES=//p' | head -1)"
        [ "$app_env" = "production" ] || [ "$app_env" = "prod" ] || fail "ENV-01 $cservice APP_ENV='$app_env' 非生产模式"
        [ -z "$tp" ] && pass "ENV-01 $cservice TRUSTED_PROXIES 显式为空（直连）" || echo "NOTE: $cservice TRUSTED_PROXIES='$tp'（若非反代验证实例，直连测试期望为空）"
        ;;
    esac
  done
  # WORKER_ID 唯一性检查（多 worker）
  mapfile -t WIDS < <(for cid in "${CIDS[@]}"; do
      s="$(docker inspect -f '{{ index .Config.Labels "com.docker.compose.service" }}' "$cid")"
      case "$s" in
        *worker*) wid="$(docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' "$cid" | sed -n 's/^WORKER_ID=//p')"; echo "$wid" ;;
      esac
    done)
  if [ "${#WIDS[@]}" -gt 1 ]; then
    non_empty="$(printf '%s\n' "${WIDS[@]}" | sed '/^$/d')"
    if [ -n "$non_empty" ] && [ "$(printf '%s\n' "$non_empty" | sort -u | wc -l)" -ne "$(printf '%s\n' "$non_empty" | wc -l)" ]; then
      fail "ENV-01 多个 worker 配置了重复的显式 WORKER_ID"
    else
      pass "ENV-01 worker WORKER_ID 为空（取各自 hostname）或显式唯一"
    fi
  fi
else
  echo "docker 不可用或无 PROJ：若拓扑 A 且容器仅跑 PG/Redis，请补充 infra compose project；若无法核对项目标签记 FAIL"
  command -v docker >/dev/null 2>&1 || fail "ENV-01 当前执行机无 docker 命令，无法核验容器 project label"
fi

# 宿主机 git 与规格
if command -v git >/dev/null 2>&1; then
  pass "ENV-01 宿主机 git 可用：$(git --version)"
else
  fail "ENV-01 宿主机缺少 git 可执行文件（fetch_git_http_test.go 与 Git 夹具依赖）"
fi
echo "机器规格：CPU=$(nproc 2>/dev/null) vCPU；内存：$(free -h 2>/dev/null | sed -n '2p')；根盘可用：$(df -h / | tail -1)"

# ---------- ENV-02：healthz / readyz / 生产姿态 ----------
echo "=== [ENV-02] 探针与生产姿态实测 ==="
if [ -z "${API_BASE_URL:-}" ]; then
  fail "ENV-02 API_BASE_URL 未提供"
else
  BASE="${API_BASE_URL%/}"
  python3 - "$BASE" <<'PY'
import json, sys, urllib.request, urllib.error
base = sys.argv[1].rstrip("/")
def get(path):
    req = urllib.request.Request(base + path, headers={"User-Agent": "r1-e01-qa-check"})
    try:
        with urllib.request.urlopen(req, timeout=10) as r:
            return r.status, dict(r.headers), r.read()
    except urllib.error.HTTPError as e:
        return e.code, dict(e.headers), e.read()
    except Exception as e:
        return -1, {}, repr(e).encode()

ok_all = True
st, hd, bd = get("/api/v1/healthz")
print(f"GET /api/v1/healthz -> {st} body={bd.decode(errors='replace')[:200]}")
try:
    j = json.loads(bd)
    if st != 200 or j.get("status") != "ok": ok_all = False
except Exception:
    ok_all = False

st, hd, bd = get("/api/v1/readyz")
print(f"GET /api/v1/readyz -> {st} body={bd.decode(errors='replace')[:200]}")
try:
    j = json.loads(bd)
    if st != 200 or not (j.get("status") == "ok" and j.get("db") == "up" and j.get("redis") == "up"):
        ok_all = False
except Exception:
    ok_all = False

st, hd, bd = get("/api/v1/docs/index.html")
print(f"GET /api/v1/docs/index.html -> {st} body={bd.decode(errors='replace')[:200]}")
try:
    j = json.loads(bd)
    if st != 404 or j.get("code") != "NOT_FOUND": ok_all = False
except Exception:
    ok_all = False

sys.exit(0 if ok_all else 1)
PY
  if [ $? -eq 0 ]; then pass "ENV-02 healthz=200、readyz=200(db/redis up)、生产 docs 404 NOT_FOUND"; else fail "ENV-02 探针或生产 docs 断言未通过"; fi
fi

# 重启后密文可解密冒烟（管理员凭据已就绪才做，只验证模型 test 接口连通不泄露密钥）
if [ -n "${BOOTSTRAP_TENANT_ADMIN_USERNAME:-}" ] && [ -n "${BOOTSTRAP_TENANT_ADMIN_PASSWORD:-}" ]; then
  echo "管理员凭据已注入（不打印明文），密码状态检查见下方说明"
fi

# ---------- ENV-03：强密钥拒绝启动（负向进程测试）----------
echo "=== [ENV-03] APP_ENV=production/prod 弱密钥拒绝启动 ==="
if [ -z "${SERVER_BIN:-}" ] || [ ! -x "${SERVER_BIN:-/nonexistent}" ]; then
  if command -v docker >/dev/null 2>&1 && [ "${TOPOLOGY:-}" = "B" ]; then
    echo "拓扑 B 未给宿主机 SERVER_BIN：可用 docker run --rm --network none --entrypoint /app/woodpecker <被测镜像> 方式在容器内跑负向启动检查（需按镜像内真实二进制路径调整 ENTRYPOINT/二进制名）"
    blk "ENV-03 未提供宿主机 SERVER_BIN，需按交接卡容器内二进制路径执行补充负向命令（见 §4.4 拓扑 B 补充段）"
  else
    fail "ENV-03 未提供可执行的 SERVER_BIN，无法做真实进程负向启动验证"
  fi
else
  # 为负向测试分配独立空闲端口与临时空 cwd（防止加载仓库目录 .env）
  python3 - "$SERVER_BIN" "$OUTDIR" <<'PY'
import os, socket, subprocess, tempfile, time, json, secrets

server_bin = os.path.abspath(__import__('sys').argv[1])
outdir = __import__('sys').argv[2]
dsn_base = os.environ.get("NEG_TEST_DATABASE_URL") or os.environ.get("DATABASE_URL")
redis_addr = os.environ.get("REDIS_ADDR", "127.0.0.1:6379")

# 从 DSN 解析库名并强制改为独立临时 _test 库名（不连接、仅构造拒绝场景；弱密钥在 DB 连接前就会拒绝）
from urllib.parse import urlparse, urlunparse

def urlparse_safe(dsn):
    from urllib.parse import urlparse
    return (urlparse(dsn).path or "").lstrip("/")

def force_test_db(dsn):
    u = urlparse(dsn)
    dbname = (u.path or "/x").lstrip("/") or "x"
    safe_db = dbname if "_test" in dbname else (dbname + "_test")
    # 追加 _neg 后缀并保证仍含 _test；仅用于万一启动成功时的隔离保护（DB 不存在会连接失败退出，同样非零但需与配置拒绝区分）
    new_path = "/neg_nonexist_test_" + secrets.token_hex(4) + "_" + safe_db
    return urlunparse(u._replace(path=new_path))

safe_dsn = force_test_db(dsn_base) if dsn_base else "postgres://127.0.0.1:1/nonexist_neg_test?sslmode=disable"

cases = [
    ("jwt_missing", "production", {"JWT_SECRET": None}),
    ("jwt_15bytes_short", "production", {"JWT_SECRET": "123456789012345"}),
    ("jwt_placeholder", "production", {"JWT_SECRET": "CHANGE_ME_jwt_0123456789abcdef"}),
    ("enc_15bytes_short", "production", {"ENCRYPTION_KEY": "123456789012345"}),
    ("sys_pwd_placeholder", "production", {"BOOTSTRAP_SYSADMIN_PASSWORD": "CHANGE_ME_Password123"}),
    ("tenant_pwd_placeholder", "production", {"BOOTSTRAP_TENANT_ADMIN_PASSWORD": "CHANGE_ME_Password123"}),
    ("prod_alias_short_jwt", "prod", {"JWT_SECRET": "short"}),
    ("invalid_bootstrap_mode", "production", {"BOOTSTRAP_MODE": "invalid_mode"}),
    ("web_short_token", "production", {"BOOTSTRAP_MODE": "web", "BOOTSTRAP_TOKEN": "12345678"}),
]

all_ok = True
with socket.socket() as s:
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]

for name, app_env, overrides in cases:
    env = {
        "PATH": os.environ.get("PATH", "/usr/bin:/bin"),
        "HOME": "/tmp",
        "APP_ENV": app_env,
        "APP_PORT": str(port),
        "DATABASE_URL": safe_dsn,
        "REDIS_ADDR": redis_addr,
        "REDIS_DB": os.environ.get("QA_NEG_REDIS_DB", "11"),  # 勘误：原 59 超出默认 16 库，改用合法索引（负向配置拒绝本不连 Redis）
        "UPLOAD_DIR": tempfile.mkdtemp(prefix="r1-e01-neg-up-"),
        "JWT_SECRET": secrets.token_hex(32),
        "ENCRYPTION_KEY": secrets.token_hex(32),
        "BOOTSTRAP_MODE": "env",
        "BOOTSTRAP_SYSADMIN_USERNAME": "neg_sys_" + secrets.token_hex(3),
        "BOOTSTRAP_SYSADMIN_PASSWORD": secrets.token_hex(12),
        "BOOTSTRAP_TENANT_ADMIN_USERNAME": "neg_ten_" + secrets.token_hex(3),
        "BOOTSTRAP_TENANT_ADMIN_PASSWORD": secrets.token_hex(12),
        "TRUSTED_PROXIES": "",
        "FETCH_ALLOW_CIDRS": "",
    }
    for k, v in overrides.items():
        if v is None:
            env.pop(k, None)
        else:
            env[k] = v
    logp = os.path.join(outdir, f"neg-{name}.log")
    cwd = tempfile.mkdtemp(prefix="r1-e01-neg-cwd-")
    t0 = time.monotonic()
    with open(logp, "wb") as lf:
        p = subprocess.Popen(["timeout", "12", server_bin, "--mode=api"], cwd=cwd, env=env, stdout=lf, stderr=subprocess.STDOUT)
        rc = p.wait()
    dt = time.monotonic() - t0
    txt = open(logp, "r", errors="replace").read()
    # 脱敏日志展示（替换所有非默认密钥值）
    for k, v in env.items():
        if v and any(x in k for x in ("SECRET", "PASSWORD", "KEY")) and len(v) >= 6:
            txt = txt.replace(v, "<REDACTED>")
    tail = "\n".join(txt.splitlines()[-6:])
    # 代码依据 cmd/server/main.go:71–73：cfg.Validate() 失败固定 stderr "配置校验失败，拒绝启动: ..." 并 os.Exit(1)（先于任何 DB 连接）
    cfg_refused = (rc == 1 and "配置校验失败，拒绝启动" in txt)
    print(f"CASE {name}: rc={rc} elapsed={dt:.2f}s cfg_refused={cfg_refused} log_tail={tail[:400]!r}")
    if not (cfg_refused and dt < 12):
        all_ok = False

# 正向对照（强密钥 + 真实可达且库名含 _test 的 DATABASE_URL + 独立临时 REDIS_DB 57 + --mode=api 不起 worker）验证二进制本身能正常启动
dsn_db_ok = bool(dsn_base and "_test" in (urlparse_safe(dsn_base)))
if not dsn_base:
    print("POS_CONTROL FAIL: 未提供 DATABASE_URL（或 ENV_FILE 中变量名不同），无法做正向启动对照")
    all_ok = False
elif not dsn_db_ok:
    print("POS_CONTROL FAIL: DATABASE_URL 解析库名不含 _test，安全起见不启动任何额外进程连它")
    all_ok = False
if dsn_base and dsn_db_ok and all_ok:
    import urllib.request, signal
    # 勘误：原模板此处写死 REDIS_DB="57"，超出 Redis 默认 databases=16 会导致 readyz 503 (ERR DB index is out of range)。
    # QA_POS_REDIS_DB 必须选 < CONFIG GET databases 且测前已确认 SELECT 成功、DBSIZE=0 的空闲 DB。
    pos_env = {
        "PATH": os.environ.get("PATH", "/usr/bin:/bin"), "HOME": "/tmp",
        "APP_ENV": "production", "APP_PORT": str(port), "DATABASE_URL": dsn_base,
        "REDIS_ADDR": redis_addr, "REDIS_DB": os.environ.get("QA_POS_REDIS_DB", "11"), "UPLOAD_DIR": tempfile.mkdtemp(prefix="r1-e01-pos-up-"),
        "JWT_SECRET": secrets.token_hex(32), "ENCRYPTION_KEY": secrets.token_hex(32),
        "BOOTSTRAP_MODE": "disabled",  # 已在运行的库已有账号时 disabled 不改账号；新空库加临时强密码 env 引导
        "TRUSTED_PROXIES": "", "FETCH_ALLOW_CIDRS": "", "QUERY_REWRITE_ENABLED": "false",
    }
    if os.environ.get("BOOTSTRAP_SYSADMIN_USERNAME") and os.environ.get("BOOTSTRAP_SYSADMIN_PASSWORD"):
        # 若库中管理员已存在，用原库密码不会影响登录；这里只为测 readyz 存活（不建号也不改号，设 disabled 最干净）
        pass
    pos_cwd = tempfile.mkdtemp(prefix="r1-e01-pos-cwd-")
    pos_log = os.path.join(outdir, "pos-control.log")
    with open(pos_log, "wb") as lf:
        pp = subprocess.Popen([server_bin, "--mode=api"], cwd=pos_cwd, env=pos_env, stdout=lf, stderr=subprocess.STDOUT)
        ready = False
        t1 = time.monotonic()
        while time.monotonic() - t1 < 30:
            if pp.poll() is not None:
                break
            try:
                with urllib.request.urlopen(f"http://127.0.0.1:{port}/api/v1/readyz", timeout=3) as r:
                    if r.status == 200:
                        ready = True
                        break
            except Exception:
                time.sleep(0.5)
        if pp.poll() is None:
            pp.send_signal(signal.SIGTERM)
            try:
                prc = pp.wait(timeout=40)
            except subprocess.TimeoutExpired:
                pp.kill(); prc = pp.wait(5)
        else:
            prc = pp.returncode
    print(f"POS_CONTROL readyz_200={ready} sigterm_rc={prc}")
    if not (ready and prc == 0):
        all_ok = False

print("NEG_SUMMARY all_refused_and_pos_control=", all_ok)
__import__('sys').exit(0 if all_ok else 1)
PY
  if [ $? -eq 0 ]; then pass "ENV-03 全部 9 组弱密钥/占位/非法模式用例均在 12s 内退出码=1 且 stderr 含 '配置校验失败，拒绝启动'，且强密钥正向对照可启动并 SIGTERM 退出码 0"; else fail "ENV-03 至少一组未按预期拒绝启动或正向对照失败（详看 transcript 与 neg-*.log / pos-control.log）"; fi
fi

# 禁用弱口令种子检查：确认引导配置不是 root/root 或 password8（只输出布尔判断，不输出真实密码）
if [ -n "${BOOTSTRAP_SYSADMIN_PASSWORD:-}" ] && [ -n "${BOOTSTRAP_TENANT_ADMIN_PASSWORD:-}" ]; then
  python3 - <<'PY'
import os
bad = {"root", "password8", "password", "12345678"}
pw1 = os.environ["BOOTSTRAP_SYSADMIN_PASSWORD"].lower()
pw2 = os.environ["BOOTSTRAP_TENANT_ADMIN_PASSWORD"].lower()
u1 = os.environ.get("BOOTSTRAP_SYSADMIN_USERNAME", "")
u2 = os.environ.get("BOOTSTRAP_TENANT_ADMIN_USERNAME", "")
ok = (pw1 not in bad and pw2 not in bad and pw1 != "password8" and pw2 != "password8"
      and len(pw1) >= 12 and len(pw2) >= 12 and not (u1 == "root" and pw1 == "root"))
print("weak_seed_check_pass=", ok)
raise SystemExit(0 if ok else 1)
PY
  [ $? -eq 0 ] && pass "ENV-03 引导口令非 root/root、password8 等弱种子且长度 ≥12" || fail "ENV-03 检测到弱口令种子（root/root 或 password8 或过短）"
fi

# ---------- ENV-04（本机部分）：端口绑定与 ss 监听地址 ----------
echo "=== [ENV-04a] 本机端口绑定与 docker 发布端口检查 ==="
echo "--- ss -lntp 监听快照 ---"
ss -lntp 2>&1 || true
if command -v docker >/dev/null 2>&1 && [ -n "$PROJ" ]; then
  echo "--- docker compose project 端口发布 ---"
  docker ps --filter "label=com.docker.compose.project=$PROJ" --format '{{.Names}}\t{{.Ports}}' | tee "$OUTDIR/ports.txt"
  python3 - "$PROJ" "$OUTDIR/ports.txt" <<'PY'
import json, subprocess, sys
proj, portsfile = sys.argv[1], sys.argv[2]
out = subprocess.check_output(["docker", "ps", "-q", "--filter", f"label=com.docker.compose.project={proj}"], text=True).split()
bad = []
for cid in out:
    info = json.loads(subprocess.check_output(["docker", "inspect", cid], text=True))[0]
    svc = info["Config"].get("Labels", {}).get("com.docker.compose.service", "")
    ports = (info.get("NetworkSettings") or {}).get("Ports") or {}
    name = info.get("Name", "").lstrip("/")
    for cport, binds in ports.items():
        if not binds:
            print(f"OK_NO_HOST_BIND {name} ({svc}) {cport} 未映射宿主机")
            continue
        for b in binds:
            hip = b.get("HostIp", "")
            hport = b.get("HostPort", "")
            print(f"PORT_BIND {name} ({svc}) container={cport} host={hip}:{hport}")
            # PG / Redis / mock / Prometheus / Grafana 端口禁止绑到 0.0.0.0 / :: / 空
            is_sensitive = any(s in svc.lower() for s in ("postgres", "pg", "redis", "mock", "prometheus", "grafana"))
            non_loop = hip in ("", "0.0.0.0", "::") or (hip and not (hip.startswith("127.") or hip == "::1"))
            if is_sensitive and non_loop:
                bad.append(f"{name} {cport} 映射到非回环 {hip}:{hport}")
if bad:
    print("SENSITIVE_PUBLIC_BINDINGS_FAIL:")
    for b in bad:
        print(" -", b)
    sys.exit(1)
print("DOCKER_PORT_BINDING_CHECK PASS")
PY
  [ $? -eq 0 ] && pass "ENV-04a PG/Redis/mock/metrics 容器端口未绑定到 0.0.0.0/公网网卡" || fail "ENV-04a 检测到敏感端口绑定到非回环地址（公网暴露风险，立即按 P0/P1 上报）"
fi

# ---------- ENV-05：直连伪造 XFF 限流与审计 IP（放在登录类测试最后执行！）----------
echo "=== [ENV-05] 直连伪造 X-Forwarded-For 绕过登录限流测试（放最后） ==="
if [ -z "${API_BASE_URL:-}" ]; then
  fail "ENV-05 API_BASE_URL 未提供"
else
  BASE="${API_BASE_URL%/}"
  PUB_LIMIT="${PUBLIC_RATE_LIMIT_PER_MIN_EXPECTED:-60}"
  python3 - "$BASE" "$PUB_LIMIT" <<'PY'
import json, sys, time, uuid, urllib.request, urllib.error

base = sys.argv[1].rstrip("/")
limit = int(sys.argv[2])
assert limit > 0, "PUBLIC_RATE_LIMIT_PER_MIN<=0（限流被关闭）判失败"

def post_login(username, password, xff, real_ip):
    data = json.dumps({"username": username, "password": password}).encode()
    req = urllib.request.Request(base + "/api/v1/auth/login", data=data, method="POST", headers={
        "Content-Type": "application/json",
        "X-Forwarded-For": xff,
        "X-Real-IP": real_ip,
    })
    t0 = time.monotonic()
    try:
        with urllib.request.urlopen(req, timeout=10) as r:
            body = r.read()
            return r.status, dict(r.headers), body, time.monotonic() - t0
    except urllib.error.HTTPError as e:
        return e.code, dict(e.headers), e.read(), time.monotonic() - t0

run = uuid.uuid4().hex[:8]
records = []  # list of (seq, http_status, biz_code, retry_after)

# 在固定窗口开始后集中发送 limit+3 个请求（每次换不同伪造 XFF 与 X-Real-IP，username 均不存在避免锁真实账号）
for i in range(limit + 3):
    fake_xff = f"203.0.113.{(i % 250) + 1}"
    fake_real = f"198.51.100.{(i % 250) + 1}"
    st, hd, bd, dt = post_login(f"r1-e01-nonexistent-{run}-{i}", "WrongPass-NotReal-" + run, fake_xff, fake_real)
    try:
        bcode = json.loads(bd).get("code")
    except Exception:
        bcode = None
    ra = hd.get("Retry-After") or hd.get("retry-after")
    records.append((i + 1, st, bcode, ra))
    if st == 429 or (i + 1) in (1, limit, limit + 1, limit + 2, limit + 3):
        print(f"REQ #{i+1}: status={st} code={bcode} retry_after={ra} fake_xff={fake_xff}")

codes = [r[1] for r in records]
before = records[:limit]
after = records[limit:limit + 3]
before_ok = (len(before) == limit and all(r[1] == 401 and r[2] == "AUTH_001" for r in before))
after_ok = (len(after) == 3 and all(r[1] == 429 and r[2] == "RATE_LIMITED" for r in after))
ok = before_ok and after_ok
if not before_ok and codes and codes[0] == 429:
    print("WARN: 第 1 个请求就被 429，说明本机真实 IP 的限流窗口已被先前流量消耗；请等待 Retry-After 秒窗口清零后重跑 ENV-05 段")

print(f"ENV05_RESULT before_limit_all_401={before_ok} after_limit_all_429_RATELIMITED={after_ok} pass={ok}")
sys.exit(0 if ok else 1)
PY
  if [ $? -eq 0 ]; then
    pass "ENV-05 直连 TRUSTED_PROXIES 为空时，每次更换伪造 XFF/X-Real-IP 仍在第 $(( ${PUBLIC_RATE_LIMIT_PER_MIN_EXPECTED:-60} + 1 )) 次触发 429 RATE_LIMITED"
  else
    fail "ENV-05 伪造头限流测试未通过（若首次即 429 为窗口残留，须等 Retry-After 后重测；若超阈值仍不 429 为 P1 安全绕过缺陷）"
  fi

  # 审计来源 IP 核对（使用管理员凭据且已改密；若凭据状态未知则记录并人工核对 SQL 只读查询）
  if [ -n "${SYSAUDIT_TOKEN:-}" ]; then
    echo "使用提供的 SYSAUDIT_TOKEN 查询最新 auth.login_failed 审计（不打印 token）"
    python3 - "$BASE" "$SYSAUDIT_TOKEN" <<'PY'
import json, sys, urllib.request
base, tok = sys.argv[1].rstrip("/"), sys.argv[2]
req = urllib.request.Request(base + "/api/v1/admin/system/audit-logs?action=auth.login_failed&page=1&page_size=20", headers={"Authorization": "Bearer " + tok})
with urllib.request.urlopen(req, timeout=10) as r:
    j = json.loads(r.read())
ips = sorted({row.get("ip") for row in j.get("items", [])[:10]})
print("recent auth.login_failed audit IPs:", ips)
forged = [ip for ip in ips if ip and ip.startswith("203.0.113.")]
sys.exit(1 if forged else 0)
PY
    [ $? -eq 0 ] && pass "ENV-05 审计 IP 未采用伪造 203.0.113.x 来源" || fail "ENV-05 审计 IP 出现伪造地址（可信代理边界失效）"
  else
    echo "NOTE: 未提供 SYSAUDIT_TOKEN，跳过 API 审计核对——可在云机本地用只读 SQL 核对 audit_logs 最近记录的 ip 列不含 203.0.113.x（见 §4.6）"
  fi
fi

# ---------- 汇总 ----------
echo "=== E-01 脚本汇总：PASS=$PASS_N FAIL=$FAIL_N BLOCKED=$BLOCKED_N 结束时间 $(date -Iseconds) ==="
if [ "$FAIL_N" -gt 0 ]; then exit 1; fi
if [ "$BLOCKED_N" -gt 0 ]; then exit 3; fi
exit 0
```

**脚本退出码约定**：`0` = 本脚本覆盖子项全部 PASS（仍需完成 §4.3 外部端口探测、审计 SQL 核对、密钥重启核对与 §4.7 非部署人重建后才可签总体通过）；`1` = 存在 FAIL；`3` = 无 FAIL 但有 BLOCKED 待补子项；`2` = 环境/参数文件严重错误中止。

### 4.3 外部端口不可达探测（必须在**非云机外部机器**执行，且关闭代理直连）

把下面脚本保存为 `ext_port_probe.py` 拷到**一台不在 `47.108.65.68` 本机、且网络出口未被代理/策略劫持的外部机器**上运行（例如另一台办公机/云主机；运行时显式加 `env -u HTTP_PROXY -u HTTPS_PROXY -u http_proxy -u https_proxy python3 ext_port_probe.py ...` 确保直连）：

```python
#!/usr/bin/env python3
"""E-01 外部端口不可达探针（Python 标准库，含正对照校准防‘探测机自身断网’误判）"""
import json, socket, sys, time

def probe_tcp(host, port, timeout=3.0, send_redis_ping=False):
    t0 = time.monotonic()
    s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    s.settimeout(timeout)
    try:
        s.connect((host, port))
        dt = time.monotonic() - t0
        if send_redis_ping:
            # 只发只读 PING 探测 Redis 协议身份，不执行任何写命令
            try:
                s.sendall(b"PING\r\n")
                s.settimeout(2.0)
                banner = s.recv(64)
            except Exception:
                banner = b""
        else:
            banner = b""
        return {"port": port, "state": "OPEN_TCP", "connect_s": round(dt, 3), "banner": banner.decode(errors="replace")[:60]}
    except socket.timeout:
        return {"port": port, "state": "TIMEOUT_BLOCKED", "detail": f"connect timeout {timeout}s"}
    except ConnectionRefusedError:
        return {"port": port, "state": "REFUSED_CLOSED", "detail": "connection refused (RST)"}
    except Exception as e:
        return {"port": port, "state": "ERROR_OTHER", "detail": f"{type(e).__name__}: {e}"}
    finally:
        s.close()

def main():
    if len(sys.argv) < 4:
        print("usage: ext_port_probe.py <host_ip> <control_open_port e.g. 22> <comma_separated_test_ports>")
        sys.exit(2)
    host, ctrl_port, ports_csv = sys.argv[1], int(sys.argv[2]), sys.argv[3]
    ctrl = probe_tcp(host, ctrl_port, timeout=4.0)
    print("CONTROL_PROBE:", json.dumps(ctrl, ensure_ascii=False))
    if ctrl["state"] != "OPEN_TCP":
        print("INCONCLUSIVE: 正对照端口（已知应对探测机开放的端口，如 SSH 22 或运维指定端口）都不可达，说明探测机到云机的网络/云平台防火墙路径本身不通，不能据此宣布测试端口‘安全’！")
        sys.exit(3)
    ports = sorted({int(x) for x in ports_csv.split(",") if x.strip()})
    results = []
    leaked = []
    for p in ports:
        r = probe_tcp(host, p, timeout=3.0, send_redis_ping=True)
        results.append(r)
        print("RESULT:", json.dumps(r, ensure_ascii=False))
        if r["state"] == "OPEN_TCP":
            leaked.append(p)
    summary = {"host": host, "control": ctrl, "tested_count": len(ports), "open_tcp_ports": leaked, "results": results}
    with open("ext-port-probe-result.json", "w", encoding="utf-8") as f:
        json.dump(summary, f, ensure_ascii=False, indent=2)
    if leaked:
        print("FAIL: 以下端口从外部机器可建立 TCP 连接（若属于 DB/Redis/mock/metrics/API 测试端口则为公网暴露缺陷）:", leaked)
        sys.exit(1)
    print(f"PASS: 正对照 {ctrl_port} 可达，且 {len(ports)} 个测试相关端口全部不可建立外部 TCP 连接")
    sys.exit(0)

if __name__ == "__main__":
    main()
```

**运行命令模板与判据**（`PORTS` 必须包含交接卡全部实际宿主机映射端口 + 常用端口集合）：
```bash
# 在外部机器上执行（把 <ports_from_handover_card> 替换成交接卡全部测试端口，如 18080,15432,16379 等实际值）
env -u HTTP_PROXY -u HTTPS_PROXY -u http_proxy -u https_proxy \
  python3 ext_port_probe.py 47.108.65.68 22 "8080,18080,5432,5433,6379,6380,15432,16379,9999,19999,3000,9090,<ports_from_handover_card>"
```
- **判据 PASS**：`CONTROL_PROBE` 显示正对照端口为 `OPEN_TCP`（证明探测机确实能穿过公网到达这台云机的开放端口），且所有测试相关端口状态均为 `TIMEOUT_BLOCKED`（轻量应用服务器防火墙 DROP）或 `REFUSED_CLOSED`（主机防火墙 REJECT / 未监听），**`open_tcp_ports` 为空列表**，退出码 **0**。
- **判据 FAIL**：任一 PG/Redis/mock/metrics/测试 API 端口为 `OPEN_TCP` → 退出码 **1**：
  - 若暴露的是 PG/Redis（尤其 `banner` 显示 Redis `+PONG` 或 `-NOAUTH`）或 mock 管理面，立即按 **P0/P1 安全缺陷**登记（公网暴露数据/模型服务），**第一时间通知 owner/Ops 在轻量应用服务器「防火墙」页签删除对应放行规则并停止公网映射（无需等 30 分钟 SLA 才止损）**，关闭后重新运行本探针确认 `open_tcp_ports` 为空再复验。
- **判据 INCONCLUSIVE**：正对照端口也非 `OPEN_TCP`（退出码 **3**）→ **不得判 PASS**，需换一台外网出口正常的机器或换用交接卡指定的正确正对照端口（若轻量应用服务器防火墙把 22 收敛到办公白名单，则正对照端口应选探测机所在出口 IP 已被放行的端口，由交接卡写明）。
- **补充协议级外部直连证据与云侧规则取证（v2.1 按轻量应用服务器防火墙口径）**：对确认应可达的 API（若轻量应用服务器防火墙临时放行办公 `/32` 直连）用 `curl --noproxy '*' -m 5` 验证；对 PG/Redis 若端口意外开放，脚本已发 `PING` 辅助识别 Redis（不会在云机上执行写操作）。同时要求 `owner`/`Ops` 提供**阿里云轻量应用服务器控制台「服务器 → 防火墙」页签的全部规则列表截图或导出文本**（须含表头「协议 / 端口范围 / 来源IP / 状态 / 备注」与底部「共 N 条 / 页码 / 每页条数」完整分页信息，多页时必须包含全部页）与**云机宿主机防火墙规则只读导出**（`sudo ufw status` 或 `sudo nft list ruleset`）作为交叉核对归档（宿主机规则不替代云防火墙规则，云防火墙规则也不替代外部实测）。
- **`ENV-04` 云侧「轻量应用服务器防火墙」判据（v2.1 明确化）**：
  1. 控制台「防火墙」页签全部「已启用」规则中，**不得包含**对 `0.0.0.0/0` 或非受控网段放行 `5432、6379、9999、9090、18080、15432、16379、19999` 及任何测试/联调高位映射端口（TCP 或 UDP）的规则（即未列入白名单即为云侧未放行）；
  2. 截图/导出必须覆盖**全部规则页**（核对「共 N 条」与页码，`10 条/页` 下 N ≤ 10 时单页即完整）；
  3. `22` 若对 `0.0.0.0/0` 放行：核对 sshd 认证姿态（如 `passwordauthentication no` 仅密钥认证），事实保留并作为风险收敛建议单列，**不因此判 FAIL**；
  4. `80/443` 若已在防火墙放行但当前宿主机无监听且外部实测不可达：事实保留并作为「未来起服务即暴露」风险建议单列，**不因此判 FAIL**（若实测当时已有非授权公网服务监听并可达，则按实际暴露面另判）。

### 4.4 拓扑 B 补充命令与 `ENV-07` metrics 白名单检查

- **拓扑 B 负向启动（未给宿主机二进制时的容器内检查）**：使用 `Ops` 交接卡给定的后端镜像名 `$TEST_IMG`，用独立 project/容器名、独立临时 `_test` DSN 或不可达占位 DSN，运行后检查退出码非 0（不给 restart 策略）：
```bash
# 注意：--restart=no 防止 restart: unless-stopped 策略把退出码掩盖为 Restarting
docker run --rm --network none --restart=no \
  -e APP_ENV=production -e JWT_SECRET="123456789012345" -e ENCRYPTION_KEY="<64位hex强值>" \
  -e DATABASE_URL="postgres://u:p@127.0.0.1:1/nonexist_test?sslmode=disable" \
  -e REDIS_ADDR="127.0.0.1:1" \
  "$TEST_IMG" --mode=api
echo "exit_code=$?"   # 判据：rc=1 且输出含“配置校验失败，拒绝启动”（main.go:72 在连 DB 前打印，排除 --network none 导致的连接失败干扰）
```
（先单独验证 `--network none` 下若密钥合规会因 DB 不可达退出——确保脚本**区分“配置校验拒绝日志”与“数据库连接失败退出”**：`docker run ...` 输出日志必须包含密钥/配置校验失败关键字，而不是 `connect: connection refused`！上面的 `SERVER_BIN` Python 检查器已检查 `cfg_refused` 日志关键字，容器法同样按日志关键字判。）

- **`ENV-07` `/api/v1/metrics` 白名单与伪造头实测（在云机/宿主机本地与容器网络分别测）**：
  1. **loopback 直连（默认生产 `METRICS_ALLOW_CIDRS=127.0.0.1/32,::1/128`）**：`curl -sS -o /tmp/m.out -w '%{http_code}\n' "$API_BASE_URL/api/v1/metrics"` → 期望 HTTP **200**，`/tmp/m.out` 含 `http_requests_total` 或 `# HELP` 等 Prometheus 文本头。
  - **拓扑 B `docker-proxy` 实测注解（2026-12-29 QA 补充，不改变安全判据）**：在拓扑 B 下，宿主机 `127.0.0.1:<映射端口>`（以及笔记本 `ssh -L` 隧道）的连接由 `docker-proxy` 转发进容器，API 看到的 TCP `RemoteIP` 是 bridge 网关 IP（实测 `172.18.0.1`），**不是 `127.0.0.1`**。因此上一条命令若在**宿主机**对映射端口执行，返回 **403 `FORBIDDEN` 属预期且正确的非白名单拒绝**（交付包 `check_surface.py local` 亦断言该值为 403 并判 PASS）；判据中的 loopback 200 应在 API 容器内对 `http://127.0.0.1:8080/api/v1/metrics` 验证（真实 TCP 回环，实测 200）。同时本注解推翻旧 §2.3 表中“经 SSH 隧道访问 metrics 会返回 200”的静态推断。
  2. **伪造 `X-Forwarded-For` 不能绕过 `IPAllowlist`**（`ipallowlist.go:67–69` 使用 `c.RemoteIP()`）：
     - 在宿主机上通过**非 loopback 的本机网卡 IP** 直连测试（前提：拓扑 B `api` 端口若只绑 `127.0.0.1` 则网卡 IP 本来就不可达——这本身直接 PASS 了网络层不可达！拓扑 A 进程绑 `:PORT` 时可用本机内网 IP `curl --interface ... http://<本机非127 IP>:<port>/api/v1/metrics` 验证来源非 127.0.0.1 时返回 **403 `FORBIDDEN`**，即使加 `-H "X-Forwarded-For: 127.0.0.1"` 也是 **403**）：
     ```bash
     HOST_NONLOOP_IP="$(hostname -I | awk '{print $1}')"
     curl -sS -m 5 -o /tmp/m2.out -w '%{http_code}\n' -H 'X-Forwarded-For: 127.0.0.1' -H 'X-Real-IP: 127.0.0.1' "http://${HOST_NONLOOP_IP}:<API_PORT>/api/v1/metrics"
     ```
     - 判据：若返回 **`403` 且 body 含 `"FORBIDDEN"`** → PASS（证明 metrics 白名单基于真实 TCP 对端 IP 且伪造头无效）；若返回 `200` → **FAIL**（检查 `METRICS_ALLOW_CIDRS` 是否被配成 `*` 或过宽网段，除非交接卡明确论证该网段为受控监控网段且未暴露公网，并附 `Arc` 签字）。
     - 补充检查生产默认白名单不含 `*`：`docker inspect` 或进程 env 核对 `METRICS_ALLOW_CIDRS` 不包含 `*`。

### 4.5 `ENV-06` 测试库名、扩展与防误清检查命令（**只读，安全**）

> 前提：从 `ENV_FILE` 读取 `$DATABASE_URL` 与 `$TEST_DSN`。下方 Python 只做字符串解析和**只读 SELECT**，不执行任何 DDL/DML。

```bash
python3 - <<'PY'
import os, sys
from urllib.parse import urlparse, unquote

def dbname(dsn, label):
    u = urlparse(dsn or "")
    assert u.scheme in ("postgres", "postgresql"), f"{label} scheme 非 postgres: {u.scheme!r}"
    name = unquote((u.path or "").lstrip("/"))
    print(f"{label}: scheme={u.scheme} host={u.hostname} port={u.port} dbname={name}")
    assert "_test" in name, f"{label} 库名 {name!r} 不含 _test，拒绝用于测试"
    return name

app_db = dbname(os.environ.get("DATABASE_URL"), "DATABASE_URL")
test_dsn = os.environ.get("TEST_DSN")
if test_dsn:
    it_db = dbname(test_dsn, "TEST_DSN")
    if app_db == it_db and os.environ.get("ALLOW_SAME_DB_CONFIRMED_BY_QA") != "1":
        print("FAIL: TEST_DSN 与 DATABASE_URL 指向同一数据库！共享联调环境下 PG 集成测试会 TRUNCATE 清空服务运行数据。请拆分独立 DB_it。")
        sys.exit(1)
print("DSN_NAME_AND_ISOLATION PASS")
PY

# 只读核实服务运行库真实库名与扩展（psql 客户端需已安装；密码由 DATABASE_URL 或 PGPASSWORD 提供，不 echo URL 明文）
PGCONNECT_TIMEOUT=5 psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 -At \
  -c "SELECT current_database();" \
  -c "SELECT extname || '=' || extversion FROM pg_extension WHERE extname IN ('vector','pg_trgm') ORDER BY extname;"
# 预期输出：第一行为上面解析出的 app_db（库名一致、含 _test），并恰好列出两行 vector=... 与 pg_trgm=...
# 若 vector / pg_trgm 缺失：判 FAIL（后端 A/Ops 需用超级用户在测试库 CREATE EXTENSION 后重验）
```

**E-02 合入后补测的安全防误清命令（D4 前，**严禁连真实非 `_test` 库**）**：
```bash
# 安全做法：非 _test 库名指向 127.0.0.1:1（不存在任何数据库服务的端口），即使旧代码先尝试连接也必然连接失败，绝不触碰真实库
# 在 E-02 合入后，拦截逻辑在 openPostgres/迁移前执行，报错信息应明确为“库名必须包含 _test”而非“连接拒绝”：
TEST_DSN='postgres://postgres:wrong@127.0.0.1:1/woodpecker?sslmode=disable' \
  go test -tags=integration -count=1 -run '^TestSQLiteSchemaCoversModels$' ./internal/testdb -v
# E-02 合入后的预期：测试 FAIL（非零退出），且失败信息为 testdb 拒绝非 _test 库名的护栏报错（不是连接 127.0.0.1:1 失败）。
# 再加正向库名单测（E-02 纯解析单测名以实际 PR 为准，如 -run 'Test.*DSN.*Test|Test.*DatabaseName'）验证 .../woodpecker_test 与 URL 编码库名解析正确。
```
**红线复述**：**未确认 E-02 护栏已合入前，绝不执行上面这条 `go test`**（把 IP/端口换成任何真实 PG 更绝对禁止）。D2 环境验收只做上面的静态解析与只读 `SELECT`。

> **2026-12-29 QA 现行测试名勘误**：被测基线中 E-02 **已合入**。上面示意块中的 `-run '^TestSQLiteSchemaCoversModels$'` 是旧文档占位测试名（该用例验证 SQLite schema，不会按注释断言非 `_test` 拒绝）；当前仓库实际对应的护栏测试为：
> - `TestTruncateAllPostgresDatabaseGuard`（无需 build tag、内存 fake PG 验证 `TruncateAll` 对非 `_test` 不发 `TRUNCATE`）；
> - `TestOpenDSNGuardBeforeConnect` 与 `TestOpenPostgresDSNGuardBeforeConnect`（需 `-tags=integration`，内建 `127.0.0.1:1` DSN，验证连接/迁移前拦截且不拨号）。
>
> QA 实测这三组全部 PASS（`§5.2.6` 有完整命令与输出）。任何时候仍**严禁**把非 `_test` DSN 指向真实可达 PG 来“试拦截”。

### 4.6 `ENV-05` 补充：审计 IP 只读 SQL 核对（无 `SYSAUDIT_TOKEN` 时）

在确认 `DATABASE_URL` 指向目标服务运行库的前提下，用 `psql` 执行**只读 SELECT**（先对执行时间窗排序，限制最近 30 条）：
```bash
PGCONNECT_TIMEOUT=5 psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 -P pager=off -c \
  "SELECT id, action, ip, created_at FROM audit_logs WHERE action = 'auth.login_failed' ORDER BY id DESC LIMIT 30;"
```
- 判据：刚才 `ENV-05` 测试时段产生的 `auth.login_failed` 记录，`ip` 列为**真实来源 IP**（云机本地脚本直连 API 时，若脚本直连云机 loopback 端口 `127.0.0.1:<port>`，真实 TCP 对端 IP 就是 `127.0.0.1`；若经 SSH 隧道从外部连到云机 `127.0.0.1`，服务端看到的 TCP 对端也是隧道出口 `127.0.0.1`——**两种情况下都不能等于伪造的 `203.0.113.*`！** 若要验证非 `127.0.0.1` 的真实 IP，可从云机自身非 loopback 内网 IP `http://<内网IP>:<port>` 发起，或从外部办公 `/32` 直连发起，断言 `ip` 等于发起机的真实内网/出口 IP）。

### 4.7 `ENV-08` 非部署人按交接卡 ≤20 分钟可重复重建验收

- **执行人**：`Qa`（测试工程师本人，**不是部署者 `Ops`**），全程不私下口头问 Ops 操作步骤（卡住超过 10 分钟可按交接卡上的联系方式问，但每次求助必须记录到验收报告——一旦需要口头补充才能跑通，交接卡文档就不合格，判 FAIL 或限期修订文档后重测）。
- **隔离原则**：在**干净目录 + 全新独立 project 名 `wp-r1-rebuild-<MMDDHHmm>` + 独立高位端口 + 独立卷**执行重建，**绝不能拿正在跑的主验收环境直接删掉重建**（若交接卡一键重建脚本只支持固定 project，须要求 Ops 先把脚本改为支持环境变量 `COMPOSE_PROJECT_NAME` / 端口覆盖后再做本项测试；否则重建验收会毁掉主环境，也违反 §G-02 隔离规则）。
- **可执行计时命令模板**：
  ```bash
  # 1. 在干净目录开始计时
  export COMPOSE_PROJECT_NAME="wp-r1-rebuild-$(date +%m%d%H%M)"
  REBUILD_DIR="/tmp/e01-rebuild-$(date +%H%M%S)"
  mkdir -p "$REBUILD_DIR" && cd "$REBUILD_DIR"
  START_EPOCH="$(date +%s)"
  echo "REBUILD_START=$(date -Iseconds) PROJECT=$COMPOSE_PROJECT_NAME"

  # 2. 严格逐条复制交接卡“一键重建/启动说明”中的命令粘贴执行到这里（不得自行脑补步骤）

  # 3. 轮询直到就绪或超时 1200 秒（20 分钟）
  NEW_API_BASE="http://127.0.0.1:<按交接卡新端口计算的回环地址>"
  deadline=$(( $(date +%s) + 1200 ))
  while [ "$(date +%s)" -lt "$deadline" ]; do
    if curl -fsS -m 5 "$NEW_API_BASE/api/v1/healthz" >/dev/null 2>&1 && \
       curl -fsS -m 8 "$NEW_API_BASE/api/v1/readyz" | python3 -c 'import sys,json; j=json.load(sys.stdin); assert j.get("status")=="ok" and j.get("db")=="up" and j.get("redis")=="up"' 2>/dev/null; then
      break
    fi
    sleep 5
  done
  END_EPOCH="$(date +%s)"
  ELAPSED=$(( END_EPOCH - START_EPOCH ))
  echo "REBUILD_END=$(date -Iseconds) ELAPSED_SECONDS=$ELAPSED"
  if [ "$ELAPSED" -le 1200 ]; then echo "ENV-08 TIME PASS (${ELAPSED}s <= 1200s)"; else echo "ENV-08 TIME FAIL (${ELAPSED}s > 1200s)"; fi
  ```
- **通过后追加冒烟**：对新实例跑通一次「`readyz` 200 → 管理员引导/登录 → 公开 API 建模型服务与 `chat`/`embedding` 条目指向 mock → 上传一个 `.md` 到 `ready` → 检索命中」（或直接运行 E-04 的非破坏性子集），证明重建出来的是**可用环境**而不仅是探针进程活着。
- **清理**：测试结束后严格按交接卡“清理说明”清理 **`wp-r1-rebuild-*`** 这个项目自己的容器与卷（先 `docker compose -p "$COMPOSE_PROJECT_NAME" ... down -v` 仅限该 project 名确认无误后执行，**绝不运行不带 `-p` 的 `docker compose down -v` 或 `docker system prune` / `docker volume prune`**）。

---

## 5. 非部署人正式独立验收结果记录区（2026-12-29 实测与签署）

### 5.1 验收证据归档与 SHA 核对区

| 字段 | 实测值（QA 填写） |
|---|---|
| 交接卡版本 / 链接 / 交付时间 | `PR #35`（交付 HEAD `659b46486d40cb76b5e966470bc790b5f7f2f348`，`base=dev`，`state=OPEN`）；`deploy/test/README.md`、`docs/runbook/e01-cloud-test-env-runbook.md`、服务器非密摘要 `/root/e01-ops-20261229/e01-evidence/handoff-summary-nonsecret.env`；QA 于 `2026-12-29 15:32` 起读取交接材料并开始独立实测 |
| 被测代码 commit SHA | 后端代码基线 `ce53803467593c4d532ca902221462f94ac154b3`（与 `659b464` 代码输入 diff 为 0）；服务器源码与部署脚本对应 `659b464`（566/566 文件 git blob 归一化一致）；QA 两轮重建均从干净 `git archive 659b464` 提取（tar SHA-256 `8577262c51b77bc19cbb0321619e898c6a885dc73d95d9c6375510e88ce189ce`）。与 G-01 基线对齐说明：本单按委托以 PR #35 交付内容验收，`origin/dev` 基线仍为 `d5f02f82b1747bb1d159ad8ba531ce7fe3417187`，PR #35 尚未合入 `dev` |
| 常驻二进制构建方式与 SHA-256 | `Ops` 预编译静态 Go 二进制（Go `1.27.4`、`CGO_ENABLED=0 linux/amd64`、含内嵌前端；buildinfo 无 vcs 戳）：`woodpecker` = `3121f7d962cddf9f2c482649b406ce04653f915356f41b6827c6edb39de03d9d`，`mock-llm` = `f331381b8ecbcf3e34863e26b5d5894d404ce28805826d8af701103c9703e13a`（与容器内实际文件一致）。QA 为 `ENV-08` 自行交叉编译的同参数产物：`woodpecker` = `82207d982ae20bb992dcf4b64b708f48b7a615444b9e84678468575bc1a30e0e`，`mock-llm` = `f331381b...`（与 `Ops` 完全一致；`woodpecker` 差异解释见 `E01-OBS-06`） |
| 被测容器镜像 ID / digest（拓扑 B） | 常驻运行中应用容器实际使用镜像 ID：`sha256:f2322650b69659d0a5c7da469b9a2c6de70cffe7524c541f67da0bce5c297511`；PG `sha256:5b07d56d9dff59b4dcfa6bb385f1870c9c4a2f30389bab4444e8d361e0739061`（`pgvector/pgvector@sha256:5b07d56d...`）；Redis `sha256:2f66de68111e64c3927859f158f8e666066dae2b97d9f82770a6f37a5aa1c335`（`redis@sha256:2f66de68...`）。恢复时 `envctl.sh up` 的 build 步骤将 tag 重指向 `fb7747f4ff25`（其内二进制 SHA-256 相同），运行中容器仍用原 ID，见 `E01-OBS-05` |
| 主用 `COMPOSE_PROJECT_NAME` / 拓扑 / 宿主机 | `wp-r1-e01-20261229` / 拓扑 B（拆分的 api、worker、postgres、redis、mock-llm 五容器）/ `root@47.108.65.68`（阿里云 `cn-chengdu`） |
| QA 私有证据归档路径与清单哈希 | **服务器私有归档**：`/root/e01-qa-acceptance-20261229/`（目录权限 `0700`，全部文件 `0600`；owner 仅限服务器 root 读取）。`SHA256SUMS.txt` 收录 **47 个**证据文件，实测 `cd /root/e01-qa-acceptance-20261229 && sha256sum -c SHA256SUMS.txt` → **`rc=0`、47/47 `: OK`**。`SHA256SUMS.txt` 自身的 SHA-256 = `a91b7e55939ff6b1493bd005ca74eb311faf42423a47dd3cc74b065a0a440f15`。**防篡改说明**：原始日志先算 SHA-256 再生成清单，封存后未再改动清单内任何文件（下方关键哈希可直接对照） |
| QA 私有归档密钥泄漏扫描 | 封存前 QA 脚本读取常驻 `runtime.env` 全部密钥值（`PASSWORD`/`SECRET`/`KEY` 且长度 ≥12）逐字节扫描私有归档 **46 个文件**（不含二进制误报排查后确认 0），结果：`resident_secret_hits=0`、`jwt_like_files=[]`；扫描通过后才执行 `chmod` 与生成 `SHA256SUMS.txt` |
| `ext-port-probe-result.json` 归档与哈希 | 最终外部探测归档：`/root/e01-qa-acceptance-20261229/ext-port-probe-final.json`（笔记本生成后经 `scp` 上传，**本地与远端 SHA-256 一致**），SHA-256 = `57e3e6df19aa2d1c0989995d66608507a01608862ecf326e05ee0ab7a114b5c7`；SSH 隧道对照 `ssh-tunnel-positive-check.json` SHA-256 = `70001972b51fddd984127bc1c51876d38630e8f53f59648fef44f890e966110d` |
| 轻量应用服务器防火墙补充证据归档（v2.1 新增，独立清单不改写原 47 文件清单） | **目录**：`/root/e01-qa-acceptance-20261229/firewall-supplement-20261229/`（权限 `0700`，文件均 `0600`）。含 owner 控制台两轮原始截图 PNG（与上传原始附件字节一致、SHA-256 相同）、QA 目视逐行转录与来源说明 `firewall-console-provenance.json`、删除后 QA 笔记本外部复探 `ext-port-probe-post-firewall-delete.json`、服务器现场快照 `server-snapshot-post-firewall-delete.txt` 与 `server-socket-binding-summary.json`。目录内独立 `SHA256SUMS.txt` 收录 **6 个文件**，实测 `sha256sum -c` **6/6 `: OK`**，清单自身 SHA-256 = **`50fd1f17ee90286e67d5242036b890ca56f2a4fa8330fe9def9a0800cfb8ae16`**。原 `/root/e01-qa-acceptance-20261229/SHA256SUMS.txt` **未改动**，复核仍 **47/47 `: OK`**，哈希仍为 `a91b7e55939ff6b1493bd005ca74eb311faf42423a47dd3cc74b065a0a440f15`。补充目录 5 个文本/JSON 文件对 `runtime.env` 真实密钥扫描 **0 命中**；2 张 PNG 经 QA 目视确认仅含端口、IP/CIDR、协议与状态，无账号密码或密钥。 |
| 防火墙补充证据各文件 SHA-256（位于上述 `firewall-supplement-20261229/` 目录） | `console-firewall-after-delete-4-rules.png`：`88628d08f0f9a81ea3b7fe3f2ff5716c9c913d13a4ed0154f4181d978a9ef9ba`<br>`console-firewall-before-delete-6-rules.png`：`1f407fcdc30c4631b8e204a5caf433d9870111a15d32b8adba39d9a46e7d3ae3`<br>`ext-port-probe-post-firewall-delete.json`：`f67246565add13a341d512fdd312e171ec66ee698cc29ca68c0b4aecf1566405`<br>`firewall-console-provenance.json`：`0af93018c3057f059e612e9c582b622289fffcf6130c6417dfa91f7d38e06efb`<br>`server-snapshot-post-firewall-delete.txt`：`e7c1d04838d6e1735842e3f5eb86811b91c483d025b8ccbc04213153dc8b849e`<br>`server-socket-binding-summary.json`：`703a6dbc925d6ac4a16bffe1d8ef6f3450658839c5e614ca987f7c5ec87c20b7` |
| 关键分证据文件 SHA-256（均位于上述私有归档根目录） | `env02-resident-v2-result.json`：`10f4bb2d0aba67d54d0c3b73f95df9ac98669cdbb2c7e5d204f02768d71ed7f2`<br>`env03-and-guards-clean.log`：`908b3cf97fc20bca5ad1679ff3930308a682cdac552916c3827da3043f4b721c`<br>`env03-positive-control-v2.json`：`a9427f4631303a9684aa3334c69b5c641112ccc40858903974036eb0a0db49ef`<br>`env05-result.json`：`9e78ccff1e0d15643b651da9612ed6d4946b1344f73d4d791ab02e49c27daa7b`<br>`env08-run1-summary-12291603.json`：`34e592d3add026f0fcae8f59ddcbecc952f243bcf71bddcce287ad1fde0411ed`<br>`env08-run1-local-transcript.log`：`2f5b4265e4eadd8e53bbd27057d52f01d6fc91bd380c0be5a3ca75532f5e700c`<br>`env08-run2-summary-12291616.json`：`424a1644a7664a5fe5827eceecff3fa0203abd1adf01955a2ce79f84134b2d74`<br>`env08-run2-local-transcript.log`：`a0da6a5721cd8021e0540166b13a4ebc322f22322febff5dab0397bc9ae3792f` |
| 私有归档内日志命名口径说明 | 因两轮重建的远端分步日志输出名相同（如 `04-up-topology-b.log`），私有归档内 `rebuild-artifacts/` 保留的是**第二轮（12291616）**覆盖写入后的各分步完整日志；**第一轮**的完整命令输出、里程碑与最终结果已完整保存在 `env08-run1-local-transcript.log` 与 `env08-run1-summary-12291603.json`（另第二轮对应文件为 `env08-run2-*`），两轮证据均可独立完整复核 |

### 5.2 逐项验收记录表（结论仅限 PASS / FAIL / BLOCKED）

> 规则遵守：「当前结论」列只填 `PASS`、`FAIL` 或 `BLOCKED`。关键原始输出摘录在表后 `§5.2.1`～`§5.2.8` 逐条粘贴，完整文件路径与 SHA-256 见 §5.1。

| 验收项 | 当前结论 | 关键判据（通过标准） | 真实命令输出摘要 / 证据位置 | 若 FAIL/BLOCKED 的责任人 & 恢复时间 |
|---|---|---|---|---|
| `ENV-01` 命名隔离与运行配置 | PASS | project 匹配 `^wp-r1-`、label 一致、无保留固定容器名、`APP_ENV=production/prod`、无重复 `WORKER_ID`、`git` 可用 | 5 容器 label project 全为 `wp-r1-e01-20261229`，compose 无顶层 `name`/`container_name`；独立 3 卷 + 1 网络 + 专属 Redis/卷 + 独立 tag；`APP_ENV=production`、`WORKER_ID=wp-r1-e01-20261229-w1`、`TRUSTED_PROXIES=""`；cgroup 限额生效，`git 2.43.0`，`runtime.env` 0600。见 `§5.2.1` | 无需恢复（PASS） |
| `ENV-02` 探针与生产姿态 | PASS | `healthz` 200 `status=ok`；`readyz` 200 `status/db/redis` 全 up/ok；`/api/v1/docs/index.html` 404 `NOT_FOUND`；重启后加密配置可正常调用 | 三项探针/文档断言全过，SPA `/` 200 HTML；加密 API Key 服务在 `docker restart` api 与 worker 后 `test_connection` 返回 `{"chat":"ok","embedding":"ok","rerank":"ok"}`，`readyz` 1.01s 恢复，`ENCRYPTION_KEY` 指纹 `8dd71d19929f` 不变；原密码哈希与 `must_change_password=t` 复原且卡面密码登录 200。见 `§5.2.2`（含首轮 QA 脚本中断恢复透明记录） | 无需恢复（PASS） |
| `ENV-03` 强密钥拒绝启动与弱种子禁用 | PASS | 9 组负向用例全部 `rc=1` 且日志含 `配置校验失败，拒绝启动`；强密钥正向对照 `readyz` 200 且 SIGTERM 退出码 0；无 `root/root`、`password8` | 9/9 在 `0.316–0.439s` 内 `rc=1` 且含规定原文、无 `dial tcp`；弱种子检查通过（32 位 hex 随机）；专用临时 `_test` 库 + 合法空闲 Redis DB 11 正向对照 `readyz` 200 `{"db":"up","redis":"up","status":"ok"}`，PID 1 直接收 SIGTERM 后 `docker wait` 退出码 `0`、OOMKilled `false`、临时资源清理为 0。见 `§5.2.3` | 无需恢复（PASS）；模板 `REDIS_DB=57` 越界已在报告内勘误 |
| `ENV-04` 外部端口不可达与回环绑定 | PASS | `docker` 端口绑定无敏感端口非回环映射；外部机器探针正对照 `OPEN_TCP` 且测试端口 `open_tcp_ports=[]`；**轻量应用服务器「防火墙」已启用规则**不放行 DB/Redis/mock/metrics 及测试/高位端口（不以宿主机 UFW 替代云侧规则核对） | **轻量应用服务器防火墙**：删除 `7000 TCP/UDP` 后共 4 条已启用规则（TCP 80、443、22 与 ICMP -1，来源均 `0.0.0.0/0`，单页「共 4 条」无漏页），**不含 `5432,6379,9999,9090,18080,15432,16379,19999`、7000 或任何高位映射端口**；QA 逐行目视核对原图并哈希封存。**外部/绑定子项**：正对照 22 `OPEN_TCP` 有 SSH banner，16:22 与防火墙删除后 17:34:01 两轮 39 个非邮件端口均全 `TIMEOUT_BLOCKED`（`open_tcp_ports=[]`），QA 重建端口 `28180–28183` 运行时也外探不通；`ss` 非回环 TCP 监听仅 22（无 `frp` 进程/服务/容器），4 端口均绑 `127.0.0.1`，UFW 仅放行 22，SSH 隧道四服务全通。22 对全网放行（已禁密码登录）与 80/443 放行但当前无监听作为非阻塞风险建议保留（`E01-OBS-07`）。见 `§2.4.2`、`§5.2.4` | 无需恢复（PASS）；风险收敛建议见 `E01-OBS-07`（owner/Ops 酌情处理） |
| `ENV-05` 直连伪造 XFF 限流与审计 IP | PASS | `TRUSTED_PROXIES=""` 下前 `limit` 次 401，第 `limit+1` 次 429 `RATE_LIMITED`，后续伪造新 XFF 仍 429；审计 `ip` 非伪造 `203.0.113.*` | `limit=60`，65 个不同伪造 XFF（`203.0.113.*`）与不同伪造 X-Real-IP（`198.51.100.*`）跨 65 个新 TCP 连接：#1–60 全 `401 AUTH_001`、#61–65 全 `429 RATE_LIMITED`（`Retry-After: 60`）；SQL 实查该 run 60 条 `auth.login_failed` 审计 `ip` 全部为真实来源 `172.18.0.7`，伪造 IP 0 条。见 `§5.2.5` | 无需恢复（PASS） |
| `ENV-06` 测试库名与防误清 | PASS | `DATABASE_URL`、`TEST_DSN` 库名均含 `_test` 且不同；`psql` `current_database()` 一致；`vector`、`pg_trgm` 均存在；（E-02 已合入）防误清护栏有效 | `APP_DB=wp_r1_e01_20261229_app_test`、`IT_DB=wp_r1_e01_20261229_it_test` 均含 `_test` 且不同，`current_database()` 一致，两库 `vector=1.0.0`/`pg_trgm=1.6`；E-02 DSN 连接前拦截与 `TruncateAll` 拦截单测、真实 `IT_DB` `TRUNCATE` 与连接回收集成测试全过，`APP_DB` 前后计数不变；`envctl.sh` 库名/同名/弱密钥/CIDR/命名空间/二次确认/防覆盖拒绝全过；`git 2.43.0`。见 `§5.2.6` | 无需恢复（PASS）；非阻塞加固建议 `E01-OBS-04` |
| `ENV-07` metrics 白名单 | PASS | loopback `200`；非白名单来源（含伪造 XFF=127.0.0.1）返回 `403 FORBIDDEN`；`METRICS_ALLOW_CIDRS` 非 `*`；无密钥/种子泄露 | 真实 TCP loopback（API 容器内 `127.0.0.1:8080`）200 Prometheus；跨容器非回环来源伪造 `XFF/X-Real-IP: 127.0.0.1` → 403 `FORBIDDEN`；宿主机映射端口与 SSH 隧道因 `docker-proxy` 对端为网关 `172.18.0.1` 亦 403（包内检查脚本明确判为预期）；`METRICS_ALLOW_CIDRS=127.0.0.1/32,::1/128`；`Ops` 证据哈希 26/26 与密钥扫描 43 文件 0 命中、QA 私有归档 46 文件 0 命中。见 `§5.2.7` | 无需恢复（PASS） |
| `ENV-08` 非部署人 ≤20 分钟重建 | PASS | QA 本人照交接卡在干净目录新 `wp-r1-rebuild-*` project 重建 ≤1200s 就绪，且重建后核心冒烟通过 | 两轮错峰（QA 拉起前常驻 5 容器全停）干净重建：第 1 轮主计时到就绪 **367.20s**、到冒烟完成 **371.28s**（服务器干净段 34.23s/38.31s）；第 2 轮主计时 **121.08s / 125.26s**（服务器段 28.09s/32.26s）。两轮均完成 `readyz → 登录改密 → 建模型与 chat/embedding → 上传 .md 到 ready → 检索命中` 全链冒烟；QA 资源清理为 0，常驻恢复且卷/配置/二进制哈希不变。见 `§5.2.8` | 无需恢复（PASS） |

---

#### 5.2.1 `ENV-01` 命名隔离与运行配置 —— PASS（执行人：QA）

**实测环境**：`2026-12-29 15:35–15:40`，QA 经 SSH 在云机执行只读 `docker inspect` / `psql` / `stat` / `git`，并在验收尾声 `16:23` 复测确认错峰恢复后状态不变。

关键执行命令（非敏感输出）：
```bash
PROJ=wp-r1-e01-20261229
docker ps -a --filter "label=com.docker.compose.project=$PROJ" --format '{{.Names}}|{{.Image}}|{{.Status}}|{{.Ports}}'
grep -nE '^\s*(name|container_name):' /opt/wp-r1-e01/src/deploy/test/compose.test.yml \
  /opt/wp-r1-e01/src/deploy/test/compose.prebuilt.yml || echo 'none'
# 逐容器 inspect：label project/service、Ports、HostConfig(Memory/MemorySwap/NanoCpus/PidsLimit/RestartPolicy)、非敏感 env
# 另核对 compose labels 中的 config_files 与 environment_file、卷/网络 label、runtime.env 权限、git --version
```

真实输出摘录：
```text
容器列表（5 个，label project 均 = wp-r1-e01-20261229）：
wp-r1-e01-20261229-worker-1   | wp-r1-e01-20261229-app:e01 | Up (running, OOMKilled=false) | 8080/tcp  （Ports={"8080/tcp":null}，无宿主映射）
wp-r1-e01-20261229-api-1      | wp-r1-e01-20261229-app:e01 | Up (healthy, OOMKilled=false)  | 127.0.0.1:18080->8080/tcp
wp-r1-e01-20261229-redis-1    | redis:7.2-alpine           | Up (healthy, OOMKilled=false)  | 127.0.0.1:16379->6379/tcp
wp-r1-e01-20261229-mock-llm-1 | wp-r1-e01-20261229-app:e01 | Up (healthy, OOMKilled=false)  | 8080/tcp, 127.0.0.1:19999->9999/tcp （8080 仅 EXPOSE，HostPort 映射为 null）
wp-r1-e01-20261229-postgres-1 | pgvector/pgvector:pg17     | Up (healthy, OOMKilled=false)  | 127.0.0.1:15432->5432/tcp

compose.test.yml / compose.prebuilt.yml 中 `name:` 或 `container_name:` 匹配结果：none
容器名均为 compose 默认生成的 `<project>-<service>-1`，不含保留名 `/woodpecker-pg`、`/woodpecker-redis`。

非密钥容器环境变量（inspect 提取）：
  api    : APP_ENV=production APP_PORT=8080 BOOTSTRAP_MODE=env TRUSTED_PROXIES= FETCH_ALLOW_CIDRS=
           METRICS_ALLOW_CIDRS=127.0.0.1/32,::1/128 PUBLIC_RATE_LIMIT_PER_MIN=60 REDIS_DB=0 QUERY_REWRITE_ENABLED=false
  worker : APP_ENV=production APP_PORT=8080 BOOTSTRAP_MODE=disabled WORKER_ID=wp-r1-e01-20261229-w1
           TRUSTED_PROXIES= FETCH_ALLOW_CIDRS= METRICS_ALLOW_CIDRS=127.0.0.1/32,::1/128 QUERY_REWRITE_ENABLED=false
  worker 未注入 BOOTSTRAP_*_PASSWORD；api 引导密码长度均为 32（inspect 只打印 len=32，未打印明文）。

cgroup 实测（HostConfig）：
  postgres : mem=335544320(320MiB) swap=402653184 nanoCpus=750000000(0.75) pids=128 restart=no
  redis    : mem=117440512(112MiB) swap=167772160 nanoCpus=500000000(0.5)  pids=64  restart=no
  mock-llm : mem=83886080 (80MiB)  swap=83886080  nanoCpus=250000000(0.25) pids=64  restart=no
  api      : mem=201326592(192MiB) swap=234881024 nanoCpus=750000000(0.75) pids=128 restart=no
  worker   : mem=268435456(256MiB) swap=335544320 nanoCpus=750000000(0.75) pids=128 restart=no
  RAM 上限合计 = 960 MiB（单机 1613 MiB，错峰后宿主机 available 回到 846 MiB、swap 使用 0 MiB）

独立命名空间：
  volumes : wp-r1-e01-20261229_pg_data / _redis_data / _uploads_data（仅这 3 个业务卷，无其他 project 卷）
  network : wp-r1-e01-20261229_e01_net（bridge，internal=false，subnet 172.18.0.0/16，5 个容器接入）
  Redis   : 本 project 专属 Redis 容器 + 独立卷 + 随机密码（无密码 PING=NOAUTH，带密码 PING=PONG），逻辑 REDIS_DB=0 在独占实例上隔离
  image   : 专属 tag wp-r1-e01-20261229-app:e01

配置与工具：
  runtime.env = 0600 root:root（大小 988B），父目录 /root/.local/state/woodpecker-r1/... 均为 0700
  git --version = git version 2.43.0
  envctl.sh check（干净 env -i，仅传 WP_R1_PROJECT 与 WP_R1_STATE_ROOT）输出 LOCAL_SURFACE_PASS
```

交接卡完整性结论：非密交接信息已入库（README + runbook）并提供 `runtime.env` 0600 指针和非密摘要文件，§3 所需全部非密参数齐备且经实测核对一致；若干文档变量表小补强已记为 `E01-OBS-03`（非阻塞）。

---

#### 5.2.2 `ENV-02` 探针、生产姿态与重启后密文解密 —— PASS（执行人：QA）

**正式通过轮时间**：`2026-12-29 15:57:16–15:57:28 +08:00`（云机时间）。加密与解密验证使用 AES-GCM `ENCRYPTION_KEY` 加密的真实模型 API Key，不用假密文。

执行方式（凭据从 `0600 runtime.env` 内存读取，临时改密后按原 `password_hash` 精确复原）：
1. 请求 `/api/v1/healthz`、`/api/v1/readyz`、`/api/v1/docs/index.html`、`/api/v1/docs`、`/`；
2. 用 `tenantadmin_init` 卡面密码登录 → 确认 `must_change_password=true` → 调 `/api/v1/auth/password` 改临时密码获得正式访问 token；
3. 创建测试模型服务（`base_url=http://mock-llm:9999/v1`，随机 `api_key`）和 **3 个 `is_default=false`** 的条目（`chat`/`embedding`/`rerank`），不抢占系统默认模型；
4. 直接 SQL 读 `encode(api_key_enc,'hex')` 确认密文非明文且不含明文 hex；调用 `POST /api/v1/admin/platform/model-services/{id}/test`（代码 `internal/service/modelcfg.go:324` 先执行 `s.cipher.Decrypt(svc.APIKeyEnc)` AES-GCM 认证解密再请求上游，因此 HTTP 200 且各用途 `ok` 即证明密文可正确解密）；
5. 记录重启前 `StartedAt` 与容器内 `ENCRYPTION_KEY` 的 SHA-256 前 12 位指纹，执行 `docker restart` API 并轮询 `readyz`，再重启 Worker；
6. 重启后重新登录取 token，再次调用 `/test` 并比对数据库密文 hex；
7. 清理测试条目/服务并用 SQL 恢复测试前的**原始 `password_hash` 字节与 `must_change_password`**，仅额外递增 `token_version` 以吊销 QA 临时 JWT；最后用 `runtime.env` 原卡面密码 HTTP 登录验证复原。

真实输出（来自私有归档 `env02-resident-v2.log` 与 `env02-resident-v2-result.json`）：
```text
PROBES = {
  "/api/v1/healthz":        {"status": 200, "body": {"status": "ok"}},
  "/api/v1/readyz":         {"status": 200, "body": {"db": "up", "redis": "up", "status": "ok"}},
  "/api/v1/docs/index.html":{"status": 404, "body": {"code": "NOT_FOUND", "message": "接口不存在", ...}},
  "/api/v1/docs":           {"status": 404, "body": {"code": "NOT_FOUND", "message": "接口不存在", ...}},
  "/": {"status": 200, "body": {"len": 300, "prefix": "<!doctype html>\r\n<html lang=\"zh-CN\" data-theme=\"light\" data-palette=\"p1\">\r\n  <head>\r\n    <meta charset=\"UTF-8\" />\r\n    <"}}
}
# 注：v2 的 http() 对非 JSON 响应统一只截取前 300 字符预览（故上处 len 为预览长度 300），原始 prefix 字段如上真实返回；
# 完整 HTML 长度在随后的独立隧道验证中未经截断读取，实测全长 len=1665 且 is_html=true（见 ssh-tunnel-positive-check.json）。

initial login: 200 mcp= True
DB api_key_enc bytea hex length = 148（对应明文不存于密文中；api_key 明文不在 API 响应 JSON 中，响应仅 has_key=true）
test BEFORE restart: 200 {"chat": "ok", "embedding": "ok", "rerank": "ok"}

RESTART = {
  "api_started_before": "2026-12-29T07:54:34.077339671Z",
  "api_started_after":  "2026-12-29T07:57:17.845586538Z",
  "worker_started_after":"2026-12-29T07:57:20.158570021Z",
  "worker_running": "true",
  "worker_oom_killed": "false",
  "readyz_recovered_after_s": 1.01,
  "transient_transport_errors_during_restart": 1,
  "enc_key_fp_before": "8dd71d19929f",
  "enc_key_fp_container_after": "8dd71d19929f"
}

test AFTER restart: 200 {"chat": "ok", "embedding": "ok", "rerank": "ok"} cipher_unchanged= True

ENV02_V2_SUMMARY = {
  "probes_pass": true,
  "decrypt_pass": true,
  "exact_password_hash_restored": true,
  "card_password_restored_login_ok": true,
  "tenant_mcp_after": "t",
  "total_model_services": "0",
  "total_model_entries": "0",
  "overall_env02_pass": true
}
```

> **首轮 QA 脚本异常披露**：15:54 首轮脚本因未捕获 `docker restart` 瞬间的 `ConnectionResetError` 中断清理与密码恢复，已由 QA 通过原密码 Argon2id 哈希 + 事务精确清理恢复并重新验证 `ENV-02` 全部通过（完整过程见 §2.4.4 第 1 条）。该事件不改变被测产品行为；首轮也实证了 API 自身收到停止信号时打印 `正在优雅关闭 api...`、`进程退出 exit_code=0` 并在 0.5s 后重新启动成功。

---

#### 5.2.3 `ENV-03` 强密钥拒绝启动、弱种子与强密钥正向对照 —— PASS（执行人：QA）

**负向测试方法**（拓扑 B 容器法，`2026-12-29 15:50` 干净复跑）：为排除宿主 `.env` 或镜像默认环境变量掩盖弱值，对每个用例都使用 `docker run --rm --network none --restart=no --entrypoint env <IMG> -i <显式变量...> woodpecker --mode=api`，即以 `env -i` 清空全部环境后仅注入测试所需变量；`--network none` 下若密钥强则必因 DB 不可达失败，所以断言同时要求 `rc==1` **且**输出含 `配置校验失败，拒绝启动` **且**不含 `dial tcp`，确保是在 `cfg.Validate()` 阶段拒绝而非连库失败。`DATABASE_URL` 指向 `127.0.0.1:1/nonexist_neg_test`（库名亦含 `_test` 双保险）。

真实输出（私有归档 `env03-and-guards-clean.log` 与 `neg-*.log`）：
```json
{"case": "jwt_missing",                  "rc": 1, "elapsed_s": 0.372, "cfg_refused": true, "log": ["配置校验失败，拒绝启动: APP_ENV=production 时必须显式注入 JWT_SECRET"]}
{"case": "jwt_15bytes_short",             "rc": 1, "elapsed_s": 0.363, "cfg_refused": true, "log": ["配置校验失败，拒绝启动: JWT_SECRET 长度为 15 字节，生产环境不得短于 16 字节（弱密钥）"]}
{"case": "jwt_placeholder",              "rc": 1, "elapsed_s": 0.316, "cfg_refused": true, "log": ["配置校验失败，拒绝启动: JWT_SECRET 仍是模板占位值（含 CHANGE_ME）：请替换为真实值后再启动"]}
{"case": "enc_15bytes_short",             "rc": 1, "elapsed_s": 0.362, "cfg_refused": true, "log": ["配置校验失败，拒绝启动: ENCRYPTION_KEY 长度为 15 字节，生产环境不得短于 16 字节（弱密钥）"]}
{"case": "sys_pwd_placeholder",          "rc": 1, "elapsed_s": 0.396, "cfg_refused": true, "log": ["配置校验失败，拒绝启动: BOOTSTRAP_SYSADMIN_PASSWORD 仍是模板占位值（含 CHANGE_ME）：请替换为真实值后再启动"]}
{"case": "tenant_pwd_placeholder",       "rc": 1, "elapsed_s": 0.390, "cfg_refused": true, "log": ["配置校验失败，拒绝启动: BOOTSTRAP_TENANT_ADMIN_PASSWORD 仍是模板占位值（含 CHANGE_ME）：请替换为真实值后再启动"]}
{"case": "prod_alias_short_jwt",         "rc": 1, "elapsed_s": 0.437, "cfg_refused": true, "log": ["配置校验失败，拒绝启动: JWT_SECRET 长度为 5 字节，生产环境不得短于 16 字节（弱密钥）"]}
{"case": "invalid_bootstrap_mode",       "rc": 1, "elapsed_s": 0.359, "cfg_refused": true, "log": ["配置校验失败，拒绝启动: BOOTSTRAP_MODE 取值非法: \"invalid_mode\"（可选 env|web|disabled）"]}
{"case": "web_short_token",              "rc": 1, "elapsed_s": 0.434, "cfg_refused": true, "log": ["配置校验失败，拒绝启动: BOOTSTRAP_MODE=web 时必须配置长度 ≥16 的 BOOTSTRAP_TOKEN"]}
NEG_9_ALL_PASS = True
弱种子检查：{"weak_seed_ok": true, "hex32plus_ok": true, "sys_pw_len": 32, "ten_pw_len": 32, "u1_is_root": false}
```
（注：上面 9 行的 JSON 为同一份归档日志中的实际行，仅按字段对齐排版；归档原文逐字未改，哈希见 §5.1。`APP_ENV` 覆盖 `production` 和别名 `prod` 两类。）

**强密钥正向对照**（最终通过轮 `2026-12-29 16:21` 前后，归档 `env03-positive-control-v2.json` / `.log`）：
- 环境隔离：新建专用临时数据库 `wp_r1_qa_pos_b8512d_test`（含 `_test`，QA 创建、预建 `vector`/`pg_trgm`、测完 DROP）+ Redis **合法空闲** DB `11`（实测 `databases=16`，测前 `SELECT 11` 成功且 `DBSIZE=0`）；不触碰常驻 `APP_DB` 与 Redis DB 0，**常驻容器全程未停**。
- 进程参数：容器 `wp-r1-e01-20261229-app:e01` 在 `wp-r1-e01-20261229_e01_net` 网络上运行，不发布任何宿主机端口；`--memory=160m --cpus=0.5 --pids-limit=128` 保护小内存主机；`--entrypoint env ... -i` 干净环境，注入全新随机 64 位 hex `JWT_SECRET`/`ENCRYPTION_KEY`、`APP_ENV=production`、`BOOTSTRAP_MODE=disabled`、`TRUSTED_PROXIES=""`、`REDIS_DB=11` 与指向该临时 `_test` 库的 `DATABASE_URL`。
- SIGTERM 方式：`docker top` 确认 PID 1 即 `woodpecker --mode=api`（`env` 已 `exec` 替换自身），以 `docker kill --signal SIGTERM` 直接向 PID 1 发信号，`docker wait` 读取真实进程退出码。

真实输出：
```text
ENV03_POSITIVE_SUMMARY = {
  "tmp_db": "wp_r1_qa_pos_b8512d_test",
  "redis_db": 11,
  "readyz_200_db_redis_up": true,
  "readyz_body": {"db": "up", "redis": "up", "status": "ok"},
  "poll_seconds_approx": 2,
  "sigterm_docker_wait_exit_code": 0,
  "oom_killed": false,
  "user_inside_container": "uid=10001(woodpecker) gid=10001(woodpecker) groups=10001(woodpecker)",
  "graceful_exit_log_seen": true,
  "tmp_db_dropped_rc": 0,
  "tmp_db_remaining_count": 0,
  "container_remaining": false,
  "redis_db11_dbsize_before_after_final": [0, 0, 0],
  "pass": true
}
```

**模板缺陷实证记录**：先前按原报告模板写 `REDIS_DB=57`（及 58）时进程也正常存活并最终 SIGTERM `0` 退出，但 `readyz` 持续 **503**（`HTTP/1.1 503 Service Unavailable`），日志明确给出 `ERR DB index is out of range`（Redis `CONFIG GET databases` 实测为 `16`）。改用合法空闲 DB 11 后一次通过，证明环境强密钥配置与进程本身正常，问题在旧模板默认库索引。报告 §4.2 对应模板代码已修正。

---

#### 5.2.4 `ENV-04` 外部端口、回环绑定与轻量应用服务器防火墙 —— PASS（v2.1 复核转 PASS）

**(A) 外部端口探测子项（QA 从笔记本实测）—— PASS**

笔记本直连脚本（清空代理环境变量）实测：
- 报告 §4.3 版探针（32 个端口，`2026-12-29 15:42` 前后，常驻在线）：`CONTROL_PROBE: {"port": 22, "state": "OPEN_TCP", "connect_s": 0.203, "banner": "SSH-2.0-OpenSSH_9.6p1 Ubuntu-3ubuntu13.20\r\n"}`；32 个端口全部 `"state": "TIMEOUT_BLOCKED"`，`PASS: control 22 reachable, 32 test ports unreachable`，`PROBE_RC=0`。
- 交付包脚本实测：`python3 deploy/test/scripts/check_surface.py external --host 47.108.65.68 --deny-ports 80,443,5432,...,18080,19999 --timeout 4`（20 个端口）→ `"vantage": "direct_tcp"`, `"exposed_ports": []`, `"pass": true`（各端口均为 `TIMEOUT_OR_FILTERED`）。
- **QA 最终正式外探（`2026-12-29T16:22:09+0800`，常驻 5 容器已全部恢复在线时执行）**：39 个非邮件测试/常用/实际高位端口（含 `80,443,3000,5432,5433,6379,6380,7000,7500,8000,8001,8080,8081,8443,8888,9000,9090,9091,9100,9999,15432,15433,15434,16379,16380,16381,18080,18081,18082,19999,20000,28080,25432,26379,29999,28180,28181,28182,28183` 等全部实际值与相邻端口）并发直连，每条 timeout 4s：
  ```json
  {"probed_at": "2026-12-29T16:22:09+0800", "tested_count": 39, "open_tcp_ports": [], "elapsed_s": 8.25, "pass": true}
  control = {"port": 22, "state": "OPEN_TCP", "connect_s": 0.188, "banner": "SSH-2.0-OpenSSH_9.6p1 Ubuntu-3ubuntu13.20\r\n"}
  ```
- **QA 临时重建栈运行时外探（两轮重建各做一次，QA 栈在线、常驻暂停）**：针对 QA 实际映射端口 `28180,28181,28182,28183` 和常驻端口 `18080,15432,16379,19999` 从笔记本并发外探，控制端口 `22` `OPEN_TCP` 且有 OpenSSH banner，其余 8 个端口全部 `TIMEOUT_BLOCKED`，两轮均 `pass=True`、`open_non22=[]`。
- **v2.1 防火墙规则删除后 QA 最新外部复探（`2026-12-29T17:34:01+08:00`，轻量应用服务器防火墙已删 `7000 TCP/UDP` 之后执行）**：QA 在笔记本清除代理环境变量后直接运行原始 TCP connect 探针（与 16:22 同一组 39 个非邮件端口，每条 timeout 4s，并发 39），结果全部 `TIMEOUT_BLOCKED`：
  ```json
  {
    "probed_at": "2026-12-29T17:34:01+08:00",
    "vantage": "qa-laptop direct_tcp (proxy env cleared)",
    "target": "47.108.65.68",
    "control": {"port": 22, "state": "OPEN_TCP", "connect_s": 0.032, "banner": "SSH-2.0-OpenSSH_9.6p1 Ubuntu-3ubuntu13.20\r\n"},
    "tested_count": 39,
    "open_tcp_ports": [],
    "required_check_ports": [5432, 6379, 9999, 9090, 18080, 15432, 16379, 19999],
    "required_check_all_unreachable": true,
    "p80_p443_unreachable": true,
    "p7000_tcp_unreachable": true,
    "high_mapped_ports_28180_28183_unreachable": true,
    "elapsed_s": 4.05,
    "pass": true,
    "state_counts": {"TIMEOUT_BLOCKED": 39}
  }
  ```
  归档文件 `firewall-supplement-20261229/ext-port-probe-post-firewall-delete.json`（SHA-256 `f67246565add13a341d512fdd312e171ec66ee698cc29ca68c0b4aecf1566405`）。
- 邮件端口 `25/110/143` 假阳性说明与 RFC 5737 对照铁证见 `§2.4.3`（结论：本机出口中间盒代答 SYN，并非云机监听；真实应用端口只有 22）。

**(B) 宿主机绑定、UFW 与 SSH 隧道交叉验证子项 —— PASS**

QA 在服务器与笔记本实测（`ss`、`docker inspect`、非回环 curl、`ufw status`、SSH 隧道）：
```text
ss -lntp 非回环 TCP 监听（排除 127.0.0.x 后完整输出）：
LISTEN 0 4096 0.0.0.0:22  0.0.0.0:* users:(("sshd",...))
LISTEN 0 4096 [::]:22     [::]:*   users:(("sshd",...))
（18080、15432、16379、19999 全部只绑 127.0.0.1，由对应 docker-proxy 进程监听；docker ps 里的 8080/tcp 均为未发布的 EXPOSE 元数据）

docker inspect NetworkSettings.Ports（最终恢复后 16:23 复核）：
api     : {"8080/tcp":[{"HostIp":"127.0.0.1","HostPort":"18080"}]}
postgres: {"5432/tcp":[{"HostIp":"127.0.0.1","HostPort":"15432"}]}
redis   : {"6379/tcp":[{"HostIp":"127.0.0.1","HostPort":"16379"}]}
mock-llm: {"9999/tcp":[{"HostIp":"127.0.0.1","HostPort":"19999"}],"8080/tcp":null}
worker  : {"8080/tcp":null}

宿主机非回环内网 IP 直连测试：curl --noproxy '*' http://172.19.1.47:18080/api/v1/metrics -> curl: (7) Failed to connect ... (0 ms)（网络层不可达）

ufw status（宿主机防火墙，仅作辅助交叉核对，不替代 (C) 的轻量应用服务器防火墙规则核对）：
Status: active
To                         Action      From
22/tcp                     ALLOW       Anywhere
22/tcp (v6)                ALLOW       Anywhere (v6)
（Default: deny (incoming), allow (outgoing)）

笔记本 SSH 隧道正向验证（本地 28080→18080、25432→15432、26379→16379、29999→19999，测后隧道进程已退出）：
healthz 200 {"status":"ok"}；readyz 200 {"db":"up","redis":"up","status":"ok"}；SPA `/` 200 HTML（1665B）
metrics 经隧道 = 403 {"code":"FORBIDDEN"}（docker-proxy 使对端为网关 172.18.0.1，非白名单仍拒）
mock 经隧道：/healthz 200 "ok"，POST /v1/embeddings 200 且向量长度 dims=1024
PG 经隧道：发送 SSLRequest 后收到单字节响应 b'N'（真实 PostgreSQL 协议应答，可达）
Redis 经隧道：无密码发 PING 收到 "-NOAUTH Authentication required."（真实 Redis 且强制鉴权）
结论：直连公网全不通、经 SSH 加密隧道全部可用，符合“回环绑定 + SSH 隧道受控访问”设计。
```

**(C) 阿里云轻量应用服务器防火墙规则子项 —— PASS（v2.1 重写判据与取证路径）**

- **口径纠正**：本机为**阿里云轻量应用服务器**，入方向公网端口控制以控制台「轻量应用服务器 → 服务器 → 防火墙」页签规则为准，**不按 ECS 安全组取证、不引用 ECS 安全组 API/CLI**。取证方式与原始截图逐行核验记录见 `§2.4.2`。
- **删除后生效的完整规则集（共 4 条，页脚「共 4 条」、第 1 页、`10 条/页`，全部单页可见）**：
  - `TCP 80`　来源 `0.0.0.0/0`　状态「已启用」
  - `TCP 443`　来源 `0.0.0.0/0`　状态「已启用」
  - `TCP 22`　来源 `0.0.0.0/0`　状态「已启用」
  - `ICMP -1（全部）`　来源 `0.0.0.0/0`　状态「已启用」
- **已删除规则**：`TCP 7000`（原备注 `frp`）与 `UDP 7000`（原备注 `frp`）已在控制台删除，删除后截图中已不存在。

**逐端口/协议判据核对表（规则核对 + 宿主机现场 + QA 外部复探三方对照）**：

| 端口 / 协议 | 轻量应用服务器防火墙是否放行（删除后 4 条规则） | 宿主机现场监听（17:32–17:34 `ss`） | QA 笔记本外探（17:34:01） | 判定 |
|---|---|---|---|---|
| `5432`（PG 容器内端口） | **否**（不在白名单） | 无（未映射到宿主机） | `TIMEOUT_BLOCKED` | 符合 |
| `6379`（Redis 容器内端口） | **否**（不在白名单） | 无（未直接绑 6379） | `TIMEOUT_BLOCKED` | 符合 |
| `9999`（mock 容器内端口） | **否**（不在白名单） | 无（未直接绑 9999） | `TIMEOUT_BLOCKED` | 符合 |
| `9090`（metrics 常用端口） | **否**（不在白名单） | 无监听 | `TIMEOUT_BLOCKED` | 符合 |
| `18080`（API 宿主回环端口） | **否**（不在白名单） | 仅 `127.0.0.1:18080` | `TIMEOUT_BLOCKED` | 符合 |
| `15432`（PG 宿主回环端口） | **否**（不在白名单） | 仅 `127.0.0.1:15432` | `TIMEOUT_BLOCKED` | 符合 |
| `16379`（Redis 宿主回环端口） | **否**（不在白名单） | 仅 `127.0.0.1:16379` | `TIMEOUT_BLOCKED` | 符合 |
| `19999`（mock 宿主回环端口） | **否**（不在白名单） | 仅 `127.0.0.1:19999` | `TIMEOUT_BLOCKED` | 符合 |
| 高位映射端口（`28180–28183`、`28080/25432/26379/29999` 等全部测试映射段） | **否**（4 条规则最高端口仅 443，无任何高位 TCP/UDP 规则） | 当前 QA 临时栈已清理无监听，常驻也仅回环高位绑定 | `28180–28183` 等全部 `TIMEOUT_BLOCKED` | 符合 |
| `7000` TCP / UDP（原 `frp` 规则） | **否**（TCP 与 UDP 规则均已删除） | TCP 无监听；UDP 无监听（UDP 仅 127.0.0.1:323、53 与内网 DHCP 68）；无 `frp` 进程/systemd/容器 | `7000` TCP `TIMEOUT_BLOCKED` | 符合（收口彻底） |
| `80` / `443` TCP | **是**（`0.0.0.0/0` 已启用） | **当前无监听**（`ss` 无 80/443），且 UFW 未放行 80/443 | 均 `TIMEOUT_BLOCKED` | **按委托事实保留为非阻塞风险建议 `E01-OBS-07`，不判 FAIL** |
| `22` TCP | **是**（`0.0.0.0/0` 已启用） | `0.0.0.0:22` 与 `[::]:22`（sshd）；`passwordauthentication no`、仅密钥认证 | `OPEN_TCP`（0.032s，OpenSSH banner） | **按委托事实保留为非阻塞风险建议 `E01-OBS-07`，不判 FAIL**（同时作为外部探针正对照） |
| ICMP `-1（全部）` | 是（`0.0.0.0/0` 已启用） | 内核 ICMP 响应 | 不适用 TCP connect | 仅允许 ping，不开放任何 TCP/UDP 端口，不影响端口判据 |

**(D) 防火墙规则删除后宿主机现场复核（QA 于 17:32–17:34 实测，原始文件见 `firewall-supplement-20261229/`）**

```text
非回环 TCP LISTEN 地址集合：["0.0.0.0:22", "[::]:22"]（仅 22；80/443/7000 均无监听）
Docker NetworkSettings.Ports（常驻 5 容器，与首轮一致未漂移）：
  api      : {"8080/tcp":[{"HostIp":"127.0.0.1","HostPort":"18080"}]}
  postgres : {"5432/tcp":[{"HostIp":"127.0.0.1","HostPort":"15432"}]}
  redis    : {"6379/tcp":[{"HostIp":"127.0.0.1","HostPort":"16379"}]}
  mock-llm : {"9999/tcp":[{"HostIp":"127.0.0.1","HostPort":"19999"}],"8080/tcp":null}
  worker   : {"8080/tcp":null}
UFW: Status: active，仅 22/tcp ALLOW Anywhere（含 v6）
sshd -T: port 22 / permitrootlogin without-password / pubkeyauthentication yes / passwordauthentication no
frp 核查: no frp process / no frp systemd unit / no frp container
业务健康: GET http://127.0.0.1:18080/api/v1/readyz -> 200 {"db":"up","redis":"up","status":"ok"}
```

**`ENV-04` 子项结论**：(A) 外部端口探测 PASS、(B) 回环绑定与隧道交叉验证 PASS、(C) 轻量应用服务器防火墙规则核对 PASS，故 **`ENV-04` 整体 PASS**。`E01-BLK-SG` 正式关闭；`22` 与 `80/443` 两项保留事实按委托要求列入非阻塞风险建议 `E01-OBS-07`（见 §1.2），不影响本项 PASS 与总体放行。

---

#### 5.2.5 `ENV-05` 直连伪造 XFF/X-Real-IP 限流与审计 IP —— PASS（执行人：QA）

执行时间：`2026-12-29T15:59:33+08:00` 至 `15:59:34+08:00`（耗时 `1.02s`）。

**测试设计（避免共享限流桶残留与误锁真实账号）**：
- 先只读确认线上 api 容器 `Config.Env`：`TRUSTED_PROXIES=''`、`PUBLIC_RATE_LIMIT_PER_MIN=60`，并确认 `TESTDB_ALLOW_NON_TEST_DB` 无关、限流未被关闭。
- QA 自写 50 行左右标准库 Go 探针（`CGO_ENABLED=0` 静态编译）放进一次性容器（`docker run --rm --network wp-r1-e01-20261229_e01_net`），直连容器服务 `http://api:8080`（绕过 docker-proxy，且该容器有专属 bridge IP `172.18.0.7`）。
- `http.Transport{DisableKeepAlives: true}` 强制 **65 个请求各走一条全新 TCP 连接**（排除长连接复用干扰）；每个请求发送：
  - 唯一不存在用户名 `r1-e01-qa-xff-<run>-<序号>`（不触发已有账号 5 次失败锁定，业务侧统一返回 `AUTH_001`）；
  - **每次不同**的合法 IPv4 伪造头：`X-Forwarded-For: 203.0.113.*` 与 `X-Real-IP: 198.51.100.*`（65 个不同伪造 XFF）。
- 探针结束后**立即**用 `psql` 只读查询 `audit_logs` 核对来源 IP；临时容器 `--rm` 自动销毁，其 `172.18.0.7` 的 1 分钟窗口与共享 loopback 登录桶无关，**不会把共享环境管理员登录锁在门外**。

真实输出（私有归档 `env05.log` / `env05-result.json`）：
```text
api TRUSTED_PROXIES= '' PUBLIC_RATE_LIMIT_PER_MIN= 60
container_hostname_i=172.18.0.7
XFF_RESULT run=5fac3253 self_ip=172.18.0.7 limit=60 before60_ok=true after5_429_ok=true pass=true
REQ #1  status=401 code=AUTH_001     retry_after=  xff=203.0.113.14  real=198.51.100.38  ms=9
REQ #2  status=401 code=AUTH_001     retry_after=  xff=203.0.113.27  real=198.51.100.75  ms=6
REQ #59 status=401 code=AUTH_001     retry_after=  xff=203.0.113.18  real=198.51.100.184 ms=3
REQ #60 status=401 code=AUTH_001     retry_after=  xff=203.0.113.31  real=198.51.100.221 ms=3
REQ #61 status=429 code=RATE_LIMITED retry_after=60 xff=203.0.113.44 real=198.51.100.8  ms=1
REQ #62 status=429 code=RATE_LIMITED retry_after=60 xff=203.0.113.57 real=198.51.100.45 ms=0
REQ #65 status=429 code=RATE_LIMITED retry_after=60 xff=203.0.113.96 real=198.51.100.156 ms=0

ENV05_SUMMARY:
  "before_limit_all_401_AUTH001": true
  "after_limit_5_all_429_RATELIMITED": true
  "distinct_fake_xff": 65
  "container_real_ip": "172.18.0.7"
  "audited_login_failed_rows_for_run": 60        # 第 61–65 个 429 在中间件即被拦截，未进入 Login 业务写登录失败审计，符合中间件顺序
  "audit_distinct_ips": ["172.18.0.7"]           # 全部等于发起容器真实 TCP 对端 IP，非 127.0.0.1 也非伪造地址
  "audit_rows_with_forged_ip_prefix": 0
  "audit_sample_ids_ips": ["20:172.18.0.7", "21:172.18.0.7", "22:172.18.0.7"]
  "audit_pass": true
  "overall_pass": true
```

结论：伪造 `X-Forwarded-For` 与 `X-Real-IP` 完全不能分散或绕过公开登录 IP 限流，第 **61** 次精确触发 `429 RATE_LIMITED` 并带 `Retry-After: 60`；审计记录的 `ip` 为真实非回环来源 `172.18.0.7`，未采信任何伪造头。

---

#### 5.2.6 `ENV-06` 测试库名与防误清（含 E-02 已合入后验证） —— PASS（执行人：QA）

> 重要基线事实：E-02 护栏（PR #18）**已经合入被测 `dev` 基线**（`internal/testdb/guard.go`、`open.go` 的 `validateTestDSN`、`truncate.go` 的 `validateTestDatabaseName` 均存在）。因此旧报告 §4.1 “E-02 合入前严禁跑非 `_test` 测试”的禁止条件已不再适用，但 QA 仍严守更严红线：**任何非 `_test` 拦截验证只用内存 fake driver 单测或 `127.0.0.1:1` 不可达端口 DSN**，绝不把非 `_test` 真实库交给 `Open`/`TruncateAll`；真实 PG `TRUNCATE` 只在专用 `IT_DB` 上验证。测试全程确认环境变量 `TESTDB_ALLOW_NON_TEST_DB` **未设置**。

**(A) 库名、双库分离、扩展与连接核对（只读 SQL + DSN 解析）—— PASS**

```text
runtime.env 解析值：
  APP_DB = wp_r1_e01_20261229_app_test      （含 _test）
  IT_DB  = wp_r1_e01_20261229_it_test       （含 _test）
  APP_DB != IT_DB -> True
api/worker 容器实际 DATABASE_URL：
  postgres://woodpecker_test:<REDACTED>@postgres:5432/wp_r1_e01_20261229_app_test?sslmode=disable
TEST_DSN（按 runbook §5 公式构造，并通过真实 go test 连接验证为合法 URL）：
  postgres://woodpecker_test:<REDACTED>@127.0.0.1:<PG端口或SSH隧道端口>/wp_r1_e01_20261229_it_test?sslmode=disable
  解析库名 = wp_r1_e01_20261229_it_test（含 _test、≠ APP_DB 库名）

psql 只读 SQL 实测：
  APP_DB 上 SELECT current_database() -> wp_r1_e01_20261229_app_test
            pg_extension -> pg_trgm | 1.6 ；vector | 1.0.0
  IT_DB  上 SELECT current_database() -> wp_r1_e01_20261229_it_test
            pg_extension -> pg_trgm | 1.6 ；vector | 1.0.0
测试角色权限：woodpecker_test 对 IT_DB 拥有建表/迁移/清表权限（实测 migrations 全部执行成功，创建 25 张业务/系统表），CREATE EXTENSION 亦可执行。
```

说明：`TEST_DSN` 和 `DATABASE_URL` 不以字面键存放在 `runtime.env`（该文件存 `APP_DB`/`IT_DB` 等组件），而是分别由 runbook §5 的 `export TEST_DSN=...` 公式与 compose 的 `environment.DATABASE_URL` 模板生成。判据要求的是“两个 DSN 指向的库名含 `_test`、互不相同、连到的真实库一致且扩展就位”，以上均已满足（变量存放形式已在 `E01-OBS-03` 建议文档写得更显眼）。

**(B) E-02 Go 护栏单测与连接前拦截测试（QA 笔记本执行，Go 1.27.4）—— PASS**

命令 1（fake PG 驱动验证 `TruncateAll` 在发出任何 `TRUNCATE` 前按 `current_database()` 拒绝）：
```bash
go test -count=1 -v -run '^TestTruncateAllPostgresDatabaseGuard$' ./internal/testdb
```
真实输出：
```text
--- PASS: TestTruncateAllPostgresDatabaseGuard (0.88s)
    --- PASS: .../默认共享库_woodpecker_拒绝 (0.00s)          （断言拒绝且 st.hasTruncate()==false）
    --- PASS: .../woodpeckertest_无下划线不算__test_拒绝 (0.00s)
    --- PASS: .../空库名拒绝 (0.00s)
    --- PASS: .../woodpecker_test_放行 (0.87s)
    --- PASS: .../woodpecker_test_r1_放行 (0.00s)
    --- PASS: .../库名含__test_子串放行 (0.00s)
    --- PASS: .../显式豁免值_1_放行 (0.00s)
    --- PASS: .../非_1_豁免值不放行 (0.00s)
PASS
ok  	woodpecker/internal/testdb	2.413s   UNIT_RC=0
```
小注（测试替身观察，非环境缺陷）：`guard_truncate_test.go` 的 fake 驱动用子串 `CURRENT_DATABASE()` 匹配查询，导致 `cancelRunningIndexDDL` 里 `WHERE datname = current_database()` 的查询也命中返回模拟列 `current_database`，日志打印一条 `Scan error ... string ("woodpecker_test") to a int`；`cancelRunningIndexDDL` 对该错误静默 return（best-effort），不影响测试对「拒绝路径绝不发出 TRUNCATE」的核心断言（8 子测试全 PASS）。QA 随后在下方 (C) 用**真实 PostgreSQL** 验证了 `TruncateAll` 真实执行，不依赖该 fake。

命令 2（`-tags=integration`，全部指向 `127.0.0.1:1`，验证非 `_test` 在拨号前被拦）：
```bash
go test -tags=integration -count=1 -v -run '^(TestOpenDSNGuardBeforeConnect|TestOpenPostgresDSNGuardBeforeConnect)$' ./internal/testdb
```
真实结果：两个测试函数及全部 **9 个子用例 PASS**（`DSN_GUARD_RC=0`）：
- 拒绝为护栏错误的 4 种非 `_test` DSN：普通 URL `woodpecker`、查询参数带 `application_name=it_test` 掩盖、keyword DSN、URL 百分号编码 `/%77oodpecker` → 全部报错含 `测试库数据库名` 且**不含 `dial tcp`**（证明 TCP 拨号前即拒绝）；`TestOpenPostgresDSNGuardBeforeConnect` 同样不含 `dial tcp`。
- 合法 `_test`（`woodpecker_test`、`woodpecker_test_r1`、编码 `%5F`、keyword DSN）→ 不被护栏误拦，报错到达 `dial tcp 127.0.0.1:1` 连接拒绝阶段。
- 豁免变量精确为 `"1"` 才放行到拨号阶段；常驻运行环境实测未设置 `TESTDB_ALLOW_NON_TEST_DB`。

**(C) 真实 `IT_DB` 上的迁移、`OpenT` 连接回收与 `TruncateAll` 实测（经 SSH 隧道连 PG，QA 笔记本跑 Go）—— PASS**

`TEST_DSN` 指向 `IT_DB`（`..._it_test`），串行 `-p 1` 执行：
```bash
go test -tags=integration -p 1 -count=1 -v \
  -run '^(TestOpenTClosesPostgresPool|TestTruncateAllSurvivesConcurrentIndexLock)$' ./internal/testdb
```
真实结果（完整日志已纳入本地执行记录与核对，测试后 SQL 验证）：
```text
--- PASS: TestOpenTClosesPostgresPool (8.82s)        （3 轮 OpenT 池关闭，pg_stat_activity 连接数回落到基线 0）
--- PASS: TestTruncateAllSurvivesConcurrentIndexLock (3.83s)
    （真实 TRUNCATE 24 张业务表 RESTART IDENTITY CASCADE，故意制造 40P01 deadlock 后 TruncateAll 有界重试完成清表，哨兵行 settings.e02_deadlock_canary 被真实删除）
PASS
ok  	woodpecker/internal/testdb	12.821s    GO_IT_RC = 0

数据库前后对比（只读 SQL）：
APP_DB_BEFORE = 2,2,wp_r1_e01_20261229_app_test    （users 数, audit_logs 数, current_database）
APP_DB_AFTER  = 2,2,wp_r1_e01_20261229_app_test    （完全一致，服务运行库未被清表或写入）
IT_DB_AFTER   = wp_r1_e01_20261229_it_test,tables=25,canary=0
```

**(D) `envctl.sh` 配置与生命周期防误清护栏负向测试（独立临时 `WP_R1_STATE_ROOT`，不碰常驻配置）—— PASS**

QA 在 `/tmp/e01-qa-state-guard` 下新建隔离 project `wp-r1-qaguard` 的测试 `runtime.env` 副本，逐项改写后运行 `preflight`（该子命令仅校验配置不启动容器），测完删除整个临时状态目录；对常驻只做了 `init` 防覆盖幂等测试（代码第一行检查文件已存在即退出，实测未写）。真实输出（`env03-and-guards-clean.log`）：
```text
preflight 配置拒绝（非 0 退出且命中指定拒绝原因）：
  APP_DB 非 _test（wp_r1_shared_prod）   -> rc=4  拒绝：APP_DB 不符合 wp_r1_*_test 格式
  IT_DB 非 _test（woodpecker）           -> rc=4  拒绝：IT_DB 不符合 wp_r1_*_test 格式（防误清护栏要求含 _test）
  IT_DB == APP_DB（两者本含 _test 但同名）-> rc=4  拒绝：APP_DB 与 IT_DB 必须分开，避免 go test TRUNCATE 运行中服务库
  JWT_SECRET 非纯 hex 弱值               -> rc=4  拒绝：JWT_SECRET 非 ≥32 位纯 hex ...
  BOOTSTRAP_SYSADMIN_PASSWORD=password8  -> rc=4  拒绝：BOOTSTRAP_SYSADMIN_PASSWORD 非 ≥32 位纯 hex ...
  TRUSTED_PROXIES=0.0.0.0/0              -> rc=1（Python sys.exit(msg) 非零退出）TRUSTED_PROXIES 禁止全网段 /0 或通配符: 0.0.0.0/0
  （补充：TRUSTED_PROXIES='*' 在更早的 env 文件字符白名单阶段即以 rc=1 拒绝非法字符）
  改回合规文件后 preflight -> rc=0 通过

命名空间与删除二次确认：
  WP_R1_PROJECT=woodpecker ... status                       -> rc=2 拒绝执行：非法 project
  WP_R1_PROJECT=wp-r1-Bad_Name ... status                   -> rc=2 拒绝执行：非法 project（大写/下划线不符）
  down --volumes（缺 --confirm-project）                    -> rc=2 必须传 --confirm-project 二次确认
  down --volumes --confirm-project wp-r1-other（名不一致）  -> rc=2 二次确认不匹配
  down --purge-secrets（缺 --confirm-project）              -> rc=2 二次确认拒绝

防覆盖已有密钥（传真实 WP_R1_STATE_ROOT=/root/.local/state/woodpecker-r1）：
  WP_R1_PROJECT=wp-r1-e01-20261229 ... init
  -> rc=3，输出「拒绝覆盖已存在的 .../runtime.env（重建会轮换 ENCRYPTION_KEY 导致已加密数据无法解密！如需全新环境请换一个新 project 名）」
  -> 常驻 runtime.env 的 SHA-256 与 mtime 前后完全不变（sha256_unchanged=true, mtime_unchanged=true）

SUMMARY_GUARDS = {"preflight_guard_ok": true, "lifecycle_guard_ok": true, "resident_init_ok": true, "guard_temp_state_removed": true}
```
（诚实披露：QA 首次写该护栏测试脚本时把防覆盖用例的 `WP_R1_STATE_ROOT` 也指到了临时目录，所以那次 `init` 在临时目录新建了同名配置而非命中常驻文件，随后临时目录已删、常驻哈希未变；上表为**修正为真实 state root 后**正式干净重跑的真实输出，rc=3 与 mtime 不变均已核实。）

---

#### 5.2.7 `ENV-07` metrics 来源白名单与无密钥/种子泄露 —— PASS（执行人：QA）

**(A) `/api/v1/metrics` 白名单三处交叉实测（`2026-12-29 15:41` 首次测，恢复后复测一致）**

1. **真实 TCP 回环来源（白名单内）**：在 API 容器网络命名空间内请求回环地址 `docker exec wp-r1-e01-20261229-api-1 sh -c 'wget -qO- -S http://127.0.0.1:8080/api/v1/metrics'`：
   ```text
   HTTP/1.1 200 OK
   Content-Type: text/plain; version=0.0.4; charset=utf-8; ...
   # HELP go_gc_duration_seconds A summary of the wall-time pause ...
   # TYPE go_gc_duration_seconds summary
   go_gc_duration_seconds{quantile="0"} 6.9965e-05 ...
   ```
2. **非白名单来源 + 伪造 loopback 头（白名单外，TCP 对端为 bridge IP）**：用 `alpine:3.21` 在 `wp-r1-e01-20261229_e01_net` 网络中以原始 `nc` 发送带伪造头的 HTTP 请求到 API 容器 IP `172.18.0.5:8080`（容器看到的 TCP 对端是临时容器的 bridge IP，非 `127.0.0.1`）：
   ```http
   GET /api/v1/metrics HTTP/1.1
   X-Forwarded-For: 127.0.0.1
   X-Real-IP: 127.0.0.1
   ```
   真实返回：
   ```text
   HTTP/1.1 403 Forbidden
   Content-Type: application/json; charset=utf-8
   Content-Length: 112

   {"code":"FORBIDDEN","message":"指标端点不允许访问","request_id":"934989b1-ccf2-479f-81cc-cacd31a4a842"}
   ```
3. **宿主机映射端口与笔记本 SSH 隧道来源（`docker-proxy` 使容器看到的 TCP 对端为网关 `172.18.0.1`，同样非白名单）**：
   - 宿主机 `curl http://127.0.0.1:18080/api/v1/metrics` → **403** `{"code":"FORBIDDEN","message":"指标端点不允许访问",...}`。
   - 笔记本通过 `ssh -L 127.0.0.1:28080:127.0.0.1:18080` 访问 `http://127.0.0.1:28080/api/v1/metrics` → **403 `FORBIDDEN`**（最终验证 `ssh-tunnel-positive-check.json` 实测记录）。
   - 交叉对照官方交付包自检：`envctl.sh check` 内嵌的 `check_surface.py local` 输出：
     ```json
     "/api/v1/metrics_from_host_loopback": {
       "status": 403,
       "note": "403 为预期（IPAllowlist 用 TCP RemoteIP 而非 XFF）；若 200 需确认对端确为本机回环"
     }
     ```
     并输出 `LOCAL_SURFACE_PASS`。
4. **配置核对**：api 容器 `METRICS_ALLOW_CIDRS=127.0.0.1/32,::1/128`（不含 `*`，仅回环两个 CIDR）；宿主机非回环网卡 IP `172.19.1.47:18080` 网络层不可达（端口只绑 `127.0.0.1`）。metrics 对外暴露面与来源校验均符合安全目标。判据中的「loopback 200」在真实 TCP loopback（容器内 `127.0.0.1`）严格成立，宿主机映射/隧道连接的 TCP 对端实测是非回环网关，按同一判据「非白名单来源 403」处理完全自洽（与交付包 `check_surface.py` 判据一致）。

**(B) 无密钥与种子泄露检查 —— PASS**

1. **配置与引导面**：`runtime.env` 0600、父目录 0700；`JWT_SECRET`/`ENCRYPTION_KEY`/`POSTGRES_PASSWORD`/`REDIS_PASSWORD` 为 ≥32 位纯 hex 随机值，两个引导密码为 32 位随机 hex（非 `root`、`password8` 等弱口令）；`BOOTSTRAP_FORCE_PASSWORD_CHANGE=true`，实测首登未改密访问业务接口返回 **403 `AUTH_007`**（生产首登强制改密拦截真实生效）；`seed_dev.sql` 未注入。
2. **密钥不回显、密文落库**：创建模型服务时 API 响应仅返回 `has_key:true`、无 `api_key` 字段明文；DB 列 `api_key_enc`（`bytea`）为 AES-GCM 密文，不含明文 hex。
3. **QA 对 `Ops` 已提交证据的独立复核（不采信运维自报扫描）**：QA 在本地 PR #35 worktree 内：
   - 重新计算 `deploy/test/evidence/20261229-cloud-e01/SHA256SUMS.txt` 所列文件哈希：**`entries=26, ok=26, bad=[]`**（清单 26 项全部与文件实际 SHA-256 一致）；
   - 通过 SSH 在内存中读取线上 `runtime.env` 的真实密钥值（不落地、不打印），对 `deploy/test/` 全部文件和 `docs/runbook/*e01*` 共 **43 个已提交文件**做逐字节扫描：`files_scanned=43, secret_hits=0`。
4. **QA 私有验收证据自扫**：封存前对服务器 `/root/e01-qa-acceptance-20261229/` 的 **46 个文件**做同样真实密钥逐字节扫描并额外做 JWT 三段格式正则扫描：`resident_secret_hits=0`、`jwt_like_files=[]`。本公开报告写完后亦执行了同样的真实密钥值全文扫描（0 命中，见提交前检查）。

---

#### 5.2.8 `ENV-08` 非部署人 ≤20 分钟干净环境可重复重建 —— PASS（执行人：QA）

**(A) 独立性与重建方式（严格照交接 README 方式 B）**

- **执行人**：QA 本人从笔记本发起并计时，未请 `Ops` 代跑或口头指导（求助 0 次）。`Ops` 没有参与本次计时过程。
- **严格按交接文档路径**：采用 `deploy/test/README.md` §3 **方式 B（小内存云机首选）**——笔记本本地交叉编译静态二进制 → 上传到目标机全新预编译目录（含由 `Dockerfile.prebuilt` 原样复制命名的 `Dockerfile`）→ 目标机干净源码根目录依次执行：
  ```bash
  export WP_R1_PROJECT=<本轮全新 project>
  export WP_R1_PREBUILT_CONTEXT=<本轮全新 prebuilt 目录>
  export APK_MIRROR=mirrors.aliyun.com
  # QA 另显式指定本轮独立端口（envctl.sh init 支持的参数）：
  export WP_R1_API_PORT=28180 WP_R1_PG_PORT=28181 WP_R1_REDIS_PORT=28182 WP_R1_MOCK_PORT=28183
  bash deploy/test/scripts/envctl.sh init
  bash deploy/test/scripts/envctl.sh preflight
  bash deploy/test/scripts/envctl.sh up --topology b
  bash deploy/test/scripts/envctl.sh check
  ```
  全部在隔离的干净 `env -i`（仅保留 `PATH`、`HOME` 及上述显式变量）下运行，未携带任何隐藏 shell 环境或 Ops `runtime.env`；状态目录使用 `envctl.sh` 默认的 `~/.local/state/woodpecker-r1/<新project>/`（与常驻目录不同子目录），清理后已删除。
- **干净性核验（非只新建个空文件夹名义干净）**：
  - 本地构建目录：全新创建，由 `git archive --format=tar.gz 659b464` 解出（**不含 `.git`、不含 `.env`、不含 `node_modules`、不含 `web/dist`，`internal/web/dist` 仅 `.gitkeep`**，QA 脚本逐项 `assert` 通过）；`npm ci && npm run build`、`go run scripts/embed_web.go`、`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '-s -w'` 均在该目录内从头执行。
  - 目标机目录：全新 `/tmp/e01-qa-rebuild-<唯一时间戳>`（`0700`），目标 `<src>` 再次由上传的原始 `git archive` tar.gz 现场解包（在计时内完成），**不使用 `/opt/wp-r1-e01/src`，也不复用 `/opt/wp-r1-e01/prebuilt` 的 `Ops` 二进制**。`woodpecker`、`mock-llm` 使用 QA 本地编译产物（SHA-256 上传前后比对一致，`Dockerfile` 与 `src/deploy/test/Dockerfile.prebuilt` 字节一致断言通过）。
  - 全新 project（`wp-r1-rebuild-12291603`、`wp-r1-rebuild-12291616`，均匹配 `envctl` 的 `^wp-r1-[a-z0-9-]+$` 与 8..40 长度限制）、全新独立高位端口 **`28180/28181/28182/28183`**（与常驻 `18080/15432/16379/19999` 全部不同，且测前验证空闲）、全新数据卷（`wp_r1_rebuild_*` / `wp-r1-rebuild-*_...`）、全新 bridge 网络、全新镜像 tag `<project>-app:e01`、全新随机生成 `0600 runtime.env` 与全新随机密钥、全新 `APP_DB`/`IT_DB`（实测分别为 `wp_r1_rebuild_12291603_app_test` / `_it_test` 和 `wp_r1_rebuild_12291616_app_test` / `_it_test`）。
- **错峰硬约束（1.6 GiB 机器绝不同时压两套）**：
  - 笔记本本地 `npm ci`/`npm run build`/Go 交叉编译只消耗**笔记本 CPU/内存**，不占云机 CPU；上传仅网络与磁盘写入。
  - QA 在远端脚本里、**执行 `envctl.sh up --topology b` 拉起任何 QA 容器之前**，先对常驻 5 个容器执行 `docker stop -t 30` 并用 `docker ps -q --filter label=com.docker.compose.project=wp-r1-e01-20261229` 验证结果为空列表（`verified_running=0`）。
  - QA 栈运行、冒烟、外部探测及正向对照期间常驻 5 容器始终保持停止，**从不存在两套完整栈同时运行**；QA 清理完成后才按 runbook 恢复常驻。
  - 内存实测：QA 启动前宿主机 `available=1034 MiB`（Run A）/`1026 MiB`（Run B）；QA 五容器全部起来后 `available=841 MiB`（Run A）/`847 MiB`（Run B），**swap 使用全程 `0 MiB`**，各容器 `OOMKilled=false`。这直接验证了 §1 小内存分阶段启动 + cgroup 限额设计的有效性。

**(B) 计时结果（同时给出三种口径，无一超过 1200s）**

计时方法说明：报告模板给的是目标机 epoch 差，但委托与 README 方式 B 的完整重建还包括笔记本交叉编译与上传。为避免混用两台机器时钟误差，QA 用**单一笔记本单调时钟 `time.monotonic()`**（读取远端实时逐行输出的里程碑行时打点）测「主计时」，另用**服务器本地单调时钟/epoch** 测「服务器干净目录段计时」。

| 轮次与 project | 计时口径 | 起点 | 到 `healthz`/`readyz` 就绪 | 到完整核心冒烟完成（§4.7 终点） | 是否 ≤1200s |
|---|---|---|---|---|---|
| **Run A**：`wp-r1-rebuild-12291603` | **主计时（笔记本单调时钟，含干净解包+`npm ci`+前端 build+embed+Go 交叉编译+上传+停常驻+目标 init/up/check+全链冒烟）** | `2026-12-29T16:03:23+08:00`（本地全新干净目录开始创建前） | **`367.20s`**（6 分 07 秒） | **`371.28s`**（6 分 11 秒；`ELAPSED` 秒级显示同值） | **PASS**（仅为上限的 30.9%） |
| 同上 Run A | 服务器干净目录段计时（服务器本地时钟，从远端全新 `<src>` 解包前到完成） | 远端 `REMOTE_CLEAN_START`（`16:08:56` 前后） | **`34s`**（精确 `34.23s`） | **`38s`**（精确 `38.31s`） | **PASS** |
| **Run B**：`wp-r1-rebuild-12291616`（可重复性第 2 轮；触发经过披露见 §2.4.4 第 3 条） | **主计时（同口径，本地全新目录从零解包开始，笔记本 Go/npm 热缓存）** | `2026-12-29T16:16:07+08:00` | **`121.08s`**（2 分 01 秒） | **`125.26s`**（2 分 05 秒） | **PASS**（仅为上限的 10.4%） |
| 同上 Run B | 服务器干净目录段计时 | 远端 `REMOTE_CLEAN_START`（`16:17:40` 前后） | **`29s`**（精确 `28.09s`） | **`33s`**（精确 `32.26s`） | **PASS** |

细分阶段实测耗时（真实工具返回）：
- Run A 本地段：`npm ci` **126.64s** → `npm run build` **94.76s** → `go run scripts/embed_web.go` **9.81s** → `go build ./cmd/server` **34.48s** + `go build ./cmd/mock-llm` **9.33s**（交叉编译累计完成于主计时 `302.59s`，上传完成于 `329.80s`）；服务器 `init` **0.17s**、`preflight` **0.07s**、`up --topology b` **30.19s**（分 4 阶段构建一次共享镜像→PG 健康→Redis+mock 健康→预建 `IT_DB` 及扩展→API 迁移并健康→Worker）、`check` **0.66s**。
- Run B 本地段（热缓存）：`npm ci` **21.41s**、`build` **23.97s**、`embed` **3.28s**、Go 两二进制 **6.03s + 1.66s**（交叉编译完成于 `64.94s`，上传完成于 `91.44s`）；服务器 `up` **24.27s**。
- **缓存透明度声明**：两轮干净目录、源码快照、project、端口、卷、网络、镜像 tag、`runtime.env` 与密钥均为全新；运行环境已有 Docker Engine、基础镜像 `alpine:3.21`（`BuildKit` 复用了相同 `APK_MIRROR` 的 `apk add` 指令层缓存）以及笔记本 Go module/build 缓存与 npm 缓存。报告「主计时」已经把 `npm ci` 和 Go build 完整算在内（Run A 依然只花 371.28s），不存在把跨机编译藏在计时外的情况。

**(C) 重建后核心冒烟（§4.7 要求全链路，两轮完全一致通过）**

两轮在 QA 新实例 `http://127.0.0.1:28180` 上跑通的完整业务链（非仅探针活着）：
```text
第 1 轮 Run A：
  SMOKE_STEP bootstrap_login_force_change_ok AUTH_007_gate_ok=True
    （tenantadmin_init 用新实例 0600 密码登录 200 must_change_password=true → 未改密访问 /kbs 返回 403 AUTH_007 → 改密成功签发新 token）
  SMOKE_STEP model_service_and_chat_embedding_entries_ok {"chat": "ok", "embedding": "ok"}
    （建模型服务 base_url=http://mock-llm:9999/v1 + 随机 api_key（AES-GCM 加密落库）→ 建 chat=mock-chat 默认条目与 embedding=mock-embedding(1024d) 默认条目 → /test 连通均为 ok）
  SMOKE_STEP upload_accepted kb_id=1 doc_id=1 initial_status=pending rejected=0
    （建私有 KB → multipart 字段 files[] 上传 .md 文件，含唯一标记 qaR1E01RebuildToken...，返回 201，rejected=0）
  SMOKE_STEP document_ready seconds=3.01        （轮询文档详情至 status="ready"）
  检索 GET /api/v1/kbs/1/search?q=<唯一标记> → HTTP 200，total=1，matched_doc_items=1，marker_in_content=true
  服务器段计时：SERVER_REBUILD_READY ELAPSED_SECONDS=34 → SERVER_REBUILD_SMOKE_DONE ELAPSED_SECONDS=38（smoke_s=4.08）
  笔记本主计时：MASTER_TIMER_QA_READY elapsed_s=367.2 → MASTER_TIMER_QA_SMOKE_DONE elapsed_s=371.28 budget_s=1200 pass=True

第 2 轮 Run B（相同全新流程）：
  SMOKE_STEP bootstrap_login_force_change_ok AUTH_007_gate_ok=True
  SMOKE_STEP model_service_and_chat_embedding_entries_ok {"chat": "ok", "embedding": "ok"}
  SMOKE_STEP upload_accepted kb_id=1 doc_id=1 initial_status=pending rejected=0
  SMOKE_STEP document_ready seconds=3.01
  检索命中：{"http_status": 200, "total": 1, "matched_doc_items": 1, "marker_in_content": true}
  服务器段：到 ready 28.09s（整秒 29）、到冒烟完成 32.26s（整秒 33）、smoke_s=4.17、up=24.27s
  笔记本主计时：到 ready 121.08s、到冒烟完成 125.26s（≤1200s PASS）

QA 新栈运行期间从笔记本外部探测 QA 端口（两轮一致）：
  control 22 OPEN_TCP（SSH banner），QA 端口 28180–28183 与常驻端口 18080/15432/16379/19999 全部 TIMEOUT_BLOCKED
  open_non22=[]，pass=True
```

注：QA 在重建流程内还想顺带对新 QA 栈做额外 `ENV-03` 正向对照容器，因使用了模板默认的越界 `REDIS_DB=57` 而在该附加子断言上超时（随后独立用合法 DB 11 已重测通过，见 §5.2.3）。该附加步骤发生在 **`MILESTONE_SMOKE_DONE` 之后**，不计入也不影响上述 `ENV-08` 重建与核心冒烟计时与结论。

**(D) 清理与常驻环境恢复核对（按交接文档安全命令，严禁 prune）**

两轮清理均严格使用：
```bash
WP_R1_PROJECT=<本轮QA-project> bash deploy/test/scripts/envctl.sh down \
  --volumes --purge-secrets --confirm-project <本轮QA-project>
docker image rm <本轮QA-project>-app:e01     # 只删本 QA project 专属镜像 tag，从不运行 docker system/volume/image prune
```
真实核对结果（两轮一致，`qa_resources_zero: true`）：
- QA 项目 label 下残留容器数 **0**、残留卷数 **0**、残留网络数 **0**；QA 的 `runtime.env` 文件不存在、QA 专属状态目录不存在、QA 专属镜像 tag 已删除（`docker image inspect` 返回非 0）；远端临时干净目录 `/tmp/e01-qa-rebuild-*` 已删除，本地干净构建目录亦已删除。收尾全局 `docker ps -a` / `docker volume ls` 只剩常驻 `wp-r1-e01-20261229` 的 5 容器和 3 卷（`bridge/host/none` 为 Docker 内建网络）。`/tmp` 无 QA 脚本或构建残留，笔记本无残留 SSH 隧道进程（`ssh -N` 数量为 0）。

常驻恢复（严格按 runbook §6.1 官方命令 `envctl.sh preflight`、`up --topology b`、`check`，均在干净 `env -i` 下运行）两轮真实返回均为 `rc=0`（恢复 `up` 约 23s，`check` 约 0.6s，`LOCAL_SURFACE_PASS`），恢复后 QA 逐项复核（含最后一轮 `16:23` 独立快照）：
```text
运行容器（5/5 running，OOMKilled 全部 false）：
  api Up (healthy)，worker Up（按设计无 healthcheck），postgres/redis/mock-llm Up (healthy)
  3 个应用容器实际引用 image_id 仍为原 sha256:f2322650b696...（PG 5b07d56d...、Redis 2f66de68... 不变）
健康与访问：/api/v1/readyz = 200 {"db":"up","redis":"up","status":"ok"}；笔记本经 SSH 隧道 healthz/readyz/SPA/mock 全通
数据与配置完整性：
  volumes 集合与重建前完全一致（3 个常驻卷名不变）
  runtime.env SHA-256 与重建前完全一致（d252a8ffa936...2a27，脚本内比对 runtime_env_sha256_unchanged=true，mtime 仍为 15:13:13）
  容器内 /usr/local/bin/woodpecker SHA-256 仍为 3121f7d962...（woodpecker_binary_sha256_unchanged=true）
  APP_DB 库名、users=2、model_services=0、model_entries=0 均恢复初始状态；Redis INFO keyspace 为 db0:keys=3（未变）
  卡面密码 tenantadmin_init 登录 = HTTP 200 且 must_change_password=true（card_password_login_ok=true，ENV-05 未影响共享登录桶）
Ops 文件未动：/opt/wp-r1-e01/src 566/566 与 PR35 blob 归一化一致；/opt/wp-r1-e01/prebuilt 两个二进制 SHA-256 不变
```
（关于 tag ID 重指向与 `image_id_unchanged=false` 的解释见 `E01-OBS-05`：变化的是 build 后 tag 指向的新镜像元数据 ID，容器实际使用的原镜像与其中二进制、数据卷、配置全部字节未变。）

---

### 5.3 验收后正式签字

- **最终独立验收结论**：**PASS（8 PASS / 0 FAIL / 0 BLOCKED，8/8 全部通过）**。`ENV-01`、`ENV-02`、`ENV-03`、`ENV-05`、`ENV-06`、`ENV-07`、`ENV-08` 均由 QA 亲自实测 PASS；`ENV-04` 的外部端口、回环绑定、SSH 隧道及**轻量应用服务器防火墙规则**子项均已核验通过（v2.1 已纠正 v2.0 将本产品误按 ECS 安全组口径取证的问题，不再引用 ECS 安全组 API/CLI）。原阻塞项 `E01-BLK-SG` 已关闭，门禁阻塞清零，满足「8 大项全部 PASS 方可签署环境放行」的门禁条件。
- **测试工程师（`QA`）验收结论签字（已签署 —— 对独立验收执行与逐项结论真实性负责）**：
  - 签署人：测试工程师（QA，`🧊Cold🧊` 团队测试 Agent；电子签署标识 `QA-Independent-Acceptance-Agent/session-20261229-e01`）
  - 签署时间：首轮 `2026-12-29T16:31:30+08:00`；v2.1 `ENV-04` 复核与终版结论签署 `2026-12-29T17:41:29+08:00`（Asia/Shanghai，UTC+8）
  - 签署范围与承诺：`ENV-01`–`ENV-08` 结论真实、无运维测试结论替代实测（`ENV-04` 控制台截图为 owner 截图提供，QA 独立目视核验原图每行规则与分页总数、核对哈希并用本人外部复探与宿主机现场状态交叉验证）；无私钥/PAT/密码泄露。私有证据位于 `/root/e01-qa-acceptance-20261229/`：原 47 文件清单（未改动，`sha256sum -c` 47/47 OK）SHA-256 = `a91b7e55939ff6b1493bd005ca74eb311faf42423a47dd3cc74b065a0a440f15`；v2.1 补充清单 `firewall-supplement-20261229/SHA256SUMS.txt`（6/6 OK）SHA-256 = `50fd1f17ee90286e67d5242036b890ca56f2a4fa8330fe9def9a0800cfb8ae16`。
  - **勾选状态**：☑ **验收记录与结论确认签字（已签署）**　☑ **环境全量放行（已签署）**
- **环境全量放行签字（已签署）**：
  - **签署结论：通过，准予 `47.108.65.68` 上 R1 `E-01` 隔离测试环境（project `wp-r1-e01-20261229`）全量放行，投入 R1 后续集成 / E2E 测试使用。**
  - 签署人：测试工程师（QA，`QA-Independent-Acceptance-Agent/session-20261229-e01`）；签署时间：`2026-12-29T17:41:29+08:00`（Asia/Shanghai，UTC+8）
  - 附带非阻塞风险提醒（不影响放行，建议 owner/Ops 后续按窗口收敛）：`E01-OBS-07`（`22` 对 `0.0.0.0/0` 放行，已确认 `passwordauthentication no` 仅密钥认证；`80/443` 云防火墙已放行但当前无监听且 UFW 未放行，未来若启用 80/443 公网服务需知悉其立即对外暴露）。
- **架构师安全端口与代理抽查（`Arc`）签字**：`<待 Arc 本人抽查签署，QA 不代签>`　日期：`<待填>`
- **运维交接负责人（`Ops`）确认**：`<待 Ops 确认交接文档补强项（含 E01-OBS-07 非阻塞风险建议）与交接事实>`　日期：`<待填>`
- **PMO M0 环境门关闭记录**：`<QA 侧环境验收与环境放行已签署通过（8/8 PASS）；建议 Pmo 据本报告登记 M0 环境门第⑤项验收通过并按团队流程办理关闭，链接/纪要编号由 Pmo 填写>`

## 6. 给 Ops 的交接卡质量检查清单（原标准保留）与 2026-12-29 实测预检结果

为帮助运维同事在 D2 12:00 一次交付合格，Qa 在验收前将按下面 10 条快速预检交接卡（任一缺失都会在 12:30 前一次性汇总反馈给 Ops 补齐，不零散挤牙膏）：

1. 明确写出主用（`本机 Docker` 还是 `47.108.65.68`）与备用路径选择及理由（D1 18:00 勘察结论链接）。
2. `COMPOSE_PROJECT_NAME` 匹配 `^wp-r1-[a-zA-Z0-9_-]+$`，无固定 `container_name`，与既有 `woodpecker-pg`/`woodpecker-redis` 及云机既有服务（含 80/443 的 `rick-c173.me` 业务）完全隔离。
3. 写明拓扑类型（A：容器 PG/Redis + 宿主机二进制；B：容器化后端）与全部端口表（容器内端口、宿主发布端口、绑定 IP），特别说明**拓扑 A 下 `:APP_PORT` 绑定全网卡时的云平台防火墙（轻量应用服务器防火墙）与宿主机防火墙回环防护手段**。
4. 提供一键启动、一键重建、一键清理三条命令（支持通过 `COMPOSE_PROJECT_NAME` 和端口环境变量指定新实例，清理命令**自带 project/label 校验**、绝不碰非 `wp-r1-*` 资源）。
5. 提供 0600 权限的受限凭据文件位置说明（`DATABASE_URL`、管理员账号密码、`JWT_SECRET`/`ENCRYPTION_KEY` 安全注入方式），不在公开 Git/Issue/聊天记录中贴明文。
6. 明确声明两个独立数据库：**联调服务库 `DB_app`（含 `_test`）** 与 **Go 集成测试专用库 `DB_it`（含 `_test`）**，且 superuser 已在两个库预先建好 `vector`、`pg_trgm` 扩展、测试角色对 `DB_it` 有 `CREATE SCHEMA` 权限（E-02 `scratchDSN` 依赖）。
7. 明确 `TEST_DSN` 为合法 URL 形式（`postgres://...`，不是裸 key=value DSN 或纯库名——`migrate_it_test.go:41–43` 遇到非 URL 会 skip 触发守门失败）且宿主机装有 `git`（`fetch_git_http_test.go` 依赖）。
8. 写明 `TRUSTED_PROXIES`、`FETCH_ALLOW_CIDRS`、`METRICS_ALLOW_CIDRS`、`PUBLIC_RATE_LIMIT_PER_MIN`、`QUERY_REWRITE_ENABLED` 的生效值；直连实例 `TRUSTED_PROXIES` 必须为空。
9. 提供已验证可登录执行 `docker` / `ss` / `psql`（若 Qa 远程 SSH 验收）的访问方式（SSH 用户、密钥或隧道命令示例），并写明管理员首登改密状态（避免 Qa 用初始口令登录后卡在 `AUTH_07`，也避免 Qa 误改共享口令）。
10. 若部署了 mock-llm：写明 mock 的 OpenAI `base_url`（带 `/v1`）、容器内/宿主机不同访问地址，以及（E-03 合入后）`/_test/stats` 与 `/_test/reset` 的 loopback 访问方式（若 E-01 阶段尚未部署 mock，写明计划中 mock 接入窗口不晚于 D3 E-04 联调前，并把该项标为 `ENV-MOCK-EXT` 跟踪，不阻塞纯 API/环境安全验收但阻塞 E-04 共享环境跑通）。

---

### 6.1 2026-12-29 QA 对实际交接物的 10 条预检结果（实测核对，非纸面推测）

> 上方 10 条为验收前标准（保留原文）。下方是 QA 对照 PR #35 实际交付文档（`deploy/test/README.md`、`docs/runbook/e01-cloud-test-env-runbook.md`）与服务器实际环境核对的结果。

| 序号 | 核对结果 | QA 实测说明 |
|---|---|---|
| 1 主用/备用与拓扑选择 | **基本具备（小缺口不阻塞）** | runbook §1 明确主用为云机 `47.108.65.68` 拓扑 B 与选型背景（公网云机禁拓扑 A）；未单列“本机 Docker 备用路径”切换说明，但 README §3 同时给出拓扑 B 通用方式 A/B 且支持任意 Docker 主机 |
| 2 project 命名与无固定容器名、与既有服务隔离 | **符合** | `wp-r1-e01-20261229` 匹配命名规则，无 `name`/`container_name`，默认 `COMPOSE_PROJECT_NAME` 被 `-p` 显式覆盖；80/443 旧业务已在授权清机后移除，外部实测不可达 |
| 3 拓扑类型与端口/绑定表 | **符合** | README §1 与 runbook §1 明确拓扑 B、容器端口与宿主回环高位端口、worker 不映射端口，拓扑 A 风险有红字警示 |
| 4 一键启动/重建/清理三命令与 project 隔离 | **符合（变量表可补强）** | `envctl.sh init/preflight/up/down` 完整可用（QA 实测 `up`/`check`/`down` 全通过，`down` 二次确认护栏拒绝缺参/错参）；支持 `WP_R1_PROJECT` 与 `WP_R1_*_PORT` 环境变量覆盖，但 README §3 命令块未直接列出 4 个端口变量名（`E01-OBS-03`） |
| 5 0600 受限凭据路径与密钥注入 | **符合** | `runtime.env` 为 `0600 root:root`（父目录 `0700`），openssl 生成 hex 强密钥，`envctl.sh` `init` 拒绝覆盖已有密钥文件（QA 实测 rc=3）；公开文件 0 明文泄露 |
| 6 双库 `_test` 分离、预建扩展与权限 | **符合（角色权限加固建议）** | `APP_DB` 与 `IT_DB` 分库且均含 `_test`、`vector`/`pg_trgm` 已预建，`IT_DB` 迁移与清表实测可用；附注测试用户为镜像初始 superuser（`E01-OBS-04`） |
| 7 `TEST_DSN` URL 形式与宿主机 `git` | **符合（变量以公式给出）** | runbook §5 给出合法 `postgres://...` URL 形式的 `export TEST_DSN=...` 命令（QA 按该 URL 实测连接真 PG 跑 `go test -tags=integration` 成功，非裸 key=value 或纯库名）；宿主机 `git version 2.43.0` 已装；`TEST_DSN` 未预写进 `runtime.env`（见 `E01-OBS-03`） |
| 8 代理/出站/metrics/限流/重写变量生效值 | **符合** | `TRUSTED_PROXIES=""`、`FETCH_ALLOW_CIDRS=""`、`METRICS_ALLOW_CIDRS=127.0.0.1/32,::1/128`、`PUBLIC_RATE_LIMIT_PER_MIN=60`、`QUERY_REWRITE_ENABLED=false` 均经容器 inspect 核实并实测 |
| 9 SSH 执行与首登改密状态说明 | **符合** | `root@47.108.65.68` 免密 SSH 可执行 `docker`/`ss`/`psql`（容器内）；runbook §2.1 明确首登强制改密、`runtime.env` 存初始密码；QA 实测 `AUTH_007` 首登拦截与改密生效，且测后已将共享卡面密码哈希和首登状态精确复原 |
| 10 mock OpenAI 地址与管理端点 | **数据面符合；E-03 管理端点不在本基线（按原规则不阻塞 ENV-01–08）** | mock 已部署，`http://mock-llm:9999/v1`（容器网）与 `127.0.0.1:19999/v1`（宿主回环）均可达（QA 实测 `/healthz` 与 `/v1/embeddings` 200）；当前 `internal/mockllm` 尚无 E-03 的 `/_test/stats`、`/_test/reset`（属 E-03 后续合入范围，按本条原始豁免约定不阻塞本次环境安全验收） |
