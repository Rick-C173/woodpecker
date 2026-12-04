//go:build integration

// 集成测试环境准备：默认 SQLite（internal/testdb.OpenT，用例级独立库）；
// TEST_DSN 非空时走 PostgreSQL（手工对拍）。
package integration_test

import (
	"testing"

	"gorm.io/gorm"

	"woodpecker/internal/testdb"
)

type gormDB = gorm.DB

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	return testdb.OpenT(t)
}

func truncateAll(db *gorm.DB) {
	// SQLite 用例库天然独立；PG 对拍时仍需清表
	if err := testdb.TruncateAll(db); err != nil {
		panic(err) // 清表失败：用例数据不可信，直接终止（与 t.Fatalf 同效）
	}
}
