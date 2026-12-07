package service

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"
)

type maintenancePruneCall struct {
	AccountID int64
	Kind      string
	Keep      int
}

type fakeAccountMaintenanceRepo struct {
	nextID int64
	runs   map[int64]*AccountMaintenanceRun
	pruned []maintenancePruneCall
}

func newFakeAccountMaintenanceRepo() *fakeAccountMaintenanceRepo {
	return &fakeAccountMaintenanceRepo{runs: make(map[int64]*AccountMaintenanceRun)}
}

func (r *fakeAccountMaintenanceRepo) CreateQueuedRun(_ context.Context, accountID int64, kind string) (int64, error) {
	for _, run := range r.runs {
		if run.AccountID == accountID && (run.Status == AccountMaintenanceStatusQueued || run.Status == AccountMaintenanceStatusRunning) {
			return 0, ErrAccountMaintenanceActive
		}
	}
	r.nextID++
	now := time.Now()
	run := &AccountMaintenanceRun{
		ID:        r.nextID,
		AccountID: accountID,
		Kind:      kind,
		Status:    AccountMaintenanceStatusQueued,
		CreatedAt: now,
		UpdatedAt: now,
	}
	r.runs[run.ID] = run
	return run.ID, nil
}

func (r *fakeAccountMaintenanceRepo) MarkRunRunning(_ context.Context, runID int64) (bool, error) {
	run := r.runs[runID]
	if run == nil || run.Status != AccountMaintenanceStatusQueued {
		return false, nil
	}
	now := time.Now()
	run.Status = AccountMaintenanceStatusRunning
	run.StartedAt = &now
	run.UpdatedAt = now
	return true, nil
}

func (r *fakeAccountMaintenanceRepo) UpdateRunProgress(_ context.Context, runID int64, modelCount, successCount, failureCount, skippedCount int) error {
	run := r.runs[runID]
	if run != nil {
		run.ModelCount = modelCount
		run.SuccessCount = successCount
		run.FailureCount = failureCount
		run.SkippedCount = skippedCount
		run.UpdatedAt = time.Now()
	}
	return nil
}

func (r *fakeAccountMaintenanceRepo) FinishRun(_ context.Context, run *AccountMaintenanceRun) error {
	if run == nil {
		return errors.New("nil run")
	}
	stored := r.runs[run.ID]
	if stored == nil {
		stored = &AccountMaintenanceRun{ID: run.ID, AccountID: run.AccountID, Kind: run.Kind, CreatedAt: time.Now()}
		r.runs[run.ID] = stored
	}
	stored.Status = run.Status
	stored.ModelCount = run.ModelCount
	stored.SuccessCount = run.SuccessCount
	stored.FailureCount = run.FailureCount
	stored.SkippedCount = run.SkippedCount
	stored.ErrorMessage = run.ErrorMessage
	stored.Results = run.Results
	now := time.Now()
	stored.FinishedAt = &now
	stored.UpdatedAt = now
	return nil
}

func (r *fakeAccountMaintenanceRepo) FailQueuedRun(_ context.Context, runID int64, errorMessage string) error {
	run := r.runs[runID]
	if run != nil && run.Status == AccountMaintenanceStatusQueued {
		run.Status = AccountMaintenanceStatusFailed
		run.ErrorMessage = errorMessage
		now := time.Now()
		run.FinishedAt = &now
	}
	return nil
}

func (r *fakeAccountMaintenanceRepo) MarkInterruptedRuns(_ context.Context) error {
	for _, run := range r.runs {
		if run.Status == AccountMaintenanceStatusQueued || run.Status == AccountMaintenanceStatusRunning {
			run.Status = AccountMaintenanceStatusFailed
			run.ErrorMessage = "服务重启，任务已中断"
			now := time.Now()
			run.FinishedAt = &now
		}
	}
	return nil
}

func (r *fakeAccountMaintenanceRepo) LatestRunsForAccounts(_ context.Context, accountIDs []int64) (map[int64]map[string]*AccountMaintenanceRun, error) {
	out := make(map[int64]map[string]*AccountMaintenanceRun)
	for _, accountID := range accountIDs {
		var latestPull, latestProbe *AccountMaintenanceRun
		for _, run := range r.runs {
			if run.AccountID != accountID {
				continue
			}
			switch run.Kind {
			case AccountMaintenanceKindPull:
				if latestPull == nil || run.ID > latestPull.ID {
					latestPull = run
				}
			case AccountMaintenanceKindProbe:
				if latestProbe == nil || run.ID > latestProbe.ID {
					latestProbe = run
				}
			}
		}
		if latestPull != nil || latestProbe != nil {
			out[accountID] = map[string]*AccountMaintenanceRun{
				AccountMaintenanceKindPull:  latestPull,
				AccountMaintenanceKindProbe: latestProbe,
			}
		}
	}
	return out, nil
}

func (r *fakeAccountMaintenanceRepo) LatestCompletedProbeRunsForAccounts(_ context.Context, accountIDs []int64) (map[int64]*AccountMaintenanceRun, error) {
	out := make(map[int64]*AccountMaintenanceRun)
	for _, accountID := range accountIDs {
		var latest *AccountMaintenanceRun
		for _, run := range r.runs {
			if run.AccountID != accountID || run.Kind != AccountMaintenanceKindProbe {
				continue
			}
			if run.Status != AccountMaintenanceStatusSuccess && run.Status != AccountMaintenanceStatusPartial && run.Status != AccountMaintenanceStatusFailed {
				continue
			}
			if latest == nil || run.ID > latest.ID {
				latest = run
			}
		}
		if latest != nil {
			out[accountID] = latest
		}
	}
	return out, nil
}

func (r *fakeAccountMaintenanceRepo) ProbeReportCounts(_ context.Context, accountIDs []int64) (map[int64]int, error) {
	out := make(map[int64]int)
	for _, accountID := range accountIDs {
		for _, run := range r.runs {
			if run.AccountID == accountID && run.Kind == AccountMaintenanceKindProbe && run.Status != AccountMaintenanceStatusQueued && run.Status != AccountMaintenanceStatusRunning {
				out[accountID]++
			}
		}
	}
	return out, nil
}

func (r *fakeAccountMaintenanceRepo) ListCompletedProbeRuns(_ context.Context, accountID int64, limit int) ([]*AccountMaintenanceRun, error) {
	runs := make([]*AccountMaintenanceRun, 0)
	for _, run := range r.runs {
		if run.AccountID == accountID && run.Kind == AccountMaintenanceKindProbe && run.Status != AccountMaintenanceStatusQueued && run.Status != AccountMaintenanceStatusRunning {
			runs = append(runs, run)
		}
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].ID > runs[j].ID })
	if limit > 0 && len(runs) > limit {
		runs = runs[:limit]
	}
	return runs, nil
}

func (r *fakeAccountMaintenanceRepo) GetRun(_ context.Context, runID int64) (*AccountMaintenanceRun, error) {
	return r.runs[runID], nil
}

func (r *fakeAccountMaintenanceRepo) PruneCompletedRuns(_ context.Context, accountID int64, kind string, keep int) error {
	r.pruned = append(r.pruned, maintenancePruneCall{AccountID: accountID, Kind: kind, Keep: keep})
	return nil
}

type fakeAccountMaintenanceAccounts struct {
	accounts map[int64]*Account
}

func (f *fakeAccountMaintenanceAccounts) GetAccount(_ context.Context, id int64) (*Account, error) {
	if account, ok := f.accounts[id]; ok {
		return account, nil
	}
	return nil, errors.New("account not found")
}

func (f *fakeAccountMaintenanceAccounts) ListAccounts(_ context.Context, _, _ int, _, _, _, _ string, _ int64, _, _, _ string) ([]Account, int64, error) {
	out := make([]Account, 0, len(f.accounts))
	for _, account := range f.accounts {
		out = append(out, *account)
	}
	return out, int64(len(out)), nil
}

type fakeAccountMaintenanceWriter struct {
	calls []map[string]string
	err   error
}

func (f *fakeAccountMaintenanceWriter) UpdateModelMapping(_ context.Context, _ int64, mapping map[string]string) error {
	if f.err != nil {
		return f.err
	}
	copied := make(map[string]string, len(mapping))
	for key, value := range mapping {
		copied[key] = value
	}
	f.calls = append(f.calls, copied)
	return nil
}

type fakeAccountModelTester struct {
	upstream     []string
	upstreamErr  error
	results      map[string]*ScheduledTestResult
	resultErrors map[string]error
	probed       []string
	fetched      int
}

func (f *fakeAccountModelTester) FetchUpstreamSupportedModels(_ context.Context, _ *Account) ([]string, error) {
	f.fetched++
	return f.upstream, f.upstreamErr
}

func (f *fakeAccountModelTester) RunTestBackground(_ context.Context, _ int64, modelID string) (*ScheduledTestResult, error) {
	f.probed = append(f.probed, modelID)
	if err := f.resultErrors[modelID]; err != nil {
		return nil, err
	}
	if result := f.results[modelID]; result != nil {
		return result, nil
	}
	return &ScheduledTestResult{Status: "success", LatencyMs: 10}, nil
}

func newAccountMaintenanceTestService() (*AccountMaintenanceService, *fakeAccountMaintenanceRepo, *fakeAccountMaintenanceAccounts, *fakeAccountMaintenanceWriter, *fakeAccountModelTester) {
	repo := newFakeAccountMaintenanceRepo()
	accounts := &fakeAccountMaintenanceAccounts{accounts: make(map[int64]*Account)}
	writer := &fakeAccountMaintenanceWriter{}
	tester := &fakeAccountModelTester{
		results:      make(map[string]*ScheduledTestResult),
		resultErrors: make(map[string]error),
	}
	svc := NewAccountMaintenanceService(repo, accounts, writer, tester)
	return svc, repo, accounts, writer, tester
}

func TestProcessPullPreservesCustomMappings(t *testing.T) {
	svc, repo, accounts, writer, tester := newAccountMaintenanceTestService()
	accounts.accounts[1] = &Account{
		ID: 1,
		Credentials: map[string]any{
			"model_mapping": map[string]any{
				"old-whitelist": "old-whitelist",
				"alias":         "upstream-target",
			},
		},
	}
	tester.upstream = []string{"new-model", "old-whitelist", "alias"}
	runID, err := repo.CreateQueuedRun(context.Background(), 1, AccountMaintenanceKindPull)
	if err != nil {
		t.Fatal(err)
	}

	svc.processPull(context.Background(), accountMaintenanceJob{AccountID: 1, RunID: runID})

	if len(writer.calls) != 1 {
		t.Fatalf("expected one mapping write, got %d", len(writer.calls))
	}
	want := map[string]string{
		"alias":         "upstream-target",
		"new-model":     "new-model",
		"old-whitelist": "old-whitelist",
	}
	if len(writer.calls[0]) != len(want) {
		t.Fatalf("mapping mismatch: got=%#v want=%#v", writer.calls[0], want)
	}
	for key, value := range want {
		if writer.calls[0][key] != value {
			t.Fatalf("mapping mismatch: got=%#v want=%#v", writer.calls[0], want)
		}
	}
	run := repo.runs[runID]
	if run.Status != AccountMaintenanceStatusSuccess {
		t.Fatalf("run status = %q, want success", run.Status)
	}
	if len(repo.pruned) != 1 || repo.pruned[0].Kind != AccountMaintenanceKindPull || repo.pruned[0].Keep != 2 {
		t.Fatalf("unexpected prune calls: %#v", repo.pruned)
	}
}

func TestProcessPullFailureDoesNotWriteMapping(t *testing.T) {
	svc, repo, accounts, writer, tester := newAccountMaintenanceTestService()
	accounts.accounts[1] = &Account{ID: 1, Credentials: map[string]any{"model_mapping": map[string]any{"old": "old"}}}
	tester.upstreamErr = errors.New("upstream down")
	runID, err := repo.CreateQueuedRun(context.Background(), 1, AccountMaintenanceKindPull)
	if err != nil {
		t.Fatal(err)
	}

	svc.processPull(context.Background(), accountMaintenanceJob{AccountID: 1, RunID: runID})

	if len(writer.calls) != 0 {
		t.Fatalf("mapping must not be written on pull failure: %#v", writer.calls)
	}
	run := repo.runs[runID]
	if run.Status != AccountMaintenanceStatusFailed {
		t.Fatalf("run status = %q, want failed", run.Status)
	}
	if !strings.Contains(run.ErrorMessage, "拉取上游模型失败") {
		t.Fatalf("unexpected error: %q", run.ErrorMessage)
	}
}

func TestProcessProbeSkipsNonChatModels(t *testing.T) {
	svc, repo, accounts, _, tester := newAccountMaintenanceTestService()
	accounts.accounts[2] = &Account{
		ID: 2,
		Credentials: map[string]any{
			"model_mapping": map[string]any{
				"claude-sonnet-4": "claude-sonnet-4",
				"gpt-image-1":     "gpt-image-1",
				"alias":           "gpt-image-1",
			},
		},
	}
	tester.results["claude-sonnet-4"] = &ScheduledTestResult{Status: "success", LatencyMs: 25}
	runID, err := repo.CreateQueuedRun(context.Background(), 2, AccountMaintenanceKindProbe)
	if err != nil {
		t.Fatal(err)
	}

	svc.processProbe(context.Background(), accountMaintenanceJob{AccountID: 2, RunID: runID})

	if len(tester.probed) != 1 || tester.probed[0] != "claude-sonnet-4" {
		t.Fatalf("unexpected probed models: %#v", tester.probed)
	}
	run := repo.runs[runID]
	if run.Status != AccountMaintenanceStatusSuccess {
		t.Fatalf("run status = %q, want success", run.Status)
	}
	if run.ModelCount != 3 || run.SuccessCount != 1 || run.FailureCount != 0 || run.SkippedCount != 2 {
		t.Fatalf("unexpected counts: %#v", run)
	}
	statuses := make(map[string]string, len(run.Results))
	for _, result := range run.Results {
		statuses[result.Model] = result.Status
	}
	if statuses["claude-sonnet-4"] != "success" || statuses["gpt-image-1"] != "skipped" || statuses["alias"] != "skipped" {
		t.Fatalf("unexpected result statuses: %#v", statuses)
	}
	if len(repo.pruned) != 1 || repo.pruned[0].Kind != AccountMaintenanceKindProbe || repo.pruned[0].Keep != 2 {
		t.Fatalf("unexpected prune calls: %#v", repo.pruned)
	}
}

func TestProcessProbeEmptyWhitelistFetchesUpstream(t *testing.T) {
	svc, repo, accounts, _, tester := newAccountMaintenanceTestService()
	accounts.accounts[3] = &Account{ID: 3, Credentials: map[string]any{}}
	tester.upstream = []string{"gpt-4o", "text-embedding-3-small"}
	tester.results["gpt-4o"] = &ScheduledTestResult{Status: "success", LatencyMs: 8}
	runID, err := repo.CreateQueuedRun(context.Background(), 3, AccountMaintenanceKindProbe)
	if err != nil {
		t.Fatal(err)
	}

	svc.processProbe(context.Background(), accountMaintenanceJob{AccountID: 3, RunID: runID})

	if tester.fetched != 1 {
		t.Fatalf("fetch upstream calls = %d, want 1", tester.fetched)
	}
	if len(tester.probed) != 1 || tester.probed[0] != "gpt-4o" {
		t.Fatalf("unexpected probed models: %#v", tester.probed)
	}
	run := repo.runs[runID]
	if run.Status != AccountMaintenanceStatusSuccess || run.SuccessCount != 1 || run.SkippedCount != 1 {
		t.Fatalf("unexpected run: %#v", run)
	}
}

func TestProcessProbeFailureSummary(t *testing.T) {
	svc, repo, accounts, _, tester := newAccountMaintenanceTestService()
	accounts.accounts[4] = &Account{
		ID:          4,
		Credentials: map[string]any{"model_mapping": map[string]any{"gpt-4o": "gpt-4o"}},
	}
	tester.results["gpt-4o"] = &ScheduledTestResult{Status: "failed", ErrorMessage: "upstream 500", LatencyMs: 12}
	runID, err := repo.CreateQueuedRun(context.Background(), 4, AccountMaintenanceKindProbe)
	if err != nil {
		t.Fatal(err)
	}

	svc.processProbe(context.Background(), accountMaintenanceJob{AccountID: 4, RunID: runID})

	run := repo.runs[runID]
	if run.Status != AccountMaintenanceStatusFailed || run.FailureCount != 1 {
		t.Fatalf("unexpected run: %#v", run)
	}
	if !strings.Contains(run.ErrorMessage, "1 个模型探测失败") {
		t.Fatalf("unexpected error message: %q", run.ErrorMessage)
	}
	if len(run.Results) != 1 || run.Results[0].Status != "failed" || run.Results[0].Error != "upstream 500" {
		t.Fatalf("unexpected results: %#v", run.Results)
	}
}

func TestProcessProbeAutoDeletesFailedModels(t *testing.T) {
	svc, repo, accounts, writer, tester := newAccountMaintenanceTestService()
	accounts.accounts[5] = &Account{
		ID: 5,
		Credentials: map[string]any{
			"model_mapping": map[string]any{
				"gpt-4o":     "gpt-4o",
				"keep-model": "keep-model",
			},
		},
	}
	tester.results["gpt-4o"] = &ScheduledTestResult{Status: "failed", ErrorMessage: "upstream 500"}
	tester.results["keep-model"] = &ScheduledTestResult{Status: "success", LatencyMs: 10}
	runID, err := repo.CreateQueuedRun(context.Background(), 5, AccountMaintenanceKindProbe)
	if err != nil {
		t.Fatal(err)
	}

	svc.processProbe(context.Background(), accountMaintenanceJob{
		AccountID:              5,
		RunID:                  runID,
		AutoDeleteFailedModels: true,
	})

	run := repo.runs[runID]
	if run.Status != AccountMaintenanceStatusPartial || run.FailureCount != 1 || run.SuccessCount != 1 {
		t.Fatalf("unexpected run: %#v", run)
	}
	if len(writer.calls) != 1 {
		t.Fatalf("expected one mapping write, got %d", len(writer.calls))
	}
	if _, ok := writer.calls[0]["gpt-4o"]; ok {
		t.Fatalf("failed model still present: %#v", writer.calls[0])
	}
	if _, ok := writer.calls[0]["keep-model"]; !ok {
		t.Fatalf("successful model missing: %#v", writer.calls[0])
	}
}

func TestBuildAccountMaintenanceRowPullTimeFallback(t *testing.T) {
	account := &Account{
		ID:    10,
		Name:  "account",
		Extra: map[string]any{},
	}
	account.SetUpstreamModelMetadataSnapshot(UpstreamModelMetadataSnapshot{
		SyncedAt: "2026-01-02T03:04:05Z",
		Models:   map[string]UpstreamModelMetadata{"m": {ID: "m"}},
	})
	row := buildAccountMaintenanceRow(account, nil, 0)
	if row.LastPullAt == nil || row.LastPullStatus != AccountMaintenanceStatusSuccess {
		t.Fatalf("metadata fallback missing: %#v", row)
	}
	if got := row.LastPullAt.UTC().Format(time.RFC3339); got != "2026-01-02T03:04:05Z" {
		t.Fatalf("metadata time = %q", got)
	}

	active := &AccountMaintenanceRun{
		ID:        2,
		AccountID: 10,
		Kind:      AccountMaintenanceKindPull,
		Status:    AccountMaintenanceStatusQueued,
		CreatedAt: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC),
	}
	row = buildAccountMaintenanceRow(account, map[string]*AccountMaintenanceRun{AccountMaintenanceKindPull: active}, 0)
	if row.LastPullStatus != AccountMaintenanceStatusQueued {
		t.Fatalf("active run should win over metadata: %#v", row)
	}
}

func TestListModelsReadsWhitelistWithoutUpstreamRequest(t *testing.T) {
	svc, _, accounts, _, tester := newAccountMaintenanceTestService()
	accounts.accounts[7] = &Account{
		ID:   7,
		Name: "account-7",
		Credentials: map[string]any{
			"model_mapping": map[string]any{
				"zeta":         "zeta",
				"alias":        "upstream-alias",
				"empty-target": "",
				"":             "ignored",
			},
		},
	}

	result, err := svc.ListModels(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if result.AccountID != 7 || result.AccountName != "account-7" || result.Count != 3 {
		t.Fatalf("unexpected list header: %#v", result)
	}
	if len(result.Models) != 3 {
		t.Fatalf("models = %#v", result.Models)
	}
	if result.Models[0].Model != "alias" || result.Models[0].UpstreamModel != "upstream-alias" || !result.Models[0].Custom {
		t.Fatalf("custom mapping entry mismatch: %#v", result.Models[0])
	}
	if result.Models[1].Model != "empty-target" || result.Models[1].UpstreamModel != "empty-target" || result.Models[1].Custom {
		t.Fatalf("empty target should be identity: %#v", result.Models[1])
	}
	if result.Models[2].Model != "zeta" || result.Models[2].UpstreamModel != "zeta" || result.Models[2].Custom {
		t.Fatalf("identity entry mismatch: %#v", result.Models[2])
	}
	if tester.fetched != 0 {
		t.Fatalf("upstream fetches = %d, want 0", tester.fetched)
	}
}

func TestListModelsEmptyWhitelist(t *testing.T) {
	svc, _, accounts, _, _ := newAccountMaintenanceTestService()
	accounts.accounts[8] = &Account{ID: 8, Name: "empty"}

	result, err := svc.ListModels(context.Background(), 8)
	if err != nil {
		t.Fatal(err)
	}
	if result.Count != 0 || result.Models == nil || len(result.Models) != 0 {
		t.Fatalf("unexpected empty list: %#v", result)
	}
}

func TestBuildAccountMaintenanceRowProbeProgress(t *testing.T) {
	probe := &AccountMaintenanceRun{
		ID:           12,
		AccountID:    3,
		Kind:         AccountMaintenanceKindProbe,
		Status:       AccountMaintenanceStatusRunning,
		ModelCount:   10,
		SuccessCount: 4,
		FailureCount: 1,
		SkippedCount: 2,
		CreatedAt:    time.Now(),
	}
	row := buildAccountMaintenanceRow(&Account{ID: 3}, map[string]*AccountMaintenanceRun{
		AccountMaintenanceKindProbe: probe,
	}, 0)
	if row.ProbeModelCount != 10 || row.ProbeSuccessCount != 4 || row.ProbeFailureCount != 1 || row.ProbeSkippedCount != 2 {
		t.Fatalf("probe progress mismatch: %#v", row)
	}
	if row.LastProbeStatus != AccountMaintenanceStatusRunning {
		t.Fatalf("probe status = %q", row.LastProbeStatus)
	}
}

func TestOverallReportReturnsLatestCompletedProbePerAccount(t *testing.T) {
	svc, repo, accounts, _, _ := newAccountMaintenanceTestService()
	accounts.accounts[1] = &Account{ID: 1, Name: "account-a", Platform: PlatformOpenAI}
	accounts.accounts[2] = &Account{ID: 2, Name: "account-b", Platform: PlatformAnthropic}
	older := time.Now().Add(-time.Hour)
	repo.runs[10] = &AccountMaintenanceRun{
		ID:           10,
		AccountID:    1,
		Kind:         AccountMaintenanceKindProbe,
		Status:       AccountMaintenanceStatusFailed,
		ModelCount:   1,
		FailureCount: 1,
		Results:      []AccountMaintenanceModelResult{{Model: "old-model", Status: "failed"}},
		CreatedAt:    older,
	}
	repo.runs[11] = &AccountMaintenanceRun{
		ID:           11,
		AccountID:    1,
		Kind:         AccountMaintenanceKindProbe,
		Status:       AccountMaintenanceStatusPartial,
		ModelCount:   2,
		SuccessCount: 1,
		FailureCount: 1,
		Results: []AccountMaintenanceModelResult{
			{Model: "gpt-4o", Status: "success"},
			{Model: "broken", Status: "failed"},
		},
		CreatedAt: time.Now(),
	}

	result, err := svc.OverallReport(context.Background(), AccountMaintenanceListParams{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 2 || len(result.Items) != 2 {
		t.Fatalf("unexpected page: %#v", result)
	}
	items := make(map[int64]AccountMaintenanceOverallReportItem, len(result.Items))
	for _, item := range result.Items {
		items[item.AccountID] = item
	}
	withReport := items[1]
	if withReport.Report == nil || withReport.Report.ID != 11 {
		t.Fatalf("expected latest report 11, got %#v", withReport.Report)
	}
	if len(withReport.Report.Results) != 2 || withReport.Report.Results[1].Model != "broken" {
		t.Fatalf("unexpected report results: %#v", withReport.Report.Results)
	}
	withoutReport := items[2]
	if withoutReport.AccountName != "account-b" || withoutReport.Report != nil {
		t.Fatalf("unexpected account without report: %#v", withoutReport)
	}
}

func TestDeleteFailedModelsRemovesOnlyFailedWhitelistKeys(t *testing.T) {
	svc, repo, accounts, writer, _ := newAccountMaintenanceTestService()
	repo.runs[5] = &AccountMaintenanceRun{
		ID:        5,
		AccountID: 1,
		Kind:      AccountMaintenanceKindProbe,
		Status:    AccountMaintenanceStatusPartial,
		Results: []AccountMaintenanceModelResult{
			{Model: "broken-a", Status: "failed"},
			{Model: "ok-model", Status: "success"},
			{Model: "image-model", Status: "skipped"},
		},
	}
	accounts.accounts[1] = &Account{
		ID: 1,
		Credentials: map[string]any{
			"model_mapping": map[string]any{
				"broken-a":    "broken-a",
				"ok-model":    "ok-model",
				"image-model": "image-model",
				"alias":       "upstream-target",
			},
		},
	}

	result, err := svc.DeleteFailedModels(context.Background(), 1, 5)
	if err != nil {
		t.Fatal(err)
	}
	if result.DeletedCount != 1 || result.MissingCount != 0 || result.RemainingCount != 3 {
		t.Fatalf("unexpected result: %#v", result)
	}
	if len(result.Models) != 1 || result.Models[0] != "broken-a" {
		t.Fatalf("unexpected deleted models: %#v", result.Models)
	}
	if len(writer.calls) != 1 {
		t.Fatalf("expected one mapping write, got %d", len(writer.calls))
	}
	if _, ok := writer.calls[0]["broken-a"]; ok {
		t.Fatalf("failed model still present: %#v", writer.calls[0])
	}
	for _, key := range []string{"ok-model", "image-model", "alias"} {
		if _, ok := writer.calls[0][key]; !ok {
			t.Fatalf("expected %q to remain: %#v", key, writer.calls[0])
		}
	}
}

func TestDeleteFailedModelsRejectsEmptyWhitelist(t *testing.T) {
	svc, repo, accounts, writer, _ := newAccountMaintenanceTestService()
	repo.runs[6] = &AccountMaintenanceRun{
		ID:        6,
		AccountID: 2,
		Kind:      AccountMaintenanceKindProbe,
		Status:    AccountMaintenanceStatusFailed,
		Results: []AccountMaintenanceModelResult{
			{Model: "broken-a", Status: "failed"},
		},
	}
	accounts.accounts[2] = &Account{
		ID:          2,
		Credentials: map[string]any{"model_mapping": map[string]any{"broken-a": "broken-a"}},
	}

	if _, err := svc.DeleteFailedModels(context.Background(), 2, 6); !errors.Is(err, ErrAccountMaintenanceWhitelistEmpty) {
		t.Fatalf("err = %v, want ErrAccountMaintenanceWhitelistEmpty", err)
	}
	if len(writer.calls) != 0 {
		t.Fatalf("unexpected mapping write: %#v", writer.calls)
	}
}

func TestDeleteFailedModelsIgnoresMissingKeys(t *testing.T) {
	svc, repo, accounts, writer, _ := newAccountMaintenanceTestService()
	repo.runs[7] = &AccountMaintenanceRun{
		ID:        7,
		AccountID: 3,
		Kind:      AccountMaintenanceKindProbe,
		Status:    AccountMaintenanceStatusFailed,
		Results: []AccountMaintenanceModelResult{
			{Model: "already-gone", Status: "failed"},
		},
	}
	accounts.accounts[3] = &Account{
		ID:          3,
		Credentials: map[string]any{"model_mapping": map[string]any{"ok-model": "ok-model"}},
	}

	result, err := svc.DeleteFailedModels(context.Background(), 3, 7)
	if err != nil {
		t.Fatal(err)
	}
	if result.DeletedCount != 0 || result.MissingCount != 1 || result.RemainingCount != 1 {
		t.Fatalf("unexpected result: %#v", result)
	}
	if len(writer.calls) != 0 {
		t.Fatalf("unexpected mapping write: %#v", writer.calls)
	}
}
