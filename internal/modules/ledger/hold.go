package ledger

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/secret-garden/secret-garden/internal/modules/ledger/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
	"github.com/secret-garden/secret-garden/internal/platform/id"
)

// holdRow 是冻结单头。
type holdRow struct {
	ID       int64
	HoldNo   string
	TaskNo   string
	Amount   int64
	Settled  int64
	Returned int64
	Status   string
}

// holdLine 是按批次拆分的冻结行。
type holdLine struct {
	LotID      int64
	LotNo      string
	Bucket     string
	FundSource string
	Amount     int64
	Status     string
	ExpiresAt  *time.Time
	LotStatus  string
}

func (s *service) loadHold(ctx context.Context, q querier, userID, taskNo string, forUpdate bool) (*holdRow, error) {
	query := `SELECT id, hold_no, task_no, amount, settled_amount, returned_amount, status
		FROM credit_hold WHERE user_id = $1 AND task_no = $2`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	hold := &holdRow{}
	err := q.QueryRow(ctx, query, userID, taskNo).Scan(
		&hold.ID, &hold.HoldNo, &hold.TaskNo, &hold.Amount, &hold.Settled, &hold.Returned, &hold.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return hold, nil
}

func (s *service) loadHoldLines(ctx context.Context, tx pgx.Tx, holdID int64) ([]holdLine, error) {
	rows, err := tx.Query(ctx, `SELECT h.lot_id, l.lot_no, l.bucket, l.fund_source, h.amount,
			h.status, l.expires_at, l.status
		FROM hold_lot h
		JOIN credit_lot l ON l.id = h.lot_id
		WHERE h.hold_id = $1
		ORDER BY l.expires_at NULLS LAST, (l.bucket = 'gift') DESC, l.created_at, l.id
		FOR UPDATE OF h, l`, holdID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer rows.Close()

	lines := make([]holdLine, 0, 4)
	for rows.Next() {
		var line holdLine
		if err := rows.Scan(&line.LotID, &line.LotNo, &line.Bucket, &line.FundSource,
			&line.Amount, &line.Status, &line.ExpiresAt, &line.LotStatus); err != nil {
			return nil, apperr.Internal(err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal(err)
	}
	return lines, nil
}

// Freeze 冻结积分：按 FEFO 从批次划入 frozen_amount，写冻结单与批次拆行（§4.7）。
func (s *service) Freeze(ctx context.Context, in api.FreezeInput) (*api.Hold, error) {
	if in.UserID == "" || in.TaskNo == "" || in.CountryCode == "" {
		return nil, apperr.Invalid("冻结需要 user_id、task_no 与 country_code")
	}
	if in.Credits <= 0 {
		return nil, apperr.Invalid("冻结积分必须大于 0")
	}
	now := s.now().UTC()
	idemKey := in.IdemKey
	if idemKey == "" {
		idemKey = "task:" + in.TaskNo + ":freeze"
	}

	if hold, err := s.loadHold(ctx, s.pool, in.UserID, in.TaskNo, false); err != nil {
		return nil, err
	} else if hold != nil {
		return holdToAPI(hold), nil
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
	if hold, err := s.loadHold(ctx, tx, in.UserID, in.TaskNo, true); err != nil {
		return nil, err
	} else if hold != nil {
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			return nil, apperr.Internal(rbErr)
		}
		return holdToAPI(hold), nil
	}

	lots, err := s.loadLotsForUpdate(ctx, tx, in.UserID, now)
	if err != nil {
		return nil, err
	}
	alloc, shortage := allocateFEFO(orderLotsFEFO(lots, now), in.Credits)
	if shortage > 0 {
		available := accounts.available()
		return nil, apperr.New(apperr.CodeInsufficientCredit,
			fmt.Sprintf("还差 %d 积分，充值后即可提交任务", shortage)).
			WithData(map[string]any{
				"required": in.Credits, "available": available, "shortage": shortage,
			})
	}

	holdNo := id.NewHoldNo(now)
	var holdID int64
	if err := tx.QueryRow(ctx, `INSERT INTO credit_hold
			(hold_no, user_id, task_no, amount, status, created_at)
			VALUES ($1, $2, $3, $4, 'open', $5) RETURNING id`,
		holdNo, in.UserID, in.TaskNo, in.Credits, now).Scan(&holdID); err != nil {
		return nil, apperr.Internal(err)
	}

	txnNo := id.NewTxnNo(now)
	txnID, err := insertTxn(ctx, tx, txnSpec{
		TxnNo:       txnNo,
		UserID:      in.UserID,
		CountryCode: in.CountryCode,
		Scene:       "freeze",
		FundSource:  deriveFundSource(alloc),
		Amount:      in.Credits,
		BizRef:      in.TaskNo,
		IdemKey:     idemKey,
		CreatedAt:   now,
	})
	if errors.Is(err, errIdemConflict) {
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			return nil, apperr.Internal(rbErr)
		}
		hold, lookErr := s.loadHold(ctx, s.pool, in.UserID, in.TaskNo, false)
		if lookErr != nil {
			return nil, lookErr
		}
		if hold == nil {
			return nil, apperr.New(apperr.CodeConcurrent, "冻结并发冲突，请重试")
		}
		return holdToAPI(hold), nil
	}
	if err != nil {
		return nil, err
	}

	frozen := accounts["frozen"]
	entries := make([]entrySpec, 0, len(alloc)*2)
	for _, item := range alloc {
		bucket := item.Lot.Bucket
		bucketAcc := accounts[bucket]
		bucketAfter, err := s.applyDelta(ctx, tx, bucketAcc, -item.Amount)
		if err != nil {
			return nil, err
		}
		frozenAfter, err := s.applyDelta(ctx, tx, frozen, item.Amount)
		if err != nil {
			return nil, err
		}
		lotID := item.Lot.ID
		if _, err := tx.Exec(ctx, `INSERT INTO hold_lot (hold_id, hold_no, lot_id, amount, status)
				VALUES ($1, $2, $3, $4, 'open')`, holdID, holdNo, lotID, item.Amount); err != nil {
			return nil, apperr.Internal(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE credit_lot
				SET remaining_amount = remaining_amount - $2,
				    frozen_amount = frozen_amount + $2,
				    version = version + 1, updated_at = now()
				WHERE id = $1`, lotID, item.Amount); err != nil {
			return nil, apperr.Internal(err)
		}
		entries = append(entries,
			entrySpec{
				AccountCode:  userAccountCode(in.UserID, bucket),
				AccountID:    &bucketAcc.ID,
				Direction:    "debit",
				Amount:       item.Amount,
				LotID:        &lotID,
				BalanceAfter: &bucketAfter,
			},
			entrySpec{
				AccountCode:  userAccountCode(in.UserID, "frozen"),
				AccountID:    &frozen.ID,
				Direction:    "credit",
				Amount:       item.Amount,
				LotID:        &lotID,
				BalanceAfter: &frozenAfter,
			})
	}
	if err := insertEntries(ctx, tx, txnID, entries); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperr.Internal(err)
	}
	return &api.Hold{
		HoldNo: holdNo, TaskNo: in.TaskNo, Amount: in.Credits, Status: "open",
	}, nil
}

// PreviewCancel 计算"将扣 N / 退 M"并签发确认令牌（服务端算价，客户端只确认）。
func (s *service) PreviewCancel(ctx context.Context, in api.CancelPreviewInput) (*api.CancelPreview, error) {
	if in.UserID == "" || in.TaskNo == "" {
		return nil, apperr.Invalid("取消预览需要 user_id 与 task_no")
	}
	hold, err := s.loadHold(ctx, s.pool, in.UserID, in.TaskNo, false)
	if err != nil {
		return nil, err
	}
	if hold == nil || hold.Status != "open" {
		return nil, apperr.New(apperr.CodeTaskNotCancelable, "任务已进入终态，无法取消")
	}
	if in.ChargeCredits < 0 || in.ChargeCredits > hold.Amount {
		return nil, apperr.Invalid("取消扣费金额超出冻结范围")
	}
	now := s.now().UTC()
	expiresAt := now.Add(s.quoteTTL)
	token, err := s.signQuote(quotePayload{
		Kind:      "cancel",
		UserID:    in.UserID,
		TaskNo:    in.TaskNo,
		Credits:   in.ChargeCredits,
		Amount:    fmt.Sprintf("%d", hold.Amount-in.ChargeCredits),
		ExpiresAt: expiresAt.Unix(),
		Nonce:     id.NewNonce(),
	})
	if err != nil {
		return nil, err
	}
	return &api.CancelPreview{
		WillCharge:   in.ChargeCredits,
		WillRefund:   hold.Amount - in.ChargeCredits,
		ConfirmToken: token,
		ExpiresAt:    expiresAt,
	}, nil
}

// CancelTask 按确认令牌执行取消结算（部分结算 + 退还差额）。
func (s *service) CancelTask(ctx context.Context, in api.CancelTaskInput) (*api.SettleResult, error) {
	if in.UserID == "" || in.TaskNo == "" {
		return nil, apperr.Invalid("取消需要 user_id 与 task_no")
	}
	now := s.now().UTC()
	payload, err := s.verifyQuote(in.ConfirmToken, now)
	if err != nil || payload.Kind != "cancel" || payload.UserID != in.UserID || payload.TaskNo != in.TaskNo {
		return nil, apperr.New(apperr.CodeTaskNotCancelable, "取消确认已过期，请重新确认")
	}
	idemKey := in.IdemKey
	if idemKey == "" {
		idemKey = "task:" + in.TaskNo + ":cancel"
	}
	quotedCharge := payload.Credits
	quotedRefund := int64(0)
	if parsed, perr := parseInt64(payload.Amount); perr == nil {
		quotedRefund = parsed
	}
	return s.settle(ctx, in.UserID, in.TaskNo, payload.Credits, idemKey, "settle",
		&quotedCharge, &quotedRefund)
}

// SettleTask 成功结算：按实际产出扣费，差额回原批次（§4.7）。
func (s *service) SettleTask(ctx context.Context, in api.SettleInput) (*api.SettleResult, error) {
	if in.UserID == "" || in.TaskNo == "" {
		return nil, apperr.Invalid("结算需要 user_id 与 task_no")
	}
	if in.ActualCredits < 0 {
		return nil, apperr.Invalid("实际消耗不能为负")
	}
	idemKey := in.IdemKey
	if idemKey == "" {
		idemKey = "task:" + in.TaskNo + ":settle"
	}
	return s.settle(ctx, in.UserID, in.TaskNo, in.ActualCredits, idemKey, "settle", nil, nil)
}

// ReleaseTask 失败/超时全额解冻：不产生消费记录。
func (s *service) ReleaseTask(ctx context.Context, in api.ReleaseInput) (*api.SettleResult, error) {
	if in.UserID == "" || in.TaskNo == "" {
		return nil, apperr.Invalid("解冻需要 user_id 与 task_no")
	}
	idemKey := in.IdemKey
	if idemKey == "" {
		idemKey = "task:" + in.TaskNo + ":unfreeze"
	}
	return s.settle(ctx, in.UserID, in.TaskNo, 0, idemKey, "unfreeze", nil, nil)
}

// settle 是结算/解冻/取消的共同实现：从冻结批次扣 actual，其余退回原批次。
func (s *service) settle(ctx context.Context, userID, taskNo string, actual int64,
	idemKey, scene string, quotedCharge, quotedRefund *int64) (*api.SettleResult, error) {
	now := s.now().UTC()

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	accounts, err := s.lockAccounts(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	// 对账冻结只拦"扣费"；全额解冻（actual=0）必须放行，否则资金会永久卡在冻结桶。
	if actual > 0 {
		if err := ensureNotSuspended(accounts); err != nil {
			return nil, err
		}
	}
	hold, err := s.loadHold(ctx, tx, userID, taskNo, true)
	if err != nil {
		return nil, err
	}
	if hold == nil {
		return nil, apperr.New(apperr.CodeNotFound, "冻结单不存在")
	}
	if hold.Status != "open" {
		// 已结算/已解冻：按现状幂等返回，不重复记账。
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			return nil, apperr.Internal(rbErr)
		}
		return s.settledResult(ctx, userID, taskNo, hold)
	}
	if actual > hold.Amount {
		return nil, apperr.Invalid("实际消耗不能超过冻结金额")
	}
	if actual < 0 {
		return nil, apperr.Invalid("实际消耗不能为负")
	}

	lines, err := s.loadHoldLines(ctx, tx, hold.ID)
	if err != nil {
		return nil, err
	}

	var countryCode string
	if err := tx.QueryRow(ctx, `SELECT country_code FROM users WHERE id = $1`, userID).Scan(&countryCode); err != nil {
		return nil, apperr.Internal(err)
	}

	txnNo := id.NewTxnNo(now)
	txnID, err := insertTxn(ctx, tx, txnSpec{
		TxnNo:       txnNo,
		UserID:      userID,
		CountryCode: countryCode,
		Scene:       scene,
		FundSource:  "paid",
		Amount:      actual,
		BizRef:      taskNo,
		IdemKey:     idemKey,
		CreatedAt:   now,
	})
	if errors.Is(err, errIdemConflict) {
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			return nil, apperr.Internal(rbErr)
		}
		return s.settledResult(ctx, userID, taskNo, hold)
	}
	if err != nil {
		return nil, err
	}

	frozen := accounts["frozen"]
	remainingCharge := actual
	var charged, returned int64
	entries := make([]entrySpec, 0, len(lines)*3+1)
	// 各桶的链式余额（用于 balance_after 连续校验）。
	running := map[string]int64{
		"purchased": accounts["purchased"].Balance,
		"gift":      accounts["gift"].Balance,
	}
	var expiredReturns []struct {
		lotID  int64
		amount int64
	}

	for _, line := range lines {
		charge := line.Amount
		if charge > remainingCharge {
			charge = remainingCharge
		}
		back := line.Amount - charge
		remainingCharge -= charge
		charged += charge
		returned += back

		if _, err := tx.Exec(ctx, `UPDATE credit_lot
				SET frozen_amount = frozen_amount - $2, version = version + 1, updated_at = now()
				WHERE id = $1`, line.LotID, line.Amount); err != nil {
			return nil, apperr.Internal(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE hold_lot SET status = $2 WHERE hold_id = $1 AND lot_id = $3`,
			hold.ID, sceneStatus(scene), line.LotID); err != nil {
			return nil, apperr.Internal(err)
		}

		frozenAfter, err := s.applyDelta(ctx, tx, frozen, -line.Amount)
		if err != nil {
			return nil, err
		}
		lotID := line.LotID
		entries = append(entries, entrySpec{
			AccountCode:  userAccountCode(userID, "frozen"),
			AccountID:    &frozen.ID,
			Direction:    "debit",
			Amount:       line.Amount,
			LotID:        &lotID,
			BalanceAfter: &frozenAfter,
		})

		if charge > 0 {
			if _, err := tx.Exec(ctx, `INSERT INTO credit_lot_usage (lot_id, txn_id, kind, amount)
					VALUES ($1, $2, 'consume', $3)
					ON CONFLICT (lot_id, txn_id, kind) DO NOTHING`, line.LotID, txnID, charge); err != nil {
				return nil, apperr.Internal(err)
			}
			// 注意：冻结时积分已从桶余额划出，结算扣费不再减少桶余额，
			// 因此 balance_after 只受"退回"影响。
		}

		if back == 0 {
			continue
		}
		// 过期赠送的退回不能复活为可用余额：先进赠予桶，再立即转 income:breakage。
		if line.Bucket == "gift" && lotExpired(line, now) {
			giftAfter := running["gift"] + back
			running["gift"] = giftAfter
			entries = append(entries, entrySpec{
				AccountCode:  userAccountCode(userID, "gift"),
				AccountID:    &accounts["gift"].ID,
				Direction:    "credit",
				Amount:       back,
				LotID:        &lotID,
				BalanceAfter: &giftAfter,
			})
			expiredReturns = append(expiredReturns, struct {
				lotID  int64
				amount int64
			}{lotID: line.LotID, amount: back})
			// 账户余额先增后减，净值 0，由下面的 gift_expire 凭证冲回。
			if _, err := s.applyDelta(ctx, tx, accounts["gift"], back); err != nil {
				return nil, err
			}
			continue
		}

		if _, err := tx.Exec(ctx, `UPDATE credit_lot
				SET remaining_amount = remaining_amount + $2,
				    status = CASE WHEN status = 'depleted' THEN 'active' ELSE status END,
				    version = version + 1, updated_at = now()
				WHERE id = $1`, line.LotID, back); err != nil {
			return nil, apperr.Internal(err)
		}
		after := running[line.Bucket] + back
		running[line.Bucket] = after
		entries = append(entries, entrySpec{
			AccountCode:  userAccountCode(userID, line.Bucket),
			AccountID:    &accounts[line.Bucket].ID,
			Direction:    "credit",
			Amount:       back,
			LotID:        &lotID,
			BalanceAfter: &after,
		})
		if _, err := s.applyDelta(ctx, tx, accounts[line.Bucket], back); err != nil {
			return nil, err
		}
	}
	if charged > 0 {
		entries = append(entries, entrySpec{
			AccountCode: "revenue:ai",
			Direction:   "credit",
			Amount:      charged,
		})
	}
	if err := insertEntries(ctx, tx, txnID, entries); err != nil {
		return nil, err
	}

	// 过期赠送退回：立即写 gift_expire（负债转收入），不允许"复活"。
	var expiredCredits int64
	for _, item := range expiredReturns {
		expiredCredits += item.amount
		if err := s.writeGiftExpire(ctx, tx, userID, countryCode, item.lotID, item.amount,
			accounts["gift"], "hold:"+hold.HoldNo+":expire:"+itoa64(item.lotID), now); err != nil {
			return nil, err
		}
	}

	status := sceneStatus(scene)
	if _, err := tx.Exec(ctx, `UPDATE credit_hold
			SET status = $2, settled_amount = $3, returned_amount = $4,
			    quoted_charge = $5, quoted_refund = $6, updated_at = now()
			WHERE id = $1`,
		hold.ID, status, charged, returned, quotedCharge, quotedRefund); err != nil {
		return nil, apperr.Internal(err)
	}

	if err := insertOutbox(ctx, tx, "task."+scene, "generation_task", taskNo, map[string]any{
		"task_no": taskNo, "txn_no": txnNo, "charged": charged,
		"returned": returned, "expired_returned": expiredCredits,
	}, now); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperr.Internal(err)
	}
	return &api.SettleResult{TxnNo: txnNo, Charged: charged, Returned: returned, HoldStatus: status}, nil
}

// writeGiftExpire 把已过期批次的退回部分立即转收入（DEBIT user:gift / CREDIT income:breakage）。
func (s *service) writeGiftExpire(ctx context.Context, tx pgx.Tx, userID, countryCode string,
	lotID, amount int64, giftAcc *accountRow, idemKey string, now time.Time) error {
	if amount <= 0 {
		return nil
	}
	txnNo := id.NewTxnNo(now)
	txnID, err := insertTxn(ctx, tx, txnSpec{
		TxnNo:       txnNo,
		UserID:      userID,
		CountryCode: countryCode,
		Scene:       "gift_expire",
		FundSource:  "gift",
		Amount:      amount,
		IdemKey:     idemKey,
		CreatedAt:   now,
	})
	if errors.Is(err, errIdemConflict) {
		return nil
	}
	if err != nil {
		return err
	}
	after, err := s.applyDelta(ctx, tx, giftAcc, -amount)
	if err != nil {
		return err
	}
	if err := insertEntries(ctx, tx, txnID, []entrySpec{
		{
			AccountCode:  userAccountCode(userID, "gift"),
			AccountID:    &giftAcc.ID,
			Direction:    "debit",
			Amount:       amount,
			LotID:        &lotID,
			BalanceAfter: &after,
		},
		{AccountCode: "income:breakage", Direction: "credit", Amount: amount},
	}); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO credit_lot_usage (lot_id, txn_id, kind, amount)
			VALUES ($1, $2, 'expire', $3)
			ON CONFLICT (lot_id, txn_id, kind) DO NOTHING`, lotID, txnID, amount); err != nil {
		return apperr.Internal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE credit_lot
			SET status = 'expired', version = version + 1, updated_at = now()
			WHERE id = $1`, lotID); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

// settledResult 在冻结单已关闭时返回现状，保证重复调用不重复记账。
func (s *service) settledResult(ctx context.Context, userID, taskNo string, hold *holdRow) (*api.SettleResult, error) {
	var txnNo string
	err := s.pool.QueryRow(ctx, `SELECT txn_no FROM credit_txn
		WHERE user_id = $1 AND biz_ref = $2 AND scene IN ('settle', 'unfreeze')
		ORDER BY id DESC LIMIT 1`, userID, taskNo).Scan(&txnNo)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.Internal(err)
	}
	return &api.SettleResult{
		TxnNo:      txnNo,
		Charged:    hold.Settled,
		Returned:   hold.Returned,
		HoldStatus: hold.Status,
	}, nil
}

// sceneStatus 把结算场景映射为冻结单终态。
func sceneStatus(scene string) string {
	if scene == "unfreeze" {
		return "released"
	}
	return "settled"
}

func lotExpired(line holdLine, now time.Time) bool {
	if line.LotStatus == "expired" {
		return true
	}
	return line.ExpiresAt != nil && !line.ExpiresAt.After(now)
}

func holdToAPI(hold *holdRow) *api.Hold {
	return &api.Hold{
		HoldNo: hold.HoldNo, TaskNo: hold.TaskNo, Amount: hold.Amount,
		Charged: hold.Settled, Returned: hold.Returned, Status: hold.Status,
	}
}

func parseInt64(v string) (int64, error) {
	return strconv.ParseInt(v, 10, 64)
}
