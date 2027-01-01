#!/usr/bin/env python3
"""Generate a full-stack CRUD feature following the posts pattern."""

import argparse
import json
import pathlib
import re
import sys


def to_pascal(slug: str) -> str:
    return "".join(part.capitalize() for part in slug.split("-") if part)


def to_camel(slug: str) -> str:
    pascal = to_pascal(slug)
    return pascal[:1].lower() + pascal[1:] if pascal else ""


def to_plural(slug: str) -> str:
    if slug.endswith(("s", "x", "z", "ch", "sh")):
        return slug + "es"
    if len(slug) > 1 and slug.endswith("y") and slug[-2] not in "aeiou":
        return slug[:-1] + "ies"
    return slug + "s"


def read_go_module(root: pathlib.Path) -> str:
    go_mod = (root / "backend" / "go.mod").read_text(encoding="utf-8")
    for line in go_mod.splitlines():
        if line.startswith("module "):
            return line.split()[1].strip()
    raise RuntimeError("Could not find module path in backend/go.mod")


def next_migration_number(migrations_dir: pathlib.Path) -> str:
    highest = 0
    for p in migrations_dir.glob("*.up.sql"):
        m = re.match(r"^(\d+)_", p.name)
        if m:
            highest = max(highest, int(m.group(1)))
    return f"{highest + 1:04d}"


def insert_before_marker(path: pathlib.Path, marker: str, snippet: str, dry_run: bool, updated: list[str], root: pathlib.Path) -> None:
    text = path.read_text(encoding="utf-8")
    if marker not in text:
        raise RuntimeError(f"Marker '{marker}' not found in {path.relative_to(root)}")
    if snippet.strip() in text:
        return
    new_text = text.replace(marker, snippet + marker, 1)
    updated.append(str(path.relative_to(root)))
    if not dry_run:
        path.write_text(new_text, encoding="utf-8")


def main() -> int:
    parser = argparse.ArgumentParser(description="Generate a full-stack CRUD feature.")
    parser.add_argument("--name", required=True, help="Lowercase singular feature slug, for example invoice or support-ticket")
    parser.add_argument("--dry-run", action="store_true", help="Preview files without writing changes")
    args = parser.parse_args()

    slug = args.name.strip().lower()
    if not re.match(r"^[a-z][a-z0-9-]*$", slug):
        print(f"Error: --name must match ^[a-z][a-z0-9-]*$ (got '{slug}').", file=sys.stderr)
        return 1
    if slug in {"auth", "user", "users", "post", "posts", "audit", "admin", "oauth", "health", "metrics"}:
        print(f"Error: '{slug}' is a reserved built-in feature name.", file=sys.stderr)
        return 1

    root = pathlib.Path(__file__).resolve().parent.parent
    module = read_go_module(root)

    plural_slug = to_plural(slug)
    snake = slug.replace("-", "_")
    snake_plural = plural_slug.replace("-", "_")
    pkg = slug.replace("-", "")
    pascal = to_pascal(slug)
    pascal_plural = to_pascal(plural_slug)
    camel = to_camel(slug)
    camel_plural = to_camel(plural_slug)
    mig_num = next_migration_number(root / "backend" / "migrations")

    new_files: dict[pathlib.Path, str] = {
        root / "backend" / "internal" / "domain" / f"{snake}.go": f"""package domain

import (
	"context"
	"time"
)

// {pascal} represents a {slug} record created by a user.
type {pascal} struct {{
	ID          string    `json:"id"`
	TeamID      string    `json:"team_id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	AuthorID    string    `json:"author_id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}}

// {pascal}Filter holds query options for listing {plural_slug}.
type {pascal}Filter struct {{
	Limit    int
	Offset   int
	Search   string
	AuthorID string
}}

// {pascal}Repository manages team-scoped {slug} storage.
type {pascal}Repository interface {{
	Create(ctx context.Context, scope TeamScope, item {pascal}) ({pascal}, error)
	FindByID(ctx context.Context, scope TeamScope, id string) ({pascal}, error)
	List(ctx context.Context, scope TeamScope, filter {pascal}Filter) ([]{pascal}, int, error)
	Update(ctx context.Context, scope TeamScope, item {pascal}) ({pascal}, error)
	Delete(ctx context.Context, scope TeamScope, id string) error
}}
""",
        root / "backend" / "internal" / "usecase" / pkg / "service.go": f"""package {pkg}

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"{module}/internal/domain"
	"{module}/internal/platform/apperr"
	audituc "{module}/internal/usecase/audit"
)

// CreateInput holds fields for creating a {slug}.
type CreateInput struct {{
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
}}

// UpdateInput holds optional fields for updating a {slug}.
type UpdateInput struct {{
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
}}

// Service handles {slug} business rules.
type Service struct {{
	repo  domain.{pascal}Repository
	audit *audituc.Service
}}

// NewService creates a new {slug} use case service.
func NewService(repo domain.{pascal}Repository) *Service {{
	return &Service{{repo: repo}}
}}

// WithAudit attaches an optional audit log service.
func (s *Service) WithAudit(audit *audituc.Service) *Service {{
	s.audit = audit
	return s
}}

// Create validates and saves a new {slug} inside the active team scope.
func (s *Service) Create(ctx context.Context, scope domain.TeamScope, authorID string, in CreateInput) (domain.{pascal}, error) {{
	if strings.TrimSpace(authorID) == "" {{
		return domain.{pascal}{{}}, apperr.Unauthorized("You must be signed in to create a {slug}.")
	}}
	if scope.IsZero() {{
		return domain.{pascal}{{}}, apperr.BadRequest("Active team scope is required.")
	}}

	title := strings.TrimSpace(in.Title)
	desc := strings.TrimSpace(in.Description)
	status := strings.TrimSpace(in.Status)
	if status == "" {{
		status = "draft"
	}}

	details := map[string]string{{}}
	if len(title) < 2 || len(title) > 200 {{
		details["title"] = "Title must be between 2 and 200 characters."
	}}
	if len(desc) > 5000 {{
		details["description"] = "Description must be 5000 characters or fewer."
	}}
	if len(details) > 0 {{
		return domain.{pascal}{{}}, apperr.Validation("Please check the highlighted fields.", details)
	}}

	now := time.Now().UTC()
	item := domain.{pascal}{{
		ID:          uuid.NewString(),
		TeamID:      scope.TeamID(),
		Title:       title,
		Description: desc,
		Status:      status,
		AuthorID:    authorID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}}
	created, err := s.repo.Create(ctx, scope, item)
	if err != nil {{
		return domain.{pascal}{{}}, err
	}}

	s.audit.Record(ctx, authorID, "{snake}.created", "{snake}", created.ID, map[string]any{{
		"title":  created.Title,
		"status": created.Status,
	}})
	return created, nil
}}

// GetByID fetches one {slug} inside the active team.
func (s *Service) GetByID(ctx context.Context, scope domain.TeamScope, actorID, actorRole, teamRole, id string) (domain.{pascal}, error) {{
	if strings.TrimSpace(actorID) == "" {{
		return domain.{pascal}{{}}, apperr.Unauthorized("You must be signed in.")
	}}
	if scope.IsZero() {{
		return domain.{pascal}{{}}, apperr.BadRequest("Active team scope is required.")
	}}
	if strings.TrimSpace(id) == "" {{
		return domain.{pascal}{{}}, apperr.BadRequest("{pascal} ID is required.")
	}}
	found, err := s.repo.FindByID(ctx, scope, id)
	if err != nil {{
		return domain.{pascal}{{}}, err
	}}
	if found.AuthorID != actorID && actorRole != domain.RoleAdmin && teamRole != domain.TeamRoleOwner && teamRole != domain.TeamRoleAdmin {{
		return domain.{pascal}{{}}, apperr.Forbidden("You can only view your own {plural_slug}.")
	}}
	return found, nil
}}

// List returns a paginated slice of {plural_slug} inside the active team.
func (s *Service) List(ctx context.Context, scope domain.TeamScope, actorID, actorRole, teamRole string, filter domain.{pascal}Filter) ([]domain.{pascal}, int, error) {{
	if strings.TrimSpace(actorID) == "" {{
		return nil, 0, apperr.Unauthorized("You must be signed in.")
	}}
	if scope.IsZero() {{
		return nil, 0, apperr.BadRequest("Active team scope is required.")
	}}
	if filter.Limit <= 0 {{
		filter.Limit = 20
	}}
	if filter.Limit > 100 {{
		filter.Limit = 100
	}}
	if filter.Offset < 0 {{
		filter.Offset = 0
	}}
	filter.Search = strings.TrimSpace(filter.Search)
	if actorRole != domain.RoleAdmin && teamRole != domain.TeamRoleOwner && teamRole != domain.TeamRoleAdmin {{
		filter.AuthorID = actorID
	}}
	return s.repo.List(ctx, scope, filter)
}}

// Update changes a {slug} inside the active team.
func (s *Service) Update(ctx context.Context, scope domain.TeamScope, actorID, actorRole, teamRole, id string, in UpdateInput) (domain.{pascal}, error) {{
	if strings.TrimSpace(actorID) == "" {{
		return domain.{pascal}{{}}, apperr.Unauthorized("You must be signed in.")
	}}
	if scope.IsZero() {{
		return domain.{pascal}{{}}, apperr.BadRequest("Active team scope is required.")
	}}
	if in.Title == nil && in.Description == nil && in.Status == nil {{
		return domain.{pascal}{{}}, apperr.BadRequest("Provide at least one field to update.")
	}}

	existing, err := s.repo.FindByID(ctx, scope, id)
	if err != nil {{
		return domain.{pascal}{{}}, err
	}}
	if existing.AuthorID != actorID && actorRole != domain.RoleAdmin && teamRole != domain.TeamRoleOwner && teamRole != domain.TeamRoleAdmin {{
		return domain.{pascal}{{}}, apperr.Forbidden("You can only edit your own {plural_slug}.")
	}}

	details := map[string]string{{}}
	if in.Title != nil {{
		title := strings.TrimSpace(*in.Title)
		if len(title) < 2 || len(title) > 200 {{
			details["title"] = "Title must be between 2 and 200 characters."
		}} else {{
			existing.Title = title
		}}
	}}
	if in.Description != nil {{
		desc := strings.TrimSpace(*in.Description)
		if len(desc) > 5000 {{
			details["description"] = "Description must be 5000 characters or fewer."
		}} else {{
			existing.Description = desc
		}}
	}}
	if in.Status != nil {{
		status := strings.TrimSpace(*in.Status)
		if status == "" {{
			details["status"] = "Status cannot be empty."
		}} else {{
			existing.Status = status
		}}
	}}
	if len(details) > 0 {{
		return domain.{pascal}{{}}, apperr.Validation("Please check the highlighted fields.", details)
	}}

	existing.UpdatedAt = time.Now().UTC()
	updated, err := s.repo.Update(ctx, scope, existing)
	if err != nil {{
		return domain.{pascal}{{}}, err
	}}

	s.audit.Record(ctx, actorID, "{snake}.updated", "{snake}", updated.ID, map[string]any{{
		"title":  updated.Title,
		"status": updated.Status,
	}})
	return updated, nil
}}

// Delete removes a {slug} inside the active team.
func (s *Service) Delete(ctx context.Context, scope domain.TeamScope, actorID, actorRole, teamRole, id string) error {{
	if strings.TrimSpace(actorID) == "" {{
		return apperr.Unauthorized("You must be signed in.")
	}}
	if scope.IsZero() {{
		return apperr.BadRequest("Active team scope is required.")
	}}
	existing, err := s.repo.FindByID(ctx, scope, id)
	if err != nil {{
		return err
	}}
	if existing.AuthorID != actorID && actorRole != domain.RoleAdmin && teamRole != domain.TeamRoleOwner && teamRole != domain.TeamRoleAdmin {{
		return apperr.Forbidden("You can only delete your own {plural_slug}.")
	}}
	if err := s.repo.Delete(ctx, scope, id); err != nil {{
		return err
	}}
	s.audit.Record(ctx, actorID, "{snake}.deleted", "{snake}", id, map[string]any{{
		"title": existing.Title,
	}})
	return nil
}}
""",
        root / "backend" / "internal" / "usecase" / pkg / "service_test.go": f"""package {pkg}_test

import (
	"context"
	"testing"

	"{module}/internal/domain"
	"{module}/internal/platform/apperr"
	"{module}/internal/repository/memory"
	{pkg}uc "{module}/internal/usecase/{pkg}"
)

func Test{pascal}CRUDAndTeamIsolation(t *testing.T) {{
	repo := memory.New{pascal}Repository()
	svc := {pkg}uc.NewService(repo)
	ctx := context.Background()
	teamA := domain.MustTeamScope("team-a")
	teamB := domain.MustTeamScope("team-b")

	created, err := svc.Create(ctx, teamA, memory.DemoUserID, {pkg}uc.CreateInput{{
		Title:       "First {pascal}",
		Description: "Generated CRUD feature test.",
		Status:      "open",
	}})
	if err != nil {{
		t.Fatalf("create {slug}: %v", err)
	}}

	got, err := svc.GetByID(ctx, teamA, memory.DemoUserID, domain.RoleMember, domain.TeamRoleMember, created.ID)
	if err != nil || got.Title != "First {pascal}" {{
		t.Fatalf("get {slug}: %v", err)
	}}

	// Another member in the same team cannot edit.
	badTitle := "Other"
	if _, err := svc.Update(ctx, teamA, memory.SecondUserID, domain.RoleMember, domain.TeamRoleMember, created.ID, {pkg}uc.UpdateInput{{Title: &badTitle}}); err == nil {{
		t.Fatal("expected forbidden on update by another member")
	}} else if appErr, ok := apperr.As(err); !ok || appErr.Kind != apperr.KindForbidden {{
		t.Fatalf("expected forbidden, got %v", err)
	}}

	// Cross-team isolation: Team B owner cannot list, read, update, or delete Team A's record.
	if itemsB, totalB, err := svc.List(ctx, teamB, memory.SecondUserID, domain.RoleMember, domain.TeamRoleOwner, domain.{pascal}Filter{{Limit: 10}}); err != nil || totalB != 0 || len(itemsB) != 0 {{
		t.Fatalf("expected team B list to be empty, got len=%d total=%d err=%v", len(itemsB), totalB, err)
	}}
	if _, err := svc.GetByID(ctx, teamB, memory.SecondUserID, domain.RoleMember, domain.TeamRoleOwner, created.ID); err == nil {{
		t.Fatal("expected cross-team GetByID to fail")
	}}
	if _, err := svc.Update(ctx, teamB, memory.SecondUserID, domain.RoleMember, domain.TeamRoleOwner, created.ID, {pkg}uc.UpdateInput{{Title: &badTitle}}); err == nil {{
		t.Fatal("expected cross-team Update to fail")
	}}
	if err := svc.Delete(ctx, teamB, memory.SecondUserID, domain.RoleMember, domain.TeamRoleOwner, created.ID); err == nil {{
		t.Fatal("expected cross-team Delete to fail")
	}}

	// Author can update.
	newTitle := "Updated {pascal}"
	updated, err := svc.Update(ctx, teamA, memory.DemoUserID, domain.RoleMember, domain.TeamRoleMember, created.ID, {pkg}uc.UpdateInput{{Title: &newTitle}})
	if err != nil || updated.Title != newTitle {{
		t.Fatalf("author update failed: %v", err)
	}}

	items, total, err := svc.List(ctx, teamA, memory.DemoUserID, domain.RoleMember, domain.TeamRoleMember, domain.{pascal}Filter{{Limit: 10}})
	if err != nil || total != 1 || len(items) != 1 {{
		t.Fatalf("list failed: len=%d total=%d err=%v", len(items), total, err)
	}}

	// Team owner can delete.
	if err := svc.Delete(ctx, teamA, memory.AdminUserID, domain.RoleMember, domain.TeamRoleOwner, created.ID); err != nil {{
		t.Fatalf("team owner delete failed: %v", err)
	}}
}}
""",
        root / "backend" / "internal" / "repository" / "postgres" / f"{snake}_repo.go": f"""package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"{module}/internal/domain"
	"{module}/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// {pascal}Repository stores {plural_slug} in Postgres.
type {pascal}Repository struct {{
	pool *pgxpool.Pool
}}

func New{pascal}Repository(pool *pgxpool.Pool) *{pascal}Repository {{
	return &{pascal}Repository{{pool: pool}}
}}

func (r *{pascal}Repository) Create(ctx context.Context, scope domain.TeamScope, item domain.{pascal}) (domain.{pascal}, error) {{
	if scope.IsZero() {{
		return domain.{pascal}{{}}, apperr.BadRequest("Team scope is required.")
	}}
	item.TeamID = scope.TeamID()
	const q = `
INSERT INTO {snake_plural} (id, team_id, title, description, status, author_id, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, team_id, title, description, status, author_id, created_at, updated_at`
	var out domain.{pascal}
	err := r.pool.QueryRow(ctx, q, item.ID, item.TeamID, item.Title, item.Description, item.Status, item.AuthorID, item.CreatedAt, item.UpdatedAt).
		Scan(&out.ID, &out.TeamID, &out.Title, &out.Description, &out.Status, &out.AuthorID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {{
		return domain.{pascal}{{}}, apperr.Internal("Could not create {slug}.", err)
	}}
	return out, nil
}}

func (r *{pascal}Repository) FindByID(ctx context.Context, scope domain.TeamScope, id string) (domain.{pascal}, error) {{
	if scope.IsZero() {{
		return domain.{pascal}{{}}, apperr.BadRequest("Team scope is required.")
	}}
	const q = `
SELECT id, team_id, title, description, status, author_id, created_at, updated_at
FROM {snake_plural} WHERE id = $1 AND team_id = $2`
	var out domain.{pascal}
	err := r.pool.QueryRow(ctx, q, id, scope.TeamID()).
		Scan(&out.ID, &out.TeamID, &out.Title, &out.Description, &out.Status, &out.AuthorID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {{
		if errors.Is(err, pgx.ErrNoRows) {{
			return domain.{pascal}{{}}, apperr.NotFound("{pascal} not found.")
		}}
		return domain.{pascal}{{}}, apperr.Internal("Could not load {slug}.", err)
	}}
	return out, nil
}}

func (r *{pascal}Repository) List(ctx context.Context, scope domain.TeamScope, filter domain.{pascal}Filter) ([]domain.{pascal}, int, error) {{
	if scope.IsZero() {{
		return nil, 0, apperr.BadRequest("Team scope is required.")
	}}
	where := []string{{"team_id = $1"}}
	args := []any{{scope.TeamID()}}

	if filter.AuthorID != "" {{
		args = append(args, filter.AuthorID)
		where = append(where, fmt.Sprintf("author_id = $%d", len(args)))
	}}
	if filter.Search != "" {{
		args = append(args, "%"+filter.Search+"%")
		where = append(where, fmt.Sprintf("(title ILIKE $%d OR description ILIKE $%d)", len(args), len(args)))
	}}

	whereClause := "WHERE " + strings.Join(where, " AND ")

	var total int
	countSQL := "SELECT COUNT(*) FROM {snake_plural} " + whereClause
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {{
		return nil, 0, apperr.Internal("Could not count {plural_slug}.", err)
	}}

	args = append(args, filter.Limit, filter.Offset)
	listSQL := fmt.Sprintf(`
SELECT id, team_id, title, description, status, author_id, created_at, updated_at
FROM {snake_plural} %s
ORDER BY created_at DESC
LIMIT $%d OFFSET $%d`, whereClause, len(args)-1, len(args))
	rows, err := r.pool.Query(ctx, listSQL, args...)
	if err != nil {{
		return nil, 0, apperr.Internal("Could not list {plural_slug}.", err)
	}}
	defer rows.Close()

	items := make([]domain.{pascal}, 0)
	for rows.Next() {{
		var it domain.{pascal}
		if err := rows.Scan(&it.ID, &it.TeamID, &it.Title, &it.Description, &it.Status, &it.AuthorID, &it.CreatedAt, &it.UpdatedAt); err != nil {{
			return nil, 0, apperr.Internal("Could not read {slug} row.", err)
		}}
		items = append(items, it)
	}}
	if err := rows.Err(); err != nil {{
		return nil, 0, apperr.Internal("Could not finish reading {plural_slug}.", err)
	}}
	return items, total, nil
}}

func (r *{pascal}Repository) Update(ctx context.Context, scope domain.TeamScope, item domain.{pascal}) (domain.{pascal}, error) {{
	if scope.IsZero() {{
		return domain.{pascal}{{}}, apperr.BadRequest("Team scope is required.")
	}}
	const q = `
UPDATE {snake_plural}
SET title = $3, description = $4, status = $5, updated_at = $6
WHERE id = $1 AND team_id = $2
RETURNING id, team_id, title, description, status, author_id, created_at, updated_at`
	var out domain.{pascal}
	err := r.pool.QueryRow(ctx, q, item.ID, scope.TeamID(), item.Title, item.Description, item.Status, item.UpdatedAt).
		Scan(&out.ID, &out.TeamID, &out.Title, &out.Description, &out.Status, &out.AuthorID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {{
		if errors.Is(err, pgx.ErrNoRows) {{
			return domain.{pascal}{{}}, apperr.NotFound("{pascal} not found.")
		}}
		return domain.{pascal}{{}}, apperr.Internal("Could not update {slug}.", err)
	}}
	return out, nil
}}

func (r *{pascal}Repository) Delete(ctx context.Context, scope domain.TeamScope, id string) error {{
	if scope.IsZero() {{
		return apperr.BadRequest("Team scope is required.")
	}}
	tag, err := r.pool.Exec(ctx, `DELETE FROM {snake_plural} WHERE id = $1 AND team_id = $2`, id, scope.TeamID())
	if err != nil {{
		return apperr.Internal("Could not delete {slug}.", err)
	}}
	if tag.RowsAffected() == 0 {{
		return apperr.NotFound("{pascal} not found.")
	}}
	return nil
}}
""",
        root / "backend" / "internal" / "repository" / "memory" / f"{snake}_repo.go": f"""package memory

import (
	"context"
	"sort"
	"strings"
	"sync"

	"{module}/internal/domain"
	"{module}/internal/platform/apperr"
)

// {pascal}Repository is a thread-safe in-memory repository for {plural_slug}.
type {pascal}Repository struct {{
	mu    sync.RWMutex
	items map[string]domain.{pascal}
}}

// New{pascal}Repository creates an empty in-memory {slug} repository.
func New{pascal}Repository() *{pascal}Repository {{
	return &{pascal}Repository{{items: make(map[string]domain.{pascal})}}
}}

func (r *{pascal}Repository) Create(_ context.Context, scope domain.TeamScope, item domain.{pascal}) (domain.{pascal}, error) {{
	if scope.IsZero() {{
		return domain.{pascal}{{}}, apperr.BadRequest("Team scope is required.")
	}}
	r.mu.Lock()
	defer r.mu.Unlock()
	item.TeamID = scope.TeamID()
	r.items[item.ID] = item
	return item, nil
}}

func (r *{pascal}Repository) FindByID(_ context.Context, scope domain.TeamScope, id string) (domain.{pascal}, error) {{
	if scope.IsZero() {{
		return domain.{pascal}{{}}, apperr.BadRequest("Team scope is required.")
	}}
	r.mu.RLock()
	defer r.mu.RUnlock()
	item, ok := r.items[id]
	if !ok || item.TeamID != scope.TeamID() {{
		return domain.{pascal}{{}}, apperr.NotFound("{pascal} not found.")
	}}
	return item, nil
}}

func (r *{pascal}Repository) List(_ context.Context, scope domain.TeamScope, filter domain.{pascal}Filter) ([]domain.{pascal}, int, error) {{
	if scope.IsZero() {{
		return nil, 0, apperr.BadRequest("Team scope is required.")
	}}
	r.mu.RLock()
	defer r.mu.RUnlock()

	searchLower := strings.ToLower(filter.Search)
	matched := make([]domain.{pascal}, 0, len(r.items))
	for _, it := range r.items {{
		if it.TeamID != scope.TeamID() {{
			continue
		}}
		if filter.AuthorID != "" && it.AuthorID != filter.AuthorID {{
			continue
		}}
		if searchLower != "" {{
			if !strings.Contains(strings.ToLower(it.Title), searchLower) &&
				!strings.Contains(strings.ToLower(it.Description), searchLower) {{
				continue
			}}
		}}
		matched = append(matched, it)
	}}

	sort.Slice(matched, func(i, j int) bool {{
		return matched[i].CreatedAt.After(matched[j].CreatedAt)
	}})

	total := len(matched)
	if filter.Offset >= total {{
		return []domain.{pascal}{{}}, total, nil
	}}
	end := filter.Offset + filter.Limit
	if end > total {{
		end = total
	}}
	return matched[filter.Offset:end], total, nil
}}

func (r *{pascal}Repository) Update(_ context.Context, scope domain.TeamScope, item domain.{pascal}) (domain.{pascal}, error) {{
	if scope.IsZero() {{
		return domain.{pascal}{{}}, apperr.BadRequest("Team scope is required.")
	}}
	r.mu.Lock()
	defer r.mu.Unlock()
	existing, ok := r.items[item.ID]
	if !ok || existing.TeamID != scope.TeamID() {{
		return domain.{pascal}{{}}, apperr.NotFound("{pascal} not found.")
	}}
	item.TeamID = scope.TeamID()
	r.items[item.ID] = item
	return item, nil
}}

func (r *{pascal}Repository) Delete(_ context.Context, scope domain.TeamScope, id string) error {{
	if scope.IsZero() {{
		return apperr.BadRequest("Team scope is required.")
	}}
	r.mu.Lock()
	defer r.mu.Unlock()
	existing, ok := r.items[id]
	if !ok || existing.TeamID != scope.TeamID() {{
		return apperr.NotFound("{pascal} not found.")
	}}
	delete(r.items, id)
	return nil
}}
""",
        root / "backend" / "internal" / "transport" / "http" / f"{snake}_handlers.go": f"""package httptransport

import (
	"net/http"

	"{module}/internal/domain"
	"{module}/internal/platform/apperr"
	{pkg}uc "{module}/internal/usecase/{pkg}"
)

func (h *handlers) list{pascal_plural}(w http.ResponseWriter, r *http.Request) {{
	if h.{camel_plural} == nil {{
		writeError(w, r, apperr.Unavailable("{pascal_plural} service is not configured.", nil))
		return
	}}
	q := r.URL.Query()
	filter := domain.{pascal}Filter{{
		Limit:  parseIntQuery(q.Get("limit"), 20),
		Offset: parseIntQuery(q.Get("offset"), 0),
		Search: q.Get("search"),
	}}
	items, total, err := h.{camel_plural}.List(r.Context(), TeamScopeFromContext(r.Context()), UserIDFromContext(r.Context()), UserRoleFromContext(r.Context()), TeamRoleFromContext(r.Context()), filter)
	if err != nil {{
		writeError(w, r, err)
		return
	}}
	limit, offset := clampPagination(filter.Limit, filter.Offset)
	writePaginated(w, items, limit, offset, total)
}}

func (h *handlers) create{pascal}(w http.ResponseWriter, r *http.Request) {{
	if h.{camel_plural} == nil {{
		writeError(w, r, apperr.Unavailable("{pascal_plural} service is not configured.", nil))
		return
	}}
	var in {pkg}uc.CreateInput
	if err := decodeJSON(r, &in); err != nil {{
		writeError(w, r, err)
		return
	}}
	created, err := h.{camel_plural}.Create(r.Context(), TeamScopeFromContext(r.Context()), UserIDFromContext(r.Context()), in)
	if err != nil {{
		writeError(w, r, err)
		return
	}}
	writeData(w, http.StatusCreated, created)
}}

func (h *handlers) get{pascal}(w http.ResponseWriter, r *http.Request) {{
	if h.{camel_plural} == nil {{
		writeError(w, r, apperr.Unavailable("{pascal_plural} service is not configured.", nil))
		return
	}}
	item, err := h.{camel_plural}.GetByID(r.Context(), TeamScopeFromContext(r.Context()), UserIDFromContext(r.Context()), UserRoleFromContext(r.Context()), TeamRoleFromContext(r.Context()), r.PathValue("id"))
	if err != nil {{
		writeError(w, r, err)
		return
	}}
	writeData(w, http.StatusOK, item)
}}

func (h *handlers) update{pascal}(w http.ResponseWriter, r *http.Request) {{
	if h.{camel_plural} == nil {{
		writeError(w, r, apperr.Unavailable("{pascal_plural} service is not configured.", nil))
		return
	}}
	var in {pkg}uc.UpdateInput
	if err := decodeJSON(r, &in); err != nil {{
		writeError(w, r, err)
		return
	}}
	updated, err := h.{camel_plural}.Update(r.Context(), TeamScopeFromContext(r.Context()), UserIDFromContext(r.Context()), UserRoleFromContext(r.Context()), TeamRoleFromContext(r.Context()), r.PathValue("id"), in)
	if err != nil {{
		writeError(w, r, err)
		return
	}}
	writeData(w, http.StatusOK, updated)
}}

func (h *handlers) delete{pascal}(w http.ResponseWriter, r *http.Request) {{
	if h.{camel_plural} == nil {{
		writeError(w, r, apperr.Unavailable("{pascal_plural} service is not configured.", nil))
		return
	}}
	if err := h.{camel_plural}.Delete(r.Context(), TeamScopeFromContext(r.Context()), UserIDFromContext(r.Context()), UserRoleFromContext(r.Context()), TeamRoleFromContext(r.Context()), r.PathValue("id")); err != nil {{
		writeError(w, r, err)
		return
	}}
	w.WriteHeader(http.StatusNoContent)
}}
""",
        root / "backend" / "migrations" / f"{mig_num}_create_{snake_plural}.up.sql": f"""-- Create {snake_plural} table.

CREATE TABLE IF NOT EXISTS {snake_plural} (
  id TEXT PRIMARY KEY,
  team_id TEXT NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
  title TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'draft',
  author_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_{snake_plural}_team_id ON {snake_plural}(team_id);
CREATE INDEX IF NOT EXISTS idx_{snake_plural}_author_id ON {snake_plural}(author_id);
CREATE INDEX IF NOT EXISTS idx_{snake_plural}_created_at ON {snake_plural}(created_at DESC);
""",
        root / "backend" / "migrations" / f"{mig_num}_create_{snake_plural}.down.sql": f"DROP TABLE IF EXISTS {snake_plural};\n",
        root / "hgunified-web" / "src" / "features" / plural_slug / f"{plural_slug}.api.ts": f"""import {{ apiClient }} from "@/shared/api/client";
import type {{ DataResponse, PaginatedResponse }} from "@/shared/types/api";

export interface {pascal} {{
  id: string;
  title: string;
  description: string;
  status: string;
  author_id: string;
  created_at: string;
  updated_at: string;
}}

export interface {pascal}ListParams {{
  limit?: number;
  offset?: number;
  search?: string;
}}

export interface Create{pascal}Input {{
  title: string;
  description: string;
  status?: string;
}}

export interface Update{pascal}Input {{
  title?: string;
  description?: string;
  status?: string;
}}

export const {camel_plural}Api = {{
  async list(params: {pascal}ListParams = {{}}): Promise<PaginatedResponse<{pascal}>> {{
    const qs = new URLSearchParams();
    if (params.limit !== undefined) qs.set("limit", String(params.limit));
    if (params.offset !== undefined) qs.set("offset", String(params.offset));
    if (params.search?.trim()) qs.set("search", params.search.trim());
    const query = qs.toString() ? `?${{qs.toString()}}` : "";
    return apiClient.request<PaginatedResponse<{pascal}>>(`/v1/{plural_slug}${{query}}`, {{
      auth: true,
    }});
  }},

  async create(input: Create{pascal}Input): Promise<{pascal}> {{
    const res = await apiClient.request<DataResponse<{pascal}>>("/v1/{plural_slug}", {{
      method: "POST",
      body: input,
      auth: true,
    }});
    return res.data;
  }},

  async update(id: string, input: Update{pascal}Input): Promise<{pascal}> {{
    const res = await apiClient.request<DataResponse<{pascal}>>(`/v1/{plural_slug}/${{id}}`, {{
      method: "PUT",
      body: input,
      auth: true,
    }});
    return res.data;
  }},

  async remove(id: string): Promise<void> {{
    await apiClient.request<void>(`/v1/{plural_slug}/${{id}}`, {{
      method: "DELETE",
      auth: true,
    }});
  }},
}};
""",
        root / "hgunified-web" / "src" / "features" / plural_slug / f"{pascal_plural}View.vue": f"""<script setup lang="ts">
import {{ onMounted, ref }} from "vue";
import {{ ApiError }} from "@/shared/api/client";
import {{ useToast }} from "@/shared/ui/toast";
import UiAlert from "@/shared/ui/UiAlert.vue";
import UiBadge from "@/shared/ui/UiBadge.vue";
import UiButton from "@/shared/ui/UiButton.vue";
import UiCard from "@/shared/ui/UiCard.vue";
import UiEmptyState from "@/shared/ui/UiEmptyState.vue";
import UiInput from "@/shared/ui/UiInput.vue";
import UiTextarea from "@/shared/ui/UiTextarea.vue";
import {{ {camel_plural}Api, type {pascal} }} from "./{plural_slug}.api";

const toast = useToast();

const items = ref<{pascal}[]>([]);
const loading = ref(false);
const saving = ref(false);
const errorMsg = ref("");
const title = ref("");
const description = ref("");
const status = ref("draft");

async function loadItems() {{
  loading.value = true;
  errorMsg.value = "";
  try {{
    const res = await {camel_plural}Api.list({{ limit: 20, offset: 0 }});
    items.value = res.data;
  }} catch (err) {{
    errorMsg.value = err instanceof ApiError ? err.message : "Could not load {plural_slug}.";
    toast.error(errorMsg.value);
  }} finally {{
    loading.value = false;
  }}
}}

async function handleCreate() {{
  errorMsg.value = "";
  if (title.value.trim().length < 2) {{
    errorMsg.value = "Title must be at least 2 characters.";
    return;
  }}
  saving.value = true;
  try {{
    await {camel_plural}Api.create({{
      title: title.value,
      description: description.value,
      status: status.value,
    }});
    title.value = "";
    description.value = "";
    status.value = "draft";
    toast.success("{pascal} created.");
    await loadItems();
  }} catch (err) {{
    errorMsg.value = err instanceof ApiError ? err.message : "Could not create {slug}.";
    toast.error(errorMsg.value);
  }} finally {{
    saving.value = false;
  }}
}}

async function handleDelete(item: {pascal}) {{
  errorMsg.value = "";
  try {{
    await {camel_plural}Api.remove(item.id);
    toast.success("{pascal} deleted.");
    await loadItems();
  }} catch (err) {{
    errorMsg.value = err instanceof ApiError ? err.message : "Could not delete {slug}.";
    toast.error(errorMsg.value);
  }}
}}

onMounted(loadItems);
</script>

<template>
  <div class="space-y-6">
    <div>
      <h1 class="text-2xl font-semibold text-slate-900 dark:text-slate-100">{pascal_plural}</h1>
      <p class="mt-1 text-sm text-slate-500 dark:text-slate-400">
        Create and manage {plural_slug} through the API.
      </p>
    </div>

    <UiAlert v-if="errorMsg" tone="error" :message="errorMsg" />

    <UiCard class="space-y-4">
      <h2 class="text-base font-semibold text-slate-900 dark:text-slate-100">New {slug}</h2>
      <form class="space-y-4" @submit.prevent="handleCreate">
        <UiInput v-model="title" label="Title" placeholder="Enter a title" required />
        <UiTextarea v-model="description" label="Description" placeholder="Optional details" />
        <UiInput v-model="status" label="Status" placeholder="draft" />
        <UiButton type="submit" :loading="saving">Create {slug}</UiButton>
      </form>
    </UiCard>

    <div v-if="loading" class="text-sm text-slate-500 dark:text-slate-400">
      Loading {plural_slug}...
    </div>

    <UiEmptyState
      v-else-if="items.length === 0"
      title="No {plural_slug} yet"
      description="Create your first {slug} above."
    />

    <div v-else class="space-y-3">
      <UiCard v-for="item in items" :key="item.id" class="space-y-2">
        <div class="flex items-start justify-between gap-4">
          <div class="space-y-1">
            <div class="flex items-center gap-2">
              <h3 class="text-base font-semibold text-slate-900 dark:text-slate-100">
                {{{{ item.title }}}}
              </h3>
              <UiBadge>{{{{ item.status }}}}</UiBadge>
            </div>
            <p class="text-sm text-slate-600 dark:text-slate-300">{{{{ item.description }}}}</p>
          </div>
          <UiButton variant="danger" @click="handleDelete(item)">Delete</UiButton>
        </div>
      </UiCard>
    </div>
  </div>
</template>
""",
    }

    existing_conflicts = [str(p.relative_to(root)) for p in new_files if p.exists()]
    existing_migs = list((root / "backend" / "migrations").glob(f"*_create_{snake_plural}.up.sql"))
    existing_conflicts.extend(str(p.relative_to(root)) for p in existing_migs)
    if existing_conflicts:
        print(f"Error: feature '{slug}' already exists. Refusing to overwrite:", file=sys.stderr)
        for c in existing_conflicts:
            print(f"  - {c}", file=sys.stderr)
        return 1

    created: list[str] = []
    updated: list[str] = []

    for path, content in new_files.items():
        created.append(str(path.relative_to(root)))
        if not args.dry_run:
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(content, encoding="utf-8")

    router_path = root / "backend" / "internal" / "transport" / "http" / "router.go"
    insert_before_marker(router_path, "\t// +gen:feature-imports", f'\t{pkg}uc "{module}/internal/usecase/{pkg}"\n', args.dry_run, updated, root)
    insert_before_marker(router_path, "\t// +gen:feature-router-options", f"\t{pascal}Service *{pkg}uc.Service\n", args.dry_run, updated, root)
    insert_before_marker(router_path, "\t\t// +gen:feature-handlers-init", f"\t\t{camel_plural}: opts.{pascal}Service,\n", args.dry_run, updated, root)
    insert_before_marker(
        router_path,
        "\t// +gen:feature-routes",
        f"""\t// {pascal_plural}
\tmux.HandleFunc("GET /v1/{plural_slug}", requireAuth(opts.JWT, requireTeam(opts.TeamService, h.list{pascal_plural})))
\tmux.HandleFunc("POST /v1/{plural_slug}", requireAuth(opts.JWT, requireTeam(opts.TeamService, h.create{pascal})))
\tmux.HandleFunc("GET /v1/{plural_slug}/{{id}}", requireAuth(opts.JWT, requireTeam(opts.TeamService, h.get{pascal})))
\tmux.HandleFunc("PUT /v1/{plural_slug}/{{id}}", requireAuth(opts.JWT, requireTeam(opts.TeamService, h.update{pascal})))
\tmux.HandleFunc("DELETE /v1/{plural_slug}/{{id}}", requireAuth(opts.JWT, requireTeam(opts.TeamService, h.delete{pascal})))

""",
        args.dry_run,
        updated,
        root,
    )

    handlers_path = root / "backend" / "internal" / "transport" / "http" / "handlers.go"
    insert_before_marker(handlers_path, "\t// +gen:feature-imports", f'\t{pkg}uc "{module}/internal/usecase/{pkg}"\n', args.dry_run, updated, root)
    insert_before_marker(handlers_path, "\t// +gen:feature-handler-fields", f"\t{camel_plural} *{pkg}uc.Service\n", args.dry_run, updated, root)

    api_main = root / "backend" / "cmd" / "api" / "main.go"
    insert_before_marker(api_main, "\t// +gen:feature-imports", f'\t{pkg}uc "{module}/internal/usecase/{pkg}"\n', args.dry_run, updated, root)
    insert_before_marker(
        api_main,
        "\t// +gen:feature-api-wiring",
        f"\t{camel}Repo := pgrepo.New{pascal}Repository(pool)\n\t{camel}Svc := {pkg}uc.NewService({camel}Repo).WithAudit(auditSvc)\n",
        args.dry_run,
        updated,
        root,
    )
    insert_before_marker(api_main, "\t\t// +gen:feature-router-wire", f"\t\t{pascal}Service: {camel}Svc,\n", args.dry_run, updated, root)

    mock_main = root / "backend" / "cmd" / "mock" / "main.go"
    insert_before_marker(mock_main, "\t// +gen:feature-imports", f'\t{pkg}uc "{module}/internal/usecase/{pkg}"\n', args.dry_run, updated, root)
    insert_before_marker(
        mock_main,
        "\t// +gen:feature-mock-wiring",
        f"\t{camel}Repo := memory.New{pascal}Repository()\n\t{camel}Svc := {pkg}uc.NewService({camel}Repo).WithAudit(auditSvc)\n",
        args.dry_run,
        updated,
        root,
    )
    insert_before_marker(mock_main, "\t\t// +gen:feature-router-wire", f"\t\t{pascal}Service: {camel}Svc,\n", args.dry_run, updated, root)

    openapi_path = root / "contracts" / "openapi.yaml"
    openapi_paths_snippet = f"""  /v1/{plural_slug}:
    get:
      tags: [{pascal_plural}]
      summary: List {plural_slug}
      security:
        - BearerAuth: []
      parameters:
        - name: limit
          in: query
          schema:
            type: integer
            default: 20
            minimum: 1
            maximum: 100
        - name: offset
          in: query
          schema:
            type: integer
            default: 0
            minimum: 0
        - name: search
          in: query
          schema:
            type: string
      responses:
        "200":
          description: Paginated list of {plural_slug}
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/{pascal}ListResponse"
        "401":
          description: Missing or invalid access token
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/ErrorResponse"
    post:
      tags: [{pascal_plural}]
      summary: Create a {slug}
      security:
        - BearerAuth: []
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/Create{pascal}Request"
      responses:
        "201":
          description: {pascal} created
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/{pascal}Response"
        "401":
          description: Missing or invalid access token
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/ErrorResponse"
        "422":
          description: Validation failed
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/ErrorResponse"
  /v1/{plural_slug}/{{id}}:
    parameters:
      - name: id
        in: path
        required: true
        schema:
          type: string
    get:
      tags: [{pascal_plural}]
      summary: Get one {slug} by ID
      security:
        - BearerAuth: []
      responses:
        "200":
          description: {pascal} found
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/{pascal}Response"
        "401":
          description: Missing or invalid access token
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/ErrorResponse"
        "404":
          description: {pascal} not found
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/ErrorResponse"
    put:
      tags: [{pascal_plural}]
      summary: Update a {slug}
      security:
        - BearerAuth: []
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/Update{pascal}Request"
      responses:
        "200":
          description: {pascal} updated
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/{pascal}Response"
        "401":
          description: Missing or invalid access token
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/ErrorResponse"
        "403":
          description: Not allowed
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/ErrorResponse"
        "404":
          description: {pascal} not found
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/ErrorResponse"
    delete:
      tags: [{pascal_plural}]
      summary: Delete a {slug}
      security:
        - BearerAuth: []
      responses:
        "204":
          description: {pascal} deleted
        "401":
          description: Missing or invalid access token
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/ErrorResponse"
        "403":
          description: Not allowed
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/ErrorResponse"
        "404":
          description: {pascal} not found
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/ErrorResponse"
"""
    openapi_schemas_snippet = f"""    {pascal}:
      type: object
      required: [id, title, description, status, author_id, created_at, updated_at]
      properties:
        id:
          type: string
        title:
          type: string
        description:
          type: string
        status:
          type: string
        author_id:
          type: string
        created_at:
          type: string
          format: date-time
        updated_at:
          type: string
          format: date-time
    Create{pascal}Request:
      type: object
      required: [title]
      properties:
        title:
          type: string
        description:
          type: string
        status:
          type: string
    Update{pascal}Request:
      type: object
      properties:
        title:
          type: string
        description:
          type: string
        status:
          type: string
    {pascal}Response:
      type: object
      required: [data]
      properties:
        data:
          $ref: "#/components/schemas/{pascal}"
    {pascal}ListResponse:
      type: object
      required: [data, pagination]
      properties:
        data:
          type: array
          items:
            $ref: "#/components/schemas/{pascal}"
        pagination:
          $ref: "#/components/schemas/Pagination"
"""
    insert_before_marker(openapi_path, "  # +gen:feature-paths", openapi_paths_snippet, args.dry_run, updated, root)
    insert_before_marker(openapi_path, "    # +gen:feature-schemas", openapi_schemas_snippet, args.dry_run, updated, root)

    postman_path = root / "mocks" / "postman" / "hg-unified.postman_collection.json"
    coll = json.loads(postman_path.read_text(encoding="utf-8"))
    if not any(folder.get("name") == pascal_plural for folder in coll.get("item", [])):
        coll["item"].append({
            "name": pascal_plural,
            "item": [
                {
                    "name": f"List {plural_slug}",
                    "request": {
                        "method": "GET",
                        "header": [{"key": "Authorization", "value": "Bearer {{access_token}}"}],
                        "url": {
                            "raw": f"{{{{base_url}}}}/v1/{plural_slug}?limit=20&offset=0",
                            "host": ["{{base_url}}"],
                            "path": ["v1", plural_slug],
                            "query": [{"key": "limit", "value": "20"}, {"key": "offset", "value": "0"}],
                        },
                    },
                    "response": [],
                },
                {
                    "name": f"Create {slug}",
                    "request": {
                        "method": "POST",
                        "header": [
                            {"key": "Authorization", "value": "Bearer {{access_token}}"},
                            {"key": "Content-Type", "value": "application/json"},
                        ],
                        "body": {
                            "mode": "raw",
                            "raw": json.dumps({"title": f"Sample {pascal}", "description": "Created via Postman", "status": "open"}, indent=2),
                        },
                        "url": {
                            "raw": f"{{{{base_url}}}}/v1/{plural_slug}",
                            "host": ["{{base_url}}"],
                            "path": ["v1", plural_slug],
                        },
                    },
                    "response": [],
                },
            ],
        })
        updated.append(str(postman_path.relative_to(root)))
        if not args.dry_run:
            postman_path.write_text(json.dumps(coll, indent=2) + "\n", encoding="utf-8")

    web_router = root / "hgunified-web" / "src" / "app" / "router.ts"
    insert_before_marker(
        web_router,
        "// +gen:feature-imports",
        f'import {pascal_plural}View from "@/features/{plural_slug}/{pascal_plural}View.vue";\n',
        args.dry_run,
        updated,
        root,
    )
    insert_before_marker(
        web_router,
        "    // +gen:feature-routes",
        f'    {{ path: "/{plural_slug}", name: "{plural_slug}", component: {pascal_plural}View, meta: {{ requiresAuth: true }} }},\n',
        args.dry_run,
        updated,
        root,
    )

    sidebar = root / "hgunified-web" / "src" / "app" / "AppSidebar.vue"
    insert_before_marker(
        sidebar,
        "  // +gen:feature-nav",
        f'  {{ to: "/{plural_slug}", label: "{pascal_plural}" }},\n',
        args.dry_run,
        updated,
        root,
    )

    seen: set[str] = set()
    unique_updated = [x for x in updated if not (x in seen or seen.add(x))]

    prefix = "[dry-run] Would create" if args.dry_run else "Created"
    print(f"{prefix} {len(created)} file(s) and update {len(unique_updated)} file(s) for feature '{slug}':")
    for rel in created:
        print(f"  + {rel}")
    for rel in unique_updated:
        print(f"  ~ {rel}")
    if not args.dry_run:
        print("Next step: run 'make api-gen' to refresh frontend OpenAPI types.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
