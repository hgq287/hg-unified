package httptransport

import (
	"context"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	audituc "github.com/hgq287/hg-unified/backend/internal/usecase/audit"
	authuc "github.com/hgq287/hg-unified/backend/internal/usecase/auth"
	postuc "github.com/hgq287/hg-unified/backend/internal/usecase/post"
	useruc "github.com/hgq287/hg-unified/backend/internal/usecase/user"
	// +gen:feature-imports
)

// ReadinessCheck checks whether backing dependencies (like Postgres) are ready.
type ReadinessCheck func(ctx context.Context) error

type handlers struct {
	auth        *authuc.Service
	users       *useruc.Service
	posts       *postuc.Service
	audit       *audituc.Service
	// +gen:feature-handler-fields
	readyCheck  ReadinessCheck
	mode        string
	openAPIPath    string
	cookieSecure   bool
	refreshTTL     time.Duration
	allowedOrigins []string
}

func (h *handlers) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"mode":   h.mode,
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}

func (h *handlers) readyz(w http.ResponseWriter, r *http.Request) {
	if h.readyCheck != nil {
		if err := h.readyCheck(r.Context()); err != nil {
			writeError(w, r, apperr.Unavailable("Database is not ready.", err))
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ready",
		"mode":   h.mode,
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}

func (h *handlers) serveOpenAPI(w http.ResponseWriter, r *http.Request) {
	candidates := []string{
		h.openAPIPath,
		"../contracts/openapi.yaml",
		"./contracts/openapi.yaml",
		"../../contracts/openapi.yaml",
		"../../../contracts/openapi.yaml",
		"../../../../contracts/openapi.yaml",
	}
	var data []byte
	var err error
	for _, p := range candidates {
		if strings.TrimSpace(p) == "" {
			continue
		}
		data, err = os.ReadFile(p)
		if err == nil {
			break
		}
	}
	if len(data) == 0 {
		writeError(w, r, apperr.NotFound("OpenAPI file not found."))
		return
	}
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

const scalarDocsHTML = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>hg-unified API Docs</title>
  </head>
  <body>
    <script id="api-reference" data-url="/openapi.yaml"></script>
    <script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference"></script>
  </body>
</html>
`

func (h *handlers) serveDocs(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(scalarDocsHTML))
}

func (h *handlers) signUp(w http.ResponseWriter, r *http.Request) {
	var in authuc.SignUpInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	res, err := h.auth.SignUp(r.Context(), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.setAuthCookies(w, r, res.Tokens.RefreshToken)
	writeData(w, http.StatusCreated, res)
}

func (h *handlers) signIn(w http.ResponseWriter, r *http.Request) {
	var in authuc.SignInInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	res, err := h.auth.SignIn(r.Context(), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.setAuthCookies(w, r, res.Tokens.RefreshToken)
	writeData(w, http.StatusOK, res)
}

type refreshBody struct {
	RefreshToken string `json:"refresh_token"`
}

func (h *handlers) refresh(w http.ResponseWriter, r *http.Request) {
	token, usedCookie, err := h.decodeOptionalRefreshToken(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if token == "" {
		writeError(w, r, apperr.Unauthorized("Missing refresh token."))
		return
	}
	res, err := h.auth.Refresh(r.Context(), token)
	if err != nil {
		if usedCookie {
			h.clearAuthCookies(w, r)
		}
		writeError(w, r, err)
		return
	}
	h.setAuthCookies(w, r, res.Tokens.RefreshToken)
	writeData(w, http.StatusOK, res)
}

func (h *handlers) signOut(w http.ResponseWriter, r *http.Request) {
	token, _, err := h.decodeOptionalRefreshToken(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.clearAuthCookies(w, r)
	if token != "" {
		if err := h.auth.SignOut(r.Context(), token); err != nil {
			writeError(w, r, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) oauthAuthorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	res, err := h.auth.OAuthAuthorize(r.Context(), authuc.AuthorizeInput{
		UserID:       UserIDFromContext(r.Context()),
		ResponseType: q.Get("response_type"),
		ClientID:     q.Get("client_id"),
		RedirectURI:  q.Get("redirect_uri"),
		Scope:        q.Get("scope"),
		State:        q.Get("state"),
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, res)
}

func (h *handlers) oauthToken(w http.ResponseWriter, r *http.Request) {
	var in authuc.OAuthTokenInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	pair, err := h.auth.OAuthToken(r.Context(), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.setAuthCookies(w, r, pair.RefreshToken)
	writeJSON(w, http.StatusOK, pair)
}

func (h *handlers) getMe(w http.ResponseWriter, r *http.Request) {
	user, err := h.users.GetProfile(r.Context(), UserIDFromContext(r.Context()))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, user)
}

func (h *handlers) updateMe(w http.ResponseWriter, r *http.Request) {
	var in useruc.UpdateProfileInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	updated, err := h.users.UpdateProfile(r.Context(), UserIDFromContext(r.Context()), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, updated)
}

func (h *handlers) listPosts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := domain.PostFilter{
		Limit:  parseIntQuery(q.Get("limit"), 20),
		Offset: parseIntQuery(q.Get("offset"), 0),
		Search: q.Get("search"),
	}
	if rawPub := strings.TrimSpace(q.Get("published")); rawPub != "" {
		b, err := strconv.ParseBool(rawPub)
		if err != nil {
			writeError(w, r, apperr.BadRequest("published must be true or false."))
			return
		}
		filter.Published = &b
	}

	posts, total, err := h.posts.List(r.Context(), filter)
	if err != nil {
		writeError(w, r, err)
		return
	}
	limit, offset := clampPagination(filter.Limit, filter.Offset)
	writePaginated(w, posts, limit, offset, total)
}

func (h *handlers) listMyPosts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := domain.PostFilter{
		Limit:  parseIntQuery(q.Get("limit"), 20),
		Offset: parseIntQuery(q.Get("offset"), 0),
		Search: q.Get("search"),
	}
	if rawPub := strings.TrimSpace(q.Get("published")); rawPub != "" {
		b, err := strconv.ParseBool(rawPub)
		if err != nil {
			writeError(w, r, apperr.BadRequest("published must be true or false."))
			return
		}
		filter.Published = &b
	}

	posts, total, err := h.posts.ListMine(r.Context(), UserIDFromContext(r.Context()), UserRoleFromContext(r.Context()), filter)
	if err != nil {
		writeError(w, r, err)
		return
	}
	limit, offset := clampPagination(filter.Limit, filter.Offset)
	writePaginated(w, posts, limit, offset, total)
}

func (h *handlers) createPost(w http.ResponseWriter, r *http.Request) {
	var in postuc.CreateInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	created, err := h.posts.Create(r.Context(), UserIDFromContext(r.Context()), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, created)
}

func (h *handlers) getPost(w http.ResponseWriter, r *http.Request) {
	p, err := h.posts.GetByIDForActor(r.Context(), r.PathValue("id"), UserIDFromContext(r.Context()), UserRoleFromContext(r.Context()))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, p)
}

func (h *handlers) updatePost(w http.ResponseWriter, r *http.Request) {
	var in postuc.UpdateInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	updated, err := h.posts.Update(
		r.Context(),
		UserIDFromContext(r.Context()),
		UserRoleFromContext(r.Context()),
		r.PathValue("id"),
		in,
	)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, updated)
}

func (h *handlers) deletePost(w http.ResponseWriter, r *http.Request) {
	if err := h.posts.Delete(
		r.Context(),
		UserIDFromContext(r.Context()),
		UserRoleFromContext(r.Context()),
		r.PathValue("id"),
	); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) adminListUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := domain.UserFilter{
		Limit:  parseIntQuery(q.Get("limit"), 20),
		Offset: parseIntQuery(q.Get("offset"), 0),
	}
	users, total, err := h.users.ListUsers(r.Context(), filter)
	if err != nil {
		writeError(w, r, err)
		return
	}
	limit, offset := clampPagination(filter.Limit, filter.Offset)
	writePaginated(w, users, limit, offset, total)
}

type updateRoleBody struct {
	Role string `json:"role"`
}

func (h *handlers) adminUpdateUserRole(w http.ResponseWriter, r *http.Request) {
	var body updateRoleBody
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	updated, err := h.users.UpdateRole(r.Context(), UserIDFromContext(r.Context()), r.PathValue("id"), body.Role)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, updated)
}

func (h *handlers) adminListAuditLogs(w http.ResponseWriter, r *http.Request) {
	if h.audit == nil {
		writePaginated(w, []domain.AuditLog{}, 20, 0, 0)
		return
	}
	q := r.URL.Query()
	filter := domain.AuditLogFilter{
		Limit:   parseIntQuery(q.Get("limit"), 20),
		Offset:  parseIntQuery(q.Get("offset"), 0),
		Action:  q.Get("action"),
		ActorID: q.Get("actor_id"),
	}
	entries, total, err := h.audit.List(r.Context(), filter)
	if err != nil {
		writeError(w, r, err)
		return
	}
	limit, offset := clampPagination(filter.Limit, filter.Offset)
	writePaginated(w, entries, limit, offset, total)
}

func clampPagination(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func parseIntQuery(raw string, fallback int) int {
	if strings.TrimSpace(raw) == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}
