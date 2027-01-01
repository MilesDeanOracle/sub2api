package admin

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type operationsAdminStub struct {
	service.AdminService
	pages []int
}

func (s *operationsAdminStub) ListAccounts(_ context.Context, page, size int, platform, kind, status, search string, groupID int64, privacy, sortBy, order string) ([]service.Account, int64, error) {
	s.pages = append(s.pages, page)
	count := size
	if page == 2 {
		count = 1
	}
	items := make([]service.Account, count)
	for i := range items {
		items[i] = service.Account{ID: int64((page-1)*size + i + 1), Credentials: map[string]any{"base_url": "https://example.com/v1", "api_key": "secret"}}
	}
	return items, 201, nil
}

type operationsSettingsStub struct {
	service.SettingRepository
	values map[string]string
}

func (s *operationsSettingsStub) Set(_ context.Context, key, value string) error {
	s.values[key] = value
	return nil
}

func (s *operationsSettingsStub) GetMultiple(context.Context, []string) (map[string]string, error) {
	return s.values, nil
}

func (s *operationsAdminStub) GetAccount(_ context.Context, id int64) (*service.Account, error) {
	return &service.Account{ID: id, Credentials: map[string]any{"base_url": "https://example.com/v1", "api_key": "secret"}}, nil
}

func TestOperationsFundsRequireFullAccess(t *testing.T) {
	h := &AccountHandler{}
	for _, handle := range []gin.HandlerFunc{h.GetOperationsFunds, h.UpdateOperationsFund, h.GetOperationsBalances,
		h.GetFundReminder, h.SaveFundReminder, h.TestFundReminder, h.PreviewFundReminder} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		ctx := adminaccess.WithPrincipal(context.Background(), &adminaccess.Principal{KeyID: "restricted"})
		c.Request = httptest.NewRequestWithContext(ctx, "GET", "/", nil)
		handle(c)
		require.Equal(t, 403, w.Code)
	}
}

func TestFundReminderSettingsAndPreview(t *testing.T) {
	repo := &operationsSettingsStub{values: map[string]string{}}
	h := &AccountHandler{fundReminder: service.NewFundReminderService(repo, &operationsAdminStub{}, nil, &service.EmailService{}, nil)}
	call := func(method string, handler gin.HandlerFunc, body string) string {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(method, "/api/v1/admin/accounts/operations-funds/reminder", strings.NewReader(body))
		handler(c)
		require.Equal(t, 200, w.Code, w.Body.String())
		return w.Body.String()
	}
	config := service.DefaultFundReminder()
	config.Enabled = true
	config.Recipients = []string{"admin@example.org"}
	config.Subject = "Report {{count}}"
	body, err := json.Marshal(config)
	require.NoError(t, err)
	require.Contains(t, call("POST", h.PreviewFundReminder, string(body)), "Report 2")
	require.Empty(t, repo.values)
	call("PUT", h.SaveFundReminder, string(body))
	var result struct {
		Data struct {
			Config   service.FundReminderConfig `json:"config"`
			Defaults service.FundReminderConfig `json:"defaults"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(call("GET", h.GetFundReminder, "")), &result))
	require.Equal(t, config, result.Data.Config)
	require.Equal(t, service.DefaultFundReminder(), result.Data.Defaults)
}

func TestOperationsBalancesLoadsAllAccountPages(t *testing.T) {
	gin.SetMode(gin.TestMode)
	admin := &operationsAdminStub{}
	h := &AccountHandler{adminService: admin, fundSettings: &operationsSettingsStub{values: map[string]string{}}}
	for _, tc := range []struct {
		change string
		status int
	}{
		{"", 400},
		{",\"alias\":\"test\",\"representative\":true", 400},
		{",\"alias\":\"test\"", 200},
		{",\"representative\":true", 200},
	} {
		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		ctx.Request = httptest.NewRequest("PUT", "/api/v1/admin/accounts/operations-funds", strings.NewReader(`{"account_id":201,"base_url":"https://example.com"`+tc.change+"}"))
		h.UpdateOperationsFund(ctx)
		require.Equal(t, tc.status, rec.Code, rec.Body.String())
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/admin/accounts/operations-balances", nil)
	h.GetOperationsBalances(c)
	require.Equal(t, 200, w.Code)
	require.Equal(t, []int{1, 2}, admin.pages)
	var response struct {
		Data struct {
			Items []service.OperationsBalance `json:"items"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
	require.Len(t, response.Data.Items, 1)
	require.Equal(t, 201, response.Data.Items[0].AccountCount)
	require.EqualValues(t, 201, response.Data.Items[0].AccountID)
	require.Equal(t, "test", response.Data.Items[0].Alias)
	require.Nil(t, response.Data.Items[0].Balance)
	require.Equal(t, "transport_unavailable", response.Data.Items[0].Error)
	require.NotContains(t, w.Body.String(), "secret")
}
