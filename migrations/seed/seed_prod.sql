-- ============================================================================
-- Woodpecker 种子数据 · 正式环境（seed_prod.sql）
-- 用途：给全新部署的正式库注入初始管理员，其余数据一律不预置。
-- 执行：go run scripts/seed.go prod（Makefile: make seed-prod）
--   脚本先执行 migrations/schema.up.sql（幂等），再在单事务内执行本文件。
-- ⚠ 安全提示：root/root 是固定弱密码，仅供无法使用 BOOTSTRAP_MODE 的旧部署恢复；
--   首次登录后必须立即改密，或在部署后禁用本账号。新部署请优先使用
--   BOOTSTRAP_MODE=env/web 创建两个管理员，不要执行本种子。
-- 幂等：重复执行不产生重复数据（username 唯一冲突时跳过）。
-- ============================================================================

-- 初始管理员：用户名 root，密码 root（argon2id，与 internal/crypto.HashPassword 同参数）
INSERT INTO users (
    username, password_hash, email, is_admin, status,
    must_change_password, token_version, failed_attempts, auth_source,
    display_name, email_code_attempts
) VALUES (
    'root',
    '$argon2id$v=19$m=65536,t=3,p=2$0pvXbad7hN+phDy9VM0WCg$Wqg/UhAp6dVS587+jmrk7v+tbllqwR1PugxPFnSGLww',
    'root@woodpecker.local',
    TRUE, 1,
    FALSE, 0, 0, 1,
    '系统管理员', 0
) ON CONFLICT (username) DO NOTHING;
