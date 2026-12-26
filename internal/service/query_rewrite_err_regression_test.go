package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
	"woodpecker/internal/service"
)

// TestQueryRewriteStreamErrNotTreatedAsSuccessOrCached 上游流中途通过 ChatDelta.Err 报错时，
// 半截改写不能当成功结果返回，更不能写入缓存让后续请求持续使用坏检索词。
func TestQueryRewriteStreamErrNotTreatedAsSuccessOrCached(t *testing.T) {
	q := "数据库连接池的默认参数是多少"
	turns := []service.ChatTurn{{Question: "连接池是什么", Answer: "一种复用连接的机制"}}

	t.Run("Rewrite", func(t *testing.T) {
		calls := 0
		chat := func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			calls++
			ch := make(chan llm.ChatDelta, 2)
			ch <- llm.ChatDelta{Content: "半截改写词"}
			ch <- llm.ChatDelta{Err: errors.New("upstream connection reset")}
			close(ch)
			return ch, nil
		}
		svc := newRewriteSvc(service.QueryRewriteOptions{
			Enabled: true, Timeout: time.Second, MinRunes: 10, CacheTTL: time.Minute,
		}, &fakeRewriteResolver{}, chat)

		out, err := svc.Rewrite(context.Background(), q)
		require.Error(t, err, "流内 ChatDelta.Err 必须作为改写失败返回错误")
		assert.Equal(t, q, out, "失败必须回退原查询 q")

		_, _ = svc.Rewrite(context.Background(), q)
		assert.Equal(t, 2, calls, "失败结果不得写入缓存（第二次应重新调用上游而非命中坏缓存）")
	})

	t.Run("RewriteWithContext", func(t *testing.T) {
		calls := 0
		chat := func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			calls++
			ch := make(chan llm.ChatDelta, 2)
			ch <- llm.ChatDelta{Content: "半截独立问题"}
			ch <- llm.ChatDelta{Err: errors.New("upstream timeout")}
			close(ch)
			return ch, nil
		}
		svc := newRewriteSvc(service.QueryRewriteOptions{
			Enabled: true, Timeout: time.Second, MinRunes: 10, CacheTTL: time.Minute,
		}, &fakeRewriteResolver{}, chat)

		out, err := svc.RewriteWithContext(context.Background(), q, turns)
		require.Error(t, err)
		assert.Equal(t, q, out)

		_, _ = svc.RewriteWithContext(context.Background(), q, turns)
		assert.Equal(t, 2, calls)
	})
}
