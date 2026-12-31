#!/usr/bin/env python3
"""Comment publish/discovery helpers with strict verification & idempotency.

Real mode calls `gh api` via subprocess with JSON on stdin (never shell interpolation).
Mock mode (for offline --self-test-local) operates on an in-memory dict of issue comments.
Never invents comment bodies: only posts exact text read from provided files.
"""
from __future__ import annotations

import json
import re
import subprocess
from typing import Optional

REPO = "Rick-C173/woodpecker"
COMMENT_URL_RE = re.compile(r"^https://github\.com/Rick-C173/woodpecker/(?:pull|issues)/(\d+)#issuecomment-(\d+)$")


def norm(s: str) -> str:
    return (s or "").replace("\r\n", "\n").replace("\r", "\n").strip()


def plan_missing(existing_bodies: list[str], items: list[tuple[str, str]]) -> list[tuple[str, str]]:
    """Pure helper: return ordered items whose exact normalized text is not in existing_bodies."""
    norms = {norm(b) for b in existing_bodies}
    return [(label, text) for label, text in items if norm(text) not in norms]

def find_existing(comments: list[dict], body_text: str) -> Optional[dict]:
    target = norm(body_text)
    exact = [c for c in comments if norm(c.get("body", "")) == target]
    if len(exact) == 1:
        return exact[0]
    if len(exact) > 1:
        # reuse the earliest by id (idempotent)
        return sorted(exact, key=lambda c: int(c["id"]))[0]
    # Fallback: first line header + signature line + signer ID line must match uniquely
    t_lines = [l for l in target.split("\n") if l.strip()]
    if not t_lines:
        return None
    first_line = t_lines[0]
    candidates = []
    for c in comments:
        b = norm(c.get("body", ""))
        b_lines = [l for l in b.split("\n") if l.strip()]
        if b_lines and b_lines[0] == first_line:
            candidates.append(c)
    if len(candidates) == 1:
        # confirm at least signer time / ID present so unrelated partial paste not mis-bound
        key_markers = [l for l in t_lines if "签署日期时间" in l or "真实签署时间" in l or "Team Agent ID" in l]
        body_all = norm(candidates[0]["body"])
        if key_markers and any(m.strip()[:40] in body_all for m in key_markers):
            return candidates[0]
    return None


def validate_comment_obj(obj: dict, expected_issue: int) -> str:
    url = obj.get("html_url", "")
    m = COMMENT_URL_RE.match(url)
    if not m:
        raise ValueError(f"Invalid comment html_url from API: {url!r}")
    issue_in_url, cid = int(m.group(1)), int(m.group(2))
    if issue_in_url != int(expected_issue) or int(obj["id"]) != cid:
        raise ValueError(f"Comment URL issue/id mismatch: expected issue {expected_issue}, got {url}")
    return url


def list_comments(issue_num: int) -> list[dict]:
    out = subprocess.run(
        ["gh", "api", "--paginate", f"repos/{REPO}/issues/{issue_num}/comments?per_page=100"],
        capture_output=True, text=True, check=True,
    ).stdout
    # gh --paginate with REST array endpoints may concatenate arrays; decode stream robustly
    comments: list[dict] = []
    decoder = json.JSONDecoder()
    idx = 0
    s = out.strip()
    while idx < len(s):
        while idx < len(s) and s[idx].isspace():
            idx += 1
        if idx >= len(s):
            break
        arr, end = decoder.raw_decode(s, idx)
        comments.extend(arr)
        idx = end
    return comments


def get_comment(cid: int) -> dict:
    out = subprocess.run(
        ["gh", "api", f"repos/{REPO}/issues/comments/{cid}"],
        capture_output=True, text=True, check=True,
    ).stdout
    return json.loads(out)


def post_comment(issue_num: int, body_text: str) -> dict:
    payload = json.dumps({"body": body_text}, ensure_ascii=False).encode("utf-8")
    out = subprocess.run(
        ["gh", "api", "-X", "POST", f"repos/{REPO}/issues/{issue_num}/comments", "--input", "-"],
        input=payload, capture_output=True, check=True,
    ).stdout
    return json.loads(out.decode("utf-8"))


def sync_one_real(issue_num: int, body_text: str, label: str, post_enabled: bool = True,
                  forced_url: str = "") -> str:
    """Find or optionally publish exact body_text on issue; verify via GET and return html_url."""
    assert body_text and body_text.strip(), f"Refusing empty comment body for {label}"
    if forced_url:
        m = COMMENT_URL_RE.match(forced_url)
        if not m or int(m.group(1)) != int(issue_num):
            raise ValueError(f"{label}: forced URL does not belong to issue {issue_num}: {forced_url}")
        cid = int(m.group(2))
        obj = get_comment(cid)
        url = validate_comment_obj(obj, issue_num)
        if norm(obj["body"]) != norm(body_text):
            raise ValueError(f"{label}: forced URL body does not match expected original text")
        return url

    comments = list_comments(issue_num)
    found = find_existing(comments, body_text)
    if not found:
        if not post_enabled:
            print(f"[comments] {label}: 未在 issue #{issue_num} 找到原文评论（POST_SIGNED_COMMENTS=0，不代发）")
            return ""
        created = post_comment(issue_num, body_text)
        url = validate_comment_obj(created, issue_num)
        print(f"[comments] {label}: 已发布本人原文评论 {url}")
    else:
        cid = int(found["id"])
        obj = get_comment(cid)
        url = validate_comment_obj(obj, issue_num)
        print(f"[comments] {label}: 复用已存在评论（幂等，不重复发）{url}")

    # Final read-back verification
    m = COMMENT_URL_RE.match(url)
    verify = get_comment(int(m.group(2)))
    vurl = validate_comment_obj(verify, issue_num)
    assert norm(verify["body"]) == norm(body_text), f"{label}: read-back body mismatch"
    return vurl
