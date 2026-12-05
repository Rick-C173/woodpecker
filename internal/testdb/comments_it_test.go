//go:build integration

package testdb

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestPostgresSchemaCommentsComplete 防止新增表/字段漏写 COMMENT ON。
// SQLite 测试库不支持 PostgreSQL 注释，因此仅在 TEST_DSN 真库路径执行。
func TestPostgresSchemaCommentsComplete(t *testing.T) {
	db := OpenT(t)
	if db.Name() != "postgres" {
		t.Skip("仅 PostgreSQL 校验表/字段注释")
	}

	var missingTables []string
	require.NoError(t, db.Raw(`
		SELECT c.relname
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = current_schema()
		  AND c.relkind = 'r'
		  AND c.relname <> 'applied_migrations'
		  AND obj_description(c.oid, 'pg_class') IS NULL
		ORDER BY c.relname`).Scan(&missingTables).Error)
	require.Empty(t, missingTables, "以下表缺少 COMMENT ON TABLE")

	var missingColumns []string
	require.NoError(t, db.Raw(`
		SELECT c.relname || '.' || a.attname
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_attribute a ON a.attrelid = c.oid
		WHERE n.nspname = current_schema()
		  AND c.relkind = 'r'
		  AND a.attnum > 0
		  AND NOT a.attisdropped
		  AND c.relname <> 'applied_migrations'
		  AND col_description(c.oid, a.attnum) IS NULL
		ORDER BY c.relname, a.attnum`).Scan(&missingColumns).Error)
	require.Empty(t, missingColumns, "以下字段缺少 COMMENT ON COLUMN")
}
