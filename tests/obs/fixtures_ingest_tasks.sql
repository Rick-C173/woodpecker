-- ============================================================================
-- NB-4 ingest_tasks 夹具 SQL（PostgreSQL 17 专用；AC-07 与 AC-10 L2 共用）
-- ============================================================================
-- 【关键 schema 事实】ingest_tasks.status 是 SMALLINT 整数，不是字符串！
--   1 = queued（排队）    internal/model/document.go:43  TaskStatusQueued  = 1
--   2 = running（运行中） internal/model/document.go:44  TaskStatusRunning = 2
--   3 = success（成功）   internal/model/document.go:45  TaskStatusSuccess = 3
--   4 = failed（失败）    internal/model/document.go:46  TaskStatusFailed  = 4
-- 规格 §4.5 / AC-07 正文中的 `status=queued/success/failed/running` 是状态语义简写。
-- 被测采集器 SQL 与夹具 SQL 都必须使用整数（或 int16 绑定参数）：
--   若采集器直接写 status = 'success' 会报 invalid input syntax for type smallint。
--
-- 其它 schema 约束：
--   - ingest_tasks.document_id -> documents(id)，documents.kb_id -> knowledge_bases(id)，
--     documents.created_by / knowledge_bases.created_by -> users(id)（均无外键级联删 user）。
--   - 部分唯一索引 uq_ingest_tasks_running ON ingest_tasks(document_id) WHERE status IN (1,2)
--     要求每个 queued/running 任务使用不同 document_id —— 本夹具为每条任务各建 1 条独立 document。
--   - documents.type: 1=git 2=upload 3=url；夹具 document 设为 type=2, status=1（待处理），
--     且不写 Redis asynq 消息，因此在线 Worker 不会消费这些纯 DB 夹具任务。
--   - 防清扫器漂移：编排脚本在 worker 环境设 WORKER_ZOMBIE_SWEEP_MINUTES=0、
--     WORKER_QUEUED_TIMEOUT_MINUTES=120（20 分钟排队夹具远低于 120 分钟），
--     且在夹具测量期间绝不重启 worker（RecoverStartup 会按心跳把 stale running 置 failed）。
--
-- psql 变量（通过 psql -v key=value 传入）：
--   action                 : 'apply'（默认）或 'cleanup'
--   scenario               : 'ac07'（默认，严格对应 AC-07 数字）或 'ac10'（对应 AC-10 九规则并行）
--   marker                 : 本 run 唯一标记，只允许 ^[a-z0-9-]{1,24}$，决定夹具用户名 obsfix_<marker>
--   zombie_timeout_minutes : 被测 WORKER_ZOMBIE_TIMEOUT_MINUTES（默认 5）；
--                            stale running 的 heartbeat_at 设为超时阈值再往前 10 分钟（zmin*60+600 秒前）
--
-- 两个预设的预期结果（在干净独立 _test DB 上，窗口 gauge 期望值）：
--   scenario=ac07（对应 AC-07）：
--     woodpecker_ingest_finished_tasks_window{result="success"} = 5
--       （另有 2 条 finished_at 在 2 小时前的成功行作为窗口负对照，不得计入 15m 窗口）；
--     woodpecker_ingest_finished_tasks_window{result="failed"}  = 4；
--     woodpecker_ingest_stale_running_tasks = 1（精确等于满足条件行数）；
--     2 条 status=1（queued），最早一条 queued_at = created_at = 20 分钟前
--       → woodpecker_ingest_backlog_age_seconds ≈ 1200（误差窗 ≤90s）；
--     另一条 queued_at = created_at = 2 分钟前。
--   scenario=ac10（对应 AC-10 九规则并行造数）：
--     窗口 failed=4、success=2（4/6=66.7% >50% 且 failed>=3 → WoodpeckerIngestFailureBurst）；
--     另放 3 条 2 小时前的 failed 负对照（证明窗口 gauge 不累计窗口外失败，15m failed 仍为精确 4）；
--     1 条 stale running → WoodpeckerIngestTasksStuck；
--     2 条 queued（一条 20 分钟前，年龄 ≈1200s > 600s → WoodpeckerIngestQueueBacklog 年龄分支）。
--
-- action='cleanup'：按精确外键链只删除本 marker 的夹具行，绝不触碰任何非本夹具行；重复执行幂等。
-- ============================================================================

\set ON_ERROR_STOP on

\if :{?action}
\else
  \set action 'apply'
\endif
\if :{?scenario}
\else
  \set scenario 'ac07'
\endif
\if :{?marker}
\else
  \set marker 'manual'
\endif
\if :{?zombie_timeout_minutes}
\else
  \set zombie_timeout_minutes 5
\endif

BEGIN;

CREATE TEMP TABLE _obs_params (
  key text PRIMARY KEY,
  val text NOT NULL
) ON COMMIT DROP;
INSERT INTO _obs_params (key, val) VALUES
  ('action', :'action'),
  ('scenario', :'scenario'),
  ('marker', :'marker'),
  ('zombie_min', :'zombie_timeout_minutes');

DO $guard$
DECLARE
  v_action text := (SELECT val FROM _obs_params WHERE key = 'action');
  v_scenario text := (SELECT val FROM _obs_params WHERE key = 'scenario');
  v_marker text := (SELECT val FROM _obs_params WHERE key = 'marker');
  v_zmin text := (SELECT val FROM _obs_params WHERE key = 'zombie_min');
BEGIN
  IF v_marker !~ '^[a-z0-9-]{1,24}$' THEN
    RAISE EXCEPTION '非法 marker=%：必须匹配 ^[a-z0-9-]{1,24}$', v_marker;
  END IF;
  IF v_action NOT IN ('apply', 'cleanup') THEN
    RAISE EXCEPTION '非法 action=%：只允许 apply 或 cleanup', v_action;
  END IF;
  IF v_scenario NOT IN ('ac07', 'ac10') THEN
    RAISE EXCEPTION '非法 scenario=%：只允许 ac07 或 ac10', v_scenario;
  END IF;
  IF v_zmin !~ '^[0-9]{1,2}$' OR v_zmin::int < 1 OR v_zmin::int > 60 THEN
    RAISE EXCEPTION '非法 zombie_timeout_minutes=%：必须为 1..60 整数', v_zmin;
  END IF;
END
$guard$;

CREATE TEMP TABLE _obs_scope_users ON COMMIT DROP AS
SELECT u.id AS user_id, u.username AS username
FROM users u
WHERE u.username = 'obsfix_' || (SELECT val FROM _obs_params WHERE key = 'marker');

CREATE TEMP TABLE _obs_scope_kbs ON COMMIT DROP AS
SELECT kb.id AS kb_id
FROM knowledge_bases kb
WHERE kb.name = 'obsfix_' || (SELECT val FROM _obs_params WHERE key = 'marker') || '_kb'
  AND kb.created_by IN (SELECT user_id FROM _obs_scope_users);

CREATE TEMP TABLE _obs_scope_docs ON COMMIT DROP AS
SELECT d.id AS document_id
FROM documents d
WHERE d.kb_id IN (SELECT kb_id FROM _obs_scope_kbs)
   OR d.created_by IN (SELECT user_id FROM _obs_scope_users);

-- 严格按外键依赖顺序删除旧夹具（幂等）
DELETE FROM ingest_tasks WHERE document_id IN (SELECT document_id FROM _obs_scope_docs);
DELETE FROM chunks WHERE document_id IN (SELECT document_id FROM _obs_scope_docs);
DELETE FROM document_files WHERE document_id IN (SELECT document_id FROM _obs_scope_docs);
DELETE FROM documents WHERE id IN (SELECT document_id FROM _obs_scope_docs);
DELETE FROM kb_members
 WHERE kb_id IN (SELECT kb_id FROM _obs_scope_kbs)
    OR user_id IN (SELECT user_id FROM _obs_scope_users);
DELETE FROM knowledge_bases WHERE id IN (SELECT kb_id FROM _obs_scope_kbs);
DELETE FROM users
 WHERE id IN (SELECT user_id FROM _obs_scope_users)
   AND username = 'obsfix_' || (SELECT val FROM _obs_params WHERE key = 'marker');

-- 仅在 action = 'apply' 时插入新夹具；以下全部受同一 action 条件门控
CREATE TEMP TABLE _obs_ctx (
  user_id bigint NOT NULL,
  kb_id bigint NOT NULL
) ON COMMIT DROP;

INSERT INTO users (
  username, password_hash, email, is_admin, admin_role, status,
  must_change_password, token_version, failed_attempts, auth_source,
  display_name, email_code_attempts, created_at, updated_at
)
SELECT
  'obsfix_' || p_marker, '!obs-fixture-no-login!', NULL, FALSE, 0, 1,
  FALSE, 0, 0, 1,
  'NB4 obs fixture user', 0, now(), now()
FROM (SELECT val AS p_marker FROM _obs_params WHERE key = 'marker') m
WHERE (SELECT val FROM _obs_params WHERE key = 'action') = 'apply';

INSERT INTO knowledge_bases (name, description, visibility, created_by, created_at, updated_at)
SELECT
  'obsfix_' || m.p_marker || '_kb',
  'NB-4 isolated ingest_tasks fixture KB',
  1,
  u.id,
  now(),
  now()
FROM users u
CROSS JOIN (SELECT val AS p_marker FROM _obs_params WHERE key = 'marker') m
WHERE u.username = 'obsfix_' || m.p_marker
  AND (SELECT val FROM _obs_params WHERE key = 'action') = 'apply';

INSERT INTO _obs_ctx (user_id, kb_id)
SELECT u.id, kb.id
FROM users u
JOIN knowledge_bases kb ON kb.created_by = u.id
CROSS JOIN (SELECT val AS p_marker FROM _obs_params WHERE key = 'marker') m
WHERE u.username = 'obsfix_' || m.p_marker
  AND kb.name = 'obsfix_' || m.p_marker || '_kb'
  AND (SELECT val FROM _obs_params WHERE key = 'action') = 'apply';

-- 构造夹具任务规格：所有年龄单位均为秒，统一相对事务时间 now() 计算
CREATE TEMP TABLE _obs_task_spec_raw (
  sort_key int NOT NULL,
  sub_idx int NOT NULL,
  kind text NOT NULL,
  status smallint NOT NULL,
  finished_age_sec int,
  queued_age_sec int,
  heartbeat_age_sec int,
  started_age_sec int,
  created_age_sec int,
  err_text text
) ON COMMIT DROP;

-- success（status=3）：ac07 为 5 条，ac10 为 2 条；finished_at = now()
INSERT INTO _obs_task_spec_raw (
  sort_key, sub_idx, kind, status,
  finished_age_sec, queued_age_sec, heartbeat_age_sec, started_age_sec, created_age_sec, err_text
)
SELECT 10, g, 'success', 3::smallint, 0, NULL, NULL, 120, 180, NULL
FROM generate_series(1, CASE WHEN (SELECT val FROM _obs_params WHERE key = 'scenario') = 'ac07' THEN 5 ELSE 2 END) g
WHERE (SELECT val FROM _obs_params WHERE key = 'action') = 'apply';

-- failed（status=4）：两个场景均 4 条；finished_at = now()
INSERT INTO _obs_task_spec_raw (
  sort_key, sub_idx, kind, status,
  finished_age_sec, queued_age_sec, heartbeat_age_sec, started_age_sec, created_age_sec, err_text
)
SELECT 20, g, 'failed', 4::smallint, 0, NULL, NULL, 180, 240, 'obs fixture deterministic failure'
FROM generate_series(1, 4) g
WHERE (SELECT val FROM _obs_params WHERE key = 'action') = 'apply';

-- stale running（status=2）：两个场景均 1 条；heartbeat_at 早于 now - (zombie_timeout + 10min)
INSERT INTO _obs_task_spec_raw (
  sort_key, sub_idx, kind, status,
  finished_age_sec, queued_age_sec, heartbeat_age_sec, started_age_sec, created_age_sec, err_text
)
SELECT
  30, 1, 'stale_running', 2::smallint,
  NULL, NULL,
  (SELECT (val::int * 60) + 600 FROM _obs_params WHERE key = 'zombie_min'),
  (SELECT (val::int * 60) + 900 FROM _obs_params WHERE key = 'zombie_min'),
  (SELECT (val::int * 60) + 1200 FROM _obs_params WHERE key = 'zombie_min'),
  NULL
WHERE (SELECT val FROM _obs_params WHERE key = 'action') = 'apply';

-- queued_old（status=1）：1 条，queued_at = created_at = 20 分钟前（1200 秒前）
INSERT INTO _obs_task_spec_raw (
  sort_key, sub_idx, kind, status,
  finished_age_sec, queued_age_sec, heartbeat_age_sec, started_age_sec, created_age_sec, err_text
)
SELECT 40, 1, 'queued_old', 1::smallint, NULL, 1200, NULL, NULL, 1200, NULL
WHERE (SELECT val FROM _obs_params WHERE key = 'action') = 'apply';

-- queued_fresh（status=1）：1 条，queued_at = created_at = 2 分钟前（120 秒前）
INSERT INTO _obs_task_spec_raw (
  sort_key, sub_idx, kind, status,
  finished_age_sec, queued_age_sec, heartbeat_age_sec, started_age_sec, created_age_sec, err_text
)
SELECT 41, 1, 'queued_fresh', 1::smallint, NULL, 120, NULL, NULL, 120, NULL
WHERE (SELECT val FROM _obs_params WHERE key = 'action') = 'apply';

-- 窗口外负对照：ac07 放 2 条 2 小时前的 success；ac10 放 3 条 2 小时前的 failed
INSERT INTO _obs_task_spec_raw (
  sort_key, sub_idx, kind, status,
  finished_age_sec, queued_age_sec, heartbeat_age_sec, started_age_sec, created_age_sec, err_text
)
SELECT
  50,
  g,
  CASE WHEN (SELECT val FROM _obs_params WHERE key = 'scenario') = 'ac07' THEN 'old_success' ELSE 'old_failed' END,
  CASE WHEN (SELECT val FROM _obs_params WHERE key = 'scenario') = 'ac07' THEN 3::smallint ELSE 4::smallint END,
  7200, NULL, NULL, 7350, 7500,
  CASE WHEN (SELECT val FROM _obs_params WHERE key = 'scenario') = 'ac10' THEN 'obs old out-of-window failure (negative control)' ELSE NULL END
FROM generate_series(1, CASE WHEN (SELECT val FROM _obs_params WHERE key = 'scenario') = 'ac07' THEN 2 ELSE 3 END) g
WHERE (SELECT val FROM _obs_params WHERE key = 'action') = 'apply';

CREATE TEMP TABLE _obs_task_spec ON COMMIT DROP AS
SELECT
  row_number() OVER (ORDER BY sort_key, sub_idx)::int AS ordinal,
  kind, status, finished_age_sec, queued_age_sec, heartbeat_age_sec, started_age_sec, created_age_sec, err_text
FROM _obs_task_spec_raw;

CREATE TEMP TABLE _obs_doc_map (
  ordinal int PRIMARY KEY,
  document_id bigint NOT NULL,
  doc_name text NOT NULL
) ON COMMIT DROP;

-- 每条任务创建独立 document，保证 uq_ingest_tasks_running(document_id) WHERE status IN (1,2) 不冲突
WITH ins_docs AS (
  INSERT INTO documents (kb_id, type, name, status, auto_sync, pinned, created_by, created_at, updated_at)
  SELECT
    c.kb_id,
    2::smallint,
    'obsfix-doc-' || s.ordinal || '-' || s.kind,
    1::smallint,
    FALSE,
    FALSE,
    c.user_id,
    now(),
    now()
  FROM _obs_task_spec s
  CROSS JOIN (SELECT user_id, kb_id FROM _obs_ctx LIMIT 1) c
  RETURNING id, name
)
INSERT INTO _obs_doc_map (ordinal, document_id, doc_name)
SELECT s.ordinal, d.id, d.name
FROM _obs_task_spec s
JOIN ins_docs d ON d.name = 'obsfix-doc-' || s.ordinal || '-' || s.kind;

INSERT INTO ingest_tasks (
  document_id, type, status, retries, error, payload, worker_id,
  heartbeat_at, created_at, started_at, finished_at
)
SELECT
  m.document_id,
  1::smallint,
  s.status,
  0,
  s.err_text,
  NULL,
  CASE WHEN s.status = 2 THEN 'obs-fixture-zombie' ELSE NULL END,
  CASE WHEN s.heartbeat_age_sec IS NOT NULL THEN now() - s.heartbeat_age_sec * interval '1 second' ELSE NULL END,
  now() - s.created_age_sec * interval '1 second',
  CASE WHEN s.started_age_sec IS NOT NULL THEN now() - s.started_age_sec * interval '1 second' ELSE NULL END,
  CASE WHEN s.finished_age_sec IS NOT NULL THEN now() - s.finished_age_sec * interval '1 second' ELSE NULL END
FROM _obs_task_spec s
JOIN _obs_doc_map m ON m.ordinal = s.ordinal
WHERE (SELECT val FROM _obs_params WHERE key = 'action') = 'apply';

-- queued_at 单独补齐（确保 queued 行 COALESCE(queued_at, created_at) 精确等于预设年龄）
UPDATE ingest_tasks t
SET queued_at = t.created_at
WHERE t.status = 1
  AND t.document_id IN (SELECT document_id FROM _obs_doc_map);

-- 提交前输出本 marker 夹具的数据库真值摘要（ON COMMIT DROP 临时表此时仍在，供报告归档对拍）
SELECT
  t.status,
  CASE t.status WHEN 1 THEN 'queued' WHEN 2 THEN 'running' WHEN 3 THEN 'success' WHEN 4 THEN 'failed' END AS status_name,
  count(*) AS rows_total,
  count(*) FILTER (
    WHERE t.finished_at IS NOT NULL
      AND t.finished_at >= now() - interval '15 minutes'
      AND t.finished_at <= now()
  ) AS finished_in_15m
FROM ingest_tasks t
JOIN _obs_doc_map m ON m.document_id = t.document_id
GROUP BY t.status
ORDER BY t.status;

COMMIT;
