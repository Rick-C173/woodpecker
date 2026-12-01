package cache

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newMiniCache(t *testing.T) (*RedisCache, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	return NewRedisCache(mr.Addr(), "", 0), mr
}

func TestRedisCacheRoundtrip(t *testing.T) {
	ctx := context.Background()
	c, mr := newMiniCache(t)

	// miss
	val, ok, err := c.Get(ctx, "k1")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, val)

	// set → hit
	require.NoError(t, c.Set(ctx, "k1", "v1", time.Minute))
	val, ok, err = c.Get(ctx, "k1")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "v1", val)

	// TTL 边界：过期后 miss
	require.NoError(t, c.Set(ctx, "k2", "v2", 10*time.Millisecond))
	mr.FastForward(20 * time.Millisecond)
	_, ok, err = c.Get(ctx, "k2")
	require.NoError(t, err)
	assert.False(t, ok, "过期后应 miss")

	// del → miss
	require.NoError(t, c.Set(ctx, "k3", "v3", time.Minute))
	require.NoError(t, c.Del(ctx, "k3"))
	_, ok, err = c.Get(ctx, "k3")
	require.NoError(t, err)
	assert.False(t, ok)

	// del 不存在的 key 也应成功
	require.NoError(t, c.Del(ctx, "k-not-exist"))
}

func TestRedisCacheServerDown(t *testing.T) {
	mr := miniredis.RunT(t)
	c := NewRedisCache(mr.Addr(), "", 0)
	ctx := context.Background()

	mr.Close() // 服务不可用

	_, _, err := c.Get(ctx, "k")
	require.Error(t, err)
	require.Error(t, c.Set(ctx, "k", "v", time.Minute))
	require.Error(t, c.Del(ctx, "k"))
}

// TestRedisCacheAuthAndDB REDIS_PASSWORD / REDIS_DB 生效：密码须与服务端一致，读写落在指定逻辑库。
func TestRedisCacheAuthAndDB(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	mr := miniredis.RunT(t)
	mr.RequireAuth("s3cret")

	authed := NewRedisCache(mr.Addr(), "s3cret", 3)
	t.Cleanup(func() { _ = authed.Close() })
	require.NoError(t, authed.Ping(ctx))
	require.NoError(t, authed.Set(ctx, "k1", "v1", time.Minute))
	assert.Equal(t, []string{"k1"}, mr.DB(3).Keys(), "写入应落在 REDIS_DB 指定的库")
	assert.Empty(t, mr.Keys(), "缺省库 0 不应出现该键")

	// 密码不匹配（漏配或配错）：连接阶段即失败，/api/v1/readyz 据此能发现
	noauth := NewRedisCache(mr.Addr(), "", 3)
	t.Cleanup(func() { _ = noauth.Close() })
	assert.Error(t, noauth.Ping(ctx))
}

func TestRedisCacheClose(t *testing.T) {
	c, _ := newMiniCache(t)
	assert.NoError(t, c.Close())
}

func TestNoopCache(t *testing.T) {
	ctx := context.Background()
	c := NoopCache{}

	val, ok, err := c.Get(ctx, "k")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, val)

	assert.NoError(t, c.Set(ctx, "k", "v", time.Minute))
	assert.NoError(t, c.Del(ctx, "k"))

	// 接口一致性哨兵
	var _ KVCache = c
	var _ KVCache = &RedisCache{}
}
