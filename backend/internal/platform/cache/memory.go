package cache

import (
	"context"
	"sync"
	"time"
)

type cacheEntry struct {
	value     []byte
	expiresAt time.Time
}

type rateWindow struct {
	count   int
	resetAt time.Time
}

// MemoryStore is a thread-safe in-memory cache and rate limiter used when REDIS_URL is empty.
type MemoryStore struct {
	mu        sync.Mutex
	items     map[string]cacheEntry
	windows   map[string]*rateWindow
	nowFunc   func() time.Time
	done      chan struct{}
	closeOnce sync.Once
}

// NewMemoryStore creates a new in-memory cache and rate limit store with periodic expired entry cleanup.
func NewMemoryStore() *MemoryStore {
	return newMemoryStoreWithInterval(time.Minute)
}

func newMemoryStoreWithInterval(cleanupInterval time.Duration) *MemoryStore {
	s := &MemoryStore{
		items:   make(map[string]cacheEntry),
		windows: make(map[string]*rateWindow),
		nowFunc: time.Now,
		done:    make(chan struct{}),
	}
	if cleanupInterval > 0 {
		go s.cleanupLoop(cleanupInterval)
	}
	return s
}

func (s *MemoryStore) cleanupLoop(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-ticker.C:
			s.Cleanup()
		}
	}
}

// Cleanup removes expired cache items and expired rate limit windows to bound memory usage.
func (s *MemoryStore) Cleanup() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFunc()
	removed := 0
	for k, entry := range s.items {
		if !entry.expiresAt.IsZero() && now.After(entry.expiresAt) {
			delete(s.items, k)
			removed++
		}
	}
	for k, w := range s.windows {
		if !now.Before(w.resetAt) {
			delete(s.windows, k)
			removed++
		}
	}
	return removed
}

func (s *MemoryStore) Get(_ context.Context, key string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.items[key]
	if !ok {
		return nil, ErrCacheMiss
	}
	if !entry.expiresAt.IsZero() && s.nowFunc().After(entry.expiresAt) {
		delete(s.items, key)
		return nil, ErrCacheMiss
	}
	out := make([]byte, len(entry.value))
	copy(out, entry.value)
	return out, nil
}

func (s *MemoryStore) Set(_ context.Context, key string, value []byte, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cp := make([]byte, len(value))
	copy(cp, value)
	var exp time.Time
	if ttl > 0 {
		exp = s.nowFunc().Add(ttl)
	}
	s.items[key] = cacheEntry{value: cp, expiresAt: exp}
	return nil
}

func (s *MemoryStore) Delete(_ context.Context, keys ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, key := range keys {
		delete(s.items, key)
	}
	return nil
}

func (s *MemoryStore) AllowRateLimit(_ context.Context, key string, limit int, window time.Duration) (bool, int, time.Duration, error) {
	if limit <= 0 || window <= 0 {
		return true, 0, 0, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFunc()
	w, ok := s.windows[key]
	if !ok || !now.Before(w.resetAt) {
		w = &rateWindow{count: 0, resetAt: now.Add(window)}
		s.windows[key] = w
	}

	w.count++
	if w.count > limit {
		retryAfter := w.resetAt.Sub(now)
		if retryAfter < 0 {
			retryAfter = 0
		}
		return false, 0, retryAfter, nil
	}
	return true, limit - w.count, 0, nil
}

func (s *MemoryStore) Close() error {
	s.closeOnce.Do(func() {
		close(s.done)
	})
	return nil
}
