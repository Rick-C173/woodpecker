package migrations

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// 增量迁移的命名约定：schema_ + 四位序号 + 描述。
// 序号决定执行顺序，schema_ 前缀保证排在基线 schema.up.sql 之后。
var incrementalName = regexp.MustCompile(`^schema_([0-9]{4})_[a-z0-9_]+\.up\.sql$`)

// migrationNames 按执行顺序列出全部迁移文件名。
func migrationNames(t *testing.T) []string {
	t.Helper()
	entries, err := fs.ReadDir(FS, ".")
	if err != nil {
		t.Fatalf("读取嵌入迁移: %v", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names
}

// 基线已冻结：基线必须排在最前，其余文件符合命名约定且序号不重复。
// 这条测试守住的是升级路径——迁移 runner 靠文件名排序决定执行顺序。
func TestMigrationNaming(t *testing.T) {
	names := migrationNames(t)
	if len(names) == 0 || names[0] != "schema.up.sql" {
		t.Fatalf("第一个迁移文件必须是基线 schema.up.sql，实际 %v", names)
	}
	seen := map[string]string{}
	for _, name := range names[1:] {
		m := incrementalName.FindStringSubmatch(name)
		if m == nil {
			t.Errorf("增量迁移 %q 不符合命名约定（应为 schema_0001_描述.up.sql）", name)
			continue
		}
		if prev, dup := seen[m[1]]; dup {
			t.Errorf("增量迁移序号 %s 重复：%s 与 %s", m[1], prev, name)
			continue
		}
		seen[m[1]] = name
	}
}

// migrationLockTimeout 与 runner 事务模型约束：runner 在事务内执行文件内容，不能包含 CREATE/DROP INDEX CONCURRENTLY
// 等必须在事务外执行的语句（否则合入后每次启动才在 SQLSTATE 25001 处失败、拒绝启动）。
var concurrentDDLPat = regexp.MustCompile(`(?i)\bCONCURRENTLY\b`)

func TestMigrationSQLNoConcurrentlyOutsideComments(t *testing.T) {
	// 校验规则本身对正反样例有效。
	if !concurrentDDLPat.MatchString(strings.TrimSpace("CREATE INDEX CONCURRENTLY idx ON t(a);")) {
		t.Fatal("规则应识别 CREATE INDEX CONCURRENTLY")
	}
	commentOnly := stripSQLLineComments("-- CREATE INDEX CONCURRENTLY idx ON t(a);\nCREATE INDEX idx ON t(a);")
	if concurrentDDLPat.MatchString(commentOnly) {
		t.Fatal("剥离注释后不应误报普通 CREATE INDEX")
	}

	for _, name := range migrationNames(t) {
		raw, err := fs.ReadFile(FS, name)
		if err != nil {
			t.Fatalf("读取 %s: %v", name, err)
		}
		if concurrentDDLPat.MatchString(stripSQLLineComments(string(raw))) {
			t.Errorf("迁移 %s 含 CONCURRENTLY：runner 在事务内执行必报 25001；在线建索引请沿用 vector_index 后台 autocommit 模式", name)
		}
	}
}

func stripSQLLineComments(sqlText string) string {
	lines := strings.Split(sqlText, "\n")
	for i, line := range lines {
		if idx := strings.Index(line, "--"); idx >= 0 {
			lines[i] = line[:idx]
		}
	}
	return strings.Join(lines, "\n")
}
