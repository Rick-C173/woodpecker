// Package netguard 用户可控 URL 的出站安全校验。
// 用户自定义模型允许填写 Base URL，必须在保存时与请求时都阻止内网/回环/云元数据地址。
package netguard

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

// BlockedIP 判断回环/私网/链路本地/组播/未指定/CGNAT 地址。
func BlockedIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
		return true
	}
	return false
}

// ValidatePublicBaseURL 校验用户模型 Base URL：仅 https，禁止内网/本机/云元数据地址。
// 域名会做一次 DNS 解析校验；运行时仍需配合 DialContext 的 IP 校验防 DNS rebinding。
func ValidatePublicBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return fmt.Errorf("非法的 Base URL")
	}
	if u.Scheme != "https" {
		return fmt.Errorf("用户模型 Base URL 必须使用 https://")
	}
	if u.User != nil {
		return fmt.Errorf("不能包含用户信息的 Base URL")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return fmt.Errorf("内网或本机地址不可作为 Base URL")
	}
	if ip := net.ParseIP(host); ip != nil {
		if BlockedIP(ip) {
			return fmt.Errorf("内网或本机地址不可作为 Base URL")
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(addrs) == 0 {
		return fmt.Errorf("无法解析 Base URL 域名")
	}
	for _, a := range addrs {
		if BlockedIP(a.IP) {
			return fmt.Errorf("内网或本机地址不可作为 Base URL")
		}
	}
	return nil
}
