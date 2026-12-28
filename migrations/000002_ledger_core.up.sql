-- 000002_ledger_core.up.sql
-- Sprint 1 CP-1：积分账本与解锁核心（架构 v1.10 §4.6 / §4.10 / §4.11，ADR-015/016/017）。
-- 采用 expand 方式补充：三桶账户、批次消耗明细、冻结单、退款分摊、请求幂等、
-- 事务性发件箱、播放令牌流水，以及解锁所需的国家策略与合同授权表。
-- 约束口径：金额 numeric、积分 bigint；账本只追加；批次守恒与桶守恒由 CHECK/索引兜底。

-- ---------------------------------------------------------------------------
-- 三桶账户：purchased / gift / frozen（§4.1 / §4.4）
-- 行锁按 bucket 升序固定顺序加锁，避免死锁（frozen → gift → purchased）。
-- ---------------------------------------------------------------------------
CREATE TABLE credit_account (
    id         bigserial PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users (id),
    bucket     text NOT NULL CHECK (bucket IN ('purchased', 'gift', 'frozen')),
    balance    bigint NOT NULL DEFAULT 0 CHECK (balance >= 0),
    version    integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ux_credit_account_bucket UNIQUE (user_id, bucket)
);

CREATE INDEX ix_credit_account_user ON credit_account (user_id);

-- 分录补 account_id：用户侧分录可按账户聚合校验 I3，平台科目仍用 account_code
ALTER TABLE credit_entry ADD COLUMN account_id bigint REFERENCES credit_account (id);
CREATE INDEX ix_entry_account_id_created ON credit_entry (account_id, created_at DESC);

-- 过期扫描的部分索引：只扫"有剩余、未过期未处理"的赠送批次
CREATE INDEX ix_lot_gift_expire ON credit_lot (expires_at)
    WHERE bucket = 'gift' AND status = 'active' AND remaining_amount > 0;

-- ---------------------------------------------------------------------------
-- 版权合同与国家授权：解锁策略的唯一入口（§4.6 第 1 步）
-- ---------------------------------------------------------------------------
CREATE TABLE content_contract (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    contract_no        text NOT NULL UNIQUE,
    licensor_id        uuid,
    share_ratio        numeric(5, 4) NOT NULL DEFAULT 0.5
                       CHECK (share_ratio >= 0 AND share_ratio <= 1),
    series_covers_future boolean NOT NULL DEFAULT false,
    allow_unlock_sale  boolean NOT NULL DEFAULT true,
    allow_remix        boolean NOT NULL DEFAULT false,
    effective_from     date NOT NULL DEFAULT CURRENT_DATE,
    effective_to       date,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_contract_effective
        CHECK (effective_to IS NULL OR effective_to >= effective_from)
);

CREATE TABLE contract_territory (
    contract_id    uuid NOT NULL REFERENCES content_contract (id) ON DELETE CASCADE,
    country_code   char(2) NOT NULL REFERENCES country_region (country_code),
    exclusive      boolean NOT NULL DEFAULT false,
    effective_from date NOT NULL,
    effective_to   date NOT NULL,
    PRIMARY KEY (contract_id, country_code),
    CONSTRAINT chk_territory_effective CHECK (effective_to >= effective_from)
);

-- drama.contract_id 在 000001 中是预留列，这里补外键
ALTER TABLE drama
    ADD CONSTRAINT fk_drama_contract FOREIGN KEY (contract_id) REFERENCES content_contract (id);

-- 国家付费与可见性策略：单价、免费集数、整剧折扣（§3.3）
CREATE TABLE drama_country_policy (
    drama_id         uuid NOT NULL REFERENCES drama (id) ON DELETE CASCADE,
    country_code     char(2) NOT NULL REFERENCES country_region (country_code),
    visible          boolean NOT NULL DEFAULT true,
    free_episodes    integer NOT NULL DEFAULT 10 CHECK (free_episodes >= 0),
    episode_credits  bigint NOT NULL CHECK (episode_credits >= 0),
    series_discount  numeric(5, 4) NOT NULL DEFAULT 1.0
                     CHECK (series_discount > 0 AND series_discount <= 1),
    subdivision_code text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (drama_id, country_code)
);

-- ---------------------------------------------------------------------------
-- 批次消耗明细：consume / expire / revoke（ADR-015）
-- 唯一 (lot_id, txn_id, kind) 保证重放不重复扣批次。
-- ---------------------------------------------------------------------------
CREATE TABLE credit_lot_usage (
    id         bigserial PRIMARY KEY,
    lot_id     bigint NOT NULL REFERENCES credit_lot (id),
    txn_id     bigint NOT NULL REFERENCES credit_txn (id),
    kind       text NOT NULL CHECK (kind IN ('consume', 'expire', 'revoke')),
    amount     bigint NOT NULL CHECK (amount > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ux_lot_usage UNIQUE (lot_id, txn_id, kind)
);

CREATE INDEX ix_lot_usage_txn ON credit_lot_usage (txn_id);

-- ---------------------------------------------------------------------------
-- 冻结单：头 + 按批次拆行（(hold_no, lot_id) 唯一，§4.10 冻结规则）
-- I4：Σ open credit_hold.amount = Σ open hold_lot.amount = Σ lot.frozen_amount
-- ---------------------------------------------------------------------------
CREATE TABLE credit_hold (
    id               bigserial PRIMARY KEY,
    hold_no          text NOT NULL UNIQUE,
    user_id          uuid NOT NULL REFERENCES users (id),
    task_no          text NOT NULL,
    amount           bigint NOT NULL CHECK (amount > 0),
    settled_amount   bigint NOT NULL DEFAULT 0 CHECK (settled_amount >= 0),
    returned_amount  bigint NOT NULL DEFAULT 0 CHECK (returned_amount >= 0),
    quoted_charge    bigint CHECK (quoted_charge IS NULL OR quoted_charge >= 0),
    quoted_refund    bigint CHECK (quoted_refund IS NULL OR quoted_refund >= 0),
    status           text NOT NULL DEFAULT 'open'
                     CHECK (status IN ('open', 'settled', 'released')),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ux_credit_hold_task UNIQUE (user_id, task_no),
    CONSTRAINT chk_hold_split CHECK (settled_amount + returned_amount <= amount)
);

CREATE INDEX ix_credit_hold_open ON credit_hold (status, created_at);

CREATE TABLE hold_lot (
    id         bigserial PRIMARY KEY,
    hold_id    bigint NOT NULL REFERENCES credit_hold (id) ON DELETE CASCADE,
    hold_no    text NOT NULL,
    lot_id     bigint NOT NULL REFERENCES credit_lot (id),
    amount     bigint NOT NULL CHECK (amount > 0),
    status     text NOT NULL DEFAULT 'open'
               CHECK (status IN ('open', 'settled', 'released')),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ux_hold_lot UNIQUE (hold_no, lot_id)
);

CREATE INDEX ix_hold_lot_lot ON hold_lot (lot_id);
CREATE INDEX ix_hold_lot_open ON hold_lot (status);

-- ---------------------------------------------------------------------------
-- 退款：退款单 + 分摊明细（ADR-016：按批次折算实付，多笔充值逐条算）
-- ---------------------------------------------------------------------------
CREATE TABLE refund_order (
    id            uuid PRIMARY KEY,
    refund_no     text NOT NULL UNIQUE,
    order_no      text NOT NULL,
    user_id       uuid NOT NULL REFERENCES users (id),
    country_code  char(2) NOT NULL REFERENCES country_region (country_code),
    credits       bigint NOT NULL CHECK (credits > 0),
    amount        numeric(12, 2) NOT NULL CHECK (amount >= 0),
    currency      char(3) NOT NULL,
    credit_txn_id bigint REFERENCES credit_txn (id),
    status        text NOT NULL DEFAULT 'completed'
                  CHECK (status IN ('completed', 'failed')),
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX ix_refund_order_user ON refund_order (user_id, created_at DESC);

CREATE TABLE refund_allocation (
    id         bigserial PRIMARY KEY,
    refund_id  uuid NOT NULL REFERENCES refund_order (id) ON DELETE CASCADE,
    lot_id     bigint NOT NULL REFERENCES credit_lot (id),
    credits    bigint NOT NULL CHECK (credits > 0),
    unit_cost  numeric(12, 6) NOT NULL CHECK (unit_cost >= 0),
    amount     numeric(12, 2) NOT NULL CHECK (amount >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ux_refund_allocation UNIQUE (refund_id, lot_id)
);

CREATE INDEX ix_refund_allocation_lot ON refund_allocation (lot_id);

-- ---------------------------------------------------------------------------
-- 请求层幂等：只缓存业务结果，不缓存 playToken（§4.5 / §4.6）
-- ---------------------------------------------------------------------------
CREATE TABLE idempotency_record (
    id           bigserial PRIMARY KEY,
    user_id      uuid NOT NULL,
    idem_key     text NOT NULL,
    operation    text NOT NULL,
    request_hash text NOT NULL,
    response     jsonb NOT NULL DEFAULT '{}'::jsonb,
    txn_no       text,
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    CONSTRAINT ux_idempotency_key UNIQUE (user_id, idem_key)
);

CREATE INDEX ix_idempotency_expires ON idempotency_record (expires_at);

-- ---------------------------------------------------------------------------
-- 事务性发件箱：业务事实与事件同事务落库，worker 侧按 event_id 去重投递
-- ---------------------------------------------------------------------------
CREATE TABLE outbox_event (
    id              uuid PRIMARY KEY,
    type            text NOT NULL,
    schema_version  integer NOT NULL DEFAULT 1,
    aggregate_type  text NOT NULL,
    aggregate_id    text NOT NULL,
    payload         jsonb NOT NULL DEFAULT '{}'::jsonb,
    status          text NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'dispatched', 'failed')),
    attempts        integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    dispatched_at   timestamptz
);

CREATE INDEX ix_outbox_dispatch ON outbox_event (status, next_attempt_at)
    WHERE status IN ('pending', 'failed');

-- ---------------------------------------------------------------------------
-- 播放令牌流水：只记 jti 与元数据，不存 token 本体（ADR-017）
-- ---------------------------------------------------------------------------
CREATE TABLE playback_token (
    jti         text PRIMARY KEY,
    subject     text NOT NULL,
    episode_id  uuid NOT NULL REFERENCES episode (id),
    region      char(2) NOT NULL REFERENCES country_region (country_code),
    scope       text NOT NULL CHECK (scope IN ('guest_free', 'registered_free', 'unlocked')),
    ent_id      uuid REFERENCES unlock_entitlement (id),
    issued_at   timestamptz NOT NULL,
    expires_at  timestamptz NOT NULL,
    revoked_at  timestamptz
);

CREATE INDEX ix_playback_token_subject ON playback_token (subject, issued_at DESC);
