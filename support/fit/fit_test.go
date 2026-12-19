package fit

import (
	"reflect"
	"strings"
	"testing"
)

// kampala is a full-stack developer with about three years' experience.
var kampala = Person{
	Skills: SkillsOf([]string{"Typescript", "Python", "Django", "React", "Vue.js", "Java (Spring Boot)", "PHP", "MySQL", "PostgreSQL", "HTML", "CSS", "CI/CD"}),
	Titles: []string{"Full Stack Developer"}, Levels: []string{"junior", "mid", "intern"}, Years: 3,
	WorkModes: []string{"onsite", "hybrid", "remote"}, City: "Kampala", CountryCode: "UG", Country: "Uganda", UTC: 3, IncludeRemote: true,
	LowestPay: 2_000_000, Currency: "UGX",
}

func TestReadKeepsAlternativesTogether(t *testing.T) {
	f := Read("Software Developer", []string{
		"At least 2 years' working experience as a Software Developer on production systems.",
		"Modern web development: HTML5, CSS3, JavaScript/TypeScript and at least one front-end framework (e.g. React/Next.js, Angular or Vue).",
		"Strong skills in at least one of Java (Spring Boot), Python (Django/FastAPI), Node.js or PHP (Laravel), including RESTful APIs.",
		"PostgreSQL, MySQL and/or Oracle. Familiarity with MongoDB or Redis will be an added advantage.",
	}, nil, "")
	want := []Need{
		{Any: []string{"HTML"}}, {Any: []string{"CSS"}}, {Any: []string{"JavaScript", "TypeScript"}}, {Any: []string{"React", "Next.js", "Angular", "Vue"}},
		{Any: []string{"Java", "Spring Boot", "Python", "Django", "FastAPI", "Node.js", "PHP", "Laravel"}}, {Any: []string{"REST APIs"}},
		{Any: []string{"PostgreSQL", "MySQL"}}, {Any: []string{"MongoDB", "Redis"}, Optional: true},
	}
	if !reflect.DeepEqual(f.Needs, want) {
		t.Errorf("needs = %+v", f.Needs)
	}
	if f.Years != 2 || !f.Stated {
		t.Errorf("years = %d, stated = %v", f.Years, f.Stated)
	}

	r := Compare(Job{Title: "Software Developer", Location: "Kampala", WorkMode: "onsite", Facts: f}, kampala)
	if r.Blocker != "" || r.Score < 70 {
		t.Errorf("a local job that fits scored %d: %s %+v", r.Score, r.Blocker, r.Checks)
	}
}

func TestCompareRulesOutWhatCannotWork(t *testing.T) {
	facts := Read("", []string{"React and TypeScript", "PostgreSQL", "Python"}, nil, "")
	for name, c := range map[string]struct {
		job  Job
		says string
	}{
		"senior":   {Job{Title: "Senior React Full-stack Developer", Location: "Remote · Worldwide", WorkMode: "remote"}, "senior"},
		"staff":    {Job{Title: "Staff Software Engineer, Full Stack", Location: "Remote", WorkMode: "remote"}, "lead"},
		"us only":  {Job{Title: "Full Stack Developer", Location: "US Only", WorkMode: "remote"}, "people in US."},
		"poland":   {Job{Title: "Full-Stack Engineer", Location: "Remote · Poland", WorkMode: "remote"}, "Poland"},
		"many":     {Job{Title: "Full-Stack Engineer", Location: "Remote · Europe, Latin America, Canada, Morocco, and South Africa", WorkMode: "remote"}, "Europe"},
		"timezone": {Job{Title: "Full-Stack Engineer", Location: "Remote · Time zone: EST (+/- 3 hours)", WorkMode: "remote"}, "time zones"},
		"nairobi":  {Job{Title: "Full-Stack Engineer", Location: "Nairobi", WorkMode: "onsite"}, "Nairobi"},
		"low pay":  {Job{Title: "Full-Stack Engineer", Location: "Kampala", WorkMode: "onsite", Salary: "UGX 600,000 – 900,000 a month"}, "pays less"},
		"manager":  {Job{Title: "Regional Sales Manager", Location: "Kampala", WorkMode: "onsite"}, "role"},
	} {
		c.job.Facts = facts
		r := Compare(c.job, kampala)
		if r.Blocker == "" || r.Score > 45 || !strings.Contains(r.Blocker, c.says) {
			t.Errorf("%s: %d %q", name, r.Score, r.Blocker)
		}
	}
}

func TestCompareAllowsWhatCanWork(t *testing.T) {
	facts := Read("", []string{"React and TypeScript", "PostgreSQL", "Python"}, nil, "")
	for _, place := range []string{"Worldwide", "Remote · Anywhere in the World", "Remote · Time zone: CET (+/- 3 hours)", "Remote, Africa", "Remote · EMEA", "Remote"} {
		r := Compare(Job{Title: "Full Stack Developer", Location: place, WorkMode: "remote", Facts: facts}, kampala)
		if r.Blocker != "" || r.Score < 70 {
			t.Errorf("%s: %d %q", place, r.Score, r.Blocker)
		}
	}
}

func TestCompareAdmitsWhatItCannotTell(t *testing.T) {
	r := Compare(Job{Title: "Full Stack Developer", Location: "Remote", WorkMode: "remote", Facts: Read("", nil, nil, "Join our friendly team.")}, kampala)
	if r.Score > guessed || r.Checks[0].Answer != Unknown {
		t.Errorf("guessed %d from nothing: %+v", r.Score, r.Checks)
	}
	// A job built around a skill they don't have is never a good fit...
	rails := Read("Full-Stack Rails Engineer", []string{"React", "TypeScript", "PostgreSQL", "Python"}, nil, "")
	if r := Compare(Job{Title: "Full-Stack Rails Engineer", Location: "Worldwide", WorkMode: "remote", Facts: rails}, kampala); r.Score > offCore {
		t.Errorf("Rails job scored %d", r.Score)
	}
	// ...and neither is one whose text limits who can apply.
	limited := Read("", []string{"React, TypeScript, Python"}, nil, "You must be based in the United States.")
	if r := Compare(Job{Title: "Full Stack Developer", Location: "Anywhere", WorkMode: "remote", Facts: limited}, kampala); r.Blocker == "" {
		t.Errorf("missed the limit: %+v", r)
	}
	for text, want := range map[string]int{
		"5+ years of experience with Go": 5, "Minimum of five (5) years experience": 5, "3-5 years building products": 3,
		"We have 20 years of experience": 0, "Founded 10 years ago by engineers with experience": 0,
	} {
		if got := yearsAsked([]string{text}); got != want {
			t.Errorf("%q asks for %d years, want %d", text, got, want)
		}
	}
}

func TestSameRoleLooksAtTheWork(t *testing.T) {
	for title, least := range map[string]float64{
		"Full stack developer (Consultant)": 1, "Junior Software/Data Engineer": .6, "Software Engineer (Graduate Trainee)": .6,
	} {
		if got := SameRole(title, "Full Stack Developer"); got < least {
			t.Errorf("%s = %v", title, got)
		}
	}
	if got := SameRole("IT Consultant", "Full Stack Developer"); got > .35 {
		t.Errorf("IT Consultant = %v", got)
	}
}

func TestReadAsksForEverythingInAList(t *testing.T) {
	f := Read("Web Developer", []string{"Proficiency in HTML, CSS, PHP, and WordPress or similar CMS.", "High level of customer care", "Mindestens 3 Jahre Erfahrung"}, nil, "")
	if len(f.Needs) != 4 || f.Years != 3 {
		t.Errorf("needs = %+v, years = %d", f.Needs, f.Years)
	}
}
