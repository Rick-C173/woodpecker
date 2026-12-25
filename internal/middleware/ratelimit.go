package middleware

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"woodpecker/internal/httpx"
)

// Limiter 限流器统一接口（阶段三）：memory RateLimiter / 分布式 RedisLimiter 共同实现，
// Handler 消费；NewRateLimiterFromConfig 按配置选择后端。
type Limiter interface {
	Allow(key string) (bool, time.Duration)
	Handler(keyFn func(c *gin.Context) string) gin.HandlerFunc
}

type rateBucket struct {
	start time.Time
	count int
}

// 桶内存边界保护（防海量源 IP 在单个窗口内打爆内存/CPU）：
//   - rateSweepThreshold：超过该桶数时清理过期桶（保留原有 4096 语义），用 lastSweep 节流全表遍历；
//   - maxRateBuckets：窗口内全部桶都未过期（过期清理删不掉）时的硬上限，触顶时有界采样淘汰最旧一批。
const (
	rateSweepThreshold = 4096
	maxRateBuckets     = 65536
)

// RateLimiter 固定窗口限流器（API 设计 §1）：全局 100 req/min/用户，问答 10 req/min/用户。
// 进程内实现（memory backend），单实例部署足够；多实例部署用 RedisLimiter
// （ratelimit_redis.go，RATE_LIMIT_BACKEND=redis 启用）。
type RateLimiter struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	now       func() time.Time
	buckets   map[string]*rateBucket
	lastSweep time.Time
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		limit:   limit,
		window:  window,
		now:     time.Now,
		buckets: map[string]*rateBucket{},
	}
}

// SetClock 注入时钟（测试用）。
func (l *RateLimiter) SetClock(now func() time.Time) { l.now = now }

// Allow 判定 key 是否放行；不放行时返回需等待的时长。
func (l *RateLimiter) Allow(key string) (bool, time.Duration) {
	if l.limit <= 0 {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()

	b, ok := l.buckets[key]
	if !ok && len(l.buckets) > rateSweepThreshold {
		// 全表清理节流：窗口内桶都新鲜时原实现每次插入都全表扫一遍（O(N)），海量新 key 下退化为 O(N²)。
		// 距上次清扫不足 window/10（首次清扫 lastSweep 为零值，必触发）时跳过过期清扫，直接走下方插入/硬上限。
		minInterval := l.window / 10
		if l.lastSweep.IsZero() || now.Sub(l.lastSweep) >= minInterval || now.Before(l.lastSweep) {
			for k, bkt := range l.buckets {
				if now.Sub(bkt.start) >= l.window {
					delete(l.buckets, k)
				}
			}
			l.lastSweep = now
		}
	}

	if !ok || now.Sub(b.start) >= l.window {
		if !ok && len(l.buckets) >= maxRateBuckets {
			l.evictOldestSampleLocked()
		}
		l.buckets[key] = &rateBucket{start: now, count: 1}
		return true, 0
	}
	if b.count >= l.limit {
		return false, l.window - now.Sub(b.start)
	}
	b.count++
	return true, 0
}

// evictOldestSampleLocked 在桶数触顶时做一次有界采样淘汰：
// 随机抽取至多 1024 个桶，淘汰其中较旧的一半（约 512 个），摊销后续插入开销。
// 不因缓存满而拒绝新 key（否则攻击者可用垃圾 IP 占满桶把正常用户挤出限流保护）。
func (l *RateLimiter) evictOldestSampleLocked() {
	const sampleSize = 1024
	type item struct {
		k     string
		start time.Time
	}
	sample := make([]item, 0, sampleSize)
	for k, b := range l.buckets {
		sample = append(sample, item{k: k, start: b.start})
		if len(sample) >= sampleSize {
			break
		}
	}
	if len(sample) == 0 {
		return
	}
	// 小规模插入排序足够（sample ≤1024 且非全量），按桶起始时间升序淘汰最旧的一半。
	for i := 1; i < len(sample); i++ {
		cur := sample[i]
		j := i - 1
		for j >= 0 && sample[j].start.After(cur.start) {
			sample[j+1] = sample[j]
			j--
		}
		sample[j+1] = cur
	}
	for _, it := range sample[:len(sample)/2] {
		delete(l.buckets, it.k)
	}
}

// Handler 限流中间件：keyFn 决定限流维度（用户/接口等）。
func (l *RateLimiter) Handler(keyFn func(c *gin.Context) string) gin.HandlerFunc {
	return limitHandler(l, keyFn)
}

// limiter 限流判定（RateLimiter/RedisLimiter 共同实现，limitHandler 消费）。
type limiter interface {
	Allow(key string) (bool, time.Duration)
}

// limitHandler 限流中间件共享实现：不放行时回 429 RATE_LIMITED 并带 Retry-After
// （整秒向上取整）。
func limitHandler(l limiter, keyFn func(c *gin.Context) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ok, retry := l.Allow(keyFn(c))
		if !ok {
			secs := int(retry/time.Second) + 1
			c.Header("Retry-After", strconv.Itoa(secs))
			httpx.AbortFailWith(c, http.StatusTooManyRequests, httpx.CodeRateLimited, "请求过于频繁，请稍后再试")
			return
		}
		c.Next()
	}
}

// UserKey 按登录用户限流；未登录时退回客户端 IP。
func UserKey(c *gin.Context) string {
	if id := UserID(c); id > 0 {
		return "u:" + strconv.FormatInt(id, 10)
	}
	return IPKey(c)
}

// IPKey 按客户端 IP 限流（P1-A：公开认证端点无登录态，按来源 IP 防撞库/刷接口）。
func IPKey(c *gin.Context) string {
	return "ip:" + c.ClientIP()
}
