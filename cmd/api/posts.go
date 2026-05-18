package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/dogukanaytekin/social/internal/modal"
	"github.com/dogukanaytekin/social/internal/store"
	"github.com/go-chi/chi/v5"
)

type CreatePostPayload struct {
	Title   string   `json:"title" validate:"required,max=100"`
	Content string   `json:"content" validate:"required,max=1000"`
	Tags    []string `json:"tags"`
}

// createPostHandler godoc
//
//	@Summary	Create a post
//	@Tags		posts
//	@Accept		json
//	@Produce	json
//	@Param		payload	body		CreatePostPayload	true	"Post payload"
//	@Success	201		{object}	modal.Post
//	@Failure	400		{object}	error
//	@Failure	500		{object}	error
//	@Router		/posts [post]
func (app *application) createPostHandler(w http.ResponseWriter, r *http.Request) {
	var payload CreatePostPayload

	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	post := &modal.Post{
		Title:   payload.Title,
		Content: payload.Content,
		UserID:  1,
		Tags:    payload.Tags,
	}

	ctx := r.Context()

	if err := app.store.Posts.Create(ctx, post); err != nil {
		app.internalServerError(w, r, err)
		return
	}

	if err := app.jsonResponse(w, http.StatusCreated, post); err != nil {
		app.internalServerError(w, r, err)
		return
	}
}

// getPostHandler godoc
//
//	@Summary	Get a post by ID
//	@Tags		posts
//	@Produce	json
//	@Param		postID	path		int	true	"Post ID"
//	@Success	200		{object}	modal.Post
//	@Failure	404		{object}	error
//	@Failure	500		{object}	error
//	@Router		/posts/{postID} [get]
func (app *application) getPostHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	post := app.getPostFromContext(r.Context())

	comments, err := app.store.Comments.GetByPostID(ctx, post.ID)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}
	post.Comments = comments

	if err := app.jsonResponse(w, http.StatusOK, post); err != nil {
		app.internalServerError(w, r, err)
		return
	}

}

type updatePostPayload struct {
	Title   *string `json:"title" validate:"omitempty,max=100"`
	Content *string `json:"content" validate:"omitempty,max=1000"`
}

// updatePostHandler godoc
//
//	@Summary	Update a post
//	@Tags		posts
//	@Accept		json
//	@Produce	json
//	@Param		postID	path		int					true	"Post ID"
//	@Param		payload	body		updatePostPayload	true	"Update payload"
//	@Success	200		{object}	modal.Post
//	@Failure	400		{object}	error
//	@Failure	404		{object}	error
//	@Failure	409		{object}	error
//	@Failure	500		{object}	error
//	@Router		/posts/{postID} [patch]
func (app *application) updatePostHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	post := app.getPostFromContext(ctx)

	var payload updatePostPayload

	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	if payload.Title != nil {
		post.Title = *payload.Title
	}

	if payload.Content != nil {
		post.Content = *payload.Content
	}

	if err := app.store.Posts.UpdatePost(ctx, post); err != nil {
		switch {
		case errors.Is(err, store.ErrConflict):
			app.conflictResponse(w, r, err)
		default:
			app.internalServerError(w, r, err)
		}
		return
	}

	if err := app.jsonResponse(w, http.StatusOK, post); err != nil {
		app.internalServerError(w, r, err)
		return
	}
}

// deletePostHandler godoc
//
//	@Summary	Delete a post
//	@Tags		posts
//	@Param		postID	path	int	true	"Post ID"
//	@Success	204
//	@Failure	404	{object}	error
//	@Failure	500	{object}	error
//	@Router		/posts/{postID} [delete]
func (app *application) deletePostHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idParam := chi.URLParam(r, "postID")
	id, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}

	err = app.store.Posts.DeleteById(ctx, id)

	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			app.notFoundResponse(w, r, err)
		default:
			app.internalServerError(w, r, err)
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// getFeedHandler godoc
//
//	@Summary	Get paginated user feed
//	@Tags		feed
//	@Produce	json
//	@Param		limit	query		int		false	"Number of posts (1-20)"		default(20)
//	@Param		offset	query		int		false	"Offset"						default(0)
//	@Param		sort	query		string	false	"Sort order (asc or desc)"		default(desc)
//	@Param		tags	query		string	false	"Comma-separated list of tags"
//	@Param		search	query		string	false	"Search in title and content"
//	@Param		since	query		string	false	"From date (YYYY-MM-DD HH:MM:SS)"
//	@Param		until	query		string	false	"Until date (YYYY-MM-DD HH:MM:SS)"
//	@Success	200		{array}		modal.PostWithMetadata
//	@Failure	400		{object}	error
//	@Failure	500		{object}	error
//	@Router		/posts/feed [get]
func (app *application) getFeedHandler(w http.ResponseWriter, r *http.Request) {
	fq := store.PaginatedFeedQuery{
		Limit:  20,
		Offset: 0,
		Sort:   "desc",
	}

	fq, err := fq.Parse(r)

	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	if err := Validate.Struct(fq); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	userID := int64(2) // TODO: auth tokenden al userID'yi

	ctx := r.Context()

	posts, err := app.store.Posts.GetFeed(ctx, userID, fq)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}

	if err := app.jsonResponse(w, http.StatusOK, posts); err != nil {
		app.internalServerError(w, r, err)
	}
}

func (app *application) getPostMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		idParam := chi.URLParam(r, "postID")
		id, err := strconv.ParseInt(idParam, 10, 64)
		if err != nil {
			app.internalServerError(w, r, err)
			return
		}

		post, err := app.store.Posts.GetById(ctx, id)

		if err != nil {
			switch {
			case errors.Is(err, store.ErrNotFound):
				app.notFoundResponse(w, r, err)
			default:
				app.internalServerError(w, r, err)
			}
			return
		}

		ctx = context.WithValue(ctx, "post", post)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (app *application) getPostFromContext(ctx context.Context) *modal.Post {
	return ctx.Value("post").(*modal.Post)
}
