-- G1 入门清单/推荐阅读（md/功能缺口实施方案.md §1）：
-- documents.pinned 文档置顶标记；列表 pinned 优先（管理者+ 可切换，审计 document.pin）。
ALTER TABLE documents ADD COLUMN pinned BOOLEAN NOT NULL DEFAULT false;

-- 列表排序索引：pinned 优先 + 既有 created_at DESC 顺序
CREATE INDEX idx_documents_kb_pinned ON documents (kb_id, pinned, created_at DESC);
