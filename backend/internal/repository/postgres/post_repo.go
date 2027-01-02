package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/hgq287/hg-unified/backend/internal/domain"
	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostRepository stores posts in Postgres with mandatory TeamScope for tenant isolation.
type PostRepository struct {
	pool *pgxpool.Pool
}

func NewPostRepository(pool *pgxpool.Pool) *PostRepository {
	return &PostRepository{pool: pool}
}

func (r *PostRepository) Create(ctx context.Context, scope domain.TeamScope, post domain.Post) (domain.Post, error) {
	if scope.IsZero() {
		return domain.Post{}, apperr.BadRequest("Team scope is required.")
	}
	const q = `
INSERT INTO posts (id, team_id, title, content, published, author_id, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, team_id, title, content, published, author_id, created_at, updated_at`
	var out domain.Post
	err := r.pool.QueryRow(ctx, q,
		post.ID, scope.TeamID(), post.Title, post.Content, post.Published, post.AuthorID, post.CreatedAt, post.UpdatedAt,
	).Scan(&out.ID, &out.TeamID, &out.Title, &out.Content, &out.Published, &out.AuthorID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		return domain.Post{}, apperr.Internal("Could not create post.", err)
	}
	return out, nil
}

func (r *PostRepository) FindByID(ctx context.Context, id string) (domain.Post, error) {
	const q = `SELECT id, team_id, title, content, published, author_id, created_at, updated_at FROM posts WHERE id = $1`
	var out domain.Post
	err := r.pool.QueryRow(ctx, q, id).
		Scan(&out.ID, &out.TeamID, &out.Title, &out.Content, &out.Published, &out.AuthorID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Post{}, apperr.NotFound("Post not found.")
		}
		return domain.Post{}, apperr.Internal("Could not load post.", err)
	}
	return out, nil
}

func (r *PostRepository) FindByIDInTeam(ctx context.Context, scope domain.TeamScope, id string) (domain.Post, error) {
	if scope.IsZero() {
		return domain.Post{}, apperr.BadRequest("Team scope is required.")
	}
	const q = `SELECT id, team_id, title, content, published, author_id, created_at, updated_at FROM posts WHERE id = $1 AND team_id = $2`
	var out domain.Post
	err := r.pool.QueryRow(ctx, q, id, scope.TeamID()).
		Scan(&out.ID, &out.TeamID, &out.Title, &out.Content, &out.Published, &out.AuthorID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Post{}, apperr.NotFound("Post not found.")
		}
		return domain.Post{}, apperr.Internal("Could not load post.", err)
	}
	return out, nil
}

func (r *PostRepository) ListPublic(ctx context.Context, filter domain.PostFilter) ([]domain.Post, int, error) {
	pub := true
	filter.Published = &pub
	return r.listWithFilter(ctx, filter)
}

func (r *PostRepository) ListByTeam(ctx context.Context, scope domain.TeamScope, filter domain.PostFilter) ([]domain.Post, int, error) {
	if scope.IsZero() {
		return nil, 0, apperr.BadRequest("Team scope is required.")
	}
	filter.TeamID = scope.TeamID()
	return r.listWithFilter(ctx, filter)
}

func (r *PostRepository) listWithFilter(ctx context.Context, filter domain.PostFilter) ([]domain.Post, int, error) {
	where := make([]string, 0, 4)
	args := make([]any, 0, 6)

	if strings.TrimSpace(filter.TeamID) != "" {
		args = append(args, strings.TrimSpace(filter.TeamID))
		where = append(where, fmt.Sprintf("team_id = $%d", len(args)))
	}
	if strings.TrimSpace(filter.AuthorID) != "" {
		args = append(args, strings.TrimSpace(filter.AuthorID))
		where = append(where, fmt.Sprintf("author_id = $%d", len(args)))
	}
	if filter.Published != nil {
		args = append(args, *filter.Published)
		where = append(where, fmt.Sprintf("published = $%d", len(args)))
	}
	if s := strings.TrimSpace(filter.Search); s != "" {
		args = append(args, "%"+s+"%")
		n := len(args)
		where = append(where, fmt.Sprintf("(title ILIKE $%d OR content ILIKE $%d)", n, n))
	}

	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := r.pool.QueryRow(ctx, "SELECT COUNT(*) FROM posts"+clause, args...).Scan(&total); err != nil {
		return nil, 0, apperr.Internal("Could not count posts.", err)
	}

	args = append(args, filter.Limit, filter.Offset)
	listQ := fmt.Sprintf(
		"SELECT id, team_id, title, content, published, author_id, created_at, updated_at FROM posts%s ORDER BY created_at DESC LIMIT $%d OFFSET $%d",
		clause, len(args)-1, len(args),
	)
	rows, err := r.pool.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, apperr.Internal("Could not list posts.", err)
	}
	defer rows.Close()

	items := make([]domain.Post, 0)
	for rows.Next() {
		var p domain.Post
		if err := rows.Scan(&p.ID, &p.TeamID, &p.Title, &p.Content, &p.Published, &p.AuthorID, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, 0, apperr.Internal("Could not read posts.", err)
		}
		items = append(items, p)
	}
	return items, total, nil
}

func (r *PostRepository) Update(ctx context.Context, scope domain.TeamScope, post domain.Post) (domain.Post, error) {
	if scope.IsZero() {
		return domain.Post{}, apperr.BadRequest("Team scope is required.")
	}
	const q = `
UPDATE posts
SET title = $3, content = $4, published = $5, updated_at = $6
WHERE id = $1 AND team_id = $2
RETURNING id, team_id, title, content, published, author_id, created_at, updated_at`
	var out domain.Post
	err := r.pool.QueryRow(ctx, q, post.ID, scope.TeamID(), post.Title, post.Content, post.Published, post.UpdatedAt).
		Scan(&out.ID, &out.TeamID, &out.Title, &out.Content, &out.Published, &out.AuthorID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Post{}, apperr.NotFound("Post not found.")
		}
		return domain.Post{}, apperr.Internal("Could not update post.", err)
	}
	return out, nil
}

func (r *PostRepository) Delete(ctx context.Context, scope domain.TeamScope, id string) error {
	if scope.IsZero() {
		return apperr.BadRequest("Team scope is required.")
	}
	tag, err := r.pool.Exec(ctx, `DELETE FROM posts WHERE id = $1 AND team_id = $2`, id, scope.TeamID())
	if err != nil {
		return apperr.Internal("Could not delete post.", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("Post not found.")
	}
	return nil
}
