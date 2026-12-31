#!/usr/bin/env bash
# Q-02 收口（决定文档 + CHANGELOG §5 披露）发布脚本 —— 交有 GitHub 写权限会话执行
#
# 硬纪律：
#   - 创建 / 复用 `base=dev`、非 Draft、Open 的普通 PR；绝不执行 merge、绝不开启 auto-merge（按指令本 PR 保持不合并）；
#   - 普通 push 分支 `docs/q-02-d3-nogo-decision-20261230`（无 --force、无 amend、绝不 push dev/main）；
#   - 净变更严格只允许 2 个文件：`CHANGELOG.md` 与 `docs/iteration/r1-q-02-d3-gate-and-deferral-decision-2026-12-30.md`，
#     且 CHANGELOG 相对 origin/dev 必须仅新增 2 行（Pdm §5 定稿原文）；
#   - 只会自动发布 `comments/q02-pr-pmo-signoff.txt`（Pmo 本人已签署原文，幂等去重）；
#     绝不自动发布任何待签模板（Arc/Qa/Ops 模板须本人确认签名后另行发布）；
#   - 不修改任何文件内容（脚本只读取 bundle 导入分支建 PR 与发评论，连回填提交都不做，保证 PR diff 恒为 2 文件）。
#
# 用法：
#   GH_TOKEN=... bash publish-pr.sh             # 或 gh 已登录：bash publish-pr.sh
#   POST_PMO_COMMENT=0 bash publish-pr.sh       # 只推分支与建 PR，不代发 Pmo 评论（留手动贴）
#   bash publish-pr.sh --self-test-local [repo] # 离线自测（不联网、不 push、不建 PR、不发评论）
set -euo pipefail

REPO="Rick-C173/woodpecker"
BRANCH="docs/q-02-d3-nogo-decision-20261230"
BASE_SHA="4b675c8bec4aaf284b25c66c4a02edb83c2435a7"
PR_TITLE="docs(iteration): Q-02 D3 No-Go 延期执行决定与 Release Notes 披露原文落库"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BUNDLE_FILE="$SCRIPT_DIR/q02-closeout.bundle"
PR_BODY_FILE="$SCRIPT_DIR/pr-body.md"
PMO_COMMENT_FILE="$SCRIPT_DIR/comments/q02-pr-pmo-signoff.txt"
CL_FILE="CHANGELOG.md"
DOC_FILE="docs/iteration/r1-q-02-d3-gate-and-deferral-decision-2026-12-30.md"

log() { printf '[publish-q02] %s\n' "$*" >&2; }
die() { printf '[publish-q02][ERROR] %s\n' "$*" >&2; exit 1; }

[ "$BRANCH" != "dev" ] && [ "$BRANCH" != "main" ] || die "拒绝操作受保护分支：$BRANCH"

verify_branch_safety() {
  local repo_dir="$1"
  git -C "$repo_dir" cat-file -e "${BASE_SHA}^{commit}" 2>/dev/null || die "本地缺少 origin/dev 基线 $BASE_SHA"
  git -C "$repo_dir" merge-base --is-ancestor "$BASE_SHA" "refs/heads/$BRANCH" || die "分支未基于 $BASE_SHA"
  [ "$(git -C "$repo_dir" rev-parse "refs/heads/$BRANCH^")" = "$BASE_SHA" ] || log "提示：分支在基线上有多个提交（将按净 diff 严格校验）"

  python3 - "$repo_dir" "$BASE_SHA" "$BRANCH" "$CL_FILE" "$DOC_FILE" <<'PYEOF'
import hashlib, subprocess, sys
repo_dir, base, branch, cl_file, doc_file = sys.argv[1:6]
def g(*a):
    return subprocess.check_output(['git', '-C', repo_dir, *a], text=True)
names = sorted(g('diff', '--name-only', base, 'refs/heads/' + branch).split())
assert names == sorted([cl_file, doc_file]), f'净变更必须严格为 2 个目标文件，实际：{names}'

doc_bytes = subprocess.check_output(['git', '-C', repo_dir, 'show', f'refs/heads/{branch}:{doc_file}'])
assert hashlib.sha256(doc_bytes).hexdigest() == '3a9310f2aff2a55f17e817abb49c8cb39a3661e0bd535a5253f36702cc41014c', 'Pdm 决定文档字节哈希不匹配'

base_cl = g('show', f'{base}:{cl_file}')
new_cl = g('show', f'refs/heads/{branch}:{cl_file}')
release_text = ('**检索质量已知限制（本轮未做真实模型阈值标定）**：本轮候选版完成了基于确定性向量的 PostgreSQL 混合检索、查询改写开关、迁移与安全回归门禁验证，但**真实模型检索阈值未经真实模型标定**（`Q-02` 因 P3-8 安全修复容量优先让位、脚本承接容量未满足而未在窗口内启动批量标定，延期至后续迭代）。候选版保持保守默认配置：`QUERY_REWRITE_ENABLED` **默认关闭（`false`）**、`QUERY_REWRITE_MIN_RUNES` 默认 `10`、向量检索在模型条目未显式设置 `params.min_similarity` 时使用默认余弦距离上限 `max_distance=0.85`（约对应余弦相似度下限 `0.15`），未配置 `params.min_relevance` 时不做 rerank 分数截断。将本候选版用于实际业务前，请根据您实际选用的 embedding / rerank / chat 模型与语料分布校准 `params.min_similarity`、`params.min_relevance` 后再开启查询改写；不同模型阈值不可直接照搬。')
assert release_text in new_cl, 'CHANGELOG 未包含 §5 定稿原文'
reverted = new_cl.replace('\n\n' + release_text + '\n\n### 安全\n', '\n\n### 安全\n', 1)
assert reverted == base_cl, 'CHANGELOG 除新增 §5 文案外改动了其他条目！'

# Check no private leaks in the 2 changed files
for name, data in [(doc_file, doc_bytes), (cl_file, new_cl.encode('utf-8'))]:
    s = data.decode('utf-8')
    for bad in ['/home/trae', 'acl-private/', 'P3-8-a', 'P3-8-b', 'P3-8-c', 'P3-8-d', 'P3-8-e', 'C:\\Users']:
        assert bad not in s, f'{name} contains private token {bad}'
print('[safety] 文件白名单、CHANGELOG 仅增 §5 原文、Pdm 文档哈希与无泄露检查全部通过')
PYEOF

  if git -C "$repo_dir" show-ref --verify --quiet refs/remotes/origin/dev; then
    git -C "$repo_dir" merge-tree --write-tree refs/remotes/origin/dev "refs/heads/$BRANCH" >/dev/null \
      || die "分支与当前 origin/dev 存在合并冲突，中止（脚本绝不自动 rebase/force）"
  fi
  log "安全门禁通过"
}

if [ "${1:-}" = "--self-test-local" ]; then
  LOCAL_REPO_ARG="${2:-$(cd "$SCRIPT_DIR/.." && pwd)}"
  for cmd in git python3; do command -v "$cmd" >/dev/null 2>&1 || die "缺少 $cmd"; done
  ST_DIR="$(mktemp -d -t q02-selftest.XXXXXX)"
  trap 'python3 -c "import shutil,sys; p=sys.argv[1]; assert p.startswith(\"/tmp/q02-selftest.\"); shutil.rmtree(p)" "$ST_DIR"' EXIT
  log "离线自测开始（不联网、不 push、不建 PR、不发评论）：$ST_DIR"

  [ -f "$BUNDLE_FILE" ] || die "缺少 $BUNDLE_FILE"
  git clone --quiet --no-local "$LOCAL_REPO_ARG" "$ST_DIR/repo"
  cd "$ST_DIR/repo"
  git cat-file -e "${BASE_SHA}^{commit}" || die "本地仓库缺基线 commit"
  git checkout -q --detach "$BASE_SHA"
  git branch -D "$BRANCH" >/dev/null 2>&1 || true
  git update-ref refs/remotes/origin/dev "$BASE_SHA"
  git bundle verify "$BUNDLE_FILE"
  git fetch -q "$BUNDLE_FILE" "refs/heads/$BRANCH:refs/heads/$BRANCH"

  PATCH_FILES=("$SCRIPT_DIR/patches/"*.patch)
  git apply --check "${PATCH_FILES[@]}"
  log "合并补丁 apply --check 通过"
  git checkout -q "$BRANCH"
  verify_branch_safety "$ST_DIR/repo"

  # Self-audit script source: never merge PR, never post pending templates
  python3 - "$SCRIPT_DIR/publish-pr.sh" <<'PYEOF'
import pathlib, sys, re
lines = pathlib.Path(sys.argv[1]).read_text(encoding='utf-8').splitlines()
for l in lines:
    st = l.strip()
    if not st.startswith(('git ', 'gh ', 'GIT_TERMINAL_PROMPT=', 'PR_URL=', 'PR_INFO=', 'GH_LOGIN=', 'EXISTING_OPEN=')):
        continue
    if re.search(r'\bgit\b.*\bpush\b', st):
        assert '--force' not in st and not re.search(r'\s-f\s', st), f'push with force: {st}'
    if re.search(r'\bgh\s+pr\b', st):
        assert not re.search(r'gh\s+pr\s+merge\b', st) and '--auto-merge' not in st, f'pr merge/auto in cmd: {st}'
        assert 'templates-pending' not in st, f'pr command references templates-pending: {st}'
    if 'gh api' in st and 'POST' in st:
        assert 'templates-pending' not in st, f'POST references templates-pending: {st}'
# Ensure only PMO comment file is posted
post_calls = [l for l in lines if l.lstrip().startswith('out = subprocess.run(') and "'POST'" in l]
assert len(post_calls) == 1 and 'issues/{issue}/comments' in post_calls[0] and 'templates-pending' not in post_calls[0], post_calls
print('[self-test] git push 无 force、gh pr 无 merge/auto、POST 仅针对收口 PR 自身评论断言通过')
PYEOF

  # Check Pmo comment text exists & no private tokens
  python3 - "$PMO_COMMENT_FILE" <<'PYEOF'
import pathlib, sys, hashlib
b = pathlib.Path(sys.argv[1]).read_bytes()
assert hashlib.sha256(b).hexdigest() == '2c2bef18f11d9c0022e6e26f513bb020646788424f76bc2e7ce6568039e1f3fd'
s = b.decode('utf-8')
for bad in ['/home/trae', 'acl-private', 'P3-8-a', 'C:\\Users']:
    assert bad not in s
assert '只签 Pmo 本人栏' in s and '2026-12-31 11:01:23' in s
print('[self-test] Pmo 可粘贴原文哈希与无私有泄露断言通过')
PYEOF
  log "离线自测全部通过"
  exit 0
fi

# ---------------- Real run (credential-enabled session only) ----------------
POST_PMO_COMMENT="${POST_PMO_COMMENT:-1}"
for cmd in git python3 gh; do command -v "$cmd" >/dev/null 2>&1 || die "缺少必需命令：$cmd"; done
[ -f "$BUNDLE_FILE" ] || die "缺少 $BUNDLE_FILE"
[ -f "$PR_BODY_FILE" ] || die "缺少 $PR_BODY_FILE"
[ -f "$PMO_COMMENT_FILE" ] || die "缺少 $PMO_COMMENT_FILE"

if [ -n "${GITHUB_TOKEN:-}" ] && [ -z "${GH_TOKEN:-}" ]; then export GH_TOKEN="$GITHUB_TOKEN"; fi
if [ -z "${GH_TOKEN:-}" ]; then
  gh auth status --hostname github.com >/dev/null 2>&1 || die "未检测到 GH_TOKEN 且 gh 未登录"
fi
GH_LOGIN="$(gh api user --jq '.login' 2>/dev/null || true)"
[ -n "$GH_LOGIN" ] || die "gh api user 调用失败"
log "GitHub 认证可用（token 登录名：$GH_LOGIN）"

WORK_ROOT="$(mktemp -d -t q02-publish.XXXXXX)"
trap 'python3 -c "import shutil,sys; p=sys.argv[1]; assert p.startswith(\"/tmp/q02-publish.\"); shutil.rmtree(p)" "$WORK_ROOT"' EXIT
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
    log "远端分支已包含本包提交，基于远端分支继续（不回退、不覆盖）"
    git -C "$CLONE_DIR" checkout -q -B "$BRANCH" "$ORIGIN_BRANCH_REF"
  else
    die "远端分支 $BRANCH 与本包提交分叉，中止（绝不 force）。"
  fi
else
  git -C "$CLONE_DIR" checkout -q -B "$BRANCH" "$BUNDLE_REF"
fi

verify_branch_safety "$CLONE_DIR"
cd "$CLONE_DIR"

if git ls-remote origin "refs/heads/$BRANCH" | grep -q .; then
  git fetch origin "refs/heads/$BRANCH:$ORIGIN_BRANCH_REF"
  git merge-base --is-ancestor "$ORIGIN_BRANCH_REF" HEAD || die "远端分支非本地祖先，中止（绝不 force）。"
fi
log "普通 git push 推送分支 $BRANCH（无 --force）"
GIT_TERMINAL_PROMPT=0 git -c "credential.helper=!gh auth git-credential" -c credential.interactive=false push -u origin "refs/heads/$BRANCH:refs/heads/$BRANCH"

# Reuse existing open PR on this head or create a new base=dev PR (never merge)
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
  log "创建新 PR（base=dev，非 Draft；脚本绝不 merge）"
  PR_URL="$(gh pr create --repo "$REPO" --base dev --head "$BRANCH" --title "$PR_TITLE" --body-file "$PR_BODY_FILE")"
  PR_NUM="${PR_URL##*/}"
fi

PR_INFO="$(gh pr view "$PR_NUM" --repo "$REPO" --json number,url,state,isDraft,baseRefName,headRefName,mergedAt,autoMergeRequest)"
python3 - "$PR_INFO" <<'PYEOF'
import json, sys
d = json.loads(sys.argv[1])
assert d['baseRefName'] == 'dev', d
assert d['headRefName'] == 'docs/q-02-d3-nogo-decision-20261230', d
assert d['state'] == 'OPEN' and d['mergedAt'] is None and d['isDraft'] is False and d.get('autoMergeRequest') is None, d
print('[verify] PR 校验通过（OPEN / base=dev / 未合并 / 无 auto-merge）：', d['url'])
PYEOF

PMO_COMMENT_URL=""
if [ "$POST_PMO_COMMENT" = "1" ]; then
  PMO_COMMENT_URL="$(PYTHONDONTWRITEBYTECODE=1 python3 - "$PMO_COMMENT_FILE" "$PR_NUM" <<'PYEOF'
import json, subprocess, sys, pathlib
body = pathlib.Path(sys.argv[1]).read_text(encoding='utf-8')
issue = int(sys.argv[2])
norm = lambda s: (s or '').replace('\r\n', '\n').strip()

# List existing comments (paginate-safe decode)
out = subprocess.run(['gh', 'api', '--paginate', f'repos/Rick-C173/woodpecker/issues/{issue}/comments?per_page=100'], capture_output=True, text=True, check=True).stdout
s = out.strip()
dec = json.JSONDecoder(); idx = 0; comments = []
while idx < len(s):
    while idx < len(s) and s[idx].isspace(): idx += 1
    if idx >= len(s): break
    arr, end = dec.raw_decode(s, idx)
    comments.extend(arr); idx = end

found = [c for c in comments if norm(c.get('body', '')) == norm(body)]
if found:
    cid = sorted(found, key=lambda c: int(c['id']))[0]['id']
else:
    payload = json.dumps({'body': body}, ensure_ascii=False).encode('utf-8')
    out = subprocess.run(['gh', 'api', '-X', 'POST', f'repos/Rick-C173/woodpecker/issues/{issue}/comments', '--input', '-'], input=payload, capture_output=True, check=True).stdout
    cid = json.loads(out.decode('utf-8'))['id']

chk = json.loads(subprocess.run(['gh', 'api', f'repos/Rick-C173/woodpecker/issues/comments/{cid}'], capture_output=True, check=True).stdout.decode('utf-8'))
assert norm(chk['body']) == norm(body), 'Read-back Pmo comment mismatch'
assert chk['html_url'].startswith('https://github.com/Rick-C173/woodpecker/pull/') and '#issuecomment-' in chk['html_url']
print(chk['html_url'])
PYEOF
)" || die "Pmo 已签评论发布/核验失败（PR 本身已建好，可排查后重跑脚本）"
  log "Pmo 已签评论已发布/复用并核验：$PMO_COMMENT_URL"
else
  log "按 POST_PMO_COMMENT=0 未代发评论；可手动将 $PMO_COMMENT_FILE 内容贴到 $PR_URL"
fi

cat <<EOF

================ Q-02 发布完成（base=dev、保持不合并、脚本未 merge） ================
PR URL            : $PR_URL
分支              : $BRANCH
提交 SHA          : $(git rev-parse HEAD)
PR 变更文件数     : 2（CHANGELOG.md + Q-02 决定文档）
Pmo 已签评论链接  : ${PMO_COMMENT_URL:-（未代发，手动贴 comments/q02-pr-pmo-signoff.txt）}
待本人签署         : Arc、Qa、Ops 三栏（模板在 templates-pending/，脚本未代发，须本人确认签名后发布）
合并说明          : 按指令本 PR 保持不合并（脚本不 merge、不开 auto-merge）；是否合入由 owner/有权限会话决定。
硬时限提醒        : 2026-12-31 12:00 前完成四栏签署 + 决定 PR + CHANGELOG 披露收口跟踪（延期签署 Pdm 已签，余三方与 Pmo 栏）。
EOF
