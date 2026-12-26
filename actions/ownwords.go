package actions

import (
	"regexp"
	"slices"
	"strings"

	"app/models"
	"app/support/formfill"
)

const aiWords = `(ai|a\.i\.|artificial intelligence|generative ai|chat ?gpt|llms?|language models?)`

var (
	// ownWords are the ways a form says its answers mustn't be written by AI, or
	// asks whether they were.
	ownWords = regexp.MustCompile(`(?i)\bown (words|work)\b.*(\b` + aiWords + `\b|generated)` +
		`|\b` + aiWords + `\b.*(disqualif|prohibit|not (be )?(allowed|permitted|accepted|considered))` +
		`|\b(do not|don.?t|not|never|without|no) ((to )?(use|using|used) )?(any )?` + aiWords + `\b` +
		`|\b(did|have|are) you\b.*\b(use|used|using)\b.*\b` + aiWords + `\b.*\b(application|answers?|responses?)\b`)

	// neverDrafted are facts about the applicant that a guess would falsify.
	neverDrafted = regexp.MustCompile(`(?i)\bgpa\b|\bgrad(e|es|ing)\b|class rank|(perform|result|score)\w*\b.*\b(school|university|college|degree|exam)|\b(school|university|college|degree|exams?)\b.*\b(result|score|perform)`)

	asksNationality = regexp.MustCompile(`(?i)nationality|citizenship|passport country|country of (citizenship|passport)`)
)

func declaresOwnWords(label string) bool { return ownWords.MatchString(label) }

// WantsOwnWords reports whether a form only takes what the applicant wrote
// themselves. AI writes nothing for those, and never promises that it didn't.
func WantsOwnWords(page formfill.Page) bool {
	return page.OwnWords || declaresOwnWords(page.Heading) || slices.ContainsFunc(page.Fields, func(f formfill.Field) bool { return declaresOwnWords(f.Label + " " + f.Hint) })
}

// openEnded reports whether an answer is prose, whose words matter.
func openEnded(f formfill.Field, answer string) bool {
	return f.Kind == "long" || len(f.Options) == 0 && len(answer) > 80
}

// homeNationality suggests the people of the country the user lives in.
func (a applicant) homeNationality(f formfill.Field) string {
	if !asksNationality.MatchString(f.Label) || regexp.MustCompile(`(?i)^(do|are|have) you`).MatchString(f.Label) {
		return ""
	}

	return countryOption(f.Options, a.homeCountry())
}

// pickMany are the options named in value, which lists several.
func pickMany(options []string, value string) []string {
	all := ", " + strings.ToLower(strings.ReplaceAll(value, " | ", ", ")) + ", "

	return slices.DeleteFunc(slices.Clone(options), func(o string) bool {
		o = strings.ToLower(strings.TrimSpace(o))
		return o == "" || !strings.Contains(all, ", "+o+", ")
	})
}

// neverReused are answers that come from the profile alone, or that each form
// must get afresh.
func neverReused(q models.DraftQuestion) bool {
	return asksNationality.MatchString(q.Label) || declaresOwnWords(q.Label+" "+q.Hint)
}
