package middleware

// RedisLimiter 分布式固定窗口限流（阶段三，md/核心架构与痛点.md §7-9）：
// 多实例部署时以 Redis 为准共享计数（INCR + EXPIRE，窗口序号进 key），
// 单实例继续用 RateLimiter（memory）。由 RATE_LIMIT_BACKEND=redis 显式启用。
//
// 故障语义：Redis 不可达/超时 → fail-open 放行（可用性优先于限流精度，
// 限流器不可用不应阻断业务），并按每 100 次一次的频率记 Warn 防日志风暴。

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// rateLimitLogEvery fail-open 日志限频（每 N 次 Redis 故障打一条 Warn）。
const rateLimitLogEvery = 100

// RedisLimiter Redis 固定窗口限流器。Allow/Handler 与 RateLimiter 语义一致。
type RedisLimiter struct {
	rdb    redis.UniversalClient
	limit  int
	window time.Duration
	now    func() time.Time
	fails  atomic.Int64 // fail-open 累计（日志限频）
}

// NewRedisLimiter 构造 Redis 后端限流器。rdb 须与队列/缓存指向同一部署（复用连接亦可）；
// limit <=0 恒放行（与 memory 后端一致）。window 决定窗口长度与 key 的窗口序号粒度。
func NewRedisLimiter(rdb redis.UniversalClient, limit int, window time.Duration) *RedisLimiter {
	return &RedisLimiter{rdb: rdb, limit: limit, window: window, now: time.Now}
}

// SetClock 注入时钟（测试用）。
func (l *RedisLimiter) SetClock(now func() time.Time) { l.now = now }

// Allow 判定 key 是否放行；不放行返回需等待时长（窗口剩余 TTL）。
func (l *RedisLimiter) Allow(key string) (bool, time.Duration) {
	if l.limit <= 0 {
		return true, 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// 固定窗口：窗口序号进 key，跨窗口天然分桶；INCR 计数 + EXPIRE 兜底存活期
	// （每次刷新为窗口长——窗口内 key 本就该存活到窗口末，刷新不改变窗口语义）。
	start := l.now().Unix() / int64(l.window.Seconds())
	k := fmt.Sprintf("wp:rl:%d:%s", start, key)
	pipe := l.rdb.TxPipeline()
	incr := pipe.Incr(ctx, k)
	pipe.Expire(ctx, k, l.window)
	if _, err := pipe.Exec(ctx); err != nil {
		return l.failOpen(key, err), 0
	}
	if incr.Val() > int64(l.limit) {
		ttl, err := l.rdb.TTL(ctx, k).Result()
		if err != nil || ttl < 0 {
			return l.failOpen(key, err), 0
		}
		return false, ttl
	}
	return true, 0
}

// Handler 限流中间件（与 RateLimiter.Handler 同语义）。
func (l *RedisLimiter) Handler(keyFn func(c *gin.Context) string) gin.HandlerFunc {
	return limitHandler(l, keyFn)
}

// failOpen Redis 故障放行（可用性优先），限频记录 Warn。
func (l *RedisLimiter) failOpen(key string, err error) bool {
	n := l.fails.Add(1)
	if n%rateLimitLogEvery == 1 {
		slog.Warn("限流 Redis 不可用，fail-open 放行", "key", key, "fails", n, "err", err)
	}
	return true
}
