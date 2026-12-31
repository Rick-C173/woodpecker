#!/usr/bin/env bash
# KD-01 归档与 M0 ②（7/7）收口小 PR 发布脚本（交有凭据会话执行）
#
# 硬纪律：普通 push 分支（无 --force、无 amend、不 push dev/main）；只创建/复用 `base=dev` 普通 Open PR；
#         脚本绝不 merge、不开 auto-merge（是否合入由 owner 决定；若合入请按 KD-01 采用 Squash）。
#         净 diff 严格只允许 2 个指定 .md 文件；表格未转义竖线数严格校验；EXIT-07 与护栏 L883 原文 0 改动。
# 用法：
#   GH_TOKEN=... bash publish-pr.sh
#   bash publish-pr.sh --self-test-local [repo]   # 离线自测（不联网、不 push、不建 PR）
set -euo pipefail

REPO="Rick-C173/woodpecker"
BRANCH="docs/r1-m0-kd01-closeout-20261231"
BASE_SHA="5dc6e06e0a9a9e395e5a818a5d18191302fa77d9"
PR_TITLE="docs(iteration): KD-01 拍板归档与 M0 ② 补做确认达成（M0 计数 7/7，仍禁 rc tag）"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BUNDLE_FILE="$SCRIPT_DIR/m0-kd01.bundle"
PR_BODY_FILE="$SCRIPT_DIR/pr-body.md"
PLAN_REL="docs/iteration/round-1-iteration-plan.md"
REP_REL="docs/iteration/r1-m0-closeout-2026-12-29.md"

log() { printf '[publish-m0-kd01] %s\n' "$*" >&2; }
die() { printf '[publish-m0-kd01][ERROR] %s\n' "$*" >&2; exit 1; }

unesc_pipes_py() {
cat <<'PYEOF'
import re
def upipes(s):
    return sum(1 for m in re.finditer(r'\|', s) if m.start() == 0 or s[m.start()-1] != '\\')
PYEOF
}

verify_branch_safety() {
  local repo_dir="$1"
  git -C "$repo_dir" merge-base --is-ancestor "$BASE_SHA" "refs/heads/$BRANCH" || die "分支未基于 $BASE_SHA"
  if git -C "$repo_dir" show-ref --verify --quiet refs/remotes/origin/dev; then
    git -C "$repo_dir" merge-tree --write-tree refs/remotes/origin/dev "refs/heads/$BRANCH" >/dev/null || die "与当前 origin/dev 冲突，中止（不自动 rebase/force）"
  fi

  python3 - "$repo_dir" "$BASE_SHA" "$BRANCH" "$PLAN_REL" "$REP_REL" <<'PYEOF'
import re, subprocess, sys
repo_dir, base, branch, plan_rel, rep_rel = sys.argv[1:6]
def show(ref, path):
    return subprocess.check_output(['git', '-C', repo_dir, 'show', f'{ref}:{path}'], text=True)
def upipes(s):
    return sum(1 for m in re.finditer(r'\|', s) if m.start() == 0 or s[m.start()-1] != '\\')

names = subprocess.check_output(['git', '-C', repo_dir, 'diff', '--name-only', base, 'refs/heads/' + branch], text=True).split()
assert sorted(names) == sorted([plan_rel, rep_rel]), f'只允许 2 个指定 md 文件，实际：{names}'

b_plan = show(base, plan_rel).splitlines()
n_plan = show('refs/heads/' + branch, plan_rel).splitlines()
assert len(n_plan) == len(b_plan) + 1, '计划应只净增 1 行 KD-01 登记行（且不断行）'

# Guardrail L883 & EXIT-07 L835 must be byte-identical
assert b_plan[882] == n_plan[882] and 'Squash merge' in n_plan[882], '护栏工作流 L883 被改动！'
assert b_plan[834] == n_plan[834] and 'EXIT-07' in n_plan[834], 'EXIT-07 原文行被改动！'

# L1290 Pmo row modified only in 3rd cell with 5 unescaped pipes
old_1290, new_1290 = b_plan[1289], n_plan[1289]
assert old_1290.startswith('| 对齐后的迭代起始基线 SHA |') and new_1290.startswith('| 对齐后的迭代起始基线 SHA |')
op, np = re.split(r'(?<!\\)\|', old_1290), re.split(r'(?<!\\)\|', new_1290)
assert len(op) == len(np) == 6 and op[1] == np[1] and op[2] == np[2] and op[4] == np[4] and upipes(new_1290) == 5, 'L1290 非追加列被改或表格断列'

kd_rows = [l for l in n_plan if l.startswith('| `KD-01` 日常合并方式 owner 拍板归档 |')]
assert len(kd_rows) == 1 and upipes(kd_rows[0]) == 5
kd = kd_rows[0]
for kw in ['2026-12-31', 'Squash', '不回改、不改写 Git 历史', '历史例外登记', '#33', '#35`–`#42', '5dc6e06e0a9a9e395e5a818a5d18191302fa77d9']:
    assert kw in kd, f'KD-01 登记行缺少要素：{kw}'

rep = show('refs/heads/' + branch, rep_rel)
for kw in ['7/7 达成', '达成（补做确认，原时点逾期不回溯）', '仍不宣布可打', '5dc6e06e0a9a9e395e5a818a5d18191302fa77d9', '历史例外登记', 'M0 ② 改判']:
    assert kw in rep, f'收口报告缺少要素：{kw}'
for stale in ['6/7 达成', '仅剩②', '② 未达成']:
    assert stale not in rep, f'收口报告残留过时表述：{stale}'

# Appendix test.log sha unchanged
m = re.search(r'```text\n(\?.*?)```', rep.split('## 附录 A：')[1], re.S)
import hashlib
assert hashlib.sha256(m.group(1).encode()).hexdigest() == 'd8fe5f79734823aa6c29bdc81606585c26c2ec814a229859e94f8f67feab7aca'

# New lines in both files must not add private tokens
for rel in (plan_rel, rep_rel):
    bs = set(show(base, rel).splitlines())
    added = '\n'.join(l for l in show('refs/heads/' + branch, rel).splitlines() if l not in bs)
    for bad in ['/home/trae', 'acl-private/', 'P3-8-a', 'P3-8-b', 'C:\\Users']:
        assert bad not in added, f'新增行包含敏感词 {bad}'
print('[safety] 2 文件白名单、护栏/EXIT-07 原文不动、GFM 表格转义与 7/7 要素校验全部通过')
PYEOF
}

if [ "${1:-}" = "--self-test-local" ]; then
  LOCAL_REPO_ARG="${2:-$(cd "$SCRIPT_DIR/.." && pwd)}"
  for cmd in git python3; do command -v "$cmd" >/dev/null 2>&1 || die "缺少 $cmd"; done
  ST_DIR="$(mktemp -d -t m0kd-selftest.XXXXXX)"
  trap 'python3 -c "import shutil,sys; p=sys.argv[1]; assert p.startswith(\"/tmp/m0kd-selftest.\"); shutil.rmtree(p)" "$ST_DIR"' EXIT
  git clone --quiet --no-local "$LOCAL_REPO_ARG" "$ST_DIR/repo"
  cd "$ST_DIR/repo"
  git checkout -q --detach "$BASE_SHA"
  git branch -D "$BRANCH" >/dev/null 2>&1 || true
  git bundle verify "$BUNDLE_FILE"
  git fetch -q "$BUNDLE_FILE" "refs/heads/$BRANCH:refs/heads/$BRANCH"
  git apply --check "$SCRIPT_DIR/changes.patch"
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
print('[self-test] 脚本执行命令无 merge/force 断言通过')
PYEOF
  log "离线自测全部通过"
  exit 0
fi

for cmd in git python3 gh; do command -v "$cmd" >/dev/null 2>&1 || die "缺少 $cmd"; done
if [ -n "${GITHUB_TOKEN:-}" ] && [ -z "${GH_TOKEN:-}" ]; then export GH_TOKEN="$GITHUB_TOKEN"; fi
if [ -z "${GH_TOKEN:-}" ]; then
  gh auth status --hostname github.com >/dev/null 2>&1 || die "未检测到 GH_TOKEN 且 gh 未登录"
fi

WORK_ROOT="$(mktemp -d -t m0kd-publish.XXXXXX)"
trap 'python3 -c "import shutil,sys; p=sys.argv[1]; assert p.startswith(\"/tmp/m0kd-publish.\"); shutil.rmtree(p)" "$WORK_ROOT"' EXIT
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
if a and not mine:
    raise SystemExit('同名分支存在打开 PR 但 base 不是 dev，中止')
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

echo "发布完成：$PR_URL（脚本未合并；若 owner 决定合入请按 KD-01 使用 Squash merge）"
