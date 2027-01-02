package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TeamRepository stores teams, team members, and team invites in Postgres.
type TeamRepository struct {
	pool *pgxpool.Pool
}

func NewTeamRepository(pool *pgxpool.Pool) *TeamRepository {
	return &TeamRepository{pool: pool}
}

func (r *TeamRepository) Create(ctx context.Context, team domain.Team, owner domain.TeamMember) (domain.Team, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Team{}, apperr.Internal("Could not start team creation transaction.", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const teamQ = `
INSERT INTO teams (id, name, slug, is_personal, created_by, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, name, slug, is_personal, created_by, created_at, updated_at`
	var out domain.Team
	err = tx.QueryRow(ctx, teamQ,
		team.ID, team.Name, strings.ToLower(team.Slug), team.IsPersonal, team.CreatedBy, team.CreatedAt, team.UpdatedAt,
	).Scan(&out.ID, &out.Name, &out.Slug, &out.IsPersonal, &out.CreatedBy, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.Team{}, apperr.Conflict("A team with that slug already exists.")
		}
		return domain.Team{}, apperr.Internal("Could not create team.", err)
	}

	const memQ = `
INSERT INTO team_members (team_id, user_id, role, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5)`
	if _, err := tx.Exec(ctx, memQ, out.ID, owner.UserID, owner.Role, owner.CreatedAt, owner.UpdatedAt); err != nil {
		return domain.Team{}, apperr.Internal("Could not add team owner.", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Team{}, apperr.Internal("Could not commit team creation.", err)
	}
	out.Role = owner.Role
	return out, nil
}

func (r *TeamRepository) FindByID(ctx context.Context, id string) (domain.Team, error) {
	const q = `SELECT id, name, slug, is_personal, created_by, created_at, updated_at FROM teams WHERE id = $1`
	var out domain.Team
	err := r.pool.QueryRow(ctx, q, id).Scan(&out.ID, &out.Name, &out.Slug, &out.IsPersonal, &out.CreatedBy, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Team{}, apperr.NotFound("Team not found.")
		}
		return domain.Team{}, apperr.Internal("Could not load team.", err)
	}
	return out, nil
}

func (r *TeamRepository) FindPersonalByUser(ctx context.Context, userID string) (domain.Team, error) {
	const q = `
SELECT t.id, t.name, t.slug, t.is_personal, t.created_by, m.role, t.created_at, t.updated_at
FROM teams t
JOIN team_members m ON m.team_id = t.id
WHERE t.created_by = $1 AND t.is_personal = TRUE AND m.user_id = $1
LIMIT 1`
	var out domain.Team
	err := r.pool.QueryRow(ctx, q, userID).Scan(&out.ID, &out.Name, &out.Slug, &out.IsPersonal, &out.CreatedBy, &out.Role, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Team{}, apperr.NotFound("Personal team not found.")
		}
		return domain.Team{}, apperr.Internal("Could not load personal team.", err)
	}
	return out, nil
}

func (r *TeamRepository) ListByUser(ctx context.Context, userID string) ([]domain.Team, error) {
	const q = `
SELECT t.id, t.name, t.slug, t.is_personal, t.created_by, m.role, t.created_at, t.updated_at
FROM teams t
JOIN team_members m ON m.team_id = t.id
WHERE m.user_id = $1
ORDER BY t.is_personal DESC, t.created_at ASC`
	rows, err := r.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, apperr.Internal("Could not list teams.", err)
	}
	defer rows.Close()

	out := make([]domain.Team, 0)
	for rows.Next() {
		var t domain.Team
		if err := rows.Scan(&t.ID, &t.Name, &t.Slug, &t.IsPersonal, &t.CreatedBy, &t.Role, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, apperr.Internal("Could not scan team.", err)
		}
		out = append(out, t)
	}
	return out, nil
}

func (r *TeamRepository) Update(ctx context.Context, team domain.Team) (domain.Team, error) {
	const q = `
UPDATE teams
SET name = $2, slug = $3, updated_at = $4
WHERE id = $1
RETURNING id, name, slug, is_personal, created_by, created_at, updated_at`
	var out domain.Team
	err := r.pool.QueryRow(ctx, q, team.ID, team.Name, strings.ToLower(team.Slug), team.UpdatedAt).
		Scan(&out.ID, &out.Name, &out.Slug, &out.IsPersonal, &out.CreatedBy, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Team{}, apperr.NotFound("Team not found.")
		}
		if isUniqueViolation(err) {
			return domain.Team{}, apperr.Conflict("A team with that slug already exists.")
		}
		return domain.Team{}, apperr.Internal("Could not update team.", err)
	}
	return out, nil
}

func (r *TeamRepository) Delete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM teams WHERE id = $1`, id)
	if err != nil {
		return apperr.Internal("Could not delete team.", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("Team not found.")
	}
	return nil
}

func (r *TeamRepository) GetMember(ctx context.Context, teamID, userID string) (domain.TeamMember, error) {
	const q = `SELECT team_id, user_id, role, created_at, updated_at FROM team_members WHERE team_id = $1 AND user_id = $2`
	var out domain.TeamMember
	err := r.pool.QueryRow(ctx, q, teamID, userID).Scan(&out.TeamID, &out.UserID, &out.Role, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.TeamMember{}, apperr.NotFound("Team member not found.")
		}
		return domain.TeamMember{}, apperr.Internal("Could not load team member.", err)
	}
	return out, nil
}

func (r *TeamRepository) AddMember(ctx context.Context, member domain.TeamMember) error {
	const q = `
INSERT INTO team_members (team_id, user_id, role, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (team_id, user_id) DO NOTHING`
	_, err := r.pool.Exec(ctx, q, member.TeamID, member.UserID, member.Role, member.CreatedAt, member.UpdatedAt)
	if err != nil {
		return apperr.Internal("Could not add team member.", err)
	}
	return nil
}

func (r *TeamRepository) UpdateMemberRole(ctx context.Context, teamID, userID, role string, updatedAt time.Time) (domain.TeamMember, error) {
	const q = `
UPDATE team_members
SET role = $3, updated_at = $4
WHERE team_id = $1 AND user_id = $2
RETURNING team_id, user_id, role, created_at, updated_at`
	var out domain.TeamMember
	err := r.pool.QueryRow(ctx, q, teamID, userID, role, updatedAt).
		Scan(&out.TeamID, &out.UserID, &out.Role, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.TeamMember{}, apperr.NotFound("Team member not found.")
		}
		return domain.TeamMember{}, apperr.Internal("Could not update member role.", err)
	}
	return out, nil
}

func (r *TeamRepository) RemoveMember(ctx context.Context, teamID, userID string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM team_members WHERE team_id = $1 AND user_id = $2`, teamID, userID)
	if err != nil {
		return apperr.Internal("Could not remove team member.", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("Team member not found.")
	}
	return nil
}

func (r *TeamRepository) ListMembers(ctx context.Context, teamID string) ([]domain.TeamMemberWithUser, error) {
	const q = `
SELECT m.team_id, m.user_id, m.role, u.name, u.email, m.created_at
FROM team_members m
JOIN users u ON u.id = m.user_id
WHERE m.team_id = $1
ORDER BY CASE m.role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END, m.created_at ASC`
	rows, err := r.pool.Query(ctx, q, teamID)
	if err != nil {
		return nil, apperr.Internal("Could not list team members.", err)
	}
	defer rows.Close()

	out := make([]domain.TeamMemberWithUser, 0)
	for rows.Next() {
		var m domain.TeamMemberWithUser
		if err := rows.Scan(&m.TeamID, &m.UserID, &m.Role, &m.Name, &m.Email, &m.CreatedAt); err != nil {
			return nil, apperr.Internal("Could not scan team member.", err)
		}
		out = append(out, m)
	}
	return out, nil
}

func (r *TeamRepository) CountOwners(ctx context.Context, teamID string) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM team_members WHERE team_id = $1 AND role = 'owner'`, teamID).Scan(&total)
	if err != nil {
		return 0, apperr.Internal("Could not count team owners.", err)
	}
	return total, nil
}

func (r *TeamRepository) CreateInvite(ctx context.Context, invite domain.TeamInvite) (domain.TeamInvite, error) {
	const q = `
INSERT INTO team_invites (id, team_id, email, role, token_hash, invited_by, expires_at, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, team_id, email, role, token_hash, invited_by, expires_at, accepted_at, revoked_at, created_at`
	var out domain.TeamInvite
	err := r.pool.QueryRow(ctx, q,
		invite.ID, invite.TeamID, strings.ToLower(invite.Email), invite.Role,
		invite.TokenHash, invite.InvitedBy, invite.ExpiresAt, invite.CreatedAt,
	).Scan(&out.ID, &out.TeamID, &out.Email, &out.Role, &out.TokenHash, &out.InvitedBy, &out.ExpiresAt, &out.AcceptedAt, &out.RevokedAt, &out.CreatedAt)
	if err != nil {
		return domain.TeamInvite{}, apperr.Internal("Could not create team invite.", err)
	}
	return out, nil
}

func (r *TeamRepository) ListPendingInvites(ctx context.Context, teamID string, now time.Time) ([]domain.TeamInvite, error) {
	const q = `
SELECT id, team_id, email, role, token_hash, invited_by, expires_at, accepted_at, revoked_at, created_at
FROM team_invites
WHERE team_id = $1 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > $2
ORDER BY created_at DESC`
	rows, err := r.pool.Query(ctx, q, teamID, now)
	if err != nil {
		return nil, apperr.Internal("Could not list team invites.", err)
	}
	defer rows.Close()

	out := make([]domain.TeamInvite, 0)
	for rows.Next() {
		var inv domain.TeamInvite
		if err := rows.Scan(&inv.ID, &inv.TeamID, &inv.Email, &inv.Role, &inv.TokenHash, &inv.InvitedBy, &inv.ExpiresAt, &inv.AcceptedAt, &inv.RevokedAt, &inv.CreatedAt); err != nil {
			return nil, apperr.Internal("Could not scan team invite.", err)
		}
		out = append(out, inv)
	}
	return out, nil
}

func (r *TeamRepository) FindInviteByHash(ctx context.Context, tokenHash string) (domain.TeamInvite, error) {
	const q = `
SELECT id, team_id, email, role, token_hash, invited_by, expires_at, accepted_at, revoked_at, created_at
FROM team_invites
WHERE token_hash = $1`
	var inv domain.TeamInvite
	err := r.pool.QueryRow(ctx, q, tokenHash).
		Scan(&inv.ID, &inv.TeamID, &inv.Email, &inv.Role, &inv.TokenHash, &inv.InvitedBy, &inv.ExpiresAt, &inv.AcceptedAt, &inv.RevokedAt, &inv.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.TeamInvite{}, apperr.NotFound("Invite not found.")
		}
		return domain.TeamInvite{}, apperr.Internal("Could not load invite.", err)
	}
	return inv, nil
}

func (r *TeamRepository) MarkInviteAccepted(ctx context.Context, inviteID string, acceptedAt time.Time) error {
	tag, err := r.pool.Exec(ctx, `UPDATE team_invites SET accepted_at = $2 WHERE id = $1 AND accepted_at IS NULL AND revoked_at IS NULL`, inviteID, acceptedAt)
	if err != nil {
		return apperr.Internal("Could not accept invite.", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.BadRequest("Invite has already been used or revoked.")
	}
	return nil
}

func (r *TeamRepository) RevokeInvite(ctx context.Context, teamID, inviteID string, revokedAt time.Time) error {
	tag, err := r.pool.Exec(ctx, `UPDATE team_invites SET revoked_at = $3 WHERE id = $1 AND team_id = $2 AND accepted_at IS NULL AND revoked_at IS NULL`, inviteID, teamID, revokedAt)
	if err != nil {
		return apperr.Internal("Could not revoke invite.", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("Pending invite not found.")
	}
	return nil
}
