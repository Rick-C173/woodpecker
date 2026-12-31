#!/usr/bin/env bash
# Q-02 链接与 EXIT-07 ③ 证据链回填 —— 小 docs PR 发布脚本（交有凭据会话另开 base=dev PR）
#
# 硬纪律：普通 push 分支（无 --force、无 amend、不 push dev/main）；只创建/复用 `base=dev` 普通 PR；
#         绝不 merge、不开 auto-merge；净 diff 严格只允许 2 个 docs/iteration Markdown 文件且判据列/回填人列不改。
# 用法：
#   GH_TOKEN=... bash publish-pr.sh             # 或 gh 已登录后 bash publish-pr.sh
#   bash publish-pr.sh --self-test-local [repo] # 离线自测（不联网、不 push、不建 PR）
set -euo pipefail

REPO="Rick-C173/woodpecker"
BRANCH="docs/q-02-evidence-backfill-dev-20261231"
BASE_SHA="5dc6e06e0a9a9e395e5a818a5d18191302fa77d9"
PR_TITLE="docs(iteration): Q-02 落库链接回填（PR #42/9170eba）与 EXIT-07 ③ 证据链更新"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BUNDLE_FILE="$SCRIPT_DIR/q02-evidence-backfill.bundle"
PR_BODY_FILE="$SCRIPT_DIR/pr-body.md"
PLAN_REL="docs/iteration/round-1-iteration-plan.md"
DELIV_REL="docs/iteration/r1-d1-d2-pm-deliverables.md"

log() { printf '[publish-q02-backfill] %s\n' "$*" >&2; }
die() { printf '[publish-q02-backfill][ERROR] %s\n' "$*" >&2; exit 1; }

verify_branch_safety() {
  local repo_dir="$1"
  if git -C "$repo_dir" show-ref --verify --quiet refs/remotes/origin/dev; then
    git -C "$repo_dir" merge-tree --write-tree refs/remotes/origin/dev "refs/heads/$BRANCH" >/dev/null || die "分支与当前 origin/dev 有冲突，中止"
  fi
  git -C "$repo_dir" merge-base --is-ancestor "$BASE_SHA" "refs/heads/$BRANCH" || die "分支未基于 $BASE_SHA"
  python3 - "$repo_dir" "$BASE_SHA" "$BRANCH" "$PLAN_REL" "$DELIV_REL" <<'PYEOF'
import subprocess, sys
repo_dir, base, branch, plan_rel, deliv_rel = sys.argv[1:6]
def show(ref, path):
    return subprocess.check_output(['git', '-C', repo_dir, 'show', f'{ref}:{path}'], text=True)
names = subprocess.check_output(['git', '-C', repo_dir, 'diff', '--name-only', base, 'refs/heads/' + branch], text=True).split()
assert sorted(names) == sorted([plan_rel, deliv_rel]), f'只允许 2 个目标 md，实际：{names}'

b_plan = show(base, plan_rel).splitlines()
n_plan = show('refs/heads/' + branch, plan_rel).splitlines()
assert len(b_plan) == len(n_plan), '计划行数不得变化（禁止断行）'

changed = [(o, n) for o, n in zip(b_plan, n_plan) if o != n]
assert len(changed) == 2, f'计划应仅改 2 行，实际改 {len(changed)} 行'
for o, n in changed:
    op, np = o.split('|'), n.split('|')
    assert len(op) == len(np) == 6, '表格列数变化'
    assert op[1] == np[1] and op[2] == np[2] and op[4] == np[4], '第 1/2/4 列（含判据原文或回填人）不得改动'

# Confirm EXIT-07 evidence column & §11.3 link additions contain required evidence
ev_lines = [n for o, n in changed if o.startswith('| **`EXIT-07`')]
assert len(ev_lines) == 1
ev = ev_lines[0]
for kw in ['9170eba05ff7b2803ea7e7f7761f7c219f3fa451', '/pull/42', 'Ops 本人签署仍待补', '①② Must 门禁尚未验收']:
    assert kw in ev, f'EXIT-07 证据列缺少要素：{kw}'

q_rows = [n for o, n in changed if o.startswith('| 真实模型服务与 Q-02 属性')]
assert len(q_rows) == 1 and '产品经理 / 运维' in q_rows[0] and '9170eba05ff7b2803ea7e7f7761f7c219f3fa451' in q_rows[0]

# Deliverables: text-clarification row L557 unchanged
b_d = show(base, deliv_rel).splitlines()
n_d = show('refs/heads/' + branch, deliv_rel).splitlines()
cl_b = [l for l in b_d if l.startswith('| `EXIT-07` 条件项中间态文字澄清确认 |')]
cl_n = [l for l in n_d if l.startswith('| `EXIT-07` 条件项中间态文字澄清确认 |')]
assert cl_b == cl_n and len(cl_b) == 1, '文字澄清行不应改动'

for rel in [plan_rel, deliv_rel]:
    b_set = set(show(base, rel).splitlines())
    added_lines = [l for l in show('refs/heads/' + branch, rel).splitlines() if l not in b_set]
    added_text = '\n'.join(added_lines)
    for bad in ['/home/trae', 'acl-private/', 'P3-8-a', 'P3-8-b', 'C:\\Users']:
        assert bad not in added_text, f'new lines introduce forbidden token {bad}'
print('[safety] 2 文件白名单、仅第 3 列单元格追加、判据/回填人/文字澄清行不变、要素齐全断言全部通过')
PYEOF
}

if [ "${1:-}" = "--self-test-local" ]; then
  LOCAL_REPO_ARG="${2:-$(cd "$SCRIPT_DIR/.." && pwd)}"
  for cmd in git python3; do command -v "$cmd" >/dev/null 2>&1 || die "缺少 $cmd"; done
  ST_DIR="$(mktemp -d -t q02ev-selftest.XXXXXX)"
  trap 'python3 -c "import shutil,sys; p=sys.argv[1]; assert p.startswith(\"/tmp/q02ev-selftest.\"); shutil.rmtree(p)" "$ST_DIR"' EXIT
  git clone --quiet --no-local "$LOCAL_REPO_ARG" "$ST_DIR/repo"
  cd "$ST_DIR/repo"
  git checkout -q --detach "$BASE_SHA"
  git branch -D "$BRANCH" >/dev/null 2>&1 || true
  git bundle verify "$BUNDLE_FILE"
  git fetch -q "$BUNDLE_FILE" "refs/heads/$BRANCH:refs/heads/$BRANCH"
  git apply --check "$SCRIPT_DIR/changes.patch"
  log "净 diff 补丁 apply --check 通过"
  git checkout -q "$BRANCH"
  verify_branch_safety "$ST_DIR/repo"

  python3 - "$SCRIPT_DIR/publish-pr.sh" <<'PYEOF'
import pathlib, sys, re
for l in pathlib.Path(sys.argv[1]).read_text(encoding='utf-8').splitlines():
    st = l.strip()
    if not st.startswith(('git ', 'gh ', 'GIT_TERMINAL_PROMPT=', 'PR_URL=', 'PR_INFO=')):
        continue
    if 'git' in st and 'push' in st:
        assert '--force' not in st, st
    if re.search(r'gh\s+pr\s+merge\b', st) or '--auto-merge' in st:
        raise SystemExit(f'Forbidden merge cmd: {st}')
print('[self-test] 脚本无 merge/force 命令断言通过')
PYEOF
  log "离线自测全部通过"
  exit 0
fi

for cmd in git python3 gh; do command -v "$cmd" >/dev/null 2>&1 || die "缺少 $cmd"; done
if [ -n "${GITHUB_TOKEN:-}" ] && [ -z "${GH_TOKEN:-}" ]; then export GH_TOKEN="$GITHUB_TOKEN"; fi
if [ -z "${GH_TOKEN:-}" ]; then
  gh auth status --hostname github.com >/dev/null 2>&1 || die "未检测到 GH_TOKEN 且 gh 未登录"
fi

WORK_ROOT="$(mktemp -d -t q02ev-publish.XXXXXX)"
trap 'python3 -c "import shutil,sys; p=sys.argv[1]; assert p.startswith(\"/tmp/q02ev-publish.\"); shutil.rmtree(p)" "$WORK_ROOT"' EXIT
CLONE_DIR="$WORK_ROOT/repo"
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
    git -C "$CLONE_DIR" checkout -q -B "$BRANCH" "$ORIGIN_BRANCH_REF"
  else
    die "远端分支与本包提交分叉，中止（绝不 force）。"
  fi
else
  git -C "$CLONE_DIR" checkout -q -B "$BRANCH" "$BUNDLE_REF"
fi

verify_branch_safety "$CLONE_DIR"
cd "$CLONE_DIR"

if git ls-remote origin "refs/heads/$BRANCH" | grep -q .; then
  git fetch origin "refs/heads/$BRANCH:$ORIGIN_BRANCH_REF"
  git merge-base --is-ancestor "$ORIGIN_BRANCH_REF" HEAD || die "非快进，中止（绝不 force）。"
fi
GIT_TERMINAL_PROMPT=0 git -c "credential.helper=!gh auth git-credential" -c credential.interactive=false push -u origin "refs/heads/$BRANCH:refs/heads/$BRANCH"

EXISTING_OPEN="$(gh pr list --repo "$REPO" --head "$BRANCH" --state open --json number,url,baseRefName --limit 5)"
PR_NUM="$(python3 - "$EXISTING_OPEN" <<'PYEOF'
import json, sys
a = json.loads(sys.argv[1])
mine = [p for p in a if p.get('baseRefName') == 'dev']
print(mine[0]['number'] if mine else '')
PYEOF
)"

if [ -n "$PR_NUM" ]; then
  PR_URL="https://github.com/$REPO/pull/$PR_NUM"
  log "复用已存在打开 PR：$PR_URL"
else
  PR_URL="$(gh pr create --repo "$REPO" --base dev --head "$BRANCH" --title "$PR_TITLE" --body-file "$PR_BODY_FILE")"
  PR_NUM="${PR_URL##*/}"
  log "已创建新 PR：$PR_URL"
fi

PR_INFO="$(gh pr view "$PR_NUM" --repo "$REPO" --json number,url,state,isDraft,baseRefName,mergedAt,autoMergeRequest)"
python3 - "$PR_INFO" <<'PYEOF'
import json, sys
d = json.loads(sys.argv[1])
assert d['baseRefName'] == 'dev' and d['state'] == 'OPEN' and d['mergedAt'] is None and d['isDraft'] is False and d.get('autoMergeRequest') is None, d
print('[verify] PR 校验通过（base=dev / OPEN / 未合并 / 无 auto-merge）：', d['url'])
PYEOF

echo "发布完成（base=dev，脚本未执行合并，合入由 owner/审查会话决定）：$PR_URL"
