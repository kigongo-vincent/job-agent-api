package actions

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/formfill"
)

var (
	// neverKept are numbers and secrets not worth the risk of storing.
	neverKept = regexp.MustCompile(`(?i)password|passcode|captcha|(verification|security|confirmation|one.time) code|\botp\b|national id|\bnin\b|\btin\b|\bssn\b|social security|passport (number|no\b)|card number|\bcvv\b|account number|\biban\b`)

	// tellUs are phrases whose "us" isn't about the employer.
	tellUs = regexp.MustCompile(`(?i)\b(tell|let|give|show|send|help|allow) us\b`)
	// aboutThem are questions whose answer belongs to one employer.
	aboutThem = regexp.MustCompile(`(?i)\b(us|our|here)\b|this (company|organi[sz]ation|employer|team)\b`)
	// aboutTheJob are the open questions that are about one job.
	aboutTheJob = regexp.MustCompile(`(?i)\bwhy\b|this (role|job|position|vacancy|opportunity)|interest|motivat|excit|cover letter|anything else|additional information`)

	// contactDetail is how to reach the user, which the AI has no use for.
	contactDetail = regexp.MustCompile(`(?i)@|\bphone|mobile|whatsapp|\+?\d[\d ()-]{8,}\d`)

	// fillers are words that don't change what a question asks.
	fillers = map[string]bool{}
)

func init() {
	for w := range strings.FieldsSeq("what whats is are your you the a an please do does did will would can could of to in on for at and or tell us let know enter provide select choose state specify indicate kindly optional required profile url link have") {
		fillers[w] = true
	}
}

// questionKey is the same for a question asked in slightly different words:
// "What is your notice period?" and "Notice period".
func questionKey(label string) string {
	words := strings.FieldsFunc(strings.ToLower(strings.ReplaceAll(label, "'", "")), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	words = slices.DeleteFunc(words, func(w string) bool { return fillers[w] })
	slices.Sort(words)

	return strings.Join(slices.Compact(words), " ")
}

func sameQuestion(a, b string) bool {
	if strings.EqualFold(a, b) {
		return true
	}
	key := questionKey(a)

	return key != "" && key == questionKey(b)
}

// reusable reports whether an answer given to one employer also suits others.
func reusable(q models.DraftQuestion, company string) bool {
	label := tellUs.ReplaceAllString(q.Label, "")
	company = strings.ToLower(strings.TrimSpace(company))
	names := func(text string) bool { return company != "" && strings.Contains(strings.ToLower(text), company) }
	if aboutThem.MatchString(label) || names(label) {
		return false
	}

	return q.Kind != "long" || !aboutTheJob.MatchString(label) && !names(q.Answer)
}

// RememberAnswers keeps what was on an employer's form when the user sent it,
// so no later form asks them the same. Sending it made every answer theirs,
// whoever wrote it. What the profile already says isn't kept again.
func RememberAnswers(ctx context.Context, user *models.User, id string, fields []formfill.Field, ownWords bool) error {
	by := ""
	if WantsOwnWords(formfill.Page{Fields: fields, OwnWords: ownWords}) {
		// Njia writes nothing there, so the words are the user's.
		by = "user"
	}
	workspace, err := WorkspaceOf(ctx, user)
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		application, err := model.Query[models.Application]().WhereEq("user_id", user.ID).WhereEq("id", id).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if application.Draft == nil {
			return nil
		}
		posting, err := postingOf(ctx, &application)
		if err != nil {
			return err
		}
		me := applicant{user: user, resume: workspace.ResumeOr(user), answers: workspace.AnswersOr(), application: &application, posting: posting, today: date.Now(ctx)}
		draft := cloneDraft(application.Draft.V)
		changed := false
		for _, f := range fields {
			value := strings.TrimSpace(f.Value)
			if value == "" || f.Label == "" || f.Kind == "file" || f.Kind == "password" || neverKept.MatchString(f.Label) || neverReused(models.DraftQuestion{Label: f.Label}) || strings.EqualFold(me.answer(f), value) {
				continue
			}
			if f.Kind == "tick" {
				value = "Yes"
			}
			at := slices.IndexFunc(draft.Questions, func(q models.DraftQuestion) bool { return strings.EqualFold(q.Label, f.Label) })
			if at < 0 {
				q := questionFor(f)
				q.Answer, q.By = value, by
				draft.Questions = append(draft.Questions, q)
				changed = true
				continue
			}
			q := &draft.Questions[at]
			if len(q.Options) > 0 {
				if one := pick(q.Options, value); one != "" {
					value = one
				} else if len(pickMany(q.Options, value)) == 0 {
					continue
				}
			}
			changed = changed || q.Answer != value || q.By != by
			q.Answer, q.By = value, by
		}
		if !changed {
			return nil
		}
		// Only the answers: the application may have been marked as sent already.
		if _, err := db.Table("applications").WhereEq("id", application.ID).Update(ctx, db.Values{"draft": db.NewJSON(draft)}); err != nil {
			return fmt.Errorf("keeping the answers of %s: %w", application.ID, err)
		}

		return nil
	})
}
