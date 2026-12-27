// Package forms holds the validated request bodies that onboarding, the
// profile page, and settings share. Each matches its model's shape, so a valid
// form converts straight to the model type.
package forms

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/models"
)

type Resume struct {
	FullName    string              `json:"fullName"`
	Headline    string              `json:"headline"`
	Email       string              `json:"email"`
	Phone       string              `json:"phone"`
	City        string              `json:"city"`
	CountryCode string              `json:"countryCode"`
	Summary     string              `json:"summary"`
	Links       []models.Link       `json:"links"`
	Skills      []models.Skill      `json:"skills"`
	Experience  []models.Experience `json:"experience"`
	Education   []models.Education  `json:"education"`
	Source      string              `json:"source"`
}

func (f *Resume) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.FullName, rule.Required, rule.Max(255)),
		rule.Field(&f.Headline, rule.Max(255)),
		rule.Field(&f.Email, rule.Max(255)),
		rule.Field(&f.Phone, rule.Max(40)),
		rule.Field(&f.City, rule.Max(120)),
		rule.Field(&f.CountryCode, rule.Max(2)),
		rule.Field(&f.Summary, rule.Max(5000)),
		rule.Field(&f.Links, rule.Max(20)),
		rule.Field(&f.Skills, rule.Max(100)),
		rule.Field(&f.Experience, rule.Max(50)),
		rule.Field(&f.Education, rule.Max(20)),
		rule.Field(&f.Source, rule.Required, rule.In("cv", "manual")),
	)
}

type Market struct {
	CountryCode          string   `json:"countryCode"`
	City                 string   `json:"city"`
	IncludeRemote        bool     `json:"includeRemote"`
	RemoteRegions        []string `json:"remoteRegions"`
	TimezoneOverlapHours int      `json:"timezoneOverlapHours"`
	RelocationCountries  []string `json:"relocationCountries"`
}

func (f *Market) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CountryCode, rule.Max(2)),
		rule.Field(&f.City, rule.Max(120)),
		rule.Field(&f.RemoteRegions, rule.Each(rule.In("worldwide", "africa", "emea", "europe", "americas", "apac"))),
		rule.Field(&f.TimezoneOverlapHours, rule.Min(0), rule.Max(12)),
		rule.Field(&f.RelocationCountries, rule.Max(30), rule.Each(rule.Max(2))),
	)
}

type Search struct {
	Name             string   `json:"name"`
	Titles           []string `json:"titles"`
	Seniority        []string `json:"seniority"`
	WorkModes        []string `json:"workModes"`
	OpportunityTypes []string `json:"opportunityTypes"`
	SalaryFloor      *int64   `json:"salaryFloor"`
	SalaryCurrency   string   `json:"salaryCurrency"`
}

func (f *Search) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(120)),
		rule.Field(&f.Titles, rule.Max(20), rule.Each(rule.Max(120))),
		rule.Field(&f.Seniority, rule.Each(rule.In("intern", "junior", "mid", "senior", "lead"))),
		rule.Field(&f.WorkModes, rule.Each(rule.In("onsite", "hybrid", "remote"))),
		rule.Field(&f.OpportunityTypes, rule.Each(rule.In("job", "internship", "graduate_trainee", "fellowship", "freelance", "volunteer"))),
		rule.Field(&f.SalaryCurrency, rule.Max(3)),
	)
}

type Autonomy struct {
	Level     string                  `json:"level"`
	Threshold int                     `json:"threshold"`
	Channels  models.AutonomyChannels `json:"channels"`
	DailyCap  int                     `json:"dailyCap"`
	Pick      string                  `json:"pick"`
}

func (f *Autonomy) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Level, rule.Required, rule.In("manual", "review", "threshold", "autonomous")),
		rule.Field(&f.Threshold, rule.Min(0), rule.Max(100)),
		rule.Field(&f.Pick, rule.In("", models.PickAny, models.PickBroad, models.PickBalanced, models.PickClose, models.PickExact)),
		rule.Field(&f.DailyCap, rule.Min(0), rule.Max(200)),
	)
}
