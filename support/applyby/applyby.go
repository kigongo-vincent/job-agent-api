// Package applyby works out how an employer wants to receive applications from
// what their advert says: where to send them, under what subject, with what.
package applyby

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"app/support/jobpost"
)

// How is what an advert says about applying.
type How struct {
	// By is email, site, hand (on paper), or empty if the advert doesn't say.
	By string `json:"by"`
	// Email is where to write. It's empty if they want email but the board shows
	// the address only on its own page.
	Email string `json:"email,omitempty"`
	// Unsure is set when the advert gives the address without saying that
	// applications go to it.
	Unsure bool `json:"unsure,omitempty"`
	// Subject is the subject line they ask for, with {title} and {name} to fill in.
	Subject string `json:"subject,omitempty"`
	// Ref is the vacancy's reference number.
	Ref       string     `json:"ref,omitempty"`
	Documents []Document `json:"documents,omitempty"`
	// Links are the profiles to include: github, linkedin, portfolio.
	Links []string `json:"links,omitempty"`
	// Asks are requests only the applicant can meet, in the advert's words.
	Asks []string `json:"asks,omitempty"`
	// Deadline is the closing date the instructions give.
	Deadline *time.Time `json:"deadline,omitempty"`
	// Text is the advert's own instructions.
	Text string `json:"text,omitempty"`
}

// Document is a file to send, by the kinds users can upload.
type Document struct {
	Kind     string `json:"kind"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
}

var (
	address    = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	spelledAt  = regexp.MustCompile(`(?i)([a-z0-9])\s*[\[(]\s*at\s*[\])]\s*([a-z0-9])`)
	spelledDot = regexp.MustCompile(`(?i)([a-z0-9])\s*[\[(]\s*dot\s*[\])]\s*([a-z0-9])`)

	applyTitle = regexp.MustCompile(`(?i)\b(how|where) (to|do i|can i) apply\b|application (procedure|process|instructions|details|requirements)|method of application|mode of application|to apply\b|ready to apply|submission of applications|what to (include|send|submit)`)
	applyLead  = regexp.MustCompile(`(?i)^(how to apply|to apply|application (procedure|process|instructions)|method of application)\b`)

	// sending is an instruction to send an application somewhere.
	sending = regexp.MustCompile(`(?i)\b(appl(y|ying|ications?)|send|submit(ted)?|forward(ed)?|cvs?|curriculum vitae|resumes?|résumés?|cover(ing)? letters?|e-?mail (us )?(your|a|an|the following))\b`)
	// Adverts also print addresses for accessibility, privacy and fraud reports.
	otherUse   = regexp.MustCompile(`(?i)accommodat|adjustments?\b|disabilit|accessib|privacy|personal data|data protection|gdpr|fraud|scam|phishing|legitimate|official|unsubscribe|enquir|inquir|\b(any|for|further|with|general|more) (\w+ )?questions?|\bask questions|technical (issue|difficult|problem)|\bagenc(y|ies)\b|need (help|assistance)|\be\.g\.`)
	otherDesk  = regexp.MustCompile(`(?i)accommodat|assist|support|privacy|disab|accessib|no.?reply|^press|^media|fraud|abuse|legal|gdpr|^dpo|^sales|^billing|webmaster`)
	hiringDesk = regexp.MustCompile(`(?i)(^|[._-])(hr|cvs?|apply|people)($|[._-])|jobs|career|recruit|talent|hiring|vacanc|application|employment|human.?resource`)
	boards     = regexp.MustCompile(`(?i)@(.+\.)?(brightermonday|greatugandajobs|theugandanjobline|lafabsolution|remotive|remoteok|weworkremotely|jobicy|himalayas|arbeitnow|workingnomads)\.`)

	noEmail   = regexp.MustCompile(`(?i)\b(not|unable to|cannot|can.t|don.t|won.t|never)\b[^.]{0,70}\b(by|via|through|over) e-?mail|\bno (e-?mail(ed)?|cvs? by e-?mail)\b|e-?mail(ed)? applications? (will|are|is|shall) not|do(n.t| not) e-?mail (your|us your|cvs?|applications?|resumes?)`)
	byEmail   = regexp.MustCompile(`(?i)\bapply (by|via|through) e-?mail|(sent|submitted|submit|send|forwarded)\b[^.]{0,80}\b(by|via|through|on|to our|to the) e-?mail|\[email.protected\]|email your (cv|resume|application)`)
	bySite    = regexp.MustCompile(`(?i)\b(apply|application|submit|click)\b[^.]{0,60}\b(online|here|below|button|portal|website|form|link|https?://)|https?://\S*(apply|career|jobs?)`)
	byHand    = regexp.MustCompile(`(?i)sealed envelope|hand.?deliver|deliver(ed)? (by hand|in person|physically)|physical(ly)? (address|submi|deliver|cop)|hard cop(y|ies)|\bP\.?\s?O\.?\s?Box\b`)
	condition = regexp.MustCompile(`(?i)\bif\b`)
)

// Read finds the instructions in an advert.
func Read(sections []jobpost.Section) How {
	lines := linesOf(sections)
	var h How
	h.address(lines)
	var instructions []string
	for _, l := range lines {
		if l.applying {
			instructions = append(instructions, l.text)
		}
	}

	refused, emailed, online, paper := false, false, false, false
	for _, l := range lines {
		for _, s := range l.sentences {
			about := l.applying || sending.MatchString(s)
			refused = refused || about && noEmail.MatchString(s)
			emailed = emailed || about && byEmail.MatchString(s) && !otherUse.MatchString(s)
			online = online || about && bySite.MatchString(s)
			paper = paper || about && byHand.MatchString(s)
		}
	}
	switch {
	case refused:
		h.By, h.Email, h.Unsure = "site", "", false
	case h.Email != "" && h.Unsure && (online || paper):
		// The address is only there for questions.
		h.By, h.Email, h.Unsure = map[bool]string{true: "site", false: "hand"}[online], "", false
	case h.Email != "" || emailed && !online:
		h.By = "email"
	case paper:
		h.By = "hand"
	case online:
		h.By = "site"
	}

	for _, l := range lines {
		for _, s := range l.sentences {
			applying := l.applying || h.Email != "" && strings.Contains(strings.ToLower(s), h.Email)
			h.subject(s, applying)
			if applying {
				h.documents(s)
				if h.Deadline == nil {
					h.Deadline = closingDate(s)
				}
			}
			h.asks(s, applying)
			if applying && !l.applying {
				instructions = append(instructions, l.text)
			}
		}
	}
	for _, l := range lines {
		if m := reference.FindStringSubmatch(l.text); m != nil && strings.ContainsAny(m[1], "0123456789") && h.Ref == "" {
			h.Ref = strings.TrimRight(m[1], "/-_")
		}
	}
	h.Text = shorten(strings.Join(slices.Compact(instructions), "\n"), 1200)

	return h
}

// SubjectFor fills in the subject line for one applicant.
func (h How) SubjectFor(title, name string) string {
	subject := h.Subject
	if subject == "" {
		subject = "Application: {title} · {name}"
	}
	if h.Ref != "" && !strings.Contains(subject, h.Ref) {
		subject += " · Ref " + h.Ref
	}

	return strings.NewReplacer("{title}", title, "{name}", name).Replace(subject)
}

type line struct {
	text      string
	sentences []string
	// applying is set on lines under a "how to apply" heading.
	applying bool
}

func linesOf(sections []jobpost.Section) []line {
	var lines []line
	within := false
	for _, s := range sections {
		applying := applyTitle.MatchString(s.Title)
		// An addressee in bold looks like a heading, but is still instructions.
		addressed := within && addressee.MatchString(s.Title)
		applying = applying || addressed
		add := func(text string) {
			text = spelledDot.ReplaceAllString(spelledAt.ReplaceAllString(text, "$1@$2"), "$1.$2")
			applying = applying || applyLead.MatchString(text)
			lines = append(lines, line{text, sentencesOf(text), applying && !equality.MatchString(text)})
		}
		if addressed {
			add(s.Title)
		}
		for _, b := range s.Blocks {
			for t := range strings.Lines(b.Text) {
				if t = strings.TrimSpace(t); t != "" {
					add(t)
				}
			}
			for _, item := range b.Items {
				add(item)
			}
		}
		within = applying
	}

	return lines
}

var (
	addressee = regexp.MustCompile(`(?i)\b(director|manager|officer|secretary|head|registrar|coordinator|administrator|human resources?|department|address(ed)?|attention|attn|limited|ltd)\b|p\.?\s?o\.?\s?box`)
	equality  = regexp.MustCompile(`(?i)equal.(employment.)?opportunit|discriminat`)
	closing   = regexp.MustCompile(`(?i)\b(?:by|before|than|deadline|until|on)\b[^.]{0,40}?\b(?:(\d{1,2})(?:\s?(?:st|nd|rd|th))?(?: of)?,? (jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*|(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]* (\d{1,2})(?:st|nd|rd|th)?),? (20\d\d)\b`)
	closes    = regexp.MustCompile(`(?i)\bappl(y|ications?)\b|submi|deadline|receiv|sent?d?\b|closing`)
)

// closingDate is the end of the last day a sentence says applications are taken.
func closingDate(s string) *time.Time {
	m := closing.FindStringSubmatch(s)
	if m == nil || !closes.MatchString(s) {
		return nil
	}
	month := strings.ToLower(m[2] + m[3])
	day, err := time.Parse("2 Jan 2006", m[1]+m[4]+" "+strings.ToUpper(month[:1])+month[1:]+" "+m[5])
	if err != nil {
		return nil
	}
	end := day.Add(24*time.Hour - time.Second)

	return &end
}

var sentenceEnd = regexp.MustCompile(`[.!?]["”)]?\s+["“(]?\p{Lu}`)

func sentencesOf(text string) []string {
	var out []string
	for {
		at := sentenceEnd.FindStringIndex(text)
		if at == nil {
			return append(out, strings.TrimSpace(text))
		}
		cut := at[0] + 1
		out = append(out, strings.TrimSpace(text[:cut]))
		text = text[cut:]
	}
}

// address picks the address applications go to. One the advert says to send
// them to beats a hiring mailbox, which beats one that's merely given.
func (h *How) address(lines []line) {
	const given, likely, told = 1, 2, 3
	best, before := 0, ""
	for _, l := range lines {
		for _, s := range l.sentences {
			for _, at := range address.FindAllStringIndex(s, -1) {
				found := strings.ToLower(strings.TrimRight(s[at[0]:at[1]], "."))
				local, _, _ := strings.Cut(found, "@")
				ahead := s[:at[0]]
				if otherDesk.MatchString(local) || boards.MatchString(found) || otherUse.MatchString(ahead) {
					continue
				}
				how := given
				switch {
				case sending.MatchString(ahead) || l.applying && sending.MatchString(s):
					how = told
				case otherUse.MatchString(s) || otherUse.MatchString(before):
					continue
				case l.applying || hiringDesk.MatchString(local):
					how = likely
				}
				if how > best {
					best, h.Email, h.Unsure = how, found, how == given
				}
			}
			before = s
		}
	}
}

var (
	aboutSubject = regexp.MustCompile(`(?i)\bsubject( line| heading)?([^a-z]{1,3}(of|as|should|with|is|in|and|for|field)\b|\s*[^a-z\s]|$|\s+[A-Z])|(as|in) (the|your) (e-?mail )?subject|\bsubject line`)
	quoted       = regexp.MustCompile(`["“‘]([^"”’]{2,90})["”’]`)
	afterColon   = regexp.MustCompile(`(?i)\bsubject(?: line| heading)?\s*(?:should be|is|:)+\s*([^"“‘].{2,88}?)\.?$`)
	toInclude    = regexp.MustCompile(`(?i)\b(includ\w*|mention\w*|contain\w*|add|word|phrase|code)\b`)
	placeholder  = regexp.MustCompile(`[\[<{(]([^\])>}]{2,40})[\])>}]`)
	wantsName    = regexp.MustCompile(`(?i)\b(your|full|applicant.?s?|candidate.?s?|first|last)( and last| full)? names?\b|^names?$`)
	wantsTitle   = regexp.MustCompile(`(?i)\b(the )?(job|position|role|vacancy|post)( title| name| applied for| being applied for| you.re applying for)?\b|^title$`)
	reference    = regexp.MustCompile(`(?i)\b(?:ref|reference|vacancy|advert)\.?\s*(?:no\.?|number|code)?\s*[:#]\s*([A-Z0-9][A-Z0-9/_-]{3,30})`)
)

func (h *How) subject(s string, applying bool) {
	if h.Subject != "" || !aboutSubject.MatchString(s) || condition.MatchString(s) || otherUse.MatchString(s) || !applying && !strings.Contains(strings.ToLower(s), "subject line") {
		return
	}
	text := ""
	at := aboutSubject.FindStringIndex(s)
	if m := quoted.FindStringSubmatchIndex(s); m != nil {
		text = strings.TrimSpace(s[m[2]:m[3]])
		if toInclude.MatchString(s[:m[0]]) {
			text = "{title} · {name} · " + text
		}
	} else if m := afterColon.FindStringSubmatch(s); m != nil {
		text = m[1]
	}
	if text != "" {
		unknown := false
		text = placeholder.ReplaceAllStringFunc(text, func(p string) string {
			inside := p[1 : len(p)-1]
			switch {
			case inside == "title" || inside == "name":
				return p
			case wantsName.MatchString(inside):
				return "{name}"
			case wantsTitle.MatchString(inside):
				return "{title}"
			}
			unknown = unknown || p[0] != '('
			return p
		})
		text = regexp.MustCompile(`(?i)\b(your (full )?name)\b`).ReplaceAllString(text, "{name}")
		text = regexp.MustCompile(`(?i)\b((job|position|role) title|position applied for|position name)\b`).ReplaceAllString(text, "{title}")
		if unknown {
			h.ask(s)
			return
		}
		h.Subject = text
		return
	}

	// Described instead: "with the position being applied for as the subject".
	around := s[max(0, at[0]-120):min(len(s), at[1]+120)]
	title, name := wantsTitle.MatchString(around), wantsName.MatchString(around)
	switch {
	case title && name:
		h.Subject = "{title} · {name}"
	case title:
		h.Subject = "{title}"
	case name:
		h.Subject = "{name}"
	}
}

var (
	documentWords = []struct {
		kind, label string
		words       *regexp.Regexp
	}{
		{"cv", "CV", regexp.MustCompile(`(?i)\bcvs?\b|curriculum vitae|r[eé]sum[eé]s?\b`)},
		{"cover_letter", "Cover letter", regexp.MustCompile(`(?i)\bcover(ing)? letters?|motivation(al)? letters?|letters? of (motivation|interest|application)|application letters?`)},
		{"certificate", "Academic certificates", regexp.MustCompile(`(?i)\bcertificates?\b|academic (documents?|papers|credentials|testimonials)|\btestimonials\b`)},
		{"transcript", "Academic transcript", regexp.MustCompile(`(?i)\btranscripts?\b`)},
		{"id", "National ID", regexp.MustCompile(`(?i)\bnational id\b|\bidentity cards?\b|\bcop(y|ies) of (your |the |a )?(valid )?(id|passport)\b`)},
		{"reference", "Reference letters", regexp.MustCompile(`(?i)\b(reference|recommendation) letters?|letters? of (reference|recommendation)`)},
	}
	linkWords = []struct {
		name  string
		words *regexp.Regexp
	}{
		{"github", regexp.MustCompile(`(?i)\bgit ?hub\b`)},
		{"linkedin", regexp.MustCompile(`(?i)\blinked ?in\b`)},
		{"portfolio", regexp.MustCompile(`(?i)\bportfolio\b`)},
	}
	notYet = regexp.MustCompile(`(?i)\boptional|if (available|any|applicable)|where applicable|shortlisted|successful (candidate|applicant)|(up)?on request|at (the )?interview|(don.t|do not|no) (need|require|attach|send|include)|not required`)
	asking = regexp.MustCompile(`(?i)\b(brief|short) (note|paragraph|message|description|summary|video|statement)|\btell us\b|\bexplain\b|\bdescribe\b|\banswers? (to )?(the|these|this|following)\b|(salary|pay|rate) expectations?|(expected|current|desired) (salary|pay)|\bnotice period\b|\breferees?\b|\b(work|writing|code|design) samples?\b|\brelevant projects\b`)
	// marker is a check that the advert was read, which can be anywhere in it.
	marker = regexp.MustCompile(`(?i)\b(include|mention|write|put|use|quote|add|start)\b.{0,60}\b(the|this) (word|phrase|keyword)\b|\b(include|mention|write|put|quote)\b.{0,90}\bin (the (subject|e-?mail|body|cover letter)|your (subject|e-?mail|message|application|cover letter))\b`)
)

func (h *How) documents(s string) {
	for _, d := range documentWords {
		at := d.words.FindStringIndex(s)
		if at != nil && !slices.ContainsFunc(h.Documents, func(have Document) bool { return have.Kind == d.kind }) {
			h.Documents = append(h.Documents, Document{d.kind, d.label, !notYet.MatchString(clauseAt(s, at))})
		}
	}
	for _, l := range linkWords {
		if at := l.words.FindStringIndex(s); at != nil && !notYet.MatchString(clauseAt(s, at)) && !slices.Contains(h.Links, l.name) {
			h.Links = append(h.Links, l.name)
		}
	}
}

// clauseAt is the part of a sentence between commas around a match, with any
// "if you have one" that follows it.
func clauseAt(s string, at []int) string {
	from := strings.LastIndexAny(s[:at[0]], ",;") + 1
	to := len(s)
	if next := strings.IndexAny(s[at[1]:], ",;"); next >= 0 {
		to = at[1] + next
		if after := strings.TrimSpace(s[to+1:]); strings.HasPrefix(after, "if ") || strings.HasPrefix(after, "where applicable") {
			to = len(s)
		}
	}

	return s[from:to]
}

func (h *How) asks(s string, applying bool) {
	if otherUse.MatchString(s) && !(applying && sending.MatchString(s)) {
		return
	}
	plainSubject := aboutSubject.MatchString(s) && !condition.MatchString(s)
	at := asking.FindStringIndex(s)
	if applying && at != nil && !notYet.MatchString(clauseAt(s, at)) || marker.MatchString(s) && !plainSubject {
		h.ask(s)
	}
}

func (h *How) ask(s string) {
	if s = shorten(s, 300); len(h.Asks) < 5 && !slices.Contains(h.Asks, s) {
		h.Asks = append(h.Asks, s)
	}
}

func shorten(s string, most int) string {
	if utf8.RuneCountInString(s) <= most {
		return s
	}

	return strings.TrimSpace(string([]rune(s)[:most])) + "…"
}
