package audit

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"dockrunner_backend/pkg/response"
)

type Handler struct {
	service *Service
	logger  *zap.Logger
}

func NewHandler(service *Service, logger *zap.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

// List godoc
// @Summary Журнал аудита (админ)
// @Tags admin
// @Produce json
// @Security BearerAuth
// @Param actor query string false "Фильтр по логину"
// @Param page query int false "Страница" default(1)
// @Param limit query int false "Размер страницы" default(50)
// @Success 200 {object} response.Success{data=[]audit.Event}
// @Router /api/v1/admin/audit [get]
func (h *Handler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	events, total, err := h.service.List(c.Request.Context(), c.Query("actor"), page, limit)
	if err != nil {
		h.logger.Error("list audit failed", zap.Error(err))
		response.Internal(c, "failed to list audit events")
		return
	}
	response.Paginated(c, events, total, page, limit)
}