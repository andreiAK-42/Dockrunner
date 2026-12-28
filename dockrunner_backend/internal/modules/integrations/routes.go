package integrations

import (
	"github.com/gin-gonic/gin"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, authMW gin.HandlerFunc) {
	mount(rg.Group("/integrations"), h, authMW)
	mount(rg.Group("/databases"), h, authMW)
}

func mount(g *gin.RouterGroup, h *Handler, authMW gin.HandlerFunc) {
	g.Use(authMW)
	g.GET("", h.Catalog)
	g.GET("/users", h.Mine)
	g.POST("/users", h.Create)
	g.POST("/users/:id/reset-password", h.ResetPassword)
	g.DELETE("/users/:id", h.Delete)
}
