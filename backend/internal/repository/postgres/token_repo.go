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

// RefreshTokenRepository stores hashed refresh tokens and session metadata in Postgres.
type RefreshTokenRepository struct {
	pool *pgxpool.Pool
}

func NewRefreshTokenRepository(pool *pgxpool.Pool) *RefreshTokenRepository {
	return &RefreshTokenRepository{pool: pool}
}

func (r *RefreshTokenRepository) Save(ctx context.Context, token domain.RefreshToken) error {
	familyID := token.FamilyID
	if familyID == "" {
		familyID = token.ID
	}
	lastUsed := token.LastUsedAt
	if lastUsed.IsZero() {
		lastUsed = token.CreatedAt
	}
	const q = `
INSERT INTO refresh_tokens (id, family_id, token_hash, user_id, client_id, user_agent, ip_address, last_used_at, expires_at, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`
	_, err := r.pool.Exec(ctx, q,
		token.ID, familyID, token.TokenHash, token.UserID, token.ClientID,
		token.UserAgent, token.IPAddress, lastUsed, token.ExpiresAt, token.CreatedAt,
	)
	if err != nil {
		return apperr.Internal("Could not save refresh token.", err)
	}
	return nil
}

func (r *RefreshTokenRepository) FindByHash(ctx context.Context, tokenHash string) (domain.RefreshToken, error) {
	const q = `
SELECT id, family_id, token_hash, user_id, client_id, user_agent, ip_address, last_used_at, expires_at, revoked_at, created_at
FROM refresh_tokens
WHERE token_hash = $1`
	var out domain.RefreshToken
	err := r.pool.QueryRow(ctx, q, tokenHash).
		Scan(&out.ID, &out.FamilyID, &out.TokenHash, &out.UserID, &out.ClientID, &out.UserAgent, &out.IPAddress, &out.LastUsedAt, &out.ExpiresAt, &out.RevokedAt, &out.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.RefreshToken{}, apperr.NotFound("Refresh token not found.")
		}
		return domain.RefreshToken{}, apperr.Internal("Could not load refresh token.", err)
	}
	return out, nil
}

func (r *RefreshTokenRepository) RevokeByHash(ctx context.Context, tokenHash string) error {
	const q = `UPDATE refresh_tokens SET revoked_at = NOW() WHERE token_hash = $1 AND revoked_at IS NULL`
	tag, err := r.pool.Exec(ctx, q, tokenHash)
	if err != nil {
		return apperr.Internal("Could not revoke refresh token.", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("Refresh token not found.")
	}
	return nil
}

func (r *RefreshTokenRepository) RevokeAllForUser(ctx context.Context, userID string) error {
	const q = `UPDATE refresh_tokens SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`
	if _, err := r.pool.Exec(ctx, q, userID); err != nil {
		return apperr.Internal("Could not revoke refresh tokens.", err)
	}
	return nil
}

func (r *RefreshTokenRepository) ListActiveSessionsForUser(ctx context.Context, userID string, now time.Time) ([]domain.RefreshToken, error) {
	const q = `
SELECT DISTINCT ON (family_id)
  id, family_id, token_hash, user_id, client_id, user_agent, ip_address, last_used_at, expires_at, revoked_at, created_at
FROM refresh_tokens
WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > $2
ORDER BY family_id, last_used_at DESC`
	rows, err := r.pool.Query(ctx, q, userID, now)
	if err != nil {
		return nil, apperr.Internal("Could not list active sessions.", err)
	}
	defer rows.Close()

	sessions := make([]domain.RefreshToken, 0)
	for rows.Next() {
		var t domain.RefreshToken
		if err := rows.Scan(&t.ID, &t.FamilyID, &t.TokenHash, &t.UserID, &t.ClientID, &t.UserAgent, &t.IPAddress, &t.LastUsedAt, &t.ExpiresAt, &t.RevokedAt, &t.CreatedAt); err != nil {
			return nil, apperr.Internal("Could not scan session row.", err)
		}
		sessions = append(sessions, t)
	}
	return sessions, nil
}

func (r *RefreshTokenRepository) RevokeFamilyForUser(ctx context.Context, userID, familyID string) error {
	const q = `UPDATE refresh_tokens SET revoked_at = NOW() WHERE user_id = $1 AND family_id = $2 AND revoked_at IS NULL`
	tag, err := r.pool.Exec(ctx, q, userID, familyID)
	if err != nil {
		return apperr.Internal("Could not revoke session.", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("Session not found.")
	}
	return nil
}

func (r *RefreshTokenRepository) RevokeOtherFamiliesForUser(ctx context.Context, userID, keepFamilyID string) error {
	const q = `UPDATE refresh_tokens SET revoked_at = NOW() WHERE user_id = $1 AND family_id <> $2 AND revoked_at IS NULL`
	if _, err := r.pool.Exec(ctx, q, userID, keepFamilyID); err != nil {
		return apperr.Internal("Could not revoke other sessions.", err)
	}
	return nil
}

func (r *RefreshTokenRepository) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	const q = `DELETE FROM refresh_tokens WHERE expires_at < $1 OR (revoked_at IS NOT NULL AND revoked_at < $1)`
	tag, err := r.pool.Exec(ctx, q, now)
	if err != nil {
		return 0, apperr.Internal("Could not delete expired refresh tokens.", err)
	}
	return tag.RowsAffected(), nil
}
