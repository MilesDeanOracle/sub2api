package service

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	AccountMaintenanceKindPull  = "pull"
	AccountMaintenanceKindProbe = "probe"

	AccountMaintenanceStatusQueued  = "queued"
	AccountMaintenanceStatusRunning = "running"
	AccountMaintenanceStatusSuccess = "success"
	AccountMaintenanceStatusPartial = "partial"
	AccountMaintenanceStatusFailed  = "failed"

	accountMaintenanceProbeReportRetention = 2
	accountMaintenancePullRunRetention     = 2
	accountMaintenanceMaxBatchSize         = 500
	accountMaintenanceQueueSize            = 1024
	accountMaintenancePullWorkers          = 2
	accountMaintenancePullTimeout          = 2 * time.Minute
	accountMaintenanceProbeModelTimeout    = 60 * time.Second
	// The blacklist becomes NOT IN parameters of the table query, so its size is bounded.
	accountMaintenanceBlacklistMaxGroups   = 2000
	accountMaintenanceBlacklistMaxAccounts = 5000
)

var (
	// ErrAccountMaintenanceActive means another pull/probe is already active for the account.
	ErrAccountMaintenanceActive = errors.New("account maintenance task already active")
	// ErrAccountMaintenanceReportNotFound means the report does not belong to the account or does not exist.
	ErrAccountMaintenanceReportNotFound = errors.New("account maintenance report not found")
	// ErrAccountMaintenanceTooManyAccounts means a batch request exceeds the per-request cap.
	ErrAccountMaintenanceTooManyAccounts = errors.New("too many accounts in one account maintenance batch")
	// ErrAccountMaintenanceInvalidAccountIDs means the batch has no positive account IDs.
	ErrAccountMaintenanceInvalidAccountIDs = errors.New("account_ids is required")
	// ErrAccountMaintenanceWhitelistEmpty blocks a delete that would remove every
	// whitelist entry: an empty model_mapping means "allow all models".
	ErrAccountMaintenanceWhitelistEmpty = errors.New("删除后模型白名单将为空；空白名单会允许所有模型，已取消操作")
	// ErrAccountMaintenanceBlacklistTooLarge means a blacklist exceeds the per-list cap.
	ErrAccountMaintenanceBlacklistTooLarge = errors.New("account maintenance blacklist is too large")
)

// AccountMaintenanceModelResult is one model probe result stored in results JSONB.
type AccountMaintenanceModelResult struct {
	Model     string `json:"model"`
	Status    string `json:"status"`
	LatencyMs int64  `json:"latency_ms,omitempty"`
	Error     string `json:"error,omitempty"`
}

// AccountMaintenanceRun is one pull/probe run row.
type AccountMaintenanceRun struct {
	ID           int64                           `json:"id"`
	AccountID    int64                           `json:"account_id"`
	Kind         string                          `json:"kind"`
	Status       string                          `json:"status"`
	ModelCount   int                             `json:"model_count"`
	SuccessCount int                             `json:"success_count"`
	FailureCount int                             `json:"failure_count"`
	SkippedCount int                             `json:"skipped_count"`
	ErrorMessage string                          `json:"error_message,omitempty"`
	Results      []AccountMaintenanceModelResult `json:"results,omitempty"`
	StartedAt    *time.Time                      `json:"started_at"`
	FinishedAt   *time.Time                      `json:"finished_at"`
	CreatedAt    time.Time                       `json:"created_at"`
	UpdatedAt    time.Time                       `json:"updated_at"`
}

// AccountMaintenanceGroup is the light group info shown in the maintenance table.
type AccountMaintenanceGroup struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform,omitempty"`
}

// AccountMaintenanceRow is one account row for the maintenance table.
type AccountMaintenanceRow struct {
	ID                      int64                     `json:"id"`
	Name                    string                    `json:"name"`
	Platform                string                    `json:"platform"`
	Type                    string                    `json:"type"`
	RateMultiplier          float64                   `json:"rate_multiplier"`
	Priority                int                       `json:"priority"`
	Status                  string                    `json:"status"`
	Schedulable             bool                      `json:"schedulable"`
	ErrorMessage            string                    `json:"error_message,omitempty"`
	RateLimitResetAt        *time.Time                `json:"rate_limit_reset_at"`
	TempUnschedulableUntil  *time.Time                `json:"temp_unschedulable_until"`
	TempUnschedulableReason string                    `json:"temp_unschedulable_reason,omitempty"`
	OverloadUntil           *time.Time                `json:"overload_until"`
	ExpiresAt               *time.Time                `json:"expires_at"`
	Groups                  []AccountMaintenanceGroup `json:"groups"`
	LastPullAt              *time.Time                `json:"last_pull_at"`
	LastPullStatus          string                    `json:"last_pull_status,omitempty"`
	LastPullError           string                    `json:"last_pull_error,omitempty"`
	LastProbeAt             *time.Time                `json:"last_probe_at"`
	LastProbeStatus         string                    `json:"last_probe_status,omitempty"`
	LastProbeError          string                    `json:"last_probe_error,omitempty"`
	ProbeModelCount         int                       `json:"probe_model_count"`
	ProbeSuccessCount       int                       `json:"probe_success_count"`
	ProbeFailureCount       int                       `json:"probe_failure_count"`
	ProbeSkippedCount       int                       `json:"probe_skipped_count"`
	ReportCount             int                       `json:"report_count"`
}

// AccountMaintenancePage is the paginated maintenance list.
type AccountMaintenancePage struct {
	Items    []AccountMaintenanceRow `json:"items"`
	Total    int64                   `json:"total"`
	Page     int                     `json:"page"`
	PageSize int                     `json:"page_size"`
}

// AccountMaintenanceListParams are list filters.
type AccountMaintenanceListParams struct {
	Page     int
	PageSize int
	Search   string
	Platform string
	GroupID  int64
	// ProbeStatus keeps only the accounts whose most recent probe run ended with this
	// status. Empty means every account.
	ProbeStatus string
}

// AccountMaintenanceEnqueueSkip explains why one account was not queued.
type AccountMaintenanceEnqueueSkip struct {
	AccountID int64  `json:"account_id"`
	Reason    string `json:"reason"`
}

// AccountMaintenanceEnqueueResult is returned immediately by pull/probe.
type AccountMaintenanceEnqueueResult struct {
	Queued  int                             `json:"queued"`
	Skipped []AccountMaintenanceEnqueueSkip `json:"skipped"`
}

// AccountMaintenanceProbeReportSummary is a report selector item.
type AccountMaintenanceProbeReportSummary struct {
	ID           int64      `json:"id"`
	AccountID    int64      `json:"account_id"`
	Status       string     `json:"status"`
	ModelCount   int        `json:"model_count"`
	SuccessCount int        `json:"success_count"`
	FailureCount int        `json:"failure_count"`
	SkippedCount int        `json:"skipped_count"`
	ErrorMessage string     `json:"error_message,omitempty"`
	StartedAt    *time.Time `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	CreatedAt    time.Time  `json:"created_at"`
}

// AccountMaintenanceProbeReport is a full report detail.
type AccountMaintenanceProbeReport struct {
	AccountMaintenanceProbeReportSummary
	Results []AccountMaintenanceModelResult `json:"results"`
}

// AccountMaintenanceDeleteFailedModelsResult summarizes a failed-model cleanup.
type AccountMaintenanceDeleteFailedModelsResult struct {
	DeletedCount   int      `json:"deleted_count"`
	MissingCount   int      `json:"missing_count"`
	RemainingCount int      `json:"remaining_count"`
	Models         []string `json:"models"`
}

// AccountMaintenanceOverallReportItem is one account's latest completed probe report.
type AccountMaintenanceOverallReportItem struct {
	AccountID   int64                          `json:"account_id"`
	AccountName string                         `json:"account_name"`
	Platform    string                         `json:"platform"`
	Report      *AccountMaintenanceProbeReport `json:"report"`
}

// AccountMaintenanceOverallReportPage is the paginated overall report.
type AccountMaintenanceOverallReportPage struct {
	Items    []AccountMaintenanceOverallReportItem `json:"items"`
	Total    int64                                 `json:"total"`
	Page     int                                   `json:"page"`
	PageSize int                                   `json:"page_size"`
}

// AccountMaintenanceModelEntry is one configured model whitelist entry.
type AccountMaintenanceModelEntry struct {
	Model         string `json:"model"`
	UpstreamModel string `json:"upstream_model"`
	Custom        bool   `json:"custom"`
}

// AccountMaintenanceModelList is the full model whitelist of one account.
type AccountMaintenanceModelList struct {
	AccountID   int64                          `json:"account_id"`
	AccountName string                         `json:"account_name"`
	Count       int                            `json:"count"`
	Models      []AccountMaintenanceModelEntry `json:"models"`
}

// AccountMaintenanceRepository is the persistence port for maintenance runs/reports.
type AccountMaintenanceRepository interface {
	CreateQueuedRun(ctx context.Context, accountID int64, kind string) (int64, error)
	MarkRunRunning(ctx context.Context, runID int64) (bool, error)
	UpdateRunProgress(ctx context.Context, runID int64, modelCount, successCount, failureCount, skippedCount int) error
	FinishRun(ctx context.Context, run *AccountMaintenanceRun) error
	// InsertFinishedRun records a run that has already ended, written with its final
	// status so it never takes the account's single active-run slot. Used for the
	// model pull a probe performs first, while that probe is still the active run.
	InsertFinishedRun(ctx context.Context, run *AccountMaintenanceRun) error
	FailQueuedRun(ctx context.Context, runID int64, errorMessage string) error
	MarkInterruptedRuns(ctx context.Context) error
	LatestRunsForAccounts(ctx context.Context, accountIDs []int64) (map[int64]map[string]*AccountMaintenanceRun, error)
	LatestCompletedProbeRunsForAccounts(ctx context.Context, accountIDs []int64) (map[int64]*AccountMaintenanceRun, error)
	// AccountIDsByLatestProbeStatus returns the accounts whose most recent probe run
	// ended with the given status, judged like LatestRunsForAccounts.
	AccountIDsByLatestProbeStatus(ctx context.Context, status string) ([]int64, error)
	ProbeReportCounts(ctx context.Context, accountIDs []int64) (map[int64]int, error)
	ListCompletedProbeRuns(ctx context.Context, accountID int64, limit int) ([]*AccountMaintenanceRun, error)
	GetRun(ctx context.Context, runID int64) (*AccountMaintenanceRun, error)
	PruneCompletedRuns(ctx context.Context, accountID int64, kind string, keep int) error
}

// AccountMaintenanceAccountReader is the narrow account read port.
type AccountMaintenanceAccountReader interface {
	GetAccount(ctx context.Context, id int64) (*Account, error)
	// ListAccountsForMaintenance returns one page of accounts sorted by name, limited to
	// onlyAccountIDs and leaving out the blacklisted accounts and groups.
	ListAccountsForMaintenance(ctx context.Context, params AccountMaintenanceListParams, onlyAccountIDs []int64, blacklist AccountMaintenanceBlacklist) ([]Account, int64, error)
	// BlacklistOptions returns every group with its member accounts plus the ungrouped accounts.
	BlacklistOptions(ctx context.Context) (*AccountMaintenanceBlacklistOptions, error)
}

// AccountMaintenanceSettingStore is the narrow key-value port for the saved blacklist.
type AccountMaintenanceSettingStore interface {
	GetValue(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string) error
}

// AccountMaintenanceModelMappingWriter updates only credentials.model_mapping.
type AccountMaintenanceModelMappingWriter interface {
	UpdateModelMapping(ctx context.Context, accountID int64, mapping map[string]string) error
}

// AccountModelTester reuses the existing account test service capabilities.
type AccountModelTester interface {
	FetchUpstreamSupportedModels(ctx context.Context, account *Account) ([]string, error)
	RunTestBackground(ctx context.Context, accountID int64, modelID string) (*ScheduledTestResult, error)
}

type accountMaintenanceJob struct {
	AccountID              int64
	RunID                  int64
	AutoDeleteFailedModels bool
}

// AccountMaintenanceService orchestrates maintenance list, pull, probe and reports.
type AccountMaintenanceService struct {
	repo          AccountMaintenanceRepository
	accounts      AccountMaintenanceAccountReader
	mappingWriter AccountMaintenanceModelMappingWriter
	modelTester   AccountModelTester
	settings      AccountMaintenanceSettingStore

	pullQueue  chan accountMaintenanceJob
	probeQueue chan accountMaintenanceJob

	startOnce sync.Once
	cleanupMu sync.Mutex
	cleaned   bool
}

// NewAccountMaintenanceService creates the maintenance service. Workers start lazily on first use.
func NewAccountMaintenanceService(
	repo AccountMaintenanceRepository,
	accounts AccountMaintenanceAccountReader,
	mappingWriter AccountMaintenanceModelMappingWriter,
	modelTester AccountModelTester,
	settings AccountMaintenanceSettingStore,
) *AccountMaintenanceService {
	return &AccountMaintenanceService{
		repo:          repo,
		accounts:      accounts,
		mappingWriter: mappingWriter,
		modelTester:   modelTester,
		settings:      settings,
		pullQueue:     make(chan accountMaintenanceJob, accountMaintenanceQueueSize),
		probeQueue:    make(chan accountMaintenanceJob, accountMaintenanceQueueSize),
	}
}

// List returns the paginated account maintenance table.
func (s *AccountMaintenanceService) List(ctx context.Context, params AccountMaintenanceListParams) (*AccountMaintenancePage, error) {
	if s == nil {
		return nil, errors.New("account maintenance service is not configured")
	}
	s.ensureStarted(ctx)

	page := params.Page
	if page < 1 {
		page = 1
	}
	pageSize := params.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 1000 {
		pageSize = 1000
	}

	search := strings.TrimSpace(params.Search)
	if len(search) > 100 {
		search = search[:100]
	}
	accounts, total, err := s.listAccounts(ctx, AccountMaintenanceListParams{
		Page:        page,
		PageSize:    pageSize,
		Search:      search,
		Platform:    strings.TrimSpace(params.Platform),
		GroupID:     params.GroupID,
		ProbeStatus: params.ProbeStatus,
	})
	if err != nil {
		return nil, err
	}

	pageResult := &AccountMaintenancePage{
		Items:    make([]AccountMaintenanceRow, 0, len(accounts)),
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}
	if len(accounts) == 0 {
		return pageResult, nil
	}

	accountIDs := make([]int64, 0, len(accounts))
	for i := range accounts {
		accountIDs = append(accountIDs, accounts[i].ID)
	}
	latestRuns, err := s.repo.LatestRunsForAccounts(ctx, accountIDs)
	if err != nil {
		return nil, err
	}
	reportCounts, err := s.repo.ProbeReportCounts(ctx, accountIDs)
	if err != nil {
		return nil, err
	}

	for i := range accounts {
		pageResult.Items = append(pageResult.Items, buildAccountMaintenanceRow(&accounts[i], latestRuns[accounts[i].ID], reportCounts[accounts[i].ID]))
	}
	return pageResult, nil
}

// OverallReport returns each filtered account's latest completed probe report.
// Accounts without a completed probe are still included with a nil report.
func (s *AccountMaintenanceService) OverallReport(ctx context.Context, params AccountMaintenanceListParams) (*AccountMaintenanceOverallReportPage, error) {
	if s == nil {
		return nil, errors.New("account maintenance service is not configured")
	}
	s.ensureStarted(ctx)

	page := params.Page
	if page < 1 {
		page = 1
	}
	pageSize := params.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 1000 {
		pageSize = 1000
	}
	search := strings.TrimSpace(params.Search)
	if len(search) > 100 {
		search = search[:100]
	}

	accounts, total, err := s.listAccounts(ctx, AccountMaintenanceListParams{
		Page:        page,
		PageSize:    pageSize,
		Search:      search,
		Platform:    strings.TrimSpace(params.Platform),
		GroupID:     params.GroupID,
		ProbeStatus: params.ProbeStatus,
	})
	if err != nil {
		return nil, err
	}
	pageResult := &AccountMaintenanceOverallReportPage{
		Items:    make([]AccountMaintenanceOverallReportItem, 0, len(accounts)),
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}
	if len(accounts) == 0 {
		return pageResult, nil
	}

	accountIDs := make([]int64, 0, len(accounts))
	for i := range accounts {
		accountIDs = append(accountIDs, accounts[i].ID)
	}
	runs, err := s.repo.LatestCompletedProbeRunsForAccounts(ctx, accountIDs)
	if err != nil {
		return nil, err
	}
	for i := range accounts {
		item := AccountMaintenanceOverallReportItem{
			AccountID:   accounts[i].ID,
			AccountName: accounts[i].Name,
			Platform:    accounts[i].Platform,
		}
		if run := runs[accounts[i].ID]; run != nil {
			item.Report = buildAccountMaintenanceProbeReport(run)
		}
		pageResult.Items = append(pageResult.Items, item)
	}
	return pageResult, nil
}

// listAccounts returns one page of accounts for the table, leaving out the saved blacklist.
func (s *AccountMaintenanceService) listAccounts(ctx context.Context, params AccountMaintenanceListParams) ([]Account, int64, error) {
	blacklist, err := s.GetBlacklist(ctx)
	if err != nil {
		return nil, 0, err
	}
	// The probe result filter is resolved first, so the table and the filter judge
	// "most recent probe" by the same query.
	var onlyAccountIDs []int64
	if probeStatus := strings.TrimSpace(params.ProbeStatus); probeStatus != "" {
		onlyAccountIDs, err = s.repo.AccountIDsByLatestProbeStatus(ctx, probeStatus)
		if err != nil {
			return nil, 0, err
		}
		if len(onlyAccountIDs) == 0 {
			return []Account{}, 0, nil
		}
	}
	return s.accounts.ListAccountsForMaintenance(ctx, params, onlyAccountIDs, *blacklist)
}

// EnqueuePull queues pull jobs for the given accounts.
func (s *AccountMaintenanceService) EnqueuePull(ctx context.Context, accountIDs []int64) (*AccountMaintenanceEnqueueResult, error) {
	return s.enqueue(ctx, AccountMaintenanceKindPull, accountIDs, s.pullQueue, false)
}

// EnqueueProbe queues probe jobs. When autoDeleteFailedModels is true, each
// account's failed models are removed from its whitelist after the probe ends.
func (s *AccountMaintenanceService) EnqueueProbe(ctx context.Context, accountIDs []int64, autoDeleteFailedModels bool) (*AccountMaintenanceEnqueueResult, error) {
	return s.enqueue(ctx, AccountMaintenanceKindProbe, accountIDs, s.probeQueue, autoDeleteFailedModels)
}

// ListProbeReports returns the latest completed probe reports for one account.
func (s *AccountMaintenanceService) ListProbeReports(ctx context.Context, accountID int64) ([]AccountMaintenanceProbeReportSummary, error) {
	if s == nil {
		return nil, errors.New("account maintenance service is not configured")
	}
	s.ensureStarted(ctx)
	runs, err := s.repo.ListCompletedProbeRuns(ctx, accountID, accountMaintenanceProbeReportRetention)
	if err != nil {
		return nil, err
	}
	out := make([]AccountMaintenanceProbeReportSummary, 0, len(runs))
	for _, run := range runs {
		out = append(out, AccountMaintenanceProbeReportSummary{
			ID:           run.ID,
			AccountID:    run.AccountID,
			Status:       run.Status,
			ModelCount:   run.ModelCount,
			SuccessCount: run.SuccessCount,
			FailureCount: run.FailureCount,
			SkippedCount: run.SkippedCount,
			ErrorMessage: run.ErrorMessage,
			StartedAt:    run.StartedAt,
			FinishedAt:   run.FinishedAt,
			CreatedAt:    run.CreatedAt,
		})
	}
	return out, nil
}

// GetProbeReport returns one full probe report for the account.
func (s *AccountMaintenanceService) GetProbeReport(ctx context.Context, accountID, reportID int64) (*AccountMaintenanceProbeReport, error) {
	if s == nil {
		return nil, errors.New("account maintenance service is not configured")
	}
	run, err := s.repo.GetRun(ctx, reportID)
	if err != nil {
		return nil, err
	}
	if run == nil || run.AccountID != accountID || run.Kind != AccountMaintenanceKindProbe ||
		(run.Status != AccountMaintenanceStatusSuccess && run.Status != AccountMaintenanceStatusPartial && run.Status != AccountMaintenanceStatusFailed) {
		return nil, ErrAccountMaintenanceReportNotFound
	}
	return buildAccountMaintenanceProbeReport(run), nil
}

func buildAccountMaintenanceProbeReport(run *AccountMaintenanceRun) *AccountMaintenanceProbeReport {
	if run == nil {
		return nil
	}
	results := run.Results
	if results == nil {
		results = []AccountMaintenanceModelResult{}
	}
	return &AccountMaintenanceProbeReport{
		AccountMaintenanceProbeReportSummary: AccountMaintenanceProbeReportSummary{
			ID:           run.ID,
			AccountID:    run.AccountID,
			Status:       run.Status,
			ModelCount:   run.ModelCount,
			SuccessCount: run.SuccessCount,
			FailureCount: run.FailureCount,
			SkippedCount: run.SkippedCount,
			ErrorMessage: run.ErrorMessage,
			StartedAt:    run.StartedAt,
			FinishedAt:   run.FinishedAt,
			CreatedAt:    run.CreatedAt,
		},
		Results: results,
	}
}

// DeleteFailedModels removes the models that failed in one completed probe
// report from the account's current model whitelist. Skipped and successful
// models are untouched, and an empty resulting whitelist is rejected because it
// would make the account accept every model.
func (s *AccountMaintenanceService) DeleteFailedModels(ctx context.Context, accountID, reportID int64) (*AccountMaintenanceDeleteFailedModelsResult, error) {
	if s == nil {
		return nil, errors.New("account maintenance service is not configured")
	}
	run, err := s.repo.GetRun(ctx, reportID)
	if err != nil {
		return nil, err
	}
	if run == nil || run.AccountID != accountID || run.Kind != AccountMaintenanceKindProbe ||
		(run.Status != AccountMaintenanceStatusSuccess && run.Status != AccountMaintenanceStatusPartial && run.Status != AccountMaintenanceStatusFailed) {
		return nil, ErrAccountMaintenanceReportNotFound
	}

	failed := make(map[string]struct{})
	deletedModels := make([]string, 0)
	for _, result := range run.Results {
		if result.Status != "failed" {
			continue
		}
		model := strings.TrimSpace(result.Model)
		if model == "" {
			continue
		}
		if _, ok := failed[model]; ok {
			continue
		}
		failed[model] = struct{}{}
		deletedModels = append(deletedModels, model)
	}
	sort.Strings(deletedModels)
	result := &AccountMaintenanceDeleteFailedModelsResult{Models: deletedModels}
	if len(failed) == 0 {
		return result, nil
	}

	account, err := s.accounts.GetAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}
	mapping := accountMaintenanceRawModelMapping(account)
	if len(mapping) == 0 {
		result.MissingCount = len(failed)
		return result, nil
	}

	remaining := make(map[string]string, len(mapping))
	for from, to := range mapping {
		if _, ok := failed[strings.TrimSpace(from)]; ok {
			continue
		}
		remaining[from] = to
	}
	result.DeletedCount = len(mapping) - len(remaining)
	result.MissingCount = len(failed) - result.DeletedCount
	result.RemainingCount = len(remaining)
	if len(remaining) == 0 {
		return nil, ErrAccountMaintenanceWhitelistEmpty
	}
	if result.DeletedCount > 0 {
		if err := s.mappingWriter.UpdateModelMapping(ctx, accountID, remaining); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// ListModels returns every configured model whitelist entry for one account.
// It reads the stored credentials and never requests the upstream service.
func (s *AccountMaintenanceService) ListModels(ctx context.Context, accountID int64) (*AccountMaintenanceModelList, error) {
	if s == nil {
		return nil, errors.New("account maintenance service is not configured")
	}
	account, err := s.accounts.GetAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if account == nil {
		return nil, ErrAccountNotFound
	}

	mapping := accountMaintenanceRawModelMapping(account)
	entries := make([]AccountMaintenanceModelEntry, 0, len(mapping))
	for from, to := range mapping {
		from = strings.TrimSpace(from)
		if from == "" {
			continue
		}
		to = strings.TrimSpace(to)
		upstream := from
		custom := false
		if to != "" && to != from {
			upstream = to
			custom = true
		}
		entries = append(entries, AccountMaintenanceModelEntry{
			Model:         from,
			UpstreamModel: upstream,
			Custom:        custom,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Model < entries[j].Model
	})
	return &AccountMaintenanceModelList{
		AccountID:   account.ID,
		AccountName: account.Name,
		Count:       len(entries),
		Models:      entries,
	}, nil
}

func (s *AccountMaintenanceService) enqueue(ctx context.Context, kind string, accountIDs []int64, queue chan accountMaintenanceJob, autoDeleteFailedModels bool) (*AccountMaintenanceEnqueueResult, error) {
	if s == nil {
		return nil, errors.New("account maintenance service is not configured")
	}
	ids := normalizeAccountMaintenanceIDs(accountIDs)
	if len(ids) == 0 {
		return nil, ErrAccountMaintenanceInvalidAccountIDs
	}
	if len(ids) > accountMaintenanceMaxBatchSize {
		return nil, ErrAccountMaintenanceTooManyAccounts
	}
	s.ensureStarted(ctx)

	result := &AccountMaintenanceEnqueueResult{Skipped: make([]AccountMaintenanceEnqueueSkip, 0)}
	for _, accountID := range ids {
		runID, err := s.repo.CreateQueuedRun(ctx, accountID, kind)
		if err != nil {
			reason := "创建任务失败"
			if errors.Is(err, ErrAccountMaintenanceActive) {
				reason = "已有任务进行中"
			} else {
				slog.Warn("account maintenance: create queued run", "account_id", accountID, "kind", kind, "error", err)
			}
			result.Skipped = append(result.Skipped, AccountMaintenanceEnqueueSkip{AccountID: accountID, Reason: reason})
			continue
		}
		job := accountMaintenanceJob{
			AccountID:              accountID,
			RunID:                  runID,
			AutoDeleteFailedModels: autoDeleteFailedModels,
		}
		select {
		case queue <- job:
			result.Queued++
		default:
			_ = s.repo.FailQueuedRun(ctx, runID, "任务队列已满，请稍后重试")
			result.Skipped = append(result.Skipped, AccountMaintenanceEnqueueSkip{AccountID: accountID, Reason: "任务队列已满"})
		}
	}
	return result, nil
}

func (s *AccountMaintenanceService) ensureStarted(ctx context.Context) {
	s.cleanupInterruptedRuns(ctx)
	s.startOnce.Do(func() {
		for i := 0; i < accountMaintenancePullWorkers; i++ {
			go s.pullWorker()
		}
		go s.probeWorker()
	})
}

func (s *AccountMaintenanceService) cleanupInterruptedRuns(ctx context.Context) {
	if s == nil || s.repo == nil {
		return
	}
	s.cleanupMu.Lock()
	defer s.cleanupMu.Unlock()
	if s.cleaned {
		return
	}
	// The in-process queues assume one maintenance worker process. Rows left
	// queued/running by a previous process are failed on first use so the
	// per-account active-run index cannot block new work forever.
	if err := s.repo.MarkInterruptedRuns(ctx); err != nil {
		slog.Warn("account maintenance: mark interrupted runs failed", "error", err)
		return
	}
	s.cleaned = true
}

func normalizeAccountMaintenanceIDs(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func buildAccountMaintenanceRow(account *Account, runs map[string]*AccountMaintenanceRun, reportCount int) AccountMaintenanceRow {
	rateMultiplier := 1.0
	if account.RateMultiplier != nil {
		rateMultiplier = *account.RateMultiplier
	}
	row := AccountMaintenanceRow{
		ID:                      account.ID,
		Name:                    account.Name,
		Platform:                account.Platform,
		Type:                    account.Type,
		RateMultiplier:          rateMultiplier,
		Priority:                account.Priority,
		Status:                  account.Status,
		Schedulable:             account.Schedulable,
		ErrorMessage:            account.ErrorMessage,
		RateLimitResetAt:        account.RateLimitResetAt,
		TempUnschedulableUntil:  account.TempUnschedulableUntil,
		TempUnschedulableReason: account.TempUnschedulableReason,
		OverloadUntil:           account.OverloadUntil,
		ExpiresAt:               account.ExpiresAt,
		Groups:                  make([]AccountMaintenanceGroup, 0, len(account.Groups)),
		ReportCount:             reportCount,
	}
	for _, group := range account.Groups {
		if group == nil {
			continue
		}
		row.Groups = append(row.Groups, AccountMaintenanceGroup{ID: group.ID, Name: group.Name, Platform: group.Platform})
	}

	pullRun := runs[AccountMaintenanceKindPull]
	if pullRun != nil {
		row.LastPullAt = accountMaintenanceRunTime(pullRun)
		row.LastPullStatus = pullRun.Status
		row.LastPullError = pullRun.ErrorMessage
	}
	if metadataAt := accountUpstreamMetadataSyncedAt(account); metadataAt != nil {
		// Historical syncs (account edit modal) have no run row. Prefer the newer
		// of the run timestamp and the metadata snapshot so the page also shows
		// maintenance performed before this feature existed. An active run always
		// wins because it is the operation currently in flight.
		activeRun := pullRun != nil && (pullRun.Status == AccountMaintenanceStatusQueued || pullRun.Status == AccountMaintenanceStatusRunning)
		if !activeRun && (pullRun == nil || row.LastPullAt == nil || metadataAt.After(*row.LastPullAt)) {
			row.LastPullAt = metadataAt
			row.LastPullStatus = AccountMaintenanceStatusSuccess
			row.LastPullError = ""
		}
	}

	probeRun := runs[AccountMaintenanceKindProbe]
	if probeRun != nil {
		row.LastProbeAt = accountMaintenanceRunTime(probeRun)
		row.LastProbeStatus = probeRun.Status
		row.LastProbeError = probeRun.ErrorMessage
		row.ProbeModelCount = probeRun.ModelCount
		row.ProbeSuccessCount = probeRun.SuccessCount
		row.ProbeFailureCount = probeRun.FailureCount
		row.ProbeSkippedCount = probeRun.SkippedCount
	}
	return row
}

func accountMaintenanceRunTime(run *AccountMaintenanceRun) *time.Time {
	if run == nil {
		return nil
	}
	if run.FinishedAt != nil {
		at := *run.FinishedAt
		return &at
	}
	if run.StartedAt != nil {
		at := *run.StartedAt
		return &at
	}
	at := run.CreatedAt
	return &at
}

func accountUpstreamMetadataSyncedAt(account *Account) *time.Time {
	if account == nil {
		return nil
	}
	snapshot := account.GetUpstreamModelMetadataSnapshot()
	if snapshot == nil {
		return nil
	}
	raw := strings.TrimSpace(snapshot.SyncedAt)
	if raw == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil
	}
	return &parsed
}

func truncateAccountMaintenanceText(value string, max int) string {
	if max <= 0 || len(value) <= max {
		return value
	}
	return value[:max] + "…"
}

func accountMaintenanceErrorMessage(err error, fallback string) string {
	if err == nil {
		return fallback
	}
	message := strings.TrimSpace(err.Error())
	if message == "" {
		message = fallback
	}
	return truncateAccountMaintenanceText(message, 2000)
}
