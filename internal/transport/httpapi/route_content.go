package httpapi

import "github.com/gin-gonic/gin"

// registerContentRoutes 注册内容与版权（content）占位路由。
// 对应 API-OUTLINE §4：/dramas 与 /me/following/dramas。
func registerContentRoutes(v1 *gin.RouterGroup) {
	v1.GET("/dramas", stub("content.ListDramas"))
	v1.GET("/dramas/:id", stub("content.GetDrama"))
	v1.GET("/dramas/:id/episodes", stub("content.ListEpisodes"))
	v1.POST("/dramas/:id/follow", stub("content.FollowDrama"))
	v1.DELETE("/dramas/:id/follow", stub("content.UnfollowDrama"))
	v1.GET("/me/following/dramas", stub("content.ListFollowingDramas"))
}
