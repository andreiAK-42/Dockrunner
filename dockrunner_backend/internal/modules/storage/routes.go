package storage

import (
	"github.com/gin-gonic/gin"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, authMW gin.HandlerFunc) {
	storage := rg.Group("/storage")
	storage.Use(authMW)
	{
		storage.GET("/usage", h.Usage)
	}
}
