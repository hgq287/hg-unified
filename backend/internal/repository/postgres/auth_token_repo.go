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

// AuthTokenRepository stores single-use hashed password reset and email verification tokens in Postgres.
type AuthTokenRepository struct {
	pool *pgxpool.Pool
}

func NewAuthTokenRepository(pool *pgxpool.Pool) *AuthTokenRepository {
	return &AuthTokenRepository{pool: pool}
}

func (r *AuthTokenRepository) Save(ctx context.Context, token domain.AuthToken) error {
	const q = `
INSERT INTO auth_tokens (id, token_hash, user_id, purpose, expires_at, created_at)
VALUES ($1, $2, $3, $4, $5, $6)`
	_, err := r.pool.Exec(ctx, q, token.ID, token.TokenHash, token.UserID, string(token.Purpose), token.ExpiresAt, token.CreatedAt)
	if err != nil {
		return apperr.Internal("Could not save auth token.", err)
	}
	return nil
}

// ConsumeByHash atomically marks an unused, unexpired token as used and returns it.
func (r *AuthTokenRepository) ConsumeByHash(ctx context.Context, tokenHash string, purpose domain.AuthTokenPurpose, now time.Time) (domain.AuthToken, error) {
	const q = `
UPDATE auth_tokens
SET used_at = $3
WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > $3
RETURNING id, token_hash, user_id, purpose, expires_at, used_at, created_at`
	var out domain.AuthToken
	var purposeStr string
	err := r.pool.QueryRow(ctx, q, tokenHash, string(purpose), now).
		Scan(&out.ID, &out.TokenHash, &out.UserID, &purposeStr, &out.ExpiresAt, &out.UsedAt, &out.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.AuthToken{}, apperr.BadRequest("Token is invalid or has expired.")
		}
		return domain.AuthToken{}, apperr.Internal("Could not consume auth token.", err)
	}
	out.Purpose = domain.AuthTokenPurpose(purposeStr)
	return out, nil
}

func (r *AuthTokenRepository) InvalidateForUser(ctx context.Context, userID string, purpose domain.AuthTokenPurpose, now time.Time) error {
	const q = `UPDATE auth_tokens SET used_at = $3 WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL`
	if _, err := r.pool.Exec(ctx, q, userID, string(purpose), now); err != nil {
		return apperr.Internal("Could not invalidate existing auth tokens.", err)
	}
	return nil
}

func (r *AuthTokenRepository) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	const q = `DELETE FROM auth_tokens WHERE expires_at < $1 OR (used_at IS NOT NULL AND used_at < $1)`
	tag, err := r.pool.Exec(ctx, q, now)
	if err != nil {
		return 0, apperr.Internal("Could not delete expired auth tokens.", err)
	}
	return tag.RowsAffected(), nil
}
