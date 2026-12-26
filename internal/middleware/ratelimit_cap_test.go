package middleware

import (
	"fmt"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 单个窗口内涌入海量不同来源 key（模拟 IPv6 轮换源 IP 攻击）：桶数严格受硬上限约束，
// 不因过期清扫删不掉过期桶而无限增长。
func TestRateLimiterHardCapUnderSingleWindowFlood(t *testing.T) {
	fixed := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	l := NewRateLimiter(5, time.Minute)
	l.SetClock(func() time.Time { return fixed })

	const total = 150000
	maxSeen := 0
	for i := 0; i < total; i++ {
		ok, _ := l.Allow("ip:" + strconv.Itoa(i))
		require.True(t, ok)
		if n := len(l.buckets); n > maxSeen {
			maxSeen = n
		}
	}
	assert.LessOrEqual(t, maxSeen, maxRateBuckets, "单窗口海量不同 key 下桶数不得超过硬上限")
	assert.LessOrEqual(t, len(l.buckets), maxRateBuckets)

	// 窗口内仍在桶中的活跃 key 限流计数不受影响（limit=5：前 5 次放行，第 6 次拒绝）
	for i := 0; i < 5; i++ {
		ok, _ := l.Allow("victim-key")
		require.True(t, ok)
	}
	ok, retry := l.Allow("victim-key")
	assert.False(t, ok)
	assert.Greater(t, retry, time.Duration(0))
}

// 达到硬上限后淘汰的是较旧的样本桶，最近写入的桶保留。
func TestRateLimiterEvictsOlderSampleOnOverflow(t *testing.T) {
	fixed := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	l := NewRateLimiter(10, time.Minute)
	l.SetClock(func() time.Time { return fixed })

	// 先填到上限的一半，逐步推升时间让桶有明显新旧之分
	now := fixed
	l.SetClock(func() time.Time { return now })
	for i := 0; i < maxRateBuckets; i++ {
		if i%5000 == 0 {
			now = now.Add(100 * time.Millisecond) // 仍在同一分钟内（不会触发过期删除）
		}
		l.Allow(fmt.Sprintf("k%d", i))
	}
	// 再写一批最新 key，触发有界淘汰
	for i := maxRateBuckets; i < maxRateBuckets+3000; i++ {
		l.Allow(fmt.Sprintf("k%d", i))
	}
	assert.LessOrEqual(t, len(l.buckets), maxRateBuckets)
	_, newestPresent := l.buckets[fmt.Sprintf("k%d", maxRateBuckets+2999)]
	assert.True(t, newestPresent, "最新写入的桶不应被淘汰")
}

// 并发写入大量不同 key：互斥保护下桶数仍严格不超过硬上限。
func TestRateLimiterConcurrentDistinctKeysBounded(t *testing.T) {
	fixed := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	l := NewRateLimiter(10, time.Minute)
	l.SetClock(func() time.Time { return fixed })

	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 10000; i++ {
				l.Allow(fmt.Sprintf("g%d:%d", g, i))
			}
		}(g)
	}
	wg.Wait()
	assert.LessOrEqual(t, len(l.buckets), maxRateBuckets)
}
