package actions

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// StartApplication holds a new application as a draft with everything the
// posting asks for, filled from the user's documents and past answers.
func StartApplication(ctx context.Context, user *models.User, match models.JobMatch) (*models.Application, error) {
	posting := match.JobPosting
	company := posting.Company
	activity := StartActivity(ctx, user.ID, models.ActivityDraft, fmt.Sprintf("Preparing your application to %s", company.Name), "Reading the "+posting.Title+" posting")

	draft := models.Draft{
		Channel:   applicationChannel(posting.Channel),
		Questions: slices.Clone(posting.Questions.V),
		Documents: []models.DraftDocument{},
	}
	if draft.Channel != "email" {
		draft.ApplyURL = posting.ApplyURL
	}
	if draft.Questions == nil {
		draft.Questions = []models.DraftQuestion{}
	}

	required := posting.Documents.V
	if len(required) == 0 {
		required = []models.RequiredDocument{{Kind: "cv", Label: "CV", Required: true}}
	}
	for i, doc := range required {
		draft.Documents = append(draft.Documents, models.DraftDocument{ID: fmt.Sprintf("d%d", i+1), Kind: doc.Kind, Label: doc.Label, Required: doc.Required})
	}
	// Every application carries a cover letter, whether or not the job asks.
	if !slices.ContainsFunc(draft.Documents, isCoverLetter) {
		draft.Documents = append(draft.Documents, models.DraftDocument{ID: fmt.Sprintf("d%d", len(draft.Documents)+1), Kind: "cover_letter", Label: "Cover letter"})
	}

	activity.Step(fmt.Sprintf("It asks for %s and %s", plural(len(draft.Documents), "document"), plural(len(draft.Questions), "question")))
	if posting.Channel == "email" {
		activity.Step("Writing the email to " + deref(posting.ApplyEmail))
		subject := fmt.Sprintf("Application: %s · %s", posting.Title, user.Name)
		message := fmt.Sprintf("Hello %s team,\n\nI'd like to apply for the %s role. My CV and cover letter are attached, and I'd be glad to talk whenever suits you.\n\nKind regards,\n%s", company.Name, posting.Title, user.Name)
		draft.To, draft.Subject, draft.Message = posting.ApplyEmail, &subject, &message
	}

	if len(draft.Questions) > 0 {
		activity.Step("Looking for answers you've given before")
	}
	if err := reuseAnswers(ctx, user, &draft); err != nil {
		activity.Fail("Couldn't load your earlier answers")
		return nil, err
	}
	activity.Step("Attaching your documents")

	application := models.Application{
		UserID:       user.ID,
		JobPostingID: &posting.ID,
		Title:        posting.Title,
		Company:      company.Name,
		CompanyLogo:  company.Logo,
		Stage:        "draft",
		Channel:      draft.Channel,
		Draft:        new(db.NewJSON(draft)),
		UpdatedBy:    "system",
	}
	if err := RefreshDraft(ctx, user, &application); err != nil {
		activity.Fail("Couldn't attach your documents")
		return nil, err
	}
	if err := model.Create(ctx, &application); err != nil {
		activity.Fail("Couldn't save the application")
		return nil, err
	}
	activity.For(application.ID)
	activity.Step("Adding your cover letter")
	if err := EnsureCoverLetter(ctx, user, &application); err != nil {
		slog.WarnContext(ctx, "The formal cover letter wasn't attached.", "application", application.ID, "error", err)
	}
	if application.Missing > 0 {
		activity.Done("Needs you: " + deref(application.Needs))
	} else {
		activity.Done(*application.Needs)
	}

	return &application, nil
}

func isCoverLetter(d models.DraftDocument) bool { return d.Kind == "cover_letter" }

func hasCoverLetter(draft models.Draft) bool {
	return slices.ContainsFunc(draft.Documents, func(d models.DraftDocument) bool { return isCoverLetter(d) && d.DocID != nil })
}

// EnsureCoverLetter gives an application that has no letter the formal
// template, filled in from the user's profile.
func EnsureCoverLetter(ctx context.Context, user *models.User, application *models.Application) error {
	if application.Draft == nil || hasCoverLetter(application.Draft.V) {
		return nil
	}
	resume, err := resumeOf(ctx, user)
	if err != nil {
		return err
	}
	posting, err := postingOf(ctx, application)
	if err != nil {
		return err
	}

	return SaveCoverLetter(ctx, user, application, templateLetter(resume, application, posting, "formal"), "template", "formal", "system")
}

// RefreshDraft attaches the user's auto-attach documents to empty slots, then
// recounts what's still missing. It changes the application but doesn't save it.
func RefreshDraft(ctx context.Context, user *models.User, application *models.Application) error {
	if application.Draft == nil {
		return nil
	}

	documents, err := model.Query[models.Document]().
		WhereEq("user_id", user.ID).
		WhereNull("deleted_at").
		Latest().
		Get(ctx)
	if err != nil {
		return fmt.Errorf("loading documents for draft %s: %w", application.ID, err)
	}

	draft := &application.Draft.V
	for i := range draft.Documents {
		slot := &draft.Documents[i]
		if slot.DocID != nil && !slices.ContainsFunc(documents, func(d models.Document) bool { return d.ID == *slot.DocID }) {
			slot.DocID = nil
		}
		if slot.DocID == nil {
			at := slices.IndexFunc(documents, func(d models.Document) bool { return d.Kind == slot.Kind && d.AutoAttach && !d.Hidden })
			if at >= 0 {
				slot.DocID = &documents[at].ID
			}
		}
	}

	unanswered := 0
	for _, question := range draft.Questions {
		if question.Required && strings.TrimSpace(question.Answer) == "" {
			unanswered++
		}
	}
	var absent []string
	for _, slot := range draft.Documents {
		if slot.Required && slot.DocID == nil {
			absent = append(absent, slot.Label)
		}
	}

	application.Missing = unanswered + len(absent)
	needs := "Ready to send"
	if draft.Channel != "email" {
		needs = "Finish on their site"
	}
	var parts []string
	if unanswered > 0 {
		parts = append(parts, plural(unanswered, "question"))
	}
	if len(absent) > 0 {
		parts = append(parts, strings.Join(absent, ", "))
	}
	if len(parts) > 0 {
		needs = strings.Join(parts, " · ")
	}
	application.Needs = &needs
	draft.Reason = draftReason(draft.Channel, unanswered, absent)

	return nil
}

// ApplyDraftUpdate writes the user's answers, document choices, and message
// into the draft and saves it. The changes are made on a copy, because
// model.Update writes only what differs from the loaded row.
func ApplyDraftUpdate(ctx context.Context, user *models.User, application *models.Application, answers map[string]string, documents map[string]*string, message *string) error {
	draft := cloneDraft(application.Draft.V)
	for i := range draft.Questions {
		if answer, ok := answers[draft.Questions[i].ID]; ok {
			draft.Questions[i].Answer = answer
		}
	}
	for i := range draft.Documents {
		if docID, ok := documents[draft.Documents[i].ID]; ok {
			draft.Documents[i].DocID = docID
		}
	}
	if draft.Channel == "email" && message != nil {
		draft.Message = message
	}

	changed := *application
	changed.Draft = new(db.NewJSON(draft))
	if err := RefreshDraft(ctx, user, &changed); err != nil {
		return err
	}

	return model.Update(ctx, application, db.Values{
		"draft":      db.NewJSON(changed.Draft.V),
		"missing":    changed.Missing,
		"needs":      changed.Needs,
		"updated_by": "user",
		"updated_at": date.Now(ctx),
	})
}

func cloneDraft(draft models.Draft) models.Draft {
	draft.Questions = slices.Clone(draft.Questions)
	draft.Documents = slices.Clone(draft.Documents)

	return draft
}

// reuseAnswers fills questions the user already answered on earlier
// applications, so they never type the same answer twice.
func reuseAnswers(ctx context.Context, user *models.User, draft *models.Draft) error {
	if len(draft.Questions) == 0 {
		return nil
	}

	earlier, err := model.Query[models.Application]().
		WhereEq("user_id", user.ID).
		WhereNotNull("draft").
		Latest("updated_at").
		Limit(50).
		Get(ctx)
	if err != nil {
		return fmt.Errorf("loading earlier answers: %w", err)
	}

	for i := range draft.Questions {
		question := &draft.Questions[i]
		for _, application := range earlier {
			at := slices.IndexFunc(application.Draft.V.Questions, func(q models.DraftQuestion) bool {
				return q.Answer != "" && (q.ID == question.ID || strings.EqualFold(q.Label, question.Label))
			})
			if at >= 0 {
				question.Answer = application.Draft.V.Questions[at].Answer
				break
			}
		}
	}

	return nil
}

func draftReason(channel string, unanswered int, absent []string) string {
	switch {
	case unanswered > 0 && len(absent) > 0:
		return fmt.Sprintf("The application asks %s your profile doesn't cover, plus %s you haven't added.", plural(unanswered, "thing"), strings.Join(absent, ", "))
	case unanswered > 0:
		return fmt.Sprintf("The application asks %s your profile doesn't cover.", plural(unanswered, "thing"))
	case len(absent) > 0:
		return fmt.Sprintf("The job asks for %s, which you haven't added.", strings.Join(absent, ", "))
	}

	if channel != "email" {
		return "This employer only takes applications on their own site, so Njia can't send it for you. Your documents are ready to use there."
	}

	return "Everything's ready. Review it, then send."
}

func applicationChannel(postingChannel string) string {
	if postingChannel == "email" || postingChannel == "form" || postingChannel == "ats" {
		return postingChannel
	}

	return "form"
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return fmt.Sprintf("%d %ss", n, noun)
}

// RefreshDrafts reattaches documents and recounts what's missing on every one
// of the user's drafts. Run it whenever their documents change, so a draft
// that waited on a file picks it up.
func RefreshDrafts(ctx context.Context, user *models.User) error {
	drafts, err := model.Query[models.Application]().WhereEq("user_id", user.ID).WhereEq("stage", "draft").WhereNotNull("draft").Get(ctx)
	if err != nil {
		return fmt.Errorf("loading drafts: %w", err)
	}
	for i := range drafts {
		application := &drafts[i]
		if err := RefreshDraft(ctx, user, application); err != nil {
			return err
		}
		if _, err := db.Table("applications").WhereEq("id", application.ID).Update(ctx, db.Values{
			"draft": *application.Draft, "missing": application.Missing, "needs": application.Needs,
		}); err != nil {
			return fmt.Errorf("saving draft %s: %w", application.ID, err)
		}
	}

	return nil
}
