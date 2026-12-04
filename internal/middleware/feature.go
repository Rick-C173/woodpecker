package middleware

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"woodpecker/internal/httpx"
)

// FeatureEnabled 功能开关判定（service.FeatureFlagService.Enabled 满足）。
type FeatureEnabled func(ctx context.Context, key string) bool

// FeatureGate 功能开关门槛（P1）：开关关闭时返回 403（不依赖前端隐藏）。
// enabled 为 nil 时一律放行（最小组装/测试兼容）。
func FeatureGate(enabled FeatureEnabled, key string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if enabled != nil && !enabled(c.Request.Context(), key) {
			httpx.AbortFailWith(c, http.StatusForbidden, httpx.CodeForbidden, "该功能已被管理员关闭")
			return
		}
		c.Next()
	}
}
