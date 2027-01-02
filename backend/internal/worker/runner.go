package worker

import (
	"context"
	"errors"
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

// Options controls how the background worker polls, leases, retries, and reaps jobs.
type Options struct {
	Concurrency       int
	PollInterval      time.Duration
	BaseBackoff       time.Duration
	LeaseDuration     time.Duration
	HeartbeatInterval time.Duration
	ReapInterval      time.Duration
	CleanupInterval   time.Duration
	WorkerID          string
	Logger            *slog.Logger
	Metrics           *telemetry.Metrics
}

// Runner polls the job repository and runs registered handlers with leases, heartbeats, reaping, and graceful shutdown.
type Runner struct {
	repo              domain.JobRepository
	handlers          map[string]HandlerFunc
	mu                sync.RWMutex
	concurrency       int
	pollInterval      time.Duration
	baseBackoff       time.Duration
	leaseDuration     time.Duration
	heartbeatInterval time.Duration
	reapInterval      time.Duration
	cleanupInterval   time.Duration
	workerID          string
	log               *slog.Logger
	metrics           *telemetry.Metrics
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
	if opts.LeaseDuration <= 0 {
		opts.LeaseDuration = 30 * time.Second
	}
	if opts.HeartbeatInterval <= 0 {
		opts.HeartbeatInterval = opts.LeaseDuration / 3
		if opts.HeartbeatInterval <= 0 {
			opts.HeartbeatInterval = time.Second
		}
	}
	if opts.ReapInterval <= 0 {
		opts.ReapInterval = 15 * time.Second
	}
	if opts.WorkerID == "" {
		opts.WorkerID = uuid.NewString()
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	return &Runner{
		repo:              repo,
		handlers:          make(map[string]HandlerFunc),
		concurrency:       opts.Concurrency,
		pollInterval:      opts.PollInterval,
		baseBackoff:       opts.BaseBackoff,
		leaseDuration:     opts.LeaseDuration,
		heartbeatInterval: opts.HeartbeatInterval,
		reapInterval:      opts.ReapInterval,
		cleanupInterval:   opts.CleanupInterval,
		workerID:          opts.WorkerID,
		log:               opts.Logger,
		metrics:           opts.Metrics,
	}
}

// Register binds a job kind (such as "email.welcome") to its handler function.
func (r *Runner) Register(kind string, fn HandlerFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[kind] = fn
}

// Start runs the worker pool and lease reaper until ctx is canceled, then waits for in-flight jobs to settle.
func (r *Runner) Start(ctx context.Context) {
	var wg sync.WaitGroup

	// Recover expired leases from crashed workers right away and periodically.
	wg.Add(1)
	go func() {
		defer wg.Done()
		r.reapLoop(ctx)
	}()

	for i := 0; i < r.concurrency; i++ {
		wg.Add(1)
		go func(slot int) {
			defer wg.Done()
			r.loop(ctx, slot)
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

// ReapOnce requeues any processing jobs whose lease has expired.
func (r *Runner) ReapOnce(ctx context.Context) (int64, error) {
	return r.repo.RequeueExpiredLeases(ctx, time.Now().UTC())
}

// ProcessOnce claims and executes at most one due job. Returns true if a job was claimed.
func (r *Runner) ProcessOnce(ctx context.Context) (bool, error) {
	now := time.Now().UTC()
	leaseUntil := now.Add(r.leaseDuration)
	job, ok, err := r.repo.ClaimNext(ctx, now, leaseUntil, r.workerID)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}

	r.execute(ctx, job)
	return true, nil
}

func (r *Runner) reapLoop(ctx context.Context) {
	r.reapWithLog(ctx)
	ticker := time.NewTicker(r.reapInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.reapWithLog(ctx)
		}
	}
}

func (r *Runner) reapWithLog(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	reaped, err := r.ReapOnce(ctx)
	if err != nil {
		r.log.Warn("worker failed to reap expired leases", "error", err)
		return
	}
	if reaped > 0 {
		r.log.Info("requeued expired background jobs", "count", reaped)
	}
}

func (r *Runner) loop(ctx context.Context, slot int) {
	for {
		if ctx.Err() != nil {
			return
		}
		claimed, err := r.ProcessOnce(ctx)
		if err != nil && !errors.Is(err, context.Canceled) {
			r.log.Error("worker failed to claim job", "worker_slot", slot, "error", err)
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
			_, err = r.repo.Enqueue(ctx, domain.Job{
				ID:          uuid.NewString(),
				Kind:        JobKindUploadsCleanup,
				Payload:     []byte("{}"),
				Status:      domain.JobStatusPending,
				MaxAttempts: 3,
				RunAt:       now,
				CreatedAt:   now,
				UpdatedAt:   now,
			})
			if err != nil {
				r.log.Warn("failed to schedule uploads cleanup job", "error", err)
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
		r.log.Error("background job has no handler", "job_id", job.ID, "kind", job.Kind)
		_ = r.repo.MarkFailed(context.Background(), job.ID, errMsg, nil, now)
		if r.metrics != nil {
			r.metrics.ObserveJob(job.Kind, "dead")
		}
		return
	}

	// Renew the lease in the background while the handler runs.
	hbCtx, stopHeartbeat := context.WithCancel(context.Background())
	hbDone := make(chan struct{})
	go func() {
		defer close(hbDone)
		ticker := time.NewTicker(r.heartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-hbCtx.Done():
				return
			case <-ticker.C:
				t := time.Now().UTC()
				if err := r.repo.RenewLease(hbCtx, job.ID, r.workerID, t.Add(r.leaseDuration), t); err != nil && hbCtx.Err() == nil {
					r.log.Warn("failed to renew job lease", "job_id", job.ID, "error", err)
				}
			}
		}
	}()

	err := fn(ctx, job.Payload)
	stopHeartbeat()
	<-hbDone

	finishCtx, cancelFinish := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelFinish()

	if err == nil {
		if markErr := r.repo.MarkCompleted(finishCtx, job.ID, time.Now().UTC()); markErr != nil {
			r.log.Error("failed to mark job completed", "job_id", job.ID, "error", markErr)
		}
		if r.metrics != nil {
			r.metrics.ObserveJob(job.Kind, "completed")
		}
		return
	}

	// On graceful shutdown, release the in-flight job back to pending without burning an attempt.
	if ctx.Err() != nil && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
		if relErr := r.repo.ReleaseJob(finishCtx, job.ID, r.workerID, time.Now().UTC()); relErr != nil {
			r.log.Error("failed to release job on shutdown", "job_id", job.ID, "error", relErr)
		} else {
			r.log.Info("released in-flight job on shutdown", "job_id", job.ID, "kind", job.Kind)
		}
		return
	}

	var retryAt *time.Time
	status := "dead"
	if job.Attempts < job.MaxAttempts {
		delay := r.backoff(job.Attempts)
		next := time.Now().UTC().Add(delay)
		retryAt = &next
		status = "retry"
		r.log.Warn("background job failed, scheduling retry",
			"job_id", job.ID,
			"kind", job.Kind,
			"attempt", job.Attempts,
			"max_attempts", job.MaxAttempts,
			"retry_at", next.Format(time.RFC3339),
			"error", err,
		)
	} else {
		r.log.Error("background job moved to dead after max attempts",
			"job_id", job.ID,
			"kind", job.Kind,
			"attempts", job.Attempts,
			"error", err,
		)
	}

	if markErr := r.repo.MarkFailed(finishCtx, job.ID, err.Error(), retryAt, time.Now().UTC()); markErr != nil {
		r.log.Error("failed to record job failure", "job_id", job.ID, "error", markErr)
	}
	if r.metrics != nil {
		r.metrics.ObserveJob(job.Kind, status)
	}
}

func (r *Runner) backoff(attempt int) time.Duration {
	factor := math.Pow(2, float64(attempt-1))
	delay := time.Duration(float64(r.baseBackoff) * factor)
	if delay > 30*time.Minute {
		return 30 * time.Minute
	}
	return delay
}
