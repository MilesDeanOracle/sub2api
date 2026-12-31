package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type groupMonitorDeleteStub struct {
	service.AdminService
	guarded bool
	cascade bool
}

func (s *groupMonitorDeleteStub) DeleteGroup(ctx context.Context, id int64) error {
	s.cascade = service.GroupMonitorDeletionRequested(ctx)
	return nil
}

func (s *groupMonitorDeleteStub) DeleteGroupIfEmpty(ctx context.Context, id int64) error {
	s.guarded = true
	return s.DeleteGroup(ctx, id)
}

func TestGroupMonitorDeletionRequiresExplicitRequest(t *testing.T) {
	for _, mode := range []string{config.RunModeStandard, config.RunModeSimple} {
		for _, query := range []string{"", "?delete_monitors=false", "?delete_monitors=true"} {
			t.Run(mode+query, func(t *testing.T) {
				svc := &groupMonitorDeleteStub{}
				h := NewGroupHandlerWithConfig(svc, nil, nil, &config.Config{RunMode: mode})
				r := gin.New()
				r.DELETE("/groups/:id", h.Delete)
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/groups/7"+query, nil))
				require.Equal(t, http.StatusOK, rec.Code)
				require.Equal(t, mode == config.RunModeSimple, svc.guarded)
				require.Equal(t, query == "?delete_monitors=true", svc.cascade)
			})
		}
	}
}
