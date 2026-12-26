#!/usr/bin/env bash
# NB-4 AC-10 L2 强制清理脚本（也可在异常中断后手工单独执行）。
#
# 安全契约（对齐 R1 B-05 / G-02 / E-01 测试安全规范与 NB-4 §4.7 红线）：
#   1. 目标 COMPOSE_PROJECT_NAME / --project 必须匹配 ^wp-r1-obs-[a-z0-9-]+$，
#      且拒绝 woodpecker / default 等保留名；不以连字符结尾、长度 ≤63。
#   2. 绝不调用 docker system prune / volume prune / network prune，绝不用容器名模糊匹配。
#   3. 删除任何容器/网络/卷前，必须同时满足：
#        label com.docker.compose.project == 目标 project
#        label io.woodpecker.test        == "nb-4-obs"（本测试专属 label）
#      删除前逐一 inspect 二次核验 label；核验失败立即非零退出且不删该资源。
#   4. 清理顺序：先 unpause 本测试所有 paused 容器 → compose down（仅本项目）→
#      label 双重核验后兜底清理残留容器（docker rm -f -v）→ 网络 → 命名卷 → 本测试 runtime 密钥目录。
#   5. 绝不触碰不属于本测试 label 的资源，也不删除共享构建镜像。

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd -P)"
TEST_LABEL_KEY="io.woodpecker.test"
TEST_LABEL_VAL="nb-4-obs"

usage() {
  cat <<'EOF'
用法：bash tests/obs/cleanup.sh --project <wp-r1-obs-xxx> [--force] [--keep-runtime]
  --project NAME    要清理的隔离 Compose 项目名（须匹配 ^wp-r1-obs-[a-z0-9-]+$）；
                    未传时读取环境变量 COMPOSE_PROJECT_NAME。
  --force           强制清理（本脚本默认即强制停止/删除带本测试 label 的资源；该参数用于显式表达意图）。
  --keep-runtime    保留 tests/obs/.runtime/<project> 目录（默认连同临时密钥文件一并删除）。
  -h, --help        显示本帮助。
退出码：0=清理干净（或原本无残留）；1=护栏拒绝/仍有带 label 资源未清掉/执行错误。
EOF
}

PROJECT="${COMPOSE_PROJECT_NAME:-}"
KEEP_RUNTIME=0

while (($#)); do
  case "$1" in
    --project|-p)
      [[ $# -ge 2 ]] || { echo "错误：--project 缺少参数" >&2; exit 1; }
      PROJECT="$2"
      shift 2
      ;;
    --force)
      shift
      ;;
    --keep-runtime)
      KEEP_RUNTIME=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "错误：未知参数 '$1'" >&2
      usage >&2
      exit 1
      ;;
  esac
done

# ---- 1. 项目名严格门禁（先验证环境变量本身的已知陷阱） ----
if [[ -z "$PROJECT" ]]; then
  echo "拒绝清理：未指定 --project 且 COMPOSE_PROJECT_NAME 为空。绝不回退默认 woodpecker 项目。" >&2
  exit 1
fi
case "$PROJECT" in
  woodpecker|default|woodpecker-dev|woodpecker_obs_test|wp-r1-obs-|wp-r1-obs)
    echo "拒绝清理：保留/非法项目名 '$PROJECT'。" >&2
    exit 1
    ;;
esac
if [[ ! "$PROJECT" =~ ^wp-r1-obs-[a-z0-9-]+$ ]]; then
  echo "拒绝清理：项目名 '$PROJECT' 不匹配 ^wp-r1-obs-[a-z0-9-]+\$" >&2
  exit 1
fi
if [[ ! "$PROJECT" =~ [a-z0-9]$ ]] || (( ${#PROJECT} > 63 )); then
  echo "拒绝清理：项目名 '$PROJECT' 须以字母/数字结尾且总长 ≤63" >&2
  exit 1
fi

if [[ -n "${COMPOSE_PROJECT_NAME:-}" && "${COMPOSE_PROJECT_NAME}" != "$PROJECT" ]]; then
  echo "提示：环境变量 COMPOSE_PROJECT_NAME=$COMPOSE_PROJECT_NAME 已被显式目标项目 $PROJECT 覆盖。" >&2
fi
export COMPOSE_PROJECT_NAME="$PROJECT"

DOCKER_AVAILABLE=1
if ! command -v docker >/dev/null 2>&1; then
  DOCKER_AVAILABLE=0
  echo "[obs-cleanup] 警告：未找到 docker CLI，跳过容器/网络/卷操作；仍将清理本地 runtime 临时密钥目录。" >&2
fi

log() { echo "[obs-cleanup] $*"; }

label_of() {
  # $1=对象类型(container/network/volume) $2=id/name $3=label key
  case "$1" in
    container) docker inspect --format "{{index .Config.Labels \"$3\"}}" "$2" 2>/dev/null || true ;;
    network)   docker network inspect --format "{{index .Labels \"$3\"}}" "$2" 2>/dev/null || true ;;
    volume)    docker volume inspect --format "{{index .Labels \"$3\"}}" "$2" 2>/dev/null || true ;;
  esac
}

verify_both_labels() {
  local kind="$1" id="$2" p t
  p="$(label_of "$kind" "$id" "com.docker.compose.project")"
  t="$(label_of "$kind" "$id" "$TEST_LABEL_KEY")"
  [[ "$p" == "$PROJECT" && "$t" == "$TEST_LABEL_VAL" ]]
}

# ---- 2. 解除本测试所有 paused 容器（docker rm 对 paused 容器无法直接正常清理） ----
if (( DOCKER_AVAILABLE == 1 )); then
  mapfile -t ALL_PROJECT_CONTAINERS < <(
    docker ps -aq --filter "label=com.docker.compose.project=$PROJECT" 2>/dev/null || true
  )
  for cid in "${ALL_PROJECT_CONTAINERS[@]}"; do
    [[ -n "$cid" ]] || continue
    if verify_both_labels container "$cid"; then
      paused="$(docker inspect --format '{{.State.Paused}}' "$cid" 2>/dev/null || echo false)"
      if [[ "$paused" == "true" ]]; then
        log "unpause 本测试暂停容器 $cid"
        docker unpause "$cid" >/dev/null || true
      fi
    fi
  done
fi

# ---- 3. Compose down（仅在安全 env 可用时执行；失败不中断后续 label 核验兜底） ----
RUN_DIR="$SCRIPT_DIR/.runtime/$PROJECT"
TMP_ENV=""
cleanup_tmp() {
  if [[ -n "$TMP_ENV" && -f "$TMP_ENV" ]]; then
    rm -f -- "$TMP_ENV"
  fi
}
trap cleanup_tmp EXIT

if (( DOCKER_AVAILABLE == 1 )) && docker compose version >/dev/null 2>&1; then
  if [[ -f "$RUN_DIR/compose.env" ]]; then
    ENV_FOR_COMPOSE="$RUN_DIR/compose.env"
  else
    TMP_ENV="$(mktemp /tmp/obs-down-env-XXXXXX.env)"
    chmod 600 "$TMP_ENV"
    # 仅供 down 插值占位（down 不启动任何容器），绝不写入真实秘密
    cat > "$TMP_ENV" <<EOF
POSTGRES_USER=woodpecker_test
POSTGRES_PASSWORD=down-only-placeholder-not-used
POSTGRES_DB=woodpecker_obs_test
REDIS_PASSWORD=down-only-placeholder-not-used
JWT_SECRET=down-only-placeholder-not-used-32byte
ENCRYPTION_KEY=down-only-placeholder-32bytes!
GRAFANA_ADMIN_PASSWORD=DownOnlyPlaceholder123!
BOOTSTRAP_SYSADMIN_USERNAME=obsplaceholder
BOOTSTRAP_SYSADMIN_PASSWORD=DownOnlyPlaceholder123!
BOOTSTRAP_TENANT_ADMIN_USERNAME=obsplaceholder2
BOOTSTRAP_TENANT_ADMIN_PASSWORD=DownOnlyPlaceholder123!
OBS_REPO_ROOT=$REPO_ROOT
OBS_RUNTIME_DIR=$RUN_DIR
OBS_APP_ENV_FILE=$RUN_DIR/app.env
OBS_TOKEN_FILE=$RUN_DIR/alert_webhook_token
OBS_PROMETHEUS_CONFIG=$RUN_DIR/prometheus.yml
OBS_AM_CONFIG=$RUN_DIR/alertmanager.yml
OBS_ALERTS_FILE=$REPO_ROOT/deploy/monitoring/alerts.yml
EOF
    ENV_FOR_COMPOSE="$TMP_ENV"
  fi

  log "执行 docker compose -p $PROJECT down --remove-orphans"
  COMPOSE_PROJECT_NAME="$PROJECT" docker compose \
    --env-file "$ENV_FOR_COMPOSE" \
    -p "$PROJECT" \
    --project-directory "$REPO_ROOT" \
    -f "$REPO_ROOT/docker-compose.yml" \
    -f "$REPO_ROOT/docker-compose.monitoring.yml" \
    -f "$SCRIPT_DIR/compose.obs.yml" \
    down --remove-orphans -t 10 >/dev/null 2>&1 || \
    echo "[obs-cleanup] 警告：compose down 返回非零，继续按 label 双重核验兜底清理" >&2
fi

# ---- 4. 容器：仅删除同时带本 project 与本测试 label 的容器 ----
REMOVED_CONTAINERS=0
REMOVED_NETWORKS=0
REMOVED_VOLUMES=0
if (( DOCKER_AVAILABLE == 1 )); then
mapfile -t CANDS < <(
  docker ps -aq \
    --filter "label=com.docker.compose.project=$PROJECT" \
    --filter "label=$TEST_LABEL_KEY=$TEST_LABEL_VAL" 2>/dev/null || true
)
for cid in "${CANDS[@]}"; do
  [[ -n "$cid" ]] || continue
  if verify_both_labels container "$cid"; then
    # 再次确认未处于 paused（防止 compose down 后外部状态变化）
    paused="$(docker inspect --format '{{.State.Paused}}' "$cid" 2>/dev/null || echo false)"
    [[ "$paused" == "true" ]] && docker unpause "$cid" >/dev/null 2>&1 || true
    if docker rm -f -v "$cid" >/dev/null 2>&1; then
      REMOVED_CONTAINERS=$((REMOVED_CONTAINERS + 1))
      log "已删除带测试 label 的容器 $cid"
    fi
  else
    echo "[obs-cleanup] 拒绝删除 label 核验不通过的容器 $cid（跳过）" >&2
  fi
done

# ---- 5. 网络：仅删除带双重 label 的非内建网络 ----
REMOVED_NETWORKS=0
mapfile -t NCANDS < <(
  docker network ls -q \
    --filter "label=com.docker.compose.project=$PROJECT" \
    --filter "label=$TEST_LABEL_KEY=$TEST_LABEL_VAL" 2>/dev/null || true
)
for nid in "${NCANDS[@]}"; do
  [[ -n "$nid" ]] || continue
  nname="$(docker network inspect --format '{{.Name}}' "$nid" 2>/dev/null || echo '')"
  case "$nname" in
    bridge|host|none|"") continue ;;
  esac
  if verify_both_labels network "$nid"; then
    if docker network rm "$nid" >/dev/null 2>&1; then
      REMOVED_NETWORKS=$((REMOVED_NETWORKS + 1))
      log "已删除带测试 label 的网络 $nname ($nid)"
    fi
  else
    echo "[obs-cleanup] 拒绝删除 label 核验不通过的网络 $nid" >&2
  fi
done

# ---- 6. 命名卷：仅删除带双重 label 的卷（绝不 volume prune） ----
mapfile -t VCANDS < <(
  docker volume ls -q \
    --filter "label=com.docker.compose.project=$PROJECT" \
    --filter "label=$TEST_LABEL_KEY=$TEST_LABEL_VAL" 2>/dev/null || true
)
for vol in "${VCANDS[@]}"; do
  [[ -n "$vol" ]] || continue
  if verify_both_labels volume "$vol"; then
    if docker volume rm "$vol" >/dev/null 2>&1; then
      REMOVED_VOLUMES=$((REMOVED_VOLUMES + 1))
      log "已删除带测试 label 的卷 $vol"
    else
      echo "[obs-cleanup] 警告：卷 $vol 删除失败（可能仍被未带测试 label 的第三方容器占用，不强行处理该第三方容器）" >&2
    fi
  fi
done
fi  # end DOCKER_AVAILABLE == 1

# ---- 7. 临时密钥与测试配置目录清理（路径包含关系强校验） ----
if (( KEEP_RUNTIME == 0 )); then
  RUNTIME_ROOT="$SCRIPT_DIR/.runtime"
  real_root="$(realpath -m "$RUNTIME_ROOT")"
  real_dir="$(realpath -m "$RUN_DIR")"
  if [[ "$real_dir" == "$real_root/$PROJECT" && "$PROJECT" =~ ^wp-r1-obs-[a-z0-9-]+$ ]]; then
    if [[ -d "$real_dir" ]]; then
      if command -v shred >/dev/null 2>&1; then
        find "$real_dir" -maxdepth 2 -type f \( -name '*token*' -o -name '*.env' \) -exec shred -u {} + 2>/dev/null || true
      fi
      rm -rf -- "$real_dir"
      log "已删除本测试 runtime 目录（含临时 token 与 env）: $real_dir"
    fi
  else
    echo "[obs-cleanup] 拒绝删除 runtime 目录：路径越界 $real_dir" >&2
    exit 1
  fi
fi

# ---- 8. 清理后复核：不得残留任何带本测试双 label 的资源 ----
if (( DOCKER_AVAILABLE == 0 )); then
  log "清理完成摘要（无 docker CLI）：project=$PROJECT 本地临时密钥与 runtime 目录已清理。"
  exit 0
fi
rem_c="$(docker ps -aq --filter "label=com.docker.compose.project=$PROJECT" --filter "label=$TEST_LABEL_KEY=$TEST_LABEL_VAL" 2>/dev/null | grep -c . || true)"
rem_n="$(docker network ls -q --filter "label=com.docker.compose.project=$PROJECT" --filter "label=$TEST_LABEL_KEY=$TEST_LABEL_VAL" 2>/dev/null | grep -c . || true)"
rem_v="$(docker volume ls -q --filter "label=com.docker.compose.project=$PROJECT" --filter "label=$TEST_LABEL_KEY=$TEST_LABEL_VAL" 2>/dev/null | grep -c . || true)"

log "清理完成摘要：project=$PROJECT 本次新删容器=$REMOVED_CONTAINERS 网络=$REMOVED_NETWORKS 卷=$REMOVED_VOLUMES；残留(容器/网络/卷)=$rem_c/$rem_n/$rem_v"
if [[ "$rem_c" != "0" || "$rem_n" != "0" || "$rem_v" != "0" ]]; then
  echo "[obs-cleanup] 失败：仍有带本测试 label 的资源未清理干净，请人工核查（未越权处理任何第三方资源）。" >&2
  exit 1
fi
exit 0
