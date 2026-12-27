#!/usr/bin/env python3
"""render_alertmanager_config.py 的离线单元测试（仅 Python 3 标准库）。

运行：
    python3 -m unittest discover -s scripts/deploy -p "test_render_alertmanager_config.py" -v
    # 或通过 Makefile：
    make monitoring-test
"""

from __future__ import annotations

import json
import os
import shutil
import stat
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT_DIR = Path(__file__).resolve().parent
REPO_ROOT = SCRIPT_DIR.parents[1]
SCRIPT = SCRIPT_DIR / "render_alertmanager_config.py"

sys.path.insert(0, str(SCRIPT_DIR))
import render_alertmanager_config as render_mod  # noqa: E402

BASE_ENV_KEYS = (
    "ALERT_WEBHOOK_URL",
    "ALERT_WEBHOOK_DISABLED",
    "ALERT_WEBHOOK_BEARER_TOKEN",
    "ALERT_WEBHOOK_TIMEOUT",
    "GRAFANA_ADMIN_PASSWORD",
)


def mode_octal(path: Path) -> int:
    return stat.S_IMODE(path.stat().st_mode)


class RenderAlertmanagerConfigTest(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory(prefix="wp-obs-render-test-")
        self.tmp_path = Path(self._tmp.name)
        self.out_dir = self.tmp_path / ".runtime" / "monitoring"
        # 默认测试 env-file 指向不存在的路径，避免读到开发者真实 .env 造成测试漂移
        self.env_file = self.tmp_path / "nonexistent.env"

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def run_script(self, env_overrides: dict[str, str | None], extra_args: list[str] | None = None):
        env = dict(os.environ)
        for k in BASE_ENV_KEYS:
            env.pop(k, None)
        for k, v in env_overrides.items():
            if v is None:
                env.pop(k, None)
            else:
                env[k] = v
        args = [
            sys.executable,
            str(SCRIPT),
            "--output-dir",
            str(self.out_dir),
            "--env-file",
            str(self.env_file),
        ]
        if extra_args:
            args.extend(extra_args)
        return subprocess.run(args, env=env, capture_output=True, text=True, timeout=30)

    def assert_amtool_valid(self, yaml_path: Path) -> None:
        """环境提供 amtool（PATH 或 AMTOOL_BIN）时，用 Alertmanager 原生校验器验证 YAML。"""
        amtool = os.environ.get("AMTOOL_BIN") or shutil.which("amtool")
        if not amtool:
            return
        proc = subprocess.run([amtool, "check-config", str(yaml_path)], capture_output=True, text=True, timeout=30)
        self.assertEqual(proc.returncode, 0, f"amtool check-config 失败:\n{proc.stdout}\n{proc.stderr}")

    def read_yaml(self) -> str:
        return (self.out_dir / "alertmanager.yml").read_text(encoding="utf-8")

    def test_01_normal_render_without_token(self):
        url = "https://alerts-gateway.example.com/hooks/woodpecker"
        proc = self.run_script({"ALERT_WEBHOOK_URL": url})
        self.assertEqual(proc.returncode, 0, proc.stderr)

        yaml_text = self.read_yaml()
        self.assertIn(f'url: {json.dumps(url)}', yaml_text)
        self.assertIn("send_resolved: true", yaml_text)
        self.assertIn("group_by: ['alertname', 'severity']", yaml_text)
        self.assertIn("group_wait: 30s", yaml_text)
        self.assertIn("group_interval: 1m", yaml_text)
        self.assertIn("repeat_interval: 4h", yaml_text)
        self.assertNotIn("credentials_file", yaml_text)
        self.assertNotIn("webhook_configs:\n      - url: ''", yaml_text)
        self.assertFalse((self.out_dir / "token").exists())
        self.assertNotIn("未配置外部告警通知", proc.stdout)

        self.assertEqual(mode_octal(self.out_dir), 0o700)
        self.assertEqual(mode_octal(self.out_dir / "alertmanager.yml"), 0o600)
        self.assert_amtool_valid(self.out_dir / "alertmanager.yml")

    def test_02_bearer_token_special_chars_in_separate_0600_file(self):
        url = 'https://hooks.example.com/am?tenant=ops&key=a%2Bb%3D&quote="hi"#frag:测试'
        token = 'obs-sentinel-6f3b9c2e-1234-4abc-9def-0123456789ab+/=:-\\"\'"专用token'
        proc = self.run_script(
            {"ALERT_WEBHOOK_URL": url, "ALERT_WEBHOOK_BEARER_TOKEN": token},
            extra_args=["--token-file-path", "/etc/alertmanager/token"],
        )
        self.assertEqual(proc.returncode, 0, proc.stderr)

        yaml_text = self.read_yaml()
        yaml_file = self.out_dir / "alertmanager.yml"
        token_file = self.out_dir / "token"

        # Token 绝不出现在 YAML、stdout、stderr 中；URL 原文也不打印到 stdout/stderr
        self.assertNotIn(token, yaml_text)
        self.assertNotIn(token, proc.stdout)
        self.assertNotIn(token, proc.stderr)
        self.assertNotIn(url, proc.stdout)
        self.assertNotIn(url, proc.stderr)

        # token 文件内容精确等于原 token（无额外换行），权限 0600
        self.assertEqual(token_file.read_bytes(), token.encode("utf-8"))
        self.assertEqual(mode_octal(token_file), 0o600)
        self.assertEqual(mode_octal(yaml_file), 0o600)
        self.assertEqual(mode_octal(self.out_dir), 0o700)

        # 双引号 YAML 标量往返还原（YAML 1.2 双引号标量兼容 JSON 字符串转义）
        url_line = next(line for line in yaml_text.splitlines() if line.strip().startswith("- url:"))
        cred_line = next(line for line in yaml_text.splitlines() if line.strip().startswith("credentials_file:"))
        self.assertEqual(json.loads(url_line.split("- url:", 1)[1].strip()), url)
        self.assertEqual(json.loads(cred_line.split(":", 1)[1].strip()), "/etc/alertmanager/token")
        self.assertIn("type: Bearer", yaml_text)
        self.assertIn("send_resolved: true", yaml_text)
        self.assert_amtool_valid(yaml_file)

    def test_03_missing_url_rejected_with_two_directions(self):
        for extra_env in ({}, {"ALERT_WEBHOOK_DISABLED": "0"}):
            with self.subTest(extra_env=extra_env):
                out_dir = self.out_dir / ("sub_" + extra_env.get("ALERT_WEBHOOK_DISABLED", "unset"))
                self.out_dir = out_dir
                proc = self.run_script({"ALERT_WEBHOOK_URL": "   ", **extra_env})
                self.assertNotEqual(proc.returncode, 0)
                self.assertIn("ALERT_WEBHOOK_URL", proc.stderr)
                self.assertIn("ALERT_WEBHOOK_DISABLED=1", proc.stderr)
                self.assertIn("方式一", proc.stderr)
                self.assertIn("方式二", proc.stderr)
                # 未生成可被 Alertmanager 加载的半成品配置
                self.assertFalse((out_dir / "alertmanager.yml").exists())

    def test_04_explicit_disable_succeeds_with_warning_and_no_webhook_url(self):
        # 即使同时残留 URL 与 token，显式禁用也必须不生成 webhook URL 配置
        proc = self.run_script(
            {
                "ALERT_WEBHOOK_DISABLED": "1",
                "ALERT_WEBHOOK_URL": "https://should-not-be-used.example.com/hook",
                "ALERT_WEBHOOK_BEARER_TOKEN": "should-not-be-written-token",
            }
        )
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertIn("未配置外部告警通知", proc.stdout)

        yaml_text = self.read_yaml()
        self.assertNotIn("webhook_configs", yaml_text)
        self.assertNotIn("should-not-be-used.example.com", yaml_text)
        self.assertNotIn("url:", yaml_text)
        self.assertNotIn("should-not-be-written-token", yaml_text)
        self.assertFalse((self.out_dir / "token").exists())
        self.assertEqual(mode_octal(self.out_dir / "alertmanager.yml"), 0o600)
        self.assert_amtool_valid(self.out_dir / "alertmanager.yml")

    def test_05_permissions_tightened_and_stale_token_removed(self):
        # 预置宽松权限目录与文件，验证脚本收紧权限
        self.out_dir.mkdir(parents=True, exist_ok=True)
        os.chmod(self.out_dir, 0o755)
        yaml_file = self.out_dir / "alertmanager.yml"
        yaml_file.write_text("stale", encoding="utf-8")
        os.chmod(yaml_file, 0o644)
        token_file = self.out_dir / "token"
        token_file.write_text("stale-token", encoding="utf-8")
        os.chmod(token_file, 0o644)

        proc1 = self.run_script(
            {"ALERT_WEBHOOK_URL": "https://am.example.internal/alert", "ALERT_WEBHOOK_BEARER_TOKEN": "tok-1"}
        )
        self.assertEqual(proc1.returncode, 0, proc1.stderr)
        self.assertEqual(mode_octal(self.out_dir), 0o700)
        self.assertEqual(mode_octal(yaml_file), 0o600)
        self.assertEqual(mode_octal(token_file), 0o600)
        self.assertEqual(token_file.read_text(encoding="utf-8"), "tok-1")

        # 改为不带 token 渲染：旧 token 文件必须清理，避免残留凭据
        proc2 = self.run_script({"ALERT_WEBHOOK_URL": "https://am.example.internal/alert"})
        self.assertEqual(proc2.returncode, 0, proc2.stderr)
        self.assertFalse(token_file.exists())
        self.assertNotIn("credentials_file", self.read_yaml())

        # 再改为禁用渲染：同样清理 token
        self.run_script({"ALERT_WEBHOOK_BEARER_TOKEN": "tok-2", "ALERT_WEBHOOK_URL": "https://am.example.internal"})
        self.assertTrue(token_file.exists())
        proc3 = self.run_script({"ALERT_WEBHOOK_DISABLED": "1", "ALERT_WEBHOOK_BEARER_TOKEN": "tok-3"})
        self.assertEqual(proc3.returncode, 0)
        self.assertFalse(token_file.exists())

    def test_06_git_check_ignore_hits_default_runtime_paths(self):
        # git check-ignore 为只读查询（不要求文件真实存在），直接验证仓库默认渲染目录被忽略
        for rel in (
            ".runtime/monitoring/alertmanager.yml",
            ".runtime/monitoring/token",
            ".runtime/monitoring/.alertmanager.yml.tmp",
        ):
            proc = subprocess.run(
                ["git", "check-ignore", "-q", rel],
                cwd=str(REPO_ROOT),
                capture_output=True,
                text=True,
                timeout=15,
            )
            self.assertEqual(proc.returncode, 0, f"{rel} 未被 .gitignore 忽略：{proc.stderr}")

        # 默认输出目录确实指向仓库下 .runtime/monitoring
        self.assertEqual(render_mod.DEFAULT_OUTPUT_DIR, REPO_ROOT / ".runtime" / "monitoring")

    def test_07_env_file_fallback_and_env_precedence_no_shell_eval(self):
        env_file = self.tmp_path / "test.env"
        # URL 含 &、$HOME 与 $() 字符串：解析器不得做 shell 变量展开或命令替换
        env_url = "https://env-file.example.com/hook?a=1&b=$HOME&c=$(whoami)"
        env_file.write_text(
            f"# comment\n{render_mod.ENV_URL}={env_url}\nALERT_WEBHOOK_BEARER_TOKEN='env-file-token'\n",
            encoding="utf-8",
        )
        self.env_file = env_file
        proc = self.run_script({})
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertIn(f'url: {json.dumps(env_url)}', self.read_yaml())
        self.assertEqual((self.out_dir / "token").read_text(encoding="utf-8"), "env-file-token")

        # 环境变量优先于 .env
        shell_url = "https://env-override.example.com/hook"
        proc2 = self.run_script({"ALERT_WEBHOOK_URL": shell_url, "ALERT_WEBHOOK_BEARER_TOKEN": "shell-tok"})
        self.assertEqual(proc2.returncode, 0, proc2.stderr)
        self.assertIn(f'url: {json.dumps(shell_url)}', self.read_yaml())
        self.assertNotIn("env-file.example.com", self.read_yaml())

    def test_08_timeout_validation_and_url_validation(self):
        # 默认 10s
        proc_default = self.run_script({"ALERT_WEBHOOK_URL": "https://ok.example.com/hook"})
        self.assertEqual(proc_default.returncode, 0)
        self.assertIn("ALERT_WEBHOOK_TIMEOUT=10s", proc_default.stdout)

        # 合法自定义时长
        proc_ok = self.run_script({"ALERT_WEBHOOK_URL": "https://ok.example.com/hook", "ALERT_WEBHOOK_TIMEOUT": "30s"})
        self.assertEqual(proc_ok.returncode, 0)
        self.assertIn("ALERT_WEBHOOK_TIMEOUT=30s", proc_ok.stdout)

        # 非法时长拒绝
        for bad_timeout in ("abc", "10", "10s; rm -rf /", "0s", "0ms", "-5s"):
            with self.subTest(timeout=bad_timeout):
                p = self.run_script({"ALERT_WEBHOOK_URL": "https://ok.example.com/hook", "ALERT_WEBHOOK_TIMEOUT": bad_timeout})
                self.assertNotEqual(p.returncode, 0)
                self.assertIn("ALERT_WEBHOOK_TIMEOUT", p.stderr)

        # 非法 URL 拒绝
        for bad_url in ("ftp://example.com/hook", "not-a-url", "https://exa mple.com/hook", "https://example.com/%zz"):
            with self.subTest(url=bad_url):
                p = self.run_script({"ALERT_WEBHOOK_URL": bad_url})
                self.assertNotEqual(p.returncode, 0)
                self.assertIn("ALERT_WEBHOOK_URL", p.stderr)

    def test_09_check_grafana_password_gate(self):
        # 未设置 / CHANGE_ME 占位拒绝
        for bad_pw in (None, "", "CHANGE_ME", "change-me-strong?", "please_CHANGE_ME_123"):
            with self.subTest(password=bad_pw):
                env = {"ALERT_WEBHOOK_URL": "https://ok.example.com/hook"}
                if bad_pw is not None:
                    env["GRAFANA_ADMIN_PASSWORD"] = bad_pw
                p = self.run_script(env, extra_args=["--check-grafana-password"])
                self.assertNotEqual(p.returncode, 0)
                self.assertIn("GRAFANA_ADMIN_PASSWORD", p.stderr)

        # 合法强密码放行
        p_ok = self.run_script(
            {"ALERT_WEBHOOK_URL": "https://ok.example.com/hook", "GRAFANA_ADMIN_PASSWORD": "X9!k2#pQ7$vR4@mZ"},
            extra_args=["--check-grafana-password"],
        )
        self.assertEqual(p_ok.returncode, 0, p_ok.stderr)
        self.assert_amtool_valid(self.out_dir / "alertmanager.yml")


if __name__ == "__main__":
    unittest.main()
