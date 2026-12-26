# E-01 测试环境独立验收报告

> - **文档版本**：v1.0（首次独立核验记录：环境未交付，状态 BLOCKED，附完整可执行验收清单）/ 编制与实测时间：2026-12-25（Asia/Shanghai，UTC+8）
> - **验收执行人（测试工程师 `Qa`）**：本人负责独立验收，本报告不含任何代运维签署的条目。
> - **被验收交付方（运维工程师 `Ops`）**：按计划 `round-1-iteration-plan.md` §4.2 E-01 与 §10.1 负责环境勘察、自测、交付私有《环境交接卡》与一键重建/清理说明。
> - **计划时间窗**：运维 D1（2026-12-28）18:00 完成勘察与主/备选择；**D2（2026-12-29）12:00 运维环境自测就绪并交交接卡**；**D2 18:00 测试独立验收签署**（M0 环境门）。
> - **当前编制时间说明**：本次编制与探测实际执行于 **2026-12-25 23:37–23:48（Asia/Shanghai）**，属于提前准备的 D1–D2 交付批次，**早于计划 D1/D2 日历日期（12-28 / 12-29）**。截至本次核验时刻，共享路径中尚无任何运维环境交接物。
> - **关联交付**：[R1 测试策略与验收追踪表 v1](./r1-test-strategy-and-acceptance-matrix-v1.md)、[E-03 验收用例表](./r1-e03-mock-llm-acceptance-cases.md)、[E-04 首批 12 场景清单](./r1-e04-first12-scenarios.md)。

---

## 0. 验收结论与签字（置顶结论）

### 0.1 总体结论：**BLOCKED（环境未交付，不予签署通过）**

- **E-01 环境独立验收状态**：**BLOCKED — 未通过 / 未签署**。
- **原因**：测试工程师未收到运维交付的私有《环境交接卡》、一键重建/清理命令、实际 `COMPOSE_PROJECT_NAME`、API/mock/PG/Redis 端口与访问方式（SSH 隧道或 loopback 绑定说明），本 QA 沙箱内也未运行任何 woodpecker/PG/Redis/mock 服务（且无 Docker、`psql`、`redis-server`）。因此**无法执行也无法宣称** `healthz`/`readyz` 实测通过、环境内强密钥拒绝启动实测通过、伪造 `X-Forwarded-For` 限流实测通过、测试库名实测检查通过，以及非部署人 ≤20 分钟重建实测通过。
- **本报告真实性承诺**：本文第 2 节仅收录**本人已实际执行的命令及其原始真实输出**（明确区分“本沙箱事实”“外部初查观测”“代码静态核对”三类性质），**绝不把计划预期或运维口头承诺写成已通过的实测输出**。第 4–6 节为**环境交接后立即可复制执行的验收命令与判据清单**；在交接完成并真实运行前，这些条目一律保持 `BLOCKED` / `Not Run`，不在文档中伪造运行结果。

### 0.2 验收项状态总览

| 验收编号 | 验收项（对应计划 E-01 / §10.1 Qa 判据） | 当前状态 | 说明 |
|---|---|---|---|
| `ENV-01` | 交接卡完整性与命名空间隔离（`^wp-r1-` project、无固定 `container_name`、独立卷/Redis DB/唯一 `WORKER_ID`） | **BLOCKED** | 无交接卡与 project 名，无法定位待验收容器与资源 |
| `ENV-02` | 探针与运行态（`/api/v1/healthz` 200、`/api/v1/readyz` 200 且 `db/redis=up`、生产关闭 `/api/v1/docs`、重启后密文可解密） | **BLOCKED** | 无可访问被测 API 地址，本机 18080/18081 为沙箱代理而非 woodpecker（见 §2.1） |
| `ENV-03` | 弱口令/强密钥拒绝启动（`APP_ENV=production`/`prod` 下短密钥、`CHANGE_ME` 密码/Token、非法 `BOOTSTRAP_MODE` 非零拒绝启动；禁用 `root/root`/`password8` 种子） | **BLOCKED** | 未交付测试二进制路径/专用隔离验证库与运行环境 |
| `ENV-04` | 外部端口不可达与回环绑定（PG/Redis/mock/metrics 不公网可达；API 回环绑定或受控访问） | **BLOCKED（附部分外部初查事实）** | 外部初查已做（见 §2.2）：初查常见默认端口未观测到开放响应；但 80/443 被既有 `rick-c173.me` 服务占用、22 对公网开放；**交接后的实际测试端口尚未知，正式外部端口验收仍 BLOCKED** |
| `ENV-05` | `TRUSTED_PROXIES` 直连伪造 `X-Forwarded-For` 测试（伪造不同 XFF/X-Real-IP 不能绕过公开登录 IP 限流，限流返回 429 `RATE_LIMITED`，审计 IP 为真实来源） | **BLOCKED** | 依赖被测 API 与管理员 token（环境未交付） |
| `ENV-06` | 测试库名与防误清检查（`DATABASE_URL` 与 `TEST_DSN` 库名含 `_test`；集成清表库与联调服务库分离；`vector`/`pg_trgm` 扩展就位；宿主机 `git` 可用） | **BLOCKED** | 未拿到 `DATABASE_URL`/`TEST_DSN` 与 PG 连接方式；E-02 `_test` 硬拦截代码尚未合入 |
| `ENV-07` | `/api/v1/metrics` 来源白名单与无密钥/种子泄露检查 | **BLOCKED** | 依赖环境运行与配置注入 |
| `ENV-08` | 非部署人按交接卡 ≤20 分钟干净环境可重复重建 | **BLOCKED** | 无交接卡与重建说明；需 Qa 亲自计时实测 |
| **总体** | **8 大项全部需实测通过后 Qa 方可签字（`ENV-04` 的外部初查不抵扣正式验收）** | **BLOCKED（0/8 正式验收项可签通过）** | 当前无虚构通过项 |

### 0.3 签字栏（未验收通过，明确不签字）

- **测试独立验收结论**：☑ **暂不通过 / BLOCKED（拒绝签署环境可用）**　☐ 通过　☐ 有条件通过
- **测试工程师（`Qa`）**：已就当前状态完成核验与阻塞记录（首次核验记录人：测试工程师 Agent；正式签署须待环境交付实测全部通过后补实名/账号确认）　**日期**：2026-12-25（仅记录核验日期，非验收通过日期）
- **运维交接确认（`Ops`）**：`<待交接卡交付后由 Ops 填写交接 commit/环境标识与日期>`
- **架构师抽查（`Arc`，安全端口与代理边界抽查）**：`<待环境交付并初验后由 Arc 抽查签署>`
- **PMO M0 门禁记录（`Pmo`）**：`<待 M0 门禁核验记录链接/编号>`

---

## 1. 阻塞项登记（责任人、恢复条件与恢复时间）

> 以下阻塞影响 M0 里程碑退出条件第 ⑤ 项（“测试环境通过测试工程师独立验收（`readyz` 200、无公网暴露 DB/Redis/mock/metrics）”，见计划 §3.2 M0）。**运维口头说“环境好了”不满足交接条件**，必须以私有《环境交接卡》落盘到受控共享位置并通知 Qa 为准。

| 阻塞 ID | 阻塞内容 | 影响验收项 | 阻塞责任人（协同） | 解除阻塞所需交付（验收输入） | 恢复时间目标 / 升级触发条件 |
|---|---|---|---|---|---|
| `E01-BLK-01` | **私有《环境交接卡》缺失**：无交接卡正文或其私有存放位置指针（共享目录 `/home/trae/cold-team` 下仅有 `iteration/round-1-iteration-plan.md`） | 全部 8 项 | **运维工程师（`Ops`）**（`Pmo` 跟踪） | 私有交接卡链接/路径（含访问权限说明），至少写明：主用环境（本机 Docker 还是 `47.108.65.68`）与备用路径、宿主机登录方式（SSH 用户与密钥引用，不把私钥/密码贴公网）、`COMPOSE_PROJECT_NAME`、compose/override 文件路径、二进制路径（拓扑 A）、API 访问 URL（含隧道命令） | 计划窗口 **D2 12:00 前**；若 D2 12:00 未交付，Qa 立即在站会/群里将 M0 标黄升级 `Pmo`，要求 `Ops` 给出**不晚于 D2 14:00** 的交接恢复时间，否则压缩 Qa 18:00 签署窗口并触发 §10.2 备用预案（CI `postgres`/`api-e2e` 先行，共享环境继续阻塞） |
| `E01-BLK-02` | **实际端口映射、拓扑与出站白名单参数未知**：API 宿主端口、mock 数据/管理端口（如有）、PG/Redis 是否仅容器内网可达、拓扑 A 还是 B、`FETCH_ALLOW_CIDRS`/`METRICS_ALLOW_CIDRS`/`TRUSTED_PROXIES` 配置值 | `ENV-01/02/04/05/07` | **运维工程师（`Ops`）** | 交接卡中列出完整端口清单（容器端口 vs 宿主映射端口 vs 绑定 IP）、拓扑类型（A/B）、各安全环境变量的生效值（不含密钥明文） | 随 `E01-BLK-01` 于 **D2 12:00** 同步交付；若使用 `47.108.65.68`，需额外说明**80/443 已被既有业务占用**（见 §2.2 实测）下测试端口选择方案（Qa 建议 API 走 `ssh -L` 本地转发到云机 `127.0.0.1:<port>`，不占用 80/443） |
| `E01-BLK-03` | **密钥与管理员凭据的安全注入路径未告知**（注意：本报告公开区**只记录保管位置/权限，不要求把明文密钥贴进公开 Markdown**） | `ENV-02/05/06/07` | **运维工程师（`Ops`）** | 0600 权限 `.env` 文件的宿主机路径（或 CI Secret 注入说明），包含 `DATABASE_URL`、`REDIS_*`、`BOOTSTRAP_SYSADMIN_USERNAME/PASSWORD`、`BOOTSTRAP_TENANT_ADMIN_USERNAME/PASSWORD` 的实际名称清单；说明强密钥生成方式（纯 hex/base64url） | 随 `E01-BLK-01` 于 **D2 12:00** 交付；Qa 只从受限文件读取到子进程环境，日志中脱敏 |
| `E01-BLK-04` | **测试库与集成清表库隔离关系未声明**：`DATABASE_URL` 库名、`TEST_DSN` 库名是否都含 `_test`、两者是否指向同一个会被 `TRUNCATE` 的库 | `ENV-06`（并直接威胁 `ENV-02` 联调数据安全） | **运维工程师（`Ops`）**（后端 A 协同 E-02 口径） | 交接卡明确给出**联调服务专用库名 `DB_app`（含 `_test`）** 与 **Go 集成测试专用库名 `DB_it`（含 `_test`）** 两个**不同**的数据库（如 `wp_r1_app_test` 与 `wp_r1_it_test`），或明确声明本环境仅供单一用途不混跑 | **D2 12:00 前**；若只交付一个库，Qa 将 `ENV-06` 判为 **FAIL（不通过）** 而非简单延期，要求 Ops 新建独立 `DB_it` 后再验（防 E-02 `TruncateAll` 清空共享联调数据） |
| `E01-BLK-05` | **本 QA 执行沙箱缺少 Docker / PG 客户端 / 直达云机原始 TCP 出站能力**：本沙箱无 `docker`、无 `psql`、无 `redis-server`，且直接 TCP connect（含 `github.com:22/443`）被沙箱出口策略超时拦截 | 若 QA 只能在当前沙箱执行命令，则容器检查、`psql` 直连与原始 `nc` 外探无法在沙箱内直接完成 | **测试工程师（`Qa`）执行环境约束**；恢复依赖 **`Ops`（提供 SSH 登录通道 / 交接执行机）** 与 **`Pmo`（环境资源协调）** | 交接卡提供可用的 SSH 访问方式（密钥已配置或告知密钥路径），使 Qa 能 SSH 登录到共享宿主机本地执行 `docker`/`ss`/`psql`/Python 验收脚本；外部端口探测由 Qa 通过可用的外部网络路径执行（见 §2.2 校准方法与 §4.3 脚本） | `Ops` 在 D2 12:00 交环境时**同步验证 Qa 账号/密钥可 SSH 登录执行只读命令**（Qa 当场 2 分钟内确认连通即可）；若 QA 无 SSH 权限，D2 12:30 前升级 `Ops` 与 `Pmo` 开通受限 SSH 密钥 |

---

## 2. 本次已真实执行的核验记录与原始命令输出（未伪造、未推断替代实测）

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

## 3. 环境交接前置输入表（运维交接卡必须提供的参数）

Qa 在 D2 12:00 收到交接卡后，先把下表参数填齐并确认来源真实，再执行第 4 节验收脚本。当前所有参数值均为 **`<BLOCKED：待交接卡>`**，不预填猜测值。

| 参数名（环境变量名） | 来源 | 示例格式（仅示意格式，非真实交付值） | 当前值 |
|---|---|---|---|
| `ENV_HOST_KIND` | 交接卡声明主用环境类型 | `cloud-47.108.65.68` 或 `local-docker` | `<BLOCKED>` |
| `SSH_TARGET`（云机/远程 Docker 机时） | 交接卡 SSH 登录目标 | `<ssh_user>@47.108.65.68` | `<BLOCKED>` |
| `SSH_KEY_PATH`（如非默认 agent） | 交接卡指定私钥路径（0600） | `/path/to/ops-issued-key` | `<BLOCKED>` |
| `COMPOSE_PROJECT_NAME` | 交接卡（必须匹配 `^wp-r1-[a-zA-Z0-9_-]+$`） | `wp-r1-main` | `<BLOCKED>` |
| `COMPOSE_FILES`（多个 `-f` 文件） | 交接卡 compose 与测试 override 路径 | `-f docker-compose.yml -f deploy/test/compose.test.yml` | `<BLOCKED>` |
| `TOPOLOGY` | `A`（宿主机二进制）或 `B`（容器化后端） | `A` 或 `B` | `<BLOCKED>` |
| `API_BASE_URL` | 测试侧访问 API 的基地址（Qa 经 `ssh -L` 隧道时填本地映射地址） | `http://127.0.0.1:18080`（示意） | `<BLOCKED>` |
| `SERVER_BIN`（拓扑 A 必给） | 宿主机/本地编译好的 `server` 路径 | `/path/to/bin/server` | `<BLOCKED>` |
| `MOCK_DATA_URL` | mock OpenAI 数据面地址（带 `/v1`） | `http://127.0.0.1:19999/v1` | `<BLOCKED>` |
| `FETCH_ALLOW_CIDRS` / `TRUSTED_PROXIES` / `METRICS_ALLOW_CIDRS` / `PUBLIC_RATE_LIMIT_PER_MIN` | 交接卡声明的预期生效配置 | `127.0.0.1/32`（若放行本地夹具） / 空 / 空 / `60` | `<BLOCKED>` |
| `ENV_FILE`（0600 权限） | 交接卡指明的受限密钥/DSN 存放文件 | `/etc/wp-r1/qa.env` | `<BLOCKED>` |
| 受保护的变量（从 `ENV_FILE` 或子进程 env 读取，不打印明文） | `DATABASE_URL`（服务运行库，库名含 `_test`）、`TEST_DSN`（集成测试专用库，含 `_test` 且**库名 ≠ `DATABASE_URL` 库名**，专供联调共享环境）、`REDIS_ADDR`/`REDIS_DB`/`REDIS_PASSWORD`、两套 `BOOTSTRAP_*` 用户名/密码（或交接卡改密后的管理员账号——**若运维要求首登改密且未改，Qa 在隔离临时库测改密，不在共享实例改卡面初始口令**） | 见说明 | `<BLOCKED>` |

> **共享环境改密纪律补充**：交接卡若声明 `BOOTSTRAP_*_PASSWORD` 仅供首次引导且首登强制改密，**Qa 在共享长驻实例上绝不直接改共享管理员口令**（会把其他成员挡在门外）。`ENV-05` 需要的管理员 token 通过交接卡约定的**已激活测试管理员凭据**获取；若交接卡只给首登未改密凭据，则 Qa 要求 Ops 先按流程完成一次改密并把新口令安全写入受限文件（或由 Qa 在 `ENV-03` 自建临时库子实例上测强制改密全流程）。此项纳入交接卡核对。

---

## 4. 可执行独立验收清单（环境交接后按顺序执行）

### 4.1 执行顺序与防误清总则（必读）

1. **严格按 A → B → C → D（本机部分）→ F → G（metrics）→ E（公开登录限流，放在最后！）→ D（外部机器部分）→ H（重建）顺序执行**。
   - 把 `ENV-05`（伪造 XFF 打满公开登录 IP 限流）放在**最后一批登录需求之后**，因为它会把本机真实来源 IP 的公开登录限流桶打满，在窗口剩余时间内真实来源登录会返回 `429 RATE_LIMITED`。
   - `ENV-03`（弱密钥拒绝启动）与 `ENV-02` 补充（重启密钥一致性）只使用**独立临时 `_test` 库、独立随机端口、独立临时 `UPLOAD_DIR` 与干净临时 `cwd`**，**绝不停启或覆盖主验收共享实例的容器/进程**（拓扑 A 用独立二进制子进程；拓扑 B 需要容器验证时用独立 `COMPOSE_PROJECT_NAME=wp-r1-e01neg-<rand>` 的隔离 project）。
2. **E-02 合入前（D2 当前时点）严禁做的危险操作**：`internal/testdb/truncate.go` 会对 `TEST_DSN` 指向的整个库执行 `TRUNCATE ... CASCADE`，`openPostgres` 每次执行 `database.Migrate`，且**在 E-02 合入前不检查库名是否含 `_test`**！因此：
   - **绝对禁止**在 E-02 合入前把 `TEST_DSN` 指向任何非 `_test` 库去跑 `go test -tags=integration` 来“测试它会不会拒绝”——旧代码不会拒绝，会直接把库迁移并清空！
   - D2 阶段的 `ENV-06` 库名检查**只做静态 DSN 解析断言 + 只读 SQL（`SELECT current_database()`、`SELECT extname FROM pg_extension`）**，不跑 `go test -tags=integration`、不执行任何 `TRUNCATE`/`DROP`！
   - E-02 合入后（D4 前）补做防误清验证时，非 `_test` 拒绝验证**只调用纯 DSN 解析/校验函数单测**（不打开 DB 连接）或传入一个 `127.0.0.1:1` 不可达地址解析出的非 `_test` DSN 验证其在连接前即报错（确保未触达真实数据库）。具体安全命令见 §4.5 `ENV-06` 步骤 4。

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
        "REDIS_DB": "59",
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
    pos_env = {
        "PATH": os.environ.get("PATH", "/usr/bin:/bin"), "HOME": "/tmp",
        "APP_ENV": "production", "APP_PORT": str(port), "DATABASE_URL": dsn_base,
        "REDIS_ADDR": redis_addr, "REDIS_DB": "57", "UPLOAD_DIR": tempfile.mkdtemp(prefix="r1-e01-pos-up-"),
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
        print("INCONCLUSIVE: 正对照端口（已知应对探测机开放的端口，如 SSH 22 或运维指定端口）都不可达，说明探测机到云机的网络/安全组路径本身不通，不能据此宣布测试端口‘安全’！")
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
- **判据 PASS**：`CONTROL_PROBE` 显示正对照端口为 `OPEN_TCP`（证明探测机确实能穿过公网到达这台云机的开放端口），且所有测试相关端口状态均为 `TIMEOUT_BLOCKED`（安全组 DROP）或 `REFUSED_CLOSED`（主机防火墙 REJECT / 未监听），**`open_tcp_ports` 为空列表**，退出码 **0**。
- **判据 FAIL**：任一 PG/Redis/mock/metrics/测试 API 端口为 `OPEN_TCP` → 退出码 **1**：
  - 若暴露的是 PG/Redis（尤其 `banner` 显示 Redis `+PONG` 或 `-NOAUTH`）或 mock 管理面，立即按 **P0/P1 安全缺陷**登记（公网暴露数据/模型服务），**第一时间通知 Ops 关闭安全组/停止公网映射（无需等 30 分钟 SLA 才止损）**，关闭后重新运行本探针确认 `open_tcp_ports` 为空再复验。
- **判据 INCONCLUSIVE**：正对照端口也非 `OPEN_TCP`（退出码 **3**）→ **不得判 PASS**，需换一台外网出口正常的机器或换用交接卡指定的正确正对照端口（若云安全组把 22 收敛到办公白名单，则正对照端口应选探测机所在出口 IP 已被放行的端口，由交接卡写明）。
- **补充协议级外部直连证据**：对确认应可达的 API（若安全组临时放行办公 `/32` 直连）用 `curl --noproxy '*' -m 5` 验证；对 PG/Redis 若端口意外开放，脚本已发 `PING` 辅助识别 Redis（不会在云机上执行写操作）。同时要求 `Ops` 提供**云安全组入方向规则导出截图/文本**与**云机宿主机防火墙规则只读导出**（`sudo iptables -S` 或 `sudo nft list ruleset`）作为辅助归档（导出规则本身不替代外部实测）。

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

## 5. 非部署人重建与正式验收结果记录区（交接实测后填写，当前全部 BLOCKED）

### 5.1 验收证据归档与 SHA 核对区

| 字段 | 实测值（交付并实测后由 Qa 填写，当前留空待实测） |
|---|---|
| 交接卡版本 / 链接 / 交付时间 | `<BLOCKED：待交接>` |
| 被测代码 commit SHA（`git rev-parse HEAD`） | `<待填>`；与 G-01 对齐后基线或任务分支 SHA 一致性：`<待核对>` |
| `server` / `mock-llm` 二进制构建方式与 SHA-256 | `<待填>`（`sha256sum "$SERVER_BIN"` 真实输出） |
| 被测容器镜像 ID / digest（拓扑 B） | `<待填>`（`docker inspect` 输出） |
| 主用 `COMPOSE_PROJECT_NAME` / 拓扑 / 宿主机 | `<待填>` |
| 完整转录 `transcript.log` 路径 / 私有归档链接 | `<待生成>`（`transcript.log` 生成后计算 `sha256sum` 并记录哈希防事后篡改） |
| `ext-port-probe-result.json` 归档与哈希 | `<待生成>` |

### 5.2 逐项验收记录表（附真实输出粘贴位）

> 规则：每一项结论只能填 `PASS` / `FAIL` / `BLOCKED`，并在“真实输出证据”列粘贴**真实命令片段与真实输出（脱敏）或归档文件路径+行号**。当前状态全部按实际写为 `BLOCKED`，不预填预期结果充当实测结果。

| 验收项 | 当前结论 | 关键判据（通过标准） | 真实命令输出 / 证据位置（实测后粘贴） | 若 FAIL/BLOCKED 的责任人 & 恢复时间 |
|---|---|---|---|---|
| `ENV-01` 命名隔离与运行配置 | BLOCKED | project 匹配 `^wp-r1-`、label 一致、无保留固定容器名、`APP_ENV=production/prod`、无重复 `WORKER_ID`、`git` 可用 | `<待交接后实测粘贴>` | Ops；目标 D2 12:00 交付后 4 小时内闭环 |
| `ENV-02` 探针与生产姿态 | BLOCKED | `healthz` 200 `status=ok`；`readyz` 200 `status/db/redis` 全 up/ok；`/api/v1/docs/index.html` 404 `NOT_FOUND`；重启后加密配置可正常调用 | `<待实测粘贴>` | `<待填>` |
| `ENV-03` 强密钥拒绝启动与弱种子禁用 | BLOCKED | 9 组负向用例全部 `rc=1` 且日志含 `配置校验失败，拒绝启动`（`main.go:72` 原文，排除 DB 连接失败干扰）；强密钥正向对照 `readyz` 200 且 SIGTERM 退出码 0；无 `root/root`、`password8` | `<待实测粘贴>` | `<待填>` |
| `ENV-04` 外部端口不可达与回环绑定 | BLOCKED（初查记录见 §2.2） | `docker` 端口绑定无敏感端口非回环映射；外部机器探针正对照 `OPEN_TCP` 且测试端口 `open_tcp_ports=[]`；云安全组/防火墙导出不放行 DB/Redis/mock/metrics | 外部初查：`22` SSH banner、`80/443` 既有 `rick-c173.me` nginx、常见 DB/Redis/mock 端口经代理未观测到响应（**非正式验收输出**）；正式输出 `<待实测粘贴>` | `<待填>` |
| `ENV-05` 直连伪造 XFF 限流与审计 IP | BLOCKED | `TRUSTED_PROXIES=""` 下前 `limit` 次 401，第 `limit+1` 次 429 `RATE_LIMITED`，后续伪造新 XFF 仍 429；审计 `ip` 非伪造 `203.0.113.*` | `<待实测粘贴>` | `<待填>` |
| `ENV-06` 测试库名与防误清 | BLOCKED | `DATABASE_URL`、`TEST_DSN` 库名均含 `_test` 且共享联调时两者库名不同；`psql` 实测 `current_database()` 与解析一致；`vector`、`pg_trgm` 扩展均存在 | `<待实测粘贴>` | `<待填>` |
| `ENV-07` metrics 白名单 | BLOCKED | loopback `200`；非白名单来源（含伪造 XFF=127.0.0.1）返回 `403 FORBIDDEN`；`METRICS_ALLOW_CIDRS` 非 `*` | `<待实测粘贴>` | `<待填>` |
| `ENV-08` 非部署人 ≤20 分钟重建 | BLOCKED | Qa 本人照交接卡在干净目录新 `wp-r1-rebuild-*` project 重建 ≤1200s 就绪，且重建后核心冒烟通过 | `ELAPSED_SECONDS=<待实测>` | `<待填>` |

### 5.3 验收后正式签字（全部 PASS 后签署；当前空白）

- **最终验收结论**：当前为 **BLOCKED（未通过，未签署）**。待 §5.2 全部项转为 `PASS` 并附真实输出后，由测试工程师更新本表结论为 `PASS` 并签署：
  - 测试工程师（`Qa`）签字：`<待全部实测通过后签署>`　日期：`<待填>`
  - 架构师安全端口与代理抽查（`Arc`）签字：`<待抽查后签署>`　日期：`<待填>`
  - 运维交接负责人（`Ops`）确认：`<待交接后签署>`　日期：`<待填>`
  - PMO M0 环境门关闭记录：`<待 Pmo 登记链接/纪要编号>`

---

## 6. 给 Ops 的 D2 12:00 交接卡质量检查清单（让交接一次通过，避免往返返工）

为帮助运维同事在 D2 12:00 一次交付合格，Qa 在验收前将按下面 10 条快速预检交接卡（任一缺失都会在 12:30 前一次性汇总反馈给 Ops 补齐，不零散挤牙膏）：

1. 明确写出主用（`本机 Docker` 还是 `47.108.65.68`）与备用路径选择及理由（D1 18:00 勘察结论链接）。
2. `COMPOSE_PROJECT_NAME` 匹配 `^wp-r1-[a-zA-Z0-9_-]+$`，无固定 `container_name`，与既有 `woodpecker-pg`/`woodpecker-redis` 及云机既有服务（含 80/443 的 `rick-c173.me` 业务）完全隔离。
3. 写明拓扑类型（A：容器 PG/Redis + 宿主机二进制；B：容器化后端）与全部端口表（容器内端口、宿主发布端口、绑定 IP），特别说明**拓扑 A 下 `:APP_PORT` 绑定全网卡时的安全组与防火墙回环防护手段**。
4. 提供一键启动、一键重建、一键清理三条命令（支持通过 `COMPOSE_PROJECT_NAME` 和端口环境变量指定新实例，清理命令**自带 project/label 校验**、绝不碰非 `wp-r1-*` 资源）。
5. 提供 0600 权限的受限凭据文件位置说明（`DATABASE_URL`、管理员账号密码、`JWT_SECRET`/`ENCRYPTION_KEY` 安全注入方式），不在公开 Git/Issue/聊天记录中贴明文。
6. 明确声明两个独立数据库：**联调服务库 `DB_app`（含 `_test`）** 与 **Go 集成测试专用库 `DB_it`（含 `_test`）**，且 superuser 已在两个库预先建好 `vector`、`pg_trgm` 扩展、测试角色对 `DB_it` 有 `CREATE SCHEMA` 权限（E-02 `scratchDSN` 依赖）。
7. 明确 `TEST_DSN` 为合法 URL 形式（`postgres://...`，不是裸 key=value DSN 或纯库名——`migrate_it_test.go:41–43` 遇到非 URL 会 skip 触发守门失败）且宿主机装有 `git`（`fetch_git_http_test.go` 依赖）。
8. 写明 `TRUSTED_PROXIES`、`FETCH_ALLOW_CIDRS`、`METRICS_ALLOW_CIDRS`、`PUBLIC_RATE_LIMIT_PER_MIN`、`QUERY_REWRITE_ENABLED` 的生效值；直连实例 `TRUSTED_PROXIES` 必须为空。
9. 提供已验证可登录执行 `docker` / `ss` / `psql`（若 Qa 远程 SSH 验收）的访问方式（SSH 用户、密钥或隧道命令示例），并写明管理员首登改密状态（避免 Qa 用初始口令登录后卡在 `AUTH_07`，也避免 Qa 误改共享口令）。
10. 若部署了 mock-llm：写明 mock 的 OpenAI `base_url`（带 `/v1`）、容器内/宿主机不同访问地址，以及（E-03 合入后）`/_test/stats` 与 `/_test/reset` 的 loopback 访问方式（若 E-01 阶段尚未部署 mock，写明计划中 mock 接入窗口不晚于 D3 E-04 联调前，并把该项标为 `ENV-MOCK-EXT` 跟踪，不阻塞纯 API/环境安全验收但阻塞 E-04 共享环境跑通）。
