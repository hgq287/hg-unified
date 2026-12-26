package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OAuthRepository stores OAuth clients and authorization codes in Postgres.
type OAuthRepository struct {
	pool *pgxpool.Pool
}

func NewOAuthRepository(pool *pgxpool.Pool) *OAuthRepository {
	return &OAuthRepository{pool: pool}
}

func (r *OAuthRepository) FindClientByClientID(ctx context.Context, clientID string) (domain.OAuthClient, error) {
	const q = `
SELECT id, client_id, client_secret_hash, name, redirect_uris, grants, created_at, updated_at
FROM oauth_clients WHERE client_id = $1`
	var out domain.OAuthClient
	err := r.pool.QueryRow(ctx, q, clientID).Scan(
		&out.ID, &out.ClientID, &out.ClientSecretHash, &out.Name,
		&out.RedirectURIs, &out.Grants, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.OAuthClient{}, apperr.NotFound("OAuth client not found.")
		}
		return domain.OAuthClient{}, apperr.Internal("Could not load OAuth client.", err)
	}
	return out, nil
}

func (r *OAuthRepository) UpsertClient(ctx context.Context, c domain.OAuthClient) error {
	const q = `
INSERT INTO oauth_clients (id, client_id, client_secret_hash, name, redirect_uris, grants, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (client_id) DO UPDATE SET
  client_secret_hash = EXCLUDED.client_secret_hash,
  name = EXCLUDED.name,
  redirect_uris = EXCLUDED.redirect_uris,
  grants = EXCLUDED.grants,
  updated_at = EXCLUDED.updated_at`
	_, err := r.pool.Exec(ctx, q, c.ID, c.ClientID, c.ClientSecretHash, c.Name, c.RedirectURIs, c.Grants, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return apperr.Internal("Could not save OAuth client.", err)
	}
	return nil
}

func (r *OAuthRepository) SaveAuthCode(ctx context.Context, code domain.AuthCode) error {
	const q = `
INSERT INTO oauth_auth_codes (code_hash, client_id, user_id, redirect_uri, scope, expires_at, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)`
	_, err := r.pool.Exec(ctx, q, code.CodeHash, code.ClientID, code.UserID, code.RedirectURI, code.Scope, code.ExpiresAt, code.CreatedAt)
	if err != nil {
		return apperr.Internal("Could not save authorization code.", err)
	}
	return nil
}

func (r *OAuthRepository) ConsumeAuthCode(ctx context.Context, codeHash string) (domain.AuthCode, error) {
	const q = `
UPDATE oauth_auth_codes
SET used_at = $2
WHERE code_hash = $1 AND used_at IS NULL
RETURNING code_hash, client_id, user_id, redirect_uri, scope, expires_at, used_at, created_at`
	var out domain.AuthCode
	err := r.pool.QueryRow(ctx, q, codeHash, time.Now().UTC()).Scan(
		&out.CodeHash, &out.ClientID, &out.UserID, &out.RedirectURI,
		&out.Scope, &out.ExpiresAt, &out.UsedAt, &out.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.AuthCode{}, apperr.NotFound("Authorization code not found or already used.")
		}
		return domain.AuthCode{}, apperr.Internal("Could not consume authorization code.", err)
	}
	return out, nil
}

func (r *OAuthRepository) DeleteExpiredAuthCodes(ctx context.Context, now time.Time) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
DELETE FROM oauth_auth_codes
WHERE expires_at < $1 OR used_at IS NOT NULL`, now)
	if err != nil {
		return 0, apperr.Internal("Could not clean up expired authorization codes.", err)
	}
	return tag.RowsAffected(), nil
}
