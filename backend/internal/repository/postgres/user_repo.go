package postgres

import (
	"context"
	"errors"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// UserRepository stores users in Postgres.
type UserRepository struct {
	pool *pgxpool.Pool
}

func NewUserRepository(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{pool: pool}
}

func (r *UserRepository) Create(ctx context.Context, u domain.User) (domain.User, error) {
	const q = `
INSERT INTO users (id, email, name, password_hash, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, email, name, password_hash, created_at, updated_at`
	var out domain.User
	err := r.pool.QueryRow(ctx, q, u.ID, u.Email, u.Name, u.PasswordHash, u.CreatedAt, u.UpdatedAt).
		Scan(&out.ID, &out.Email, &out.Name, &out.PasswordHash, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.User{}, apperr.Conflict("This email address is already registered.")
		}
		return domain.User{}, apperr.Internal("Could not save user.", err)
	}
	return out, nil
}

func (r *UserRepository) FindByID(ctx context.Context, id string) (domain.User, error) {
	const q = `SELECT id, email, name, password_hash, created_at, updated_at FROM users WHERE id = $1`
	var out domain.User
	err := r.pool.QueryRow(ctx, q, id).
		Scan(&out.ID, &out.Email, &out.Name, &out.PasswordHash, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, apperr.NotFound("User not found.")
		}
		return domain.User{}, apperr.Internal("Could not load user.", err)
	}
	return out, nil
}

func (r *UserRepository) FindByEmail(ctx context.Context, email string) (domain.User, error) {
	const q = `SELECT id, email, name, password_hash, created_at, updated_at FROM users WHERE email = $1`
	var out domain.User
	err := r.pool.QueryRow(ctx, q, email).
		Scan(&out.ID, &out.Email, &out.Name, &out.PasswordHash, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, apperr.NotFound("User not found.")
		}
		return domain.User{}, apperr.Internal("Could not load user.", err)
	}
	return out, nil
}

func (r *UserRepository) Update(ctx context.Context, u domain.User) (domain.User, error) {
	const q = `
UPDATE users
SET email = $2, name = $3, updated_at = $4
WHERE id = $1
RETURNING id, email, name, password_hash, created_at, updated_at`
	var out domain.User
	err := r.pool.QueryRow(ctx, q, u.ID, u.Email, u.Name, u.UpdatedAt).
		Scan(&out.ID, &out.Email, &out.Name, &out.PasswordHash, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, apperr.NotFound("User not found.")
		}
		if isUniqueViolation(err) {
			return domain.User{}, apperr.Conflict("This email address is already used by another account.")
		}
		return domain.User{}, apperr.Internal("Could not update user.", err)
	}
	return out, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
