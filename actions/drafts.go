package actions

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/applyby"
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

	how := howOf(posting)
	draft.By, draft.Instructions = how.By, how.Text

	required := slices.Clone(posting.Documents.V)
	for _, doc := range how.Documents {
		if !slices.ContainsFunc(required, func(r models.RequiredDocument) bool { return r.Kind == doc.Kind }) {
			required = append(required, models.RequiredDocument{Kind: doc.Kind, Label: doc.Label, Required: doc.Required})
		}
	}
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

	if posting.Channel == "email" {
		activity.Step("Writing the email to " + deref(posting.ApplyEmail))
		if err := writeEmail(ctx, user, posting, company.Name, how, &draft); err != nil {
			activity.Fail("Couldn't read your profile")
			return nil, err
		}
	}

	activity.Step(fmt.Sprintf("It asks for %s and %s", plural(len(draft.Documents), "document"), plural(len(draft.Questions), "question")))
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

// writeEmail starts the email to a posting's address, as its advert asks.
func writeEmail(ctx context.Context, user *models.User, posting *models.JobPosting, company string, how applyby.How, draft *models.Draft) error {
	resume, err := resumeOf(ctx, user)
	if err != nil {
		return err
	}
	links, absent := linksFor(how, resume)
	subject := how.SubjectFor(posting.Title, user.Name)
	message := fmt.Sprintf("Hello %s team,\n\n%s%s\n\nKind regards,\n%s", company, emailOpening(posting.Title), links, user.Name)
	draft.Questions = append(draft.Questions, askedInEmail(posting, how, absent)...)
	draft.To, draft.Subject, draft.Message = posting.ApplyEmail, &subject, &message

	return nil
}

const (
	// askPrefix starts the IDs of questions about what one advert asks for.
	// Their answers never carry over to another application.
	askPrefix = "ask-"
	askDone   = "It's in the message"
	askSend   = "Yes, send it there"
)

// linksFor writes the profile links the employer wants, and names the ones the
// user hasn't added.
func linksFor(how applyby.How, resume models.Resume) (string, []string) {
	names := map[string]string{"github": "GitHub", "linkedin": "LinkedIn", "portfolio": "Portfolio"}
	var lines, absent []string
	for _, want := range how.Links {
		at := slices.IndexFunc(resume.Links, func(l models.Link) bool {
			about := strings.ToLower(l.Label + " " + l.URL)
			return l.URL != "" && (strings.Contains(about, want) || want == "portfolio" && strings.Contains(about, "website"))
		})
		if at < 0 {
			absent = append(absent, names[want])
			continue
		}
		lines = append(lines, names[want]+": "+resume.Links[at].URL)
	}
	if len(lines) == 0 {
		return "", absent
	}

	return "\n\n" + strings.Join(lines, "\n"), absent
}

// askedInEmail are the things only the user can settle before the email goes.
func askedInEmail(posting *models.JobPosting, how applyby.How, absent []string) []models.DraftQuestion {
	var questions []models.DraftQuestion
	add := func(label, hint, option string) {
		questions = append(questions, models.DraftQuestion{
			ID: fmt.Sprintf("%s%s-%d", askPrefix, posting.ID, len(questions)+1), Label: label, Hint: hint, Kind: "choice", Options: []string{option}, Required: true,
		})
	}
	if how.Unsure {
		add("Send your application to "+deref(posting.ApplyEmail)+"?", "The advert gives this address but doesn't say applications go there.", askSend)
	}
	var extras []string
	if len(absent) > 0 {
		extras = append(extras, "Your "+strings.Join(absent, " and ")+" link")
	}
	for _, ask := range how.Asks {
		extras = append(extras, "“"+ask+"”")
	}
	if len(extras) > 0 {
		add("Add what they ask for to your message", strings.Join(extras, "\n"), askDone)
	}

	return questions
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
		needs = map[string]string{"hand": "Print and deliver it", "email": "Email it to them"}[draft.By]
		if needs == "" {
			needs = "Finish on their site"
		}
		if draft.Form != nil {
			form := *draft.Form
			if form.Status == models.FormReady || form.Status == models.FormNeedsYou {
				form.Status = models.FormReady
				if application.Missing > 0 {
					form.Status = models.FormNeedsYou
				}
			}
			draft.Form = &form
			needs = cmp.Or(formNeeds[form.Status], needs)
		}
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
	draft.Reason = draftReason(*draft, unanswered, absent)

	return nil
}

// ApplyDraftUpdate writes the user's answers, document choices, and message
// into the draft and saves it. The changes are made on a copy, because
// model.Update writes only what differs from the loaded row.
func ApplyDraftUpdate(ctx context.Context, user *models.User, application *models.Application, answers map[string]string, documents map[string]*string, message *string) error {
	draft := cloneDraft(application.Draft.V)
	for i := range draft.Questions {
		if answer, ok := answers[draft.Questions[i].ID]; ok {
			if strings.TrimSpace(answer) != strings.TrimSpace(draft.Questions[i].Answer) {
				draft.Questions[i].By = ""
			}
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
	earlier, err := earlierAnswers(ctx, user, "")
	if err != nil {
		return err
	}
	for i := range draft.Questions {
		question := &draft.Questions[i]
		if !strings.HasPrefix(question.ID, askPrefix) {
			question.Answer = cmp.Or(earlier.to(question.ID, question.Label, nil), question.Answer)
		}
	}

	return nil
}

// given are the user's own answers, newest first.
type given []models.DraftQuestion

// earlierAnswers are what the user answered on their last applications, then
// what AI wrote on those that were sent. What was about one advert isn't
// repeated. What was about one employer is only for company, if that's them.
func earlierAnswers(ctx context.Context, user *models.User, company string) (given, error) {
	earlier, err := model.Query[models.Application]().
		WhereEq("user_id", user.ID).
		WhereNotNull("draft").
		// Drafts nobody has answered yet mustn't push out the ones that count.
		WhereRaw(`draft::text ~ '"answer": ?"[^"]'`).
		Latest("updated_at").
		Limit(300).
		Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("loading earlier answers: %w", err)
	}
	var answers, written given
	for _, application := range earlier {
		for _, q := range application.Draft.V.Questions {
			suits := !strings.HasPrefix(q.ID, formPrefix) || reusable(q, application.Company) ||
				company != "" && strings.EqualFold(company, application.Company) && !(q.Kind == "long" && aboutTheJob.MatchString(q.Label))
			suits = suits && !neverReused(q)
			if strings.TrimSpace(q.Answer) == "" || !suits || strings.HasPrefix(q.ID, askPrefix) {
				continue
			}
			if q.By != "ai" {
				answers = append(answers, q)
			} else if application.Stage != "draft" {
				written = append(written, q)
			}
		}
	}

	return append(answers, written...), nil
}

// to is the answer given before to the same question. With options, only one
// of them counts.
func (g given) to(id, label string, options []string) string {
	answer, _ := g.find(id, label, options)

	return answer
}

// find is to, and who wrote the answer.
func (g given) find(id, label string, options []string) (answer, by string) {
	for _, q := range g {
		if q.ID != id && !sameQuestion(q.Label, label) {
			continue
		}
		if len(options) == 0 {
			return q.Answer, q.By
		}
		if option := pick(options, q.Answer); option != "" {
			return option, q.By
		}
		if len(pickMany(options, q.Answer)) > 1 {
			return q.Answer, q.By
		}
	}

	return "", ""
}

// brief lists the answers for the AI, which can tell that a question means the
// same in other words. Contact details and private matters stay out, and so do
// personal ones unless they're asked for.
func (g given) brief(personal bool) string {
	var out strings.Builder
	seen := map[string]bool{}
	for _, q := range g {
		about := strings.ToLower(q.Label + " " + q.Hint)
		key := questionKey(q.Label)
		if seen[key] || neverKept.MatchString(about) || asksGender.MatchString(about) || asksDiversity.MatchString(about) || !personal && personalMatters.MatchString(about) ||
			contactDetail.MatchString(about+" "+q.Answer) {
			continue
		}
		seen[key] = true
		fmt.Fprintf(&out, "Q: %s\nA: %s\n", truncate(q.Label, 300), truncate(q.Answer, 600))
		if len(seen) == 40 {
			break
		}
	}

	return out.String()
}

func draftReason(draft models.Draft, unanswered int, absent []string) string {
	switch {
	case unanswered > 0 && len(absent) > 0:
		return fmt.Sprintf("The application asks %s your profile doesn't cover, plus %s you haven't added.", plural(unanswered, "thing"), strings.Join(absent, ", "))
	case unanswered > 0:
		return fmt.Sprintf("The application asks %s your profile doesn't cover.", plural(unanswered, "thing"))
	case len(absent) > 0:
		return fmt.Sprintf("The job asks for %s, which you haven't added.", strings.Join(absent, ", "))
	}

	if draft.Channel != "email" && draft.By == "hand" {
		return "This employer wants applications on paper. Print your documents and follow their instructions."
	}
	if draft.Channel != "email" && draft.By == "email" {
		return "This employer wants an email, but the job board only shows the address on its own page. Open the page to get it, then email your documents."
	}
	if draft.Form != nil {
		switch draft.Form.Status {
		case models.FormReading:
			return "Njia is reading their form to see what it asks."
		case models.FormReady:
			return "Everything their form asks is answered. Njia can fill it in and send it."
		case models.FormFilling, models.FormSending:
			return "Njia is filling in their form now."
		}
		if draft.Form.Reason != "" {
			return draft.Form.Reason
		}
	}
	if draft.Channel != "email" {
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
