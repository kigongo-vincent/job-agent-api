// Package jobs lists the postings matched to the user and records what they think of them.
package jobs

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support/apierror"
)

var tabs = []string{"all", "new", "saved", "flagged"}

type Filters struct {
	Filter    string `json:"filter"`
	Q         string `json:"q"`
	WorkModes string `json:"workModes"`
	Channels  string `json:"channels"`
	// Ways are how to apply: njia, email, site, board, or self.
	Ways         string `json:"ways"`
	MinScore     int    `json:"minScore"`
	Posted       string `json:"posted"`
	SalaryListed bool   `json:"salaryListed"`
	ClosingSoon  bool   `json:"closingSoon"`
	// ShowApplied lists the jobs already applied to as well.
	ShowApplied bool   `json:"showApplied"`
	Sort        string `json:"sort"`
	Cursor      string `json:"cursor"`
	Limit       int    `json:"limit"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Filter, rule.In("", "all", "new", "saved", "flagged")),
		rule.Field(&f.Q, rule.Max(200)),
		rule.Field(&f.MinScore, rule.Min(0), rule.Max(100)),
		rule.Field(&f.Posted, rule.In("", "any", "1d", "7d", "30d")),
		rule.Field(&f.Sort, rule.In("", "fit", "newest", "closing", "company")),
		rule.Field(&f.Limit, rule.Min(0), rule.Max(50)),
	)
}

type Change struct {
	State    *string                       `json:"state"`
	Feedback validation.Sometimes[*string] `json:"feedback"`
}

func (f *Change) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.State, rule.In("new", "saved", "applied", "skipped")))
}

// Index returns one page of the user's matches, best first unless asked, with a count per tab.
func Index(r *web.Request) *web.Response {
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)

	workspace, err := actions.WorkspaceOf(r, user)
	if err != nil {
		return web.Fail(err)
	}
	settings := workspace.SettingsOr()

	matches, err := model.Query[models.JobMatch]().
		With("job_posting.company").
		WhereEq("user_id", user.ID).
		OrderByRaw("blocker is not null").
		// Among jobs that fit about equally well, the easiest to apply to first.
		OrderByRaw("score / 5 desc").
		OrderByRaw(actions.DirectFirst).
		OrderByDesc("score").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	var blocked []string
	if settings.HideBlocked {
		for _, company := range settings.Blocklist {
			blocked = append(blocked, strings.ToLower(company))
		}
	}

	now := date.Now(r)
	visible := []actions.Job{}
	listed := map[string]bool{}
	for _, match := range matches {
		// Hidden or not, an applied job hides its other listings.
		if match.State == "applied" {
			listed[roleOf(match.JobPosting.Company.Name, match.JobPosting.Title)] = true
		}
	}
	for _, match := range matches {
		job := actions.JobOf(match)
		if job.State == "new" && job.Deadline != nil && job.Deadline.Before(now) {
			continue
		}
		// Jobs in another line of work are only worth showing to someone who
		// searches for them.
		if job.State == "new" && strings.TrimSpace(filters.Q) == "" && job.OtherWork() {
			continue
		}
		// The same role posted twice shows once, unless the user acted on both.
		role := roleOf(job.Company, job.Title)
		if listed[role] && job.State == "new" {
			continue
		}
		if !slices.Contains(blocked, strings.ToLower(job.Company)) && filters.keeps(job, now) {
			listed[role] = true
			visible = append(visible, job)
		}
	}

	counts := map[string]int{}
	for _, tab := range tabs {
		counts[tab] = len(slices.DeleteFunc(slices.Clone(visible), func(j actions.Job) bool { return !inTab(j, tab) }))
	}
	tab := cmp.Or(filters.Filter, "all")
	inView := slices.DeleteFunc(visible, func(j actions.Job) bool { return !inTab(j, tab) })

	sortJobs(inView, filters.Sort)

	from, _ := strconv.Atoi(filters.Cursor)
	from = min(max(from, 0), len(inView))
	to := min(from+cmp.Or(filters.Limit, 10), len(inView))
	var next *string
	if to < len(inView) {
		next = new(strconv.Itoa(to))
	}

	return web.JSON(map[string]any{"items": inView[from:to], "counts": counts, "nextCursor": next})
}

func roleOf(company, title string) string { return strings.ToLower(company + "|" + title) }

// sortJobs reorders jobs that are best first. Equal ones stay that way.
func sortJobs(jobs []actions.Job, by string) {
	switch by {
	case "newest":
		slices.SortStableFunc(jobs, func(a, b actions.Job) int { return b.PostedAt.Compare(a.PostedAt) })
	case "closing":
		// Without a deadline there's no hurry, so those come last.
		slices.SortStableFunc(jobs, func(a, b actions.Job) int {
			switch {
			case a.Deadline == nil && b.Deadline == nil:
				return 0
			case a.Deadline == nil:
				return 1
			case b.Deadline == nil:
				return -1
			}
			return a.Deadline.Compare(*b.Deadline)
		})
	case "company":
		slices.SortStableFunc(jobs, func(a, b actions.Job) int {
			return strings.Compare(strings.ToLower(a.Company), strings.ToLower(b.Company))
		})
	}
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	match, err := find(r, user)
	if err != nil {
		return web.Fail(err)
	}
	detail, err := actions.JobDetailOf(r, user, match)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(detail)
}

// Update saves or skips a job, or records a thumbs up or down for matching.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Change]()
	if err != nil {
		return web.Fail(err)
	}
	match, err := find(r, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}

	values := db.Values{}
	if form.State != nil {
		values["state"] = *form.State
	}
	if feedback, sent := form.Feedback.Get(); sent {
		if feedback != nil && *feedback != "up" && *feedback != "down" {
			return web.Invalid("feedback", "Feedback must be up, down, or null.")
		}
		values["feedback"] = feedback
	}
	if len(values) > 0 {
		if err := model.Update(r, &match, values); err != nil {
			return web.Fail(err)
		}
	}

	return web.JSON(actions.JobOf(match))
}

func find(r *web.Request, user *models.User) (models.JobMatch, error) {
	match, err := actions.MatchOf(r, user, r.PathValue("job"))
	if db.IsNotFound(err) {
		return match, apierror.ErrNotFound
	}

	return match, err
}

func inTab(job actions.Job, tab string) bool {
	switch tab {
	case "new":
		return job.State == "new" && len(job.Flags) == 0 && job.Blocker == nil
	case "saved":
		return job.State == "saved"
	case "flagged":
		return len(job.Flags) > 0
	}

	return job.State != "skipped"
}

// wayOf groups what applying takes, as actions.Ease says, for the filter.
var wayOf = map[string]string{"form": "njia", "email": "email", "site": "site", "advert": "board", "account": "board", "self": "self", "hand": "self", "email_page": "self"}

func (f Filters) keeps(job actions.Job, now time.Time) bool {
	if job.State == "applied" && !f.ShowApplied {
		return false
	}
	if q := strings.ToLower(strings.TrimSpace(f.Q)); q != "" {
		haystack := append([]string{job.Title, job.Company, job.Location}, append(job.Matched, job.Missing...)...)
		if !slices.ContainsFunc(haystack, func(v string) bool { return strings.Contains(strings.ToLower(v), q) }) {
			return false
		}
	}
	if modes := split(f.WorkModes); len(modes) > 0 && !slices.Contains(modes, job.WorkMode) {
		return false
	}
	if channels := split(f.Channels); len(channels) > 0 && !slices.Contains(channels, job.Channel) {
		return false
	}
	if ways := split(f.Ways); len(ways) > 0 && !slices.Contains(ways, wayOf[job.Ease]) {
		return false
	}
	if job.Score < f.MinScore {
		return false
	}
	if days, ok := map[string]int{"1d": 1, "7d": 7, "30d": 30}[f.Posted]; ok && now.Sub(job.PostedAt) > time.Duration(days)*24*time.Hour {
		return false
	}
	if f.SalaryListed && job.Salary == nil {
		return false
	}
	if f.ClosingSoon && (job.Deadline == nil || job.Deadline.Sub(now) > 7*24*time.Hour) {
		return false
	}

	return true
}

func split(csv string) []string {
	return slices.DeleteFunc(strings.Split(csv, ","), func(s string) bool { return s == "" })
}
