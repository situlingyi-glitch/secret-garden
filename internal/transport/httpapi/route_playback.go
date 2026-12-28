package httpapi

import "github.com/gin-gonic/gin"

// registerPlaybackRoutes 注册播放（playback）占位路由。
// 对应 API-OUTLINE §4：播放令牌、进度、字幕轨。
func registerPlaybackRoutes(v1 *gin.RouterGroup) {
	episodes := v1.Group("/episodes/:id")
	{
		episodes.GET("/play-token", stub("playback.IssuePlayToken"))
		episodes.PUT("/progress", stub("playback.ReportProgress"))
		episodes.GET("/subtitles", stub("playback.ListSubtitles"))
	}
}
