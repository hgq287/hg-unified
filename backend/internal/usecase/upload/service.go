package upload

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/hgq287/hg-unified/backend/internal/platform/storage"
	audituc "github.com/hgq287/hg-unified/backend/internal/usecase/audit"
)

const (
	PurposeAvatar = "avatar"

	presignPutTTL = 5 * time.Minute
	presignGetTTL = 15 * time.Minute
)

// PurposeRule defines allowed MIME types and max byte size for one upload purpose.
type PurposeRule struct {
	AllowedContentTypes []string
	MaxSizeBytes        int64
}

// DefaultPurposeRules holds built-in upload validation limits.
// Add new upload purposes here (and document them in AGENTS.md).
var DefaultPurposeRules = map[string]PurposeRule{
	PurposeAvatar: {
		AllowedContentTypes: []string{"image/png", "image/jpeg", "image/webp"},
		MaxSizeBytes:        2 * 1024 * 1024, // 2 MB
	},
}

// StartUploadInput holds client-requested metadata before uploading bytes to signed storage.
type StartUploadInput struct {
	Purpose     string `json:"purpose"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

// StartUploadOutput returns the pending file record and the signed PUT request.
type StartUploadOutput struct {
	File   domain.StoredFile        `json:"file"`
	Upload storage.PresignedRequest `json:"upload"`
}

// DownloadURLOutput returns file metadata plus a short-lived signed GET URL.
type DownloadURLOutput struct {
	File      domain.StoredFile `json:"file"`
	URL       string            `json:"url"`
	ExpiresAt time.Time         `json:"expires_at"`
}

// Service manages presigned file uploads, completion verification, downloads, and cleanup.
type Service struct {
	files   domain.FileRepository
	storage storage.Driver
	rules   map[string]PurposeRule
	audit   *audituc.Service
}

// NewService creates a new upload use case service.
func NewService(files domain.FileRepository, drv storage.Driver) *Service {
	rules := make(map[string]PurposeRule, len(DefaultPurposeRules))
	for k, v := range DefaultPurposeRules {
		rules[k] = v
	}
	return &Service{
		files:   files,
		storage: drv,
		rules:   rules,
	}
}

// WithAudit attaches an optional audit log service.
func (s *Service) WithAudit(audit *audituc.Service) *Service {
	s.audit = audit
	return s
}

// StartUpload validates purpose limits, creates a pending file row, and returns a 5-minute signed PUT URL.
func (s *Service) StartUpload(ctx context.Context, scope domain.TeamScope, ownerID string, in StartUploadInput) (StartUploadOutput, error) {
	if scope.IsZero() {
		return StartUploadOutput{}, apperr.BadRequest("Active team scope is required.")
	}
	if s.storage == nil {
		return StartUploadOutput{}, apperr.Unavailable("Object storage is not configured.", nil)
	}

	purpose := strings.ToLower(strings.TrimSpace(in.Purpose))
	ct := strings.ToLower(strings.TrimSpace(in.ContentType))
	rule, ok := s.rules[purpose]
	details := map[string]string{}
	if !ok {
		details["purpose"] = "Unsupported upload purpose."
	} else {
		if !slices.Contains(rule.AllowedContentTypes, ct) {
			details["content_type"] = fmt.Sprintf("Allowed content types: %s.", strings.Join(rule.AllowedContentTypes, ", "))
		}
		if in.SizeBytes <= 0 || in.SizeBytes > rule.MaxSizeBytes {
			details["size_bytes"] = fmt.Sprintf("File size must be between 1 and %d bytes.", rule.MaxSizeBytes)
		}
	}
	if len(details) > 0 {
		return StartUploadOutput{}, apperr.Validation("Please check the highlighted fields.", details)
	}

	now := time.Now().UTC()
	fileID := uuid.NewString()
	key := fmt.Sprintf("%s/%s/%s", scope.TeamID(), purpose, uuid.NewString())

	presigned, err := s.storage.PresignPut(ctx, key, ct, in.SizeBytes, presignPutTTL)
	if err != nil {
		return StartUploadOutput{}, apperr.Internal("Could not create upload URL.", err)
	}

	record, err := s.files.Create(ctx, scope, domain.StoredFile{
		ID:          fileID,
		TeamID:      scope.TeamID(),
		OwnerID:     ownerID,
		Purpose:     purpose,
		StorageKey:  key,
		ContentType: ct,
		SizeBytes:   in.SizeBytes,
		Status:      domain.FileStatusPending,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		return StartUploadOutput{}, err
	}

	return StartUploadOutput{
		File:   record,
		Upload: presigned,
	}, nil
}

// CompleteUpload verifies the uploaded object via storage Head and marks the file ready.
func (s *Service) CompleteUpload(ctx context.Context, scope domain.TeamScope, actorID, fileID string) (domain.StoredFile, error) {
	if scope.IsZero() {
		return domain.StoredFile{}, apperr.BadRequest("Active team scope is required.")
	}
	if s.storage == nil {
		return domain.StoredFile{}, apperr.Unavailable("Object storage is not configured.", nil)
	}

	f, err := s.files.FindByID(ctx, scope, fileID)
	if err != nil {
		return domain.StoredFile{}, err
	}
	if f.Status == domain.FileStatusReady {
		return f, nil
	}

	info, err := s.storage.Head(ctx, f.StorageKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return domain.StoredFile{}, apperr.BadRequest("Uploaded object was not found in storage.")
		}
		return domain.StoredFile{}, apperr.Internal("Could not verify uploaded object.", err)
	}

	rule, hasRule := s.rules[f.Purpose]
	if info.SizeBytes <= 0 || (hasRule && info.SizeBytes > rule.MaxSizeBytes) {
		_ = s.storage.Delete(ctx, f.StorageKey)
		return domain.StoredFile{}, apperr.BadRequest("Uploaded file size is invalid or exceeds the limit.")
	}
	if f.SizeBytes > 0 && info.SizeBytes != f.SizeBytes {
		_ = s.storage.Delete(ctx, f.StorageKey)
		return domain.StoredFile{}, apperr.BadRequest("Uploaded file size does not match declared size.")
	}

	actualCT := strings.ToLower(strings.TrimSpace(strings.Split(info.ContentType, ";")[0]))
	if actualCT != "" && hasRule && !slices.Contains(rule.AllowedContentTypes, actualCT) {
		_ = s.storage.Delete(ctx, f.StorageKey)
		return domain.StoredFile{}, apperr.BadRequest("Uploaded file content type is not allowed.")
	}
	if actualCT == "" {
		actualCT = f.ContentType
	}

	ready, err := s.files.MarkReady(ctx, scope, f.ID, info.SizeBytes, actualCT, time.Now().UTC())
	if err != nil {
		return domain.StoredFile{}, err
	}

	s.audit.Record(ctx, actorID, "file.upload_completed", "file", ready.ID, map[string]any{
		"team_id":      ready.TeamID,
		"purpose":      ready.Purpose,
		"content_type": ready.ContentType,
		"size_bytes":   ready.SizeBytes,
	})
	return ready, nil
}

// GetDownloadURL returns a short-lived signed GET URL for a ready file inside the active team.
func (s *Service) GetDownloadURL(ctx context.Context, scope domain.TeamScope, fileID string) (DownloadURLOutput, error) {
	if scope.IsZero() {
		return DownloadURLOutput{}, apperr.BadRequest("Active team scope is required.")
	}
	if s.storage == nil {
		return DownloadURLOutput{}, apperr.Unavailable("Object storage is not configured.", nil)
	}

	f, err := s.files.FindByID(ctx, scope, fileID)
	if err != nil {
		return DownloadURLOutput{}, err
	}
	if f.Status != domain.FileStatusReady {
		return DownloadURLOutput{}, apperr.BadRequest("File upload is not complete yet.")
	}
	u, exp, err := s.storage.PresignGet(ctx, f.StorageKey, presignGetTTL)
	if err != nil {
		return DownloadURLOutput{}, apperr.Internal("Could not create download URL.", err)
	}
	return DownloadURLOutput{
		File:      f,
		URL:       u,
		ExpiresAt: exp,
	}, nil
}

// ValidateUserAvatarFile checks that fileID is a ready avatar file owned by userID.
func (s *Service) ValidateUserAvatarFile(ctx context.Context, userID, fileID string) (domain.StoredFile, error) {
	f, err := s.files.FindByIDAnyTeam(ctx, strings.TrimSpace(fileID))
	if err != nil {
		return domain.StoredFile{}, apperr.BadRequest("Avatar file not found.")
	}
	if f.OwnerID != userID {
		return domain.StoredFile{}, apperr.Forbidden("You can only use your own uploaded avatar file.")
	}
	if f.Purpose != PurposeAvatar {
		return domain.StoredFile{}, apperr.BadRequest("Selected file is not an avatar upload.")
	}
	if f.Status != domain.FileStatusReady {
		return domain.StoredFile{}, apperr.BadRequest("Avatar upload is not complete yet.")
	}
	return f, nil
}

// SignAvatarURL returns a short-lived signed GET URL for a user's avatar_file_id, or empty string if absent.
func (s *Service) SignAvatarURL(ctx context.Context, avatarFileID string) string {
	if s == nil || s.storage == nil || s.files == nil || strings.TrimSpace(avatarFileID) == "" {
		return ""
	}
	f, err := s.files.FindByIDAnyTeam(ctx, avatarFileID)
	if err != nil || f.Status != domain.FileStatusReady {
		return ""
	}
	u, _, err := s.storage.PresignGet(ctx, f.StorageKey, presignGetTTL)
	if err != nil {
		return ""
	}
	return u
}

// CleanupStalePending removes pending uploads older than cutoff from storage and the database.
func (s *Service) CleanupStalePending(ctx context.Context, olderThan time.Time) (int, error) {
	stale, err := s.files.ListStalePending(ctx, olderThan, 100)
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, f := range stale {
		if s.storage != nil {
			_ = s.storage.Delete(ctx, f.StorageKey)
		}
		if err := s.files.DeleteByID(ctx, f.ID); err == nil {
			removed++
		}
	}
	return removed, nil
}
