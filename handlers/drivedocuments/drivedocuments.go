// Package drivedocuments imports files people pick in Google Drive into their
// documents.
package drivedocuments

import (
	"fmt"
	"net/http"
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
	"app/support/apierror"
	"app/support/google"
)

const maxBytes = 10 * 1024 * 1024

var (
	errNoDrive     = apierror.New(http.StatusConflict, "grant_missing", "Connect Google Drive in Settings → Connections first.")
	errUnsupported = apierror.New(http.StatusUnprocessableEntity, "unsupported_file", "Pick a PDF, Word document, image, or Google Doc.")
	errTooBig      = apierror.New(http.StatusUnprocessableEntity, "file_too_big", "That file is over 10 MB.")
	allowed        = []string{"pdf", "doc", "docx", "png", "jpg", "jpeg"}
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
	if !user.GoogleGrants.V.Drive {
		return web.Fail(errNoDrive)
	}

	imported := []models.Document{}
	for _, id := range form.FileIDs {
		file, err := google.FindDriveFile(r, user, id)
		if err != nil {
			return web.Fail(err)
		}
		if file.Bytes() > maxBytes {
			return web.Fail(errTooBig)
		}
		data, name, mime, ext, err := google.DownloadDriveFile(r, user, file)
		if google.IsUnsupportedDrive(err) {
			return web.Fail(errUnsupported)
		}
		if err != nil {
			return web.Fail(err)
		}
		if !slices.Contains(allowed, ext) {
			return web.Fail(errUnsupported)
		}
		if len(data) > maxBytes {
			return web.Fail(errTooBig)
		}

		stored, err := services.From(r).Files.PutBytes(r, fmt.Sprintf("documents/%d", user.ID), ext, data)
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
			Label:       strings.TrimSpace(strings.TrimSuffix(name, path.Ext(name))),
			FileName:    name,
			Mime:        mime,
			SizeBytes:   int64(len(data)),
			Path:        stored,
			AutoAttach:  true,
			DriveFileID: &file.ID,
			DriveLink:   &file.WebViewLink,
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
