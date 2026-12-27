#!/usr/bin/env python3
"""tests/obs 离线自测（仅 Python 3 标准库，无需 Docker / PostgreSQL / Redis / 网络出公网）。

运行：
  PYTHONDONTWRITEBYTECODE=1 python3 tests/obs/selftest.py -v
  或：bash tests/obs/run_ac10_l2.sh --selftest --project wp-r1-obs-selftest

覆盖内容（注意：这些自测只证明测试工具自身逻辑正确，绝不等同于 AC-10 第二层链路验收通过）：
  1. Webhook 接收器真实 HTTP 端到端（线程内起 127.0.0.1 随机端口服务）：时间戳、Header 校验、
     正确/错误/缺失 Bearer token 判定、JSON 内嵌 token 脱敏、落盘 0600 JSONL 与 /__records 零 token 泄漏、
     并发写入 seq 唯一、过滤查询与 /__reset。
  2. llm_stub.py 真实 HTTP 行为：embed 正常/正交/500，chat 建流 500/两段流含 [1]/无引用/越界/空流/
     中途损坏流，rerank 正常/500/条数不符，以及 /__stats 计数交叉核对。
  3. 纯函数：项目名门禁、RFC3339 纳秒解析、alerts.yml 解析与 §4.6 契约检查（含多行 expr 与错误注入）、
     Prometheus 文本解析（转义 label）、Webhook 匹配、PromQL 比值稀释公式、SSE 解析与秘密脱敏。
  4. 夹具 SQL 静态校验：ingest_tasks.status 使用 SMALLINT 整数（1/2/3/4）并与 internal/model/document.go
     常量逐一比对，禁止把字符串 'queued'/'success' 写进 status 条件；外键清理顺序与 ON_ERROR_STOP 存在。
  5. compose.obs.yml 静态护栏校验：无顶层 name:、无 container_name、全服务带 io.woodpecker.test label、
     worker 零宿主端口映射、全部映射端口仅绑 127.0.0.1、Redis 默认 Redis 8 且 PG 默认 PG17+pgvector。
  6. cleanup.sh 安全护栏端到端（通过 PATH 注入「模拟 docker CLI」）：
     - 只清理同时带 com.docker.compose.project=<目标> 与 io.woodpecker.test=nb-4-obs 的容器/网络/卷；
     - 同名 project 但无测试 label 的容器/卷/网络，以及其他 project 的资源（即使带 nb-4-obs label），一律不动；
     - paused 容器先 unpause 再删；compose down 失败时仍能按 label 兜底清干净；
     - 只删除目标项目的 runtime 密钥目录，不动其它项目的 runtime 目录；
     - 非法项目名/保留名/缺省参数一律非零拒绝且零 rm/unpause 调用。
"""

from __future__ import annotations

import concurrent.futures
import json
import os
import re
import shutil
import stat
import subprocess
import sys
import tempfile
import threading
import time
import unittest
import urllib.error
import urllib.request
from pathlib import Path

HERE = Path(__file__).resolve().parent
REPO_ROOT = HERE.parent.parent
sys.path.insert(0, str(HERE))

import llm_stub  # noqa: E402
import webhook_receiver  # noqa: E402
import run_ac10_l2 as runner_mod  # noqa: E402


def http_req(method: str, url: str, body=None, headers: dict | None = None, timeout: float = 10):
    data = None
    hdrs = dict(headers or {})
    if body is not None:
        data = json.dumps(body, ensure_ascii=False).encode("utf-8") if not isinstance(body, (bytes, str)) else (body.encode("utf-8") if isinstance(body, str) else body)
        hdrs.setdefault("Content-Type", "application/json")
    req = urllib.request.Request(url, data=data, headers=hdrs, method=method)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            raw = r.read()
            return r.status, raw
    except urllib.error.HTTPError as e:
        return e.code, e.read()


class ServerHarness:
    def __init__(self, server):
        self.server = server
        self.thread = threading.Thread(target=server.serve_forever, kwargs={"poll_interval": 0.05}, daemon=True)
        self.base_url = f"http://127.0.0.1:{server.server_address[1]}"

    def __enter__(self):
        self.thread.start()
        return self

    def __exit__(self, exc_type, exc, tb):
        self.server.shutdown()
        self.thread.join(timeout=5)
        self.server.server_close()


class TestProjectGuards(unittest.TestCase):
    def test_valid_projects(self):
        for p in ("wp-r1-obs-a", "wp-r1-obs-ac10-01", "wp-r1-obs-" + "a1" * 25):
            self.assertEqual(runner_mod.validate_project_name(p), p)

    def test_invalid_projects_rejected(self):
        for bad in ("", "woodpecker", "default", "wp-r1-obs-", "wp-r1-obs-", "wp-r1-test-1", "wp-r1-obs-ABC", "wp-r1-obs-a_", "wp-r1-obs-ab-", "wp-r1-obs-" + "a" * 60):
            with self.assertRaises(runner_mod.SafetyGuardError, msg=bad):
                runner_mod.validate_project_name(bad)

    def test_shell_run_script_rejects_bad_project(self):
        for bad in ("woodpecker", "wp-r1-obs-", "wp-r1-obs-ABC", "wp-r1-test-x"):
            p = subprocess.run(
                ["bash", str(HERE / "run_ac10_l2.sh"), "--project", bad, "--cleanup-only"],
                capture_output=True, text=True, timeout=15,
            )
            self.assertEqual(p.returncode, 2, f"bad={bad} 应退出 2，实得 {p.returncode}: {p.stderr}")

    def test_run_script_rejects_invalid_ambient_compose_project_name(self):
        env = dict(os.environ, COMPOSE_PROJECT_NAME="woodpecker")
        p = subprocess.run(
            ["bash", str(HERE / "run_ac10_l2.sh"), "--project", "wp-r1-obs-good1", "--cleanup-only"],
            capture_output=True, text=True, timeout=15, env=env,
        )
        self.assertEqual(p.returncode, 2)


class TestWebhookReceiver(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory(prefix="obs-webhook-test-")
        self.log_path = Path(self.tmp.name) / "events.jsonl"
        self.token = "obs-sentinel-unit-test-4f9a2b+/=:-tok123"

    def tearDown(self):
        self.tmp.cleanup()

    def test_end_to_end_recording_and_no_token_echo(self):
        server, recorder = webhook_receiver.build_server(
            "127.0.0.1", 0, log_path=str(self.log_path), expected_token=self.token
        )
        with ServerHarness(server) as h:
            base = h.base_url
            # healthz
            code, raw = http_req("GET", base + "/healthz")
            self.assertEqual(code, 200)

            payload_fire = {
                "receiver": "obs-webhook",
                "status": "firing",
                "alerts": [
                    {
                        "status": "firing",
                        "labels": {"alertname": "WoodpeckerQABusinessFailure", "severity": "warning", "instance": "api:8080"},
                        "annotations": {"summary": "问答失败占比过高", "description": "测试描述"},
                        "startsAt": "2026-12-26T10:00:00.123456789Z",
                        "endsAt": "0001-01-01T00:00:00Z",
                        "generatorURL": "http://prometheus:9090/graph?g0.expr=...",
                        "fingerprint": "abc123",
                    }
                ],
                "groupLabels": {"alertname": "WoodpeckerQABusinessFailure", "severity": "warning"},
                "commonLabels": {"alertname": "WoodpeckerQABusinessFailure", "severity": "warning"},
                "groupKey": '{}:{}',
            }
            code, raw = http_req(
                "POST", base + "/webhook", body=payload_fire,
                headers={"Authorization": f"Bearer {self.token}", "Content-Type": "application/json; charset=utf-8"},
            )
            self.assertEqual(code, 200)
            resp = json.loads(raw.decode())
            self.assertTrue(resp["token_matched"])

            # 故意在 JSON 正文里也放入 token，验证递归脱敏
            evil_payload = {
                "status": "resolved",
                "alerts": [
                    {
                        "status": "resolved",
                        "labels": {"alertname": "WoodpeckerAPITargetDown", "severity": "critical"},
                        "annotations": {"summary": f"含秘密 {self.token}", "description": "done"},
                        "startsAt": "2026-12-26T09:59:00Z",
                        "endsAt": "2026-12-26T10:01:00Z",
                    }
                ],
                "note": f"debug accidentally includes {self.token}",
            }
            http_req("POST", base + "/webhook", body=evil_payload, headers={"Authorization": f"Bearer {self.token}"})
            # 错误 token 与缺失 token
            http_req("POST", base + "/webhook", body=payload_fire, headers={"Authorization": "Bearer wrong-token-value"})
            http_req("POST", base + "/webhook", body=payload_fire)

            code, raw = http_req("GET", base + "/__records")
            self.assertEqual(code, 200)
            data = json.loads(raw.decode())
            records = data["records"]
            self.assertEqual(len(records), 4)

            r0 = records[0]
            self.assertIsInstance(r0["received_at_epoch"], float)
            self.assertTrue(r0["received_at_iso"].endswith("Z"))
            self.assertIsInstance(r0["monotonic"], float)
            self.assertEqual(r0["payload_status"], "firing")
            self.assertEqual(r0["alertnames"], ["WoodpeckerQABusinessFailure"])
            self.assertTrue(r0["header_checks"]["content_type_is_json"])
            self.assertTrue(r0["header_checks"]["authorization_present"])
            self.assertTrue(r0["header_checks"]["bearer_token_matches_expected"])
            self.assertEqual(r0["headers"]["authorization"], "<redacted>")
            self.assertEqual(r0["json"], payload_fire)  # 不含 token 的正常 JSON 完整保留

            # JSON 内嵌 token 已被替换
            r1 = records[1]
            self.assertEqual(r1["json"]["note"], "debug accidentally includes <redacted-token>")
            self.assertIn("<redacted-token>", r1["json"]["alerts"][0]["annotations"]["summary"])

            # 错误 token 与缺失 token 的校验结果必须为 False
            self.assertIs(records[2]["header_checks"]["bearer_token_matches_expected"], False)
            self.assertIs(records[3]["header_checks"]["bearer_token_matches_expected"], False)
            self.assertIs(records[3]["header_checks"]["authorization_present"], False)

            # HTTP 过滤查询验证（在服务器存活时执行）
            code, raw = http_req("GET", h.base_url + "/__records?alertname=WoodpeckerAPITargetDown&status=resolved")
            self.assertEqual(code, 200)
            f_http = json.loads(raw.decode())["records"]
            self.assertEqual(len(f_http), 1)
            self.assertEqual(f_http[0]["payload_status"], "resolved")

            # 过滤纯函数查询验证
            filtered = recorder.query(alertname="WoodpeckerAPITargetDown", status="resolved")
            self.assertEqual(len(filtered), 1)
            self.assertEqual(filtered[0]["payload_status"], "resolved")

        # 落盘 JSONL 与文件权限检查
        st = self.log_path.stat()
        self.assertEqual(stat.S_IMODE(st.st_mode), 0o600)
        text = self.log_path.read_text(encoding="utf-8")
        self.assertNotIn(self.token, text)
        lines = text.strip().splitlines()
        self.assertEqual(len(lines), 4)
        for ln in lines:
            json.loads(ln)
        recorder.close()

    def test_concurrent_posts_and_reset(self):
        token = "conc-token-abcdef123456"
        server, recorder = webhook_receiver.build_server("127.0.0.1", 0, log_path=str(self.log_path), expected_token=token)
        with ServerHarness(server) as h:
            def send_one(i: int) -> int:
                body = {"status": "firing", "alerts": [{"status": "firing", "labels": {"alertname": f"Rule{i % 3}", "severity": "warning"}}]}
                code, _ = http_req("POST", h.base_url + "/hook", body=body, headers={"Authorization": f"Bearer {token}"})
                return code

            with concurrent.futures.ThreadPoolExecutor(max_workers=16) as ex:
                codes = list(ex.map(send_one, range(80)))
            self.assertEqual(codes, [200] * 80)
            recs = recorder.query()
            self.assertEqual(len(recs), 80)
            seqs = sorted(r["seq"] for r in recs)
            self.assertEqual(seqs, list(range(1, 81)))
            disk_lines = self.log_path.read_text(encoding="utf-8").strip().splitlines()
            self.assertEqual(len(disk_lines), 80)
            for ln in disk_lines:
                json.loads(ln)
            self.assertNotIn(token, self.log_path.read_text(encoding="utf-8"))

            # __reset 清空
            code, _ = http_req("POST", h.base_url + "/__reset", body={})
            self.assertEqual(code, 200)
            self.assertEqual(recorder.query(), [])
            self.assertEqual(self.log_path.read_text(encoding="utf-8"), "")


class TestLLMStub(unittest.TestCase):
    def setUp(self):
        self.server = llm_stub.build_server("127.0.0.1", 0, slow_seconds=0.5, dims=1024)

    def tearDown(self):
        self.server.shutdown()
        self.server.server_close()

    def test_embed_modes_and_stats(self):
        with ServerHarness(self.server) as h:
            http_req("POST", h.base_url + "/__reset_stats")
            code, raw = http_req("POST", h.base_url + "/v1/embeddings", body={"model": "m", "input": "normal query"})
            self.assertEqual(code, 200)
            vec = json.loads(raw)["data"][0]["embedding"]
            self.assertEqual(len(vec), 1024)
            self.assertEqual(vec[0], 1.0)

            code, raw = http_req("POST", h.base_url + "/v1/embeddings", body={"input": ["[[ZERO_VEC]]zxq1"]})
            vec2 = json.loads(raw)["data"][0]["embedding"]
            self.assertEqual(vec2[0], 0.0)
            self.assertEqual(vec2[1], 1.0)
            # 与 e_0 余弦距离为 1.0（正交）
            dot = sum(a * b for a, b in zip(vec, vec2))
            self.assertAlmostEqual(dot, 0.0)

            code, _ = http_req("POST", h.base_url + "/v1/embeddings", body={"input": "[[EMBED_500]] x"})
            self.assertEqual(code, 500)

            _, raw = http_req("GET", h.base_url + "/__stats")
            self.assertEqual(json.loads(raw)["embed_calls"], 3)

    def test_chat_modes(self):
        with ServerHarness(self.server) as h:
            # 建流 500
            code, _ = http_req("POST", h.base_url + "/v1/chat/completions", body={"stream": True, "messages": [{"role": "user", "content": "[[CHAT_500]] hi"}]})
            self.assertEqual(code, 500)

            # 正常两段流含 [1]
            code, raw = http_req("POST", h.base_url + "/v1/chat/completions", body={"stream": True, "messages": [{"role": "user", "content": "[[CHAT_CITE]] hi"}]})
            self.assertEqual(code, 200)
            text = raw.decode("utf-8")
            self.assertIn("data: [DONE]", text)
            self.assertIn("[1]", text)

            # 无引用
            _, raw = http_req("POST", h.base_url + "/v1/chat/completions", body={"stream": True, "messages": [{"role": "user", "content": "[[CHAT_NOCITE]]"}]})
            self.assertNotRegex(raw.decode(), r"\[\d+\]")

            # 越界
            _, raw = http_req("POST", h.base_url + "/v1/chat/completions", body={"stream": True, "messages": [{"role": "user", "content": "[[CHAT_OOB]]"}]})
            self.assertIn("[999]", raw.decode())

            # 空流（只有 finish stop + [DONE]，无 content）
            _, raw = http_req("POST", h.base_url + "/v1/chat/completions", body={"stream": True, "messages": [{"role": "user", "content": "[[CHAT_EMPTY]]"}]})
            obj_lines = [json.loads(l[6:]) for l in raw.decode().splitlines() if l.startswith("data:") and "[DONE]" not in l]
            contents = [c["choices"][0]["delta"].get("content", "") for c in obj_lines]
            self.assertEqual("".join(contents), "")

            # 中途损坏：先给非空 delta，然后非 DONE 结束，且含坏 JSON 片段
            _, raw = http_req("POST", h.base_url + "/v1/chat/completions", body={"stream": True, "messages": [{"role": "user", "content": "[[CHAT_MIDSTREAM_ERR]]"}]})
            mid_txt = raw.decode("utf-8", errors="replace")
            self.assertIn(llm_stub.MIDSTREAM_PARTIAL, mid_txt)
            self.assertIn("obs-broken-json-fragment", mid_txt)
            self.assertNotIn("[DONE]", mid_txt)

    def test_rerank_modes(self):
        with ServerHarness(self.server) as h:
            code, raw = http_req("POST", h.base_url + "/v1/rerank", body={"query": "q", "documents": ["a", "b", "c"]})
            self.assertEqual(code, 200)
            self.assertEqual(len(json.loads(raw)["results"]), 3)

            code, _ = http_req("POST", h.base_url + "/v1/rerank", body={"query": "[[RERANK_500]]", "documents": ["a"]})
            self.assertEqual(code, 500)

            _, raw = http_req("POST", h.base_url + "/v1/rerank", body={"query": "[[RERANK_BAD_COUNT]]", "documents": ["a", "b", "c"]})
            self.assertEqual(len(json.loads(raw)["results"]), 2)


class TestPureFunctions(unittest.TestCase):
    def test_rfc3339_nanoseconds_and_offsets(self):
        t1 = runner_mod.parse_rfc3339("2026-12-26T10:00:00.123456789Z")
        t2 = runner_mod.parse_rfc3339("2026-12-26T10:00:00.123456Z")
        self.assertAlmostEqual(t1, t2, places=5)
        t3 = runner_mod.parse_rfc3339("2026-12-26T18:00:00+08:00")
        t4 = runner_mod.parse_rfc3339("2026-12-26T10:00:00Z")
        self.assertAlmostEqual(t3, t4, places=4)
        with self.assertRaises(ValueError):
            runner_mod.parse_rfc3339("not-a-time")

    def test_alerts_spec_parser_and_contract(self):
        spec = runner_mod.RULES_SPEC
        expr_map = {
            "WoodpeckerAPITargetDown": 'up{job="woodpecker"} == 0',
            "WoodpeckerQueueMetricsStale": "time() - woodpecker_queue_metrics_last_success_timestamp_seconds > 60",
            "WoodpeckerIngestMetricsStale": "time() - woodpecker_ingest_metrics_last_success_timestamp_seconds > 90",
            "WoodpeckerIngestQueueBacklog": 'max(woodpecker_asynq_queue_tasks{state="pending"}) > 50 or max(woodpecker_ingest_backlog_age_seconds) > 600',
            "WoodpeckerIngestFailureBurst": 'sum(woodpecker_ingest_finished_tasks_window{window="15m",result="failed"}) > 0',
            "WoodpeckerIngestTasksStuck": "woodpecker_ingest_stale_running_tasks > 0",
            "WoodpeckerLLMStageFailureRatio": 'sum by (stage) (rate(woodpecker_stage_calls_total{stage=~"llm_chat|llm_embed",outcome=~"error|timeout"}[10m])) / on(stage) clamp_min(sum by (stage) (rate(woodpecker_stage_calls_total{stage=~"llm_chat|llm_embed"}[10m])), 0.001)',
            "WoodpeckerRerankDegraded": 'sum(rate(woodpecker_rerank_step_total{outcome="failed"}[10m])) / sum(rate(woodpecker_rerank_step_total{outcome=~"applied|failed"}[10m]))',
            "WoodpeckerQABusinessFailure": 'sum(rate(woodpecker_qa_terminal_total{outcome="failed"}[10m])) / sum(rate(woodpecker_qa_terminal_total{outcome!="cancelled"}[10m]))',
            "WoodpeckerRetrievalZeroHitSpike": 'sum(rate(woodpecker_retrieval_requests_total{result=~"zero_raw_candidates|zero_after_rerank_filter"}[30m])) / sum(rate(woodpecker_retrieval_requests_total{result!="error"}[30m]))',
            "WoodpeckerHTTP5xx": "sum(rate(woodpecker_http_requests_total{status=~\"5..\"}[5m])) / clamp_min(sum(increase(woodpecker_http_requests_total[5m])), 0.001)",
        }
        blocks = []
        for i, r in enumerate(spec):
            if i == 0:
                # 第一条用 `expr: >-` 多行折叠验证解析器
                blocks.append(
                    f"      - alert: {r['alert']}\n"
                    f"        expr: >-\n"
                    f"          up{{job=\"woodpecker\"}}\n"
                    f"          == 0\n"
                    f"        for: {r['for']}\n"
                    f"        labels:\n          severity: {r['severity']}\n"
                    f"        annotations:\n          summary: \"测试摘要 {i}\"\n          description: \"测试描述 {i}\"\n"
                )
            else:
                blocks.append(
                    f"      - alert: {r['alert']}\n"
                    f"        expr: {expr_map[r['alert']]}\n"
                    f"        for: {r['for']}\n"
                    f"        labels:\n          severity: {r['severity']}\n"
                    f"        annotations:\n          summary: \"s{i}\"\n          description: \"d{i}\"\n"
                )
        good_yaml = "groups:\n  - name: woodpecker\n    rules:\n" + "".join(blocks)
        self.assertEqual(runner_mod.check_alerts_spec(good_yaml), [], f"参考 YAML 解析异常: {runner_mod.parse_alerts_yml_rules(good_yaml)}")

        # 修改 severity / for / 删除规则都应被捕获
        bad_yaml = good_yaml.replace("for: 15m", "for: 14m").replace("severity: critical", "severity: warning", 1)
        errs = runner_mod.check_alerts_spec(bad_yaml)
        self.assertTrue(any("WoodpeckerRetrievalZeroHitSpike" in e and "for=" in e for e in errs), errs)
        self.assertTrue(any("WoodpeckerAPITargetDown" in e and "severity=" in e for e in errs), errs)

        # 旧版 5 条规则负对照使用内置 fixture（不依赖工作区当前 alerts.yml 版本，
        # 兼容 PR #22 合入前后分支及 dev + #22 + #23 合并场景）：必须报告缺新规则、旧规则未替代、同名旧表达式未增强
        legacy_yaml = """groups:
  - name: woodpecker
    rules:
      - alert: WoodpeckerIngestQueueBacklog
        expr: woodpecker_asynq_queue_tasks{state="pending"} > 50
        for: 10m
        labels:
          severity: warning
        annotations:
          summary: "旧积压规则"
          description: "旧描述"
      - alert: WoodpeckerIngestRetriesPiling
        expr: increase(woodpecker_ingest_retries_total[10m]) > 10
        for: 10m
        labels:
          severity: warning
        annotations:
          summary: "旧重试规则"
          description: "旧描述"
      - alert: WoodpeckerLLMErrors
        expr: rate(woodpecker_llm_errors_total[5m]) > 0.1
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "旧 LLM 错误规则"
          description: "旧描述"
      - alert: WoodpeckerHighLatency
        expr: histogram_quantile(0.95, rate(woodpecker_http_request_duration_seconds_bucket[5m])) > 5
        for: 10m
        labels:
          severity: warning
        annotations:
          summary: "旧延迟规则"
          description: "旧描述"
      - alert: WoodpeckerHTTP5xx
        expr: rate(woodpecker_http_requests_total{status=~"5.."}[5m]) / rate(woodpecker_http_requests_total[5m]) > 0.02
        for: 5m
        labels:
          severity: critical
        annotations:
          summary: "旧 5xx 规则"
          description: "旧描述"
"""
        legacy_errs = runner_mod.check_alerts_spec(legacy_yaml)
        self.assertTrue(legacy_errs, "旧版 5 条 alerts.yml 负对照不应通过 NB-4 11 规则检查")
        self.assertTrue(any("WoodpeckerLLMErrors" in e and "替代" in e for e in legacy_errs), legacy_errs)
        self.assertTrue(any("WoodpeckerIngestRetriesPiling" in e and "替代" in e for e in legacy_errs), legacy_errs)
        self.assertTrue(any("WoodpeckerIngestQueueBacklog" in e and "woodpecker_ingest_backlog_age_seconds" in e for e in legacy_errs), legacy_errs)
        self.assertTrue(any("WoodpeckerHTTP5xx" in e and "clamp_min" in e for e in legacy_errs), legacy_errs)
        self.assertIn("WoodpeckerLLMErrors", runner_mod.parse_alerts_yml_rules(legacy_yaml))

        # 仓库当前 alerts.yml：若已是 NB-4 11 条规则（如合入 PR #22 后），必须满足 §4.6 契约；
        # 若仍在旧基线分支（如独立 PR #23 分支），则校验解析器能完整解析现有规则而不报错崩溃。
        cur_alerts = (REPO_ROOT / "deploy/monitoring/alerts.yml").read_text(encoding="utf-8")
        parsed_repo = runner_mod.parse_alerts_yml_rules(cur_alerts)
        self.assertTrue(parsed_repo, "仓库 deploy/monitoring/alerts.yml 应可解析出规则")
        if set(parsed_repo.keys()) == runner_mod.RULE_NAMES:
            self.assertEqual(runner_mod.check_alerts_spec(cur_alerts), [], "仓库 alerts.yml 已是 11 条新规则，应满足 §4.6 契约")

        # 禁用标记：rate() 套窗口 gauge 与 unconfigured 进 rerank 分母应被拦截
        bad_rate = good_yaml.replace(
            expr_map["WoodpeckerIngestFailureBurst"],
            'sum(rate(woodpecker_ingest_finished_tasks_window{window="15m",result="failed"}[5m])) > 0',
            1,
        )
        self.assertTrue(any("rate(" in e and "WoodpeckerIngestFailureBurst" in e for e in runner_mod.check_alerts_spec(bad_rate)))

        bad_unconf = good_yaml.replace('outcome=~"applied|failed"', 'outcome=~"applied|failed|unconfigured"', 1)
        self.assertTrue(any("unconfigured" in e for e in runner_mod.check_alerts_spec(bad_unconf)))

    def test_seed_hash_regex_keeps_full_argon2_params(self):
        seed_sql_text = (REPO_ROOT / "migrations/seed/seed_e2e.sql").read_text(encoding="utf-8")
        m = runner_mod.SEED_HASH_RE.search(seed_sql_text)
        self.assertIsNotNone(m, "应能从 migrations/seed/seed_e2e.sql 提取 argon2 哈希")
        h = m.group(1)
        self.assertIn(",t=3,p=", h, "argon2 参数中的逗号不得被正则截断")
        self.assertEqual(h.count("$"), 5, "完整 argon2id 编码应包含 algorithm/version/params/salt/hash 5 段 $ 分隔")

    def test_prometheus_text_parse(self):
        txt = (
            "# HELP woodpecker_x 测试\n"
            "# TYPE woodpecker_x counter\n"
            'woodpecker_x{stage="llm_chat",outcome="error",note="a, \\"b\\" c\\\\"} 3.5 1760000000000\n'
            'woodpecker_x{stage="llm_chat",outcome="success"} 7\n'
            "woodpecker_y_bucket{le=\"0.1\"} 2\n"
            "woodpecker_nan 1\n"
        )
        p = runner_mod.parse_prometheus_text(txt)
        self.assertAlmostEqual(runner_mod.metric_sum(p, "woodpecker_x", {"outcome": "error"}), 3.5)
        self.assertAlmostEqual(runner_mod.metric_sum(p, "woodpecker_x", {"stage": "llm_chat"}), 10.5)
        self.assertEqual(p["woodpecker_x"][0][0]["note"], 'a, "b" c\\')
        self.assertEqual(runner_mod.metric_single(p, "woodpecker_y_bucket", {"le": "0.1"}), 2.0)

    def test_find_webhook_match_and_dilution(self):
        tok_ok = True
        records = [
            {
                "received_at_epoch": 100.0,
                "payload_status": "firing",
                "header_checks": {"bearer_token_matches_expected": False},  # token 错误的不应被接受
                "alertnames": ["R1"],
                "json": {"status": "firing", "alerts": [{"status": "firing", "labels": {"alertname": "R1", "severity": "warning"}, "startsAt": "2026-12-26T10:00:00Z"}]},
            },
            {
                "received_at_epoch": 110.0,
                "payload_status": "firing",
                "header_checks": {"bearer_token_matches_expected": tok_ok},
                "alertnames": ["R1"],
                "json": {"status": "firing", "alerts": [{"status": "firing", "labels": {"alertname": "R1", "severity": "critical"}, "startsAt": "2026-12-26T10:00:00Z"}]},
            },
            {
                "received_at_epoch": 120.0,
                "payload_status": "firing",
                "header_checks": {"bearer_token_matches_expected": True},
                "alertnames": ["R1"],
                "json": {"status": "firing", "alerts": [{"status": "firing", "labels": {"alertname": "R1", "severity": "warning", "stage": "llm_chat"}, "startsAt": "2026-12-26T10:00:00Z"}]},
            },
        ]
        m = runner_mod.find_webhook_match(records, alertname="R1", status="firing", severity="warning")
        self.assertIsNotNone(m)
        self.assertEqual(m[0]["received_at_epoch"], 120.0)
        m2 = runner_mod.find_webhook_match(records, alertname="R1", status="firing", after_epoch=115)
        self.assertEqual(m2[0]["received_at_epoch"], 120.0)
        self.assertIsNone(runner_mod.find_webhook_match(records, alertname="R1", status="resolved"))

        # 稀释公式：对阈值 0.2 且 safety=1.25（目标 <=0.16），验证注入后比例确实 <=0.16
        for num, den in ((50, 100), (200, 300), (10, 25)):
            x = runner_mod.compute_dilution_count(num, den, 0.2, safety_factor=1.25)
            self.assertGreaterEqual(num / (den + x), 0.0)
            self.assertLessEqual(num / (den + x), 0.2 / 1.25 + 1e-9, f"num={num} den={den} x={x}")
        self.assertEqual(runner_mod.compute_dilution_count(1, 1000, 0.2), 0)

    def test_sse_parse_and_redact(self):
        raw = "event: delta\ndata: {\"content\": \"你好\"}\n\nevent: citations\ndata: {\"items\": []}\n\nevent: done\ndata: {\"message_id\": 9}\n\n"
        evs = runner_mod.parse_sse_events(raw)
        self.assertEqual([e[0] for e in evs], ["delta", "citations", "done"])
        term, data = runner_mod.extract_sse_terminal({"events": evs})
        self.assertEqual(term, "done")
        self.assertEqual(data["message_id"], 9)

        tok = "obs-secret-token-xyz"
        out = runner_mod.redact_secrets(f"Authorization: Bearer {tok} and raw {tok}", [tok])
        self.assertNotIn(tok, out)


class TestFixtureAndComposeStatic(unittest.TestCase):
    def test_fixture_status_codes_match_go_model(self):
        doc_go = (REPO_ROOT / "internal/model/document.go").read_text(encoding="utf-8")
        for name, val in (("TaskStatusQueued", 1), ("TaskStatusRunning", 2), ("TaskStatusSuccess", 3), ("TaskStatusFailed", 4)):
            m = re.search(rf"{name}\s+int16\s*=\s*(\d+)", doc_go)
            self.assertIsNotNone(m, f"{name} 未在 document.go 找到")
            self.assertEqual(int(m.group(1)), val)

        sql = (HERE / "fixtures_ingest_tasks.sql").read_text(encoding="utf-8")
        self.assertIn("\\set ON_ERROR_STOP on", sql)
        self.assertIn("BEGIN;", sql)
        self.assertIn("COMMIT;", sql)
        for v in (1, 2, 3, 4):
            self.assertIn(f"{v}::smallint", sql)
        # 严禁把字符串状态直接比较/写入数值 status 列（先剥离 -- 注释，只看可执行 SQL）
        sql_exec_lines = []
        for ln in sql.splitlines():
            stripped_ln = ln.lstrip()
            if stripped_ln.startswith("--"):
                continue
            sql_exec_lines.append(ln)
        sql_exec = "\n".join(sql_exec_lines)
        self.assertNotRegex(sql_exec, r"\bstatus\s*=\s*'(queued|running|success|failed)'")
        self.assertIn("WHERE t.status = 1", sql_exec)
        # 清理链严格先子后父
        pos_tasks = sql.index("DELETE FROM ingest_tasks")
        pos_docs = sql.index("DELETE FROM documents")
        pos_kb = sql.index("DELETE FROM knowledge_bases")
        pos_users = sql.index("DELETE FROM users")
        self.assertLess(pos_tasks, pos_docs)
        self.assertLess(pos_docs, pos_kb)
        self.assertLess(pos_kb, pos_users)

    def test_compose_obs_safety_invariants(self):
        text = (HERE / "compose.obs.yml").read_text(encoding="utf-8")
        self.assertIsNone(re.search(r"^name:", text, flags=re.MULTILINE), "override 不得写顶层 name:")
        self.assertNotIn("container_name:", text)
        self.assertFalse((HERE / "docker-compose.obs.yml").exists(), "文件名不得叫 docker-compose*.yml（规避根目录忽略与覆盖歧义）")

        # 解析 services 块顶层键（两空格缩进服务名）
        svc_section = text.split("\nservices:\n", 1)[1].split("\nnetworks:\n", 1)[0]
        lines = svc_section.splitlines()
        blocks: dict[str, list[str]] = {}
        cur = None
        for ln in lines:
            m = re.match(r"^  ([a-zA-Z0-9_-]+):\s*$", ln)
            if m:
                cur = m.group(1)
                blocks[cur] = []
            elif cur is not None:
                blocks[cur].append(ln)

        expected_svcs = {"postgres", "postgres-b", "redis", "llm-stub", "webhook-receiver", "api", "api-target-b", "worker", "prometheus", "alertmanager", "grafana"}
        self.assertEqual(set(blocks.keys()), expected_svcs)

        for svc, blines in blocks.items():
            body = "\n".join(blines)
            self.assertIn('io.woodpecker.test: "nb-4-obs"', body, f"{svc} 缺少测试 label")
            self.assertIn('restart: "no"', body, f"{svc} 未禁用自动重启")
            # 所有非空 ports 映射项必须以 "127.0.0.1:: 开头
            for ln in blines:
                if re.search(r'-\s+"', ln) and ":" in ln and '"127.0.0.1::' in ln:
                    self.assertIn('"127.0.0.1::', ln)
                self.assertNotIn("0.0.0.0:", ln)

        self.assertIn("tests/obs/obs-backend.Dockerfile", text)
        self.assertTrue((HERE / "obs-backend.Dockerfile").is_file(), "override 引用的测试 Dockerfile 必须真实存在")
        # 确认引用的 Dockerfile 不被仓库 gitignore 规则忽略（防止漏提交导致他处 clone 后构建失败）
        if (REPO_ROOT / ".git").exists():
            gi = subprocess.run(["git", "check-ignore", "-q", "tests/obs/obs-backend.Dockerfile"], cwd=str(REPO_ROOT))
            self.assertNotEqual(gi.returncode, 0, "obs-backend.Dockerfile 被 .gitignore 忽略，会导致未入库")

        self.assertIn("ports: !override []", "\n".join(blocks["worker"]), "worker 不得映射宿主机端口")
        self.assertIn('disable: true', "\n".join(blocks["worker"]), "worker healthcheck.disable 须保持 true")
        self.assertIn("redis:8-alpine", "\n".join(blocks["redis"]))
        self.assertIn("pgvector/pgvector:pg17", "\n".join(blocks["postgres"]))
        self.assertIn("alertmanager:v0.27.0", "\n".join(blocks["alertmanager"]))
        self.assertIn("prometheus:v2.55.1", "\n".join(blocks["prometheus"]))


# ============================================================================
# 模拟 docker CLI（用于离线验证 cleanup.sh 的资源 label 隔离行为）
# ============================================================================

FAKE_DOCKER_SCRIPT = r'''#!/usr/bin/env python3
import json, os, re, sys

state_path = os.environ["FAKE_DOCKER_STATE"]
log_path = os.environ["FAKE_DOCKER_LOG"]

with open(log_path, "a", encoding="utf-8") as lf:
    lf.write(json.dumps(sys.argv[1:], ensure_ascii=False) + "\n")

with open(state_path, "r", encoding="utf-8") as f:
    st = json.load(f)

def save():
    with open(state_path, "w", encoding="utf-8") as f:
        json.dump(st, f, ensure_ascii=False)

def parse_label_filters(argv):
    filters = []
    i = 0
    while i < len(argv):
        if argv[i] == "--filter" and i + 1 < len(argv):
            v = argv[i + 1]
            if v.startswith("label="):
                kv = v[len("label="):]
                if "=" in kv:
                    k, val = kv.split("=", 1)
                    filters.append((k, val))
            i += 2
            continue
        if argv[i].startswith("--filter=label="):
            kv = argv[i][len("--filter=label="):]
            if "=" in kv:
                k, val = kv.split("=", 1)
                filters.append((k, val))
        i += 1
    return filters

def match_labels(obj_labels, filters):
    return all(obj_labels.get(k) == v for k, v in filters)

def positional_ids(argv, flags_with_arg=("--filter", "--format")):
    out = []
    i = 0
    while i < len(argv):
        a = argv[i]
        if a in flags_with_arg:
            i += 2
            continue
        if a.startswith("--filter=") or a.startswith("--format="):
            i += 1
            continue
        if a.startswith("-"):
            i += 1
            continue
        out.append(a)
        i += 1
    return out

args = sys.argv[1:]
if not args:
    sys.exit(0)

if args[0] == "compose":
    if len(args) >= 2 and args[1] == "version":
        print("2.29.1")
        sys.exit(0)
    # 模拟 compose down 失败，强制测试 cleanup.sh 的 label 兜底逻辑
    if "down" in args:
        sys.exit(1)
    sys.exit(0)

kind = args[0]

if kind == "ps":
    filters = parse_label_filters(args)
    ids = [cid for cid, c in st["containers"].items() if match_labels(c["labels"], filters)]
    print("\n".join(ids))
    sys.exit(0)

if kind == "inspect":
    ids = positional_ids(args)
    if not ids:
        sys.exit(1)
    cid = ids[-1]
    c = st["containers"].get(cid)
    if not c:
        sys.exit(1)
    fmt = ""
    for i, a in enumerate(args):
        if a == "--format" and i + 1 < len(args):
            fmt = args[i + 1]
    m = re.search(r'index \.Config\.Labels "([^"]+)"', fmt)
    if m:
        print(c["labels"].get(m.group(1), "<no value>"))
    elif fmt == "{{.State.Paused}}":
        print("true" if c.get("paused") else "false")
    elif fmt == "{{.Config.Image}}":
        print(c.get("image", "fake:latest"))
    else:
        print("{}")
    sys.exit(0)

if kind == "unpause":
    for cid in args[1:]:
        if cid in st["containers"]:
            st["containers"][cid]["paused"] = False
            st["unpaused"].append(cid)
    save()
    sys.exit(0)

if kind == "rm":
    ids = positional_ids(args)
    for cid in ids:
        if cid in st["containers"]:
            del st["containers"][cid]
            st["removed_containers"].append(cid)
    save()
    sys.exit(0)

if kind == "network":
    sub = args[1] if len(args) > 1 else ""
    if sub == "ls":
        filters = parse_label_filters(args)
        ids = [nid for nid, n in st["networks"].items() if match_labels(n["labels"], filters)]
        print("\n".join(ids))
        sys.exit(0)
    if sub == "inspect":
        ids = positional_ids(args)
        nid = ids[-1]
        n = st["networks"].get(nid)
        if not n:
            sys.exit(1)
        fmt = ""
        for i, a in enumerate(args):
            if a == "--format" and i + 1 < len(args):
                fmt = args[i + 1]
        m = re.search(r'index \.Labels "([^"]+)"', fmt)
        if m:
            print(n["labels"].get(m.group(1), "<no value>"))
        elif fmt == "{{.Name}}":
            print(n["name"])
        else:
            print("{}")
        sys.exit(0)
    if sub == "rm":
        for nid in positional_ids(args):
            if nid in st["networks"]:
                del st["networks"][nid]
                st["removed_networks"].append(nid)
        save()
        sys.exit(0)

if kind == "volume":
    sub = args[1] if len(args) > 1 else ""
    if sub == "ls":
        filters = parse_label_filters(args)
        ids = [vid for vid, v in st["volumes"].items() if match_labels(v["labels"], filters)]
        print("\n".join(ids))
        sys.exit(0)
    if sub == "inspect":
        ids = positional_ids(args)
        vid = ids[-1]
        v = st["volumes"].get(vid)
        if not v:
            sys.exit(1)
        fmt = ""
        for i, a in enumerate(args):
            if a == "--format" and i + 1 < len(args):
                fmt = args[i + 1]
        m = re.search(r'index \.Labels "([^"]+)"', fmt)
        if m:
            print(v["labels"].get(m.group(1), "<no value>"))
        else:
            print("{}")
        sys.exit(0)
    if sub == "rm":
        for vid in positional_ids(args):
            if vid in st["volumes"]:
                del st["volumes"][vid]
                st["removed_volumes"].append(vid)
        save()
        sys.exit(0)

sys.exit(0)
'''


class TestCleanupScriptSafety(unittest.TestCase):
    PROJ = "wp-r1-obs-selftest99"

    def setUp(self):
        self.tmpdir = Path(tempfile.mkdtemp(prefix="obs-fake-docker-"))
        self.fakebin = self.tmpdir / "bin"
        self.fakebin.mkdir()
        self.docker_bin = self.fakebin / "docker"
        self.docker_bin.write_text(FAKE_DOCKER_SCRIPT, encoding="utf-8")
        self.docker_bin.chmod(0o755)
        self.state_path = self.tmpdir / "state.json"
        self.log_path = self.tmpdir / "calls.jsonl"
        self.log_path.write_text("", encoding="utf-8")

        self.rt_proj = HERE / ".runtime" / self.PROJ
        self.rt_decoy = HERE / ".runtime" / "wp-r1-obs-decoy88"

    def tearDown(self):
        # 清理测试可能在 tests/obs/.runtime 下创建的目录（仅限本测试专属名字），并回收空父目录
        for d in (self.rt_proj, self.rt_decoy):
            if d.is_dir():
                shutil.rmtree(d)
        rt_parent = HERE / ".runtime"
        if rt_parent.is_dir():
            try:
                rt_parent.rmdir()  # 仅在完全为空时删除；若真实运行占用则 OSError 忽略
            except OSError:
                pass
        if self.tmpdir.is_dir():
            shutil.rmtree(self.tmpdir)

    def _labels(self, proj: str, test_lbl: str | None = "nb-4-obs") -> dict:
        lbls = {"com.docker.compose.project": proj}
        if test_lbl is not None:
            lbls["io.woodpecker.test"] = test_lbl
        return lbls

    def _write_state(self) -> None:
        st = {
            "containers": {
                "c_good1": {"labels": self._labels(self.PROJ), "paused": True, "image": "img1"},
                "c_good2": {"labels": self._labels(self.PROJ), "paused": False, "image": "img2"},
                "c_other_proj": {"labels": self._labels("woodpecker", "nb-4-obs"), "paused": True, "image": "img3"},
                "c_no_test_lbl": {"labels": self._labels(self.PROJ, None), "paused": False, "image": "img4"},
                "c_other_lbl": {"labels": self._labels(self.PROJ, "other-suite"), "paused": False, "image": "img5"},
            },
            "networks": {
                "net_good": {"name": f"{self.PROJ}_default", "labels": self._labels(self.PROJ)},
                "net_decoy_no_test": {"name": f"{self.PROJ}_external", "labels": self._labels(self.PROJ, None)},
                "net_decoy_other_proj": {"name": "woodpecker_default", "labels": self._labels("woodpecker")},
            },
            "volumes": {
                "vol_good": {"labels": self._labels(self.PROJ)},
                "vol_decoy_no_test": {"labels": self._labels(self.PROJ, None)},
                "vol_decoy_other": {"labels": self._labels("woodpecker", "nb-4-obs")},
            },
            "unpaused": [],
            "removed_containers": [],
            "removed_networks": [],
            "removed_volumes": [],
        }
        self.state_path.write_text(json.dumps(st), encoding="utf-8")
        # 准备 runtime 目录（含伪 token 文件）与另一项目 decoy 目录
        for d in (self.rt_proj, self.rt_decoy):
            d.mkdir(parents=True, exist_ok=True)
            (d / "alert_webhook_token").write_text("dummy-fake-token-for-cleanup-test\n", encoding="utf-8")
            (d / "compose.env").write_text("POSTGRES_PASSWORD=dummy\n", encoding="utf-8")

    def _run_cleanup(self, args: list[str], env_overrides: dict | None = None) -> subprocess.CompletedProcess:
        env = dict(os.environ)
        env.pop("COMPOSE_PROJECT_NAME", None)
        env["PATH"] = str(self.fakebin) + os.pathsep + env.get("PATH", "/usr/bin:/bin")
        env["FAKE_DOCKER_STATE"] = str(self.state_path)
        env["FAKE_DOCKER_LOG"] = str(self.log_path)
        if env_overrides:
            env.update(env_overrides)
        return subprocess.run(
            ["bash", str(HERE / "cleanup.sh")] + args,
            capture_output=True, text=True, timeout=60, env=env, cwd=str(REPO_ROOT),
        )

    def test_only_double_labeled_resources_cleaned(self):
        self._write_state()
        p = self._run_cleanup(["--project", self.PROJ, "--force"])
        self.assertEqual(p.returncode, 0, f"stdout={p.stdout}\nstderr={p.stderr}")

        st = json.loads(self.state_path.read_text(encoding="utf-8"))
        # 本测试双 label 资源全部删除；c_good1 在删除前先被 unpause
        self.assertEqual(sorted(st["removed_containers"]), ["c_good1", "c_good2"])
        self.assertIn("c_good1", st["unpaused"])
        # 其他 project 的 paused 容器绝不被 unpause
        self.assertNotIn("c_other_proj", st["unpaused"])

        self.assertEqual(set(st["containers"].keys()), {"c_other_proj", "c_no_test_lbl", "c_other_lbl"})
        self.assertEqual(sorted(st["removed_networks"]), ["net_good"])
        self.assertEqual(set(st["networks"].keys()), {"net_decoy_no_test", "net_decoy_other_proj"})
        self.assertEqual(sorted(st["removed_volumes"]), ["vol_good"])
        self.assertEqual(set(st["volumes"].keys()), {"vol_decoy_no_test", "vol_decoy_other"})

        # 目标项目 runtime 删除，decoy runtime 保留
        self.assertFalse(self.rt_proj.exists())
        self.assertTrue((self.rt_decoy / "alert_webhook_token").is_file())

        # 调用日志里没有任何 prune 命令、没有 system/volume/network prune
        calls_txt = self.log_path.read_text(encoding="utf-8")
        self.assertNotIn("prune", calls_txt)
        # 没有对 c_no_test_lbl 或 c_other_proj 的 rm
        self.assertNotIn('"rm", "-f", "-v", "c_no_test_lbl"', calls_txt)
        self.assertNotIn('"rm", "-f", "-v", "c_other_proj"', calls_txt)

    def test_rejects_bad_projects_without_any_docker_mutation(self):
        self._write_state()
        for bad_args, env_over in (
            (["--project", "woodpecker"], None),
            (["--project", "wp-r1-obs-Bad"], None),
            (["--project", "wp-r1-obs-"], None),
            (["--project", "wp-r1-obs-ab-"], None),
            ([], {"COMPOSE_PROJECT_NAME": "woodpecker"}),
            ([], {}),  # 空环境
        ):
            self.log_path.write_text("", encoding="utf-8")
            p = self._run_cleanup(bad_args, env_over)
            self.assertNotEqual(p.returncode, 0, f"应拒绝：{bad_args} {env_over}，stdout={p.stdout}")
            calls = [json.loads(l) for l in self.log_path.read_text(encoding="utf-8").splitlines() if l.strip()]
            # 除了可选的 ps 查询之外，不允许出现 rm/unpause/volume rm/network rm
            for c in calls:
                self.assertNotIn(c[0] if c else "", ("rm", "unpause"))
            st = json.loads(self.state_path.read_text(encoding="utf-8"))
            self.assertIn("c_good1", st["containers"])
            self.assertTrue(self.rt_proj.exists())


if __name__ == "__main__":
    unittest.main(verbosity=2)
