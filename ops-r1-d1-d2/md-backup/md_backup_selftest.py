#!/usr/bin/env python3
"""md_backup.py 合成样本端到端自测（不读取真实私有 md/，结果明确标注 SYNTHETIC）。"""
import hashlib
import json
import os
import secrets
import stat
import subprocess
import sys
import tempfile
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent / "md_backup.py"


def run(cmd, env=None):
    return subprocess.run(cmd, capture_output=True, text=True, timeout=120, env=env)


def git_init_commit(repo: Path):
    run(["git", "init", "-q", "-b", "main", str(repo)])
    run(["git", "-C", str(repo), "config", "user.name", "synthetic-test"])
    run(["git", "-C", str(repo), "config", "user.email", "synthetic@example.invalid"])


def main():
    results = []

    def check(name, ok, detail=""):
        results.append((name, bool(ok)))
        print(f"[{'PASS' if ok else 'FAIL'}] {name}" + (f" :: {detail[:300]}" if detail and not ok else ""))

    with tempfile.TemporaryDirectory(prefix="md-synthetic-selftest-") as td:
        td = Path(td)
        md = td / "md"
        md.mkdir()
        git_init_commit(md)
        (md / "PRD.md").write_text("# SYNTHETIC PRD fixture\n", encoding="utf-8")
        (md / "数据库设计.md").write_text("# SYNTHETIC DB fixture\n", encoding="utf-8")
        run(["git", "-C", str(md), "add", "PRD.md", "数据库设计.md"])
        run(["git", "-C", str(md), "commit", "-qm", "synthetic baseline"])
        # 模拟尚未 commit 进 md 本地 git 仓的敏感报告（不进入任何远端，必须靠全目录备份覆盖）
        untracked = md / "后端评审报告-2026-12-25.md"
        untracked.write_text("SYNTHETIC-ONLY-P3-8-FIXTURE-NOT-REAL-REPORT\n", encoding="utf-8")

        pf = td / "pass.txt"
        passphrase = secrets.token_hex(24)
        pf.write_text(passphrase + "\n")
        pf.chmod(0o600)

        dest = td / "private_backup"

        # 负向：源不存在
        p = run(["python3", str(SCRIPT), "create", "--src", str(td / "nonexistent_md"), "--dest", str(td / "dest_no"), "--passphrase-file", str(pf)])
        check("源目录不存在时拒绝且绝不生成归档", p.returncode != 0 and not (td / "dest_no").exists(), str(p.returncode))

        # 负向：目标目录位于 git 工作区内
        wr = td / "some_git_repo"
        wr.mkdir()
        run(["git", "init", "-q", str(wr)])
        p = run(["python3", str(SCRIPT), "create", "--src", str(md), "--dest", str(wr / "backups"), "--passphrase-file", str(pf)])
        check("备份目标位于 git 工作区内时拒绝（防误 git add）", p.returncode != 0 and not list((wr / "backups").glob("*.tar.enc")) if (wr / "backups").exists() else p.returncode != 0, str(p.returncode))

        # 负向：口令文件权限 0644
        pf.chmod(0o644)
        p = run(["python3", str(SCRIPT), "create", "--src", str(md), "--dest", str(dest), "--passphrase-file", str(pf)])
        check("口令文件权限 0644 时拒绝", p.returncode != 0 and not list(dest.glob("*.tar.enc")) if dest.exists() else p.returncode != 0)
        pf.chmod(0o600)

        # 正向 create（含未跟踪敏感报告）
        p = run(["python3", str(SCRIPT), "create", "--src", str(md), "--dest", str(dest), "--passphrase-file", str(pf)])
        archives = sorted(dest.glob("*.tar.enc"))
        manifests = sorted(dest.glob("*.manifest.json"))
        no_leak = passphrase not in (p.stdout + p.stderr) and "SYNTHETIC-ONLY-P3-8" not in (p.stdout + p.stderr)
        manifest = json.loads(manifests[0].read_text(encoding="utf-8")) if manifests else {}
        expected_sha = hashlib.sha256(untracked.read_bytes()).hexdigest()
        has_untracked = manifest.get("files", {}).get("后端评审报告-2026-12-25.md", {}).get("sha256") == expected_sha
        mode_ok = bool(archives) and (archives[0].stat().st_mode & 0o777) == 0o600
        check("create 加密备份 + 自动恢复自检通过（含未跟踪报告与 .git，密文/manifest 0600，终端不泄露口令与正文）",
              p.returncode == 0 and "BACKUP_CREATE_AND_VERIFY_PASS" in p.stdout and len(archives) == 1
              and len(manifests) == 1 and no_leak and has_untracked and mode_ok,
              f"rc={p.returncode} stdout={p.stdout[-400:]}")

        # 独立 verify（模拟异地恢复后可用性复核）
        if archives and manifests:
            p_v = run(["python3", str(SCRIPT), "verify", "--archive", str(archives[0]),
                       "--manifest", str(manifests[0]), "--passphrase-file", str(pf)])
            vj = json.loads(p_v.stdout.strip().splitlines()[-1])
            check("独立 verify 通过：逐文件 SHA-256 一致且 git fsck --full 通过",
                  p_v.returncode == 0 and vj.get("verify_pass") is True and vj.get("git_fsck_ok") is True
                  and vj.get("sha256_mismatches_count") == 0, p_v.stdout)

            # 负向：错误口令
            wrong_pf = td / "wrong_pass.txt"
            wrong_pf.write_text("wrong-" + secrets.token_hex(24))
            wrong_pf.chmod(0o600)
            p_w = run(["python3", str(SCRIPT), "verify", "--archive", str(archives[0]),
                       "--manifest", str(manifests[0]), "--passphrase-file", str(wrong_pf)])
            check("错误口令时 verify 非零失败", p_w.returncode != 0, f"rc={p_w.returncode}")

            # 负向：密文尾部 1 字节篡改（触发解密失败/填充错误）
            corrupted = td / "corrupted.tar.enc"
            b = bytearray(archives[0].read_bytes())
            b[-1] ^= 0xFF
            corrupted.write_bytes(bytes(b))
            p_c = run(["python3", str(SCRIPT), "verify", "--archive", str(corrupted),
                       "--manifest", str(manifests[0]), "--passphrase-file", str(pf)])
            check("密文尾部篡改后 verify 非零失败（不判为可用备份）", p_c.returncode != 0, f"rc={p_c.returncode}")

            # 负向：manifest 中某文件哈希被改 1 位
            bad_m = td / "tampered.manifest.json"
            m2 = json.loads(json.dumps(manifest))
            key0 = sorted(m2["files"].keys())[0]
            orig_h = m2["files"][key0]["sha256"]
            m2["files"][key0]["sha256"] = ("0" if orig_h[0] != "0" else "1") + orig_h[1:]
            bad_m.write_text(json.dumps(m2, ensure_ascii=False))
            p_m = run(["python3", str(SCRIPT), "verify", "--archive", str(archives[0]),
                       "--manifest", str(bad_m), "--passphrase-file", str(pf)])
            check("manifest 哈希被篡改 1 位时 verify 非零失败（SHA-256 比对生效）", p_m.returncode != 0, f"rc={p_m.returncode}")

        # check-private-remote 负向与正向（fake gh 控制 private 返回值）
        p_pub = run(["python3", str(SCRIPT), "check-private-remote", "--remote", "https://github.com/Rick-C173/woodpecker.git"])
        check("明确拒绝推送到公开主仓 Rick-C173/woodpecker", p_pub.returncode == 2, f"rc={p_pub.returncode}")

        fakebin = td / "ghbin"
        fakebin.mkdir()
        gh_script = fakebin / "gh"
        gh_script.write_text("#!/usr/bin/env bash\nprintf '%s' \"${FAKE_PRIVATE_RESP:-false}\"\n[[ -n \"${FAKE_GH_FAIL:-}\" ]] && exit 1\nexit 0\n")
        gh_script.chmod(0o755)
        base_env = dict(os.environ, PATH=f"{fakebin}:/usr/bin:/bin")
        remote = "git@github.com:ExampleOwner/private-md-backup.git"

        e_false = dict(base_env, FAKE_PRIVATE_RESP="false")
        p_f = run(["python3", str(SCRIPT), "check-private-remote", "--remote", remote], env=e_false)
        check("GitHub 仓库 private=false 时拒绝 push", p_f.returncode == 4, f"rc={p_f.returncode}")

        e_err = dict(base_env, FAKE_GH_FAIL="1")
        p_e = run(["python3", str(SCRIPT), "check-private-remote", "--remote", remote], env=e_err)
        check("gh 未认证/查询失败（无法核实 private）时 fail-closed 拒绝 push", p_e.returncode == 3, f"rc={p_e.returncode}")

        e_true = dict(base_env, FAKE_PRIVATE_RESP="true")
        p_t = run(["python3", str(SCRIPT), "check-private-remote", "--remote", remote], env=e_true)
        check("GitHub 仓库经 gh api 核实 private=true 才放行 push", p_t.returncode == 0 and "ALLOW_PRIVATE_REMOTE" in p_t.stdout, f"rc={p_t.returncode}")

        non_gh = "ssh://git@gitlab.corp.internal/team/md-private.git"
        p_n0 = run(["python3", str(SCRIPT), "check-private-remote", "--remote", non_gh])
        p_n1 = run(["python3", str(SCRIPT), "check-private-remote", "--remote", non_gh, "--allow-private-host", "gitlab.corp.internal"])
        check("非 GitHub 远端默认拒绝，显式私有主机白名单后放行", p_n0.returncode == 5 and p_n1.returncode == 0, f"{p_n0.returncode},{p_n1.returncode}")

    passed = sum(1 for _, ok in results if ok)
    print(f"MD_BACKUP_SELFTEST SUMMARY: {passed}/{len(results)} PASS")
    print("声明：以上全部在 SYNTHETIC 合成目录上执行；本沙箱不存在真实私有 md/，本测试通过不等于真实 md/ 已完成异地备份。")
    return 0 if passed == len(results) else 1


if __name__ == "__main__":
    sys.exit(main())
