package httptransport_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/cache"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	"github.com/hgq287/hg-unified/backend/internal/platform/storage"
	"github.com/hgq287/hg-unified/backend/internal/platform/telemetry"
	"github.com/hgq287/hg-unified/backend/internal/repository/memory"
	httptransport "github.com/hgq287/hg-unified/backend/internal/transport/http"
	audituc "github.com/hgq287/hg-unified/backend/internal/usecase/audit"
	authuc "github.com/hgq287/hg-unified/backend/internal/usecase/auth"
	postuc "github.com/hgq287/hg-unified/backend/internal/usecase/post"
	teamuc "github.com/hgq287/hg-unified/backend/internal/usecase/team"
	uploaduc "github.com/hgq287/hg-unified/backend/internal/usecase/upload"
	useruc "github.com/hgq287/hg-unified/backend/internal/usecase/user"
)

func newTestRouter(t *testing.T, mockMode bool, rateLimit int) http.Handler {
	t.Helper()
	shutdown, err := telemetry.InitTracing(context.Background(), true, "test-http", "")
	if err != nil {
		t.Fatalf("init tracing: %v", err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	store, err := memory.NewSeededStore()
	if err != nil {
		t.Fatalf("seed store: %v", err)
	}
	jwt, err := security.NewEphemeralJWTManager("test-http", 15*time.Minute)
	if err != nil {
		t.Fatalf("jwt: %v", err)
	}
	cacheStore := cache.NewMemoryStore()
	memStorage := storage.NewMemoryDriver("http://example.com")
	auditSvc := audituc.NewService(store.AuditRepo(), nil)
	teamSvc := teamuc.NewService(store.TeamRepo(), store).WithAudit(auditSvc).WithJobs(store.JobRepo())
	uploadSvc := uploaduc.NewService(store.FileRepo(), memStorage).WithAudit(auditSvc)
	authSvc := authuc.NewService(store, store.TokenRepo(), store.OAuthRepo(), jwt, 24*time.Hour).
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

	return httptransport.NewRouter(httptransport.RouterOptions{
		JWT:                jwt,
		AuthService:        authSvc,
		UserService:        userSvc,
		PostService:        postSvc,
		AuditService:       auditSvc,
		TeamService:        teamSvc,
		UploadService:      uploadSvc,
		CacheStore:         cacheStore,
		Metrics:            telemetry.NewMetrics(),
		AllowedOrigins:     []string{"http://localhost:5173"},
		RateLimitPerMinute: rateLimit,
		MockMode:           mockMode,
		AppWebURL:          "http://localhost:5173",
		MockOutbox:         store.ListJobs,
		MockStorage:        memStorage,
	})
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func signInHelper(t *testing.T, router http.Handler, email, password string) (string, string) {
	t.Helper()
	rec := doJSON(t, router, http.MethodPost, "/v1/auth/signin", map[string]string{
		"email":    email,
		"password": password,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("signin %s expected 200, got %d: %s", email, rec.Code, rec.Body.String())
	}
	var resp struct {
		Data struct {
			Tokens struct {
				AccessToken  string `json:"access_token"`
				RefreshToken string `json:"refresh_token"`
			} `json:"tokens"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode signin: %v", err)
	}
	return resp.Data.Tokens.AccessToken, resp.Data.Tokens.RefreshToken
}

func TestFullHTTPFlow(t *testing.T) {
	router := newTestRouter(t, true, 1000)

	// 1. Health & readiness + X-Trace-Id header
	healthRec := doJSON(t, router, http.MethodGet, "/healthz", nil, nil)
	if healthRec.Code != http.StatusOK {
		t.Fatalf("healthz expected 200, got %d", healthRec.Code)
	}
	if healthRec.Header().Get("X-Trace-Id") == "" {
		t.Fatal("expected X-Trace-Id response header on /healthz")
	}
	if rec := doJSON(t, router, http.MethodGet, "/readyz", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("readyz expected 200, got %d", rec.Code)
	}

	// 2. Sign in as demo user (member)
	accessToken, _ := signInHelper(t, router, memory.DemoUserEmail, memory.DemoUserPassword)
	authHeader := map[string]string{"Authorization": "Bearer " + accessToken}

	// 3. GET & PUT /v1/users/me
	if rec := doJSON(t, router, http.MethodGet, "/v1/users/me", nil, authHeader); rec.Code != http.StatusOK {
		t.Fatalf("get me expected 200, got %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodPut, "/v1/users/me", map[string]string{"name": "Hung Q"}, authHeader); rec.Code != http.StatusOK {
		t.Fatalf("put me expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. Create post, list posts with filter, update, and delete
	createRec := doJSON(t, router, http.MethodPost, "/v1/posts", map[string]any{
		"title":     "Integration Test Post",
		"content":   "Created through HTTP router test.",
		"published": true,
	}, authHeader)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create post expected 201, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var postResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &postResp)

	listRec := doJSON(t, router, http.MethodGet, "/v1/posts?published=true&search=Integration&limit=5&offset=0", nil, nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list posts expected 200, got %d", listRec.Code)
	}

	// Validation error returns 422
	badPostRec := doJSON(t, router, http.MethodPost, "/v1/posts", map[string]any{
		"title":   "No",
		"content": "",
	}, authHeader)
	if badPostRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", badPostRec.Code)
	}

	// 5. Cross-team isolation returns 404 when editing Alex's post from DemoUser's team
	forbidRec := doJSON(t, router, http.MethodPut, "/v1/posts/aaaa4444-4444-4444-8444-444444444444", map[string]any{
		"title": "Not Allowed",
	}, authHeader)
	if forbidRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-team edit, got %d", forbidRec.Code)
	}

	// 6. OAuth authorize + token exchange
	authzRec := doJSON(t, router, http.MethodGet, "/v1/oauth/authorize?response_type=code&client_id="+memory.DemoClientID+"&redirect_uri="+memory.DemoRedirectURI+"&state=abc", nil, authHeader)
	if authzRec.Code != http.StatusOK {
		t.Fatalf("oauth authorize expected 200, got %d: %s", authzRec.Code, authzRec.Body.String())
	}
	var codeResp struct {
		Data struct {
			Code string `json:"code"`
		} `json:"data"`
	}
	_ = json.Unmarshal(authzRec.Body.Bytes(), &codeResp)

	tokenRec := doJSON(t, router, http.MethodPost, "/v1/oauth/token", map[string]string{
		"grant_type":    "authorization_code",
		"client_id":     memory.DemoClientID,
		"client_secret": memory.DemoClientSecret,
		"code":          codeResp.Data.Code,
		"redirect_uri":  memory.DemoRedirectURI,
	}, nil)
	if tokenRec.Code != http.StatusOK {
		t.Fatalf("oauth token expected 200, got %d: %s", tokenRec.Code, tokenRec.Body.String())
	}

	// 7. Mock control header forces status in mock mode
	forcedRec := doJSON(t, router, http.MethodGet, "/v1/posts", nil, map[string]string{"X-Mock-Status": "503"})
	if forcedRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 from X-Mock-Status, got %d", forcedRec.Code)
	}

	// 8. Delete own post
	delRec := doJSON(t, router, http.MethodDelete, "/v1/posts/"+postResp.Data.ID, nil, authHeader)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("delete expected 204, got %d", delRec.Code)
	}

	// 9. Prometheus /metrics exposes http_requests_total
	metricsRec := doJSON(t, router, http.MethodGet, "/metrics", nil, nil)
	if metricsRec.Code != http.StatusOK {
		t.Fatalf("metrics expected 200, got %d", metricsRec.Code)
	}
	if !strings.Contains(metricsRec.Body.String(), "http_requests_total") {
		t.Fatalf("expected http_requests_total in /metrics output")
	}
}

func TestRBACAndAuditLogs(t *testing.T) {
	router := newTestRouter(t, false, 1000)

	memberToken, memberRefresh := signInHelper(t, router, memory.DemoUserEmail, memory.DemoUserPassword)
	adminToken, _ := signInHelper(t, router, memory.AdminUserEmail, memory.AdminUserPassword)

	memberHeader := map[string]string{"Authorization": "Bearer " + memberToken}
	adminHeader := map[string]string{"Authorization": "Bearer " + adminToken}

	// Member is blocked (403) from all admin endpoints
	if rec := doJSON(t, router, http.MethodGet, "/v1/admin/users", nil, memberHeader); rec.Code != http.StatusForbidden {
		t.Fatalf("member GET /v1/admin/users expected 403, got %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodPatch, "/v1/admin/users/"+memory.SecondUserID+"/role", map[string]string{"role": domain.RoleAdmin}, memberHeader); rec.Code != http.StatusForbidden {
		t.Fatalf("member PATCH role expected 403, got %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodGet, "/v1/admin/audit-logs", nil, memberHeader); rec.Code != http.StatusForbidden {
		t.Fatalf("member GET audit-logs expected 403, got %d", rec.Code)
	}

	// Admin can list users
	usersRec := doJSON(t, router, http.MethodGet, "/v1/admin/users?limit=10&offset=0", nil, adminHeader)
	if usersRec.Code != http.StatusOK {
		t.Fatalf("admin GET /v1/admin/users expected 200, got %d: %s", usersRec.Code, usersRec.Body.String())
	}

	// Admin cannot demote themselves
	selfDemote := doJSON(t, router, http.MethodPatch, "/v1/admin/users/"+memory.AdminUserID+"/role", map[string]string{"role": domain.RoleMember}, adminHeader)
	if selfDemote.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on self-demotion, got %d", selfDemote.Code)
	}

	// Admin can promote SecondUser to admin
	roleRec := doJSON(t, router, http.MethodPatch, "/v1/admin/users/"+memory.SecondUserID+"/role", map[string]string{"role": domain.RoleAdmin}, adminHeader)
	if roleRec.Code != http.StatusOK {
		t.Fatalf("admin PATCH role expected 200, got %d: %s", roleRec.Code, roleRec.Body.String())
	}

	// Admin can edit and delete another user's post
	editRec := doJSON(t, router, http.MethodPut, "/v1/posts/aaaa4444-4444-4444-8444-444444444444", map[string]any{
		"title": "Admin Edited Post",
	}, adminHeader)
	if editRec.Code != http.StatusOK {
		t.Fatalf("admin PUT other user's post expected 200, got %d: %s", editRec.Code, editRec.Body.String())
	}
	delRec := doJSON(t, router, http.MethodDelete, "/v1/posts/aaaa4444-4444-4444-8444-444444444444", nil, adminHeader)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("admin DELETE other user's post expected 204, got %d", delRec.Code)
	}

	// Member signs out -> records auth.signout
	signOutRec := doJSON(t, router, http.MethodPost, "/v1/auth/signout", map[string]string{"refresh_token": memberRefresh}, nil)
	if signOutRec.Code != http.StatusNoContent {
		t.Fatalf("signout expected 204, got %d", signOutRec.Code)
	}

	// Admin queries audit logs and filters by action
	auditRec := doJSON(t, router, http.MethodGet, "/v1/admin/audit-logs?action=user.role_updated", nil, adminHeader)
	if auditRec.Code != http.StatusOK {
		t.Fatalf("admin GET audit-logs expected 200, got %d: %s", auditRec.Code, auditRec.Body.String())
	}
	var auditResp struct {
		Data []domain.AuditLog `json:"data"`
	}
	if err := json.Unmarshal(auditRec.Body.Bytes(), &auditResp); err != nil {
		t.Fatalf("decode audit logs: %v", err)
	}
	if len(auditResp.Data) != 1 || auditResp.Data[0].ActorID != memory.AdminUserID || auditResp.Data[0].TargetID != memory.SecondUserID {
		t.Fatalf("unexpected audit log entry: %+v", auditResp.Data)
	}
}

func TestRateLimitEnforcement(t *testing.T) {
	router := newTestRouter(t, false, 2)
	for i := 0; i < 2; i++ {
		if rec := doJSON(t, router, http.MethodGet, "/healthz", nil, nil); rec.Code != http.StatusOK {
			t.Fatalf("request %d expected 200, got %d", i+1, rec.Code)
		}
	}
	rec := doJSON(t, router, http.MethodGet, "/healthz", nil, nil)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after exceeding rate limit, got %d", rec.Code)
	}
}

func TestDocsEndpointEnabledAndDisabled(t *testing.T) {
	store, err := memory.NewSeededStore()
	if err != nil {
		t.Fatalf("seed store: %v", err)
	}
	jwt, err := security.NewEphemeralJWTManager("test-docs", 15*time.Minute)
	if err != nil {
		t.Fatalf("jwt: %v", err)
	}
	auditSvc := audituc.NewService(store.AuditRepo(), nil)
	authSvc := authuc.NewService(store, store.TokenRepo(), store.OAuthRepo(), jwt, 24*time.Hour).WithAudit(auditSvc)
	userSvc := useruc.NewService(store).WithAudit(auditSvc)
	postSvc := postuc.NewService(store.PostRepo()).WithAudit(auditSvc)

	build := func(enableDocs bool) http.Handler {
		return httptransport.NewRouter(httptransport.RouterOptions{
			JWT:                jwt,
			AuthService:        authSvc,
			UserService:        userSvc,
			PostService:        postSvc,
			AuditService:       auditSvc,
			RateLimitPerMinute: 120,
			EnableDocs:         enableDocs,
		})
	}

	// Enabled: /docs returns 200 HTML with Scalar and /openapi.yaml returns 200 YAML.
	enabled := build(true)
	docsRec := doJSON(t, enabled, http.MethodGet, "/docs", nil, nil)
	if docsRec.Code != http.StatusOK {
		t.Fatalf("GET /docs enabled expected 200, got %d", docsRec.Code)
	}
	if ct := docsRec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("GET /docs expected text/html content type, got %q", ct)
	}
	if !strings.Contains(docsRec.Body.String(), "@scalar/api-reference") || !strings.Contains(docsRec.Body.String(), "/openapi.yaml") {
		t.Fatalf("GET /docs missing Scalar reference or OpenAPI URL")
	}
	if csp := docsRec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "https://cdn.jsdelivr.net") {
		t.Fatalf("GET /docs expected Scalar CDN in CSP, got %q", csp)
	}

	specRec := doJSON(t, enabled, http.MethodGet, "/openapi.yaml", nil, nil)
	if specRec.Code != http.StatusOK {
		t.Fatalf("GET /openapi.yaml enabled expected 200, got %d: %s", specRec.Code, specRec.Body.String())
	}
	if !strings.Contains(specRec.Body.String(), "openapi: 3.1") {
		t.Fatalf("GET /openapi.yaml did not return expected OpenAPI 3.1 spec")
	}

	// Disabled: /docs and /openapi.yaml both return 404.
	disabled := build(false)
	if rec := doJSON(t, disabled, http.MethodGet, "/docs", nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("GET /docs disabled expected 404, got %d", rec.Code)
	}
	if rec := doJSON(t, disabled, http.MethodGet, "/openapi.yaml", nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("GET /openapi.yaml disabled expected 404, got %d", rec.Code)
	}
}

func TestDraftPrivacyHTTP(t *testing.T) {
	router := newTestRouter(t, false, 1000)
	draftID := "aaaa3333-3333-4333-8333-333333333333"

	// Anonymous cannot list drafts or get a draft by ID.
	listAnon := doJSON(t, router, http.MethodGet, "/v1/posts?published=false", nil, nil)
	if listAnon.Code != http.StatusOK {
		t.Fatalf("GET /v1/posts?published=false expected 200, got %d", listAnon.Code)
	}
	var listResp struct {
		Data []domain.Post `json:"data"`
	}
	if err := json.Unmarshal(listAnon.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listResp.Data) != 0 {
		t.Fatalf("expected 0 drafts for anonymous list, got %d", len(listResp.Data))
	}
	if rec := doJSON(t, router, http.MethodGet, "/v1/posts/"+draftID, nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("anonymous GET draft expected 404, got %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodGet, "/v1/posts/mine", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous GET /v1/posts/mine expected 401, got %d", rec.Code)
	}

	// Author can read their own draft via /v1/posts/mine and /v1/posts/{id}.
	demoToken, _ := signInHelper(t, router, memory.DemoUserEmail, memory.DemoUserPassword)
	demoHeader := map[string]string{"Authorization": "Bearer " + demoToken}
	mineRec := doJSON(t, router, http.MethodGet, "/v1/posts/mine?published=false", nil, demoHeader)
	if mineRec.Code != http.StatusOK {
		t.Fatalf("author GET /v1/posts/mine expected 200, got %d: %s", mineRec.Code, mineRec.Body.String())
	}
	if err := json.Unmarshal(mineRec.Body.Bytes(), &listResp); err != nil || len(listResp.Data) != 1 || listResp.Data[0].ID != draftID {
		t.Fatalf("expected author's draft in /v1/posts/mine, got %+v err=%v", listResp.Data, err)
	}
	if rec := doJSON(t, router, http.MethodGet, "/v1/posts/"+draftID, nil, demoHeader); rec.Code != http.StatusOK {
		t.Fatalf("author GET draft by ID expected 200, got %d", rec.Code)
	}

	// Another member cannot read DemoUser's draft.
	alexToken, _ := signInHelper(t, router, memory.SecondUserEmail, memory.SecondUserPass)
	alexHeader := map[string]string{"Authorization": "Bearer " + alexToken}
	if rec := doJSON(t, router, http.MethodGet, "/v1/posts/"+draftID, nil, alexHeader); rec.Code != http.StatusNotFound {
		t.Fatalf("other member GET draft expected 404, got %d", rec.Code)
	}

	// Admin can read any draft.
	adminToken, _ := signInHelper(t, router, memory.AdminUserEmail, memory.AdminUserPassword)
	adminHeader := map[string]string{"Authorization": "Bearer " + adminToken}
	if rec := doJSON(t, router, http.MethodGet, "/v1/posts/"+draftID, nil, adminHeader); rec.Code != http.StatusOK {
		t.Fatalf("admin GET draft expected 200, got %d", rec.Code)
	}
}

func TestLiveAdminRoleRevocation(t *testing.T) {
	router := newTestRouter(t, false, 1000)

	adminToken, _ := signInHelper(t, router, memory.AdminUserEmail, memory.AdminUserPassword)
	adminHeader := map[string]string{"Authorization": "Bearer " + adminToken}

	// Promote SecondUser to admin, then sign them in so their JWT has role=admin.
	if rec := doJSON(t, router, http.MethodPatch, "/v1/admin/users/"+memory.SecondUserID+"/role", map[string]string{"role": domain.RoleAdmin}, adminHeader); rec.Code != http.StatusOK {
		t.Fatalf("promote expected 200, got %d", rec.Code)
	}
	secondAdminToken, _ := signInHelper(t, router, memory.SecondUserEmail, memory.SecondUserPass)
	secondHeader := map[string]string{"Authorization": "Bearer " + secondAdminToken}

	if rec := doJSON(t, router, http.MethodGet, "/v1/admin/users", nil, secondHeader); rec.Code != http.StatusOK {
		t.Fatalf("promoted admin expected 200, got %d", rec.Code)
	}

	// Demote SecondUser back to member. Their existing access token must immediately fail with 403.
	if rec := doJSON(t, router, http.MethodPatch, "/v1/admin/users/"+memory.SecondUserID+"/role", map[string]string{"role": domain.RoleMember}, adminHeader); rec.Code != http.StatusOK {
		t.Fatalf("demote expected 200, got %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodGet, "/v1/admin/users", nil, secondHeader); rec.Code != http.StatusForbidden {
		t.Fatalf("demoted admin token expected immediate 403, got %d", rec.Code)
	}
}

func TestTrustedProxiesRateLimit(t *testing.T) {
	// With no TRUSTED_PROXIES, spoofing X-Forwarded-For must NOT bypass rate limiting.
	noProxyRouter := newTestRouter(t, false, 1)
	req1 := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req1.RemoteAddr = "198.51.100.10:1234"
	req1.Header.Set("X-Forwarded-For", "203.0.113.1")
	rec1 := httptest.NewRecorder()
	noProxyRouter.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first request expected 200, got %d", rec1.Code)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req2.RemoteAddr = "198.51.100.10:5678"
	req2.Header.Set("X-Forwarded-For", "203.0.113.2")
	rec2 := httptest.NewRecorder()
	noProxyRouter.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusTooManyRequests {
		t.Fatalf("spoofed X-Forwarded-For should still hit 429, got %d", rec2.Code)
	}

	// With TRUSTED_PROXIES=10.0.0.0/8, X-Forwarded-For from 10.0.0.5 is respected.
	store, _ := memory.NewSeededStore()
	jwt, _ := security.NewEphemeralJWTManager("test-proxy", 15*time.Minute)
	trustedRouter := httptransport.NewRouter(httptransport.RouterOptions{
		JWT:                jwt,
		AuthService:        authuc.NewService(store, store.TokenRepo(), store.OAuthRepo(), jwt, time.Hour),
		UserService:        useruc.NewService(store),
		PostService:        postuc.NewService(store.PostRepo()),
		CacheStore:         cache.NewMemoryStore(),
		RateLimitPerMinute: 1,
		TrustedProxies:     []string{"10.0.0.0/8"},
	})
	p1 := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	p1.RemoteAddr = "10.0.0.5:4321"
	p1.Header.Set("X-Forwarded-For", "203.0.113.10")
	pr1 := httptest.NewRecorder()
	trustedRouter.ServeHTTP(pr1, p1)
	if pr1.Code != http.StatusOK {
		t.Fatalf("trusted proxy client 1 expected 200, got %d", pr1.Code)
	}

	p2 := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	p2.RemoteAddr = "10.0.0.5:4322"
	p2.Header.Set("X-Forwarded-For", "203.0.113.11")
	pr2 := httptest.NewRecorder()
	trustedRouter.ServeHTTP(pr2, p2)
	if pr2.Code != http.StatusOK {
		t.Fatalf("trusted proxy different client expected 200, got %d", pr2.Code)
	}
}

func TestCookieRefreshAndSignOutWithCSRF(t *testing.T) {
	router := newTestRouter(t, false, 0)

	// 1. Sign in and capture httpOnly refresh cookie and CSRF cookie.
	signInReq := httptest.NewRequest(http.MethodPost, "/v1/auth/signin", strings.NewReader(`{"email":"demo@example.com","password":"DemoPass123!"}`))
	signInReq.Header.Set("Content-Type", "application/json")
	signInRec := httptest.NewRecorder()
	router.ServeHTTP(signInRec, signInReq)
	if signInRec.Code != http.StatusOK {
		t.Fatalf("signin expected 200, got %d: %s", signInRec.Code, signInRec.Body.String())
	}

	var refreshCookie, csrfCookie *http.Cookie
	for _, c := range signInRec.Result().Cookies() {
		switch c.Name {
		case "hg_refresh_token":
			refreshCookie = c
		case "hg_csrf_token":
			csrfCookie = c
		}
	}
	if refreshCookie == nil || !refreshCookie.HttpOnly || refreshCookie.Path != "/v1/auth" {
		t.Fatalf("expected httpOnly hg_refresh_token cookie scoped to /v1/auth, got %+v", refreshCookie)
	}
	if csrfCookie == nil || csrfCookie.HttpOnly {
		t.Fatalf("expected readable hg_csrf_token cookie, got %+v", csrfCookie)
	}

	// 2. Cookie refresh WITHOUT X-CSRF-Token must fail with 403.
	noCSRFReq := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", nil)
	noCSRFReq.AddCookie(refreshCookie)
	noCSRFReq.AddCookie(csrfCookie)
	noCSRFRec := httptest.NewRecorder()
	router.ServeHTTP(noCSRFRec, noCSRFReq)
	if noCSRFRec.Code != http.StatusForbidden {
		t.Fatalf("refresh without CSRF header expected 403, got %d", noCSRFRec.Code)
	}

	// 3. Cookie refresh with mismatched X-CSRF-Token must fail with 403.
	badCSRFReq := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", nil)
	badCSRFReq.AddCookie(refreshCookie)
	badCSRFReq.AddCookie(csrfCookie)
	badCSRFReq.Header.Set("X-CSRF-Token", "wrong-token")
	badCSRFRec := httptest.NewRecorder()
	router.ServeHTTP(badCSRFRec, badCSRFReq)
	if badCSRFRec.Code != http.StatusForbidden {
		t.Fatalf("refresh with mismatched CSRF expected 403, got %d", badCSRFRec.Code)
	}

	// 4. Cookie refresh with valid X-CSRF-Token succeeds and rotates refresh cookie.
	okReq := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", nil)
	okReq.AddCookie(refreshCookie)
	okReq.AddCookie(csrfCookie)
	okReq.Header.Set("X-CSRF-Token", csrfCookie.Value)
	okRec := httptest.NewRecorder()
	router.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("refresh with valid CSRF expected 200, got %d: %s", okRec.Code, okRec.Body.String())
	}

	var rotatedCookie *http.Cookie
	for _, c := range okRec.Result().Cookies() {
		if c.Name == "hg_refresh_token" {
			rotatedCookie = c
		}
	}
	if rotatedCookie == nil || rotatedCookie.Value == refreshCookie.Value {
		t.Fatalf("expected rotated refresh cookie on refresh")
	}

	// 5. Sign out with cookie + CSRF returns 204 and clears cookies.
	outReq := httptest.NewRequest(http.MethodPost, "/v1/auth/signout", nil)
	outReq.AddCookie(rotatedCookie)
	outReq.AddCookie(csrfCookie)
	outReq.Header.Set("X-CSRF-Token", csrfCookie.Value)
	outRec := httptest.NewRecorder()
	router.ServeHTTP(outRec, outReq)
	if outRec.Code != http.StatusNoContent {
		t.Fatalf("signout with cookie expected 204, got %d: %s", outRec.Code, outRec.Body.String())
	}
	var cleared bool
	for _, c := range outRec.Result().Cookies() {
		if c.Name == "hg_refresh_token" && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Fatalf("expected hg_refresh_token cookie to be cleared on signout")
	}
}

func TestFullAuthHTTPEndpoints(t *testing.T) {
	router := newTestRouter(t, true, 0)

	// 1. Enabled social providers
	provRec := httptest.NewRecorder()
	router.ServeHTTP(provRec, httptest.NewRequest(http.MethodGet, "/v1/auth/providers", nil))
	if provRec.Code != http.StatusOK || !strings.Contains(provRec.Body.String(), "google") || !strings.Contains(provRec.Body.String(), "github") {
		t.Fatalf("GET /v1/auth/providers failed: %d %s", provRec.Code, provRec.Body.String())
	}

	// 2. Forgot password returns 202 with identical body for unknown and known emails
	f1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPost, "/v1/auth/password/forgot", strings.NewReader(`{"email":"missing@example.com"}`))
	req1.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(f1, req1)

	f2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/v1/auth/password/forgot", strings.NewReader(`{"email":"demo@example.com"}`))
	req2.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(f2, req2)

	if f1.Code != http.StatusAccepted || f2.Code != http.StatusAccepted || f1.Body.String() != f2.Body.String() {
		t.Fatalf("forgot password must return identical 202 responses: (%d %s) vs (%d %s)", f1.Code, f1.Body.String(), f2.Code, f2.Body.String())
	}

	// 3. Social OAuth start -> callback with state cookie
	startReq := httptest.NewRequest(http.MethodGet, "/v1/auth/oauth/google/start", nil)
	startReq.Host = "127.0.0.1:8081"
	startRec := httptest.NewRecorder()
	router.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusFound {
		t.Fatalf("oauth start expected 302, got %d: %s", startRec.Code, startRec.Body.String())
	}
	loc := startRec.Header().Get("Location")
	cbReq := httptest.NewRequest(http.MethodGet, loc, nil)
	cbReq.Host = "127.0.0.1:8081"
	cbReq.Header.Set("Accept", "application/json")
	for _, c := range startRec.Result().Cookies() {
		cbReq.AddCookie(c)
	}
	cbRec := httptest.NewRecorder()
	router.ServeHTTP(cbRec, cbReq)
	if cbRec.Code != http.StatusOK {
		t.Fatalf("oauth callback expected 200, got %d: %s", cbRec.Code, cbRec.Body.String())
	}

	var cbBody struct {
		Data struct {
			Tokens struct {
				AccessToken string `json:"access_token"`
			} `json:"tokens"`
		} `json:"data"`
	}
	if err := json.Unmarshal(cbRec.Body.Bytes(), &cbBody); err != nil || cbBody.Data.Tokens.AccessToken == "" {
		t.Fatalf("expected access token from oauth callback: %s", cbRec.Body.String())
	}

	// 4. List active sessions for the signed-in user
	sessReq := httptest.NewRequest(http.MethodGet, "/v1/auth/sessions", nil)
	sessReq.Header.Set("Authorization", "Bearer "+cbBody.Data.Tokens.AccessToken)
	sessRec := httptest.NewRecorder()
	router.ServeHTTP(sessRec, sessReq)
	if sessRec.Code != http.StatusOK || !strings.Contains(sessRec.Body.String(), `"current":true`) {
		t.Fatalf("GET /v1/auth/sessions failed: %d %s", sessRec.Code, sessRec.Body.String())
	}
}

func TestHTTPTeamsCrossTeamIsolationAndUploads(t *testing.T) {
	router := newTestRouter(t, true, 1000)

	adminTok, _ := signInHelper(t, router, memory.AdminUserEmail, memory.AdminUserPassword)
	secondTok, _ := signInHelper(t, router, memory.SecondUserEmail, memory.SecondUserPass)

	// 1. Admin creates Team Alpha
	rec := doJSON(t, router, http.MethodPost, "/v1/teams", map[string]string{"name": "Team Alpha"}, map[string]string{
		"Authorization": "Bearer " + adminTok,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create team failed: %d %s", rec.Code, rec.Body.String())
	}
	var teamEnv struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &teamEnv)
	teamAlphaID := teamEnv.Data.ID

	// 2. Non-member gets 403 when passing X-Team-ID for Team Alpha
	rec = doJSON(t, router, http.MethodGet, "/v1/posts/mine", nil, map[string]string{
		"Authorization": "Bearer " + secondTok,
		"X-Team-ID":     teamAlphaID,
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-member X-Team-ID, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Unknown team id returns 404
	rec = doJSON(t, router, http.MethodGet, "/v1/posts/mine", nil, map[string]string{
		"Authorization": "Bearer " + secondTok,
		"X-Team-ID":     "team-missing",
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown X-Team-ID, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. Admin creates a draft post in Team Alpha; SecondUser in their own team gets 404 on update/delete
	rec = doJSON(t, router, http.MethodPost, "/v1/posts", map[string]any{
		"title":     "Alpha Internal Draft",
		"content":   "Confidential",
		"published": false,
	}, map[string]string{
		"Authorization": "Bearer " + adminTok,
		"X-Team-ID":     teamAlphaID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create post in Team Alpha failed: %d %s", rec.Code, rec.Body.String())
	}
	var postEnv struct {
		Data struct {
			ID     string `json:"id"`
			TeamID string `json:"team_id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &postEnv)
	if postEnv.Data.TeamID != teamAlphaID {
		t.Fatalf("expected post team_id %q, got %q", teamAlphaID, postEnv.Data.TeamID)
	}

	rec = doJSON(t, router, http.MethodPut, "/v1/posts/"+postEnv.Data.ID, map[string]any{
		"title": "Cross-Team Tamper",
	}, map[string]string{
		"Authorization": "Bearer " + secondTok,
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-team update, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. Avatar upload end-to-end via mock storage
	payload := []byte("png-avatar-bytes")
	rec = doJSON(t, router, http.MethodPost, "/v1/uploads", map[string]any{
		"purpose":      "avatar",
		"content_type": "image/png",
		"size_bytes":   len(payload),
	}, map[string]string{
		"Authorization": "Bearer " + adminTok,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("start upload failed: %d %s", rec.Code, rec.Body.String())
	}
	var upEnv struct {
		Data struct {
			File struct {
				ID string `json:"id"`
			} `json:"file"`
			Upload struct {
				URL     string            `json:"url"`
				Headers map[string]string `json:"headers"`
			} `json:"upload"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &upEnv)

	putPath := strings.TrimPrefix(upEnv.Data.Upload.URL, "http://example.com")
	putReq := httptest.NewRequest(http.MethodPut, putPath, bytes.NewReader(payload))
	for k, v := range upEnv.Data.Upload.Headers {
		putReq.Header.Set(k, v)
	}
	putRec := httptest.NewRecorder()
	router.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("signed PUT to mock-storage failed: %d %s", putRec.Code, putRec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/v1/uploads/"+upEnv.Data.File.ID+"/complete", nil, map[string]string{
		"Authorization": "Bearer " + adminTok,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("complete upload failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPatch, "/v1/users/me/avatar", map[string]string{
		"file_id": upEnv.Data.File.ID,
	}, map[string]string{
		"Authorization": "Bearer " + adminTok,
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/mock-storage/") {
		t.Fatalf("set avatar failed: %d %s", rec.Code, rec.Body.String())
	}
}
