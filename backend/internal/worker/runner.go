package worker

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/telemetry"
)

// HandlerFunc processes one background job payload.
type HandlerFunc func(ctx context.Context, payload []byte) error

// Options controls how the background worker polls, retries, and schedules cleanup jobs.
type Options struct {
	Concurrency     int
	PollInterval    time.Duration
	BaseBackoff     time.Duration
	CleanupInterval time.Duration
	Logger          *slog.Logger
	Metrics         *telemetry.Metrics
}

// Runner polls the job repository and runs registered handlers with retries and graceful shutdown.
type Runner struct {
	repo            domain.JobRepository
	handlers        map[string]HandlerFunc
	mu              sync.RWMutex
	concurrency     int
	pollInterval    time.Duration
	baseBackoff     time.Duration
	cleanupInterval time.Duration
	log             *slog.Logger
	metrics         *telemetry.Metrics
}

// NewRunner creates a new background job runner.
func NewRunner(repo domain.JobRepository, opts Options) *Runner {
	if opts.Concurrency <= 0 {
		opts.Concurrency = 4
	}
	if opts.PollInterval <= 0 {
		opts.PollInterval = 2 * time.Second
	}
	if opts.BaseBackoff <= 0 {
		opts.BaseBackoff = 5 * time.Second
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	return &Runner{
		repo:            repo,
		handlers:        make(map[string]HandlerFunc),
		concurrency:     opts.Concurrency,
		pollInterval:    opts.PollInterval,
		baseBackoff:     opts.BaseBackoff,
		cleanupInterval: opts.CleanupInterval,
		log:             opts.Logger,
		metrics:         opts.Metrics,
	}
}

// Register binds a job kind (such as "email.welcome") to its handler function.
func (r *Runner) Register(kind string, fn HandlerFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[kind] = fn
}

// Start runs the worker pool until ctx is canceled, then waits for in-flight jobs to finish.
func (r *Runner) Start(ctx context.Context) {
	var wg sync.WaitGroup

	for i := 0; i < r.concurrency; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			r.loop(ctx, workerID)
		}(i + 1)
	}

	if r.cleanupInterval > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.scheduleCleanup(ctx)
		}()
	}

	wg.Wait()
}

// ProcessOnce claims and executes at most one due job. Returns true if a job was claimed.
func (r *Runner) ProcessOnce(ctx context.Context) (bool, error) {
	now := time.Now().UTC()
	job, ok, err := r.repo.ClaimNext(ctx, now)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}

	r.execute(ctx, job)
	return true, nil
}

func (r *Runner) loop(ctx context.Context, workerID int) {
	for {
		if ctx.Err() != nil {
			return
		}
		claimed, err := r.ProcessOnce(ctx)
		if err != nil {
			r.log.Error("worker failed to claim job", "worker_id", workerID, "error", err)
		}
		if claimed {
			continue
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(r.pollInterval):
		}
	}
}

func (r *Runner) scheduleCleanup(ctx context.Context) {
	ticker := time.NewTicker(r.cleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			now := time.Now().UTC()
			_, err := r.repo.Enqueue(ctx, domain.Job{
				ID:          uuid.NewString(),
				Kind:        JobKindTokenCleanup,
				Payload:     []byte("{}"),
				Status:      domain.JobStatusPending,
				MaxAttempts: 3,
				RunAt:       now,
				CreatedAt:   now,
				UpdatedAt:   now,
			})
			if err != nil {
				r.log.Warn("failed to schedule token cleanup job", "error", err)
			}
		}
	}
}

func (r *Runner) execute(ctx context.Context, job domain.Job) {
	r.mu.RLock()
	fn, ok := r.handlers[job.Kind]
	r.mu.RUnlock()

	now := time.Now().UTC()
	if !ok {
		errMsg := fmt.Sprintf("no handler registered for job kind %q", job.Kind)
		r.log.Error("unknown job kind", "job_id", job.ID, "kind", job.Kind)
		_ = r.repo.MarkFailed(ctx, job.ID, errMsg, nil, now)
		r.metrics.ObserveJob(job.Kind, "failed")
		return
	}

	if err := fn(ctx, job.Payload); err != nil {
		if job.Attempts < job.MaxAttempts {
			delay := r.backoff(job.Attempts)
			retryAt := now.Add(delay)
			r.log.Warn("job failed, scheduling retry",
				"job_id", job.ID,
				"kind", job.Kind,
				"attempt", job.Attempts,
				"max_attempts", job.MaxAttempts,
				"retry_in", delay.String(),
				"error", err,
			)
			_ = r.repo.MarkFailed(ctx, job.ID, err.Error(), &retryAt, now)
			r.metrics.ObserveJob(job.Kind, "retried")
			return
		}

		r.log.Error("job reached max attempts and failed",
			"job_id", job.ID,
			"kind", job.Kind,
			"attempts", job.Attempts,
			"error", err,
		)
		_ = r.repo.MarkFailed(ctx, job.ID, err.Error(), nil, now)
		r.metrics.ObserveJob(job.Kind, "failed")
		return
	}

	_ = r.repo.MarkCompleted(ctx, job.ID, time.Now().UTC())
	r.metrics.ObserveJob(job.Kind, "completed")
	r.log.Info("job completed", "job_id", job.ID, "kind", job.Kind, "attempts", job.Attempts)
}

func (r *Runner) backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	factor := math.Pow(2, float64(attempt-1))
	delay := time.Duration(float64(r.baseBackoff) * factor)
	if delay > 15*time.Minute {
		return 15 * time.Minute
	}
	return delay
}
