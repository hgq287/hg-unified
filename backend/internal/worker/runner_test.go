package worker_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/repository/memory"
	"github.com/hgq287/hg-unified/backend/internal/worker"
)

func TestRunnerProcessesAndRetriesJobs(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	repo := store.JobRepo()

	runner := worker.NewRunner(repo, worker.Options{
		Concurrency:  1,
		PollInterval: 10 * time.Millisecond,
		BaseBackoff:  10 * time.Millisecond,
	})

	var attempts atomic.Int32
	runner.Register("test.flaky", func(_ context.Context, payload []byte) error {
		n := attempts.Add(1)
		if n == 1 {
			return errors.New("temporary failure")
		}
		var data map[string]string
		if err := json.Unmarshal(payload, &data); err != nil {
			return err
		}
		if data["hello"] != "world" {
			return errors.New("unexpected payload")
		}
		return nil
	})

	now := time.Now().UTC()
	payload, _ := json.Marshal(map[string]string{"hello": "world"})
	_, err := repo.Enqueue(ctx, domain.Job{
		ID:          uuid.NewString(),
		Kind:        "test.flaky",
		Payload:     payload,
		Status:      domain.JobStatusPending,
		MaxAttempts: 3,
		RunAt:       now.Add(-time.Second),
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	claimed, err := runner.ProcessOnce(ctx)
	if err != nil || !claimed {
		t.Fatalf("first ProcessOnce: claimed=%v err=%v", claimed, err)
	}
	if attempts.Load() != 1 {
		t.Fatalf("expected 1 attempt, got %d", attempts.Load())
	}

	time.Sleep(25 * time.Millisecond)

	claimed, err = runner.ProcessOnce(ctx)
	if err != nil || !claimed {
		t.Fatalf("second ProcessOnce: claimed=%v err=%v", claimed, err)
	}
	if attempts.Load() != 2 {
		t.Fatalf("expected 2 attempts, got %d", attempts.Load())
	}

	pending, err := repo.CountPending(ctx)
	if err != nil || pending != 0 {
		t.Fatalf("expected 0 pending jobs, got %d (err=%v)", pending, err)
	}
}

func TestRunnerMovesExhaustedJobToDead(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	repo := store.JobRepo()

	runner := worker.NewRunner(repo, worker.Options{
		Concurrency: 1,
		BaseBackoff: 5 * time.Millisecond,
	})
	runner.Register("test.always_fail", func(_ context.Context, _ []byte) error {
		return errors.New("permanent error")
	})

	now := time.Now().UTC()
	jobID := uuid.NewString()
	_, err := repo.Enqueue(ctx, domain.Job{
		ID:          jobID,
		Kind:        "test.always_fail",
		Payload:     []byte("{}"),
		Status:      domain.JobStatusPending,
		MaxAttempts: 2,
		RunAt:       now.Add(-time.Second),
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	if _, err := runner.ProcessOnce(ctx); err != nil {
		t.Fatalf("attempt 1: %v", err)
	}
	time.Sleep(15 * time.Millisecond)
	if _, err := runner.ProcessOnce(ctx); err != nil {
		t.Fatalf("attempt 2: %v", err)
	}

	j, ok := store.GetJob(jobID)
	if !ok {
		t.Fatalf("job not found")
	}
	if j.Status != domain.JobStatusDead {
		t.Fatalf("expected dead status after max attempts, got %q", j.Status)
	}
}

func TestRunnerRenewsLeaseWhileRunning(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	repo := store.JobRepo()

	runner := worker.NewRunner(repo, worker.Options{
		Concurrency:       1,
		LeaseDuration:     60 * time.Millisecond,
		HeartbeatInterval: 15 * time.Millisecond,
	})

	now := time.Now().UTC()
	jobID := uuid.NewString()
	_, err := repo.Enqueue(ctx, domain.Job{
		ID:          jobID,
		Kind:        "test.slow",
		Payload:     []byte("{}"),
		Status:      domain.JobStatusPending,
		MaxAttempts: 2,
		RunAt:       now.Add(-time.Second),
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	var firstLease, laterLease time.Time
	runner.Register("test.slow", func(_ context.Context, _ []byte) error {
		if j, ok := store.GetJob(jobID); ok && j.LockedUntil != nil {
			firstLease = *j.LockedUntil
		}
		time.Sleep(55 * time.Millisecond)
		if j, ok := store.GetJob(jobID); ok && j.LockedUntil != nil {
			laterLease = *j.LockedUntil
		}
		return nil
	})

	if _, err := runner.ProcessOnce(ctx); err != nil {
		t.Fatalf("ProcessOnce: %v", err)
	}
	if !laterLease.After(firstLease) {
		t.Fatalf("expected heartbeat to extend lease: first=%v later=%v", firstLease, laterLease)
	}
}

func TestRunnerReaperRequeuesExpiredLeases(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	repo := store.JobRepo()

	now := time.Now().UTC()
	requeueID := uuid.NewString()
	deadID := uuid.NewString()

	for _, j := range []domain.Job{
		{ID: requeueID, Kind: "test.reap", Status: domain.JobStatusPending, MaxAttempts: 3, RunAt: now.Add(-time.Minute), CreatedAt: now, UpdatedAt: now},
		{ID: deadID, Kind: "test.reap", Status: domain.JobStatusPending, MaxAttempts: 1, RunAt: now.Add(-time.Minute), CreatedAt: now, UpdatedAt: now},
	} {
		if _, err := repo.Enqueue(ctx, j); err != nil {
			t.Fatalf("enqueue: %v", err)
		}
	}

	// Claim both with already-expired leases to simulate a crashed worker.
	expired := now.Add(-time.Second)
	for i := 0; i < 2; i++ {
		if _, ok, err := repo.ClaimNext(ctx, now, expired, "crashed-worker"); err != nil || !ok {
			t.Fatalf("claim %d: ok=%v err=%v", i, ok, err)
		}
	}

	runner := worker.NewRunner(repo, worker.Options{})
	reaped, err := runner.ReapOnce(ctx)
	if err != nil {
		t.Fatalf("ReapOnce: %v", err)
	}
	if reaped != 2 {
		t.Fatalf("expected 2 reaped jobs, got %d", reaped)
	}

	j1, _ := store.GetJob(requeueID)
	if j1.Status != domain.JobStatusPending {
		t.Fatalf("expected requeueID to return to pending, got %q", j1.Status)
	}
	j2, _ := store.GetJob(deadID)
	if j2.Status != domain.JobStatusDead {
		t.Fatalf("expected exhausted deadID to move to dead, got %q", j2.Status)
	}
}

func TestRunnerReleasesInFlightJobOnGracefulShutdown(t *testing.T) {
	store := memory.NewStore()
	repo := store.JobRepo()

	now := time.Now().UTC()
	jobID := uuid.NewString()
	_, err := repo.Enqueue(context.Background(), domain.Job{
		ID:          jobID,
		Kind:        "test.blocking",
		Status:      domain.JobStatusPending,
		MaxAttempts: 2,
		RunAt:       now.Add(-time.Second),
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	started := make(chan struct{})
	runner := worker.NewRunner(repo, worker.Options{
		Concurrency:  1,
		PollInterval: 10 * time.Millisecond,
	})
	runner.Register("test.blocking", func(ctx context.Context, _ []byte) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		runner.Start(ctx)
	}()

	<-started
	cancel()
	<-done

	j, ok := store.GetJob(jobID)
	if !ok {
		t.Fatalf("job not found")
	}
	if j.Status != domain.JobStatusPending {
		t.Fatalf("expected released job to be pending, got %q", j.Status)
	}
	if j.Attempts != 0 {
		t.Fatalf("expected graceful release not to burn an attempt, got attempts=%d", j.Attempts)
	}
}
