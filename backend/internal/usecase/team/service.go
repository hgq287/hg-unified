package team

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
	"github.com/hgq287/hg-unified/backend/internal/platform/validation"
	audituc "github.com/hgq287/hg-unified/backend/internal/usecase/audit"
)

const (
	JobKindEmailTeamInvite = "email.team_invite"
	inviteTTL              = 7 * 24 * time.Hour
)

var slugNonAlnum = regexp.MustCompile(`[^a-z0-9-]+`)

// CreateTeamInput holds fields for creating a new team.
type CreateTeamInput struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// UpdateTeamInput holds optional fields for renaming a team or updating its slug.
type UpdateTeamInput struct {
	Name *string `json:"name"`
	Slug *string `json:"slug"`
}

// CreateInviteInput holds fields for inviting a user by email to a team.
type CreateInviteInput struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

// ActiveTeamContext holds the resolved team and caller's role in it.
type ActiveTeamContext struct {
	Team domain.Team
	Role string
}

// Service implements multi-tenant team, member, and invite business rules.
type Service struct {
	teams domain.TeamRepository
	users domain.UserRepository
	jobs  domain.JobRepository
	audit *audituc.Service
}

// NewService creates a new team use case service.
func NewService(teams domain.TeamRepository, users domain.UserRepository) *Service {
	return &Service{teams: teams, users: users}
}

// WithAudit attaches an optional audit log service.
func (s *Service) WithAudit(audit *audituc.Service) *Service {
	s.audit = audit
	return s
}

// WithJobs attaches an optional background job repository for invite emails.
func (s *Service) WithJobs(jobs domain.JobRepository) *Service {
	s.jobs = jobs
	return s
}

// EnsurePersonalTeam returns the user's personal team, creating one if it does not exist yet.
func (s *Service) EnsurePersonalTeam(ctx context.Context, user domain.User) (domain.Team, error) {
	if existing, err := s.teams.FindPersonalByUser(ctx, user.ID); err == nil {
		return existing, nil
	}
	now := time.Now().UTC()
	teamID := "personal-" + user.ID
	name := strings.TrimSpace(user.Name)
	if name == "" {
		name = "Personal"
	}
	team := domain.Team{
		ID:         teamID,
		Name:       name + "'s Team",
		Slug:       teamID,
		IsPersonal: true,
		CreatedBy:  user.ID,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	owner := domain.TeamMember{
		TeamID:    teamID,
		UserID:    user.ID,
		Role:      domain.TeamRoleOwner,
		CreatedAt: now,
		UpdatedAt: now,
	}
	created, err := s.teams.Create(ctx, team, owner)
	if err != nil {
		// Handle concurrent signup race cleanly by reading the personal team again.
		if existing, findErr := s.teams.FindPersonalByUser(ctx, user.ID); findErr == nil {
			return existing, nil
		}
		return domain.Team{}, err
	}
	return created, nil
}

// ResolveActiveTeam resolves the active team for a signed-in user.
// When requestedTeamID is empty, it defaults to the user's personal team.
func (s *Service) ResolveActiveTeam(ctx context.Context, userID, requestedTeamID string) (ActiveTeamContext, error) {
	reqID := strings.TrimSpace(requestedTeamID)
	if reqID == "" {
		if personal, err := s.teams.FindPersonalByUser(ctx, userID); err == nil {
			role := personal.Role
			if role == "" {
				role = domain.TeamRoleOwner
			}
			return ActiveTeamContext{Team: personal, Role: role}, nil
		}
		if s.users != nil {
			u, err := s.users.FindByID(ctx, userID)
			if err != nil {
				return ActiveTeamContext{}, err
			}
			personal, err := s.EnsurePersonalTeam(ctx, u)
			if err != nil {
				return ActiveTeamContext{}, err
			}
			return ActiveTeamContext{Team: personal, Role: domain.TeamRoleOwner}, nil
		}
		return ActiveTeamContext{}, apperr.NotFound("Personal team not found.")
	}

	t, err := s.teams.FindByID(ctx, reqID)
	if err != nil {
		return ActiveTeamContext{}, err
	}
	member, err := s.teams.GetMember(ctx, t.ID, userID)
	if err != nil {
		if appErr, ok := apperr.As(err); ok && appErr.Kind == apperr.KindNotFound {
			return ActiveTeamContext{}, apperr.Forbidden("You are not a member of this team.")
		}
		return ActiveTeamContext{}, err
	}
	t.Role = member.Role
	return ActiveTeamContext{Team: t, Role: member.Role}, nil
}

// ListMyTeams returns every team the user belongs to, with their role in each.
func (s *Service) ListMyTeams(ctx context.Context, userID string) ([]domain.Team, error) {
	teams, err := s.teams.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(teams) == 0 && s.users != nil {
		if u, err := s.users.FindByID(ctx, userID); err == nil {
			if personal, err := s.EnsurePersonalTeam(ctx, u); err == nil {
				return []domain.Team{personal}, nil
			}
		}
	}
	return teams, nil
}

// CreateTeam creates a new non-personal team and assigns the creator as owner.
func (s *Service) CreateTeam(ctx context.Context, actorID string, in CreateTeamInput) (domain.Team, error) {
	name := strings.TrimSpace(in.Name)
	slug := normalizeSlug(in.Slug)
	if slug == "" {
		slug = normalizeSlug(name)
	}

	details := map[string]string{}
	if len(name) < 2 || len(name) > 80 {
		details["name"] = "Team name must be between 2 and 80 characters."
	}
	if len(slug) < 2 || len(slug) > 80 {
		details["slug"] = "Team slug must be between 2 and 80 lowercase letters, numbers, or hyphens."
	}
	if len(details) > 0 {
		return domain.Team{}, apperr.Validation("Please check the highlighted fields.", details)
	}

	now := time.Now().UTC()
	id := uuid.NewString()
	t := domain.Team{
		ID:         id,
		Name:       name,
		Slug:       slug,
		IsPersonal: false,
		CreatedBy:  actorID,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	owner := domain.TeamMember{
		TeamID:    id,
		UserID:    actorID,
		Role:      domain.TeamRoleOwner,
		CreatedAt: now,
		UpdatedAt: now,
	}
	created, err := s.teams.Create(ctx, t, owner)
	if err != nil {
		return domain.Team{}, err
	}
	s.audit.Record(ctx, actorID, "team.created", "team", created.ID, map[string]any{
		"name": created.Name,
		"slug": created.Slug,
	})
	return created, nil
}

// GetTeam returns team details if actorID is a member.
func (s *Service) GetTeam(ctx context.Context, actorID, teamID string) (domain.Team, error) {
	active, err := s.ResolveActiveTeam(ctx, actorID, teamID)
	if err != nil {
		return domain.Team{}, err
	}
	return active.Team, nil
}

// UpdateTeam renames a team or updates its slug. Requires owner or admin role.
func (s *Service) UpdateTeam(ctx context.Context, actorID, teamID string, in UpdateTeamInput) (domain.Team, error) {
	active, err := s.ResolveActiveTeam(ctx, actorID, teamID)
	if err != nil {
		return domain.Team{}, err
	}
	if active.Role != domain.TeamRoleOwner && active.Role != domain.TeamRoleAdmin {
		return domain.Team{}, apperr.Forbidden("Only team owners and admins can update team settings.")
	}

	team := active.Team
	details := map[string]string{}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if len(n) < 2 || len(n) > 80 {
			details["name"] = "Team name must be between 2 and 80 characters."
		} else {
			team.Name = n
		}
	}
	if in.Slug != nil {
		sl := normalizeSlug(*in.Slug)
		if len(sl) < 2 || len(sl) > 80 {
			details["slug"] = "Team slug must be between 2 and 80 lowercase letters, numbers, or hyphens."
		} else {
			team.Slug = sl
		}
	}
	if len(details) > 0 {
		return domain.Team{}, apperr.Validation("Please check the highlighted fields.", details)
	}

	team.UpdatedAt = time.Now().UTC()
	updated, err := s.teams.Update(ctx, team)
	if err != nil {
		return domain.Team{}, err
	}
	updated.Role = active.Role
	s.audit.Record(ctx, actorID, "team.updated", "team", updated.ID, map[string]any{
		"name": updated.Name,
		"slug": updated.Slug,
	})
	return updated, nil
}

// DeleteTeam deletes a non-personal team. Requires owner role.
func (s *Service) DeleteTeam(ctx context.Context, actorID, teamID string) error {
	active, err := s.ResolveActiveTeam(ctx, actorID, teamID)
	if err != nil {
		return err
	}
	if active.Role != domain.TeamRoleOwner {
		return apperr.Forbidden("Only team owners can delete a team.")
	}
	if active.Team.IsPersonal {
		return apperr.BadRequest("Personal teams cannot be deleted.")
	}
	if err := s.teams.Delete(ctx, teamID); err != nil {
		return err
	}
	s.audit.Record(ctx, actorID, "team.deleted", "team", teamID, map[string]any{
		"name": active.Team.Name,
	})
	return nil
}

// ListMembers lists members of a team for any member of that team.
func (s *Service) ListMembers(ctx context.Context, actorID, teamID string) ([]domain.TeamMemberWithUser, error) {
	if _, err := s.ResolveActiveTeam(ctx, actorID, teamID); err != nil {
		return nil, err
	}
	return s.teams.ListMembers(ctx, teamID)
}

// UpdateMemberRole updates a team member's role following owner/admin rules and last-owner protection.
func (s *Service) UpdateMemberRole(ctx context.Context, actorID, teamID, targetUserID, newRole string) (domain.TeamMember, error) {
	active, err := s.ResolveActiveTeam(ctx, actorID, teamID)
	if err != nil {
		return domain.TeamMember{}, err
	}
	if active.Role != domain.TeamRoleOwner && active.Role != domain.TeamRoleAdmin {
		return domain.TeamMember{}, apperr.Forbidden("Only team owners and admins can change member roles.")
	}

	role := strings.ToLower(strings.TrimSpace(newRole))
	if role != domain.TeamRoleOwner && role != domain.TeamRoleAdmin && role != domain.TeamRoleMember {
		return domain.TeamMember{}, apperr.Validation("Please check the highlighted fields.", map[string]string{
			"role": "Role must be owner, admin, or member.",
		})
	}

	target, err := s.teams.GetMember(ctx, teamID, targetUserID)
	if err != nil {
		return domain.TeamMember{}, err
	}

	// Only owners can grant or remove the owner role.
	if (role == domain.TeamRoleOwner || target.Role == domain.TeamRoleOwner) && active.Role != domain.TeamRoleOwner {
		return domain.TeamMember{}, apperr.Forbidden("Only team owners can grant or remove the owner role.")
	}

	// Protect the last remaining owner from demotion.
	if target.Role == domain.TeamRoleOwner && role != domain.TeamRoleOwner {
		owners, err := s.teams.CountOwners(ctx, teamID)
		if err != nil {
			return domain.TeamMember{}, err
		}
		if owners <= 1 {
			return domain.TeamMember{}, apperr.BadRequest("A team must always have at least one owner.")
		}
	}

	updated, err := s.teams.UpdateMemberRole(ctx, teamID, targetUserID, role, time.Now().UTC())
	if err != nil {
		return domain.TeamMember{}, err
	}
	s.audit.Record(ctx, actorID, "team.member_role_updated", "team", teamID, map[string]any{
		"target_user_id": targetUserID,
		"old_role":       target.Role,
		"new_role":       role,
	})
	return updated, nil
}

// RemoveMember removes a member from a team. Admins cannot remove owners, and the last owner cannot be removed.
func (s *Service) RemoveMember(ctx context.Context, actorID, teamID, targetUserID string) error {
	active, err := s.ResolveActiveTeam(ctx, actorID, teamID)
	if err != nil {
		return err
	}
	if active.Role != domain.TeamRoleOwner && active.Role != domain.TeamRoleAdmin {
		return apperr.Forbidden("Only team owners and admins can remove members.")
	}

	target, err := s.teams.GetMember(ctx, teamID, targetUserID)
	if err != nil {
		return err
	}
	if target.Role == domain.TeamRoleOwner {
		if active.Role != domain.TeamRoleOwner {
			return apperr.Forbidden("Only team owners can remove another owner.")
		}
		owners, err := s.teams.CountOwners(ctx, teamID)
		if err != nil {
			return err
		}
		if owners <= 1 {
			return apperr.BadRequest("Cannot remove the last owner of a team.")
		}
	}

	if err := s.teams.RemoveMember(ctx, teamID, targetUserID); err != nil {
		return err
	}
	s.audit.Record(ctx, actorID, "team.member_removed", "team", teamID, map[string]any{
		"target_user_id": targetUserID,
	})
	return nil
}

// LeaveTeam removes the signed-in user from a team, blocking personal teams and last owners.
func (s *Service) LeaveTeam(ctx context.Context, actorID, teamID string) error {
	active, err := s.ResolveActiveTeam(ctx, actorID, teamID)
	if err != nil {
		return err
	}
	if active.Team.IsPersonal {
		return apperr.BadRequest("You cannot leave your personal team.")
	}
	if active.Role == domain.TeamRoleOwner {
		owners, err := s.teams.CountOwners(ctx, teamID)
		if err != nil {
			return err
		}
		if owners <= 1 {
			return apperr.BadRequest("Assign another owner before leaving this team.")
		}
	}
	if err := s.teams.RemoveMember(ctx, teamID, actorID); err != nil {
		return err
	}
	s.audit.Record(ctx, actorID, "team.member_left", "team", teamID, nil)
	return nil
}

// ListInvites returns pending invites for a team. Requires owner or admin role.
func (s *Service) ListInvites(ctx context.Context, actorID, teamID string) ([]domain.TeamInvite, error) {
	active, err := s.ResolveActiveTeam(ctx, actorID, teamID)
	if err != nil {
		return nil, err
	}
	if active.Role != domain.TeamRoleOwner && active.Role != domain.TeamRoleAdmin {
		return nil, apperr.Forbidden("Only team owners and admins can view team invites.")
	}
	return s.teams.ListPendingInvites(ctx, teamID, time.Now().UTC())
}

// CreateInvite creates a single-use 7-day invite token, queues an email job, and records an audit log.
func (s *Service) CreateInvite(ctx context.Context, actorID, teamID string, in CreateInviteInput) (domain.TeamInvite, error) {
	active, err := s.ResolveActiveTeam(ctx, actorID, teamID)
	if err != nil {
		return domain.TeamInvite{}, err
	}
	if active.Role != domain.TeamRoleOwner && active.Role != domain.TeamRoleAdmin {
		return domain.TeamInvite{}, apperr.Forbidden("Only team owners and admins can invite members.")
	}

	email := validation.NormalizeEmail(in.Email)
	role := strings.ToLower(strings.TrimSpace(in.Role))
	if role == "" {
		role = domain.TeamRoleMember
	}

	details := map[string]string{}
	if !validation.IsValidEmail(email) {
		details["email"] = "Enter a valid email address."
	}
	if role != domain.TeamRoleOwner && role != domain.TeamRoleAdmin && role != domain.TeamRoleMember {
		details["role"] = "Role must be owner, admin, or member."
	}
	if len(details) > 0 {
		return domain.TeamInvite{}, apperr.Validation("Please check the highlighted fields.", details)
	}
	if role == domain.TeamRoleOwner && active.Role != domain.TeamRoleOwner {
		return domain.TeamInvite{}, apperr.Forbidden("Only team owners can invite someone as owner.")
	}

	rawToken, err := security.GenerateRandomToken(32)
	if err != nil {
		return domain.TeamInvite{}, apperr.Internal("Could not create invite token.", err)
	}

	now := time.Now().UTC()
	invite := domain.TeamInvite{
		ID:        uuid.NewString(),
		TeamID:    teamID,
		Email:     email,
		Role:      role,
		TokenHash: security.SHA256Hex(rawToken),
		InvitedBy: actorID,
		ExpiresAt: now.Add(inviteTTL),
		CreatedAt: now,
	}
	created, err := s.teams.CreateInvite(ctx, invite)
	if err != nil {
		return domain.TeamInvite{}, err
	}

	if s.jobs != nil {
		payload, _ := json.Marshal(map[string]string{
			"invite_id": created.ID,
			"team_id":   active.Team.ID,
			"team_name": active.Team.Name,
			"email":     created.Email,
			"role":      created.Role,
			"token":     rawToken,
		})
		_, _ = s.jobs.Enqueue(ctx, domain.Job{
			ID:          uuid.NewString(),
			Kind:        JobKindEmailTeamInvite,
			Payload:     payload,
			Status:      domain.JobStatusPending,
			MaxAttempts: 5,
			RunAt:       now,
			CreatedAt:   now,
			UpdatedAt:   now,
		})
	}

	s.audit.Record(ctx, actorID, "team.invite_created", "team", teamID, map[string]any{
		"invite_id": created.ID,
		"email":     created.Email,
		"role":      created.Role,
	})
	return created, nil
}

// RevokeInvite revokes a pending invite. Requires owner or admin role.
func (s *Service) RevokeInvite(ctx context.Context, actorID, teamID, inviteID string) error {
	active, err := s.ResolveActiveTeam(ctx, actorID, teamID)
	if err != nil {
		return err
	}
	if active.Role != domain.TeamRoleOwner && active.Role != domain.TeamRoleAdmin {
		return apperr.Forbidden("Only team owners and admins can revoke invites.")
	}
	if err := s.teams.RevokeInvite(ctx, teamID, inviteID, time.Now().UTC()); err != nil {
		return err
	}
	s.audit.Record(ctx, actorID, "team.invite_revoked", "team", teamID, map[string]any{
		"invite_id": inviteID,
	})
	return nil
}

// AcceptInvite verifies the single-use token, ensures the signed-in user's email matches, and adds them to the team.
func (s *Service) AcceptInvite(ctx context.Context, actorID, rawToken string) (domain.Team, error) {
	tok := strings.TrimSpace(rawToken)
	if tok == "" {
		return domain.Team{}, apperr.Validation("Please check the highlighted fields.", map[string]string{
			"token": "Invite token is required.",
		})
	}
	if s.users == nil {
		return domain.Team{}, apperr.Internal("User repository is not configured.", nil)
	}
	user, err := s.users.FindByID(ctx, actorID)
	if err != nil {
		return domain.Team{}, err
	}

	inv, err := s.teams.FindInviteByHash(ctx, security.SHA256Hex(tok))
	if err != nil {
		return domain.Team{}, apperr.BadRequest("Invite token is invalid.")
	}
	now := time.Now().UTC()
	if inv.RevokedAt != nil || inv.AcceptedAt != nil || now.After(inv.ExpiresAt) {
		return domain.Team{}, apperr.BadRequest("Invite token has expired or is no longer valid.")
	}
	if !strings.EqualFold(user.Email, inv.Email) {
		return domain.Team{}, apperr.Forbidden("This invite was sent to a different email address.")
	}

	if err := s.teams.MarkInviteAccepted(ctx, inv.ID, now); err != nil {
		return domain.Team{}, err
	}
	if err := s.teams.AddMember(ctx, domain.TeamMember{
		TeamID:    inv.TeamID,
		UserID:    user.ID,
		Role:      inv.Role,
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		return domain.Team{}, err
	}

	t, err := s.teams.FindByID(ctx, inv.TeamID)
	if err != nil {
		return domain.Team{}, err
	}
	t.Role = inv.Role

	s.audit.Record(ctx, actorID, "team.invite_accepted", "team", inv.TeamID, map[string]any{
		"invite_id": inv.ID,
		"role":      inv.Role,
	})
	return t, nil
}

func normalizeSlug(input string) string {
	s := strings.ToLower(strings.TrimSpace(input))
	s = strings.ReplaceAll(s, " ", "-")
	s = slugNonAlnum.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	return s
}
