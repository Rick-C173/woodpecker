-- 评审报告（2026-12-25）修复增量：
--   P1-1 清理历史遗留的 Git URL / 文档名 / 审计 detail 中的 userinfo 明文凭据；
--   P3-10 / P2-1 / P2-9 同步列注释（基线 schema.up.sql 已冻结，通过 COMMENT ON COLUMN 覆盖更新）。
-- 注意：本文件只增不改。

-- 1) documents.repo_url 去 userinfo：
--    http(s)://user:pass@host/... → http(s)://host/...
UPDATE documents
   SET repo_url = regexp_replace(repo_url, '^(https?://)[^/@]+@', '\1')
 WHERE repo_url ~ '^https?://[^/@]+@';

--    ssh://user:pass@host/... → ssh://user@host/...（保留无密码用户名，避免改变 SSH 登录用户）
UPDATE documents
   SET repo_url = regexp_replace(repo_url, '^(ssh://[^/@:]+):[^/@]*@', '\1@')
 WHERE repo_url ~ '^ssh://[^/@]+:[^/@]*@';

-- 2) documents.name 去 userinfo 并限制显示长度（URL 曾直接作为 name 落库，P1-1 / P2-14）。
UPDATE documents
   SET name = left(regexp_replace(name, '([a-zA-Z][a-zA-Z0-9+.-]*://)[^/@[:space:]]+@', '\1', 'g'), 200)
 WHERE name ~ '([a-zA-Z][a-zA-Z0-9+.-]*://)[^/@[:space:]]+@'
    OR char_length(name) > 200;

-- 3) audit_logs.detail（JSONB）中的 URL userinfo 脱敏：只匹配不含 JSON 引号/空白/路径分隔符的 userinfo 段，
--    替换后仍保持合法 JSON 字符串内容。
UPDATE audit_logs
   SET detail = regexp_replace(detail::text, '([a-zA-Z][a-zA-Z0-9+.-]*://)[^/@"[:space:]]+@', '\1', 'g')::jsonb
 WHERE detail IS NOT NULL
   AND detail::text ~ '([a-zA-Z][a-zA-Z0-9+.-]*://)[^/@"[:space:]]+@';

-- 4) 列注释与代码实际枚举/语义对齐（P3-10 / P2-1 / P2-9）：
--    代码实际 scope 常量为 full|read（model/api_token.go），基线里的 readonly 注释已废弃。
COMMENT ON COLUMN api_tokens.scope IS '权限范围：full 读写，read 只读';
COMMENT ON COLUMN documents.repo_url IS 'Git 仓库地址（不含内嵌 userinfo 凭据，凭据加密存于 credential_enc）';
COMMENT ON COLUMN messages.continuing IS '是否为生成/重生成/续写占位；生成期间互斥防并发覆盖';
COMMENT ON COLUMN messages.continuing_at IS '最近一次生成占位或心跳时间（为空时回退 created_at 判定超时）';
