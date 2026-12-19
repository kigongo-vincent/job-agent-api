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
	profile := newFitProfile(w.ResumeOr(user), w.MarketOr(), w.SearchOr())
	good := 0
	matches := make([]models.JobMatch, len(postings))
	for i, posting := range postings {
		fit := profile.score(posting)
		if fit.Score >= GoodMatch {
			good++
		}
		matches[i] = models.JobMatch{
			UserID: user.ID, JobPostingID: posting.ID, Score: fit.Score,
			Matched: db.NewJSON(fit.Matched), Missing: db.NewJSON(fit.Missing), Rationale: fit.Rationale,
		}
	}
	// One order for every writer, so two crawls never wait on each other's rows.
	slices.SortFunc(matches, func(a, b models.JobMatch) int { return strings.Compare(a.JobPostingID, b.JobPostingID) })
	for batch := range slices.Chunk(matches, 500) {
		if _, err := model.Upsert(ctx, batch, []string{"user_id", "job_posting_id"}, "score", "matched", "missing", "rationale"); err != nil {
			return good, fmt.Errorf("storing matches: %w", err)
		}
	}

	return good, nil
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
		p.skills = append(p.skills, skillKey(skill.Name))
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

// skillKey is the same for every spelling of a skill.
func skillKey(name string) string { return strings.ToLower(skills.Canonical(name)) }

// score weighs skills most, then the title, then where and how the work happens.
func (p fitProfile) score(posting models.JobPosting) fit {
	result := fit{Matched: []string{}, Missing: []string{}}
	for _, skill := range posting.Skills.V {
		if slices.Contains(p.skills, skillKey(skill)) {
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
