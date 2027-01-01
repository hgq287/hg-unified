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

// PostRepository stores posts in Postgres.
type PostRepository struct {
	pool *pgxpool.Pool
}

func NewPostRepository(pool *pgxpool.Pool) *PostRepository {
	return &PostRepository{pool: pool}
}

func (r *PostRepository) Create(ctx context.Context, p domain.Post) (domain.Post, error) {
	const q = `
INSERT INTO posts (id, title, content, published, author_id, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, title, content, published, author_id, created_at, updated_at`
	var out domain.Post
	err := r.pool.QueryRow(ctx, q, p.ID, p.Title, p.Content, p.Published, p.AuthorID, p.CreatedAt, p.UpdatedAt).
		Scan(&out.ID, &out.Title, &out.Content, &out.Published, &out.AuthorID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		return domain.Post{}, apperr.Internal("Could not create post.", err)
	}
	return out, nil
}

func (r *PostRepository) FindByID(ctx context.Context, id string) (domain.Post, error) {
	const q = `
SELECT id, title, content, published, author_id, created_at, updated_at
FROM posts WHERE id = $1`
	var out domain.Post
	err := r.pool.QueryRow(ctx, q, id).
		Scan(&out.ID, &out.Title, &out.Content, &out.Published, &out.AuthorID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Post{}, apperr.NotFound("Post not found.")
		}
		return domain.Post{}, apperr.Internal("Could not load post.", err)
	}
	return out, nil
}

func (r *PostRepository) List(ctx context.Context, filter domain.PostFilter) ([]domain.Post, int, error) {
	var where []string
	var args []any

	if filter.Published != nil {
		args = append(args, *filter.Published)
		where = append(where, fmt.Sprintf("published = $%d", len(args)))
	}
	if filter.AuthorID != "" {
		args = append(args, filter.AuthorID)
		where = append(where, fmt.Sprintf("author_id = $%d", len(args)))
	}
	if filter.Search != "" {
		args = append(args, "%"+filter.Search+"%")
		where = append(where, fmt.Sprintf("(title ILIKE $%d OR content ILIKE $%d)", len(args), len(args)))
	}

	whereClause := ""
	if len(where) > 0 {
		whereClause = "WHERE " + strings.Join(where, " AND ")
	}

	var total int
	countSQL := "SELECT COUNT(*) FROM posts " + whereClause
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, apperr.Internal("Could not count posts.", err)
	}

	args = append(args, filter.Limit, filter.Offset)
	listSQL := fmt.Sprintf(`
SELECT id, title, content, published, author_id, created_at, updated_at
FROM posts %s
ORDER BY created_at DESC
LIMIT $%d OFFSET $%d`, whereClause, len(args)-1, len(args))

	rows, err := r.pool.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, apperr.Internal("Could not list posts.", err)
	}
	defer rows.Close()

	posts := make([]domain.Post, 0)
	for rows.Next() {
		var p domain.Post
		if err := rows.Scan(&p.ID, &p.Title, &p.Content, &p.Published, &p.AuthorID, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, 0, apperr.Internal("Could not read post row.", err)
		}
		posts = append(posts, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, apperr.Internal("Could not finish reading posts.", err)
	}
	return posts, total, nil
}

func (r *PostRepository) Update(ctx context.Context, p domain.Post) (domain.Post, error) {
	const q = `
UPDATE posts
SET title = $2, content = $3, published = $4, updated_at = $5
WHERE id = $1
RETURNING id, title, content, published, author_id, created_at, updated_at`
	var out domain.Post
	err := r.pool.QueryRow(ctx, q, p.ID, p.Title, p.Content, p.Published, p.UpdatedAt).
		Scan(&out.ID, &out.Title, &out.Content, &out.Published, &out.AuthorID, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Post{}, apperr.NotFound("Post not found.")
		}
		return domain.Post{}, apperr.Internal("Could not update post.", err)
	}
	return out, nil
}

func (r *PostRepository) Delete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM posts WHERE id = $1`, id)
	if err != nil {
		return apperr.Internal("Could not delete post.", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("Post not found.")
	}
	return nil
}
