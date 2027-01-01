package memory

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/security"
)

// Demo credentials used by the stateful local mock server and tests.
const (
	AdminUserID       = "00000000-0000-4000-8000-000000000001"
	AdminUserEmail    = "admin@example.com"
	AdminUserPassword = "Password123!"
	DemoUserID        = "11111111-1111-4111-8111-111111111111"
	DemoUserEmail     = "demo@example.com"
	DemoUserPassword  = "DemoPass123!"
	SecondUserID      = "22222222-2222-4222-8222-222222222222"
	SecondUserEmail   = "alex@example.com"
	SecondUserPass    = "AlexPass123!"
	DemoClientID      = "hg-web-demo"
	DemoClientSecret  = "demo-client-secret"
	DemoRedirectURI   = "http://localhost:5173/oauth/callback"
)

// Store is a thread-safe in-memory store that implements all domain repositories.
// It powers both unit/HTTP tests and the local fake Go backend (cmd/mock).
type Store struct {
	mu        sync.RWMutex
	users     map[string]domain.User
	posts     map[string]domain.Post
	clients   map[string]domain.OAuthClient
	codes     map[string]domain.AuthCode
	tokens    map[string]domain.RefreshToken
	auditLogs []domain.AuditLog
	jobs       map[string]domain.Job
	authTokens map[string]domain.AuthToken
	identities map[string]domain.UserIdentity
}

// NewStore creates an empty in-memory store.
func NewStore() *Store {
	return &Store{
		users:     make(map[string]domain.User),
		posts:     make(map[string]domain.Post),
		clients:   make(map[string]domain.OAuthClient),
		codes:     make(map[string]domain.AuthCode),
		tokens:    make(map[string]domain.RefreshToken),
		auditLogs: make([]domain.AuditLog, 0),
		jobs:       make(map[string]domain.Job),
		authTokens: make(map[string]domain.AuthToken),
		identities: make(map[string]domain.UserIdentity),
	}
}

// NewSeededStore creates an in-memory store preloaded with realistic demo data.
func NewSeededStore() (*Store, error) {
	s := NewStore()
	now := time.Now().UTC()

	adminHash, err := security.HashPassword(AdminUserPassword)
	if err != nil {
		return nil, err
	}
	demoHash, err := security.HashPassword(DemoUserPassword)
	if err != nil {
		return nil, err
	}
	alexHash, err := security.HashPassword(SecondUserPass)
	if err != nil {
		return nil, err
	}
	clientHash, err := security.HashPassword(DemoClientSecret)
	if err != nil {
		return nil, err
	}

	s.users[AdminUserID] = domain.User{
		ID:           AdminUserID,
		Email:        AdminUserEmail,
		Name:         "Admin User",
		Role:         domain.RoleAdmin,
		PasswordHash: adminHash,
		CreatedAt:    now.Add(-72 * time.Hour),
		UpdatedAt:    now.Add(-72 * time.Hour),
	}
	s.users[DemoUserID] = domain.User{
		ID:           DemoUserID,
		Email:        DemoUserEmail,
		Name:         "Demo User",
		Role:         domain.RoleMember,
		PasswordHash: demoHash,
		CreatedAt:    now.Add(-48 * time.Hour),
		UpdatedAt:    now.Add(-48 * time.Hour),
	}
	s.users[SecondUserID] = domain.User{
		ID:           SecondUserID,
		Email:        SecondUserEmail,
		Name:         "Alex Nguyen",
		Role:         domain.RoleMember,
		PasswordHash: alexHash,
		CreatedAt:    now.Add(-24 * time.Hour),
		UpdatedAt:    now.Add(-24 * time.Hour),
	}

	seedPosts := []domain.Post{
		{
			ID:        "aaaa1111-1111-4111-8111-111111111111",
			Title:     "Welcome to hg-unified",
			Content:   "This starter project pairs a clean Go backend with a Vue 3 TypeScript web app. Changes you make in mock mode stay in memory while the server runs.",
			Published: true,
			AuthorID:  DemoUserID,
			CreatedAt: now.Add(-6 * time.Hour),
			UpdatedAt: now.Add(-6 * time.Hour),
		},
		{
			ID:        "aaaa2222-2222-4222-8222-222222222222",
			Title:     "How clean architecture keeps code simple",
			Content:   "Domain models and business rules never import HTTP, gRPC, or SQL packages. That makes it easy to swap Postgres for an in-memory mock.",
			Published: true,
			AuthorID:  DemoUserID,
			CreatedAt: now.Add(-4 * time.Hour),
			UpdatedAt: now.Add(-4 * time.Hour),
		},
		{
			ID:        "aaaa3333-3333-4333-8333-333333333333",
			Title:     "Draft: Notes for our next release",
			Content:   "Working checklist: add more endpoints, review Postman mock examples, and connect CI checks.",
			Published: false,
			AuthorID:  DemoUserID,
			CreatedAt: now.Add(-2 * time.Hour),
			UpdatedAt: now.Add(-2 * time.Hour),
		},
		{
			ID:        "aaaa4444-4444-4444-8444-444444444444",
			Title:     "Streaming posts with gRPC",
			Content:   "PostService uses the exact same post use case as REST, so validation and ownership rules stay in one place.",
			Published: true,
			AuthorID:  SecondUserID,
			CreatedAt: now.Add(-1 * time.Hour),
			UpdatedAt: now.Add(-1 * time.Hour),
		},
	}
	for _, p := range seedPosts {
		s.posts[p.ID] = p
	}

	s.clients[DemoClientID] = domain.OAuthClient{
		ID:               "cccc1111-1111-4111-8111-111111111111",
		ClientID:         DemoClientID,
		ClientSecretHash: clientHash,
		Name:             "hg-unified Web Demo",
		RedirectURIs:     []string{DemoRedirectURI},
		Grants:           []string{"password", "authorization_code", "refresh_token"},
		CreatedAt:        now.Add(-48 * time.Hour),
		UpdatedAt:        now.Add(-48 * time.Hour),
	}

	return s, nil
}

// --- UserRepository ---

func (s *Store) Create(_ context.Context, u domain.User) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.users {
		if existing.Email == u.Email {
			return domain.User{}, apperr.Conflict("This email address is already registered.")
		}
	}
	if u.Role == "" {
		u.Role = domain.RoleMember
	}
	s.users[u.ID] = u
	return u, nil
}

func (s *Store) FindByID(_ context.Context, id string) (domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[id]
	if !ok {
		return domain.User{}, apperr.NotFound("User not found.")
	}
	return u, nil
}

func (s *Store) FindByEmail(_ context.Context, email string) (domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.users {
		if u.Email == email {
			return u, nil
		}
	}
	return domain.User{}, apperr.NotFound("User not found.")
}

func (s *Store) List(_ context.Context, filter domain.UserFilter) ([]domain.User, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	all := make([]domain.User, 0, len(s.users))
	for _, u := range s.users {
		all = append(all, u)
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].CreatedAt.After(all[j].CreatedAt)
	})

	total := len(all)
	if filter.Offset >= total {
		return []domain.User{}, total, nil
	}
	end := filter.Offset + filter.Limit
	if end > total {
		end = total
	}
	return all[filter.Offset:end], total, nil
}

func (s *Store) Update(_ context.Context, u domain.User) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[u.ID]; !ok {
		return domain.User{}, apperr.NotFound("User not found.")
	}
	for _, existing := range s.users {
		if existing.ID != u.ID && existing.Email == u.Email {
			return domain.User{}, apperr.Conflict("This email address is already used by another account.")
		}
	}
	s.users[u.ID] = u
	return u, nil
}

func (s *Store) UpdateRole(_ context.Context, id, role string, updatedAt time.Time) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	if !ok {
		return domain.User{}, apperr.NotFound("User not found.")
	}
	u.Role = role
	u.UpdatedAt = updatedAt
	s.users[id] = u
	return u, nil
}

func (s *Store) UpdatePassword(_ context.Context, id, passwordHash string, updatedAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	if !ok {
		return apperr.NotFound("User not found.")
	}
	u.PasswordHash = passwordHash
	u.UpdatedAt = updatedAt
	s.users[id] = u
	return nil
}

func (s *Store) MarkEmailVerified(_ context.Context, id string, verifiedAt time.Time) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	if !ok {
		return domain.User{}, apperr.NotFound("User not found.")
	}
	if u.EmailVerifiedAt == nil {
		t := verifiedAt
		u.EmailVerifiedAt = &t
	}
	u.UpdatedAt = verifiedAt
	s.users[id] = u
	return u, nil
}

// --- Repository views ---

// PostRepo returns a domain.PostRepository view over this store.
func (s *Store) PostRepo() domain.PostRepository { return &postRepo{s: s} }

// OAuthRepo returns a domain.OAuthRepository view over this store.
func (s *Store) OAuthRepo() domain.OAuthRepository { return &oauthRepo{s: s} }

// TokenRepo returns a domain.RefreshTokenRepository view over this store.
func (s *Store) TokenRepo() domain.RefreshTokenRepository { return &tokenRepo{s: s} }

// AuditRepo returns a domain.AuditLogRepository view over this store.
func (s *Store) AuditRepo() domain.AuditLogRepository { return &auditRepo{s: s} }

// JobRepo returns a domain.JobRepository view over this store.
func (s *Store) JobRepo() domain.JobRepository { return &jobRepo{s: s} }

// AuthTokenRepo returns a domain.AuthTokenRepository view over this store.
func (s *Store) AuthTokenRepo() domain.AuthTokenRepository { return &authTokenRepo{s: s} }

// IdentityRepo returns a domain.UserIdentityRepository view over this store.
func (s *Store) IdentityRepo() domain.UserIdentityRepository { return &identityRepo{s: s} }

// ListJobs returns all stored jobs sorted newest first (used by mock outbox and tests).
func (s *Store) ListJobs() []domain.Job {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Job, 0, len(s.jobs))
	for _, j := range s.jobs {
		out = append(out, j)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

type postRepo struct{ s *Store }

func (r *postRepo) Create(_ context.Context, p domain.Post) (domain.Post, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.posts[p.ID] = p
	return p, nil
}

func (r *postRepo) FindByID(_ context.Context, id string) (domain.Post, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	p, ok := r.s.posts[id]
	if !ok {
		return domain.Post{}, apperr.NotFound("Post not found.")
	}
	return p, nil
}

func (r *postRepo) List(_ context.Context, filter domain.PostFilter) ([]domain.Post, int, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()

	searchLower := strings.ToLower(filter.Search)
	matched := make([]domain.Post, 0, len(r.s.posts))
	for _, p := range r.s.posts {
		if filter.AuthorID != "" && p.AuthorID != filter.AuthorID {
			continue
		}
		if filter.Published != nil && p.Published != *filter.Published {
			continue
		}
		if searchLower != "" {
			if !strings.Contains(strings.ToLower(p.Title), searchLower) &&
				!strings.Contains(strings.ToLower(p.Content), searchLower) {
				continue
			}
		}
		matched = append(matched, p)
	}

	sort.Slice(matched, func(i, j int) bool {
		return matched[i].CreatedAt.After(matched[j].CreatedAt)
	})

	total := len(matched)
	if filter.Offset >= total {
		return []domain.Post{}, total, nil
	}
	end := filter.Offset + filter.Limit
	if end > total {
		end = total
	}
	return matched[filter.Offset:end], total, nil
}

func (r *postRepo) Update(_ context.Context, p domain.Post) (domain.Post, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.posts[p.ID]; !ok {
		return domain.Post{}, apperr.NotFound("Post not found.")
	}
	r.s.posts[p.ID] = p
	return p, nil
}

func (r *postRepo) Delete(_ context.Context, id string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.posts[id]; !ok {
		return apperr.NotFound("Post not found.")
	}
	delete(r.s.posts, id)
	return nil
}

type oauthRepo struct{ s *Store }

func (r *oauthRepo) FindClientByClientID(_ context.Context, clientID string) (domain.OAuthClient, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	c, ok := r.s.clients[clientID]
	if !ok {
		return domain.OAuthClient{}, apperr.NotFound("OAuth client not found.")
	}
	return c, nil
}

func (r *oauthRepo) UpsertClient(_ context.Context, c domain.OAuthClient) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.clients[c.ClientID] = c
	return nil
}

func (r *oauthRepo) SaveAuthCode(_ context.Context, code domain.AuthCode) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.codes[code.CodeHash] = code
	return nil
}

func (r *oauthRepo) ConsumeAuthCode(_ context.Context, codeHash string) (domain.AuthCode, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	code, ok := r.s.codes[codeHash]
	if !ok || code.UsedAt != nil {
		return domain.AuthCode{}, apperr.NotFound("Authorization code not found or already used.")
	}
	now := time.Now().UTC()
	code.UsedAt = &now
	r.s.codes[codeHash] = code
	return code, nil
}

func (r *oauthRepo) DeleteExpiredAuthCodes(_ context.Context, now time.Time) (int64, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var deleted int64
	for hash, c := range r.s.codes {
		if c.ExpiresAt.Before(now) || c.UsedAt != nil {
			delete(r.s.codes, hash)
			deleted++
		}
	}
	return deleted, nil
}

type tokenRepo struct{ s *Store }

func (r *tokenRepo) Save(_ context.Context, t domain.RefreshToken) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if t.FamilyID == "" {
		t.FamilyID = t.ID
	}
	if t.LastUsedAt.IsZero() {
		t.LastUsedAt = t.CreatedAt
	}
	r.s.tokens[t.TokenHash] = t
	return nil
}

func (r *tokenRepo) FindByHash(_ context.Context, tokenHash string) (domain.RefreshToken, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	t, ok := r.s.tokens[tokenHash]
	if !ok {
		return domain.RefreshToken{}, apperr.NotFound("Refresh token not found.")
	}
	return t, nil
}

func (r *tokenRepo) RevokeByHash(_ context.Context, tokenHash string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	t, ok := r.s.tokens[tokenHash]
	if !ok || t.RevokedAt != nil {
		return apperr.NotFound("Refresh token not found.")
	}
	now := time.Now().UTC()
	t.RevokedAt = &now
	r.s.tokens[tokenHash] = t
	return nil
}

func (r *tokenRepo) RevokeAllForUser(_ context.Context, userID string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	now := time.Now().UTC()
	for hash, t := range r.s.tokens {
		if t.UserID == userID && t.RevokedAt == nil {
			t.RevokedAt = &now
			r.s.tokens[hash] = t
		}
	}
	return nil
}

func (r *tokenRepo) ListActiveSessionsForUser(_ context.Context, userID string, now time.Time) ([]domain.RefreshToken, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	byFamily := make(map[string]domain.RefreshToken)
	for _, t := range r.s.tokens {
		if t.UserID != userID || t.RevokedAt != nil || !t.ExpiresAt.After(now) {
			continue
		}
		fid := t.FamilyID
		if fid == "" {
			fid = t.ID
		}
		if existing, ok := byFamily[fid]; !ok || t.LastUsedAt.After(existing.LastUsedAt) {
			t.FamilyID = fid
			byFamily[fid] = t
		}
	}
	out := make([]domain.RefreshToken, 0, len(byFamily))
	for _, t := range byFamily {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].LastUsedAt.After(out[j].LastUsedAt)
	})
	return out, nil
}

func (r *tokenRepo) RevokeFamilyForUser(_ context.Context, userID, familyID string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	now := time.Now().UTC()
	revoked := false
	for hash, t := range r.s.tokens {
		fid := t.FamilyID
		if fid == "" {
			fid = t.ID
		}
		if t.UserID == userID && fid == familyID && t.RevokedAt == nil {
			t.RevokedAt = &now
			r.s.tokens[hash] = t
			revoked = true
		}
	}
	if !revoked {
		return apperr.NotFound("Session not found.")
	}
	return nil
}

func (r *tokenRepo) RevokeOtherFamiliesForUser(_ context.Context, userID, keepFamilyID string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	now := time.Now().UTC()
	for hash, t := range r.s.tokens {
		fid := t.FamilyID
		if fid == "" {
			fid = t.ID
		}
		if t.UserID == userID && fid != keepFamilyID && t.RevokedAt == nil {
			t.RevokedAt = &now
			r.s.tokens[hash] = t
		}
	}
	return nil
}

func (r *tokenRepo) DeleteExpired(_ context.Context, now time.Time) (int64, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var deleted int64
	for hash, t := range r.s.tokens {
		if t.ExpiresAt.Before(now) || (t.RevokedAt != nil && t.RevokedAt.Before(now)) {
			delete(r.s.tokens, hash)
			deleted++
		}
	}
	return deleted, nil
}

type auditRepo struct{ s *Store }

func (r *auditRepo) Record(_ context.Context, entry domain.AuditLog) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.auditLogs = append(r.s.auditLogs, entry)
	return nil
}

func (r *auditRepo) List(_ context.Context, filter domain.AuditLogFilter) ([]domain.AuditLog, int, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()

	action := strings.TrimSpace(filter.Action)
	actorID := strings.TrimSpace(filter.ActorID)

	matched := make([]domain.AuditLog, 0, len(r.s.auditLogs))
	for _, e := range r.s.auditLogs {
		if action != "" && e.Action != action {
			continue
		}
		if actorID != "" && e.ActorID != actorID {
			continue
		}
		matched = append(matched, e)
	}

	sort.Slice(matched, func(i, j int) bool {
		return matched[i].CreatedAt.After(matched[j].CreatedAt)
	})

	total := len(matched)
	if filter.Offset >= total {
		return []domain.AuditLog{}, total, nil
	}
	end := filter.Offset + filter.Limit
	if end > total {
		end = total
	}
	return matched[filter.Offset:end], total, nil
}

type jobRepo struct{ s *Store }

// GetJob returns a copy of a stored job by ID (useful in tests).
func (s *Store) GetJob(id string) (domain.Job, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	j, ok := s.jobs[id]
	return j, ok
}

func (r *jobRepo) Enqueue(_ context.Context, job domain.Job) (domain.Job, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if job.Status == "" {
		job.Status = domain.JobStatusPending
	}
	if job.MaxAttempts <= 0 {
		job.MaxAttempts = 5
	}
	if len(job.Payload) == 0 {
		job.Payload = []byte("{}")
	}
	r.s.jobs[job.ID] = job
	return job, nil
}

func (r *jobRepo) ClaimNext(_ context.Context, now time.Time, leaseUntil time.Time, workerID string) (domain.Job, bool, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()

	var chosen *domain.Job
	for _, j := range r.s.jobs {
		if j.Status != domain.JobStatusPending || j.RunAt.After(now) {
			continue
		}
		if chosen == nil || j.RunAt.Before(chosen.RunAt) || (j.RunAt.Equal(chosen.RunAt) && j.CreatedAt.Before(chosen.CreatedAt)) {
			cp := j
			chosen = &cp
		}
	}
	if chosen == nil {
		return domain.Job{}, false, nil
	}

	chosen.Status = domain.JobStatusProcessing
	chosen.Attempts++
	t := now
	lu := leaseUntil
	chosen.LockedAt = &t
	chosen.LockedUntil = &lu
	chosen.WorkerID = workerID
	chosen.UpdatedAt = now
	r.s.jobs[chosen.ID] = *chosen
	return *chosen, true, nil
}

func (r *jobRepo) RenewLease(_ context.Context, id string, workerID string, leaseUntil time.Time, now time.Time) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	j, ok := r.s.jobs[id]
	if !ok || j.Status != domain.JobStatusProcessing || j.WorkerID != workerID {
		return nil
	}
	lu := leaseUntil
	j.LockedUntil = &lu
	j.UpdatedAt = now
	r.s.jobs[id] = j
	return nil
}

func (r *jobRepo) RequeueExpiredLeases(_ context.Context, now time.Time) (int64, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var count int64
	for id, j := range r.s.jobs {
		if j.Status != domain.JobStatusProcessing || j.LockedUntil == nil || j.LockedUntil.After(now) {
			continue
		}
		j.LockedAt = nil
		j.LockedUntil = nil
		j.WorkerID = ""
		j.UpdatedAt = now
		if j.Attempts >= j.MaxAttempts {
			j.Status = domain.JobStatusDead
			t := now
			j.CompletedAt = &t
			j.LastError = "worker lease expired after max attempts"
		} else {
			j.Status = domain.JobStatusPending
			j.RunAt = now
			j.LastError = "worker lease expired"
		}
		r.s.jobs[id] = j
		count++
	}
	return count, nil
}

func (r *jobRepo) ReleaseJob(_ context.Context, id string, workerID string, now time.Time) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	j, ok := r.s.jobs[id]
	if !ok || j.Status != domain.JobStatusProcessing || j.WorkerID != workerID {
		return nil
	}
	j.Status = domain.JobStatusPending
	if j.Attempts > 0 {
		j.Attempts--
	}
	j.LockedAt = nil
	j.LockedUntil = nil
	j.WorkerID = ""
	j.RunAt = now
	j.UpdatedAt = now
	r.s.jobs[id] = j
	return nil
}

func (r *jobRepo) MarkCompleted(_ context.Context, id string, completedAt time.Time) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	j, ok := r.s.jobs[id]
	if !ok {
		return apperr.NotFound("Job not found.")
	}
	j.Status = domain.JobStatusCompleted
	j.LockedAt = nil
	j.LockedUntil = nil
	j.WorkerID = ""
	t := completedAt
	j.CompletedAt = &t
	j.UpdatedAt = completedAt
	r.s.jobs[id] = j
	return nil
}

func (r *jobRepo) MarkFailed(_ context.Context, id string, lastErr string, retryAt *time.Time, now time.Time) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	j, ok := r.s.jobs[id]
	if !ok {
		return apperr.NotFound("Job not found.")
	}
	j.LastError = lastErr
	j.LockedAt = nil
	j.LockedUntil = nil
	j.WorkerID = ""
	j.UpdatedAt = now
	if retryAt != nil {
		j.Status = domain.JobStatusPending
		j.RunAt = *retryAt
	} else {
		j.Status = domain.JobStatusDead
		t := now
		j.CompletedAt = &t
	}
	r.s.jobs[id] = j
	return nil
}

func (r *jobRepo) CountPending(_ context.Context) (int, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	count := 0
	for _, j := range r.s.jobs {
		if j.Status == domain.JobStatusPending {
			count++
		}
	}
	return count, nil
}

type authTokenRepo struct{ s *Store }

func (r *authTokenRepo) Save(_ context.Context, token domain.AuthToken) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.authTokens[token.TokenHash] = token
	return nil
}

func (r *authTokenRepo) ConsumeByHash(_ context.Context, tokenHash string, purpose domain.AuthTokenPurpose, now time.Time) (domain.AuthToken, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	tok, ok := r.s.authTokens[tokenHash]
	if !ok || tok.Purpose != purpose || tok.UsedAt != nil || !tok.ExpiresAt.After(now) {
		return domain.AuthToken{}, apperr.BadRequest("Token is invalid or has expired.")
	}
	t := now
	tok.UsedAt = &t
	r.s.authTokens[tokenHash] = tok
	return tok, nil
}

func (r *authTokenRepo) InvalidateForUser(_ context.Context, userID string, purpose domain.AuthTokenPurpose, now time.Time) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	t := now
	for h, tok := range r.s.authTokens {
		if tok.UserID == userID && tok.Purpose == purpose && tok.UsedAt == nil {
			tok.UsedAt = &t
			r.s.authTokens[h] = tok
		}
	}
	return nil
}

func (r *authTokenRepo) DeleteExpired(_ context.Context, now time.Time) (int64, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var n int64
	for h, tok := range r.s.authTokens {
		if tok.ExpiresAt.Before(now) || (tok.UsedAt != nil && tok.UsedAt.Before(now)) {
			delete(r.s.authTokens, h)
			n++
		}
	}
	return n, nil
}

type identityRepo struct{ s *Store }

func (r *identityRepo) FindByProvider(_ context.Context, provider, providerUserID string) (domain.UserIdentity, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	key := strings.ToLower(provider) + ":" + providerUserID
	id, ok := r.s.identities[key]
	if !ok {
		return domain.UserIdentity{}, apperr.NotFound("Identity not found.")
	}
	return id, nil
}

func (r *identityRepo) Save(_ context.Context, identity domain.UserIdentity) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	identity.Provider = strings.ToLower(identity.Provider)
	identity.Email = strings.ToLower(identity.Email)
	key := identity.Provider + ":" + identity.ProviderUserID
	if _, exists := r.s.identities[key]; !exists {
		r.s.identities[key] = identity
	}
	return nil
}

func (r *identityRepo) ListByUser(_ context.Context, userID string) ([]domain.UserIdentity, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	out := make([]domain.UserIdentity, 0)
	for _, id := range r.s.identities {
		if id.UserID == userID {
			out = append(out, id)
		}
	}
	return out, nil
}
