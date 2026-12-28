# Центральный сервер (`dockrunner_backend`)

Go + Gin. Учётки и токены — в Keycloak (бэкенд валидирует access-токены по JWKS и управляет учётками через Admin API), в Postgres — биллинг, ресурсы и заявки. Владеет RabbitMQ (задачи воркерам). Суточные метрики кластера копятся из heartbeat'ов в Postgres (график overview), логи пишутся в LOG_DIR/app.log, действия пользователей — в журнал аудита (вкладка «Аудит»). Метрики узлов в реальном времени — Beszel, live-логи контейнеров — Dozzle.

## Запуск

```bash
cd dockrunner_backend
cp .env.example .env   # заполнить секреты
go run ./cmd           # main-пакет лежит в cmd/ (cmd/main.go)
```

Проверки: `GET /health`, `GET /ready` (статус Postgres).

Живая документация API — Swagger UI: `http://localhost:8080/swagger/` (генерируется из аннотаций командой `swag init -g cmd/main.go -o docs`). Учтите: сгенерированный Swagger местами устарел (например, ещё упоминает InfluxDB) — перегенерируйте после изменений роутов.

Инфраструктура для разработки проще поднять контейнерами из корневого `docker-compose-services.yml`:
`postgres:18` (5432), `rabbitmq:4-management-alpine` (5672, веб-морда 15672), `keycloak:26.0` (8082) + своя `keycloak-db`, `henrygd/beszel` (8090), `amir20/dozzle` (8081). Keycloak обязателен: вход и токены живут в нём.

## Основные переменные окружения

| Переменная | Назначение |
|---|---|
| `PORT`, `APP_ENV` | порт и окружение |
| `POSTGRES_URL` | база данных |
| `LOG_DIR`, `LOG_LEVEL` | файловый лог (в терминал — только важное) |
| `AUDIT_RETENTION_DAYS` | сколько дней хранить журнал аудита (0 — не чистить) |
| `RABBITMQ_URL` | общая шина с агентами |
| `PORTS_MIN`, `PORTS_MAX` | диапазон хост-портов пользовательских контейнеров (default 3000–4000) |
| `KEYCLOAK_URL`, `KEYCLOAK_REALM`, `KEYCLOAK_CLIENT_ID` | Keycloak (OIDC): валидация токенов по JWKS |
| `KEYCLOAK_ADMIN`, `KEYCLOAK_ADMIN_PASSWORD` | bootstrap-админ master-realm для Admin API |
| `ADMIN_LOGIN`, `ADMIN_PASSWORD` | главный админ, создаётся в Keycloak при старте |
| `REGISTRATION_ENABLED` | публичная регистрация (default false — создаёт админ) |
| `CORS_ALLOWED_ORIGINS` | должен содержать адрес панели |
| `AGENT_TOKEN` | общий секрет воркеров для heartbeat |
| `RATE_LIMIT_RPS`, `RATE_LIMIT_BURST` | лимит запросов |

Нюансы:

- `JWT_SECRET`, `JWT_ACCESS_TTL`, `JWT_REFRESH_TTL`, `BCRYPT_COST` в `.env.example` — **наследие локальной авторизации, код их больше не читает** (токены выдаёт Keycloak, TTL настраиваются в realm). Можно удалить из рабочего `.env`.
- Пароль RabbitMQ для compose задаётся переменной `RABBITMQ_PASSWORD` (её читает `docker-compose-services.yml`), а не `RABBITMQ_DEFAULT_PASS` из `.env.example`. Пароль в `RABBITMQ_URL` должен совпадать с ним, иначе бэкенд/агенты не подключатся к брокеру.
- `DB_POSTGRES_ADMIN_URL`, `DB_MONGO_ADMIN_URL`, `OLLAMA_URL` — без них соответствующие интеграции видны в каталоге, но создать доступ нельзя («СУБД недоступна»).

## Роуты (`/api/v1`)

- Вход/refresh/logout — в Keycloak (фронт ходит туда напрямую, OIDC PKCE); бэкенд валидирует access-токены по JWKS.
- `POST /auth/register` — создаёт учётку в Keycloak через Admin API (только при `REGISTRATION_ENABLED=true`, иначе 403)
- `GET /auth/me` — профиль по токену Keycloak (`Authorization: Bearer`)
- `GET /ws` — единый канал событий панели по WebSocket (аутентификация: первым сообщением `{"action":"auth","token":...}` либо токен в `?token=`): `container.updated`, `check.updated`, `deployment_request.created/updated`. Клиент подписывается сообщениями `{"action":"subscribe","topics":["containers"]}`; владельцу и админам приходят только их события.
- `GET/POST/DELETE /servers`, `GET /users...` — воркеры и пользователи (по Bearer, часть — только `admin`)
- `POST /agents/heartbeat` — heartbeat воркеров (по общему `AGENT_TOKEN`), `GET /agents` — список серверов для карты (по Bearer)
- Админка (всё — Bearer + роль `admin`):
  `GET /users`, `POST /users` (`{login, password, role, plan_id}`),
  `PATCH /users/:id/role|block|password|plan` (`{blocked}`, `{plan_id, expires}`),
  `DELETE /users/:id` (каскад: контейнеры, тома, env-конфиги, файлы на воркерах, записи БД, балансы),
  `GET /admin/plans`, `GET /admin/containers`,
  `POST /admin/containers/:id/{stop|restart|remove|forget}` (`forget` — снести запись без живого контейнера),
  `PUT /admin/containers/:id/params`, `POST /admin/servers/:id/reboot`
  (запуск чужих контейнеров админу недоступен — только администрирование;
  действия уходят задачей в очередь `agent.<id>`, статусы возвращаются событиями в `events` и сразу рассылаются браузеру по `GET /ws`)
- Контейнеры: `POST /containers/check` (`{app_name, repo_url, node_id, branch}` — ветка обязательна → 202, воркер клонирует и проверяет), `GET /containers/check/:id` (статус проверки для опроса), `POST /containers/run` (`{app_name, repo_url, node_id, ports[], volumes[], env{}, branch, cpu_cores, memory_gb, disk_gb, duration_hours, build_mode, services[]}` → сборка и запуск; **произвольный `image` запрещён**, `container_name` генерирует агент), `POST /containers/refresh` (`{app_name}` → стоп, свежий pull, пересборка, старт по сохранённым параметрам), `DELETE /containers/:id` (удалить свой контейнер → 202, запись исчезает по `container.removed`; `?force=true` — снести запись без онлайн-ноды), `POST /containers/:id/start` (docker restart поднимает и остановленные), `POST /containers/:id/stop`, `GET /containers/mine` (свои контейнеры), `GET /containers/busy-ports?node_id=` (занятые хост-порты узла по всем пользователям), `GET /containers/:id/stats`, `GET /containers/:id/logs` (прокси хвоста логов через воркер), `GET /containers/:id/logs/stream` (живые логи по WebSocket: сначала история, затем строки `{stream, line, time}`; токен в `?token=`), `GET /containers/:id/spec` (полные параметры с воркера), `GET /containers/:id/build-log` (лог сборки с воркера, пока статус `building`), `GET /containers/:id/build-log/stream` (то же по WebSocket: токен в `?token=`, query в логах затирается), `POST /containers/:id/recreate` (админ: пересоздать с новыми env/томами/restart), `POST /containers/:id/request-update` (пользователь: заявка на изменение параметров, нужно одобрение админа)
- Заявки на деплой: `POST /deployment-requests` (создать; ресурсы и `duration_hours` обязательны, цена считается по тарифам узла), `GET /deployment-requests/mine`, `GET /deployment-requests/:id`; админ: `GET /admin/deployment-requests/pending`, `GET /admin/deployment-requests`, `POST /admin/deployment-requests/:id/approve|reject`, `PATCH /admin/deployment-requests/:id/price`. После одобрения приложение живёт `duration_hours` часов и автоматически удаляется (с контейнером и именованными томами; папки-тома `./...` остаются)
- Интеграции и БД: `GET /integrations`, `GET /databases` (каталог: PostgreSQL, MongoDB, Ollama; доступность зависит от `DB_*_ADMIN_URL`/`OLLAMA_URL`), `GET /integrations/users`, `POST /integrations/users` (`{kind}` — создаёт пользователя и БД), `POST /integrations/users/:id/reset-password`, `DELETE /integrations/users/:id`; те же роуты зеркалируются под `/databases`
- Балансы: `GET /balances/me`, `GET /balances/me/transactions`; админ: `GET /admin/balances/transactions`, `GET /admin/balances/:login`, `POST /admin/balances/:login/add`, `PATCH /admin/balances/:login`
- Тарифы: `GET /pricing` (ставки узлов), `PUT /admin/pricing` (админ)
- Аудит: `GET /admin/audit?actor=&page=&limit=` (админ; пишет все POST/PUT/PATCH/DELETE, тела запросов не логируются)
- Тома: `GET /volumes`, `POST /volumes` (`{name, node_id, size_gb}`), `DELETE /volumes/:name?node=` (удаляет и на воркере); именованные тома из запусков подхватываются сами
- Env-конфиги: `GET /env-configs`, `POST`, `PATCH /:id`, `DELETE /:id` (до 10 на пользователя, лимит проверяет бэкенд)
- Квоты пользователя: `GET /quotas` → использовано/лимиты тарифа (приложения, порты, env, место); порты контейнеров хранятся в таблице и суммируются
- Файлы пользователя на воркерах (проксируется через очередь, владелец из токена): `GET /files?node=&path=`, `POST /files/mkdir`, `POST /files/upload` (multipart, до 20 МБ, заменяет), `GET /files/download`, `DELETE /files?node=&path=` (файл или папка целиком)
- Место пользователя: `GET /storage/usage` → `{containers_gb, files_gb, total_gb}` (сумма по всем воркерам из heartbeat)

## Первый вход

При старте бэкенд идемпотентно создаёт в Keycloak главного админа из `.env`
(`ADMIN_LOGIN`/`ADMIN_PASSWORD`, роли `admin`+`superuser`). Если Keycloak ещё не
готов или `KEYCLOAK_URL` недоступен, попытки повторяются в фоне (backoff до 1 мин).
Для этого бэкенд сначала получает токен master-админа Keycloak через
`KEYCLOAK_ADMIN`/`KEYCLOAK_ADMIN_PASSWORD` (это отдельная учётка bootstrap-админа
Keycloak, а не `ADMIN_LOGIN`). Вход — через страницу Keycloak (`VITE_KEYCLOAK_URL`),
не через форму панели. Поменяйте пароль после первого входа. Заблокированные
(enabled=false) получают 403 на запросах.

Диагностика `keycloak admin token: 405`: запрос `POST /realms/master/protocol/openid-connect/token`
не дошёл до Keycloak как POST. Обычно это значит, что `KEYCLOAK_URL` указывает не
на Keycloak (например, на nginx панели) или Keycloak отвечает редиректом на
другой хост из-за несовпадения с `KEYCLOAK_PUBLIC_URL`/`KC_HOSTNAME` (Go следует
за 302 и меняет POST на GET → 405). Проверьте из контейнера бэкенда:
`docker compose exec backend wget -S -O- --post-data='client_id=admin-cli&grant_type=password&username=admin&password=...' $KEYCLOAK_URL/realms/master/protocol/openid-connect/token`.
`KEYCLOAK_URL` в `.env` должен вести на Keycloak без редиректа (на проде удобнее
всего тот же публичный адрес, что и `KEYCLOAK_PUBLIC_URL`).

Миграция при обновлении копирует балансы из `users.balance` в таблицу `balances`
и сносит `users`. Старые локальные учётки не переносятся: главный админ
bootstrap'ится в Keycloak из `.env`, остальных создаёт админ в админке.

## Безопасность

- Идентичность (пароли/роли/блоки/планы) — в Keycloak; в Postgres только биллинг
  (`balances`, `balance_transactions`) и ресурсы по `owner_login`.
- Access-токен Keycloak живёт 15 минут (accessTokenLifespan), refresh — 7 дней
  (ssoSessionIdleTimeout), ротация на стороне Keycloak.
- Блокировка гасит активные сессии (Admin API logout) и отсекается middleware по
  кешу профилей (TTL 60 с); удалённая учётка — 401.
- `KEYCLOAK_ADMIN_PASSWORD` и `KEYCLOAK_DB_PASSWORD` в проде — случайные строки.
- Заголовки безопасности включены всегда, HSTS — в проде.
- События входов/неудачных входов теперь в Keycloak (Admin console → Events);
  вкладка «Аудит» панели пишет операции пользователей и админов.

## RabbitMQ (топология `dockrunner`, direct)

| Очередь | Кто пишет | Кто читает | Содержимое |
|---|---|---|---|
| `agent.<id>` | централь | агент воркера | задачи `prepare`/`deploy`/`stop`/`restart`/`remove`/`reboot`/`recreate`/`user_cleanup`, файловые операции |
| `events` | агенты | централь | `prepare.completed/failed`, `deploy.completed/failed`, `container.stopped/restarted/removed`, `op.failed`… |

Очередь `notifications` больше не объявляется (топология — только `agent.<id>` и `events`).

Задача деплоя: `{type, deployment_id, app_id, app_name, owner, repo_url, branch, image, container_name, ports[], volumes[], env{}, restart_policy, cpu_cores, memory_gb, disk_gb, services[], build_mode}`. Удаление по истечении срока дополнительно шлёт `remove_volumes: true` (обычное ручное удаление тома сохраняет).

## Пользователи RabbitMQ

Да, отдельный пользователь под приложение — обязательно:
- Не `guest` (он только с localhost) и не один пароль на все сервисы — у Postgres, RabbitMQ и остальных свои учётки.
- Для MVP достаточно одного app-пользователя (например, `dockrunner`) и на централь, и на агенты — обе стороны уже ходят под одним `RABBITMQ_URL`.
- Виртуалхост лучше отдельный, не дефолтный `/`: `amqp://dockrunner:pass@host:5672/dockrunner`.
- Права минимум: централи — чтение/запись очередей `agent.*` и `events`, агентам — своя `agent.<id>` + запись в `events`:
  `rabbitmqctl set_permissions -p dockrunner dockrunner "^(agent\.|events)" "^(agent\.|events)" "^(agent\.|amq\.default|events)"`
- Админка веб-морды (`15672`) — отдельная учётка с тегом `administrator`, не app-пользователь.

## Диагностика: проверка висит, воркер отработал

1. Агент должен залогировать `event published type=prepare.completed`.
2. Централь должна залогировать `prepare resolved deployment=<id>` — если его нет: в логе старта ищите `events consumer skipped` (нет Postgres — consumer не работает) или `events consumer failed`.
3. Централь и агент обязаны смотреть в **один и тот же** брокер (`RABBITMQ_URL` с обеих сторон); иначе задачи уходят в одну очередь, а события ждут в другой.
4. Рестарт централи стирает in-memory проверки — фронт получит 404 и покажет «создайте проверку заново».

## Блокировка операций (`internal/oplock`)

Одна операция на приложение (`владелец/приложение`): `check`, `deploy`, `refresh`, `stop/restart/remove`. Повторная попытка, пока идёт первая, — HTTP 409 с текстом «сейчас выполняется операция …». Замок снимается терминальным событием (`deploy.completed/failed`, `op.failed`, `container.*`) или протуханием по TTL (15 минут — на случай потерянного события). Событие `op.failed` от воркера (операция по несуществующему деплою) переводит запись в `error`.
Запись приложения появляется в `/mine` сразу при `POST /run` со статусом `building` — список не пуст, пока идёт сборка; `deploy.completed/failed` переводят её в `running`/`error`.

## Порты: диапазон и занятость

- Диапазон хост-портов: `PORTS_MIN`/`PORTS_MAX` (по умолчанию 3000–4000, отдаются фронту в `GET /quotas` как `ports_min/ports_max`).
- `POST /run` проверяет каждый хост-порт: вне диапазона — 400; порт уже занят (по записям узла в БД, кроме `stopped`/`error`) — 400 с именем приложения-держателя.
- Проверка и публикация задачи идут под мьютексом узла — два параллельных запуска не заберут один порт (в пределах одного процесса централи).
- Порты чужих процессов на воркере централь не видит — такой конфликт вернётся ошибкой Docker в `deploy.failed`.
Потребитель очереди не крутит poison-сообщения вечно: повторная доставка после ошибки дропается с логом.

## RabbitMQ с TLS (порт 5671)

Обычный образ из коробки шифрование не включает — его надо настроить:

1. Сертификаты (CN + SAN на localhost):
```bash
openssl genrsa -out ca.key 4096
openssl req -x509 -new -nodes -key ca.key -sha256 -days 825 -out ca.crt -subj "/CN=Dockrunner CA"
openssl genrsa -out server.key 2048
openssl req -new -key server.key -out server.csr -subj "/CN=localhost"
printf "subjectAltName = DNS:localhost, IP:127.0.0.1" > server.ext
openssl x509 -req -in server.csr -CA ca.crt -CAkey ca.key -CAcreateserial -out server.crt -days 825 -sha256 -extfile server.ext
```
2. `rabbitmq.conf`:
```
listeners.tcp = none
listeners.ssl.1 = 5671
ssl_options.cacertfile = /etc/rabbitmq/certs/ca.crt
ssl_options.certfile = /etc/rabbitmq/certs/server.crt
ssl_options.keyfile = /etc/rabbitmq/certs/server.key
ssl_options.verify = verify_none
```
3. Запуск с монтированием сертов и конфига, проброс `-p 5668:5671`.
4. Проверка: `openssl s_client -connect 127.0.0.1:5668 -brief` должен показать цепочку.
5. В `.env` бэкенда и агента: `RABBITMQ_URL=amqps://...@127.0.0.1:5668/` + `RABBITMQ_TLS_SKIP_VERIFY=true` (только для самоподписанного серта).
