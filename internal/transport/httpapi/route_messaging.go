package httpapi

import "github.com/gin-gonic/gin"

// registerMessagingRoutes 注册消息（messaging）占位路由。
// 对应 API-OUTLINE §10：通知中心、SSE、私信会话与消息。
func registerMessagingRoutes(v1 *gin.RouterGroup) {
	notifications := v1.Group("/messages/notifications")
	{
		notifications.GET("", stub("messaging.ListNotifications"))
		notifications.POST("/read", stub("messaging.MarkNotificationsRead"))
		notifications.GET("/settings", stub("messaging.GetNotificationSettings"))
		notifications.PUT("/settings", stub("messaging.UpdateNotificationSettings"))
	}
	v1.GET("/messages/stream", stub("messaging.StreamNotifications"))

	dm := v1.Group("/dm")
	{
		dm.GET("/conversations", stub("messaging.ListConversations"))
		dm.POST("/conversations", stub("messaging.CreateConversation"))
		dm.GET("/conversations/:id/messages", stub("messaging.ListMessages"))
		dm.POST("/conversations/:id/messages", stub("messaging.SendDirectMessage"))
		dm.POST("/conversations/:id/read", stub("messaging.MarkConversationRead"))
		dm.POST("/conversations/:id/accept", stub("messaging.AcceptConversation"))
		dm.POST("/conversations/:id/reject", stub("messaging.RejectConversation"))
		dm.POST("/conversations/:id/recall", stub("messaging.RecallMessage"))
		dm.POST("/conversations/:id/block", stub("messaging.BlockConversation"))
		dm.GET("/quota", stub("messaging.GetDMQuota"))
	}

	// 私信长连接（WS 网关，骨架阶段直接返回 501）。
	v1.GET("/ws/dm", stub("messaging.ConnectDMWebSocket"))
}
