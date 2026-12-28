package servers

import (
	"github.com/gin-gonic/gin"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, authMW gin.HandlerFunc) {
	servers := rg.Group("/servers")
	servers.Use(authMW)
	{
		servers.GET("", h.List)
		servers.GET("/:id", h.GetByID)
		servers.POST("", h.Create)
		servers.DELETE("/:id", h.Delete)
	}
}
