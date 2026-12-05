package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/repository/activitystore"
	"log/slog"
	"sync"
	"time"
)

// activityWorker polls usage and payment changes. Refund recovery serializes
// against billing on the user row; ordinary reward processing uses activity tables.

const (
	activitySyncTimeout   = 60 * time.Second
	activityIngestTimeout = 20 * time.Second
	activityRewardTimeout = 20 * time.Second
)

type activityWorker struct {
	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
}

func (s *ActivityService) Start() {
	if s.worker != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.worker = &activityWorker{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(s.worker.done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		var tick uint64
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				ingestCtx, cancelIngest := context.WithTimeout(ctx, activityIngestTimeout)
				for i := 0; i < 10; i++ {
					n, err := s.IngestUsageEvents(ingestCtx)
					if err != nil {
						slog.Error("activity usage ingest failed", "error", err)
						break
					}
					if n == 0 {
						break
					}
				}
				cancelIngest()

				rewardCtx, cancelReward := context.WithTimeout(ctx, activityRewardTimeout)
				for i := 0; i < 100; i++ {
					processed, err := s.ProcessConsumptionEvent(rewardCtx)
					if err != nil {
						slog.Error("activity reward worker failed", "error", err)
						break
					}
					if !processed {
						break
					}
				}
				cancelReward()

				// Run the heavier order scans last so a slow refund/order scan
				// cannot consume the ingest/reward budget for this tick.
				if tick%15 == 0 {
					refundCtx, cancelRefund := context.WithTimeout(ctx, activitySyncTimeout)
					if err := s.SyncRefundReviews(refundCtx); err != nil {
						slog.Error("activity refund review sync failed", "error", err)
					}
					cancelRefund()

					lotteryCtx, cancelLottery := context.WithTimeout(ctx, activitySyncTimeout)
					if err := s.SyncLotteryOrders(lotteryCtx); err != nil {
						slog.Error("activity lottery order sync failed", "error", err)
					}
					cancelLottery()
				}
				tick++
			}
		}
	}()
}

func (s *ActivityService) Stop() {
	if s == nil || s.worker == nil {
		return
	}
	s.worker.once.Do(func() { s.worker.cancel(); <-s.worker.done })
}

// IngestUsageEvents reconciles logs from before transactional activity billing.
func (s *ActivityService) IngestUsageEvents(ctx context.Context) (int, error) {
	return activitystore.IngestUsageEvents(ctx, s.db)
}

// SyncRefundReviews scans payment_orders read-only for balance orders in refund
// states and suspends pending consumption entitlements until reviewed.
func (s *ActivityService) SyncRefundReviews(ctx context.Context) error {
	// Enqueue changes and advance the scan checkpoint atomically. A bad user stays
	// in a durable retry queue while later users and newly changed orders progress.
	scan, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer scan.Rollback()
	var lastScan sql.NullTime
	if err := scan.QueryRowContext(ctx, `SELECT last_refund_scan_at FROM activity_worker_status WHERE id=1 FOR UPDATE`).Scan(&lastScan); err != nil {
		return err
	}
	scanStarted := time.Now()
	since := time.Time{}
	if lastScan.Valid {
		since = lastScan.Time.Add(-10 * time.Second)
	}
	if err := activitystore.EnqueueRefundReviewUsers(ctx, scan, since, scanStarted); err != nil {
		return err
	}
	if _, err := scan.ExecContext(ctx, `UPDATE activity_worker_status SET last_refund_scan_at=$1 WHERE id=1`, scanStarted); err != nil {
		return err
	}
	if err := scan.Commit(); err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT user_id FROM activity_refund_sync_queue WHERE next_attempt_at<=NOW() ORDER BY next_attempt_at,user_id LIMIT 200`)
	if err != nil {
		return err
	}
	var users []int64
	for rows.Next() {
		var uid int64
		if err := rows.Scan(&uid); err != nil {
			rows.Close()
			return err
		}
		users = append(users, uid)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	var syncErrors []error
	for _, uid := range users {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(syncErrors, err)...)
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		err = activitystore.LockWallet(ctx, tx, uid)
		if err == nil {
			err = syncUserRefundReviewsTx(ctx, tx, uid)
		}
		if err == nil {
			err = settleUserRefundRewardsTx(ctx, tx, uid)
		}
		if err == nil {
			_, err = tx.ExecContext(ctx, `DELETE FROM activity_refund_sync_queue WHERE user_id=$1 AND updated_at<=$2`, uid, scanStarted)
		}
		if err == nil {
			err = tx.Commit()
		} else {
			_ = tx.Rollback()
		}
		if err != nil {
			syncErrors = append(syncErrors, fmt.Errorf("user %d: %w", uid, err))
			message := err.Error()
			if len(message) > 1000 {
				message = message[:1000]
			}
			if _, queueErr := s.db.ExecContext(ctx, `UPDATE activity_refund_sync_queue SET last_error=$2,next_attempt_at=NOW()+interval '30 seconds' WHERE user_id=$1 AND updated_at<=$3`, uid, message, scanStarted); queueErr != nil {
				return errors.Join(append(syncErrors, queueErr)...)
			}
			continue
		}
		s.invalidateBalance(ctx, uid)
	}
	return errors.Join(syncErrors...)
}

func (s *ActivityService) ProcessConsumptionEvent(ctx context.Context) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var enabled bool
	if err = tx.QueryRowContext(ctx, `SELECT processing_enabled FROM activity_runtime WHERE id=1`).Scan(&enabled); err != nil {
		return false, err
	}
	if !enabled {
		return false, nil
	}
	var id int64
	err = tx.QueryRowContext(ctx, `SELECT event_id FROM activity_consumption_outbox WHERE processed_at IS NULL AND next_attempt_at<=NOW() ORDER BY next_attempt_at,event_id FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `SET LOCAL lock_timeout='500ms'`); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `SAVEPOINT reward_event`); err != nil {
		return false, err
	}
	var complete bool
	processErr := tx.QueryRowContext(ctx, `SELECT activity_process_consumption_event($1)`, id).Scan(&complete)
	message := ""
	if processErr != nil {
		if _, err = tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT reward_event`); err != nil {
			return false, err
		}
		message = processErr.Error()
		if len(message) > 1000 {
			message = message[:1000]
		}
	} else if !complete {
		message = "waiting for reward budget or refund review"
	}
	if _, err = tx.ExecContext(ctx, `UPDATE activity_consumption_outbox SET attempts=attempts+1,last_error=$2,processed_at=CASE WHEN $3 THEN clock_timestamp() ELSE NULL END,next_attempt_at=clock_timestamp()+LEAST(300,5*(attempts+1))*interval '1 second' WHERE event_id=$1`, id, message, complete && processErr == nil); err != nil {
		return false, err
	}
	if processErr != nil {
		_, err = tx.ExecContext(ctx, `UPDATE activity_worker_status SET last_error_at=clock_timestamp(),last_error=$1 WHERE id=1`, message)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE activity_worker_status SET last_success_at=clock_timestamp() WHERE id=1`)
	}
	if err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	if processErr != nil {
		slog.Warn("activity reward event deferred", "event_id", id, "error", processErr)
	}
	return true, nil
}

func activityAwardsAllowed(ctx context.Context, tx *sql.Tx) error {
	var allowed bool
	if err := tx.QueryRowContext(ctx, `SELECT awards_enabled FROM activity_runtime WHERE id=1 FOR SHARE`).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return ErrActivityDisabled
	}
	return nil
}

type ActivityHealth struct {
	ProcessingEnabled bool       `json:"processing_enabled"`
	AwardsEnabled     bool       `json:"awards_enabled"`
	LastUsageLogID    int64      `json:"last_usage_log_id"`
	Pending           int64      `json:"pending_events"`
	Failed            int64      `json:"failed_events"`
	Oldest            *time.Time `json:"oldest_pending_at"`
	LastSuccess       *time.Time `json:"last_success_at"`
	LastError         string     `json:"last_error"`
}

func (s *ActivityService) Health(ctx context.Context) (*ActivityHealth, error) {
	out := &ActivityHealth{}
	err := s.db.QueryRowContext(ctx, `SELECT r.processing_enabled,r.awards_enabled,w.last_usage_log_id,(SELECT COUNT(*) FROM activity_consumption_outbox WHERE processed_at IS NULL),(SELECT COUNT(*) FROM activity_consumption_outbox WHERE processed_at IS NULL AND last_error<>''),(SELECT MIN(created_at) FROM activity_consumption_outbox WHERE processed_at IS NULL),w.last_success_at,w.last_error FROM activity_runtime r CROSS JOIN activity_worker_status w WHERE r.id=1 AND w.id=1`).Scan(&out.ProcessingEnabled, &out.AwardsEnabled, &out.LastUsageLogID, &out.Pending, &out.Failed, &out.Oldest, &out.LastSuccess, &out.LastError)
	return out, err
}

func (s *ActivityService) UpdateRuntime(ctx context.Context, actor int64, processingEnabled, awardsEnabled bool) (*ActivityHealth, error) {
	if awardsEnabled && !processingEnabled {
		return nil, errors.New("enable reward processing before enabling reward payouts")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE activity_runtime SET processing_enabled=$1, awards_enabled=$2, updated_at=NOW() WHERE id=1`, processingEnabled, awardsEnabled); err != nil {
		return nil, err
	}
	if err := consumptionAudit(ctx, tx, actor, "runtime:update", 1, map[string]bool{
		"processing_enabled": processingEnabled,
		"awards_enabled":     awardsEnabled,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Health(ctx)
}
