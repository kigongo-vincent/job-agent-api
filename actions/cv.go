package actions

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"app/models"
	"app/support/cvparse"
)

// The web app waits 90s for an upload; parsing gives up before that so the user
// still lands on the profile step, with the fields left for them to fill.
const cvParseTimeout = 75 * time.Second

// ReadCV turns a CV file into a resume. It never fails the upload: when the
// CV can't be read it returns base, which the user completes by hand.
func ReadCV(ctx context.Context, user *models.User, name string, data []byte, base models.Resume) models.Resume {
	base.Source = "cv"
	task := StartActivity(ctx, user.ID, models.ActivityCV, "Reading your CV", "Opening "+name)
	parser, err := CurrentAIProvider(ctx)
	if err != nil {
		if !errors.Is(err, ErrAINotSetUp) {
			slog.WarnContext(ctx, "The AI provider couldn't be loaded.", "error", err)
		}
		task.Fail("CV reading isn't set up yet; fill in your profile by hand")
		return base
	}

	doc, err := cvparse.Read(name, data)
	if err != nil {
		if !errors.Is(err, cvparse.ErrUnsupported) && !errors.Is(err, cvparse.ErrEmpty) {
			slog.WarnContext(ctx, "The uploaded CV couldn't be read.", "error", err)
		}
		task.Fail("Couldn't find text in it; fill in your profile by hand")
		return base
	}

	if err := AllowAI(ctx, user, AICVReading); err != nil {
		slog.InfoContext(ctx, "CV reading skipped.", "reason", err)
		task.Fail("AI is off or your allowance is used up; fill in your profile by hand")
		return base
	}
	task.Step("Picking out your jobs, education and skills")
	parseCtx, cancel := context.WithTimeout(ctx, cvParseTimeout)
	defer cancel()
	resume, usage, err := parser.Parse(parseCtx, doc)
	if recordErr := RecordAI(ctx, user, AICVReading, usage); recordErr != nil {
		slog.WarnContext(ctx, "The CV reading cost wasn't recorded.", "error", recordErr)
	}
	if err != nil {
		slog.WarnContext(ctx, "The CV parser failed; the profile starts empty.", "error", err)
		task.Fail("Couldn't read it; fill in your profile by hand")
		return base
	}
	task.Done(fmt.Sprintf("Filled in your profile: %s, %s", plural(len(resume.Experience), "job"), plural(len(resume.Skills), "skill")))
	resume.Source = "cv"
	resume.FullName = cmp.Or(resume.FullName, base.FullName)
	resume.Email = cmp.Or(resume.Email, user.Email)
	return resume
}
