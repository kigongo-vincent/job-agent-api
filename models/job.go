package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Company is an employer, shared by every user's job list.
type Company struct {
	model.Model
	ID           string    `json:"id" db:",ulid"`
	Name         string    `json:"name"`
	Logo         *string   `json:"logo"`
	Tagline      string    `json:"tagline" db:",default"`
	About        string    `json:"about" db:",default"`
	Industry     string    `json:"industry" db:",default"`
	Size         string    `json:"size" db:",default"`
	Founded      *int      `json:"founded"`
	Headquarters string    `json:"headquarters" db:",default"`
	Website      *string   `json:"website"`
	Verified     bool      `json:"verified" db:",default"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// JobPosting is an opening found by the scraper, shared by every user.
type JobPosting struct {
	model.Model
	ID               string                      `json:"id" db:",ulid"`
	CompanyID        string                      `json:"company_id"`
	Title            string                      `json:"title"`
	Location         string                      `json:"location"`
	WorkMode         string                      `json:"work_mode"`
	Salary           *string                     `json:"salary"`
	Source           string                      `json:"source"`
	ExternalID       *string                     `json:"-"`
	Channel          string                      `json:"channel"`
	ApplyEmail       *string                     `json:"-"`
	ApplyURL         *string                     `json:"-"`
	PostedAt         time.Time                   `json:"posted_at"`
	Deadline         *time.Time                  `json:"deadline"`
	Summary          string                      `json:"summary"`
	Responsibilities db.JSON[[]string]           `json:"responsibilities"`
	Requirements     db.JSON[[]string]           `json:"requirements"`
	Benefits         db.JSON[[]string]           `json:"benefits"`
	Skills           db.JSON[[]string]           `json:"skills"`
	Flags            db.JSON[[]string]           `json:"flags"`
	Questions        db.JSON[[]DraftQuestion]    `json:"-"`
	Documents        db.JSON[[]RequiredDocument] `json:"-"`
	CreatedAt        time.Time                   `json:"created_at"`
	UpdatedAt        time.Time                   `json:"updated_at"`

	Company *Company `json:"company,omitzero" model:"belongs_to"`
}

// RequiredDocument is a kind of document a posting asks applicants for.
type RequiredDocument struct {
	Kind     string `json:"kind"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
}

// JobMatch is how well one posting fits one user, and what they did with it.
type JobMatch struct {
	model.Model
	ID           string            `json:"id" db:",ulid"`
	UserID       int64             `json:"-"`
	JobPostingID string            `json:"job_posting_id"`
	Score        int               `json:"score"`
	Matched      db.JSON[[]string] `json:"matched"`
	Missing      db.JSON[[]string] `json:"missing"`
	Rationale    string            `json:"rationale"`
	State        string            `json:"state" db:",default"`
	Feedback     *string           `json:"feedback"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`

	JobPosting *JobPosting `json:"job_posting,omitzero" model:"belongs_to"`
}
