package httpapi

import "github.com/gin-gonic/gin"

// registerAdminRoutes 注册管理后台（admin）占位路由。
// 对应 API-OUTLINE §12：后台为同一 API 的独立会话前端，写操作需权限码与审计。
func registerAdminRoutes(v1 *gin.RouterGroup) {
	admin := v1.Group("/admin")

	// 内容与版权
	admin.GET("/dramas", stub("admin.ListDramas"))
	admin.POST("/dramas", stub("admin.CreateDrama"))
	admin.PATCH("/dramas/:id", stub("admin.UpdateDrama"))
	admin.PUT("/dramas/:id/country-policy/:country", stub("admin.UpdateDramaCountryPolicy"))
	admin.GET("/episodes", stub("admin.ListEpisodes"))
	admin.POST("/episodes", stub("admin.CreateEpisode"))
	admin.PATCH("/episodes/:id", stub("admin.UpdateEpisode"))
	admin.POST("/episodes/:id/transcode", stub("admin.TriggerTranscode"))
	admin.GET("/contracts", stub("admin.ListContracts"))
	admin.POST("/contracts", stub("admin.CreateContract"))
	admin.PUT("/contracts/:id/territories", stub("admin.UpdateContractTerritories"))

	// 模型与渠道配置
	admin.GET("/providers", stub("admin.ListModelProviders"))
	admin.POST("/providers", stub("admin.CreateModelProvider"))
	admin.PATCH("/providers/:id", stub("admin.UpdateModelProvider"))
	admin.POST("/providers/:id/test", stub("admin.TestModelProvider"))
	admin.GET("/models", stub("admin.ListModels"))
	admin.POST("/models", stub("admin.CreateModel"))
	admin.PATCH("/models/:id", stub("admin.UpdateModel"))
	admin.GET("/regions/:code/payment-channels", stub("admin.GetPaymentChannels"))
	admin.PUT("/regions/:code/payment-channels", stub("admin.UpdatePaymentChannels"))
	admin.PUT("/regions/:code/tax", stub("admin.UpdateRegionTax"))

	// 交易、调账与汇率
	admin.GET("/orders", stub("admin.ListOrders"))
	admin.POST("/orders/:no/refund", stub("admin.RefundOrder"))
	admin.GET("/ledger/transactions", stub("admin.ListLedgerTransactions"))
	admin.POST("/ledger/adjustments", stub("admin.CreateLedgerAdjustment"))
	admin.POST("/ledger/adjustments/:id/approve", stub("admin.ApproveLedgerAdjustment"))
	admin.GET("/fx", stub("admin.ListFXRates"))
	admin.POST("/fx/override", stub("admin.OverrideFXRate"))

	// 结算与退款冲减
	admin.GET("/settlement/preview", stub("admin.PreviewSettlement"))
	admin.GET("/settlement/adjustments", stub("admin.ListSettlementAdjustments"))
	admin.POST("/settlement/adjustments/:id/confirm", stub("admin.ConfirmSettlementAdjustment"))

	// 用户治理
	admin.GET("/users/:id", stub("admin.GetUser"))
	admin.POST("/users/:id/ban", stub("admin.BanUser"))
	admin.POST("/users/:id/unban", stub("admin.UnbanUser"))

	// 审核工作台
	admin.GET("/moderation/cases", stub("admin.ListModerationCases"))
	admin.GET("/moderation/cases/:id", stub("admin.GetModerationCase"))
	admin.POST("/moderation/cases/:id/claim", stub("admin.ClaimModerationCase"))
	admin.POST("/moderation/cases/:id/decide", stub("admin.DecideModerationCase"))
	admin.POST("/moderation/cases/:id/escalate", stub("admin.EscalateModerationCase"))
	admin.GET("/moderation/appeals", stub("admin.ListModerationAppeals"))
	admin.POST("/moderation/appeals/:id/decide", stub("admin.DecideModerationAppeal"))
	admin.POST("/moderation/actions/:id/revoke", stub("admin.RevokeModerationAction"))
	admin.GET("/moderation/rules", stub("admin.ListModerationRules"))
	admin.POST("/moderation/rules", stub("admin.CreateModerationRule"))
	admin.POST("/moderation/rules/:id/publish", stub("admin.PublishModerationRule"))

	// 社区运营
	admin.GET("/topics", stub("admin.ListTopics"))
	admin.POST("/topics", stub("admin.CreateTopic"))
	admin.PATCH("/topics/:id", stub("admin.UpdateTopic"))
	admin.POST("/topics/:id/merge", stub("admin.MergeTopic"))
	admin.PUT("/feed/config", stub("admin.UpdateFeedConfig"))
	admin.PUT("/rank/config", stub("admin.UpdateRankConfig"))
	admin.POST("/rank/:board/clear", stub("admin.ClearRank"))
	admin.GET("/community/upload-quota", stub("admin.GetUploadQuota"))
	admin.PUT("/community/upload-quota", stub("admin.UpdateUploadQuota"))

	// 系统：RBAC、审计、i18n 发布
	admin.GET("/roles", stub("admin.ListRoles"))
	admin.POST("/roles", stub("admin.CreateRole"))
	admin.GET("/audit-logs", stub("admin.ListAuditLogs"))
	admin.POST("/i18n/releases", stub("admin.PublishI18nRelease"))
}
