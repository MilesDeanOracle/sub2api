//go:build unit

package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigration275AddsIQTestRunAccount(t *testing.T) {
	content, err := FS.ReadFile("275_iq_test_run_account.sql")
	require.NoError(t, err)
	sql := string(content)
	require.Contains(t, sql, "ALTER TABLE iq_test_runs")
	require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS account_id")
	require.NotContains(t, strings.ToUpper(sql), "ALTER TABLE API_KEYS")
}

func TestMigration276AddsIQTestRunAccountDegraded(t *testing.T) {
	content, err := FS.ReadFile("276_iq_test_run_account_degraded.sql")
	require.NoError(t, err)
	sql := string(content)
	require.Contains(t, sql, "ALTER TABLE iq_test_runs")
	require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS account_degraded")
	require.NotContains(t, strings.ToUpper(sql), "ALTER TABLE API_KEYS")
}

func TestMigration277AddsIQTestRetryConfig(t *testing.T) {
	content, err := FS.ReadFile("277_iq_test_retry_config.sql")
	require.NoError(t, err)
	sql := string(content)
	require.Contains(t, sql, "ALTER TABLE iq_test_config")
	require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS max_retries")
	require.Contains(t, sql, "ALTER TABLE iq_test_runs")
	require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS retry_count")
	upper := strings.ToUpper(sql)
	require.NotContains(t, upper, "ALTER TABLE API_KEYS")
	require.NotContains(t, upper, "ALTER TABLE SETTINGS")
}

func TestMigration278ClearsLegacyIQTestDegradedMarks(t *testing.T) {
	content, err := FS.ReadFile("278_iq_test_degrade_per_run.sql")
	require.NoError(t, err)
	sql := string(content)
	require.Contains(t, sql, "UPDATE iq_test_runs")
	require.Contains(t, sql, "account_degraded=false")
	upper := strings.ToUpper(sql)
	require.NotContains(t, upper, "ALTER TABLE API_KEYS")
	require.NotContains(t, upper, "ALTER TABLE SETTINGS")
}
