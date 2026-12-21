-- E2E 冒烟种子（P2-C）：仅创建 root 平台管理员（密码 root，已过强制改密）。
-- 平台管理员负责用户/邀请/组/模型等业务管理；系统设置与 OIDC 用例需另建 sysadmin。
-- 模型服务/条目由 scripts/seed_e2e.go 写入（API Key 需 AES-GCM 加密，SQL 无法完成）。
-- 幂等：重复执行会重置 root 密码、角色与状态，保证 E2E 可重复登录。
INSERT INTO users (username, password_hash, email, is_admin, admin_role, status,
                   must_change_password, token_version, failed_attempts, auth_source,
                   display_name, email_code_attempts)
VALUES ('root',
        '$argon2id$v=19$m=65536,t=3,p=2$pZfdWMoXKiq/O20CIHSoaA$+popKZeLjIaXSGBw3Ebr3fSoDNT6soIqHKpYKSgrd80',
        'root@e2e.local',
        TRUE, 2, 1, FALSE, 0, 0, 1, 'E2E 平台管理员', 0)
ON CONFLICT (username) DO UPDATE SET password_hash        = EXCLUDED.password_hash,
                                     is_admin             = TRUE,
                                     admin_role           = 2,
                                     status               = 1,
                                     must_change_password = FALSE,
                                     failed_attempts      = 0,
                                     locked_until         = NULL;
