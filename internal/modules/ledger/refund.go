package ledger

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/secret-garden/secret-garden/internal/modules/ledger/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
	"github.com/secret-garden/secret-garden/internal/platform/id"
)

// fxRateSnapshot 退款汇率快照；MVP 全 USD 交易固定 1，跨币种待 fx_rate_snapshot 表接入。
const fxRateSnapshot = 1.0

// refundableLot 是可退款批次视图（只含 paid、未过期、有剩余）。
type refundableLot struct {
	ID            int64
	LotNo         string
	Remaining     int64
	UnitCost      float64
	PaidAmount    float64
	Currency      string
	SourceOrderNo string
	Channel       string
}

// loadRefundableLots 读取可退批次（ADR-016 / v1.11）：
// fund_source=paid、active、有剩余、未过期；排序 created_at, id。
// 注意：触发退款的 order_no 只作 origin_order_id 记录，不参与候选过滤（C9 跨订单）。
func (s *service) loadRefundableLots(ctx context.Context, q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, userID string, now time.Time, forUpdate bool) ([]refundableLot, error) {
	query := `SELECT l.id, l.lot_no, l.remaining_amount, l.unit_cost::float8,
			l.paid_amount::float8, l.currency, COALESCE(l.source_ref, ''),
			COALESCE((
				SELECT pt.channel FROM payment_transaction pt
				WHERE pt.order_no = l.source_ref
				ORDER BY pt.created_at DESC
				LIMIT 1
			), 'unknown')
		FROM credit_lot l
		WHERE l.user_id = $1 AND l.fund_source = 'paid' AND l.status = 'active'
		  AND l.remaining_amount > 0 AND (l.expires_at IS NULL OR l.expires_at > $2)
		ORDER BY l.created_at, l.id`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	rows, err := q.Query(ctx, query, userID, now)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer rows.Close()

	lots := make([]refundableLot, 0, 4)
	for rows.Next() {
		var lot refundableLot
		if err := rows.Scan(&lot.ID, &lot.LotNo, &lot.Remaining, &lot.UnitCost,
			&lot.PaidAmount, &lot.Currency, &lot.SourceOrderNo, &lot.Channel); err != nil {
			return nil, apperr.Internal(err)
		}
		lots = append(lots, lot)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal(err)
	}
	return lots, nil
}

// RefundQuote 退款试算：按批次折算实付，可横跨该用户多笔充值批次（C9）。
func (s *service) RefundQuote(ctx context.Context, in api.RefundQuoteInput) (*api.RefundQuote, error) {
	if in.UserID == "" || in.OrderNo == "" {
		return nil, apperr.Invalid("退款试算需要 user_id 与 order_no")
	}
	now := s.now().UTC()
	lots, err := s.loadRefundableLots(ctx, s.pool, in.UserID, now, false)
	if err != nil {
		return nil, err
	}
	if len(lots) == 0 {
		return nil, apperr.New(apperr.CodeNoRefundableLot, "没有可退的未消耗充值积分")
	}

	quote := &api.RefundQuote{OrderNo: in.OrderNo, Currency: "USD"}
	var totalPaid float64
	for _, lot := range lots {
		amount := round2(float64(lot.Remaining) * lot.UnitCost)
		quote.Breakdown = append(quote.Breakdown, api.RefundLine{
			LotNo: lot.LotNo, FundSource: "paid", SourceOrderNo: lot.SourceOrderNo,
			Channel: lot.Channel, Credits: lot.Remaining,
			UnitCost: lot.UnitCost, Amount: amount,
		})
		quote.RefundableCredits += lot.Remaining
		quote.RefundableAmount = round2(quote.RefundableAmount + amount)
		quote.Currency = lot.Currency
		totalPaid += lot.PaidAmount
	}
	// 退款总额不得超过该批次的已收实付（I2：退款总额 ≤ Σ已收实付）。
	if quote.RefundableAmount > round2(totalPaid)+0.01 {
		return nil, apperr.New(apperr.CodeRefundAmountExceeded, "退款金额超过已收实付，请人工核对")
	}
	if err := s.pool.QueryRow(ctx, `SELECT COALESCE(SUM(remaining_amount), 0) FROM credit_lot
			WHERE user_id = $1 AND bucket = 'gift' AND status = 'active'
			  AND remaining_amount > 0 AND (expires_at IS NULL OR expires_at > $2)`,
		in.UserID, now).Scan(&quote.GiftCredits); err != nil {
		return nil, apperr.Internal(err)
	}

	expiresAt := now.Add(s.quoteTTL)
	token, err := s.signQuote(quotePayload{
		Kind:      "refund",
		UserID:    in.UserID,
		OrderNo:   in.OrderNo,
		Credits:   quote.RefundableCredits,
		Amount:    fmt.Sprintf("%.2f", quote.RefundableAmount),
		ExpiresAt: expiresAt.Unix(),
		Nonce:     id.NewNonce(),
	})
	if err != nil {
		return nil, err
	}
	quote.QuoteToken = token
	quote.ExpiresAt = expiresAt
	return quote, nil
}

// Refund 执行退款：只退未消耗充值，写 refund 凭证 + usage(revoke) + 退款分摊，
// 并登记 settlement_adjustment（负数，并入下一期，不改历史结算单）。
func (s *service) Refund(ctx context.Context, in api.RefundInput) (*api.RefundResult, error) {
	if in.UserID == "" || in.OrderNo == "" {
		return nil, apperr.Invalid("退款需要 user_id 与 order_no")
	}
	if in.IdemKey == "" {
		return nil, apperr.Invalid("退款必须带 Idempotency-Key")
	}
	now := s.now().UTC()

	if snap, err := s.findIdem(ctx, s.pool, in.UserID, in.IdemKey, now); err != nil {
		return nil, err
	} else if snap != nil {
		return refundResultFromSnapshot(snap), nil
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	accounts, err := s.lockAccounts(ctx, tx, in.UserID)
	if err != nil {
		return nil, err
	}
	if err := ensureNotSuspended(accounts); err != nil {
		return nil, err
	}
	if snap, err := s.findIdem(ctx, tx, in.UserID, in.IdemKey, now); err != nil {
		return nil, err
	} else if snap != nil {
		if err := tx.Rollback(ctx); err != nil {
			return nil, apperr.Internal(err)
		}
		return refundResultFromSnapshot(snap), nil
	}

	payload, quoteErr := s.verifyQuote(in.QuoteToken, now)
	if quoteErr != nil || payload.Kind != "refund" || payload.UserID != in.UserID || payload.OrderNo != in.OrderNo {
		return nil, apperr.New(apperr.CodeRefundQuoteExpired, "退款试算已过期，请重新试算")
	}

	lots, err := s.loadRefundableLots(ctx, tx, in.UserID, now, true)
	if err != nil {
		return nil, err
	}
	var credits int64
	var amount, totalPaid float64
	currency := "USD"
	for _, lot := range lots {
		credits += lot.Remaining
		amount = round2(amount + round2(float64(lot.Remaining)*lot.UnitCost))
		currency = lot.Currency
		totalPaid += lot.PaidAmount
	}
	if len(lots) == 0 || credits == 0 {
		return nil, apperr.New(apperr.CodeNoRefundableLot, "没有可退的未消耗充值积分")
	}
	if amount > round2(totalPaid)+0.01 {
		return nil, apperr.New(apperr.CodeRefundAmountExceeded, "退款金额超过已收实付，请人工核对")
	}
	if credits != payload.Credits || fmt.Sprintf("%.2f", amount) != payload.Amount {
		return nil, apperr.New(apperr.CodeRefundQuoteExpired, "退款试算金额已变化，请重新试算")
	}

	// 用户退款国家取账户归属国家，与批次一致。
	var countryCode string
	if err := tx.QueryRow(ctx, `SELECT country_code FROM users WHERE id = $1`, in.UserID).Scan(&countryCode); err != nil {
		return nil, apperr.Internal(err)
	}

	txnNo := id.NewTxnNo(now)
	txnID, err := insertTxn(ctx, tx, txnSpec{
		TxnNo:       txnNo,
		UserID:      in.UserID,
		CountryCode: countryCode,
		Scene:       "refund",
		FundSource:  "paid",
		Amount:      credits,
		BizRef:      in.OrderNo,
		IdemKey:     "refund:" + in.OrderNo,
		CreatedAt:   now,
	})
	if errors.Is(err, errIdemConflict) {
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			return nil, apperr.Internal(rbErr)
		}
		return s.lookupRefund(ctx, in.UserID, in.OrderNo)
	}
	if err != nil {
		return nil, err
	}

	acc := accounts["purchased"]
	refundID := id.NewUUID()
	refundNo := id.NewRefundNo(now)
	if _, err := tx.Exec(ctx, `INSERT INTO refund_order
			(id, refund_no, origin_order_id, user_id, country_code, credits, amount, currency, credit_txn_id, status, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'completed', $10)`,
		refundID, refundNo, in.OrderNo, in.UserID, countryCode, credits, round2(amount), currency, txnID, now); err != nil {
		return nil, apperr.Internal(err)
	}

	entries := make([]entrySpec, 0, len(lots)+1)
	running := acc.Balance
	for _, lot := range lots {
		running -= lot.Remaining
		balanceAfter := running
		lotID := lot.ID
		entries = append(entries, entrySpec{
			AccountCode:  userAccountCode(in.UserID, "purchased"),
			AccountID:    &acc.ID,
			Direction:    "debit",
			Amount:       lot.Remaining,
			LotID:        &lotID,
			BalanceAfter: &balanceAfter,
		})
		lotAmount := round2(float64(lot.Remaining) * lot.UnitCost)
		if _, err := tx.Exec(ctx, `INSERT INTO refund_allocation
				(refund_id, lot_id, source_order_id, channel, fx_rate_snapshot, credits, unit_cost, amount)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			refundID, lot.ID, lot.SourceOrderNo, lot.Channel, fxRateSnapshot,
			lot.Remaining, lot.UnitCost, lotAmount); err != nil {
			return nil, apperr.Internal(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE credit_lot
				SET remaining_amount = 0, status = 'revoked', version = version + 1, updated_at = now()
				WHERE id = $1`, lot.ID); err != nil {
			return nil, apperr.Internal(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO credit_lot_usage (lot_id, txn_id, kind, amount)
				VALUES ($1, $2, 'revoke', $3)
				ON CONFLICT (lot_id, txn_id, kind) DO NOTHING`, lot.ID, txnID, lot.Remaining); err != nil {
			return nil, apperr.Internal(err)
		}
	}
	if _, err := s.applyDelta(ctx, tx, acc, -credits); err != nil {
		return nil, err
	}
	entries = append(entries, entrySpec{
		AccountCode: "clearing:payment",
		Direction:   "credit",
		Amount:      credits,
	})
	if err := insertEntries(ctx, tx, txnID, entries); err != nil {
		return nil, err
	}

	// 退款冲减：按解锁时 settlement_base 与 share_ratio 快照登记负数，并入下一期（§8.7）。
	settlePeriod := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).
		AddDate(0, 1, 0).Format("2006-01-02")
	for _, lot := range lots {
		if _, err := tx.Exec(ctx, `INSERT INTO settlement_adjustment
				(refund_id, txn_id, contract_id, country_code, settlement_base_usd,
				 share_ratio_snapshot, amount_usd, settle_period, status, created_at)
				SELECT $1, t.id, t.contract_id, t.country_code, SUM(e.settlement_base),
				       COALESCE(t.share_ratio_snapshot, 0),
				       -SUM(e.settlement_base) * COALESCE(t.share_ratio_snapshot, 0),
				       $2::date, 'pending', $3
				FROM credit_entry e
				JOIN credit_txn t ON t.id = e.txn_id
				WHERE e.lot_id = $4 AND e.direction = 'debit' AND e.settlement_base > 0
				  AND t.contract_id IS NOT NULL
				  AND t.scene IN ('unlock_episode', 'unlock_series', 'series_extension')
				GROUP BY t.id, t.contract_id, t.country_code, t.share_ratio_snapshot
				ON CONFLICT (refund_id, txn_id) DO NOTHING`,
			refundID, settlePeriod, now, lot.ID); err != nil {
			return nil, apperr.Internal(err)
		}
	}

	if err := insertOutbox(ctx, tx, "refund.completed", "refund", refundID, map[string]any{
		"refund_no":       refundNo,
		"origin_order_id": in.OrderNo,
		"txn_no":          txnNo,
		"credits":         credits,
		"amount":          round2(amount),
		"currency":        currency,
		"user_id":         in.UserID,
		"country":         countryCode,
	}, now); err != nil {
		return nil, err
	}

	channelRefunds := aggregateChannelRefunds(lots)
	snap := idemSnapshot{
		Operation:    "refund",
		TxnNo:        txnNo,
		Credits:      credits,
		RefundNo:     refundNo,
		RefundAmount: round2(amount),
		Currency:     currency,
		Refunds:      toSnapshotRefunds(channelRefunds),
	}
	if err := s.saveIdem(ctx, tx, in.UserID, in.IdemKey, "refund",
		requestHash(in.OrderNo), snap, now); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperr.Internal(err)
	}
	return &api.RefundResult{
		RefundNo: refundNo,
		TxnNo:    txnNo,
		Credits:  credits,
		Amount:   round2(amount),
		Currency: currency,
		Refunds:  channelRefunds,
	}, nil
}

// aggregateChannelRefunds 按支付渠道汇总退款金额（原路原币）。
func aggregateChannelRefunds(lots []refundableLot) []api.ChannelRefund {
	order := make([]string, 0, 2)
	agg := map[string]*api.ChannelRefund{}
	for _, lot := range lots {
		amount := round2(float64(lot.Remaining) * lot.UnitCost)
		item, ok := agg[lot.Channel]
		if !ok {
			item = &api.ChannelRefund{Channel: lot.Channel, Currency: lot.Currency}
			agg[lot.Channel] = item
			order = append(order, lot.Channel)
		}
		item.Credits += lot.Remaining
		item.Amount = round2(item.Amount + amount)
	}
	out := make([]api.ChannelRefund, 0, len(order))
	for _, channel := range order {
		out = append(out, *agg[channel])
	}
	return out
}

// lookupRefund 在退款凭证撞幂等键时返回首次结果（含按渠道拆分）。
func (s *service) lookupRefund(ctx context.Context, userID, orderNo string) (*api.RefundResult, error) {
	var (
		res      api.RefundResult
		refundID string
	)
	err := s.pool.QueryRow(ctx, `SELECT r.id::text, r.refund_no, COALESCE(t.txn_no, ''),
			r.credits, r.amount::float8, r.currency
		FROM refund_order r
		LEFT JOIN credit_txn t ON t.id = r.credit_txn_id
		WHERE r.user_id = $1 AND r.origin_order_id = $2
		ORDER BY r.created_at DESC LIMIT 1`, userID, orderNo).
		Scan(&refundID, &res.RefundNo, &res.TxnNo, &res.Credits, &res.Amount, &res.Currency)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.New(apperr.CodeConcurrent, "退款并发冲突，请重试")
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}

	rows, err := s.pool.Query(ctx, `SELECT channel, SUM(credits), SUM(amount)::float8
		FROM refund_allocation WHERE refund_id = $1
		GROUP BY channel ORDER BY channel`, refundID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer rows.Close()
	for rows.Next() {
		item := api.ChannelRefund{Currency: res.Currency}
		if err := rows.Scan(&item.Channel, &item.Credits, &item.Amount); err != nil {
			return nil, apperr.Internal(err)
		}
		res.Refunds = append(res.Refunds, item)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal(err)
	}
	return &res, nil
}

func refundResultFromSnapshot(snap *idemSnapshot) *api.RefundResult {
	return &api.RefundResult{
		RefundNo: snap.RefundNo,
		TxnNo:    snap.TxnNo,
		Credits:  snap.Credits,
		Amount:   snap.RefundAmount,
		Currency: snap.Currency,
		Refunds:  fromSnapshotRefunds(snap.Refunds),
	}
}

func toSnapshotRefunds(items []api.ChannelRefund) []apiChannelRefund {
	out := make([]apiChannelRefund, 0, len(items))
	for _, item := range items {
		out = append(out, apiChannelRefund{
			Channel: item.Channel, Credits: item.Credits,
			Amount: item.Amount, Currency: item.Currency,
		})
	}
	return out
}

func fromSnapshotRefunds(items []apiChannelRefund) []api.ChannelRefund {
	out := make([]api.ChannelRefund, 0, len(items))
	for _, item := range items {
		out = append(out, api.ChannelRefund{
			Channel: item.Channel, Credits: item.Credits,
			Amount: item.Amount, Currency: item.Currency,
		})
	}
	return out
}
