package cache

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestMemoryStoreKVAndTTL(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	defer func() { _ = store.Close() }()
	store.nowFunc = func() time.Time { return now }

	ctx := context.Background()
	if err := store.Set(ctx, "post:1", []byte("hello"), 30*time.Second); err != nil {
		t.Fatalf("set failed: %v", err)
	}

	got, err := store.Get(ctx, "post:1")
	if err != nil || string(got) != "hello" {
		t.Fatalf("expected hello, got %q err=%v", string(got), err)
	}

	now = now.Add(31 * time.Second)
	if _, err := store.Get(ctx, "post:1"); !errors.Is(err, ErrCacheMiss) {
		t.Fatalf("expected ErrCacheMiss after TTL, got %v", err)
	}

	if err := store.Set(ctx, "post:2", []byte("bye"), 0); err != nil {
		t.Fatalf("set failed: %v", err)
	}
	if err := store.Delete(ctx, "post:2"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if _, err := store.Get(ctx, "post:2"); !errors.Is(err, ErrCacheMiss) {
		t.Fatalf("expected ErrCacheMiss after delete, got %v", err)
	}
}

func TestMemoryStoreRateLimit(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	defer func() { _ = store.Close() }()
	store.nowFunc = func() time.Time { return now }

	ctx := context.Background()
	allowed, remaining, _, err := store.AllowRateLimit(ctx, "ip:1.2.3.4", 2, time.Minute)
	if err != nil || !allowed || remaining != 1 {
		t.Fatalf("hit 1 unexpected: allowed=%v rem=%d err=%v", allowed, remaining, err)
	}

	allowed, remaining, _, err = store.AllowRateLimit(ctx, "ip:1.2.3.4", 2, time.Minute)
	if err != nil || !allowed || remaining != 0 {
		t.Fatalf("hit 2 unexpected: allowed=%v rem=%d err=%v", allowed, remaining, err)
	}

	allowed, remaining, retryAfter, err := store.AllowRateLimit(ctx, "ip:1.2.3.4", 2, time.Minute)
	if err != nil || allowed || remaining != 0 || retryAfter <= 0 {
		t.Fatalf("hit 3 expected blocked: allowed=%v rem=%d retry=%v err=%v", allowed, remaining, retryAfter, err)
	}

	// Next window resets counter.
	now = now.Add(time.Minute)
	allowed, remaining, _, err = store.AllowRateLimit(ctx, "ip:1.2.3.4", 2, time.Minute)
	if err != nil || !allowed || remaining != 1 {
		t.Fatalf("next window unexpected: allowed=%v rem=%d err=%v", allowed, remaining, err)
	}
}

func TestMemoryStoreCleanupRemovesExpiredEntries(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	store := newMemoryStoreWithInterval(0)
	defer func() { _ = store.Close() }()
	store.nowFunc = func() time.Time { return now }

	ctx := context.Background()
	_ = store.Set(ctx, "short", []byte("a"), 10*time.Second)
	_ = store.Set(ctx, "long", []byte("b"), 5*time.Minute)
	_, _, _, _ = store.AllowRateLimit(ctx, "rl:ip:1.2.3.4", 5, 30*time.Second)

	now = now.Add(45 * time.Second)
	removed := store.Cleanup()
	if removed != 2 {
		t.Fatalf("expected 2 expired entries removed (1 item + 1 window), got %d", removed)
	}
	if _, ok := store.items["short"]; ok {
		t.Fatal("expected short cache entry to be cleaned up")
	}
	if _, ok := store.items["long"]; !ok {
		t.Fatal("expected long cache entry to remain")
	}
	if len(store.windows) != 0 {
		t.Fatalf("expected expired rate window to be cleaned up, got %d", len(store.windows))
	}
}
