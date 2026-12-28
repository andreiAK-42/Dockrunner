package router

import (
	"context"

	"go.uber.org/zap"

	"dockrunner_backend/internal/modules/containers"
	"dockrunner_backend/internal/modules/integrations"
	"dockrunner_backend/pkg/keycloak"
)

// userCleaner реализует users.Cleaner: сносит ресурсы пользователя до каскада
// в БД и удаления учётки в Keycloak. Ошибки внешних систем (managed-БД, очередь)
// логируются и не останавливают удаление — иначе пользователя нельзя было бы
// удалить при недоступном воркере.
type userCleaner struct {
	containers   *containers.Service
	integrations *integrations.Service
	kc           *keycloak.Admin
	logger       *zap.Logger
}

func (c userCleaner) CleanupUser(ctx context.Context, userID, login string) error {
	accounts, err := c.integrations.Mine(ctx, login)
	if err != nil {
		c.logger.Warn("user cleanup: list integrations failed", zap.String("login", login), zap.Error(err))
	}
	for _, acc := range accounts {
		if err := c.integrations.Delete(ctx, login, acc.ID); err != nil {
			c.logger.Warn("user cleanup: drop integration account failed",
				zap.String("login", login), zap.String("account", acc.Username), zap.Error(err))
		}
	}
	if err := c.containers.CleanupUser(ctx, login); err != nil {
		return err
	}
	if err := c.kc.LogoutSessions(userID); err != nil {
		c.logger.Warn("user cleanup: logout sessions failed", zap.String("login", login), zap.Error(err))
	}
	return nil
}
