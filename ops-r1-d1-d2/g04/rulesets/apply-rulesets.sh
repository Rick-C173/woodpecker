#!/usr/bin/env bash
# G-04 ruleset 应用脚本：默认 dry-run；--apply 前强制备份现有 rulesets 与经典分支保护。
# 补偿机制（woodpecker 无独立已核实 GitHub approval 身份）：强制 1 名非作者人类 reviewer approve，
# 且禁止绕过（bypass_actors=[]），脚本永远不会写入非空 bypass_actors 或 enforcement=disabled/evaluate。
set -euo pipefail

REPO="Rick-C173/woodpecker"
PHASE="d3"
MODE="dry-run"
STRUCTURAL_ONLY=0
CI_YML=""
VERIFIED_SHA=""
ALLOW_UNOBSERVED=0
OUT_DIR=""
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

usage() {
  cat >&2 <<'EOF'
用法:
  apply-rulesets.sh [--phase d3|d4] [--structural-only] [--dry-run] [--ci-yml PATH] [--repo OWNER/REPO] [--out-dir DIR]
  apply-rulesets.sh --apply [--phase d3|d4] [--structural-only] [--ci-yml PATH | --verified-sha SHA] [--allow-unobserved-contexts] [--out-dir DIR]
  apply-rulesets.sh --restore --backup-dir DIR --apply
阶段:
  d3 = 7 个必需检查：workflow-lint lint backend postgres race web postgres-rewrite
  d4 = 8 个必需检查：d3 + api-e2e（仅当 E-04 已将 api-e2e job 合入目标分支 ci.yml 后执行）
  --structural-only = Step A（先只落 PR/禁直推/禁强推/禁删/对话解决规则，不加 required_status_checks）
恢复:
  将备份目录中的 before-rulesets.json 原样恢复（逐个 PUT 回原 id；对备份中不存在的由本脚本新建的 ruleset 不会自动删除，需人工确认后删除）。
EOF
}

RESTORE=0
BACKUP_DIR=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --phase) PHASE="${2:-}"; shift 2 ;;
    --structural-only) STRUCTURAL_ONLY=1; shift ;;
    --dry-run) MODE="dry-run"; shift ;;
    --apply) MODE="apply"; shift ;;
    --ci-yml) CI_YML="${2:-}"; shift 2 ;;
    --verified-sha) VERIFIED_SHA="${2:-}"; shift 2 ;;
    --allow-unobserved-contexts) ALLOW_UNOBSERVED=1; shift ;;
    --repo) REPO="${2:-}"; shift 2 ;;
    --out-dir) OUT_DIR="${2:-}"; shift 2 ;;
    --restore) RESTORE=1; shift ;;
    --backup-dir) BACKUP_DIR="${2:-}"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "未知参数: $1" >&2; usage; exit 2 ;;
  esac
done

command -v jq >/dev/null || { echo "缺少 jq" >&2; exit 3; }
[[ "$PHASE" == "d3" || "$PHASE" == "d4" ]] || { echo "--phase 只接受 d3 或 d4" >&2; exit 2; }

# 还原备份（仅在显式 --restore --backup-dir ... --apply 时执行）
if [[ "$RESTORE" == "1" ]]; then
  [[ "$MODE" == "apply" && -n "$BACKUP_DIR" && -f "$BACKUP_DIR/before-rulesets.json" ]] || { echo "恢复需 --restore --backup-dir <dir> --apply 且存在 before-rulesets.json" >&2; exit 2; }
  command -v gh >/dev/null || { echo "缺少 gh" >&2; exit 3; }
  admin=$(gh api "repos/$REPO" --jq '.permissions.admin // false')
  [[ "$admin" == "true" ]] || { echo "当前 gh 身份不是 $REPO 管理员，拒绝恢复" >&2; exit 4; }
  count=$(jq 'length' "$BACKUP_DIR/before-rulesets.json")
  for ((i=0; i<count; i++)); do
    row=$(jq -c ".[$i]" "$BACKUP_DIR/before-rulesets.json")
    id=$(jq -r '.id' <<<"$row")
    body=$(jq -c '{name,target,enforcement,conditions,rules,bypass_actors}' <<<"$row")
    gh api -X PUT "repos/$REPO/rulesets/$id" --input - <<<"$body" >/dev/null
    echo "已恢复 ruleset id=$id name=$(jq -r '.name' <<<"$body")"
  done
  exit 0
fi

for f in "$SCRIPT_DIR/protect-main.json" "$SCRIPT_DIR/protect-dev.json"; do
  [[ -f "$f" ]] || { echo "缺少规则文件: $f" >&2; exit 2; }
done

render_rule() {
  local src="$1" phase="$2" structural_only="$3"
  jq -c \
    --arg phase "$phase" \
    --argjson structural_only "$structural_only" \
    '
    . as $base
    | if $phase == "d4" then
        .rules |= map(
          if .type == "required_status_checks" then
            .parameters.required_status_checks |= (
              map(select(.context != "api-e2e")) + [{context: "api-e2e"}]
            )
          else . end
        )
      else . end
    | if $structural_only == 1 then
        .rules |= map(select(.type != "required_status_checks"))
      else . end
    # 安全不变量：禁止绕过与放宽 enforcement
    | if .bypass_actors != [] or .enforcement != "active" or .target != "branch" then
        error("safety invariant violated")
      else . end
    ' "$src"
}

P_MAIN=$(render_rule "$SCRIPT_DIR/protect-main.json" "$PHASE" "$STRUCTURAL_ONLY")
P_DEV=$(render_rule "$SCRIPT_DIR/protect-dev.json" "$PHASE" "$STRUCTURAL_ONLY")

expected_contexts() {
  if [[ "$PHASE" == "d4" ]]; then
    printf '%s\n' api-e2e backend lint postgres postgres-rewrite race web workflow-lint | sort -u
  else
    printf '%s\n' backend lint postgres postgres-rewrite race web workflow-lint | sort -u
  fi
}

extract_job_ids() {
  # 零依赖提取 ci.yml 中 jobs: 下的 2 空格缩进 job id（排除注释与嵌套键）
  awk '
    /^jobs:[[:space:]]*$/ { in_jobs=1; next }
    in_jobs && /^[^[:space:]#]/ { in_jobs=0 }
    in_jobs && /^  [A-Za-z0-9_-]+:[[:space:]]*$/ { sub(/^  /,""); sub(/:[[:space:]]*$/,""); print }
  ' "$1" | sort -u
}

validate_contexts_in_ci() {
  local ci_file="$1" label="$2"
  [[ -f "$ci_file" ]] || { echo "ci.yml 不存在: $ci_file" >&2; return 1; }
  local want got missing
  if [[ "$STRUCTURAL_ONLY" == "1" ]]; then
    want=""
  else
    want=$(printf '%s\n' "$P_MAIN" | jq -r '.rules[] | select(.type=="required_status_checks") | .parameters.required_status_checks[].context' | sort -u)
  fi
  if [[ -n "$want" ]]; then
    got=$(extract_job_ids "$ci_file")
    missing=$(comm -23 <(printf '%s\n' "$want") <(printf '%s\n' "$got"))
    if [[ -n "$missing" ]]; then
      echo "[$label] ci.yml ($ci_file) 缺少必需 context 对应的 job: $(echo $missing)" >&2
      return 1
    fi
    # 禁止把 matrix 或 continue-on-error job 设为必需项（针对我们 G-04 拓扑）
    if grep -Eq '^[[:space:]]+continue-on-error:[[:space:]]*true' "$ci_file"; then
      echo "[$label] ci.yml 存在 continue-on-error: true，拒绝启用必需门禁" >&2
      return 1
    fi
  fi
  echo "[$label] ci.yml job 校验通过；本次必需 contexts: ${want:-<structural-only>}"
}

if [[ -n "$CI_YML" ]]; then
  validate_contexts_in_ci "$CI_YML" "local-ci-yml"
fi

if [[ "$MODE" == "dry-run" ]]; then
  echo "DRY-RUN：不会调用任何 gh 写接口。"
  echo "phase=$PHASE structural_only=$STRUCTURAL_ONLY"
  echo "protect-main contexts: $(printf '%s' "$P_MAIN" | jq -c '[.rules[] | select(.type=="required_status_checks") | .parameters.required_status_checks[].context] | if length==0 then [] else (sort) end')"
  echo "protect-dev  contexts: $(printf '%s' "$P_DEV" | jq -c '[.rules[] | select(.type=="required_status_checks") | .parameters.required_status_checks[].context] | if length==0 then [] else (sort) end')"
  if [[ -z "$OUT_DIR" ]]; then
    OUT_DIR=$(mktemp -d /tmp/wp-ruleset-dryrun-XXXXXX)
    echo "渲染结果目录（供审查）: $OUT_DIR"
  fi
  mkdir -p "$OUT_DIR"
  printf '%s\n' "$P_MAIN" > "$OUT_DIR/protect-main.rendered.json"
  printf '%s\n' "$P_DEV" > "$OUT_DIR/protect-dev.rendered.json"
  exit 0
fi

# ---- 以下为 --apply：必须 gh 已登录且为仓库管理员 ----
command -v gh >/dev/null || { echo "缺少 gh CLI" >&2; exit 3; }
gh api user --jq '.login' >/dev/null || { echo "gh 未认证（先 gh auth login 或注入 GH_TOKEN）" >&2; exit 4; }
admin=$(gh api "repos/$REPO" --jq '.permissions.admin // false')
[[ "$admin" == "true" ]] || { echo "当前 gh 身份不是 $REPO 管理员，拒绝修改 ruleset（需要管理员窗口）" >&2; exit 4; }

# 若未给本地 --ci-yml，则逐分支从远端拉取 ci.yml 校验目标 job 已存在于目标分支
if [[ -z "$CI_YML" ]]; then
  for br in main dev; do
    tmp_ci=$(mktemp)
    if gh api "repos/$REPO/contents/.github/workflows/ci.yml?ref=$br" --jq '.content' 2>/dev/null | base64 -d > "$tmp_ci" 2>/dev/null; then
      validate_contexts_in_ci "$tmp_ci" "remote-$br"
    else
      echo "无法读取 $br 分支的 ci.yml，拒绝在 $br 上启用" >&2
      rm -f "$tmp_ci"
      exit 5
    fi
    rm -f "$tmp_ci"
  done
fi

# 必需检查 context 实测核验：指定一个已跑绿的 commit（PR head 或分支 tip），确认每个 context 均出现 completed/success
if [[ "$STRUCTURAL_ONLY" == "0" ]]; then
  if [[ -z "$VERIFIED_SHA" ]]; then
    echo "启用 required_status_checks 必须提供 --verified-sha <已跑绿的 commit SHA>（证明 check-run 名称精确匹配，而非 verify / backend）" >&2
    exit 6
  fi
  if [[ "$ALLOW_UNOBSERVED" == "0" ]]; then
    checks_json=$(gh api "repos/$REPO/commits/$VERIFIED_SHA/check-runs?per_page=100")
    want=$(printf '%s\n' "$P_MAIN" | jq -r '.rules[] | select(.type=="required_status_checks") | .parameters.required_status_checks[].context')
    for ctx in $want; do
      ok=$(jq --arg c "$ctx" '[.check_runs[] | select(.name == $c and .status == "completed" and .conclusion == "success")] | length > 0' <<<"$checks_json")
      [[ "$ok" == "true" ]] || { echo "commit $VERIFIED_SHA 上未发现 completed/success 的 check-run '$ctx'，拒绝启用" >&2; exit 6; }
    done
    echo "已验证 $VERIFIED_SHA 上全部必需 context 均存在 success check-run。"
  fi
fi

if [[ -z "$OUT_DIR" ]]; then
  OUT_DIR="$(pwd)/ruleset-audit-$(date -u +%Y%m%dT%H%M%SZ)"
fi
mkdir -p "$OUT_DIR"
chmod 700 "$OUT_DIR"
printf '%s\n' "$P_MAIN" > "$OUT_DIR/applied-protect-main.json"
printf '%s\n' "$P_DEV" > "$OUT_DIR/applied-protect-dev.json"

# 变更前备份（含 classic branch protection，若存在）
gh api "repos/$REPO/rulesets?per_page=100" > "$OUT_DIR/before-rulesets.json"
for br in main dev; do
  if gh api "repos/$REPO/branches/$br/protection" > "$OUT_DIR/before-classic-$br.json" 2>"$OUT_DIR/before-classic-$br.err"; then
    echo "注意：$br 同时存在经典 branch protection（$OUT_DIR/before-classic-$br.json），请核对其 required_status_checks 是否与本 ruleset 冲突（如旧 smoke）" >&2
  else
    rm -f "$OUT_DIR/before-classic-$br.json"
  fi
done

apply_one() {
  local payload="$1"
  local name id clean
  name=$(jq -r '.name' <<<"$payload")
  id=$(jq -r --arg n "$name" '.[] | select(.name == $n) | .id' "$OUT_DIR/before-rulesets.json" | head -1)
  clean=$(jq -c '{name,target,enforcement,conditions,rules,bypass_actors}' <<<"$payload")
  # 二次防绕过校验：发送给 GitHub 的最终 body 也不得有非空 bypass_actors
  [[ "$(jq -c '.bypass_actors' <<<"$clean")" == "[]" ]] || { echo "内部安全校验失败：bypass_actors 非空" >&2; exit 9; }
  if [[ -n "$id" ]]; then
    gh api -X PUT "repos/$REPO/rulesets/$id" --input - <<<"$clean" > "$OUT_DIR/result-$name.json"
    echo "已更新 ruleset name=$name id=$id -> $(jq -r '._links.self.href // .html_url // "ok"' "$OUT_DIR/result-$name.json")"
  else
    gh api -X POST "repos/$REPO/rulesets" --input - <<<"$clean" > "$OUT_DIR/result-$name.json"
    echo "已新建 ruleset name=$name id=$(jq -r .id "$OUT_DIR/result-$name.json")"
  fi
}

apply_one "$P_MAIN"
apply_one "$P_DEV"
gh api "repos/$REPO/rulesets?per_page=100" > "$OUT_DIR/after-rulesets.json"
echo "完成。审计与回滚目录：$OUT_DIR（回滚：$0 --restore --backup-dir $OUT_DIR --apply）"
