package ledger

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/secret-garden/secret-garden/internal/modules/ledger/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
	"github.com/secret-garden/secret-garden/internal/platform/id"
)

// Grant 发放积分：建批次 + 凭证 + 用户侧入账（§4.10 发放规则）。
// 批次 granted_amount 不可变，任何减少都走 credit_lot_usage。
func (s *service) Grant(ctx context.Context, in api.GrantInput) (*api.GrantResult, error) {
	if in.UserID == "" || in.CountryCode == "" {
		return nil, apperr.Invalid("发放需要 user_id 与 country_code")
	}
	if in.Credits <= 0 {
		return nil, apperr.Invalid("发放积分必须大于 0")
	}
	if in.IdemKey == "" {
		return nil, apperr.Invalid("发放必须带幂等键")
	}
	fundSource := in.FundSource
	if fundSource == "" {
		fundSource = "gift"
	}
	scene, counter, err := grantScene(in.Source, in.Bucket, fundSource)
	if err != nil {
		return nil, err
	}
	if in.Bucket == "purchased" {
		if fundSource != "paid" {
			return nil, apperr.Invalid("充值桶只接受 fund_source=paid")
		}
		if in.ExpiresAt != nil {
			return nil, apperr.Invalid("充值批次不过期（expires_at 必须为空）")
		}
		if in.PaidAmount <= 0 {
			return nil, apperr.Invalid("充值批次必须记录实付金额")
		}
	} else {
		if in.ExpiresAt == nil {
			return nil, apperr.Invalid("赠送批次必须指定有效期")
		}
		if in.PaidAmount != 0 {
			return nil, apperr.Invalid("赠送批次不得记录实付金额")
		}
	}
	currency := in.Currency
	if currency == "" {
		currency = "USD"
	}
	now := s.now().UTC()

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	accounts, err := s.lockAccounts(ctx, tx, in.UserID)
	if err != nil {
		return nil, err
	}

	// 账本层幂等：同一业务动作只写一条凭证。
	if existing, err := s.lookupGrant(ctx, tx, in.IdemKey); err != nil {
		return nil, err
	} else if existing != nil {
		if err := tx.Commit(ctx); err != nil {
			return nil, apperr.Internal(err)
		}
		existing.Balance = accounts.available()
		return existing, nil
	}

	unitCost := math.Round(in.PaidAmount/float64(in.Credits)*1e6) / 1e6
	lotNo := id.NewLotNo(in.Bucket, now)
	var lotID int64
	if err := tx.QueryRow(ctx, `INSERT INTO credit_lot
			(lot_no, user_id, country_code, bucket, source, source_ref, fund_source,
			 paid_amount, currency, unit_cost, granted_amount, remaining_amount,
			 expires_at, status, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11, $12, 'active', $13)
			RETURNING id`,
		lotNo, in.UserID, in.CountryCode, in.Bucket, in.Source, nullString(in.SourceRef),
		fundSource, round2(in.PaidAmount), currency, unitCost, in.Credits, in.ExpiresAt, now,
	).Scan(&lotID); err != nil {
		return nil, apperr.Internal(err)
	}

	txnNo := id.NewTxnNo(now)
	txnID, err := insertTxn(ctx, tx, txnSpec{
		TxnNo:       txnNo,
		UserID:      in.UserID,
		CountryCode: in.CountryCode,
		Scene:       scene,
		FundSource:  fundSource,
		Amount:      in.Credits,
		BizRef:      in.SourceRef,
		IdemKey:     in.IdemKey,
		CreatedAt:   now,
	})
	if errors.Is(err, errIdemConflict) {
		// 并发重复发放：回滚本次，按首次结果返回。
		if err := tx.Rollback(ctx); err != nil {
			return nil, apperr.Internal(err)
		}
		existing, lookupErr := s.lookupGrant(ctx, s.pool, in.IdemKey)
		if lookupErr != nil {
			return nil, lookupErr
		}
		if existing == nil {
			return nil, apperr.New(apperr.CodeConcurrent, "发放并发冲突，请重试")
		}
		w, werr := s.Wallet(ctx, in.UserID)
		if werr != nil {
			return nil, werr
		}
		existing.Balance = w.Available
		return existing, nil
	}
	if err != nil {
		return nil, err
	}

	acc := accounts[in.Bucket]
	newBalance, err := s.applyDelta(ctx, tx, acc, in.Credits)
	if err != nil {
		return nil, err
	}
	accountCode := userAccountCode(in.UserID, in.Bucket)
	if err := insertEntries(ctx, tx, txnID, []entrySpec{
		{AccountCode: counter, Direction: "debit", Amount: in.Credits},
		{
			AccountCode:  accountCode,
			AccountID:    &acc.ID,
			Direction:    "credit",
			Amount:       in.Credits,
			LotID:        &lotID,
			BalanceAfter: &newBalance,
		},
	}); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperr.Internal(err)
	}
	return &api.GrantResult{LotNo: lotNo, TxnNo: txnNo, Balance: accounts.available()}, nil
}

// lookupGrant 按凭证幂等键读取首次发放结果。
func (s *service) lookupGrant(ctx context.Context, q querier, idemKey string) (*api.GrantResult, error) {
	var res api.GrantResult
	err := q.QueryRow(ctx, `SELECT t.txn_no, l.lot_no
		FROM credit_txn t
		JOIN credit_entry e ON e.txn_id = t.id AND e.direction = 'credit'
		JOIN credit_lot l ON l.id = e.lot_id
		WHERE t.idem_key = $1
		LIMIT 1`, idemKey).Scan(&res.TxnNo, &res.LotNo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return &res, nil
}

// grantScene 把发放来源映射到凭证 scene 与对手科目（§4.3）。
func grantScene(source, bucket, fundSource string) (scene string, counter string, err error) {
	switch source {
	case "recharge":
		return "recharge", "clearing:payment", nil
	case "gift_register", "gift_invite", "gift_campaign":
		return source, "expense:promo", nil
	case "compensation", "adjust":
		if bucket != "gift" {
			return "", "", apperr.Invalid("补偿/调增只能进入赠送桶")
		}
		return "compensation", "expense:promo", nil
	default:
		return "", "", apperr.Invalid("不支持的发放来源: " + source)
	}
}

func userAccountCode(userID, bucket string) string {
	return fmt.Sprintf("user:%s:%s", userID, bucket)
}

// Wallet 返回三桶余额与 30 天内到期赠送积分。
func (s *service) Wallet(ctx context.Context, userID string) (*api.Wallet, error) {
	if userID == "" {
		return nil, apperr.Invalid("缺少 user_id")
	}
	now := s.now().UTC()
	var available, frozen int64
	if err := s.pool.QueryRow(ctx, `SELECT
			COALESCE(SUM(balance) FILTER (WHERE bucket IN ('purchased', 'gift')), 0),
			COALESCE(SUM(balance) FILTER (WHERE bucket = 'frozen'), 0)
		FROM credit_account WHERE user_id = $1`, userID).Scan(&available, &frozen); err != nil {
		return nil, apperr.Internal(err)
	}
	var currency string
	if err := s.pool.QueryRow(ctx, `SELECT currency_display FROM users WHERE id = $1`, userID).Scan(&currency); err != nil {
		return nil, apperr.Internal(err)
	}
	var expiringSoon int64
	if err := s.pool.QueryRow(ctx, `SELECT COALESCE(SUM(remaining_amount), 0) FROM credit_lot
			WHERE user_id = $1 AND bucket = 'gift' AND status = 'active'
			  AND remaining_amount > 0 AND expires_at IS NOT NULL
			  AND expires_at <= $2`, userID, now.Add(30*24*time.Hour)).Scan(&expiringSoon); err != nil {
		return nil, apperr.Internal(err)
	}
	return &api.Wallet{
		UserID:       userID,
		Available:    available,
		Frozen:       frozen,
		Total:        available + frozen,
		Currency:     currency,
		ExpiringSoon: expiringSoon,
	}, nil
}

// ListLots 返回批次视图（来源、剩余、到期、状态）。
func (s *service) ListLots(ctx context.Context, in api.ListLotsInput) ([]api.CreditLot, error) {
	if in.UserID == "" {
		return nil, apperr.Invalid("缺少 user_id")
	}
	now := s.now().UTC()
	args := []any{in.UserID}
	query := `SELECT lot_no, bucket, fund_source, source, COALESCE(source_ref, ''),
			granted_amount, remaining_amount, frozen_amount, status,
			paid_amount::float8, unit_cost::float8, currency, expires_at
		FROM credit_lot WHERE user_id = $1`
	if in.ExpiringWithinDays > 0 {
		query += ` AND bucket = 'gift' AND status = 'active' AND remaining_amount > 0
			AND expires_at IS NOT NULL AND expires_at <= $2`
		args = append(args, now.Add(time.Duration(in.ExpiringWithinDays)*24*time.Hour))
	}
	query += ` ORDER BY created_at DESC, id DESC`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer rows.Close()

	lots := make([]api.CreditLot, 0, 8)
	for rows.Next() {
		var lot api.CreditLot
		if err := rows.Scan(&lot.LotNo, &lot.Bucket, &lot.FundSource, &lot.Source, &lot.SourceRef,
			&lot.Granted, &lot.Remaining, &lot.Frozen, &lot.Status,
			&lot.PaidAmount, &lot.UnitCost, &lot.Currency, &lot.ExpiresAt); err != nil {
			return nil, apperr.Internal(err)
		}
		lots = append(lots, lot)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal(err)
	}
	return lots, nil
}
