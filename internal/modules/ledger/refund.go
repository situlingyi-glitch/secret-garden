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

// refundableLot 是可退款批次视图（只含 paid、未过期、有剩余）。
type refundableLot struct {
	ID        int64
	LotNo     string
	Remaining int64
	UnitCost  float64
	Currency  string
}

// loadRefundableLots 读取可退批次；退款只认 fund_source=paid 且未消耗部分（ADR-016）。
func (s *service) loadRefundableLots(ctx context.Context, q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, userID string, now time.Time, forUpdate bool) ([]refundableLot, error) {
	query := `SELECT id, lot_no, remaining_amount, unit_cost::float8, currency
		FROM credit_lot
		WHERE user_id = $1 AND fund_source = 'paid' AND status = 'active'
		  AND remaining_amount > 0 AND (expires_at IS NULL OR expires_at > $2)
		ORDER BY created_at, id`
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
		if err := rows.Scan(&lot.ID, &lot.LotNo, &lot.Remaining, &lot.UnitCost, &lot.Currency); err != nil {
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

	quote := &api.RefundQuote{OrderNo: in.OrderNo, Currency: "USD"}
	for _, lot := range lots {
		amount := round2(float64(lot.Remaining) * lot.UnitCost)
		quote.Breakdown = append(quote.Breakdown, api.RefundLine{
			LotNo: lot.LotNo, FundSource: "paid", Credits: lot.Remaining,
			UnitCost: lot.UnitCost, Amount: amount,
		})
		quote.RefundableCredits += lot.Remaining
		quote.RefundableAmount = round2(quote.RefundableAmount + amount)
		quote.Currency = lot.Currency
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
	var amount float64
	currency := "USD"
	for _, lot := range lots {
		credits += lot.Remaining
		amount = round2(amount + round2(float64(lot.Remaining)*lot.UnitCost))
		currency = lot.Currency
	}
	if credits == 0 {
		return nil, apperr.Invalid("没有可退的未消耗充值积分")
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
			(id, refund_no, order_no, user_id, country_code, credits, amount, currency, credit_txn_id, status, created_at)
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
				(refund_id, lot_id, credits, unit_cost, amount)
				VALUES ($1, $2, $3, $4, $5)`,
			refundID, lot.ID, lot.Remaining, lot.UnitCost, lotAmount); err != nil {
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
		"refund_no": refundNo,
		"order_no":  in.OrderNo,
		"txn_no":    txnNo,
		"credits":   credits,
		"amount":    round2(amount),
		"currency":  currency,
		"user_id":   in.UserID,
		"country":   countryCode,
	}, now); err != nil {
		return nil, err
	}

	snap := idemSnapshot{
		Operation:    "refund",
		TxnNo:        txnNo,
		Credits:      credits,
		RefundNo:     refundNo,
		RefundAmount: round2(amount),
		Currency:     currency,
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
	}, nil
}

// lookupRefund 在退款凭证撞幂等键时返回首次结果。
func (s *service) lookupRefund(ctx context.Context, userID, orderNo string) (*api.RefundResult, error) {
	var res api.RefundResult
	err := s.pool.QueryRow(ctx, `SELECT r.refund_no, COALESCE(t.txn_no, ''), r.credits, r.amount::float8, r.currency
		FROM refund_order r
		LEFT JOIN credit_txn t ON t.id = r.credit_txn_id
		WHERE r.user_id = $1 AND r.order_no = $2
		ORDER BY r.created_at DESC LIMIT 1`, userID, orderNo).
		Scan(&res.RefundNo, &res.TxnNo, &res.Credits, &res.Amount, &res.Currency)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.New(apperr.CodeConcurrent, "退款并发冲突，请重试")
	}
	if err != nil {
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
	}
}
