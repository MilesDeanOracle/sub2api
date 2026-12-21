//go:build unit

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

type iqTestRepoStub struct {
	cfg     *IQTestConfig
	cfgErr  error
	targets []IQTestTarget

	getTargetErr error
	targetByID   map[int64]IQTestTarget

	updateConfigCalls int
	updateConfigErr   error
	updateConfigFn    func(*IQTestConfig) (*IQTestConfig, error)

	updatePromptCalls int
	updatePromptFn    func(prompt, mode string, variants []string, actor, version int64) (*IQTestConfig, error)

	updateCleanupCalls int
	updateCleanupAt    time.Time
	updateCleanupCount int64
	updateCleanupErr   string

	createdTarget            *IQTestTarget
	updatedTarget            *IQTestTarget
	updateTargetErr          error
	enqueueManualCalls       int
	enqueueScheduleDecisions []IQTestEnqueueDecision
	cleanupPreviewResult     *IQTestCleanupPreview
	cleanupPreviewErr        error
	cleanupAgeCalls          int
	cleanupFailedCalls       int
	cleanupCountCalls        int
	cleanupAgeFn             func(int) (int64, error)
	cleanupCountFn           func(int) (int64, error)

	heartbeatOK       bool
	heartbeatErr      error
	completeCalls     int
	completedHTML     string
	completedRun      *IQTestRun
	failCalls         int
	failCode          string
	failMessage       string
	runAccountID      *int64
	setAccountCalls   int
	runResult         *IQTestRun
	degradedAccountID int64
	restoredAccountID int64
	requeueResult     bool
	requeueCalls      int
	requeueCode       string
	requeueMaxRetries int
}

func (r *iqTestRepoStub) GetConfig(context.Context) (*IQTestConfig, error) {
	if r.cfgErr != nil {
		return nil, r.cfgErr
	}
	if r.cfg == nil {
		return &IQTestConfig{Prompt: IQTestDefaultPrompt, PromptVersion: 1, Version: 1, PromptMode: IQTestPromptModeFixed}, nil
	}
	cp := *r.cfg
	cp.PromptVariants = append([]string(nil), r.cfg.PromptVariants...)
	return &cp, nil
}
func (r *iqTestRepoStub) UpdateConfig(_ context.Context, cfg *IQTestConfig) (*IQTestConfig, error) {
	r.updateConfigCalls++
	if r.updateConfigErr != nil {
		return nil, r.updateConfigErr
	}
	if r.updateConfigFn != nil {
		return r.updateConfigFn(cfg)
	}
	cp := *cfg
	cp.Version++
	cp.UpdatedAt = time.Now()
	r.cfg = &cp
	return &cp, nil
}
func (r *iqTestRepoStub) UpdatePrompt(_ context.Context, prompt, mode string, variants []string, actor, version int64) (*IQTestConfig, error) {
	r.updatePromptCalls++
	if r.updatePromptFn != nil {
		return r.updatePromptFn(prompt, mode, variants, actor, version)
	}
	cp := *r.cfg
	cp.Prompt = prompt
	cp.PromptMode = mode
	cp.PromptVariants = variants
	cp.PromptVersion++
	cp.PromptUpdatedBy = actor
	cp.Version++
	r.cfg = &cp
	return &cp, nil
}
func (r *iqTestRepoStub) UpdateCleanupResult(_ context.Context, at time.Time, deleted int64, errMsg string) error {
	r.updateCleanupCalls++
	r.updateCleanupAt = at
	r.updateCleanupCount = deleted
	r.updateCleanupErr = errMsg
	return nil
}
func (r *iqTestRepoStub) ListTargets(context.Context) ([]IQTestTarget, error) {
	return r.targets, nil
}
func (r *iqTestRepoStub) GetTarget(_ context.Context, id int64) (*IQTestTarget, error) {
	if r.getTargetErr != nil {
		return nil, r.getTargetErr
	}
	if t, ok := r.targetByID[id]; ok {
		cp := t
		return &cp, nil
	}
	for _, t := range r.targets {
		if t.ID == id {
			cp := t
			return &cp, nil
		}
	}
	return nil, ErrIQTestNotFound
}
func (r *iqTestRepoStub) GetTargetByGroupID(context.Context, int64) (*IQTestTarget, error) {
	return nil, ErrIQTestNotFound
}
func (r *iqTestRepoStub) CreateTarget(_ context.Context, t *IQTestTarget) (*IQTestTarget, error) {
	cp := *t
	cp.ID = 101
	cp.Version = 1
	r.createdTarget = &cp
	return &cp, nil
}
func (r *iqTestRepoStub) UpdateTarget(_ context.Context, t *IQTestTarget) (*IQTestTarget, error) {
	if r.updateTargetErr != nil {
		return nil, r.updateTargetErr
	}
	cp := *t
	cp.Version++
	r.updatedTarget = &cp
	return &cp, nil
}
func (r *iqTestRepoStub) SetTargetEnabled(_ context.Context, id int64, enabled bool, actor int64) (*IQTestTarget, error) {
	t, ok := r.targetByID[id]
	if !ok {
		return nil, ErrIQTestNotFound
	}
	t.Enabled = enabled
	return &t, nil
}
func (r *iqTestRepoStub) DeleteTarget(context.Context, int64) error   { return nil }
func (r *iqTestRepoStub) PinRun(context.Context, int64, *int64) error { return nil }
func (r *iqTestRepoStub) ListDueTargets(context.Context, time.Time, int) ([]IQTestTarget, error) {
	return nil, nil
}
func (r *iqTestRepoStub) EnqueueScheduled(_ context.Context, _ int64, _ time.Time, d IQTestEnqueueDecision) error {
	r.enqueueScheduleDecisions = append(r.enqueueScheduleDecisions, d)
	return nil
}
func (r *iqTestRepoStub) EnqueueManual(context.Context, int64, string, string, string, int64, string, int64) (int64, error) {
	r.enqueueManualCalls++
	return 501, nil
}
func (r *iqTestRepoStub) HasActiveRun(context.Context, int64) (bool, error) { return false, nil }
func (r *iqTestRepoStub) Claim(context.Context) (*IQTestRun, error)         { return nil, nil }
func (r *iqTestRepoStub) Heartbeat(context.Context, int64, string) (bool, error) {
	if r.heartbeatErr != nil {
		return false, r.heartbeatErr
	}
	return r.heartbeatOK, nil
}
func (r *iqTestRepoStub) CompleteRun(_ context.Context, run *IQTestRun, html, _ string) (bool, error) {
	r.completeCalls++
	r.completedRun = run
	r.completedHTML = html
	return true, nil
}
func (r *iqTestRepoStub) FailRun(_ context.Context, _ int64, _, code, message string) (bool, error) {
	r.failCalls++
	r.failCode = code
	r.failMessage = message
	return true, nil
}
func (r *iqTestRepoStub) SetRunAccount(_ context.Context, _ int64, accountID int64) error {
	r.setAccountCalls++
	r.runAccountID = &accountID
	return nil
}
func (r *iqTestRepoStub) Recover(context.Context) error { return nil }
func (r *iqTestRepoStub) ListRuns(context.Context, IQTestRunFilter) ([]IQTestRun, int64, error) {
	return nil, 0, nil
}
func (r *iqTestRepoStub) GetRun(context.Context, int64) (*IQTestRun, error) {
	if r.runResult != nil {
		cp := *r.runResult
		return &cp, nil
	}
	return nil, ErrIQTestNotFound
}
func (r *iqTestRepoStub) GetRunContent(context.Context, int64) (string, error) {
	return "", ErrIQTestNotFound
}
func (r *iqTestRepoStub) SetRunHidden(context.Context, int64, bool) error { return nil }
func (r *iqTestRepoStub) DegradeRunAccount(_ context.Context, accountID int64) error {
	r.degradedAccountID = accountID
	return nil
}
func (r *iqTestRepoStub) RestoreRunAccount(_ context.Context, accountID int64) error {
	r.restoredAccountID = accountID
	return nil
}
func (r *iqTestRepoStub) RequeueRun(_ context.Context, _ int64, _, code, _ string, maxRetries int) (bool, error) {
	r.requeueCalls++
	r.requeueCode = code
	r.requeueMaxRetries = maxRetries
	return r.requeueResult, nil
}
func (r *iqTestRepoStub) DeleteRun(context.Context, int64) error { return nil }
func (r *iqTestRepoStub) LatestRunsByTarget(context.Context, []int64) (map[int64]*IQTestRunBrief, error) {
	return map[int64]*IQTestRunBrief{}, nil
}
func (r *iqTestRepoStub) PublicRunCounts(context.Context, []int64) (map[int64]int, error) {
	return map[int64]int{}, nil
}
func (r *iqTestRepoStub) PublicTargetStats(context.Context, []int64) (map[int64]IQTestPublicTargetStats, error) {
	return map[int64]IQTestPublicTargetStats{}, nil
}
func (r *iqTestRepoStub) CurrentPublicRuns(context.Context, []int64) ([]IQTestRun, error) {
	return []IQTestRun{}, nil
}
func (r *iqTestRepoStub) ListSucceededRunsForTarget(context.Context, int64, int) ([]IQTestRun, error) {
	return []IQTestRun{}, nil
}
func (r *iqTestRepoStub) Counts(context.Context) (int, int, *time.Time, error) { return 0, 0, nil, nil }
func (r *iqTestRepoStub) CleanupPreview(context.Context, int, int, int) (*IQTestCleanupPreview, error) {
	if r.cleanupPreviewErr != nil {
		return nil, r.cleanupPreviewErr
	}
	if r.cleanupPreviewResult != nil {
		return r.cleanupPreviewResult, nil
	}
	return &IQTestCleanupPreview{}, nil
}
func (r *iqTestRepoStub) CleanupBatchAge(_ context.Context, _ int, _ int) (int64, error) {
	r.cleanupAgeCalls++
	if r.cleanupAgeFn != nil {
		return r.cleanupAgeFn(r.cleanupAgeCalls)
	}
	return 0, nil
}
func (r *iqTestRepoStub) CleanupBatchFailed(context.Context, int, int) (int64, error) {
	r.cleanupFailedCalls++
	return 0, nil
}
func (r *iqTestRepoStub) CleanupBatchCount(_ context.Context, _ int, _ int) (int64, error) {
	r.cleanupCountCalls++
	if r.cleanupCountFn != nil {
		return r.cleanupCountFn(r.cleanupCountCalls)
	}
	return 0, nil
}

type iqTestAdminStub struct {
	groups           map[int64]*Group
	err              error
	userEmail        map[int64]string
	updatedAccountID int64
	updatedPriority  *int
	accountPriority  int
	updateAccountErr error
}

func (s *iqTestAdminStub) GetGroup(_ context.Context, id int64) (*Group, error) {
	if s.err != nil {
		return nil, s.err
	}
	if g, ok := s.groups[id]; ok {
		return g, nil
	}
	return nil, errors.New("not found")
}
func (s *iqTestAdminStub) GetAllGroupsIncludingInactive(context.Context) ([]Group, error) {
	out := []Group{}
	for _, g := range s.groups {
		out = append(out, *g)
	}
	return out, nil
}
func (s *iqTestAdminStub) GetUser(_ context.Context, id int64) (*User, error) {
	if email, ok := s.userEmail[id]; ok {
		return &User{ID: id, Email: email}, nil
	}
	return nil, errors.New("not found")
}
func (s *iqTestAdminStub) GetAccountsByIDs(_ context.Context, _ []int64) ([]*Account, error) {
	return []*Account{}, nil
}
func (s *iqTestAdminStub) GetAccount(_ context.Context, id int64) (*Account, error) {
	return &Account{ID: id, Priority: s.accountPriority}, nil
}
func (s *iqTestAdminStub) UpdateAccount(_ context.Context, id int64, input *UpdateAccountInput) (*Account, error) {
	if s.updateAccountErr != nil {
		return nil, s.updateAccountErr
	}
	s.updatedAccountID = id
	if input != nil && input.Priority != nil {
		p := *input.Priority
		s.updatedPriority = &p
		s.accountPriority = p
	}
	return &Account{ID: id, Priority: s.accountPriority}, nil
}

type iqTestGroupStub struct{ groups []Group }

func (s *iqTestGroupStub) ListActive(context.Context) ([]Group, error) { return s.groups, nil }

type iqTestAPIKeyStub struct {
	keys     map[int64]*APIKey
	checkErr error
}

func (s *iqTestAPIKeyStub) GetByID(_ context.Context, id int64) (*APIKey, error) {
	if k, ok := s.keys[id]; ok {
		return k, nil
	}
	return nil, errors.New("not found")
}
func (s *iqTestAPIKeyStub) CheckAPIKeyQuotaAndExpiry(apiKey *APIKey) error {
	if s.checkErr != nil {
		return s.checkErr
	}
	if apiKey.IsExpired() {
		return ErrAPIKeyExpired
	}
	if apiKey.IsQuotaExhausted() {
		return ErrAPIKeyQuotaExhausted
	}
	return nil
}

type iqTestUsageStub struct {
	logs []UsageLog
	err  error
}

func (s *iqTestUsageStub) ListWithFilters(context.Context, pagination.PaginationParams, usagestats.UsageLogFilters) ([]UsageLog, *pagination.PaginationResult, error) {
	if s.err != nil {
		return nil, nil, s.err
	}
	return s.logs, nil, nil
}

type iqTestSettingStub struct{ url string }

func (s *iqTestSettingStub) GetFrontendURL(context.Context) string { return s.url }

type iqTestNotifyingSettingStub struct {
	iqTestSettingStub
	notifyCount int
}

func (s *iqTestNotifyingSettingStub) NotifyPublicSettingsChanged() { s.notifyCount++ }

type iqTestPelicanStub struct {
	base string
	src  string
	err  error
}

func (s *iqTestPelicanStub) ResolveBaseURL(context.Context, string, string, string) (string, string, error) {
	if s.err != nil {
		return "", "", s.err
	}
	return s.base, s.src, nil
}
func (s *iqTestPelicanStub) ListModels(context.Context, string, string) ([]PelicanModel, error) {
	return nil, nil
}

func newIQTestFixture(t *testing.T) (*IQTestService, *iqTestRepoStub, *iqTestAdminStub, *iqTestAPIKeyStub, *iqTestUsageStub) {
	t.Helper()
	repo := &iqTestRepoStub{targetByID: map[int64]IQTestTarget{}, heartbeatOK: true}
	groupID := int64(12)
	admin := &iqTestAdminStub{
		groups:    map[int64]*Group{12: {ID: 12, Name: "Group 12", Platform: PlatformOpenAI, Status: StatusActive}},
		userEmail: map[int64]string{1: "admin@example.com"},
	}
	keys := &iqTestAPIKeyStub{keys: map[int64]*APIKey{
		88: {ID: 88, Name: "iq-pro1", Key: "sk-abc1234567890", UserID: 1, GroupID: &groupID, Status: StatusActive},
	}}
	usage := &iqTestUsageStub{}
	svc := &IQTestService{
		repo:     repo,
		admin:    admin,
		groups:   &iqTestGroupStub{groups: []Group{{ID: 12, Name: "Group 12", Platform: PlatformOpenAI, Status: StatusActive}}},
		apiKeys:  keys,
		usage:    usage,
		settings: &iqTestSettingStub{url: "https://frontend.example.com"},
		pelican:  &iqTestPelicanStub{base: "https://api.example.com", src: "api_base_url"},
		client:   nil,
		location: time.UTC,
	}
	return svc, repo, admin, keys, usage
}

func validIQTestTargetInput() IQTestTargetInput {
	return IQTestTargetInput{
		GroupID:         12,
		SortOrder:       10,
		Enabled:         true,
		IsPublic:        true,
		APIKeyID:        88,
		Protocol:        IQTestProtocolResponses,
		ModelPool:       []IQTestModelPoolItem{{Model: "gpt-6.3-astra", ReasoningEffort: "low"}},
		Rotation:        IQTestRotationRoundRobin,
		IntervalMinutes: 60,
		JitterSeconds:   300,
	}
}

func TestIQTestTargetValidation(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, keys, _ := newIQTestFixture(t)
	groupID := int64(13)
	keys.keys[99] = &APIKey{ID: 99, Name: "other", Key: "sk-other1234567", UserID: 1, GroupID: &groupID, Status: StatusActive}
	keys.keys[100] = &APIKey{ID: 100, Name: "inactive", Key: "sk-inactive12345", UserID: 1, GroupID: &groupID, Status: StatusDisabled}
	keys.keys[98] = &APIKey{ID: 98, Name: "someone-else", Key: "sk-else123456789", UserID: 2, GroupID: &groupID, Status: StatusActive}

	mismatch := validIQTestTargetInput()
	mismatch.APIKeyID = 99
	_, err := svc.CreateTarget(ctx, mismatch, 1)
	require.ErrorIs(t, err, ErrIQTestKeyGroupMismatch)

	foreign := validIQTestTargetInput()
	foreign.APIKeyID = 98
	_, err = svc.CreateTarget(ctx, foreign, 1)
	require.ErrorIs(t, err, ErrIQTestKeyForbidden)
	_, err = svc.Models(ctx, 98, 1)
	require.ErrorIs(t, err, ErrIQTestKeyForbidden)
	models, err := svc.Models(ctx, 88, 1)
	require.NoError(t, err)
	require.NotNil(t, models)

	emptyPool := validIQTestTargetInput()
	emptyPool.ModelPool = nil
	_, err = svc.CreateTarget(ctx, emptyPool, 1)
	require.Error(t, err)

	dupPool := validIQTestTargetInput()
	dupPool.ModelPool = []IQTestModelPoolItem{{Model: "m", ReasoningEffort: "low"}, {Model: " m ", ReasoningEffort: "high"}}
	_, err = svc.CreateTarget(ctx, dupPool, 1)
	require.Error(t, err)

	bigPool := validIQTestTargetInput()
	for i := 0; i < 9; i++ {
		bigPool.ModelPool = append(bigPool.ModelPool, IQTestModelPoolItem{Model: string(rune('a' + i)), ReasoningEffort: "low"})
	}
	_, err = svc.CreateTarget(ctx, bigPool, 1)
	require.Error(t, err)

	badEffort := validIQTestTargetInput()
	badEffort.ModelPool = []IQTestModelPoolItem{{Model: "m", ReasoningEffort: "turbo"}}
	_, err = svc.CreateTarget(ctx, badEffort, 1)
	require.Error(t, err)

	halfActive := validIQTestTargetInput()
	start := 8
	halfActive.ActiveStartHour = &start
	_, err = svc.CreateTarget(ctx, halfActive, 1)
	require.Error(t, err)

	badProtocol := validIQTestTargetInput()
	badProtocol.Protocol = "grpc"
	_, err = svc.CreateTarget(ctx, badProtocol, 1)
	require.Error(t, err)

	// Valid create
	created, err := svc.CreateTarget(ctx, validIQTestTargetInput(), 1)
	require.NoError(t, err)
	require.NotNil(t, created)
	require.NotNil(t, repo.createdTarget)
	require.WithinDuration(t, time.Now().Add(60*time.Second), *repo.createdTarget.NextRunAt, 2*time.Second)
	require.Equal(t, int64(1), repo.createdTarget.CreatedBy)
}

func TestIQTestUpdateTargetVersionConflict(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, _, _ := newIQTestFixture(t)
	existing := IQTestTarget{
		ID: 7, GroupID: 12, APIKeyID: 88, Protocol: IQTestProtocolResponses, Enabled: true, IsPublic: true,
		ModelPool: []IQTestModelPoolItem{{Model: "m", ReasoningEffort: "low"}}, Rotation: IQTestRotationRoundRobin,
		IntervalMinutes: 60, Version: 3,
	}
	repo.targetByID[7] = existing
	repo.updateTargetErr = ErrIQTestVersionConflict
	input := validIQTestTargetInput()
	input.Version = 2
	_, err := svc.UpdateTarget(ctx, 7, input, 1)
	require.ErrorIs(t, err, ErrIQTestVersionConflict)
}

func TestIQTestNextRunAtUpdates(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, _, _ := newIQTestFixture(t)
	future := time.Now().Add(200 * time.Minute)
	existing := IQTestTarget{
		ID: 7, GroupID: 12, APIKeyID: 88, Protocol: IQTestProtocolResponses, Enabled: true, IsPublic: true,
		ModelPool: []IQTestModelPoolItem{{Model: "m", ReasoningEffort: "low"}}, Rotation: IQTestRotationRoundRobin,
		IntervalMinutes: 60, Version: 3, NextRunAt: &future,
	}
	repo.targetByID[7] = existing

	input := validIQTestTargetInput()
	input.Version = 3
	input.IntervalMinutes = 120
	input.SortOrder = existing.SortOrder
	_, err := svc.UpdateTarget(ctx, 7, input, 1)
	require.NoError(t, err)
	require.NotNil(t, repo.updatedTarget.NextRunAt)
	require.WithinDuration(t, time.Now().Add(120*time.Minute), *repo.updatedTarget.NextRunAt, 2*time.Second)

	// Re-enable a disabled target with a far future next_run_at clamps to interval.
	disabled := existing
	disabled.Enabled = false
	disabled.IntervalMinutes = 10
	disabled.Version = 4
	repo.targetByID[7] = disabled
	input.Enabled = true
	input.Version = 4
	input.IntervalMinutes = 10
	_, err = svc.UpdateTarget(ctx, 7, input, 1)
	require.NoError(t, err)
	require.WithinDuration(t, time.Now().Add(10*time.Minute), *repo.updatedTarget.NextRunAt, 2*time.Second)
}

func TestIQTestEvaluateTargetHealth(t *testing.T) {
	svc, _, _, keys, _ := newIQTestFixture(t)
	group := &Group{ID: 12, Status: StatusActive}
	groupID := int64(12)
	target := &IQTestTarget{GroupID: 12}
	key := &APIKey{ID: 88, Status: StatusActive, GroupID: &groupID}

	require.Equal(t, IQTestHealthGroupMissing, svc.evaluateTargetHealth(nil, key, target))
	require.Equal(t, IQTestHealthGroupInactive, svc.evaluateTargetHealth(&Group{ID: 12, Status: StatusDisabled}, key, target))
	require.Equal(t, IQTestHealthKeyMissing, svc.evaluateTargetHealth(group, nil, target))
	other := int64(13)
	require.Equal(t, IQTestHealthKeyGroupMismatch, svc.evaluateTargetHealth(group, &APIKey{Status: StatusActive, GroupID: &other}, target))
	require.Equal(t, IQTestHealthKeyInactive, svc.evaluateTargetHealth(group, &APIKey{Status: StatusDisabled, GroupID: &groupID}, target))
	require.Equal(t, IQTestHealthOK, svc.evaluateTargetHealth(group, key, target))

	keys.checkErr = ErrAPIKeyQuotaExhausted
	require.Equal(t, IQTestHealthKeyInactive, svc.evaluateTargetHealth(group, key, target))
}

func TestIQTestActiveHours(t *testing.T) {
	svc := &IQTestService{location: time.FixedZone("Asia/Shanghai", 8*3600)}
	start, end := 22, 6
	cross := &IQTestTarget{ActiveStartHour: &start, ActiveEndHour: &end}
	require.True(t, svc.withinActiveHours(cross, time.Date(2026, 1, 1, 14, 0, 0, 0, time.UTC)))   // 22:00 CST
	require.False(t, svc.withinActiveHours(cross, time.Date(2026, 1, 1, 13, 59, 0, 0, time.UTC))) // 21:59 CST
	require.True(t, svc.withinActiveHours(cross, time.Date(2026, 1, 1, 21, 59, 0, 0, time.UTC)))  // 05:59 CST
	require.False(t, svc.withinActiveHours(cross, time.Date(2026, 1, 1, 22, 0, 0, 0, time.UTC)))  // 06:00 CST

	s, e := 8, 24
	same := &IQTestTarget{ActiveStartHour: &s, ActiveEndHour: &e}
	require.True(t, svc.withinActiveHours(same, time.Date(2026, 1, 1, 15, 59, 0, 0, time.UTC))) // 23:59 CST
	require.False(t, svc.withinActiveHours(same, time.Date(2026, 1, 1, 16, 0, 0, 0, time.UTC))) // 00:00 CST
	require.False(t, svc.withinActiveHours(same, time.Date(2026, 1, 1, 23, 0, 0, 0, time.UTC))) // 07:00 CST
	require.True(t, svc.withinActiveHours(&IQTestTarget{}, time.Now()))
}

func TestIQTestTrafficGateDecision(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _, usage := newIQTestFixture(t)
	cfg := &IQTestConfig{Prompt: "draw", PromptVersion: 3, PromptMode: IQTestPromptModeFixed}
	target := &IQTestTarget{ID: 1, GroupID: 12, APIKeyID: 88, Enabled: true, TrafficGateMinutes: 30,
		ModelPool: []IQTestModelPoolItem{{Model: "m1", ReasoningEffort: "low"}}, Rotation: IQTestRotationRoundRobin}
	repo := svc.repo.(*iqTestRepoStub)

	usage.logs = nil
	dec := svc.decide(ctx, cfg, target)
	require.Equal(t, "no_recent_traffic", dec.SkipReason)

	usage.logs = []UsageLog{{APIKeyID: 88}}
	dec = svc.decide(ctx, cfg, target)
	require.Equal(t, "no_recent_traffic", dec.SkipReason)

	usage.logs = []UsageLog{{APIKeyID: 77}}
	dec = svc.decide(ctx, cfg, target)
	require.Empty(t, dec.SkipReason)
	require.Equal(t, "m1", dec.Model)
	require.Equal(t, "low", dec.ReasoningEffort)
	require.Equal(t, "draw", dec.ActualPrompt)
	require.Equal(t, int64(3), dec.PromptVersion)

	usage.err = errors.New("db unavailable")
	dec = svc.decide(ctx, cfg, target)
	require.Empty(t, dec.SkipReason)
	require.Equal(t, "m1", dec.Model)
	_ = repo
}

func TestIQTestPromptValidationAndVersioning(t *testing.T) {
	_, _, _, _, _ = newIQTestFixture(t)
	_, _, _, err := normalizeIQTestPromptInput(&IQTestPromptInput{Prompt: "  ", PromptMode: IQTestPromptModeFixed})
	require.Error(t, err)
	long := make([]byte, 4001)
	for i := range long {
		long[i] = 'a'
	}
	_, _, _, err = normalizeIQTestPromptInput(&IQTestPromptInput{Prompt: string(long), PromptMode: IQTestPromptModeFixed})
	require.Error(t, err)
	_, _, _, err = normalizeIQTestPromptInput(&IQTestPromptInput{Prompt: "x", PromptMode: IQTestPromptModeVariants, PromptVariants: []string{" ", ""}})
	require.Error(t, err)
	prompt, mode, variants, err := normalizeIQTestPromptInput(&IQTestPromptInput{
		Prompt: " hello ", PromptMode: IQTestPromptModeVariants,
		PromptVariants: []string{" a ", "a", "", "b"},
	})
	require.NoError(t, err)
	require.Equal(t, "hello", prompt)
	require.Equal(t, IQTestPromptModeVariants, mode)
	require.Equal(t, []string{"a", "b"}, variants)

	ctx := context.Background()
	svc, repo, _, _, _ := newIQTestFixture(t)
	repo.cfg = &IQTestConfig{Prompt: "same", PromptMode: IQTestPromptModeFixed, PromptVersion: 2, Version: 5, PromptUpdatedAt: time.Now()}
	view, err := svc.UpdatePrompt(ctx, IQTestPromptInput{Prompt: "same", PromptMode: IQTestPromptModeFixed, Version: 5}, 1)
	require.NoError(t, err)
	require.Equal(t, 0, repo.updatePromptCalls)
	require.Equal(t, int64(2), view.PromptVersion)
	require.Equal(t, int64(5), view.Version)

	repo.cfg = &IQTestConfig{Prompt: "same", PromptMode: IQTestPromptModeFixed, PromptVersion: 2, Version: 5, PromptUpdatedAt: time.Now()}
	view, err = svc.UpdatePrompt(ctx, IQTestPromptInput{Prompt: "changed", PromptMode: IQTestPromptModeFixed, Version: 5}, 9)
	require.NoError(t, err)
	require.Equal(t, 1, repo.updatePromptCalls)
	require.Equal(t, int64(3), view.PromptVersion)
	require.Equal(t, int64(6), view.Version)

	_, err = svc.UpdatePrompt(ctx, IQTestPromptInput{Prompt: "changed", PromptMode: IQTestPromptModeFixed, Version: 1}, 9)
	require.ErrorIs(t, err, ErrIQTestVersionConflict)
}

func TestIQTestConfigValidation(t *testing.T) {
	base := func() IQTestConfigInput {
		return IQTestConfigInput{
			FeatureEnabled: true, Visibility: "admin", SchedulerEnabled: true,
			MaxConcurrency: 2, RunTimeoutSeconds: 600, MaxOutputTokens: 32768, PublicHistoryLimit: 24,
			Cleanup: IQTestCleanupConfigInput{Enabled: true, IntervalHours: 24, RetentionDays: 30, FailedRetentionDays: 7, RetentionPerTarget: 50},
			Version: 1,
		}
	}
	in := base()
	in.Cleanup.FailedRetentionDays = 40
	require.Error(t, validateIQTestConfigInput(&in))

	for _, bad := range []int{1, 9, 1001} {
		in = base()
		in.Cleanup.RetentionPerTarget = bad
		require.Error(t, validateIQTestConfigInput(&in))
	}
	in = base()
	in.Cleanup.RetentionPerTarget = 0
	require.NoError(t, validateIQTestConfigInput(&in))

	in = base()
	in.Visibility = "everyone"
	require.Error(t, validateIQTestConfigInput(&in))

	in = base()
	in.BaseURLOverride = "ftp://localhost"
	require.Error(t, validateIQTestConfigInput(&in))
	in = base()
	in.MaxRetries = -1
	require.Error(t, validateIQTestConfigInput(&in))
	in = base()
	in.MaxRetries = 11
	require.Error(t, validateIQTestConfigInput(&in))
	in = base()
	in.MaxRetries = 3
	require.NoError(t, validateIQTestConfigInput(&in))

	in = base()
	in.BaseURLOverride = "http://127.0.0.1:8080"
	require.NoError(t, validateIQTestConfigInput(&in))

	ctx := context.Background()
	svc, repo, _, _, _ := newIQTestFixture(t)
	repo.updateConfigErr = ErrIQTestVersionConflict
	in = base()
	_, err := svc.UpdateConfig(ctx, in, 1)
	require.ErrorIs(t, err, ErrIQTestVersionConflict)
}

func TestIQTestUpdateConfigNotifiesPublicSettingsCacheInvalidation(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, _, _ := newIQTestFixture(t)
	repo.cfg = &IQTestConfig{Version: 1, Prompt: IQTestDefaultPrompt, PromptMode: IQTestPromptModeFixed, PromptVersion: 1}
	settingsStub := &iqTestNotifyingSettingStub{iqTestSettingStub: iqTestSettingStub{url: "https://frontend.example.com"}}
	svc.settings = settingsStub
	view, err := svc.UpdateConfig(ctx, IQTestConfigInput{
		FeatureEnabled: true, Visibility: "all", SchedulerEnabled: true,
		MaxConcurrency: 2, RunTimeoutSeconds: 600, MaxRetries: 3, MaxOutputTokens: 32768, PublicHistoryLimit: 24,
		Cleanup: IQTestCleanupConfigInput{Enabled: true, IntervalHours: 24, RetentionDays: 30, FailedRetentionDays: 7, RetentionPerTarget: 50},
		Version: 1,
	}, 1)
	require.NoError(t, err)
	require.True(t, view.FeatureEnabled)
	require.Equal(t, "all", view.Visibility)
	require.Equal(t, 1, settingsStub.notifyCount, "public settings HTML cache must be invalidated")
}

func TestIQTestAutoCleanupTrigger(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, _, _ := newIQTestFixture(t)

	cfg := &IQTestConfig{CleanupEnabled: false, CleanupIntervalHours: 24, RetentionDays: 30, FailedRetentionDays: 7, RetentionPerTarget: 50}
	svc.maybeAutoCleanup(ctx, cfg)
	require.Equal(t, 0, repo.cleanupAgeCalls)

	last := time.Now()
	cfg = &IQTestConfig{CleanupEnabled: true, CleanupIntervalHours: 24, RetentionDays: 30, FailedRetentionDays: 7, RetentionPerTarget: 50, LastCleanupAt: &last}
	svc.maybeAutoCleanup(ctx, cfg)
	require.Equal(t, 0, repo.cleanupAgeCalls)

	cfg.LastCleanupAt = nil
	svc.maybeAutoCleanup(ctx, cfg)
	require.Equal(t, 1, repo.cleanupAgeCalls)
	require.Equal(t, 1, repo.cleanupFailedCalls)
	require.Equal(t, 1, repo.updateCleanupCalls)
	require.Equal(t, "", repo.updateCleanupErr)

	// Error path still writes last_cleanup_at / error.
	repo.updateCleanupCalls = 0
	repo.cleanupAgeCalls = 0
	repo.cleanupAgeFn = func(int) (int64, error) { return 0, errors.New("cleanup failed") }
	svc.maybeAutoCleanup(ctx, cfg)
	require.Equal(t, 1, repo.updateCleanupCalls)
	require.Contains(t, repo.updateCleanupErr, "cleanup failed")

	// retention_per_target = 0 skips count cleanup; > 0 executes it.
	repo.cleanupAgeFn = nil
	repo.cleanupAgeCalls = 0
	repo.cleanupCountCalls = 0
	cfg.RetentionPerTarget = 0
	svc.maybeAutoCleanup(ctx, cfg)
	require.Equal(t, 0, repo.cleanupCountCalls)
	cfg.RetentionPerTarget = 50
	svc.maybeAutoCleanup(ctx, cfg)
	require.Equal(t, 1, repo.cleanupCountCalls)
}

func TestNewIQTestServiceTimezoneAndFeatureCache(t *testing.T) {
	repo := &iqTestRepoStub{cfg: &IQTestConfig{FeatureEnabled: true, Visibility: "all", Prompt: "x", PromptVersion: 1, Version: 1}}
	svc := NewIQTestService(repo, nil, nil, nil, nil, nil, nil, nil, nil, &config.Config{Timezone: "UTC"})
	require.NotNil(t, svc.location)
	enabled, visibility := svc.IQTestFeature(context.Background())
	require.True(t, enabled)
	require.Equal(t, "all", visibility)

	repo.cfgErr = errors.New("offline")
	svc.setFeatureCache(true, "all")
	repo.cfgErr = nil
	// Cache still serves the previous value until expiry.
	enabled, visibility = svc.IQTestFeature(context.Background())
	require.True(t, enabled)
	require.Equal(t, "all", visibility)

	empty := NewIQTestService(&iqTestRepoStub{cfgErr: errors.New("offline")}, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	enabled, visibility = empty.IQTestFeature(context.Background())
	require.False(t, enabled)
	require.Equal(t, "admin", visibility)
}

func TestIQTestDegradeRunAccount(t *testing.T) {
	ctx := context.Background()
	svc, repo, admin, _, _ := newIQTestFixture(t)
	accountID := int64(45)
	repo.runResult = &IQTestRun{ID: 77, AccountID: &accountID}
	admin.accountPriority = 100

	// Default increment is 20.
	require.NoError(t, svc.DegradeRunAccount(ctx, 77, 0))
	require.Equal(t, accountID, admin.updatedAccountID)
	require.NotNil(t, admin.updatedPriority)
	require.Equal(t, 120, *admin.updatedPriority)
	require.Equal(t, accountID, repo.degradedAccountID)

	// Repeated degrade with a custom increment accumulates.
	require.NoError(t, svc.DegradeRunAccount(ctx, 77, 10))
	require.Equal(t, 130, *admin.updatedPriority)
	require.Error(t, svc.DegradeRunAccount(ctx, 77, -1))
	require.Error(t, svc.DegradeRunAccount(ctx, 77, 10001))

	// Restore sets the requested priority and clears the degraded flag.
	require.NoError(t, svc.RestoreRunAccount(ctx, 77, 50))
	require.Equal(t, 50, *admin.updatedPriority)
	require.Equal(t, accountID, repo.restoredAccountID)
	require.Error(t, svc.RestoreRunAccount(ctx, 77, -1))

	repo.runResult = &IQTestRun{ID: 78}
	require.ErrorIs(t, svc.DegradeRunAccount(ctx, 78, 20), ErrIQTestNoAccount)
	require.ErrorIs(t, svc.RestoreRunAccount(ctx, 78, 50), ErrIQTestNoAccount)
}
