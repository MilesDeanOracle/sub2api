-- Make the rebate conversion threshold configurable per rule.
ALTER TABLE affiliate_rebate_conversion_rules
    ADD COLUMN IF NOT EXISTS threshold_amount DECIMAL(20,8) NOT NULL DEFAULT 10.00000000;

COMMENT ON COLUMN affiliate_rebate_conversion_rules.threshold_amount IS '折算门槛金额（计返利基数达到该值才参与折算，默认 10）';
