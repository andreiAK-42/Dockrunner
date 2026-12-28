package overview

import (
	"github.com/gin-gonic/gin"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, authMW gin.HandlerFunc) {
	overview := rg.Group("/overview")
	overview.Use(authMW)
	{
		overview.GET("/resources", h.Resources)
	}
}
