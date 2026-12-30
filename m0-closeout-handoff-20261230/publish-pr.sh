#!/usr/bin/env bash
# R1 M0 收口 v2.2 最终交接一键脚本（分支推送、建 PR、原样发布已签本人评论原文、凭真实链接回填报告）
#
# 本脚本绝不执行的事（硬编码约束）：
#   - 绝不 merge PR、绝不开 auto-merge（不调用任何 merge 接口）；
#   - 绝不 --force / -f 推送、绝不 amend 已提交、绝不推送 dev/main；
#   - 绝不代写/伪造任何他人评论正文（只原样发布 comments/ 内已签本人出具的 .txt 字节，或用户通过环境变量提供的 Ops 原文）；
#   - 绝不回填未经 GitHub API 实际核验存在的评论链接；① 必须两条链接同时核验通过才改判达成；
#   - 绝不修改除以下 2 个白名单文档外的任何文件：
#       docs/iteration/r1-m0-closeout-2026-12-29.md
#       docs/iteration/round-1-iteration-plan.md（仅 §11.3 Pmo 行的 PLAN_M0_1_STATUS 标记块）
#
# 用法（在具备 GitHub 写权限的环境执行）：
#   GH_TOKEN=... bash publish-pr.sh
#   默认行为：普通推送分支 docs/r1-m0-closeout-20261230（远端已有 5e37698，为 fast-forward）→ 创建/复用 base=dev PR →
#     1) 将 comments/pr34-01-pdm.txt、comments/pr34-02-arc.txt 原样发布到 PR #34（已存在则复用，幂等不重复发）；
#     2) 将 comments/m0pr-03-qa-3.txt 原样发布到收口 PR；若提供了 Ops 原文（环境变量 OPS_COMMENT_FILE 或存在
#        comments/m0pr-04-ops-3.txt）则一并原样发布，否则跳过并在输出明确提示（不代写）；
#     3) 将⑦已签配套评论原文（Qa⑦、后端A⑦、Pmo⑦，及可选 OPS_114A_COMMENT_FILE）原样发布到收口 PR；
#     4) 凭 API 核验后的真实评论 URL 普通追加提交回填报告与计划 Pmo 行并普通 push，再次核验 PR 未合并。
#
# 可选环境变量：
#   POST_SIGNED_COMMENTS=0        # 不代发评论，只扫描 PR #34 与收口 PR 已有评论匹配原文（适合 owner 手动贴后跑脚本回填）
#   OPS_COMMENT_FILE=/path.txt    # Ops ③ 评论原文路径（Pmo 未获 Ops 原文，需用户取回后提供）
#   OPS_114A_COMMENT_FILE=/path   # Ops ⑦ 评论原文路径（可选）
#   PDM1_COMMENT_URL / ARC1_COMMENT_URL   # 手动已发的①评论 URL（脚本会 API 读取核验正文与预期原文一致后才采用）
#
# 离线自测（不联网、不 push、不建 PR、不发评论）：
#   bash publish-pr.sh --self-test-local [本地仓库路径]
set -euo pipefail

REPO="Rick-C173/woodpecker"
BRANCH="docs/r1-m0-closeout-20261230"
BASE_SHA="4b675c8bec4aaf284b25c66c4a02edb83c2435a7"
PR_TITLE="docs(iteration): R1 M0 收口 v2.2——①③签署留链、⑦锁定锚点核验与花名册闭环"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BUNDLE_FILE="$SCRIPT_DIR/m0-closeout.bundle"
PR_BODY_FILE="$SCRIPT_DIR/pr-body.md"
REPORT_REL="docs/iteration/r1-m0-closeout-2026-12-29.md"
PLAN_REL="docs/iteration/round-1-iteration-plan.md"

log() { printf '[publish-m0-v22] %s\n' "$*" >&2; }
die() { printf '[publish-m0-v22][ERROR] %s\n' "$*" >&2; exit 1; }

[ "$BRANCH" != "dev" ] && [ "$BRANCH" != "main" ] || die "拒绝操作受保护分支：$BRANCH"

verify_branch_safety() {
  local repo_dir="$1"
  git -C "$repo_dir" cat-file -e "${BASE_SHA}^{commit}" 2>/dev/null || die "本地缺少基线 commit $BASE_SHA"
  git -C "$repo_dir" merge-base --is-ancestor "$BASE_SHA" "refs/heads/$BRANCH" \
    || die "分支 $BRANCH 未包含指定基线 $BASE_SHA，中止"

  python3 - "$repo_dir" "$BASE_SHA" "$BRANCH" "$REPORT_REL" "$PLAN_REL" <<'PYEOF'
import subprocess, sys
repo_dir, base, branch, report_rel, plan_rel = sys.argv[1:6]
names = subprocess.check_output(['git', '-C', repo_dir, 'diff', '--name-only', base, 'refs/heads/' + branch], text=True).split()
allowed = {report_rel, plan_rel}
extra = sorted(set(names) - allowed)
if extra:
    raise SystemExit(f'存在白名单外净变更文件，中止（绝不强推或自动删改）：{extra}')
forbidden = [n for n in names if n.startswith('web/') or n.startswith('migrations/') or n == 'docs/docs.go' or n.endswith('.go') or n == 'CHANGELOG.md']
if forbidden:
    raise SystemExit(f'禁区文件存在 diff，中止：{forbidden}')
if not names:
    raise SystemExit('分支相对基线无文件变更，异常中止')
print(f'[safety] 净 diff 白名单通过：{names}')
PYEOF

  if git -C "$repo_dir" show-ref --verify --quiet refs/remotes/origin/dev; then
    git -C "$repo_dir" merge-base --is-ancestor "$BASE_SHA" refs/remotes/origin/dev \
      || die "远端 origin/dev 历史不含基线 $BASE_SHA（疑似异常），中止"
    local dev_tip
    dev_tip="$(git -C "$repo_dir" rev-parse refs/remotes/origin/dev)"
    if [ "$dev_tip" != "$BASE_SHA" ]; then
      log "提示：origin/dev 已前进到 $dev_tip（本分支基线 $BASE_SHA）；只做无冲突预检，不改写分支"
    fi
    git -C "$repo_dir" merge-tree --write-tree refs/remotes/origin/dev "refs/heads/$BRANCH" >/dev/null \
      || die "分支与当前 origin/dev（$dev_tip）存在合并冲突，中止（脚本绝不自动 rebase/force）"
  fi
  log "安全门禁通过：基线 $BASE_SHA 为祖先、净变更仅 2 个白名单 .md、与 origin/dev 无冲突"
}

if [ "${1:-}" = "--self-test-local" ]; then
  LOCAL_REPO_ARG="${2:-$(cd "$SCRIPT_DIR/.." && pwd)}"
  for cmd in git python3; do command -v "$cmd" >/dev/null 2>&1 || die "缺少 $cmd"; done
  ST_DIR="$(mktemp -d -t m0-v22-selftest.XXXXXX)"
  trap 'python3 -c "import shutil,sys; p=sys.argv[1]; assert p.startswith(\"/tmp/m0-v22-selftest.\"); shutil.rmtree(p)" "$ST_DIR"' EXIT
  log "离线自测开始（不联网、不 push、不建 PR、不发评论）：$ST_DIR"

  [ -f "$BUNDLE_FILE" ] || die "缺少 bundle：$BUNDLE_FILE"
  git clone --quiet --no-local "$LOCAL_REPO_ARG" "$ST_DIR/repo"
  cd "$ST_DIR/repo"
  git cat-file -e "${BASE_SHA}^{commit}" || die "本地仓库缺少基线 $BASE_SHA"
  git checkout -q --detach "$BASE_SHA"
  git branch -D "$BRANCH" >/dev/null 2>&1 || true
  git update-ref refs/remotes/origin/dev "$BASE_SHA"
  git bundle verify "$BUNDLE_FILE"
  git fetch -q "$BUNDLE_FILE" "refs/heads/$BRANCH:refs/heads/$BRANCH"
  git checkout -q "$BRANCH"
  verify_branch_safety "$ST_DIR/repo"

  # Verify single git am patch cleanly applies onto BASE_SHA (on detached checkout, then restore branch)
  PATCH_FILES=("$SCRIPT_DIR/patches/"*.patch)
  if [ -e "${PATCH_FILES[0]}" ]; then
    git checkout -q --detach "$BASE_SHA"
    git apply --check "${PATCH_FILES[@]}"
    git checkout -q "$BRANCH"
    log "单文件合并补丁在基线 $BASE_SHA 上 apply --check 通过"
  fi

  python3 - "$ST_DIR" "$SCRIPT_DIR" <<'PYEOF'
import pathlib, sys
sys.path.insert(0, sys.argv[2])
import backfill_lib, comment_lib

st = pathlib.Path(sys.argv[1])
repo_dir = st / 'repo'

# 1) comment_lib matching & idempotency unit test (pure in-memory mock)
pdm_txt = (pathlib.Path(sys.argv[2]) / 'comments/pr34-01-pdm.txt').read_text(encoding='utf-8')
arc_txt = (pathlib.Path(sys.argv[2]) / 'comments/pr34-02-arc.txt').read_text(encoding='utf-8')
mock_comments = [{'id': 101, 'html_url': 'https://github.com/Rick-C173/woodpecker/pull/34#issuecomment-101', 'body': pdm_txt}]
assert comment_lib.find_existing(mock_comments, pdm_txt)['id'] == 101
assert comment_lib.find_existing(mock_comments, arc_txt) is None
mock_comments.append({'id': 102, 'html_url': 'https://github.com/Rick-C173/woodpecker/pull/34#issuecomment-102', 'body': arc_txt})
assert comment_lib.find_existing(mock_comments, pdm_txt)['id'] == 101
assert comment_lib.find_existing(mock_comments, arc_txt)['id'] == 102
assert comment_lib.validate_comment_obj(mock_comments[0], 34).endswith('#issuecomment-101')
print('[self-test] comment_lib 原文匹配、幂等与 URL 格式校验断言通过')

PR_URL = 'https://github.com/Rick-C173/woodpecker/pull/8888'
P1 = 'https://github.com/Rick-C173/woodpecker/pull/34#issuecomment-900001'
A1 = 'https://github.com/Rick-C173/woodpecker/pull/34#issuecomment-900002'
Q3 = 'https://github.com/Rick-C173/woodpecker/pull/8888#issuecomment-900003'
O3 = 'https://github.com/Rick-C173/woodpecker/pull/8888#issuecomment-900004'

# Case A: no URLs -> ① must stay 未达成, run twice byte-identical
assert backfill_lib.apply_backfill(repo_dir, PR_URL, 8888) is True
r1 = (repo_dir / backfill_lib.REPORT_REL).read_bytes()
p1 = (repo_dir / backfill_lib.PLAN_REL).read_bytes()
assert backfill_lib.apply_backfill(repo_dir, PR_URL, 8888) is False
assert (repo_dir / backfill_lib.REPORT_REL).read_bytes() == r1
assert (repo_dir / backfill_lib.PLAN_REL).read_bytes() == p1
row1_a = [l for l in r1.decode().splitlines() if l.startswith('| **① 纪要与认领表发布**')][0]
cols_a = [c.strip() for c in row1_a.strip('|').split('|')]
assert cols_a[1].startswith('**未达成**（仅差'), cols_a[1]
assert '5/7 达成（①③④⑤⑥）' not in r1.decode().split('<!-- M0_SUMMARY_START -->')[1].split('<!-- M0_SUMMARY_END -->')[0]
print('[self-test] Case A 无链接不误判达成 + 幂等断言通过')

# Case B: only one of two ① links -> still 未达成
assert backfill_lib.apply_backfill(repo_dir, PR_URL, 8888, pdm1=P1, arc1='') is True
row1_b = [l for l in (repo_dir / backfill_lib.REPORT_REL).read_text().splitlines() if l.startswith('| **① 纪要与认领表发布**')][0]
assert '**未达成**（仅差' in row1_b
print('[self-test] Case B 仅一条链接仍保持①未达成断言通过')

# Case C: both ① links + ③ links -> ① 达成 with links, summary 5/7, still no M0 completion
assert backfill_lib.apply_backfill(repo_dir, PR_URL, 8888, pdm1=P1, arc1=A1, qa3=Q3, ops3=O3) is True
rep_txt = (repo_dir / backfill_lib.REPORT_REL).read_text(encoding='utf-8')
plan_txt = (repo_dir / backfill_lib.PLAN_REL).read_text(encoding='utf-8')
row1_c = [l for l in rep_txt.splitlines() if l.startswith('| **① 纪要与认领表发布**')][0]
assert '**达成（补做达成，原 11:30 逾期不回溯）**' in row1_c
assert P1 in row1_c and A1 in row1_c
assert P1 in plan_txt and A1 in plan_txt and '已验收通过（补做达成' in plan_txt
assert Q3 in rep_txt and O3 in rep_txt
summary_c = rep_txt.split('<!-- M0_SUMMARY_START -->')[1].split('<!-- M0_SUMMARY_END -->')[0]
assert '5/7 达成（①③④⑤⑥' in summary_c and '2/7 未达成（②⑦）' in summary_c
assert '不宣布 M0 完成' in summary_c and '不得打' in summary_c
# Idempotent second run
assert backfill_lib.apply_backfill(repo_dir, PR_URL, 8888, pdm1=P1, arc1=A1, qa3=Q3, ops3=O3) is False
print('[self-test] Case C 双链接核验后改判①达成 + 5/7 汇总 + 幂等断言通过')

# Case D: fake URL rejected
for bad in ['https://github.com/Rick-C173/woodpecker/pull/99999#issuecomment-0', 'https://example.com/fake']:
    try:
        backfill_lib.apply_backfill(repo_dir, PR_URL, 8888, pdm1=bad, arc1=A1)
        raise SystemExit(f'Expected rejection for {bad} but succeeded')
    except ValueError:
        pass
print('[self-test] Case D 非法/伪造格式链接拒绝断言通过')
PYEOF

  verify_branch_safety "$ST_DIR/repo"
  log "离线自测全部通过。相对基线 $BASE_SHA 的最终文件 diff："
  git -C "$ST_DIR/repo" diff --name-only "$BASE_SHA" HEAD
  exit 0
fi

# ---------------- Real run (requires write credentials & gh) ----------------
if [ "${1:-}" = "--no-post-comments" ]; then
  export POST_SIGNED_COMMENTS=0
fi
POST_SIGNED_COMMENTS="${POST_SIGNED_COMMENTS:-1}"

for cmd in git python3 gh; do command -v "$cmd" >/dev/null 2>&1 || die "缺少必需命令：$cmd"; done
[ -f "$PR_BODY_FILE" ] || die "缺少 $PR_BODY_FILE"
[ -f "$BUNDLE_FILE" ] || die "缺少 $BUNDLE_FILE"

if [ -n "${GITHUB_TOKEN:-}" ] && [ -z "${GH_TOKEN:-}" ]; then export GH_TOKEN="$GITHUB_TOKEN"; fi
if [ -z "${GH_TOKEN:-}" ]; then
  gh auth status --hostname github.com >/dev/null 2>&1 || die "未检测到 GH_TOKEN 且 gh 未登录"
fi
GH_LOGIN="$(gh api user --jq '.login' 2>/dev/null || true)"
[ -n "$GH_LOGIN" ] || die "gh api user 调用失败"
log "GitHub 认证可用（token 登录名：$GH_LOGIN；提醒：token 归属不等于本人签署，已签评论效力以正文标识与 Team Agent ID 为准）"
log "评论代发开关 POST_SIGNED_COMMENTS=$POST_SIGNED_COMMENTS（1=原样发布缺失的已签本人 .txt 原文并幂等去重；0=仅扫描已有评论）"

WORK_ROOT="$(mktemp -d -t r1-m0-v22-publish.XXXXXX)"
trap 'python3 -c "import shutil,sys; p=sys.argv[1]; assert p.startswith(\"/tmp/r1-m0-v22-publish.\"); shutil.rmtree(p)" "$WORK_ROOT"' EXIT
CLONE_DIR="$WORK_ROOT/repo"
log "创建隔离干净全量 clone：$CLONE_DIR"
git clone "https://github.com/$REPO.git" "$CLONE_DIR"
git -C "$CLONE_DIR" fetch origin refs/heads/dev:refs/remotes/origin/dev
git -C "$CLONE_DIR" bundle verify "$BUNDLE_FILE" >&2
git -C "$CLONE_DIR" fetch "$BUNDLE_FILE" "refs/heads/$BRANCH:refs/remotes/bundle/$BRANCH" >&2

BUNDLE_REF="refs/remotes/bundle/$BRANCH"
ORIGIN_BRANCH_REF="refs/remotes/origin/$BRANCH"
git -C "$CLONE_DIR" fetch origin "refs/heads/$BRANCH:$ORIGIN_BRANCH_REF" 2>/dev/null || true

if git -C "$CLONE_DIR" show-ref --verify --quiet "$ORIGIN_BRANCH_REF"; then
  if git -C "$CLONE_DIR" merge-base --is-ancestor "$ORIGIN_BRANCH_REF" "$BUNDLE_REF"; then
    git -C "$CLONE_DIR" checkout -q -B "$BRANCH" "$BUNDLE_REF"
  elif git -C "$CLONE_DIR" merge-base --is-ancestor "$BUNDLE_REF" "$ORIGIN_BRANCH_REF"; then
    log "远端分支已包含本包提交且更新，基于远端分支继续（不回退、不覆盖）"
    git -C "$CLONE_DIR" checkout -q -B "$BRANCH" "$ORIGIN_BRANCH_REF"
  else
    die "远端分支 $BRANCH 与本包提交分叉（non-fast-forward），中止。绝不 force。"
  fi
else
  git -C "$CLONE_DIR" checkout -q -B "$BRANCH" "$BUNDLE_REF"
fi

verify_branch_safety "$CLONE_DIR"
cd "$CLONE_DIR"

PUSH_OPTS=(-c "credential.helper=!gh auth git-credential" -c credential.interactive=false)

if git ls-remote origin "refs/heads/$BRANCH" | grep -q .; then
  git fetch origin "refs/heads/$BRANCH:$ORIGIN_BRANCH_REF"
  git merge-base --is-ancestor "$ORIGIN_BRANCH_REF" HEAD \
    || die "远端分支非本地祖先（non-fast-forward），中止。绝不使用 --force。"
fi
log "执行普通 git push（fast-forward，无 --force）"
GIT_TERMINAL_PROMPT=0 git "${PUSH_OPTS[@]}" push -u origin "refs/heads/$BRANCH:refs/heads/$BRANCH"

# Create or reuse PR
EXISTING_OPEN="$(gh pr list --repo "$REPO" --head "$BRANCH" --state open --json number,url,baseRefName --limit 5)"
PR_NUM="$(python3 - "$EXISTING_OPEN" <<'PYEOF'
import json, sys
a = json.loads(sys.argv[1])
mine = [p for p in a if p.get('baseRefName') == 'dev']
if a and not mine:
    raise SystemExit('同名分支存在打开的 PR 但 base 不是 dev，中止')
print(mine[0]['number'] if mine else '')
PYEOF
)"

if [ -n "$PR_NUM" ]; then
  PR_URL="https://github.com/$REPO/pull/$PR_NUM"
  log "复用已存在的打开 PR：$PR_URL"
else
  ALL_STATE="$(gh pr list --repo "$REPO" --head "$BRANCH" --state all --json number,state,mergedAt --limit 10)"
  python3 - "$ALL_STATE" <<'PYEOF'
import json, sys
a = json.loads(sys.argv[1])
if any(p.get('mergedAt') for p in a):
    raise SystemExit('同名分支已有已合并 PR，中止（不 reopen、不合并）')
closed = [p for p in a if p.get('state') == 'CLOSED' and not p.get('mergedAt')]
if closed:
    raise SystemExit(f"同名分支存在已关闭未合并 PR #{closed[0]['number']}，请人工确认后处理（脚本不擅自 reopen）")
PYEOF
  log "创建新 PR（base=dev，非 Draft；脚本绝不 merge）"
  PR_URL="$(gh pr create --repo "$REPO" --base dev --head "$BRANCH" --title "$PR_TITLE" --body-file "$PR_BODY_FILE")"
  PR_NUM="${PR_URL##*/}"
fi

PR_INFO="$(gh pr view "$PR_NUM" --repo "$REPO" --json number,url,state,isDraft,baseRefName,headRefName,mergedAt,autoMergeRequest)"
python3 - "$PR_INFO" "$PR_URL" <<'PYEOF'
import json, sys
d = json.loads(sys.argv[1])
assert d['baseRefName'] == 'dev', d
assert d['headRefName'] == 'docs/r1-m0-closeout-20261230', d
assert d['state'] == 'OPEN' and d['mergedAt'] is None and d['isDraft'] is False and d.get('autoMergeRequest') is None, d
assert d['url'] == sys.argv[2], (d['url'], sys.argv[2])
print('[verify] PR 校验通过：', d['url'])
PYEOF

# ---- Publish / discover signed comments (only exact original text) ----
log "=== 第 1 批：PR #34（① Pdm 与 ① Arc 原文，构成①生效前提）==="
PDM1_URL="$(python3 - "$SCRIPT_DIR" "comments/pr34-01-pdm.txt" "34" "①Pdm" "${POST_SIGNED_COMMENTS}" "${PDM1_COMMENT_URL:-}" <<'PYEOF'
import sys, pathlib
sys.path.insert(0, sys.argv[1])
import comment_lib
body = (pathlib.Path(sys.argv[1]) / sys.argv[2]).read_text(encoding='utf-8')
print(comment_lib.sync_one_real(int(sys.argv[3]), body, sys.argv[4], post_enabled=(sys.argv[5] == '1'), forced_url=sys.argv[6]))
PYEOF
)" || die "① Pdm 评论处理/核验失败（① 不会标记达成）"

ARC1_URL="$(python3 - "$SCRIPT_DIR" "comments/pr34-02-arc.txt" "34" "①Arc" "${POST_SIGNED_COMMENTS}" "${ARC1_COMMENT_URL:-}" <<'PYEOF'
import sys, pathlib
sys.path.insert(0, sys.argv[1])
import comment_lib
body = (pathlib.Path(sys.argv[1]) / sys.argv[2]).read_text(encoding='utf-8')
print(comment_lib.sync_one_real(int(sys.argv[3]), body, sys.argv[4], post_enabled=(sys.argv[5] == '1'), forced_url=sys.argv[6]))
PYEOF
)" || die "① Arc 评论处理/核验失败（① 不会标记达成）"

log "=== 第 2 批：收口 PR #$PR_NUM（③ Qa、③ Ops 原文若提供、⑦ 已签配套原文）==="
QA3_URL="$(python3 - "$SCRIPT_DIR" "comments/m0pr-03-qa-3.txt" "$PR_NUM" "③Qa" "${POST_SIGNED_COMMENTS}" <<'PYEOF'
import sys, pathlib
sys.path.insert(0, sys.argv[1])
import comment_lib
body = (pathlib.Path(sys.argv[1]) / sys.argv[2]).read_text(encoding='utf-8')
print(comment_lib.sync_one_real(int(sys.argv[3]), body, sys.argv[4], post_enabled=(sys.argv[5] == '1')))
PYEOF
)" || log "警告：③ Qa 评论处理未成功（③ 已判达成不受链接影响，链接留待下次重跑回填）"

OPS3_URL=""
OPS3_SRC="${OPS_COMMENT_FILE:-$SCRIPT_DIR/comments/m0pr-04-ops-3.txt}"
if [ -n "${OPS_COMMENT_FILE:-}" ] && [ ! -f "$OPS_COMMENT_FILE" ]; then
  die "指定了 OPS_COMMENT_FILE 但文件不存在：$OPS_COMMENT_FILE"
fi
if [ -f "$OPS3_SRC" ]; then
  OPS3_URL="$(PYTHONPATH="$SCRIPT_DIR" python3 - "$OPS3_SRC" "$PR_NUM" "${POST_SIGNED_COMMENTS}" <<'PYEOF'
import sys, pathlib
import comment_lib
body = pathlib.Path(sys.argv[1]).read_text(encoding='utf-8')
print(comment_lib.sync_one_real(int(sys.argv[2]), body, '③Ops', post_enabled=(sys.argv[3] == '1')))
PYEOF
)" || log "警告：③ Ops 评论处理失败（原文文件见 $OPS3_SRC）"
fi

if [ -z "$OPS3_URL" ] && [ ! -f "$OPS3_SRC" ]; then
  log "重要提示：未获得 Ops ③ 签署评论原文（$OPS3_SRC 不存在）。按不代签纪律脚本绝不代写 Ops 评论，已跳过该条发布；请从 Ops 取得原文后设 OPS_COMMENT_FILE=/path 重跑本脚本补发并回填链接。"
fi

# Supplementary ⑦ archive comments (non-fatal if individual post fails)
for pair in "comments/m0pr-05-qa-7.txt:⑦Qa行" "comments/m0pr-06-bea-7.txt:⑦后端A行" "comments/m0pr-07-pmo-7.txt:⑦Pmo行"; do
  REL="${pair%%:*}"; LABEL="${pair#*:}"
  PYTHONPATH="$SCRIPT_DIR" python3 - "$SCRIPT_DIR/$REL" "$PR_NUM" "${POST_SIGNED_COMMENTS}" "$LABEL" <<'PYEOF' || log "警告：$LABEL 补充评论处理失败（不影响主流程）"
import sys, pathlib
import comment_lib
body = pathlib.Path(sys.argv[1]).read_text(encoding='utf-8')
u = comment_lib.sync_one_real(int(sys.argv[2]), body, sys.argv[4], post_enabled=(sys.argv[3] == '1'))
print(u)
PYEOF
done

if [ -n "${OPS_114A_COMMENT_FILE:-}" ] && [ -f "${OPS_114A_COMMENT_FILE}" ]; then
  PYTHONPATH="$SCRIPT_DIR" python3 - "$OPS_114A_COMMENT_FILE" "$PR_NUM" "${POST_SIGNED_COMMENTS}" <<'PYEOF' || log "警告：Ops ⑦ 补充评论处理失败"
import sys, pathlib
import comment_lib
body = pathlib.Path(sys.argv[1]).read_text(encoding='utf-8')
u = comment_lib.sync_one_real(int(sys.argv[2]), body, '⑦Ops行(外部原文文件)', post_enabled=(sys.argv[3] == '1'))
print(u)
PYEOF
fi

# ---- Backfill with verified URLs only ----
log "回填报告与计划 Pmo 行（仅使用已核验真实 URL）"
python3 "$SCRIPT_DIR/backfill_lib.py" "$CLONE_DIR" "$PR_URL" "$PR_NUM" "$PDM1_URL" "$ARC1_URL" "$QA3_URL" "$OPS3_URL"
verify_branch_safety "$CLONE_DIR"

if ! git -C "$CLONE_DIR" diff --quiet -- "$REPORT_REL" "$PLAN_REL"; then
  git -C "$CLONE_DIR" add -- "$REPORT_REL" "$PLAN_REL"
  GIT_AUTHOR_NAME="Cold-Team PMO" GIT_AUTHOR_EMAIL="pmo-agent@localhost" \
  GIT_COMMITTER_NAME="Cold-Team PMO" GIT_COMMITTER_EMAIL="pmo-agent@localhost" \
    git -C "$CLONE_DIR" commit -q -m "docs(iteration): 凭真实评论链接回填 M0 ① 达成判定与收口 PR 状态"
  # Non-fast-forward pre-check before ordinary push
  git -C "$CLONE_DIR" fetch origin "refs/heads/$BRANCH:$ORIGIN_BRANCH_REF"
  git -C "$CLONE_DIR" merge-base --is-ancestor "$ORIGIN_BRANCH_REF" HEAD || die "回填推送非快进，中止（绝不 force）"
  GIT_TERMINAL_PROMPT=0 git -C "$CLONE_DIR" "${PUSH_OPTS[@]}" push origin "HEAD:refs/heads/$BRANCH"
  log "已普通追加提交并普通 push 回填（未 amend、未 force）"
else
  log "报告与计划已是最新状态，无需生成回填提交（幂等）"
fi

FINAL_SHA="$(git -C "$CLONE_DIR" rev-parse HEAD)"
REPORT_PERMALINK="https://github.com/$REPO/blob/$FINAL_SHA/$REPORT_REL"
PR_INFO_FINAL="$(gh pr view "$PR_NUM" --repo "$REPO" --json state,mergedAt,baseRefName)"

python3 - "$PR_INFO_FINAL" "$PR_URL" "$FINAL_SHA" "$REPORT_PERMALINK" "$PDM1_URL" "$ARC1_URL" "$QA3_URL" "$OPS3_URL" <<'PYEOF'
import json, sys
d = json.loads(sys.argv[1])
assert d['state'] == 'OPEN' and d['mergedAt'] is None and d['baseRefName'] == 'dev', d
pr_url, sha, perma, p1, a1, q3, o3 = sys.argv[2:]
m1_done = bool(p1 and a1)
print(f"""
================ 发布与回填执行完毕（未 merge、未 force） ================
收口 PR URL          : {pr_url}（OPEN / base=dev / 脚本未合并）
分支最终 HEAD SHA    : {sha}
报告 commit 固定链接 : {perma}
① Pdm 评论链接       : {p1 or '未发布/未核验到（①未生效）'}
① Arc 评论链接       : {a1 or '未发布/未核验到（①未生效）'}
① 生效状态           : {'达成（补做达成，原 11:30 逾期不回溯）' if m1_done else '未达成（仅差双评论发布留链）'}
③ Qa 评论链接        : {q3 or '待回填'}
③ Ops 评论链接       : {o3 or '待 Ops 原文提供后补发/补登（③已按 owner 转认判达成）'}
当前 M0 汇总         : {('5/7 达成（①③④⑤⑥）、2/7 未达成（②⑦）' if m1_done else '4/7 达成（③④⑤⑥）、3/7 未达成（①②⑦）')}
⑦ 下一步             : 仍未达成——需 Ops 原件落盘归档核验 + 锚点收敛确认（报告 §4.5 模板 1）或双锚点追认（模板 2A/2B）+ 公共口径实质一致性确认（模板 3）。
② 下一步             : 需 owner 审查合入本收口 PR 并拍板 KD-01 日常合并方式。
硬纪律               : 当前不宣布 M0 完成，不得打 v0.2.0-rc.1 或任何 rc tag。
======================================================================""")
PYEOF
