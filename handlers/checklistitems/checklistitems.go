package checklistitems

import (
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/handlers/prep"
	"app/models"
	"app/support/apierror"
)

type Tick struct {
	Done bool `json:"done"`
}

// Update ticks or unticks one item on an interview's checklist.
func Update(r *web.Request) *web.Response {
	form, err := r.Bind[Tick]()
	if err != nil {
		return web.Fail(err)
	}

	interview, err := model.Query[models.Interview]().
		WhereEq("user_id", models.CurrentUser(r).ID).
		WhereEq("id", r.PathValue("interview")).
		First(r)
	if db.IsNotFound(err) {
		return web.Fail(apierror.ErrNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}

	checklist := slices.Clone(interview.Checklist.V)
	at := slices.IndexFunc(checklist, func(item models.ChecklistItem) bool { return item.ID == r.PathValue("item") })
	if at < 0 {
		return web.Fail(apierror.ErrNotFound)
	}
	checklist[at].Done = form.Done
	if err := model.Update(r, &interview, db.Values{"checklist": db.NewJSON(checklist)}); err != nil {
		return web.Fail(err)
	}

	return prep.Respond(r)
}
