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

func TestDraftPrivacyAndListMine(t *testing.T) {
	store, err := memory.NewSeededStore()
	if err != nil {
		t.Fatalf("seed store: %v", err)
	}
	svc := postuc.NewService(store.PostRepo())
	ctx := context.Background()

	draftID := "aaaa3333-3333-4333-8333-333333333333"

	// Public GetByID hides drafts.
	if _, err := svc.GetByID(ctx, draftID); err == nil {
		t.Fatal("expected public GetByID to hide draft post")
	}
	// Another member cannot read DemoUser's draft.
	if _, err := svc.GetByIDForActor(ctx, draftID, memory.SecondUserID, domain.RoleMember); err == nil {
		t.Fatal("expected another member to be blocked from reading draft")
	}
	// Author can read their own draft.
	if got, err := svc.GetByIDForActor(ctx, draftID, memory.DemoUserID, domain.RoleMember); err != nil || got.ID != draftID {
		t.Fatalf("expected author to read draft, got id=%q err=%v", got.ID, err)
	}
	// Admin can read any draft.
	if got, err := svc.GetByIDForActor(ctx, draftID, memory.AdminUserID, domain.RoleAdmin); err != nil || got.ID != draftID {
		t.Fatalf("expected admin to read draft, got id=%q err=%v", got.ID, err)
	}

	// Public List returns only published posts even when published=false is requested.
	pubFalse := false
	items, total, err := svc.List(ctx, domain.PostFilter{Limit: 20, Published: &pubFalse})
	if err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("expected public List with published=false to return empty, got len=%d total=%d err=%v", len(items), total, err)
	}

	// ListMine returns drafts for the author.
	mine, mineTotal, err := svc.ListMine(ctx, memory.DemoUserID, domain.RoleMember, domain.PostFilter{Limit: 20, Published: &pubFalse})
	if err != nil || mineTotal != 1 || len(mine) != 1 || mine[0].ID != draftID {
		t.Fatalf("expected author ListMine to return their draft, got len=%d total=%d err=%v", len(mine), mineTotal, err)
	}
	// Another member's ListMine does not include DemoUser's draft.
	other, otherTotal, err := svc.ListMine(ctx, memory.SecondUserID, domain.RoleMember, domain.PostFilter{Limit: 20, Published: &pubFalse})
	if err != nil || otherTotal != 0 || len(other) != 0 {
		t.Fatalf("expected other member ListMine to return 0 drafts, got len=%d total=%d err=%v", len(other), otherTotal, err)
	}
}
