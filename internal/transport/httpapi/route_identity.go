package httpapi

import "github.com/gin-gonic/gin"

// registerIdentityRoutes 注册账号与认证（identity）相关占位路由。
// 对应 API-OUTLINE §2：/auth、/me。
func registerIdentityRoutes(v1 *gin.RouterGroup) {
	auth := v1.Group("/auth")
	{
		auth.POST("/register", stub("identity.Register"))
		auth.POST("/login", stub("identity.Login"))
		auth.POST("/code", stub("identity.SendVerifyCode"))
		auth.POST("/login/code", stub("identity.LoginByCode"))
		auth.POST("/oauth/:provider", stub("identity.OAuthLogin"))
		auth.POST("/refresh", stub("identity.RefreshSession"))
		auth.POST("/logout", stub("identity.Logout"))
		auth.POST("/logout-all", stub("identity.LogoutAll"))
		auth.POST("/guest", stub("identity.IssueGuestToken"))
		auth.POST("/guest/merge", stub("identity.MergeGuest"))
	}

	v1.GET("/me", stub("identity.GetMe"))
	v1.PATCH("/me", stub("identity.UpdateMe"))
	v1.POST("/me/country/change", stub("identity.RequestCountryChange"))
	v1.POST("/me/delete", stub("identity.DeleteAccount"))
	v1.GET("/me/export", stub("identity.ExportData"))
}
