package httptransport

import (
	"context"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hgq287/hg-unified/backend/internal/config"
	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/cache"
	"github.com/hgq287/hg-unified/backend/internal/platform/reqmeta"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	"github.com/hgq287/hg-unified/backend/internal/platform/telemetry"
	teamuc "github.com/hgq287/hg-unified/backend/internal/usecase/team"
	useruc "github.com/hgq287/hg-unified/backend/internal/usecase/user"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type ctxKey string

const (
	ctxKeyRequestID ctxKey = "request_id"
	ctxKeyUserID    ctxKey = "user_id"
	ctxKeyUserRole  ctxKey = "user_role"
	ctxKeySessionID ctxKey = "session_id"
	ctxKeyTeamID    ctxKey = "team_id"
	ctxKeyTeamRole  ctxKey = "team_role"
)

// RequestIDFromContext returns the request ID stored by requestIDMiddleware.
func RequestIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyRequestID).(string); ok {
		return v
	}
	return reqmeta.RequestID(ctx)
}

// UserIDFromContext returns the authenticated user ID stored by requireAuth or optionalAuth.
func UserIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyUserID).(string); ok {
		return v
	}
	return ""
}

// UserRoleFromContext returns the authenticated user's role stored by requireAuth or optionalAuth.
func UserRoleFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyUserRole).(string); ok && v != "" {
		return v
	}
	return domain.RoleMember
}

// TeamScopeFromContext returns the verified active TeamScope stored by requireTeam or optionalTeam.
func TeamScopeFromContext(ctx context.Context) domain.TeamScope {
	if v, ok := ctx.Value(ctxKeyTeamID).(string); ok && v != "" {
		return domain.MustTeamScope(v)
	}
	return domain.TeamScope{}
}

// TeamRoleFromContext returns the caller's role in the active team.
func TeamRoleFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyTeamRole).(string); ok {
		return v
	}
	return ""
}

// SessionIDFromContext returns the current session family ID stored by requireAuth.
func SessionIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeySessionID).(string); ok {
		return v
	}
	return ""
}

func parseTrustedProxies(entries []string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(entries))
	for _, entry := range entries {
		if p, err := config.ParseProxyPrefix(entry); err == nil {
			out = append(out, p)
		}
	}
	return out
}

func isTrustedIP(addr netip.Addr, trusted []netip.Prefix) bool {
	if !addr.IsValid() {
		return false
	}
	addr = addr.Unmap()
	for _, p := range trusted {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func requestIDMiddleware(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := strings.TrimSpace(r.Header.Get("X-Request-Id"))
			if id == "" {
				id = uuid.NewString()
			}
			w.Header().Set("X-Request-Id", id)
			ctx := context.WithValue(r.Context(), ctxKeyRequestID, id)
			ctx = reqmeta.WithMetadata(ctx, reqmeta.Metadata{
				RequestID: id,
				IPAddress: clientIP(r, trusted),
				UserAgent: r.UserAgent(),
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func tracingMiddleware(next http.Handler) http.Handler {
	tracer := otel.Tracer("hg-unified/http")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))
		ctx, span := tracer.Start(ctx, r.Method+" "+r.URL.Path,
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(
				attribute.String("http.method", r.Method),
				attribute.String("http.target", r.URL.Path),
			),
		)
		defer span.End()

		if traceID := telemetry.TraceIDFromContext(ctx); traceID != "" {
			w.Header().Set("X-Trace-Id", traceID)
		}

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r.WithContext(ctx))
		span.SetAttributes(attribute.Int("http.status_code", rec.status))
	})
}

func metricsMiddleware(metrics *telemetry.Metrics) func(http.Handler) http.Handler {
	if metrics == nil {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			metrics.IncInFlight()
			defer metrics.DecInFlight()

			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)

			route := r.Pattern
			if route == "" {
				route = r.URL.Path
			}
			metrics.ObserveHTTP(r.Method, route, rec.status, time.Since(start))
		})
	}
}

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.URL.Path == "/docs" {
			// Allow Scalar API Reference assets on the interactive docs page only.
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net; style-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net; font-src 'self' data: https://cdn.jsdelivr.net; img-src 'self' data: https:; connect-src 'self'")
		} else {
			w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		}
		next.ServeHTTP(w, r)
	})
}

func corsMiddleware(allowedOrigins []string) func(http.Handler) http.Handler {
	allowAll := slices.Contains(allowedOrigins, "*")
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && (allowAll || slices.Contains(allowedOrigins, origin)) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-CSRF-Token, X-Team-ID, X-Request-Id, X-Mock-Status, X-Mock-Delay-Ms, traceparent, tracestate")
				w.Header().Set("Access-Control-Expose-Headers", "X-Request-Id, X-Trace-Id, X-RateLimit-Remaining")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func loggingMiddleware(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)
			log.Info("http request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"duration_ms", time.Since(start).Milliseconds(),
				"request_id", RequestIDFromContext(r.Context()),
				"trace_id", telemetry.TraceIDFromContext(r.Context()),
			)
		})
	}
}

func recoverMiddleware(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					log.Error("panic recovered",
						"panic", rec,
						"request_id", RequestIDFromContext(r.Context()),
						"trace_id", telemetry.TraceIDFromContext(r.Context()),
					)
					writeError(w, r, apperr.Internal("Something went wrong on the server.", nil))
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

func rateLimitMiddleware(limitPerMinute int, store cache.Store, trusted []netip.Prefix) func(http.Handler) http.Handler {
	if limitPerMinute <= 0 {
		return func(next http.Handler) http.Handler { return next }
	}
	if store == nil {
		store = cache.NewMemoryStore()
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := clientIP(r, trusted)
			allowed, remaining, retryAfter, err := store.AllowRateLimit(r.Context(), "rl:ip:"+ip, limitPerMinute, time.Minute)
			if err != nil {
				// Fail open on cache or Redis errors so a cache outage does not block API traffic.
				next.ServeHTTP(w, r)
				return
			}

			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
			if !allowed {
				secs := int(math.Ceil(retryAfter.Seconds()))
				if secs < 1 {
					secs = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(secs))
				writeJSON(w, http.StatusTooManyRequests, errorEnvelope{
					Error: errorBody{
						Code:      "rate_limited",
						Message:   "Too many requests. Please wait a moment and try again.",
						RequestID: RequestIDFromContext(r.Context()),
					},
				})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// clientIP returns the caller's IP address.
// Forwarded headers (X-Forwarded-For and X-Real-IP) are trusted only when the direct peer IP is in trusted.
func clientIP(r *http.Request, trusted []netip.Prefix) string {
	remote := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(remote); err == nil && host != "" {
		remote = host
	}
	remoteAddr, err := netip.ParseAddr(remote)
	if err != nil || len(trusted) == 0 || !isTrustedIP(remoteAddr, trusted) {
		return remote
	}

	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		// Walk from right to left so a client cannot spoof the leftmost entry.
		for i := len(parts) - 1; i >= 0; i-- {
			candidate := strings.TrimSpace(parts[i])
			addr, parseErr := netip.ParseAddr(candidate)
			if parseErr != nil {
				continue
			}
			if !isTrustedIP(addr, trusted) {
				return addr.Unmap().String()
			}
		}
		if first := strings.TrimSpace(parts[0]); first != "" {
			if addr, parseErr := netip.ParseAddr(first); parseErr == nil {
				return addr.Unmap().String()
			}
		}
	}

	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if addr, parseErr := netip.ParseAddr(xri); parseErr == nil {
			return addr.Unmap().String()
		}
	}

	return remoteAddr.Unmap().String()
}

func requireAuth(jwt *security.JWTManager, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		if !strings.HasPrefix(authHeader, "Bearer ") {
			writeError(w, r, apperr.Unauthorized("Missing Bearer access token."))
			return
		}
		rawToken := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		claims, err := jwt.VerifyAccessToken(rawToken)
		if err != nil {
			writeError(w, r, apperr.Unauthorized("Access token is invalid or expired."))
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeyUserID, claims.Subject)
		ctx = context.WithValue(ctx, ctxKeyUserRole, claims.Role)
		ctx = context.WithValue(ctx, ctxKeySessionID, claims.SessionID)
		next(w, r.WithContext(ctx))
	}
}

// optionalAuth attaches user claims when a valid Bearer token is present, and continues anonymously otherwise.
func optionalAuth(jwt *security.JWTManager, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		if strings.HasPrefix(authHeader, "Bearer ") {
			rawToken := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
			if claims, err := jwt.VerifyAccessToken(rawToken); err == nil {
				ctx := context.WithValue(r.Context(), ctxKeyUserID, claims.Subject)
				ctx = context.WithValue(ctx, ctxKeyUserRole, claims.Role)
				ctx = context.WithValue(ctx, ctxKeySessionID, claims.SessionID)
				r = r.WithContext(ctx)
			}
		}
		next(w, r)
	}
}

// RequireRole checks the caller's live role in the database when userSvc is provided so role removal takes effect immediately.
func RequireRole(userSvc *useruc.Service, next http.HandlerFunc, roles ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		role := UserRoleFromContext(r.Context())
		if userSvc != nil {
			userID := UserIDFromContext(r.Context())
			u, err := userSvc.GetProfile(r.Context(), userID)
			if err != nil {
				if appErr, ok := apperr.As(err); ok && appErr.Kind == apperr.KindNotFound {
					writeError(w, r, apperr.Unauthorized("Account not found."))
					return
				}
				writeError(w, r, err)
				return
			}
			role = u.Role
			r = r.WithContext(context.WithValue(r.Context(), ctxKeyUserRole, role))
		}
		if !slices.Contains(roles, role) {
			writeError(w, r, apperr.Forbidden("You do not have permission to access this resource."))
			return
		}
		next(w, r)
	}
}

// mockControlMiddleware is only enabled in mock mode.
// It lets frontend developers test loading states (X-Mock-Delay-Ms) and errors (X-Mock-Status).
func mockControlMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rawDelay := strings.TrimSpace(r.Header.Get("X-Mock-Delay-Ms")); rawDelay != "" {
			if ms, err := strconv.Atoi(rawDelay); err == nil && ms > 0 {
				if ms > 5000 {
					ms = 5000
				}
				select {
				case <-time.After(time.Duration(ms) * time.Millisecond):
				case <-r.Context().Done():
					return
				}
			}
		}
		if rawStatus := strings.TrimSpace(r.Header.Get("X-Mock-Status")); rawStatus != "" {
			if code, err := strconv.Atoi(rawStatus); err == nil && code >= 400 && code <= 599 {
				writeJSON(w, code, errorEnvelope{
					Error: errorBody{
						Code:      "mock_forced_error",
						Message:   "Simulated error from X-Mock-Status header.",
						RequestID: RequestIDFromContext(r.Context()),
					},
				})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// routeRateLimit applies a tighter per-IP rate limit to sensitive auth endpoints.
func routeRateLimit(prefix string, limitPerMinute int, store cache.Store, trusted []netip.Prefix, next http.HandlerFunc) http.HandlerFunc {
	if limitPerMinute <= 0 || store == nil {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r, trusted)
		allowed, remaining, retryAfter, err := store.AllowRateLimit(r.Context(), prefix+":"+ip, limitPerMinute, time.Minute)
		if err != nil {
			next(w, r)
			return
		}
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
		if !allowed {
			secs := int(math.Ceil(retryAfter.Seconds()))
			if secs < 1 {
				secs = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			writeJSON(w, http.StatusTooManyRequests, errorEnvelope{
				Error: errorBody{
					Code:      "rate_limited",
					Message:   "Too many authentication attempts. Please wait a moment and try again.",
					RequestID: RequestIDFromContext(r.Context()),
				},
			})
			return
		}
		next(w, r)
	}
}

// requireTeam resolves the active team from X-Team-ID (defaulting to the user's personal team),
// verifies membership, and stores the verified TeamScope and team role in the request context.
func requireTeam(teamSvc *teamuc.Service, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if teamSvc == nil {
			writeError(w, r, apperr.Unavailable("Team service is not configured.", nil))
			return
		}
		userID := UserIDFromContext(r.Context())
		if userID == "" {
			writeError(w, r, apperr.Unauthorized("You must be signed in."))
			return
		}
		active, err := teamSvc.ResolveActiveTeam(r.Context(), userID, r.Header.Get("X-Team-ID"))
		if err != nil {
			writeError(w, r, err)
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeyTeamID, active.Team.ID)
		ctx = context.WithValue(ctx, ctxKeyTeamRole, active.Role)
		next(w, r.WithContext(ctx))
	}
}

// optionalTeam resolves the active team when the caller is signed in, ignoring errors for public reads.
func optionalTeam(teamSvc *teamuc.Service, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if teamSvc != nil {
			if userID := UserIDFromContext(r.Context()); userID != "" {
				if active, err := teamSvc.ResolveActiveTeam(r.Context(), userID, r.Header.Get("X-Team-ID")); err == nil {
					ctx := context.WithValue(r.Context(), ctxKeyTeamID, active.Team.ID)
					ctx = context.WithValue(ctx, ctxKeyTeamRole, active.Role)
					r = r.WithContext(ctx)
				}
			}
		}
		next(w, r)
	}
}
