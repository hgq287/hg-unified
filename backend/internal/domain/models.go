package domain

import "time"

// Supported user roles for role-based access control (RBAC).
const (
	RoleAdmin  = "admin"
	RoleMember = "member"
)

// IsValidRole reports whether role is one of the allowed user roles.
func IsValidRole(role string) bool {
	return role == RoleAdmin || role == RoleMember
}

// User represents a registered account.
type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	Role         string    `json:"role"`
	PasswordHash    string     `json:"-"`
	EmailVerifiedAt *time.Time `json:"email_verified_at,omitempty"`
	AvatarFileID    string     `json:"-"`
	AvatarURL       string     `json:"avatar_url,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// UserFilter holds pagination options for listing users.
type UserFilter struct {
	Limit  int
	Offset int
}

// Post represents a content item authored by a user.
type Post struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	Published bool      `json:"published"`
	TeamID    string    `json:"team_id"`
	AuthorID  string    `json:"author_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// PostFilter holds query options for listing posts.
type PostFilter struct {
	Limit     int
	Offset    int
	Published *bool
	Search    string
	AuthorID  string
	TeamID    string
}

// AuditLog records an important security or data change event.
type AuditLog struct {
	ID         string         `json:"id"`
	ActorID    string         `json:"actor_id"`
	Action     string         `json:"action"`
	TargetType string         `json:"target_type"`
	TargetID   string         `json:"target_id"`
	RequestID  string         `json:"request_id"`
	IPAddress  string         `json:"ip_address"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
}

// AuditLogFilter holds query options for listing audit logs.
type AuditLogFilter struct {
	Limit   int
	Offset  int
	Action  string
	ActorID string
}

// JobStatus tracks the lifecycle state of a background job.
type JobStatus string

const (
	JobStatusPending    JobStatus = "pending"
	JobStatusProcessing JobStatus = "processing"
	JobStatusCompleted  JobStatus = "completed"
	JobStatusFailed     JobStatus = "failed"
	JobStatusDead       JobStatus = "dead"
)

// Job represents an asynchronous unit of work handled by cmd/worker.
type Job struct {
	ID          string
	Kind        string
	Payload     []byte
	Status      JobStatus
	Attempts    int
	MaxAttempts int
	LastError   string
	RunAt       time.Time
	LockedAt    *time.Time
	LockedUntil *time.Time
	WorkerID    string
	CompletedAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// OAuthClient represents a registered OAuth 2.0 client application.
type OAuthClient struct {
	ID               string
	ClientID         string
	ClientSecretHash string
	Name             string
	RedirectURIs     []string
	Grants           []string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// AuthCode is a short-lived single-use OAuth 2.0 authorization code.
type AuthCode struct {
	CodeHash    string
	ClientID    string
	UserID      string
	RedirectURI string
	Scope       string
	ExpiresAt   time.Time
	UsedAt      *time.Time
	CreatedAt   time.Time
}

// RefreshToken represents a stored refresh token hash that can be rotated or revoked.
type RefreshToken struct {
	ID         string
	FamilyID   string
	TokenHash  string
	UserID     string
	ClientID   string
	UserAgent  string
	IPAddress  string
	LastUsedAt time.Time
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	CreatedAt  time.Time
}

// Session represents one active sign-in session (a refresh token family) for a user.
type Session struct {
	ID         string    `json:"id"`
	UserAgent  string    `json:"user_agent"`
	IPAddress  string    `json:"ip_address"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Current    bool      `json:"current"`
}

// AuthTokenPurpose identifies the purpose of a single-use hashed auth token.
type AuthTokenPurpose string

const (
	AuthTokenPurposePasswordReset AuthTokenPurpose = "password_reset"
	AuthTokenPurposeEmailVerify   AuthTokenPurpose = "email_verify"
)

// AuthToken stores a single-use hashed token for password reset or email verification.
type AuthToken struct {
	ID        string
	TokenHash string
	UserID    string
	Purpose   AuthTokenPurpose
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
}

// UserIdentity links an external OAuth provider account (such as Google or GitHub) to a local user.
type UserIdentity struct {
	ID             string
	UserID         string
	Provider       string
	ProviderUserID string
	Email          string
	CreatedAt      time.Time
}

// TokenPair is returned after signing in, signing up, or refreshing tokens.
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
}

// AuthResult combines the signed-in user and their new tokens.
type AuthResult struct {
	User   User      `json:"user"`
	Tokens TokenPair `json:"tokens"`
}
