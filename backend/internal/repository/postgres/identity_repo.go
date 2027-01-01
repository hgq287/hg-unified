package postgres

import (
	"context"
	"errors"
	"strings"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// UserIdentityRepository stores external OAuth provider identities linked to local users.
type UserIdentityRepository struct {
	pool *pgxpool.Pool
}

func NewUserIdentityRepository(pool *pgxpool.Pool) *UserIdentityRepository {
	return &UserIdentityRepository{pool: pool}
}

func (r *UserIdentityRepository) FindByProvider(ctx context.Context, provider, providerUserID string) (domain.UserIdentity, error) {
	const q = `
SELECT id, user_id, provider, provider_user_id, email, created_at
FROM user_identities
WHERE provider = $1 AND provider_user_id = $2`
	var out domain.UserIdentity
	err := r.pool.QueryRow(ctx, q, strings.ToLower(provider), providerUserID).
		Scan(&out.ID, &out.UserID, &out.Provider, &out.ProviderUserID, &out.Email, &out.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.UserIdentity{}, apperr.NotFound("Identity not found.")
		}
		return domain.UserIdentity{}, apperr.Internal("Could not load user identity.", err)
	}
	return out, nil
}

func (r *UserIdentityRepository) Save(ctx context.Context, identity domain.UserIdentity) error {
	const q = `
INSERT INTO user_identities (id, user_id, provider, provider_user_id, email, created_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (provider, provider_user_id) DO NOTHING`
	_, err := r.pool.Exec(ctx, q,
		identity.ID, identity.UserID, strings.ToLower(identity.Provider),
		identity.ProviderUserID, strings.ToLower(identity.Email), identity.CreatedAt,
	)
	if err != nil {
		return apperr.Internal("Could not save user identity.", err)
	}
	return nil
}

func (r *UserIdentityRepository) ListByUser(ctx context.Context, userID string) ([]domain.UserIdentity, error) {
	const q = `
SELECT id, user_id, provider, provider_user_id, email, created_at
FROM user_identities
WHERE user_id = $1
ORDER BY created_at ASC`
	rows, err := r.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, apperr.Internal("Could not list user identities.", err)
	}
	defer rows.Close()

	out := make([]domain.UserIdentity, 0)
	for rows.Next() {
		var id domain.UserIdentity
		if err := rows.Scan(&id.ID, &id.UserID, &id.Provider, &id.ProviderUserID, &id.Email, &id.CreatedAt); err != nil {
			return nil, apperr.Internal("Could not scan user identity.", err)
		}
		out = append(out, id)
	}
	return out, nil
}
