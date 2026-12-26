package actions

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/date"

	"app/models"
	"app/support/formfill"
)

// AutoAnswers suggests answers to a draft's questions, by question ID: from the
// profile, then what the user answered before, then the linked AI. Personal
// questions never go to the AI. Nothing is saved: the user checks them first.
func AutoAnswers(ctx context.Context, user *models.User, application *models.Application, ids []string) (map[string]string, error) {
	workspace, err := WorkspaceOf(ctx, user)
	if err != nil {
		return nil, err
	}
	posting, err := postingOf(ctx, application)
	if err != nil {
		return nil, err
	}
	earlier, err := earlierAnswers(ctx, user)
	if err != nil {
		return nil, err
	}
	me := applicant{user: user, resume: workspace.ResumeOr(user), answers: workspace.AnswersOr(), application: application, posting: posting, today: date.Now(ctx)}

	answers := map[string]string{}
	keep := func(f formfill.Field, value string) bool {
		var out FormAnswers
		if value == "" || !out.put(f, value) {
			return false
		}
		answers[f.ID] = out.Answers[0].Value
		if f.Kind == "tick" {
			answers[f.ID] = "Yes"
		}
		return true
	}
	var open []formfill.Field
	for _, q := range application.Draft.V.Questions {
		// What an advert asks the user to confirm is theirs alone.
		if !slices.Contains(ids, q.ID) || strings.HasPrefix(q.ID, askPrefix) {
			continue
		}
		f := fieldOf(q)
		if keep(f, me.answer(f)) || keep(f, earlier.to(q.ID, q.Label, q.Options)) || personal(f) {
			continue
		}
		open = append(open, f)
	}
	written := writeFormAnswers(ctx, me, open)
	for _, f := range open {
		keep(f, written[f.ID])
	}

	return answers, nil
}

// fieldOf is the form field a question came from.
func fieldOf(q models.DraftQuestion) formfill.Field {
	f := formfill.Field{ID: q.ID, Kind: q.Kind, Label: q.Label, Hint: q.Hint, Options: q.Options, Required: q.Required}
	if len(q.Options) == 1 && q.Options[0] == "Yes" {
		f.Kind, f.Options = "tick", nil
	}

	return f
}
