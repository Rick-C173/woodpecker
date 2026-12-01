package middleware

// NewRateLimiterFromConfig 后端选择单测（边界值与等价类）。

import (
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"

	"woodpecker/internal/config"
)

func TestRateLimiterFromConfig(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	// 等价类：backend 缺省/空 → memory
	assert.IsType(t, &RateLimiter{}, NewRateLimiterFromConfig(&config.Config{RateLimitPerMin: 10}, rdb))
	assert.IsType(t, &RateLimiter{}, NewRateLimiterFromConfig(&config.Config{RateLimitBackend: "memory"}, rdb))
	// 未知值 → 宽松回退 memory
	assert.IsType(t, &RateLimiter{}, NewRateLimiterFromConfig(&config.Config{RateLimitBackend: "gcs"}, rdb))
	// redis 显式 + 无客户端 → 回退 memory（fail-safe）
	assert.IsType(t, &RateLimiter{}, NewRateLimiterFromConfig(&config.Config{RateLimitBackend: "redis"}, nil))
	// redis 显式 + 客户端 → 分布式后端
	assert.IsType(t, &RedisLimiter{}, NewRateLimiterFromConfig(&config.Config{RateLimitBackend: "redis", RateLimitPerMin: 10}, rdb))
	// 大小写不敏感
	assert.IsType(t, &RedisLimiter{}, NewRateLimiterFromConfig(&config.Config{RateLimitBackend: "REDIS", RateLimitPerMin: 10}, rdb))
	// limit<=0（缺省 0）→ 恒放行语义，回退 memory（Redis 后端也无意义）
	assert.IsType(t, &RateLimiter{}, NewRateLimiterFromConfig(&config.Config{RateLimitBackend: "redis"}, nil))

	// redis 后端的阈值语义与 memory 一致（Allow 委托）
	rl := NewRateLimiterFromConfig(&config.Config{RateLimitBackend: "redis", RateLimitPerMin: 1}, rdb)
	ok, _ := rl.Allow("u:1")
	assert.True(t, ok)
	ok, _ = rl.Allow("u:1")
	assert.False(t, ok, "限流阈值 1：第二次应拒绝")

	// memory 缺省窗口语义保持 1 分钟
	ml := NewRateLimiterFromConfig(&config.Config{RateLimitPerMin: 1}, nil)
	_, _ = ml.Allow("u:2")
	_, retry := ml.Allow("u:2")
	assert.Equal(t, time.Minute, retry)
}
