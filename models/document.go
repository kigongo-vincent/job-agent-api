package models

import (
	"time"

	"go.laravel.com/model"
)

// DocumentKinds are the kinds of file the agent can attach to applications.
var DocumentKinds = []string{"cv", "cover_letter", "certificate", "transcript", "id", "reference", "professional", "portfolio", "other"}

// SingleDocumentKinds keep one live file each: a new upload replaces the old one.
var SingleDocumentKinds = []string{"cv", "cover_letter", "id"}

// Document is a file the user uploaded. A hidden document was a one-off upload
// for a single application, kept out of the library.
type Document struct {
	model.Model
	ID          string     `json:"id" db:",ulid"`
	UserID      int64      `json:"-"`
	Kind        string     `json:"kind"`
	Label       string     `json:"label"`
	FileName    string     `json:"fileName"`
	Mime        string     `json:"mime"`
	SizeBytes   int64      `json:"sizeBytes"`
	Path        string     `json:"-"`
	AutoAttach  bool       `json:"autoAttach"`
	Hidden      bool       `json:"-"`
	DriveFileID *string    `json:"-"`
	DriveLink   *string    `json:"driveLink"`
	CreatedAt   time.Time  `json:"uploadedAt"`
	UpdatedAt   time.Time  `json:"-"`
	DeletedAt   *time.Time `json:"-"`
}
