#!/usr/bin/env bash
# NB-4 AC-10 第二层（隔离 Docker L2）一键执行与强制清理入口。
#
# 用法：
#   COMPOSE_PROJECT_NAME=wp-r1-obs-ac10a bash tests/obs/run_ac10_l2.sh
#   或直接：
#   bash tests/obs/run_ac10_l2.sh --project wp-r1-obs-ac10a
#   bash tests/obs/run_ac10_l2.sh --project wp-r1-obs-ac10a --cleanup-only   # 只做强制清理
#   bash tests/obs/run_ac10_l2.sh --project wp-r1-obs-ac10a --selftest       # 只跑离线自测（不需要 Docker）
#
# 可选参数：
#   --skip-build   复用已存在的 woodpecker-obs-test:nb-4-obs 镜像（调试使用）
#   --keep-env     测试结束后保留环境（默认绝不保留：EXIT/INT/TERM trap 强制调用 cleanup.sh）
#   -h, --help     显示帮助
#
# 安全保证：
#   - COMPOSE_PROJECT_NAME 必须匹配 ^wp-r1-obs-[a-z0-9-]+$；若环境已设置 COMPOSE_PROJECT_NAME 且非法，
#     即使传了 --project 也在启动前明确报错，避免环境变量隐式流向子进程造成误操作。
#   - 所有 docker compose 调用都显式携带 -p "$PROJECT" 与 COMPOSE_PROJECT_NAME="$PROJECT"。
#   - 正常结束、断言失败、Ctrl-C、SIGTERM、未捕获异常，均触发 trap 执行 cleanup.sh，
#     只清理带 com.docker.compose.project=$PROJECT 且 io.woodpecker.test=nb-4-obs 的资源。
#
# 退出码：
#   0 = AC-10 第二层全部硬断言通过且清理完成
#   1 = 断言/链路失败（证据已归档到 tests/obs/artifacts/）
#   2 = 环境或前置交付物未就绪 / 安全护栏拒绝（BLOCKED，绝不宣称通过）

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd -P)"

usage() {
  sed -n '2,34p' "$0" | sed 's/^# \{0,1\}//'
}

PROJECT="${COMPOSE_PROJECT_NAME:-}"
CLEANUP_ONLY=0
SELFTEST_ONLY=0
KEEP_ENV=0
KEEP_ENV_SET_BY_USER=0
PY_ARGS=()

while (($#)); do
  case "$1" in
    --project|-p)
      [[ $# -ge 2 ]] || { echo "错误：--project 缺少参数" >&2; exit 2; }
      # 若环境 COMPOSE_PROJECT_NAME 已显式设置且与 --project 不同，仅允许环境值本身也是合法 wp-r1-obs-* 时才允许覆盖
      PROJECT="$2"
      shift 2
      ;;
    --cleanup-only)
      CLEANUP_ONLY=1
      shift
      ;;
    --selftest)
      SELFTEST_ONLY=1
      shift
      ;;
    --skip-build)
      PY_ARGS+=(--skip-build)
      shift
      ;;
    --keep-env)
      KEEP_ENV=1
      KEEP_ENV_SET_BY_USER=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "错误：未知参数 '$1'" >&2
      usage >&2
      exit 2
      ;;
  esac
done

# 若外部环境 COMPOSE_PROJECT_NAME 非空，必须先自身合法（防止环境残留非法名污染）
if [[ -n "${COMPOSE_PROJECT_NAME:-}" && ! "${COMPOSE_PROJECT_NAME}" =~ ^wp-r1-obs-[a-z0-9-]+$ ]]; then
  echo "拒绝执行：环境变量 COMPOSE_PROJECT_NAME='${COMPOSE_PROJECT_NAME}' 不匹配 ^wp-r1-obs-[a-z0-9-]+\$（不得带非法默认 project）。" >&2
  exit 2
fi

# 生成默认项目名：wp-r1-obs-<8位hex>（小写 hex 全部落在 [a-z0-9-] 内）
if [[ -z "$PROJECT" ]]; then
  if command -v od >/dev/null 2>&1; then
    SUFFIX="$(od -An -N4 -tx1 /dev/urandom | tr -d ' \n')"
  else
    SUFFIX="$(python3 -c 'import secrets;print(secrets.token_hex(4))')"
  fi
  PROJECT="wp-r1-obs-${SUFFIX}"
fi

# 严格项目名正则门禁 ^wp-r1-obs-[a-z0-9-]+$
if [[ ! "$PROJECT" =~ ^wp-r1-obs-[a-z0-9-]+$ ]]; then
  echo "拒绝执行：COMPOSE_PROJECT_NAME / --project='$PROJECT' 不匹配 ^wp-r1-obs-[a-z0-9-]+\$" >&2
  exit 2
fi
case "$PROJECT" in
  woodpecker|default|wp-r1-obs-)
    echo "拒绝执行：保留/非法 project '$PROJECT'" >&2
    exit 2
    ;;
esac
if [[ ! "$PROJECT" =~ [a-z0-9]$ ]] || (( ${#PROJECT} > 63 )); then
  echo "拒绝执行：project '$PROJECT' 须以字母/数字结尾且总长 ≤63" >&2
  exit 2
fi

export COMPOSE_PROJECT_NAME="$PROJECT"

if (( SELFTEST_ONLY == 1 )); then
  export PYTHONDONTWRITEBYTECODE=1
  exec python3 "$SCRIPT_DIR/selftest.py" -v
fi

# 清理子进程清理器调用时不得意外触发本脚本二次复杂逻辑
run_cleanup() {
  local orig_rc=$?
  # 防止 trap 重入
  trap - EXIT INT TERM
  local clean_rc=0
  if [[ "$KEEP_ENV" == "1" && "$CLEANUP_ONLY" == "0" ]]; then
    echo "================================================================" >&2
    echo "警告：--keep-env 已设置，测试环境 $PROJECT 未自动清理！" >&2
    echo "临时 token 仍存于 $SCRIPT_DIR/.runtime/$PROJECT（调试完请立即执行）：" >&2
    echo "  bash tests/obs/cleanup.sh --project $PROJECT --force" >&2
    echo "================================================================" >&2
    exit "$orig_rc"
  fi
  echo "[obs-run] 执行强制清理：project=$PROJECT" >&2
  bash "$SCRIPT_DIR/cleanup.sh" --project "$PROJECT" --force || clean_rc=$?
  if (( clean_rc != 0 )); then
    echo "[obs-run] 严重：强制清理返回非零 ($clean_rc)，请立即人工核查带 label 资源！" >&2
    if (( orig_rc == 0 )); then
      orig_rc=1
    fi
  fi
  exit "$orig_rc"
}

if (( CLEANUP_ONLY == 1 )); then
  exec bash "$SCRIPT_DIR/cleanup.sh" --project "$PROJECT" --force
fi

# 先跑离线自测（确保接收器/脱敏/护栏本身可靠，再开始 ~25 分钟的真实链路验收）
echo "[obs-run] 先执行离线自测（webhook 接收器、token 脱敏、label 清理护栏等）..." >&2
PYTHONDONTWRITEBYTECODE=1 python3 "$SCRIPT_DIR/selftest.py" -v

trap run_cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

echo "[obs-run] COMPOSE_PROJECT_NAME=$COMPOSE_PROJECT_NAME，启动 AC-10 第二层验收..." >&2
echo "[obs-run] 所需环境：Docker Engine + Compose >=2.24.4、PG17+pgvector、Redis 8、Prometheus、Alertmanager；前置代码：NB-4 PR-1~PR-5 已合入。" >&2

cd "$REPO_ROOT"
set +e
PYTHONDONTWRITEBYTECODE=1 python3 "$SCRIPT_DIR/run_ac10_l2.py" --project "$PROJECT" "${PY_ARGS[@]}"
py_rc=$?
set -e

# 若存在上次遗留旧容器导致启动前失败，run_cleanup 也会按 label 安全兜底清理
exit "$py_rc"
