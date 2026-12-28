package quotas

import (
	"github.com/gin-gonic/gin"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, authMW gin.HandlerFunc) {
	quotas := rg.Group("/quotas")
	quotas.Use(authMW)
	{
		quotas.GET("", h.Get)
	}
}
