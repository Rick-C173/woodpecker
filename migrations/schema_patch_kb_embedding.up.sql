-- 知识库级模型配置（三期）：向量（embedding）模型覆盖 + 分块模型归属。
-- 约束：chunks.embedding 固定 vector(1024)，仅允许 1024 维向量模型；切换后需重建索引。
ALTER TABLE knowledge_bases
    ADD COLUMN embedding_entry_id BIGINT REFERENCES model_entries(id) ON DELETE SET NULL;

ALTER TABLE chunks
    ADD COLUMN embedding_entry_id BIGINT REFERENCES model_entries(id) ON DELETE SET NULL;

-- 存量分块回填当前全局默认 embedding 条目（无默认时保持 NULL）。
UPDATE chunks
SET embedding_entry_id = (
    SELECT id FROM model_entries WHERE purpose = 2 AND is_default = TRUE LIMIT 1
)
WHERE embedding_entry_id IS NULL;

CREATE INDEX idx_chunks_kb_embedding_entry ON chunks(kb_id, embedding_entry_id);
