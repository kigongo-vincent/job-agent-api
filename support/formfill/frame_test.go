package formfill

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestFramesAllowed(t *testing.T) {
	app, _ := url.Parse("https://app.njia.test")
	page, _ := url.Parse("https://jobs.acme.test/1")
	for _, c := range []struct {
		options, policy string
		want            bool
	}{
		{"", "", true},
		{"DENY", "", false},
		{"SAMEORIGIN, SAMEORIGIN", "", false},
		{"ALLOW-FROM https://x.test", "", true},
		{"", "default-src 'self'", true},
		{"", "frame-ancestors 'none'", false},
		{"", "default-src *; frame-ancestors 'self'", false},
		// Ashby sends this for some employers, and Chrome refused it.
		{"DENY", "frame-ancestors *", false},
		{"", "frame-ancestors https:", true},
		{"", "frame-ancestors https://*.njia.test", true},
		{"", "frame-ancestors app.njia.test", true},
		{"", "frame-ancestors https://njia.test", false},
		{"", "frame-ancestors *, frame-ancestors 'self'", false},
		{"", "frame-ancestors", false},
	} {
		h := http.Header{}
		if c.options != "" {
			h.Set("X-Frame-Options", c.options)
		}
		if c.policy != "" {
			h.Set("Content-Security-Policy", c.policy)
		}
		if got := framesAllowed(h, page, app); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

func TestFramedFollowsTheLinkButNotIntoThisNetwork(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/open", func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Content-Type", "text/html") })
	mux.HandleFunc("/shut", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("X-Frame-Options", "DENY")
	})
	mux.Handle("/moved", http.RedirectHandler("/open", http.StatusFound))
	mux.Handle("/gone", http.NotFoundHandler())
	mux.Handle("/linkedin", http.RedirectHandler("https://www.linkedin.com/jobs/1", http.StatusFound))
	server := httptest.NewServer(mux)
	defer server.Close()
	ctx, sites := context.Background(), Sites{Private: true}

	for path, want := range map[string]bool{"/open": true, "/moved": true, "/shut": false, "/gone": false} {
		place := sites.Find(ctx, server.URL+path, "http://app.njia.test")
		at, ok := place.URL, place.Framed
		if ok != want || ok && !strings.HasSuffix(at, "/open") {
			t.Errorf("%s: %s %v", path, at, ok)
		}
	}
	if sites.Find(ctx, server.URL+"/open", "https://app.njia.test").Framed {
		t.Error("http can't be shown inside https")
	}
	if sites.Find(ctx, server.URL+"/open", server.URL).Framed {
		t.Error("the app may not frame itself")
	}
	if (Sites{}).Find(ctx, server.URL+"/open", "http://app.njia.test").Framed {
		t.Error("it reached a private address")
	}
}

func TestRemoteBoardsAreAdverts(t *testing.T) {
	// Already called off, so nothing is really fetched.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for address, want := range map[string]bool{
		"https://weworkremotely.com/remote-jobs/acme-engineer": true,
		"https://www.workingnomads.com/job/go/1/":              true,
		"https://notremotive.com/jobs/1":                       false,
		"https://jobs.acme.test/1":                             false,
	} {
		if place := (Sites{}).Find(ctx, address, "https://app.njia.test"); place.Advert != want || place.Framed || place.URL != address {
			t.Errorf("%s: %+v", address, place)
		}
	}
}

func TestUnfillable(t *testing.T) {
	form := Page{URL: "https://acme.test/apply", Submit: "go", Captcha: true, Fields: []Field{{Kind: "file", Label: "CV"}, {Kind: "email", Label: "Email"}}}
	if reason := Unfillable(form); reason != "" {
		t.Errorf("the user can pass the captcha: %s", reason)
	}
	for name, change := range map[string]func(*Page){
		"sign-in":  func(p *Page) { p.Password = true },
		"linkedin": func(p *Page) { p.URL = "https://www.linkedin.com/x" },
		"money":    func(p *Page) { p.Fields = append(p.Fields[:1:1], Field{Kind: "text", Label: "Card number"}) },
		"no form":  func(p *Page) { p.Fields = nil },
	} {
		p := form
		change(&p)
		if Unfillable(p) == "" {
			t.Errorf("%s would be filled in", name)
		}
	}
}

func TestApplyLink(t *testing.T) {
	at, _ := url.Parse("https://www.greatugandajobs.com/jobs/job-detail/job-1")
	for body, want := range map[string]string{
		`<a href="https://ads.test/x">Apply now</a><strong>Job application procedure</strong><p>Interested? <a href="https://hr.acme.test/jobs/1?a=1&amp;b=2">Click Here to Apply Now</a></p><a href='/jobs'>All</a>`: "https://hr.acme.test/jobs/1?a=1&b=2",
		`<a href="/company-application-form?form[company]=Health Access">Click here to submit your application now</a>`:                                                                                               "https://www.greatugandajobs.com/company-application-form?form[company]=Health%20Access",
		`<strong>Job application procedure</strong>Email jobs@acme.test <a href='/jobs'>All</a><a href="https://x.test/">Apply</a>`:                                                                                   "",
		`<a href="/jobs/apply-tips">How to apply</a> <a href="mailto:hr@acme.test">Apply</a> <a href="https://www.facebook.com/x">Click here</a>`:                                                                     "",
	} {
		if got := applyLink(body, at); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
