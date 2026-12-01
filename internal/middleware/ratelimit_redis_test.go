package middleware

// RedisLimiter 单测（miniredis）：窗口计数/限制/滚动恢复、多实例共享计数、
// fail-open 降级、unlimited 直通。边界值与等价类覆盖。

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

func newTestRedisLimiter(t *testing.T, mr *miniredis.Miniredis, limit int) *RedisLimiter {
	t.Helper()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	l := NewRedisLimiter(rdb, limit, time.Minute)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l.SetClock(func() time.Time { return now })
	t.Cleanup(func() { _ = rdb.Close() })
	return l
}

// TestRedisLimiterWindow 固定窗口计数：达到上限拒绝并给出窗口剩余 TTL，滚动后恢复。
func TestRedisLimiterWindow(t *testing.T) {
	mr := miniredis.RunT(t)
	l := newTestRedisLimiter(t, mr, 2)

	now := time.Unix(0, 0).Add(0) // SetClock 已固定，这里直接推进内部时钟引用
	for i := 0; i < 2; i++ {
		ok, _ := l.Allow("u:1")
		assert.True(t, ok)
	}
	ok, retry := l.Allow("u:1")
	assert.False(t, ok)
	assert.Greater(t, retry, time.Duration(0), "retry 应为窗口剩余 TTL")
	assert.LessOrEqual(t, retry, time.Minute)

	// 不同 key 互不影响
	ok, _ = l.Allow("u:2")
	assert.True(t, ok)

	// 窗口滚动（key 进窗口序号，新窗口重新计数）
	l.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	ok, _ = l.Allow("u:1")
	assert.True(t, ok)
	_ = now
}

// TestRedisLimiterSharedAcrossInstances 多实例共享计数：两个 limiter（不同连接）同库叠加。
func TestRedisLimiterSharedAcrossInstances(t *testing.T) {
	mr := miniredis.RunT(t)
	l1 := newTestRedisLimiter(t, mr, 3)
	l2 := newTestRedisLimiter(t, mr, 3)

	ok, _ := l1.Allow("u:9")
	assert.True(t, ok)
	ok, _ = l2.Allow("u:9")
	assert.True(t, ok)
	ok, _ = l1.Allow("u:9")
	assert.True(t, ok)
	ok, _ = l2.Allow("u:9")
	assert.False(t, ok, "跨实例共享计数：第 4 次应拒绝")
}

// TestRedisLimiterFailOpen Redis 故障 → 放行（可用性优先）。
func TestRedisLimiterFailOpen(t *testing.T) {
	mr := miniredis.RunT(t)
	l := newTestRedisLimiter(t, mr, 1)
	mr.SetError("simulated redis failure")

	ok, retry := l.Allow("u:1")
	assert.True(t, ok, "Redis 故障应 fail-open")
	assert.Equal(t, time.Duration(0), retry)
}

// TestRedisLimiterUnlimited limit<=0 恒放行（不触达 Redis）。
func TestRedisLimiterUnlimited(t *testing.T) {
	mr := miniredis.RunT(t)
	l := newTestRedisLimiter(t, mr, 0)
	for i := 0; i < 5; i++ {
		ok, _ := l.Allow("k")
		assert.True(t, ok)
	}
	assert.Empty(t, mr.Keys(), "unlimited 不应写 Redis")
}

// TestRedisLimiterHandler 中间件行为：429 + RATE_LIMITED + Retry-After。
func TestRedisLimiterHandler(t *testing.T) {
	mr := miniredis.RunT(t)
	l := newTestRedisLimiter(t, mr, 1)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(l.Handler(func(*gin.Context) string { return "k" }))
	r.GET("/x", func(c *gin.Context) { c.Status(200) })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))
	assert.Equal(t, 200, w.Code)

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))
	assert.Equal(t, 429, w.Code)
	assert.Contains(t, w.Body.String(), "RATE_LIMITED")
	assert.NotEmpty(t, w.Header().Get("Retry-After"))
}
