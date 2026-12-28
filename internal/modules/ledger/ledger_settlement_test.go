package ledger

import (
	"testing"
	"time"

	"github.com/secret-garden/secret-garden/internal/modules/ledger/api"
)

// TestC10GiftNotShareable 用例 C10：结算单按 fund_source 拆行，赠送不分成。
func TestC10GiftNotShareable(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 100, totalEpisodes: 10, shareRatio: 0.5})
	e.grantPaid("OD-C10", 60, 6) // unit_cost 0.10
	e.grantGift(40, e.clock.Now().Add(30*24*time.Hour), "gift-c10")
	e.mustUnlock(api.ScopeEpisode, 1, "c10")

	stmt, err := e.svc.GenerateStatement(e.ctx, api.StatementInput{
		ContractID: e.contractID, CountryCode: "US", PeriodStart: e.clock.Now(),
	})
	if err != nil {
		t.Fatalf("生成结算单失败: %v", err)
	}
	if len(stmt.Lines) != 2 {
		t.Fatalf("结算明细期望 2 行（paid/gift），实际 %+v", stmt.Lines)
	}

	lines := map[string]api.StatementLine{}
	for _, line := range stmt.Lines {
		lines[line.FundSource] = line
	}
	paid, ok := lines["paid"]
	if !ok {
		t.Fatalf("缺少 paid 行: %+v", stmt.Lines)
	}
	if paid.Credits != 60 || paid.ShareableCredits != 60 || paid.SettlementBaseUSD != 6.00 || paid.AmountUSD != 3.00 {
		t.Fatalf("paid 行期望 60/60/$6.00/$3.00，实际 %+v", paid)
	}
	gift, ok := lines["gift"]
	if !ok {
		t.Fatalf("缺少 gift 行: %+v", stmt.Lines)
	}
	if gift.Credits != 40 || gift.ShareableCredits != 0 || gift.SettlementBaseUSD != 0 || gift.AmountUSD != 0 {
		t.Fatalf("gift 行期望 40/0/$0/$0，实际 %+v", gift)
	}
	if paid.Credits+gift.Credits != 100 {
		t.Fatalf("两行 credits 合计期望 100，实际 %d", paid.Credits+gift.Credits)
	}
	if stmt.CurrentAmountUSD != 3.00 || stmt.CarryAdjustmentUSD != 0 || stmt.PayableUSD != 3.00 {
		t.Fatalf("结算单期望 current=3.00/carry=0/payable=3.00，实际 %+v", stmt)
	}
	assertInvariants(t, e.pool)
}

// TestC12RefundAdjustmentInNextMonth 用例 C12（架构 v1.11）：
// 10 月结算已出 → 11 月退款 → 冲减并入 12 月结算（退款月 + 1）。
// 显式断言：11 月结算单不含该 carry，历史 10 月单不变，settlement_line 金额恒 ≥0。
func TestC12RefundAdjustmentInNextMonth(t *testing.T) {
	e := newEnv(t, envOpts{episodeCredits: 40, totalEpisodes: 10, shareRatio: 0.5})
	e.clock.Set(time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC))
	e.grantPaid("OD-C12", 100, 10) // unit_cost 0.10
	e.mustUnlock(api.ScopeEpisode, 5, "c12")

	// 10 月结算：consumed 40 × 0.1 = $4.00 分账基数 × 0.5 = $2.00
	oct, err := e.svc.GenerateStatement(e.ctx, api.StatementInput{
		ContractID: e.contractID, CountryCode: "US",
		PeriodStart: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("生成 10 月结算单失败: %v", err)
	}
	if oct.CurrentAmountUSD != 2.00 || oct.CarryAdjustmentUSD != 0 || oct.PayableUSD != 2.00 {
		t.Fatalf("10 月结算期望 2.00/0/2.00，实际 %+v", oct)
	}

	e.clock.Set(time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC))
	quote, err := e.svc.RefundQuote(e.ctx, api.RefundQuoteInput{UserID: e.userID, OrderNo: "OD-C12"})
	if err != nil {
		t.Fatalf("退款试算失败: %v", err)
	}
	if quote.RefundableCredits != 60 {
		t.Fatalf("可退期望剩余 60，实际 %d", quote.RefundableCredits)
	}
	if _, err := e.svc.Refund(e.ctx, api.RefundInput{
		UserID: e.userID, OrderNo: "OD-C12", QuoteToken: quote.QuoteToken, IdemKey: "c12-refund",
	}); err != nil {
		t.Fatalf("退款失败: %v", err)
	}

	nov, err := e.svc.GenerateStatement(e.ctx, api.StatementInput{
		ContractID: e.contractID, CountryCode: "US",
		PeriodStart: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("生成 11 月结算单失败: %v", err)
	}
	if nov.CurrentAmountUSD != 0 || nov.CarryAdjustmentUSD != 0 || nov.PayableUSD != 0 {
		t.Fatalf("11 月结算期望 0/0/0（冲减按公式并入 12 月），实际 %+v", nov)
	}
	if got := e.count(`SELECT count(*) FROM settlement_adjustment WHERE settle_period = '2026-11-01'`); got != 0 {
		t.Fatalf("11 月不应有冲减行，实际 %d 条", got)
	}

	dec, err := e.svc.GenerateStatement(e.ctx, api.StatementInput{
		ContractID: e.contractID, CountryCode: "US",
		PeriodStart: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("生成 12 月结算单失败: %v", err)
	}
	if dec.CurrentAmountUSD != 0 || dec.CarryAdjustmentUSD != -2.00 || dec.PayableUSD != -2.00 {
		t.Fatalf("12 月结算期望 current=0/carry=-2.00/payable=-2.00，实际 %+v", dec)
	}

	var adjustment float64
	if err := e.pool.QueryRow(e.ctx, `SELECT amount_usd::float8 FROM settlement_adjustment`).Scan(&adjustment); err != nil {
		t.Fatalf("查询退款冲减失败: %v", err)
	}
	if adjustment != -2.00 {
		t.Fatalf("退款冲减期望 -2.00，实际 %v", adjustment)
	}
	if got := e.count(`SELECT count(*) FROM settlement_line WHERE amount_usd < 0`); got != 0 {
		t.Fatalf("settlement_line.amount_usd 必须 ≥0，违例 %d 条", got)
	}

	// 历史结算单不可变。
	var octCurrent float64
	if err := e.pool.QueryRow(e.ctx, `SELECT current_amount_usd::float8 FROM settlement_statement
		WHERE period_start = '2026-10-01'`).Scan(&octCurrent); err != nil {
		t.Fatalf("查询 10 月结算单失败: %v", err)
	}
	if octCurrent != 2.00 {
		t.Fatalf("10 月结算单不应被退款修改，实际 current=%v", octCurrent)
	}
	assertInvariants(t, e.pool)
}
