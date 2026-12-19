// Package jobs lets admins list, add, edit and remove job postings.
package jobs

import (
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support/fit"
)

type Filters struct {
	Q         string `json:"q"`
	Status    string `json:"status"`
	CompanyID string `json:"companyId"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Q, rule.Max(200)),
		rule.Field(&f.Status, rule.In("", "open", "closed")),
		rule.Field(&f.CompanyID, rule.Max(26)),
	)
}

func Index(r *web.Request) *web.Response {
	form, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	page, err := actions.AdminJobs(r, r.Page(20), form.Q, form.Status, form.CompanyID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(page)
}

type Posting struct {
	CompanyID        string     `json:"companyId"`
	Title            string     `json:"title"`
	Location         string     `json:"location"`
	WorkMode         string     `json:"workMode"`
	Salary           *string    `json:"salary"`
	Source           string     `json:"source"`
	Channel          string     `json:"channel"`
	ApplyEmail       *string    `json:"applyEmail" transform:"lowercase"`
	ApplyURL         *string    `json:"applyUrl"`
	Deadline         *time.Time `json:"deadline"`
	Summary          string     `json:"summary"`
	Skills           []string   `json:"skills"`
	Requirements     []string   `json:"requirements"`
	Responsibilities []string   `json:"responsibilities"`
	Benefits         []string   `json:"benefits"`
}

func (f *Posting) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CompanyID, rule.Required, rule.Exists("companies", "id")),
		rule.Field(&f.Title, rule.Required, rule.Max(200)),
		rule.Field(&f.Location, rule.Required, rule.Max(200)),
		rule.Field(&f.WorkMode, rule.Required, rule.In("onsite", "hybrid", "remote")),
		rule.Field(&f.Salary, rule.Max(120)),
		rule.Field(&f.Source, rule.Required, rule.Max(120)),
		rule.Field(&f.Channel, rule.Required, rule.In("email", "form", "ats")),
		rule.Field(&f.ApplyEmail, rule.Email, rule.Max(255)),
		rule.Field(&f.ApplyURL, rule.URL, rule.Max(2000)),
		rule.Field(&f.Summary, rule.Max(5000)),
		rule.Field(&f.Skills, rule.Max(40), rule.Each(rule.Max(60))),
		rule.Field(&f.Requirements, rule.Max(40), rule.Each(rule.Max(300))),
		rule.Field(&f.Responsibilities, rule.Max(40), rule.Each(rule.Max(300))),
		rule.Field(&f.Benefits, rule.Max(40), rule.Each(rule.Max(300))),
	)
}

func (f *Posting) values() db.Values {
	return db.Values{
		"company_id": f.CompanyID, "title": strings.TrimSpace(f.Title), "location": f.Location, "work_mode": f.WorkMode,
		"salary": blankNil(f.Salary), "source": f.Source, "channel": f.Channel,
		"apply_email": blankNil(f.ApplyEmail), "apply_url": blankNil(f.ApplyURL), "deadline": f.Deadline, "summary": f.Summary,
		"skills": db.NewJSON(clean(f.Skills)), "requirements": db.NewJSON(clean(f.Requirements)),
		"responsibilities": db.NewJSON(clean(f.Responsibilities)), "benefits": db.NewJSON(clean(f.Benefits)),
		"facts": f.facts(),
	}
}

// facts come from what the admin typed, which is also what the job page shows.
func (f *Posting) facts() *db.JSON[fit.Facts] {
	facts := db.NewJSON(fit.FromSkills(f.Title, clean(f.Skills), clean(f.Requirements)))

	return &facts
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Posting]()
	if err != nil {
		return web.Fail(err)
	}
	posting := models.JobPosting{
		CompanyID: form.CompanyID, Title: strings.TrimSpace(form.Title), Location: form.Location, WorkMode: form.WorkMode,
		Salary: blankNil(form.Salary), Source: form.Source, Channel: form.Channel,
		ApplyEmail: blankNil(form.ApplyEmail), ApplyURL: blankNil(form.ApplyURL),
		PostedAt: date.Now(r), Deadline: form.Deadline, Summary: form.Summary,
		Skills: db.NewJSON(clean(form.Skills)), Requirements: db.NewJSON(clean(form.Requirements)),
		Responsibilities: db.NewJSON(clean(form.Responsibilities)), Benefits: db.NewJSON(clean(form.Benefits)), Facts: form.facts(),
		Flags: db.NewJSON([]string{}), Questions: db.NewJSON([]models.DraftQuestion{}),
		Documents: db.NewJSON([]models.RequiredDocument{{Kind: "cv", Label: "CV", Required: true}}),
	}
	if err := model.Create(r, &posting); err != nil {
		return web.Fail(err)
	}

	return respond(r, posting, 201)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Posting]()
	if err != nil {
		return web.Fail(err)
	}
	posting, err := model.Query[models.JobPosting]().WhereEq("id", r.PathValue("job")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	rewritten := posting.Summary != form.Summary || !slices.Equal(posting.Requirements.V, clean(form.Requirements)) ||
		!slices.Equal(posting.Responsibilities.V, clean(form.Responsibilities)) || !slices.Equal(posting.Benefits.V, clean(form.Benefits))
	values := form.values()
	if rewritten || posting.Channel != form.Channel || !samePointed(posting.ApplyEmail, blankNil(form.ApplyEmail)) {
		values["how_to_apply"] = nil
	}
	if err := model.Update(r, &posting, values); err != nil {
		return web.Fail(err)
	}
	// What the admin wrote replaces the advert the crawler saved.
	if rewritten {
		if _, err := model.Query[models.JobPostingBody]().WhereEq("id", posting.ID).Delete(r); err != nil {
			return web.Fail(err)
		}
	}

	return respond(r, posting, 200)
}

func samePointed(a, b *string) bool { return a == b || a != nil && b != nil && *a == *b }

func Destroy(r *web.Request) *web.Response {
	posting, err := model.Query[models.JobPosting]().WhereEq("id", r.PathValue("job")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &posting); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// respond rescores the posting for every user, then answers with it.
func respond(r *web.Request, posting models.JobPosting, status int) *web.Response {
	if err := actions.MatchPosting(r, posting); err != nil {
		return web.Fail(err)
	}
	job, err := actions.AdminJobOf(r, posting.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(job).WithStatus(status)
}

func clean(items []string) []string {
	out := []string{}
	for _, item := range items {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func blankNil(s *string) *string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	return &trimmed
}
