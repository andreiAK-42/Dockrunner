# Dockrunner — инструкция по развёртыванию

Dockrunner разворачивает студенческие ИТ-проекты в Docker-контейнерах на отдельных серверах-воркерах. Пользователь даёт ссылку на Git-репозиторий, сервис проверяет его, собирает образ и запускает контейнер после одобрения администратором.

Это документация для разработчика и администратора. Пользовательская методичка (как создать приложение, порты, тома, env) лежит в `dockrunner/public/docs/` и открывается в самой панели: раздел «Документация».

## Части системы

| Часть | Папка | Что делает |
|---|---|---|
| Веб-панель | `dockrunner` | React-интерфейс: приложения, интеграции, файлы, env-конфиги, профиль, админка |
| Центральный сервер | `dockrunner_backend` | Go API: Keycloak-идентичность, Postgres, RabbitMQ, журнал аудита, заявки на деплой |
| Агент воркера | `dockrunner_agent` | Go-сервис на каждом сервере: клонирует репозитории, собирает и запускает контейнеры, отдаёт логи, шлёт heartbeat |

Схема связей:

```
Панель ──HTTP──▶ Централь ──RabbitMQ──▶ Агент ──Docker──▶ контейнеры приложений
Панель ──HTTP/WS──▶ Агент (логи)        Агент ──HTTP──▶ Централь (heartbeat)
Панель ──OIDC──▶ Keycloak (вход, токены)
```

## Быстрый старт (демо на одной машине)

### 1. Инфраструктура

Поднимает postgres, rabbitmq, keycloak (идентичность), beszel (метрики), dozzle (логи):

```bash
cp .env.example .env
# заполнить секреты в .env (см. ниже)
docker compose -f docker-compose-services.yml up -d
```

Что обязательно заполнить в `.env`:

- `KEYCLOAK_PUBLIC_URL`, `KEYCLOAK_URL`, `VITE_KEYCLOAK_URL` — адрес Keycloak. Если панель открывается не с localhost, задайте публичный адрес: он должен быть доступен **и браузеру, и контейнерам**, потому что от него зависит issuer токенов. Для не-localhost адреса добавьте адрес панели в redirectUris клиента `dockrunner-panel` (Keycloak Admin console → Clients). Каждая переменная — отдельной строкой. Если Keycloak за nginx под путём (например `/keycloak`), проксируйте `/keycloak/` на контейнер `keycloak:8080` со снятием префикса (`proxy_pass http://127.0.0.1:8082/;`), передавайте `Host` и `X-Forwarded-Proto`, а в compose уже включён `KC_PROXY_HEADERS=xforwarded`.
- `KEYCLOAK_ADMIN_PASSWORD`, `KEYCLOAK_DB_PASSWORD`, `POSTGRES_PASSWORD`, `AGENT_TOKEN` — длинные случайные строки.
- `RABBITMQ_PASSWORD` — пароль RabbitMQ. **Нюанс:** compose читает именно `RABBITMQ_PASSWORD`; переменные `RABBITMQ_DEFAULT_USER`/`RABBITMQ_DEFAULT_PASS` из `.env.example` compose не использует. Пароль в `RABBITMQ_URL` должен совпадать с `RABBITMQ_PASSWORD`.
- `ADMIN_LOGIN`/`ADMIN_PASSWORD` — главный админ, создаётся в Keycloak при старте бэкенда.

Воркеры: для пользовательских контейнеров нужен gVisor — `sudo bash Configs/install-gvisor.sh` (или автоматически через `Configs/update.sh`). Без runsc деплой падает с ошибкой «unknown runtime», тихого фолбэка нет.

### 2. Бэкенд + панель

```bash
docker compose up -d --build
```

- Бэкенд: `http://localhost:8080/health` (и `/ready` — статус Postgres).
- Панель: `http://localhost:5173`. Вход — через Keycloak (`ADMIN_LOGIN`/`ADMIN_PASSWORD` из `.env`).
- Swagger API: `http://localhost:8080/swagger/`.

Бэкенд и панель читают тот же корневой `.env`. Адреса API/Keycloak/Beszel/Dozzle **вшиваются в сборку панели** (`VITE_*`), поэтому после их смены панель нужно пересобрать: `docker compose up -d --build frontend`.

Отдельная разработка (без контейнеров):

```bash
cd dockrunner_backend
cp .env.example .env   # локальный .env с localhost-адресами, см. backend.md
go run ./cmd

cd dockrunner
npm install
npm run dev            # http://localhost:5173
```

Панель без бэкенда не работает: все страницы ходят в реальный API, вход — в Keycloak. Адрес API для dev задаётся в `dockrunner/.env` (`VITE_API_URL`, по умолчанию `http://localhost:8080`).

### 3. Агент на каждом сервере-воркере

```bash
cp env.agent.example env.agent
# заполнить: AGENT_NAME, CENTRAL_URL, AGENT_TOKEN, RABBITMQ_URL, AGENT_PUBLIC_URL, AGENT_IP
docker compose -f docker-compose-services-agent.yml up -d --build
```

Детали — `agent.md` и `dockrunner_agent/DEPLOY.md`.

### Порядок и обновление

Порядок запуска: сначала инфраструктура, потом бэкенд/панель; агенты — в любой момент. При обновлении со старой версии миграция сама скопирует балансы в таблицу `balances` и снесёт `users`; главный админ создастся в Keycloak из `.env`. Скрипты обслуживания сервера — `Configs/update.sh` (git pull + пересборка + перезапуск) и `Configs/rebuild.sh` (полная пересборка без кэша).

## Документация

- `backend.md` — центральный сервер: запуск, окружение, роуты, очереди.
- `frontend.md` — панель: запуск, страницы, API-слой, тарифы и лимиты.
- `agent.md` — воркер: установка, Docker/gVisor, задачи, тома, логи, heartbeat.
- `dockrunner_agent/DEPLOY.md` — разворот агента: systemd, docker, пути томов.
- `dockrunner/public/docs/` — пользовательская методичка (видна в панели).