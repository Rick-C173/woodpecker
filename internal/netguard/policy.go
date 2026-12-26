package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ErrBlocked 目标地址命中出站策略拒绝（回环/私网/链路本地等）。
// 与域名解析失败（LookupIPAddr 错误）严格区分：只有 ErrBlocked 才应被判为不可重试的策略拒绝。
var ErrBlocked = errors.New("目标地址被出站策略拒绝")

// Policy 摄取类出站请求（网页 URL、Git 仓库）的访问策略。
//
// 默认拒绝回环、私网、CGNAT 等非公网地址；私有化部署需要访问内网页面或内网 Git 时，
// 由管理员通过 FETCH_ALLOW_CIDRS 显式放行。链路本地、未指定与组播地址没有放行口子
// （云元数据 169.254.169.254 属于链路本地）。
type Policy struct {
	allow []*net.IPNet

	mu        sync.Mutex
	transport *http.Transport
}

// DefaultPolicy 不放行任何网段的策略。
func DefaultPolicy() *Policy { return &Policy{} }

// NewPolicy 解析逗号分隔的 IP/CIDR 放行清单。任一条目非法即返回错误：
// 放行清单是安全边界，配置写错必须在启动期暴露，不能静默忽略。
func NewPolicy(allowCIDRs string) (*Policy, error) {
	nets, err := ParseCIDRList(allowCIDRs)
	if err != nil {
		return nil, fmt.Errorf("放行清单%w", err)
	}
	return &Policy{allow: nets}, nil
}

// ParseCIDRList 解析逗号分隔的 IP/CIDR 清单（裸 IP 按 /32、/128 处理），任一条目非法即报错。
// 摄取出站放行清单（FETCH_ALLOW_CIDRS）与可信代理清单（TRUSTED_PROXIES）共用：
// 两份清单都是安全边界，写错必须在启动期暴露。
func ParseCIDRList(list string) ([]*net.IPNet, error) {
	var nets []*net.IPNet
	for _, part := range strings.Split(list, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			ip := net.ParseIP(part)
			if ip == nil {
				return nil, fmt.Errorf("含非法 IP: %q", part)
			}
			if ip.To4() != nil {
				part += "/32"
			} else {
				part += "/128"
			}
		}
		_, n, err := net.ParseCIDR(part)
		if err != nil {
			return nil, fmt.Errorf("含非法 CIDR: %q", part)
		}
		nets = append(nets, n)
	}
	return nets, nil
}

// Blocked 目标 IP 是否被策略拒绝：链路本地等地址始终拒绝，其余非公网地址只有命中放行清单才放行。
func (p *Policy) Blocked(ip net.IP) bool {
	if ip == nil || alwaysBlocked(ip) {
		return true
	}
	for _, n := range p.allow {
		if n.Contains(ip) {
			return false
		}
	}
	return BlockedIP(ip)
}

// CheckHost 校验主机名：IP 字面量直接判定，域名则解析后逐个判定，任一结果被拒绝即拒绝。
// 适合在"创建任务时"给出即时反馈；真正的防线是 DialContext（连接时校验并固定 IP）。
func (p *Policy) CheckHost(ctx context.Context, host string) error {
	_, err := p.ResolveHost(ctx, host)
	return err
}

// ResolveHost 校验并返回本次解析出的 IP。调用方需要自行固定连接目标时（如不支持自定义
// DialContext 的 SSH 客户端），必须使用这里返回的 IP，不能再次解析主机名。
func (p *Policy) ResolveHost(ctx context.Context, host string) ([]net.IP, error) {
	h := strings.TrimSpace(host)
	if h == "" {
		return nil, fmt.Errorf("地址缺少主机名")
	}
	if strings.EqualFold(h, "localhost") || strings.HasSuffix(strings.ToLower(h), ".localhost") {
		return nil, fmt.Errorf("%w: %s（%s）", ErrBlocked, describe(net.IPv4(127, 0, 0, 1)), h)
	}
	if ip := net.ParseIP(h); ip != nil {
		if err := p.checkIP(ip); err != nil {
			return nil, err
		}
		return []net.IP{ip}, nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, h)
	if err != nil || len(addrs) == 0 {
		return nil, fmt.Errorf("无法解析域名 %s", h)
	}
	ips := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		if err := p.checkIP(a.IP); err != nil {
			return nil, err
		}
		ips = append(ips, a.IP)
	}
	return ips, nil
}

func (p *Policy) checkIP(ip net.IP) error {
	if !p.Blocked(ip) {
		return nil
	}
	return fmt.Errorf("%w: 目标解析到%s（%s）", ErrBlocked, describe(ip), ip)
}

// DialContext 解析 → 校验 → 只连接校验通过的 IP。校验与连接使用同一次解析结果，
// 域名随后再变解析（DNS rebinding）也连不上未校验的地址。
func (p *Policy) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("目标地址无可用 IP")
	}
	for _, a := range addrs {
		if p.Blocked(a.IP) {
			return nil, fmt.Errorf("%w: 目标解析到%s（%s）", ErrBlocked, describe(a.IP), a.IP)
		}
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	var lastErr error
	for _, a := range addrs {
		conn, derr := dialer.DialContext(ctx, network, net.JoinHostPort(a.IP.String(), port))
		if derr == nil {
			return conn, nil
		}
		lastErr = derr
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("目标地址无可用 IP")
	}
	return nil, lastErr
}

// Transport 基于默认出站配置的 HTTP Transport，拨号固定到校验通过的 IP。
// 不使用环境代理：经代理时目标由代理解析和连接，策略会被绕过。
// 同一策略复用一个连接池（并发安全）。
func (p *Policy) Transport() *http.Transport {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.transport == nil {
		t := &http.Transport{}
		if base, ok := http.DefaultTransport.(*http.Transport); ok {
			t = base.Clone()
		}
		t.Proxy = nil
		t.DialContext = p.DialContext
		p.transport = t
	}
	return p.transport
}

// alwaysBlocked 没有放行口子的地址：链路本地（含云元数据）、未指定、组播。
func alwaysBlocked(ip net.IP) bool {
	return ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}

// describe 拒绝原因的分类（错误文案用）。
func describe(ip net.IP) string {
	switch {
	case ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast():
		return "云元数据或链路本地地址"
	case ip.IsLoopback():
		return "回环地址"
	case ip.IsUnspecified() || ip.IsMulticast():
		return "不可路由地址"
	default:
		return "内网地址"
	}
}
