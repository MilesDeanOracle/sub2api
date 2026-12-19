package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// RegisterPublicTransitRoutes registers the unauthenticated public transit
// endpoints. They are rate limited per client IP, like the model plaza and the
// other public endpoints, with the threshold from the panel rate limit settings.
// A nil panelRateLimiter (tests) lets every request through.
func RegisterPublicTransitRoutes(
	r *gin.Engine,
	v1 *gin.RouterGroup,
	h *handler.Handlers,
	panelRateLimiter *middleware.PanelRateLimiter,
) {
	if h == nil || h.PublicTransit == nil {
		return
	}
	r.GET(service.PublicTransitWellKnownPath, panelRateLimiter.PublicIP(), h.PublicTransit.Discovery)
	r.GET(service.PublicTransitSnapshotPath, panelRateLimiter.PublicIP(), h.PublicTransit.Snapshot)
	v1.GET("/public/transit/snapshot", panelRateLimiter.PublicIP(), h.PublicTransit.Snapshot)
}
