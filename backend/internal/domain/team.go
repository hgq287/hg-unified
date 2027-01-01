package domain

import (
	"strings"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
)

const (
	TeamRoleOwner  = "owner"
	TeamRoleAdmin  = "admin"
	TeamRoleMember = "member"
)

// TeamScope is a required value type for every team-scoped repository query.
// Because a caller must pass a validated TeamScope, a repository method cannot
// accidentally omit the tenant filter.
type TeamScope struct {
	teamID string
}

// NewTeamScope validates and wraps a non-empty team ID.
func NewTeamScope(teamID string) (TeamScope, error) {
	id := strings.TrimSpace(teamID)
	if id == "" {
		return TeamScope{}, apperr.BadRequest("Active team ID is required.")
	}
	return TeamScope{teamID: id}, nil
}

// MustTeamScope panics if teamID is empty (intended for tests and seeds).
func MustTeamScope(teamID string) TeamScope {
	s, err := NewTeamScope(teamID)
	if err != nil {
		panic(err)
	}
	return s
}

// TeamID returns the validated team ID.
func (s TeamScope) TeamID() string {
	return s.teamID
}

// IsZero reports whether the scope has no team ID.
func (s TeamScope) IsZero() bool {
	return s.teamID == ""
}

// Team represents an organization or personal workspace.
type Team struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Slug       string    `json:"slug"`
	IsPersonal bool      `json:"is_personal"`
	CreatedBy  string    `json:"created_by"`
	Role       string    `json:"role,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// TeamMember links a user to a team with a role (owner, admin, or member).
type TeamMember struct {
	TeamID    string    `json:"team_id"`
	UserID    string    `json:"user_id"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TeamMemberWithUser combines membership with the member's public user profile.
type TeamMemberWithUser struct {
	TeamID    string    `json:"team_id"`
	UserID    string    `json:"user_id"`
	Role      string    `json:"role"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	AvatarURL string    `json:"avatar_url,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// TeamInvite represents a pending or completed email invitation to join a team.
type TeamInvite struct {
	ID         string     `json:"id"`
	TeamID     string     `json:"team_id"`
	Email      string     `json:"email"`
	Role       string     `json:"role"`
	TokenHash  string     `json:"-"`
	InvitedBy  string     `json:"invited_by"`
	ExpiresAt  time.Time  `json:"expires_at"`
	AcceptedAt *time.Time `json:"accepted_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// FileStatus tracks whether an uploaded file has been verified in object storage.
type FileStatus string

const (
	FileStatusPending FileStatus = "pending"
	FileStatusReady   FileStatus = "ready"
)

// StoredFile tracks an object uploaded to S3-compatible storage.
type StoredFile struct {
	ID          string     `json:"id"`
	TeamID      string     `json:"team_id"`
	OwnerID     string     `json:"owner_id"`
	Purpose     string     `json:"purpose"`
	StorageKey  string     `json:"storage_key"`
	ContentType string     `json:"content_type"`
	SizeBytes   int64      `json:"size_bytes"`
	Status      FileStatus `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}
