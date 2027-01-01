package post

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/cache"
	audituc "github.com/hgq287/hg-unified/backend/internal/usecase/audit"
)

const postCacheTTL = 60 * time.Second

// CreateInput holds fields for creating a post.
type CreateInput struct {
	Title     string `json:"title"`
	Content   string `json:"content"`
	Published bool   `json:"published"`
}

// UpdateInput holds optional fields for updating a post.
type UpdateInput struct {
	Title     *string `json:"title"`
	Content   *string `json:"content"`
	Published *bool   `json:"published"`
}

// Service handles post business rules shared by both REST and gRPC transports.
type Service struct {
	posts domain.PostRepository
	audit *audituc.Service
	cache cache.Store
}

// NewService creates a new post use case service.
func NewService(posts domain.PostRepository) *Service {
	return &Service{posts: posts}
}

// WithAudit attaches an optional audit log service.
func (s *Service) WithAudit(audit *audituc.Service) *Service {
	s.audit = audit
	return s
}

// WithCache attaches an optional cache store for short-lived GetByID caching.
func (s *Service) WithCache(store cache.Store) *Service {
	s.cache = store
	return s
}

func postCacheKey(id string) string {
	return "post:" + id
}

// Create validates and saves a new post inside the active team scope.
func (s *Service) Create(ctx context.Context, scope domain.TeamScope, authorID string, in CreateInput) (domain.Post, error) {
	if strings.TrimSpace(authorID) == "" {
		return domain.Post{}, apperr.Unauthorized("You must be signed in to create a post.")
	}
	if scope.IsZero() {
		return domain.Post{}, apperr.BadRequest("Active team scope is required.")
	}

	title := strings.TrimSpace(in.Title)
	content := strings.TrimSpace(in.Content)
	details := map[string]string{}
	if len(title) < 3 || len(title) > 200 {
		details["title"] = "Title must be between 3 and 200 characters."
	}
	if len(content) < 1 || len(content) > 20000 {
		details["content"] = "Content must be between 1 and 20000 characters."
	}
	if len(details) > 0 {
		return domain.Post{}, apperr.Validation("Please check the highlighted fields.", details)
	}

	now := time.Now().UTC()
	p := domain.Post{
		ID:        uuid.NewString(),
		TeamID:    scope.TeamID(),
		Title:     title,
		Content:   content,
		Published: in.Published,
		AuthorID:  authorID,
		CreatedAt: now,
		UpdatedAt: now,
	}
	created, err := s.posts.Create(ctx, scope, p)
	if err != nil {
		return domain.Post{}, err
	}

	s.audit.Record(ctx, authorID, "post.created", "post", created.ID, map[string]any{
		"team_id":   created.TeamID,
		"title":     created.Title,
		"published": created.Published,
	})
	return created, nil
}

// GetByID fetches one published post by its ID. Drafts are hidden from anonymous callers.
func (s *Service) GetByID(ctx context.Context, id string) (domain.Post, error) {
	return s.GetByIDForActor(ctx, id, "", "", "", "")
}

// GetByIDForActor fetches one post by ID.
// Published posts are public across teams. Drafts are visible only to their author,
// a platform admin, or an owner/admin of the post's team when that team is active.
func (s *Service) GetByIDForActor(ctx context.Context, id, actorID, actorRole, activeTeamID, activeTeamRole string) (domain.Post, error) {
	if strings.TrimSpace(id) == "" {
		return domain.Post{}, apperr.BadRequest("Post ID is required.")
	}

	var found domain.Post
	fromCache := false
	if s.cache != nil {
		if raw, err := s.cache.Get(ctx, postCacheKey(id)); err == nil {
			if json.Unmarshal(raw, &found) == nil {
				fromCache = true
			}
		}
	}

	if !fromCache {
		var err error
		found, err = s.posts.FindByID(ctx, id)
		if err != nil {
			return domain.Post{}, err
		}
		if s.cache != nil && found.Published {
			if raw, err := json.Marshal(found); err == nil {
				_ = s.cache.Set(ctx, postCacheKey(id), raw, postCacheTTL)
			}
		}
	}

	if !found.Published {
		canReadDraft := strings.TrimSpace(actorID) != "" && (found.AuthorID == actorID ||
			actorRole == domain.RoleAdmin ||
			(activeTeamID == found.TeamID && (activeTeamRole == domain.TeamRoleOwner || activeTeamRole == domain.TeamRoleAdmin)))
		if !canReadDraft {
			return domain.Post{}, apperr.NotFound("Post not found.")
		}
	}
	return found, nil
}

// List returns published posts across teams, with an optional team filter.
func (s *Service) List(ctx context.Context, filter domain.PostFilter) ([]domain.Post, int, error) {
	filter = normalizeFilter(filter)
	if filter.Published != nil && !*filter.Published {
		return []domain.Post{}, 0, nil
	}
	published := true
	filter.Published = &published
	return s.posts.ListPublic(ctx, filter)
}

// ListMine returns posts inside the active team.
// Team owners, team admins, and platform admins see all posts in the active team.
// Regular team members see their own posts and drafts in the active team.
func (s *Service) ListMine(ctx context.Context, scope domain.TeamScope, actorID, actorRole, teamRole string, filter domain.PostFilter) ([]domain.Post, int, error) {
	if strings.TrimSpace(actorID) == "" {
		return nil, 0, apperr.Unauthorized("You must be signed in.")
	}
	if scope.IsZero() {
		return nil, 0, apperr.BadRequest("Active team scope is required.")
	}
	filter = normalizeFilter(filter)
	if actorRole != domain.RoleAdmin && teamRole != domain.TeamRoleOwner && teamRole != domain.TeamRoleAdmin {
		filter.AuthorID = actorID
	}
	return s.posts.ListByTeam(ctx, scope, filter)
}

// Update modifies a post inside the active team.
// Authors can edit their own posts, team owners/admins can edit any post in their team,
// and platform admins can edit any post in the team.
func (s *Service) Update(ctx context.Context, scope domain.TeamScope, id, actorID, actorRole, teamRole string, in UpdateInput) (domain.Post, error) {
	if strings.TrimSpace(actorID) == "" {
		return domain.Post{}, apperr.Unauthorized("You must be signed in.")
	}
	if scope.IsZero() {
		return domain.Post{}, apperr.BadRequest("Active team scope is required.")
	}
	existing, err := s.posts.FindByIDInTeam(ctx, scope, id)
	effectiveScope := scope
	if err != nil {
		if actorRole == domain.RoleAdmin {
			if found, findErr := s.posts.FindByID(ctx, id); findErr == nil {
				existing = found
				effectiveScope = domain.MustTeamScope(found.TeamID)
				err = nil
			}
		}
		if err != nil {
			return domain.Post{}, err
		}
	}
	if !canModifyPost(existing, actorID, actorRole, teamRole) {
		return domain.Post{}, apperr.Forbidden("You can only edit your own posts unless you are a team owner or admin.")
	}

	details := map[string]string{}
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if len(t) < 3 || len(t) > 200 {
			details["title"] = "Title must be between 3 and 200 characters."
		} else {
			existing.Title = t
		}
	}
	if in.Content != nil {
		c := strings.TrimSpace(*in.Content)
		if len(c) < 1 || len(c) > 20000 {
			details["content"] = "Content must be between 1 and 20000 characters."
		} else {
			existing.Content = c
		}
	}
	if in.Published != nil {
		existing.Published = *in.Published
	}
	if len(details) > 0 {
		return domain.Post{}, apperr.Validation("Please check the highlighted fields.", details)
	}

	existing.UpdatedAt = time.Now().UTC()
	updated, err := s.posts.Update(ctx, effectiveScope, existing)
	if err != nil {
		return domain.Post{}, err
	}
	if s.cache != nil {
		_ = s.cache.Delete(ctx, postCacheKey(updated.ID))
	}

	s.audit.Record(ctx, actorID, "post.updated", "post", updated.ID, map[string]any{
		"team_id":   updated.TeamID,
		"title":     updated.Title,
		"published": updated.Published,
	})
	return updated, nil
}

// Delete removes a post inside the active team.
func (s *Service) Delete(ctx context.Context, scope domain.TeamScope, id, actorID, actorRole, teamRole string) error {
	if strings.TrimSpace(actorID) == "" {
		return apperr.Unauthorized("You must be signed in.")
	}
	if scope.IsZero() {
		return apperr.BadRequest("Active team scope is required.")
	}
	existing, err := s.posts.FindByIDInTeam(ctx, scope, id)
	effectiveScope := scope
	if err != nil {
		if actorRole == domain.RoleAdmin {
			if found, findErr := s.posts.FindByID(ctx, id); findErr == nil {
				existing = found
				effectiveScope = domain.MustTeamScope(found.TeamID)
				err = nil
			}
		}
		if err != nil {
			return err
		}
	}
	if !canModifyPost(existing, actorID, actorRole, teamRole) {
		return apperr.Forbidden("You can only delete your own posts unless you are a team owner or admin.")
	}
	if err := s.posts.Delete(ctx, effectiveScope, id); err != nil {
		return err
	}
	if s.cache != nil {
		_ = s.cache.Delete(ctx, postCacheKey(id))
	}
	s.audit.Record(ctx, actorID, "post.deleted", "post", id, map[string]any{
		"team_id": existing.TeamID,
		"title":   existing.Title,
	})
	return nil
}

func canModifyPost(p domain.Post, actorID, actorRole, teamRole string) bool {
	return p.AuthorID == actorID ||
		actorRole == domain.RoleAdmin ||
		teamRole == domain.TeamRoleOwner ||
		teamRole == domain.TeamRoleAdmin
}

func normalizeFilter(f domain.PostFilter) domain.PostFilter {
	if f.Limit <= 0 {
		f.Limit = 20
	}
	if f.Limit > 100 {
		f.Limit = 100
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	f.Search = strings.TrimSpace(f.Search)
	f.TeamID = strings.TrimSpace(f.TeamID)
	return f
}
