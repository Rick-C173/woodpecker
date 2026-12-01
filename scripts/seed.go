//go:build ignore

// seed 向指定环境的数据库注入初始种子数据（初始账号），日常开发/部署用 Makefile 调用：
//
//	go run scripts/seed.go dev   # 开发库（.env.development 的 DATABASE_URL）
//	go run scripts/seed.go prod  # 正式库（.env.production 的 DATABASE_URL）
//
// 流程：加载环境配置 → 执行 migrations/schema.up.sql（幂等建表）→
// 单事务执行 migrations/seed/seed_<env>.sql。种子 SQL 本身幂等
// （唯一键冲突跳过），重复执行安全。测试库（woodpecker_test）不使用本脚本：
// 集成/探针测试自带数据准备并 TRUNCATE 全表，预置数据会被清掉。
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
	env := "dev"
	if len(os.Args) > 1 {
		env = os.Args[1]
	}
	switch env {
	case "dev":
		os.Setenv("APP_ENV", "development")
	case "prod":
		os.Setenv("APP_ENV", "production")
	default:
		fmt.Fprintf(os.Stderr, "用法: go run scripts/seed.go [dev|prod]\n")
		os.Exit(1)
	}

	seedFile := fmt.Sprintf("migrations/seed/seed_%s.sql", env)
	content, err := os.ReadFile(seedFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取种子文件失败（须在仓库根目录执行）: %v\n", err)
		os.Exit(1)
	}

	cfg := config.Load()
	dsn := cfg.DatabaseURL
	fmt.Printf("目标库: %s\n", maskDSN(dsn))

	if err := database.Migrate(dsn); err != nil {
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
