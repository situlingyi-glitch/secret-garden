package httpapi

import "github.com/gin-gonic/gin"

// registerModerationRoutes 注册举报与申诉（moderation）占位路由。
// 对应 API-OUTLINE §11：/reports、/appeals 与我的处罚。
func registerModerationRoutes(v1 *gin.RouterGroup) {
	v1.POST("/reports", stub("moderation.SubmitReport"))
	v1.GET("/me/reports", stub("moderation.ListMyReports"))
	v1.GET("/reports/:ticket_no", stub("moderation.GetReportTicket"))
	v1.POST("/appeals", stub("moderation.SubmitAppeal"))
	v1.GET("/me/penalties", stub("moderation.ListMyPenalties"))
	v1.GET("/appeals/:appeal_no", stub("moderation.GetAppeal"))
}
