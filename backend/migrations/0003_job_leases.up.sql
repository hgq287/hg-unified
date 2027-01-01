-- Add lease tracking to background_jobs so crashed workers do not strand jobs.

ALTER TABLE background_jobs
  ADD COLUMN IF NOT EXISTS locked_until TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS worker_id TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_background_jobs_status_locked_until
  ON background_jobs(status, locked_until)
  WHERE status = 'processing';
