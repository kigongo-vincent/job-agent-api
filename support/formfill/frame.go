package formfill

import (
	"context"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Sites looks at employers' pages without a browser. Private lets tests reach
// pages on this machine.
type Sites struct{ Private bool }

// Place is where an application is made.
type Place struct {
	URL string
	// Framed is whether it may be shown inside the app.
	Framed bool
	// Advert means it's a job board's page, not the form itself.
	Advert bool
	// Page is the HTML it was found with, or empty if it couldn't be read.
	Page string
}

// Find follows a job board's advert to the employer's form, then checks whether
// it may be shown inside the app at origin. A page that can't be checked is
// taken to refuse.
func (s Sites) Find(ctx context.Context, address, origin string) Place {
	at, header, body := s.open(ctx, address, 25*time.Second)
	if u, err := url.Parse(address); err == nil && boards.MatchString(u.Hostname()) {
		link := ""
		if at != nil {
			link = applyLink(body, at)
		}
		if link == "" {
			return Place{URL: address, Advert: true}
		}
		address = link
		at, header, body = s.open(ctx, address, 10*time.Second)
	}
	// These boards keep the employer's link for people to press, but some of their
	// addresses lead straight to the employer.
	final := address
	if at != nil {
		final = at.String()
	}
	if u, err := url.Parse(final); err == nil && remoteBoards.MatchString(u.Hostname()) {
		return Place{URL: address, Advert: true, Framed: framable(at, header, origin), Page: body}
	}
	if !framable(at, header, origin) {
		return Place{URL: address, Page: body}
	}

	return Place{URL: at.String(), Framed: true, Page: body}
}

// framable reports whether the page at may be shown inside the app at origin.
// Browsers block plain http inside an https page, and the app itself must
// never run in its own frame.
func framable(at *url.URL, header http.Header, origin string) bool {
	app, err := url.Parse(origin)

	return at != nil && err == nil && (app.Scheme != "https" || at.Scheme == "https") && at.Host != app.Host && framesAllowed(header, at, app)
}

// open gets a web page, and returns where it ended up, or nil.
func (s Sites) open(ctx context.Context, address string, patience time.Duration) (*url.URL, http.Header, string) {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	if refusedHost(address) != "" || !allowed(ctx, address, s.Private) {
		return nil, nil, ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, nil, ""
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "text/html")
	client := &http.Client{Transport: &http.Transport{DialContext: publicDialer(s.Private).DialContext, DisableKeepAlives: true}}
	res, err := client.Do(req)
	if err != nil {
		return nil, nil, ""
	}
	defer res.Body.Close()
	at := res.Request.URL
	if res.StatusCode >= http.StatusBadRequest || refusedHost(at.String()) != "" || !strings.Contains(res.Header.Get("Content-Type"), "html") {
		return nil, nil, ""
	}
	body, _ := io.ReadAll(io.LimitReader(res.Body, 3<<20))

	return at, res.Header, string(body)
}

var (
	// boards print other employers' adverts, with a link to the real form.
	boards = regexp.MustCompile(`(?i)(^|\.)(greatugandajobs|theugandanjobline)\.com$`)
	// remoteBoards print adverts whose Apply button leads to the real form.
	remoteBoards = regexp.MustCompile(`(?i)(^|\.)(weworkremotely\.com|remotive\.com|remoteok\.com|jobicy\.com|himalayas\.app|arbeitnow\.com|workingnomads\.com|sevenhires\.com|myjobmag\.[a-z.]+|fuzu\.com|brightermonday\.[a-z.]+)$`)

	// hiring services show an employer's own form next to the advert.
	hiring = regexp.MustCompile(`(?i)(^|\.)(greenhouse\.io|lever\.co|ashbyhq\.com|workable\.com|smartrecruiters\.com|recruitee\.com|breezy\.hr|bamboohr\.com|teamtailor\.com|personio\.(com|de)|myworkdayjobs\.com|jobvite\.com|icims\.com)$`)

	scripts   = regexp.MustCompile(`(?is)<script\b.*?</script>|<style\b.*?</style>|<!--.*?-->`)
	anchor    = regexp.MustCompile(`(?is)<a\b[^>]*?\bhref\s*=\s*(?:"([^"]*)"|'([^']*)')[^>]*>(.*?)</a>`)
	tags      = regexp.MustCompile(`<[^>]*>`)
	procedure = regexp.MustCompile(`(?is)<strong>\s*Job application procedure\s*</strong>(.*?)<a href=['"]/jobs['"]`)
	toApply   = regexp.MustCompile(`(?i)\bapply\b|\b(submit|send|start)\b.{0,20}\bapplication|\bclick here\b|^\s*https?://`)
	notForms  = regexp.MustCompile(`(?i)(^|\.)(lafabsolution|facebook|twitter|x|instagram|tiktok|youtube|whatsapp|telegram|t|wa)\.(com|me)$`)
	ownForm   = regexp.MustCompile(`(?i)application-form`)
)

// applyLink is the link an advert gives for applying, or empty.
func applyLink(page string, at *url.URL) string {
	page = scripts.ReplaceAllString(page, "")
	if m := procedure.FindStringSubmatch(page); m != nil {
		page = m[1]
	}
	for _, m := range anchor.FindAllStringSubmatch(page, -1) {
		href := strings.ReplaceAll(strings.TrimSpace(html.UnescapeString(m[1]+m[2])), " ", "%20")
		u, err := at.Parse(href)
		if err != nil || u.Scheme != "http" && u.Scheme != "https" || notForms.MatchString(u.Hostname()) {
			continue
		}
		// The board's other pages aren't forms.
		if boards.MatchString(u.Hostname()) && !ownForm.MatchString(u.Path) {
			continue
		}
		if toApply.MatchString(html.UnescapeString(tags.ReplaceAllString(m[3], " "))) {
			return u.String()
		}
	}

	return ""
}

// framesAllowed reports whether every policy lets app show the page. By the
// standard, frame-ancestors overrides X-Frame-Options, but Ashby sends some
// employers' pages with both, disagreeing, and Chrome was seen to refuse one. A
// new tab always works, so any refusal counts.
func framesAllowed(h http.Header, page, app *url.URL) bool {
	for _, header := range h.Values("Content-Security-Policy") {
		for _, policy := range strings.Split(header, ",") {
			for _, directive := range strings.Split(policy, ";") {
				words := strings.Fields(directive)
				if len(words) == 0 || !strings.EqualFold(words[0], "frame-ancestors") {
					continue
				}
				ok := false
				for _, source := range words[1:] {
					ok = ok || sourceMatches(strings.ToLower(source), page, app)
				}
				if !ok {
					return false
				}
				break
			}
		}
	}

	// Browsers ignore values they don't know, such as ALLOW-FROM.
	options := strings.ToLower(strings.Join(h.Values("X-Frame-Options"), ","))
	return !strings.Contains(options, "deny") && !strings.Contains(options, "sameorigin")
}

// sourceMatches reports whether a frame-ancestors source covers app. A rare
// form it doesn't know counts as no.
func sourceMatches(source string, page, app *url.URL) bool {
	if source == "*" {
		return true
	}
	if scheme, ok := strings.CutSuffix(source, ":"); ok {
		return scheme == app.Scheme || scheme == "http" && app.Scheme == "https"
	}
	scheme, host, ok := strings.Cut(source, "://")
	if !ok {
		scheme, host = page.Scheme, source
	}
	if scheme != app.Scheme && !(scheme == "http" && app.Scheme == "https") {
		return false
	}
	host, _, _ = strings.Cut(host, "/")
	name, port, _ := strings.Cut(host, ":")
	if port != "" && port != "*" && port != app.Port() || port == "" && app.Port() != "" {
		return false
	}
	if parent, ok := strings.CutPrefix(name, "*."); ok {
		return strings.HasSuffix(app.Hostname(), "."+parent)
	}

	return name == app.Hostname()
}

// Unfillable says why the app won't fill page in the user's own browser, or
// nothing if it will. The user passes captchas there themselves.
func Unfillable(p Page) string {
	if reason := refusedHost(p.URL); reason != "" {
		return reason
	}
	if p.Password {
		return signInReason
	}
	p.Captcha = false
	if reason := needsPerson(p); reason != "" {
		return reason
	}
	if !isApplication(p) {
		return "There's no application form on this page yet."
	}

	return ""
}

// HiringService reports whether address is on a service employers take
// applications through.
func HiringService(address string) bool {
	u, err := url.Parse(address)

	return err == nil && hiring.MatchString(u.Hostname())
}

// Fillable reports whether address is a site the app may fill in.
func Fillable(address string) bool { return refusedHost(address) == "" }

// accounts are boards that only let people with an account there apply.
var accounts = regexp.MustCompile(`(?i)(^|\.)(himalayas\.app|fuzu\.com|brightermonday\.[a-z.]+)$`)

// Reach says what applying at address takes, going by the site alone: "form"
// for an employer's form the app knows, "site" for one it may only partly fill,
// "advert" for a board that leads to the form, "account" for one that wants the
// user to sign in, and "self" where only the user may apply.
func Reach(address string) string {
	if refusedHost(address) != "" {
		return "self"
	}
	u, err := url.Parse(address)
	if err != nil {
		return "self"
	}
	switch host := u.Hostname(); {
	case accounts.MatchString(host):
		return "account"
	case boards.MatchString(host), remoteBoards.MatchString(host):
		return "advert"
	case hiring.MatchString(host):
		return "form"
	}

	return "site"
}
