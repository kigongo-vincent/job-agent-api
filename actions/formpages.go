package actions

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/markets"
)

// FormFile is a document the user can download to attach by hand.
type FormFile struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	FileName string `json:"fileName"`
}

// FormDetails is what an employer's form usually asks for, ready to copy.
func FormDetails(ctx context.Context, user *models.User, application *models.Application) ([]models.FormAnswer, []FormFile, error) {
	resume, err := resumeOf(ctx, user)
	if err != nil {
		return nil, nil, err
	}
	details := []models.FormAnswer{}
	add := func(label, value string) {
		if value = strings.TrimSpace(value); value != "" {
			details = append(details, models.FormAnswer{Label: label, Answer: value})
		}
	}
	country, _ := markets.Find(resume.CountryCode)
	add("Full name", cmp.Or(resume.FullName, user.Name))
	add("Email", cmp.Or(resume.Email, user.Email))
	add("Phone", resume.Phone)
	add("Location", strings.Trim(resume.City+", "+country.Name, ", "))
	for _, l := range resume.Links {
		add(cmp.Or(l.Label, "Link"), l.URL)
	}
	draft := application.Draft.V
	for _, q := range draft.Questions {
		if !strings.HasPrefix(q.ID, askPrefix) {
			add(q.Label, q.Answer)
		}
	}
	if draft.CoverLetter != nil {
		add("Cover letter", draft.CoverLetter.Text)
	}

	files := []FormFile{}
	for _, slot := range draft.Documents {
		if slot.DocID == nil {
			continue
		}
		document, err := model.Query[models.Document]().WhereEq("user_id", user.ID).WhereEq("id", *slot.DocID).First(ctx)
		if err != nil {
			return nil, nil, fmt.Errorf("loading %s: %w", slot.Label, err)
		}
		files = append(files, FormFile{ID: document.ID, Label: slot.Label, FileName: document.FileName})
	}

	return details, files, nil
}

// KeepFormAnswers adds what was answered on the employer's form to the draft,
// so the same page isn't put to the AI twice. Open questions stay out: the
// user answers those on the site.
func KeepFormAnswers(ctx context.Context, user *models.User, id string, questions []models.DraftQuestion) error {
	questions = slices.DeleteFunc(slices.Clone(questions), func(q models.DraftQuestion) bool { return q.Answer == "" })
	if len(questions) == 0 {
		return nil
	}

	return changeDraft(ctx, user, id, func(draft *models.Draft) {
		for _, q := range questions {
			at := slices.IndexFunc(draft.Questions, func(have models.DraftQuestion) bool { return have.ID == q.ID })
			switch {
			case at < 0:
				draft.Questions = append(draft.Questions, q)
			case draft.Questions[at].Answer == "":
				draft.Questions[at] = q
			}
		}
	})
}

// KeepFormAddress remembers where the employer's form is, so the job board's
// slow advert is only followed once.
func KeepFormAddress(ctx context.Context, user *models.User, id, address string) error {
	return changeDraft(ctx, user, id, func(draft *models.Draft) { draft.ApplyURL = &address })
}

// changeDraft changes a draft as it is now, so nothing the user saved
// meanwhile is lost.
func changeDraft(ctx context.Context, user *models.User, id string, change func(draft *models.Draft)) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		application, err := model.Query[models.Application]().WhereEq("user_id", user.ID).WhereEq("id", id).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if application.Draft == nil {
			return nil
		}
		draft := cloneDraft(application.Draft.V)
		change(&draft)

		return saveDraft(ctx, user, &application, draft, application.UpdatedBy)
	})
}
