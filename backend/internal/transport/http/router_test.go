package httptransport_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	"github.com/hgq287/hg-unified/backend/internal/repository/memory"
	httptransport "github.com/hgq287/hg-unified/backend/internal/transport/http"
	authuc "github.com/hgq287/hg-unified/backend/internal/usecase/auth"
	postuc "github.com/hgq287/hg-unified/backend/internal/usecase/post"
	useruc "github.com/hgq287/hg-unified/backend/internal/usecase/user"
)

func newTestRouter(t *testing.T, mockMode bool) http.Handler {
	t.Helper()
	store, err := memory.NewSeededStore()
	if err != nil {
		t.Fatalf("seed store: %v", err)
	}
	jwt, err := security.NewEphemeralJWTManager("test-http", 15*time.Minute)
	if err != nil {
		t.Fatalf("jwt: %v", err)
	}
	return httptransport.NewRouter(httptransport.RouterOptions{
		JWT:                jwt,
		AuthService:        authuc.NewService(store, store.TokenRepo(), store.OAuthRepo(), jwt, 24*time.Hour),
		UserService:        useruc.NewService(store),
		PostService:        postuc.NewService(store.PostRepo()),
		AllowedOrigins:     []string{"http://localhost:5173"},
		RateLimitPerMinute: 1000,
		MockMode:           mockMode,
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

func TestFullHTTPFlow(t *testing.T) {
	router := newTestRouter(t, true)

	// 1. Health & readiness
	if rec := doJSON(t, router, http.MethodGet, "/healthz", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("healthz expected 200, got %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodGet, "/readyz", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("readyz expected 200, got %d", rec.Code)
	}

	// 2. Sign in as demo user
	signInRec := doJSON(t, router, http.MethodPost, "/v1/auth/signin", map[string]string{
		"email":    memory.DemoUserEmail,
		"password": memory.DemoUserPassword,
	}, nil)
	if signInRec.Code != http.StatusOK {
		t.Fatalf("signin expected 200, got %d: %s", signInRec.Code, signInRec.Body.String())
	}
	var authResp struct {
		Data struct {
			Tokens struct {
				AccessToken  string `json:"access_token"`
				RefreshToken string `json:"refresh_token"`
			} `json:"tokens"`
		} `json:"data"`
	}
	if err := json.Unmarshal(signInRec.Body.Bytes(), &authResp); err != nil {
		t.Fatalf("decode signin: %v", err)
	}
	authHeader := map[string]string{"Authorization": "Bearer " + authResp.Data.Tokens.AccessToken}

	// 3. GET & PUT /v1/users/me (previously broken in old Express backend!)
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

	// 5. Ownership check returns 403 when editing Alex's seeded post
	forbidRec := doJSON(t, router, http.MethodPut, "/v1/posts/aaaa4444-4444-4444-8444-444444444444", map[string]any{
		"title": "Not Allowed",
	}, authHeader)
	if forbidRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", forbidRec.Code)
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
}
