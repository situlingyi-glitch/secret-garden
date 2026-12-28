-- 000003_refund_origin_and_reconcile.down.sql
DROP TABLE IF EXISTS reconciliation_diff;
ALTER TABLE credit_account DROP COLUMN IF EXISTS suspended;
DROP INDEX IF EXISTS ux_refund_allocation_refund_lot;
ALTER TABLE refund_allocation DROP COLUMN IF EXISTS fx_rate_snapshot;
ALTER TABLE refund_allocation DROP COLUMN IF EXISTS channel;
ALTER TABLE refund_allocation DROP COLUMN IF EXISTS source_order_id;
DROP INDEX IF EXISTS ix_refund_order_origin;
ALTER TABLE refund_order RENAME COLUMN origin_order_id TO order_no;
