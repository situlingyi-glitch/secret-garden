package httpapi

import "github.com/gin-gonic/gin"

// registerRegionRoutes 注册地区与配置（region）占位路由。
// 对应 API-OUTLINE §3：/config。套餐与模型分别属于 commerce / ai，
// 但路径统一在 /config 下，故一并在此登记。
func registerRegionRoutes(v1 *gin.RouterGroup) {
	cfg := v1.Group("/config")
	{
		cfg.GET("/region", stub("region.GetRegion"))
		cfg.GET("/i18n/:locale", stub("platform.Translate"))
		cfg.GET("/packages", stub("commerce.ListPackages"))
		cfg.GET("/models", stub("ai.ListModels"))
		cfg.GET("/fx", stub("region.GetFXRates"))
	}
}
