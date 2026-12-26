package actions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"app/models"
	"app/support/apierror"
	"app/support/jobsearch"
)

// lookUpTimeout is longer than the employer's: here the user is waiting for it.
const lookUpTimeout = 75 * time.Second

var (
	ErrCannotLookUp  = apierror.New(http.StatusServiceUnavailable, "lookup_unavailable", "Njia's AI can't search the web right now.")
	ErrLookUpFailed  = apierror.New(http.StatusBadGateway, "lookup_failed", "The search didn't work this time. Try again in a minute.")
	ErrLookUpBusy    = apierror.New(http.StatusTooManyRequests, "lookup_busy", "Njia's AI has reached its search limit for now. Try again in a minute.")
	ErrLookUpTooBig  = apierror.New(http.StatusServiceUnavailable, "lookup_too_big", "Searching needs more than Njia's AI plan allows. Waiting won't help: the plan has to be upgraded.")
	ErrLookUpSlow    = apierror.New(http.StatusGatewayTimeout, "lookup_slow", "The search took too long. Ask for one thing, such as one school by name.")
	ErrNothingFound  = apierror.New(http.StatusNotFound, "nothing_found", "Njia found nothing reliable on that. Try again with the full name and the country.")
	ErrPrivateLookUp = apierror.New(http.StatusUnprocessableEntity, "private_question", "That one is private, so Njia doesn't search for it.")
)

// LookUp searches the web for what the user asks while answering question, such
// as how their school ranks, and says what it found. It writes no answer. Of
// the profile, only the schools, employers and city go along, so "my school"
// means something.
func LookUp(ctx context.Context, user *models.User, question string, chat []Turn) (string, error) {
	if neverKept.MatchString(question) {
		return "", ErrPrivateLookUp
	}
	if _, err := writerFor(ctx, user, AIFormFilling); err != nil {
		return "", err
	}
	finder, err := jobFinder(ctx)
	if errors.Is(err, jobsearch.ErrUnsupported) {
		return "", ErrCannotLookUp
	}
	if err != nil {
		return "", err
	}
	researcher, ok := finder.(jobsearch.Researcher)
	if !ok {
		return "", ErrCannotLookUp
	}
	workspace, err := WorkspaceOf(ctx, user)
	if err != nil {
		return "", err
	}
	resume := workspace.ResumeOr(user)

	var asked strings.Builder
	fmt.Fprintf(&asked, "Form question: %s\nTheir city: %s\n", truncate(question, 1500), resume.City)
	for _, e := range resume.Education {
		fmt.Fprintf(&asked, "They studied: %s, %s\n", e.Degree, e.School)
	}
	for _, e := range resume.Experience {
		fmt.Fprintf(&asked, "They worked at: %s\n", e.Company)
	}
	for _, turn := range chat {
		by := "Candidate"
		if turn.By == "njia" {
			by = "You"
		}
		fmt.Fprintf(&asked, "%s: %s\n", by, truncate(strings.TrimSpace(turn.Text), 2000))
	}

	searching, cancel := context.WithTimeout(ctx, lookUpTimeout)
	defer cancel()
	found, usage, err := researcher.LookUp(searching, asked.String())
	if recordErr := RecordAI(ctx, user, AIFormFilling, usage); recordErr != nil {
		slog.WarnContext(ctx, "The lookup's cost wasn't recorded.", "error", recordErr)
	}
	if err != nil {
		slog.WarnContext(ctx, "The lookup failed.", "error", err)
		switch {
		case errors.Is(err, jobsearch.ErrTooBig):
			return "", ErrLookUpTooBig
		case errors.Is(err, jobsearch.ErrBusy):
			return "", ErrLookUpBusy
		case errors.Is(err, context.DeadlineExceeded) || searching.Err() != nil:
			return "", ErrLookUpSlow
		}
		return "", ErrLookUpFailed
	}
	if found = strings.TrimSpace(found); found == "" || strings.Contains(found, "UNKNOWN") {
		return "", ErrNothingFound
	}

	return truncate(found, 4000), nil
}
