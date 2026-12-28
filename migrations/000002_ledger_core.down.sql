-- 000002_ledger_core.down.sql
-- 回滚顺序与 up 相反；账本表只追加，回滚仅用于本地/测试环境。

DROP TABLE IF EXISTS playback_token;
DROP TABLE IF EXISTS outbox_event;
DROP TABLE IF EXISTS idempotency_record;
DROP TABLE IF EXISTS refund_allocation;
DROP TABLE IF EXISTS refund_order;
DROP TABLE IF EXISTS hold_lot;
DROP TABLE IF EXISTS credit_hold;
DROP TABLE IF EXISTS credit_lot_usage;
DROP TABLE IF EXISTS drama_country_policy;
DROP INDEX IF EXISTS ix_lot_gift_expire;
ALTER TABLE drama DROP CONSTRAINT IF EXISTS fk_drama_contract;
DROP TABLE IF EXISTS contract_territory;
DROP TABLE IF EXISTS content_contract;
DROP INDEX IF EXISTS ix_entry_account_id_created;
ALTER TABLE credit_entry DROP COLUMN IF EXISTS account_id;
DROP TABLE IF EXISTS credit_account;
