package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// SocialProfile represents an identity returned by an external OAuth provider.
type SocialProfile struct {
	Provider       string
	ProviderUserID string
	Email          string
	EmailVerified  bool
	Name           string
}

// SocialProvider abstracts an OAuth2 + PKCE identity provider (such as Google or GitHub).
type SocialProvider interface {
	Name() string
	AuthURL(state, codeChallenge, redirectURI string) string
	Exchange(ctx context.Context, code, codeVerifier, redirectURI string) (SocialProfile, error)
}

// PKCEChallenge computes the RFC 7636 S256 code challenge for a code verifier.
func PKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

type googleProvider struct {
	clientID     string
	clientSecret string
	httpClient   *http.Client
	authURL      string
	tokenURL     string
	userInfoURL  string
}

// NewGoogleProvider creates a real Google OAuth2 + PKCE provider.
func NewGoogleProvider(clientID, clientSecret string) SocialProvider {
	return &googleProvider{
		clientID:     strings.TrimSpace(clientID),
		clientSecret: strings.TrimSpace(clientSecret),
		httpClient:   &http.Client{Timeout: 10 * time.Second},
		authURL:      "https://accounts.google.com/o/oauth2/v2/auth",
		tokenURL:     "https://oauth2.googleapis.com/token",
		userInfoURL:  "https://openidconnect.googleapis.com/v1/userinfo",
	}
}

func (p *googleProvider) Name() string { return "google" }

func (p *googleProvider) AuthURL(state, codeChallenge, redirectURI string) string {
	q := url.Values{
		"client_id":             {p.clientID},
		"redirect_uri":          {redirectURI},
		"response_type":         {"code"},
		"scope":                 {"openid email profile"},
		"state":                 {state},
		"code_challenge":        {codeChallenge},
		"code_challenge_method": {"S256"},
		"prompt":                {"select_account"},
	}
	return p.authURL + "?" + q.Encode()
}

func (p *googleProvider) Exchange(ctx context.Context, code, codeVerifier, redirectURI string) (SocialProfile, error) {
	form := url.Values{
		"code":          {code},
		"client_id":     {p.clientID},
		"client_secret": {p.clientSecret},
		"redirect_uri":  {redirectURI},
		"grant_type":    {"authorization_code"},
		"code_verifier": {codeVerifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return SocialProfile{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return SocialProfile{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return SocialProfile{}, fmt.Errorf("google token exchange failed with status %d", resp.StatusCode)
	}
	var tokenResp struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tokenResp); err != nil {
		return SocialProfile{}, err
	}
	if tokenResp.AccessToken == "" {
		return SocialProfile{}, fmt.Errorf("google token response missing access_token")
	}

	uReq, err := http.NewRequestWithContext(ctx, http.MethodGet, p.userInfoURL, nil)
	if err != nil {
		return SocialProfile{}, err
	}
	uReq.Header.Set("Authorization", "Bearer "+tokenResp.AccessToken)
	uResp, err := p.httpClient.Do(uReq)
	if err != nil {
		return SocialProfile{}, err
	}
	defer uResp.Body.Close()
	if uResp.StatusCode < 200 || uResp.StatusCode >= 300 {
		return SocialProfile{}, fmt.Errorf("google userinfo failed with status %d", uResp.StatusCode)
	}
	var info struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(uResp.Body, 1<<20)).Decode(&info); err != nil {
		return SocialProfile{}, err
	}
	return SocialProfile{
		Provider:       "google",
		ProviderUserID: info.Sub,
		Email:          info.Email,
		EmailVerified:  info.EmailVerified,
		Name:           info.Name,
	}, nil
}

type githubProvider struct {
	clientID     string
	clientSecret string
	httpClient   *http.Client
	authURL      string
	tokenURL     string
	userURL      string
	emailsURL    string
}

// NewGitHubProvider creates a real GitHub OAuth2 + PKCE provider.
func NewGitHubProvider(clientID, clientSecret string) SocialProvider {
	return &githubProvider{
		clientID:     strings.TrimSpace(clientID),
		clientSecret: strings.TrimSpace(clientSecret),
		httpClient:   &http.Client{Timeout: 10 * time.Second},
		authURL:      "https://github.com/login/oauth/authorize",
		tokenURL:     "https://github.com/login/oauth/access_token",
		userURL:      "https://api.github.com/user",
		emailsURL:    "https://api.github.com/user/emails",
	}
}

func (p *githubProvider) Name() string { return "github" }

func (p *githubProvider) AuthURL(state, codeChallenge, redirectURI string) string {
	q := url.Values{
		"client_id":             {p.clientID},
		"redirect_uri":          {redirectURI},
		"scope":                 {"read:user user:email"},
		"state":                 {state},
		"code_challenge":        {codeChallenge},
		"code_challenge_method": {"S256"},
	}
	return p.authURL + "?" + q.Encode()
}

func (p *githubProvider) Exchange(ctx context.Context, code, codeVerifier, redirectURI string) (SocialProfile, error) {
	form := url.Values{
		"code":          {code},
		"client_id":     {p.clientID},
		"client_secret": {p.clientSecret},
		"redirect_uri":  {redirectURI},
		"code_verifier": {codeVerifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return SocialProfile{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return SocialProfile{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return SocialProfile{}, fmt.Errorf("github token exchange failed with status %d", resp.StatusCode)
	}
	var tokenResp struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tokenResp); err != nil {
		return SocialProfile{}, err
	}
	if tokenResp.AccessToken == "" {
		return SocialProfile{}, fmt.Errorf("github token response missing access_token")
	}

	uReq, err := http.NewRequestWithContext(ctx, http.MethodGet, p.userURL, nil)
	if err != nil {
		return SocialProfile{}, err
	}
	uReq.Header.Set("Authorization", "Bearer "+tokenResp.AccessToken)
	uReq.Header.Set("Accept", "application/vnd.github+json")
	uResp, err := p.httpClient.Do(uReq)
	if err != nil {
		return SocialProfile{}, err
	}
	defer uResp.Body.Close()
	if uResp.StatusCode < 200 || uResp.StatusCode >= 300 {
		return SocialProfile{}, fmt.Errorf("github user request failed with status %d", uResp.StatusCode)
	}
	var ghUser struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(io.LimitReader(uResp.Body, 1<<20)).Decode(&ghUser); err != nil {
		return SocialProfile{}, err
	}

	email := ghUser.Email
	verified := false

	eReq, err := http.NewRequestWithContext(ctx, http.MethodGet, p.emailsURL, nil)
	if err == nil {
		eReq.Header.Set("Authorization", "Bearer "+tokenResp.AccessToken)
		eReq.Header.Set("Accept", "application/vnd.github+json")
		if eResp, eErr := p.httpClient.Do(eReq); eErr == nil {
			defer eResp.Body.Close()
			if eResp.StatusCode >= 200 && eResp.StatusCode < 300 {
				var emails []struct {
					Email    string `json:"email"`
					Primary  bool   `json:"primary"`
					Verified bool   `json:"verified"`
				}
				if json.NewDecoder(io.LimitReader(eResp.Body, 1<<20)).Decode(&emails) == nil {
					for _, e := range emails {
						if e.Primary && e.Verified {
							email = e.Email
							verified = true
							break
						}
					}
					if !verified {
						for _, e := range emails {
							if e.Verified {
								email = e.Email
								verified = true
								break
							}
						}
					}
				}
			}
		}
	}

	name := strings.TrimSpace(ghUser.Name)
	if name == "" {
		name = ghUser.Login
	}
	return SocialProfile{
		Provider:       "github",
		ProviderUserID: strconv.FormatInt(ghUser.ID, 10),
		Email:          email,
		EmailVerified:  verified,
		Name:           name,
	}, nil
}

type mockSocialProvider struct {
	name string
}

// NewMockSocialProvider creates a local fake OAuth provider for cmd/mock and tests.
// It redirects directly to the callback URL with a deterministic code so the full PKCE + state
// redirect flow works locally without real Google or GitHub credentials.
func NewMockSocialProvider(name string) SocialProvider {
	return &mockSocialProvider{name: strings.ToLower(strings.TrimSpace(name))}
}

func (p *mockSocialProvider) Name() string { return p.name }

func (p *mockSocialProvider) AuthURL(state, _ string, redirectURI string) string {
	q := url.Values{
		"code":  {"mock-code-" + p.name},
		"state": {state},
	}
	return redirectURI + "?" + q.Encode()
}

func (p *mockSocialProvider) Exchange(_ context.Context, code, codeVerifier, _ string) (SocialProfile, error) {
	if strings.TrimSpace(code) == "" || strings.TrimSpace(codeVerifier) == "" {
		return SocialProfile{}, fmt.Errorf("missing code or code_verifier")
	}
	switch p.name {
	case "google":
		return SocialProfile{
			Provider:       "google",
			ProviderUserID: "mock-google-sub-001",
			Email:          "google.demo@example.com",
			EmailVerified:  true,
			Name:           "Google Demo User",
		}, nil
	case "github":
		return SocialProfile{
			Provider:       "github",
			ProviderUserID: "mock-github-id-001",
			Email:          "github.demo@example.com",
			EmailVerified:  true,
			Name:           "GitHub Demo User",
		}, nil
	default:
		return SocialProfile{
			Provider:       p.name,
			ProviderUserID: "mock-" + p.name + "-001",
			Email:          p.name + ".demo@example.com",
			EmailVerified:  true,
			Name:           strings.ToUpper(p.name[:1]) + p.name[1:] + " Demo User",
		}, nil
	}
}
