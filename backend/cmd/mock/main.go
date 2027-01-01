package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/platform/cache"
	"github.com/hgq287/hg-unified/backend/internal/platform/logger"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	"github.com/hgq287/hg-unified/backend/internal/platform/storage"
	"github.com/hgq287/hg-unified/backend/internal/platform/telemetry"
	"github.com/hgq287/hg-unified/backend/internal/repository/memory"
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
	port := envOr("PORT", "8081")
	grpcPort := envOr("GRPC_PORT", "50052")
	openAPIPath := envOr("OPENAPI_SPEC_PATH", envOr("OPENAPI_PATH", "../contracts/openapi.yaml"))
	enableDocs := envBool("ENABLE_DOCS", true)
	origins := strings.Split(envOr("CORS_ALLOWED_ORIGINS", "http://localhost:5173,http://localhost:3000"), ",")

	log := logger.New("info", "development")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownTracing, err := telemetry.InitTracing(ctx, true, "hg-unified-mock", "")
	if err != nil {
		log.Error("failed to initialize mock tracing", "error", err)
		os.Exit(1)
	}

	metrics := telemetry.NewMetrics()
	cacheStore := cache.NewMemoryStore()
	defer func() { _ = cacheStore.Close() }()

	// Ephemeral RSA keys mean you can run the mock backend with zero key setup.
	jwtManager, err := security.NewEphemeralJWTManager("hg-unified-mock", 30*time.Minute)
	if err != nil {
		log.Error("failed to generate mock jwt keys", "error", err)
		os.Exit(1)
	}

	store, err := memory.NewSeededStore()
	if err != nil {
		log.Error("failed to seed mock store", "error", err)
		os.Exit(1)
	}

	appAPIURL := envOr("APP_API_URL", "http://127.0.0.1:"+port)
	memStorage := storage.NewMemoryDriver(strings.TrimRight(appAPIURL, "/"))
	auditSvc := audituc.NewService(store.AuditRepo(), log)
	teamSvc := teamuc.NewService(store.TeamRepo(), store).WithAudit(auditSvc).WithJobs(store.JobRepo())
	uploadSvc := uploaduc.NewService(store.FileRepo(), memStorage).WithAudit(auditSvc)
	authSvc := authuc.NewService(store, store.TokenRepo(), store.OAuthRepo(), jwtManager, 7*24*time.Hour).
		WithAudit(auditSvc).
		WithJobs(store.JobRepo()).
		WithAuthTokens(store.AuthTokenRepo()).
		WithIdentities(store.IdentityRepo()).
		WithTeams(teamSvc).
		WithUploads(uploadSvc).
		WithSocialProvider(authuc.NewMockSocialProvider("google")).
		WithSocialProvider(authuc.NewMockSocialProvider("github"))
	userSvc := useruc.NewService(store).WithAudit(auditSvc).WithUploads(uploadSvc)
	postSvc := postuc.NewService(store.PostRepo()).WithAudit(auditSvc).WithCache(cacheStore)
	// +gen:feature-mock-wiring

	router := httptransport.NewRouter(httptransport.RouterOptions{
		Logger:             log,
		JWT:                jwtManager,
		AuthService:        authSvc,
		UserService:        userSvc,
		PostService:        postSvc,
		AuditService:       auditSvc,
		TeamService:        teamSvc,
		UploadService:      uploadSvc,
		// +gen:feature-router-wire
		CacheStore:         cacheStore,
		Metrics:            metrics,
		AllowedOrigins:     origins,
		TrustedProxies:     splitCSV(os.Getenv("TRUSTED_PROXIES")),
		RateLimitPerMinute: 600,
		MockMode:           true,
		OpenAPIPath:        openAPIPath,
		EnableDocs:             enableDocs,
		CookieSecure:           false,
		RefreshTokenTTL:        7 * 24 * time.Hour,
		AuthRateLimitPerMinute: 60,
		AppWebURL:              envOr("APP_WEB_URL", "http://localhost:5173"),
		AppAPIURL:              appAPIURL,
		MockOutbox:             store.ListJobs,
		MockStorage:            memStorage,
	})

	httpServer := &http.Server{
		Addr:              ":" + port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	grpcServer := grpctransport.NewServer(jwtManager, postSvc, teamSvc)
	grpcLis, err := net.Listen("tcp", ":"+grpcPort)
	if err != nil {
		log.Error("failed to listen for mock grpc", "port", grpcPort, "error", err)
		os.Exit(1)
	}

	fmt.Printf("\nLocal fake Go backend is running (in-memory, remembers changes until stopped)\n")
	fmt.Printf("  HTTP:    http://localhost:%s\n", port)
	if enableDocs {
		fmt.Printf("  Docs:    http://localhost:%s/docs\n", port)
	}
	fmt.Printf("  Metrics: http://localhost:%s/metrics\n", port)
	fmt.Printf("  gRPC:    localhost:%s\n", grpcPort)
	fmt.Printf("  Admin login:  %s / %s (role: admin)\n", memory.AdminUserEmail, memory.AdminUserPassword)
	fmt.Printf("  Member login: %s / %s (role: member)\n", memory.DemoUserEmail, memory.DemoUserPassword)
	fmt.Printf("  Second login: %s / %s (role: member)\n", memory.SecondUserEmail, memory.SecondUserPass)
	fmt.Printf("  OAuth client: %s / %s\n\n", memory.DemoClientID, memory.DemoClientSecret)

	errCh := make(chan error, 2)
	go func() {
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	go func() {
		if err := grpcServer.Serve(grpcLis); err != nil {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		log.Info("stopping mock server")
	case err := <-errCh:
		log.Error("mock server error", "error", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	grpcServer.GracefulStop()
	_ = httpServer.Shutdown(shutdownCtx)
	_ = shutdownTracing(shutdownCtx)
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
