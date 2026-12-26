package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AuditLogRepository stores audit log entries in Postgres.
type AuditLogRepository struct {
	pool *pgxpool.Pool
}

func NewAuditLogRepository(pool *pgxpool.Pool) *AuditLogRepository {
	return &AuditLogRepository{pool: pool}
}

func (r *AuditLogRepository) Record(ctx context.Context, entry domain.AuditLog) error {
	meta := entry.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		return apperr.Internal("Could not encode audit log metadata.", err)
	}

	const q = `
INSERT INTO audit_logs (id, actor_id, action, target_type, target_id, request_id, ip_address, metadata, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`
	_, err = r.pool.Exec(ctx, q,
		entry.ID, entry.ActorID, entry.Action, entry.TargetType, entry.TargetID,
		entry.RequestID, entry.IPAddress, metaJSON, entry.CreatedAt,
	)
	if err != nil {
		return apperr.Internal("Could not save audit log.", err)
	}
	return nil
}

func (r *AuditLogRepository) List(ctx context.Context, filter domain.AuditLogFilter) ([]domain.AuditLog, int, error) {
	var conds []string
	var args []any

	if action := strings.TrimSpace(filter.Action); action != "" {
		args = append(args, action)
		conds = append(conds, fmt.Sprintf("action = $%d", len(args)))
	}
	if actorID := strings.TrimSpace(filter.ActorID); actorID != "" {
		args = append(args, actorID)
		conds = append(conds, fmt.Sprintf("actor_id = $%d", len(args)))
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	countQ := "SELECT COUNT(*) FROM audit_logs " + where
	if err := r.pool.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, apperr.Internal("Could not count audit logs.", err)
	}

	args = append(args, filter.Limit, filter.Offset)
	listQ := fmt.Sprintf(`
SELECT id, actor_id, action, target_type, target_id, request_id, ip_address, metadata, created_at
FROM audit_logs %s
ORDER BY created_at DESC
LIMIT $%d OFFSET $%d`, where, len(args)-1, len(args))

	rows, err := r.pool.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, apperr.Internal("Could not list audit logs.", err)
	}
	defer rows.Close()

	entries := make([]domain.AuditLog, 0)
	for rows.Next() {
		var e domain.AuditLog
		var metaBytes []byte
		if err := rows.Scan(
			&e.ID, &e.ActorID, &e.Action, &e.TargetType, &e.TargetID,
			&e.RequestID, &e.IPAddress, &metaBytes, &e.CreatedAt,
		); err != nil {
			return nil, 0, apperr.Internal("Could not read audit log row.", err)
		}
		if len(metaBytes) > 0 {
			_ = json.Unmarshal(metaBytes, &e.Metadata)
		}
		entries = append(entries, e)
	}
	return entries, total, nil
}
