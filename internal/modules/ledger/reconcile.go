package ledger

import (
	"context"
	"encoding/json"
	"time"

	"github.com/secret-garden/secret-garden/internal/modules/ledger/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// reconcileDiff 是一条对账差异。kind 对应 §4.11 的 I3 两段与批次冻结辅助校验。
type reconcileDiff struct {
	Kind        string
	SubjectType string // credit_account | credit_lot
	SubjectID   string
	AccountID   int64
	ReasonCode  string
	UserID      string
	Bucket      string
	Expected    int64
	Actual      int64
}

// Reconcile 执行资金对账（§4.8 / §4.11）：
//   - I3 第 1 段：purchased / gift 桶余额 = Σ 同桶 active 批次 remaining；
//   - I3 第 2 段：frozen 桶余额 = Σ 该用户 open hold_lot.amount；
//   - 辅助校验：批次 frozen_amount = Σ 同批次 open hold_lot.amount。
//
// 差异不允许改数抹平：落 reconciliation_diff、冻结账户、写告警事件并记录 error 日志。
func (s *service) Reconcile(ctx context.Context, limit int) (*api.ReconcileReport, error) {
	if limit <= 0 {
		limit = 1000
	}
	now := s.now().UTC()
	checked, diffs, err := s.collectReconcileDiffs(ctx, limit)
	if err != nil {
		return nil, err
	}

	report := &api.ReconcileReport{Checked: checked}
	for _, diff := range diffs {
		if err := s.recordReconcileDiff(ctx, diff, now, report); err != nil {
			return report, err
		}
	}
	return report, nil
}

// collectReconcileDiffs 用两段 SQL + 一段辅助校验收集差异，返回检查行数。
func (s *service) collectReconcileDiffs(ctx context.Context, limit int) (int, []reconcileDiff, error) {
	diffs := make([]reconcileDiff, 0, 4)
	checked := 0

	// 第 1 段：可用桶（purchased / gift）。
	rows, err := s.pool.Query(ctx, `SELECT a.id, a.user_id::text, a.bucket, a.balance,
			COALESCE((
				SELECT SUM(l.remaining_amount) FROM credit_lot l
				WHERE l.user_id = a.user_id AND l.bucket = a.bucket AND l.status = 'active'
			), 0)
		FROM credit_account a
		WHERE a.bucket IN ('purchased', 'gift')
		ORDER BY a.id
		LIMIT $1`, limit)
	if err != nil {
		return 0, nil, apperr.Internal(err)
	}
	for rows.Next() {
		var (
			accountID int64
			userID    string
			bucket    string
			balance   int64
			witness   int64
		)
		if err := rows.Scan(&accountID, &userID, &bucket, &balance, &witness); err != nil {
			rows.Close()
			return 0, nil, apperr.Internal(err)
		}
		checked++
		if balance != witness {
			diffs = append(diffs, reconcileDiff{
				Kind: "i3_bucket", SubjectType: "credit_account",
				SubjectID: itoa64(accountID), AccountID: accountID,
				ReasonCode: "I3_BUCKET_MISMATCH", UserID: userID, Bucket: bucket,
				Expected: witness, Actual: balance,
			})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, nil, apperr.Internal(err)
	}

	// 第 2 段：冻结桶。
	rows, err = s.pool.Query(ctx, `SELECT a.id, a.user_id::text, a.balance,
			COALESCE((
				SELECT SUM(h.amount) FROM hold_lot h
				JOIN credit_lot l ON l.id = h.lot_id
				WHERE l.user_id = a.user_id AND h.status = 'open'
			), 0)
		FROM credit_account a
		WHERE a.bucket = 'frozen'
		ORDER BY a.id
		LIMIT $1`, limit)
	if err != nil {
		return 0, nil, apperr.Internal(err)
	}
	for rows.Next() {
		var (
			accountID int64
			userID    string
			balance   int64
			witness   int64
		)
		if err := rows.Scan(&accountID, &userID, &balance, &witness); err != nil {
			rows.Close()
			return 0, nil, apperr.Internal(err)
		}
		checked++
		if balance != witness {
			diffs = append(diffs, reconcileDiff{
				Kind: "i3_frozen", SubjectType: "credit_account",
				SubjectID: itoa64(accountID), AccountID: accountID,
				ReasonCode: "I3_FROZEN_MISMATCH", UserID: userID, Bucket: "frozen",
				Expected: witness, Actual: balance,
			})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, nil, apperr.Internal(err)
	}

	// 辅助校验：批次 frozen_amount 必须等于该批次 open hold_lot 之和。
	rows, err = s.pool.Query(ctx, `SELECT l.id, l.lot_no, l.frozen_amount,
			COALESCE((SELECT SUM(h.amount) FROM hold_lot h
				WHERE h.lot_id = l.id AND h.status = 'open'), 0)
		FROM credit_lot l
		WHERE l.frozen_amount > 0
		   OR EXISTS (SELECT 1 FROM hold_lot h WHERE h.lot_id = l.id AND h.status = 'open')
		ORDER BY l.id
		LIMIT $1`, limit)
	if err != nil {
		return 0, nil, apperr.Internal(err)
	}
	for rows.Next() {
		var (
			lotID   int64
			lotNo   string
			frozen  int64
			witness int64
		)
		if err := rows.Scan(&lotID, &lotNo, &frozen, &witness); err != nil {
			rows.Close()
			return 0, nil, apperr.Internal(err)
		}
		checked++
		if frozen != witness {
			diffs = append(diffs, reconcileDiff{
				Kind: "lot_frozen", SubjectType: "credit_lot",
				SubjectID: itoa64(lotID), ReasonCode: "LOT_FROZEN_MISMATCH",
				Expected: witness, Actual: frozen,
			})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, nil, apperr.Internal(err)
	}

	return checked, diffs, nil
}

// recordReconcileDiff 落差异、冻结账户、写告警事件（同一事务）。
func (s *service) recordReconcileDiff(ctx context.Context, diff reconcileDiff, now time.Time,
	report *api.ReconcileReport) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	detail, err := json.Marshal(map[string]any{
		"user_id": diff.UserID,
		"bucket":  diff.Bucket,
		"kind":    diff.Kind,
	})
	if err != nil {
		return apperr.Internal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO reconciliation_diff
			(kind, subject_type, subject_id, reason_code, expected, actual, detail, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		diff.Kind, diff.SubjectType, diff.SubjectID, diff.ReasonCode,
		diff.Expected, diff.Actual, detail, now); err != nil {
		return apperr.Internal(err)
	}

	suspended := false
	var suspendedAccounts []string
	switch diff.SubjectType {
	case "credit_account":
		if diff.AccountID != 0 {
			if _, err := tx.Exec(ctx, `UPDATE credit_account
					SET suspended = true, updated_at = now() WHERE id = $1`, diff.AccountID); err != nil {
				return apperr.Internal(err)
			}
			suspended = true
			suspendedAccounts = append(suspendedAccounts, diff.SubjectID)
		}
	case "credit_lot":
		// 批次冻结不平：冻结该批次所属用户的全部账户。
		rows, err := tx.Query(ctx, `UPDATE credit_account
				SET suspended = true, updated_at = now()
				WHERE user_id = (SELECT user_id FROM credit_lot WHERE id = $1)
				RETURNING id::text`, diff.SubjectID)
		if err != nil {
			return apperr.Internal(err)
		}
		for rows.Next() {
			var accountID string
			if err := rows.Scan(&accountID); err != nil {
				rows.Close()
				return apperr.Internal(err)
			}
			suspendedAccounts = append(suspendedAccounts, accountID)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return apperr.Internal(err)
		}
		suspended = len(suspendedAccounts) > 0
	}

	if err := insertOutbox(ctx, tx, "ledger.reconciliation_alert", diff.SubjectType,
		diff.SubjectID, map[string]any{
			"kind":        diff.Kind,
			"reason_code": diff.ReasonCode,
			"expected":    diff.Expected,
			"actual":      diff.Actual,
			"user_id":     diff.UserID,
			"bucket":      diff.Bucket,
			"suspended":   suspended,
		}, now); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal(err)
	}

	s.log.ErrorContext(ctx, "账本对账差异",
		"kind", diff.Kind, "reason_code", diff.ReasonCode,
		"subject_type", diff.SubjectType, "subject_id", diff.SubjectID,
		"user_id", diff.UserID, "bucket", diff.Bucket,
		"expected", diff.Expected, "actual", diff.Actual, "suspended", suspended)

	report.Diffs = append(report.Diffs, api.ReconcileDiff{
		Kind: diff.Kind, SubjectType: diff.SubjectType, SubjectID: diff.SubjectID,
		ReasonCode: diff.ReasonCode, Expected: diff.Expected, Actual: diff.Actual,
	})
	if suspended {
		report.SuspendedAccounts = append(report.SuspendedAccounts, suspendedAccounts...)
	}
	return nil
}
