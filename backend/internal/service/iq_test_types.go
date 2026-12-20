package service

import (
	"context"
	"time"

	apperrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
)

const (
	// IQTestDefaultPrompt is the fixed benchmark prompt written by migration 274.
	IQTestDefaultPrompt = "创建一个HTML，内容是绘制一个狐狸骑骆驼的动画，不要参考任何提示词、html"

	IQTestMaxHTMLBytes      = 2 << 20
	IQTestPromptMaxRunes    = 4000
	IQTestVariantMaxRunes   = 2000
	IQTestMaxVariants       = 20
	IQTestMaxModelPoolItems = 8
	IQTestCleanupLockKey    = "iq_test_cleanup"
	IQTestCleanupBatchSize  = 500

	IQTestProtocolChatCompletions = "chat_completions"
	IQTestProtocolResponses       = "responses"
	IQTestProtocolAnthropic       = "anthropic_messages"

	IQTestPromptModeFixed    = "fixed"
	IQTestPromptModeVariants = "variants"

	IQTestRotationRoundRobin = "round_robin"
	IQTestRotationRandom     = "random"

	IQTestStatusQueued    = "queued"
	IQTestStatusRunning   = "running"
	IQTestStatusSucceeded = "succeeded"
	IQTestStatusFailed    = "failed"
	IQTestStatusCancelled = "cancelled"

	IQTestTriggerScheduled = "scheduled"
	IQTestTriggerManual    = "manual"

	IQTestHealthOK               = "ok"
	IQTestHealthGroupMissing     = "group_missing"
	IQTestHealthGroupInactive    = "group_inactive"
	IQTestHealthKeyMissing       = "key_missing"
	IQTestHealthKeyInactive      = "key_inactive"
	IQTestHealthKeyGroupMismatch = "key_group_mismatch"
)

var (
	ErrIQTestNotFound         = apperrors.NotFound("IQ_TEST_NOT_FOUND", "IQ test resource not found")
	ErrIQTestTargetExists     = apperrors.Conflict("IQ_TEST_TARGET_EXISTS", "This group already has an IQ test target")
	ErrIQTestKeyGroupMismatch = apperrors.BadRequest("IQ_TEST_KEY_GROUP_MISMATCH", "The API key does not belong to the selected group")
	ErrIQTestKeyForbidden     = apperrors.Forbidden("IQ_TEST_KEY_FORBIDDEN", "You can only use API keys created by yourself")
	ErrIQTestKeyUnavailable   = apperrors.BadRequest("IQ_TEST_KEY_UNAVAILABLE", "The API key is missing, disabled, expired or out of quota")
	ErrIQTestGroupUnavailable = apperrors.BadRequest("IQ_TEST_GROUP_UNAVAILABLE", "The group is missing or inactive")
	ErrIQTestVersionConflict  = apperrors.Conflict("IQ_TEST_VERSION_CONFLICT", "Configuration was modified by another request")
	ErrIQTestRunActive        = apperrors.Conflict("IQ_TEST_RUN_ACTIVE", "A run is already queued or running for this target")
	ErrIQTestCleanupRunning   = apperrors.Conflict("IQ_TEST_CLEANUP_RUNNING", "Another cleanup is already running")
	ErrIQTestNoAccount        = apperrors.BadRequest("IQ_TEST_NO_ACCOUNT", "This run has no upstream account to degrade")
)

func iqTestInvalid(message string) error {
	return apperrors.BadRequest("IQ_TEST_INVALID", message)
}

// IQTestFeatureReader exposes the two feature switch fields to the public
// settings output without reading the settings table.
type IQTestFeatureReader interface {
	IQTestFeature(ctx context.Context) (enabled bool, visibility string)
}

type IQTestModelPoolItem struct {
	Model           string `json:"model"`
	ReasoningEffort string `json:"reasoning_effort"`
}

type IQTestConfig struct {
	FeatureEnabled       bool
	Visibility           string
	SchedulerEnabled     bool
	MaxConcurrency       int
	RunTimeoutSeconds    int
	MaxRetries           int
	MaxOutputTokens      int
	PublicHistoryLimit   int
	BaseURLOverride      string
	CleanupEnabled       bool
	CleanupIntervalHours int
	RetentionDays        int
	FailedRetentionDays  int
	RetentionPerTarget   int
	LastCleanupAt        *time.Time
	LastCleanupDeleted   int
	LastCleanupError     string
	Prompt               string
	PromptMode           string
	PromptVariants       []string
	PromptVersion        int64
	PromptUpdatedAt      time.Time
	PromptUpdatedBy      int64
	Version              int64
	UpdatedBy            int64
	UpdatedAt            time.Time
}

type IQTestCleanupConfigView struct {
	Enabled             bool       `json:"enabled"`
	IntervalHours       int        `json:"interval_hours"`
	RetentionDays       int        `json:"retention_days"`
	FailedRetentionDays int        `json:"failed_retention_days"`
	RetentionPerTarget  int        `json:"retention_per_target"`
	LastCleanupAt       *time.Time `json:"last_cleanup_at"`
	LastCleanupDeleted  int        `json:"last_cleanup_deleted"`
	LastCleanupError    string     `json:"last_cleanup_error"`
	NextCleanupAt       *time.Time `json:"next_cleanup_at"`
}

type IQTestConfigView struct {
	FeatureEnabled        bool                    `json:"feature_enabled"`
	Visibility            string                  `json:"visibility"`
	SchedulerEnabled      bool                    `json:"scheduler_enabled"`
	MaxConcurrency        int                     `json:"max_concurrency"`
	RunTimeoutSeconds     int                     `json:"run_timeout_seconds"`
	MaxRetries            int                     `json:"max_retries"`
	MaxOutputTokens       int                     `json:"max_output_tokens"`
	PublicHistoryLimit    int                     `json:"public_history_limit"`
	BaseURLOverride       string                  `json:"base_url_override"`
	ResolvedBaseURL       string                  `json:"resolved_base_url"`
	ResolvedBaseURLSource string                  `json:"resolved_base_url_source"`
	Cleanup               IQTestCleanupConfigView `json:"cleanup"`
	Version               int64                   `json:"version"`
	UpdatedAt             time.Time               `json:"updated_at"`
}

type IQTestCleanupConfigInput struct {
	Enabled             bool `json:"enabled"`
	IntervalHours       int  `json:"interval_hours"`
	RetentionDays       int  `json:"retention_days"`
	FailedRetentionDays int  `json:"failed_retention_days"`
	RetentionPerTarget  int  `json:"retention_per_target"`
}

type IQTestConfigInput struct {
	FeatureEnabled     bool                     `json:"feature_enabled"`
	Visibility         string                   `json:"visibility"`
	SchedulerEnabled   bool                     `json:"scheduler_enabled"`
	MaxConcurrency     int                      `json:"max_concurrency"`
	RunTimeoutSeconds  int                      `json:"run_timeout_seconds"`
	MaxRetries         int                      `json:"max_retries"`
	MaxOutputTokens    int                      `json:"max_output_tokens"`
	PublicHistoryLimit int                      `json:"public_history_limit"`
	BaseURLOverride    string                   `json:"base_url_override"`
	Cleanup            IQTestCleanupConfigInput `json:"cleanup"`
	Version            int64                    `json:"version"`
}

type IQTestPromptView struct {
	Prompt               string    `json:"prompt"`
	PromptMode           string    `json:"prompt_mode"`
	PromptVariants       []string  `json:"prompt_variants"`
	PromptVersion        int64     `json:"prompt_version"`
	PromptUpdatedAt      time.Time `json:"prompt_updated_at"`
	PromptUpdatedBy      int64     `json:"prompt_updated_by"`
	PromptUpdatedByEmail string    `json:"prompt_updated_by_email"`
	Version              int64     `json:"version"`
}

type IQTestPromptInput struct {
	Prompt         string   `json:"prompt"`
	PromptMode     string   `json:"prompt_mode"`
	PromptVariants []string `json:"prompt_variants"`
	Version        int64    `json:"version"`
}

type IQTestTarget struct {
	ID                 int64
	GroupID            int64
	DisplayName        string
	SortOrder          int
	Enabled            bool
	IsPublic           bool
	APIKeyID           int64
	Protocol           string
	ModelPool          []IQTestModelPoolItem
	Rotation           string
	RotationCursor     int
	IntervalMinutes    int
	JitterSeconds      int
	ActiveStartHour    *int
	ActiveEndHour      *int
	TrafficGateMinutes int
	PinnedRunID        *int64
	NextRunAt          *time.Time
	LastEnqueuedAt     *time.Time
	LastSkipReason     string
	LastSkipAt         *time.Time
	Version            int64
	CreatedBy          int64
	UpdatedBy          int64
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type IQTestTargetInput struct {
	GroupID            int64                 `json:"group_id"`
	DisplayName        string                `json:"display_name"`
	SortOrder          int                   `json:"sort_order"`
	Enabled            bool                  `json:"enabled"`
	IsPublic           bool                  `json:"is_public"`
	APIKeyID           int64                 `json:"api_key_id"`
	Protocol           string                `json:"protocol"`
	ModelPool          []IQTestModelPoolItem `json:"model_pool"`
	Rotation           string                `json:"rotation"`
	IntervalMinutes    int                   `json:"interval_minutes"`
	JitterSeconds      int                   `json:"jitter_seconds"`
	ActiveStartHour    *int                  `json:"active_start_hour"`
	ActiveEndHour      *int                  `json:"active_end_hour"`
	TrafficGateMinutes int                   `json:"traffic_gate_minutes"`
	Version            int64                 `json:"version"`
}

type IQTestTargetGroupView struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Platform    string `json:"platform"`
	Status      string `json:"status"`
	IsExclusive bool   `json:"is_exclusive"`
}

type IQTestTargetAPIKeyView struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Masked    string `json:"masked"`
	UserID    int64  `json:"user_id"`
	UserEmail string `json:"user_email"`
	Status    string `json:"status"`
	GroupID   int64  `json:"group_id"`
}

type IQTestLatestRunView struct {
	ID         int64      `json:"id"`
	Status     string     `json:"status"`
	FinishedAt *time.Time `json:"finished_at"`
	Model      string     `json:"model"`
	DurationMs *int64     `json:"duration_ms"`
}

type IQTestTargetView struct {
	ID                 int64                  `json:"id"`
	Group              IQTestTargetGroupView  `json:"group"`
	DisplayName        string                 `json:"display_name"`
	SortOrder          int                    `json:"sort_order"`
	Enabled            bool                   `json:"enabled"`
	IsPublic           bool                   `json:"is_public"`
	APIKey             IQTestTargetAPIKeyView `json:"api_key"`
	Protocol           string                 `json:"protocol"`
	ModelPool          []IQTestModelPoolItem  `json:"model_pool"`
	Rotation           string                 `json:"rotation"`
	IntervalMinutes    int                    `json:"interval_minutes"`
	JitterSeconds      int                    `json:"jitter_seconds"`
	ActiveStartHour    *int                   `json:"active_start_hour"`
	ActiveEndHour      *int                   `json:"active_end_hour"`
	TrafficGateMinutes int                    `json:"traffic_gate_minutes"`
	PinnedRunID        *int64                 `json:"pinned_run_id"`
	NextRunAt          *time.Time             `json:"next_run_at"`
	LastSkipReason     string                 `json:"last_skip_reason"`
	LastSkipAt         *time.Time             `json:"last_skip_at"`
	Version            int64                  `json:"version"`
	Health             string                 `json:"health"`
	LatestRun          *IQTestLatestRunView   `json:"latest_run"`
	PublicRunCount     int                    `json:"public_run_count"`
}

type IQTestRun struct {
	ID               int64
	TargetID         int64
	GroupID          int64
	APIKeyID         int64
	AccountID        *int64
	AccountDegraded  bool
	RetryCount       int
	TriggerType      string
	TriggerKey       string
	TriggeredBy      int64
	Status           string
	Protocol         string
	Model            string
	ReasoningEffort  string
	ActualPrompt     string
	PromptVersion    int64
	PoolSlot         *int
	WorkerToken      string
	HeartbeatAt      *time.Time
	DeadlineAt       *time.Time
	QueuedAt         time.Time
	StartedAt        *time.Time
	FinishedAt       *time.Time
	FirstTextMs      *int64
	FirstReasoningMs *int64
	TTFTMs           *int64
	DurationMs       *int64
	InputTokens      *int64
	OutputTokens     *int64
	ReasoningTokens  *int64
	TPS              *float64
	HTMLBytes        *int64
	ErrorCode        string
	ErrorMessage     string
	Hidden           bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type IQTestRunBrief struct {
	ID         int64
	Status     string
	FinishedAt *time.Time
	Model      string
	DurationMs *int64
}

type IQTestRunView struct {
	ID               int64      `json:"id"`
	TargetID         int64      `json:"target_id"`
	GroupName        string     `json:"group_name"`
	AccountID        *int64     `json:"account_id"`
	AccountName      string     `json:"account_name"`
	AccountDegraded  bool       `json:"account_degraded"`
	TriggerType      string     `json:"trigger_type"`
	TriggeredBy      int64      `json:"triggered_by"`
	Status           string     `json:"status"`
	Protocol         string     `json:"protocol"`
	Model            string     `json:"model"`
	ReasoningEffort  string     `json:"reasoning_effort"`
	ActualPrompt     string     `json:"actual_prompt"`
	PromptVersion    int64      `json:"prompt_version"`
	QueuedAt         time.Time  `json:"queued_at"`
	StartedAt        *time.Time `json:"started_at"`
	FinishedAt       *time.Time `json:"finished_at"`
	FirstTextMs      *int64     `json:"first_text_ms"`
	FirstReasoningMs *int64     `json:"first_reasoning_ms"`
	TTFTMs           *int64     `json:"ttft_ms"`
	DurationMs       *int64     `json:"duration_ms"`
	InputTokens      *int64     `json:"input_tokens"`
	OutputTokens     *int64     `json:"output_tokens"`
	ReasoningTokens  *int64     `json:"reasoning_tokens"`
	TPS              *float64   `json:"tps"`
	HTMLBytes        *int64     `json:"html_bytes"`
	ErrorCode        string     `json:"error_code"`
	ErrorMessage     string     `json:"error_message"`
	Hidden           bool       `json:"hidden"`
	Pinned           bool       `json:"pinned"`
}

type IQTestRunFilter struct {
	TargetID    int64
	Status      string
	TriggerType string
	Page        int
	PageSize    int
}

type IQTestRunSummary struct {
	ID              int64      `json:"id"`
	FinishedAt      *time.Time `json:"finished_at"`
	Model           string     `json:"model"`
	ReasoningEffort string     `json:"reasoning_effort"`
	FirstTextMs     *int64     `json:"first_text_ms"`
	DurationMs      *int64     `json:"duration_ms"`
	ActualPrompt    string     `json:"actual_prompt"`
	Pinned          bool       `json:"pinned"`
	AccountDegraded bool       `json:"account_degraded"`
}

type IQTestOverviewGroup struct {
	TargetID     int64             `json:"target_id"`
	Name         string            `json:"name"`
	Platform     string            `json:"platform"`
	HistoryCount int               `json:"history_count"`
	Current      *IQTestRunSummary `json:"current"`
}

type IQTestOverview struct {
	Prompt          string                `json:"prompt"`
	Testing         bool                  `json:"testing"`
	LastCompletedAt *time.Time            `json:"last_completed_at"`
	HistoryLimit    int                   `json:"history_limit"`
	Groups          []IQTestOverviewGroup `json:"groups"`
}

type IQTestTargetRuns struct {
	CurrentID *int64             `json:"current_id"`
	Items     []IQTestRunSummary `json:"items"`
}

type IQTestStatusView struct {
	Queued           int        `json:"queued"`
	Running          int        `json:"running"`
	MaxConcurrency   int        `json:"max_concurrency"`
	SchedulerEnabled bool       `json:"scheduler_enabled"`
	LastCompletedAt  *time.Time `json:"last_completed_at"`
}

type IQTestCleanupPreview struct {
	ByAge           int64 `json:"by_age"`
	FailedByAge     int64 `json:"failed_by_age"`
	ByCount         int64 `json:"by_count"`
	Total           int64 `json:"total"`
	ProtectedPinned int64 `json:"protected_pinned"`
}

type IQTestCleanupResult struct {
	Deleted int64 `json:"deleted"`
}

type IQTestTriggerAllResult struct {
	Queued  int `json:"queued"`
	Skipped int `json:"skipped"`
}

type IQTestModelsView struct {
	Models []PelicanModel `json:"models"`
}

type IQTestEnqueueDecision struct {
	SkipReason      string
	Model           string
	ReasoningEffort string
	ActualPrompt    string
	PromptVersion   int64
}

type IQTestPublicTargetStats struct {
	SucceededCount int
	LastFinishedAt *time.Time
	Active         bool
}

// IQTestRepository is the persistence boundary for the IQ test feature. Every
// SQL statement in its implementation may only touch iq_test_* tables.
type IQTestRepository interface {
	GetConfig(ctx context.Context) (*IQTestConfig, error)
	UpdateConfig(ctx context.Context, cfg *IQTestConfig) (*IQTestConfig, error)
	UpdatePrompt(ctx context.Context, prompt, mode string, variants []string, actor, expectedVersion int64) (*IQTestConfig, error)
	UpdateCleanupResult(ctx context.Context, at time.Time, deleted int64, errMsg string) error

	ListTargets(ctx context.Context) ([]IQTestTarget, error)
	GetTarget(ctx context.Context, id int64) (*IQTestTarget, error)
	GetTargetByGroupID(ctx context.Context, groupID int64) (*IQTestTarget, error)
	CreateTarget(ctx context.Context, t *IQTestTarget) (*IQTestTarget, error)
	UpdateTarget(ctx context.Context, t *IQTestTarget) (*IQTestTarget, error)
	SetTargetEnabled(ctx context.Context, id int64, enabled bool, actor int64) (*IQTestTarget, error)
	DeleteTarget(ctx context.Context, id int64) error
	PinRun(ctx context.Context, targetID int64, runID *int64) error
	ListDueTargets(ctx context.Context, now time.Time, limit int) ([]IQTestTarget, error)
	EnqueueScheduled(ctx context.Context, targetID int64, due time.Time, decision IQTestEnqueueDecision) error
	EnqueueManual(ctx context.Context, targetID int64, model, effort, prompt string, promptVersion int64, triggerKey string, actor int64) (int64, error)
	HasActiveRun(ctx context.Context, targetID int64) (bool, error)

	Claim(ctx context.Context) (*IQTestRun, error)
	Heartbeat(ctx context.Context, id int64, token string) (bool, error)
	CompleteRun(ctx context.Context, run *IQTestRun, html, sha256 string) (bool, error)
	FailRun(ctx context.Context, id int64, token, code, message string) (bool, error)
	SetRunAccount(ctx context.Context, id int64, accountID int64) error
	Recover(ctx context.Context) error

	ListRuns(ctx context.Context, filter IQTestRunFilter) ([]IQTestRun, int64, error)
	GetRun(ctx context.Context, id int64) (*IQTestRun, error)
	GetRunContent(ctx context.Context, runID int64) (string, error)
	SetRunHidden(ctx context.Context, id int64, hidden bool) error
	DegradeRunAccount(ctx context.Context, accountID int64) error
	RestoreRunAccount(ctx context.Context, accountID int64) error
	RequeueRun(ctx context.Context, id int64, token, code, message string, maxRetries int) (bool, error)
	DeleteRun(ctx context.Context, id int64) error

	LatestRunsByTarget(ctx context.Context, targetIDs []int64) (map[int64]*IQTestRunBrief, error)
	PublicRunCounts(ctx context.Context, targetIDs []int64) (map[int64]int, error)
	PublicTargetStats(ctx context.Context, targetIDs []int64) (map[int64]IQTestPublicTargetStats, error)
	CurrentPublicRuns(ctx context.Context, targetIDs []int64) ([]IQTestRun, error)
	ListSucceededRunsForTarget(ctx context.Context, targetID int64, limit int) ([]IQTestRun, error)
	Counts(ctx context.Context) (queued, running int, lastCompletedAt *time.Time, err error)

	CleanupPreview(ctx context.Context, retentionDays, failedRetentionDays, perTarget int) (*IQTestCleanupPreview, error)
	CleanupBatchAge(ctx context.Context, retentionDays, limit int) (int64, error)
	CleanupBatchFailed(ctx context.Context, failedRetentionDays, limit int) (int64, error)
	CleanupBatchCount(ctx context.Context, perTarget, limit int) (int64, error)
}

// Narrow dependency interfaces keep IQTestService unit-testable while the wire
// providers pass the existing concrete services.
type IQTestAdminReader interface {
	GetGroup(ctx context.Context, id int64) (*Group, error)
	GetAllGroupsIncludingInactive(ctx context.Context) ([]Group, error)
	GetUser(ctx context.Context, id int64) (*User, error)
	GetAccount(ctx context.Context, id int64) (*Account, error)
	GetAccountsByIDs(ctx context.Context, ids []int64) ([]*Account, error)
	UpdateAccount(ctx context.Context, id int64, input *UpdateAccountInput) (*Account, error)
}

type IQTestGroupReader interface {
	ListActive(ctx context.Context) ([]Group, error)
}

type IQTestAPIKeyReader interface {
	GetByID(ctx context.Context, id int64) (*APIKey, error)
	CheckAPIKeyQuotaAndExpiry(apiKey *APIKey) error
}

type IQTestUsageReader interface {
	ListWithFilters(ctx context.Context, params pagination.PaginationParams, filters usagestats.UsageLogFilters) ([]UsageLog, *pagination.PaginationResult, error)
}

type IQTestSettingReader interface {
	GetFrontendURL(ctx context.Context) string
}

type IQTestPelicanReader interface {
	ResolveBaseURL(ctx context.Context, override, frontendURL, requestOrigin string) (string, string, error)
	ListModels(ctx context.Context, baseURL, apiKey string) ([]PelicanModel, error)
}
