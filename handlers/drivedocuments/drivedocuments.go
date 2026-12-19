// Package drivedocuments imports files people pick in Google Drive into their
// documents.
package drivedocuments

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/documents"
	"app/models"
	"app/services"
)

type Import struct {
	FileIDs []string `json:"fileIds"`
	Kind    string   `json:"kind"`
}

func (f *Import) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.FileIDs, rule.Required, rule.Max(10), rule.Each(rule.Required, rule.Max(200))),
		rule.Field(&f.Kind, rule.Required, rule.In(models.DocumentKinds...)),
	)
}

// Store copies each picked file into Njia, so applications can attach it even
// if it later moves in Drive. The copy remembers where it came from.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Import]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)

	imported := []models.Document{}
	for _, id := range form.FileIDs {
		file, err := actions.DownloadFromDrive(r, user, id, form.Kind)
		if err != nil {
			return web.Fail(err)
		}

		stored, err := services.From(r).Files.PutBytes(r, fmt.Sprintf("documents/%d", user.ID), file.Ext, file.Data)
		if err != nil {
			return web.Fail(err)
		}
		if slices.Contains(models.SingleDocumentKinds, form.Kind) {
			if err := documents.Retire(r, user, form.Kind, ""); err != nil {
				return web.Fail(err)
			}
		}
		document := models.Document{
			UserID:      user.ID,
			Kind:        form.Kind,
			Label:       strings.TrimSpace(strings.TrimSuffix(file.Name, path.Ext(file.Name))),
			FileName:    file.Name,
			Mime:        file.Mime,
			SizeBytes:   int64(len(file.Data)),
			Path:        stored,
			AutoAttach:  true,
			DriveFileID: &file.File.ID,
			DriveLink:   &file.File.WebViewLink,
		}
		if err := model.Create(r, &document); err != nil {
			return web.Fail(err)
		}
		imported = append(imported, document)
	}
	if err := actions.RefreshDrafts(r, models.CurrentUser(r)); err != nil {
		return web.Fail(err)
	}

	return web.Created(imported)
}
