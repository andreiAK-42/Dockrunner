package auth

import (
	"github.com/gin-gonic/gin"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, authMW gin.HandlerFunc) {
	auth := rg.Group("/auth")
	{
		auth.POST("/register", h.Register)

		// protected
		protected := auth.Group("")
		protected.Use(authMW)
		{
			protected.GET("/me", h.Me)
		}
	}
}
