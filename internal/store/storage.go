package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/dogukanaytekin/social/internal/modal"
)

var (
	ErrNotFound          = errors.New("resource not found")
	ErrConflict          = errors.New("resource was modified by another request")
	QueryTimeoutDuration = time.Second * 5
)

type Storage struct {
	Posts    PostRepository
	Users    UserRepository
	Comments CommentRepository
}

func NewStorage(db *sql.DB) Storage {
	return Storage{
		Posts:    &PostgresPostRepository{db},
		Users:    &PostgresUserRepository{db},
		Comments: &PostgresCommentRepository{db},
	}
}

type PostRepository interface {
	GetById(context.Context, int64) (*modal.Post, error)
	Create(context.Context, *modal.Post) error
	DeleteById(context.Context, int64) error
	UpdatePost(context.Context, *modal.Post) error
	GetFeed(context.Context, int64, PaginatedFeedQuery) ([]modal.PostWithMetadata, error)
}

type UserRepository interface {
	Create(context.Context, *modal.User) error
	GetById(ctx context.Context, userID int64) (*modal.User, error)
	Follow(ctx context.Context, followerID int64, followeeId int64) error
	UnFollow(ctx context.Context, followerID int64, followeeId int64) error
	CreateAndInvite(ctx context.Context, user *modal.User, token string) error
}

type CommentRepository interface {
	GetByPostID(context.Context, int64) ([]modal.Comment, error)
	Create(context.Context, *modal.Comment) error
}

func withTx(db *sql.DB, ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
}
