package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/dogukanaytekin/social/internal/modal"
	"github.com/dogukanaytekin/social/internal/store"
	"github.com/go-chi/chi/v5"
)

// getUserHandler godoc
//
//	@Summary	Get a user by ID
//	@Tags		users
//	@Produce	json
//	@Param		userID	path		int	true	"User ID"
//	@Success	200		{object}	modal.User
//	@Failure	404		{object}	error
//	@Failure	500		{object}	error
//	@Router		/users/{userID} [get]
func (app *application) getUserHandler(w http.ResponseWriter, r *http.Request) {
	user := app.getUserFromContext(r)

	if err := app.jsonResponse(w, http.StatusOK, user); err != nil {
		app.internalServerError(w, r, err)
		return
	}
}

// users/42/follow -> geldiğinde url'den alınan takip edilen kişinin Id'si olacak
// takip eden auth tokenden geliyor olacak. başlarken middlewaredan dolayı takip edilen user var ctx'de
// followUserHandler godoc
//
//	@Summary	Follow a user
//	@Tags		users
//	@Param		userID	path	int	true	"User ID to follow"
//	@Success	204
//	@Failure	400	{object}	error
//	@Failure	409	{object}	error
//	@Failure	500	{object}	error
//	@Router		/users/{userID}/follow [put]
func (app *application) followUserHandler(w http.ResponseWriter, r *http.Request) {
	followee := app.getUserFromContext(r)

	followerID := int64(2) // TODO: auth tokenden alacak şekilde değiştirilecek.

	ctx := r.Context()

	if followerID == followee.ID {
		app.badRequestResponse(w, r, fmt.Errorf("follower and followee IDs can't be the same"))
		return
	}

	if err := app.store.Users.Follow(ctx, followerID, followee.ID); err != nil {
		switch {
		case errors.Is(err, store.ErrConflict):
			app.conflictResponse(w, r, err)
		default:
			app.internalServerError(w, r, err)
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// unfollowUserHandler godoc
//
//	@Summary	Unfollow a user
//	@Tags		users
//	@Param		userID	path	int	true	"User ID to unfollow"
//	@Success	204
//	@Failure	400	{object}	error
//	@Failure	404	{object}	error
//	@Failure	500	{object}	error
//	@Router		/users/{userID}/follow [delete]
func (app *application) unfollowUserHandler(w http.ResponseWriter, r *http.Request) {
	followee := app.getUserFromContext(r)

	followerID := int64(2) // TODO: auth tokenden alacak şekilde değiştirilecek.

	ctx := r.Context()

	if followerID == followee.ID {
		app.badRequestResponse(w, r, fmt.Errorf("follower and followee IDs can't be the same"))
		return
	}

	if err := app.store.Users.UnFollow(ctx, followerID, followee.ID); err != nil {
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

func (app *application) putUserContextMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, err := strconv.ParseInt(chi.URLParam(r, "userID"), 10, 64)
		if err != nil {
			app.badRequestResponse(w, r, err)
			return
		}

		ctx := r.Context()

		user, err := app.store.Users.GetById(ctx, userID)
		if err != nil {
			switch {
			case errors.Is(err, store.ErrNotFound):
				app.notFoundResponse(w, r, err)
			default:
				app.internalServerError(w, r, err)
			}
			return
		}

		ctx = context.WithValue(ctx, "user", *user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (app *application) getUserFromContext(r *http.Request) modal.User {
	return r.Context().Value("user").(modal.User)
}
