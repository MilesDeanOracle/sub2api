package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAccountMaintenanceRejectsRestrictedAdminKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	group := router.Group("/api/v1/admin")
	group.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{}))
		c.Next()
	})
	registerAccountMaintenanceRoutes(group, &handler.Handlers{Admin: &handler.AdminHandlers{
		AccountMaintenance: &adminhandler.AccountMaintenanceHandler{},
	}})

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/admin/account-maintenance", nil))
	require.Equal(t, http.StatusForbidden, w.Code)
}

func TestRegisterAccountMaintenanceRoutesWithNilHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	group := router.Group("/api/v1/admin")
	require.NotPanics(t, func() {
		registerAccountMaintenanceRoutes(group, &handler.Handlers{Admin: &handler.AdminHandlers{}})
	})
	require.Empty(t, router.Routes())
}

func TestRegisterAccountMaintenanceRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	group := router.Group("/api/v1/admin")
	handlers := &handler.Handlers{Admin: &handler.AdminHandlers{
		AccountMaintenance: &adminhandler.AccountMaintenanceHandler{},
	}}
	require.NotPanics(t, func() {
		registerAccountMaintenanceRoutes(group, handlers)
	})

	paths := make(map[string]bool)
	for _, route := range router.Routes() {
		paths[route.Method+" "+route.Path] = true
	}
	for _, path := range []string{
		"GET /api/v1/admin/account-maintenance",
		"GET /api/v1/admin/account-maintenance/overall-report",
		"POST /api/v1/admin/account-maintenance/pull",
		"POST /api/v1/admin/account-maintenance/probe",
		"GET /api/v1/admin/account-maintenance/:id/models",
		"GET /api/v1/admin/account-maintenance/:id/reports",
		"GET /api/v1/admin/account-maintenance/:id/reports/:report_id",
		"POST /api/v1/admin/account-maintenance/:id/reports/:report_id/delete-failed-models",
	} {
		require.True(t, paths[path], path)
	}
}
