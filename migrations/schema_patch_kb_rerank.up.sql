-- 知识库级模型配置（二期）：重排模型覆盖。
-- NULL = 跟随全局默认 rerank 条目；仅管理员可设置，查询期生效、无需重建索引。
ALTER TABLE knowledge_bases
    ADD COLUMN rerank_entry_id BIGINT REFERENCES model_entries(id) ON DELETE SET NULL;
