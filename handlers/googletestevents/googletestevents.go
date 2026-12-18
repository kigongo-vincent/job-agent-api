// Package googletestevents puts a test invite on the user's Google Calendar.
package googletestevents

import (
	"net/http"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/support/apierror"
	"app/support/google"
)

var errNoCalendarGrant = apierror.New(http.StatusConflict, "grant_missing", "Turn on “Calendar” first.")

type TestEvent struct {
	// Invite is another address to invite, so the user can see the email
	// invite arrive. The user is always on the event.
	Invite *string `json:"invite" transform:"lowercase"`
	// StartsAt defaults to the next full hour.
	StartsAt *time.Time `json:"startsAt"`
}

func (f *TestEvent) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Invite, rule.Email, rule.Max(255)))
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[TestEvent]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if !user.GoogleGrants.V.Calendar {
		return web.Fail(errNoCalendarGrant)
	}

	start := date.Now(r).Truncate(time.Hour).Add(time.Hour)
	if form.StartsAt != nil {
		start = *form.StartsAt
	}
	attendees := []string{user.Email}
	if form.Invite != nil && !slices.Contains(attendees, *form.Invite) {
		attendees = append(attendees, *form.Invite)
	}

	link, err := google.CreateEvent(r, user, google.Event{
		Title:       "Njia test interview",
		Description: "A test event from Njia. Interviews the agent finds will appear on your calendar like this. You can delete it.",
		Start:       start,
		End:         start.Add(30 * time.Minute),
		Attendees:   attendees,
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Created(map[string]any{"link": link, "startsAt": start, "attendees": attendees})
}
