//go:build ignore

// seed 向开发库注入演示种子数据（各角色演示账号），日常开发用 Makefile 调用：
//
//	go run scripts/seed.go dev   # 开发库（.env.development 的 DATABASE_URL）
//
// 生产库没有对应的种子脚本：固定的 root/root 生产种子已删除，首次初始化走
// BOOTSTRAP_MODE=env / web，兜底用 cmd/adminctl bootstrap。
//
// 流程：加载环境配置 → 执行迁移（与服务启动同一 runner）→ 单事务执行
// migrations/seed/seed_dev.sql。种子 SQL 本身幂等（唯一键冲突跳过），重复执行安全。
// 测试库（woodpecker_test）不使用本脚本：集成/探针测试自带数据准备并 TRUNCATE 全表，
// 预置数据会被清掉。
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib" // 注册 pgx driver（无参数 Exec 走简单查询协议，支持多语句）

	"woodpecker/internal/config"
	"woodpecker/internal/database"
)

func main() {
	// 兼容旧用法 `go run scripts/seed.go dev`；不带参数默认也是 dev
	if len(os.Args) > 1 && os.Args[1] != "dev" {
		fmt.Fprintln(os.Stderr, "用法: go run scripts/seed.go [dev]（生产库不提供种子脚本，请用 BOOTSTRAP_MODE=env/web 或 adminctl bootstrap）")
		os.Exit(1)
	}
	os.Setenv("APP_ENV", "development")

	const seedFile = "migrations/seed/seed_dev.sql"
	content, err := os.ReadFile(seedFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取种子文件失败（须在仓库根目录执行）: %v\n", err)
		os.Exit(1)
	}

	cfg := config.Load()
	dsn := cfg.DatabaseURL
	fmt.Printf("目标库: %s\n", maskDSN(dsn))

	if err := database.MigrateWithOptions(dsn, database.Options{
		TrustUncheckedsummed: cfg.MigrationsTrustUncheckedsummed,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "迁移失败: %v\n", err)
		os.Exit(1)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "连接数据库失败: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = db.Close() }()

	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "开启事务失败: %v\n", err)
		os.Exit(1)
	}
	if _, err := tx.ExecContext(context.Background(), string(content)); err != nil {
		_ = tx.Rollback()
		fmt.Fprintf(os.Stderr, "执行种子数据失败: %v\n", err)
		os.Exit(1)
	}
	if err := tx.Commit(); err != nil {
		fmt.Fprintf(os.Stderr, "提交事务失败: %v\n", err)
		os.Exit(1)
	}

	var users int
	_ = db.QueryRow(`SELECT count(*) FROM users`).Scan(&users)
	fmt.Printf("种子数据已应用: %s（当前用户数 %d）\n", seedFile, users)
}

// maskDSN 日志脱敏：只展示连接串中的库名部分（最后一个 / 之后、? 之前）。
func maskDSN(dsn string) string {
	start := -1
	for i := len(dsn) - 1; i >= 0; i-- {
		if dsn[i] == '/' {
			start = i + 1
			break
		}
	}
	end := len(dsn)
	for i := start; i >= 0 && i < len(dsn); i++ {
		if dsn[i] == '?' {
			end = i
			break
		}
	}
	if start < 0 {
		return dsn
	}
	return "…" + dsn[start:end]
}
