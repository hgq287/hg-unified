package audit

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/reqmeta"
)

// Service records and queries audit log entries.
type Service struct {
	repo domain.AuditLogRepository
	log  *slog.Logger
}

// NewService creates a new audit log service.
func NewService(repo domain.AuditLogRepository, log *slog.Logger) *Service {
	return &Service{repo: repo, log: log}
}

// Record saves one audit event using request metadata (request ID and client IP) from ctx.
// Errors are logged and never fail the main user request.
func (s *Service) Record(ctx context.Context, actorID, action, targetType, targetID string, metadata map[string]any) {
	if s == nil || s.repo == nil {
		return
	}
	meta := reqmeta.FromContext(ctx)
	entry := domain.AuditLog{
		ID:         uuid.NewString(),
		ActorID:    actorID,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		RequestID:  meta.RequestID,
		IPAddress:  meta.IPAddress,
		Metadata:   metadata,
		CreatedAt:  time.Now().UTC(),
	}
	if err := s.repo.Record(ctx, entry); err != nil && s.log != nil {
		s.log.Warn("failed to record audit log", "action", action, "actor_id", actorID, "error", err)
	}
}

// List returns a paginated slice of audit log entries filtered by optional action and actor_id.
func (s *Service) List(ctx context.Context, filter domain.AuditLogFilter) ([]domain.AuditLog, int, error) {
	if filter.Limit <= 0 {
		filter.Limit = 20
	}
	if filter.Limit > 100 {
		filter.Limit = 100
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	filter.Action = strings.TrimSpace(filter.Action)
	filter.ActorID = strings.TrimSpace(filter.ActorID)
	return s.repo.List(ctx, filter)
}
