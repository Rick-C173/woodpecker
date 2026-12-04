package handler_test

// API 前缀守卫：后端全部 HTTP 端点统一挂在 /api/v1 下，接口契约（docs/swagger.json）
// 的 paths 写完整路径——二者不一致时在此失败，而不是等到 Apifox / 前端联调才发现。

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/config"
	"woodpecker/internal/handler"
	"woodpecker/internal/service"
	"woodpecker/internal/testutil"
)

const apiPrefix = "/api/v1/"

// fullRouter 注册全部可选路由的 router（setup() 未注入 Invite/Groups/OIDC/Tokens）。
// 这里只装配不请求：可选 handler 的依赖给 nil 即可（构造函数仅保存引用）。
func fullRouter(t *testing.T) *gin.Engine {
	t.Helper()
	env := setup(t).env
	return handler.NewRouter(handler.Deps{
		Cfg:      &config.Config{LogLevel: "debug"},
		Auth:     handler.NewAuthHandler(env.AuthSvc),
		Admin:    handler.NewAdminUsersHandler(env.AdminSvc),
		KB:       handler.NewKBHandler(env.KBSvc),
		KBIcon:   handler.NewKBIconHandler(service.NewKBIconService(env.KBs, testutil.NewFakeKBIcons(), env.AuditSvc)),
		UserRepo: env.Users,
		Issuer:   env.Issuer,
		KBLookup: env.KBs,
		Pinger:   func(_ context.Context) error { return nil },

		ModelCfg:      handler.NewModelCfgHandler(nil),
		Document:      handler.NewDocumentHandler(nil),
		Search:        handler.NewSearchHandler(nil),
		Chat:          handler.NewChatHandler(nil),
		AdminSettings: handler.NewAdminSettingsHandler(nil, nil),
		Invite: handler.NewInviteHandler(
			service.NewInviteService(nil, nil, nil, nil, "", nil), env.AuthSvc, nil, nil),
		Groups: handler.NewGroupHandler(service.NewGroupService(nil, nil, nil, nil)),
		OIDC:   handler.NewOIDCHandler(service.NewOIDCService(nil, nil, nil, env.Issuer, nil)),
		Tokens: handler.NewAPITokenHandler(service.NewAPITokenService(nil, nil)),
		Profile: handler.NewProfileHandler(service.NewProfileService(
			env.Users, testutil.NewFakeAvatars(), nil, env.AuditSvc)),
		Setup: handler.NewSetupHandler(service.NewBootstrapService(env.Users, env.AuditSvc, service.BootstrapConfig{
			Mode: "web", Token: "test-bootstrap-token-123456",
		})),
		FeatureFlags:     handler.NewFeatureFlagHandler(nil),
		Ops:              handler.NewOpsHandler(&config.Config{}, nil, nil, nil),
		PlatformOverview: handler.NewPlatformOverviewHandler(nil),
		GlobalSearch:     handler.NewGlobalSearchHandler(service.NewGlobalSearchService(nil, nil, nil)),
		Notifications:    handler.NewNotificationHandler(service.NewNotificationService(nil)),
	})
}

// registeredRoutes 路由表 → 「METHOD 完整路径」集合（Routes() 的 Path 已含分组前缀）。
func registeredRoutes(t *testing.T) map[string]bool {
	t.Helper()
	set := map[string]bool{}
	for _, rt := range fullRouter(t).Routes() {
		set[rt.Method+" "+rt.Path] = true
	}
	return set
}

// TestAllRoutesUnderAPIPrefix 所有注册路由（含探针与 MCP）必须位于 /api/v1 下；
// 根路径不注册任何路由（留给内嵌前端 SPA 的 NoRoute 回退）。
func TestAllRoutesUnderAPIPrefix(t *testing.T) {
	registered := registeredRoutes(t)
	require.NotEmpty(t, registered)

	var outside []string
	for key := range registered {
		if !strings.Contains(key, " "+apiPrefix) {
			outside = append(outside, key)
		}
	}
	assert.Empty(t, outside, "以下路由不在 %s 下：", apiPrefix)

	// 可选路由（按依赖是否注入才注册）逐组确认已纳入守卫，避免因未注册而空集通过
	for _, want := range []string{
		"GET /api/v1/healthz", "GET /api/v1/readyz",
		"POST /api/v1/mcp",
		"POST /api/v1/auth/register/invited", // Invite
		"GET /api/v1/admin/groups",           // Groups
		"GET /api/v1/auth/oidc/status",       // OIDC
		"GET /api/v1/tokens",                 // Tokens
	} {
		assert.True(t, registered[want], "缺少路由 %s", want)
	}
}

// swaggerMethods swagger paths 下合法的 HTTP 方法键（忽略 path 级 parameters 等非方法键）。
var swaggerMethods = map[string]bool{
	"get": true, "post": true, "put": true, "patch": true,
	"delete": true, "head": true, "options": true,
}

// TestSwaggerPathsUnderAPIPrefix docs/swagger.json 的 paths 写完整路径（含 /api/v1），
// 且每个 (method, path) 都对应 NewRouter 注册的路由——注解漏前缀/前缀重复/路径笔误在此暴露。
// swagger.json 为本地生成产物（make api-docs，不入库），缺失时跳过。
func TestSwaggerPathsUnderAPIPrefix(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "swagger.json"))
	if err != nil {
		t.Skipf("docs/swagger.json 不存在（未执行 make api-docs），跳过契约校验: %v", err)
	}
	var doc struct {
		BasePath string                                `json:"basePath"`
		Paths    map[string]map[string]json.RawMessage `json:"paths"`
	}
	require.NoError(t, json.Unmarshal(raw, &doc))

	assert.Empty(t, doc.BasePath, "前缀已折叠进 paths，不应再声明 basePath（否则拼成 /api/v1/api/v1）")
	require.NotEmpty(t, doc.Paths)

	registered := registeredRoutes(t)
	for path, ops := range doc.Paths {
		assert.True(t, strings.HasPrefix(path, apiPrefix), "swagger 路径 %s 不在 %s 下", path, apiPrefix)
		ginPath := strings.NewReplacer("{", ":", "}", "").Replace(path) // {kb} → :kb
		for method := range ops {
			if !swaggerMethods[method] {
				continue
			}
			key := strings.ToUpper(method) + " " + ginPath
			assert.True(t, registered[key], "swagger 接口 %s 没有对应的注册路由", key)
		}
	}
}
