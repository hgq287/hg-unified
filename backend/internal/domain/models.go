package domain

import "time"

// User represents a registered account.
type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Post represents a content item authored by a user.
type Post struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	Published bool      `json:"published"`
	AuthorID  string    `json:"author_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// PostFilter holds query options for listing posts.
type PostFilter struct {
	Limit     int
	Offset    int
	Published *bool
	Search    string
}

// OAuthClient represents a registered OAuth 2.0 client application.
type OAuthClient struct {
	ID               string
	ClientID         string
	ClientSecretHash string
	Name             string
	RedirectURIs     []string
	Grants           []string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// AuthCode is a short-lived single-use OAuth 2.0 authorization code.
type AuthCode struct {
	CodeHash    string
	ClientID    string
	UserID      string
	RedirectURI string
	Scope       string
	ExpiresAt   time.Time
	UsedAt      *time.Time
	CreatedAt   time.Time
}

// RefreshToken represents a stored refresh token hash that can be rotated or revoked.
type RefreshToken struct {
	ID        string
	TokenHash string
	UserID    string
	ClientID  string
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
}

// TokenPair is returned after signing in, signing up, or refreshing tokens.
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
}

// AuthResult combines the signed-in user and their new tokens.
type AuthResult struct {
	User   User      `json:"user"`
	Tokens TokenPair `json:"tokens"`
}
