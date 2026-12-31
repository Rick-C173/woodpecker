#!/usr/bin/env bash
# M0 收口 v2.3 交接脚本：复用已存在的收口 PR（实测为 PR #41）、补发 3 段 Ops 原文评论并凭真实链接回填
#
# 硬纪律（脚本自身）：
#   - 不 merge PR、不开 auto-merge；--no-force 之外的推送一律拒绝，绝不 amend、绝不 push dev/main；
#   - 不新建重复 PR（自动复用 head=docs/r1-m0-closeout-20261230 且 base=dev 的打开 PR，即 PR #41）；
#   - 绝不代写评论正文（只原样发布 comments/ 内本人出具的 .txt 字节；已存在相同原文的评论复用其链接、不重发）；
#   - 不修改除 2 个白名单文档外的任何文件；
#   - 默认不修改 PR 正文（如需同步更新 PR #41 正文，传 UPDATE_PR_BODY=1 或手动 gh pr edit）。
#
# 用法（交有 GitHub 写权限会话执行）：
#   GH_TOKEN=... bash publish-pr.sh                       # 自动推分支 + 复用 PR #41 + 补发缺失的 3 段 Ops 评论 + 回填链接
#   POST_SIGNED_COMMENTS=0 bash publish-pr.sh             # 人工手动贴完后执行：不代发，只扫描已有评论回填真实链接
#   UPDATE_PR_BODY=1 bash publish-pr.sh                   # 额外把最新 pr-body.md 同步到 PR #41 正文（需有权限会话显式选择）
#   bash publish-pr.sh --self-test-local [本地仓库路径]     # 离线自测（不联网、不 push、不建/改 PR、不发评论）
set -euo pipefail

REPO="Rick-C173/woodpecker"
BRANCH="docs/r1-m0-closeout-20261230"
BASE_SHA="4b675c8bec4aaf284b25c66c4a02edb83c2435a7"
PR_TITLE="docs(iteration): R1 M0 收口 v2.3——⑦ 路径 A 改判达成（6/7 仅剩②）与③ Ops 归档核验"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BUNDLE_FILE="$SCRIPT_DIR/m0-closeout.bundle"
PR_BODY_FILE="$SCRIPT_DIR/pr-body.md"
REPORT_REL="docs/iteration/r1-m0-closeout-2026-12-29.md"
PLAN_REL="docs/iteration/round-1-iteration-plan.md"

log() { printf '[publish-m0-v23] %s\n' "$*" >&2; }
die() { printf '[publish-m0-v23][ERROR] %s\n' "$*" >&2; exit 1; }

[ "$BRANCH" != "dev" ] && [ "$BRANCH" != "main" ] || die "拒绝操作受保护分支：$BRANCH"

verify_branch_safety() {
  local repo_dir="$1"
  git -C "$repo_dir" cat-file -e "${BASE_SHA}^{commit}" 2>/dev/null || die "本地缺少基线 commit $BASE_SHA"
  git -C "$repo_dir" merge-base --is-ancestor "$BASE_SHA" "refs/heads/$BRANCH" \
    || die "分支未包含指定基线 $BASE_SHA，中止"

  python3 - "$repo_dir" "$BASE_SHA" "$BRANCH" "$REPORT_REL" "$PLAN_REL" <<'PYEOF'
import subprocess, sys
repo_dir, base, branch, report_rel, plan_rel = sys.argv[1:6]
names = subprocess.check_output(['git', '-C', repo_dir, 'diff', '--name-only', base, 'refs/heads/' + branch], text=True).split()
extra = sorted(set(names) - {report_rel, plan_rel})
if extra:
    raise SystemExit(f'存在白名单外净变更文件，中止：{extra}')
if not names:
    raise SystemExit('分支相对基线无文件变更，中止')
print(f'[safety] 相对 {base[:7]} 净 diff 白名单通过：{names}')
PYEOF

  if git -C "$repo_dir" show-ref --verify --quiet refs/remotes/origin/dev; then
    git -C "$repo_dir" merge-base --is-ancestor "$BASE_SHA" refs/remotes/origin/dev \
      || die "origin/dev 不含基线 $BASE_SHA，中止"
    local dev_tip
    dev_tip="$(git -C "$repo_dir" rev-parse refs/remotes/origin/dev)"
    if [ "$dev_tip" != "$BASE_SHA" ]; then
      log "提示：origin/dev 已前进到 $dev_tip；只做无冲突预检，不自动改写分支"
    fi
    git -C "$repo_dir" merge-tree --write-tree refs/remotes/origin/dev "refs/heads/$BRANCH" >/dev/null \
      || die "分支与当前 origin/dev 存在合并冲突，中止（脚本绝不自动 rebase/force）"
  fi
  log "安全门禁通过：基线祖先正确、净变更仅 2 个白名单 .md、与 origin/dev 无冲突"
}

if [ "${1:-}" = "--self-test-local" ]; then
  LOCAL_REPO_ARG="${2:-$(cd "$SCRIPT_DIR/.." && pwd)}"
  for cmd in git python3; do command -v "$cmd" >/dev/null 2>&1 || die "缺少 $cmd"; done
  ST_DIR="$(mktemp -d -t m0-v23-selftest.XXXXXX)"
  trap 'python3 -c "import shutil,sys; p=sys.argv[1]; assert p.startswith(\"/tmp/m0-v23-selftest.\"); shutil.rmtree(p)" "$ST_DIR"' EXIT
  log "离线自测开始（不联网、不 push、不建/改 PR、不发评论）：$ST_DIR"

  git clone --quiet --no-local "$LOCAL_REPO_ARG" "$ST_DIR/repo"
  cd "$ST_DIR/repo"
  git checkout -q --detach "$BASE_SHA"
  git branch -D "$BRANCH" >/dev/null 2>&1 || true
  git update-ref refs/remotes/origin/dev "$BASE_SHA"
  git bundle verify "$BUNDLE_FILE"
  git fetch -q "$BUNDLE_FILE" "refs/heads/$BRANCH:refs/heads/$BRANCH"

  # Verify full patch applies cleanly on BASE_SHA in detached state
  PATCH_FILES=("$SCRIPT_DIR/patches/"*.patch)
  git apply --check "${PATCH_FILES[@]}"
  log "单文件合并补丁在基线上 apply --check 通过"

  git checkout -q "$BRANCH"
  verify_branch_safety "$ST_DIR/repo"

  PYTHONDONTWRITEBYTECODE=1 python3 - "$ST_DIR" "$SCRIPT_DIR" <<'PYEOF'
import pathlib, sys
sys.path.insert(0, sys.argv[2])
import backfill_lib, comment_lib

st = pathlib.Path(sys.argv[1])
repo_dir = st / 'repo'
cdir = pathlib.Path(sys.argv[2]) / 'comments'
read = lambda n: (cdir / n).read_text(encoding='utf-8')

# 1) Simulate comments already on GitHub today -> only 3 Ops comments missing on PR #41, 0 on PR #34
pr34_existing = [read('pr34-01-pdm.txt'), read('pr34-02-arc.txt')]
assert comment_lib.plan_missing(pr34_existing, [('①Pdm', read('pr34-01-pdm.txt')), ('①Arc', read('pr34-02-arc.txt'))]) == []

pr41_candidates = [
    ('③Qa', read('m0pr-03-qa-3.txt')),
    ('③Ops', read('m0pr-04-ops-3.txt')),
    ('⑦Ops行', read('m0pr-08-ops-7.txt')),
    ('⑦Ops锚点补记', read('m0pr-09-ops-anchor.txt')),
    ('⑦Qa行', read('m0pr-05-qa-7.txt')),
    ('⑦后端A行', read('m0pr-06-bea-7.txt')),
    ('⑦Pmo行', read('m0pr-07-pmo-7.txt')),
]
pr41_existing = [read('m0pr-03-qa-3.txt'), read('m0pr-05-qa-7.txt'), read('m0pr-06-bea-7.txt'), read('m0pr-07-pmo-7.txt')]
missing = comment_lib.plan_missing(pr41_existing, pr41_candidates)
assert [m[0] for m in missing] == ['③Ops', '⑦Ops行', '⑦Ops锚点补记'], [m[0] for m in missing]
print('[self-test] 已发 6 段识别准确；PR #41 待补发恰为 3 段 Ops 且顺序正确')

# After simulated posting of the 3 missing, second scan must find nothing (idempotent, 0 duplicates)
pr41_after = pr41_existing + [m[1] for m in missing]
assert comment_lib.plan_missing(pr41_after, pr41_candidates) == []
assert comment_lib.plan_missing(pr41_after, pr41_candidates) == []
print('[self-test] 模拟补发后二次扫描 0 重复发布（幂等）断言通过')

# 2) Inline table cell marker repair test
broken = '| 字段 | 内容 | <!-- PLAN_M0_1_STATUS_START -->\n旧文本\n<!-- PLAN_M0_1_STATUS_END --> | Pmo |\n'
fixed = backfill_lib.replace_marker_inline(broken, 'PLAN_M0_1_STATUS', '新单行状态')
assert '\n' not in fixed.strip() and fixed.count('|') == 5 and '新单行状态' in fixed
print('[self-test] 行内表格标记单行修复断言通过')

# 3) Partial links -> summary still 6/7, pending URLs shown honestly without fake links
PR_URL = 'https://github.com/Rick-C173/woodpecker/pull/41'
O3 = 'https://github.com/Rick-C173/woodpecker/pull/41#issuecomment-930000001'
O7 = 'https://github.com/Rick-C173/woodpecker/pull/41#issuecomment-930000002'
OA = 'https://github.com/Rick-C173/woodpecker/pull/41#issuecomment-930000003'
Q3 = backfill_lib.KNOWN_QA3_URL

assert backfill_lib.apply_backfill(repo_dir, PR_URL, 41, qa3=Q3, ops3=O3, ops7='', ops_anchor='') is True
rep_txt = (repo_dir / backfill_lib.REPORT_REL).read_text(encoding='utf-8')
l3 = rep_txt.split('<!-- M0_ITEM_3_LINKS_START -->')[1].split('<!-- M0_ITEM_3_LINKS_END -->')[0]
l7 = rep_txt.split('<!-- M0_ITEM_7_LINKS_START -->')[1].split('<!-- M0_ITEM_7_LINKS_END -->')[0]
assert O3 in l3 and '577d4eb7' not in l3 and 'Ops ③ 评论' in l3 and 'O3' not in l3.replace(O3, '')
assert '待有凭据会话在 PR #41 补发后由脚本回填链接' in l7
assert O7 not in l7 and OA not in l7
s_part = rep_txt.split('<!-- M0_SUMMARY_START -->')[1].split('<!-- M0_SUMMARY_END -->')[0]
assert '6/7 达成（①③④⑤⑥⑦' in s_part and '仅剩②' in s_part and '不宣布 M0 完成' in s_part
print('[self-test] 部分链接时判定不回退且未核验链接如实待回填断言通过')

# 4) Full Ops links -> all present, idempotent, plan table single-line, EXIT-07 untouched
assert backfill_lib.apply_backfill(repo_dir, PR_URL, 41, qa3=Q3, ops3=O3, ops7=O7, ops_anchor=OA) is True
assert backfill_lib.apply_backfill(repo_dir, PR_URL, 41, qa3=Q3, ops3=O3, ops7=O7, ops_anchor=OA) is False
rep_txt = (repo_dir / backfill_lib.REPORT_REL).read_text(encoding='utf-8')
l7 = rep_txt.split('<!-- M0_ITEM_7_LINKS_START -->')[1].split('<!-- M0_ITEM_7_LINKS_END -->')[0]
assert O7 in l7 and OA in l7 and '8205790664' in l7 and '8205791807' in l7 and '8205792865' in l7
plan_lines = (repo_dir / backfill_lib.PLAN_REL).read_text(encoding='utf-8').splitlines()
d1_rows = [l for l in plan_lines if l.startswith('| D1 纪要与认领表归档发布链接')]
assert len(d1_rows) == 1 and d1_rows[0].count('|') == 5 and 'PLAN_M0_1_STATUS_END --> |' in d1_rows[0]
assert backfill_lib._appendix_hash(rep_txt) == 'd8fe5f79734823aa6c29bdc81606585c26c2ec814a229859e94f8f67feab7aca'
print('[self-test] 完整链接回填 + 幂等 + 计划表格单行 + test.log SHA 不变断言通过')

# Fake URL rejected
try:
    backfill_lib.apply_backfill(repo_dir, PR_URL, 41, qa3=Q3, ops3='https://github.com/Rick-C173/woodpecker/pull/41#issuecomment-abc')
    raise SystemExit('Expected ValueError for bad URL')
except ValueError:
    pass
print('[self-test] 非数字评论 ID 非法链接拒绝断言通过')
PYEOF

  verify_branch_safety "$ST_DIR/repo"
  log "离线自测全部通过"
  exit 0
fi

# ---------------- Real run (credential-enabled session only) ----------------
if [ "${1:-}" = "--no-post-comments" ]; then export POST_SIGNED_COMMENTS=0; fi
POST_SIGNED_COMMENTS="${POST_SIGNED_COMMENTS:-1}"
UPDATE_PR_BODY="${UPDATE_PR_BODY:-0}"

for cmd in git python3 gh; do command -v "$cmd" >/dev/null 2>&1 || die "缺少必需命令：$cmd"; done
[ -f "$PR_BODY_FILE" ] || die "缺少 pr-body.md"
[ -f "$BUNDLE_FILE" ] || die "缺少 m0-closeout.bundle"

if [ -n "${GITHUB_TOKEN:-}" ] && [ -z "${GH_TOKEN:-}" ]; then export GH_TOKEN="$GITHUB_TOKEN"; fi
if [ -z "${GH_TOKEN:-}" ]; then
  gh auth status --hostname github.com >/dev/null 2>&1 || die "未检测到 GH_TOKEN 且 gh 未登录"
fi
GH_LOGIN="$(gh api user --jq '.login' 2>/dev/null || true)"
[ -n "$GH_LOGIN" ] || die "gh api user 调用失败"
log "GitHub 认证可用（token 登录名：$GH_LOGIN；POST_SIGNED_COMMENTS=$POST_SIGNED_COMMENTS）"

WORK_ROOT="$(mktemp -d -t r1-m0-v23-publish.XXXXXX)"
trap 'python3 -c "import shutil,sys; p=sys.argv[1]; assert p.startswith(\"/tmp/r1-m0-v23-publish.\"); shutil.rmtree(p)" "$WORK_ROOT"' EXIT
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
    die "远端分支与本包提交分叉（non-fast-forward），中止。绝不 force。"
  fi
else
  git -C "$CLONE_DIR" checkout -q -B "$BRANCH" "$BUNDLE_REF"
fi

verify_branch_safety "$CLONE_DIR"
cd "$CLONE_DIR"
PUSH_OPTS=(-c "credential.helper=!gh auth git-credential" -c credential.interactive=false)

if git ls-remote origin "refs/heads/$BRANCH" | grep -q .; then
  git fetch origin "refs/heads/$BRANCH:$ORIGIN_BRANCH_REF"
  git merge-base --is-ancestor "$ORIGIN_BRANCH_REF" HEAD || die "远端分支非本地祖先，中止。绝不 force。"
fi
log "普通 fast-forward 推送分支（无 --force）"
GIT_TERMINAL_PROMPT=0 git "${PUSH_OPTS[@]}" push origin "refs/heads/$BRANCH:refs/heads/$BRANCH"

# Reuse existing open PR (expected PR #41) or create if truly absent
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
  die "未找到 head=$BRANCH 且 base=dev 的打开 PR。按本次纪律脚本不新建 PR，请人工确认 PR #41 状态后重跑。"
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

sync_c() {
  local rel="$1" issue="$2" label="$3"
  PYTHONDONTWRITEBYTECODE=1 PYTHONPATH="$SCRIPT_DIR" python3 - "$SCRIPT_DIR/$rel" "$issue" "$label" "$POST_SIGNED_COMMENTS" <<'PYEOF'
import sys, pathlib, comment_lib
body = pathlib.Path(sys.argv[1]).read_text(encoding='utf-8')
print(comment_lib.sync_one_real(int(sys.argv[2]), body, sys.argv[3], post_enabled=(sys.argv[4] == '1')))
PYEOF
}

log "=== PR #34 ① 两段评论核验（已存在则复用，绝不重发）==="
PDM1_URL="$(sync_c comments/pr34-01-pdm.txt 34 '①Pdm')"
ARC1_URL="$(sync_c comments/pr34-02-arc.txt 34 '①Arc')"

log "=== PR #$PR_NUM 按顺序确保 3 段 Ops 评论（补发缺失项）==="
OPS3_URL="$(sync_c comments/m0pr-04-ops-3.txt "$PR_NUM" '③Ops评论原文')"
OPS7_URL="$(sync_c comments/m0pr-08-ops-7.txt "$PR_NUM" '⑦Ops行原文')"
OA_URL="$(sync_c comments/m0pr-09-ops-anchor.txt "$PR_NUM" '⑦Ops锚点确认补记')"

log "=== 核验已在 PR #$PR_NUM 上的 Qa/后端A/Pmo 评论（只读复用，不重复发）==="
QA3_URL="$(sync_c comments/m0pr-03-qa-3.txt "$PR_NUM" '③Qa评论原文')"
sync_c comments/m0pr-05-qa-7.txt "$PR_NUM" '⑦Qa行原文' >/dev/null || log "提示：Qa⑦ 已发评论核验跳过/异常（链接已在报告常量中）"
sync_c comments/m0pr-06-bea-7.txt "$PR_NUM" '⑦后端A行原文' >/dev/null || log "提示：后端A⑦ 已发评论核验跳过/异常"
sync_c comments/m0pr-07-pmo-7.txt "$PR_NUM" '⑦Pmo行原文' >/dev/null || log "提示：Pmo⑦ 已发评论核验跳过/异常"

log "回填真实评论链接到报告（普通追加，不 amend）"
PYTHONDONTWRITEBYTECODE=1 PYTHONPATH="$SCRIPT_DIR" python3 - "$CLONE_DIR" "$PR_URL" "$PR_NUM" "$QA3_URL" "$OPS3_URL" "$OPS7_URL" "$OA_URL" <<'PYEOF'
import sys, pathlib
import backfill_lib
repo = pathlib.Path(sys.argv[1])
changed = backfill_lib.apply_backfill(
    repo, pr_url=sys.argv[2], pr_num=int(sys.argv[3]),
    qa3=sys.argv[4], ops3=sys.argv[5], ops7=sys.argv[6], ops_anchor=sys.argv[7],
)
print('backfill changed=', changed)
PYEOF

verify_branch_safety "$CLONE_DIR"
if ! git -C "$CLONE_DIR" diff --quiet -- "$REPORT_REL" "$PLAN_REL"; then
  git -C "$CLONE_DIR" add -- "$REPORT_REL" "$PLAN_REL"
  GIT_AUTHOR_NAME="Cold-Team PMO" GIT_AUTHOR_EMAIL="pmo-agent@localhost" \
  GIT_COMMITTER_NAME="Cold-Team PMO" GIT_COMMITTER_EMAIL="pmo-agent@localhost" \
    git -C "$CLONE_DIR" commit -q -m "docs(iteration): 回填 Ops ③/⑦ 与锚点补记的真实评论链接（PR #41）"
  git -C "$CLONE_DIR" fetch origin "refs/heads/$BRANCH:$ORIGIN_BRANCH_REF"
  git -C "$CLONE_DIR" merge-base --is-ancestor "$ORIGIN_BRANCH_REF" HEAD || die "回填推送非快进，中止（绝不 force）"
  GIT_TERMINAL_PROMPT=0 git -C "$CLONE_DIR" "${PUSH_OPTS[@]}" push origin "HEAD:refs/heads/$BRANCH"
  log "已普通追加提交并推送真实链接回填"
else
  log "报告链接已最新（幂等，无需额外提交）"
fi

if [ "$UPDATE_PR_BODY" = "1" ]; then
  log "按 UPDATE_PR_BODY=1 同步更新 PR #$PR_NUM 正文（使用交接包 pr-body.md）"
  gh pr edit "$PR_NUM" --repo "$REPO" --body-file "$PR_BODY_FILE"
fi

FINAL_SHA="$(git -C "$CLONE_DIR" rev-parse HEAD)"
REPORT_PERMALINK="https://github.com/$REPO/blob/$FINAL_SHA/$REPORT_REL"
FINAL_PR_INFO="$(gh pr view "$PR_NUM" --repo "$REPO" --json state,mergedAt,baseRefName)"

python3 - "$FINAL_PR_INFO" "$PR_URL" "$FINAL_SHA" "$REPORT_PERMALINK" "$OPS3_URL" "$OPS7_URL" "$OA_URL" <<'PYEOF'
import json, sys
d = json.loads(sys.argv[1])
assert d['state'] == 'OPEN' and d['mergedAt'] is None and d['baseRefName'] == 'dev', d
pr_url, sha, perma, o3, o7, oa = sys.argv[2:]
print(f"""
================ 在既有 PR #41 补发并回填完毕（未 merge、未 force、未新建 PR） ================
收口 PR URL          : {pr_url}（OPEN / base=dev / 未合并）
分支最新 HEAD SHA    : {sha}
报告 commit 固定链接 : {perma}
Ops ③ 评论链接       : {o3}
Ops ⑦ 行评论链接     : {o7}
Ops 锚点补记链接     : {oa}
当前 M0 计数         : 6/7 达成（①③④⑤⑥⑦，均为补做/逾期补签性质，不回溯原时点）/ 1/7 未达成（仅剩②）
② 剩余动作           : owner/审查会话将本收口 PR 合入 dev（若 dev 已前进须复核最新 tip），并拍板 KD-01 日常合并方式统一落字。
硬纪律               : 当前仍不宣布 M0 完成（须 7/7），不得打 v0.2.0-rc.1 或任何 rc tag。
==================================================================================""")
PYEOF
