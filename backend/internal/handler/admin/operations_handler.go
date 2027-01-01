package admin

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func allowOperationsFunds(c *gin.Context) bool {
	if adminaccess.RestrictedFromContext(c.Request.Context()) != nil {
		response.Forbidden(c, "Fund monitoring requires full administrator access")
		return false
	}
	return true
}

func (h *AccountHandler) loadOperationsFunds(ctx context.Context) ([]service.OperationsFundGroup, error) {
	return service.ListOperationsFundGroups(ctx, h.adminService, h.fundSettings)
}

func (h *AccountHandler) GetFundReminder(c *gin.Context) {
	if !allowOperationsFunds(c) {
		return
	}
	config, err := h.fundReminder.Config(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"config": config, "defaults": service.DefaultFundReminder()})
}

func (h *AccountHandler) SaveFundReminder(c *gin.Context) {
	if !allowOperationsFunds(c) {
		return
	}
	var config service.FundReminderConfig
	if c.ShouldBindJSON(&config) != nil {
		response.BadRequest(c, "无效的提醒配置")
		return
	}
	if err := h.fundReminder.Save(c.Request.Context(), config); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *AccountHandler) PreviewFundReminder(c *gin.Context) {
	if !allowOperationsFunds(c) {
		return
	}
	var config service.FundReminderConfig
	if c.ShouldBindJSON(&config) != nil {
		response.BadRequest(c, "无效的提醒配置")
		return
	}
	message, err := service.PreviewFundReminder(config)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, message)
}

func (h *AccountHandler) TestFundReminder(c *gin.Context) {
	if !allowOperationsFunds(c) {
		return
	}
	var req struct {
		Config service.FundReminderConfig `json:"config"`
		To     string                     `json:"to" binding:"required"`
	}
	if c.ShouldBindJSON(&req) != nil {
		response.BadRequest(c, "请填写测试邮箱和提醒配置")
		return
	}
	if err := h.fundReminder.Test(c.Request.Context(), req.Config, req.To); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *AccountHandler) GetOperationsBalances(c *gin.Context) {
	if !allowOperationsFunds(c) {
		return
	}
	// Bound the entire refresh, including deployments with many upstream sites.
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()
	groups, err := h.loadOperationsFunds(ctx)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"items": h.accountTestService.GetOperationsBalances(ctx, groups)})
}

func (h *AccountHandler) GetOperationsFunds(c *gin.Context) {
	if !allowOperationsFunds(c) {
		return
	}
	groups, err := h.loadOperationsFunds(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"items": groups})
}

func (h *AccountHandler) UpdateOperationsFund(c *gin.Context) {
	if !allowOperationsFunds(c) {
		return
	}
	var req struct {
		BaseURL        string  `json:"base_url" binding:"required"`
		AccountID      int64   `json:"account_id" binding:"gt=0"`
		Alias          *string `json:"alias"`
		Representative bool    `json:"representative"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Representative == (req.Alias != nil) {
		response.BadRequest(c, "Specify an upstream, account and exactly one fund monitoring change")
		return
	}
	ctx := c.Request.Context()
	account, err := h.adminService.GetAccount(ctx, req.AccountID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if err := service.SaveOperationsFund(ctx, h.fundSettings, account, req.BaseURL, req.Alias); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, nil)
}
