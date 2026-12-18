package google

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/httpclient"

	"app/models"
)

// DriveFile describes a file in the user's Google Drive.
type DriveFile struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	MimeType    string `json:"mimeType"`
	Size        string `json:"size"`
	WebViewLink string `json:"webViewLink"`
}

// Bytes is the file's size, or 0 for Google Docs, which have none until exported.
func (f DriveFile) Bytes() int64 {
	n, _ := strconv.ParseInt(f.Size, 10, 64)

	return n
}

const driveAPI = "https://www.googleapis.com/drive/v3/files"

// exports maps Google's own document types to the file each is saved as.
var exports = map[string]struct{ mime, ext string }{
	"application/vnd.google-apps.document":     {"application/pdf", "pdf"},
	"application/vnd.google-apps.presentation": {"application/pdf", "pdf"},
	"application/vnd.google-apps.spreadsheet":  {"application/pdf", "pdf"},
}

// FindDriveFile reads a file's details. With the drive.file scope Njia only
// sees files the user picked in the Google Picker or that Njia created.
func FindDriveFile(ctx context.Context, user *models.User, id string) (DriveFile, error) {
	return call[DriveFile](ctx, user, http.MethodGet, driveAPI+"/"+url.PathEscape(id)+"?fields=id,name,mimeType,size,webViewLink&supportsAllDrives=true", nil)
}

// DownloadDriveFile returns a file's contents, with Google Docs exported as
// PDF, and the name, MIME type and extension to store it under.
func DownloadDriveFile(ctx context.Context, user *models.User, f DriveFile) (data []byte, name, mime, ext string, err error) {
	name, mime, ext = f.Name, f.MimeType, strings.TrimPrefix(strings.ToLower(extOf(f.Name)), ".")
	endpoint := driveAPI + "/" + url.PathEscape(f.ID) + "?alt=media&supportsAllDrives=true"
	if export, ok := exports[f.MimeType]; ok {
		endpoint = driveAPI + "/" + url.PathEscape(f.ID) + "/export?mimeType=" + url.QueryEscape(export.mime)
		mime, ext = export.mime, export.ext
		name = strings.TrimSuffix(name, extOf(name)) + "." + export.ext
	} else if strings.HasPrefix(f.MimeType, "application/vnd.google-apps.") {
		return nil, "", "", "", errUnsupportedDrive
	}

	res, err := do(ctx, user, http.MethodGet, endpoint, func(c *httpclient.Client) *httpclient.Client { return c })
	if err != nil {
		return nil, "", "", "", err
	}

	return res.Body, name, mime, ext, nil
}

var errUnsupportedDrive = errors.New("google: drive item can't be downloaded as a file")

// IsUnsupportedDrive reports whether err means the picked item is a folder,
// form or other Google type that isn't a document.
func IsUnsupportedDrive(err error) bool { return errors.Is(err, errUnsupportedDrive) }

// SaveToDrive uploads a file into folderID and returns the new file.
func SaveToDrive(ctx context.Context, user *models.User, folderID, name, mime string, data []byte) (DriveFile, error) {
	boundary := "njia-" + rand.Text()
	meta, _ := json.Marshal(map[string]any{"name": name, "parents": []string{folderID}})

	var body bytes.Buffer
	fmt.Fprintf(&body, "--%s\r\nContent-Type: application/json; charset=UTF-8\r\n\r\n%s\r\n", boundary, meta)
	fmt.Fprintf(&body, "--%s\r\nContent-Type: %s\r\n\r\n", boundary, mime)
	body.Write(data)
	fmt.Fprintf(&body, "\r\n--%s--\r\n", boundary)

	return send[DriveFile](ctx, user, http.MethodPost, "https://www.googleapis.com/upload/drive/v3/files?uploadType=multipart&fields=id,name,mimeType,size,webViewLink", func(c *httpclient.Client) *httpclient.Client {
		return c.Body(body.Bytes(), "multipart/related; boundary="+boundary)
	})
}

// CreateDriveFolder makes a folder at the top of the user's Drive.
func CreateDriveFolder(ctx context.Context, user *models.User, name string) (DriveFile, error) {
	return call[DriveFile](ctx, user, http.MethodPost, driveAPI+"?fields=id,name,mimeType,webViewLink", map[string]string{
		"name": name, "mimeType": "application/vnd.google-apps.folder",
	})
}

func extOf(name string) string {
	if i := strings.LastIndex(name, "."); i > 0 {
		return name[i:]
	}

	return ""
}
