package httptransport

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/cache"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	"github.com/hgq287/hg-unified/backend/internal/platform/telemetry"
	audituc "github.com/hgq287/hg-unified/backend/internal/usecase/audit"
	authuc "github.com/hgq287/hg-unified/backend/internal/usecase/auth"
	postuc "github.com/hgq287/hg-unified/backend/internal/usecase/post"
	useruc "github.com/hgq287/hg-unified/backend/internal/usecase/user"
	// +gen:feature-imports
)

// RouterOptions wires dependencies and middleware settings into the HTTP router.
type RouterOptions struct {
	Logger             *slog.Logger
	JWT                *security.JWTManager
	AuthService        *authuc.Service
	UserService        *useruc.Service
	PostService        *postuc.Service
	AuditService       *audituc.Service
	// +gen:feature-router-options
	CacheStore         cache.Store
	Metrics            *telemetry.Metrics
	ReadyCheck         ReadinessCheck
	AllowedOrigins     []string
	TrustedProxies     []string
	RateLimitPerMinute int
	MockMode           bool
	OpenAPIPath        string
	EnableDocs         bool
	CookieSecure       bool
	RefreshTokenTTL    time.Duration
}

// NewRouter builds the HTTP handler shared by both cmd/api and cmd/mock.
func NewRouter(opts RouterOptions) http.Handler {
	mode := "real"
	if opts.MockMode {
		mode = "mock"
	}

	metrics := opts.Metrics
	if metrics == nil {
		metrics = telemetry.NewMetrics()
	}

	trusted := parseTrustedProxies(opts.TrustedProxies)

	h := &handlers{
		auth:        opts.AuthService,
		users:       opts.UserService,
		posts:       opts.PostService,
		audit:       opts.AuditService,
		// +gen:feature-handlers-init
		readyCheck:  opts.ReadyCheck,
		mode:        mode,
		openAPIPath:    opts.OpenAPIPath,
		cookieSecure:   opts.CookieSecure,
		refreshTTL:     opts.RefreshTokenTTL,
		allowedOrigins: opts.AllowedOrigins,
	}

	mux := http.NewServeMux()

	// Health, metrics, and docs
	mux.HandleFunc("GET /healthz", h.healthz)
	mux.HandleFunc("GET /readyz", h.readyz)
	mux.Handle("GET /metrics", metrics.Handler())
	if opts.EnableDocs {
		mux.HandleFunc("GET /docs", h.serveDocs)
		mux.HandleFunc("GET /openapi.yaml", h.serveOpenAPI)
	}

	// Auth
	mux.HandleFunc("POST /v1/auth/signup", h.signUp)
	mux.HandleFunc("POST /v1/auth/signin", h.signIn)
	mux.HandleFunc("POST /v1/auth/refresh", h.refresh)
	mux.HandleFunc("POST /v1/auth/signout", h.signOut)

	// OAuth2
	mux.HandleFunc("GET /v1/oauth/authorize", requireAuth(opts.JWT, h.oauthAuthorize))
	mux.HandleFunc("POST /v1/oauth/token", h.oauthToken)

	// Users
	mux.HandleFunc("GET /v1/users/me", requireAuth(opts.JWT, h.getMe))
	mux.HandleFunc("PUT /v1/users/me", requireAuth(opts.JWT, h.updateMe))

	// Posts
	mux.HandleFunc("GET /v1/posts", h.listPosts)
	mux.HandleFunc("GET /v1/posts/mine", requireAuth(opts.JWT, h.listMyPosts))
	mux.HandleFunc("POST /v1/posts", requireAuth(opts.JWT, h.createPost))
	mux.HandleFunc("GET /v1/posts/{id}", optionalAuth(opts.JWT, h.getPost))
	mux.HandleFunc("PUT /v1/posts/{id}", requireAuth(opts.JWT, h.updatePost))
	mux.HandleFunc("DELETE /v1/posts/{id}", requireAuth(opts.JWT, h.deletePost))

	// Admin (RBAC: live admin role checked against database)
	mux.HandleFunc("GET /v1/admin/users", requireAuth(opts.JWT, RequireRole(opts.UserService, h.adminListUsers, domain.RoleAdmin)))
	mux.HandleFunc("PATCH /v1/admin/users/{id}/role", requireAuth(opts.JWT, RequireRole(opts.UserService, h.adminUpdateUserRole, domain.RoleAdmin)))
	mux.HandleFunc("GET /v1/admin/audit-logs", requireAuth(opts.JWT, RequireRole(opts.UserService, h.adminListAuditLogs, domain.RoleAdmin)))

	// +gen:feature-routes

	// JSON fallback for unknown paths
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, apperr.NotFound("Endpoint not found."))
	})

	var handler http.Handler = mux
	if opts.MockMode {
		handler = mockControlMiddleware(handler)
	}
	handler = rateLimitMiddleware(opts.RateLimitPerMinute, opts.CacheStore, trusted)(handler)
	handler = corsMiddleware(opts.AllowedOrigins)(handler)
	handler = securityHeadersMiddleware(handler)
	handler = metricsMiddleware(metrics)(handler)
	if opts.Logger != nil {
		handler = loggingMiddleware(opts.Logger)(handler)
		handler = recoverMiddleware(opts.Logger)(handler)
	}
	handler = tracingMiddleware(handler)
	handler = requestIDMiddleware(trusted)(handler)
	return handler
}
