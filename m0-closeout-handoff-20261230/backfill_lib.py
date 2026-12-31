#!/usr/bin/env python3
"""Pure deterministic backfill helpers for M0 closeout report (v2.3) and plan §11.3.

Rules:
- Only URLs matching strict GitHub woodpecker comment/PR patterns are accepted.
- Deterministic: same inputs => byte-identical outputs (idempotent).
- Never touches EXIT-07, milestone criteria, appendix test.log or any signer's text.
- M0 summary is 6/7 achieved, only ② remaining (per owner path-A ruling with six rows signed).
"""
from __future__ import annotations

import hashlib
import pathlib
import re
import sys

URL_PR_RE = re.compile(r"^https://github\.com/Rick-C173/woodpecker/pull/([1-9]\d*)$")
URL_COMMENT_RE = re.compile(r"^https://github\.com/Rick-C173/woodpecker/(?:pull|issues)/([1-9]\d*)#issuecomment-([1-9]\d*)$")

REPORT_REL = "docs/iteration/r1-m0-closeout-2026-12-29.md"
PLAN_REL = "docs/iteration/round-1-iteration-plan.md"

# Already published and verified on GitHub (verified via HTML + previous script API check):
KNOWN_PDM1_URL = "https://github.com/Rick-C173/woodpecker/pull/34#issuecomment-8205786996"
KNOWN_ARC1_URL = "https://github.com/Rick-C173/woodpecker/pull/34#issuecomment-8205788376"
KNOWN_QA3_URL = "https://github.com/Rick-C173/woodpecker/pull/41#issuecomment-8205789543"
KNOWN_PR_URL = "https://github.com/Rick-C173/woodpecker/pull/41"

# Other ⑦ row comments already published on PR #41 (verified from PR #41 page 2026-12-31):
QA7_URL = "https://github.com/Rick-C173/woodpecker/pull/41#issuecomment-8205790664"
BEA7_URL = "https://github.com/Rick-C173/woodpecker/pull/41#issuecomment-8205791807"
PMO7_URL = "https://github.com/Rick-C173/woodpecker/pull/41#issuecomment-8205792865"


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



def replace_marker_inline(src: str, name: str, inner: str) -> str:
    assert "\n" not in inner, f"Inline marker {name} content must be single-line"
    start = f"<!-- {name}_START -->"
    end = f"<!-- {name}_END -->"
    pat = re.compile(re.escape(start) + r".*?" + re.escape(end), re.S)
    new_src, n = pat.subn(lambda _: f"{start}{inner}{end}", src, count=1)
    if n != 1:
        raise RuntimeError(f"Inline marker {name} must exist exactly once (found {n})")
    return new_src

def build_blocks(pr_url: str = KNOWN_PR_URL, pr_num: int = 41,
                 pdm1: str = KNOWN_PDM1_URL, arc1: str = KNOWN_ARC1_URL,
                 qa3: str = KNOWN_QA3_URL, ops3: str = "",
                 ops7: str = "", ops_anchor: str = "") -> dict[str, str]:
    pr_url = check_url(pr_url or KNOWN_PR_URL, "pr")
    pdm1 = check_url(pdm1 or KNOWN_PDM1_URL, "comment")
    arc1 = check_url(arc1 or KNOWN_ARC1_URL, "comment")
    qa3 = check_url(qa3, "comment")
    ops3 = check_url(ops3, "comment")
    ops7 = check_url(ops7, "comment")
    ops_anchor = check_url(ops_anchor, "comment")

    pr_block = f"""- **本收口 PR**：**[{pr_url}]({pr_url})**（已由有凭据会话创建并核验 `baseRefName = dev`、`state = OPEN`、`isDraft = false`、`mergedAt = null`；收口脚本仅复用该 PR，不新建重复 PR、绝不 merge）。
- **分支与回填说明**：`publish-pr.sh` 对分支 `docs/r1-m0-closeout-20261230` 仅执行普通 fast-forward 推送（无 `--force`、无 amend）并以普通追加提交回填已核验的真实评论链接。PR 是否合入由 owner/审查会话按流程决定。"""

    row1 = f"""| **① 纪要与认领表发布**（`D1 11:30` 发布，`Pmo` 发布、`Pdm`/`Arc` 验收） | **达成（补做达成，原 11:30 逾期不回溯）** | 通道 B 固定 commit `56d2bdb…` 载体 HTTP 200、PR #34 保持 Open 不合并；`Pdm`（本人签署 `2026-12-30 08:37:31`，判据①通过、判据②认可补做）与 `Arc`（本人签署 `08:43:03`，三项通过/认可）原件均核验通过；两段本人原文已在 PR #34 实际发布并经核验：[Pdm 验收评论]({pdm1})、[Arc 验收评论]({arc1})。「补做（原 11:30 逾期）」标注永久保留，不回溯原时点 | ① 补做口径已闭环（不回溯原时点，不改变 M0 其他条判定）。发布载体 PR #34 按通道 B 继续保持不合并 |"""

    detail1 = f"""| 栏位 | 当前登记状态 | 公网凭证链接 |
|---|---|---|
| `Pmo` 发布登记栏 | 已登记（通道 B commit 固定链接与「补做（原 11:30 逾期）」标注已在计划 §11.3） | https://github.com/Rick-C173/woodpecker/blob/56d2bdbdfcf319b4cf14b22e95b1738b9e68fc08/docs/iteration/round-1-d1-minutes-2026-12-28.md |
| `Pdm` 验收栏 | 已验收通过（判据①通过、判据②认可补做；本人签署时间 `2026-12-30 08:37:31 +0800`，标识 `Pdm-Agent-M0-Sign`） | [{pdm1}]({pdm1}) |
| `Arc` 验收栏 | 已验收通过（三项通过；本人签署时间 `2026-12-30 08:43:03 +0800`，标识 `Arc-Agent-M0-Closeout`） | [{arc1}]({arc1}) |

**M0 ① 当前程序判定**：**达成（补做达成，原 D1 `2026-12-28 11:30` 逾期不回溯）**——两段本人原文已实际发布在 PR #34（链接见上表），满足「实际发布并留链接」前提。本达成属补做闭环，不回溯原时点，不宣布 M0 里程碑整体完成，不授权任何 `rc` tag。"""

    plan_status = f"验收状态：**已验收通过（补做达成，原 D1 11:30 逾期不回溯）**——`Pdm`（本人签署 `2026-12-30 08:37:31 +0800`）与 `Arc`（本人签署 `2026-12-30 08:43:03 +0800`）双判据均通过/认可补做满足 M0 ①，公网评论链接：[Pdm 验收评论]({pdm1})、[Arc 验收评论]({arc1})；归档报告见 [R1 M0 管理项收口报告](./r1-m0-closeout-2026-12-29.md) §2.3–§2.4"

    links3 = f"""- Qa ③ 评论（PR #41，原文 `comments/m0pr-03-qa-3.txt`）：{f'[{qa3}]({qa3})（已发布并核验）' if qa3 else '待核验'}
- Ops ③ 评论（PR #41，原文 `comments/m0pr-04-ops-3.txt`）：{f'[{ops3}]({ops3})（已在 PR #41 补发并核验，归档缺口全部闭环）' if ops3 else '**待有凭据会话在 PR #41 补发后由脚本回填链接**（Ops ③ 原文已于 `2026-12-31` 取回并哈希核验通过，原件与字段归档缺口已关闭；脚本只补发该原文、不代写）'}"""

    links7 = f"""- 已发布无需重发的行签名评论：Pdm 行随①发在 PR #34 [{pdm1}]({pdm1})；Arc 行随①发在 PR #34 [{arc1}]({arc1})；Qa ⑦ 行 [评论]({QA7_URL})；后端 A ⑦ 行 [评论]({BEA7_URL})；Pmo ⑦ 行 [评论]({PMO7_URL})。
- Ops ⑦ 本人行签署原文（`comments/m0pr-08-ops-7.txt`，SHA `db52ecb2…`）：{f'[{ops7}]({ops7})（已在 PR #41 补发并核验）' if ops7 else '**待有凭据会话在 PR #41 补发后由脚本回填链接**'}
- Ops §11.4 A 锚点确认补记（路径 A，`comments/m0pr-09-ops-anchor.txt`，SHA `55f2b3dd…`）：{f'[{ops_anchor}]({ops_anchor})（已在 PR #41 补发并核验）' if ops_anchor else '**待有凭据会话在 PR #41 补发后由脚本回填链接**'}

> 注：上述链接补登属于纯程序性归档留痕（Qa、后端 A、Ops 原条款允许程序补登真实公网链接），不影响报告已作出的③、⑦ 达成判定。"""

    summary = """**M0 总判定**：**6/7 达成（①③④⑤⑥⑦，均为补做或逾期补签性质达成，不回溯原 M0 `D2 2026-12-29 18:00` 时点）、1/7 未达成（仅剩②）**。② 剩余动作：本收口 PR 经合规审查合入 `origin/dev`（若 `origin/dev` 已前进须复核最新基线）与 owner 对 `KD-01` 日常合并方式拍板统一落字（见 §7.1）。**当前仍不宣布 M0 完成（M0 须 7/7 满足方可关闭），不得打 `v0.2.0-rc.1` 或任何 `v*-rc.*` tag。**"""

    return {
        "PR_PUBLISH_STATUS": pr_block,
        "M0_ITEM_1_ROW": row1,
        "M0_ITEM_1_DETAIL": detail1,
        "M0_ITEM_3_LINKS": links3,
        "M0_ITEM_7_LINKS": links7,
        "M0_SUMMARY": summary,
        "PLAN_M0_1_STATUS": plan_status,
    }


def apply_backfill(repo_dir: pathlib.Path, pr_url: str = KNOWN_PR_URL, pr_num: int = 41,
                   pdm1: str = KNOWN_PDM1_URL, arc1: str = KNOWN_ARC1_URL,
                   qa3: str = KNOWN_QA3_URL, ops3: str = "",
                   ops7: str = "", ops_anchor: str = "") -> bool:
    blocks = build_blocks(pr_url, pr_num, pdm1, arc1, qa3, ops3, ops7, ops_anchor)
    rep_p = repo_dir / REPORT_REL
    plan_p = repo_dir / PLAN_REL
    orig_rep = rep_p.read_text(encoding="utf-8")
    orig_plan = plan_p.read_text(encoding="utf-8")

    sha_before = _appendix_hash(orig_rep)

    new_rep = orig_rep
    for name in ["PR_PUBLISH_STATUS", "M0_ITEM_1_ROW", "M0_ITEM_1_DETAIL", "M0_ITEM_3_LINKS", "M0_ITEM_7_LINKS", "M0_SUMMARY"]:
        new_rep = replace_marker(new_rep, name, blocks[name])
    new_plan = replace_marker_inline(orig_plan, "PLAN_M0_1_STATUS", blocks["PLAN_M0_1_STATUS"])

    assert _appendix_hash(new_rep) == sha_before, "Appendix test.log block altered!"
    old_exit = [l for l in orig_plan.splitlines() if l.startswith("| **`EXIT-07`")][0]
    new_exit = [l for l in new_plan.splitlines() if l.startswith("| **`EXIT-07`")][0]
    assert old_exit == new_exit
    assert len(new_plan.splitlines()) == len(orig_plan.splitlines()) or "PLAN_M0_1_STATUS_START -->" in orig_plan, "Unexpected line count change"

    changed = (new_rep != orig_rep) or (new_plan != orig_plan)
    if changed:
        rep_p.write_text(new_rep, encoding="utf-8")
        plan_p.write_text(new_plan, encoding="utf-8")
    return changed


def _appendix_hash(text: str) -> str:
    sec = text.split("## 附录 A：", 1)[1]
    m = re.search(r"```text\n(.*?)```", sec, re.S)
    assert m, "appendix block not found"
    return hashlib.sha256(m.group(1).encode("utf-8")).hexdigest()


if __name__ == "__main__":
    a = sys.argv[1:]
    # args: repo_dir pr_url pr_num qa3 ops3 ops7 ops_anchor
    ch = apply_backfill(
        pathlib.Path(a[0]), a[1], int(a[2]),
        qa3=a[3], ops3=a[4], ops7=a[5], ops_anchor=a[6],
    )
    print("changed=" + str(ch))
