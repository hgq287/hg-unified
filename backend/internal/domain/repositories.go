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
}

// PostRepository manages post storage.
type PostRepository interface {
	Create(ctx context.Context, post Post) (Post, error)
	FindByID(ctx context.Context, id string) (Post, error)
	List(ctx context.Context, filter PostFilter) ([]Post, int, error)
	Update(ctx context.Context, post Post) (Post, error)
	Delete(ctx context.Context, id string) error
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
	DeleteExpired(ctx context.Context, now time.Time) (int64, error)
}
