package actions

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/markets"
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

	profile := newFitProfile(w.ResumeOr(user), w.MarketOr(), w.SearchOr())
	for _, posting := range postings {
		fit := profile.score(posting)
		_, _, err := model.UpdateOrCreate[models.JobMatch](ctx,
			db.Values{"user_id": user.ID, "job_posting_id": posting.ID},
			db.Values{"score": fit.Score, "matched": db.NewJSON(fit.Matched), "missing": db.NewJSON(fit.Missing), "rationale": fit.Rationale},
		)
		if err != nil {
			return 0, fmt.Errorf("storing match for posting %s: %w", posting.ID, err)
		}
	}

	return len(postings), nil
}

type fit struct {
	Score     int
	Matched   []string
	Missing   []string
	Rationale string
}

type fitProfile struct {
	skills  []string
	titles  []string
	modes   []string
	market  models.Market
	country string
}

func newFitProfile(resume models.Resume, market models.Market, search models.Search) fitProfile {
	p := fitProfile{market: market, modes: search.WorkModes}
	for _, skill := range resume.Skills {
		p.skills = append(p.skills, strings.ToLower(skill.Name))
	}
	for _, title := range append(slices.Clone(search.Titles), resume.Headline) {
		if title = strings.ToLower(strings.TrimSpace(title)); title != "" {
			p.titles = append(p.titles, title)
		}
	}
	if country, ok := markets.Find(market.CountryCode); ok {
		p.country = strings.ToLower(country.Name)
	}

	return p
}

// score weighs skills most, then the title, then where and how the work happens.
func (p fitProfile) score(posting models.JobPosting) fit {
	result := fit{Matched: []string{}, Missing: []string{}}
	for _, skill := range posting.Skills.V {
		if slices.Contains(p.skills, strings.ToLower(skill)) {
			result.Matched = append(result.Matched, skill)
		} else {
			result.Missing = append(result.Missing, skill)
		}
	}

	skillShare := 0.5
	if total := len(posting.Skills.V); total > 0 {
		skillShare = float64(len(result.Matched)) / float64(total)
	}
	titleFit := p.titleFit(posting.Title)
	modeFit := len(p.modes) == 0 || slices.Contains(p.modes, posting.WorkMode)
	placeFit := p.placeFit(posting)

	score := 45*skillShare + 30*titleFit + 10*boolScore(modeFit) + 15*boolScore(placeFit)
	result.Score = int(math.Round(math.Min(100, score)))

	var reasons []string
	if len(posting.Skills.V) > 0 {
		reasons = append(reasons, fmt.Sprintf("You have %d of the %d skills it asks for", len(result.Matched), len(posting.Skills.V)))
	}
	if titleFit >= 1 {
		reasons = append(reasons, "the title is one you're looking for")
	} else if titleFit > 0 {
		reasons = append(reasons, "the title is close to what you're looking for")
	}
	if !modeFit {
		reasons = append(reasons, "but it's "+posting.WorkMode+", which you didn't pick")
	} else if !placeFit {
		reasons = append(reasons, "but it's outside where you're searching")
	}
	result.Rationale = sentence(reasons)

	return result
}

func (p fitProfile) titleFit(title string) float64 {
	title = strings.ToLower(title)
	best := 0.0
	for _, wanted := range p.titles {
		if strings.Contains(title, wanted) || strings.Contains(wanted, title) {
			return 1
		}
		words := strings.Fields(wanted)
		shared := 0
		for _, word := range words {
			if len(word) > 2 && strings.Contains(title, word) {
				shared++
			}
		}
		if len(words) > 0 {
			best = math.Max(best, float64(shared)/float64(len(words)))
		}
	}

	return best
}

func (p fitProfile) placeFit(posting models.JobPosting) bool {
	if posting.WorkMode == "remote" {
		return p.market.IncludeRemote
	}
	location := strings.ToLower(posting.Location)
	city := strings.ToLower(p.market.City)

	return (city != "" && strings.Contains(location, city)) || (p.country != "" && strings.Contains(location, p.country))
}

func boolScore(ok bool) float64 {
	if ok {
		return 1
	}

	return 0
}

func sentence(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	joined := strings.Join(parts, ", ")
	joined = strings.ReplaceAll(joined, ", but", " but")

	return strings.ToUpper(joined[:1]) + joined[1:] + "."
}

// MatchPosting scores one posting for every onboarded user, so a job added by
// hand shows up in their lists without waiting for them to edit their profile.
func MatchPosting(ctx context.Context, posting models.JobPosting) error {
	users, err := model.Query[models.User]().WhereNotNull("onboarded_at").WhereNe("role", models.RoleAdmin).Get(ctx)
	if err != nil {
		return fmt.Errorf("loading users to match: %w", err)
	}
	for _, user := range users {
		w, err := WorkspaceOf(ctx, &user)
		if err != nil {
			return err
		}
		fit := newFitProfile(w.ResumeOr(&user), w.MarketOr(), w.SearchOr()).score(posting)
		_, _, err = model.UpdateOrCreate[models.JobMatch](ctx,
			db.Values{"user_id": user.ID, "job_posting_id": posting.ID},
			db.Values{"score": fit.Score, "matched": db.NewJSON(fit.Matched), "missing": db.NewJSON(fit.Missing), "rationale": fit.Rationale},
		)
		if err != nil {
			return fmt.Errorf("storing match for posting %s: %w", posting.ID, err)
		}
	}

	return nil
}

// GoodMatch is the score from which a new job is worth telling the user about.
const GoodMatch = 60

// MatchNewJobs scores freshly crawled jobs for everyone who has finished
// onboarding, and tells each user how many good ones turned up.
func MatchNewJobs(ctx context.Context, source string) error {
	users, err := model.Query[models.User]().
		WhereNotNull("onboarded_at").
		WhereNull("suspended_at").
		Get(ctx)
	if err != nil {
		return fmt.Errorf("loading users to match: %w", err)
	}

	for _, user := range users {
		if user.IsAdmin() {
			continue
		}
		task := StartActivity(ctx, user.ID, models.ActivityFind, "Looking for new jobs", "Checked "+source+" for roles you want")
		before, err := goodMatches(ctx, user.ID)
		if err != nil {
			task.Fail("Couldn't load your matches")
			return err
		}
		workspace, err := WorkspaceOf(ctx, &user)
		if err != nil {
			task.Fail("Couldn't load your profile")
			return err
		}
		task.Step("Scoring the new jobs against your profile")
		if _, err := MatchJobs(ctx, &user, workspace); err != nil {
			task.Fail("Couldn't score the new jobs")
			return err
		}
		after, err := goodMatches(ctx, user.ID)
		if err != nil {
			task.Fail("Couldn't load your matches")
			return err
		}
		if found := after - before; found > 0 {
			task.Done("Found " + plural(found, "new job") + " that fit you")
		} else {
			task.Done("Nothing new that fits you this time")
		}
	}

	return nil
}

func goodMatches(ctx context.Context, userID int64) (int, error) {
	n, err := model.Query[models.JobMatch]().WhereEq("user_id", userID).WhereGe("score", GoodMatch).Count(ctx)
	return int(n), err
}
