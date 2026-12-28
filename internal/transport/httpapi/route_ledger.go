package httpapi

import "github.com/gin-gonic/gin"

// registerLedgerRoutes 注册积分账本（ledger）占位路由。
// 对应 API-OUTLINE §5 解锁与权益、§6 钱包：/unlocks、/me/unlocks、/wallet。
func registerLedgerRoutes(v1 *gin.RouterGroup) {
	v1.POST("/unlocks/quote", stub("ledger.QuoteUnlock"))
	v1.POST("/unlocks", stub("ledger.Unlock"))
	v1.GET("/me/unlocks", stub("ledger.ListMyUnlocks"))
	v1.GET("/me/unlocks/:drama_id", stub("ledger.GetMyUnlock"))

	wallet := v1.Group("/wallet")
	{
		wallet.GET("", stub("ledger.Wallet"))
		wallet.GET("/lots", stub("ledger.ListLots"))
		wallet.GET("/transactions", stub("ledger.ListTransactions"))
		wallet.GET("/transactions/:txn_no", stub("ledger.GetTransaction"))
	}
}
