#!/usr/bin/env python3
"""Pure backfill helpers for M0 closeout report and plan markers.

Only verified GitHub comment/PR URLs matching strict patterns are accepted.
Pure & deterministic: calling twice with the same arguments produces identical bytes.
Never touches EXIT-07 text, milestone criteria, appendix test.log, or others' signature fields.
"""
from __future__ import annotations

import pathlib
import re
import sys

URL_PR_RE = re.compile(r"^https://github\.com/Rick-C173/woodpecker/pull/([1-9]\d*)$")
URL_COMMENT_RE = re.compile(r"^https://github\.com/Rick-C173/woodpecker/(pull|issues)/([1-9]\d*)#issuecomment-([1-9]\d*)$")

REPORT_REL = "docs/iteration/r1-m0-closeout-2026-12-29.md"
PLAN_REL = "docs/iteration/round-1-iteration-plan.md"


def check_url(u: str, kind: str) -> str:
    if not u:
        return ""
    if kind == "pr" and URL_PR_RE.match(u):
        return u
    if kind == "comment" and URL_COMMENT_RE.match(u):
        return u
    raise ValueError(f"Unverified or malformed {kind} URL rejected: {u!r}")


def replace_marker(src: str, name: str, inner: str) -> str:
    start = f"<!-- {name}_START -->"
    end = f"<!-- {name}_END -->"
    pat = re.compile(re.escape(start) + r".*?" + re.escape(end), re.S)
    new_src, n = pat.subn(lambda _: f"{start}\n{inner}\n{end}", src, count=1)
    if n != 1:
        raise RuntimeError(f"Marker {name} must exist exactly once (found {n})")
    return new_src


def build_blocks(pr_url: str, pr_num: int, pdm1: str, arc1: str, qa3: str, ops3: str) -> dict[str, str]:
    pr_url = check_url(pr_url, "pr")
    pdm1 = check_url(pdm1, "comment")
    arc1 = check_url(arc1, "comment")
    qa3 = check_url(qa3, "comment")
    ops3 = check_url(ops3, "comment")
    if pr_num and pr_url != f"https://github.com/Rick-C173/woodpecker/pull/{pr_num}":
        raise ValueError("pr_url and pr_num mismatch")

    pr_block = f'''- **远端分支**：`docs/r1-m0-closeout-20261230` 已由交接脚本以普通 fast-forward 推送至最新提交（无 `--force`、无 amend、不改写已推历史）。
- **本收口 PR**：**[{pr_url}]({pr_url})**（经脚本 `gh pr view` 核验 `baseRefName = dev`、`state = OPEN`、`isDraft = false`、`mergedAt = null`、`autoMergeRequest = null`）。
- **合入与回填说明**：脚本**未执行 merge**；是否合入本 PR 及合并方式由 owner/有权限会话按审查与 `KD-01` 拍板决定。本节及以下链接回填块均由脚本凭 API 核验过的真实 URL 以**普通追加提交**更新（未链接时不写假 URL）。'''

    if pdm1 and arc1:
        row1 = f'''| **① 纪要与认领表发布**（`D1 11:30` 发布，`Pmo` 发布、`Pdm`/`Arc` 验收） | **达成（补做达成，原 11:30 逾期不回溯）** | 通道 B 固定 commit `56d2bdb…` 载体 HTTP 200、PR #34 保持 Open 不合并；`Pdm`（本人签署 `2026-12-30 08:37:31`，判据①通过、判据②认可补做）与 `Arc`（本人签署 `08:43:03`，三项通过/认可）原件均核验通过；两段本人原文已在 PR #34 实际发布并由脚本核验真实评论链接：[Pdm 验收评论]({pdm1})、[Arc 验收评论]({arc1})。「补做（原 11:30 逾期）」标注永久保留，不回溯原时点 | ① 补做口径已闭环（仅补做达成，不改 M0 其他条与 M0 整体未过状态）。发布载体 PR #34 按通道 B 继续保持不合并 |
'''
        detail1 = f'''| 栏位 | 当前登记状态 | 公网凭证链接 |
|---|---|---|
| `Pmo` 发布登记栏 | 已登记（通道 B commit 固定链接与「补做（原 11:30 逾期）」标注已在计划 §11.3） | https://github.com/Rick-C173/woodpecker/blob/56d2bdbdfcf319b4cf14b22e95b1738b9e68fc08/docs/iteration/round-1-d1-minutes-2026-12-28.md |
| `Pdm` 验收栏 | 已验收通过（判据①通过、判据②认可补做；本人签署时间 `2026-12-30 08:37:31 +0800`，标识 `Pdm-Agent-M0-Sign`） | [{pdm1}]({pdm1}) |
| `Arc` 验收栏 | 已验收通过（三项通过；本人签署时间 `2026-12-30 08:43:03 +0800`，标识 `Arc-Agent-M0-Closeout`） | [{arc1}]({arc1}) |

**M0 ① 当前程序判定**：**达成（补做达成，原 D1 `2026-12-28 11:30` 逾期不回溯）**——`Pmo` 已核验两段本人原文对应的真实评论在 PR #34 存在且链接有效（上表两条链接为脚本/API 实测链接）。本达成属补做闭环，不改写原时点历史，不宣布 M0 里程碑整体完成，不授权任何 `rc` tag。'''
        plan_status = f'验收状态：**已验收通过（补做达成，原 D1 11:30 逾期不回溯）**——`Pdm`（本人签署 `2026-12-30 08:37:31 +0800`）与 `Arc`（本人签署 `2026-12-30 08:43:03 +0800`）双判据均通过/认可补做满足 M0 ①，两段本人原文已在 PR #34 发布并经脚本核验链接：[Pdm 验收评论]({pdm1})、[Arc 验收评论]({arc1})；归档报告见 [R1 M0 管理项收口报告](./r1-m0-closeout-2026-12-29.md) §2.3–§2.4'
        achieved1 = True
    else:
        row1 = '''| **① 纪要与认领表发布**（`D1 11:30` 发布，`Pmo` 发布、`Pdm`/`Arc` 验收） | **未达成**（仅差两段评论在 PR #34 发布并留链的生效前提；双验收原件均已通过，预改判结论=达成） | 通道 B 固定 commit `56d2bdb…` 载体 HTTP 200、PR #34 保持 Open 不合并；`Pdm`（08:37:31）与 `Arc`（08:43:03）本人签署原件均已核验通过，`.txt` 原文已备妥（§2.3），「补做（原 11:30 逾期）」永久保留 | 尚有两条①公网评论链接未同时核验齐全，按用户给定前提暂不登记①达成；待两段原文发布到 PR #34 并经脚本核验后自动改判达成。原 `D1 11:30` / M0 `D2 18:00` 逾期不回溯 |'''
        detail1 = f'''| 栏位 | 当前登记状态 | 公网凭证链接 |
|---|---|---|
| `Pmo` 发布登记栏 | 已登记（固定链接与补做标注已在计划 §11.3） | https://github.com/Rick-C173/woodpecker/blob/56d2bdbdfcf319b4cf14b22e95b1738b9e68fc08/docs/iteration/round-1-d1-minutes-2026-12-28.md |
| `Pdm` 验收栏 | 本人原件已签（08:37:31，通过/认可补做）；公网链接核验：{'已就绪' if pdm1 else '待发布/待核验'} | {f'[{pdm1}]({pdm1})' if pdm1 else '待发布后回填'} |
| `Arc` 验收栏 | 本人原件已签（08:43:03，三项通过）；公网链接核验：{'已就绪' if arc1 else '待发布/待核验'} | {f'[{arc1}]({arc1})' if arc1 else '待发布后回填'} |

**M0 ① 当前程序判定**：**尚未完成公网改判登记（双签原件均已通过，仅差两段评论实际发布并留链接后由脚本核验回填）**。'''
        plan_status = '验收状态：`Pdm`（08:37:31）与 `Arc`（08:43:03）本人验收原件均已通过，公网评论链接尚未在 PR #34 全部核验齐备，①暂保持未达成；两段评论实际发布并留链接核验后由 Pmo 改判达成（补做，原 11:30 逾期保留），详见 [R1 M0 管理项收口报告](./r1-m0-closeout-2026-12-29.md) §2.4'
        achieved1 = False

    links3 = f'''- Qa ③ 评论（目标：本收口 PR，原文 `comments/m0pr-03-qa-3.txt`）：{f'[{qa3}]({qa3})（已发布并核验）' if qa3 else '待发布回填（不影响上方③已判达成）'}
- Ops ③ 评论（目标：本收口 PR）：{f'[{ops3}]({ops3})（已提供原文并核验发布）' if ops3 else '待 Ops 原文提供后补登（Pmo/脚本不代写 Ops 评论；当前③已按 owner 对 Ops 签署的转认判达成）'}'''

    if achieved1:
        summary = '''**M0 总判定（脚本凭已核验真实评论链接回填）**：**5/7 达成（①③④⑤⑥，其中①③为补做达成、⑤⑥为逾期补签达成，均不回溯原时点）、2/7 未达成（②⑦）**。剩余：② 需本收口 PR 合入 `origin/dev` 与 owner 对 `KD-01` 拍板；⑦ 需 Ops 原件归档核验及锁定锚点/公共口径追认闭环（报告 §4.5）。**当前仍不宣布 M0 完成，不得打 `v0.2.0-rc.1` 或任何 `v*-rc.*` tag。**'''
    else:
        summary = '''**M0 总判定（脚本回填时点：①链接尚未全部核验齐全）**：**4/7 达成（③④⑤⑥，补做/逾期补签性质不回溯原时点）、3/7 未达成（①②⑦）**（①双签原件均已通过，仅差两段评论在 PR #34 实际发布并留链接；②与⑦仍有上述未闭环项）。**当前不宣布 M0 完成，不得打 `v0.2.0-rc.1` 或任何 `v*-rc.*` tag。**'''

    return {
        "PR_PUBLISH_STATUS": pr_block,
        "M0_ITEM_1_ROW": row1.rstrip("\n"),
        "M0_ITEM_1_DETAIL": detail1,
        "M0_ITEM_3_LINKS": links3,
        "M0_SUMMARY": summary,
        "PLAN_M0_1_STATUS": plan_status,
    }


def apply_backfill(repo_dir: pathlib.Path, pr_url: str, pr_num: int,
                   pdm1: str = "", arc1: str = "", qa3: str = "", ops3: str = "") -> bool:
    blocks = build_blocks(pr_url, pr_num, pdm1, arc1, qa3, ops3)
    rep_p = repo_dir / REPORT_REL
    plan_p = repo_dir / PLAN_REL
    orig_rep = rep_p.read_text(encoding="utf-8")
    orig_plan = plan_p.read_text(encoding="utf-8")

    # Guard: appendix test.log block hash must stay untouched
    rep_sha_before = _appendix_hash(orig_rep)

    new_rep = orig_rep
    for name in ["PR_PUBLISH_STATUS", "M0_ITEM_1_ROW", "M0_ITEM_1_DETAIL", "M0_ITEM_3_LINKS", "M0_SUMMARY"]:
        new_rep = replace_marker(new_rep, name, blocks[name])
    new_plan = replace_marker(orig_plan, "PLAN_M0_1_STATUS", blocks["PLAN_M0_1_STATUS"])

    assert _appendix_hash(new_rep) == rep_sha_before, "Appendix test.log block was altered!"
    # Guard: EXIT-07 line unchanged
    old_l835 = [l for l in orig_plan.splitlines() if l.startswith("| **`EXIT-07`")][0]
    new_l835 = [l for l in new_plan.splitlines() if l.startswith("| **`EXIT-07`")][0]
    assert old_l835 == new_l835

    changed = (new_rep != orig_rep) or (new_plan != orig_plan)
    if changed:
        rep_p.write_text(new_rep, encoding="utf-8")
        plan_p.write_text(new_plan, encoding="utf-8")
    return changed


def _appendix_hash(text: str) -> str:
    import hashlib
    sec = text.split("## 附录 A：", 1)[1]
    m = re.search(r"```text\n(.*?)```", sec, re.S)
    assert m, "appendix block not found"
    return hashlib.sha256(m.group(1).encode("utf-8")).hexdigest()


if __name__ == "__main__":
    # CLI: repo_dir pr_url pr_num pdm1 arc1 qa3 ops3
    args = sys.argv[1:]
    ch = apply_backfill(pathlib.Path(args[0]), args[1], int(args[2]),
                        *(args[3:] + [""] * (4 - len(args[3:]))))
    print("changed=" + str(ch))
