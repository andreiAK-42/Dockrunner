#!/usr/bin/env bash
# Установка gVisor (runsc) на воркер Ubuntu 24 + регистрация runtime в Docker.
# Идемпотентен: повторный запуск обновляет пакет/конфиг только при необходимости.
# ВНИМАНИЕ: при изменении конфигурации перезапускается docker — контейнеры
# воркера кратковременно остановятся (restart policy поднимет их обратно).
#
# Запуск:  sudo bash /home/user/Configs/install-gvisor.sh
set -euo pipefail

log() { printf '\n[%s] %s\n' "$(date '+%F %T')" "$*"; }

[[ "$(id -u)" == 0 ]] || { echo "ОШИБКА: запускать от root (sudo)" >&2; exit 1; }

changed=0

if ! command -v runsc >/dev/null 2>&1; then
  log "1/3 Подключение репозитория gVisor и установка runsc"
  apt-get update
  apt-get install -y apt-transport-https ca-certificates curl gnupg
  curl -fsSL https://gvisor.dev/archive.key | gpg --dearmor -o /usr/share/keyrings/gvisor-archive-keyring.gpg
  echo "deb [arch=$(dpkg --print-architecture) signed-by=/usr/share/keyrings/gvisor-archive-keyring.gpg] https://storage.googleapis.com/gvisor/releases release main" \
    > /etc/apt/sources.list.d/gvisor.list
  apt-get update
  apt-get install -y runsc
  changed=1
else
  log "1/3 runsc уже установлен: $(runsc --version | head -n 1)"
fi

log "2/3 Регистрация runtime runsc в /etc/docker/daemon.json"
out=$(python3 - <<'EOF'
import json, os
p = "/etc/docker/daemon.json"
cfg = {}
if os.path.exists(p):
    with open(p) as f:
        cfg = json.load(f)
runtimes = cfg.setdefault("runtimes", {})
if runtimes.get("runsc", {}).get("path") != "/usr/bin/runsc":
    runtimes["runsc"] = {"path": "/usr/bin/runsc"}
    with open(p, "w") as f:
        json.dump(cfg, f, indent=2)
    print("daemon.json обновлён")
else:
    print("runsc уже зарегистрирован")
EOF
)
echo "$out"
[[ "$out" == *"обновлён"* ]] && changed=1

if [[ "$changed" == 1 ]]; then
  log "3/3 Перезапуск docker"
  systemctl restart docker
else
  log "3/3 Перезапуск docker не требуется"
fi

log "Готово. Runtimes docker:"
docker info --format '{{json .Runtimes}}'
