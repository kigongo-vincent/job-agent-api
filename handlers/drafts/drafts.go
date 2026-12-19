// Package drafts shows and fills in what a held application still needs.
package drafts

import (
	"context"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/applications"
	"app/models"
	"app/support/apierror"
)

type Changes struct {
	Answers   map[string]string  `json:"answers"`
	Documents map[string]*string `json:"documents"`
	Message   *string            `json:"message"`
}

func (f *Changes) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Answers, rule.Max(100), rule.Each(rule.Max(5000))),
		rule.Field(&f.Documents, rule.Max(50)),
		rule.Field(&f.Message, rule.Max(20000)),
	)
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	application, err := applications.Find(r, user, r.PathValue("application"))
	if err != nil {
		return web.Fail(err)
	}
	if application.Draft == nil {
		return web.Fail(apierror.ErrNotFound)
	}
	if err := actions.RefreshDraft(r, user, &application); err != nil {
		return web.Fail(err)
	}

	return web.JSON(draftOf(r, application))
}

func Update(r *web.Request) *web.Response {
	application, err := Fill(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(draftOf(r, application))
}

// Fill writes the request's answers, documents, and message into the application's draft and saves it.
func Fill(r *web.Request) (models.Application, error) {
	form, err := r.Validate[Changes]()
	if err != nil {
		return models.Application{}, err
	}
	user := models.CurrentUser(r)

	application, err := applications.Find(r, user, r.PathValue("application"))
	if err != nil {
		return application, err
	}
	if application.Draft == nil {
		return application, apierror.ErrNotFound
	}
	if err := ownsDocuments(r, user, form.Documents); err != nil {
		return application, err
	}

	return application, actions.ApplyDraftUpdate(r, user, &application, form.Answers, form.Documents, form.Message)
}

// ownsDocuments refuses document IDs that aren't the user's, so a draft can't attach someone else's file.
func ownsDocuments(r *web.Request, user *models.User, documents map[string]*string) error {
	var ids []string
	for _, id := range documents {
		if id != nil {
			ids = append(ids, *id)
		}
	}
	if len(ids) == 0 {
		return nil
	}

	owned, err := model.Query[models.Document]().WhereEq("user_id", user.ID).WhereIn("id", ids).Count(r)
	if err != nil {
		return err
	}
	if int(owned) != len(ids) {
		return &web.InputError{Fields: validation.Errors{{Field: "documents", Messages: []string{"Choose documents from your own library."}}}}
	}

	return nil
}

// Of is the draft as the web app reads it.
func Of(ctx context.Context, application models.Application) models.Draft {
	return draftOf(ctx, application)
}

func draftOf(ctx context.Context, application models.Application) models.Draft {
	draft := application.Draft.V
	draft.ApplicationID = application.ID
	draft.CanFill = actions.CanFillForms(ctx) && actions.FormAddress(&application) != ""
	if draft.CanFill && draft.Form == nil && application.Missing == 0 {
		draft.Reason = "They take applications on their own web form. Njia can read it, show you the answers, then send it."
	}

	return draft
}
