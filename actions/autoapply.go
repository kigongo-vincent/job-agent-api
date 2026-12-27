package actions

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/models"
)

// IsPaused reports whether the user has stopped all sending for now.
func IsPaused(ctx context.Context, s models.Settings) bool {
	return s.Paused && (s.PausedUntil == nil || s.PausedUntil.After(date.Now(ctx)))
}

// AutoScore is the lowest fit the agent applies to without asking. It's false
// when the user wants to approve everything themselves.
func AutoScore(a models.Autonomy) (int, bool) {
	switch a.Level {
	case "threshold":
		return a.Threshold, true
	case "autonomous":
		return pickScore(a.Pick), true
	}

	return 0, false
}

// pickScore is the lowest fit for how picky the user wants the agent to be. A
// score they set themselves goes before it.
func pickScore(pick string) int {
	switch pick {
	case models.PickAny:
		return 0
	case models.PickBroad:
		return FairMatch
	case models.PickClose:
		return 70
	case models.PickExact:
		return 80
	}

	return GoodMatch
}

// pickRule is what else a job match must meet, whatever its score: a high one
// can hide a role or level that's a bit off.
func pickRule(pick string) string {
	var settled []string
	switch pick {
	case models.PickAny:
		// Any score, but never another line of work.
		return `not exists (select 1 from jsonb_array_elements(checks) c where c->>'name' = 'Role' and c->>'answer' = 'no')`
	case models.PickClose:
		settled = []string{"Role", "Level"}
	case models.PickExact:
		settled = []string{"Role", "Level", "Skills", "Experience"}
	default:
		return "true"
	}

	return fmt.Sprintf(`not exists (select 1 from jsonb_array_elements(checks) c
		where c->>'name' in ('%s') and c->>'answer' in ('partly', 'no'))`, strings.Join(settled, "', '"))
}

// SendsAlone reports whether the user lets the agent email without asking.
func SendsAlone(s models.Settings) bool {
	_, auto := AutoScore(s.Autonomy)

	return auto && s.Autonomy.Channels.Email
}

// MaySendAlone reports whether a finished application may go out without the
// user's approval.
func MaySendAlone(ctx context.Context, user *models.User, s models.Settings, application *models.Application) bool {
	if !SendsAlone(s) || IsPaused(ctx, s) || !user.GoogleGrants.V.GmailSend || user.GoogleToken == nil {
		return false
	}
	if application.Stage != "draft" || application.Draft == nil || application.Missing > 0 || application.Channel != "email" || isBlocked(s, application.Company) {
		return false
	}
	to := deref(application.Draft.V.To)

	return to != "" && !isFreeMail(to)
}

// MaySubmitFormAlone reports whether a finished web form may be sent without
// the user's approval.
func MaySubmitFormAlone(ctx context.Context, s models.Settings, application *models.Application) bool {
	_, auto := AutoScore(s.Autonomy)
	if !auto || !s.Autonomy.Channels.Forms || !s.Autonomy.Channels.SubmitForms || IsPaused(ctx, s) {
		return false
	}
	// Once the user has touched it, it waits for them.
	return application.Stage == "draft" && application.UpdatedBy == "system" && application.Missing == 0 && FormAddress(application) != "" && !isBlocked(s, application.Company)
}

func isBlocked(s models.Settings, company string) bool {
	return slices.ContainsFunc(s.Blocklist, func(b string) bool {
		b = strings.TrimSpace(b)
		return b != "" && strings.EqualFold(b, strings.TrimSpace(company))
	})
}

// AutoApplyUsers are the people whose agent applies on its own.
func AutoApplyUsers(ctx context.Context) ([]int64, error) {
	workspaces, err := model.Query[models.Workspace]().
		WhereRaw("settings->'autonomy'->>'level' in ('threshold', 'autonomous')").
		WhereRaw("user_id in (select id from users where onboarded_at is not null and suspended_at is null and role <> 'admin')").
		Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("loading users to apply for: %w", err)
	}
	var ids []int64
	for _, w := range workspaces {
		if !IsPaused(ctx, w.SettingsOr()) {
			ids = append(ids, w.UserID)
		}
	}

	return ids, nil
}

// answersAll reports whether forms go out with AI's answers to everything, the
// personal questions included.
func answersAll(s models.Settings) bool {
	_, auto := AutoScore(s.Autonomy)

	return auto && s.Autonomy.Channels.Forms && s.Autonomy.Channels.SubmitForms && s.Autonomy.Channels.AnswerAll
}

// SendAllowance is how many more applications may go out today, within the
// daily and weekly caps.
func SendAllowance(ctx context.Context, userID int64, s models.Settings) (int, error) {
	return allowance(ctx, userID, s)
}

// startsPerSend is how many applications the agent may start in a day for each
// one it may send, as many turn out to need the user.
const startsPerSend = 3

// PrepareAllowance is how many more applications the agent may start today.
// Those on their way count as sent. Those waiting for the user don't, or a few
// would stop the agent for a week, but they can't pile up without end either.
func PrepareAllowance(ctx context.Context, userID int64, s models.Settings) (int, error) {
	left, err := allowance(ctx, userID, s)
	if err != nil || left == 0 {
		return 0, err
	}
	today := func() *model.Builder[models.Application] {
		return model.Query[models.Application]().
			WhereEq("user_id", userID).
			WhereNe("channel", "manual").
			WhereGe("created_at", date.Now(ctx).Add(-24*time.Hour))
	}
	started, err := today().Count(ctx)
	if err != nil {
		return 0, fmt.Errorf("counting started applications: %w", err)
	}
	underway, err := today().
		WhereEq("stage", "draft").
		WhereEq("missing", 0).
		WhereNull("submitted_at").
		WhereRaw("coalesce(draft->'form'->>'status', '') not in (?, ?, ?, ?)", models.FormNeedsYou, models.FormBlocked, models.FormFailed, models.FormUnsure).
		Count(ctx)
	if err != nil {
		return 0, fmt.Errorf("counting applications under way: %w", err)
	}

	return max(min(left-int(underway), startsPerSend*s.Autonomy.DailyCap-int(started)), 0), nil
}

func allowance(ctx context.Context, userID int64, s models.Settings) (int, error) {
	now := date.Now(ctx)
	left := s.Autonomy.DailyCap
	for _, limit := range []struct {
		cap    int
		window time.Duration
	}{{s.Autonomy.DailyCap, 24 * time.Hour}, {s.WeeklyCap, 7 * 24 * time.Hour}} {
		used, err := model.Query[models.Application]().
			WhereEq("user_id", userID).
			WhereNe("channel", "manual").
			WhereGe("submitted_at", now.Add(-limit.window)).
			Count(ctx)
		if err != nil {
			return 0, fmt.Errorf("counting applications: %w", err)
		}
		left = min(left, limit.cap-int(used))
	}

	return max(left, 0), nil
}

// DirectFirst orders matches whose link opens the employer's own form before
// those that only lead to a job board's advert.
const DirectFirst = `not exists (select 1 from job_postings p where p.id = job_matches.job_posting_id and p.source in ('Greenhouse', 'Lever', 'Ashby'))`

// JobsToApplyTo are the best new matches the agent may apply to on its own:
// a good enough fit, no scam signs, still open, not blocked or applied to.
func JobsToApplyTo(ctx context.Context, user *models.User, s models.Settings, limit int) ([]models.JobMatch, error) {
	score, auto := AutoScore(s.Autonomy)
	if !auto || limit <= 0 {
		return nil, nil
	}
	var channels []string
	if s.Autonomy.Channels.Email && user.GoogleGrants.V.GmailSend && user.GoogleToken != nil {
		channels = append(channels, "email")
	}
	if s.Autonomy.Channels.Forms {
		channels = append(channels, "form", "ats")
	}
	if len(channels) == 0 {
		return nil, nil
	}

	matches, err := model.Query[models.JobMatch]().
		With("job_posting.company").
		WhereEq("user_id", user.ID).
		WhereIn("state", []string{"new", "saved"}).
		WhereGe("score", score).
		WhereRaw(pickRule(s.Autonomy.Pick)).
		WhereNull("blocker").
		WhereRaw(`job_posting_id in (select id from job_postings where jsonb_array_length(flags) = 0 and (deadline is null or deadline > ?))`, date.Now(ctx)).
		WhereRaw("job_posting_id not in (select job_posting_id from applications where user_id = ? and job_posting_id is not null)", user.ID).
		// The same role may also be listed by another source.
		WhereRaw(`not exists (select 1 from job_postings p join job_postings q on q.fingerprint = p.fingerprint
			join applications a on a.job_posting_id = q.id where p.id = job_matches.job_posting_id and a.user_id = ?)`, user.ID).
		OrderByDesc("score").
		OrderByRaw(DirectFirst).
		// Many are dropped below, for how they take applications.
		Limit(2000).
		Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("loading jobs to apply to: %w", err)
	}
	roles := map[string]bool{}
	matches = slices.DeleteFunc(matches, func(m models.JobMatch) bool {
		if !slices.Contains(channels, applicationChannel(m.JobPosting.Channel)) || isBlocked(s, m.JobPosting.Company.Name) {
			return true
		}
		print := deref(m.JobPosting.Fingerprint)
		again := print != "" && roles[print]
		roles[print] = true
		return again
	})

	return matches[:min(limit, len(matches))], nil
}

// ReadyDrafts are finished applications the agent prepared that nobody has
// touched since. One the user edited, or pulled back, waits for them.
func ReadyDrafts(ctx context.Context, userID int64) ([]models.Application, error) {
	return model.Query[models.Application]().
		WhereEq("user_id", userID).
		WhereEq("stage", "draft").
		WhereEq("channel", "email").
		WhereEq("missing", 0).
		WhereEq("updated_by", "system").
		WhereNull("detail").
		WhereNotNull("draft").
		Oldest("created_at").
		Get(ctx)
}

// MayApplyStill checks a waiting draft against today's settings and its job:
// the fit, the deadline and scam signs may have changed since it was prepared.
func MayApplyStill(ctx context.Context, user *models.User, s models.Settings, application *models.Application) (bool, error) {
	if !MaySendAlone(ctx, user, s, application) {
		return false, nil
	}

	return stillFits(ctx, user, s, application)
}

// ReadyForms are web forms the agent read and answered, but couldn't send yet
// because of the day's limit or a pause.
func ReadyForms(ctx context.Context, user *models.User, s models.Settings) ([]models.Application, error) {
	waiting, err := model.Query[models.Application]().
		WhereEq("user_id", user.ID).
		WhereEq("stage", "draft").
		WhereEq("missing", 0).
		WhereEq("updated_by", "system").
		WhereRaw("draft->'form'->>'status' = ?", models.FormReady).
		Oldest("created_at").
		Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("loading answered forms: %w", err)
	}
	var ready []models.Application
	for i := range waiting {
		if !MaySubmitFormAlone(ctx, s, &waiting[i]) || FormOpen(ctx, &waiting[i]) != nil {
			continue
		}
		fits, err := stillFits(ctx, user, s, &waiting[i])
		if err != nil {
			return nil, err
		}
		if fits {
			ready = append(ready, waiting[i])
		}
	}

	return ready, nil
}

func stillFits(ctx context.Context, user *models.User, s models.Settings, application *models.Application) (bool, error) {
	if application.JobPostingID == nil {
		return false, nil
	}
	score, _ := AutoScore(s.Autonomy)

	return model.Query[models.JobMatch]().
		WhereEq("user_id", user.ID).
		WhereEq("job_posting_id", *application.JobPostingID).
		WhereGe("score", score).
		WhereRaw(pickRule(s.Autonomy.Pick)).
		WhereNull("blocker").
		WhereRaw(`job_posting_id in (select id from job_postings where jsonb_array_length(flags) = 0 and (deadline is null or deadline > ?))`, date.Now(ctx)).
		Exists(ctx)
}
