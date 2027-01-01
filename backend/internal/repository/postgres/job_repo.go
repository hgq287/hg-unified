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
RETURNING id, kind, payload, status, attempts, max_attempts, last_error, run_at, locked_at, locked_until, worker_id, completed_at, created_at, updated_at`
	var out domain.Job
	var statusStr string
	err := r.pool.QueryRow(ctx, q,
		job.ID, job.Kind, payload, string(job.Status), job.Attempts, job.MaxAttempts,
		job.LastError, job.RunAt, job.CreatedAt, job.UpdatedAt,
	).Scan(
		&out.ID, &out.Kind, &out.Payload, &statusStr, &out.Attempts, &out.MaxAttempts,
		&out.LastError, &out.RunAt, &out.LockedAt, &out.LockedUntil, &out.WorkerID, &out.CompletedAt, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return domain.Job{}, apperr.Internal("Could not enqueue background job.", err)
	}
	out.Status = domain.JobStatus(statusStr)
	return out, nil
}

// ClaimNext locks and claims the oldest due pending job using FOR UPDATE SKIP LOCKED
// so multiple worker instances never run the same job at the same time.
func (r *JobRepository) ClaimNext(ctx context.Context, now time.Time, leaseUntil time.Time, workerID string) (domain.Job, bool, error) {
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
		return domain.Job{}, false, apperr.Internal("Could not select background job.", err)
	}

	const updateQ = `
UPDATE background_jobs
SET status = 'processing', attempts = attempts + 1, locked_at = $2, locked_until = $3, worker_id = $4, updated_at = $2
WHERE id = $1
RETURNING id, kind, payload, status, attempts, max_attempts, last_error, run_at, locked_at, locked_until, worker_id, completed_at, created_at, updated_at`

	var out domain.Job
	var statusStr string
	err = tx.QueryRow(ctx, updateQ, id, now, leaseUntil, workerID).Scan(
		&out.ID, &out.Kind, &out.Payload, &statusStr, &out.Attempts, &out.MaxAttempts,
		&out.LastError, &out.RunAt, &out.LockedAt, &out.LockedUntil, &out.WorkerID, &out.CompletedAt, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return domain.Job{}, false, apperr.Internal("Could not claim background job.", err)
	}
	out.Status = domain.JobStatus(statusStr)

	if err := tx.Commit(ctx); err != nil {
		return domain.Job{}, false, apperr.Internal("Could not commit job claim.", err)
	}
	return out, true, nil
}

// RenewLease extends locked_until while the owning worker is still running the job.
func (r *JobRepository) RenewLease(ctx context.Context, id string, workerID string, leaseUntil time.Time, now time.Time) error {
	const q = `
UPDATE background_jobs
SET locked_until = $3, updated_at = $4
WHERE id = $1 AND status = 'processing' AND worker_id = $2`
	_, err := r.pool.Exec(ctx, q, id, workerID, leaseUntil, now)
	if err != nil {
		return apperr.Internal("Could not renew background job lease.", err)
	}
	return nil
}

// RequeueExpiredLeases recovers processing jobs whose worker lease expired.
// Jobs that already reached max_attempts are moved to dead status.
func (r *JobRepository) RequeueExpiredLeases(ctx context.Context, now time.Time) (int64, error) {
	const requeueQ = `
UPDATE background_jobs
SET status = 'pending',
    locked_at = NULL,
    locked_until = NULL,
    worker_id = '',
    run_at = $1,
    last_error = 'worker lease expired',
    updated_at = $1
WHERE status = 'processing'
  AND locked_until IS NOT NULL
  AND locked_until <= $1
  AND attempts < max_attempts`
	tag1, err := r.pool.Exec(ctx, requeueQ, now)
	if err != nil {
		return 0, apperr.Internal("Could not requeue expired background jobs.", err)
	}

	const deadQ = `
UPDATE background_jobs
SET status = 'dead',
    locked_at = NULL,
    locked_until = NULL,
    worker_id = '',
    completed_at = $1,
    last_error = 'worker lease expired after max attempts',
    updated_at = $1
WHERE status = 'processing'
  AND locked_until IS NOT NULL
  AND locked_until <= $1
  AND attempts >= max_attempts`
	tag2, err := r.pool.Exec(ctx, deadQ, now)
	if err != nil {
		return tag1.RowsAffected(), apperr.Internal("Could not mark exhausted expired jobs as dead.", err)
	}

	return tag1.RowsAffected() + tag2.RowsAffected(), nil
}

// ReleaseJob puts an in-flight job back to pending during graceful shutdown without burning an attempt.
func (r *JobRepository) ReleaseJob(ctx context.Context, id string, workerID string, now time.Time) error {
	const q = `
UPDATE background_jobs
SET status = 'pending',
    attempts = GREATEST(attempts - 1, 0),
    locked_at = NULL,
    locked_until = NULL,
    worker_id = '',
    run_at = $3,
    updated_at = $3
WHERE id = $1 AND status = 'processing' AND worker_id = $2`
	_, err := r.pool.Exec(ctx, q, id, workerID, now)
	if err != nil {
		return apperr.Internal("Could not release background job.", err)
	}
	return nil
}

func (r *JobRepository) MarkCompleted(ctx context.Context, id string, completedAt time.Time) error {
	const q = `
UPDATE background_jobs
SET status = 'completed', locked_at = NULL, locked_until = NULL, worker_id = '', completed_at = $2, updated_at = $2
WHERE id = $1`
	_, err := r.pool.Exec(ctx, q, id, completedAt)
	if err != nil {
		return apperr.Internal("Could not complete background job.", err)
	}
	return nil
}

func (r *JobRepository) MarkFailed(ctx context.Context, id string, lastErr string, retryAt *time.Time, now time.Time) error {
	if retryAt != nil {
		const q = `
UPDATE background_jobs
SET status = 'pending', last_error = $2, run_at = $3, locked_at = NULL, locked_until = NULL, worker_id = '', updated_at = $4
WHERE id = $1`
		_, err := r.pool.Exec(ctx, q, id, lastErr, *retryAt, now)
		if err != nil {
			return apperr.Internal("Could not reschedule background job.", err)
		}
		return nil
	}

	const q = `
UPDATE background_jobs
SET status = 'dead', last_error = $2, locked_at = NULL, locked_until = NULL, worker_id = '', completed_at = $3, updated_at = $3
WHERE id = $1`
	_, err := r.pool.Exec(ctx, q, id, lastErr, now)
	if err != nil {
		return apperr.Internal("Could not mark background job as dead.", err)
	}
	return nil
}

func (r *JobRepository) CountPending(ctx context.Context) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM background_jobs WHERE status = 'pending'`).Scan(&total)
	if err != nil {
		return 0, apperr.Internal("Could not count pending background jobs.", err)
	}
	return total, nil
}
