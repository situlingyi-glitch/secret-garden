// Package httpapi 负责 HTTP 路由注册。骨架阶段只产出路由分组与 501 占位，
// handler 一律通过 stub() 返回统一错误结构，不承载任何业务逻辑。
package httpapi

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/secret-garden/secret-garden/internal/app"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
	"github.com/secret-garden/secret-garden/internal/platform/httpserver"
)

// Options 是路由构造依赖。
type Options struct {
	Logger    *slog.Logger
	Modules   app.Modules
	Readiness []httpserver.Dependency
	// Debug 为 true 时保留 gin 的 debug 模式（打印路由表），生产一律关闭。
	Debug bool
}

// New 组装 gin 引擎：全局中间件 + 健康检查 + /api/v1 各业务分组。
func New(opts Options) *gin.Engine {
	if !opts.Debug {
		gin.SetMode(gin.ReleaseMode)
	}
	engine := gin.New()
	engine.Use(
		httpserver.Recovery(opts.Logger),
		httpserver.RequestID(),
		httpserver.AccessLog(opts.Logger),
	)

	// 探针不放在 /api/v1 下，避免被版本化与鉴权中间件影响。
	engine.GET("/healthz", httpserver.Healthz)
	engine.GET("/readyz", httpserver.Readyz(opts.Logger, opts.Readiness))

	v1 := engine.Group("/api/v1")
	registerIdentityRoutes(v1)   // /auth、/me
	registerRegionRoutes(v1)     // /config
	registerContentRoutes(v1)    // /dramas、/episodes 列表
	registerPlaybackRoutes(v1)   // /episodes 播放令牌与进度
	registerLedgerRoutes(v1)     // /unlocks、/wallet、/me/unlocks
	registerCommerceRoutes(v1)   // /orders、/webhooks、/internal
	registerAIRoutes(v1)         // /ai
	registerCommunityRoutes(v1)  // /users、/posts、/feed、/topics、/rank
	registerMessagingRoutes(v1)  // /messages、/dm
	registerModerationRoutes(v1) // /reports、/appeals、/me/penalties
	registerAdminRoutes(v1)      // /admin

	engine.NoRoute(func(c *gin.Context) {
		httpserver.Fail(c, apperr.New(apperr.CodeNotFound, "接口不存在"))
	})

	return engine
}

// stub 生成占位 handler：接口已定义、能力未实现，统一返回 501 + NOT_IMPLEMENTED。
func stub(operation string) gin.HandlerFunc {
	return func(c *gin.Context) {
		httpserver.Fail(c, apperr.NotImplemented(operation))
	}
}
