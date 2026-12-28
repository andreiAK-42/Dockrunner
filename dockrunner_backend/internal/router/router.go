package router

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"dockrunner_backend/internal/config"
	"dockrunner_backend/internal/middleware"
	"dockrunner_backend/internal/modules/admin"
	"dockrunner_backend/internal/modules/agents"
	"dockrunner_backend/internal/modules/audit"
	"dockrunner_backend/internal/modules/auth"
	"dockrunner_backend/internal/modules/balances"
	"dockrunner_backend/internal/modules/containers"
	"dockrunner_backend/internal/modules/integrations"
	"dockrunner_backend/internal/modules/deploymentrequests"
	"dockrunner_backend/internal/modules/envconfigs"
	"dockrunner_backend/internal/modules/files"
	"dockrunner_backend/internal/modules/overview"
	"dockrunner_backend/internal/modules/pricing"
	"dockrunner_backend/internal/modules/profile"
	"dockrunner_backend/internal/modules/quotas"
	"dockrunner_backend/internal/modules/servers"
	"dockrunner_backend/internal/modules/storage"
	"dockrunner_backend/internal/modules/users"
	"dockrunner_backend/internal/modules/volumes"
	"dockrunner_backend/internal/oplock"
	"dockrunner_backend/internal/realtime"
	"dockrunner_backend/pkg/keycloak"
	"dockrunner_backend/pkg/queue"

	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	_ "dockrunner_backend/docs"
)

type Dependencies struct {
	Config   *config.Config
	Logger   *zap.Logger
	Postgres *pgxpool.Pool
	Queue    *queue.Client
	// Shared instances built in main and also used by the events consumer.
	// If nil, the router builds local ones (dev mode without task results).
	OpTracker              *oplock.Tracker
	Realtime               *realtime.Hub
	AdminService           *admin.Service
	VolumesService         *volumes.Service
	ContainersService      *containers.Service
	DeploymentRequestsService *deploymentrequests.Service
	BalancesService        *balances.Service
	PricingService         *pricing.Service
}

func postgresReady(deps Dependencies, ctx context.Context) bool {
	if deps.Postgres == nil {
		return true // dev mode without DB = ready
	}
	return deps.Postgres.Ping(ctx) == nil
}

func New(deps Dependencies) *gin.Engine {
	if deps.Config.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(middleware.RequestID())
	r.Use(middleware.ZapLogger(deps.Logger))
	r.Use(middleware.Recovery(deps.Logger))
	r.Use(middleware.SecurityHeaders(deps.Config.IsProduction()))
	r.Use(middleware.CORS(middleware.CORSConfig{
		AllowedOrigins: deps.Config.CORSAllowedOrigins,
		AllowedMethods: deps.Config.CORSAllowedMethods,
		AllowedHeaders: deps.Config.CORSAllowedHeaders,
	}))

	// Rate limiter global (optional)
	limiter := middleware.NewRateLimiter(deps.Config.RateLimitRPS, deps.Config.RateLimitBurst)
	r.Use(limiter.Middleware())

	// Health & readiness
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"time":    time.Now().UTC(),
			"version": "0.1.0",
			"env":     deps.Config.Env,
		})
	})
	r.GET("/ready", func(c *gin.Context) {
		ctx := c.Request.Context()
		pgOK := postgresReady(deps, ctx)

		status := http.StatusOK
		if !pgOK {
			status = http.StatusServiceUnavailable
		}
		c.JSON(status, gin.H{"ready": pgOK, "postgres": pgOK})
	})

	api := r.Group("/api")
	v1 := api.Group("/v1")

	// --- Keycloak: идентичность (OIDC). Бэкенд валидирует токены по JWKS,
	// управляет учётками через Admin API; профили кешируются. ---
	kcAdmin := keycloak.NewAdmin(deps.Config.KeycloakURL, deps.Config.KeycloakRealm, deps.Config.KeycloakAdmin, deps.Config.KeycloakAdminPassword)
	verifier := keycloak.NewVerifier(deps.Config.KeycloakURL, deps.Config.KeycloakRealm, deps.Config.KeycloakClientID)
	profiles := profile.NewService(kcAdmin, deps.Logger)
	authMW := middleware.Auth(verifier, profiles)

	// --- Audit (журнал действий: операции, админ-действия) ---
	if deps.Postgres != nil {
		auditRepo := audit.NewRepository(deps.Postgres, deps.Logger)
		auditService := audit.NewService(auditRepo, deps.Logger)
		auditService.StartCleanup(context.Background(), deps.Config.AuditRetentionDays)
		v1.Use(audit.Middleware(auditService))
		audit.RegisterRoutes(v1, audit.NewHandler(auditService, deps.Logger), authMW)
	}

	// --- Realtime events (WebSocket, query-token auth) ---
	hub := deps.Realtime
	if hub == nil {
		hub = realtime.NewHub(deps.Logger)
	}
	realtimeHandler := realtime.NewHandler(hub, deps.Logger, verifier)
	v1.GET("/ws", realtimeHandler.Stream)

	// --- Auth (профиль по токену Keycloak + регистрация через Admin API) ---
	authHandler := auth.NewHandler(kcAdmin, profiles, deps.Logger, deps.Config.RegistrationEnabled)
	auth.RegisterRoutes(v1, authHandler, authMW)

	// --- Users (учётки Keycloak + каскад данных в Postgres) ---
	usersRepo := users.NewRepository(deps.Postgres, deps.Logger)
	usersService := users.NewService(usersRepo, kcAdmin, profiles, deps.Logger)
	usersHandler := users.NewHandler(usersService, deps.Logger)
	users.RegisterRoutes(v1, usersHandler, authMW)

	// --- Admin ---
	adminRepo := admin.NewRepository(deps.Postgres, deps.Logger)
	adminService := deps.AdminService
	if adminService == nil {
		adminService = admin.NewService(adminRepo, deps.Queue, deps.Logger, deps.OpTracker, nil)
	}
	adminHandler := admin.NewHandler(adminService, deps.Logger)
	admin.RegisterRoutes(v1, adminHandler, authMW)

	// --- Servers ---
	serversRepo := servers.NewRepository(deps.Postgres, deps.Logger)
	serversService := servers.NewService(serversRepo, deps.Logger)
	serversHandler := servers.NewHandler(serversService, deps.Logger)
	servers.RegisterRoutes(v1, serversHandler, authMW)

	// --- Agents (worker heartbeats) ---
	agentsRepo := agents.NewRepository(deps.Postgres, deps.Logger)
	agentsService := agents.NewService(agentsRepo, deps.Logger)
	agentsHandler := agents.NewHandler(agentsService, deps.Logger)
	agents.RegisterRoutes(v1, agentsHandler, authMW, deps.Config.AgentToken)

	// --- Overview (cluster stats: суточные агрегаты heartbeat'ов из Postgres) ---
	var overviewRepo *overview.Repository
	if deps.Postgres != nil {
		overviewRepo = overview.NewRepository(deps.Postgres)
	}
	overviewHandler := overview.NewHandler(overviewRepo, deps.Logger)
	overview.RegisterRoutes(v1, overviewHandler, authMW)

	// --- Volumes ---
	volumesRepo := volumes.NewRepository(deps.Postgres, deps.Logger)
	volumesService := deps.VolumesService
	if volumesService == nil {
		volumesService = volumes.NewService(volumesRepo, deps.Queue, deps.Logger)
	}
	volumesHandler := volumes.NewHandler(volumesService, deps.Logger)
	volumes.RegisterRoutes(v1, volumesHandler, authMW)

	// --- Env configs ---
	envRepo := envconfigs.NewRepository(deps.Postgres, deps.Logger)
	envService := envconfigs.NewService(envRepo, deps.Logger)
	envHandler := envconfigs.NewHandler(envService, deps.Logger)
	envconfigs.RegisterRoutes(v1, envHandler, authMW)

	// --- Containers (docker-style run) ---
	// NOTE: must reuse the consumer's instance — checks live in its memory.
	containersService := deps.ContainersService
	if containersService == nil {
		containersService = containers.NewService(adminRepo, agentsRepo, volumesService, deps.Config.AgentToken, deps.Queue, deps.Logger, deps.OpTracker, containers.PortsPolicy{Min: deps.Config.PortsMin, Max: deps.Config.PortsMax}, hub)
	}
	containersHandler := containers.NewHandler(containersService, deps.Logger, verifier)
	containers.RegisterRoutes(v1, containersHandler, authMW)

	// --- Files (user folders on agents) ---
	filesService := files.NewService(deps.Queue, deps.Logger)
	filesHandler := files.NewHandler(filesService, deps.Logger)
	files.RegisterRoutes(v1, filesHandler, authMW)

	// --- Storage usage ---
	storageService := storage.NewService(agentsRepo, deps.Logger)
	storageHandler := storage.NewHandler(storageService, deps.Logger)
	storage.RegisterRoutes(v1, storageHandler, authMW)

	// --- Quotas ---
	quotasRepo := quotas.NewRepository(deps.Postgres, deps.Logger)
	quotasService := quotas.NewService(quotasRepo, profiles, deps.Logger, deps.Config.PortsMin, deps.Config.PortsMax)
	quotasHandler := quotas.NewHandler(quotasService, deps.Logger)
	quotas.RegisterRoutes(v1, quotasHandler, authMW)

	// --- Integrations (postgres/mongo + ollama и новые типы) ---
	integrationsRepo := integrations.NewRepository(deps.Postgres, deps.Logger)
	integrationsService := integrations.NewService(integrationsRepo, profiles, integrations.Settings{
		PostgresHost:     deps.Config.DBPostgresHost,
		PostgresPort:     deps.Config.DBPostgresPort,
		PostgresName:     deps.Config.DBPostgresName,
		PostgresAdminURL: deps.Config.DBPostgresAdminURL,
		MongoHost:        deps.Config.DBMongoHost,
		MongoPort:        deps.Config.DBMongoPort,
		MongoName:        deps.Config.DBMongoName,
		MongoAdminURL:    deps.Config.DBMongoAdminURL,
		OllamaHost:       deps.Config.OllamaHost,
		OllamaPort:       deps.Config.OllamaPort,
		OllamaURL:        deps.Config.OllamaURL,
		OllamaAPIKey:     deps.Config.OllamaAPIKey,
	}, deps.Logger)
	integrationsHandler := integrations.NewHandler(integrationsService, deps.Logger)
	integrations.RegisterRoutes(v1, integrationsHandler, authMW)

	// Каскадное удаление пользователя: снос контейнеров/томов/папок на воркерах,
	// учёток managed-БД и сессий Keycloak перед удалением записей в БД.
	usersService.SetCleaner(userCleaner{
		containers:   containersService,
		integrations: integrationsService,
		kc:           kcAdmin,
		logger:       deps.Logger,
	})

	// --- Balances ---
	balancesRepo := balances.NewRepository(deps.Postgres, deps.Logger)
	balancesService := deps.BalancesService
	if balancesService == nil {
		balancesService = balances.NewService(balancesRepo, deps.Logger)
	}
	balancesHandler := balances.NewHandler(balancesService, deps.Logger)
	balances.RegisterRoutes(v1, balancesHandler, authMW)

	// --- Deployment Requests ---
	deploymentRequestsRepo := deploymentrequests.NewRepository(deps.Postgres, deps.Logger)
	pricingRepo := pricing.NewRepository(deps.Postgres, deps.Logger)
	pricingService := deps.PricingService
	if pricingService == nil {
		pricingService = pricing.NewService(pricingRepo, deps.Logger)
	}
	deploymentRequestsService := deps.DeploymentRequestsService
	if deploymentRequestsService == nil {
		deploymentRequestsService = deploymentrequests.NewService(deploymentRequestsRepo, pricingRepo, containersService, balancesService, deps.Logger, hub)
	}
	deploymentRequestsHandler := deploymentrequests.NewHandler(deploymentRequestsService, deps.Logger, deps.Config.IsDevelopment())
	deploymentrequests.RegisterRoutes(v1, deploymentRequestsHandler, authMW)

	// --- Pricing ---
	pricingHandler := pricing.NewHandler(pricingService, deps.Logger)
	pricing.RegisterRoutes(v1, pricingHandler, authMW)

	// 404
	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"error": "route not found"})
	})

	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	r.GET("/swagger", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/swagger/index.html")
	})
	deps.Logger.Info("swagger ui enabled", zap.String("path", "/swagger/index.html"))

	return r
}
