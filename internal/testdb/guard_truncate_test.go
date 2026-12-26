package testdb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// fakePGStates 让测试用内存 database/sql 驱动模拟不同 current_database()，
// 不依赖外部 PG 即可断言 TruncateAll 在发出 TRUNCATE 前完成库名硬拦截。
var fakePGStates sync.Map
var fakePGDriverOnce sync.Once
var fakePGSeq atomic.Int64

type fakePGState struct {
	mu     sync.Mutex
	dbName string
	execs  []string
	execFn func(query string) error
}

func (s *fakePGState) runExecHook(query string) error {
	s.mu.Lock()
	fn := s.execFn
	s.mu.Unlock()
	if fn == nil {
		return nil
	}
	return fn(query)
}

func (s *fakePGState) truncateCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, q := range s.execs {
		if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(q)), "TRUNCATE") {
			n++
		}
	}
	return n
}

func (s *fakePGState) recordExec(q string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.execs = append(s.execs, q)
}

func (s *fakePGState) hasTruncate() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, q := range s.execs {
		if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(q)), "TRUNCATE") {
			return true
		}
	}
	return false
}

type fakePGDriver struct{}

func (fakePGDriver) Open(name string) (driver.Conn, error) {
	v, ok := fakePGStates.Load(name)
	if !ok {
		return nil, fmt.Errorf("未知 fake PG 实例: %s", name)
	}
	return &fakePGConn{state: v.(*fakePGState)}, nil
}

type fakePGConn struct{ state *fakePGState }

func (c *fakePGConn) Prepare(string) (driver.Stmt, error) {
	return nil, fmt.Errorf("不支持 Prepare")
}
func (c *fakePGConn) Close() error               { return nil }
func (c *fakePGConn) Begin() (driver.Tx, error)  { return nil, fmt.Errorf("不支持 Begin") }
func (c *fakePGConn) Ping(context.Context) error { return nil }

func (c *fakePGConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	c.state.recordExec(query)
	if err := c.state.runExecHook(query); err != nil {
		return nil, err
	}
	return driver.RowsAffected(1), nil
}

func (c *fakePGConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	upper := strings.ToUpper(query)
	switch {
	case strings.Contains(upper, "CURRENT_DATABASE()"):
		return &fakePGRows{cols: []string{"current_database"}, rows: [][]driver.Value{{c.state.dbName}}}, nil
	case strings.Contains(upper, "PG_STAT_ACTIVITY"):
		return &fakePGRows{cols: []string{"pid"}}, nil
	case strings.Contains(upper, "PG_TABLES"):
		return &fakePGRows{cols: []string{"tablename"}, rows: [][]driver.Value{{"users"}}}, nil
	default:
		return nil, fmt.Errorf("未预期的查询: %s", query)
	}
}

type fakePGRows struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (r *fakePGRows) Columns() []string { return r.cols }
func (r *fakePGRows) Close() error      { return nil }
func (r *fakePGRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

func openFakePostgresGorm(t *testing.T, dbName string) (*gorm.DB, *fakePGState) {
	t.Helper()
	fakePGDriverOnce.Do(func() { sql.Register("testdb_fake_pg_guard", fakePGDriver{}) })
	key := fmt.Sprintf("fake-%d", fakePGSeq.Add(1))
	st := &fakePGState{dbName: dbName}
	fakePGStates.Store(key, st)
	t.Cleanup(func() { fakePGStates.Delete(key) })

	sqlDB, err := sql.Open("testdb_fake_pg_guard", key)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB, PreferSimpleProtocol: true}), &gorm.Config{
		DisableAutomaticPing: true,
	})
	require.NoError(t, err)
	return db, st
}

// TestTruncateAllPostgresDatabaseGuard 验证 PG 清表前按实际连接的 current_database() 拦截非 _test 库。
func TestTruncateAllPostgresDatabaseGuard(t *testing.T) {
	cases := []struct {
		name    string
		dbName  string
		exempt  string
		wantErr bool
	}{
		{name: "默认共享库 woodpecker 拒绝", dbName: "woodpecker", wantErr: true},
		{name: "woodpeckertest 无下划线不算 _test 拒绝", dbName: "woodpeckertest", wantErr: true},
		{name: "空库名拒绝", dbName: "", wantErr: true},
		{name: "woodpecker_test 放行", dbName: "woodpecker_test", wantErr: false},
		{name: "woodpecker_test_r1 放行", dbName: "woodpecker_test_r1", wantErr: false},
		{name: "库名含 _test 子串放行", dbName: "it_test_shard_2", wantErr: false},
		{name: "显式豁免值 1 放行", dbName: "woodpecker", exempt: "1", wantErr: false},
		{name: "非 1 豁免值不放行", dbName: "woodpecker", exempt: "true", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TESTDB_ALLOW_NON_TEST_DB", tc.exempt)
			db, st := openFakePostgresGorm(t, tc.dbName)
			err := TruncateAll(db)
			if tc.wantErr {
				require.Error(t, err, "非 _test 库必须拒绝清表")
				require.ErrorContains(t, err, "_test")
				require.False(t, st.hasTruncate(), "被拒绝的路径绝不能执行 TRUNCATE")
			} else {
				require.NoError(t, err)
				require.True(t, st.hasTruncate(), "合法 _test 库或显式豁免仍应正常执行 TRUNCATE")
			}
		})
	}
}
