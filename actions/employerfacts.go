package actions

import (
	"context"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/cache"

	"app/support/formfill"
	"app/support/jobsearch"
)

// lookupTimeout leaves time to write the answers in the same request.
const lookupTimeout = 25 * time.Second

// aboutEmployer are the open questions that knowing the employer helps answer.
var aboutEmployer = regexp.MustCompile(`(?i)\bwhy\b|motivat|excit|attract|appeal|interest(s|ed)? (you|in)|(know|heard|like|admire) about|\bour (company|products?|mission|vision|values|culture|team|work|customers|business)\b`)

func asksAboutEmployer(fields []formfill.Field, company string) bool {
	company = strings.ToLower(strings.TrimSpace(company))

	return slices.ContainsFunc(fields, func(f formfill.Field) bool {
		if len(f.Options) > 0 || f.Kind != "long" && f.Kind != "text" || personal(f) {
			return false
		}
		return aboutEmployer.MatchString(f.Label) || company != "" && strings.Contains(strings.ToLower(f.Label), company)
	})
}

// employerFacts is what the web says about the employer, or nothing when it
// can't be looked up: answers are written without it then. Only the company and
// the role are searched for, never anything about the user. Everyone applying
// there shares what's found.
func employerFacts(ctx context.Context, me applicant) string {
	company := strings.TrimSpace(me.application.Company)
	if company == "" {
		return ""
	}
	key := "employer-facts:" + strings.ToLower(company)
	if facts, ok, err := cache.Get[string](ctx, key); err == nil && ok {
		return facts
	}
	finder, err := jobFinder(ctx)
	if err != nil {
		return ""
	}
	researcher, ok := finder.(jobsearch.Researcher)
	if !ok {
		return ""
	}

	searching, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	facts, usage, err := researcher.About(searching, company, me.application.Title)
	if recordErr := RecordAI(ctx, me.user, AIFormFilling, usage); recordErr != nil {
		slog.WarnContext(ctx, "The employer lookup's cost wasn't recorded.", "error", recordErr)
	}
	keep := 30 * 24 * time.Hour
	if err != nil {
		slog.WarnContext(ctx, "The employer couldn't be looked up.", "error", err)
		// Not again for every page of the form.
		facts, keep = "", time.Hour
	}
	if strings.Contains(facts, "UNKNOWN") {
		facts = ""
	}
	facts = truncate(facts, 2500)
	if err := cache.Put(ctx, key, facts, keep); err != nil {
		slog.WarnContext(ctx, "What was found about the employer wasn't kept.", "error", err)
	}

	return facts
}
