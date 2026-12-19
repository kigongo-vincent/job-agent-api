package formfill

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Sites looks at employers' pages without a browser. Private lets tests reach
// pages on this machine.
type Sites struct{ Private bool }

// Framed reports whether address may be shown inside the app at origin, and
// where it leads. A page that can't be checked is taken to refuse.
func (s Sites) Framed(ctx context.Context, address, origin string) (string, bool) {
	if refusedHost(address) != "" || !allowed(ctx, address, s.Private) {
		return address, false
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return address, false
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "text/html")
	client := &http.Client{Transport: &http.Transport{DialContext: publicDialer(s.Private).DialContext, DisableKeepAlives: true}}
	res, err := client.Do(req)
	if err != nil {
		return address, false
	}
	defer res.Body.Close()
	at := res.Request.URL
	app, err := url.Parse(origin)
	if err != nil || res.StatusCode >= http.StatusBadRequest || refusedHost(at.String()) != "" {
		return address, false
	}
	// Browsers block plain http inside an https page, and the app itself must
	// never run in its own frame.
	if app.Scheme == "https" && at.Scheme != "https" || at.Host == app.Host || !strings.Contains(res.Header.Get("Content-Type"), "html") {
		return address, false
	}

	return at.String(), framesAllowed(res.Header, at, app)
}

// framesAllowed reads the headers the way browsers do: frame-ancestors wins
// over X-Frame-Options, and every policy must agree.
func framesAllowed(h http.Header, page, app *url.URL) bool {
	found := false
	for _, header := range h.Values("Content-Security-Policy") {
		for _, policy := range strings.Split(header, ",") {
			for _, directive := range strings.Split(policy, ";") {
				words := strings.Fields(directive)
				if len(words) == 0 || !strings.EqualFold(words[0], "frame-ancestors") {
					continue
				}
				found = true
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
	return found || !strings.Contains(options, "deny") && !strings.Contains(options, "sameorigin")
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

// Fillable reports whether address is a site the app may fill in.
func Fillable(address string) bool { return refusedHost(address) == "" }
