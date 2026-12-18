// Package agentactivity streams what the agent is doing for the signed-in
// user as server-sent events.
package agentactivity

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

const (
	poll = time.Second
	// The queue worker writes activities from another process, so a row can
	// commit slightly after a later timestamp was read. Re-reading a short
	// overlap and skipping what was already sent catches those.
	overlap = 3 * time.Second
	recent  = 30 * time.Minute
)

// Index lists the user's recent activities, newest first.
func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	activities, err := model.Query[models.AgentActivity]().
		WhereEq("user_id", user.ID).
		OrderByDesc("updated_at").
		Limit(30).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(activities)
}

// Stream sends a "snapshot" of recent activities, then an "activity" event
// each time one starts, takes a step or finishes.
func Stream(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	return web.StreamEvents(func(send func(web.Event) error) error {
		since := date.Now(r).Add(-recent)
		initial, err := model.Query[models.AgentActivity]().
			WhereEq("user_id", user.ID).
			WhereGt("updated_at", since).
			OrderBy("updated_at").
			Get(r)
		if err != nil {
			return err
		}
		sent := map[string]time.Time{}
		cursor := since
		for _, a := range initial {
			sent[a.ID], cursor = a.UpdatedAt, a.UpdatedAt
		}
		if initial == nil {
			initial = []models.AgentActivity{}
		}
		if err := send(web.Event{Name: "snapshot", Data: initial}); err != nil {
			return err
		}

		ticker := time.NewTicker(poll)
		defer ticker.Stop()
		for {
			select {
			case <-r.Done():
				return nil
			case <-ticker.C:
			}
			changed, err := model.Query[models.AgentActivity]().
				WhereEq("user_id", user.ID).
				WhereGt("updated_at", cursor.Add(-overlap)).
				OrderBy("updated_at").
				Get(r)
			if err != nil {
				return err
			}
			for _, a := range changed {
				if at, ok := sent[a.ID]; ok && !a.UpdatedAt.After(at) {
					continue
				}
				if err := send(web.Event{Name: "activity", Data: a}); err != nil {
					return err
				}
				sent[a.ID] = a.UpdatedAt
				if a.UpdatedAt.After(cursor) {
					cursor = a.UpdatedAt
				}
			}
			for id, at := range sent {
				if at.Before(cursor.Add(-2 * overlap)) {
					delete(sent, id)
				}
			}
		}
	})
}
