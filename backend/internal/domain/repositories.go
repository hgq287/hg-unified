package domain

import (
	"context"
	"time"
)

// UserRepository manages user storage.
type UserRepository interface {
	Create(ctx context.Context, user User) (User, error)
	FindByID(ctx context.Context, id string) (User, error)
	FindByEmail(ctx context.Context, email string) (User, error)
	List(ctx context.Context, filter UserFilter) ([]User, int, error)
	Update(ctx context.Context, user User) (User, error)
	UpdateRole(ctx context.Context, id, role string, updatedAt time.Time) (User, error)
	UpdatePassword(ctx context.Context, id, passwordHash string, updatedAt time.Time) error
	MarkEmailVerified(ctx context.Context, id string, verifiedAt time.Time) (User, error)
	UpdateAvatar(ctx context.Context, id, avatarFileID string, updatedAt time.Time) (User, error)
}

// PostRepository manages post storage with explicit TeamScope for every team-scoped operation.
type PostRepository interface {
	Create(ctx context.Context, scope TeamScope, post Post) (Post, error)
	FindByID(ctx context.Context, id string) (Post, error)
	FindByIDInTeam(ctx context.Context, scope TeamScope, id string) (Post, error)
	ListPublic(ctx context.Context, filter PostFilter) ([]Post, int, error)
	ListByTeam(ctx context.Context, scope TeamScope, filter PostFilter) ([]Post, int, error)
	Update(ctx context.Context, scope TeamScope, post Post) (Post, error)
	Delete(ctx context.Context, scope TeamScope, id string) error
}

// TeamRepository manages teams, memberships, and invites.
type TeamRepository interface {
	Create(ctx context.Context, team Team, ownerMember TeamMember) (Team, error)
	FindByID(ctx context.Context, id string) (Team, error)
	FindPersonalByUser(ctx context.Context, userID string) (Team, error)
	ListByUser(ctx context.Context, userID string) ([]Team, error)
	Update(ctx context.Context, team Team) (Team, error)
	Delete(ctx context.Context, id string) error
	GetMember(ctx context.Context, teamID, userID string) (TeamMember, error)
	AddMember(ctx context.Context, member TeamMember) error
	UpdateMemberRole(ctx context.Context, teamID, userID, role string, updatedAt time.Time) (TeamMember, error)
	RemoveMember(ctx context.Context, teamID, userID string) error
	ListMembers(ctx context.Context, teamID string) ([]TeamMemberWithUser, error)
	CountOwners(ctx context.Context, teamID string) (int, error)
	CreateInvite(ctx context.Context, invite TeamInvite) (TeamInvite, error)
	ListPendingInvites(ctx context.Context, teamID string, now time.Time) ([]TeamInvite, error)
	FindInviteByHash(ctx context.Context, tokenHash string) (TeamInvite, error)
	MarkInviteAccepted(ctx context.Context, inviteID string, acceptedAt time.Time) error
	RevokeInvite(ctx context.Context, teamID, inviteID string, revokedAt time.Time) error
}

// FileRepository manages uploaded file metadata with explicit TeamScope for tenant isolation.
type FileRepository interface {
	Create(ctx context.Context, scope TeamScope, file StoredFile) (StoredFile, error)
	FindByID(ctx context.Context, scope TeamScope, id string) (StoredFile, error)
	FindByIDAnyTeam(ctx context.Context, id string) (StoredFile, error)
	MarkReady(ctx context.Context, scope TeamScope, id string, sizeBytes int64, contentType string, updatedAt time.Time) (StoredFile, error)
	Delete(ctx context.Context, scope TeamScope, id string) error
	ListStalePending(ctx context.Context, olderThan time.Time, limit int) ([]StoredFile, error)
	DeleteByID(ctx context.Context, id string) error
}

// AuditLogRepository manages security and activity audit records.
type AuditLogRepository interface {
	Record(ctx context.Context, entry AuditLog) error
	List(ctx context.Context, filter AuditLogFilter) ([]AuditLog, int, error)
}

// JobRepository manages queued background jobs.
type JobRepository interface {
	Enqueue(ctx context.Context, job Job) (Job, error)
	ClaimNext(ctx context.Context, now time.Time, leaseUntil time.Time, workerID string) (Job, bool, error)
	RenewLease(ctx context.Context, id string, workerID string, leaseUntil time.Time, now time.Time) error
	RequeueExpiredLeases(ctx context.Context, now time.Time) (int64, error)
	ReleaseJob(ctx context.Context, id string, workerID string, now time.Time) error
	MarkCompleted(ctx context.Context, id string, completedAt time.Time) error
	MarkFailed(ctx context.Context, id string, lastErr string, retryAt *time.Time, now time.Time) error
	CountPending(ctx context.Context) (int, error)
}

// OAuthRepository manages OAuth clients and authorization codes.
type OAuthRepository interface {
	FindClientByClientID(ctx context.Context, clientID string) (OAuthClient, error)
	UpsertClient(ctx context.Context, client OAuthClient) error
	SaveAuthCode(ctx context.Context, code AuthCode) error
	ConsumeAuthCode(ctx context.Context, codeHash string) (AuthCode, error)
	DeleteExpiredAuthCodes(ctx context.Context, now time.Time) (int64, error)
}

// RefreshTokenRepository manages stored refresh tokens.
type RefreshTokenRepository interface {
	Save(ctx context.Context, token RefreshToken) error
	FindByHash(ctx context.Context, tokenHash string) (RefreshToken, error)
	RevokeByHash(ctx context.Context, tokenHash string) error
	RevokeAllForUser(ctx context.Context, userID string) error
	ListActiveSessionsForUser(ctx context.Context, userID string, now time.Time) ([]RefreshToken, error)
	RevokeFamilyForUser(ctx context.Context, userID, familyID string) error
	RevokeOtherFamiliesForUser(ctx context.Context, userID, keepFamilyID string) error
	DeleteExpired(ctx context.Context, now time.Time) (int64, error)
}

// AuthTokenRepository manages single-use password reset and email verification tokens.
type AuthTokenRepository interface {
	Save(ctx context.Context, token AuthToken) error
	ConsumeByHash(ctx context.Context, tokenHash string, purpose AuthTokenPurpose, now time.Time) (AuthToken, error)
	InvalidateForUser(ctx context.Context, userID string, purpose AuthTokenPurpose, now time.Time) error
	DeleteExpired(ctx context.Context, now time.Time) (int64, error)
}

// UserIdentityRepository links OAuth provider identities to local users.
type UserIdentityRepository interface {
	FindByProvider(ctx context.Context, provider, providerUserID string) (UserIdentity, error)
	Save(ctx context.Context, identity UserIdentity) error
	ListByUser(ctx context.Context, userID string) ([]UserIdentity, error)
}
