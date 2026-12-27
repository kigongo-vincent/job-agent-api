package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Stages are the board's columns, in order.
var Stages = []string{"draft", "submitted", "responded", "interview", "offer", "closed"}

// Application is one job the user applied to, or is about to.
type Application struct {
	model.Model
	ID             string          `json:"id" db:",ulid"`
	UserID         int64           `json:"-"`
	JobPostingID   *string         `json:"-"`
	Title          string          `json:"title"`
	Company        string          `json:"company"`
	CompanyLogo    *string         `json:"companyLogo"`
	Stage          string          `json:"stage"`
	Detail         *string         `json:"detail"`
	Channel        string          `json:"channel"`
	Missing        int             `json:"missing" db:",default"`
	Needs          *string         `json:"needs"`
	Draft          *db.JSON[Draft] `json:"-"`
	UpdatedBy      string          `json:"updatedBy" db:",default"`
	SentTo         *string         `json:"-"`
	GmailMessageID *string         `json:"-"`
	GmailThreadID  *string         `json:"-"`
	SyncedAt       *time.Time      `json:"-"`
	// SendAt is when a queued email application goes out from Gmail; nil
	// once it's sent, or for applications that aren't emailed.
	SendAt        *time.Time `json:"sendsAt"`
	SubmittedAt   *time.Time `json:"-"`
	RespondedAt   *time.Time `json:"-"`
	InterviewedAt *time.Time `json:"-"`
	OfferedAt     *time.Time `json:"-"`
	CreatedAt     time.Time  `json:"-"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

// Draft is everything an application still needs before it can be sent.
type Draft struct {
	ApplicationID string          `json:"applicationId"`
	Reason        string          `json:"reason"`
	Channel       string          `json:"channel"`
	To            *string         `json:"to"`
	Subject       *string         `json:"subject"`
	Message       *string         `json:"message"`
	Questions     []DraftQuestion `json:"questions"`
	Documents     []DraftDocument `json:"documents"`
	// ApplyURL is the employer's own page, for jobs that can't be emailed.
	ApplyURL *string `json:"applyUrl,omitempty"`
	// By is how the employer wants it: email, site, hand, or empty if unknown.
	// Email on a draft that isn't an email means their page has the address.
	By string `json:"by,omitempty"`
	// Instructions is what the advert says about applying.
	Instructions string `json:"instructions,omitempty"`
	// CoverLetter is the letter Njia wrote for this job, if the user asked.
	CoverLetter *CoverLetter `json:"coverLetter,omitempty"`
	// Form is how far Njia got with the employer's web form, nil if it hasn't
	// opened it.
	Form *FormFill `json:"form,omitempty"`
	// CanFill is worked out when the draft is shown: Njia can open their form.
	CanFill bool `json:"canFill,omitempty"`
}

// The states of a web form. Reading and filling can be started again after a
// crash; sending can't, because the application may have gone.
const (
	FormReading  = "reading"
	FormNeedsYou = "needs_you"
	FormReady    = "ready"
	FormFilling  = "filling"
	FormSending  = "sending"
	FormSent     = "sent"
	FormUnsure   = "unsure"
	FormBlocked  = "blocked"
	FormFailed   = "failed"
)

// FormFill is an application going through the employer's own web form.
type FormFill struct {
	Status string `json:"status"`
	// Reason says why it stopped, for the user.
	Reason string `json:"reason,omitempty"`
	// URL is the page the form is on.
	URL string    `json:"url,omitempty"`
	At  time.Time `json:"at"`
	// Filled is what went into the form from the profile.
	Filled []FormAnswer `json:"filled,omitempty"`
	// PictureID is the document holding a picture of the page at the end.
	PictureID *string `json:"pictureId,omitempty"`
}

type FormAnswer struct {
	Label  string `json:"label"`
	Answer string `json:"answer"`
}

// CoverLetter is a generated letter: its text, and the PDF made from it,
// which is attached like any other document.
type CoverLetter struct {
	Text string `json:"text"`
	// Source is ai, template, or edited once the user changes the text.
	Source      string    `json:"source"`
	Tone        string    `json:"tone"`
	DocID       string    `json:"docId"`
	FileName    string    `json:"fileName"`
	GeneratedAt time.Time `json:"generatedAt"`
}

// DraftQuestion is a question on the employer's form that the profile doesn't answer.
type DraftQuestion struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Hint     string   `json:"hint,omitempty"`
	Kind     string   `json:"kind"`
	Options  []string `json:"options,omitempty"`
	Required bool     `json:"required"`
	Answer   string   `json:"answer"`
	// By is ai when AI wrote the answer and the user hasn't changed it, and user
	// when they surely wrote it themselves: on a form that bans AI.
	By string `json:"by,omitempty"`
}

// DraftDocument is a document the job asks for; DocID is the user's file chosen for it.
type DraftDocument struct {
	ID       string  `json:"id"`
	Kind     string  `json:"kind"`
	Label    string  `json:"label"`
	Required bool    `json:"required"`
	DocID    *string `json:"docId"`
}
