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
	assert.InDelta(t, float64(time.Minute), float64(retry), float64(10*time.Millisecond), "窗口剩余时长应接近 1 分钟")
}

// P1-A：显式阈值构造（公开认证端点与全局限流共用后端类型、独立阈值）。
func TestRateLimiterFromConfigWithLimit(t *testing.T) {
	l := NewRateLimiterFromConfigWithLimit(&config.Config{}, nil, 2)
	assert.IsType(t, &RateLimiter{}, l)
	ok, _ := l.Allow("ip:192.0.2.1")
	assert.True(t, ok)
	ok, _ = l.Allow("ip:192.0.2.1")
	assert.True(t, ok)
	ok, _ = l.Allow("ip:192.0.2.1")
	assert.False(t, ok, "显式阈值 2：第三次应拒绝")

	// limit<=0 恒放行
	unlimited := NewRateLimiterFromConfigWithLimit(&config.Config{}, nil, 0)
	for i := 0; i < 5; i++ {
		ok, _ := unlimited.Allow("ip:x")
		assert.True(t, ok)
	}
}
