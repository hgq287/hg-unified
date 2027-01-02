//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/postgres"
	pgrepo "github.com/hgq287/hg-unified/backend/internal/repository/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openIntegrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dbURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping real Postgres integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := postgres.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect to TEST_DATABASE_URL: %v", err)
	}
	t.Cleanup(pool.Close)

	// Run migrations twice to verify schema_migrations idempotency.
	if err := postgres.MigrateUp(ctx, pool); err != nil {
		t.Fatalf("first MigrateUp: %v", err)
	}
	if err := postgres.MigrateUp(ctx, pool); err != nil {
		t.Fatalf("second MigrateUp (idempotency check): %v", err)
	}

	// Start each test with clean tables so tests stay independent.
	_, err = pool.Exec(ctx, `
		TRUNCATE TABLE
			background_jobs,
			audit_logs,
			refresh_tokens,
			oauth_auth_codes,
			oauth_clients,
			files,
			team_invites,
			team_members,
			posts,
			teams,
			users
		RESTART IDENTITY CASCADE
	`)
	if err != nil {
		t.Fatalf("truncate tables: %v", err)
	}

	return pool
}

func TestPostgresRepositoriesEndToEnd(t *testing.T) {
	pool := openIntegrationPool(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	userRepo := pgrepo.NewUserRepository(pool)
	teamRepo := pgrepo.NewTeamRepository(pool)
	postRepo := pgrepo.NewPostRepository(pool)
	oauthRepo := pgrepo.NewOAuthRepository(pool)
	tokenRepo := pgrepo.NewRefreshTokenRepository(pool)
	auditRepo := pgrepo.NewAuditLogRepository(pool)
	jobRepo := pgrepo.NewJobRepository(pool)

	// 1. UserRepository: Create, FindByID, FindByEmail, Update, List, UpdateRole + RBAC check constraint
	userID := uuid.NewString()
	createdUser, err := userRepo.Create(ctx, domain.User{
		ID:           userID,
		Email:        "alice@example.com",
		Name:         "Alice",
		Role:         domain.RoleMember,
		PasswordHash: "$2a$10$examplehashvalue123456789012345678901234567890123456",
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		t.Fatalf("Create user: %v", err)
	}
	if createdUser.Role != domain.RoleMember {
		t.Fatalf("expected role %q, got %q", domain.RoleMember, createdUser.Role)
	}

	byID, err := userRepo.FindByID(ctx, userID)
	if err != nil || byID.Email != "alice@example.com" {
		t.Fatalf("FindByID failed: user=%+v err=%v", byID, err)
	}
	byEmail, err := userRepo.FindByEmail(ctx, "alice@example.com")
	if err != nil || byEmail.ID != userID {
		t.Fatalf("FindByEmail failed: user=%+v err=%v", byEmail, err)
	}

	byID.Name = "Alice Updated"
	byID.UpdatedAt = now.Add(time.Second)
	updatedUser, err := userRepo.Update(ctx, byID)
	if err != nil || updatedUser.Name != "Alice Updated" {
		t.Fatalf("Update user failed: user=%+v err=%v", updatedUser, err)
	}

	promoted, err := userRepo.UpdateRole(ctx, userID, domain.RoleAdmin, now.Add(2*time.Second))
	if err != nil || promoted.Role != domain.RoleAdmin {
		t.Fatalf("UpdateRole to admin failed: user=%+v err=%v", promoted, err)
	}

	// Database CHECK constraint should reject unsupported roles.
	if _, err := userRepo.UpdateRole(ctx, userID, "super-invalid", now.Add(3*time.Second)); err == nil {
		t.Fatalf("expected Postgres CHECK constraint error for invalid role, got nil")
	}

	users, totalUsers, err := userRepo.List(ctx, domain.UserFilter{Limit: 10, Offset: 0})
	if err != nil || totalUsers != 1 || len(users) != 1 {
		t.Fatalf("List users failed: len=%d total=%d err=%v", len(users), totalUsers, err)
	}

	// 2. PostRepository: Create, FindByID, List (search + published + pagination), Update, Delete
	teamID := uuid.NewString()
	if _, err := teamRepo.Create(ctx, domain.Team{
		ID:         teamID,
		Name:       "Integration Team",
		Slug:       "integration-team-" + teamID[:8],
		IsPersonal: true,
		CreatedBy:  userID,
		CreatedAt:  now,
		UpdatedAt:  now,
	}, domain.TeamMember{
		TeamID:    teamID,
		UserID:    userID,
		Role:      domain.TeamRoleOwner,
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create team: %v", err)
	}
	scope := domain.MustTeamScope(teamID)
	post1ID := uuid.NewString()
	post2ID := uuid.NewString()
	_, err = postRepo.Create(ctx, scope, domain.Post{
		ID:        post1ID,
		TeamID:    teamID,
		Title:     "Go Clean Architecture",
		Content:   "Real Postgres integration testing",
		Published: true,
		AuthorID:  userID,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatalf("Create post 1: %v", err)
	}
	_, err = postRepo.Create(ctx, scope, domain.Post{
		ID:        post2ID,
		TeamID:    teamID,
		Title:     "Draft Notes",
		Content:   "Unpublished draft content",
		Published: false,
		AuthorID:  userID,
		CreatedAt: now.Add(time.Second),
		UpdatedAt: now.Add(time.Second),
	})
	if err != nil {
		t.Fatalf("Create post 2: %v", err)
	}

	foundPost, err := postRepo.FindByID(ctx, post1ID)
	if err != nil || foundPost.Title != "Go Clean Architecture" {
		t.Fatalf("FindByID post failed: post=%+v err=%v", foundPost, err)
	}

	pub := true
	pubPosts, pubTotal, err := postRepo.ListPublic(ctx, domain.PostFilter{
		Limit:     10,
		Offset:    0,
		Published: &pub,
		Search:    "Clean",
	})
	if err != nil || pubTotal != 1 || len(pubPosts) != 1 || pubPosts[0].ID != post1ID {
		t.Fatalf("List filtered posts failed: len=%d total=%d err=%v", len(pubPosts), pubTotal, err)
	}

	foundPost.Title = "Go Clean Architecture v2"
	foundPost.UpdatedAt = now.Add(2 * time.Second)
	updatedPost, err := postRepo.Update(ctx, scope, foundPost)
	if err != nil || updatedPost.Title != "Go Clean Architecture v2" {
		t.Fatalf("Update post failed: post=%+v err=%v", updatedPost, err)
	}

	if err := postRepo.Delete(ctx, scope, post2ID); err != nil {
		t.Fatalf("Delete post 2: %v", err)
	}
	if _, err := postRepo.FindByID(ctx, post2ID); err == nil {
		t.Fatalf("expected error after deleting post 2, got nil")
	}

	// 3. OAuthRepository & RefreshTokenRepository
	clientID := "demo-client"
	err = oauthRepo.UpsertClient(ctx, domain.OAuthClient{
		ID:               uuid.NewString(),
		ClientID:         clientID,
		ClientSecretHash: "$2a$10$clientsecrethash123456789012345678901234567890123456",
		Name:             "Demo App",
		RedirectURIs:     []string{"http://localhost:5173/callback"},
		Grants:           []string{"authorization_code", "refresh_token"},
		CreatedAt:        now,
		UpdatedAt:        now,
	})
	if err != nil {
		t.Fatalf("UpsertClient: %v", err)
	}
	client, err := oauthRepo.FindClientByClientID(ctx, clientID)
	if err != nil || client.Name != "Demo App" {
		t.Fatalf("FindClientByClientID failed: client=%+v err=%v", client, err)
	}

	// Single-use authorization code
	codeHash := "code-hash-active"
	err = oauthRepo.SaveAuthCode(ctx, domain.AuthCode{
		CodeHash:    codeHash,
		ClientID:    clientID,
		UserID:      userID,
		RedirectURI: "http://localhost:5173/callback",
		Scope:       "read write",
		ExpiresAt:   now.Add(5 * time.Minute),
		CreatedAt:   now,
	})
	if err != nil {
		t.Fatalf("SaveAuthCode: %v", err)
	}
	consumed, err := oauthRepo.ConsumeAuthCode(ctx, codeHash)
	if err != nil || consumed.UserID != userID {
		t.Fatalf("ConsumeAuthCode first use failed: code=%+v err=%v", consumed, err)
	}
	if _, err := oauthRepo.ConsumeAuthCode(ctx, codeHash); err == nil {
		t.Fatalf("expected error on second ConsumeAuthCode (single-use), got nil")
	}

	// Expired auth code cleanup
	_ = oauthRepo.SaveAuthCode(ctx, domain.AuthCode{
		CodeHash:    "code-hash-expired",
		ClientID:    clientID,
		UserID:      userID,
		RedirectURI: "http://localhost:5173/callback",
		Scope:       "read",
		ExpiresAt:   now.Add(-5 * time.Minute),
		CreatedAt:   now.Add(-10 * time.Minute),
	})
	deletedCodes, err := oauthRepo.DeleteExpiredAuthCodes(ctx, now)
	if err != nil || deletedCodes < 1 {
		t.Fatalf("DeleteExpiredAuthCodes failed: deleted=%d err=%v", deletedCodes, err)
	}

	// Refresh tokens: save, find, revoke, delete expired
	err = tokenRepo.Save(ctx, domain.RefreshToken{
		ID:        uuid.NewString(),
		TokenHash: "refresh-hash-active",
		UserID:    userID,
		ClientID:  clientID,
		ExpiresAt: now.Add(24 * time.Hour),
		CreatedAt: now,
	})
	if err != nil {
		t.Fatalf("Save refresh token: %v", err)
	}
	foundTok, err := tokenRepo.FindByHash(ctx, "refresh-hash-active")
	if err != nil || foundTok.RevokedAt != nil {
		t.Fatalf("FindByHash active token failed: tok=%+v err=%v", foundTok, err)
	}
	if err := tokenRepo.RevokeByHash(ctx, "refresh-hash-active"); err != nil {
		t.Fatalf("RevokeByHash: %v", err)
	}
	revokedTok, err := tokenRepo.FindByHash(ctx, "refresh-hash-active")
	if err != nil || revokedTok.RevokedAt == nil {
		t.Fatalf("expected RevokedAt to be set, got tok=%+v err=%v", revokedTok, err)
	}

	_ = tokenRepo.Save(ctx, domain.RefreshToken{
		ID:        uuid.NewString(),
		TokenHash: "refresh-hash-expired",
		UserID:    userID,
		ClientID:  clientID,
		ExpiresAt: now.Add(-1 * time.Hour),
		CreatedAt: now.Add(-2 * time.Hour),
	})
	deletedToks, err := tokenRepo.DeleteExpired(ctx, now)
	if err != nil || deletedToks < 1 {
		t.Fatalf("DeleteExpired refresh tokens failed: deleted=%d err=%v", deletedToks, err)
	}

	// 4. AuditLogRepository: Record & List with filters
	err = auditRepo.Record(ctx, domain.AuditLog{
		ID:         uuid.NewString(),
		ActorID:    userID,
		Action:     "user.role_updated",
		TargetType: "user",
		TargetID:   userID,
		RequestID:  "req-123",
		IPAddress:  "127.0.0.1",
		Metadata:   map[string]any{"role": "admin"},
		CreatedAt:  now,
	})
	if err != nil {
		t.Fatalf("Record audit log: %v", err)
	}
	logs, totalLogs, err := auditRepo.List(ctx, domain.AuditLogFilter{
		Limit:   10,
		Offset:  0,
		Action:  "user.role_updated",
		ActorID: userID,
	})
	if err != nil || totalLogs != 1 || len(logs) != 1 || logs[0].RequestID != "req-123" {
		t.Fatalf("List audit logs failed: len=%d total=%d err=%v", len(logs), totalLogs, err)
	}

	// 5. JobRepository: Enqueue, CountPending, ClaimNext (FOR UPDATE SKIP LOCKED), MarkFailed retry, MarkCompleted
	payload, _ := json.Marshal(map[string]string{"email": "alice@example.com"})
	jobID := uuid.NewString()
	_, err = jobRepo.Enqueue(ctx, domain.Job{
		ID:          jobID,
		Kind:        "email.welcome",
		Payload:     payload,
		Status:      domain.JobStatusPending,
		Attempts:    0,
		MaxAttempts: 3,
		RunAt:       now.Add(-time.Second),
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		t.Fatalf("Enqueue job: %v", err)
	}

	pending, err := jobRepo.CountPending(ctx)
	if err != nil || pending != 1 {
		t.Fatalf("CountPending expected 1, got %d (err=%v)", pending, err)
	}

	claimed, ok, err := jobRepo.ClaimNext(ctx, now, now.Add(30*time.Second), "worker-1")
	if err != nil || !ok || claimed.ID != jobID || claimed.Attempts != 1 {
		t.Fatalf("ClaimNext failed: ok=%v job=%+v err=%v", ok, claimed, err)
	}

	// No other job should be claimable while this one is processing.
	if _, ok2, err := jobRepo.ClaimNext(ctx, now, now.Add(30*time.Second), "worker-2"); err != nil || ok2 {
		t.Fatalf("expected no second job to be claimed, ok=%v err=%v", ok2, err)
	}

	// Retry scheduling via MarkFailed
	retryAt := now.Add(time.Second)
	if err := jobRepo.MarkFailed(ctx, jobID, "temporary SMTP error", &retryAt, now); err != nil {
		t.Fatalf("MarkFailed: %v", err)
	}
	retried, ok, err := jobRepo.ClaimNext(ctx, now.Add(2*time.Second), now.Add(32*time.Second), "worker-1")
	if err != nil || !ok || retried.ID != jobID || retried.Attempts != 2 {
		t.Fatalf("ClaimNext after retry failed: ok=%v job=%+v err=%v", ok, retried, err)
	}

	// Complete job
	if err := jobRepo.MarkCompleted(ctx, jobID, now.Add(3*time.Second)); err != nil {
		t.Fatalf("MarkCompleted: %v", err)
	}
	pendingAfter, err := jobRepo.CountPending(ctx)
	if err != nil || pendingAfter != 0 {
		t.Fatalf("CountPending after completion expected 0, got %d (err=%v)", pendingAfter, err)
	}
}

func TestPostgresJobLeaseReapReleaseAndDead(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set, skipping Postgres integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	if err := postgres.MigrateUp(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	_, _ = pool.Exec(ctx, "TRUNCATE TABLE background_jobs")
	jobRepo := pgrepo.NewJobRepository(pool)
	now := time.Now().UTC().Truncate(time.Microsecond)

	jobID := uuid.NewString()
	_, err = jobRepo.Enqueue(ctx, domain.Job{
		ID:          jobID,
		Kind:        "email.welcome",
		Payload:     []byte("{}"),
		Status:      domain.JobStatusPending,
		MaxAttempts: 2,
		RunAt:       now.Add(-time.Second),
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	claimed, ok, err := jobRepo.ClaimNext(ctx, now, now.Add(-time.Millisecond), "crashed-worker")
	if err != nil || !ok || claimed.ID != jobID {
		t.Fatalf("ClaimNext expired: ok=%v err=%v", ok, err)
	}

	reaped, err := jobRepo.RequeueExpiredLeases(ctx, now)
	if err != nil || reaped != 1 {
		t.Fatalf("RequeueExpiredLeases expected 1, got %d (err=%v)", reaped, err)
	}

	reclaimed, ok, err := jobRepo.ClaimNext(ctx, now.Add(time.Second), now.Add(30*time.Second), "healthy-worker")
	if err != nil || !ok || reclaimed.ID != jobID {
		t.Fatalf("ClaimNext after reap: ok=%v err=%v", ok, err)
	}

	if err := jobRepo.RenewLease(ctx, jobID, "healthy-worker", now.Add(time.Minute), now.Add(2*time.Second)); err != nil {
		t.Fatalf("RenewLease: %v", err)
	}

	if err := jobRepo.ReleaseJob(ctx, jobID, "healthy-worker", now.Add(3*time.Second)); err != nil {
		t.Fatalf("ReleaseJob: %v", err)
	}

	afterRelease, ok, err := jobRepo.ClaimNext(ctx, now.Add(4*time.Second), now.Add(30*time.Second), "healthy-worker-2")
	if err != nil || !ok || afterRelease.ID != jobID {
		t.Fatalf("ClaimNext after release: ok=%v err=%v", ok, err)
	}

	if err := jobRepo.MarkFailed(ctx, jobID, "fatal", nil, now.Add(5*time.Second)); err != nil {
		t.Fatalf("MarkFailed dead: %v", err)
	}

	var status string
	if err := pool.QueryRow(ctx, "SELECT status FROM background_jobs WHERE id = $1", jobID).Scan(&status); err != nil {
		t.Fatalf("query status: %v", err)
	}
	if status != string(domain.JobStatusDead) {
		t.Fatalf("expected dead status, got %q", status)
	}
}

func TestPostgresConcurrentMigrateUp(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set, skipping Postgres integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	const workers = 6
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- postgres.MigrateUp(ctx, pool)
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent MigrateUp failed: %v", err)
		}
	}
}

func TestPostgresAuthTokensIdentitiesAndSessions(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set, skipping Postgres integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	if err := postgres.MigrateUp(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	_, _ = pool.Exec(ctx, "TRUNCATE TABLE user_identities, auth_tokens, refresh_tokens, users RESTART IDENTITY CASCADE")
	userRepo := pgrepo.NewUserRepository(pool)
	tokenRepo := pgrepo.NewRefreshTokenRepository(pool)
	authTokenRepo := pgrepo.NewAuthTokenRepository(pool)
	identityRepo := pgrepo.NewUserIdentityRepository(pool)

	now := time.Now().UTC().Truncate(time.Microsecond)
	u, err := userRepo.Create(ctx, domain.User{
		ID:           uuid.NewString(),
		Email:        "fullauth@example.com",
		Name:         "Full Auth",
		Role:         domain.RoleMember,
		PasswordHash: "hash-1",
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	// Single-use auth token
	tokHash := "sha256-test-token"
	if err := authTokenRepo.Save(ctx, domain.AuthToken{
		ID:        uuid.NewString(),
		TokenHash: tokHash,
		UserID:    u.ID,
		Purpose:   domain.AuthTokenPurposeEmailVerify,
		ExpiresAt: now.Add(time.Hour),
		CreatedAt: now,
	}); err != nil {
		t.Fatalf("save auth token: %v", err)
	}
	if _, err := authTokenRepo.ConsumeByHash(ctx, tokHash, domain.AuthTokenPurposeEmailVerify, now); err != nil {
		t.Fatalf("consume auth token: %v", err)
	}
	if _, err := authTokenRepo.ConsumeByHash(ctx, tokHash, domain.AuthTokenPurposeEmailVerify, now); err == nil {
		t.Fatalf("expected second consume of single-use auth token to fail")
	}

	// Mark verified & update password
	verified, err := userRepo.MarkEmailVerified(ctx, u.ID, now)
	if err != nil || verified.EmailVerifiedAt == nil {
		t.Fatalf("MarkEmailVerified: %v", err)
	}
	if err := userRepo.UpdatePassword(ctx, u.ID, "hash-2", now); err != nil {
		t.Fatalf("UpdatePassword: %v", err)
	}

	// Social identity
	if err := identityRepo.Save(ctx, domain.UserIdentity{
		ID:             uuid.NewString(),
		UserID:         u.ID,
		Provider:       "google",
		ProviderUserID: "g-123",
		Email:          u.Email,
		CreatedAt:      now,
	}); err != nil {
		t.Fatalf("save identity: %v", err)
	}
	ident, err := identityRepo.FindByProvider(ctx, "google", "g-123")
	if err != nil || ident.UserID != u.ID {
		t.Fatalf("FindByProvider: %+v err=%v", ident, err)
	}

	// Sessions (2 families)
	f1, f2 := uuid.NewString(), uuid.NewString()
	for i, fid := range []string{f1, f2} {
		if err := tokenRepo.Save(ctx, domain.RefreshToken{
			ID:         uuid.NewString(),
			FamilyID:   fid,
			TokenHash:  "rt-hash-" + fid,
			UserID:     u.ID,
			UserAgent:  "test-agent",
			IPAddress:  "127.0.0.1",
			LastUsedAt: now.Add(time.Duration(i) * time.Second),
			ExpiresAt:  now.Add(time.Hour),
			CreatedAt:  now,
		}); err != nil {
			t.Fatalf("save refresh token %d: %v", i, err)
		}
	}
	sessions, err := tokenRepo.ListActiveSessionsForUser(ctx, u.ID, now)
	if err != nil || len(sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %d (err=%v)", len(sessions), err)
	}
	if err := tokenRepo.RevokeOtherFamiliesForUser(ctx, u.ID, f2); err != nil {
		t.Fatalf("RevokeOtherFamiliesForUser: %v", err)
	}
	sessionsAfter, err := tokenRepo.ListActiveSessionsForUser(ctx, u.ID, now)
	if err != nil || len(sessionsAfter) != 1 || sessionsAfter[0].FamilyID != f2 {
		t.Fatalf("expected only f2 remaining, got %+v (err=%v)", sessionsAfter, err)
	}
}

func TestPostgresTeamsFilesAndCrossTeamIsolation(t *testing.T) {
	ctx := context.Background()
	pool := openIntegrationPool(t)

	userRepo := pgrepo.NewUserRepository(pool)
	teamRepo := pgrepo.NewTeamRepository(pool)
	postRepo := pgrepo.NewPostRepository(pool)
	fileRepo := pgrepo.NewFileRepository(pool)

	now := time.Now().UTC().Truncate(time.Microsecond)
	uA, err := userRepo.Create(ctx, domain.User{
		ID:           uuid.NewString(),
		Email:        "teama-" + uuid.NewString()[:8] + "@example.com",
		Name:         "Team A User",
		Role:         domain.RoleMember,
		PasswordHash: "hash",
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		t.Fatalf("create user A: %v", err)
	}
	uB, err := userRepo.Create(ctx, domain.User{
		ID:           uuid.NewString(),
		Email:        "teamb-" + uuid.NewString()[:8] + "@example.com",
		Name:         "Team B User",
		Role:         domain.RoleMember,
		PasswordHash: "hash",
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		t.Fatalf("create user B: %v", err)
	}

	teamA, err := teamRepo.Create(ctx, domain.Team{
		ID:         uuid.NewString(),
		Name:       "Team A",
		Slug:       "team-a-" + uuid.NewString()[:8],
		IsPersonal: true,
		CreatedBy:  uA.ID,
		CreatedAt:  now,
		UpdatedAt:  now,
	}, domain.TeamMember{TeamID: "", UserID: uA.ID, Role: domain.TeamRoleOwner, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		t.Fatalf("create team A: %v", err)
	}
	teamB, err := teamRepo.Create(ctx, domain.Team{
		ID:         uuid.NewString(),
		Name:       "Team B",
		Slug:       "team-b-" + uuid.NewString()[:8],
		IsPersonal: true,
		CreatedBy:  uB.ID,
		CreatedAt:  now,
		UpdatedAt:  now,
	}, domain.TeamMember{TeamID: "", UserID: uB.ID, Role: domain.TeamRoleOwner, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		t.Fatalf("create team B: %v", err)
	}

	scopeA := domain.MustTeamScope(teamA.ID)
	scopeB := domain.MustTeamScope(teamB.ID)

	pA, err := postRepo.Create(ctx, scopeA, domain.Post{
		ID:        uuid.NewString(),
		TeamID:    teamA.ID,
		Title:     "Team A Only",
		Content:   "Private",
		Published: false,
		AuthorID:  uA.ID,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatalf("create post A: %v", err)
	}

	// Team B cannot read, list, update, or delete Team A's post.
	if _, err := postRepo.FindByIDInTeam(ctx, scopeB, pA.ID); err == nil {
		t.Fatal("expected FindByIDInTeam with Team B scope to fail for Team A post")
	}
	listB, totalB, err := postRepo.ListByTeam(ctx, scopeB, domain.PostFilter{Limit: 20})
	if err != nil || totalB != 0 || len(listB) != 0 {
		t.Fatalf("expected Team B list to be empty, got len=%d total=%d err=%v", len(listB), totalB, err)
	}
	if _, err := postRepo.Update(ctx, scopeB, pA); err == nil {
		t.Fatal("expected cross-team Update to fail")
	}
	if err := postRepo.Delete(ctx, scopeB, pA.ID); err == nil {
		t.Fatal("expected cross-team Delete to fail")
	}

	// Team-scoped file isolation
	fA, err := fileRepo.Create(ctx, scopeA, domain.StoredFile{
		ID:          uuid.NewString(),
		TeamID:      teamA.ID,
		OwnerID:     uA.ID,
		Purpose:     "avatar",
		StorageKey:  teamA.ID + "/avatar/" + uuid.NewString(),
		ContentType: "image/png",
		SizeBytes:   123,
		Status:      domain.FileStatusPending,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		t.Fatalf("create file A: %v", err)
	}
	if _, err := fileRepo.FindByID(ctx, scopeB, fA.ID); err == nil {
		t.Fatal("expected cross-team file lookup to fail")
	}
}
