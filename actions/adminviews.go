package actions

import (
	"context"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/pagination"

	"app/models"
)

// AdminPage is one page of an admin list.
type AdminPage[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
}

// filter collects SQL conditions and their arguments.
type filter struct {
	where []string
	args  []any
}

func (f *filter) add(cond string, args ...any) {
	f.where = append(f.where, cond)
	f.args = append(f.args, args...)
}

func (f *filter) search(q string, columns ...string) {
	q = strings.TrimSpace(q)
	if q == "" {
		return
	}
	like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%"
	parts := make([]string, len(columns))
	args := make([]any, len(columns))
	for i, c := range columns {
		parts[i] = c + " ilike ?"
		args[i] = like
	}
	f.add("("+strings.Join(parts, " or ")+")", args...)
}

func (f *filter) sql() string {
	if len(f.where) == 0 {
		return ""
	}
	return " where " + strings.Join(f.where, " and ")
}

// list runs a page of query (which selects from "from ...") and its count.
func list[T any](ctx context.Context, page pagination.Page, columns, from, order string, f filter) (AdminPage[T], error) {
	total, err := db.SelectOne[int](ctx, "select count(*) "+from+f.sql(), f.args...)
	if err != nil {
		return AdminPage[T]{}, err
	}
	args := append(append([]any{}, f.args...), page.Size, page.Offset())
	items, err := db.Select[T](ctx, "select "+columns+" "+from+f.sql()+" order by "+order+" limit ? offset ?", args...)
	if err != nil {
		return AdminPage[T]{}, err
	}
	if items == nil {
		items = []T{}
	}

	return AdminPage[T]{Items: items, Total: total, Page: max(page.Number, 1), PageSize: page.Size}, nil
}

/* ── Users ─────────────────────────────────────────────────────────────── */

type AdminUser struct {
	ID           string              `json:"id"`
	Name         string              `json:"name"`
	Email        string              `json:"email"`
	AvatarURL    *string             `json:"avatarUrl"`
	Role         string              `json:"role"`
	Status       string              `json:"status"`
	Provider     string              `json:"provider"`
	Onboarded    bool                `json:"onboarded"`
	Grants       models.GoogleGrants `json:"grants"`
	Applications int                 `json:"applications"`
	CreatedAt    time.Time           `json:"createdAt"`
	LastSeenAt   *time.Time          `json:"lastSeenAt"`
}

type adminUserRow struct {
	ID              int64
	Name            string
	Email           string
	AvatarURL       *string
	Role            string
	Provider        *string
	EmailVerifiedAt *time.Time
	SuspendedAt     *time.Time
	OnboardedAt     *time.Time
	LastSeenAt      *time.Time
	CreatedAt       time.Time
	GoogleGrants    db.JSON[models.GoogleGrants]
	Applications    int
}

func (u adminUserRow) view() AdminUser {
	status := "active"
	switch {
	case u.SuspendedAt != nil:
		status = "suspended"
	case u.EmailVerifiedAt == nil:
		status = "pending"
	}
	provider := "email"
	if u.Provider != nil {
		provider = *u.Provider
	}

	return AdminUser{
		ID: strconv.FormatInt(u.ID, 10), Name: u.Name, Email: u.Email, AvatarURL: u.AvatarURL, Role: u.Role,
		Status: status, Provider: provider, Onboarded: u.OnboardedAt != nil, Grants: u.GoogleGrants.V,
		Applications: u.Applications, CreatedAt: u.CreatedAt, LastSeenAt: u.LastSeenAt,
	}
}

const adminUserColumns = `u.id, u.name, u.email, u.avatar_url, u.role, u.provider, u.email_verified_at, u.suspended_at,
	u.onboarded_at, u.last_seen_at, u.created_at, u.google_grants,
	(select count(*) from applications a where a.user_id = u.id) as applications`

// AdminUsers lists accounts matching q and status (active, pending, suspended, admins).
func AdminUsers(ctx context.Context, page pagination.Page, q, status string) (AdminPage[AdminUser], error) {
	var f filter
	f.search(q, "u.name", "u.email")
	switch status {
	case "active":
		f.add("u.email_verified_at is not null and u.suspended_at is null")
	case "pending":
		f.add("u.email_verified_at is null")
	case "suspended":
		f.add("u.suspended_at is not null")
	case "admins":
		f.add("u.role = ?", models.RoleAdmin)
	}
	rows, err := list[adminUserRow](ctx, page, adminUserColumns, "from users u", "u.created_at desc, u.id desc", f)
	if err != nil {
		return AdminPage[AdminUser]{}, err
	}

	return AdminPage[AdminUser]{Items: mapSlice(rows.Items, adminUserRow.view), Total: rows.Total, Page: rows.Page, PageSize: rows.PageSize}, nil
}

// AdminUserOf reads one account the way the admin lists show it.
func AdminUserOf(ctx context.Context, id int64) (AdminUser, error) {
	row, err := db.SelectOne[adminUserRow](ctx, "select "+adminUserColumns+" from users u where u.id = ?", id)
	return row.view(), err
}

/* ── Jobs and companies ────────────────────────────────────────────────── */

type AdminJob struct {
	ID               string     `json:"id"`
	Title            string     `json:"title"`
	CompanyID        string     `json:"companyId"`
	CompanyName      string     `json:"companyName"`
	Location         string     `json:"location"`
	WorkMode         string     `json:"workMode"`
	Salary           *string    `json:"salary"`
	Source           string     `json:"source"`
	Channel          string     `json:"channel"`
	ApplyEmail       *string    `json:"applyEmail"`
	ApplyURL         *string    `json:"applyUrl"`
	PostedAt         time.Time  `json:"postedAt"`
	Deadline         *time.Time `json:"deadline"`
	Summary          string     `json:"summary"`
	Skills           []string   `json:"skills"`
	Requirements     []string   `json:"requirements"`
	Responsibilities []string   `json:"responsibilities"`
	Benefits         []string   `json:"benefits"`
	Applications     int        `json:"applications"`
	Matches          int        `json:"matches"`
}

type adminJobRow struct {
	ID               string
	Title            string
	CompanyID        string
	CompanyName      string
	Location         string
	WorkMode         string
	Salary           *string
	Source           string
	Channel          string
	ApplyEmail       *string
	ApplyURL         *string
	PostedAt         time.Time
	Deadline         *time.Time
	Summary          string
	Skills           db.JSON[[]string]
	Requirements     db.JSON[[]string]
	Responsibilities db.JSON[[]string]
	Benefits         db.JSON[[]string]
	Applications     int
	Matches          int
}

func (j adminJobRow) view() AdminJob {
	return AdminJob{
		ID: j.ID, Title: j.Title, CompanyID: j.CompanyID, CompanyName: j.CompanyName, Location: j.Location, WorkMode: j.WorkMode,
		Salary: j.Salary, Source: j.Source, Channel: j.Channel, ApplyEmail: j.ApplyEmail, ApplyURL: j.ApplyURL,
		PostedAt: j.PostedAt, Deadline: j.Deadline, Summary: j.Summary,
		Skills: orEmpty(j.Skills.V), Requirements: orEmpty(j.Requirements.V), Responsibilities: orEmpty(j.Responsibilities.V), Benefits: orEmpty(j.Benefits.V),
		Applications: j.Applications, Matches: j.Matches,
	}
}

const adminJobColumns = `j.id, j.title, c.id as company_id, c.name as company_name, j.location, j.work_mode, j.salary, j.source,
	j.channel, j.apply_email, j.apply_url, j.posted_at, j.deadline, j.summary, j.skills, j.requirements, j.responsibilities, j.benefits,
	(select count(*) from applications a where a.job_posting_id = j.id) as applications,
	(select count(*) from job_matches m where m.job_posting_id = j.id) as matches`

const adminJobFrom = "from job_postings j join companies c on c.id = j.company_id"

// AdminJobs lists postings matching q; status is open, closed or empty for all.
func AdminJobs(ctx context.Context, page pagination.Page, q, status, companyID string) (AdminPage[AdminJob], error) {
	var f filter
	f.search(q, "j.title", "c.name", "j.location")
	switch status {
	case "open":
		f.add("(j.deadline is null or j.deadline > now())")
	case "closed":
		f.add("j.deadline <= now()")
	}
	if companyID != "" {
		f.add("c.id = ?", companyID)
	}
	rows, err := list[adminJobRow](ctx, page, adminJobColumns, adminJobFrom, "j.posted_at desc, j.id desc", f)
	if err != nil {
		return AdminPage[AdminJob]{}, err
	}

	return AdminPage[AdminJob]{Items: mapSlice(rows.Items, adminJobRow.view), Total: rows.Total, Page: rows.Page, PageSize: rows.PageSize}, nil
}

func AdminJobOf(ctx context.Context, id string) (AdminJob, error) {
	row, err := db.SelectOne[adminJobRow](ctx, "select "+adminJobColumns+" "+adminJobFrom+" where j.id = ?", id)
	return row.view(), err
}

type AdminCompany struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Logo         *string   `json:"logo"`
	Tagline      string    `json:"tagline"`
	About        string    `json:"about"`
	Industry     string    `json:"industry"`
	Size         string    `json:"size"`
	Founded      *int      `json:"founded"`
	Headquarters string    `json:"headquarters"`
	Website      *string   `json:"website"`
	Verified     bool      `json:"verified"`
	Jobs         int       `json:"jobs"`
	Applications int       `json:"applications"`
	CreatedAt    time.Time `json:"createdAt"`
}

const adminCompanyColumns = `c.id, c.name, c.logo, c.tagline, c.about, c.industry, c.size, c.founded, c.headquarters, c.website, c.verified, c.created_at,
	(select count(*) from job_postings j where j.company_id = c.id) as jobs,
	(select count(*) from applications a join job_postings j on j.id = a.job_posting_id where j.company_id = c.id) as applications`

func AdminCompanies(ctx context.Context, page pagination.Page, q string) (AdminPage[AdminCompany], error) {
	var f filter
	f.search(q, "c.name", "c.industry", "c.headquarters")
	return list[AdminCompany](ctx, page, adminCompanyColumns, "from companies c", "c.name asc", f)
}

func AdminCompanyOf(ctx context.Context, id string) (AdminCompany, error) {
	return db.SelectOne[AdminCompany](ctx, "select "+adminCompanyColumns+" from companies c where c.id = ?", id)
}

/* ── Applications and feedback ─────────────────────────────────────────── */

type AdminApplication struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Company   string    `json:"company"`
	Stage     string    `json:"stage"`
	Channel   string    `json:"channel"`
	UserID    string    `json:"userId"`
	UserName  string    `json:"userName"`
	UserEmail string    `json:"userEmail"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

const adminApplicationColumns = `a.id, a.title, a.company, a.stage, a.channel, a.created_at, a.updated_at,
	u.id::text as user_id, u.name as user_name, u.email as user_email`

func AdminApplications(ctx context.Context, page pagination.Page, q, stage, userID string) (AdminPage[AdminApplication], error) {
	var f filter
	f.search(q, "a.title", "a.company", "u.name", "u.email")
	if stage != "" {
		f.add("a.stage = ?", stage)
	}
	if id, err := strconv.ParseInt(userID, 10, 64); err == nil {
		f.add("a.user_id = ?", id)
	}
	return list[AdminApplication](ctx, page, adminApplicationColumns, "from applications a join users u on u.id = a.user_id", "a.updated_at desc, a.id desc", f)
}

type AdminFeedback struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Message   string    `json:"message"`
	Page      *string   `json:"page"`
	UserID    *string   `json:"userId"`
	UserName  *string   `json:"userName"`
	UserEmail *string   `json:"userEmail"`
	CreatedAt time.Time `json:"createdAt"`
}

func AdminFeedbackList(ctx context.Context, page pagination.Page, q, kind string) (AdminPage[AdminFeedback], error) {
	var f filter
	f.search(q, "f.message", "u.email")
	if kind != "" {
		f.add("f.kind = ?", kind)
	}
	return list[AdminFeedback](ctx, page, `f.id, f.kind, f.message, f.page, f.created_at, u.id::text as user_id, u.name as user_name, u.email as user_email`,
		"from feedback f left join users u on u.id = f.user_id", "f.created_at desc", f)
}

/* ── Overview ──────────────────────────────────────────────────────────── */

type AdminTotals struct {
	Users            int `json:"users"`
	NewUsers7d       int `json:"newUsers7d"`
	ActiveUsers7d    int `json:"activeUsers7d"`
	Onboarded        int `json:"onboarded"`
	Pending          int `json:"pending"`
	Suspended        int `json:"suspended"`
	GoogleConnected  int `json:"googleConnected"`
	Jobs             int `json:"jobs"`
	OpenJobs         int `json:"openJobs"`
	Companies        int `json:"companies"`
	Applications     int `json:"applications"`
	ApplicationsSent int `json:"applicationsSent"`
	Interviews       int `json:"interviews"`
	Offers           int `json:"offers"`
	Feedback         int `json:"feedback"`
	FeedbackThisWeek int `json:"feedbackThisWeek"`
}

type DayCount struct {
	Day   time.Time `json:"day"`
	Count int       `json:"count"`
}

type LabelCount struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

type AdminOverview struct {
	Totals         AdminTotals     `json:"totals"`
	Signups        []DayCount      `json:"signups"`
	Applications   []DayCount      `json:"applications"`
	Stages         []LabelCount    `json:"stages"`
	Channels       []LabelCount    `json:"channels"`
	TopCompanies   []LabelCount    `json:"topCompanies"`
	RecentUsers    []AdminUser     `json:"recentUsers"`
	RecentFeedback []AdminFeedback `json:"recentFeedback"`
}

// AdminOverviewOf sums up the whole product for the last days days.
func AdminOverviewOf(ctx context.Context, days int) (AdminOverview, error) {
	var o AdminOverview
	var err error
	o.Totals, err = db.SelectOne[AdminTotals](ctx, `select
		(select count(*) from users) as users,
		(select count(*) from users where created_at > now() - interval '7 days') as new_users7d,
		(select count(*) from users where last_seen_at > now() - interval '7 days') as active_users7d,
		(select count(*) from users where onboarded_at is not null) as onboarded,
		(select count(*) from users where email_verified_at is null) as pending,
		(select count(*) from users where suspended_at is not null) as suspended,
		(select count(*) from users where google_token is not null) as google_connected,
		(select count(*) from job_postings) as jobs,
		(select count(*) from job_postings where deadline is null or deadline > now()) as open_jobs,
		(select count(*) from companies) as companies,
		(select count(*) from applications) as applications,
		(select count(*) from applications where submitted_at is not null) as applications_sent,
		(select count(*) from applications where stage = 'interview') as interviews,
		(select count(*) from applications where stage = 'offer') as offers,
		(select count(*) from feedback) as feedback,
		(select count(*) from feedback where created_at > now() - interval '7 days') as feedback_this_week`)
	if err != nil {
		return o, err
	}

	perDay := func(table string) ([]DayCount, error) {
		return db.Select[DayCount](ctx, `select d::timestamptz as day, count(t.created_at)::int as count
			from generate_series(current_date - (?::int - 1), current_date, interval '1 day') d
			left join `+table+` t on t.created_at::date = d::date
			group by d order by d`, days)
	}
	if o.Signups, err = perDay("users"); err != nil {
		return o, err
	}
	if o.Applications, err = perDay("applications"); err != nil {
		return o, err
	}
	if o.Stages, err = db.Select[LabelCount](ctx, "select stage as label, count(*)::int as count from applications group by stage order by count desc"); err != nil {
		return o, err
	}
	if o.Channels, err = db.Select[LabelCount](ctx, "select channel as label, count(*)::int as count from applications group by channel order by count desc"); err != nil {
		return o, err
	}
	if o.TopCompanies, err = db.Select[LabelCount](ctx, "select company as label, count(*)::int as count from applications group by company order by count desc, company limit 6"); err != nil {
		return o, err
	}

	recent, err := AdminUsers(ctx, pagination.Page{Number: 1, Size: 6}, "", "")
	if err != nil {
		return o, err
	}
	o.RecentUsers = recent.Items
	notes, err := AdminFeedbackList(ctx, pagination.Page{Number: 1, Size: 5}, "", "")
	if err != nil {
		return o, err
	}
	o.RecentFeedback = notes.Items

	o.Stages, o.Channels, o.TopCompanies = orEmpty(o.Stages), orEmpty(o.Channels), orEmpty(o.TopCompanies)
	return o, nil
}

func mapSlice[T, U any](items []T, fn func(T) U) []U {
	out := make([]U, len(items))
	for i, item := range items {
		out[i] = fn(item)
	}
	return out
}
