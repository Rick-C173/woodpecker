//go:build integration

package database

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMigrateLockTimeoutOnAdvisoryLockIT 另一会话长期持有迁移 advisory lock 时，
// Migrate 不得无限期堆积等待，必须在有界时间因 lock_timeout（SQLSTATE 55P03）失败回滚且不留下半拉子迁移表。
func TestMigrateLockTimeoutOnAdvisoryLockIT(t *testing.T) {
	dsn := scratchDSN(t)
	raw := os.Getenv("TEST_DSN")
	admin, err := sql.Open("pgx", raw)
	require.NoError(t, err)
	defer admin.Close()

	ctx := context.Background()
	lockConn, err := admin.Conn(ctx)
	require.NoError(t, err)
	_, err = lockConn.ExecContext(ctx, "SELECT pg_advisory_lock(hashtext(current_database()))")
	require.NoError(t, err)

	errCh := make(chan error, 1)
	done := make(chan struct{})
	defer func() {
		// 无论成败/超时（t.Fatal 也会执行 defer）：先释放会话锁，再等在途迁移退出，避免残留锁与泄漏协程。
		_, _ = lockConn.ExecContext(context.Background(), "SELECT pg_advisory_unlock(hashtext(current_database()))")
		_ = lockConn.Close()
		<-done
	}()

	start := time.Now()
	go func() {
		defer close(done)
		errCh <- Migrate(dsn)
	}()

	select {
	case err = <-errCh:
	case <-time.After(24 * time.Second):
		t.Fatal("Migrate 在持锁超过 24s 后仍未返回：迁移会话缺少 lock_timeout 保护")
	}
	elapsed := time.Since(start)

	require.Error(t, err, "锁被外部持有时应在 lock_timeout 到期后报错退出，不能无限阻塞")
	var pgErr *pgconn.PgError
	require.True(t, errors.As(err, &pgErr), "应返回 PG 错误，实际 %T: %v", err, err)
	assert.Equal(t, "55P03", pgErr.Code, "期望 lock_not_available (55P03)，实际 SQLSTATE=%s msg=%s", pgErr.Code, pgErr.Message)
	assert.Less(t, elapsed, 22*time.Second)

	// 迁移整体回滚，不得在当前 schema 留下只有部分记录或空的 applied_migrations 表。
	// dsn 带 search_path=schema,public，在独立 schema 上检查。
	sdb, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	defer sdb.Close()
	var reg *string
	require.NoError(t, sdb.QueryRowContext(context.Background(), "SELECT to_regclass('applied_migrations')::text").Scan(&reg))
	assert.Nil(t, reg, "迁移失败回滚后不应留下已建但未完成迁移的 applied_migrations 表")
}
