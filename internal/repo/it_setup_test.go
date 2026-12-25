//go:build integration

// 仓储层真库集成测试环境（TestMain）：
//   - 默认（未设置 TEST_DSN）使用临时 SQLite（internal/testdb.Open），无需 PostgreSQL
//   - TEST_DSN 指向 PostgreSQL 时走真库路径（CI postgres job 会注入 TEST_DSN，亦支持本地对拍）
package repo

import (
	"log"
	"os"
	"testing"
	"time"

	"github.com/pgvector/pgvector-go"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"woodpecker/internal/model"
	"woodpecker/internal/testdb"
)

var itDB *gorm.DB

func TestMain(m *testing.M) {
	db, cleanup, err := testdb.Open()
	if err != nil {
		log.Fatalf("初始化集成测试库: %v", err)
	}
	itDB = db
	code := m.Run()
	cleanup()
	os.Exit(code)
}

// itTruncate 清空业务表（每测试独立数据）。
// 阶段四-14：清单由 information_schema 动态生成（testutil.TruncateAll），替代原硬编码
// 21 张表清单——新增表不再需要同步此处与 internal/integration/setup_test.go。
func itTruncate(t *testing.T) {
	t.Helper()
	if err := testdb.TruncateAll(itDB); err != nil {
		t.Fatalf("清空表失败: %v", err)
	}
}

func itCount(t *testing.T, sql string) int64 {
	t.Helper()
	var n int64
	if err := itDB.Raw(sql).Scan(&n).Error; err != nil {
		t.Fatalf("计数查询失败: %v", err)
	}
	return n
}

func itStr(s string) *string { return &s }

// itInsertChunk 方言感知写入单个分块：
// PostgreSQL 用 ?::vector；SQLite 用 BLOB（little-endian float32）。
func itInsertChunk(t *testing.T, db *gorm.DB, c *model.Chunk) {
	t.Helper()
	now := time.Now()
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	if c.UpdatedAt.IsZero() {
		c.UpdatedAt = now
	}
	if c.EmbeddingDim == 0 {
		c.EmbeddingDim = len(c.Embedding)
	}
	if isSQLiteDB(db) {
		require.NoError(t, db.Exec(`INSERT INTO chunks
			(document_id, kb_id, file_id, content, chunk_index, token_count, file_path, line_start, line_end, heading_path, embedding, embedding_dim, embedding_entry_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.DocumentID, c.KBID, c.FileID, c.Content, c.ChunkIndex, c.TokenCount, c.FilePath,
			c.LineStart, c.LineEnd, c.HeadingPath, model.EncodeVector(c.Embedding), c.EmbeddingDim, c.EmbeddingEntryID,
			c.CreatedAt, c.UpdatedAt).Error)
		return
	}
	require.NoError(t, db.Exec(`INSERT INTO chunks
		(document_id, kb_id, file_id, content, chunk_index, token_count, file_path, line_start, line_end, heading_path, embedding, embedding_dim, embedding_entry_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?::vector, ?, ?, ?, ?)`,
		c.DocumentID, c.KBID, c.FileID, c.Content, c.ChunkIndex, c.TokenCount, c.FilePath,
		c.LineStart, c.LineEnd, c.HeadingPath, pgvector.NewVector(c.Embedding), c.EmbeddingDim, c.EmbeddingEntryID,
		c.CreatedAt, c.UpdatedAt).Error)
}
