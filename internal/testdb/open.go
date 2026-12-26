//go:build integration

package testdb

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/jackc/pgx/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"woodpecker/internal/database"
)

//go:embed schema_sqlite.sql
var sqliteSchema string

// Open 创建包级测试库：TEST_DSN 为空走临时 SQLite（本地默认）；
// 非空走 PostgreSQL（CI postgres job 注入 TEST_DSN 跑真库集成测试，亦支持本地手工对拍）。
// 返回的 cleanup 必须在 m.Run 之后调用（TestMain 不能依赖 defer）。
func Open() (*gorm.DB, func(), error) {
	if dsn := os.Getenv("TEST_DSN"); dsn != "" {
		db, err := openPostgres(dsn)
		if err != nil {
			return nil, nil, err
		}
		sqlDB, err := db.DB()
		if err != nil {
			return nil, nil, err
		}
		return db, func() { _ = sqlDB.Close() }, nil
	}
	dir, err := os.MkdirTemp("", "woodpecker-it-*")
	if err != nil {
		return nil, nil, fmt.Errorf("创建 SQLite 临时目录: %w", err)
	}
	db, err := openSQLite(dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, nil, err
	}
	cleanup := func() {
		if sqlDB, derr := db.DB(); derr == nil {
			_ = sqlDB.Close()
		}
		_ = os.RemoveAll(dir)
	}
	return db, cleanup, nil
}

// OpenT 每个用例独立建库：SQLite 用 t.TempDir() 天然隔离，PG 复用 TEST_DSN 库。
func OpenT(t *testing.T) *gorm.DB {
	t.Helper()
	if dsn := os.Getenv("TEST_DSN"); dsn != "" {
		db, err := openPostgres(dsn)
		if err != nil {
			t.Fatalf("连接 PostgreSQL 测试库: %v", err)
		}
		sqlDB, err := db.DB()
		if err != nil {
			t.Fatalf("获取 PostgreSQL 底层连接池: %v", err)
		}
		// 与 SQLite 分支一致在用例结束时关闭池，避免每次新建池且不关闭导致连接线性增长。
		// t.Cleanup 后进先出：用例内后注册的 server/worker 停止清理先于关池执行。
		t.Cleanup(func() { _ = sqlDB.Close() })
		return db
	}
	db, err := openSQLite(t.TempDir())
	if err != nil {
		t.Fatalf("初始化 SQLite 测试库: %v", err)
	}
	// Windows 下必须先关连接再让 t.TempDir 删除文件
	t.Cleanup(func() {
		if sqlDB, derr := db.DB(); derr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

// validateTestDSN 在拨号/迁移前解析 DSN 数据库名（兼容 URL 百分号编码与 key=value 形式）。
func validateTestDSN(dsn string) error {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return fmt.Errorf("解析 TEST_DSN 失败: %w", err)
	}
	return validateTestDatabaseName(cfg.Database)
}

type pgMigrationState struct {
	once sync.Once
	err  error
}

var pgMigrationStates sync.Map // map[string]*pgMigrationState：进程内同一 DSN 只迁移一次

func migratePostgresOnce(dsn string) error {
	v, _ := pgMigrationStates.LoadOrStore(dsn, &pgMigrationState{})
	st := v.(*pgMigrationState)
	st.once.Do(func() {
		if err := database.Migrate(dsn); err != nil {
			st.err = fmt.Errorf("迁移 PostgreSQL 测试库: %w", err)
		}
	})
	return st.err
}

// openPostgres 真实 PostgreSQL + 自研迁移 + pgvector/pg_trgm 扩展。
func openPostgres(dsn string) (*gorm.DB, error) {
	if err := validateTestDSN(dsn); err != nil {
		return nil, err
	}
	db, err := database.Open(dsn, 20, 5, 30)
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	if err := migratePostgresOnce(dsn); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	_ = db.Exec("CREATE EXTENSION IF NOT EXISTS vector").Error
	_ = db.Exec("CREATE EXTENSION IF NOT EXISTS pg_trgm").Error
	return db, nil
}

// openSQLite 纯 Go SQLite（modernc）：单连接避免写锁竞争，执行 SQLite 全量 schema。
func openSQLite(dir string) (*gorm.DB, error) {
	dbPath := filepath.ToSlash(filepath.Join(dir, "woodpecker_test.db"))
	db, err := gorm.Open(sqlite.Open("file:"+dbPath), &gorm.Config{
		PrepareStmt: false,
		Logger:      logger.Discard,
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	// 单连接下 PRAGMA 对后续所有语句生效
	if err := db.Exec("PRAGMA foreign_keys = ON").Error; err != nil {
		return nil, fmt.Errorf("开启外键约束: %w", err)
	}
	if err := db.Exec("PRAGMA busy_timeout = 5000").Error; err != nil {
		return nil, fmt.Errorf("设置 busy_timeout: %w", err)
	}
	for _, stmt := range splitStatements(sqliteSchema) {
		if err := db.Exec(stmt).Error; err != nil {
			return nil, fmt.Errorf("执行 SQLite schema 失败: %w\nSQL: %s", err, stmt)
		}
	}
	return db, nil
}

// splitStatements 按分号拆分 schema 文件；本文件由仓库维护，语句内不出现分号。
func splitStatements(text string) []string {
	var b strings.Builder
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	parts := strings.Split(b.String(), ";")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}
