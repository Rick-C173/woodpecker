-- P2-A/P2-B 增量：继续生成占位 + API Token 只读 scope。
-- 说明：开发期 patch 合并纪律见 internal/database；本文件只增不改，幂等可重复执行。

ALTER TABLE messages
    ADD COLUMN IF NOT EXISTS continuing BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE api_tokens
    ADD COLUMN IF NOT EXISTS scope VARCHAR(16) NOT NULL DEFAULT 'full';
