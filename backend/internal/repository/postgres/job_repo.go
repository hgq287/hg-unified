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

// JobRepository stores background jobs in Postgres and safely claims them across workers.
type JobRepository struct {
	pool *pgxpool.Pool
}

func NewJobRepository(pool *pgxpool.Pool) *JobRepository {
	return &JobRepository{pool: pool}
}

func (r *JobRepository) Enqueue(ctx context.Context, job domain.Job) (domain.Job, error) {
	payload := job.Payload
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	if job.Status == "" {
		job.Status = domain.JobStatusPending
	}
	if job.MaxAttempts <= 0 {
		job.MaxAttempts = 5
	}

	const q = `
INSERT INTO background_jobs (id, kind, payload, status, attempts, max_attempts, last_error, run_at, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, kind, payload, status, attempts, max_attempts, last_error, run_at, locked_at, completed_at, created_at, updated_at`
	var out domain.Job
	var statusStr string
	err := r.pool.QueryRow(ctx, q,
		job.ID, job.Kind, payload, string(job.Status), job.Attempts, job.MaxAttempts,
		job.LastError, job.RunAt, job.CreatedAt, job.UpdatedAt,
	).Scan(
		&out.ID, &out.Kind, &out.Payload, &statusStr, &out.Attempts, &out.MaxAttempts,
		&out.LastError, &out.RunAt, &out.LockedAt, &out.CompletedAt, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return domain.Job{}, apperr.Internal("Could not enqueue background job.", err)
	}
	out.Status = domain.JobStatus(statusStr)
	return out, nil
}

// ClaimNext locks and claims the oldest due pending job using FOR UPDATE SKIP LOCKED
// so multiple worker instances never run the same job at the same time.
func (r *JobRepository) ClaimNext(ctx context.Context, now time.Time) (domain.Job, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Job{}, false, apperr.Internal("Could not start job claim transaction.", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const selectQ = `
SELECT id
FROM background_jobs
WHERE status = 'pending' AND run_at <= $1
ORDER BY run_at ASC, created_at ASC
LIMIT 1
FOR UPDATE SKIP LOCKED`

	var id string
	err = tx.QueryRow(ctx, selectQ, now).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Job{}, false, nil
		}
		return domain.Job{}, false, apperr.Internal("Could not find pending job.", err)
	}

	const updateQ = `
UPDATE background_jobs
SET status = 'processing', attempts = attempts + 1, locked_at = $2, updated_at = $2
WHERE id = $1
RETURNING id, kind, payload, status, attempts, max_attempts, last_error, run_at, locked_at, completed_at, created_at, updated_at`

	var out domain.Job
	var statusStr string
	err = tx.QueryRow(ctx, updateQ, id, now).Scan(
		&out.ID, &out.Kind, &out.Payload, &statusStr, &out.Attempts, &out.MaxAttempts,
		&out.LastError, &out.RunAt, &out.LockedAt, &out.CompletedAt, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return domain.Job{}, false, apperr.Internal("Could not claim pending job.", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Job{}, false, apperr.Internal("Could not commit job claim.", err)
	}
	out.Status = domain.JobStatus(statusStr)
	return out, true, nil
}

func (r *JobRepository) MarkCompleted(ctx context.Context, id string, completedAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
UPDATE background_jobs
SET status = 'completed', completed_at = $2, updated_at = $2
WHERE id = $1`, id, completedAt)
	if err != nil {
		return apperr.Internal("Could not mark job completed.", err)
	}
	return nil
}

func (r *JobRepository) MarkFailed(ctx context.Context, id string, lastErr string, retryAt *time.Time, now time.Time) error {
	if retryAt != nil {
		_, err := r.pool.Exec(ctx, `
UPDATE background_jobs
SET status = 'pending', last_error = $2, run_at = $3, locked_at = NULL, updated_at = $4
WHERE id = $1`, id, lastErr, *retryAt, now)
		if err != nil {
			return apperr.Internal("Could not reschedule failed job.", err)
		}
		return nil
	}
	_, err := r.pool.Exec(ctx, `
UPDATE background_jobs
SET status = 'failed', last_error = $2, locked_at = NULL, updated_at = $3
WHERE id = $1`, id, lastErr, now)
	if err != nil {
		return apperr.Internal("Could not mark job failed.", err)
	}
	return nil
}

func (r *JobRepository) CountPending(ctx context.Context) (int, error) {
	var count int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM background_jobs WHERE status = 'pending'`).Scan(&count); err != nil {
		return 0, apperr.Internal("Could not count pending jobs.", err)
	}
	return count, nil
}
