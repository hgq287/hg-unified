package auth_test

import (
	"context"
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
