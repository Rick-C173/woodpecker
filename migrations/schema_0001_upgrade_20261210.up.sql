-- 开发期基线合并后的第一个增量迁移（2026-12-10）。
-- 目的：让 5b92a1e / 48b776d 两代旧基线（以及曾手动执行过对应 patch 的库）
-- 幂等补齐到当前结构；全新库在 schema.up.sql 之后执行本文件也必须无副作用。
-- 注意：本文件只增不改；已发布后不得修改。

-- 1) 多向量维度支持（原 schema_patch_20261205_multi_vector_dimensions.up.sql）。
-- 旧的全量 vector(1024) HNSW 索引，以及按条目/维度创建的表达式 HNSW 索引，
-- 都依赖 embedding 列；ALTER TYPE 前统一删除。向量索引由检索路径按需重建。
DROP TRIGGER IF EXISTS trg_chunks_embedding_dim ON chunks;
DO $$
DECLARE
    idx record;
BEGIN
    FOR idx IN
        SELECT indexname
        FROM pg_indexes
        WHERE schemaname = current_schema()
          AND tablename = 'chunks'
          AND indexdef ILIKE '%USING hnsw%'
    LOOP
        EXECUTE 'DROP INDEX IF EXISTS ' || quote_ident(idx.indexname);
    END LOOP;
END $$;
ALTER TABLE chunks ALTER COLUMN embedding TYPE vector USING embedding::vector;
ALTER TABLE chunks ADD COLUMN IF NOT EXISTS embedding_dim INT;
UPDATE chunks
SET embedding_dim = vector_dims(embedding)
WHERE embedding IS NOT NULL
  AND (embedding_dim IS NULL OR embedding_dim <> vector_dims(embedding));
ALTER TABLE chunks ALTER COLUMN embedding_dim DROP NOT NULL;

CREATE OR REPLACE FUNCTION validate_chunk_embedding_dim() RETURNS trigger AS $$
BEGIN
    IF NEW.embedding IS NULL THEN
        RETURN NEW;
    END IF;
    IF NEW.embedding_dim IS NULL OR NEW.embedding_dim <= 0 THEN
        NEW.embedding_dim := vector_dims(NEW.embedding);
    END IF;
    IF vector_dims(NEW.embedding) <> NEW.embedding_dim THEN
        RAISE EXCEPTION 'embedding dimension mismatch: vector=% declared=%',
            vector_dims(NEW.embedding), NEW.embedding_dim;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_chunks_embedding_dim
    BEFORE INSERT OR UPDATE OF embedding, embedding_dim, embedding_entry_id ON chunks
    FOR EACH ROW EXECUTE FUNCTION validate_chunk_embedding_dim();

-- 2) self_register 从旧 settings 迁入 feature_flags
-- （原 schema_patch_20261204_self_register_feature_flag.up.sql）。
-- 先保证行存在；仅当该开关从未被管理员在后台更新（updated_by IS NULL）时，
-- 才用旧 settings 值覆盖，避免把迁移后管理员的主动选择改回去。
INSERT INTO feature_flags (key, enabled, description)
VALUES ('self_register', FALSE, '自助注册（登录页允许自助创建账号）')
ON CONFLICT (key) DO NOTHING;

UPDATE feature_flags f
SET enabled = CASE WHEN btrim(s.value::text, '"') IN ('true', '1') THEN TRUE ELSE FALSE END,
    description = '自助注册（登录页允许自助创建账号）',
    updated_at = now()
FROM settings s
WHERE f.key = 'self_register'
  AND s.key = 'self_register_enabled'
  AND f.updated_by IS NULL;

-- 3) queued 任务的最近一次入队时间：排队超时清扫使用。
-- 历史 queued 行统一从本次迁移完成时刻重新计时，避免把早已处于重试等待的任务立即判死。
ALTER TABLE ingest_tasks ADD COLUMN IF NOT EXISTS queued_at TIMESTAMPTZ;
UPDATE ingest_tasks
SET queued_at = now()
WHERE status = 1 AND queued_at IS NULL;
