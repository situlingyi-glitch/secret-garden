package ledger

import (
	"testing"

	"github.com/secret-garden/secret-garden/internal/modules/ledger/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// TestRefundNoRefundableLot 无未消耗充值批次时返回 NO_REFUNDABLE_LOT。
func TestRefundNoRefundableLot(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 30})
	e.grantPaid("OD-EMPTY", 30, 3)
	e.mustUnlock(api.ScopeEpisode, 1, "empty-unlock")

	_, err := e.svc.RefundQuote(e.ctx, api.RefundQuoteInput{UserID: e.userID, OrderNo: "OD-EMPTY"})
	requireCode(t, err, apperr.CodeNoRefundableLot)
	if got := e.count(`SELECT count(*) FROM refund_order`); got != 0 {
		t.Fatalf("无候选批次不应生成退款单，实际 %d", got)
	}
}

// TestRefundAmountExceeded 退款金额超过已收实付（批次数据异常）时拒绝并要求人工核对。
func TestRefundAmountExceeded(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 30})
	e.grantPaid("OD-BAD", 100, 10)
	// 人为破坏 unit_cost（模拟历史脏数据）：退款金额将超过 paid_amount。
	e.exec(`UPDATE credit_lot SET unit_cost = 1.000000 WHERE user_id = $1 AND fund_source = 'paid'`, e.userID)

	_, err := e.svc.RefundQuote(e.ctx, api.RefundQuoteInput{UserID: e.userID, OrderNo: "OD-BAD"})
	appErr := requireCode(t, err, apperr.CodeRefundAmountExceeded)
	if appErr.Message == "" {
		t.Fatal("REFUND_AMOUNT_EXCEEDED 应带可读提示")
	}
}

// TestReconcileFreezesMismatchedAccount I3 两段对账：差异落表、冻结账户、写告警事件；
// 冻结后扣费类操作必须被拒绝。
func TestReconcileFreezesMismatchedAccount(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 50})
	e.grantPaid("OD-REC", 100, 10)

	// 人为制造桶余额差异（模拟漏记/重复记账）。
	e.exec(`UPDATE credit_account SET balance = balance + 10
		WHERE user_id = $1 AND bucket = 'purchased'`, e.userID)

	report, err := e.svc.Reconcile(e.ctx, 100)
	if err != nil {
		t.Fatalf("对账失败: %v", err)
	}
	if report.Checked == 0 {
		t.Fatal("对账应至少检查一个账户")
	}
	if len(report.Diffs) != 1 || report.Diffs[0].Kind != "i3_bucket" ||
		report.Diffs[0].Expected != 100 || report.Diffs[0].Actual != 110 {
		t.Fatalf("期望 1 条 i3_bucket 差异（expected=100/actual=110），实际 %+v", report.Diffs)
	}
	if len(report.SuspendedAccounts) != 1 {
		t.Fatalf("期望冻结 1 个账户，实际 %+v", report.SuspendedAccounts)
	}
	if got := e.count(`SELECT count(*) FROM reconciliation_diff WHERE kind = 'i3_bucket'`); got != 1 {
		t.Fatalf("reconciliation_diff 期望 1 条，实际 %d", got)
	}
	if got := e.count(`SELECT count(*) FROM outbox_event WHERE type = 'ledger.reconciliation_alert'`); got != 1 {
		t.Fatalf("告警事件期望 1 条，实际 %d", got)
	}

	quote := e.quote(api.ScopeEpisode, 2)
	_, err = e.svc.Unlock(e.ctx, api.UnlockInput{
		UserID: e.userID, DramaID: e.dramaID, Scope: api.ScopeEpisode, EpisodeNo: 2,
		QuoteToken: quote.QuoteToken, CountryCode: "US", IdempotencyKey: "rec-unlock",
	})
	requireCode(t, err, apperr.CodeForbidden)
	if e.available() != 110 {
		t.Fatalf("冻结账户不应发生扣费，余额 %d", e.available())
	}
}

// TestMigrationRefundAllocationShape 校验 000003 迁移形态：origin_order_id、
// 三个分摊列与 (refund_id, lot_id) 唯一键（staging 回填口径的本地替代验证）。
func TestMigrationRefundAllocationShape(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 10})
	e.grantPaid("OD-SHAPE", 20, 2)
	e.mustUnlock(api.ScopeEpisode, 1, "shape-unlock")
	quote, err := e.svc.RefundQuote(e.ctx, api.RefundQuoteInput{UserID: e.userID, OrderNo: "OD-SHAPE"})
	if err != nil {
		t.Fatalf("退款试算失败: %v", err)
	}
	if _, err := e.svc.Refund(e.ctx, api.RefundInput{
		UserID: e.userID, OrderNo: "OD-SHAPE", QuoteToken: quote.QuoteToken, IdemKey: "shape-refund",
	}); err != nil {
		t.Fatalf("退款失败: %v", err)
	}

	for _, column := range []string{"source_order_id", "channel", "fx_rate_snapshot"} {
		if got := e.count(`SELECT count(*) FROM information_schema.columns
			WHERE table_name = 'refund_allocation' AND column_name = $1`, column); got != 1 {
			t.Fatalf("refund_allocation 缺少列 %s", column)
		}
	}
	if got := e.count(`SELECT count(*) FROM information_schema.columns
		WHERE table_name = 'refund_order' AND column_name = 'origin_order_id'`); got != 1 {
		t.Fatal("refund_order 缺少 origin_order_id")
	}
	if got := e.count(`SELECT count(*) FROM information_schema.columns
		WHERE table_name = 'refund_order' AND column_name = 'order_no'`); got != 0 {
		t.Fatal("refund_order.order_no 应已重命名为 origin_order_id")
	}
	if got := e.count(`SELECT count(*) FROM pg_indexes
		WHERE tablename = 'refund_allocation' AND indexdef LIKE '%UNIQUE%'
		  AND indexdef LIKE '%refund_id%' AND indexdef LIKE '%lot_id%'`); got < 1 {
		t.Fatal("refund_allocation 缺少 (refund_id, lot_id) 唯一索引")
	}

	var sourceOrder, channel string
	var fxRate float64
	if err := e.pool.QueryRow(e.ctx, `SELECT COALESCE(source_order_id, ''), COALESCE(channel, ''),
			fx_rate_snapshot::float8 FROM refund_allocation`).
		Scan(&sourceOrder, &channel, &fxRate); err != nil {
		t.Fatalf("查询退款分摊失败: %v", err)
	}
	if sourceOrder != "OD-SHAPE" || fxRate != 1 {
		t.Fatalf("分摊应写入来源订单与汇率快照，实际 %s/%v", sourceOrder, fxRate)
	}
	if channel != "unknown" {
		t.Fatalf("无支付流水时渠道应记 unknown，实际 %s", channel)
	}

	// 重复退款同一订单不会产生第二次分摊（幂等重放）。
	before := e.count(`SELECT count(*) FROM refund_allocation`)
	if _, err := e.svc.Refund(e.ctx, api.RefundInput{
		UserID: e.userID, OrderNo: "OD-SHAPE", QuoteToken: quote.QuoteToken, IdemKey: "shape-refund",
	}); err != nil {
		t.Fatalf("重放退款失败: %v", err)
	}
	if after := e.count(`SELECT count(*) FROM refund_allocation`); after != before {
		t.Fatalf("重放退款不应新增分摊，%d → %d", before, after)
	}
}
