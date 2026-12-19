package middleware

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// IQTestFeatureGuard gates the user-facing IQ test API by the feature switch
// stored in iq_test_config (read through IQTestFeatureReader, never settings).
func IQTestFeatureGuard(reader service.IQTestFeatureReader) gin.HandlerFunc {
	return func(c *gin.Context) {
		enabled, visibility := false, "admin"
		if reader != nil {
			enabled, visibility = reader.IQTestFeature(c.Request.Context())
		}
		role, _ := GetUserRoleFromContext(c)
		if !enabled || (visibility != "all" && role != "admin") {
			response.Forbidden(c, "This feature is disabled or unavailable for your account")
			c.Abort()
			return
		}
		c.Next()
	}
}
