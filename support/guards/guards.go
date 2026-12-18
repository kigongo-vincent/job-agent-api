// Package guards holds route middleware for who may use the API.
package guards

import (
	"net/http"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/support/apierror"
)

var (
	ErrSuspended = apierror.New(http.StatusForbidden, "account_suspended", "This account is suspended. Contact support if you think that's a mistake.")
	errNotAdmin  = apierror.New(http.StatusForbidden, "forbidden", "Only admins can do that.")
)

// Active signs out suspended users and records when each user was last seen.
type Active struct{}

func (Active) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return next(r)
	}
	if user.IsSuspended() {
		if err := auth.Logout(r); err != nil {
			r.Report(err)
		}
		return web.Fail(ErrSuspended)
	}

	// One write every few minutes is plenty for "last seen".
	now := date.Now(r)
	if user.LastSeenAt == nil || now.Sub(*user.LastSeenAt) > 5*time.Minute {
		if err := model.Update(r, user, db.Values{"last_seen_at": now}); err != nil {
			r.Report(err)
		}
	}

	return next(r)
}

// Admin lets only admins through.
type Admin struct{}

func (Admin) Handle(r *web.Request, next web.Next) *web.Response {
	if user := models.CurrentUser(r); user == nil || !user.IsAdmin() {
		return web.Fail(errNotAdmin)
	}

	return next(r)
}
