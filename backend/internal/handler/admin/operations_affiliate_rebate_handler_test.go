package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type conversionRepoStub struct {
	service.AffiliateRebateConversionRepository
	rules          map[int64]*service.AffiliateRebateConversionRule
	logs           []service.AffiliateRebateConversionLog
	users          map[int64]bool
	upsertCalls    int
	deleteCalls    int
	lastRuleFilter service.AffiliateRebateConversionRuleFilter
	lastLogFilter  service.AffiliateRebateConversionLogFilter
}

func newConversionRepoStub() *conversionRepoStub {
	return &conversionRepoStub{
		rules: map[int64]*service.AffiliateRebateConversionRule{},
		users: map[int64]bool{},
	}
}

func (r *conversionRepoStub) GetEnabledRebateConversionRule(context.Context, int64) (*service.AffiliateRebateConversionRule, error) {
	return nil, nil
}

func (r *conversionRepoStub) AccrueQuotaWithConversion(context.Context, int64, int64, float64, int, *int64, *service.AffiliateRebateConversionSnapshot) (bool, error) {
	return false, nil
}

func (r *conversionRepoStub) UserExists(_ context.Context, userID int64) (bool, error) {
	return r.users[userID], nil
}

func (r *conversionRepoStub) ListRebateConversionRules(_ context.Context, filter service.AffiliateRebateConversionRuleFilter) ([]service.AffiliateRebateConversionRule, int64, error) {
	r.lastRuleFilter = filter
	items := make([]service.AffiliateRebateConversionRule, 0, len(r.rules))
	for _, rule := range r.rules {
		items = append(items, *rule)
	}
	return items, int64(len(items)), nil
}

func (r *conversionRepoStub) UpsertRebateConversionRule(_ context.Context, userID int64, input service.AffiliateRebateConversionRuleInput, _ int64) (*service.AffiliateRebateConversionRule, error) {
	r.upsertCalls++
	rule := &service.AffiliateRebateConversionRule{
		UserID:             userID,
		Enabled:            input.Enabled,
		ConversionPercent:  input.ConversionPercent,
		ProbabilityPercent: input.ProbabilityPercent,
		ThresholdAmount:    input.ThresholdAmount,
		UpdatedAt:          time.Now(),
	}
	r.rules[userID] = rule
	return rule, nil
}

func (r *conversionRepoStub) DeleteRebateConversionRule(_ context.Context, userID int64) (bool, error) {
	r.deleteCalls++
	if _, ok := r.rules[userID]; !ok {
		return false, nil
	}
	delete(r.rules, userID)
	return true, nil
}

func (r *conversionRepoStub) ListRebateConversionLogs(_ context.Context, filter service.AffiliateRebateConversionLogFilter) ([]service.AffiliateRebateConversionLog, int64, error) {
	r.lastLogFilter = filter
	return r.logs, int64(len(r.logs)), nil
}

type conversionAdminServiceStub struct {
	service.AdminService
	users []service.User
}

func (s *conversionAdminServiceStub) ListUsers(context.Context, int, int, service.UserListFilters, string, string) ([]service.User, int64, error) {
	return s.users, int64(len(s.users)), nil
}

func newAffiliateRebateHandlerRouter(repo *conversionRepoStub, adminSvc service.AdminService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	handler := NewOperationsAffiliateRebateHandler(service.NewAffiliateRebateConversionService(repo), adminSvc)
	group := r.Group("/api/v1/admin/operations/affiliate-rebate")
	group.Use(handler.Guard)
	group.GET("/users/lookup", handler.LookupUsers)
	group.GET("/rules", handler.ListRules)
	group.PUT("/rules/:user_id", handler.SaveRule)
	group.DELETE("/rules/:user_id", handler.DeleteRule)
	group.POST("/simulate", handler.Simulate)
	group.GET("/logs", handler.ListLogs)
	return r
}

func decodeEnvelope(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), rec.Body.String())
	return body
}

func TestOperationsAffiliateRebateHandlerSaveRule(t *testing.T) {
	repo := newConversionRepoStub()
	repo.users[42] = true
	router := newAffiliateRebateHandlerRouter(repo, nil)

	// Invalid user id and payload shape.
	for _, tc := range []struct {
		path string
		body string
		want int
	}{
		{path: "/api/v1/admin/operations/affiliate-rebate/rules/0", body: `{"enabled":true,"conversion_percent":10,"probability_percent":50,"threshold_amount":10}`, want: http.StatusBadRequest},
		{path: "/api/v1/admin/operations/affiliate-rebate/rules/42", body: `{"enabled":true}`, want: http.StatusBadRequest},
		{path: "/api/v1/admin/operations/affiliate-rebate/rules/42", body: `{"enabled":true,"conversion_percent":101,"probability_percent":50,"threshold_amount":10}`, want: http.StatusBadRequest},
		{path: "/api/v1/admin/operations/affiliate-rebate/rules/42", body: `{"enabled":true,"conversion_percent":10,"probability_percent":-1,"threshold_amount":10}`, want: http.StatusBadRequest},
		{path: "/api/v1/admin/operations/affiliate-rebate/rules/42", body: `{"enabled":true,"conversion_percent":10,"probability_percent":50,"threshold_amount":0}`, want: http.StatusBadRequest},
		{path: "/api/v1/admin/operations/affiliate-rebate/rules/42", body: `{"enabled":true,"conversion_percent":10,"probability_percent":50,"threshold_amount":10.123}`, want: http.StatusBadRequest},
		{path: "/api/v1/admin/operations/affiliate-rebate/rules/42", body: `{"enabled":true,"conversion_percent":10,"probability_percent":50}`, want: http.StatusBadRequest},
		{path: "/api/v1/admin/operations/affiliate-rebate/rules/99", body: `{"enabled":true,"conversion_percent":10,"probability_percent":50,"threshold_amount":10}`, want: http.StatusNotFound},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, tc.path, bytes.NewBufferString(tc.body)))
		require.Equal(t, tc.want, rec.Code, tc.path+" "+tc.body)
	}
	require.Zero(t, repo.upsertCalls)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/admin/operations/affiliate-rebate/rules/42", bytes.NewBufferString(`{"enabled":false,"conversion_percent":10,"probability_percent":50,"threshold_amount":25.5}`)))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, 1, repo.upsertCalls)
	rule := repo.rules[42]
	require.NotNil(t, rule)
	require.False(t, rule.Enabled)
	require.InDelta(t, 10, rule.ConversionPercent, 1e-9)
	require.InDelta(t, 50, rule.ProbabilityPercent, 1e-9)
	require.InDelta(t, 25.5, rule.ThresholdAmount, 1e-9)
}

func TestOperationsAffiliateRebateHandlerListAndDelete(t *testing.T) {
	repo := newConversionRepoStub()
	repo.users[42] = true
	repo.rules[42] = &service.AffiliateRebateConversionRule{UserID: 42, Email: "a@example.com", Username: "alice", Enabled: true, ConversionPercent: 10, ProbabilityPercent: 50, ThresholdAmount: 10}
	router := newAffiliateRebateHandlerRouter(repo, nil)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/operations/affiliate-rebate/rules?page=2&page_size=10&search=alice", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, 2, repo.lastRuleFilter.Page)
	require.Equal(t, 10, repo.lastRuleFilter.PageSize)
	require.Equal(t, "alice", repo.lastRuleFilter.Search)
	require.Contains(t, rec.Body.String(), `"user_id":42`)
	require.Contains(t, rec.Body.String(), `"total":1`)

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/admin/operations/affiliate-rebate/rules/42", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, 1, repo.deleteCalls)
	require.NotContains(t, repo.rules, int64(42))

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/admin/operations/affiliate-rebate/rules/42", nil))
	require.Equal(t, http.StatusNotFound, rec.Code)
}

func TestOperationsAffiliateRebateHandlerLogsAndLookup(t *testing.T) {
	repo := newConversionRepoStub()
	repo.logs = []service.AffiliateRebateConversionLog{{
		ID: 7, LedgerID: 11, InviterUserID: 42, InviterEmail: "a@example.com", InviteeUserID: int64Ptr(43),
		SourceType: service.AffiliateRebateSourcePaymentOrder, OriginalBaseAmount: 23, ConvertedBaseAmount: 2,
		ConversionPercent: 10, ProbabilityPercent: 50, RebateRatePercent: 20, RebateAmount: 0.4,
	}}
	adminSvc := &conversionAdminServiceStub{users: []service.User{{ID: 42, Email: "a@example.com", Username: "alice"}}}
	router := newAffiliateRebateHandlerRouter(repo, adminSvc)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/operations/affiliate-rebate/logs?page=1&page_size=20&source_type=payment_order&inviter_user_id=42&search=a@example.com", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, service.AffiliateRebateSourcePaymentOrder, repo.lastLogFilter.SourceType)
	require.NotNil(t, repo.lastLogFilter.InviterUserID)
	require.Equal(t, int64(42), *repo.lastLogFilter.InviterUserID)
	require.Contains(t, rec.Body.String(), `"ledger_id":11`)

	for _, query := range []string{"?source_type=bogus", "?inviter_user_id=abc"} {
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/operations/affiliate-rebate/logs"+query, nil))
		require.Equal(t, http.StatusBadRequest, rec.Code, query)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/operations/affiliate-rebate/users/lookup?q=ali", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"email":"a@example.com"`)
}

func TestOperationsAffiliateRebateHandlerSimulate(t *testing.T) {
	repo := newConversionRepoStub()
	router := newAffiliateRebateHandlerRouter(repo, nil)

	for _, tc := range []struct {
		body string
		want int
	}{
		{body: `{"user_id":42,"conversion_percent":10,"probability_percent":50,"threshold_amount":10,"count":0}`, want: http.StatusBadRequest},
		{body: `{"user_id":42,"conversion_percent":10,"probability_percent":50,"threshold_amount":10,"count":1001}`, want: http.StatusBadRequest},
		{body: `{"user_id":42,"conversion_percent":101,"probability_percent":50,"threshold_amount":10,"count":10}`, want: http.StatusBadRequest},
		{body: `{"user_id":42,"conversion_percent":10,"probability_percent":50,"threshold_amount":0,"count":10}`, want: http.StatusBadRequest},
		{body: `{"user_id":42,"conversion_percent":10,"probability_percent":50,"threshold_amount":10.123,"count":10}`, want: http.StatusBadRequest},
		{body: `{"user_id":42,"conversion_percent":10,"probability_percent":50,"count":10}`, want: http.StatusBadRequest},
		{body: `{"user_id":-1,"conversion_percent":10,"probability_percent":50,"threshold_amount":10,"count":10}`, want: http.StatusBadRequest},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/operations/affiliate-rebate/simulate", bytes.NewBufferString(tc.body)))
		require.Equal(t, tc.want, rec.Code, tc.body)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/operations/affiliate-rebate/simulate",
		bytes.NewBufferString(`{"user_id":42,"conversion_percent":10,"probability_percent":0,"threshold_amount":15,"count":7}`)))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var envelope struct {
		Data service.AffiliateRebateSimulationResult `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope), rec.Body.String())
	require.Equal(t, int64(42), envelope.Data.UserID)
	require.Len(t, envelope.Data.Items, 7)
	require.Equal(t, 7, envelope.Data.Summary.Count)
	require.InDelta(t, 15, envelope.Data.Summary.ThresholdAmount, 1e-9)
	require.Zero(t, envelope.Data.Summary.ConvertedCount)
	require.Equal(t, service.AffiliateRebateSimulationVerdictInsufficientSample, envelope.Data.Report.Verdict)
}

func int64Ptr(v int64) *int64 { return &v }

func TestOperationsAffiliateRebateHandlerGuard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := NewOperationsAffiliateRebateHandler(nil, nil)
	router.GET("/protected", handler.Guard, func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req = req.WithContext(adminaccess.WithPrincipal(req.Context(), &adminaccess.Principal{}))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusForbidden, rec.Code)

	req = httptest.NewRequest(http.MethodGet, "/protected", nil)
	req = req.WithContext(adminaccess.WithPrincipal(req.Context(), &adminaccess.Principal{Policy: adminaccess.Policy{FullAccess: true}}))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNoContent, rec.Code)
}
