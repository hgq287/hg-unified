package user

import (
	"context"
	"strings"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/validation"
)

// UpdateProfileInput holds fields a user can update on their own profile.
type UpdateProfileInput struct {
	Name  *string `json:"name"`
	Email *string `json:"email"`
}

// Service handles user profile business rules.
type Service struct {
	users domain.UserRepository
}

// NewService creates a new user use case service.
func NewService(users domain.UserRepository) *Service {
	return &Service{users: users}
}

// GetProfile returns the signed-in user's profile.
func (s *Service) GetProfile(ctx context.Context, userID string) (domain.User, error) {
	if strings.TrimSpace(userID) == "" {
		return domain.User{}, apperr.Unauthorized("You must be signed in.")
	}
	return s.users.FindByID(ctx, userID)
}

// UpdateProfile updates the signed-in user's name and/or email.
func (s *Service) UpdateProfile(ctx context.Context, userID string, in UpdateProfileInput) (domain.User, error) {
	if strings.TrimSpace(userID) == "" {
		return domain.User{}, apperr.Unauthorized("You must be signed in.")
	}
	if in.Name == nil && in.Email == nil {
		return domain.User{}, apperr.BadRequest("Provide at least one field to update (name or email).")
	}

	existing, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return domain.User{}, err
	}

	details := map[string]string{}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if len(name) < 2 || len(name) > 100 {
			details["name"] = "Name must be between 2 and 100 characters."
		} else {
			existing.Name = name
		}
	}

	if in.Email != nil {
		email := validation.NormalizeEmail(*in.Email)
		if !validation.IsValidEmail(email) {
			details["email"] = "Enter a valid email address."
		} else {
			existing.Email = email
		}
	}

	if len(details) > 0 {
		return domain.User{}, apperr.Validation("Please check the highlighted fields.", details)
	}

	existing.UpdatedAt = time.Now().UTC()
	return s.users.Update(ctx, existing)
}
