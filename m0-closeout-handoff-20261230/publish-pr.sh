#!/usr/bin/env bash
# R1 M0 收口 v2.1（owner Agent 花名册口径 + ①③⑦ 签署材料与 4b675c8 抽查）—— 推送与建 PR 交接脚本
#
# 用途：生成本包的沙箱无 GitHub 写凭据，本地分支与提交已就绪但未推送、未建 PR。
# 在具备 GitHub 写权限的环境（设置 GH_TOKEN / GITHUB_TOKEN，或 gh 已通过 keyring 登录）执行本脚本即可：
#   1) 在隔离的临时干净 clone 中从同目录 m0-closeout.bundle 导入分支（不污染调用者当前工作树）；
#   2) 安全门禁：基线 4b675c8 祖先校验、相对基线净 diff 白名单仅 2 个指定 .md、禁区零 diff、与当前 origin/dev merge-tree 无冲突、远端同名分支非快进分叉中止；
#   3) 普通 git push 推送分支 docs/r1-m0-closeout-20261230（绝不 --force，绝不推送 dev/main）；
#   4) 创建 base=dev、非 Draft、Open 的普通 PR（正文为 pr-body.md；绝不 merge、不开 auto-merge）；
#   5) 以普通追加提交把真实 PR URL 回填进报告 §1.1 占位块并再次普通 push（不 amend）；
#   6) 幂等发布一条材料索引评论（仅导航链接与待签提醒，不代任何角色签署）。
#
# 备选：若不便运行本脚本，也可在新 clone 中 checkout 4b675c8 后用 git am patches/*.patch 应用合并补丁再自行普通 push 并手动建 PR。
#
# 用法：
#   GH_TOKEN=... bash publish-pr.sh
#   bash publish-pr.sh                     # 若 gh 已通过 keyring 登录
#   bash publish-pr.sh --self-test-local [本地仓库路径]
#                                          # 离线自测：不访问 GitHub、不 push、不建 PR，只验证 bundle 导入、安全门禁与回填幂等性
set -euo pipefail

REPO="Rick-C173/woodpecker"
BRANCH="docs/r1-m0-closeout-20261230"
BASE_SHA="4b675c8bec4aaf284b25c66c4a02edb83c2435a7"
PR_TITLE="docs(iteration): R1 M0 收口 v2.1——①③⑦ 签署材料、4b675c8 抽查与 Agent 口径 §11.4 A 花名册"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BUNDLE_FILE="$SCRIPT_DIR/m0-closeout.bundle"
PR_BODY_FILE="$SCRIPT_DIR/pr-body.md"
REPORT_REL="docs/iteration/r1-m0-closeout-2026-12-29.md"
PLAN_REL="docs/iteration/round-1-iteration-plan.md"
OD07_FIXED_LINK="https://github.com/Rick-C173/woodpecker/blob/56d2bdbdfcf319b4cf14b22e95b1738b9e68fc08/docs/iteration/round-1-d1-minutes-2026-12-28.md"

log() { printf '[publish-m0-v21] %s\n' "$*" >&2; }
die() { printf '[publish-m0-v21][ERROR] %s\n' "$*" >&2; exit 1; }

[ "$BRANCH" != "dev" ] && [ "$BRANCH" != "main" ] || die "拒绝操作受保护分支名：$BRANCH"

backfill_local() {
  local repo_dir="$1" pr_url="$2" pr_num="$3"
  python3 - "$repo_dir" "$pr_url" "$pr_num" "$REPORT_REL" "$BRANCH" <<'PYEOF'
import pathlib, re, sys

repo_dir, pr_url, pr_num, report_rel, branch = sys.argv[1:6]
path = pathlib.Path(repo_dir) / report_rel
text = path.read_text(encoding="utf-8")

status_block = f'''<!-- PR_PUBLISH_STATUS_START -->
- **远端分支**：`{branch}` 已普通推送至远端（无 `--force`、无改写历史）。
- **本收口 PR**：**[{pr_url}]({pr_url})**（PR #{pr_num}；经 `gh pr view` 实测 `baseRefName = dev`、`state = OPEN`、`isDraft = false`、`mergedAt = null`，即 **`base=dev`、Open、未合并、非 Draft**）。
- **回填与合入说明**：本节在 PR 真实创建后，由交接脚本按 `gh pr view` 返回结果以**普通追加提交**回填真实链接并普通推送，未 amend、未强推。脚本**未执行 merge**；本 PR 是否合入及合并方式由 owner/有权限会话按审查流程与 `KD-01` 拍板决定。
<!-- PR_PUBLISH_STATUS_END -->'''

pattern = re.compile(re.escape('<!-- PR_PUBLISH_STATUS_START -->') + r'.*?' + re.escape('<!-- PR_PUBLISH_STATUS_END -->'), re.S)
new_text, n = pattern.subn(lambda _: status_block, text, count=1)
if n != 1:
    raise SystemExit(f'PR_PUBLISH_STATUS marker pair not found exactly once (n={n})')
path.write_text(new_text, encoding="utf-8")
print(f'backfilled report PR status block with {pr_url}')
PYEOF
}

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
    raise SystemExit(f'存在白名单外变更文件，中止：{extra}')
forbidden = [n for n in names if n.startswith('web/') or n.startswith('migrations/') or n == 'docs/docs.go' or n.endswith('.go') or n == 'CHANGELOG.md']
if forbidden:
    raise SystemExit(f'禁区文件存在 diff，中止：{forbidden}')
if not names:
    raise SystemExit('分支相对基线无文件变更，异常中止')
print(f'[safety] diff 白名单通过（相对 {base[:7]} 净变更）：{names}')
PYEOF

  if git -C "$repo_dir" show-ref --verify --quiet refs/remotes/origin/dev; then
    git -C "$repo_dir" merge-base --is-ancestor "$BASE_SHA" refs/remotes/origin/dev \
      || die "远端 origin/dev 历史不含基线 $BASE_SHA（疑似异常改写），中止"
    local dev_tip
    dev_tip="$(git -C "$repo_dir" rev-parse refs/remotes/origin/dev)"
    if [ "$dev_tip" != "$BASE_SHA" ]; then
      log "提示：远端 origin/dev 已前进到 $dev_tip（本分支基线为 $BASE_SHA）；仅做无冲突预检，不自动改写分支"
    fi
    git -C "$repo_dir" merge-tree --write-tree refs/remotes/origin/dev "refs/heads/$BRANCH" >/dev/null \
      || die "分支与当前 origin/dev（$dev_tip）存在合并冲突，中止发布（请通过普通新提交/分支同步处理，脚本绝不 force）"
  fi
  log "安全门禁通过：含基线 $BASE_SHA；净变更仅 2 个白名单 .md；与 origin/dev merge-tree 无冲突"
}

SELF_TEST=0
LOCAL_REPO_ARG=""
if [ "${1:-}" = "--self-test-local" ]; then
  SELF_TEST=1
  LOCAL_REPO_ARG="${2:-$(cd "$SCRIPT_DIR/.." && pwd)}"
fi

if [ "$SELF_TEST" = "1" ]; then
  command -v git >/dev/null 2>&1 || die "缺少 git"
  command -v python3 >/dev/null 2>&1 || die "缺少 python3"
  ST_DIR="$(mktemp -d -t m0-v21-selftest.XXXXXX)"
  trap 'python3 -c "import shutil,sys; p=sys.argv[1]; assert p.startswith(\"/tmp/m0-v21-selftest.\"); shutil.rmtree(p)" "$ST_DIR"' EXIT
  log "离线自测开始（不访问 GitHub、不 push、不建 PR）：临时目录 $ST_DIR"
  [ -f "$BUNDLE_FILE" ] || die "找不到分支 bundle：$BUNDLE_FILE"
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
  backfill_local "$ST_DIR/repo" "https://github.com/$REPO/pull/9999" "9999"
  backfill_local "$ST_DIR/repo" "https://github.com/$REPO/pull/9999" "9999"
  python3 - "$ST_DIR/repo/$REPORT_REL" <<'PYEOF'
import pathlib, sys
s = pathlib.Path(sys.argv[1]).read_text(encoding='utf-8')
assert s.count('<!-- PR_PUBLISH_STATUS_START -->') == 1
assert s.count('<!-- PR_PUBLISH_STATUS_END -->') == 1
assert s.count('https://github.com/Rick-C173/woodpecker/pull/9999') == 2
assert 'base=dev`、Open、未合并、非 Draft' in s
assert '无（Agent 身份，无 GitHub 账号）' in s
assert '基准值，未经实名确认' in s
print('[self-test] PR_PUBLISH_STATUS 占位块幂等性与 v2.1 Agent 口径文本断言通过')
PYEOF
  verify_branch_safety "$ST_DIR/repo"
  GIT_AUTHOR_NAME="Cold-Team PMO" GIT_AUTHOR_EMAIL="pmo-agent@localhost" \
    git -C "$ST_DIR/repo" -c user.name="Cold-Team PMO" -c user.email="pmo-agent@localhost" \
    commit -qam "docs(iteration): 回填 M0 收口 v2.1 PR 真实链接（self-test）"
  log "离线自测全部通过。分支文件 diff（相对 $BASE_SHA，含模拟回填）："
  git -C "$ST_DIR/repo" diff --name-only "$BASE_SHA" HEAD
  exit 0
fi

for cmd in git python3 gh; do
  command -v "$cmd" >/dev/null 2>&1 || die "缺少必需命令：$cmd"
done
[ -f "$PR_BODY_FILE" ] || die "缺少 PR 正文文件：$PR_BODY_FILE"
[ -f "$BUNDLE_FILE" ] || die "缺少分支 bundle：$BUNDLE_FILE"

if [ -n "${GITHUB_TOKEN:-}" ] && [ -z "${GH_TOKEN:-}" ]; then
  export GH_TOKEN="$GITHUB_TOKEN"
fi
if [ -z "${GH_TOKEN:-}" ]; then
  gh auth status --hostname github.com >/dev/null 2>&1 \
    || die "未检测到 GH_TOKEN 且 gh 未登录。请 export GH_TOKEN=<有 write 权限的 token> 后重跑，或先 gh auth login。"
fi

GH_LOGIN="$(gh api user --jq '.login' 2>/dev/null || true)"
[ -n "$GH_LOGIN" ] || die "gh api user 调用失败，token 无效或网络不可达（未输出任何 token 明文）"
log "GitHub 认证可用（当前 token 登录名：$GH_LOGIN；提醒：token 归属不等于任何角色本人签署）"

WORK_ROOT="$(mktemp -d -t r1-m0-v21-publish.XXXXXX)"
trap 'python3 -c "import shutil,sys; p=sys.argv[1]; assert p.startswith(\"/tmp/r1-m0-v21-publish.\"); shutil.rmtree(p)" "$WORK_ROOT"' EXIT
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
    log "远端分支已包含本包提交（可能为上次运行回填后的普通追加提交），基于远端分支继续，不回退、不覆盖"
    git -C "$CLONE_DIR" checkout -q -B "$BRANCH" "$ORIGIN_BRANCH_REF"
  else
    die "远端分支 $BRANCH 与本包提交历史分叉（non-fast-forward），已中止。绝不使用 --force。"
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
    || die "远端分支 $BRANCH 非本地祖先（non-fast-forward），已中止。绝不使用 --force。"
fi

log "执行普通 git push（无 --force）推送 $BRANCH"
GIT_TERMINAL_PROMPT=0 git "${PUSH_OPTS[@]}" push -u origin "refs/heads/$BRANCH:refs/heads/$BRANCH"

EXISTING_OPEN="$(gh pr list --repo "$REPO" --head "$BRANCH" --state open --json number,url,baseRefName --limit 5)"
PR_NUM="$(python3 - "$EXISTING_OPEN" <<'PYEOF'
import json, sys
a = json.loads(sys.argv[1])
mine = [p for p in a if p.get('baseRefName') == 'dev']
if a and not mine:
    raise SystemExit('同名分支已有打开的 PR 但 base 不是 dev，中止')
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
bad = [p for p in a if p.get('mergedAt')]
if bad:
    raise SystemExit(f"同名分支已有已合并 PR #{bad[0]['number']}，为避免误关联而中止（不 reopen、不合并）")
closed = [p for p in a if p.get('state') == 'CLOSED' and not p.get('mergedAt')]
if closed:
    raise SystemExit(f"同名分支存在已关闭未合并 PR #{closed[0]['number']}，请人工确认后再处理（脚本不擅自 reopen）")
PYEOF
  log "创建新 PR（base=dev，非 Draft；脚本绝不 merge）"
  PR_URL="$(gh pr create --repo "$REPO" --base dev --head "$BRANCH" --title "$PR_TITLE" --body-file "$PR_BODY_FILE")"
  PR_NUM="${PR_URL##*/}"
fi

PR_INFO="$(gh pr view "$PR_NUM" --repo "$REPO" --json number,url,state,isDraft,baseRefName,headRefName,mergedAt,autoMergeRequest)"
python3 - "$PR_INFO" <<'PYEOF'
import json, sys
d = json.loads(sys.argv[1])
assert d["baseRefName"] == "dev", f"base 不是 dev: {d}"
assert d["state"] == "OPEN", f"PR 非 OPEN: {d}"
assert d["mergedAt"] is None, f"PR 已合并（不应发生，脚本从不 merge）: {d}"
assert d["isDraft"] is False, f"PR 不是非 Draft: {d}"
assert d.get("autoMergeRequest") is None, f"PR 开启了 auto-merge（不应发生）: {d}"
print("[verify] PR 校验通过：", d["url"], "base=dev state=OPEN merged=false draft=false autoMerge=null")
PYEOF

backfill_local "$CLONE_DIR" "$PR_URL" "$PR_NUM"
verify_branch_safety "$CLONE_DIR"
if ! git -C "$CLONE_DIR" diff --quiet -- "$REPORT_REL"; then
  git -C "$CLONE_DIR" add -- "$REPORT_REL"
  GIT_AUTHOR_NAME="Cold-Team PMO" GIT_AUTHOR_EMAIL="pmo-agent@localhost" \
  GIT_COMMITTER_NAME="Cold-Team PMO" GIT_COMMITTER_EMAIL="pmo-agent@localhost" \
    git -C "$CLONE_DIR" commit -q -m "docs(iteration): 回填 M0 收口 v2.1 PR 真实链接"
  GIT_TERMINAL_PROMPT=0 git -C "$CLONE_DIR" "${PUSH_OPTS[@]}" push origin "HEAD:refs/heads/$BRANCH"
  log "已普通追加提交并普通 push 自引用回填（未 amend、未 force）"
fi

FINAL_SHA="$(git -C "$CLONE_DIR" rev-parse HEAD)"
REPORT_PERMALINK="https://github.com/$REPO/blob/$FINAL_SHA/$REPORT_REL"

COMMENT_MARKER="<!-- m0-closeout-v21-publish:$FINAL_SHA -->"
EXISTING_COMMENTS="$(gh api "repos/$REPO/issues/$PR_NUM/comments" --jq '.[].body' 2>/dev/null || true)"
if ! printf '%s' "$EXISTING_COMMENTS" | grep -qF "$COMMENT_MARKER"; then
  COMMENT_BODY="$COMMENT_MARKER
**M0 收口 v2.1 材料索引（由发布脚本按真实 commit 登记；仅为 Pmo 索引提醒，非任何他人签署）**
- 本收口 PR：$PR_URL（\`base=dev\`、Open、脚本未执行 merge）
- 报告最终 commit 固定链接（HEAD \`$FINAL_SHA\`）：$REPORT_PERMALINK
- ① OD-07 固定底稿（PR #34 保持不合并）：$OD07_FIXED_LINK
- 当前状态：M0 **3/7 达成（④⑤⑥）/ 4/7 未达成（①②③⑦）**，**不宣布 M0 完成、不得打任何 \`rc\` tag**。
- 待本人签署入口（不代签）：
  - ①：请 \`Pdm\`、\`Arc\` 按报告 **§2.3** 在 [PR #34](https://github.com/Rick-C173/woodpecker/pull/34) 发双判据验收评论（owner 已派人收签中）；
  - ③：请 \`Ops\`、\`Qa\` 按报告 **§3.4** 勾选口径并签名发出抽查确认（owner 已派人收签中）；
  - ⑦：实名/login/FTE/后端代表人选已按 owner Agent 口径填列（不再阻塞），**仅差 §11.4 A 六方本人签名行**——按报告 **§4.3.1** 锁定 commit 后由 \`Pdm\`/\`Arc\`/\`Qa\`/后端 A/\`Ops\`/\`Pmo\` 各签本人行（\`Q-02\` 保持条件 Should、版本名 \`v0.2.0-rc.1\` 不变）；
  - ②：本 PR 合入与最新基线复核、\`Arc\` 对 \`4b675c8\` 确认、owner 对 \`KD-01\` 合并方式拍板（见报告 §5、§7）。"
  gh pr comment "$PR_NUM" --repo "$REPO" --body "$COMMENT_BODY" >/dev/null \
    && log "已在 PR 发布材料索引评论" || log "警告：PR 评论发布失败（不影响 PR 与提交本身）"
fi

cat <<EOF

================ 发布执行完毕（脚本未执行 merge、未 force） ================
PR URL               : $PR_URL
PR 状态              : OPEN / base=dev / 脚本执行后仍未合并 / 非 Draft / 无 auto-merge
分支                 : $BRANCH
最终 HEAD SHA        : $FINAL_SHA
报告 commit 固定链接 : $REPORT_PERMALINK
OD-07 发布载体固定链接: $OD07_FIXED_LINK
后续说明             : 本脚本绝不执行 merge；是否合入本 PR 由 owner/有权限会话按审查流程决定。
                       M0 当前 4/7 未达成（①②③⑦），不宣布 M0 完成、不得打 v0.2.0-rc.1 或任何 rc tag。
====================================================================
EOF
