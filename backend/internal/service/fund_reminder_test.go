package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type reminderAdminStub struct {
	AdminService
	accounts []Account
}

func (a *reminderAdminStub) ListAccounts(_ context.Context, _, _ int, _, _, _, _ string, _ int64, _, _, _ string) ([]Account, int64, error) {
	return a.accounts, int64(len(a.accounts)), nil
}

func reminderFixture(t *testing.T) (*FundReminderService, *fundSettingsStub, FundReminderConfig) {
	t.Helper()
	ctx := context.Background()
	repo := &fundSettingsStub{values: map[string]string{}}
	admin := &reminderAdminStub{accounts: []Account{
		{ID: 1, Name: "old", Credentials: map[string]any{"base_url": "https://one.example/v1", "api_key": "other-key"}},
		{ID: 2, Name: "<main>", Credentials: map[string]any{"base_url": "https://one.example", "api_key": "main-key"}},
		{ID: 3, Name: "second", Credentials: map[string]any{"base_url": "https://two.example", "api_key": "second-key"}},
	}}
	require.NoError(t, SaveOperationsFund(ctx, repo, &admin.accounts[1], "https://one.example", nil))
	c := DefaultFundReminder()
	c.Enabled = true
	c.Interval = 1
	c.Cooldown = 3
	c.Recipients = []string{"a@example.org", "b@example.org", "A@example.org"}
	svc := &FundReminderService{settings: repo, admin: admin}
	return svc, repo, c
}

func TestFundReminderScheduledScopeAndRealTest(t *testing.T) {
	ctx := context.Background()
	svc, repo, c := reminderFixture(t)
	accounts := svc.admin.(*reminderAdminStub).accounts
	svc.probe = operationsTestService(&operationsHTTPStub{request: func(req *http.Request, _ string) (*http.Response, error) {
		if req.Header.Get("Authorization") == "Bearer second-key" {
			return &http.Response{StatusCode: 401, Body: http.NoBody}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"balance":100}`))}, nil
	}})
	var to, subjects, html []string
	svc.send = func(_ context.Context, address, subject, body string) error {
		to = append(to, address)
		subjects = append(subjects, subject)
		html = append(html, body)
		return nil
	}
	cfg, err := svc.Config(ctx)
	require.NoError(t, err)
	require.False(t, cfg.Enabled)
	require.NoError(t, svc.Save(ctx, c))
	require.NoError(t, SaveOperationsFund(ctx, repo, &accounts[2], "https://two.example", nil))
	_, state, err := svc.read(ctx)
	require.NoError(t, err)
	require.NoError(t, svc.runDue(ctx, state.Next.Add(-time.Second)))
	require.Empty(t, to)
	require.NoError(t, svc.runDue(ctx, state.Next))
	require.NoError(t, svc.runDue(ctx, state.Next))
	require.Equal(t, []string{"a@example.org", "b@example.org"}, to)
	require.Contains(t, html[0], "&lt;main&gt;")
	require.Contains(t, html[0], "100.0000 USD")
	require.Contains(t, html[0], "HTTP 401")
	require.NotContains(t, html[0], "main-key")
	require.NoError(t, svc.runDue(ctx, state.Next.Add(time.Minute)))
	require.Len(t, to, 4)
	previousState, previousConfig := repo.values[fundReminderStateKey], repo.values[fundReminderConfigKey]
	c.Mode = "threshold"
	c.All = false
	c.Bases = []string{"https://one.example"}
	c.Subject = "自定义{{count}}"
	c.Body = "<script>test</script>"
	c.Recipients = nil
	require.NoError(t, svc.Test(ctx, c, "test@example.org"))
	require.Len(t, to, 5)
	require.Equal(t, "test@example.org", to[4])
	require.Contains(t, subjects[4], "自定义1")
	require.Contains(t, html[4], "100.0000 USD")
	require.NotContains(t, html[4], "second")
	require.NotContains(t, html[4], "<script>")
	require.Equal(t, previousState, repo.values[fundReminderStateKey])
	require.Equal(t, previousConfig, repo.values[fundReminderConfigKey])
	c.Recipients = []string{"a@example.org"}
	require.NoError(t, svc.Save(ctx, c))
	require.NoError(t, SaveOperationsFund(ctx, repo, &accounts[0], "https://one.example", nil))
	require.NoError(t, svc.Test(ctx, c, "test@example.org"))
	require.Contains(t, html[5], "old")
	c.Enabled = false
	require.NoError(t, svc.Save(ctx, c))
	require.NoError(t, svc.runDue(ctx, time.Now().Add(time.Hour)))
	require.Len(t, to, 6)
}

func TestFundReminderThresholdCooldownRecoveryAndDelivery(t *testing.T) {
	ctx := context.Background()
	svc, _, c := reminderFixture(t)
	c.Mode = "threshold"
	amount := `{"balance":50}`
	svc.probe = operationsTestService(&operationsHTTPStub{request: func(_ *http.Request, _ string) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(amount))}, nil
	}})
	var recipients []string
	svc.send = func(_ context.Context, to, _, _ string) error {
		recipients = append(recipients, to)
		if len(recipients) == 2 {
			return errors.New("SMTP failed")
		}
		return nil
	}
	require.NoError(t, svc.Save(ctx, c))
	_, state, err := svc.read(ctx)
	require.NoError(t, err)
	run := func(i int) error { return svc.runDue(ctx, state.Next.Add(time.Duration(i)*time.Minute)) }
	require.NoError(t, run(0))
	require.Empty(t, recipients)
	amount = `{"remaining":0}`
	require.Error(t, run(1))
	require.NoError(t, run(2))
	require.Equal(t, []string{"a@example.org", "b@example.org", "b@example.org"}, recipients)
	require.NoError(t, run(3))
	require.Len(t, recipients, 3)
	require.NoError(t, run(4))
	require.Len(t, recipients, 4)
	amount = `{"balance":100}`
	require.NoError(t, run(5))
	amount = `{"balance":-1}`
	require.NoError(t, run(6))
	require.Len(t, recipients, 6)
	amount = `{"balance":50}`
	require.NoError(t, run(7))
	amount = "{}"
	require.NoError(t, run(8))
	require.Len(t, recipients, 8)
}

func TestFundReminderValidationAndPreview(t *testing.T) {
	svc, _, c := reminderFixture(t)
	ctx := context.Background()
	msg, err := PreviewFundReminder(c)
	require.NoError(t, err)
	require.Contains(t, msg.HTML, "api.example.com")
	for _, change := range []func(*FundReminderConfig){
		func(c *FundReminderConfig) { c.Mode = "unknown" },
		func(c *FundReminderConfig) { c.Channel = "sms" },
		func(c *FundReminderConfig) { c.Subject = "title\nBcc: foo@example.org" },
		func(c *FundReminderConfig) { c.Body = "{{bad}}" },
		func(c *FundReminderConfig) { c.Interval = 0 },
		func(c *FundReminderConfig) { c.Cooldown = -1 },
		func(c *FundReminderConfig) { c.Threshold = -1 },
		func(c *FundReminderConfig) { c.Recipients = []string{"invalid"} },
		func(c *FundReminderConfig) { c.All = false; c.Bases = []string{"https://unselected.example"} },
	} {
		invalid := c
		change(&invalid)
		require.Error(t, svc.Save(ctx, invalid))
	}
}
