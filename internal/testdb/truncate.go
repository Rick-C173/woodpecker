// Package testdb 集成测试的测试库基础件（阶段四工程减负-14）：动态清表替代硬编码表
// 清单——新增表不再需要同步 internal/integration 与 internal/repo 两处 TRUNCATE 清单
// （痛点 G1：忘记同步会造成跨用例脏数据）。
// 独立包（而非 internal/testutil）规避 import cycle：testutil 的 fake 反向依赖 repo，
// repo 的集成测试需要本包。
package testdb

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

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
	// 检索测试触发的后台异步 HNSW 建索引（P2-15）在用例结束后仍可能处于 CIC 阶段，
	// 其表锁与 TRUNCATE 互斥，实测会形成 40P01 死锁。清表前取消本库仍在执行的测试后台
	// CIC 并等待其退出（查询走精确扫描即可，正确性不依赖索引是否已建）。
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var pids []int
		if err := db.Raw(`SELECT pid FROM pg_stat_activity
			WHERE datname = current_database() AND pid <> pg_backend_pid()
			  AND state = 'active' AND upper(query) LIKE 'CREATE INDEX CONCURRENTLY%ON CHUNKS%'`).Scan(&pids).Error; err != nil {
			break
		}
		if len(pids) == 0 {
			break
		}
		for _, pid := range pids {
			_ = db.Exec("SELECT pg_cancel_backend(?)", pid).Error
		}
		time.Sleep(50 * time.Millisecond)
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
	if err := db.Exec(stmt).Error; err != nil {
		return fmt.Errorf("清空表: %w", err)
	}
	return nil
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
