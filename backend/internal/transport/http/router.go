package httptransport

import (
	"log/slog"
	"net/http"

	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	authuc "github.com/hgq287/hg-unified/backend/internal/usecase/auth"
	postuc "github.com/hgq287/hg-unified/backend/internal/usecase/post"
	useruc "github.com/hgq287/hg-unified/backend/internal/usecase/user"
)

// RouterOptions wires dependencies and middleware settings into the HTTP router.
type RouterOptions struct {
	Logger             *slog.Logger
	JWT                *security.JWTManager
	AuthService        *authuc.Service
	UserService        *useruc.Service
	PostService        *postuc.Service
	ReadyCheck         ReadinessCheck
	AllowedOrigins     []string
	RateLimitPerMinute int
	MockMode           bool
	OpenAPIPath        string
}

// NewRouter builds the HTTP handler shared by both cmd/api and cmd/mock.
func NewRouter(opts RouterOptions) http.Handler {
	mode := "real"
	if opts.MockMode {
		mode = "mock"
	}

	h := &handlers{
		auth:        opts.AuthService,
		users:       opts.UserService,
		posts:       opts.PostService,
		readyCheck:  opts.ReadyCheck,
		mode:        mode,
		openAPIPath: opts.OpenAPIPath,
	}

	mux := http.NewServeMux()

	// Health & docs
	mux.HandleFunc("GET /healthz", h.healthz)
	mux.HandleFunc("GET /readyz", h.readyz)
	mux.HandleFunc("GET /openapi.yaml", h.serveOpenAPI)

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
	mux.HandleFunc("POST /v1/posts", requireAuth(opts.JWT, h.createPost))
	mux.HandleFunc("GET /v1/posts/{id}", h.getPost)
	mux.HandleFunc("PUT /v1/posts/{id}", requireAuth(opts.JWT, h.updatePost))
	mux.HandleFunc("DELETE /v1/posts/{id}", requireAuth(opts.JWT, h.deletePost))

	// JSON fallback for unknown paths
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, apperr.NotFound("Endpoint not found."))
	})

	var handler http.Handler = mux
	if opts.MockMode {
		handler = mockControlMiddleware(handler)
	}
	handler = rateLimitMiddleware(opts.RateLimitPerMinute)(handler)
	handler = corsMiddleware(opts.AllowedOrigins)(handler)
	handler = securityHeadersMiddleware(handler)
	if opts.Logger != nil {
		handler = loggingMiddleware(opts.Logger)(handler)
		handler = recoverMiddleware(opts.Logger)(handler)
	}
	handler = requestIDMiddleware(handler)
	return handler
}
