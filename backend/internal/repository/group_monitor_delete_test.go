package repository

import (
	"errors"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGroupMonitorDeletionTransaction(t *testing.T) {
	for _, tc := range []struct {
		name                                              string
		cascade, guarded, nonEmpty, failDelete, failGroup bool
	}{
		{name: "legacy"},
		{name: "all monitors", cascade: true},
		{name: "empty group", cascade: true, guarded: true},
		{name: "nonempty group", cascade: true, guarded: true, nonEmpty: true},
		{name: "monitor deletion fails", cascade: true, failDelete: true},
		{name: "group deletion fails", cascade: true, failGroup: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
			repo := newGroupRepositoryWithSQL(client, nil)
			var stopped []int64
			repo.unscheduleMonitor = func(id int64) { stopped = append(stopped, id) }
			ctx := t.Context()
			if tc.cascade {
				ctx = service.WithGroupMonitorDeletion(ctx)
			}
			failure := errors.New("write failed")
			mock.ExpectBegin()
			mock.ExpectQuery("SELECT id, subscription_type, name FROM groups .* FOR UPDATE").WithArgs(7).
				WillReturnRows(sqlmock.NewRows([]string{"id", "subscription_type", "name"}).AddRow(7, "standard", " GPT池 "))
			if tc.guarded {
				mock.ExpectQuery("SELECT EXISTS .* FROM account_groups").WithArgs(7).
					WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(tc.nonEmpty))
			}
			if !tc.nonEmpty {
				for _, query := range []string{"DELETE FROM user_allowed_groups", "DELETE FROM account_groups", "UPDATE composite_model_routes"} {
					mock.ExpectExec(query).WithArgs(7).WillReturnResult(sqlmock.NewResult(0, 0))
				}
				if tc.cascade {
					deletion := mock.ExpectQuery(`WITH removed AS .*DELETE FROM channel_monitors WHERE btrim\(group_name, \$2\) = \$1 RETURNING id`).
						WithArgs("GPT池", sqlmock.AnyArg())
					if tc.failDelete {
						deletion.WillReturnError(failure)
					} else {
						deletion.WillReturnRows(sqlmock.NewRows([]string{"ids"}).AddRow("{11,12}"))
					}
				}
				if !tc.failDelete {
					groupDelete := mock.ExpectExec(`(UPDATE|DELETE FROM) "groups"`)
					if tc.failGroup {
						groupDelete.WillReturnError(failure)
					} else {
						groupDelete.WillReturnResult(sqlmock.NewResult(0, 1))
						mock.ExpectQuery("SELECT value FROM settings").WillReturnRows(sqlmock.NewRows([]string{"value"}))
					}
				}
			}
			if tc.nonEmpty || tc.failGroup || tc.failDelete {
				mock.ExpectRollback()
			} else {
				mock.ExpectCommit()
			}
			if tc.guarded {
				_, err = repo.DeleteCascadeIfEmpty(ctx, 7)
			} else {
				_, err = repo.DeleteCascade(ctx, 7)
			}
			switch {
			case tc.nonEmpty:
				require.ErrorIs(t, err, service.ErrGroupNotEmpty)
			case tc.failGroup || tc.failDelete:
				require.ErrorIs(t, err, failure)
			default:
				require.NoError(t, err)
			}
			if err == nil && tc.cascade {
				require.Equal(t, []int64{11, 12}, stopped)
			} else {
				require.Empty(t, stopped)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
