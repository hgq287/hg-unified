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

// Create validates and saves a new post owned by authorID.
func (s *Service) Create(ctx context.Context, authorID string, in CreateInput) (domain.Post, error) {
	if strings.TrimSpace(authorID) == "" {
		return domain.Post{}, apperr.Unauthorized("You must be signed in to create a post.")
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
		Title:     title,
		Content:   content,
		Published: in.Published,
		AuthorID:  authorID,
		CreatedAt: now,
		UpdatedAt: now,
	}
	created, err := s.posts.Create(ctx, p)
	if err != nil {
		return domain.Post{}, err
	}

	s.audit.Record(ctx, authorID, "post.created", "post", created.ID, map[string]any{
		"title":     created.Title,
		"published": created.Published,
	})
	return created, nil
}

// GetByID fetches one post by its ID, using the optional cache when available.
func (s *Service) GetByID(ctx context.Context, id string) (domain.Post, error) {
	if strings.TrimSpace(id) == "" {
		return domain.Post{}, apperr.BadRequest("Post ID is required.")
	}

	if s.cache != nil {
		if raw, err := s.cache.Get(ctx, postCacheKey(id)); err == nil {
			var cached domain.Post
			if json.Unmarshal(raw, &cached) == nil {
				return cached, nil
			}
		}
	}

	found, err := s.posts.FindByID(ctx, id)
	if err != nil {
		return domain.Post{}, err
	}

	if s.cache != nil {
		if raw, err := json.Marshal(found); err == nil {
			_ = s.cache.Set(ctx, postCacheKey(id), raw, postCacheTTL)
		}
	}
	return found, nil
}

// List returns a paginated slice of posts and the total matching count.
func (s *Service) List(ctx context.Context, filter domain.PostFilter) ([]domain.Post, int, error) {
	if filter.Limit <= 0 {
		filter.Limit = 20
	}
	if filter.Limit > 100 {
		filter.Limit = 100
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	filter.Search = strings.TrimSpace(filter.Search)
	return s.posts.List(ctx, filter)
}

// Update changes a post if the caller owns it or has the admin role.
func (s *Service) Update(ctx context.Context, actorID, actorRole, postID string, in UpdateInput) (domain.Post, error) {
	if strings.TrimSpace(actorID) == "" {
		return domain.Post{}, apperr.Unauthorized("You must be signed in to update a post.")
	}
	if in.Title == nil && in.Content == nil && in.Published == nil {
		return domain.Post{}, apperr.BadRequest("Provide at least one field to update.")
	}

	existing, err := s.posts.FindByID(ctx, postID)
	if err != nil {
		return domain.Post{}, err
	}
	if existing.AuthorID != actorID && actorRole != domain.RoleAdmin {
		return domain.Post{}, apperr.Forbidden("You can only edit your own posts.")
	}

	details := map[string]string{}
	if in.Title != nil {
		title := strings.TrimSpace(*in.Title)
		if len(title) < 3 || len(title) > 200 {
			details["title"] = "Title must be between 3 and 200 characters."
		} else {
			existing.Title = title
		}
	}
	if in.Content != nil {
		content := strings.TrimSpace(*in.Content)
		if len(content) < 1 || len(content) > 20000 {
			details["content"] = "Content must be between 1 and 20000 characters."
		} else {
			existing.Content = content
		}
	}
	if in.Published != nil {
		existing.Published = *in.Published
	}
	if len(details) > 0 {
		return domain.Post{}, apperr.Validation("Please check the highlighted fields.", details)
	}

	existing.UpdatedAt = time.Now().UTC()
	updated, err := s.posts.Update(ctx, existing)
	if err != nil {
		return domain.Post{}, err
	}

	if s.cache != nil {
		_ = s.cache.Delete(ctx, postCacheKey(postID))
	}

	s.audit.Record(ctx, actorID, "post.updated", "post", updated.ID, map[string]any{
		"title":     updated.Title,
		"published": updated.Published,
	})
	return updated, nil
}

// Delete removes a post if the caller owns it or has the admin role.
func (s *Service) Delete(ctx context.Context, actorID, actorRole, postID string) error {
	if strings.TrimSpace(actorID) == "" {
		return apperr.Unauthorized("You must be signed in to delete a post.")
	}
	existing, err := s.posts.FindByID(ctx, postID)
	if err != nil {
		return err
	}
	if existing.AuthorID != actorID && actorRole != domain.RoleAdmin {
		return apperr.Forbidden("You can only delete your own posts.")
	}
	if err := s.posts.Delete(ctx, postID); err != nil {
		return err
	}

	if s.cache != nil {
		_ = s.cache.Delete(ctx, postCacheKey(postID))
	}

	s.audit.Record(ctx, actorID, "post.deleted", "post", postID, map[string]any{
		"title": existing.Title,
	})
	return nil
}
