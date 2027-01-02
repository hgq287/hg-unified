package user

import (
	"context"
	"strings"
	"time"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/validation"
	audituc "github.com/hgq287/hg-unified/backend/internal/usecase/audit"
	uploaduc "github.com/hgq287/hg-unified/backend/internal/usecase/upload"
)

// UpdateProfileInput holds fields a user can update on their own profile.
type UpdateProfileInput struct {
	Name  *string `json:"name"`
	Email *string `json:"email"`
}

// Service handles user profile, avatar, and admin user-management business rules.
type Service struct {
	users   domain.UserRepository
	audit   *audituc.Service
	uploads *uploaduc.Service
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

// WithUploads attaches an optional upload service for avatar validation and URL signing.
func (s *Service) WithUploads(uploads *uploaduc.Service) *Service {
	s.uploads = uploads
	return s
}

func (s *Service) enrichAvatar(ctx context.Context, u domain.User) domain.User {
	if s.uploads != nil && u.AvatarFileID != "" {
		u.AvatarURL = s.uploads.SignAvatarURL(ctx, u.AvatarFileID)
	}
	return u
}

// GetProfile returns the signed-in user's profile.
func (s *Service) GetProfile(ctx context.Context, userID string) (domain.User, error) {
	if strings.TrimSpace(userID) == "" {
		return domain.User{}, apperr.Unauthorized("You must be signed in.")
	}
	u, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return domain.User{}, err
	}
	return s.enrichAvatar(ctx, u), nil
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
	updated, err := s.users.Update(ctx, existing)
	if err != nil {
		return domain.User{}, err
	}
	return s.enrichAvatar(ctx, updated), nil
}

// SetAvatar links a ready uploaded avatar file owned by userID as their avatar.
func (s *Service) SetAvatar(ctx context.Context, userID, fileID string) (domain.User, error) {
	if strings.TrimSpace(userID) == "" {
		return domain.User{}, apperr.Unauthorized("You must be signed in.")
	}
	if strings.TrimSpace(fileID) == "" {
		return domain.User{}, apperr.Validation("Please check the highlighted fields.", map[string]string{
			"file_id": "File ID is required.",
		})
	}
	if s.uploads == nil {
		return domain.User{}, apperr.Unavailable("File uploads are not configured.", nil)
	}
	f, err := s.uploads.ValidateUserAvatarFile(ctx, userID, fileID)
	if err != nil {
		return domain.User{}, err
	}
	updated, err := s.users.UpdateAvatar(ctx, userID, f.ID, time.Now().UTC())
	if err != nil {
		return domain.User{}, err
	}
	s.audit.Record(ctx, userID, "user.avatar_updated", "user", userID, map[string]any{
		"file_id": f.ID,
	})
	return s.enrichAvatar(ctx, updated), nil
}

// RemoveAvatar clears the signed-in user's avatar.
func (s *Service) RemoveAvatar(ctx context.Context, userID string) (domain.User, error) {
	if strings.TrimSpace(userID) == "" {
		return domain.User{}, apperr.Unauthorized("You must be signed in.")
	}
	updated, err := s.users.UpdateAvatar(ctx, userID, "", time.Now().UTC())
	if err != nil {
		return domain.User{}, err
	}
	s.audit.Record(ctx, userID, "user.avatar_removed", "user", userID, nil)
	return updated, nil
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
	users, total, err := s.users.List(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	for i := range users {
		users[i] = s.enrichAvatar(ctx, users[i])
	}
	return users, total, nil
}

// UpdateRole changes a user's platform role and records an audit log entry.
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
	return s.enrichAvatar(ctx, updated), nil
}
