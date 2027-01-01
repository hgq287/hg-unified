package security

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestJWTVerifyIssuerAndExpiration(t *testing.T) {
	mgr, err := NewEphemeralJWTManager("hg-unified", 15*time.Minute)
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}

	tok, _, err := mgr.SignAccessToken("user-1", "u@example.com", "admin")
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	claims, err := mgr.VerifyAccessToken(tok)
	if err != nil || claims.Subject != "user-1" || claims.Role != "admin" {
		t.Fatalf("verify valid token failed: claims=%+v err=%v", claims, err)
	}

	// Token with wrong issuer must be rejected.
	wrongIss := jwt.NewWithClaims(jwt.SigningMethodRS256, AccessClaims{
		Email: "u@example.com",
		Role:  "admin",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "other-service",
			Subject:   "user-1",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(10 * time.Minute)),
		},
	})
	signedWrongIss, err := wrongIss.SignedString(mgr.privateKey)
	if err != nil {
		t.Fatalf("sign wrong issuer: %v", err)
	}
	if _, err := mgr.VerifyAccessToken(signedWrongIss); err == nil {
		t.Fatal("expected wrong issuer token to fail verification")
	}

	// Token missing exp must be rejected.
	noExp := jwt.NewWithClaims(jwt.SigningMethodRS256, AccessClaims{
		Email: "u@example.com",
		Role:  "member",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:  "hg-unified",
			Subject: "user-1",
		},
	})
	signedNoExp, err := noExp.SignedString(mgr.privateKey)
	if err != nil {
		t.Fatalf("sign no exp: %v", err)
	}
	if _, err := mgr.VerifyAccessToken(signedNoExp); err == nil {
		t.Fatal("expected token without exp to fail verification")
	}
}
