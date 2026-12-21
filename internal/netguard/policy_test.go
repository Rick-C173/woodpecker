package netguard

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestPolicyBlocked(t *testing.T) {
	loopbackOK, err := NewPolicy("127.0.0.0/8,::1/128")
	if err != nil {
		t.Fatalf("解析放行清单: %v", err)
	}
	intranetOK, err := NewPolicy("10.0.0.0/8, 192.168.1.7")
	if err != nil {
		t.Fatalf("解析放行清单: %v", err)
	}
	cases := []struct {
		name    string
		policy  *Policy
		ip      string
		blocked bool
	}{
		{"默认策略拒绝回环", DefaultPolicy(), "127.0.0.1", true},
		{"默认策略拒绝 IPv6 回环", DefaultPolicy(), "::1", true},
		{"默认策略拒绝 IPv4 映射的回环", DefaultPolicy(), "::ffff:127.0.0.1", true},
		{"默认策略拒绝私网", DefaultPolicy(), "10.1.2.3", true},
		{"默认策略拒绝云元数据", DefaultPolicy(), "169.254.169.254", true},
		{"默认策略拒绝 CGNAT 元数据", DefaultPolicy(), "100.100.100.200", true},
		{"默认策略放行公网 IPv4", DefaultPolicy(), "8.8.8.8", false},
		{"默认策略放行公网 IPv6", DefaultPolicy(), "2606:4700::1111", false},
		{"nil 地址视为拒绝", DefaultPolicy(), "", true},
		{"放行回环后回环可用", loopbackOK, "127.0.0.1", false},
		{"放行回环不放行私网", loopbackOK, "10.0.0.1", true},
		{"放行回环不放行链路本地", loopbackOK, "169.254.169.254", true},
		{"放行内网网段后网段内可用", intranetOK, "10.2.3.4", false},
		{"放行单个 IP", intranetOK, "192.168.1.7", false},
		{"放行单个 IP 不扩散到同网段", intranetOK, "192.168.1.8", true},
		{"放行内网不放行回环", intranetOK, "127.0.0.1", true},
		{"放行内网不放行链路本地", intranetOK, "169.254.169.254", true},
	}
	for _, c := range cases {
		if got := c.policy.Blocked(parseIP(c.ip)); got != c.blocked {
			t.Errorf("%s: Blocked(%q) = %v，期望 %v", c.name, c.ip, got, c.blocked)
		}
	}
}

func parseIP(s string) net.IP {
	if s == "" {
		return nil
	}
	return net.ParseIP(s)
}

func TestNewPolicyRejectsInvalidEntries(t *testing.T) {
	for _, raw := range []string{"not-an-ip", "10.0.0.0/33", "10.0.0.0/8,garbage", "fd00::/129"} {
		if _, err := NewPolicy(raw); err == nil {
			t.Errorf("NewPolicy(%q) 应返回错误", raw)
		}
	}
	for _, raw := range []string{"", "  ", "10.0.0.0/8", "192.168.1.7", "fd00::/8"} {
		if _, err := NewPolicy(raw); err != nil {
			t.Errorf("NewPolicy(%q) 不应返回错误: %v", raw, err)
		}
	}
}

func TestPolicyCheckHost(t *testing.T) {
	ctx := context.Background()
	loopbackOK, _ := NewPolicy("127.0.0.0/8,::1/128")

	if err := DefaultPolicy().CheckHost(ctx, "localhost"); err == nil {
		t.Error("默认策略应拒绝 localhost")
	}
	if err := DefaultPolicy().CheckHost(ctx, "127.0.0.1"); err == nil {
		t.Error("默认策略应拒绝 127.0.0.1")
	}
	if err := DefaultPolicy().CheckHost(ctx, "169.254.169.254"); err == nil {
		t.Error("默认策略应拒绝云元数据地址")
	}
	if err := loopbackOK.CheckHost(ctx, "127.0.0.1"); err != nil {
		t.Errorf("放行回环后应通过: %v", err)
	}
	if err := DefaultPolicy().CheckHost(ctx, ""); err == nil {
		t.Error("空主机名应被拒绝")
	}
}

// 连接时校验：默认策略下回环连接在拨号阶段被拒，请求不会到达本机服务；放行后才放行。
func TestPolicyTransportBlocksAtDialTime(t *testing.T) {
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("ok"))
	}))
	defer ts.Close()

	blocked := &http.Client{Transport: DefaultPolicy().Transport()}
	resp, err := blocked.Get(ts.URL)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("默认策略下访问回环地址应失败")
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("请求不应到达服务端，实际命中 %d 次", got)
	}

	loopbackOK, _ := NewPolicy("127.0.0.0/8")
	allowed := &http.Client{Transport: loopbackOK.Transport()}
	resp2, err := allowed.Get(ts.URL)
	if err != nil {
		t.Fatalf("放行回环后应可访问: %v", err)
	}
	_ = resp2.Body.Close()
	if got := hits.Load(); got != 1 {
		t.Fatalf("放行后应命中 1 次，实际 %d 次", got)
	}
}
