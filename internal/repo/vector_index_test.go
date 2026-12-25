package repo

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type fakeIndexClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeIndexClock) get() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeIndexClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newTestVectorIndexCache(clk *fakeIndexClock) *vectorIndexCache {
	return &vectorIndexCache{
		now:      clk.get,
		cacheTTL: time.Minute,
		cooldown: 10 * time.Second,
	}
}

// 快速路径：索引确认存在后，TTL 内后续请求不再发 SQL；TTL 过期后复核但已存在不重跑 CREATE。
func TestVectorIndexCacheFastPathAndTTL(t *testing.T) {
	clk := &fakeIndexClock{now: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)}
	c := newTestVectorIndexCache(clk)
	var existsCalls, createCalls atomic.Int32
	existsVal := false
	c.existsFn = func(context.Context, string) (bool, error) {
		existsCalls.Add(1)
		return existsVal, nil
	}
	c.createFn = func(context.Context, string) error {
		createCalls.Add(1)
		existsVal = true
		return nil
	}
	ctx := context.Background()
	c.ensure(ctx, "idx_a", "DDL_A")
	assert.EqualValues(t, 1, createCalls.Load(), "索引不存在应创建一次")

	for i := 0; i < 100; i++ {
		c.ensure(ctx, "idx_a", "DDL_A")
	}
	assert.EqualValues(t, 1, existsCalls.Load(), "缓存期内不应重复查询 pg_index")
	assert.EqualValues(t, 1, createCalls.Load(), "缓存期内不应重复执行 CREATE")

	clk.advance(time.Minute + time.Second)
	c.ensure(ctx, "idx_a", "DDL_A")
	assert.EqualValues(t, 2, existsCalls.Load(), "TTL 到期后应复核一次")
	assert.EqualValues(t, 1, createCalls.Load(), "复核发现已存在时不应重建")
}

// 同一索引并发 ensure：只创建一次（单飞去重）。
func TestVectorIndexCacheConcurrentSingleFlight(t *testing.T) {
	clk := &fakeIndexClock{now: time.Now()}
	c := newTestVectorIndexCache(clk)
	var createCalls atomic.Int32
	c.existsFn = func(context.Context, string) (bool, error) { return false, nil }
	c.createFn = func(context.Context, string) error {
		createCalls.Add(1)
		time.Sleep(20 * time.Millisecond)
		return nil
	}
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.ensure(context.Background(), "idx_same", "DDL")
		}()
	}
	wg.Wait()
	assert.EqualValues(t, 1, createCalls.Load())
}

// 不同索引互不阻塞：A 在慢速建索引时，B（另一知识库）仍能立刻完成检索侧索引确认。
func TestVectorIndexCacheDifferentIndexesDoNotBlockEachOther(t *testing.T) {
	clk := &fakeIndexClock{now: time.Now()}
	c := newTestVectorIndexCache(clk)
	aStarted := make(chan struct{})
	releaseA := make(chan struct{})
	c.existsFn = func(context.Context, string) (bool, error) { return false, nil }
	c.createFn = func(_ context.Context, ddl string) error {
		if ddl == "DDL_A" {
			close(aStarted)
			<-releaseA
		}
		return nil
	}
	aDone := make(chan struct{})
	go func() {
		defer close(aDone)
		c.ensure(context.Background(), "idx_a", "DDL_A")
	}()
	<-aStarted

	bDone := make(chan struct{})
	go func() {
		defer close(bDone)
		c.ensure(context.Background(), "idx_b", "DDL_B")
	}()
	select {
	case <-bDone:
	case <-time.After(1 * time.Second):
		t.Fatal("索引 A 慢速创建期间，索引 B 被阻塞")
	}
	close(releaseA)
	<-aDone
}

// 失败冷却：建索引失败后在冷却期内不再反复重试 DDL，冷却结束后可重试成功。
func TestVectorIndexCacheFailureCooldown(t *testing.T) {
	clk := &fakeIndexClock{now: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)}
	c := newTestVectorIndexCache(clk)
	var existsCalls, createCalls atomic.Int32
	shouldFail := true
	c.existsFn = func(context.Context, string) (bool, error) {
		existsCalls.Add(1)
		return false, nil
	}
	c.createFn = func(context.Context, string) error {
		createCalls.Add(1)
		if shouldFail {
			return errors.New("permission denied")
		}
		return nil
	}
	ctx := context.Background()
	c.ensure(ctx, "idx_fail", "DDL")
	assert.EqualValues(t, 1, createCalls.Load())
	assert.EqualValues(t, 2, existsCalls.Load(), "创建失败后应复查一次是否被并发实例建好")

	for i := 0; i < 50; i++ {
		c.ensure(ctx, "idx_fail", "DDL")
	}
	assert.EqualValues(t, 1, createCalls.Load(), "冷却期内不得重试 CREATE")
	assert.EqualValues(t, 2, existsCalls.Load(), "冷却期内不应再发查询")

	clk.advance(11 * time.Second)
	shouldFail = false
	c.ensure(ctx, "idx_fail", "DDL")
	assert.EqualValues(t, 2, createCalls.Load(), "冷却结束后允许重试")
}

// 并发竞争：本进程 CREATE 报错但其它实例已建好（复查 exists=true）→ 走正向缓存而非失败冷却。
func TestVectorIndexCacheConcurrentPeerSuccessRecovered(t *testing.T) {
	clk := &fakeIndexClock{now: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)}
	c := newTestVectorIndexCache(clk)
	var existsCalls, createCalls atomic.Int32
	c.existsFn = func(context.Context, string) (bool, error) {
		// 第一次（创建前）不存在，第二次（创建报错后复查）已被其它实例建好
		return existsCalls.Add(1) >= 2, nil
	}
	c.createFn = func(context.Context, string) error {
		createCalls.Add(1)
		return errors.New("duplicate key value violates unique constraint")
	}
	ctx := context.Background()
	c.ensure(ctx, "idx_peer", "DDL")
	c.ensure(ctx, "idx_peer", "DDL")
	assert.EqualValues(t, 1, createCalls.Load(), "复查已存在时不应进入失败冷却或重复 CREATE")
	assert.EqualValues(t, 2, existsCalls.Load(), "复查成功后直接命中正向缓存")
}

// ensureVectorIndex 的边界守卫与 CONCURRENTLY DDL 内容。
func TestEnsureVectorIndexGuardsAndDDL(t *testing.T) {
	pgDB := &gorm.DB{Config: &gorm.Config{Dialector: postgres.Dialector{}}}
	clk := &fakeIndexClock{now: time.Now()}

	c := newTestVectorIndexCache(clk)
	var lastDDL string
	var createCalls atomic.Int32
	c.existsFn = func(context.Context, string) (bool, error) { return false, nil }
	c.createFn = func(_ context.Context, ddl string) error {
		lastDDL = ddl
		createCalls.Add(1)
		return nil
	}
	r := NewSearchRepo(pgDB)
	r.vecIdx = c

	// 越界维度 / 非法 kbID：直接跳过
	r.ensureVectorIndex(context.Background(), 0, 1, 768)
	r.ensureVectorIndex(context.Background(), -1, 1, 768)
	r.ensureVectorIndex(context.Background(), 1, 1, 0)
	r.ensureVectorIndex(context.Background(), 1, 1, maxHNSWVectorDims+1)
	assert.EqualValues(t, 0, createCalls.Load(), "非法参数不应触发 DDL")

	// 带模型条目 ID
	r.ensureVectorIndex(context.Background(), 7, 12, 768)
	require.EqualValues(t, 1, createCalls.Load())
	assert.Contains(t, lastDDL, "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_chunks_hnsw_kb_7_e_12_d_768")
	assert.Contains(t, lastDDL, "embedding::vector(768)")
	assert.Contains(t, lastDDL, "WHERE kb_id = 7 AND embedding_entry_id = 12 AND embedding_dim = 768")

	// entryID=0 的兼容路径省略模型条件
	c.entries = sync.Map{}
	r.ensureVectorIndex(context.Background(), 8, 0, 1024)
	assert.Contains(t, lastDDL, "idx_chunks_hnsw_kb_8_e_0_d_1024")
	assert.False(t, strings.Contains(lastDDL, "embedding_entry_id"), "entryID=0 时索引条件不应含 embedding_entry_id")
}
