//go:build unit

package migrations

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigration278AddsAffiliateRebateConversionTables(t *testing.T) {
	content, err := FS.ReadFile("278_affiliate_rebate_conversion.sql")
	require.NoError(t, err)
	sql := string(content)

	require.Contains(t, sql, "CREATE TABLE IF NOT EXISTS affiliate_rebate_conversion_rules")
	require.Contains(t, sql, "user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE")
	require.Contains(t, sql, "conversion_percent DECIMAL(6,2) NOT NULL DEFAULT 10.00")
	require.Contains(t, sql, "probability_percent DECIMAL(5,2) NOT NULL DEFAULT 100.00")
	require.Contains(t, sql, "CHECK (conversion_percent >= 0 AND conversion_percent <= 100)")
	require.Contains(t, sql, "CHECK (probability_percent >= 0 AND probability_percent <= 100)")

	require.Contains(t, sql, "CREATE TABLE IF NOT EXISTS affiliate_rebate_conversion_logs")
	require.Contains(t, sql, "ledger_id BIGINT NOT NULL REFERENCES user_affiliate_ledger(id) ON DELETE CASCADE")
	require.Contains(t, sql, "inviter_user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE")
	require.Contains(t, sql, "invitee_user_id BIGINT NULL REFERENCES users(id) ON DELETE SET NULL")
	require.Contains(t, sql, "source_type VARCHAR(32) NOT NULL")
	require.Contains(t, sql, "source_order_id BIGINT NULL REFERENCES payment_orders(id) ON DELETE SET NULL")
	require.Contains(t, sql, "original_base_amount DECIMAL(20,8) NOT NULL")
	require.Contains(t, sql, "converted_base_amount DECIMAL(20,8) NOT NULL")
	require.Contains(t, sql, "rebate_amount DECIMAL(20,8) NOT NULL")
	require.Contains(t, sql, "CREATE UNIQUE INDEX IF NOT EXISTS idx_affiliate_rebate_conversion_logs_ledger_id")
	require.Contains(t, sql, "CREATE INDEX IF NOT EXISTS idx_affiliate_rebate_conversion_logs_created_at")
	require.NotContains(t, sql, "ALTER TABLE users")
	require.NotContains(t, sql, "ALTER TABLE user_affiliates")
	require.NotContains(t, sql, "ALTER TABLE user_affiliate_ledger")
}

func TestMigration279AddsConfigurableConversionThreshold(t *testing.T) {
	content, err := FS.ReadFile("279_affiliate_rebate_conversion_threshold.sql")
	require.NoError(t, err)
	sql := string(content)

	require.Contains(t, sql, "ALTER TABLE affiliate_rebate_conversion_rules")
	require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS threshold_amount DECIMAL(20,8) NOT NULL DEFAULT 10.00000000")
	require.NotContains(t, sql, "ALTER TABLE users")
	require.NotContains(t, sql, "ALTER TABLE user_affiliates")
	require.NotContains(t, sql, "ALTER TABLE user_affiliate_ledger")
}
