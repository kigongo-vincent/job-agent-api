// Package documentdrivecopies saves a document into a "Njia" folder in the
// user's Google Drive.
package documentdrivecopies

import (
	"errors"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/handlers/documents"
	"app/models"
	"app/services"
	"app/support/apierror"
	"app/support/google"
)

var errNoDrive = apierror.New(http.StatusConflict, "grant_missing", "Connect Google Drive in Settings → Connections first.")

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if !user.GoogleGrants.V.Drive {
		return web.Fail(errNoDrive)
	}
	document, err := documents.Find(r, user, r.PathValue("document"))
	if err != nil {
		return web.Fail(err)
	}
	data, err := services.From(r).Files.Get(r, document.Path)
	if err != nil {
		return web.Fail(err)
	}

	file, err := saveToFolder(r, user, document, data)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &document, db.Values{"drive_file_id": file.ID, "drive_link": file.WebViewLink}); err != nil {
		return web.Fail(err)
	}

	return web.Created(document)
}

// saveToFolder uploads into the user's Njia folder, making it again if they
// deleted it.
func saveToFolder(r *web.Request, user *models.User, document models.Document, data []byte) (google.DriveFile, error) {
	for attempt := 0; ; attempt++ {
		folder, err := folderOf(r, user, attempt > 0)
		if err != nil {
			return google.DriveFile{}, err
		}
		file, err := google.SaveToDrive(r, user, folder, document.FileName, document.Mime, data)
		if errors.Is(err, google.ErrNotFound) && attempt == 0 {
			continue
		}

		return file, err
	}
}

func folderOf(r *web.Request, user *models.User, fresh bool) (string, error) {
	if user.DriveFolderID != nil && !fresh {
		return *user.DriveFolderID, nil
	}
	folder, err := google.CreateDriveFolder(r, user, "Njia")
	if err != nil {
		return "", err
	}

	return folder.ID, model.Update(r, user, db.Values{"drive_folder_id": folder.ID})
}
