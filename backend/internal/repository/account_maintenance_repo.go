package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type accountMaintenanceRepository struct {
	db *sql.DB
}

// NewAccountMaintenanceRepository creates the maintenance-run repository.
func NewAccountMaintenanceRepository(db *sql.DB) service.AccountMaintenanceRepository {
	return &accountMaintenanceRepository{db: db}
}

func (r *accountMaintenanceRepository) CreateQueuedRun(ctx context.Context, accountID int64, kind string) (int64, error) {
	if r == nil || r.db == nil {
		return 0, errors.New("account maintenance repository is not configured")
	}
	var id int64
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO account_maintenance_runs (account_id, kind, status, created_at, updated_at)
		VALUES ($1, $2, 'queued', NOW(), NOW())
		ON CONFLICT DO NOTHING
		RETURNING id
	`, accountID, kind).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, service.ErrAccountMaintenanceActive
	}
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (r *accountMaintenanceRepository) MarkRunRunning(ctx context.Context, runID int64) (bool, error) {
	if r == nil || r.db == nil {
		return false, errors.New("account maintenance repository is not configured")
	}
	result, err := r.db.ExecContext(ctx, `
		UPDATE account_maintenance_runs
		SET status = 'running',
		    started_at = COALESCE(started_at, NOW()),
		    updated_at = NOW()
		WHERE id = $1 AND status = 'queued'
	`, runID)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *accountMaintenanceRepository) UpdateRunProgress(ctx context.Context, runID int64, modelCount, successCount, failureCount, skippedCount int) error {
	if r == nil || r.db == nil {
		return errors.New("account maintenance repository is not configured")
	}
	_, err := r.db.ExecContext(ctx, `
		UPDATE account_maintenance_runs
		SET model_count = $2,
		    success_count = $3,
		    failure_count = $4,
		    skipped_count = $5,
		    updated_at = NOW()
		WHERE id = $1
	`, runID, modelCount, successCount, failureCount, skippedCount)
	return err
}

func (r *accountMaintenanceRepository) FinishRun(ctx context.Context, run *service.AccountMaintenanceRun) error {
	if r == nil || r.db == nil {
		return errors.New("account maintenance repository is not configured")
	}
	if run == nil || run.ID <= 0 {
		return errors.New("invalid account maintenance run")
	}
	results := run.Results
	if results == nil {
		results = []service.AccountMaintenanceModelResult{}
	}
	payload, err := json.Marshal(results)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
		UPDATE account_maintenance_runs
		SET status = $2,
		    model_count = $3,
		    success_count = $4,
		    failure_count = $5,
		    skipped_count = $6,
		    error_message = $7,
		    results = $8::jsonb,
		    finished_at = NOW(),
		    updated_at = NOW()
		WHERE id = $1
	`, run.ID, run.Status, run.ModelCount, run.SuccessCount, run.FailureCount, run.SkippedCount, run.ErrorMessage, string(payload))
	return err
}

func (r *accountMaintenanceRepository) FailQueuedRun(ctx context.Context, runID int64, errorMessage string) error {
	if r == nil || r.db == nil {
		return errors.New("account maintenance repository is not configured")
	}
	_, err := r.db.ExecContext(ctx, `
		UPDATE account_maintenance_runs
		SET status = 'failed',
		    error_message = $2,
		    finished_at = NOW(),
		    updated_at = NOW()
		WHERE id = $1 AND status = 'queued'
	`, runID, errorMessage)
	return err
}

func (r *accountMaintenanceRepository) MarkInterruptedRuns(ctx context.Context) error {
	if r == nil || r.db == nil {
		return errors.New("account maintenance repository is not configured")
	}
	_, err := r.db.ExecContext(ctx, `
		UPDATE account_maintenance_runs
		SET status = 'failed',
		    error_message = '服务重启，任务已中断',
		    finished_at = NOW(),
		    updated_at = NOW()
		WHERE status IN ('queued', 'running')
	`)
	return err
}

func (r *accountMaintenanceRepository) LatestRunsForAccounts(ctx context.Context, accountIDs []int64) (map[int64]map[string]*service.AccountMaintenanceRun, error) {
	out := make(map[int64]map[string]*service.AccountMaintenanceRun, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	if r == nil || r.db == nil {
		return nil, errors.New("account maintenance repository is not configured")
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT DISTINCT ON (account_id, kind)
		    id, account_id, kind, status, model_count, success_count, failure_count,
		    skipped_count, error_message, started_at, finished_at, created_at, updated_at
		FROM account_maintenance_runs
		WHERE account_id = ANY($1)
		ORDER BY account_id, kind, created_at DESC, id DESC
	`, pq.Array(accountIDs))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		run, err := scanAccountMaintenanceRun(rows)
		if err != nil {
			return nil, err
		}
		if out[run.AccountID] == nil {
			out[run.AccountID] = make(map[string]*service.AccountMaintenanceRun, 2)
		}
		out[run.AccountID][run.Kind] = run
	}
	return out, rows.Err()
}

func (r *accountMaintenanceRepository) LatestCompletedProbeRunsForAccounts(ctx context.Context, accountIDs []int64) (map[int64]*service.AccountMaintenanceRun, error) {
	out := make(map[int64]*service.AccountMaintenanceRun, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	if r == nil || r.db == nil {
		return nil, errors.New("account maintenance repository is not configured")
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT DISTINCT ON (account_id)
		    id, account_id, kind, status, model_count, success_count, failure_count,
		    skipped_count, error_message, results, started_at, finished_at, created_at, updated_at
		FROM account_maintenance_runs
		WHERE account_id = ANY($1)
		  AND kind = 'probe'
		  AND status IN ('success', 'partial', 'failed')
		ORDER BY account_id, created_at DESC, id DESC
	`, pq.Array(accountIDs))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		run, err := scanAccountMaintenanceRunWithResults(rows)
		if err != nil {
			return nil, err
		}
		out[run.AccountID] = run
	}
	return out, rows.Err()
}

// InsertFinishedRun records a run that has already ended, such as the model pull a
// probe performs first. It is written with its final status, so it never takes the
// account's single active-run slot.
func (r *accountMaintenanceRepository) InsertFinishedRun(ctx context.Context, run *service.AccountMaintenanceRun) error {
	if r == nil || r.db == nil {
		return errors.New("account maintenance repository is not configured")
	}
	return accountMaintenanceInsertFinishedRun(ctx, r.db, run)
}

// accountMaintenanceInsertFinishedRun is split out so tests can run it on an ent
// transaction, which offers the same ExecContext surface as *sql.DB.
func accountMaintenanceInsertFinishedRun(ctx context.Context, db sqlExecutor, run *service.AccountMaintenanceRun) error {
	if run == nil || run.AccountID <= 0 {
		return errors.New("invalid account maintenance run")
	}
	switch run.Status {
	case service.AccountMaintenanceStatusSuccess, service.AccountMaintenanceStatusPartial, service.AccountMaintenanceStatusFailed:
	default:
		return fmt.Errorf("account maintenance run status %q is not finished", run.Status)
	}
	results := "[]"
	if len(run.Results) > 0 {
		payload, err := json.Marshal(run.Results)
		if err != nil {
			return err
		}
		results = string(payload)
	}
	var startedAt, finishedAt any
	if run.StartedAt != nil {
		startedAt = *run.StartedAt
	}
	if run.FinishedAt != nil {
		finishedAt = *run.FinishedAt
	}
	createdAt := run.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now()
	}
	_, err := db.ExecContext(ctx, `
		INSERT INTO account_maintenance_runs
			(account_id, kind, status, model_count, success_count, failure_count, skipped_count,
			 error_message, results, started_at, finished_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10, $11, $12, NOW())
	`, run.AccountID, run.Kind, run.Status, run.ModelCount, run.SuccessCount, run.FailureCount,
		run.SkippedCount, run.ErrorMessage, results, startedAt, finishedAt, createdAt)
	return err
}

// AccountIDsByLatestProbeStatus returns the accounts whose most recent probe run
// ended with the given status. "Most recent" is ordered exactly like
// LatestRunsForAccounts, so the filter and the table's probe column always agree.
func (r *accountMaintenanceRepository) AccountIDsByLatestProbeStatus(ctx context.Context, status string) ([]int64, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("account maintenance repository is not configured")
	}
	return accountMaintenanceLatestProbeStatusIDs(ctx, r.db, status)
}

// accountMaintenanceLatestProbeStatusIDs is split out so tests can run it on an
// ent transaction, which offers the same ExecContext/QueryContext surface as *sql.DB.
func accountMaintenanceLatestProbeStatusIDs(ctx context.Context, db sqlExecutor, status string) ([]int64, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT account_id FROM (
			SELECT DISTINCT ON (account_id) account_id, status
			FROM account_maintenance_runs
			WHERE kind = $1
			ORDER BY account_id, created_at DESC, id DESC
		) latest
		WHERE status = $2
	`, service.AccountMaintenanceKindProbe, status)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *accountMaintenanceRepository) ProbeReportCounts(ctx context.Context, accountIDs []int64) (map[int64]int, error) {
	out := make(map[int64]int, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	if r == nil || r.db == nil {
		return nil, errors.New("account maintenance repository is not configured")
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT account_id, COUNT(*)
		FROM account_maintenance_runs
		WHERE account_id = ANY($1)
		  AND kind = 'probe'
		  AND status IN ('success', 'partial', 'failed')
		GROUP BY account_id
	`, pq.Array(accountIDs))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var accountID int64
		var count int
		if err := rows.Scan(&accountID, &count); err != nil {
			return nil, err
		}
		out[accountID] = count
	}
	return out, rows.Err()
}

func (r *accountMaintenanceRepository) ListCompletedProbeRuns(ctx context.Context, accountID int64, limit int) ([]*service.AccountMaintenanceRun, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("account maintenance repository is not configured")
	}
	if limit <= 0 {
		limit = 2
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, account_id, kind, status, model_count, success_count, failure_count,
		       skipped_count, error_message, started_at, finished_at, created_at, updated_at
		FROM account_maintenance_runs
		WHERE account_id = $1
		  AND kind = 'probe'
		  AND status IN ('success', 'partial', 'failed')
		ORDER BY created_at DESC, id DESC
		LIMIT $2
	`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	runs := make([]*service.AccountMaintenanceRun, 0, limit)
	for rows.Next() {
		run, err := scanAccountMaintenanceRun(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

func (r *accountMaintenanceRepository) GetRun(ctx context.Context, runID int64) (*service.AccountMaintenanceRun, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("account maintenance repository is not configured")
	}
	row := r.db.QueryRowContext(ctx, `
		SELECT id, account_id, kind, status, model_count, success_count, failure_count,
		       skipped_count, error_message, results, started_at, finished_at, created_at, updated_at
		FROM account_maintenance_runs
		WHERE id = $1
	`, runID)
	run, err := scanAccountMaintenanceRunWithResults(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return run, err
}

func (r *accountMaintenanceRepository) PruneCompletedRuns(ctx context.Context, accountID int64, kind string, keep int) error {
	if r == nil || r.db == nil {
		return errors.New("account maintenance repository is not configured")
	}
	if keep <= 0 {
		return nil
	}
	_, err := r.db.ExecContext(ctx, `
		DELETE FROM account_maintenance_runs
		WHERE id IN (
			SELECT id FROM (
				SELECT id,
				       ROW_NUMBER() OVER (PARTITION BY account_id ORDER BY created_at DESC, id DESC) AS rn
				FROM account_maintenance_runs
				WHERE account_id = $1
				  AND kind = $2
				  AND status IN ('success', 'partial', 'failed')
			) ranked
			WHERE rn > $3
		)
	`, accountID, kind, keep)
	return err
}

type accountMaintenanceScannable interface {
	Scan(dest ...any) error
}

func scanAccountMaintenanceRun(row accountMaintenanceScannable) (*service.AccountMaintenanceRun, error) {
	run := &service.AccountMaintenanceRun{}
	var startedAt, finishedAt sql.NullTime
	if err := row.Scan(
		&run.ID,
		&run.AccountID,
		&run.Kind,
		&run.Status,
		&run.ModelCount,
		&run.SuccessCount,
		&run.FailureCount,
		&run.SkippedCount,
		&run.ErrorMessage,
		&startedAt,
		&finishedAt,
		&run.CreatedAt,
		&run.UpdatedAt,
	); err != nil {
		return nil, err
	}
	run.StartedAt = accountMaintenanceNullTime(startedAt)
	run.FinishedAt = accountMaintenanceNullTime(finishedAt)
	return run, nil
}

func scanAccountMaintenanceRunWithResults(row accountMaintenanceScannable) (*service.AccountMaintenanceRun, error) {
	run := &service.AccountMaintenanceRun{}
	var startedAt, finishedAt sql.NullTime
	var rawResults []byte
	if err := row.Scan(
		&run.ID,
		&run.AccountID,
		&run.Kind,
		&run.Status,
		&run.ModelCount,
		&run.SuccessCount,
		&run.FailureCount,
		&run.SkippedCount,
		&run.ErrorMessage,
		&rawResults,
		&startedAt,
		&finishedAt,
		&run.CreatedAt,
		&run.UpdatedAt,
	); err != nil {
		return nil, err
	}
	run.StartedAt = accountMaintenanceNullTime(startedAt)
	run.FinishedAt = accountMaintenanceNullTime(finishedAt)
	if len(rawResults) > 0 {
		if err := json.Unmarshal(rawResults, &run.Results); err != nil {
			return nil, err
		}
	}
	return run, nil
}

func accountMaintenanceNullTime(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	at := value.Time
	return &at
}
