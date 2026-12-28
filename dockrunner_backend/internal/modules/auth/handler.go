package auth

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"dockrunner_backend/internal/middleware"
	"dockrunner_backend/internal/modules/profile"
	"dockrunner_backend/pkg/keycloak"
	"dockrunner_backend/pkg/response"
)

// Handler: вход/refresh/logout живут в Keycloak (фронт ходит туда напрямую),
// бэкенд отдаёт только профиль по токену и регистрацию через Admin API.
type Handler struct {
	kc                  *keycloak.Admin
	profiles            *profile.Service
	logger              *zap.Logger
	registrationEnabled bool
}

func NewHandler(kc *keycloak.Admin, profiles *profile.Service, logger *zap.Logger, registrationEnabled bool) *Handler {
	return &Handler{kc: kc, profiles: profiles, logger: logger, registrationEnabled: registrationEnabled}
}

type RegisterRequest struct {
	Login    string `json:"login" binding:"required,min=3,max=64" example:"ivan"`
	Password string `json:"password" binding:"required,min=6,max=72" example:"secret123"`
}

// Register godoc
// @Summary Регистрация пользователя (создаёт учётку в Keycloak)
// @Tags auth
// @Accept json
// @Produce json
// @Param request body auth.RegisterRequest true "Логин и пароль"
// @Success 201 {object} response.Success
// @Failure 400 {object} response.Error
// @Failure 403 {object} response.Error "Регистрация закрыта (REGISTRATION_ENABLED=false)"
// @Failure 409 {object} response.Error
// @Router /api/v1/auth/register [post]
func (h *Handler) Register(c *gin.Context) {
	if !h.registrationEnabled {
		c.JSON(http.StatusForbidden, gin.H{"error": "registration disabled"})
		return
	}
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if u, _ := h.kc.UserByUsername(req.Login); u != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "user already exists"})
		return
	}
	u, err := h.kc.CreateUser(req.Login, req.Password, []string{"user"}, nil)
	if err != nil {
		h.logger.Error("register failed", zap.Error(err))
		response.Internal(c, "failed to register")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{"id": u.ID, "login": u.Username, "role": "user"}})
}

// Me godoc
// @Summary Текущий пользователь по токену Keycloak
// @Tags auth
// @Produce json
// @Security BearerAuth
// @Success 200 {object} response.Success
// @Failure 401 {object} response.Error
// @Router /api/v1/auth/me [get]
func (h *Handler) Me(c *gin.Context) {
	claims, ok := c.Get("claims")
	if !ok {
		response.Unauthorized(c, "unauthorized")
		return
	}
	kcClaims := claims.(*keycloak.Claims)
	data := gin.H{
		"id":           kcClaims.Sub,
		"login":        kcClaims.PreferredUsername,
		"role":         middleware.RoleFromClaims(kcClaims),
		"is_superuser": kcClaims.HasRole("superuser"),
		"blocked":      false,
	}
	if p, err := h.profiles.Get(c.Request.Context(), kcClaims.PreferredUsername); err == nil {
		data["plan_id"] = p.Plan
		data["plan_expires"] = p.PlanExpires
		data["blocked"] = !p.Enabled
	}
	response.OK(c, data)
}
