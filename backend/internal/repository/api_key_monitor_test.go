package repository

import (
	"context"
	"errors"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestMonitorKeyReplacementRollsBackOnInsertFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	repo := &apiKeyRepository{client: client, sql: db}
	ctx := t.Context()
	failure := errors.New("insert failed")
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "users" .* FOR UPDATE`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectQuery(`SELECT .* FROM "api_keys" .* FOR UPDATE`).
		WithArgs(int64(1), "监控-A").
		WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "name", "status"}).AddRow(7, 1, "监控-A", "inactive"))
	mock.ExpectExec("UPDATE api_keys SET key =").WithArgs(sqlmock.AnyArg(), int64(7)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT COUNT.* FROM "api_keys"`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`INSERT INTO "api_keys"`).WillReturnError(failure)
	mock.ExpectRollback()
	err = repo.WithMonitorKeyLock(ctx, 1, "监控-A", func(txCtx context.Context, matches []service.APIKey) error {
		require.Len(t, matches, 1)
		require.NoError(t, repo.DeleteWithAudit(txCtx, matches[0].ID))
		_, err := repo.CountByUserID(txCtx, 1)
		require.NoError(t, err)
		return repo.Create(txCtx, &service.APIKey{UserID: 1, Name: "监控-A", Key: "test-value", Status: "active"})
	})
	require.ErrorIs(t, err, failure)
	require.NoError(t, mock.ExpectationsWereMet())
}
