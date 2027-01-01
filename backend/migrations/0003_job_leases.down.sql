DROP INDEX IF EXISTS idx_background_jobs_status_locked_until;

ALTER TABLE background_jobs
  DROP COLUMN IF EXISTS worker_id,
  DROP COLUMN IF EXISTS locked_until;
