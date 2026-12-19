// Package writingimprovements rewrites parts of a profile with AI. Nothing is
// saved: the user decides whether to keep the new text.
package writingimprovements

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Draft is the profile as it stands in the form, saved or not.
type Draft struct {
	Part       string              `json:"part"`
	Headline   string              `json:"headline"`
	Summary    string              `json:"summary"`
	Skills     []models.Skill      `json:"skills"`
	Experience []models.Experience `json:"experience"`
}

func (f *Draft) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Part, rule.Required, rule.In("summary", "highlights")),
		rule.Field(&f.Headline, rule.Max(255)),
		rule.Field(&f.Summary, rule.Max(5000)),
		rule.Field(&f.Skills, rule.Max(100)),
		rule.Field(&f.Experience, rule.Max(50)),
	)
}

type Improved struct {
	Summary    string   `json:"summary"`
	Highlights []string `json:"highlights"`
}

// Store improves the summary, or the bullet points of the first job sent.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Draft]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	improved := Improved{Highlights: []string{}}
	if form.Part == "summary" {
		improved.Summary, err = actions.ImproveSummary(r, user, models.Resume{Headline: form.Headline, Summary: form.Summary, Skills: form.Skills, Experience: form.Experience})
	} else if len(form.Experience) == 0 {
		err = actions.ErrNothingToImprove
	} else {
		improved.Highlights, err = actions.ImproveHighlights(r, user, form.Experience[0])
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(improved)
}
