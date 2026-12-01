package middleware

// 限流后端选择（阶段三，md/核心架构与痛点.md §7-9）：
// RATE_LIMIT_BACKEND=redis → 分布式固定窗口（多实例共享计数）；默认 memory → 进程内
// 固定窗口（单实例）。Redis 后端故障 fail-open（可用性优先，见 ratelimit_redis.go）。

import (
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"woodpecker/internal/config"
)

// 限流后端取值（RATE_LIMIT_BACKEND）。
const (
	RateLimitBackendMemory = "memory"
	RateLimitBackendRedis  = "redis"
)

// NewRateLimiterFromConfig 按配置构造限流器。rdb 为已建立的 Redis 客户端
// （backend=redis 时必须非 nil，复用 main 组合根的连接）；否则回退 memory。
// backend 取值大小写不敏感；未知值按 memory（宽松处理，Validate 阶段报错更早）。
func NewRateLimiterFromConfig(cfg *config.Config, rdb redis.UniversalClient) Limiter {
	limit := cfg.RateLimitPerMin
	if strings.EqualFold(cfg.RateLimitBackend, RateLimitBackendRedis) && rdb != nil && limit > 0 {
		return NewRedisLimiter(rdb, limit, time.Minute)
	}
	return NewRateLimiter(limit, time.Minute)
}
