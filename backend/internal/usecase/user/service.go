package user

import (
	"context"
	"strings"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/validation"
	audituc "github.com/hgq287/hg-unified/backend/internal/usecase/audit"
)

// UpdateProfileInput holds fields a user can update on their own profile.
type UpdateProfileInput struct {
	Name  *string `json:"name"`
	Email *string `json:"email"`
}

// Service handles user profile and admin user-management business rules.
type Service struct {
	users domain.UserRepository
	audit *audituc.Service
}

// NewService creates a new user use case service.
func NewService(users domain.UserRepository) *Service {
	return &Service{users: users}
}

// WithAudit attaches an optional audit log service.
func (s *Service) WithAudit(audit *audituc.Service) *Service {
	s.audit = audit
	return s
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

// ListUsers returns a paginated list of all users (for admin endpoints).
func (s *Service) ListUsers(ctx context.Context, filter domain.UserFilter) ([]domain.User, int, error) {
	if filter.Limit <= 0 {
		filter.Limit = 20
	}
	if filter.Limit > 100 {
		filter.Limit = 100
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	return s.users.List(ctx, filter)
}

// UpdateRole changes a user's role and records an audit log entry.
func (s *Service) UpdateRole(ctx context.Context, actorID, targetUserID, newRole string) (domain.User, error) {
	if strings.TrimSpace(actorID) == "" {
		return domain.User{}, apperr.Unauthorized("You must be signed in.")
	}
	role := strings.ToLower(strings.TrimSpace(newRole))
	if !domain.IsValidRole(role) {
		return domain.User{}, apperr.Validation("Please check the highlighted fields.", map[string]string{
			"role": "Role must be either admin or member.",
		})
	}
	if actorID == targetUserID && role != domain.RoleAdmin {
		return domain.User{}, apperr.BadRequest("You cannot remove your own admin role.")
	}

	existing, err := s.users.FindByID(ctx, targetUserID)
	if err != nil {
		return domain.User{}, err
	}

	updated, err := s.users.UpdateRole(ctx, targetUserID, role, time.Now().UTC())
	if err != nil {
		return domain.User{}, err
	}

	s.audit.Record(ctx, actorID, "user.role_updated", "user", updated.ID, map[string]any{
		"previous_role": existing.Role,
		"new_role":      updated.Role,
	})
	return updated, nil
}
