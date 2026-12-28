package audit

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"

	"github.com/gin-gonic/gin"
)

// Middleware пишет аудит всех изменяющих запросов (POST/PUT/PATCH/DELETE)
// и событий аутентификации. Ставится на группу /api/v1 ДО маршрутов:
// после c.Next() доступны статус ответа и login из Auth-middleware.
// Тела запросов не логируются (там пароли и секреты) — только метод, путь,
// параметры пути и логин для входа/регистрации.
func Middleware(svc *Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		method := c.Request.Method
		if method != "POST" && method != "PUT" && method != "PATCH" && method != "DELETE" {
			c.Next()
			return
		}
		path := c.FullPath()
		if path == "" || !strings.HasPrefix(path, "/api/v1/") {
			c.Next()
			return
		}

		var bodyLogin string
		if path == "/api/v1/auth/login" || path == "/api/v1/auth/register" {
			body, _ := io.ReadAll(io.LimitReader(c.Request.Body, 4096))
			c.Request.Body = io.NopCloser(bytes.NewReader(body))
			var payload struct {
				Login string `json:"login"`
			}
			_ = json.Unmarshal(body, &payload)
			bodyLogin = payload.Login
		}

		c.Next()

		actor := c.GetString("login")
		if actor == "" {
			actor = bodyLogin
		}
		// Без логина не пишем: heartbeat агентов и анонимные запросы — мусор.
		if actor == "" {
			return
		}
		params := map[string]string{}
		for _, p := range c.Params {
			params[p.Key] = p.Value
		}
		details, _ := json.Marshal(map[string]any{"params": params})
		ua := c.Request.UserAgent()
		if len(ua) > 256 {
			ua = ua[:256]
		}
		svc.Record(Event{
			ActorLogin: actor,
			ActorIP:    c.ClientIP(),
			UserAgent:  ua,
			Action:     method + " " + path,
			TargetType: targetType(path),
			TargetID:   params["id"],
			Details:    string(details),
			Success:    c.Writer.Status() < 400,
		})
	}
}

// targetType — сегмент ресурса из пути: /api/v1/containers/... → containers.
func targetType(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) >= 3 {
		return parts[2]
	}
	return ""
}