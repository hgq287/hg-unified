package user_test

import (
	"context"
	"testing"

	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/repository/memory"
	useruc "github.com/hgq287/hg-unified/backend/internal/usecase/user"
)

func TestGetAndUpdateProfile(t *testing.T) {
	store, err := memory.NewSeededStore()
	if err != nil {
		t.Fatalf("seed store: %v", err)
	}
	svc := useruc.NewService(store)
	ctx := context.Background()

	profile, err := svc.GetProfile(ctx, memory.DemoUserID)
	if err != nil {
		t.Fatalf("get profile: %v", err)
	}
	if profile.Email != memory.DemoUserEmail {
		t.Fatalf("unexpected email %q", profile.Email)
	}

	newName := "Demo Updated"
	updated, err := svc.UpdateProfile(ctx, memory.DemoUserID, useruc.UpdateProfileInput{Name: &newName})
	if err != nil {
		t.Fatalf("update profile: %v", err)
	}
	if updated.Name != newName {
		t.Fatalf("expected name %q, got %q", newName, updated.Name)
	}

	// Updating to another user's email returns 409 conflict
	takenEmail := memory.SecondUserEmail
	_, err = svc.UpdateProfile(ctx, memory.DemoUserID, useruc.UpdateProfileInput{Email: &takenEmail})
	appErr, ok := apperr.As(err)
	if !ok || appErr.Kind != apperr.KindConflict {
		t.Fatalf("expected conflict error, got %v", err)
	}
}
