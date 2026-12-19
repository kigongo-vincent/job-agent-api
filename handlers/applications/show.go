package applications

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support/jobpost"
)

// Detail is everything about one application: where it stands, how it got
// there, what was sent and the job it's for.
type Detail struct {
	models.Application
	CreatedAt time.Time           `json:"createdAt"`
	Timeline  []Moment            `json:"timeline"`
	Job       *Job                `json:"job"`
	Email     *Email              `json:"email"`
	Questions []Answer            `json:"questions"`
	Documents []AttachedDocument  `json:"documents"`
	Cover     *models.CoverLetter `json:"coverLetter"`
	// Form is how far Njia got with the employer's web form, if they have one.
	Form    *models.FormFill `json:"form"`
	CanFill bool             `json:"canFill"`
}

type Moment struct {
	Stage string    `json:"stage"`
	Label string    `json:"label"`
	At    time.Time `json:"at"`
}

type Job struct {
	ID       string     `json:"id"`
	Location string     `json:"location"`
	WorkMode string     `json:"workMode"`
	Salary   *string    `json:"salary"`
	Source   string     `json:"source"`
	ApplyURL *string    `json:"applyUrl"`
	Deadline *time.Time `json:"deadline"`
	PostedAt time.Time  `json:"postedAt"`
	Summary  string     `json:"summary"`
	Skills   []string   `json:"skills"`
	// Sections is the whole advert; empty for jobs added by hand.
	Sections []jobpost.Section `json:"sections"`
}

type Email struct {
	To      string  `json:"to"`
	Subject string  `json:"subject"`
	Message string  `json:"message"`
	Sent    bool    `json:"sent"`
	Thread  *string `json:"threadUrl"`
}

type Answer struct {
	Label  string `json:"label"`
	Answer string `json:"answer"`
	// By is ai when AI wrote it.
	By string `json:"by,omitempty"`
}

type AttachedDocument struct {
	Label    string `json:"label"`
	Kind     string `json:"kind"`
	FileName string `json:"fileName"`
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	application, err := Find(r, user, r.PathValue("application"))
	if err != nil {
		return web.Fail(err)
	}
	d := Detail{Application: application, CreatedAt: application.CreatedAt, Questions: []Answer{}, Documents: []AttachedDocument{}}

	d.Timeline = []Moment{{Stage: "draft", Label: "Added", At: application.CreatedAt}}
	for _, m := range []struct {
		stage, label string
		at           *time.Time
	}{
		{"submitted", "Applied", application.SubmittedAt},
		{"responded", "They replied", application.RespondedAt},
		{"interview", "Interview", application.InterviewedAt},
		{"offer", "Offer", application.OfferedAt},
	} {
		if m.at != nil {
			d.Timeline = append(d.Timeline, Moment{Stage: m.stage, Label: m.label, At: *m.at})
		}
	}
	if application.Stage == "closed" {
		d.Timeline = append(d.Timeline, Moment{Stage: "closed", Label: "Closed", At: application.UpdatedAt})
	}

	if application.JobPostingID != nil {
		posting, err := model.Find[models.JobPosting](r, *application.JobPostingID)
		if err != nil && !db.IsNotFound(err) {
			return web.Fail(err)
		}
		if err == nil {
			sections, err := actions.AdvertOf(r, posting.ID)
			if err != nil {
				return web.Fail(err)
			}
			d.Job = &Job{
				ID: posting.ID, Location: posting.Location, WorkMode: posting.WorkMode, Salary: posting.Salary, Source: posting.Source,
				ApplyURL: posting.ApplyURL, Deadline: posting.Deadline, PostedAt: posting.PostedAt, Summary: posting.Summary, Sections: sections, Skills: posting.Skills.V,
			}
		}
	}

	if application.Draft != nil {
		draft := application.Draft.V
		d.Cover, d.Form = draft.CoverLetter, draft.Form
		d.CanFill = actions.FormOpen(r, &application) == nil
		for _, q := range draft.Questions {
			if q.Answer != "" {
				d.Questions = append(d.Questions, Answer{Label: q.Label, Answer: q.Answer, By: q.By})
			}
		}
		var ids []string
		for _, doc := range draft.Documents {
			if doc.DocID != nil {
				ids = append(ids, *doc.DocID)
			}
		}
		if len(ids) > 0 {
			docs, err := model.Query[models.Document]().WhereEq("user_id", user.ID).WhereIn("id", ids).Get(r)
			if err != nil {
				return web.Fail(err)
			}
			for _, slot := range draft.Documents {
				for _, doc := range docs {
					if slot.DocID != nil && *slot.DocID == doc.ID {
						d.Documents = append(d.Documents, AttachedDocument{Label: slot.Label, Kind: slot.Kind, FileName: doc.FileName})
					}
				}
			}
		}
		if application.Channel == "email" && draft.To != nil {
			email := &Email{To: *draft.To, Subject: deref(draft.Subject), Message: deref(draft.Message), Sent: application.GmailMessageID != nil}
			if application.GmailThreadID != nil {
				url := "https://mail.google.com/mail/#all/" + *application.GmailThreadID
				email.Thread = &url
			}
			d.Email = email
		}
	}

	return web.JSON(d)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}
