-- 补齐 schema_0001 / schema_0002 新增字段的列注释（PostgreSQL 注释完整性校验）。
COMMENT ON COLUMN ingest_tasks.queued_at IS '最近一次进入 queued 状态的时间（排队超时清扫依据）';
COMMENT ON COLUMN messages.continuing_at IS '续写占位最近一次心跳时间（为空时回退 created_at 判定超时）';
