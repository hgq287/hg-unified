package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/config"
	"github.com/hgq287/hg-unified/backend/internal/platform/cache"
	"github.com/hgq287/hg-unified/backend/internal/platform/logger"
	"github.com/hgq287/hg-unified/backend/internal/platform/postgres"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	"github.com/hgq287/hg-unified/backend/internal/platform/storage"
	"github.com/hgq287/hg-unified/backend/internal/platform/telemetry"
	pgrepo "github.com/hgq287/hg-unified/backend/internal/repository/postgres"
	grpctransport "github.com/hgq287/hg-unified/backend/internal/transport/grpc"
	httptransport "github.com/hgq287/hg-unified/backend/internal/transport/http"
	audituc "github.com/hgq287/hg-unified/backend/internal/usecase/audit"
	authuc "github.com/hgq287/hg-unified/backend/internal/usecase/auth"
	postuc "github.com/hgq287/hg-unified/backend/internal/usecase/post"
	teamuc "github.com/hgq287/hg-unified/backend/internal/usecase/team"
	uploaduc "github.com/hgq287/hg-unified/backend/internal/usecase/upload"
	useruc "github.com/hgq287/hg-unified/backend/internal/usecase/user"
	// +gen:feature-imports
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		panic(err)
	}

	log := logger.New(cfg.LogLevel, cfg.AppEnv)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownTracing, err := telemetry.InitTracing(ctx, cfg.OTELEnabled, cfg.OTELServiceName, cfg.OTELExporterOTLPEndpoint)
	if err != nil {
		log.Error("failed to initialize tracing", "error", err)
		os.Exit(1)
	}

	metrics := telemetry.NewMetrics()

	pool, err := postgres.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("failed to connect to postgres", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if cfg.AutoMigrate {
		if err := postgres.MigrateUp(ctx, pool); err != nil {
			log.Error("failed to run migrations", "error", err)
			os.Exit(1)
		}
		log.Info("database migrations are up to date")
	}

	var cacheStore cache.Store
	if cfg.RedisURL != "" {
		rs, err := cache.NewRedisStore(ctx, cfg.RedisURL)
		if err != nil {
			log.Error("failed to connect to redis", "error", err)
			os.Exit(1)
		}
		cacheStore = rs
		log.Info("connected to redis for caching and shared rate limiting")
	} else {
		cacheStore = cache.NewMemoryStore()
		log.Info("using in-memory cache and rate limiter (set REDIS_URL to share across instances)")
	}
	defer func() { _ = cacheStore.Close() }()

	jwtManager, err := security.NewJWTManagerFromPEM(
		cfg.JWTIssuer,
		cfg.JWTPrivateKeyPEM,
		cfg.JWTPrivateKeyFile,
		cfg.JWTPublicKeyPEM,
		cfg.JWTPublicKeyFile,
		cfg.AccessTokenTTL,
	)
	if err != nil {
		log.Error("failed to initialize jwt keys", "error", err)
		os.Exit(1)
	}

	userRepo := pgrepo.NewUserRepository(pool)
	postRepo := pgrepo.NewPostRepository(pool)
	oauthRepo := pgrepo.NewOAuthRepository(pool)
	tokenRepo := pgrepo.NewRefreshTokenRepository(pool)
	auditRepo := pgrepo.NewAuditLogRepository(pool)
	jobRepo := pgrepo.NewJobRepository(pool)
	authTokenRepo := pgrepo.NewAuthTokenRepository(pool)
	identityRepo := pgrepo.NewUserIdentityRepository(pool)
	teamRepo := pgrepo.NewTeamRepository(pool)
	fileRepo := pgrepo.NewFileRepository(pool)

	var storageDriver storage.Driver
	var mockStorageHandler http.Handler
	if cfg.S3Endpoint != "" {
		drv, s3Err := storage.NewS3Driver(storage.S3Config{
			Endpoint:       cfg.S3Endpoint,
			PublicEndpoint: cfg.S3PublicEndpoint,
			Region:         cfg.S3Region,
			Bucket:         cfg.S3Bucket,
			AccessKey:      cfg.S3AccessKey,
			SecretKey:      cfg.S3SecretKey,
			UsePathStyle:   cfg.S3UsePathStyle,
		})
		if s3Err != nil {
			log.Error("failed to initialize S3 storage", "error", s3Err)
			os.Exit(1)
		}
		storageDriver = drv
	} else {
		memDrv := storage.NewMemoryDriver(strings.TrimRight(cfg.AppAPIURL, "/"))
		storageDriver = memDrv
		mockStorageHandler = memDrv
		log.Warn("S3_ENDPOINT is empty; using in-memory storage mounted at /mock-storage")
	}

	auditSvc := audituc.NewService(auditRepo, log)
	teamSvc := teamuc.NewService(teamRepo, userRepo).WithAudit(auditSvc).WithJobs(jobRepo)
	uploadSvc := uploaduc.NewService(fileRepo, storageDriver).WithAudit(auditSvc)
	authSvc := authuc.NewService(userRepo, tokenRepo, oauthRepo, jwtManager, cfg.RefreshTokenTTL).
		WithAudit(auditSvc).
		WithJobs(jobRepo).
		WithAuthTokens(authTokenRepo).
		WithIdentities(identityRepo).
		WithTeams(teamSvc).
		WithUploads(uploadSvc).
		WithRequireEmailVerification(cfg.RequireEmailVerification)
	if cfg.GoogleClientID != "" && cfg.GoogleClientSecret != "" {
		authSvc.WithSocialProvider(authuc.NewGoogleProvider(cfg.GoogleClientID, cfg.GoogleClientSecret))
	}
	if cfg.GitHubClientID != "" && cfg.GitHubClientSecret != "" {
		authSvc.WithSocialProvider(authuc.NewGitHubProvider(cfg.GitHubClientID, cfg.GitHubClientSecret))
	}
	userSvc := useruc.NewService(userRepo).WithAudit(auditSvc).WithUploads(uploadSvc)
	postSvc := postuc.NewService(postRepo).WithAudit(auditSvc).WithCache(cacheStore)
	// +gen:feature-api-wiring

	router := httptransport.NewRouter(httptransport.RouterOptions{
		Logger:             log,
		JWT:                jwtManager,
		AuthService:        authSvc,
		UserService:        userSvc,
		PostService:        postSvc,
		AuditService:       auditSvc,
		TeamService:        teamSvc,
		UploadService:      uploadSvc,
		MockStorage:        mockStorageHandler,
		// +gen:feature-router-wire
		CacheStore:         cacheStore,
		Metrics:            metrics,
		ReadyCheck:         func(c context.Context) error { return pool.Ping(c) },
		AllowedOrigins:     cfg.CORSAllowedOrigins,
		TrustedProxies:     cfg.TrustedProxies,
		RateLimitPerMinute:     cfg.RateLimitPerMinute,
		AuthRateLimitPerMinute: cfg.AuthRateLimitPerMinute,
		AppWebURL:              cfg.AppWebURL,
		AppAPIURL:              cfg.AppAPIURL,
		MockMode:           false,
		OpenAPIPath:        cfg.OpenAPIPath,
		EnableDocs:         cfg.EnableDocs,
		CookieSecure:       cfg.AppEnv == "production",
		RefreshTokenTTL:    cfg.RefreshTokenTTL,
	})

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr(),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	grpcServer := grpctransport.NewServer(jwtManager, postSvc, teamSvc)
	grpcLis, err := net.Listen("tcp", cfg.GRPCAddr())
	if err != nil {
		log.Error("failed to listen for grpc", "addr", cfg.GRPCAddr(), "error", err)
		os.Exit(1)
	}

	errCh := make(chan error, 2)
	go func() {
		log.Info("http server listening", "addr", cfg.HTTPAddr())
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	go func() {
		log.Info("grpc server listening", "addr", cfg.GRPCAddr())
		if err := grpcServer.Serve(grpcLis); err != nil {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		log.Info("shutting down servers")
	case err := <-errCh:
		log.Error("server error", "error", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	grpcServer.GracefulStop()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Error("http shutdown error", "error", err)
	}
	if err := shutdownTracing(shutdownCtx); err != nil {
		log.Error("tracing shutdown error", "error", err)
	}
}
