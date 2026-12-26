package cache

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestMemoryStoreKVAndTTL(t *testing.T) {
	store := NewMemoryStore()
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	store.nowFunc = func() time.Time { return now }

	ctx := context.Background()

	if _, err := store.Get(ctx, "missing"); !errors.Is(err, ErrCacheMiss) {
		t.Fatalf("expected ErrCacheMiss, got %v", err)
	}

	if err := store.Set(ctx, "post:1", []byte("hello"), 30*time.Second); err != nil {
		t.Fatalf("set failed: %v", err)
	}

	got, err := store.Get(ctx, "post:1")
	if err != nil || string(got) != "hello" {
		t.Fatalf("expected hello, got %q (err=%v)", string(got), err)
	}

	// Advance past TTL -> should expire
	now = now.Add(31 * time.Second)
	if _, err := store.Get(ctx, "post:1"); !errors.Is(err, ErrCacheMiss) {
		t.Fatalf("expected expired key to miss, got %v", err)
	}

	// Set and delete
	if err := store.Set(ctx, "post:2", []byte("world"), time.Minute); err != nil {
		t.Fatalf("set failed: %v", err)
	}
	if err := store.Delete(ctx, "post:2"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if _, err := store.Get(ctx, "post:2"); !errors.Is(err, ErrCacheMiss) {
		t.Fatalf("expected deleted key to miss, got %v", err)
	}
}

func TestMemoryStoreRateLimit(t *testing.T) {
	store := NewMemoryStore()
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	store.nowFunc = func() time.Time { return now }

	ctx := context.Background()
	for i := 1; i <= 3; i++ {
		allowed, remaining, _, err := store.AllowRateLimit(ctx, "rl:127.0.0.1", 3, time.Minute)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !allowed {
			t.Fatalf("request %d should be allowed", i)
		}
		if remaining != 3-i {
			t.Fatalf("request %d expected remaining %d, got %d", i, 3-i, remaining)
		}
	}

	// 4th request in same window should be rejected
	allowed, remaining, retryAfter, err := store.AllowRateLimit(ctx, "rl:127.0.0.1", 3, time.Minute)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if allowed || remaining != 0 || retryAfter <= 0 {
		t.Fatalf("expected rate limit rejection, got allowed=%v remaining=%d retryAfter=%v", allowed, remaining, retryAfter)
	}

	// Next window resets counter
	now = now.Add(61 * time.Second)
	allowed, remaining, _, err = store.AllowRateLimit(ctx, "rl:127.0.0.1", 3, time.Minute)
	if err != nil || !allowed || remaining != 2 {
		t.Fatalf("expected reset window to allow, got allowed=%v remaining=%d err=%v", allowed, remaining, err)
	}
}
