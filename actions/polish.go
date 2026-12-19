package actions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// Polishing is an application's detail while AI writes its letter and email.
// The agent sends nothing with a detail, so it waits for them.
const Polishing = "Writing it for this job"

// CanPolish reports whether AI may write user's applications.
func CanPolish(ctx context.Context, user *models.User) bool {
	_, err := coverLetterWriter(ctx, user)

	return err == nil
}

const polishInstructions = coverLetterInstructions + `

After the letter, write a line with only =====, then the short email the letter is attached to: 2 to 4 sentences, under 70 words, saying which role it's for, the one or two facts from the profile that matter most for it, and that the CV and cover letter are attached. No greeting, no sign-off, no subject line.`

// PolishApplication has AI write the cover letter, and the email's text, for
// this job. Whatever it can't improve stays as the template wrote it.
func PolishApplication(ctx context.Context, user *models.User, application *models.Application) error {
	writer, err := coverLetterWriter(ctx, user)
	if err != nil || application.Draft == nil || application.Stage != "draft" {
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
	task := StartActivity(ctx, user.ID, models.ActivityLetter, "Writing to "+application.Company+" about this job", "Matching your experience to what they ask for").For(application.ID)
	job, err := jobBrief(ctx, application, posting, 5000)
	if err != nil {
		task.Fail("Couldn't read the job")
		return err
	}

	asking, cancel := context.WithTimeout(ctx, coverLetterTimeout)
	defer cancel()
	text, usage, err := writer.Write(asking, polishInstructions, fmt.Sprintf("%s\n\n<job>\n%s</job>\n\n<profile>\n%s</profile>\n\nWrite the cover letter and the email.", toneGuide["formal"], job, profileText(resume)))
	if recordErr := RecordAI(ctx, user, AICoverLetter, usage); recordErr != nil {
		slog.WarnContext(ctx, "The cover letter cost wasn't recorded.", "error", recordErr)
	}
	letter, email, _ := strings.Cut(text, "=====")
	letter, email = strings.TrimSpace(letter), strings.TrimSpace(strings.Trim(strings.TrimSpace(email), "="))
	if err == nil && !soundLetter(letter) {
		err = errors.New("the letter was unfinished")
	}
	if err != nil {
		slog.WarnContext(ctx, "AI didn't write the application; the template stays.", "application", application.ID, "error", err)
		task.Done("Kept the formal letter")
		return nil
	}

	// It took a while: the user may have changed or removed the draft.
	fresh, err := model.Query[models.Application]().WhereEq("id", application.ID).First(ctx)
	if db.IsNotFound(err) {
		task.Done("The application was removed")
		return nil
	}
	if err != nil {
		return err
	}
	*application = fresh
	if fresh.UpdatedBy != "system" || fresh.Stage != "draft" || fresh.Draft == nil {
		task.Done("Left your changes as they are")
		return nil
	}
	if current := fresh.Draft.V.CoverLetter; current != nil && current.Source == "template" {
		if err := SaveCoverLetter(ctx, user, application, letter, "ai", "formal", "system"); err != nil {
			task.Fail("Couldn't save the letter")
			return err
		}
	}
	draft := cloneDraft(application.Draft.V)
	if opening := emailOpening(application.Title); draft.Message != nil && soundEmail(email) && strings.Contains(*draft.Message, opening) {
		message := strings.Replace(*draft.Message, opening, email, 1)
		draft.Message = &message
		if err := saveDraft(ctx, user, application, draft, "system"); err != nil {
			task.Fail("Couldn't save the email")
			return err
		}
	}
	task.Done("Written for this job")

	return nil
}

func soundLetter(text string) bool {
	return len(text) > 250 && len(text) < 5000 && !unfilled.MatchString(text)
}

func soundEmail(text string) bool {
	return len(text) > 40 && len(text) < 900 && !unfilled.MatchString(text)
}

// emailOpening is what the template says before the links and the sign-off.
func emailOpening(title string) string {
	return fmt.Sprintf("I'd like to apply for the %s role. My CV and cover letter are attached, and I'd be glad to talk whenever suits you.", title)
}

// ReleaseStuckPolish frees applications whose writing never finished.
func ReleaseStuckPolish(ctx context.Context, userID int64) error {
	_, err := db.Table("applications").WhereEq("user_id", userID).WhereEq("detail", Polishing).
		WhereLt("updated_at", date.Now(ctx).Add(-30*time.Minute)).Update(ctx, db.Values{"detail": nil})

	return err
}
