package auth

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/reqmeta"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	"github.com/hgq287/hg-unified/backend/internal/platform/validation"
	audituc "github.com/hgq287/hg-unified/backend/internal/usecase/audit"
	teamuc "github.com/hgq287/hg-unified/backend/internal/usecase/team"
	uploaduc "github.com/hgq287/hg-unified/backend/internal/usecase/upload"
)

const (
	JobKindEmailWelcome       = "email.welcome"
	JobKindEmailPasswordReset = "email.password_reset"
	JobKindEmailVerify        = "email.verify"

	passwordResetTTL = 30 * time.Minute
	emailVerifyTTL   = 24 * time.Hour
)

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

// Service handles authentication, password reset, email verification, social sign-in, and session management.
type Service struct {
	users                    domain.UserRepository
	tokens                   domain.RefreshTokenRepository
	oauth                    domain.OAuthRepository
	jwt                      *security.JWTManager
	refreshTTL               time.Duration
	audit                    *audituc.Service
	jobs                     domain.JobRepository
	authTokens               domain.AuthTokenRepository
	identities               domain.UserIdentityRepository
	socialProviders          map[string]SocialProvider
	teams                    *teamuc.Service
	uploads                  *uploaduc.Service
	requireEmailVerification bool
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
		users:           users,
		tokens:          tokens,
		oauth:           oauth,
		jwt:             jwt,
		refreshTTL:      refreshTTL,
		socialProviders: make(map[string]SocialProvider),
	}
}

// WithTeams attaches an optional team service so every new user receives a personal team.
func (s *Service) WithTeams(teams *teamuc.Service) *Service {
	s.teams = teams
	return s
}

// WithUploads attaches an optional upload service to populate signed avatar URLs on auth responses.
func (s *Service) WithUploads(uploads *uploaduc.Service) *Service {
	s.uploads = uploads
	return s
}

// WithAudit attaches an optional audit log service.
func (s *Service) WithAudit(audit *audituc.Service) *Service {
	s.audit = audit
	return s
}

// WithJobs attaches an optional background job repository for outbound emails.
func (s *Service) WithJobs(jobs domain.JobRepository) *Service {
	s.jobs = jobs
	return s
}

// WithAuthTokens attaches the single-use token store for password reset and email verification.
func (s *Service) WithAuthTokens(repo domain.AuthTokenRepository) *Service {
	s.authTokens = repo
	return s
}

// WithIdentities attaches the social identity repository.
func (s *Service) WithIdentities(repo domain.UserIdentityRepository) *Service {
	s.identities = repo
	return s
}

// WithRequireEmailVerification blocks password sign-in until the user verifies their email address.
func (s *Service) WithRequireEmailVerification(required bool) *Service {
	s.requireEmailVerification = required
	return s
}

// WithSocialProvider enables a social OAuth provider (such as Google or GitHub).
func (s *Service) WithSocialProvider(p SocialProvider) *Service {
	if p != nil && strings.TrimSpace(p.Name()) != "" {
		s.socialProviders[strings.ToLower(strings.TrimSpace(p.Name()))] = p
	}
	return s
}

// EnabledProviders returns the sorted list of enabled social provider names.
func (s *Service) EnabledProviders() []string {
	out := make([]string, 0, len(s.socialProviders))
	for name := range s.socialProviders {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// SignUp registers a new user, queues welcome and verification emails, and issues tokens.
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

	pair, err := s.issueTokens(ctx, created, "", "")
	if err != nil {
		return domain.AuthResult{}, err
	}

	if s.teams != nil {
		if _, teamErr := s.teams.EnsurePersonalTeam(ctx, created); teamErr != nil {
			return domain.AuthResult{}, teamErr
		}
	}
	s.audit.Record(ctx, created.ID, "auth.signup", "user", created.ID, map[string]any{
		"email": created.Email,
		"role":  created.Role,
	})

	s.enqueueEmailJob(ctx, JobKindEmailWelcome, map[string]string{
		"user_id": created.ID,
		"email":   created.Email,
		"name":    created.Name,
	})

	_ = s.issueEmailVerificationToken(ctx, created)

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

	if s.requireEmailVerification && user.EmailVerifiedAt == nil {
		return domain.AuthResult{}, apperr.Forbidden("Please verify your email address before signing in.")
	}

	pair, err := s.issueTokens(ctx, user, "", "")
	if err != nil {
		return domain.AuthResult{}, err
	}

	s.audit.Record(ctx, user.ID, "auth.signin", "user", user.ID, map[string]any{
		"email": user.Email,
	})

	return domain.AuthResult{User: user, Tokens: pair}, nil
}

// Refresh rotates a valid refresh token while preserving its session family.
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

	familyID := stored.FamilyID
	if familyID == "" {
		familyID = stored.ID
	}
	pair, err := s.issueTokens(ctx, user, stored.ClientID, familyID)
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
		if appErr, ok := apperr.As(err); ok && appErr.Kind == apperr.KindNotFound {
			return nil
		}
		return err
	}

	s.audit.Record(ctx, actorID, "auth.signout", "user", actorID, nil)
	return nil
}

// RequestPasswordReset creates a single-use 30-minute reset token and queues an email.
// It always returns nil for unknown emails to prevent account enumeration.
func (s *Service) RequestPasswordReset(ctx context.Context, email string) error {
	normalized := validation.NormalizeEmail(email)
	if !validation.IsValidEmail(normalized) || s.authTokens == nil {
		return nil
	}

	user, err := s.users.FindByEmail(ctx, normalized)
	if err != nil {
		return nil
	}

	now := time.Now().UTC()
	_ = s.authTokens.InvalidateForUser(ctx, user.ID, domain.AuthTokenPurposePasswordReset, now)

	rawToken, err := security.GenerateRandomToken(32)
	if err != nil {
		return apperr.Internal("Could not create password reset token.", err)
	}
	if err := s.authTokens.Save(ctx, domain.AuthToken{
		ID:        uuid.NewString(),
		TokenHash: security.SHA256Hex(rawToken),
		UserID:    user.ID,
		Purpose:   domain.AuthTokenPurposePasswordReset,
		ExpiresAt: now.Add(passwordResetTTL),
		CreatedAt: now,
	}); err != nil {
		return err
	}

	s.enqueueEmailJob(ctx, JobKindEmailPasswordReset, map[string]string{
		"user_id": user.ID,
		"email":   user.Email,
		"name":    user.Name,
		"token":   rawToken,
	})

	s.audit.Record(ctx, user.ID, "auth.password_reset_requested", "user", user.ID, map[string]any{
		"email": user.Email,
	})
	return nil
}

// ResetPassword consumes a single-use reset token, updates the password, and revokes all sessions.
func (s *Service) ResetPassword(ctx context.Context, rawToken, newPassword string) error {
	details := map[string]string{}
	if strings.TrimSpace(rawToken) == "" {
		details["token"] = "Reset token is required."
	}
	if len(newPassword) < 8 {
		details["password"] = "Password must be at least 8 characters long."
	}
	if len(details) > 0 {
		return apperr.Validation("Please check the highlighted fields.", details)
	}
	if s.authTokens == nil {
		return apperr.Internal("Password reset is not configured.", nil)
	}

	now := time.Now().UTC()
	tok, err := s.authTokens.ConsumeByHash(ctx, security.SHA256Hex(strings.TrimSpace(rawToken)), domain.AuthTokenPurposePasswordReset, now)
	if err != nil {
		return err
	}

	hash, err := security.HashPassword(newPassword)
	if err != nil {
		return apperr.Internal("Could not update password.", err)
	}
	if err := s.users.UpdatePassword(ctx, tok.UserID, hash, now); err != nil {
		return err
	}
	if err := s.tokens.RevokeAllForUser(ctx, tok.UserID); err != nil {
		return err
	}

	s.audit.Record(ctx, tok.UserID, "auth.password_reset_completed", "user", tok.UserID, nil)
	return nil
}

// VerifyEmail consumes a single-use verification token and marks the user's email as verified.
func (s *Service) VerifyEmail(ctx context.Context, rawToken string) (domain.User, error) {
	if strings.TrimSpace(rawToken) == "" {
		return domain.User{}, apperr.Validation("Please check the highlighted fields.", map[string]string{
			"token": "Verification token is required.",
		})
	}
	if s.authTokens == nil {
		return domain.User{}, apperr.Internal("Email verification is not configured.", nil)
	}

	now := time.Now().UTC()
	tok, err := s.authTokens.ConsumeByHash(ctx, security.SHA256Hex(strings.TrimSpace(rawToken)), domain.AuthTokenPurposeEmailVerify, now)
	if err != nil {
		return domain.User{}, err
	}

	user, err := s.users.MarkEmailVerified(ctx, tok.UserID, now)
	if err != nil {
		return domain.User{}, err
	}

	s.audit.Record(ctx, user.ID, "auth.email_verified", "user", user.ID, map[string]any{
		"email": user.Email,
	})
	return user, nil
}

// ResendVerificationEmail issues a fresh email verification token for an unverified signed-in user.
func (s *Service) ResendVerificationEmail(ctx context.Context, userID string) error {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.EmailVerifiedAt != nil {
		return nil
	}
	if err := s.issueEmailVerificationToken(ctx, user); err != nil {
		return err
	}
	s.audit.Record(ctx, user.ID, "auth.email_verification_resent", "user", user.ID, map[string]any{
		"email": user.Email,
	})
	return nil
}

// StartSocialAuth generates state and PKCE verifier and returns the provider authorization URL.
func (s *Service) StartSocialAuth(providerName, redirectURI string) (authURL, state, codeVerifier string, err error) {
	p, ok := s.socialProviders[strings.ToLower(strings.TrimSpace(providerName))]
	if !ok {
		return "", "", "", apperr.NotFound("Social sign-in provider is not enabled.")
	}
	state, err = security.GenerateRandomToken(24)
	if err != nil {
		return "", "", "", apperr.Internal("Could not generate OAuth state.", err)
	}
	codeVerifier, err = security.GenerateRandomToken(32)
	if err != nil {
		return "", "", "", apperr.Internal("Could not generate PKCE verifier.", err)
	}
	challenge := PKCEChallenge(codeVerifier)
	return p.AuthURL(state, challenge, redirectURI), state, codeVerifier, nil
}

// CompleteSocialAuth exchanges the OAuth callback code, links or creates the user, and issues tokens.
func (s *Service) CompleteSocialAuth(ctx context.Context, providerName, code, codeVerifier, redirectURI string) (domain.AuthResult, error) {
	name := strings.ToLower(strings.TrimSpace(providerName))
	p, ok := s.socialProviders[name]
	if !ok {
		return domain.AuthResult{}, apperr.NotFound("Social sign-in provider is not enabled.")
	}
	if strings.TrimSpace(code) == "" {
		return domain.AuthResult{}, apperr.BadRequest("Authorization code is required.")
	}

	profile, err := p.Exchange(ctx, code, codeVerifier, redirectURI)
	if err != nil {
		return domain.AuthResult{}, apperr.Unauthorized("Could not complete social sign-in.")
	}
	if strings.TrimSpace(profile.ProviderUserID) == "" {
		return domain.AuthResult{}, apperr.Unauthorized("Provider did not return a user ID.")
	}

	now := time.Now().UTC()
	var user domain.User
	var found bool

	if s.identities != nil {
		if ident, findErr := s.identities.FindByProvider(ctx, name, profile.ProviderUserID); findErr == nil {
			u, uErr := s.users.FindByID(ctx, ident.UserID)
			if uErr == nil {
				user = u
				found = true
			}
		}
	}

	email := validation.NormalizeEmail(profile.Email)
	if !found && profile.EmailVerified && validation.IsValidEmail(email) {
		if existing, findErr := s.users.FindByEmail(ctx, email); findErr == nil {
			user = existing
			found = true
			if user.EmailVerifiedAt == nil {
				if verified, vErr := s.users.MarkEmailVerified(ctx, user.ID, now); vErr == nil {
					user = verified
				}
			}
		}
	}

	if !found {
		if !validation.IsValidEmail(email) {
			return domain.AuthResult{}, apperr.BadRequest("Social provider account does not have a valid email address.")
		}
		displayName := strings.TrimSpace(profile.Name)
		if len(displayName) < 2 {
			displayName = strings.Split(email, "@")[0]
		}
		randomSecret, err := security.GenerateRandomToken(32)
		if err != nil {
			return domain.AuthResult{}, apperr.Internal("Could not create social account.", err)
		}
		pwHash, err := security.HashPassword(randomSecret)
		if err != nil {
			return domain.AuthResult{}, apperr.Internal("Could not create social account.", err)
		}
		var verifiedAt *time.Time
		if profile.EmailVerified {
			t := now
			verifiedAt = &t
		}
		created, err := s.users.Create(ctx, domain.User{
			ID:              uuid.NewString(),
			Email:           email,
			Name:            displayName,
			Role:            domain.RoleMember,
			PasswordHash:    pwHash,
			EmailVerifiedAt: verifiedAt,
			CreatedAt:       now,
			UpdatedAt:       now,
		})
		if err != nil {
			return domain.AuthResult{}, err
		}
		user = created
	}

	if s.identities != nil {
		_ = s.identities.Save(ctx, domain.UserIdentity{
			ID:             uuid.NewString(),
			UserID:         user.ID,
			Provider:       name,
			ProviderUserID: profile.ProviderUserID,
			Email:          email,
			CreatedAt:      now,
		})
	}

	pair, err := s.issueTokens(ctx, user, "oauth:"+name, "")
	if err != nil {
		return domain.AuthResult{}, err
	}

	s.audit.Record(ctx, user.ID, "auth.oauth_signin", "user", user.ID, map[string]any{
		"provider": name,
		"email":    user.Email,
	})
	return domain.AuthResult{User: user, Tokens: pair}, nil
}

// ListSessions returns active sessions for the signed-in user, marking the current one.
func (s *Service) ListSessions(ctx context.Context, userID, currentSessionID string) ([]domain.Session, error) {
	rows, err := s.tokens.ListActiveSessionsForUser(ctx, userID, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	sessions := make([]domain.Session, 0, len(rows))
	for _, r := range rows {
		fid := r.FamilyID
		if fid == "" {
			fid = r.ID
		}
		sessions = append(sessions, domain.Session{
			ID:         fid,
			UserAgent:  r.UserAgent,
			IPAddress:  r.IPAddress,
			CreatedAt:  r.CreatedAt,
			LastUsedAt: r.LastUsedAt,
			ExpiresAt:  r.ExpiresAt,
			Current:    currentSessionID != "" && fid == currentSessionID,
		})
	}
	return sessions, nil
}

// RevokeSession signs out a single session belonging to userID.
func (s *Service) RevokeSession(ctx context.Context, userID, sessionID string) error {
	if strings.TrimSpace(sessionID) == "" {
		return apperr.BadRequest("Session ID is required.")
	}
	if err := s.tokens.RevokeFamilyForUser(ctx, userID, strings.TrimSpace(sessionID)); err != nil {
		return err
	}
	s.audit.Record(ctx, userID, "auth.session_revoked", "session", sessionID, nil)
	return nil
}

// RevokeOtherSessions signs out all sessions for userID except currentSessionID.
func (s *Service) RevokeOtherSessions(ctx context.Context, userID, currentSessionID string) error {
	if err := s.tokens.RevokeOtherFamiliesForUser(ctx, userID, currentSessionID); err != nil {
		return err
	}
	s.audit.Record(ctx, userID, "auth.sessions_revoked_others", "user", userID, map[string]any{
		"kept_session_id": currentSessionID,
	})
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
		return s.issueTokens(ctx, user, client.ClientID, "")

	case "authorization_code":
		if strings.TrimSpace(in.Code) == "" || strings.TrimSpace(in.RedirectURI) == "" {
			return domain.TokenPair{}, apperr.BadRequest("code and redirect_uri are required.")
		}
		codeHash := security.SHA256Hex(in.Code)
		authCode, err := s.oauth.ConsumeAuthCode(ctx, codeHash)
		if err != nil {
			return domain.TokenPair{}, apperr.BadRequest("Authorization code is invalid or already used.")
		}
		if authCode.ClientID != client.ClientID || authCode.RedirectURI != in.RedirectURI {
			return domain.TokenPair{}, apperr.BadRequest("Authorization code does not match client or redirect_uri.")
		}
		if time.Now().UTC().After(authCode.ExpiresAt) {
			return domain.TokenPair{}, apperr.BadRequest("Authorization code has expired.")
		}
		user, err := s.users.FindByID(ctx, authCode.UserID)
		if err != nil {
			return domain.TokenPair{}, apperr.Unauthorized("Account not found.")
		}
		return s.issueTokens(ctx, user, client.ClientID, "")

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

func (s *Service) issueEmailVerificationToken(ctx context.Context, user domain.User) error {
	if s.authTokens == nil {
		return nil
	}
	now := time.Now().UTC()
	_ = s.authTokens.InvalidateForUser(ctx, user.ID, domain.AuthTokenPurposeEmailVerify, now)

	rawToken, err := security.GenerateRandomToken(32)
	if err != nil {
		return apperr.Internal("Could not create email verification token.", err)
	}
	if err := s.authTokens.Save(ctx, domain.AuthToken{
		ID:        uuid.NewString(),
		TokenHash: security.SHA256Hex(rawToken),
		UserID:    user.ID,
		Purpose:   domain.AuthTokenPurposeEmailVerify,
		ExpiresAt: now.Add(emailVerifyTTL),
		CreatedAt: now,
	}); err != nil {
		return err
	}

	s.enqueueEmailJob(ctx, JobKindEmailVerify, map[string]string{
		"user_id": user.ID,
		"email":   user.Email,
		"name":    user.Name,
		"token":   rawToken,
	})
	return nil
}

func (s *Service) enqueueEmailJob(ctx context.Context, kind string, data map[string]string) {
	if s.jobs == nil {
		return
	}
	now := time.Now().UTC()
	payload, _ := json.Marshal(data)
	_, _ = s.jobs.Enqueue(ctx, domain.Job{
		ID:          uuid.NewString(),
		Kind:        kind,
		Payload:     payload,
		Status:      domain.JobStatusPending,
		MaxAttempts: 5,
		RunAt:       now,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
}

func (s *Service) issueTokens(ctx context.Context, user domain.User, clientID, familyID string) (domain.TokenPair, error) {
	if familyID == "" {
		familyID = uuid.NewString()
	}
	accessToken, expiresIn, err := s.jwt.SignAccessTokenForSession(user.ID, user.Email, user.Role, familyID)
	if err != nil {
		return domain.TokenPair{}, apperr.Internal("Could not issue access token.", err)
	}
	rawRefresh, err := security.GenerateRandomToken(48)
	if err != nil {
		return domain.TokenPair{}, apperr.Internal("Could not issue refresh token.", err)
	}

	meta := reqmeta.FromContext(ctx)
	now := time.Now().UTC()
	rt := domain.RefreshToken{
		ID:         uuid.NewString(),
		FamilyID:   familyID,
		TokenHash:  security.SHA256Hex(rawRefresh),
		UserID:     user.ID,
		ClientID:   clientID,
		UserAgent:  meta.UserAgent,
		IPAddress:  meta.IPAddress,
		LastUsedAt: now,
		ExpiresAt:  now.Add(s.refreshTTL),
		CreatedAt:  now,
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
