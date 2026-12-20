package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
)

func registerIQTestAdminRoutes(admin *gin.RouterGroup, h *handler.Handlers) {
	if h == nil || h.Admin == nil || h.Admin.IQTest == nil {
		return
	}
	hd := h.Admin.IQTest
	g := admin.Group("/iq-test")
	g.Use(hd.Guard)
	g.GET("/config", hd.GetConfig)
	g.PUT("/config", hd.UpdateConfig)
	g.GET("/prompt", hd.GetPrompt)
	g.PUT("/prompt", hd.UpdatePrompt)
	g.GET("/prompt/default", hd.DefaultPrompt)
	g.GET("/cleanup/preview", hd.CleanupPreview)
	g.POST("/cleanup", hd.CleanupNow)
	g.GET("/status", hd.Status)
	g.GET("/targets", hd.ListTargets)
	g.POST("/targets", hd.CreateTarget)
	g.PUT("/targets/:id", hd.UpdateTarget)
	g.PUT("/targets/:id/enabled", hd.SetTargetEnabled)
	g.DELETE("/targets/:id", hd.DeleteTarget)
	g.POST("/targets/:id/runs", hd.TriggerTarget)
	g.POST("/runs/trigger-all", hd.TriggerAll)
	g.GET("/runs", hd.ListRuns)
	g.GET("/runs/:id/content", hd.RunContent)
	g.PUT("/runs/:id/hidden", hd.SetRunHidden)
	g.POST("/runs/:id/degrade", hd.DegradeRun)
	g.POST("/runs/:id/restore", hd.RestoreRun)
	g.PUT("/targets/:id/pin", hd.PinRun)
	g.DELETE("/runs/:id", hd.DeleteRun)
	g.GET("/models", hd.Models)
}
