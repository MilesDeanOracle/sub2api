package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	fundReminderConfigKey = "operations_fund_reminder"
	fundReminderStateKey  = "operations_fund_reminder_state"
	maxFundMinutes        = 365 * 24 * 60
)

type FundReminderConfig struct {
	Enabled    bool     `json:"enabled"`
	Interval   int      `json:"interval_minutes"`
	All        bool     `json:"all_groups"`
	Bases      []string `json:"base_urls"`
	Mode       string   `json:"mode"`
	Threshold  float64  `json:"threshold"`
	Cooldown   int      `json:"cooldown_minutes"`
	Channel    string   `json:"channel"`
	Recipients []string `json:"recipients"`
	Subject    string   `json:"subject"`
	Body       string   `json:"body"`
}

func DefaultFundReminder() FundReminderConfig {
	return FundReminderConfig{
		Interval: 30, All: true, Bases: []string{}, Mode: "fixed", Threshold: 50, Cooldown: 360,
		Channel: "email", Recipients: []string{}, Subject: "上游余额{{mode}} · {{count}} 个上游",
		Body: "检测时间：{{time}}\n{{summary}}\n\n{{results}}",
	}
}

type savedFundReminder struct {
	Config  FundReminderConfig `json:"config"`
	SavedAt time.Time          `json:"saved_at"`
}

type fundReminderState struct {
	SavedAt time.Time `json:"saved_at"`
	Next    time.Time `json:"next"`
	// Recipient -> representative ID -> last successful alert.
	Alerts map[string]map[int64]time.Time `json:"alerts,omitempty"`
}

type FundReminderService struct {
	settings SettingRepository
	admin    AdminService
	probe    *AccountTestService
	send     func(context.Context, string, string, string) error
	db       *sql.DB
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

func NewFundReminderService(settings SettingRepository, admin AdminService, probe *AccountTestService, email *EmailService, db *sql.DB) *FundReminderService {
	return &FundReminderService{settings: settings, admin: admin, probe: probe, send: email.SendEmail, db: db}
}

func (s *FundReminderService) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			if err := s.check(ctx, time.Now()); err != nil && ctx.Err() == nil {
				log.Printf("[FundReminder] %v", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (s *FundReminderService) Stop() {
	if s.cancel != nil {
		s.cancel()
		s.wg.Wait()
	}
}

func fundBadRequest(message string) error {
	return infraerrors.BadRequest("INVALID_FUND_REMINDER", message)
}

func fundEmail(value string) (string, error) {
	value = strings.TrimSpace(value)
	addr, err := mail.ParseAddress(value)
	if err != nil || addr.Address != value || len(value) > 254 {
		return "", fundBadRequest("请填写有效的邮箱地址")
	}
	return value, nil
}

func (c *FundReminderConfig) validate() error {
	if c.Mode != "fixed" && c.Mode != "threshold" || c.Channel != "email" {
		return fundBadRequest("请选择有效的检测模式和发送渠道")
	}
	if c.Interval < 1 || c.Interval > maxFundMinutes || c.Cooldown < 1 || c.Cooldown > maxFundMinutes {
		return fundBadRequest("检测周期和重复提醒间隔应在 1 分钟到 365 天之间")
	}
	if c.Threshold < 0 || math.IsNaN(c.Threshold) || math.IsInf(c.Threshold, 0) {
		return fundBadRequest("告警阈值不能为负数")
	}
	if c.All || c.Bases == nil {
		c.Bases = []string{}
	}
	if c.Enabled && !c.All && len(c.Bases) == 0 {
		return fundBadRequest("请至少选择一个代表分组")
	}
	for _, base := range c.Bases {
		if base == "" || operationsBaseURL(base) != base {
			return fundBadRequest("无效的代表分组地址")
		}
	}
	c.Subject = strings.TrimSpace(c.Subject)
	c.Body = strings.TrimSpace(c.Body)
	if c.Subject == "" || strings.ContainsAny(c.Subject, "\r\n") || utf8.RuneCountInString(c.Subject) > 200 ||
		c.Body == "" || utf8.RuneCountInString(c.Body) > 10000 {
		return fundBadRequest("请填写邮件标题（最多 200 字）和正文（最多 10000 字）")
	}
	if err := validateFundTemplate(*c); err != nil {
		return err
	}
	recipients := make([]string, 0, len(c.Recipients))
	seen := map[string]bool{}
	for _, raw := range c.Recipients {
		address, err := fundEmail(raw)
		if err != nil {
			return err
		}
		key := strings.ToLower(address)
		if !seen[key] {
			recipients = append(recipients, address)
			seen[key] = true
		}
	}
	if c.Enabled && len(recipients) == 0 {
		return fundBadRequest("请至少填写一个收件邮箱")
	}
	c.Recipients = recipients
	return nil
}

func (s *FundReminderService) read(ctx context.Context) (savedFundReminder, fundReminderState, error) {
	var saved savedFundReminder
	var state fundReminderState
	values, err := s.settings.GetMultiple(ctx, []string{fundReminderConfigKey, fundReminderStateKey})
	if err != nil {
		return saved, state, err
	}
	raw := values[fundReminderConfigKey]
	if raw == "" {
		saved.Config = DefaultFundReminder()
		return saved, state, nil
	}
	if err = json.Unmarshal([]byte(raw), &saved); err != nil {
		return saved, state, err
	}
	if raw = values[fundReminderStateKey]; raw != "" {
		if err = json.Unmarshal([]byte(raw), &state); err != nil {
			return saved, state, err
		}
	}
	if !saved.SavedAt.Equal(state.SavedAt) {
		state = fundReminderState{SavedAt: saved.SavedAt, Next: saved.SavedAt.Add(time.Duration(saved.Config.Interval) * time.Minute)}
	}
	return saved, state, nil
}

func (s *FundReminderService) Config(ctx context.Context) (FundReminderConfig, error) {
	saved, _, err := s.read(ctx)
	return saved.Config, err
}

func (s *FundReminderService) Save(ctx context.Context, c FundReminderConfig) error {
	if err := c.validate(); err != nil {
		return err
	}
	if c.Enabled && !c.All {
		groups, err := s.selectedGroups(ctx, c)
		if err != nil {
			return err
		}
		if len(groups) != len(c.Bases) {
			return fundBadRequest("所选分组的代表已失效，请刷新并重新选择")
		}
	}
	data, err := json.Marshal(savedFundReminder{Config: c, SavedAt: time.Now()})
	if err != nil {
		return err
	}
	return s.settings.Set(ctx, fundReminderConfigKey, string(data))
}

func (s *FundReminderService) selectedGroups(ctx context.Context, c FundReminderConfig) ([]OperationsFundGroup, error) {
	groups, err := ListOperationsFundGroups(ctx, s.admin, s.settings)
	if err != nil {
		return nil, err
	}
	selected := make(map[string]bool, len(c.Bases))
	for _, base := range c.Bases {
		selected[base] = true
	}
	result := make([]OperationsFundGroup, 0)
	for _, g := range groups {
		if g.RepresentativeID > 0 && (c.All || selected[g.BaseURL]) {
			result = append(result, g)
		}
	}
	return result, nil
}

func (s *FundReminderService) balances(ctx context.Context, c FundReminderConfig) ([]OperationsBalance, error) {
	groups, err := s.selectedGroups(ctx, c)
	if err != nil {
		return nil, err
	}
	return s.probe.GetOperationsBalances(ctx, groups), ctx.Err()
}

// A test uses the unsaved form, never the scheduled recipients or the cooldown state.
func (s *FundReminderService) Test(ctx context.Context, c FundReminderConfig, recipient string) error {
	to, err := fundEmail(recipient)
	if err != nil {
		return err
	}
	c.Enabled = true
	c.Recipients = []string{to}
	if err := c.validate(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	rows, err := s.balances(ctx, c)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return fundBadRequest("暂无可检测的代表账号，请先设置代表")
	}
	message := renderFundEmail(c, rows, time.Now(), true)
	if err := s.send(ctx, to, message.Subject, message.HTML); err != nil {
		if errors.Is(err, ErrEmailNotConfigured) {
			return fundBadRequest("请先在系统设置中配置 SMTP")
		}
		return fundBadRequest("测试邮件发送失败，请检查系统 SMTP 配置和测试邮箱")
	}
	return nil
}

func (s *FundReminderService) check(ctx context.Context, now time.Time) error {
	saved, state, err := s.read(ctx)
	if err != nil || !saved.Config.Enabled || now.Before(state.Next) {
		return err
	}
	// Acquire only for due runs. Re-read under the session lock in case another instance just finished.
	release, ok, err := tryAcquireDBAdvisoryLockWithError(ctx, s.db, hashAdvisoryLockID(fundReminderConfigKey))
	if err != nil || !ok {
		return err
	}
	defer release()
	return s.runDue(ctx, now)
}

func (s *FundReminderService) runDue(ctx context.Context, now time.Time) error {
	saved, state, err := s.read(ctx)
	c := saved.Config
	if err != nil || !c.Enabled || now.Before(state.Next) {
		return err
	}
	if err := c.validate(); err != nil {
		return err
	}
	rows, err := s.balances(ctx, c)
	if err != nil {
		return err
	}
	// A disabled or edited rule must not send stale results after a slow probe.
	current, _, err := s.read(ctx)
	if err != nil || !current.SavedAt.Equal(saved.SavedAt) {
		return err
	}
	// Keep the cadence anchored to the saved schedule despite polling jitter.
	// After downtime, send one current report instead of replaying missed checks.
	period := time.Duration(c.Interval) * time.Minute
	next := fundReminderState{
		SavedAt: saved.SavedAt,
		Next:    state.Next.Add((now.Sub(state.Next)/period + 1) * period),
		Alerts:  map[string]map[int64]time.Time{},
	}
	failures := 0
	for _, to := range c.Recipients {
		if err := ctx.Err(); err != nil {
			return err
		}
		pending := rows
		if c.Mode == "threshold" {
			pending = nil
			next.Alerts[to] = map[int64]time.Time{}
			for _, row := range rows {
				if !fundAlert(row, c.Threshold) {
					continue
				}
				last := state.Alerts[to][row.AccountID]
				if !last.IsZero() && now.Before(last.Add(time.Duration(c.Cooldown)*time.Minute)) {
					next.Alerts[to][row.AccountID] = last
					continue
				}
				pending = append(pending, row)
			}
		}
		if len(pending) == 0 {
			continue
		}
		msg := renderFundEmail(c, pending, now, false)
		if err := s.send(ctx, to, msg.Subject, msg.HTML); err != nil {
			failures++
			continue
		}
		if c.Mode == "threshold" {
			for _, row := range pending {
				next.Alerts[to][row.AccountID] = now
			}
		}
	}
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := s.settings.Set(ctx, fundReminderStateKey, string(data)); err != nil {
		return err
	}
	if failures > 0 {
		return fmt.Errorf("SMTP delivery failed for %d recipient(s)", failures)
	}
	return nil
}

func fundAlert(row OperationsBalance, threshold float64) bool {
	return row.Status != "ok" || row.Balance == nil || *row.Balance < threshold
}
