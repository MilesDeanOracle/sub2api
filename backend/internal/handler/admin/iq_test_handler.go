package admin

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type IQTestHandler struct {
	svc *service.IQTestService
}

func NewIQTestHandler(svc *service.IQTestService) *IQTestHandler {
	return &IQTestHandler{svc: svc}
}

func (h *IQTestHandler) Guard(c *gin.Context) {
	if adminaccess.RestrictedFromContext(c.Request.Context()) != nil {
		response.Forbidden(c, "IQ test management requires full administrator access")
		c.Abort()
		return
	}
	c.Next()
}

func iqTestReply(c *gin.Context, v any, e error) {
	if e != nil {
		response.ErrorFrom(c, e)
		return
	}
	response.Success(c, v)
}

func iqTestID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid resource ID")
		return 0, false
	}
	return id, true
}

func iqTestActor(c *gin.Context) int64 {
	a, _ := middleware.GetAuthSubjectFromContext(c)
	return a.UserID
}

func (h *IQTestHandler) GetConfig(c *gin.Context) {
	v, err := h.svc.GetConfig(c.Request.Context())
	iqTestReply(c, v, err)
}

func (h *IQTestHandler) UpdateConfig(c *gin.Context) {
	var in service.IQTestConfigInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid IQ test configuration")
		return
	}
	v, err := h.svc.UpdateConfig(c.Request.Context(), in, iqTestActor(c))
	iqTestReply(c, v, err)
}

func (h *IQTestHandler) GetPrompt(c *gin.Context) {
	v, err := h.svc.GetPrompt(c.Request.Context())
	iqTestReply(c, v, err)
}

func (h *IQTestHandler) UpdatePrompt(c *gin.Context) {
	var in service.IQTestPromptInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid IQ test prompt")
		return
	}
	v, err := h.svc.UpdatePrompt(c.Request.Context(), in, iqTestActor(c))
	iqTestReply(c, v, err)
}

func (h *IQTestHandler) DefaultPrompt(c *gin.Context) {
	response.Success(c, gin.H{"prompt": h.svc.DefaultPrompt()})
}

func (h *IQTestHandler) CleanupPreview(c *gin.Context) {
	v, err := h.svc.CleanupPreview(c.Request.Context())
	iqTestReply(c, v, err)
}

func (h *IQTestHandler) CleanupNow(c *gin.Context) {
	v, err := h.svc.CleanupNow(c.Request.Context())
	iqTestReply(c, v, err)
}

func (h *IQTestHandler) Status(c *gin.Context) {
	v, err := h.svc.Status(c.Request.Context())
	iqTestReply(c, v, err)
}

func (h *IQTestHandler) ListTargets(c *gin.Context) {
	v, err := h.svc.ListTargets(c.Request.Context())
	iqTestReply(c, v, err)
}

func (h *IQTestHandler) CreateTarget(c *gin.Context) {
	var in service.IQTestTargetInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid IQ test target")
		return
	}
	v, err := h.svc.CreateTarget(c.Request.Context(), in, iqTestActor(c))
	iqTestReply(c, v, err)
}

func (h *IQTestHandler) UpdateTarget(c *gin.Context) {
	id, ok := iqTestID(c)
	if !ok {
		return
	}
	var in service.IQTestTargetInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid IQ test target")
		return
	}
	v, err := h.svc.UpdateTarget(c.Request.Context(), id, in, iqTestActor(c))
	iqTestReply(c, v, err)
}

func (h *IQTestHandler) SetTargetEnabled(c *gin.Context) {
	id, ok := iqTestID(c)
	if !ok {
		return
	}
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid target state")
		return
	}
	v, err := h.svc.SetTargetEnabled(c.Request.Context(), id, in.Enabled, iqTestActor(c))
	iqTestReply(c, v, err)
}

func (h *IQTestHandler) DeleteTarget(c *gin.Context) {
	id, ok := iqTestID(c)
	if !ok {
		return
	}
	err := h.svc.DeleteTarget(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"ok": true})
}

func (h *IQTestHandler) TriggerTarget(c *gin.Context) {
	id, ok := iqTestID(c)
	if !ok {
		return
	}
	runID, err := h.svc.TriggerTarget(c.Request.Context(), id, iqTestActor(c))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"run_id": runID})
}

func (h *IQTestHandler) TriggerAll(c *gin.Context) {
	v, err := h.svc.TriggerAll(c.Request.Context(), iqTestActor(c))
	iqTestReply(c, v, err)
}

func (h *IQTestHandler) ListRuns(c *gin.Context) {
	parseInt := func(key string) int64 {
		n, _ := strconv.ParseInt(c.Query(key), 10, 64)
		return n
	}
	page := int(parseInt("page"))
	if page < 1 {
		page = 1
	}
	pageSize := int(parseInt("page_size"))
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	items, total, err := h.svc.ListRuns(c.Request.Context(), service.IQTestRunFilter{
		TargetID:    parseInt("target_id"),
		Status:      c.Query("status"),
		TriggerType: c.Query("trigger_type"),
		Page:        page,
		PageSize:    pageSize,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func (h *IQTestHandler) RunContent(c *gin.Context) {
	id, ok := iqTestID(c)
	if !ok {
		return
	}
	html, err := h.svc.RunContent(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	response.Success(c, gin.H{"html": html})
}

func (h *IQTestHandler) SetRunHidden(c *gin.Context) {
	id, ok := iqTestID(c)
	if !ok {
		return
	}
	var in struct {
		Hidden bool `json:"hidden"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid visibility state")
		return
	}
	if err := h.svc.SetRunHidden(c.Request.Context(), id, in.Hidden); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"ok": true})
}

func (h *IQTestHandler) DegradeRun(c *gin.Context) {
	id, ok := iqTestID(c)
	if !ok {
		return
	}
	var in struct {
		Increment int `json:"increment"`
	}
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&in); err != nil {
			response.BadRequest(c, "Invalid degrade request")
			return
		}
	}
	if err := h.svc.DegradeRunAccount(c.Request.Context(), id, in.Increment); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"ok": true})
}

func (h *IQTestHandler) RestoreRun(c *gin.Context) {
	id, ok := iqTestID(c)
	if !ok {
		return
	}
	var in struct {
		Priority *int `json:"priority"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.Priority == nil {
		response.BadRequest(c, "Invalid restore request")
		return
	}
	if err := h.svc.RestoreRunAccount(c.Request.Context(), id, *in.Priority); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"ok": true})
}

func (h *IQTestHandler) PinRun(c *gin.Context) {
	id, ok := iqTestID(c)
	if !ok {
		return
	}
	var in struct {
		RunID *int64 `json:"run_id"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "Invalid pinned run")
		return
	}
	if err := h.svc.PinRun(c.Request.Context(), id, in.RunID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"ok": true})
}

func (h *IQTestHandler) DeleteRun(c *gin.Context) {
	id, ok := iqTestID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteRun(c.Request.Context(), id); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"ok": true})
}

func (h *IQTestHandler) Models(c *gin.Context) {
	apiKeyID, err := strconv.ParseInt(c.Query("api_key_id"), 10, 64)
	if err != nil || apiKeyID <= 0 {
		response.BadRequest(c, "api_key_id is required")
		return
	}
	v, err := h.svc.Models(c.Request.Context(), apiKeyID, iqTestActor(c))
	iqTestReply(c, v, err)
}
