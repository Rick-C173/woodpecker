-- ============================================================================
-- Woodpecker 种子数据 · 开发环境（seed_dev.sql）
-- 用途：本地开发库（woodpecker_dev）预置演示账号，覆盖 R6 权限模型的每种角色，
--   免去手工逐个邀请注册；测试库（woodpecker_test）不使用本文件——
--   集成/探针测试自带数据准备并 TRUNCATE 全表，预置数据会被清掉。
-- 执行：go run scripts/seed.go dev（Makefile: make seed-dev）
--   脚本先执行 migrations/schema.up.sql（幂等），再在单事务内执行本文件。
-- 幂等：重复执行不产生重复数据（唯一键冲突时跳过）。
-- 账号清单（密码均为 root）：
--   root      系统管理员（is_admin=true，全局越权）
--   kb_owner  知识库管理者（role=1，示例知识库 owner）
--   kb_editor 知识库编辑者（role=2，可接入文档/检索）
--   kb_member 知识库成员（role=3，只读 + 问答）
-- ============================================================================

INSERT INTO users (
    username, password_hash, email, is_admin, status,
    must_change_password, token_version, failed_attempts, auth_source,
    display_name, email_code_attempts
) VALUES
(
    'root',
    '$argon2id$v=19$m=65536,t=3,p=2$pZfdWMoXKiq/O20CIHSoaA$+popKZeLjIaXSGBw3Ebr3fSoDNT6soIqHKpYKSgrd80',
    'root@woodpecker.local',
    TRUE, 1, FALSE, 0, 0, 1, '系统管理员', 0
), (
    'kb_owner',
    '$argon2id$v=19$m=65536,t=3,p=2$gv64ttv+ElfRj+EtH5WMEw$4kDLy9JAaa3XNEqN4oCS/1jouywlzLj5FNTRVMP15ik',
    'kb_owner@woodpecker.local',
    FALSE, 1, FALSE, 0, 0, 1, '知识库管理者', 0
), (
    'kb_editor',
    '$argon2id$v=19$m=65536,t=3,p=2$odhXhL5A6tzk863nAoBanQ$GQcWwA5w8ABLrrOf8ZgrLYNJIOBidVmXIy29tCLDPQw',
    'kb_editor@woodpecker.local',
    FALSE, 1, FALSE, 0, 0, 1, '知识库编辑者', 0
), (
    'kb_member',
    '$argon2id$v=19$m=65536,t=3,p=2$0pvXbad7hN+phDy9VM0WCg$Wqg/UhAp6dVS587+jmrk7v+tbllqwR1PugxPFnSGLww',
    'kb_member@woodpecker.local',
    FALSE, 1, FALSE, 0, 0, 1, '知识库成员', 0
) ON CONFLICT (username) DO NOTHING;

-- 示例知识库（私有，创建者为 root）：演示角色成员关系的载体
INSERT INTO knowledge_bases (name, description, visibility, created_by)
SELECT '示例知识库', '开发环境演示库：覆盖管理者/编辑者/成员三种库内角色', 1,
       (SELECT id FROM users WHERE username = 'root')
WHERE NOT EXISTS (SELECT 1 FROM knowledge_bases WHERE name = '示例知识库');

-- 三种库内角色的成员授权（与 kb_members.role 枚举一致：1=owner 2=editor 3=member）
INSERT INTO kb_members (kb_id, user_id, role)
SELECT kb.id, u.id, v.role
FROM (VALUES ('kb_owner', 1), ('kb_editor', 2), ('kb_member', 3)) AS v(username, role)
JOIN users u  ON u.username = v.username
CROSS JOIN knowledge_bases kb
WHERE kb.name = '示例知识库'
ON CONFLICT (kb_id, user_id) DO NOTHING;
