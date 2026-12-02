//go:build ignore

// seed_e2e 为 P2-C E2E 冒烟准备数据：
//  1. 执行迁移 + migrations/seed/seed_e2e.sql（root/root 管理员，已过强制改密）；
//  2. 写入指向 mock-llm（默认 http://127.0.0.1:9999/v1）的默认 chat/embedding 模型条目。
//
// 用法（仓库根目录）：
//
//	APP_ENV=e2e DATABASE_URL=... ENCRYPTION_KEY=... go run scripts/seed_e2e.go
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"

	"woodpecker/internal/config"
	"woodpecker/internal/crypto"
	"woodpecker/internal/database"
)

const (
	mockServiceName = "e2e-mock"
	mockChatModel   = "mock-chat"
	mockEmbedModel  = "mock-embedding"
)

func main() {
	if os.Getenv("APP_ENV") == "" {
		os.Setenv("APP_ENV", "e2e")
	}
	baseURL := os.Getenv("E2E_MOCK_BASE_URL")
	if baseURL == "" {
		baseURL = "http://127.0.0.1:9999/v1"
	}

	cfg := config.Load()
	if err := database.Migrate(cfg.DatabaseURL); err != nil {
		fatal("迁移失败: %v", err)
	}
	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		fatal("连接数据库失败: %v", err)
	}
	defer func() { _ = db.Close() }()

	seedSQL, err := os.ReadFile("migrations/seed/seed_e2e.sql")
	if err != nil {
		fatal("读取 seed_e2e.sql 失败（须在仓库根目录执行）: %v", err)
	}
	if _, err := db.ExecContext(context.Background(), string(seedSQL)); err != nil {
		fatal("执行 seed_e2e.sql 失败: %v", err)
	}

	cipher, err := crypto.NewAESGCM(cfg.EncryptionKey)
	if err != nil {
		fatal("初始化加密器失败: %v", err)
	}
	encKey, err := cipher.Encrypt([]byte("mock-api-key"))
	if err != nil {
		fatal("加密 mock API Key 失败: %v", err)
	}

	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO model_services (name, base_url, api_key_enc, enabled, created_at, updated_at)
		SELECT $1::text, $2::text, $3::bytea, TRUE, now(), now()
		WHERE NOT EXISTS (SELECT 1 FROM model_services WHERE name = $1::text)`,
		mockServiceName, baseURL, encKey); err != nil {
		fatal("写入模型服务失败: %v", err)
	}
	var serviceID int64
	if err := db.QueryRowContext(ctx,
		`SELECT id FROM model_services WHERE name = $1 ORDER BY id DESC LIMIT 1`, mockServiceName).Scan(&serviceID); err != nil {
		fatal("读取模型服务 ID 失败: %v", err)
	}

	// 默认 chat（purpose=1）与 embedding（purpose=2）；部分唯一索引保证每用途只有一个默认。
	entries := []struct {
		purpose int16
		model   string
		params  string
	}{
		{1, mockChatModel, `{"temperature":0}`},
		{2, mockEmbedModel, `{"dimensions":1024}`},
	}
	for _, e := range entries {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO model_entries (service_id, purpose, model_name, params, is_default, created_at, updated_at)
			VALUES ($1, $2, $3, $4::jsonb, TRUE, now(), now())
			ON CONFLICT (purpose) WHERE is_default
			DO UPDATE SET service_id = EXCLUDED.service_id, model_name = EXCLUDED.model_name,
			              params = EXCLUDED.params, updated_at = now()`,
			serviceID, e.purpose, e.model, e.params); err != nil {
			fatal("写入默认模型条目失败（purpose=%d）: %v", e.purpose, err)
		}
	}
	fmt.Printf("E2E 种子完成：root/root，mock 模型服务 %s（%s）\n", mockServiceName, baseURL)
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
