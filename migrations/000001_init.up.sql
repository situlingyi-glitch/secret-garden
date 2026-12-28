-- 000001_init.up.sql
-- 神秘花园 Secret Garden · 初始 schema（骨架版）
-- 范围：仅建表与约束，不含业务逻辑、种子数据与分区。表清单对齐架构 v1.10 §3.3 的
-- 最小可用子集；credit_account / recharge_order / refund_order / content_contract 等
-- 表在对应模块实现时按 expand 方式补充。
--
-- 约定（架构 §3.1）：
--   * 金额 numeric(12,2)，积分 bigint，禁止 float；
--   * 时间一律 timestamptz，服务端 UTC 存储；
--   * 主键 uuid 由应用生成 UUIDv7，DEFAULT gen_random_uuid() 仅用于本地手工插入；
--   * 所有业务表带 country_code（country_region 为全局档案表）；
--   * 账本与审核日志只追加，不物理删除。

-- ---------------------------------------------------------------------------
-- 地区档案：一国一 region，国家有配置就用，没有走全局默认
-- ---------------------------------------------------------------------------
CREATE TABLE country_region (
    country_code        char(2) PRIMARY KEY,
    currency            char(3) NOT NULL,
    tax_mode            text NOT NULL DEFAULT 'exclusive'
                        CHECK (tax_mode IN ('inclusive', 'exclusive')),
    tax_rate            numeric(5, 4) NOT NULL DEFAULT 0
                        CHECK (tax_rate >= 0 AND tax_rate <= 1),
    rounding_rule       text NOT NULL DEFAULT 'none',
    serving_region      text NOT NULL DEFAULT 'global',
    payment_channels    jsonb NOT NULL DEFAULT '[]'::jsonb,
    guest_free_episodes integer NOT NULL DEFAULT 3 CHECK (guest_free_episodes >= 0),
    age_policy          jsonb NOT NULL DEFAULT '{}'::jsonb,
    subdivision_enabled boolean NOT NULL DEFAULT false,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_region_channels_is_array
        CHECK (jsonb_typeof(payment_channels) = 'array'),
    -- 支付渠道硬隔离：CN 白名单不得包含 crypto（DDL 级兜底）
    CONSTRAINT chk_region_cn_no_crypto
        CHECK (country_code <> 'CN' OR NOT (payment_channels @> '["crypto"]'::jsonb))
);

-- ---------------------------------------------------------------------------
-- 用户主表
-- ---------------------------------------------------------------------------
CREATE TABLE users (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email            text,
    phone            text,
    country_code     char(2) NOT NULL REFERENCES country_region (country_code),
    locale           text NOT NULL DEFAULT 'en-US',
    currency_display char(3) NOT NULL DEFAULT 'USD',
    risk_level       text NOT NULL DEFAULT 'low'
                     CHECK (risk_level IN ('low', 'medium', 'high')),
    status           text NOT NULL DEFAULT 'active'
                     CHECK (status IN ('pending', 'active', 'banned', 'deleted')),
    version          integer NOT NULL DEFAULT 0,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    deleted_at       timestamptz
);

CREATE UNIQUE INDEX ux_users_email_lower ON users (lower(email))
    WHERE email IS NOT NULL AND deleted_at IS NULL;
CREATE UNIQUE INDEX ux_users_phone ON users (phone)
    WHERE phone IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX ix_users_country_status ON users (country_code, status);

-- ---------------------------------------------------------------------------
-- 内容：剧与集（多语言元数据、合同、转码产物在后续迁移补充）
-- ---------------------------------------------------------------------------
CREATE TABLE drama (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug           text NOT NULL UNIQUE,
    contract_id    uuid, -- 预留：content_contract 落地后补外键
    country_code   char(2) REFERENCES country_region (country_code),
    category       text,
    title          text NOT NULL,
    synopsis       text,
    total_episodes integer NOT NULL DEFAULT 0 CHECK (total_episodes >= 0),
    age_rating     text,
    status         text NOT NULL DEFAULT 'draft'
                   CHECK (status IN ('draft', 'published', 'archived')),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    deleted_at     timestamptz
);

CREATE INDEX ix_drama_status_created ON drama (status, created_at DESC);
CREATE INDEX ix_drama_country ON drama (country_code, status);

CREATE TABLE episode (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    drama_id       uuid NOT NULL REFERENCES drama (id) ON DELETE CASCADE,
    ep_no          integer NOT NULL CHECK (ep_no > 0),
    title          text,
    duration_ms    integer CHECK (duration_ms IS NULL OR duration_ms >= 0),
    video_asset_id uuid, -- 预留：video_asset
    status         text NOT NULL DEFAULT 'draft'
                   CHECK (status IN ('draft', 'processing', 'published', 'archived')),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ux_episode_drama_ep_no UNIQUE (drama_id, ep_no)
);

CREATE INDEX ix_episode_drama_status ON episode (drama_id, status, ep_no);

-- ---------------------------------------------------------------------------
-- 账本：批次 / 凭证头 / 分录
-- ---------------------------------------------------------------------------
CREATE TABLE credit_lot (
    id               bigserial PRIMARY KEY,
    lot_no           text NOT NULL UNIQUE,
    user_id          uuid NOT NULL REFERENCES users (id),
    country_code     char(2) NOT NULL REFERENCES country_region (country_code),
    bucket           text NOT NULL CHECK (bucket IN ('purchased', 'gift')),
    source           text NOT NULL
                     CHECK (source IN ('recharge', 'gift_register', 'gift_invite',
                                       'gift_campaign', 'compensation', 'adjust')),
    source_ref       text,
    fund_source      text NOT NULL
                     CHECK (fund_source IN ('paid', 'gift', 'promo', 'compensation')),
    paid_amount      numeric(12, 2) NOT NULL DEFAULT 0 CHECK (paid_amount >= 0),
    currency         char(3) NOT NULL DEFAULT 'USD',
    unit_cost        numeric(12, 6) NOT NULL DEFAULT 0 CHECK (unit_cost >= 0),
    granted_amount   bigint NOT NULL CHECK (granted_amount > 0),
    remaining_amount bigint NOT NULL CHECK (remaining_amount >= 0),
    frozen_amount    bigint NOT NULL DEFAULT 0 CHECK (frozen_amount >= 0),
    expires_at       timestamptz,
    status           text NOT NULL DEFAULT 'active'
                     CHECK (status IN ('active', 'depleted', 'expired', 'revoked')),
    version          integer NOT NULL DEFAULT 0,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    -- I2 批次守恒的最小约束
    CONSTRAINT chk_lot_conservation CHECK (remaining_amount + frozen_amount <= granted_amount),
    -- purchased 批次不过期；赠予类按规则 30/90 天
    CONSTRAINT chk_lot_purchased_no_expiry CHECK (bucket <> 'purchased' OR expires_at IS NULL),
    -- 非付费批次不得记录实付金额（退款与分账只看 paid）
    CONSTRAINT chk_lot_gift_no_paid CHECK (fund_source = 'paid' OR paid_amount = 0)
);

-- FEFO 扣减顺序：expires_at 升序（NULL 最后）→ gift 优先 → created_at → id
CREATE INDEX ix_lot_fefo ON credit_lot (user_id, status, expires_at NULLS LAST, bucket, created_at);
CREATE INDEX ix_lot_fund_source ON credit_lot (fund_source, status);
CREATE INDEX ix_lot_user_remaining ON credit_lot (user_id, remaining_amount);

CREATE TABLE credit_txn (
    id                   bigserial PRIMARY KEY,
    txn_no               text NOT NULL UNIQUE,
    user_id              uuid REFERENCES users (id),
    country_code         char(2) NOT NULL REFERENCES country_region (country_code),
    scene                text NOT NULL
                         CHECK (scene IN ('unlock_episode', 'unlock_series', 'series_extension',
                                          'ai_image', 'ai_video', 'recharge',
                                          'gift_register', 'gift_invite', 'gift_campaign',
                                          'refund', 'compensation', 'gift_expire',
                                          'freeze', 'unfreeze', 'settle')),
    fund_source          text NOT NULL DEFAULT 'paid'
                         CHECK (fund_source IN ('paid', 'gift', 'promo', 'compensation', 'mixed')),
    amount               bigint NOT NULL CHECK (amount >= 0),
    biz_ref              text,
    drama_id             uuid REFERENCES drama (id),
    episode_id           uuid REFERENCES episode (id),
    contract_id          uuid,
    settlement_base      numeric(12, 2) NOT NULL DEFAULT 0 CHECK (settlement_base >= 0),
    share_ratio_snapshot numeric(5, 4)
                         CHECK (share_ratio_snapshot IS NULL
                                OR (share_ratio_snapshot >= 0 AND share_ratio_snapshot <= 1)),
    idem_key             text NOT NULL UNIQUE,
    created_at           timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX ix_txn_user_created ON credit_txn (user_id, created_at DESC);
CREATE INDEX ix_txn_country_scene ON credit_txn (country_code, scene, created_at);
CREATE INDEX ix_txn_drama ON credit_txn (drama_id, created_at);

CREATE TABLE credit_entry (
    id              bigserial PRIMARY KEY,
    txn_id          bigint NOT NULL REFERENCES credit_txn (id),
    account_code    text NOT NULL, -- user:{id}:purchased / revenue:unlock 等科目
    direction       text NOT NULL CHECK (direction IN ('debit', 'credit')),
    amount          bigint NOT NULL CHECK (amount > 0),
    lot_id          bigint REFERENCES credit_lot (id),
    paid_amount     numeric(12, 2) NOT NULL DEFAULT 0 CHECK (paid_amount >= 0),
    settlement_base numeric(12, 2) NOT NULL DEFAULT 0 CHECK (settlement_base >= 0),
    balance_after   bigint,
    created_at      timestamptz NOT NULL DEFAULT now(),
    -- I5 可追溯：用户侧分录必须能回溯到批次
    CONSTRAINT chk_entry_user_side_lot
        CHECK (account_code NOT LIKE 'user:%' OR lot_id IS NOT NULL)
);

CREATE INDEX ix_entry_txn ON credit_entry (txn_id);
CREATE INDEX ix_entry_account_created ON credit_entry (account_code, created_at DESC);
CREATE INDEX ix_entry_lot ON credit_entry (lot_id);

-- ---------------------------------------------------------------------------
-- 解锁权益：单集一行；整剧与补购一律新建区间行，起始集唯一
-- ---------------------------------------------------------------------------
CREATE TABLE unlock_entitlement (
    id                      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id                 uuid NOT NULL REFERENCES users (id),
    drama_id                uuid NOT NULL REFERENCES drama (id),
    episode_id              uuid REFERENCES episode (id),
    scope                   text NOT NULL CHECK (scope IN ('episode', 'series', 'series_extension')),
    country_code            char(2) NOT NULL REFERENCES country_region (country_code),
    covered_from_ep_no      integer CHECK (covered_from_ep_no IS NULL OR covered_from_ep_no > 0),
    covered_through_ep_no   integer CHECK (covered_through_ep_no IS NULL OR covered_through_ep_no > 0),
    coverage_snapshot_total integer,
    covers_future           boolean NOT NULL DEFAULT false,
    contract_id             uuid,
    credit_txn_id           bigint REFERENCES credit_txn (id),
    status                  text NOT NULL DEFAULT 'active'
                            CHECK (status IN ('active', 'revoked', 'expired')),
    granted_at              timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_ent_scope_shape
        CHECK (
            (scope = 'episode'
                AND episode_id IS NOT NULL
                AND covered_from_ep_no IS NULL
                AND covered_through_ep_no IS NULL)
            OR
            (scope IN ('series', 'series_extension')
                AND episode_id IS NULL
                AND covered_from_ep_no IS NOT NULL
                AND covered_through_ep_no IS NOT NULL
                AND covered_through_ep_no >= covered_from_ep_no)
        )
);

-- 单集权益唯一：同一用户同一集只允许一条
CREATE UNIQUE INDEX ux_ent_episode ON unlock_entitlement (user_id, drama_id, episode_id)
    WHERE episode_id IS NOT NULL;
-- 区间权益：同一部剧允许多行（整剧 + 多次补购），以起始集为幂等键
CREATE UNIQUE INDEX ux_ent_series ON unlock_entitlement (user_id, drama_id, covered_from_ep_no)
    WHERE episode_id IS NULL;
CREATE INDEX ix_ent_drama_granted ON unlock_entitlement (drama_id, granted_at);
CREATE INDEX ix_ent_user_drama ON unlock_entitlement (user_id, drama_id, status);

-- ---------------------------------------------------------------------------
-- 支付渠道流水（订单表在 commerce 模块落地时补充）
-- ---------------------------------------------------------------------------
CREATE TABLE payment_transaction (
    id               bigserial PRIMARY KEY,
    order_no         text NOT NULL,
    user_id          uuid REFERENCES users (id),
    country_code     char(2) NOT NULL REFERENCES country_region (country_code),
    channel          text NOT NULL
                     CHECK (channel IN ('stripe', 'paypal', 'cn-psp', 'crypto', 'mock')),
    channel_txn_id   text NOT NULL,
    amount           numeric(12, 2) NOT NULL CHECK (amount >= 0),
    currency         char(3) NOT NULL,
    status           text NOT NULL DEFAULT 'pending'
                     CHECK (status IN ('pending', 'succeeded', 'failed', 'refunded')),
    psp_jurisdiction text,
    raw_payload      jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    -- 回调幂等：渠道流水号在渠道内唯一
    CONSTRAINT ux_payment_channel_txn UNIQUE (channel, channel_txn_id),
    -- 支付硬隔离：CN 订单不得落在 crypto 渠道
    CONSTRAINT chk_payment_cn_no_crypto CHECK (NOT (country_code = 'CN' AND channel = 'crypto'))
);

CREATE INDEX ix_payment_order ON payment_transaction (order_no);
CREATE INDEX ix_payment_status_created ON payment_transaction (status, created_at);

-- ---------------------------------------------------------------------------
-- 版权分账：结算单头 / 当期明细 / 退款冲减
-- 硬约束：settlement_line.amount_usd >= 0；settlement_adjustment.amount_usd <= 0
-- ---------------------------------------------------------------------------
CREATE TABLE settlement_statement (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    statement_no         text NOT NULL UNIQUE,
    contract_id          uuid NOT NULL,
    country_code         char(2) NOT NULL REFERENCES country_region (country_code),
    period_start         date NOT NULL,
    period_end           date NOT NULL,
    share_ratio_snapshot numeric(5, 4) NOT NULL DEFAULT 0.5
                         CHECK (share_ratio_snapshot >= 0 AND share_ratio_snapshot <= 1),
    current_amount_usd   numeric(14, 2) NOT NULL DEFAULT 0 CHECK (current_amount_usd >= 0),
    carry_adjustment_usd numeric(14, 2) NOT NULL DEFAULT 0 CHECK (carry_adjustment_usd <= 0),
    payable_usd          numeric(14, 2) NOT NULL DEFAULT 0,
    status               text NOT NULL DEFAULT 'pending'
                         CHECK (status IN ('pending', 'reviewing', 'confirmed',
                                           'paying', 'paid', 'disputed')),
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    -- 一国一合同一期间一单
    CONSTRAINT ux_settlement_period UNIQUE (contract_id, country_code, period_start),
    CONSTRAINT chk_settlement_period CHECK (period_end > period_start),
    -- 应付 = 当期 + 冲减，两笔金额并列不合并
    CONSTRAINT chk_settlement_payable
        CHECK (payable_usd = current_amount_usd + carry_adjustment_usd)
);

CREATE TABLE settlement_line (
    id                   bigserial PRIMARY KEY,
    statement_id         uuid NOT NULL REFERENCES settlement_statement (id) ON DELETE CASCADE,
    drama_id             uuid REFERENCES drama (id),
    fund_source          text NOT NULL
                         CHECK (fund_source IN ('paid', 'gift', 'promo', 'compensation')),
    unlock_count         integer NOT NULL DEFAULT 0 CHECK (unlock_count >= 0),
    credits              bigint NOT NULL DEFAULT 0 CHECK (credits >= 0),
    shareable_credits    bigint NOT NULL DEFAULT 0 CHECK (shareable_credits >= 0),
    settlement_base_usd  numeric(14, 2) NOT NULL DEFAULT 0 CHECK (settlement_base_usd >= 0),
    amount_usd           numeric(14, 2) NOT NULL DEFAULT 0 CHECK (amount_usd >= 0),
    share_ratio_snapshot numeric(5, 4) NOT NULL DEFAULT 0.5
                         CHECK (share_ratio_snapshot >= 0 AND share_ratio_snapshot <= 1),
    created_at           timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ux_settlement_line_statement_drama_fund UNIQUE (statement_id, drama_id, fund_source)
);

CREATE INDEX ix_settlement_line_statement ON settlement_line (statement_id);

CREATE TABLE settlement_adjustment (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    refund_id            uuid NOT NULL, -- 预留：refund_order
    txn_id               bigint NOT NULL REFERENCES credit_txn (id),
    contract_id          uuid NOT NULL,
    country_code         char(2) NOT NULL REFERENCES country_region (country_code),
    settlement_base_usd  numeric(14, 2) NOT NULL CHECK (settlement_base_usd >= 0),
    share_ratio_snapshot numeric(5, 4) NOT NULL
                         CHECK (share_ratio_snapshot >= 0 AND share_ratio_snapshot <= 1),
    amount_usd           numeric(14, 2) NOT NULL CHECK (amount_usd <= 0),
    settle_period        date NOT NULL, -- 退款月份 + 1 个月，并入下一期
    status               text NOT NULL DEFAULT 'pending'
                         CHECK (status IN ('pending', 'settled', 'disputed')),
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    -- 同一退款对同一凭证只冲减一次
    CONSTRAINT ux_settlement_adjustment_refund_txn UNIQUE (refund_id, txn_id)
);

CREATE INDEX ix_settlement_adjustment_period ON settlement_adjustment (settle_period, status);
