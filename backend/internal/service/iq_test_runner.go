package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
)

const iqTestWorkers = 4

const iqTestClientRequestIDHeader = "X-Client-Request-ID"

func (s *IQTestService) signal() {
	for i := 0; i < iqTestWorkers; i++ {
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
}

func (s *IQTestService) Start() {
	s.once.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		s.cancel = cancel
		for i := 0; i < iqTestWorkers; i++ {
			s.wg.Add(1)
			go s.worker(ctx)
		}
		s.wg.Add(1)
		go s.scheduler(ctx)
	})
}

func (s *IQTestService) Stop() {
	if s == nil {
		return
	}
	s.stop.Do(func() {
		if s.cancel != nil {
			s.cancel()
		}
		s.wg.Wait()
	})
}

func (s *IQTestService) worker(ctx context.Context) {
	defer s.wg.Done()
	poll := time.NewTicker(time.Second)
	defer poll.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		run, err := s.repo.Claim(ctx)
		if err != nil {
			slog.Warn("iq test claim failed", "error", err)
		}
		if run != nil {
			s.execute(ctx, run)
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-poll.C:
		}
	}
}

func (s *IQTestService) scheduler(ctx context.Context) {
	defer s.wg.Done()
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	s.scan(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.scan(ctx)
		}
	}
}

func (s *IQTestService) scan(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := s.repo.Recover(ctx); err != nil {
		slog.Warn("iq test recovery failed", "error", err)
	}
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		slog.Warn("iq test config load failed", "error", err)
		return
	}
	s.maybeAutoCleanup(ctx, cfg)
	if !cfg.SchedulerEnabled {
		return
	}
	due, err := s.repo.ListDueTargets(ctx, time.Now(), 50)
	if err != nil {
		slog.Warn("iq test due target scan failed", "error", err)
		return
	}
	var triggers errgroup.Group
	triggers.SetLimit(4)
	for i := range due {
		target := due[i]
		if ctx.Err() != nil {
			break
		}
		triggers.Go(func() error {
			decision := s.decide(ctx, cfg, &target)
			if err := s.repo.EnqueueScheduled(ctx, target.ID, *target.NextRunAt, decision); err != nil {
				slog.Warn("iq test scheduled enqueue failed", "target_id", target.ID, "error", err)
			}
			return nil
		})
	}
	_ = triggers.Wait()
	s.signal()
}

func (s *IQTestService) decide(ctx context.Context, cfg *IQTestConfig, target *IQTestTarget) IQTestEnqueueDecision {
	health := s.checkTargetHealth(ctx, target)
	if health != IQTestHealthOK {
		return IQTestEnqueueDecision{SkipReason: health}
	}
	if !s.withinActiveHours(target, time.Now()) {
		return IQTestEnqueueDecision{SkipReason: "outside_active_hours"}
	}
	if target.TrafficGateMinutes > 0 {
		since := time.Now().Add(-time.Duration(target.TrafficGateMinutes) * time.Minute)
		logs, _, err := s.usage.ListWithFilters(ctx,
			pagination.PaginationParams{Page: 1, PageSize: 20},
			usagestats.UsageLogFilters{GroupID: target.GroupID, StartTime: &since})
		if err != nil {
			slog.Warn("iq test traffic gate lookup failed", "target_id", target.ID, "error", err)
		} else {
			recent := false
			for _, log := range logs {
				if log.APIKeyID != target.APIKeyID {
					recent = true
					break
				}
			}
			if !recent {
				return IQTestEnqueueDecision{SkipReason: "no_recent_traffic"}
			}
		}
	}
	model, effort, ok := pickIQTestModel(target)
	if !ok {
		return IQTestEnqueueDecision{SkipReason: "invalid_model_pool"}
	}
	prompt := cfg.Prompt
	if cfg.PromptMode == IQTestPromptModeVariants && len(cfg.PromptVariants) > 0 {
		prompt = cfg.PromptVariants[rand.IntN(len(cfg.PromptVariants))]
	}
	return IQTestEnqueueDecision{
		Model:           model,
		ReasoningEffort: effort,
		ActualPrompt:    prompt,
		PromptVersion:   cfg.PromptVersion,
	}
}

func pickIQTestModel(target *IQTestTarget) (model, effort string, ok bool) {
	if len(target.ModelPool) == 0 {
		return "", "", false
	}
	idx := 0
	if target.Rotation == IQTestRotationRandom {
		idx = rand.IntN(len(target.ModelPool))
	} else {
		idx = target.RotationCursor % len(target.ModelPool)
		if idx < 0 {
			idx += len(target.ModelPool)
		}
	}
	item := target.ModelPool[idx]
	return item.Model, item.ReasoningEffort, true
}

func (s *IQTestService) withinActiveHours(target *IQTestTarget, now time.Time) bool {
	if target.ActiveStartHour == nil || target.ActiveEndHour == nil {
		return true
	}
	start, end := *target.ActiveStartHour, *target.ActiveEndHour
	if start == end {
		return true
	}
	loc := s.location
	if loc == nil {
		loc = time.UTC
	}
	hour := now.In(loc).Hour()
	if start < end {
		return hour >= start && hour < end
	}
	return hour >= start || hour < end
}

func (s *IQTestService) checkTargetHealth(ctx context.Context, target *IQTestTarget) string {
	var group *Group
	if s.admin != nil {
		g, err := s.admin.GetGroup(ctx, target.GroupID)
		if err == nil {
			group = g
		}
	}
	var key *APIKey
	if s.apiKeys != nil {
		k, err := s.apiKeys.GetByID(ctx, target.APIKeyID)
		if err == nil {
			key = k
		}
	}
	return s.evaluateTargetHealth(group, key, target)
}

func (s *IQTestService) evaluateTargetHealth(group *Group, key *APIKey, target *IQTestTarget) string {
	if group == nil {
		return IQTestHealthGroupMissing
	}
	if group.Status != StatusActive {
		return IQTestHealthGroupInactive
	}
	if key == nil {
		return IQTestHealthKeyMissing
	}
	if key.GroupID == nil || *key.GroupID != target.GroupID {
		return IQTestHealthKeyGroupMismatch
	}
	if key.Status != StatusActive {
		return IQTestHealthKeyInactive
	}
	if s.apiKeys != nil {
		if err := s.apiKeys.CheckAPIKeyQuotaAndExpiry(key); err != nil {
			return IQTestHealthKeyInactive
		}
	}
	return IQTestHealthOK
}

func healthErrorCode(health string) string {
	switch health {
	case IQTestHealthGroupMissing, IQTestHealthGroupInactive:
		return "IQ_TEST_GROUP_UNAVAILABLE"
	case IQTestHealthKeyMissing, IQTestHealthKeyInactive:
		return "IQ_TEST_KEY_UNAVAILABLE"
	case IQTestHealthKeyGroupMismatch:
		return "IQ_TEST_KEY_GROUP_MISMATCH"
	default:
		return "IQ_TEST_INVALID"
	}
}

func healthErrorMessage(health string) string {
	switch health {
	case IQTestHealthGroupMissing:
		return "Target group no longer exists"
	case IQTestHealthGroupInactive:
		return "Target group is inactive"
	case IQTestHealthKeyMissing:
		return "API key no longer exists"
	case IQTestHealthKeyInactive:
		return "API key is disabled, expired or out of quota"
	case IQTestHealthKeyGroupMismatch:
		return "API key does not belong to the target group"
	default:
		return "Target is unavailable"
	}
}

func (s *IQTestService) maybeAutoCleanup(ctx context.Context, cfg *IQTestConfig) {
	if !cfg.CleanupEnabled {
		return
	}
	now := time.Now()
	if cfg.LastCleanupAt != nil && now.Before(cfg.LastCleanupAt.Add(time.Duration(cfg.CleanupIntervalHours)*time.Hour)) {
		return
	}
	if _, ran, err := s.runCleanup(ctx, cfg, false); err != nil && ran {
		slog.Warn("iq test automatic cleanup failed", "error", err)
	}
}

func (s *IQTestService) runCleanup(ctx context.Context, cfg *IQTestConfig, manual bool) (int64, bool, error) {
	owner := uuid.NewString()
	release, ok := tryAcquireSingletonLeaderLock(ctx, s.lockCache, s.db, IQTestCleanupLockKey, owner, 10*time.Minute)
	if !ok {
		if manual {
			return 0, false, ErrIQTestCleanupRunning
		}
		return 0, false, nil
	}
	defer release()

	var total int64
	cleanupErr := func() error {
		for _, step := range []func(context.Context, int) (int64, error){
			func(c context.Context, limit int) (int64, error) {
				return s.repo.CleanupBatchAge(c, cfg.RetentionDays, limit)
			},
			func(c context.Context, limit int) (int64, error) {
				return s.repo.CleanupBatchFailed(c, cfg.FailedRetentionDays, limit)
			},
		} {
			for {
				n, err := step(ctx, IQTestCleanupBatchSize)
				if err != nil {
					return err
				}
				total += n
				if n < int64(IQTestCleanupBatchSize) {
					break
				}
			}
		}
		if cfg.RetentionPerTarget > 0 {
			for {
				n, err := s.repo.CleanupBatchCount(ctx, cfg.RetentionPerTarget, IQTestCleanupBatchSize)
				if err != nil {
					return err
				}
				total += n
				if n < int64(IQTestCleanupBatchSize) {
					break
				}
			}
		}
		return nil
	}()

	errMsg := ""
	if cleanupErr != nil {
		errMsg = truncatePelicanMessage(cleanupErr.Error())
	}
	saveCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.repo.UpdateCleanupResult(saveCtx, time.Now(), total, errMsg); err != nil {
		slog.Warn("iq test cleanup result save failed", "error", err)
	}
	if total > 0 {
		s.publicCache.invalidate()
	}
	return total, true, cleanupErr
}

func (s *IQTestService) execute(parent context.Context, run *IQTestRun) {
	deadline := time.Now().Add(600 * time.Second)
	if run.DeadlineAt != nil {
		deadline = *run.DeadlineAt
	}
	ctx, cancel := context.WithDeadline(parent, deadline)
	defer cancel()
	var lost atomic.Bool
	var requestID string
	maxRetries := 0
	heartDone := make(chan struct{})
	var heartWG sync.WaitGroup
	heartWG.Add(1)
	go func() {
		defer heartWG.Done()
		interval := s.heartbeatInterval
		if interval <= 0 {
			interval = 10 * time.Second
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-heartDone:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				hbCtx, hbCancel := context.WithTimeout(ctx, 5*time.Second)
				ok, err := s.repo.Heartbeat(hbCtx, run.ID, run.WorkerToken)
				hbCancel()
				if err != nil || !ok {
					lost.Store(true)
					cancel()
					return
				}
			}
		}
	}()
	defer func() {
		close(heartDone)
		heartWG.Wait()
	}()

	fail := func(code, message string) {
		if lost.Load() {
			return
		}
		save, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		safeMessage := truncatePelicanMessage(redactPelicanSecrets(message))
		if maxRetries > 0 {
			requeued, err := s.repo.RequeueRun(save, run.ID, run.WorkerToken, code, safeMessage, maxRetries)
			if err != nil {
				slog.Warn("iq test requeue failed", "run_id", run.ID, "error", err)
			} else if requeued {
				s.publicCache.invalidate()
				s.signal()
				return
			}
		}
		ok, err := s.repo.FailRun(save, run.ID, run.WorkerToken, code, safeMessage)
		if err != nil {
			slog.Warn("iq test failure update failed", "run_id", run.ID, "error", err)
		} else if ok {
			if requestID != "" {
				if accountID := s.resolveRunAccountID(requestID, run.APIKeyID); accountID != nil {
					if updateErr := s.repo.SetRunAccount(save, run.ID, *accountID); updateErr != nil {
						slog.Warn("iq test run account update failed", "run_id", run.ID, "error", updateErr)
					}
				}
			}
			s.publicCache.invalidate()
		}
		s.signal()
	}

	group, _ := func() (*Group, error) {
		if s.admin == nil {
			return nil, errors.New("admin service unavailable")
		}
		return s.admin.GetGroup(ctx, run.GroupID)
	}()
	key, _ := func() (*APIKey, error) {
		if s.apiKeys == nil {
			return nil, errors.New("api key service unavailable")
		}
		return s.apiKeys.GetByID(ctx, run.APIKeyID)
	}()
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		if lost.Load() {
			return
		}
		fail("IQ_TEST_INVALID", "IQ test configuration is unavailable")
		return
	}
	maxRetries = cfg.MaxRetries
	health := s.evaluateTargetHealth(group, key, &IQTestTarget{GroupID: run.GroupID})
	if health != IQTestHealthOK {
		fail(healthErrorCode(health), healthErrorMessage(health))
		return
	}
	base := cfg.BaseURLOverride
	if base == "" {
		frontendURL := ""
		if s.settings != nil {
			frontendURL = s.settings.GetFrontendURL(ctx)
		}
		base, _, err = s.pelican.ResolveBaseURL(ctx, "", frontendURL, "")
		if err != nil {
			fail("BASE_URL_UNAVAILABLE", err.Error())
			return
		}
	}
	req, err := buildIQTestRequest(ctx, base, key.Key, run.Protocol, run.Model, run.ReasoningEffort, run.ActualPrompt, cfg.MaxOutputTokens)
	if err != nil {
		if errors.Is(err, errIQTestReasoningParams) || errors.Is(err, errIQTestUnsupportedProtocol) {
			fail("IQ_TEST_INVALID", err.Error())
		} else {
			fail("BASE_URL_UNAVAILABLE", err.Error())
		}
		return
	}
	apiProtocol, err := iqTestAPIProtocolConstant(run.Protocol)
	if err != nil {
		fail("IQ_TEST_INVALID", err.Error())
		return
	}
	requestStart := time.Now()
	resp, err := s.client.Do(req)
	if err != nil {
		if lost.Load() {
			return
		}
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				fail("WORKER_LOST", "run deadline exceeded")
			}
			return
		}
		fail("UPSTREAM_UNREACHABLE", err.Error())
		return
	}
	defer resp.Body.Close()
	requestID = strings.TrimSpace(resp.Header.Get(iqTestClientRequestIDHeader))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		fail(fmt.Sprintf("UPSTREAM_HTTP_%d", resp.StatusCode), extractPelicanErrorMessage(body))
		return
	}
	tmp := &OperationsResult{}
	html, err := operationsReadStream(resp.Body, apiProtocol, tmp, requestStart)
	if err != nil {
		if lost.Load() {
			return
		}
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				fail("WORKER_LOST", "run deadline exceeded")
			}
			return
		}
		code := "STREAM_FAILED"
		if strings.Contains(err.Error(), "complete HTML document") {
			code = "HTML_NOT_FOUND"
		} else if strings.Contains(err.Error(), "exceeds size limit") {
			code = "HTML_TOO_LARGE"
		}
		fail(code, err.Error())
		return
	}
	if len(html) > IQTestMaxHTMLBytes {
		fail("HTML_TOO_LARGE", "generated HTML exceeds 2 MiB")
		return
	}
	if lost.Load() {
		return
	}
	run.FirstTextMs = tmp.FirstTextMs
	run.FirstReasoningMs = tmp.FirstReasoningMs
	run.TTFTMs = tmp.TTFTMs
	run.DurationMs = tmp.UpstreamDurationMs
	run.InputTokens = tmp.InputTokens
	run.OutputTokens = tmp.OutputTokens
	run.ReasoningTokens = tmp.ReasoningTokens
	run.TPS = tmp.TPS
	run.AccountID = s.resolveRunAccountID(requestID, run.APIKeyID)
	size := int64(len(html))
	run.HTMLBytes = &size
	sum := sha256.Sum256([]byte(html))
	save, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	ok, err := s.repo.CompleteRun(save, run, html, hex.EncodeToString(sum[:]))
	if err != nil {
		slog.Warn("iq test completion save failed", "run_id", run.ID, "error", err)
		return
	}
	if ok {
		s.publicCache.invalidate()
	}
	s.signal()
}

func (s *IQTestService) resolveRunAccountID(requestID string, apiKeyID int64) *int64 {
	requestID = strings.TrimSpace(requestID)
	if requestID == "" || apiKeyID <= 0 || s.usage == nil {
		return nil
	}
	lookupCtx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	for {
		logs, _, err := s.usage.ListWithFilters(lookupCtx, pagination.PaginationParams{Page: 1, PageSize: 1}, usagestats.UsageLogFilters{
			APIKeyID:  apiKeyID,
			RequestID: "client:" + requestID,
		})
		if err == nil && len(logs) > 0 && logs[0].AccountID > 0 {
			id := logs[0].AccountID
			return &id
		}
		select {
		case <-lookupCtx.Done():
			return nil
		case <-time.After(100 * time.Millisecond):
		}
	}
}
