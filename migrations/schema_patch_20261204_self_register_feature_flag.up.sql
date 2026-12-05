-- 将旧 settings.self_register_enabled 迁移到唯一事实源 feature_flags.self_register。
-- 本补丁只在从旧版本升级时执行一次：用旧值覆盖基线插入的默认 false，
-- 避免管理员此前开启的自助注册在升级后被静默关闭。
-- 旧设置行保留用于审计/回滚，但代码不再读取它。
INSERT INTO feature_flags (key, enabled, description, updated_at)
SELECT 'self_register',
       CASE WHEN b.trim_value IN ('true', '1') THEN TRUE ELSE FALSE END,
       '自助注册（登录页允许自助创建账号）',
       now()
FROM (
    SELECT btrim(value::text, '"') AS trim_value
    FROM settings
    WHERE key = 'self_register_enabled'
) b
ON CONFLICT (key) DO UPDATE
SET enabled = EXCLUDED.enabled,
    description = EXCLUDED.description,
    updated_at = EXCLUDED.updated_at;
