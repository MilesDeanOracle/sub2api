package admin

import (
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// OperationsAffiliateRebateHandler serves the operations console invite-rebate
// conversion rule page and its conversion logs.
type OperationsAffiliateRebateHandler struct {
	svc          *service.AffiliateRebateConversionService
	adminService service.AdminService
}

func NewOperationsAffiliateRebateHandler(svc *service.AffiliateRebateConversionService, adminService service.AdminService) *OperationsAffiliateRebateHandler {
	return &OperationsAffiliateRebateHandler{svc: svc, adminService: adminService}
}

// Guard supplements the parent admin-auth middleware: restricted admin keys
// have no operations-wide permission by default.
func (h *OperationsAffiliateRebateHandler) Guard(c *gin.Context) {
	if adminaccess.RestrictedFromContext(c.Request.Context()) != nil {
		response.Forbidden(c, "Operations requires full administrator access")
		c.Abort()
		return
	}
	c.Next()
}

// LookupUsers GET /api/v1/admin/operations/affiliate-rebate/users/lookup?q=
func (h *OperationsAffiliateRebateHandler) LookupUsers(c *gin.Context) {
	keyword := strings.TrimSpace(c.Query("q"))
	if keyword == "" || h.adminService == nil {
		response.Success(c, []AffiliateUserSummary{})
		return
	}
	users, _, err := h.adminService.ListUsers(c.Request.Context(), 1, 20, service.UserListFilters{Search: keyword}, "email", "asc")
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	result := make([]AffiliateUserSummary, len(users))
	for i, u := range users {
		result[i] = AffiliateUserSummary{ID: u.ID, Email: u.Email, Username: u.Username}
	}
	response.Success(c, result)
}

// ListRules GET /api/v1/admin/operations/affiliate-rebate/rules
func (h *OperationsAffiliateRebateHandler) ListRules(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	items, total, err := h.svc.ListRules(c.Request.Context(), service.AffiliateRebateConversionRuleFilter{
		Page:     page,
		PageSize: pageSize,
		Search:   c.Query("search"),
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

type saveAffiliateRebateConversionRuleRequest struct {
	Enabled            *bool    `json:"enabled" binding:"required"`
	ConversionPercent  *float64 `json:"conversion_percent" binding:"required"`
	ProbabilityPercent *float64 `json:"probability_percent" binding:"required"`
	ThresholdAmount    *float64 `json:"threshold_amount" binding:"required"`
}

// SaveRule PUT /api/v1/admin/operations/affiliate-rebate/rules/:user_id
func (h *OperationsAffiliateRebateHandler) SaveRule(c *gin.Context) {
	userID, err := parseAffiliateConversionUserID(c.Param("user_id"))
	if err != nil {
		response.BadRequest(c, "Invalid user_id")
		return
	}
	var req saveAffiliateRebateConversionRuleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	rule, err := h.svc.SaveRule(c.Request.Context(), userID, service.AffiliateRebateConversionRuleInput{
		Enabled:            *req.Enabled,
		ConversionPercent:  *req.ConversionPercent,
		ProbabilityPercent: *req.ProbabilityPercent,
		ThresholdAmount:    *req.ThresholdAmount,
	}, operationsActor(c))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, rule)
}

// DeleteRule DELETE /api/v1/admin/operations/affiliate-rebate/rules/:user_id
func (h *OperationsAffiliateRebateHandler) DeleteRule(c *gin.Context) {
	userID, err := parseAffiliateConversionUserID(c.Param("user_id"))
	if err != nil {
		response.BadRequest(c, "Invalid user_id")
		return
	}
	if err := h.svc.DeleteRule(c.Request.Context(), userID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"user_id": userID})
}

type simulateAffiliateRebateConversionRequest struct {
	UserID             int64    `json:"user_id"`
	ConversionPercent  *float64 `json:"conversion_percent" binding:"required"`
	ProbabilityPercent *float64 `json:"probability_percent" binding:"required"`
	ThresholdAmount    *float64 `json:"threshold_amount" binding:"required"`
	Count              *int     `json:"count" binding:"required"`
}

// Simulate POST /api/v1/admin/operations/affiliate-rebate/simulate
func (h *OperationsAffiliateRebateHandler) Simulate(c *gin.Context) {
	var req simulateAffiliateRebateConversionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	result, err := h.svc.Simulate(c.Request.Context(), service.AffiliateRebateSimulationInput{
		UserID:             req.UserID,
		ConversionPercent:  *req.ConversionPercent,
		ProbabilityPercent: *req.ProbabilityPercent,
		ThresholdAmount:    *req.ThresholdAmount,
		Count:              *req.Count,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

// ListLogs GET /api/v1/admin/operations/affiliate-rebate/logs
func (h *OperationsAffiliateRebateHandler) ListLogs(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	filter := service.AffiliateRebateConversionLogFilter{
		Page:       page,
		PageSize:   pageSize,
		Search:     c.Query("search"),
		SourceType: c.Query("source_type"),
		SortBy:     c.Query("sort_by"),
		SortDesc:   c.Query("sort_order") != "asc",
	}
	if raw := strings.TrimSpace(c.Query("inviter_user_id")); raw != "" {
		id, err := parseAffiliateConversionUserID(raw)
		if err != nil {
			response.BadRequest(c, "Invalid inviter_user_id")
			return
		}
		filter.InviterUserID = &id
	}
	userTZ := c.Query("timezone")
	filter.StartAt = parseAffiliateRecordStartTime(c.Query("start_at"), userTZ)
	filter.EndAt = parseAffiliateRecordEndTime(c.Query("end_at"), userTZ)
	items, total, err := h.svc.ListLogs(c.Request.Context(), filter)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func parseAffiliateConversionUserID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, strconv.ErrSyntax
	}
	return id, nil
}
