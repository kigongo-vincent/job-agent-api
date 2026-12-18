// Package documents manages the files the agent attaches to applications.
package documents

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
	"app/support/apierror"
)

type Upload struct {
	File    *web.Upload `json:"file"`
	Kind    string      `json:"kind"`
	Library string      `json:"library"`
}

func (f *Upload) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, rule.Required, rule.File, rule.Mimes("pdf", "doc", "docx", "png", "jpg", "jpeg"), rule.Max(10*1024)),
		rule.Field(&f.Kind, rule.Required, rule.In(models.DocumentKinds...)),
		rule.Field(&f.Library, rule.In("", "true", "false")),
	)
}

type Change struct {
	Label      *string `json:"label"`
	AutoAttach *bool   `json:"autoAttach"`
	Kind       *string `json:"kind"`
}

func (f *Change) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Label, rule.Max(255)),
		rule.Field(&f.Kind, rule.In(models.DocumentKinds...)),
	)
}

// Index lists the library, with the share of current matches asking for each kind.
func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	items, err := model.Query[models.Document]().
		WhereEq("user_id", user.ID).
		WhereNull("deleted_at").
		WhereEq("hidden", false).
		Latest().
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	demand, err := demandOf(r, user)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"items": items, "demand": demand})
}

// Store keeps an upload. A new CV, cover letter, or ID replaces the old one,
// which stays restorable. library=false keeps a one-off upload out of the library.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Upload]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	inLibrary := form.Library != "false"

	stored, err := services.From(r).Files.Put(r, fmt.Sprintf("documents/%d", user.ID), form.File)
	if err != nil {
		return web.Fail(err)
	}

	if inLibrary && slices.Contains(models.SingleDocumentKinds, form.Kind) {
		if err := Retire(r, user, form.Kind, ""); err != nil {
			return web.Fail(err)
		}
	}

	name := form.File.Name
	label := strings.Join(strings.FieldsFunc(strings.TrimSuffix(name, path.Ext(name)), func(c rune) bool { return c == '_' || c == '-' }), " ")
	document := models.Document{
		UserID:     user.ID,
		Kind:       form.Kind,
		Label:      label,
		FileName:   name,
		Mime:       form.File.ContentType(),
		SizeBytes:  form.File.Size,
		Path:       stored,
		AutoAttach: inLibrary,
		Hidden:     !inLibrary,
	}
	if err := model.Create(r, &document); err != nil {
		return web.Fail(err)
	}
	if err := actions.RefreshDrafts(r, models.CurrentUser(r)); err != nil {
		return web.Fail(err)
	}

	return web.Created(document)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Change]()
	if err != nil {
		return web.Fail(err)
	}
	document, err := Find(r, models.CurrentUser(r), r.PathValue("document"))
	if err != nil {
		return web.Fail(err)
	}

	values := db.Values{}
	if form.Label != nil {
		values["label"] = strings.TrimSpace(*form.Label)
	}
	if form.AutoAttach != nil {
		values["auto_attach"] = *form.AutoAttach
	}
	if form.Kind != nil {
		values["kind"] = *form.Kind
	}
	if len(values) > 0 {
		if err := model.Update(r, &document, values); err != nil {
			return web.Fail(err)
		}
		if err := actions.RefreshDrafts(r, models.CurrentUser(r)); err != nil {
			return web.Fail(err)
		}
	}

	return web.JSON(document)
}

// Destroy moves the document to the bin, where it can be restored. The file stays on disk.
func Destroy(r *web.Request) *web.Response {
	document, err := Find(r, models.CurrentUser(r), r.PathValue("document"))
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &document, db.Values{"deleted_at": date.Now(r)}); err != nil {
		return web.Fail(err)
	}
	if err := actions.RefreshDrafts(r, models.CurrentUser(r)); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// Find returns the user's document with id, deleted or not. Another user's document is a 404.
func Find(ctx context.Context, user *models.User, id string) (models.Document, error) {
	document, err := model.Query[models.Document]().WhereEq("user_id", user.ID).WhereEq("id", id).First(ctx)
	if db.IsNotFound(err) {
		return document, apierror.ErrNotFound
	}

	return document, err
}

// Retire bins the user's live library document of kind, except the one with keep's ID.
func Retire(ctx context.Context, user *models.User, kind, keep string) error {
	_, err := model.Query[models.Document]().
		WhereEq("user_id", user.ID).
		WhereEq("kind", kind).
		WhereEq("hidden", false).
		WhereNull("deleted_at").
		WhereNe("id", keep).
		Update(ctx, db.Values{"deleted_at": date.Now(ctx)})

	return err
}

// demandOf is the share of the user's live matches whose posting asks for each kind.
func demandOf(ctx context.Context, user *models.User) (map[string]float64, error) {
	matches, err := model.Query[models.JobMatch]().
		With("job_posting").
		WhereEq("user_id", user.ID).
		WhereNe("state", "skipped").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	demand := map[string]float64{}
	if len(matches) == 0 {
		return demand, nil
	}
	counts := map[string]int{}
	for _, match := range matches {
		asked := []string{"cv"}
		for _, doc := range match.JobPosting.Documents.V {
			asked = append(asked, doc.Kind)
		}
		slices.Sort(asked)
		for _, kind := range slices.Compact(asked) {
			counts[kind]++
		}
	}
	for kind, n := range counts {
		demand[kind] = float64(n) / float64(len(matches))
	}

	return demand, nil
}
