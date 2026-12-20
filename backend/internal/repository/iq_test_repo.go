package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	apperrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

type iqTestRepository struct{ db *sql.DB }

func NewIQTestRepository(db *sql.DB) service.IQTestRepository {
	return &iqTestRepository{db: db}
}

type iqTestScanner interface{ Scan(...any) error }

const iqTestConfigColumns = `id, feature_enabled, visibility, scheduler_enabled, max_concurrency, run_timeout_seconds, max_retries, max_output_tokens, public_history_limit, base_url_override, cleanup_enabled, cleanup_interval_hours, retention_days, failed_retention_days, retention_per_target, last_cleanup_at, last_cleanup_deleted, last_cleanup_error, prompt, prompt_mode, prompt_variants, prompt_version, prompt_updated_at, prompt_updated_by, version, updated_by, updated_at`

func scanIQTestConfig(row iqTestScanner) (*service.IQTestConfig, error) {
	var c service.IQTestConfig
	var id int
	var variants []byte
	if err := row.Scan(
		&id, &c.FeatureEnabled, &c.Visibility, &c.SchedulerEnabled, &c.MaxConcurrency,
		&c.RunTimeoutSeconds, &c.MaxRetries, &c.MaxOutputTokens, &c.PublicHistoryLimit, &c.BaseURLOverride,
		&c.CleanupEnabled, &c.CleanupIntervalHours, &c.RetentionDays, &c.FailedRetentionDays, &c.RetentionPerTarget,
		&c.LastCleanupAt, &c.LastCleanupDeleted, &c.LastCleanupError,
		&c.Prompt, &c.PromptMode, &variants, &c.PromptVersion, &c.PromptUpdatedAt, &c.PromptUpdatedBy,
		&c.Version, &c.UpdatedBy, &c.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if len(variants) > 0 {
		if err := json.Unmarshal(variants, &c.PromptVariants); err != nil {
			return nil, fmt.Errorf("unmarshal iq_test prompt_variants: %w", err)
		}
	}
	if c.PromptVariants == nil {
		c.PromptVariants = []string{}
	}
	return &c, nil
}

func (r *iqTestRepository) GetConfig(ctx context.Context) (*service.IQTestConfig, error) {
	c, err := scanIQTestConfig(r.db.QueryRowContext(ctx, `SELECT `+iqTestConfigColumns+` FROM iq_test_config WHERE id=1`))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("iq_test_config row is missing")
	}
	return c, err
}

func (r *iqTestRepository) UpdateConfig(ctx context.Context, cfg *service.IQTestConfig) (*service.IQTestConfig, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE iq_test_config SET
			feature_enabled=$2, visibility=$3, scheduler_enabled=$4, max_concurrency=$5,
			run_timeout_seconds=$6, max_retries=$7, max_output_tokens=$8, public_history_limit=$9, base_url_override=$10,
			cleanup_enabled=$11, cleanup_interval_hours=$12, retention_days=$13,
			failed_retention_days=$14, retention_per_target=$15,
			version=version+1, updated_by=$16, updated_at=now()
		WHERE id=1 AND version=$1`,
		cfg.Version, cfg.FeatureEnabled, cfg.Visibility, cfg.SchedulerEnabled, cfg.MaxConcurrency,
		cfg.RunTimeoutSeconds, cfg.MaxRetries, cfg.MaxOutputTokens, cfg.PublicHistoryLimit, cfg.BaseURLOverride,
		cfg.CleanupEnabled, cfg.CleanupIntervalHours, cfg.RetentionDays,
		cfg.FailedRetentionDays, cfg.RetentionPerTarget, cfg.UpdatedBy,
	)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, service.ErrIQTestVersionConflict
	}
	return r.GetConfig(ctx)
}

func (r *iqTestRepository) UpdatePrompt(ctx context.Context, prompt, mode string, variants []string, actor, expectedVersion int64) (*service.IQTestConfig, error) {
	raw, err := json.Marshal(variants)
	if err != nil {
		return nil, err
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE iq_test_config SET
			prompt=$2, prompt_mode=$3, prompt_variants=$4::jsonb,
			prompt_version=prompt_version+1, prompt_updated_at=now(), prompt_updated_by=$5,
			version=version+1, updated_at=now()
		WHERE id=1 AND version=$1`,
		expectedVersion, prompt, mode, string(raw), actor,
	)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, service.ErrIQTestVersionConflict
	}
	return r.GetConfig(ctx)
}

func (r *iqTestRepository) UpdateCleanupResult(ctx context.Context, at time.Time, deleted int64, errMsg string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE iq_test_config SET last_cleanup_at=$1, last_cleanup_deleted=$2, last_cleanup_error=$3 WHERE id=1`, at, deleted, errMsg)
	return err
}

const iqTestTargetColumns = `id, group_id, display_name, sort_order, enabled, is_public, api_key_id, protocol, model_pool, rotation, rotation_cursor, interval_minutes, jitter_seconds, active_start_hour, active_end_hour, traffic_gate_minutes, pinned_run_id, next_run_at, last_enqueued_at, last_skip_reason, last_skip_at, version, created_by, updated_by, created_at, updated_at`

func scanIQTestTarget(row iqTestScanner) (*service.IQTestTarget, error) {
	var t service.IQTestTarget
	var pool []byte
	if err := row.Scan(
		&t.ID, &t.GroupID, &t.DisplayName, &t.SortOrder, &t.Enabled, &t.IsPublic, &t.APIKeyID,
		&t.Protocol, &pool, &t.Rotation, &t.RotationCursor, &t.IntervalMinutes, &t.JitterSeconds,
		&t.ActiveStartHour, &t.ActiveEndHour, &t.TrafficGateMinutes, &t.PinnedRunID,
		&t.NextRunAt, &t.LastEnqueuedAt, &t.LastSkipReason, &t.LastSkipAt,
		&t.Version, &t.CreatedBy, &t.UpdatedBy, &t.CreatedAt, &t.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrIQTestNotFound
		}
		return nil, err
	}
	if len(pool) > 0 {
		if err := json.Unmarshal(pool, &t.ModelPool); err != nil {
			return nil, fmt.Errorf("unmarshal iq_test model_pool: %w", err)
		}
	}
	if t.ModelPool == nil {
		t.ModelPool = []service.IQTestModelPoolItem{}
	}
	return &t, nil
}

func (r *iqTestRepository) ListTargets(ctx context.Context) ([]service.IQTestTarget, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+iqTestTargetColumns+` FROM iq_test_targets ORDER BY sort_order ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []service.IQTestTarget{}
	for rows.Next() {
		t, err := scanIQTestTarget(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

func (r *iqTestRepository) GetTarget(ctx context.Context, id int64) (*service.IQTestTarget, error) {
	return scanIQTestTarget(r.db.QueryRowContext(ctx, `SELECT `+iqTestTargetColumns+` FROM iq_test_targets WHERE id=$1`, id))
}

func (r *iqTestRepository) GetTargetByGroupID(ctx context.Context, groupID int64) (*service.IQTestTarget, error) {
	return scanIQTestTarget(r.db.QueryRowContext(ctx, `SELECT `+iqTestTargetColumns+` FROM iq_test_targets WHERE group_id=$1`, groupID))
}

func iqTestModelPoolJSON(pool []service.IQTestModelPoolItem) (string, error) {
	if pool == nil {
		pool = []service.IQTestModelPoolItem{}
	}
	raw, err := json.Marshal(pool)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (r *iqTestRepository) CreateTarget(ctx context.Context, t *service.IQTestTarget) (*service.IQTestTarget, error) {
	pool, err := iqTestModelPoolJSON(t.ModelPool)
	if err != nil {
		return nil, err
	}
	err = r.db.QueryRowContext(ctx, `
		INSERT INTO iq_test_targets (
			group_id, display_name, sort_order, enabled, is_public, api_key_id, protocol,
			model_pool, rotation, rotation_cursor, interval_minutes, jitter_seconds,
			active_start_hour, active_end_hour, traffic_gate_minutes, next_run_at, created_by, updated_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
		RETURNING id, version, created_at, updated_at`,
		t.GroupID, t.DisplayName, t.SortOrder, t.Enabled, t.IsPublic, t.APIKeyID, t.Protocol,
		pool, t.Rotation, t.RotationCursor, t.IntervalMinutes, t.JitterSeconds,
		t.ActiveStartHour, t.ActiveEndHour, t.TrafficGateMinutes, t.NextRunAt, t.CreatedBy, t.UpdatedBy,
	).Scan(&t.ID, &t.Version, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "iq_test_targets_group_id_key") || strings.Contains(err.Error(), "duplicate key") {
			return nil, service.ErrIQTestTargetExists
		}
		return nil, err
	}
	return t, nil
}

func (r *iqTestRepository) UpdateTarget(ctx context.Context, t *service.IQTestTarget) (*service.IQTestTarget, error) {
	pool, err := iqTestModelPoolJSON(t.ModelPool)
	if err != nil {
		return nil, err
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE iq_test_targets SET
			display_name=$3, sort_order=$4, enabled=$5, is_public=$6, api_key_id=$7, protocol=$8,
			model_pool=$9::jsonb, rotation=$10, rotation_cursor=$11, interval_minutes=$12,
			jitter_seconds=$13, active_start_hour=$14, active_end_hour=$15, traffic_gate_minutes=$16,
			next_run_at=$17, updated_by=$18, version=version+1, updated_at=now()
		WHERE id=$1 AND version=$2`,
		t.ID, t.Version, t.DisplayName, t.SortOrder, t.Enabled, t.IsPublic, t.APIKeyID, t.Protocol,
		pool, t.Rotation, t.RotationCursor, t.IntervalMinutes, t.JitterSeconds,
		t.ActiveStartHour, t.ActiveEndHour, t.TrafficGateMinutes, t.NextRunAt, t.UpdatedBy,
	)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		var exists int
		err := r.db.QueryRowContext(ctx, `SELECT 1 FROM iq_test_targets WHERE id=$1`, t.ID).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrIQTestNotFound
		}
		if err != nil {
			return nil, err
		}
		return nil, service.ErrIQTestVersionConflict
	}
	return r.GetTarget(ctx, t.ID)
}

func (r *iqTestRepository) SetTargetEnabled(ctx context.Context, id int64, enabled bool, actor int64) (*service.IQTestTarget, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	t, err := scanIQTestTarget(tx.QueryRowContext(ctx, `SELECT `+iqTestTargetColumns+` FROM iq_test_targets WHERE id=$1 FOR UPDATE`, id))
	if err != nil {
		return nil, err
	}
	next := t.NextRunAt
	if enabled && !t.Enabled {
		now := time.Now()
		candidate := now.Add(60 * time.Second)
		if t.NextRunAt != nil {
			candidate = *t.NextRunAt
		}
		limit := now.Add(time.Duration(t.IntervalMinutes) * time.Minute)
		if limit.Before(candidate) {
			candidate = limit
		}
		next = &candidate
	}
	if _, err = tx.ExecContext(ctx, `UPDATE iq_test_targets SET enabled=$2, next_run_at=$3, updated_by=$4, version=version+1, updated_at=now() WHERE id=$1`, id, enabled, next, actor); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	t.Enabled = enabled
	t.NextRunAt = next
	t.UpdatedBy = actor
	t.Version++
	return t, nil
}

func (r *iqTestRepository) DeleteTarget(ctx context.Context, id int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var existing int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM iq_test_targets WHERE id=$1 FOR UPDATE`, id).Scan(&existing); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return service.ErrIQTestNotFound
		}
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE iq_test_runs SET status='cancelled', finished_at=now(), error_code='TARGET_DELETED', updated_at=now() WHERE target_id=$1 AND status='queued'`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM iq_test_targets WHERE id=$1`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *iqTestRepository) PinRun(ctx context.Context, targetID int64, runID *int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var existing int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM iq_test_targets WHERE id=$1 FOR UPDATE`, targetID).Scan(&existing); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return service.ErrIQTestNotFound
		}
		return err
	}
	if runID != nil {
		var rt int64
		var status string
		var hidden bool
		if err := tx.QueryRowContext(ctx, `SELECT target_id, status, hidden FROM iq_test_runs WHERE id=$1`, *runID).Scan(&rt, &status, &hidden); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return service.ErrIQTestNotFound
			}
			return err
		}
		if rt != targetID || status != service.IQTestStatusSucceeded || hidden {
			return apperrors.BadRequest("IQ_TEST_INVALID", "Pinned run must belong to this target, be succeeded and not hidden")
		}
	}
	var pinned any
	if runID != nil {
		pinned = *runID
	}
	if _, err := tx.ExecContext(ctx, `UPDATE iq_test_targets SET pinned_run_id=$2, updated_at=now() WHERE id=$1`, targetID, pinned); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *iqTestRepository) ListDueTargets(ctx context.Context, now time.Time, limit int) ([]service.IQTestTarget, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+iqTestTargetColumns+` FROM iq_test_targets WHERE enabled AND next_run_at IS NOT NULL AND next_run_at <= $1 ORDER BY next_run_at ASC, id ASC LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []service.IQTestTarget{}
	for rows.Next() {
		t, err := scanIQTestTarget(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

func (r *iqTestRepository) EnqueueScheduled(ctx context.Context, targetID int64, due time.Time, decision service.IQTestEnqueueDecision) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	t, err := scanIQTestTarget(tx.QueryRowContext(ctx, `SELECT `+iqTestTargetColumns+` FROM iq_test_targets WHERE id=$1 FOR UPDATE`, targetID))
	if err != nil {
		if errors.Is(err, service.ErrIQTestNotFound) {
			return nil
		}
		return err
	}
	if !t.Enabled || t.NextRunAt == nil || !t.NextRunAt.Equal(due) {
		return nil
	}
	now := time.Now()
	next := due
	step := time.Duration(t.IntervalMinutes) * time.Minute
	for !next.After(now) {
		next = next.Add(step)
	}
	if t.JitterSeconds > 0 {
		next = next.Add(time.Duration(rand.IntN(t.JitterSeconds+1)) * time.Second)
	}
	var active bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM iq_test_runs WHERE target_id=$1 AND status IN ('queued','running'))`, targetID).Scan(&active); err != nil {
		return err
	}
	if active && decision.SkipReason == "" {
		decision.SkipReason = "previous_run_active"
	}
	if decision.SkipReason != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE iq_test_targets SET next_run_at=$2, last_skip_reason=$3, last_skip_at=now(), updated_at=now() WHERE id=$1`, targetID, next, decision.SkipReason); err != nil {
			return err
		}
		return tx.Commit()
	}
	key := fmt.Sprintf("scheduled:%d:%d", targetID, due.Unix())
	res, err := tx.ExecContext(ctx, `
		INSERT INTO iq_test_runs (
			target_id, group_id, api_key_id, trigger_type, trigger_key, triggered_by, status,
			protocol, model, reasoning_effort, actual_prompt, prompt_version, queued_at, created_at, updated_at
		) VALUES ($1,$2,$3,'scheduled',$4,0,'queued',$5,$6,$7,$8,$9,now(),now(),now())
		ON CONFLICT (trigger_key) DO NOTHING`,
		targetID, t.GroupID, t.APIKeyID, key, t.Protocol, decision.Model, decision.ReasoningEffort, decision.ActualPrompt, decision.PromptVersion,
	)
	if err != nil {
		return err
	}
	inserted, _ := res.RowsAffected()
	if _, err := tx.ExecContext(ctx, `
		UPDATE iq_test_targets SET
			next_run_at=$2, last_enqueued_at=now(), last_skip_reason='',
			rotation_cursor=CASE WHEN $3 AND rotation='round_robin' THEN rotation_cursor+1 ELSE rotation_cursor END,
			updated_at=now()
		WHERE id=$1`, targetID, next, inserted > 0); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *iqTestRepository) EnqueueManual(ctx context.Context, targetID int64, model, effort, prompt string, promptVersion int64, triggerKey string, actor int64) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	t, err := scanIQTestTarget(tx.QueryRowContext(ctx, `SELECT `+iqTestTargetColumns+` FROM iq_test_targets WHERE id=$1 FOR UPDATE`, targetID))
	if err != nil {
		return 0, err
	}
	var active bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM iq_test_runs WHERE target_id=$1 AND status IN ('queued','running'))`, targetID).Scan(&active); err != nil {
		return 0, err
	}
	if active {
		return 0, service.ErrIQTestRunActive
	}
	var runID int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO iq_test_runs (
			target_id, group_id, api_key_id, trigger_type, trigger_key, triggered_by, status,
			protocol, model, reasoning_effort, actual_prompt, prompt_version, queued_at, created_at, updated_at
		) VALUES ($1,$2,$3,'manual',$4,$5,'queued',$6,$7,$8,$9,$10,now(),now(),now())
		RETURNING id`,
		targetID, t.GroupID, t.APIKeyID, triggerKey, actor, t.Protocol, model, effort, prompt, promptVersion,
	).Scan(&runID)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return 0, service.ErrIQTestRunActive
		}
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE iq_test_targets SET rotation_cursor=CASE WHEN rotation='round_robin' THEN rotation_cursor+1 ELSE rotation_cursor END, updated_at=now() WHERE id=$1`, targetID); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return runID, nil
}

func (r *iqTestRepository) HasActiveRun(ctx context.Context, targetID int64) (bool, error) {
	var active bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM iq_test_runs WHERE target_id=$1 AND status IN ('queued','running'))`, targetID).Scan(&active)
	return active, err
}

const iqTestRunColumns = `r.id,r.target_id,r.group_id,r.api_key_id,r.account_id,r.account_degraded,r.retry_count,r.trigger_type,r.trigger_key,r.triggered_by,r.status,r.protocol,r.model,r.reasoning_effort,r.actual_prompt,r.prompt_version,r.pool_slot,r.worker_token,r.heartbeat_at,r.deadline_at,r.queued_at,r.started_at,r.finished_at,r.first_text_ms,r.first_reasoning_ms,r.ttft_ms,r.duration_ms,r.input_tokens,r.output_tokens,r.reasoning_tokens,r.tps,r.html_bytes,r.error_code,r.error_message,r.hidden,r.created_at,r.updated_at`

func scanIQTestRun(row iqTestScanner) (*service.IQTestRun, error) {
	var v service.IQTestRun
	if err := row.Scan(
		&v.ID, &v.TargetID, &v.GroupID, &v.APIKeyID, &v.AccountID, &v.AccountDegraded, &v.RetryCount, &v.TriggerType, &v.TriggerKey, &v.TriggeredBy,
		&v.Status, &v.Protocol, &v.Model, &v.ReasoningEffort, &v.ActualPrompt, &v.PromptVersion,
		&v.PoolSlot, &v.WorkerToken, &v.HeartbeatAt, &v.DeadlineAt, &v.QueuedAt, &v.StartedAt,
		&v.FinishedAt, &v.FirstTextMs, &v.FirstReasoningMs, &v.TTFTMs, &v.DurationMs,
		&v.InputTokens, &v.OutputTokens, &v.ReasoningTokens, &v.TPS, &v.HTMLBytes,
		&v.ErrorCode, &v.ErrorMessage, &v.Hidden, &v.CreatedAt, &v.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrIQTestNotFound
		}
		return nil, err
	}
	return &v, nil
}

func collectIQTestRuns(rows *sql.Rows) ([]service.IQTestRun, error) {
	defer rows.Close()
	out := []service.IQTestRun{}
	for rows.Next() {
		v, err := scanIQTestRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

func (r *iqTestRepository) Claim(ctx context.Context) (*service.IQTestRun, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(739102101)`); err != nil {
		return nil, err
	}
	maxConcurrency, timeoutSeconds := 2, 600
	if err := tx.QueryRowContext(ctx, `SELECT max_concurrency, run_timeout_seconds FROM iq_test_config WHERE id=1`).Scan(&maxConcurrency, &timeoutSeconds); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	var slot int
	err = tx.QueryRowContext(ctx, `SELECT s FROM generate_series(1, $1::int) s WHERE NOT EXISTS (SELECT 1 FROM iq_test_runs WHERE pool_slot=s) ORDER BY s LIMIT 1`, maxConcurrency).Scan(&slot)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v, err := scanIQTestRun(tx.QueryRowContext(ctx, `SELECT `+iqTestRunColumns+` FROM iq_test_runs r WHERE r.status='queued' ORDER BY r.queued_at ASC, r.id ASC FOR UPDATE SKIP LOCKED LIMIT 1`))
	if errors.Is(err, service.ErrIQTestNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	token := uuid.NewString()
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `
		UPDATE iq_test_runs SET status='running', pool_slot=$2, worker_token=$3,
			heartbeat_at=now(), started_at=now(),
			deadline_at=now()+make_interval(secs => $4::int), updated_at=now()
		WHERE id=$1`, v.ID, slot, token, timeoutSeconds); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	v.Status = service.IQTestStatusRunning
	v.PoolSlot = &slot
	v.WorkerToken = token
	v.StartedAt = &now
	v.HeartbeatAt = &now
	deadline := now.Add(time.Duration(timeoutSeconds) * time.Second)
	v.DeadlineAt = &deadline
	return v, nil
}

func (r *iqTestRepository) Heartbeat(ctx context.Context, id int64, token string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `UPDATE iq_test_runs SET heartbeat_at=now() WHERE id=$1 AND worker_token=$2 AND status='running' AND deadline_at>now()`, id, token)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (r *iqTestRepository) CompleteRun(ctx context.Context, run *service.IQTestRun, html, sha256 string) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		UPDATE iq_test_runs SET status='succeeded', pool_slot=NULL, finished_at=now(),
			first_text_ms=$3, first_reasoning_ms=$4, ttft_ms=$5, duration_ms=$6,
			input_tokens=$7, output_tokens=$8, reasoning_tokens=$9, tps=$10, html_bytes=$11,
			account_id=$12,
			account_degraded=EXISTS (SELECT 1 FROM iq_test_runs r2 WHERE r2.account_id=$12 AND r2.account_degraded=true),
			error_code='', error_message='', updated_at=now()
		WHERE id=$1 AND worker_token=$2 AND status='running'`,
		run.ID, run.WorkerToken, run.FirstTextMs, run.FirstReasoningMs, run.TTFTMs, run.DurationMs,
		run.InputTokens, run.OutputTokens, run.ReasoningTokens, run.TPS, run.HTMLBytes, run.AccountID,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO iq_test_artifacts (run_id, html, sha256) VALUES ($1,$2,$3)`, run.ID, html, sha256); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (r *iqTestRepository) FailRun(ctx context.Context, id int64, token, code, message string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE iq_test_runs SET status='failed', pool_slot=NULL, finished_at=now(),
			error_code=$3, error_message=$4, updated_at=now()
		WHERE id=$1 AND worker_token=$2 AND status='running'`, id, token, code, message)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (r *iqTestRepository) SetRunAccount(ctx context.Context, id int64, accountID int64) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE iq_test_runs SET account_id=$2,
			account_degraded=EXISTS (
				SELECT 1 FROM iq_test_runs r2
				WHERE r2.account_id=$2 AND r2.account_degraded=true AND r2.id<>$1
			),
			updated_at=now()
		WHERE id=$1 AND account_id IS NULL`, id, accountID)
	return err
}

func (r *iqTestRepository) Recover(ctx context.Context) error {
	if _, err := r.db.ExecContext(ctx, `
		UPDATE iq_test_runs SET status='failed', pool_slot=NULL, finished_at=now(),
			error_code='WORKER_LOST', error_message='worker heartbeat lost or deadline exceeded', updated_at=now()
		WHERE status='running' AND (deadline_at < now() - interval '30 seconds'
			OR heartbeat_at < now() - interval '60 seconds')`); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `
		UPDATE iq_test_runs SET status='cancelled', finished_at=now(),
			error_code='QUEUE_EXPIRED', updated_at=now()
		WHERE status='queued' AND queued_at < now() - interval '1 hour'`)
	return err
}

func (r *iqTestRepository) ListRuns(ctx context.Context, filter service.IQTestRunFilter) ([]service.IQTestRun, int64, error) {
	where := []string{"1=1"}
	args := []any{}
	add := func(cond string, value any) {
		args = append(args, value)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if filter.TargetID > 0 {
		add("r.target_id=$%d", filter.TargetID)
	}
	if filter.Status != "" {
		add("r.status=$%d", filter.Status)
	}
	if filter.TriggerType != "" {
		add("r.trigger_type=$%d", filter.TriggerType)
	}
	clause := strings.Join(where, " AND ")
	var total int64
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM iq_test_runs r WHERE `+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := filter.PageSize
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	args = append(args, limit, (page-1)*limit)
	rows, err := r.db.QueryContext(ctx, `SELECT `+iqTestRunColumns+` FROM iq_test_runs r WHERE `+clause+fmt.Sprintf(" ORDER BY r.id DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	items, err := collectIQTestRuns(rows)
	return items, total, err
}

func (r *iqTestRepository) GetRun(ctx context.Context, id int64) (*service.IQTestRun, error) {
	return scanIQTestRun(r.db.QueryRowContext(ctx, `SELECT `+iqTestRunColumns+` FROM iq_test_runs r WHERE r.id=$1`, id))
}

func (r *iqTestRepository) GetRunContent(ctx context.Context, runID int64) (string, error) {
	var html string
	if err := r.db.QueryRowContext(ctx, `SELECT html FROM iq_test_artifacts WHERE run_id=$1`, runID).Scan(&html); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", service.ErrIQTestNotFound
		}
		return "", err
	}
	return html, nil
}

func (r *iqTestRepository) DegradeRunAccount(ctx context.Context, accountID int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE iq_test_runs SET account_degraded=true, updated_at=now() WHERE account_id=$1`, accountID)
	return err
}

func (r *iqTestRepository) RestoreRunAccount(ctx context.Context, accountID int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE iq_test_runs SET account_degraded=false, updated_at=now() WHERE account_id=$1`, accountID)
	return err
}

func (r *iqTestRepository) RequeueRun(ctx context.Context, id int64, token, code, message string, maxRetries int) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var retryCount int
	if err := tx.QueryRowContext(ctx, `SELECT retry_count FROM iq_test_runs WHERE id=$1 AND worker_token=$2 AND status='running' FOR UPDATE`, id, token).Scan(&retryCount); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if retryCount >= maxRetries {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE iq_test_runs SET status='queued', retry_count=retry_count+1, pool_slot=NULL,
			worker_token='', heartbeat_at=NULL, deadline_at=NULL,
			error_code=$2, error_message=$3, updated_at=now()
		WHERE id=$1`, id, code, message); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (r *iqTestRepository) SetRunHidden(ctx context.Context, id int64, hidden bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var existing int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM iq_test_runs WHERE id=$1 FOR UPDATE`, id).Scan(&existing); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return service.ErrIQTestNotFound
		}
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE iq_test_runs SET hidden=$2, updated_at=now() WHERE id=$1`, id, hidden); err != nil {
		return err
	}
	if hidden {
		if _, err := tx.ExecContext(ctx, `UPDATE iq_test_targets SET pinned_run_id=NULL, updated_at=now() WHERE pinned_run_id=$1`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *iqTestRepository) DeleteRun(ctx context.Context, id int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM iq_test_runs WHERE id=$1 FOR UPDATE`, id).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return service.ErrIQTestNotFound
		}
		return err
	}
	if status == service.IQTestStatusRunning {
		return service.ErrIQTestRunActive
	}
	if _, err := tx.ExecContext(ctx, `UPDATE iq_test_targets SET pinned_run_id=NULL, updated_at=now() WHERE pinned_run_id=$1`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM iq_test_runs WHERE id=$1`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *iqTestRepository) LatestRunsByTarget(ctx context.Context, targetIDs []int64) (map[int64]*service.IQTestRunBrief, error) {
	out := map[int64]*service.IQTestRunBrief{}
	if len(targetIDs) == 0 {
		return out, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT DISTINCT ON (r.target_id) r.target_id, r.id, r.status, r.finished_at, r.model, r.duration_ms
		FROM iq_test_runs r WHERE r.target_id = ANY($1)
		ORDER BY r.target_id, r.id DESC`, pq.Array(targetIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var targetID int64
		v := &service.IQTestRunBrief{}
		if err := rows.Scan(&targetID, &v.ID, &v.Status, &v.FinishedAt, &v.Model, &v.DurationMs); err != nil {
			return nil, err
		}
		out[targetID] = v
	}
	return out, rows.Err()
}

func (r *iqTestRepository) PublicRunCounts(ctx context.Context, targetIDs []int64) (map[int64]int, error) {
	out := map[int64]int{}
	if len(targetIDs) == 0 {
		return out, nil
	}
	rows, err := r.db.QueryContext(ctx, `SELECT r.target_id, count(*) FROM iq_test_runs r WHERE r.target_id = ANY($1) AND r.status='succeeded' AND NOT r.hidden GROUP BY r.target_id`, pq.Array(targetIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var count int
		if err := rows.Scan(&id, &count); err != nil {
			return nil, err
		}
		out[id] = count
	}
	return out, rows.Err()
}

func (r *iqTestRepository) PublicTargetStats(ctx context.Context, targetIDs []int64) (map[int64]service.IQTestPublicTargetStats, error) {
	out := map[int64]service.IQTestPublicTargetStats{}
	if len(targetIDs) == 0 {
		return out, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT r.target_id,
			count(*) FILTER (WHERE r.status='succeeded' AND NOT r.hidden),
			max(r.finished_at) FILTER (WHERE r.status='succeeded'),
			bool_or(r.status IN ('queued','running'))
		FROM iq_test_runs r WHERE r.target_id = ANY($1) GROUP BY r.target_id`, pq.Array(targetIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var stats service.IQTestPublicTargetStats
		var last sql.NullTime
		if err := rows.Scan(&id, &stats.SucceededCount, &last, &stats.Active); err != nil {
			return nil, err
		}
		if last.Valid {
			t := last.Time
			stats.LastFinishedAt = &t
		}
		out[id] = stats
	}
	return out, rows.Err()
}

func (r *iqTestRepository) CurrentPublicRuns(ctx context.Context, targetIDs []int64) ([]service.IQTestRun, error) {
	if len(targetIDs) == 0 {
		return []service.IQTestRun{}, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT DISTINCT ON (r.target_id) `+iqTestRunColumns+`
		FROM iq_test_runs r JOIN iq_test_targets t ON t.id=r.target_id
		WHERE r.target_id = ANY($1) AND r.status='succeeded' AND NOT r.hidden
		ORDER BY r.target_id, (r.id = t.pinned_run_id) DESC, r.finished_at DESC NULLS LAST, r.id DESC`, pq.Array(targetIDs))
	if err != nil {
		return nil, err
	}
	return collectIQTestRuns(rows)
}

func (r *iqTestRepository) ListSucceededRunsForTarget(ctx context.Context, targetID int64, limit int) ([]service.IQTestRun, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+iqTestRunColumns+` FROM iq_test_runs r
		WHERE r.target_id=$1 AND r.status='succeeded' AND NOT r.hidden
		ORDER BY r.finished_at DESC NULLS LAST, r.id DESC LIMIT $2`, targetID, limit)
	if err != nil {
		return nil, err
	}
	return collectIQTestRuns(rows)
}

func (r *iqTestRepository) Counts(ctx context.Context) (int, int, *time.Time, error) {
	var queued, running int
	var last sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		SELECT count(*) FILTER (WHERE status='queued'), count(*) FILTER (WHERE status='running'), max(finished_at)
		FROM iq_test_runs`).Scan(&queued, &running, &last)
	if err != nil {
		return 0, 0, nil, err
	}
	var lastPtr *time.Time
	if last.Valid {
		t := last.Time
		lastPtr = &t
	}
	return queued, running, lastPtr, nil
}

const iqTestPinnedRunSubquery = `(SELECT pinned_run_id FROM iq_test_targets WHERE pinned_run_id IS NOT NULL)`

func (r *iqTestRepository) CleanupPreview(ctx context.Context, retentionDays, failedRetentionDays, perTarget int) (*service.IQTestCleanupPreview, error) {
	out := &service.IQTestCleanupPreview{}
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM iq_test_runs r WHERE r.status IN ('succeeded','cancelled') AND r.created_at < now() - make_interval(days => $1::int) AND r.id NOT IN `+iqTestPinnedRunSubquery, retentionDays).Scan(&out.ByAge); err != nil {
		return nil, err
	}
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM iq_test_runs r WHERE r.status='failed' AND r.created_at < now() - make_interval(days => $1::int)`, failedRetentionDays).Scan(&out.FailedByAge); err != nil {
		return nil, err
	}
	if perTarget > 0 {
		if err := r.db.QueryRowContext(ctx, `
			SELECT count(*) FROM (
				SELECT r.id, ROW_NUMBER() OVER (PARTITION BY r.target_id ORDER BY r.id DESC) rn
				FROM iq_test_runs r WHERE r.status IN ('succeeded','failed','cancelled')
			) x WHERE x.rn > $1::int AND x.id NOT IN `+iqTestPinnedRunSubquery, perTarget).Scan(&out.ByCount); err != nil {
			return nil, err
		}
	}
	totalQuery := `
		SELECT count(*) FROM iq_test_runs r WHERE
			(r.status IN ('succeeded','cancelled') AND r.created_at < now() - make_interval(days => $1::int) AND r.id NOT IN ` + iqTestPinnedRunSubquery + `)
			OR (r.status='failed' AND r.created_at < now() - make_interval(days => $2::int))`
	totalArgs := []any{retentionDays, failedRetentionDays}
	if perTarget > 0 {
		totalQuery += `
			OR r.id IN (
				SELECT x.id FROM (
					SELECT r2.id, ROW_NUMBER() OVER (PARTITION BY r2.target_id ORDER BY r2.id DESC) rn
					FROM iq_test_runs r2 WHERE r2.status IN ('succeeded','failed','cancelled')
				) x WHERE x.rn > $3::int AND x.id NOT IN ` + iqTestPinnedRunSubquery + `)`
		totalArgs = append(totalArgs, perTarget)
	}
	if err := r.db.QueryRowContext(ctx, totalQuery, totalArgs...).Scan(&out.Total); err != nil {
		return nil, err
	}
	protectedQuery := `
		SELECT count(*) FROM iq_test_runs r WHERE r.id IN ` + iqTestPinnedRunSubquery + ` AND (
			(r.status IN ('succeeded','cancelled') AND r.created_at < now() - make_interval(days => $1::int))
			OR (r.status='failed' AND r.created_at < now() - make_interval(days => $2::int))`
	protectedArgs := []any{retentionDays, failedRetentionDays}
	if perTarget > 0 {
		protectedQuery += `
			OR r.id IN (
				SELECT x.id FROM (
					SELECT r2.id, ROW_NUMBER() OVER (PARTITION BY r2.target_id ORDER BY r2.id DESC) rn
					FROM iq_test_runs r2 WHERE r2.status IN ('succeeded','failed','cancelled')
				) x WHERE x.rn > $3::int)`
		protectedArgs = append(protectedArgs, perTarget)
	}
	protectedQuery += ")"
	if err := r.db.QueryRowContext(ctx, protectedQuery, protectedArgs...).Scan(&out.ProtectedPinned); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *iqTestRepository) CleanupBatchAge(ctx context.Context, retentionDays, limit int) (int64, error) {
	res, err := r.db.ExecContext(ctx, `
		DELETE FROM iq_test_runs WHERE id IN (
			SELECT r.id FROM iq_test_runs r
			WHERE r.status IN ('succeeded','cancelled')
				AND r.created_at < now() - make_interval(days => $1::int)
				AND r.id NOT IN `+iqTestPinnedRunSubquery+`
			LIMIT $2::int)`, retentionDays, limit)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *iqTestRepository) CleanupBatchFailed(ctx context.Context, failedRetentionDays, limit int) (int64, error) {
	res, err := r.db.ExecContext(ctx, `
		DELETE FROM iq_test_runs WHERE id IN (
			SELECT r.id FROM iq_test_runs r
			WHERE r.status='failed'
				AND r.created_at < now() - make_interval(days => $1::int)
			LIMIT $2::int)`, failedRetentionDays, limit)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *iqTestRepository) CleanupBatchCount(ctx context.Context, perTarget, limit int) (int64, error) {
	res, err := r.db.ExecContext(ctx, `
		DELETE FROM iq_test_runs WHERE id IN (
			SELECT x.id FROM (
				SELECT r.id, ROW_NUMBER() OVER (PARTITION BY r.target_id ORDER BY r.id DESC) rn
				FROM iq_test_runs r WHERE r.status IN ('succeeded','failed','cancelled')
			) x
			WHERE x.rn > $1::int
				AND x.id NOT IN `+iqTestPinnedRunSubquery+`
			LIMIT $2::int)`, perTarget, limit)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
