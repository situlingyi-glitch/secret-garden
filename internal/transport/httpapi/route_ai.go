package httpapi

import "github.com/gin-gonic/gin"

// registerAIRoutes 注册 AI 创作（ai）占位路由。
// 对应 API-OUTLINE §8：/ai/estimate、/ai/tasks、/ai/assets。
func registerAIRoutes(v1 *gin.RouterGroup) {
	ai := v1.Group("/ai")
	{
		ai.POST("/estimate", stub("ai.Estimate"))
		ai.POST("/tasks", stub("ai.SubmitTask"))
		ai.GET("/tasks", stub("ai.ListTasks"))
		ai.GET("/tasks/:task_no", stub("ai.GetTask"))
		ai.POST("/tasks/:task_no/cancel", stub("ai.CancelTask"))
		ai.POST("/tasks/:task_no/retry", stub("ai.RetryTask"))
		ai.GET("/assets", stub("ai.ListAssets"))
		ai.DELETE("/assets/:id", stub("ai.DeleteAsset"))
	}
}
