// Package testdb 集成测试的测试库基础件（阶段四工程减负-14）：动态清表替代硬编码表
// 清单——新增表不再需要同步 internal/integration 与 internal/repo 两处 TRUNCATE 清单
// （痛点 G1：忘记同步会造成跨用例脏数据）。
// 独立包（而非 internal/testutil）规避 import cycle：testutil 的 fake 反向依赖 repo，
// repo 的集成测试需要本包。
package testdb

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

const (
	maxTruncateAttempts  = 5
	truncateRetryBackoff = 50 * time.Millisecond
)

// cancelRunningIndexDDL 尽力取消本库正在执行的并发索引创建/删除（CIC/DIC 表锁与 TRUNCATE 互斥）。
// 用语句前缀匹配（CREATE/DROP 开头），避免把自身或并发的 pg_stat_activity 监控 SELECT 误判为 DDL。
func cancelRunningIndexDDL(db *gorm.DB) {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var pids []int
		if err := db.Raw(`SELECT pid FROM pg_stat_activity
			WHERE datname = current_database() AND pid <> pg_backend_pid()
			  AND state = 'active' AND (
			      upper(query) LIKE 'CREATE INDEX CONCURRENTLY%'
			      OR upper(query) LIKE 'DROP INDEX CONCURRENTLY%'
			  )`).Scan(&pids).Error; err != nil {
			return
		}
		if len(pids) == 0 {
			return
		}
		for _, pid := range pids {
			_ = db.Exec("SELECT pg_cancel_backend(?)", pid).Error
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func isDeadlockError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40P01"
}

// TruncateAll 清空全部业务表：PostgreSQL 用 TRUNCATE ... RESTART IDENTITY CASCADE，
// SQLite（集成测试默认）用 DELETE + sqlite_sequence 重置自增。
// 仅集成测试（-tags=integration）使用。
func TruncateAll(db *gorm.DB) error {
	if db.Name() == "sqlite" {
		return truncateSQLite(db)
	}
	var dbName string
	if err := db.Raw(`SELECT current_database()`).Scan(&dbName).Error; err != nil {
		return fmt.Errorf("读取当前数据库名: %w", err)
	}
	if err := validateTestDatabaseName(dbName); err != nil {
		return err
	}
	var tables []string
	err := db.Raw(`SELECT tablename FROM pg_tables
		WHERE schemaname = 'public' AND tablename <> 'applied_migrations'
		ORDER BY tablename`).Scan(&tables).Error
	if err != nil {
		return fmt.Errorf("读取业务表清单: %w", err)
	}
	if len(tables) == 0 {
		return nil
	}
	stmt := "TRUNCATE " + strings.Join(tables, ", ") + " RESTART IDENTITY CASCADE"

	// 检索测试的后台异步 HNSW DDL 在清表取消循环结束后仍可能启动（TOCTOU 窗口或阻塞在
	// 进程内信号量上的 goroutine），与多表 TRUNCATE 形成锁环被 PG 判 40P01 并回滚当前单语句事务。
	// TRUNCATE 在自动提交下失败后连接可直接复用；仅对 40P01 做有界重试并在重试前再次取消在跑的
	// CIC/DIC，其他 SQL 错误立即返回。检索 SQL、索引定义与向量索引创建逻辑均不受影响。
	var lastErr error
	for attempt := 0; attempt < maxTruncateAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(truncateRetryBackoff)
		}
		cancelRunningIndexDDL(db)
		if err := db.Exec(stmt).Error; err != nil {
			lastErr = err
			if isDeadlockError(err) {
				continue
			}
			return fmt.Errorf("清空表: %w", err)
		}
		return nil
	}
	return fmt.Errorf("清空表: %w", lastErr)
}

// truncateSQLite 关闭外键约束后逐表 DELETE，并重置 sqlite_sequence（AUTOINCREMENT 计数）。
func truncateSQLite(db *gorm.DB) error {
	var tables []string
	if err := db.Raw(`SELECT name FROM sqlite_master
		WHERE type = 'table' AND name NOT LIKE 'sqlite_%'
		ORDER BY name`).Scan(&tables).Error; err != nil {
		return fmt.Errorf("读取 SQLite 表清单: %w", err)
	}
	if err := db.Exec("PRAGMA foreign_keys = OFF").Error; err != nil {
		return fmt.Errorf("关闭外键约束: %w", err)
	}
	for _, t := range tables {
		if err := db.Exec(`DELETE FROM "` + strings.ReplaceAll(t, `"`, `""`) + `"`).Error; err != nil {
			_ = db.Exec("PRAGMA foreign_keys = ON")
			return fmt.Errorf("清空表 %s: %w", t, err)
		}
	}
	// sqlite_sequence 在尚未创建 AUTOINCREMENT 表时不存在，忽略错误即可
	_ = db.Exec("DELETE FROM sqlite_sequence").Error
	if err := db.Exec("PRAGMA foreign_keys = ON").Error; err != nil {
		return fmt.Errorf("恢复外键约束: %w", err)
	}
	return nil
}
