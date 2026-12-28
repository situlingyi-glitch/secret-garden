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

// GenerateStatement 生成版权结算单（§8.7）：
//   - settlement_line 按 drama + fund_source 拆行，只有 paid 参与分成；
//   - 冲减单独读 settlement_adjustment，并入本期，不改历史结算单；
//   - payable = current + carry，两笔金额并列，不合并为净额。
func (s *service) GenerateStatement(ctx context.Context, in api.StatementInput) (*api.Statement, error) {
	if in.ContractID == "" || in.CountryCode == "" {
		return nil, apperr.Invalid("结算需要 contract_id 与 country_code")
	}
	periodStart := time.Date(in.PeriodStart.Year(), in.PeriodStart.Month(), 1, 0, 0, 0, 0, time.UTC)
	periodEnd := periodStart.AddDate(0, 1, 0)
	// 期间一律按 UTC 日期传入，避免服务端时区导致跨月错位。
	periodStartDate := periodStart.Format("2006-01-02")
	periodEndDate := periodEnd.Format("2006-01-02")
	now := s.now().UTC()

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 幂等：同一合同/国家/期间只生成一张结算单。
	var statementID, statementNo string
	err = tx.QueryRow(ctx, `SELECT id::text, statement_no FROM settlement_statement
		WHERE contract_id = $1 AND country_code = $2 AND period_start = $3::date`,
		in.ContractID, in.CountryCode, periodStartDate).Scan(&statementID, &statementNo)
	if err == nil {
		statement, loadErr := s.loadStatement(ctx, tx, statementID, statementNo,
			in.ContractID, in.CountryCode, periodStart, periodEnd)
		if loadErr != nil {
			return nil, loadErr
		}
		if commitErr := tx.Commit(ctx); commitErr != nil {
			return nil, apperr.Internal(commitErr)
		}
		return statement, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.Internal(err)
	}

	var shareRatio float64
	if err := tx.QueryRow(ctx, `SELECT share_ratio::float8 FROM content_contract WHERE id = $1`,
		in.ContractID).Scan(&shareRatio); err != nil {
		return nil, apperr.Internal(err)
	}

	statementNo = id.NewStatementNo(now, periodStart, in.CountryCode)
	if err := tx.QueryRow(ctx, `INSERT INTO settlement_statement
			(statement_no, contract_id, country_code, period_start, period_end,
			 share_ratio_snapshot, current_amount_usd, carry_adjustment_usd, payable_usd, status)
			VALUES ($1, $2, $3, $4::date, $5::date, $6, 0, 0, 0, 'pending')
			RETURNING id::text`,
		statementNo, in.ContractID, in.CountryCode, periodStartDate, periodEndDate, shareRatio).
		Scan(&statementID); err != nil {
		return nil, apperr.Internal(err)
	}

	// 当期明细：按资金来源拆行，金额取解锁时落下的 settlement_base 快照。
	if _, err := tx.Exec(ctx, `INSERT INTO settlement_line
			(statement_id, drama_id, fund_source, unlock_count, credits,
			 shareable_credits, settlement_base_usd, amount_usd, share_ratio_snapshot)
		SELECT $1, t.drama_id, l.fund_source, COUNT(DISTINCT t.id), SUM(e.amount),
		       CASE WHEN l.fund_source = 'paid' THEN SUM(e.amount) ELSE 0 END,
		       SUM(e.settlement_base),
		       CASE WHEN l.fund_source = 'paid' THEN SUM(e.settlement_base) * $2::numeric ELSE 0 END,
		       $2::numeric
		FROM credit_txn t
		JOIN credit_entry e ON e.txn_id = t.id AND e.direction = 'debit' AND e.lot_id IS NOT NULL
		JOIN credit_lot l ON l.id = e.lot_id
		WHERE t.scene IN ('unlock_episode', 'unlock_series', 'series_extension')
		  AND t.country_code = $3 AND t.contract_id = $4
		  AND t.created_at >= $5::timestamptz AND t.created_at < $6::timestamptz
		GROUP BY t.drama_id, l.fund_source`,
		statementID, shareRatio, in.CountryCode, in.ContractID, periodStartDate, periodEndDate); err != nil {
		return nil, apperr.Internal(err)
	}

	var current, carry float64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount_usd), 0)::float8
		FROM settlement_line WHERE statement_id = $1`, statementID).Scan(&current); err != nil {
		return nil, apperr.Internal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount_usd), 0)::float8
		FROM settlement_adjustment
		WHERE settle_period = $1::date AND status = 'pending'
		  AND contract_id = $2 AND country_code = $3`,
		periodStartDate, in.ContractID, in.CountryCode).Scan(&carry); err != nil {
		return nil, apperr.Internal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE settlement_statement
			SET current_amount_usd = $2::numeric, carry_adjustment_usd = $3::numeric,
			    payable_usd = $2::numeric + $3::numeric, updated_at = now()
			WHERE id = $1`, statementID, round2(current), round2(carry)); err != nil {
		return nil, apperr.Internal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE settlement_adjustment SET status = 'settled', updated_at = now()
			WHERE settle_period = $1::date AND status = 'pending'
			  AND contract_id = $2 AND country_code = $3`,
		periodStartDate, in.ContractID, in.CountryCode); err != nil {
		return nil, apperr.Internal(err)
	}

	statement, err := s.loadStatement(ctx, tx, statementID, statementNo,
		in.ContractID, in.CountryCode, periodStart, periodEnd)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperr.Internal(err)
	}
	return statement, nil
}

func (s *service) loadStatement(ctx context.Context, tx pgx.Tx, statementID, statementNo,
	contractID, countryCode string, periodStart, periodEnd time.Time) (*api.Statement, error) {
	statement := &api.Statement{
		StatementNo: statementNo,
		ContractID:  contractID,
		CountryCode: countryCode,
		PeriodStart: periodStart,
		PeriodEnd:   periodEnd,
	}
	if err := tx.QueryRow(ctx, `SELECT current_amount_usd::float8, carry_adjustment_usd::float8,
			payable_usd::float8 FROM settlement_statement WHERE id = $1`, statementID).
		Scan(&statement.CurrentAmountUSD, &statement.CarryAdjustmentUSD, &statement.PayableUSD); err != nil {
		return nil, apperr.Internal(err)
	}

	rows, err := tx.Query(ctx, `SELECT COALESCE(drama_id::text, ''), fund_source, unlock_count,
			credits, shareable_credits, settlement_base_usd::float8, amount_usd::float8,
			share_ratio_snapshot::float8
		FROM settlement_line WHERE statement_id = $1
		ORDER BY fund_source, drama_id`, statementID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var line api.StatementLine
		if err := rows.Scan(&line.DramaID, &line.FundSource, &line.UnlockCount, &line.Credits,
			&line.ShareableCredits, &line.SettlementBaseUSD, &line.AmountUSD,
			&line.ShareRatioSnapshot); err != nil {
			return nil, apperr.Internal(err)
		}
		statement.Lines = append(statement.Lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal(err)
	}
	return statement, nil
}
