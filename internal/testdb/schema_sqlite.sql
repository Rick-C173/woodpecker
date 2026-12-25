-- SQLite 集成测试库全量 schema（仅测试使用，生产仍为 migrations/schema.up.sql）。
-- 与 migrations/schema.up.sql 等价翻译（开发期 patch 已全部合并回基线）：
--   BIGINT IDENTITY -> INTEGER PRIMARY KEY AUTOINCREMENT
--   TIMESTAMPTZ     -> DATETIME
--   JSONB/TEXT[]    -> TEXT
--   BYTEA           -> BLOB
--   vector(1024)    -> BLOB（little-endian float32，见 internal/model/vector.go）
--   HNSW/GIN 索引不创建（SQLite 检索走 internal/repo/search_sqlite.go）
-- 维护约定：新增/修改表结构时同步本文件；schema_parity_test.go 会校验模型列是否齐全。

CREATE TABLE users (
    id                    INTEGER PRIMARY KEY AUTOINCREMENT,
    username              TEXT    NOT NULL UNIQUE,
    password_hash         TEXT    NOT NULL,
    email                 TEXT,
    is_admin              INTEGER NOT NULL DEFAULT 0,
    admin_role            INTEGER NOT NULL DEFAULT 0,
    status                INTEGER NOT NULL DEFAULT 1,
    must_change_password  INTEGER NOT NULL DEFAULT 0,
    token_version         INTEGER NOT NULL DEFAULT 0,
    failed_attempts       INTEGER NOT NULL DEFAULT 0,
    locked_until          DATETIME,
    auth_source           INTEGER NOT NULL DEFAULT 1,
    display_name          TEXT    NOT NULL DEFAULT '',
    phone                 TEXT,
    pending_email         TEXT,
    email_code_hash       TEXT,
    email_code_expires_at DATETIME,
    email_code_attempts   INTEGER NOT NULL DEFAULT 0,
    email_code_sent_at    DATETIME,
    created_at            DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at            DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX uq_users_email ON users(email) WHERE email IS NOT NULL;
CREATE UNIQUE INDEX uq_users_phone ON users(phone) WHERE phone IS NOT NULL;

CREATE TABLE user_avatars (
    user_id    INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    data       BLOB    NOT NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE model_services (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    name          TEXT    NOT NULL,
    base_url      TEXT    NOT NULL,
    api_key_enc   BLOB    NOT NULL,
    enabled       INTEGER NOT NULL DEFAULT 1,
    owner_user_id INTEGER REFERENCES users(id) ON DELETE CASCADE,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_model_services_owner ON model_services(owner_user_id);

CREATE TABLE model_entries (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    service_id INTEGER NOT NULL REFERENCES model_services(id) ON DELETE CASCADE,
    purpose    INTEGER NOT NULL,
    model_name TEXT    NOT NULL,
    params     TEXT    NOT NULL DEFAULT '{}',
    is_default INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX uq_model_entries_default ON model_entries(purpose) WHERE is_default = 1;

CREATE TABLE knowledge_bases (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    name               TEXT    NOT NULL,
    description        TEXT,
    visibility         INTEGER NOT NULL DEFAULT 1,
    created_by         INTEGER NOT NULL REFERENCES users(id),
    rerank_entry_id    INTEGER REFERENCES model_entries(id) ON DELETE SET NULL,
    embedding_entry_id INTEGER REFERENCES model_entries(id) ON DELETE SET NULL,
    created_at         DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at         DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE kb_icons (
    kb_id      INTEGER PRIMARY KEY REFERENCES knowledge_bases(id) ON DELETE CASCADE,
    data       BLOB,
    icon_key   TEXT,
    color      TEXT,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (data IS NOT NULL OR icon_key IS NOT NULL)
);

CREATE TABLE kb_members (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    kb_id      INTEGER NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users(id),
    role       INTEGER NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_kb_members UNIQUE (kb_id, user_id)
);
CREATE INDEX idx_kb_members_user ON kb_members(user_id);

CREATE TABLE user_groups (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    name        TEXT    NOT NULL,
    description TEXT    NOT NULL DEFAULT '',
    auto        INTEGER NOT NULL DEFAULT 0,
    created_by  INTEGER NOT NULL,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_user_groups_name UNIQUE (name)
);

CREATE TABLE group_members (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    group_id   INTEGER NOT NULL REFERENCES user_groups(id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_group_members UNIQUE (group_id, user_id)
);
CREATE INDEX idx_group_members_user ON group_members(user_id);

CREATE TABLE kb_group_roles (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    kb_id      INTEGER NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,
    group_id   INTEGER NOT NULL REFERENCES user_groups(id) ON DELETE CASCADE,
    role       INTEGER NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_kb_group_roles UNIQUE (kb_id, group_id)
);
CREATE INDEX idx_kb_group_roles_group ON kb_group_roles(group_id);

CREATE TABLE invites (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    email       TEXT    NOT NULL UNIQUE,
    token_hash  TEXT    NOT NULL UNIQUE,
    status      INTEGER NOT NULL DEFAULT 1,
    expires_at  DATETIME NOT NULL,
    accepted_at DATETIME,
    accepted_by INTEGER REFERENCES users(id),
    send_status INTEGER NOT NULL DEFAULT 3,
    send_error  TEXT,
    send_count   INTEGER NOT NULL DEFAULT 0,
    admin_role   INTEGER NOT NULL DEFAULT 0,
    username     TEXT    NOT NULL DEFAULT '',
    display_name TEXT    NOT NULL DEFAULT '',
    phone        TEXT    NOT NULL DEFAULT '',
    created_by  INTEGER NOT NULL REFERENCES users(id),
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_invites_status ON invites(status, created_at DESC);

CREATE TABLE documents (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    kb_id          INTEGER NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,
    type           INTEGER NOT NULL,
    name           TEXT    NOT NULL,
    status         INTEGER NOT NULL DEFAULT 1,
    stage          INTEGER,
    error          TEXT,
    repo_url       TEXT,
    git_ref        TEXT,
    credential_enc BLOB,
    ignore_rules   TEXT    DEFAULT '{}',
    last_commit    TEXT,
    last_synced_at DATETIME,
    auto_sync      INTEGER NOT NULL DEFAULT 0,
    webhook_secret BLOB,
    pinned         INTEGER NOT NULL DEFAULT 0,
    source_url     TEXT,
    file_count     INTEGER,
    total_size     INTEGER,
    created_by     INTEGER NOT NULL REFERENCES users(id),
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_documents_kb_status ON documents(kb_id, status);
CREATE INDEX idx_documents_kb_pinned ON documents (kb_id, pinned, created_at DESC);

CREATE TABLE document_files (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    document_id  INTEGER NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    path         TEXT    NOT NULL,
    status       INTEGER NOT NULL DEFAULT 1,
    language     TEXT,
    size         INTEGER,
    error        TEXT,
    content_hash TEXT,
    updated_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_document_files_doc_path UNIQUE (document_id, path)
);
CREATE INDEX idx_document_files_doc_status ON document_files(document_id, status);

CREATE TABLE chunks (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    document_id        INTEGER NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    kb_id              INTEGER NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,
    file_id            INTEGER REFERENCES document_files(id) ON DELETE CASCADE,
    content            TEXT    NOT NULL,
    chunk_index        INTEGER NOT NULL,
    token_count        INTEGER,
    file_path          TEXT,
    line_start         INTEGER,
    line_end           INTEGER,
    heading_path       TEXT,
    embedding          BLOB    NOT NULL, -- 不限制维度；同一 embedding_entry_id 内应一致
    embedding_dim      INTEGER,           -- 向量维度快照；生产由触发器自动填充
    embedding_entry_id INTEGER REFERENCES model_entries(id) ON DELETE SET NULL,
    created_at         DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at         DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chunks_document_id_file_path_chunk_index_key
        UNIQUE (document_id, file_path, chunk_index)
);
CREATE INDEX idx_chunks_kb ON chunks(kb_id);
CREATE INDEX idx_chunks_kb_embedding_entry ON chunks(kb_id, embedding_entry_id);

CREATE TABLE conversations (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    kb_id      INTEGER NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users(id),
    title      TEXT,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_conversations_user ON conversations(user_id, updated_at DESC);

CREATE TABLE messages (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    conversation_id   INTEGER NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    role              INTEGER NOT NULL,
    content           TEXT    NOT NULL,
    interrupted       INTEGER NOT NULL DEFAULT 0,
    continuing        INTEGER NOT NULL DEFAULT 0,
    continuing_at     DATETIME,
    gen_version       INTEGER NOT NULL DEFAULT 0,
    prompt_tokens     INTEGER,
    completion_tokens INTEGER,
    model_entry_id    INTEGER REFERENCES model_entries(id) ON DELETE SET NULL,
    prompt_version    TEXT,
    created_at        DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_messages_conv ON messages(conversation_id, created_at);

CREATE TABLE message_citations (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    message_id   INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    document_id  INTEGER,
    seq          INTEGER NOT NULL,
    source_index INTEGER NOT NULL DEFAULT 0,
    chunk_id     INTEGER,
    file_path    TEXT,
    line_start   INTEGER,
    line_end     INTEGER,
    heading_path TEXT,
    source_url   TEXT,
    snippet      TEXT
);
CREATE INDEX idx_citations_message ON message_citations(message_id, seq);

CREATE TABLE feedbacks (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    message_id INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users(id),
    reason     INTEGER NOT NULL,
    comment    TEXT,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_feedbacks_message_user UNIQUE (message_id, user_id)
);

CREATE TABLE ingest_tasks (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    document_id  INTEGER NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    type         INTEGER NOT NULL,
    status       INTEGER NOT NULL DEFAULT 1,
    retries      INTEGER NOT NULL DEFAULT 0,
    error        TEXT,
    payload      TEXT CHECK (payload IS NULL OR json_valid(payload)),
    worker_id    TEXT,
    heartbeat_at DATETIME,
    created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    queued_at    DATETIME,
    started_at   DATETIME,
    finished_at  DATETIME
);
CREATE INDEX idx_ingest_tasks_doc ON ingest_tasks(document_id, created_at DESC);
CREATE INDEX idx_ingest_tasks_worker_status ON ingest_tasks (worker_id, status);
CREATE INDEX idx_ingest_tasks_heartbeat ON ingest_tasks (status, heartbeat_at);
CREATE UNIQUE INDEX uq_ingest_tasks_running
    ON ingest_tasks (document_id)
    WHERE status IN (1, 2);

CREATE TABLE audit_logs (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER,
    action      TEXT    NOT NULL,
    object_type TEXT,
    object_id   INTEGER,
    detail      TEXT,
    ip          TEXT,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_audit_created ON audit_logs(created_at DESC);
CREATE INDEX idx_audit_user    ON audit_logs(user_id, created_at DESC);
CREATE INDEX idx_audit_object  ON audit_logs(object_type, object_id);

CREATE TABLE settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by INTEGER REFERENCES users(id)
);

CREATE TABLE api_tokens (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         TEXT    NOT NULL,
    token_hash   TEXT    NOT NULL UNIQUE,
    prefix       TEXT    NOT NULL,
    last_used_at DATETIME,
    expires_at   DATETIME,
    scope        TEXT    NOT NULL DEFAULT 'full',
    created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    revoked_at   DATETIME
);
CREATE INDEX idx_api_tokens_user ON api_tokens(user_id, created_at DESC);

-- P1：功能开关
CREATE TABLE feature_flags (
    key         TEXT PRIMARY KEY,
    enabled     INTEGER NOT NULL DEFAULT 0,
    description TEXT NOT NULL DEFAULT '',
    updated_by  INTEGER,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- P3：站内通知
CREATE TABLE notifications (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type       TEXT    NOT NULL,
    title      TEXT    NOT NULL,
    body       TEXT,
    link       TEXT,
    read_at    DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_notifications_user_created ON notifications(user_id, created_at DESC);
CREATE INDEX idx_notifications_user_unread ON notifications(user_id) WHERE read_at IS NULL;

