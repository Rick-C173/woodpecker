//go:build integration

package testdb

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestTruncateAllSurvivesConcurrentIndexLock 在真实 PostgreSQL 上确定性构造后台索引 DDL 与 TRUNCATE
// 的锁等待环（与 -count=2 中后台 HNSW CIC 撞 TRUNCATE 触发 40P01 的锁机制相同）：
//
//   - 会话 B 在 chunks 上持有 ShareUpdateExclusiveLock（CIC 扫描/等待阶段持有的锁级别）；
//   - TruncateAll 先开始 TRUNCATE，已拿到排在 chunks 前的 api_tokens 的 AccessExclusiveLock，随后在 chunks 上等锁；
//   - 会话 B 随即读取 api_tokens（CIC 内部阶段查询/访问其他对象的等价加锁动作），阻塞在 TRUNCATE 已持有的锁上；
//   - 因 TRUNCATE 先进入锁等待约数十毫秒，其 1s deadlock_timeout 先触发，PG 杀死 TRUNCATE 报 40P01。
//
// 期望 TruncateAll 对该死锁自动有界恢复并完成真正的清表，不把 40P01 抛给业务测试；同时用 settings 哨兵行
// 验证它没有“吞掉错误却没清表”。TEST_DSN 非空（PG CI / 本地 PG）下运行，不跳过。
func TestTruncateAllSurvivesConcurrentIndexLock(t *testing.T) {
	if os.Getenv("TEST_DSN") == "" {
		t.Skip("TEST_DSN 未设置：跳过 PostgreSQL 清表死锁恢复测试")
	}

	db := OpenT(t)
	require.Equal(t, "postgres", db.Name(), "本测试必须运行在 PostgreSQL 上")
	require.NoError(t, TruncateAll(db), "前置清理基线应成功")

	const canaryKey = "e02_deadlock_canary"
	require.NoError(t, db.Exec(`INSERT INTO settings (key, value) VALUES (?, '1')
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, canaryKey).Error)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	sqlDB, err := db.DB()
	require.NoError(t, err)
	connB, err := sqlDB.Conn(ctx)
	require.NoError(t, err)
	// 先注册 connB 释放清理，再注册哨兵清理（LIFO 让哨兵清理先跑，最后确保事务一定回滚关连接）。
	t.Cleanup(func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer rcancel()
		_, _ = connB.ExecContext(rctx, "ROLLBACK")
		_ = connB.Close()
	})
	t.Cleanup(func() {
		_ = db.Exec(`DELETE FROM settings WHERE key = ?`, canaryKey).Error
	})

	_, err = connB.ExecContext(ctx, "BEGIN")
	require.NoError(t, err)
	_, err = connB.ExecContext(ctx, "LOCK TABLE chunks IN SHARE UPDATE EXCLUSIVE MODE")
	require.NoError(t, err)

	truncateCh := make(chan error, 1)
	go func() { truncateCh <- TruncateAll(db) }()

	// 等到 TRUNCATE 已进入锁等待：已持有 api_tokens 的 AccessExclusiveLock，正等 chunks 的锁。
	// 单条 SQL 原子读取 pg_stat_activity + pg_locks，避免两次查询间状态变化。
	waitSQL := `SELECT count(*) FROM pg_stat_activity a
		WHERE a.datname = current_database() AND a.pid <> pg_backend_pid()
		  AND a.state = 'active' AND upper(a.query) LIKE 'TRUNCATE%' AND a.wait_event_type = 'Lock'
		  AND EXISTS (SELECT 1 FROM pg_locks l WHERE l.pid = a.pid AND l.locktype = 'relation'
		              AND l.granted AND l.mode = 'AccessExclusiveLock' AND l.relation = 'api_tokens'::regclass)
		  AND EXISTS (SELECT 1 FROM pg_locks l WHERE l.pid = a.pid AND l.locktype = 'relation'
		              AND NOT l.granted AND l.relation = 'chunks'::regclass)`
	require.Eventually(t, func() bool {
		var n int
		if err := db.Raw(waitSQL).Scan(&n).Error; err != nil {
			return false
		}
		return n >= 1
	}, 3*time.Second, 5*time.Millisecond, "应观察到 TRUNCATE 持 api_tokens 锁并在 chunks 上等待")

	// 会话 B 现在去读 TRUNCATE 已持有的 api_tokens：闭合死锁环，且因启动等待晚于 TRUNCATE，
	// PG 死锁检测器先杀掉 TRUNCATE，本 SELECT 随后解除阻塞正常返回。
	selectCtx, selectCancel := context.WithTimeout(context.Background(), 5*time.Second)
	_, selErr := connB.ExecContext(selectCtx, `SELECT count(*) FROM api_tokens`)
	selectCancel()
	// 立即释放会话 B 仍持有的 chunks / api_tokens 锁，不阻碍下一轮重试 TRUNCATE。
	rbCtx, rbCancel := context.WithTimeout(context.Background(), 3*time.Second)
	_, rbErr := connB.ExecContext(rbCtx, "ROLLBACK")
	rbCancel()

	require.NoError(t, selErr, "闭合死锁环的会话 B 应在 TRUNCATE 被判为死锁受害者后正常完成")
	require.NoError(t, rbErr)

	var truncateErr error
	select {
	case truncateErr = <-truncateCh:
	case <-time.After(10 * time.Second):
		t.Fatal("TruncateAll 死锁后长时间未返回")
	}
	require.NoError(t, truncateErr, "TruncateAll 不应把可恢复的并发索引 DDL 死锁 40P01 直接抛给测试")

	var remain int
	require.NoError(t, db.Raw(`SELECT count(*) FROM settings WHERE key = ?`, canaryKey).Scan(&remain).Error)
	require.Zero(t, remain, "清表必须真实完成（哨兵行被删除），不能只是吞掉 40P01 错误")
}
