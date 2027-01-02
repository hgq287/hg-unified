package httptransport

import (
	"log/slog"
	"crypto/rand"
	"net/http"
	"strings"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/cache"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	"github.com/hgq287/hg-unified/backend/internal/platform/telemetry"
	audituc "github.com/hgq287/hg-unified/backend/internal/usecase/audit"
	authuc "github.com/hgq287/hg-unified/backend/internal/usecase/auth"
	postuc "github.com/hgq287/hg-unified/backend/internal/usecase/post"
	teamuc "github.com/hgq287/hg-unified/backend/internal/usecase/team"
	uploaduc "github.com/hgq287/hg-unified/backend/internal/usecase/upload"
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
	TeamService        *teamuc.Service
	UploadService      *uploaduc.Service
	// +gen:feature-router-options
	CacheStore         cache.Store
	Metrics            *telemetry.Metrics
	ReadyCheck         ReadinessCheck
	AllowedOrigins     []string
	TrustedProxies     []string
	RateLimitPerMinute     int
	AuthRateLimitPerMinute int
	MockMode           bool
	OpenAPIPath        string
	EnableDocs         bool
	CookieSecure       bool
	RefreshTokenTTL    time.Duration
	AppWebURL          string
	AppAPIURL          string
	MockOutbox         func() []domain.Job
	MockStorage        http.Handler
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
	oauthSecret := make([]byte, 32)
	_, _ = rand.Read(oauthSecret)
	authStore := opts.CacheStore
	if authStore == nil {
		authStore = cache.NewMemoryStore()
	}
	authLimit := opts.AuthRateLimitPerMinute

	h := &handlers{
		auth:        opts.AuthService,
		users:       opts.UserService,
		posts:       opts.PostService,
		audit:       opts.AuditService,
		teams:       opts.TeamService,
		uploads:     opts.UploadService,
		// +gen:feature-handlers-init
		readyCheck:  opts.ReadyCheck,
		mode:        mode,
		openAPIPath:    opts.OpenAPIPath,
		cookieSecure:   opts.CookieSecure,
		refreshTTL:     opts.RefreshTokenTTL,
		allowedOrigins:    opts.AllowedOrigins,
		appWebURL:         strings.TrimRight(opts.AppWebURL, "/"),
		appAPIURL:         strings.TrimRight(opts.AppAPIURL, "/"),
		oauthCookieSecret: oauthSecret,
		mockOutbox:        opts.MockOutbox,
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

	// Auth (with tighter per-IP rate limits on sensitive endpoints)
	mux.HandleFunc("POST /v1/auth/signup", routeRateLimit("rl:auth", authLimit, authStore, trusted, h.signUp))
	mux.HandleFunc("POST /v1/auth/signin", routeRateLimit("rl:auth", authLimit, authStore, trusted, h.signIn))
	mux.HandleFunc("POST /v1/auth/refresh", h.refresh)
	mux.HandleFunc("POST /v1/auth/signout", h.signOut)
	mux.HandleFunc("POST /v1/auth/password/forgot", routeRateLimit("rl:auth", authLimit, authStore, trusted, h.forgotPassword))
	mux.HandleFunc("POST /v1/auth/password/reset", routeRateLimit("rl:auth", authLimit, authStore, trusted, h.resetPassword))
	mux.HandleFunc("POST /v1/auth/email/verify", routeRateLimit("rl:auth", authLimit, authStore, trusted, h.verifyEmail))
	mux.HandleFunc("POST /v1/auth/email/resend", routeRateLimit("rl:auth", authLimit, authStore, trusted, requireAuth(opts.JWT, h.resendVerificationEmail)))
	mux.HandleFunc("GET /v1/auth/providers", h.listAuthProviders)
	mux.HandleFunc("GET /v1/auth/oauth/{provider}/start", h.socialAuthStart)
	mux.HandleFunc("GET /v1/auth/oauth/{provider}/callback", h.socialAuthCallback)
	mux.HandleFunc("GET /v1/auth/sessions", requireAuth(opts.JWT, h.listSessions))
	mux.HandleFunc("DELETE /v1/auth/sessions/{id}", requireAuth(opts.JWT, h.revokeSession))
	mux.HandleFunc("POST /v1/auth/sessions/revoke-others", requireAuth(opts.JWT, h.revokeOtherSessions))

	if opts.MockMode && opts.MockOutbox != nil {
		mux.HandleFunc("GET /v1/mock/outbox", h.listMockOutbox)
	}
	if opts.MockStorage != nil {
		mux.Handle("/mock-storage/", opts.MockStorage)
	}

	// OAuth2
	mux.HandleFunc("GET /v1/oauth/authorize", requireAuth(opts.JWT, h.oauthAuthorize))
	mux.HandleFunc("POST /v1/oauth/token", h.oauthToken)

	// Users
	mux.HandleFunc("GET /v1/users/me", requireAuth(opts.JWT, h.getMe))
	mux.HandleFunc("PUT /v1/users/me", requireAuth(opts.JWT, h.updateMe))
	mux.HandleFunc("PATCH /v1/users/me/avatar", requireAuth(opts.JWT, h.setMyAvatar))
	mux.HandleFunc("DELETE /v1/users/me/avatar", requireAuth(opts.JWT, h.removeMyAvatar))

	// Teams, members, and invites
	mux.HandleFunc("GET /v1/teams", requireAuth(opts.JWT, h.listTeams))
	mux.HandleFunc("POST /v1/teams", requireAuth(opts.JWT, h.createTeam))
	mux.HandleFunc("GET /v1/teams/{id}", requireAuth(opts.JWT, h.getTeam))
	mux.HandleFunc("PATCH /v1/teams/{id}", requireAuth(opts.JWT, h.updateTeam))
	mux.HandleFunc("DELETE /v1/teams/{id}", requireAuth(opts.JWT, h.deleteTeam))
	mux.HandleFunc("GET /v1/teams/{id}/members", requireAuth(opts.JWT, h.listTeamMembers))
	mux.HandleFunc("PATCH /v1/teams/{id}/members/{userId}", requireAuth(opts.JWT, h.updateTeamMemberRole))
	mux.HandleFunc("DELETE /v1/teams/{id}/members/{userId}", requireAuth(opts.JWT, h.removeTeamMember))
	mux.HandleFunc("POST /v1/teams/{id}/leave", requireAuth(opts.JWT, h.leaveTeam))
	mux.HandleFunc("GET /v1/teams/{id}/invites", requireAuth(opts.JWT, h.listTeamInvites))
	mux.HandleFunc("POST /v1/teams/{id}/invites", routeRateLimit("rl:invite", authLimit, authStore, trusted, requireAuth(opts.JWT, h.createTeamInvite)))
	mux.HandleFunc("DELETE /v1/teams/{id}/invites/{inviteId}", requireAuth(opts.JWT, h.revokeTeamInvite))
	mux.HandleFunc("POST /v1/invites/accept", requireAuth(opts.JWT, h.acceptTeamInvite))

	// File uploads (team scoped)
	mux.HandleFunc("POST /v1/uploads", requireAuth(opts.JWT, requireTeam(opts.TeamService, h.startUpload)))
	mux.HandleFunc("POST /v1/uploads/{id}/complete", requireAuth(opts.JWT, requireTeam(opts.TeamService, h.completeUpload)))
	mux.HandleFunc("GET /v1/files/{id}", requireAuth(opts.JWT, requireTeam(opts.TeamService, h.getFileDownload)))

	// Posts (mutations and mine are scoped to the active team)
	mux.HandleFunc("GET /v1/posts", h.listPosts)
	mux.HandleFunc("GET /v1/posts/mine", requireAuth(opts.JWT, requireTeam(opts.TeamService, h.listMyPosts)))
	mux.HandleFunc("POST /v1/posts", requireAuth(opts.JWT, requireTeam(opts.TeamService, h.createPost)))
	mux.HandleFunc("GET /v1/posts/{id}", optionalAuth(opts.JWT, optionalTeam(opts.TeamService, h.getPost)))
	mux.HandleFunc("PUT /v1/posts/{id}", requireAuth(opts.JWT, requireTeam(opts.TeamService, h.updatePost)))
	mux.HandleFunc("DELETE /v1/posts/{id}", requireAuth(opts.JWT, requireTeam(opts.TeamService, h.deletePost)))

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
