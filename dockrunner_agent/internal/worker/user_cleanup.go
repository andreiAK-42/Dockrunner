package worker

import (
	"context"
	"errors"
	"os"

	"dockrunner_agent/internal/docker"
	"dockrunner_agent/internal/fsx"
	"dockrunner_agent/internal/queue"
	"dockrunner_agent/internal/store"
)

// userCleanup полностью чистит ресурсы удалённого пользователя на узле:
// контейнеры вместе с томами (включая осиротевшие без записи в SQLite)
// и папку workspace/<owner>. Централь вызывает задачу при удалении юзера.
func (h *Handler) userCleanup(ctx context.Context, task Task) error {
	owner := task.Owner
	if owner == "" {
		return queue.Permanent(errors.New("user_cleanup: owner is required"))
	}
	deps, err := store.ListDeployments(h.db)
	if err != nil {
		return err
	}
	for _, dep := range deps {
		if dep.Owner != owner {
			continue
		}
		if err := h.remove(ctx, Task{
			Type:          "remove",
			DeploymentID:  dep.ID,
			AppID:         dep.AppID,
			AppName:       dep.AppName,
			Owner:         owner,
			RemoveVolumes: true,
		}); err != nil {
			h.logger.Warn("user_cleanup: remove failed", "deployment", dep.ID, "error", err)
		}
	}
	// Осиротевшие контейнеры: метка владельца есть, записи в SQLite нет
	// (потеряна вместе с базой или деплой не дошёл до сохранения).
	ids, err := h.dock.FindIDsByOwner(ctx, owner)
	if err != nil {
		h.logger.Warn("user_cleanup: list containers failed", "owner", owner, "error", err)
	}
	for _, id := range ids {
		if err := h.dock.RemoveWithVolumes(ctx, id); err != nil && !docker.IsMissing(err) {
			h.logger.Warn("user_cleanup: orphan container remove failed", "container", id, "error", err)
		}
	}
	if dir, err := fsx.UserDir(h.workspace, owner); err == nil {
		if err := os.RemoveAll(dir); err != nil {
			h.logger.Warn("user_cleanup: remove user dir failed", "dir", dir, "error", err)
		} else {
			h.logger.Info("user directory removed", "dir", dir)
		}
	}
	h.logger.Info("user cleaned up", "owner", owner)
	return nil
}