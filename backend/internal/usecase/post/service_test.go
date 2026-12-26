package post_test

import (
	"context"
	"errors"
	"testing"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/cache"
	"github.com/hgq287/hg-unified/backend/internal/repository/memory"
	postuc "github.com/hgq287/hg-unified/backend/internal/usecase/post"
)

func TestPostCRUDAndOwnership(t *testing.T) {
	store, err := memory.NewSeededStore()
	if err != nil {
		t.Fatalf("seed store: %v", err)
	}
	cacheStore := cache.NewMemoryStore()
	svc := postuc.NewService(store.PostRepo()).WithCache(cacheStore)
	ctx := context.Background()

	created, err := svc.Create(ctx, memory.DemoUserID, postuc.CreateInput{
		Title:     "My New Post",
		Content:   "Clean architecture makes testing easy.",
		Published: true,
	})
	if err != nil {
		t.Fatalf("create post: %v", err)
	}

	// GetByID populates cache
	fetched, err := svc.GetByID(ctx, created.ID)
	if err != nil || fetched.Title != "My New Post" {
		t.Fatalf("get post failed: %v", err)
	}
	if _, err := cacheStore.Get(ctx, "post:"+created.ID); err != nil {
		t.Fatalf("expected post to be cached after GetByID, got %v", err)
	}

	// Another member cannot update or delete DemoUser's post
	otherTitle := "Hijacked Title"
	_, err = svc.Update(ctx, memory.SecondUserID, domain.RoleMember, created.ID, postuc.UpdateInput{Title: &otherTitle})
	if appErr, ok := apperr.As(err); !ok || appErr.Kind != apperr.KindForbidden {
		t.Fatalf("expected forbidden error on update, got %v", err)
	}
	err = svc.Delete(ctx, memory.SecondUserID, domain.RoleMember, created.ID)
	if appErr, ok := apperr.As(err); !ok || appErr.Kind != apperr.KindForbidden {
		t.Fatalf("expected forbidden error on delete, got %v", err)
	}

	// Owner can update and cache is invalidated
	goodTitle := "Updated Clean Post"
	updated, err := svc.Update(ctx, memory.DemoUserID, domain.RoleMember, created.ID, postuc.UpdateInput{Title: &goodTitle})
	if err != nil || updated.Title != goodTitle {
		t.Fatalf("expected owner update to succeed, got %v", err)
	}
	if _, err := cacheStore.Get(ctx, "post:"+created.ID); !errors.Is(err, cache.ErrCacheMiss) {
		t.Fatalf("expected cache entry to be invalidated on update, got %v", err)
	}

	// Admin can update another user's post
	adminTitle := "Moderated By Admin"
	moderated, err := svc.Update(ctx, memory.AdminUserID, domain.RoleAdmin, created.ID, postuc.UpdateInput{Title: &adminTitle})
	if err != nil || moderated.Title != adminTitle {
		t.Fatalf("expected admin update to succeed, got %v", err)
	}

	pub := true
	items, total, err := svc.List(ctx, domain.PostFilter{Limit: 10, Offset: 0, Published: &pub, Search: "Moderated By Admin"})
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("expected 1 search result, got len=%d total=%d err=%v", len(items), total, err)
	}

	// Populate cache again, then admin deletes and cache is invalidated
	_, _ = svc.GetByID(ctx, created.ID)
	if err := svc.Delete(ctx, memory.AdminUserID, domain.RoleAdmin, created.ID); err != nil {
		t.Fatalf("admin delete failed: %v", err)
	}
	if _, err := cacheStore.Get(ctx, "post:"+created.ID); !errors.Is(err, cache.ErrCacheMiss) {
		t.Fatalf("expected cache entry to be invalidated on delete, got %v", err)
	}
}
