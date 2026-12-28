package middleware

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"dockrunner_backend/internal/modules/profile"
	"dockrunner_backend/pkg/keycloak"
)

// RoleFromClaims — роль панели из realm-ролей Keycloak: superuser тоже админ.
func RoleFromClaims(c *keycloak.Claims) string {
	if c.HasRole("admin") || c.HasRole("superuser") {
		return "admin"
	}
	return "user"
}

// Auth валидирует access-токен Keycloak по JWKS и проверяет блокировку
// по кешу профилей. Недоступность Keycloak не роняет запрос с валидным
// токеном (fail-open), но удалённая/заблокированная учётка отсекается.
func Auth(verifier *keycloak.Verifier, profiles *profile.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString, err := extractBearerToken(c.GetHeader("Authorization"))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "invalid or expired token",
			})
			return
		}

		claims, err := verifier.Verify(tokenString)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "invalid or expired token",
			})
			return
		}

		if profiles != nil {
			p, err := profiles.Get(c.Request.Context(), claims.PreferredUsername)
			switch {
			case err == nil && !p.Enabled:
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
					"error": "user is blocked",
				})
				return
			case errors.Is(err, keycloak.ErrUserNotFound):
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
					"error": "invalid or expired token",
				})
				return
			}
		}

		setUserContext(c, claims)
		c.Next()
	}
}

func AgentAuth(expectedToken string) gin.HandlerFunc {
	return func(c *gin.Context) {
		authorization := c.GetHeader("Authorization")
		expectedHeader := "Bearer " + expectedToken

		tokenNotConfigured := expectedToken == ""
		tokenMismatch := subtle.ConstantTimeCompare([]byte(authorization), []byte(expectedHeader)) != 1

		if tokenNotConfigured || tokenMismatch {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "invalid agent token",
			})
			return
		}

		c.Next()
	}
}

func OptionalAuth(verifier *keycloak.Verifier) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString, err := extractBearerToken(c.GetHeader("Authorization"))
		if err != nil {
			c.Next()
			return
		}
		claims, err := verifier.Verify(tokenString)
		if err != nil {
			c.Next()
			return
		}
		setUserContext(c, claims)
		c.Next()
	}
}

func RequireRole(roles ...string) gin.HandlerFunc {
	allowedRoles := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowedRoles[role] = struct{}{}
	}

	return func(c *gin.Context) {
		role := c.GetString("role")

		if _, ok := allowedRoles[role]; !ok {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error": "insufficient permissions",
			})
			return
		}

		c.Next()
	}
}

func extractBearerToken(header string) (string, error) {
	if header == "" {
		return "", errors.New("missing authorization header")
	}

	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", errors.New("malformed authorization header")
	}

	return parts[1], nil
}

func setUserContext(c *gin.Context, claims *keycloak.Claims) {
	c.Set("user_id", claims.Sub)
	c.Set("login", claims.PreferredUsername)
	c.Set("role", RoleFromClaims(claims))
	c.Set("superuser", claims.HasRole("superuser"))
	c.Set("claims", claims)
}
