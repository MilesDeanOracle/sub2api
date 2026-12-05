package repository

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
)

// prepareActivityMigration owns activity-specific migration compatibility.
// This fork only supports fresh installations: the retired trigger-based
// lineage is never executed, and the legacy bridge/conversion migrations have
// been removed. Keeping the retired-file guard here leaves the generic runner
// independent of the activity schema.
func prepareActivityMigration(_ context.Context, _ *sql.Conn, name string) (skip bool, err error) {
	// Retired files remain embedded for checksum validation, not execution.
	if retiredActivityMigration(name) {
		return true, nil
	}
	return false, nil
}

func configureActivityMigrationTx(ctx context.Context, tx *sql.Tx, name string) error {
	if name != "268_activity_atomic_billing.sql" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `SET LOCAL lock_timeout='5s'`)
	return err
}

func retiredActivityMigration(name string) bool {
	switch name {
	case "257_activity_rewards.sql",
		"258_activity_checkin_min_spend.sql",
		"259_consumption_rewards.sql",
		"260_consumption_refund_lock_order.sql",
		"261_consumption_batch_rounding.sql",
		"262_activity_production_hardening.sql",
		"263_activity_audiences.sql":
		return true
	default:
		return false
	}
}

// repairAppliedActivityMigration records late activity migrations that are
// already reflected in the schema but lost their schema_migrations row (for
// example after restoring a dump created by an external tool that omitted the
// bookkeeping table). Every object created by the migration must exist before
// it is considered applied, so a partially applied migration is never skipped.
func repairAppliedActivityMigration(ctx context.Context, db migrationConnection, name, checksum string) (bool, error) {
	checks := activityMigrationPresenceChecks(name)
	if len(checks) == 0 {
		return false, nil
	}
	for _, query := range checks {
		var present bool
		if err := db.QueryRowContext(ctx, query).Scan(&present); err != nil {
			return false, fmt.Errorf("check existing migration %s: %w", name, err)
		}
		if !present {
			return false, nil
		}
	}
	result, err := db.ExecContext(ctx, `
		INSERT INTO schema_migrations (filename, checksum)
		VALUES ($1, $2)
		ON CONFLICT (filename) DO NOTHING
	`, name, checksum)
	if err != nil {
		return false, fmt.Errorf("record existing migration %s: %w", name, err)
	}
	if affected, err := result.RowsAffected(); err == nil && affected > 0 {
		slog.Warn("recorded existing activity migration without re-running it", "migration", name)
	}
	return true, nil
}

func activityMigrationPresenceChecks(name string) []string {
	switch name {
	case "268_activity_atomic_billing.sql":
		return []string{
			`SELECT to_regclass('activity_billing_event_seq') IS NOT NULL`,
			`SELECT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='activity_usage_events' AND column_name='billing_recorded')`,
			`SELECT to_regclass('uq_activity_billing_request') IS NOT NULL`,
			`SELECT to_regclass('activity_usage_ingested') IS NOT NULL`,
			`SELECT to_regclass('activity_billing_holds') IS NOT NULL`,
			`SELECT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='activity_worker_status' AND column_name='usage_reconcile_id')`,
			`SELECT to_regclass('activity_billing_config') IS NOT NULL`,
			`SELECT EXISTS(SELECT 1 FROM activity_billing_config WHERE id=1)`,
		}
	case "269_activity_reward_moments.sql":
		return []string{
			`SELECT to_regclass('activity_reward_moments_config') IS NOT NULL`,
			`SELECT EXISTS(SELECT 1 FROM activity_reward_moments_config WHERE id=1)`,
			`SELECT to_regclass('activity_reward_sharing') IS NOT NULL`,
			`SELECT to_regclass('activity_reward_moments') IS NOT NULL`,
			`SELECT to_regclass('idx_activity_moments_recent') IS NOT NULL`,
			`SELECT to_regclass('idx_activity_moments_user') IS NOT NULL`,
			`SELECT to_regprocedure('activity_project_reward_moment()') IS NOT NULL`,
			`SELECT to_regprocedure('activity_remove_revoked_moment()') IS NOT NULL`,
			`SELECT EXISTS(SELECT 1 FROM pg_trigger WHERE tgname='activity_project_reward_moment_trigger' AND NOT tgisinternal)`,
			`SELECT EXISTS(SELECT 1 FROM pg_trigger WHERE tgname='activity_remove_lottery_moment_trigger' AND NOT tgisinternal)`,
			`SELECT EXISTS(SELECT 1 FROM pg_trigger WHERE tgname='activity_remove_consumption_moment_trigger' AND NOT tgisinternal)`,
		}
	default:
		return nil
	}
}
