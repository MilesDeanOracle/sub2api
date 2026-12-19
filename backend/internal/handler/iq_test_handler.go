package handler

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type IQTestHandler struct {
	svc *service.IQTestService
}

func NewIQTestHandler(svc *service.IQTestService) *IQTestHandler {
	return &IQTestHandler{svc: svc}
}

func (h *IQTestHandler) Overview(c *gin.Context) {
	v, err := h.svc.Overview(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, v)
}

func (h *IQTestHandler) TargetRuns(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid target ID")
		return
	}
	v, err := h.svc.TargetRuns(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, v)
}

func (h *IQTestHandler) RunContent(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid run ID")
		return
	}
	html, err := h.svc.UserRunContent(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Header("Cache-Control", "private, max-age=3600")
	c.Header("X-Content-Type-Options", "nosniff")
	response.Success(c, gin.H{"html": html})
}
