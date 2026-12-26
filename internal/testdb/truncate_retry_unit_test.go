package testdb

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

// TestTruncateAllDeadlockRetryPolicy 用内存 driver 向 TRUNCATE 注入 SQLSTATE 40P01，
// 验证清表遇到死锁时有界重试而非直接报错，同时非死锁错误绝不盲目重试。
func TestTruncateAllDeadlockRetryPolicy(t *testing.T) {
	isTruncate := func(q string) bool {
		return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(q)), "TRUNCATE")
	}

	t.Run("首次 40P01 后自动重试并成功清表", func(t *testing.T) {
		t.Setenv("TESTDB_ALLOW_NON_TEST_DB", "")
		// 注入持久化哨兵：若只是吞掉错误而不重发 TRUNCATE，attempts 仍为 1 会失败。
		db, st := openFakePostgresGorm(t, "woodpecker_test")
		attempt := 0
		st.execFn = func(q string) error {
			if isTruncate(q) {
				attempt++
				if attempt == 1 {
					return &pgconn.PgError{Code: "40P01", Message: "deadlock detected"}
				}
			}
			return nil
		}
		err := TruncateAll(db)
		require.NoError(t, err, "首次 40P01 被 PG 回滚当前事务后，重试清表应成功")
		require.Equal(t, 2, st.truncateCount(), "必须真实重发一次 TRUNCATE，不能吞掉错误假装成功")
	})

	t.Run("持续 40P01 有限重试后返回错误不死循环", func(t *testing.T) {
		t.Setenv("TESTDB_ALLOW_NON_TEST_DB", "")
		db, st := openFakePostgresGorm(t, "woodpecker_test")
		st.execFn = func(q string) error {
			if isTruncate(q) {
				return &pgconn.PgError{Code: "40P01", Message: "deadlock detected"}
			}
			return nil
		}
		err := TruncateAll(db)
		require.Error(t, err, "持续死锁最终仍失败时必须返回错误")
		var pgErr *pgconn.PgError
		require.True(t, errors.As(err, &pgErr), "最终错误应保留底层 pgconn.PgError 供 errors.As 判定")
		require.Equal(t, "40P01", pgErr.Code)
		require.Greater(t, st.truncateCount(), 1, "40P01 至少应触发一次重试")
		require.LessOrEqual(t, st.truncateCount(), 10, "重试次数必须有上界，不能无限重试")
	})

	t.Run("非 40P01 错误不盲目重试", func(t *testing.T) {
		t.Setenv("TESTDB_ALLOW_NON_TEST_DB", "")
		db, st := openFakePostgresGorm(t, "woodpecker_test")
		st.execFn = func(q string) error {
			if isTruncate(q) {
				return &pgconn.PgError{Code: "42501", Message: "permission denied for table"}
			}
			return nil
		}
		err := TruncateAll(db)
		require.Error(t, err)
		require.Equal(t, 1, st.truncateCount(), "权限等非死锁错误不得重试掩盖")
	})
}
