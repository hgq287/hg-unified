package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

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

func (r *UserRepository) Create(ctx context.Context, user domain.User) (domain.User, error) {
	role := user.Role
	if role == "" {
		role = domain.RoleMember
	}
	const q = `
INSERT INTO users (id, email, name, role, password_hash, email_verified_at, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, email, name, role, password_hash, email_verified_at, COALESCE(avatar_file_id, ''), created_at, updated_at`
	var out domain.User
	err := r.pool.QueryRow(ctx, q,
		user.ID, strings.ToLower(user.Email), user.Name, role, user.PasswordHash, user.EmailVerifiedAt, user.CreatedAt, user.UpdatedAt,
	).Scan(&out.ID, &out.Email, &out.Name, &out.Role, &out.PasswordHash, &out.EmailVerifiedAt, &out.AvatarFileID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.User{}, apperr.Conflict("An account with this email already exists.")
		}
		return domain.User{}, apperr.Internal("Could not create user.", err)
	}
	return out, nil
}

func (r *UserRepository) FindByID(ctx context.Context, id string) (domain.User, error) {
	const q = `SELECT id, email, name, role, password_hash, email_verified_at, COALESCE(avatar_file_id, ''), created_at, updated_at FROM users WHERE id = $1`
	var out domain.User
	err := r.pool.QueryRow(ctx, q, id).Scan(&out.ID, &out.Email, &out.Name, &out.Role, &out.PasswordHash, &out.EmailVerifiedAt, &out.AvatarFileID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, apperr.NotFound("User not found.")
		}
		return domain.User{}, apperr.Internal("Could not load user.", err)
	}
	return out, nil
}

func (r *UserRepository) FindByEmail(ctx context.Context, email string) (domain.User, error) {
	const q = `SELECT id, email, name, role, password_hash, email_verified_at, COALESCE(avatar_file_id, ''), created_at, updated_at FROM users WHERE email = $1`
	var out domain.User
	err := r.pool.QueryRow(ctx, q, strings.ToLower(email)).Scan(&out.ID, &out.Email, &out.Name, &out.Role, &out.PasswordHash, &out.EmailVerifiedAt, &out.AvatarFileID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, apperr.NotFound("User not found.")
		}
		return domain.User{}, apperr.Internal("Could not load user.", err)
	}
	return out, nil
}

func (r *UserRepository) Update(ctx context.Context, user domain.User) (domain.User, error) {
	const q = `
UPDATE users
SET email = $2, name = $3, updated_at = $4
WHERE id = $1
RETURNING id, email, name, role, password_hash, email_verified_at, COALESCE(avatar_file_id, ''), created_at, updated_at`
	var out domain.User
	err := r.pool.QueryRow(ctx, q, user.ID, strings.ToLower(user.Email), user.Name, user.UpdatedAt).
		Scan(&out.ID, &out.Email, &out.Name, &out.Role, &out.PasswordHash, &out.EmailVerifiedAt, &out.AvatarFileID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, apperr.NotFound("User not found.")
		}
		if isUniqueViolation(err) {
			return domain.User{}, apperr.Conflict("That email address is already in use.")
		}
		return domain.User{}, apperr.Internal("Could not update user.", err)
	}
	return out, nil
}

func (r *UserRepository) List(ctx context.Context, filter domain.UserFilter) ([]domain.User, int, error) {
	if filter.Limit <= 0 {
		filter.Limit = 20
	}
	if filter.Limit > 100 {
		filter.Limit = 100
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	var total int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&total); err != nil {
		return nil, 0, apperr.Internal("Could not count users.", err)
	}
	rows, err := r.pool.Query(ctx,
		`SELECT id, email, name, role, password_hash, email_verified_at, COALESCE(avatar_file_id, ''), created_at, updated_at FROM users ORDER BY created_at DESC LIMIT $1 OFFSET $2`,
		filter.Limit, filter.Offset,
	)
	if err != nil {
		return nil, 0, apperr.Internal("Could not list users.", err)
	}
	defer rows.Close()

	users := make([]domain.User, 0)
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.PasswordHash, &u.EmailVerifiedAt, &u.AvatarFileID, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, 0, apperr.Internal("Could not scan user row.", err)
		}
		users = append(users, u)
	}
	return users, total, nil
}

func (r *UserRepository) UpdateRole(ctx context.Context, id, role string, updatedAt time.Time) (domain.User, error) {
	const q = `
UPDATE users
SET role = $2, updated_at = $3
WHERE id = $1
RETURNING id, email, name, role, password_hash, email_verified_at, COALESCE(avatar_file_id, ''), created_at, updated_at`
	var out domain.User
	err := r.pool.QueryRow(ctx, q, id, role, updatedAt).
		Scan(&out.ID, &out.Email, &out.Name, &out.Role, &out.PasswordHash, &out.EmailVerifiedAt, &out.AvatarFileID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, apperr.NotFound("User not found.")
		}
		return domain.User{}, apperr.Internal("Could not update user role.", err)
	}
	return out, nil
}

func (r *UserRepository) UpdatePassword(ctx context.Context, id, passwordHash string, updatedAt time.Time) error {
	const q = `UPDATE users SET password_hash = $2, updated_at = $3 WHERE id = $1`
	tag, err := r.pool.Exec(ctx, q, id, passwordHash, updatedAt)
	if err != nil {
		return apperr.Internal("Could not update password.", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("User not found.")
	}
	return nil
}

func (r *UserRepository) MarkEmailVerified(ctx context.Context, id string, verifiedAt time.Time) (domain.User, error) {
	const q = `
UPDATE users
SET email_verified_at = COALESCE(email_verified_at, $2), updated_at = $2
WHERE id = $1
RETURNING id, email, name, role, password_hash, email_verified_at, COALESCE(avatar_file_id, ''), created_at, updated_at`
	var out domain.User
	err := r.pool.QueryRow(ctx, q, id, verifiedAt).
		Scan(&out.ID, &out.Email, &out.Name, &out.Role, &out.PasswordHash, &out.EmailVerifiedAt, &out.AvatarFileID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, apperr.NotFound("User not found.")
		}
		return domain.User{}, apperr.Internal("Could not verify email.", err)
	}
	return out, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (r *UserRepository) UpdateAvatar(ctx context.Context, id, avatarFileID string, updatedAt time.Time) (domain.User, error) {
	var fileArg any
	if strings.TrimSpace(avatarFileID) != "" {
		fileArg = strings.TrimSpace(avatarFileID)
	}
	const q = `
UPDATE users
SET avatar_file_id = $2, updated_at = $3
WHERE id = $1
RETURNING id, email, name, role, password_hash, email_verified_at, COALESCE(avatar_file_id, ''), created_at, updated_at`
	var out domain.User
	err := r.pool.QueryRow(ctx, q, id, fileArg, updatedAt).
		Scan(&out.ID, &out.Email, &out.Name, &out.Role, &out.PasswordHash, &out.EmailVerifiedAt, &out.AvatarFileID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, apperr.NotFound("User not found.")
		}
		return domain.User{}, apperr.Internal("Could not update user avatar.", err)
	}
	return out, nil
}
