-- 双管理员角色：0=普通用户 1=后台管理员(sysadmin) 2=平台管理员(tenant_admin)。
-- 现有管理员迁移为后台管理员；平台管理员由启动引导（env/web）或 CLI 创建。
ALTER TABLE users ADD COLUMN admin_role SMALLINT NOT NULL DEFAULT 0;
UPDATE users SET admin_role = 1 WHERE is_admin = true;
CREATE INDEX idx_users_admin_role ON users(admin_role) WHERE admin_role <> 0;
