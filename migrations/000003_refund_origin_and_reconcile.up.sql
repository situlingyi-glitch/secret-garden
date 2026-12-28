-- 000003_refund_origin_and_reconcile.up.sql
-- 架构 v1.11 对齐（CP-1 追加）：
--   1) 退款单只用 origin_order_id 记录触发订单，不参与候选批次过滤；
--   2) 退款分摊补来源订单、渠道与汇率快照，并确保 (refund_id, lot_id) 唯一；
--   3) 对账差异落 reconciliation_diff，账户可被冻结（禁止继续扣费）。
-- 迁移以 expand 方式推进：先加列/回填，再收紧约束；不物理删除历史数据。

ALTER TABLE refund_order RENAME COLUMN order_no TO origin_order_id;
CREATE INDEX ix_refund_order_origin ON refund_order (origin_order_id);

ALTER TABLE refund_allocation ADD COLUMN source_order_id text;
ALTER TABLE refund_allocation ADD COLUMN channel text;
ALTER TABLE refund_allocation ADD COLUMN fx_rate_snapshot numeric(12, 6) NOT NULL DEFAULT 1
    CHECK (fx_rate_snapshot > 0);

-- 回填：来源订单取批次 source_ref；渠道取该订单最近一笔支付流水，缺失记 unknown。
UPDATE refund_allocation ra
SET source_order_id = l.source_ref,
    channel = COALESCE((
        SELECT pt.channel FROM payment_transaction pt
        WHERE pt.order_no = l.source_ref
        ORDER BY pt.created_at DESC
        LIMIT 1
    ), 'unknown')
FROM credit_lot l
WHERE l.id = ra.lot_id;

-- 幂等键兜底：同一退款对同一批次只允许一条分摊。
CREATE UNIQUE INDEX IF NOT EXISTS ux_refund_allocation_refund_lot
    ON refund_allocation (refund_id, lot_id);

-- 对账差异（§4.8：差异必须落表，不允许"改数抹平"）。
CREATE TABLE reconciliation_diff (
    id           bigserial PRIMARY KEY,
    kind         text NOT NULL, -- i3_bucket / i3_frozen / lot_frozen
    subject_type text NOT NULL, -- credit_account / credit_lot
    subject_id   text NOT NULL,
    reason_code  text NOT NULL,
    expected     bigint NOT NULL,
    actual       bigint NOT NULL,
    status       text NOT NULL DEFAULT 'open'
                 CHECK (status IN ('open', 'resolved', 'ignored')),
    detail       jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at   timestamptz NOT NULL DEFAULT now(),
    resolved_at  timestamptz
);

CREATE INDEX ix_reconciliation_diff_open ON reconciliation_diff (status, created_at);

-- 账户冻结标记：对账差异时置 true，扣费类操作必须拒绝（§4.11 I2/I3 失败处理）。
ALTER TABLE credit_account ADD COLUMN suspended boolean NOT NULL DEFAULT false;
