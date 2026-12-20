package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"

	"github.com/gin-gonic/gin"
)

// registerOperationsAffiliateRebateRoutes mounts the operations console API for
// invite-rebate conversion rules and logs.
func registerOperationsAffiliateRebateRoutes(admin *gin.RouterGroup, h *handler.Handlers) {
	if h == nil || h.Admin == nil || h.Admin.OperationsAffiliateRebate == nil {
		return
	}
	handler := h.Admin.OperationsAffiliateRebate
	ops := admin.Group("/operations/affiliate-rebate")
	ops.Use(handler.Guard)
	ops.GET("/users/lookup", handler.LookupUsers)
	ops.GET("/rules", handler.ListRules)
	ops.PUT("/rules/:user_id", handler.SaveRule)
	ops.DELETE("/rules/:user_id", handler.DeleteRule)
	ops.POST("/simulate", handler.Simulate)
	ops.GET("/logs", handler.ListLogs)
}
