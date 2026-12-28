package ledger

import (
	"sync"
	"testing"
	"time"

	"github.com/secret-garden/secret-garden/internal/modules/ledger/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// TestC2MixedBucketConsumeOrder 用例 C2（架构 v1.11）：赠送 50 + 充值 100，解锁 60 →
// 先扣赠送 50 再扣充值 10；断言 gift=0、purchased=90、合计 90。
func TestC2MixedBucketConsumeOrder(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 60})
	e.grantGift(50, e.clock.Now().Add(30*24*time.Hour), "gift-register")
	e.grantPaid("OD-C2", 100, 10)

	res := e.mustUnlock(api.ScopeEpisode, 11, "c2-unlock")
	if len(res.Unlocked) != 1 || res.Unlocked[0] != 11 {
		t.Fatalf("解锁集期望 [11]，实际 %v", res.Unlocked)
	}
	if res.Balance != 90 {
		t.Fatalf("解锁后余额期望 90（150 − 60），实际 %d", res.Balance)
	}
	if len(res.ConsumedLots) != 2 {
		t.Fatalf("批次拆分期望 2 条，实际 %+v", res.ConsumedLots)
	}
	if res.ConsumedLots[0].FundSource != "gift" || res.ConsumedLots[0].Amount != 50 {
		t.Fatalf("第一条分录应扣赠送 50，实际 %+v", res.ConsumedLots[0])
	}
	if res.ConsumedLots[1].FundSource != "paid" || res.ConsumedLots[1].Amount != 10 {
		t.Fatalf("第二条分录应扣充值 10，实际 %+v", res.ConsumedLots[1])
	}
	if res.SettlementBase != 1.00 {
		t.Fatalf("分账基数期望 1.00（10 × 0.1），实际 %v", res.SettlementBase)
	}

	if got := e.count(`SELECT count(*) FROM credit_entry e JOIN credit_txn t ON t.id = e.txn_id
		WHERE t.txn_no = $1 AND e.direction = 'credit'`, res.TxnNo); got != 1 {
		t.Fatalf("解锁凭证应有 1 条收入分录，实际 %d", got)
	}
	if got := e.count(`SELECT count(*) FROM credit_entry e JOIN credit_txn t ON t.id = e.txn_id
		WHERE t.txn_no = $1 AND e.account_code LIKE 'user:%' AND e.lot_id IS NOT NULL`, res.TxnNo); got != 2 {
		t.Fatalf("用户侧分录应各带 lot_id，实际 %d 条", got)
	}

	var giftRemaining, paidRemaining int64
	var giftStatus, paidStatus string
	if err := e.pool.QueryRow(e.ctx, `SELECT remaining_amount, status FROM credit_lot
		WHERE user_id = $1 AND bucket = 'gift'`, e.userID).Scan(&giftRemaining, &giftStatus); err != nil {
		t.Fatalf("查询赠送批次失败: %v", err)
	}
	if err := e.pool.QueryRow(e.ctx, `SELECT remaining_amount, status FROM credit_lot
		WHERE user_id = $1 AND bucket = 'purchased'`, e.userID).Scan(&paidRemaining, &paidStatus); err != nil {
		t.Fatalf("查询充值批次失败: %v", err)
	}
	if giftRemaining != 0 || giftStatus != "depleted" {
		t.Fatalf("赠送批次期望 0/depleted，实际 %d/%s", giftRemaining, giftStatus)
	}
	if paidRemaining != 90 || paidStatus != "active" {
		t.Fatalf("充值批次期望 90/active，实际 %d/%s", paidRemaining, paidStatus)
	}

	var giftBalance, purchasedBalance int64
	if err := e.pool.QueryRow(e.ctx, `SELECT balance FROM credit_account
		WHERE user_id = $1 AND bucket = 'gift'`, e.userID).Scan(&giftBalance); err != nil {
		t.Fatalf("查询赠送桶余额失败: %v", err)
	}
	if err := e.pool.QueryRow(e.ctx, `SELECT balance FROM credit_account
		WHERE user_id = $1 AND bucket = 'purchased'`, e.userID).Scan(&purchasedBalance); err != nil {
		t.Fatalf("查询充值桶余额失败: %v", err)
	}
	if giftBalance != 0 || purchasedBalance != 90 {
		t.Fatalf("桶余额期望 gift=0 / purchased=90，实际 %d/%d", giftBalance, purchasedBalance)
	}
	if giftBalance+purchasedBalance != 90 {
		t.Fatalf("可用合计期望 90，实际 %d", giftBalance+purchasedBalance)
	}

	assertInvariants(t, e.pool)
}

// TestC7ConcurrentUnlockSameEpisode 用例 C7：同集并发两个请求，只扣一次费。
func TestC7ConcurrentUnlockSameEpisode(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 50})
	e.grantPaid("OD-C7", 100, 10)
	quote := e.quote(api.ScopeEpisode, 5)

	type outcome struct {
		res *api.UnlockResult
		err error
	}
	results := make([]outcome, 2)
	var wg sync.WaitGroup
	start := make(chan struct{})
	keys := []string{"c7-a", "c7-b"}
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			results[idx].res, results[idx].err = e.svc.Unlock(e.ctx, api.UnlockInput{
				UserID:         e.userID,
				DramaID:        e.dramaID,
				Scope:          api.ScopeEpisode,
				EpisodeNo:      5,
				QuoteToken:     quote.QuoteToken,
				CountryCode:    "US",
				IdempotencyKey: keys[idx],
			})
		}(i)
	}
	close(start)
	wg.Wait()

	var winner *api.UnlockResult
	var loserErr error
	for _, r := range results {
		if r.err == nil {
			winner = r.res
		} else {
			loserErr = r.err
		}
	}
	if winner == nil {
		t.Fatalf("并发解锁应恰好一个成功，实际全部失败: %+v", results)
	}
	appErr := requireCode(t, loserErr, apperr.CodeAlreadyUnlocked)
	data, ok := appErr.Data.(map[string]any)
	if !ok {
		t.Fatalf("ALREADY_UNLOCKED 应带首次 txn_no，实际 %#v", appErr.Data)
	}
	if txn, _ := data["txn_no"].(string); txn != winner.TxnNo {
		t.Fatalf("失败方应返回首次 txn_no=%s，实际 %v", winner.TxnNo, data["txn_no"])
	}

	if got := e.available(); got != 50 {
		t.Fatalf("并发后余额期望 50（只扣一次），实际 %d", got)
	}
	if got := e.count(`SELECT count(*) FROM unlock_entitlement WHERE user_id = $1`, e.userID); got != 1 {
		t.Fatalf("权益行期望 1 条，实际 %d", got)
	}
	if got := e.count(`SELECT count(*) FROM credit_txn WHERE scene = 'unlock_episode'`); got != 1 {
		t.Fatalf("解锁凭证期望 1 条，实际 %d", got)
	}
	assertInvariants(t, e.pool)
}

// TestUnlockInsufficientCredit 余额不足时整体不落账，返回缺口。
func TestUnlockInsufficientCredit(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 50})
	e.grantPaid("OD-SHORT", 30, 3)
	quote := e.quote(api.ScopeEpisode, 5)
	if quote.Credits != 50 || quote.Balance != 30 || quote.Shortage != 20 {
		t.Fatalf("试算期望 50/30/20，实际 %d/%d/%d", quote.Credits, quote.Balance, quote.Shortage)
	}

	_, err := e.svc.Unlock(e.ctx, api.UnlockInput{
		UserID:         e.userID,
		DramaID:        e.dramaID,
		Scope:          api.ScopeEpisode,
		EpisodeNo:      5,
		QuoteToken:     quote.QuoteToken,
		CountryCode:    "US",
		IdempotencyKey: "short-1",
	})
	appErr := requireCode(t, err, apperr.CodeInsufficientCredit)
	data, _ := appErr.Data.(map[string]any)
	if data["shortage"] != int64(20) {
		t.Fatalf("缺口期望 20，实际 %v", data["shortage"])
	}

	if got := e.count(`SELECT count(*) FROM credit_txn`); got != 1 {
		t.Fatalf("失败请求不应产生凭证（仅充值凭证 1 条），实际 %d", got)
	}
	if got := e.count(`SELECT count(*) FROM unlock_entitlement`); got != 0 {
		t.Fatalf("失败请求不应产生权益，实际 %d", got)
	}
	if got := e.available(); got != 30 {
		t.Fatalf("失败请求不应扣费，余额 %d", got)
	}
}

// TestUnlockRejectsTamperedQuote 试算令牌被篡改必须拒绝（价格保护）。
func TestUnlockRejectsTamperedQuote(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 50})
	e.grantPaid("OD-TAMPER", 100, 10)
	quote := e.quote(api.ScopeEpisode, 5)
	tampered := quote.QuoteToken[:len(quote.QuoteToken)-2] + "xy"

	_, err := e.svc.Unlock(e.ctx, api.UnlockInput{
		UserID:         e.userID,
		DramaID:        e.dramaID,
		Scope:          api.ScopeEpisode,
		EpisodeNo:      5,
		QuoteToken:     tampered,
		CountryCode:    "US",
		IdempotencyKey: "tamper-1",
	})
	requireCode(t, err, apperr.CodePriceChanged)
	if got := e.available(); got != 100 {
		t.Fatalf("篡改令牌不应扣费，余额 %d", got)
	}
}
