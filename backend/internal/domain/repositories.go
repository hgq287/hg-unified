package domain

import "context"

// UserRepository manages user storage.
type UserRepository interface {
	Create(ctx context.Context, user User) (User, error)
	FindByID(ctx context.Context, id string) (User, error)
	FindByEmail(ctx context.Context, email string) (User, error)
	Update(ctx context.Context, user User) (User, error)
}

// PostRepository manages post storage.
type PostRepository interface {
	Create(ctx context.Context, post Post) (Post, error)
	FindByID(ctx context.Context, id string) (Post, error)
	List(ctx context.Context, filter PostFilter) ([]Post, int, error)
	Update(ctx context.Context, post Post) (Post, error)
	Delete(ctx context.Context, id string) error
}

// OAuthRepository manages OAuth clients and authorization codes.
type OAuthRepository interface {
	FindClientByClientID(ctx context.Context, clientID string) (OAuthClient, error)
	UpsertClient(ctx context.Context, client OAuthClient) error
	SaveAuthCode(ctx context.Context, code AuthCode) error
	ConsumeAuthCode(ctx context.Context, codeHash string) (AuthCode, error)
}

// RefreshTokenRepository manages stored refresh tokens.
type RefreshTokenRepository interface {
	Save(ctx context.Context, token RefreshToken) error
	FindByHash(ctx context.Context, tokenHash string) (RefreshToken, error)
	RevokeByHash(ctx context.Context, tokenHash string) error
	RevokeAllForUser(ctx context.Context, userID string) error
}
