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

// FileRepository stores uploaded file metadata in Postgres with mandatory TeamScope checks.
type FileRepository struct {
	pool *pgxpool.Pool
}

func NewFileRepository(pool *pgxpool.Pool) *FileRepository {
	return &FileRepository{pool: pool}
}

func (r *FileRepository) Create(ctx context.Context, scope domain.TeamScope, f domain.StoredFile) (domain.StoredFile, error) {
	if scope.IsZero() {
		return domain.StoredFile{}, apperr.BadRequest("Team scope is required.")
	}
	const q = `
INSERT INTO files (id, team_id, owner_id, purpose, storage_key, content_type, size_bytes, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, team_id, owner_id, purpose, storage_key, content_type, size_bytes, status, created_at, updated_at`
	var out domain.StoredFile
	var status string
	err := r.pool.QueryRow(ctx, q,
		f.ID, scope.TeamID(), f.OwnerID, f.Purpose, f.StorageKey, f.ContentType, f.SizeBytes, string(f.Status), f.CreatedAt, f.UpdatedAt,
	).Scan(&out.ID, &out.TeamID, &out.OwnerID, &out.Purpose, &out.StorageKey, &out.ContentType, &out.SizeBytes, &status, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		return domain.StoredFile{}, apperr.Internal("Could not save file record.", err)
	}
	out.Status = domain.FileStatus(status)
	return out, nil
}

func (r *FileRepository) FindByID(ctx context.Context, scope domain.TeamScope, id string) (domain.StoredFile, error) {
	if scope.IsZero() {
		return domain.StoredFile{}, apperr.BadRequest("Team scope is required.")
	}
	const q = `
SELECT id, team_id, owner_id, purpose, storage_key, content_type, size_bytes, status, created_at, updated_at
FROM files
WHERE id = $1 AND team_id = $2`
	var out domain.StoredFile
	var status string
	err := r.pool.QueryRow(ctx, q, id, scope.TeamID()).
		Scan(&out.ID, &out.TeamID, &out.OwnerID, &out.Purpose, &out.StorageKey, &out.ContentType, &out.SizeBytes, &status, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.StoredFile{}, apperr.NotFound("File not found.")
		}
		return domain.StoredFile{}, apperr.Internal("Could not load file.", err)
	}
	out.Status = domain.FileStatus(status)
	return out, nil
}

func (r *FileRepository) FindByIDAnyTeam(ctx context.Context, id string) (domain.StoredFile, error) {
	const q = `
SELECT id, team_id, owner_id, purpose, storage_key, content_type, size_bytes, status, created_at, updated_at
FROM files
WHERE id = $1`
	var out domain.StoredFile
	var status string
	err := r.pool.QueryRow(ctx, q, id).
		Scan(&out.ID, &out.TeamID, &out.OwnerID, &out.Purpose, &out.StorageKey, &out.ContentType, &out.SizeBytes, &status, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.StoredFile{}, apperr.NotFound("File not found.")
		}
		return domain.StoredFile{}, apperr.Internal("Could not load file.", err)
	}
	out.Status = domain.FileStatus(status)
	return out, nil
}

func (r *FileRepository) MarkReady(ctx context.Context, scope domain.TeamScope, id string, sizeBytes int64, contentType string, updatedAt time.Time) (domain.StoredFile, error) {
	if scope.IsZero() {
		return domain.StoredFile{}, apperr.BadRequest("Team scope is required.")
	}
	const q = `
UPDATE files
SET status = 'ready', size_bytes = $3, content_type = $4, updated_at = $5
WHERE id = $1 AND team_id = $2
RETURNING id, team_id, owner_id, purpose, storage_key, content_type, size_bytes, status, created_at, updated_at`
	var out domain.StoredFile
	var status string
	err := r.pool.QueryRow(ctx, q, id, scope.TeamID(), sizeBytes, contentType, updatedAt).
		Scan(&out.ID, &out.TeamID, &out.OwnerID, &out.Purpose, &out.StorageKey, &out.ContentType, &out.SizeBytes, &status, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.StoredFile{}, apperr.NotFound("File not found.")
		}
		return domain.StoredFile{}, apperr.Internal("Could not mark file ready.", err)
	}
	out.Status = domain.FileStatus(status)
	return out, nil
}

func (r *FileRepository) Delete(ctx context.Context, scope domain.TeamScope, id string) error {
	if scope.IsZero() {
		return apperr.BadRequest("Team scope is required.")
	}
	tag, err := r.pool.Exec(ctx, `DELETE FROM files WHERE id = $1 AND team_id = $2`, id, scope.TeamID())
	if err != nil {
		return apperr.Internal("Could not delete file.", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("File not found.")
	}
	return nil
}

func (r *FileRepository) ListStalePending(ctx context.Context, olderThan time.Time, limit int) ([]domain.StoredFile, error) {
	if limit <= 0 {
		limit = 100
	}
	const q = `
SELECT id, team_id, owner_id, purpose, storage_key, content_type, size_bytes, status, created_at, updated_at
FROM files
WHERE status = 'pending' AND created_at < $1
ORDER BY created_at ASC
LIMIT $2`
	rows, err := r.pool.Query(ctx, q, olderThan, limit)
	if err != nil {
		return nil, apperr.Internal("Could not list stale pending uploads.", err)
	}
	defer rows.Close()

	out := make([]domain.StoredFile, 0)
	for rows.Next() {
		var f domain.StoredFile
		var status string
		if err := rows.Scan(&f.ID, &f.TeamID, &f.OwnerID, &f.Purpose, &f.StorageKey, &f.ContentType, &f.SizeBytes, &status, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, apperr.Internal("Could not scan stale file.", err)
		}
		f.Status = domain.FileStatus(status)
		out = append(out, f)
	}
	return out, nil
}

func (r *FileRepository) DeleteByID(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM files WHERE id = $1`, id)
	if err != nil {
		return apperr.Internal("Could not delete stale file.", err)
	}
	return nil
}
