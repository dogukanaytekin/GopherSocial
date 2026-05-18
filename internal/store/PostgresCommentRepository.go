package store

import (
	"context"
	"database/sql"

	"github.com/dogukanaytekin/social/internal/modal"
)

type PostgresCommentRepository struct {
	db *sql.DB
}

func (c *PostgresCommentRepository) Create(ctx context.Context, comment *modal.Comment) error {
	query := `
	INSERT INTO comments (post_id, user_id, content)
	VALUES ($1, $2, $3) RETURNING id, created_at
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	err := c.db.QueryRowContext(ctx, query, comment.PostID, comment.UserID, comment.Content).Scan(&comment.ID, &comment.CreatedAt)
	if err != nil {
		return err
	}
	return nil
}

func (c *PostgresCommentRepository) GetByPostID(ctx context.Context, postID int64) ([]modal.Comment, error) {
	query := `
    SELECT c.id, c.post_id, c.user_id, c.content, c.created_at, users.username, users.id
    FROM comments c
    JOIN users ON users.id = c.user_id
    WHERE c.post_id = $1
    ORDER BY c.created_at DESC;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := c.db.QueryContext(ctx, query, postID)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	comments := []modal.Comment{}

	for rows.Next() {
		var c modal.Comment
		c.User = modal.User{}
		err := rows.Scan(&c.ID, &c.PostID, &c.UserID, &c.Content, &c.CreatedAt, &c.User.Username, &c.User.ID)

		if err != nil {
			return nil, err
		}

		comments = append(comments, c)
	}
	return comments, nil
}
