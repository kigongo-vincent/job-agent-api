package actions

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/support/apierror"
	"app/support/formfill"
)

var (
	ErrFormUnavailable = apierror.New(http.StatusConflict, "form_unavailable", "Njia can't fill in this one. Finish it on their site.")
	ErrFormBusy        = apierror.New(http.StatusConflict, "form_busy", "Njia is already working on this form.")
	ErrFormMaybeSent   = apierror.New(http.StatusConflict, "form_maybe_sent", "This may have been sent already. Check with the employer before applying again.")
)

// formStuck is how long after it started a form is taken to have died.
const formStuck = 15 * time.Minute

// CanFillForms reports whether a browser is set up.
func CanFillForms(ctx context.Context) bool { return services.From(ctx).Browser != nil }

// FormAddress is the page with the employer's web form, or empty when they
// want applications another way.
func FormAddress(application *models.Application) string {
	if application.Draft == nil || application.Draft.V.Channel == "email" || application.Channel == "manual" {
		return ""
	}
	draft := application.Draft.V
	if draft.By == "hand" || draft.By == "email" {
		return ""
	}

	return deref(draft.ApplyURL)
}

// FormOpen says why a form can't be started now, or nil if it can.
func FormOpen(ctx context.Context, application *models.Application) error {
	if !CanFillForms(ctx) || application.Stage != "draft" || FormAddress(application) == "" {
		return ErrFormUnavailable
	}

	return FormFree(ctx, application)
}

// FormFree says whether a form is being worked on, or may have been sent
// already. Nil means neither.
func FormFree(ctx context.Context, application *models.Application) error {
	form := application.Draft.V.Form
	if form == nil {
		return nil
	}
	switch form.Status {
	case models.FormReading, models.FormFilling:
		if date.Now(ctx).Sub(form.At) < formStuck {
			return ErrFormBusy
		}
	case models.FormSending, models.FormSent, models.FormUnsure:
		return ErrFormMaybeSent
	}

	return nil
}

// ChangeForm rewrites an application's draft as it is now, so nothing the user
// changed meanwhile is lost. change may refuse with an error, and may return
// more columns to save with it.
func ChangeForm(ctx context.Context, user *models.User, id string, change func(ctx context.Context, application *models.Application, draft *models.Draft) (db.Values, error)) (*models.Application, error) {
	var changed models.Application
	err := db.Transaction(ctx, func(ctx context.Context) error {
		application, err := model.Query[models.Application]().WhereEq("user_id", user.ID).WhereEq("id", id).LockForUpdate().First(ctx)
		if db.IsNotFound(err) {
			return formfill.ErrStop
		}
		if err != nil {
			return err
		}
		if application.Draft == nil {
			return formfill.ErrStop
		}
		draft := cloneDraft(application.Draft.V)
		if draft.Form != nil {
			draft.Form = new(*draft.Form)
		} else {
			draft.Form = &models.FormFill{}
		}
		more, err := change(ctx, &application, &draft)
		if err != nil {
			return err
		}
		draft.Form.At = date.Now(ctx)
		changed = application
		changed.Draft = new(db.NewJSON(draft))
		if err := RefreshDraft(ctx, user, &changed); err != nil {
			return err
		}
		values := db.Values{"draft": *changed.Draft, "missing": changed.Missing, "needs": changed.Needs, "updated_at": date.Now(ctx)}
		for column, value := range more {
			values[column] = value
		}
		_, err = db.Table("applications").WhereEq("id", id).Update(ctx, values)

		return err
	})

	return &changed, err
}

// MergeForm adds what a page asked to the draft, keeping the answers it has.
func MergeForm(draft *models.Draft, found FormAnswers) {
	for _, q := range found.Questions {
		at := slices.IndexFunc(draft.Questions, func(have models.DraftQuestion) bool { return have.ID == q.ID })
		switch {
		case at < 0:
			draft.Questions = append(draft.Questions, q)
		case draft.Questions[at].Answer == "":
			draft.Questions[at] = q
		}
	}
	for _, d := range found.Documents {
		if !slices.ContainsFunc(draft.Documents, func(have models.DraftDocument) bool { return have.ID == d.ID }) {
			draft.Documents = append(draft.Documents, d)
		}
	}
	for _, f := range found.Filled {
		at := slices.IndexFunc(draft.Form.Filled, func(have models.FormAnswer) bool { return have.Label == f.Label })
		if at < 0 {
			draft.Form.Filled = append(slices.Clone(draft.Form.Filled), f)
		}
	}
}

// KeepPicture stores what the employer's page looked like at the end.
func KeepPicture(ctx context.Context, user *models.User, application *models.Application, picture []byte) (*string, error) {
	if len(picture) == 0 {
		return nil, nil
	}
	path, err := services.From(ctx).Files.PutBytes(ctx, fmt.Sprintf("documents/%d", user.ID), "jpg", picture)
	if err != nil {
		return nil, err
	}
	document := models.Document{
		UserID: user.ID, Kind: "other", Label: "Their site after applying to " + application.Company, FileName: "Application – " + cmp.Or(application.Company, "employer") + ".jpg",
		Mime: "image/jpeg", SizeBytes: int64(len(picture)), Path: path, Hidden: true,
	}
	if err := model.Create(ctx, &document); err != nil {
		return nil, err
	}

	return &document.ID, nil
}
