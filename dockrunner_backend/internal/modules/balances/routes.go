package balances

import (
	"github.com/gin-gonic/gin"
	"dockrunner_backend/internal/middleware"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, authMW gin.HandlerFunc) {
	// User routes
	user := rg.Group("/balances")
	user.Use(authMW)
	{
		user.GET("/me", h.GetMyBalance)
		user.GET("/me/transactions", h.GetMyTransactions)
	}

	// Admin routes
	admin := rg.Group("/admin/balances")
	admin.Use(authMW, middleware.RequireRole("admin"))
	{
		admin.GET("/transactions", h.AdminListTransactions)
		admin.GET("/:login", h.AdminGetUserBalance)
		admin.POST("/:login/add", h.AdminAddFunds)
		admin.PATCH("/:login", h.AdminSetBalance)
	}
}
