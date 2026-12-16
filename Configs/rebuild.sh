#!/usr/bin/env bash
# Полная пересборка проекта Dockrunner С НУЛЯ (без кэша сборки):
#   остановка всех контейнеров проекта -> build --no-cache --pull -> запуск.
# Код НЕ обновляет (для git pull + пересборка используйте update.sh).
# Данные в volumes сохраняются. Простой сервисов на время пересборки.
#
# Запуск:  bash /home/user/Configs/rebuild.sh
# Другой путь к проекту:  PROJECT_DIR=/path/to/Dockrunner bash rebuild.sh
set -euo pipefail

PROJECT_DIR="${PROJECT_DIR:-/home/user/Dockrunner}"
cd "$PROJECT_DIR"

log() { printf '\n[%s] %s\n' "$(date '+%F %T')" "$*"; }

command -v docker >/dev/null 2>&1 || { echo "ОШИБКА: docker не найден" >&2; exit 1; }
docker compose version >/dev/null 2>&1 || { echo "ОШИБКА: docker compose v2 не найден" >&2; exit 1; }
[[ -f docker-compose.yml ]] || { echo "ОШИБКА: в $PROJECT_DIR нет docker-compose.yml" >&2; exit 1; }

HAS_AGENT=0
[[ -f env.agent ]] && HAS_AGENT=1

log "1/4 Остановка контейнеров проекта (данные в volumes сохраняются)"
if [[ "$HAS_AGENT" == 1 ]]; then
  docker compose -f docker-compose-services-agent.yml down --remove-orphans
fi
docker compose down --remove-orphans
docker compose -f docker-compose-services.yml down --remove-orphans

log "2/4 Сборка образов без кэша (backend, frontend)"
docker compose build --no-cache --pull
if [[ "$HAS_AGENT" == 1 ]]; then
  log "2/4 Сборка образа агента без кэша"
  docker compose -f docker-compose-services-agent.yml build --no-cache --pull
fi

log "3/4 Запуск: инфраструктура -> backend/frontend -> воркер"
docker compose -f docker-compose-services.yml up -d
docker compose up -d
if [[ "$HAS_AGENT" == 1 ]]; then
  docker compose -f docker-compose-services-agent.yml up -d
fi

log "4/4 Очистка неиспользуемых образов"
docker image prune -f

log "Готово. Статус контейнеров:"
docker compose ps
docker compose -f docker-compose-services.yml ps
if [[ "$HAS_AGENT" == 1 ]]; then
  docker compose -f docker-compose-services-agent.yml ps
fi