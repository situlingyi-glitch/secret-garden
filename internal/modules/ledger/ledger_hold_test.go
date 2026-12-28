package ledger

import (
	"testing"
	"time"

	"github.com/secret-garden/secret-garden/internal/modules/ledger/api"
)

// TestC4FreezeThenSettle 用例 C4：冻结 60、实际消耗 50，差额 10 回原批次。
func TestC4FreezeThenSettle(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 50})
	e.grantPaid("OD-C4", 100, 10)

	hold, err := e.svc.Freeze(e.ctx, api.FreezeInput{
		UserID: e.userID, CountryCode: "US", TaskNo: "T-C4", Credits: 60,
	})
	if err != nil {
		t.Fatalf("冻结失败: %v", err)
	}
	if hold.Amount != 60 || hold.Status != "open" {
		t.Fatalf("冻结单期望 60/open，实际 %+v", hold)
	}
	var frozen, remaining int64
	if err := e.pool.QueryRow(e.ctx, `SELECT frozen_amount, remaining_amount FROM credit_lot
		WHERE user_id = $1 AND fund_source = 'paid'`, e.userID).Scan(&frozen, &remaining); err != nil {
		t.Fatalf("查询批次失败: %v", err)
	}
	if frozen != 60 || remaining != 40 {
		t.Fatalf("冻结后批次期望 frozen=60/remaining=40，实际 %d/%d", frozen, remaining)
	}
	wallet, err := e.svc.Wallet(e.ctx, e.userID)
	if err != nil {
		t.Fatalf("查询钱包失败: %v", err)
	}
	if wallet.Frozen != 60 || wallet.Available != 40 {
		t.Fatalf("钱包期望 frozen=60/available=40，实际 %d/%d", wallet.Frozen, wallet.Available)
	}

	res, err := e.svc.SettleTask(e.ctx, api.SettleInput{
		UserID: e.userID, TaskNo: "T-C4", ActualCredits: 50,
	})
	if err != nil {
		t.Fatalf("结算失败: %v", err)
	}
	if res.Charged != 50 || res.Returned != 10 || res.HoldStatus != "settled" {
		t.Fatalf("结算期望扣 50 / 退 10 / settled，实际 %+v", res)
	}
	if err := e.pool.QueryRow(e.ctx, `SELECT frozen_amount, remaining_amount FROM credit_lot
		WHERE user_id = $1 AND fund_source = 'paid'`, e.userID).Scan(&frozen, &remaining); err != nil {
		t.Fatalf("查询批次失败: %v", err)
	}
	if frozen != 0 || remaining != 50 {
		t.Fatalf("结算后批次期望 frozen=0/remaining=50，实际 %d/%d", frozen, remaining)
	}
	if got := e.count(`SELECT count(*) FROM credit_entry e JOIN credit_txn t ON t.id = e.txn_id
		WHERE e.account_code = 'revenue:ai' AND t.scene = 'settle'`); got != 1 {
		t.Fatalf("revenue:ai 分录期望 1 条，实际 %d", got)
	}
	assertInvariants(t, e.pool)
}

// TestC5FreezeThenRelease 用例 C5：冻结 80 后失败，全额按原批次退回且无 consume。
func TestC5FreezeThenRelease(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 50})
	e.grantGift(50, e.clock.Now().Add(30*24*time.Hour), "gift-c5")
	e.grantPaid("OD-C5", 50, 5)

	if _, err := e.svc.Freeze(e.ctx, api.FreezeInput{
		UserID: e.userID, CountryCode: "US", TaskNo: "T-C5", Credits: 80,
	}); err != nil {
		t.Fatalf("冻结失败: %v", err)
	}
	res, err := e.svc.ReleaseTask(e.ctx, api.ReleaseInput{UserID: e.userID, TaskNo: "T-C5"})
	if err != nil {
		t.Fatalf("解冻失败: %v", err)
	}
	if res.Charged != 0 || res.Returned != 80 || res.HoldStatus != "released" {
		t.Fatalf("解冻期望扣 0 / 退 80 / released，实际 %+v", res)
	}
	if got := e.count(`SELECT count(*) FROM credit_lot_usage WHERE kind = 'consume'`); got != 0 {
		t.Fatalf("失败任务不应有 consume 记录，实际 %d", got)
	}
	var giftRemaining, paidRemaining int64
	if err := e.pool.QueryRow(e.ctx, `SELECT remaining_amount FROM credit_lot
		WHERE user_id = $1 AND bucket = 'gift'`, e.userID).Scan(&giftRemaining); err != nil {
		t.Fatalf("查询赠送批次失败: %v", err)
	}
	if err := e.pool.QueryRow(e.ctx, `SELECT remaining_amount FROM credit_lot
		WHERE user_id = $1 AND bucket = 'purchased'`, e.userID).Scan(&paidRemaining); err != nil {
		t.Fatalf("查询充值批次失败: %v", err)
	}
	if giftRemaining != 50 || paidRemaining != 50 {
		t.Fatalf("解冻后批次剩余期望 50/50，实际 %d/%d", giftRemaining, paidRemaining)
	}
	assertInvariants(t, e.pool)
}

// TestC6CancelWithPartialSettle 用例 C6：生成中取消，扣 30 退 50 并留"将扣/退"快照。
func TestC6CancelWithPartialSettle(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 50})
	e.grantGift(50, e.clock.Now().Add(30*24*time.Hour), "gift-c6")
	e.grantPaid("OD-C6", 50, 5)

	if _, err := e.svc.Freeze(e.ctx, api.FreezeInput{
		UserID: e.userID, CountryCode: "US", TaskNo: "T-C6", Credits: 80,
	}); err != nil {
		t.Fatalf("冻结失败: %v", err)
	}
	preview, err := e.svc.PreviewCancel(e.ctx, api.CancelPreviewInput{
		UserID: e.userID, TaskNo: "T-C6", ChargeCredits: 30,
	})
	if err != nil {
		t.Fatalf("取消预览失败: %v", err)
	}
	if preview.WillCharge != 30 || preview.WillRefund != 50 {
		t.Fatalf("取消预览期望扣 30 / 退 50，实际 %+v", preview)
	}

	res, err := e.svc.CancelTask(e.ctx, api.CancelTaskInput{
		UserID: e.userID, TaskNo: "T-C6", ConfirmToken: preview.ConfirmToken,
	})
	if err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	if res.Charged != 30 || res.Returned != 50 || res.HoldStatus != "settled" {
		t.Fatalf("取消结算期望扣 30 / 退 50，实际 %+v", res)
	}
	var quotedCharge, quotedRefund int64
	if err := e.pool.QueryRow(e.ctx, `SELECT COALESCE(quoted_charge, -1), COALESCE(quoted_refund, -1)
		FROM credit_hold WHERE user_id = $1 AND task_no = 'T-C6'`, e.userID).
		Scan(&quotedCharge, &quotedRefund); err != nil {
		t.Fatalf("查询冻结单失败: %v", err)
	}
	if quotedCharge != 30 || quotedRefund != 50 {
		t.Fatalf("冻结单应保留将扣/退快照 30/50，实际 %d/%d", quotedCharge, quotedRefund)
	}
	if got := e.count(`SELECT COALESCE(SUM(amount), 0) FROM credit_lot_usage WHERE kind = 'consume'`); got != 30 {
		t.Fatalf("consume 合计期望 30，实际 %d", got)
	}
	assertInvariants(t, e.pool)
}
