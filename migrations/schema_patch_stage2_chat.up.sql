-- 阶段二（md/核心架构与痛点.md §7）：
--   1) message_citations.source_index：正文 [n] 的原始资料编号（1 基）。
--      Seq 是按正文出现顺序的重编号，与正文编号脱钩（P0-2 两套编号并存）；
--      落库原始编号后前端可直建映射，删除启发式推断。
--      历史数据 0 = 未知（迁移前落库的引用无此信息，前端降级为正文推断）。
ALTER TABLE message_citations ADD COLUMN IF NOT EXISTS source_index INT NOT NULL DEFAULT 0;

--   2) messages.prompt_version：生成该回答所用的 prompt 模板版本（如 v2）。
--      v2 = 引入 token 预算裁剪（internal/service/prompt.go）；空 = 更早的历史消息。
ALTER TABLE messages ADD COLUMN IF NOT EXISTS prompt_version VARCHAR(16);
