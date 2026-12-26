package fit

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"app/support/skills"
)

// Job is a posting to compare.
type Job struct {
	Title    string
	Location string
	WorkMode string
	Salary   string
	Facts    Facts
}

// Person is who it's compared with, and what they want.
type Person struct {
	Skills []string
	Titles []string
	// Levels they want; empty for any.
	Levels []string
	// Years of relevant experience, or -1 if the profile doesn't show any.
	Years       float64
	WorkModes   []string
	City        string
	CountryCode string
	Country     string
	// UTC is how many hours ahead of UTC they are.
	UTC           int
	IncludeRemote bool
	Relocate      []string
	// LowestPay is the least they'd take a month, in Currency; 0 for no limit.
	LowestPay float64
	Currency  string
}

// Check is one thing that was compared, in words.
type Check struct {
	Name   string `json:"name"`
	Answer Answer `json:"answer"`
	Text   string `json:"text"`
}

// Result is how well a job fits. A job with a Blocker is one the person can't
// get or said they don't want, however well their skills match.
type Result struct {
	Score   int
	Matched []string
	Missing []string
	Blocker string
	Summary string
	Checks  []Check
}

const (
	// guessed is the most a job scores when its advert doesn't say enough to
	// judge. The agent only applies to those by itself if asked to pick broadly.
	guessed = 55
	// offCore is the most a job scores without the skill it's built around.
	offCore = 50
)

type tally struct {
	Result
	most float64
}

func (t *tally) check(name string, a Answer, text string) {
	t.Checks = append(t.Checks, Check{name, a, text})
}

// block notes a reason the job is out, keeping the first as the headline.
func (t *tally) block(most float64, reason string) {
	t.most = min(t.most, most)
	if t.Blocker == "" {
		t.Blocker = reason
	}
}

// Compare scores a job from 0 to 100: half for skills, a quarter for the kind
// of work, a quarter for level and experience. Where, how and pay don't earn
// points. They only rule a job out.
func Compare(j Job, p Person) Result {
	t := &tally{most: 100, Result: Result{Matched: []string{}, Missing: []string{}}}
	t.where(j, p)
	level := t.level(j, p)
	role := t.role(j, p)
	skill := t.skills(j, p)
	t.pay(j, p)

	t.Score = int(math.Round(min(t.most, 50*skill+25*role+25*level)))
	t.Summary = t.Blocker
	if t.Summary == "" {
		t.Summary = t.headline()
	}

	// The order people ask: can I do it, then can I have it.
	order := []string{"Skills", "Role", "Level", "Experience", "Location", "Pay"}
	slices.SortStableFunc(t.Checks, func(a, b Check) int { return slices.Index(order, a.Name) - slices.Index(order, b.Name) })

	return t.Result
}

// headline is what most holds the job back, or the skills if nothing does.
func (t *tally) headline() string {
	for _, want := range []Answer{No, Partly} {
		for _, c := range t.Checks {
			if c.Answer == want && c.Name != "Skills" {
				return c.Text
			}
		}
	}
	for _, c := range t.Checks {
		if c.Name == "Skills" {
			return c.Text
		}
	}

	return ""
}

func (t *tally) skills(j Job, p Person) float64 {
	have := func(n Need) string {
		for _, name := range n.Any {
			if slices.ContainsFunc(p.Skills, func(s string) bool { return strings.EqualFold(s, name) }) {
				return name
			}
		}
		return ""
	}
	var got, total, bonus float64
	asked, met := 0, 0
	var core []string
	for _, n := range j.Facts.Needs {
		name := have(n)
		if name != "" {
			t.Matched = append(t.Matched, name)
		}
		if n.Optional {
			if name != "" {
				bonus += .04
			}
			continue
		}
		weight := 1.0
		if n.Core {
			weight = 3
		}
		total += weight
		asked++
		if name != "" {
			got += weight
			met++
			continue
		}
		label := strings.Join(n.Any[:min(3, len(n.Any))], " or ")
		t.Missing = append(t.Missing, label)
		if n.Core {
			core = append(core, label)
		}
	}
	if asked == 0 {
		t.most = min(t.most, guessed)
		t.check("Skills", Unknown, "It doesn't name the skills it needs, so check the posting.")
		return .5
	}
	share := got / total

	if len(core) > 0 {
		t.most = min(t.most, offCore)
		t.check("Skills", No, fmt.Sprintf("It's built around %s, which isn't in your profile.", strings.Join(core, " and ")))
		return share
	}
	text := fmt.Sprintf("You have %d of the %d skills it asks for.", met, asked)
	if !j.Facts.Stated {
		text = fmt.Sprintf("It has no clear list of requirements. You have %d of the %d skills it mentions.", met, asked)
		t.most = min(t.most, 75)
	}
	if asked < 3 {
		t.most = min(t.most, 69)
	}
	answer := Yes
	if share < .4 {
		answer = No
	} else if share < .75 {
		answer = Partly
	}
	t.check("Skills", answer, text)

	return min(1, share+min(bonus, .12))
}

func (t *tally) role(j Job, p Person) float64 {
	best, wanted := 0.0, ""
	for _, title := range p.Titles {
		if s := SameRole(j.Title, title); s > best {
			best, wanted = s, title
		}
	}
	switch {
	case len(p.Titles) == 0:
		return .5
	case best >= .95:
		t.check("Role", Yes, "It's the kind of role you want.")
	case best >= .6:
		t.check("Role", Yes, fmt.Sprintf("It's close to %s.", wanted))
	case best >= .35:
		t.check("Role", Partly, "It overlaps with the work you want, but it's a different role.")
	default:
		t.check("Role", No, "It's a different kind of role from the ones you want.")
		t.block(35, "A different kind of role from the ones you want.")
	}

	return best
}

func (t *tally) level(j Job, p Person) float64 {
	fit := .7
	level := LevelOf(j.Title)
	switch at := slices.Index(Levels, level); {
	case at < 0:
		if len(p.Levels) > 0 {
			t.check("Level", Unknown, "The title doesn't give a level.")
		}
	case len(p.Levels) == 0 || slices.Contains(p.Levels, level):
		fit = 1
		t.check("Level", Yes, capital(article(level))+" role, as you asked.")
	default:
		apart := len(Levels)
		for _, want := range p.Levels {
			apart = min(apart, abs(slices.Index(Levels, want)-at))
		}
		fit = 0
		reason := capital(article(level)) + " role. You chose " + list(p.Levels) + "."
		t.check("Level", No, reason)
		t.block(map[bool]float64{true: 45, false: 30}[apart == 1], reason)
	}

	asked := j.Facts.Years
	if asked == 0 {
		t.check("Experience", Unknown, "It doesn't say how many years it wants.")
		return (fit + .7) / 2
	}
	if p.Years < 0 {
		t.check("Experience", Unknown, fmt.Sprintf("It wants %s. Add your work history to compare.", yearsText(float64(asked))))
		return (fit + .5) / 2
	}
	short := float64(asked) - p.Years
	text := fmt.Sprintf("It wants %s+; your profile shows about %s.", yearsText(float64(asked)), yearsText(p.Years))
	switch {
	case short <= .25:
		t.check("Experience", Yes, text)
		return (fit + 1) / 2
	case short <= 1:
		t.check("Experience", Partly, text)
		return (fit + .6) / 2
	case short < 3:
		t.check("Experience", No, text)
		return (fit + .2) / 2
	}
	t.check("Experience", No, text)
	t.block(45, text)

	return fit / 2
}

func (t *tally) where(j Job, p Person) {
	home := p.Country
	if home == "" {
		home = "your country"
	}
	if len(p.WorkModes) > 0 && !slices.Contains(p.WorkModes, j.WorkMode) {
		reason := fmt.Sprintf("%s, which you didn't choose.", map[string]string{"remote": "Remote", "hybrid": "Hybrid", "onsite": "On-site"}[j.WorkMode])
		t.check("Location", No, reason)
		t.block(35, reason)
		return
	}
	if j.WorkMode != "remote" {
		text := strings.ToLower(j.Location)
		near := p.City != "" && strings.Contains(text, strings.ToLower(p.City))
		answer := allows(j.Location, p.CountryCode, p.UTC)
		for _, code := range p.Relocate {
			if allows(j.Location, code, p.UTC) == Yes {
				answer = Yes
			}
		}
		switch {
		case near:
			t.check("Location", Yes, "It's in "+p.City+".")
		case answer == Yes:
			t.check("Location", Partly, "It's in "+j.Location+", so check the commute.")
		case answer == No:
			t.check("Location", No, "You'd have to work from "+j.Location+".")
			t.block(30, "You'd have to work from "+j.Location+".")
		default:
			t.check("Location", Unknown, "It's in "+j.Location+". Check you can get there.")
		}
		return
	}

	if !p.IncludeRemote {
		t.check("Location", No, "Remote, and you're only looking locally.")
		t.block(35, "Remote, and you're only looking locally.")
		return
	}
	place := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(j.Location), "Remote ·"))
	answer := allows(j.Location, p.CountryCode, p.UTC)
	if limit := j.Facts.Where; limit != "" && allows(limit, p.CountryCode, p.UTC) == No {
		answer, place = No, limit
	}
	switch answer {
	case Yes:
		t.check("Location", Yes, "Remote, and open to "+home+".")
	case No:
		reason := "Remote, but only for people in " + shorten(onlyWord.ReplaceAllString(place, "")) + "."
		if zone.MatchString(place) {
			reason = "Remote, but " + home + " is outside its time zones."
		}
		t.check("Location", No, reason)
		t.block(30, reason)
	default:
		t.check("Location", Unknown, "Remote, but it doesn't say which countries can apply.")
	}
}

func (t *tally) pay(j Job, p Person) {
	rate, known := perDollar[p.Currency]
	if j.Salary == "" || p.LowestPay <= 0 || !known {
		return
	}
	top, ok := monthlyPay(j.Salary)
	if !ok {
		return
	}
	// Rates are rough, so only a clear gap counts.
	if lowest := p.LowestPay / rate; top < .85*lowest {
		t.check("Pay", No, "It pays less than the lowest you'd take.")
		t.block(40, "It pays less than the lowest you'd take.")
	} else {
		t.check("Pay", Yes, "It pays at least what you asked for.")
	}
}

// SkillsOf gathers the skills in a profile: the ones listed, the ones named in
// the work history, and the ones those can't be had without.
func SkillsOf(listed []string, history ...string) []string {
	var found []string
	add := func(names ...string) {
		for _, n := range names {
			if n != "" && !slices.ContainsFunc(found, func(f string) bool { return strings.EqualFold(f, n) }) {
				found = append(found, n)
			}
		}
	}
	for _, name := range listed {
		add(skills.Canonical(name))
		for _, m := range skills.Mentions(name) {
			add(m.Name)
		}
	}
	for _, text := range history {
		for _, m := range skills.Mentions(text) {
			if !m.Broad {
				add(m.Name)
			}
		}
	}

	return skills.With(found)
}

func yearsText(n float64) string {
	if n < 1 {
		return "under a year"
	}
	if n = math.Round(n); n == 1 {
		return "1 year"
	}

	return fmt.Sprintf("%.0f years", n)
}

func article(level string) string {
	switch level {
	case "intern":
		return "an internship or trainee"
	case "mid":
		return "a mid-level"
	}

	return "a " + level
}

func list(levels []string) string {
	ordered := slices.DeleteFunc(slices.Clone(Levels), func(l string) bool { return !slices.Contains(levels, l) })
	if len(ordered) < 2 {
		return strings.Join(ordered, "")
	}

	return strings.Join(ordered[:len(ordered)-1], ", ") + " and " + ordered[len(ordered)-1]
}

func capital(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

// onlyWord is what a place says that the sentence around it already does.
var onlyWord = regexp.MustCompile(`(?i)^anywhere in\s+|\s+only$|\s+timezones?$|\s+on an ongoing basis$`)

func shorten(s string) string {
	if r := []rune(s); len(r) > 60 {
		cut := string(r[:60])
		return strings.TrimRight(cut[:max(strings.LastIndexByte(cut, ' '), 1)], " ,") + "…"
	}

	return s
}

func abs(n int) int { return max(n, -n) }
