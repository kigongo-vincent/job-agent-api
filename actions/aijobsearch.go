package actions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/support/ai"
	"app/support/jobfeeds"
	"app/support/jobsearch"
	"app/support/markets"
)

// AIJobSearch is the AI feature that searches the web for jobs.
const AIJobSearch = "job_search"

// AISearchSource names postings the web search found.
const AISearchSource = "AI web search"

// jobFinder is the web search for the provider admins chose: Anthropic's API, or
// an OpenAI-compatible one that can search the web.
func jobFinder(ctx context.Context) (jobsearch.Finder, error) {
	if f := services.From(ctx).JobSearch; f != nil {
		return f, nil
	}
	settings, err := AISettingsOf(ctx)
	if err != nil {
		return nil, err
	}
	if settings.Provider == ProviderOpenAI {
		link, name := deref(settings.BaseURL), deref(settings.ModelName)
		if !jobsearch.CanSearch(link) {
			return nil, jobsearch.ErrUnsupported
		}
		key, err := Secret(ctx, SecretAIKey)
		if err != nil {
			return nil, err
		}
		if key == "" || name == "" {
			return nil, ErrAINotSetUp
		}
		return &jobsearch.Chat{BaseURL: link, APIKey: key, Model: name, Price: &ai.Price{
			Input: float64(settings.PriceInputMicros) / 1e6, Output: float64(settings.PriceOutputMicros) / 1e6,
		}}, nil
	}
	key, err := Secret(ctx, SecretAnthropicKey)
	if err != nil {
		return nil, err
	}
	if key == "" {
		return nil, ErrAINotSetUp
	}

	return jobsearch.NewClaude(key, deref(settings.ModelName), deref(settings.BaseURL)), nil
}

// SearchJobsWithAI has the AI search the web for jobs that fit the user's
// search, adds the new ones to everyone's pool and rescores the user's
// matches. It returns how many postings were new. Not being allowed to (AI
// off, allowance used) is recorded on the activity and isn't an error.
func SearchJobsWithAI(ctx context.Context, user *models.User) (int, error) {
	task := StartActivity(ctx, user.ID, models.ActivityFind, webSearchTitle, "Reading what you're looking for")
	workspace, err := WorkspaceOf(ctx, user)
	if err != nil {
		task.Fail("Couldn't load your search")
		return 0, err
	}
	brief := briefOf(workspace.ResumeOr(user), workspace.MarketOr(), workspace.SearchOr())
	if len(brief.Titles) == 0 {
		task.Fail("Add the roles you want in your preferences first")
		return 0, nil
	}
	if err := AllowAI(ctx, user, AIJobSearch); err != nil {
		task.Fail(notAllowed(err))
		if errors.Is(err, ErrAIOff) || errors.Is(err, ErrAIFeatureOff) || errors.Is(err, ErrAICapReached) || errors.Is(err, ErrAIBudgetReached) {
			return 0, nil
		}
		return 0, err
	}
	finder, err := jobFinder(ctx)
	if errors.Is(err, ErrAINotSetUp) || errors.Is(err, jobsearch.ErrUnsupported) {
		task.Fail("Web search isn't set up, so only the job boards were checked")
		return 0, nil
	}
	if err != nil {
		task.Fail("Couldn't start the web search")
		return 0, err
	}

	task.Step("Searching the web for " + strings.Join(brief.Titles, ", "))
	found, usage, err := finder.Find(ctx, brief)
	if recordErr := RecordAI(ctx, user, AIJobSearch, usage); recordErr != nil {
		slog.WarnContext(ctx, "The web job search cost wasn't recorded.", "error", recordErr)
	}
	if err != nil {
		slog.WarnContext(ctx, "The web job search failed.", "error", err)
		if errors.Is(err, jobsearch.ErrBusy) {
			task.Fail("The AI service is at its limit right now; try again later")
			return 0, nil
		}
		task.Fail("The web search didn't work this time")
		return 0, nil
	}

	task.Step(fmt.Sprintf("Read %s; keeping the ones that are new", plural(len(found), "posting")))
	before, err := goodMatches(ctx, user.ID)
	if err != nil {
		task.Fail("Couldn't load your matches")
		return 0, err
	}
	var listings []jobfeeds.Listing
	for _, f := range found {
		fresh, err := isNewPosting(ctx, f)
		if err != nil {
			task.Fail("Couldn't save what it found")
			return 0, err
		}
		if fresh {
			listings = append(listings, listingOf(ctx, f))
		}
	}
	saved, err := SaveListings(ctx, AISearchSource, listings)
	added := len(saved.New)
	if err != nil {
		task.Fail("Couldn't save what it found")
		return added, err
	}
	if err := matchEveryone(ctx, append(saved.New, saved.Updated...), nil); err != nil {
		task.Fail("Couldn't score the new jobs")
		return added, err
	}

	task.Step("Scoring them against your profile")
	if _, err := MatchJobs(ctx, user, workspace); err != nil {
		task.Fail("Couldn't score the new jobs")
		return added, err
	}
	after, err := goodMatches(ctx, user.ID)
	if err != nil {
		task.Fail("Couldn't load your matches")
		return added, err
	}
	switch fits := after - before; {
	case fits > 0:
		task.Done(fmt.Sprintf("Found %s that fit you", plural(fits, "new job")))
	case added > 0:
		task.Done(fmt.Sprintf("Added %s, none a strong fit", plural(added, "new job")))
	default:
		task.Done("Nothing new on the web this time")
	}

	return added, nil
}

// isNewPosting skips what the crawler or an earlier search already has: the
// same link, or the same role at the same company in the last month.
func isNewPosting(ctx context.Context, f jobsearch.Found) (bool, error) {
	byLink, err := model.Query[models.JobPosting]().WhereEq("apply_url", f.URL).Exists(ctx)
	if err != nil || byLink {
		return false, err
	}
	same, err := model.Query[models.JobPosting]().
		Join("companies", "companies.id", "=", "job_postings.company_id").
		WhereRaw("lower(job_postings.title) = lower(?)", f.Title).
		WhereRaw("lower(companies.name) = lower(?)", f.Company).
		WhereGe("job_postings.posted_at", date.Now(ctx).Add(-MatchWindow)).
		Exists(ctx)

	return !same && err == nil, err
}

func listingOf(ctx context.Context, f jobsearch.Found) jobfeeds.Listing {
	posted := date.Now(ctx)
	if t, err := time.Parse(time.DateOnly, f.Posted); err == nil && t.Before(posted) {
		posted = t
	}

	return jobfeeds.Listing{
		Source:     AISearchSource,
		ExternalID: f.URL,
		Title:      f.Title,
		Company:    f.Company,
		Location:   f.Location,
		WorkMode:   f.WorkMode,
		Salary:     f.Salary,
		URL:        f.URL,
		Body:       f.Summary,
		PostedAt:   posted,
	}
}

func briefOf(resume models.Resume, market models.Market, search models.Search) jobsearch.Brief {
	brief := jobsearch.Brief{
		Titles:      search.Titles,
		Seniority:   search.Seniority,
		WorkModes:   search.WorkModes,
		City:        market.City,
		CountryCode: market.CountryCode,
		Remote:      market.IncludeRemote,
	}
	if country, ok := markets.Find(market.CountryCode); ok {
		brief.Country = country.Name
	}
	for i, s := range resume.Skills {
		if i == 10 {
			break
		}
		brief.Skills = append(brief.Skills, s.Name)
	}

	return brief
}

func notAllowed(err error) string {
	switch {
	case errors.Is(err, ErrAICapReached):
		return "You've used this month's AI allowance; it resets on the 1st"
	case errors.Is(err, ErrAIBudgetReached):
		return "Njia has used this month's AI budget; it resets on the 1st"
	case errors.Is(err, ErrAIOff), errors.Is(err, ErrAIFeatureOff):
		return "Web job search is switched off"
	}

	return "Couldn't check your AI allowance"
}

// WebSearchEvery is how often the background search runs for each person.
// Each run costs a few cents, and the monthly caps still apply.
const WebSearchEvery = 72 * time.Hour

const webSearchTitle = "Searching the web for jobs"

// WebSearchRunning reports whether a web search for the user is under way.
func WebSearchRunning(ctx context.Context, userID int64) (bool, error) {
	return model.Query[models.AgentActivity]().
		WhereEq("user_id", userID).
		WhereEq("title", webSearchTitle).
		WhereEq("status", models.ActivityRunning).
		WhereGe("created_at", date.Now(ctx).Add(-10*time.Minute)).
		Exists(ctx)
}

// DueWebSearches lists the people whose last web search is older than
// WebSearchEvery, while the feature is on.
func DueWebSearches(ctx context.Context) ([]int64, error) {
	settings, err := AISettingsOf(ctx)
	if err != nil || !settings.Enabled || !settings.Features.V[AIJobSearch] {
		return nil, err
	}
	if _, err := jobFinder(ctx); errors.Is(err, ErrAINotSetUp) || errors.Is(err, jobsearch.ErrUnsupported) {
		return nil, nil
	}
	users, err := model.Query[models.User]().
		WhereNotNull("onboarded_at").
		WhereNull("suspended_at").
		WhereNe("role", models.RoleAdmin).
		WhereRaw("not exists (select 1 from agent_activities a where a.user_id = users.id and a.title = ? and a.created_at >= ?)", webSearchTitle, date.Now(ctx).Add(-WebSearchEvery)).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(users))
	for i, u := range users {
		ids[i] = u.ID
	}

	return ids, nil
}
