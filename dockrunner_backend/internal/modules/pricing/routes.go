package pricing

import (
	"github.com/gin-gonic/gin"

	"dockrunner_backend/internal/middleware"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, authMW gin.HandlerFunc) {
	pricing := rg.Group("/pricing")
	pricing.Use(authMW)
	{
		pricing.GET("", h.List)
	}

	admin := rg.Group("/admin")
	admin.Use(authMW)
	admin.Use(middleware.RequireRole("admin"))
	{
		admin.PUT("/pricing", h.SetRates)
	}
}
