//go:build integration

package testdb

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"woodpecker/internal/model"
)

// TestSQLiteSchemaCoversModels 防漂移：GORM 模型新增字段但 schema_sqlite.sql 未同步时失败。
// 只在 SQLite 测试库上执行（PG 分支由自研迁移保证）。
func TestSQLiteSchemaCoversModels(t *testing.T) {
	db := OpenT(t)
	if db.Name() != "sqlite" {
		t.Skip("仅在 SQLite 测试库上校验 schema")
	}

	models := []any{
		&model.User{}, &model.UserAvatar{}, &model.Invite{}, &model.AuditLog{}, &model.Setting{},
		&model.UserGroup{}, &model.GroupMember{}, &model.KBGroupRole{},
		&model.KnowledgeBase{}, &model.KBMember{}, &model.APIToken{},
		&model.ModelService{}, &model.ModelEntry{},
		&model.Document{}, &model.DocumentFile{}, &model.IngestTask{}, &model.Chunk{},
		&model.Conversation{}, &model.Message{}, &model.MessageCitation{}, &model.Feedback{},
	}
	for _, m := range models {
		stmt := &gorm.Statement{DB: db}
		require.NoError(t, stmt.Parse(m))
		table := stmt.Schema.Table

		var tableCount int64
		require.NoError(t, db.Raw(
			"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table,
		).Scan(&tableCount).Error)
		require.Equal(t, int64(1), tableCount, "schema_sqlite.sql 缺少表 %s", table)

		type column struct {
			Name string `gorm:"column:name"`
		}
		var cols []column
		require.NoError(t, db.Raw("SELECT name FROM pragma_table_info(?)", table).Scan(&cols).Error)
		have := make(map[string]bool, len(cols))
		for _, c := range cols {
			have[c.Name] = true
		}
		for _, f := range stmt.Schema.Fields {
			if f.DBName == "" || f.DBName == "-" {
				continue
			}
			require.True(t, have[f.DBName], "表 %s 缺少列 %s（更新 schema_sqlite.sql）", table, f.DBName)
		}
	}
}
