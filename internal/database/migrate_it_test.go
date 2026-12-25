//go:build integration

// 迁移 runner 的真库测试：TEST_DSN 指向 PostgreSQL 时运行，否则跳过。
// 每个用例在独立的 schema 里执行（DSN 追加 search_path），不触碰共享测试库的业务表。
// 守住的是升级路径（评审 2026-12-05 阻断-1）：已应用的迁移文件被修改时必须拒绝启动，
// 而不是带着旧结构继续跑。
package database

import (
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"net/url"
	"os"
	"testing"
	"testing/fstest"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"

	"woodpecker/migrations"
)

// baselineV1 / incrementalV1 是最小化的迁移文件集，代替真实的 schema.up.sql。
const baselineV1 = `CREATE TABLE a (id INTEGER PRIMARY KEY)`

const incrementalV1 = `ALTER TABLE a ADD COLUMN name TEXT`

// modifiedBaseline 与 baselineV1 同名但内容不同，模拟"改了已应用的基线文件"。
const modifiedBaseline = `CREATE TABLE a (id INTEGER PRIMARY KEY, extra TEXT)`

// scratchDSN 返回指向新建独立 schema 的 DSN，用例结束时删除该 schema。
func scratchDSN(t *testing.T) string {
	t.Helper()
	raw := os.Getenv("TEST_DSN")
	if raw == "" {
		t.Skip("TEST_DSN 未设置：跳过 PostgreSQL 迁移测试")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		t.Skip("TEST_DSN 不是 URL 形式：跳过 PostgreSQL 迁移测试")
	}
	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	schema := "wp_migrate_" + hex.EncodeToString(suffix)

	admin, err := sql.Open("pgx", raw)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = admin.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE")
		_ = admin.Close()
	})
	_, err = admin.Exec("CREATE SCHEMA " + schema)
	require.NoError(t, err, "创建独立 schema")

	q := u.Query()
	// public 用于解析已安装的 vector/pg_trgm 扩展类型；业务对象仍全部建在独立 schema。
	q.Set("search_path", schema+",public")
	u.RawQuery = q.Encode()
	return u.String()
}

// queryScalar 在指定 DSN 的 schema 内执行单值查询。
func queryScalar(t *testing.T, dsn, query string) driver.Value {
	t.Helper()
	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	var v driver.Value
	require.NoError(t, db.QueryRow(query).Scan(&v))
	return v
}

func migrationFiles(baseline, incremental string) fstest.MapFS {
	return fstest.MapFS{
		"schema.up.sql":               &fstest.MapFile{Data: []byte(baseline)},
		"schema_0001_add_name.up.sql": &fstest.MapFile{Data: []byte(incremental)},
	}
}

func appliedChecksum(t *testing.T, dsn, name string) driver.Value {
	t.Helper()
	return queryScalar(t, dsn, "SELECT checksum FROM applied_migrations WHERE name = '"+name+"'")
}

// 全新库：按顺序执行全部文件，并记录每个文件内容的校验和；重复执行不再改动。
func TestMigrateFreshDatabaseRecordsChecksums(t *testing.T) {
	dsn := scratchDSN(t)
	fsys := migrationFiles(baselineV1, incrementalV1)

	require.NoError(t, migrate(dsn, fsys, Options{}))

	require.Equal(t, int64(2), queryScalar(t, dsn, "SELECT count(*) FROM applied_migrations"))
	require.Equal(t, migrationChecksum(baselineV1), appliedChecksum(t, dsn, "schema.up.sql"))
	require.Equal(t, migrationChecksum(incrementalV1), appliedChecksum(t, dsn, "schema_0001_add_name.up.sql"))
	require.Equal(t, int64(1), queryScalar(t, dsn,
		"SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'a' AND column_name = 'name'"))

	// 幂等：再跑一次不报错、不重复执行
	require.NoError(t, migrate(dsn, fsys, Options{}))
	require.Equal(t, int64(2), queryScalar(t, dsn, "SELECT count(*) FROM applied_migrations"))
}

// 已应用的文件内容被修改：拒绝启动，且修改后的语句不会执行。
func TestMigrateRejectsModifiedAppliedFile(t *testing.T) {
	dsn := scratchDSN(t)
	require.NoError(t, migrate(dsn, migrationFiles(baselineV1, incrementalV1), Options{}))

	err := migrate(dsn, migrationFiles(modifiedBaseline, incrementalV1), Options{})
	require.ErrorIs(t, err, ErrMigrationMismatch)

	// 库结构停留在首次应用时的版本
	require.Equal(t, int64(0), queryScalar(t, dsn,
		"SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'a' AND column_name = 'extra'"))
	require.Equal(t, migrationChecksum(baselineV1), appliedChecksum(t, dsn, "schema.up.sql"))
}

// 新增增量文件：按序号排在已有文件之后，正常执行。
func TestMigrateAppliesNewIncrementalFile(t *testing.T) {
	dsn := scratchDSN(t)
	require.NoError(t, migrate(dsn, fstest.MapFS{
		"schema.up.sql": &fstest.MapFile{Data: []byte(baselineV1)},
	}, Options{}))

	fsys := migrationFiles(baselineV1, incrementalV1)
	require.NoError(t, migrate(dsn, fsys, Options{}))

	require.Equal(t, int64(2), queryScalar(t, dsn, "SELECT count(*) FROM applied_migrations"))
	require.Equal(t, int64(1), queryScalar(t, dsn,
		"SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'a' AND column_name = 'name'"))
}

// 旧 runner 写入的记录没有校验和：默认拒绝启动；显式信任时回填，之后同样受校验保护。
func TestMigrateLegacyRecordWithoutChecksum(t *testing.T) {
	dsn := scratchDSN(t)
	fsys := fstest.MapFS{"schema.up.sql": &fstest.MapFile{Data: []byte(baselineV1)}}
	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	_, err = db.Exec("CREATE TABLE applied_migrations (name TEXT PRIMARY KEY, checksum TEXT, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO applied_migrations (name) VALUES ('schema.up.sql')")
	require.NoError(t, err)
	_ = db.Close()

	require.ErrorIs(t, migrate(dsn, fsys, Options{}), ErrMigrationUncheckedsummed)

	require.NoError(t, migrate(dsn, fsys, Options{TrustUncheckedsummed: true}))
	require.Equal(t, migrationChecksum(baselineV1), appliedChecksum(t, dsn, "schema.up.sql"))

	// 回填之后，内容再被修改同样会拒绝启动
	modified := fstest.MapFS{"schema.up.sql": &fstest.MapFile{Data: []byte(modifiedBaseline)}}
	require.ErrorIs(t, migrate(dsn, modified, Options{TrustUncheckedsummed: true}), ErrMigrationMismatch)
}

// 开发期两代旧基线校验和：放行并回填为当前校验和，后续增量正常执行。
func TestMigrateAcceptsLegacyBaselineChecksums(t *testing.T) {
	for _, recorded := range []string{
		"51df58632a1a294f1d1bb8686db6e3d7617d8beef9d64aaa59f072991748d881", // 5b92a1e
		"65e76991e13bee98b7147258fd1a72208b88dce36aa064156c0a7bf725312076", // 48b776d
		"0fdfa65aa29c3c6ddb4322e7b7ffe5eeaca194e825fdbefb25a3d09f2674c026", // 0fdfa65（仅注释差异，P3-7）
	} {
		t.Run(recorded[:12], func(t *testing.T) {
			dsn := scratchDSN(t)
			db, err := sql.Open("pgx", dsn)
			require.NoError(t, err)
			// 旧基线已建出 a 表，这里只伪造迁移记录，避免基线被重复执行。
			_, err = db.Exec("CREATE TABLE a (id INTEGER PRIMARY KEY)")
			require.NoError(t, err)
			_, err = db.Exec(`CREATE TABLE applied_migrations (
				name TEXT PRIMARY KEY, checksum TEXT, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`)
			require.NoError(t, err)
			_, err = db.Exec("INSERT INTO applied_migrations (name, checksum) VALUES ('schema.up.sql', $1)", recorded)
			require.NoError(t, err)
			_ = db.Close()

			require.NoError(t, migrate(dsn, migrationFiles(baselineV1, incrementalV1), Options{}))
			require.Equal(t, migrationChecksum(baselineV1), appliedChecksum(t, dsn, "schema.up.sql"))
			require.Equal(t, int64(1), queryScalar(t, dsn,
				"SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'a' AND column_name = 'name'"))
		})
	}
}

// 2026-12-09 合并版基线（b1f03b71…，即本轮改动前的 HEAD 内容）必须原样通过校验：
// 新功能字段只能进增量文件，不能回改已发布基线。这里直接校验嵌入文件的实际摘要。
func TestReleasedBaselineChecksumUnchanged(t *testing.T) {
	content, err := migrations.FS.ReadFile("schema.up.sql")
	require.NoError(t, err)
	require.Equal(t, "b1f03b71c33085a770f29158bfba6e2200e5fde785ab9365e3df379025b89620",
		migrationChecksum(string(content)),
		"schema.up.sql 已发布，禁止修改；新结构请写入新的 schema_000N_*.up.sql")
}

// 昨天版本的库（基线已应用、尚无增量）升级到当前版本：基线校验通过，仅执行新增量。
func TestMigrateUpgradesReleasedBaselineDatabase(t *testing.T) {
	dsn := scratchDSN(t)
	content, err := migrations.FS.ReadFile("schema.up.sql")
	require.NoError(t, err)
	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	_, err = db.Exec(string(content))
	require.NoError(t, err, "按已发布基线建库")
	_, err = db.Exec(`CREATE TABLE applied_migrations (
		name TEXT PRIMARY KEY, checksum TEXT, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`)
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO applied_migrations (name, checksum) VALUES ('schema.up.sql', $1)",
		migrationChecksum(string(content)))
	require.NoError(t, err)
	_ = db.Close()

	require.NoError(t, Migrate(dsn))
	require.Equal(t, int64(1), queryScalar(t, dsn,
		"SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'ingest_tasks' AND column_name = 'queued_at'"))
	require.Equal(t, migrationChecksum(string(content)), appliedChecksum(t, dsn, "schema.up.sql"))
}

// 从已发布基线升级到最新增量：schema_0005 必须清理存量 documents.name/repo_url 与 audit_logs.detail
// 中的 userinfo 明文凭据（P1-1），api_tokens.scope 列注释修正为 read，且 gen_version 列就位（P2-9）。
func TestMigrateSanitizesGitUserInfoOnUpgrade(t *testing.T) {
	dsn := scratchDSN(t)
	content, err := migrations.FS.ReadFile("schema.up.sql")
	require.NoError(t, err)
	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	_, err = db.Exec(string(content))
	require.NoError(t, err)
	_, err = db.Exec(`CREATE TABLE applied_migrations (
		name TEXT PRIMARY KEY, checksum TEXT, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO applied_migrations (name, checksum) VALUES ('schema.up.sql', $1)`,
		migrationChecksum(string(content)))
	require.NoError(t, err)

	_, err = db.Exec(`INSERT INTO users (username, password_hash) VALUES ('u1', 'h')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO knowledge_bases (name, created_by) VALUES ('kb1', (SELECT id FROM users WHERE username='u1'))`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO documents (kb_id, type, name, repo_url, created_by) VALUES (
		(SELECT id FROM knowledge_bases WHERE name='kb1'), 1,
		'https://oauth2:PATSECRET999@gitlab.example.com/group/repo.git',
		'https://oauth2:PATSECRET999@gitlab.example.com/group/repo.git',
		(SELECT id FROM users WHERE username='u1'))`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO documents (kb_id, type, name, repo_url, created_by) VALUES (
		(SELECT id FROM knowledge_bases WHERE name='kb1'), 1,
		'ssh://git:sshsecret777@git.example.com/g/r.git',
		'ssh://git:sshsecret777@git.example.com/g/r.git',
		(SELECT id FROM users WHERE username='u1'))`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO audit_logs (action, detail) VALUES (
		'document.create', '{"name":"https://oauth2:PATSECRET999@gitlab.example.com/group/repo.git"}'::jsonb)`)
	require.NoError(t, err)

	require.NoError(t, Migrate(dsn))

	require.Equal(t, "https://gitlab.example.com/group/repo.git", queryScalar(t, dsn,
		"SELECT repo_url FROM documents WHERE repo_url LIKE 'https://gitlab.example.com%'"))
	require.Equal(t, "ssh://git@git.example.com/g/r.git", queryScalar(t, dsn,
		"SELECT repo_url FROM documents WHERE repo_url LIKE 'ssh://%'"),
		"ssh:// 仅剥离密码，保留无密码用户名 git")
	require.Equal(t, int64(0), queryScalar(t, dsn,
		"SELECT count(*) FROM documents WHERE name LIKE '%PATSECRET999%' OR name LIKE '%sshsecret777%'"))
	require.Equal(t, int64(0), queryScalar(t, dsn,
		"SELECT count(*) FROM audit_logs WHERE detail::text LIKE '%PATSECRET999%'"))
	require.Equal(t, "https://gitlab.example.com/group/repo.git", queryScalar(t, dsn,
		"SELECT detail->>'name' FROM audit_logs WHERE action='document.create'"))
	require.Equal(t, int64(1), queryScalar(t, dsn,
		"SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'messages' AND column_name = 'gen_version'"))
	scopeComment, _ := queryScalar(t, dsn,
		"SELECT col_description('api_tokens'::regclass, attnum) FROM pg_attribute WHERE attrelid = 'api_tokens'::regclass AND attname = 'scope'").(string)
	require.Contains(t, scopeComment, "read")
	require.NotContains(t, scopeComment, "readonly")
}

// 未知的基线校验和（含更早的开发期基线）仍必须拒绝启动。
func TestMigrateRejectsUnknownLegacyBaselineChecksum(t *testing.T) {
	dsn := scratchDSN(t)
	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	_, err = db.Exec(`CREATE TABLE applied_migrations (
		name TEXT PRIMARY KEY, checksum TEXT, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`)
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO applied_migrations (name, checksum) VALUES ('schema.up.sql', 'deadbeef')")
	require.NoError(t, err)
	_ = db.Close()

	err = migrate(dsn, migrationFiles(baselineV1, incrementalV1), Options{})
	require.ErrorIs(t, err, ErrMigrationMismatch)
	require.Equal(t, "deadbeef", appliedChecksum(t, dsn, "schema.up.sql"))
}

// 多进程同时启动：并发执行同一组迁移，只有一个进程真正应用文件，其余全部成功返回。
func TestMigrateConcurrentRunners(t *testing.T) {
	dsn := scratchDSN(t)
	fsys := migrationFiles(baselineV1, incrementalV1)

	const runners = 4
	errs := make(chan error, runners)
	start := make(chan struct{})
	for i := 0; i < runners; i++ {
		go func() {
			<-start
			errs <- migrate(dsn, fsys, Options{})
		}()
	}
	close(start)
	for i := 0; i < runners; i++ {
		select {
		case err := <-errs:
			require.NoError(t, err)
		case <-time.After(30 * time.Second):
			t.Fatal("并发迁移超时")
		}
	}
	require.Equal(t, int64(2), queryScalar(t, dsn, "SELECT count(*) FROM applied_migrations"))
	require.Equal(t, migrationChecksum(baselineV1), appliedChecksum(t, dsn, "schema.up.sql"))
}
