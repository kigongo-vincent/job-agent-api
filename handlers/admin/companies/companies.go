// Package companies lets admins manage the employers jobs belong to.
package companies

import (
	"net/http"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support/apierror"
)

var errHasJobs = apierror.New(http.StatusConflict, "company_has_jobs", "Remove this company's jobs first.")

type Filters struct {
	Q string `json:"q"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Q, rule.Max(200)))
}

func Index(r *web.Request) *web.Response {
	form, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	page, err := actions.AdminCompanies(r, r.Page(50), form.Q)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(page)
}

type Employer struct {
	Name         string  `json:"name"`
	Logo         *string `json:"logo"`
	Tagline      string  `json:"tagline"`
	About        string  `json:"about"`
	Industry     string  `json:"industry"`
	Size         string  `json:"size"`
	Founded      *int    `json:"founded"`
	Headquarters string  `json:"headquarters"`
	Website      *string `json:"website"`
	Verified     bool    `json:"verified"`
}

func (f *Employer) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(200)),
		rule.Field(&f.Logo, rule.URL, rule.Max(2000)),
		rule.Field(&f.Tagline, rule.Max(200)),
		rule.Field(&f.About, rule.Max(5000)),
		rule.Field(&f.Industry, rule.Max(120)),
		rule.Field(&f.Size, rule.Max(60)),
		rule.Field(&f.Founded, rule.Between(1800, 2100)),
		rule.Field(&f.Headquarters, rule.Max(200)),
		rule.Field(&f.Website, rule.URL, rule.Max(2000)),
	)
}

func (f *Employer) fill(c *models.Company) {
	c.Name, c.Logo, c.Tagline, c.About = strings.TrimSpace(f.Name), blankNil(f.Logo), f.Tagline, f.About
	c.Industry, c.Size, c.Founded, c.Headquarters = f.Industry, f.Size, f.Founded, f.Headquarters
	c.Website, c.Verified = blankNil(f.Website), f.Verified
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Employer]()
	if err != nil {
		return web.Fail(err)
	}
	var company models.Company
	form.fill(&company)
	if err := model.Create(r, &company); err != nil {
		return web.Fail(err)
	}

	return respond(r, company.ID, 201)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Employer]()
	if err != nil {
		return web.Fail(err)
	}
	company, err := model.Query[models.Company]().WhereEq("id", r.PathValue("company")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	form.fill(&company)
	if err := model.Save(r, &company); err != nil {
		return web.Fail(err)
	}

	return respond(r, company.ID, 200)
}

// Destroy refuses while the company still has jobs, so deleting an employer
// never silently removes postings people applied to.
func Destroy(r *web.Request) *web.Response {
	company, err := model.Query[models.Company]().WhereEq("id", r.PathValue("company")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	jobs, err := model.Query[models.JobPosting]().WhereEq("company_id", company.ID).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	if jobs > 0 {
		return web.Fail(errHasJobs)
	}
	if err := model.Delete(r, &company); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func respond(r *web.Request, id string, status int) *web.Response {
	company, err := actions.AdminCompanyOf(r, id)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(company).WithStatus(status)
}

func blankNil(s *string) *string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	return &trimmed
}
