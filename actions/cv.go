package actions

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"app/models"
	"app/support/apierror"
	"app/support/cvparse"
)

// The web app waits 90s for an upload; parsing gives up before that so the user
// still lands on the profile step, with the fields left for them to fill.
const cvParseTimeout = 75 * time.Second

var (
	errCVFormat = apierror.New(http.StatusUnprocessableEntity, "cv_unreadable", "Couldn't find text in that file. Use a PDF or .docx with real text, not a scan.")
	errCVFailed = apierror.New(http.StatusBadGateway, "cv_failed", "Couldn't read your CV this time. Try again in a minute.")
)

// ReadCV turns a CV file into a resume. It never fails the upload: when the
// CV can't be read it returns base, which the user completes by hand.
func ReadCV(ctx context.Context, user *models.User, name string, data []byte, base models.Resume) models.Resume {
	base.Source = "cv"
	resume, err := ParseCV(ctx, user, name, data)
	if err != nil {
		return base
	}
	resume.FullName = cmp.Or(resume.FullName, base.FullName)
	resume.Email = cmp.Or(resume.Email, user.Email)

	return resume
}

// ParseCV reads a CV file, showing the user its progress. Its errors say what
// the user can do about them.
func ParseCV(ctx context.Context, user *models.User, name string, data []byte) (models.Resume, error) {
	task := StartActivity(ctx, user.ID, models.ActivityCV, "Reading your CV", "Opening "+name)
	parser, err := CurrentAIProvider(ctx)
	if err != nil {
		if !errors.Is(err, ErrAINotSetUp) {
			slog.WarnContext(ctx, "The AI provider couldn't be loaded.", "error", err)
		}
		task.Fail("CV reading isn't set up yet; fill in your profile by hand")
		return models.Resume{}, ErrAINotSetUp
	}
	doc, err := cvparse.Read(name, data)
	if err != nil {
		if !errors.Is(err, cvparse.ErrUnsupported) && !errors.Is(err, cvparse.ErrEmpty) {
			slog.WarnContext(ctx, "The uploaded CV couldn't be read.", "error", err)
		}
		task.Fail("Couldn't find text in it; fill in your profile by hand")
		return models.Resume{}, errCVFormat
	}
	if err := AllowAI(ctx, user, AICVReading); err != nil {
		slog.InfoContext(ctx, "CV reading skipped.", "reason", err)
		task.Fail("AI is off or your allowance is used up; fill in your profile by hand")
		return models.Resume{}, err
	}

	task.Step("Picking out your jobs, education and skills")
	parseCtx, cancel := context.WithTimeout(ctx, cvParseTimeout)
	defer cancel()
	resume, usage, err := parser.Parse(parseCtx, doc)
	if recordErr := RecordAI(ctx, user, AICVReading, usage); recordErr != nil {
		slog.WarnContext(ctx, "The CV reading cost wasn't recorded.", "error", recordErr)
	}
	if errors.Is(err, cvparse.ErrEmpty) {
		task.Fail("Couldn't find text in it; fill in your profile by hand")
		return models.Resume{}, errCVFormat
	}
	if err != nil {
		slog.WarnContext(ctx, "The CV parser failed.", "error", err)
		task.Fail("Couldn't read it; try again from your profile")
		return models.Resume{}, errCVFailed
	}
	task.Done(fmt.Sprintf("Found %s and %s", plural(len(resume.Experience), "job"), plural(len(resume.Skills), "skill")))
	resume.Source = "cv"

	return resume, nil
}

// MergeResume fills the profile from a fresh CV reading. The name and contact
// details the user confirmed stay, and so does anything the CV doesn't mention.
func MergeResume(current, read models.Resume) models.Resume {
	read.FullName = cmp.Or(current.FullName, read.FullName)
	read.Email = cmp.Or(current.Email, read.Email)
	read.Phone = cmp.Or(current.Phone, read.Phone)
	read.Headline = cmp.Or(read.Headline, current.Headline)
	read.City = cmp.Or(read.City, current.City)
	read.CountryCode = cmp.Or(read.CountryCode, current.CountryCode)
	read.Summary = cmp.Or(read.Summary, current.Summary)
	if len(read.Links) == 0 {
		read.Links = current.Links
	}
	if len(read.Experience) == 0 {
		read.Experience = current.Experience
	}
	if len(read.Education) == 0 {
		read.Education = current.Education
	}
	for _, skill := range current.Skills {
		known := slices.ContainsFunc(read.Skills, func(s models.Skill) bool { return strings.EqualFold(s.Name, skill.Name) })
		if !known {
			read.Skills = append(read.Skills, skill)
		}
	}

	return read
}
