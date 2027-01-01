package team_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/repository/memory"
	teamuc "github.com/hgq287/hg-unified/backend/internal/usecase/team"
)

func TestTeamLifecycleRolesInvitesAndLastOwner(t *testing.T) {
	store, err := memory.NewSeededStore()
	if err != nil {
		t.Fatalf("seed store: %v", err)
	}
	svc := teamuc.NewService(store.TeamRepo(), store).WithJobs(store.JobRepo())
	ctx := context.Background()

	// Default active team is the user's personal team.
	active, err := svc.ResolveActiveTeam(ctx, memory.DemoUserID, "")
	if err != nil || !active.Team.IsPersonal || active.Role != domain.TeamRoleOwner {
		t.Fatalf("expected personal team default, got %+v err=%v", active, err)
	}

	// Personal team cannot be deleted.
	if err := svc.DeleteTeam(ctx, memory.DemoUserID, active.Team.ID); err == nil {
		t.Fatal("expected deleting personal team to fail")
	}

	// Create a new team as AdminUser.
	created, err := svc.CreateTeam(ctx, memory.AdminUserID, teamuc.CreateTeamInput{
		Name: "Platform Team",
	})
	if err != nil || created.Slug != "platform-team" {
		t.Fatalf("create team: %+v err=%v", created, err)
	}

	// Non-member gets 403 when resolving team.
	_, err = svc.ResolveActiveTeam(ctx, memory.SecondUserID, created.ID)
	if appErr, ok := apperr.As(err); !ok || appErr.Kind != apperr.KindForbidden {
		t.Fatalf("expected forbidden for non-member, got %v", err)
	}

	// Unknown team gets 404.
	_, err = svc.ResolveActiveTeam(ctx, memory.AdminUserID, "does-not-exist")
	if appErr, ok := apperr.As(err); !ok || appErr.Kind != apperr.KindNotFound {
		t.Fatalf("expected not found for unknown team, got %v", err)
	}

	// Cannot demote or leave as the last owner.
	if _, err := svc.UpdateMemberRole(ctx, memory.AdminUserID, created.ID, memory.AdminUserID, domain.TeamRoleAdmin); err == nil {
		t.Fatal("expected last owner demotion to fail")
	}
	if err := svc.LeaveTeam(ctx, memory.AdminUserID, created.ID); err == nil {
		t.Fatal("expected last owner leaving to fail")
	}

	// Invite SecondUser as admin.
	inv, err := svc.CreateInvite(ctx, memory.AdminUserID, created.ID, teamuc.CreateInviteInput{
		Email: memory.SecondUserEmail,
		Role:  domain.TeamRoleAdmin,
	})
	if err != nil || inv.Email != memory.SecondUserEmail {
		t.Fatalf("create invite: %+v err=%v", inv, err)
	}

	// Extract raw invite token from queued email job.
	jobs := store.ListJobs()
	if len(jobs) == 0 {
		t.Fatalf("expected invite email job, got 0")
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(jobs[0].Payload, &payload); err != nil || payload.Token == "" {
		t.Fatalf("expected raw token in job payload, got %s", string(jobs[0].Payload))
	}

	// Wrong user email cannot accept invite.
	if _, err := svc.AcceptInvite(ctx, memory.DemoUserID, payload.Token); err == nil {
		t.Fatal("expected wrong email user to be rejected on accept invite")
	}

	// Matching user accepts invite.
	joined, err := svc.AcceptInvite(ctx, memory.SecondUserID, payload.Token)
	if err != nil || joined.ID != created.ID || joined.Role != domain.TeamRoleAdmin {
		t.Fatalf("accept invite: %+v err=%v", joined, err)
	}

	// Token is single-use.
	if _, err := svc.AcceptInvite(ctx, memory.SecondUserID, payload.Token); err == nil {
		t.Fatal("expected second accept with same token to fail")
	}

	// Admin cannot promote themselves to owner or remove owner.
	if _, err := svc.UpdateMemberRole(ctx, memory.SecondUserID, created.ID, memory.SecondUserID, domain.TeamRoleOwner); err == nil {
		t.Fatal("expected admin promoting to owner to fail")
	}
	if err := svc.RemoveMember(ctx, memory.SecondUserID, created.ID, memory.AdminUserID); err == nil {
		t.Fatal("expected admin removing owner to fail")
	}

	// Owner promotes SecondUser to owner, then original owner can leave.
	if _, err := svc.UpdateMemberRole(ctx, memory.AdminUserID, created.ID, memory.SecondUserID, domain.TeamRoleOwner); err != nil {
		t.Fatalf("owner promote: %v", err)
	}
	if err := svc.LeaveTeam(ctx, memory.AdminUserID, created.ID); err != nil {
		t.Fatalf("leave after promoting another owner: %v", err)
	}
}
