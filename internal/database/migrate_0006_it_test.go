//go:build integration

package database

import (
	"context"
	"database/sql"
	"io/fs"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/migrations"
)

// TestMigrate0006ScrubsLegacySourceURLAndAuthSourceIT 升级到含 0006 的版本后：
// 历史 documents.source_url、message_citations.source_url 中的明文 userinfo（含密码内未编码 @）被清洗，
// 本地账号历史 auth_source=0 回填为 1。
func TestMigrate0006ScrubsLegacySourceURLAndAuthSourceIT(t *testing.T) {
	dsn := scratchDSN(t)
	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := context.Background()

	// 仅应用到 schema_0005（不含待新增的 0006），并登记已应用 checksum，模拟升级前真实库。
	entries, err := fs.ReadDir(migrations.FS, ".")
	require.NoError(t, err)
	require.NoError(t, func() error {
		_, e := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS applied_migrations (
			name TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now(), checksum TEXT)`)
		return e
	}())
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".up.sql") || strings.Compare(name, "schema_0006") >= 0 {
			continue
		}
		content, rerr := fs.ReadFile(migrations.FS, name)
		require.NoError(t, rerr)
		_, eerr := db.ExecContext(ctx, string(content))
		require.NoError(t, eerr, "预执行迁移 %s", name)
		_, ierr := db.ExecContext(ctx, `INSERT INTO applied_migrations (name, checksum) VALUES ($1, $2)`, name, migrationChecksum(string(content)))
		require.NoError(t, ierr)
	}

	_, err = db.ExecContext(ctx, `INSERT INTO users (username, password_hash, auth_source) VALUES ('legacyu', 'h', 0)`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO knowledge_bases (name, created_by, visibility)
		VALUES ('kb1', (SELECT id FROM users WHERE username='legacyu'), 1)`)
	require.NoError(t, err)

	dirtyURL := "https://alice:s3cr3tToken@example.com/page"
	dirtyURLAt := "https://alice:p@ssword99@example.com/page2"
	_, err = db.ExecContext(ctx, `INSERT INTO documents (kb_id, type, name, source_url, created_by)
		VALUES ((SELECT id FROM knowledge_bases WHERE name='kb1'), 3, 'p1', $1, (SELECT id FROM users WHERE username='legacyu'))`, dirtyURL)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO documents (kb_id, type, name, source_url, created_by)
		VALUES ((SELECT id FROM knowledge_bases WHERE name='kb1'), 3, 'p2', $1, (SELECT id FROM users WHERE username='legacyu'))`, dirtyURLAt)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO conversations (kb_id, user_id)
		VALUES ((SELECT id FROM knowledge_bases WHERE name='kb1'), (SELECT id FROM users WHERE username='legacyu'))`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO messages (conversation_id, role, content)
		VALUES ((SELECT id FROM conversations LIMIT 1), 2, '正文 [1]')`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO message_citations (message_id, document_id, seq, source_index, source_url)
		VALUES ((SELECT id FROM messages LIMIT 1), (SELECT id FROM documents LIMIT 1), 1, 1, $1)`, dirtyURL)
	require.NoError(t, err)

	require.NoError(t, Migrate(dsn), "升级执行 0006 清洗迁移")

	var authSource int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT auth_source FROM users WHERE username='legacyu'`).Scan(&authSource))
	assert.Equal(t, 1, authSource, "历史 auth_source=0 本地账号应回填为 1")

	rows, err := db.QueryContext(ctx, `SELECT source_url FROM documents WHERE source_url IS NOT NULL`)
	require.NoError(t, err)
	defer rows.Close()
	var gotURLs []string
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		gotURLs = append(gotURLs, s)
	}
	require.NoError(t, rows.Err())
	require.Len(t, gotURLs, 2)
	for _, u := range gotURLs {
		assert.NotContains(t, u, "s3cr3tToken")
		assert.NotContains(t, u, "ssword99")
		assert.NotContains(t, u, "alice:", "清洗后不得残留 userinfo 用户名/残余密码段（含密码内带 @ 的情况）")
		assert.Contains(t, u, "https://example.com/page")
	}

	var citeURL string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT source_url FROM message_citations LIMIT 1`).Scan(&citeURL))
	assert.NotContains(t, citeURL, "s3cr3tToken")
	assert.Equal(t, "https://example.com/page", citeURL)
}
