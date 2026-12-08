package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type accountMaintenanceBlacklistSettingsStub struct {
	values map[string]string
	sets   int
}

func (s *accountMaintenanceBlacklistSettingsStub) GetValue(_ context.Context, key string) (string, error) {
	value, ok := s.values[key]
	if !ok {
		return "", service.ErrSettingNotFound
	}
	return value, nil
}

func (s *accountMaintenanceBlacklistSettingsStub) Set(_ context.Context, key, value string) error {
	s.sets++
	s.values[key] = value
	return nil
}

type accountMaintenanceBlacklistAccountsStub struct {
	options *service.AccountMaintenanceBlacklistOptions

	listParams []service.AccountMaintenanceListParams
	listOnly   [][]int64
}

func (s *accountMaintenanceBlacklistAccountsStub) GetAccount(context.Context, int64) (*service.Account, error) {
	return nil, errors.New("not used")
}

func (s *accountMaintenanceBlacklistAccountsStub) ListAccountsForMaintenance(_ context.Context, params service.AccountMaintenanceListParams, onlyAccountIDs []int64, _ service.AccountMaintenanceBlacklist) ([]service.Account, int64, error) {
	s.listParams = append(s.listParams, params)
	s.listOnly = append(s.listOnly, onlyAccountIDs)
	return []service.Account{}, 0, nil
}

func (s *accountMaintenanceBlacklistAccountsStub) BlacklistOptions(context.Context) (*service.AccountMaintenanceBlacklistOptions, error) {
	return s.options, nil
}

func setupAccountMaintenanceBlacklistRouter() (*gin.Engine, *accountMaintenanceBlacklistSettingsStub) {
	gin.SetMode(gin.TestMode)
	settings := &accountMaintenanceBlacklistSettingsStub{values: map[string]string{}}
	accounts := &accountMaintenanceBlacklistAccountsStub{options: &service.AccountMaintenanceBlacklistOptions{
		Groups: []service.AccountMaintenanceBlacklistGroup{{
			ID:       7,
			Name:     "group",
			Accounts: []service.AccountMaintenanceBlacklistAccount{{ID: 1, Name: "account", Platform: "openai"}},
		}},
		UngroupedAccounts: []service.AccountMaintenanceBlacklistAccount{},
	}}
	handler := NewAccountMaintenanceHandler(service.NewAccountMaintenanceService(nil, accounts, nil, nil, settings))
	router := gin.New()
	router.GET("/admin/account-maintenance/blacklist", handler.GetBlacklist)
	router.PUT("/admin/account-maintenance/blacklist", handler.UpdateBlacklist)
	router.GET("/admin/account-maintenance/blacklist/options", handler.BlacklistOptions)
	return router, settings
}

func serveAccountMaintenanceBlacklist(t *testing.T, router *gin.Engine, method, path, body string) string {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())

	var response struct {
		Data json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	return string(response.Data)
}

func TestAccountMaintenanceBlacklistHandlers(t *testing.T) {
	router, settings := setupAccountMaintenanceBlacklistRouter()
	const path = "/admin/account-maintenance/blacklist"

	// Never saved: nothing is hidden and the lists are empty rather than null.
	require.JSONEq(t, `{"group_ids":[],"account_ids":[]}`,
		serveAccountMaintenanceBlacklist(t, router, http.MethodGet, path, ""))

	// Both lists must be submitted; an invalid request stores nothing.
	for _, body := range []string{`{}`, `{"group_ids":[7]}`, `{"group_ids":[7],"account_ids":null}`, `{not json`} {
		request := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		require.Equal(t, http.StatusBadRequest, recorder.Code, body)
	}
	require.Zero(t, settings.sets)

	// Saving returns the normalized value, which the next GET reports.
	saved := `{"group_ids":[7,9],"account_ids":[1,3]}`
	require.JSONEq(t, saved, serveAccountMaintenanceBlacklist(t, router, http.MethodPut, path,
		`{"group_ids":[9,7,7,0],"account_ids":[3,1,1,-2]}`))
	require.Equal(t, 1, settings.sets)
	require.JSONEq(t, saved, serveAccountMaintenanceBlacklist(t, router, http.MethodGet, path, ""))

	// Empty arrays clear the blacklist.
	empty := `{"group_ids":[],"account_ids":[]}`
	require.JSONEq(t, empty, serveAccountMaintenanceBlacklist(t, router, http.MethodPut, path, empty))
	require.JSONEq(t, empty, serveAccountMaintenanceBlacklist(t, router, http.MethodGet, path, ""))

	require.JSONEq(t,
		`{"groups":[{"id":7,"name":"group","accounts":[{"id":1,"name":"account","platform":"openai"}]}],"ungrouped_accounts":[]}`,
		serveAccountMaintenanceBlacklist(t, router, http.MethodGet, path+"/options", ""))
}

// accountMaintenanceProbeFilterRepoStub records the probe result lookup. The
// other repository methods are never reached: an empty lookup result ends the
// list request before any account is loaded.
type accountMaintenanceProbeFilterRepoStub struct {
	service.AccountMaintenanceRepository

	statuses []string
}

func (s *accountMaintenanceProbeFilterRepoStub) MarkInterruptedRuns(context.Context) error {
	return nil
}

func (s *accountMaintenanceProbeFilterRepoStub) AccountIDsByLatestProbeStatus(_ context.Context, status string) ([]int64, error) {
	s.statuses = append(s.statuses, status)
	return nil, nil
}

func TestAccountMaintenanceHandlersRejectUnknownProbeStatus(t *testing.T) {
	handler := NewAccountMaintenanceHandler(nil)
	router := gin.New()
	router.GET("/admin/account-maintenance", handler.List)
	router.GET("/admin/account-maintenance/overall-report", handler.OverallReport)

	for _, path := range []string{"/admin/account-maintenance", "/admin/account-maintenance/overall-report"} {
		for _, status := range []string{"bogus", "queued", "running", "Success", "0"} {
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path+"?probe_status="+status, nil))
			require.Equal(t, http.StatusBadRequest, recorder.Code, "%s probe_status=%q", path, status)
		}
	}
}

func TestAccountMaintenanceHandlersPassProbeStatusToService(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &accountMaintenanceProbeFilterRepoStub{}
	accounts := &accountMaintenanceBlacklistAccountsStub{}
	settings := &accountMaintenanceBlacklistSettingsStub{values: map[string]string{}}
	handler := NewAccountMaintenanceHandler(service.NewAccountMaintenanceService(repo, accounts, nil, nil, settings))
	router := gin.New()
	router.GET("/admin/account-maintenance", handler.List)
	router.GET("/admin/account-maintenance/overall-report", handler.OverallReport)

	for _, path := range []string{"/admin/account-maintenance", "/admin/account-maintenance/overall-report"} {
		// Surrounding spaces are tolerated; no match is still a valid (empty) page.
		require.JSONEq(t, `{"items":[],"total":0,"page":1,"page_size":20}`,
			serveAccountMaintenanceBlacklist(t, router, http.MethodGet, path+"?probe_status=+partial+", ""))

		// A blank value means "every account": no lookup, and the other filters still apply.
		require.JSONEq(t, `{"items":[],"total":0,"page":1,"page_size":20}`,
			serveAccountMaintenanceBlacklist(t, router, http.MethodGet, path+"?probe_status=&search=acc", ""))
	}

	// Each endpoint asked for "partial" once; the blank value skipped the lookup
	// and went straight to the account list with every other filter intact.
	require.Equal(t, []string{"partial", "partial"}, repo.statuses)
	require.Len(t, accounts.listParams, 2)
	for _, params := range accounts.listParams {
		require.Equal(t, service.AccountMaintenanceListParams{Page: 1, PageSize: 20, Search: "acc"}, params)
	}
	require.Equal(t, [][]int64{nil, nil}, accounts.listOnly)
}
