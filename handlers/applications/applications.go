// Package applications is the pipeline board: every application and where it stands.
package applications

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support/apierror"
)

type NewApplication struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Company     string  `json:"company"`
	CompanyLogo *string `json:"companyLogo"`
	Stage       string  `json:"stage"`
	Detail      *string `json:"detail"`
	Channel     string  `json:"channel"`
}

func (f *NewApplication) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ID, rule.Max(26)),
		rule.Field(&f.Title, rule.Required, rule.Max(255)),
		rule.Field(&f.Company, rule.Required, rule.Max(255)),
		rule.Field(&f.CompanyLogo, rule.Max(2048)),
		rule.Field(&f.Stage, rule.Required, rule.In(models.Stages...)),
		rule.Field(&f.Detail, rule.Max(255)),
		rule.Field(&f.Channel, rule.In("", "email", "form", "ats", "manual")),
	)
}

type Move struct {
	Stage  string  `json:"stage"`
	Detail *string `json:"detail"`
}

func (f *Move) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Stage, rule.Required, rule.In(models.Stages...)),
		rule.Field(&f.Detail, rule.Max(255)),
	)
}

type Clear struct {
	Stage string `json:"stage"`
}

func (f *Clear) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Stage, rule.In("", "closed")))
}

// listed is an application on the board. Ease is what sending a draft takes, as
// actions.Ease says.
type listed struct {
	models.Application
	Ease string `json:"ease,omitempty"`
}

func Index(r *web.Request) *web.Response {
	applications, err := model.Query[models.Application]().
		WhereEq("user_id", models.CurrentUser(r).ID).
		Latest("updated_at").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	list := make([]listed, len(applications))
	for i, a := range applications {
		list[i] = listed{Application: a}
		if a.Stage == "draft" && a.Channel != "manual" && a.Draft != nil {
			address := ""
			if a.Draft.V.ApplyURL != nil {
				address = *a.Draft.V.ApplyURL
			}
			list[i].Ease = actions.Ease(a.Draft.V.Channel, a.Draft.V.By, address)
		}
	}

	return web.JSON(list)
}

// Store adds an application made outside the agent. Sending back a deleted
// application's id restores it, which is how the board undoes a delete.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewApplication]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)

	application := models.Application{
		ID:          form.ID,
		UserID:      user.ID,
		Title:       form.Title,
		Company:     form.Company,
		CompanyLogo: form.CompanyLogo,
		Stage:       form.Stage,
		Detail:      form.Detail,
		Channel:     "manual",
		UpdatedBy:   "user",
	}
	if form.ID == "" {
		application.Detail = new("Added by you")
	} else if form.Channel != "" {
		application.Channel = form.Channel
	}
	if application.ID != "" {
		taken, err := model.Query[models.Application]().WhereEq("id", application.ID).Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if taken {
			application.ID = ""
		}
	}
	stamp(&application, form.Stage, date.Now(r))
	if err := model.Create(r, &application); err != nil {
		return web.Fail(err)
	}

	return web.Created(application)
}

// Update moves an application to another column, recording when it got there for insights.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Move]()
	if err != nil {
		return web.Fail(err)
	}
	application, err := Find(r, models.CurrentUser(r), r.PathValue("application"))
	if err != nil {
		return web.Fail(err)
	}

	// model.Update writes only what differs from the loaded row, so stamp a copy...
	stamped := application
	stamp(&stamped, form.Stage, date.Now(r))
	values := db.Values{
		"stage":          form.Stage,
		"detail":         form.Detail,
		"updated_by":     "user",
		"submitted_at":   stamped.SubmittedAt,
		"responded_at":   stamped.RespondedAt,
		"interviewed_at": stamped.InterviewedAt,
		"offered_at":     stamped.OfferedAt,
	}
	if form.Stage != "draft" {
		values["missing"] = 0
	} else {
		// Moving it back cancels a queued send; the job checks the stage too.
		values["send_at"] = nil
	}
	if err := model.Update(r, &application, values); err != nil {
		return web.Fail(err)
	}

	return web.JSON(application)
}

func Destroy(r *web.Request) *web.Response {
	application, err := Find(r, models.CurrentUser(r), r.PathValue("application"))
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &application); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// DestroyMany clears the board: closed applications with ?stage=closed, or everything.
func DestroyMany(r *web.Request) *web.Response {
	form, err := r.Query[Clear]()
	if err != nil {
		return web.Fail(err)
	}

	query := model.Query[models.Application]().WhereEq("user_id", models.CurrentUser(r).ID)
	if form.Stage != "" {
		query = query.WhereEq("stage", form.Stage)
	}
	if _, err := query.Delete(r); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// Find returns the user's application with id. Another user's application is a 404.
func Find(ctx context.Context, user *models.User, id string) (models.Application, error) {
	application, err := model.Query[models.Application]().WhereEq("user_id", user.ID).WhereEq("id", id).First(ctx)
	if db.IsNotFound(err) {
		return application, apierror.ErrNotFound
	}

	return application, err
}

// stamp records the first time an application reaches each stage. A later stage
// implies the earlier ones, so a reply logged straight from "draft" still counts as sent.
func stamp(application *models.Application, stage string, now time.Time) {
	reached := func(at **time.Time, from string) {
		if *at == nil && atOrAfter(stage, from) {
			*at = &now
		}
	}
	reached(&application.SubmittedAt, "submitted")
	reached(&application.RespondedAt, "responded")
	reached(&application.InterviewedAt, "interview")
	reached(&application.OfferedAt, "offer")
}

func atOrAfter(stage, from string) bool {
	order := map[string]int{"draft": 0, "submitted": 1, "responded": 2, "interview": 3, "offer": 4}
	at, ok := order[stage]

	return ok && at >= order[from]
}
