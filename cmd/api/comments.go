package main

import (
	"math/rand"
	"net/http"

	"github.com/dogukanaytekin/social/internal/modal"
)

type CreateCommentPayload struct {
	Content string `json:"content" validate:"required,max=1000"`
}

// createCommentHandler godoc
//
//	@Summary	Create a comment on a post
//	@Tags		comments
//	@Accept		json
//	@Produce	json
//	@Param		postID	path		int						true	"Post ID"
//	@Param		payload	body		CreateCommentPayload	true	"Comment payload"
//	@Success	201		{object}	modal.Comment
//	@Failure	400		{object}	error
//	@Failure	404		{object}	error
//	@Failure	500		{object}	error
//	@Router		/posts/{postID} [post]
func (app *application) createCommentHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	post := app.getPostFromContext(ctx)

	var payload CreateCommentPayload

	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	comment := &modal.Comment{
		PostID:  post.ID,
		UserID:  rand.Int63n(50-1+1) + 1, // TODO: auth tokenden geleni al.
		Content: payload.Content,
	}

	if err := app.store.Comments.Create(ctx, comment); err != nil {
		app.internalServerError(w, r, err)
		return
	}

	if err := app.jsonResponse(w, http.StatusCreated, comment); err != nil {
		app.internalServerError(w, r, err)
		return
	}

}
