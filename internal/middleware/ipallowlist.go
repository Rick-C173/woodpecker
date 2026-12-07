package middleware

// /metrics 来源 IP 白名单（P1-C）：公网部署时避免指标端点裸奔。
// METRICS_ALLOW_CIDRS 为空 = 不限制（开发向后兼容；生产默认仅本机）；
// 非空 = 仅允许列出的 IP/CIDR；"*" 显式表示不限制。
// 配置了但没有任何合法条目时 fail-closed（拒绝全部），避免拼写错误意外放开。

import (
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"woodpecker/internal/httpx"
)

// IPAllowlist 按来源 IP/CIDR 限制访问。raw 为逗号分隔的 IP 或 CIDR（如
// "10.0.0.0/8, 192.0.2.10"）；空字符串表示不限制。
func IPAllowlist(raw string) gin.HandlerFunc {
	parts := strings.Split(raw, ",")
	allowedNets := make([]*net.IPNet, 0, len(parts))
	allowedIPs := make([]net.IP, 0, len(parts))
	hasConfig := false

	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if p == "*" {
			// 仅用于显式关闭白名单（例如受控内网或反代层已完成来源限制）。
			return func(c *gin.Context) { c.Next() }
		}
		hasConfig = true
		if strings.Contains(p, "/") {
			_, n, err := net.ParseCIDR(p)
			if err != nil {
				slog.Error("METRICS_ALLOW_CIDRS 含非法 CIDR", "value", p, "err", err)
				continue
			}
			allowedNets = append(allowedNets, n)
			continue
		}
		ip := net.ParseIP(p)
		if ip == nil {
			slog.Error("METRICS_ALLOW_CIDRS 含非法 IP", "value", p)
			continue
		}
		allowedIPs = append(allowedIPs, ip)
	}

	// 空配置 = 不限制（默认行为与 P1-C 之前一致）。
	if !hasConfig {
		return func(c *gin.Context) { c.Next() }
	}
	// 配了但全部无效：fail-closed，提示运维修正而不是静默放开。
	if len(allowedNets) == 0 && len(allowedIPs) == 0 {
		slog.Error("METRICS_ALLOW_CIDRS 无有效条目，指标端点将拒绝所有来源")
		return func(c *gin.Context) {
			httpx.AbortFailWith(c, http.StatusForbidden, httpx.CodeForbidden, "指标端点不允许访问")
		}
	}

	return func(c *gin.Context) {
		// 使用 RemoteIP（TCP 对端），不信任 X-Forwarded-For：白名单是安全边界，
		// 不能让调用方通过伪造转发头绕过。反向代理场景应在代理层按真实客户端 IP 过滤。
		ip := net.ParseIP(c.RemoteIP())
		if ip == nil {
			httpx.AbortFailWith(c, http.StatusForbidden, httpx.CodeForbidden, "指标端点不允许访问")
			return
		}
		for _, n := range allowedNets {
			if n.Contains(ip) {
				c.Next()
				return
			}
		}
		for _, allowed := range allowedIPs {
			if allowed.Equal(ip) {
				c.Next()
				return
			}
		}
		httpx.AbortFailWith(c, http.StatusForbidden, httpx.CodeForbidden, "指标端点不允许访问")
	}
}
