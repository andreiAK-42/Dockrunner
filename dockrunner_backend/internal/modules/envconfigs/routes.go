package envconfigs

import (
	"github.com/gin-gonic/gin"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, authMW gin.HandlerFunc) {
	configs := rg.Group("/env-configs")
	configs.Use(authMW)
	{
		configs.GET("", h.List)
		configs.POST("", h.Create)
		configs.PATCH("/:id", h.Update)
		configs.DELETE("/:id", h.Delete)
	}
}
