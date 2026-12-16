package worker

import (
	"context"
	"encoding/json"

	"dockrunner_agent/internal/docker"
	"dockrunner_agent/internal/queue"
	"dockrunner_agent/internal/store"
)

// recreate применяет новые параметры запуска (админское обновление):
// env, тома, порты, restart_policy, образ. Тома проходят тот же jail
// workspace, что и при деплое. Ресурсы (cpu/mem/disk) здесь не меняются —
// они живут в центральной записи и применяются при полном передеплое.
func (h *Handler) recreate(ctx context.Context, task Task) error {
	dep, err := h.loadDeployment(ctx, task, "пересоздание", true)
	if err != nil {
		return err
	}
	// Не переданное поле сохраняет текущее значение, а не затирает его.
	if task.Volumes == nil {
		_ = json.Unmarshal([]byte(dep.Volumes), &task.Volumes)
	}
	if task.Ports == nil {
		_ = json.Unmarshal([]byte(dep.Ports), &task.Ports)
	}
	if task.Env == nil {
		_ = json.Unmarshal([]byte(dep.Env), &task.Env)
	}
	vols, err := h.resolveVolumes(task)
	if err != nil {
		_ = h.publishEvent(ctx, appEvent("op.failed", task, "пересоздание не удалось: "+err.Error()))
		return queue.Permanent(err)
	}
	ports, err := toPortMappings(task.Ports)
	if err != nil {
		_ = h.publishEvent(ctx, appEvent("op.failed", task, "пересоздание не удалось: "+err.Error()))
		return queue.Permanent(err)
	}
	image := task.Image
	if image == "" {
		image = dep.Image
	}
	restart := task.Restart
	if restart == "" {
		restart = "unless-stopped"
	}
	id, err := h.dock.Recreate(ctx, dep.Container, docker.RecreateSpec{
		Name:          dep.Name,
		Image:         image,
		Env:           task.Env,
		Ports:         ports,
		Volumes:       vols,
		RestartPolicy: restart,
		DeploymentID:  dep.ID,
		AppName:       dep.AppName,
		Owner:         dep.Owner,
	})
	if err != nil {
		_ = h.publishEvent(ctx, appEvent("op.failed", task, "пересоздание не удалось: "+err.Error()))
		return queue.Permanent(err)
	}
	dep.Container = id
	dep.Image = image
	dep.Status = "running"
	portsJSON, _ := json.Marshal(task.Ports)
	volumesJSON, _ := json.Marshal(task.Volumes)
	envJSON, _ := json.Marshal(task.Env)
	dep.Ports = string(portsJSON)
	dep.Volumes = string(volumesJSON)
	dep.Env = string(envJSON)
	if err := store.SaveDeployment(h.db, *dep); err != nil {
		h.logger.Warn("recreate: record not saved", "deployment", dep.ID, "error", err)
	}
	return h.publishEvent(ctx, appEvent("container.restarted", task, "параметры применены: контейнер пересоздан"))
}