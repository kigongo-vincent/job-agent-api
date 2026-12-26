package actions

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"app/models"
	"app/support/fit"
	"app/support/formfill"
	"app/support/markets"
)

var (
	asksSponsor    = regexp.MustCompile(`(need|require|request|want)\w*\b.*(sponsor|visa|work permit)|sponsorship (required|needed)`)
	asksAuthorised = regexp.MustCompile(`(authori[sz]ed|eligible|right|permitted|allowed|entitled|able) to (legally )?work|legally (authori[sz]ed|able|work) .*work|work authori[sz]ation`)
	asksGender     = regexp.MustCompile(`\bgender\b|^sex$`)
	asksDiversity  = regexp.MustCompile(`\brace\b|ethnic|hispanic|latin[oax]\b|veteran|disabilit|disabled|neurodiver|sexual orientation|transgender|lgbt|religio`)
	asksPrivacy    = regexp.MustCompile(`privacy|data protection|gdpr|(process|retain|store|use|keep)\w* (of )?(my|your) (personal )?(data|information|details)`)
	asksMore       = regexp.MustCompile(`marketing|newsletter|\bsms\b|whatsapp|text messag|talent (pool|community|network)|future (opportunit|role|vacanc|job)|terms|arbitrat|background`)
	asksWorkedHere = regexp.MustCompile(`^(have|are|were|did) you\b.*\b(worked|work|employed|employee|consult\w*)\b`)
	asksSalary     = regexp.MustCompile(`(salary|compensation|remuneration|pay)\b.*(expect|desire|require|target)|(expect|desire|require|target)\w* .*(salary|compensation|remuneration|pay)\b|^(gross |net )?salary$`)
	declines       = regexp.MustCompile(`(?i)\bdecline|prefer not|rather not|(do not|don.?t) (wish|want) to|not to (say|disclose|answer|self)`)
)

// common is what the user told Njia once, for every form, or empty. It answers
// only what they said, and leaves a question that asks two things to them.
func (a applicant) common(f formfill.Field) string {
	label := strings.ToLower(f.Label)
	c := a.answers
	is := func(pattern string) bool { return regexp.MustCompile(pattern).MatchString(label) }

	switch {
	case asksSponsor.MatchString(label) || asksAuthorised.MatchString(label):
		return a.workRights(f, label)
	case asksGender.MatchString(label) && !is(`pronoun|transgender|same`):
		return genderOption(f.Options, c.Gender)
	case asksDiversity.MatchString(label):
		if c.KeepPrivate {
			return declining(f.Options)
		}
	case asksPrivacy.MatchString(label) && !asksMore.MatchString(label):
		if c.AgreePrivacy && f.Required {
			return agreeing(f)
		}
	case is(`nationality|citizenship|passport country|country of (citizenship|passport)|which passport`) && !is(`^(do|are|have) you`):
		return countryOption(f.Options, c.Nationality)
	case is(`notice period`) && !is(`^(do|are|have) you`), is(`when (can|could|would) you .*(start|join|available)|earliest start|available to start`):
		if f.Kind == "date" || f.Kind == "number" || c.NoticePeriod == "" {
			return ""
		}
		if len(f.Options) == 0 && !is(`notice period`) && !strings.HasPrefix(strings.ToLower(c.NoticePeriod), "immediate") {
			return c.NoticePeriod + " after an offer"
		}
		return c.NoticePeriod
	case asksSalary.MatchString(label) && !is(`current|previous|last`) && len(f.Options) == 0:
		return a.salary(f, label)
	case is(`relocat`) && is(`willing|able|open|happy|prepared|would you|can you`) && !is(`assist|support|package`):
		return yesNo(f, c.Relocate)
	case is(`travel`) && is(`willing|able|open|happy|prepared|would you|can you`):
		return yesNo(f, c.Travel)
	case asksWorkedHere.MatchString(label):
		return a.workedThere(f, label)
	}

	return ""
}

// workRights says whether the user may work in the place a question is about:
// the one it names, or else where the job is, or their home for remote work.
func (a applicant) workRights(f formfill.Field, label string) string {
	sponsor, authorised := asksSponsor.MatchString(label), asksAuthorised.MatchString(label)
	without := strings.Contains(label, "without")
	if len(a.answers.WorkCountries) == 0 || sponsor && authorised && !without || without && !authorised {
		return ""
	}
	home, _ := markets.Find(a.resume.CountryCode)
	place := f.Label
	switch {
	case regexp.MustCompile(`country (of|in which) (your |you )?(residence|live|reside)|country you (live|reside)|where you (live|reside)|current (location|country)|your country`).MatchString(label):
		place = home.Name
	case fit.NamesPlace(place):
	case a.posting != nil && fit.NamesPlace(a.posting.Location):
		place = a.posting.Location
	case a.posting != nil && a.posting.WorkMode == "remote":
		place = home.Name
	default:
		return ""
	}
	if place == "" {
		return ""
	}
	may := slices.ContainsFunc(a.answers.WorkCountries, func(country string) bool { return fit.Covers(place, country) })
	if sponsor && !without {
		may = !may
	}

	return yesNo(f, map[bool]string{true: "yes", false: "no"}[may])
}

func (a applicant) workedThere(f formfill.Field, label string) string {
	company := strings.ToLower(strings.TrimSpace(a.application.Company))
	if !regexp.MustCompile(`\b(us|here|this (company|organi[sz]ation))\b`).MatchString(label) && (company == "" || !strings.Contains(label, company)) {
		return ""
	}
	if slices.ContainsFunc(a.resume.Experience, func(e models.Experience) bool {
		at := strings.ToLower(e.Company)
		return company != "" && at != "" && (strings.Contains(at, company) || strings.Contains(company, at))
	}) {
		return yesNo(f, "yes")
	}
	if a.answers.AllEmployers {
		return yesNo(f, "no")
	}

	return ""
}

func (a applicant) salary(f formfill.Field, label string) string {
	c := a.answers
	if c.SalaryAmount == nil || *c.SalaryAmount <= 0 || c.SalaryCurrency == "" {
		return ""
	}
	if f.Kind != "number" {
		return fmt.Sprintf("%s %s a month before tax", c.SalaryCurrency, grouped(*c.SalaryAmount))
	}
	// A bare number means nothing unless the form says of what.
	about := label + " " + strings.ToLower(f.Hint)
	if !regexp.MustCompile(`\b` + strings.ToLower(c.SalaryCurrency) + `\b`).MatchString(about) {
		return ""
	}
	switch {
	case regexp.MustCompile(`annual|annum|year`).MatchString(about):
		return strconv.FormatInt(*c.SalaryAmount*12, 10)
	case strings.Contains(about, "month"):
		return strconv.FormatInt(*c.SalaryAmount, 10)
	}

	return ""
}

func (a applicant) homeCountry() string {
	country, _ := markets.Find(a.resume.CountryCode)

	return country.Name
}

func grouped(n int64) string {
	s := strconv.FormatInt(n, 10)
	for at := len(s) - 3; at > 0; at -= 3 {
		s = s[:at] + "," + s[at:]
	}

	return s
}

// yesNo is the only option that starts with yes or no, or the word itself when
// a box offers no list.
func yesNo(f formfill.Field, answer string) string {
	if answer == "" || f.Kind == "tick" || f.Kind == "number" || f.Kind == "date" {
		return ""
	}
	if len(f.Options) == 0 {
		return strings.ToUpper(answer[:1]) + answer[1:]
	}
	if option := pick(f.Options, answer); strings.EqualFold(option, answer) {
		return option
	}

	return only(f.Options, regexp.MustCompile(`(?i)^`+answer+`\b`))
}

func only(options []string, like *regexp.Regexp) string {
	found := ""
	for _, o := range options {
		if like.MatchString(o) {
			if found != "" {
				return ""
			}
			found = o
		}
	}

	return found
}

func declining(options []string) string { return only(options, declines) }

func genderOption(options []string, gender string) string {
	switch gender {
	case "female":
		return cmp.Or(pick(options, "female"), pick(options, "woman"))
	case "male":
		return cmp.Or(pick(options, "male"), pick(options, "man"))
	case "nonbinary":
		return only(options, regexp.MustCompile(`(?i)non.?binary`))
	case "private":
		return declining(options)
	}

	return ""
}

func agreeing(f formfill.Field) string {
	if f.Kind == "tick" {
		return "yes"
	}

	return only(f.Options, regexp.MustCompile(`(?i)^(yes|i (agree|consent|accept|acknowledge|confirm|have read)|agree|accept|acknowledged?|confirm(ed)?)\b`))
}

// countryOption also takes the word for its people: Uganda, Ugandan.
func countryOption(options []string, country string) string {
	if country == "" || len(options) == 0 {
		return country
	}
	if option := pick(options, country); option != "" {
		return option
	}
	if option := only(options, regexp.MustCompile(`(?i)^`+regexp.QuoteMeta(country))); option != "" {
		return option
	}
	// Long lists are cut short, so their box is searched instead.
	if len(options) >= 60 {
		return country
	}

	return ""
}
