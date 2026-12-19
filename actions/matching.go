package actions

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/fit"
	"app/support/markets"
	"app/support/skills"
)

// MatchWindow is how far back postings are matched against a user.
const MatchWindow = 60 * 24 * time.Hour

// MatchJobs scores every recent posting for user and stores the result. Existing
// matches keep what the user did with them (saved, skipped, feedback).
func MatchJobs(ctx context.Context, user *models.User, w *models.Workspace) (int, error) {
	postings, err := model.Query[models.JobPosting]().
		WhereGe("posted_at", date.Now(ctx).Add(-MatchWindow)).
		Get(ctx)
	if err != nil {
		return 0, fmt.Errorf("loading postings to match: %w", err)
	}

	_, err = scorePostings(ctx, user, w, postings)

	return len(postings), err
}

// scorePostings stores how well each posting fits the user, in bulk, and
// returns how many are good matches.
func scorePostings(ctx context.Context, user *models.User, w *models.Workspace, postings []models.JobPosting) (int, error) {
	person := personOf(ctx, w.ResumeOr(user), w.MarketOr(), w.SearchOr())
	good := 0
	matches := make([]models.JobMatch, len(postings))
	for i, posting := range postings {
		result := fit.Compare(comparable(posting), person)
		if result.Score >= GoodMatch {
			good++
		}
		matches[i] = models.JobMatch{
			UserID: user.ID, JobPostingID: posting.ID, Score: result.Score,
			Matched: db.NewJSON(result.Matched), Missing: db.NewJSON(result.Missing), Rationale: result.Summary,
			Checks: db.NewJSON(orEmpty(result.Checks)), Blocker: optional(result.Blocker),
		}
	}
	// One order for every writer, so two crawls never wait on each other's rows.
	slices.SortFunc(matches, func(a, b models.JobMatch) int { return strings.Compare(a.JobPostingID, b.JobPostingID) })
	for batch := range slices.Chunk(matches, 500) {
		if _, err := model.Upsert(ctx, batch, []string{"user_id", "job_posting_id"}, "score", "matched", "missing", "rationale", "checks", "blocker"); err != nil {
			return good, fmt.Errorf("storing matches: %w", err)
		}
	}

	return good, nil
}

// personOf is the user as a job sees them.
func personOf(ctx context.Context, resume models.Resume, market models.Market, search models.Search) fit.Person {
	p := fit.Person{
		Titles: search.Titles, Levels: search.Seniority, WorkModes: search.WorkModes,
		City: market.City, CountryCode: market.CountryCode, IncludeRemote: market.IncludeRemote, Relocate: market.RelocationCountries,
		Currency: search.SalaryCurrency, Years: relevantYears(resume, search.Titles, date.Now(ctx)),
	}
	if len(p.Titles) == 0 && resume.Headline != "" {
		p.Titles = []string{resume.Headline}
	}
	if search.SalaryFloor != nil {
		p.LowestPay = float64(*search.SalaryFloor)
	}
	if country, ok := markets.Find(market.CountryCode); ok {
		p.Country, p.UTC = country.Name, country.UTC()
	}

	names := make([]string, len(resume.Skills))
	for i, s := range resume.Skills {
		names[i] = s.Name
	}
	history := []string{resume.Headline, resume.Summary}
	for _, job := range resume.Experience {
		history = append(history, job.Title, strings.Join(job.Highlights, "\n"))
	}
	p.Skills = fit.SkillsOf(names, history...)

	return p
}

// relevantYears adds up the time spent in jobs like the ones wanted, counting
// overlapping jobs once. Without dated jobs it's the most years given for any
// skill, and -1 if there's nothing to go on.
func relevantYears(resume models.Resume, wanted []string, now time.Time) float64 {
	type span struct{ from, to time.Time }
	var spans []span
	dated := false
	for _, job := range resume.Experience {
		from, ok := monthOf(job.Start)
		if !ok {
			continue
		}
		dated = true
		to := now
		if job.End != nil {
			if end, ok := monthOf(*job.End); ok {
				to = end.AddDate(0, 1, 0)
			}
		}
		if to.After(from) && slices.ContainsFunc(append(slices.Clone(wanted), resume.Headline), func(w string) bool { return fit.SameRole(job.Title, w) >= .35 }) {
			spans = append(spans, span{from, to})
		}
	}
	if !dated {
		most := -1.0
		for _, s := range resume.Skills {
			if s.Years != nil {
				most = max(most, float64(*s.Years))
			}
		}
		return most
	}

	slices.SortFunc(spans, func(a, b span) int { return a.from.Compare(b.from) })
	var total time.Duration
	var until time.Time
	for _, s := range spans {
		if s.from.Before(until) {
			s.from = until
		}
		if s.to.After(s.from) {
			total += s.to.Sub(s.from)
			until = s.to
		}
	}

	return total.Hours() / 24 / 365
}

func monthOf(s string) (time.Time, bool) {
	for _, layout := range []string{time.DateOnly, "2006-01", "2006"} {
		if t, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			return t, true
		}
	}

	return time.Time{}, false
}

// comparable is the posting as the matcher reads it. Postings saved before
// their facts were kept are read from what there is.
func comparable(posting models.JobPosting) fit.Job {
	job := fit.Job{Title: posting.Title, Location: posting.Location, WorkMode: posting.WorkMode, Salary: deref(posting.Salary)}
	switch {
	case posting.Facts != nil:
		job.Facts = posting.Facts.V
	case posting.ExternalID == nil:
		job.Facts = fit.FromSkills(posting.Title, posting.Skills.V, posting.Requirements.V)
	default:
		job.Facts = fit.Read(posting.Title, posting.Requirements.V, nil, posting.Summary)
	}

	return job
}

// skillKey is the same for every spelling of a skill.
func skillKey(name string) string { return strings.ToLower(skills.Canonical(name)) }

// MatchPosting scores one posting for every onboarded user, so a job added by
// hand shows up in their lists without waiting for them to edit their profile.
func MatchPosting(ctx context.Context, posting models.JobPosting) error {
	return matchEveryone(ctx, []models.JobPosting{posting}, nil)
}

// matchEveryone scores postings for every onboarded user. Then, if given, is
// told how many fit each one.
func matchEveryone(ctx context.Context, postings []models.JobPosting, then func(user models.User, good int)) error {
	if len(postings) == 0 {
		return nil
	}
	users, err := model.Query[models.User]().
		WhereNotNull("onboarded_at").
		WhereNull("suspended_at").
		WhereNe("role", models.RoleAdmin).
		Get(ctx)
	if err != nil {
		return fmt.Errorf("loading users to match: %w", err)
	}
	for _, user := range users {
		w, err := WorkspaceOf(ctx, &user)
		if err != nil {
			return err
		}
		good, err := scorePostings(ctx, &user, w, postings)
		if err != nil {
			return err
		}
		if then != nil {
			then(user, good)
		}
	}

	return nil
}

// GoodMatch is the score from which a new job is worth telling the user about.
const GoodMatch = 60

// FairMatch is the score from which a job is worth looking at.
const FairMatch = 55

// MatchNewJobs scores what a crawl saved, and tells each user how many of the
// new jobs fit them.
func MatchNewJobs(ctx context.Context, source string, saved Saved) error {
	if err := matchEveryone(ctx, saved.Updated, nil); err != nil {
		return err
	}

	return matchEveryone(ctx, saved.New, func(user models.User, good int) {
		task := StartActivity(ctx, user.ID, models.ActivityFind, "Looking for new jobs", "Checked "+source+" for roles you want")
		if good > 0 {
			task.Done("Found " + plural(good, "new job") + " that fit you")
		} else {
			task.Done("Nothing new that fits you this time")
		}
	})
}

func goodMatches(ctx context.Context, userID int64) (int, error) {
	n, err := model.Query[models.JobMatch]().WhereEq("user_id", userID).WhereGe("score", GoodMatch).Count(ctx)
	return int(n), err
}

// RescoreEveryone scores all recent jobs again for every user, for when the way
// of scoring has changed.
func RescoreEveryone(ctx context.Context) (int, error) {
	postings, err := model.Query[models.JobPosting]().WhereGe("posted_at", date.Now(ctx).Add(-MatchWindow)).Get(ctx)
	if err != nil {
		return 0, fmt.Errorf("loading postings to match: %w", err)
	}

	return len(postings), matchEveryone(ctx, postings, nil)
}
