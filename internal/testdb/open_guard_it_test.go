//go:build integration

package testdb

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestOpenDSNGuardBeforeConnect 验证 Open 在发起网络连接和迁移前解析 DSN 数据库名并拦截非 _test 库。
// 使用 127.0.0.1:1（本机未监听端口）保证：若未先拦截而尝试拨号，错误会包含连接失败信息；
// 放行用例断言到达拨号阶段（报连接错误而非护栏错误），全程无需外部 PG。
func TestOpenDSNGuardBeforeConnect(t *testing.T) {
	const guardMsg = "测试库数据库名"
	cases := []struct {
		name       string
		dsn        string
		wantReject bool
	}{
		{
			name:       "URL 共享库 woodpecker 拒绝",
			dsn:        "postgres://woodpecker:woodpecker@127.0.0.1:1/woodpecker?sslmode=disable",
			wantReject: true,
		},
		{
			name:       "查询参数含 _test 不能掩盖库名非测试库",
			dsn:        "postgres://woodpecker:woodpecker@127.0.0.1:1/woodpecker?sslmode=disable&application_name=it_test",
			wantReject: true,
		},
		{
			name:       "keyword DSN 非测试库拒绝",
			dsn:        "host=127.0.0.1 port=1 user=woodpecker password=woodpecker dbname=woodpecker sslmode=disable",
			wantReject: true,
		},
		{
			name:       "URL 编码的非测试库名拒绝",
			dsn:        "postgres://woodpecker:woodpecker@127.0.0.1:1/%77oodpecker?sslmode=disable",
			wantReject: true,
		},
		{
			name: "woodpecker_test 放行到连接阶段",
			dsn:  "postgres://woodpecker:woodpecker@127.0.0.1:1/woodpecker_test?sslmode=disable",
		},
		{
			name: "woodpecker_test_r1 放行到连接阶段",
			dsn:  "postgres://woodpecker:woodpecker@127.0.0.1:1/woodpecker_test_r1?sslmode=disable",
		},
		{
			name: "URL 编码下划线的 woodpecker_test 放行",
			dsn:  "postgres://woodpecker:woodpecker@127.0.0.1:1/woodpecker%5Ftest?sslmode=disable",
		},
		{
			name: "keyword DSN woodpecker_test 放行",
			dsn:  "host=127.0.0.1 port=1 user=woodpecker password=woodpecker dbname=woodpecker_test sslmode=disable",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TESTDB_ALLOW_NON_TEST_DB", "")
			t.Setenv("TEST_DSN", tc.dsn)
			db, cleanup, err := Open()
			if cleanup != nil {
				t.Cleanup(cleanup)
			}
			require.Error(t, err, "127.0.0.1:1 不可连接，必然返回错误")
			if tc.wantReject {
				require.Contains(t, err.Error(), guardMsg, "必须在连接前以测试库护栏错误拒绝")
				require.NotContains(t, err.Error(), "dial tcp", "拒绝路径不得发起 TCP 拨号")
				require.Nil(t, db)
			} else {
				require.NotContains(t, err.Error(), guardMsg, "合法 _test 库不得被护栏误拦")
				require.Nil(t, db)
			}
		})
	}

	t.Run("显式豁免环境变量为 1 才放行", func(t *testing.T) {
		t.Setenv("TESTDB_ALLOW_NON_TEST_DB", "1")
		t.Setenv("TEST_DSN", "postgres://woodpecker:woodpecker@127.0.0.1:1/woodpecker?sslmode=disable")
		_, cleanup, err := Open()
		if cleanup != nil {
			t.Cleanup(cleanup)
		}
		require.Error(t, err)
		require.NotContains(t, err.Error(), guardMsg)
	})
}

// TestOpenPostgresDSNGuardBeforeConnect 直接守住 openPostgres 自身（迁移入口）前置拦截。
func TestOpenPostgresDSNGuardBeforeConnect(t *testing.T) {
	db, err := openPostgres("postgres://woodpecker:woodpecker@127.0.0.1:1/woodpecker?sslmode=disable")
	if db != nil {
		if sqlDB, derr := db.DB(); derr == nil {
			_ = sqlDB.Close()
		}
	}
	require.Nil(t, db)
	require.Error(t, err)
	require.Contains(t, err.Error(), "测试库数据库名")
	require.NotContains(t, err.Error(), "dial tcp", "openPostgres 不得先拨号/迁移再检查库名")
}
