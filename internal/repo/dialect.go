package repo

import "gorm.io/gorm"

// dialectSQLite SQLite 测试库的 GORM 方言名（生产运行时只有 postgres）。
const dialectSQLite = "sqlite"

// isSQLiteDB 当前连接是否 SQLite（仅集成测试会出现）。
func isSQLiteDB(db *gorm.DB) bool { return db.Name() == dialectSQLite }
