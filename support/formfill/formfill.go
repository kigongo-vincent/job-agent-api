// Package formfill applies through an employer's own web form, the way a person
// would: it opens the page in a browser, reads the questions, fills them in and
// sends it. It stops wherever a person is needed: a captcha, a sign-in, an
// account to create, a payment.
package formfill

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Browser opens pages, each in a session that shares nothing with the others.
type Browser interface {
	Open(ctx context.Context, address string) (Session, error)
	// Allowed reports whether the site lets apps open address.
	Allowed(ctx context.Context, address string) bool
}

// Session is one page being filled in.
type Session interface {
	Go(ctx context.Context, address string) error
	Read(ctx context.Context) (Page, error)
	// Fill writes the answers and returns the IDs of fields that didn't take.
	Fill(ctx context.Context, answers []Answer) ([]string, error)
	// Press clicks a button and gives the page time to react.
	Press(ctx context.Context, id string) error
	Picture(ctx context.Context) ([]byte, error)
	Close()
}

// Page is what the browser shows now.
type Page struct {
	URL      string   `json:"url"`
	Title    string   `json:"title"`
	Heading  string   `json:"heading"`
	Text     string   `json:"text"`
	Fields   []Field  `json:"fields"`
	Next     string   `json:"next"`
	Submit   string   `json:"submit"`
	Links    []Link   `json:"links"`
	Frames   []string `json:"frames"`
	Captcha  bool     `json:"captcha"`
	Password bool     `json:"password"`
	Problems []string `json:"problems"`
	// OwnWords is true when the form bans answers written by AI.
	OwnWords bool `json:"ownWords"`
}

// Link is a button or link that leads to the form.
type Link struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Href string `json:"href"`
}

// Field is one question. Kind is text, long, email, tel, url, number, date,
// choice (pick one), many (pick several), tick, combo (a search box with
// suggestions) or file.
type Field struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Label    string   `json:"label"`
	Hint     string   `json:"hint"`
	Required bool     `json:"required"`
	Options  []string `json:"options"`
	// Refs are the elements behind Options, for radio buttons.
	Refs []string `json:"refs"`
	Name string   `json:"name"`
	// Auto is the field's autocomplete hint, such as given-name.
	Auto   string `json:"auto"`
	Accept string `json:"accept"`
	Max    int    `json:"max"`
	Value  string `json:"value"`
}

// Answer fills one field.
type Answer struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Value string `json:"value,omitempty"`
	Ref   string `json:"ref,omitempty"`
	// Loose accepts a suggestion that only starts with Value, such as a city
	// listed with its country.
	Loose bool  `json:"loose,omitempty"`
	File  *File `json:"file,omitempty"`
}

type File struct {
	Name string `json:"name"`
	Mime string `json:"mime"`
	Data []byte `json:"data"`
}

// Status is how far it got.
type Status string

const (
	// Ready means every question on the form's first page has an answer.
	Ready Status = "ready"
	// NeedsAnswers means only the applicant can answer some of it.
	NeedsAnswers Status = "needs_answers"
	// Blocked means a person has to do this one on the site.
	Blocked Status = "blocked"
	// Failed means it didn't work this time and can be tried again.
	Failed Status = "failed"
	// Sent means the site confirmed it.
	Sent Status = "sent"
	// Unsure means it was sent off but the site didn't confirm it.
	Unsure Status = "unsure"
)

type Result struct {
	Status Status
	// Reason says why, in words for the applicant.
	Reason string
	// URL is the page it ended on.
	URL string
	// Picture is the page at the end, as a JPEG.
	Picture []byte
}

// Run is one go at a form.
type Run struct {
	Browser Browser
	// Answer answers a page's fields. ok is false when a required one is left
	// for the applicant.
	Answer func(ctx context.Context, page Page) (answers []Answer, ok bool, err error)
	// Send fills the form in and sends it. Without it, the form is only read:
	// nothing about the applicant reaches the site.
	Send bool
	// BeforeSending has the last word, right before the final click. After it
	// returns nil, the application counts as sent.
	BeforeSending func(ctx context.Context) error
	Step          func(text string)
}

// ErrStop is what BeforeSending returns to call it off quietly.
var ErrStop = errors.New("called off")

const (
	maxHops  = 3
	maxPages = 8
)

// Do opens the posting, finds its form, and answers it page by page.
func (r Run) Do(ctx context.Context, address string) (Result, error) {
	if reason := r.refused(ctx, address); reason != "" {
		return Result{Status: Blocked, Reason: reason, URL: address}, nil
	}
	r.Step("Opening " + hostOf(address))
	s, err := r.Browser.Open(ctx, address)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		return Result{Status: Failed, Reason: "Their page didn't open. Try again later.", URL: address}, err
	}
	defer s.Close()

	page, result, err := r.findForm(ctx, s)
	if err != nil || result != nil {
		return r.end(ctx, s, page, result, err)
	}

	filled := map[string]bool{}
	for n := 1; n <= maxPages; n++ {
		if reason := needsPerson(page); reason != "" {
			return r.end(ctx, s, page, &Result{Status: Blocked, Reason: reason}, nil)
		}
		if n == 1 {
			r.Step("Reading their form: " + countOf(len(page.Fields), "question"))
		} else {
			r.Step("Reading the next part: " + countOf(len(page.Fields), "question"))
		}
		answers, ok, err := r.Answer(ctx, page)
		if err != nil {
			return Result{}, err
		}
		if !ok {
			return r.end(ctx, s, page, &Result{Status: NeedsAnswers}, nil)
		}
		if !r.Send {
			return r.end(ctx, s, page, &Result{Status: Ready}, nil)
		}

		r.Step("Filling it in")
		answers = slices.DeleteFunc(answers, func(a Answer) bool { return filled[a.ID] })
		left, err := s.Fill(ctx, answers)
		if err != nil {
			return r.end(ctx, s, page, nil, err)
		}
		for _, a := range answers {
			filled[a.ID] = true
		}
		for _, f := range page.Fields {
			if f.Required && slices.Contains(left, f.ID) {
				return r.end(ctx, s, page, &Result{Status: Blocked, Reason: "“" + f.Label + "” wouldn't take the answer. Finish it on their site."}, nil)
			}
		}

		// Filling can reveal more questions, and some buttons appear only then.
		now, err := s.Read(ctx)
		if err != nil {
			return r.end(ctx, s, page, nil, err)
		}
		if reason := needsPerson(now); reason != "" {
			return r.end(ctx, s, now, &Result{Status: Blocked, Reason: reason}, nil)
		}
		if opened(page, now) && n < maxPages {
			page = now
			continue
		}
		switch {
		case now.Next != "":
			if err := s.Press(ctx, now.Next); err != nil {
				return r.end(ctx, s, now, nil, err)
			}
			after, err := s.Read(ctx)
			if err != nil {
				return r.end(ctx, s, now, nil, err)
			}
			if samePage(now, after) {
				return r.end(ctx, s, after, &Result{Status: Blocked, Reason: complaint(after)}, nil)
			}
			page, filled = after, map[string]bool{}
		case now.Submit != "":
			return r.submit(ctx, s, now)
		default:
			return r.end(ctx, s, now, &Result{Status: Blocked, Reason: "Their form has no send button that Njia recognises. Finish it on their site."}, nil)
		}
	}

	return r.end(ctx, s, page, &Result{Status: Blocked, Reason: "Their form goes on longer than expected. Finish it on their site."}, nil)
}

func (r Run) submit(ctx context.Context, s Session, page Page) (Result, error) {
	if len(page.Problems) > 0 {
		return r.end(ctx, s, page, &Result{Status: Blocked, Reason: complaint(page)}, nil)
	}
	if err := r.BeforeSending(ctx); err != nil {
		return Result{}, err
	}
	r.Step("Sending it")
	// From here on it may have gone, so nothing below may say it's safe to retry.
	unsure := Result{Status: Unsure, Reason: "It was sent, but their site didn't confirm it. Check before you apply again.", URL: page.URL}
	if err := s.Press(ctx, page.Submit); err != nil {
		unsure.Picture = r.picture(ctx, s)
		return unsure, nil
	}
	var after Page
	for range 10 {
		next, err := s.Read(ctx)
		if err == nil {
			after = next
			if confirmed(page, after) {
				return Result{Status: Sent, URL: after.URL, Picture: r.picture(ctx, s)}, nil
			}
			if reason := turnedBack(page, after); reason != "" {
				return Result{Status: Blocked, Reason: reason, URL: after.URL, Picture: r.picture(ctx, s)}, nil
			}
		}
		if !pause(ctx, 1500*time.Millisecond) {
			break
		}
	}
	unsure.Picture = r.picture(ctx, s)

	return unsure, nil
}

// findForm follows the posting's apply links until a form shows up.
func (r Run) findForm(ctx context.Context, s Session) (Page, *Result, error) {
	seen := map[string]bool{}
	var page Page
	for hop := 0; ; hop++ {
		var err error
		if page, err = s.Read(ctx); err != nil {
			return page, nil, err
		}
		seen[page.URL] = true
		if reason := refusedHost(page.URL); reason != "" {
			return page, &Result{Status: Blocked, Reason: reason}, nil
		}
		if page.Captcha && !isApplication(page) {
			return page, &Result{Status: Blocked, Reason: captchaReason}, nil
		}
		if isApplication(page) {
			return page, nil, nil
		}
		if hop == maxHops {
			break
		}

		next, press := "", ""
		for _, frame := range page.Frames {
			if !seen[frame] {
				next = frame
				break
			}
		}
		var elsewhere string
		for _, l := range page.Links {
			if next != "" || press != "" {
				break
			}
			switch {
			case l.Href == "" || strings.HasPrefix(l.Href, "javascript:") || strings.HasSuffix(l.Href, "#"):
				if !seen["#"+l.Text] {
					seen["#"+l.Text] = true
					press = l.ID
				}
			case strings.HasPrefix(l.Href, "mailto:"):
				elsewhere = "They take applications by email. Open the page to get the address."
			case seen[l.Href]:
			default:
				if reason := r.refused(ctx, l.Href); reason != "" {
					elsewhere = reason
					continue
				}
				// Most links to a form on the same page end in #something.
				next = l.Href
			}
		}
		switch {
		case next != "":
			r.Step("Following “Apply” to " + hostOf(next))
			seen[next] = true
			err = s.Go(ctx, next)
		case press != "":
			err = s.Press(ctx, press)
		case page.Password:
			return page, &Result{Status: Blocked, Reason: signInReason}, nil
		case elsewhere != "":
			return page, &Result{Status: Blocked, Reason: elsewhere}, nil
		default:
			return page, &Result{Status: Blocked, Reason: notFound(page)}, nil
		}
		if err != nil {
			return page, nil, err
		}
	}

	return page, &Result{Status: Blocked, Reason: notFound(page)}, nil
}

// end rounds off a run that didn't send anything.
func (r Run) end(ctx context.Context, s Session, page Page, result *Result, err error) (Result, error) {
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		return Result{Status: Failed, Reason: "Their site stopped responding. Try again later.", URL: page.URL}, err
	}
	result.URL = page.URL
	if r.Send && result.Status == Blocked {
		result.Picture = r.picture(ctx, s)
	}

	return *result, nil
}

func (r Run) picture(ctx context.Context, s Session) []byte {
	picture, err := s.Picture(ctx)
	if err != nil {
		return nil
	}

	return picture
}

const (
	captchaReason = "Their site checks that you're a person, so this one needs you."
	signInReason  = "Their site wants you to sign in or create an account first."
)

var (
	// elsewhereOnly are sites whose rules don't allow automated applications.
	elsewhereOnly = regexp.MustCompile(`(?i)(^|\.)(linkedin|indeed|glassdoor|facebook|instagram|twitter|x|ziprecruiter|monster)\.(com|co\.[a-z]+|[a-z]{2,3})$`)

	applying = regexp.MustCompile(`(?i)\b(appl(y|ying|ication|icant)|candidate|résumé|resume|cv|curriculum|cover letter|vacancy|position)\b`)
	money    = regexp.MustCompile(`(?i)\b(card number|cvv|cvc|expiry date|mobile money (pin|number)|application fee|processing fee|registration fee)\b`)
	signIn   = regexp.MustCompile(`(?i)\b(sign in|log ?in|create an? account|register)\b[^.]{0,30}\bto (apply|continue|submit)`)
	expired  = regexp.MustCompile(`(?i)no longer (accepting|available|open|active)|(job|position|vacancy|posting|role) (has (expired|closed|been filled)|is (closed|no longer|expired))|applications? (are |have |is )?(now )?closed|page (not found|doesn.t exist)`)

	thanks = regexp.MustCompile(`(?i)thank(s| you)[^.!]{0,40}(appl(y|ying|ication)|interest|submi|response)|application[^.!]{0,30}(received|submitted|sent|complete)|(received|submitted|sent) your (application|cv|response)|successfully (submitted|applied|sent)|your response has been recorded|we.ll be in touch`)
	before = regexp.MustCompile(`(?i)already (applied|submitted)`)
	code   = regexp.MustCompile(`(?i)(verification|security|confirmation|one.time) code|code we (sent|emailed)`)
)

func refusedHost(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return "The advert's link doesn't open a web page."
	}
	if elsewhereOnly.MatchString(u.Hostname()) {
		return "They take applications on " + hostOf(address) + ", which only lets people apply in person."
	}

	return ""
}

func (r Run) refused(ctx context.Context, address string) string {
	if reason := refusedHost(address); reason != "" {
		return reason
	}
	if !r.Browser.Allowed(ctx, address) {
		return hostOf(address) + " asks apps not to open this page, so this one needs you."
	}

	return ""
}

// isApplication tells an application form from a search box or a newsletter.
func isApplication(p Page) bool {
	if p.Password || p.Next == "" && p.Submit == "" {
		return false
	}
	about, file := false, false
	for _, f := range p.Fields {
		file = file || f.Kind == "file"
		about = about || f.Kind == "email" || strings.Contains(strings.ToLower(f.Label), "name") || strings.Contains(strings.ToLower(f.Label), "email")
	}
	if file {
		return true
	}
	words := p.URL + " " + p.Title + " " + p.Heading
	for _, f := range p.Fields {
		words += " " + f.Label
	}

	return about && len(p.Fields) >= 2 && applying.MatchString(strings.NewReplacer("/", " ", "-", " ", "_", " ").Replace(words))
}

// needsPerson says why the page can't be filled in by the app, if it can't.
func needsPerson(p Page) string {
	var labels strings.Builder
	for _, f := range p.Fields {
		labels.WriteString(f.Label + " | " + f.Auto + " | ")
	}
	switch {
	case p.Captcha:
		return captchaReason
	case p.Password:
		return signInReason
	case code.MatchString(labels.String()):
		return "They sent you a code to enter on their site."
	case money.MatchString(labels.String()) || strings.Contains(labels.String(), "cc-"):
		return "Their form asks for money or card details. Real employers don't, so be careful."
	}

	return ""
}

func notFound(p Page) string {
	switch {
	case expired.MatchString(p.Text):
		return "Their page says this job is closed."
	case signIn.MatchString(p.Text) || p.Password:
		return signInReason
	}

	return "Njia couldn't find an application form on their page."
}

// confirmed reports whether the site says it arrived.
func confirmed(sent, now Page) bool {
	for _, m := range thanks.FindAllString(now.Text, -1) {
		if !strings.Contains(sent.Text, m) {
			return true
		}
	}
	u, err := url.Parse(now.URL)

	return err == nil && now.URL != sent.URL && len(now.Fields) == 0 && regexp.MustCompile(`(?i)thank|success|confirm|submitted|complete`).MatchString(u.Path+u.RawQuery)
}

// turnedBack says what the site wants before it takes the application.
func turnedBack(sent, now Page) string {
	if m := before.FindString(now.Text); m != "" && !strings.Contains(sent.Text, m) {
		return "Their site says you've already applied."
	}
	if reason := needsPerson(now); reason != "" {
		return reason
	}
	if len(now.Problems) > 0 && len(now.Fields) > 0 {
		return complaint(now)
	}

	return ""
}

func complaint(p Page) string {
	if len(p.Problems) == 0 {
		return "Their form didn't move on. Finish it on their site."
	}

	return "Their form says: " + strings.Join(p.Problems[:min(2, len(p.Problems))], "; ")
}

// opened reports whether filling before revealed required questions in now.
func opened(before, now Page) bool {
	return slices.ContainsFunc(now.Fields, func(f Field) bool {
		return f.Required && f.Value == "" && !slices.ContainsFunc(before.Fields, func(b Field) bool { return b.ID == f.ID })
	})
}

func samePage(a, b Page) bool {
	if a.URL != b.URL || len(a.Fields) != len(b.Fields) {
		return false
	}
	for i := range a.Fields {
		if a.Fields[i].ID != b.Fields[i].ID {
			return false
		}
	}

	return true
}

func hostOf(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return "their site"
	}

	return strings.TrimPrefix(u.Hostname(), "www.")
}

func countOf(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return strconv.Itoa(n) + " " + noun + "s"
}

func pause(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
