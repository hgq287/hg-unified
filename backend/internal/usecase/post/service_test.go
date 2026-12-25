package post_test

import (
	"context"
	"testing"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/repository/memory"
	postuc "github.com/hgq287/hg-unified/backend/internal/usecase/post"
)

func TestPostCRUDAndOwnership(t *testing.T) {
	store, err := memory.NewSeededStore()
	if err != nil {
		t.Fatalf("seed store: %v", err)
	}
	svc := postuc.NewService(store.PostRepo())
	ctx := context.Background()

	created, err := svc.Create(ctx, memory.DemoUserID, postuc.CreateInput{
		Title:     "My New Post",
		Content:   "Clean architecture makes testing easy.",
		Published: true,
	})
	if err != nil {
		t.Fatalf("create post: %v", err)
	}

	// Another user cannot update or delete DemoUser's post
	otherTitle := "Hijacked Title"
	_, err = svc.Update(ctx, memory.SecondUserID, created.ID, postuc.UpdateInput{Title: &otherTitle})
	if appErr, ok := apperr.As(err); !ok || appErr.Kind != apperr.KindForbidden {
		t.Fatalf("expected forbidden error on update, got %v", err)
	}
	err = svc.Delete(ctx, memory.SecondUserID, created.ID)
	if appErr, ok := apperr.As(err); !ok || appErr.Kind != apperr.KindForbidden {
		t.Fatalf("expected forbidden error on delete, got %v", err)
	}

	// Owner can update and list with search
	goodTitle := "Updated Clean Post"
	updated, err := svc.Update(ctx, memory.DemoUserID, created.ID, postuc.UpdateInput{Title: &goodTitle})
	if err != nil || updated.Title != goodTitle {
		t.Fatalf("expected owner update to succeed, got %v", err)
	}

	pub := true
	items, total, err := svc.List(ctx, domain.PostFilter{Limit: 10, Offset: 0, Published: &pub, Search: "Updated Clean"})
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("expected 1 search result, got len=%d total=%d err=%v", len(items), total, err)
	}

	// Owner can delete
	if err := svc.Delete(ctx, memory.DemoUserID, created.ID); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
}
