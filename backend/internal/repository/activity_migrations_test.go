package repository

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestRepairAppliedActivityMigrationRecordsCompleteSchema(t *testing.T) {
	for _, name := range []string{"268_activity_atomic_billing.sql", "269_activity_reward_moments.sql"} {
		t.Run(name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()

			for range activityMigrationPresenceChecks(name) {
				mock.ExpectQuery(".*").
					WillReturnRows(sqlmock.NewRows([]string{"present"}).AddRow(true))
			}
			mock.ExpectExec("INSERT INTO schema_migrations").
				WithArgs(name, "checksum").
				WillReturnResult(sqlmock.NewResult(0, 1))

			repaired, err := repairAppliedActivityMigration(context.Background(), db, name, "checksum")
			require.NoError(t, err)
			require.True(t, repaired)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestRepairAppliedActivityMigrationLeavesPartialSchemaAlone(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	mock.ExpectQuery(".*").
		WillReturnRows(sqlmock.NewRows([]string{"present"}).AddRow(false))

	repaired, err := repairAppliedActivityMigration(
		context.Background(), db, "268_activity_atomic_billing.sql", "checksum",
	)
	require.NoError(t, err)
	require.False(t, repaired)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRepairAppliedActivityMigrationIgnoresOtherMigrations(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repaired, err := repairAppliedActivityMigration(
		context.Background(), db, "270_activity_admin_bypass.sql", "checksum",
	)
	require.NoError(t, err)
	require.False(t, repaired)
	require.NoError(t, mock.ExpectationsWereMet())
}
