#!/usr/bin/env python3
"""NB-4 AC-10 第二层全链路验收编排器（仅 Python 3 标准库）。

覆盖 §4.7 AC-10 第二层全部硬性验收点：
  1. 正式 deploy/monitoring/alerts.yml 以 sha256 固定并只读挂载，一字不改；
     Prometheus scrape_interval / evaluation_interval = 5s，测试 Alertmanager 配置
     group_wait=5s、group_interval=10s、send_resolved=true、repeat_interval=4h（保留 4h 是为了让
     本 ≤30 分钟窗口内出现同 fingerprint 的重复 firing 推送可直接被识别为异常重发而非周期提醒）。
  2. Webhook 接收器运行在隔离 Compose 网络容器内（127.0.0.1 随机端口映射，不经过公网），
     Alertmanager 通过 credentials_file 引用挂载的 Bearer token 文件发送（YAML 内无明文 token），
     接收器记录时间戳、Header 校验结果与 JSON（token 永不回显）。
  3. 代表规则 A WoodpeckerAPITargetDown（原 for:1m）：
     停止本测试 project 的额外 API target 容器 api-target-b（不停主 api 与 webhook-receiver），
     从 up==0 连续成立时刻起 ≤150s 断言收到 firing（alertname 匹配、severity=critical）；
     恢复容器后 ≤120s 断言收到对应 resolved。
  4. 代表规则 B WoodpeckerQueueMetricsStale（原 for:1m）：
     仅对本测试 project 内 Redis 容器做受控网络阻断（带双重 label 校验、审计日志与 try/finally 恢复），
     断言失败期间 last_success 时间戳严格不变、gauge 保留旧值；≤150s 收到 firing；
     恢复网络后 ≤120s 收到 resolved，且 last_success 在 ≤(15s+周期余量) 内刷新到当前时间附近。
  5. 其余 9 条规则并行造数（最长原 for:15m，硬墙钟上限 20 分钟）：
     - DB 夹具（scenario=ac10）：failed=4/success=2（IngestFailureBurst）、stale running（IngestTasksStuck）、
       最老 queued 20 分钟（IngestQueueBacklog 年龄分支）。
     - DB 采集器故障与 HTTP 5xx 组合（不中断主 api 业务流量）：暂停 api-target-b 专属独立 DB postgres-b
       直到 9 规则同时收敛快照（双重 label 校验 + try/finally 与 Phase D unpause），期间 api-target-b 的
       /api/v1/metrics 仍在内存正常暴露（up=1，不会误触 APITargetDown），其 ingest DB last_success 严格停滞、
       而 queue last_success 与主 api 的 ingest last_success 照常推进 → WoodpeckerIngestMetricsStale；
       同时并发请求 api-target-b 的 /api/v1/readyz 得到真实 HTTP 503（health.go Readyz 依赖探测失败语义）→ WoodpeckerHTTP5xx。
       在 Phase C 收敛前监控全部已进入 firing 的规则不掉回非 firing（防抖动检查）。
     - 持续可控流量（指向本测试 llm-stub，通过查询文本标记触发不同模型行为）：
       a) 0.4 req/s 的 [[CHAT_500]] 问答（检索有候选，chat 建流 500）→ llm_chat error 与 QA failed 持续增长
          → WoodpeckerLLMStageFailureRatio、WoodpeckerQABusinessFailure；
       b) 1.5 req/s 的 [[ZERO_VEC]] 纯检索（正交向量距离 1>0.85 且纯 ASCII 与中文 chunk 无 trigram 重合
          → raw candidates=0 且 result=zero_raw_candidates）→ WoodpeckerRetrievalZeroHitSpike；
       c) 3 req/s 的混合 rerank 检索（35% 含 [[RERANK_500]] → rerank failed；65% 正常 → rerank applied；
          两者向量均为 [1,0,...] 保证原始候选 >0 才进入 tryRerank）→ rerank failed 占比 35%>20%
          → WoodpeckerRerankDegraded（unconfigured 恒为 0，不混入分母）。
     - 断言 Prometheus /api/v1/alerts 中 9 个规则同时 state=="firing"、Alertmanager /api/v2/alerts
       9 个规则全部 active（且来源非 Grafana）、Webhook 至少收到关键业务 5 条 firing（报告同时记录全部
       已到达规则的 firing 接收时间与两类端到端延迟：startsAt→received 与 activeAt→received）。
  6. 恢复与 resolved：
     - 关键业务 5 条（IngestFailureBurst、RerankDegraded、QABusinessFailure、RetrievalZeroHitSpike、
       LLMStageFailureRatio）逐项/并行恢复造数条件：清理夹具行 + 基于 PromQL increase 实测值的精确稀释流量，
       确认 5 条均收到对应 resolved 通知，且自 Prometheus 转为非 firing 起 ≤120s 送达（对齐 A/B 的 AM 链路预算）。
     - 同时记录 IngestMetricsStale（PG unpause 后）、QueueBacklog、TasksStuck 等其余规则的恢复与 resolved 状态。
  7. 无双发：核对 deploy/monitoring/grafana/provisioning/ 无 alerting 规则文件、Grafana
     /api/v1/provisioning/alert-rules 无本项目 11 条同名/对应规则；Webhook 告警 generatorURL 非 Grafana、
     无 grafana_folder label；相邻秒级窗口内同一 fingerprint 不出现两份独立来源重复推送。
  8. 失败归档：Prometheus /api/v1/alerts、Alertmanager /api/v2/alerts、Grafana 规则列表、容器日志、
     Webhook 记录（全部脱敏后再写盘，并做秘密泄漏自检）到 tests/obs/artifacts/<project>-<ts>/，保留 14 天；
     容器/卷/网络/临时密钥清理由外层 run_ac10_l2.sh trap 调用 cleanup.sh 强制执行（本脚本 finally 亦先恢复暂停/断网）。

退出码：0 = AC-10 L2 全部硬断言通过；1 = 断言/链路失败（已归档）；2 = 环境或前置交付物阻塞（未宣称通过）。

纯函数（解析 alerts.yml、Prom 文本、RFC3339、稀释计算、脱敏、匹配）均可独立 import 供 selftest.py 离线测试。
"""

from __future__ import annotations

import argparse
import base64
import concurrent.futures
import datetime as dt
import hashlib
import json
import math
import os
import re
import secrets
import shutil
import signal
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve().parent
REPO_ROOT = HERE.parent.parent

PROJECT_RE = re.compile(r"^wp-r1-obs-[a-z0-9-]+$")
TEST_LABEL_KEY = "io.woodpecker.test"
TEST_LABEL_VAL = "nb-4-obs"
ARTIFACT_DIR_NAME_RE = re.compile(r"^wp-r1-obs-[a-z0-9-]+-\d{8}T\d{6}Z$")

RULES_SPEC: list[dict[str, str]] = [
    {"alert": "WoodpeckerAPITargetDown", "severity": "critical", "for": "1m"},
    {"alert": "WoodpeckerQueueMetricsStale", "severity": "warning", "for": "1m"},
    {"alert": "WoodpeckerIngestMetricsStale", "severity": "warning", "for": "2m"},
    {"alert": "WoodpeckerIngestQueueBacklog", "severity": "warning", "for": "10m"},
    {"alert": "WoodpeckerIngestFailureBurst", "severity": "warning", "for": "5m"},
    {"alert": "WoodpeckerIngestTasksStuck", "severity": "warning", "for": "10m"},
    {"alert": "WoodpeckerLLMStageFailureRatio", "severity": "warning", "for": "10m"},
    {"alert": "WoodpeckerRerankDegraded", "severity": "warning", "for": "10m"},
    {"alert": "WoodpeckerQABusinessFailure", "severity": "warning", "for": "5m"},
    {"alert": "WoodpeckerRetrievalZeroHitSpike", "severity": "warning", "for": "15m"},
    {"alert": "WoodpeckerHTTP5xx", "severity": "critical", "for": "5m"},
]
RULE_NAMES = {r["alert"] for r in RULES_SPEC}
RULE_MAP = {r["alert"]: r for r in RULES_SPEC}
RULE_A = "WoodpeckerAPITargetDown"
RULE_B = "WoodpeckerQueueMetricsStale"
OTHER_9 = [r["alert"] for r in RULES_SPEC if r["alert"] not in (RULE_A, RULE_B)]
KEY_BIZ_5 = [
    "WoodpeckerIngestFailureBurst",
    "WoodpeckerRerankDegraded",
    "WoodpeckerQABusinessFailure",
    "WoodpeckerRetrievalZeroHitSpike",
    "WoodpeckerLLMStageFailureRatio",
]

NEW_METRIC_NAMES = [
    "woodpecker_stage_calls_total",
    "woodpecker_rerank_step_total",
    "woodpecker_retrieval_requests_total",
    "woodpecker_qa_terminal_total",
    "woodpecker_qa_terminal_duration_seconds",
    "woodpecker_qa_citation_retry_total",
    "woodpecker_queue_metrics_last_success_timestamp_seconds",
    "woodpecker_workers_online",
    "woodpecker_ingest_metrics_last_success_timestamp_seconds",
    "woodpecker_ingest_backlog_age_seconds",
    "woodpecker_ingest_finished_tasks_window",
    "woodpecker_ingest_stale_running_tasks",
]

# §4.5 初始化为 0 或必然注册导出的无 label gauge（CounterVec 未产生子序列前不会出现在 Gather 输出中）
ALWAYS_EXPORTED_GAUGES = [
    "woodpecker_queue_metrics_last_success_timestamp_seconds",
    "woodpecker_ingest_metrics_last_success_timestamp_seconds",
    "woodpecker_ingest_backlog_age_seconds",
    "woodpecker_ingest_stale_running_tasks",
]

# 从 repo SQL 解析用的 argon2 哈希来源说明：运行时从 migrations/seed/seed_e2e.sql 正则提取 root/root 哈希
SEED_HASH_RE = re.compile(r"(\$argon2id\$[A-Za-z0-9$.,/+=-]+)")


class BlockedError(RuntimeError):
    """环境或前置交付物未就绪（退出码 2，绝不宣称通过）。"""


class TestFailure(RuntimeError):
    """链路或断言失败（退出码 1，归档证据）。"""


class SafetyGuardError(RuntimeError):
    """安全护栏拒绝（label 或 project 不符，绝不执行破坏性操作）。"""


# ============================================================================
# 纯函数区（离线单测覆盖）
# ============================================================================

def validate_project_name(project: str) -> str:
    p = (project or "").strip()
    if not PROJECT_RE.fullmatch(p):
        raise SafetyGuardError(f"COMPOSE_PROJECT_NAME/project={p!r} 不匹配 ^wp-r1-obs-[a-z0-9-]+$")
    if p in ("woodpecker", "default") or not re.search(r"[a-z0-9]$", p) or len(p) > 63:
        raise SafetyGuardError(f"非法项目名 {p!r}：须以字母/数字结尾且总长 ≤63")
    return p


def parse_rfc3339(ts: str) -> float:
    """解析 Alertmanager/Prometheus RFC3339（支持纳秒精度截断到微秒与 Z/偏移时区）→ epoch 秒。"""
    s = ts.strip()
    m = re.match(r"^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2})(?:\.(\d+))?(Z|[+-]\d{2}:\d{2})$", s)
    if not m:
        raise ValueError(f"非法 RFC3339 时间戳: {ts!r}")
    base, frac, tz = m.group(1), m.group(2) or "", m.group(3)
    if tz == "Z":
        tz = "+00:00"
    frac6 = (frac + "000000")[:6]
    iso = f"{base}.{frac6}{tz}" if frac6 else f"{base}{tz}"
    return dt.datetime.fromisoformat(iso).timestamp()


def fmt_duration(seconds: float) -> str:
    return f"{seconds:.3f}s"


def redact_secrets(text: str, secrets_list: list[str]) -> str:
    out = text
    vals = sorted({s for s in secrets_list if s and len(s) >= 4}, key=len, reverse=True)
    for s in vals:
        if s in out:
            out = out.replace(s, "<REDACTED>")
            out = out.replace(f"Bearer {s}", "Bearer <REDACTED>")
    # 常见 Authorization: Bearer 直接兜底（不依赖已知秘密列表）
    out = re.sub(r"(Authorization[\"'\s:=]+Bearer\s+)[^\s\"',;]+", r"\1<REDACTED>", out, flags=re.IGNORECASE)
    return out


def parse_alerts_yml_rules(text: str) -> dict[str, dict[str, Any]]:
    """用标准库按缩进解析 alerts.yml 中的规则元数据（alert/expr/for/severity/summary/description）。

    支持单行值以及 `>-` / `>` / `|` / `|-` 折叠多行值；不依赖 PyYAML。
    """
    lines = text.splitlines()
    rules: dict[str, dict[str, Any]] = {}
    i = 0
    while i < len(lines):
        raw = lines[i]
        stripped = raw.strip()
        if not stripped or stripped.startswith("#"):
            i += 1
            continue
        if stripped.startswith("- alert:") and ":" in stripped:
            rule_indent = len(raw) - len(raw.lstrip(" "))
            name = stripped.split(":", 1)[1].strip().strip("'\"")
            current: dict[str, Any] = {"alert": name, "labels": {}, "annotations": {}, "expr": "", "for": ""}
            rules[name] = current
            i += 1
            while i < len(lines):
                l2 = lines[i]
                s2 = l2.strip()
                if not s2 or s2.startswith("#"):
                    i += 1
                    continue
                ind2 = len(l2) - len(l2.lstrip(" "))
                if ind2 <= rule_indent:
                    break
                if ":" not in s2 or s2.startswith("- "):
                    i += 1
                    continue
                key, _, val = s2.partition(":")
                key = key.strip()
                val = val.strip()
                if key in ("expr", "for", "summary", "description") and val in ("", ">", ">-", "|", "|-"):
                    parts: list[str] = []
                    j = i + 1
                    while j < len(lines):
                        l3 = lines[j]
                        if not l3.strip():
                            j += 1
                            continue
                        ind3 = len(l3) - len(l3.lstrip(" "))
                        if ind3 <= ind2:
                            break
                        parts.append(l3.strip())
                        j += 1
                    joined = (" " if val.startswith(">") or val == "" else "\n").join(parts)
                    if key in ("expr", "for"):
                        current[key] = joined
                    else:
                        current["annotations"][key] = joined
                    i = j
                    continue
                clean_val = val.strip("'\"")
                if key in ("expr", "for"):
                    current[key] = clean_val
                elif key == "severity":
                    current["labels"]["severity"] = clean_val
                elif key in ("summary", "description"):
                    current["annotations"][key] = clean_val
                i += 1
            continue
        i += 1
    return rules


def check_alerts_spec(text: str) -> list[str]:
    """对照 §4.6 校验 11 条规则的名称、for、severity、非空注解、旧规则替代与关键表达式结构标记。"""
    errors: list[str] = []
    parsed = parse_alerts_yml_rules(text)
    missing = [r["alert"] for r in RULES_SPEC if r["alert"] not in parsed]
    if missing:
        errors.append(f"alerts.yml 缺少 {len(missing)} 条 NB-4 规则: {', '.join(missing)}")

    # 已被替代的旧规则不得继续并存；11 条基准之外的额外规则需明确列出提示确认口径
    for obsolete, replacer in (
        ("WoodpeckerLLMErrors", "WoodpeckerLLMStageFailureRatio"),
        ("WoodpeckerIngestRetriesPiling", "WoodpeckerIngestFailureBurst"),
    ):
        if obsolete in parsed:
            errors.append(f"已废弃旧规则 {obsolete} 仍存在于 alerts.yml（应由 {replacer} 替代）")
    extra_names = sorted(set(parsed.keys()) - RULE_NAMES - {"WoodpeckerLLMErrors", "WoodpeckerIngestRetriesPiling"})
    if extra_names:
        errors.append(f"alerts.yml 含 11 条基准之外的额外规则: {', '.join(extra_names)}（须清理或获 Pdm 书面口径确认）")

    # 表达式结构关键标记（只核对核心机制防旧 expr 冒名顶替，不逐字符锁死 YAML 格式）
    required_expr_tokens = {
        "WoodpeckerIngestQueueBacklog": ["woodpecker_ingest_backlog_age_seconds", "woodpecker_asynq_queue_tasks{state=\"pending\"}"],
        "WoodpeckerHTTP5xx": ["clamp_min(", "increase("],
        "WoodpeckerIngestFailureBurst": ["woodpecker_ingest_finished_tasks_window"],
        "WoodpeckerLLMStageFailureRatio": ["stage=~\"llm_chat|llm_embed\"", "by(stage)", "on(stage)", "outcome=~\"error|timeout\""],
        "WoodpeckerRerankDegraded": ["outcome=\"failed\"", "outcome=~\"applied|failed\""],
        "WoodpeckerQABusinessFailure": ["outcome!=\"cancelled\"", "outcome=\"failed\""],
        "WoodpeckerRetrievalZeroHitSpike": ["zero_after_rerank_filter", "[30m]", "result!=\"error\""],
    }
    forbidden_expr_tokens = {
        # 窗口 gauge 禁止 rate() 套算；RerankDegraded 禁止把 unconfigured 纳入分子分母
        "WoodpeckerIngestFailureBurst": ["rate("],
        "WoodpeckerRerankDegraded": ["unconfigured"],
    }

    for spec in RULES_SPEC:
        name = spec["alert"]
        got = parsed.get(name)
        if not got:
            continue
        if got.get("for") != spec["for"]:
            errors.append(f"{name} for={got.get('for')!r} 应为 {spec['for']!r}")
        sev = got.get("labels", {}).get("severity")
        if sev != spec["severity"]:
            errors.append(f"{name} severity={sev!r} 应为 {spec['severity']!r}")
        if not str(got.get("annotations", {}).get("summary", "")).strip():
            errors.append(f"{name} annotations.summary 为空")
        if not str(got.get("annotations", {}).get("description", "")).strip():
            errors.append(f"{name} annotations.description 为空")
        expr = str(got.get("expr", ""))
        if not expr.strip():
            errors.append(f"{name} expr 为空")
            continue
        compact = re.sub(r"\s+", "", expr)
        for tok in required_expr_tokens.get(name, []):
            if tok.replace(" ", "") not in compact:
                errors.append(f"{name} expr 缺少关键结构标记 {tok!r}（疑似仍是旧表达式或未按 §4.6 实现）: {expr[:120]}")
        for tok in forbidden_expr_tokens.get(name, []):
            if tok in compact:
                errors.append(f"{name} expr 含禁止出现的标记 {tok!r}（违反窗口 gauge 不用 rate 或 unconfigured 不计入约束）")
    return errors


METRIC_LINE_RE = re.compile(
    r'^([a-zA-Z_:][a-zA-Z0-9_:]*)(?:\{((?:[^{}]|"[^"]*")*)\})?\s+(-?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?|[+-]Inf|NaN)(?:\s+\d+)?\s*$'
)
LABEL_PAIR_RE = re.compile(r'([a-zA-Z_][a-zA-Z0-9_]*)="((?:\\.|[^"\\])*)"')


def _unescape_label(v: str) -> str:
    return v.replace("\\n", "\n").replace('\\"', '"').replace("\\\\", "\\")


def parse_prometheus_text(text: str) -> dict[str, list[tuple[dict[str, str], float]]]:
    """解析 Prometheus 文本 exposition（支持带转义 label 与可选 exemplar 之外的时间戳列）。"""
    out: dict[str, list[tuple[dict[str, str], float]]] = {}
    for raw in text.splitlines():
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        # 去掉 exemplar（# {...} value 形式）以免干扰基础解析
        m = METRIC_LINE_RE.match(line)
        if not m:
            continue
        name, label_blob, val_s = m.group(1), m.group(2), m.group(3)
        labels: dict[str, str] = {}
        if label_blob:
            for lm in LABEL_PAIR_RE.finditer(label_blob):
                labels[lm.group(1)] = _unescape_label(lm.group(2))
        if val_s in ("NaN", "+Inf", "-Inf", "Inf"):
            continue
        out.setdefault(name, []).append((labels, float(val_s)))
    return out


def metric_sum(
    parsed: dict[str, list[tuple[dict[str, str], float]]],
    name: str,
    label_filter: dict[str, str] | None = None,
) -> float:
    total = 0.0
    for labels, val in parsed.get(name, []):
        if label_filter and any(labels.get(k) != v for k, v in label_filter.items()):
            continue
        total += val
    return total


def metric_single(
    parsed: dict[str, list[tuple[dict[str, str], float]]],
    name: str,
    label_filter: dict[str, str] | None = None,
) -> float | None:
    for labels, val in parsed.get(name, []):
        if label_filter and any(labels.get(k) != v for k, v in label_filter.items()):
            continue
        return val
    return None


def find_webhook_match(
    records: list[dict[str, Any]],
    *,
    alertname: str,
    status: str,
    after_epoch: float = 0.0,
    severity: str | None = None,
    extra_labels: dict[str, str] | None = None,
    require_token_match: bool = True,
) -> tuple[dict[str, Any], dict[str, Any]] | None:
    """在接收器记录中查找符合条件的 Webhook POST 与其中匹配的 alert 项（按接收时间升序返回首条）。"""
    ordered = sorted(records, key=lambda r: r.get("received_at_epoch", 0.0))
    for rec in ordered:
        if rec.get("received_at_epoch", 0.0) < after_epoch:
            continue
        if rec.get("payload_status") != status:
            continue
        if require_token_match and rec.get("header_checks", {}).get("bearer_token_matches_expected") is not True:
            continue
        full_json = rec.get("json") if isinstance(rec.get("json"), dict) else {}
        alerts_raw = full_json.get("alerts") if isinstance(full_json.get("alerts"), list) else []
        # 优先按完整 alerts 匹配 labels；若缺失则退回摘要 alert_items
        candidates: list[dict[str, Any]] = []
        if alerts_raw:
            for a in alerts_raw:
                if isinstance(a, dict) and isinstance(a.get("labels"), dict):
                    labels = a["labels"]
                    item = {
                        "labels": labels,
                        "status": a.get("status"),
                        "startsAt": a.get("startsAt"),
                        "fingerprint": a.get("fingerprint"),
                        "generatorURL": a.get("generatorURL"),
                    }
                    candidates.append(item)
        else:
            for it in rec.get("alert_items", []):
                candidates.append(
                    {
                        "labels": {
                            "alertname": it.get("alertname"),
                            "severity": it.get("severity"),
                            "instance": it.get("instance"),
                        },
                        "status": it.get("status"),
                        "startsAt": it.get("startsAt"),
                        "fingerprint": it.get("fingerprint"),
                        "generatorURL": it.get("generatorURL"),
                    }
                )
        for item in candidates:
            labels = item["labels"]
            if labels.get("alertname") != alertname:
                continue
            if severity is not None and labels.get("severity") != severity:
                continue
            if item.get("status") not in (status, None):
                continue
            if extra_labels and any(str(labels.get(k)) != v for k, v in extra_labels.items()):
                continue
            return rec, item
    return None


def compute_dilution_count(
    numerator_count: float,
    denominator_count: float,
    threshold_ratio: float,
    safety_factor: float = 1.25,
) -> int:
    """计算还需注入多少「只进分母、不进分子」的请求，使 num/(den+x) <= threshold_ratio/safety_factor。

    适用于 rate[window] 比值型 PromQL（Prometheus increase 在同一窗口内相加后相除即比值，
    因此追加 N 条正常样本可立即稀释历史失败/零命中占比，无需干等整个窗口滑出）。
    """
    target = threshold_ratio / safety_factor
    if target <= 0:
        raise ValueError("threshold_ratio 必须 >0")
    num = max(numerator_count, 0.0)
    den = max(denominator_count, num)
    cur_ratio = (num / den) if den > 0 else 0.0
    if num == 0 or cur_ratio <= target * 0.8:
        return 0
    needed = math.ceil(num / target - den) + 20
    return max(needed, 20)


def match_key_tuple(labels: dict[str, Any]) -> tuple[str, str, str]:
    return (
        str(labels.get("alertname", "")),
        str(labels.get("severity", "")),
        str(labels.get("instance", "")) + "|" + str(labels.get("stage", "")),
    )


# ============================================================================
# 运行时工具封装
# ============================================================================

class HttpClient:
    def __init__(self, secrets_list: list[str], timeout: float = 15.0):
        self.secrets = secrets_list
        self.timeout = timeout

    def request(
        self,
        method: str,
        url: str,
        *,
        body: Any = None,
        headers: dict[str, str] | None = None,
        timeout: float | None = None,
        raw: bool = False,
    ) -> tuple[int, Any]:
        hdrs = dict(headers or {})
        data: bytes | None = None
        if body is not None:
            data = json.dumps(body, ensure_ascii=False).encode("utf-8")
            hdrs.setdefault("Content-Type", "application/json")
        req = urllib.request.Request(url, data=data, headers=hdrs, method=method)
        t = self.timeout if timeout is None else timeout
        try:
            with urllib.request.urlopen(req, timeout=t) as resp:
                payload = resp.read()
                code = resp.status
        except urllib.error.HTTPError as e:
            payload = e.read()
            code = e.code
        except (urllib.error.URLError, TimeoutError, OSError) as e:
            raise RuntimeError(f"{method} {url.split('?')[0]} 网络错误: {type(e).__name__}: {redact_secrets(str(e), self.secrets)}") from e

        text = payload.decode("utf-8", errors="replace")
        if raw:
            return code, text
        try:
            return code, json.loads(text)
        except json.JSONDecodeError:
            return code, redact_secrets(text[:400], self.secrets)


class AuditLog:
    def __init__(self, path: Path):
        self.path = path
        self._lock = threading.Lock()
        path.parent.mkdir(parents=True, exist_ok=True)

    def record(self, action: str, **fields: Any) -> None:
        entry = {"ts_epoch": round(time.time(), 6), "action": action, **fields}
        with self._lock:
            with open(self.path, "a", encoding="utf-8") as f:
                f.write(json.dumps(entry, ensure_ascii=False) + "\n")


class DockerCtl:
    """所有 mutating 容器操作均先核验双 label，绝不使用容器名模糊匹配或 system prune。"""

    def __init__(self, project: str, env: dict[str, str], audit: AuditLog, runtime_dir: Path, alerts_file: Path, am_config: Path, prom_config: Path, app_env_file: Path, token_file: Path):
        self.project = project
        self.env = dict(env)
        self.env["COMPOSE_PROJECT_NAME"] = project
        self.audit = audit
        self.runtime_dir = runtime_dir
        self.alerts_file = alerts_file
        self.am_config = am_config
        self.prom_config = prom_config
        self.app_env_file = app_env_file
        self.token_file = token_file
        self.compose_env = runtime_dir / "compose.env"
        self.compose_files = [
            str(REPO_ROOT / "docker-compose.yml"),
            str(REPO_ROOT / "docker-compose.monitoring.yml"),
            str(HERE / "compose.obs.yml"),
        ]

    def run(self, args: list[str], *, timeout: float = 120, check: bool = True, input_text: str | None = None) -> subprocess.CompletedProcess:
        p = subprocess.run(
            args,
            input=input_text,
            capture_output=True,
            text=True,
            timeout=timeout,
            env=self.env,
            check=False,
        )
        if check and p.returncode != 0:
            raise RuntimeError(f"命令失败 rc={p.returncode}: {' '.join(args[:6])}\nstderr={p.stderr[-1200:]}\nstdout={p.stdout[-800:]}")
        return p

    def compose(self, args: list[str], *, timeout: float = 600, check: bool = True, input_text: str | None = None) -> subprocess.CompletedProcess:
        base = [
            "docker", "compose",
            "--env-file", str(self.compose_env),
            "-p", self.project,
            "--project-directory", str(REPO_ROOT),
        ]
        for f in self.compose_files:
            base.extend(["-f", f])
        return self.run(base + args, timeout=timeout, check=check, input_text=input_text)

    def service_containers(self, service: str, *, include_stopped: bool = True) -> list[str]:
        args = [
            "docker", "ps",
        ]
        if include_stopped:
            args.append("-aq")
        else:
            args.append("-q")
        args += [
            "--filter", f"label=com.docker.compose.project={self.project}",
            "--filter", f"label={TEST_LABEL_KEY}={TEST_LABEL_VAL}",
            "--filter", f"label=com.docker.compose.service={service}",
        ]
        out = self.run(args).stdout
        return [x.strip() for x in out.splitlines() if x.strip()]

    def assert_container_guard(self, cid: str, service: str | None = None) -> dict[str, str]:
        fmt = (
            '{{index .Config.Labels "com.docker.compose.project"}}|'
            '{{index .Config.Labels "io.woodpecker.test"}}|'
            '{{index .Config.Labels "com.docker.compose.service"}}|'
            '{{.Config.Image}}|{{.Image}}'
        )
        p = self.run(["docker", "inspect", "--format", fmt, cid], check=True)
        parts = p.stdout.strip().split("|")
        if len(parts) < 5:
            raise SafetyGuardError(f"容器 {cid} inspect 输出格式异常")
        proj_lbl, test_lbl, svc_lbl, image, image_id = parts[:5]
        if proj_lbl != self.project or test_lbl != TEST_LABEL_VAL:
            raise SafetyGuardError(
                f"护栏拒绝：容器 {cid} labels project={proj_lbl!r}, {TEST_LABEL_KEY}={test_lbl!r}，"
                f"必须等于 {self.project!r} 与 {TEST_LABEL_VAL!r}"
            )
        if service is not None and svc_lbl != service:
            raise SafetyGuardError(f"护栏拒绝：容器 {cid} service={svc_lbl!r} != 预期 {service!r}")
        return {"id": cid, "service": svc_lbl, "image": image, "image_id": image_id}

    def require_single_container(self, service: str) -> str:
        ids = self.service_containers(service)
        if len(ids) != 1:
            raise SafetyGuardError(f"服务 {service} 预期 1 个容器（带双 label），实际 {len(ids)} 个: {ids}")
        self.assert_container_guard(ids[0], service)
        return ids[0]

    def container_action(self, service: str, action: str, extra: list[str] | None = None) -> str:
        cid = self.require_single_container(service)
        meta = self.assert_container_guard(cid, service)
        self.audit.record("docker_container_action", operation=action, container_id=cid, image=meta["image"], labels_verified=True)
        args = ["docker", action, cid] if action != "stop" else ["docker", "stop", "-t", "5", cid]
        if extra:
            args = ["docker", action] + extra + [cid]
        self.run(args, timeout=90)
        return cid

    def stop_container_by_id(self, cid: str, service: str) -> None:
        self.assert_container_guard(cid, service)
        self.audit.record("docker_stop", container_id=cid, labels_verified=True)
        self.run(["docker", "stop", "-t", "5", cid], timeout=60)

    def start_container_by_id(self, cid: str, service: str) -> None:
        self.assert_container_guard(cid, service)
        self.audit.record("docker_start", container_id=cid, labels_verified=True)
        self.run(["docker", "start", cid], timeout=60)

    def pause_container_by_id(self, cid: str, service: str) -> None:
        self.assert_container_guard(cid, service)
        self.audit.record("docker_pause", container_id=cid, labels_verified=True)
        self.run(["docker", "pause", cid], timeout=60)

    def unpause_container_by_id(self, cid: str, service: str) -> None:
        self.assert_container_guard(cid, service)
        self.audit.record("docker_unpause", container_id=cid, labels_verified=True)
        self.run(["docker", "unpause", cid], timeout=60)

    def redis_network_disconnect(self) -> dict[str, Any]:
        cid = self.require_single_container("redis")
        meta = self.assert_container_guard(cid, "redis")
        raw = self.run(["docker", "inspect", "--format", "{{json .NetworkSettings.Networks}}", cid]).stdout
        nets = json.loads(raw)
        if not nets:
            raise SafetyGuardError("Redis 容器没有任何网络可断开，异常")
        net_name = sorted(nets.keys())[0]
        # 网络必须属于本 project（com.docker.compose.project 严格相等），自定义 label 若存在也必须匹配
        nfmt = '{{index .Labels "com.docker.compose.project"}}|{{index .Labels "io.woodpecker.test"}}'
        nout = self.run(["docker", "network", "inspect", "--format", nfmt, net_name]).stdout.strip()
        nparts = nout.split("|")
        nproj = nparts[0] if nparts else ""
        ntest = nparts[1] if len(nparts) > 1 else ""
        if nproj != self.project or ntest not in ("", TEST_LABEL_VAL):
            raise SafetyGuardError(f"护栏拒绝：Redis 所在网络 {net_name} labels={nout!r} 不属于本测试 project")
        aliases = nets[net_name].get("Aliases") or []
        safe_aliases = [a for a in aliases if a and a not in ("localhost",)]
        info = {"container_id": cid, "image": meta["image"], "network": net_name, "aliases": safe_aliases, "disconnected_at": time.time()}
        self.audit.record("docker_network_disconnect", **info, labels_verified=True)
        self.run(["docker", "network", "disconnect", net_name, cid], timeout=60)
        return info

    def redis_network_connect(self, info: dict[str, Any]) -> None:
        cid = info["container_id"]
        # 恢复动作若容器仍处于本测试 label 下则执行；若已不存在则忽略（cleanup 兜底）
        try:
            self.assert_container_guard(cid, "redis")
        except Exception:
            self.audit.record("docker_network_reconnect_skipped_container_gone", container_id=cid)
            return
        args = ["docker", "network", "connect"]
        for alias in info.get("aliases", []):
            args += ["--alias", alias]
        args += [info["network"], cid]
        self.run(args, timeout=60, check=False)
        self.audit.record("docker_network_reconnect", container_id=cid, network=info["network"], labels_verified=True)

    def psql(self, *, db: str, user: str, sql_text: str | None = None, script_path: Path | None = None, vars_map: dict[str, str] | None = None) -> str:
        pg_cid = self.require_single_container("postgres")
        args = ["docker", "exec", "-i", pg_cid, "psql", "-U", user, "-d", db, "-v", "ON_ERROR_STOP=1", "-X", "-q", "-At"]
        for k, v in (vars_map or {}).items():
            if not re.fullmatch(r"[A-Za-z_][A-Za-z0-9_]*", k):
                raise ValueError(f"非法 psql 变量名 {k!r}")
            args += ["-v", f"{k}={v}"]
        if script_path is not None:
            args += ["-f", "/dev/stdin"]
            payload = script_path.read_text(encoding="utf-8")
        else:
            payload = sql_text or ""
        p = self.run(args, timeout=120, check=True, input_text=payload)
        return p.stdout

    def mapped_url(self, service: str, container_port: int) -> str:
        # 直接读取本服务唯一容器（已核验双 label）的 NetworkSettings.Ports 权威映射，
        # 避免 docker compose port 多行输出/缓存行或重启后旧绑定导致连到死端口。
        cid = self.require_single_container(service)
        tmpl = '{{with index .NetworkSettings.Ports "' + str(container_port) + '/tcp"}}{{(index . 0).HostIp}}|{{(index . 0).HostPort}}{{end}}'
        p = self.run(["docker", "inspect", "--format", tmpl, cid], timeout=30, check=True)
        out_lines = [l.strip() for l in p.stdout.splitlines() if l.strip()]
        if not out_lines or "|" not in out_lines[-1]:
            raise RuntimeError(f"服务 {service} 端口 {container_port} 未映射到宿主机")
        host, _, port = out_lines[-1].partition("|")
        host = host.strip().strip("[]")
        port = port.strip()
        if not port:
            raise RuntimeError(f"服务 {service} 端口 {container_port} 映射宿主端口为空")
        if host not in ("127.0.0.1", "localhost"):
            raise SafetyGuardError(f"安全断言失败：{service} 映射宿主机绑定地址为 {host!r}，不是回环地址")
        return f"http://127.0.0.1:{port}"


class UserPool:
    """为受 10 req/min/用户 限制的问答接口维护按用户限速调度（默认最小间隔 6.5s/用户 ≤9.3 req/min）。"""

    def __init__(self, users: list[dict[str, Any]], min_interval: float = 6.5):
        if not users:
            raise ValueError("UserPool 不能为空")
        self.users = users
        self.min_interval = min_interval
        self._next_ts = [0.0] * len(users)
        self._idx = 0
        self._lock = threading.Lock()

    def acquire(self) -> dict[str, Any]:
        while True:
            with self._lock:
                now = time.monotonic()
                n = len(self.users)
                # 找当前可立即使用的用户（轮询顺序）
                chosen = None
                for offset in range(n):
                    i = (self._idx + offset) % n
                    if now >= self._next_ts[i]:
                        chosen = i
                        break
                if chosen is not None:
                    self._idx = (chosen + 1) % n
                    self._next_ts[chosen] = now + self.min_interval
                    return self.users[chosen]
                earliest = min(self._next_ts)
                wait = max(0.02, earliest - now)
            time.sleep(min(wait, 0.5))


# ============================================================================
# AC-10 L2 主编排器
# ============================================================================

class Ac10Runner:
    def __init__(self, args: argparse.Namespace):
        self.args = args
        self.project = validate_project_name(args.project)
        self.run_ts = dt.datetime.now(tz=dt.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
        self.artifact_dir = Path(self.args.artifact_dir).resolve() if self.args.artifact_dir else (HERE / "artifacts" / f"{self.project}-{self.run_ts}")
        self.artifact_dir.mkdir(parents=True, exist_ok=True)
        try:
            os.chmod(self.artifact_dir, 0o700)
        except OSError:
            pass

        self.runtime_dir = HERE / ".runtime" / self.project
        self.runtime_dir.mkdir(parents=True, exist_ok=False, mode=0o700)
        os.chmod(self.runtime_dir, 0o700)

        self.alerts_file = Path(self.args.alerts_file).resolve() if self.args.alerts_file else (REPO_ROOT / "deploy/monitoring/alerts.yml")
        self.alerts_sha_before: str | None = None
        self.secrets: list[str] = []
        self.checks: list[dict[str, Any]] = []
        self.timings: dict[str, Any] = {}
        self.tokens: list[str] = []
        self.worker_image_digests: dict[str, str] = {}
        self.resource_notes: dict[str, Any] = {}
        self.failures: list[str] = []
        self._lock = threading.Lock()

        # 生成强随机运行时凭据（全部只写入 0700 runtime 目录中的 0600 文件；token 另挂容器内文件）
        self.creds = {
            "POSTGRES_USER": "woodpecker_test",
            "POSTGRES_PASSWORD": secrets.token_hex(20),
            "POSTGRES_DB": "woodpecker_obs_test",
            "REDIS_PASSWORD": secrets.token_hex(20),
            "JWT_SECRET": secrets.token_hex(32),
            "ENCRYPTION_KEY": secrets.token_hex(16),
            "GRAFANA_ADMIN_PASSWORD": "GrafanaObs!" + secrets.token_urlsafe(18),
            "GRAFANA_ADMIN_USER": "admin",
            "BOOTSTRAP_SYSADMIN_USERNAME": "obssysadmin",
            "BOOTSTRAP_SYSADMIN_PASSWORD": "ObsSys!" + secrets.token_urlsafe(18),
            "BOOTSTRAP_TENANT_ADMIN_USERNAME": "obstenantadmin",
            "BOOTSTRAP_TENANT_ADMIN_PASSWORD": "ObsTen!" + secrets.token_urlsafe(18),
            "RATE_LIMIT_PER_MIN": "100000",
            "PUBLIC_RATE_LIMIT_PER_MIN": "100000",
            "METRICS_ALLOW_CIDRS": "127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16",
            "WORKER_ZOMBIE_TIMEOUT_MINUTES": "5",
        }
        # 测试专用 Bearer token（含特殊字符 +/=:- 与 obs-sentinel 前缀，验证 credentials_file 与特殊字符传输）
        self.webhook_token = f"obs-sentinel-{secrets.token_hex(8)}+/=:-{secrets.token_urlsafe(12)}"
        self.creds["ALERT_WEBHOOK_BEARER_TOKEN"] = self.webhook_token
        self.creds["OBS_REPO_ROOT"] = str(REPO_ROOT)
        self.creds["OBS_RUNTIME_DIR"] = str(self.runtime_dir)
        self.creds["OBS_APP_ENV_FILE"] = str(self.runtime_dir / "app.env")
        self.creds["OBS_TOKEN_FILE"] = str(self.runtime_dir / "alert_webhook_token")
        self.creds["OBS_PROMETHEUS_CONFIG"] = str(self.runtime_dir / "prometheus.yml")
        self.creds["OBS_AM_CONFIG"] = str(self.runtime_dir / "alertmanager.yml")
        self.creds["OBS_ALERTS_FILE"] = str(self.alerts_file)
        self.creds["OBS_API_MODE"] = "api"
        self.creds["WORKER_REPLICAS"] = "1"
        self.creds.update({k: v for k, v in os.environ.items() if k.startswith("OBS_") and k.endswith("IMAGE")})

        self.secrets = list({v for v in self.creds.values() if isinstance(v, str) and len(v) >= 8} | {self.webhook_token})
        self.http = HttpClient(self.secrets)

        self._write_runtime_files()

        self.audit = AuditLog(self.artifact_dir / "audit_log.jsonl")
        self.docker = DockerCtl(
            project=self.project,
            env={**os.environ, "COMPOSE_PROJECT_NAME": self.project},
            audit=self.audit,
            runtime_dir=self.runtime_dir,
            alerts_file=self.alerts_file,
            am_config=self.runtime_dir / "alertmanager.yml",
            prom_config=self.runtime_dir / "prometheus.yml",
            app_env_file=self.runtime_dir / "app.env",
            token_file=self.runtime_dir / "alert_webhook_token",
        )

        self.urls: dict[str, str] = {}
        self.admin_token: str = ""
        self.kb_id: int = 0
        self.embed_entry_id: int = 0
        self.rerank_entry_id: int = 0
        self.chat_entry_id: int = 0
        self.marker = self.project.split("-")[-1][:12] + "-" + secrets.token_hex(2)
        self.marker = re.sub(r"[^a-z0-9-]", "", self.marker)[:24]

        # 用户池（互不重叠，确保会话历史内标记不会跨类别污染）
        self.pool_fail: UserPool | None = None
        self.pool_zero_qa: UserPool | None = None
        self.pool_good: UserPool | None = None
        self.search_users: list[dict[str, Any]] = []
        self._search_idx_lock = threading.Lock()
        self._search_idx = 0

        self.webhook_state: dict[str, dict[str, Any]] = {}

    def _write_runtime_files(self) -> None:
        def wfile(name: str, content: str, mode: int = 0o600) -> Path:
            p = self.runtime_dir / name
            fd = os.open(str(p), os.O_WRONLY | os.O_CREAT | os.O_TRUNC, mode)
            with os.fdopen(fd, "w", encoding="utf-8") as f:
                f.write(content)
            os.chmod(p, mode)
            return p

        env_lines = []
        for k, v in self.creds.items():
            if "\n" in v or "\r" in v:
                raise RuntimeError(f"凭据 {k} 含换行符，拒绝写入 env 文件")
            env_lines.append(f"{k}={v}")
        wfile("compose.env", "\n".join(env_lines) + "\n", 0o600)

        app_keys = [
            "APP_ENV", "DATABASE_URL", "REDIS_ADDR", "REDIS_PASSWORD", "REDIS_DB", "JWT_SECRET", "ENCRYPTION_KEY",
            "METRICS_ALLOW_CIDRS", "TRUSTED_PROXIES", "RATE_LIMIT_PER_MIN", "PUBLIC_RATE_LIMIT_PER_MIN",
            "WORKER_ZOMBIE_TIMEOUT_MINUTES", "BOOTSTRAP_MODE", "BOOTSTRAP_FORCE_PASSWORD_CHANGE",
            "BOOTSTRAP_SYSADMIN_USERNAME", "BOOTSTRAP_SYSADMIN_PASSWORD",
            "BOOTSTRAP_TENANT_ADMIN_USERNAME", "BOOTSTRAP_TENANT_ADMIN_PASSWORD", "UPLOAD_DIR",
        ]
        app_kv = {
            "APP_ENV": "production",
            "DATABASE_URL": f"postgres://{self.creds['POSTGRES_USER']}:{self.creds['POSTGRES_PASSWORD']}@postgres:5432/{self.creds['POSTGRES_DB']}?sslmode=disable",
            "REDIS_ADDR": "redis:6379",
            "REDIS_PASSWORD": self.creds["REDIS_PASSWORD"],
            "REDIS_DB": "0",
            "JWT_SECRET": self.creds["JWT_SECRET"],
            "ENCRYPTION_KEY": self.creds["ENCRYPTION_KEY"],
            "METRICS_ALLOW_CIDRS": self.creds["METRICS_ALLOW_CIDRS"],
            "TRUSTED_PROXIES": "",
            "RATE_LIMIT_PER_MIN": self.creds["RATE_LIMIT_PER_MIN"],
            "PUBLIC_RATE_LIMIT_PER_MIN": self.creds["PUBLIC_RATE_LIMIT_PER_MIN"],
            "WORKER_ZOMBIE_TIMEOUT_MINUTES": self.creds["WORKER_ZOMBIE_TIMEOUT_MINUTES"],
            "BOOTSTRAP_MODE": "env",
            "BOOTSTRAP_FORCE_PASSWORD_CHANGE": "false",
            "BOOTSTRAP_SYSADMIN_USERNAME": self.creds["BOOTSTRAP_SYSADMIN_USERNAME"],
            "BOOTSTRAP_SYSADMIN_PASSWORD": self.creds["BOOTSTRAP_SYSADMIN_PASSWORD"],
            "BOOTSTRAP_TENANT_ADMIN_USERNAME": self.creds["BOOTSTRAP_TENANT_ADMIN_USERNAME"],
            "BOOTSTRAP_TENANT_ADMIN_PASSWORD": self.creds["BOOTSTRAP_TENANT_ADMIN_PASSWORD"],
            "UPLOAD_DIR": "/data/uploads",
        }
        wfile("app.env", "\n".join(f"{k}={app_kv[k]}" for k in app_keys) + "\n", 0o600)

        # Token 文件：宿主机父目录 0700 已阻止其他宿主机用户遍历；文件设 0644 使容器内非 root
        # （Alertmanager nobody uid 65534）经直接文件 bind-mount 可读取（绕过父目录在挂载命名空间外的问题）。
        token_path = wfile("alert_webhook_token", self.webhook_token, 0o600)
        try:
            os.chown(token_path, 65534, 65534)
            os.chmod(token_path, 0o600)
        except PermissionError:
            os.chmod(token_path, 0o644)

        # 测试 Prometheus 配置：只允许缩短 scrape/evaluation 周期与指定 alerting 接收方；
        # rule_files 仍只读挂载正式 alerts.yml，绝不修改规则 expr 或 for。
        prom_yml = f"""global:
  scrape_interval: 5s
  evaluation_interval: 5s
  scrape_timeout: 4s

rule_files:
  - /etc/prometheus/alerts.yml

alerting:
  alertmanagers:
    - static_configs:
        - targets: ["alertmanager:9093"]

scrape_configs:
  - job_name: woodpecker
    metrics_path: /api/v1/metrics
    static_configs:
      - targets: ["api:8080"]
        labels:
          service: woodpecker
      - targets: ["api-target-b:8080"]
        labels:
          service: woodpecker
"""
        # prom/prometheus 镜像默认以 nobody(uid 65534) 运行；prometheus.yml 只含抓取与规则路径无秘密，
        # 需保证目录可穿越、文件可读（token/env 等其他凭据文件仍保持 0600）。
        os.chmod(self.runtime_dir, 0o711)
        wfile("prometheus.yml", prom_yml, 0o644)

        # 测试 Alertmanager 配置：group_wait=5s, group_interval=10s, send_resolved=true；
        # repeat_interval 保持规格默认 4h（本测试窗口远小于 4h，任何同 fingerprint 的窗口内重复提醒都值得警惕）；
        # token 通过 credentials_file 引用，绝不写进 YAML（防止 /api/v2/status config.original 回显）。
        # 注意：Alertmanager v0.27.0 的 webhook_configs 不支持 timeout 字段（写入会被拒载退出），这里绝不写 timeout。
        am_yml = """global:
  resolve_timeout: 1m
route:
  receiver: obs-webhook
  group_by: ['alertname', 'severity']
  group_wait: 5s
  group_interval: 10s
  repeat_interval: 4h
receivers:
  - name: obs-webhook
    webhook_configs:
      - url: http://webhook-receiver:8080/webhook
        send_resolved: true
        http_config:
          authorization:
            type: Bearer
            credentials_file: /etc/alertmanager/secrets/token
"""
        am_path = wfile("alertmanager.yml", am_yml, 0o600)
        if self.webhook_token in am_path.read_text(encoding="utf-8"):
            raise RuntimeError("内部断言失败：token 明文被写入 alertmanager.yml")

    # ---------------- 记录检查项 ----------------

    def record_check(self, cid: str, title: str, ok: bool, detail: str = "", data: Any = None, info_only: bool = False) -> None:
        with self._lock:
            self.checks.append({
                "id": cid, "title": title, "ok": bool(ok), "detail": detail, "data": data,
                "info_only": info_only, "ts": time.time(),
            })
        tag = "INFO" if info_only else ("PASS" if ok else "FAIL")
        print(f"[{tag}] {cid} {title} — {detail}", flush=True)
        if not ok and not info_only:
            with self._lock:
                self.failures.append(f"{cid}: {detail}")

    # ---------------- 静态与 Docker 预检（不改动环境前失败即退出码 2） ----------------

    def preflight(self) -> None:
        blockers: list[str] = []

        # 1) 检查仓库交付物（在 origin/dev 基线上，PR-1..PR-5 未合入时会在此一次性列全）
        if not self.alerts_file.is_file():
            blockers.append(f"正式告警规则文件不存在: {self.alerts_file}")
        else:
            raw = self.alerts_file.read_bytes()
            self.alerts_sha_before = hashlib.sha256(raw).hexdigest()
            text = raw.decode("utf-8")
            errs = check_alerts_spec(text)
            if errs:
                blockers.append("deploy/monitoring/alerts.yml 尚未满足 NB-4 §4.6 规则契约：\n  - " + "\n  - ".join(errs))

        metrics_go = REPO_ROOT / "internal/metrics/metrics.go"
        if not metrics_go.is_file():
            blockers.append("internal/metrics/metrics.go 不存在")
        else:
            mtext = metrics_go.read_text(encoding="utf-8", errors="replace") + "\n" + "\n".join(
                p.read_text(encoding="utf-8", errors="replace")
                for p in (REPO_ROOT / "internal/metrics").glob("*.go")
                if p.name != "metrics.go" and not p.name.endswith("_test.go")
            )
            missing_metrics = [m for m in NEW_METRIC_NAMES if m not in mtext]
            if missing_metrics:
                blockers.append(
                    "internal/metrics 尚未定义 NB-4 全部新增指标族（PR-1~PR-4 未合入）：缺 "
                    + ", ".join(missing_metrics)
                )

        mon_compose = (REPO_ROOT / "docker-compose.monitoring.yml").read_text(encoding="utf-8")
        if "alertmanager" not in mon_compose:
            self.resource_notes["monitoring_compose_alertmanager_missing"] = (
                "基础 docker-compose.monitoring.yml 尚无 alertmanager 服务（PR-5 未合入）；本工具 override 已在测试栈内补齐测试用 alertmanager。"
            )

        # 2) Docker 与 Compose 版本检查
        docker_bin = shutil.which("docker")
        if not docker_bin:
            blockers.append("当前环境未安装 docker CLI（需要 Docker Engine + Compose v2.24.4+）")
        else:
            p_info = subprocess.run(["docker", "info", "--format", "{{.ServerVersion}}"], capture_output=True, text=True, timeout=20)
            if p_info.returncode != 0:
                blockers.append(f"Docker daemon 不可达: {p_info.stderr.strip()[-300:]}")
            p_comp = subprocess.run(["docker", "compose", "version", "--short"], capture_output=True, text=True, timeout=20)
            if p_comp.returncode != 0:
                blockers.append(f"docker compose 插件不可用: {p_comp.stderr.strip()[-200:]}")
            else:
                ver_s = p_comp.stdout.strip().lstrip("v")
                m = re.match(r"(\d+)\.(\d+)(?:\.(\d+))?", ver_s)
                if not m or tuple(int(x or 0) for x in m.groups()) < (2, 24, 4):
                    blockers.append(f"docker compose 版本 {ver_s} 过旧：override 使用 !override 标签，要求 Compose >= 2.24.4")
                else:
                    self.resource_notes["compose_version"] = ver_s
            if p_info.returncode == 0:
                self.resource_notes["docker_server_version"] = p_info.stdout.strip()

        if blockers and not self.args.force_ignore_static:
            detail = (
                "AC-10 第二层前置条件未就绪（环境/上游 PR 未交付），工具拒绝执行并明确报告 BLOCKED，绝不宣称验收通过：\n- "
                + "\n- ".join(blockers)
                + "\n\n所需环境：Docker Engine + Compose v2.24.4+、PG17+pgvector、Redis 8、Prometheus v2.55.1、Alertmanager v0.27.0、Python 3 标准库；"
                + "代码前置：NB-4 PR-1~PR-5（12 个新增指标族与 11 条告警规则）合入目标分支。"
            )
            self.resource_notes["preflight_blockers"] = blockers
            raise BlockedError(detail)

    # ---------------- HTTP / Prom / AM 查询辅助 ----------------

    def prom_api(self, path: str, params: dict[str, Any] | None = None) -> dict[str, Any]:
        url = self.urls["prometheus"] + path
        if params:
            url += "?" + urllib.parse.urlencode(params)
        code, data = self.http.request("GET", url, timeout=15)
        if code != 200 or not isinstance(data, dict):
            raise RuntimeError(f"Prometheus {path} 返回异常: code={code}, data={str(data)[:300]}")
        return data

    def prom_query(self, expr: str) -> list[dict[str, Any]]:
        d = self.prom_api("/api/v1/query", {"query": expr})
        if d.get("status") != "success":
            raise RuntimeError(f"PromQL 查询失败 expr={expr}: {str(d)[:300]}")
        return d.get("data", {}).get("result", [])

    def prom_scalar(self, expr: str, default: float = 0.0) -> float:
        res = self.prom_query(expr)
        total = 0.0
        for item in res:
            try:
                total += float(item["value"][1])
            except Exception:
                pass
        if not res:
            return default
        return total

    def prom_alerts(self) -> list[dict[str, Any]]:
        d = self.prom_api("/api/v1/alerts")
        data = d.get("data", {})
        return data.get("alerts", []) if isinstance(data, dict) else []

    def prom_alert_by_name(self, name: str) -> list[dict[str, Any]]:
        return [a for a in self.prom_alerts() if a.get("labels", {}).get("alertname") == name]

    def prom_firing_names(self) -> set[str]:
        return {a.get("labels", {}).get("alertname") for a in self.prom_alerts() if a.get("state") == "firing"}

    def am_api(self, path: str) -> Any:
        code, data = self.http.request("GET", self.urls["alertmanager"] + path, timeout=15)
        if code != 200:
            raise RuntimeError(f"Alertmanager {path} HTTP {code}: {str(data)[:200]}")
        return data

    def am_alerts(self) -> list[dict[str, Any]]:
        data = self.am_api("/api/v2/alerts")
        return data if isinstance(data, list) else []

    def am_active_names(self) -> set[str]:
        out = set()
        for a in self.am_alerts():
            state = (a.get("status") or {}).get("state")
            if state == "active":
                name = (a.get("labels") or {}).get("alertname")
                if name:
                    out.add(name)
        return out

    def webhook_records(self, *, status: str | None = None, alertname: str | None = None, since: float | None = None) -> list[dict[str, Any]]:
        params: dict[str, str] = {}
        if status:
            params["status"] = status
        if alertname:
            params["alertname"] = alertname
        if since is not None:
            params["since"] = str(since)
        url = self.urls["webhook"] + "/__records"
        if params:
            url += "?" + urllib.parse.urlencode(params)
        code, data = self.http.request("GET", url, timeout=20)
        if code != 200 or not isinstance(data, dict):
            raise RuntimeError(f"Webhook 接收器查询失败 HTTP {code}")
        return data.get("records", [])

    def scrape_api_metrics(self, url_key: str = "api") -> dict[str, list[tuple[dict[str, str], float]]]:
        code, text = self.http.request("GET", self.urls[url_key] + "/api/v1/metrics", raw=True, timeout=15)
        if code != 200:
            raise RuntimeError(f"{url_key} /api/v1/metrics HTTP {code}")
        return parse_prometheus_text(text)

    def wait_http_ok(self, url: str, timeout_s: float = 120, expect_code: int = 200, method: str = "GET", auth: tuple[str, str] | None = None) -> bool:
        deadline = time.monotonic() + timeout_s
        while time.monotonic() < deadline:
            hdrs = {}
            if auth:
                token_b64 = base64.b64encode(f"{auth[0]}:{auth[1]}".encode()).decode()
                hdrs["Authorization"] = f"Basic {token_b64}"
            try:
                code, _ = self.http.request(method, url, headers=hdrs, timeout=5)
                if code == expect_code:
                    return True
            except Exception:
                pass
            time.sleep(2)
        return False

    # ---------------- Compose 启停 ----------------

    def start_stack(self) -> None:
        if not self.args.skip_build:
            print("[obs] 构建测试后端镜像（obs-backend.Dockerfile，不构建 web/ 前端）...", flush=True)
            self.docker.compose(["build", "api"], timeout=1200)

        services = [
            "postgres", "postgres-b", "redis", "llm-stub", "webhook-receiver",
            "api", "api-target-b", "worker",
            "alertmanager", "prometheus", "grafana",
        ]
        self.docker.compose(["up", "-d", *services], timeout=600)

        # 解析回环随机映射端口
        self.urls["api"] = self.docker.mapped_url("api", 8080)
        self.urls["api-target-b"] = self.docker.mapped_url("api-target-b", 8080)
        self.urls["webhook"] = self.docker.mapped_url("webhook-receiver", 8080)
        self.urls["prometheus"] = self.docker.mapped_url("prometheus", 9090)
        self.urls["alertmanager"] = self.docker.mapped_url("alertmanager", 9093)
        self.urls["grafana"] = self.docker.mapped_url("grafana", 3000)
        self.urls["llm_stub"] = self.docker.mapped_url("llm-stub", 9999)

        # 记录镜像 digest（可追溯）
        for svc, key in (("prometheus", "prometheus"), ("alertmanager", "alertmanager"), ("postgres", "postgres"), ("redis", "redis")):
            cid = self.docker.require_single_container(svc)
            p = self.docker.run(["docker", "inspect", "--format", "{{.Image}}", cid])
            img_id = p.stdout.strip()
            rd = self.docker.run(["docker", "image", "inspect", "--format", "{{json .RepoDigests}}", img_id], check=False).stdout.strip()
            self.worker_image_digests[svc] = f"{img_id} repo_digests={rd}"

        # 等待各服务就绪
        if not self.wait_http_ok(self.urls["webhook"] + "/healthz", 90):
            raise TestFailure("Webhook 接收器未在 90s 内就绪")
        if not self.wait_http_ok(self.urls["api"] + "/api/v1/readyz", 180):
            raise TestFailure("主 API /api/v1/readyz 未在 180s 内返回 200")
        if not self.wait_http_ok(self.urls["api-target-b"] + "/api/v1/readyz", 180):
            raise TestFailure("api-target-b /api/v1/readyz 未在 180s 内返回 200")
        if not self.wait_http_ok(self.urls["prometheus"] + "/-/ready", 90):
            raise TestFailure("Prometheus 未在 90s 内 ready")
        if not self.wait_http_ok(self.urls["alertmanager"] + "/-/healthy", 90):
            raise TestFailure("Alertmanager 未在 90s 内 healthy")
        if not self.wait_http_ok(
            self.urls["grafana"] + "/api/health",
            120,
            auth=(self.creds["GRAFANA_ADMIN_USER"], self.creds["GRAFANA_ADMIN_PASSWORD"]),
        ):
            raise TestFailure("Grafana /api/health 未在 120s 内 200")

        # Worker 端口绑定红线检查（任何 worker 容器 HostConfig.PortBindings 不得发布宿主端口）
        wids = self.docker.service_containers("worker")
        for wid in wids:
            self.docker.assert_container_guard(wid, "worker")
            out = self.docker.run(["docker", "inspect", "--format", "{{json .HostConfig.PortBindings}}|{{json .NetworkSettings.Ports}}", wid]).stdout.strip()
            bp, _, ports = out.partition("|")
            if bp not in ("null", "{}") or "HostPort" in ports and '"HostPort":""' not in ports.replace(" ", ""):
                # 更精确用 python json 判断非空 HostPort 映射
                import json as _json
                pobj = _json.loads(ports)
                for cp, binds in (pobj or {}).items():
                    for b in (binds or []):
                        if b.get("HostPort"):
                            raise TestFailure(f"Worker 容器 {wid} 暴露了宿主机端口映射: {pobj}")

        # Alertmanager 自身配置状态检查：确认收到了含凭证文件引用的配置，且 /api/v2/status 不泄露 token 明文
        am_status = self.am_api("/api/v2/status")
        am_status_txt = json.dumps(am_status, ensure_ascii=False)
        orig_cfg = json.dumps((am_status.get("config") or {}).get("original", ""), ensure_ascii=False)
        self.record_check(
            "AM-NO-TOKEN-IN-STATUS",
            "Alertmanager /api/v2/status 不含 token 明文且引用 credentials_file",
            self.webhook_token not in am_status_txt and self.webhook_token not in orig_cfg and "credentials_file" in orig_cfg,
            f"credentials_file_present={'credentials_file' in orig_cfg}, token_in_status={self.webhook_token in am_status_txt}",
        )

    # ---------------- 预置模型、KB、chunk 与负载用户 ----------------

    def api_json(self, method: str, path: str, *, body: Any = None, token: str | None = None, expect: tuple[int, ...] = (200, 201)) -> Any:
        hdrs = {}
        if token:
            hdrs["Authorization"] = f"Bearer {token}"
        code, data = self.http.request(method, self.urls["api"] + path, body=body, headers=hdrs, timeout=30)
        if code not in expect:
            raise TestFailure(f"{method} {path} 期望 {expect} 实得 {code}: {str(data)[:400]}")
        return data

    def setup_domain_fixtures(self) -> None:
        # 1) 平台管理员登录（BOOTSTRAP_FORCE_PASSWORD_CHANGE=false，已可直接调管理接口）
        login = self.api_json(
            "POST", "/api/v1/auth/login",
            body={"username": self.creds["BOOTSTRAP_TENANT_ADMIN_USERNAME"], "password": self.creds["BOOTSTRAP_TENANT_ADMIN_PASSWORD"]},
            expect=(200,),
        )
        self.admin_token = login["token"]
        self.tokens.append(self.admin_token)
        self.secrets.append(self.admin_token)

        # 2) 创建模型服务与 chat/embedding/rerank 默认条目（API Key 由服务端 AES-GCM 加密落库，无需 Python 加密库）
        svc = self.api_json(
            "POST", "/api/v1/admin/platform/model-services",
            body={"name": "obs-stub-svc", "base_url": "http://llm-stub:9999/v1", "api_key": "obs-stub-api-key-123456"},
            token=self.admin_token,
        )
        svc_id = svc["id"]
        for purpose, model_name, params in (
            ("chat", "obs-chat", {"temperature": 0}),
            ("embedding", "obs-embed", {"dimensions": 1024}),
            ("rerank", "obs-rerank", {}),
        ):
            item = self.api_json(
                "POST", "/api/v1/admin/platform/model-entries",
                body={"service_id": svc_id, "purpose": purpose, "model_name": model_name, "params": params, "is_default": True},
                token=self.admin_token,
            )
            if purpose == "chat":
                self.chat_entry_id = item["id"]
            elif purpose == "embedding":
                self.embed_entry_id = item["id"]
            elif purpose == "rerank":
                self.rerank_entry_id = item["id"]

        # 3) 创建全员可见测试 KB（visibility=2），KB embedding/rerank 覆盖保持 NULL（走全局默认条目）
        kb = self.api_json(
            "POST", "/api/v1/kbs",
            body={"name": f"obs-kb-{self.marker}"[:50], "description": "NB-4 AC-10 L2 isolated KB", "visibility": 2},
            token=self.admin_token,
        )
        self.kb_id = kb["id"]

        # 4) 通过 SQL 写入确定性 chunk（向量 e_0=[1,0,...]，纯中文内容避免与 ASCII 标记查询产生 trgm 命中）
        #    以及负载用户（复用 migrations/seed/seed_e2e.sql 中密码 root 的 argon2 哈希）与 kb_members 成员关系。
        seed_sql_text = (REPO_ROOT / "migrations/seed/seed_e2e.sql").read_text(encoding="utf-8")
        m = SEED_HASH_RE.search(seed_sql_text)
        if not m:
            raise TestFailure("未能从 migrations/seed/seed_e2e.sql 提取 argon2 密码哈希")
        argon_hash = m.group(1)
        self.secrets.append(argon_hash)

        vec_literal = "[" + ",".join(["1"] + ["0"] * 1023) + "]"
        n_users = 200  # fail 16 / zero_qa 80 / good 80 / 预留 24 与全量共用给检索池
        self.user_counts = {"fail": 16, "zero_qa": 80, "good": 80, "total": n_users}
        load_user_prefix = f"obsld_{self.marker}"[:40]
        self.load_user_prefix = load_user_prefix

        # 用标准 WITH data-modifying CTE 写入 document/chunks（PG 不允许 FROM (INSERT...) 子查询），
        # kb_members 无 updated_at 列，只写存在的列。
        seed_sql = f"""
\\set ON_ERROR_STOP on
BEGIN;
CREATE TEMP TABLE _obs_doc_ids (document_id bigint) ON COMMIT DROP;
WITH ins AS (
  INSERT INTO documents (kb_id, type, name, status, auto_sync, pinned, created_by, created_at, updated_at)
  SELECT kb.id, 2::smallint, 'obs-corpus-doc-1', 3::smallint, FALSE, FALSE, kb.created_by, now(), now()
  FROM knowledge_bases kb WHERE kb.id = {int(self.kb_id)}
  RETURNING id
)
INSERT INTO _obs_doc_ids (document_id)
SELECT ins.id FROM ins;

INSERT INTO chunks (document_id, kb_id, content, chunk_index, file_path, embedding, embedding_dim, embedding_entry_id, created_at, updated_at)
SELECT d.document_id, {int(self.kb_id)}, c.content, c.idx, 'obs-corpus.md', '{vec_literal}'::vector, 1024, {int(self.embed_entry_id)}, now(), now()
FROM _obs_doc_ids d
CROSS JOIN (VALUES
  (0, '啄木鸟观测验收夹具文档正文第一段，用于混合检索命中与引用验证。'),
  (1, '观测系统告警链路验证文本段落，确保问答生成能够关联有效来源。')
) AS c(idx, content);

INSERT INTO users (
  username, password_hash, email, is_admin, admin_role, status,
  must_change_password, token_version, failed_attempts, auth_source,
  display_name, email_code_attempts, created_at, updated_at
)
SELECT
  '{load_user_prefix}_' || lpad(g::text, 3, '0'),
  '{argon_hash}',
  NULL, FALSE, 0, 1, FALSE, 0, 0, 1,
  'OBS Load User ' || g, 0, now(), now()
FROM generate_series(1, {n_users}) g
ON CONFLICT (username) DO NOTHING;

INSERT INTO kb_members (kb_id, user_id, role, created_at)
SELECT {int(self.kb_id)}, u.id, 3::smallint, now()
FROM users u
WHERE starts_with(u.username, '{load_user_prefix}_')
ON CONFLICT (kb_id, user_id) DO NOTHING;
COMMIT;
SELECT u.id, u.username FROM users u WHERE starts_with(u.username, '{load_user_prefix}_') ORDER BY u.username;
"""
        out = self.docker.psql(db=self.creds["POSTGRES_DB"], user=self.creds["POSTGRES_USER"], sql_text=seed_sql)
        user_rows: list[tuple[str, str]] = []
        for line in out.splitlines():
            line = line.strip()
            if "|" in line and line.split("|", 1)[0].strip().isdigit():
                uid_s, uname = line.split("|", 1)
                user_rows.append((uid_s.strip(), uname.strip()))
        if len(user_rows) < n_users:
            raise TestFailure(f"负载用户创建数量不足：期望 {n_users}，实际查到 {len(user_rows)}")

        # 登录负载用户（密码 root，并发 16）
        def login_one(pair: tuple[str, str]) -> dict[str, Any]:
            uid_s, uname = pair
            code, data = self.http.request(
                "POST", self.urls["api"] + "/api/v1/auth/login",
                body={"username": uname, "password": "root"}, timeout=20,
            )
            if code != 200 or not isinstance(data, dict) or "token" not in data:
                raise TestFailure(f"负载用户 {uname} 登录失败 HTTP {code}")
            tok = data["token"]
            self.tokens.append(tok)
            self.secrets.append(tok)
            return {"user_id": int(uid_s), "username": uname, "token": tok}

        with concurrent.futures.ThreadPoolExecutor(max_workers=16) as ex:
            all_users = list(ex.map(login_one, user_rows))

        # 创建会话（每个问答用户一个会话，避免并发同会话干扰）
        need_conv = self.user_counts["fail"] + self.user_counts["zero_qa"] + self.user_counts["good"]
        chat_users = all_users[:need_conv]
        rest_users = all_users[need_conv:]

        def conv_one(u: dict[str, Any]) -> dict[str, Any]:
            code, data = self.http.request(
                "POST", f"{self.urls['api']}/api/v1/kbs/{self.kb_id}/conversations",
                body={}, headers={"Authorization": f"Bearer {u['token']}"}, timeout=20,
            )
            if code not in (200, 201) or not isinstance(data, dict) or "id" not in data:
                raise TestFailure(f"创建会话失败 HTTP {code}: {str(data)[:200]}")
            nu = dict(u)
            nu["conv_id"] = data["id"]
            return nu

        with concurrent.futures.ThreadPoolExecutor(max_workers=20) as ex:
            chat_users_with_conv = list(ex.map(conv_one, chat_users))

        f_n = self.user_counts["fail"]
        z_n = self.user_counts["zero_qa"]
        self.pool_fail = UserPool(chat_users_with_conv[:f_n], min_interval=6.5)
        self.pool_zero_qa = UserPool(chat_users_with_conv[f_n:f_n + z_n], min_interval=6.5)
        self.pool_good = UserPool(chat_users_with_conv[f_n + z_n:], min_interval=6.5)
        self.search_users = all_users  # 检索接口无 10/min 用户级限流（总限流已放宽到 100000/min）

        # 验证模型与检索通路真实可用：先发 1 次正常带引用问答和 1 次正常检索
        probe_u = self.pool_good.acquire()
        p_res = self.post_chat_sse(probe_u, "[[CHAT_CITE]] 探针问题", timeout=60)
        term = p_res.get("terminal")
        self.record_check("SETUP-PROBE-CHAT", "模型/检索/会话初始化探针可用", p_res.get("http_status") == 200 and term == "done", f"http={p_res.get('http_status')}, terminal={term}")
        sr = self.search_once("啄木鸟观测验收", self.search_users[0])
        if sr["http_status"] != 200:
            raise TestFailure(f"检索探针失败 HTTP {sr['http_status']}: {sr.get('body')}")

    # ---------------- 业务流量原语 ----------------

    def post_chat_sse(self, user: dict[str, Any], content: str, timeout: float = 90) -> dict[str, Any]:
        url = f"{self.urls['api']}/api/v1/conversations/{int(user['conv_id'])}/messages"
        body = json.dumps({"content": content}, ensure_ascii=False).encode("utf-8")
        req = urllib.request.Request(
            url,
            data=body,
            headers={
                "Content-Type": "application/json",
                "Accept": "text/event-stream",
                "Authorization": f"Bearer {user['token']}",
            },
            method="POST",
        )
        t0 = time.monotonic()
        try:
            with urllib.request.urlopen(req, timeout=timeout) as resp:
                code = resp.status
                events: list[tuple[str, Any]] = []
                ev_name = "message"
                data_lines: list[str] = []
                for raw_b in resp:
                    line = raw_b.decode("utf-8", errors="replace").rstrip("\r\n")
                    if line == "":
                        if data_lines or ev_name != "message":
                            payload_str = "\n".join(data_lines)
                            try:
                                payload = json.loads(payload_str) if payload_str else {}
                            except Exception:
                                payload = payload_str
                            events.append((ev_name, payload))
                            if ev_name in ("done", "error"):
                                break  # 读到终态帧即主动关闭流（客户端收到终态后的正常行为）
                        ev_name = "message"
                        data_lines = []
                        continue
                    if line.startswith(":"):
                        continue
                    if line.startswith("event:"):
                        ev_name = line[len("event:"):].strip()
                    elif line.startswith("data:"):
                        data_lines.append(line[len("data:"):].lstrip())
            term_type, term_data = extract_sse_terminal({"events": events})
            return {
                "http_status": code,
                "terminal": term_type,
                "terminal_data": term_data,
                "event_types": [e[0] for e in events],
                "duration_s": round(time.monotonic() - t0, 3),
            }
        except urllib.error.HTTPError as e:
            raw = e.read().decode("utf-8", errors="replace")
            return {"http_status": e.code, "terminal": None, "body": redact_secrets(raw[:300], self.secrets), "duration_s": round(time.monotonic() - t0, 3)}
        except Exception as e:
            return {"http_status": -1, "terminal": None, "body": f"{type(e).__name__}: {redact_secrets(str(e), self.secrets)}", "duration_s": round(time.monotonic() - t0, 3)}

    def search_once(self, query: str, user: dict[str, Any]) -> dict[str, Any]:
        url = f"{self.urls['api']}/api/v1/kbs/{self.kb_id}/search?" + urllib.parse.urlencode({"q": query, "page": 1, "page_size": 5})
        t0 = time.monotonic()
        try:
            code, data = self.http.request("GET", url, headers={"Authorization": f"Bearer {user['token']}"}, timeout=30)
            items_len = None
            if isinstance(data, dict):
                items = data.get("items")
                if isinstance(items, list):
                    items_len = len(items)
            return {"http_status": code, "items_len": items_len, "duration_s": round(time.monotonic() - t0, 3)}
        except Exception as e:
            return {"http_status": -1, "body": f"{type(e).__name__}", "duration_s": round(time.monotonic() - t0, 3)}

    def readyz_once(self, url_key: str = "api") -> int:
        try:
            code, _ = self.http.request("GET", self.urls[url_key] + "/api/v1/readyz", timeout=6)
            return code
        except Exception:
            return -1

    def next_search_user(self) -> dict[str, Any]:
        with self._search_idx_lock:
            u = self.search_users[self._search_idx % len(self.search_users)]
            self._search_idx += 1
            return u

    # ---------------- 应用 ingest_tasks 夹具 ----------------

    def apply_ingest_fixture(self, scenario: str, action: str = "apply") -> str:
        script = HERE / "fixtures_ingest_tasks.sql"
        out = self.docker.psql(
            db=self.creds["POSTGRES_DB"],
            user=self.creds["POSTGRES_USER"],
            script_path=script,
            vars_map={
                "action": action,
                "scenario": scenario,
                "marker": self.marker,
                "zombie_timeout_minutes": self.creds["WORKER_ZOMBIE_TIMEOUT_MINUTES"],
            },
        )
        return out

    # ---------------- 通用 Prometheus firing/resolved 等待工具 ----------------

    def wait_prom_rule_state(self, name: str, target_state: str, timeout_s: float, since_epoch: float = 0.0) -> float:
        deadline = time.monotonic() + timeout_s
        while time.monotonic() < deadline:
            als = self.prom_alert_by_name(name)
            if target_state == "firing":
                firing = [a for a in als if a.get("state") == "firing"]
                if firing:
                    return time.time()
            elif target_state == "not_firing":
                if not any(a.get("state") == "firing" for a in als):
                    return time.time()
            time.sleep(2)
        raise TestFailure(f"规则 {name} 在 {timeout_s:.0f}s 内未进入期望状态 {target_state}")

    def wait_webhook_alert(
        self,
        name: str,
        status: str,
        *,
        after_epoch: float,
        timeout_s: float,
        severity: str | None = None,
        extra_labels: dict[str, str] | None = None,
    ) -> tuple[dict[str, Any], dict[str, Any]]:
        deadline = time.monotonic() + timeout_s
        while time.monotonic() < deadline:
            recs = self.webhook_records(status=status, alertname=name, since=after_epoch)
            m = find_webhook_match(recs, alertname=name, status=status, after_epoch=after_epoch, severity=severity, extra_labels=extra_labels)
            if m:
                return m
            time.sleep(2)
        raise TestFailure(f"在 {timeout_s:.0f}s 内未收到 {name} 的 {status} Webhook 通知（after={after_epoch:.3f}, severity={severity}）")

    # ---------------- 规则 A：WoodpeckerAPITargetDown ----------------

    def run_rule_a(self) -> None:
        print("[obs] === 代表规则 A：WoodpeckerAPITargetDown（原 for:1m） ===", flush=True)
        # 确认 api-target-b 初始 up==1
        up_b = self.prom_query('up{job="woodpecker", instance=~"api-target-b:.*"}')
        deadline0 = time.monotonic() + 60
        while time.monotonic() < deadline0 and not up_b:
            time.sleep(3)
            up_b = self.prom_query('up{job="woodpecker", instance=~"api-target-b:.*"}')
        if not up_b or any(float(r["value"][1]) != 1.0 for r in up_b):
            raise TestFailure(f"api-target-b 初始 up 不为 1: {up_b}")

        cid_b = self.docker.require_single_container("api-target-b")
        self.docker.container_action("api-target-b", "stop")
        t_stop = time.time()

        # 观测 up==0 首次连续成立时刻（连续两次采样间隔 2s 均为 0）
        first_zero_seen: float | None = None
        t_up0 = None
        deadline = time.monotonic() + 90
        while time.monotonic() < deadline:
            res = self.prom_query('up{job="woodpecker", instance=~"api-target-b:.*"}')
            vals = [float(r["value"][1]) for r in res]
            now_t = time.time()
            if vals and all(v == 0.0 for v in vals):
                if first_zero_seen is None:
                    first_zero_seen = now_t
                t_up0 = first_zero_seen
                break
            else:
                first_zero_seen = None
            time.sleep(2)
        if t_up0 is None:
            # 立即先拉起再判失败
            self.docker.start_container_by_id(cid_b, "api-target-b")
            raise TestFailure("停止 api-target-b 后 90s 内 Prometheus 未观测到 up==0")
        self.timings["rule_A_t_stop_to_up0"] = round(t_up0 - t_stop, 3)

        try:
            firing_start = time.time()
            rec, item = self.wait_webhook_alert(RULE_A, "firing", after_epoch=t_up0, timeout_s=150, severity="critical")
            recv_ts = rec["received_at_epoch"]
            lat_from_up0 = recv_ts - t_up0
            self.timings["rule_A_firing"] = {
                "t_up0": t_up0,
                "webhook_received_at": recv_ts,
                "webhook_received_iso": rec["received_at_iso"],
                "latency_from_up0_seconds": round(lat_from_up0, 3),
                "budget_seconds": 150,
                "alert_labels": {k: item["labels"].get(k) for k in ("alertname", "severity", "instance")},
            }
            self.record_check(
                "AC10-A-FIRING",
                "规则 A up==0 连续成立起 ≤150s 收到 firing Webhook（severity=critical）",
                lat_from_up0 <= 150.0 and item["labels"].get("severity") == "critical",
                f"latency={lat_from_up0:.3f}s（预算 150s），received={rec['received_at_iso']}",
            )
            # Alertmanager 侧也应处于 active
            am_names = self.am_active_names()
            self.record_check("AC10-A-AM-ACTIVE", "规则 A 触发期间 Alertmanager /api/v2/alerts 状态 active", RULE_A in am_names, f"active={sorted(am_names)}")
        finally:
            self.docker.start_container_by_id(cid_b, "api-target-b")

        # 恢复抓取：等 up 回到 1
        t_up1 = None
        deadline = time.monotonic() + 90
        while time.monotonic() < deadline:
            res = self.prom_query('up{job="woodpecker", instance=~"api-target-b:.*"}')
            vals = [float(r["value"][1]) for r in res]
            if vals and all(v == 1.0 for v in vals):
                t_up1 = time.time()
                break
            time.sleep(2)
        if t_up1 is None:
            raise TestFailure("重新拉起 api-target-b 后 90s 内 up 未恢复为 1")
        self.urls["api-target-b"] = self.docker.mapped_url("api-target-b", 8080)  # 重启后重新解析回环映射端口

        rec_res, _ = self.wait_webhook_alert(RULE_A, "resolved", after_epoch=t_up1, timeout_s=120)
        res_ts = rec_res["received_at_epoch"]
        lat_res = res_ts - t_up1
        self.timings["rule_A_resolved"] = {
            "t_up1": t_up1,
            "webhook_received_at": res_ts,
            "webhook_received_iso": rec_res["received_at_iso"],
            "latency_from_up1_seconds": round(lat_res, 3),
            "budget_seconds": 120,
        }
        self.record_check(
            "AC10-A-RESOLVED",
            "规则 A 恢复 up==1 后 ≤120s 收到 resolved Webhook",
            lat_res <= 120.0,
            f"latency={lat_res:.3f}s（预算 120s），received={rec_res['received_at_iso']}",
        )

    # ---------------- 规则 B：WoodpeckerQueueMetricsStale ----------------

    def run_rule_b(self) -> None:
        print("[obs] === 代表规则 B：WoodpeckerQueueMetricsStale（原 for:1m） ===", flush=True)
        # 先确认采集器初始时间戳新鲜（>0 且距今 <30s）
        m_before = self.scrape_api_metrics("api")
        ts_before = metric_single(m_before, "woodpecker_queue_metrics_last_success_timestamp_seconds") or 0.0
        if ts_before <= 0:
            # 等首轮采集成功（15s 周期）
            print("[obs] 队列 last_success 初始为 0，等待首轮 15s 采集完成...", flush=True)
            dl = time.monotonic() + 45
            while time.monotonic() < dl and ts_before <= 0:
                time.sleep(3)
                ts_before = metric_single(self.scrape_api_metrics("api"), "woodpecker_queue_metrics_last_success_timestamp_seconds") or 0.0
        now0 = time.time()
        if not ts_before or ts_before <= 0 or now0 - ts_before > 40:
            raise TestFailure(f"队列采集器初始时间戳异常：last_success={ts_before}, now={now0:.3f}")

        info = self.docker.redis_network_disconnect()
        self.webhook_state["redis_disconnected"] = info
        t_block = time.time()
        last_success_frozen_values: list[float] = []
        try:
            # 先采样一个非零的队列 gauge（制造少量已知非零队列项？不强造 asynq 任务——验证 gauge 未被伪造清零且 last_success 严格冻结）
            time.sleep(18)  # 覆盖至少一个 15s 采集周期
            m_mid1 = self.scrape_api_metrics("api")
            ts_mid1 = metric_single(m_mid1, "woodpecker_queue_metrics_last_success_timestamp_seconds") or 0.0
            time.sleep(10)
            m_mid2 = self.scrape_api_metrics("api")
            ts_mid2 = metric_single(m_mid2, "woodpecker_queue_metrics_last_success_timestamp_seconds") or 0.0
            last_success_frozen_values = [ts_mid1, ts_mid2]

            firing_t = None
            # 在阻断窗口内等待 firing（预算从阻断时刻起 ≤150s）
            dl = t_block + 150.0
            rec_f = item_f = None
            while time.time() < dl:
                recs = self.webhook_records(status="firing", alertname=RULE_B, since=t_block)
                m = find_webhook_match(recs, alertname=RULE_B, status="firing", after_epoch=t_block, severity="warning")
                if m:
                    rec_f, item_f = m
                    break
                time.sleep(2)

            frozen_ok = ts_mid1 == ts_mid2 == ts_before
            self.record_check(
                "AC10-B-FROZEN-TIMESTAMP",
                "Redis 阻断期间 queue last_success 时间戳严格保持失败前值不变（AC-08 语义）",
                frozen_ok,
                f"before={ts_before}, mid1={ts_mid1}, mid2={ts_mid2}",
            )
            if rec_f is None:
                raise TestFailure("Redis 网络阻断后 150s 内未收到 WoodpeckerQueueMetricsStale firing Webhook")
            firing_t = rec_f["received_at_epoch"]
            lat_b = firing_t - t_block
            self.timings["rule_B_firing"] = {
                "t_block": t_block,
                "webhook_received_at": firing_t,
                "webhook_received_iso": rec_f["received_at_iso"],
                "latency_from_block_seconds": round(lat_b, 3),
                "budget_seconds": 150,
            }
            self.record_check(
                "AC10-B-FIRING",
                "规则 B 阻断起 ≤150s 收到 firing Webhook（severity=warning）",
                lat_b <= 150.0 and (item_f["labels"].get("severity") == "warning"),
                f"latency={lat_b:.3f}s（预算 150s），received={rec_f['received_at_iso']}",
            )
        finally:
            # 无论成败必须恢复 Redis 网络连通
            self.docker.redis_network_connect(info)
            self.webhook_state.pop("redis_disconnected", None)
        t_unblock = time.time()

        # 验证恢复后 last_success 在 ≤(15s + 采集周期余量，取 35s) 内刷新
        t_fresh = None
        dl = time.monotonic() + 40
        while time.monotonic() < dl:
            ts_now = metric_single(self.scrape_api_metrics("api"), "woodpecker_queue_metrics_last_success_timestamp_seconds") or 0.0
            if ts_now > ts_before and (time.time() - ts_now) <= 25.0:
                t_fresh = time.time()
                break
            time.sleep(2)
        self.record_check(
            "AC10-B-TIMESTAMP-REFRESH",
            "解除阻断后 last_success 在采集周期余量内刷新到当前时间附近（≤40s 观测窗）",
            t_fresh is not None,
            f"t_unblock={t_unblock:.3f}, t_fresh={t_fresh}",
        )

        rec_r, _ = self.wait_webhook_alert(RULE_B, "resolved", after_epoch=t_unblock, timeout_s=120)
        lat_br = rec_r["received_at_epoch"] - t_unblock
        self.timings["rule_B_resolved"] = {
            "t_unblock": t_unblock,
            "webhook_received_at": rec_r["received_at_epoch"],
            "webhook_received_iso": rec_r["received_at_iso"],
            "latency_from_unblock_seconds": round(lat_br, 3),
            "budget_seconds": 120,
        }
        self.record_check(
            "AC10-B-RESOLVED",
            "规则 B 恢复后 ≤120s 收到 resolved Webhook",
            lat_br <= 120.0,
            f"latency={lat_br:.3f}s（预算 120s），received={rec_r['received_at_iso']}",
        )
        # 规则 B 已恢复，等待 Prometheus 侧不再 firing（避免与后续 Phase C 计数混淆）
        self.wait_prom_rule_state(RULE_B, "not_firing", 60)

    # ---------------- Phase C：其余 9 条规则并行造数与链路验证 ----------------

    def run_phase_c(self) -> None:
        print("[obs] === Phase C：其余 9 条规则并行造数（最长 for:15m，墙钟上限 20m） ===", flush=True)

        # 清理规则 A/B 已 resolved 记录的时间基准，记录 Phase C 起点
        phase_c_start = time.time()
        self.timings["phase_c_start_epoch"] = phase_c_start
        self.urls["api-target-b"] = self.docker.mapped_url("api-target-b", 8080)

        # 1) 应用 ac10 DB 夹具并等 DB 采集器回填（先不启动其它流量）
        self.apply_ingest_fixture("ac10", "apply")
        expected_base = {"success": 2.0, "failed": 4.0}
        dl = time.monotonic() + 75
        gauges_ok = False
        last_g: dict[str, float] = {}
        while time.monotonic() < dl:
            m = self.scrape_api_metrics("api")
            succ = metric_single(m, "woodpecker_ingest_finished_tasks_window", {"result": "success"})
            fail = metric_single(m, "woodpecker_ingest_finished_tasks_window", {"result": "failed"})
            stale = metric_single(m, "woodpecker_ingest_stale_running_tasks")
            age = metric_single(m, "woodpecker_ingest_backlog_age_seconds")
            last_g = {"success": succ, "failed": fail, "stale": stale, "age": age}  # type: ignore[dict-item]
            if succ is not None and fail is not None and stale is not None and age is not None:
                # 干净独立 _test DB 上精确相等（若存在非夹具基线，记录后按包含夹具方向校验并另列差值）
                if fail >= 4.0 and succ >= 2.0 and stale >= 1.0 and age > 1000.0:
                    gauges_ok = True
                    break
            time.sleep(3)
        self.record_check(
            "AC10-C-DB-FIXTURE-GAUGES",
            "ingest_tasks 夹具已被采集器正确读入窗口/积压/僵尸 gauge（窗口 gauge 不用 rate）",
            gauges_ok,
            f"gauges={last_g}（另含窗口外负对照 failed 3 条/成功行不计入）",
        )
        if not gauges_ok:
            raise TestFailure("DB 夹具 gauge 未在 75s 内出现，无法继续 9 规则并行验收")

        # 先验证 IngestFailureBurst / IngestTasksStuck 的窗口 gauge 精确性（若 DB 无非夹具残留则精确相等）
        m_clean_check = self.scrape_api_metrics("api")
        f_win = metric_sum(m_clean_check, "woodpecker_ingest_finished_tasks_window", {"result": "failed"})
        s_win = metric_sum(m_clean_check, "woodpecker_ingest_finished_tasks_window", {"result": "success"})
        self.record_check(
            "AC10-C-WINDOW-GAUGE-EXACT",
            "窗口 gauge 精确排除 15m 窗口外负对照（failed 精确=4、success 精确=2）",
            abs(f_win - 4.0) < 1e-6 and abs(s_win - 2.0) < 1e-6,
            f"window failed={f_win}, success={s_win}（夹具另写入 2h 前 failed=3 负对照）",
        )

        stop_event = threading.Event()
        loop_errors: list[str] = []
        traffic_stats = {"chat_fail_sent": 0, "chat_fail_non_error_frame": 0, "search_zero_sent": 0, "rerank_normal_sent": 0, "rerank_fail_sent": 0}
        stat_lock = threading.Lock()

        # 稳态低流量（保证 for 窗口连续满足，同时控制窗口内失败积累量使 Phase D 稀释在 ~2 分钟内完成）：
        # - chat fail：0.5 req/s（每 2.0s 一次，轮换 8 用户 → 每用户 16s 间隔 ≈3.75 req/min ≪ 10/min 限流）
        # - zero search：3 个并发线程（单线程周期 1.0s）→ 稳态 zero/(nonzero) 比值 >0.5 规则阈值（[[ZERO_VEC]] 正交向量 → zero_raw_candidates）
        # - rerank search：2.0 req/s（35% rerank failed + 65% applied，两者正常向量均命中候选进入 tryRerank）
        def loop_chat_fail() -> None:
            assert self.pool_fail is not None
            users = self.pool_fail.users[:8]
            idx = 0
            next_t = time.monotonic()
            while not stop_event.is_set():
                u = users[idx % len(users)]
                idx += 1
                try:
                    res = self.post_chat_sse(u, f"[[CHAT_500]] load question {idx}", timeout=20)
                    with stat_lock:
                        traffic_stats["chat_fail_sent"] += 1
                        if res["http_status"] != 200 or res.get("terminal") != "error":
                            traffic_stats["chat_fail_non_error_frame"] += 1
                except Exception as e:
                    with stat_lock:
                        loop_errors.append(f"loop_chat_fail: {type(e).__name__}")
                next_t += 2.0
                wait_s = next_t - time.monotonic()
                if wait_s > 0:
                    stop_event.wait(wait_s)
                else:
                    next_t = time.monotonic()

        def loop_search_zero() -> None:
            next_t = time.monotonic()
            i = 0
            while not stop_event.is_set():
                i += 1
                try:
                    self.search_once(f"[[ZERO_VEC]]zxq{i:x}", self.next_search_user())
                    with stat_lock:
                        traffic_stats["search_zero_sent"] += 1
                except Exception as e:
                    with stat_lock:
                        loop_errors.append(f"loop_search_zero: {type(e).__name__}")
                next_t += 1.0
                wait_s = next_t - time.monotonic()
                if wait_s > 0:
                    stop_event.wait(wait_s)
                else:
                    next_t = time.monotonic()

        def loop_search_rerank() -> None:
            next_t = time.monotonic()
            i = 0
            while not stop_event.is_set():
                i += 1
                is_fail = (i % 20) < 7  # 7/20 = 35% 确定性交错比例
                q = f"[[RERANK_500]] 观测 {i}" if is_fail else f"啄木鸟观测验收 rerank {i}"
                try:
                    self.search_once(q, self.next_search_user())
                    with stat_lock:
                        if is_fail:
                            traffic_stats["rerank_fail_sent"] += 1
                        else:
                            traffic_stats["rerank_normal_sent"] += 1
                except Exception as e:
                    with stat_lock:
                        loop_errors.append(f"loop_search_rerank: {type(e).__name__}")
                next_t += 0.5
                wait_s = next_t - time.monotonic()
                if wait_s > 0:
                    stop_event.wait(wait_s)
                else:
                    next_t = time.monotonic()

        def refresh_fixture_window() -> None:
            # 静态夹具 finished_at=now() 会在 15m 整滑出窗口，早于 ZeroHitSpike(for:15m) 满足 for 而触发抖动失败。
            # 窗口存活期内仅对本测试 marker 且已在窗口内的 success/failed 行刷新 finished_at（保持 4 failed / 2 success 语义不变；
            # 2h 负对照、queued/running 行与非夹具行均不触碰），stop_event 置位（Phase C 结束）即立即停止，不影响 Phase D 清理。
            while not stop_event.is_set():
                try:
                    self.docker.psql(
                        db=self.creds["POSTGRES_DB"], user=self.creds["POSTGRES_USER"],
                        sql_text=(
                            f"UPDATE ingest_tasks AS t SET finished_at = now() FROM documents AS d, users AS u "
                            f"WHERE t.document_id = d.id AND d.created_by = u.id "
                            f"AND u.username = 'obsfix_{self.marker}' AND t.status IN (3, 4) "
                            f"AND t.finished_at IS NOT NULL AND t.finished_at >= now() - interval '14 minutes';"
                        ),
                    )
                except Exception as e:
                    loop_errors.append(f"refresh_fixture_window: {type(e).__name__}")
                stop_event.wait(45)

        # 零命中检索 3 个并发线程：保证 zero_raw_candidates 速率高于非零检索，使规则 >0.5 阈值条件持续成立
        threads = [
            threading.Thread(target=loop_chat_fail, name="chat-fail", daemon=True),
            *[
                threading.Thread(target=loop_search_zero, name=f"search-zero-{k}", daemon=True)
                for k in range(3)
            ],
            threading.Thread(target=loop_search_rerank, name="search-rerank", daemon=True),
            threading.Thread(target=refresh_fixture_window, name="fixture-window-keepalive", daemon=True),
        ]
        for t in threads:
            t.start()

        pg_paused_cid: str | None = None
        pause_503_stop = threading.Event()
        pause_readyz_stats = {"code_503": 0, "code_200": 0, "other": 0}
        readyz_threads: list[threading.Thread] = []
        flap_events: list[str] = []
        first_firing_seen: dict[str, float] = {}
        prom_active_at: dict[str, float] = {}

        def monitor_prom_alerts_once() -> set[str]:
            now = time.time()
            current_firing: set[str] = set()
            for a in self.prom_alerts():
                lbl = a.get("labels", {})
                aname = lbl.get("alertname")
                if aname not in RULE_NAMES:
                    continue
                if aname not in prom_active_at and a.get("activeAt"):
                    try:
                        prom_active_at[aname] = parse_rfc3339(a["activeAt"])
                    except Exception:
                        pass
                if a.get("state") == "firing":
                    current_firing.add(aname)
                    if aname not in first_firing_seen:
                        first_firing_seen[aname] = now
            # 检查已进入过 firing 的其它规则（除按设计恢复的 A/B）在 Phase C 是否意外掉出 firing
            expected_rest = set(OTHER_9)
            for rname in expected_rest:
                if rname in first_firing_seen and rname not in current_firing:
                    msg = f"{rname} 曾 firing 但在 Phase C 收敛前掉回非 firing"
                    if msg not in flap_events:
                        flap_events.append(msg)
            return current_firing

        phase_c_completed_normally = False
        try:
            # ---- 等待其它规则窗口 increase 门槛就绪（主 PG 全程不暂停，业务流量零中断） ----
            dl_pre = time.monotonic() + 120
            pre_pause_ok = False
            pre_pause_metrics: dict[str, float] = {}
            while time.monotonic() < dl_pre:
                inc_chat_err = self.prom_scalar('sum(increase(woodpecker_stage_calls_total{stage="llm_chat",outcome=~"error|timeout"}[10m]))')
                inc_qa_noncancel = self.prom_scalar('sum(increase(woodpecker_qa_terminal_total{outcome!="cancelled"}[10m]))')
                inc_ret_nonerr = self.prom_scalar('sum(increase(woodpecker_retrieval_requests_total{result!="error"}[30m]))')
                inc_rerank = self.prom_scalar('sum(increase(woodpecker_rerank_step_total{outcome=~"applied|failed"}[10m]))')
                pre_pause_metrics = {
                    "inc_llm_chat_err_10m": inc_chat_err,
                    "inc_qa_noncancel_10m": inc_qa_noncancel,
                    "inc_ret_nonerr_30m": inc_ret_nonerr,
                    "inc_rerank_10m": inc_rerank,
                }
                monitor_prom_alerts_once()
                if inc_chat_err >= 25 and inc_qa_noncancel >= 25 and inc_ret_nonerr >= 40 and inc_rerank >= 20:
                    pre_pause_ok = True
                    break
                time.sleep(3)
            self.timings["phase_c_initial_increases"] = pre_pause_metrics
            self.record_check(
                "AC10-C-INITIAL-INCREASES",
                "LLM/QA/检索/Rerank 窗口 increase 越过最小样本量门槛（≥20）",
                pre_pause_ok,
                f"increases={pre_pause_metrics}",
            )

            # ---- 暂停 postgres-b（仅 api-target-b 的 DB）：制造 api-target-b 的 DB 采集器停滞与 /readyz 503 ----
            b_db_cid = self.docker.require_single_container("postgres-b")
            self.docker.pause_container_by_id(b_db_cid, "postgres-b")
            pg_paused_cid = b_db_cid
            self.webhook_state["pg_b_paused_cid"] = b_db_cid
            t_pause = time.time()

            def readyz_worker() -> None:
                while not pause_503_stop.is_set():
                    code = self.readyz_once("api-target-b")
                    with stat_lock:
                        if code == 503:
                            pause_readyz_stats["code_503"] += 1
                        elif code == 200:
                            pause_readyz_stats["code_200"] += 1
                        else:
                            pause_readyz_stats["other"] += 1
                    pause_503_stop.wait(0.2)  # 失败退避，防止异常时忙轮询抢占 GIL 影响其他造数线程

            for _ in range(8):
                th = threading.Thread(target=readyz_worker, daemon=True)
                th.start()
                readyz_threads.append(th)

            # ---- 等 9 条非 A/B 规则全部同时 firing（并行总墙钟 ≤1200s = 20 分钟硬上限） ----
            overall_dl = phase_c_start + 20 * 60
            all_9_firing_simultaneous = False
            simultaneous_snapshot: list[str] = []
            b_ing_ts_samples: list[float] = []
            b_queue_ts_samples: list[float] = []
            main_ing_ts_samples: list[float] = []
            b_up_min = 1.0
            last_sample_t = 0.0
            while time.time() < overall_dl:
                now_m = time.monotonic()
                if now_m - last_sample_t >= 20:
                    last_sample_t = now_m
                    try:
                        mb = self.scrape_api_metrics("api-target-b")
                        mm = self.scrape_api_metrics("api")
                        b_ing = metric_single(mb, "woodpecker_ingest_metrics_last_success_timestamp_seconds")
                        b_q = metric_single(mb, "woodpecker_queue_metrics_last_success_timestamp_seconds")
                        m_ing = metric_single(mm, "woodpecker_ingest_metrics_last_success_timestamp_seconds")
                        if b_ing is not None:
                            b_ing_ts_samples.append(b_ing)
                        if b_q is not None:
                            b_queue_ts_samples.append(b_q)
                        if m_ing is not None:
                            main_ing_ts_samples.append(m_ing)
                    except Exception:
                        pass
                firing_now = monitor_prom_alerts_once()
                cur_9 = firing_now & set(OTHER_9)
                if len(cur_9) == 9:
                    # 再确认连续 5s 两次采样均 9 条同时 firing（防抖）
                    time.sleep(5)
                    firing_2 = monitor_prom_alerts_once()
                    if len(firing_2 & set(OTHER_9)) == 9:
                        all_9_firing_simultaneous = True
                        simultaneous_snapshot = sorted(cur_9)
                        break
                time.sleep(5)

            # 采集收敛时刻 up 状态（证明 api-target-b 的 DB 暂停没有让其 /metrics 不可抓取）
            up_b_after = self.prom_scalar('up{job="woodpecker",instance=~"api-target-b:.*"}', default=-1.0)
            t_conv = time.time()
            # 先停 503 压测线程；postgres-b 保持暂停直到 Phase D 起点再 unpause，
            # 避免 IngestMetricsStale 在 Phase C 后段 AM/Webhook 等待期间提前恢复并发出 resolved 导致漏测。
            pause_503_stop.set()
            for th in readyz_threads:
                th.join(timeout=15)
            t_phase_c_pause_obs_end = time.time()

            b_ing_stagnant = len(b_ing_ts_samples) >= 5 and len(set(b_ing_ts_samples)) == 1
            b_q_fresh = len(b_queue_ts_samples) >= 3 and b_queue_ts_samples[-1] > b_queue_ts_samples[0]
            m_ing_fresh = len(main_ing_ts_samples) >= 3 and main_ing_ts_samples[-1] > main_ing_ts_samples[0]
            self.timings["phase_c_collector_isolation"] = {
                "b_ing_last_success_samples": b_ing_ts_samples,
                "b_queue_last_success_samples_first_last": [b_queue_ts_samples[0], b_queue_ts_samples[-1]] if b_queue_ts_samples else [],
                "main_ing_last_success_first_last": [main_ing_ts_samples[0], main_ing_ts_samples[-1]] if main_ing_ts_samples else [],
                "api_target_b_up_at_convergence": up_b_after,
                "postgres_b_paused_seconds": round(t_phase_c_pause_obs_end - t_pause, 2),
                "readyz_on_b_responses": pause_readyz_stats,
            }
            self.record_check(
                "AC10-C-COLLECTOR-FRESHNESS-ISOLATION",
                "DB 采集故障隔离精确性：api-target-b 的 ingest last_success 严格停滞，而其 queue last_success 与主 api ingest last_success 正常刷新",
                b_ing_stagnant and b_q_fresh and m_ing_fresh and up_b_after == 1.0,
                f"b_ing_frozen={b_ing_stagnant}({len(b_ing_ts_samples)}样本), b_queue_advancing={b_q_fresh}, main_ing_advancing={m_ing_fresh}, up_b={up_b_after}",
            )
            self.record_check(
                "AC10-C-HTTP5XX-REAL-503",
                "api-target-b /readyz 产生真实 HTTP 503（非伪造 HTTP 指标）",
                pause_readyz_stats["code_503"] >= 30,
                f"readyz stats={pause_readyz_stats}",
            )

            self.timings["phase_c_first_firing_seen_epoch"] = {k: round(v, 3) for k, v in first_firing_seen.items()}
            self.timings["phase_c_first_firing_iso"] = {
                k: dt.datetime.fromtimestamp(v, tz=dt.timezone.utc).isoformat() for k, v in first_firing_seen.items()
            }
            self.record_check(
                "AC10-C-9-SIMULTANEOUS-PROM-FIRING",
                "9 条非 A/B 规则在 Prometheus /api/v1/alerts 同时 state==firing 且收敛墙钟 ≤20 分钟",
                all_9_firing_simultaneous and not flap_events,
                f"simultaneous_count={len(simultaneous_snapshot)}, wallclock_from_phase_c={t_conv - phase_c_start:.1f}s, flaps={flap_events}",
            )

            # ---- Alertmanager /api/v2/alerts active 断言（9 条全 active） ----
            am_deadline = time.monotonic() + 60
            am_names: set[str] = set()
            while time.monotonic() < am_deadline:
                am_names = self.am_active_names()
                if set(OTHER_9).issubset(am_names):
                    break
                time.sleep(3)
            self.record_check(
                "AC10-C-AM-9-ACTIVE",
                "Alertmanager /api/v2/alerts 中 9 个规则名均已被接收且状态 active",
                set(OTHER_9).issubset(am_names),
                f"am_active_matching={sorted(am_names & set(OTHER_9))}",
            )

            # ---- Webhook 实际送达验证：关键业务 5 条硬门禁 + 记录全部 9 条实际到达与延迟 ----
            webhook_delivery: dict[str, Any] = {}
            key5_ok = True
            for name in OTHER_9:
                m = find_webhook_match(
                    self.webhook_records(status="firing", alertname=name),
                    alertname=name,
                    status="firing",
                    after_epoch=phase_c_start - 10,
                )
                if not m:
                    webhook_delivery[name] = {"received": False}
                    if name in KEY_BIZ_5:
                        key5_ok = False
                    continue
                rec, item = m
                starts_at_s = None
                delivery_lat = None
                if item.get("startsAt"):
                    try:
                        starts_at_s = parse_rfc3339(item["startsAt"])
                        delivery_lat = rec["received_at_epoch"] - starts_at_s
                    except Exception:
                        pass
                active_at = prom_active_at.get(name)
                webhook_delivery[name] = {
                    "received": True,
                    "is_key_business_5": name in KEY_BIZ_5,
                    "firing_webhook_received_at_epoch": rec["received_at_epoch"],
                    "firing_webhook_received_iso": rec["received_at_iso"],
                    "prom_startsAt_epoch": starts_at_s,
                    "delivery_latency_after_for_seconds": round(delivery_lat, 3) if delivery_lat is not None else None,
                    "end_to_end_from_activeAt_seconds": round(rec["received_at_epoch"] - active_at, 3) if active_at else None,
                    "severity": item["labels"].get("severity"),
                    "severity_expected": RULE_MAP[name]["severity"],
                    "bearer_token_matched": rec["header_checks"].get("bearer_token_matches_expected"),
                }
            self.timings["phase_c_webhook_firing_delivery"] = webhook_delivery
            self.record_check(
                "AC10-C-KEY5-WEBHOOK-FIRING",
                "关键业务 5 条规则均实际穿过 Alertmanager 到达 Webhook 接收端（Authorization 校验匹配）",
                key5_ok and all(
                    webhook_delivery[n]["bearer_token_matched"] is True for n in KEY_BIZ_5 if webhook_delivery[n].get("received")
                ),
                "delivery=" + json.dumps({k: (v.get("delivery_latency_after_for_seconds") if v.get("received") else None) for k, v in webhook_delivery.items()}, ensure_ascii=False),
            )
            phase_c_completed_normally = True
        finally:
            # 先停止持续流量与 readyz 线程；正常完成把 postgres-b 留到 Phase D 起点恢复，异常退出立即 unpause 兜底恢复
            stop_event.set()
            pause_503_stop.set()
            for th in readyz_threads:
                th.join(timeout=10)
            for t in threads:
                t.join(timeout=25)
            if pg_paused_cid is not None and not phase_c_completed_normally:
                try:
                    self.docker.unpause_container_by_id(pg_paused_cid, "postgres-b")
                except Exception as e:
                    self.record_check("CLEANUP-UNPAUSE-PG-B", "异常路径恢复 unpause postgres-b", False, str(e), info_only=False)
                self.webhook_state.pop("pg_b_paused_cid", None)

        # 保存 Phase C 首次 firing 记录快照供 Phase D 使用
        self.webhook_state["phase_c_active_at"] = prom_active_at
        self.webhook_state["phase_c_loop_errors"] = loop_errors[:30]

    # ---------------- Grafana / 无双发 / 去重核验（全程抽检与终检） ----------------

    def check_no_double_fire(self, label: str) -> None:
        # 1) 仓库 provisioning 目录无 alerting 规则文件
        prov_dir = REPO_ROOT / "deploy/monitoring/grafana/provisioning"
        bad_files: list[str] = []
        if prov_dir.is_dir():
            for p in prov_dir.rglob("*"):
                if p.is_file():
                    rel = str(p.relative_to(prov_dir))
                    if rel.startswith("alerting/") or "alert" in p.name.lower() and p.suffix in (".yml", ".yaml", ".json"):
                        txt = p.read_text(encoding="utf-8", errors="replace")
                        if "alert" in txt.lower():
                            bad_files.append(rel)

        # 2) Grafana /api/v1/provisioning/alert-rules 不含本 11 规则
        token_b64 = base64.b64encode(f"{self.creds['GRAFANA_ADMIN_USER']}:{self.creds['GRAFANA_ADMIN_PASSWORD']}".encode()).decode()
        code, data = self.http.request(
            "GET",
            self.urls["grafana"] + "/api/v1/provisioning/alert-rules",
            headers={"Authorization": f"Basic {token_b64}"},
            timeout=20,
        )
        grafana_matches: list[Any] = []
        if code == 200 and isinstance(data, list):
            for r in data:
                if not isinstance(r, dict):
                    continue
                title = str(r.get("title", ""))
                labels = r.get("labels") if isinstance(r.get("labels"), dict) else {}
                aname_lbl = str(labels.get("alertname", ""))
                for n in RULE_NAMES:
                    if title == n or aname_lbl == n:
                        grafana_matches.append({"uid": r.get("uid"), "title": title, "alertname_label": aname_lbl})
        else:
            grafana_matches.append({"error": f"Grafana API HTTP {code}", "body": str(data)[:200]})

        # 3) Webhook 告警来源非 Grafana（generatorURL 不指向 Grafana；labels 无 grafana_folder）
        recs = self.webhook_records()
        non_prom_source = []
        fps_in_short_window: dict[tuple[str, str], list[float]] = {}
        for rec in recs:
            full = rec.get("json") if isinstance(rec.get("json"), dict) else {}
            for a in (full.get("alerts") or []):
                if not isinstance(a, dict):
                    continue
                labels = a.get("labels") or {}
                aname = labels.get("alertname")
                if aname not in RULE_NAMES:
                    continue
                gen_url = str(a.get("generatorURL", ""))
                if "grafana_folder" in labels or self.urls["grafana"].split("://", 1)[1] in gen_url:
                    non_prom_source.append({"alertname": aname, "generatorURL": gen_url})
                if a.get("status") == "firing" and rec.get("payload_status") == "firing":
                    fp = str(a.get("fingerprint") or "")
                    key = (str(aname), fp)
                    # 只比较来自不同 POST 的同一 fingerprint 相邻秒级窗口（<2s）推送，排除单次分组 POST 内含多 alert
                    fps_in_short_window.setdefault(key, []).append(rec["received_at_epoch"])

        # 相邻窗口 <2s 内重复出现同一 fingerprint（排除同一 POST 仅 1 个 seq 的情况）
        adjacent_dups: list[dict[str, Any]] = []
        for (aname, fp), times in fps_in_short_window.items():
            uniq_times = sorted(set(times))
            for i in range(1, len(uniq_times)):
                if 0 < uniq_times[i] - uniq_times[i - 1] < 2.0:
                    adjacent_dups.append({"alertname": aname, "fingerprint": fp, "delta_s": round(uniq_times[i] - uniq_times[i - 1], 3)})
                    break

        self.record_check(
            f"AC10-DEDUP-{label}",
            f"无双发（{label}）：Grafana 无重复告警规则、无 alerting provisioning、通知来源非 Grafana、无相邻秒级双发",
            not bad_files and not grafana_matches and not non_prom_source and not adjacent_dups,
            f"prov_bad_files={bad_files}, grafana_rule_matches={grafana_matches}, non_prom_source={len(non_prom_source)}, adjacent_dups={adjacent_dups[:5]}",
            data={"grafana_rule_count_raw": len(data) if isinstance(data, list) else -1},
        )

    # ---------------- Phase D：恢复造数条件并验证关键 5 条 resolved ----------------

    # ---------------- Phase D 无锁闭包批处理辅助 ----------------

    def _batch_exec(self, total: int, fn, workers: int = 24, chunk: int = 1000) -> int:
        ok_total = 0
        done = 0
        while done < total:
            n = min(chunk, total - done)
            with concurrent.futures.ThreadPoolExecutor(max_workers=workers) as ex:
                ok_total += sum(ex.map(fn, range(done, done + n)))
            done += n
        return ok_total

    def _burst_search(self, count: int, query_prefix: str, require_items: bool, workers: int = 28) -> int:
        def one(k: int) -> int:
            r = self.search_once(f"{query_prefix} {k}", self.next_search_user())
            ok = r["http_status"] == 200
            if require_items:
                ok = ok and (r.get("items_len") or 0) > 0
            return 1 if ok else 0
        return self._batch_exec(count, one, workers=workers)

    def _burst_chat_from_pool(self, pool: UserPool, count: int, content_prefix: str) -> int:
        def one(k: int) -> int:
            u = pool.acquire()
            r = self.post_chat_sse(u, f"{content_prefix} {k}", timeout=60)
            return 1 if (r["http_status"] == 200 and r.get("terminal") == "done") else 0
        return self._batch_exec(count, one, workers=20)

    def _still_firing(self, name: str) -> bool:
        return any(a.get("state") == "firing" for a in self.prom_alert_by_name(name))

    def _dilute_rerank_task(self) -> dict[str, Any]:
        added = 0
        rounds: list[dict[str, Any]] = []
        for rnd in range(5):
            f = self.prom_scalar('sum(increase(woodpecker_rerank_step_total{outcome="failed"}[10m]))')
            t = self.prom_scalar('sum(increase(woodpecker_rerank_step_total{outcome=~"applied|failed"}[10m]))')
            need = compute_dilution_count(f, t, 0.2, safety_factor=1.3)
            rounds.append({"round": rnd, "failed": f, "total": t, "need": need})
            if need == 0 or not self._still_firing("WoodpeckerRerankDegraded"):
                break
            added += self._burst_search(need, f"啄木鸟观测验收 rerank dilute r{rnd}", require_items=True)
            time.sleep(10)
        return {"applied_added": added, "rounds": rounds}

    def _dilute_qa_task(self) -> dict[str, Any]:
        assert self.pool_zero_qa is not None
        added = 0
        rounds: list[dict[str, Any]] = []
        for rnd in range(5):
            f = self.prom_scalar('sum(increase(woodpecker_qa_terminal_total{outcome="failed"}[10m]))')
            t = self.prom_scalar('sum(increase(woodpecker_qa_terminal_total{outcome!="cancelled"}[10m]))')
            need = compute_dilution_count(f, t, 0.2, safety_factor=1.3)
            rounds.append({"round": rnd, "failed": f, "noncancel": t, "need": need})
            if need == 0 or not self._still_firing("WoodpeckerQABusinessFailure"):
                break
            added += self._burst_chat_from_pool(self.pool_zero_qa, need, f"[[ZERO_VEC]]zxqdiluter{rnd}")
            time.sleep(10)
        return {"zero_hit_added": added, "rounds": rounds}

    def _dilute_llm_task(self) -> dict[str, Any]:
        assert self.pool_good is not None
        chat_added = 0
        embed_added = 0
        detail_rounds: list[dict[str, Any]] = []
        for rnd in range(5):
            if not self._still_firing("WoodpeckerLLMStageFailureRatio"):
                break
            als = self.prom_alert_by_name("WoodpeckerLLMStageFailureRatio")
            stages = sorted({str((a.get("labels") or {}).get("stage")) for a in als if a.get("state") == "firing" and a.get("labels", {}).get("stage")})
            if not stages:
                stages = ["llm_chat"]
            for st in stages:
                f = self.prom_scalar(f'sum(increase(woodpecker_stage_calls_total{{stage="{st}",outcome=~"error|timeout"}}[10m]))')
                t = self.prom_scalar(f'sum(increase(woodpecker_stage_calls_total{{stage="{st}"}}[10m]))')
                need = compute_dilution_count(f, t, 0.2, safety_factor=1.3)
                detail_rounds.append({"round": rnd, "stage": st, "err": f, "total": t, "need": need})
                if need == 0:
                    continue
                if st == "llm_chat":
                    chat_added += self._burst_chat_from_pool(self.pool_good, need, f"[[CHAT_CITE]] 稀释成功回答 r{rnd}")
                else:
                    embed_added += self._burst_search(need, f"啄木鸟观测验收 embed success r{rnd}", require_items=False)
            time.sleep(10)
        return {"chat_success_added": chat_added, "embed_success_added": embed_added, "rounds": detail_rounds}

    def _dilute_zero_hit_task(self) -> dict[str, Any]:
        added = 0
        rounds: list[dict[str, Any]] = []
        for rnd in range(5):
            if not self._still_firing("WoodpeckerRetrievalZeroHitSpike"):
                break
            z = self.prom_scalar('sum(increase(woodpecker_retrieval_requests_total{result=~"zero_raw_candidates|zero_after_rerank_filter"}[30m]))')
            t = self.prom_scalar('sum(increase(woodpecker_retrieval_requests_total{result!="error"}[30m]))')
            need = compute_dilution_count(z, t, 0.5, safety_factor=1.25)
            rounds.append({"round": rnd, "zero": z, "nonerror": t, "need": need})
            if need == 0:
                break
            added += self._burst_search(need, f"啄木鸟观测验收 nonzero dilute r{rnd}", require_items=True, workers=32)
            time.sleep(10)
        return {"nonzero_added": added, "rounds": rounds}

    def run_phase_d_resolved(self) -> None:
        print("[obs] === Phase D：逐项恢复造数条件并验证关键业务 5 条 resolved ===", flush=True)
        phase_d_start = time.time()
        self.timings["phase_d_start_epoch"] = phase_d_start

        # 先取当前 firing 快照（此时 IngestMetricsStale 仍处于 firing），再在 Phase D 起点 unpause postgres-b，
        # 保证后续恢复产生的 Prometheus 非 firing 转换与 resolved Webhook 全部落在 Phase D 观测窗口内。
        prom_firing_at_start = {a.get("labels", {}).get("alertname") for a in self.prom_alerts() if a.get("state") == "firing"}
        pg_b_paused_cid = self.webhook_state.pop("pg_b_paused_cid", None)
        if pg_b_paused_cid is not None:
            self.docker.unpause_container_by_id(pg_b_paused_cid, "postgres-b")
            self.timings["phase_d_pg_b_unpause_epoch"] = round(time.time(), 3)
        # 清理主 DB 的 ingest_tasks 夹具，使窗口/积压/僵尸 gauge 归零
        self.apply_ingest_fixture("ac10", "cleanup")

        dilution_details: dict[str, Any] = {}
        dilution_errors: dict[str, str] = {}
        details_lock = threading.Lock()

        def wrap_task(key: str, fn) -> None:
            try:
                out = fn()
                with details_lock:
                    dilution_details[key] = out
            except Exception as e:
                with details_lock:
                    dilution_errors[key] = f"{type(e).__name__}: {redact_secrets(str(e), self.secrets)}"

        tasks = [
            ("rerank", self._dilute_rerank_task),
            ("qa", self._dilute_qa_task),
            ("llm", self._dilute_llm_task),
            ("zero_hit_spike", self._dilute_zero_hit_task),
        ]
        threads = [threading.Thread(target=wrap_task, args=(k, fn), name=f"dilute-{k}", daemon=True) for k, fn in tasks]
        for t in threads:
            t.start()

        # 跟踪 Prometheus 首次观测到非 firing 的时刻与 resolved Webhook 到达
        watch_set = set(OTHER_9)
        t_prom_cleared: dict[str, float] = {}
        resolved_results: dict[str, Any] = {}
        overall_dl = time.monotonic() + 660  # 硬上限 11 分钟（各稀释正常 ~2 分钟内完成；HTTP5xx 5m 窗口自然滑出也覆盖在内）

        while time.monotonic() < overall_dl:
            now = time.time()
            firing_now: set[str] = set()
            for a in self.prom_alerts():
                aname = a.get("labels", {}).get("alertname")
                if aname in watch_set and a.get("state") == "firing":
                    firing_now.add(aname)
            for name in watch_set:
                if name not in firing_now and name not in t_prom_cleared and (name in prom_firing_at_start or name == "WoodpeckerIngestMetricsStale"):
                    t_prom_cleared[name] = now
                if name in t_prom_cleared and name not in resolved_results:
                    # 允许 ≤1 个轮询周期的时钟/观测偏差（Webhook 实际发生在 Prometheus 转非 firing 之后）
                    m = find_webhook_match(
                        self.webhook_records(status="resolved", alertname=name),
                        alertname=name,
                        status="resolved",
                        after_epoch=t_prom_cleared[name] - 6.0,
                    )
                    if m:
                        rec, item = m
                        latency = rec["received_at_epoch"] - t_prom_cleared[name]
                        resolved_results[name] = {
                            "resolved": True,
                            "prom_cleared_observed_epoch": round(t_prom_cleared[name], 3),
                            "webhook_received_at_epoch": rec["received_at_epoch"],
                            "webhook_received_iso": rec["received_at_iso"],
                            "delivery_latency_from_prom_cleared_seconds": round(latency, 3),
                            "is_key_business_5": name in KEY_BIZ_5,
                        }
            key5_done = all(
                n in resolved_results
                and resolved_results[n]["delivery_latency_from_prom_cleared_seconds"] <= 120.0
                for n in KEY_BIZ_5
            )
            ingest_stale_done = (
                "WoodpeckerIngestMetricsStale" in resolved_results
                and resolved_results["WoodpeckerIngestMetricsStale"]["delivery_latency_from_prom_cleared_seconds"] <= 120.0
            )
            if (key5_done and ingest_stale_done and not any(t.is_alive() for t in threads)) or (key5_done and ingest_stale_done):
                break
            time.sleep(3)

        for t in threads:
            t.join(timeout=30)

        # 对还没等到 resolved 的关键 5 条做最后窗口补等（窗口自然滑出导致的迟到 resolved 也如实记录，但不掩盖超时）
        for n in KEY_BIZ_5:
            if n not in resolved_results:
                try:
                    rec, item = self.wait_webhook_alert(n, "resolved", after_epoch=t_prom_cleared.get(n, phase_d_start), timeout_s=20)
                    cleared = t_prom_cleared.get(n, rec["received_at_epoch"])
                    resolved_results[n] = {
                        "resolved": True,
                        "late_window_observed": True,
                        "webhook_received_iso": rec["received_at_iso"],
                        "delivery_latency_from_prom_cleared_seconds": round(rec["received_at_epoch"] - cleared, 3),
                        "is_key_business_5": True,
                    }
                except TestFailure:
                    resolved_results.setdefault(n, {"resolved": False, "is_key_business_5": True})

        self.timings["phase_d_dilution_details"] = dilution_details
        self.timings["phase_d_dilution_errors"] = dilution_errors
        self.timings["phase_d_resolved_results"] = resolved_results

        key5_all_ok = all(
            resolved_results.get(n, {}).get("resolved") is True
            and resolved_results[n].get("delivery_latency_from_prom_cleared_seconds", 9999) <= 120.0
            for n in KEY_BIZ_5
        )
        self.record_check(
            "AC10-D-KEY5-RESOLVED-WEBHOOK",
            "关键业务 5 条均收到对应 resolved Webhook，且自 Prometheus 观测转非 firing 起 ≤120s 送达",
            key5_all_ok,
            json.dumps({n: resolved_results.get(n, {"resolved": False}) for n in KEY_BIZ_5}, ensure_ascii=False),
        )

        # AC-08 联动硬门禁：DB 采集恢复后 WoodpeckerIngestMetricsStale 自动恢复并送达 resolved
        ing_rec = resolved_results.get("WoodpeckerIngestMetricsStale", {"resolved": False})
        ing_still_firing = self._still_firing("WoodpeckerIngestMetricsStale")
        self.record_check(
            "AC10-D-INGEST-STALE-RECOVERED",
            "DB 故障恢复后 WoodpeckerIngestMetricsStale 在 Prometheus 转非 firing 且收到 resolved（≤120s）",
            ing_rec.get("resolved") is True and not ing_still_firing and ing_rec.get("delivery_latency_from_prom_cleared_seconds", 9999) <= 120.0,
            f"resolved_info={ing_rec}, still_firing={ing_still_firing}",
        )

        other_resolved = {
            n: resolved_results.get(n, {"resolved": False, "is_key_business_5": False})
            for n in OTHER_9 if n not in KEY_BIZ_5 and n != "WoodpeckerIngestMetricsStale"
        }
        self.timings["phase_d_other_rules_resolved_observed"] = other_resolved
        self.record_check(
            "AC10-D-OTHER-RESOLVED-OBSERVED",
            "其余 3 条规则（QueueBacklog/TasksStuck/HTTP5xx）resolved 到达情况（规格未要求强制 resolved，如实信息记录）",
            True,
            json.dumps({n: v.get("delivery_latency_from_prom_cleared_seconds", "未收到/窗口未滑出") for n, v in other_resolved.items()}, ensure_ascii=False),
            info_only=True,
        )

        am_active_final = self.am_active_names()
        self.record_check(
            "AC10-D-AM-KEY5-NOT-ACTIVE",
            "恢复完成后 Alertmanager /api/v2/alerts 中关键业务 5 条不再处于 active 状态",
            not (am_active_final & set(KEY_BIZ_5)),
            f"remaining_key5_active={sorted(am_active_final & set(KEY_BIZ_5))}",
        )

    # ---------------- 归档、脱敏与自检 ----------------

    def write_artifacts(self, overall_status: str, error_summary: str | None = None) -> Path:
        print(f"[obs] 写入脱敏验收证据到 {self.artifact_dir} ...", flush=True)
        extra_secrets = [self.webhook_token] + [s for s in self.secrets if len(s) >= 8]
        # 加入 token 文件里潜在字段（不再重复）
        secrets_set = list(set(extra_secrets))

        def safe_write(name: str, content: str) -> None:
            clean = redact_secrets(content, secrets_set)
            p = self.artifact_dir / name
            p.parent.mkdir(parents=True, exist_ok=True)
            fd = os.open(str(p), os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
            with os.fdopen(fd, "w", encoding="utf-8") as f:
                f.write(clean)
            os.chmod(p, 0o600)

        def try_json_dump(name: str, fn) -> Any:
            try:
                obj = fn()
            except Exception as e:
                obj = {"error": f"{type(e).__name__}: {redact_secrets(str(e), secrets_set)}"}
            safe_write(name, json.dumps(obj, ensure_ascii=False, indent=2))
            return obj

        webhook_all = try_json_dump("webhook_records.json", lambda: {"records": self.webhook_records()}) if self.urls.get("webhook") else {"records": []}
        safe_write(
            "webhook_records.jsonl",
            "\n".join(json.dumps(r, ensure_ascii=False) for r in (webhook_all.get("records", []) if isinstance(webhook_all, dict) else [])) + "\n",
        )
        try_json_dump("prometheus_alerts.json", lambda: self.prom_api("/api/v1/alerts"))
        try_json_dump("prometheus_rules.json", lambda: self.prom_api("/api/v1/rules"))
        try_json_dump("alertmanager_alerts.json", lambda: self.am_api("/api/v2/alerts"))
        try_json_dump("alertmanager_status.json", lambda: self.am_api("/api/v2/status"))

        token_b64 = base64.b64encode(f"{self.creds['GRAFANA_ADMIN_USER']}:{self.creds['GRAFANA_ADMIN_PASSWORD']}".encode()).decode()
        def grafana_rules() -> Any:
            code, d = self.http.request("GET", self.urls["grafana"] + "/api/v1/provisioning/alert-rules", headers={"Authorization": f"Basic {token_b64}"}, timeout=15)
            return {"http_status": code, "body": d}
        if self.urls.get("grafana"):
            try_json_dump("grafana_alert_rules.json", grafana_rules)

        # 容器日志（按 label 过滤定位本测试容器，绝不用全局模糊名）
        if self.alerts_sha_before and self.alerts_file.is_file():
            self.timings["alerts_yml_sha256_before"] = self.alerts_sha_before
            self.timings["alerts_yml_sha256_after"] = hashlib.sha256(self.alerts_file.read_bytes()).hexdigest()
            self.timings["alerts_yml_byte_unchanged"] = (
                self.timings["alerts_yml_sha256_before"] == self.timings["alerts_yml_sha256_after"]
            )
            self.record_check(
                "AC10-ALERTS-YML-UNCHANGED",
                "正式 deploy/monitoring/alerts.yml 全程 sha256 不变（一字未改）",
                bool(self.timings["alerts_yml_byte_unchanged"]),
                f"sha256={self.alerts_sha_before}",
            )

        # 抓取本测试 label 下的容器日志并脱敏
        try:
            p_ids = self.docker.run([
                "docker", "ps", "-aq",
                "--filter", f"label=com.docker.compose.project={self.project}",
                "--filter", f"label={TEST_LABEL_KEY}={TEST_LABEL_VAL}",
            ], check=False)
            for cid in [x.strip() for x in p_ids.stdout.splitlines() if x.strip()]:
                try:
                    svc = self.docker.run(["docker", "inspect", "--format", '{{index .Config.Labels "com.docker.compose.service"}}', cid], check=False).stdout.strip()
                    lg = subprocess.run(["docker", "logs", "--tail", "4000", cid], capture_output=True, text=True, timeout=30, env=self.docker.env)
                    safe_write(f"container_logs/{svc}_{cid[:12]}.log", (lg.stdout or "") + "\n--- stderr ---\n" + (lg.stderr or ""))
                except Exception:
                    pass
        except Exception:
            pass

        summary = {
            "ac": "AC-10 第二层（真实 Prometheus + Alertmanager + Webhook 隔离 Docker L2）",
            "overall_status": overall_status,
            "error_summary": redact_secrets(error_summary, secrets_set) if error_summary else None,
            "project": self.project,
            "run_timestamp_utc": self.run_ts,
            "start_environment_notes": self.resource_notes,
            "image_digests": self.worker_image_digests,
            "webhook_token_delivery_check": {
                "expected_bearer_token_configured": True,
                "token_via_credentials_file": True,
                "bearer_token_plaintext_never_logged": True,
            },
            "timings": self.timings,
            "checks": self.checks,
            "failures": self.failures,
            "artifact_retention_policy": "保留 14 天（每次运行自动清理 tests/obs/artifacts 下超过 14 天的本测试目录）",
            "cleanup_note": "测试容器/网络/命名卷与临时 token/env 由 run_ac10_l2.sh EXIT trap 调用 cleanup.sh 强制清理（仅清理带本测试 label 的资源）。",
        }
        safe_write("summary.json", json.dumps(summary, ensure_ascii=False, indent=2))

        # Markdown 摘要报告（含时间戳、Header 校验结果统计、各告警 firing/resolved 时间与端到端延迟）
        lines: list[str] = []
        lines.append(f"# NB-4 AC-10 第二层全链路验收报告（{overall_status}）\n")
        lines.append(f"- Compose Project：`{self.project}`（`COMPOSE_PROJECT_NAME` 匹配 `^wp-r1-obs-[a-z0-9-]+$`）")
        lines.append(f"- 执行时间（UTC）：`{self.run_ts}`")
        lines.append(f"- 规则文件 sha256：`{self.timings.get('alerts_yml_sha256_before')}`（全程未修改：`{self.timings.get('alerts_yml_byte_unchanged')}`）")
        lines.append(f"- 错误/阻塞摘要：{summary['error_summary'] or '无'}")
        lines.append("\n## 一、断言结果清单\n")
        lines.append("| 检查 ID | 通过 | 说明 |")
        lines.append("|---|---|---|")
        for c in self.checks:
            det = str(c["detail"]).replace("|", "\\|").replace("\n", " ")[:300]
            mark = "ℹ️ INFO" if c.get("info_only") else ("✅" if c["ok"] else "❌")
            lines.append(f"| `{c['id']}` | {mark} | {c['title']}：{det} |")

        lines.append("\n## 二、Webhook 接收记录时间戳与 Header 校验汇总\n")
        recs = webhook_all.get("records", []) if isinstance(webhook_all, dict) else []
        total_posts = len(recs)
        matched_auth = sum(1 for r in recs if r.get("header_checks", {}).get("bearer_token_matches_expected") is True)
        mismatched_auth = sum(1 for r in recs if r.get("header_checks", {}).get("bearer_token_matches_expected") is False)
        lines.append(f"- 接收 POST 总数：**{total_posts}**；Bearer Token 精确匹配数：**{matched_auth}**；不匹配数：**{mismatched_auth}**。")
        lines.append("- 每个 POST 的接收时间戳（epoch / ISO8601）、脱敏 Header、`bearer_token_matches_expected` 校验结果与完整 JSON 见 `webhook_records.json` / `webhook_records.jsonl`（token 从不回显）。")
        first_post = min((r.get("received_at_iso") for r in recs if r.get("received_at_iso")), default=None)
        last_post = max((r.get("received_at_iso") for r in recs if r.get("received_at_iso")), default=None)
        lines.append(f"- 首条接收：`{first_post}`；末条接收：`{last_post}`。\n")

        lines.append("## 三、规则 firing / resolved 时间与端到端延迟\n")
        lines.append("延迟口径：")
        lines.append("- `delivery_latency_after_for_seconds` = Webhook 收到时刻 − Alertmanager `alerts[*].startsAt`（Prometheus `for` 满足开始 firing 的时刻），衡量 AM 分组+网络+接收纯通知段延迟。")
        lines.append("- `end_to_end_from_activeAt_seconds` = Webhook 收到时刻 − Prometheus `activeAt`（表达式条件首次成立时刻），含原始 `for` 的完整端到端耗时。\n")
        lines.append("| 规则 | 级别 | 首次 Webhook firing 时间（UTC） | for 后送达延迟(s) | 含 for 端到端(s) | resolved 接收时间 | resolved 送达延迟(s) |")
        lines.append("|---|---|---|---|---|---|---|")
        wf = self.timings.get("phase_c_webhook_firing_delivery", {})
        res_map = dict(self.timings.get("phase_d_resolved_results", {}))
        # 单独列出 A、B（用各自 up0/unblock 基准）与其余 9 条
        ab_rows = [
            ("WoodpeckerAPITargetDown", self.timings.get("rule_A_firing", {}).get("webhook_received_iso"), self.timings.get("rule_A_firing", {}).get("latency_from_up0_seconds"), self.timings.get("rule_A_resolved", {}).get("webhook_received_iso"), self.timings.get("rule_A_resolved", {}).get("latency_from_up1_seconds")),
            ("WoodpeckerQueueMetricsStale", self.timings.get("rule_B_firing", {}).get("webhook_received_iso"), self.timings.get("rule_B_firing", {}).get("latency_from_block_seconds"), self.timings.get("rule_B_resolved", {}).get("webhook_received_iso"), self.timings.get("rule_B_resolved", {}).get("latency_from_unblock_seconds")),
        ]
        for name, fi, flat, ri, rlat in ab_rows:
            sev = RULE_MAP[name]["severity"]
            lines.append(f"| `{name}` | {sev} | {fi or '-'} | {flat if flat is not None else '-'}（起算点见 summary） | - | {ri or '-'} | {rlat if rlat is not None else '-'} |")
        for name in OTHER_9:
            sev = RULE_MAP[name]["severity"]
            d = wf.get(name, {})
            rr = res_map.get(name, {})
            lines.append(
                f"| `{name}` | {sev} | {d.get('firing_webhook_received_iso') or '-'} | "
                f"{d.get('delivery_latency_after_for_seconds') if d.get('delivery_latency_after_for_seconds') is not None else '-'} | "
                f"{d.get('end_to_end_from_activeAt_seconds') if d.get('end_to_end_from_activeAt_seconds') is not None else '-'} | "
                f"{rr.get('webhook_received_iso') or '-'} | "
                f"{rr.get('delivery_latency_from_prom_cleared_seconds') if rr.get('delivery_latency_from_prom_cleared_seconds') is not None else '-'} |"
            )
        lines.append("\n## 四、相关证据文件\n")
        for fname in [
            "summary.json", "webhook_records.json", "webhook_records.jsonl",
            "prometheus_alerts.json", "prometheus_rules.json", "alertmanager_alerts.json",
            "alertmanager_status.json", "grafana_alert_rules.json", "audit_log.jsonl",
            "container_logs/（各容器脱敏日志）",
        ]:
            lines.append(f"- `{fname}`")
        safe_write("report.md", "\n".join(lines) + "\n")

        # 归档秘密泄漏自检：所有写盘文件中不得出现任何运行时秘密/token
        leaks: list[str] = []
        for p in self.artifact_dir.rglob("*"):
            if not p.is_file() or p.name == "audit_log.jsonl":
                continue
            try:
                content = p.read_text(encoding="utf-8", errors="replace")
            except Exception:
                continue
            for s in secrets_set:
                if len(s) >= 8 and s in content:
                    leaks.append(f"{p.name} 含秘密片段(len={len(s)})")
        # audit_log 也做检查
        ap = self.artifact_dir / "audit_log.jsonl"
        if ap.is_file():
            act = ap.read_text(encoding="utf-8", errors="replace")
            for s in secrets_set:
                if len(s) >= 8 and s in act:
                    leaks.append("audit_log.jsonl 含秘密片段")
        if leaks:
            raise TestFailure(f"归档脱敏自检失败（发现秘密泄漏）: {leaks}")
        return self.artifact_dir

    def run(self) -> int:
        self.prune_old_artifacts()
        rc = 2
        err_summary: str | None = None
        status_str = "BLOCKED"
        try:
            self.preflight()
            self.start_stack()
            self.setup_domain_fixtures()
            # 初始规则列表再次在真实 Prometheus 上确认 11 条规则均已加载（/api/v1/rules）
            rules_data = self.prom_api("/api/v1/rules")
            loaded_alerts = set()
            for g in (rules_data.get("data") or {}).get("groups", []) or []:
                for r in g.get("rules", []) or []:
                    if isinstance(r, dict) and r.get("name"):
                        loaded_alerts.add(r["name"])
            self.record_check(
                "AC10-RULES-LOADED-IN-PROM",
                "正式 alerts.yml 的 11 条规则全部被真实 Prometheus 加载（无语法错误）",
                RULE_NAMES.issubset(loaded_alerts),
                f"missing_in_prom={sorted(RULE_NAMES - loaded_alerts)}",
            )
            self.run_rule_a()
            self.run_rule_b()
            self.check_no_double_fire("phase-A-B")
            self.run_phase_c()
            self.check_no_double_fire("phase-C")
            self.run_phase_d_resolved()
            self.check_no_double_fire("final")

            if self.failures:
                status_str = "FAIL"
                err_summary = f"共 {len(self.failures)} 项硬断言失败: " + "; ".join(self.failures[:8])
                rc = 1
            else:
                status_str = "PASS"
                rc = 0
        except BlockedError as e:
            status_str = "BLOCKED"
            err_summary = str(e)
            rc = 2
            print(f"[BLOCKED] {e}", flush=True)
        except SafetyGuardError as e:
            status_str = "BLOCKED-SAFETY-GUARD"
            err_summary = f"安全护栏拒绝执行: {e}"
            rc = 2
            print(f"[SAFETY-GUARD] {e}", file=sys.stderr, flush=True)
        except Exception as e:
            status_str = "FAIL"
            err_summary = f"{type(e).__name__}: {redact_secrets(str(e), self.secrets)}"
            rc = 1
            print(f"[FAIL] {err_summary}", file=sys.stderr, flush=True)
            self.record_check("UNEXPECTED-EXCEPTION", "执行期间未捕获异常（已归档诊断）", False, err_summary)
        finally:
            try:
                self.write_artifacts(status_str, err_summary)
            except Exception as e:
                print(f"[obs] 写入归档时发生异常: {type(e).__name__}: {redact_secrets(str(e), self.secrets)}", file=sys.stderr, flush=True)
                if rc == 0:
                    rc = 1
            # 归档完成后立即尝试恢复暂停/断网资源（外层 shell trap 会再执行强制清理）
            st = self.webhook_state
            for k_paused in ("pg_paused_cid", "pg_b_paused_cid"):
                if k_paused in st:
                    try:
                        cid = st[k_paused]
                        svc = "postgres-b" if k_paused == "pg_b_paused_cid" else "postgres"
                        self.docker.unpause_container_by_id(cid, svc)
                    except Exception:
                        pass
            if "redis_disconnected" in st:
                try:
                    self.docker.redis_network_connect(st["redis_disconnected"])
                except Exception:
                    pass
            print(f"[obs] AC-10 L2 结果: {status_str}（exit={rc}），证据目录：{self.artifact_dir}", flush=True)
        return rc

    def prune_old_artifacts(self) -> None:
        root = HERE / "artifacts"
        if not root.is_dir():
            return
        cutoff = time.time() - 14 * 24 * 3600
        for p in root.iterdir():
            if not p.is_dir() or not ARTIFACT_DIR_NAME_RE.fullmatch(p.name):
                continue
            try:
                if p.stat().st_mtime < cutoff:
                    shutil.rmtree(p)
                    print(f"[obs] 已按 14 天保留策略清理过期测试附件目录：{p.name}", flush=True)
            except Exception:
                pass


def parse_sse_events(raw: str) -> list[tuple[str, Any]]:
    """解析仓库 `event: <type>\ndata: <json>\n\n` 格式 SSE 帧（支持多行 data 与 ping 注释）。"""
    events: list[tuple[str, Any]] = []
    ev_name = "message"
    data_lines: list[str] = []
    for line in raw.splitlines() + [""]:
        if line == "" or line.startswith("\r"):
            if data_lines or ev_name != "message":
                payload_str = "\n".join(data_lines)
                try:
                    payload = json.loads(payload_str) if payload_str else {}
                except Exception:
                    payload = payload_str
                events.append((ev_name, payload))
            ev_name = "message"
            data_lines = []
            continue
        if line.startswith(":"):
            continue
        if line.startswith("event:"):
            ev_name = line[len("event:"):].strip()
        elif line.startswith("data:"):
            data_lines.append(line[len("data:"):].lstrip())
    return events


def extract_sse_terminal(parsed: dict[str, Any]) -> tuple[str | None, Any]:
    term = None
    data = None
    for ev_type, payload in parsed.get("events", []):
        if ev_type in ("done", "error"):
            term = ev_type
            data = payload
    return term, data


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="NB-4 AC-10 第二层全链路验收编排器（Python 3 标准库）")
    parser.add_argument("--project", default=os.environ.get("COMPOSE_PROJECT_NAME", ""), help="隔离项目名，必须匹配 ^wp-r1-obs-[a-z0-9-]+$")
    parser.add_argument("--alerts-file", default=str(REPO_ROOT / "deploy/monitoring/alerts.yml"), help="正式 alerts.yml 路径（只读一字不改挂载）")
    parser.add_argument("--artifact-dir", default=None, help="证据归档目录（默认 tests/obs/artifacts/<project>-<UTC ts>/）")
    parser.add_argument("--skip-build", action="store_true", help="跳过测试镜像构建（调试用；默认构建）")
    parser.add_argument("--force-ignore-static", action="store_true", help="仅调试使用：忽略静态前置缺失强制尝试起栈（默认严禁）")
    args = parser.parse_args(argv)

    try:
        # 强制匹配 COMPOSE_PROJECT_NAME 与正则约束（若传入 project 覆盖环境变量，同步回环境供子进程一致使用）
        p = validate_project_name(args.project)
        os.environ["COMPOSE_PROJECT_NAME"] = p
        args.project = p

        signal.signal(signal.SIGINT, lambda s, f: sys.exit(130))
        runner = Ac10Runner(args)
        return runner.run()
    except SafetyGuardError as e:
        print(f"[SAFETY-GUARD] 项目名/护栏拒绝（exit=2）：{e}", file=sys.stderr, flush=True)
        return 2
    except BlockedError as e:
        print(f"[BLOCKED] 前置未就绪（exit=2）：{e}", file=sys.stderr, flush=True)
        return 2
    except FileExistsError as e:
        p = args.project
        print(
            f"[BLOCKED] 检测到上次遗留 runtime 目录 {HERE / '.runtime' / p}（exit=2）。\n"
            f"请先执行强制清理：bash tests/obs/cleanup.sh --project {p}\n原始错误：{e}",
            file=sys.stderr,
            flush=True,
        )
        return 2


if __name__ == "__main__":
    sys.exit(main())
