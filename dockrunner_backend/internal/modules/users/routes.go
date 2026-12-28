package users

import (
	"dockrunner_backend/internal/middleware"
	"github.com/gin-gonic/gin"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, authMW gin.HandlerFunc) {
	users := rg.Group("/users")
	users.Use(authMW)
	{
		users.GET("", middleware.RequireRole("admin"), h.List)
		users.POST("", middleware.RequireRole("admin"), h.AdminCreate)
		users.GET("/:id", h.GetByID)
		users.PATCH("/:id/role", middleware.RequireRole("admin"), h.UpdateRole)
		users.PATCH("/:id/block", middleware.RequireRole("admin"), h.SetBlocked)
		users.PATCH("/:id/password", middleware.RequireRole("admin"), h.SetPassword)
		users.PATCH("/:id/plan", middleware.RequireRole("admin"), h.SetPlan)
		users.DELETE("/:id", middleware.RequireRole("admin"), h.Delete)
	}
}
