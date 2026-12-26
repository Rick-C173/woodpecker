package worker

import (
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"

	"woodpecker/internal/rag"
)

func TestSQLDataExceptionsAreNonRetryableAndSanitized(t *testing.T) {
	for _, code := range []string{"22001", "22021", "54000"} {
		err := fmt.Errorf("写入分块: %w", &pgconn.PgError{Code: code, Message: "raw db detail secret constraint"})
		assert.True(t, isNonRetryable(err), "SQLSTATE %s 属确定性数据异常，重试 3 次也必败，不应白调 embedding 重试", code)
		msg := classifyFail(err)
		assert.NotContains(t, msg, "SQLSTATE", "写入用户可见失败摘要不得暴露 SQLSTATE/原始 SQL 细节: %s", msg)
		assert.NotContains(t, msg, "raw db detail", "不得把底层 PG 错误原文写进文档/任务 error 展示给用户: %s", msg)
	}

	// DNS/连接超时等网络可达性错误仍可重试。
	netErr := fmt.Errorf("%w: 域名解析失败", rag.ErrURLUnreachable)
	assert.False(t, isNonRetryable(netErr), "URL 网络/DNS 可达性故障必须保留递增重试")
}
