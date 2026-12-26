package worker_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/telemetry"
	"github.com/hgq287/hg-unified/backend/internal/repository/memory"
	"github.com/hgq287/hg-unified/backend/internal/worker"
)

func TestRunnerWelcomeRetryAndTokenCleanup(t *testing.T) {
	store := memory.NewStore()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	metrics := telemetry.NewMetrics()

	runner := worker.NewRunner(store.JobRepo(), worker.Options{
		Concurrency:  1,
		PollInterval: 10 * time.Millisecond,
		BaseBackoff:  5 * time.Millisecond,
		Logger:       log,
		Metrics:      metrics,
	})
	worker.RegisterDefaultHandlers(runner, log, store.TokenRepo(), store.OAuthRepo())

	ctx := context.Background()
	now := time.Now().UTC()

	// 1. Enqueue and run email.welcome
	_, err := store.JobRepo().Enqueue(ctx, domain.Job{
		ID:          uuid.NewString(),
		Kind:        worker.JobKindEmailWelcome,
		Payload:     []byte(`{"user_id":"u1","email":"new@example.com","name":"New User"}`),
		Status:      domain.JobStatusPending,
		MaxAttempts: 3,
		RunAt:       now,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		t.Fatalf("enqueue welcome: %v", err)
	}

	claimed, err := runner.ProcessOnce(ctx)
	if err != nil || !claimed {
		t.Fatalf("expected welcome job to run, claimed=%v err=%v", claimed, err)
	}

	pending, err := store.JobRepo().CountPending(ctx)
	if err != nil || pending != 0 {
		t.Fatalf("expected 0 pending jobs after welcome, got %d (err=%v)", pending, err)
	}

	// 2. Test retry on a flaky job (fails once, succeeds on attempt 2)
	var calls atomic.Int32
	runner.Register("test.flaky", func(_ context.Context, _ []byte) error {
		if calls.Add(1) == 1 {
			return errors.New("temporary failure")
		}
		return nil
	})

	_, err = store.JobRepo().Enqueue(ctx, domain.Job{
		ID:          uuid.NewString(),
		Kind:        "test.flaky",
		Payload:     []byte("{}"),
		Status:      domain.JobStatusPending,
		MaxAttempts: 3,
		RunAt:       now,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		t.Fatalf("enqueue flaky: %v", err)
	}

	// First attempt fails and reschedules
	if claimed, err := runner.ProcessOnce(ctx); err != nil || !claimed {
		t.Fatalf("expected first attempt to run, claimed=%v err=%v", claimed, err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 call, got %d", calls.Load())
	}

	// Wait past BaseBackoff (5ms) and run second attempt
	time.Sleep(15 * time.Millisecond)
	if claimed, err := runner.ProcessOnce(ctx); err != nil || !claimed {
		t.Fatalf("expected retry attempt to run, claimed=%v err=%v", claimed, err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected 2 calls after retry, got %d", calls.Load())
	}

	// 3. Test token.cleanup deletes expired refresh token and expired auth code
	if err := store.TokenRepo().Save(ctx, domain.RefreshToken{
		ID:        uuid.NewString(),
		TokenHash: "expired-token-hash",
		UserID:    "u1",
		ExpiresAt: now.Add(-1 * time.Hour),
		CreatedAt: now.Add(-2 * time.Hour),
	}); err != nil {
		t.Fatalf("save expired token: %v", err)
	}
	if err := store.OAuthRepo().SaveAuthCode(ctx, domain.AuthCode{
		CodeHash:    "expired-code-hash",
		ClientID:    "c1",
		UserID:      "u1",
		RedirectURI: "http://localhost",
		ExpiresAt:   now.Add(-10 * time.Minute),
		CreatedAt:   now.Add(-15 * time.Minute),
	}); err != nil {
		t.Fatalf("save expired code: %v", err)
	}

	_, err = store.JobRepo().Enqueue(ctx, domain.Job{
		ID:          uuid.NewString(),
		Kind:        worker.JobKindTokenCleanup,
		Payload:     []byte("{}"),
		Status:      domain.JobStatusPending,
		MaxAttempts: 2,
		RunAt:       time.Now().UTC(),
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("enqueue cleanup: %v", err)
	}

	if claimed, err := runner.ProcessOnce(ctx); err != nil || !claimed {
		t.Fatalf("expected cleanup job to run, claimed=%v err=%v", claimed, err)
	}

	if _, err := store.TokenRepo().FindByHash(ctx, "expired-token-hash"); err == nil {
		t.Fatal("expected expired refresh token to be deleted")
	}
}
