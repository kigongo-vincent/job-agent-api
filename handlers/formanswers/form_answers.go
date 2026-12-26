// Package formanswers answers an employer's form that the user has open in
// their own browser. The user checks it and sends it themselves.
package formanswers

import (
	"net/http"
	"slices"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/applications"
	"app/models"
	"app/support/apierror"
	"app/support/formfill"
)

type Form struct {
	URL      string           `json:"url"`
	Title    string           `json:"title"`
	Heading  string           `json:"heading"`
	Fields   []formfill.Field `json:"fields"`
	Next     string           `json:"next"`
	Submit   string           `json:"submit"`
	Password bool             `json:"password"`
	// Auto asks for a draft of the questions left with the user, who checks it.
	Auto bool `json:"auto"`
	// OwnWords says an earlier look at this form found that it bans AI.
	OwnWords bool `json:"ownWords"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.URL, rule.Required, rule.Max(4000)),
		rule.Field(&f.Title, rule.Max(1000)),
		rule.Field(&f.Heading, rule.Max(1000)),
		rule.Field(&f.Fields, rule.Max(200)),
	)
}

type answers struct {
	Answers []formfill.Answer `json:"answers"`
	// Left are the required questions only the user can answer.
	Left []string `json:"left"`
	// OwnWords is true when the form bans AI, so none was used.
	OwnWords bool `json:"ownWords"`
	// Yours are the ids of the required questions Njia mustn't ask about in
	// the chat, such as a private number or a promise.
	Yours []string `json:"yours"`
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	application, err := applications.Find(r, user, r.PathValue("application"))
	if err != nil {
		return web.Fail(err)
	}
	if application.Stage != "draft" || actions.FormAddress(&application) == "" {
		return web.Fail(actions.ErrFormUnavailable)
	}
	if form.Auto {
		return auto(r, user, &application, form)
	}
	page := formfill.Page{URL: form.URL, Title: form.Title, Heading: form.Heading, Fields: form.Fields, Next: form.Next, Submit: form.Submit, Password: form.Password, OwnWords: form.OwnWords}
	page.OwnWords = actions.WantsOwnWords(page)
	if reason := formfill.Unfillable(page); reason != "" {
		return web.Fail(apierror.New(http.StatusUnprocessableEntity, "not_fillable", reason))
	}
	// What's already on the page is the user's own, so leave it.
	page.Fields = slices.DeleteFunc(page.Fields, func(f formfill.Field) bool { return f.Value != "" })
	if err := actions.RefreshDraft(r, user, &application); err != nil {
		return web.Fail(err)
	}
	found, err := actions.AnswerForm(r, user, &application, page)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.KeepFormAnswers(r, user, application.ID, found.Questions); err != nil {
		return web.Fail(err)
	}

	out := answers{Answers: append([]formfill.Answer{}, found.Answers...), Left: []string{}, OwnWords: page.OwnWords, Yours: actions.OnlyTheirs(page)}
	for _, q := range found.Questions {
		if q.Required && q.Answer == "" {
			out.Left = append(out.Left, q.Label)
		}
	}
	for _, f := range page.Fields {
		if f.Kind == "file" && f.Required && !slices.ContainsFunc(found.Answers, func(a formfill.Answer) bool { return a.ID == f.ID }) {
			out.Left = append(out.Left, f.Label)
		}
	}

	return web.JSON(out)
}

// auto drafts what was left with the user. It isn't kept: until they've checked
// it, it isn't their answer.
func auto(r *web.Request, user *models.User, application *models.Application, form Form) *web.Response {
	if !formfill.Fillable(form.URL) || form.Password {
		return web.Fail(actions.ErrFormUnavailable)
	}
	fields := slices.DeleteFunc(form.Fields, func(f formfill.Field) bool { return f.Value != "" })
	found, err := actions.AutoForm(r, user, application, formfill.Page{URL: form.URL, Heading: form.Heading, Fields: fields, OwnWords: form.OwnWords})
	if err != nil {
		return web.Fail(err)
	}
	out := answers{Answers: append([]formfill.Answer{}, found.Answers...), Left: []string{}, Yours: []string{}}
	for _, q := range found.Questions {
		out.Left = append(out.Left, q.Label)
	}

	return web.JSON(out)
}
