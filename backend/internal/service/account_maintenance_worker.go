package service

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"
)

func (s *AccountMaintenanceService) pullWorker() {
	for job := range s.pullQueue {
		s.processPull(context.Background(), job)
	}
}

func (s *AccountMaintenanceService) probeWorker() {
	for job := range s.probeQueue {
		s.processProbe(context.Background(), job)
	}
}

func (s *AccountMaintenanceService) processPull(ctx context.Context, job accountMaintenanceJob) {
	defer s.recoverMaintenanceJob(job, AccountMaintenanceKindPull)

	running, err := s.repo.MarkRunRunning(ctx, job.RunID)
	if err != nil {
		slog.Warn("account maintenance: mark pull running", "account_id", job.AccountID, "run_id", job.RunID, "error", err)
		return
	}
	if !running {
		return
	}

	account, err := s.accounts.GetAccount(ctx, job.AccountID)
	if err != nil {
		s.finishFailedRun(ctx, job, AccountMaintenanceKindPull, "读取账号失败："+accountMaintenanceErrorMessage(err, "unknown error"))
		return
	}

	pullCtx, cancel := context.WithTimeout(ctx, accountMaintenancePullTimeout)
	defer cancel()
	models, err := s.modelTester.FetchUpstreamSupportedModels(pullCtx, account)
	if err != nil {
		s.finishFailedRun(ctx, job, AccountMaintenanceKindPull, "拉取上游模型失败："+accountMaintenanceErrorMessage(err, "unknown error"))
		return
	}
	if len(models) == 0 {
		s.finishFailedRun(ctx, job, AccountMaintenanceKindPull, "上游未返回模型，账号模型配置未修改")
		return
	}

	// Avoid overwriting a concurrent whitelist edit made while the upstream
	// request was in flight.
	latest, err := s.accounts.GetAccount(ctx, job.AccountID)
	if err != nil {
		s.finishFailedRun(ctx, job, AccountMaintenanceKindPull, "读取账号失败："+accountMaintenanceErrorMessage(err, "unknown error"))
		return
	}
	originalMapping := accountMaintenanceRawModelMapping(account)
	if !sameAccountMaintenanceMapping(originalMapping, accountMaintenanceRawModelMapping(latest)) {
		s.finishFailedRun(ctx, job, AccountMaintenanceKindPull, "账号模型配置已变更，请重新拉取")
		return
	}

	mapping := buildPulledModelMapping(latest.Credentials["model_mapping"], models)
	if len(mapping) == 0 {
		s.finishFailedRun(ctx, job, AccountMaintenanceKindPull, "上游模型列表为空，账号模型配置未修改")
		return
	}
	if err := s.mappingWriter.UpdateModelMapping(ctx, job.AccountID, mapping); err != nil {
		s.finishFailedRun(ctx, job, AccountMaintenanceKindPull, "写入账号模型配置失败："+accountMaintenanceErrorMessage(err, "unknown error"))
		return
	}

	run := &AccountMaintenanceRun{
		ID:           job.RunID,
		AccountID:    job.AccountID,
		Kind:         AccountMaintenanceKindPull,
		Status:       AccountMaintenanceStatusSuccess,
		ModelCount:   len(models),
		SuccessCount: len(models),
	}
	if err := s.repo.FinishRun(ctx, run); err != nil {
		slog.Warn("account maintenance: finish pull run", "account_id", job.AccountID, "run_id", job.RunID, "error", err)
	}
	s.pruneRuns(ctx, job.AccountID, AccountMaintenanceKindPull, accountMaintenancePullRunRetention)
}

func (s *AccountMaintenanceService) processProbe(ctx context.Context, job accountMaintenanceJob) {
	defer s.recoverMaintenanceJob(job, AccountMaintenanceKindProbe)

	running, err := s.repo.MarkRunRunning(ctx, job.RunID)
	if err != nil {
		slog.Warn("account maintenance: mark probe running", "account_id", job.AccountID, "run_id", job.RunID, "error", err)
		return
	}
	if !running {
		return
	}

	account, err := s.accounts.GetAccount(ctx, job.AccountID)
	if err != nil {
		s.finishFailedRun(ctx, job, AccountMaintenanceKindProbe, "读取账号失败："+accountMaintenanceErrorMessage(err, "unknown error"))
		return
	}

	rawMapping := accountMaintenanceRawModelMapping(account)
	models := make([]string, 0, len(rawMapping))
	for model := range rawMapping {
		models = append(models, model)
	}
	if len(models) == 0 {
		fetchCtx, cancel := context.WithTimeout(ctx, accountMaintenancePullTimeout)
		models, err = s.modelTester.FetchUpstreamSupportedModels(fetchCtx, account)
		cancel()
		if err != nil {
			s.finishFailedRun(ctx, job, AccountMaintenanceKindProbe, "白名单为空且获取上游模型失败："+accountMaintenanceErrorMessage(err, "unknown error"))
			return
		}
	}
	if len(models) == 0 {
		s.finishFailedRun(ctx, job, AccountMaintenanceKindProbe, "没有可探测的模型：白名单为空且上游未返回模型")
		return
	}

	plans := buildAccountMaintenanceProbePlans(account, models)
	if len(plans) == 0 {
		s.finishFailedRun(ctx, job, AccountMaintenanceKindProbe, "没有可探测的模型")
		return
	}
	// Publish the denominator before the first model finishes so the row progress
	// bar is meaningful even when one model takes the full per-model timeout.
	if err := s.repo.UpdateRunProgress(ctx, job.RunID, len(plans), 0, 0, 0); err != nil {
		slog.Warn("account maintenance: initialize probe progress", "account_id", job.AccountID, "run_id", job.RunID, "error", err)
	}

	results := make([]AccountMaintenanceModelResult, 0, len(plans))
	successCount := 0
	failureCount := 0
	skippedCount := 0

	for index, plan := range plans {
		if plan.SkipReason != "" {
			skippedCount++
			results = append(results, AccountMaintenanceModelResult{
				Model:  plan.Model,
				Status: "skipped",
				Error:  plan.SkipReason,
			})
		} else {
			probeCtx, cancel := context.WithTimeout(ctx, accountMaintenanceProbeModelTimeout)
			testResult, testErr := s.modelTester.RunTestBackground(probeCtx, job.AccountID, plan.Model)
			cancel()
			switch {
			case testErr != nil:
				failureCount++
				results = append(results, AccountMaintenanceModelResult{
					Model:  plan.Model,
					Status: "failed",
					Error:  accountMaintenanceErrorMessage(testErr, "探测失败"),
				})
			case testResult == nil:
				failureCount++
				results = append(results, AccountMaintenanceModelResult{
					Model:  plan.Model,
					Status: "failed",
					Error:  "探测未返回结果",
				})
			case testResult.Status == "success":
				successCount++
				results = append(results, AccountMaintenanceModelResult{
					Model:     plan.Model,
					Status:    "success",
					LatencyMs: testResult.LatencyMs,
				})
			default:
				failureCount++
				results = append(results, AccountMaintenanceModelResult{
					Model:     plan.Model,
					Status:    "failed",
					LatencyMs: testResult.LatencyMs,
					Error:     accountMaintenanceErrorMessage(nil, testResult.ErrorMessage),
				})
			}
		}
		if err := s.repo.UpdateRunProgress(ctx, job.RunID, len(plans), successCount, failureCount, skippedCount); err != nil {
			slog.Warn("account maintenance: update probe progress", "account_id", job.AccountID, "run_id", job.RunID, "index", index, "error", err)
		}
	}

	status := AccountMaintenanceStatusSuccess
	errorMessage := ""
	if failureCount > 0 && successCount > 0 {
		status = AccountMaintenanceStatusPartial
		errorMessage = fmt.Sprintf("%d 个模型探测失败", failureCount)
	} else if failureCount > 0 {
		status = AccountMaintenanceStatusFailed
		errorMessage = fmt.Sprintf("%d 个模型探测失败", failureCount)
	}

	run := &AccountMaintenanceRun{
		ID:           job.RunID,
		AccountID:    job.AccountID,
		Kind:         AccountMaintenanceKindProbe,
		Status:       status,
		ModelCount:   len(plans),
		SuccessCount: successCount,
		FailureCount: failureCount,
		SkippedCount: skippedCount,
		ErrorMessage: errorMessage,
		Results:      results,
	}
	if err := s.repo.FinishRun(ctx, run); err != nil {
		slog.Warn("account maintenance: finish probe run", "account_id", job.AccountID, "run_id", job.RunID, "error", err)
	}
	s.pruneRuns(ctx, job.AccountID, AccountMaintenanceKindProbe, accountMaintenanceProbeReportRetention)

	if job.AutoDeleteFailedModels && failureCount > 0 {
		deleted, deleteErr := s.DeleteFailedModels(ctx, job.AccountID, job.RunID)
		switch {
		case deleteErr != nil:
			slog.Warn("account maintenance: auto delete failed models",
				"account_id", job.AccountID, "run_id", job.RunID, "error", deleteErr)
		case deleted != nil && deleted.DeletedCount > 0:
			slog.Info("account maintenance: auto deleted failed models",
				"account_id", job.AccountID, "run_id", job.RunID, "deleted", deleted.DeletedCount)
		}
	}
}

func (s *AccountMaintenanceService) finishFailedRun(ctx context.Context, job accountMaintenanceJob, kind, message string) {
	run := &AccountMaintenanceRun{
		ID:           job.RunID,
		AccountID:    job.AccountID,
		Kind:         kind,
		Status:       AccountMaintenanceStatusFailed,
		ErrorMessage: truncateAccountMaintenanceText(message, 2000),
	}
	if err := s.repo.FinishRun(ctx, run); err != nil {
		slog.Warn("account maintenance: finish failed run", "account_id", job.AccountID, "run_id", job.RunID, "kind", kind, "error", err)
	}
	s.pruneRuns(ctx, job.AccountID, kind, accountMaintenanceRetentionForKind(kind))
}

func (s *AccountMaintenanceService) pruneRuns(ctx context.Context, accountID int64, kind string, keep int) {
	if keep <= 0 {
		return
	}
	if err := s.repo.PruneCompletedRuns(ctx, accountID, kind, keep); err != nil {
		slog.Warn("account maintenance: prune runs", "account_id", accountID, "kind", kind, "error", err)
	}
}

func accountMaintenanceRetentionForKind(kind string) int {
	if kind == AccountMaintenanceKindProbe {
		return accountMaintenanceProbeReportRetention
	}
	return accountMaintenancePullRunRetention
}

func (s *AccountMaintenanceService) recoverMaintenanceJob(job accountMaintenanceJob, kind string) {
	recovered := recover()
	if recovered == nil {
		return
	}
	slog.Error("account maintenance: worker panic",
		"account_id", job.AccountID,
		"run_id", job.RunID,
		"kind", kind,
		"panic", recovered,
		"stack", string(debug.Stack()),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	run := &AccountMaintenanceRun{
		ID:           job.RunID,
		AccountID:    job.AccountID,
		Kind:         kind,
		Status:       AccountMaintenanceStatusFailed,
		ErrorMessage: fmt.Sprintf("内部错误：%v", recovered),
	}
	_ = s.repo.FinishRun(ctx, run)
	s.pruneRuns(ctx, job.AccountID, kind, accountMaintenanceRetentionForKind(kind))
}
