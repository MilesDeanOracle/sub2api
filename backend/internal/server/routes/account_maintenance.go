package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
)

// registerAccountMaintenanceRoutes registers the operations-console account
// maintenance API. It is intentionally separate from /admin/accounts so the
// account-scoped restricted-key middleware is not involved.
func registerAccountMaintenanceRoutes(admin *gin.RouterGroup, h *handler.Handlers) {
	if h.Admin.AccountMaintenance == nil {
		return
	}
	handler := h.Admin.AccountMaintenance
	maintenance := admin.Group("/account-maintenance")
	maintenance.Use(handler.Guard)
	maintenance.GET("", handler.List)
	maintenance.GET("/overall-report", handler.OverallReport)
	maintenance.GET("/blacklist", handler.GetBlacklist)
	maintenance.PUT("/blacklist", handler.UpdateBlacklist)
	maintenance.GET("/blacklist/options", handler.BlacklistOptions)
	maintenance.POST("/pull", handler.Pull)
	maintenance.POST("/probe", handler.Probe)
	maintenance.GET("/:id/models", handler.ListModels)
	maintenance.GET("/:id/reports", handler.ListReports)
	maintenance.GET("/:id/reports/:report_id", handler.GetReport)
	maintenance.POST("/:id/reports/:report_id/delete-failed-models", handler.DeleteFailedModels)
}
