package deploymentrequests

import (
	"github.com/gin-gonic/gin"
	"dockrunner_backend/internal/middleware"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, authMW gin.HandlerFunc) {
	// User routes
	user := rg.Group("/deployment-requests")
	user.Use(authMW)
	{
		user.POST("", h.Create)
		user.GET("/mine", h.ListMine)
		user.GET("/:id", h.Get)
	}

	// Admin routes
	admin := rg.Group("/admin/deployment-requests")
	admin.Use(authMW, middleware.RequireRole("admin"))
	{
		admin.GET("/pending", h.ListPending)
		admin.GET("", h.ListAll)
		admin.POST("/:id/approve", h.Approve)
		admin.POST("/:id/reject", h.Reject)
		admin.PATCH("/:id/price", h.SetPrice)
	}
}
