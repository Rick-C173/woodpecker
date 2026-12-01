// Package testdb 集成测试的测试库基础件（阶段四工程减负-14）：动态清表替代硬编码表
// 清单——新增表不再需要同步 internal/integration 与 internal/repo 两处 TRUNCATE 清单
// （痛点 G1：忘记同步会造成跨用例脏数据）。
// 独立包（而非 internal/testutil）规避 import cycle：testutil 的 fake 反向依赖 repo，
// repo 的集成测试需要本包。
package testdb

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// TruncateAll 清空 public schema 下全部业务表（RESTART IDENTITY CASCADE）。
// 清单由 information_schema 动态生成，排除迁移记录表 applied_migrations。
// 仅集成测试（-tags=integration，独立测试库 woodpecker_test）使用。
func TruncateAll(db *gorm.DB) error {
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
