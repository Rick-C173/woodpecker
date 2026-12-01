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

type fakeRewriteResolver struct {
	cfg   llm.ResolvedConfig
	err   error
	calls int
}

func (f *fakeRewriteResolver) GetDefault(context.Context, int16) (llm.ResolvedConfig, error) {
	f.calls++
	return f.cfg, f.err
}

func chatOnce(text string, calls *int) llm.ChatStream {
	return func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
		if calls != nil {
			*calls = *calls + 1
		}
		ch := make(chan llm.ChatDelta, 1)
		ch <- llm.ChatDelta{Content: text}
		close(ch)
		return ch, nil
	}
}

func newRewriteSvc(opts service.QueryRewriteOptions, resolver service.SearchConfigResolver, chat llm.ChatStream) *service.QueryRewriteService {
	return service.NewQueryRewriteService(resolver, chat, opts)
}

func TestQueryRewriteDisabledAndShort(t *testing.T) {
	calls := 0
	svc := newRewriteSvc(service.QueryRewriteOptions{Enabled: false}, &fakeRewriteResolver{}, chatOnce("改写", &calls))
	out, err := svc.Rewrite(context.Background(), "数据库连接池的默认参数是多少")
	require.NoError(t, err)
	assert.Equal(t, "数据库连接池的默认参数是多少", out)
	assert.Zero(t, calls)

	svc = newRewriteSvc(service.QueryRewriteOptions{Enabled: true, MinRunes: 10}, &fakeRewriteResolver{}, chatOnce("改写", &calls))
	out, err = svc.Rewrite(context.Background(), "限流")
	require.NoError(t, err)
	assert.Equal(t, "限流", out)
	assert.Zero(t, calls, "短查询不触发改写")
}

func TestQueryRewriteSuccessAndCache(t *testing.T) {
	calls := 0
	svc := newRewriteSvc(service.QueryRewriteOptions{
		Enabled:  true,
		Timeout:  time.Second,
		MinRunes: 10,
		CacheTTL: time.Hour,
	}, &fakeRewriteResolver{cfg: llm.ResolvedConfig{ModelName: "qwen"}}, chatOnce("数据库 连接池 默认参数", &calls))

	q := "数据库连接池的默认参数是多少"
	out, err := svc.Rewrite(context.Background(), q)
	require.NoError(t, err)
	assert.Equal(t, "数据库 连接池 默认参数", out)

	out, err = svc.Rewrite(context.Background(), q)
	require.NoError(t, err)
	assert.Equal(t, "数据库 连接池 默认参数", out)
	assert.Equal(t, 1, calls, "命中缓存不应重复调用 LLM")
}

func TestQueryRewriteSanitize(t *testing.T) {
	svc := newRewriteSvc(service.QueryRewriteOptions{Enabled: true, Timeout: time.Second, MinRunes: 10}, &fakeRewriteResolver{}, chatOnce("改写：数据库连接池\n多余解释", nil))
	out, err := svc.Rewrite(context.Background(), "数据库连接池的默认参数是多少")
	require.NoError(t, err)
	assert.Equal(t, "数据库连接池", out)
}

func TestQueryRewriteSkipsNonChinese(t *testing.T) {
	calls := 0
	svc := newRewriteSvc(service.QueryRewriteOptions{Enabled: true, Timeout: time.Second, MinRunes: 10}, &fakeRewriteResolver{}, chatOnce("rewritten", &calls))
	out, err := svc.Rewrite(context.Background(), "how to configure postgres connection pool")
	require.NoError(t, err)
	assert.Equal(t, "how to configure postgres connection pool", out)
	assert.Zero(t, calls)
}

func TestQueryRewriteTimeoutFallsBack(t *testing.T) {
	chat := func(ctx context.Context, _ llm.ResolvedConfig, _ llm.ChatRequest) (<-chan llm.ChatDelta, error) {
		ch := make(chan llm.ChatDelta)
		go func() {
			<-ctx.Done()
			close(ch)
		}()
		return ch, nil
	}
	svc := newRewriteSvc(service.QueryRewriteOptions{Enabled: true, Timeout: 20 * time.Millisecond, MinRunes: 10}, &fakeRewriteResolver{}, chat)
	q := "数据库连接池的默认参数是多少"
	out, err := svc.Rewrite(context.Background(), q)
	require.Error(t, err)
	assert.Equal(t, q, out)
}

func TestQueryRewriteErrorsFallBack(t *testing.T) {
	q := "数据库连接池的默认参数是多少"

	svc := newRewriteSvc(service.QueryRewriteOptions{Enabled: true, Timeout: time.Second, MinRunes: 10}, &fakeRewriteResolver{err: errors.New("no chat")}, chatOnce("x", nil))
	out, err := svc.Rewrite(context.Background(), q)
	require.Error(t, err)
	assert.Equal(t, q, out)

	svc = newRewriteSvc(service.QueryRewriteOptions{Enabled: true, Timeout: time.Second, MinRunes: 10}, &fakeRewriteResolver{}, func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
		return nil, errors.New("provider down")
	})
	out, err = svc.Rewrite(context.Background(), q)
	require.Error(t, err)
	assert.Equal(t, q, out)
}
