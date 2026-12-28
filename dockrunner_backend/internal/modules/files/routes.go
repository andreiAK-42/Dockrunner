package files

import (
	"github.com/gin-gonic/gin"
)

func RegisterRoutes(rg *gin.RouterGroup, h *Handler, authMW gin.HandlerFunc) {
	files := rg.Group("/files")
	files.Use(authMW)
	{
		files.GET("", h.List)
		files.POST("/mkdir", h.Mkdir)
		files.POST("/upload", h.Upload)
		files.GET("/download", h.Download)
		files.DELETE("", h.Delete)
	}
}
