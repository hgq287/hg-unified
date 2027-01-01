package httptransport

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
)

const (
	refreshCookieName = "hg_refresh_token"
	csrfCookieName    = "hg_csrf_token"
	csrfHeaderName    = "X-CSRF-Token"
	authCookiePath    = "/v1/auth"
)

func (h *handlers) isSecureCookie(r *http.Request) bool {
	if h.cookieSecure {
		return true
	}
	return r.TLS != nil
}

func (h *handlers) refreshMaxAge() int {
	ttl := h.refreshTTL
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	return int(ttl.Seconds())
}

func generateCSRFToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// setAuthCookies sets the httpOnly refresh token cookie scoped to /v1/auth and a readable CSRF cookie.
// SameSite=Lax allows top-level OAuth redirect callbacks while CSRF double-submit and Origin checks
// protect state-changing auth requests.
func (h *handlers) setAuthCookies(w http.ResponseWriter, r *http.Request, refreshToken string) {
	if strings.TrimSpace(refreshToken) == "" {
		return
	}
	secure := h.isSecureCookie(r)
	maxAge := h.refreshMaxAge()

	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    refreshToken,
		Path:     authCookiePath,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})

	csrfToken := generateCSRFToken()
	if existing, err := r.Cookie(csrfCookieName); err == nil && strings.TrimSpace(existing.Value) != "" {
		csrfToken = existing.Value
	}
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    csrfToken,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *handlers) clearAuthCookies(w http.ResponseWriter, r *http.Request) {
	secure := h.isSecureCookie(r)
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     authCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// validateCSRF enforces Origin allowlist (when present) and double-submit CSRF cookie/header match.
func (h *handlers) validateCSRF(r *http.Request) error {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin != "" && len(h.allowedOrigins) > 0 && !slices.Contains(h.allowedOrigins, "*") {
		if !slices.Contains(h.allowedOrigins, origin) {
			return apperr.Forbidden("Origin is not allowed.")
		}
	}

	cookie, err := r.Cookie(csrfCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return apperr.Forbidden("Missing CSRF cookie.")
	}
	header := strings.TrimSpace(r.Header.Get(csrfHeaderName))
	if header == "" {
		return apperr.Forbidden("Missing X-CSRF-Token header.")
	}
	if subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(header)) != 1 {
		return apperr.Forbidden("Invalid CSRF token.")
	}
	return nil
}

// decodeOptionalRefreshToken reads refresh_token from JSON body (non-browser clients) or falls back
// to the httpOnly refresh cookie (browser clients) with CSRF validation.
func (h *handlers) decodeOptionalRefreshToken(r *http.Request) (token string, usedCookie bool, err error) {
	var body refreshBody
	if r.Body != nil {
		dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
		if decErr := dec.Decode(&body); decErr != nil && !errors.Is(decErr, io.EOF) {
			return "", false, apperr.BadRequest("Invalid JSON request body.")
		}
	}
	if strings.TrimSpace(body.RefreshToken) != "" {
		return strings.TrimSpace(body.RefreshToken), false, nil
	}

	cookie, cErr := r.Cookie(refreshCookieName)
	if cErr != nil || strings.TrimSpace(cookie.Value) == "" {
		return "", false, nil
	}
	if csrfErr := h.validateCSRF(r); csrfErr != nil {
		return "", true, csrfErr
	}
	return strings.TrimSpace(cookie.Value), true, nil
}
