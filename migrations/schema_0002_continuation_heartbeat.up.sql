-- P2 修复：续写占位心跳时间（2026-12-11）。
-- 仅新增可空列；基线 schema.up.sql 已冻结，不得回改。
-- continuing=true 且 continuing_at 早于阈值的消息允许重新抢占/由清扫任务复位。
ALTER TABLE messages ADD COLUMN IF NOT EXISTS continuing_at TIMESTAMPTZ;

-- 历史遗留的 continuing=true 行没有时间戳，不立即批量复位：
-- 抢占/清扫使用 COALESCE(continuing_at, created_at)，由调用方阈值判定。
