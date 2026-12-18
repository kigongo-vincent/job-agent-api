package actions

import (
	"cmp"
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"go.laravel.com/web"

	"app/models"
	"app/support/cvparse"
)

// The web app waits 90s for an upload; parsing gives up before that so the user
// still lands on the profile step, with the fields left for them to fill.
const cvParseTimeout = 75 * time.Second

// ReadCV turns an uploaded CV into a resume. It never fails the upload: when the
// CV can't be read it returns base, which the user completes by hand.
func ReadCV(ctx context.Context, user *models.User, file *web.Upload, base models.Resume) models.Resume {
	base.Source = "cv"
	parser, err := CurrentAIProvider(ctx)
	if err != nil {
		if !errors.Is(err, ErrAINotSetUp) {
			slog.WarnContext(ctx, "The AI provider couldn't be loaded.", "error", err)
		}
		return base
	}

	data, err := readUpload(file)
	if err != nil {
		slog.WarnContext(ctx, "The uploaded CV couldn't be opened.", "error", err)
		return base
	}
	doc, err := cvparse.Read(file.Name, data)
	if err != nil {
		if !errors.Is(err, cvparse.ErrUnsupported) && !errors.Is(err, cvparse.ErrEmpty) {
			slog.WarnContext(ctx, "The uploaded CV couldn't be read.", "error", err)
		}
		return base
	}

	if err := AllowAI(ctx, user, AICVReading); err != nil {
		slog.InfoContext(ctx, "CV reading skipped.", "reason", err)
		return base
	}
	parseCtx, cancel := context.WithTimeout(ctx, cvParseTimeout)
	defer cancel()
	resume, usage, err := parser.Parse(parseCtx, doc)
	if recordErr := RecordAI(ctx, user, AICVReading, usage); recordErr != nil {
		slog.WarnContext(ctx, "The CV reading cost wasn't recorded.", "error", recordErr)
	}
	if err != nil {
		slog.WarnContext(ctx, "The CV parser failed; the profile starts empty.", "error", err)
		return base
	}
	resume.Source = "cv"
	resume.FullName = cmp.Or(resume.FullName, base.FullName)
	resume.Email = cmp.Or(resume.Email, user.Email)
	return resume
}

func readUpload(file *web.Upload) ([]byte, error) {
	f, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}
