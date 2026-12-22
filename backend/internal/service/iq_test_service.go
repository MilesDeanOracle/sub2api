package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	apperrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"
)

const iqTestPublicCacheTTL = 15 * time.Second

type iqTestPublicCache struct {
	mu        sync.Mutex
	overview  *IQTestOverview
	expiresAt time.Time
	epoch     uint64
	flight    singleflight.Group
}

func (c *iqTestPublicCache) load(ctx context.Context, build func(context.Context) (*IQTestOverview, error)) (*IQTestOverview, error) {
	now := time.Now()
	c.mu.Lock()
	if c.overview != nil && now.Before(c.expiresAt) {
		out := c.overview
		c.mu.Unlock()
		return out, nil
	}
	epoch := c.epoch
	c.mu.Unlock()
	key := fmt.Sprintf("%d", epoch)
	ch := c.flight.DoChan(key, func() (any, error) {
		buildCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		out, err := build(buildCtx)
		if err != nil {
			return nil, err
		}
		c.mu.Lock()
		if epoch == c.epoch {
			c.overview = out
			c.expiresAt = time.Now().Add(iqTestPublicCacheTTL)
		}
		c.mu.Unlock()
		return out, nil
	})
	select {
	case res := <-ch:
		if res.Err != nil {
			return nil, res.Err
		}
		out, _ := res.Val.(*IQTestOverview)
		return out, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *iqTestPublicCache) invalidate() {
	c.mu.Lock()
	c.epoch++
	c.overview = nil
	c.mu.Unlock()
}

type iqTestFeatureCacheEntry struct {
	enabled    bool
	visibility string
	expiresAt  time.Time
}

type IQTestService struct {
	repo        IQTestRepository
	admin       IQTestAdminReader
	groups      IQTestGroupReader
	apiKeys     IQTestAPIKeyReader
	usage       IQTestUsageReader
	settings    IQTestSettingReader
	pelican     IQTestPelicanReader
	lockCache   LeaderLockCache
	db          *sql.DB
	client      *http.Client
	location    *time.Location
	publicCache iqTestPublicCache

	heartbeatInterval time.Duration

	featureMu    sync.Mutex
	featureCache *iqTestFeatureCacheEntry

	wake       chan struct{}
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	once, stop sync.Once
}

func NewIQTestService(
	repo IQTestRepository,
	admin IQTestAdminReader,
	groups IQTestGroupReader,
	apiKeys IQTestAPIKeyReader,
	usage IQTestUsageReader,
	settings IQTestSettingReader,
	pelican IQTestPelicanReader,
	lockCache LeaderLockCache,
	db *sql.DB,
	cfg *config.Config,
) *IQTestService {
	loc := time.UTC
	if cfg != nil && strings.TrimSpace(cfg.Timezone) != "" {
		if loaded, err := time.LoadLocation(strings.TrimSpace(cfg.Timezone)); err == nil {
			loc = loaded
		}
	}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 180 * time.Second,
		IdleConnTimeout:       90 * time.Second,
		DisableCompression:    true,
		ForceAttemptHTTP2:     true,
	}
	return &IQTestService{
		repo:      repo,
		admin:     admin,
		groups:    groups,
		apiKeys:   apiKeys,
		usage:     usage,
		settings:  settings,
		pelican:   pelican,
		lockCache: lockCache,
		db:        db,
		client:    &http.Client{Transport: transport},
		location:  loc,
		wake:      make(chan struct{}, iqTestWorkers),
	}
}

func ProvideIQTestService(
	repo IQTestRepository,
	admin AdminService,
	groups *GroupService,
	apiKeys *APIKeyService,
	usage *UsageService,
	settings *SettingService,
	pelican *PelicanService,
	lockCache LeaderLockCache,
	db *sql.DB,
	cfg *config.Config,
) *IQTestService {
	svc := NewIQTestService(repo, admin, groups, apiKeys, usage, settings, pelican, lockCache, db, cfg)
	if settings != nil {
		settings.SetIQTestFeatureReader(svc)
	}
	svc.Start()
	return svc
}

func normalizeIQTestVisibility(value string) string {
	if value == "all" {
		return "all"
	}
	return "admin"
}

func (s *IQTestService) setFeatureCache(enabled bool, visibility string) {
	s.featureMu.Lock()
	s.featureCache = &iqTestFeatureCacheEntry{
		enabled:    enabled,
		visibility: normalizeIQTestVisibility(visibility),
		expiresAt:  time.Now().Add(30 * time.Second),
	}
	s.featureMu.Unlock()
}

// IQTestFeature implements IQTestFeatureReader. Failures fail closed.
func (s *IQTestService) IQTestFeature(ctx context.Context) (bool, string) {
	if s == nil || s.repo == nil {
		return false, "admin"
	}
	now := time.Now()
	s.featureMu.Lock()
	if c := s.featureCache; c != nil && now.Before(c.expiresAt) {
		enabled, visibility := c.enabled, c.visibility
		s.featureMu.Unlock()
		return enabled, visibility
	}
	s.featureMu.Unlock()
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		return false, "admin"
	}
	enabled, visibility := cfg.FeatureEnabled, normalizeIQTestVisibility(cfg.Visibility)
	s.setFeatureCache(enabled, visibility)
	return enabled, visibility
}

func (s *IQTestService) resolveBaseURL(ctx context.Context, cfg *IQTestConfig) (string, string, error) {
	if strings.TrimSpace(cfg.BaseURLOverride) != "" {
		return strings.TrimSpace(cfg.BaseURLOverride), "manual", nil
	}
	if s.pelican == nil {
		return "", "", errors.New("gateway resolver unavailable")
	}
	frontendURL := ""
	if s.settings != nil {
		frontendURL = s.settings.GetFrontendURL(ctx)
	}
	return s.pelican.ResolveBaseURL(ctx, "", frontendURL, "")
}

func (s *IQTestService) configView(ctx context.Context, cfg *IQTestConfig) *IQTestConfigView {
	base, source, err := s.resolveBaseURL(ctx, cfg)
	if err != nil {
		base, source = "", ""
	}
	var next *time.Time
	if cfg.LastCleanupAt != nil {
		t := cfg.LastCleanupAt.Add(time.Duration(cfg.CleanupIntervalHours) * time.Hour)
		next = &t
	}
	return &IQTestConfigView{
		FeatureEnabled:        cfg.FeatureEnabled,
		Visibility:            cfg.Visibility,
		SchedulerEnabled:      cfg.SchedulerEnabled,
		MaxConcurrency:        cfg.MaxConcurrency,
		RunTimeoutSeconds:     cfg.RunTimeoutSeconds,
		MaxRetries:            cfg.MaxRetries,
		MaxOutputTokens:       cfg.MaxOutputTokens,
		PublicHistoryLimit:    cfg.PublicHistoryLimit,
		BaseURLOverride:       cfg.BaseURLOverride,
		ResolvedBaseURL:       base,
		ResolvedBaseURLSource: source,
		Cleanup: IQTestCleanupConfigView{
			Enabled:             cfg.CleanupEnabled,
			IntervalHours:       cfg.CleanupIntervalHours,
			RetentionDays:       cfg.RetentionDays,
			FailedRetentionDays: cfg.FailedRetentionDays,
			RetentionPerTarget:  cfg.RetentionPerTarget,
			LastCleanupAt:       cfg.LastCleanupAt,
			LastCleanupDeleted:  cfg.LastCleanupDeleted,
			LastCleanupError:    cfg.LastCleanupError,
			NextCleanupAt:       next,
		},
		Version:   cfg.Version,
		UpdatedAt: cfg.UpdatedAt,
	}
}

func (s *IQTestService) GetConfig(ctx context.Context) (*IQTestConfigView, error) {
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	return s.configView(ctx, cfg), nil
}

func validateIQTestConfigInput(in *IQTestConfigInput) error {
	if in.Visibility != "all" && in.Visibility != "admin" {
		return iqTestInvalid("visibility must be 'all' or 'admin'")
	}
	if in.MaxConcurrency < 1 || in.MaxConcurrency > 4 {
		return iqTestInvalid("max_concurrency must be between 1 and 4")
	}
	if in.RunTimeoutSeconds < 60 || in.RunTimeoutSeconds > 1800 {
		return iqTestInvalid("run_timeout_seconds must be between 60 and 1800")
	}
	if in.MaxRetries < 0 || in.MaxRetries > 10 {
		return iqTestInvalid("max_retries must be between 0 and 10")
	}
	if in.MaxOutputTokens < 1024 || in.MaxOutputTokens > 131072 {
		return iqTestInvalid("max_output_tokens must be between 1024 and 131072")
	}
	if in.PublicHistoryLimit < 1 || in.PublicHistoryLimit > 100 {
		return iqTestInvalid("public_history_limit must be between 1 and 100")
	}
	if in.Cleanup.IntervalHours < 1 || in.Cleanup.IntervalHours > 720 {
		return iqTestInvalid("cleanup.interval_hours must be between 1 and 720")
	}
	if in.Cleanup.RetentionDays < 1 || in.Cleanup.RetentionDays > 3650 {
		return iqTestInvalid("cleanup.retention_days must be between 1 and 3650")
	}
	if in.Cleanup.FailedRetentionDays < 1 || in.Cleanup.FailedRetentionDays > 3650 {
		return iqTestInvalid("cleanup.failed_retention_days must be between 1 and 3650")
	}
	if in.Cleanup.FailedRetentionDays > in.Cleanup.RetentionDays {
		return iqTestInvalid("cleanup.failed_retention_days must not exceed cleanup.retention_days")
	}
	if in.Cleanup.RetentionPerTarget != 0 && (in.Cleanup.RetentionPerTarget < 10 || in.Cleanup.RetentionPerTarget > 1000) {
		return iqTestInvalid("cleanup.retention_per_target must be 0 or between 10 and 1000")
	}
	if in.Version <= 0 {
		return ErrIQTestVersionConflict
	}
	if _, err := normalizePelicanBaseURL(in.BaseURLOverride); err != nil {
		return iqTestInvalid("base_url_override is invalid: " + err.Error())
	}
	return nil
}

func (s *IQTestService) UpdateConfig(ctx context.Context, in IQTestConfigInput, actor int64) (*IQTestConfigView, error) {
	if err := validateIQTestConfigInput(&in); err != nil {
		return nil, err
	}
	normalizedBase, err := normalizePelicanBaseURL(in.BaseURLOverride)
	if err != nil {
		return nil, iqTestInvalid("base_url_override is invalid: " + err.Error())
	}
	cfg := &IQTestConfig{
		FeatureEnabled:       in.FeatureEnabled,
		Visibility:           in.Visibility,
		SchedulerEnabled:     in.SchedulerEnabled,
		MaxConcurrency:       in.MaxConcurrency,
		RunTimeoutSeconds:    in.RunTimeoutSeconds,
		MaxRetries:           in.MaxRetries,
		MaxOutputTokens:      in.MaxOutputTokens,
		PublicHistoryLimit:   in.PublicHistoryLimit,
		BaseURLOverride:      normalizedBase,
		CleanupEnabled:       in.Cleanup.Enabled,
		CleanupIntervalHours: in.Cleanup.IntervalHours,
		RetentionDays:        in.Cleanup.RetentionDays,
		FailedRetentionDays:  in.Cleanup.FailedRetentionDays,
		RetentionPerTarget:   in.Cleanup.RetentionPerTarget,
		Version:              in.Version,
		UpdatedBy:            actor,
	}
	updated, err := s.repo.UpdateConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	s.setFeatureCache(updated.FeatureEnabled, updated.Visibility)
	s.publicCache.invalidate()
	if notifier, ok := s.settings.(interface{ NotifyPublicSettingsChanged() }); ok {
		notifier.NotifyPublicSettingsChanged()
	}
	return s.configView(ctx, updated), nil
}

func (s *IQTestService) promptView(ctx context.Context, cfg *IQTestConfig) *IQTestPromptView {
	email := ""
	if cfg.PromptUpdatedBy > 0 && s.admin != nil {
		if user, err := s.admin.GetUser(ctx, cfg.PromptUpdatedBy); err == nil && user != nil {
			email = user.Email
		}
	}
	variants := cfg.PromptVariants
	if variants == nil {
		variants = []string{}
	}
	return &IQTestPromptView{
		Prompt:               cfg.Prompt,
		PromptMode:           cfg.PromptMode,
		PromptVariants:       variants,
		PromptVersion:        cfg.PromptVersion,
		PromptUpdatedAt:      cfg.PromptUpdatedAt,
		PromptUpdatedBy:      cfg.PromptUpdatedBy,
		PromptUpdatedByEmail: email,
		Version:              cfg.Version,
	}
}

func (s *IQTestService) GetPrompt(ctx context.Context) (*IQTestPromptView, error) {
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	return s.promptView(ctx, cfg), nil
}

func (s *IQTestService) DefaultPrompt() string { return IQTestDefaultPrompt }

func normalizeIQTestPromptInput(in *IQTestPromptInput) (prompt, mode string, variants []string, err error) {
	prompt = strings.TrimSpace(in.Prompt)
	if n := len([]rune(prompt)); n < 1 || n > IQTestPromptMaxRunes {
		return "", "", nil, iqTestInvalid("prompt must be 1 to 4000 characters")
	}
	mode = strings.TrimSpace(in.PromptMode)
	if mode != IQTestPromptModeFixed && mode != IQTestPromptModeVariants {
		return "", "", nil, iqTestInvalid("prompt_mode must be 'fixed' or 'variants'")
	}
	variants = make([]string, 0, len(in.PromptVariants))
	seen := map[string]bool{}
	for _, raw := range in.PromptVariants {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if n := len([]rune(v)); n > IQTestVariantMaxRunes {
			return "", "", nil, iqTestInvalid("each prompt variant must be at most 2000 characters")
		}
		if seen[v] {
			continue
		}
		seen[v] = true
		variants = append(variants, v)
	}
	if len(variants) > IQTestMaxVariants {
		return "", "", nil, iqTestInvalid("at most 20 prompt variants are allowed")
	}
	if mode == IQTestPromptModeVariants && len(variants) == 0 {
		return "", "", nil, iqTestInvalid("variants mode requires at least one prompt variant")
	}
	return prompt, mode, variants, nil
}

func equalStringSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (s *IQTestService) UpdatePrompt(ctx context.Context, in IQTestPromptInput, actor int64) (*IQTestPromptView, error) {
	if in.Version <= 0 {
		return nil, ErrIQTestVersionConflict
	}
	prompt, mode, variants, err := normalizeIQTestPromptInput(&in)
	if err != nil {
		return nil, err
	}
	current, err := s.repo.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	if current.Version != in.Version {
		return nil, ErrIQTestVersionConflict
	}
	if current.Prompt == prompt && current.PromptMode == mode && equalStringSlice(current.PromptVariants, variants) {
		return s.promptView(ctx, current), nil
	}
	updated, err := s.repo.UpdatePrompt(ctx, prompt, mode, variants, actor, in.Version)
	if err != nil {
		return nil, err
	}
	s.publicCache.invalidate()
	return s.promptView(ctx, updated), nil
}

func (s *IQTestService) CleanupPreview(ctx context.Context) (*IQTestCleanupPreview, error) {
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	return s.repo.CleanupPreview(ctx, cfg.RetentionDays, cfg.FailedRetentionDays, cfg.RetentionPerTarget)
}

func (s *IQTestService) CleanupNow(ctx context.Context) (*IQTestCleanupResult, error) {
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	deleted, _, err := s.runCleanup(ctx, cfg, true)
	if err != nil {
		return nil, err
	}
	return &IQTestCleanupResult{Deleted: deleted}, nil
}

func (s *IQTestService) Status(ctx context.Context) (*IQTestStatusView, error) {
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	queued, running, last, err := s.repo.Counts(ctx)
	if err != nil {
		return nil, err
	}
	return &IQTestStatusView{
		Queued:           queued,
		Running:          running,
		MaxConcurrency:   cfg.MaxConcurrency,
		SchedulerEnabled: cfg.SchedulerEnabled,
		LastCompletedAt:  last,
	}, nil
}

func maskIQTestAPIKey(key string) string {
	runes := []rune(strings.TrimSpace(key))
	if len(runes) <= 9 {
		return "…"
	}
	return string(runes[:5]) + "…" + string(runes[len(runes)-4:])
}

func (s *IQTestService) groupMap(ctx context.Context) (map[int64]*Group, error) {
	out := map[int64]*Group{}
	if s.admin == nil {
		return out, nil
	}
	groups, err := s.admin.GetAllGroupsIncludingInactive(ctx)
	if err != nil {
		return nil, err
	}
	for i := range groups {
		g := groups[i]
		out[g.ID] = &g
	}
	return out, nil
}

func (s *IQTestService) buildTargetViews(ctx context.Context, targets []IQTestTarget) ([]IQTestTargetView, error) {
	groups, err := s.groupMap(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(targets))
	for _, t := range targets {
		ids = append(ids, t.ID)
	}
	latest, err := s.repo.LatestRunsByTarget(ctx, ids)
	if err != nil {
		return nil, err
	}
	counts, err := s.repo.PublicRunCounts(ctx, ids)
	if err != nil {
		return nil, err
	}
	keyCache := map[int64]*APIKey{}
	userEmails := map[int64]string{}
	loadKey := func(id int64) *APIKey {
		if k, ok := keyCache[id]; ok {
			return k
		}
		var k *APIKey
		if s.apiKeys != nil {
			if got, err := s.apiKeys.GetByID(ctx, id); err == nil {
				k = got
			}
		}
		keyCache[id] = k
		return k
	}
	loadEmail := func(userID int64) string {
		if userID <= 0 || s.admin == nil {
			return ""
		}
		if email, ok := userEmails[userID]; ok {
			return email
		}
		email := ""
		if user, err := s.admin.GetUser(ctx, userID); err == nil && user != nil {
			email = user.Email
		}
		userEmails[userID] = email
		return email
	}
	out := make([]IQTestTargetView, 0, len(targets))
	for i := range targets {
		t := targets[i]
		view := IQTestTargetView{
			ID:                 t.ID,
			Group:              IQTestTargetGroupView{ID: t.GroupID},
			DisplayName:        t.DisplayName,
			SortOrder:          t.SortOrder,
			Enabled:            t.Enabled,
			IsPublic:           t.IsPublic,
			APIKey:             IQTestTargetAPIKeyView{ID: t.APIKeyID},
			Protocol:           t.Protocol,
			ModelPool:          t.ModelPool,
			Rotation:           t.Rotation,
			IntervalMinutes:    t.IntervalMinutes,
			JitterSeconds:      t.JitterSeconds,
			ActiveStartHour:    t.ActiveStartHour,
			ActiveEndHour:      t.ActiveEndHour,
			TrafficGateMinutes: t.TrafficGateMinutes,
			PinnedRunID:        t.PinnedRunID,
			NextRunAt:          t.NextRunAt,
			LastSkipReason:     t.LastSkipReason,
			LastSkipAt:         t.LastSkipAt,
			Version:            t.Version,
			Health:             s.evaluateTargetHealth(groups[t.GroupID], loadKey(t.APIKeyID), &t),
			PublicRunCount:     counts[t.ID],
		}
		if g := groups[t.GroupID]; g != nil {
			view.Group = IQTestTargetGroupView{ID: g.ID, Name: g.Name, Platform: g.Platform, Status: g.Status, IsExclusive: g.IsExclusive}
		}
		if k := loadKey(t.APIKeyID); k != nil {
			groupID := int64(0)
			if k.GroupID != nil {
				groupID = *k.GroupID
			}
			view.APIKey = IQTestTargetAPIKeyView{
				ID:        k.ID,
				Name:      k.Name,
				Masked:    maskIQTestAPIKey(k.Key),
				UserID:    k.UserID,
				UserEmail: loadEmail(k.UserID),
				Status:    k.Status,
				GroupID:   groupID,
			}
		}
		if run := latest[t.ID]; run != nil {
			view.LatestRun = &IQTestLatestRunView{
				ID:         run.ID,
				Status:     run.Status,
				FinishedAt: run.FinishedAt,
				Model:      run.Model,
				DurationMs: run.DurationMs,
			}
		}
		out = append(out, view)
	}
	return out, nil
}

func (s *IQTestService) ListTargets(ctx context.Context) ([]IQTestTargetView, error) {
	targets, err := s.repo.ListTargets(ctx)
	if err != nil {
		return nil, err
	}
	return s.buildTargetViews(ctx, targets)
}

func isValidIQTestProtocol(protocol string) bool {
	return protocol == IQTestProtocolChatCompletions || protocol == IQTestProtocolResponses || protocol == IQTestProtocolAnthropic
}

func isValidIQTestEffort(effort string) bool {
	if effort == "" {
		return true
	}
	for _, level := range PelicanReasoningLevels {
		if effort == level {
			return true
		}
	}
	return false
}

func equalIQTestModelPool(a, b []IQTestModelPoolItem) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Model != b[i].Model || a[i].ReasoningEffort != b[i].ReasoningEffort {
			return false
		}
	}
	return true
}

func (s *IQTestService) validateTargetInput(ctx context.Context, in *IQTestTargetInput, existing *IQTestTarget, actor int64) (*IQTestTarget, error) {
	displayName := strings.TrimSpace(in.DisplayName)
	if len([]rune(displayName)) > 100 {
		return nil, iqTestInvalid("display_name must be at most 100 characters")
	}
	groupID := in.GroupID
	if existing != nil {
		groupID = existing.GroupID
	}
	if groupID <= 0 {
		return nil, iqTestInvalid("group_id is required")
	}
	if s.admin != nil {
		if _, err := s.admin.GetGroup(ctx, groupID); err != nil {
			return nil, ErrIQTestGroupUnavailable
		}
	}
	if existing == nil {
		if _, err := s.repo.GetTargetByGroupID(ctx, groupID); err == nil {
			return nil, ErrIQTestTargetExists
		} else if !errors.Is(err, ErrIQTestNotFound) {
			return nil, err
		}
	}
	if in.APIKeyID <= 0 {
		return nil, iqTestInvalid("api_key_id is required")
	}
	if s.apiKeys == nil {
		return nil, ErrIQTestKeyUnavailable
	}
	key, err := s.apiKeys.GetByID(ctx, in.APIKeyID)
	if err != nil || key == nil || key.Status != StatusActive {
		return nil, ErrIQTestKeyUnavailable
	}
	if key.UserID != actor {
		return nil, ErrIQTestKeyForbidden
	}
	if key.GroupID == nil || *key.GroupID != groupID {
		return nil, ErrIQTestKeyGroupMismatch
	}
	if !isValidIQTestProtocol(in.Protocol) {
		return nil, iqTestInvalid("protocol is not supported")
	}
	if len(in.ModelPool) < 1 || len(in.ModelPool) > IQTestMaxModelPoolItems {
		return nil, iqTestInvalid("model_pool must contain 1 to 8 items")
	}
	pool := make([]IQTestModelPoolItem, 0, len(in.ModelPool))
	seenModels := map[string]bool{}
	for _, item := range in.ModelPool {
		model := strings.TrimSpace(item.Model)
		if n := len([]rune(model)); n < 1 || n > 200 {
			return nil, iqTestInvalid("each model must be 1 to 200 characters")
		}
		if !isValidIQTestEffort(item.ReasoningEffort) {
			return nil, iqTestInvalid("invalid reasoning_effort")
		}
		if seenModels[model] {
			return nil, iqTestInvalid("model_pool must not contain duplicate models")
		}
		seenModels[model] = true
		pool = append(pool, IQTestModelPoolItem{Model: model, ReasoningEffort: item.ReasoningEffort})
	}
	if in.Rotation != IQTestRotationRoundRobin && in.Rotation != IQTestRotationRandom {
		return nil, iqTestInvalid("rotation must be 'round_robin' or 'random'")
	}
	if in.IntervalMinutes < 10 || in.IntervalMinutes > 10080 {
		return nil, iqTestInvalid("interval_minutes must be between 10 and 10080")
	}
	if in.JitterSeconds < 0 || in.JitterSeconds > 3600 {
		return nil, iqTestInvalid("jitter_seconds must be between 0 and 3600")
	}
	if (in.ActiveStartHour == nil) != (in.ActiveEndHour == nil) {
		return nil, iqTestInvalid("active hours require both start and end")
	}
	if in.ActiveStartHour != nil {
		start, end := *in.ActiveStartHour, *in.ActiveEndHour
		if start < 0 || start > 23 || end < 1 || end > 24 || start == end {
			return nil, iqTestInvalid("active hours are out of range")
		}
	}
	if in.TrafficGateMinutes < 0 || in.TrafficGateMinutes > 1440 {
		return nil, iqTestInvalid("traffic_gate_minutes must be between 0 and 1440")
	}
	target := &IQTestTarget{
		GroupID:            groupID,
		DisplayName:        displayName,
		SortOrder:          in.SortOrder,
		Enabled:            in.Enabled,
		IsPublic:           in.IsPublic,
		APIKeyID:           in.APIKeyID,
		Protocol:           in.Protocol,
		ModelPool:          pool,
		Rotation:           in.Rotation,
		IntervalMinutes:    in.IntervalMinutes,
		JitterSeconds:      in.JitterSeconds,
		ActiveStartHour:    in.ActiveStartHour,
		ActiveEndHour:      in.ActiveEndHour,
		TrafficGateMinutes: in.TrafficGateMinutes,
	}
	if existing != nil {
		target.ID = existing.ID
		target.Version = in.Version
		target.RotationCursor = existing.RotationCursor
		if !equalIQTestModelPool(existing.ModelPool, pool) {
			target.RotationCursor = 0
		}
	}
	return target, nil
}

func (s *IQTestService) CreateTarget(ctx context.Context, in IQTestTargetInput, actor int64) (*IQTestTargetView, error) {
	target, err := s.validateTargetInput(ctx, &in, nil, actor)
	if err != nil {
		return nil, err
	}
	next := time.Now().Add(60 * time.Second)
	target.NextRunAt = &next
	target.CreatedBy = actor
	target.UpdatedBy = actor
	created, err := s.repo.CreateTarget(ctx, target)
	if err != nil {
		return nil, err
	}
	s.publicCache.invalidate()
	views, err := s.buildTargetViews(ctx, []IQTestTarget{*created})
	if err != nil {
		return nil, err
	}
	if len(views) == 0 {
		return nil, ErrIQTestNotFound
	}
	return &views[0], nil
}

func (s *IQTestService) UpdateTarget(ctx context.Context, id int64, in IQTestTargetInput, actor int64) (*IQTestTargetView, error) {
	existing, err := s.repo.GetTarget(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.Version <= 0 {
		return nil, ErrIQTestVersionConflict
	}
	target, err := s.validateTargetInput(ctx, &in, existing, actor)
	if err != nil {
		return nil, err
	}
	nextRunAt := existing.NextRunAt
	if in.IntervalMinutes != existing.IntervalMinutes || (in.Enabled && !existing.Enabled) {
		now := time.Now()
		candidate := now.Add(60 * time.Second)
		if existing.NextRunAt != nil {
			candidate = *existing.NextRunAt
		}
		limit := now.Add(time.Duration(in.IntervalMinutes) * time.Minute)
		if limit.Before(candidate) {
			candidate = limit
		}
		nextRunAt = &candidate
	}
	target.Version = in.Version
	target.NextRunAt = nextRunAt
	target.CreatedBy = existing.CreatedBy
	target.CreatedAt = existing.CreatedAt
	target.UpdatedBy = actor
	updated, err := s.repo.UpdateTarget(ctx, target)
	if err != nil {
		return nil, err
	}
	s.publicCache.invalidate()
	views, err := s.buildTargetViews(ctx, []IQTestTarget{*updated})
	if err != nil {
		return nil, err
	}
	if len(views) == 0 {
		return nil, ErrIQTestNotFound
	}
	return &views[0], nil
}

func (s *IQTestService) SetTargetEnabled(ctx context.Context, id int64, enabled bool, actor int64) (*IQTestTargetView, error) {
	updated, err := s.repo.SetTargetEnabled(ctx, id, enabled, actor)
	if err != nil {
		return nil, err
	}
	s.publicCache.invalidate()
	views, err := s.buildTargetViews(ctx, []IQTestTarget{*updated})
	if err != nil {
		return nil, err
	}
	if len(views) == 0 {
		return nil, ErrIQTestNotFound
	}
	return &views[0], nil
}

func (s *IQTestService) DeleteTarget(ctx context.Context, id int64) error {
	if err := s.repo.DeleteTarget(ctx, id); err != nil {
		return err
	}
	s.publicCache.invalidate()
	return nil
}

func healthError(health string) error {
	switch health {
	case IQTestHealthGroupMissing, IQTestHealthGroupInactive:
		return ErrIQTestGroupUnavailable
	case IQTestHealthKeyMissing, IQTestHealthKeyInactive:
		return ErrIQTestKeyUnavailable
	case IQTestHealthKeyGroupMismatch:
		return ErrIQTestKeyGroupMismatch
	default:
		return iqTestInvalid("target is unavailable")
	}
}

func (s *IQTestService) promptForConfig(cfg *IQTestConfig) (string, error) {
	var raw string
	if cfg.PromptMode == IQTestPromptModeVariants && len(cfg.PromptVariants) > 0 {
		raw = cfg.PromptVariants[rand.IntN(len(cfg.PromptVariants))]
	} else {
		if strings.TrimSpace(cfg.Prompt) == "" {
			return "", iqTestInvalid("prompt is empty")
		}
		raw = cfg.Prompt
	}
	return renderIQTestPrompt(raw, time.Now(), s.location), nil
}

func (s *IQTestService) TriggerTarget(ctx context.Context, id int64, actor int64) (int64, error) {
	target, err := s.repo.GetTarget(ctx, id)
	if err != nil {
		return 0, err
	}
	if health := s.checkTargetHealth(ctx, target); health != IQTestHealthOK {
		return 0, healthError(health)
	}
	model, effort, ok := pickIQTestModel(target)
	if !ok {
		return 0, iqTestInvalid("target model pool is empty")
	}
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		return 0, err
	}
	prompt, err := s.promptForConfig(cfg)
	if err != nil {
		return 0, err
	}
	triggerKey := fmt.Sprintf("manual:%d:%s", id, uuid.NewString())
	runID, err := s.repo.EnqueueManual(ctx, id, model, effort, prompt, cfg.PromptVersion, triggerKey, actor)
	if err != nil {
		return 0, err
	}
	s.signal()
	return runID, nil
}

func (s *IQTestService) TriggerAll(ctx context.Context, actor int64) (*IQTestTriggerAllResult, error) {
	targets, err := s.repo.ListTargets(ctx)
	if err != nil {
		return nil, err
	}
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	out := &IQTestTriggerAllResult{}
	for i := range targets {
		target := targets[i]
		if !target.Enabled {
			out.Skipped++
			continue
		}
		if health := s.checkTargetHealth(ctx, &target); health != IQTestHealthOK {
			out.Skipped++
			continue
		}
		model, effort, ok := pickIQTestModel(&target)
		if !ok {
			out.Skipped++
			continue
		}
		prompt, err := s.promptForConfig(cfg)
		if err != nil {
			out.Skipped++
			continue
		}
		triggerKey := fmt.Sprintf("manual:%d:%s", target.ID, uuid.NewString())
		if _, err := s.repo.EnqueueManual(ctx, target.ID, model, effort, prompt, cfg.PromptVersion, triggerKey, actor); err != nil {
			out.Skipped++
			continue
		}
		out.Queued++
	}
	if out.Queued > 0 {
		s.signal()
	}
	return out, nil
}

func (s *IQTestService) Models(ctx context.Context, apiKeyID, actor int64) (*IQTestModelsView, error) {
	if s.apiKeys == nil {
		return nil, ErrIQTestKeyUnavailable
	}
	key, err := s.apiKeys.GetByID(ctx, apiKeyID)
	if err != nil || key == nil || key.Status != StatusActive || strings.TrimSpace(key.Key) == "" {
		return nil, ErrIQTestKeyUnavailable
	}
	if key.UserID != actor {
		return nil, ErrIQTestKeyForbidden
	}
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	base, _, err := s.resolveBaseURL(ctx, cfg)
	if err != nil {
		return nil, apperrors.BadRequest("BASE_URL_UNAVAILABLE", err.Error())
	}
	modelCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	models, err := s.pelican.ListModels(modelCtx, base, key.Key)
	if err != nil {
		return nil, apperrors.BadRequest("IQ_TEST_INVALID", truncatePelicanMessage(redactPelicanSecrets(err.Error())))
	}
	if models == nil {
		models = []PelicanModel{}
	}
	return &IQTestModelsView{Models: models}, nil
}

func (s *IQTestService) ListRuns(ctx context.Context, filter IQTestRunFilter) ([]IQTestRunView, int64, error) {
	if filter.Status != "" && filter.Status != IQTestStatusQueued && filter.Status != IQTestStatusRunning &&
		filter.Status != IQTestStatusSucceeded && filter.Status != IQTestStatusFailed && filter.Status != IQTestStatusCancelled {
		return nil, 0, iqTestInvalid("invalid status filter")
	}
	if filter.TriggerType != "" && filter.TriggerType != IQTestTriggerScheduled && filter.TriggerType != IQTestTriggerManual {
		return nil, 0, iqTestInvalid("invalid trigger_type filter")
	}
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 20
	}
	if filter.PageSize > 100 {
		filter.PageSize = 100
	}
	runs, total, err := s.repo.ListRuns(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	groups, err := s.groupMap(ctx)
	if err != nil {
		return nil, 0, err
	}
	targets, err := s.repo.ListTargets(ctx)
	if err != nil {
		return nil, 0, err
	}
	targetMap := map[int64]IQTestTarget{}
	for _, t := range targets {
		targetMap[t.ID] = t
	}
	accountIDs := make([]int64, 0)
	accountSeen := map[int64]bool{}
	for _, r := range runs {
		if r.AccountID != nil && *r.AccountID > 0 && !accountSeen[*r.AccountID] {
			accountSeen[*r.AccountID] = true
			accountIDs = append(accountIDs, *r.AccountID)
		}
	}
	accountNames := map[int64]string{}
	if len(accountIDs) > 0 && s.admin != nil {
		if accounts, err := s.admin.GetAccountsByIDs(ctx, accountIDs); err == nil {
			for _, account := range accounts {
				if account != nil {
					accountNames[account.ID] = account.Name
				}
			}
		}
	}
	out := make([]IQTestRunView, 0, len(runs))
	for _, r := range runs {
		groupName := ""
		if g := groups[r.GroupID]; g != nil {
			groupName = g.Name
		}
		pinned := false
		if target, ok := targetMap[r.TargetID]; ok && target.PinnedRunID != nil && *target.PinnedRunID == r.ID {
			pinned = true
		}
		accountName := ""
		if r.AccountID != nil {
			accountName = accountNames[*r.AccountID]
		}
		out = append(out, IQTestRunView{
			ID:               r.ID,
			TargetID:         r.TargetID,
			GroupName:        groupName,
			AccountID:        r.AccountID,
			AccountName:      accountName,
			AccountDegraded:  r.AccountDegraded,
			TriggerType:      r.TriggerType,
			TriggeredBy:      r.TriggeredBy,
			Status:           r.Status,
			Protocol:         r.Protocol,
			Model:            r.Model,
			ReasoningEffort:  r.ReasoningEffort,
			ActualPrompt:     r.ActualPrompt,
			PromptVersion:    r.PromptVersion,
			QueuedAt:         r.QueuedAt,
			StartedAt:        r.StartedAt,
			FinishedAt:       r.FinishedAt,
			FirstTextMs:      r.FirstTextMs,
			FirstReasoningMs: r.FirstReasoningMs,
			TTFTMs:           r.TTFTMs,
			DurationMs:       r.DurationMs,
			InputTokens:      r.InputTokens,
			OutputTokens:     r.OutputTokens,
			ReasoningTokens:  r.ReasoningTokens,
			TPS:              r.TPS,
			HTMLBytes:        r.HTMLBytes,
			ErrorCode:        r.ErrorCode,
			ErrorMessage:     r.ErrorMessage,
			Hidden:           r.Hidden,
			Pinned:           pinned,
		})
	}
	return out, total, nil
}

func (s *IQTestService) RunContent(ctx context.Context, id int64) (string, error) {
	return s.repo.GetRunContent(ctx, id)
}

func (s *IQTestService) SetRunHidden(ctx context.Context, id int64, hidden bool) error {
	if err := s.repo.SetRunHidden(ctx, id, hidden); err != nil {
		return err
	}
	s.publicCache.invalidate()
	return nil
}

const iqTestDefaultDegradeIncrement = 20

func (s *IQTestService) DegradeRunAccount(ctx context.Context, runID int64, increment int) error {
	run, err := s.repo.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if run.AccountID == nil || *run.AccountID <= 0 {
		return ErrIQTestNoAccount
	}
	if s.admin == nil {
		return iqTestInvalid("admin service unavailable")
	}
	if increment == 0 {
		increment = iqTestDefaultDegradeIncrement
	}
	if increment < 1 || increment > 10000 {
		return iqTestInvalid("increment must be between 1 and 10000")
	}
	account, err := s.admin.GetAccount(ctx, *run.AccountID)
	if err != nil {
		return err
	}
	priority := account.Priority + increment
	if _, err := s.admin.UpdateAccount(ctx, *run.AccountID, &UpdateAccountInput{Priority: &priority}); err != nil {
		return err
	}
	if err := s.repo.SetRunAccountDegraded(ctx, run.ID, true); err != nil {
		return err
	}
	s.publicCache.invalidate()
	return nil
}

func (s *IQTestService) RestoreRunAccount(ctx context.Context, runID int64, priority int) error {
	run, err := s.repo.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if run.AccountID == nil || *run.AccountID <= 0 {
		return ErrIQTestNoAccount
	}
	if s.admin == nil {
		return iqTestInvalid("admin service unavailable")
	}
	if priority < 0 || priority > 100000 {
		return iqTestInvalid("priority must be between 0 and 100000")
	}
	if _, err := s.admin.UpdateAccount(ctx, *run.AccountID, &UpdateAccountInput{Priority: &priority}); err != nil {
		return err
	}
	if err := s.repo.SetRunAccountDegraded(ctx, run.ID, false); err != nil {
		return err
	}
	s.publicCache.invalidate()
	return nil
}

func (s *IQTestService) PinRun(ctx context.Context, targetID int64, runID *int64) error {
	if err := s.repo.PinRun(ctx, targetID, runID); err != nil {
		return err
	}
	s.publicCache.invalidate()
	return nil
}

func (s *IQTestService) DeleteRun(ctx context.Context, id int64) error {
	if err := s.repo.DeleteRun(ctx, id); err != nil {
		return err
	}
	s.publicCache.invalidate()
	return nil
}

type iqTestPublicTarget struct {
	target IQTestTarget
	group  Group
}

func (s *IQTestService) publicTargets(ctx context.Context) ([]iqTestPublicTarget, error) {
	targets, err := s.repo.ListTargets(ctx)
	if err != nil {
		return nil, err
	}
	groups := []Group{}
	if s.groups != nil {
		groups, err = s.groups.ListActive(ctx)
		if err != nil {
			return nil, err
		}
	}
	groupMap := map[int64]Group{}
	for _, g := range groups {
		if g.Status == StatusActive {
			groupMap[g.ID] = g
		}
	}
	out := []iqTestPublicTarget{}
	for _, t := range targets {
		if !t.IsPublic {
			continue
		}
		g, ok := groupMap[t.GroupID]
		if !ok {
			continue
		}
		out = append(out, iqTestPublicTarget{target: t, group: g})
	}
	return out, nil
}

func (s *IQTestService) Overview(ctx context.Context) (*IQTestOverview, error) {
	return s.publicCache.load(ctx, func(buildCtx context.Context) (*IQTestOverview, error) {
		cfg, err := s.repo.GetConfig(buildCtx)
		if err != nil {
			return nil, err
		}
		targets, err := s.publicTargets(buildCtx)
		if err != nil {
			return nil, err
		}
		overview := &IQTestOverview{
			Prompt:       cfg.Prompt,
			HistoryLimit: cfg.PublicHistoryLimit,
			Groups:       []IQTestOverviewGroup{},
		}
		if len(targets) == 0 {
			return overview, nil
		}
		ids := make([]int64, 0, len(targets))
		for _, t := range targets {
			ids = append(ids, t.target.ID)
		}
		stats, err := s.repo.PublicTargetStats(buildCtx, ids)
		if err != nil {
			return nil, err
		}
		runs, err := s.repo.CurrentPublicRuns(buildCtx, ids)
		if err != nil {
			return nil, err
		}
		runMap := map[int64]IQTestRun{}
		for _, r := range runs {
			runMap[r.TargetID] = r
		}
		for _, entry := range targets {
			st := stats[entry.target.ID]
			name := strings.TrimSpace(entry.target.DisplayName)
			if name == "" {
				name = entry.group.Name
			}
			historyCount := st.SucceededCount
			if historyCount > cfg.PublicHistoryLimit {
				historyCount = cfg.PublicHistoryLimit
			}
			if st.Active {
				overview.Testing = true
			}
			if st.LastFinishedAt != nil && (overview.LastCompletedAt == nil || st.LastFinishedAt.After(*overview.LastCompletedAt)) {
				last := *st.LastFinishedAt
				overview.LastCompletedAt = &last
			}
			var current *IQTestRunSummary
			if r, ok := runMap[entry.target.ID]; ok {
				pinned := entry.target.PinnedRunID != nil && *entry.target.PinnedRunID == r.ID
				current = &IQTestRunSummary{
					ID:              r.ID,
					FinishedAt:      r.FinishedAt,
					Model:           r.Model,
					ReasoningEffort: r.ReasoningEffort,
					FirstTextMs:     r.FirstTextMs,
					DurationMs:      r.DurationMs,
					ActualPrompt:    r.ActualPrompt,
					Pinned:          pinned,
					AccountDegraded: r.AccountDegraded,
				}
			}
			overview.Groups = append(overview.Groups, IQTestOverviewGroup{
				TargetID:     entry.target.ID,
				Name:         name,
				Platform:     entry.group.Platform,
				HistoryCount: historyCount,
				Current:      current,
			})
		}
		return overview, nil
	})
}

func (s *IQTestService) TargetRuns(ctx context.Context, targetID int64) (*IQTestTargetRuns, error) {
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	target, err := s.repo.GetTarget(ctx, targetID)
	if err != nil || !target.IsPublic {
		return nil, ErrIQTestNotFound
	}
	publicTargets, err := s.publicTargets(ctx)
	if err != nil {
		return nil, err
	}
	visible := false
	for _, entry := range publicTargets {
		if entry.target.ID == targetID {
			visible = true
			break
		}
	}
	if !visible {
		return nil, ErrIQTestNotFound
	}
	runs, err := s.repo.ListSucceededRunsForTarget(ctx, targetID, cfg.PublicHistoryLimit)
	if err != nil {
		return nil, err
	}
	currentRuns, err := s.repo.CurrentPublicRuns(ctx, []int64{targetID})
	if err != nil {
		return nil, err
	}
	out := &IQTestTargetRuns{Items: make([]IQTestRunSummary, 0, len(runs))}
	if len(currentRuns) > 0 {
		id := currentRuns[0].ID
		out.CurrentID = &id
	}
	for _, r := range runs {
		pinned := target.PinnedRunID != nil && *target.PinnedRunID == r.ID
		out.Items = append(out.Items, IQTestRunSummary{
			ID:              r.ID,
			FinishedAt:      r.FinishedAt,
			Model:           r.Model,
			ReasoningEffort: r.ReasoningEffort,
			FirstTextMs:     r.FirstTextMs,
			DurationMs:      r.DurationMs,
			ActualPrompt:    r.ActualPrompt,
			Pinned:          pinned,
			AccountDegraded: r.AccountDegraded,
		})
	}
	return out, nil
}

func (s *IQTestService) UserRunContent(ctx context.Context, runID int64) (string, error) {
	run, err := s.repo.GetRun(ctx, runID)
	if err != nil || run.Status != IQTestStatusSucceeded || run.Hidden {
		return "", ErrIQTestNotFound
	}
	target, err := s.repo.GetTarget(ctx, run.TargetID)
	if err != nil || !target.IsPublic {
		return "", ErrIQTestNotFound
	}
	publicTargets, err := s.publicTargets(ctx)
	if err != nil {
		return "", err
	}
	visible := false
	for _, entry := range publicTargets {
		if entry.target.ID == target.ID {
			visible = true
			break
		}
	}
	if !visible {
		return "", ErrIQTestNotFound
	}
	return s.repo.GetRunContent(ctx, run.ID)
}
