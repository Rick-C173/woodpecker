package testdb

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// ErrUnsafeTestDatabase 测试库护栏拒绝：目标数据库名不含 _test 且未显式豁免。
var ErrUnsafeTestDatabase = errors.New("测试库数据库名必须包含 _test")

// allowNonTestDatabaseEnv 仅供测试负责人知情后的临时人工豁免（值须精确为 "1"）；CI 与 Makefile 默认不设置。
const allowNonTestDatabaseEnv = "TESTDB_ALLOW_NON_TEST_DB"

func validateTestDatabaseName(name string) error {
	if strings.Contains(name, "_test") || os.Getenv(allowNonTestDatabaseEnv) == "1" {
		return nil
	}
	return fmt.Errorf("%w（当前库名 %q，拒绝连接/迁移/清表；临时豁免须显式设置 %s=1）",
		ErrUnsafeTestDatabase, name, allowNonTestDatabaseEnv)
}
