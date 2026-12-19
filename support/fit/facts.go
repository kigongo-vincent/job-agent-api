// Package fit compares what a job asks for with what someone has. It only
// claims what an advert says: anything it doesn't state is left unknown.
package fit

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"app/support/skills"
)

// Need is one thing a job asks for. Any of the skills meets it, so "React or
// Vue" is one need.
type Need struct {
	Any []string `json:"any"`
	// Core skills are in the job's title: it's built around them.
	Core bool `json:"core,omitempty"`
	// Optional ones are nice to have.
	Optional bool `json:"optional,omitempty"`
}

// Facts is what an advert asks of applicants.
type Facts struct {
	Needs []Need `json:"needs"`
	// Stated is true if the skills come from the requirements, rather than from
	// anywhere in the advert.
	Stated bool `json:"stated"`
	// Years of experience asked for; 0 if it doesn't say.
	Years int `json:"years"`
	// Where is a limit on where applicants live, in the advert's words.
	Where string `json:"where,omitempty"`
}

// maxNeeds keeps one very long advert from drowning what matters in it.
const maxNeeds = 16

// Read picks out what an advert asks for. Needs and extras are the lines of its
// requirements and nice-to-haves, if it has them, and text is all of it.
func Read(title string, needs, extras []string, text string) Facts {
	f := Facts{Stated: true, Years: yearsAsked(needs), Where: limitedTo(text)}
	var c collector
	for _, g := range groupsIn(title) {
		c.add(Need{Any: g, Core: true})
	}
	core := len(c.needs)
	if roleOf(title) != "" {
		c.seen = append(c.seen, besideTheWork...)
	}
	for _, line := range needs {
		c.read(line, false)
	}
	if len(c.needs)-core < 2 {
		f.Stated = false
		c.read(text, false)
	}
	for _, line := range extras {
		c.read(line, true)
	}
	if f.Years == 0 {
		f.Years = yearsAsked([]string{text})
	}
	f.Needs = c.needs

	return f
}

// FromSkills is for jobs whose skills were entered by hand.
func FromSkills(title string, names, requirements []string) Facts {
	f := Facts{Stated: true, Years: yearsAsked(requirements), Where: limitedTo(strings.Join(requirements, "\n"))}
	inTitle := skills.Find(9, title)
	for _, name := range names {
		name = skills.Canonical(name)
		f.Needs = append(f.Needs, Need{Any: []string{name}, Core: slices.Contains(inTitle, name)})
	}

	return f
}

// besideTheWork are words software adverts use about manners or other teams,
// not skills they hire for.
var besideTheWork = []string{"Customer service", "Business development", "Product management", "Stakeholder management", "Digital marketing", "Market research"}

type collector struct {
	needs []Need
	seen  []string
}

func (c *collector) read(text string, optional bool) {
	for _, s := range sentences(text) {
		for _, g := range groupsIn(s) {
			c.add(Need{Any: g, Optional: optional || niceToHave.MatchString(s)})
		}
	}
}

// add skips a need that's already there: one skill asked for twice is one need.
func (c *collector) add(n Need) {
	if len(c.needs) == maxNeeds || slices.ContainsFunc(n.Any, func(s string) bool { return slices.Contains(c.seen, s) }) {
		return
	}
	c.needs = append(c.needs, n)
	c.seen = append(c.seen, n.Any...)
}

var (
	niceToHave  = regexp.MustCompile(`(?i)\b(nice.to.have|advantage(ous)?|bonus|(is|are|be|as) an? (big |huge |strong )?plus|preferred|desirable|not required|good to have)\b`)
	sentenceEnd = regexp.MustCompile(`[.;!?]\s+|\n`)
	// After these words a list is of alternatives.
	anyOf     = regexp.MustCompile(`(?i)\b(at least one|one or more|one of|any of|either|e\.g|for example|such as|like)\b`)
	anyOfEnds = regexp.MustCompile(`(?i),?\s+(including|as well as|along with|and at least)\b|;`)
	inList    = regexp.MustCompile(`(?i)^[\s,/()&]*(and/or|and|or)?[\s,/(]*$`)
	orSimilar = regexp.MustCompile(`(?i)^[\s,)]*((and/)?or\b|and (similar|equivalent|comparable|other)\b)`)
	// In "HTML, CSS and WordPress or similar" only the last has alternatives.
	allOf      = regexp.MustCompile(`(?i)\band\b`)
	alternates = regexp.MustCompile(`(?i)\bor\b`)
)

func sentences(text string) []string {
	var out []string
	for {
		end := sentenceEnd.FindStringIndex(text)
		if end == nil {
			return append(out, text)
		}
		// "e.g. React" isn't the end of a sentence.
		if strings.HasSuffix(strings.ToLower(text[:end[0]+1]), "e.g.") || strings.HasSuffix(strings.ToLower(text[:end[0]+1]), "i.e.") {
			text = text[:end[0]] + "," + text[end[0]+1:]
			continue
		}
		out = append(out, text[:end[0]])
		text = text[end[1]:]
	}
}

// groupsIn lists the skills a sentence names, with alternatives together.
func groupsIn(s string) [][]string {
	var mentions []skills.Mention
	for _, m := range skills.Mentions(s) {
		if !m.Broad {
			mentions = append(mentions, m)
		}
	}
	scopes := scopesOf(s)
	scopeOf := func(m skills.Mention) int {
		for i := len(scopes) - 1; i >= 0; i-- {
			if scopes[i][0] <= m.Start && m.Start < scopes[i][1] {
				return i
			}
		}
		return -1
	}

	var groups [][]string
	for i := 0; i < len(mentions); {
		scope := scopeOf(mentions[i])
		j := i + 1
		if scope >= 0 {
			for j < len(mentions) && scopeOf(mentions[j]) == scope {
				j++
			}
			groups = append(groups, namesOf(mentions[i:j]))
			i = j
			continue
		}
		// A list is of alternatives if it ends in "or"; a slash only joins the two
		// skills beside it.
		either, all := false, false
		for j < len(mentions) && scopeOf(mentions[j]) < 0 {
			gap := s[mentions[j-1].End:mentions[j].Start]
			if !inList.MatchString(gap) {
				break
			}
			either = either || alternates.MatchString(gap)
			all = all || allOf.MatchString(gap) && !alternates.MatchString(gap)
			j++
		}
		run := mentions[i:j]
		if either || !all && len(run) > 1 && orSimilar.MatchString(s[run[len(run)-1].End:]) {
			groups = append(groups, namesOf(run))
		} else {
			for k := 0; k < len(run); k++ {
				first := k
				for k+1 < len(run) && strings.TrimSpace(s[run[k].End:run[k+1].Start]) == "/" {
					k++
				}
				groups = append(groups, namesOf(run[first:k+1]))
			}
		}
		i = j
	}

	return groups
}

// scopesOf finds how far each "one of" or "such as" reaches: to the end of its
// brackets, or of its part of the sentence.
func scopesOf(s string) [][2]int {
	var scopes [][2]int
	for _, m := range anyOf.FindAllStringIndex(s, -1) {
		end := len(s)
		if strings.Count(s[:m[0]], "(") > strings.Count(s[:m[0]], ")") {
			if closes := strings.IndexByte(s[m[1]:], ')'); closes >= 0 {
				end = m[1] + closes
			}
		} else if stop := anyOfEnds.FindStringIndex(s[m[1]:]); stop != nil {
			end = m[1] + stop[0]
		}
		scopes = append(scopes, [2]int{m[1], end})
	}

	return scopes
}

func namesOf(mentions []skills.Mention) []string {
	var names []string
	for _, m := range mentions {
		if !slices.Contains(names, m.Name) {
			names = append(names, m.Name)
		}
	}

	return names
}

var (
	years      = regexp.MustCompile(`(?i)\b(\d{1,2}|one|two|three|four|five|six|seven|eight|nine|ten)\)?\s*(?:\+|plus|or more)?\s*(?:(?:-|–|—|to)\s*\d{1,2}\s*\+?)?\s*(?:years?|yrs?|jahren?)\b`)
	experience = regexp.MustCompile(`(?i)experience|erfahrung|\bexp\b|working (as|in|with)|hands.on|background|professional|developing|building`)
	notAsked   = regexp.MustCompile(`(?i)\b(ago|old|founded|anniversary|in business|for over|for more than|we have|we've|our team|combined)\b`)
	numbers    = []string{"", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}
)

// yearsAsked is the most experience the lines ask for.
func yearsAsked(lines []string) int {
	most := 0
	for _, line := range lines {
		for _, s := range sentences(line) {
			if niceToHave.MatchString(s) {
				continue
			}
			for _, m := range years.FindAllStringSubmatchIndex(s, -1) {
				around := s[max(0, m[0]-60):min(len(s), m[1]+90)]
				if !experience.MatchString(around) || notAsked.MatchString(around) {
					continue
				}
				n, err := strconv.Atoi(s[m[2]:m[3]])
				if err != nil {
					n = slices.Index(numbers, strings.ToLower(s[m[2]:m[3]]))
				}
				if n <= 15 {
					most = max(most, n)
				}
			}
		}
	}

	return most
}

var limits = []*regexp.Regexp{
	regexp.MustCompile(`(?i:\b(?:must|need to|should|has to|have to|required to)\s+(?:currently\s+)?(?:be\s+)?(?:already\s+)?(?:based|located|resid(?:e|ing|ent)|liv(?:e|ing))\s+(?:with)?in\s+)([^.;\n]{2,70})`),
	regexp.MustCompile(`(?i:\b(?:authori[sz]ed|eligible|right|authori[sz]ation)\s+to\s+work\s+(?:legally\s+)?in\s+)([^.;\n]{2,50})`),
	regexp.MustCompile(`(?i:\b(?:open|available)\s+(?:only\s+)?to\s+(?:candidates|applicants|residents|people)\s+(?:only\s+)?(?:based\s+|located\s+|living\s+)?(?:in|from|of)\s+)([^.;\n]{2,60})`),
	regexp.MustCompile(`\b(US|U\.S\.)\s+(?:citizens?|persons?|residents?)\b`),
}

// limitedTo is where an advert says applicants must live or may work.
func limitedTo(text string) string {
	for _, limit := range limits {
		for _, m := range limit.FindAllStringSubmatch(text, -1) {
			if len(placesIn(m[1])) > 0 {
				return strings.TrimSpace(m[1])
			}
		}
	}

	return ""
}
