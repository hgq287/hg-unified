package security

import (
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// AccessClaims are the JWT claims stored inside RS256 access tokens.
type AccessClaims struct {
	Email string `json:"email"`
	Role      string `json:"role"`
	SessionID string `json:"sid,omitempty"`
	jwt.RegisteredClaims
}

// JWTManager signs and verifies RS256 access tokens.
type JWTManager struct {
	issuer     string
	privateKey *rsa.PrivateKey
	publicKey  *rsa.PublicKey
	accessTTL  time.Duration
}

// NewJWTManagerFromPEM loads an RS256 key pair from PEM strings or PEM file paths.
func NewJWTManagerFromPEM(issuer, privPEM, privFile, pubPEM, pubFile string, accessTTL time.Duration) (*JWTManager, error) {
	privBytes, err := loadKeyBytes(privPEM, privFile)
	if err != nil {
		return nil, fmt.Errorf("load private key: %w", err)
	}
	pubBytes, err := loadKeyBytes(pubPEM, pubFile)
	if err != nil {
		return nil, fmt.Errorf("load public key: %w", err)
	}

	privKey, err := jwt.ParseRSAPrivateKeyFromPEM(privBytes)
	if err != nil {
		return nil, fmt.Errorf("parse rsa private key: %w", err)
	}
	pubKey, err := jwt.ParseRSAPublicKeyFromPEM(pubBytes)
	if err != nil {
		return nil, fmt.Errorf("parse rsa public key: %w", err)
	}
	if !privKey.PublicKey.Equal(pubKey) {
		return nil, errors.New("rsa private and public keys do not match")
	}

	return &JWTManager{
		issuer:     issuer,
		privateKey: privKey,
		publicKey:  pubKey,
		accessTTL:  accessTTL,
	}, nil
}

// NewEphemeralJWTManager creates an in-memory RS256 key pair for tests and the local mock server.
func NewEphemeralJWTManager(issuer string, accessTTL time.Duration) (*JWTManager, error) {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("generate ephemeral rsa key: %w", err)
	}
	return &JWTManager{
		issuer:     issuer,
		privateKey: privKey,
		publicKey:  &privKey.PublicKey,
		accessTTL:  accessTTL,
	}, nil
}

// SignAccessToken creates a signed RS256 access token for the given user and role.
func (m *JWTManager) SignAccessToken(userID, email, role string) (string, int, error) {
	return m.SignAccessTokenForSession(userID, email, role, "")
}

// SignAccessTokenForSession creates a signed RS256 access token bound to a session family ID.
func (m *JWTManager) SignAccessTokenForSession(userID, email, role, sessionID string) (string, int, error) {
	if strings.TrimSpace(role) == "" {
		role = "member"
	}
	now := time.Now().UTC()
	claims := AccessClaims{
		Email: email,
		Role:      role,
		SessionID: sessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    m.issuer,
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.accessTTL)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	signed, err := token.SignedString(m.privateKey)
	if err != nil {
		return "", 0, fmt.Errorf("sign access token: %w", err)
	}
	return signed, int(m.accessTTL.Seconds()), nil
}

// VerifyAccessToken checks the RS256 signature, issuer, and required expiration, then returns the claims.
func (m *JWTManager) VerifyAccessToken(raw string) (*AccessClaims, error) {
	opts := []jwt.ParserOption{
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithExpirationRequired(),
	}
	if strings.TrimSpace(m.issuer) != "" {
		opts = append(opts, jwt.WithIssuer(m.issuer))
	}
	parsed, err := jwt.ParseWithClaims(raw, &AccessClaims{}, func(token *jwt.Token) (any, error) {
		if token.Method.Alg() != jwt.SigningMethodRS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method: %s", token.Method.Alg())
		}
		return m.publicKey, nil
	}, opts...)
	if err != nil {
		return nil, err
	}
	claims, ok := parsed.Claims.(*AccessClaims)
	if !ok || !parsed.Valid || claims.Subject == "" {
		return nil, errors.New("invalid token claims")
	}
	if strings.TrimSpace(claims.Role) == "" {
		claims.Role = "member"
	}
	return claims, nil
}

func loadKeyBytes(inlinePEM, filePath string) ([]byte, error) {
	if strings.TrimSpace(inlinePEM) != "" {
		// Support escaped newlines when keys are passed via single-line env vars.
		normalized := strings.ReplaceAll(inlinePEM, "\\n", "\n")
		return []byte(normalized), nil
	}
	if strings.TrimSpace(filePath) != "" {
		return os.ReadFile(filePath)
	}
	return nil, errors.New("no key provided")
}
