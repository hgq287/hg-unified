package auth

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	"github.com/hgq287/hg-unified/backend/internal/platform/validation"
	audituc "github.com/hgq287/hg-unified/backend/internal/usecase/audit"
)

// JobKindEmailWelcome is the background job kind queued after a user signs up.
const JobKindEmailWelcome = "email.welcome"

// SignUpInput holds fields for creating an account.
type SignUpInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

// SignInInput holds fields for signing in with email and password.
type SignInInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// AuthorizeInput holds query parameters for GET /v1/oauth/authorize.
type AuthorizeInput struct {
	UserID       string
	ResponseType string
	ClientID     string
	RedirectURI  string
	Scope        string
	State        string
}

// AuthorizeOutput is returned after issuing an authorization code.
type AuthorizeOutput struct {
	Code        string `json:"code"`
	State       string `json:"state,omitempty"`
	RedirectURI string `json:"redirect_uri"`
}

// OAuthTokenInput holds fields for POST /v1/oauth/token.
type OAuthTokenInput struct {
	GrantType    string `json:"grant_type"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	Username     string `json:"username"`
	Password     string `json:"password"`
	Code         string `json:"code"`
	RedirectURI  string `json:"redirect_uri"`
	RefreshToken string `json:"refresh_token"`
}

// Service handles authentication and OAuth2 business rules.
type Service struct {
	users      domain.UserRepository
	tokens     domain.RefreshTokenRepository
	oauth      domain.OAuthRepository
	jwt        *security.JWTManager
	refreshTTL time.Duration
	audit      *audituc.Service
	jobs       domain.JobRepository
}

// NewService creates a new auth use case service.
func NewService(
	users domain.UserRepository,
	tokens domain.RefreshTokenRepository,
	oauth domain.OAuthRepository,
	jwt *security.JWTManager,
	refreshTTL time.Duration,
) *Service {
	return &Service{
		users:      users,
		tokens:     tokens,
		oauth:      oauth,
		jwt:        jwt,
		refreshTTL: refreshTTL,
	}
}

// WithAudit attaches an optional audit log service.
func (s *Service) WithAudit(audit *audituc.Service) *Service {
	s.audit = audit
	return s
}

// WithJobs attaches an optional background job repository for welcome emails.
func (s *Service) WithJobs(jobs domain.JobRepository) *Service {
	s.jobs = jobs
	return s
}

// SignUp registers a new user and issues a fresh access + refresh token pair.
func (s *Service) SignUp(ctx context.Context, in SignUpInput) (domain.AuthResult, error) {
	details := map[string]string{}
	email := validation.NormalizeEmail(in.Email)
	name := strings.TrimSpace(in.Name)

	if !validation.IsValidEmail(email) {
		details["email"] = "Enter a valid email address."
	}
	if len(in.Password) < 8 {
		details["password"] = "Password must be at least 8 characters long."
	}
	if len(name) < 2 || len(name) > 100 {
		details["name"] = "Name must be between 2 and 100 characters."
	}
	if len(details) > 0 {
		return domain.AuthResult{}, apperr.Validation("Please check the highlighted fields.", details)
	}

	hash, err := security.HashPassword(in.Password)
	if err != nil {
		return domain.AuthResult{}, apperr.Internal("Could not create account.", err)
	}

	now := time.Now().UTC()
	user := domain.User{
		ID:           uuid.NewString(),
		Email:        email,
		Name:         name,
		Role:         domain.RoleMember,
		PasswordHash: hash,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	created, err := s.users.Create(ctx, user)
	if err != nil {
		return domain.AuthResult{}, err
	}

	pair, err := s.issueTokens(ctx, created, "")
	if err != nil {
		return domain.AuthResult{}, err
	}

	s.audit.Record(ctx, created.ID, "auth.signup", "user", created.ID, map[string]any{
		"email": created.Email,
		"role":  created.Role,
	})

	if s.jobs != nil {
		payload, _ := json.Marshal(map[string]string{
			"user_id": created.ID,
			"email":   created.Email,
			"name":    created.Name,
		})
		_, _ = s.jobs.Enqueue(ctx, domain.Job{
			ID:          uuid.NewString(),
			Kind:        JobKindEmailWelcome,
			Payload:     payload,
			Status:      domain.JobStatusPending,
			MaxAttempts: 5,
			RunAt:       now,
			CreatedAt:   now,
			UpdatedAt:   now,
		})
	}

	return domain.AuthResult{User: created, Tokens: pair}, nil
}

// SignIn checks email and password and issues a fresh access + refresh token pair.
func (s *Service) SignIn(ctx context.Context, in SignInInput) (domain.AuthResult, error) {
	details := map[string]string{}
	email := validation.NormalizeEmail(in.Email)
	if !validation.IsValidEmail(email) {
		details["email"] = "Enter a valid email address."
	}
	if strings.TrimSpace(in.Password) == "" {
		details["password"] = "Password is required."
	}
	if len(details) > 0 {
		return domain.AuthResult{}, apperr.Validation("Please check the highlighted fields.", details)
	}

	user, err := s.users.FindByEmail(ctx, email)
	if err != nil {
		if appErr, ok := apperr.As(err); ok && appErr.Kind == apperr.KindNotFound {
			return domain.AuthResult{}, apperr.Unauthorized("Wrong email or password.")
		}
		return domain.AuthResult{}, err
	}

	if !security.CheckPassword(user.PasswordHash, in.Password) {
		return domain.AuthResult{}, apperr.Unauthorized("Wrong email or password.")
	}

	pair, err := s.issueTokens(ctx, user, "")
	if err != nil {
		return domain.AuthResult{}, err
	}

	s.audit.Record(ctx, user.ID, "auth.signin", "user", user.ID, map[string]any{
		"email": user.Email,
	})

	return domain.AuthResult{User: user, Tokens: pair}, nil
}

// Refresh rotates a valid refresh token and issues a new token pair.
func (s *Service) Refresh(ctx context.Context, rawRefreshToken string) (domain.AuthResult, error) {
	raw := strings.TrimSpace(rawRefreshToken)
	if raw == "" {
		return domain.AuthResult{}, apperr.Unauthorized("Refresh token is required.")
	}

	hash := security.SHA256Hex(raw)
	stored, err := s.tokens.FindByHash(ctx, hash)
	if err != nil {
		if appErr, ok := apperr.As(err); ok && appErr.Kind == apperr.KindNotFound {
			return domain.AuthResult{}, apperr.Unauthorized("Refresh token is invalid.")
		}
		return domain.AuthResult{}, err
	}

	if stored.RevokedAt != nil {
		// Reuse of a revoked token signals possible theft, so revoke all sessions for this user.
		_ = s.tokens.RevokeAllForUser(ctx, stored.UserID)
		return domain.AuthResult{}, apperr.Unauthorized("Refresh token was already used or revoked.")
	}
	if time.Now().UTC().After(stored.ExpiresAt) {
		return domain.AuthResult{}, apperr.Unauthorized("Refresh token has expired.")
	}

	if err := s.tokens.RevokeByHash(ctx, hash); err != nil {
		return domain.AuthResult{}, err
	}

	user, err := s.users.FindByID(ctx, stored.UserID)
	if err != nil {
		return domain.AuthResult{}, apperr.Unauthorized("Account not found.")
	}

	pair, err := s.issueTokens(ctx, user, stored.ClientID)
	if err != nil {
		return domain.AuthResult{}, err
	}

	return domain.AuthResult{User: user, Tokens: pair}, nil
}

// SignOut revokes the given refresh token.
func (s *Service) SignOut(ctx context.Context, rawRefreshToken string) error {
	raw := strings.TrimSpace(rawRefreshToken)
	if raw == "" {
		return apperr.BadRequest("Refresh token is required.")
	}
	hash := security.SHA256Hex(raw)

	var actorID string
	if stored, err := s.tokens.FindByHash(ctx, hash); err == nil {
		actorID = stored.UserID
	}

	if err := s.tokens.RevokeByHash(ctx, hash); err != nil {
		// Treat missing tokens as already signed out.
		if appErr, ok := apperr.As(err); ok && appErr.Kind == apperr.KindNotFound {
			return nil
		}
		return err
	}

	s.audit.Record(ctx, actorID, "auth.signout", "user", actorID, nil)
	return nil
}

// OAuthAuthorize issues a short-lived authorization code for the signed-in user.
func (s *Service) OAuthAuthorize(ctx context.Context, in AuthorizeInput) (AuthorizeOutput, error) {
	if strings.TrimSpace(in.UserID) == "" {
		return AuthorizeOutput{}, apperr.Unauthorized("You must be signed in to authorize an application.")
	}
	if in.ResponseType != "code" {
		return AuthorizeOutput{}, apperr.BadRequest("Only response_type=code is supported.")
	}
	if strings.TrimSpace(in.ClientID) == "" || strings.TrimSpace(in.RedirectURI) == "" {
		return AuthorizeOutput{}, apperr.BadRequest("client_id and redirect_uri are required.")
	}

	client, err := s.oauth.FindClientByClientID(ctx, in.ClientID)
	if err != nil {
		return AuthorizeOutput{}, apperr.BadRequest("Unknown OAuth client.")
	}
	if !slices.Contains(client.Grants, "authorization_code") {
		return AuthorizeOutput{}, apperr.BadRequest("This client cannot use authorization_code grant.")
	}
	if !slices.Contains(client.RedirectURIs, in.RedirectURI) {
		return AuthorizeOutput{}, apperr.BadRequest("Redirect URI is not allowed for this client.")
	}

	rawCode, err := security.GenerateRandomToken(32)
	if err != nil {
		return AuthorizeOutput{}, apperr.Internal("Could not generate authorization code.", err)
	}

	now := time.Now().UTC()
	code := domain.AuthCode{
		CodeHash:    security.SHA256Hex(rawCode),
		ClientID:    client.ClientID,
		UserID:      in.UserID,
		RedirectURI: in.RedirectURI,
		Scope:       strings.TrimSpace(in.Scope),
		ExpiresAt:   now.Add(5 * time.Minute),
		CreatedAt:   now,
	}
	if err := s.oauth.SaveAuthCode(ctx, code); err != nil {
		return AuthorizeOutput{}, err
	}

	return AuthorizeOutput{
		Code:        rawCode,
		State:       in.State,
		RedirectURI: in.RedirectURI,
	}, nil
}

// OAuthToken handles password, authorization_code, and refresh_token grants.
func (s *Service) OAuthToken(ctx context.Context, in OAuthTokenInput) (domain.TokenPair, error) {
	if strings.TrimSpace(in.ClientID) == "" || strings.TrimSpace(in.ClientSecret) == "" {
		return domain.TokenPair{}, apperr.Unauthorized("Client credentials are required.")
	}

	client, err := s.oauth.FindClientByClientID(ctx, in.ClientID)
	if err != nil || !security.CheckPassword(client.ClientSecretHash, in.ClientSecret) {
		return domain.TokenPair{}, apperr.Unauthorized("Invalid client credentials.")
	}
	if !slices.Contains(client.Grants, in.GrantType) {
		return domain.TokenPair{}, apperr.BadRequest("This grant type is not allowed for the client.")
	}

	switch in.GrantType {
	case "password":
		email := validation.NormalizeEmail(in.Username)
		user, err := s.users.FindByEmail(ctx, email)
		if err != nil || !security.CheckPassword(user.PasswordHash, in.Password) {
			return domain.TokenPair{}, apperr.Unauthorized("Wrong username or password.")
		}
		return s.issueTokens(ctx, user, client.ClientID)

	case "authorization_code":
		if strings.TrimSpace(in.Code) == "" || strings.TrimSpace(in.RedirectURI) == "" {
			return domain.TokenPair{}, apperr.BadRequest("code and redirect_uri are required.")
		}
		consumed, err := s.oauth.ConsumeAuthCode(ctx, security.SHA256Hex(in.Code))
		if err != nil {
			return domain.TokenPair{}, apperr.Unauthorized("Authorization code is invalid or already used.")
		}
		if consumed.ClientID != client.ClientID || consumed.RedirectURI != in.RedirectURI {
			return domain.TokenPair{}, apperr.Unauthorized("Authorization code does not match this client or redirect URI.")
		}
		if time.Now().UTC().After(consumed.ExpiresAt) {
			return domain.TokenPair{}, apperr.Unauthorized("Authorization code has expired.")
		}
		user, err := s.users.FindByID(ctx, consumed.UserID)
		if err != nil {
			return domain.TokenPair{}, apperr.Unauthorized("Account not found.")
		}
		return s.issueTokens(ctx, user, client.ClientID)

	case "refresh_token":
		res, err := s.Refresh(ctx, in.RefreshToken)
		if err != nil {
			return domain.TokenPair{}, err
		}
		return res.Tokens, nil

	default:
		return domain.TokenPair{}, apperr.BadRequest("Unsupported grant_type.")
	}
}

func (s *Service) issueTokens(ctx context.Context, user domain.User, clientID string) (domain.TokenPair, error) {
	accessToken, expiresIn, err := s.jwt.SignAccessToken(user.ID, user.Email, user.Role)
	if err != nil {
		return domain.TokenPair{}, apperr.Internal("Could not create access token.", err)
	}

	rawRefresh, err := security.GenerateRandomToken(48)
	if err != nil {
		return domain.TokenPair{}, apperr.Internal("Could not create refresh token.", err)
	}

	now := time.Now().UTC()
	rt := domain.RefreshToken{
		ID:        uuid.NewString(),
		TokenHash: security.SHA256Hex(rawRefresh),
		UserID:    user.ID,
		ClientID:  clientID,
		ExpiresAt: now.Add(s.refreshTTL),
		CreatedAt: now,
	}
	if err := s.tokens.Save(ctx, rt); err != nil {
		return domain.TokenPair{}, err
	}

	return domain.TokenPair{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		TokenType:    "Bearer",
		ExpiresIn:    expiresIn,
	}, nil
}
