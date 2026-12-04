-- 知识库自定义图标（方案 C：上传图片 或 内置图标）：
-- 与 user_avatars 同模式存库，独立表避免知识库列表查询带 BLOB。
-- data 非空=上传图片（256×256 PNG）；icon_key 非空=内置图标（前端按 key 渲染）。
CREATE TABLE kb_icons (
    kb_id      BIGINT PRIMARY KEY REFERENCES knowledge_bases(id) ON DELETE CASCADE,
    data       BYTEA,
    icon_key   VARCHAR(50),
    color      VARCHAR(20),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (data IS NOT NULL OR icon_key IS NOT NULL)
);
