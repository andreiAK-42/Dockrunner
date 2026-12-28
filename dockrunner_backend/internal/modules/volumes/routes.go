package volumes

import (
	"github.com/gin-gonic/gin"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, authMW gin.HandlerFunc) {
	volumes := rg.Group("/volumes")
	volumes.Use(authMW)
	{
		volumes.GET("", h.List)
		volumes.POST("", h.Create)
		volumes.DELETE("/:name", h.Delete)
	}
}
