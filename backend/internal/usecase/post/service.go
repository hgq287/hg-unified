package post

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
)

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
}

// NewService creates a new post use case service.
func NewService(posts domain.PostRepository) *Service {
	return &Service{posts: posts}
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
	return s.posts.Create(ctx, p)
}

// GetByID fetches one post by its ID.
func (s *Service) GetByID(ctx context.Context, id string) (domain.Post, error) {
	if strings.TrimSpace(id) == "" {
		return domain.Post{}, apperr.BadRequest("Post ID is required.")
	}
	return s.posts.FindByID(ctx, id)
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

// Update changes a post after confirming the caller owns it.
func (s *Service) Update(ctx context.Context, authorID, postID string, in UpdateInput) (domain.Post, error) {
	if strings.TrimSpace(authorID) == "" {
		return domain.Post{}, apperr.Unauthorized("You must be signed in to update a post.")
	}
	if in.Title == nil && in.Content == nil && in.Published == nil {
		return domain.Post{}, apperr.BadRequest("Provide at least one field to update.")
	}

	existing, err := s.posts.FindByID(ctx, postID)
	if err != nil {
		return domain.Post{}, err
	}
	if existing.AuthorID != authorID {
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
	return s.posts.Update(ctx, existing)
}

// Delete removes a post after confirming the caller owns it.
func (s *Service) Delete(ctx context.Context, authorID, postID string) error {
	if strings.TrimSpace(authorID) == "" {
		return apperr.Unauthorized("You must be signed in to delete a post.")
	}
	existing, err := s.posts.FindByID(ctx, postID)
	if err != nil {
		return err
	}
	if existing.AuthorID != authorID {
		return apperr.Forbidden("You can only delete your own posts.")
	}
	return s.posts.Delete(ctx, postID)
}
