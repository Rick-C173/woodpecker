-- 功能开关（P1）：后台管理员可运行时启停高风险/可选能力。
-- self_register 从 settings 迁入（settings 键保留一个版本作回退，读取以本表为准）。
CREATE TABLE feature_flags (
  key         VARCHAR(64) PRIMARY KEY,
  enabled     BOOLEAN NOT NULL DEFAULT false,
  description VARCHAR(255) NOT NULL DEFAULT '',
  updated_by  BIGINT,
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO feature_flags (key, enabled, description) VALUES
  ('self_register', false, '自助注册（登录页允许自助创建账号）'),
  ('file_preview', true, '文件预览（文档内文件内容预览）'),
  ('model_selection', true, '对话模型选择（问答页切换模型）'),
  ('auto_sync', true, 'Git 定时同步（M14 自动拉取）'),
  ('mcp', true, 'MCP 服务（/api/v1/mcp 端点）'),
  ('global_search', true, '全局搜索（顶栏跨域搜索）'),
  ('feedback', true, '问答反馈（点踩与反馈列表）');

-- 存量迁移：settings.self_register_enabled=true → feature_flags.self_register=true。
-- CAST(value AS TEXT) 兼容 PostgreSQL jsonb 与 SQLite TEXT。
UPDATE feature_flags
SET enabled = true
WHERE key = 'self_register'
  AND EXISTS (
    SELECT 1 FROM settings
    WHERE key = 'self_register_enabled' AND CAST(value AS TEXT) = 'true'
  );
