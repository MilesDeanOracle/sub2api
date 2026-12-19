//go:build unit

package migrations

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigration274CreatesIQTestTables(t *testing.T) {
	content, err := FS.ReadFile("274_iq_test.sql")
	require.NoError(t, err)

	sql := string(content)
	for _, table := range []string{
		"CREATE TABLE IF NOT EXISTS iq_test_config",
		"CREATE TABLE IF NOT EXISTS iq_test_targets",
		"CREATE TABLE IF NOT EXISTS iq_test_runs",
		"CREATE TABLE IF NOT EXISTS iq_test_artifacts",
	} {
		require.Contains(t, sql, table)
	}
	require.Contains(t, sql, "CHECK (id = 1)")
	require.Contains(t, sql, "trigger_key         VARCHAR(120) NOT NULL UNIQUE")
	require.Contains(t, sql, "INSERT INTO iq_test_config (id, prompt)")
	require.Contains(t, sql, "ON CONFLICT (id) DO NOTHING")
}

// TestMigration274OnlyTouchesIQTestTables enforces the hard constraint that the
// IQ test feature never alters existing tables and never writes to them.
func TestMigration274OnlyTouchesIQTestTables(t *testing.T) {
	content, err := FS.ReadFile("274_iq_test.sql")
	require.NoError(t, err)

	sql := string(content)
	upper := strings.ToUpper(sql)
	require.NotContains(t, upper, "ALTER TABLE")

	lines := strings.Split(sql, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "--") {
			continue
		}
		u := strings.ToUpper(line)
		if strings.HasPrefix(u, "INSERT INTO ") || strings.HasPrefix(u, "UPDATE ") {
			require.Contains(t, line, "iq_test_", "line touches an existing table: %s", line)
		}
	}

	indexRe := regexp.MustCompile(`(?i)CREATE\s+INDEX\s+.*\s+ON\s+([a-zA-Z0-9_]+)`)
	for _, match := range indexRe.FindAllStringSubmatch(sql, -1) {
		require.True(t, strings.HasPrefix(match[1], "iq_test_"), "index created on existing table %s", match[1])
	}
}
