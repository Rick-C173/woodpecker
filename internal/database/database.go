// Package database 负责 GORM 连接与嵌入 SQL 迁移的执行（自研 runner，无第三方迁移依赖）。
package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // 注册 pgx driver（无参数 Exec 走简单查询协议，支持多语句）
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"woodpecker/migrations"
)

// 迁移失败原因。调用方按 %w 包装后返回，测试用 errors.Is 判定。
var (
	// ErrMigrationMismatch 已应用的迁移文件内容与当前版本不一致。
	ErrMigrationMismatch = errors.New("迁移文件内容与已应用版本不一致")
	// ErrMigrationUncheckedsummed 迁移记录没有校验和（旧版 runner 按文件名去重时写入）。
	ErrMigrationUncheckedsummed = errors.New("迁移记录缺少校验和")
)

// legacyBaselineChecksums 是开发期曾经写入过 applied_migrations 的 schema.up.sql 校验和。
// 2026-12-10 之前项目允许功能开发期把 patch 合并回基线，导致同一文件名的内容多次变化。
// 白名单内只保留结构已与当前基线一致（或可立即由幂等增量补齐）的历史版本：
//   - 5b92a1e（2026-12-04，合并 user_profile/admin_roles/... 等早期 patch；结构差异由 schema_0001 补齐）
//   - 48b776d（2026-12-05，多向量维度版本；结构差异由 schema_0001 补齐）
//   - 0fdfa65（2026-12-21 提交 35c8a6c～d62da30 之间短暂存在约 6 分钟的基线；与当前冻结基线仅注释差异、
//     表结构完全一致，无需结构补齐，但必须放行以免该窗口内启动过的库升级后报 ErrMigrationMismatch，P3-7）
//
// 更早的基线（a385bd8/720a93c/45e421e）缺少完整的增量链，不在兼容范围；
// 未知校验和仍按 ErrMigrationMismatch 拒绝启动，防止误把结构不明的库放行。
var legacyBaselineChecksums = map[string]string{
	"51df58632a1a294f1d1bb8686db6e3d7617d8beef9d64aaa59f072991748d881": "5b92a1e",
	"65e76991e13bee98b7147258fd1a72208b88dce36aa064156c0a7bf725312076": "48b776d",
	"0fdfa65aa29c3c6ddb4322e7b7ffe5eeaca194e825fdbefb25a3d09f2674c026": "0fdfa65(35c8a6c)",
}

// Open 建立 GORM 连接；连接池参数来自配置（数据库设计 §6，默认 20/5/30min）。
func Open(dsn string, maxOpen, maxIdle, maxLifetimeMinutes int) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		PrepareStmt: false, // 数据库设计：复杂手写 SQL 为主，关闭预编译缓存
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(maxOpen)
	sqlDB.SetMaxIdleConns(maxIdle)
	sqlDB.SetConnMaxLifetime(time.Duration(maxLifetimeMinutes) * time.Minute)
	return db, nil
}

// Options 迁移选项。
type Options struct {
	// TrustUncheckedsummed 允许没有校验和的旧迁移记录继续使用，并回填校验和。
	// 旧 runner 只按文件名去重，基线被改过也不会重跑，这类库的结构可能已经与当前文件不一致。
	// 默认拒绝启动并提示重建；仅在确认库结构与当前迁移文件一致时显式开启。
	TrustUncheckedsummed bool
}

// Migrate 按默认选项执行迁移。
func Migrate(dsn string) error { return MigrateWithOptions(dsn, Options{}) }

// MigrateWithOptions 按文件名字典序执行嵌入的 *.up.sql，已应用文件记录在 applied_migrations 表。
//
// 规则：
//   - schema.up.sql 是基线，发布后冻结、只增不改；后续变更写成独立文件
//     schema_0001_描述.up.sql（"." 的字典序小于 "_"，基线一定先于增量文件执行）；
//   - 每个文件记录内容的 SHA-256。已应用文件的校验和与当前内容不一致时拒绝启动：
//     修改已应用的文件不会在旧库上重跑，只会让新旧环境的结构悄悄分叉；
//   - 重复执行幂等、多进程并发安全（server 与 worker 同时启动不冲突）。
func MigrateWithOptions(dsn string, opts Options) error {
	return migrate(dsn, migrations.FS, opts)
}

func migrate(dsn string, fsys fs.FS, opts Options) error {
	ctx := context.Background() // 启动关键路径无超时约束
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("打开数据库连接: %w", err)
	}
	defer func() { _ = db.Close() }()

	if err := ensureMigrationsTable(ctx, db); err != nil {
		return fmt.Errorf("初始化迁移记录表: %w", err)
	}
	entries, err := fs.ReadDir(fsys, ".") // embed FS 目录已按文件名排序
	if err != nil {
		return fmt.Errorf("读取嵌入迁移: %w", err)
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".up.sql") {
			continue
		}
		content, err := fs.ReadFile(fsys, name)
		if err != nil {
			return fmt.Errorf("读取迁移 %s: %w", name, err)
		}
		applied, err := applyMigration(ctx, db, name, string(content), opts)
		if err != nil {
			return fmt.Errorf("执行迁移 %s: %w", name, err)
		}
		if applied {
			slog.Info("应用迁移", "file", name)
		}
	}
	slog.Info("数据库迁移完成")
	return nil
}

// migrationLockTimeoutSQL 限制单条迁移事务等待锁的最长时间；超时以 55P03 快速失败回滚并释放连接，由编排层重启重试。
// 不设置过短的 statement_timeout，避免大表正常数据清洗 DDL/DML 被误杀。
const migrationLockTimeoutSQL = "SET LOCAL lock_timeout = '15s'"

// ensureMigrationsTable 建迁移记录表并补 checksum 列。记录表独立于业务 schema（不进业务基线文件）；
// 建表与加列都必须在 advisory lock 内：并发的 CREATE TABLE IF NOT EXISTS 各自按快照判定，会撞 pg_type 唯一键。
func ensureMigrationsTable(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // Commit 后 Rollback 返回 ErrTxDone，无害

	// 拿 advisory lock 之前设置会话级锁超时（对后续 advisory 锁与 DDL 表锁同时生效），避免持锁进程/长事务把全部启动副本无限拖死。
	if _, err := tx.ExecContext(ctx, migrationLockTimeoutSQL); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext(current_database()))"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS applied_migrations (
	name       TEXT PRIMARY KEY,
	applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
)`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "ALTER TABLE applied_migrations ADD COLUMN IF NOT EXISTS checksum TEXT"); err != nil {
		return err
	}
	return tx.Commit()
}

// applyMigration 单事务内原子抢占并执行一个迁移文件：
// advisory lock（按库名散列，实例内各库互不影响）串行化并发进程；
// INSERT ... ON CONFLICT 抢占记录，抢到者执行文件内容，没抢到说明已有记录，转而校验内容未被修改。
func applyMigration(ctx context.Context, db *sql.DB, name, content string, opts Options) (bool, error) {
	sum := migrationChecksum(content)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }() // Commit 后 Rollback 返回 ErrTxDone，无害

	if _, err := tx.ExecContext(ctx, migrationLockTimeoutSQL); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext(current_database()))"); err != nil {
		return false, err
	}
	var claimed bool
	err = tx.QueryRowContext(ctx,
		`INSERT INTO applied_migrations (name, checksum) VALUES ($1, $2)
		ON CONFLICT (name) DO NOTHING RETURNING true`,
		name, sum,
	).Scan(&claimed)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, verifyApplied(ctx, tx, name, sum, opts)
	}
	if _, err := tx.ExecContext(ctx, content); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// verifyApplied 处理已有记录的文件：内容必须与已应用时一致。
// 旧 runner 写入的记录没有校验和，默认拒绝启动，仅在显式信任时回填后放行。
func verifyApplied(ctx context.Context, tx *sql.Tx, name, sum string, opts Options) error {
	var recorded sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT checksum FROM applied_migrations WHERE name = $1`, name).Scan(&recorded); err != nil {
		return err
	}
	if !recorded.Valid {
		if !opts.TrustUncheckedsummed {
			return fmt.Errorf("%w：无法确认库结构与当前文件一致。发布前的环境请重建数据库；确认一致时可设置 MIGRATIONS_TRUST_UNCHECKSUMMED=true 启动一次以回填",
				ErrMigrationUncheckedsummed)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE applied_migrations SET checksum = $1 WHERE name = $2`, sum, name); err != nil {
			return err
		}
		slog.Warn("旧迁移记录已按当前文件回填校验和；确认库结构无误后请移除 MIGRATIONS_TRUST_UNCHECKSUMMED",
			"file", name, "checksum", shortChecksum(sum))
		return tx.Commit()
	}
	if recorded.String != sum {
		// 仅对白名单内的历史基线内容放行。这里只回填 checksum，不重跑基线；
		// 结构差异（如有）由紧随其后的增量迁移（schema_0001 等）幂等补齐。
		if legacy, ok := legacyBaselineChecksums[recorded.String]; ok && name == "schema.up.sql" {
			slog.Warn("检测到开发期旧基线校验和，按兼容升级处理；结构差异由增量迁移补齐",
				"file", name, "baseline", legacy, "recorded", shortChecksum(recorded.String))
			if _, err := tx.ExecContext(ctx, `UPDATE applied_migrations SET checksum = $1 WHERE name = $2`, sum, name); err != nil {
				return err
			}
			return tx.Commit()
		}
		return fmt.Errorf("%w（已应用 %s，当前 %s）。已发布的迁移文件不可修改，请把变更写成新的迁移文件",
			ErrMigrationMismatch, shortChecksum(recorded.String), shortChecksum(sum))
	}
	return nil
}

// migrationChecksum 迁移文件内容的 SHA-256（十六进制）。
func migrationChecksum(content string) string {
	h := sha256.Sum256([]byte(content))
	return hex.EncodeToString(h[:])
}

// shortChecksum 日志用的短校验和。
func shortChecksum(sum string) string {
	if len(sum) > 12 {
		return sum[:12]
	}
	return sum
}
