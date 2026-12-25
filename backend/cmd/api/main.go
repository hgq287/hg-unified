package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/config"
	"github.com/hgq287/hg-unified/backend/internal/platform/logger"
	"github.com/hgq287/hg-unified/backend/internal/platform/postgres"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	pgrepo "github.com/hgq287/hg-unified/backend/internal/repository/postgres"
	grpctransport "github.com/hgq287/hg-unified/backend/internal/transport/grpc"
	httptransport "github.com/hgq287/hg-unified/backend/internal/transport/http"
	authuc "github.com/hgq287/hg-unified/backend/internal/usecase/auth"
	postuc "github.com/hgq287/hg-unified/backend/internal/usecase/post"
	useruc "github.com/hgq287/hg-unified/backend/internal/usecase/user"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		panic(err)
	}

	log := logger.New(cfg.LogLevel, cfg.AppEnv)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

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

	authSvc := authuc.NewService(userRepo, tokenRepo, oauthRepo, jwtManager, cfg.RefreshTokenTTL)
	userSvc := useruc.NewService(userRepo)
	postSvc := postuc.NewService(postRepo)

	router := httptransport.NewRouter(httptransport.RouterOptions{
		Logger:             log,
		JWT:                jwtManager,
		AuthService:        authSvc,
		UserService:        userSvc,
		PostService:        postSvc,
		ReadyCheck:         func(c context.Context) error { return pool.Ping(c) },
		AllowedOrigins:     cfg.CORSAllowedOrigins,
		RateLimitPerMinute: cfg.RateLimitPerMinute,
		MockMode:           false,
		OpenAPIPath:        cfg.OpenAPIPath,
	})

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr(),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	grpcServer := grpctransport.NewServer(jwtManager, postSvc)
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
}
