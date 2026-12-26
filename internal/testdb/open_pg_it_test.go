//go:build integration

package testdb

import (
	"bytes"
	"database/sql"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
)

func requirePGTestDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_DSN")
	if dsn == "" {
		t.Skip("TEST_DSN 未设置：跳过 PostgreSQL 连接生命周期测试")
	}
	return dsn
}

// TestOpenTClosesPostgresPool 验证 OpenT 在 PG 分支为每个用例注册的 Cleanup 真正关闭底层 *sql.DB，
// 用例结束后物理连接从 pg_stat_activity 消失，避免连接数随用例数线性增长直至 too many clients。
func TestOpenTClosesPostgresPool(t *testing.T) {
	dsn := requirePGTestDSN(t)
	admin, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	require.NoError(t, admin.Ping())

	otherConns := func() int {
		var n int
		if err := admin.QueryRow(`SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND pid <> pg_backend_pid()`).Scan(&n); err != nil {
			return -1
		}
		return n
	}
	baselineConns := otherConns()
	require.GreaterOrEqual(t, baselineConns, 0)

	for i := 0; i < 3; i++ {
		var sqlDB *sql.DB
		var pid int
		t.Run(fmt.Sprintf("round_%d", i), func(t *testing.T) {
			db := OpenT(t)
			require.Equal(t, "postgres", db.Name())
			var derr error
			sqlDB, derr = db.DB()
			require.NoError(t, derr)
			require.NoError(t, sqlDB.QueryRow("SELECT pg_backend_pid()").Scan(&pid))
			require.GreaterOrEqual(t, sqlDB.Stats().OpenConnections, 1)
		})

		// 子测试返回即其 t.Cleanup 已执行完毕：池必须已关闭且物理后端已退出。
		// 放到独立校验子测试里跑，单轮断言失败不阻断后续轮次，可一次看到连接随轮次累积泄漏。
		t.Run(fmt.Sprintf("round_%d_cleanup_check", i), func(t *testing.T) {
			require.ErrorContains(t, sqlDB.Ping(), "database is closed", "OpenT 返回的池必须在 t.Cleanup 关闭")
			require.Zero(t, sqlDB.Stats().OpenConnections)
			require.Eventually(t, func() bool {
				var n int
				if err := admin.QueryRow("SELECT count(*) FROM pg_stat_activity WHERE pid = $1", pid).Scan(&n); err != nil {
					return false
				}
				return n == 0
			}, 2*time.Second, 25*time.Millisecond, "pg_stat_activity 中对应后端 pid=%d 应退出", pid)
		})
		t.Logf("round_%d 结束后库内其它连接数: before=%d after=%d", i, baselineConns, otherConns())
	}
	require.Eventually(t, func() bool { return otherConns() == baselineConns }, 2*time.Second, 50*time.Millisecond,
		"3 轮 OpenT 结束后连接数应回落到基线 %d，实测 %d", baselineConns, otherConns())
}

type lockedLogBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedLogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *lockedLogBuffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.Reset()
}

// TestOpenPostgresMigratesOncePerDSN 验证同一 DSN 在一个测试进程内只执行一次 database.Migrate。
func TestOpenPostgresMigratesOncePerDSN(t *testing.T) {
	dsn := requirePGTestDSN(t)
	cfg, err := pgx.ParseConfig(dsn)
	require.NoError(t, err)
	u, err := url.Parse(cfg.ConnString())
	require.NoError(t, err)
	q := u.Query()
	// 用唯一 application_name 构造本进程未见过的新 DSN key，保证 -count=2/3 重跑时互不污染。
	q.Set("application_name", fmt.Sprintf("testdb-once-%d", time.Now().UnixNano()))
	u.RawQuery = q.Encode()
	uniqueDSN := u.String()

	logs := &lockedLogBuffer{}
	prevLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelInfo})))
	t.Cleanup(func() { slog.SetDefault(prevLogger) })

	db1, err := openPostgres(uniqueDSN)
	require.NoError(t, err)
	sqlDB1, err := db1.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB1.Close() })
	require.Contains(t, logs.String(), "数据库迁移完成", "首次打开新 DSN 应执行迁移")

	logs.Reset()
	db2, err := openPostgres(uniqueDSN)
	require.NoError(t, err)
	sqlDB2, err := db2.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB2.Close() })
	require.NotContains(t, logs.String(), "数据库迁移完成", "同一 DSN 第二次打开不得重复执行迁移")
	require.NoError(t, sqlDB1.Ping())
	require.NoError(t, sqlDB2.Ping())
}

// TestOpenPostgresConcurrentOpenMigratesOnce 并发首次打开同一新 DSN 时只迁移一次且全部成功。
func TestOpenPostgresConcurrentOpenMigratesOnce(t *testing.T) {
	dsn := requirePGTestDSN(t)
	cfg, err := pgx.ParseConfig(dsn)
	require.NoError(t, err)
	u, err := url.Parse(cfg.ConnString())
	require.NoError(t, err)
	q := u.Query()
	q.Set("application_name", fmt.Sprintf("testdb-conc-%d", time.Now().UnixNano()))
	u.RawQuery = q.Encode()
	uniqueDSN := u.String()

	logs := &lockedLogBuffer{}
	prevLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelInfo})))
	t.Cleanup(func() { slog.SetDefault(prevLogger) })

	const workers = 8
	dbs := make([]*sql.DB, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			gdb, err := openPostgres(uniqueDSN)
			if err != nil {
				errs[idx] = err
				return
			}
			dbs[idx], errs[idx] = gdb.DB()
		}(i)
	}
	wg.Wait()
	for i := 0; i < workers; i++ {
		if dbs[i] != nil {
			t.Cleanup(func(sqlDB *sql.DB) func() { return func() { _ = sqlDB.Close() } }(dbs[i]))
		}
		require.NoError(t, errs[i])
	}
	require.Equal(t, 1, strings.Count(logs.String(), "数据库迁移完成"), "8 路并发首次打开同一 DSN 应只执行一次迁移")
}
