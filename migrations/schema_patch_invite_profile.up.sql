-- 邀请携带目标用户资料与角色（P1 平台管理员添加用户）：
-- 用户名/昵称/手机号在邀请时确定，受邀人只需设置密码；角色仅允许普通用户(0)或平台管理员(2)。
ALTER TABLE invites ADD COLUMN admin_role SMALLINT NOT NULL DEFAULT 0;
ALTER TABLE invites ADD COLUMN username VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE invites ADD COLUMN display_name VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE invites ADD COLUMN phone VARCHAR(32) NOT NULL DEFAULT '';
