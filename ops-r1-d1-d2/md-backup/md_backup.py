#!/usr/bin/env python3
"""私有 md/ 文档仓的加密异地备份、恢复可用性校验与私有远端防误推检查（纯标准库 + 系统 openssl/git）。

安全设计：
  - 完整备份目录（含 .git 对象库、已提交文件与未跟踪/未提交文件），同时记录 git HEAD 与未提交文件清单；
  - 明文 tar 仅在内存管道中流向 openssl，不落盘明文归档；
  - openssl enc -aes-256-cbc -pbkdf2 -iter 200000 -salt，口令仅从 0600 文件读取（-pass file:），口令值不进命令行参数；
  - create 完成后立即执行“解密 -> 临时隔离目录恢复 -> 逐文件 SHA-256 比对 + git fsck --full”自检，失败非零退出；
  - 目标备份目录不得位于任何 git 工作区内（防误 git add 到公开仓库）；
  - check-private-remote：GitHub 远端必须通过 gh api 核实 private == true 才放行；明确拒绝公开主仓 Rick-C173/woodpecker；
    非 GitHub 私有主机必须出现在 --allow-private-host 显式白名单。
"""
import argparse
import datetime
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
import urllib.parse
from pathlib import Path


def run(cmd, **kw):
    return subprocess.run(cmd, capture_output=True, **kw)


def git_toplevel(p: Path):
    r = subprocess.run(["git", "-C", str(p), "rev-parse", "--show-toplevel"], capture_output=True, text=True)
    return r.stdout.strip() if r.returncode == 0 else None


def sha256_file(p: Path):
    h = hashlib.sha256()
    with open(p, "rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def scan_manifest(src: Path):
    files = {}
    for root, _, names in os.walk(src):
        for name in names:
            full = Path(root) / name
            rel = str(full.relative_to(src))
            if full.is_symlink():
                files[rel] = {"symlink": os.readlink(full)}
            elif full.is_file():
                files[rel] = {"size": full.stat().st_size, "sha256": sha256_file(full)}
    return files


def check_passfile(passfile: Path):
    if not passfile.is_file():
        raise SystemExit(f"口令文件不存在: {passfile}")
    st = passfile.stat()
    if (st.st_mode & 0o777) not in (0o600, 0o400):
        raise SystemExit(f"口令文件权限必须 0600/400，当前 {oct(st.st_mode & 0o777)}")
    if not passfile.read_text().strip():
        raise SystemExit("口令文件为空")


def verify_archive(archive: Path, manifest_path: Path, passfile: Path) -> bool:
    check_passfile(passfile)
    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    src_name = manifest["src_name"]
    if "/" in src_name or src_name in ("", ".", ".."):
        raise SystemExit("manifest 中的 src_name 非法")

    with tempfile.TemporaryDirectory(prefix="md-restore-verify-") as td:
        td_path = Path(td)
        dec = subprocess.Popen(
            ["openssl", "enc", "-d", "-aes-256-cbc", "-pbkdf2", "-iter", "200000",
             "-pass", f"file:{passfile}", "-in", str(archive)],
            stdout=subprocess.PIPE, stderr=subprocess.PIPE,
        )
        untar = subprocess.Popen(
            ["tar", "-xf", "-", "-C", str(td_path)],
            stdin=dec.stdout, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
        )
        dec.stdout.close()
        _, terr = untar.communicate()
        derr = dec.stderr.read()
        drc = dec.wait()
        if drc != 0 or untar.returncode != 0:
            print(json.dumps({
                "verify_pass": False, "stage": "decrypt_or_untar",
                "openssl_rc": drc, "tar_rc": untar.returncode,
                "detail": (derr or terr).decode("utf-8", "replace")[:200],
            }, ensure_ascii=False))
            return False

        restored_root = td_path / src_name
        if not restored_root.is_dir():
            print(json.dumps({"verify_pass": False, "stage": "missing_payload_dir"}, ensure_ascii=False))
            return False

        got = scan_manifest(restored_root)
        want = manifest["files"]
        mismatches = sorted(rel for rel in (set(got) | set(want)) if got.get(rel) != want.get(rel))
        fsck_ok = True
        fsck_detail = "no .git"
        if (restored_root / ".git").exists():
            f = run(["git", "-C", str(restored_root), "fsck", "--full", "--no-progress"])
            fsck_ok = f.returncode == 0
            fsck_detail = "ok" if fsck_ok else (f.stderr or f.stdout).decode("utf-8", "replace")[:200]

        ok = (not mismatches) and fsck_ok and len(got) == manifest["file_count"]
        print(json.dumps({
            "verify_pass": ok,
            "file_count_manifest": manifest["file_count"],
            "file_count_restored": len(got),
            "sha256_mismatches_count": len(mismatches),
            "git_fsck_ok": fsck_ok,
            "git_fsck_detail": fsck_detail,
        }, ensure_ascii=False))
        return ok


def cmd_create(args):
    src = Path(args.src).resolve()
    dest = Path(args.dest).resolve()
    passfile = Path(args.passphrase_file).resolve()
    check_passfile(passfile)
    if not src.is_dir():
        raise SystemExit(f"源 md 目录不存在: {src}（不存在源目录时拒绝生成任何假备份）")
    if src == dest or src in dest.parents:
        raise SystemExit("备份目标目录不能等于或位于源 md 目录内部（防止自包含递归）")
    dest.mkdir(parents=True, exist_ok=True, mode=0o700)
    os.chmod(dest, 0o700)
    if git_toplevel(dest) is not None:
        raise SystemExit(f"拒绝：备份目录 {dest} 位于 git 工作区（{git_toplevel(dest)}）内，防误提交到公开仓库")

    ts = datetime.datetime.now(datetime.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    files_manifest = scan_manifest(src)
    uncommitted_count = 0
    head = None
    if (src / ".git").exists():
        h = run(["git", "-C", str(src), "rev-parse", "HEAD"])
        head = h.stdout.decode().strip() if h.returncode == 0 else None
        st = run(["git", "-C", str(src), "status", "--porcelain", "-z"])
        if st.returncode == 0:
            uncommitted_count = len([e for e in st.stdout.decode("utf-8", "replace").split("\x00") if e])

    manifest = {
        "created_utc": ts,
        "src_name": src.name,
        "git_head": head,
        "git_uncommitted_or_untracked_count": uncommitted_count,
        "file_count": len(files_manifest),
        "total_bytes": sum(v.get("size", 0) for v in files_manifest.values() if "size" in v),
        "files": files_manifest,
    }
    archive = dest / f"md-backup-{ts}-{os.getpid()}.tar.enc"
    manifest_path = dest / f"md-backup-{ts}-{os.getpid()}.manifest.json"
    manifest["archive_name"] = archive.name
    manifest["archive_ciphertext_sha256"] = ""  # 加密完成后回填

    # 干净的流式管道：tar -cf - -> openssl enc -> archive（0600），明文不落盘
    fd_archive = os.open(archive, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    try:
        p_enc = subprocess.Popen(
            ["openssl", "enc", "-aes-256-cbc", "-pbkdf2", "-iter", "200000", "-salt", "-pass", f"file:{passfile}"],
            stdin=subprocess.PIPE, stdout=fd_archive, stderr=subprocess.PIPE,
        )
        p_tar = subprocess.Popen(
            ["tar", "-cf", "-", "--numeric-owner", "-C", str(src.parent), src.name],
            stdout=p_enc.stdin, stderr=subprocess.PIPE,
        )
        p_enc.stdin.close()
        tar_err = p_tar.stderr.read()
        tar_rc = p_tar.wait()
        enc_err = p_enc.stderr.read()
        enc_rc = p_enc.wait()
    finally:
        os.close(fd_archive)
    if tar_rc != 0 or enc_rc != 0:
        raise SystemExit(f"打包/加密失败：tar_rc={tar_rc} enc_rc={enc_rc} {tar_err.decode()[:200]} {enc_err.decode()[:200]}")

    manifest["archive_ciphertext_sha256"] = sha256_file(archive)
    mtmp = manifest_path.with_name(manifest_path.name + ".tmp")
    mtmp.write_text(json.dumps(manifest, ensure_ascii=False, indent=2), encoding="utf-8")
    os.chmod(mtmp, 0o600)
    mtmp.replace(manifest_path)

    print(f"ENCRYPTED_ARCHIVE={archive}")
    print(f"MANIFEST={manifest_path}")
    print(f"CIPHERTEXT_SHA256={manifest['archive_ciphertext_sha256']}")
    print(f"FILE_COUNT={manifest['file_count']} GIT_UNCOMMITTED_OR_UNTRACKED_COUNT={uncommitted_count} GIT_HEAD={head}")
    print("立即执行恢复自检（解密到临时目录、逐文件 SHA-256 比对、git fsck）...")
    ok = verify_archive(archive, manifest_path, passfile)
    if not ok:
        print("BACKUP_SELF_VERIFY_FAILED：该归档不可视为可用备份！", file=sys.stderr)
        return 1
    print("BACKUP_CREATE_AND_VERIFY_PASS")
    return 0


def cmd_verify(args):
    ok = verify_archive(Path(args.archive).resolve(), Path(args.manifest).resolve(), Path(args.passphrase_file).resolve())
    return 0 if ok else 1


def cmd_check_private_remote(args):
    url = args.remote.strip()
    if "github.com" in url:
        if "Rick-C173/woodpecker" in url:
            print(f"REJECT：目标指向公开主仓 {url}，严禁推送私有 md/！", file=sys.stderr)
            return 2
        m = re.search(r"github\.com[:/]+([^/]+)/([^/]+?)(?:\.git)?/?$", url)
        if not m:
            print("REJECT：无法解析 GitHub owner/repo", file=sys.stderr)
            return 2
        full = f"{m.group(1)}/{m.group(2)}"
        r = subprocess.run(["gh", "api", f"repos/{full}", "--jq", ".private"], capture_output=True, text=True)
        if r.returncode != 0:
            print(f"REJECT：无法通过 gh api 核实 {full} 的 private 属性（未核实前一律禁止 push）: {r.stderr[:150]}", file=sys.stderr)
            return 3
        if r.stdout.strip() != "true":
            print(f"REJECT：{full} 的 private={r.stdout.strip()!r}（非 true），禁止推送私有 md/", file=sys.stderr)
            return 4
        print(f"ALLOW_PRIVATE_REMOTE：已核实 GitHub 仓库 {full} private=true")
        return 0

    allow = [h.strip() for h in args.allow_private_host.split(",") if h.strip()]
    host = None
    if "://" in url:
        host = urllib.parse.urlsplit(url).hostname
    elif "@" in url and ":" in url:
        host = url.split("@", 1)[1].split(":", 1)[0]
    if host and host in allow:
        print(f"ALLOW_PRIVATE_HOST：host={host} 在显式私有主机白名单内（仍需确认仓库 ACL）")
        return 0
    print(f"REJECT：非 github.com 远端 {url} 未在 --allow-private-host 显式白名单内，拒绝推送", file=sys.stderr)
    return 5


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    sub = ap.add_subparsers(dest="cmd", required=True)
    c = sub.add_parser("create")
    c.add_argument("--src", required=True)
    c.add_argument("--dest", required=True)
    c.add_argument("--passphrase-file", required=True)
    c.set_defaults(func=cmd_create)
    v = sub.add_parser("verify")
    v.add_argument("--archive", required=True)
    v.add_argument("--manifest", required=True)
    v.add_argument("--passphrase-file", required=True)
    v.set_defaults(func=cmd_verify)
    p = sub.add_parser("check-private-remote")
    p.add_argument("--remote", required=True)
    p.add_argument("--allow-private-host", default="")
    p.set_defaults(func=cmd_check_private_remote)
    args = ap.parse_args()
    return args.func(args)


if __name__ == "__main__":
    sys.exit(main())
