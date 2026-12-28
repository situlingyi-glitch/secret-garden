package httpapi

import "github.com/gin-gonic/gin"

// registerCommunityRoutes 注册社区（community）占位路由。
// 对应 API-OUTLINE §9：个人主页与关系、五类帖、媒体上传、三流 Feed、互动、话题与榜单。
func registerCommunityRoutes(v1 *gin.RouterGroup) {
	// 个人主页与关系
	v1.GET("/users/:id", stub("community.GetProfile"))
	v1.GET("/users/:id/posts", stub("community.ListUserPosts"))
	v1.GET("/users/:id/favorites", stub("community.ListUserFavorites"))
	v1.GET("/users/:id/share-card", stub("community.GetUserShareCard"))
	v1.PATCH("/me/profile", stub("community.UpdateProfile"))
	v1.POST("/users/:id/follow", stub("community.FollowUser"))
	v1.DELETE("/users/:id/follow", stub("community.UnfollowUser"))
	v1.GET("/me/following", stub("community.ListFollowing"))
	v1.GET("/me/followers", stub("community.ListFollowers"))
	v1.POST("/users/:id/block", stub("community.BlockUser"))
	v1.DELETE("/users/:id/block", stub("community.UnblockUser"))
	v1.GET("/me/blacklist", stub("community.ListBlacklist"))

	// 发布与帖子
	v1.POST("/posts", stub("community.CreatePost"))
	v1.POST("/posts/drafts", stub("community.SaveDraft"))
	v1.GET("/posts/:id", stub("community.GetPost"))
	v1.PATCH("/posts/:id", stub("community.UpdatePost"))
	v1.DELETE("/posts/:id", stub("community.DeletePost"))
	v1.POST("/posts/:id/share", stub("community.SharePost"))
	v1.GET("/posts/:id/share-card", stub("community.GetPostShareCard"))

	// 媒体上传（分片 + 转码）
	uploads := v1.Group("/community/uploads")
	{
		uploads.POST("", stub("community.InitUpload"))
		uploads.POST("/:id/parts", stub("community.SignUploadParts"))
		uploads.POST("/:id/complete", stub("community.CompleteUpload"))
		uploads.GET("/:id", stub("community.GetUpload"))
		uploads.DELETE("/:id", stub("community.CancelUpload"))
	}

	// 三流 Feed
	v1.GET("/feed/following", stub("community.FollowingFeed"))
	v1.GET("/feed/recommend", stub("community.RecommendFeed"))
	v1.GET("/feed/topic/:slug", stub("community.TopicFeed"))
	v1.POST("/feed/read", stub("community.MarkFeedRead"))

	// 互动：评论、点赞、收藏
	v1.GET("/posts/:id/comments", stub("community.ListComments"))
	v1.POST("/posts/:id/comments", stub("community.CreateComment"))
	v1.GET("/comments/:id/replies", stub("community.ListReplies"))
	v1.DELETE("/comments/:id", stub("community.DeleteComment"))
	v1.POST("/posts/:id/like", stub("community.LikePost"))
	v1.DELETE("/posts/:id/like", stub("community.UnlikePost"))
	v1.POST("/comments/:id/like", stub("community.LikeComment"))
	v1.DELETE("/comments/:id/like", stub("community.UnlikeComment"))
	v1.POST("/posts/:id/favorite", stub("community.FavoritePost"))
	v1.DELETE("/posts/:id/favorite", stub("community.UnfavoritePost"))
	v1.GET("/me/favorites", stub("community.ListMyFavorites"))

	// 话题与榜单
	v1.GET("/topics", stub("community.ListTopics"))
	v1.GET("/topics/:slug", stub("community.GetTopic"))
	v1.POST("/topics/:id/follow", stub("community.FollowTopic"))
	v1.DELETE("/topics/:id/follow", stub("community.UnfollowTopic"))
	v1.GET("/rank/:board", stub("community.GetRank"))
	v1.GET("/rank/:board/me", stub("community.GetMyRank"))
}
