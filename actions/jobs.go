package actions

import (
	"context"
	"regexp"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/applyby"
	"app/support/fit"
	"app/support/formfill"
	"app/support/jobpost"
)

// Job is a posting as one user sees it: the posting plus how well it fits them.
type Job struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Company     string     `json:"company"`
	CompanyLogo *string    `json:"companyLogo"`
	Location    string     `json:"location"`
	WorkMode    string     `json:"workMode"`
	Salary      *string    `json:"salary"`
	Source      string     `json:"source"`
	Channel     string     `json:"channel"`
	PostedAt    time.Time  `json:"postedAt"`
	Deadline    *time.Time `json:"deadline"`
	Score       int        `json:"score"`
	Matched     []string   `json:"matched"`
	Missing     []string   `json:"missing"`
	Rationale   string     `json:"rationale"`
	// Checks is what was compared to reach the score; Blocker is why the job is
	// out of reach, if it is.
	Checks  []fit.Check `json:"checks"`
	Blocker *string     `json:"blocker"`
	// ApplyBy is how the employer wants applications: email, site, hand, or
	// empty if the advert doesn\'t say.
	ApplyBy string `json:"applyBy"`
	// Ease is what applying takes, as Ease says.
	Ease     string   `json:"ease"`
	Flags    []string `json:"flags"`
	State    string   `json:"state"`
	Feedback *string  `json:"feedback"`
}

// openToAnyone titles programmes that take people from any field.
var openToAnyone = regexp.MustCompile(`(?i)\b(graduate|management) trainee|\b(trainee|graduate|internship) (program|programme|scheme)\b`)

// OtherWork reports whether the job is a different kind of role from every one
// the user wants.
func (j Job) OtherWork() bool {
	return !openToAnyone.MatchString(j.Title) && slices.ContainsFunc(j.Checks, func(c fit.Check) bool { return c.Name == "Role" && c.Answer == fit.No })
}

// JobDetail is the full posting, shown when the user opens a job.
type JobDetail struct {
	Job
	Summary string `json:"summary"`
	// Sections is the whole advert; empty for jobs added by hand.
	Sections []jobpost.Section `json:"sections"`
	// URL is the advert on the site it was found on, which some boards require
	// a link back to.
	URL              *string        `json:"url"`
	Responsibilities []string       `json:"responsibilities"`
	Requirements     []string       `json:"requirements"`
	Benefits         []string       `json:"benefits"`
	Profile          CompanyProfile `json:"profile"`
	// ApplyText is what the advert says about applying.
	ApplyText string `json:"applyText"`
}

type CompanyProfile struct {
	Name         string  `json:"name"`
	Logo         *string `json:"logo"`
	Tagline      string  `json:"tagline"`
	About        string  `json:"about"`
	Industry     string  `json:"industry"`
	Size         string  `json:"size"`
	Founded      *int    `json:"founded"`
	Headquarters string  `json:"headquarters"`
	Website      *string `json:"website"`
	Verified     bool    `json:"verified"`
	ReplyDays    *int    `json:"replyDays"`
	OpenRoles    int     `json:"openRoles"`
}

// howOf is how to apply to a posting. Those saved before adverts were read for
// it, or added by an admin, go by their channel alone.
func howOf(posting *models.JobPosting) applyby.How {
	how := applyby.How{}
	if posting.HowToApply != nil {
		how = posting.HowToApply.V
	}
	if posting.Channel == "email" {
		how.By = "email"
	}

	return how
}

// Ease is what applying takes, for users to see before they open a job: email,
// email_page when only the employer's page has the address, hand, what
// formfill.Reach says of a website, or empty if nothing is known.
func Ease(channel, by, address string) string {
	switch {
	case channel == "email":
		return "email"
	case by == "hand":
		return "hand"
	case by == "email":
		return "email_page"
	case address == "":
		return ""
	}

	return formfill.Reach(address)
}

// JobOf builds the user's view of a match. The match must have its posting and company loaded.
func JobOf(match models.JobMatch) Job {
	posting := match.JobPosting
	company := posting.Company

	return Job{
		ID:          posting.ID,
		Title:       posting.Title,
		Company:     company.Name,
		CompanyLogo: company.Logo,
		Location:    posting.Location,
		WorkMode:    posting.WorkMode,
		Salary:      posting.Salary,
		Source:      posting.Source,
		Channel:     posting.Channel,
		PostedAt:    posting.PostedAt,
		Deadline:    posting.Deadline,
		Score:       match.Score,
		Matched:     orEmpty(match.Matched.V),
		Missing:     orEmpty(match.Missing.V),
		Rationale:   match.Rationale,
		Checks:      orEmpty(match.Checks.V),
		Blocker:     match.Blocker,
		ApplyBy:     howOf(posting).By,
		Ease:        Ease(posting.Channel, howOf(posting).By, deref(posting.ApplyURL)),
		Flags:       orEmpty(posting.Flags.V),
		State:       match.State,
		Feedback:    match.Feedback,
	}
}

// MatchOf finds the user's match for a posting, with the posting and company loaded.
func MatchOf(ctx context.Context, user *models.User, postingID string) (models.JobMatch, error) {
	return model.Query[models.JobMatch]().
		With("job_posting.company").
		WhereEq("user_id", user.ID).
		WhereEq("job_posting_id", postingID).
		First(ctx)
}

// JobDetailOf adds the full posting and its company to a match.
func JobDetailOf(ctx context.Context, user *models.User, match models.JobMatch) (JobDetail, error) {
	posting := match.JobPosting
	company := posting.Company

	openRoles, err := model.Query[models.JobPosting]().WhereEq("company_id", company.ID).Count(ctx)
	if err != nil {
		return JobDetail{}, err
	}

	sections, err := AdvertOf(ctx, posting.ID)
	if err != nil {
		return JobDetail{}, err
	}

	return JobDetail{
		Job:              JobOf(match),
		Sections:         sections,
		URL:              posting.ApplyURL,
		ApplyText:        howOf(posting).Text,
		Summary:          posting.Summary,
		Responsibilities: orEmpty(posting.Responsibilities.V),
		Requirements:     orEmpty(posting.Requirements.V),
		Benefits:         orEmpty(posting.Benefits.V),
		Profile: CompanyProfile{
			Name:         company.Name,
			Logo:         company.Logo,
			Tagline:      company.Tagline,
			About:        company.About,
			Industry:     company.Industry,
			Size:         company.Size,
			Founded:      company.Founded,
			Headquarters: company.Headquarters,
			Website:      company.Website,
			Verified:     company.Verified,
			OpenRoles:    int(openRoles),
		},
	}, nil
}

// AdvertOf is a posting's whole advert, empty when only a summary was saved.
func AdvertOf(ctx context.Context, postingID string) ([]jobpost.Section, error) {
	body, err := model.Query[models.JobPostingBody]().WhereEq("id", postingID).First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return nil, err
	}

	return orEmpty(body.Sections.V), nil
}

func orEmpty[T any](items []T) []T {
	if items == nil {
		return []T{}
	}

	return items
}
