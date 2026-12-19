package fit

import (
	"regexp"
	"slices"
	"strings"
)

// Levels from least to most senior.
var Levels = []string{"intern", "junior", "mid", "senior", "lead"}

var levelWords = []struct {
	level string
	words *regexp.Regexp
}{
	{"lead", regexp.MustCompile(`(?i)\b(staff|principal|lead|leader|head|(software|solutions?|cloud|data|enterprise|technical|security|systems?) architect|manager|director|chief|vp|cto)\b`)},
	{"senior", regexp.MustCompile(`(?i)\b(senior|sr|snr|iii|iv|expert|experienced)\b`)},
	{"intern", regexp.MustCompile(`(?i)\b(intern(ship)?|internee|trainee|apprentice|working student|attachment)\b`)},
	{"junior", regexp.MustCompile(`(?i)\b(junior|jr|entry.level|graduate|early career)\b`)},
	{"mid", regexp.MustCompile(`(?i)\b(mid|mid.level|midweight|intermediate|medior|ii)\b`)},
}

// LevelOf is the seniority in a job title, or "" if it doesn't say.
func LevelOf(title string) string {
	for _, l := range levelWords {
		if l.words.MatchString(title) {
			return l.level
		}
	}

	return ""
}

// roleWords sort software titles into kinds. The first match wins.
var roleWords = []struct {
	role  string
	words *regexp.Regexp
}{
	{"", regexp.MustCompile(`(?i)\b(manager|director|head of|vp|chief|recruiter|sales|writer|consultant|teacher|instructor)\b|\b(mechanical|civil|electrical|chemical|structural|process|hardware|field|maintenance|business|site|project|cost|construction|building|highway|roads?|water|geotechnical|mining|petroleum|agricultural|biomedical|industrial|production|manufacturing|automotive|environmental|electronics|telecom\w*|power|solar|hvac|service|resident|property|estate) (engineer|developer)|business development`)},
	{"fullstack", regexp.MustCompile(`(?i)full.?stack`)},
	{"mobile", regexp.MustCompile(`(?i)\b(mobile|android|ios|flutter|react native)\b`)},
	{"frontend", regexp.MustCompile(`(?i)\bfront.?end\b|\bui (engineer|developer)`)},
	{"backend", regexp.MustCompile(`(?i)\bback.?end\b|\bapi (engineer|developer)`)},
	{"devops", regexp.MustCompile(`(?i)\b(dev.?(sec)?ops|sre|site reliability|infrastructure|cloud|platform engineer)\b`)},
	{"ml", regexp.MustCompile(`(?i)\b(machine learning|ml|ai) (engineer|developer|scientist)`)},
	{"data", regexp.MustCompile(`(?i)\bdata (engineer|scientist|analyst)|\banalytics engineer`)},
	{"qa", regexp.MustCompile(`(?i)\b(qa|quality assurance|sdet|tester|test engineer|test automation)\b`)},
	{"security", regexp.MustCompile(`(?i)\b(security|penetration)\b`)},
	{"web", regexp.MustCompile(`(?i)\bweb ?(site)? ?(developer|designer|engineer|programmer)`)},
	{"software", regexp.MustCompile(`(?i)\b(developer|programmer|software|engineer)\b`)},
}

// near is how much of one kind of work carries over to another.
var near = map[[2]string]float64{
	{"fullstack", "software"}: .85, {"fullstack", "web"}: .9, {"fullstack", "frontend"}: .7, {"fullstack", "backend"}: .7, {"fullstack", "mobile"}: .45,
	{"software", "web"}: .85, {"software", "backend"}: .9, {"software", "frontend"}: .75, {"software", "mobile"}: .6, {"software", "devops"}: .4, {"software", "ml"}: .4, {"software", "data"}: .4, {"software", "qa"}: .4, {"software", "security"}: .35,
	{"web", "frontend"}: .85, {"web", "backend"}: .6, {"frontend", "backend"}: .4, {"frontend", "mobile"}: .5, {"backend", "devops"}: .4, {"backend", "data"}: .4, {"devops", "security"}: .4, {"data", "ml"}: .6, {"fullstack", "devops"}: .35,
}

func roleOf(title string) string {
	for _, r := range roleWords {
		if r.words.MatchString(title) {
			return r.role
		}
	}

	return ""
}

var filler = []string{"and", "the", "for", "with", "remote", "officer", "senior", "junior", "lead", "staff", "intern", "mid", "level", "assistant"}

// SameRole is how close a job title is to one someone wants, from 0 to 1.
func SameRole(title, wanted string) float64 {
	best := 0.0
	// "Software/Data Engineer" is either of them.
	for part := range strings.SplitSeq(hiring.ReplaceAllString(title, ""), "/") {
		best = max(best, sameRole(part, hiring.ReplaceAllString(wanted, "")))
	}

	return best
}

// hiring is how someone was employed, which doesn't change what the work is.
var hiring = regexp.MustCompile(`(?i)\((consultan(t|cy)|freelancer?|contract(or)?|part.time|full.time|self.employed|m/w/d|f/m/x|w/m/d|m/f/d)\)`)

// kin are titles different employers give the same work, outside software.
var kin = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bquantit(y|ies) survey|\bqs\b|\bcost (engineer|estimator|manager|consultant)\b|\bestimator\b`),
	regexp.MustCompile(`(?i)\baccountant\b|\baccounts (officer|assistant|clerk|executive)\b|\bbookkeeper\b`),
}

func sameRole(title, wanted string) float64 {
	for _, work := range kin {
		if work.MatchString(title) && work.MatchString(wanted) {
			return 1
		}
	}
	a, b := roleOf(title), roleOf(wanted)
	if a != "" && b != "" {
		if a == b {
			return 1
		}
		return max(near[[2]string{a, b}], near[[2]string{b, a}], .15)
	}
	if a != b {
		return .1
	}

	// Other work: how many of the words that say what it is are shared.
	words := func(s string) []string {
		return slices.DeleteFunc(strings.Fields(separator.ReplaceAllString(strings.ToLower(s), " ")), func(w string) bool { return len(w) < 3 || slices.Contains(filler, w) })
	}
	have, want := words(title), words(wanted)
	if len(want) == 0 {
		return 0
	}
	shared := 0
	for _, w := range want {
		if slices.ContainsFunc(have, func(h string) bool { return h == w || len(w) > 5 && len(h) > 5 && h[:5] == w[:5] }) {
			shared++
		}
	}

	return float64(shared) / float64(len(want))
}
