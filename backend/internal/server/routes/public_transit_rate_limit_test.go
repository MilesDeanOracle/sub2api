package routes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	servermiddleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

// publicTransitSettingRepo only answers the panel rate limit setting.
type publicTransitSettingRepo struct {
	service.SettingRepository
	value string
}

func (r *publicTransitSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	if key == service.SettingKeyPanelRateLimitSettings && r.value != "" {
		return r.value, nil
	}
	return "", service.ErrSettingNotFound
}

func newPublicTransitRoutesTestRouter(limiter *servermiddleware.PanelRateLimiter) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	v1 := router.Group("/api/v1")
	// A handler without a service answers 404 PUBLIC_TRANSIT_DISABLED without
	// touching anything, so any non-429 response proves the request passed the limiter.
	RegisterPublicTransitRoutes(router, v1, &handler.Handlers{PublicTransit: handler.NewPublicTransitHandler(nil)}, limiter)
	return router
}

func getPublicTransit(router *gin.Engine, path, remoteAddr string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.RemoteAddr = remoteAddr
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

var publicTransitPaths = []string{
	service.PublicTransitWellKnownPath,
	service.PublicTransitSnapshotPath,
	"/api/v1/public/transit/snapshot",
}

func TestPublicTransitRoutesRateLimitedPerIP(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	const limit = 3
	settingService := service.NewSettingService(&publicTransitSettingRepo{
		value: `{"enabled":true,"user_rpm":0,"heavy_rpm":0,"exempt_admin":true,"public_ip_rpm":3}`,
	}, &config.Config{})
	router := newPublicTransitRoutesTestRouter(servermiddleware.NewPanelRateLimiter(rdb, settingService))

	for _, path := range publicTransitPaths {
		// A fresh client IP per route keeps the budgets independent.
		ip := map[string]string{
			publicTransitPaths[0]: "198.51.100.10:1234",
			publicTransitPaths[1]: "198.51.100.11:1234",
			publicTransitPaths[2]: "198.51.100.12:1234",
		}[path]

		for i := 1; i <= limit; i++ {
			w := getPublicTransit(router, path, ip)
			require.Equal(t, http.StatusNotFound, w.Code, "%s request %d should reach the handler", path, i)
		}
		w := getPublicTransit(router, path, ip)
		require.Equal(t, http.StatusTooManyRequests, w.Code, path)
		require.NotEmpty(t, w.Header().Get("Retry-After"), path)
	}

	// Another client IP is unaffected, and loopback / private addresses (reverse
	// proxy hops) are never counted.
	require.Equal(t, http.StatusNotFound, getPublicTransit(router, service.PublicTransitSnapshotPath, "198.51.100.99:1234").Code)
	for range limit + 2 {
		require.Equal(t, http.StatusNotFound, getPublicTransit(router, service.PublicTransitSnapshotPath, "127.0.0.1:1234").Code)
		require.Equal(t, http.StatusNotFound, getPublicTransit(router, service.PublicTransitSnapshotPath, "10.0.0.8:1234").Code)
	}
}

func TestPublicTransitRoutesPassThroughWithNilLimiter(t *testing.T) {
	var limiter *servermiddleware.PanelRateLimiter // nil in tests, like the model plaza
	router := newPublicTransitRoutesTestRouter(limiter)

	for _, path := range publicTransitPaths {
		for range 20 {
			require.Equal(t, http.StatusNotFound, getPublicTransit(router, path, "198.51.100.10:1234").Code, path)
		}
	}
}

func TestPublicTransitRoutesNotRegisteredWithoutHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterPublicTransitRoutes(router, router.Group("/api/v1"), &handler.Handlers{}, nil)
	require.Equal(t, http.StatusNotFound, getPublicTransit(router, service.PublicTransitSnapshotPath, "198.51.100.10:1234").Code)
}
