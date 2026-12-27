#!/usr/bin/env python3
"""渲染 Woodpecker Alertmanager 运行配置（仅依赖 Python 3 标准库）。

安全约束：
- 输入来自环境变量（或仓库根 .env 回退，已存在的环境变量优先）：
  ALERT_WEBHOOK_URL（必填，除非 ALERT_WEBHOOK_DISABLED=1）、可选 ALERT_WEBHOOK_BEARER_TOKEN、
  可选 ALERT_WEBHOOK_TIMEOUT（默认 10s，仅做格式校验，见下方超时说明）。
- Bearer Token 写入独立 0600 文件，YAML 通过 http_config.authorization.credentials_file 引用，
  避免明文出现在 YAML 及 Alertmanager /api/v2/status 的 config.original 中。
- 输出目录默认 <仓库根>/.runtime/monitoring（0700），alertmanager.yml 与 token 均为 0600；
  该目录已被根 .gitignore 的 /.runtime/ 忽略。stdout/stderr 绝不打印 Webhook URL 或 Token 原文。
"""

from __future__ import annotations

import argparse
import json
import os
import re
import sys
import tempfile
from pathlib import Path
from urllib.parse import urlparse

REPO_ROOT = Path(__file__).resolve().parents[2]
DEFAULT_OUTPUT_DIR = REPO_ROOT / ".runtime" / "monitoring"
DEFAULT_ENV_FILE = REPO_ROOT / ".env"
DEFAULT_CONTAINER_TOKEN_PATH = "/etc/alertmanager/token"

ENV_URL = "ALERT_WEBHOOK_URL"
ENV_DISABLED = "ALERT_WEBHOOK_DISABLED"
ENV_BEARER_TOKEN = "ALERT_WEBHOOK_BEARER_TOKEN"
ENV_TIMEOUT = "ALERT_WEBHOOK_TIMEOUT"
ENV_GRAFANA_PASSWORD = "GRAFANA_ADMIN_PASSWORD"

KNOWN_ENV_KEYS = (
    ENV_URL,
    ENV_DISABLED,
    ENV_BEARER_TOKEN,
    ENV_TIMEOUT,
    ENV_GRAFANA_PASSWORD,
)

# Prometheus model.Duration 语法（如 10s、500ms、1m30s）。
DURATION_RE = re.compile(r"^(?:\d+(?:ms|s|m|h|d|w|y))+$")
ENV_KEY_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")
BAD_PERCENT_ESCAPE_RE = re.compile(r"%(?![0-9A-Fa-f]{2})")

TIMEOUT_NOTE = (
    "说明：Alertmanager v0.27.0 的 webhook_configs 不提供 timeout 字段，单次出站通知超时由路由 "
    "group_interval（当前 1m，Alertmanager 下限 10s）决定；ALERT_WEBHOOK_TIMEOUT 仅作参数格式校验，"
    "不会写入不被支持的 YAML 字段。"
)


class ConfigError(Exception):
    """配置输入非法，需以非零退出并打印中文指引。"""


def parse_env_file(env_file: Path) -> dict[str, str]:
    """解析简单 KEY=VALUE 的 .env 文件（不做 shell 求值，不执行命令替换）。"""
    result: dict[str, str] = {}
    if not env_file.is_file():
        return result
    try:
        content = env_file.read_text(encoding="utf-8")
    except OSError as exc:
        raise ConfigError(f"读取 .env 文件失败（{env_file}）：{exc.strerror or exc}") from exc

    for raw_line in content.splitlines():
        line = raw_line.strip()
        if not line or line.startswith("#"):
            continue
        if line.startswith("export "):
            line = line[len("export "):].strip()
        if "=" not in line:
            continue
        key, raw_val = line.split("=", 1)
        key = key.strip()
        if not ENV_KEY_RE.match(key):
            continue
        val = raw_val.strip()
        if len(val) >= 2 and val[0] == val[-1] == '"':
            val = val[1:-1].replace('\\"', '"').replace("\\\\", "\\")
        elif len(val) >= 2 and val[0] == val[-1] == "'":
            val = val[1:-1]
        else:
            val = re.sub(r"\s+#.*$", "", val).strip()
        result[key] = val
    return result


def get_setting(key: str, file_env: dict[str, str]) -> str:
    if key in os.environ:
        return os.environ[key]
    return file_env.get(key, "")


def validate_webhook_url(raw_url: str) -> str:
    url = raw_url.strip()
    if any(ord(ch) < 32 or ord(ch) == 127 or ch.isspace() for ch in url):
        raise ConfigError(f"{ENV_URL} 包含空白字符或控制字符，请检查是否复制时带入换行/空格。")
    if BAD_PERCENT_ESCAPE_RE.search(url):
        raise ConfigError(f"{ENV_URL} 含非法的 % 转义序列（百分号后必须为两位十六进制字符）。")
    parsed = urlparse(url)
    if parsed.scheme not in ("http", "https"):
        raise ConfigError(f"{ENV_URL} 协议必须为 http 或 https（当前协议：{parsed.scheme or '未填写'}）。")
    if not parsed.hostname:
        raise ConfigError(f"{ENV_URL} 缺少有效的主机名（hostname）。")
    return url


def validate_bearer_token(raw_token: str) -> str:
    if not raw_token.strip():
        return ""
    if any(ch in raw_token for ch in ("\r", "\n", "\x00")):
        raise ConfigError(f"{ENV_BEARER_TOKEN} 不能包含换行或 NUL 控制字符。")
    return raw_token


def validate_timeout(raw_timeout: str) -> str:
    timeout = raw_timeout.strip() or "10s"
    if not DURATION_RE.fullmatch(timeout):
        raise ConfigError(
            f"{ENV_TIMEOUT} 格式非法：{timeout!r}。请使用 Prometheus 时长格式，例如 10s、30s、1m、500ms。"
        )
    if not any(int(n) > 0 for n in re.findall(r"\d+", timeout)):
        raise ConfigError(f"{ENV_TIMEOUT} 不能为 0，请使用正时长（如 10s）。")
    return timeout


def validate_grafana_password(password: str) -> None:
    stripped = password.strip()
    normalized = re.sub(r"[-_\s]", "", stripped).lower()
    looks_placeholder = (
        not stripped
        or "changeme" in normalized
        or "replaceme" in normalized
        or (stripped.startswith("<") and stripped.endswith(">"))
    )
    if looks_placeholder:
        raise ConfigError(
            f"{ENV_GRAFANA_PASSWORD} 未设置或仍为 CHANGE_ME 等占位值。"
            "请在 .env 或环境变量中设置强随机密码（例如 openssl rand -base64 24）后重试 make monitoring-up。"
        )


def yaml_double_quoted(value: str) -> str:
    # JSON 双引号字符串是合法的 YAML 1.2 双引号标量，能安全处理引号、反斜杠、冒号、# 与 Unicode。
    return json.dumps(value, ensure_ascii=False)


def render_yaml(url: str | None, bearer_token: str, token_path: str) -> str:
    header = (
        "# 由 scripts/deploy/render_alertmanager_config.py 自动生成，请勿手工编辑；改动请修改环境变量后重新渲染。\n"
        "# 文件权限 0600（目录 0700），含接收端 URL，严禁提交 Git（根 .gitignore 已忽略 /.runtime/）。\n"
    )
    common = (
        "global:\n"
        "  resolve_timeout: 5m\n"
        "\n"
        "route:\n"
        "  receiver: {receiver}\n"
        "  group_by: ['alertname', 'severity']\n"
        "  group_wait: 30s\n"
        "  group_interval: 1m\n"
        "  repeat_interval: 4h\n"
        "\n"
        "receivers:\n"
    )

    if url is None:
        return (
            header
            + "# 当前 ALERT_WEBHOOK_DISABLED=1：仅本机查看告警，不发送任何外部 Webhook 通知。\n"
            + (common.replace("{receiver}", "disabled-local-only"))
            + "  - name: disabled-local-only\n"
        )

    body = header + common.replace("{receiver}", "woodpecker-webhook")
    body += (
        "  - name: woodpecker-webhook\n"
        "    webhook_configs:\n"
        f"      - url: {yaml_double_quoted(url)}\n"
        "        send_resolved: true\n"
    )
    if bearer_token:
        body += (
            "        http_config:\n"
            "          authorization:\n"
            "            type: Bearer\n"
            f"            credentials_file: {yaml_double_quoted(token_path)}\n"
        )
    return body


def write_secure_file(path: Path, content: bytes) -> None:
    """原子写入并确保权限为 0600（覆盖已存在的宽松权限文件）。"""
    fd, tmp_name = tempfile.mkstemp(prefix=f".{path.name}.", dir=str(path.parent))
    tmp_path = Path(tmp_name)
    try:
        with os.fdopen(fd, "wb") as f:
            f.write(content)
            f.flush()
            os.fsync(f.fileno())
        os.chmod(tmp_path, 0o600)
        os.replace(tmp_path, path)
        os.chmod(path, 0o600)
    finally:
        if tmp_path.exists():
            tmp_path.unlink()


def remove_if_exists(path: Path) -> None:
    try:
        path.unlink()
    except FileNotFoundError:
        pass


def parse_args(argv: list[str] | None = None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="渲染 Alertmanager 配置到 .runtime/monitoring（0700/0600，不入库）。",
    )
    parser.add_argument(
        "--output-dir",
        default=str(DEFAULT_OUTPUT_DIR),
        help=f"输出目录（默认 {DEFAULT_OUTPUT_DIR}）",
    )
    parser.add_argument(
        "--token-file-path",
        default=DEFAULT_CONTAINER_TOKEN_PATH,
        help=(
            "写入 YAML credentials_file 的路径（默认容器内路径 "
            f"{DEFAULT_CONTAINER_TOKEN_PATH}；compose 将输出目录只读挂载到 /etc/alertmanager）。"
        ),
    )
    parser.add_argument(
        "--env-file",
        default=str(DEFAULT_ENV_FILE),
        help="可选 .env 文件路径（仅作环境变量缺省回退；环境变量已设置时优先使用环境变量）",
    )
    parser.add_argument(
        "--check-grafana-password",
        action="store_true",
        help="在渲染前同时检查 GRAFANA_ADMIN_PASSWORD 非空且非 CHANGE_ME 占位值（供 make monitoring-up 使用）",
    )
    return parser.parse_args(argv)


def main(argv: list[str] | None = None) -> int:
    args = parse_args(argv)
    try:
        file_env = parse_env_file(Path(args.env_file).resolve())

        disabled = get_setting(ENV_DISABLED, file_env).strip() == "1"
        raw_url = get_setting(ENV_URL, file_env)

        url: str | None = None
        bearer_token = ""
        if disabled:
            if raw_url.strip():
                print(
                    f"提示：已设置 {ENV_DISABLED}=1，尽管存在 {ENV_URL}，仍将按显式禁用处理（不外发告警）。",
                    file=sys.stderr,
                )
        else:
            if not raw_url.strip():
                raise ConfigError(
                    f"未配置 {ENV_URL}，且未显式设置 {ENV_DISABLED}=1，已拒绝渲染 Alertmanager 配置（未启动任何容器）。\n"
                    "请选择以下任一方式处理后重试：\n"
                    f"  方式一（外发告警到标准 Alertmanager Webhook 接收端）：在 .env 或环境变量中设置 "
                    f"{ENV_URL}=https://<你的告警网关或Webhook接收地址>（如接收端需要 Bearer 鉴权，另设 "
                    f"{ENV_BEARER_TOKEN}），然后重新执行 make monitoring-up。\n"
                    f"  方式二（仅本机查看、不外发告警）：显式设置 {ENV_DISABLED}=1（例如 "
                    f"ALERT_WEBHOOK_DISABLED=1 make monitoring-up），脚本将生成本地空接收器配置。"
                )
            url = validate_webhook_url(raw_url)
            bearer_token = validate_bearer_token(get_setting(ENV_BEARER_TOKEN, file_env))

        timeout = validate_timeout(get_setting(ENV_TIMEOUT, file_env))
        if args.check_grafana_password:
            validate_grafana_password(get_setting(ENV_GRAFANA_PASSWORD, file_env))

        output_dir = Path(args.output_dir).resolve()
        output_dir.mkdir(parents=True, exist_ok=True)
        os.chmod(output_dir, 0o700)

        token_file = output_dir / "token"
        yaml_text = render_yaml(url, bearer_token, args.token_file_path)

        # 先写 token 再原子替换 YAML，避免 YAML 已引用新 token 而文件尚未就绪的窗口。
        if url is not None and bearer_token:
            write_secure_file(token_file, bearer_token.encode("utf-8"))
        else:
            remove_if_exists(token_file)

        yaml_file = output_dir / "alertmanager.yml"
        write_secure_file(yaml_file, yaml_text.encode("utf-8"))

        print("Alertmanager 配置渲染完成：")
        print(f"  配置目录：{output_dir}（权限 0700）")
        print(f"  配置文件：{yaml_file.name}（权限 0600），凭据文件引用路径：{args.token_file_path if bearer_token else '未配置'}")
        if disabled:
            print(
                "  【警示】当前已显式设置 ALERT_WEBHOOK_DISABLED=1，未配置外部告警通知！"
                "告警仅保留在本机 Prometheus/Alertmanager 中查看，不会通过 Webhook 外发；生产上线前请务必配置 ALERT_WEBHOOK_URL。"
            )
        else:
            print("  外部告警外发：已启用标准 Alertmanager Webhook（send_resolved: true）。")
            print(f"  Bearer 鉴权：{'已启用（token 写入独立 0600 文件，未内联进 YAML）' if bearer_token else '未启用'}")
            print(f"  ALERT_WEBHOOK_TIMEOUT={timeout}。{TIMEOUT_NOTE}")
        print("  安全提醒：stdout 不打印 Webhook URL 与 Token；请勿将 .runtime/ 提交到 Git。")
        return 0
    except ConfigError as exc:
        print(f"配置检查失败：{exc}", file=sys.stderr)
        return 2
    except OSError as exc:
        print(f"写入 Alertmanager 配置失败（系统错误，不含敏感值）：errno={exc.errno} {exc.strerror}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
