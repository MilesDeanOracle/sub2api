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
	nextID               int64
	runs                 map[int64]*AccountMaintenanceRun
	pruned               []maintenancePruneCall
	latestProbeStatuses  []string
	latestProbeStatusErr error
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

func (r *fakeAccountMaintenanceRepo) InsertFinishedRun(_ context.Context, run *AccountMaintenanceRun) error {
	r.nextID++
	stored := *run
	stored.ID = r.nextID
	if stored.CreatedAt.IsZero() {
		stored.CreatedAt = time.Now()
	}
	stored.UpdatedAt = time.Now()
	r.runs[stored.ID] = &stored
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

func (r *fakeAccountMaintenanceRepo) AccountIDsByLatestProbeStatus(_ context.Context, status string) ([]int64, error) {
	r.latestProbeStatuses = append(r.latestProbeStatuses, status)
	if r.latestProbeStatusErr != nil {
		return nil, r.latestProbeStatusErr
	}
	latest := make(map[int64]*AccountMaintenanceRun)
	for _, run := range r.runs {
		if run.Kind != AccountMaintenanceKindProbe {
			continue
		}
		if current := latest[run.AccountID]; current == nil || run.ID > current.ID {
			latest[run.AccountID] = run
		}
	}
	ids := make([]int64, 0, len(latest))
	for accountID, run := range latest {
		if run.Status == status {
			ids = append(ids, accountID)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, nil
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
	// afterGet, when set, runs after each read with the 1-based read number, to
	// simulate the account changing between two reads of the same job.
	afterGet func(call int)
	getCalls int

	listParams        AccountMaintenanceListParams
	listCalls         int
	onlyAccountIDs    []int64
	excludeAccountIDs []int64
	excludeGroupIDs   []int64
	options           *AccountMaintenanceBlacklistOptions
	optionsErr        error
}

func (f *fakeAccountMaintenanceAccounts) GetAccount(_ context.Context, id int64) (*Account, error) {
	account, ok := f.accounts[id]
	if !ok {
		return nil, errors.New("account not found")
	}
	f.getCalls++
	if f.afterGet != nil {
		f.afterGet(f.getCalls)
	}
	return account, nil
}

func (f *fakeAccountMaintenanceAccounts) ListAccountsForMaintenance(_ context.Context, params AccountMaintenanceListParams, onlyAccountIDs []int64, blacklist AccountMaintenanceBlacklist) ([]Account, int64, error) {
	f.listCalls++
	f.listParams = params
	f.onlyAccountIDs = onlyAccountIDs
	f.excludeAccountIDs = blacklist.AccountIDs
	f.excludeGroupIDs = blacklist.GroupIDs

	only := make(map[int64]struct{}, len(onlyAccountIDs))
	for _, id := range onlyAccountIDs {
		only[id] = struct{}{}
	}
	excludedAccounts := make(map[int64]struct{}, len(blacklist.AccountIDs))
	for _, id := range blacklist.AccountIDs {
		excludedAccounts[id] = struct{}{}
	}
	excludedGroups := make(map[int64]struct{}, len(blacklist.GroupIDs))
	for _, id := range blacklist.GroupIDs {
		excludedGroups[id] = struct{}{}
	}
	out := make([]Account, 0, len(f.accounts))
	for _, account := range f.accounts {
		if len(only) > 0 {
			if _, ok := only[account.ID]; !ok {
				continue
			}
		}
		if _, excluded := excludedAccounts[account.ID]; excluded {
			continue
		}
		hidden := false
		for _, groupID := range account.GroupIDs {
			if _, excluded := excludedGroups[groupID]; excluded {
				hidden = true
				break
			}
		}
		if !hidden {
			out = append(out, *account)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, int64(len(out)), nil
}

func (f *fakeAccountMaintenanceAccounts) BlacklistOptions(_ context.Context) (*AccountMaintenanceBlacklistOptions, error) {
	if f.optionsErr != nil {
		return nil, f.optionsErr
	}
	return f.options, nil
}

type fakeAccountMaintenanceSettings struct {
	values map[string]string
	getErr error
	setErr error
}

func (f *fakeAccountMaintenanceSettings) GetValue(_ context.Context, key string) (string, error) {
	if f.getErr != nil {
		return "", f.getErr
	}
	value, ok := f.values[key]
	if !ok {
		return "", ErrSettingNotFound
	}
	return value, nil
}

func (f *fakeAccountMaintenanceSettings) Set(_ context.Context, key, value string) error {
	if f.setErr != nil {
		return f.setErr
	}
	f.values[key] = value
	return nil
}

type fakeAccountMaintenanceWriter struct {
	calls []map[string]string
	err   error
	// trace, when set, records each write so a test can check the order of steps.
	trace *[]string
}

func (f *fakeAccountMaintenanceWriter) UpdateModelMapping(_ context.Context, _ int64, mapping map[string]string) error {
	if f.err != nil {
		return f.err
	}
	if f.trace != nil {
		*f.trace = append(*f.trace, "pull")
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
	// trace, when set, records each probe so a test can check the order of steps.
	trace *[]string
}

func (f *fakeAccountModelTester) FetchUpstreamSupportedModels(_ context.Context, _ *Account) ([]string, error) {
	f.fetched++
	return f.upstream, f.upstreamErr
}

func (f *fakeAccountModelTester) RunTestBackground(_ context.Context, _ int64, modelID string) (*ScheduledTestResult, error) {
	f.probed = append(f.probed, modelID)
	if f.trace != nil {
		*f.trace = append(*f.trace, "probe:"+modelID)
	}
	if err := f.resultErrors[modelID]; err != nil {
		return nil, err
	}
	if result := f.results[modelID]; result != nil {
		return result, nil
	}
	return &ScheduledTestResult{Status: "success", LatencyMs: 10}, nil
}

func newAccountMaintenanceTestService() (*AccountMaintenanceService, *fakeAccountMaintenanceRepo, *fakeAccountMaintenanceAccounts, *fakeAccountMaintenanceWriter, *fakeAccountModelTester) {
	svc, repo, accounts, writer, tester, _ := newAccountMaintenanceTestServiceWithSettings()
	return svc, repo, accounts, writer, tester
}

func newAccountMaintenanceTestServiceWithSettings() (*AccountMaintenanceService, *fakeAccountMaintenanceRepo, *fakeAccountMaintenanceAccounts, *fakeAccountMaintenanceWriter, *fakeAccountModelTester, *fakeAccountMaintenanceSettings) {
	repo := newFakeAccountMaintenanceRepo()
	accounts := &fakeAccountMaintenanceAccounts{accounts: make(map[int64]*Account)}
	writer := &fakeAccountMaintenanceWriter{}
	tester := &fakeAccountModelTester{
		results:      make(map[string]*ScheduledTestResult),
		resultErrors: make(map[string]error),
	}
	settings := &fakeAccountMaintenanceSettings{values: make(map[string]string)}
	svc := NewAccountMaintenanceService(repo, accounts, writer, tester, settings)
	return svc, repo, accounts, writer, tester, settings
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

// probeService prepares an account whose whitelist is stale on purpose, so a test
// can tell whether the probe used the old whitelist or the freshly pulled one.
func probeService(accountID int64, whitelist map[string]any) (*AccountMaintenanceService, *fakeAccountMaintenanceRepo, *fakeAccountMaintenanceAccounts, *fakeAccountMaintenanceWriter, *fakeAccountModelTester) {
	svc, repo, accounts, writer, tester := newAccountMaintenanceTestService()
	accounts.accounts[accountID] = &Account{ID: accountID, Credentials: map[string]any{"model_mapping": whitelist}}
	return svc, repo, accounts, writer, tester
}

// recordedPullRuns returns the pull runs a probe wrote as already-finished runs.
func recordedPullRuns(repo *fakeAccountMaintenanceRepo, probeRunID int64) []*AccountMaintenanceRun {
	runs := make([]*AccountMaintenanceRun, 0, 1)
	for _, run := range repo.runs {
		if run.Kind == AccountMaintenanceKindPull && run.ID != probeRunID {
			runs = append(runs, run)
		}
	}
	return runs
}

func TestProcessProbePullsTheAccountBeforeProbing(t *testing.T) {
	svc, repo, _, writer, tester := probeService(1, map[string]any{
		"stale-model": "stale-model", // an old whitelist entry the upstream no longer has
		"alias":       "upstream-alias",
		"gpt-4o":      "gpt-4o",
	})
	tester.upstream = []string{"gpt-4o", "new-model"}
	var trace []string
	writer.trace = &trace
	tester.trace = &trace
	runID, err := repo.CreateQueuedRun(context.Background(), 1, AccountMaintenanceKindProbe)
	if err != nil {
		t.Fatal(err)
	}

	svc.processProbe(context.Background(), accountMaintenanceJob{AccountID: 1, RunID: runID})

	// The pull ran once for this account and rewrote its whitelist before any probe.
	if len(writer.calls) != 1 || tester.fetched != 1 {
		t.Fatalf("expected exactly one pull for this account: writes=%#v fetches=%d", writer.calls, tester.fetched)
	}
	want := map[string]string{"alias": "upstream-alias", "gpt-4o": "gpt-4o", "new-model": "new-model"}
	if len(writer.calls[0]) != len(want) {
		t.Fatalf("pulled whitelist = %#v, want %#v", writer.calls[0], want)
	}
	for model, target := range want {
		if writer.calls[0][model] != target {
			t.Fatalf("pulled whitelist = %#v, want %#v", writer.calls[0], want)
		}
	}
	if want := []string{"pull", "probe:alias", "probe:gpt-4o", "probe:new-model"}; strings.Join(trace, ",") != strings.Join(want, ",") {
		t.Fatalf("step order = %#v, want %#v", trace, want)
	}

	run := repo.runs[runID]
	if run.Status != AccountMaintenanceStatusSuccess || run.ModelCount != 3 || run.SuccessCount != 3 {
		t.Fatalf("unexpected probe run: %#v", run)
	}

	// The pull is on record like any other, so 最近拉取 on the table is truthful.
	pulls := recordedPullRuns(repo, runID)
	if len(pulls) != 1 || pulls[0].Status != AccountMaintenanceStatusSuccess || pulls[0].ModelCount != 2 || pulls[0].SuccessCount != 2 {
		t.Fatalf("unexpected recorded pull runs: %#v", pulls)
	}
	if pulls[0].StartedAt == nil || pulls[0].FinishedAt == nil || pulls[0].FinishedAt.Before(*pulls[0].StartedAt) {
		t.Fatalf("recorded pull must carry its own start and end: %#v", pulls[0])
	}
}

func TestProcessProbePullsEachAccountSeparately(t *testing.T) {
	svc, repo, accounts, writer, tester := probeService(1, map[string]any{"a-only": "a-only"})
	accounts.accounts[2] = &Account{ID: 2, Credentials: map[string]any{"model_mapping": map[string]any{"b-only": "b-only"}}}
	tester.upstream = []string{"shared-model"}
	first, err := repo.CreateQueuedRun(context.Background(), 1, AccountMaintenanceKindProbe)
	if err != nil {
		t.Fatal(err)
	}
	second, err := repo.CreateQueuedRun(context.Background(), 2, AccountMaintenanceKindProbe)
	if err != nil {
		t.Fatal(err)
	}

	// The two accounts run one after the other, each pulling right before its own probe.
	svc.processProbe(context.Background(), accountMaintenanceJob{AccountID: 1, RunID: first})
	svc.processProbe(context.Background(), accountMaintenanceJob{AccountID: 2, RunID: second})

	if len(writer.calls) != 2 || tester.fetched != 2 {
		t.Fatalf("each account must be pulled once: writes=%d fetches=%d", len(writer.calls), tester.fetched)
	}
	for _, call := range writer.calls {
		if _, ok := call["shared-model"]; !ok {
			t.Fatalf("pulled whitelist missing upstream model: %#v", call)
		}
	}
	if len(recordedPullRuns(repo, first)) != 2 {
		t.Fatalf("expected one recorded pull per account: %#v", repo.runs)
	}
}

func TestProcessProbeDoesNotProbeWhenPullFails(t *testing.T) {
	svc, repo, _, writer, tester := probeService(1, map[string]any{"gpt-4o": "gpt-4o"})
	tester.upstreamErr = errors.New("upstream down")
	tester.results["gpt-4o"] = &ScheduledTestResult{Status: "success", LatencyMs: 5}
	runID, err := repo.CreateQueuedRun(context.Background(), 1, AccountMaintenanceKindProbe)
	if err != nil {
		t.Fatal(err)
	}

	svc.processProbe(context.Background(), accountMaintenanceJob{AccountID: 1, RunID: runID})

	run := repo.runs[runID]
	if run.Status != AccountMaintenanceStatusFailed || !strings.Contains(run.ErrorMessage, "拉取上游模型失败") || !strings.Contains(run.ErrorMessage, "upstream down") {
		t.Fatalf("probe must fail with the pull error: %#v", run)
	}
	if len(tester.probed) != 0 || run.ModelCount != 0 {
		t.Fatalf("no model may be probed when the pull fails: %#v", tester.probed)
	}
	if len(writer.calls) != 0 {
		t.Fatalf("a failed pull must not touch the whitelist: %#v", writer.calls)
	}
	pulls := recordedPullRuns(repo, runID)
	if len(pulls) != 1 || pulls[0].Status != AccountMaintenanceStatusFailed || pulls[0].ErrorMessage != run.ErrorMessage {
		t.Fatalf("the failed pull must be on record too: %#v", pulls)
	}
}

func TestProcessProbeFailsWhenUpstreamReturnsNoModels(t *testing.T) {
	svc, repo, _, writer, tester := probeService(1, map[string]any{"gpt-4o": "gpt-4o"})
	runID, err := repo.CreateQueuedRun(context.Background(), 1, AccountMaintenanceKindProbe)
	if err != nil {
		t.Fatal(err)
	}

	svc.processProbe(context.Background(), accountMaintenanceJob{AccountID: 1, RunID: runID})

	run := repo.runs[runID]
	if run.Status != AccountMaintenanceStatusFailed || run.ErrorMessage != "上游未返回模型，账号模型配置未修改" {
		t.Fatalf("unexpected probe run: %#v", run)
	}
	if len(tester.probed) != 0 || len(writer.calls) != 0 {
		t.Fatalf("nothing to probe and nothing to write: %#v %#v", tester.probed, writer.calls)
	}
}

func TestProcessProbeFailsWhenWhitelistChangesDuringPull(t *testing.T) {
	svc, repo, accounts, writer, tester := probeService(1, map[string]any{"gpt-4o": "gpt-4o"})
	tester.upstream = []string{"gpt-4o"}
	// Someone edits the whitelist while the upstream request is in flight. Like the
	// real repository, the next read returns a separate object with the new value.
	accounts.afterGet = func(call int) {
		if call == 1 {
			edited := *accounts.accounts[1]
			edited.Credentials = map[string]any{"model_mapping": map[string]any{"edited": "edited"}}
			accounts.accounts[1] = &edited
		}
	}
	runID, err := repo.CreateQueuedRun(context.Background(), 1, AccountMaintenanceKindProbe)
	if err != nil {
		t.Fatal(err)
	}

	svc.processProbe(context.Background(), accountMaintenanceJob{AccountID: 1, RunID: runID})

	run := repo.runs[runID]
	if run.Status != AccountMaintenanceStatusFailed || !strings.Contains(run.ErrorMessage, "已变更") {
		t.Fatalf("a concurrent edit must stop the probe: %#v", run)
	}
	if len(tester.probed) != 0 || len(writer.calls) != 0 {
		t.Fatalf("the edited whitelist must be left alone: %#v %#v", tester.probed, writer.calls)
	}
}

func TestProcessProbeSkipsNonChatModels(t *testing.T) {
	svc, repo, _, _, tester := probeService(2, map[string]any{
		"claude-sonnet-4": "claude-sonnet-4",
		"gpt-image-1":     "gpt-image-1",
		"alias":           "gpt-image-1",
	})
	tester.upstream = []string{"claude-sonnet-4", "gpt-image-1"}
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
	// The probe keeps its own reports, and the pull it performed keeps the pull history.
	if len(repo.pruned) != 2 || repo.pruned[0].Kind != AccountMaintenanceKindPull || repo.pruned[1].Kind != AccountMaintenanceKindProbe || repo.pruned[1].Keep != 2 {
		t.Fatalf("unexpected prune calls: %#v", repo.pruned)
	}
}

func TestProcessProbePullsUpstreamIntoEmptyWhitelist(t *testing.T) {
	svc, repo, _, writer, tester := probeService(3, nil)
	tester.upstream = []string{"gpt-4o", "text-embedding-3-small"}
	tester.results["gpt-4o"] = &ScheduledTestResult{Status: "success", LatencyMs: 8}
	runID, err := repo.CreateQueuedRun(context.Background(), 3, AccountMaintenanceKindProbe)
	if err != nil {
		t.Fatal(err)
	}

	svc.processProbe(context.Background(), accountMaintenanceJob{AccountID: 3, RunID: runID})

	// The upstream list is fetched once and becomes the account's whitelist.
	if tester.fetched != 1 {
		t.Fatalf("fetch upstream calls = %d, want 1", tester.fetched)
	}
	if len(tester.probed) != 1 || tester.probed[0] != "gpt-4o" {
		t.Fatalf("unexpected probed models: %#v", tester.probed)
	}
	if len(writer.calls) != 1 || len(writer.calls[0]) != 2 || writer.calls[0]["gpt-4o"] != "gpt-4o" || writer.calls[0]["text-embedding-3-small"] != "text-embedding-3-small" {
		t.Fatalf("upstream models must be written to the whitelist: %#v", writer.calls)
	}
	run := repo.runs[runID]
	if run.Status != AccountMaintenanceStatusSuccess || run.SuccessCount != 1 || run.SkippedCount != 1 {
		t.Fatalf("unexpected run: %#v", run)
	}
}

func TestProcessProbeFailureSummary(t *testing.T) {
	svc, repo, _, _, tester := probeService(4, map[string]any{"gpt-4o": "gpt-4o"})
	tester.upstream = []string{"gpt-4o"}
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
	svc, repo, _, writer, tester := probeService(5, map[string]any{
		"gpt-4o":     "gpt-4o",
		"keep-model": "keep-model",
	})
	tester.upstream = []string{"gpt-4o", "keep-model"}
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
	// One write for the pull, one for removing the failed model.
	if len(writer.calls) != 2 {
		t.Fatalf("expected a pull write and a cleanup write, got %d", len(writer.calls))
	}
	if _, ok := writer.calls[1]["gpt-4o"]; ok {
		t.Fatalf("failed model still present: %#v", writer.calls[1])
	}
	if _, ok := writer.calls[1]["keep-model"]; !ok {
		t.Fatalf("successful model missing: %#v", writer.calls[1])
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

// The table edits priority and schedulable in place, so every row has to carry
// both values, including a zero priority (the lowest one).
func TestListCarriesPriorityAndSchedulable(t *testing.T) {
	svc, _, accounts, _, _ := newAccountMaintenanceTestService()
	accounts.accounts[1] = &Account{ID: 1, Priority: 7, Schedulable: true}
	accounts.accounts[2] = &Account{ID: 2, Schedulable: false}

	result, err := svc.List(context.Background(), AccountMaintenanceListParams{Page: 1, PageSize: 20})

	if err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 2 {
		t.Fatalf("rows = %d, want 2", len(result.Items))
	}
	if first := result.Items[0]; first.Priority != 7 || !first.Schedulable {
		t.Fatalf("first row lost its scheduling fields: %#v", first)
	}
	if second := result.Items[1]; second.Priority != 0 || second.Schedulable {
		t.Fatalf("second row lost its scheduling fields: %#v", second)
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
