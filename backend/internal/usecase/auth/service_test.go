package auth_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	"github.com/hgq287/hg-unified/backend/internal/repository/memory"
	authuc "github.com/hgq287/hg-unified/backend/internal/usecase/auth"
)

func newTestAuthService(t *testing.T) (*authuc.Service, *memory.Store) {
	t.Helper()
	store, err := memory.NewSeededStore()
	if err != nil {
		t.Fatalf("seed store: %v", err)
	}
	jwt, err := security.NewEphemeralJWTManager("test-issuer", 15*time.Minute)
	if err != nil {
		t.Fatalf("jwt manager: %v", err)
	}
	return authuc.NewService(store, store.TokenRepo(), store.OAuthRepo(), jwt, 24*time.Hour), store
}

func TestSignUpSignInRefreshRotationAndSignOut(t *testing.T) {
	svc, _ := newTestAuthService(t)
	ctx := context.Background()

	// Sign up
	res, err := svc.SignUp(ctx, authuc.SignUpInput{
		Email:    "NewUser@Example.com",
		Password: "StrongPassword1!",
		Name:     "New User",
	})
	if err != nil {
		t.Fatalf("signup failed: %v", err)
	}
	if res.User.Email != "newuser@example.com" {
		t.Fatalf("expected normalized email, got %q", res.User.Email)
	}
	if res.Tokens.AccessToken == "" || res.Tokens.RefreshToken == "" {
		t.Fatalf("expected access and refresh tokens")
	}

	// Duplicate email returns 409 conflict
	_, err = svc.SignUp(ctx, authuc.SignUpInput{
		Email:    "newuser@example.com",
		Password: "StrongPassword1!",
		Name:     "Duplicate",
	})
	appErr, ok := apperr.As(err)
	if !ok || appErr.Kind != apperr.KindConflict {
		t.Fatalf("expected conflict error, got %v", err)
	}

	// Refresh rotates token
	refreshed, err := svc.Refresh(ctx, res.Tokens.RefreshToken)
	if err != nil {
		t.Fatalf("refresh failed: %v", err)
	}
	if refreshed.Tokens.RefreshToken == res.Tokens.RefreshToken {
		t.Fatalf("expected rotated refresh token")
	}

	// Reusing old refresh token fails and revokes the new token too
	if _, err := svc.Refresh(ctx, res.Tokens.RefreshToken); err == nil {
		t.Fatalf("expected reuse of old refresh token to fail")
	}
	if _, err := svc.Refresh(ctx, refreshed.Tokens.RefreshToken); err == nil {
		t.Fatalf("expected family revocation after reuse")
	}

	// Sign in and sign out
	signedIn, err := svc.SignIn(ctx, authuc.SignInInput{
		Email:    "newuser@example.com",
		Password: "StrongPassword1!",
	})
	if err != nil {
		t.Fatalf("signin failed: %v", err)
	}
	if err := svc.SignOut(ctx, signedIn.Tokens.RefreshToken); err != nil {
		t.Fatalf("signout failed: %v", err)
	}
	if _, err := svc.Refresh(ctx, signedIn.Tokens.RefreshToken); err == nil {
		t.Fatalf("expected revoked token to fail refresh")
	}
}

func TestOAuthPasswordAndAuthorizationCodeGrants(t *testing.T) {
	svc, _ := newTestAuthService(t)
	ctx := context.Background()

	// Password grant with valid client secret
	pair, err := svc.OAuthToken(ctx, authuc.OAuthTokenInput{
		GrantType:    "password",
		ClientID:     memory.DemoClientID,
		ClientSecret: memory.DemoClientSecret,
		Username:     memory.DemoUserEmail,
		Password:     memory.DemoUserPassword,
	})
	if err != nil {
		t.Fatalf("password grant failed: %v", err)
	}
	if pair.AccessToken == "" {
		t.Fatalf("expected access token")
	}

	// Wrong client secret is rejected
	if _, err := svc.OAuthToken(ctx, authuc.OAuthTokenInput{
		GrantType:    "password",
		ClientID:     memory.DemoClientID,
		ClientSecret: "wrong-secret",
		Username:     memory.DemoUserEmail,
		Password:     memory.DemoUserPassword,
	}); err == nil {
		t.Fatalf("expected wrong client secret to fail")
	}

	// Authorization code grant requires authenticated user ID
	if _, err := svc.OAuthAuthorize(ctx, authuc.AuthorizeInput{
		ResponseType: "code",
		ClientID:     memory.DemoClientID,
		RedirectURI:  memory.DemoRedirectURI,
	}); err == nil {
		t.Fatalf("expected missing user id to fail authorize")
	}

	authOut, err := svc.OAuthAuthorize(ctx, authuc.AuthorizeInput{
		UserID:       memory.DemoUserID,
		ResponseType: "code",
		ClientID:     memory.DemoClientID,
		RedirectURI:  memory.DemoRedirectURI,
		State:        "xyz",
	})
	if err != nil {
		t.Fatalf("authorize failed: %v", err)
	}

	codePair, err := svc.OAuthToken(ctx, authuc.OAuthTokenInput{
		GrantType:    "authorization_code",
		ClientID:     memory.DemoClientID,
		ClientSecret: memory.DemoClientSecret,
		Code:         authOut.Code,
		RedirectURI:  memory.DemoRedirectURI,
	})
	if err != nil {
		t.Fatalf("authorization_code grant failed: %v", err)
	}
	if codePair.AccessToken == "" {
		t.Fatalf("expected access token from auth code exchange")
	}

	// Auth code is single-use
	if _, err := svc.OAuthToken(ctx, authuc.OAuthTokenInput{
		GrantType:    "authorization_code",
		ClientID:     memory.DemoClientID,
		ClientSecret: memory.DemoClientSecret,
		Code:         authOut.Code,
		RedirectURI:  memory.DemoRedirectURI,
	}); err == nil {
		t.Fatalf("expected second use of auth code to fail")
	}
}

func TestPasswordResetRevokesSessionsAndIsSingleUse(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	jwtMgr, err := security.NewEphemeralJWTManager("hg-unified-test", 15*time.Minute)
	if err != nil {
		t.Fatalf("jwt manager: %v", err)
	}
	svc := authuc.NewService(store, store.TokenRepo(), store.OAuthRepo(), jwtMgr, 24*time.Hour).
		WithJobs(store.JobRepo()).
		WithAuthTokens(store.AuthTokenRepo())

	res, err := svc.SignUp(ctx, authuc.SignUpInput{
		Email:    "reset@example.com",
		Password: "OldPassword123!",
		Name:     "Reset User",
	})
	if err != nil {
		t.Fatalf("SignUp: %v", err)
	}

	// Unknown email must succeed silently (no enumeration).
	if err := svc.RequestPasswordReset(ctx, "nobody@example.com"); err != nil {
		t.Fatalf("RequestPasswordReset unknown email: %v", err)
	}

	if err := svc.RequestPasswordReset(ctx, "reset@example.com"); err != nil {
		t.Fatalf("RequestPasswordReset known email: %v", err)
	}

	var resetToken string
	for _, j := range store.ListJobs() {
		if j.Kind == authuc.JobKindEmailPasswordReset {
			var p map[string]string
			_ = json.Unmarshal(j.Payload, &p)
			resetToken = p["token"]
			break
		}
	}
	if resetToken == "" {
		t.Fatalf("expected password reset job with token")
	}

	if err := svc.ResetPassword(ctx, resetToken, "NewPassword456!"); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}

	// Reusing the same reset token must fail.
	if err := svc.ResetPassword(ctx, resetToken, "AnotherPass789!"); err == nil {
		t.Fatalf("expected reused reset token to fail")
	}

	// Old refresh token must be revoked.
	if _, err := svc.Refresh(ctx, res.Tokens.RefreshToken); err == nil {
		t.Fatalf("expected old refresh token to be revoked after password reset")
	}

	// New password must sign in cleanly.
	if _, err := svc.SignIn(ctx, authuc.SignInInput{
		Email:    "reset@example.com",
		Password: "NewPassword456!",
	}); err != nil {
		t.Fatalf("SignIn with new password: %v", err)
	}
}

func TestEmailVerificationFlowAndEnforcement(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	jwtMgr, err := security.NewEphemeralJWTManager("hg-unified-test", 15*time.Minute)
	if err != nil {
		t.Fatalf("jwt manager: %v", err)
	}
	svc := authuc.NewService(store, store.TokenRepo(), store.OAuthRepo(), jwtMgr, 24*time.Hour).
		WithJobs(store.JobRepo()).
		WithAuthTokens(store.AuthTokenRepo()).
		WithRequireEmailVerification(true)

	res, err := svc.SignUp(ctx, authuc.SignUpInput{
		Email:    "verify@example.com",
		Password: "Password123!",
		Name:     "Verify User",
	})
	if err != nil {
		t.Fatalf("SignUp: %v", err)
	}

	// Blocked from signing in while unverified when RequireEmailVerification=true.
	if _, err := svc.SignIn(ctx, authuc.SignInInput{
		Email:    "verify@example.com",
		Password: "Password123!",
	}); err == nil {
		t.Fatalf("expected unverified user to be blocked from signing in")
	}

	if err := svc.ResendVerificationEmail(ctx, res.User.ID); err != nil {
		t.Fatalf("ResendVerificationEmail: %v", err)
	}

	var verifyToken string
	for _, j := range store.ListJobs() {
		if j.Kind == authuc.JobKindEmailVerify {
			var p map[string]string
			_ = json.Unmarshal(j.Payload, &p)
			verifyToken = p["token"]
			break
		}
	}
	if verifyToken == "" {
		t.Fatalf("expected email verification token in jobs")
	}

	verifiedUser, err := svc.VerifyEmail(ctx, verifyToken)
	if err != nil {
		t.Fatalf("VerifyEmail: %v", err)
	}
	if verifiedUser.EmailVerifiedAt == nil {
		t.Fatalf("expected EmailVerifiedAt to be set")
	}

	if _, err := svc.SignIn(ctx, authuc.SignInInput{
		Email:    "verify@example.com",
		Password: "Password123!",
	}); err != nil {
		t.Fatalf("SignIn after verification: %v", err)
	}
}

func TestSocialSignInAndSessionManagement(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	jwtMgr, err := security.NewEphemeralJWTManager("hg-unified-test", 15*time.Minute)
	if err != nil {
		t.Fatalf("jwt manager: %v", err)
	}
	svc := authuc.NewService(store, store.TokenRepo(), store.OAuthRepo(), jwtMgr, 24*time.Hour).
		WithIdentities(store.IdentityRepo()).
		WithSocialProvider(authuc.NewMockSocialProvider("google")).
		WithSocialProvider(authuc.NewMockSocialProvider("github"))

	providers := svc.EnabledProviders()
	if len(providers) != 2 || providers[0] != "github" || providers[1] != "google" {
		t.Fatalf("unexpected enabled providers: %v", providers)
	}

	// Google sign-in creates account + session 1
	_, _, verifier1, err := svc.StartSocialAuth("google", "http://localhost/cb")
	if err != nil {
		t.Fatalf("StartSocialAuth google: %v", err)
	}
	g1, err := svc.CompleteSocialAuth(ctx, "google", "mock-code-google", verifier1, "http://localhost/cb")
	if err != nil {
		t.Fatalf("CompleteSocialAuth google 1: %v", err)
	}

	// Second Google sign-in reuses same user and creates session 2
	_, _, verifier2, err := svc.StartSocialAuth("google", "http://localhost/cb")
	if err != nil {
		t.Fatalf("StartSocialAuth google 2: %v", err)
	}
	g2, err := svc.CompleteSocialAuth(ctx, "google", "mock-code-google", verifier2, "http://localhost/cb")
	if err != nil {
		t.Fatalf("CompleteSocialAuth google 2: %v", err)
	}
	if g1.User.ID != g2.User.ID {
		t.Fatalf("expected same user on repeat social sign-in")
	}

	claims2, err := jwtMgr.VerifyAccessToken(g2.Tokens.AccessToken)
	if err != nil || claims2.SessionID == "" {
		t.Fatalf("expected sid claim in access token, err=%v", err)
	}

	sessions, err := svc.ListSessions(ctx, g2.User.ID, claims2.SessionID)
	if err != nil || len(sessions) != 2 {
		t.Fatalf("expected 2 active sessions, got %d (err=%v)", len(sessions), err)
	}

	if err := svc.RevokeOtherSessions(ctx, g2.User.ID, claims2.SessionID); err != nil {
		t.Fatalf("RevokeOtherSessions: %v", err)
	}

	remaining, err := svc.ListSessions(ctx, g2.User.ID, claims2.SessionID)
	if err != nil || len(remaining) != 1 || !remaining[0].Current {
		t.Fatalf("expected only current session remaining, got %+v (err=%v)", remaining, err)
	}
}
