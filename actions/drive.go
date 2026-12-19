package actions

import (
	"context"
	"net/http"
	"slices"

	"app/models"
	"app/support/apierror"
	"app/support/google"
)

const maxDriveBytes = 10 * 1024 * 1024

var (
	errNoDrive          = apierror.New(http.StatusConflict, "grant_missing", "Connect Google Drive in Settings → Connections first.")
	errDriveUnsupported = apierror.New(http.StatusUnprocessableEntity, "unsupported_file", "Pick a PDF, Word document, image, or Google Doc.")
	errDriveNotCV       = apierror.New(http.StatusUnprocessableEntity, "unsupported_file", "Pick a PDF, Word document, or Google Doc.")
	errDriveTooBig      = apierror.New(http.StatusUnprocessableEntity, "file_too_big", "That file is over 10 MB.")

	cvExtensions       = []string{"pdf", "doc", "docx"}
	documentExtensions = append([]string{"png", "jpg", "jpeg"}, cvExtensions...)
)

// DriveDownload is a file copied out of the user's Drive, not stored yet.
type DriveDownload struct {
	File google.DriveFile
	Data []byte
	Name string
	Mime string
	Ext  string
}

// DownloadFromDrive fetches a file the user picked, if it can serve as kind.
func DownloadFromDrive(ctx context.Context, user *models.User, id, kind string) (DriveDownload, error) {
	if !user.GoogleGrants.V.Drive {
		return DriveDownload{}, errNoDrive
	}
	file, err := google.FindDriveFile(ctx, user, id)
	if err != nil {
		return DriveDownload{}, err
	}
	if file.Bytes() > maxDriveBytes {
		return DriveDownload{}, errDriveTooBig
	}

	data, name, mime, ext, err := google.DownloadDriveFile(ctx, user, file)
	if err != nil && !google.IsUnsupportedDrive(err) {
		return DriveDownload{}, err
	}
	switch {
	case kind == "cv" && (err != nil || !slices.Contains(cvExtensions, ext)):
		return DriveDownload{}, errDriveNotCV
	case err != nil || !slices.Contains(documentExtensions, ext):
		return DriveDownload{}, errDriveUnsupported
	case len(data) > maxDriveBytes:
		return DriveDownload{}, errDriveTooBig
	}

	return DriveDownload{File: file, Data: data, Name: name, Mime: mime, Ext: ext}, nil
}
