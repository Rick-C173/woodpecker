package oidc

import (
	"context"
	"encoding/base64"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// memSettings 内存 settings 存储（oidc.Store 实现）。
type memSettings struct {
	vals map[string]string
	err  error
}

func (m *memSettings) GetString(_ context.Context, key, def string) (string, error) {
	if m.err != nil {
		return "", m.err
	}
	if v, ok := m.vals[key]; ok {
		return v, nil
	}
	return def, nil
}

func (m *memSettings) Set(_ context.Context, key string, value []byte, _ int64) error {
	if m.err != nil {
		return m.err
	}
	m.vals[key] = string(value)
	return nil
}

func validConfig() *Config {
	return &Config{
		Enabled: true, Issuer: "https://idp.example.com", ClientID: "woodpecker",
		ClientSecretEnc: base64.StdEncoding.EncodeToString([]byte("enc:secret")),
		RedirectURI:     "https://wp.example.com/api/v1/auth/oidc/callback",
		FrontendURI:     "https://wp.example.com",
	}
}

func TestConfigDefaultsAndValid(t *testing.T) {
	c := validConfig()
	assert.True(t, c.Valid())
	assert.False(t, (*Config)(nil).Valid())
	for _, mutate := range []func(*Config){
		func(c *Config) { c.Enabled = false },
		func(c *Config) { c.Issuer = "" },
		func(c *Config) { c.ClientID = "" },
		func(c *Config) { c.ClientSecretEnc = "" },
		func(c *Config) { c.RedirectURI = "" },
		func(c *Config) { c.FrontendURI = "" },
	} {
		cp := *c
		mutate(&cp)
		assert.False(t, cp.Valid())
	}
	assert.Equal(t, []string{"openid", "profile", "email"}, c.ScopesOrDefault())
	c.Scopes = []string{"openid", "groups"}
	assert.Equal(t, []string{"openid", "groups"}, c.ScopesOrDefault())
	assert.Equal(t, "groups", c.GroupsClaimOrDefault())
	c.GroupsClaim = "roles"
	assert.Equal(t, "roles", c.GroupsClaimOrDefault())
}

func TestConfigSecret(t *testing.T) {
	c := validConfig()
	s, err := c.Secret(func(raw []byte) ([]byte, error) { return raw, nil })
	require.NoError(t, err)
	assert.Equal(t, "enc:secret", s)

	// 空密文返回空串
	empty := &Config{}
	s, err = empty.Secret(nil)
	require.NoError(t, err)
	assert.Empty(t, s)

	// 非 base64 报错
	bad := &Config{ClientSecretEnc: "%%%not-base64"}
	_, err = bad.Secret(func(b []byte) ([]byte, error) { return b, nil })
	require.Error(t, err)

	// 解密失败报错
	_, err = c.Secret(func([]byte) ([]byte, error) { return nil, errors.New("bad key") })
	require.Error(t, err)
	assert.Contains(t, err.Error(), "解密失败")
}

func TestSettingStoreLoadSave(t *testing.T) {
	ctx := context.Background()
	st := &SettingStore{
		Store:   &memSettings{vals: map[string]string{}},
		Encrypt: func(b []byte) ([]byte, error) { return append([]byte("enc:"), b...), nil },
		Decrypt: func(b []byte) ([]byte, error) { return b, nil },
	}
	_, err := st.Load(ctx)
	require.ErrorIs(t, err, ErrNotConfigured)

	// 保存新 secret → base64(密文) 落库；再次保存不带新 secret 时保留旧密文
	c := &Config{Enabled: true, Issuer: "https://idp.example.com", ClientID: "wp", RedirectURI: "https://wp/cb", FrontendURI: "https://wp"}
	require.NoError(t, st.Save(ctx, 1, c, "plain-secret"))
	assert.Equal(t, base64.StdEncoding.EncodeToString([]byte("enc:plain-secret")), c.ClientSecretEnc)

	loaded, err := st.Load(ctx)
	require.NoError(t, err)
	c2 := &Config{Enabled: loaded.Enabled, Issuer: loaded.Issuer, ClientID: loaded.ClientID}
	require.NoError(t, st.Save(ctx, 2, c2, ""))
	again, err := st.Load(ctx)
	require.NoError(t, err)
	assert.Equal(t, c.ClientSecretEnc, again.ClientSecretEnc, "未传新 secret 时回填旧密文")

	// 损坏 JSON 报错
	st.Store.(*memSettings).vals[settingKey] = "{broken"
	_, err = st.Load(ctx)
	require.Error(t, err)

	// 加密失败不落库
	st2 := &SettingStore{
		Store: &memSettings{vals: map[string]string{}},
		Encrypt: func([]byte) ([]byte, error) {
			return nil, errors.New("encrypt fail")
		},
	}
	err = st2.Save(ctx, 1, validConfig(), "new-secret")
	require.Error(t, err)
	_, lerr := st2.Load(ctx)
	require.ErrorIs(t, lerr, ErrNotConfigured)
}

func TestOneTimeCodesSingleUseExpiryAndConcurrent(t *testing.T) {
	o := NewOneTimeCodes()
	code, err := o.Issue(42)
	require.NoError(t, err)
	id, ok := o.Consume(code)
	assert.True(t, ok)
	assert.Equal(t, int64(42), id)
	_, ok = o.Consume(code)
	assert.False(t, ok, "一次性 code 不可二次消费")

	// 过期拒绝
	code2, err := o.Issue(43)
	require.NoError(t, err)
	future := time.Now().Add(2 * time.Minute)
	o.now = func() time.Time { return future }
	_, ok = o.Consume(code2)
	assert.False(t, ok, "过期 code 不可消费")

	// 并发消费只有 1 个成功
	o2 := NewOneTimeCodes()
	code3, err := o2.Issue(44)
	require.NoError(t, err)
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if uid, ok := o2.Consume(code3); ok && uid == 44 {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	assert.Equal(t, int32(1), wins.Load())
}
