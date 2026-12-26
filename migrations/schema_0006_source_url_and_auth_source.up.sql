-- 增量 0006：清洗 0005 遗漏的 documents.source_url 与 message_citations.source_url 内嵌 userinfo，并回填本地账号 auth_source=0。
-- 纪律：只增不改；schema.up.sql 与 schema_0001~0005 均已冻结，本文件可随迁移 runner 事务原子执行且幂等。

-- 1) 本地密码账号 auth_source 应为 1（早期 GORM Create 写全字段把零值 0 写库覆盖了 DB DEFAULT 1）。
UPDATE users SET auth_source = 1 WHERE auth_source = 0;

-- 2) userinfo 清洗正则贪婪匹配到路径/查询/片段前最后一个 @（密码内未编码的 @ 也不残留 ss@ 尾段）；
--    只作用于无唯一索引约束的 source_url 文本列，UPDATE 不会触发唯一键冲突。
UPDATE documents
   SET source_url = regexp_replace(source_url, '([a-zA-Z][a-zA-Z0-9+.-]*://)[^/?#[:space:]]+@', '\1', 'g')
 WHERE source_url ~ '[a-zA-Z][a-zA-Z0-9+.-]*://[^/?#[:space:]]+@';

UPDATE message_citations
   SET source_url = regexp_replace(source_url, '([a-zA-Z][a-zA-Z0-9+.-]*://)[^/?#[:space:]]+@', '\1', 'g')
 WHERE source_url ~ '[a-zA-Z][a-zA-Z0-9+.-]*://[^/?#[:space:]]+@';
