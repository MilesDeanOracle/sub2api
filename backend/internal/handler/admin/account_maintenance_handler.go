package admin

import (
	"errors"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// AccountMaintenanceHandler serves the operations-console account maintenance page.
type AccountMaintenanceHandler struct {
	svc *service.AccountMaintenanceService
}

// NewAccountMaintenanceHandler creates a new AccountMaintenanceHandler.
func NewAccountMaintenanceHandler(svc *service.AccountMaintenanceService) *AccountMaintenanceHandler {
	return &AccountMaintenanceHandler{svc: svc}
}

// Guard keeps restricted admin keys away from account-wide maintenance actions.
func (h *AccountMaintenanceHandler) Guard(c *gin.Context) {
	if adminaccess.RestrictedFromContext(c.Request.Context()) != nil {
		response.Forbidden(c, "Account maintenance requires full administrator access")
		c.Abort()
		return
	}
	c.Next()
}

// List GET /admin/account-maintenance
func (h *AccountMaintenanceHandler) List(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	groupID, ok := parseAccountMaintenanceGroupID(c)
	if !ok {
		return
	}
	probeStatus, ok := parseAccountMaintenanceProbeStatus(c)
	if !ok {
		return
	}
	result, err := h.svc.List(c.Request.Context(), service.AccountMaintenanceListParams{
		Page:        page,
		PageSize:    pageSize,
		Search:      strings.TrimSpace(c.Query("search")),
		Platform:    strings.TrimSpace(c.Query("platform")),
		GroupID:     groupID,
		ProbeStatus: probeStatus,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

// OverallReport GET /admin/account-maintenance/overall-report
func (h *AccountMaintenanceHandler) OverallReport(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	groupID, ok := parseAccountMaintenanceGroupID(c)
	if !ok {
		return
	}
	probeStatus, ok := parseAccountMaintenanceProbeStatus(c)
	if !ok {
		return
	}
	result, err := h.svc.OverallReport(c.Request.Context(), service.AccountMaintenanceListParams{
		Page:        page,
		PageSize:    pageSize,
		Search:      strings.TrimSpace(c.Query("search")),
		Platform:    strings.TrimSpace(c.Query("platform")),
		GroupID:     groupID,
		ProbeStatus: probeStatus,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

type accountMaintenanceBatchRequest struct {
	AccountIDs             []int64 `json:"account_ids"`
	AutoDeleteFailedModels bool    `json:"auto_delete_failed_models"`
}

// Pull POST /admin/account-maintenance/pull
func (h *AccountMaintenanceHandler) Pull(c *gin.Context) {
	h.enqueue(c, service.AccountMaintenanceKindPull)
}

// Probe POST /admin/account-maintenance/probe
func (h *AccountMaintenanceHandler) Probe(c *gin.Context) {
	h.enqueue(c, service.AccountMaintenanceKindProbe)
}

func (h *AccountMaintenanceHandler) enqueue(c *gin.Context, kind string) {
	var req accountMaintenanceBatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if len(req.AccountIDs) == 0 {
		response.BadRequest(c, "account_ids is required")
		return
	}
	if len(req.AccountIDs) > 500 {
		response.BadRequest(c, "account_ids exceeds the 500 account limit")
		return
	}
	var (
		result *service.AccountMaintenanceEnqueueResult
		err    error
	)
	if kind == service.AccountMaintenanceKindPull {
		result, err = h.svc.EnqueuePull(c.Request.Context(), req.AccountIDs)
	} else {
		result, err = h.svc.EnqueueProbe(c.Request.Context(), req.AccountIDs, req.AutoDeleteFailedModels)
	}
	if err != nil {
		respondAccountMaintenanceError(c, err)
		return
	}
	response.Success(c, result)
}

// ListModels GET /admin/account-maintenance/:id/models
func (h *AccountMaintenanceHandler) ListModels(c *gin.Context) {
	accountID, ok := parseAccountMaintenanceID(c, "id")
	if !ok {
		return
	}
	models, err := h.svc.ListModels(c.Request.Context(), accountID)
	if err != nil {
		respondAccountMaintenanceError(c, err)
		return
	}
	response.Success(c, models)
}

// ListReports GET /admin/account-maintenance/:id/reports
func (h *AccountMaintenanceHandler) ListReports(c *gin.Context) {
	accountID, ok := parseAccountMaintenanceID(c, "id")
	if !ok {
		return
	}
	reports, err := h.svc.ListProbeReports(c.Request.Context(), accountID)
	if err != nil {
		respondAccountMaintenanceError(c, err)
		return
	}
	response.Success(c, reports)
}

// GetReport GET /admin/account-maintenance/:id/reports/:report_id
func (h *AccountMaintenanceHandler) GetReport(c *gin.Context) {
	accountID, ok := parseAccountMaintenanceID(c, "id")
	if !ok {
		return
	}
	reportID, ok := parseAccountMaintenanceID(c, "report_id")
	if !ok {
		return
	}
	report, err := h.svc.GetProbeReport(c.Request.Context(), accountID, reportID)
	if err != nil {
		respondAccountMaintenanceError(c, err)
		return
	}
	response.Success(c, report)
}

// DeleteFailedModels POST /admin/account-maintenance/:id/reports/:report_id/delete-failed-models
func (h *AccountMaintenanceHandler) DeleteFailedModels(c *gin.Context) {
	accountID, ok := parseAccountMaintenanceID(c, "id")
	if !ok {
		return
	}
	reportID, ok := parseAccountMaintenanceID(c, "report_id")
	if !ok {
		return
	}
	result, err := h.svc.DeleteFailedModels(c.Request.Context(), accountID, reportID)
	if err != nil {
		respondAccountMaintenanceError(c, err)
		return
	}
	response.Success(c, result)
}

// GetBlacklist GET /admin/account-maintenance/blacklist
func (h *AccountMaintenanceHandler) GetBlacklist(c *gin.Context) {
	blacklist, err := h.svc.GetBlacklist(c.Request.Context())
	if err != nil {
		respondAccountMaintenanceError(c, err)
		return
	}
	response.Success(c, blacklist)
}

// accountMaintenanceBlacklistRequest replaces the whole blacklist. Both lists must
// be submitted; an empty array clears that part of the blacklist.
type accountMaintenanceBlacklistRequest struct {
	GroupIDs   *[]int64 `json:"group_ids"`
	AccountIDs *[]int64 `json:"account_ids"`
}

// UpdateBlacklist PUT /admin/account-maintenance/blacklist
func (h *AccountMaintenanceHandler) UpdateBlacklist(c *gin.Context) {
	var req accountMaintenanceBlacklistRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if req.GroupIDs == nil || req.AccountIDs == nil {
		response.BadRequest(c, "group_ids and account_ids are required")
		return
	}
	blacklist, err := h.svc.SetBlacklist(c.Request.Context(), service.AccountMaintenanceBlacklist{
		GroupIDs:   *req.GroupIDs,
		AccountIDs: *req.AccountIDs,
	})
	if err != nil {
		respondAccountMaintenanceError(c, err)
		return
	}
	response.Success(c, blacklist)
}

// BlacklistOptions GET /admin/account-maintenance/blacklist/options
func (h *AccountMaintenanceHandler) BlacklistOptions(c *gin.Context) {
	options, err := h.svc.BlacklistOptions(c.Request.Context())
	if err != nil {
		respondAccountMaintenanceError(c, err)
		return
	}
	response.Success(c, options)
}

func parseAccountMaintenanceGroupID(c *gin.Context) (int64, bool) {
	raw := strings.TrimSpace(c.Query("group_id"))
	if raw == "" {
		return 0, true
	}
	groupID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || groupID < -1 {
		response.BadRequest(c, "Invalid group_id")
		return 0, false
	}
	return groupID, true
}

// parseAccountMaintenanceProbeStatus reads the optional probe_status filter: the
// status of the account's most recent probe run.
func parseAccountMaintenanceProbeStatus(c *gin.Context) (string, bool) {
	raw := strings.TrimSpace(c.Query("probe_status"))
	if raw == "" {
		return "", true
	}
	switch raw {
	case service.AccountMaintenanceStatusSuccess, service.AccountMaintenanceStatusPartial, service.AccountMaintenanceStatusFailed:
		return raw, true
	}
	response.BadRequest(c, "Invalid probe_status")
	return "", false
}

func parseAccountMaintenanceID(c *gin.Context, param string) (int64, bool) {
	raw := strings.TrimSpace(c.Param(param))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid ID")
		return 0, false
	}
	return id, true
}

func respondAccountMaintenanceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrAccountMaintenanceReportNotFound):
		response.NotFound(c, "Report not found")
	case errors.Is(err, service.ErrAccountMaintenanceTooManyAccounts):
		response.BadRequest(c, err.Error())
	case errors.Is(err, service.ErrAccountMaintenanceInvalidAccountIDs):
		response.BadRequest(c, err.Error())
	case errors.Is(err, service.ErrAccountMaintenanceWhitelistEmpty):
		response.BadRequest(c, err.Error())
	case errors.Is(err, service.ErrAccountMaintenanceBlacklistTooLarge):
		response.BadRequest(c, err.Error())
	default:
		response.ErrorFrom(c, err)
	}
}
