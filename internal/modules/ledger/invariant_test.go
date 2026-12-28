package ledger

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// assertInvariants 校验 §4.11 的五条不变式；任一失败即判定用例不通过。
func assertInvariants(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()

	checks := []struct {
		name string
		sql  string
	}{
		{
			name: "I1 借贷平衡",
			sql: `SELECT count(*) FROM (
			        SELECT txn_id FROM credit_entry GROUP BY txn_id
			        HAVING COALESCE(SUM(CASE WHEN direction = 'debit' THEN amount END), 0)
			            <> COALESCE(SUM(CASE WHEN direction = 'credit' THEN amount END), 0)
			      ) x`,
		},
		{
			name: "I2 批次守恒",
			sql: `SELECT count(*) FROM credit_lot l
			      WHERE l.granted_amount <> l.remaining_amount + l.frozen_amount
			            + COALESCE((SELECT SUM(u.amount) FROM credit_lot_usage u WHERE u.lot_id = l.id), 0)
			         OR l.remaining_amount < 0 OR l.remaining_amount > l.granted_amount
			         OR l.frozen_amount < 0 OR l.frozen_amount > l.granted_amount
			         OR (l.fund_source = 'paid'
			             AND abs(l.paid_amount - l.unit_cost * l.granted_amount) > 0.01)
			         OR (l.fund_source <> 'paid' AND l.paid_amount <> 0)`,
		},
		{
			name: "I3 桶守恒",
			sql: `WITH recomputed AS (
			        SELECT a.id, a.bucket, a.balance, a.user_id,
			          CASE WHEN a.bucket = 'frozen' THEN
			            (SELECT COALESCE(SUM(h.amount), 0) FROM hold_lot h
			               JOIN credit_lot l ON l.id = h.lot_id
			              WHERE l.user_id = a.user_id AND h.status = 'open')
			          ELSE
			            (SELECT COALESCE(SUM(l.remaining_amount), 0) FROM credit_lot l
			              WHERE l.user_id = a.user_id AND l.bucket = a.bucket AND l.status = 'active')
			          END AS witnesses
			        FROM credit_account a
			      )
			      SELECT count(*) FROM recomputed WHERE balance <> witnesses`,
		},
		{
			name: "I4 冻结守恒",
			sql: `SELECT CASE WHEN
			        (SELECT COALESCE(SUM(amount), 0) FROM credit_hold WHERE status = 'open')
			        <> (SELECT COALESCE(SUM(amount), 0) FROM hold_lot WHERE status = 'open')
			        OR (SELECT COALESCE(SUM(amount), 0) FROM hold_lot WHERE status = 'open')
			        <> (SELECT COALESCE(SUM(frozen_amount), 0) FROM credit_lot)
			      THEN 1 ELSE 0 END`,
		},
		{
			name: "I5 解锁凭证可追溯",
			sql: `SELECT count(*) FROM credit_txn t
			      WHERE t.scene IN ('unlock_episode', 'unlock_series', 'series_extension')
			        AND (t.drama_id IS NULL OR t.contract_id IS NULL)`,
		},
		{
			name: "I5 用户侧分录带批次",
			sql:  `SELECT count(*) FROM credit_entry WHERE account_code LIKE 'user:%' AND lot_id IS NULL`,
		},
		{
			name: "I5 分录实付汇总等于凭证快照",
			sql: `SELECT count(*) FROM (
			        SELECT t.id FROM credit_txn t JOIN credit_entry e ON e.txn_id = t.id
			        GROUP BY t.id, t.settlement_base
			        HAVING COALESCE(SUM(e.settlement_base), 0) <> t.settlement_base
			      ) x`,
		},
		{
			name: "I5 非付费批次不得产生分账基数",
			sql: `SELECT count(*) FROM credit_entry e JOIN credit_lot l ON l.id = e.lot_id
			      WHERE l.fund_source <> 'paid' AND e.settlement_base <> 0`,
		},
	}

	for _, check := range checks {
		var n int
		if err := pool.QueryRow(ctx, check.sql).Scan(&n); err != nil {
			t.Fatalf("%s：校验 SQL 执行失败: %v", check.name, err)
		}
		if n != 0 {
			t.Fatalf("%s：期望 0 条违例，实际 %d 条", check.name, n)
		}
	}
}
