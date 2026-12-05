-- 多向量维度支持：pgvector 裸 vector 列允许同一表保存不同维度。
-- 注意：本迁移必须在应用停止写入或维护窗口执行；ALTER TYPE 会重写/校验 chunks 表。
-- 触发器和旧 HNSW 索引依赖该列，必须先删除；函数本身可保留并在后面替换。
DROP TRIGGER IF EXISTS trg_chunks_embedding_dim ON chunks;
DROP INDEX IF EXISTS idx_chunks_hnsw;
ALTER TABLE chunks ALTER COLUMN embedding TYPE vector USING embedding::vector;

-- 维度快照用于检索前校验、索引初始化与问题排查；旧数据均为 1024 维。
ALTER TABLE chunks ADD COLUMN IF NOT EXISTS embedding_dim INT;
UPDATE chunks SET embedding_dim = 1024 WHERE embedding_dim IS NULL;
-- 保持可空，由触发器在 INSERT/UPDATE 时自动填充；历史行已在上面回填。
ALTER TABLE chunks ALTER COLUMN embedding_dim DROP NOT NULL;

-- 仅校验/自动填充单行维度。允许同一 entry 在维度调整后的重建期间共存新旧维度：
-- 查询按 embedding_entry_id + embedding_dim 隔离，旧向量不会参与新维度检索。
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

DROP TRIGGER IF EXISTS trg_chunks_embedding_dim ON chunks;
CREATE TRIGGER trg_chunks_embedding_dim
    BEFORE INSERT OR UPDATE OF embedding, embedding_dim, embedding_entry_id ON chunks
    FOR EACH ROW EXECUTE FUNCTION validate_chunk_embedding_dim();
