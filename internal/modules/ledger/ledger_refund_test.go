package ledger

import (
	"testing"
	"time"

	"github.com/secret-garden/secret-garden/internal/modules/ledger/api"
)

// TestC1PartialRefund 用例 C1：充值 100、消费 30、退款 70；赠送桶不受影响。
func TestC1PartialRefund(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 30})
	e.grantPaid("OD-C1", 100, 10)
	e.mustUnlock(api.ScopeEpisode, 5, "c1-unlock")
	e.grantGift(20, e.clock.Now().Add(30*24*time.Hour), "gift-c1")

	quote, err := e.svc.RefundQuote(e.ctx, api.RefundQuoteInput{UserID: e.userID, OrderNo: "OD-C1"})
	if err != nil {
		t.Fatalf("退款试算失败: %v", err)
	}
	if quote.RefundableCredits != 70 || quote.RefundableAmount != 7.00 {
		t.Fatalf("可退期望 70 积分 / $7.00，实际 %d / %v", quote.RefundableCredits, quote.RefundableAmount)
	}
	if quote.GiftCredits != 20 {
		t.Fatalf("赠送积分展示期望 20，实际 %d", quote.GiftCredits)
	}

	res, err := e.svc.Refund(e.ctx, api.RefundInput{
		UserID: e.userID, OrderNo: "OD-C1", QuoteToken: quote.QuoteToken, IdemKey: "refund-c1",
	})
	if err != nil {
		t.Fatalf("退款失败: %v", err)
	}
	if res.Credits != 70 || res.Amount != 7.00 {
		t.Fatalf("退款期望 70 / $7.00，实际 %d / %v", res.Credits, res.Amount)
	}

	var remaining int64
	var status string
	if err := e.pool.QueryRow(e.ctx, `SELECT remaining_amount, status FROM credit_lot
		WHERE user_id = $1 AND fund_source = 'paid'`, e.userID).Scan(&remaining, &status); err != nil {
		t.Fatalf("查询充值批次失败: %v", err)
	}
	if remaining != 0 || status != "revoked" {
		t.Fatalf("充值批次期望 0/revoked，实际 %d/%s", remaining, status)
	}
	if got := e.count(`SELECT count(*) FROM credit_lot WHERE user_id = $1 AND bucket = 'gift' AND remaining_amount = 20`,
		e.userID); got != 1 {
		t.Fatalf("赠送批次不应被退款影响，剩余 20 的批次数量 %d", got)
	}
	var refundTxnNo string
	if err := e.pool.QueryRow(e.ctx, `SELECT txn_no FROM credit_txn WHERE scene = 'refund'`).Scan(&refundTxnNo); err != nil {
		t.Fatalf("退款凭证缺失: %v", err)
	}
	assertInvariants(t, e.pool)
}

// TestC9RefundAcrossOrders 用例 C9：多笔充值跨订单退款，按批次折算实付。
func TestC9RefundAcrossOrders(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 20})
	e.grantPaid("OD-A", 60, 6) // unit_cost 0.10
	e.mustUnlock(api.ScopeEpisode, 1, "c9-unlock")
	e.grantPaid("OD-B", 100, 8) // unit_cost 0.08
	e.grantGift(50, e.clock.Now().Add(30*24*time.Hour), "gift-c9")
	e.addPayment("OD-A", "stripe", 6)
	e.addPayment("OD-B", "paypal", 8)

	quote, err := e.svc.RefundQuote(e.ctx, api.RefundQuoteInput{UserID: e.userID, OrderNo: "OD-A"})
	if err != nil {
		t.Fatalf("退款试算失败: %v", err)
	}
	if quote.RefundableCredits != 140 {
		t.Fatalf("可退积分期望 140（A 剩 40 + B 100），实际 %d", quote.RefundableCredits)
	}
	if quote.RefundableAmount != 12.00 {
		t.Fatalf("可退金额期望 $12.00，实际 %v", quote.RefundableAmount)
	}
	if len(quote.Breakdown) != 2 {
		t.Fatalf("退款分摊期望 2 条，实际 %+v", quote.Breakdown)
	}
	if quote.Breakdown[0].UnitCost != 0.10 || quote.Breakdown[0].Amount != 4.00 {
		t.Fatalf("订单 A 分摊期望 40×0.10=$4.00，实际 %+v", quote.Breakdown[0])
	}
	if quote.Breakdown[1].UnitCost != 0.08 || quote.Breakdown[1].Amount != 8.00 {
		t.Fatalf("订单 B 分摊期望 100×0.08=$8.00，实际 %+v", quote.Breakdown[1])
	}
	if quote.Breakdown[0].SourceOrderNo != "OD-A" || quote.Breakdown[0].Channel != "stripe" {
		t.Fatalf("订单 A 分摊应带 source_order_no=OD-A / channel=stripe，实际 %+v", quote.Breakdown[0])
	}
	if quote.Breakdown[1].SourceOrderNo != "OD-B" || quote.Breakdown[1].Channel != "paypal" {
		t.Fatalf("订单 B 分摊应带 source_order_no=OD-B / channel=paypal，实际 %+v", quote.Breakdown[1])
	}

	res, err := e.svc.Refund(e.ctx, api.RefundInput{
		UserID: e.userID, OrderNo: "OD-A", QuoteToken: quote.QuoteToken, IdemKey: "refund-c9",
	})
	if err != nil {
		t.Fatalf("退款失败: %v", err)
	}
	if res.Amount != 12.00 {
		t.Fatalf("退款金额期望 $12.00，实际 %v", res.Amount)
	}
	if got := e.count(`SELECT count(*) FROM refund_allocation`); got != 2 {
		t.Fatalf("退款分摊明细期望 2 条，实际 %d", got)
	}
	if got := e.count(`SELECT count(*) FROM refund_allocation
		WHERE source_order_id IN ('OD-A', 'OD-B') AND channel IN ('stripe', 'paypal')
		  AND fx_rate_snapshot = 1`); got != 2 {
		t.Fatalf("退款分摊应回填来源订单/渠道/汇率快照，实际匹配 %d 条", got)
	}
	if len(res.Refunds) != 2 {
		t.Fatalf("按渠道拆分期望 2 条，实际 %+v", res.Refunds)
	}
	channelAmounts := map[string]float64{}
	for _, item := range res.Refunds {
		channelAmounts[item.Channel] = item.Amount
	}
	if channelAmounts["stripe"] != 4.00 || channelAmounts["paypal"] != 8.00 {
		t.Fatalf("渠道退款期望 stripe=$4.00 / paypal=$8.00，实际 %+v", res.Refunds)
	}
	if got := e.count(`SELECT count(*) FROM credit_lot WHERE fund_source = 'paid' AND remaining_amount > 0`); got != 0 {
		t.Fatalf("退款后付费批次应无剩余，实际 %d 个批次有剩余", got)
	}
	if got := e.count(`SELECT count(*) FROM credit_lot WHERE bucket = 'gift' AND remaining_amount = 50`); got != 1 {
		t.Fatalf("赠送批次不应参与退款，剩余 50 的批次数量 %d", got)
	}
	assertInvariants(t, e.pool)
}
