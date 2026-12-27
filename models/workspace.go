package models

import (
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Workspace holds one user's job search: their résumé, what and where to search,
// how the agent behaves, and how far onboarding got.
type Workspace struct {
	model.Model
	ID       string             `json:"id" db:",ulid"`
	UserID   int64              `json:"-"`
	Resume   *db.JSON[Resume]   `json:"resume"`
	Market   *db.JSON[Market]   `json:"market"`
	Search   *db.JSON[Search]   `json:"search"`
	Settings *db.JSON[Settings] `json:"settings"`
	// CommonAnswers is nil until the user has given some.
	CommonAnswers  *db.JSON[CommonAnswers] `json:"-"`
	OnboardingStep string                  `json:"onboardingStep" db:",default"`
	OnboardingDone db.JSON[[]string]       `json:"onboardingDone" db:",default"`
	CreatedAt      time.Time               `json:"created_at"`
	UpdatedAt      time.Time               `json:"updated_at"`
}

// OnboardingSteps are the onboarding screens, in order.
var OnboardingSteps = []string{"cv", "profile", "market", "roles", "autonomy", "connect", "done"}

// Advance marks step done and moves the current step forward, never backward.
func (w *Workspace) Advance(step string) {
	if !slices.Contains(w.OnboardingDone.V, step) {
		w.OnboardingDone.V = append(w.OnboardingDone.V, step)
	}

	at := slices.Index(OnboardingSteps, step)
	if at < 0 || at+1 >= len(OnboardingSteps) {
		return
	}
	if next := OnboardingSteps[at+1]; slices.Index(OnboardingSteps, next) > slices.Index(OnboardingSteps, w.OnboardingStep) {
		w.OnboardingStep = next
	}
}

// HasDone reports whether onboarding has passed step.
func (w *Workspace) HasDone(step string) bool {
	return slices.Contains(w.OnboardingDone.V, step)
}

// ResumeOr returns the résumé, or an empty one for a user who hasn't given one yet.
func (w *Workspace) ResumeOr(user *User) Resume {
	if w.Resume != nil {
		return w.Resume.V
	}

	return Resume{FullName: user.Name, Email: user.Email, Links: []Link{}, Skills: []Skill{}, Experience: []Experience{}, Education: []Education{}, Source: "manual"}
}

// MarketOr returns where the user searches, or a default until they choose.
func (w *Workspace) MarketOr() Market {
	if w.Market != nil {
		return w.Market.V
	}

	return Market{CountryCode: "UG", City: "Kampala", IncludeRemote: true, RemoteRegions: []string{"africa"}, TimezoneOverlapHours: 4, RelocationCountries: []string{}}
}

// SearchOr returns what the user searches for, or a default until they choose.
func (w *Workspace) SearchOr() Search {
	if w.Search != nil {
		return w.Search.V
	}

	return Search{Name: "My search", Titles: []string{}, Seniority: []string{"mid"}, WorkModes: []string{"remote", "hybrid"}, OpportunityTypes: []string{"job"}, SalaryCurrency: "UGX"}
}

// SettingsOr returns the agent's settings, or safe defaults: review everything, nothing paused.
func (w *Workspace) SettingsOr() Settings {
	if w.Settings != nil {
		return w.Settings.V
	}

	return Settings{
		Autonomy:      Autonomy{Level: "review", Threshold: 80, Channels: AutonomyChannels{Email: true, Forms: false}, DailyCap: 25},
		WeeklyCap:     150,
		UndoMinutes:   10,
		Blocklist:     []string{},
		Notifications: Notifications{Drafts: true, Sent: true, Replies: true, Interviews: true, DailyDigest: false},
	}
}

// AnswersOr returns what the user answers on every form, or nothing yet.
func (w *Workspace) AnswersOr() CommonAnswers {
	if w.CommonAnswers != nil {
		return w.CommonAnswers.V
	}

	return CommonAnswers{WorkCountries: []string{}, SalaryCurrency: "USD"}
}

// CommonAnswers are the personal things most forms ask, which nobody may guess.
// Whatever is empty is asked each time.
type CommonAnswers struct {
	PreferredName string `json:"preferredName"`
	Nationality   string `json:"nationality"`
	// WorkCountries are where they may work without sponsorship.
	WorkCountries []string `json:"workCountries"`
	NoticePeriod  string   `json:"noticePeriod"`
	// SalaryAmount is a month's pay before tax.
	SalaryAmount   *int64 `json:"salaryAmount"`
	SalaryCurrency string `json:"salaryCurrency"`
	Relocate       string `json:"relocate"`
	Travel         string `json:"travel"`
	Gender         string `json:"gender"`
	// KeepPrivate picks "prefer not to say" for ethnicity, disability and such.
	KeepPrivate bool `json:"keepPrivate"`
	// AgreePrivacy accepts the privacy notice a form can't be sent without.
	AgreePrivacy bool `json:"agreePrivacy"`
	// AllEmployers means the profile lists everyone they've worked for.
	AllEmployers bool `json:"allEmployers"`
}

// Resume is the structured profile built from a CV or typed in during onboarding.
type Resume struct {
	FullName    string       `json:"fullName"`
	Headline    string       `json:"headline"`
	Email       string       `json:"email"`
	Phone       string       `json:"phone"`
	City        string       `json:"city"`
	CountryCode string       `json:"countryCode"`
	Summary     string       `json:"summary"`
	Links       []Link       `json:"links"`
	Skills      []Skill      `json:"skills"`
	Experience  []Experience `json:"experience"`
	Education   []Education  `json:"education"`
	Source      string       `json:"source"`
}

type Link struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type Skill struct {
	Name  string `json:"name"`
	Years *int   `json:"years"`
}

type Experience struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Company    string   `json:"company"`
	Start      string   `json:"start"`
	End        *string  `json:"end"`
	Highlights []string `json:"highlights"`
}

type Education struct {
	ID     string  `json:"id"`
	School string  `json:"school"`
	Degree string  `json:"degree"`
	Start  string  `json:"start"`
	End    *string `json:"end"`
}

// Market is where the user looks for work.
type Market struct {
	CountryCode          string   `json:"countryCode"`
	City                 string   `json:"city"`
	IncludeRemote        bool     `json:"includeRemote"`
	RemoteRegions        []string `json:"remoteRegions"`
	TimezoneOverlapHours int      `json:"timezoneOverlapHours"`
	RelocationCountries  []string `json:"relocationCountries"`
}

// Search is what the user looks for.
type Search struct {
	Name             string   `json:"name"`
	Titles           []string `json:"titles"`
	Seniority        []string `json:"seniority"`
	WorkModes        []string `json:"workModes"`
	OpportunityTypes []string `json:"opportunityTypes"`
	SalaryFloor      *int64   `json:"salaryFloor"`
	SalaryCurrency   string   `json:"salaryCurrency"`
}

// Autonomy is how much the agent may do without asking.
type Autonomy struct {
	Level     string           `json:"level"`
	Threshold int              `json:"threshold"`
	Channels  AutonomyChannels `json:"channels"`
	DailyCap  int              `json:"dailyCap"`
	// Pick is how closely a job must match before the agent picks it itself.
	Pick string `json:"pick"`
}

// The values of Autonomy.Pick. Empty is the same as balanced.
const (
	PickAny      = "any"
	PickBroad    = "broad"
	PickBalanced = "balanced"
	PickClose    = "close"
	PickExact    = "exact"
)

type AutonomyChannels struct {
	Email bool `json:"email"`
	// Forms gets web forms ready: the questions read and the answers prepared.
	Forms bool `json:"forms"`
	// SubmitForms also fills them in and sends them.
	SubmitForms bool `json:"submitForms"`
	// AnswerAll also sends AI's answers to what the profile doesn't settle,
	// such as pay, without the user checking them.
	AnswerAll bool `json:"answerAll"`
}

type Settings struct {
	Autonomy      Autonomy      `json:"autonomy"`
	Paused        bool          `json:"paused"`
	PausedUntil   *time.Time    `json:"pausedUntil"`
	WeeklyCap     int           `json:"weeklyCap"`
	UndoMinutes   int           `json:"undoMinutes"`
	Blocklist     []string      `json:"blocklist"`
	HideBlocked   bool          `json:"hideBlocked"`
	Notifications Notifications `json:"notifications"`
}

type Notifications struct {
	Drafts      bool `json:"drafts"`
	Sent        bool `json:"sent"`
	Replies     bool `json:"replies"`
	Interviews  bool `json:"interviews"`
	DailyDigest bool `json:"dailyDigest"`
}
