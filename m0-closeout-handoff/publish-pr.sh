#!/usr/bin/env bash
# R1 M0 管理项收口 —— 远端推送与建 PR（base=dev、未合并、不 force）交接脚本
#
# 用途：本沙箱未注入 GitHub 写凭据（GH_TOKEN），本地分支与提交已就绪。
# 在具备 GitHub 写权限的环境（设置 GH_TOKEN 环境变量，或 gh auth status 已登录）执行本脚本即可：
#   1) 在隔离的临时干净 clone 中导入本地分支提交（来自同目录 m0-closeout.bundle，不污染调用者当前仓库工作树）；
#   2) 做安全门禁（含 7a43d12 祖先校验、禁区文件零 diff、远端分支非快进中止，绝不使用 --force）；
#   3) 普通 git push 推送分支 docs/r1-m0-closeout-20261229；
#   4) 创建 base=dev、非 Draft、未合并的 PR（正文为 pr-body.md；绝不执行 merge）；
#   5) 以普通追加提交把真实 PR URL 与 M0 ④「已提交未合入」状态回填进报告并再次普通 push（不 amend）；
#   6) 输出真实 PR URL 与最终 commit 固定链接，并在 PR 评论中登记验收链接（幂等，重跑不重复评论）。
#
# 用法：
#   GH_TOKEN=... bash publish-pr.sh
#   bash publish-pr.sh                     # 若 gh 已通过 keyring 登录
#   bash publish-pr.sh --self-test-local /path/to/local/repo
#                                        # 离线自测：不访问 GitHub、不 push、不建 PR，只验证 bundle 导入、安全门禁与回填逻辑
set -euo pipefail

REPO="Rick-C173/woodpecker"
BRANCH="docs/r1-m0-closeout-20261229"
BASE_SHA="7a43d12df6ef7695c40971ec9225e121d86d6990"
PR_TITLE="docs(iteration): R1 M0 管理项收口、OD-07 归档固定链接与 bundle untrack（不合并）"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BUNDLE_FILE="$SCRIPT_DIR/m0-closeout.bundle"
PR_BODY_FILE="$SCRIPT_DIR/pr-body.md"
REPORT_REL="docs/iteration/r1-m0-closeout-2026-12-29.md"

log() { printf '[publish-m0] %s\n' "$*" >&2; }
die() { printf '[publish-m0][ERROR] %s\n' "$*" >&2; exit 1; }

backfill_local() {
  local repo_dir="$1" pr_url="$2" pr_num="$3"
  python3 - "$repo_dir" "$pr_url" "$pr_num" "$REPORT_REL" <<'PYEOF'
import pathlib, re, sys

repo_dir, pr_url, pr_num, report_rel = sys.argv[1:5]
path = pathlib.Path(repo_dir) / report_rel
text = path.read_text(encoding="utf-8")

status_block = f'''<!-- PR_PUBLISH_STATUS_START -->
- **本地与远端分支**：`docs/r1-m0-closeout-20261229` 已普通推送至远端（无 `--force`、无改写历史）。
- **本收口 PR**：**[{pr_url}]({pr_url})**（PR #{pr_num}；经 `gh pr view` 实测 `baseRefName = dev`、`state = OPEN`、`isDraft = false`、`mergedAt = null`，即 **`base=dev`、未合并、普通非 Draft PR**）。
- **回填说明**：本节与 M0 ④ 状态在 PR 真实创建后，由交接脚本按 `gh pr view` 返回结果以**普通追加提交**回填真实链接并普通推送，未 amend、未强推。按指令本 PR 保持不合并。
<!-- PR_PUBLISH_STATUS_END -->'''

m0_row4 = '''<!-- M0_ROW_4_START -->
| **④ `bundle` 处置 PR 已提交或合入**（普通 untrack + `.gitignore *.bundle` PR 已提交或合入，如实记状态；或白名单批准） | **已提交未合入（本收口 PR 已真实创建，满足 M0 ④ 字面；`EXIT-01` ④ 仍待合入生效）** | 远端收口 PR ''' + f'''[{pr_url}]({pr_url})''' + ''' 已创建并实测 `base=dev`、Open、未合并；本分支原子提交 `69a21d684a37a118a2d41c5f78b7f95715e15a46` 完成 `git rm --cached bundle/woodpecker-dev.bundle` + `.gitignore:82` `*.bundle`；`git ls-files bundle/` 空输出、`check-ignore` 命中；bundle 内 ref `13a2d08` 已是 `origin/dev` 祖先（普通删除提交停止跟踪，不改写历史）；方向由用户本次指令给定 | M0 ④ 字面已满足（如实标注「已提交未合入」）；但 `EXIT-01` ④ 最终治理仍要求本变更**合规审查与非作者人类 Approve 后合入 `dev`**（依赖 §8 `ZR-08` 非作者 reviewer）。关联 `ACT-D1-35` | 核验 `Pmo`；合入权限 `owner`/非作者 reviewer（`Pmo` 回填链接已完成） | 原 `D2 2026-12-29 12:00` 提交节点（已逾期，本次为补做提交）、M0 `18:00`（已过）；后续合入按合规审查推进 |
<!-- M0_ROW_4_END -->'''

def replace_block(src, start_tag, end_tag, new_content):
    pattern = re.compile(re.escape(start_tag) + r'.*?' + re.escape(end_tag), re.S)
    new_src, n = pattern.subn(lambda m: new_content, src, count=1)
    if n != 1:
        raise SystemExit(f'marker pair not found exactly once: {start_tag}')
    return new_src

text = replace_block(text, '<!-- PR_PUBLISH_STATUS_START -->', '<!-- PR_PUBLISH_STATUS_END -->', status_block)
text = replace_block(text, '<!-- M0_ROW_4_START -->', '<!-- M0_ROW_4_END -->', m0_row4)
path.write_text(text, encoding="utf-8")
print(f'backfilled report blocks with {pr_url}')
PYEOF
}

verify_branch_safety() {
  local repo_dir="$1"
  git -C "$repo_dir" cat-file -e "${BASE_SHA}^{commit}" 2>/dev/null || git -C "$repo_dir" fetch origin "$BASE_SHA"
  git -C "$repo_dir" merge-base --is-ancestor "$BASE_SHA" "refs/heads/$BRANCH" \
    || die "分支 $BRANCH 未包含指定基线 $BASE_SHA，中止发布"

  local bad
  bad="$(git -C "$repo_dir" diff --name-only "origin/dev...$BRANCH" -- web migrations docs/docs.go '*.go')"
  if [ -n "$bad" ]; then
    die "禁区文件存在 diff，中止发布：$bad"
  fi
  log "安全门禁通过：含基线 $BASE_SHA；web/、migrations/、docs/docs.go、*.go 零 diff"
}

prepare_isolated_clone() {
  local workdir="$1"
  mkdir -p "$workdir"
  local clone_dir="$workdir/repo"
  log "创建隔离干净全量 clone：$clone_dir"
  git clone "https://github.com/$REPO.git" "$clone_dir"
  git -C "$clone_dir" fetch origin refs/heads/dev:refs/remotes/origin/dev

  [ -f "$BUNDLE_FILE" ] || die "找不到分支 bundle：$BUNDLE_FILE"
  git -C "$clone_dir" bundle verify "$BUNDLE_FILE" >&2
  git -C "$clone_dir" fetch "$BUNDLE_FILE" "refs/heads/$BRANCH:refs/remotes/bundle/$BRANCH" >&2

  # 若远端已存在同名分支且非本包祖先，坚决不 force：直接中止
  git -C "$clone_dir" fetch origin "+refs/heads/$BRANCH:refs/remotes/origin/$BRANCH" 2>/dev/null || true
  if git -C "$clone_dir" show-ref --verify --quiet "refs/remotes/origin/$BRANCH"; then
    git -C "$clone_dir" merge-base --is-ancestor "refs/remotes/origin/$BRANCH" "refs/remotes/bundle/$BRANCH" \
      || die "远端分支 $BRANCH 存在非本包祖先的新提交，为防止覆盖已中止（脚本绝不 force push）"
  fi

  git -C "$clone_dir" checkout -B "$BRANCH" "refs/remotes/bundle/$BRANCH"
  verify_branch_safety "$clone_dir"
  echo "$clone_dir"
}

SELF_TEST=0
LOCAL_REPO_ARG=""
if [ "${1:-}" = "--self-test-local" ]; then
  SELF_TEST=1
  LOCAL_REPO_ARG="${2:-/workspace/woodpecker-u3cvz6hz}"
fi

if [ "$SELF_TEST" = "1" ]; then
  ST_DIR="$(mktemp -d -t m0-publish-selftest.XXXXXX)"
  trap 'rm -rf "$ST_DIR"' EXIT
  log "离线自测开始（不访问 GitHub、不 push、不建 PR）：临时目录 $ST_DIR"
  git clone --quiet "$LOCAL_REPO_ARG" "$ST_DIR/repo"
  cd "$ST_DIR/repo"
  git checkout -q --detach "$BASE_SHA"
  git branch -D "$BRANCH" >/dev/null 2>&1 || true
  git update-ref refs/remotes/origin/dev "$BASE_SHA"
  # 直接用 bundle 导入分支（验证 bundle prerequisite 与自包含可用性）
  git bundle verify "$BUNDLE_FILE"
  git fetch -q "$BUNDLE_FILE" "refs/heads/$BRANCH:refs/heads/$BRANCH"
  git checkout -q "$BRANCH"
  verify_branch_safety "$ST_DIR/repo"
  backfill_local "$ST_DIR/repo" "https://github.com/$REPO/pull/9999" "9999"
  # 幂等性测试：再跑一次替换应幂等且无重复块
  backfill_local "$ST_DIR/repo" "https://github.com/$REPO/pull/9999" "9999"
  python3 - "$ST_DIR/repo/$REPORT_REL" <<'PYEOF'
import pathlib, sys
s = pathlib.Path(sys.argv[1]).read_text(encoding='utf-8')
assert s.count('<!-- PR_PUBLISH_STATUS_START -->') == 1
assert s.count('<!-- M0_ROW_4_START -->') == 1
assert 'https://github.com/Rick-C173/woodpecker/pull/9999' in s
assert '已提交未合入（本收口 PR 已真实创建，满足 M0 ④ 字面' in s
print('[self-test] 占位块替换与幂等性断言通过')
PYEOF
  # 测试临时提交（仅本地临时目录，不推送）
  GIT_AUTHOR_NAME="Cold-Team PMO" GIT_AUTHOR_EMAIL="pmo-agent@localhost" \
    git -C "$ST_DIR/repo" -c user.name="Cold-Team PMO" -c user.email="pmo-agent@localhost" \
    commit -qam "docs(iteration): 回填 M0 收口 PR 真实链接与 M0 ④ 已提交未合入状态（self-test）"
  log "离线自测全部通过。分支文件 diff（相对 $BASE_SHA）："
  git -C "$ST_DIR/repo" diff --name-only "$BASE_SHA" HEAD
  exit 0
fi

for cmd in git python3 gh; do
  command -v "$cmd" >/dev/null 2>&1 || die "缺少必需命令：$cmd"
done
[ -f "$PR_BODY_FILE" ] || die "缺少 PR 正文文件：$PR_BODY_FILE"

if [ -n "${GITHUB_TOKEN:-}" ] && [ -z "${GH_TOKEN:-}" ]; then
  export GH_TOKEN="$GITHUB_TOKEN"
fi
if [ -z "${GH_TOKEN:-}" ]; then
  gh auth status --hostname github.com >/dev/null 2>&1 \
    || die "未检测到 GH_TOKEN 且 gh 未登录。请 export GH_TOKEN=<有 write 权限的 token> 后重跑，或先 gh auth login。"
fi

GH_LOGIN="$(gh api user --jq '.login' 2>/dev/null || true)"
[ -n "$GH_LOGIN" ] || die "gh api user 调用失败，token 无效或网络不可达（未输出任何 token 明文）"
log "GitHub 认证可用（登录名：$GH_LOGIN；提醒：token 归属不等于对应角色本人签署）"

WORK_ROOT="$(mktemp -d -t r1-m0-publish.XXXXXX)"
trap 'rm -rf "$WORK_ROOT"' EXIT
CLONE_DIR="$(prepare_isolated_clone "$WORK_ROOT")"
cd "$CLONE_DIR"

PUSH_OPTS=(-c "credential.helper=!gh auth git-credential" -c credential.interactive=false)

# 再次确认远端同名分支不会非快进（双保险；git push 本身也会拒绝非 FF，这里给清晰错误且绝不 force）
if git ls-remote origin "refs/heads/$BRANCH" | grep -q .; then
  git fetch origin "refs/heads/$BRANCH:refs/remotes/origin/$BRANCH"
  git merge-base --is-ancestor "refs/remotes/origin/$BRANCH" HEAD \
    || die "远端分支 $BRANCH 非本地祖先（non-fast-forward），已中止。绝不使用 --force。"
fi

log "执行普通 git push（无 --force）推送 $BRANCH"
GIT_TERMINAL_PROMPT=0 git "${PUSH_OPTS[@]}" push -u origin "refs/heads/$BRANCH:refs/heads/$BRANCH"

# 检查是否已有打开的 PR（幂等复用）；若已有同分支的已合并/已关闭 PR 则如实处理（不擅自 reopen 已合并分支）
EXISTING_OPEN="$(gh pr list --repo "$REPO" --head "$BRANCH" --state open --json number,url,baseRefName --limit 5)"
PR_NUM="$(python3 -c 'import json,sys; a=json.loads(sys.argv[1]); print(a[0]["number"] if a else "")' "$EXISTING_OPEN")"

if [ -n "$PR_NUM" ]; then
  PR_URL="https://github.com/$REPO/pull/$PR_NUM"
  log "复用已存在的打开 PR：$PR_URL"
else
  ALL_STATE="$(gh pr list --repo "$REPO" --head "$BRANCH" --state all --json number,state,mergedAt --limit 10)"
  python3 -c '
import json, sys
a = json.loads(sys.argv[1])
bad = [p for p in a if p.get("mergedAt")]
if bad:
    raise SystemExit(f"同名分支已有已合并 PR #{bad[0][\"number\"]}，为避免误关联而中止（不 reopen、不合并）")
' "$ALL_STATE"

  log "创建新 PR（base=dev，非 Draft，不合并）"
  PR_URL="$(gh pr create --repo "$REPO" --base dev --head "$BRANCH" --title "$PR_TITLE" --body-file "$PR_BODY_FILE")"
  PR_NUM="${PR_URL##*/}"
fi

# 严格验证 PR 真实状态
PR_INFO="$(gh pr view "$PR_NUM" --repo "$REPO" --json number,url,state,isDraft,baseRefName,headRefName,mergedAt)"
python3 -c '
import json, sys
d = json.loads(sys.argv[1])
assert d["baseRefName"] == "dev", f"base 不是 dev: {d}"
assert d["state"] == "OPEN", f"PR 非 OPEN: {d}"
assert d["mergedAt"] is None, f"PR 已合并（不应发生）: {d}"
assert d["isDraft"] is False, f"PR 不是普通非 Draft: {d}"
print("[verify] PR 校验通过：", d["url"], "base=dev state=OPEN merged=false draft=false")
' "$PR_INFO"

# 普通追加提交回填真实 PR URL 与 M0 ④ 状态（不 amend）
backfill_local "$CLONE_DIR" "$PR_URL" "$PR_NUM"
if ! git -C "$CLONE_DIR" diff --quiet -- "$REPORT_REL"; then
  git -C "$CLONE_DIR" add -- "$REPORT_REL"
  GIT_AUTHOR_NAME="Cold-Team PMO" GIT_AUTHOR_EMAIL="pmo-agent@localhost" \
  GIT_COMMITTER_NAME="Cold-Team PMO" GIT_COMMITTER_EMAIL="pmo-agent@localhost" \
    git -C "$CLONE_DIR" commit -q -m "docs(iteration): 回填 M0 收口 PR 真实链接与 M0 ④ 已提交未合入状态"
  GIT_TERMINAL_PROMPT=0 git -C "$CLONE_DIR" "${PUSH_OPTS[@]}" push origin "HEAD:refs/heads/$BRANCH"
  log "已普通追加提交并普通 push 自引用回填"
fi

FINAL_SHA="$(git -C "$CLONE_DIR" rev-parse HEAD)"
REPORT_PERMALINK="https://github.com/$REPO/blob/$FINAL_SHA/$REPORT_REL"
OD02_COMMIT_LINK="https://github.com/$REPO/commit/69a21d684a37a118a2d41c5f78b7f95715e15a46"
OD07_FIXED_LINK="https://github.com/Rick-C173/woodpecker/blob/56d2bdbdfcf319b4cf14b22e95b1738b9e68fc08/docs/iteration/round-1-d1-minutes-2026-12-28.md"

# 幂等评论：仅当尚无本脚本的同 FINAL_SHA 评论时发送
COMMENT_MARKER="<!-- m0-closeout-publish:$FINAL_SHA -->"
EXISTING_COMMENTS="$(gh api "repos/$REPO/issues/$PR_NUM/comments" --jq '.[].body' 2>/dev/null || true)"
if ! printf '%s' "$EXISTING_COMMENTS" | grep -qF "$COMMENT_MARKER"; then
  COMMENT_BODY="$COMMENT_MARKER
**M0 收口提交载体链接（由发布脚本按真实 commit 回填）**
- 本收口 PR：$PR_URL（\`base=dev\`、Open、**未合并**）
- 本报告最终 commit 固定链接（HEAD \`$FINAL_SHA\`）：$REPORT_PERMALINK
- OD-02 untrack 独立提交固定链接：$OD02_COMMIT_LINK
- OD-07 归档发布载体（PR #34 commit 固定链接，保持不合并）：$OD07_FIXED_LINK

**待本人验收/追认提醒（不代签）**：请 \`Pdm\` 与 \`Arc\` 按本报告 §2.3 验收单在 [PR #34](https://github.com/Rick-C173/woodpecker/pull/34) 或本 PR 评论亲签；需 owner 拍板/追认项见报告 §8 \`ZR-01\`～\`ZR-09\`（尤其非作者人类 reviewer 未指定前，任何 \`Rick-C173\` token PR 均不能合法 self-approve）。"
  gh pr comment "$PR_NUM" --repo "$REPO" --body "$COMMENT_BODY" >/dev/null \
    && log "已在 PR 发布最终固定链接评论" || log "警告：PR 评论发布失败（不影响 PR 与提交本身）"
fi

cat <<EOF

================ 发布完成（未合并、未 force） ================
PR URL              : $PR_URL
PR 状态             : OPEN / base=dev / 未合并 / 非 Draft（已经 gh pr view 校验）
分支                : $BRANCH
最终 HEAD SHA       : $FINAL_SHA
报告 commit 固定链接 : $REPORT_PERMALINK
OD-02 commit 链接   : $OD02_COMMIT_LINK
OD-07 发布载体固定链接: $OD07_FIXED_LINK
注意                : 按要求未执行任何合并；M0 ①/②/③/⑥/⑦ 仍需对应角色本人签署/拍板。
==============================================================
EOF
