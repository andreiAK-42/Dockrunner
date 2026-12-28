#!/usr/bin/env bash
# Полное обновление проекта Dockrunner:
#   git pull -> обновление инфраструктурных образов -> пересборка backend/frontend
#   -> перезапуск контейнеров -> (если есть env.agent) обновление воркера.
# Данные в volumes (postgres, rabbitmq, beszel, dozzle, agent-data) сохраняются.
#
# Запуск:  bash /home/user/Configs/update.sh
# Другой путь к проекту:  PROJECT_DIR=/path/to/Dockrunner bash update.sh
set -euo pipefail

PROJECT_DIR="${PROJECT_DIR:-/home/user/Dockrunner}"
cd "$PROJECT_DIR"

log() { printf '\n[%s] %s\n' "$(date '+%F %T')" "$*"; }

command -v docker >/dev/null 2>&1 || { echo "ОШИБКА: docker не найден" >&2; exit 1; }
docker compose version >/dev/null 2>&1 || { echo "ОШИБКА: docker compose v2 не найден" >&2; exit 1; }
[[ -f docker-compose.yml ]] || { echo "ОШИБКА: в $PROJECT_DIR нет docker-compose.yml" >&2; exit 1; }

log "1/5 Обновление кода (git pull --ff-only)"
git pull --ff-only

log "2/5 Инфраструктура: свежие образы + перезапуск (postgres, rabbitmq, beszel, dozzle)"
docker compose -f docker-compose-services.yml pull --ignore-pull-failures
# --remove-orphans снесёт контейнеры удалённых сервисов (victorialogs, victoria-metrics, caddy)
docker compose -f docker-compose-services.yml up -d --remove-orphans

log "3/5 Пересборка backend + frontend и перезапуск"
docker compose build --pull
docker compose up -d --remove-orphans

if [[ -f env.agent ]]; then
  log "4/5 Воркер: gVisor + пересборка агента + перезапуск (agent, beszel-agent, dozzle-agent)"
  if ! command -v runsc >/dev/null 2>&1; then
    if sudo -n true 2>/dev/null; then
      sudo bash "$PROJECT_DIR/Configs/install-gvisor.sh"
    else
      log "ВНИМАНИЕ: runsc не установлен, а CONTAINER_RUNTIME по умолчанию runsc — деплои будут падать. Выполните: sudo bash $PROJECT_DIR/Configs/install-gvisor.sh"
    fi
  fi
  docker compose -f docker-compose-services-agent.yml build --pull
  docker compose -f docker-compose-services-agent.yml up -d --remove-orphans
else
  log "4/5 Воркер пропущен (нет env.agent — это не воркер)"
fi

log "5/5 Очистка неиспользуемых образов"
docker image prune -f

log "Готово. Статус контейнеров:"
docker compose ps
docker compose -f docker-compose-services.yml ps
if [[ -f env.agent ]]; then
  docker compose -f docker-compose-services-agent.yml ps
fi