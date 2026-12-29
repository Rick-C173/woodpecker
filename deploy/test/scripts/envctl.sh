#!/usr/bin/env bash
# E-01 隔离测试环境生命周期与护栏入口（WP_R1_PROJECT 必须匹配 ^wp-r1-*，绝不操作默认 woodpecker project）。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../.." && pwd)"
cd "$REPO_ROOT"

PROJECT="${WP_R1_PROJECT:-}"
TOPOLOGY="${WP_R1_TOPOLOGY:-b}"
WORKERS="${WP_R1_WORKERS:-1}"
STATE_ROOT="${WP_R1_STATE_ROOT:-${XDG_STATE_HOME:-$HOME/.local/state}/woodpecker-r1}"
CONFIRM_PROJECT=""
PURGE_VOLUMES=0
PURGE_SECRETS=0
RUN_XFF=0
ARGS=()

while [[ $# -gt 0 ]]; do
  case "$1" in
    --project) PROJECT="${2:-}"; shift 2 ;;
    --topology) TOPOLOGY="${2:-}"; shift 2 ;;
    --workers) WORKERS="${2:-}"; shift 2 ;;
    --state-root) STATE_ROOT="${2:-}"; shift 2 ;;
    --confirm-project) CONFIRM_PROJECT="${2:-}"; shift 2 ;;
    --volumes) PURGE_VOLUMES=1; shift ;;
    --purge-secrets) PURGE_SECRETS=1; shift ;;
    --xff) RUN_XFF=1; shift ;;
    -h|--help) CMD="help"; shift ;;
    *) ARGS+=("$1"); shift ;;
  esac
done
set -- "${ARGS[@]}"
CMD="${1:-help}"

usage() {
  cat >&2 <<'EOF'
用法（所有命令均要求 WP_R1_PROJECT=wp-r1-<标识> 或 --project wp-r1-<标识>）：
  envctl.sh init                          生成 0600 runtime.env 与强随机纯 hex 密钥、自动选空闲回环端口（拒绝覆盖已有配置）
  envctl.sh preflight                     严格校验 .env 字符白名单、生产强密钥、_test 库名、CIDR 与端口不冲突
  envctl.sh up --topology b               拓扑 B：容器化 PG/Redis/mock-llm/api/worker，API 仅绑 127.0.0.1，创建独立 IT_DB
  envctl.sh up-it                         拓扑 B + 可选 PG 回环端口映射，供宿主机 go test 以 IT_DB 跑真 PG 集成
  envctl.sh up --topology a               拓扑 A：仅容器化 PG/Redis（绑 127.0.0.1 高位端口）
  envctl.sh start-host --workers 1        拓扑 A 配套：宿主机编译并后台启动 mock-llm / api / worker（PID 记录到 STATE_DIR）
  envctl.sh stop-host                     仅停止 STATE_DIR 记录且 /proc/<pid>/cmdline 校验属于本环境的进程
  envctl.sh check [--xff]                 检查 healthz/readyz 200、生产 docs 404、容器内 metrics 可读；可选伪造 XFF 限流抽查
  envctl.sh status                        仅查看本 project 容器与监听端口
  envctl.sh down                          停止并删除本 project 容器与网络（默认保留卷与密钥文件）
  envctl.sh down --volumes --confirm-project <wp-r1-xxx> [--purge-secrets]
                                          额外删除本 project 数据卷（不可逆，需二次确认项目名），可选删除密钥文件
环境变量安全开关：
  ALLOW_TRUSTED_PROXIES=1   仅在反代专项测试显式声明后允许非空 TRUSTED_PROXIES（仍禁止 /0）
  WP_R1_HOST_PUBLIC_ACK=1   拓扑 A 在带公网 IP 主机上的显式风险确认（默认拒绝，推荐改用拓扑 B）
EOF
}

if [[ "$CMD" == "help" ]]; then usage; exit 0; fi

guard_project() {
  if [[ -z "$PROJECT" ]]; then
    echo "拒绝执行：未设置 WP_R1_PROJECT（必须形如 wp-r1-team1 / wp-r1-run42，绝不回退默认 project）" >&2
    exit 2
  fi
  if [[ ! "$PROJECT" =~ ^wp-r1-[a-z0-9]([a-z0-9-]*[a-z0-9])?$ ]] || (( ${#PROJECT} < 8 || ${#PROJECT} > 40 )); then
    echo "拒绝执行：非法 project '$PROJECT'（须匹配 ^wp-r1-[a-z0-9-]+$，不以 - 结尾，总长 8..40）" >&2
    exit 2
  fi
  if [[ -n "${COMPOSE_PROJECT_NAME:-}" && "${COMPOSE_PROJECT_NAME}" != "$PROJECT" ]]; then
    echo "提示：环境变量 COMPOSE_PROJECT_NAME=$COMPOSE_PROJECT_NAME 已被显式 -p $PROJECT 覆盖。" >&2
  fi
}
guard_project

STATE_DIR="${STATE_ROOT%/}/$PROJECT"
ENV_FILE="$STATE_DIR/runtime.env"
PID_DIR="$STATE_DIR/pids"
BIN_DIR="$STATE_DIR/bin"
LOG_DIR="$STATE_DIR/logs"
UPLOAD_HOST_DIR="$STATE_DIR/uploads"

# 严格按 key=value 加载经过字符白名单校验的 env（值只允许 [A-Za-z0-9_./,:+-] 或空串，杜绝引号/$/#/空格解析歧义）
load_env_file() {
  [[ -f "$ENV_FILE" ]] || { echo "缺少 $ENV_FILE，请先执行 envctl.sh --project $PROJECT init" >&2; exit 3; }
  python3 - "$ENV_FILE" <<'PY'
import os, re, sys
p = sys.argv[1]
mode = os.stat(p).st_mode & 0o777
if mode not in (0o600, 0o400):
    sys.exit(f"配置文件权限必须为 0600/400，当前为 {oct(mode)}: {p}")
if os.stat(p).st_uid != os.geteuid():
    sys.exit(f"配置文件属主必须是当前用户: {p}")
key_re = re.compile(r'^[A-Z][A-Z0-9_]*$')
val_re = re.compile(r'^[A-Za-z0-9_./,:+-]*$')
seen = set()
for lineno, raw in enumerate(open(p, encoding='utf-8'), 1):
    line = raw.rstrip('\n')
    if not line or line.startswith('#'):
        continue
    if '=' not in line:
        sys.exit(f"第 {lineno} 行不是 KEY=VALUE: {p}")
    k, v = line.split('=', 1)
    if not key_re.match(k) or not val_re.match(v) or k in seen:
        sys.exit(f"第 {lineno} 行含非法键名、非法字符或重复键（禁止引号/#/$/空格）: {k}")
    seen.add(k)
PY
  set -a
  # shellcheck disable=SC1090
  . "$ENV_FILE"
  set +a
  export TRUSTED_PROXIES="${TRUSTED_PROXIES:-}"
  export FETCH_ALLOW_CIDRS="${FETCH_ALLOW_CIDRS:-}"
}

validate_env_values() {
  export APP_ENV="${APP_ENV:-production}"
  [[ "$APP_ENV" == "production" || "$APP_ENV" == "prod" ]] || { echo "拒绝：共享测试必须 APP_ENV=production" >&2; exit 4; }

  local hex_re='^[a-f0-9]{32,128}$'
  [[ "${JWT_SECRET:-}" =~ $hex_re ]] || { echo "拒绝：JWT_SECRET 非 ≥32 位纯 hex 或含占位/弱口令特征" >&2; exit 4; }
  [[ "${ENCRYPTION_KEY:-}" =~ $hex_re ]] || { echo "拒绝：ENCRYPTION_KEY 非 ≥32 位纯 hex" >&2; exit 4; }
  for k in POSTGRES_PASSWORD REDIS_PASSWORD BOOTSTRAP_SYSADMIN_PASSWORD BOOTSTRAP_TENANT_ADMIN_PASSWORD; do
    local v="${!k:-}"
    [[ "$v" =~ $hex_re ]] || { echo "拒绝：$k 非 ≥32 位纯 hex 随机值（禁止 password8/CHANGE_ME/root）" >&2; exit 4; }
  done
  [[ "${POSTGRES_USER:-}" =~ ^[a-z_][a-z0-9_]{0,62}$ ]] || { echo "拒绝：POSTGRES_USER 非法" >&2; exit 4; }
  [[ "${APP_DB:-}" =~ ^wp_r1_[a-z0-9_]+_test$ ]] || { echo "拒绝：APP_DB 不符合 wp_r1_*_test 格式" >&2; exit 4; }
  [[ "${IT_DB:-}" =~ ^wp_r1_[a-z0-9_]+_test$ ]] || { echo "拒绝：IT_DB 不符合 wp_r1_*_test 格式（防误清护栏要求含 _test）" >&2; exit 4; }
  [[ "$APP_DB" != "$IT_DB" ]] || { echo "拒绝：APP_DB 与 IT_DB 必须分开，避免 go test TRUNCATE 运行中服务库" >&2; exit 4; }
  (( ${#APP_DB} <= 63 && ${#IT_DB} <= 63 )) || { echo "拒绝：库名超过 PG 63 字节标识符上限" >&2; exit 4; }
  [[ "${WORKER_ID:-}" =~ ^[A-Za-z0-9._-]{1,64}$ ]] || { echo "拒绝：WORKER_ID 为空或含非法字符（须为 1..64 位字母数字._-）" >&2; exit 4; }
  [[ "${APK_MIRROR:-dl-cdn.alpinelinux.org}" =~ ^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$ ]] || { echo "拒绝：APK_MIRROR 仅允许镜像站主机名（不带 https:// 与路径）" >&2; exit 4; }

  python3 - "${WP_R1_API_PORT:-}" "${WP_R1_PG_PORT:-}" "${WP_R1_REDIS_PORT:-}" "${WP_R1_MOCK_PORT:-}" "$FETCH_ALLOW_CIDRS" "$TRUSTED_PROXIES" "${ALLOW_TRUSTED_PROXIES:-0}" <<'PY'
import ipaddress, sys
api, pg, rd, mk = sys.argv[1:5]
fetch_cidrs, trust, allow_trust = sys.argv[5:8]
try:
    ports = [int(x) for x in (api, pg, rd, mk)]
except ValueError as e:
    raise SystemExit(f"端口参数缺失或非整数: {e}")
for p in ports:
    if not (1024 <= p <= 65535):
        sys.exit(f"端口须在 1024..65535: {p}")
if len(set(ports)) != len(ports):
    sys.exit(f"宿主机端口不得重复: {ports}")
for c in [x.strip() for x in fetch_cidrs.split(',') if x.strip()]:
    if '/' not in c:
        sys.exit(f"FETCH_ALLOW_CIDRS 必须带 /32 前缀: {c}")
    net = ipaddress.ip_network(c, strict=True)
    if net.version != 4 or net.prefixlen != 32:
        sys.exit(f"FETCH_ALLOW_CIDRS 只允许精确 IPv4 /32: {c}")
    if net.network_address.is_link_local or net.network_address.is_multicast or net.network_address.is_unspecified:
        sys.exit(f"FETCH_ALLOW_CIDRS 禁止链路本地(169.254.*)或非单播地址: {c}")
for c in [x.strip() for x in trust.split(',') if x.strip()]:
    net = ipaddress.ip_network(c, strict=False)
    if net.prefixlen == 0 or str(c).strip() == '*':
        sys.exit(f"TRUSTED_PROXIES 禁止全网段 /0 或通配符: {c}")
if trust.strip() and allow_trust != '1':
    sys.exit("直连测试 TRUSTED_PROXIES 必须留空；反代专项测试须显式设置 ALLOW_TRUSTED_PROXIES=1")
PY
}

require_docker() {
  command -v docker >/dev/null || { echo "未找到 docker CLI（本机不可运行容器拓扑）" >&2; exit 5; }
  docker compose version >/dev/null 2>&1 || { echo "docker compose v2 不可用" >&2; exit 5; }
  docker info >/dev/null 2>&1 || { echo "Docker daemon 不可访问（检查当前用户 docker 组或 DOCKER_HOST）" >&2; exit 5; }
}

# 所有 compose 调用统一入口：强制 --env-file 与 -p "$PROJECT"，不依赖 cwd 下 .env 或默认 project 名
dc() {
  COMPOSE_PROJECT_NAME="$PROJECT" docker compose --env-file "$ENV_FILE" -p "$PROJECT" "$@"
}

# 拓扑 B compose 文件集合：配置了 WP_R1_PREBUILT_CONTEXT 时自动叠加预编译上下文覆盖文件。
topology_b_files() {
  B_FILES=(-f deploy/test/compose.test.yml)
  if [[ -n "${WP_R1_PREBUILT_CONTEXT:-}" ]]; then
    B_FILES+=(-f deploy/test/compose.prebuilt.yml)
  fi
}

# 分阶段启动拓扑 B：先构建一次共享镜像，再按 PG → Redis+mock → IT 库 → API(迁移+readyz) → Worker 依次拉起。
# 任一阶段健康检查失败立即非零退出，绝不在未健康的依赖上继续叠加服务，避免小内存机器 OOM。
staged_up_b() {
  topology_b_files
  if [[ -n "${WP_R1_PREBUILT_CONTEXT:-}" ]]; then
    [[ "$WP_R1_PREBUILT_CONTEXT" != *" "* ]] || { echo "WP_R1_PREBUILT_CONTEXT 路径不得含空格" >&2; exit 5; }
    local req
    for req in Dockerfile woodpecker mock-llm; do
      [[ -f "$WP_R1_PREBUILT_CONTEXT/$req" ]] || { echo "预编译上下文缺少文件：$WP_R1_PREBUILT_CONTEXT/$req" >&2; exit 5; }
    done
  fi
  echo "预构建/编译共享后端镜像（tag=${WP_R1_APP_IMAGE:-wp-r1-test-backend:e01}）一次..."
  dc "${B_FILES[@]}" build api
  echo "[stage 1/4] 启动 PostgreSQL 17 + pgvector 并等待健康检查..."
  dc "${B_FILES[@]}" up -d --no-build --no-deps --wait postgres
  echo "[stage 2/4] 启动 Redis 与 mock-llm 并等待健康检查..."
  dc "${B_FILES[@]}" up -d --no-build --no-deps --wait redis mock-llm
  ensure_it_db deploy/test/compose.test.yml
  echo "[stage 3/4] 启动 API（启动期执行内嵌迁移，等待 healthz 健康检查）..."
  dc "${B_FILES[@]}" up -d --no-build --no-deps --wait api
  echo "[stage 4/4] 启动 Worker（BOOTSTRAP_MODE=disabled，不注入引导密码，WORKER_ID=$WORKER_ID）..."
  dc "${B_FILES[@]}" up -d --no-build --no-deps --wait worker
  echo "分阶段启动完成。当前内存与容器实时占用："
  free -m || true
  docker stats --no-stream --format 'table {{.Name}}\t{{.MemUsage}}\t{{.CPUPerc}}' || true
}

preflight_core() {
  load_env_file
  validate_env_values
}

ensure_it_db() {
  local files=(-f "$1")
  if [[ "${2:-}" == "it-ports" ]]; then files+=(-f deploy/test/compose.test.it-ports.yml); fi
  local found
  found=$(dc "${files[@]}" exec -T postgres psql -U "$POSTGRES_USER" -d postgres -v ON_ERROR_STOP=1 -tAc "SELECT 1 FROM pg_database WHERE datname='${IT_DB}'" | tr -d '[:space:]')
  if [[ "$found" != "1" ]]; then
    dc "${files[@]}" exec -T postgres psql -U "$POSTGRES_USER" -d postgres -v ON_ERROR_STOP=1 -c "CREATE DATABASE \"${IT_DB}\" OWNER \"${POSTGRES_USER}\"" >/dev/null
    echo "已创建独立 IT 测试库：${IT_DB}（与运行中服务库 ${APP_DB} 隔离）"
  fi
  # 幂等预建 vector 与 pg_trgm 扩展，满足真库验收扩展就位检查；业务表结构仍由集成测试迁移创建。
  dc "${files[@]}" exec -T postgres psql -U "$POSTGRES_USER" -d "$IT_DB" -v ON_ERROR_STOP=1 \
    -c "CREATE EXTENSION IF NOT EXISTS vector; CREATE EXTENSION IF NOT EXISTS pg_trgm;" >/dev/null
}

stop_host_processes() {
  [[ -d "$PID_DIR" ]] || return 0
  local pf name pid
  for pf in "$PID_DIR"/*.pid; do
    [[ -e "$pf" ]] || continue
    name="$(basename "$pf" .pid)"
    pid="$(cat "$pf" 2>/dev/null || true)"
    if [[ "$pid" =~ ^[0-9]+$ ]] && [[ -r "/proc/$pid/cmdline" ]]; then
      if python3 - "$pid" "$BIN_DIR" <<'PY'
import sys
pid, bdir = sys.argv[1:3]
args = [a for a in open(f"/proc/{pid}/cmdline", "rb").read().split(b"\0") if a]
args = [a.decode("utf-8", "replace") for a in args]
sys.exit(0 if any(a.startswith(bdir + "/") for a in args) else 1)
PY
      then
        kill "$pid" 2>/dev/null || true
        for _ in $(seq 1 20); do
          state=$(awk '{print $3}' "/proc/$pid/stat" 2>/dev/null || echo "X")
          [[ "$state" == "X" || "$state" == "Z" ]] && break
          sleep 0.1
        done
        state=$(awk '{print $3}' "/proc/$pid/stat" 2>/dev/null || echo "X")
        [[ "$state" != "X" && "$state" != "Z" ]] && kill -9 "$pid" 2>/dev/null || true
        echo "已停止本环境宿主机进程 $name (pid=$pid)"
      else
        echo "跳过 pid=$pid：cmdline 不属于本环境目录 $BIN_DIR（防 PID 复用误杀）" >&2
      fi
    fi
    rm -f -- "$pf"
  done
}

start_host_proc() {
  local name="$1"; shift
  local pidfile="$PID_DIR/$name.pid" logfile="$LOG_DIR/$name.log"
  if [[ -f "$pidfile" ]]; then
    local oldpid
    oldpid="$(cat "$pidfile" 2>/dev/null || true)"
    if [[ "$oldpid" =~ ^[0-9]+$ ]] && kill -0 "$oldpid" 2>/dev/null && [[ "$(awk '{print $3}' "/proc/$oldpid/stat" 2>/dev/null || echo X)" != "Z" ]]; then
      echo "进程 $name 已在运行 (pid=$oldpid)"
      return 0
    fi
  fi
  (
    set -a
    # shellcheck disable=SC1090
    . "$ENV_FILE"
    set +a
    export APP_ENV=production
    export DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:${WP_R1_PG_PORT}/${APP_DB}?sslmode=disable"
    export REDIS_ADDR="127.0.0.1:${WP_R1_REDIS_PORT}"
    export UPLOAD_DIR="$UPLOAD_HOST_DIR"
    export TRUSTED_PROXIES="${TRUSTED_PROXIES:-}"
    exec "$@"
  ) >>"$logfile" 2>&1 &
  local pid=$!
  echo "$pid" > "$pidfile"
  sleep 0.5
  if ! kill -0 "$pid" 2>/dev/null || [[ "$(awk '{print $3}' "/proc/$pid/stat" 2>/dev/null || echo X)" == "Z" ]]; then
    echo "启动 $name 失败，日志末尾：" >&2
    tail -20 "$logfile" >&2 || true
    exit 6
  fi
  echo "已启动 $name pid=$pid log=$logfile"
}

case "$CMD" in
  init)
    [[ "$TOPOLOGY" == "a" || "$TOPOLOGY" == "b" ]] || { echo "--topology 只接受 a 或 b" >&2; exit 2; }
    if [[ -f "$ENV_FILE" ]]; then
      echo "拒绝覆盖已存在的 $ENV_FILE（重建会轮换 ENCRYPTION_KEY 导致已加密数据无法解密！如需全新环境请换一个新 project 名）" >&2
      exit 3
    fi
    command -v openssl >/dev/null || { echo "缺少 openssl" >&2; exit 5; }
    umask 077
    mkdir -p "$STATE_DIR"
    chmod 700 "$STATE_DIR"

    slug="${PROJECT#wp-r1-}"
    slug="${slug//-/_}"
    read -r P_API P_PG P_RD P_MK < <(python3 - "${WP_R1_API_PORT:-}" "${WP_R1_PG_PORT:-}" "${WP_R1_REDIS_PORT:-}" "${WP_R1_MOCK_PORT:-}" <<'PY'
import socket, sys
used = set()
chosen = []
for raw, base in zip(sys.argv[1:5], (18080, 15432, 16379, 19999)):
    if raw:
        p = int(raw)
        s = socket.socket()
        try:
            s.bind(('127.0.0.1', p))
        except OSError as e:
            sys.exit(f"指定端口 {p} 在 127.0.0.1 上不可绑定: {e}")
        finally:
            s.close()
        if p in used:
            sys.exit(f"指定端口重复: {p}")
        used.add(p)
        chosen.append(p)
        continue
    for cand in range(base, base + 500):
        if cand in used:
            continue
        s = socket.socket()
        try:
            s.bind(('127.0.0.1', cand))
        except OSError:
            s.close()
            continue
        s.close()
        used.add(cand)
        chosen.append(cand)
        break
    else:
        sys.exit(f"从 {base} 起未找到空闲回环端口")
print(*chosen)
PY
)
    JWT=$(openssl rand -hex 32)
    ENC=$(openssl rand -hex 32)
    PG_PW=$(openssl rand -hex 24)
    RD_PW=$(openssl rand -hex 24)
    SYS_PW=$(openssl rand -hex 16)
    TEN_PW=$(openssl rand -hex 16)
    TMP_ENV="$STATE_DIR/runtime.env.tmp.$$"
    cat > "$TMP_ENV" <<EOF
POSTGRES_USER=woodpecker_test
APP_DB=wp_r1_${slug}_app_test
IT_DB=wp_r1_${slug}_it_test
WP_R1_API_PORT=$P_API
WP_R1_PG_PORT=$P_PG
WP_R1_REDIS_PORT=$P_RD
WP_R1_MOCK_PORT=$P_MK
JWT_SECRET=$JWT
ENCRYPTION_KEY=$ENC
POSTGRES_PASSWORD=$PG_PW
REDIS_PASSWORD=$RD_PW
BOOTSTRAP_SYSADMIN_USERNAME=sysadmin_init
BOOTSTRAP_SYSADMIN_PASSWORD=$SYS_PW
BOOTSTRAP_TENANT_ADMIN_USERNAME=tenantadmin_init
BOOTSTRAP_TENANT_ADMIN_PASSWORD=$TEN_PW
BOOTSTRAP_MODE=env
TRUSTED_PROXIES=
FETCH_ALLOW_CIDRS=
RATE_LIMIT_PER_MIN=100
PUBLIC_RATE_LIMIT_PER_MIN=60
METRICS_ALLOW_CIDRS=127.0.0.1/32,::1/128
WORKER_ID=${PROJECT}-w1
WP_R1_APP_IMAGE=${PROJECT}-app:e01
WP_R1_PREBUILT_CONTEXT=${WP_R1_PREBUILT_CONTEXT:-}
APK_MIRROR=${APK_MIRROR:-dl-cdn.alpinelinux.org}
EOF
    chmod 600 "$TMP_ENV"
    mv -- "$TMP_ENV" "$ENV_FILE"
    load_env_file
    validate_env_values
    ENC_FP=$(python3 -c "import hashlib,os;print(hashlib.sha256(os.environ['ENCRYPTION_KEY'].encode()).hexdigest()[:12])")
    echo "初始化完成（密钥仅保存在 0600 文件，不在终端打印明文）："
    echo "  project     = $PROJECT"
    echo "  runtime.env = $ENV_FILE (mode 0600)"
    echo "  服务库 APP_DB = $APP_DB"
    echo "  IT 库  IT_DB  = $IT_DB（含 _test，专供 go test TRUNCATE）"
    echo "  回环端口    = api:$P_API pg:$P_PG redis:$P_RD mock:$P_MK"
    echo "  ENCRYPTION_KEY 指纹(SHA256前12位) = $ENC_FP（备份/恢复演练须一致）"
    echo "  请妥善保管引导密码；首次登录强制改密（BOOTSTRAP_FORCE_PASSWORD_CHANGE=true）后从本地临时笔记清除明文。"
    ;;

  preflight)
    preflight_core
    echo "preflight 通过：project=$PROJECT APP_ENV=$APP_ENV APP_DB=$APP_DB IT_DB=$IT_DB（密钥强度、CIDR、端口与 0600 权限均合规）"
    ;;

  up)
    [[ "$TOPOLOGY" == "a" || "$TOPOLOGY" == "b" ]] || { echo "--topology 只接受 a 或 b" >&2; exit 2; }
    preflight_core
    require_docker
    if [[ "$TOPOLOGY" == "a" ]]; then
      echo "拓扑 A：启动项目 $PROJECT 的 PG17(pgvector) + Redis（仅回环发布）..."
      dc -f deploy/test/compose.deps.yml config --quiet
      dc -f deploy/test/compose.deps.yml up -d --wait
      ensure_it_db deploy/test/compose.deps.yml
      echo "拓扑 A 依赖就绪。宿主机进程连接：127.0.0.1:$WP_R1_PG_PORT / 127.0.0.1:$WP_R1_REDIS_PORT"
      echo "提示：宿主机 server 二进制会监听 :$WP_R1_API_PORT（0.0.0.0，main.go:408），公网云机请改用 --topology b。"
    else
      echo "拓扑 B：构建共享测试镜像并分阶段启动（所有宿主机发布端口仅绑 127.0.0.1 高位端口）..."
      topology_b_files
      dc "${B_FILES[@]}" config --quiet
      staged_up_b
      echo "拓扑 B 就绪。API 本机回环入口：http://127.0.0.1:$WP_R1_API_PORT（远端机器请用 ssh -L 隧道访问）"
      echo "PG/Redis/mock 亦仅绑 127.0.0.1:${WP_R1_PG_PORT}/${WP_R1_REDIS_PORT}/${WP_R1_MOCK_PORT}；mock-llm 容器网地址：http://mock-llm:9999/v1（系统模型 PublicEgressOnly=false）。"
    fi
    ;;

  up-it)
    preflight_core
    require_docker
    [[ "$TOPOLOGY" == "b" ]] || TOPOLOGY=b
    topology_b_files
    echo "拓扑 B 分阶段启动（PG 已直接发布在 127.0.0.1:${WP_R1_PG_PORT}，仅供宿主机 go test 连 IT_DB=$IT_DB）..."
    dc "${B_FILES[@]}" config --quiet
    staged_up_b
    echo "宿主机执行真 PG 集成示例（切勿指向 $APP_DB）："
    echo "  TEST_DSN='postgres://<POSTGRES_USER>:<密码见0600文件>@127.0.0.1:${WP_R1_PG_PORT}/${IT_DB}?sslmode=disable' go test -tags=integration -p 1 -count=1 ./..."
    ;;

  start-host)
    preflight_core
    require_docker
    [[ "$WORKERS" =~ ^[1-4]$ ]] || { echo "--workers 仅支持 1..4（自测小规模）" >&2; exit 2; }
    python3 - "${WP_R1_HOST_PUBLIC_ACK:-0}" <<'PY'
import ipaddress, subprocess, sys
ack = sys.argv[1]
out = subprocess.run(['hostname', '-I'], capture_output=True, text=True).stdout.split()
pubs = []
for s in out:
    try:
        a = ipaddress.ip_address(s)
        if a.version == 4 and a.is_global:
            pubs.append(s)
    except ValueError:
        pass
if pubs and ack != '1':
    sys.exit(f"主机存在公网 IP {pubs}，而宿主机 server 固定监听 0.0.0.0（main.go:408）。拒绝 start-host；请改用拓扑 B（Docker 回环发布），或确认主机防火墙/安全组外部不可达后显式设 WP_R1_HOST_PUBLIC_ACK=1。")
if pubs:
    print(f"警告：主机存在公网 IP {pubs}，已显式确认 WP_R1_HOST_PUBLIC_ACK=1；必须另从外部机器实测 API 端口不可达！", file=sys.stderr)
PY
    mkdir -p "$BIN_DIR" "$PID_DIR" "$LOG_DIR" "$UPLOAD_HOST_DIR"
    chmod 700 "$STATE_DIR" "$BIN_DIR" "$PID_DIR" "$LOG_DIR" "$UPLOAD_HOST_DIR"
    echo "编译宿主机测试二进制到 $BIN_DIR（纯 Go 编译，不跑 Node/npm build）..."
    go build -o "$BIN_DIR/mock-llm" ./cmd/mock-llm
    go build -o "$BIN_DIR/woodpecker" ./cmd/server
    go build -o "$BIN_DIR/adminctl" ./cmd/adminctl
    dc -f deploy/test/compose.deps.yml up -d --wait
    ensure_it_db deploy/test/compose.deps.yml

    start_host_proc mock "$BIN_DIR/mock-llm" -addr "127.0.0.1:${WP_R1_MOCK_PORT}"
    start_host_proc api env \
      APP_PORT="$WP_R1_API_PORT" \
      BOOTSTRAP_MODE="${BOOTSTRAP_MODE:-env}" \
      BOOTSTRAP_FORCE_PASSWORD_CHANGE=true \
      REDIS_DB=0 \
      WORKER_ID="${PROJECT}-host-w0" \
      "$BIN_DIR/woodpecker" --mode=api
    for i in $(seq 1 "$WORKERS"); do
      start_host_proc "worker-$i" env \
        -u BOOTSTRAP_SYSADMIN_PASSWORD -u BOOTSTRAP_TENANT_ADMIN_PASSWORD \
        -u BOOTSTRAP_SYSADMIN_USERNAME -u BOOTSTRAP_TENANT_ADMIN_USERNAME \
        BOOTSTRAP_MODE=disabled \
        APP_PORT="$WP_R1_API_PORT" \
        REDIS_DB=0 \
        WORKER_ID="${PROJECT}-host-w${i}" \
        "$BIN_DIR/woodpecker" --mode=worker
    done
    echo "拓扑 A 宿主机进程已启动（WORKER_ID 唯一：${PROJECT}-host-w1..${WORKERS}；worker 不携带引导密码）。"
    ;;

  stop-host)
    stop_host_processes
    ;;

  check)
    preflight_core
    BASE_URL="http://127.0.0.1:${WP_R1_API_PORT}"
    python3 "$SCRIPT_DIR/check_surface.py" local --base-url "$BASE_URL"
    if [[ "$TOPOLOGY" == "b" ]] && command -v docker >/dev/null; then
      topology_b_files
      if dc "${B_FILES[@]}" exec -T api true 2>/dev/null; then
        echo "容器内回环抓取 /api/v1/metrics 探活（前 5 行）："
        dc "${B_FILES[@]}" exec -T api sh -c 'wget -qO- http://127.0.0.1:8080/api/v1/metrics | head -n 5' || true
      fi
    fi
    if command -v ss >/dev/null; then
      echo "宿主机相关监听端口（核对 API 绑定地址为 127.0.0.1）："
      ss -lnt | awk -v p=":${WP_R1_API_PORT}\$" -v pg=":${WP_R1_PG_PORT}\$" -v rd=":${WP_R1_REDIS_PORT}\$" -v mk=":${WP_R1_MOCK_PORT}\$" 'NR==1 || $4 ~ p || $4 ~ pg || $4 ~ rd || $4 ~ mk' || true
    fi
    if [[ "$RUN_XFF" == "1" ]]; then
      python3 "$SCRIPT_DIR/check_surface.py" xff --base-url "$BASE_URL" --limit "${PUBLIC_RATE_LIMIT_PER_MIN:-60}"
    fi
    ;;

  status)
    require_docker
    dc ps
    ;;

  down)
    if [[ "$PURGE_VOLUMES" == "1" || "$PURGE_SECRETS" == "1" ]]; then
      [[ "$CONFIRM_PROJECT" == "$PROJECT" ]] || { echo "删除数据卷/密钥文件必须传 --confirm-project $PROJECT 二次确认" >&2; exit 2; }
    fi
    # 先停本环境记录的宿主机进程
    if [[ -d "$PID_DIR" ]]; then
      stop_host_processes
    fi
    if command -v docker >/dev/null; then
      down_env="$ENV_FILE"
      tmp_dummy=""
      if [[ ! -f "$down_env" ]]; then
        # 仅为 compose 解析占位符（down 绝不启动容器），避免无 runtime.env 时无法清理残留容器
        tmp_dummy="$(mktemp /tmp/wp-r1-down-env-XXXXXX)"
        chmod 600 "$tmp_dummy"
        dummy_hex=$(python3 -c 'import secrets;print(secrets.token_hex(32))')
        cat > "$tmp_dummy" <<EOF
POSTGRES_USER=woodpecker_test
POSTGRES_PASSWORD=$dummy_hex
APP_DB=wp_r1_tmp_app_test
REDIS_PASSWORD=$dummy_hex
JWT_SECRET=$dummy_hex
ENCRYPTION_KEY=$dummy_hex
WP_R1_API_PORT=18080
WP_R1_PG_PORT=15432
BOOTSTRAP_SYSADMIN_USERNAME=sysadmin_init
BOOTSTRAP_SYSADMIN_PASSWORD=$dummy_hex
BOOTSTRAP_TENANT_ADMIN_USERNAME=tenantadmin_init
BOOTSTRAP_TENANT_ADMIN_PASSWORD=$dummy_hex
EOF
        down_env="$tmp_dummy"
      fi
      down_flags=(--remove-orphans)
      [[ "$PURGE_VOLUMES" == "1" ]] && down_flags+=(-v)
      COMPOSE_PROJECT_NAME="$PROJECT" docker compose --env-file "$down_env" -p "$PROJECT" \
        -f deploy/test/compose.deps.yml -f deploy/test/compose.test.yml down "${down_flags[@]}"
      if [[ -n "$tmp_dummy" ]]; then rm -f -- "$tmp_dummy"; fi
    fi
    if [[ "$PURGE_SECRETS" == "1" && -f "$ENV_FILE" ]]; then
      rm -f -- "$ENV_FILE"
      echo "已删除密钥配置文件 $ENV_FILE（请在团队密码库/安全笔记中同步销毁记录）"
    fi
    echo "项目 $PROJECT 清理完成（未触碰其他 project，未执行 system prune / volume prune）。"
    ;;

  help)
    usage
    ;;

  *)
    echo "未知子命令: $CMD" >&2
    usage
    exit 2
    ;;
esac
