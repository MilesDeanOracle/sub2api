-- Invite rebate conversion rules and logs.
-- Only new tables are added; existing tables and columns are unchanged.

CREATE TABLE IF NOT EXISTS affiliate_rebate_conversion_rules (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL DEFAULT true,
    conversion_percent DECIMAL(6,2) NOT NULL DEFAULT 10.00,
    probability_percent DECIMAL(5,2) NOT NULL DEFAULT 100.00,
    created_by BIGINT NULL,
    updated_by BIGINT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_affiliate_rebate_conversion_percent
        CHECK (conversion_percent >= 0 AND conversion_percent <= 100),
    CONSTRAINT chk_affiliate_rebate_conversion_probability
        CHECK (probability_percent >= 0 AND probability_percent <= 100)
);

COMMENT ON TABLE affiliate_rebate_conversion_rules IS '运营台邀请返利折算规则（每个邀请人最多一条）';
COMMENT ON COLUMN affiliate_rebate_conversion_rules.user_id IS '指定邀请人用户ID（规则对象）';
COMMENT ON COLUMN affiliate_rebate_conversion_rules.enabled IS '规则是否启用';
COMMENT ON COLUMN affiliate_rebate_conversion_rules.conversion_percent IS '折算系数百分比（0-100）';
COMMENT ON COLUMN affiliate_rebate_conversion_rules.probability_percent IS '综合折算概率百分比（0-100，每笔符合条件入账独立抽签）';
COMMENT ON COLUMN affiliate_rebate_conversion_rules.created_by IS '创建管理员用户ID';
COMMENT ON COLUMN affiliate_rebate_conversion_rules.updated_by IS '最近修改管理员用户ID';
COMMENT ON COLUMN affiliate_rebate_conversion_rules.created_at IS '创建时间';
COMMENT ON COLUMN affiliate_rebate_conversion_rules.updated_at IS '最近更新时间';

CREATE INDEX IF NOT EXISTS idx_affiliate_rebate_conversion_rules_updated_at
    ON affiliate_rebate_conversion_rules (updated_at DESC, user_id DESC);

CREATE TABLE IF NOT EXISTS affiliate_rebate_conversion_logs (
    id BIGSERIAL PRIMARY KEY,
    ledger_id BIGINT NOT NULL REFERENCES user_affiliate_ledger(id) ON DELETE CASCADE,
    inviter_user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    invitee_user_id BIGINT NULL REFERENCES users(id) ON DELETE SET NULL,
    source_type VARCHAR(32) NOT NULL,
    source_order_id BIGINT NULL REFERENCES payment_orders(id) ON DELETE SET NULL,
    source_ref_id BIGINT NULL,
    original_base_amount DECIMAL(20,8) NOT NULL,
    converted_base_amount DECIMAL(20,8) NOT NULL,
    conversion_percent DECIMAL(6,2) NOT NULL,
    probability_percent DECIMAL(5,2) NOT NULL,
    rebate_rate_percent DECIMAL(5,2) NOT NULL,
    rebate_amount DECIMAL(20,8) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

COMMENT ON TABLE affiliate_rebate_conversion_logs IS '运营台邀请返利折算日志（仅记录实际命中折算并成功入账的返利）';
COMMENT ON COLUMN affiliate_rebate_conversion_logs.ledger_id IS '对应 user_affiliate_ledger.accrue 流水ID';
COMMENT ON COLUMN affiliate_rebate_conversion_logs.inviter_user_id IS '规则用户（邀请人）用户ID';
COMMENT ON COLUMN affiliate_rebate_conversion_logs.invitee_user_id IS '被邀请人用户ID';
COMMENT ON COLUMN affiliate_rebate_conversion_logs.source_type IS '返利来源：payment_order|redeem_code|admin_balance';
COMMENT ON COLUMN affiliate_rebate_conversion_logs.source_order_id IS '支付订单ID（来源为支付订单时）';
COMMENT ON COLUMN affiliate_rebate_conversion_logs.source_ref_id IS '其他来源记录ID（如兑换码ID）';
COMMENT ON COLUMN affiliate_rebate_conversion_logs.original_base_amount IS '折算前计返利基数';
COMMENT ON COLUMN affiliate_rebate_conversion_logs.converted_base_amount IS '折算后计返利基数';
COMMENT ON COLUMN affiliate_rebate_conversion_logs.conversion_percent IS '本笔使用的折算系数快照';
COMMENT ON COLUMN affiliate_rebate_conversion_logs.probability_percent IS '本笔规则的综合折算概率快照';
COMMENT ON COLUMN affiliate_rebate_conversion_logs.rebate_rate_percent IS '本笔使用的返利比例快照';
COMMENT ON COLUMN affiliate_rebate_conversion_logs.rebate_amount IS '最终入账返利金额';
COMMENT ON COLUMN affiliate_rebate_conversion_logs.created_at IS '折算发生时间';

CREATE UNIQUE INDEX IF NOT EXISTS idx_affiliate_rebate_conversion_logs_ledger_id
    ON affiliate_rebate_conversion_logs (ledger_id);

CREATE INDEX IF NOT EXISTS idx_affiliate_rebate_conversion_logs_created_at
    ON affiliate_rebate_conversion_logs (created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_affiliate_rebate_conversion_logs_inviter
    ON affiliate_rebate_conversion_logs (inviter_user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_affiliate_rebate_conversion_logs_source_order
    ON affiliate_rebate_conversion_logs (source_order_id)
    WHERE source_order_id IS NOT NULL;
