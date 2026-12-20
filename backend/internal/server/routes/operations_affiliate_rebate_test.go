package routes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOperationsAffiliateRebateRoutesRequireAdminAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	group := r.Group("/api/v1/admin")
	group.Use(gin.HandlerFunc(middleware.NewAdminAuthMiddleware(nil, nil, nil, nil)))
	registerOperationsAffiliateRebateRoutes(group, &handler.Handlers{
		Admin: &handler.AdminHandlers{
			OperationsAffiliateRebate: admin.NewOperationsAffiliateRebateHandler(nil, nil),
		},
	})
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/api/v1/admin/operations/affiliate-rebate/rules", ""},
		{"PUT", "/api/v1/admin/operations/affiliate-rebate/rules/42", `{"enabled":true,"conversion_percent":10,"probability_percent":50}`},
		{"DELETE", "/api/v1/admin/operations/affiliate-rebate/rules/42", ""},
		{"POST", "/api/v1/admin/operations/affiliate-rebate/simulate", `{"user_id":42,"conversion_percent":10,"probability_percent":50,"count":10}`},
		{"GET", "/api/v1/admin/operations/affiliate-rebate/logs", ""},
		{"GET", "/api/v1/admin/operations/affiliate-rebate/users/lookup?q=a", ""},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		require.Equal(t, http.StatusUnauthorized, w.Code, tc.method+" "+tc.path)
	}
}

func TestOperationsAffiliateRebateRoutesRejectRestrictedAdminKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	group := r.Group("/api/v1/admin")
	group.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{}))
		c.Next()
	})
	registerOperationsAffiliateRebateRoutes(group, &handler.Handlers{
		Admin: &handler.AdminHandlers{
			OperationsAffiliateRebate: admin.NewOperationsAffiliateRebateHandler(nil, nil),
		},
	})
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/api/v1/admin/operations/affiliate-rebate/rules", ""},
		{"PUT", "/api/v1/admin/operations/affiliate-rebate/rules/42", `{"enabled":true,"conversion_percent":10,"probability_percent":50}`},
		{"DELETE", "/api/v1/admin/operations/affiliate-rebate/rules/42", ""},
		{"POST", "/api/v1/admin/operations/affiliate-rebate/simulate", `{"user_id":42,"conversion_percent":10,"probability_percent":50,"count":10}`},
		{"GET", "/api/v1/admin/operations/affiliate-rebate/logs", ""},
		{"GET", "/api/v1/admin/operations/affiliate-rebate/users/lookup?q=a", ""},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		require.Equal(t, http.StatusForbidden, w.Code, tc.method+" "+tc.path)
	}
}

func TestOperationsAffiliateRebateRoutesNotRegisteredWithoutHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	registerOperationsAffiliateRebateRoutes(r.Group("/api/v1/admin"), &handler.Handlers{Admin: &handler.AdminHandlers{}})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/admin/operations/affiliate-rebate/rules", nil))
	require.Equal(t, http.StatusNotFound, w.Code)
}

type rebateConversionRouteRepo struct {
	service.AffiliateRebateConversionRepository
}

func (r *rebateConversionRouteRepo) ListRebateConversionRules(context.Context, service.AffiliateRebateConversionRuleFilter) ([]service.AffiliateRebateConversionRule, int64, error) {
	return []service.AffiliateRebateConversionRule{}, 0, nil
}

func TestOperationsAffiliateRebateRoutesAllowFullAdminKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	group := r.Group("/api/v1/admin")
	group.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{
			Policy: adminaccess.Policy{FullAccess: true},
		}))
		c.Next()
	})
	registerOperationsAffiliateRebateRoutes(group, &handler.Handlers{
		Admin: &handler.AdminHandlers{
			OperationsAffiliateRebate: admin.NewOperationsAffiliateRebateHandler(
				service.NewAffiliateRebateConversionService(&rebateConversionRouteRepo{}),
				nil,
			),
		},
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/admin/operations/affiliate-rebate/rules", nil))
	require.Equal(t, http.StatusOK, w.Code)
}
