-- 000001_init.down.sql
-- 回滚初始 schema：按外键依赖逆序删除。
-- 注意：账本类表在生产环境不允许直接回滚，本文件仅用于本地与测试环境。

DROP TABLE IF EXISTS settlement_adjustment;
DROP TABLE IF EXISTS settlement_line;
DROP TABLE IF EXISTS settlement_statement;
DROP TABLE IF EXISTS payment_transaction;
DROP TABLE IF EXISTS unlock_entitlement;
DROP TABLE IF EXISTS credit_entry;
DROP TABLE IF EXISTS credit_txn;
DROP TABLE IF EXISTS credit_lot;
DROP TABLE IF EXISTS episode;
DROP TABLE IF EXISTS drama;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS country_region;
