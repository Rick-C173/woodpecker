-- P2-9 / P2-10 修复：消息级生成代际版本（2026-12-25）。
-- 基线 schema.up.sql 已冻结，只新增增量文件；本文件只增不改。
-- Regenerate 与 Continue 共用 continuing 占位互斥，每次抢占 gen_version +1；
-- 心跳、释放与「正文+引用（+重生成反馈清理）」单事务落库均按 gen_version fencing，
-- 防止超时/迟到的旧生成覆盖新生成结果，或与并发 Continue/Regenerate 整行互踩。
ALTER TABLE messages ADD COLUMN IF NOT EXISTS gen_version BIGINT NOT NULL DEFAULT 0;
COMMENT ON COLUMN messages.gen_version IS '回答生成代际版本号：每次生成/重生成/续写抢占递增，心跳与落库按版本 fencing';
