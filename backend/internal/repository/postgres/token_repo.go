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

// RefreshTokenRepository stores hashed refresh tokens in Postgres.
type RefreshTokenRepository struct {
	pool *pgxpool.Pool
}

func NewRefreshTokenRepository(pool *pgxpool.Pool) *RefreshTokenRepository {
	return &RefreshTokenRepository{pool: pool}
}

func (r *RefreshTokenRepository) Save(ctx context.Context, t domain.RefreshToken) error {
	const q = `
INSERT INTO refresh_tokens (id, token_hash, user_id, client_id, expires_at, created_at)
VALUES ($1, $2, $3, $4, $5, $6)`
	_, err := r.pool.Exec(ctx, q, t.ID, t.TokenHash, t.UserID, t.ClientID, t.ExpiresAt, t.CreatedAt)
	if err != nil {
		return apperr.Internal("Could not save refresh token.", err)
	}
	return nil
}

func (r *RefreshTokenRepository) FindByHash(ctx context.Context, tokenHash string) (domain.RefreshToken, error) {
	const q = `
SELECT id, token_hash, user_id, client_id, expires_at, revoked_at, created_at
FROM refresh_tokens WHERE token_hash = $1`
	var out domain.RefreshToken
	err := r.pool.QueryRow(ctx, q, tokenHash).Scan(
		&out.ID, &out.TokenHash, &out.UserID, &out.ClientID,
		&out.ExpiresAt, &out.RevokedAt, &out.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.RefreshToken{}, apperr.NotFound("Refresh token not found.")
		}
		return domain.RefreshToken{}, apperr.Internal("Could not load refresh token.", err)
	}
	return out, nil
}

func (r *RefreshTokenRepository) RevokeByHash(ctx context.Context, tokenHash string) error {
	tag, err := r.pool.Exec(ctx, `
UPDATE refresh_tokens SET revoked_at = $2
WHERE token_hash = $1 AND revoked_at IS NULL`, tokenHash, time.Now().UTC())
	if err != nil {
		return apperr.Internal("Could not revoke refresh token.", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("Refresh token not found.")
	}
	return nil
}

func (r *RefreshTokenRepository) RevokeAllForUser(ctx context.Context, userID string) error {
	_, err := r.pool.Exec(ctx, `
UPDATE refresh_tokens SET revoked_at = $2
WHERE user_id = $1 AND revoked_at IS NULL`, userID, time.Now().UTC())
	if err != nil {
		return apperr.Internal("Could not revoke user sessions.", err)
	}
	return nil
}

func (r *RefreshTokenRepository) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
DELETE FROM refresh_tokens
WHERE expires_at < $1 OR (revoked_at IS NOT NULL AND revoked_at < $1)`, now)
	if err != nil {
		return 0, apperr.Internal("Could not clean up expired refresh tokens.", err)
	}
	return tag.RowsAffected(), nil
}
