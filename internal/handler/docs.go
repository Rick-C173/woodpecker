package handler

import (
	"strings"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	_ "woodpecker/docs" // 注册 swag 生成的 OpenAPI 模板
)

// registerAPIDocs 仅在开发环境暴露 Swagger UI 与 OpenAPI JSON。
// 生产/预发布等环境不注册路由，避免公开接口清单与调试入口。
func registerAPIDocs(v1 *gin.RouterGroup, env string) {
	if strings.ToLower(strings.TrimSpace(env)) != "development" {
		return
	}
	v1.GET("/docs/*any", ginSwagger.WrapHandler(
		swaggerFiles.Handler,
		ginSwagger.URL("/api/v1/docs/doc.json"),
	))
}
