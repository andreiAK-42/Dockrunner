# Разворот агента на сервере

Агент ставится **на каждый сервер**, где будут крутиться контейнеры пользователей.
В общий `docker-compose.yml` он не входит: агенту нужен docker-сокет хоста
(`/var/run/docker.sock`), поэтому проще ставить бинарником или отдельным
контейнером с проброшенным сокетом.

## 1. Требования

- Linux x86_64, установленный Docker (контейнеры запускаются через него)
- Исходящие соединения до централи: `CENTRAL_URL` (443/80) и RabbitMQ `5672`
  (или `5671` для `amqps://`)
- Входящий порт `8090` (или свой `PORT`) — панель ходит туда за логами
  (`AGENT_PUBLIC_URL`, иначе логи/файлы недоступны)

## 2. Сборка из исходников

```bash
cd dockrunner_agent
go build -o agent ./cmd
```

Кросс-сборка с другой машины:

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o agent ./cmd
```

## 3. Настройка (.env рядом с бинарником)

```bash
cp .env.example .env
```

Обязательное:

```env
AGENT_NAME=fobos              # уникальное имя = id узла в панели (обязательно)
CENTRAL_URL=https://panel.example.com
AGENT_TOKEN=тот-же-что-у-бэкенда   # 1 в 1 как AGENT_TOKEN централи
RABBITMQ_URL=amqp://dockrunner:dockrunner@central:5672/
AGENT_PUBLIC_URL=http://<ip-сервера>:8090
AGENT_IP=147.45.210.164       # внешний IP сервера; обязателен для docker-запуска
```

Город и координаты для карты определяются автоматически по IP (ipapi.co → ipwho.is → freeipapi.com); переменных `AGENT_CITY/AGENT_LAT/AGENT_LNG` больше нет.

IP в панель берётся из `AGENT_IP` (перебора интерфейсов больше нет).
Из контейнера хостовый IP увидеть нельзя — там всегда будет `172.17.0.x`,
поэтому для docker-варианта `AGENT_IP` задавай явно. Если `AGENT_IP` пуст,
централь сохраняет последний известный IP узла.

Необязательное: `AGENT_DESCRIPTION`, `DOCKER_HOST` (пусто = `/var/run/docker.sock`),
`HEARTBEAT_INTERVAL=15s`, `SQLITE_PATH=./data/agent.db`, `WORKSPACE_DIR=./workspace`,
`CONTAINER_RUNTIME=runsc` (или `runc`), `HOST_WORKSPACE_DIR` (трансляция путей, см. п. 5).

## 4. Запуск через systemd

```ini
# /etc/systemd/system/dockrunner-agent.service
[Unit]
Description=Dockrunner agent
After=docker.service network-online.target
Requires=docker.service

[Service]
User=root
WorkingDirectory=/opt/dockrunner-agent
ExecStart=/opt/dockrunner-agent/agent
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now dockrunner-agent
journalctl -u dockrunner-agent -f
```

Агент пишет heartbeat каждые `HEARTBEAT_INTERVAL`. Если в панели сервер
«офлайн» — смотри лог: обычно неверный `AGENT_TOKEN` или закрытый `5672`.

> Агент должен запускаться от пользователя с доступом к docker-сокету
> (обычно `root` или группа `docker`).

## 5. Вариант: агент в docker

```bash
docker build -t dockrunner-agent .
docker run -d --name agent --restart unless-stopped \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v agent-data:/data \
  -p 8090:8090 \
  --env-file .env \
  dockrunner-agent
```

### Важно: пути томов для чужих контейнеров

Агент лишь просит docker-демона (`/var/run/docker.sock`), а контейнеры
создаёт **демон хоста**. Бинд `источник:путь` демон всегда резолвит
**на хосте**, а не внутри контейнера агента. Поэтому если внутри агента
workspace — `/data/workspace`, а на хосте этот каталог — `/opt/agent-data`,
то бинд `/data/workspace/ivan/app:/data` будет указывать в никуда
(докер молча создаст пустую папку `/data/...` на хосте). Симптом: в
пользовательских контейнерах пустые примонтированные папки.

Два рабочих варианта:

**А. Те же пути внутри и снаружи (проще, рекомендую):**

```bash
mkdir -p /opt/agent-data
docker run -d --name agent --restart unless-stopped \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v /opt/agent-data:/opt/agent-data \
  -p 8090:8090 \
  --env-file .env \
  dockrunner-agent
```

```env
SQLITE_PATH=/opt/agent-data/agent.db
WORKSPACE_DIR=/opt/agent-data/workspace
# HOST_WORKSPACE_DIR не нужен — пути совпадают
```

**Б. Разные пути + трансляция:** оставь `-v /opt/agent-data:/data`
(`WORKSPACE_DIR=/data/workspace`) и добавь в `.env`:

```env
HOST_WORKSPACE_DIR=/opt/agent-data/workspace
```

Агент сам пересчитает префикс workspace в хостовый при создании биндов.
Именованные тома (просто имя без пути) в трансляции не нуждаются —
их именами управляет сам демон.

### Куда деваются проекты и файлы (важно)

Всё состояние агента лежит в **одном** каталоге `/data` внутри контейнера:

- `/data/agent.db` — sqlite с деплоями (`SQLITE_PATH`);
- `/data/workspace/<логин>/<проект>` — склонированные git-проекты пользователей;
- `/data/workspace/<логин>/` — личные файлы из раздела «Файлы».

Без примонтированного тома **пересоздание контейнера (`docker rm`) всё это сотрёт**:
проекты придётся клонировать заново, файлы — перезаливать, а записи деплоев
рассогласуются с центром. Поэтому:

- именованный том (`-v agent-data:/data`, как в примере выше) — переживает
  `restart`, `stop/start`, `rm` и обновление образа;
- либо явный путь на хосте, чтобы файлы было видно и бэкапить проще:
  `-v /opt/dockrunner-agent/data:/data` (каталог создать заранее,
  права — тому же пользователю, от которого запущен docker).

Перезапуск (`restart`) без удаления контейнера безопасен и с томом, и без:
файловая система контейнера при `restart` не стирается. Опасна именно
пересоздание (`docker compose down`, `docker rm`, Watchtower и т.п.) без тома.

Проверка: `docker exec agent ls /data` и `docker volume inspect agent-data`.
Системный вариант (п. 4) в этом не нуждается — там используются обычные
пути хоста (`SQLITE_PATH=./data/agent.db`, `WORKSPACE_DIR=./workspace`).

## 6. Обновление

```bash
cd dockrunner_agent
git pull
go build -o agent ./cmd
sudo systemctl restart dockrunner-agent
```

При рестарте задачи не теряются: очередь RabbitMQ держит их до `ack`,
а локальные деплои лежат в `data/agent.db`. Выполняющаяся в момент рестарта
сборка может оборваться — её можно повторить кнопкой обновления.
