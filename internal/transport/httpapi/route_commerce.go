package httpapi

import "github.com/gin-gonic/gin"

// registerCommerceRoutes 注册交易（commerce）占位路由。
// 对应 API-OUTLINE §6 订单、§7 支付回调与内部补偿接口。
func registerCommerceRoutes(v1 *gin.RouterGroup) {
	v1.POST("/orders", stub("commerce.CreateOrder"))
	v1.GET("/orders/:order_no", stub("commerce.GetOrder"))
	v1.POST("/orders/:order_no/pay", stub("commerce.PayOrder"))
	v1.POST("/orders/:order_no/cancel", stub("commerce.CancelOrder"))
	v1.POST("/orders/:order_no/refund/quote", stub("commerce.QuoteRefund"))
	v1.POST("/orders/:order_no/refund", stub("commerce.RefundOrder"))

	// 回调按渠道区分：stripe / paypal / cn-psp / crypto（mock 走内部接口）。
	v1.POST("/webhooks/pay/:channel", stub("commerce.HandleWebhook"))

	internal := v1.Group("/internal")
	{
		internal.POST("/pay/mock", stub("commerce.MockPayment"))
		internal.POST("/orders/:no/reconcile", stub("commerce.ReconcileOrder"))
	}
}
