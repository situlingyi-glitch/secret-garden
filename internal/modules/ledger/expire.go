package ledger

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/secret-garden/secret-garden/internal/modules/ledger/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
	"github.com/secret-garden/secret-garden/internal/platform/id"
)

// ExpireGiftLots 扫描过期赠送批次并转收入（§4.10 赠送过期）。
// 冻结中的部分不参与过期（remaining_amount 已扣掉 frozen_amount）；
// 每个批次单独成事务，幂等键 lot:{id}:expire 保证重复跑批不重复记账。
func (s *service) ExpireGiftLots(ctx context.Context, limit int) (*api.ExpireResult, error) {
	if limit <= 0 {
		limit = 200
	}
	now := s.now().UTC()

	rows, err := s.pool.Query(ctx, `SELECT id FROM credit_lot
		WHERE bucket = 'gift' AND status = 'active' AND remaining_amount > 0
		  AND expires_at IS NOT NULL AND expires_at <= $1
		ORDER BY expires_at
		LIMIT $2`, now, limit)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	ids := make([]int64, 0, limit)
	for rows.Next() {
		var lotID int64
		if err := rows.Scan(&lotID); err != nil {
			rows.Close()
			return nil, apperr.Internal(err)
		}
		ids = append(ids, lotID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal(err)
	}

	result := &api.ExpireResult{}
	for _, lotID := range ids {
		expired, credits, err := s.expireOneGiftLot(ctx, lotID, now)
		if err != nil {
			return result, err
		}
		if expired {
			result.ExpiredLots++
			result.Credits += credits
		}
	}
	return result, nil
}

func (s *service) expireOneGiftLot(ctx context.Context, lotID int64, now time.Time) (bool, int64, error) {
	var (
		userID      string
		countryCode string
	)
	err := s.pool.QueryRow(ctx, `SELECT user_id::text, country_code FROM credit_lot WHERE id = $1`, lotID).
		Scan(&userID, &countryCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, apperr.Internal(err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, 0, apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	accounts, err := s.lockAccounts(ctx, tx, userID)
	if err != nil {
		return false, 0, err
	}
	var (
		remaining int64
		status    string
		expiresAt *time.Time
	)
	if err := tx.QueryRow(ctx, `SELECT remaining_amount, status, expires_at
			FROM credit_lot WHERE id = $1 FOR UPDATE`, lotID).
		Scan(&remaining, &status, &expiresAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, 0, nil
		}
		return false, 0, apperr.Internal(err)
	}
	if status != "active" || remaining <= 0 || expiresAt == nil || expiresAt.After(now) {
		return false, 0, nil
	}

	txnNo := id.NewTxnNo(now)
	txnID, err := insertTxn(ctx, tx, txnSpec{
		TxnNo:       txnNo,
		UserID:      userID,
		CountryCode: countryCode,
		Scene:       "gift_expire",
		FundSource:  "gift",
		Amount:      remaining,
		IdemKey:     "lot:" + itoa64(lotID) + ":expire",
		CreatedAt:   now,
	})
	if errors.Is(err, errIdemConflict) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, err
	}

	gift := accounts["gift"]
	after, err := s.applyDelta(ctx, tx, gift, -remaining)
	if err != nil {
		return false, 0, err
	}
	if err := insertEntries(ctx, tx, txnID, []entrySpec{
		{
			AccountCode:  userAccountCode(userID, "gift"),
			AccountID:    &gift.ID,
			Direction:    "debit",
			Amount:       remaining,
			LotID:        &lotID,
			BalanceAfter: &after,
		},
		{AccountCode: "income:breakage", Direction: "credit", Amount: remaining},
	}); err != nil {
		return false, 0, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO credit_lot_usage (lot_id, txn_id, kind, amount)
			VALUES ($1, $2, 'expire', $3)
			ON CONFLICT (lot_id, txn_id, kind) DO NOTHING`, lotID, txnID, remaining); err != nil {
		return false, 0, apperr.Internal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE credit_lot
			SET remaining_amount = 0, status = 'expired', version = version + 1, updated_at = now()
			WHERE id = $1`, lotID); err != nil {
		return false, 0, apperr.Internal(err)
	}
	if err := insertOutbox(ctx, tx, "credit.gift_expired", "credit_lot", itoa64(lotID), map[string]any{
		"lot_id": lotID, "user_id": userID, "credits": remaining, "txn_no": txnNo,
	}, now); err != nil {
		return false, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, 0, apperr.Internal(err)
	}
	return true, remaining, nil
}
