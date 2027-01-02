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

func TestPostCRUDAndTeamRoles(t *testing.T) {
	store, err := memory.NewSeededStore()
	if err != nil {
		t.Fatalf("seed store: %v", err)
	}
	cacheStore := cache.NewMemoryStore()
	svc := postuc.NewService(store.PostRepo()).WithCache(cacheStore)
	ctx := context.Background()
	sharedScope := domain.MustTeamScope(memory.DemoSharedTeamID)

	created, err := svc.Create(ctx, sharedScope, memory.DemoUserID, postuc.CreateInput{
		Title:     "My New Post",
		Content:   "Clean architecture makes testing easy.",
		Published: true,
	})
	if err != nil {
		t.Fatalf("create post: %v", err)
	}
	if created.TeamID != memory.DemoSharedTeamID {
		t.Fatalf("expected post team_id %q, got %q", memory.DemoSharedTeamID, created.TeamID)
	}

	// GetByID populates cache
	fetched, err := svc.GetByID(ctx, created.ID)
	if err != nil || fetched.Title != "My New Post" {
		t.Fatalf("get post failed: %v", err)
	}
	if _, err := cacheStore.Get(ctx, "post:"+created.ID); err != nil {
		t.Fatalf("expected post to be cached after GetByID, got %v", err)
	}

	// Another regular member in the same team cannot update or delete DemoUser's post
	otherTitle := "Hijacked Title"
	_, err = svc.Update(ctx, sharedScope, created.ID, memory.SecondUserID, domain.RoleMember, domain.TeamRoleMember, postuc.UpdateInput{Title: &otherTitle})
	if appErr, ok := apperr.As(err); !ok || appErr.Kind != apperr.KindForbidden {
		t.Fatalf("expected forbidden error on update, got %v", err)
	}
	err = svc.Delete(ctx, sharedScope, created.ID, memory.SecondUserID, domain.RoleMember, domain.TeamRoleMember)
	if appErr, ok := apperr.As(err); !ok || appErr.Kind != apperr.KindForbidden {
		t.Fatalf("expected forbidden error on delete, got %v", err)
	}

	// Author can update and cache is invalidated
	goodTitle := "Updated Clean Post"
	updated, err := svc.Update(ctx, sharedScope, created.ID, memory.DemoUserID, domain.RoleMember, domain.TeamRoleMember, postuc.UpdateInput{Title: &goodTitle})
	if err != nil || updated.Title != goodTitle {
		t.Fatalf("expected author update to succeed, got %v", err)
	}
	if _, err := cacheStore.Get(ctx, "post:"+created.ID); !errors.Is(err, cache.ErrCacheMiss) {
		t.Fatalf("expected cache entry to be invalidated on update, got %v", err)
	}

	// Team owner can update another member's post in the same team
	ownerTitle := "Moderated By Team Owner"
	moderated, err := svc.Update(ctx, sharedScope, created.ID, memory.AdminUserID, domain.RoleMember, domain.TeamRoleOwner, postuc.UpdateInput{Title: &ownerTitle})
	if err != nil || moderated.Title != ownerTitle {
		t.Fatalf("expected team owner update to succeed, got %v", err)
	}

	pub := true
	items, total, err := svc.List(ctx, domain.PostFilter{Limit: 10, Offset: 0, Published: &pub, Search: "Moderated By Team Owner"})
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("expected 1 search result, got len=%d total=%d err=%v", len(items), total, err)
	}

	// Populate cache again, then delete and verify cache invalidation
	_, _ = svc.GetByID(ctx, created.ID)
	if err := svc.Delete(ctx, sharedScope, created.ID, memory.AdminUserID, domain.RoleAdmin, domain.TeamRoleOwner); err != nil {
		t.Fatalf("admin delete failed: %v", err)
	}
	if _, err := cacheStore.Get(ctx, "post:"+created.ID); !errors.Is(err, cache.ErrCacheMiss) {
		t.Fatalf("expected cache entry to be invalidated on delete, got %v", err)
	}
}

func TestCrossTeamIsolation(t *testing.T) {
	store, err := memory.NewSeededStore()
	if err != nil {
		t.Fatalf("seed store: %v", err)
	}
	svc := postuc.NewService(store.PostRepo())
	ctx := context.Background()

	teamA := domain.MustTeamScope("personal-" + memory.DemoUserID)
	teamB := domain.MustTeamScope("personal-" + memory.SecondUserID)

	draftA, err := svc.Create(ctx, teamA, memory.DemoUserID, postuc.CreateInput{
		Title:     "Team A Secret Draft",
		Content:   "Only visible in Team A.",
		Published: false,
	})
	if err != nil {
		t.Fatalf("create draft in team A: %v", err)
	}

	// Team B member listing their team never sees Team A records.
	itemsB, _, err := svc.ListMine(ctx, teamB, memory.SecondUserID, domain.RoleMember, domain.TeamRoleOwner, domain.PostFilter{Limit: 20})
	if err != nil {
		t.Fatalf("team B list failed: %v", err)
	}
	for _, item := range itemsB {
		if item.ID == draftA.ID || item.TeamID != teamB.TeamID() {
			t.Fatalf("team B list leaked cross-team record: %+v", item)
		}
	}

	// Team B owner cannot read Team A's draft.
	if _, err := svc.GetByIDForActor(ctx, draftA.ID, memory.SecondUserID, domain.RoleMember, teamB.TeamID(), domain.TeamRoleOwner); err == nil {
		t.Fatal("expected team B owner to be blocked from reading team A draft")
	}

	// Team B owner cannot update Team A's post even as team owner of Team B.
	newTitle := "Cross-team hijack"
	_, err = svc.Update(ctx, teamB, draftA.ID, memory.SecondUserID, domain.RoleMember, domain.TeamRoleOwner, postuc.UpdateInput{Title: &newTitle})
	if appErr, ok := apperr.As(err); !ok || appErr.Kind != apperr.KindNotFound {
		t.Fatalf("expected not found for cross-team update, got %v", err)
	}

	// Team B owner cannot delete Team A's post.
	err = svc.Delete(ctx, teamB, draftA.ID, memory.SecondUserID, domain.RoleMember, domain.TeamRoleOwner)
	if appErr, ok := apperr.As(err); !ok || appErr.Kind != apperr.KindNotFound {
		t.Fatalf("expected not found for cross-team delete, got %v", err)
	}
}
