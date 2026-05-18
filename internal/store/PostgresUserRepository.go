package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/dogukanaytekin/social/internal/modal"
	"github.com/lib/pq"
)

type PostgresUserRepository struct {
	db *sql.DB
}

func (s *PostgresUserRepository) Follow(ctx context.Context, followerID int64, followeeId int64) error {
	query := `INSERT INTO followers (user_id, follower_id) VALUES ($1, $2)`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	_, err := s.db.ExecContext(ctx, query, followeeId, followerID)
	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok && pqErr.Code == "23505" {
			return ErrConflict
		}
		return err
	}
	return nil
}

func (s *PostgresUserRepository) UnFollow(ctx context.Context, followerID int64, followeeId int64) error {
	query := `DELETE FROM followers WHERE user_id = $1 AND follower_id = $2`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	res, err := s.db.ExecContext(ctx, query, followeeId, followerID)
	if err != nil {
		return err
	}

	rowsAffected, _ := res.RowsAffected()
	if rowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresUserRepository) Create(ctx context.Context, user *modal.User) error {
	query :=
		`
	INSERT INTO users (username, password , email)
	VALUES ($1,$2,$3) RETURNING id,created_at
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	err := s.db.QueryRowContext(ctx, query, user.Username, user.Password, user.Email).Scan(&user.ID, &user.CreatedAt)

	if err != nil {
		return err
	}
	return nil
}

func (s *PostgresUserRepository) GetById(ctx context.Context, userID int64) (*modal.User, error) {
	query := `SELECT id, email, username, password, created_at FROM users WHERE id = $1;`

	var user modal.User

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	err := s.db.QueryRowContext(ctx, query, userID).Scan(&user.ID, &user.Email, &user.Username, &user.Password, &user.CreatedAt)

	if err != nil {
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return nil, ErrNotFound
		default:
			return nil, err
		}
	}
	return &user, nil
}
func (s *PostgresUserRepository) CreateAndInvite(ctx context.Context, user *modal.User, token string) error {
	// tx
	// create user , create user invitation
	return nil
}
